// Package villagegen lays a village out anew: the same buildings, fields and
// people as the map it is given, on the same land, in other places and with
// other roads (LLM-1489). A new install runs it once, so that its village is its
// own. The same map and seed always give the same layout.
//
// The land and the water stay, mirrored on either axis by the seed. The roads
// come up, the buildings are placed by what they are (place.go), and new roads
// are laid to them (roads.go). A place of many separate pieces, such as the burying
// ground, moves whole (yards.go). What a player sees of it all has rules of its own
// (pictures.go). Thick woods close the edge of the map (woods.go). Every layout is checked by the engine's own walk
// grid (verify.go), and one that fails is drawn again.
package villagegen

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	// Only the starter village is laid out anew, so its land is the only one here: its size,
	// and its first and last columns and rows.
	mapW  = sim.StartMapW
	mapH  = sim.StartMapH
	west  = sim.StartMapX
	north = sim.StartMapY
	east  = west + mapW - 1
	south = north + mapH - 1

	// maxAttempts is how many layouts one seed may draw before Generate gives up.
	maxAttempts = 25
)

// Map is the village a layout is made from.
type Map struct {
	Terrain *sim.Terrain
	Assets  map[sim.AssetID]*sim.Asset
	Objects map[sim.VillageObjectID]*sim.VillageObject
	Actors  map[sim.ActorID]*sim.Actor
}

// Layout is where everything goes. It names every object and actor of the Map
// except the bridges in Removed.
type Layout struct {
	Seed    uint64
	Attempt int
	Terrain *sim.Terrain
	Square  sim.TilePos
	Objects map[sim.VillageObjectID]sim.WorldPos
	Actors  map[sim.ActorID]sim.TilePos

	// The new roads may cross the river more or fewer times than the old ones.
	// NewBridges are placements to add, copies of BridgeLike; Removed are the
	// bridges left over and what was attached to them, in the order to delete them.
	NewBridges []sim.WorldPos
	BridgeLike sim.VillageObjectID
	Removed    []sim.VillageObjectID
}

// errLayout marks a layout that did not work out, which another attempt may.
var errLayout = errors.New("layout")

// Generate lays the village out. It does not change m.
func Generate(m Map, seed uint64) (*Layout, error) {
	if !m.Terrain.Whole() || m.Terrain.Area != sim.StartArea() {
		return nil, fmt.Errorf("villagegen: the map has not the starter village's %dx%d terrain", mapW, mapH)
	}
	for id, o := range m.Objects {
		if m.Assets[o.AssetID] == nil {
			return nil, fmt.Errorf("villagegen: object %s has unknown asset %q", id, o.AssetID)
		}
	}
	var last error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		b := newBuilder(m, seed, attempt)
		layout, err := b.build()
		if err == nil {
			return layout, nil
		}
		if !errors.Is(err, errLayout) {
			return nil, err
		}
		last = err
	}
	return nil, fmt.Errorf("villagegen: no layout for seed %d in %d attempts: %w", seed, maxAttempts, last)
}

// builder holds one attempt.
type builder struct {
	m       Map
	seed    uint64
	attempt int
	rng     *rand.Rand

	flipX, flipY bool
	ids          []sim.VillageObjectID // sorted, so that a seed always draws the same
	old          map[sim.VillageObjectID]sim.TilePos

	land    []byte
	shore   []int  // steps to the nearest water
	inReach []bool // land the square can be joined to by road
	used    []bool // ground a building or field has taken, with its margin
	solid   []bool // ground no road may cross
	road    []bool
	taken   []bool // ground a loose thing was moved to
	square  sim.TilePos

	plan    plan
	at      map[sim.VillageObjectID]sim.TilePos
	sites   map[sim.TilePos][]crossing
	bridges map[sim.TilePos]bool
}

func newBuilder(m Map, seed uint64, attempt int) *builder {
	b := &builder{
		m: m, seed: seed, attempt: attempt,
		rng:     rand.New(rand.NewPCG(seed, uint64(attempt))),
		old:     make(map[sim.VillageObjectID]sim.TilePos, len(m.Objects)),
		used:    make([]bool, mapW*mapH),
		solid:   make([]bool, mapW*mapH),
		road:    make([]bool, mapW*mapH),
		taken:   make([]bool, mapW*mapH),
		at:      make(map[sim.VillageObjectID]sim.TilePos, len(m.Objects)),
		bridges: map[sim.TilePos]bool{},
	}
	for id, o := range m.Objects {
		b.ids = append(b.ids, id)
		b.old[id] = o.Pos.Tile()
	}
	sort.Slice(b.ids, func(i, j int) bool { return b.ids[i] < b.ids[j] })
	b.flipX = b.rng.IntN(2) == 0
	b.flipY = b.rng.IntN(2) == 0
	return b
}

func (b *builder) build() (*Layout, error) {
	b.plan = b.makePlan()
	b.prepareLand()
	b.findCrossings()
	if err := b.placeAll(); err != nil {
		return nil, err
	}
	if err := b.layRoads(); err != nil {
		return nil, err
	}
	if err := b.placeLoose(); err != nil {
		return nil, err
	}
	layout := b.layout()
	b.growWoods(layout)
	reached, err := b.verify(layout)
	if err != nil {
		return nil, err
	}
	if layout.Actors, err = b.placeActors(reached); err != nil {
		return nil, err
	}
	return layout, nil
}

