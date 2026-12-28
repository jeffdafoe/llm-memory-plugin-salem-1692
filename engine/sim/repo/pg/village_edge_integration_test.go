package pg

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The thick woods that the LLM-1564 migration plants round a village that is there already.

// onFoot is every tile that can be walked to from the middle of the village, with its
// buildings and bridges as they stand.
func onFoot(t *testing.T, f *integrationFixture) (*sim.WalkGrid, []bool) {
	t.Helper()
	tx, err := f.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	m, err := loadVillageMap(t.Context(), tx)
	if err != nil {
		t.Fatal(err)
	}
	grid, err := sim.NewWalkGrid(m.Terrain, m.Assets, m.Objects)
	if err != nil {
		t.Fatal(err)
	}
	seen := make([]bool, sim.StartMapW*sim.StartMapH)
	queue := []sim.GridPoint{sim.TilePos{X: 40, Y: 25}} // the road south of the well
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if !grid.CanWalk(p.X, p.Y) || seen[sim.StartArea().Index(p.X, p.Y)] {
			continue
		}
		seen[sim.StartArea().Index(p.X, p.Y)] = true
		queue = append(queue, sim.GridPoint{X: p.X + 1, Y: p.Y}, sim.GridPoint{X: p.X - 1, Y: p.Y}, sim.GridPoint{X: p.X, Y: p.Y + 1}, sim.GridPoint{X: p.X, Y: p.Y - 1})
	}
	return grid, seen
}

