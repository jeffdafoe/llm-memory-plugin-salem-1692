package pg

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	ciderMansion  = "019d98b1-5e4d-73fa-9fd3-21b119c37965"
	ciderBarracks = "1bcf0dbe-72e8-4b7a-8a0d-6b90d68f816e"
	ciderMill     = "2e739404-6b32-573a-b431-b9bc4314ca06"
	ciderWalker   = "019d0000-0000-7000-8000-000000001561"
	ciderLoafer   = "019d0000-0000-7000-8000-000000001562"
	ciderNew      = `SELECT count(*) FROM asset WHERE category = 'cider-mill' OR name = 'Cider Mill'`
)

func ciderSQL(t *testing.T, way string) string {
	t.Helper()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "LLM-1561-cider-mill_"+way+".sql"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustCider(t *testing.T, f *integrationFixture, way string) {
	t.Helper()
	if _, err := f.Pool.Exec(t.Context(), ciderSQL(t, way)); err != nil {
		t.Fatalf("%s: %v", way, err)
	}
}

// seedCiderMansion puts the Mansion, the river with its bridge and the street from it,
// and two men, one of them where the press will come, into a fresh database.
func seedCiderMansion(t *testing.T, f *integrationFixture) (land []byte) {
	t.Helper()
	land = terrainBlob(sim.TerrainLightGrass)
	cell := func(x, y int) int { return (y+sim.PadY)*sim.StartMapW + x + sim.PadX }
	for y := -30; y <= 30; y++ {
		if y != 5 && y != 6 {
			land[cell(62, y)], land[cell(63, y)] = sim.TerrainShallowWater, sim.TerrainDeepWater
		}
	}
	for x := 50; x <= 73; x++ {
		land[cell(x, 5)], land[cell(x, 6)] = sim.TerrainCobblestone, sim.TerrainCobblestone
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO asset (id, name, category, anchor_x, anchor_y, is_obstacle, footprint_left, footprint_right, footprint_top, door_offset_x, door_offset_y, render_scale)
		  VALUES ($1, 'Blue Barracks', 'structure', 0.5, 0.9, true, 6, 5, 11, 0, 0, 2)`, []any{ciderBarracks}},
		{`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h)
		  VALUES ($1, 'default', '/tilesets/tiny-swords/buildings/blue/Barracks.png', 0, 0, 192, 256)`, []any{ciderBarracks}},
		{`INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, loiter_offset_x, loiter_offset_y, snapshot_gen, placed_by)
		  VALUES ($1, 2327.57958984375, 92.7640686035156, $2, 'Mansion', 'open', 0, 2, 7, 'wendy')`, []any{ciderMansion, ciderBarracks}},
		{`INSERT INTO structure (id, display_name, snapshot_gen) VALUES ($1, 'Mansion', 9)`, []any{ciderMansion}},
		{`INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)
		  ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`, []any{sim.StartMapW, sim.StartMapH, land}},
		{`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES
		  ($1, 'Test Walker', 'test-walker', 52, 5), ($2, 'Test Loafer', 'test-loafer', 73, 3)`, []any{ciderWalker, ciderLoafer}},
	} {
		if _, err := f.Pool.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatalf("seed: %v\n%.200s", err, q.sql)
		}
	}
	seedBuryingWorldState(t, f)
	return land
}

// The Mansion becomes the mill under its own id, a rerun changes nothing, and the down
// puts back every row and tile.
func TestCiderMillMigration_Integration(t *testing.T) {
	f := newFixture(t)
	// The template ran the up with no Mansion: the catalog, and nothing placed.
	if n := buryingCount(t, f, ciderNew); n != 4 {
		t.Fatalf("a village without the Mansion: %d new assets, want 4", n)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM village_object`); n != 0 {
		t.Fatalf("a village without the Mansion: %d things placed", n)
	}
	before := seedCiderMansion(t, f)
	rows := func() (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(t.Context(), `SELECT concat_ws(' ',
			(SELECT jsonb_agg(to_jsonb(o) - 'snapshot_gen' ORDER BY o.id) FROM village_object o),
			(SELECT jsonb_agg(to_jsonb(o) - 'snapshot_gen' ORDER BY o.id) FROM structure o),
			(SELECT to_jsonb(a) FROM asset a WHERE id = $1), (SELECT jsonb_agg(to_jsonb(s)) FROM asset_state s WHERE asset_id = $1))`, ciderBarracks).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	was := rows()
	var first string
	for range 2 {
		mustCider(t, f, "up")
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
		{"the Mansion or its art", `SELECT (SELECT count(*) FROM village_object WHERE display_name = 'Mansion') + (SELECT count(*) FROM structure WHERE display_name = 'Mansion') + (SELECT count(*) FROM asset WHERE name = 'Blue Barracks') + (SELECT count(*) FROM asset_state WHERE asset_id = '` + ciderBarracks + `')`, 0},
		{"the mill, with the Mansion's id", `SELECT count(*) FROM structure s JOIN village_object o ON o.id::text = s.id WHERE s.id = '` + ciderMansion + `' AND s.display_name = 'Cider Mill' AND o.display_name = 'Cider Mill' AND o.asset_id = '` + ciderMill + `'`, 1},
		{"things in the yard, none with a name", `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.category = 'cider-mill' AND o.display_name = ''`, 3},
		{"the heap, bare until somebody has apples", `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name = 'Apple Heap' AND o.current_state = 'empty'`, 1},
		{"day and night", `SELECT count(DISTINCT t.tag) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = '` + ciderMill + `'`, 2},
		{"the man, out of the press and on the street", `SELECT count(*) FROM actor WHERE id = '` + ciderLoafer + `' AND current_x = 73 AND current_y = 6`, 1},
	} {
		if n := buryingCount(t, f, c.sql); n != c.want {
			t.Errorf("%s: %d, want %d", c.what, n, c.want)
		}
	}
	after, changed := buryingLand(t, f), 0
	for i := range after {
		if after[i] != before[i] {
			changed++
			if after[i] != sim.TerrainCobblestone {
				t.Errorf("tile %d went from %d to %d", i, before[i], after[i])
			}
		}
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM llm1561_ground`); n != changed || n < 40 {
		t.Errorf("%d tiles recorded, %d changed", n, changed)
	}

	mustCider(t, f, "down")
	if got := rows(); got != was {
		t.Errorf("the down did not put the rows back:\n got %s\nwant %s", got, was)
	}
	if !bytes.Equal(buryingLand(t, f), before) {
		t.Error("the down did not put the land back")
	}
	if n := buryingCount(t, f, ciderNew); n != 0 {
		t.Errorf("the down left %d assets", n)
	}
	mustCider(t, f, "up")
}

// On the map from before LLM-1526 grew it, the yard must land on the same place.
func TestCiderMillOnTheOldMap_Integration(t *testing.T) {
	f := newFixture(t)
	land := seedCiderMansion(t, f)
	const w, h, padX, padY = 220, 180, 60, 112
	var old []byte
	for y := range h {
		start := (y+sim.PadY-padY)*sim.StartMapW + sim.PadX - padX
		old = append(old, land[start:start+w]...)
	}
	if _, err := f.Pool.Exec(t.Context(), `UPDATE village_terrain SET width = $1, height = $2, data = $3`, w, h, old); err != nil {
		t.Fatal(err)
	}
	mustCider(t, f, "up")
	got := buryingLand(t, f)
	for _, c := range [][3]int{{79, 5, 4}, {75, 4, 4}, {70, 5, 4}, {79, 9, 2}, {63, 3, 6}} {
		if b := got[(c[1]+padY)*w+c[0]+padX]; int(b) != c[2] {
			t.Errorf("tile (%d, %d) is %d, want %d", c[0], c[1], b, c[2])
		}
	}
	mustCider(t, f, "down")
	if !bytes.Equal(buryingLand(t, f), old) {
		t.Error("the down did not put the old land back")
	}
}

// The engine's own save sweeps every row older than the newest generation.
func TestCiderMillOutlivesACheckpoint_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedCiderMansion(t, f)
	for _, c := range []struct {
		way     string
		objects int
		name    string
	}{{"up", 4, "Cider Mill"}, {"down", 1, "Mansion"}} {
		mustCider(t, f, c.way)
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

// Somebody can walk in at the bay, wait in the yard, go all the way round the grinder
// and along the street, and nobody walks through the press, the grinder or the heap.
func TestAVillagerAtTheCiderMill_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedCiderMansion(t, f)
	mustCider(t, f, "up")
	execAll(t, f, readMigrationsFile(t, millDoorUp))
	w := loadBuryingWorld(ctx, t, f)
	walker := w.Actors[ciderWalker]
	tile := func(p sim.Position) [2]int { return [2]int{p.X - sim.PadX, p.Y - sim.PadY} }
	walk := func(what string, dest sim.MoveDestination) (last [2]int) {
		t.Helper()
		if _, err := sim.MoveActor(ciderWalker, dest, false, time.Now().UTC()).Fn(w); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if walker.MoveIntent == nil || len(walker.MoveIntent.Path) == 0 {
			t.Fatalf("%s: no way there", what)
		}
		for _, p := range walker.MoveIntent.Path {
			q := tile(p)
			x, y := q[0], q[1]
			if y == 3 && x >= 72 && x <= 74 || y == 5 && x >= 78 && x <= 80 || y == 4 && x >= 68 && x <= 70 || y <= 2 && y >= -3 && x >= 68 && x <= 76 {
				t.Errorf("%s: the way goes through a thing at (%d, %d)", what, x, y)
			}
			last = q
		}
		walker.Pos = walker.MoveIntent.Path[len(walker.MoveIntent.Path)-1]
		walker.MoveIntent = nil
		return last
	}
	if got := walk("in at the bay", sim.NewStructureEnterDestination(ciderMansion)); got != [2]int{71, 3} {
		t.Errorf("the way in ends at %v, want the bay at (71, 3)", got)
	}
	if _, err := sim.MoveToDestination(ciderWalker, "Cider Mill", nil, sim.RememberedPlaces{}, time.Now().UTC()).Fn(w); err != nil {
		t.Errorf("move_to by name: %v", err)
	}
	walker.MoveIntent = nil
	for _, c := range [][2]int{{77, 5}, {79, 4}, {81, 5}, {79, 6}, {77, 6}, {74, 5}, {66, 5}, {52, 6}} {
		walk(fmt.Sprintf("to %v", c), sim.NewPositionDestination(sim.VillageTile{X: c[0], Y: c[1]}.Grid()))
	}
}
