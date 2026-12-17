package pg

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// orders_ready_integration_test.go — LLM-1362, the restart rows of the state table
// against a real Postgres: what a save and a boot keep of a finished order.

const (
	readyBuyer  = sim.ActorID("11111111-aaaa-4aaa-8aaa-111111111111")
	readySeller = sim.ActorID("22222222-bbbb-4bbb-8bbb-222222222222")
)

// shovelWorld is a world to save: the seller with shovels in his pack and the
// buyer's prepaid order for one.
func shovelWorld(t *testing.T, f *integrationFixture, repo sim.Repository, shovels int, o *sim.Order) *sim.World {
	t.Helper()
	if _, err := f.Pool.Exec(t.Context(),
		`INSERT INTO item_kind (name, display_label, category) VALUES ('shovel', 'Shovel', 'material') ON CONFLICT DO NOTHING`,
	); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}
	o.ID, o.LedgerID, o.State, o.Item, o.Qty, o.Amount = 1, 1, sim.OrderStateReady, "shovel", 1, 9
	o.BuyerID, o.SellerID, o.ConsumerIDs = readyBuyer, readySeller, []sim.ActorID{readyBuyer}
	o.CreatedAt = time.Now().UTC().Add(-5 * time.Hour).Truncate(time.Microsecond)
	o.ReadyBy = time.Date(o.CreatedAt.Year(), o.CreatedAt.Month(), o.CreatedAt.Day(), 0, 0, 0, 0, time.UTC)
	w := checkpointableWorld(repo)
	inv := map[sim.ItemKind]int{}
	if shovels > 0 {
		inv["shovel"] = shovels
	}
	w.Actors = map[sim.ActorID]*sim.Actor{
		readyBuyer:  {ID: readyBuyer, DisplayName: "Elizabeth Ellis", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Coins: 1, Inventory: map[sim.ItemKind]int{}},
		readySeller: {ID: readySeller, DisplayName: "Ezekiel Crane", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Coins: 9, Inventory: inv},
	}
	w.Orders = map[sim.OrderID]*sim.Order{1: o}
	return w
}

// restart saves the world and boots a new one from what was saved.
func restart(t *testing.T, repo sim.Repository, w *sim.World) *sim.World {
	t.Helper()
	if err := SaveWorld(t.Context(), repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	loaded, err := LoadWorld(t.Context(), repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	return loaded
}

// wantHeld checks that the coins and the shovel are where they were.
func wantHeld(t *testing.T, w *sim.World, sellerShovels, sellerCoins, buyerCoins int) {
	t.Helper()
	seller, buyer := w.Actors[readySeller], w.Actors[readyBuyer]
	if seller.Inventory["shovel"] != sellerShovels || seller.Coins != sellerCoins || buyer.Coins != buyerCoins || buyer.Inventory["shovel"] != 0 {
		t.Errorf("seller %d shovels %d coins, buyer %d shovels %d coins; want %d / %d, 0 / %d",
			seller.Inventory["shovel"], seller.Coins, buyer.Inventory["shovel"], buyer.Coins, sellerShovels, sellerCoins, buyerCoins)
	}
}

// A finished order keeps its marks, and its deadline does not move at a boot. The
// errand that was out is gone, so the maker can send again.
func TestIntegration_FinishedOrderSurvivesRestarts(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	finished := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
	agreed := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond) // passed: it must not lapse by this one
	deadline := time.Now().UTC().Add(3 * time.Hour).Truncate(time.Microsecond)
	w := shovelWorld(t, f, repo, 1, &sim.Order{GoodsReadyAt: &finished, AgreedExpiresAt: &agreed, ExpiresAt: deadline, ErrandOut: true})

	check := func(w *sim.World, told bool) {
		t.Helper()
		o := w.Orders[1]
		if o == nil || o.State != sim.OrderStateReady {
			t.Fatalf("order = %+v, want it open", o)
		}
		if o.GoodsReadyAt == nil || !o.GoodsReadyAt.Equal(finished) || !o.ExpiresAt.Equal(deadline) ||
			o.AgreedExpiresAt == nil || !o.AgreedExpiresAt.Equal(agreed) {
			t.Errorf("order = %+v, want its finish time and both deadlines as they were", o)
		}
		if (o.WordGivenAt != nil) != told || o.ErrandOut {
			t.Errorf("order = %+v, want told = %v and no errand out", o, told)
		}
		wantHeld(t, w, 1, 9, 1)
	}
	first := restart(t, repo, w)
	check(first, false)
	now := time.Now().UTC().Truncate(time.Microsecond)
	first.Orders[1].WordGivenAt = &now
	second := restart(t, repo, first)
	check(second, true)
	check(restart(t, repo, second), true)
}

// An order finished before these marks existed: the boot marks it and gives it its
// day before it looks for lapsed orders, also when its old deadline passed while the
// engine was down.
func TestIntegration_OrderFinishedBeforeTheMarkIsFoundAtBoot(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	old := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	w := restart(t, repo, shovelWorld(t, f, repo, 1, &sim.Order{ExpiresAt: old}))
	o := w.Orders[1]
	if o == nil || o.State != sim.OrderStateReady || o.GoodsReadyAt == nil || !o.ExpiresAt.After(time.Now()) {
		t.Fatalf("order = %+v, want it open, finished and with time to collect", o)
	}
	wantHeld(t, w, 1, 9, 1)
}

// An order that was never made lapses at boot as before, and its price comes back.
func TestIntegration_UnmadeOrderStillLapsesAtBoot(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	w := restart(t, repo, shovelWorld(t, f, repo, 0, &sim.Order{ExpiresAt: time.Now().UTC().Add(-time.Minute)}))
	if o := w.Orders[1]; o == nil || o.State != sim.OrderStateExpired {
		t.Fatalf("order = %+v, want it expired", o)
	}
	wantHeld(t, w, 0, 0, 10)
}

// A handover by messenger leaves the delivered order in the world until the next save,
// beside the two packs. After a boot from that save the shovel is hers once, the order
// is closed, and a second boot changes nothing.
func TestIntegration_OrderHandedOverByMessengerSurvivesRestarts(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	made := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
	w := restart(t, repo, shovelWorld(t, f, repo, 1, &sim.Order{GoodsReadyAt: &made, ExpiresAt: time.Now().UTC().Add(time.Hour)}))
	wantHeld(t, w, 1, 9, 1) // a crash before the next save comes back to this

	handed := time.Now().UTC().Truncate(time.Microsecond)
	w.Orders[1].State, w.Orders[1].DeliveredAt = sim.OrderStateDelivered, &handed
	delete(w.Actors[readySeller].Inventory, "shovel")
	w.Actors[readyBuyer].Inventory["shovel"] = 1
	for boot := 1; boot <= 2; boot++ {
		w = restart(t, repo, w)
		if o := w.Orders[1]; o != nil {
			t.Errorf("boot %d: order = %+v, want it closed", boot, o)
		}
		if his, hers := w.Actors[readySeller].Inventory["shovel"], w.Actors[readyBuyer].Inventory["shovel"]; his != 0 || hers != 1 {
			t.Errorf("boot %d: he holds %d shovels and she %d, want 0 and 1", boot, his, hers)
		}
	}
	var status string
	if err := f.Pool.QueryRow(t.Context(), `SELECT fulfillment_status FROM pay_ledger WHERE id = 1`).Scan(&status); err != nil || status != "delivered" {
		t.Errorf("row status = %q, %v, want delivered", status, err)
	}
}
