package pg

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1529: with a sawyer in the village, the smith's pile, the furnace's and one of the
// miller's go, the smith gathers no wood, the miller's other pile goes on, and who buys
// wood has a pile that shows it.
func TestWoodpilesStopRefilling_Integration(t *testing.T) {
	const (
		village  = "a3466561-f9e2-45b8-a4a0-61dd6fd0f6ba"
		furnace  = "e726445c-0495-451b-9b0d-180695681d59"
		millers  = "db542217-2f17-4874-83f6-6300e770bf12"
		millers2 = "9db54c39-acea-4d85-9ebf-69241fdc1a02"
		inn      = "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
		store    = "019d79ef-d9df-7f74-b155-4b413d04c1bd"
		buyers   = `village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name IN ('Woodpile (Axe)', 'Woodpile (Basket)', 'Woodpile (Saw)')`
		smith    = "019d0000-0000-7000-8000-000000001531"
		miller   = "019d0000-0000-7000-8000-000000001532"
		wood     = `{"max": 10, "item": "firewood", "source": "forage"}`
		withWood = `actor_attribute WHERE params -> 'restock' @> '[{"item": "firewood", "source": "forage"}]'`
	)
	f := newFixture(t)
	seedSawmillVillage(t, f)
	execAll(t, f,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES ('`+smith+`', 'Test Smith', 'test-smith', 12, -10), ('`+miller+`', 'Test Miller', 'test-miller', 13, -10)`,
		`INSERT INTO actor_attribute (actor_id, slug, params) VALUES ('`+smith+`', 'worker', '{"restock": [{"max": 20, "item": "nail", "source": "produce"}, `+wood+`]}'), ('`+miller+`', 'worker', '{"restock": [`+wood+`]}')`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, snapshot_gen, placed_by)
		 SELECT v.id::uuid, v.x, 640, a.id, 'Wood Pile', v.own, 7, 'home' FROM (VALUES ('`+village+`', 960, '`+smith+`'), ('`+furnace+`', 1024, '`+garrickWright+`'), ('`+millers+`', 1088, '`+miller+`'), ('`+millers2+`', 1152, '`+miller+`')) v (id, x, own), asset a WHERE a.name = 'Bloomery Woodpile'`,
		`INSERT INTO object_refresh (object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, gather_item, snapshot_gen)
		 SELECT id, 0, (x / 64 - 13)::int, 10, 'periodic', 24, 'firewood', 7 FROM village_object WHERE display_name = 'Wood Pile'`)
	// The Inn's keeper buys wood; the store's does not.
	execAll(t, f,
		`INSERT INTO actor_attribute (actor_id, slug, params) VALUES ('`+garrickWright+`', 'merchant', '{"restock": [{"max": 6, "item": "firewood", "source": "buy"}]}')`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, snapshot_gen, placed_by)
		 SELECT v.id::uuid, v.x, -640, a.id, 'Shop', v.own, 7, 'home' FROM (VALUES ('`+inn+`', 1600, '`+garrickWright+`'), ('`+store+`', 1900, '`+miller+`')) v (id, x, own), asset a WHERE a.name = 'Bloomery Woodpile'`)
	// Each pile with its own stock, none of them full: 2, 3, 4 and 5.
	stock := func(where string) (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(t.Context(), `SELECT COALESCE(string_agg(concat_ws(' ', object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours), ', ' ORDER BY object_id), '') FROM object_refresh WHERE object_id::text `+where).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	all, his, theirs := `<> ''`, `= '`+millers+`'`, `IN ('`+village+`', '`+furnace+`', '`+millers2+`')`
	wasAll, wasHis := stock(all), stock(his)
	up, down := readMigrationsFile(t, "LLM-1529-woodpiles_up.sql"), readMigrationsFile(t, "LLM-1529-woodpiles_down.sql")
	check := func(when string, refilling, gatherers, standing, buyersPiles int) {
		t.Helper()
		for _, c := range []struct {
			what, sql string
			want      int
		}{
			{"piles refill", `object_refresh WHERE gather_item = 'firewood'`, refilling},
			{"people gather wood", withWood, gatherers},
			{"free piles stand", `village_object WHERE display_name = 'Wood Pile'`, standing},
			{"buyers have a pile", buyers, buyersPiles},
		} {
			if n := buryingCount(t, f, `SELECT count(*) FROM `+c.sql); n != c.want {
				t.Errorf("%s: %d %s, want %d", when, n, c.what, c.want)
			}
		}
	}
	execAll(t, f, up)
	check("no sawyer yet", 4, 2, 4, 0)
	execAll(t, f, readMigrationsFile(t, garricksUp))
	for range 2 {
		execAll(t, f, up)
		check("with the sawyer", 1, 1, 1, 1)
	}
	if got := stock(his); got != wasHis {
		t.Errorf("the miller's pile is %q, want %q", got, wasHis)
	}
	if got := stock(theirs); got != "" {
		t.Errorf("the others still give wood: %q", got)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM actor_attribute WHERE actor_id = '`+smith+`' AND params = '{"restock": [{"max": 20, "item": "nail", "source": "produce"}]}'`); n != 1 {
		t.Error("the smith lost more than his wood")
	}
	// The engine loads and saves the village with the bare piles, and with the old ones back.
	for _, c := range []struct {
		when, script string
		refilling    int
		gatherers    int
		standing     int
		buyers       int
	}{{"saved", `SELECT 1`, 1, 1, 1, 1}, {"down and saved", down, 4, 2, 4, 0}, {"down again", down, 4, 2, 4, 0}, {"up again", up, 1, 1, 1, 1}} {
		execAll(t, f, c.script)
		for range 2 {
			w := loadBuryingWorld(t.Context(), t, f)
			if err := SaveWorld(t.Context(), NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
				t.Fatalf("SaveWorld: %v", err)
			}
		}
		check(c.when, c.refilling, c.gatherers, c.standing, c.buyers)
	}

	// The smith's pile was put back by hand somewhere else, and is taken away again. The
	// down gives back what was there first, once.
	execAll(t, f,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, snapshot_gen, placed_by) SELECT '`+village+`', 1300, 640, id, 'Wood Pile', '`+smith+`', 7, 'home' FROM asset WHERE name = 'Bloomery Woodpile'`,
		`INSERT INTO refresh_attribute (name, display_label) VALUES ('thirst', 'Thirst') ON CONFLICT DO NOTHING`,
		`INSERT INTO object_refresh (object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, attribute, gather_item, snapshot_gen) VALUES ('`+village+`', 0, 9, 9, 'periodic', 12, 'thirst', 'firewood', 7)`,
		`UPDATE actor_attribute SET params = '{"restock": [{"max": 3, "item": "firewood", "source": "forage"}]}' WHERE actor_id = '`+smith+`'`, up, down)
	if got := stock(all); got != wasAll {
		t.Errorf("after a pile was put back by hand, up and down: %q, want %q", got, wasAll)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM village_object WHERE id = '`+village+`' AND x = 960 AND owner_actor_id = '`+smith+`'`); n != 1 {
		t.Error("the smith's pile does not stand where it did")
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM actor_attribute WHERE actor_id = '`+smith+`' AND params = '{"restock": [`+wood+`]}'`); n != 1 {
		t.Error("the smith did not get his first line back")
	}

	// A pile put back by hand somewhere else, without stock, is left as it is by the down.
	execAll(t, f, up,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, snapshot_gen, placed_by) SELECT '`+village+`', 1300, 640, id, 'Wood Pile', '`+smith+`', 7, 'home' FROM asset WHERE name = 'Bloomery Woodpile'`, down)
	if n := buryingCount(t, f, `SELECT (SELECT count(*) FROM village_object WHERE id = '`+village+`' AND x = 1300) * 10 + (SELECT count(*) FROM object_refresh WHERE object_id = '`+village+`')`); n != 10 {
		t.Errorf("the pile that was put back by hand: %d, want it there and without stock (10)", n)
	}
	execAll(t, f, `UPDATE village_object SET x = 960 WHERE id = '`+village+`'`,
		`INSERT INTO object_refresh (object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, gather_item, snapshot_gen) VALUES ('`+village+`', 0, 2, 10, 'periodic', 24, 'firewood', 7)`)

	// A line to buy wood that he had all along stays beside the one he gets back; one that
	// he was given since stands in its place.
	const buys = `{"max": 4, "item": "firewood", "source": "buy"}`
	set := func(lines string) string {
		return `UPDATE actor_attribute SET params = '{"restock": [` + lines + `]}' WHERE actor_id = '` + smith + `'`
	}
	for _, c := range []struct{ what, before, since, want string }{
		{"he bought wood all along", buys + ", " + wood, "", buys + ", " + wood},
		{"he buys wood since", wood, buys, buys},
	} {
		execAll(t, f, set(c.before), up)
		if c.since != "" {
			execAll(t, f, set(c.since))
		}
		execAll(t, f, down)
		if n := buryingCount(t, f, `SELECT count(*) FROM actor_attribute WHERE actor_id = '`+smith+`' AND params = '{"restock": [`+c.want+`]}'`); n != 1 {
			t.Errorf("%s: his lines are not %s", c.what, c.want)
		}
	}

	// Saved by the engine with no other stock left in the village: what comes back outlives
	// the next saves too.
	save := func() {
		t.Helper()
		w := loadBuryingWorld(t.Context(), t, f)
		if err := SaveWorld(t.Context(), NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
			t.Fatalf("SaveWorld: %v", err)
		}
	}
	wasTheirs := stock(theirs)
	execAll(t, f, up, `DELETE FROM object_refresh`)
	save()
	save()
	execAll(t, f, down)
	save()
	save()
	if got := stock(all); got != wasTheirs {
		t.Errorf("down with nothing else left, and saved: %q, want %q", got, wasTheirs)
	}
}

