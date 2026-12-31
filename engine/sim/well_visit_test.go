package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// well_visit_test.go — LLM-1694: a drink at a well is one unbroken visit. The
// drinker takes drink after drink until the thirst is gone, and the visit counts
// as one use of the well.

// wellVisit starts a visit of who at well-a with this thirst and returns its start.
func wellVisit(t *testing.T, w *sim.World, who sim.ActorID, thirst int) time.Time {
	t.Helper()
	placeAt(t, w, who, "well-a")
	setNeed(t, w, who, "thirst", thirst)
	if _, err := w.Send(sim.StartRefreshAtArrival(who)); err != nil {
		t.Fatalf("StartRefreshAtArrival: %v", err)
	}
	return liveActivity(t, w, who).StartedAt
}

func landDrinks(t *testing.T, w *sim.World, at time.Time) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) { sim.CompleteDueSourceActivities(world, at) })
}

func TestWellVisitGoesOnUntilQuenched(t *testing.T) {
	for _, kind := range []sim.ActorKind{sim.KindPC, sim.KindNPCShared} {
		w, cancel := buildDamageWorld(t)
		setActorKind(t, w, "anne", kind)
		var ends []bool // Continues of each completion
		mustSend(t, w, func(world *sim.World) {
			world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
				if e, ok := evt.(*sim.SourceActivityCompleted); ok {
					ends = append(ends, e.Continues)
				}
			}))
		})
		at := wellVisit(t, w, "anne", 24).Add(sim.WellDrinkDuration)
		for i, want := range []int{16, 8, 0} {
			landDrinks(t, w, at.Add(-time.Millisecond))
			if got := needOf(t, w, "anne", "thirst"); got != want+8 {
				t.Errorf("%v drink %d: thirst = %d before it lands, want %d", kind, i+1, got, want+8)
			}
			landDrinks(t, w, at)
			if got := needOf(t, w, "anne", "thirst"); got != want {
				t.Errorf("%v drink %d: thirst = %d, want %d", kind, i+1, got, want)
			}
			at = at.Add(sim.WellMoreDuration)
		}
		mustSend(t, w, func(world *sim.World) {
			if act := world.Actors["anne"].SourceActivity; act != nil {
				t.Errorf("%v: quenched, but still at it: %+v", kind, act)
			}
			if n := len(world.Actors["anne"].DwellCredits); n != 0 {
				t.Errorf("%v: %d dwell credits, want none", kind, n)
			}
			if got := world.VillageObjects["well-a"].UseSinceRepair; got != 1 {
				t.Errorf("%v: the visit counts as %d uses of the well, want 1", kind, got)
			}
			if len(ends) != 3 || !ends[0] || !ends[1] || ends[2] {
				t.Errorf("%v: Continues of the drinks = %v, want [true true false]", kind, ends)
			}
		})
		cancel()
	}
}

// A little thirst is one drink, as before.
func TestWellVisitOfALittleThirstIsOneDrink(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	landDrinks(t, w, wellVisit(t, w, "anne", 8).Add(sim.WellDrinkDuration))
	mustSend(t, w, func(world *sim.World) {
		if a := world.Actors["anne"]; a.SourceActivity != nil || a.Needs["thirst"] != 0 {
			t.Errorf("thirst = %d, activity = %+v; want 0 and none", a.Needs["thirst"], a.SourceActivity)
		}
	})
}

// Only the thirst keeps somebody at a well, not another need that the place eases.
func TestWellVisitIsForThirstAlone(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	mustSend(t, w, func(world *sim.World) {
		well := world.VillageObjects["well-a"]
		well.Refreshes = append(well.Refreshes, &sim.ObjectRefresh{Attribute: "tiredness", Amount: -1})
		world.Actors["anne"].Needs = map[sim.NeedKey]int{"tiredness": 20}
	})
	landDrinks(t, w, wellVisit(t, w, "anne", 8).Add(sim.WellDrinkDuration))
	mustSend(t, w, func(world *sim.World) {
		if a := world.Actors["anne"]; a.SourceActivity != nil || a.Needs["thirst"] != 0 || a.Needs["tiredness"] != 19 {
			t.Errorf("needs = %v, activity = %+v; want thirst 0, tiredness 19 and none", a.Needs, a.SourceActivity)
		}
	})
}

