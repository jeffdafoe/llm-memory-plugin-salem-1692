package sim

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

// order_errand.go — LLM-1362. A maker sends the messenger to the buyer of a finished
// order.
//
// The maker and an absent buyer used to wait for each other: his order line said
// "waiting for her to return", hers never said the goods were made. Here the maker
// may send the messenger (the send_messenger tool). What he does depends on the order
// (OrderIsCarried):
//
//   - paid in full, for the buyer alone, and no more than an armful: he takes the goods
//     and hands them over, and the order is done;
//   - money still due, goods for somebody else, or more than he can carry: he brings
//     word, and the buyer's own order line then says that the goods wait for them, until
//     they collect.
//
// He goes in to a buyer who is in a building that is open to him, and stands at the door
// of any other (LLM-1686). A summons is always called from outside.
//
// The goods are in the maker's pack until the moment they are in the buyer's. The
// messenger is never recorded as holding them, so nothing that ends the errand, a
// restart least of all, can lose them.
//
// It runs on the summon errand machine (summon.go): the same map, so one messenger
// and one errand per sender, the same tracked walk legs, chat beats and recent-errands
// ring. A summonErrand with an OrderID is one of these. The differences:
//
//   - the messenger walks to the maker's shop first, so the maker does not leave
//     his fire for the bell;
//   - the errand ends when he has handed over or given word. Nobody is asked to come
//     now, so there is no summons cue and no meeting;
//   - what it achieves is on the Order (Delivered, or WordGivenAt), which is saved.
//     The errand is in memory only, so a restart loses the walk and nothing else.
//
//	messenger_to_shop   --ActorArrived(messenger)--> messenger_at_shop
//	messenger_at_shop   --chat pause--------------> messenger_to_target
//	messenger_to_target --ActorArrived(messenger)--> messenger_at_target
//	messenger_at_target --chat pause--------------> handed over / word given, done
//	                                           \--> messenger_to_summoner (neither) --> done

const (
	summonMessengerToShop summonState = "messenger_to_shop"
	summonMessengerAtShop summonState = "messenger_at_shop"
)

const (
	// orderErrandTTL bounds an order errand. Longer than a summons because it is up
	// to five walks (to the shop, to the buyer, after them twice, back). The order
	// cannot lapse while its errand is out, so this also bounds that wait.
	orderErrandTTL = 20 * time.Minute

	// orderErrandRetryAfter is how long a maker whose errand failed waits before
	// his prompt offers another, so he does not send all day for someone asleep.
	orderErrandRetryAfter = time.Hour

	// orderErrandFollowUps is how many more times the messenger walks after a buyer
	// who has moved on before he turns back.
	orderErrandFollowUps = 2

	// orderErrandReachTiles is how near the messenger must stand to a buyer who is
	// not inside the building he came to.
	orderErrandReachTiles = 6
)

// OrderErrandFailure is why an order errand came back with nothing done. "" when
// none has failed.
type OrderErrandFailure string

const (
	OrderErrandNotFound  OrderErrandFailure = "not_found"
	OrderErrandAsleep    OrderErrandFailure = "asleep"
	OrderErrandAtCourt   OrderErrandFailure = "at_court"
	OrderErrandGoodsGone OrderErrandFailure = "goods_gone" // the maker no longer holds the goods
	OrderErrandLost      OrderErrandFailure = "lost"       // the time limit ended it
)

// OrderMessengerSentResult is SendOrderMessenger's success result, for the maker's tool
// result.
type OrderMessengerSentResult struct {
	OrderID       OrderID
	MessengerName string
	BuyerName     string
	// Carried: he takes the goods and hands them over (OrderIsCarried).
	Carried bool
}

