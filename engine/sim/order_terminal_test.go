package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// order_terminal_test.go — how an order closes (finalizeOrderTerminal).

// However an order closes, it stays in the world at its terminal state, because the
// next checkpoint saves it from there together with the packs and purses (LLM-1368). A
// second closing changes nothing.
func TestFinalizeOrderTerminal_ClosedOrderWaitsForTheCheckpoint(t *testing.T) {
	for _, state := range []sim.OrderState{sim.OrderStateDelivered, sim.OrderStateExpired, sim.OrderStateClosedByCourt} {
		t.Run(string(state), func(t *testing.T) {
			repo, _ := mem.NewRepository()
			w := sim.NewWorld(repo)
			events := 0
			w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
				switch evt.(type) {
				case *sim.OrderDelivered, *sim.OrderExpired:
					events++
				}
			}))

			at := time.Now().UTC()
			o := &sim.Order{
				ID: 1, LedgerID: 1, State: sim.OrderStateReady, BuyerID: "alice", SellerID: "bob",
				Item: "stew", Qty: 1, Amount: 7, ConsumerIDs: []sim.ActorID{"alice"},
				CreatedAt: at.Add(-time.Hour), ExpiresAt: at.Add(time.Hour),
			}
			w.Orders[o.ID] = o
			sim.FinalizeOrderTerminal(w, o, state, at)
			sim.FinalizeOrderTerminal(w, o, sim.OrderStateExpired, at.Add(time.Minute))
			sim.FinalizeOrderTerminal(w, o, sim.OrderStateDelivered, at.Add(time.Minute))

			saved := w.BuildCheckpointSnapshot().Orders[1]
			if saved == nil || saved.State != state {
				t.Fatalf("order in the next checkpoint = %+v, want it %s", saved, state)
			}
			if delivered := state == sim.OrderStateDelivered; (saved.DeliveredAt != nil) != delivered || (delivered && !saved.DeliveredAt.Equal(at)) {
				t.Errorf("DeliveredAt = %v", saved.DeliveredAt)
			}
			want := 1
			if state == sim.OrderStateClosedByCourt {
				want = 0 // the ruling tells the parties
			}
			if events != want {
				t.Errorf("%d closing events, want %d", events, want)
			}
		})
	}
}

// Verify the emitted event carries Order.Amount.
func TestFinalizeOrderTerminal_DeliveredCarriesAmount(t *testing.T) {
	repo, _ := mem.NewRepository()
	w := sim.NewWorld(repo)

	var captured *sim.OrderDelivered
	w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
		if d, ok := evt.(*sim.OrderDelivered); ok {
			captured = d
		}
	}))

	at := time.Now().UTC()
	o := &sim.Order{
		ID:          5,
		State:       sim.OrderStateReady,
		BuyerID:     "alice",
		SellerID:    "bob",
		Item:        "stew",
		Qty:         2,
		Amount:      13,
		ConsumerIDs: []sim.ActorID{"alice"},
		LedgerID:    5,
	}
	w.Orders[o.ID] = o
	sim.FinalizeOrderTerminal(w, o, sim.OrderStateDelivered, at)

	if captured == nil {
		t.Fatal("OrderDelivered not emitted")
	}
	if captured.Amount != 13 {
		t.Errorf("OrderDelivered.Amount = %d, want 13", captured.Amount)
	}
	if captured.Qty != 2 {
		t.Errorf("OrderDelivered.Qty = %d, want 2", captured.Qty)
	}
}

// A boot closes an order whose deadline has passed and leaves a fresh one open. The
// closed one waits for the checkpoint like any other.
func TestRestartExpirePendingOrders_ExpiredDefersToCheckpoint(t *testing.T) {
	repo, _ := mem.NewRepository()
	w := sim.NewWorld(repo)

	at := time.Now().UTC()
	w.Orders[6] = &sim.Order{
		ID: 6, State: sim.OrderStateReady, ConsumerIDs: []sim.ActorID{"alice"}, Qty: 1,
		ExpiresAt: at.Add(-time.Hour), // stale — restart will expire
	}
	w.Orders[7] = &sim.Order{
		ID: 7, State: sim.OrderStateReady, ConsumerIDs: []sim.ActorID{"alice"}, Qty: 1,
		ExpiresAt: at.Add(time.Hour), // fresh — restart leaves alone
	}

	sim.RestartExpirePendingOrders(w, at)

	if stale := w.Orders[6]; stale == nil || stale.State != sim.OrderStateExpired {
		t.Errorf("stale order = %+v, want it in the world, expired", stale)
	}
	if fresh := w.Orders[7]; fresh == nil || fresh.State != sim.OrderStateReady {
		t.Errorf("fresh order = %+v, want it open", fresh)
	}
}
