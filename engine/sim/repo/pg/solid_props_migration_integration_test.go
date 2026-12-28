package pg

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1579: crates, lamp posts, torches, signs and woodpiles are solid.

// solidProps are the kinds, each with its footprint before and after: left, right, top.
var solidProps = map[string][2]string{
	"Crate":             {"0 0 0", "0 0 1"},
	"Crate (Light)":     {"0 0 0", "0 0 1"},
	"Crate (Dark)":      {"0 1 1", "0 0 1"},
	"Torch":             {"0 0 0", "0 0 0"},
	"Lamp Post":         {"0 0 0", "0 0 0"},
	"Lamp Post 2":       {"0 0 0", "0 0 0"},
	"Lamp Post (Sign)":  {"0 0 0", "0 0 0"},
	"Wood Pile (Large)": {"0 0 0", "1 0 0"},
	"Wood Shelter":      {"0 0 2", "0 0 2"},
	"Bloomery Woodpile": {"0 0 0", "0 0 0"},
	"Wood Sign Post":    {"0 0 0", "0 0 0"},
	"Sign Board":        {"0 0 0", "0 0 0"},
	"Millstone":         {"0 0 0", "0 0 0"},
	"Camp Stool":        {"0 0 0", "0 0 0"},
	"Camp Woodpile":     {"0 0 0", "0 0 0"},
}

const solidPropsCrate = "620d0bf0-006a-4099-b136-a10b49eb2cb6" // the one that moves

