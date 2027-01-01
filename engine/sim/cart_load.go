package sim

import (
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
)

// cart_load.go — LLM-1578. Wood is heavy: what a buyer can carry off, and what the
// lumberyard's ox cart brings instead.
//
//	pay_with_item, or a take of a seller's lot
//	   up to an armful     ──▶ an ordinary sale, handed over at once
//	   more than an armful ──▶ from the yard, by a business that buys the good in, or
//	                             firewood for a house that lays it in (LLM-1581):
//	                             a cart load. The accept mints a Ready order with
//	                             CartFee, paid in full. The goods stay in the yard and
//	                             the coins stay with the order, in nobody's purse.
//	                             Delivered, they go to the seller; after cartLoadWaits
//	                             without the cart, all of them go back.
//	                       ──▶ from or by anybody else: refused, with what they can carry
//
// An armful is ItemKindDef.CarryMax (LLM-1658), and every good can have one: the most of it
// that a person carries. It counts what is in his pack already, while he is away from his
// own shop. There nothing is limited: his goods are on the shelf (store.go). So a trip ends
// when he is back at his own place. But goods that the seller does not have with him, on his
// own shelf or still to be made, have to be brought from his shop, so an armful is the most of
// those wherever the buyer stands (LLM-1686). The limit holds for goods that somebody pays with
// too: then the one who is paid carries them off. It does not hold for what is had on the spot,
// for a gift, or for a traveler with a cart.
//
// The fee is part of what the buyer offers: nobody is charged more than they said. It
// is left out wherever the engine learns what the goods themselves cost
// (PayLedgerEntry.GoodsAmount).
//
// Only what the ox cart brings needs an ox cart. In a village without one, more than an
// armful is refused, and a keeper goes twice.

const (
	// CartLoadFee is the part of the price that is for the cart, whatever the load.
	CartLoadFee = 2
	// cartLoadWaits is how long a load may wait for the cart before the buyer gets
	// everything back.
	cartLoadWaits = 48 * time.Hour
)

// LoadVerdict is how a number of units would get from the seller to the buyer.
type LoadVerdict int

const (
	LoadCarried  LoadVerdict = iota // the buyer carries it off
	LoadByCart                      // the seller's ox cart brings it to the buyer's business
	LoadTooMuch                     // more than an armful, and no cart brings it to this buyer
	LoadArmsFull                    // with what they carry already, more than an armful
	LoadOnOrder                     // a cart load of the good is already on order for this buyer
)

// Loads judges loads from the live world or from a snapshot, so that a cue and the gate
// behind it cannot disagree.
type Loads struct {
	carts   map[CartID]*Cart
	kinds   map[ItemKind]*ItemKindDef
	orders  map[OrderID]*Order
	recipes map[ItemKind]*ItemRecipe
	worksAt func(ActorID) StructureID
	policy  func(ActorID) *RestockPolicy
	// carries is what somebody has on him, nothing for a keeper whose shop is no store: his pack is
	// his whole stock, and says nothing of what he carries. atHome reports whether he is at the
	// business that is his.
	carries func(ActorID) Goods
	atHome  func(ActorID) bool
	// house is where somebody's firewood is laid in for the winter, "" for nobody's: a home that
	// has wood of its own, and he keeps none for a trade (laysWoodAtHome).
	house func(ActorID) StructureID
	// spare is how many units of a good a seller has with him to sell: what isCommissionOrder
	// counts.
	spare func(ActorID, ItemKind) int
}

func loadsOfWorld(w *World) Loads {
	return Loads{
		house: func(id ActorID) StructureID {
			a := w.Actors[id]
			if a == nil || a.Kind == KindPC || !w.Settings.HomeWoodEnabled {
				return ""
			}
			return woodHouse(w.VillageObjects, a.HomeStructureID, a.RestockPolicy)
		},
		carts: w.Environment.Carts, kinds: w.ItemKinds, orders: w.Orders, recipes: w.Recipes,
		atHome: func(id ActorID) bool { return atOwnShop(w, w.Actors[id]) },
		spare: func(id ActorID, kind ItemKind) int {
			units, _ := sellerSpareStock(w, w.Actors[id], kind)
			return units
		},
		carries: func(id ActorID) Goods {
			if a := w.Actors[id]; a != nil && (ownShop(w, a) == nil || storeOf(w, a) != nil) {
				return a.Goods
			}
			return Goods{}
		},
		worksAt: func(id ActorID) StructureID {
			if a := w.Actors[id]; a != nil {
				return a.WorkStructureID
			}
			return ""
		},
		policy: func(id ActorID) *RestockPolicy {
			if a := w.Actors[id]; a != nil {
				return a.RestockPolicy
			}
			return nil
		},
	}
}

