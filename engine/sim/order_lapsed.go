package sim

import (
	"fmt"
	"log"
	"time"
)

// order_lapsed.go — LLM-993. When a Ready order expires, settleExpiredOrder
// moves coins with neither party's turn in flight: a refund takes the buyer's
// payment back out of the seller's purse (only what the purse holds, down to 0,
// if he has already spent it — LLM-995), a forfeit lets the seller keep a
// deposit. Before this, nothing carried the outcome into perception: the
// seller's purse was simply lower the next morning (live 2026-11-22: Ezekiel
// Crane woke at -31 coins, believing the order records were "a record-keeping
// error on someone's part").
//
// narrateLapsedOrder gives each party one line as a change notice (LLM-1012,
// RecordChangeNotice with an OrderLapsedChange), which waits for that party's
// next answering turn even when the sweep lands while it sleeps, plus an
// `order_lapsed` ring entry and a durable `order_lapsed` row, so a stateful
// NPC's day note and dream carry it too. A lodging booking gets its own lines instead ("never taken
// up"), from narrateLapsedBooking in booking_lapsed.go (LLM-1013): "never
// handed over" would tell the wrong story for a room.

// OrderLapsedSellerNarration is the seller's line. lot names the goods with
// their count ("5 shovels"); amount is the coins the buyer paid at accept (the
// deposit for a partial-payment commission, else the full price). refunded is
// the coins that actually went back: amount on a full refund, less when the
// seller had spent it (LLM-995), ignored on a forfeit.
func OrderLapsedSellerNarration(buyerName, lot string, amount, refunded int, deposit, forfeited bool) string {
	if buyerName == "" {
		buyerName = "Your customer"
	}
	if forfeited {
		return fmt.Sprintf("%s never came for the %s you made to order, so you keep their %d-coin deposit, and the goods are back on your shelf to sell.",
			buyerName, lot, amount)
	}
	paid := fmt.Sprintf("the %d coins they paid", amount)
	if deposit {
		paid = fmt.Sprintf("their %d-coin deposit", amount)
	}
	switch {
	case refunded >= amount:
		return fmt.Sprintf("%s's order for %s ran out of time before you handed it over, so %s went back to them out of your purse.",
			buyerName, lot, paid)
	case refunded > 0:
		return fmt.Sprintf("%s's order for %s ran out of time before you handed it over. You had already spent %s, so you could give back only the %d coins you had left.",
			buyerName, lot, paid, refunded)
	default:
		return fmt.Sprintf("%s's order for %s ran out of time before you handed it over. You had already spent %s and your purse was empty, so nothing went back to them.",
			buyerName, lot, paid)
	}
}

// OrderLapsedBuyerNarration is the buyer's twin.
func OrderLapsedBuyerNarration(sellerName, lot string, amount, refunded int, deposit, forfeited bool) string {
	if sellerName == "" {
		sellerName = "The seller"
	}
	if forfeited {
		return fmt.Sprintf("You never collected the %s you ordered from %s, so your %d-coin deposit is forfeit.",
			lot, sellerName, amount)
	}
	paid := fmt.Sprintf("your %d coins", amount)
	if deposit {
		paid = fmt.Sprintf("your %d-coin deposit", amount)
	}
	switch {
	case refunded >= amount:
		return fmt.Sprintf("%s never handed over the %s you paid for in time, so %s came back to you.",
			sellerName, lot, paid)
	case refunded > 0:
		return fmt.Sprintf("%s never handed over the %s you paid for in time, and had already spent %s, so only %d coins came back to you.",
			sellerName, lot, paid, refunded)
	default:
		return fmt.Sprintf("%s never handed over the %s you paid for in time, and had already spent %s, so none of it came back to you.",
			sellerName, lot, paid)
	}
}

