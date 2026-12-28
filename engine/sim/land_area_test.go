package sim

import (
	oldrand "math/rand" // the one that visitor.go uses
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// land_area_test.go — LLM-1611, a village whose land lies elsewhere than from tile (0,0) on.

// onLand gives land of another area: what both have in common stays, the rest is fill.
func onLand(t *Terrain, to Area, fill byte) *Terrain {
	out := &Terrain{Area: to, Data: make([]byte, to.Size())}
	for i := range out.Data {
		at := to.Tile(i)
		out.Data[i] = fill
		if tile, ok := t.At(at.X, at.Y); ok {
			out.Data[i] = tile
		}
	}
	return out
}

// The number of a tile is the same in every village, and north and west of tile 0 it goes
// on below 0. A pixel just beside a tile's edge is on the next tile.
func TestTilesBelowZero(t *testing.T) {
	for _, c := range []struct {
		pixel WorldPos
		tile  TilePos
	}{
		{WorldPos{}, TilePos{X: PadX, Y: PadY}},
		{WorldPos{X: -PadX * TileSize, Y: -PadY * TileSize}, TilePos{}},
		{WorldPos{X: -PadX*TileSize - 0.5, Y: -PadY*TileSize - 0.5}, TilePos{X: -1, Y: -1}},
		{WorldPos{X: (-PadX - 1) * TileSize, Y: (-PadY - 1) * TileSize}, TilePos{X: -1, Y: -1}},
		{WorldPos{X: (-PadX-1)*TileSize - 0.5, Y: (-PadY-1)*TileSize - 0.5}, TilePos{X: -2, Y: -2}},
	} {
		if got := c.pixel.Tile(); got != c.tile {
			t.Errorf("pixel %v is on tile %v, want %v", c.pixel, got, c.tile)
		}
	}
	for n := -40; n <= 40; n++ {
		at := TilePos{X: n, Y: -n}
		if at.Center().Tile() != at || at.Origin().Tile() != at || at.Village().Grid() != at {
			t.Errorf("tile %v: its middle is on %v, its corner on %v, and saved and loaded it is %v",
				at, at.Center().Tile(), at.Origin().Tile(), at.Village().Grid())
		}
	}
}

func TestArea(t *testing.T) {
	a := Area{X: -7, Y: -3, W: 11, H: 5}
	i := 0
	for y := a.Y; y < a.Y+a.H; y++ {
		for x := a.X; x < a.X+a.W; x++ {
			if !a.Has(x, y) || a.Index(x, y) != i || a.Tile(i) != (TilePos{X: x, Y: y}) {
				t.Errorf("tile (%d,%d): on it %v, place %d, and place %d is tile %v", x, y, a.Has(x, y), a.Index(x, y), i, a.Tile(i))
			}
			i++
		}
	}
	if i != a.Size() {
		t.Errorf("%d tiles, and the size is %d", i, a.Size())
	}
	for _, off := range []TilePos{{X: -8, Y: 0}, {X: 4, Y: 0}, {X: 0, Y: -4}, {X: 0, Y: 2}} {
		if a.Has(off.X, off.Y) {
			t.Errorf("tile %v is not on the area", off)
		}
	}
	for _, bad := range []Area{{}, {W: 5}, {W: -5, H: -5}, {W: MaxMapSide + 1, H: 1}, {W: MaxMapSide, H: MaxMapTiles/MaxMapSide + 1}, {W: 1 << 40, H: 1 << 40}} {
		if bad.CheckSize() == nil {
			t.Errorf("a village can have the area %+v", bad)
		}
	}
	for _, good := range []Area{{W: 1, H: 1}, {W: MaxMapSide, H: MaxMapTiles / MaxMapSide}, {X: -300, Y: -300, W: 512, H: 512}, StartArea()} {
		if err := good.CheckSize(); err != nil {
			t.Error(err)
		}
	}
}

// The same bytes on another place are another land. The land that every village started
// with keeps the version that it always had (TestSetTerrain): open clients and kept paintings name it.
func TestTerrainVersionKnowsThePlace(t *testing.T) {
	data := slices.Repeat([]byte{TerrainLightGrass}, StartArea().Size())
	seen := map[string]Area{}
	for _, a := range []Area{StartArea(), {X: -4, W: 260, H: 204}, {Y: -4, W: 260, H: 204}, {W: 204, H: 260}} {
		v := (&Terrain{Area: a, Data: data}).Version()
		if other, twice := seen[v]; twice {
			t.Errorf("%+v and %+v have one version", a, other)
		}
		seen[v] = a
	}
	// The client works it out for itself (client/tests/terrain_saver_test.gd has the same one).
	small := &Terrain{Area: Area{X: -2, Y: -1, W: 3, H: 2}, Data: []byte{1, 2, 3, 4, 5, 6}}
	if got := small.Version(); got != "11cb7ba6f625f3b8d74d76ffbedf877856ab81c4be8849455070c45de7739da4" {
		t.Errorf("version of a small land = %q", got)
	}
}

// A way does not depend on where the numbers of the tiles begin, or on how large the map
// of the search before was.
func TestFindPathOnAnyLand(t *testing.T) {
	rng := rand.New(rand.NewPCG(1611, 1))
	costs := []uint8{0, 1, 1, 3, 3, OverhangSurcharge}
	for _, size := range []Area{{W: 40, H: 30}, {W: 90, H: 120}, {W: 25, H: 25}, StartArea()} {
		home := &WalkGrid{Area: size, cost: make([]uint8, size.Size())}
		for i := range home.cost {
			home.cost[i] = costs[rng.IntN(len(costs))]
		}
		moved := &WalkGrid{Area: size, cost: home.cost}
		moved.X, moved.Y = -13, -200
		there := func(p GridPoint) GridPoint { return GridPoint{X: p.X + moved.X, Y: p.Y + moved.Y} }
		ways := 0
		for range 60 {
			from := GridPoint{X: rng.IntN(size.W+4) - 2, Y: rng.IntN(size.H+4) - 2}
			to := GridPoint{X: from.X + rng.IntN(17) - 8, Y: from.Y + rng.IntN(17) - 8}
			want := FindPath(home, from, to)
			for i, p := range want {
				want[i] = there(p)
			}
			if got := FindPath(moved, there(from), there(to)); !slices.Equal(got, want) {
				t.Fatalf("%+v from %v to %v: %v, and on the moved land %v", size, from, to, want, got)
			}
			if len(want) > 1 {
				ways++
			}
		}
		if ways == 0 {
			t.Errorf("%+v: no way was found at all", size)
		}
	}
}

// Everything that reads the ground gives the same answer on land that goes on further
// round the same village.
func TestTheSameVillageOnLargerLand(t *testing.T) {
	const picture = `
..........~~~~......
####################
####################
........c...........
....................
......HHH...........
......HHH....~~.....
....................
`
	small := cartVillage(t, picture)
	large := cartVillage(t, picture)
	large.Terrain = onLand(large.Terrain, Area{X: -35, Y: -20, W: 400, H: 300}, TerrainDeepWater)

	a, err := buildWalkGrid(small)
	if err != nil {
		t.Fatal(err)
	}
	b, err := buildWalkGrid(large)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := newCartGround(small, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	cb, err := newCartGround(large, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range small.Terrain.Data {
		at := small.Terrain.Tile(i)
		if a.CostAt(at.X, at.Y) != b.CostAt(at.X, at.Y) || isWaterTile(small, at.X, at.Y) != isWaterTile(large, at.X, at.Y) ||
			ca.isBlocked(at.X, at.Y) != cb.isBlocked(at.X, at.Y) {
			t.Fatalf("tile %v is not the same ground on the larger land", at)
		}
	}
	from, to := cartTile(1, 1), cartTile(17, 1)
	want := ca.search(from, 0, map[GridPoint]int{to: 0}, nil)
	if got := cb.search(from, 0, map[GridPoint]int{to: 0}, nil); len(want) < 10 || !slices.Equal(got, want) {
		t.Errorf("the cart goes %v, and on the larger land %v", want, got)
	}
}

// Travelers and their carts come in and go out where a road meets the edge of the land,
// wherever that is.
func TestRoadsAtTheEdgeOfAnyLand(t *testing.T) {
	// So large that no road is near two edges, also after a growth.
	land := Area{X: -60, Y: -50, W: 120, H: 100}
	w := &World{Terrain: &Terrain{Area: land, Data: slices.Repeat([]byte{TerrainDarkGrass}, land.Size())}}
	for _, road := range []struct {
		name  string
		tiles func(n int) GridPoint
		edge  GridPoint // the north-west tile of the road's last block
		in    cartHeading
	}{
		{"north", func(n int) GridPoint { return GridPoint{X: -5, Y: -50 + n} }, GridPoint{X: -5, Y: -50}, 1},
		{"south", func(n int) GridPoint { return GridPoint{X: 9, Y: 49 - n} }, GridPoint{X: 9, Y: 48}, 3},
		{"west", func(n int) GridPoint { return GridPoint{X: -60 + n, Y: 3} }, GridPoint{X: -60, Y: 3}, 0},
		{"east", func(n int) GridPoint { return GridPoint{X: 59 - n, Y: -4} }, GridPoint{X: 58, Y: -4}, 2},
	} {
		t.Run(road.name, func(t *testing.T) {
			one := &World{Terrain: onLand(w.Terrain, land, 0)}
			for n := range 9 {
				p := road.tiles(n)
				one.Terrain.Data[land.Index(p.X, p.Y)] = TerrainDirt
				if road.in%2 == 0 { // two tiles wide, or no cart can use it
					one.Terrain.Data[land.Index(p.X, p.Y+1)] = TerrainDirt
				} else {
					one.Terrain.Data[land.Index(p.X+1, p.Y)] = TerrainDirt
				}
			}
			ground, err := newCartGround(one, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			if ends := roadEnds(ground); len(ends) != 1 || ends[road.edge] != road.in {
				t.Errorf("the carts' road ends are %v, want %v", ends, road.edge)
			}
			if !atMapEdge(land, road.edge) || atMapEdge(land, GridPoint{X: 0, Y: 0}) {
				t.Error("the edge of the land is not where it should be")
			}
			grid, err := buildWalkGrid(one)
			if err != nil {
				t.Fatal(err)
			}
			at, ok := pickEdgeTileReaching(one, grid, oldrand.New(oldrand.NewSource(1)), func(GridPoint) bool { return true })
			first := road.tiles(0) // the road is two tiles wide
			second := GridPoint{X: first.X + 1, Y: first.Y}
			if road.in%2 == 0 {
				second = GridPoint{X: first.X, Y: first.Y + 1}
			}
			if !ok || at != first && at != second {
				t.Errorf("a traveler comes in at %v (%v), want %v or %v", at, ok, first, second)
			}

			// The village grows on that side. The road goes on, and its new end is the way in.
			const more = 12
			side := map[string]Side{"north": SideNorth, "south": SideSouth, "west": SideWest, "east": SideEast}[road.name]
			grown, _, err := one.Terrain.Grow(side, more, nil)
			if err != nil {
				t.Fatal(err)
			}
			one.Terrain = grown
			out := func(p GridPoint) GridPoint { // as far out as the land has grown
				step := cartStep[(road.in+2)%4]
				return GridPoint{X: p.X + more*step.X, Y: p.Y + more*step.Y}
			}
			if ground, err = newCartGround(one, "", nil); err != nil {
				t.Fatal(err)
			}
			if ends := roadEnds(ground); len(ends) != 1 || ends[out(road.edge)] != road.in {
				t.Errorf("after the growth the carts' road ends are %v, want %v", ends, out(road.edge))
			}
			if grid, err = buildWalkGrid(one); err != nil {
				t.Fatal(err)
			}
			old := at
			at, ok = pickEdgeTileReaching(one, grid, oldrand.New(oldrand.NewSource(1)), func(p GridPoint) bool { return FindPath(grid, p, old) != nil })
			if !ok || at != out(first) && at != out(second) {
				t.Errorf("after the growth a traveler comes in at %v (%v), want %v or %v", at, ok, out(first), out(second))
			}
		})
	}
}

// Land of one row or one column has a way for people and no room for a cart.
func TestNoCartOnLandOfOneRow(t *testing.T) {
	for _, land := range []Area{{X: -3, Y: 2, W: 12, H: 1}, {X: 4, Y: -6, W: 1, H: 12}, {W: 1, H: 1}} {
		w := &World{Terrain: &Terrain{Area: land, Data: slices.Repeat([]byte{TerrainDirt}, land.Size())}}
		ground, err := newCartGround(w, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if ends := roadEnds(ground); len(ends) != 0 {
			t.Errorf("%+v: a cart comes in at %v", land, ends)
		}
	}
}

// A saved cart that no tile is under is left out at the start, and the others stay.
func TestCartsOffTheMapAreLeftOut(t *testing.T) {
	w := cartVillage(t, strings.Repeat("....................\n", 3))
	on, far := GridPoint{X: 5, Y: 5}, GridPoint{X: 100_000, Y: 5}
	w.Environment.Carts = map[CartID]*Cart{
		"here":     {ID: "here", At: on},
		"far":      {ID: "far", At: far},
		"far home": {ID: "far home", At: on, Home: &CartStand{At: far}},
		"edge":     {ID: "edge", At: GridPoint{X: StartMapW - 1, Y: 5}}, // it is two tiles wide
	}
	w.dropCartsOffTheMap()
	if len(w.Environment.Carts) != 1 || w.Environment.Carts["here"] == nil {
		t.Errorf("the carts are %v", w.Environment.Carts)
	}
}
