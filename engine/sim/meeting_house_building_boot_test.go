package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// LLM-1303: the Meeting House moves from the Tiny Swords Red Monastery to its
// own painted building, its anchor on the centre of tile (17, -47) so the new
// door, (-1, 1) on the footprint's bottom row, is the old door tile (16, -46).
// This loads it as the migration leaves it (footprint L6 R6 T10 B1 since LLM-1711, pin
// (2, 2)), with the constable inside one row below the door, on the square
// the live world has saved for him, and a visitor on the pin. At boot he must
// be put on the door tile, inside; he walks out south down the path, past
// the visitor, and back in through the same door, and the visitor is left
// where she waits.

// meetingHouseAnchor is the Meeting House's anchor tile at world (560, -1488).
var meetingHouseAnchor = sim.TilePos{X: 17, Y: -47}

func buildMeetingHouseWorld(t *testing.T) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	// The Meeting House as migrations LLM-1303-meeting-house-building and LLM-1711-meeting-house-painting write it.
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"meeting-house": {
			ID: "meeting-house", Name: "Meeting House", Category: "structure",
			IsObstacle:    true,
			FootprintLeft: 6, FootprintRight: 6, FootprintTop: 10, FootprintBottom: 1,
			DoorOffsetX: intp(-1), DoorOffsetY: intp(1),
		},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"meeting-house": {
			ID: "meeting-house", AssetID: "meeting-house", DisplayName: "Meeting House",
			Pos: sim.WorldPos{X: 560, Y: -1488}, LoiterOffsetX: intp(2), LoiterOffsetY: intp(2),
		},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"meeting-house": {ID: "meeting-house", DisplayName: "Meeting House"},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		// Saved one row below the door, as the live world has him.
		"gideon": {
			ID: "gideon", DisplayName: "Gideon Marsh", Kind: sim.KindNPCStateful,
			WorkStructureID: "meeting-house", InsideStructureID: "meeting-house",
			Pos: sim.TilePos{X: 16, Y: -45},
		},
		// A visitor waiting on the pin, east of the door's corridor.
		"hannah": {
			ID: "hannah", DisplayName: "Hannah Price", Kind: sim.KindNPCStateful,
			Pos: sim.Position{X: meetingHouseAnchor.X + 2, Y: meetingHouseAnchor.Y + 2},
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

func TestMeetingHouseBuilding_ConstableAtBoot(t *testing.T) {
	w, cancel := buildMeetingHouseWorld(t)
	defer cancel()
	if got := w.Published().VillageObjects["meeting-house"]; got == nil || got.Pos.Tile() != meetingHouseAnchor {
		t.Fatalf("the Meeting House's anchor tile is not %v", meetingHouseAnchor)
	}
	door := sim.TilePos{X: 16, Y: -46}
	if got := (sim.Position{X: meetingHouseAnchor.X - 1, Y: meetingHouseAnchor.Y + 1}); got != door {
		t.Fatalf("the door offset (-1, 1) from the anchor is %v, want the old door tile %v", got, door)
	}

	// Boot: on the door tile, inside.
	if pos, inside := actorSpatial(t, w, "gideon"); pos != door || inside != "meeting-house" {
		t.Fatalf("after boot Gideon is at %v inside %q, want the door tile %v inside the Meeting House", pos, inside, door)
	}

	// Out: his first step leaves the door southward, and he ends outdoors
	// down the path.
	now := time.Now().UTC()
	path := sim.Position{X: door.X, Y: door.Y + 4}
	if _, err := w.Send(sim.MoveActor("gideon", sim.NewPositionDestination(path), false, now)); err != nil {
		t.Fatalf("Gideon cannot walk out: %v", err)
	}
	tickLoco(t, w, now)
	if pos, _ := actorSpatial(t, w, "gideon"); pos != (sim.Position{X: door.X, Y: door.Y + 1}) {
		t.Errorf("Gideon's first step out is to %v, want south of the door, %v", pos, sim.Position{X: door.X, Y: door.Y + 1})
	}
	driveToArrival(t, w, "gideon", now, 20)
	if pos, inside := actorSpatial(t, w, "gideon"); pos != path || inside != "" {
		t.Fatalf("after the walk out Gideon is at %v inside %q, want %v outdoors", pos, inside, path)
	}

	// Back to his post: in through the same door, and inside.
	if _, err := w.Send(sim.MoveActor("gideon", sim.NewStructureEnterDestination("meeting-house"), false, now)); err != nil {
		t.Fatalf("Gideon cannot walk back in: %v", err)
	}
	driveToArrival(t, w, "gideon", now, 20)
	if pos, inside := actorSpatial(t, w, "gideon"); pos != door || inside != "meeting-house" {
		t.Errorf("after the walk back Gideon is at %v inside %q, want the door tile %v inside the Meeting House", pos, inside, door)
	}
	if pos, inside := actorSpatial(t, w, "hannah"); pos != (sim.Position{X: meetingHouseAnchor.X + 2, Y: meetingHouseAnchor.Y + 2}) || inside != "" {
		t.Errorf("the visitor on the pin is at %v inside %q, want still on the pin, outdoors", pos, inside)
	}
}
