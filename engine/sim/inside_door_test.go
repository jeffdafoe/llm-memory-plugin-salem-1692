package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// LLM-1244: the people inside a structure stand on its door tile. When the
// door moves (a migration loaded at boot, the editor's door offset, the
// placement moved), they go to the new door tile, or no walk out can start.

// buildInsideDoorWorld seeds the set-position test's hut (an obstacle, 3x3
// footprint round world (320,320), door at anchor + (0,1)) and a doorless
// stall, with these actors:
//
//   - "stranded": inside the hut on the footprint's middle tile, impassable:
//     where someone stands after the door moved under them while the engine
//     was down;
//   - "settled": inside the hut on its door tile;
//   - "keeper": inside the stall, which has no door tile to go to;
//   - "outside": on open ground.
func buildInsideDoorWorld(t *testing.T) (*sim.World, context.CancelFunc, *eventRec) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"hut-asset": {
			ID: "hut-asset", Category: "structure",
			IsObstacle:    true,
			FootprintLeft: 1, FootprintRight: 1, FootprintTop: 1, FootprintBottom: 1,
			DoorOffsetX: intp(0), DoorOffsetY: intp(1),
		},
		"stall-asset": {ID: "stall-asset", Category: "structure"},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"hut":   {ID: "hut", AssetID: "hut-asset", Pos: sim.WorldPos{X: 320, Y: 320}},
		"stall": {ID: "stall", AssetID: "stall-asset", Pos: sim.WorldPos{X: 640, Y: 320}},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"hut":   {ID: "hut", DisplayName: "Hut"},
		"stall": {ID: "stall", DisplayName: "Stall"},
	})
	stall := sim.Position{X: sim.PadX + 20, Y: sim.PadY + 10}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"stranded": {ID: "stranded", DisplayName: "Stranded", Pos: hutAnchor, InsideStructureID: "hut"},
		"settled":  {ID: "settled", DisplayName: "Settled", Pos: hutDoor(), InsideStructureID: "hut"},
		"keeper":   {ID: "keeper", DisplayName: "Keeper", Pos: stall, InsideStructureID: "stall"},
		"outside":  {ID: "outside", DisplayName: "Outside", Pos: sim.Position{X: sim.PadX, Y: sim.PadY}},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	rec := &eventRec{}
	w.Subscribe(sim.SubscriberFunc(rec.handle))
	ctx, cancel := context.WithCancel(context.Background())
	go w.Run(ctx)
	return w, cancel, rec
}

func hutDoor() sim.Position { return sim.Position{X: hutAnchor.X, Y: hutAnchor.Y + 1} }

func teleports(rec *eventRec, id sim.ActorID) int {
	return rec.countEvents(func(e sim.Event) bool {
		ev, is := e.(*sim.ActorTeleported)
		return is && ev.ActorID == id
	})
}

// walkOut asks for a walk from inside to open ground and fails the test if the
// engine refuses it.
func walkOut(t *testing.T, w *sim.World, id sim.ActorID) {
	t.Helper()
	dest := sim.NewPositionDestination(sim.Position{X: sim.PadX + 5, Y: sim.PadY + 5})
	if _, err := w.Send(sim.MoveActor(id, dest, false, time.Now().UTC())); err != nil {
		t.Errorf("%s cannot walk out: %v", id, err)
	}
}

// At boot, someone inside on a tile that is no longer the door goes to the
// door tile, still inside, and can walk out. Someone already on the door, a
// keeper in a doorless stall and someone outdoors are left where they are.
func TestInsideActorsGoToTheDoorAtBoot(t *testing.T) {
	w, cancel, _ := buildInsideDoorWorld(t)
	defer cancel()
	actors := w.Published().Actors
	if got := actors["stranded"]; got.Pos != hutDoor() || got.InsideStructureID != "hut" {
		t.Errorf("stranded at %v inside %q, want the door tile %v inside the hut", got.Pos, got.InsideStructureID, hutDoor())
	}
	if got := actors["settled"].Pos; got != hutDoor() {
		t.Errorf("settled moved to %v", got)
	}
	if got := actors["keeper"].Pos; got != (sim.Position{X: sim.PadX + 20, Y: sim.PadY + 10}) {
		t.Errorf("the keeper in the doorless stall moved to %v", got)
	}
	if got := actors["outside"].Pos; got != (sim.Position{X: sim.PadX, Y: sim.PadY}) {
		t.Errorf("outside moved to %v", got)
	}
	walkOut(t, w, "stranded")
}

// The editor moves the door: everyone inside goes to the new door tile, the
// clients are told, and they can walk out; nobody else is touched.
func TestInsideActorsFollowAnEditorDoorChange(t *testing.T) {
	w, cancel, rec := buildInsideDoorWorld(t)
	defer cancel()
	if _, err := w.Send(sim.SetAssetDoorOffset("hut-asset", intp(1), intp(0))); err != nil {
		t.Fatalf("SetAssetDoorOffset: %v", err)
	}
	door := sim.Position{X: hutAnchor.X + 1, Y: hutAnchor.Y}
	actors := w.Published().Actors
	for _, id := range []sim.ActorID{"stranded", "settled"} {
		if got := actors[id]; got.Pos != door || got.InsideStructureID != "hut" {
			t.Errorf("%s at %v inside %q, want the new door tile %v inside the hut", id, got.Pos, got.InsideStructureID, door)
		}
		if n := teleports(rec, id); n != 1 {
			t.Errorf("%s: %d ActorTeleported, want 1", id, n)
		}
	}
	for _, id := range []sim.ActorID{"keeper", "outside"} {
		if n := teleports(rec, id); n != 0 {
			t.Errorf("%s: %d ActorTeleported, want none", id, n)
		}
	}
	walkOut(t, w, "settled")
}

// The editor moves the building: its door goes with it, and so do the people
// inside.
func TestInsideActorsFollowAMovedStructure(t *testing.T) {
	w, cancel, rec := buildInsideDoorWorld(t)
	defer cancel()
	if _, err := w.Send(sim.MoveVillageObject("hut", 384, 320)); err != nil {
		t.Fatalf("MoveVillageObject: %v", err)
	}
	door := sim.Position{X: hutAnchor.X + 2, Y: hutAnchor.Y + 1}
	if got := w.Published().Actors["settled"].Pos; got != door {
		t.Errorf("settled at %v, want the moved door tile %v", got, door)
	}
	if n := teleports(rec, "settled"); n != 1 {
		t.Errorf("settled: %d ActorTeleported, want 1", n)
	}
	walkOut(t, w, "settled")
}