func (b *builder) layout() *Layout {
	l := &Layout{
		Seed: b.seed, Attempt: b.attempt,
		Terrain: &sim.Terrain{Area: sim.StartArea(), Data: b.land},
		Square:  b.square,
		Objects: make(map[sim.VillageObjectID]sim.WorldPos, len(b.at)),
	}
	for _, id := range b.ids {
		if to, ok := b.at[id]; ok {
			l.Objects[id] = b.keepOffset(id, to)
		}
	}
	at := make([]sim.TilePos, 0, len(b.bridges))
	for t := range b.bridges {
		at = append(at, t)
	}
	sortTiles(at)
	for i, id := range b.plan.bridges {
		if i < len(at) {
			l.Objects[id] = b.keepOffset(id, at[i])
		} else {
			l.Removed = append(l.Removed, id)
		}
	}
	if len(at) > len(b.plan.bridges) {
		l.BridgeLike = b.plan.bridges[0]
		for _, t := range at[len(b.plan.bridges):] {
			l.NewBridges = append(l.NewBridges, b.keepOffset(l.BridgeLike, t))
		}
	}
	b.placeOverlays(l)
	return l
}

// placeOverlays puts each overlay where its object went, and removes it with a
// bridge that is gone. The passes let an overlay stand on another one. An overlay
// whose object is not on the map keeps its own ground.
func (b *builder) placeOverlays(l *Layout) {
	removed := map[sim.VillageObjectID]bool{}
	for _, id := range l.Removed {
		removed[id] = true
	}
	for moved := true; moved; {
		moved = false
		for _, id := range b.ids {
			o := b.m.Objects[id]
			if _, done := l.Objects[id]; done || removed[id] || o.AttachedTo == "" {
				continue
			}
			if removed[o.AttachedTo] {
				removed[id], moved = true, true
				// Before its parent, whose deletion would take it along.
				l.Removed = append([]sim.VillageObjectID{id}, l.Removed...)
				continue
			}
			if to, ok := l.Objects[o.AttachedTo]; ok {
				from := b.m.Objects[o.AttachedTo].Pos
				l.Objects[id] = sim.WorldPos{X: to.X + o.Pos.X - from.X, Y: to.Y + o.Pos.Y - from.Y}
				moved = true
			}
		}
	}
	for _, id := range b.ids {
		if _, done := l.Objects[id]; !done && !removed[id] {
			l.Objects[id] = b.keepOffset(id, b.flip(b.old[id]))
		}
	}
}

// keepOffset is the world position of an object moved to tile t: it stands at
// the same spot in its new tile as it did in its old one.
func (b *builder) keepOffset(id sim.VillageObjectID, t sim.TilePos) sim.WorldPos {
	pos, from, to := b.m.Objects[id].Pos, b.old[id].Origin(), t.Origin()
	return sim.WorldPos{X: to.X + pos.X - from.X, Y: to.Y + pos.Y - from.Y}
}

func (b *builder) flip(t sim.TilePos) sim.TilePos {
	if b.flipX {
		t.X = west + east - t.X
	}
	if b.flipY {
		t.Y = north + south - t.Y
	}
	return t
}

func (b *builder) asset(id sim.VillageObjectID) *sim.Asset {
	return b.m.Assets[b.m.Objects[id].AssetID]
}

// cell is a tile's place in the bytes of the land and in every list with one entry for each
// tile, and tileAt is the reverse.
func cell(t sim.TilePos) int { return sim.StartArea().Index(t.X, t.Y) }

func tileAt(cell int) sim.TilePos { return sim.StartArea().Tile(cell) }

func inMap(t sim.TilePos) bool { return sim.StartArea().Has(t.X, t.Y) }

func dist(a, b sim.TilePos) float64 {
	return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))
}

func sortTiles(ts []sim.TilePos) {
	sort.Slice(ts, func(i, j int) bool { return cell(ts[i]) < cell(ts[j]) })
}

// rect is a block of tiles, its last row and column included.
type rect struct{ x0, y0, x1, y1 int }

func (r rect) grow(n int) rect { return rect{r.x0 - n, r.y0 - n, r.x1 + n, r.y1 + n} }

// around is the smallest block with both r and o in it.
func (r rect) around(o rect) rect {
	return rect{min(r.x0, o.x0), min(r.y0, o.y0), max(r.x1, o.x1), max(r.y1, o.y1)}
}

func (r rect) has(t sim.TilePos) bool {
	return t.X >= r.x0 && t.X <= r.x1 && t.Y >= r.y0 && t.Y <= r.y1
}

// center is the middle tile, the north-western one of two. Not (x0+x1)/2, which Go rounds
// to the other side below 0.
func (r rect) center() sim.TilePos {
	return sim.TilePos{X: r.x0 + (r.x1-r.x0)/2, Y: r.y0 + (r.y1-r.y0)/2}
}

// each calls f for every tile of r that is on the map.
func (r rect) each(f func(sim.TilePos)) {
	for y := max(north, r.y0); y <= min(south, r.y1); y++ {
		for x := max(west, r.x0); x <= min(east, r.x1); x++ {
			f(sim.TilePos{X: x, Y: y})
		}
	}
}

// footprint is the ground an asset covers when its anchor stands on t.
func footprint(a *sim.Asset, t sim.TilePos) rect {
	return rect{t.X - a.FootprintLeft, t.Y - a.FootprintTop, t.X + a.FootprintRight, t.Y + a.FootprintBottom}
}
