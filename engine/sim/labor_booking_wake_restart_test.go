package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// TestPromisedHandIsWokenAfterARestart: the sleep and the promise both come back from the
// database, and the wake is worked out from them, so a restart in the night changes nothing
// (LLM-1414). The lead is the default, because nothing has set it.
func TestPromisedHandIsWokenAfterARestart(t *testing.T) {
	opening := time.Date(2026, 12, 17, 7, 0, 0, 0, time.UTC)
	evening, abedUntil := opening.Add(-11*time.Hour), opening.Add(3*time.Hour)
	repo, handles := mem.NewRepository()
	nine, seven, night := 9*60, 7*60, 19*60
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"lewis": {
			ID: "lewis", DisplayName: "Lewis Walker", Kind: sim.KindNPCStateful, State: sim.StateSleeping,
			HomeStructureID: "home", InsideStructureID: "home", SleepingUntil: &abedUntil,
			ScheduleStartMin: &nine, ScheduleEndMin: &night, RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
		"joseph": {
			ID: "joseph", DisplayName: "Joseph Scott", Kind: sim.KindNPCStateful, State: sim.StateIdle, Coins: 50,
			WorkStructureID: "mill", ScheduleStartMin: &seven, ScheduleEndMin: &night, RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"home": {ID: "home", DisplayName: "Walker Residence"}, "mill": {ID: "mill", DisplayName: "Mill"},
	})
	handles.LaborContracts.Seed(map[sim.LaborID]*sim.LaborOffer{122: {
		ID: 122, WorkerID: "lewis", EmployerID: "joseph", Reward: 10, DurationMin: 240,
		State: sim.LaborStateBooked, CreatedAt: evening, AcceptedAt: &evening, StartsAt: opening,
	}})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	w.Settings.Location = time.UTC
	for _, step := range []struct {
		before time.Duration
		asleep bool
	}{{31 * time.Minute, true}, {30 * time.Minute, false}} {
		if _, err := sim.WakeExpiredNPCSleepers(opening.Add(-step.before)).Fn(w); err != nil {
			t.Fatal(err)
		}
		if got := w.Actors["lewis"].SleepingUntil != nil; got != step.asleep {
			t.Errorf("%v before the opening: asleep %v, want %v", step.before, got, step.asleep)
		}
	}
}
