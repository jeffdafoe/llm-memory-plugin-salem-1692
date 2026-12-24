package pg

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	lotsMansion = "019d98b1-0a77-7f6b-81ee-39fd9350f62f"
	lotsCastle  = "fa40c8ce-1494-480c-b7b8-7314ff068c3d"
	lotsGate    = "019d98c9-a0f8-72fc-94b7-208641bcbf13"
	lotsWalker  = "019d0000-0000-7000-8000-000000001556"
	lotsDuck    = "019d0000-0000-7000-8000-000000001557"
	lotsLoafer  = "019d0000-0000-7000-8000-000000001558"
	lotsDuck2   = "019d0000-0000-7000-8000-000000001559"
	lotsStakes  = 16
	lotsGround  = 314
	lotsCleared = 193
)

// The four lots' top left tiles, and the four bushes that stand between them.
var (
	houseLots  = [][2]int{{67, 25}, {79, 25}, {67, 39}, {79, 39}}
	lotsBushes = []string{"019d98b3-84e4-73bb-8f13-d33c05638f0f", "019d98b3-a85d-72eb-9faf-ad3e6642c71b",
		"019d98b5-1e22-7aae-87be-d1afb0cb7241", "019d98b5-0313-731f-a0f2-93edb758b3dd"}
)

