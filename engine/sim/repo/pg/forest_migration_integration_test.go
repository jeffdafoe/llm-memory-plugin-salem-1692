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
	forestRest  = 49                                     // and those of LLM-1527b-forest-rest
)

// forestSQL reads a file of the forest: "up" and "down" the first, "rest up" and "rest
// down" the second.
func forestSQL(t *testing.T, way string) string {
	t.Helper()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	file := "LLM-1527-forest_"
	if rest, isRest := strings.CutPrefix(way, "rest "); isRest {
		file, way = "LLM-1527b-forest-rest_", rest
	}
	b, err := os.ReadFile(filepath.Join(dir, file+way+".sql"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestIntegration_ForestCatalog: the 21 forest trees that the fixture's migrations
// left. Every look lies on its sheet, whole, and carries its stage; the sheet is as
// wide as the sway or the still looks need.
func TestIntegration_ForestCatalog(t *testing.T) {
	f := beforeThings(t, newFixture(t))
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
		if lies, ok := strings.CutSuffix(state, "felled"); ok { // LLM-1722
			look, want = lies, []string{"felled"}
		}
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
		want := 2*4 + 3*8 // four looks of a stump and of a felled tree, and eight for each other stage
		if strings.HasPrefix(name, "Forest Pine") || strings.HasPrefix(name, "Forest Hemlock") {
			want = 2*4 + 3*2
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
	f := beforeThings(t, newFixture(t))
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
		      ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`, sim.StartMapW, sim.StartMapH, land)
	}
	setLand()
	must(`INSERT INTO asset (id, name, category, is_obstacle, footprint_left, footprint_right, footprint_top)
	      VALUES ('84a2e5af-59c7-4484-b272-2c577afb2c76', 'Blue Archery Range', 'structure', true, 5, 5, 8) ON CONFLICT (id) DO NOTHING`)
	must(`INSERT INTO village_object (id, x, y, asset_id, display_name, placed_by, snapshot_gen)
	      VALUES ($1, -1392, -176, '84a2e5af-59c7-4484-b272-2c577afb2c76', '', 'wendy', 7)`, forestRange)

	// The first tree of the list is at (-2258, -1013): tile (-71, -32).
	wood := sim.StartArea().Index(-71, -32)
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

// TestIntegration_ForestRest: the other 49 trees go in beside the first 31, whole for the
// engine, and only where the range marks the village; one in the thick woods or on
// something else is refused, and then none is planted; a rerun plants nothing and leaves
// a felled tree felled; the down takes these 49 out and nothing else.
func TestIntegration_ForestRest(t *testing.T) {
	f := beforeThings(t, newFixture(t))
	ctx := t.Context()
	must := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql, args...); err != nil {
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
	refused := func(why, want string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, forestSQL(t, "rest up")); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: err = %v, want a refusal with %q", why, err, want)
		}
	}
	const (
		trees = `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name LIKE 'Forest %'`
		// The first 31 as they are, down to when each was felled.
		first = `SELECT count(*) || md5(string_agg(to_jsonb(o)::text || (to_jsonb(r) - 'id')::text, '' ORDER BY o.id))
		           FROM village_object o JOIN object_refresh r ON r.object_id = o.id
		          WHERE o.id::text BETWEEN '019e5f00-c401-7a10-9e00-000015271050' AND '019e5f00-c401-7a10-9e00-000015271080'`
	)
	if n := number(trees); n != 0 {
		t.Fatalf("%d trees in a village without the range", n)
	}

	land := terrainBlob(sim.TerrainDarkGrass)
	setLand := func() {
		must(`INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)
		      ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`, sim.StartMapW, sim.StartMapH, land)
	}
	setLand()
	must(`INSERT INTO asset (id, name, category, is_obstacle, footprint_left, footprint_right, footprint_top)
	      VALUES ('84a2e5af-59c7-4484-b272-2c577afb2c76', 'Blue Archery Range', 'structure', true, 5, 5, 8) ON CONFLICT (id) DO NOTHING`)
	must(`INSERT INTO village_object (id, x, y, asset_id, display_name, placed_by, snapshot_gen)
	      VALUES ($1, -1392, -176, '84a2e5af-59c7-4484-b272-2c577afb2c76', '', 'wendy', 7)`, forestRange)
	must(forestSQL(t, "up"))
	must(`UPDATE object_refresh SET snapshot_gen = 5`)
	var before string
	if err := f.Pool.QueryRow(ctx, first).Scan(&before); err != nil {
		t.Fatal(err)
	}

	// Number 1 is at (-2447, -3926): tile (-77, -123). Someone stands there.
	wood := sim.StartArea().Index(-77, -123)
	land[wood+1] = sim.TerrainThickWoods
	setLand()
	refused("a tree beside the thick woods", "open grass")
	land[wood+1] = sim.TerrainDarkGrass
	land[wood] = sim.TerrainDirt
	setLand()
	refused("a tree on a road", "open grass")
	land[wood] = sim.TerrainDarkGrass
	land[wood+sim.StartMapW] = sim.TerrainShallowWater
	setLand()
	refused("water on the tile south of a tree", "open grass")
	land[wood+sim.StartMapW] = sim.TerrainDarkGrass
	setLand()
	must(`UPDATE village_object SET x = -2447, y = -3926 + 8 * 32 WHERE id = $1`, forestRange)
	refused("a tree in a building's footprint", "something stands")
	must(`UPDATE village_object SET x = -1392, y = -176 WHERE id = $1`, forestRange)
	must(`UPDATE asset_state SET state = 'gone' WHERE state = 'growth-1' AND asset_id = '019e5f00-c401-7a10-9e00-000001527019'`)
	refused("a birch without the look of a stump", "with a look")
	must(`UPDATE asset_state SET state = 'growth-1' WHERE state = 'gone' AND asset_id = '019e5f00-c401-7a10-9e00-000001527019'`)
	if n := number(trees); n != forestTrees {
		t.Fatalf("after the refusals: %d trees, want %d", n, forestTrees)
	}
	must(`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES ('019d0000-0000-7000-8000-000000001527', 'Woodsman', 'test-woodsman', -77, -123)`)

	must(forestSQL(t, "rest up"))
	if n := number(trees); n != forestTrees+forestRest {
		t.Fatalf("%d trees, want %d", n, forestTrees+forestRest)
	}
	const whole = `SELECT count(*) FROM village_object o JOIN object_refresh r ON r.object_id = o.id
	                 JOIN asset a ON a.id = o.asset_id JOIN asset_state s ON s.asset_id = a.id AND s.state = o.current_state
	                WHERE o.id::text BETWEEN '019e5f00-c401-7a10-9e00-000015271001' AND '019e5f00-c401-7a10-9e00-000015271049'
	                  AND o.placed_by = 'home' AND o.snapshot_gen = 7 AND r.snapshot_gen = 5 AND o.owner_actor_id IS NULL
	                  AND a.name LIKE 'Forest ' || CASE o.display_name WHEN 'White Pine' THEN 'Pine' WHEN 'Red Oak' THEN 'Oak' WHEN 'Sugar Maple' THEN 'Maple'
	                                                                   WHEN 'White Ash' THEN 'Ash' WHEN 'Paper Birch' THEN 'Birch' ELSE o.display_name END || '%'
	                  AND o.loiter_offset_x = 0 AND o.loiter_offset_y = 0 AND r.gather_item = 'log' AND r.max_quantity = 6
	                  AND r.attribute IS NULL AND r.amount = 0 AND r.refresh_mode = 'periodic' AND r.refresh_period_hours = 672
	                  AND CASE o.current_state WHEN 'growth-4' THEN r.available_quantity = 6 AND r.last_refresh_at IS NULL
	                      ELSE r.available_quantity = 0 AND o.current_state = 'growth-' || (1 + floor(extract(epoch FROM now() - r.last_refresh_at) / 3600 / 224)) END`
	if n := number(whole); n != forestRest {
		t.Errorf("%d trees are whole, want %d", n, forestRest)
	}
	// Which of the three of a kind: a white pine, a chestnut, an ash.
	if n := number(`SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id
	                 WHERE (o.id::text, a.name) IN (('019e5f00-c401-7a10-9e00-000015271001', 'Forest Pine 2'),
	                       ('019e5f00-c401-7a10-9e00-000015271020', 'Forest Chestnut 3'), ('019e5f00-c401-7a10-9e00-000015271025', 'Forest Ash'))`); n != 3 {
		t.Errorf("%d of 3 trees are the ones the layout names", n)
	}
	for stage, want := range map[string]int{"growth-1": 3, "growth-2": 2, "growth-3": 1, "growth-4": 43} {
		if n := number(`SELECT count(*) FROM village_object WHERE current_state = $1
		                   AND id::text BETWEEN '019e5f00-c401-7a10-9e00-000015271001' AND '019e5f00-c401-7a10-9e00-000015271049'`, stage); n != want {
			t.Errorf("%d trees at %s, want %d", n, stage, want)
		}
	}
	if n := number(`SELECT count(*) FROM actor WHERE llm_memory_agent = 'test-woodsman' AND current_x = -77 AND current_y = -122`); n != 1 {
		t.Error("the man on the first tree's tile did not step south of it")
	}

	// A tree is felled; then the migration runs again.
	must(`UPDATE object_refresh SET available_quantity = 0, last_refresh_at = now() WHERE object_id = '019e5f00-c401-7a10-9e00-000015271001'`)
	must(forestSQL(t, "rest up"))
	if n := number(trees); n != forestTrees+forestRest {
		t.Errorf("after a rerun: %d trees, want %d", n, forestTrees+forestRest)
	}
	if n := number(`SELECT available_quantity FROM object_refresh WHERE object_id = '019e5f00-c401-7a10-9e00-000015271001'`); n != 0 {
		t.Errorf("after a rerun the felled tree holds %d logs", n)
	}

	must(forestSQL(t, "rest down"))
	var after string
	if err := f.Pool.QueryRow(ctx, first).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("the first trees changed: %s, were %s", after, before)
	}
	if n := number(trees); n != forestTrees {
		t.Errorf("after the down: %d trees, want %d", n, forestTrees)
	}
	if n := number(`SELECT (SELECT count(*) FROM asset WHERE name LIKE 'Forest %') + (SELECT count(*) FROM item_kind WHERE name = 'log')
	                     + (SELECT count(*) FROM village_object WHERE id = $1)`, forestRange); n != 21+1+1 {
		t.Errorf("the down took more than the trees: %d rows left of 23", n)
	}
	must(forestSQL(t, "rest up")) // and up again
	if n := number(trees); n != forestTrees+forestRest {
		t.Errorf("up after the down: %d trees, want %d", n, forestTrees+forestRest)
	}
}

// TestIntegration_ForestOutlivesACheckpoint: in the order of the live village. The engine
// has saved the first trees and the sawmill on the range's place before the other 49 come;
// it loads all 80, and its next saves keep them, their stages and their logs.
func TestIntegration_ForestOutlivesACheckpoint(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedArcheryRange(t, f)
	apply := func(sql string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	loadAndSave := func() {
		t.Helper()
		w := loadBuryingWorld(ctx, t, f)
		if err := SaveWorld(ctx, NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
			t.Fatalf("SaveWorld: %v", err)
		}
	}
	generation := func() int { return buryingCount(t, f, `SELECT max(snapshot_gen) FROM object_refresh`) }
	apply(forestSQL(t, "up"))
	apply(sawSQL(t, "up"))
	planted := generation()
	loadAndSave()
	loadAndSave()
	if saved := generation(); saved <= planted {
		t.Fatalf("the saves left the trees at generation %d, planted at %d", saved, planted)
	}
	apply(forestSQL(t, "rest up"))
	loadAndSave()
	loadAndSave()
	const kept = `SELECT count(*) FROM village_object o JOIN object_refresh r ON r.object_id = o.id
	               WHERE r.gather_item = 'log' AND (r.available_quantity = 6) = (o.current_state LIKE '%growth-4') AND r.available_quantity IN (0, 6)
	                 AND o.id::text BETWEEN '019e5f00-c401-7a10-9e00-0000152710' || $1 AND '019e5f00-c401-7a10-9e00-0000152710' || $2`
	if n := buryingCount(t, f, kept, "01", "49"); n != forestRest {
		t.Errorf("after two saves: %d of the new trees, want %d", n, forestRest)
	}
	if n := buryingCount(t, f, kept, "50", "80"); n != forestTrees {
		t.Errorf("after two saves: %d of the first trees, want %d", n, forestTrees)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM object_refresh WHERE gather_item = 'log' AND available_quantity = 6`); n != 25+43 {
		t.Errorf("after two saves: %d full trees, want 68", n)
	}

	// A tree that a man felled and left lies there over a restart, with its logs (LLM-1722).
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	up, err := os.ReadFile(filepath.Join(dir, "LLM-1722-felled-trees_up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	apply(string(up)) // the forest's own rerun above took its states out
	apply(`UPDATE village_object SET current_state = 'felled' WHERE id = '019e5f00-c401-7a10-9e00-000015271053'`)
	loadAndSave()
	loadAndSave()
	if n := buryingCount(t, f, `SELECT count(*) FROM village_object o JOIN object_refresh r ON r.object_id = o.id
		WHERE o.id = '019e5f00-c401-7a10-9e00-000015271053' AND o.current_state LIKE '%felled' AND r.available_quantity = 6`); n != 1 {
		t.Errorf("after two restarts the felled tree does not lie there with six logs")
	}
}

// TestIntegration_FelledTrees: every forest tree has a felled look for each look of its
// stump, with the stump's picture (LLM-1722). A rerun changes nothing. The down takes them
// out and stands a tree that lies there up again, whole; the up brings them back.
func TestIntegration_FelledTrees(t *testing.T) {
	f := beforeThings(t, newFixture(t))
	ctx := t.Context()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	run := func(way string) {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join(dir, "LLM-1722-felled-trees_"+way+".sql"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", way, err)
		}
	}
	read := func(sql string) (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(ctx, sql).Scan(&s); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return s
	}
	const felled = `SELECT count(*) || ' of ' || count(DISTINCT s.asset_id) || ' ' || coalesce(md5(string_agg(s.asset_id || s.state || s.src_x
		|| array(SELECT tag FROM asset_state_tag WHERE state_id = s.id ORDER BY tag)::text, ',' ORDER BY s.asset_id, s.state)), '')
		FROM asset_state s JOIN asset_state_tag t ON t.state_id = s.id AND t.tag = 'felled'`
	const like = `SELECT count(*)::text FROM asset_state s JOIN asset_state b ON b.asset_id = s.asset_id AND b.state = replace(s.state, 'felled', 'growth-1')
		WHERE s.state LIKE '%felled' AND (s.sheet, s.src_x, s.src_y, s.src_w, s.src_h) = (b.sheet, b.src_x, b.src_y, b.src_w, b.src_h)`
	first := read(felled)
	if !strings.HasPrefix(first, "84 of 21 ") || read(like) != "84" {
		t.Fatalf("felled looks: %s, %s with the stump's picture; want 84 of 21 trees, all", first, read(like))
	}
	run("up")
	if again := read(felled); again != first {
		t.Errorf("a rerun changed the looks: %s, before %s", again, first)
	}
	const tree = `'019e5f00-c401-7a10-9e00-000015271099'`
	if _, err := f.Pool.Exec(ctx, `INSERT INTO village_object (id, x, y, asset_id, current_state, display_name, placed_by, snapshot_gen)
		VALUES (`+tree+`, 100, 100, '019e5f00-c401-7a10-9e00-000001527001', 'winter-felled', 'White Pine', 'home', 7)`); err != nil {
		t.Fatal(err)
	}
	run("down")
	if got := read(felled); !strings.HasPrefix(got, "0 of 0") {
		t.Errorf("after the down: %s felled looks", got)
	}
	if got := read(`SELECT current_state FROM village_object WHERE id = ` + tree); got != "growth-4" {
		t.Errorf("after the down the tree that lay there is %q, want growth-4", got)
	}
	run("up")
	if again := read(felled); again != first {
		t.Errorf("down and up: %s, before %s", again, first)
	}
}
