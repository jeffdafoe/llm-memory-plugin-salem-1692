package pg

import (
	"context"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// orders_closed_by_court_integration_test.go — LLM-1266 real-pg validation: the
// migration's widened fulfillment_status CHECK accepts 'closed_by_court', a
// checkpoint writes an order the court closed with that status, and restart's
// LoadAll does not bring it back (so it can never lapse and refund again).
func TestOrdersRepo_Integration_ClosedByCourtRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	if _, err := f.Pool.Exec(ctx,
		`INSERT INTO item_kind (name, display_label, category) VALUES ('shovel', 'Shovel', 'material')`,
	); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}
	if _, err := f.Pool.Exec(ctx,
		`INSERT INTO pay_ledger
		     (id, buyer_id, seller_id, item_kind, qty, offered_amount,
		      state, fulfillment_status, ready_by, resolved_at, created_at)
		 VALUES (1, 'elizabeth', 'ezekiel', 'shovel', 4, 40,
		      'accepted', 'ready', CURRENT_DATE, now(), now())`,
	); err != nil {
		t.Fatalf("insert ready order: %v", err)
	}

	repo := NewOrdersRepo(f.Pool)
	loaded, err := repo.LoadAll(ctx)
	if err != nil {
		t.Fatalf("LoadAll before: %v", err)
	}
	o := loaded[1]
	if o == nil || o.State != sim.OrderStateReady {
		t.Fatalf("order 1 before = %+v, want Ready", o)
	}

	// The court closes it; the next checkpoint saves it with the purses.
	o.State = sim.OrderStateClosedByCourt
	tx, err := f.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	if err := repo.SaveSnapshot(ctx, &txAdapter{tx: tx}, map[sim.OrderID]*sim.Order{1: o}); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var status string
	if err := f.Pool.QueryRow(ctx, `SELECT fulfillment_status FROM pay_ledger WHERE id = 1`).Scan(&status); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if status != "closed_by_court" {
		t.Fatalf("fulfillment_status = %q, want closed_by_court", status)
	}

	after, err := repo.LoadAll(ctx)
	if err != nil {
		t.Fatalf("LoadAll after: %v", err)
	}
	if _, ok := after[1]; ok {
		t.Fatalf("LoadAll reloaded the order the court closed")
	}

	// A later checkpoint without the order (as after a boot) must not touch the
	// closed row: expireAbsentSQL only flips ready/pending rows.
	tx, err = f.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx 2: %v", err)
	}
	if err := repo.SaveSnapshot(ctx, &txAdapter{tx: tx}, map[sim.OrderID]*sim.Order{}); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("SaveSnapshot 2: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit 2: %v", err)
	}
	if err := f.Pool.QueryRow(ctx, `SELECT fulfillment_status FROM pay_ledger WHERE id = 1`).Scan(&status); err != nil {
		t.Fatalf("read back 2: %v", err)
	}
	if status != "closed_by_court" {
		t.Fatalf("after an empty checkpoint fulfillment_status = %q, want closed_by_court", status)
	}
}