// OrderIsCarried reports whether the messenger takes an order's goods to the buyer: it
// is paid in full, the buyer is the only one it is for, and it is no more than one person
// carries (ItemKindDef.CarryMax, LLM-1686). With money still due the buyer has to come and
// pay, and goods for others are handed out with the buyer there (deliver_order), so then
// he only brings word. What the buyer has in their pack by then does not count, here or at
// deliver_order: how much they can have was judged at the sale. Shared with perception.
func OrderIsCarried(kinds map[ItemKind]*ItemKindDef, o *Order) bool {
	if def := kinds[o.Item]; def != nil && def.CarryMax > 0 && orderGoodsQty(o) > def.CarryMax {
		return false
	}
	return orderBalanceDue(o) == 0 && len(o.ConsumerIDs) == 1 && o.ConsumerIDs[0] == o.BuyerID
}

// OrderErrandRetryDue reports whether an order's last failed errand, if any, is
// long enough ago to offer another. Shared with perception.
func OrderErrandRetryDue(o *Order, now time.Time) bool {
	return o.ErrandFailed == "" || now.Sub(o.ErrandFailedAt) >= orderErrandRetryAfter
}

// orderErrandOut reports whether a messenger is out with this order. The order is
// not lapsed meanwhile. MUST run on the world goroutine.
func orderErrandOut(w *World, id OrderID) bool {
	for _, e := range w.SummonErrands {
		if e != nil && e.OrderID == id && id != 0 {
			return true
		}
	}
	return false
}

// freeOrderMessenger returns the messenger who can take an order errand now: the
// same man a summons would get (findFreeMessenger's rule), and not on his rounds of
// the lamps, which would pull him off the walk. Lowest id, nil when none is free.
func freeOrderMessenger(w *World, sellerID, buyerID ActorID) *Actor {
	var best *Actor
	for id, a := range w.Actors {
		if a == nil || a.LLMAgent != "" || id == sellerID || id == buyerID {
			continue
		}
		if _, ok := a.Attributes[AttrMessenger]; !ok {
			continue
		}
		if w.ActiveRoutes[id] != nil || messengerIsBusy(w, id) {
			continue
		}
		if best == nil || id < best.ID {
			best = a
		}
	}
	return best
}

