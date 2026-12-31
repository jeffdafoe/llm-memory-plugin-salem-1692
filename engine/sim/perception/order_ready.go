package perception

import (
	"fmt"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// order_ready.go — LLM-1362. A made-to-order order that is finished: what its maker
// and its buyer read while it waits to be collected.
//
// Both used to be told to wait for the other, and the goods lapsed on the shelf. Now:
//
//   - the maker reads that the goods are set by, whether the buyer has had word, and
//     until when they keep; and, while he can, that he may send the messenger
//     (send_messenger), who hands over an order that is paid for and only brings word
//     of one with money still due;
//   - the buyer reads nothing new until word reaches them. Then the line says the
//     goods are made, where, and until when, and while the shop is in its hours it
//     is a reason to walk there.
//
// Two older rules stay. The maker's line never names a place to find the absent buyer,
// so he is not sent after them (ZBBS-WORK-373). And a farm owner waiting for shovels
// gets no reason to walk to the smith until there is something to fetch (LLM-518).

// SetByView is the maker's side of a finished order whose buyer is not with him.
type SetByView struct {
	// BuyerIn: the buyer has come into the shop, but the two are not talking yet. Then
	// the line says so, whatever became of any word.
	BuyerIn bool

	// Carried: the messenger would take the goods, not only word (sim.OrderIsCarried).
	Carried bool

	// WordGiven, ErrandOut and Failed say how far it has come to the buyer. Failed holds only until another errand may be offered
	// (sim.OrderErrandRetryDue).
	WordGiven bool
	ErrandOut bool
	Failed    sim.OrderErrandFailure

	// Messenger, when set, is who would go: the maker can send now. The
	// send_messenger tool is offered exactly when an order has it (CanSendMessenger).
	Messenger string

	// Until is when the order lapses ("4 in the afternoon tomorrow"), "" unknown.
	Until string
}

// CollectView is the buyer's side of an order they have had word of.
type CollectView struct {
	Seller string
	Place  string // the shop with its article, "the Blacksmith"
	Until  string // when the order lapses, as SetByView.Until

	// With: the seller is in the buyer's conversation, so they ask for it there.
	With bool
	// AtShop: the buyer is in the shop. SellerIn says whether the seller is too.
	AtShop   bool
	SellerIn bool
	// Walk: the shop is in its hours and nothing speaks against going. The line then
	// carries PlaceID for move_to. Build clears it when something else has the
	// buyer's feet (holdCollectWalks).
	Walk    bool
	PlaceID sim.StructureID
	// Opens is when a shut shop opens ("7 in the morning").
	Opens string
	// FoundShut: the buyer went there not long ago and found nobody.
	FoundShut bool
}

// HasWalk reports whether the line gives a place to walk to.
func (v *CollectView) HasWalk() bool { return v != nil && v.Walk && !v.With && !v.AtShop }

// errand reports whether fetching the goods is what the buyer is about: on the way,
// or there to ask for them. The return-to-post steer holds off meanwhile.
func (v *CollectView) errand() bool {
	return v != nil && (v.With || v.HasWalk() || (v.AtShop && v.Opens == "" && !v.FoundShut))
}

// CanSendMessenger reports whether the maker can send the messenger about this order on
// this turn. The
// one predicate behind the send_messenger instruction and the tool (handlers.gateTools).
func (o OrderView) CanSendMessenger() bool {
	return o.SetBy != nil && o.SetBy.Messenger != "" && !o.HeldForCourt
}

// buildSetBy returns the maker's view of a finished order, or nil when it is not
// finished, its goods are gone from his pack, or its buyer is with him.
func buildSetBy(snap *sim.Snapshot, sellerID sim.ActorID, seller *sim.ActorSnapshot, o *sim.Order, v OrderView) *SetByView {
	if seller == nil || o.GoodsReadyAt == nil || v.AwaitingMake || len(v.AbsentRecipientNames) == 0 {
		return nil
	}
	s := &SetByView{Carried: sim.OrderIsCarried(snap.ItemKinds, o), WordGiven: o.WordGivenAt != nil, Until: keptUntilProse(o.ExpiresAt, snap.PublishedAt, snap.VillageLocation)}
	shop, buyer := seller.WorkStructureID, snap.Actors[o.BuyerID]
	if shop != "" && seller.InsideStructureID == shop && buyer != nil && buyer.InsideStructureID == shop {
		s.BuyerIn = true
		return s
	}
	switch {
	case s.WordGiven && !s.Carried:
		return s // they know, and have to come themselves
	case o.ErrandOut:
		s.ErrandOut = true
		return s
	case !sim.OrderErrandRetryDue(o, snap.PublishedAt):
		s.Failed = o.ErrandFailed
		return s
	}
	if shop == "" || seller.InsideStructureID != shop || seller.MoveDestKind != "" {
		return s // the messenger comes to the shop for it, so he must be there
	}
	if buyer == nil || (seller.CurrentHuddleID != "" && buyer.CurrentHuddleID == seller.CurrentHuddleID) {
		return s
	}
	for _, other := range snap.Orders {
		if other != nil && other.SellerID == sellerID && other.ErrandOut {
			return s // one errand at a time
		}
	}
	s.Messenger = snap.OrderMessenger
	return s
}

// buildCollect returns the buyer's view of an order they have had word of, or nil.
func buildCollect(snap *sim.Snapshot, buyerID sim.ActorID, buyer *sim.ActorSnapshot, o *sim.Order) *CollectView {
	if snap == nil || buyer == nil || o == nil || o.State != sim.OrderStateReady || o.WordGivenAt == nil || o.BuyerID != buyerID {
		return nil
	}
	seller := snap.Actors[o.SellerID]
	if seller == nil || seller.WorkStructureID == "" {
		return nil
	}
	shop := seller.WorkStructureID
	label, _ := sim.ResolveStructureLabel(snap, shop)
	v := &CollectView{
		Seller:    seller.DisplayName,
		Place:     anchorPlace(label, "their shop"),
		PlaceID:   shop,
		Until:     keptUntilProse(o.ExpiresAt, snap.PublishedAt, snap.VillageLocation),
		With:      buyer.CurrentHuddleID != "" && buyer.CurrentHuddleID == seller.CurrentHuddleID,
		AtShop:    buyer.InsideStructureID == shop,
		SellerIn:  seller.InsideStructureID == shop,
		FoundShut: businessRememberedShut(snap, buyer, shop),
	}
	// The posted hours, which the buyer knows. That he closed early or stays open
	// late today they learn at the door, so no clock goes in for that (zero time).
	if snap.LocalMinuteOfDay != nil {
		v.Opens = shopOpens(snapshotKeeperShiftWindows(snap, shop, time.Time{}), *snap.LocalMinuteOfDay)
	}
	v.Walk = v.Opens == "" && !v.FoundShut &&
		// A hired job holds its worker, and a round has the constable: one voice
		// for their feet (LLM-1106, LLM-514).
		!laborHoldsSubject(snap, buyerID) && buyer.RouteLabel != sim.AttrConstable
	return v
}

// shopOpens is when a shop that is out of its posted hours opens next, "" while it is
// in them or they are unknown.
func shopOpens(windows []sim.ShiftWindow, nowMinute int) string {
	next, wait := -1, 1441
	for _, sw := range windows {
		if minuteInWindow(sw.Start, sw.End, nowMinute) {
			return ""
		}
		if w := (sw.Start - nowMinute + 1440) % 1440; sw.Start != sw.End && w < wait {
			next, wait = sw.Start, w
		}
	}
	return sim.ClockHourProse(next)
}

// holdCollectWalks takes the walk out of the buyer's lines when something else has
// their feet: the court, a summons, an evening at the tavern, a broken loop. That the
// goods wait stays; only the going does.
func holdCollectWalks(p *Payload) {
	for i := range p.PendingDeliveriesToMe {
		if c := p.PendingDeliveriesToMe[i].Collect; c != nil {
			c.Walk = false
		}
	}
}

// hasCollectErrand reports whether the subject is about fetching an order.
func hasCollectErrand(p *Payload) bool {
	for _, o := range p.PendingDeliveriesToMe {
		if o.Collect.errand() {
			return true
		}
	}
	return false
}

// hasCollectWalk reports whether an order line gives the subject a place to walk to.
func hasCollectWalk(p *Payload) bool {
	for _, o := range p.PendingDeliveriesToMe {
		if o.Collect.HasWalk() {
			return true
		}
	}
	return false
}

// keptUntilProse names the moment a finished order lapses, in village time: "4 in the
// afternoon", "4 in the afternoon tomorrow", "4 in the afternoon on Friday". "" when
// there is no clock, no deadline, or one too far off to be real (the no-deadline
// sentinel, see maxRenderableExpiryHorizon).
func keptUntilProse(deadline, now time.Time, loc *time.Location) string {
	if deadline.IsZero() || now.IsZero() || deadline.Sub(now) > sim.CommissionOrderWindowMax+24*time.Hour {
		return ""
	}
	if loc == nil {
		loc = time.UTC
	}
	d, n := deadline.In(loc), now.In(loc)
	clock := sim.ClockHourProse(d.Hour()*60 + d.Minute())
	// Whole calendar days apart, counted in UTC so a clock change cannot shift it.
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	switch days := int(day(d).Sub(day(n)) / (24 * time.Hour)); {
	case days <= 0:
		return clock
	case days == 1:
		return clock + " tomorrow"
	default:
		return clock + " on " + d.Weekday().String()
	}
}

// setByClause is the end of the maker's line for a finished order.
func setByClause(o OrderView) string {
	buyer := sanitizeInline(o.BuyerName)
	s := " — made and set by"
	switch v := o.SetBy; {
	case v.BuyerIn:
		s += fmt.Sprintf("; %s is here in your shop", buyer)
	case v.ErrandOut && v.Carried:
		s += fmt.Sprintf("; the messenger is taking it to %s", buyer)
	case v.ErrandOut:
		s += fmt.Sprintf("; the messenger is out with word of it to %s", buyer)
	case v.Failed != "":
		switch v.Failed {
		case sim.OrderErrandAsleep:
			s += fmt.Sprintf("; the messenger found %s asleep", buyer)
		case sim.OrderErrandAtCourt:
			s += fmt.Sprintf("; the messenger found %s before the court", buyer)
		default:
			s += fmt.Sprintf("; the messenger did not reach %s", buyer)
		}
		if !v.WordGiven {
			s += ", so they have had no word of it yet"
		}
	case v.WordGiven:
		s += fmt.Sprintf("; %s has had word of it and can come for it", buyer)
	default:
		s += fmt.Sprintf("; %s is not here and has had no word of it", buyer)
	}
	return s
}

// keptClause says how long a finished order keeps.
func keptClause(until string) string {
	if until == "" {
		return ""
	}
	return fmt.Sprintf(" — it keeps until %s, and then the order lapses", until)
}

// renderSendMessenger writes the send_messenger instruction: what it does for the orders
// that are waiting, and that it is his choice. Nothing when he can send for none.
func renderSendMessenger(b *strings.Builder, orders []OrderView) {
	var messenger string
	carried, word := false, false
	for _, o := range orders {
		if !o.CanSendMessenger() {
			continue
		}
		messenger = sanitizeInline(o.SetBy.Messenger)
		carried = carried || o.SetBy.Carried
		word = word || !o.SetBy.Carried
	}
	if messenger == "" {
		return
	}
	// The rule is sim.OrderIsCarried.
	does := "takes the goods to the buyer and hands them over"
	switch {
	case carried && word:
		does += " if the order is paid for, for the buyer alone and no more than he can carry, and otherwise only brings word that it is ready"
	case word:
		does = "brings the buyer word that it is ready, and they come for it"
	}
	fmt.Fprintf(b, "If you wish, you can send the messenger about a finished order: call send_messenger with the order's number as order_id. %s comes to your shop for it, so you need not leave your work, and it costs you nothing. The messenger %s.\n",
		messenger, does)
}

// renderOrderToCollect writes the buyer's line for an order they have had word of.
func renderOrderToCollect(b *strings.Builder, o OrderView) {
	v := o.Collect
	seller := sanitizeInline(v.Seller)
	// "owes you" first, as on every order line: it keeps who owes whom plain (LLM-512).
	fmt.Fprintf(b, "- #%d: %s owes you %d %s, made and set by for you at %s", uint64(o.ID), seller, o.Qty, o.qtyNoun(), v.Place)
	if v.HasWalk() {
		fmt.Fprintf(b, " (destination: %s)", v.PlaceID)
	}
	if o.BalanceDue > 0 {
		b.WriteString(balanceClause(o, true))
	} else if o.Amount > 0 {
		b.WriteString(" — it is paid for, so you owe nothing more")
	}
	b.WriteString(keptClause(v.Until))
	b.WriteString(".")
	b.WriteString(v.where(seller))
	b.WriteString("\n")
}

// where is the sentence after the facts: where the buyer stands with it now.
func (v *CollectView) where(seller string) string {
	switch {
	case v.With:
		return fmt.Sprintf(" %s is here with you: ask for it.", seller)
	case v.AtShop && v.SellerIn:
		return fmt.Sprintf(" You are there now: ask %s for it.", seller)
	case v.AtShop:
		return fmt.Sprintf(" You are there now, but %s is not in.", seller)
	case v.HasWalk():
		return " Go there with move_to and ask for it."
	case v.FoundShut:
		return " You went there not long ago and found it shut up, no one tending it."
	case v.Opens != "":
		return fmt.Sprintf(" %s opens at %s.", capitalizeFirst(v.Place), v.Opens)
	}
	return ""
}
