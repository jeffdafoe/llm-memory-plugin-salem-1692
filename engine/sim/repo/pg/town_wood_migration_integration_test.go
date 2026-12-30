package pg

import (
	"strings"
	"testing"
)

// LLM-1580: the Meeting House becomes a hearth and gets the town's woodpile. The fixture
// has migrated an empty village, where only the column comes.
func TestTownWoodMigration_Integration(t *testing.T) {
	const (
		house = "019d9dd0-27db-728f-843a-5c9276b340d1"
		pile  = "15800000-0000-4000-8000-0000000000a1"
	)
	f := newFixture(t)
	up, down := readMigrationsFile(t, "LLM-1580-town-wood_up.sql"), readMigrationsFile(t, "LLM-1580-town-wood_down.sql")
	state := func() string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(t.Context(), `SELECT concat_ws('; ',
			(SELECT string_agg(o.id::text || ' ' || a.name || ' ' || o.current_state || ' ' || array_to_string(o.tags, ',') || ' ' || floor(o.x / 32) || ',' || floor(o.y / 32), '; ' ORDER BY o.id) FROM village_object o JOIN asset a ON a.id = o.asset_id),
			(SELECT string_agg(display_name || ' ' || current_x || ',' || current_y, '; ' ORDER BY display_name) FROM actor))`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := state(); strings.Contains(got, pile) {
		t.Fatalf("an empty village has %s", got)
	}
	execAll(t, f,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, tags, loiter_offset_x, loiter_offset_y, snapshot_gen, placed_by) VALUES ('`+house+`', 560, -1488, 'ff72e4d7-9e03-4405-81ab-1304fbd4549e', 'Meeting House', '{meeting-house}', 2, 2, 7, 'wendy')`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES ('019d0000-0000-7000-8000-000000001581', 'In the way', 'test-a', 22, -43), ('019d0000-0000-7000-8000-000000001582', 'Not in the way', 'test-b', 20, -43)`)
	before := state()
	execAll(t, f, up)
	want := house + " Meeting House default meeting-house,hearth 17,-47; " + pile + " Woodpile (Basket) empty town-wood 22,-42; In the way 22,-41; Not in the way 20,-43"
	if got := state(); got != want {
		t.Errorf("after the migration\n%s\nwant\n%s", got, want)
	}
	execAll(t, f, up)
	if got := state(); got != want {
		t.Errorf("after a rerun\n%s", got)
	}

	// The pile's numbers and a cart's are saved, and come back.
	execAll(t, f, `INSERT INTO world_state (id, phase) VALUES (1, 'day') ON CONFLICT DO NOTHING`)
	repo := NewEnvironmentRepo(f.Pool)
	env, phase, _, err := repo.Load(t.Context())
	if err != nil || env.TownWood != 0 {
		t.Fatalf("the town begins with %d bundles, %v", env.TownWood, err)
	}
	env.TownWood = 13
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
	if env, _, _, err = repo.Load(t.Context()); err != nil || env.TownWood != 13 {
		t.Errorf("13 bundles come back as %d, %v", env.TownWood, err)
	}

	execAll(t, f, down)
	if got := state(); got != strings.Replace(before, "22,-43", "22,-41", 1) {
		t.Errorf("after the down\n%s\nbefore it all\n%s", got, before)
	}
	// Something solid where the pile comes: nothing is put on top of it.
	execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) VALUES ('019d0000-0000-7000-8000-000000001583', 752, -1328, '2ff1789a-056e-59d0-ae42-dbb05de88544', '', 7, 'home')`)
	if _, err := f.Pool.Exec(t.Context(), up); err == nil || !strings.Contains(err.Error(), "stand where the town's woodpile comes") {
		t.Errorf("over another pile: %v", err)
	}
}
