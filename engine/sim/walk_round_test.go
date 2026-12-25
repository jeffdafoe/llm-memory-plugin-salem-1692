package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// drawnWalk follows a walker as a client draws them: along the last told path, one
// tile a tick, and never past its end.
type drawnWalk struct {
	path []sim.GridPoint
	at   int
}

func (d *drawnWalk) tile() sim.GridPoint { return d.path[min(d.at, len(d.path)-1)] }

func villageTile(x, y int) sim.TilePos { return sim.TilePos{X: sim.PadX + x, Y: sim.PadY + y} }

// put adds an actor who stands on a tile.
func put(t *testing.T, w *sim.World, id sim.ActorID, at sim.TilePos) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors[id] = &sim.Actor{ID: id, DisplayName: string(id), Pos: at}
		return nil, nil
	}}); err != nil {
		t.Fatalf("put %s: %v", id, err)
	}
}

func sendTo(t *testing.T, w *sim.World, id sim.ActorID, to sim.TilePos, now time.Time) {
	t.Helper()
	if _, err := w.Send(sim.MoveActor(id, sim.NewPositionDestination(to), false, now)); err != nil {
		t.Fatalf("MoveActor %s: %v", id, err)
	}
}

// watch ticks until nobody walks, and holds after every tick that each walker's told
// path has them where they are. It returns the tiles of each after each tick, and
// how many changes of way were told.
func watch(t *testing.T, w *sim.World, now time.Time, maxTicks int, ids ...sim.ActorID) (map[sim.ActorID][]sim.TilePos, int) {
	t.Helper()
	drawn, told := map[sim.ActorID]*drawnWalk{}, 0
	w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, e sim.Event) {
		if e, ok := e.(*sim.ActorWayChanged); ok {
			drawn[e.ActorID] = &drawnWalk{path: e.Path}
			told++
		}
	}))
	for _, id := range ids {
		drawn[id] = &drawnWalk{path: moveIntentOf(t, w, id).Path}
	}
	trail := map[sim.ActorID][]sim.TilePos{}
	for tick := 0; tick < maxTicks; tick++ {
		for _, id := range ids {
			drawn[id].at++
		}
		before := map[sim.ActorID]*drawnWalk{}
		for _, id := range ids {
			before[id] = drawn[id]
		}
		tickLoco(t, w, now)
		walking := false
		for _, id := range ids {
			at, _ := actorSpatial(t, w, id)
			trail[id] = append(trail[id], at)
			if moveIntentOf(t, w, id) == nil {
				continue
			}
			walking = true
			if got := drawn[id].tile(); got != (sim.GridPoint{X: at.X, Y: at.Y}) {
				t.Fatalf("tick %d: %s stands on %v, and the clients were told %v", tick, id, at, got)
			}
		}
		if !walking {
			return trail, told
		}
	}
	t.Fatalf("still walking after %d ticks: %v", maxTicks, trail)
	return nil, 0
}

func TestWalkRound_SomebodyWhoStandsInTheWay(t *testing.T) {
	w, cancel, _ := buildLocomotionTestWorld(t)
	defer cancel()
	now := time.Now().UTC()
	stands := villageTile(12, 5)
	put(t, w, "stands", stands)
	sendTo(t, w, "walker", villageTile(20, 5), now)
	trail, told := watch(t, w, now, 25, "walker")
	for _, at := range trail["walker"] {
		if at == stands {
			t.Errorf("the walker went through them: %v", trail["walker"])
		}
	}
	if got := len(trail["walker"]); got > 17 {
		t.Errorf("%d ticks for 15 tiles and one person: they stopped on the way", got)
	}
	if told == 0 || told > 3 {
		t.Errorf("%d changes of way told for one person passed, want 1 to 3", told)
	}
}

func TestWalkRound_TwoWhoMeetHeadOn(t *testing.T) {
	for gap := 9; gap <= 10; gap++ { // they meet on a tile, or between two
		w, cancel, _ := buildLocomotionTestWorld(t)
		now := time.Now().UTC()
		put(t, w, "comes", villageTile(5+gap, 5))
		sendTo(t, w, "walker", villageTile(5+gap, 5), now)
		sendTo(t, w, "comes", villageTile(5, 5), now)
		trail, _ := watch(t, w, now, 30, "walker", "comes")
		a, b := trail["walker"], trail["comes"]
		for i := range min(len(a), len(b)) {
			if a[i] == b[i] {
				t.Errorf("gap %d, tick %d: both on %v", gap, i, a[i])
			}
			if i > 0 && a[i] == b[i-1] && b[i] == a[i-1] {
				t.Errorf("gap %d, tick %d: they went through each other between %v and %v", gap, i, a[i], b[i])
			}
		}
		if len(a) > gap+4 || len(b) > gap+4 {
			t.Errorf("gap %d: %d and %d ticks, so they got in each other's way", gap, len(a), len(b))
		}
		cancel()
	}
}

func TestWalkRound_SomebodyAheadWhoGoesTheSameWay(t *testing.T) {
	w, cancel, _ := buildLocomotionTestWorld(t)
	defer cancel()
	now := time.Now().UTC()
	put(t, w, "ahead", villageTile(7, 5))
	sendTo(t, w, "ahead", villageTile(22, 5), now)
	sendTo(t, w, "walker", villageTile(20, 5), now)
	if _, told := watch(t, w, now, 25, "walker", "ahead"); told != 0 {
		t.Errorf("%d changes of way told, though nobody was in the way", told)
	}
}

// Where there is no way round, a walker waits, and the clients are told of it.
func TestWalkRound_AWaitIsTold(t *testing.T) {
	w, cancel, rec := buildLocomotionTestWorld(t)
	defer cancel()
	now := time.Now().UTC()
	for i, at := range []sim.TilePos{villageTile(5, 4), villageTile(5, 6), villageTile(4, 5), villageTile(6, 5)} {
		put(t, w, sim.ActorID([]string{"n", "s", "w", "e"}[i]), at)
	}
	sendTo(t, w, "walker", villageTile(5, 1), now)
	watch(t, w, now, 40, "walker")
	waits := rec.countEvents(func(e sim.Event) bool {
		c, ok := e.(*sim.ActorWayChanged)
		return ok && len(c.Path) == 1
	})
	if waits != 1 {
		t.Errorf("%d waits told, want one for the one wait", waits)
	}
}
