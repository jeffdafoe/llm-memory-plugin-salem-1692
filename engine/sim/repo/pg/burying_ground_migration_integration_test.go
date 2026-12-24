package pg

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	buryingChurch    = "019d98bb-e3b6-7d22-98cc-631f177a5387"
	buryingChurchArt = "60fc91d5-d0be-4411-b26a-26a336764139"
	buryingGate      = "a04cf6ee-e695-5b68-8de2-ad2c771f1b14"
	buryingPieces    = 49
	buryingAssets    = 28
)

// seedChurch puts the Church, the two plants and the land round them into a fresh
// database, as the live village had them. The template database has none, so
// without this the migration's second half would ship untested.
func seedChurch(t *testing.T, f *integrationFixture) (land []byte) {
	t.Helper()
	ctx := t.Context()
	land = terrainBlob(sim.TerrainDarkGrass)
	at := func(x, y int) int { return (y+sim.PadY)*sim.MapW + x + sim.PadX }
	for x := 100; x <= 135; x++ {
		land[at(x, 22)] = sim.TerrainDirt // the east road
	}
	land[at(137, 22)] = sim.TerrainDirt
	for y := 15; y <= 21; y++ {
		land[at(132, y)] = sim.TerrainCobblestone // the old path to the Church
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO asset (id, name, category, anchor_x, anchor_y, is_obstacle, footprint_left, footprint_right, footprint_top, render_scale)
		  VALUES ($1, 'Blue Monastery', 'structure', 0.5, 0.9, true, 6, 5, 19, 2)`, []any{buryingChurchArt}},
		{`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h)
		  VALUES ($1, 'default', '/tilesets/tiny-swords/buildings/blue/Monastery.png', 0, 0, 192, 320)`, []any{buryingChurchArt}},
		{`INSERT INTO asset (id, name, category) VALUES ('9ea9d7d9-f0d9-4ba1-8262-3a12642abad4', 'Thick Grass', 'nature') ON CONFLICT (id) DO NOTHING`, nil},
		{`INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, snapshot_gen, placed_by) VALUES
		  ($1, 4310.22998046875, 476.857757568359, $2, 'Church', 'open', 7, 'wendy'),
		  ('019d98bd-98f7-7f16-a38f-e1ac806d18df', 4191.296875, 533.656982421875, '9ea9d7d9-f0d9-4ba1-8262-3a12642abad4', '', 'closed', 7, 'wendy'),
		  ('019d98bd-d54e-7cd2-acc3-acd75b1a55da', 4304.26806640625, 551.230163574219, '9ea9d7d9-f0d9-4ba1-8262-3a12642abad4', '', 'closed', 7, 'wendy')`,
			[]any{buryingChurch, buryingChurchArt}},
		{`INSERT INTO structure (id, display_name, snapshot_gen) VALUES ($1, 'Church', 9)`, []any{buryingChurch}},
		{`INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)
		  ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`, []any{sim.MapW, sim.MapH, land}},
	} {
		if _, err := f.Pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	return land
}

func buryingSQL(t *testing.T, way string) string {
	t.Helper()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "LLM-1557-burying-ground_"+way+".sql"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func buryingCount(t *testing.T, f *integrationFixture, sql string, args ...any) (n int) {
	t.Helper()
	if err := f.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func buryingLand(t *testing.T, f *integrationFixture) (land []byte) {
	t.Helper()
	if err := f.Pool.QueryRow(t.Context(), `SELECT data FROM village_terrain WHERE id = 1`).Scan(&land); err != nil {
		t.Fatal(err)
	}
	return land
}

// The Church goes, the yard comes, a rerun changes nothing, and the down puts back
// every row and tile.
func TestBuryingGroundMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	// The template ran the up with no Church: the catalog, and nothing placed.
	const placed = `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id JOIN asset_state s ON s.asset_id = a.id AND s.state = 'default'
	                 WHERE s.sheet LIKE 'res://assets/burying-ground/%'`
	const catalog = `SELECT count(DISTINCT asset_id) FROM asset_state WHERE sheet LIKE 'res://assets/burying-ground/%'`
	if n := buryingCount(t, f, catalog); n != buryingAssets {
		t.Fatalf("a village without the Church: %d new assets, want %d", n, buryingAssets)
	}
	if n := buryingCount(t, f, placed); n != 0 {
		t.Fatalf("a village without the Church: %d pieces placed", n)
	}

	before := seedChurch(t, f)
	rows := func() (s string) {
		t.Helper()
		// snapshot_gen aside, which the down moves up to the last checkpoint's.
		// (The land's updated_by and updated_at change too.)
		if err := f.Pool.QueryRow(ctx, `SELECT concat_ws(' ',
			(SELECT jsonb_agg(to_jsonb(o) - 'snapshot_gen' ORDER BY o.id) FROM village_object o),
			(SELECT jsonb_agg(to_jsonb(o) - 'snapshot_gen' ORDER BY o.id) FROM structure o),
			(SELECT to_jsonb(a) FROM asset a WHERE id = $1), (SELECT jsonb_agg(to_jsonb(s)) FROM asset_state s WHERE asset_id = $1))`, buryingChurchArt).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	was := rows()
	up, down := buryingSQL(t, "up"), buryingSQL(t, "down")
	var first string
	for _, run := range []string{"first run", "rerun"} {
		if _, err := f.Pool.Exec(ctx, up); err != nil {
			t.Fatalf("%s: %v", run, err)
		}
		now := rows() + string(buryingLand(t, f))
		if first == "" {
			first = now
		}
		if now != first {
			t.Error("the rerun changed the village")
		}
		if n := buryingCount(t, f, placed); n != buryingPieces {
			t.Errorf("%s: %d pieces, want %d", run, n, buryingPieces)
		}
	}
	for _, c := range []struct {
		what, sql string
		want      int
	}{
		{"the Church, its structure and the plants", `SELECT (SELECT count(*) FROM village_object WHERE display_name = 'Church' OR id::text LIKE '019d98bd%') + (SELECT count(*) FROM structure WHERE display_name = 'Church')`, 0},
		{"the Blue Monastery", `SELECT count(*) FROM asset WHERE name = 'Blue Monastery'`, 0},
		{"states of the Blue Monastery", `SELECT count(*) FROM asset_state WHERE asset_id = '` + buryingChurchArt + `'`, 0},
		{"a named place", `SELECT count(*) FROM structure WHERE id = '` + buryingGate + `' AND display_name = 'Burying Ground'`, 1},
		{"rough grass", `SELECT count(*) FROM llm1557_ground WHERE now = 7`, 146},
		{"season looks", `SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.sheet LIKE 'res://assets/burying-ground/%' AND t.tag <> 'season-' || s.state`, 0},
	} {
		if n := buryingCount(t, f, c.sql); n != c.want {
			t.Errorf("%s: %d, want %d", c.what, n, c.want)
		}
	}
	after := buryingLand(t, f)
	if n := bytes.Count(after, []byte{sim.TerrainRoughGrass}); n != 146 {
		t.Errorf("%d tiles of rough grass on the map, want 146", n)
	}
	if n := bytes.Count(after, []byte{sim.TerrainCobblestone}); n != 0 {
		t.Errorf("%d tiles of the old path are left", n)
	}

	if _, err := f.Pool.Exec(ctx, down); err != nil {
		t.Fatalf("down: %v", err)
	}
	if got := rows(); got != was {
		t.Errorf("the down did not put the rows back:\n got %s\nwant %s", got, was)
	}
	if !bytes.Equal(buryingLand(t, f), before) {
		t.Error("the down did not put the land back")
	}
	if n := buryingCount(t, f, catalog); n != 0 {
		t.Errorf("the down left %d assets", n)
	}
	if _, err := f.Pool.Exec(ctx, up); err != nil {
		t.Errorf("up after down: %v", err)
	}
}

// LLM-1526 grew the map in the west and the north. On the map from before it the yard
// must land on the same place of the village too, not 40 tiles off.
func TestBuryingGroundOnTheOldMap_Integration(t *testing.T) {
	f := newFixture(t)
	land := seedChurch(t, f)
	const w, h, padX, padY = 220, 180, 60, 112
	var old []byte
	for y := range h {
		start := (y+sim.PadY-padY)*sim.MapW + sim.PadX - padX
		old = append(old, land[start:start+w]...)
	}
	if _, err := f.Pool.Exec(t.Context(), `UPDATE village_terrain SET width = $1, height = $2, data = $3`, w, h, old); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Pool.Exec(t.Context(), buryingSQL(t, "up")); err != nil {
		t.Fatal(err)
	}
	got := buryingLand(t, f)
	for _, c := range []struct {
		x, y int
		want byte
	}{{127, 11, sim.TerrainRoughGrass}, {141, 20, sim.TerrainRoughGrass}, {134, 21, sim.TerrainDirt}, {126, 15, sim.TerrainDarkGrass}} {
		if b := got[(c.y+padY)*w+c.x+padX]; b != c.want {
			t.Errorf("tile (%d, %d) is %d, want %d", c.x, c.y, b, c.want)
		}
	}
	if _, err := f.Pool.Exec(t.Context(), buryingSQL(t, "down")); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buryingLand(t, f), old) {
		t.Error("the down did not put the old land back")
	}
}

// The engine's own save sweeps every row older than the newest generation. What the
// up placed and what the down brings back must both live through one.
func TestBuryingGroundOutlivesACheckpoint_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedChurch(t, f)
	seedBuryingWorldState(t, f)
	save := func() {
		t.Helper()
		w := loadBuryingWorld(ctx, t, f)
		if err := SaveWorld(ctx, NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
			t.Fatalf("SaveWorld: %v", err)
		}
	}
	for _, c := range []struct {
		way                string
		objects, buildings int
		name               string
	}{{"up", buryingPieces, 1, "Burying Ground"}, {"down", 3, 1, "Church"}} {
		if _, err := f.Pool.Exec(ctx, buryingSQL(t, c.way)); err != nil {
			t.Fatalf("%s: %v", c.way, err)
		}
		save()
		save()
		if n := buryingCount(t, f, `SELECT count(*) FROM village_object`); n != c.objects {
			t.Errorf("after the %s and two saves: %d things, want %d", c.way, n, c.objects)
		}
		if n := buryingCount(t, f, `SELECT count(*) FROM structure WHERE display_name = $1`, c.name); n != c.buildings {
			t.Errorf("after the %s and two saves: %d structures named %s", c.way, n, c.name)
		}
	}
}

func TestBuryingGroundMigrationRefuses_Integration(t *testing.T) {
	for _, c := range []struct{ name, way, change, want string }{
		{"the Church moved", "up", `UPDATE village_object SET x = x + 64 WHERE display_name = 'Church'`, "not where it stood"},
		{"a tent on the site", "up", `INSERT INTO village_object (x, y, asset_id) VALUES (4400, 600, '9ea9d7d9-f0d9-4ba1-8262-3a12642abad4')`, "stand on the site"},
		{"water on the site", "up", `UPDATE village_terrain SET data = set_byte(data, (15 + height - 68) * width + 130 + width - 160, 5)`, "not dry land"},
		{"a map of another size", "up", `UPDATE village_terrain SET width = 180, height = 220`, "not one this knows"},
		{"a plant moved away", "up", `UPDATE village_object SET x = 0 WHERE id = '019d98bd-98f7-7f16-a38f-e1ac806d18df'`, "was moved"},
		{"a second Blue Monastery", "up", `INSERT INTO village_object (x, y, asset_id) VALUES (0, 0, '` + buryingChurchArt + `')`, "more on it"},
		{"a stone moved", "down", `UPDATE village_object SET x = x + 1 WHERE id = '` + buryingGate + `'`, "as the up put them"},
		{"a stone changed for another", "down", `UPDATE village_object SET asset_id = (SELECT id FROM asset WHERE name = 'Headstone 2') WHERE asset_id = (SELECT id FROM asset WHERE name = 'Headstone 1')`, "as the up put them"},
		{"someone works there", "down", `INSERT INTO actor (id, display_name, current_x, current_y, work_structure_id) VALUES ('019d0000-0000-7000-8000-000000001558', 'Sexton', 0, 0, '` + buryingGate + `')`, "lives, works or is in it"},
		{"a map of another size on the way back", "down", `UPDATE village_terrain SET width = 180, height = 220`, "not one this knows"},
		{"a second headstone elsewhere", "down", `INSERT INTO village_object (x, y, asset_id) SELECT 0, 0, id FROM asset WHERE name = 'Headstone 1'`, "use its assets"},
		{"rough grass elsewhere", "down", `UPDATE village_terrain SET data = set_byte(data, 0, 7)`, "rough grass elsewhere"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()
			seedChurch(t, f)
			if c.way == "down" {
				if _, err := f.Pool.Exec(ctx, buryingSQL(t, "up")); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := f.Pool.Exec(ctx, c.change); err != nil {
				t.Fatal(err)
			}
			const state = `SELECT md5(concat((SELECT jsonb_agg(o ORDER BY o.id) FROM village_object o), (SELECT data FROM village_terrain)))`
			var before, after string
			if err := f.Pool.QueryRow(ctx, state).Scan(&before); err != nil {
				t.Fatal(err)
			}
			_, err := f.Pool.Exec(ctx, buryingSQL(t, c.way))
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

// A villager who names the place walks in at the gate, whatever he calls it, and
// stops inside the wall.
func TestAVillagerWalksIntoTheBuryingGround_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	seedChurch(t, f)
	if _, err := f.Pool.Exec(ctx, buryingSQL(t, "up")); err != nil {
		t.Fatal(err)
	}
	const walker = "019d0000-0000-7000-8000-000000001557"
	if _, err := f.Pool.Exec(ctx, `INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES ($1, 'Test Walker', 'test-walker', 110, 22)`, walker); err != nil {
		t.Fatal(err)
	}
	seedBuryingWorldState(t, f)
	w := loadBuryingWorld(ctx, t, f)
	for _, name := range []string{"Burying Ground", "the burying ground", buryingGate} {
		out, err := sim.MoveToDestination(walker, name, nil, sim.RememberedPlaces{}, time.Now().UTC()).Fn(w)
		if err != nil {
			t.Fatalf("move_to %q: %v", name, err)
		}
		if w.Actors[walker].MoveIntent == nil {
			t.Fatalf("move_to %q set no walk: %+v", name, out)
		}
		path := w.Actors[walker].MoveIntent.Path
		if len(path) == 0 {
			t.Fatalf("move_to %q: no path", name)
		}
		gate := false
		for _, p := range path {
			x, y := p.X-sim.PadX, p.Y-sim.PadY
			gate = gate || y == 21 && (x == 134 || x == 135)
		}
		end := path[len(path)-1]
		if x, y := end.X-sim.PadX, end.Y-sim.PadY; !gate || x < 128 || x > 141 || y < 12 || y > 20 {
			t.Errorf("move_to %q ends at tile (%d, %d), through the gate %v", name, x, y, gate)
		}
		w.Actors[walker].MoveIntent = nil
	}
}

func seedBuryingWorldState(t *testing.T, f *integrationFixture) {
	t.Helper()
	if _, err := f.Pool.Exec(t.Context(), `INSERT INTO world_state (id, phase) VALUES (1, 'day') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
}

func loadBuryingWorld(ctx context.Context, t *testing.T, f *integrationFixture) *sim.World {
	t.Helper()
	w, err := LoadWorld(ctx, NewRepository(f.Pool), true)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	return w
}
