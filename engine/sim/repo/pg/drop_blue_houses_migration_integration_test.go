package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDropBlueHousesMigration_Integration replays the LLM-1295 migration over
// the three Blue House assets as the live catalog had them. The fixture
// migrates an EMPTY database, where the Tiny Swords catalog does not exist, so
// without this the delete, its guards and the down would ship untested.
func TestDropBlueHousesMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1295-drop-blue-houses_up.sql"), read("LLM-1295-drop-blue-houses_down.sql")
	run := func(sql, name string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("run %s: %v", name, err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", strings.Join(strings.Fields(sql)[0:3], " "), err)
		}
	}
	const (
		medium = "f02d52a7-ac65-4db6-a52a-fec5cdd6385e"
		small  = "83afc7c9-b201-495a-b9fe-239bdcd5b817"
		tiny   = "320aa093-17d4-4ef6-92cd-388de49243cc"
	)
	// seed writes the three as the live catalog had them on 2026-12-11.
	seed := func() {
		t.Helper()
		run(`INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, created_at, pack_id, interior, fits_slot,
		                        source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
		                        footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
		                        visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
		     VALUES ('`+medium+`', 'Blue House (Medium)', 'structure', 'default', 0.5, 0.9, 'objects', '2026-04-15 23:58:10', 'tiny-swords', false, NULL,
		             'blue/House2.png', 'random_per_object', 0, true, false, 10, 4, 3, 6, 0, -2, -1, false, NULL, NULL, 1, false, 2),
		            ('`+small+`', 'Blue House (Small)', 'structure', 'default', 0.5, 0.9, 'objects', '2026-04-15 23:58:10', 'tiny-swords', false, NULL,
		             'blue/House1.png', 'random_per_object', 0, true, false, 10, 3, 3, 9, 0, 0, -1, false, NULL, NULL, 1, false, 2),
		            ('`+tiny+`', 'Blue House (Tiny)', 'structure', 'default', 0.5, 0.9, 'objects', '2026-04-15 23:58:10', 'tiny-swords', false, NULL,
		             'blue/House3.png', 'random_per_object', 0, true, false, 10, 3, 3, 8, 0, 0, -8, false, NULL, NULL, 1, false, 2);
		     INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, created_at, frame_count, frame_rate)
		     VALUES ('`+medium+`', 'default', '/tilesets/tiny-swords/buildings/blue/House2.png', 0, 0, 128, 192, '2026-04-15 23:58:10', 1, 0),
		            ('`+small+`', 'default', '/tilesets/tiny-swords/buildings/blue/House1.png', 0, 0, 128, 192, '2026-04-15 23:58:10', 1, 0),
		            ('`+tiny+`', 'default', '/tilesets/tiny-swords/buildings/blue/House3.png', 0, 0, 128, 192, '2026-04-15 23:58:10', 1, 0);
		     INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', -60, 0, '`+medium+`')`, "seed the live Blue Houses")
	}
	clear := func() {
		t.Helper()
		run(`DELETE FROM asset_slot WHERE asset_id IN ('`+medium+`', '`+small+`', '`+tiny+`');
		     DELETE FROM asset_state WHERE asset_id IN ('`+medium+`', '`+small+`', '`+tiny+`');
		     DELETE FROM asset WHERE id IN ('`+medium+`', '`+small+`', '`+tiny+`')`, "clear the Blue Houses")
	}
	recorded := func() bool {
		t.Helper()
		var ok bool
		if err := f.Pool.QueryRow(ctx, `SELECT to_regclass('llm1295_dropped_asset') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatalf("read the record table: %v", err)
		}
		return ok
	}
	// rows is every Blue House catalog row as text (state and slot ids left
	// out: a restore gets new ones, and nothing points at them).
	rows := func() string {
		t.Helper()
		var out string
		if err := f.Pool.QueryRow(ctx, `SELECT concat_ws(' | ',
			(SELECT string_agg(row(a.*)::text, ', ' ORDER BY a.name) FROM asset a WHERE a.id IN ($1, $2, $3)),
			(SELECT string_agg(row(s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.created_at, s.frame_count, s.frame_rate)::text, ', ' ORDER BY s.asset_id)
			   FROM asset_state s WHERE s.asset_id IN ($1, $2, $3)),
			(SELECT string_agg(row(sl.asset_id, sl.slot_name, sl.offset_x, sl.offset_y)::text, ', ') FROM asset_slot sl WHERE sl.asset_id IN ($1, $2, $3)))`,
			medium, small, tiny).Scan(&out); err != nil {
			t.Fatalf("read the Blue House rows: %v", err)
		}
		return out
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// every Blue House row, and the record, exactly as they were.
	refused := func(sql, name, want string) {
		t.Helper()
		before, rec := rows(), recorded()
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := rows(); after != before {
			t.Errorf("%s: the refused run changed the rows:\n got %s\nwant %s", name, after, before)
		}
		if recorded() != rec {
			t.Errorf("%s: the refused run changed the record table", name)
		}
	}

	// A fresh database has no Blue Houses: the fixture's up dropped nothing
	// and recorded nothing, so the down restores nothing.
	if r := rows(); r != "" {
		t.Fatalf("fresh database has Blue House rows: %s", r)
	}
	if recorded() {
		t.Fatalf("the up recorded a drop on a fresh database")
	}
	// With the Tiny Swords pack present, so only the record (and not a
	// missing pack) keeps the down from restoring.
	exec(`INSERT INTO tileset_pack (id, name) VALUES ('tiny-swords', 'Tiny Swords') ON CONFLICT (id) DO NOTHING`)
	run(up, "up again on a fresh database")
	run(down, "down on a fresh database")
	if r := rows(); r != "" {
		t.Errorf("the down restored Blue Houses the up never dropped: %s", r)
	}
	if recorded() {
		t.Errorf("the record table exists after a down on a fresh database")
	}

	// With none of the assets, a stray state or slot of one is refused, not
	// deleted unseen.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'default', '/tilesets/tiny-swords/buildings/blue/House1.png', 0, 0, 128, 192, 1, 0)`, small)
	refused(up, "up with a state and no asset", "a state or slot of a Blue House with no asset row")
	exec(`DELETE FROM asset_state WHERE asset_id = $1`, small)
	exec(`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', -60, 0, $1)`, medium)
	refused(up, "up with a slot and no asset", "a state or slot of a Blue House with no asset row")
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, medium)

	// The live catalog, and everything the down could not put back, or
	// something still using them: the up refuses and deletes nothing.
	seed()
	live := rows()
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1295-4000-8000-000000000001', 0, 0, $1)`, small)
	refused(up, "up with a placement", "placement(s) of a Blue House this drops")
	exec(`DELETE FROM village_object WHERE id = '11111111-1295-4000-8000-000000000001'`)
	exec(`INSERT INTO asset_refresh_default (asset_id, amount, gather_item) VALUES ($1, 0, 'water')`, tiny)
	refused(up, "up with a refresh default", "refresh default(s) on a Blue House this drops")
	exec(`DELETE FROM asset_refresh_default WHERE asset_id = $1`, tiny)
	exec(`UPDATE asset SET footprint_top = 7 WHERE id = $1`, tiny)
	refused(up, "up with an asset row edited", "asset row(s) the down could not restore")
	exec(`UPDATE asset SET footprint_top = 8 WHERE id = $1`, tiny)
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'lit', '/tilesets/tiny-swords/buildings/blue/House2.png', 0, 0, 128, 192, 1, 0)`, medium)
	refused(up, "up with a second state", "state the down could not restore")
	exec(`DELETE FROM asset_state WHERE asset_id = $1 AND state = 'lit'`, medium)
	exec(`INSERT INTO asset_state_tag (state_id, tag) SELECT id, 'day-active' FROM asset_state WHERE asset_id = $1`, small)
	refused(up, "up with a state tag", "state the down could not restore")
	exec(`DELETE FROM asset_state_tag WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id = $1)`, small)
	exec(`DELETE FROM asset_state WHERE asset_id = $1`, tiny)
	refused(up, "up with one state missing", "state the down could not restore")
	exec(`DELETE FROM asset_state WHERE asset_id IN ($1, $2)`, medium, small)
	refused(up, "up with every state missing", "state the down could not restore")
	clear()
	seed()
	exec(`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 10, 10, $1)`, small)
	refused(up, "up with a second slot", "slots the down could not restore")
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, small)
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, medium)
	refused(up, "up with the debris slot missing", "slots the down could not restore")
	exec(`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', -60, 0, $1)`, medium)
	exec(`DELETE FROM asset_state WHERE asset_id = $1`, tiny)
	exec(`DELETE FROM asset WHERE id = $1`, tiny)
	refused(up, "up with one Blue House already gone", "only 2 of the three Blue Houses are here")
	clear()
	seed()
	if got := rows(); got != live {
		t.Fatalf("the reseed differs:\n got %s\nwant %s", got, live)
	}

	// The up drops all three with their states and slot and records them; a
	// rerun drops nothing more and keeps the record.
	for pass := 1; pass <= 2; pass++ {
		run(up, "up")
		if got := rows(); got != "" {
			t.Errorf("pass %d: Blue House rows left: %s", pass, got)
		}
		if !recorded() {
			t.Errorf("pass %d: the up did not record what it dropped", pass)
		}
	}

	// A Blue House row back since (made in the editor, say): the down refuses
	// rather than collide.
	exec(`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 1, 1, $1)`, tiny)
	refused(down, "down with a slot back already", "is back already; it would collide")
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, tiny)

	// The down puts back exactly the live rows and drops the record; a
	// second down does nothing.
	run(down, "down")
	if got := rows(); got != live {
		t.Errorf("the down restored other rows:\n got %s\nwant %s", got, live)
	}
	if recorded() {
		t.Errorf("the down left the record table")
	}
	run(down, "down again")
	if got := rows(); got != live {
		t.Errorf("a second down changed the rows:\n got %s\nwant %s", got, live)
	}

	// And the up runs again over what the down put back.
	run(up, "up over the restored rows")
	if got := rows(); got != "" {
		t.Errorf("the up over the restored rows left %s", got)
	}
}
