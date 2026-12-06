package pg

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWorkshopBuildingMigration_Integration replays the LLM-1246 migration
// over a seeded Workshop placement and the crate beside it. The fixture
// migrates an EMPTY database, where neither the Red House (Small) art, the
// Workshop placement nor the crate exists, so without this the repoint, the
// crate's move, their guards and the down would ship untested.
func TestWorkshopBuildingMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1246-workshop-building_up.sql"), read("LLM-1246-workshop-building_down.sql")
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
		shopArt = "6d5f8a2a-e5e8-4bb8-a867-40d96b2435ca"
		oldArt  = "b24c6666-0830-481d-b502-be827f0c36c2"
		shop    = "019e0e3c-56fb-71a2-96b3-0f0740b6077b"
		crate   = "696d289a-9426-48c0-bca1-34a0f356ace9"
		oldX    = 2605.25244140625
		oldY    = 502.080535888672
	)
	// Where the Workshop stands, in which art, where its visitors wait (the
	// old placement had no pin: -99 stands for none), and where the crate is.
	type placed struct {
		asset          string
		x, y           float64
		lx, ly         int
		state          string
		crateX, crateY float64
	}
	read1 := func() placed {
		t.Helper()
		var p placed
		var lx, ly sql.NullInt32
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, x, y, loiter_offset_x, loiter_offset_y, current_state FROM village_object WHERE id = $1`, shop).
			Scan(&p.asset, &p.x, &p.y, &lx, &ly, &p.state); err != nil {
			t.Fatalf("read the Workshop: %v", err)
		}
		p.lx, p.ly = -99, -99
		if lx.Valid {
			p.lx = int(lx.Int32)
		}
		if ly.Valid {
			p.ly = int(ly.Int32)
		}
		if err := f.Pool.QueryRow(ctx, `SELECT x, y FROM village_object WHERE id = $1`, crate).Scan(&p.crateX, &p.crateY); err != nil {
			t.Fatalf("read the crate: %v", err)
		}
		return p
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// the Workshop, the crate and the catalog's Workshop rows exactly as they
	// were.
	refused := func(sql, name, want string) {
		t.Helper()
		before, assets := read1(), count(`SELECT count(*) FROM asset WHERE id = $1`, shopArt)
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := read1(); after != before {
			t.Errorf("%s: the refused run changed the Workshop from %+v to %+v", name, before, after)
		}
		if n := count(`SELECT count(*) FROM asset WHERE id = $1`, shopArt); n != assets {
			t.Errorf("%s: the refused run changed the Workshop asset rows (%d -> %d)", name, assets, n)
		}
	}

	// The fixture ran the up on an empty database: the asset is there, with
	// nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, shopArt); n != 2 {
		t.Fatalf("fresh database: %d Workshop states, want default and lit", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, shopArt); n != 0 {
		t.Fatalf("down left the Workshop asset")
	}

	// A database with the crate but no Workshop: neither the up nor the down
	// touches the crate, wherever it stands.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Red House (Small)', 'structure')`, oldArt)
	crateAt := func() [2]float64 {
		t.Helper()
		var p [2]float64
		if err := f.Pool.QueryRow(ctx, `SELECT x, y FROM village_object WHERE id = $1`, crate).Scan(&p[0], &p[1]); err != nil {
			t.Fatalf("read the crate: %v", err)
		}
		return p
	}
	for _, at := range [][2]float64{{2701, 502}, {2768, 512}, {2650, 540}} {
		exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ($1, $2, $3, $4)`, crate, at[0], at[1], oldArt)
		run(up, "up with only the crate")
		if got := crateAt(); got != at {
			t.Errorf("no Workshop, crate at %v: the up moved it to %v", at, got)
		}
		run(down, "down with only the crate")
		if got := crateAt(); got != at {
			t.Errorf("no Workshop, crate at %v: the down moved it to %v", at, got)
		}
		exec(`DELETE FROM village_object WHERE id = $1`, crate)
	}

	// The Workshop with the crate already standing where the up puts it: the
	// up leaves the crate there, and the down, by its stated contract, puts
	// it at its old place on the map with the Workshop's revert.
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, tags)
	      VALUES ($1, $2, $3, $4, 'default', '{business,wright}')`, shop, oldX, oldY, oldArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ($1, 2768, 512, $2)`, crate, oldArt)
	run(up, "up with the crate already moved")
	if got := crateAt(); got != [2]float64{2768, 512} {
		t.Errorf("crate already where the up puts it: the up moved it to %v", got)
	}
	run(down, "down after the crate was already moved")
	if got := crateAt(); got != [2]float64{2701, 502} {
		t.Errorf("the down left the crate at %v, want its old place (2701, 502)", got)
	}

	// The live world before LLM-1246, as the down just left it: the Workshop
	// in the Red House (Small), with no pin, and the crate where the lean-to
	// now goes.
	if got := read1(); got != (placed{asset: oldArt, x: oldX, y: oldY, lx: -99, ly: -99, state: "default", crateX: 2701, crateY: 502}) {
		t.Fatalf("the world before LLM-1246: %+v", got)
	}

	// Moved, or pinned, since the art was measured against the village: the
	// up refuses and changes nothing.
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, shop)
	refused(up, "up with the Workshop moved", "not where it stood")
	exec(`UPDATE village_object SET x = $2, loiter_offset_x = -2, loiter_offset_y = 1 WHERE id = $1`, shop, oldX)
	refused(up, "up with a pin set", "not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = NULL, loiter_offset_y = NULL WHERE id = $1`, shop)
	// The crate moved since: the up refuses rather than move it from a place
	// nobody checked.
	exec(`UPDATE village_object SET y = 540 WHERE id = $1`, crate)
	refused(up, "up with the crate moved", "neither where it stood nor where this put it")
	exec(`UPDATE village_object SET y = 502 WHERE id = $1`, crate)

	want := placed{asset: shopArt, x: 2608, y: 496, lx: -3, ly: 2, state: "default", crateX: 2768, crateY: 512}
	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := read1(); got != want {
			t.Errorf("pass %d: the Workshop is %+v, want %+v", pass, got, want)
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, shopArt); n != 2 {
			t.Errorf("pass %d: %d Workshop state tags, want day-active and night-active", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1 AND s.state = 'lit'`, shopArt); n != 1 {
			t.Errorf("pass %d: %d lights on the lit state, want 1", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id = $1 AND slot_name = 'debris'`, shopArt); n != 1 {
			t.Errorf("pass %d: %d debris slots, want 1", pass, n)
		}
	}
	// The homes still standing in the Red House (Small) keep it.
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, oldArt); n != 1 {
		t.Errorf("the up removed the Red House (Small) asset")
	}

	// Moved or re-pinned in the editor since the up: neither a rerun nor the
	// down overwrites the edit.
	exec(`UPDATE village_object SET y = 528 WHERE id = $1`, shop)
	refused(up, "rerun up with the Workshop moved since", "not where this put it")
	refused(down, "down with the Workshop moved since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET y = 496, loiter_offset_y = 3 WHERE id = $1`, shop)
	refused(down, "down with the pin edited since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET loiter_offset_y = 2 WHERE id = $1`, shop)

	// Down with a second placement in the Workshop art refuses.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1246-4000-8000-000000000001', 0, 0, $1)`, shopArt)
	refused(down, "down with a second Workshop placement", "another placement stands in the Workshop art")
	exec(`DELETE FROM village_object WHERE id = '11111111-1246-4000-8000-000000000001'`)

	// Down at night puts the Workshop back where it stood, in the Red
	// House's one state, with no pin, and the crate back where it stood.
	exec(`UPDATE village_object SET current_state = 'lit' WHERE id = $1`, shop)
	run(down, "down")
	if got, w := read1(), (placed{asset: oldArt, x: oldX, y: oldY, lx: -99, ly: -99, state: "default", crateX: 2701, crateY: 502}); got != w {
		t.Errorf("down: the Workshop is %+v, want %+v", got, w)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, shopArt); n != 0 {
		t.Errorf("down left the Workshop asset")
	}

	// A Workshop placement standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, shop)
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), "other than the Red House (Small)") {
		t.Errorf("up over a Workshop in other art: err = %v, want the refusal", err)
	}
}