// WrightOrderLapsedNarration is either party's line for a wright's service order
// that closed undone (LLM-1092). place names the business ("the Blacksmith").
// A service order is always refunded (never forfeit), so the lines differ only in
// why it closed and how much of the payment came back. role is OrderRoleSeller
// (the wright) or OrderRoleBuyer (the owner).
func WrightOrderLapsedNarration(role, counterpartyName, place string, amount, refunded int, deposit, notNeeded bool) string {
	if place == "" {
		place = "the business"
	}
	if role == OrderRoleSeller {
		if counterpartyName == "" {
			counterpartyName = "Your customer"
		}
		paid := fmt.Sprintf("the %d coins they paid", amount)
		if deposit {
			paid = fmt.Sprintf("their %d-coin deposit", amount)
		}
		why := fmt.Sprintf("%s's order for your work on %s ran out of time before you did it", counterpartyName, place)
		if notNeeded {
			why = fmt.Sprintf("%s no longer needed the work you were paid for on %s", counterpartyName, place)
		}
		switch {
		case refunded >= amount:
			return fmt.Sprintf("%s, so %s went back to them out of your purse.", why, paid)
		case refunded > 0:
			return fmt.Sprintf("%s. You had already spent %s, so you could give back only the %d coins you had left.", why, paid, refunded)
		default:
			return fmt.Sprintf("%s. You had already spent %s and your purse was empty, so nothing went back to them.", why, paid)
		}
	}
	if counterpartyName == "" {
		counterpartyName = "The wright"
	}
	paid := fmt.Sprintf("your %d coins", amount)
	if deposit {
		paid = fmt.Sprintf("your %d-coin deposit", amount)
	}
	why := fmt.Sprintf("%s never did the work you paid for on %s in time", counterpartyName, place)
	if notNeeded {
		why = fmt.Sprintf("The work you paid %s for on %s was no longer needed", counterpartyName, place)
	}
	switch {
	case refunded >= amount:
		return fmt.Sprintf("%s, so %s came back to you.", why, paid)
	case refunded > 0:
		return fmt.Sprintf("%s, and %s had already spent %s, so only %d coins came back to you.", why, counterpartyName, paid, refunded)
	default:
		return fmt.Sprintf("%s, and %s had already spent %s, so none of it came back to you.", why, counterpartyName, paid)
	}
}