// Each of the four who buy wood has a pile beside his place, with the three looks that
// follow his stock; people walk round it; and the art has the looks.
func TestTheBuyersPiles_Integration(t *testing.T) {
	places := []struct {
		name, id, owner, asset string
		dx, dy                 float64
	}{
		{"Inn", "019d98af-ac9b-7833-8e03-5a7015bb5b0c", "019d0000-0000-7000-8000-000000001541", "Woodpile (Saw)", 123, 56},
		{"Tavern", "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9", "019d0000-0000-7000-8000-000000001542", "Woodpile (Axe)", 162, -126},
		{"General Store", "019d79ef-d9df-7f74-b155-4b413d04c1bd", "019d0000-0000-7000-8000-000000001543", "Woodpile (Basket)", -108, -46},
		{"Bloomery", "f8cfa3c4-29f4-495e-aa4e-9a91005acde8", "019d0000-0000-7000-8000-000000001544", "Woodpile (Axe)", -140, 9},
	}
	f := newFixture(t)
	seedSawmillVillage(t, f)
	for i, p := range places {
		execAll(t, f,
			fmt.Sprintf(`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES ('%s', 'Keeper of the %s', 'test-keeper-%d', 14, -10)`, p.owner, p.name, i),
			fmt.Sprintf(`INSERT INTO actor_attribute (actor_id, slug, params) VALUES ('%s', 'merchant', '{"restock": [{"max": 6, "item": "firewood", "source": "buy"}]}')`, p.owner),
			fmt.Sprintf(`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, snapshot_gen, placed_by) SELECT '%s', %d, -640, id, '%s', '%s', 7, 'home' FROM asset WHERE name = 'Bloomery Woodpile'`, p.id, 640+640*i, p.name, p.owner))
	}
	execAll(t, f, readMigrationsFile(t, garricksUp), readMigrationsFile(t, "LLM-1529-woodpiles_up.sql"))
	w := loadBuryingWorld(t.Context(), t, f)
	for i, p := range places {
		var pile *sim.VillageObject
		for _, o := range w.VillageObjects {
			if string(o.OwnerActorID) == p.owner && string(o.ID) != p.id {
				pile = o
			}
		}
		if pile == nil {
			t.Errorf("%s: no pile", p.name)
			continue
		}
		asset := w.Assets[pile.AssetID]
		if asset.Name != p.asset || pile.Pos != (sim.WorldPos{X: float64(640+640*i) + p.dx, Y: -640 + p.dy}) || pile.DisplayName != "" || len(pile.Refreshes) != 0 {
			t.Errorf("%s: the pile is a %s: %+v", p.name, asset.Name, pile)
		}
		// From one side of it to the other, and from before it to behind it: round its ground.
		at := pile.Pos.Tile()
		x, y := at.X-sim.PadX, at.Y-sim.PadY
		walker := w.Actors[sawWalker]
		for _, way := range [][4]int{{x - 3, y, x + 3, y}, {x, y + 3, x, y - 4}} {
			walker.Pos, walker.MoveIntent = sim.VillageTile{X: way[0], Y: way[1]}.Grid(), nil
			if _, err := sim.MoveActor(sawWalker, sim.NewPositionDestination(sim.VillageTile{X: way[2], Y: way[3]}.Grid()), false, time.Now().UTC()).Fn(w); err != nil || walker.MoveIntent == nil || len(walker.MoveIntent.Path) == 0 {
				t.Fatalf("%s: no way past the pile: %v", p.name, err)
			}
			for _, step := range walker.MoveIntent.Path {
				if sx, sy := step.X-sim.PadX, step.Y-sim.PadY; sx >= x-1 && sx <= x+1 && sy <= y && sy >= y-asset.FootprintTop {
					t.Errorf("%s: the way goes through the pile at (%d, %d)", p.name, sx, sy)
				}
			}
		}
		// Which look for how many: the engine's part is TestStockStateFollowsWhatTheOwnerHolds's.
		looks := map[string]string{}
		for _, st := range asset.States {
			looks[st.State] = strings.Join(st.Tags, " ")
		}
		if len(looks) != 3 || looks["default"] != "stock-firewood-3" || looks["low"] != "stock-firewood-1" || looks["empty"] != "stock-firewood-0" {
			t.Errorf("%s: the looks are %v", p.name, looks)
		}
	}

	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Woodpile (Axe)", "Woodpile (Basket)", "Woodpile (Saw)"} {
		var sheet string
		var right, high int
		if err := f.Pool.QueryRow(t.Context(), `SELECT min(sheet), max(src_x + src_w), max(src_y + src_h) FROM asset_state s JOIN asset a ON a.id = s.asset_id WHERE a.name = $1 HAVING count(*) = 3 AND count(DISTINCT sheet) = 1`, name).Scan(&sheet, &right, &high); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		fh, err := os.Open(filepath.Join(filepath.Dir(dir), "client", strings.TrimPrefix(sheet, "res://")))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(fh)
		fh.Close()
		if err != nil || cfg.Width != right || cfg.Height != high {
			t.Errorf("%s: the sheet is %dx%d (%v), its looks reach to %dx%d", name, cfg.Width, cfg.Height, err, right, high)
		}
	}
}

