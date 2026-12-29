package sim

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"maps"
	"math/rand"
	"slices"
	"time"
)

// road_blockage.go — LLM-1629. What lies across a road to another village while nobody can
// use it: a washout, a snowdrift, a mire, or the growth over a road that was never open.
//
// It follows the SIGN of the road (KnownVillage.Open), so it comes and goes five minutes
// behind the coordinator, and a restart changes nothing. It is one placed object, three
// tiles along the road and as wide as the road, at the place nearest to the sign between it and the
// edge of the map where nobody can walk around it. Farther out the woods are dark, and their
// trees hide it. Where the land is open everywhere, nothing is
// placed, and the owner is told (Snapshot.RoadCannotClose).
//
// Its asset says everything about it: what it is, which way the road runs and how wide it
// is. So there is nothing more to save. It is no public work: nobody here can clear it, and
// nobody is paid to. Only this file places and removes one (ErrRoadBlockage).
//
// settleRoadBlockages compares what should lie on the roads with what lies there, at each
// beat of the road ticker. One function for a road that closes or opens, a restart, land
// that was painted, and a sign that was moved. The walk table is on the ticket.

// RoadBlockKind is what lies on a road. "" is nothing.
type RoadBlockKind string

const (
	RoadWashout   RoadBlockKind = "washout"
	RoadSnowdrift RoadBlockKind = "snowdrift"
	RoadMire      RoadBlockKind = "mire"
	RoadGrowth    RoadBlockKind = "growth" // there is no road yet
)

// roadBlockKinds has a fixed order: the place in it is part of the asset's id.
var roadBlockKinds = []RoadBlockKind{RoadWashout, RoadSnowdrift, RoadMire, RoadGrowth}

const (
	// widestBlockage is how many tiles wide a road may be that can be closed.
	widestBlockage = 3
	// blockageReach is how many tiles along the road it takes before and behind its middle
	// row. The picture is as large as that: nobody is to stand in the water.
	blockageReach = 1
	// mostBehind is how many tiles may be shut off behind a blockage. What is cut off is the
	// end of a road, and not a part of the village.
	mostBehind = 200
	// roadStumpTime is how long the stumps of the cut growth stand beside a new road.
	roadStumpTime = 7 * 24 * time.Hour
)

// ErrRoadBlockage: the owner of a village can do nothing about a closed road.
var ErrRoadBlockage = errors.New("this lies on the road as long as the road is closed, and nobody can move or clear it")

// roadBlockLook is one asset: a kind, for one way that a road can run and one width.
type roadBlockLook struct {
	Kind RoadBlockKind
	// WestEast: the road runs from west to east, so the blockage lies from north to south.
	WestEast bool
	Width    int
}

// RoadCutGrowthAssetID is what stays of the growth at the side of a road that has opened.
const RoadCutGrowthAssetID AssetID = "16290000-0000-4000-8000-000000000001"

// roadStumpsSecond is the state with the other picture of the stumps.
const roadStumpsSecond = "second"

// assetID is fixed: the migration LLM-1629-road-blockage has the same ones.
func (l roadBlockLook) assetID() AssetID {
	way := 1
	if l.WestEast {
		way = 2
	}
	return AssetID(fmt.Sprintf("16290000-0000-4000-8000-000000000%d%d%d", slices.Index(roadBlockKinds, l.Kind)+1, way, l.Width))
}

var roadBlockLooks = func() map[AssetID]roadBlockLook {
	looks := map[AssetID]roadBlockLook{}
	for _, kind := range roadBlockKinds {
		for _, westEast := range []bool{false, true} {
			for width := 1; width <= widestBlockage; width++ {
				l := roadBlockLook{Kind: kind, WestEast: westEast, Width: width}
				looks[l.assetID()] = l
			}
		}
	}
	return looks
}()

// RoadBlockage is what o blocks a road with, or "" for any other object. Nil-safe.
func (o *VillageObject) RoadBlockage() RoadBlockKind {
	if o == nil {
		return ""
	}
	return roadBlockLooks[o.AssetID].Kind
}

// Scene is what one sees who stands before it, as a sentence for a villager's prompt.
func (k RoadBlockKind) Scene() string {
	switch k {
	case RoadWashout:
		return "A brook has torn the road away: brown water runs fast through a deep gully, right across."
	case RoadSnowdrift:
		return "A wall of drifted snow lies right across the road, higher than a man. Only the tips of the young trees look out of it."
	case RoadMire:
		return "The road has sunk into black mud, right across, and a cart wheel is stuck in it to the hub."
	case RoadGrowth:
		return "The old wheel tracks fade into brambles, ferns and young birches, too thick for anybody to get through."
	}
	return ""
}

