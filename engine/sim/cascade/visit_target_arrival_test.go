package cascade

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// visit_target_arrival_test.go — LLM-1064, wiring level. A real move_to a well
// whose ring tile on the walker's side is won by a bench (its pin 2 tiles from
// the well's, lower id). The real ActorArrived subscriber (registered as in
// production) must start the drink AT THE WELL — which needs finishArrival to
// stamp the visit target before it emits the arrival — and completing it must
// apply the well's -8 burst.
func TestObjectRefreshArrival_WalkToWellOnABenchWonTileDrinksThere(t *testing.T) {
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(allGrassTerrain())
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"well":  {ID: "well", Category: "prop"},
		"bench": {ID: "bench", Category: "prop"},
	})
	anchor := sim.WorldPos{X: 320, Y: 320}
	m1, z, m3 := -1, 0, -3
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		// Well pin = anchor + (-1, 0).
		"well": {ID: "well", DisplayName: "Well", AssetID: "well", Pos: anchor,
			LoiterOffsetX: &m1, LoiterOffsetY: &z,
			Refreshes: []*sim.ObjectRefresh{{Attribute: "thirst", Amount: -8}}},
		// Bench pin = anchor + (1, 0): 2 tiles east of the well's pin.
		"a_bench": {ID: "a_bench", DisplayName: "Bench", AssetID: "bench",
			Pos:           sim.WorldPos{X: anchor.X + 4*sim.TileSize, Y: anchor.Y + 3*sim.TileSize},
			LoiterOffsetX: &m3, LoiterOffsetY: &m3},
	})
	a := anchor.Tile()
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"walker": {ID: "walker", DisplayName: "Walker", Kind: sim.KindNPCStateful,
			Pos: sim.TilePos{X: a.X + 8, Y: a.Y}, Needs: map[sim.NeedKey]int{"thirst": 20}},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	RegisterObjectRefreshArrival(w)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	now := time.Now().UTC()
	if _, err := w.Send(sim.MoveToObject("walker", "well", now)); err != nil {
		t.Fatalf("MoveToObject: %v", err)
	}
	type state struct {
		moving   bool
		owner    sim.VillageObjectID
		activity *sim.SourceActivity
		thirst   int
	}
	read := func() state {
		res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			ac := world.Actors["walker"]
			owner, _ := sim.ResolveLoiteringObject(world.VillageObjects, world.Assets, ac.Pos, sim.LoiterAttributionTiles)
			var act *sim.SourceActivity
			if ac.SourceActivity != nil {
				cp := *ac.SourceActivity
				act = &cp
			}
			return state{moving: ac.MoveIntent != nil, owner: owner, activity: act, thirst: ac.Needs["thirst"]}, nil
		}})
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return res.(state)
	}
	var s state
	for i := 0; i < 200; i++ {
		now = now.Add(time.Second)
		if _, err := w.Send(sim.EvaluateLocomotion(now)); err != nil {
			t.Fatalf("locomotion: %v", err)
		}
		if s = read(); !s.moving {
			break
		}
	}
	if s.moving {
		t.Fatal("the walk never ended")
	}
	if s.owner != "a_bench" {
		t.Fatalf("fixture: the walk ended on a tile that resolves to %q; want the bench", s.owner)
	}
	if s.activity == nil || s.activity.Kind != sim.SourceActivityRefresh || s.activity.ObjectID != "well" {
		t.Fatalf("the arrival subscriber started %+v, want a refresh at the well", s.activity)
	}
	// Let the production completion sweep land it: pull the window's end into
	// the past and run the ticker until the drink applies.
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["walker"].SourceActivity.Until = time.Now().UTC().Add(-time.Second)
		return nil, nil
	}}); err != nil {
		t.Fatalf("expire window: %v", err)
	}
	go sim.RunSourceActivityTicker(ctx, w)
	deadline := time.Now().Add(10 * time.Second)
	got := read().thirst
	for got == 20 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		got = read().thirst
	}
	if got != 12 {
		t.Errorf("thirst = %d after the drink, want 12 (20 - 8 at the well)", got)
	}
}
