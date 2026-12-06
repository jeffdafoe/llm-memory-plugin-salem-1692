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
//   - "outside": on open ground;
//   - "lodger": inside a second doored building, the shed, on its door tile.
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
		"shed-asset": {
			ID: "shed-asset", Category: "structure",
			IsObstacle:    true,
			FootprintLeft: 1, FootprintRight: 1, FootprintTop: 1, FootprintBottom: 1,
			DoorOffsetX: intp(0), DoorOffsetY: intp(1),
		},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"hut":   {ID: "hut", AssetID: "hut-asset", Pos: sim.WorldPos{X: 320, Y: 320}},
		"stall": {ID: "stall", AssetID: "stall-asset", Pos: sim.WorldPos{X: 640, Y: 320}},
		"shed":  {ID: "shed", AssetID: "shed-asset", Pos: sim.WorldPos{X: 320, Y: 640}},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"hut":   {ID: "hut", DisplayName: "Hut"},
		"stall": {ID: "stall", DisplayName: "Stall"},
		"shed":  {ID: "shed", DisplayName: "Shed"},
	})
	stall := sim.Position{X: sim.PadX + 20, Y: sim.PadY + 10}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"stranded": {ID: "stranded", DisplayName: "Stranded", Pos: hutAnchor, InsideStructureID: "hut"},
		"settled":  {ID: "settled", DisplayName: "Settled", Pos: hutDoor(), InsideStructureID: "hut"},
		"keeper":   {ID: "keeper", DisplayName: "Keeper", Pos: stall, InsideStructureID: "stall"},
		"outside":  {ID: "outside", DisplayName: "Outside", Pos: sim.Position{X: sim.PadX, Y: sim.PadY}},
		"lodger":   {ID: "lodger", DisplayName: "Lodger", Pos: shedDoor(), InsideStructureID: "shed"},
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

// The shed's anchor tile is (PadX+10, PadY+20); its door is anchor + (0, 1).
func shedDoor() sim.Position { return sim.Position{X: sim.PadX + 10, Y: sim.PadY + 21} }

// tick advances every walk one tile, n times.
func tick(t *testing.T, w *sim.World, n int) {
	t.Helper()
	now := time.Now().UTC()
	for i := 0; i < n; i++ {
		now = now.Add(time.Second)
		if _, err := w.Send(sim.EvaluateLocomotion(now)); err != nil {
			t.Fatalf("EvaluateLocomotion: %v", err)
		}
	}
}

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
	for _, id := range []sim.ActorID{"keeper", "outside", "lodger"} {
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

// An edit touches only the building it changes: someone inside another doored
// building, off its door tile, is neither moved nor announced.
func TestADoorEditLeavesOtherBuildingsAlone(t *testing.T) {
	w, cancel, rec := buildInsideDoorWorld(t)
	defer cancel()
	off := sim.Position{X: sim.PadX + 10, Y: sim.PadY + 20}
	if _, err := w.Send(sim.PlaceActorRaw("lodger", off)); err != nil {
		t.Fatalf("PlaceActorRaw: %v", err)
	}
	if _, err := w.Send(sim.SetAssetDoorOffset("hut-asset", intp(1), intp(0))); err != nil {
		t.Fatalf("SetAssetDoorOffset: %v", err)
	}
	if _, err := w.Send(sim.MoveVillageObject("hut", 384, 320)); err != nil {
		t.Fatalf("MoveVillageObject: %v", err)
	}
	if got := w.Published().Actors["lodger"].Pos; got != off {
		t.Errorf("the shed's lodger moved to %v by an edit to the hut", got)
	}
	if n := teleports(rec, "lodger"); n != 0 {
		t.Errorf("lodger: %d ActorTeleported, want none", n)
	}
}

// Someone on their way out, still on the old door tile when the door moves,
// goes to the new door tile and their walk carries them out from there. The
// building grows a row south and its door moves to the north side, so the old
// door tile is walled in on every side, as the Inn's was (LLM-1241): no walk
// can step off it.
func TestAWalkOutCarriesOnFromTheNewDoor(t *testing.T) {
	w, cancel, _ := buildInsideDoorWorld(t)
	defer cancel()
	walkOut(t, w, "settled")
	if _, err := w.Send(sim.SetAssetFootprint("hut-asset", 1, 1, 1, 2)); err != nil {
		t.Fatalf("SetAssetFootprint: %v", err)
	}
	if _, err := w.Send(sim.SetAssetDoorOffset("hut-asset", intp(0), intp(-1))); err != nil {
		t.Fatalf("SetAssetDoorOffset: %v", err)
	}
	tick(t, w, 40)
	got := w.Published().Actors["settled"]
	if got.InsideStructureID != "" || got.Pos != (sim.Position{X: sim.PadX + 5, Y: sim.PadY + 5}) {
		t.Errorf("settled at %v inside %q, want out at the walk's end", got.Pos, got.InsideStructureID)
	}
}

// Someone walking in when the door moves goes in by the new door, and can walk
// out again.
func TestAWalkInGoesToTheNewDoor(t *testing.T) {
	w, cancel, _ := buildInsideDoorWorld(t)
	defer cancel()
	if _, err := w.Send(sim.MoveActor("outside", sim.NewStructureEnterDestination("hut"), false, time.Now().UTC())); err != nil {
		t.Fatalf("walk in: %v", err)
	}
	tick(t, w, 2)
	if _, err := w.Send(sim.SetAssetDoorOffset("hut-asset", intp(1), intp(0))); err != nil {
		t.Fatalf("SetAssetDoorOffset: %v", err)
	}
	tick(t, w, 40)
	door := sim.Position{X: hutAnchor.X + 1, Y: hutAnchor.Y}
	if got := w.Published().Actors["outside"]; got.Pos != door || got.InsideStructureID != "hut" {
		t.Errorf("the walker is at %v inside %q, want in by the new door %v", got.Pos, got.InsideStructureID, door)
	}
	walkOut(t, w, "outside")
}
