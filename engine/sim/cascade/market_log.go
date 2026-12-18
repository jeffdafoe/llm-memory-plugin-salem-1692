package cascade

import (
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// market_log.go — LLM-1379. Feeds the price engine's market record
// (sim/market_log.go) from the commerce events, the way price_book.go feeds the
// price book:
//
//   - PayWithItemResolved{Accepted}: one sale of one good. Unlike the price
//     book, a barter or part-barter sale counts — demand is units moved, and no
//     coin price is read from it. A gift is not a sale; a bundle (several goods
//     under one payment, empty ItemKind) is skipped because the boot seed cannot
//     see its goods (see sim/market_log.go).
//   - PayWithItemResolved{FailedInsufficientStock}: an offer refused for lack
//     of stock — unmet demand. One good only, for the same reason.
//   - OrderExpired: the order's sale becomes unmet demand; the buyer was
//     refunded and never got the good.

// RegisterMarketLog wires the subscribers. Must run on the world goroutine —
// call before World.Run. Registering twice double-counts every sale.
func RegisterMarketLog(w *sim.World) {
	if w == nil {
		panic("cascade: RegisterMarketLog requires a non-nil world")
	}
	w.Subscribe(sim.SubscriberFunc(handleMarketLogEvent))
}

func handleMarketLogEvent(w *sim.World, evt sim.Event) {
	switch e := evt.(type) {
	case *sim.PayWithItemResolved:
		if e.IsGift || e.ItemKind == "" {
			return
		}
		switch e.TerminalState {
		case sim.PayTerminalStateAccepted:
			w.RecordMarketSale(e.LedgerID, e.SellerID, e.BuyerID, e.ItemKind, e.QtyPerConsumer, len(e.ConsumerIDs), e.At)
		case sim.PayTerminalStateFailedInsufficientStock:
			w.RecordMarketUnmet(e.LedgerID, e.SellerID, e.BuyerID, e.ItemKind, e.QtyPerConsumer, len(e.ConsumerIDs), e.At)
		}
	case *sim.OrderExpired:
		w.MarkMarketOrderUnmet(e.LedgerID, e.Item)
	}
}
