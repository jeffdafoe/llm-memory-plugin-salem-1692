package pg

// Real-pg integration tests for SaveWorld (ZBBS-WORK-249). Run against an
// embedded Postgres with the full prod-baseline schema applied; skipped
// under `go test -short`.
//
// The SaveWorld unit tests (save_world_test.go) prove orchestration —
// call order, atomic commit, rollback-on-error — with spy repos. These
// tests prove the part spies can't: that the seven REAL SaveSnapshots
// compose inside one genuine Tx (gen-marker bumps + delete-stale sweeps
// against the real schema and its constraints), commit, and reload via the
// real LoadWorld. This is the end-to-end checkpoint roundtrip.

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// checkpointableWorld builds a NewWorld with the minimum world-level state a
// real checkpoint requires: a valid phase and non-zero durable scheduler
// timestamps. NewWorld leaves these zero-value, which Environment.SaveSnapshot
// correctly rejects (a real running world always has them set by the time it
// checkpoints). Aggregate maps start empty; callers populate as needed.
func checkpointableWorld(repo sim.Repository) *sim.World {
	w := sim.NewWorld(repo)
	ts := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	w.Phase = sim.PhaseDay
	w.Environment = sim.WorldEnvironment{
		Now:              ts,
		LastTransitionAt: ts,
		LastRotationAt:   ts,
		LastNeedsTickAt:  ts,
	}
	return w
}

// TestIntegration_SaveWorld_EmptyRoundTrip — checkpoint a World with no
// aggregates, then cold-load it back with requireAllImpl=true. Proves all
// seven SaveSnapshots run + commit in one Tx against the real schema (every
// gen sequence bumps, every delete-stale sweeps its empty table, the
// environment singleton is seeded) and that LoadWorld then reads a clean
// empty World with no errNotImpl from any sub-repo.
func TestIntegration_SaveWorld_EmptyRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	if err := SaveWorld(ctx, repo, checkpointableWorld(repo).BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (empty): %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld after empty checkpoint: %v", err)
	}
	if len(loaded.VillageObjects) != 0 {
		t.Errorf("VillageObjects = %d, want 0", len(loaded.VillageObjects))
	}
	if len(loaded.Structures) != 0 {
		t.Errorf("Structures = %d, want 0", len(loaded.Structures))
	}
	if len(loaded.Huddles) != 0 {
		t.Errorf("Huddles = %d, want 0", len(loaded.Huddles))
	}
	if len(loaded.Scenes) != 0 {
		t.Errorf("Scenes = %d, want 0", len(loaded.Scenes))
	}
	if len(loaded.Actors) != 0 {
		t.Errorf("Actors = %d, want 0", len(loaded.Actors))
	}
	if len(loaded.Orders) != 0 {
		t.Errorf("Orders = %d, want 0", len(loaded.Orders))
	}
	if loaded.Phase != sim.PhaseDay {
		t.Errorf("Phase = %q, want %q (environment singleton should round-trip)", loaded.Phase, sim.PhaseDay)
	}
}

