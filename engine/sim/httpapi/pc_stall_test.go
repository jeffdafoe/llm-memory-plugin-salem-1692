package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_stall_test.go — LLM-753 shelf read for the player's stall window.

// stallWorld stands up a running world with one stall whose keeper makes
// nails (16 held: a pile), gathers sage (3 held: a few), makes one skillet
// (one), and carries flour he does not deal in (not on the shelf).
func stallWorld(t *testing.T) *sim.World {
	t.Helper()
	w := seededWorld(t)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
			"nail":    {Name: "nail", DisplayLabel: "Nails", Description: "Square iron nails."},
			"sage":    {Name: "sage"},
			"skillet": {Name: "skillet", DisplayLabel: "Skillet"},
			"flour":   {Name: "flour", DisplayLabel: "Flour"},
		}
		world.Structures["stall"] = &sim.Structure{ID: "stall", DisplayName: "Stall"}
		world.VillageObjects["stall"] = &sim.VillageObject{ID: "stall"}
		world.Actors["npc-keeper"] = &sim.Actor{
			ID: "npc-keeper", DisplayName: "Keeper", Kind: sim.KindNPCStateful,
			State: sim.StateIdle, Pos: sim.TilePos{X: 3, Y: 4},
			WorkStructureID: "stall",
			RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
				{Item: "nail", Source: sim.RestockSourceProduce},
				{Item: "sage", Source: sim.RestockSourceForage},
				{Item: "skillet", Source: sim.RestockSourceProduce},
			}},
			Goods: sim.GoodsOf(map[sim.ItemKind]int{"nail": 16, "sage": 3, "skillet": 1, "flour": 20}),
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed stall world: %v", err)
	}
	return w
}

func TestHandlePCStall_ShelfTiersAndOrder(t *testing.T) {
	srv := NewServer(stallWorld(t), okAuth{})

	rec := get(t, srv, "/api/village/pc/stall?structure_id=stall")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var res pcStallResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if res.StructureID != "stall" {
		t.Errorf("structure_id = %q, want stall", res.StructureID)
	}
	// Sorted by label; sage has no catalog label and falls back to its kind.
	// Only the nail has a description (LLM-894); the rest carry none.
	want := []pcStallWareDTO{
		{Item: "nail", DisplayLabel: "Nails", Stock: stallStockPlenty, Description: "Square iron nails."},
		{Item: "skillet", DisplayLabel: "Skillet", Stock: stallStockOne},
		{Item: "sage", DisplayLabel: "sage", Stock: stallStockFew},
	}
	if len(res.Wares) != len(want) {
		t.Fatalf("wares = %+v, want %+v", res.Wares, want)
	}
	for i := range want {
		if res.Wares[i] != want[i] {
			t.Errorf("wares[%d] = %+v, want %+v", i, res.Wares[i], want[i])
		}
	}
}

func TestHandlePCStall_BadRequests(t *testing.T) {
	srv := NewServer(stallWorld(t), okAuth{})
	status := func(path string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+testToken)
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code
	}
	if code := status("/api/village/pc/stall"); code != http.StatusBadRequest {
		t.Errorf("no structure_id: status = %d, want 400", code)
	}
	if code := status("/api/village/pc/stall?structure_id=nowhere"); code != http.StatusNotFound {
		t.Errorf("unknown structure: status = %d, want 404", code)
	}
}

func TestStallStockTier(t *testing.T) {
	cases := map[int]string{1: stallStockOne, 2: stallStockFew, 5: stallStockFew, 6: stallStockPlenty, 90: stallStockPlenty}
	for spare, want := range cases {
		if got := stallStockTier(spare); got != want {
			t.Errorf("stallStockTier(%d) = %q, want %q", spare, got, want)
		}
	}
}

// LLM-1248: making lists the kinds the stall's keepers have a batch of in the
// works — sorted, each once — and is an empty list, not null, when nothing is.
func TestHandlePCStall_Making(t *testing.T) {
	w := stallWorld(t)
	read := func() []string {
		t.Helper()
		rec := get(t, NewServer(w, okAuth{}), "/api/village/pc/stall?structure_id=stall")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode: %v", err)
		}
		var making []string
		if string(raw["making"]) == "null" || json.Unmarshal(raw["making"], &making) != nil {
			t.Fatalf("making = %s, want a list", raw["making"])
		}
		return making
	}
	if got := read(); len(got) != 0 {
		t.Fatalf("idle stall: making = %v, want []", got)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["npc-keeper"].ProductionActivity = &sim.ProductionActivity{Item: "skillet", BatchQty: 1, RemainingSeconds: 600}
		// A second worker at the stall making nails, another making skillets
		// (listed once), and a smith elsewhere whose batch is not this stall's.
		world.Actors["npc-hand"] = &sim.Actor{ID: "npc-hand", Kind: sim.KindNPCStateful, WorkStructureID: "stall",
			ProductionActivity: &sim.ProductionActivity{Item: "nail", BatchQty: 20, RemainingSeconds: 600}}
		world.Actors["npc-hand-2"] = &sim.Actor{ID: "npc-hand-2", Kind: sim.KindNPCStateful, WorkStructureID: "stall",
			ProductionActivity: &sim.ProductionActivity{Item: "skillet", BatchQty: 1, RemainingSeconds: 600}}
		// A player assigned to the stall with a batch of their own: not a keeper.
		world.Actors["pc-smith"] = &sim.Actor{ID: "pc-smith", Kind: sim.KindPC, WorkStructureID: "stall",
			ProductionActivity: &sim.ProductionActivity{Item: "axe", BatchQty: 1, RemainingSeconds: 600}}
		world.Actors["npc-other"] = &sim.Actor{ID: "npc-other", Kind: sim.KindNPCStateful, WorkStructureID: "elsewhere",
			ProductionActivity: &sim.ProductionActivity{Item: "horseshoe", BatchQty: 4, RemainingSeconds: 600}}
		return nil, nil
	}}); err != nil {
		t.Fatalf("start batches: %v", err)
	}
	got := read()
	if len(got) != 2 || got[0] != "nail" || got[1] != "skillet" {
		t.Errorf("making = %v, want [nail skillet]", got)
	}
}

