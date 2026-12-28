package sim

import (
	"container/heap"
	"math"
	"slices"
	"sort"
)

// cart_way.go — LLM-1578, LLM-1582. How a cart finds its way.
//
// A villager's path (pathfind.go) is one tile wide, turns as often as the road
// steps, and goes over bushes and crops, which are no obstacles. A team with a
// cart behind it is up to two tiles wide and five long, and it swings wide in a
// turn. So a cart has a search of its own:
//
//   - It moves a BLOCK of 2x2 tiles, named by its north-west tile. The team walks
//     along the block's middle.
//   - Small standing things block it (cartMinds).
//   - Room beside the way is worth a detour, and so is a way without turns.
//   - The way found is driven once in the head (cartTouches) with the client's own
//     rules. Where the team or the cart would go over something, the search is done
//     again with that place made dear.
//
// All of it is a pure function of the ground, so a test can drive a whole village.
// It runs on the world goroutine, once when the driver sets out and again only when
// something new is in the way.

const (
	// Half of the middle part of a blocked tile that must stay clear. The rim of a
	// tile may be brushed: no crate fills one.
	cartTouchHalf = 10.0
	// px between two places at which the drive in the head looks.
	cartDriveStep = 4.0
)

// Costs of the search, in twentieths of a tile of road.
const (
	cartRoadCost = 20
	cartRoomCost = 24  // for each blocked tile right beside the block
	cartTurnCost = 60  // for a turn
	cartLaneCost = 80  // for each blocked tile where the driver walks, on the left of the team
	cartShyCost  = 120 // for each tile nearer than cartShyReach to a place it touched
	cartShyReach = 4.0
	// Where to stand near a door: how much a tile of carrying costs, and a tile of
	// the block that is off the road.
	cartCarryCost   = 400
	cartOffRoadCost = 20
)

const (
	cartWayTries  = 6  // searches before it takes the best way it has found
	cartStopReach = 14 // tiles a man carries, at most, from the cart to the place it calls at
)

// cartHeading is a way the team can face: an index into cartStep, or cartAnyway.
type cartHeading int

const cartAnyway cartHeading = -1

// cartStep is one tile on in each heading, in the order of cartFacings.
var cartStep = [4]GridPoint{{X: 1}, {Y: 1}, {X: -1}, {Y: -1}}

// cartGround is the village as a cart sees it.
type cartGround struct {
	Area            // the village's land; the lists below have one entry for each tile, in the order of Area.Index
	blocked []bool  // it may not go here
	cost    []uint8 // the walk grid's cost, at most grass's
	road    []bool
	// carts is those of the blocked tiles that a standing cart is on. The best way may
	// brush a bush where there is no clear one, and never another cart.
	carts map[GridPoint]bool
	// full: nothing is free, and there are no lists (cartFullGround).
	full bool
}

// cartFullGround is land on which nothing is free, to ask which tiles something is over.
func cartFullGround(land Area) *cartGround { return &cartGround{Area: land, full: true} }

// cartMinds reports whether the cart goes round an asset that people walk through:
// everything that stands up, such as a bush. What is an obstacle to everybody, such as a
// crate (LLM-1579), is on the walk grid already. It names what does NOT block, so that a
// new thing which nobody has made solid yet blocks the cart. Plants on the ground and things in the water it does
// not mind, a bridge is its road, and a fence that is no obstacle is a gate.
func cartMinds(a *Asset) bool {
	if a == nil || a.IsObstacle || a.IsPassage {
		return false // an obstacle blocks everybody, on the walk grid already
	}
	switch a.Category {
	case "nature", "water-features", "fence":
		return false
	}
	return true
}

