package pg

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1623: a new village lives through a year of corn, from the first day in winter to the
// next one, with a restart in the middle of the harvest.
func TestAYearOfCorn_Integration(t *testing.T) {
	const moses, shock = sim.ActorID("019da6ae-3376-73fc-8872-1cbb3ada1c78"), sim.VillageObjectID("16230000-0000-4000-8000-000000000101")
	f := newInstall(t)
	start := func() (*sim.World, func(fn func(w *sim.World)), func()) {
		w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		go w.Run(ctx)
		do := func(fn func(w *sim.World)) {
			t.Helper()
			if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { fn(w); return nil, nil }}); err != nil {
				t.Fatal(err)
			}
		}
		do(func(w *sim.World) { // he is at his post, and it does not snow
			w.Actors[moses].InsideStructureID = w.Actors[moses].WorkStructureID
			w.Environment.SnowCoverX100 = 0
		})
		return w, do, cancel
	}
	w, do, stop := start()
	defer func() { stop() }()
	var corn, standing int
	var plant, crib string
	live := func(from, to string) {
		t.Helper()
		first, _ := time.Parse(time.DateOnly, from)
		last, _ := time.Parse(time.DateOnly, to)
		for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
			for h := range 2 {
				if _, err := w.Send(sim.RegrowObjects(day.Add(time.Duration(16+h) * time.Hour))); err != nil {
					t.Fatal(err)
				}
			}
		}
		do(func(w *sim.World) {
			corn = *w.VillageObjects[cornCrib].Refreshes[0].AvailableQuantity
			crib, plant = w.VillageObjects[cornCrib].CurrentState, w.VillageObjects[shock].CurrentState
			standing, _ = sim.Shocks(w.VillageObjects, w.Assets, moses)
		})
	}
	want := func(when string, wantCorn, wantStanding int, wantPlant, wantCrib string) {
		t.Helper()
		if corn != wantCorn || standing != wantStanding || plant != wantPlant || crib != wantCrib {
			t.Errorf("%s: %d corn (%s), %d shocks, the first plant shows %q; want %d (%s), %d, %q", when, corn, crib, standing, plant, wantCorn, wantCrib, wantStanding, wantPlant)
		}
	}
	live("2026-12-30", "2026-12-31")
	want("the first days", 400, 0, "stubble", "fill4")
	live("2027-04-01", "2027-04-02")
	want("April", 400, 0, "shoots", "fill4")
	live("2027-06-01", "2027-06-02")
	want("June", 400, 0, "half-grown", "fill4")
	live("2027-07-01", "2027-07-02")
	want("July", 400, 0, "tall", "fill4")
	do(func(w *sim.World) { // the village has eaten nearly all of it
		left := 20
		w.VillageObjects[cornCrib].Refreshes[0].AvailableQuantity = &left
	})
	live("2027-09-01", "2027-10-31")
	want("the end of October", 20+10*24, 10, "stubble", "fill3")

	var saved *sim.CheckpointSnapshot
	do(func(w *sim.World) { saved = w.BuildCheckpointSnapshot() })
	if err := SaveWorld(t.Context(), NewRepository(f.Pool), saved); err != nil {
		t.Fatal(err)
	}
	stop()
	w, do, stop = start()
	live("2027-11-01", "2027-11-01")
	want("the day after a restart", 20+10*24, 10, "stubble", "fill3")
	live("2027-11-02", "2027-12-02")
	want("the next winter", 480, 0, "stubble", "fill4")
}
