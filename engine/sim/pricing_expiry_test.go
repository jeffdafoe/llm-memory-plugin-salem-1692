package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// pricing_expiry_test.go — LLM-1379. An order that lapses is unmet demand dated
// by its DEADLINE, through the real expiry path (FinalizeOrderTerminal → the
// OrderExpired event → the market-record subscriber). The boot seed reads
// pay_ledger.expires_at, so the live record must use the deadline too: a sweep
// that runs hours late — after a restart — must not move the demand across the
// window's edge.
func TestOrderExpiry_UnmetDemandIsDatedByTheDeadline(t *testing.T) {
	repo, _ := mem.NewRepository()
	w := sim.NewWorld(repo)
	cascade.RegisterMarketLog(w)

	deadline := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	o := &sim.Order{
		ID: 1, LedgerID: 1, State: sim.OrderStateReady, BuyerID: "alice", SellerID: "bob",
		Item: "stew", Qty: 2, Amount: 14, ConsumerIDs: []sim.ActorID{"alice"},
		CreatedAt: deadline.Add(-time.Hour), ExpiresAt: deadline,
	}
	w.Orders[o.ID] = o
	// The sweep acts ten hours after the deadline. A 7-day window ending at
	// deadline+7d+5h has its edge between the two.
	sim.FinalizeOrderTerminal(w, o, sim.OrderStateExpired, deadline.Add(10*time.Hour))

	got := w.MarketLogEvents()
	if len(got) != 1 {
		t.Fatalf("record %+v, want one unmet event", got)
	}
	if e := got[0]; !e.Unmet || e.Units != 2 || !e.At.Equal(deadline) {
		t.Errorf("event %+v, want unmet 2 dated at the deadline %v", e, deadline)
	}
}