// LoadsOfSnapshot is the same for perception.
func LoadsOfSnapshot(snap *Snapshot) Loads {
	return Loads{
		house: func(id ActorID) StructureID {
			a := snap.Actors[id]
			if a == nil || a.Kind == KindPC || !snap.HomeWood.On {
				return ""
			}
			return woodHouse(snap.VillageObjects, a.HomeStructureID, a.RestockPolicy)
		},
		carts: snap.Environment.Carts, kinds: snap.ItemKinds, orders: snap.Orders, recipes: snap.Recipes,
		atHome: func(id ActorID) bool { a := snap.Actors[id]; return a != nil && a.AtOwnShop },
		spare: func(id ActorID, kind ItemKind) int {
			a := snap.Actors[id]
			if a == nil {
				return 0
			}
			return SpareQty(a.Goods, SpokenFor(snap.ItemKinds, snap.Recipes, SnapshotBarterHolder(snap, id, a)), kind)
		},
		carries: func(id ActorID) Goods {
			a := snap.Actors[id]
			if a == nil {
				return Goods{}
			}
			if shop := snap.VillageObjects[VillageObjectID(a.WorkStructureID)]; shop != nil && shop.OwnerActorID == id && a.Kind != KindPC && !shop.HasTag(TagStore) {
				return Goods{}
			}
			return a.Goods
		},
		worksAt: func(id ActorID) StructureID {
			if a := snap.Actors[id]; a != nil {
				return a.WorkStructureID
			}
			return ""
		},
		policy: func(id ActorID) *RestockPolicy {
			if a := snap.Actors[id]; a != nil {
				return a.RestockPolicy
			}
			return nil
		},
	}
}

// Armful is the most units of kind that a person carries; ok is false for a good without a
// limit.
func (l Loads) Armful(kind ItemKind) (units int, ok bool) {
	if def := l.kinds[kind]; def != nil && def.CarryMax > 0 {
		return def.CarryMax, true
	}
	return 0, false
}

// HasCarrier reports whether the seller has what brings a load of this good (CarrierOf): it is
// theirs, or that of somebody at the same place.
func (l Loads) HasCarrier(seller ActorID, kind ItemKind) bool {
	at := l.worksAt(seller)
	for _, c := range l.carts {
		// A packhorse without a place of its own goes on no round (yardCarts).
		if c.Kind == CarrierOf(kind).Kind && (c.Kind != CartKindPack || c.Home != nil) && c.Owner != "" && (c.Owner == seller || at != "" && l.worksAt(c.Owner) == at) {
			return true
		}
	}
	return false
}

// woodHouse is the home if it has wood of its own that this resident adds to.
func woodHouse(objects map[VillageObjectID]*VillageObject, home StructureID, policy *RestockPolicy) StructureID {
	if o := objects[VillageObjectID(home)]; home == "" || o == nil || o.HomeWood == nil || policy.Manages(FirewoodItemKind) {
		return ""
	}
	return home
}

// Place is where a load of kind would be brought for this buyer, whoever sells it: to the
// business of somebody who buys it in there, else firewood to the house that lays it in
// (LLM-1581). "" for nowhere. toHouse is true for the second.
func (l Loads) Place(buyer ActorID, kind ItemKind) (place StructureID, toHouse bool) {
	if at := l.worksAt(buyer); at != "" {
		for _, e := range EffectiveBuyEntries(l.recipes, l.policy(buyer)) {
			if e.Item == kind {
				return at, false
			}
		}
	}
	if kind == FirewoodItemKind {
		if home := l.house(buyer); home != "" {
			return home, true
		}
	}
	return "", false
}

// BoundFor is where the cart takes a load that is ordered already: its Place, or, when the
// buyer has none for it any more, the place where they work. "" for nowhere: it lapses.
func (l Loads) BoundFor(o *Order) (place StructureID, toHouse bool) {
	if place, toHouse = l.Place(o.BuyerID, o.Item); place == "" {
		place = l.worksAt(o.BuyerID)
	}
	return place, toHouse
}

