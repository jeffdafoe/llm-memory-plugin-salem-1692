package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestNightWatchForAllMigration_Integration (LLM-1623d): the night watch's entries leave the setting, the others
// stay, and the engine takes what is left; the down puts it back in test, open to everybody.
func TestNightWatchForAllMigration_Integration(t *testing.T) {
	old := sim.GamesInTest
	sim.GamesInTest = []string{"puzzle"}
	t.Cleanup(func() { sim.GamesInTest = old })
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	run := func(name string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Pool.Exec(ctx, string(b)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	value := func() (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(ctx, `SELECT coalesce((SELECT value FROM setting WHERE key = 'test_games'), 'no row')`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, tc := range []struct{ seed, up, down string }{
		{"night-watch:ann, night-watch:ben", "", "night-watch:*"}, // as it is in Salem
		{"night-watch:ann,puzzle:*, night-watch : ben ", "puzzle:*", "puzzle:*, night-watch:*"},
		{"puzzle:night-watch", "puzzle:night-watch", "puzzle:night-watch, night-watch:*"}, // a player of that name
		{"", "", "night-watch:*"},
	} {
		if _, err := f.Pool.Exec(ctx, `INSERT INTO setting (key, value) VALUES ('test_games', $1) ON CONFLICT (key) DO UPDATE SET value = $1`, tc.seed); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			run("LLM-1623d-night-watch-for-all_up.sql")
			if got := value(); got != tc.up {
				t.Errorf("%q becomes %q, want %q", tc.seed, got, tc.up)
			}
		}
		if _, err := sim.ApplySetting(&sim.WorldSettings{}, sim.TestGamesSettingKey, value()); err != nil {
			t.Errorf("the engine refuses %q: %v", value(), err)
		}
		for range 2 {
			run("LLM-1623d-night-watch-for-all_down.sql")
			if got := value(); got != tc.down {
				t.Errorf("back from %q: %q, want %q", tc.up, got, tc.down)
			}
		}
	}
	// Somebody was named since: the down still opens it to everybody.
	if _, err := f.Pool.Exec(ctx, `UPDATE setting SET value = 'night-watch:ann' WHERE key = 'test_games'`); err != nil {
		t.Fatal(err)
	}
	run("LLM-1623d-night-watch-for-all_down.sql")
	if got := value(); got != "night-watch:ann, night-watch:*" {
		t.Errorf("with a name there: %q", got)
	}
	// A village that never had the setting.
	if _, err := f.Pool.Exec(ctx, `DELETE FROM setting WHERE key = 'test_games'`); err != nil {
		t.Fatal(err)
	}
	run("LLM-1623d-night-watch-for-all_up.sql")
	if got := value(); got != "no row" {
		t.Errorf("without the setting: %q", got)
	}
}
