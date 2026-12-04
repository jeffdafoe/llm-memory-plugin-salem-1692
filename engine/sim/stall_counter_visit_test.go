package sim_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// addCustomers puts one outdoor actor on each tile.
func addCustomers(t *testing.T, w *sim.World, at []sim.Position) []sim.ActorID {
	t.Helper()
	ids := make([]sim.ActorID, len(at))
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for i, p := range at {
			ids[i] = sim.ActorID(fmt.Sprintf("customer-%d", i))
			world.Actors[ids[i]] = &sim.Actor{ID: ids[i], DisplayName: string(ids[i]), Pos: p}
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("addCustomers: %v", err)
	}
	return ids
}

// TestStallVisit_CustomerStopsAtTheCounter: from any side, a customer walks up to
// the stall's counter, not just onto the first tile of its customer area. The last
// one starts at the far edge of that area.
func TestStallVisit_CustomerStopsAtTheCounter(t *testing.T) {
	for _, from := range [][2]int{{-8, 0}, {-8, 6}, {-3, 6}, {0, 8}, {8, 3}, {-2, -8}, {-3, 1}} {
		t.Run(fmt.Sprintf("%v", from), func(t *testing.T) {
			w, cancel, anchor := buildSideDoorStallWorld(t)
			defer cancel()
			now := time.Now().UTC()
			id := addCustomers(t, w, []sim.Position{{X: anchor.X + from[0], Y: anchor.Y + from[1]}})[0]
			if _, err := w.Send(sim.MoveActor(id, sim.NewStructureVisitDestination("stall"), false, now)); err != nil {
				t.Fatalf("MoveActor: %v", err)
			}
			driveToArrival(t, w, id, now, 60)
			want := sim.Position{X: anchor.X - 1, Y: anchor.Y + 1}
			if pos, inside := actorSpatial(t, w, id); pos != want || inside != "" {
				t.Errorf("stopped at %+v inside %q, want %+v outside", pos, inside, want)
			}
		})
	}
}

// TestStallVisit_ACrowdAllArrives: several customers walking up together each get
// their own spot, and nobody keeps walking.
func TestStallVisit_ACrowdAllArrives(t *testing.T) {
	w, cancel, anchor := buildSideDoorStallWorld(t)
	defer cancel()
	now := time.Now().UTC()
	ids := addCustomers(t, w, []sim.Position{
		{X: anchor.X - 8, Y: anchor.Y}, {X: anchor.X - 8, Y: anchor.Y + 1}, {X: anchor.X - 1, Y: anchor.Y + 8},
		{X: anchor.X, Y: anchor.Y + 8}, {X: anchor.X + 7, Y: anchor.Y + 3},
	})
	for _, id := range ids {
		if _, err := w.Send(sim.MoveActor(id, sim.NewStructureVisitDestination("stall"), false, now)); err != nil {
			t.Fatalf("MoveActor %s: %v", id, err)
		}
	}
	pin := sim.Position{X: anchor.X - 2, Y: anchor.Y}
	taken := map[sim.Position]sim.ActorID{}
	for _, id := range ids {
		if moveIntentOf(t, w, id) != nil {
			driveToArrival(t, w, id, now, 120)
		}
	}
	for _, id := range ids {
		pos, _ := actorSpatial(t, w, id)
		if pin.Chebyshev(pos) > sim.LoiterAttributionTiles {
			t.Errorf("%s stopped at %+v, not at the stall", id, pos)
		}
		if other, dup := taken[pos]; dup {
			t.Errorf("%s and %s both stand on %+v", id, other, pos)
		}
		taken[pos] = id
	}
}