// Reaches reports whether the seller's ox cart or packhorse would bring kind to this buyer: to a business
// of theirs that is not the yard's, or to their house.
func (l Loads) Reaches(buyer, seller ActorID, kind ItemKind) bool {
	place, _ := l.Place(buyer, kind)
	return place != "" && place != l.worksAt(seller) && l.HasCarrier(seller, kind)
}

// ArmsLeft is how many more units of kind somebody can carry with what is in his pack; ok is
// false when nothing limits him: a good without a limit, his own shop, or a cart of his own
// that he came with. For a keeper whose shop is no store each deal counts by itself.
func (l Loads) ArmsLeft(id ActorID, kind ItemKind) (units int, ok bool) {
	units, ok = l.Armful(kind)
	if !ok || l.atHome(id) || l.carts[visitorCartID(id)] != nil {
		return 0, false
	}
	return max(units-l.carries(id).Count(kind), 0), true
}

// toCome reports whether a purchase of units would be an order (isCommissionOrder): the seller
// does not have them with him, so they come to the buyer from his shop, off the shelf or made
// there first. Not between two who work at the same place: there they are where they are made.
func (l Loads) toCome(buyer, seller ActorID, kind ItemKind, units int) bool {
	if at := l.worksAt(seller); at != "" && at == l.worksAt(buyer) {
		return false
	}
	return CommissionableKind(l.recipes, l.kinds, l.policy(seller), kind) && l.spare(seller, kind) < units
}

// armsFor is ArmsLeft for a purchase. A buyer in his own shop has a whole armful for goods that
// are still to come: what is in his pack or on his shelf there is not in the way of them.
func (l Loads) armsFor(buyer ActorID, kind ItemKind, toCome bool) (units int, ok bool) {
	if units, ok = l.ArmsLeft(buyer, kind); ok || !toCome || !l.atHome(buyer) {
		return units, ok
	}
	return l.Armful(kind)
}

// ArmsLeftFor is how many units of kind this buyer can have from this seller without the ox
// cart, when they ask for more than an armful; ok is false when nothing limits it.
func (l Loads) ArmsLeftFor(buyer, seller ActorID, kind ItemKind) (units int, ok bool) {
	armful, _ := l.Armful(kind)
	return l.armsFor(buyer, kind, l.toCome(buyer, seller, kind, armful+1))
}

// GatherLoad is how much more of what a store gives somebody can carry off: MaxGatherPerTrip
// when nothing else limits him.
func (l Loads) GatherLoad(id ActorID, row *ObjectRefresh) int {
	if left, limited := l.ArmsLeft(id, ItemKind(strings.TrimSpace(string(row.GatherItem)))); limited {
		return left
	}
	return MaxGatherPerTrip
}

// HandsFull reports whether somebody carries all of kind that he can.
func (l Loads) HandsFull(id ActorID, kind ItemKind) bool {
	left, limited := l.ArmsLeft(id, kind)
	return limited && left == 0
}

// OnOrder is how many units of kind are paid for and still to be brought to this buyer, from any
// seller.
func (l Loads) OnOrder(buyer ActorID, kind ItemKind) int {
	units := 0
	for _, o := range l.orders {
		if o != nil && o.State == OrderStateReady && o.CartFee > 0 && o.BuyerID == buyer && o.Item == kind {
			units += o.Qty
		}
	}
	return units
}

// Judge says how units of kind would get from the seller to the buyer. toCome: he does
// not have them with him (Loads.toCome).
func (l Loads) Judge(buyer, seller ActorID, kind ItemKind, units int, toCome bool) LoadVerdict {
	if AlwaysBrought(kind) && l.Reaches(buyer, seller, kind) {
		switch {
		case units > packhorseKegs:
			return LoadTooMuch
		case l.OnOrder(buyer, kind) > 0:
			return LoadOnOrder
		}
		return LoadByCart
	}
	left, limited := l.armsFor(buyer, kind, toCome)
	if !limited {
		return LoadCarried
	}
	if armful, _ := l.Armful(kind); units > armful {
		switch {
		case !l.Reaches(buyer, seller, kind):
			return LoadTooMuch
		case l.OnOrder(buyer, kind) > 0:
			return LoadOnOrder
		}
		return LoadByCart
	}
	if units > left {
		return LoadArmsFull
	}
	return LoadCarried
}