// SendOrderMessenger returns the Command behind the send_messenger tool: the maker sends
// the messenger to the absent buyer of a finished order, with the goods or with word of
// them (OrderIsCarried). say is what
// the maker tells the messenger when he comes to the shop, in the maker's own
// words; "" says nothing.
//
// Perception offers the tool only when all of this holds, so a refusal here is for a
// world that moved on since the prompt, or a call with another order's number.
func SendOrderMessenger(sellerID ActorID, orderID OrderID, say string, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			refuse := func(format string, args ...any) (any, error) {
				return nil, ModelFacingError{Msg: fmt.Sprintf(format, args...)}
			}
			seller := w.Actors[sellerID]
			if seller == nil {
				return nil, fmt.Errorf("send_messenger: seller %q not found", sellerID)
			}
			o := w.Orders[orderID]
			if o == nil || o.SellerID != sellerID || o.State != OrderStateReady {
				return refuse("send_messenger: order %d is not an open order of yours.", orderID)
			}
			if o.CartFee > 0 {
				return refuse("send_messenger: order %d goes to them by the %s, and they need no word of it.", orderID, CarrierOf(o.Item).Name)
			}
			if !isGoodsOrder(w, o) {
				return refuse("send_messenger: order %d is not for goods you made.", orderID)
			}
			buyer := w.Actors[o.BuyerID]
			if buyer == nil {
				return refuse("send_messenger: the one who placed order %d is gone from the village.", orderID)
			}
			markFinishedOrders(w, sellerID, now)
			if !o.ExpiresAt.IsZero() && !now.Before(o.ExpiresAt) {
				return refuse("send_messenger: order %d has run out of time.", orderID)
			}
			if o.GoodsReadyAt == nil {
				return refuse("send_messenger: order %d is not finished yet, so there is nothing to send.", orderID)
			}
			if o.WordGivenAt != nil && !OrderIsCarried(w.ItemKinds, o) {
				return refuse("send_messenger: %s has already had word that order %d is ready.", buyer.DisplayName, orderID)
			}
			if !OrderErrandRetryDue(o, now) {
				return refuse("send_messenger: the messenger was out for order %d not long ago and did not reach the buyer. Wait a while before you send again.", orderID)
			}
			if summonerHasActiveErrand(w, sellerID) {
				return refuse("send_messenger: you have already sent the messenger out — wait until he is back.")
			}
			shop := seller.WorkStructureID
			if shop == "" || seller.InsideStructureID != shop || actorAsleepAt(seller, now) {
				return refuse("send_messenger: the messenger comes to your shop for it — be there to send him.")
			}
			if buyer.InsideStructureID == shop || (seller.CurrentHuddleID != "" && buyer.CurrentHuddleID == seller.CurrentHuddleID) {
				return refuse("send_messenger: %s is here with you — see to it yourself.", buyer.DisplayName)
			}
			messenger := freeOrderMessenger(w, sellerID, o.BuyerID)
			if messenger == nil {
				return refuse("send_messenger: there is no messenger free just now. Your order keeps; send later.")
			}
			// Where he goes back to. He may still be on his way home from the last
			// errand, and home is then where that walk ends, not where he stands.
			origin := messenger.Pos
			if mi := messenger.MoveIntent; mi != nil && mi.Destination.Position != nil {
				origin = *mi.Destination.Position
			}
			res, err := MoveActor(messenger.ID, NewStructureVisitDestination(shop), true, now).Fn(w)
			if err != nil {
				log.Printf("sim/order: messenger %q cannot reach %q: %v", messenger.ID, shop, err)
				return refuse("send_messenger: the messenger cannot reach your shop just now.")
			}
			e := &summonErrand{
				ID:              w.nextErrandSeq(),
				SummonerID:      sellerID,
				MessengerID:     messenger.ID,
				TargetID:        o.BuyerID,
				OrderID:         orderID,
				Shop:            shop,
				Say:             say,
				State:           summonMessengerToShop,
				MessengerOrigin: origin,
				LegAttemptID:    res.(MoveActorResult).MovementAttemptID,
				DispatchedAt:    now,
				History:         []SummonStateStamp{{State: string(summonMessengerToShop), At: now}},
			}
			if w.SummonErrands == nil {
				w.SummonErrands = map[ErrandID]*summonErrand{}
			}
			w.SummonErrands[e.ID] = e
			armSummonErrandTTL(w, e.ID, orderErrandTTL)
			o.ErrandOut = true
			o.ErrandFailed, o.ErrandFailedAt = "", time.Time{}
			log.Printf("sim/summon: errand %d dispatched — %q sends %q to %q for order %d (goods carried: %v)",
				e.ID, sellerID, messenger.ID, o.BuyerID, orderID, OrderIsCarried(w.ItemKinds, o))
			return OrderMessengerSentResult{
				OrderID: orderID, MessengerName: messenger.DisplayName, BuyerName: buyer.DisplayName, Carried: OrderIsCarried(w.ItemKinds, o),
			}, nil
		},
	}
}

// errandOrder returns the errand's order while it is still open, else nil: handed
// over, lapsed with its traveler, or closed by the court while the messenger walked.
func errandOrder(w *World, e *summonErrand) *Order {
	o := w.Orders[e.OrderID]
	if o == nil || o.State != OrderStateReady {
		return nil
	}
	return o
}

// orderErrandAtShop is the beat at the maker's shop: he tells the messenger what to
// say, and the messenger sets out.
func orderErrandAtShop(w *World, e *summonErrand, now time.Time) {
	o := errandOrder(w, e)
	if o == nil {
		endOrderErrand(w, e, "order_closed", now)
		return
	}
	if orderMessengerCalledAway(w, e) {
		expireOrderErrand(w, e, now)
		return
	}
	seller := w.Actors[e.SummonerID]
	if seller == nil || seller.InsideStructureID != e.Shop || actorAsleepAt(seller, now) {
		// Nobody there to send him. Not a failed errand: it never set out, and the
		// offer is back as soon as the maker is at his post.
		endOrderErrand(w, e, "sender_away", now)
		return
	}
	markFinishedOrders(w, o.SellerID, now)
	if o.GoodsReadyAt == nil {
		failOrderErrand(w, e, OrderErrandGoodsGone, now)
		return
	}
	if e.Say != "" {
		emitSummonSpoke(w, e.SummonerID, seller.CurrentHuddleID, []ActorID{e.MessengerID}, e.Say, now)
	}
	messenger := w.Actors[e.MessengerID]
	emitSummonSpoke(w, e.MessengerID, messenger.CurrentHuddleID, []ActorID{e.SummonerID}, summonAcknowledgeText(), now)
	walkOrderMessengerToBuyer(w, e, now)
}

