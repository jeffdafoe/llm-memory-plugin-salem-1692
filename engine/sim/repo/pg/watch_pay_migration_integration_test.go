package pg

import (
	"reflect"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1623: the record of the day's watches is saved and comes back, a broken one does not stop
// the start, and both files can run twice.
func TestWatchPayMigration_Integration(t *testing.T) {
	f := newFixture(t)
	up, down := readMigrationsFile(t, "LLM-1623f-watch-pay_up.sql"), readMigrationsFile(t, "LLM-1623f-watch-pay_down.sql")
	execAll(t, f, down, down, up, up, `INSERT INTO world_state (id, phase) VALUES (1, 'day') ON CONFLICT DO NOTHING`)
	repo := NewEnvironmentRepo(f.Pool)
	load := func(want sim.WatchDay) (sim.WorldEnvironment, sim.Phase) {
		t.Helper()
		env, phase, _, err := repo.Load(t.Context())
		if err != nil || !reflect.DeepEqual(env.WatchDay, want) {
			t.Fatalf("the day comes back as %+v, %v, want %+v", env.WatchDay, err, want)
		}
		return env, phase
	}
	env, phase := load(sim.WatchDay{})
	day := sim.WatchDay{Day: "2027-01-02", Lost: 2, Watched: []sim.ActorID{"ann", "ben"}}
	env.WatchDay = day
	tx, err := NewRepository(f.Pool).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveSnapshot(t.Context(), tx, env, phase); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	load(day)
	execAll(t, f, `UPDATE world_state SET watch_day = '{"lost": "many"}'`)
	load(sim.WatchDay{})
}
