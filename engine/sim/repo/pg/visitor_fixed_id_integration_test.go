package pg

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// visitor_fixed_id_integration_test.go — LLM-1114 through the real boot path.
// A traveler whose stay ended while the engine was down is dropped by the
// visitor rehydrate without the cleanup that closes his orders. FinalizeLoad
// closes them after the rehydrate, so a traveler still mid-stay keeps his. His
// sighting and contact rows survive his actor's deletion, and the closed
// orders stay closed across a further checkpoint and boot.
func TestIntegration_Boot_ClosesDepartedTravelerOrders(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	gonePersona, ok := sim.VisitorPersonaByName("Ephraim Pollard")
	if !ok {
		t.Fatal("Ephraim Pollard is not a visitor persona")
	}
	stayPersona, ok := sim.VisitorPersonaByName("Roger Standish")
	if !ok {
		t.Fatal("Roger Standish is not a visitor persona")
	}
	const (
		keeper = sim.ActorID("33333333-cccc-4ccc-8ccc-333333333333")
		smith  = sim.ActorID("44444444-dddd-4ddd-8ddd-444444444444")
	)
	gone, stay := gonePersona.ID, stayPersona.ID

	if _, err := f.Pool.Exec(ctx,
		`INSERT INTO item_kind (name, display_label, category) VALUES ('nail', 'Nail', 'material')`,
	); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		smith:  {ID: smith, DisplayName: "Ezekiel Crane", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Coins: 20, Inventory: map[sim.ItemKind]int{}},
		keeper: {ID: keeper, DisplayName: "John Smith", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Coins: 20, Inventory: map[sim.ItemKind]int{}},
		// His stay ended an hour ago, while the engine was down.
		gone: {
			ID: gone, DisplayName: "Ephraim Pollard the itinerant musician", Kind: sim.KindNPCShared, LLMAgent: sim.VisitorAgentName,
			State: sim.StateIdle, Coins: 5, Inventory: map[sim.ItemKind]int{}, Pos: sim.TilePos{X: sim.PadX + 2, Y: sim.PadY + 2},
			VisitorState: &sim.VisitorState{Archetype: "itinerant musician", Origin: "the coast road", Disposition: "weary",
				ExpiresAt: now.Add(-time.Hour), Phase: sim.VisitorPhasePresent},
		},
		// Mid-stay: he is rehydrated and keeps his orders.
		stay: {
			ID: stay, DisplayName: "Roger Standish the messenger", Kind: sim.KindNPCShared, LLMAgent: sim.VisitorAgentName,
			State: sim.StateIdle, Coins: 5, Inventory: map[sim.ItemKind]int{}, Pos: sim.TilePos{X: sim.PadX + 3, Y: sim.PadY + 3},
			VisitorState: &sim.VisitorState{Archetype: "messenger", Origin: "Boston", Disposition: "brisk",
				ExpiresAt: now.Add(6 * time.Hour), Phase: sim.VisitorPhasePresent},
		},
	}
	order := func(id sim.OrderID, buyer, seller sim.ActorID, consumers ...sim.ActorID) *sim.Order {
		return &sim.Order{
			ID: id, LedgerID: sim.LedgerID(id), State: sim.OrderStateReady, BuyerID: buyer, SellerID: seller,
			Item: "nail", Qty: 1, Amount: 4, ConsumerIDs: consumers, CreatedAt: now.Add(-2 * time.Hour),
			ReadyBy:   time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
			ExpiresAt: now.Add(48 * time.Hour), // far off: only the departure can close it
		}
	}
	w.Orders = map[sim.OrderID]*sim.Order{
		1: order(1, gone, keeper, gone),          // he paid; the keeper holds the coin
		2: order(2, keeper, gone, keeper),        // he sold; the keeper paid
		3: order(3, keeper, smith, gone),         // the keeper bought it for him
		4: order(4, stay, keeper, stay),          // a traveler still here
		5: order(5, keeper, smith, keeper),       // residents only
		6: order(6, keeper, smith, keeper, stay), // shared with a traveler still here
	}
	seenAt := now.Add(-2 * time.Hour)
	w.RecordContact(keeper, gone, seenAt)
	w.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
		keeper: {gone: {At: seenAt, PlaceKind: sim.SightingPlaceRoad}},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (before downtime): %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld (boot): %v", err)
	}
	if loaded.Actors[gone] != nil {
		t.Fatalf("the traveler whose stay ended is still in the village after boot")
	}
	if loaded.Actors[stay] == nil {
		t.Fatalf("the mid-stay traveler was not rehydrated")
	}
	want := map[sim.OrderID]sim.OrderState{
		1: sim.OrderStateExpired, 2: sim.OrderStateExpired, 3: sim.OrderStateExpired,
		4: sim.OrderStateReady, 5: sim.OrderStateReady, 6: sim.OrderStateReady,
	}
	for id, st := range want {
		if o := loaded.Orders[id]; o == nil || o.State != st {
			t.Errorf("order %d after boot = %+v, want %s", id, o, st)
		}
	}
	// Order 1: no one to refund, the keeper keeps the 4. Order 2: the keeper gets
	// his 4 back with no one to debit. Order 3: the smith refunds the keeper 4.
	if got := loaded.Actors[keeper].Coins; got != 28 {
		t.Errorf("keeper coins after boot = %d, want 28", got)
	}
	if got := loaded.Actors[smith].Coins; got != 16 {
		t.Errorf("smith coins after boot = %d, want 16", got)
	}
	if _, ok := loaded.ContactLedger[keeper][gone]; !ok {
		t.Error("the keeper's contact with the departed traveler did not survive the boot")
	}
	if _, ok := loaded.SightingLedger[keeper][gone]; !ok {
		t.Error("the keeper's sighting of the departed traveler did not survive the boot")
	}

	// A checkpoint and a second boot: the closed orders stay closed (gone from
	// the in-flight set), the open ones stay open, the records stay.
	if err := SaveWorld(ctx, repo, loaded.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (after boot): %v", err)
	}
	reloaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld (second boot): %v", err)
	}
	for id, st := range want {
		o := reloaded.Orders[id]
		if st == sim.OrderStateExpired {
			if o != nil && o.State != sim.OrderStateExpired {
				t.Errorf("order %d reloaded as %s after its Expired checkpoint", id, o.State)
			}
			continue
		}
		if o == nil || o.State != sim.OrderStateReady {
			t.Errorf("order %d after second boot = %+v, want still Ready", id, o)
		}
	}
	if got := reloaded.Actors[keeper].Coins; got != 28 {
		t.Errorf("keeper coins after second boot = %d, want 28 (settled once)", got)
	}
	if _, ok := reloaded.ContactLedger[keeper][gone]; !ok {
		t.Error("the contact did not survive the second boot")
	}
	if _, ok := reloaded.SightingLedger[keeper][gone]; !ok {
		t.Error("the sighting did not survive the second boot")
	}
}