// orderMessengerCalledAway reports whether the messenger left during the beat that
// follows his arrival: his lamps took him, or he is gone. What he came to say is then
// not said.
func orderMessengerCalledAway(w *World, e *summonErrand) bool {
	m := w.Actors[e.MessengerID]
	return m == nil || m.MoveIntent != nil || w.ActiveRoutes[e.MessengerID] != nil
}

// walkOrderMessengerToBuyer sends the messenger to where the buyer is now, and turns
// him back when there is no way there. Into the building when he may enter it, else to
// its door.
func walkOrderMessengerToBuyer(w *World, e *summonErrand, now time.Time) {
	dest, ok := summonTargetDestination(w, e.TargetID)
	if !ok {
		failOrderErrand(w, e, OrderErrandNotFound, now)
		return
	}
	e.VisitedStructureID = ""
	var res any
	err := errors.New("he may not go in")
	if dest.StructureID != nil {
		e.VisitedStructureID = *dest.StructureID
		if messenger := w.Actors[e.MessengerID]; messenger != nil && moveToCanEnter(w, messenger, *dest.StructureID, now) {
			res, err = MoveActor(e.MessengerID, NewStructureEnterDestination(*dest.StructureID), true, now).Fn(w)
		}
	}
	if err != nil {
		res, err = MoveActor(e.MessengerID, dest, true, now).Fn(w)
	}
	if err != nil {
		log.Printf("sim/summon: errand %d messenger cannot reach %q: %v", e.ID, e.TargetID, err)
		failOrderErrand(w, e, OrderErrandNotFound, now)
		return
	}
	e.LegAttemptID = res.(MoveActorResult).MovementAttemptID
	setSummonState(e, summonMessengerToTarget, now)
}

// followOrderBuyer sends the messenger after a buyer who is not where he went, twice at
// most, and then turns him back.
func followOrderBuyer(w *World, e *summonErrand, now time.Time) {
	if e.FollowUps >= orderErrandFollowUps {
		failOrderErrand(w, e, OrderErrandNotFound, now)
		return
	}
	e.FollowUps++
	walkOrderMessengerToBuyer(w, e, now)
}

// handleOrderMessengerStopped sends the messenger on when the building he was to go into
// was shut before he was in it. A business locks when its keeper goes out, and the keeper
// is often the buyer, so without this the errand would wait for its time limit. A buyer
// who is still inside is called on from the door, which no lock can stop.
func handleOrderMessengerStopped(w *World, evt Event) {
	stopped, ok := evt.(*ActorMoveStopped)
	if !ok || stopped.Reason != MoveStoppedInvalidated {
		return
	}
	e, role := errandForArrival(w, stopped.ActorID)
	if e == nil || role != summonRoleMessenger || e.OrderID == 0 || e.State != summonMessengerToTarget || stopped.MovementAttemptID != e.LegAttemptID {
		return
	}
	if buyer := w.Actors[e.TargetID]; buyer != nil && e.VisitedStructureID != "" && buyer.InsideStructureID == e.VisitedStructureID {
		walkOrderMessengerToBuyer(w, e, stopped.At)
		return
	}
	followOrderBuyer(w, e, stopped.At)
}