// Short is the same in few words: for whoever is not there, and for a player.
func (k RoadBlockKind) Short() string {
	switch k {
	case RoadWashout:
		return "A brook has torn the road away there."
	case RoadSnowdrift:
		return "A wall of drifted snow lies across it there."
	case RoadMire:
		return "It has sunk into black mud there."
	case RoadGrowth:
		return "The old track is grown over with brambles and young birches there."
	}
	return ""
}

// notByHand refuses to change a road blockage. The commands behind the editor and the
// umbilical ask it.
func (w *World) notByHand(id VillageObjectID) error {
	if w.VillageObjects[id].RoadBlockage() != "" {
		return ErrRoadBlockage
	}
	return nil
}

// roadLine is the place of a blockage: a row of tiles from one side of a road to the other,
// which is its middle, and blockageReach more rows on both sides of that.
type roadLine struct {
	First    TilePos // the most northern or western tile
	WestEast bool    // the way of the road, as in roadBlockLook
	Width    int
}

func (l roadLine) tile(n int) TilePos {
	if l.WestEast {
		return TilePos{X: l.First.X, Y: l.First.Y + n}
	}
	return TilePos{X: l.First.X + n, Y: l.First.Y}
}

// row is the line moved along its road.
func (l roadLine) row(on int) roadLine {
	if l.WestEast {
		l.First.X += on
	} else {
		l.First.Y += on
	}
	return l
}

// tiles is all that it covers.
func (l roadLine) tiles() []TilePos {
	var out []TilePos
	for on := -blockageReach; on <= blockageReach; on++ {
		for n := range l.Width {
			out = append(out, l.row(on).tile(n))
		}
	}
	return out
}

// anchor is the tile that the object stands on: the middle, or of two tiles the first. The
// footprints in the catalog count from there.
func (l roadLine) anchor() TilePos { return l.tile((l.Width - 1) / 2) }

// lineOf is the line that a blockage lies on.
func lineOf(o *VillageObject) roadLine {
	look := roadBlockLooks[o.AssetID]
	l := roadLine{First: o.Pos.Tile(), WestEast: look.WestEast, Width: look.Width}
	l.First = l.tile(-((look.Width - 1) / 2))
	return l
}

// roadEnd is a road that leaves the map, with the signs that stand at it.
type roadEnd struct {
	tiles []TilePos // the road's tiles at the edge of the land
	signs []*VillageObject
}

// shut: none of the villages of its signs can be reached, as the signs have it.
func (e *roadEnd) shut(known map[string]KnownVillage) bool {
	return !e.any(func(id string) bool { return known[id].Open })
}

// neverOpen: there is no road yet to any of them.
func (e *roadEnd) neverOpen(known map[string]KnownVillage) bool {
	return !e.any(func(id string) bool { v, ok := known[id]; return ok && !v.NoRoad })
}

func (e *roadEnd) any(is func(villageID string) bool) bool {
	return slices.ContainsFunc(e.signs, func(o *VillageObject) bool { return slices.ContainsFunc(o.LeadsTo, is) })
}

// roadEnds sorts the signs by the road that they stand at. Two signs at one road are one
// end. far has the signs that stand at none.
func roadEndsOf(t *Terrain, signs []*VillageObject) (ends []*roadEnd, far []*VillageObject) {
	for _, sign := range signs {
		tiles := edgeRoad(t, RoadLeavesAt(t, sign))
		if len(tiles) == 0 {
			far = append(far, sign)
			continue
		}
		i := slices.IndexFunc(ends, func(e *roadEnd) bool { return slices.Contains(e.tiles, tiles[0]) })
		if i < 0 {
			i, ends = len(ends), append(ends, &roadEnd{tiles: tiles})
		}
		ends[i].signs = append(ends[i].signs, sign)
	}
	return ends, far
}

// edgeRoad is the road tiles at the edge of the land that hang together with at, or none
// when at is no such tile.
func edgeRoad(t *Terrain, at TilePos) []TilePos {
	land := t.Where()
	is := func(p TilePos) bool {
		b, ok := t.At(p.X, p.Y)
		return ok && (b == TerrainDirt || b == TerrainCobblestone) &&
			(p.X == land.X || p.X == land.X+land.W-1 || p.Y == land.Y || p.Y == land.Y+land.H-1)
	}
	if !is(at) {
		return nil
	}
	tiles, _ := flood([]TilePos{at}, land.Size(), is)
	return sortedTiles(tiles)
}

// flood is every tile that can be walked to from the first ones. It stops with whole false
// as soon as there are more than most.
func flood(from []TilePos, most int, walk func(TilePos) bool) (seen map[TilePos]bool, whole bool) {
	seen = map[TilePos]bool{}
	var queue []TilePos
	add := func(p TilePos) {
		if !seen[p] && walk(p) {
			seen[p] = true
			queue = append(queue, p)
		}
	}
	for _, p := range from {
		add(p)
	}
	for len(queue) > 0 {
		if len(seen) > most {
			return seen, false
		}
		p := queue[0]
		queue = queue[1:]
		for _, d := range cardinalSteps {
			add(TilePos{X: p.X + d.X, Y: p.Y + d.Y})
		}
	}
	return seen, true
}

