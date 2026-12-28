package sim_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

func TestTerrainValidate(t *testing.T) {
	grid := func() []byte { return bytes.Repeat([]byte{sim.TerrainDirt}, sim.StartMapW*sim.StartMapH) }
	if err := (&sim.Terrain{Area: sim.StartArea(), Data: grid()}).Validate(); err != nil {
		t.Errorf("good land: %v", err)
	}
	for tile := sim.TerrainDirt; tile <= sim.TerrainCleared; tile++ {
		if err := (&sim.Terrain{Area: sim.StartArea(), Data: bytes.Repeat([]byte{tile}, sim.StartMapW*sim.StartMapH)}).Validate(); err != nil {
			t.Errorf("land of tile %d: %v", tile, err)
		}
	}
	for _, tile := range []byte{0, sim.TerrainCleared + 1, 255} {
		bad := grid()
		bad[len(bad)-1] = tile
		if err := (&sim.Terrain{Area: sim.StartArea(), Data: bad}).Validate(); !errors.Is(err, sim.ErrInvalidTerrain) {
			t.Errorf("tile %d: err = %v", tile, err)
		}
	}
	if err := (&sim.Terrain{Area: sim.StartArea(), Data: grid()[1:]}).Validate(); !errors.Is(err, sim.ErrInvalidTerrain) {
		t.Errorf("too few tiles: err = %v", err)
	}
}

func TestSetTerrain(t *testing.T) {
	w, events := buildAssetWorld(t)
	old := w.Published().Terrain
	next := &sim.Terrain{Area: sim.StartArea(), Data: bytes.Repeat([]byte{sim.TerrainDirt}, sim.StartMapW*sim.StartMapH)}
	if _, err := w.Send(sim.SetTerrain(next)); err != nil {
		t.Fatal(err)
	}
	if got := w.Published().Terrain.Version(); got != next.Version() || got == old.Version() {
		t.Errorf("published version = %q, want the new land's", got)
	}
	var told *sim.TerrainChanged
	for _, e := range events.snapshot() {
		if c, ok := e.(*sim.TerrainChanged); ok {
			told = c
		}
	}
	if told == nil || told.Version != next.Version() {
		t.Errorf("event = %+v", told)
	}
	if (*sim.Terrain)(nil).Version() != "" {
		t.Error("no land has a version")
	}
	// The client works the version out for itself (client/tests/terrain_saver_test.gd
	// has the same one).
	grass := &sim.Terrain{Area: sim.StartArea(), Data: bytes.Repeat([]byte{sim.TerrainLightGrass}, sim.StartMapW*sim.StartMapH)}
	if got := grass.Version(); got != "b04dbd616cfc4867486824e8373a1767370196ba0e30ea794f30bfb63be496e0" {
		t.Errorf("version of an all-grass land = %q", got)
	}
}
