package pg

import (
	"bytes"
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
		want := &sim.Terrain{Data: bytes.Repeat([]byte{tile}, sim.MapW*sim.MapH)}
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
	if n := count(t, f, `SELECT count(*) FROM village_terrain WHERE updated_by = 'painter' AND width = $1 AND height = $2`, sim.MapW, sim.MapH); n != 1 {
		t.Errorf("%d rows, want 1", n)
	}
}