// The miller's one pile is a new one in the middle of where his two were. He can walk to it
// and take from it, and it shows when it is bare.
func TestTheMillersPile_Integration(t *testing.T) {
	const (
		pile   = "db542217-2f17-4874-83f6-6300e770bf12"
		miller = "019d0000-0000-7000-8000-000000001532"
	)
	f := newFixture(t)
	seedSawmillVillage(t, f)
	execAll(t, f,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES ('`+miller+`', 'Test Miller', 'test-miller', 90, -60)`,
		`INSERT INTO actor_attribute (actor_id, slug, params) VALUES ('`+miller+`', 'worker', '{"restock": [{"max": 10, "item": "firewood", "source": "forage"}]}')`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, snapshot_gen, placed_by) SELECT '`+pile+`', 3145, -2117, id, 'Firewood', '`+miller+`', 7, 'home' FROM asset WHERE name = 'Bloomery Woodpile'`,
		`INSERT INTO object_refresh (object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, gather_item, snapshot_gen) VALUES ('`+pile+`', 0, 10, 10, 'periodic', 24, 'firewood', 7)`)
	was := winsladeRows(t, f)
	up, down := readMigrationsFile(t, "LLM-1529-woodpiles_up.sql"), readMigrationsFile(t, "LLM-1529-woodpiles_down.sql")
	execAll(t, f, readMigrationsFile(t, garricksUp), up, up, down, readMigrationsFile(t, garricksDown))
	if got := winsladeRows(t, f); got != was {
		t.Errorf("up and down left something:\n got %s\nwant %s", got, was)
	}
	execAll(t, f, readMigrationsFile(t, garricksUp), up)

	w := loadBuryingWorld(t.Context(), t, f)
	o := w.VillageObjects[pile]
	if o == nil || w.Assets[o.AssetID].Name != "Woodpile (Free)" || !w.Assets[o.AssetID].IsObstacle || o.DisplayName != "Firewood" {
		t.Fatalf("the miller's pile is %+v", o)
	}
	now := time.Now().UTC()
	if _, err := sim.MoveActor(miller, sim.NewObjectVisitDestination(pile), false, now).Fn(w); err != nil {
		t.Fatalf("to his pile: %v", err)
	}
	him := w.Actors[miller]
	if him.MoveIntent == nil || len(him.MoveIntent.Path) == 0 {
		t.Fatal("no way to his pile")
	}
	him.Pos, him.MoveIntent = him.MoveIntent.Path[len(him.MoveIntent.Path)-1], nil
	if x, y := him.Pos.X-sim.PadX, him.Pos.Y-sim.PadY; x < 96 || x > 98 || y != -66 {
		t.Errorf("he stands at (%d, %d), want right before the pile", x, y)
	}
	if _, got, row := sim.ResolveGatherSource(w.VillageObjects, w.Assets, him.Pos, miller, "", nil, sim.ForageItems(him.RestockPolicy)); got == nil || got.ID != pile || row == nil {
		t.Error("he cannot take from it where he stands")
	}
	looks := map[string]string{}
	for _, st := range w.Assets[o.AssetID].States {
		looks[st.State] = strings.Join(st.Tags, " ")
	}
	if len(looks) != 2 || looks["default"] != sim.TagBerries || looks["empty"] != sim.TagBare {
		t.Errorf("its looks are %v", looks)
	}
}

