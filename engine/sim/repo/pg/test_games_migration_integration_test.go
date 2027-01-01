package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestTestGamesMigration_Integration runs LLM-1699 on each state the old row can be in: the
// same players may open the night watch afterwards, and the engine takes the new value.
func TestTestGamesMigration_Integration(t *testing.T) {
	old := sim.GamesInTest
	sim.GamesInTest = []string{"night-watch"}
	t.Cleanup(func() { sim.GamesInTest = old })
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	run := func(sql string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	file := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	up, down := file("LLM-1699-test-games_up.sql"), file("LLM-1699-test-games_down.sql")
	rows := func() string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(ctx, `SELECT coalesce(string_agg(key || '=' || value, ' | ' ORDER BY key), '')
			FROM setting WHERE key IN ('night_watch_players', 'test_games')`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	clear := `DELETE FROM setting WHERE key IN ('night_watch_players', 'test_games')`

	for _, tc := range []struct{ name, seed, want string }{
		{"two names", `('night_watch_players', 'ann,ben')`, "night-watch:ann, night-watch:ben"},
		{"spaces and empty places", `('night_watch_players', ' ben , ,ann,')`, "night-watch:ben, night-watch:ann"},
		{"a tab and a line's end", `('night_watch_players', E'\tann\r\n,\t,\n')`, "night-watch:ann"},
		{"nobody", `('night_watch_players', '')`, ""},
		{"no value", `('night_watch_players', NULL)`, ""},
		{"changed since", `('night_watch_players', 'ann'), ('test_games', 'night-watch:*')`, "night-watch:*"},
	} {
		run(clear)
		run(`INSERT INTO setting (key, value) VALUES ` + tc.seed)
		for _, again := range []string{"", ", run again"} {
			run(up)
			want := ""
			if tc.want != "" {
				want = "test_games=" + tc.want
			}
			if got := rows(); got != want {
				t.Errorf("%s%s: %q, want %q", tc.name, again, got, want)
			}
		}
		if _, err := sim.ApplySetting(&sim.WorldSettings{}, sim.TestGamesSettingKey, tc.want); err != nil {
			t.Errorf("%s: the engine refuses it: %v", tc.name, err)
		}
		if got := sim.TestGamesOf(tc.want, "ann"); (len(got) == 1) != (tc.want != "") {
			t.Errorf("%s: ann may open %v", tc.name, got)
		}
	}

	for _, tc := range []struct{ value, want string }{
		{"night-watch:ann, night-watch:ben", "night_watch_players=ann, ben"},
		{"night-watch:*, night-watch:ann, another:ben", "night_watch_players=ann"},
		{"another:ben", ""},
	} {
		run(clear)
		run(`INSERT INTO setting (key, value) VALUES ('test_games', '` + tc.value + `')`)
		run(down)
		if got := rows(); got != tc.want {
			t.Errorf("down of %q: %q, want %q", tc.value, got, tc.want)
		}
	}
}
