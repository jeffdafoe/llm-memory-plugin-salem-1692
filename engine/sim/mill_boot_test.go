package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// LLM-1258: the migration moves the Mill onto the river bank, into its own
// art (footprint L3 R3 T4 B1, door (1, 1), visitors' pin (3, 2)) at world
// (2704, -2096), while the engine is down. Joseph, inside the Mill at the
// restart, still stands on the old tower's door tile far to the east; at boot
// he goes to the new door tile (LLM-1244) and walks out south from it, though
// a visitor already waits on the pin beside the door's way.
func TestMillMovedAtBootJosephWalksOut(t *testing.T) {
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"mill-asset": {
			ID: "mill-asset", Category: "structure",
			IsObstacle:    true,
			FootprintLeft: 3, FootprintRight: 3, FootprintTop: 4, FootprintBottom: 1,
			DoorOffsetX: intp(1), DoorOffsetY: intp(1),
		},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"mill": {ID: "mill", AssetID: "mill-asset", Pos: sim.WorldPos{X: 2704, Y: -2096}},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"mill": {ID: "mill", DisplayName: "Mill"},
	})
	anchor := sim.WorldToTile(2704, -2096)
	door := sim.Position{X: anchor.X + 1, Y: anchor.Y + 1}
	pin := sim.Position{X: anchor.X + 3, Y: anchor.Y + 2}
	// Where the old tower's door was: the anchor tile (152, 47), door (0, 0).
	oldDoor := sim.WorldToTile(2968.2734375, -2048.52978515625)
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"joseph":  {ID: "joseph", DisplayName: "Joseph Scott", Pos: sim.Position{X: oldDoor.X, Y: oldDoor.Y}, InsideStructureID: "mill"},
		"visitor": {ID: "visitor", DisplayName: "Visitor", Pos: pin},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	if got := w.Published().Actors["joseph"]; got.Pos != door || got.InsideStructureID != "mill" {
		t.Fatalf("Joseph at %v inside %q, want the new door tile %v inside the Mill", got.Pos, got.InsideStructureID, door)
	}
	// Out the door and south, past the visitor on the pin.
	south := sim.Position{X: door.X, Y: door.Y + 4}
	if _, err := w.Send(sim.MoveActor("joseph", sim.NewPositionDestination(south), false, time.Now().UTC())); err != nil {
		t.Fatalf("Joseph cannot walk out of the moved Mill: %v", err)
	}
	tick(t, w, 8)
	if got := w.Published().Actors["joseph"]; got.Pos != south || got.InsideStructureID != "" {
		t.Errorf("Joseph at %v inside %q after the walk, want %v outdoors", got.Pos, got.InsideStructureID, south)
	}
	if got := w.Published().Actors["visitor"].Pos; got != pin {
		t.Errorf("the visitor on the pin moved to %v", got)
	}
}