// orderErrandAtBuyer is the beat where the messenger came to find the buyer.
func orderErrandAtBuyer(w *World, e *summonErrand, now time.Time) {
	o := errandOrder(w, e)
	if o == nil {
		endOrderErrand(w, e, "order_closed", now)
		return
	}
	if orderMessengerCalledAway(w, e) {
		expireOrderErrand(w, e, now)
		return
	}
	buyer, messenger := w.Actors[e.TargetID], w.Actors[e.MessengerID]
	if buyer == nil || (buyer.Kind == KindPC && PCPresenceStale(buyer.LastPCSeenAt, now, PCPresenceStaleAfter(w))) {
		// Gone from the village, or a player who is not in the game.
		failOrderErrand(w, e, OrderErrandNotFound, now)
		return
	}
	if !orderBuyerInReach(e, messenger, buyer) {
		followOrderBuyer(w, e, now)
		return
	}
	if actorAsleepAt(buyer, now) {
		failOrderErrand(w, e, OrderErrandAsleep, now)
		return
	}
	if atCourt(w, buyer) {
		failOrderErrand(w, e, OrderErrandAtCourt, now)
		return
	}
	markFinishedOrders(w, o.SellerID, now)
	if o.GoodsReadyAt == nil {
		failOrderErrand(w, e, OrderErrandGoodsGone, now)
		return
	}
	if OrderIsCarried(w.ItemKinds, o) {
		handOverOrder(w, e, o, buyer, now)
		return
	}
	giveOrderWord(w, e, o, buyer, now)
}

// handOverOrder puts the goods of a paid order in the buyer's hands: out of the maker's
// pack, into the buyer's, and the order is delivered, all in this one step. It is
// deliver_order for a maker who is not there, so it has its own checks in place of that
// tool's "both in one conversation": the messenger has just found the buyer awake and
// within reach (orderErrandAtBuyer), the goods are set by for this order, and no money
// is due (OrderIsCarried).
//
// The closed order is saved at the next checkpoint with the two packs
// (finalizeOrderTerminal). A crash before it brings back the goods in the maker's pack
// and the order open.
func handOverOrder(w *World, e *summonErrand, o *Order, buyer *Actor, now time.Time) {
	seller := w.Actors[o.SellerID]
	if seller == nil {
		endOrderErrand(w, e, "participant_gone", now)
		return
	}
	if err := transferOrderGoods(w, o, seller, []*Actor{buyer}, now); err != nil {
		// The mark was brought up to date a moment ago, so the goods should be there.
		log.Printf("sim/summon: errand %d handover of order %d: %v", e.ID, o.ID, err)
		failOrderErrand(w, e, OrderErrandGoodsGone, now)
		return
	}
	// Closed before anything is said about it: speech and notices run subscribers at
	// once, and none of them may find the goods moved and the order still open.
	o.byMessenger = true
	finalizeOrderTerminal(w, o, OrderStateDelivered, now)
	change := OrderBroughtChange{
		Role:          OrderRoleBuyer,
		MessengerName: targetDisplayName(w, e.MessengerID),
		SellerName:    seller.DisplayName,
		BuyerName:     buyer.DisplayName,
		Goods:         orderGoodsPhrase(w, o),
		Plural:        orderGoodsQty(o) > 1,
	}
	emitSummonSpoke(w, e.MessengerID, buyer.CurrentHuddleID, []ActorID{buyer.ID}, change.Spoken(), now)
	RecordChangeNotice(w, buyer, change, now)
	change.Role = OrderRoleSeller
	RecordChangeNotice(w, seller, change, now)
	for _, f := range []struct {
		of, about ActorID
		kind      InteractionKind
		text      string
	}{
		{o.SellerID, o.BuyerID, InteractionDelivered, fmt.Sprintf("%s carried the %s to %s for me.", change.MessengerName, change.Goods, buyer.DisplayName)},
		{o.BuyerID, o.SellerID, InteractionReceived, fmt.Sprintf("%s sent me the %s I ordered, by %s.", seller.DisplayName, change.Goods, change.MessengerName)},
	} {
		if _, err := RecordInteraction(f.of, f.about, f.kind, f.text, now).Fn(w); err != nil {
			log.Printf("sim/summon: errand %d RecordInteraction %q about %q: %v", e.ID, f.of, f.about, err)
		}
	}
	endOrderErrand(w, e, "handed_over", now)
}

