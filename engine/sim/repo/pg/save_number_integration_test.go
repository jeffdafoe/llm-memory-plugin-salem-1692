package pg

import (
	"context"
	"errors"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestIntegration_SaveNumber: LLM-1546, real pg. Each save has a higher number than the one
// before it, and it stands in the database together with the village. So a village that is
// put back from a copy has the number of that copy.
func TestIntegration_SaveNumber(t *testing.T) {
	v := newAwayVillage(t)
	inDB := func() (n int64) {
		t.Helper()
		if err := v.f.Pool.QueryRow(t.Context(), `SELECT save_number FROM world_state`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	says := func(when string, wantLoaded, wantSaved int64) {
		t.Helper()
		if loaded, saved := v.w.SaveNumbers(); loaded != wantLoaded || saved != wantSaved {
			t.Errorf("%s the village says %d, %d, want %d, %d", when, loaded, saved, wantLoaded, wantSaved)
		}
	}
	v.start()
	before := inDB()
	says("at the start", before, before)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go v.w.Run(ctx)
	full := errors.New("the disk is full")
	save := func(err error) {
		t.Helper()
		_, got := sim.CheckpointNow(t.Context(), v.w, func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
			if err != nil {
				return err
			}
			return SaveWorld(ctx, NewRepository(v.f.Pool), cp)
		})
		if !errors.Is(got, err) {
			t.Fatal(got)
		}
	}
	save(nil)
	says("after a save", before, before+1)
	save(full)
	says("after a save that failed", before, before+1)
	if n := inDB(); n != before+1 {
		t.Errorf("a save that failed left the number %d", n)
	}
	save(nil)
	says("after the next one", before, before+3)
	if n := inDB(); n != before+3 {
		t.Errorf("the database has %d", n)
	}
	v.exec(`CREATE TABLE backup AS TABLE world_state`)
	save(nil)
	v.exec(`UPDATE world_state SET save_number = b.save_number FROM backup b`)
	cancel()
	v.start()
	says("after a restore", before+3, before+3)
}