// roadGround is the village as the search for a place reads it, out of the running world or
// out of a snapshot. The blockages themselves are not in it.
type roadGround struct {
	terrain *Terrain
	grid    *WalkGrid
	// notHere is bridges, gates and the signs themselves: nothing lies on those.
	notHere map[TilePos]bool
	// places are what people walk to, each by the tiles from which one gets to it. Nobody
	// may be shut off from one.
	places [][]TilePos
}

func newRoadGround(terrain *Terrain, assets map[AssetID]*Asset, objects map[VillageObjectID]*VillageObject, structures map[StructureID]*Structure) (*roadGround, error) {
	rest := maps.Clone(objects)
	maps.DeleteFunc(rest, func(_ VillageObjectID, o *VillageObject) bool { return o == nil || o.RoadBlockage() != "" })
	grid, err := NewWalkGrid(terrain, assets, rest)
	if err != nil {
		return nil, err
	}
	g := &roadGround{terrain: terrain, grid: grid, notHere: map[TilePos]bool{}}
	for id, o := range rest {
		a := assets[o.AssetID]
		if a == nil || o.AttachedTo != "" {
			continue
		}
		_, building := structures[StructureID(id)]
		at := o.Pos.Tile()
		if building && assetHasDoor(a) {
			g.places = append(g.places, []TilePos{{X: at.X + *a.DoorOffsetX, Y: at.Y + *a.DoorOffsetY}})
		}
		on := a.IsPassage || isFenceGateAsset(a) || o.IsRoadSign()
		var around []TilePos
		for y := at.Y - a.FootprintTop - 1; y <= at.Y+a.FootprintBottom+1; y++ {
			for x := at.X - a.FootprintLeft - 1; x <= at.X+a.FootprintRight+1; x++ {
				p := TilePos{X: x, Y: y}
				if grid.CanWalk(x, y) {
					around = append(around, p)
				}
				if on && x >= at.X-a.FootprintLeft && x <= at.X+a.FootprintRight && y >= at.Y-a.FootprintTop && y <= at.Y+a.FootprintBottom {
					g.notHere[p] = true
				}
			}
		}
		if len(around) > 0 && (building || o.IsRoadSign() || o.Attributable()) {
			g.places = append(g.places, around)
		}
	}
	return g, nil
}

// closes reports whether something on this line closes the road for everybody and shuts
// nobody off from anything, and what lies behind it then. open is the ends of the roads that
// can be used: none of them may be behind it.
func (g *roadGround) closes(l roadLine, end *roadEnd, open map[TilePos]bool) (behind map[TilePos]bool, ok bool) {
	if !g.fits(l) {
		return nil, false
	}
	on := map[TilePos]bool{}
	for _, p := range l.tiles() {
		on[p] = true
	}
	walk := func(p TilePos) bool { return !on[p] && g.grid.CanWalk(p.X, p.Y) }
	behind, whole := flood(end.tiles, mostBehind, walk)
	if !whole {
		return nil, false // there is a way around it, or too much would be shut off
	}
	for p := range open {
		if behind[p] || on[p] {
			return nil, false
		}
	}
	for _, place := range g.places {
		if !slices.ContainsFunc(place, func(p TilePos) bool { return !behind[p] && !on[p] }) {
			return nil, false
		}
	}
	// On its near side is the village, and all of it: no pocket in which somebody would be
	// caught, and no two parts whose only way to each other goes over this line.
	near := g.near(l, behind)
	if len(near) == 0 {
		return nil, false
	}
	if _, whole := flood(near[:1], mostBehind, walk); whole {
		return nil, false
	}
	for _, p := range near[1:] {
		if FindPathBlocking(g.grid, near[0], p, l.tiles()) == nil {
			return nil, false
		}
	}
	return behind, true
}

// fits reports whether something can lie there: with a road in its middle row, on no bridge,
// and with no open ground beside it in any of its rows, which its picture would cover.
func (g *roadGround) fits(l roadLine) bool {
	land, road := g.terrain.Where(), false
	for on := -blockageReach; on <= blockageReach; on++ {
		row := l.row(on)
		for n := range l.Width {
			p := row.tile(n)
			if !land.Has(p.X, p.Y) || g.notHere[p] {
				return false
			}
			road = road || on == 0 && g.isRoad(p)
		}
		if g.walk(row.tile(0)) && g.walk(row.tile(-1)) || g.walk(row.tile(l.Width-1)) && g.walk(row.tile(l.Width)) {
			return false
		}
	}
	return road
}

