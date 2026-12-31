package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestFinishedWellRepairStartsTheMendersDrink (LLM-1048): a hand who mends a
// broken well stands on its pin. The arrival drink was skipped because the well
// was broken, and move_to there is a no-op, so no later arrival will start one.
// The landed repair starts the drink itself, the same timed window an arrival
// opens, and the drink lands on the next sweep. The mender is red on hunger and
// thirst, as Lewis Walker and Constance Scott were.
func TestFinishedWellRepairStartsTheMendersDrink(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	breakWell(t, w, "well-a")
	placeAt(t, w, "anne", "well-a")
	mustSend(t, w, func(world *sim.World) {
		world.Actors["anne"].Needs = map[sim.NeedKey]int{"thirst": 20, "hunger": 20}
	})

	if _, err := w.Send(sim.StartRepair("anne")); err != nil {
		t.Fatalf("worker StartRepair: %v", err)
	}
	now := time.Now().UTC()
	mustSend(t, w, func(world *sim.World) {
		world.Actors["anne"].SourceActivity.Until = now.Add(-time.Second)
		sim.CompleteDueSourceActivities(world, now)
	})
	mustSend(t, w, func(world *sim.World) {
		// t.Error, not t.Fatal: this runs on the world goroutine, where FailNow
		// would stop that goroutine and leave mustSend waiting forever.
		if world.VillageObjects["well-a"].Damaged() {
			t.Error("well still broken after the repair landed")
		}
		act := world.Actors["anne"].SourceActivity
		if act == nil || act.Kind != sim.SourceActivityRefresh || act.ObjectID != "well-a" {
			t.Errorf("after the repair SourceActivity = %+v, want the drink at well-a", act)
		} else if got := act.Until.Sub(act.StartedAt); got != sim.WellDrinkDuration {
			// LLM-1182: long enough for the drawn haul and drink.
			t.Errorf("drink at the well lasts %v, want %v", got, sim.WellDrinkDuration)
		}
		if got := world.Actors["anne"].Needs["thirst"]; got != 20 {
			t.Errorf("thirst = %d before the drink lands, want 20", got)
		}
	})
	mustSend(t, w, func(world *sim.World) {
		sim.CompleteDueSourceActivities(world, now.Add(sim.WellDrinkDuration+time.Second))
	})
	mustSend(t, w, func(world *sim.World) {
		anne := world.Actors["anne"]
		if got := anne.Needs["thirst"]; got != 12 {
			t.Errorf("thirst = %d after the drink, want 12 (20 - 8)", got)
		}
		if got := anne.Needs["hunger"]; got != 20 {
			t.Errorf("hunger = %d, want 20 (a well eases no hunger)", got)
		}
		// Still thirsty, so the mender drinks on (LLM-1694).
		if act := anne.SourceActivity; act == nil || !act.Repeat || act.ObjectID != "well-a" {
			t.Errorf("SourceActivity = %+v after the first drink, want the next one", act)
		}
	})
}

// TestFinishedRepairElsewhereStartsNoDrink: the drink start is bound to the
// mended site. A hand whose repair of well-a lands while it stands at another
// well gets no drink at that other well.
func TestFinishedRepairElsewhereStartsNoDrink(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	breakWell(t, w, "well-a")
	placeAt(t, w, "anne", "well-a")
	if _, err := w.Send(sim.StartRepair("anne")); err != nil {
		t.Fatalf("worker StartRepair: %v", err)
	}
	now := time.Now().UTC()
	mustSend(t, w, func(world *sim.World) {
		anne := world.Actors["anne"]
		// Teleport onto the other well's pin without a move (a move would abandon
		// the window). The repair still lands — it is bound to act.ObjectID — but
		// the drink must not start at well-b.
		anne.Pos = world.VillageObjects["well-b"].Pos.Tile()
		anne.SourceActivity.Until = now.Add(-time.Second)
		sim.CompleteDueSourceActivities(world, now)
		if world.VillageObjects["well-a"].Damaged() {
			t.Error("the repair did not land")
		}
		if anne.SourceActivity != nil {
			t.Errorf("SourceActivity = %+v, want none — the drink starts only at the mended well", anne.SourceActivity)
		}
	})
}

// TestWellDrinkOutlastsAnEat (LLM-1182): a drink begun by arriving at a well is
// still going when an eat would have ended, and lands once its own window ends.
func TestWellDrinkOutlastsAnEat(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	placeAt(t, w, "anne", "well-a")
	setNeed(t, w, "anne", "thirst", 20)
	if _, err := w.Send(sim.StartRefreshAtArrival("anne")); err != nil {
		t.Fatalf("StartRefreshAtArrival: %v", err)
	}
	start := liveActivity(t, w, "anne").StartedAt
	for _, step := range []struct {
		after time.Duration
		want  int
	}{
		{sim.RefreshActivityDuration + time.Second, 20},
		{sim.WellDrinkDuration, 12},
	} {
		mustSend(t, w, func(world *sim.World) {
			sim.CompleteDueSourceActivities(world, start.Add(step.after))
		})
		if got := needOf(t, w, "anne", "thirst"); got != step.want {
			t.Errorf("thirst = %d after %v, want %d", got, step.after, step.want)
		}
	}
}