// orderBuyerInReach reports whether the messenger has found the buyer: inside the
// building he came to, or near him outdoors.
func orderBuyerInReach(e *summonErrand, messenger, buyer *Actor) bool {
	if buyer.InsideStructureID != "" {
		return buyer.InsideStructureID == e.VisitedStructureID || buyer.InsideStructureID == messenger.InsideStructureID
	}
	return messenger.Pos.Chebyshev(buyer.Pos) <= orderErrandReachTiles
}

// giveOrderWord tells the buyer that the order is ready. From here the buyer's
// order line says so (WordGivenAt); the notice is the same news once, and wakes them.
func giveOrderWord(w *World, e *summonErrand, o *Order, buyer *Actor, now time.Time) {
	units := orderGoodsQty(o)
	change := OrderReadyChange{
		MessengerName: targetDisplayName(w, e.MessengerID),
		SellerName:    targetDisplayName(w, o.SellerID),
		Goods:         orderGoodsPhrase(w, o),
		Plural:        units > 1,
		Place:         WithDefiniteArticle(structureLabel(w, e.Shop)),
		BalanceDue:    orderBalanceDue(o),
	}
	emitSummonSpoke(w, e.MessengerID, buyer.CurrentHuddleID, []ActorID{buyer.ID}, change.Spoken(buyer.DisplayName), now)
	at := now
	o.WordGivenAt = &at
	RecordChangeNotice(w, buyer, change, now)
	endOrderErrand(w, e, "word_given", now)
}

// orderGoodsPhrase names an order's goods after "the": "shovel", "3 shovels".
func orderGoodsPhrase(w *World, o *Order) string {
	units := orderGoodsQty(o)
	if units > 1 {
		return countGood(w.ItemKinds, o.Item, units)
	}
	return goodNoun(w.ItemKinds, o.Item, 1)
}

// failOrderErrand turns the messenger back to the shop with nothing done. Nothing
// has moved: the goods are the maker's and the order is open. The maker hears of it
// when the messenger is back, or at once when there is no way back.
func failOrderErrand(w *World, e *summonErrand, why OrderErrandFailure, now time.Time) {
	e.Failure = why
	res, err := MoveActor(e.MessengerID, NewStructureVisitDestination(e.Shop), true, now).Fn(w)
	if err != nil {
		tellOrderErrandFailed(w, e, now)
		endOrderErrand(w, e, "failed_"+string(why), now)
		return
	}
	e.LegAttemptID = res.(MoveActorResult).MovementAttemptID
	setSummonState(e, summonMessengerToSummoner, now)
}

// orderErrandBackAtShop: the messenger is back with nothing done.
func orderErrandBackAtShop(w *World, e *summonErrand, now time.Time) {
	seller := w.Actors[e.SummonerID]
	if seller != nil && seller.InsideStructureID == e.Shop && !actorAsleepAt(seller, now) {
		emitSummonSpoke(w, e.MessengerID, seller.CurrentHuddleID, []ActorID{e.SummonerID},
			orderErrandFailedText(e.Failure, targetDisplayName(w, e.TargetID)), now)
	}
	tellOrderErrandFailed(w, e, now)
	endOrderErrand(w, e, "failed_"+string(e.Failure), now)
}