// wideEnough makes a line so wide that it covers the way in each of its rows: a road can be
// wider there than in the middle one, or go a step aside. ok is false when that is too wide.
func (g *roadGround) wideEnough(l roadLine) (_ roadLine, ok bool) {
	for l.Width <= widestBlockage {
		before, after := false, false
		for on := -blockageReach; on <= blockageReach; on++ {
			row := l.row(on)
			before = before || g.walk(row.tile(0)) && g.walk(row.tile(-1))
			after = after || g.walk(row.tile(l.Width-1)) && g.walk(row.tile(l.Width))
		}
		if !before && !after {
			return l, true
		}
		if before {
			l.First, l.Width = l.tile(-1), l.Width+1
		}
		if after {
			l.Width++
		}
	}
	return l, false
}

func (g *roadGround) walk(p TilePos) bool { return g.grid.CanWalk(p.X, p.Y) }

// isRoad: a road that one can walk on.
func (g *roadGround) isRoad(p TilePos) bool {
	b, _ := g.terrain.At(p.X, p.Y)
	return (b == TerrainDirt || b == TerrainCobblestone) && g.walk(p)
}

// shut takes a line that is closed out of the ground, so that the next one is judged with it:
// each of two lines alone can leave the village whole, and both together part it.
func (g *roadGround) shut(l roadLine) {
	for _, p := range l.tiles() {
		g.grid.cost[g.grid.Index(p.X, p.Y)] = 0
	}
}

