package pg

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// orders_market_history_integration_test.go — LLM-1379. Real-pg check that the
// boot seed of the price engine's market record (LoadMarketHistory) reads back
// exactly what the live subscriber records for the same settlements. The rows
// are written through the engine's own write paths (WriteOrderlessSettlement
// for the eat-here settlements and the bundle, SaveSnapshot for the take-home
// orders), so the test covers the column values those paths really store.
//
// The expected list matches marketParityEvents in
// cascade/market_log_test.go, which feeds the live path the same shapes.
func TestOrdersRepo_Integration_LoadMarketHistory_MatchesLivePath(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, k := range []struct{ name, category string }{{"stew", "food"}, {"iron", "material"}} {
		if _, err := f.Pool.Exec(ctx, `INSERT INTO item_kind (name, display_label, category) VALUES ($1, $1, $2) ON CONFLICT (name) DO NOTHING`, k.name, k.category); err != nil {
			t.Fatalf("seed item_kind %s: %v", k.name, err)
		}
	}
	repo := NewOrdersRepo(f.Pool)
	// Postgres keeps microseconds; a whole-hour base keeps the round trip exact.
	t0 := time.Now().UTC().Truncate(time.Hour).Add(-24 * time.Hour)
	at := func(h int) time.Time { return t0.Add(time.Duration(h) * time.Hour) }

	settle := func(e *sim.PayLedgerEntry, when time.Time) {
		t.Helper()
		e.State = sim.PayLedgerStateAccepted
		e.CreatedAt = when
		if err := repo.WriteOrderlessSettlement(ctx, e, when); err != nil {
			t.Fatalf("WriteOrderlessSettlement %d: %v", e.ID, err)
		}
	}
	// Eat-here single, group, and barter.
	settle(&sim.PayLedgerEntry{ID: 1, BuyerID: "ann", SellerID: "john", ItemKind: "stew", Qty: 2, ConsumeNow: true, ConsumerIDs: []sim.ActorID{"ann"}, Amount: 10}, at(1))
	settle(&sim.PayLedgerEntry{ID: 2, BuyerID: "ann", SellerID: "john", ItemKind: "stew", Qty: 1, ConsumeNow: true, ConsumerIDs: []sim.ActorID{"ann", "bo", "cy"}, Amount: 15}, at(2))
	settle(&sim.PayLedgerEntry{ID: 3, BuyerID: "bo", SellerID: "john", ItemKind: "stew", Qty: 1, ConsumeNow: true, ConsumerIDs: []sim.ActorID{"bo"}, PayItems: []sim.ItemKindQty{{Kind: "iron", Qty: 1}}}, at(3))
	// A bundle: no good on the row, so the seed cannot see it.
	settle(&sim.PayLedgerEntry{ID: 4, BuyerID: "bo", SellerID: "john", ConsumeNow: true, ConsumerIDs: []sim.ActorID{"bo"}, Amount: 5, Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}}, at(4))
	// A gift never reaches pay_ledger through the engine (it mints no order and
	// is not eat-here); a hand-written row in its shape — no good, goods paid
	// with — must still stay out.
	if _, err := f.Pool.Exec(ctx,
		`INSERT INTO pay_ledger (id, buyer_id, seller_id, item_kind, qty, offered_amount, consumer_actor_ids,
		     consume_now, state, fulfillment_status, ready_by, created_at, resolved_at, delivered_on, pay_items)
		 VALUES (5, 'bo', 'ann', NULL, NULL, 0, '{}', false, 'accepted', 'delivered', $1::date, $1, $1, $1, '[{"item":"stew","qty":1}]')`,
		at(5)); err != nil {
		t.Fatalf("insert gift-shaped row: %v", err)
	}

	// Take-home orders: one delivered, one expired, one still ready.
	delivered := at(8)
	orders := map[sim.OrderID]*sim.Order{
		6: {ID: 6, LedgerID: 6, State: sim.OrderStateDelivered, BuyerID: "eze", SellerID: "mal", Item: "iron", Qty: 3, Amount: 18, ConsumerIDs: []sim.ActorID{"eze"}, CreatedAt: at(6), ReadyBy: at(6), ExpiresAt: at(30), DeliveredAt: &delivered},
		7: {ID: 7, LedgerID: 7, State: sim.OrderStateExpired, BuyerID: "eze", SellerID: "mal", Item: "iron", Qty: 2, Amount: 12, ConsumerIDs: []sim.ActorID{"eze"}, CreatedAt: at(6), ReadyBy: at(6), ExpiresAt: at(9)},
		8: {ID: 8, LedgerID: 8, State: sim.OrderStateReady, BuyerID: "eze", SellerID: "mal", Item: "iron", Qty: 1, Amount: 6, ConsumerIDs: []sim.ActorID{"eze"}, CreatedAt: at(6), ReadyBy: at(6), ExpiresAt: at(30)},
	}
	tx, err := f.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	if err := repo.SaveSnapshot(ctx, &txAdapter{tx: tx}, orders); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	// A sale before `since` stays out.
	settle(&sim.PayLedgerEntry{ID: 11, BuyerID: "ann", SellerID: "john", ItemKind: "stew", Qty: 1, ConsumeNow: true, ConsumerIDs: []sim.ActorID{"ann"}, Amount: 5}, at(-48))

	got, err := repo.LoadMarketHistory(ctx, at(-1))
	if err != nil {
		t.Fatalf("LoadMarketHistory: %v", err)
	}
	for i := range got {
		got[i].At = got[i].At.UTC()
	}
	want := []sim.MarketEvent{
		{LedgerID: 1, Item: "stew", SellerID: "john", BuyerID: "ann", Units: 2, At: at(1), Consumed: true},
		{LedgerID: 2, Item: "stew", SellerID: "john", BuyerID: "ann", Units: 3, At: at(2), Consumed: true},
		{LedgerID: 3, Item: "stew", SellerID: "john", BuyerID: "bo", Units: 1, At: at(3), Consumed: true},
		{LedgerID: 6, Item: "iron", SellerID: "mal", BuyerID: "eze", Units: 3, At: at(8)},
		{LedgerID: 7, Item: "iron", SellerID: "mal", BuyerID: "eze", Units: 2, At: at(9), Unmet: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("seeded record\n got %+v\nwant %+v", got, want)
	}
}