// narrateLapsedOrder records the lapsed-order notice for both parties and writes
// each one's `order_lapsed` ring entry and durable row. Called from finalizeOrderTerminal after
// settleExpiredOrder, so the purses already reflect the settlement; settled is
// what that settlement did. MUST run on the world goroutine.
func narrateLapsedOrder(w *World, o *Order, settled expirySettlement, at time.Time) {
	forfeited, refunded := settled.Forfeited, settled.Refunded
	if o == nil {
		return
	}
	if itemHasCapability(w, o.Item, "lodging") {
		narrateLapsedBooking(w, o, settled, at)
		return
	}
	amount := orderAmountPaidAtAccept(o)
	if amount <= 0 {
		return
	}
	buyer := w.Actors[o.BuyerID]
	seller := w.Actors[o.SellerID]
	// Say only what the settlement did. A blocked refund (the buyer gone from the
	// world, or a credit that would overflow; refundOrderPayment) moved no coin,
	// so there is nothing true to tell either side — in particular not that the
	// seller had spent it. A forfeit needs the seller (it requires his stock),
	// and stands whether or not the buyer is still here. A party who is gone is
	// not told; the survivor is, with a fallback name if the other party's actor
	// is gone.
	if !forfeited && (settled.RefundBlocked || buyer == nil) {
		return
	}
	nameOf := func(a *Actor) string {
		if a == nil {
			return ""
		}
		return a.DisplayName
	}
	units := o.Qty
	if n := len(o.ConsumerIDs); n > 1 {
		units = o.Qty * n
	}
	lot := inputCountPhrase(w, o.Item, units)
	// LLM-1092: a wright's service order names the business the work was for,
	// not a count of goods.
	_, service := wrightServiceFor(w, o.Item)
	if service {
		lot = ""
		if obj := OwnedWearableStall(w.VillageObjects, o.BuyerID); obj != nil {
			lot = WithDefiniteArticle(sourceActivityObjectName(w, obj))
		}
	}
	deposit := o.Deposit > 0 && o.Deposit < o.Amount
	tell := func(party *Actor, role string, counterparty *Actor) {
		if party == nil {
			return
		}
		counterpartyName := nameOf(counterparty)
		// The notice and the rows carry the same sentence: Line() renders
		// through the narration functions the rows' text comes from.
		change := OrderLapsedChange{
			Role:             role,
			Lot:              lot,
			CounterpartyName: counterpartyName,
			Amount:           amount,
			Refunded:         refunded,
			Deposit:          deposit,
			Forfeited:        forfeited,
			Service:          service,
			NotNeeded:        service && o.notNeeded,
			ByCart:           o.CartFee > 0,
			Carrier:          carrierOfLoad(o),
		}
		narration := change.Line()
		RecordChangeNotice(w, party, change, at)
		if party.Kind == KindPC { // no turns, so no notice: a letter (LLM-1642)
			title := "Your order has lapsed"
			if role == OrderRoleSeller {
				title = "An order that you took has lapsed"
			}
			w.SendLetter(party.ID, Letter{Kind: LetterOrderLapsed, Title: title, Body: narration}, at)
		}
		if _, err := AppendActionLogEntry(ActionLogEntry{
			ActorID:          party.ID,
			OccurredAt:       at,
			ActionType:       ActionTypeOrderLapsed,
			Text:             narration,
			CounterpartyName: counterpartyName,
		}).Fn(w); err != nil {
			log.Printf("sim/order: append order_lapsed for %s (order %d): %v", party.DisplayName, o.ID, err)
		}
		payload := map[string]any{
			"order_id":     uint64(o.ID),
			"item":         string(o.Item),
			"qty":          units,
			"amount":       amount,
			"refunded":     refunded,
			"deposit":      deposit,
			"forfeited":    forfeited,
			"counterparty": counterpartyName,
			"text":         narration,
			// LLM-1101: the magistrates' court record (court/render.go) builds a
			// third-person line from these, since `text` speaks to this party
			// as "you". lot is the goods with their count, or for a wright's
			// service the business the work was for ("" when none is known).
			"role": role,
			"lot":  lot,
		}
		if service {
			payload["service"] = true
			payload["not_needed"] = o.notNeeded
		}
		stampLapseCounterpartyID(w, payload, counterparty)
		w.AppendActionLogDurable(DurableActionLogRow{
			ActorID:     party.ID,
			OccurredAt:  at,
			ActionType:  ActionTypeOrderLapsed,
			Payload:     payload,
			SpeakerName: party.DisplayName,
			Source:      "engine",
		})
	}
	tell(seller, OrderRoleSeller, buyer)
	tell(buyer, OrderRoleBuyer, seller)
}

// stampLapseCounterpartyID puts the other party's actor id on an order_lapsed
// or booking_lapsed payload (LLM-1097). The magistrates' paired read
// (repo/pg loadDealingsBetweenSQL) finds a lapse row by this id, and by the
// `counterparty` name for a row written before the id was stamped. A party who
// is gone gets no id (and its name is "", so nothing matches). A visitor gets
// no id either: the paired read pairs residents and players, whom the court
// hears, and never a traveler (courtCanHear) — the same rule
// RecordPassiveSettlement follows. It gets `counterparty_visitor` instead, so
// the paired read does not take the visitor's row for a resident of the same
// name through the name fallback.
func stampLapseCounterpartyID(w *World, payload map[string]any, counterparty *Actor) {
	if counterparty == nil {
		return
	}
	if isVisitorParty(w, counterparty.ID) {
		payload["counterparty_visitor"] = true
		return
	}
	payload["counterparty_actor_id"] = string(counterparty.ID)
}
