package pg

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1580: the Meeting House becomes a hearth and gets the town's woodpile. The fixture
// has migrated an empty village, where only the column comes.
func TestTownWoodMigration_Integration(t *testing.T) {
	const (
		house  = "019d9dd0-27db-728f-843a-5c9276b340d1"
		pile   = "15800000-0000-4000-8000-0000000000a1"
		sawyer = "019d0000-0000-7000-8000-000000001582"
	)
	f := beforeThings(t, newFixture(t))
	up, down := readMigrationsFile(t, "LLM-1580-town-wood_up.sql"), readMigrationsFile(t, "LLM-1580-town-wood_down.sql")
	state := func() string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(t.Context(), `SELECT concat_ws('; ',
			(SELECT string_agg(o.id::text || ' ' || a.name || ' ' || o.current_state || ' ' || array_to_string(o.tags, ',') || ' ' || floor(o.x / 32) || ',' || floor(o.y / 32), '; ' ORDER BY o.id) FROM village_object o JOIN asset a ON a.id = o.asset_id),
			(SELECT string_agg(display_name || ' ' || current_x || ',' || current_y, '; ' ORDER BY display_name) FROM actor))`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := state(); strings.Contains(got, pile) {
		t.Fatalf("an empty village has %s", got)
	}
	execAll(t, f,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, tags, loiter_offset_x, loiter_offset_y, snapshot_gen, placed_by) VALUES ('`+house+`', 560, -1488, 'ff72e4d7-9e03-4405-81ab-1304fbd4549e', 'Meeting House', '{meeting-house}', 2, 2, 7, 'wendy')`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES ('019d0000-0000-7000-8000-000000001581', 'In the way', 'test-a', 22, -43), ('019d0000-0000-7000-8000-000000001582', 'Not in the way', 'test-b', 20, -43)`)
	execAll(t, f, `INSERT INTO actor_inventory (actor_id, item_kind, quantity, snapshot_gen) VALUES ('`+sawyer+`', 'firewood', 2, 7)`)
	before := state()
	execAll(t, f, up)
	want := house + " Meeting House default meeting-house,hearth 17,-47; " + pile + " Woodpile (Basket) empty town-wood 22,-42; In the way 22,-41; Not in the way 20,-43"
	if got := state(); got != want {
		t.Errorf("after the migration\n%s\nwant\n%s", got, want)
	}
	execAll(t, f, up)
	if got := state(); got != want {
		t.Errorf("after a rerun\n%s", got)
	}

	// The pile's numbers and a cart's are saved, and come back.
	execAll(t, f, `INSERT INTO world_state (id, phase) VALUES (1, 'day') ON CONFLICT DO NOTHING`)
	repo := NewEnvironmentRepo(f.Pool)
	env, phase, _, err := repo.Load(t.Context())
	if err != nil || env.TownWood != 0 {
		t.Fatalf("the town begins with %d bundles, %v", env.TownWood, err)
	}
	env.TownWood = 13
	env.Carts = map[sim.CartID]*sim.Cart{"ox-cart": {ID: "ox-cart", Kind: sim.CartKindOx, Owner: sawyer, At: sim.TilePos{X: -30, Y: -11}, Facing: "west", TownWood: 6}}
	tx, err := NewRepository(f.Pool).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveSnapshot(t.Context(), tx, env, phase); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if env, _, _, err = repo.Load(t.Context()); err != nil || env.TownWood != 13 || env.Carts["ox-cart"] == nil || env.Carts["ox-cart"].TownWood != 6 {
		t.Errorf("13 bundles and 6 on the cart come back as %d and %+v, %v", env.TownWood, env.Carts["ox-cart"], err)
	}

	// Nobody to give the wood to: nothing is taken away.
	execAll(t, f, `UPDATE world_state SET carts = NULL`)
	if _, err := f.Pool.Exec(t.Context(), down); err == nil || !strings.Contains(err.Error(), "no owner of an ox cart") {
		t.Errorf("the down with nobody to give 13 bundles to: %v", err)
	}
	if n := buryingCount(t, f, `SELECT town_wood FROM world_state`); n != 13 {
		t.Errorf("%d bundles after a down that failed", n)
	}
	execAll(t, f, `UPDATE world_state SET carts = '[{"id": "ox-cart", "kind": "ox", "owner": "`+sawyer+`", "x": -30, "y": -11, "facing": "west", "town_wood": 6}]'`)

	execAll(t, f, down)
	if got := state(); got != strings.Replace(before, "22,-43", "22,-41", 1) {
		t.Errorf("after the down\n%s\nbefore it all\n%s", got, before)
	}
	// The wood that was paid for goes back to the yard.
	if n := buryingCount(t, f, `SELECT COALESCE(sum(quantity), 0)::int FROM actor_inventory WHERE item_kind = 'firewood' AND actor_id = '`+sawyer+`'`); n != 2+13+6 {
		t.Errorf("the sawyer has %d bundles after the down, want 21", n)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM world_state WHERE carts::text LIKE '%town_wood%'`); n != 0 {
		t.Error("the town's wood still lies on the cart")
	}
	// A pile that somebody has moved: a rerun moves nobody.
	execAll(t, f, up, `UPDATE village_object SET x = x + 320 WHERE id = '`+pile+`'`, `UPDATE actor SET current_x = 22, current_y = -43 WHERE display_name = 'In the way'`, up)
	if got := state(); !strings.Contains(got, "In the way 22,-43") {
		t.Errorf("a rerun over a moved pile\n%s", got)
	}
	execAll(t, f, down)
	// Something solid on the tile before it, or where it comes: nothing is changed.
	execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) VALUES ('019d0000-0000-7000-8000-000000001584', 720, -1296, '2ff1789a-056e-59d0-ae42-dbb05de88544', '', 7, 'home')`)
	if _, err := f.Pool.Exec(t.Context(), up); err == nil || !strings.Contains(err.Error(), "stand where the town's woodpile comes") {
		t.Errorf("with the tile before it taken: %v", err)
	}
	execAll(t, f, `DELETE FROM village_object WHERE id = '019d0000-0000-7000-8000-000000001584'`)
	execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) VALUES ('019d0000-0000-7000-8000-000000001583', 752, -1328, '2ff1789a-056e-59d0-ae42-dbb05de88544', '', 7, 'home')`)
	if _, err := f.Pool.Exec(t.Context(), up); err == nil || !strings.Contains(err.Error(), "stand where the town's woodpile comes") {
		t.Errorf("over another pile: %v", err)
	}
}
