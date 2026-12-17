package sim

import (
	"log"
	"math"
	"sort"
	"time"
)

// order_finished.go — LLM-1362. When a made-to-order order becomes FINISHED: the
// seller holds all its goods, so it only waits for the buyer.
//
// Before this, nothing marked that moment. The buyer's line read the same before
// and after the goods were made, the deadline set at payment did not move, and a
// shovel that was ready by mid-morning could lapse on the shelf that night with
// its buyer never told (live 2026-12-13, order 18215).
//
// Order.GoodsReadyAt records it. It is saved with the order, so a restart neither
// forgets it nor takes the order for newly finished and moves the deadline again.

// markFinishedOrders brings GoodsReadyAt up to date for every goods order one
// seller has open, or for all sellers when sellerID is "". It stamps the orders
// his stock now covers and gives each one its collection time
// (finishedOrderDeadline), and clears the stamp of an order whose goods are gone
// again (he used the nails himself).
//
// Stock is dealt out per good: orders already finished keep their units, then the
// others take theirs oldest first, stopping at the first that cannot be filled —
// the same queue commissionUnitsToForge sizes the deadline by.
//
// Run when a batch lands, and on every order sweep, because goods also arrive in
// other ways (bought, given, or freed when another order closes). Idempotent.
// MUST run on the world goroutine.
func markFinishedOrders(w *World, sellerID ActorID, now time.Time) {
	type shelf struct {
		seller ActorID
		item   ItemKind
	}
	open := map[shelf][]*Order{}
	for _, o := range w.Orders {
		if o == nil || o.State != OrderStateReady || (sellerID != "" && o.SellerID != sellerID) {
			continue
		}
		if !isGoodsOrder(w, o) {
			continue
		}
		k := shelf{o.SellerID, o.Item}
		open[k] = append(open[k], o)
	}
	for k, orders := range open {
		seller := w.Actors[k.seller]
		if seller == nil {
			continue
		}
		sort.Slice(orders, func(i, j int) bool { return orders[i].ID < orders[j].ID })
		stock := seller.Inventory[k.item]
		for _, o := range orders {
			if o.GoodsReadyAt == nil {
				continue
			}
			if need := orderGoodsQty(o); need <= stock {
				stock -= need
				continue
			}
			o.GoodsReadyAt = nil
			log.Printf("sim/order: order %d is no longer finished — seller %q does not hold its %s any more", o.ID, o.SellerID, o.Item)
		}
		for _, o := range orders {
			if o.GoodsReadyAt != nil {
				continue
			}
			need := orderGoodsQty(o)
			if need > stock {
				break
			}
			stock -= need
			at := now
			o.GoodsReadyAt = &at
			if until := finishedOrderDeadline(w, seller, now); !o.ExpiresAt.IsZero() && o.ExpiresAt.Before(until) {
				if o.AgreedExpiresAt == nil {
					agreed := o.ExpiresAt
					o.AgreedExpiresAt = &agreed
				}
				o.ExpiresAt = until
			}
			log.Printf("sim/order: order %d is finished — seller %q holds its %s for buyer %q until %s",
				o.ID, o.SellerID, o.Item, o.BuyerID, o.ExpiresAt.UTC().Format(time.RFC3339))
		}
	}
}

// isGoodsOrder reports whether an order is for goods handed over, with a sane
// shape: not a room, not mending, not a wright's work on site. A Ready one is in
// practice always made to order; anything in stock is handed over when it is paid.
func isGoodsOrder(w *World, o *Order) bool {
	return orderGoodsQty(o) != math.MaxInt &&
		!itemHasCapability(w, o.Item, "service") && !itemHasCapability(w, o.Item, "lodging")
}

// orderGoodsQty is the goods an order owes across every recipient. A malformed
// order reads as MaxInt, which no stock can cover.
func orderGoodsQty(o *Order) int {
	if o == nil || o.Qty <= 0 || len(o.ConsumerIDs) == 0 || o.Qty > math.MaxInt/len(o.ConsumerIDs) {
		return math.MaxInt
	}
	return o.Qty * len(o.ConsumerIDs)
}

// OrderExpiryKnownToBuyer is the deadline the buyer may be shown: the order's own once
// they have had word that it is ready, else the one they placed it with. Zero when
// that one has passed, since the order did not lapse at it and they do not know why.
func OrderExpiryKnownToBuyer(o *Order, now time.Time) time.Time {
	if o.WordGivenAt != nil || o.AgreedExpiresAt == nil {
		return o.ExpiresAt
	}
	if !now.Before(*o.AgreedExpiresAt) {
		return time.Time{}
	}
	return *o.AgreedExpiresAt
}

// finishedOrderDeadline is the earliest a finished order may lapse: closing time
// on the first day the seller opens at or after now. Jeff's rule (LLM-1362): one
// full shop day, by the posted hours. Closing early that day does not move it.
// A seller with no usable hours gets a plain day.
func finishedOrderDeadline(w *World, seller *Actor, now time.Time) time.Time {
	start, end, ok := effectiveShiftWindow(w, seller)
	if !ok || start == end {
		return now.Add(24 * time.Hour)
	}
	loc := w.Settings.Location
	if loc == nil {
		loc = time.UTC
	}
	// Built from calendar days, not by adding 24 hours, so the hours stay right
	// across a daylight-saving change (see shiftEndInstant).
	local := now.In(loc)
	day := local.Day()
	opens := time.Date(local.Year(), local.Month(), day, start/60, start%60, 0, 0, loc)
	if opens.Before(now) {
		day++
	}
	if end < start {
		day++ // a night shift closes on the next day
	}
	return time.Date(local.Year(), local.Month(), day, end/60, end%60, 0, 0, loc).UTC()
}

// StockFreeForOrder is how much of onHand, the seller's stock of the order's good,
// may go to this order: all of it when the order is finished, else what the
// finished orders of other buyers leave over. Those goods are set by, and their
// buyers may already have been told to come for them, so a later order must not
// take them. deliver_order's stock gate and the seller's order book both read it.
// Pure over the map.
func StockFreeForOrder(orders map[OrderID]*Order, o *Order, onHand int) int {
	if o == nil || o.GoodsReadyAt != nil {
		return onHand
	}
	free := onHand
	for id, other := range orders {
		if other == nil || id == o.ID || other.State != OrderStateReady || other.GoodsReadyAt == nil ||
			other.SellerID != o.SellerID || other.Item != o.Item {
			continue
		}
		need := orderGoodsQty(other)
		if need >= free {
			return 0
		}
		free -= need
	}
	return free
}