func lotsSQL(t *testing.T, way string) string {
	t.Helper()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "LLM-1556-house-lots_"+way+".sql"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func lotsCell(x, y int) int { return (y+sim.PadY)*sim.MapW + x + sim.PadX }

// lotsMoat is the tiles of the moat, by the migration; live, that is checked by it.
func lotsMoat(t *testing.T) (tiles [][2]int) {
	t.Helper()
	for _, m := range regexp.MustCompile(`\((\d+), (\d+), (\d+), true, \d\)`).FindAllStringSubmatch(lotsSQL(t, "up"), -1) {
		y, _ := strconv.Atoi(m[1])
		first, _ := strconv.Atoi(m[2])
		last, _ := strconv.Atoi(m[3])
		for x := first; x <= last; x++ {
			tiles = append(tiles, [2]int{x, y})
		}
	}
	if len(tiles) != 63 {
		t.Fatalf("the migration names %d tiles of moat, want 63", len(tiles))
	}
	return tiles
}

// seedMansion puts the Large Mansion, its moat, the river, the road, the gate, the
// bushes and birches, a duck on the moat and a man where a stake will come into a
// fresh database, as the live village has them.
func seedMansion(t *testing.T, f *integrationFixture) (land []byte) {
	t.Helper()
	ctx := t.Context()
	land = terrainBlob(sim.TerrainLightGrass)
	for x := 40; x <= 120; x++ {
		land[lotsCell(x, 21)], land[lotsCell(x, 22)] = sim.TerrainDirt, sim.TerrainDirt
	}
	for y := 16; y <= 50; y++ {
		if y == 21 || y == 22 {
			continue // the bridge
		}
		land[lotsCell(63, y)], land[lotsCell(64, y)], land[lotsCell(65, y)] = sim.TerrainShallowWater, sim.TerrainDeepWater, sim.TerrainShallowWater
	}
	for _, at := range lotsMoat(t) {
		land[lotsCell(at[0], at[1])] = sim.TerrainDeepWater
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO asset (id, name, category, anchor_x, anchor_y, is_obstacle, footprint_left, footprint_right, footprint_top, door_offset_x, door_offset_y, render_scale)
		  VALUES ($1, 'Blue Castle', 'structure', 0.5, 0.9, true, 10, 9, 11, 0, 0, 2)`, []any{lotsCastle}},
		{`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h)
		  VALUES ($1, 'default', '/tilesets/tiny-swords/buildings/blue/Castle.png', 0, 0, 320, 256)`, []any{lotsCastle}},
		{`INSERT INTO asset (id, name, category, is_obstacle) VALUES
		  ('6841e98c-4f59-4fff-b3dc-cfff6a222a44', 'High Stone Gate', 'fence', false),
		  ('db4b428c-9ab6-4457-85fb-3f85fe86c946', 'Raspberry Bush', 'bush', false),
		  ('67e5be5e-d955-4d6b-b119-ad40f0c51f5e', 'Raspberry Bush 2', 'bush', false),
		  ('e6ac2605-cd55-484b-ba4a-857686219df9', 'Raspberry Bush 3', 'bush', false),
		  ('1d013a1d-95c3-4d17-86e4-be18ea733528', 'Birch Tree', 'tree', true),
		  ('e5f00663-97a0-44e8-9aa5-75149dde0c5c', 'Birch Tree 2', 'tree', true) ON CONFLICT (id) DO NOTHING`, nil},
		{`INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, snapshot_gen, placed_by) VALUES
		  ($1, 2441.7158203125, 1145.71569824219, $2, 'Large Mansion', 'open', 7, 'wendy'),
		  ($3, 2472.36132812, 1219.01269531, '6841e98c-4f59-4fff-b3dc-cfff6a222a44', '', 'closed', 7, 'wendy'),
		  ($4, 2208.87036132812, 1171.31384277344, 'e6ac2605-cd55-484b-ba4a-857686219df9', 'Raspberry Bush', 'closed', 7, 'wendy'),
		  ($5, 2269.12133789062, 1171.31384277344, '67e5be5e-d955-4d6b-b119-ad40f0c51f5e', 'Raspberry Bush', 'closed', 7, 'wendy'),
		  ($6, 2592.97119140625, 1172.15087890625, 'db4b428c-9ab6-4457-85fb-3f85fe86c946', 'Raspberry Bush', 'closed', 7, 'wendy'),
		  ($7, 2650.71166992188, 1161.27221679688, 'e6ac2605-cd55-484b-ba4a-857686219df9', 'Raspberry Bush', 'closed', 7, 'wendy'),
		  ('019d98b4-a16c-73c3-a664-b1859a13b940', 2159.06689453125, 1150.81982421875, '1d013a1d-95c3-4d17-86e4-be18ea733528', '', 'closed', 7, 'wendy'),
		  ('019d98b4-c182-7956-91e0-7f2af08ec78c', 2702.59423828125, 1180.51904296875, 'e5f00663-97a0-44e8-9aa5-75149dde0c5c', '', 'closed', 7, 'wendy')`,
			[]any{lotsMansion, lotsCastle, lotsGate, lotsBushes[0], lotsBushes[1], lotsBushes[2], lotsBushes[3]}},
		{`INSERT INTO refresh_attribute (name, display_label, sort_order) VALUES ('hunger', 'Hunger', 1) ON CONFLICT DO NOTHING`, nil},
		{`INSERT INTO object_refresh (object_id, attribute, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, gather_item, snapshot_gen)
		  SELECT id, 'hunger', -1, 3, 3, 'periodic', 24, 'raspberries', 7 FROM village_object WHERE display_name = 'Raspberry Bush'`, nil},
		{`INSERT INTO structure (id, display_name, snapshot_gen) VALUES ($1, 'Large Mansion', 9)`, []any{lotsMansion}},
		{`INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)
		  ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`, []any{sim.MapW, sim.MapH, land}},
		{`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES
		  ($1, 'Test Walker', 'test-walker', 50, 22), ($2, 'Duck', NULL, 80, 38), ($3, 'Test Loafer', 'test-loafer', 76, 48), ($4, 'Duck', NULL, 76, 22)`, []any{lotsWalker, lotsDuck, lotsLoafer, lotsDuck2}},
	} {
		if _, err := f.Pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("seed: %v\n%.200s", err, q.sql)
		}
	}
	seedBuryingWorldState(t, f)
	return land
}

func mustLots(t *testing.T, f *integrationFixture, way string) {
	t.Helper()
	if _, err := f.Pool.Exec(t.Context(), lotsSQL(t, way)); err != nil {
		t.Fatalf("%s: %v", way, err)
	}
}

// The mansion and its moat go, the lots come, a rerun changes nothing, and the down
// puts back every row and tile.
func TestHouseLotsMigration_Integration(t *testing.T) {
	f := newFixture(t)
	const catalog = `SELECT count(*) FROM asset WHERE category = 'survey'`
	const placed = `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.category = 'survey'`
	// The template ran the up with no mansion: the catalog, and nothing placed.
	if n := buryingCount(t, f, catalog); n != 4 {
		t.Fatalf("a village without the mansion: %d new assets, want 4", n)
	}
	if n := buryingCount(t, f, placed); n != 0 {
		t.Fatalf("a village without the mansion: %d stakes placed", n)
	}

	before := seedMansion(t, f)
	rows := func() (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(t.Context(), `SELECT concat_ws(' ',
			(SELECT jsonb_agg(to_jsonb(o) - 'snapshot_gen' ORDER BY o.id) FROM village_object o),
			(SELECT jsonb_agg(to_jsonb(o) - 'snapshot_gen' ORDER BY o.id) FROM structure o),
			(SELECT jsonb_agg(to_jsonb(r) ORDER BY r.id) FROM object_refresh r),
			(SELECT to_jsonb(a) FROM asset a WHERE id = $1), (SELECT jsonb_agg(to_jsonb(s)) FROM asset_state s WHERE asset_id = $1))`, lotsCastle).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	was := rows()
	var first string
	for _, run := range []string{"first run", "rerun"} {
		mustLots(t, f, "up")
		now := rows() + string(buryingLand(t, f))
		if first == "" {
			first = now
		}
		if now != first {
			t.Error("the rerun changed the village")
		}
		if n := buryingCount(t, f, placed); n != lotsStakes {
			t.Errorf("%s: %d stakes, want %d", run, n, lotsStakes)
		}
	}
	for _, c := range []struct {
		what, sql string
		want      int
	}{
		{"the mansion", `SELECT (SELECT count(*) FROM village_object WHERE display_name = 'Large Mansion') + (SELECT count(*) FROM structure WHERE display_name = 'Large Mansion')`, 0},
		{"the Blue Castle", `SELECT (SELECT count(*) FROM asset WHERE name = 'Blue Castle') + (SELECT count(*) FROM asset_state WHERE asset_id = '` + lotsCastle + `')`, 0},
		{"a named place at the gate", `SELECT count(*) FROM structure s JOIN village_object o ON o.id::text = s.id WHERE s.id = '` + lotsGate + `' AND s.display_name = 'House Lots' AND o.display_name = 'House Lots' AND floor(o.y / 32) = 23`, 1},
		{"stakes with a name, which villagers would take for a place", `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.category = 'survey' AND o.display_name IS DISTINCT FROM ''`, 0},
		{"lots", `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name = 'Survey Post'`, len(houseLots)},
		{"tiles changed", `SELECT count(*) FROM llm1556_ground`, lotsGround},
		{"season looks", `SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id JOIN asset a ON a.id = s.asset_id WHERE a.category = 'survey' AND t.tag = 'season-' || s.state`, 12},
		{"the duck, on the river", `SELECT count(*) FROM actor WHERE id = '` + lotsDuck + `' AND current_x = 63 AND current_y = 38`, 1},
		{"the duck from the hole in the road, on the river and not on the bridge", `SELECT count(*) FROM actor WHERE id = '` + lotsDuck2 + `' AND current_x = 63 AND current_y = 24`, 1},
		{"the man, out of the stake", `SELECT count(*) FROM actor WHERE id = '` + lotsLoafer + `' AND current_x = 76 AND current_y = 49`, 1},
	} {
		if n := buryingCount(t, f, c.sql); n != c.want {
			t.Errorf("%s: %d, want %d", c.what, n, c.want)
		}
	}
	after := buryingLand(t, f)
	if n := bytes.Count(after, []byte{sim.TerrainCleared}); n != lotsCleared {
		t.Errorf("%d tiles of cleared ground on the map, want %d", n, lotsCleared)
	}
	for y := 16; y <= 50; y++ {
		for x := 60; x <= 100; x++ {
			b, old := after[lotsCell(x, y)], before[lotsCell(x, y)]
			if x <= 65 && b != old {
				t.Errorf("river tile (%d, %d) went from %d to %d", x, y, old, b)
			}
			if x > 65 && (b == sim.TerrainShallowWater || b == sim.TerrainDeepWater) {
				t.Errorf("water is left at (%d, %d)", x, y)
			}
		}
	}

	mustLots(t, f, "down")
	if got := rows(); got != was {
		t.Errorf("the down did not put the rows back:\n got %s\nwant %s", got, was)
	}
	if !bytes.Equal(buryingLand(t, f), before) {
		t.Error("the down did not put the land back")
	}
	if n := buryingCount(t, f, catalog); n != 0 {
		t.Errorf("the down left %d assets", n)
	}
	mustLots(t, f, "up")
}

// LLM-1526 grew the map in the west and the north. On the map from before it the lots
// must land on the same place of the village too.
func TestHouseLotsOnTheOldMap_Integration(t *testing.T) {
	f := newFixture(t)
	land := seedMansion(t, f)
	const w, h, padX, padY = 220, 180, 60, 112
	var old []byte
	for y := range h {
		start := (y+sim.PadY-padY)*sim.MapW + sim.PadX - padX
		old = append(old, land[start:start+w]...)
	}
	if _, err := f.Pool.Exec(t.Context(), `UPDATE village_terrain SET width = $1, height = $2, data = $3`, w, h, old); err != nil {
		t.Fatal(err)
	}
	mustLots(t, f, "up")
	got := buryingLand(t, f)
	for _, c := range []struct {
		x, y int
		want byte
	}{{70, 29, sim.TerrainCleared}, {84, 43, sim.TerrainCleared}, {77, 30, sim.TerrainDirt}, {87, 30, sim.TerrainCleared}, {64, 30, sim.TerrainDeepWater}} {
		if b := got[(c.y+padY)*w+c.x+padX]; b != c.want {
			t.Errorf("tile (%d, %d) is %d, want %d", c.x, c.y, b, c.want)
		}
	}
	mustLots(t, f, "down")
	if !bytes.Equal(buryingLand(t, f), old) {
		t.Error("the down did not put the old land back")
	}
}

// A house that stands beside the site, with a part of it on the site's edge and none on
// a lot, was there before: the up leaves it, and the down does not take it for new.
func TestHouseLotsBesideAnOldHouse_Integration(t *testing.T) {
	f := newFixture(t)
	seedMansion(t, f)
	if tag, err := f.Pool.Exec(t.Context(), `INSERT INTO village_object (x, y, asset_id, display_name) SELECT 2064, 1456, id, '' FROM asset WHERE name = 'House South (Small)'`); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("the house: %v, %d rows", err, tag.RowsAffected())
	}
	mustLots(t, f, "up")
	if n := buryingCount(t, f, `SELECT count(*) FROM llm1556_removed WHERE what = 'stays'`); n != 7 {
		t.Errorf("%d things stay, want the house, four bushes and two birches", n)
	}
	mustLots(t, f, "down")
}

// The engine's own save sweeps every row older than the newest generation.
func TestHouseLotsOutliveACheckpoint_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedMansion(t, f)
	for _, c := range []struct {
		way     string
		objects int
		name    string
	}{{"up", 7 + lotsStakes, "House Lots"}, {"down", 8, "Large Mansion"}} {
		mustLots(t, f, c.way)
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

func TestHouseLotsMigrationRefuses_Integration(t *testing.T) {
	const post = `(SELECT o.id FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name = 'Survey Post' ORDER BY o.id LIMIT 1)`
	setTile := func(x, y, to int) string {
		return fmt.Sprintf(`UPDATE village_terrain SET data = set_byte(data, (%d + height - 68) * width + %d + width - 160, %d)`, y, x, to)
	}
	for _, c := range []struct{ name, way, change, want string }{
		{"the mansion moved", "up", `UPDATE village_object SET x = x + 64 WHERE id = '` + lotsMansion + `'`, "not where it stood"},
		{"the gate moved", "up", `UPDATE village_object SET y = y + 64 WHERE id = '` + lotsGate + `'`, "High Stone Gate is not where"},
		{"someone lives there", "up", `UPDATE actor SET home_structure_id = '` + lotsMansion + `' WHERE id = '` + lotsWalker + `'`, "lives, works or is in it"},
		{"a second castle", "up", `INSERT INTO village_object (x, y, asset_id) VALUES (0, 0, '` + lotsCastle + `')`, "more on it"},
		{"a tent on a lot", "up", `INSERT INTO village_object (x, y, asset_id) VALUES (2240, 1360, 'db4b428c-9ab6-4457-85fb-3f85fe86c946')`, "stand on the site"},
		{"a thing in the middle of the lane", "up", `INSERT INTO village_object (x, y, asset_id) VALUES (2480, 1168, 'db4b428c-9ab6-4457-85fb-3f85fe86c946')`, "stand on the site"},
		{"a house beside a lot that reaches onto it", "up", `INSERT INTO village_object (x, y, asset_id) SELECT 2896, 1008, id FROM asset WHERE name = 'House West (Medium)'`, "stand on the site"},
		{"a pond on a lot", "up", setTile(70, 43, 5), "not dry land"},
		{"a moat already filled", "up", setTile(66, 24, 2), "not the moat"},
		{"a map of another size", "up", `UPDATE village_terrain SET width = 180, height = 220`, "not one this knows"},
		{"a stake moved", "down", `UPDATE village_object SET x = x + 1 WHERE id = ` + post, "as the up put them"},
		{"the gate moved again", "down", `UPDATE village_object SET x = x + 1 WHERE id = '` + lotsGate + `'`, "as the up put them"},
		{"a lot has an owner", "down", `UPDATE village_object SET owner_actor_id = '` + lotsWalker + `' WHERE id = ` + post, "a lot has an owner"},
		{"a house on a lot", "down", `INSERT INTO village_object (x, y, asset_id) SELECT 2288, 1008, id FROM asset WHERE name = 'House West (Medium)'`, "stand on the site"},
		{"a house on a southern lot", "down", `INSERT INTO village_object (x, y, asset_id) SELECT 2672, 1456, id FROM asset WHERE name = 'House West (Medium)'`, "stand on the site"},
		{"a bush moved onto a lot", "down", `UPDATE village_object SET y = 1360 WHERE id = '` + lotsBushes[0] + `'`, "stand on the site"},
		{"a stake elsewhere", "down", `INSERT INTO village_object (x, y, asset_id) SELECT 0, 0, id FROM asset WHERE name = 'Survey Stake 1'`, "use its assets"},
		{"cleared ground elsewhere", "down", setTile(0, 0, 9), "cleared ground elsewhere"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()
			seedMansion(t, f)
			if c.way == "down" {
				mustLots(t, f, "up")
			}
			if tag, err := f.Pool.Exec(ctx, c.change); err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("change: %v, %d rows", err, tag.RowsAffected())
			}
			const state = `SELECT md5(concat((SELECT jsonb_agg(o ORDER BY o.id) FROM village_object o), (SELECT jsonb_agg(a ORDER BY a.id) FROM actor a), (SELECT data FROM village_terrain)))`
			var before, after string
			if err := f.Pool.QueryRow(ctx, state).Scan(&before); err != nil {
				t.Fatal(err)
			}
			_, err := f.Pool.Exec(ctx, lotsSQL(t, c.way))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			// The failed script left its transaction open on that connection only.
			f.Pool.Reset()
			if err := f.Pool.QueryRow(ctx, state).Scan(&after); err != nil {
				t.Fatal(err)
			}
			if before != after {
				t.Error("a refused run changed the village")
			}
		})
	}
}

// A villager who names the place comes from the road to the lane; one can walk over
// every lot; and every bush can be reached and picked, from the side of the lots too.
func TestAVillagerAtTheHouseLots_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedMansion(t, f)
	mustLots(t, f, "up")
	w := loadBuryingWorld(ctx, t, f)
	walker := w.Actors[lotsWalker]
	at := func(x, y int) sim.Position { return sim.VillageTile{X: x, Y: y}.Grid() }
	// path sets the walker off to dest and gives the tiles of his way.
	path := func(what string, dest sim.MoveDestination) []sim.Position {
		t.Helper()
		if _, err := sim.MoveActor(lotsWalker, dest, false, time.Now().UTC()).Fn(w); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if walker.MoveIntent == nil || len(walker.MoveIntent.Path) == 0 {
			t.Fatalf("%s: no way there", what)
		}
		p := walker.MoveIntent.Path
		walker.MoveIntent = nil
		return p
	}

	for _, name := range []string{"House Lots", "the house lots", lotsGate} {
		if _, err := sim.MoveToDestination(lotsWalker, name, nil, sim.RememberedPlaces{}, time.Now().UTC()).Fn(w); err != nil {
			t.Fatalf("move_to %q: %v", name, err)
		}
		if walker.MoveIntent == nil || len(walker.MoveIntent.Path) == 0 {
			t.Fatalf("move_to %q set no walk", name)
		}
		end := walker.MoveIntent.Path[len(walker.MoveIntent.Path)-1]
		if x, y := end.X-sim.PadX, end.Y-sim.PadY; x < 77 || x > 79 || y < 26 || y > 28 {
			t.Errorf("move_to %q ends at tile (%d, %d), not in the lane", name, x, y)
		}
		walker.MoveIntent = nil
	}

	for _, lot := range houseLots {
		walker.Pos = at(60, 22)
		path(fmt.Sprintf("onto the lot at %v", lot), sim.NewPositionDestination(at(lot[0]+5, lot[1]+4)))
	}

	for i, bush := range lotsBushes {
		walker.Pos = at(60, 22)
		p := path("to bush "+bush, sim.NewObjectVisitDestination(sim.VillageObjectID(bush)))
		walker.Pos = p[len(p)-1]
		// Where the walk ends, a berry bush answers and never a stake.
		if _, err := sim.Gather(lotsWalker, 1, time.Now().UTC()).Fn(w); err != nil {
			t.Fatalf("pick from bush %s at %+v: %v", bush, walker.Pos, err)
		}
		if n := walker.Inventory["raspberries"]; n != i+1 {
			t.Errorf("after bush %d: %d raspberries", i+1, n)
		}
	}
}

// The largest house of today fits on every lot, with all four built, and people get in
// from the road.
func TestTheLargestHouseFitsOnEveryLot_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedMansion(t, f)
	mustLots(t, f, "up")
	house := func(i int) string { return fmt.Sprintf("019d0000-0000-7000-8000-00000000200%d", i) }
	for i, lot := range houseLots {
		p := sim.VillageTile{X: lot[0] + 4, Y: lot[1] + 6}.Grid().Center()
		if tag, err := f.Pool.Exec(ctx, `INSERT INTO village_object (id, x, y, asset_id, placed_by, display_name, entry_policy)
			SELECT $1, $2, $3, id, '', 'House ' || $4::text, 'open' FROM asset WHERE name = 'House West (Medium)'`, house(i), p.X, p.Y, strconv.Itoa(i)); err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("house %d: %v, %d rows", i, err, tag.RowsAffected())
		}
		if _, err := f.Pool.Exec(ctx, `INSERT INTO structure (id, display_name) VALUES ($1, 'House ' || $2::text)`, house(i), strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	w := loadBuryingWorld(ctx, t, f)
	walker := w.Actors[lotsWalker]
	for i, lot := range houseLots {
		obj := w.VillageObjects[sim.VillageObjectID(house(i))]
		a, base := w.Assets[obj.AssetID], obj.Pos.Tile()
		left, right := base.X-a.FootprintLeft-sim.PadX, base.X+a.FootprintRight-sim.PadX
		top, bottom := base.Y-a.FootprintTop-sim.PadY, base.Y+a.FootprintBottom-sim.PadY
		if left <= lot[0] || right >= lot[0]+9 || top <= lot[1] || bottom >= lot[1]+8 {
			t.Errorf("lot %v: the house takes tiles (%d, %d) to (%d, %d), with no yard on some side", lot, left, top, right, bottom)
		}
		if _, err := sim.MoveActor(lotsWalker, sim.NewStructureEnterDestination(sim.StructureID(house(i))), false, time.Now().UTC()).Fn(w); err != nil {
			t.Fatalf("into house %d: %v", i, err)
		}
		if walker.MoveIntent == nil || len(walker.MoveIntent.Path) == 0 {
			t.Fatalf("no way into house %d", i)
		}
		walker.MoveIntent = nil
	}
}
