package pg

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The 40 columns in the west and the 24 rows in the north (LLM-1526): the old map stays
// whole in the new one, and its roads and its water go on.

const oldMapW, oldMapH = 220, 180

func readLand(t *testing.T, f *integrationFixture) (w int, data []byte) {
	t.Helper()
	if err := f.Pool.QueryRow(t.Context(), `SELECT width, data FROM village_terrain WHERE id = 1`).Scan(&w, &data); err != nil {
		t.Fatal(err)
	}
	return w, data
}

func TestIntegration_WiderMap(t *testing.T) {
	up, down := readMigrationsFile(t, "LLM-1526b-wider-map_up.sql"), readMigrationsFile(t, "LLM-1526b-wider-map_down.sql")
	road := func(b byte) bool { return b == sim.TerrainDirt || b == sim.TerrainCobblestone }
	water := func(b byte) bool { return b == sim.TerrainShallowWater || b == sim.TerrainDeepWater }

	// Edges that the land was not drawn for. In the west water at row 60, a road at 90 to 92,
	// a field at 100 to 110, a cobbled road at 170. In the north a road at columns 50 and 51,
	// one along the edge from 80 to 99 and another, half cobbled, from 120 to 127, and a
	// river at 150 and 151.
	otherWest := func(y int) byte {
		switch {
		case y == 60:
			return sim.TerrainShallowWater
		case y >= 90 && y <= 92, y >= 100 && y <= 110:
			return sim.TerrainDirt
		case y == 170:
			return sim.TerrainCobblestone
		}
		return sim.TerrainDarkGrass
	}
	otherNorth := func(x int) byte {
		switch {
		case x == 50, x == 51, x >= 80 && x <= 99, x >= 120 && x <= 123:
			return sim.TerrainDirt
		case x >= 124 && x <= 127:
			return sim.TerrainCobblestone
		case x == 150, x == 151:
			return sim.TerrainDeepWater
		}
		return sim.TerrainLightGrass
	}

	for _, drawn := range []bool{true, false} {
		t.Run(map[bool]string{true: "the starter village", false: "a village with other edges"}[drawn], func(t *testing.T) {
			f := starterAsCommitted(t)
			w, old := readLand(t, f)
			if w != oldMapW || len(old) != oldMapW*oldMapH {
				t.Fatalf("%d tiles, %d wide: this test needs a starter village from before the migration", len(old), w)
			}
			if !drawn {
				for x := range oldMapW {
					old[x] = otherNorth(x)
				}
				for y := 1; y < oldMapH; y++ {
					old[y*oldMapW] = otherWest(y)
				}
				if _, err := f.Pool.Exec(t.Context(), `UPDATE village_terrain SET data = $1`, old); err != nil {
					t.Fatal(err)
				}
			}
			execAll(t, f, up)
			w, land := readLand(t, f)
			if err := (&sim.Terrain{Area: sim.StartArea(), Data: land}).Validate(); w != sim.StartMapW || err != nil {
				t.Fatalf("%d columns, %v", w, err)
			}
			west, north := sim.StartMapW-oldMapW, sim.StartMapH-oldMapH
			for y := range oldMapH {
				if !bytes.Equal(land[(y+north)*w+west:(y+north+1)*w], old[y*oldMapW:(y+1)*oldMapW]) {
					t.Fatalf("row %d of the old map has changed", y)
				}
			}
			if drawn {
				checkRoadsIn(t, land)
			} else {
				// Beside every tile of an edge the ground goes on, and the field and the road
				// along the edge do not.
				goesOn := func(x, y int, was byte, wide bool) {
					got := land[y*w+x]
					if water(got) != water(was) || road(got) != (road(was) && !wide) {
						t.Fatalf("tile (%d, %d) is %d beside %d", x, y, got, was)
					}
				}
				for y := range oldMapH {
					for x := range west {
						goesOn(x, y+north, old[y*oldMapW], y >= 100 && y <= 110)
					}
				}
				for x := range oldMapW {
					for y := range north {
						goesOn(x+west, y, old[x], x >= 80 && x <= 99 || x >= 120 && x <= 127)
					}
				}
			}

			execAll(t, f, up)
			if _, again := readLand(t, f); !bytes.Equal(again, land) {
				t.Error("a second run changed the land")
			}
			// The way back waits for whoever is on the way to the new land. (The failed
			// script leaves its transaction open on the connection, which the pool drops.)
			walk := `UPDATE actor SET move_destination = %s WHERE id = (SELECT min(id::text)::uuid FROM actor)`
			execAll(t, f, fmt.Sprintf(walk, `'{"kind": "position", "x": -70, "y": 3}'`))
			if n := count(t, f, `SELECT count(*) FROM actor WHERE move_destination ->> 'x' = '-70'`); n != 1 {
				t.Fatalf("%d walks to the new land, want 1", n)
			}
			if _, err := f.Pool.Exec(t.Context(), down); err == nil || !strings.Contains(err.Error(), "or on the way there") {
				t.Fatalf("the down with somebody on the way to the new land: %v, want its refusal", err)
			}
			if w, still := readLand(t, f); w != sim.StartMapW || !bytes.Equal(still, land) {
				t.Error("the refused down changed the land")
			}
			execAll(t, f, fmt.Sprintf(walk, `NULL`), down)
			if w, back := readLand(t, f); w != oldMapW || !bytes.Equal(back, old) {
				t.Error("the down does not give the old map back")
			}
		})
	}
}

// checkRoadsIn: two roads come in from the west and one from the north, and from each a
// traveler can walk to the middle of the village.
func checkRoadsIn(t *testing.T, land []byte) {
	t.Helper()
	grid, err := sim.NewWalkGrid(&sim.Terrain{Area: sim.StartArea(), Data: land}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ways := func(n int, at func(int) sim.GridPoint) (roads int) {
		on := false
		for i := range n {
			p := at(i)
			was := on
			on = land[sim.StartArea().Index(p.X, p.Y)] == sim.TerrainDirt
			if on && !was {
				roads++
				if sim.FindPath(grid, p, sim.TilePos{X: 40, Y: 21}) == nil {
					t.Errorf("no way into the village from %v", p)
				}
			}
		}
		return roads
	}
	if n := ways(sim.StartMapH, func(i int) sim.GridPoint { return sim.GridPoint{X: sim.StartMapX, Y: sim.StartMapY + i} }); n != 2 {
		t.Errorf("%d roads come in from the west, want 2", n)
	}
	if n := ways(sim.StartMapW, func(i int) sim.GridPoint { return sim.GridPoint{X: sim.StartMapX + i, Y: sim.StartMapY} }); n != 1 {
		t.Errorf("%d roads come in from the north, want 1", n)
	}
}
