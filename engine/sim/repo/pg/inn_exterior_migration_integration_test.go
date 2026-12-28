package pg

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1586: the Inn's new, wider house. The fixture has run every up on a village without an
// Inn. This puts the Inn, its woodpile, the crate and the Workshop beside it where the live
// village has them, and checks:
//
//   - the house and the props move, once, and a rerun changes nothing;
//   - whoever stood where something solid comes is on free ground before it;
//   - the engine finds a way from the road to the door, to the Workshop's and behind the house;
//   - the down puts everything back, but not what was moved since;
//   - something solid in the way stops the up as a whole;
//   - a village with the Inn elsewhere keeps its places.
func TestInnExteriorMigration_Integration(t *testing.T) {
	const (
		art      = "cc041321-f924-4204-ad41-0e6688cafb0e"
		inn      = "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
		crate    = "0ea285f1-02aa-40be-8892-63683687b13c"
		pile     = "668dedcc-25da-5c61-bbfd-c2d9a86ec639"
		workshop = "019e0e3c-56fb-71a2-96b3-0f0740b6077b"
		debris   = "019d0000-0000-7000-8000-000000001584"
		inWall   = "019d0000-0000-7000-8000-000000001585"
		atPile   = "019d0000-0000-7000-8000-000000001586"
		inside   = "019d0000-0000-7000-8000-000000001587"
	)
	f := newFixture(t)
	up, down := readMigrationsFile(t, "LLM-1586-inn-exterior_up.sql"), readMigrationsFile(t, "LLM-1586-inn-exterior_down.sql")

	// The road on rows 21 to 23, the river west of the house (2026-12-25).
	land := terrainBlob(sim.TerrainLightGrass)
	cell := func(x, y int) int { return (y+sim.PadY)*sim.StartMapW + x + sim.PadX }
	for x := 60; x <= 90; x++ {
		for y := 21; y <= 23; y++ {
			land[cell(x, y)] = sim.TerrainDirt
		}
	}
	for y := 0; y <= 20; y++ {
		for x := 62; x <= 66; x++ {
			land[cell(x, y)] = sim.TerrainDeepWater
		}
	}

	execAll(t, f, down) // the catalog as it was
	execAll(t, f,
		`INSERT INTO asset (id, name, category, is_obstacle, footprint_left, footprint_right, footprint_top, render_scale) VALUES
		   ('019d0000-0000-7000-8000-000000001588', 'Test Prop', 'prop', true, 1, 1, 1, 1), ('019d0000-0000-7000-8000-000000001589', 'Test Crate', 'prop', false, 0, 0, 0, 1)`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, loiter_offset_x, loiter_offset_y, snapshot_gen, placed_by)
		 VALUES ('`+inn+`', 2288, 592, '`+art+`', 'Inn', 'open', -3, 2, 7, 'home')`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by)
		 SELECT v.id::uuid, v.x, v.y, a.id, '', 7, 'home'
		   FROM (VALUES ('`+pile+`', 2411, 648, 'Woodpile (Saw)'), ('`+crate+`', 2406, 603, 'Test Crate'), ('`+workshop+`', 2608, 496, 'Workshop')) v (id, x, y, name)
		   JOIN asset a ON a.name = v.name`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, attached_to, snapshot_gen, placed_by) VALUES ('`+debris+`', 2288, 592, '019d0000-0000-7000-8000-000000001589', '', '`+inn+`', 7, 'home')`,
		`INSERT INTO structure (id, display_name, snapshot_gen) VALUES ('`+inn+`', 'Inn', 9)`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES
		   ('`+inWall+`', 'Test Walker', 'test-walker', 75, 15), ('`+atPile+`', 'Test Loafer', 'test-loafer', 70, 9)`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y, inside_structure_id) VALUES ('`+inside+`', 'Test Guest', 'test-guest', 70, 19, '`+inn+`')`)
	if _, err := f.Pool.Exec(t.Context(), `INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`, sim.StartMapW, sim.StartMapH, land); err != nil {
		t.Fatal(err)
	}
	seedBuryingWorldState(t, f)

	read := func(sql string) (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(t.Context(), sql).Scan(&s); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return s
	}
	const (
		catalog = `SELECT concat_ws(' ', footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y, round(anchor_x::numeric, 4), round(anchor_y::numeric, 4),
		             (SELECT string_agg(concat_ws(',', src_x, src_w, src_h), ' ' ORDER BY state) FROM asset_state WHERE asset_id = a.id),
		             (SELECT concat_ws(',', offset_x, offset_y) FROM asset_slot WHERE asset_id = a.id AND slot_name = 'debris'),
		             (SELECT concat_ws(',', l.offset_x, l.offset_y, l.pair_offset_x) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = a.id)) FROM asset a WHERE id = '` + art + `'`
		places = `SELECT string_agg(concat_ws(',', x, y, loiter_offset_x, loiter_offset_y), ' ' ORDER BY id) FROM village_object`
		people = `SELECT string_agg(concat_ws(',', current_x, current_y), ' ' ORDER BY id) FROM actor`

		// The old one as the live village had it (LLM-1241, LLM-1264), read there on 2026-12-25.
		oldCatalog = "3 3 7 1 -1 1 0.5114 0.7850 0,352,400 352,352,400 36,50 -6,-30,32"
		newCatalog = "4 4 7 1 1 1 0.4521 0.8095 0,376,336 376,376,336 84,50 0,-6,56"
		// By id: the debris, the Inn, the Workshop, the crate, the pile.
		oldPlaces = "2288,592 2288,592,-3,2 2608,496 2406,603 2411,648"
		newPlaces = "2320,592 2320,592,-1,2 2608,496 2680,610 2256,304"
	)
	if got := read(catalog); got != oldCatalog {
		t.Fatalf("the catalog before is %q, want %q", got, oldCatalog)
	}
	if got := read(places); got != oldPlaces {
		t.Fatalf("the places before are %q, want %q", got, oldPlaces)
	}

	// Something solid in the way: before the door, where people are put, under the pile's new
	// place, before it. Nothing moves.
	blocker := func(x, y int) string {
		return fmt.Sprintf(`INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) VALUES ('019d0000-0000-7000-8000-000000001590', %d, %d, '019d0000-0000-7000-8000-000000001588', '', 7, 'home')`, x*32+16, y*32+16)
	}
	const unblock = `DELETE FROM village_object WHERE id = '019d0000-0000-7000-8000-000000001590'`
	refused := func(when, script, want string) {
		t.Helper()
		wasPlaces, wasCatalog := read(places), read(catalog)
		if _, err := f.Pool.Exec(t.Context(), script); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", when, err, want)
		}
		if read(places) != wasPlaces || read(catalog) != wasCatalog {
			t.Errorf("%s: the refused migration changed something", when)
		}
	}
	for _, at := range [][2]int{{73, 21}, {69, 21}, {70, 9}, {72, 10}} {
		execAll(t, f, blocker(at[0], at[1]))
		refused(fmt.Sprint("blocked at ", at), up, "comes")
		execAll(t, f, unblock)
	}

	for pass := 1; pass <= 2; pass++ {
		execAll(t, f, up)
		if got := read(catalog); got != newCatalog {
			t.Errorf("pass %d: the catalog is %q, want %q", pass, got, newCatalog)
		}
		if got := read(places); got != newPlaces {
			t.Errorf("pass %d: the places are %q, want %q", pass, got, newPlaces)
		}
		// Out of the wall to the ground before it, out of the pile to the tile before it; the guest is by the new door.
		if got := read(people); got != "75,20 70,10 73,19" {
			t.Errorf("pass %d: the people are at %q", pass, got)
		}
	}

	// The engine: from the road to the door, to the Workshop's, and up the bank behind the
	// house, by the shortest way there is: a walker keeps a tile off what is solid where he can.
	w := loadBuryingWorld(t.Context(), t, f)
	grid, err := sim.NewWalkGrid(w.Terrain, w.Assets, w.VillageObjects)
	if err != nil {
		t.Fatal(err)
	}
	at := func(x, y int) sim.GridPoint { return sim.GridPoint{X: x + sim.PadX, Y: y + sim.PadY} }
	for _, way := range []struct {
		name     string
		from, to sim.GridPoint
		most     int
	}{{"road to the door", at(73, 22), at(73, 19), 4}, {"road to the Workshop's door", at(78, 22), at(80, 17), 8}, {"the bank", at(67, 22), at(70, 10), 16}} {
		if path := sim.FindPath(grid, way.from, way.to); len(path) == 0 || len(path) > way.most {
			t.Errorf("%s: %d tiles, want 1 to %d", way.name, len(path), way.most)
		}
	}
	for _, spot := range [][2]int{{75, 20}, {70, 10}, {71, 20}} {
		if !grid.CanWalk(spot[0]+sim.PadX, spot[1]+sim.PadY) {
			t.Errorf("nobody can stand on (%d, %d), where people are put or wait", spot[0], spot[1])
		}
	}

	// The down stops too when something stands where the old things come back.
	execAll(t, f, blocker(76, 22))
	refused("down, blocked before the pile", down, "LLM-1586 down: Test Prop")
	execAll(t, f, unblock)

	// Down with the crate moved since: it stays.
	execAll(t, f, `UPDATE village_object SET x = 1300, y = 300 WHERE id = '`+crate+`'`,
		`UPDATE actor SET current_x = 74, current_y = 20 WHERE id = '`+inWall+`'`)
	for pass := 1; pass <= 2; pass++ {
		execAll(t, f, down)
		if got, want := read(places), strings.Replace(oldPlaces, "2406,603", "1300,300", 1); got != want {
			t.Errorf("down %d: the places are %q, want %q", pass, got, want)
		}
		if got := read(catalog); got != oldCatalog {
			t.Errorf("down %d: the catalog is %q, want %q", pass, got, oldCatalog)
		}
		// Who stood where the pile comes back is before it, on the road; the guest by the old door.
		if got := read(people); got != "74,21 70,10 70,19" {
			t.Errorf("down %d: the people are at %q", pass, got)
		}
	}

	// Put back on its old spot by hand: the up does not run over that.
	execAll(t, f, up, `UPDATE village_object SET x = 2288 WHERE id = '`+inn+`'`)
	refused("moved back by hand", up, "run the down first")

	// The Inn moved since the up: it stays, the pile goes back, but not onto something that
	// stands there now.
	execAll(t, f, `UPDATE village_object SET x = 720, loiter_offset_x = 2 WHERE id = '`+inn+`'`, blocker(75, 20))
	refused("an Inn moved since, the pile's place taken", down, "stands where Woodpile (Saw) comes")
	execAll(t, f, unblock, down)
	if got, want := read(places), "2320,592 720,592,2,2 2608,496 1300,300 2411,648"; got != want {
		t.Errorf("an Inn moved since: the places are %q, want %q", got, want)
	}

	// Its guest is by its old door there.
	if got := read(people); !strings.HasSuffix(got, " 21,19") {
		t.Errorf("an Inn moved since: the people are at %q", got)
	}

	// An Inn somewhere else: the catalog changes, the places do not, and the guest goes to its
	// new door. The wider house must have room there too.
	execAll(t, f, blocker(17, 15))
	refused("an Inn elsewhere, no room", up, "stands where the new Inn comes")
	execAll(t, f, unblock)
	was := read(places)
	execAll(t, f, up)
	if got := read(places); got != was {
		t.Errorf("an Inn elsewhere: the places are %q, want %q", got, was)
	}
	if got := read(people); !strings.HasSuffix(got, " 23,19") {
		t.Errorf("an Inn elsewhere: the people are at %q", got)
	}

	// The Inn on its old spot and its pile where somebody put it, something solid before that:
	// the pile is nothing to the up, and neither is who stands at it.
	execAll(t, f, down, `UPDATE village_object SET x = 2288 WHERE id = '`+inn+`'`, `UPDATE village_object SET x = 336, y = 336 WHERE id = '`+pile+`'`,
		`UPDATE actor SET current_x = 10, current_y = 10 WHERE id = '`+atPile+`'`, blocker(10, 12), up)
	if got := read(`SELECT concat_ws(',', current_x, current_y) FROM actor WHERE id = '` + atPile + `'`); got != "10,10" {
		t.Errorf("a pile somebody moved: who stands at it is at %q", got)
	}
	if got := read(`SELECT concat_ws(',', x, y) FROM village_object WHERE id = '` + pile + `'`); got != "336,336" {
		t.Errorf("a pile somebody moved: it is at %q", got)
	}
}
