package sim

import (
	"errors"
	"fmt"
	"time"
)

// cart_load.go — LLM-1578. Wood is heavy: what a buyer can carry off, and what the
// lumberyard's ox cart brings instead.
//
//	pay_with_item, or a take of a seller's lot
//	   up to an armful     ──▶ an ordinary sale, handed over at once
//	   more than an armful ──▶ from the yard, by a business that buys the good in:
//	                             a cart load. The accept mints a Ready order with
//	                             CartFee, paid in full, and nothing changes hands.
//	                             It lapses after cartLoadWaits and refunds all of it.
//	                       ──▶ from or by anybody else: refused, with what they can carry
//
// The armful holds for every seller, and a buyer gets one from each in an hour, or they
// would just buy twice.
//
// The fee is part of what the buyer offers: nobody is charged more than they said. It
// is left out wherever the engine learns what the goods themselves cost
// (PayLedgerEntry.GoodsAmount).
//
// All of this holds only while the village has an ox cart with an owner. A village
// without a lumberyard sells wood as it always did.

const (
	// CartLoadFee is the part of the price that is for the cart, whatever the load.
	CartLoadFee = 2
	// cartLoadWaits is how long a load may wait for the cart before the buyer gets
	// everything back.
	cartLoadWaits = 48 * time.Hour
	// armfulEvery is how soon a buyer may carry off another armful from one seller.
	armfulEvery = time.Hour
)

// armfuls is the goods with a limit, and how many of each a person carries off at once.
var armfuls = map[ItemKind]int{FirewoodItemKind: 5, BoardItemKind: 2}

// LoadVerdict is how a number of units would get from the seller to the buyer.
type LoadVerdict int

const (
	LoadCarried  LoadVerdict = iota // the buyer carries it off
	LoadByCart                      // the seller's ox cart brings it to the buyer's business
	LoadTooMuch                     // more than an armful, and no cart brings it to this buyer
	LoadArmsFull                    // with what they had from this seller in the last hour, more than an armful
	LoadOnOrder                     // a cart load of the good is already on order for this buyer
)

// Loads judges loads from the live world or from a snapshot, so that a cue and the gate
// behind it cannot disagree.
type Loads struct {
	carts   map[CartID]*Cart
	ledger  map[LedgerID]*PayLedgerEntry
	orders  map[OrderID]*Order
	recipes map[ItemKind]*ItemRecipe
	now     time.Time
	worksAt func(ActorID) StructureID
	policy  func(ActorID) *RestockPolicy
}

