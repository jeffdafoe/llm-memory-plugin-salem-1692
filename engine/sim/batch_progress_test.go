package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1256: BatchProgress reads how far along a cycle is; an unknown total
// (0, or below the work left) reads as just begun.
func TestBatchProgress(t *testing.T) {
	cases := []struct {
		name             string
		remaining, total int64
		want             float64
	}{
		{"just begun", 7200, 7200, 0},
		{"a quarter done", 5400, 7200, 0.25},
		{"done", 0, 7200, 1},
		{"total not known", 5400, 0, 0},
		{"total below remaining", 5400, 3600, 0},
	}
	for _, c := range cases {
		if got := sim.BatchProgress(c.remaining, c.total); got != c.want {
			t.Errorf("%s: BatchProgress(%d, %d) = %v, want %v", c.name, c.remaining, c.total, got, c.want)
		}
	}
}

// LLM-1256: a cycle keeps its work at the start (after the speed input) as
// TotalSeconds while the produce tick works RemainingSeconds down.
func TestProductionCycleKeepsItsTotal(t *testing.T) {
	now := time.Now().UTC()
	w, cancel := buildShovelSmithWorld(t, map[sim.ItemKind]int{"iron": 1}, "")
	defer cancel()
	if _, err := w.Send(sim.StartProductionCycle("ezekiel", "shovel", "", false)); err != nil {
		t.Fatalf("StartProductionCycle: %v", err)
	}
	rewindSmithAnchor(t, w, now, 1800*time.Second)
	if _, err := w.Send(sim.ApplyProduceTick(now)); err != nil {
		t.Fatalf("tick: %v", err)
	}
	got, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		act := world.Actors["ezekiel"].ProductionActivity
		if act == nil {
			return nil, nil
		}
		return *act, nil
	}})
	if err != nil {
		t.Fatalf("read activity: %v", err)
	}
	act, ok := got.(sim.ProductionActivity)
	if !ok {
		t.Fatalf("no cycle in the works after 1800 s of a 7200 s batch")
	}
	if act.TotalSeconds != 7200 || act.RemainingSeconds != 5400 {
		t.Errorf("total/remaining = %d/%d, want 7200/5400 (the halved cycle, a quarter worked)", act.TotalSeconds, act.RemainingSeconds)
	}
	if p := sim.BatchProgress(act.RemainingSeconds, act.TotalSeconds); p != 0.25 {
		t.Errorf("progress = %v, want 0.25", p)
	}
}