// JudgeParty is Judge for a purchase of each units for everybody who gets some, the buyer
// alone when consumers is empty. Everybody carries their own (LLM-1658). The first who cannot
// decides, and who says which one. The ox cart comes to the buyer only.
func (l Loads) JudgeParty(buyer, seller ActorID, kind ItemKind, each int, consumers []ActorID) (verdict LoadVerdict, who ActorID) {
	if len(consumers) == 0 {
		consumers = []ActorID{buyer}
	}
	total := math.MaxInt
	if each <= math.MaxInt/len(consumers) {
		total = each * len(consumers)
	}
	toCome := l.toCome(buyer, seller, kind, total)
	for _, id := range consumers {
		verdict := l.Judge(id, seller, kind, each, toCome)
		if id != buyer && (verdict == LoadByCart || verdict == LoadOnOrder) {
			verdict = LoadTooMuch
		}
		if verdict != LoadCarried {
			return verdict, id
		}
	}
	return LoadCarried, buyer
}

// tenderFits reports whether the one who is paid can carry off the goods that the buyer
// pays with. No cart brings those, and none of them is still to come: they are handed over at
// the deal. short is the first good that is too much.
func (l Loads) tenderFits(buyer, seller ActorID, payItems []ItemKindQty) (short ItemKind, ok bool) {
	for _, paid := range payItems {
		if l.Judge(seller, buyer, paid.Kind, paid.Qty, false) != LoadCarried {
			return paid.Kind, false
		}
	}
	return "", true
}

// cartOrderRefusal is why a load cannot be ordered on these terms, "" when it can: an
// order is one good, for its buyer alone, and the price must leave something for it. The
// same for an offer, a lot and the line about a lot.
func cartOrderRefusal(by Carrier, goods int, buyer ActorID, consumerIDs []ActorID, amount int) string {
	switch {
	case goods != 1:
		return fmt.Sprintf("the %s takes an order for one good at a time, on its own.", by.Short)
	case len(consumerIDs) > 1 || len(consumerIDs) == 1 && consumerIDs[0] != buyer:
		return "it goes only to the buyer's own business or house, for the buyer alone."
	case amount <= CartLoadFee:
		return fmt.Sprintf("%s of the price are for the %s, so it must be more than that.", coinCount(CartLoadFee), by.Short)
	}
	return ""
}

// JudgeLot is Judge for a whole lot that a seller has offered this buyer: the first good
// that they could not simply carry off decides.
func (l Loads) JudgeLot(buyer ActorID, q *SceneQuote) LoadVerdict {
	if q.ConsumeNow {
		return LoadCarried
	}
	for _, line := range q.Lines {
		verdict, _ := l.JudgeParty(buyer, q.SellerID, line.ItemKind, line.Qty, q.ConsumerIDs)
		if verdict == LoadByCart && cartOrderRefusal(CarrierOf(line.ItemKind), len(q.Lines), buyer, q.ConsumerIDs, q.Amount) != "" {
			return LoadTooMuch
		}
		if verdict != LoadCarried {
			return verdict
		}
	}
	return LoadCarried
}

// loadWord is what is ordered to be brought, at the head of a sentence.
func loadWord(by Carrier) string {
	if by.Kind == CartKindPack {
		return "a keg for a business"
	}
	return "a load that big"
}

