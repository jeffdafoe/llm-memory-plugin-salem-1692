package pg

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestDropRedMonasteryMigration_Integration replays the LLM-1309 migration
// over the Red Monastery asset as the live catalog had it. The fixture
// migrates an EMPTY database, where the Tiny Swords catalog does not exist, so
// without this the delete, its guards and the down would ship untested.
//
// As LLM-1299's test: the seed is the up's own pinned snapshot, written into
// the down's record table and restored by the down, which checks the restored
// asset against it, and the up then has to accept it, so the two agree; spot
// checks against values read off the live catalog guard against both being
// wrong the same way.
func TestDropRedMonasteryMigration_Integration(t *testing.T) {
	f := newFixture(t)
	// The files here compare whole asset rows with a record from before LLM-1572 added a
	// column. A rollback to them has run its down first.
	execAll(t, f, readMigrationsFile(t, "LLM-1572-category-group_down.sql"))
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
	up, down := read("LLM-1309-drop-red-monastery_up.sql"), read("LLM-1309-drop-red-monastery_down.sql")
	snapshots := regexp.MustCompile(`\('([0-9a-f-]{36})', '(\{.*\})'::jsonb\)`).FindAllStringSubmatch(up, -1)
	if len(snapshots) != 1 {
		t.Fatalf("the up pins %d snapshots, want 1", len(snapshots))
	}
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
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := f.Pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	const monastery = "389b2ebe-9430-4691-9b85-3e64898f19cb"
	recorded := func() bool {
		t.Helper()
		var ok bool
		if err := f.Pool.QueryRow(ctx, `SELECT to_regclass('llm1309_dropped_asset') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatalf("read the record table: %v", err)
		}
		return ok
	}
	// rows is every row of the asset as text (state and slot ids left out: a
	// restore gets new ones, and nothing points at them).
	rows := func() string {
		t.Helper()
		var out string
		if err := f.Pool.QueryRow(ctx, `SELECT concat_ws(' | ',
			(SELECT row(a.*)::text FROM asset a WHERE a.id = $1),
			(SELECT string_agg(row(s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.created_at, s.frame_count, s.frame_rate)::text, ', ' ORDER BY s.state)
			   FROM asset_state s WHERE s.asset_id = $1),
			(SELECT string_agg(row(s.state, t.tag)::text, ', ' ORDER BY s.state, t.tag)
			   FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = $1),
			(SELECT string_agg(row(s.state, l.color, l.radius)::text, ', ') FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1),
			(SELECT string_agg(row(sl.slot_name, sl.offset_x, sl.offset_y)::text, ', ') FROM asset_slot sl WHERE sl.asset_id = $1))`, monastery).Scan(&out); err != nil {
			t.Fatalf("read the rows: %v", err)
		}
		return out
	}
	// seed restores the asset from the up's pinned snapshot, through the down.
	seed := func() {
		t.Helper()
		run(`CREATE TABLE llm1309_dropped_asset (asset_id uuid PRIMARY KEY, snapshot jsonb NOT NULL)`, "make the record")
		exec(`INSERT INTO llm1309_dropped_asset VALUES ($1, $2::jsonb)`, snapshots[0][1], snapshots[0][2])
		run(down, "seed through the down")
	}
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

	// A fresh database: nothing to drop, nothing recorded, nothing restored.
	exec(`INSERT INTO tileset_pack (id, name) VALUES ('tiny-swords', 'Tiny Swords') ON CONFLICT (id) DO NOTHING`)
	if r := rows(); r != "" {
		t.Fatalf("fresh database has the asset's rows: %s", r)
	}
	if recorded() {
		t.Fatalf("the up recorded a drop on a fresh database")
	}
	run(up, "up again on a fresh database")
	run(down, "down on a fresh database")
	if r := rows(); r != "" || recorded() {
		t.Errorf("the down on a fresh database restored %q (record left: %v)", r, recorded())
	}

	// With no asset row, a stray state or slot of it is refused.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'default', 'x', 0, 0, 1, 1, 1, 0)`, monastery)
	refused(up, "up with a state and no asset", "a state or slot of an asset this drops, with no asset row")
	exec(`DELETE FROM asset_state WHERE asset_id = $1`, monastery)
	exec(`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 0, 0, $1)`, monastery)
	refused(up, "up with a slot and no asset", "a state or slot of an asset this drops, with no asset row")
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, monastery)

	// The live catalog, from the pinned snapshot.
	seed()
	if recorded() {
		t.Fatalf("the seeding down left the record table")
	}
	live := rows()
	// Spot checks against the live catalog, read on 2026-12-12.
	for _, c := range []struct {
		what string
		sql  string
		want int
	}{
		{"the asset, its sprite and footprint", `SELECT count(*) FROM asset WHERE id = '` + monastery + `' AND name = 'Red Monastery'
			AND source_file = 'red/Monastery.png' AND render_scale = 2 AND footprint_left = 4 AND footprint_right = 4
			AND footprint_top = 8 AND footprint_bottom = 1 AND visible_when_inside = false`, 1},
		{"its one state, the whole sheet", `SELECT count(*) FROM asset_state WHERE asset_id = '` + monastery + `' AND state = 'default'
			AND sheet = '/tilesets/tiny-swords/buildings/red/Monastery.png' AND src_w = 192 AND src_h = 320`, 1},
		{"no other state", `SELECT count(*) FROM asset_state WHERE asset_id = '` + monastery + `'`, 1},
		{"no tags", `SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = '` + monastery + `'`, 0},
		{"no slots", `SELECT count(*) FROM asset_slot WHERE asset_id = '` + monastery + `'`, 0},
	} {
		if n := count(c.sql); n != c.want {
			t.Errorf("seeded %s: %d, want %d", c.what, n, c.want)
		}
	}

	// Anything the down could not put back, or something still using it: the
	// up refuses and changes nothing.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1309-4000-8000-000000000001', 0, 0, $1)`, monastery)
	refused(up, "up with a placement", "placement(s) of an asset this drops")
	exec(`DELETE FROM village_object WHERE id = '11111111-1309-4000-8000-000000000001'`)
	exec(`INSERT INTO asset_refresh_default (asset_id, amount, gather_item) VALUES ($1, 0, 'water')`, monastery)
	refused(up, "up with a refresh default", "refresh default(s) on an asset this drops")
	exec(`DELETE FROM asset_refresh_default WHERE asset_id = $1`, monastery)
	for _, c := range []struct{ name, change, undo string }{
		{"the asset row edited", `UPDATE asset SET footprint_top = 7 WHERE id = '` + monastery + `'`, `UPDATE asset SET footprint_top = 8 WHERE id = '` + monastery + `'`},
		{"the state missing", `DELETE FROM asset_state WHERE asset_id = '` + monastery + `'`,
			`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, created_at, frame_count, frame_rate)
			 VALUES ('` + monastery + `', 'default', '/tilesets/tiny-swords/buildings/red/Monastery.png', 0, 0, 192, 320, '2026-04-17 15:02:10', 1, 0)`},
		{"a second state", `INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
			 VALUES ('` + monastery + `', 'lit', 'x', 0, 0, 1, 1, 1, 0)`, `DELETE FROM asset_state WHERE asset_id = '` + monastery + `' AND state = 'lit'`},
		{"a tag added", `INSERT INTO asset_state_tag (state_id, tag) SELECT id, 'day-active' FROM asset_state WHERE asset_id = '` + monastery + `'`,
			`DELETE FROM asset_state_tag WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id = '` + monastery + `')`},
		{"a slot added", `INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 0, 0, '` + monastery + `')`,
			`DELETE FROM asset_slot WHERE asset_id = '` + monastery + `'`},
	} {
		exec(c.change)
		refused(up, "up with "+c.name, "asset(s) whose rows differ from what the down would restore")
		exec(c.undo)
	}
	if got := rows(); got != live {
		t.Fatalf("the undone edits left other rows:\n got %s\nwant %s", got, live)
	}

	// The up drops the asset with its state and records it; a rerun drops
	// nothing more and keeps the record.
	for pass := 1; pass <= 2; pass++ {
		run(up, "up")
		if got := rows(); got != "" {
			t.Errorf("pass %d: rows left: %s", pass, got)
		}
		if !recorded() {
			t.Errorf("pass %d: the up did not record what it dropped", pass)
		}
	}

	// A row back since: the down refuses rather than collide.
	exec(`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 1, 1, $1)`, monastery)
	refused(down, "down with a slot back already", "is back already; it would collide")
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, monastery)

	// The down puts back exactly the live rows and drops the record; a second
	// down does nothing; the up runs again over what it put back.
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
	run(up, "up over the restored rows")
	if got := rows(); got != "" {
		t.Errorf("the up over the restored rows left %s", got)
	}
}
