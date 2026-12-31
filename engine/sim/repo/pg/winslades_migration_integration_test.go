package pg

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1561, part 4: the keeper of the cider mill, his daughter and their cottage.

const (
	reubenID        = "63906433-71d4-510c-a868-563d315b0776"
	jerushaID       = "2bfeeb2e-7f0e-5fb6-8ba3-1de1b31a139b"
	winsladeCottage = "e0fcdc80-4595-5f05-928a-eb6235c4f662"
	winsladesUp     = "LLM-1561c-winslades_up.sql"
	winsladesDown   = "LLM-1561c-winslades_down.sql"
	millDoorUp      = "LLM-1561d-mill-door_up.sql"
)

// seedCiderVillage is a village with the mill and the goods, and no keeper yet.
func seedCiderVillage(t *testing.T, f *integrationFixture) {
	t.Helper()
	seedCiderMansion(t, f)
	mustCider(t, f, "up")
	mustCiderGoods(t, f, "up")
	execAll(t, f, readMigrationsFile(t, millDoorUp))
	execAll(t, f, `INSERT INTO attribute_definition (slug, display_name) VALUES ('merchant', 'Merchant'), ('businessowner', 'Business Owner'), ('worker', 'Worker') ON CONFLICT DO NOTHING`)
}

func winsladeRows(t *testing.T, f *integrationFixture) (s string) {
	t.Helper()
	if err := f.Pool.QueryRow(t.Context(), `SELECT concat_ws(E'\n',
		(SELECT jsonb_agg(to_jsonb(o) ORDER BY o.id) FROM village_object o), (SELECT jsonb_agg(to_jsonb(s) ORDER BY s.id) FROM structure s),
		(SELECT jsonb_agg(to_jsonb(a) - 'created_at' - 'last_seen_at' ORDER BY a.id) FROM actor a), (SELECT jsonb_agg(to_jsonb(i) ORDER BY i.actor_id, i.item_kind) FROM actor_inventory i),
		(SELECT jsonb_agg(to_jsonb(a) ORDER BY a.actor_id, a.slug) FROM actor_attribute a), (SELECT count(*) FROM npc_sprite), (SELECT count(*) FROM actor_need), (SELECT count(*) FROM npc_acquaintance))`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// They come in, a rerun changes nothing, two saves keep them, and the engine sees a
// keeper with an agent of his own, his trade, his goods and a way to his work.
func TestTheWinsladesMoveIn_Integration(t *testing.T) {
	f := beforeThings(t, newFixture(t))
	ctx := t.Context()
	if n := buryingCount(t, f, `SELECT count(*) FROM actor`); n != 0 {
		t.Fatalf("a village without the mill got %d people", n)
	}
	seedCiderVillage(t, f)
	empty := winsladeRows(t, f)
	up, down := readMigrationsFile(t, winsladesUp), readMigrationsFile(t, winsladesDown)
	execAll(t, f, up, down)
	if got := winsladeRows(t, f); got != empty {
		t.Errorf("up and down left something:\n got %s\nwant %s", got, empty)
	}
	execAll(t, f, up)
	first := winsladeRows(t, f)
	execAll(t, f, up)
	if winsladeRows(t, f) != first {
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
	reuben, jerusha := w.Actors[reubenID], w.Actors[jerushaID]
	if reuben == nil || jerusha == nil {
		t.Fatal("after two saves one of them is gone")
	}
	for _, a := range []*sim.Actor{reuben, jerusha} {
		if a.Kind != sim.KindNPCStateful {
			t.Errorf("%s is of kind %v, want one with an agent of their own", a.DisplayName, a.Kind)
		}
		if a.SpriteID != sim.OutfitSpriteID(a.ID) {
			t.Errorf("%s wears %s, want %s", a.DisplayName, a.SpriteID, sim.OutfitSpriteID(a.ID))
		}
		if a.HomeStructureID != winsladeCottage {
			t.Errorf("%s lives at %q", a.DisplayName, a.HomeStructureID)
		}
		sprite := w.Sprites[a.SpriteID]
		if sprite == nil {
			t.Fatalf("%s has no look", a.DisplayName)
		}
		if _, err := sim.ValidateFarmerOutfit(sprite.Layers); err != nil {
			t.Errorf("%s: %v", a.DisplayName, err)
		}
	}
	if reuben.WorkStructureID != ciderMansion || jerusha.WorkStructureID != "" {
		t.Errorf("work: %q and %q", reuben.WorkStructureID, jerusha.WorkStructureID)
	}
	if p := reuben.RestockPolicy; p == nil || !p.ProducesOrForages("cider") || !p.ProducesOrForages(sim.CiderKeg) || len(p.BuyEntries()) != 1 {
		t.Errorf("his trade is %+v", p)
	}
	if reuben.Goods.Count(sim.CiderKeg) != 30 || reuben.Goods.Count("apples") != 40 {
		t.Errorf("he has %v", reuben.Goods.Counts())
	}
	mill := w.VillageObjects[ciderMansion]
	if mill.OwnerActorID != reubenID || strings.Join(mill.Tags, " ") != "business cider-mill" {
		t.Errorf("the mill is %q's, tags %v", mill.OwnerActorID, mill.Tags)
	}
	// The engine walks him from his door to his work, and there he is inside: a way that
	// ends at the bay is not enough.
	now := time.Now().UTC()
	if _, err := sim.MoveActor(reubenID, sim.NewStructureEnterDestination(ciderMansion), false, now).Fn(w); err != nil {
		t.Fatalf("from his door to the mill: %v", err)
	}
	for i := 0; i < 80 && reuben.MoveIntent != nil; i++ {
		now = now.Add(sim.LocomotionTickInterval)
		if _, err := sim.EvaluateLocomotion(now).Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	if reuben.MoveIntent != nil || reuben.InsideStructureID != ciderMansion {
		t.Errorf("he stands at (%d, %d), inside %q, still walking: %v", reuben.Pos.X, reuben.Pos.Y, reuben.InsideStructureID, reuben.MoveIntent != nil)
	}
}

func TestTheWinsladesRefuse_Integration(t *testing.T) {
	for _, c := range []struct{ name, way, change, want string }{
		{"the mill is somebody's", "up", `UPDATE village_object SET owner_actor_id = '` + ciderWalker + `' WHERE id = '` + ciderMansion + `'`, "another keeper"},
		{"the mill has a tag", "up", `UPDATE village_object SET tags = '{shop}' WHERE id = '` + ciderMansion + `'`, "a tag already"},
		{"a thing where the cottage comes", "up", `INSERT INTO village_object (x, y, asset_id, display_name) SELECT 2880, 128, id, '' FROM asset WHERE name = 'Apple Heap'`, "where the cottage comes"},
		{"the name is taken", "up", `UPDATE actor SET display_name = 'Reuben Winslade' WHERE id = '` + ciderWalker + `'`, "one of the two names"},
		{"they have begun to live here", "down", `INSERT INTO agent_action_log (actor_id, speaker_name, action_type, payload, result, source) VALUES ('` + reubenID + `', 'Reuben Winslade', 'spoke', '{}', 'ok', 'agent')`, "begun to live"},
		{"a lodger", "down", `UPDATE actor SET home_structure_id = '` + winsladeCottage + `' WHERE id = '` + ciderWalker + `'`, "somebody else lives"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := beforeThings(t, newFixture(t))
			seedCiderVillage(t, f)
			script := readMigrationsFile(t, winsladesUp)
			if c.way == "down" {
				execAll(t, f, script)
				script = readMigrationsFile(t, winsladesDown)
			}
			if tag, err := f.Pool.Exec(t.Context(), c.change); err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("change: %v, %d rows", err, tag.RowsAffected())
			}
			before := winsladeRows(t, f)
			_, err := f.Pool.Exec(t.Context(), script)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			f.Pool.Reset()
			if winsladeRows(t, f) != before {
				t.Error("a refused run changed the village")
			}
		})
	}
}

// A building's door is on its own ground. Somebody is inside while they stand on that
// ground, so with a door outside it nobody ever gets in.
func TestEveryDoorIsOnItsBuildingsGround_Integration(t *testing.T) {
	f := beforeThings(t, newFixture(t))
	// IS NOT TRUE: a door with only one of its two numbers is a fault as well.
	rows, err := f.Pool.Query(t.Context(), `SELECT name, COALESCE(door_offset_x::text, 'none'), COALESCE(door_offset_y::text, 'none') FROM asset
		WHERE (door_offset_x IS NOT NULL OR door_offset_y IS NOT NULL)
		  AND (door_offset_x BETWEEN -footprint_left AND footprint_right AND door_offset_y BETWEEN -footprint_top AND footprint_bottom) IS NOT TRUE`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, x, y string
		if err := rows.Scan(&name, &x, &y); err != nil {
			t.Fatal(err)
		}
		t.Errorf("%s: the door at (%s, %s) is outside its ground", name, x, y)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM asset WHERE door_offset_x IS NOT NULL`); n < 5 {
		t.Errorf("only %d buildings with a door were looked at", n)
	}
}
