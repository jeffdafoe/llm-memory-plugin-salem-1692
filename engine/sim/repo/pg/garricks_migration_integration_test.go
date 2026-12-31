package pg

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1528, part 3: the sawyer, his son who fells the trees, and their cottage.

const (
	jothamID        = "d06386ee-6d70-5481-ade9-628ac6de8bde"
	enosID          = "f13377a2-0ff4-59f4-bf61-a4fefeadc8ce"
	garrickCottage  = "2315e78e-45f6-5156-a9fc-b5bf0891e015"
	garrickWright   = "019d0000-0000-7000-8000-00000000152a"
	garrickWorkshop = "019d0000-0000-7000-8000-00000000152b"
	garrickJoiner   = "019d0000-0000-7000-8000-00000000152d"
	garrickDozer    = "019d0000-0000-7000-8000-00000000152e"
	garricksUp      = "LLM-1528c-garricks_up.sql"
	garricksDown    = "LLM-1528c-garricks_down.sql"
)

// seedSawmillVillage is a village with the sawmill, its goods, a wright, another who buys
// boards already, a man who stands where the cottage comes, and no sawyer yet.
func seedSawmillVillage(t *testing.T, f *integrationFixture) {
	t.Helper()
	seedArcheryRange(t, f)
	mustSaw(t, f, "up")
	mustSaw(t, f, "goods up")
	execAll(t, f,
		`INSERT INTO attribute_definition (slug, display_name) VALUES ('merchant', 'Merchant'), ('businessowner', 'Business Owner'), ('forage_range', 'Forager'), ('worker', 'Worker') ON CONFLICT DO NOTHING`,
		`INSERT INTO asset (id, name, category, anchor_x, anchor_y, is_obstacle, footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y)
		 SELECT '019d0000-0000-7000-8000-00000000152c', 'House South (Small)', 'structure', 0.5625, 0.707, true, 2, 2, 4, 1, 1, 1 WHERE NOT EXISTS (SELECT 1 FROM asset WHERE name = 'House South (Small)')`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, tags, snapshot_gen, placed_by) SELECT '`+garrickWorkshop+`', 640, -640, id, 'Workshop', 'open', '{business,wright}', 7, 'home' FROM asset WHERE name = 'House South (Small)'`,
		`INSERT INTO structure (id, display_name, snapshot_gen) VALUES ('`+garrickWorkshop+`', 'Workshop', 9)`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y, work_structure_id) VALUES ('`+garrickWright+`', 'Test Wright', 'test-wright', 10, -10, '`+garrickWorkshop+`')`,
		`INSERT INTO actor_attribute (actor_id, slug, params) VALUES ('`+garrickWright+`', 'worker', '{"restock": [{"max": 10, "item": "nail", "source": "buy"}]}')`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y, work_structure_id) VALUES
		 ('`+garrickJoiner+`', 'Test Joiner', 'test-joiner', 11, -10, '`+garrickWorkshop+`'), ('`+garrickDozer+`', 'Test Dozer', 'test-dozer', -46, -13, NULL)`,
		`INSERT INTO actor_attribute (actor_id, slug, params) VALUES ('`+garrickJoiner+`', 'worker', '{"restock": [{"max": 10, "item": "nail", "source": "buy"}, {"max": 6, "item": "board", "source": "buy"}]}')`)
}

// The village, its people and its land.
func garrickRows(t *testing.T, f *integrationFixture) (s string) {
	t.Helper()
	if err := f.Pool.QueryRow(t.Context(), `SELECT concat_ws(E'\n',
		(SELECT jsonb_agg(to_jsonb(o) ORDER BY o.id) FROM village_object o), (SELECT jsonb_agg(to_jsonb(s) ORDER BY s.id) FROM structure s),
		(SELECT jsonb_agg(to_jsonb(a) - 'created_at' - 'last_seen_at' ORDER BY a.id) FROM actor a), (SELECT jsonb_agg(to_jsonb(i) ORDER BY i.actor_id, i.item_kind) FROM actor_inventory i),
		(SELECT jsonb_agg(to_jsonb(a) ORDER BY a.actor_id, a.slug) FROM actor_attribute a), (SELECT jsonb_agg(g ORDER BY g.x, g.y) FROM llm1528_ground g),
		(SELECT md5(data) FROM village_terrain),
		(SELECT count(*) FROM npc_sprite), (SELECT count(*) FROM actor_need), (SELECT count(*) FROM npc_acquaintance))`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// They come in, a rerun changes nothing, two saves keep them, and the engine sees a sawyer
// with his mill and stock, a woodcutter who works there too, and a way to work for both.
func TestTheGarricksMoveIn_Integration(t *testing.T) {
	f := beforeThings(t, newFixture(t))
	ctx := t.Context()
	if n := buryingCount(t, f, `SELECT count(*) FROM actor`); n != 0 {
		t.Fatalf("a village without the sawmill got %d people", n)
	}
	seedSawmillVillage(t, f)
	empty := garrickRows(t, f)
	up, down := readMigrationsFile(t, garricksUp), readMigrationsFile(t, garricksDown)
	execAll(t, f, up, down, down)
	if got := garrickRows(t, f); got != empty {
		t.Errorf("up and down left something:\n got %s\nwant %s", got, empty)
	}
	// The boards can be all that the wright still keeps by then.
	execAll(t, f, up, `UPDATE actor_attribute SET params = '{"trade": "carts", "restock": [{"max": 6, "item": "board", "source": "buy"}]}' WHERE actor_id = '`+garrickWright+`'`, down)
	if n := buryingCount(t, f, `SELECT count(*) FROM actor_attribute WHERE actor_id = '`+garrickWright+`' AND params = '{"trade": "carts", "restock": []}'`); n != 1 {
		t.Error("the down spoiled what else the wright's row says")
	}
	execAll(t, f, `UPDATE actor_attribute SET params = '{"restock": [{"max": 10, "item": "nail", "source": "buy"}]}' WHERE actor_id = '`+garrickWright+`'`)
	execAll(t, f, up)
	first := garrickRows(t, f)
	if n := buryingCount(t, f, `SELECT count(*) FROM actor WHERE id = '`+garrickDozer+`' AND current_x = -45 AND current_y = -9`); n != 1 {
		t.Error("the man who stood where the cottage comes did not step out")
	}
	execAll(t, f, up)
	if garrickRows(t, f) != first {
		t.Error("the rerun changed the village")
	}

	afterThings(t, f)
	for range 2 {
		w := loadBuryingWorld(ctx, t, f)
		if err := SaveWorld(ctx, NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
			t.Fatalf("SaveWorld: %v", err)
		}
	}
	w := loadBuryingWorld(ctx, t, f)
	jotham, enos := w.Actors[jothamID], w.Actors[enosID]
	if jotham == nil || enos == nil {
		t.Fatal("after two saves one of them is gone")
	}
	for _, a := range []*sim.Actor{jotham, enos} {
		if a.Kind != sim.KindNPCStateful {
			t.Errorf("%s is of kind %v, want one with an agent of their own", a.DisplayName, a.Kind)
		}
		if a.SpriteID != sim.OutfitSpriteID(a.ID) {
			t.Errorf("%s wears %s, want %s", a.DisplayName, a.SpriteID, sim.OutfitSpriteID(a.ID))
		}
		if a.HomeStructureID != garrickCottage || a.WorkStructureID != sawRange {
			t.Errorf("%s lives at %q and works at %q", a.DisplayName, a.HomeStructureID, a.WorkStructureID)
		}
		sprite := w.Sprites[a.SpriteID]
		if sprite == nil {
			t.Fatalf("%s has no look", a.DisplayName)
		}
		if _, err := sim.ValidateFarmerOutfit(sprite.Layers); err != nil {
			t.Errorf("%s: %v", a.DisplayName, err)
		}
		if _, err := sim.MoveActor(a.ID, sim.NewStructureEnterDestination(sawRange), false, time.Now().UTC()).Fn(w); err != nil {
			t.Fatalf("%s, from his door to the mill: %v", a.DisplayName, err)
		}
		if a.MoveIntent == nil || len(a.MoveIntent.Path) == 0 {
			t.Errorf("%s: no way from his door to the mill", a.DisplayName)
		}
	}
	if p := jotham.RestockPolicy; p == nil || !p.ProducesOrForages(sim.BoardItemKind) || !p.ProducesOrForages("firewood") || len(p.BuyEntries()) != 1 || p.BuyEntries()[0].Item != "log" {
		t.Errorf("Jotham's trade is %+v", p)
	}
	if p := enos.RestockPolicy; p == nil || len(p.ForageEntries()) != 1 || p.ForageEntries()[0].Item != "log" {
		t.Errorf("Enos's trade is %+v", p)
	}
	if _, ranged := enos.Attributes[sim.AttrForageRange]; !ranged || jotham.BusinessownerState == nil || enos.BusinessownerState != nil {
		t.Error("the mill is Jotham's, and Enos is the one who goes out into the wood")
	}
	if p := w.Actors[garrickWright].RestockPolicy; p == nil || len(p.BuyEntries()) != 2 {
		t.Errorf("the wright buys %+v, want nails and boards", p)
	}
	mill := w.VillageObjects[sawRange]
	if mill.OwnerActorID != jothamID || strings.Join(mill.Tags, " ") != "business sawmill" {
		t.Errorf("the mill is %q's, tags %v", mill.OwnerActorID, mill.Tags)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.category = 'sawmill' AND o.owner_actor_id = '`+jothamID+`' AND o.current_state = 'default'`); n != 3 {
		t.Errorf("%d stacks are his and full, want 3", n)
	}
}

