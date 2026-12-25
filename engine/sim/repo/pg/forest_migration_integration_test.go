package pg

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	forestRange = "019d98b1-a1f4-79f9-b81c-cd98e3571c40" // the Blue Archery Range, which marks the village
	forestTrees = 31                                     // the trees that LLM-1527-forest plants
)

func forestSQL(t *testing.T, way string) string {
	t.Helper()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "LLM-1527-forest_"+way+".sql"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestIntegration_ForestCatalog: the 21 forest trees that the fixture's migrations
// left. Every look lies on its sheet, whole, and carries its stage; the sheet is as
// wide as the sway or the still looks need.
func TestIntegration_ForestCatalog(t *testing.T) {
	f := newFixture(t)
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := f.Pool.Query(t.Context(), `
		SELECT a.name, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count,
		       array(SELECT tag FROM asset_state_tag WHERE state_id = s.id ORDER BY tag)
		  FROM asset a JOIN asset_state s ON s.asset_id = a.id WHERE a.name LIKE 'Forest %'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	sizes := map[string][2]int{}
	states := map[string]int{}
	for rows.Next() {
		var name, state, sheet string
		var x, y, w, h, frames int
		var tags []string
		if err := rows.Scan(&name, &state, &sheet, &x, &y, &w, &h, &frames, &tags); err != nil {
			t.Fatal(err)
		}
		states[name]++
		size, seen := sizes[sheet]
		if !seen {
			file, err := os.Open(filepath.Join(filepath.Dir(dir), "client", strings.TrimPrefix(sheet, "res://")))
			if err != nil {
				t.Fatalf("%s %s: %v", name, state, err)
			}
			art, err := png.DecodeConfig(file)
			file.Close()
			if err != nil {
				t.Fatalf("%s: %v", sheet, err)
			}
			size = [2]int{art.Width, art.Height}
			sizes[sheet] = size
		}
		if x+w*frames > size[0] || y+h > size[1] {
			t.Errorf("%s %s: %d frames of %dx%d at (%d, %d) run off %s, %dx%d", name, state, frames, w, h, x, y, sheet, size[0], size[1])
		}
		if frames > 1 && w*frames != size[0] {
			t.Errorf("%s %s: %d frames of %d do not fill %s, %d wide", name, state, frames, w, sheet, size[0])
		}
		look, stage, _ := strings.Cut(state, "growth-")
		want := []string{"growth-" + stage}
		if look != "" {
			want = append(want, "season-"+strings.TrimSuffix(look, "-"))
		}
		if strings.Join(tags, " ") != strings.Join(want, " ") {
			t.Errorf("%s %s: tags %v, want %v", name, state, tags, want)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(states) != 21 {
		t.Fatalf("%d forest trees, want 21", len(states))
	}
	for name, n := range states {
		want := 4 + 3*8 // a stump's four looks, and eight for each of the other stages
		if strings.HasPrefix(name, "Forest Pine") || strings.HasPrefix(name, "Forest Hemlock") {
			want = 4 + 3*2
		}
		if n != want {
			t.Errorf("%s has %d looks, want %d", name, n, want)
		}
	}
}

// TestIntegration_ForestPlanting: the trees go in only where the Blue Archery Range
// marks the village, on open grass, whole for the engine; a rerun plants nothing and
// leaves a felled tree felled; a tree in the thick woods is refused; the down takes
// all of it out, and refuses while somebody holds a log.
func TestIntegration_ForestPlanting(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	exec := func(sql string, args ...any) error {
		_, err := f.Pool.Exec(ctx, sql, args...)
		return err
	}
	must := func(sql string, args ...any) {
		t.Helper()
		if err := exec(sql, args...); err != nil {
			t.Fatalf("%v\n%.160s", err, sql)
		}
	}
	number := func(sql string, args ...any) (n int) {
		t.Helper()
		if err := f.Pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return n
	}
	const planted = `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name LIKE 'Forest %'`
	if n := number(planted); n != 0 {
		t.Fatalf("%d trees in a village without the range", n)
	}

	land := terrainBlob(sim.TerrainDarkGrass)
	setLand := func() {
		must(`INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)
		      ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`, sim.MapW, sim.MapH, land)
	}
	setLand()
	must(`INSERT INTO asset (id, name, category, is_obstacle, footprint_left, footprint_right, footprint_top)
	      VALUES ('84a2e5af-59c7-4484-b272-2c577afb2c76', 'Blue Archery Range', 'structure', true, 5, 5, 8) ON CONFLICT (id) DO NOTHING`)
	must(`INSERT INTO village_object (id, x, y, asset_id, display_name, placed_by, snapshot_gen)
	      VALUES ($1, -1392, -176, '84a2e5af-59c7-4484-b272-2c577afb2c76', '', 'wendy', 7)`, forestRange)

	// The first tree of the list is at (-2258, -1013): tile (-71, -32).
	wood := (-32+sim.PadY)*sim.MapW + -71 + sim.PadX
	land[wood+1] = sim.TerrainThickWoods
	setLand()
	if err := exec(forestSQL(t, "up")); err == nil || !strings.Contains(err.Error(), "open grass") {
		t.Fatalf("a tree beside the thick woods: err = %v, want a refusal", err)
	}
	land[wood+1] = sim.TerrainDarkGrass
	setLand()

	must(forestSQL(t, "up"))
	if n := number(planted); n != forestTrees {
		t.Fatalf("planted %d trees, want %d", n, forestTrees)
	}
	if n := number(`SELECT count(*) FROM village_object o JOIN object_refresh r ON r.object_id = o.id
	                 WHERE o.placed_by = 'home' AND o.snapshot_gen = 7 AND o.display_name <> '' AND o.owner_actor_id IS NULL
	                   AND o.loiter_offset_x = 0 AND o.loiter_offset_y = 0 AND r.gather_item = 'log' AND r.max_quantity = 6
	                   AND r.attribute IS NULL AND r.amount = 0 AND r.refresh_mode = 'periodic' AND r.refresh_period_hours = 672
	                   AND (r.available_quantity = 6) = (o.current_state = 'growth-4')
	                   AND (r.available_quantity = 0) = (r.last_refresh_at IS NOT NULL)`); n != forestTrees {
		t.Errorf("%d trees are whole, want %d", n, forestTrees)
	}

	// A tree is felled; then the migration runs again.
	must(`UPDATE object_refresh SET available_quantity = 0, last_refresh_at = now()
	       WHERE object_id = (SELECT object_id FROM object_refresh WHERE gather_item = 'log' AND available_quantity = 6 ORDER BY object_id LIMIT 1)`)
	full := number(`SELECT count(*) FROM object_refresh WHERE gather_item = 'log' AND available_quantity = 6`)
	must(forestSQL(t, "up"))
	if n := number(planted); n != forestTrees {
		t.Errorf("after a rerun: %d trees, want %d", n, forestTrees)
	}
	if n := number(`SELECT count(*) FROM object_refresh WHERE gather_item = 'log' AND available_quantity = 6`); n != full {
		t.Errorf("after a rerun: %d full trees, want %d", n, full)
	}

	// What is made from logs came later, and goes first (LLM-1528b).
	must(sawSQL(t, "goods down"))
	must(`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES ('019d0000-0000-7000-8000-000000001527', 'Woodsman', 'test-woodsman', 0, 0)`)
	must(`INSERT INTO actor_inventory (actor_id, item_kind, quantity) VALUES ('019d0000-0000-7000-8000-000000001527', 'log', 1)`)
	if err := exec(forestSQL(t, "down")); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("the down with a log in a pack: err = %v, want a refusal", err)
	}
	must(`DELETE FROM actor_inventory WHERE item_kind = 'log'`)
	must(forestSQL(t, "down"))
	if n := number(`SELECT (SELECT count(*) FROM asset WHERE name LIKE 'Forest %') + (SELECT count(*) FROM object_refresh WHERE gather_item = 'log')
	                     + (SELECT count(*) FROM item_kind WHERE name = 'log')`); n != 0 {
		t.Errorf("the down left %d rows", n)
	}
	if n := number(`SELECT count(*) FROM village_object WHERE id = $1`, forestRange); n != 1 {
		t.Error("the down took the range")
	}
}
