package pg

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	sawRange   = "019d98b1-a1f4-79f9-b81c-cd98e3571c40" // the Archery Range's placement, the Sawmill's after
	sawArchery = "84a2e5af-59c7-4484-b272-2c577afb2c76"
	sawMill    = "7d0e4b52-1528-5a11-9c01-5a3711d00001"
	sawBridge  = "35c7f051-266c-42a9-8650-f4f7ad4dc6a6"
	sawLogs    = "7d0e4b52-1528-5b22-9c01-5a3711d00001"
	sawWalker  = "019d0000-0000-7000-8000-000000001528"
	sawLoafer  = "019d0000-0000-7000-8000-000000001529"
	sawNew     = `SELECT count(*) FROM asset WHERE category = 'sawmill' OR name = 'Sawmill'`
)

func sawSQL(t *testing.T, way string) string {
	t.Helper()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	file := "LLM-1528-sawmill_"
	if goods, isGoods := strings.CutPrefix(way, "goods "); isGoods {
		file, way = "LLM-1528b-lumber-goods_", goods
	}
	if half, isHalf := strings.CutPrefix(way, "half "); isHalf {
		file, way = "LLM-1669-sawmill-half-piles_", half
	}
	b, err := os.ReadFile(filepath.Join(dir, file+way+".sql"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustSaw(t *testing.T, f *integrationFixture, way string) {
	t.Helper()
	if way == "goods up" {
		mustSaw(t, f, "half down") // a fresh database has the stacks' later look (LLM-1669) already
	}
	if _, err := f.Pool.Exec(t.Context(), sawSQL(t, way)); err != nil {
		t.Fatalf("%s: %v", way, err)
	}
}

func sawCell(x, y int) int { return sim.StartArea().Index(x, y) }

// seedArcheryRange puts the Archery Range, the two ponds, the road between them and two
// men, one of them where the stream will come, into a fresh database.
func seedArcheryRange(t *testing.T, f *integrationFixture) (land []byte) {
	t.Helper()
	land = terrainBlob(sim.TerrainLightGrass)
	pond := func(x0, x1, y0, y1 int) {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				land[sawCell(x, y)] = sim.TerrainShallowWater
			}
		}
	}
	pond(-27, -16, -29, -20)
	pond(-22, -21, -19, -19)
	pond(-38, -12, -2, 18)
	pond(-21, -20, -3, -3)
	for x := -60; x <= 40; x++ {
		land[sawCell(x, -9)], land[sawCell(x, -8)] = sim.TerrainDirt, sim.TerrainDirt
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO asset (id, name, category, anchor_x, anchor_y, is_obstacle, footprint_left, footprint_right, footprint_top, door_offset_x, door_offset_y, render_scale)
		  VALUES ($1, 'Blue Archery Range', 'structure', 0.5, 0.9, true, 5, 5, 8, 3, 0, 2)`, []any{sawArchery}},
		{`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h)
		  VALUES ($1, 'default', '/tilesets/tiny-swords/buildings/blue/Archery.png', 0, 0, 192, 256)`, []any{sawArchery}},
		{`INSERT INTO asset (id, name, category, is_obstacle, is_passage, footprint_left, footprint_right, footprint_top)
		  VALUES ($1, 'Bridge', 'structure', false, true, 2, 2, 1) ON CONFLICT (id) DO NOTHING`, []any{sawBridge}},
		{`INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, snapshot_gen, placed_by)
		  VALUES ($1, -1383.95703125, -162.547607421875, $2, 'Archery Range', 'open', 7, 'wendy')`, []any{sawRange, sawArchery}},
		{`INSERT INTO structure (id, display_name, snapshot_gen) VALUES ($1, 'Archery Range', 9)`, []any{sawRange}},
		{`INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)
		  ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`, []any{sim.StartMapW, sim.StartMapH, land}},
		{`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES
		  ($1, 'Test Walker', 'test-walker', -10, -8), ($2, 'Test Loafer', 'test-loafer', -23, -13)`, []any{sawWalker, sawLoafer}},
	} {
		if _, err := f.Pool.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatalf("seed: %v\n%.200s", err, q.sql)
		}
	}
	seedBuryingWorldState(t, f)
	return land
}

// The Archery Range becomes the mill under its own id, a rerun changes nothing, and the
// down puts back every row and tile.
func TestSawmillMigration_Integration(t *testing.T) {
	f := newFixture(t)
	if n := buryingCount(t, f, sawNew); n != 4 {
		t.Fatalf("a village without the Archery Range: %d new assets, want 4", n)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM village_object`); n != 0 {
		t.Fatalf("a village without the Archery Range: %d things placed", n)
	}
	before := seedArcheryRange(t, f)
	rows := func() (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(t.Context(), `SELECT concat_ws(' ',
			(SELECT jsonb_agg(to_jsonb(o) - 'snapshot_gen' ORDER BY o.id) FROM village_object o),
			(SELECT jsonb_agg(to_jsonb(o) - 'snapshot_gen' ORDER BY o.id) FROM structure o),
			(SELECT to_jsonb(a) FROM asset a WHERE id = $1), (SELECT jsonb_agg(to_jsonb(s)) FROM asset_state s WHERE asset_id = $1))`, sawArchery).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	was := rows()
	first := ""
	for range 2 {
		mustSaw(t, f, "up")
		now := rows() + string(buryingLand(t, f))
		if first == "" {
			first = now
		}
		if now != first {
			t.Error("the rerun changed the village")
		}
	}
	for _, c := range []struct {
		what, sql string
		want      int
	}{
		{"the Archery Range or its art", `SELECT (SELECT count(*) FROM village_object WHERE display_name = 'Archery Range') + (SELECT count(*) FROM structure WHERE display_name = 'Archery Range') + (SELECT count(*) FROM asset WHERE id = '` + sawArchery + `')`, 0},
		{"the mill, with the Range's id", `SELECT count(*) FROM structure s JOIN village_object o ON o.id::text = s.id WHERE s.id = '` + sawRange + `' AND s.display_name = 'Sawmill' AND o.display_name = 'Sawmill' AND o.asset_id = '` + sawMill + `'`, 1},
		{"stacks in the yard, none with a name", `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.category = 'sawmill' AND o.display_name = ''`, 3},
		{"the bridge", `SELECT count(*) FROM village_object WHERE asset_id = '` + sawBridge + `'`, 1},
		{"day and night", `SELECT count(DISTINCT t.tag) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = '` + sawMill + `'`, 2},
		{"the man, out of the stream and on the road", `SELECT count(*) FROM actor WHERE id = '` + sawLoafer + `' AND current_x = -30 AND current_y = -8`, 1},
		{"the other man, where he was", `SELECT count(*) FROM actor WHERE id = '` + sawWalker + `' AND current_x = -10`, 1},
	} {
		if n := buryingCount(t, f, c.sql); n != c.want {
			t.Errorf("%s: %d, want %d", c.what, n, c.want)
		}
	}
	// The stream joins the ponds, three wide.
	after := buryingLand(t, f)
	for y := -18; y <= -4; y++ {
		wide := 0
		for x := -26; x <= -18; x++ {
			if after[sawCell(x, y)] == sim.TerrainShallowWater {
				wide++
			}
		}
		if wide != 3 {
			t.Errorf("the stream is %d wide at row %d, want 3", wide, y)
		}
	}

	mustSaw(t, f, "down")
	if got := rows(); got != was {
		t.Errorf("the down did not put the rows back:\n got %s\nwant %s", got, was)
	}
	if !bytes.Equal(buryingLand(t, f), before) {
		t.Error("the down did not put the land back")
	}
	if n := buryingCount(t, f, sawNew); n != 0 {
		t.Errorf("the down left %d assets", n)
	}
	mustSaw(t, f, "up")
}

