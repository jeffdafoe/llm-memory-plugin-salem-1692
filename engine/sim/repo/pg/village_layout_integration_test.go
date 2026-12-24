package pg

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

func markStarter(t *testing.T, f *integrationFixture) {
	t.Helper()
	if _, err := f.Pool.Exec(t.Context(), `INSERT INTO setting (key, value) VALUES ($1, $2)`,
		villageLayoutSetting, villageLayoutStarter); err != nil {
		t.Fatal(err)
	}
}

// mapDigest is one number for everything the layout may change.
func mapDigest(t *testing.T, f *integrationFixture) string {
	t.Helper()
	var d string
	if err := f.Pool.QueryRow(t.Context(), `
SELECT md5((SELECT string_agg(id::text || x || ',' || y, ';' ORDER BY id) FROM village_object)
        || (SELECT string_agg(id::text || current_x || ',' || current_y, ';' ORDER BY id) FROM actor)
        || (SELECT md5(data) FROM village_terrain))`).Scan(&d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestIntegration_LayVillageOut(t *testing.T) {
	f := livingVillage(t)
	markStarter(t, f)
	before := mapDigest(t, f)

	layout, err := LayVillageOut(t.Context(), f.Pool, 11)
	if err != nil {
		t.Fatalf("LayVillageOut: %v", err)
	}
	after := mapDigest(t, f)
	if after == before {
		t.Fatal("the map did not change")
	}

	w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
	if err != nil {
		t.Fatalf("LoadWorld on the new village: %v", err)
	}
	if !bytes.Equal(w.Terrain.Data, layout.Terrain.Data) {
		t.Error("the saved land is not the layout's")
	}
	if want := len(layout.Objects) + len(layout.NewBridges); len(w.VillageObjects) != want {
		t.Errorf("%d objects saved, want %d", len(w.VillageObjects), want)
	}
	for id, pos := range layout.Objects {
		if o := w.VillageObjects[id]; o == nil || o.Pos != pos {
			t.Errorf("object %s is not at %v", id, pos)
		}
	}
	for id, pos := range layout.Actors {
		if a := w.Actors[id]; a == nil || a.Pos != pos {
			t.Errorf("actor %s is not at %v", id, pos)
		}
	}

	// Once laid out, it stays as it is.
	if _, err := LayVillageOut(t.Context(), f.Pool, 12); !errors.Is(err, ErrNotStarterVillage) {
		t.Errorf("a second layout: err = %v, want ErrNotStarterVillage", err)
	}
	if mapDigest(t, f) != after {
		t.Error("the refused layout changed the map")
	}
}

// A village with no starter mark, which is what every village from before this
// has, must not move.
func TestIntegration_LayVillageOutRefusesALivedInVillage(t *testing.T) {
	f := livingVillage(t)
	before := mapDigest(t, f)
	if _, err := LayVillageOut(t.Context(), f.Pool, 11); !errors.Is(err, ErrNotStarterVillage) {
		t.Errorf("err = %v, want ErrNotStarterVillage", err)
	}
	if mapDigest(t, f) != before {
		t.Error("the refused layout changed the map")
	}
}

// Once an engine has started on a starter village, it stays as it is.
func TestIntegration_LayVillageOutRefusesAStartedVillage(t *testing.T) {
	f := livingVillage(t)
	markStarter(t, f)
	before := mapDigest(t, f)
	if err := SettleVillage(t.Context(), f.Pool); err != nil {
		t.Fatal(err)
	}
	if _, err := LayVillageOut(t.Context(), f.Pool, 11); !errors.Is(err, ErrNotStarterVillage) {
		t.Errorf("err = %v, want ErrNotStarterVillage", err)
	}
	if mapDigest(t, f) != before {
		t.Error("the refused layout changed the map")
	}
}

// An engine that starts while the village is being laid out waits, and does not
// take the seed off it.
func TestIntegration_SettleVillageWaitsForALayout(t *testing.T) {
	f := newFixture(t)
	markStarter(t, f)
	tx, err := f.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), `SELECT 1 FROM setting WHERE key = $1 FOR UPDATE`, villageLayoutSetting); err != nil {
		t.Fatal(err)
	}
	settled := make(chan error, 1)
	go func() { settled <- SettleVillage(t.Context(), f.Pool) }()
	select {
	case err := <-settled:
		t.Fatalf("SettleVillage did not wait (err = %v)", err)
	case <-time.After(500 * time.Millisecond):
	}
	if _, err := tx.Exec(t.Context(), `UPDATE setting SET value = 'seed 5' WHERE key = $1`, villageLayoutSetting); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-settled; err != nil {
		t.Fatal(err)
	}
	var value string
	if err := f.Pool.QueryRow(t.Context(), `SELECT value FROM setting WHERE key = $1`, villageLayoutSetting).Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "seed 5" {
		t.Errorf("%s = %q, want the seed", villageLayoutSetting, value)
	}
}
