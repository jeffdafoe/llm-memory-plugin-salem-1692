package pg

import (
	"strings"
	"testing"
)

// LLM-1716: a rerun changes nothing, the down takes the chapter, the players' records of it and
// the letters on the posts away and leads "Arrival" to "Signs" again, and the up puts it back.
func TestUsefulHandsMigration_Integration(t *testing.T) {
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1716-useful-hands_up.sql"), readMigrationsFile(t, "LLM-1716-useful-hands_down.sql")
	// Downs run newest first: the trigger kinds of LLM-1725 do not pass the CHECK of this one.
	execAll(t, f, readMigrationsFile(t, "LLM-1725-player-lot_down.sql"))
	state := func() string {
		t.Helper()
		return column(t, f, `SELECT concat_ws(' ',
		    (SELECT string_agg(DISTINCT next_mission_id, ',') FROM story_mission WHERE chapter = 'Arrival'),
		    (SELECT count(*) FROM story_mission WHERE chapter = 'Useful Hands'),
		    (SELECT count(*) FROM pc_story_mission WHERE mission_id LIKE 'useful-%'),
		    (SELECT count(*) FROM pc_story_mission WHERE mission_id LIKE 'arrival-%'),
		    (SELECT string_agg(tags::text, ';' ORDER BY id) FROM village_object WHERE asset_id = '4c983a73-be4c-5dc9-ac23-b03e01bebc5e' AND cardinality(tags) > 0))`)[0]
	}
	execAll(t, f, `INSERT INTO pc_story_mission (actor_id, mission_id, offered_at, snapshot_gen) VALUES ('pc', 'arrival-5', now(), 1), ('pc', 'useful-5', now(), 1)`)
	execAll(t, f, `INSERT INTO village_object (id, x, y, current_state, asset_id, tags) VALUES ('00000000-0000-4000-8000-0000000000ab', 0, 0, 'default', '4c983a73-be4c-5dc9-ac23-b03e01bebc5e', '{kept,lot-mark:J:pc,lot-mark:W:other}')`)
	// A player with two beats done and 70 Standing.
	who := column(t, f, `SELECT id::text FROM actor ORDER BY id LIMIT 1`)[0]
	execAll(t, f, `UPDATE actor SET standing = 70 WHERE id = '`+who+`'`)
	execAll(t, f, `INSERT INTO pc_story_mission (actor_id, mission_id, offered_at, finished_at, snapshot_gen)
	    VALUES ('`+who+`', 'useful-1', now(), now(), 1), ('`+who+`', 'useful-2', now(), now(), 1), ('`+who+`', 'useful-3', now(), NULL, 1)`)
	for _, step := range []struct{ what, sql, want string }{
		{"up again", up, "useful-1 5 4 1 {kept,lot-mark:J:pc,lot-mark:W:other}"},
		{"down", down, "signs-1 0 0 1 {kept}"},
		{"down again", down, "signs-1 0 0 1 {kept}"},
		{"up", up, "useful-1 5 0 1 {kept}"},
	} {
		execAll(t, f, step.sql)
		if got := state(); got != step.want {
			t.Errorf("%s: %s, want %s", step.what, got, step.want)
		}
	}
	if got := column(t, f, `SELECT standing::text FROM actor WHERE id = '`+who+`'`)[0]; got != "50" {
		t.Errorf("after the down the player has %s Standing, want 50", got)
	}
	for _, text := range column(t, f, `SELECT offer_text || done_text FROM story_mission WHERE chapter = 'Useful Hands'`) {
		if strings.Contains(strings.NewReplacer("{broken}", "", "{hut_owner}", "").Replace(text), "{") {
			t.Errorf("a place that the engine does not fill: %s", text)
		}
	}
}
