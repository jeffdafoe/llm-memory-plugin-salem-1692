package pg

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	starterPlayer    = "00000000-0000-4000-8000-00000000aaaa"
	starterTraveler  = "vstr-0000bbbb"
	starterCastle    = "00000000-0000-4000-8000-00000000cccc"
	starterTree      = "00000000-0000-4000-8000-00000000dddd"
	starterFence     = "00000000-0000-4000-8000-00000000eeee"
	starterTent      = "00000000-0000-4000-8000-0000000000ab"
	starterLamp      = "00000000-0000-4000-8000-0000000000ac"
	starterUnlitLamp = "00000000-0000-4000-8000-0000000000ad"

	// starterSecret is written to every column that must not be copied.
	starterSecret = "zzprivate"
)

// cell is the place of a tile in the land's bytes.
func cell(x, y int) string {
	return fmt.Sprint(sim.StartArea().Index(x, y))
}

func execAll(t *testing.T, f *integrationFixture, statements ...string) {
	t.Helper()
	for _, q := range statements {
		if _, err := f.Pool.Exec(t.Context(), q); err != nil {
			t.Fatalf("%v\n%.300s", err, q)
		}
	}
}

// livedInVillage is the starter village with everything in it that a copy must not
// have.
func livedInVillage(t *testing.T) *integrationFixture {
	t.Helper()
	f := livingVillage(t)
	ids := strings.NewReplacer("{player}", starterPlayer, "{traveler}", starterTraveler, "{castle}", starterCastle,
		"{tree}", starterTree, "{fence}", starterFence, "{tent}", starterTent,
		"{lamp}", starterLamp, "{unlitlamp}", starterUnlitLamp,
		"{playerlook}", string(sim.OutfitSpriteID(starterPlayer)), "{oldlook}", string(sim.OutfitSpriteID("someone gone")),
		"{villagerlook}", string(sim.OutfitSpriteID("a villager")))
	at := func(x, y int) string { // the middle of a tile
		p := sim.TilePos{X: x, Y: y}.Center()
		return fmt.Sprintf("%v, %v", p.X, p.Y)
	}
	for _, q := range []string{
		// One state for every asset that has none, in our own art.
		`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h)
		 SELECT id, 'default', 'res://assets/x.png', 0, 0, 1, 1 FROM asset a WHERE NOT EXISTS (SELECT 1 FROM asset_state s WHERE s.asset_id = a.id)`,
		`UPDATE asset_state SET sheet = 'res://assets/x.png' WHERE sheet NOT LIKE 'res://%'`,
		// A player with a tent, and a traveler.
		`INSERT INTO actor (id, display_name, current_x, current_y, login_username, admin, coins) VALUES ('{player}', 'Playername', 9, 11, 'playerlogin', true, 77)`,
		`INSERT INTO visitor (actor_id, display_name, archetype, origin, disposition, position_x, position_y, expires_at, phase, snapshot_gen, payload)
		 VALUES ('{traveler}', 'Travelername', 'peddler', 'Boston', 'kind', 0, 8, now(), 'arriving', 1, '')`,
		`INSERT INTO village_object (id, asset_id, x, y, placed_by, display_name, owner_actor_id)
		 SELECT '{tent}', id, ` + at(9, 11) + `, '', 'Tentname', '{player}' FROM asset WHERE name = 'Smithy' LIMIT 1`,
		`INSERT INTO structure (id, display_name) VALUES ('{tent}', 'Tentname')`,
		// Looks made for one actor: a player's, one that nobody wears any more, and a
		// villager's. And looks of the game: one that only a player wears, and one that
		// nobody does.
		`INSERT INTO npc_sprite (id, name, sheet, frame_width, frame_height) VALUES
		   ('{playerlook}', 'Playerlook', 'res://assets/p.png', 1, 1),
		   ('{oldlook}', 'Oldlook', 'res://assets/p.png', 1, 1),
		   ('{villagerlook}', 'Villagerlook', 'res://assets/p.png', 1, 1),
		   ('00000000-0000-4000-8000-0000000000c2', 'Stocklook', 'res://assets/p.png', 1, 1),
		   ('00000000-0000-4000-8000-0000000000c3', 'Unwornlook', 'res://assets/p.png', 1, 1)`,
		`INSERT INTO npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
		 VALUES ('{playerlook}', 'south', 'idle', 0, 1, 1)`,
		`UPDATE actor SET sprite_id = '{playerlook}' WHERE id = '{player}'`,
		`UPDATE actor SET sprite_id = '{villagerlook}'
		 WHERE id = (SELECT id FROM actor WHERE login_username IS NULL ORDER BY id LIMIT 1)`,
		`INSERT INTO actor (id, display_name, current_x, current_y, login_username, sprite_id)
		 VALUES ('00000000-0000-4000-8000-0000000000c4', 'Playertwo', 9, 11, 'secondlogin', '00000000-0000-4000-8000-0000000000c2')`,
		// A building and a tree in bought art.
		`INSERT INTO asset (id, name, category, is_obstacle) VALUES ('{castle}', 'Bought House', 'structure', true), ('{tree}', 'Tree 1', 'tree', true)`,
		`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h) VALUES
		 ('{castle}', 'default', '/tilesets/tiny-swords/house.png', 0, 0, 1, 1), ('{tree}', 'boughtstate', '/tilesets/tiny-swords/tree.png', 0, 0, 1, 1)`,
		`INSERT INTO village_object (id, asset_id, x, y, placed_by, display_name) VALUES ('{castle}', '{castle}', ` + at(76, 35) + `, '', 'Castlename')`,
		`INSERT INTO village_object (id, asset_id, x, y, placed_by, display_name, current_state) VALUES ('{tree}', '{tree}', ` + at(-10, -12) + `, '', '', 'boughtstate')`,
		`INSERT INTO structure (id, display_name) VALUES ('{castle}', 'Castlename')`,
		`UPDATE village_terrain SET data = set_byte(set_byte(data, ` + cell(80, 25) + `, 9), ` + cell(-55, -12) + `, 5)`,
		// A broken fence.
		`INSERT INTO asset (id, name, category) VALUES ('{fence}', 'Test Fence', 'fence')`,
		`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h) VALUES
		 ('{fence}', 'h', 'res://assets/f.png', 0, 0, 1, 1), ('{fence}', 'h-broken', 'res://assets/f.png', 0, 0, 1, 1)`,
		`INSERT INTO asset_state_tag (state_id, tag) SELECT id, 'minor-of-h' FROM asset_state WHERE asset_id = '{fence}' AND state = 'h-broken'`,
		`INSERT INTO village_object (id, asset_id, x, y, placed_by, display_name, current_state, tags, damaged_at)
		 VALUES ('{fence}', '{fence}', ` + at(20, -12) + `, '', '', 'h-broken', '{minor-work,keep}', now())`,
		// What a storm left on a road.
		`INSERT INTO village_object (asset_id, x, y, placed_by, display_name)
		 SELECT id, ` + at(23, -12) + `, '', '' FROM asset WHERE name = 'Storm Stump'`,
		// What lies on a closed road, in a village whose signs are not in the copy.
		`INSERT INTO village_object (asset_id, x, y, placed_by, display_name, current_state)
		 SELECT id, ` + at(24, -12) + `, '', '', 'default' FROM asset WHERE name = 'Road mire, north to south, 1 wide'`,
		// Two lamps, one lit and one not, as an export at some hour finds them.
		`INSERT INTO asset (id, name, category) VALUES ('{lamp}', 'Test Lamp', 'prop')`,
		`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h) VALUES
		 ('{lamp}', 'lit', 'res://assets/l.png', 0, 0, 1, 1), ('{lamp}', 'unlit', 'res://assets/l.png', 0, 0, 1, 1)`,
		`INSERT INTO asset_state_tag (state_id, tag) SELECT id, CASE state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
		 FROM asset_state WHERE asset_id = '{lamp}'`,
		`INSERT INTO village_object (id, asset_id, x, y, placed_by, display_name, current_state) VALUES
		 ('{lamp}', '{lamp}', ` + at(21, -12) + `, '', '', 'lit'), ('{unlitlamp}', '{lamp}', ` + at(22, -12) + `, '', '', 'unlit')`,
		// Settings: one of the engine's, one of this server's, and one nobody knows.
		`INSERT INTO setting (key, value) VALUES ('road_stump_days', '4'), ('agent_ticks_paused', 'true'), ('court_request_mail_to', 'clerk'), ('night_watch_players', '` + starterSecret + `'), ('secret_token', '` + starterSecret + `')`,
		`UPDATE world_state SET town_chest_coins = 123`,
		`DELETE FROM actor_need`, `DELETE FROM actor_inventory`, `DELETE FROM object_refresh`,
		`INSERT INTO actor_need (actor_id, key, value) SELECT id, 'hunger', 9 FROM actor`,
		`INSERT INTO actor_inventory (actor_id, item_kind, quantity, bought_from)
		 SELECT a.id, (SELECT min(name) FROM item_kind), 3, '` + starterSecret + `' FROM actor a`,
		`INSERT INTO actor_narrative_state (actor_id, seed_text, evolving_summary, about_me)
		 SELECT id, '` + starterSecret + `', '` + starterSecret + `', '` + starterSecret + `' FROM actor`,
		`INSERT INTO refresh_attribute (name, display_label, sort_order) VALUES ('hunger', 'Hunger', 1) ON CONFLICT DO NOTHING`,
		`INSERT INTO object_refresh (object_id, amount, attribute, available_quantity, max_quantity, refresh_mode, refresh_period_hours)
		 SELECT o.id, -1, 'hunger', 1, 8, 'periodic', 24 FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.category = 'crops'`,
		`INSERT INTO migrations_applied (migration_name) VALUES ('LLM-2-b'), ('LLM-10-a')`,
		// Things of a traveler and of nobody known, and a lamp on a lamp on the tent.
		`INSERT INTO village_object (id, asset_id, x, y, placed_by, display_name, owner_actor_id, attached_to)
		 SELECT n.id::uuid, a.id, ` + at(10, -12) + `, '', 'Lostname', n.owner, n.parent::uuid FROM (SELECT id FROM asset WHERE name = 'Notice Board' LIMIT 1) a, (VALUES
		   ('00000000-0000-4000-8000-0000000000b1', '{traveler}', NULL), ('00000000-0000-4000-8000-0000000000b2', 'gone', NULL),
		   ('00000000-0000-4000-8000-0000000000b3', NULL, '{tent}'), ('00000000-0000-4000-8000-0000000000b4', NULL, '00000000-0000-4000-8000-0000000000b3')) n (id, owner, parent)`,
		`INSERT INTO object_refresh (object_id, amount, attribute, refresh_mode) VALUES ('00000000-0000-4000-8000-0000000000b4', -1, 'hunger', 'continuous')`,
		// What the migrations that dropped bought buildings kept, as they make it.
		`CREATE TABLE llm1295_dropped_asset (asset_id uuid PRIMARY KEY)`,
		`CREATE TABLE llm1299_dropped_asset (asset_id uuid PRIMARY KEY, snapshot jsonb NOT NULL)`,
		`CREATE TABLE llm1309_dropped_asset (asset_id uuid PRIMARY KEY, snapshot jsonb NOT NULL)`,
		`INSERT INTO llm1295_dropped_asset VALUES ('{castle}')`,
		`INSERT INTO llm1299_dropped_asset VALUES ('{castle}', '{"asset": "` + starterSecret + `"}')`,
		`INSERT INTO llm1309_dropped_asset VALUES ('{castle}', '{"asset": "` + starterSecret + `"}')`,
		// A name in a text that is copied.
		`UPDATE village_object SET display_name = 'Someone at Home' WHERE id = '{fence}'`,
		`UPDATE village_object SET placed_by = 'home' WHERE id = '{fence}'`,
		`UPDATE village_object SET owner = 'wendy', wear = 50, equipment_use = 50, damaged_at = COALESCE(damaged_at, NULL)`,
	} {
		execAll(t, f, ids.Replace(q))
	}
	// Mark every other text column that must not be copied. Those with a rule of
	// their own refuse it, and that is fine.
	marked := 0
	for _, table := range starterTables {
		for _, c := range strings.Fields(table.leave) {
			if table.name == "actor" && c == "login_username" {
				continue // it is what makes a player
			}
			if _, err := f.Pool.Exec(t.Context(), fmt.Sprintf(`UPDATE public.%s SET %s = '%s'`, table.name, c, starterSecret)); err == nil {
				marked++
			}
		}
	}
	if marked < 8 {
		t.Fatalf("only %d columns were marked", marked)
	}
	return f
}

