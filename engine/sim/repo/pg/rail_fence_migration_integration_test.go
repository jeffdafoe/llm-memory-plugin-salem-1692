package pg

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const railFence = "16340000-0000-4000-8000-000000000001"

// LLM-1634: the engine lays the zigzag rail fence from the catalog of a new install, and each
// segment shows the picture that joins to the neighbors it has, with snow and without. The
// sheet has a column for each join: 1 for a neighbor in the north, 2 east, 4 south, 8 west;
// and a row each for even tiles, odd ones, and both with snow.
func TestRailFenceMigration_Integration(t *testing.T) {
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1634-rail-fence_up.sql"), readMigrationsFile(t, "LLM-1634-rail-fence_down.sql")
	// What the install itself has brought, before this test runs the migration.
	catalog := func() []string {
		t.Helper()
		return column(t, f, `SELECT concat_ws(' ', a.name, a.is_obstacle, s.state, s.src_x, s.src_y, array_agg(t.tag ORDER BY t.tag))
		    FROM asset a JOIN asset_state s ON s.asset_id = a.id LEFT JOIN asset_state_tag t ON t.state_id = s.id
		   WHERE a.id = '`+railFence+`' GROUP BY a.name, a.is_obstacle, s.id ORDER BY s.src_y, s.src_x`)
	}
	var want []string
	for row := range 4 {
		prefix, suffix := "", ""
		if row >= 2 {
			prefix = "winter-snowy-"
		}
		if row%2 == 1 {
			suffix = "-odd"
		}
		for ways, piece := range []string{"post", "v-bottom", "end-left", "corner-bl", "v-top", "v", "corner-tl", "tee-e",
			"end-right", "corner-br", "h", "tee-n", "corner-tr", "tee-w", "tee-s", "cross"} {
			tags := "fence-" + piece + suffix
			if prefix != "" {
				tags += ",season-winter-snowy"
			}
			// Every tag is here, so none makes it breakable (minor-of-..., damage_minor.go).
			want = append(want, fmt.Sprintf("Zigzag Rail Fence t %s%s%s %d %d {%s}", prefix, piece, suffix, ways*48, row*56, tags))
		}
	}
	if got := catalog(); !slices.Equal(got, want) {
		t.Fatalf("a new install has\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	execAll(t, f, up)
	if got := catalog(); !slices.Equal(got, want) {
		t.Errorf("after a rerun it has\n%s", strings.Join(got, "\n"))
	}

	w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go w.Run(ctx)
	do := func(fn func(w *sim.World)) {
		t.Helper()
		if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { fn(w); return nil, nil }}); err != nil {
			t.Fatal(err)
		}
	}
	do(func(w *sim.World) { // open ground
		clear(w.VillageObjects)
		for i := range w.Terrain.Data {
			w.Terrain.Data[i] = sim.TerrainLightGrass
		}
		w.Settings.SnowTierDusting, w.Settings.SnowTierLight, w.Settings.SnowTierDeep = 1, 20, 60
	})
	asset := w.Assets[railFence]
	if asset == nil || len(asset.States) != 64 {
		t.Fatalf("the catalog has %+v", asset)
	}

	// The same runs at an even tile and at an odd one, so that every join comes on both.
	seen := map[[2]int]bool{} // the pictures that were shown
	for _, tc := range []struct {
		cover, srcY, x, y int
	}{{0, 0, 10, 10}, {0, 0, 31, 10}, {45, 112, 10, 20}, {45, 112, 31, 20}} {
		do(func(w *sim.World) { w.Environment.SnowCoverX100 = tc.cover * 100 })
		at := func(x, y int) sim.TilePos { return sim.TilePos{X: tc.x + x, Y: tc.y + y} }
		// Two pens that share a corner in the middle, and one alone: all sixteen joins.
		// The two lines through the first pen make its joins of three.
		for _, run := range [][2]sim.TilePos{
			{at(0, 0), at(4, 4)}, {at(4, 4), at(6, 6)}, {at(2, 0), at(2, 4)}, {at(0, 2), at(4, 2)},
			{at(8, 0), at(8, 0)}, {at(10, 0), at(10, 2)}, {at(12, 0), at(14, 0)},
		} {
			a, b := run[0].Center(), run[1].Center()
			if _, err := w.Send(sim.PlaceFenceRun(railFence, a.X, a.Y, b.X, b.Y, "tester")); err != nil {
				t.Fatalf("%v: %v", run, err)
			}
		}
		do(func(w *sim.World) {
			segments := map[sim.TilePos]*sim.VillageObject{}
			for _, o := range w.VillageObjects {
				if tile := o.Pos.Tile(); tile.X >= tc.x && tile.X < tc.x+20 && tile.Y >= tc.y && tile.Y < tc.y+9 {
					segments[tile] = o
				}
			}
			for tile, o := range segments {
				ways := 0
				for i, d := range []sim.TileOffset{{DY: -1}, {DX: 1}, {DY: 1}, {DX: -1}} {
					if segments[tile.Add(d)] != nil {
						ways |= 1 << i
					}
				}
				row := (tile.X + tile.Y) & 1
				s := asset.FindState(o.CurrentState)
				if s == nil || s.SrcX != ways*48 || s.SrcY != tc.srcY+row*56 || s.SrcW != 48 || s.SrcH != 56 || s.Sheet != "res://assets/trees/rail-fence.png" {
					t.Errorf("snow %d, neighbors %d: %q shows %+v", tc.cover, ways, o.CurrentState, s)
					continue
				}
				seen[[2]int{s.SrcX, s.SrcY}] = true
				// The cell reaches 8 px over the tile's left edge and 21 over its top.
				left, top := o.Pos.X-asset.AnchorX*float64(s.SrcW), o.Pos.Y-asset.AnchorY*float64(s.SrcH)
				if origin := tile.Origin(); left != origin.X-8 || top != origin.Y-21 {
					t.Errorf("the cell of %v lies at %v, %v", tile, left, top)
				}
			}
		})
	}
	if len(seen) != 64 {
		t.Errorf("only %d of the 64 pictures were laid: %v", len(seen), seen)
	}

	// The down refuses while one stands, and takes everything when none does.
	execAll(t, f, `INSERT INTO village_object (id, asset_id, current_state, x, y) VALUES (gen_random_uuid(), '`+railFence+`', 'h', 16, 28)`)
	if _, err := f.Pool.Exec(t.Context(), down); err == nil || !strings.Contains(err.Error(), "1 segment(s)") {
		t.Fatalf("the down with one placed: %v", err)
	}
	execAll(t, f, `ROLLBACK`, `DELETE FROM village_object WHERE asset_id = '`+railFence+`'`, down)
	left := column(t, f, `SELECT state FROM asset_state WHERE asset_id = '`+railFence+`' UNION ALL SELECT name FROM asset WHERE id = '`+railFence+`'`)
	if len(left) > 0 {
		t.Errorf("the down leaves %v", left)
	}
	execAll(t, f, up)
	if got := catalog(); !slices.Equal(got, want) {
		t.Errorf("up after the down: it has\n%s", strings.Join(got, "\n"))
	}
}
