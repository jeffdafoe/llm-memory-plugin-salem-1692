package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// LLM-1292: the Ward Residence moves from the Blue House (Tiny) to House North
// (Small), one tile west and four north, so its door tile, on the north edge,
// stays where it was. This loads the Ward Residence as the migration leaves it
// (pin (3, -1), east of the house), with Prudence inside on the door tile and a
// visitor standing on the pin, and checks she stays inside on the door tile at
// boot, walks out north (behind the house), round to the yard south of it, and
// back in through the same door, and the visitor is left where she waits.

// wardAnchor is the Ward Residence's anchor tile at world (80, -144).
var wardAnchor = sim.VillageTile{X: 2, Y: -5}.Grid()

func buildWardHouseNorthWorld(t *testing.T) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	// House North (Small) as migrations/LLM-1292-house-north-small_up.sql writes it.
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"house-north-small": {
			ID: "house-north-small", Name: "House North (Small)", Category: "structure",
			IsObstacle:    true,
			FootprintLeft: 2, FootprintRight: 2, FootprintTop: 4, FootprintBottom: 1,
			DoorOffsetX: intp(1), DoorOffsetY: intp(-4),
		},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"ward": {
			ID: "ward", AssetID: "house-north-small", DisplayName: "Ward Residence",
			Pos: sim.WorldPos{X: 80, Y: -144}, LoiterOffsetX: intp(3), LoiterOffsetY: intp(-1),
		},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"ward": {ID: "ward", DisplayName: "Ward Residence"},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"prudence": {
			ID: "prudence", DisplayName: "Prudence Ward", Kind: sim.KindNPCStateful,
			HomeStructureID: "ward", InsideStructureID: "ward",
			Pos: sim.Position{X: wardAnchor.X + 1, Y: wardAnchor.Y - 4},
		},
		// A visitor waiting on the pin, east of the house.
		"hannah": {
			ID: "hannah", DisplayName: "Hannah Price", Kind: sim.KindNPCStateful,
			Pos: sim.Position{X: wardAnchor.X + 3, Y: wardAnchor.Y - 1},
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

func TestHouseNorthSmall_ResidentAtBoot(t *testing.T) {
	w, cancel := buildWardHouseNorthWorld(t)
	defer cancel()
	if got := w.Published().VillageObjects["ward"]; got == nil || got.Pos.Tile() != wardAnchor {
		t.Fatalf("the Ward Residence's anchor tile is not %v", wardAnchor)
	}
	door := sim.Position{X: wardAnchor.X + 1, Y: wardAnchor.Y - 4}

	// Boot: still inside, on the north door tile, which the move kept.
	if pos, inside := actorSpatial(t, w, "prudence"); pos != door || inside != "ward" {
		t.Fatalf("after boot Prudence is at %v inside %q, want the north door tile %v inside the Ward Residence", pos, inside, door)
	}

	// Out: her first step leaves the door northward, behind the house, and she
	// walks round to the yard south of it, outdoors.
	now := time.Now().UTC()
	yard := sim.Position{X: wardAnchor.X, Y: wardAnchor.Y + 4}
	if _, err := w.Send(sim.MoveActor("prudence", sim.NewPositionDestination(yard), false, now)); err != nil {
		t.Fatalf("Prudence cannot walk out: %v", err)
	}
	tickLoco(t, w, now)
	if pos, _ := actorSpatial(t, w, "prudence"); pos != (sim.Position{X: door.X, Y: door.Y - 1}) {
		t.Errorf("Prudence's first step out is to %v, want north of the door, %v", pos, sim.Position{X: door.X, Y: door.Y - 1})
	}
	driveToArrival(t, w, "prudence", now, 30)
	if pos, inside := actorSpatial(t, w, "prudence"); pos != yard || inside != "" {
		t.Fatalf("after the walk out Prudence is at %v inside %q, want %v outdoors", pos, inside, yard)
	}

	// Home again: round the house and in through the north door, and inside.
	if _, err := w.Send(sim.MoveActor("prudence", sim.NewStructureEnterDestination("ward"), false, now)); err != nil {
		t.Fatalf("Prudence cannot walk home: %v", err)
	}
	driveToArrival(t, w, "prudence", now, 30)
	if pos, inside := actorSpatial(t, w, "prudence"); pos != door || inside != "ward" {
		t.Errorf("after the walk home Prudence is at %v inside %q, want the north door tile %v inside the Ward Residence", pos, inside, door)
	}
	if pos, inside := actorSpatial(t, w, "hannah"); pos != (sim.Position{X: wardAnchor.X + 3, Y: wardAnchor.Y - 1}) || inside != "" {
		t.Errorf("the visitor on the pin is at %v inside %q, want still on the pin, outdoors", pos, inside)
	}
}
