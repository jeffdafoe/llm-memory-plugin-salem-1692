package sim

import (
	"fmt"
	"log"
	"time"
)

// booking_lapsed.go — LLM-1013. A lodging booking (an advance nights_stay
// order) that nobody checks in by its deadline — checkout the morning after the
// booked night — lapses in the order sweep like any Ready order:
// settleExpiredOrder refunds the guest out of the keeper's purse (only what the
// purse holds, down to 0; LLM-995), or a deposit stays with the keeper. The
// LLM-993 lapse lines ("never handed over") tell the wrong story for a room, so
// narrateLapsedOrder hands a lodging order here instead.
//
// Each party gets one line: as a change notice (LLM-1012, RecordChangeNotice
// with a BookingLapsedChange), as a `booking_lapsed` action-ring entry, and as a
// durable `booking_lapsed` row for the day note and dream. The lines are
// fault-neutral: a room is checked in by the keeper with the guest present, so
// either side may be why it was never taken up. The lapse usually lands at the
// checkout hour while both may sleep; the notice waits in the inbox for each
// party's next answering turn, which is why it replaced the warrant beat and the
// interim day-long standing line.

// The two sides of a lapsed booking, stamped on the booking_lapsed durable row
// (payload "role") and on the notice.
const (
	BookingRoleGuest  = "guest"
	BookingRoleKeeper = "keeper"
)

// bookingNights phrases the booked stay length for a lapse line: "" for one
// night (the usual booking), " for 3 nights" otherwise.
func bookingNights(nights int) string {
	if nights > 1 {
		return fmt.Sprintf(" for %d nights", nights)
	}
	return ""
}

// BookingLapsedGuestNarration is the guest's line. innName names the keeper's
// inn; keeperName the keeper (for a refund that came up short); amount is the
// coins paid at booking (the deposit when deposit is true); refunded is the
// coins that actually came back (amount on a full refund, less when the keeper
// had spent it), ignored on a forfeit.
func BookingLapsedGuestNarration(innName, keeperName string, nights, amount, refunded int, deposit, forfeited bool) string {
	if innName == "" {
		innName = "the inn"
	}
	if keeperName == "" {
		keeperName = "The keeper"
	}
	lead := fmt.Sprintf("The room you booked at %s%s was never taken up, so the booking lapsed", innName, bookingNights(nights))
	if forfeited {
		return fmt.Sprintf("%s, and your %d-coin deposit stays with the keeper.", lead, amount)
	}
	paid := fmt.Sprintf("the %d coins you paid", amount)
	if deposit {
		paid = fmt.Sprintf("your %d-coin deposit", amount)
	}
	switch {
	case refunded >= amount:
		return fmt.Sprintf("%s, and %s came back to you.", lead, paid)
	case refunded > 0:
		return fmt.Sprintf("%s. %s had already spent part of %s, so only %d coins came back to you.", lead, keeperName, paid, refunded)
	default:
		return fmt.Sprintf("%s. %s had already spent %s, so none of it came back to you.", lead, keeperName, paid)
	}
}

// BookingLapsedKeeperNarration is the keeper's twin. guestName names the guest.
func BookingLapsedKeeperNarration(guestName string, nights, amount, refunded int, deposit, forfeited bool) string {
	if guestName == "" {
		guestName = "A guest"
	}
	lead := fmt.Sprintf("The room %s booked with you%s was never taken up, so the booking lapsed", guestName, bookingNights(nights))
	if forfeited {
		return fmt.Sprintf("%s, and you keep their %d-coin deposit.", lead, amount)
	}
	paid := fmt.Sprintf("the %d coins they paid", amount)
	if deposit {
		paid = fmt.Sprintf("their %d-coin deposit", amount)
	}
	switch {
	case refunded >= amount:
		return fmt.Sprintf("%s, and %s went back to them out of your purse.", lead, paid)
	case refunded > 0:
		return fmt.Sprintf("%s. You had already spent part of %s, so you could give back only the %d coins you had left.", lead, paid, refunded)
	default:
		return fmt.Sprintf("%s. You had already spent %s and your purse was empty, so nothing went back to them.", lead, paid)
	}
}

// narrateLapsedBooking records the lapse notice for both parties of a lodging
// order and writes each one's booking_lapsed ring entry and durable row. Called from
// narrateLapsedOrder, after settleExpiredOrder, so the purses already reflect
// the settlement. Who is told follows the goods lapse exactly: a blocked refund
// (the guest gone, or an overflow) moved no coin and tells nobody; a party who
// is gone is not told, and the survivor gets a fallback name. MUST run on the
// world goroutine.
func narrateLapsedBooking(w *World, o *Order, settled expirySettlement, at time.Time) {
	forfeited, refunded := settled.Forfeited, settled.Refunded
	amount := orderAmountPaidAtAccept(o)
	if amount <= 0 {
		return
	}
	guest := w.Actors[o.BuyerID]
	keeper := w.Actors[o.SellerID]
	if !forfeited && (settled.RefundBlocked || guest == nil) {
		return
	}
	nameOf := func(a *Actor) string {
		if a == nil {
			return ""
		}
		return a.DisplayName
	}
	// The inn is the keeper's place of work, where deliver_order grants the
	// room. With the keeper gone there is no inn to name.
	innName := ""
	if keeper != nil {
		if s := w.Structures[keeper.WorkStructureID]; s != nil {
			innName = s.DisplayName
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
		change := BookingLapsedChange{
			Role:             role,
			InnName:          innName,
			CounterpartyName: counterpartyName,
			Nights:           o.Qty,
			Amount:           amount,
			Refunded:         refunded,
			Deposit:          deposit,
			Forfeited:        forfeited,
		}
		narration := change.Line()
		RecordChangeNotice(w, party, change, at)
		if party.Kind == KindPC { // no turns, so no notice: a letter (LLM-1642)
			title := "Your room booking has lapsed"
			if role == BookingRoleKeeper {
				title = "A room booking with you has lapsed"
			}
			w.SendLetter(party.ID, Letter{Kind: LetterBookingLapsed, Title: title, Body: narration}, at)
		}
		if _, err := AppendActionLogEntry(ActionLogEntry{
			ActorID:          party.ID,
			OccurredAt:       at,
			ActionType:       ActionTypeBookingLapsed,
			Text:             narration,
			CounterpartyName: counterpartyName,
		}).Fn(w); err != nil {
			log.Printf("sim/order: append booking_lapsed for %s (order %d): %v", party.DisplayName, o.ID, err)
		}
		payload := map[string]any{
			"order_id":     uint64(o.ID),
			"item":         string(o.Item),
			"nights":       o.Qty,
			"amount":       amount,
			"refunded":     refunded,
			"deposit":      deposit,
			"forfeited":    forfeited,
			"role":         role,
			"inn":          innName,
			"counterparty": counterpartyName,
			"text":         narration,
		}
		stampLapseCounterpartyID(w, payload, counterparty)
		w.AppendActionLogDurable(DurableActionLogRow{
			ActorID:     party.ID,
			OccurredAt:  at,
			ActionType:  ActionTypeBookingLapsed,
			Payload:     payload,
			SpeakerName: party.DisplayName,
			Source:      "engine",
		})
	}
	tell(keeper, BookingRoleKeeper, guest)
	tell(guest, BookingRoleGuest, keeper)
}
