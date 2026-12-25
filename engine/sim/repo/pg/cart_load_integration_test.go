package pg

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1578: a load for the ox cart is still the cart's after a restart, and what the
// wood itself cost is what the price book learns from it.
func TestOrdersRepo_Integration_CartLoad(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	order := func(id sim.OrderID, qty, amount, fee int) *sim.Order {
		return &sim.Order{ID: id, LedgerID: sim.LedgerID(id), State: sim.OrderStateReady, BuyerID: "hannah", SellerID: "jotham", Item: "firewood",
			Qty: qty, Amount: amount, CartFee: fee, ConsumerIDs: []sim.ActorID{"hannah"}, CreatedAt: now, ReadyBy: now, ExpiresAt: now.Add(48 * time.Hour)}
	}
	repo := NewOrdersRepo(f.Pool)
	for range 2 { // the second time writes over the first
		tx, err := f.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.SaveSnapshot(ctx, &txAdapter{tx: tx}, map[sim.OrderID]*sim.Order{1: order(1, 12, 8, 2), 2: order(2, 4, 3, 0)}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.LoadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got[1] == nil || got[1].CartFee != 2 || got[1].Amount != 8 || got[2] == nil || got[2].CartFee != 0 {
		t.Errorf("after a restart: %+v, %+v", got[1], got[2])
	}
	seed, err := repo.LoadRecentPrices(ctx, now.Add(-time.Hour), 10)
	if err != nil {
		t.Fatal(err)
	}
	amounts := map[int]int{}
	for _, r := range seed {
		amounts[r.Observation.Qty] = r.Observation.Amount
	}
	if len(seed) != 2 || amounts[12] != 6 || amounts[4] != 3 {
		t.Errorf("prices learned %+v, want 12 for 6 coins and 4 for 3", seed)
	}
	if _, err := f.Pool.Exec(ctx, `UPDATE pay_ledger SET cart_fee = 9 WHERE id = 1`); err == nil {
		t.Error("a fee above the price is stored")
	}
}
