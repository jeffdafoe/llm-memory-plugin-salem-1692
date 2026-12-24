package pg

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestDropTinySwordsStructuresMigration_Integration replays the LLM-1299
// migration over the five Tiny Swords structure assets as the live catalog had
// them. The fixture migrates an EMPTY database, where the Tiny Swords catalog
// does not exist, so without this the delete, its guards and the down would
// ship untested.
//
// The seed is the up's own pinned snapshots, written into the down's record
// table and restored by the down: the down checks every restored asset
// against its snapshot, and the up then has to accept them, so the two agree
// with each other; spot checks against values read off the live catalog guard
// against both being wrong the same way.
func TestDropTinySwordsStructuresMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1299-drop-tiny-swords-structures_up.sql"), read("LLM-1299-drop-tiny-swords-structures_down.sql")
	snapshots := regexp.MustCompile(`\('([0-9a-f-]{36})', '(\{.*\})'::jsonb\)`).FindAllStringSubmatch(up, -1)
	if len(snapshots) != 5 {
		t.Fatalf("the up pins %d snapshots, want 5", len(snapshots))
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
	const (
		redMedium  = "300136f5-9cee-4379-84f6-be10c0d1a6ab"
		redSmall   = "b24c6666-0830-481d-b502-be827f0c36c2"
		redTiny    = "ab251803-5fda-41da-b7fc-8c16cb2d83ce"
		black      = "b967fd3a-05ca-46e1-a84b-ea8226b72b6b"
		yellow     = "50d047fe-6e0e-4969-85a1-ea8158a3f2d8"
		targetsSQL = `('` + redMedium + `', '` + redSmall + `', '` + redTiny + `', '` + black + `', '` + yellow + `')`
	)
	recorded := func() bool {
		t.Helper()
		var ok bool
		if err := f.Pool.QueryRow(ctx, `SELECT to_regclass('llm1299_dropped_asset') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatalf("read the record table: %v", err)
		}
		return ok
	}
	// rows is every row of the five as text (state and slot ids left out: a
	// restore gets new ones, and nothing points at them).
	rows := func() string {
		t.Helper()
		var out string
		if err := f.Pool.QueryRow(ctx, `SELECT concat_ws(' | ',
			(SELECT string_agg(row(a.*)::text, ', ' ORDER BY a.name) FROM asset a WHERE a.id IN `+targetsSQL+`),
			(SELECT string_agg(row(s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.created_at, s.frame_count, s.frame_rate)::text, ', ' ORDER BY s.asset_id, s.state)
			   FROM asset_state s WHERE s.asset_id IN `+targetsSQL+`),
			(SELECT string_agg(row(s.asset_id, s.state, t.tag)::text, ', ' ORDER BY s.asset_id, s.state, t.tag)
			   FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id IN `+targetsSQL+`),
			(SELECT string_agg(row(s.asset_id, s.state, l.color, l.radius, l.energy, l.offset_x, l.offset_y, l.flicker_amplitude, l.flicker_period_ms, l.pair_offset_x)::text, ', ' ORDER BY s.asset_id)
			   FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id IN `+targetsSQL+`),
			(SELECT string_agg(row(sl.asset_id, sl.slot_name, sl.offset_x, sl.offset_y)::text, ', ' ORDER BY sl.asset_id) FROM asset_slot sl WHERE sl.asset_id IN `+targetsSQL+`))`).Scan(&out); err != nil {
			t.Fatalf("read the rows: %v", err)
		}
		return out
	}
	// seed restores the five from the up's pinned snapshots, through the down.
	seed := func() {
		t.Helper()
		run(`CREATE TABLE llm1299_dropped_asset (asset_id uuid PRIMARY KEY, snapshot jsonb NOT NULL)`, "make the record")
		for _, m := range snapshots {
			exec(`INSERT INTO llm1299_dropped_asset VALUES ($1, $2::jsonb)`, m[1], m[2])
		}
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

	// A fresh database: nothing to drop, nothing recorded, nothing restored,
	// with the Tiny Swords pack present.
	exec(`INSERT INTO tileset_pack (id, name) VALUES ('tiny-swords', 'Tiny Swords') ON CONFLICT (id) DO NOTHING`)
	if r := rows(); r != "" {
		t.Fatalf("fresh database has rows of the five: %s", r)
	}
	if recorded() {
		t.Fatalf("the up recorded a drop on a fresh database")
	}
	run(up, "up again on a fresh database")
	run(down, "down on a fresh database")
	if r := rows(); r != "" || recorded() {
		t.Errorf("the down on a fresh database restored %q (record left: %v)", r, recorded())
	}

	// With none of the assets, a stray state or slot of one is refused.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'default', 'x', 0, 0, 1, 1, 1, 0)`, yellow)
	refused(up, "up with a state and no asset", "a state or slot of an asset this drops, with no asset row")
	exec(`DELETE FROM asset_state WHERE asset_id = $1`, yellow)
	exec(`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 0, 0, $1)`, redSmall)
	refused(up, "up with a slot and no asset", "a state or slot of an asset this drops, with no asset row")
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, redSmall)

	// The live catalog, from the pinned snapshots.
	seed()
	if recorded() {
		t.Fatalf("the seeding down left the record table")
	}
	live := rows()
	// Spot checks against the live catalog, read on 2026-12-11.
	for _, c := range []struct {
		what string
		sql  string
		want int
	}{
		{"five assets", `SELECT count(*) FROM asset WHERE id IN ` + targetsSQL, 5},
		{"six states (the Black House has default and lit)", `SELECT count(*) FROM asset_state WHERE asset_id IN ` + targetsSQL, 6},
		{"the Black House's day and night tags", `SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
			WHERE s.asset_id = '` + black + `' AND ((s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active')))`, 2},
		{"the Black House's lit light", `SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
			WHERE s.asset_id = '` + black + `' AND s.state = 'lit' AND l.radius = 160 AND l.offset_y = -64 AND l.color = '#FFB872'`, 1},
		{"three slots", `SELECT count(*) FROM asset_slot WHERE asset_id IN ` + targetsSQL, 3},
		{"the Red House (Small)'s debris slot", `SELECT count(*) FROM asset_slot WHERE asset_id = '` + redSmall + `' AND slot_name = 'debris' AND offset_x = 0 AND offset_y = 0`, 1},
		{"the Red House (Tiny)'s back door", `SELECT count(*) FROM asset WHERE id = '` + redTiny + `' AND door_offset_x = 0 AND door_offset_y = -8 AND footprint_top = 8`, 1},
		{"the Yellow Tower's one state", `SELECT count(*) FROM asset_state WHERE asset_id = '` + yellow + `'`, 1},
	} {
		if n := count(c.sql); n != c.want {
			t.Errorf("seeded %s: %d, want %d", c.what, n, c.want)
		}
	}

	// Anything the down could not put back, or something still using them:
	// the up refuses and changes nothing.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1299-4000-8000-000000000001', 0, 0, $1)`, black)
	refused(up, "up with a placement", "placement(s) of an asset this drops")
	exec(`DELETE FROM village_object WHERE id = '11111111-1299-4000-8000-000000000001'`)
	exec(`INSERT INTO asset_refresh_default (asset_id, amount, gather_item) VALUES ($1, 0, 'water')`, yellow)
	refused(up, "up with a refresh default", "refresh default(s) on an asset this drops")
	exec(`DELETE FROM asset_refresh_default WHERE asset_id = $1`, yellow)
	for _, c := range []struct{ name, change, undo string }{
		{"an asset row edited", `UPDATE asset SET footprint_top = 7 WHERE id = '` + redTiny + `'`, `UPDATE asset SET footprint_top = 8 WHERE id = '` + redTiny + `'`},
		{"a state missing", `DELETE FROM asset_state WHERE asset_id = '` + redMedium + `'`,
			`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, created_at, frame_count, frame_rate)
			 VALUES ('` + redMedium + `', 'default', '/tilesets/tiny-swords/buildings/red/House2.png', 0, 0, 128, 192, '2026-04-17 15:02:10', 1, 0)`},
		{"a second state", `INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
			 VALUES ('` + yellow + `', 'lit', 'x', 0, 0, 1, 1, 1, 0)`, `DELETE FROM asset_state WHERE asset_id = '` + yellow + `' AND state = 'lit'`},
		{"a tag added", `INSERT INTO asset_state_tag (state_id, tag) SELECT id, 'day-active' FROM asset_state WHERE asset_id = '` + redSmall + `'`,
			`DELETE FROM asset_state_tag WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id = '` + redSmall + `')`},
		{"the light changed", `UPDATE asset_state_light SET radius = 150 WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id = '` + black + `')`,
			`UPDATE asset_state_light SET radius = 160 WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id = '` + black + `')`},
		{"a slot missing", `DELETE FROM asset_slot WHERE asset_id = '` + redSmall + `'`,
			`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 0, 0, '` + redSmall + `')`},
	} {
		exec(c.change)
		refused(up, "up with "+c.name, "asset(s) whose rows differ from what the down would restore")
		exec(c.undo)
	}
	if got := rows(); got != live {
		t.Fatalf("the undone edits left other rows:\n got %s\nwant %s", got, live)
	}
	exec(`DELETE FROM asset_state WHERE asset_id = $1`, yellow)
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, yellow)
	exec(`DELETE FROM asset WHERE id = $1`, yellow)
	refused(up, "up with one asset already gone", "only 4 of the five assets are here")
	// Put the five back as pinned: clear them, then seed again.
	run(`DELETE FROM asset_state_tag WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN `+targetsSQL+`);
	     DELETE FROM asset_state_light WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN `+targetsSQL+`);
	     DELETE FROM asset_slot WHERE asset_id IN `+targetsSQL+`;
	     DELETE FROM asset_state WHERE asset_id IN `+targetsSQL+`;
	     DELETE FROM asset WHERE id IN `+targetsSQL, "clear the five")
	seed()
	if got := rows(); got != live {
		t.Fatalf("the reseed differs:\n got %s\nwant %s", got, live)
	}

	// The up drops all five with every child row and records them; a rerun
	// drops nothing more and keeps the record.
	for pass := 1; pass <= 2; pass++ {
		run(up, "up")
		if got := rows(); got != "" {
			t.Errorf("pass %d: rows left: %s", pass, got)
		}
		if n := count(`SELECT count(*) FROM asset_state_tag t WHERE NOT EXISTS (SELECT 1 FROM asset_state s WHERE s.id = t.state_id)`); n != 0 {
			t.Errorf("pass %d: %d orphan tag(s) left", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_state_light l WHERE NOT EXISTS (SELECT 1 FROM asset_state s WHERE s.id = l.state_id)`); n != 0 {
			t.Errorf("pass %d: %d orphan light(s) left", pass, n)
		}
		if !recorded() {
			t.Errorf("pass %d: the up did not record what it dropped", pass)
		}
	}

	// A row back since: the down refuses rather than collide.
	exec(`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 1, 1, $1)`, yellow)
	refused(down, "down with a slot back already", "is back already; it would collide")
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, yellow)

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