// LLM-1256: making_progress gives how far along each batch is; with two
// keepers making the same good, the one further along; a batch whose total is
// not known reads as just begun; an empty map, not null, when nothing is made.
func TestHandlePCStall_MakingProgress(t *testing.T) {
	w := stallWorld(t)
	read := func() map[string]float64 {
		t.Helper()
		rec := get(t, NewServer(w, okAuth{}), "/api/village/pc/stall?structure_id=stall")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode: %v", err)
		}
		var progress map[string]float64
		if string(raw["making_progress"]) == "null" || json.Unmarshal(raw["making_progress"], &progress) != nil {
			t.Fatalf("making_progress = %s, want an object", raw["making_progress"])
		}
		return progress
	}
	if got := read(); len(got) != 0 {
		t.Fatalf("idle stall: making_progress = %v, want {}", got)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["npc-keeper"].ProductionActivity = &sim.ProductionActivity{Item: "skillet", BatchQty: 1, RemainingSeconds: 900, TotalSeconds: 1200}
		world.Actors["npc-hand"] = &sim.Actor{ID: "npc-hand", Kind: sim.KindNPCStateful, WorkStructureID: "stall",
			ProductionActivity: &sim.ProductionActivity{Item: "skillet", BatchQty: 1, RemainingSeconds: 300, TotalSeconds: 1200}}
		world.Actors["npc-hand-2"] = &sim.Actor{ID: "npc-hand-2", Kind: sim.KindNPCStateful, WorkStructureID: "stall",
			ProductionActivity: &sim.ProductionActivity{Item: "nail", BatchQty: 20, RemainingSeconds: 600}}
		return nil, nil
	}}); err != nil {
		t.Fatalf("start batches: %v", err)
	}
	got := read()
	if len(got) != 2 || got["skillet"] != 0.75 || got["nail"] != 0 {
		t.Errorf("making_progress = %v, want skillet 0.75 (the hand further along), nail 0 (total not known)", got)
	}
}

// LLM-1256: last_made gives when the latest batch of each good landed at the
// stall, over all its keepers (a player's batches are not the stall's); an
// empty object, not null, when none has.
func TestHandlePCStall_LastMade(t *testing.T) {
	w := stallWorld(t)
	read := func() map[string]int64 {
		t.Helper()
		rec := get(t, NewServer(w, okAuth{}), "/api/village/pc/stall?structure_id=stall")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode: %v", err)
		}
		var made map[string]int64
		if string(raw["last_made"]) == "null" || json.Unmarshal(raw["last_made"], &made) != nil {
			t.Fatalf("last_made = %s, want an object", raw["last_made"])
		}
		return made
	}
	if got := read(); len(got) != 0 {
		t.Fatalf("nothing made: last_made = %v, want {}", got)
	}
	early := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["npc-keeper"].RecentProduce = []sim.ProduceEvent{{Item: "skillet", Qty: 1, At: early}, {Item: "nail", Qty: 20, At: early}}
		world.Actors["npc-hand"] = &sim.Actor{ID: "npc-hand", Kind: sim.KindNPCStateful, WorkStructureID: "stall",
			RecentProduce: []sim.ProduceEvent{{Item: "skillet", Qty: 1, At: late}}}
		world.Actors["pc-smith"] = &sim.Actor{ID: "pc-smith", Kind: sim.KindPC, WorkStructureID: "stall",
			RecentProduce: []sim.ProduceEvent{{Item: "nail", Qty: 20, At: late}}}
		return nil, nil
	}}); err != nil {
		t.Fatalf("record batches: %v", err)
	}
	got := read()
	if len(got) != 2 || got["skillet"] != late.UnixMilli() || got["nail"] != early.UnixMilli() {
		t.Errorf("last_made = %v, want skillet %d (the hand's, later), nail %d (not the player's)", got, late.UnixMilli(), early.UnixMilli())
	}
}
