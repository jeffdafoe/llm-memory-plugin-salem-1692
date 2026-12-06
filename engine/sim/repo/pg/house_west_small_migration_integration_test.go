package pg

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHouseWestSmallMigration_Integration replays the LLM-1259 migration over
// the two seeded homes. The fixture migrates an EMPTY database, where neither
// the Red House (Tiny) art nor the homes exist, so without this the repoint,
// its guards and the down would ship untested.
func TestHouseWestSmallMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1259-house-west-small_up.sql"), read("LLM-1259-house-west-small_down.sql")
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
		houseArt = "247ac978-d75a-44c9-8287-4aa6c0840d8d"
		oldArt   = "ab251803-5fda-41da-b7fc-8c16cb2d83ce"
		colby    = "019d9dd2-846d-7648-90ed-0744921c130f"
		warren   = "019d9dd1-b776-7869-a6ff-d319f72d2278"
	)
	// Where a home stands, in which art, where its visitors wait (the old
	// placements had no pin: -99 stands for none), and its state.
	type placed struct {
		asset  string
		x, y   float64
		lx, ly int
		state  string
	}
	oldColby := placed{asset: oldArt, x: 1613.68188476562, y: -1551.52282714844, lx: -99, ly: -99, state: "default"}
	oldWarren := placed{asset: oldArt, x: 426.861694335938, y: -2074.95385742188, lx: -99, ly: -99, state: "default"}
	newColby := placed{asset: houseArt, x: 1616, y: -1552, lx: -3, ly: 1, state: "default"}
	newWarren := placed{asset: houseArt, x: 432, y: -2064, lx: -3, ly: 1, state: "default"}
	home := func(id string) placed {
		t.Helper()
		var p placed
		var lx, ly sql.NullInt32
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, x, y, loiter_offset_x, loiter_offset_y, current_state FROM village_object WHERE id = $1`, id).
			Scan(&p.asset, &p.x, &p.y, &lx, &ly, &p.state); err != nil {
			t.Fatalf("read home %s: %v", id, err)
		}
		p.lx, p.ly = -99, -99
		if lx.Valid {
			p.lx = int(lx.Int32)
		}
		if ly.Valid {
			p.ly = int(ly.Int32)
		}
		return p
	}
	both := func() [2]placed {
		t.Helper()
		return [2]placed{home(colby), home(warren)}
	}
	seed := func(id string, p placed) {
		t.Helper()
		exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, entry_policy, display_name)
		      VALUES ($1, $2, $3, $4, $5, 'owner-only', 'Home')`, id, p.x, p.y, p.asset, p.state)
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// both homes and the catalog's House West (Small) rows exactly as they were.
	refused := func(sql, name, want string) {
		t.Helper()
		before, assets := both(), count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt)
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := both(); after != before {
			t.Errorf("%s: the refused run changed the homes from %+v to %+v", name, before, after)
		}
		if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != assets {
			t.Errorf("%s: the refused run changed the House West (Small) asset rows (%d -> %d)", name, assets, n)
		}
	}

	// The fixture ran the up on an empty database: the asset is there, with
	// nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, houseArt); n != 2 {
		t.Fatalf("fresh database: %d House West (Small) states, want default and lit", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Fatalf("down left the House West (Small) asset")
	}

	// A database with only one of the homes: the up converts it and does not
	// need the other; the down puts it back.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Red House (Tiny)', 'structure')`, oldArt)
	seed(warren, oldWarren)
	run(up, "up with only the Warren Residence")
	if got := home(warren); got != newWarren {
		t.Errorf("only the Warren Residence: it is %+v, want %+v", got, newWarren)
	}
	run(down, "down with only the Warren Residence")
	if got := home(warren); got != oldWarren {
		t.Errorf("only the Warren Residence: the down left it %+v, want %+v", got, oldWarren)
	}

	// Who is about: inside a home, residents stand on its door tile (actor
	// tiles: world tile + (60, 112)); the old door tile is (0, -8) from the
	// anchor tile. Ruth is inside the Colby Residence and Sarah inside the
	// Warren Residence, on their old door tiles; Abraham is inside another
	// building on the Warren's old door tile's coordinates, and a passer-by
	// stands outdoors on the Colby's old door tile: neither moves.
	const (
		ruth    = "11111111-1259-4000-8000-0000000000a1"
		sarah   = "11111111-1259-4000-8000-0000000000a2"
		abraham = "11111111-1259-4000-8000-0000000000a3"
		passer  = "11111111-1259-4000-8000-0000000000a4"
	)
	for _, a := range []struct {
		id, name, inside string
		x, y             float64
	}{{ruth, "Ruth", colby, 110, 55}, {sarah, "Sarah", warren, 73, 39}, {abraham, "Abraham", "elsewhere", 73, 39}, {passer, "Passer-by", "", 110, 55}} {
		exec(`INSERT INTO actor (id, display_name, current_x, current_y, inside_structure_id) VALUES ($1, $2, $3, $4, NULLIF($5, ''))`, a.id, a.name, a.x, a.y, a.inside)
	}
	actorAt := func(id string) [2]float64 {
		t.Helper()
		var p [2]float64
		if err := f.Pool.QueryRow(ctx, `SELECT current_x, current_y FROM actor WHERE id = $1`, id).Scan(&p[0], &p[1]); err != nil {
			t.Fatalf("read actor %s: %v", id, err)
		}
		return p
	}
	actors := func() [4][2]float64 {
		t.Helper()
		return [4][2]float64{actorAt(ruth), actorAt(sarah), actorAt(abraham), actorAt(passer)}
	}
	before := [4][2]float64{{110, 55}, {73, 39}, {73, 39}, {110, 55}}
	after := [4][2]float64{{108, 63}, {71, 47}, {73, 39}, {110, 55}}

	// The live world before LLM-1259: both homes in the Red House (Tiny),
	// with no pin.
	seed(colby, oldColby)
	if got := both(); got != [2]placed{oldColby, oldWarren} {
		t.Fatalf("the world before LLM-1259: %+v", got)
	}

	// Either home moved, or pinned, since the art was measured against the
	// village: the up refuses and changes neither, even when the other home
	// was already converted earlier in the same run.
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, warren)
	refused(up, "up with the Warren Residence moved", "Warren Residence is not where it stood")
	exec(`UPDATE village_object SET x = $2, loiter_offset_x = -2, loiter_offset_y = 1 WHERE id = $1`, warren, oldWarren.x)
	refused(up, "up with a pin set", "Warren Residence is not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = NULL, loiter_offset_y = NULL WHERE id = $1`, warren)
	// Off by a hair, or lit, on the old art: the down could not put it back
	// exactly, so the up refuses.
	exec(`UPDATE village_object SET x = x + 0.005 WHERE id = $1`, warren)
	refused(up, "up with the Warren Residence a hair off", "Warren Residence is not where it stood")
	exec(`UPDATE village_object SET x = $2, current_state = 'lit' WHERE id = $1`, warren, oldWarren.x)
	refused(up, "up with the Warren Residence lit on the old art", "Warren Residence is not where it stood")
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = $1`, warren)
	// Someone inside a home stood on a tile the new art leaves outdoors (not
	// the old door tile): the up refuses rather than leave them outside.
	exec(`UPDATE actor SET current_y = 52 WHERE id = $1`, ruth)
	refused(up, "up with Ruth inside off the door tile", "someone inside the Colby Residence stands outside")
	if got := actorAt(ruth); got != [2]float64{110, 52} {
		t.Errorf("the refused up moved Ruth to %v", got)
	}
	exec(`UPDATE actor SET current_y = 55 WHERE id = $1`, ruth)
	exec(`UPDATE village_object SET y = y - 32 WHERE id = $1`, colby)
	refused(up, "up with the Colby Residence moved", "Colby Residence is not where it stood")
	exec(`UPDATE village_object SET y = $2 WHERE id = $1`, colby, oldColby.y)

	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := both(); got != [2]placed{newColby, newWarren} {
			t.Errorf("pass %d: the homes are %+v, want %+v", pass, got, [2]placed{newColby, newWarren})
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, houseArt); n != 2 {
			t.Errorf("pass %d: %d House West (Small) state tags, want day-active and night-active", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1 AND s.state = 'lit'`, houseArt); n != 1 {
			t.Errorf("pass %d: %d lights on the lit state, want 1", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id = $1 AND slot_name = 'debris'`, houseArt); n != 1 {
			t.Errorf("pass %d: %d debris slots, want 1", pass, n)
		}
		if got := actors(); got != after {
			t.Errorf("pass %d: Ruth, Sarah, Abraham and the passer-by at %v, want %v", pass, got, after)
		}
	}
	// The old asset stays in the catalog, unused.
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, oldArt); n != 1 {
		t.Errorf("the up removed the Red House (Tiny) asset")
	}

	// Moved or re-pinned in the editor since the up: neither a rerun nor the
	// down overwrites the edit, and the down moves neither home.
	exec(`UPDATE village_object SET y = -2032 WHERE id = $1`, warren)
	refused(up, "rerun up with the Warren Residence moved since", "Warren Residence stands in the new art but not where this put it")
	refused(down, "down with the Warren Residence moved since", "Warren Residence was moved or re-pinned since the up")
	exec(`UPDATE village_object SET y = -2064, loiter_offset_y = 3 WHERE id = $1`, warren)
	refused(down, "down with the pin edited since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET loiter_offset_y = 1 WHERE id = $1`, warren)

	// Down with a third placement in the House West (Small) art refuses.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1259-4000-8000-000000000001', 0, 0, $1)`, houseArt)
	refused(down, "down with a third House West (Small) placement", "another placement stands in the House West (Small) art")
	exec(`DELETE FROM village_object WHERE id = '11111111-1259-4000-8000-000000000001'`)

	// Down at night puts both homes back where they stood, in the Red House's
	// one state, with no pin.
	exec(`UPDATE village_object SET current_state = 'lit' WHERE id IN ($1, $2)`, colby, warren)
	run(down, "down")
	if got := both(); got != [2]placed{oldColby, oldWarren} {
		t.Errorf("down: the homes are %+v, want %+v", got, [2]placed{oldColby, oldWarren})
	}
	if got := actors(); got != before {
		t.Errorf("down: Ruth, Sarah, Abraham and the passer-by at %v, want %v", got, before)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Errorf("down left the House West (Small) asset")
	}

	// A home standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, colby)
	refused(up, "up over a home in other art", "Colby Residence placement stands in art other than the Red House (Tiny)")
}