// TestIntegration_SaveWorld_WritesNoItemKinds — LLM-1043: the checkpoint
// never writes item_kind. Two kinds in the live catalog that the DB lacks —
// one in the shape an engine-minted 'unknown' kind used to have, one an
// ordinary authored good — are not persisted by SaveWorld, the table is
// unchanged, and a reload brings neither back.
func TestIntegration_SaveWorld_WritesNoItemKinds(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	countKinds := func() int {
		t.Helper()
		var n int
		if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM item_kind`).Scan(&n); err != nil {
			t.Fatalf("count item_kind: %v", err)
		}
		return n
	}
	before := countKinds()

	w := checkpointableWorld(repo)
	w.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
		"moonbeam":          {Name: "moonbeam", DisplayLabel: "moonbeam", Category: "unknown"},
		"llm1043_live_loaf": {Name: "llm1043_live_loaf", DisplayLabel: "Loaf", Category: sim.ItemCategoryFood},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	if after := countKinds(); after != before {
		t.Errorf("item_kind rows = %d after the checkpoint, want %d (unchanged)", after, before)
	}
	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	for _, k := range []sim.ItemKind{"moonbeam", "llm1043_live_loaf"} {
		if _, ok := loaded.ItemKinds[k]; ok {
			t.Errorf("reload carries the %s kind", k)
		}
	}
}

// TestIntegration_SaveWorld_PopulatedRoundTrip — checkpoint a World holding
// a couple of village_objects (the one checkpoint aggregate with a real-pg
// builder to borrow), reload, and confirm they survive. A standalone VO
// that isn't also a structure is valid (the shared-identity bridge is
// one-way: every structure needs a VO, not vice-versa).
func TestIntegration_SaveWorld_PopulatedRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	w := checkpointableWorld(repo)
	w.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(uuidObj1): {ID: sim.VillageObjectID(uuidObj1), AssetID: sim.AssetID(uuidAssetWell), EntryPolicy: sim.EntryPolicyOpen},
		sim.VillageObjectID(uuidObj2): {ID: sim.VillageObjectID(uuidObj2), AssetID: sim.AssetID(uuidAssetLamp), EntryPolicy: sim.EntryPolicyClosed},
	}

	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (populated): %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld after populated checkpoint: %v", err)
	}
	if len(loaded.VillageObjects) != 2 {
		t.Fatalf("VillageObjects = %d, want 2", len(loaded.VillageObjects))
	}
	if loaded.VillageObjects[sim.VillageObjectID(uuidObj1)] == nil ||
		loaded.VillageObjects[sim.VillageObjectID(uuidObj2)] == nil {
		t.Errorf("expected both village_objects to round-trip, got %v", loaded.VillageObjects)
	}
}

// TestIntegration_SaveWorld_ProductionActivityRoundTrip is the LLM-319
// checkpoint contract for the one-shot production cycle. A cycle runs tens of
// minutes and its recipe inputs are consumed AT START, so the in-flight window
// (Item / BatchQty / RemainingSeconds, riding the actor row's three production
// columns) must survive a checkpoint + reload — a transient window would eat
// the inputs on every deploy. LastProgressAt is deliberately NOT persisted: it
// must come back ZERO so the first post-restart produce tick stamps the anchor
// without crediting, and engine downtime never counts as work. An idle actor
// (nil activity) writes the ” / 0 / 0 sentinel and must come back nil.
func TestIntegration_SaveWorld_ProductionActivityRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	const (
		cookID = sim.ActorID("dddddddd-0000-0000-0000-00000000d319")
		bareID = sim.ActorID("eeeeeeee-0000-0000-0000-00000000e319")
	)
	started := time.Date(2026, 7, 6, 9, 30, 0, 0, time.UTC)
	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		cookID: {ID: cookID, DisplayName: "Cook", State: sim.StateIdle,
			ProductionActivity: &sim.ProductionActivity{
				Item: "stew", BatchQty: 5, RemainingSeconds: 1800, LastProgressAt: started,
			}},
		bareID: {ID: bareID, DisplayName: "Bare", State: sim.StateIdle},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	cook := loaded.Actors[cookID]
	if cook == nil {
		t.Fatalf("cook actor did not round-trip")
	}
	pa := cook.ProductionActivity
	if pa == nil {
		t.Fatalf("ProductionActivity = nil after reload — the in-flight cycle must survive restart (its inputs are already spent)")
	}
	if pa.Item != "stew" || pa.BatchQty != 5 || pa.RemainingSeconds != 1800 {
		t.Errorf("ProductionActivity = %s/%d/%d after reload, want stew/5/1800", pa.Item, pa.BatchQty, pa.RemainingSeconds)
	}
	if !pa.LastProgressAt.IsZero() {
		t.Errorf("LastProgressAt = %v after reload, want zero — downtime must never count as work (LLM-319)", pa.LastProgressAt)
	}
	bare := loaded.Actors[bareID]
	if bare == nil {
		t.Fatalf("bare actor did not round-trip")
	}
	if bare.ProductionActivity != nil {
		t.Errorf("idle ProductionActivity = %+v after reload, want nil (the '' / 0 / 0 sentinel)", bare.ProductionActivity)
	}
}

// LLM-1538: a batch that was begun before a restart keeps what was taken for it, so its
// record can name the materials. "Not known" (nil, a batch from before the column) and
// "needs none" (empty) must stay two different things.
func TestIntegration_SaveWorld_ProductionInputsRoundTrip(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	const id = sim.ActorID("dddddddd-0000-0000-0000-000000001538")
	for name, want := range map[string][]sim.ItemKindQty{
		"materials": {{Kind: "flour", Qty: 2}, {Kind: "water", Qty: 5}},
		"none":      {},
		"not known": nil,
	} {
		t.Run(name, func(t *testing.T) {
			w := checkpointableWorld(repo)
			w.Actors = map[sim.ActorID]*sim.Actor{id: {
				ID: id, DisplayName: "Cook", State: sim.StateIdle,
				ProductionActivity: &sim.ProductionActivity{Item: "porridge", BatchQty: 6, RemainingSeconds: 1800, Inputs: want},
			}}
			if err := SaveWorld(t.Context(), repo, w.BuildCheckpointSnapshot()); err != nil {
				t.Fatalf("SaveWorld: %v", err)
			}
			loaded, err := LoadWorld(t.Context(), repo, true /*requireAllImpl*/)
			if err != nil {
				t.Fatalf("LoadWorld: %v", err)
			}
			pa := loaded.Actors[id].ProductionActivity
			if pa == nil || !slices.Equal(pa.Inputs, want) || (pa.Inputs == nil) != (want == nil) {
				t.Errorf("after the restart: %+v, want inputs %#v", pa, want)
			}
		})
	}
}

// LLM-1192: a restart does not make a worn spare new.
func TestIntegration_SaveWorld_WornSparesRoundTrip(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	const id = sim.ActorID("dddddddd-0000-0000-0000-000000001192")
	// actor_inventory.item_kind FKs to item_kind(name).
	if _, err := f.Pool.Exec(t.Context(),
		`INSERT INTO item_kind (name, display_label, category) VALUES ('coat', 'Coat', 'clothing'), ('bread', 'Bread', 'food')`,
	); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}
	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		id: {ID: id, DisplayName: "John", State: sim.StateIdle,
			Goods: sim.GoodsOf(map[sim.ItemKind]int{"coat": 3, "bread": 1}).WithSpares(map[sim.ItemKind][]int{"coat": {5, 90}})},
	}
	if err := SaveWorld(t.Context(), repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	loaded, err := LoadWorld(t.Context(), repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	if got := loaded.Actors[id].Goods.Rows(); !slices.Equal(got["coat"].Spares, []int{5, 90}) {
		t.Errorf("WornSpares = %v after reload, want coat:[5 90]", got)
	}
}

// LLM-1462: a restart keeps who a good was bought of. A good with no known seller
// stays without one.
func TestIntegration_SaveWorld_BoughtFromRoundTrip(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	const id = sim.ActorID("dddddddd-0000-0000-0000-000000001462")
	if _, err := f.Pool.Exec(t.Context(),
		`INSERT INTO item_kind (name, display_label, category) VALUES ('coat', 'Coat', 'clothing'), ('hood', 'Hood', 'clothing'), ('bread', 'Bread', 'food')`,
	); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}
	bought := sim.Purchase{Seller: "Obadiah Brewster the factor", At: time.Date(2026, 12, 18, 13, 16, 0, 0, time.UTC)}
	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		id: {ID: id, DisplayName: "Gideon", State: sim.StateIdle,
			Goods: sim.GoodsOf(map[sim.ItemKind]int{"coat": 1, "bread": 1, "hood": 2}).WithBought(map[sim.ItemKind]sim.Purchase{"coat": bought, "hood": {Seller: "Josiah Thorne"}})},
	}
	if err := SaveWorld(t.Context(), repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	loaded, err := LoadWorld(t.Context(), repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	got := loaded.Actors[id].Goods.Rows()
	if from := got["coat"].Bought; from.Seller != bought.Seller || !from.At.Equal(bought.At) || got["bread"].Bought.Seller != "" {
		t.Errorf("BoughtFrom = %v after reload, want coat:%v and the hood", got, bought)
	}
	if want := (sim.Purchase{Seller: "Josiah Thorne"}); got["hood"].Bought != want {
		t.Errorf("hood = %v after reload, want %v: bought at more than one time", got["hood"].Bought, want)
	}
	// NULL and not a stored year 1, which would load as the same zero time.
	var noTime bool
	if err := f.Pool.QueryRow(t.Context(),
		`SELECT bought_at IS NULL FROM actor_inventory WHERE actor_id = $1 AND item_kind = 'hood'`, string(id),
	).Scan(&noTime); err != nil || !noTime {
		t.Errorf("hood: bought_at IS NULL = %v (%v), want true", noTime, err)
	}
}

// TestIntegration_SaveWorld_DeleteStaleAcrossCheckpoints — a second
// checkpoint with a smaller set must prune rows the first one wrote, end
// to end through SaveWorld. This proves the per-aggregate gen-marker
// delete-stale sweep fires when driven by the orchestrator (the "an actor
// who left is removed, not leaked" property at the SaveWorld level).
func TestIntegration_SaveWorld_DeleteStaleAcrossCheckpoints(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	w := checkpointableWorld(repo)
	w.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(uuidObj1): {ID: sim.VillageObjectID(uuidObj1), AssetID: sim.AssetID(uuidAssetWell), EntryPolicy: sim.EntryPolicyOpen},
		sim.VillageObjectID(uuidObj2): {ID: sim.VillageObjectID(uuidObj2), AssetID: sim.AssetID(uuidAssetLamp), EntryPolicy: sim.EntryPolicyClosed},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (two VOs): %v", err)
	}

	// Second checkpoint drops obj2.
	w.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(uuidObj1): {ID: sim.VillageObjectID(uuidObj1), AssetID: sim.AssetID(uuidAssetWell), EntryPolicy: sim.EntryPolicyOpen},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (one VO): %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld after prune: %v", err)
	}
	if len(loaded.VillageObjects) != 1 {
		t.Fatalf("VillageObjects = %d, want 1 (obj2 should be swept)", len(loaded.VillageObjects))
	}
	if loaded.VillageObjects[sim.VillageObjectID(uuidObj1)] == nil {
		t.Error("obj1 should survive the second checkpoint")
	}
	if _, gone := loaded.VillageObjects[sim.VillageObjectID(uuidObj2)]; gone {
		t.Error("obj2 should have been pruned by the delete-stale sweep")
	}
}

// TestIntegration_SaveWorld_SameWindowOrderAndRoomGrant — ZBBS-HOME-451
// regression. An order minted, accepted, and delivered with a room grant
// all inside ONE checkpoint window means the pay_ledger row and the
// room_access row referencing it (granted_via_ledger_id, the one
// cross-aggregate FK that survived the v2 purge — and it is NOT deferred)
// are both new to the same SaveWorld. Saving Actors before Orders aborts
// the checkpoint at statement time — permanently, since the same snapshot
// re-fails every cycle (the 2026-06-12 live wedge: instant-settle lodging
// hits this in ~3s). SaveWorld must run Orders before Actors so the FK
// target exists when the grant upserts.
func TestIntegration_SaveWorld_SameWindowOrderAndRoomGrant(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	// pay_ledger.item_kind carries a real FK to the item_kind reference
	// table, which the engine loads at startup and never checkpoints.
	if _, err := f.Pool.Exec(ctx,
		`INSERT INTO item_kind (name, display_label, category) VALUES ('nights_stay', 'Lodging', 'lodging')`); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}

	const (
		lodgerID = sim.ActorID("aaaaaaaa-0000-0000-0000-00000000a451")
		keeperID = sim.ActorID("bbbbbbbb-0000-0000-0000-00000000b451")
		innID    = sim.StructureID("cccccccc-0000-0000-0000-00000000c451")
		roomID   = sim.RoomID(22)
		ledgerID = 259
	)
	ts := time.Date(2026, 6, 12, 22, 1, 49, 0, time.UTC)
	checkout := ts.Add(17 * time.Hour)

	w := checkpointableWorld(repo)
	// A structure shares its id with a village_object (the shared-identity
	// bridge LoadWorld enforces), so the inn needs both rows.
	w.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(innID): {ID: sim.VillageObjectID(innID), AssetID: sim.AssetID(uuidAssetWell), EntryPolicy: sim.EntryPolicyOpen},
	}
	w.Structures = map[sim.StructureID]*sim.Structure{
		innID: {ID: innID, DisplayName: "Inn", Rooms: []*sim.Room{
			{ID: roomID, StructureID: innID, Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
		}},
	}
	w.Actors = map[sim.ActorID]*sim.Actor{
		lodgerID: {ID: lodgerID, DisplayName: "Lodger", State: sim.StateIdle, Coins: 65,
			RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
				{RoomID: roomID, Source: sim.AccessSourceLedger}: {
					RoomID: roomID, Source: sim.AccessSourceLedger,
					LedgerID: ledgerID, ExpiresAt: &checkout, Active: true, CreatedAt: ts,
				},
			}},
		keeperID: {ID: keeperID, DisplayName: "Keeper", State: sim.StateIdle, Coins: 85},
	}
	delivered := ts.Add(3 * time.Second)
	w.Orders = map[sim.OrderID]*sim.Order{
		ledgerID: {
			ID: ledgerID, LedgerID: ledgerID, State: sim.OrderStateDelivered,
			BuyerID: lodgerID, SellerID: keeperID, Item: "nights_stay", Qty: 1, Amount: 4,
			ConsumerIDs: []sim.ActorID{lodgerID},
			CreatedAt:   ts, DeliveredAt: &delivered, ReadyBy: ts.Truncate(24 * time.Hour), ExpiresAt: checkout,
		},
	}

	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (same-window order + room grant): %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld after same-window checkpoint: %v", err)
	}
	lodger := loaded.Actors[lodgerID]
	if lodger == nil {
		t.Fatal("lodger did not round-trip")
	}
	grant := lodger.RoomAccess[sim.RoomAccessKey{RoomID: roomID, Source: sim.AccessSourceLedger}]
	if grant == nil {
		t.Fatal("room grant did not round-trip")
	}
	if grant.LedgerID != ledgerID || !grant.Active {
		t.Errorf("grant = ledger %d active %v, want ledger %d active true", grant.LedgerID, grant.Active, ledgerID)
	}
	// The delivered order is terminal, so LoadWorld doesn't rehydrate it —
	// assert the durable pay_ledger row (the FK target) landed instead.
	var ledgerState string
	if err := f.Pool.QueryRow(ctx,
		`SELECT state FROM pay_ledger WHERE id = $1`, ledgerID).Scan(&ledgerState); err != nil {
		t.Fatalf("pay_ledger row %d did not persist: %v", ledgerID, err)
	}
	if ledgerState != "accepted" {
		t.Errorf("pay_ledger state = %q, want accepted", ledgerState)
	}
}

// TestIntegration_SaveWorld_KnownPlaceRoundTrip — LLM-77. An actor's durable
// world-memory (actor_known_place) survives a real checkpoint → cold-load: the
// place_ref (uuid), place_kind, the JSONB affordance array, and both
// timestamps round-trip through Postgres and the gen-marker tier. Exercises the
// real upsert (step 33) + loadAllKnownPlaces scan/unmarshal against the schema
// the LLM-77 migration produced.
func TestIntegration_SaveWorld_KnownPlaceRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	const (
		actorID = sim.ActorID("dddddddd-0000-0000-0000-00000000d077")
		bushRef = sim.PlaceRef("eeeeeeee-0000-0000-0000-00000000e077")
		shopRef = sim.PlaceRef("ffffffff-0000-0000-0000-00000000f077")
	)
	learned := time.Date(2026, 6, 12, 9, 0, 0, 0, time.UTC)
	visited := time.Date(2026, 6, 12, 14, 30, 0, 0, time.UTC)

	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		actorID: {ID: actorID, DisplayName: "Prudence", State: sim.StateIdle, Kind: sim.KindNPCStateful,
			KnownPlaces: map[sim.PlaceRef]*sim.KnownPlace{
				bushRef: {Ref: bushRef, Kind: sim.PlaceKindObject,
					Affordances:    []string{"free_source:thirst", "gather:raspberries"},
					FirstLearnedAt: learned, LastExperiencedAt: visited},
				shopRef: {Ref: shopRef, Kind: sim.PlaceKindStructure,
					Affordances:    []string{"vendor:bread"},
					FirstLearnedAt: learned, LastExperiencedAt: learned},
			}},
	}

	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (known places): %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld after known-place checkpoint: %v", err)
	}
	a := loaded.Actors[actorID]
	if a == nil {
		t.Fatal("actor did not round-trip")
	}
	if len(a.KnownPlaces) != 2 {
		t.Fatalf("KnownPlaces = %d, want 2", len(a.KnownPlaces))
	}
	bush := a.KnownPlaces[bushRef]
	if bush == nil {
		t.Fatal("bush known-place did not round-trip")
	}
	if bush.Kind != sim.PlaceKindObject {
		t.Errorf("bush kind = %q, want object", bush.Kind)
	}
	if !reflect.DeepEqual(bush.Affordances, []string{"free_source:thirst", "gather:raspberries"}) {
		t.Errorf("bush affordances = %v, want [free_source:thirst gather:raspberries]", bush.Affordances)
	}
	if !bush.FirstLearnedAt.Equal(learned) || !bush.LastExperiencedAt.Equal(visited) {
		t.Errorf("bush timestamps = (%v, %v), want (%v, %v)", bush.FirstLearnedAt, bush.LastExperiencedAt, learned, visited)
	}
	if shop := a.KnownPlaces[shopRef]; shop == nil || shop.Kind != sim.PlaceKindStructure ||
		len(shop.Affordances) != 1 || shop.Affordances[0] != "vendor:bread" {
		t.Errorf("shop known-place round-trip wrong: %+v", a.KnownPlaces[shopRef])
	}
}

// TestIntegration_SaveWorld_BareVendorAffordanceDropped — LLM-1411. Rows written
// before LLM-1316 can hold "vendor:" with no item. The load drops that token and
// keeps the rest, and the next checkpoint rewrites the stored row without it, so
// the old rows are cleaned with no migration. A place left with no affordance at
// all stays known: he has still been there.
func TestIntegration_SaveWorld_BareVendorAffordanceDropped(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	const (
		actorID  = sim.ActorID("dddddddd-0000-0000-0000-00000000d411")
		innRef   = sim.PlaceRef("eeeeeeee-0000-0000-0000-00000000e411")
		storeRef = sim.PlaceRef("ffffffff-0000-0000-0000-00000000f411")
	)
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		actorID: {ID: actorID, DisplayName: "Ezekiel", State: sim.StateIdle, Kind: sim.KindNPCStateful,
			KnownPlaces: map[sim.PlaceRef]*sim.KnownPlace{
				innRef: {Ref: innRef, Kind: sim.PlaceKindStructure,
					Affordances:    []string{"free_source:thirst", "vendor:ale"},
					FirstLearnedAt: at, LastExperiencedAt: at},
				storeRef: {Ref: storeRef, Kind: sim.PlaceKindStructure,
					Affordances:    []string{"vendor:bread"},
					FirstLearnedAt: at, LastExperiencedAt: at},
			}},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (fixture): %v", err)
	}
	// Write the old shape as SQL, not through the save code, so the test keeps
	// working if the save side ever starts to reject these tokens.
	for ref, old := range map[sim.PlaceRef]string{
		innRef:   `["free_source:thirst", "vendor:", "vendor: \t", "vendor:ale"]`,
		storeRef: `["vendor:"]`,
	} {
		tag, err := f.Pool.Exec(ctx,
			`UPDATE actor_known_place SET affordances = $3::jsonb WHERE actor_id = $1::uuid AND place_ref = $2::uuid`,
			string(actorID), string(ref), old)
		if err != nil {
			t.Fatalf("write old affordances of %s: %v", ref, err)
		}
		if tag.RowsAffected() != 1 {
			t.Fatalf("write old affordances of %s: %d rows, want 1", ref, tag.RowsAffected())
		}
	}

	stored := func(ref sim.PlaceRef) string {
		t.Helper()
		var affordances string
		if err := f.Pool.QueryRow(ctx,
			`SELECT affordances::text FROM actor_known_place WHERE actor_id = $1::uuid AND place_ref = $2::uuid`,
			string(actorID), string(ref)).Scan(&affordances); err != nil {
			t.Fatalf("read stored affordances of %s: %v", ref, err)
		}
		return affordances
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	a := loaded.Actors[actorID]
	if a == nil {
		t.Fatal("actor did not load")
	}
	if inn := a.KnownPlaces[innRef]; inn == nil || !slices.Equal(inn.Affordances, []string{"free_source:thirst", "vendor:ale"}) {
		t.Errorf("inn after load = %+v, want affordances [free_source:thirst vendor:ale]", inn)
	}
	if store := a.KnownPlaces[storeRef]; store == nil || len(store.Affordances) != 0 {
		t.Errorf("store after load = %+v, want the place kept with no affordances", store)
	}

	if err := SaveWorld(ctx, repo, loaded.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (after load): %v", err)
	}
	if got, want := stored(innRef), `["free_source:thirst", "vendor:ale"]`; got != want {
		t.Errorf("inn row after the next checkpoint = %s, want %s", got, want)
	}
	if got, want := stored(storeRef), `[]`; got != want {
		t.Errorf("store row after the next checkpoint = %s, want %s", got, want)
	}
}

// TestIntegration_SaveWorld_TownRepairRoundTrip is the LLM-737 checkpoint
// contract for a hand's town repair: the window (site, bounty, start, Until)
// rides the actor row's four town_repair columns and comes back with its
// original Until, so a restart neither adds nor takes away work. Every other
// window — a player's stepped repair, a keeper's own mend, an eat at a source
// — writes the idle sentinel and comes back nil, as before.
func TestIntegration_SaveWorld_TownRepairRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	const (
		handID   = sim.ActorID("dddddddd-0000-0000-0000-00000000d737")
		pcID     = sim.ActorID("eeeeeeee-0000-0000-0000-00000000e737")
		keeperID = sim.ActorID("ffffffff-0000-0000-0000-00000000f737")
		eaterID  = sim.ActorID("aaaaaaaa-0000-0000-0000-00000000a737")
		siteID   = sim.VillageObjectID("019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9")
	)
	started := time.Date(2026, 10, 9, 20, 5, 1, 0, time.UTC)
	until := started.Add(2 * time.Hour)
	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		handID: {ID: handID, DisplayName: "Hand", State: sim.StateIdle,
			SourceActivity: &sim.SourceActivity{
				Kind: sim.SourceActivityRepair, ObjectID: siteID, StartedAt: started, Until: until,
				Bounty: 25, PublicWorks: true,
			}},
		pcID: {ID: pcID, DisplayName: "Player", State: sim.StateIdle,
			SourceActivity: &sim.SourceActivity{
				Kind: sim.SourceActivityRepair, ObjectID: siteID, StartedAt: started, Until: started.Add(90 * time.Second),
				Bounty: 25, PublicWorks: true, Steps: 12, StepGap: 3 * time.Second,
			}},
		keeperID: {ID: keeperID, DisplayName: "Keeper", State: sim.StateIdle,
			SourceActivity: &sim.SourceActivity{
				Kind: sim.SourceActivityRepair, ObjectID: siteID, StartedAt: started, Until: until,
			}},
		eaterID: {ID: eaterID, DisplayName: "Eater", State: sim.StateIdle,
			SourceActivity: &sim.SourceActivity{
				Kind: sim.SourceActivityRefresh, ObjectID: siteID, StartedAt: started, Until: started.Add(3 * time.Second),
			}},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	hand := loaded.Actors[handID]
	if hand == nil {
		t.Fatalf("hand did not round-trip")
	}
	act := hand.SourceActivity
	if act == nil {
		t.Fatalf("SourceActivity = nil after reload — the hand's town repair must survive a restart")
	}
	if !act.IsHandTownRepair() || act.ObjectID != siteID || act.Bounty != 25 {
		t.Errorf("SourceActivity = %+v, want the hand's town repair of %s at 25", act, siteID)
	}
	if !act.StartedAt.Equal(started) || !act.Until.Equal(until) {
		t.Errorf("window = %v..%v after reload, want %v..%v (the original Until)", act.StartedAt, act.Until, started, until)
	}
	for _, id := range []sim.ActorID{pcID, keeperID, eaterID} {
		a := loaded.Actors[id]
		if a == nil {
			t.Fatalf("%s did not round-trip", id)
		}
		if a.SourceActivity != nil {
			t.Errorf("%s SourceActivity = %+v after reload, want nil (only a hand's town repair is kept)", a.DisplayName, a.SourceActivity)
		}
	}
}

// TestIntegration_SaveWorld_WrightJobRoundTrip is the LLM-1092 checkpoint
// contract for the wright's paid job: the window (business, start, Until) rides
// the town_repair columns, and wright_job_kind / wright_job_order_id add the job's
// kind and order, so a restart pauses an hour-long job instead of losing it. Both
// kinds round-trip: the repair outside and the equipment service inside. A
// keeper's own mend beside them still writes the idle sentinel.
func TestIntegration_SaveWorld_WrightJobRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	const (
		wrightID = sim.ActorID("dddddddd-0000-0000-0000-00000000d109")
		otherID  = sim.ActorID("eeeeeeee-0000-0000-0000-00000000e109")
		keeperID = sim.ActorID("ffffffff-0000-0000-0000-00000000f109")
		siteID   = sim.VillageObjectID("019dbcd2-c0b1-7bf9-98c2-0610cfb71092")
	)
	started := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	until := started.Add(time.Hour)
	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		wrightID: {ID: wrightID, DisplayName: "Wright", State: sim.StateIdle,
			SourceActivity: &sim.SourceActivity{
				Kind: sim.SourceActivityService, ObjectID: siteID, OrderID: 4242, StartedAt: started, Until: until,
			}},
		otherID: {ID: otherID, DisplayName: "Second Wright", State: sim.StateIdle,
			SourceActivity: &sim.SourceActivity{
				Kind: sim.SourceActivityRepair, ObjectID: siteID, OrderID: 4343, StartedAt: started, Until: started.Add(15 * time.Minute),
			}},
		keeperID: {ID: keeperID, DisplayName: "Keeper", State: sim.StateIdle,
			SourceActivity: &sim.SourceActivity{
				Kind: sim.SourceActivityRepair, ObjectID: siteID, StartedAt: started, Until: until,
			}},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	check := func(id sim.ActorID, kind sim.SourceActivityKind, order sim.OrderID, wantUntil time.Time) {
		t.Helper()
		a := loaded.Actors[id]
		if a == nil || a.SourceActivity == nil {
			t.Fatalf("%s: job window lost on reload", id)
		}
		act := a.SourceActivity
		if !act.IsWrightJob() || act.Kind != kind || act.OrderID != order || act.ObjectID != siteID || act.PublicWorks {
			t.Errorf("%s window = %+v, want a %s job on order %d at %s", id, act, kind, order, siteID)
		}
		if !act.StartedAt.Equal(started) || !act.Until.Equal(wantUntil) {
			t.Errorf("%s window = %v..%v, want %v..%v", id, act.StartedAt, act.Until, started, wantUntil)
		}
	}
	check(wrightID, sim.SourceActivityService, 4242, until)
	check(otherID, sim.SourceActivityRepair, 4343, started.Add(15*time.Minute))
	if k := loaded.Actors[keeperID]; k == nil || k.SourceActivity != nil {
		t.Errorf("keeper's own mend after reload = %+v, want nil (not a saved window)", k)
	}
}