func loadsOfWorld(w *World, now time.Time) Loads {
	return Loads{
		carts: w.Environment.Carts, ledger: w.PayLedger, orders: w.Orders, recipes: w.Recipes, now: now,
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
		carts: snap.Environment.Carts, ledger: snap.PayLedger, orders: snap.Orders, recipes: snap.Recipes, now: snap.PublishedAt,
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

// Armful is how many units of kind a person carries off at once; ok is false for a good
// without a limit, and for every good in a village without an ox cart.
func (l Loads) Armful(kind ItemKind) (units int, ok bool) {
	units, ok = armfuls[kind]
	if !ok {
		return 0, false
	}
	for _, c := range l.carts {
		if c.Kind == CartKindOx && c.Owner != "" {
			return units, true
		}
	}
	return 0, false
}

// HasOxCart reports whether the seller's loads go out by ox cart: it is theirs, or that
// of somebody at the same place.
func (l Loads) HasOxCart(seller ActorID) bool {
	at := l.worksAt(seller)
	for _, c := range l.carts {
		if c.Kind == CartKindOx && c.Owner != "" && (c.Owner == seller || at != "" && l.worksAt(c.Owner) == at) {
			return true
		}
	}
	return false
}

// Reaches reports whether the seller's ox cart would bring kind to this buyer: somebody
// who buys it in for a business of their own, not the yard's.
func (l Loads) Reaches(buyer, seller ActorID, kind ItemKind) bool {
	at := l.worksAt(buyer)
	if at == "" || at == l.worksAt(seller) || !l.HasOxCart(seller) {
		return false
	}
	for _, e := range EffectiveBuyEntries(l.recipes, l.policy(buyer)) {
		if e.Item == kind {
			return true
		}
	}
	return false
}

// ArmsLeft is how many units of kind the buyer can still carry off from the seller
// within the hour; ok as for Armful.
func (l Loads) ArmsLeft(buyer, seller ActorID, kind ItemKind) (units int, ok bool) {
	units, ok = l.Armful(kind)
	if !ok {
		return 0, false
	}
	// Settled entries stay in the ledger for an hour at least
	// (effectivePayLedgerTerminalRetention).
	for _, e := range l.ledger {
		if e == nil || e.State != PayLedgerStateAccepted || e.IsGift || e.CartFee > 0 ||
			e.BuyerID != buyer || e.SellerID != seller || !e.ResolvedAt.After(l.now.Add(-armfulEvery)) {
			continue
		}
		for _, line := range e.SaleLines() {
			if line.ItemKind == kind {
				units -= line.Qty * effectivePayConsumerCount(e.ConsumerIDs)
			}
		}
	}
	return max(units, 0), true
}

// OnOrder is how many units of kind the ox cart is still to bring this buyer, from any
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

// Judge says how units of kind would get from the seller to the buyer.
func (l Loads) Judge(buyer, seller ActorID, kind ItemKind, units int) LoadVerdict {
	armful, limited := l.Armful(kind)
	if !limited {
		return LoadCarried
	}
	if units > armful {
		switch {
		case !l.Reaches(buyer, seller, kind):
			return LoadTooMuch
		case l.OnOrder(buyer, kind) > 0:
			return LoadOnOrder
		}
		return LoadByCart
	}
	if left, _ := l.ArmsLeft(buyer, seller, kind); units > left {
		return LoadArmsFull
	}
	return LoadCarried
}

// saleCartFee is the one gate every purchase passes before it is made: it returns the fee
// of a cart load, 0 for goods the buyer carries off, or why the buyer cannot have this
// much. The words name no tool, so a player can read them too.
//
// MUST run inside a Command.Fn.
func saleCartFee(w *World, buyer, seller *Actor, goods []QuoteLine, consumerIDs []ActorID, amount int, payItems []ItemKindQty, deposit int, at time.Time) (int, error) {
	loads := loadsOfWorld(w, at)
	people := effectivePayConsumerCount(consumerIDs)
	for _, good := range goods {
		armful, limited := loads.Armful(good.ItemKind)
		if !limited {
			continue
		}
		most := countGood(w.ItemKinds, good.ItemKind, armful)
		// Many hands do not make it lighter: the buyer's party has one armful together.
		// The caller has guarded the product against overflow.
		switch loads.Judge(buyer.ID, seller.ID, good.ItemKind, good.Qty*people) {
		case LoadTooMuch:
			return 0, fmt.Errorf("that is more than you can carry: %s at a time is the most. Ask for that or less.", most)
		case LoadArmsFull:
			left, _ := loads.ArmsLeft(buyer.ID, seller.ID, good.ItemKind)
			if left == 0 {
				return 0, fmt.Errorf("you have only just carried off %s from %s, and that is all you can manage for now. Come back in an hour for more.", most, seller.DisplayName)
			}
			return 0, fmt.Errorf("with what you had from %s within the hour, you can carry only %s more for now.", seller.DisplayName, countGood(w.ItemKinds, good.ItemKind, left))
		case LoadOnOrder:
			onOrder := loads.OnOrder(buyer.ID, good.ItemKind)
			return 0, fmt.Errorf("%s you have already paid for will come to you by the ox cart. Wait for that load before you order another.", countGood(w.ItemKinds, good.ItemKind, onOrder))
		case LoadByCart:
			switch {
			case len(goods) > 1:
				return 0, fmt.Errorf("%s is more than you can carry, so it would come by the ox cart, and the cart takes an order for one good at a time. Ask for it on its own.", countGood(w.ItemKinds, good.ItemKind, good.Qty*people))
			case people != 1 || len(consumerIDs) == 1 && consumerIDs[0] != buyer.ID:
				return 0, errors.New("a load that big comes by the ox cart, and only to the buyer's own business. Buy it for yourself alone.")
			case len(payItems) > 0 || deposit > 0:
				return 0, errors.New("a load that big comes by the ox cart, and it is paid in coins, all of it when you order. Offer coins alone, and no deposit.")
			case amount <= CartLoadFee:
				return 0, fmt.Errorf("a load that big comes by the ox cart, and %s of what you pay are for the cart. Offer more than that.", coinCount(CartLoadFee))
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
func acceptLoadRefusal(w *World, entry *PayLedgerEntry, at time.Time) error {
	if entry.IsGift {
		return nil
	}
	loads := loadsOfWorld(w, at)
	want := LoadCarried
	if entry.CartFee > 0 {
		want = LoadByCart
	}
	for _, good := range entry.SaleLines() {
		if _, limited := loads.Armful(good.ItemKind); !limited && entry.CartFee == 0 {
			continue
		}
		if loads.Judge(entry.BuyerID, entry.SellerID, good.ItemKind, good.Qty*effectivePayConsumerCount(entry.ConsumerIDs)) == want {
			continue
		}
		if want == LoadByCart {
			return errors.New("the ox cart cannot take this load to them now — decline_pay it.")
		}
		return errors.New("they have carried off all they can from you for now — decline_pay it; in an hour they can have more.")
	}
	return nil
}

// preflightCartLoadEntry rejects, before commitPayTransfer moves anything, a cart load
// that its order could not hold: an order is one good for one buyer, and a lapse gives
// back coins only.
func preflightCartLoadEntry(entry *PayLedgerEntry) error {
	if entry.CartFee == 0 {
		return nil
	}
	if entry.CartFee < 0 || entry.IsGift || entry.ConsumeNow || len(entry.Lines) > 0 || len(entry.PayItems) > 0 || entry.Amount <= entry.CartFee ||
		len(entry.ConsumerIDs) > 1 || len(entry.ConsumerIDs) == 1 && entry.ConsumerIDs[0] != entry.BuyerID {
		return fmt.Errorf("commitPayTransfer: ledger %d is no cart load an order can hold: %+v", entry.ID, *entry)
	}
	return nil
}

// quoteLoadRefusal is why a seller cannot post a lot: nobody could carry it off, and the
// ox cart takes a load only to somebody who has a business for it. nil when they can.
//
// MUST run inside a Command.Fn.
func quoteLoadRefusal(w *World, sellerID, target ActorID, lines []QuoteLine, people int, at time.Time) error {
	loads := loadsOfWorld(w, at)
	for _, line := range lines {
		armful, limited := loads.Armful(line.ItemKind)
		if !limited || line.Qty*people <= armful {
			continue
		}
		most := countGood(w.ItemKinds, line.ItemKind, armful)
		switch {
		case !loads.HasOxCart(sellerID):
			return fmt.Errorf("nobody can carry off more than %s at a time — offer that or less.", most)
		case target == "":
			return fmt.Errorf("nobody can carry off more than %s at a time. The ox cart takes a bigger load to a business that uses it: name that buyer in target_buyer, or offer that or less.", most)
		case !loads.Reaches(target, sellerID, line.ItemKind):
			return fmt.Errorf("%s cannot carry off more than %s at a time, and the ox cart takes a bigger load only to a business that uses it — offer that or less.", actorDisplayName(w, target), most)
		case loads.OnOrder(target, line.ItemKind) > 0:
			return fmt.Errorf("the ox cart is already to bring %s a load they have paid for — offer %s or less until it is there.", actorDisplayName(w, target), most)
		case len(lines) > 1 || people > 1:
			return errors.New("the ox cart takes an order for one good, to one buyer — offer it on its own, without consumers.")
		}
	}
	return nil
}

// CartLoadTaken is what a seller has committed to when an accept left a load for the ox
// cart, for the result of their call. Plain values only.
type CartLoadTaken struct {
	OrderID   OrderID
	BuyerName string
	Goods     string // "12 firewood"
	Charged   int
	Fee       int
	Place     string // the buyer's business, "" when it has no name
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
		Charged: orderAmountPaidAtAccept(o), Fee: o.CartFee, Place: workplaceName(w, o.BuyerID),
	}, true
}

// workplaceName is the name of the place where somebody works, "" for none.
func workplaceName(w *World, id ActorID) string {
	a := w.Actors[id]
	if a == nil {
		return ""
	}
	if s := w.Structures[a.WorkStructureID]; s != nil {
		return s.DisplayName
	}
	return ""
}

// CartLoadLapsedNarration is either party's line for a load that the ox cart never
// brought. It is never the buyer's fault, so there is no forfeit.
func CartLoadLapsedNarration(role, counterpartyName, lot string, amount, refunded int) string {
	if role == OrderRoleSeller {
		if counterpartyName == "" {
			counterpartyName = "your customer"
		}
		why := fmt.Sprintf("The ox cart never got %s to %s in time", lot, counterpartyName)
		switch {
		case refunded >= amount:
			return fmt.Sprintf("%s, so the %s they paid went back to them out of your purse.", why, coinCount(amount))
		case refunded > 0:
			return fmt.Sprintf("%s. You had already spent the %s they paid, so you could give back only the %d you had left.", why, coinCount(amount), refunded)
		default:
			return fmt.Sprintf("%s. You had already spent the %s they paid and your purse was empty, so nothing went back to them.", why, coinCount(amount))
		}
	}
	if counterpartyName == "" {
		counterpartyName = "the yard"
	}
	why := fmt.Sprintf("The ox cart never brought you the %s you paid %s for", lot, counterpartyName)
	switch {
	case refunded >= amount:
		return fmt.Sprintf("%s, so your %s came back to you.", why, coinCount(amount))
	case refunded > 0:
		return fmt.Sprintf("%s. %s had already spent your %s, so only %d came back to you.", why, counterpartyName, coinCount(amount), refunded)
	default:
		return fmt.Sprintf("%s. %s had already spent your %s, so none of it came back to you.", why, counterpartyName, coinCount(amount))
	}
}