func TestTheGarricksRefuse_Integration(t *testing.T) {
	for _, c := range []struct{ name, way, change, want string }{
		{"the mill is somebody's", "up", `UPDATE village_object SET owner_actor_id = '` + sawWalker + `' WHERE id = '` + sawRange + `'`, "another keeper"},
		{"a stack is somebody's", "up", `UPDATE village_object SET owner_actor_id = '` + sawWalker + `' WHERE id = '` + sawLogs + `'`, "another keeper"},
		{"the mill has a tag", "up", `UPDATE village_object SET tags = '{shop}' WHERE id = '` + sawRange + `'`, "a tag already"},
		{"no boards in the catalog", "up", `DELETE FROM item_recipe WHERE output_item = 'board'`, "come first"},
		{"a thing where the cottage comes", "up", `INSERT INTO village_object (x, y, asset_id, display_name) SELECT -1440, -400, id, '' FROM asset WHERE name = 'Log Stack'`, "where the cottage comes"},
		{"water before the door", "up", `UPDATE village_terrain SET data = set_byte(data, (-10 + height - 68) * width - 45 + width - 160, 5)`, "not bare earth or grass"},
		{"the name is taken", "up", `UPDATE actor SET display_name = 'Enos Garrick' WHERE id = '` + sawWalker + `'`, "one of the two names"},
		{"they have begun to live here", "down", `INSERT INTO agent_action_log (actor_id, speaker_name, action_type, payload, result, source) VALUES ('` + jothamID + `', 'Jotham Garrick', 'spoke', '{}', 'ok', 'agent')`, "begun to live"},
		{"a lodger", "down", `UPDATE actor SET home_structure_id = '` + garrickCottage + `' WHERE id = '` + sawWalker + `'`, "somebody else lives"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := beforeThings(t, newFixture(t))
			seedSawmillVillage(t, f)
			script := readMigrationsFile(t, garricksUp)
			if c.way == "down" {
				execAll(t, f, script)
				script = readMigrationsFile(t, garricksDown)
			}
			if tag, err := f.Pool.Exec(t.Context(), c.change); err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("change: %v, %d rows", err, tag.RowsAffected())
			}
			before := garrickRows(t, f)
			_, err := f.Pool.Exec(t.Context(), script)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			f.Pool.Reset()
			if garrickRows(t, f) != before {
				t.Error("a refused run changed the village")
			}
		})
	}
}
