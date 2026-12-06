package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInnBuildingMigration_Integration replays the LLM-1241 migration over a
// seeded Inn placement. The fixture migrates an EMPTY database, where neither
// the Blue House art nor the Inn placement exists, so without this the
// repoint, its guards and the down would ship untested.
func TestInnBuildingMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1241-inn-building_up.sql"), read("LLM-1241-inn-building_down.sql")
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
		innArt = "cc041321-f924-4204-ad41-0e6688cafb0e"
		oldArt = "f02d52a7-ac65-4db6-a52a-fec5cdd6385e"
		inn    = "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
		oldX   = 2277.73168945312
		oldY   = 603.4873046875
	)
	// Where the Inn stands, in which art, and where its visitors wait.
	type placed struct {
		asset  string
		x, y   float64
		lx, ly int
		state  string
	}
	read1 := func() placed {
		t.Helper()
		var p placed
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, x, y, loiter_offset_x, loiter_offset_y, current_state FROM village_object WHERE id = $1`, inn).
			Scan(&p.asset, &p.x, &p.y, &p.lx, &p.ly, &p.state); err != nil {
			t.Fatalf("read the Inn: %v", err)
		}
		return p
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// the Inn and the catalog's Inn rows exactly as they were.
	refused := func(sql, name, want string) {
		t.Helper()
		before, assets := read1(), count(`SELECT count(*) FROM asset WHERE id = $1`, innArt)
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := read1(); after != before {
			t.Errorf("%s: the refused run changed the Inn from %+v to %+v", name, before, after)
		}
		if n := count(`SELECT count(*) FROM asset WHERE id = $1`, innArt); n != assets {
			t.Errorf("%s: the refused run changed the Inn asset rows (%d -> %d)", name, assets, n)
		}
	}

	// The fixture ran the up on an empty database: the asset is there, with
	// nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, innArt); n != 2 {
		t.Fatalf("fresh database: %d Inn states, want default and lit", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, innArt); n != 0 {
		t.Fatalf("down left the Inn asset")
	}

	// The live world before LLM-1241: the Inn in the Blue House.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Blue House (Medium)', 'structure')`, oldArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, loiter_offset_x, loiter_offset_y, tags)
	      VALUES ($1, $2, $3, $4, 'default', -2, 1, '{lodging,business,hearth,mending,ward_horseshoe}')`, inn, oldX, oldY, oldArt)

	// Moved, or re-pinned, since the art was measured against the village: the
	// up refuses and changes nothing.
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, inn)
	refused(up, "up with the Inn moved", "not where it stood")
	exec(`UPDATE village_object SET x = $2, loiter_offset_x = -4 WHERE id = $1`, inn, oldX)
	refused(up, "up with the pin edited", "not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = -2 WHERE id = $1`, inn)

	want := placed{asset: innArt, x: 2288, y: 592, lx: -3, ly: 2, state: "default"}
	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := read1(); got != want {
			t.Errorf("pass %d: the Inn is %+v, want %+v", pass, got, want)
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, innArt); n != 2 {
			t.Errorf("pass %d: %d Inn state tags, want day-active and night-active", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1 AND s.state = 'lit'`, innArt); n != 1 {
			t.Errorf("pass %d: %d lights on the lit state, want 1", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id = $1 AND slot_name = 'debris'`, innArt); n != 1 {
			t.Errorf("pass %d: %d debris slots, want 1", pass, n)
		}
	}

	// Moved or re-pinned in the editor since the up: neither a rerun nor the
	// down overwrites the edit.
	exec(`UPDATE village_object SET y = 624 WHERE id = $1`, inn)
	refused(up, "rerun up with the Inn moved since", "not where this put it")
	refused(down, "down with the Inn moved since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET y = 592, loiter_offset_y = 3 WHERE id = $1`, inn)
	refused(down, "down with the pin edited since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET loiter_offset_y = 2 WHERE id = $1`, inn)

	// Down with a second placement in the Inn art refuses.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1241-4000-8000-000000000001', 0, 0, $1)`, innArt)
	refused(down, "down with a second Inn placement", "another placement stands in the Inn art")
	exec(`DELETE FROM village_object WHERE id = '11111111-1241-4000-8000-000000000001'`)

	// Down at night puts the Inn back where it stood, in the Blue House's one
	// state.
	exec(`UPDATE village_object SET current_state = 'lit' WHERE id = $1`, inn)
	run(down, "down")
	if got, w := read1(), (placed{asset: oldArt, x: oldX, y: oldY, lx: -2, ly: 1, state: "default"}); got != w {
		t.Errorf("down: the Inn is %+v, want %+v", got, w)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, innArt); n != 0 {
		t.Errorf("down left the Inn asset")
	}

	// An Inn placement standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, inn)
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), "other than the Blue House") {
		t.Errorf("up over an Inn in other art: err = %v, want the refusal", err)
	}
}