// tellOrderErrandFailed puts the failure on the order, which holds back the next
// offer for a while, and tells the maker as a notice. A closed order needs neither.
func tellOrderErrandFailed(w *World, e *summonErrand, now time.Time) {
	o := errandOrder(w, e)
	if o == nil {
		return
	}
	if e.Failure != OrderErrandGoodsGone { // once he has made more, he can send at once
		o.ErrandFailed, o.ErrandFailedAt = e.Failure, now
	}
	// He may have used the goods himself meanwhile, so look before saying they are there.
	markFinishedOrders(w, o.SellerID, now)
	RecordChangeNotice(w, w.Actors[e.SummonerID], OrderErrandFailedChange{
		MessengerName: targetDisplayName(w, e.MessengerID),
		BuyerName:     targetDisplayName(w, e.TargetID),
		Goods:         orderGoodsPhrase(w, o),
		Plural:        orderGoodsQty(o) > 1,
		Why:           e.Failure,
		GoodsThere:    o.GoodsReadyAt != nil,
		Told:          o.WordGivenAt != nil,
	}, now)
}

// expireOrderErrand ends an order errand at its time limit: a walk that was cut off
// (the lamps called him away) or never ended. Nothing moved.
func expireOrderErrand(w *World, e *summonErrand, now time.Time) {
	if e.Failure == "" {
		e.Failure = OrderErrandLost
	}
	tellOrderErrandFailed(w, e, now)
	endOrderErrand(w, e, "expired", now)
}

// endOrderErrand finishes the errand and sends the messenger home, unless something
// else has him by now (his lamps).
func endOrderErrand(w *World, e *summonErrand, outcome string, now time.Time) {
	finishErrand(w, e, outcome)
	if w.Actors[e.MessengerID] == nil || w.ActiveRoutes[e.MessengerID] != nil {
		return
	}
	if _, err := MoveActor(e.MessengerID, NewPositionDestination(e.MessengerOrigin), true, now).Fn(w); err != nil {
		log.Printf("sim/summon: errand %d messenger %q cannot return home: %v", e.ID, e.MessengerID, err)
	}
}

// orderErrandFailedText is what the messenger says when he is back with nothing done.
func orderErrandFailedText(why OrderErrandFailure, buyerName string) string {
	switch why {
	case OrderErrandAsleep:
		return fmt.Sprintf("%s was asleep, and I did not wake them.", buyerName)
	case OrderErrandAtCourt:
		return fmt.Sprintf("%s was before the court, and I could not speak to them there.", buyerName)
	case OrderErrandGoodsGone:
		return fmt.Sprintf("I had nothing to give %s, for the goods are not here any more.", buyerName)
	}
	return summonRefusalText(buyerName)
}

// OrderReadyChange is the buyer's news that an order is made and waits for them
// (LLM-1362). Goods names it after "the" ("shovel", "3 shovels"); Place is the shop
// with its article ("the Blacksmith").
type OrderReadyChange struct {
	MessengerName string `json:"messenger_name"`
	SellerName    string `json:"seller_name"`
	Goods         string `json:"goods"`
	Plural        bool   `json:"plural"`
	Place         string `json:"place"`
	BalanceDue    int    `json:"balance_due"`
}

func (OrderReadyChange) isNoticeData()    {}
func (OrderReadyChange) Kind() NoticeKind { return NoticeKindOrderReady }

// news is the fact the notice and the messenger's spoken line share.
func (c OrderReadyChange) news() string {
	is, waits := "is", "waits"
	if c.Plural {
		is, waits = "are", "wait"
	}
	return fmt.Sprintf("the %s you ordered %s made, and %s for you at %s", c.Goods, is, waits, c.Place)
}

// Line is the news as the buyer reads it.
func (c OrderReadyChange) Line() string {
	s := fmt.Sprintf("%s brought you word from %s: %s.", c.MessengerName, c.SellerName, c.news())
	if c.BalanceDue > 0 {
		s += fmt.Sprintf(" You have %s still to pay when you collect.", coinsPhrase(c.BalanceDue))
	}
	return s
}

// Spoken is the messenger's line to the buyer. He has no words of his own, so it is
// fixed.
func (c OrderReadyChange) Spoken(buyerName string) string {
	s := fmt.Sprintf("%s, word from %s: %s.", buyerName, c.SellerName, c.news())
	if c.BalanceDue > 0 {
		s += fmt.Sprintf(" There are %s still to pay.", coinsPhrase(c.BalanceDue))
	}
	return s
}

