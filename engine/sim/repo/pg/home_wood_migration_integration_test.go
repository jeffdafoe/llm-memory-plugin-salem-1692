package pg

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1581: the columns come back as they were saved, and the piles stand at the homes, but
// for one whose ground is taken.
func TestHomeWoodMigration_Integration(t *testing.T) {
	const (
		fox, ellis = "019da653-985d-7d6b-886f-6520b275655e", "019d9dd1-4246-7e87-bb4f-9755d3165aa2"
		town       = "15800000-0000-4000-8000-0000000000a1"
		south      = "f77dcbcb-e869-4ede-80c6-62abb5726fdf" // House South (Small)
		basket     = "428e05f7-6b48-5930-907c-16a688a4b55c"
	)
	f := newFixture(t)
	up, down := readMigrationsFile(t, "LLM-1581b-home-woodpiles_up.sql"), readMigrationsFile(t, "LLM-1581b-home-woodpiles_down.sql")
	piles := func() string {
		t.Helper()
		var s *string
		if err := f.Pool.QueryRow(t.Context(), `SELECT string_agg(concat_ws(' ', w.display_name, a.name, floor(o.x / 32), floor(o.y / 32), o.current_state), '; ' ORDER BY w.display_name)
			FROM village_object o JOIN asset a ON a.id = o.asset_id JOIN actor w ON w.id::text = o.owner_actor_id WHERE 'home-wood' = ANY (o.tags)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		if s == nil {
			return ""
		}
		return *s
	}
	if got := piles(); got != "" {
		t.Fatalf("an empty village has %s", got)
	}
	execAll(t, f,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, loiter_offset_x, loiter_offset_y, snapshot_gen, placed_by) VALUES
			('`+fox+`', 31 * 32 + 16, -20 * 32 + 16, '`+south+`', 'Fox Residence', 0, 2, 7, 'wendy'),
			('`+ellis+`', -7 * 32 + 16, -67 * 32 + 16, '`+south+`', 'Ellis Residence', 0, 2, 7, 'wendy')`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, tags, snapshot_gen, placed_by) VALUES ('`+town+`', 720, -1328, '`+basket+`', '', '{town-wood}', 7, 'home')`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, home_structure_id, current_x, current_y) VALUES
			('019da738-b31f-72da-b4dd-dd0a382cfc07', 'Trinity Fox', NULL, '`+fox+`', 27, -20),
			('019da6af-c8c9-7eb8-aead-759142785789', 'Elizabeth Ellis', 'salem-vendor', '`+ellis+`', -7, -60),
			('019d0000-0000-7000-8000-000000001581', 'A guest who is only scenery', NULL, '`+ellis+`', -7, -60)`)
	execAll(t, f, up)
	want := "Elizabeth Ellis Woodpile (Basket) -11 -67 default; Trinity Fox Woodpile (Saw) 27 -20 default"
	if got := piles(); got != want {
		t.Errorf("after the migration\n%s\nwant\n%s", got, want)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM actor WHERE display_name = 'Trinity Fox' AND current_x = 27 AND current_y = -19`); n != 1 {
		t.Error("whoever stood there stands in the pile")
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM village_object WHERE id = '`+town+`' AND display_name = 'Town Woodpile' AND loiter_offset_x = 0 AND loiter_offset_y = 1`); n != 1 {
		t.Error("the town's pile has no name, or no place to stand")
	}
	execAll(t, f, up)
	if got := piles(); got != want {
		t.Errorf("after a rerun\n%s", got)
	}

	// The wood of a house and the town's share are saved, and come back.
	execAll(t, f, `INSERT INTO world_state (id, phase) VALUES (1, 'day') ON CONFLICT DO NOTHING`)
	objects, env := NewVillageObjectsRepo(f.Pool), NewEnvironmentRepo(f.Pool)
	all, err := objects.LoadAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if all[fox].HomeWood != nil {
		t.Errorf("a house that was never given wood has %d", *all[fox].HomeWood)
	}
	wood, none := 4212000, 0
	all[fox].HomeWood, all[ellis].HomeWood = &wood, &none
	state, phase, settings, err := env.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if settings.HomeWoodEnabled || settings.HomeFireWinterPercent != 100 || settings.HomeFireSpringPercent != 25 || settings.HomeFireSummerPercent != 0 || settings.TownSharePurse != 30 {
		t.Errorf("the settings begin as %+v", settings)
	}
	had := time.Date(2027, 1, 13, 15, 0, 0, 0, time.UTC)
	state.TownShare = sim.TownShare{SetAside: 230, Missing: 10, Loads: map[sim.StructureID]time.Time{ellis: had}}
	tx, err := NewRepository(f.Pool).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := objects.SaveSnapshot(t.Context(), tx, all); err != nil {
		t.Fatal(err)
	}
	if err := env.SaveSnapshot(t.Context(), tx, state, phase); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if all, err = objects.LoadAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	if a, b := all[fox].HomeWood, all[ellis].HomeWood; a == nil || *a != wood || b == nil || *b != 0 || all[town].HomeWood != nil {
		t.Errorf("the wood comes back as %v and %v", a, b)
	}
	if state, _, _, err = env.Load(t.Context()); err != nil || state.TownShare.SetAside != 230 || state.TownShare.Missing != 10 || !state.TownShare.Loads[ellis].Equal(had) {
		t.Errorf("the town's share comes back as %+v, %v", state.TownShare, err)
	}

	execAll(t, f, down)
	if got := piles(); got != "" {
		t.Errorf("after the down %s", got)
	}
	// Something solid on the row before one of them: that one is left out, and the other comes.
	execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) VALUES ('019d0000-0000-7000-8000-000000001583', 27 * 32 + 16, -18 * 32 + 16, '`+basket+`', '', 7, 'home')`, up)
	if got := piles(); strings.Contains(got, "Fox") || !strings.Contains(got, "Ellis") {
		t.Errorf("with the Foxes' ground taken: %s", got)
	}
	// Something solid before the town's pile: it has its name, and no place of its own.
	execAll(t, f, down, `INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) VALUES ('019d0000-0000-7000-8000-000000001584', 720, -1296, '`+basket+`', '', 7, 'home')`, up)
	if n := buryingCount(t, f, `SELECT count(*) FROM village_object WHERE id = '`+town+`' AND display_name = 'Town Woodpile' AND loiter_offset_x IS NULL AND loiter_offset_y IS NULL`); n != 1 {
		t.Error("the town's pile sends people to where something stands")
	}
	// The down gives what the town has for others to the wood for its fire: 230 on the pile, and
	// 4 and 10 on a cart that has 7. A cart without any stays as it is.
	execAll(t, f, down, `UPDATE world_state SET town_wood = 9, carts = '[{"id": "a", "kind": "ox", "town_wood": 7, "share_wood": 4, "house_wood": {"x": 6, "y": 4}}, {"id": "b", "kind": "horse", "x": 3}]'`,
		readMigrationsFile(t, "LLM-1581-home-wood_down.sql"))
	if n := buryingCount(t, f, `SELECT count(*) FROM world_state WHERE town_wood = 239 AND carts = '[{"id": "a", "kind": "ox", "town_wood": 21}, {"id": "b", "kind": "horse", "x": 3}]'`); n != 1 {
		t.Error("the down loses wood that the town has paid for")
	}
	execAll(t, f, readMigrationsFile(t, "LLM-1581-home-wood_up.sql"))
}
