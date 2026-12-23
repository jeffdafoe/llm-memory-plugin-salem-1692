package pg

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// seedVillageMap puts the generator's test village into the database.
func seedVillageMap(t *testing.T, f *integrationFixture) {
	t.Helper()
	raw, err := os.ReadFile("../../villagegen/testdata/village.json")
	if err != nil {
		t.Fatal(err)
	}
	var land []byte
	rows := raw[:bytes.Index(raw, []byte(`"assets"`))]
	for _, c := range rows {
		if c >= '1' && c <= '6' {
			land = append(land, c-'0')
		}
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)
		  ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`,
			[]any{sim.MapW, sim.MapH, land}},
		{`INSERT INTO world_state (id, phase) VALUES (1, 'day') ON CONFLICT DO NOTHING`, nil},
		{`INSERT INTO asset (id, name, category, footprint_left, footprint_top, footprint_right, footprint_bottom,
		                     door_offset_x, door_offset_y, is_obstacle, is_passage)
		  SELECT (a->>'id')::uuid, a->>'name', a->>'category',
		         (a#>>'{footprint,0}')::int, (a#>>'{footprint,1}')::int, (a#>>'{footprint,2}')::int, (a#>>'{footprint,3}')::int,
		         (a#>>'{door,0}')::int, (a#>>'{door,1}')::int,
		         COALESCE((a->>'obstacle')::bool, false), COALESCE((a->>'passage')::bool, false)
		    FROM jsonb_array_elements($1::jsonb->'assets') a
		  ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, category = EXCLUDED.category,
		         footprint_left = EXCLUDED.footprint_left, footprint_top = EXCLUDED.footprint_top,
		         footprint_right = EXCLUDED.footprint_right, footprint_bottom = EXCLUDED.footprint_bottom,
		         door_offset_x = EXCLUDED.door_offset_x, door_offset_y = EXCLUDED.door_offset_y,
		         is_obstacle = EXCLUDED.is_obstacle, is_passage = EXCLUDED.is_passage`, []any{string(raw)}},
		{`INSERT INTO village_object (id, placed_by, display_name, asset_id, x, y, loiter_offset_x, loiter_offset_y, tags, owner_actor_id)
		  SELECT (o->>'id')::uuid, '', '', (o->>'asset')::uuid, (o->>'x')::float8, (o->>'y')::float8,
		         (o#>>'{loiter,0}')::int, (o#>>'{loiter,1}')::int,
		         ARRAY(SELECT jsonb_array_elements_text(COALESCE(o->'tags', '[]'))), o->>'owner'
		    FROM jsonb_array_elements($1::jsonb->'objects') o`, []any{string(raw)}},
		{`INSERT INTO structure (id, display_name)
		  SELECT o.id::text, a.name FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.category = 'structure'`, nil},
		{`INSERT INTO actor (id, display_name, current_x, current_y, inside_structure_id, home_structure_id, work_structure_id)
		  SELECT (n->>'id')::uuid, 'Villager ' || (n->>'id'), (n->>'x')::float8, (n->>'y')::float8,
		         n->>'inside', n->>'home', n->>'work'
		    FROM jsonb_array_elements($1::jsonb->'actors') n`, []any{string(raw)}},
	} {
		if _, err := f.Pool.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatalf("seed the village: %v\n%s", err, q.sql)
		}
	}
}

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
	f := newFixture(t)
	seedVillageMap(t, f)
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
	f := newFixture(t)
	seedVillageMap(t, f)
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
	f := newFixture(t)
	seedVillageMap(t, f)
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
