package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// buildSideDoorStallWorld seeds a market stall as migration LLM-1162 leaves it
// (footprint 4x3, the keeper's door (2, -1) on its east edge) with a keeper
// where the migration finds one who was inside: on the old door tile (0, -2),
// now a blocked footprint tile. "passer" stands just past the stall's
// south-east corner.
func buildSideDoorStallWorld(t *testing.T) (*sim.World, context.CancelFunc, sim.Position) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"stall-asset": {
			ID: "stall-asset", Category: "structure", IsObstacle: true, VisibleWhenInside: true, DefaultState: "open", OccupiedMinCount: 1,
			FootprintLeft: 1, FootprintRight: 2, FootprintTop: 2,
			DoorOffsetX: intp(2), DoorOffsetY: intp(-1), StandOffsetX: intp(0), StandOffsetY: intp(-1),
			States: []sim.AssetState{
				{ID: 1, State: "open", Tags: []string{sim.TagOccupied}},
				{ID: 2, State: "closed", Tags: []string{"unoccupied"}},
				{ID: 3, State: "open-back", Tags: []string{sim.TagBackLayer}},
				{ID: 4, State: "closed-back", Tags: []string{sim.TagBackLayer}},
			},
		},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"stall": {ID: "stall", AssetID: "stall-asset", CurrentState: "open", Pos: sim.WorldPos{X: 336, Y: 336},
			LoiterOffsetX: intp(-2), LoiterOffsetY: intp(0)},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{"stall": {ID: "stall", DisplayName: "Stall"}})
	anchor := sim.Position{X: sim.PadX + 10, Y: sim.PadY + 10}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"keeper": {ID: "keeper", DisplayName: "Keeper", WorkStructureID: "stall", InsideStructureID: "stall",
			Pos: sim.TilePos{X: anchor.X, Y: anchor.Y - 2}},
		"passer": {ID: "passer", DisplayName: "Passer", Pos: sim.TilePos{X: anchor.X + 3, Y: anchor.Y}},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go w.Run(ctx)
	return w, cancel, anchor
}

// stallState reads the stall's current_state.
func stallState(t *testing.T, w *sim.World) string {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.VillageObjects["stall"].CurrentState, nil
	}})
	if err != nil {
		t.Fatalf("stallState: %v", err)
	}
	return res.(string)
}

// TestStallSideDoor_KeeperFromTheOldDoor: a keeper who was inside when the door
// moved is still inside, walks out, and comes back by the new door.
func TestStallSideDoor_KeeperFromTheOldDoor(t *testing.T) {
	w, cancel, anchor := buildSideDoorStallWorld(t)
	defer cancel()
	now := time.Now().UTC()

	if _, inside := actorSpatial(t, w, "keeper"); inside != "stall" {
		t.Fatalf("at boot: InsideStructureID = %q, want stall", inside)
	}
	out := sim.Position{X: anchor.X - 5, Y: anchor.Y + 3}
	if _, err := w.Send(sim.MoveActor("keeper", sim.NewPositionDestination(out), false, now)); err != nil {
		t.Fatalf("MoveActor out: %v", err)
	}
	driveToArrival(t, w, "keeper", now, 60)
	if pos, inside := actorSpatial(t, w, "keeper"); pos != out || inside != "" {
		t.Fatalf("after leaving: at %+v inside %q, want %+v outside", pos, inside, out)
	}
	if got := stallState(t, w); got != "closed" {
		t.Errorf("after leaving: stall is %q, want closed", got)
	}

	if _, err := w.Send(sim.MoveActor("keeper", sim.NewStructureEnterDestination("stall"), false, now)); err != nil {
		t.Fatalf("MoveActor enter: %v", err)
	}
	driveToArrival(t, w, "keeper", now, 60)
	door := sim.Position{X: anchor.X + 2, Y: anchor.Y - 1}
	if pos, inside := actorSpatial(t, w, "keeper"); pos != door || inside != "stall" {
		t.Errorf("after entering: at %+v inside %q, want the side door %+v inside stall", pos, inside, door)
	}
	if got := stallState(t, w); got != "open" {
		t.Errorf("after entering: stall is %q, want open", got)
	}
}

// TestStallSideDoor_NobodyCutsThrough: the door tile is a dead end, so someone
// walking round the stall's corner never steps on it. Standing on it counts as
// inside, which would open the stall.
func TestStallSideDoor_NobodyCutsThrough(t *testing.T) {
	w, cancel, anchor := buildSideDoorStallWorld(t)
	defer cancel()
	now := time.Now().UTC()

	// Round the corner (2, 0): with the door there, across it is the shortest way.
	dest := sim.Position{X: anchor.X + 2, Y: anchor.Y + 1}
	if _, err := w.Send(sim.MoveActor("passer", sim.NewPositionDestination(dest), false, now)); err != nil {
		t.Fatalf("MoveActor: %v", err)
	}
	for i := 0; i < 60 && moveIntentOf(t, w, "passer") != nil; i++ {
		tickLoco(t, w, now)
		if pos, inside := actorSpatial(t, w, "passer"); inside != "" {
			t.Fatalf("walking past at %+v counted as inside %q", pos, inside)
		}
	}
	if pos, _ := actorSpatial(t, w, "passer"); pos != dest {
		t.Errorf("passer at %+v, want %+v", pos, dest)
	}
}