// newCartGround reads the ground for a cart. The other carts that stand somewhere are
// in it. avoid is tiles that are taken just now, by people standing about and by carts
// that come by.
//
// MUST be called from inside a Command.Fn.
func newCartGround(w *World, cart CartID, avoid []Position) (*cartGround, error) {
	grid, err := buildWalkGrid(w)
	if err != nil {
		return nil, err
	}
	g := &cartGround{Area: grid.Area, blocked: make([]bool, grid.Size()), cost: make([]uint8, grid.Size()), road: make([]bool, grid.Size())}
	for i, c := range grid.cost {
		g.blocked[i] = c == 0
		g.road[i] = c == 1
		// The dear ring round a building is for people. The cart has cartRoomCost.
		g.cost[i] = min(c, 3)
	}
	for _, obj := range w.VillageObjects {
		if obj == nil || obj.AttachedTo != "" {
			continue
		}
		a := w.Assets[obj.AssetID]
		if !cartMinds(a) {
			continue
		}
		at := obj.Pos.Tile()
		for y := at.Y - a.FootprintTop; y <= at.Y+a.FootprintBottom; y++ {
			for x := at.X - a.FootprintLeft; x <= at.X+a.FootprintRight; x++ {
				g.block(x, y)
			}
		}
	}
	goOn := map[CartID]bool{}
	for _, a := range w.Actors {
		if id := cartToGoOnWith(a); id != "" {
			goOn[id] = true
		}
	}
	for id, c := range w.Environment.Carts {
		if id != cart && c.Driver == "" && !goOn[id] {
			for tile := range cartStandsOn(w, c) {
				g.block(tile.X, tile.Y)
				if g.carts == nil {
					g.carts = map[GridPoint]bool{}
				}
				g.carts[tile] = true
			}
		}
	}
	for _, p := range avoid {
		g.block(p.X, p.Y)
	}
	return g, nil
}

// cartFolkGround is land with nothing in the way but people.
func cartFolkGround(land Area, standing []Position) *cartGround {
	g := &cartGround{Area: land, blocked: make([]bool, land.Size())}
	for _, p := range standing {
		g.block(p.X, p.Y)
	}
	return g
}

func (g *cartGround) block(x, y int) {
	if g.Has(x, y) {
		g.blocked[g.Index(x, y)] = true
	}
}

func (g *cartGround) isBlocked(x, y int) bool {
	return !g.Has(x, y) || g.full || g.blocked[g.Index(x, y)]
}

// cartBlockTiles are the four tiles of the block at p.
func cartBlockTiles(p GridPoint) [4]GridPoint {
	return [4]GridPoint{p, {X: p.X + 1, Y: p.Y}, {X: p.X, Y: p.Y + 1}, {X: p.X + 1, Y: p.Y + 1}}
}

// fits reports whether the block at p is free.
func (g *cartGround) fits(p GridPoint) bool {
	for _, t := range cartBlockTiles(p) {
		if g.isBlocked(t.X, t.Y) {
			return false
		}
	}
	return true
}

// blockCost is the cost of moving onto the block at p, or -1 when it does not fit.
func (g *cartGround) blockCost(p GridPoint, shy []GridPoint) int {
	if !g.fits(p) {
		return -1
	}
	cost := 0
	for _, t := range cartBlockTiles(p) {
		cost += int(g.cost[g.Index(t.X, t.Y)]) * cartRoadCost / 4
	}
	for y := p.Y - 1; y <= p.Y+2; y++ {
		for x := p.X - 1; x <= p.X+2; x++ {
			if g.isBlocked(x, y) {
				cost += cartRoomCost
			}
		}
	}
	for _, q := range shy {
		off := math.Max(math.Abs(float64(p.X-q.X)+0.5), math.Abs(float64(p.Y-q.Y)+0.5))
		if off < cartShyReach {
			cost += int(cartShyCost * (cartShyReach - off))
		}
	}
	return cost
}

