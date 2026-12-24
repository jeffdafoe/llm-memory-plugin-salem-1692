package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// LLM-1278: the Walker, James, Cole and Scott Residences move from the Red
// House (Medium) to House West (Medium), each three tiles north so its door
// tile stays where it was. The new door, (-2, 1), is the footprint's
// south-west corner, so the ground west and south of it is open either way;
// doorExitSide's tie (west) decides only where a visitor with no pin waits,
// which TestComputeLoiterTile holds. This loads the Cole Residence as the
// migration leaves it (pin (-3, 2), the tree from by its door moved two tiles
// west and one north), with its resident inside on the door tile and a
// visitor standing on the pin, and checks the resident stays inside on the
// door tile at boot, walks out west past the visitor and back in through the
// same door, and the visitor is left where she waits.

// coleAnchor is the Cole Residence's anchor tile at world (-176, -688).
var coleAnchor = sim.VillageTile{X: -6, Y: -22}.Grid()

func buildColeHouseWestMediumWorld(t *testing.T) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	// House West (Medium) as migrations/LLM-1278-house-west-medium_up.sql writes it.
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"house-west-medium": {
			ID: "house-west-medium", Name: "House West (Medium)", Category: "structure",
			IsObstacle:    true,
			FootprintLeft: 2, FootprintRight: 4, FootprintTop: 4, FootprintBottom: 1,
			DoorOffsetX: intp(-2), DoorOffsetY: intp(1),
		},
		"tree-1": {ID: "tree-1", Name: "Tree 1", Category: "tree", IsObstacle: true},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"cole": {
			ID: "cole", AssetID: "house-west-medium", DisplayName: "Cole Residence",
			Pos: sim.WorldPos{X: -176, Y: -688}, LoiterOffsetX: intp(-3), LoiterOffsetY: intp(2),
		},
		"tree": {ID: "tree", AssetID: "tree-1", Pos: sim.WorldPos{X: -304, Y: -720}},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"cole": {ID: "cole", DisplayName: "Cole Residence"},
	})
	door := sim.Position{X: coleAnchor.X - 2, Y: coleAnchor.Y + 1}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"abigail": {
			ID: "abigail", DisplayName: "Abigail Cole", Kind: sim.KindNPCStateful,
			HomeStructureID: "cole", InsideStructureID: "cole",
			Pos: door,
		},
		// A visitor waiting on the pin, beside the door's corridor.
		"hannah": {
			ID: "hannah", DisplayName: "Hannah Price", Kind: sim.KindNPCStateful,
			Pos: sim.Position{X: coleAnchor.X - 3, Y: coleAnchor.Y + 2},
		},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go w.Run(ctx)
	return w, cancel
}

func TestHouseWestMedium_ResidentsAtBoot(t *testing.T) {
	w, cancel := buildColeHouseWestMediumWorld(t)
	defer cancel()
	if got := w.Published().VillageObjects["cole"]; got == nil || got.Pos.Tile() != coleAnchor {
		t.Fatalf("the Cole Residence's anchor tile is not %v", coleAnchor)
	}
	door := sim.Position{X: coleAnchor.X - 2, Y: coleAnchor.Y + 1}

	// Boot: still inside, on the door tile, which the move kept.
	if pos, inside := actorSpatial(t, w, "abigail"); pos != door || inside != "cole" {
		t.Fatalf("after boot Abigail is at %v inside %q, want the west door tile %v inside the Cole Residence", pos, inside, door)
	}

	// Out: her first step leaves the door westward, past the visitor on the
	// pin, and she ends outdoors.
	now := time.Now().UTC()
	yard := sim.Position{X: coleAnchor.X - 7, Y: coleAnchor.Y + 1}
	if _, err := w.Send(sim.MoveActor("abigail", sim.NewPositionDestination(yard), false, now)); err != nil {
		t.Fatalf("Abigail cannot walk out: %v", err)
	}
	tickLoco(t, w, now)
	if pos, _ := actorSpatial(t, w, "abigail"); pos != (sim.Position{X: door.X - 1, Y: door.Y}) {
		t.Errorf("Abigail's first step out is to %v, want west of the door, %v", pos, sim.Position{X: door.X - 1, Y: door.Y})
	}
	driveToArrival(t, w, "abigail", now, 20)
	if pos, inside := actorSpatial(t, w, "abigail"); pos != yard || inside != "" {
		t.Fatalf("after the walk out Abigail is at %v inside %q, want %v outdoors", pos, inside, yard)
	}

	// Home again: in through the west door, and inside.
	if _, err := w.Send(sim.MoveActor("abigail", sim.NewStructureEnterDestination("cole"), false, now)); err != nil {
		t.Fatalf("Abigail cannot walk home: %v", err)
	}
	driveToArrival(t, w, "abigail", now, 20)
	if pos, inside := actorSpatial(t, w, "abigail"); pos != door || inside != "cole" {
		t.Errorf("after the walk home Abigail is at %v inside %q, want the west door tile %v inside the Cole Residence", pos, inside, door)
	}
	if pos, inside := actorSpatial(t, w, "hannah"); pos != (sim.Position{X: coleAnchor.X - 3, Y: coleAnchor.Y + 2}) || inside != "" {
		t.Errorf("the visitor on the pin is at %v inside %q, want still on the pin, outdoors", pos, inside)
	}
}
