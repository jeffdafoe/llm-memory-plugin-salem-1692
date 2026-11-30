package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// visit_target_refresh_test.go — LLM-1064. A walk to a well ends on the first
// tile within one of the well's loiter pin (arrivedAtLoiterRing), and every
// in-place effect used to resolve ONE object for that tile: the named object
// with the nearest pin, ties by lowest id. A bench whose pin lies 2 tiles from
// the well's pin ties on the ring tiles between them and wins them with a lower
// id, so a walker arriving from the bench's side drank nothing. The walk's own
// target (Actor.VisitTargetObjectID) now wins while the actor stands within one
// of its pin.
//
// Geometry (tiles; A = the well's anchor):
//
//	well pin   = A + (-1, 0)  (loiter offset -1,0)
//	bench pin  = A + ( 1, 0)  (2 tiles east of the well's pin)
//	walker     = A + ( 8, 0)  (east, on the bench's side)
//
// Walking west, the first tile within one of the well's pin is A itself:
// Chebyshev 1 from both pins, won by "a_bench".

const (
	vtWellID  = sim.VillageObjectID("well")
	vtBenchID = sim.VillageObjectID("a_bench") // sorts before "well"
)

var vtWellAnchor = sim.WorldPos{X: 320, Y: 320}

func buildVisitTargetWorld(t *testing.T) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"well":  {ID: "well", Category: "prop"},
		"bench": {ID: "bench", Category: "prop"},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		vtWellID: {ID: vtWellID, DisplayName: "Well", AssetID: "well",
			Pos: vtWellAnchor, LoiterOffsetX: intp(-1), LoiterOffsetY: intp(0),
			Refreshes: []*sim.ObjectRefresh{{Attribute: "thirst", Amount: -8}}},
		// The bench's anchor sits away from the walker's row end; its offset
		// pulls its pin back to A+(1,0).
		vtBenchID: {ID: vtBenchID, DisplayName: "Bench", AssetID: "bench",
			Pos:           sim.WorldPos{X: vtWellAnchor.X + 4*sim.TileSize, Y: vtWellAnchor.Y + 3*sim.TileSize},
			LoiterOffsetX: intp(-3), LoiterOffsetY: intp(-3)},
	})
	a := vtWellAnchor.Tile()
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"walker": {ID: "walker", DisplayName: "Walker", Kind: sim.KindNPCStateful,
			Pos: sim.TilePos{X: a.X + 8, Y: a.Y}, Needs: map[sim.NeedKey]int{"thirst": 20}},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go w.Run(ctx)
	return w, cancel
}

// walkUntilArrived drives locomotion ticks until the walker's MoveIntent clears.
func walkUntilArrived(t *testing.T, w *sim.World, id sim.ActorID, now time.Time) time.Time {
	t.Helper()
	for i := 0; i < 200; i++ {
		now = now.Add(time.Second)
		if _, err := w.Send(sim.EvaluateLocomotion(now)); err != nil {
			t.Fatalf("locomotion: %v", err)
		}
		res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			return world.Actors[id].MoveIntent == nil, nil
		}})
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if res.(bool) {
			return now
		}
	}
	t.Fatal("the walk never ended")
	return now
}

type vtLanding struct {
	pos         sim.Position
	owner       sim.VillageObjectID
	visitTarget sim.VillageObjectID
}

func readLanding(t *testing.T, w *sim.World, id sim.ActorID) vtLanding {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors[id]
		owner, _ := sim.ResolveLoiteringObject(world.VillageObjects, world.Assets, a.Pos, sim.LoiterAttributionTiles)
		return vtLanding{pos: a.Pos, owner: owner, visitTarget: a.VisitTargetObjectID}, nil
	}})
	if err != nil {
		t.Fatalf("readLanding: %v", err)
	}
	return res.(vtLanding)
}

// TestVisitTarget_WalkToWellOnABenchWonTileDrinks is the LLM-1064 Done when: a
// real move_to the well, arriving on a ring tile the bench wins, and the arrival
// drink (the cascade subscriber's StartRefreshAtArrival) still drinks at the
// well: thirst drops.
func TestVisitTarget_WalkToWellOnABenchWonTileDrinks(t *testing.T) {
	w, cancel := buildVisitTargetWorld(t)
	defer cancel()

	now := time.Now().UTC()
	if _, err := w.Send(sim.MoveToObject("walker", vtWellID, now)); err != nil {
		t.Fatalf("MoveToObject: %v", err)
	}
	walkUntilArrived(t, w, "walker", now)
	l := readLanding(t, w, "walker")
	if l.owner != vtBenchID {
		t.Fatalf("fixture: the walk ended on %v, which resolves to %q; want a tile the bench wins", l.pos, l.owner)
	}
	if l.visitTarget != vtWellID {
		t.Fatalf("VisitTargetObjectID = %q after the walk, want the well", l.visitTarget)
	}

	before := needOf(t, w, "walker", "thirst")
	res, err := w.Send(sim.StartRefreshAtArrival("walker"))
	if err != nil {
		t.Fatalf("StartRefreshAtArrival: %v", err)
	}
	if r, ok := res.(sim.SourceActivityStartResult); !ok || !r.Started {
		t.Fatalf("the arrival drink did not start: %+v", res)
	}
	if n := forceComplete(t, w); n != 1 {
		t.Fatalf("completed %d activities, want 1 (the arrival drink)", n)
	}
	if after := needOf(t, w, "walker", "thirst"); after >= before {
		t.Errorf("thirst %d -> %d: the arrival drink did not land", before, after)
	}
}

// TestVisitTarget_ClearedByTheNextMove (LLM-1064): committing any move ends "the
// object I walked to", so the preference cannot follow the actor somewhere else.
func TestVisitTarget_ClearedByTheNextMove(t *testing.T) {
	w, cancel := buildVisitTargetWorld(t)
	defer cancel()

	now := time.Now().UTC()
	if _, err := w.Send(sim.MoveToObject("walker", vtWellID, now)); err != nil {
		t.Fatalf("MoveToObject: %v", err)
	}
	now = walkUntilArrived(t, w, "walker", now)
	if l := readLanding(t, w, "walker"); l.visitTarget != vtWellID {
		t.Fatalf("VisitTargetObjectID = %q after the walk, want the well", l.visitTarget)
	}
	a := vtWellAnchor.Tile()
	if _, err := w.Send(sim.MoveActor("walker", sim.MoveDestination{Kind: sim.MoveDestinationPosition, Position: &sim.Position{X: a.X + 8, Y: a.Y}}, false, now)); err != nil {
		t.Fatalf("MoveActor: %v", err)
	}
	if l := readLanding(t, w, "walker"); l.visitTarget != "" {
		t.Errorf("VisitTargetObjectID = %q after committing a new move, want empty", l.visitTarget)
	}
}