// search finds the cheapest way from the block at from to any of the goals, each
// with a price for ending there. The first step may be in any direction but straight
// back into its own cart. The result begins with from. nil: there is no way.
//
// A* over (block, heading), because a turn costs.
func (g *cartGround) search(from GridPoint, heading cartHeading, goals map[GridPoint]int, shy []GridPoint) []GridPoint {
	if len(goals) == 0 || !g.holdsBlock(from) {
		return nil
	}
	// The goals lie close together: the nearest side of the box round them is never
	// farther than the way there.
	lo, hi := GridPoint{X: g.X + g.W, Y: g.Y + g.H}, GridPoint{X: g.X - 1, Y: g.Y - 1}
	for p := range goals {
		lo.X, lo.Y = min(lo.X, p.X), min(lo.Y, p.Y)
		hi.X, hi.Y = max(hi.X, p.X), max(hi.Y, p.Y)
	}
	ahead := func(p GridPoint) int {
		return cartRoadCost * (max(lo.X-p.X, 0) + max(p.X-hi.X, 0) + max(lo.Y-p.Y, 0) + max(p.Y-hi.Y, 0))
	}

	const unknown = -2
	price := make([]int, g.Size())
	for i := range price {
		price[i] = unknown
	}
	best := make([]int, g.Size()*4)
	came := make([]int, g.Size()*4) // state before, plus 1; 0 is the start
	key := func(p GridPoint, d cartHeading) int { return g.Index(p.X, p.Y)*4 + int(d) }

	open := &cartQueue{}
	seq := 0
	push := func(p GridPoint, d cartHeading, cost, before int) {
		k := key(p, d)
		if best[k] != 0 && best[k] <= cost {
			return
		}
		best[k], came[k] = cost, before
		seq++
		heap.Push(open, cartQueued{state: k, cost: cost, rank: cost + ahead(p), seq: seq})
	}
	step := func(p GridPoint, d cartHeading, cost, before int) {
		for e := cartHeading(0); e < 4; e++ {
			if d != cartAnyway && e == (d+2)%4 {
				continue
			}
			n := GridPoint{X: p.X + cartStep[e].X, Y: p.Y + cartStep[e].Y}
			if !g.holdsBlock(n) {
				continue
			}
			i := g.Index(n.X, n.Y)
			if price[i] == unknown {
				price[i] = g.blockCost(n, shy)
			}
			if price[i] < 0 {
				continue
			}
			c := cost + price[i] + g.laneCost(n, e)
			if d != cartAnyway && e != d {
				c += cartTurnCost
			}
			push(n, e, c, before)
		}
	}

	// Ending where it stands: when no other goal is cheaper than that one's price.
	endHere, canEndHere := goals[from]
	bestEnd, bestState := math.MaxInt, -1
	if canEndHere {
		bestEnd = endHere
	}
	step(from, heading, 0, 0)
	for open.Len() > 0 {
		q := heap.Pop(open).(cartQueued)
		if q.rank >= bestEnd {
			break
		}
		if best[q.state] != q.cost {
			continue // a dearer way to a state done already
		}
		p := g.Tile(q.state / 4)
		if end, ok := goals[p]; ok && q.cost+end < bestEnd {
			bestEnd, bestState = q.cost+end, q.state
		}
		step(p, cartHeading(q.state%4), q.cost, q.state+1)
	}
	if bestState < 0 {
		if canEndHere {
			return []GridPoint{from}
		}
		return nil
	}
	var back []GridPoint
	for k := bestState + 1; k != 0; k = came[k-1] {
		back = append(back, g.Tile((k-1)/4))
	}
	way := make([]GridPoint, 0, len(back)+1)
	way = append(way, from)
	for i := len(back) - 1; i >= 0; i-- {
		way = append(way, back[i])
	}
	return way
}

// cartLane are the two tiles beside the block at p where the driver walks when the
// team goes on heading: on its left, as a drover does.
func cartLane(p GridPoint, heading cartHeading) [2]GridPoint {
	d := cartStep[heading]
	left := GridPoint{X: d.Y, Y: -d.X}
	if left.X != 0 {
		x := p.X + (1+3*left.X)/2
		return [2]GridPoint{{X: x, Y: p.Y}, {X: x, Y: p.Y + 1}}
	}
	y := p.Y + (1+3*left.Y)/2
	return [2]GridPoint{{X: p.X, Y: y}, {X: p.X + 1, Y: y}}
}

func (g *cartGround) laneCost(p GridPoint, heading cartHeading) int {
	cost := 0
	for _, t := range cartLane(p, heading) {
		if g.isBlocked(t.X, t.Y) {
			cost += cartLaneCost
		}
	}
	return cost
}

// holdsBlock reports whether the whole block at p is on the map.
func (a Area) holdsBlock(p GridPoint) bool {
	return a.Has(p.X, p.Y) && a.Has(p.X+1, p.Y+1)
}

type cartQueued struct{ state, cost, rank, seq int }

// cartQueue is the open list, cheapest first; equal ones in the order they came, so
// that the same village always gives the same way.
type cartQueue []cartQueued

func (q cartQueue) Len() int { return len(q) }
func (q cartQueue) Less(i, j int) bool {
	if q[i].rank != q[j].rank {
		return q[i].rank < q[j].rank
	}
	return q[i].seq < q[j].seq
}
func (q cartQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *cartQueue) Push(x any)   { *q = append(*q, x.(cartQueued)) }
func (q *cartQueue) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]
	return last
}