// saleCartFee is the one gate every purchase passes before it is made: it returns the fee
// of a cart load, 0 for goods the buyer carries off, or why the buyer cannot have this
// much. The words name no tool, so a player can read them too.
//
// MUST run inside a Command.Fn.
func saleCartFee(w *World, buyer, seller *Actor, goods []QuoteLine, consumeNow bool, consumerIDs []ActorID, amount int, payItems []ItemKindQty, deposit int) (int, error) {
	loads := loadsOfWorld(w)
	if kind, ok := loads.tenderFits(buyer.ID, seller.ID, payItems); !ok {
		left, _ := loads.ArmsLeft(seller.ID, kind)
		if left == 0 {
			return 0, fmt.Errorf("%s carries all the %s they can. Pay with something else.", seller.DisplayName, goodNoun(w.ItemKinds, kind, 2))
		}
		return 0, fmt.Errorf("%s can carry off only %s for now. Pay with that or less of it.", seller.DisplayName, countGood(w.ItemKinds, kind, left))
	}
	if consumeNow {
		return 0, nil // it is eaten or drunk here
	}
	for _, good := range goods {
		armful, limited := loads.Armful(good.ItemKind)
		if !limited {
			continue
		}
		most, by := countGood(w.ItemKinds, good.ItemKind, armful), CarrierOf(good.ItemKind)
		if AlwaysBrought(good.ItemKind) && loads.Reaches(buyer.ID, seller.ID, good.ItemKind) {
			most = countGood(w.ItemKinds, good.ItemKind, packhorseKegs)
		}
		verdict, who := loads.JudgeParty(buyer.ID, seller.ID, good.ItemKind, good.Qty, consumerIDs)
		if other := w.Actors[who]; verdict != LoadCarried && other != nil && who != buyer.ID {
			left, _ := loads.ArmsLeft(who, good.ItemKind)
			return 0, fmt.Errorf("that is more than %s can carry: %s is the most for them just now.", other.DisplayName, countGood(w.ItemKinds, good.ItemKind, left))
		}
		switch verdict {
		case LoadTooMuch:
			if by.Kind == CartKindPack {
				return 0, fmt.Errorf("that is more than can be had at once: %s is the most. Ask for that or less.", most)
			}
			return 0, fmt.Errorf("that is more than you can carry: %s at a time is the most. Ask for that or less.", most)
		case LoadArmsFull:
			left, _ := loads.ArmsLeft(buyer.ID, good.ItemKind)
			if left == 0 {
				return 0, fmt.Errorf("you carry %s already, and that is all you can manage. Use them, sell them or take them to your own shop before you get more.", countGood(w.ItemKinds, good.ItemKind, buyer.Goods.Count(good.ItemKind)))
			}
			return 0, fmt.Errorf("with the %s that you carry already, you can take only %s more.", countGood(w.ItemKinds, good.ItemKind, buyer.Goods.Count(good.ItemKind)), countGood(w.ItemKinds, good.ItemKind, left))
		case LoadOnOrder:
			onOrder := loads.OnOrder(buyer.ID, good.ItemKind)
			return 0, fmt.Errorf("%s you have already paid for will come to you by the %s. Wait for that load before you order another.", countGood(w.ItemKinds, good.ItemKind, onOrder), by.Name)
		case LoadByCart:
			if len(payItems) > 0 || deposit > 0 {
				return 0, fmt.Errorf("%s comes by the %s, and it is paid in coins, all of it when you order. Offer coins alone, and no deposit.", loadWord(by), by.Name)
			}
			if why := cartOrderRefusal(by, len(goods), buyer.ID, consumerIDs, amount); why != "" {
				return 0, fmt.Errorf("%s comes by the %s: %s", loadWord(by), by.Name, why)
			}
			return CartLoadFee, nil
		}
	}
	return 0, nil
}

// acceptLoadRefusal is why the seller can no longer accept an offer that saleCartFee let
// through when it was made: another sale has been settled since. nil when they can.
//
// MUST run inside a Command.Fn.
func acceptLoadRefusal(w *World, entry *PayLedgerEntry) error {
	if entry.IsGift {
		return nil
	}
	loads := loadsOfWorld(w)
	if kind, ok := loads.tenderFits(entry.BuyerID, entry.SellerID, entry.PayItems); !ok {
		return fmt.Errorf("with what you carry already, that is more %s than you can take — decline_pay it.", goodNoun(w.ItemKinds, kind, 2))
	}
	if entry.ConsumeNow {
		return nil
	}
	for _, good := range entry.SaleLines() {
		if entry.CartFee > 0 {
			// The cart brings it, so it does not matter what they could carry by now, or that
			// they are at home.
			if !loads.Reaches(entry.BuyerID, entry.SellerID, good.ItemKind) || loads.OnOrder(entry.BuyerID, good.ItemKind) > 0 {
				return fmt.Errorf("the %s cannot take this load to them now — decline_pay it.", CarrierOf(good.ItemKind).Name)
			}
			continue
		}
		switch verdict, _ := loads.JudgeParty(entry.BuyerID, entry.SellerID, good.ItemKind, good.Qty, entry.ConsumerIDs); verdict {
		case LoadCarried:
		case LoadArmsFull:
			return errors.New("with what they carry already, that is more than they can take — decline_pay it.")
		default:
			return errors.New("that is more than anybody can carry to them at once — decline_pay it.")
		}
	}
	return nil
}

