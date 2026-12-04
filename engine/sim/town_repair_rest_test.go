package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// town_repair_rest_test.go — LLM-1120. A hand on the town's repair work finishes
// it before any engine walk takes them off: the red-tired march home (ShiftTick),
// the closing-time turn-out (EvictNonTenantsAtClose), and the homeless rest floor
// (RouteHomelessToRest). Any of those walks would cancel the repair: no bounty,
// and the site stays broken.

// startTownRepair puts id on an hour-long town repair of site.
func startTownRepair(t *testing.T, w *sim.World, id sim.ActorID, site sim.VillageObjectID, now time.Time) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		world.Actors[id].SourceActivity = &sim.SourceActivity{
			Kind: sim.SourceActivityRepair, ObjectID: site, PublicWorks: true, Bounty: 12,
			StartedAt: now, Until: now.Add(time.Hour),
		}
	})
}

// repairing reports whether id still has a town repair in progress.
func repairing(t *testing.T, w *sim.World, id sim.ActorID) bool {
	t.Helper()
	on := false
	mustSend(t, w, func(world *sim.World) { on = world.Actors[id].SourceActivity.IsHandTownRepair() })
	return on
}

// warranted reports whether id has an open warrant.
func warranted(t *testing.T, w *sim.World, id sim.ActorID) bool {
	t.Helper()
	on := false
	mustSend(t, w, func(world *sim.World) { on = world.Actors[id].WarrantedSince != nil })
	return on
}

func endRepair(t *testing.T, w *sim.World, id sim.ActorID) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) { world.Actors[id].SourceActivity = nil })
}

func TestShiftTick_RedTiredHandFinishesTownRepair(t *testing.T) {
	w, cancel, _ := buildMoveTestWorld(t)
	defer cancel()
	now := time.Now().UTC()
	mustSend(t, w, func(world *sim.World) {
		a := world.Actors["walker"]
		a.Kind = sim.KindNPCShared
		a.HomeStructureID = "inn"
		// An empty window is always off shift, so the clock does not matter.
		a.ScheduleStartMin, a.ScheduleEndMin = intp(720), intp(720)
		// Red-tired in the middle of the repair, after the shift ended.
		a.Needs = map[sim.NeedKey]int{"tiredness": sim.NeedMax}
	})
	startTownRepair(t, w, "walker", "lamp", now)

	if _, err := w.Send(sim.ShiftTick(now)); err != nil {
		t.Fatalf("ShiftTick: %v", err)
	}
	if moveIntentOf(t, w, "walker") != nil {
		t.Error("the engine walked a hand home off a town repair")
	}
	if !repairing(t, w, "walker") {
		t.Error("the town repair was cancelled")
	}
	if warranted(t, w, "walker") {
		t.Error("a hand at the repair was woken to go home")
	}

	// Once the repair lands, the rest floor takes over.
	endRepair(t, w, "walker")
	if _, err := w.Send(sim.ShiftTick(now.Add(time.Minute))); err != nil {
		t.Fatalf("ShiftTick: %v", err)
	}
	if moveIntentOf(t, w, "walker") == nil {
		t.Error("red-tired hand was not walked home after the repair")
	}
}

// A hand below red gets the usual go-home warrant, but only after the repair.
func TestShiftTick_RestedHandWarrantedAfterTownRepair(t *testing.T) {
	w, cancel, _ := buildMoveTestWorld(t)
	defer cancel()
	now := time.Now().UTC()
	mustSend(t, w, func(world *sim.World) {
		a := world.Actors["walker"]
		a.Kind = sim.KindNPCShared
		a.HomeStructureID = "inn"
		// An empty window is always off shift, so the clock does not matter.
		a.ScheduleStartMin, a.ScheduleEndMin = intp(720), intp(720)
		a.Needs = map[sim.NeedKey]int{"tiredness": 0}
	})
	startTownRepair(t, w, "walker", "lamp", now)
	if _, err := w.Send(sim.ShiftTick(now)); err != nil {
		t.Fatalf("ShiftTick: %v", err)
	}
	if warranted(t, w, "walker") {
		t.Error("a hand at the repair was woken to go home")
	}

	endRepair(t, w, "walker")
	if _, err := w.Send(sim.ShiftTick(now.Add(time.Minute))); err != nil {
		t.Fatalf("ShiftTick: %v", err)
	}
	if !warranted(t, w, "walker") {
		t.Error("no go-home warrant after the repair")
	}
}

func TestEvictNonTenantsAtClose_HandFinishesTownRepair(t *testing.T) {
	w, cancel, _ := buildMoveTestWorld(t)
	defer cancel()
	now := time.Now().UTC()
	mustSend(t, w, func(world *sim.World) {
		sim.SetActorInsideStructure(world, world.Actors["walker"], "inn")
	})
	startTownRepair(t, w, "walker", "inn", now)

	if _, err := w.Send(sim.EvictNonTenantsAtClose("inn", now)); err != nil {
		t.Fatalf("EvictNonTenantsAtClose: %v", err)
	}
	if moveIntentOf(t, w, "walker") != nil || !repairing(t, w, "walker") {
		t.Error("the close-up turned a hand out in the middle of a town repair")
	}

	endRepair(t, w, "walker")
	if _, err := w.Send(sim.EvictNonTenantsAtClose("inn", now)); err != nil {
		t.Fatalf("EvictNonTenantsAtClose: %v", err)
	}
	if moveIntentOf(t, w, "walker") == nil {
		t.Error("the hand was not turned out after the repair")
	}
}

func TestRouteHomelessToRest_HandFinishesTownRepair(t *testing.T) {
	w, cancel := buildRestFloorWorld(t, eligibleVagrant())
	defer cancel()
	now := time.Now().UTC()
	startTownRepair(t, w, "vagrant", "oak", now)

	if n := routeRest(t, w, now); n != 0 || hasMoveIntent(t, w, "vagrant") || !repairing(t, w, "vagrant") {
		t.Error("the rest floor took a hand off a town repair")
	}

	endRepair(t, w, "vagrant")
	if n := routeRest(t, w, now); n != 1 {
		t.Errorf("routed = %d after the repair, want 1", n)
	}
}