// stopsNear lists the blocks where the cart can stand to serve someone who stands
// at a tile (a door's step, a woodpile), each with what it costs: the way he
// carries, on foot from there, and standing off the road. Never right at the tile
// itself, so the door stays free.
func (g *cartGround) stopsNear(grid *WalkGrid, at GridPoint) map[GridPoint]int {
	stops := map[GridPoint]int{}
	far := map[GridPoint]int{at: 0}
	queue := []GridPoint{at}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if g.fits(p) && !cartBlockIsAt(p, at) {
			cost := far[p] * cartCarryCost
			for _, t := range cartBlockTiles(p) {
				if !g.road[g.Index(t.X, t.Y)] {
					cost += cartOffRoadCost
				}
			}
			stops[p] = cost
		}
		if far[p] == cartStopReach {
			continue
		}
		for _, d := range cartStep {
			n := GridPoint{X: p.X + d.X, Y: p.Y + d.Y}
			if _, seen := far[n]; !seen && grid.CanWalk(n.X, n.Y) {
				far[n] = far[p] + 1
				queue = append(queue, n)
			}
		}
	}
	return stops
}

// cartBlockIsAt reports whether the block at p covers a tile or one right beside it.
func cartBlockIsAt(p, tile GridPoint) bool {
	return tile.X >= p.X-1 && tile.X <= p.X+2 && tile.Y >= p.Y-1 && tile.Y <= p.Y+2
}

// cartRig is the team and the cart on the ground, moved as the client moves them: the
// team at the mean of the last px it was led over (cartBuild.rounding), the axle
// pulled behind it. Places are in px of the grid.
type cartRig struct {
	build      *cartBuild
	track      []cartPlace // oldest first, cartDriveStep apart
	pair, axle cartPlace
}

type cartPlace struct{ x, y float64 }

func (a cartPlace) to(b cartPlace) (dx, dy, dist float64) {
	dx, dy = b.x-a.x, b.y-a.y
	return dx, dy, math.Hypot(dx, dy)
}

// cartMiddle is the middle of the block at p, where the pair is led.
func cartMiddle(p GridPoint) cartPlace {
	return cartPlace{x: float64(p.X+1) * TileSize, y: float64(p.Y+1) * TileSize}
}

func newCartRig(build *cartBuild, at GridPoint, heading cartHeading) *cartRig {
	m, d := cartMiddle(at), cartStep[heading]
	r := &cartRig{build: build}
	for back := build.rounding; back >= 0; back -= cartDriveStep {
		r.track = append(r.track, cartPlace{x: m.x - float64(d.X)*back, y: m.y - float64(d.Y)*back})
	}
	r.pair = r.mean()
	r.axle = cartPlace{x: r.pair.x - float64(d.X)*build.reach, y: r.pair.y - float64(d.Y)*build.reach}
	return r
}

func (r *cartRig) mean() cartPlace {
	var m cartPlace
	n := float64(len(r.track) - 1)
	for i := 1; i < len(r.track); i++ {
		m.x += (r.track[i-1].x + r.track[i].x) / 2 / n
		m.y += (r.track[i-1].y + r.track[i].y) / 2 / n
	}
	return m
}

func (r *cartRig) clone() *cartRig {
	cp := *r
	cp.track = append([]cartPlace(nil), r.track...)
	return &cp
}

// step leads it from one block to the next, and adds what it touches on the way to
// each of the grounds' sets.
func (r *cartRig) step(from, to GridPoint, on ...cartTouching) {
	a, b := cartMiddle(from), cartMiddle(to)
	steps := int(TileSize / cartDriveStep)
	for s := 1; s <= steps; s++ {
		t := float64(s) / float64(steps)
		r.lead(cartPlace{x: a.x + (b.x-a.x)*t, y: a.y + (b.y-a.y)*t})
		if s%2 == 0 {
			for _, o := range on {
				r.touches(o.ground, o.into)
			}
		}
	}
}

type cartTouching struct {
	ground *cartGround
	into   map[GridPoint]bool
}

