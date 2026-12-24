package pg

import (
	"bytes"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The 40 columns on the west side (LLM-1526): the old map stays whole in the new one,
// and its roads and its water go on.

const oldMapW = 220

func readLand(t *testing.T, f *integrationFixture) (w int, data []byte) {
	t.Helper()
	if err := f.Pool.QueryRow(t.Context(), `SELECT width, data FROM village_terrain WHERE id = 1`).Scan(&w, &data); err != nil {
		t.Fatal(err)
	}
	return w, data
}

func TestIntegration_WestLand(t *testing.T) {
	up, down := readMigrationsFile(t, "LLM-1526b-west-land_up.sql"), readMigrationsFile(t, "LLM-1526b-west-land_down.sql")
	road := func(b byte) bool { return b == sim.TerrainDirt || b == sim.TerrainCobblestone }
	water := func(b byte) bool { return b == sim.TerrainShallowWater || b == sim.TerrainDeepWater }

	for _, tc := range []struct {
		name  string
		drawn bool // the edge that the land was drawn for
		paint string
	}{
		{"the starter village", true, ``},
		// A road at row 90, a field at 100 to 110, a cobbled road at 170, water at 60.
		{"a village with another west edge", false, `UPDATE village_terrain SET data = (
			SELECT string_agg(set_byte(substring(data FROM r * 220 + 1 FOR 220), 0, CASE
				WHEN r BETWEEN 90 AND 92 OR r BETWEEN 100 AND 110 THEN 1 WHEN r = 170 THEN 4 WHEN r = 60 THEN 5 ELSE 3 END), ''::bytea ORDER BY r)
			FROM generate_series(0, 179) r)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := starterAsCommitted(t)
			if tc.paint != "" {
				execAll(t, f, tc.paint)
			}
			w, old := readLand(t, f)
			if w != oldMapW {
				t.Fatalf("the starter village is %d wide; this test needs the one from before the migration", w)
			}
			execAll(t, f, up)
			w, land := readLand(t, f)
			if w != sim.MapW || (&sim.Terrain{Data: land}).Validate() != nil {
				t.Fatalf("%d columns, %v", w, (&sim.Terrain{Data: land}).Validate())
			}
			west := sim.MapW - oldMapW
			for y := range sim.MapH {
				if !bytes.Equal(land[y*w+west:(y+1)*w], old[y*oldMapW:(y+1)*oldMapW]) {
					t.Fatalf("row %d of the old map has changed", y)
				}
				if tc.drawn {
					continue
				}
				// Every row goes on as it was at the old edge, and the field does not.
				for x := range west {
					got, was := land[y*w+x], old[y*oldMapW]
					field := y >= 100 && y <= 110
					if water(got) != water(was) || road(got) != (road(was) && !field) {
						t.Fatalf("tile (%d, %d) is %d beside %d", x, y, got, was)
					}
				}
			}
			if tc.drawn {
				ways := 0
				for y := 1; y < sim.MapH; y++ {
					if road(land[y*w]) && !road(land[(y-1)*w]) {
						ways++
					}
				}
				if ways != 3 {
					t.Errorf("%d roads reach the new west edge, want 3", ways)
				}
				// Somebody on each road out can walk to the old map.
				w := &sim.Terrain{Data: land}
				grid, err := sim.NewWalkGrid(w, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				for y := range sim.MapH {
					if road(land[y*sim.MapW]) && sim.FindPath(grid, sim.GridPoint{X: 0, Y: y}, sim.VillageTile{X: 40, Y: 21}.Grid()) == nil {
						t.Errorf("no way into the village from (0, %d)", y)
					}
				}
			}

			execAll(t, f, up)
			if _, again := readLand(t, f); !bytes.Equal(again, land) {
				t.Error("a second run changed the land")
			}
			execAll(t, f, down)
			if w, back := readLand(t, f); w != oldMapW || !bytes.Equal(back, old) {
				t.Error("the down does not give the old map back")
			}
		})
	}
}
