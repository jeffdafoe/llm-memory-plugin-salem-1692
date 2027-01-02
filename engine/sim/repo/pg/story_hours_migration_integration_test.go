package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestStoryHoursMigration_Integration (LLM-1537): the up reruns as a no-op, the
// down gives back LLM-892's chain and its words, and the up comes back to the
// same catalog. Words the operator changed since are left alone, both ways, and
// so are the players' rows.
func TestStoryHoursMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(b)
	}
	exec := func(label, sql string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	one := func(sql string) string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(ctx, sql).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	up, down := read("LLM-1537-story-hours_up.sql"), read("LLM-1537-story-hours_down.sql")
	const chainSQL = `SELECT string_agg(seq || ':' || id || '>' || next_mission_id, ' ' ORDER BY seq) FROM story_mission WHERE chapter = 'Arrival'`
	const wordsSQL = `SELECT offer_text FROM story_mission WHERE id = 'arrival-5'`
	const byHour = "1:arrival-1>signs-1 2:arrival-2>signs-1 3:arrival-3>signs-1 4:arrival-5>signs-1 5:arrival-4>signs-1"
	const chain = "1:arrival-1>arrival-2 2:arrival-2>arrival-3 3:arrival-3>arrival-4 4:arrival-4>arrival-5 5:arrival-5>signs-1"
	const oldWords = "No one in Salem knows who you are yet. Find one of the villagers and talk with them."

	// Later migrations are undone first: LLM-1716 put a chapter behind this one, and LLM-1541 put {village} into the words.
	exec("down LLM-1725", readMigrationsFile(t, "LLM-1725-player-lot_down.sql"))
	exec("down LLM-1716", readMigrationsFile(t, "LLM-1716-useful-hands_down.sql"))
	exec("down LLM-1541", readMigrationsFile(t, "LLM-1541-village-identity_down.sql"))
	newWords := one(wordsSQL)
	if got := one(chainSQL); got != byHour || newWords == oldWords {
		t.Fatalf("after the replay: %s, %q", got, newWords)
	}
	exec("a player's row", `INSERT INTO pc_story_mission (actor_id, mission_id, offered_at, snapshot_gen) VALUES ('pc', 'arrival-5', now(), 1)`)
	if _, err := f.Pool.Exec(ctx, `UPDATE story_mission SET part_of_day = 'noon' WHERE id = 'signs-1'`); err == nil {
		t.Error("the CHECK takes a part of the day the engine does not know")
	}
	for _, step := range []struct{ label, sql, chain, words string }{
		{"up again", up, byHour, newWords},
		{"down", down, chain, oldWords},
		{"up", up, byHour, newWords},
	} {
		exec(step.label, step.sql)
		if got := one(chainSQL); got != step.chain {
			t.Errorf("%s: %s\nwant %s", step.label, got, step.chain)
		}
		if got := one(wordsSQL); got != step.words {
			t.Errorf("%s: the talk reads %q", step.label, got)
		}
	}
	exec("the operator's words", `UPDATE story_mission SET offer_text = 'Mine.' WHERE id = 'arrival-5'`)
	exec("down over them", down)
	exec("up over them", up)
	if got := one(wordsSQL); got != "Mine." {
		t.Errorf("the operator's words became %q", got)
	}
	if n := one(`SELECT count(*)::text FROM pc_story_mission WHERE mission_id = 'arrival-5'`); n != "1" {
		t.Errorf("the player has %s rows on the talk, want 1", n)
	}
}
