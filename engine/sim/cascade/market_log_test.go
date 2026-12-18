package cascade

import (
	"reflect"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// market_log_test.go — LLM-1379. The live path into the price engine's market
// record. The boot seed (repo/pg LoadMarketHistory) must read the same events
// out of pay_ledger for the same settlements; its integration test
// (repo/pg/orders_market_history_integration_test.go) uses the same shapes and
// expects the same list, so the two paths cannot drift apart unseen.
func TestHandleMarketLogEvent_RecordsGoodsReachingBuyers(t *testing.T) {
	w, stop := buildPriceBookCascadeWorld(t)
	defer stop()

	t0 := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return t0.Add(time.Duration(h) * time.Hour) }
	events := []sim.Event{
		// An eat-here sale: counted at acceptance.
		&sim.PayWithItemResolved{LedgerID: 1, BuyerID: "ann", SellerID: "john", ItemKind: "stew", QtyPerConsumer: 2, ConsumeNow: true, ConsumerIDs: []sim.ActorID{"ann"}, TerminalState: sim.PayTerminalStateAccepted, At: at(1)},
		// A group eat-here sale: Qty per consumer × consumers.
		&sim.PayWithItemResolved{LedgerID: 2, BuyerID: "ann", SellerID: "john", ItemKind: "stew", QtyPerConsumer: 1, ConsumeNow: true, ConsumerIDs: []sim.ActorID{"ann", "bo", "cy"}, TerminalState: sim.PayTerminalStateAccepted, At: at(2)},
		// A barter sale counts: goods moved.
		&sim.PayWithItemResolved{LedgerID: 3, BuyerID: "bo", SellerID: "john", ItemKind: "stew", QtyPerConsumer: 1, ConsumeNow: true, ConsumerIDs: []sim.ActorID{"bo"}, PayItems: []sim.ItemKindQty{{Kind: "carrots", Qty: 2}}, TerminalState: sim.PayTerminalStateAccepted, At: at(3)},
		// A bundle: no good on the event, skipped.
		&sim.PayWithItemResolved{LedgerID: 4, BuyerID: "bo", SellerID: "john", ConsumeNow: true, Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, TerminalState: sim.PayTerminalStateAccepted, At: at(4)},
		// A gift: not a sale.
		&sim.PayWithItemResolved{LedgerID: 5, BuyerID: "bo", SellerID: "ann", IsGift: true, PayItems: []sim.ItemKindQty{{Kind: "stew", Qty: 1}}, TerminalState: sim.PayTerminalStateAccepted, At: at(5)},
		// Take-home accepts: nothing yet — the order records itself.
		&sim.PayWithItemResolved{LedgerID: 6, BuyerID: "eze", SellerID: "mal", ItemKind: "iron", QtyPerConsumer: 3, ConsumerIDs: []sim.ActorID{"eze"}, TerminalState: sim.PayTerminalStateAccepted, At: at(6)},
		&sim.PayWithItemResolved{LedgerID: 7, BuyerID: "eze", SellerID: "mal", ItemKind: "iron", QtyPerConsumer: 2, ConsumerIDs: []sim.ActorID{"eze"}, TerminalState: sim.PayTerminalStateAccepted, At: at(6)},
		&sim.PayWithItemResolved{LedgerID: 8, BuyerID: "eze", SellerID: "mal", ItemKind: "iron", QtyPerConsumer: 1, ConsumerIDs: []sim.ActorID{"eze"}, TerminalState: sim.PayTerminalStateAccepted, At: at(6)},
		// Order 6 is delivered; order 7 lapses; order 8 is still ready (no event).
		&sim.OrderDelivered{OrderID: 6, LedgerID: 6, BuyerID: "eze", SellerID: "mal", Item: "iron", Qty: 3, ConsumerIDs: []sim.ActorID{"eze"}, At: at(8)},
		// The sweep reached order 7 late (at 20h); its unmet demand is dated by
		// its deadline (9h), as the seed reads it from expires_at.
		&sim.OrderExpired{OrderID: 7, LedgerID: 7, BuyerID: "eze", SellerID: "mal", Item: "iron", Qty: 2, ConsumerIDs: []sim.ActorID{"eze"}, ExpiresAt: at(9), At: at(20)},
		// Refused for lack of stock: unmet (live only — never persisted).
		&sim.PayWithItemResolved{LedgerID: 9, BuyerID: "eze", SellerID: "mal", ItemKind: "iron", QtyPerConsumer: 4, ConsumerIDs: []sim.ActorID{"eze"}, TerminalState: sim.PayTerminalStateFailedInsufficientStock, At: at(10)},
		// Declined: nothing.
		&sim.PayWithItemResolved{LedgerID: 10, BuyerID: "eze", SellerID: "mal", ItemKind: "iron", QtyPerConsumer: 4, ConsumerIDs: []sim.ActorID{"eze"}, TerminalState: sim.PayTerminalStateDeclined, At: at(11)},
	}
	var got []sim.MarketEvent
	invokeOnWorld(t, w, func(world *sim.World) {
		for _, e := range events {
			handleMarketLogEvent(world, e)
		}
		got = world.MarketLogEvents()
	})
	want := append(marketParityEvents(at), sim.MarketEvent{LedgerID: 9, Item: "iron", SellerID: "mal", BuyerID: "eze", Units: 4, At: at(10), Unmet: true})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("live record\n got %+v\nwant %+v", got, want)
	}
}

// marketParityEvents is the record both paths must produce for the shared
// settlement shapes (everything above but the refusal, which is never
// persisted). The pg integration test holds the same list: test files cannot
// import each other across packages, so a change here must be made there too.
func marketParityEvents(at func(int) time.Time) []sim.MarketEvent {
	return []sim.MarketEvent{
		{LedgerID: 1, Item: "stew", SellerID: "john", BuyerID: "ann", Units: 2, At: at(1), Consumed: true},
		{LedgerID: 2, Item: "stew", SellerID: "john", BuyerID: "ann", Units: 3, At: at(2), Consumed: true},
		{LedgerID: 3, Item: "stew", SellerID: "john", BuyerID: "bo", Units: 1, At: at(3), Consumed: true},
		{LedgerID: 6, Item: "iron", SellerID: "mal", BuyerID: "eze", Units: 3, At: at(8)},
		{LedgerID: 7, Item: "iron", SellerID: "mal", BuyerID: "eze", Units: 2, At: at(9), Unmet: true},
	}
}