func TestIntegration_VillageEdge(t *testing.T) {
	up, down := readMigrationsFile(t, "LLM-1564-village-edge_up.sql"), readMigrationsFile(t, "LLM-1564-village-edge_down.sql")
	f := newInstall(t)
	execAll(t, f, down) // a new install has had the up
	w, before := readLand(t, f)
	_, had := onFoot(t, f)
	if w != sim.StartMapW || bytes.IndexByte(before, sim.TerrainThickWoods) >= 0 {
		t.Fatalf("%d columns, or woods left after the down", w)
	}
	// Somebody in the west of the map, where the woods come, and somebody on the square.
	execAll(t, f, `WITH two AS (SELECT id, row_number() OVER (ORDER BY id::text) AS n FROM actor ORDER BY id::text LIMIT 2)
		UPDATE actor a SET current_x = CASE n WHEN 1 THEN -98 ELSE 40 END, current_y = CASE n WHEN 1 THEN -36 ELSE 21 END FROM two WHERE two.id = a.id`, up)
	_, land := readLand(t, f)
	if err := (&sim.Terrain{Area: sim.StartArea(), Data: land}).Validate(); err != nil {
		t.Fatal(err)
	}
	if n := count(t, f, `SELECT count(*) FROM actor WHERE current_x = 40 AND current_y = 21`); n == 0 {
		t.Error("somebody on open ground was moved")
	}
	if n := count(t, f, `SELECT count(*) FROM actor WHERE current_x = -98 AND current_y = -36`); n != 0 {
		t.Error("somebody was left in the woods")
	}
	rows, err := f.Pool.Query(t.Context(), `SELECT current_x, current_y FROM actor`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var at sim.TilePos
		if err := rows.Scan(&at.X, &at.Y); err != nil {
			t.Fatal(err)
		}
		if p := at; land[sim.StartArea().Index(p.X, p.Y)] == sim.TerrainThickWoods {
			t.Errorf("somebody stands in the woods at %v", p)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	// Only roads and water lead through the edge, and a road from every side runs in to
	// the middle of the village.
	grid, seen := onFoot(t, f)
	// Whoever was moved can walk into the village from there.
	var moved sim.TilePos
	if err := f.Pool.QueryRow(t.Context(), `SELECT a.current_x, a.current_y FROM actor a WHERE a.id = (SELECT min(id::text)::uuid FROM actor)`).Scan(&moved.X, &moved.Y); err != nil {
		t.Fatal(err)
	}
	if p := moved; !seen[sim.StartArea().Index(p.X, p.Y)] {
		t.Errorf("somebody was put at %v, where no way leads into the village", p)
	}
	sides := map[string]bool{}
	for i, v := range land {
		x, y := i%w, i/w
		if x > 0 && y > 0 && x < w-1 && y < sim.StartMapH-1 {
			continue
		}
		side := "east"
		switch {
		case y == 0:
			side = "north"
		case y == sim.StartMapH-1:
			side = "south"
		case x == 0:
			side = "west"
		}
		switch v {
		case sim.TerrainThickWoods, sim.TerrainShallowWater, sim.TerrainDeepWater:
		case sim.TerrainDirt, sim.TerrainCobblestone:
			sides[side] = sides[side] || seen[i]
		default:
			// The verge of a road or a bank.
			near := false
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					if nx, ny := x+dx, y+dy; nx >= 0 && ny >= 0 && nx < w && ny < sim.StartMapH {
						n := land[ny*w+nx]
						near = near || n == sim.TerrainDirt || n == sim.TerrainShallowWater || n == sim.TerrainDeepWater
					}
				}
			}
			if !near {
				t.Errorf("open ground at the edge of the map, tile (%d, %d)", x, y)
			}
		}
	}
	for _, side := range []string{"north", "south", "west", "east"} {
		if !sides[side] {
			t.Errorf("no road comes in from the %s", side)
		}
	}
	// The woods cut nothing off: what could be reached on foot before, and is open, still can.
	lost := 0
	for i := range land {
		if had[i] && !seen[i] && grid.CanWalk(sim.StartArea().Tile(i).X, sim.StartArea().Tile(i).Y) {
			lost++
			t.Logf("no way to tile (%d, %d) any more", i%w, i/w)
		}
	}
	if lost > 0 {
		t.Errorf("the woods cut off %d open tiles", lost)
	}
	// Only woods are new, but for the ends of the east road and the south river and the
	// grass in the east. And the woods keep off what stands in the village.
	grass := func(b byte) bool { return b == sim.TerrainLightGrass || b == sim.TerrainDarkGrass }
	for i := range land {
		x, y, was, now := i%w, i/w, before[i], land[i]
		river := y >= sim.StartMapH-8 && x >= 145 && x < 182
		if was == now || now == sim.TerrainThickWoods && grass(was) || x >= 238 && (now == sim.TerrainDirt || grass(was) && grass(now)) || river {
			continue
		}
		t.Fatalf("tile (%d, %d) went from %d to %d", x, y, was, now)
	}
	// The striped grass is mixed: no long run of one kind goes in to the edge.
	striped := 0
	for y := range sim.StartMapH {
		same := true
		for x := 242; x < w; x++ {
			same = same && before[y*w+x] == before[y*w+242] && grass(before[y*w+x])
		}
		if same {
			striped++
		}
	}
	// The orchard of LLM-1561 takes 21 of the rows.
	if striped < 130 {
		t.Errorf("only %d striped rows before the migration: that case was not tested", striped)
	}
	if n := count(t, f, `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id
		  JOIN llm1564_ground g ON abs(g.tile % 260 - 100 - floor(o.x / 32)) <= 4 AND abs(g.tile / 260 - 136 - floor(o.y / 32)) <= 4
		 WHERE a.category <> 'water-features' AND g.became = 8`); n != 0 {
		t.Errorf("%d tiles of the woods are close to something that stands in the village", n)
	}

	// Somebody paints a tile of the woods over. The down leaves his paint alone.
	execAll(t, f, up)
	if _, again := readLand(t, f); !bytes.Equal(again, land) {
		t.Error("a second run changed the land")
	}
	painted := bytes.IndexByte(land, sim.TerrainThickWoods)
	execAll(t, f, fmt.Sprintf(`UPDATE village_terrain SET data = set_byte(data, %d, %d)`, painted, sim.TerrainCobblestone), down)
	want := bytes.Clone(before)
	want[painted] = sim.TerrainCobblestone
	if _, back := readLand(t, f); !bytes.Equal(back, want) {
		t.Error("the down does not give the old ground back")
	}

	// The river does not run over something that stands in its way.
	execAll(t, f, `INSERT INTO village_object (asset_id, x, y, current_state)
		SELECT asset_id, (161 - 100) * 32 + 16, (202 - 136) * 32 + 16, current_state
		  FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.category = 'tree' LIMIT 1`)
	if n := count(t, f, `SELECT count(*) FROM village_object WHERE x = (161 - 100) * 32 + 16 AND y = (202 - 136) * 32 + 16`); n != 1 {
		t.Fatalf("%d trees by the river, want 1", n)
	}
	execAll(t, f, up)
	_, land = readLand(t, f)
	for i := (sim.StartMapH - 8) * w; i < len(land); i++ {
		if x := i % w; x >= 145 && x <= 182 && land[i] != before[i] && land[i] != sim.TerrainThickWoods {
			t.Fatalf("the river goes on at tile (%d, %d) with a tree beside it", x, i/w)
		}
	}
}
