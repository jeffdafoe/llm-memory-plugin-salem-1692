package pg

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestMillBuildingMigration_Integration replays the LLM-1258 migration over a
// seeded Mill placement, the torch and a terrain grid. The fixture migrates an
// EMPTY database, where neither the Yellow Tower art, the Mill placement, the
// torch nor a terrain grid exists, so without this the repoint and move, the
// torch's move, the race dug into the terrain, their guards and the down
// would ship untested.
func TestMillBuildingMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1258-mill-building_up.sql"), read("LLM-1258-mill-building_down.sql")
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
		millArt = "1d3b6a52-6f0e-4c58-9a4e-5b8c1e7f2a61"
		oldArt  = "50d047fe-6e0e-4969-85a1-ea8158a3f2d8"
		mill    = "b6f5fdfb-ca48-492d-978e-55239b8e53a1"
		oldX    = 2968.2734375
		oldY    = -2048.52978515625
		torch   = "81807497-c868-4edd-a692-35d0f3b355e7"
		torchX  = 2839.93994140625
		torchY  = -2036.3212890625
	)
	// The race's tiles as the migration lists them: [index into the 200 x 180
	// grid, the ground it was].
	var race [][2]int
	for _, m := range regexp.MustCompile(`\[(\d+), (\d+)\],?  -- tile`).FindAllStringSubmatch(up, -1) {
		i, _ := strconv.Atoi(m[1])
		g, _ := strconv.Atoi(m[2])
		race = append(race, [2]int{i, g})
	}
	if len(race) != 33 {
		t.Fatalf("read %d race tiles from the up, want 33", len(race))
	}
	terrain := func() []byte {
		t.Helper()
		var b []byte
		if err := f.Pool.QueryRow(ctx, `SELECT data FROM village_terrain WHERE id = 1`).Scan(&b); err != nil {
			t.Fatalf("read the terrain: %v", err)
		}
		return b
	}
	// Where the torch is; (0, 0) while the database has none.
	torchAt := func() [2]float64 {
		t.Helper()
		var p [2]float64
		_ = f.Pool.QueryRow(ctx, `SELECT x, y FROM village_object WHERE id = $1`, torch).Scan(&p[0], &p[1])
		return p
	}
	// Where the Mill stands, in which art, where its visitors wait (-99 for
	// no pin), and the state it shows.
	type placed struct {
		asset  string
		x, y   float64
		lx, ly int
		state  string
	}
	read1 := func() placed {
		t.Helper()
		var p placed
		var lx, ly sql.NullInt32
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, x, y, loiter_offset_x, loiter_offset_y, current_state FROM village_object WHERE id = $1`, mill).
			Scan(&p.asset, &p.x, &p.y, &lx, &ly, &p.state); err != nil {
			t.Fatalf("read the Mill: %v", err)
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
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// the Mill and the catalog's Mill rows exactly as they were.
	refused := func(sql, name, want string) {
		t.Helper()
		before, assets := read1(), count(`SELECT count(*) FROM asset WHERE id = $1`, millArt)
		torchBefore := torchAt()
		var gridBefore []byte
		_ = f.Pool.QueryRow(ctx, `SELECT data FROM village_terrain WHERE id = 1`).Scan(&gridBefore)
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := read1(); after != before {
			t.Errorf("%s: the refused run changed the Mill from %+v to %+v", name, before, after)
		}
		if after := torchAt(); after != torchBefore {
			t.Errorf("%s: the refused run moved the torch from %v to %v", name, torchBefore, after)
		}
		var gridAfter []byte
		_ = f.Pool.QueryRow(ctx, `SELECT data FROM village_terrain WHERE id = 1`).Scan(&gridAfter)
		if !bytes.Equal(gridAfter, gridBefore) {
			t.Errorf("%s: the refused run changed the terrain", name)
		}
		if n := count(`SELECT count(*) FROM asset WHERE id = $1`, millArt); n != assets {
			t.Errorf("%s: the refused run changed the Mill asset rows (%d -> %d)", name, assets, n)
		}
	}

	// The fixture ran the up on an empty database: the asset is there, with
	// nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, millArt); n != 2 {
		t.Fatalf("fresh database: %d Mill states, want default and lit", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, millArt); n != 0 {
		t.Fatalf("down left the Mill asset")
	}

	// The live world before LLM-1258: the Mill in the Yellow Tower, its pin
	// (0, 2); the torch where it stood; a terrain grid of light grass with the
	// race's tiles as the ground they were.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Yellow Tower', 'structure')`, oldArt)
	grid := make([]byte, 200*180)
	for i := range grid {
		grid[i] = 2
	}
	for _, r := range race {
		grid[r[0]] = byte(r[1])
	}
	exec(`DELETE FROM village_terrain`)
	exec(`INSERT INTO village_terrain (id, width, height, data) VALUES (1, 200, 180, $1)`, grid)
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ($1, $2, $3, $4)`, torch, torchX, torchY, oldArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, tags, loiter_offset_x, loiter_offset_y)
	      VALUES ($1, $2, $3, $4, 'default', '{business,wholesaler}', 0, 2)`, mill, oldX, oldY, oldArt)
	before := placed{asset: oldArt, x: oldX, y: oldY, lx: 0, ly: 2, state: "default"}

	// Moved, or re-pinned, since the art was measured against the river: the
	// up refuses and changes nothing.
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, mill)
	refused(up, "up with the Mill moved", "not where it stood")
	exec(`UPDATE village_object SET x = $2, loiter_offset_x = 1 WHERE id = $1`, mill, oldX)
	refused(up, "up with the pin changed", "not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = NULL, loiter_offset_y = NULL WHERE id = $1`, mill)
	refused(up, "up with the pin cleared", "not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = 0, loiter_offset_y = 2 WHERE id = $1`, mill)
	if got := read1(); got != before {
		t.Fatalf("the world before LLM-1258: %+v", got)
	}

	// A race tile somebody has made something else since the art was
	// measured: the up refuses rather than flood it.
	exec(`UPDATE village_terrain SET data = set_byte(data, 8548, 4)`)
	refused(up, "up with a race tile cobbled", "not the ground it was")
	// Already water at the first conversion: refused too, or the down would
	// "restore" ground the up never changed.
	exec(`UPDATE village_terrain SET data = set_byte(data, 8548, 5)`)
	refused(up, "first up with a race tile already water", "not the ground it was")
	exec(`UPDATE village_terrain SET data = set_byte(data, 8548, 2)`)
	// A grid of the same length but other dimensions: its row stride is not
	// the one the tile indexes are into.
	exec(`UPDATE village_terrain SET width = 180, height = 200`)
	refused(up, "up over a 180 x 200 grid", "not 200 x 180")
	exec(`UPDATE village_terrain SET width = 200, height = 180`)
	// No grid at all: the race cannot be dug, so nothing moves.
	exec(`DELETE FROM village_terrain`)
	refused(up, "up with no terrain grid", "no terrain grid")
	exec(`INSERT INTO village_terrain (id, width, height, data) VALUES (1, 200, 180, $1)`, grid)
	// The torch moved since: the up refuses.
	exec(`UPDATE village_object SET y = y + 32 WHERE id = $1`, torch)
	refused(up, "up with the torch moved", "neither where it stood nor where this put it")
	exec(`UPDATE village_object SET y = $2 WHERE id = $1`, torch, torchY)

	want := placed{asset: millArt, x: 2928, y: -2064, lx: 3, ly: 2, state: "default"}
	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := read1(); got != want {
			t.Errorf("pass %d: the Mill is %+v, want %+v", pass, got, want)
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, millArt); n != 2 {
			t.Errorf("pass %d: %d Mill state tags, want day-active and night-active", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1 AND s.state = 'lit'`, millArt); n != 1 {
			t.Errorf("pass %d: %d lights on the lit state, want 1", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id = $1 AND slot_name = 'debris'`, millArt); n != 1 {
			t.Errorf("pass %d: %d debris slots, want 1", pass, n)
		}
		if got := torchAt(); got != [2]float64{2928, -2000} {
			t.Errorf("pass %d: the torch at %v, want (2928, -2000)", pass, got)
		}
		g := terrain()
		for _, r := range race {
			if g[r[0]] != 5 {
				t.Errorf("pass %d: race tile %d is terrain %d, want shallow water", pass, r[0], g[r[0]])
			}
		}
		dug := append([]byte(nil), grid...)
		for _, r := range race {
			dug[r[0]] = 5
		}
		if !bytes.Equal(g, dug) {
			t.Errorf("pass %d: the terrain is not the seed with exactly the race's tiles watered", pass)
		}
	}
	// The Yellow Tower stays in the catalog.
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, oldArt); n != 1 {
		t.Errorf("the up removed the Yellow Tower asset")
	}

	// Moved or re-pinned in the editor since the up: neither a rerun nor the
	// down overwrites the edit.
	exec(`UPDATE village_object SET y = -2032 WHERE id = $1`, mill)
	refused(up, "rerun up with the Mill moved since", "not where this put it")
	refused(down, "down with the Mill moved since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET y = -2064, loiter_offset_y = 3 WHERE id = $1`, mill)
	refused(down, "down with the pin edited since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET loiter_offset_y = 2 WHERE id = $1`, mill)

	// Down with a second placement in the Mill art refuses.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1258-4000-8000-000000000001', 0, 0, $1)`, millArt)
	refused(down, "down with a second Mill placement", "another placement stands in the Mill art")
	exec(`DELETE FROM village_object WHERE id = '11111111-1258-4000-8000-000000000001'`)

	// Down at night puts the Mill back where it stood, in the Yellow Tower's
	// one state, with its old pin; the torch back where it stood; the race's
	// tiles back to their ground, but one edited since (no longer water)
	// left as it is.
	exec(`UPDATE village_terrain SET width = 180, height = 200`)
	refused(down, "down over a 180 x 200 grid", "not the 200 x 180")
	exec(`UPDATE village_terrain SET width = 200, height = 180`)
	exec(`UPDATE village_object SET current_state = 'lit' WHERE id = $1`, mill)
	exec(`UPDATE village_terrain SET data = set_byte(data, 10149, 1)`)
	run(down, "down")
	if got := read1(); got != before {
		t.Errorf("down: the Mill is %+v, want %+v", got, before)
	}
	if got := torchAt(); got != [2]float64{torchX, torchY} {
		t.Errorf("down: the torch at %v, want where it stood", got)
	}
	restored := append([]byte(nil), grid...)
	restored[10149] = 1
	if !bytes.Equal(terrain(), restored) {
		t.Errorf("down: the terrain is not the seed back again with only the tile edited since left as edited")
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, millArt); n != 0 {
		t.Errorf("down left the Mill asset")
	}

	// A Mill placement standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, mill)
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), "other than the Yellow Tower") {
		t.Errorf("up over a Mill in other art: err = %v, want the refusal", err)
	}
}