func mustExport(t *testing.T, f *integrationFixture) *StarterVillage {
	t.Helper()
	v, err := ExportStarterVillage(t.Context(), f.Pool)
	if err != nil {
		t.Fatalf("ExportStarterVillage: %v", err)
	}
	return v
}

func count(t *testing.T, f *integrationFixture, q string, args ...any) int {
	t.Helper()
	var n int
	if err := f.Pool.QueryRow(t.Context(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%v\n%.300s", err, q)
	}
	return n
}

func TestIntegration_StarterVillage(t *testing.T) {
	live := livedInVillage(t)
	before := mapDigest(t, live)
	v := mustExport(t, live)
	if mapDigest(t, live) != before {
		t.Error("the export changed the village it read")
	}
	for _, word := range []string{starterSecret, "Playername", "playerlogin", "Playertwo", "secondlogin", "Playerlook", "Oldlook",
		"Travelername", "Tentname", "Lostname", "Castlename", "dropped_asset", "Bought House", "tiny-swords", "wendy", "secret_token", "agent_ticks_paused", "court_request_mail_to"} {
		if bytes.Contains(v.SQL, []byte(word)) {
			t.Errorf("the copy has %q in it", word)
		}
	}
	if got := strings.Join(v.Migrations, " "); got != "LLM-10-a LLM-2-b" {
		t.Errorf("migrations = %q", got)
	}
	if notes := strings.Join(v.Notes, "\n"); !strings.Contains(notes, "secret_token") || strings.Contains(notes, starterSecret) {
		t.Errorf("the notes must name the unknown setting and not its value:\n%s", notes)
	}
	for _, note := range []string{"left out: 1 x Bought House", "left out: 1 x Smithy (owned)", "left out: 1 x Storm Stump"} {
		if !strings.Contains(strings.Join(v.Notes, "\n"), note) {
			t.Errorf("no note %q in:\n%s", note, strings.Join(v.Notes, "\n"))
		}
	}
	if places := strings.Join(v.Names["home"], "\n"); len(v.Names) != 1 || !strings.Contains(places, "Someone at Home") ||
		strings.Contains(places, "home_structure_id") {
		t.Errorf("names found = %v, want the text with \"Home\" and no column names", v.Names)
	}
	if again := mustExport(t, live); !bytes.Equal(v.SQL, again.SQL) {
		t.Error("two exports of one village differ")
	}

	plain := livingVillage(t)
	objects, actors := count(t, plain, `SELECT count(*) FROM village_object`), count(t, plain, `SELECT count(*) FROM actor`)

	f := newFixture(t)
	execAll(t, f, `INSERT INTO world_state (id, phase) VALUES (1, 'night')`, string(v.SQL))
	if _, err := f.Pool.Exec(t.Context(), string(v.SQL)); err == nil {
		t.Error("the copy loaded a second time, over a village")
	}

	for _, c := range []struct {
		what, query string
		want        int
	}{
		{"players", `SELECT count(*) FROM actor WHERE login_username IS NOT NULL OR admin`, 0},
		{"villagers and beasts", `SELECT count(*) FROM actor`, actors},
		// The starter village's own, with a fence, a tree and two lamps.
		{"objects", `SELECT count(*) FROM village_object`, objects + 4},
		{"things with a placer", `SELECT count(*) FROM village_object WHERE placed_by <> ''`, 0},
		{"worn or broken things", `SELECT count(*) FROM village_object WHERE wear + equipment_use > 0 OR damaged_at IS NOT NULL`, 0},
		{"the fence is whole", `SELECT count(*) FROM village_object WHERE id = '` + starterFence + `' AND current_state = 'h' AND tags = '{keep}'`, 1},
		{"the bought tree is one of ours", `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id
			WHERE o.id = '` + starterTree + `' AND a.category = 'tree' AND a.id <> '` + starterTree + `' AND o.current_state = a.default_state`, 1},
		{"assets with no state", `SELECT count(*) FROM asset a WHERE NOT EXISTS (SELECT 1 FROM asset_state s WHERE s.asset_id = a.id)`, 0},
		{"a house lot stays cleared", `SELECT get_byte(data, ` + cell(80, 25) + `) FROM village_terrain`, int(sim.TerrainCleared)},
		{"water stays", `SELECT get_byte(data, ` + cell(-55, -12) + `) FROM village_terrain`, int(sim.TerrainShallowWater)},
		{"looks of a villager and of the game", `SELECT count(*) FROM npc_sprite WHERE name IN ('Villagerlook', 'Stocklook', 'Unwornlook')`, 3},
		{"needs above zero", `SELECT count(*) FROM actor_need WHERE value <> 0`, 0},
		{"villagers with stock", `SELECT count(*) FROM actor_inventory WHERE quantity = 3 AND bought_from IS NULL`, actors},
		{"sources not full", `SELECT count(*) FROM object_refresh WHERE available_quantity <> max_quantity`, 0},
		{"the town chest", `SELECT town_chest_coins FROM world_state`, 123},
		{"settings", `SELECT count(*) FROM setting`, 2},
		{"the starter mark", `SELECT count(*) FROM setting WHERE key = 'village_layout' AND value = 'starter'`, 1},
		{"villagers away from home", `SELECT count(*) FROM actor WHERE home_structure_id IS NOT NULL AND inside_structure_id IS DISTINCT FROM home_structure_id`, 0},
	} {
		if got := count(t, f, c.query); got != c.want {
			t.Errorf("%s: %d, want %d", c.what, got, c.want)
		}
	}
	for _, table := range strings.Fields(starterLeftOut) {
		if count(t, f, `SELECT count(to_regclass($1))`, "public."+quoteIdent(table)) == 0 {
			continue // dropped since
		}
		if n := count(t, f, `SELECT count(*) FROM public.`+quoteIdent(table)); n != 0 {
			t.Errorf("%s has %d rows", table, n)
		}
	}
	// The id counters are past the copied ids.
	execAll(t, f, `INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h) SELECT id, 'new', 'res://n.png', 0, 0, 1, 1 FROM asset LIMIT 1`)

	// The engine starts on it, the generator lays it out, and the engine starts again.
	for _, step := range []string{"as shipped", "laid out"} {
		if step == "laid out" {
			if _, err := LayVillageOut(t.Context(), f.Pool, 21); err != nil {
				t.Fatalf("LayVillageOut on the copy: %v", err)
			}
		}
		w, err := LoadWorld(context.Background(), NewRepository(f.Pool), false)
		if err != nil {
			t.Fatalf("LoadWorld, %s: %v", step, err)
		}
		if len(w.Actors) != actors {
			t.Errorf("%s: %d actors in the world, want %d", step, len(w.Actors), actors)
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

// A new village has the right phase and the right lamps as soon as the engine runs,
// at any hour, and whatever the hour of the export was.
func TestIntegration_StarterVillageStartsInTheRightPhase(t *testing.T) {
	v := mustExport(t, livedInVillage(t))
	f := newFixture(t)
	execAll(t, f, string(v.SQL))
	// The last change was 6 hours ago and the next is 6 hours away, so the test never
	// runs near one.
	now := time.Now().UTC()
	last, next := now.Add(-6*time.Hour).Format("15:04"), now.Add(6*time.Hour).Format("15:04")
	for _, c := range []struct {
		phase             sim.Phase
		dawn, dusk, lamps string
	}{{sim.PhaseDay, last, next, "unlit"}, {sim.PhaseNight, next, last, "lit"}} {
		w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
		if err != nil {
			t.Fatalf("LoadWorld: %v", err)
		}
		w.Settings.DawnTime, w.Settings.DuskTime, w.Settings.Location = c.dawn, c.dusk, time.UTC

		ctx, cancel := context.WithCancel(t.Context())
		go w.Run(ctx)
		go sim.RunPhaseTicker(ctx, w)
		want := fmt.Sprint(c.phase, " ", c.lamps, " ", c.lamps)
		var got string
		for deadline := time.Now().Add(3 * time.Second); got != want && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			s := w.Published()
			got = fmt.Sprint(s.Phase, " ", s.VillageObjects[starterLamp].CurrentState, " ", s.VillageObjects[starterUnlitLamp].CurrentState)
		}
		cancel()
		if got != want {
			t.Errorf("phase and lamps after the start: %s, want %s", got, want)
		}
	}
}

// The export does without the logins of the first version.
func TestIntegration_StarterVillageWithoutOldLogins(t *testing.T) {
	f := livingVillage(t)
	execAll(t, f, `DROP TABLE IF EXISTS user_profile, "user" CASCADE`)
	mustExport(t, f)
}

// A villager in a bought sprite stops the export.
func TestIntegration_StarterVillageRefusesBoughtSprites(t *testing.T) {
	f := livingVillage(t)
	execAll(t, f, `INSERT INTO npc_sprite (id, name, sheet, frame_width, frame_height) VALUES ('`+starterTree+`', 'Bought', '/tilesets/x.png', 1, 1)`,
		`UPDATE actor SET sprite_id = '`+starterTree+`', display_name = 'Drawnname' WHERE id = (SELECT id FROM actor ORDER BY id LIMIT 1)`)
	if _, err := ExportStarterVillage(t.Context(), f.Pool); err == nil || !strings.Contains(err.Error(), "Drawnname") {
		t.Errorf("err = %v, want one that names Drawnname", err)
	}
}

// A load that fails leaves nothing behind, the id counters included.
func TestIntegration_StarterVillageLoadsWhollyOrNotAtAll(t *testing.T) {
	live := livedInVillage(t)
	v := mustExport(t, live)
	f := newFixture(t)
	const state = `SELECT md5((SELECT count(*) FROM asset)::text || (SELECT last_value FROM asset_state_id_seq) || (SELECT count(*) FROM setting))`
	var before, after string
	if err := f.Pool.QueryRow(t.Context(), state).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Pool.Exec(t.Context(), "BEGIN;\n"+string(v.SQL)+"\nSELECT 1/0;\nCOMMIT;"); pgErrCode(err) != "22012" {
		t.Fatalf("err = %v, want the division by zero after the load", err)
	}
	f.Pool.Reset()
	if err := f.Pool.QueryRow(t.Context(), state).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Error("a load that failed left something behind")
	}
}

// A column that starter_tables.go does not name stops the export: someone has to
// decide whether it may be published.
func TestIntegration_StarterVillageRefusesUnknownColumns(t *testing.T) {
	f := livingVillage(t)
	for _, c := range []struct{ change, back, want string }{
		{`ALTER TABLE actor ADD COLUMN diary text`, `ALTER TABLE actor DROP COLUMN diary`, "actor.diary is not named"},
		{`CREATE TABLE gossip (id int)`, `DROP TABLE gossip`, "gossip.id is not named"},
		{`ALTER TABLE actor DROP COLUMN role`, `ALTER TABLE actor ADD COLUMN role varchar(50)`, "actor.role is not in the database"},
	} {
		execAll(t, f, c.change)
		if _, err := ExportStarterVillage(t.Context(), f.Pool); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.change, err, c.want)
		}
		execAll(t, f, c.back)
	}
	mustExport(t, f)
}

func TestWordsIn(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       int
	}{
		{"('Jeff', 1)", "jeff", 1},
		{"jefferson and JEFF. Jeff", "jeff", 2},
		{"jefferson", "jeff", 0},
		{"homework", "work", 0},
		{"from Élodie, élodie", "élodie", 2},
		{"Eléodie", "odie", 0},
		{"İİ jeff", "jeff", 1},
		{"", "jeff", 0},
	} {
		if got := wordsIn(c.text, c.word); len(got) != c.want {
			t.Errorf("wordsIn(%q, %q) = %v, want %d places", c.text, c.word, got, c.want)
		}
	}
}