// Gone from the well before a drink lands: what was drunk stays, no more is taken.
func TestWellVisitEndsWhenTheDrinkerLeaves(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	first := wellVisit(t, w, "anne", 24).Add(sim.WellDrinkDuration)
	landDrinks(t, w, first)
	mustSend(t, w, func(world *sim.World) { world.Actors["anne"].Pos.X += 5 })
	landDrinks(t, w, first.Add(sim.WellMoreDuration))
	mustSend(t, w, func(world *sim.World) {
		if a := world.Actors["anne"]; a.SourceActivity != nil || a.Needs["thirst"] != 16 {
			t.Errorf("thirst = %d, activity = %+v; want 16 and none", a.Needs["thirst"], a.SourceActivity)
		}
	})
}

// The well breaks in the middle of a visit: it gives nothing more, and the visit ends.
func TestWellVisitEndsWhenTheWellBreaks(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	first := wellVisit(t, w, "anne", 24).Add(sim.WellDrinkDuration)
	landDrinks(t, w, first)
	breakWell(t, w, "well-a")
	landDrinks(t, w, first.Add(sim.WellMoreDuration))
	mustSend(t, w, func(world *sim.World) {
		if a := world.Actors["anne"]; a.SourceActivity != nil || a.Needs["thirst"] != 16 {
			t.Errorf("thirst = %d, activity = %+v; want 16 and none", a.Needs["thirst"], a.SourceActivity)
		}
	})
}

// The taste of iron comes with the last drink, whose end is the one that is told.
func TestWellVisitFoulWellOmenAtTheLastDrink(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	armOmen(t, w, sim.OmenFoulWell, "anne")
	var omens []sim.OmenKind
	mustSend(t, w, func(world *sim.World) {
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if e, ok := evt.(*sim.SourceActivityCompleted); ok {
				omens = append(omens, e.Omen)
			}
		}))
	})
	first := wellVisit(t, w, "anne", 16).Add(sim.WellDrinkDuration)
	landDrinks(t, w, first)
	landDrinks(t, w, first.Add(sim.WellMoreDuration))
	mustSend(t, w, func(*sim.World) {
		if len(omens) != 2 || omens[0] != "" || omens[1] != sim.OmenFoulWell {
			t.Errorf("omens of the drinks = %q, want none and then the foul well", omens)
		}
	})
}

// Somebody very thirsty who stands at a well without having walked there (placed,
// or loaded from a save) gets the same visit from the minute tick.
func TestStandingAtAWellStartsAVisit(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	placeAt(t, w, "anne", "well-a")
	setNeed(t, w, "anne", "thirst", 20)
	now := time.Now().UTC()
	if _, err := w.Send(sim.ApplyDwellTick(now)); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := needOf(t, w, "anne", "thirst"); got != 20 {
		t.Errorf("thirst = %d at once, want 20: the drink takes its time", got)
	}
	act := liveActivity(t, w, "anne")
	if act == nil || act.Kind != sim.SourceActivityRefresh || act.ObjectID != "well-a" || act.Until.Sub(now) != sim.WellDrinkDuration {
		t.Fatalf("activity = %+v, want a drink at well-a", act)
	}
	at := now.Add(sim.WellDrinkDuration)
	for range 3 {
		landDrinks(t, w, at)
		at = at.Add(sim.WellMoreDuration)
	}
	if got := needOf(t, w, "anne", "thirst"); got != 0 {
		t.Errorf("thirst = %d after the visit, want 0", got)
	}
}