// OrderBroughtChange is the news that a messenger handed a paid order over (LLM-1362),
// for either side. Role is OrderRoleBuyer or OrderRoleSeller.
type OrderBroughtChange struct {
	Role          string `json:"role"`
	MessengerName string `json:"messenger_name"`
	SellerName    string `json:"seller_name"`
	BuyerName     string `json:"buyer_name"`
	Goods         string `json:"goods"`
	// Plural came later (LLM-1686): without omitempty, the notices saved before it are dropped.
	Plural bool `json:"plural,omitempty"`
}

func (OrderBroughtChange) isNoticeData()    {}
func (OrderBroughtChange) Kind() NoticeKind { return NoticeKindOrderBrought }

// Line is the party's sentence. Both end on the deal being closed: a maker who reads a
// handover as open names a price again, and the buyer pays twice (LLM-887).
func (c OrderBroughtChange) Line() string {
	it, was, ordered := "it", "It was", "it was ordered"
	if c.Plural {
		it, was, ordered = "them", "They were", "they were ordered"
	}
	if c.Role == OrderRoleSeller {
		return fmt.Sprintf("%s handed the %s to %s for you. %s paid for when %s, so the deal is settled and nothing more is owed on it.",
			c.MessengerName, c.Goods, c.BuyerName, was, ordered)
	}
	return fmt.Sprintf("%s brought you the %s you ordered from %s, and you have %s now. %s paid for when you ordered %s, so you owe nothing more.",
		c.MessengerName, c.Goods, c.SellerName, it, was, it)
}

// Spoken is the messenger's line as he hands it over.
func (c OrderBroughtChange) Spoken() string {
	return fmt.Sprintf("%s, from %s: here %s the %s you ordered.", c.BuyerName, c.SellerName, isAre(c.Plural), c.Goods)
}

// OrderErrandFailedChange is the maker's news that the messenger came back with
// nothing done (LLM-1362), and why.
type OrderErrandFailedChange struct {
	MessengerName string             `json:"messenger_name"`
	BuyerName     string             `json:"buyer_name"`
	Goods         string             `json:"goods"`
	Plural        bool               `json:"plural"`
	Why           OrderErrandFailure `json:"why"`
	GoodsThere    bool               `json:"goods_there"` // the goods are still in the maker's pack
	Told          bool               `json:"told"`        // the buyer had word of the order before this errand
}

func (OrderErrandFailedChange) isNoticeData()    {}
func (OrderErrandFailedChange) Kind() NoticeKind { return NoticeKindOrderErrandFailed }

// Line is the failure as the maker reads it. It ends on what is still true: where the
// goods are, and whether the buyer knows of them.
func (c OrderErrandFailedChange) Line() string {
	var b strings.Builder
	switch c.Why {
	case OrderErrandAsleep:
		fmt.Fprintf(&b, "%s came back: %s was asleep, and was not woken.", c.MessengerName, c.BuyerName)
	case OrderErrandAtCourt:
		fmt.Fprintf(&b, "%s came back: %s was before the court, where there was no speaking to them.", c.MessengerName, c.BuyerName)
	case OrderErrandGoodsGone:
		fmt.Fprintf(&b, "%s came back with nothing done for %s.", c.MessengerName, c.BuyerName)
	case OrderErrandLost:
		fmt.Fprintf(&b, "%s never got as far as %s.", c.MessengerName, c.BuyerName)
	default:
		fmt.Fprintf(&b, "%s came back without finding %s.", c.MessengerName, c.BuyerName)
	}
	if !c.GoodsThere {
		fmt.Fprintf(&b, " You no longer hold the %s you had set by for them.", c.Goods)
		return b.String()
	}
	fmt.Fprintf(&b, " The %s %s still yours to keep by for them", c.Goods, isAre(c.Plural))
	if !c.Told {
		b.WriteString(", and they do not know yet that the order is made")
	}
	b.WriteString(".")
	return b.String()
}

func isAre(plural bool) string {
	if plural {
		return "are"
	}
	return "is"
}