// preflightCartLoadEntry rejects, before commitPayTransfer moves anything, a cart load
// that its order could not hold. The order holds the coins too, so a load without one
// would be paid for nothing.
func preflightCartLoadEntry(w *World, entry *PayLedgerEntry) error {
	if entry.CartFee == 0 {
		return nil
	}
	if entry.CartFee < 0 || entry.IsGift || entry.ConsumeNow || len(entry.PayItems) > 0 || entry.Amount <= entry.CartFee ||
		cartOrderRefusal(CarrierOf(entry.ItemKind), len(entry.SaleLines()), entry.BuyerID, entry.ConsumerIDs, entry.Amount) != "" {
		return fmt.Errorf("commitPayTransfer: ledger %d is no cart load an order can hold: %+v", entry.ID, *entry)
	}
	if w.Orders == nil || w.Orders[OrderID(entry.ID)] != nil {
		return fmt.Errorf("commitPayTransfer: no room for the order of cart load %d", entry.ID)
	}
	return nil
}

// quoteLoadRefusal is why a seller cannot post a lot: nobody could carry it off, and the
// ox cart takes a load only to somebody who has a business for it. nil when they can.
//
// MUST run inside a Command.Fn.
func quoteLoadRefusal(w *World, sellerID, target ActorID, lines []QuoteLine, consumeNow bool, consumerIDs []ActorID, amount int) error {
	if consumeNow {
		return nil
	}
	loads := loadsOfWorld(w)
	for _, line := range lines {
		if target != "" && AlwaysBrought(line.ItemKind) && loads.Reaches(target, sellerID, line.ItemKind) {
			// The very terms of the purchase (saleCartFee).
			by := CarrierOf(line.ItemKind)
			switch loads.Judge(target, sellerID, line.ItemKind, line.Qty, false) {
			case LoadTooMuch:
				return fmt.Errorf("%s is the most that they can have at once — offer that or less.", countGood(w.ItemKinds, line.ItemKind, packhorseKegs))
			case LoadOnOrder:
				return fmt.Errorf("the %s is already to bring %s one they have paid for — offer another when it is there.", by.Name, actorDisplayName(w, target))
			}
			if why := cartOrderRefusal(by, len(lines), target, consumerIDs, amount); why != "" {
				return fmt.Errorf("%s goes by the %s: %s", loadWord(by), by.Name, why)
			}
			continue
		}
		armful, limited := loads.Armful(line.ItemKind)
		if !limited || line.Qty <= armful || loads.somebodyTakes(w, sellerID, target, consumerIDs, line.ItemKind, line.Qty) {
			continue
		}
		most, by := countGood(w.ItemKinds, line.ItemKind, armful), CarrierOf(line.ItemKind)
		switch {
		case !loads.HasCarrier(sellerID, line.ItemKind):
			return fmt.Errorf("nobody can carry off more than %s at a time — offer that or less.", most)
		case target == "":
			return fmt.Errorf("nobody can carry off more than %s at a time. The %s takes a bigger load to a business or a house that uses it: name that buyer in target_buyer, or offer that or less.", most, by.Name)
		case !loads.Reaches(target, sellerID, line.ItemKind):
			return fmt.Errorf("%s cannot carry off more than %s at a time, and the %s takes a bigger load only to a business or a house that uses it — offer that or less.", actorDisplayName(w, target), most, by.Name)
		case loads.OnOrder(target, line.ItemKind) > 0:
			return fmt.Errorf("the %s is already to bring %s a load they have paid for — offer %s or less until it is there.", by.Name, actorDisplayName(w, target), most)
		}
		if why := cartOrderRefusal(by, len(lines), target, consumerIDs, amount); why != "" {
			return fmt.Errorf("%s goes by the %s: %s", loadWord(by), by.Name, why)
		}
	}
	return nil
}