// The engine's own save sweeps every row older than the newest generation.
func TestSawmillOutlivesACheckpoint_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedArcheryRange(t, f)
	for _, c := range []struct {
		way     string
		objects int
		name    string
	}{{"up", 5, "Sawmill"}, {"down", 1, "Archery Range"}} {
		mustSaw(t, f, c.way)
		for range 2 {
			w := loadBuryingWorld(ctx, t, f)
			if err := SaveWorld(ctx, NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
				t.Fatalf("SaveWorld: %v", err)
			}
		}
		if n := buryingCount(t, f, `SELECT count(*) FROM village_object`); n != c.objects {
			t.Errorf("after the %s and two saves: %d things, want %d", c.way, n, c.objects)
		}
		if n := buryingCount(t, f, `SELECT count(*) FROM structure WHERE display_name = $1`, c.name); n != 1 {
			t.Errorf("after the %s and two saves: %d structures named %s", c.way, n, c.name)
		}
	}
}

// Somebody from the village comes over the bridge, in at the steps, round the yard and
// behind the mill, and nobody walks through the mill, a stack or the water.
func TestAVillagerAtTheSawmill_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedArcheryRange(t, f)
	mustSaw(t, f, "up")
	w := loadBuryingWorld(ctx, t, f)
	walker := w.Actors[sawWalker]
	land := buryingLand(t, f)
	walk := func(what string, dest sim.MoveDestination) (last [2]int) {
		t.Helper()
		if _, err := sim.MoveActor(sawWalker, dest, false, time.Now().UTC()).Fn(w); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if walker.MoveIntent == nil || len(walker.MoveIntent.Path) == 0 {
			t.Fatalf("%s: no way there", what)
		}
		for _, p := range walker.MoveIntent.Path {
			x, y := p.X, p.Y
			bridge := x >= -25 && x <= -21 && (y == -9 || y == -8)
			if land[sawCell(x, y)] == sim.TerrainShallowWater && !bridge {
				t.Errorf("%s: the way goes through the water at (%d, %d)", what, x, y)
			}
			mill := x >= -32 && x <= -22 && y >= -18 && y <= -14 && [2]int{x, y} != [2]int{-29, -14}
			logs, boards, wood := x >= -38 && x <= -34 && (y == -16 || y == -15), x >= -35 && x <= -31 && (y == -11 || y == -10), x >= -41 && x <= -37 && (y == -12 || y == -11)
			if mill || logs || boards || wood {
				t.Errorf("%s: the way goes through a thing at (%d, %d)", what, x, y)
			}
			last = [2]int{x, y}
		}
		walker.Pos = walker.MoveIntent.Path[len(walker.MoveIntent.Path)-1]
		walker.MoveIntent = nil
		return last
	}
	if got := walk("in at the steps", sim.NewStructureEnterDestination(sawRange)); got != [2]int{-29, -14} {
		t.Errorf("the way in ends at %v, want the steps at (-29, -14)", got)
	}
	if _, err := sim.MoveToDestination(sawWalker, "Sawmill", nil, sim.RememberedPlaces{}, time.Now().UTC()).Fn(w); err != nil {
		t.Errorf("move_to by name: %v", err)
	}
	walker.MoveIntent = nil
	// The loading place, between the stacks, behind the mill, and home over the bridge.
	for _, c := range [][2]int{{-30, -12}, {-25, -11}, {-36, -13}, {-42, -14}, {-33, -19}, {-28, -8}, {-10, -9}} {
		walk(fmt.Sprintf("to %v", c), sim.NewPositionDestination(sim.TilePos{X: c[0], Y: c[1]}))
	}
}