// near is the tiles beside a line from which one comes out of the village.
func (g *roadGround) near(l roadLine, behind map[TilePos]bool) []TilePos {
	on := l.tiles()
	var out []TilePos
	for _, p := range on {
		for _, d := range cardinalSteps {
			n := TilePos{X: p.X + d.X, Y: p.Y + d.Y}
			if g.grid.CanWalk(n.X, n.Y) && !behind[n] && !slices.Contains(on, n) && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// place finds the line on which this road can be closed: the one nearest to its sign, where
// the village sees it, and of two as near the narrower.
func (g *roadGround) place(end *roadEnd, open map[TilePos]bool) (best roadLine, behind map[TilePos]bool, ok bool) {
	land := g.terrain.Where()
	// Far enough: a road goes on to its first open ground, and past that no line can close it.
	reached, whole := flood(end.tiles, 4*mostBehind, g.walk)
	if whole && len(reached) <= mostBehind {
		return best, nil, false // no way leads there as it is
	}
	lines := map[roadLine]bool{}
	for p := range reached {
		if !g.isRoad(p) {
			continue
		}
		for _, westEast := range []bool{false, true} {
			if l, ok := g.wideEnough(roadLine{First: p, WestEast: westEast, Width: 1}); ok {
				lines[l] = true
			}
		}
	}
	sign := end.signs[0].Pos.Tile()
	order := slices.SortedFunc(maps.Keys(lines), func(a, b roadLine) int {
		return cmp.Or(cmp.Compare(steps(a.anchor(), sign), steps(b.anchor(), sign)), cmp.Compare(a.Width, b.Width),
			cmp.Compare(land.Index(a.First.X, a.First.Y), land.Index(b.First.X, b.First.Y)), cmp.Compare(btoi(a.WestEast), btoi(b.WestEast)))
	})
	for _, l := range order {
		if behind, ok := g.closes(l, end, open); ok {
			return l, behind, true
		}
	}
	return best, nil, false
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// closedRoad is a road end with what closes it.
type closedRoad struct {
	line   roadLine
	kind   RoadBlockKind
	behind map[TilePos]bool
}

// closes reports whether what lies there closes this road end too: two signs at one road can
// be two ends, if the road is parted at the edge.
func (c closedRoad) closes(e *roadEnd) bool {
	return c.behind[e.tiles[0]] || slices.Contains(c.line.tiles(), e.tiles[0])
}

// closedAlready is the road that is closed by the same thing as e, or nil.
func closedAlready(closed map[*roadEnd]closedRoad, ends []*roadEnd, e *roadEnd) *roadEnd {
	if i := slices.IndexFunc(ends, func(other *roadEnd) bool { c, ok := closed[other]; return ok && c.closes(e) }); i >= 0 {
		return ends[i]
	}
	return nil
}

// matchRoadBlockages finds for each closed road the blockage that closes it. bare has the
// closed roads that none closes, left the blockages that close none.
func (w *World) matchRoadBlockages() (ground *roadGround, ends []*roadEnd, open map[TilePos]bool, closed map[*roadEnd]closedRoad, bare []*roadEnd, left []*VillageObject) {
	signs := w.roadSigns()
	for _, o := range w.VillageObjects {
		if o.RoadBlockage() != "" {
			left = append(left, o)
		}
	}
	if len(signs) == 0 && len(left) == 0 {
		return nil, nil, nil, nil, nil, nil // the village of an owner without neighbors: nothing to do
	}
	slices.SortFunc(left, func(a, b *VillageObject) int { return cmp.Compare(a.ID, b.ID) })
	ends, _ = roadEndsOf(w.Terrain, signs)
	open, closed = map[TilePos]bool{}, map[*roadEnd]closedRoad{}
	for _, e := range ends {
		if e.shut(w.KnownVillages) {
			bare = append(bare, e)
			continue
		}
		for _, p := range e.tiles {
			open[p] = true
		}
	}
	if len(bare) == 0 && len(left) == 0 {
		return nil, ends, open, closed, nil, nil
	}
	ground, err := newRoadGround(w.Terrain, w.Assets, w.VillageObjects, w.Structures)
	if err != nil {
		return nil, ends, open, closed, nil, nil // no land, as in a test: nobody walks anywhere
	}
	used := map[VillageObjectID]bool{}
	bare = slices.DeleteFunc(bare, func(e *roadEnd) bool {
		if other := closedAlready(closed, ends, e); other != nil {
			closed[e] = closed[other]
			return true
		}
		for _, o := range left {
			if w.Assets[o.AssetID] == nil || o.RoadBlockage() == RoadGrowth && !e.neverOpen(w.KnownVillages) {
				continue // growth has no place on a road that was used, as when its sign leads elsewhere now
			}
			if behind, ok := ground.closes(lineOf(o), e, open); ok {
				used[o.ID] = true
				closed[e] = closedRoad{line: lineOf(o), kind: o.RoadBlockage(), behind: behind}
				ground.shut(lineOf(o))
				return true
			}
		}
		return false
	})
	left = slices.DeleteFunc(left, func(o *VillageObject) bool { return used[o.ID] })
	return ground, ends, open, closed, bare, left
}

// setBlockedRoads notes at which signs one sees what. The snapshots share the map, so it is
// replaced and never changed.
func (w *World) setBlockedRoads(closed map[*roadEnd]closedRoad) {
	var next map[VillageObjectID]RoadBlockKind
	for e, c := range closed {
		for _, sign := range e.signs {
			if next == nil {
				next = map[VillageObjectID]RoadBlockKind{}
			}
			next[sign.ID] = c.kind
		}
	}
	w.BlockedRoads = next
}

// loadBlockedRoads is for the start of the engine: what lies on the roads is out of the
// save, and nothing changes before the first beat of the ticker.
func (w *World) loadBlockedRoads() {
	_, _, _, closed, _, _ := w.matchRoadBlockages()
	w.setBlockedRoads(closed)
}

// settleRoadBlockages puts something on each road that is closed, and takes away what lies on
// a road that is not. Then nobody is left behind it.
//
// MUST be called from inside a Command.Fn.
func (w *World) settleRoadBlockages(now time.Time) {
	ground, ends, open, closed, bare, left := w.matchRoadBlockages()
	// What lies on a road that has opened.
	var over []*VillageObject
	left = slices.DeleteFunc(left, func(o *VillageObject) bool {
		opened := slices.ContainsFunc(ends, func(e *roadEnd) bool {
			if e.shut(w.KnownVillages) {
				return false
			}
			_, ok := ground.closes(lineOf(o), e, nil)
			return ok
		})
		if opened {
			over = append(over, o)
		}
		return opened
	})
	for _, e := range bare {
		if other := closedAlready(closed, ends, e); other != nil {
			closed[e] = closed[other]
			continue
		}
		line, behind, ok := ground.place(e, open)
		if !ok {
			continue // the owner reads why (Snapshot.RoadCannotClose)
		}
		kind := newRoadBlockKind(e, w.KnownVillages, SnowTierNow(w), rand.Float64())
		// What lay at this sign at the last beat stays the same when it only has to lie
		// somewhere else, on this road or on the one where the sign stands now.
		for _, sign := range e.signs {
			if was := w.BlockedRoads[sign.ID]; was != "" && (was != RoadGrowth || kind == RoadGrowth) {
				kind = was
				break
			}
		}
		if !w.placeRoadBlockage(line, kind, now) {
			continue
		}
		ground.shut(line)
		w.removeStumps(line, behind, now)
		closed[e] = closedRoad{line: line, kind: kind, behind: behind}
		log.Printf("sim/roads: %s lies on the %s now, at tile (%d,%d), %d wide", kind, e.signs[0].DisplayName, line.First.X, line.First.Y, line.Width)
	}
	for _, o := range append(left, over...) {
		w.removeRoadBlockage(o, now)
		log.Printf("sim/roads: the %s at tile (%d,%d) is gone", o.RoadBlockage(), o.Pos.Tile().X, o.Pos.Tile().Y)
		// The road has opened for the first time, so somebody has cut a way through. For any
		// other reason, such as a sign that is gone, there was no such work.
		if o.RoadBlockage() == RoadGrowth && slices.Contains(over, o) {
			w.leaveStumps(lineOf(o), now)
		}
	}
	w.meltSnowdrifts(closed, now)
	w.setBlockedRoads(closed)
	w.bringToNearSide(ground, closed, now)
}

// newRoadBlockKind chooses what lies on a road that closes now. roll is from 0 to 1.
func newRoadBlockKind(e *roadEnd, known map[string]KnownVillage, snow SnowTier, roll float64) RoadBlockKind {
	switch {
	case e.neverOpen(known):
		return RoadGrowth
	case snow == SnowTierLight || snow == SnowTierDeep:
		return RoadSnowdrift
	case roll < 2.0/3:
		return RoadWashout
	}
	return RoadMire
}

// placeRoadBlockage is false when the catalog has no such thing: a database without the
// migration.
func (w *World) placeRoadBlockage(l roadLine, kind RoadBlockKind, now time.Time) bool {
	id := roadBlockLook{Kind: kind, WestEast: l.WestEast, Width: l.Width}.assetID()
	asset := w.Assets[id]
	if asset == nil {
		log.Printf("sim/roads: the catalog has no %s for a road that is %d wide (asset %s)", kind, l.Width, id)
		return false
	}
	placeVillageObject(w, id, asset, l.anchor().Center(), "", "", asset.DefaultState)
	return true
}

func (w *World) removeRoadBlockage(o *VillageObject, now time.Time) { w.removeRoadThing(o.ID, now) }

// removeRoadThing is DeleteVillageObject without the rule that nobody can remove it.
func (w *World) removeRoadThing(id VillageObjectID, now time.Time) {
	for _, gone := range deleteObjectCascade(w, id) {
		w.emit(&VillageObjectDeleted{ObjectID: gone, At: now})
	}
}

// removeStumps takes away the stumps beside a road that is closed again.
func (w *World) removeStumps(l roadLine, behind map[TilePos]bool, now time.Time) {
	on := l.tiles()
	var stumps []VillageObjectID
	for _, o := range w.VillageObjects {
		if o != nil && o.AssetID == RoadCutGrowthAssetID && slices.ContainsFunc(cardinalSteps[:], func(d TilePos) bool {
			p := o.Pos.Tile()
			p = TilePos{X: p.X + d.X, Y: p.Y + d.Y}
			return behind[p] || slices.Contains(on, p)
		}) {
			stumps = append(stumps, o.ID)
		}
	}
	for _, id := range stumps {
		w.removeRoadThing(id, now)
	}
}

// leaveStumps puts what is left of the growth at both sides of the road. RemoveExpiredObjects
// takes it away.
func (w *World) leaveStumps(l roadLine, now time.Time) {
	asset := w.Assets[RoadCutGrowthAssetID]
	if asset == nil {
		return
	}
	for i, at := range []TilePos{l.tile(-1), l.tile(l.Width)} { // beside its middle row
		state := asset.DefaultState
		if i == 1 && asset.FindState(roadStumpsSecond) != nil {
			state = roadStumpsSecond // not the same picture twice
		}
		if w.Terrain.Where().Has(at.X, at.Y) {
			placeVillageObject(w, RoadCutGrowthAssetID, asset, at.Center(), "", "", state).ExpiresAt = now.Add(roadStumpTime)
		}
	}
}

// meltSnowdrifts makes a washout of a snowdrift when the winter is over and no snow is left: a
// road can be closed for months. The melting snow takes the road with it.
func (w *World) meltSnowdrifts(closed map[*roadEnd]closedRoad, now time.Time) {
	if month, _ := VillageMonthDay(w, now); SeasonOf(month) == SeasonWinter || SnowTierNow(w) != SnowTierNone {
		return
	}
	for e, c := range closed {
		if c.kind != RoadSnowdrift {
			continue
		}
		for _, o := range w.VillageObjects {
			if o.RoadBlockage() == RoadSnowdrift && lineOf(o) == c.line && w.placeRoadBlockage(c.line, RoadWashout, now) {
				w.removeRoadBlockage(o, now)
				break
			}
		}
		c.kind = RoadWashout
		closed[e] = c
	}
}

// bringToNearSide moves everybody and every cart that stands on a blockage or behind one to
// its near side. It runs at each beat, and not only when a road closes, so nobody can be
// shut in who is put there in another way.
func (w *World) bringToNearSide(ground *roadGround, closed map[*roadEnd]closedRoad, now time.Time) {
	for _, c := range closed {
		shut := maps.Clone(c.behind)
		for _, p := range c.line.tiles() {
			shut[p] = true
		}
		// Whoever is on his way out of the village by this road has to go another way.
		going := func(m *MoveIntent) bool {
			return m != nil && m.Destination.Position != nil && shut[*m.Destination.Position]
		}
		var leaving []ActorID
		var caught []*Actor
		for _, a := range w.Actors {
			if a == nil || a.InsideStructureID != "" {
				continue
			}
			if (shut[a.Pos] || going(a.MoveIntent)) && w.isLeaving(a) {
				leaving = append(leaving, a.ID)
			}
			if shut[a.Pos] && cartLedBy(w, a.ID) == nil { // whoever leads a cart is moved with it
				caught = append(caught, a)
			}
		}
		// A place on the near side, from the blockage on: whoever is there already keeps his.
		near, _ := flood(ground.near(c.line, c.behind), 2*mostBehind, func(p TilePos) bool { return !shut[p] && ground.grid.CanWalk(p.X, p.Y) })
		order := sortedTiles(near)
		slices.SortStableFunc(order, func(a, b TilePos) int { return cmp.Compare(steps(a, c.line.anchor()), steps(b, c.line.anchor())) })

		slices.SortFunc(caught, func(a, b *Actor) int { return cmp.Compare(a.ID, b.ID) })
		for _, a := range caught {
			was := a.MoveIntent
			w.putOnNearSide(a, order, now)
			// Whoever was coming into the village goes on from there.
			if was != nil && !going(was) && a.MoveIntent == nil {
				if _, err := MoveActor(a.ID, was.Destination, false, now).Fn(w); err != nil {
					log.Printf("sim/roads: %s does not go on: %v", a.DisplayName, err)
				}
			}
		}
		for _, cart := range cartsInOrder(w) {
			if slices.ContainsFunc(tilesOfBlock(cart.At), func(p TilePos) bool { return shut[p] }) {
				w.putCartOnNearSide(cart, order, now)
			}
		}
		slices.Sort(leaving)
		for _, id := range leaving {
			w.leaveAnotherWay(w.Actors[id], now)
		}
	}
}

func (w *World) putOnNearSide(a *Actor, order []TilePos, now time.Time) {
	for _, p := range order {
		if slices.ContainsFunc(slices.Collect(maps.Values(w.Actors)), func(other *Actor) bool {
			return other != nil && other != a && other.InsideStructureID == "" && other.Pos == p
		}) {
			continue
		}
		if _, err := SetActorPosition(a.ID, p, now).Fn(w); err != nil {
			continue // a duck has a grid of its own
		}
		log.Printf("sim/roads: %s stood at a closed road and is on its near side now, at tile (%d,%d)", a.DisplayName, p.X, p.Y)
		return
	}
	log.Printf("sim/roads: no room on the near side of a closed road for %s", a.DisplayName)
}

// putCartOnNearSide moves a cart, and whoever led it stands beside it. A traveler's cart for
// which there is no room is gone: he goes on on foot, as with any cart that is stuck.
func (w *World) putCartOnNearSide(c *Cart, order []TilePos, now time.Time) {
	driver := w.Actors[c.Driver]
	if driver != nil {
		// This ends the trip and leaves the cart standing.
		w.putOnNearSide(driver, order, now)
		if c = w.Environment.Carts[c.ID]; c == nil || c.Driver != "" {
			return
		}
	}
	taken := map[TilePos]bool{}
	for _, a := range w.Actors {
		if a != nil && a != driver && a.InsideStructureID == "" {
			taken[a.Pos] = true
		}
	}
	for _, p := range order {
		if slices.ContainsFunc(tilesOfBlock(p), func(t TilePos) bool { return taken[t] }) {
			continue
		}
		for _, facing := range append([]string{c.Facing}, cartFacings[:]...) {
			to := *c
			to.At, to.Facing = p, facing
			if _, err := PlaceCart(to, now).Fn(w); err != nil {
				continue
			}
			if driver != nil {
				if _, err := SetActorPosition(driver.ID, besideCart(w, w.Environment.Carts[c.ID]), now).Fn(w); err != nil {
					log.Printf("sim/roads: %s cannot stand beside the cart: %v", driver.DisplayName, err)
				}
			}
			return
		}
	}
	if IsVisitorActorID(c.Owner) {
		removeVisitorCart(w, c.Owner, now)
	}
}

// isLeaving: a traveler, or a player's duck, on the way out of the village.
func (w *World) isLeaving(a *Actor) bool {
	if a.VisitorState != nil {
		return a.VisitorState.Phase == VisitorPhaseDeparting
	}
	st := w.familiars[a.ID]
	return st != nil && st.Departing
}

func (w *World) leaveAnotherWay(a *Actor, now time.Time) {
	switch {
	case a == nil:
	case a.VisitorState != nil:
		beginVisitorDespawn(w, a.ID, a, now, inputsRandOrDefault(nil))
	default:
		beginFamiliarDeparture(w, a, w.familiars[a.ID], now)
	}
}

// besideClosedRoads is the tiles in front of what lies on the roads, on both of its sides.
func besideClosedRoads(w *World, grid *WalkGrid) []TilePos {
	beside := map[TilePos]bool{}
	for _, o := range w.VillageObjects {
		if o.RoadBlockage() == "" {
			continue
		}
		for _, p := range lineOf(o).tiles() {
			for _, d := range cardinalSteps {
				if n := (TilePos{X: p.X + d.X, Y: p.Y + d.Y}); grid.CanWalk(n.X, n.Y) {
					beside[n] = true
				}
			}
		}
	}
	return sortedTiles(beside)
}

// blockedRoadTiles is the tiles on which something lies, for the roads from north to south
// and for those from west to east.
func blockedRoadTiles(w *World) (northSouth, westEast map[TilePos]bool) {
	northSouth, westEast = map[TilePos]bool{}, map[TilePos]bool{}
	for _, o := range w.VillageObjects {
		if o.RoadBlockage() == "" {
			continue
		}
		into := northSouth
		if roadBlockLooks[o.AssetID].WestEast {
			into = westEast
		}
		for _, p := range lineOf(o).tiles() {
			into[p] = true
		}
	}
	return northSouth, westEast
}

// BehindClosedRoad is what a player reads who wants to walk to a tile on which something lies
// across a road, or to one behind it. "" for any other tile.
func (s *Snapshot) BehindClosedRoad(to TilePos) string {
	var blockages []*VillageObject
	for _, o := range s.VillageObjects {
		if o.RoadBlockage() != "" {
			blockages = append(blockages, o)
		}
	}
	if len(blockages) == 0 {
		return ""
	}
	grid, err := NewWalkGrid(s.Terrain, s.Assets, s.VillageObjects)
	if err != nil {
		return ""
	}
	ends, _ := roadEndsOf(s.Terrain, RoadSigns(s.VillageObjects))
	for _, o := range blockages {
		// What it shuts off: its own tiles, and the small piece of land that it touches.
		shut := map[TilePos]bool{}
		for _, p := range lineOf(o).tiles() {
			shut[p] = true
			for _, d := range cardinalSteps {
				piece, whole := flood([]TilePos{{X: p.X + d.X, Y: p.Y + d.Y}}, mostBehind, func(p TilePos) bool { return grid.CanWalk(p.X, p.Y) })
				if whole {
					maps.Copy(shut, piece)
				}
			}
		}
		if !shut[to] {
			continue
		}
		if i := slices.IndexFunc(ends, func(e *roadEnd) bool { return shut[e.tiles[0]] }); i >= 0 {
			return s.roadWords(ends[i].signs[0])
		}
	}
	return ""
}

// RoadCannotClose tells the owner why nothing will lie on the road of a sign while it is
// closed, or "". The sign itself works all the same.
func (s *Snapshot) RoadCannotClose(sign *VillageObject) string {
	if !s.Terrain.Whole() {
		return ""
	}
	ends, far := roadEndsOf(s.Terrain, RoadSigns(s.VillageObjects))
	if slices.Contains(far, sign) {
		return fmt.Sprintf("This road cannot be closed off: no road leaves the map within %d tiles of this sign.", noteAtEdge)
	}
	i := slices.IndexFunc(ends, func(e *roadEnd) bool { return slices.Contains(e.signs, sign) })
	ground, err := newRoadGround(s.Terrain, s.Assets, s.VillageObjects, s.Structures)
	if err != nil || i < 0 {
		return ""
	}
	end, open := ends[i], map[TilePos]bool{}
	for _, e := range ends {
		if e != end && !e.shut(s.KnownVillages) {
			for _, p := range e.tiles {
				open[p] = true
			}
		}
	}
	if reached, whole := flood(end.tiles, mostBehind, func(p TilePos) bool { return ground.grid.CanWalk(p.X, p.Y) }); whole && len(reached) <= mostBehind {
		return "" // it is closed off as it is
	}
	if _, _, ok := ground.place(end, open); ok {
		return ""
	}
	if _, _, ok := ground.place(end, nil); ok {
		return "This road cannot be closed off now: the only narrow place on it is also the way to another road, which is open."
	}
	return fmt.Sprintf("This road cannot be closed off: people could walk around whatever lies on it, or would be shut off from something. "+
		"Between the sign and the edge of the map it needs a place at most %d tiles wide, over %d tiles of its length, with thick woods, water or fences on both sides.",
		widestBlockage, 2*blockageReach+1)
}