func (r *cartRig) lead(to cartPlace) {
	r.track = append(r.track[1:], to)
	r.pair = r.mean()
	if dx, dy, dist := r.axle.to(r.pair); dist > 0 {
		r.axle = cartPlace{x: r.pair.x - dx/dist*r.build.reach, y: r.pair.y - dy/dist*r.build.reach}
	}
}

// touches adds the blocked tiles that the ground under the team or the cart is over.
func (r *cartRig) touches(g *cartGround, into map[GridPoint]bool) {
	first, last := r.track[0], r.track[len(r.track)-1]
	wx, wy, wd := first.to(last)
	cx, cy, cd := r.axle.to(r.pair)
	g.under(r.pair, wx, wy, wd, r.build.teamHalfLength, r.build.teamHalfWidth, into)
	g.under(r.axle, cx, cy, cd, r.build.cartHalfLength, r.build.cartHalfWidth, into)
}

// under adds the blocked tiles under a box that is turned along (dx, dy).
func (g *cartGround) under(at cartPlace, dx, dy, dist, halfLength, halfWidth float64, into map[GridPoint]bool) {
	if dist == 0 {
		return
	}
	ux, uy := dx/dist, dy/dist
	reach := math.Hypot(halfLength, halfWidth) + TileSize
	for y := int(math.Floor((at.y - reach) / TileSize)); y <= int(math.Floor((at.y+reach)/TileSize)); y++ {
		for x := int(math.Floor((at.x - reach) / TileSize)); x <= int(math.Floor((at.x+reach)/TileSize)); x++ {
			if !g.Has(x, y) || !g.isBlocked(x, y) {
				continue
			}
			mx, my := (float64(x)+0.5)*TileSize-at.x, (float64(y)+0.5)*TileSize-at.y
			for _, ox := range [3]float64{-cartTouchHalf, 0, cartTouchHalf} {
				for _, oy := range [3]float64{-cartTouchHalf, 0, cartTouchHalf} {
					px, py := mx+ox, my+oy
					if math.Abs(px*ux+py*uy) < halfLength && math.Abs(py*ux-px*uy) < halfWidth {
						into[GridPoint{X: x, Y: y}] = true
					}
				}
			}
		}
	}
}

// touchedOn drives a way in the head, from the pose the rig is in, and lists the
// blocked tiles that the team or the cart would go over, in reading order. What they
// are over before the first step does not count: they stand there already.
func (g *cartGround) touchedOn(way []GridPoint, rig *cartRig) []GridPoint {
	rig = rig.clone()
	before, over := map[GridPoint]bool{}, map[GridPoint]bool{}
	rig.touches(g, before)
	for i := 1; i < len(way); i++ {
		rig.step(way[i-1], way[i], cartTouching{g, over})
	}
	var out []GridPoint
	for p := range over {
		if !before[p] {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Y < out[j].Y || out[i].Y == out[j].Y && out[i].X < out[j].X
	})
	return out
}

func cartHeadingOf(a, b GridPoint) cartHeading {
	for h, d := range cartStep {
		if a.X+d.X == b.X && a.Y+d.Y == b.Y {
			return cartHeading(h)
		}
	}
	return cartAnyway
}

// way finds the cart's way to one of the goals, from the pose the rig is in, and
// checks it: searched again round what it would touch, up to cartWayTries times. The
// second result is what the way still touches, nil for a clear one, and never another
// cart. A nil way: there is none.
func (g *cartGround) way(from GridPoint, heading cartHeading, rig *cartRig, goals map[GridPoint]int) ([]GridPoint, []GridPoint) {
	var shy, best, bestTouched []GridPoint
	for range cartWayTries {
		way := g.search(from, heading, goals, shy)
		if way == nil {
			break
		}
		touched := g.touchedOn(way, rig)
		overCart := slices.ContainsFunc(touched, func(p GridPoint) bool { return g.carts[p] })
		if !overCart && (best == nil || len(touched) < len(bestTouched)) {
			best, bestTouched = way, touched
		}
		if len(touched) == 0 {
			break
		}
		shy = append(shy, touched...)
	}
	return best, bestTouched
}

// sortedTiles lists the tiles of a map in reading order.
func sortedTiles[V any](tiles map[GridPoint]V) []GridPoint {
	out := make([]GridPoint, 0, len(tiles))
	for p := range tiles {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Y < out[j].Y || out[i].Y == out[j].Y && out[i].X < out[j].X
	})
	return out
}