func TestSolidPropsMigration_Integration(t *testing.T) {
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1584b-solid-props_up.sql"), readMigrationsFile(t, "LLM-1584b-solid-props_down.sql")
	read := func() (kinds map[string]string, walkable []string, crate string) {
		t.Helper()
		rows, err := f.Pool.Query(t.Context(), `SELECT name, category, is_obstacle, concat_ws(' ', footprint_left, footprint_right, footprint_top), footprint_bottom FROM asset ORDER BY name`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		kinds = map[string]string{}
		for rows.Next() {
			var name, category, footprint string
			var solid bool
			var bottom int
			if err := rows.Scan(&name, &category, &solid, &footprint, &bottom); err != nil {
				t.Fatal(err)
			}
			if _, ok := solidProps[name]; ok {
				kinds[name] = fmt.Sprintf("%v %s %d", solid, footprint, bottom)
			} else if !solid {
				walkable = append(walkable, name)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if err := f.Pool.QueryRow(t.Context(), `SELECT concat_ws(' ', x, y) FROM village_object WHERE id = $1`, solidPropsCrate).Scan(&crate); err != nil {
			t.Fatal(err)
		}
		return kinds, walkable, crate
	}
	want := func(solid bool) map[string]string {
		out := map[string]string{}
		for name, footprint := range solidProps {
			if solid {
				out[name] = "true " + footprint[1] + " 0"
			} else {
				out[name] = "false " + footprint[0] + " 0"
			}
		}
		return out
	}
	_, others, _ := read()
	for _, name := range []string{"Blueberry Bush", "Raspberry Bush", "Sage Bush", "Wheat", "Carrots", "Ranch Fence Gate"} {
		if !slices.Contains(others, name) {
			t.Errorf("%s is solid, and people must walk there", name)
		}
	}
	check := func(when string, solid bool, spot string) {
		t.Helper()
		kinds, walkable, crate := read()
		if w := want(solid); !maps.Equal(kinds, w) {
			t.Errorf("%s: the kinds are %v, want %v", when, kinds, w)
		}
		if !slices.Equal(walkable, others) {
			t.Errorf("%s: the other walkable kinds are %v, want %v", when, walkable, others)
		}
		if crate != spot {
			t.Errorf("%s: the crate by the cider mill's path stands at %s, want %s", when, crate, spot)
		}
	}
	run := func(sql string) {
		t.Helper()
		execAll(t, f, sql)
	}
	// LLM-1584 brought the crate to 1876, and this came after it.
	check("as installed", true, "1904 430")
	run(down)
	check("down", false, "1876 430")
	run(up)
	check("up", true, "1904 430")
	run(up)
	check("up again", true, "1904 430")

	// What somebody has set by hand stays, both ways.
	run(down)
	execAll(t, f, `UPDATE asset SET footprint_left = 2 WHERE name = 'Crate'`, `UPDATE village_object SET x = 100 WHERE id = '`+solidPropsCrate+`'`)
	for _, sql := range []string{up, down} {
		run(sql)
		if kinds, _, crate := read(); !strings.HasSuffix(kinds["Crate"], " 2 0 0 0") || crate != "100 430" {
			t.Errorf("the crate set by hand has %q and stands at %s", kinds["Crate"], crate)
		}
	}
}

// solidPropTiles are the tiles that things of these kinds cover, each with the name.
func solidPropTiles(w *sim.World) map[sim.TilePos]string {
	tiles := map[sim.TilePos]string{}
	for _, o := range w.VillageObjects {
		a := w.Assets[o.AssetID]
		if _, ok := solidProps[a.Name]; !ok {
			continue
		}
		at := o.Pos.Tile()
		for y := at.Y - a.FootprintTop; y <= at.Y+a.FootprintBottom; y++ {
			for x := at.X - a.FootprintLeft; x <= at.X+a.FootprintRight; x++ {
				tiles[sim.TilePos{X: x, Y: y}] = a.Name
			}
		}
	}
	return tiles
}

// In the starter village every building keeps its way to every other one, no way goes
// through one of these things, and somebody walks to each of them by the engine's own
// steps and stands beside it. Whoever stands on such a tile walks out of it.
func TestIntegration_SolidPropsLeaveEveryWayOpen(t *testing.T) {
	f := newInstall(t)
	load := func() (*sim.World, *sim.WalkGrid) {
		t.Helper()
		w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
		if err != nil {
			t.Fatal(err)
		}
		grid, err := sim.NewWalkGrid(w.Terrain, w.Assets, w.VillageObjects)
		if err != nil {
			t.Fatal(err)
		}
		return w, grid
	}
	w, after := load()
	tiles := solidPropTiles(w)
	// The walks below go tick by tick, which takes long, and none needs another. So they
	// run side by side, each part in a world of its own.
	const parts = 4
	var worlds [parts]*sim.World
	for i := range worlds {
		worlds[i], _ = load()
	}
	execAll(t, f, readMigrationsFile(t, "LLM-1584b-solid-props_down.sql"))
	_, before := load()

	var steps []sim.TilePos
	for id := range w.Structures {
		o := w.VillageObjects[sim.VillageObjectID(id)]
		x, y := sim.EffectiveLoiterOffset(o, w.Assets[o.AssetID])
		steps = append(steps, o.Pos.Tile().Add(sim.TileOffset{DX: x, DY: y}))
	}
	slices.SortFunc(steps, func(a, b sim.TilePos) int { return (a.Y-b.Y)*sim.StartMapW + a.X - b.X })
	// The stone path from the Tavern up to the cider mill, two tiles wide.
	path := func(way []sim.GridPoint) int {
		if slices.ContainsFunc(way, func(p sim.TilePos) bool {
			return p.Y == sim.PadY+12 && (p.X == sim.PadX+56 || p.X == sim.PadX+57)
		}) {
			return 1
		}
		return 0
	}
	through, pairs, pathBefore, pathAfter := 0, 0, 0, 0
	for _, from := range steps {
		for _, to := range steps {
			if from == to {
				continue
			}
			was, is := sim.FindPath(before, from, to), sim.FindPath(after, from, to)
			for _, p := range is {
				if tiles[p] != "" {
					t.Errorf("the way from %v to %v goes through a %s", from, to, tiles[p])
				}
			}
			if was == nil {
				continue
			}
			pairs++
			pathBefore, pathAfter = pathBefore+path(was), pathAfter+path(is)
			if is == nil {
				t.Errorf("no way from %v to %v any more", from, to)
			}
			if slices.ContainsFunc(was, func(p sim.TilePos) bool { return tiles[p] != "" }) {
				through++
			}
		}
	}
	if pathBefore == 0 || pathAfter < pathBefore {
		t.Errorf("%d ways use the stone path to the cider mill, %d before: a crate stands too near it", pathAfter, pathBefore)
	}
	if pairs < 400 || through == 0 {
		t.Errorf("%d ways, %d of them through one of the things before: this shows nothing", pairs, through)
	}

	// One villager, by foot, to each of them, and out of each tile that they cover.
	type trip struct {
		what string
		from sim.TilePos
		dest sim.MoveDestination
		ends func(at sim.TilePos) bool
	}
	var trips []trip
	placed := map[string]int{}
	for id, o := range w.VillageObjects {
		name := w.Assets[o.AssetID].Name
		if _, ok := solidProps[name]; !ok {
			continue
		}
		placed[name]++
		x, y := sim.EffectiveLoiterOffset(o, w.Assets[o.AssetID])
		pin := o.Pos.Tile().Add(sim.TileOffset{DX: x, DY: y})
		trips = append(trips, trip{fmt.Sprintf("to the %s at %v", name, o.Pos.Tile()), steps[0], sim.NewObjectVisitDestination(id),
			func(at sim.TilePos) bool { return at.Chebyshev(pin) <= sim.LoiterAttributionTiles && tiles[at] == "" }})
	}
	for _, name := range []string{"Crate", "Crate (Dark)", "Crate (Light)", "Torch", "Lamp Post", "Lamp Post 2", "Lamp Post (Sign)"} {
		if placed[name] == 0 {
			t.Errorf("no %s stands in the starter village: this test does not show that one can be used", name)
		}
	}
	for tile, name := range tiles {
		if !before.CanWalk(tile.X, tile.Y) || sim.FindPath(before, tile, steps[0]) == nil {
			continue // nobody could stand there
		}
		trips = append(trips, trip{fmt.Sprintf("out of the %s at %v", name, tile), tile, sim.NewPositionDestination(steps[0]),
			func(at sim.TilePos) bool { return at == steps[0] }})
	}
	for part, w := range worlds {
		t.Run("walks", func(t *testing.T) {
			t.Parallel()
			walk := aloneOnFoot(t, w, tiles)
			for i := part; i < len(trips); i += parts {
				if at := walk(trips[i].what, trips[i].from, trips[i].dest); !trips[i].ends(at) {
					t.Errorf("%s: he stands at %v", trips[i].what, at)
				}
			}
		})
	}
}

// aloneOnFoot runs w with one villager in it, and gives back what walks him from a tile
// to a place and says where he ends. On the way he may step on none of the tiles.
func aloneOnFoot(t *testing.T, w *sim.World, tiles map[sim.TilePos]string) func(what string, from sim.TilePos, dest sim.MoveDestination) sim.TilePos {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go w.Run(ctx)
	do := func(fn func(w *sim.World)) {
		t.Helper()
		if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { fn(w); return nil, nil }}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	walker := sim.ActorID("")
	do(func(w *sim.World) {
		for id, a := range w.Actors {
			if a.HomeStructureID != "" && a.WorkStructureID != "" && (walker == "" || id < walker) {
				walker = id
			}
		}
		// Alone, so that nobody stands in the way.
		for id := range w.Actors {
			if id != walker {
				delete(w.Actors, id)
			}
		}
		a := w.Actors[walker]
		a.SleepingUntil, a.InsideStructureID, a.InsideRoomID = nil, "", 0
	})
	return func(what string, from sim.TilePos, dest sim.MoveDestination) sim.TilePos {
		t.Helper()
		at := from
		do(func(w *sim.World) { w.Actors[walker].Pos, w.Actors[walker].InsideStructureID = from, "" })
		if _, err := w.Send(sim.MoveActor(walker, dest, false, now)); err != nil {
			t.Errorf("%s: he cannot set out from %v: %v", what, from, err)
			return at
		}
		left := false // he may set out from such a tile, and step on no other
		for n, moving := 0, true; moving; n++ {
			if n > 600 {
				t.Errorf("%s: he does not arrive from %v", what, from)
				return at
			}
			now = now.Add(sim.LocomotionTickInterval)
			if _, err := w.Send(sim.EvaluateLocomotion(now)); err != nil {
				t.Fatal(err)
			}
			do(func(w *sim.World) { at, moving = w.Actors[walker].Pos, w.Actors[walker].MoveIntent != nil })
			left = left || at != from
			if tiles[at] != "" && left {
				t.Errorf("%s: he walks through a %s at %v", what, tiles[at], at)
				return at
			}
		}
		return at
	}
}
