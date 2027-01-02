package pg

import (
	"strings"
	"testing"
)

// LLM-1725: a rerun changes nothing; the down takes the chapter, the players' records of it, what
// they earned by it and their lots away, and "Signs" is the last chapter again; the up puts the
// chapter back.
func TestPlayerLotMigration_Integration(t *testing.T) {
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1725-player-lot_up.sql"), readMigrationsFile(t, "LLM-1725-player-lot_down.sql")
	who := column(t, f, `SELECT id::text FROM actor ORDER BY id LIMIT 1`)[0]
	execAll(t, f, `UPDATE actor SET standing = 170 WHERE id = '`+who+`'`)
	execAll(t, f, `INSERT INTO pc_story_mission (actor_id, mission_id, offered_at, finished_at, snapshot_gen)
	    VALUES ('`+who+`', 'signs-4', now(), now(), 1), ('`+who+`', 'ground-1', now(), now(), 1), ('`+who+`', 'ground-2', now(), NULL, 1)`)
	// A post with an owner, and another thing of the same owner.
	execAll(t, f, `INSERT INTO village_object (id, x, y, current_state, asset_id, owner_actor_id) VALUES
	    ('00000000-0000-4000-8000-0000000000ac', 0, 0, 'default', '4c983a73-be4c-5dc9-ac23-b03e01bebc5e', '`+who+`'),
	    ('00000000-0000-4000-8000-0000000000ad', 64, 0, 'default', '3cf313a8-2794-51c7-8751-f1a53273d8e0', '`+who+`')`)
	state := func() string {
		t.Helper()
		return column(t, f, `SELECT concat_ws(' ',
		    (SELECT coalesce(next_mission_id, '-') FROM story_mission WHERE id = 'signs-4'),
		    (SELECT count(*) FROM story_mission WHERE id LIKE 'ground-%'),
		    (SELECT count(*) FROM pc_story_mission WHERE mission_id LIKE 'ground-%'),
		    (SELECT count(*) FROM pc_story_mission WHERE mission_id = 'signs-4'),
		    (SELECT standing FROM actor WHERE id = '`+who+`'),
		    (SELECT string_agg(CASE WHEN owner_actor_id IS NULL THEN 'free' ELSE 'owned' END, ',' ORDER BY id)
		       FROM village_object WHERE id::text LIKE '00000000-0000-4000-8000-0000000000a%'))`)[0]
	}
	for _, step := range []struct{ what, sql, want string }{
		{"up again", up, "ground-1 2 2 1 170 owned,owned"},
		{"down", down, "- 0 0 1 160 free,owned"},
		{"down again", down, "- 0 0 1 160 free,owned"},
		{"up", up, "ground-1 2 0 1 160 free,owned"},
	} {
		execAll(t, f, step.sql)
		if got := state(); got != step.want {
			t.Errorf("%s: %s, want %s", step.what, got, step.want)
		}
	}
	for _, text := range column(t, f, `SELECT offer_text || done_text FROM story_mission WHERE id LIKE 'ground-%'`) {
		if strings.Contains(strings.NewReplacer("{constable}", "", "{village}", "").Replace(text), "{") {
			t.Errorf("a place that the engine does not fill: %s", text)
		}
	}
}
