package sim

import (
	"fmt"
	"log"
	"slices"
	"time"
)

// lodger_paid_stay.go — LLM-1181. A lodger who has paid for the next night keeps
// the room at checkout. The night they bought is a Ready order, and a Ready order
// normally waits for the keeper's deliver_order. A lodger who holds the room
// already has nothing to be handed, so the room sweep gives them the night itself.

// PaidNightContinuesStay reports whether the lodging order o lengthens a stay of
// lodgerID that ends on the date checkoutDate: they bought it for themselves, it
// starts that night, and it has been neither handed over nor lapsed.
//
// Dates are midnight UTC of a village calendar date (orderDateUTC). The caller
// checks that o is a lodging order and that its seller works at the inn. Exported
// for perception, which must not call this night a room still to be handed over.
func PaidNightContinuesStay(o *Order, lodgerID ActorID, checkoutDate, now time.Time) bool {
	return o != nil && o.State == OrderStateReady && o.BuyerID == lodgerID &&
		slices.Equal(o.ConsumerIDs, []ActorID{lodgerID}) && o.ReadyBy.Equal(checkoutDate) &&
		(o.ExpiresAt.IsZero() || now.Before(o.ExpiresAt))
}

// paidNightFor returns the order that continues lodgerID's stay at inn past
// checkout, or nil. The lowest order id wins when several qualify. MUST run on the
// world goroutine.
func paidNightFor(w *World, lodgerID ActorID, inn StructureID, checkout, now time.Time) *Order {
	date := orderDateUTC(checkout, w.Settings.Location)
	var found *Order
	for _, o := range w.Orders {
		if !PaidNightContinuesStay(o, lodgerID, date, now) || !itemHasCapability(w, o.Item, "lodging") {
			continue
		}
		seller := w.Actors[o.SellerID]
		if seller == nil || seller.WorkStructureID != inn {
			continue
		}
		// An order saved without an expiry never lapses. Its nights can be long over.
		if !ComputeLodgerUntil(o.ReadyBy, o.Qty, w.Settings.LodgingCheckOutHour, w.Settings.Location).After(now) {
			continue
		}
		if found == nil || o.ID < found.ID {
			found = o
		}
	}
	return found
}

// nightLengthensStay reports whether order o is a night its buyer will get without a
// check-in, because they hold a room at the seller's inn up to that night. It answers at
// the sale what ContinuePaidStays does at checkout; perception's orderContinuesStay is
// the same question over a snapshot. MUST run on the world goroutine.
func nightLengthensStay(w *World, o *Order, now time.Time) bool {
	if o == nil {
		return false
	}
	buyer, seller := w.Actors[o.BuyerID], w.Actors[o.SellerID]
	if buyer == nil || seller == nil || seller.WorkStructureID == "" {
		return false
	}
	for _, grant := range buyer.RoomAccess {
		if !IsActiveLedgerGrant(grant, now) {
			continue
		}
		room := findRoom(w, grant.RoomID)
		if room != nil && room.StructureID == seller.WorkStructureID &&
			PaidNightContinuesStay(o, o.BuyerID, orderDateUTC(*grant.ExpiresAt, w.Settings.Location), now) {
			return true
		}
	}
	return false
}

// deferPaidNights moves the night an absent player has paid for one day on, with its
// lapse date, when the free hold moves their checkout one day on. The night then waits
// for their return; left on its own date it would lapse while they are away. A stay
// they have booked straight after it moves too, so that no two fall on one night.
func deferPaidNights(w *World, lodgerID ActorID, inn StructureID, checkout, now time.Time) {
	o := paidNightFor(w, lodgerID, inn, checkout, now)
	if o == nil {
		return
	}
	end := ComputeLodgerUntil(o.ReadyBy, o.Qty, w.Settings.LodgingCheckOutHour, w.Settings.Location)
	deferPaidNights(w, lodgerID, inn, end, now)
	o.ReadyBy = o.ReadyBy.AddDate(0, 0, 1)
	o.ExpiresAt = orderExpiresAt(w, o.Item, o.ReadyBy, now)
	if le := w.PayLedger[o.LedgerID]; le != nil {
		le.ReadyBy = o.ReadyBy
	}
}

// ContinuePaidStaysResult lists the orders whose nights were given this sweep.
type ContinuePaidStaysResult struct {
	Continued []OrderID
}

// ContinuePaidStays returns a Command that lengthens every stay about to end whose
// lodger has paid for the next night (players and villagers alike). No coin moves:
// the night was paid for when it was bought.
//
// It runs in the renewal window, hours before checkout, because at the checkout
// instant itself the grant stops counting at once: the sleep sweep could wake a
// player out of bed before this sweep came round. It runs after RebookLodgersDue, so
// an offline player's free hold comes first and their paid night waits for them.
//
// A grant already past checkout but not swept yet (the engine was down) is picked up
// too. The free hold cannot help there, so an absent player's paid night is used: the
// other outcome is that they lose the room.
func ContinuePaidStays(now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			var result ContinuePaidStaysResult
			for lodgerID, lodger := range w.Actors {
				if lodger == nil {
					continue
				}
				for _, grant := range lodger.RoomAccess {
					if grant == nil || !grant.Active || grant.Source != AccessSourceLedger || grant.ExpiresAt == nil ||
						grant.ExpiresAt.Sub(now) > autoRebookLeadTime {
						continue
					}
					room := findRoom(w, grant.RoomID)
					if room == nil {
						continue
					}
					o := paidNightFor(w, lodgerID, room.StructureID, *grant.ExpiresAt, now)
					if o == nil {
						continue
					}
					if err := continueStay(w, o, lodger, room.StructureID, now); err != nil {
						log.Printf("sim/lodging: paid night of order %d does not continue %q's stay: %v", o.ID, lodgerID, err)
						continue
					}
					result.Continued = append(result.Continued, o.ID)
				}
			}
			return result, nil
		},
	}
}

// continueStay gives the lodger the nights of order o in the room they hold, and
// closes the order.
func continueStay(w *World, o *Order, lodger *Actor, inn StructureID, now time.Time) error {
	seller := w.Actors[o.SellerID]
	if err := transferOrderGoods(w, o, seller, []*Actor{lodger}, now); err != nil {
		return err
	}
	// Set here, not through finalizeOrderTerminal: its OrderDelivered event makes the
	// keeper speak a hand-over line and logs a delivery, and nobody handed anything
	// over. The order and the room grant reach Postgres in the same checkpoint.
	o.State = OrderStateDelivered
	o.DeliveredAt = &now

	nights := "the night"
	if o.Qty > 1 {
		nights = fmt.Sprintf("the %d nights", o.Qty)
	}
	place := "the inn"
	if s := w.Structures[inn]; s != nil && s.DisplayName != "" {
		place = s.DisplayName
	}
	sellerFact := fmt.Sprintf("%s stayed on in their room at %s for %s they had paid me for.", lodger.DisplayName, place, nights)
	buyerFact := fmt.Sprintf("I stayed on in my room at %s for %s I had paid %s for.", place, nights, seller.DisplayName)
	if _, err := RecordInteraction(o.SellerID, o.BuyerID, InteractionDelivered, sellerFact, now).Fn(w); err != nil {
		log.Printf("sim/lodging: RecordInteraction seller→buyer order %d: %v", o.ID, err)
	}
	if _, err := RecordInteraction(o.BuyerID, o.SellerID, InteractionReceived, buyerFact, now).Fn(w); err != nil {
		log.Printf("sim/lodging: RecordInteraction buyer→seller order %d: %v", o.ID, err)
	}
	return nil
}
