package pg

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1584: the Tavern's new, wider house. The fixture has run every up on a village
// without a Tavern. This puts the Tavern, the props round it and the stone path where the
// live village has them, and checks:
//
//   - the house, the props and the path move, once, and a rerun changes nothing;
//   - whoever stood where something solid comes is on free ground before it;
//   - the engine finds a way from the road to the door, and along the moved path;
//   - the down puts everything back, but not what was changed since;
//   - something solid in the way stops the up as a whole;
//   - a village with the Tavern elsewhere keeps its ground.
func TestTavernExteriorMigration_Integration(t *testing.T) {
	const (
		art    = "c0931ece-b4ae-4e51-9ba8-a095b7687300"
		tavern = "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
		board  = "019da70b-75c7-75e2-8511-c88c30fb7853"
		crate  = "620d0bf0-006a-4099-b136-a10b49eb2cb6"
		pile   = "10df0b54-3250-534f-8ca2-beaf29b17db9"
		debris = "019d0000-0000-7000-8000-000000001584"
		inWall = "019d0000-0000-7000-8000-000000001585"
		atPile = "019d0000-0000-7000-8000-000000001586"
		inside = "019d0000-0000-7000-8000-000000001587"
	)
	f := newFixture(t)
	up, down := readMigrationsFile(t, "LLM-1584-tavern-exterior_up.sql"), readMigrationsFile(t, "LLM-1584-tavern-exterior_down.sql")

	// The live ground (2026-12-25): the road on rows 21 to 23, the stone path down to it.
	land := terrainBlob(sim.TerrainLightGrass)
	cell := func(x, y int) int { return (y+sim.PadY)*sim.StartMapW + x + sim.PadX }
	for x := 38; x <= 61; x++ {
		for y := 21; y <= 23; y++ {
			land[cell(x, y)] = sim.TerrainDirt
		}
	}
	for y := 8; y <= 21; y++ {
		land[cell(54, y)], land[cell(55, y)] = sim.TerrainCobblestone, sim.TerrainCobblestone
	}
	land[cell(56, 11)], land[cell(53, 20)] = sim.TerrainCobblestone, sim.TerrainCobblestone
	before := bytes.Clone(land)

	execAll(t, f, down) // the catalog as it was
	execAll(t, f,
		`INSERT INTO asset (id, name, category, is_obstacle, footprint_left, footprint_right, footprint_top, render_scale) VALUES
		   ('019d0000-0000-7000-8000-000000001588', 'Test Prop', 'prop', true, 1, 1, 1, 1), ('019d0000-0000-7000-8000-000000001589', 'Test Crate', 'prop', false, 0, 1, 1, 1)`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, loiter_offset_x, loiter_offset_y, snapshot_gen, placed_by)
		 VALUES ('`+tavern+`', 1520, 656, '`+art+`', 'Tavern', 'open', -1, 2, 7, 'home')`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) VALUES
		   ('`+board+`', 1712, 656, '019d0000-0000-7000-8000-000000001588', '', 7, 'home'), ('`+pile+`', 1682, 530, '019d0000-0000-7000-8000-000000001588', '', 7, 'home'),
		   ('`+crate+`', 1716, 462, '019d0000-0000-7000-8000-000000001589', '', 7, 'home')`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, attached_to, snapshot_gen, placed_by) VALUES ('`+debris+`', 1520, 656, '019d0000-0000-7000-8000-000000001589', '', '`+tavern+`', 7, 'home')`,
		`INSERT INTO structure (id, display_name, snapshot_gen) VALUES ('`+tavern+`', 'Tavern', 9)`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES
		   ('`+inWall+`', 'Test Walker', 'test-walker', 54, 16), ('`+atPile+`', 'Test Loafer', 'test-loafer', 52, 9)`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y, inside_structure_id) VALUES ('`+inside+`', 'Test Guest', 'test-guest', 48, 21, '`+tavern+`')`)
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
	ground := func() (b []byte) {
		t.Helper()
		if err := f.Pool.QueryRow(t.Context(), `SELECT data FROM village_terrain WHERE id = 1`).Scan(&b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	const (
		catalog = `SELECT concat_ws(' ', footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
		             (SELECT string_agg(concat_ws(',', src_x, src_w, src_h), ' ' ORDER BY state) FROM asset_state WHERE asset_id = a.id),
		             (SELECT concat_ws(',', offset_x, offset_y) FROM asset_slot WHERE asset_id = a.id AND slot_name = 'debris')) FROM asset a WHERE id = '` + art + `'`
		places = `SELECT string_agg(concat_ws(',', x, y, loiter_offset_x, loiter_offset_y), ' ' ORDER BY id) FROM village_object`
		people = `SELECT string_agg(concat_ws(',', current_x, current_y), ' ' ORDER BY id) FROM actor`

		// By id: the debris, the board, the Tavern, the pile, the crate.
		oldCatalog, newCatalog = "3 4 7 1 1 1 0,352,400 352,352,400 -8,52", "6 6 8 1 3 1 0,464,392 464,464,392 36,56"
		oldPlaces              = "1520,656 1712,656 1520,656,-1,2 1682,530 1716,462"
		newPlaces              = "1584,656 1936,656 1584,656,1,2 1680,336 1876,430"
	)
	if got := read(catalog); got != oldCatalog {
		t.Fatalf("the catalog before is %q, want %q", got, oldCatalog)
	}

	// Something solid in the way: before the door, on the road where people are put, on the
	// board's new place, before the pile's. Nothing moves.
	blocker := func(x, y int) string {
		return fmt.Sprintf(`INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) VALUES ('019d0000-0000-7000-8000-000000001590', %d, %d, '019d0000-0000-7000-8000-000000001588', '', 7, 'home')`, x*32+16, y*32+16)
	}
	const unblock = `DELETE FROM village_object WHERE id = '019d0000-0000-7000-8000-000000001590'`
	refused := func(when, script, want string) {
		t.Helper()
		wasPlaces, wasCatalog, wasGround := read(places), read(catalog), ground()
		if _, err := f.Pool.Exec(t.Context(), script); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", when, err, want)
		}
		if read(places) != wasPlaces || read(catalog) != wasCatalog || !bytes.Equal(ground(), wasGround) {
			t.Errorf("%s: the refused migration changed something", when)
		}
	}
	for _, at := range [][2]int{{52, 23}, {55, 23}, {61, 20}, {52, 12}} {
		execAll(t, f, blocker(at[0], at[1]))
		refused(fmt.Sprint("blocked at ", at), up, "comes")
		execAll(t, f, unblock)
	}

	var moved []byte
	for pass := 1; pass <= 2; pass++ {
		execAll(t, f, up)
		if got := read(catalog); got != newCatalog {
			t.Errorf("pass %d: the catalog is %q, want %q", pass, got, newCatalog)
		}
		if got := read(places); got != newPlaces {
			t.Errorf("pass %d: the places are %q, want %q", pass, got, newPlaces)
		}
		// Out of the wall to the road, out of the pile to the tile before it; the guest is by the new door.
		if got := read(people); got != "54,22 52,11 52,21" {
			t.Errorf("pass %d: the people are at %q", pass, got)
		}
		moved = ground()
		for y := 8; y <= 21; y++ {
			for x := 53; x <= 57; x++ {
				want := y >= 12 && x >= 56 || y == 21 && x == 55 || y < 12 && (x == 54 || x == 55 || x == 56 && y == 11)
				if got := moved[cell(x, y)] == sim.TerrainCobblestone; got != want {
					t.Errorf("pass %d: stone at (%d, %d) is %v, want %v", pass, x, y, got, want)
				}
			}
		}
	}

	// The engine: from the road to the door, and from the road up the path past the house, by
	// the shortest way there is. A walker keeps a tile off what is solid where he can.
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
	}{{"road to the door", at(52, 23), at(52, 21), 3}, {"the path", at(57, 23), at(56, 10), 15}, {"along the road", at(45, 23), at(57, 23), 13}} {
		if path := sim.FindPath(grid, way.from, way.to); len(path) == 0 || len(path) > way.most {
			t.Errorf("%s: %d tiles, want 1 to %d", way.name, len(path), way.most)
		}
	}

	for _, spot := range [][2]int{{54, 22}, {52, 11}} {
		if !grid.CanWalk(spot[0]+sim.PadX, spot[1]+sim.PadY) {
			t.Errorf("somebody was put on (%d, %d), where nobody can stand", spot[0], spot[1])
		}
	}

	// The down stops too when something stands where the old things come back.
	execAll(t, f, blocker(53, 22))
	refused("down, blocked before the board", down, "LLM-1584 down: Test Prop")
	execAll(t, f, unblock)

	// Down with the crate moved since and a tile painted since: both stay.
	execAll(t, f, `UPDATE village_object SET x = 1300, y = 300 WHERE id = '`+crate+`'`)
	painted := bytes.Clone(moved)
	painted[cell(57, 15)] = sim.TerrainDirt
	if _, err := f.Pool.Exec(t.Context(), `UPDATE village_terrain SET data = $1`, painted); err != nil {
		t.Fatal(err)
	}
	for pass := 1; pass <= 2; pass++ {
		execAll(t, f, down)
		if got, want := read(places), strings.Replace(oldPlaces, "1716,462", "1300,300", 1); got != want {
			t.Errorf("down %d: the places are %q, want %q", pass, got, want)
		}
		if got := read(catalog); got != oldCatalog {
			t.Errorf("down %d: the catalog is %q, want %q", pass, got, oldCatalog)
		}
		want := bytes.Clone(before)
		want[cell(57, 15)] = sim.TerrainDirt
		if !bytes.Equal(ground(), want) {
			t.Errorf("down %d: the ground is not what it was", pass)
		}
	}

	// A board that somebody had put where the up would: the up leaves it, and so does the down.
	execAll(t, f, `UPDATE village_object SET x = 1936 WHERE id = '`+board+`'`)
	was := read(places)
	execAll(t, f, up, down)
	if got := read(places); got != was {
		t.Errorf("a board that was there already: the places are %q, want %q", got, was)
	}

	// Put back on its old spot by hand, with the board where somebody wants it: the up does
	// not run over that.
	execAll(t, f, up, `UPDATE village_object SET x = 1520 WHERE id = '`+tavern+`'`)
	refused("moved back by hand", up, "run the down first")

	// The Tavern moved since the up: it stays, the props and the path go back, but not onto
	// something that stands there now.
	execAll(t, f, `UPDATE village_object SET x = 720 WHERE id = '`+tavern+`'`, blocker(52, 15))
	refused("a Tavern moved since, the pile's place taken", down, "stands where Test Prop comes")
	execAll(t, f, unblock, down)
	if got, want := read(places), strings.Replace(was, "1520,656,-1,2", "720,656,1,2", 1); got != strings.Replace(want, "1520,656", "1584,656", 1) {
		t.Errorf("a Tavern moved since: the places are %q", got)
	}

	// A Tavern somewhere else: the catalog changes, the place and the ground do not. The wider
	// house must have room there too.
	execAll(t, f, blocker(17, 15))
	refused("a Tavern elsewhere, no room", up, "stands where the new Tavern comes")
	execAll(t, f, unblock)
	was = read(places)
	soil := ground()
	execAll(t, f, up)
	if got := read(places); got != was || !bytes.Equal(ground(), soil) {
		t.Errorf("a Tavern elsewhere: the places are %q, want %q, and the ground as it was", got, was)
	}
}