// Who stands on a pile's ground steps out before it, and the up refuses where he could not,
// and where it would stand in somebody's way. The down leaves alone what is not its own.
func TestTheBuyersPilesKeepClear_Integration(t *testing.T) {
	const (
		inn  = "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
		pile = "668dedcc-25da-5c61-bbfd-c2d9a86ec639" // the Inn's, at tile (23, -19)
	)
	// The Inn's own spot is tile (20, -20).
	seed := func(t *testing.T) *integrationFixture {
		t.Helper()
		f := newFixture(t)
		seedSawmillVillage(t, f)
		execAll(t, f,
			`INSERT INTO actor_attribute (actor_id, slug, params) VALUES ('`+garrickWright+`', 'merchant', '{"restock": [{"max": 6, "item": "firewood", "source": "buy"}]}')`,
			`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, snapshot_gen, placed_by) SELECT '`+inn+`', 640, -640, id, 'Inn', '`+garrickWright+`', 7, 'home' FROM asset WHERE name = 'Bloomery Woodpile'`,
			`DELETE FROM village_object WHERE id = '`+garrickWorkshop+`'`,
			`UPDATE actor SET current_x = 24, current_y = -19 WHERE id = '`+sawWalker+`'`,
			readMigrationsFile(t, garricksUp))
		return f
	}
	up, down := readMigrationsFile(t, "LLM-1529-woodpiles_up.sql"), readMigrationsFile(t, "LLM-1529-woodpiles_down.sql")

	f := seed(t)
	execAll(t, f, up)
	if n := buryingCount(t, f, `SELECT count(*) FROM actor WHERE id = '`+sawWalker+`' AND current_x = 23 AND current_y = -18`); n != 1 {
		t.Error("the man on the pile's ground did not step out before it")
	}

	for _, c := range []struct{ name, thing, want string }{
		{"a thing before it", `INSERT INTO village_object (x, y, asset_id, display_name) SELECT 23 * 32, -18 * 32, id, '' FROM asset WHERE name = 'Woodpile (Saw)'`, "no free ground"},
		{"where people wait", `INSERT INTO village_object (x, y, asset_id, display_name, loiter_offset_x, loiter_offset_y) SELECT 26 * 32, -19 * 32, id, 'Well', -2, 0 FROM asset WHERE name = 'Bloomery Woodpile'`, "in the way"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := seed(t)
			execAll(t, f, c.thing)
			_, err := f.Pool.Exec(t.Context(), up)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}

	t.Run("another thing with its id", func(t *testing.T) {
		f := seed(t)
		execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) SELECT '`+pile+`', 2000, 0, id, '', 7, 'home' FROM asset WHERE name = 'Bloomery Woodpile'`, up, down)
		if n := buryingCount(t, f, `SELECT count(*) FROM village_object WHERE id = '`+pile+`' AND x = 2000`); n != 1 {
			t.Error("the down took what the up had not put there")
		}
	})
}
