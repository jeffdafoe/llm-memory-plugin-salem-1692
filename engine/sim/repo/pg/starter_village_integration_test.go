package pg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// readMigrationsFile is a file of the repository's migrations directory.
func readMigrationsFile(t *testing.T, name string) string {
	t.Helper()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The databases that newInstall and starterAsCommitted are copies of. They are made
// once, by the first test that needs one.
var (
	starterOnce sync.Once
	starterErr  error
	committedDB string
	installedDB string
)

// newInstall is a database made as a new install makes it (LLM-1489): the schema and
// its seed, the migrations that the starter village has had, the starter village, and
// then the later migrations, which must also change the copied rows.
func newInstall(t *testing.T) *integrationFixture {
	t.Helper()
	requireStarter(t)
	return cloneDatabase(t, installedDB)
}

func requireStarter(t *testing.T) {
	t.Helper()
	requireIntegration(t)
	starterOnce.Do(func() { starterErr = makeStarterDatabases(context.Background()) })
	if starterErr != nil {
		t.Fatal(starterErr)
	}
}

// starterAsCommitted is the same before the later migrations, which could hide what is
// in the file.
func starterAsCommitted(t *testing.T) *integrationFixture {
	t.Helper()
	requireStarter(t)
	return cloneDatabase(t, committedDB)
}

// livingVillage is the starter village as a village like any other: it has lost the
// mark that allows a layout, and has no settings of its own.
func livingVillage(t *testing.T) *integrationFixture {
	t.Helper()
	f := newInstall(t)
	execAll(t, f, `DELETE FROM setting`)
	return f
}

func makeStarterDatabases(ctx context.Context) error {
	dir, err := findMigrationsDir()
	if err != nil {
		return err
	}
	before, after, err := starterMigrations(dir)
	if err != nil {
		return err
	}
	committedDB = integrationTemplatePrefix + randomHex16()
	err = makeDatabase(ctx, committedDB, "template0", func(conn *pgxpool.Conn) error {
		if err := applyBaseline(ctx, conn, dir); err != nil {
			return err
		}
		seed, err := os.ReadFile(filepath.Join(dir, "seed.sql"))
		if err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, string(seed)); err != nil {
			return fmt.Errorf("seed.sql: %w", err)
		}
		if err := applyMigrationFiles(ctx, conn, dir, before); err != nil {
			return err
		}
		starter, err := os.ReadFile(filepath.Join(dir, "starter.sql"))
		if err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, "BEGIN;\n"+string(starter)+"\nCOMMIT;"); err != nil {
			return fmt.Errorf("starter.sql does not load on schema.sql with the migrations of starter-migrations.txt; "+
				"if this change drops or renames something that is copied, make the starter village again (cmd/starter-export): %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	installedDB = integrationTemplatePrefix + randomHex16()
	return makeDatabase(ctx, installedDB, committedDB, func(conn *pgxpool.Conn) error {
		if err := applyMigrationFiles(ctx, conn, dir, after); err != nil {
			return fmt.Errorf("a migration that is newer than the starter village: %w", err)
		}
		return nil
	})
}

// starterMigrations are the migrations that the starter village has had, and the later
// ones.
func starterMigrations(dir string) (before, after []string, err error) {
	ups, err := upMigrations(dir)
	if err != nil {
		return nil, nil, err
	}
	list, err := os.ReadFile(filepath.Join(dir, "starter-migrations.txt"))
	if err != nil {
		return nil, nil, err
	}
	names := strings.Fields(string(list))
	for _, file := range ups {
		if slices.Contains(names, strings.TrimSuffix(file, "_up.sql")) {
			before = append(before, file)
		} else {
			after = append(after, file)
		}
	}
	return before, after, nil
}

// makeDatabase copies a database and fills the copy on one connection, for the reason
// in applyAllMigrations.
func makeDatabase(ctx context.Context, name, template string, fill func(*pgxpool.Conn) error) error {
	admin, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		return err
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+quoteIdent(name)+" TEMPLATE "+quoteIdent(template)+pgtest.CopyFiles); err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, dsnForDB(name))
	if err != nil {
		return err
	}
	defer pool.Close()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	return fill(conn)
}

// The starter village in this repository has in it nothing that must not be published.
func TestIntegration_StarterVillageMayBePublished(t *testing.T) {
	f := starterAsCommitted(t)
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}

	// The file is what the exporter writes and nothing else: it goes by the rules of
	// starter_tables.go, and nobody has added to it. A migration that is newer than the
	// file can add or drop a column that starter_tables.go names, and the exporter then
	// refuses this database. Only in that case the checks below are all there is, until
	// the next export.
	_, later, err := starterMigrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ExportStarterVillage(t.Context(), f.Pool)
	switch {
	case errors.Is(err, errStarterColumns) && len(later) > 0:
		t.Logf("starter.sql is not compared with an export: %v", err)
	case err != nil:
		t.Fatal(err)
	case !bytes.Equal(v.SQL, []byte(readMigrationsFile(t, "starter.sql"))):
		t.Error("starter.sql is not what starter-export makes of the village that is in it")
	}

	for _, c := range []struct{ what, query string }{
		{"players", `SELECT display_name FROM actor WHERE login_username IS NOT NULL OR admin`},
		{"things with the name of who placed them", `SELECT id::text FROM village_object WHERE placed_by <> '' OR owner IS NOT NULL`},
		{"packs of bought art", `SELECT name FROM tileset_pack`},
		{"assets with no state", `SELECT name FROM asset a WHERE NOT EXISTS (SELECT 1 FROM asset_state s WHERE s.asset_id = a.id)`},
		{"states of no asset", `SELECT s.state FROM asset_state s WHERE NOT EXISTS (SELECT 1 FROM asset a WHERE a.id = s.asset_id)`},
		{"villagers with no look", `SELECT display_name FROM actor WHERE sprite_id IS NULL`},
		{"things of someone who is not there", `SELECT id::text FROM village_object o WHERE owner_actor_id <> ''
			AND NOT EXISTS (SELECT 1 FROM actor a WHERE a.id::text = o.owner_actor_id)`},
	} {
		if found := column(t, f, c.query); len(found) > 0 {
			t.Errorf("%s: %v", c.what, found)
		}
	}
	for _, table := range strings.Fields(starterLeftOut) {
		if count(t, f, `SELECT count(to_regclass($1))`, "public."+quoteIdent(table)) == 0 {
			continue // a table that only our own database has
		}
		if n := count(t, f, `SELECT count(*) FROM public.`+quoteIdent(table)); n != 0 {
			t.Errorf("%s has %d rows", table, n)
		}
	}
	// Not exact numbers: a new export of the village may differ a little.
	for _, c := range []struct {
		what, query string
		atLeast     int
	}{
		{"villagers with a home", `SELECT count(*) FROM actor WHERE home_structure_id IS NOT NULL`, 20},
		{"villagers who think", `SELECT count(*) FROM actor WHERE llm_memory_agent IS NOT NULL`, 15},
		{"villagers with stock", `SELECT count(DISTINCT actor_id) FROM actor_inventory`, 15},
		{"buildings", `SELECT count(*) FROM structure`, 20},
		{"things on the map", `SELECT count(*) FROM village_object`, 450},
		{"assets", `SELECT count(*) FROM asset`, 120},
		{"items", `SELECT count(*) FROM item_kind`, 60},
		{"recipes", `SELECT count(*) FROM item_recipe`, 60},
	} {
		if n := count(t, f, c.query); n < c.atLeast {
			t.Errorf("%s: %d, want at least %d", c.what, n, c.atLeast)
		}
	}

	// Every sheet is a file of the client, so none is bought art.
	root := filepath.Dir(dir)
	for _, sheet := range column(t, f, `SELECT sheet FROM asset_state UNION SELECT sheet FROM npc_sprite
		UNION SELECT COALESCE(l->>'sheet', '') FROM npc_sprite, jsonb_array_elements(layers) l`) {
		file, ours := strings.CutPrefix(sheet, "res://")
		if !ours || !fs.ValidPath(file) {
			t.Errorf("%q is not a file of the client", sheet)
			continue
		}
		if info, err := os.Stat(filepath.Join(root, "client", filepath.FromSlash(file))); err != nil || !info.Mode().IsRegular() {
			t.Errorf("%s is not a file of the client (%v)", sheet, err)
		}
	}

	// Every villager's agent is one that create-agents.sh makes.
	raw, err := os.ReadFile(filepath.Join(root, "infrastructure", "agents", "agents.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set struct{ Agents []struct{ Name string } }
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	var agents []string
	for _, a := range set.Agents {
		agents = append(agents, a.Name)
	}
	for _, name := range column(t, f, `SELECT DISTINCT llm_memory_agent FROM actor WHERE llm_memory_agent IS NOT NULL`) {
		if !slices.Contains(agents, name) {
			t.Errorf("a villager thinks with %s, which create-agents.sh does not make", name)
		}
	}

	// Only settings of the game, and none that belongs to one server.
	// (village_id comes from its migration, not from the file: TestIntegration_VillageID.)
	for _, key := range column(t, f, `SELECT key FROM setting WHERE key <> $1 AND key <> $2`, villageLayoutSetting, sim.VillageIDSettingKey) {
		if !slices.Contains(sim.SettingKeys(), key) || starterSettingsLeftOut[key] {
			t.Errorf("setting %s must not be in the starter village", key)
		}
	}
	if found := regexp.MustCompile(`(?i)https?://|[a-z0-9._-]+@[a-z0-9-]+\.[a-z]+`).FindAllString(readMigrationsFile(t, "starter.sql"), 5); found != nil {
		t.Errorf("addresses in starter.sql: %v", found)
	}

}

// A new install works: the engine starts on it, before and after it is laid out, and has
// nothing to complain of.
func TestIntegration_NewInstall(t *testing.T) {
	f := newInstall(t)
	for _, step := range []string{"as shipped", "laid out"} {
		if step == "laid out" {
			if _, err := LayVillageOut(t.Context(), f.Pool, 21); err != nil {
				t.Fatalf("LayVillageOut: %v", err)
			}
			if got := column(t, f, `SELECT value FROM setting WHERE key = $1`, villageLayoutSetting); !slices.Equal(got, []string{"seed 21"}) {
				t.Errorf("%s = %q after the layout", villageLayoutSetting, got)
			}
		}
		var said bytes.Buffer
		stderr := log.Writer()
		log.SetOutput(&said)
		w, err := LoadWorld(t.Context(), NewRepository(f.Pool), true)
		log.SetOutput(stderr)
		if err != nil {
			t.Fatalf("LoadWorld, %s: %v", step, err)
		}
		if said.Len() > 0 {
			t.Errorf("LoadWorld, %s, says:\n%s", step, &said)
		}
		grid, err := sim.NewWalkGrid(w.Terrain, w.Assets, w.VillageObjects)
		if err != nil {
			t.Fatal(err)
		}
		for id, a := range w.Actors {
			if a.HomeStructureID != "" && !grid.CanWalk(a.Pos.X, a.Pos.Y) {
				t.Errorf("%s: villager %s stands in a wall at %v", step, id, a.Pos)
			}
		}
	}
}

// column is the first column of a query.
func column(t *testing.T, f *integrationFixture, q string, args ...any) []string {
	t.Helper()
	rows, err := f.Pool.Query(t.Context(), q, args...)
	if err != nil {
		t.Fatalf("%v\n%.300s", err, q)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("%v\n%.300s", err, q)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%v\n%.300s", err, q)
	}
	return out
}
