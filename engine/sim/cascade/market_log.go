package cascade

import (
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// market_log.go — LLM-1379. Feeds the price engine's market record
// (sim/market_log.go) from the commerce events. A good counts when it reaches
// the buyer:
//
//   - PayWithItemResolved{Accepted} with ConsumeNow: an eat-here sale, settled
//     on the spot. A take-home accept is NOT recorded here — it mints an Order,
//     and the Order's own terminal event records it below.
//   - OrderDelivered: a take-home sale, at delivery.
//   - OrderExpired: unmet demand, dated by the order's deadline (the buyer was
//     refunded).
//   - PayWithItemResolved{FailedInsufficientStock}: unmet demand, an offer
//     refused for lack of stock.
//
// Unlike the price book, a barter or part-barter sale counts — demand is units
// moved, and no coin price is read from it. A gift is not a sale; a bundle
// (several goods under one payment, empty ItemKind) is skipped because the boot
// seed cannot see its goods (see sim/market_log.go).

// RegisterMarketLog wires the subscriber. Must run on the world goroutine —
// call before World.Run. Registering twice double-counts every sale.
func RegisterMarketLog(w *sim.World) {
	if w == nil {
		panic("cascade: RegisterMarketLog requires a non-nil world")
	}
	w.Subscribe(sim.SubscriberFunc(handleMarketLogEvent))
}

func handleMarketLogEvent(w *sim.World, evt sim.Event) {
	// A type switch: evt is an interface, and each case binds e to the
	// concrete event type so its fields can be read.
	switch e := evt.(type) {
	case *sim.PayWithItemResolved:
		if e.IsGift || e.ItemKind == "" {
			return
		}
		switch e.TerminalState {
		case sim.PayTerminalStateAccepted:
			if e.ConsumeNow {
				w.RecordMarketSale(e.LedgerID, e.SellerID, e.BuyerID, e.ItemKind, e.QtyPerConsumer, len(e.ConsumerIDs), true, e.At)
			}
		case sim.PayTerminalStateFailedInsufficientStock:
			w.RecordMarketUnmet(e.LedgerID, e.SellerID, e.BuyerID, e.ItemKind, e.QtyPerConsumer, len(e.ConsumerIDs), e.At)
		}
	case *sim.OrderDelivered:
		w.RecordMarketSale(e.LedgerID, e.SellerID, e.BuyerID, e.Item, e.Qty, len(e.ConsumerIDs), false, e.At)
	case *sim.OrderExpired:
		// Dated by the deadline, not the sweep: the boot seed reads
		// pay_ledger.expires_at, and a sweep delayed by a restart must not
		// move the demand into another window.
		at := e.ExpiresAt
		if at.IsZero() {
			at = e.At
		}
		w.RecordMarketUnmet(e.LedgerID, e.SellerID, e.BuyerID, e.Item, e.Qty, len(e.ConsumerIDs), at)
	}
}
