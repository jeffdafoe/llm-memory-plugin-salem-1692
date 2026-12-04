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

// PaidNightContinuesStay reports whether the lodging order o lengthens the stay of
// lodgerID that ends on the date checkoutDate: they bought it for themselves, it
// has not been handed over, and no unpaid night lies between. An order for a night
// before checkoutDate counts too. That happens to a player whose room was held free
// while they were away (RebookLodgersDue): the night they paid for is still owed.
//
// Dates are midnight UTC of a village calendar date (orderDateUTC). The caller
// checks that o is a lodging order and that its seller works at the inn. Exported
// for perception, which must not call this night a room still to be handed over.
func PaidNightContinuesStay(o *Order, lodgerID ActorID, checkoutDate time.Time) bool {
	return o != nil && o.State == OrderStateReady && o.BuyerID == lodgerID &&
		slices.Equal(o.ConsumerIDs, []ActorID{lodgerID}) && !o.ReadyBy.After(checkoutDate)
}

// paidNightFor returns the order that continues lodgerID's stay at inn past
// checkout, or nil. The earliest night wins when several qualify: it lapses first.
// MUST run on the world goroutine.
func paidNightFor(w *World, lodgerID ActorID, inn StructureID, checkout, now time.Time) *Order {
	date := orderDateUTC(checkout, w.Settings.Location)
	var found *Order
	for _, o := range w.Orders {
		if !PaidNightContinuesStay(o, lodgerID, date) || !itemHasCapability(w, o.Item, "lodging") {
			continue
		}
		seller := w.Actors[o.SellerID]
		if seller == nil || seller.WorkStructureID != inn {
			continue
		}
		if !o.ExpiresAt.IsZero() && !now.Before(o.ExpiresAt) {
			continue // lapsed; the order sweep refunds it
		}
		// A stay that ended while the engine was down is continued only by nights
		// that are not over too.
		until := ComputeLodgerUntil(o.ReadyBy, o.Qty, w.Settings.LodgingCheckOutHour, w.Settings.Location)
		if !checkout.After(now) && !until.After(now) {
			continue
		}
		if found == nil || o.ReadyBy.Before(found.ReadyBy) || (o.ReadyBy.Equal(found.ReadyBy) && o.ID < found.ID) {
			found = o
		}
	}
	return found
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
// an offline player's free hold comes first and their paid night is not spent while
// they are away. A grant already past checkout but not swept yet (the engine was
// down) is picked up too.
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
