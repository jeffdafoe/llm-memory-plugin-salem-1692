package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// LLM-1259: the Colby and Warren Residences move from the Red House (Tiny) to
// House West (Small). The people inside a home stand on its door tile, and the
// old house's was at the back, anchor + (0, -8), outside the new footprint. The
// migration does not move them: at boot the engine puts everyone inside a
// structure onto its current door tile (LLM-1244). This loads the Colby
// Residence as the migration leaves it, with Ruth still on the old door tile,
// and checks the boot puts her inside on the new west door tile, and that she
// walks out by the west and back in through the same door.

// colbyAnchor is the Colby Residence's anchor tile at world (1616, -1552).
var colbyAnchor = sim.VillageTile{X: 50, Y: -49}.Grid()

func buildColbyHouseWestWorld(t *testing.T) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	// House West (Small) as migrations/LLM-1259-house-west-small_up.sql writes it.
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"house-west-small": {
			ID: "house-west-small", Name: "House West (Small)", Category: "structure",
			IsObstacle:    true,
			FootprintLeft: 2, FootprintRight: 2, FootprintTop: 4, FootprintBottom: 1,
			DoorOffsetX: intp(-2), DoorOffsetY: intp(0),
		},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"colby": {
			ID: "colby", AssetID: "house-west-small", DisplayName: "Colby Residence",
			Pos: sim.WorldPos{X: 1616, Y: -1552}, LoiterOffsetX: intp(-3), LoiterOffsetY: intp(1),
		},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"colby": {ID: "colby", DisplayName: "Colby Residence"},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"ruth": {
			ID: "ruth", DisplayName: "Ruth Colby", Kind: sim.KindNPCStateful,
			HomeStructureID: "colby", InsideStructureID: "colby",
			Pos: sim.Position{X: colbyAnchor.X, Y: colbyAnchor.Y - 8},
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

func TestHouseWestSmall_ResidentsAtBoot(t *testing.T) {
	w, cancel := buildColbyHouseWestWorld(t)
	defer cancel()
	if got := w.Published().VillageObjects["colby"]; got == nil || got.Pos.Tile() != colbyAnchor {
		t.Fatalf("the Colby Residence's anchor tile is not %v", colbyAnchor)
	}
	door := sim.Position{X: colbyAnchor.X - 2, Y: colbyAnchor.Y}

	// Boot: inside, on the west door tile.
	if pos, inside := actorSpatial(t, w, "ruth"); pos != door || inside != "colby" {
		t.Fatalf("after boot Ruth is at %v inside %q, want the west door tile %v inside the Colby Residence", pos, inside, door)
	}

	// Out: her first step leaves the door westward, and she ends outdoors.
	now := time.Now().UTC()
	yard := sim.Position{X: colbyAnchor.X - 7, Y: colbyAnchor.Y}
	if _, err := w.Send(sim.MoveActor("ruth", sim.NewPositionDestination(yard), false, now)); err != nil {
		t.Fatalf("Ruth cannot walk out: %v", err)
	}
	tickLoco(t, w, now)
	if pos, _ := actorSpatial(t, w, "ruth"); pos != (sim.Position{X: door.X - 1, Y: door.Y}) {
		t.Errorf("Ruth's first step out is to %v, want west of the door, %v", pos, sim.Position{X: door.X - 1, Y: door.Y})
	}
	driveToArrival(t, w, "ruth", now, 20)
	if pos, inside := actorSpatial(t, w, "ruth"); pos != yard || inside != "" {
		t.Fatalf("after the walk out Ruth is at %v inside %q, want %v outdoors", pos, inside, yard)
	}

	// Home again: in through the west door, and inside.
	if _, err := w.Send(sim.MoveActor("ruth", sim.NewStructureEnterDestination("colby"), false, now)); err != nil {
		t.Fatalf("Ruth cannot walk home: %v", err)
	}
	driveToArrival(t, w, "ruth", now, 20)
	if pos, inside := actorSpatial(t, w, "ruth"); pos != door || inside != "colby" {
		t.Errorf("after the walk home Ruth is at %v inside %q, want the west door tile %v inside the Colby Residence", pos, inside, door)
	}
}
