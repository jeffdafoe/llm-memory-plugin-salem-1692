package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestTrayNoTestMigration_Integration (LLM-1702d): the tray's entries leave the setting, the others
// stay, and the engine takes what is left; the down opens the tray to everybody again.
func TestTrayNoTestMigration_Integration(t *testing.T) {
	old := sim.GamesInTest
	sim.GamesInTest = []string{"night-watch"}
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
		{"night-watch:ann, night-watch:ben, tray:*", "night-watch:ann, night-watch:ben", "night-watch:ann, night-watch:ben, tray:*"},
		{"tray:ann,night-watch:*, tray : ben ", "night-watch:*", "night-watch:*, tray:*"},
		{"tray:*", "", "tray:*"},
		{"night-watch:tray", "night-watch:tray", "night-watch:tray, tray:*"}, // a player of that name
		{"", "", "tray:*"},
	} {
		if _, err := f.Pool.Exec(ctx, `INSERT INTO setting (key, value) VALUES ('test_games', $1) ON CONFLICT (key) DO UPDATE SET value = $1`, tc.seed); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			run("LLM-1702d-tray-no-test_up.sql")
			if got := value(); got != tc.up {
				t.Errorf("%q becomes %q, want %q", tc.seed, got, tc.up)
			}
		}
		if _, err := sim.ApplySetting(&sim.WorldSettings{}, sim.TestGamesSettingKey, value()); err != nil {
			t.Errorf("the engine refuses %q: %v", value(), err)
		}
		for range 2 {
			run("LLM-1702d-tray-no-test_down.sql")
			if got := value(); got != tc.down {
				t.Errorf("back from %q: %q, want %q", tc.up, got, tc.down)
			}
		}
	}
	// A village that never had the setting.
	if _, err := f.Pool.Exec(ctx, `DELETE FROM setting WHERE key = 'test_games'`); err != nil {
		t.Fatal(err)
	}
	run("LLM-1702d-tray-no-test_up.sql")
	if got := value(); got != "no row" {
		t.Errorf("without the setting: %q", got)
	}
}