// The goods, the stacks' looks and the boards in a repair. A fresh database has run the
// up already, without a sawmill: there a repair takes no boards and costs what it did.
func TestSawmillGoodsMigration_Integration(t *testing.T) {
	f := newFixture(t)
	check := func(when string, wants map[string]int) {
		t.Helper()
		for sql, want := range wants {
			if n := buryingCount(t, f, `SELECT count(*) FROM `+sql); n != want {
				t.Errorf("%s: %d of %s, want %d", when, n, sql, want)
			}
		}
	}
	const (
		boards   = `setting WHERE key = 'stall_boards_per_repair' AND value = '2'`
		dear     = `item_recipe WHERE output_item = 'business_repair' AND retail_price = 22`
		cheap    = `item_recipe WHERE output_item = 'business_repair' AND retail_price = 16`
		sawn     = `item_recipe WHERE output_item IN ('board', 'firewood') AND inputs = '[{"item": "log", "qty": 2}]'`
		looks    = `asset_state_tag t JOIN asset_state s ON s.id = t.state_id JOIN asset a ON a.id = s.asset_id WHERE a.category = 'sawmill' AND t.tag LIKE 'stock-%'`
		logPrice = `item_recipe WHERE output_item = 'log' AND wholesale_price = 2 AND retail_price = 3`
	)
	mustSaw(t, f, "half down") // back to the stacks as this file left them
	check("no sawmill", map[string]int{boards: 0, dear: 0, cheap: 1, sawn: 2, looks: 9, logPrice: 1})
	// The live village's firewood: made of nothing, and by nobody.
	if _, err := f.Pool.Exec(t.Context(), `UPDATE item_recipe SET output_qty = 1, rate_qty = 2, inputs = '[]', retail_price = 4 WHERE output_item = 'firewood'`); err != nil {
		t.Fatal(err)
	}
	seedArcheryRange(t, f)
	mustSaw(t, f, "up")
	for range 2 {
		mustSaw(t, f, "goods up")
		check("with the sawmill", map[string]int{boards: 1, dear: 1, sawn: 2, looks: 9, logPrice: 1,
			`item_recipe WHERE output_item = 'firewood' AND retail_price = 4`: 1})
	}
	// The building's own file, run again, leaves the stacks their looks.
	mustSaw(t, f, "up")
	check("part 1 again", map[string]int{looks: 9})
	// A setting or a price that somebody has changed since stays.
	for _, q := range []string{`UPDATE setting SET value = '1' WHERE key = 'stall_boards_per_repair'`, `UPDATE item_recipe SET retail_price = 5 WHERE output_item = 'board'`} {
		if _, err := f.Pool.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	mustSaw(t, f, "goods up")
	check("changed since", map[string]int{boards: 0, `setting WHERE key = 'stall_boards_per_repair' AND value = '1'`: 1,
		`item_recipe WHERE output_item = 'board' AND retail_price = 5`: 1})

	// The down takes only its own: a tag and a look that somebody else gave a stack stay.
	for _, q := range []string{
		`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h) SELECT asset_id, 'snowy', sheet, 0, 0, src_w, src_h FROM asset_state s JOIN asset a ON a.id = s.asset_id WHERE a.name = 'Log Stack' AND state = 'default'`,
		`INSERT INTO asset_state_tag (state_id, tag) SELECT s.id, 'day-active' FROM asset_state s WHERE s.state = 'snowy'`,
		`UPDATE village_object o SET current_state = CASE a.name WHEN 'Log Stack' THEN 'snowy' ELSE 'low' END FROM asset a WHERE a.id = o.asset_id AND a.category = 'sawmill'`,
	} {
		if _, err := f.Pool.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	mustSaw(t, f, "goods down")
	check("down", map[string]int{`asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.state = 'snowy'`: 1,
		`village_object WHERE current_state = 'snowy'`: 1, `village_object WHERE current_state IN ('low', 'empty')`: 0,
		`setting WHERE key = 'stall_boards_per_repair'`: 0, cheap: 1, sawn: 0, looks: 0,
		`item_kind WHERE name = 'board'`: 0, logPrice: 1, `item_recipe WHERE output_item = 'firewood' AND inputs = '[]'`: 1})
	mustSaw(t, f, "down")
	mustSaw(t, f, "up")
	mustSaw(t, f, "goods up")
	check("up again", map[string]int{boards: 1, dear: 1, looks: 9})
}

// The stacks' fourth look and their tags by tier (LLM-1669). The migration has run on the
// fresh database already.
func TestSawmillHalfPilesMigration_Integration(t *testing.T) {
	f := newFixture(t)
	looks := func() string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(t.Context(), `SELECT string_agg(a.name || ' ' || s.state || ' ' || s.src_x / s.src_w || ' ' || COALESCE(t.tag, '-'), E'\n' ORDER BY a.name, s.src_x, s.state, t.tag)
		  FROM asset a JOIN asset_state s ON s.asset_id = a.id LEFT JOIN asset_state_tag t ON t.state_id = s.id WHERE a.category = 'sawmill'`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	want := func(full, low, empty, half string) string {
		var lines []string
		for _, k := range [][3]string{{"Board Stack", "board", "8"}, {"Firewood Rick", "firewood", "12"}, {"Log Stack", "log", "6"}} {
			most := full
			if most == "" {
				most = k[2]
			}
			for i, look := range [][2]string{{"default", most}, {"low", low}, {"empty", empty}, {"half", half}} {
				if look[1] != "" {
					lines = append(lines, fmt.Sprintf("%s %s %d stock-%s-%s", k[0], look[0], i, k[1], look[1]))
				}
			}
		}
		return strings.Join(lines, "\n")
	}
	tiers, numbers := want("full", "low", "empty", "half"), want("", "1", "0", "")
	if got := looks(); got != tiers {
		t.Fatalf("fresh:\n%s\nwant:\n%s", got, tiers)
	}
	mustSaw(t, f, "half up")
	if got := looks(); got != tiers {
		t.Errorf("a second run:\n%s", got)
	}
	// A stack that stands half sold when the look goes.
	if _, err := f.Pool.Exec(t.Context(), `INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, entry_policy)
		SELECT $1, 0, 0, 'test', 'half', '', id, 'open' FROM asset WHERE name = 'Log Stack'`, sawLogs); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		mustSaw(t, f, "half down")
		if got := looks(); got != numbers {
			t.Errorf("down:\n%s\nwant:\n%s", got, numbers)
		}
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM village_object WHERE current_state = 'default' AND id = '`+sawLogs+`'`); n != 1 {
		t.Error("the stack that showed half is not full after the down")
	}
	mustSaw(t, f, "half up")
	if got := looks(); got != tiers {
		t.Errorf("up again:\n%s", got)
	}
	// Without the stacks it does nothing.
	if _, err := f.Pool.Exec(t.Context(), `DELETE FROM village_object WHERE id = $1`, sawLogs); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Pool.Exec(t.Context(), `DELETE FROM asset WHERE category = 'sawmill'`); err != nil {
		t.Fatal(err)
	}
	mustSaw(t, f, "half up")
	mustSaw(t, f, "half down")
	if n := buryingCount(t, f, `SELECT count(*) FROM asset_state WHERE state = 'half' AND sheet LIKE '%sawmill%'`); n != 0 {
		t.Errorf("%d looks without a sawmill", n)
	}
}
