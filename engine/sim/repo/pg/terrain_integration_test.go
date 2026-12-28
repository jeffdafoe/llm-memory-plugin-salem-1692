package pg

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// Painted land is there at the next start, in a village that had none and over an
// earlier save.
func TestIntegration_TerrainSave(t *testing.T) {
	f := newFixture(t)
	repo := NewTerrainRepo(f.Pool)
	if none, err := repo.Load(t.Context()); err != nil || none != nil {
		t.Fatalf("a new database has land: %v, %v", none, err)
	}
	for _, tile := range []byte{sim.TerrainDarkGrass, sim.TerrainDirt} {
		want := &sim.Terrain{Area: sim.StartArea(), Data: bytes.Repeat([]byte{tile}, sim.StartMapW*sim.StartMapH)}
		if err := repo.Save(t.Context(), want, "painter"); err != nil {
			t.Fatal(err)
		}
		got, err := repo.Load(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if got.Version() != want.Version() {
			t.Errorf("tile %d: the loaded land is not the saved land", tile)
		}
	}
	if n := count(t, f, `SELECT count(*) FROM village_terrain WHERE updated_by = 'painter' AND width = $1 AND height = $2`, sim.StartMapW, sim.StartMapH); n != 1 {
		t.Errorf("%d rows, want 1", n)
	}
}

// Where the land lies and how large it is belongs to the village (LLM-1611). What is saved
// counts from world (0,0), as every saved tile does.
func TestIntegration_TerrainOfAnySize(t *testing.T) {
	f := newFixture(t)
	repo := NewTerrainRepo(f.Pool)
	for _, area := range []sim.Area{{X: -40, Y: -9, W: 330, H: 215}, {X: 12, Y: 30, W: 20, H: 25}, sim.StartArea()} {
		want := &sim.Terrain{Area: area, Data: bytes.Repeat([]byte{sim.TerrainDarkGrass}, area.Size())}
		if err := repo.Save(t.Context(), want, "painter"); err != nil {
			t.Fatal(err)
		}
		got, err := repo.Load(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if got.Area != area || got.Version() != want.Version() {
			t.Errorf("saved %+v, loaded %+v", area, got.Area)
		}
		if n := count(t, f, `SELECT count(*) FROM village_terrain WHERE corner_x = $1 AND corner_y = $2`, area.X-sim.PadX, area.Y-sim.PadY); n != 1 {
			t.Errorf("the corner of %+v is not saved as a village tile", area)
		}
	}
}

// The migration changes no village that is there: the land has the place that the engine's
// code gave it before. Its down works on such a village, twice, and refuses one that has
// grown, because the engine before it could not run that.
func TestIntegration_MapCorner(t *testing.T) {
	f := newFixture(t)
	const up, down = "LLM-1611-map-corner_up", "LLM-1611-map-corner_down"
	runMigration(t, f, down)
	runMigration(t, f, down)
	data := bytes.Repeat([]byte{sim.TerrainLightGrass}, sim.StartArea().Size())
	if _, err := f.Pool.Exec(t.Context(), `INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)`, sim.StartMapW, sim.StartMapH, data); err != nil {
		t.Fatal(err)
	}
	runMigration(t, f, up)
	runMigration(t, f, up)
	land, err := NewTerrainRepo(f.Pool).Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if land.Area != sim.StartArea() || !bytes.Equal(land.Data, data) {
		t.Errorf("the land of a village from before is %+v", land.Area)
	}
	runMigration(t, f, down)
	runMigration(t, f, up)

	if _, err := f.Pool.Exec(t.Context(), `UPDATE village_terrain SET corner_y = corner_y - 2, height = height + 2, data = data || decode(repeat('02', 2 * width), 'hex')`); err != nil {
		t.Fatal(err)
	}
	_, err = f.Pool.Exec(t.Context(), readMigrationsFile(t, down+".sql"))
	if err == nil || !strings.Contains(err.Error(), "Take the growth back first") {
		t.Errorf("the down on a village that has grown: %v", err)
	}
}