// somebodyTakes reports whether the one a lot of more than an armful is for can take it without
// the ox cart: everybody named to get some, else the target, else anybody that the seller is
// talking with. A keeper in his own shop buys all that a trader has with him.
func (l Loads) somebodyTakes(w *World, sellerID, target ActorID, consumers []ActorID, kind ItemKind, qty int) bool {
	if len(consumers) > 0 || target != "" {
		verdict, _ := l.JudgeParty(target, sellerID, kind, qty, consumers)
		return verdict == LoadCarried
	}
	seller := w.Actors[sellerID]
	if seller == nil || w.Huddles[seller.CurrentHuddleID] == nil {
		return false
	}
	for id := range w.Huddles[seller.CurrentHuddleID].Members {
		if verdict, _ := l.JudgeParty(id, sellerID, kind, qty, nil); id != sellerID && verdict == LoadCarried {
			return true
		}
	}
	return false
}

// CartLoadTaken is what a seller has committed to when an accept left a load for the ox
// cart, for the result of their call. Plain values only.
type CartLoadTaken struct {
	OrderID   OrderID
	BuyerName string
	Goods     string // "12 firewood"
	Charged   int
	Fee       int
	Place     string // the buyer's business or house, "" when it has no name
	Item      ItemKind
}

// CartLoadTakenFor is CommissionTakenFor for a cart load: it must run in the same Command
// as the accept, after it.
func CartLoadTakenFor(w *World, sellerID ActorID, ledgerID LedgerID) (CartLoadTaken, bool) {
	o := w.Orders[OrderID(ledgerID)]
	if o == nil || o.State != OrderStateReady || o.SellerID != sellerID || o.CartFee == 0 {
		return CartLoadTaken{}, false
	}
	return CartLoadTaken{
		OrderID: o.ID, BuyerName: actorDisplayName(w, o.BuyerID), Goods: countGood(w.ItemKinds, o.Item, o.Qty),
		Charged: orderAmountPaidAtAccept(o), Fee: o.CartFee, Place: loadPlaceName(w, o.BuyerID, o.Item), Item: o.Item,
	}, true
}

// loadPlaceName is the name of the place where a load of kind is brought for a buyer (Loads.Place),
// "" for none.
func loadPlaceName(w *World, buyer ActorID, kind ItemKind) string {
	place, _ := loadsOfWorld(w).BoundFor(&Order{BuyerID: buyer, Item: kind})
	if s := w.Structures[place]; s != nil {
		return s.DisplayName
	}
	return ""
}

// settleCartLoad pays out the coins that a cart load's order has held since the sale: to
// the seller when it is delivered (and the cart's part to whoever brought it) or a court
// closes it, back to the buyer when it lapses.
// The seller has them after a lapse only when the buyer is gone from the village: then
// blocked is true and nobody is told of a refund. With both gone there is no purse left to
// put them in.
//
// MUST be called from inside a Command.Fn, once per order (finalizeOrderTerminal).
func settleCartLoad(w *World, o *Order, terminal OrderState, at time.Time) (refunded int, blocked bool) {
	to := w.Actors[o.SellerID]
	if buyer := w.Actors[o.BuyerID]; buyer != nil && terminal == OrderStateExpired {
		to = buyer
	}
	if to == nil {
		log.Printf("sim/cart_load: buyer and seller of order %d are gone, and its %d coins with them", o.ID, o.Amount)
		return 0, true
	}
	// These coins were in a purse of the village before, so no purse can overflow by them.
	amount := o.Amount
	if driver := w.Actors[o.broughtBy]; driver != nil && terminal == OrderStateDelivered {
		driver.Coins += o.CartFee
		amount -= o.CartFee
		w.RecordCoinPaidForSale(o.SellerID, driver.ID, o.CartFee, at, ServiceOther)
	}
	to.Coins += amount
	if to.ID != o.BuyerID {
		return 0, true
	}
	return o.Amount, false
}

// CartLoadLapsedNarration is either party's line for a load that the ox cart never
// brought. The coins never were in the seller's purse, so all of them went back.
func CartLoadLapsedNarration(role, counterpartyName, lot, carrier string, amount int) string {
	if carrier == "" {
		carrier = oxCartCarrier.Name
	}
	if role == OrderRoleSeller {
		if counterpartyName == "" {
			counterpartyName = "your customer"
		}
		return fmt.Sprintf("The %s never got %s to %s in time, so the %s they paid went back to them.", carrier, lot, counterpartyName, coinCount(amount))
	}
	if counterpartyName == "" {
		counterpartyName = "the yard"
	}
	return fmt.Sprintf("The %s never brought you the %s you paid %s for, so your %s came back to you.", carrier, lot, counterpartyName, coinCount(amount))
}
