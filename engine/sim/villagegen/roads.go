package villagegen

import (
	"fmt"
	"math"
	"slices"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	highwayWidth = 3
	laneWidth    = 2

	// What a tile costs a new road. A road that is there already is cheap, so
	// that roads run together and part late, as trodden ones do. The hills raise
	// the cost of open ground in some places, and that is what bends a road.
	costRoad   = 1.0
	costGround = 2.0
	costHills  = 7.0
	costShore  = 4.0 // near water
	costWall   = 3.0 // against a building or a field
	costBridge = 45.0

	hillSize = 11 // tiles from one hill to the next
)

// noWay is the price of a tile that no road can go over. It is infinite, so no sum with
// it in it is ever the cheapest.
var noWay = math.Inf(1)

// roadmaker finds the cheapest way for a new road.
//
// One village takes some sixty searches, and most of them look at most of the map. So
// what a tile costs is worked out once, into prices, and the memory of a search is used
// again by the next one. That is most of the time it takes to lay a village out.
type roadmaker struct {
	b     *builder
	hills [][]float64

	// prices has the cost of each tile, noWay where none can go. Only a new road
	// changes it, and pave keeps it up to date.
	prices []float64

	// The memory of find: what the way to each tile costs, the tile it comes from,
	// and the tiles to look at next.
	reached []float64
	came    []int
	open    frontier
}

func (b *builder) layRoads() error {
	r := b.newRoadmaker()
	if err := r.highways(); err != nil {
		return err
	}
	return r.lanes()
}

// newRoadmaker draws the hills, paves the square and looks at the ground.
func (b *builder) newRoadmaker() *roadmaker {
	r := &roadmaker{b: b}
	for y := 0; y < mapH/hillSize+2; y++ {
		row := make([]float64, mapW/hillSize+2)
		for x := range row {
			row[x] = b.rng.Float64()
		}
		r.hills = append(r.hills, row)
	}
	middle := rect{b.square.X, b.square.Y, b.square.X, b.square.Y}.grow(squareGround)
	middle.each(func(t sim.TilePos) {
		if dist(b.square, t) < squareRadius {
			b.land[cell(t)] = sim.TerrainCobblestone
			b.road[cell(t)] = true
		}
	})
	r.survey()
	return r
}

// highways run from the square to the edges of the map, where travelers come in.
func (r *roadmaker) highways() error {
	b := r.b
	type way struct {
		path []sim.TilePos
		cost float64
		goal func(sim.TilePos) bool
	}
	var ways []way
	for edge := 0; edge < 4; edge++ {
		length := mapW
		if edge >= 2 {
			length = mapH
		}
		aim := length/5 + b.rng.IntN(length*3/5)
		goal := func(t sim.TilePos) bool {
			along, atEdge := t.X, false
			switch edge {
			case 0:
				atEdge = t.Y == 0
			case 1:
				atEdge = t.Y == mapH-1
			case 2:
				along, atEdge = t.Y, t.X == 0
			case 3:
				along, atEdge = t.Y, t.X == mapW-1
			}
			return atEdge && max(along-aim, aim-along) <= length/5
		}
		if path, cost := r.find(b.square, goal); path != nil {
			ways = append(ways, way{path, cost, goal})
		}
	}
	if len(ways) < 2 {
		return fmt.Errorf("%w: roads reach %d edges of the map", errLayout, len(ways))
	}
	slices.SortStableFunc(ways, func(x, y way) int {
		if x.cost < y.cost {
			return -1
		}
		if x.cost > y.cost {
			return 1
		}
		return 0
	})
	for i, w := range ways[:min(3, len(ways))] {
		if i > 0 {
			// The first road is there now, and the next may share it.
			w.path, _ = r.find(b.square, w.goal)
		}
		r.lay(w.path, highwayWidth)
	}
	return nil
}

// lanes join each building, field and yard to the nearest road, the nearest first.
func (r *roadmaker) lanes() error {
	b := r.b
	type stop struct {
		name string
		from []sim.TilePos
	}
	var stops []stop
	for _, id := range b.ids {
		at, ok := b.at[id]
		if !ok {
			continue
		}
		a := b.asset(id)
		dx, dy := sim.EffectiveLoiterOffset(b.m.Objects[id], a)
		stops = append(stops, stop{a.Name, []sim.TilePos{at.Add(sim.TileOffset{DX: dx, DY: dy})}})
	}
	for _, f := range b.plan.fields {
		stops = append(stops, stop{"a field", b.fieldGates(f)})
	}
	for _, y := range b.plan.yards {
		if y.gate != "" {
			stops = append(stops, stop{"the yard of " + y.kind.category, []sim.TilePos{b.yardGate(y)}})
		}
	}
	slices.SortStableFunc(stops, func(x, y stop) int {
		return int(16*dist(b.square, x.from[0])) - int(16*dist(b.square, y.from[0]))
	})
	onRoad := func(t sim.TilePos) bool { return b.road[cell(t)] }
	for _, s := range stops {
		var best []sim.TilePos
		least := math.Inf(1)
		for _, from := range s.from {
			if path, cost := r.find(from, onRoad); path != nil && cost < least {
				best, least = path, cost
			}
		}
		if best == nil {
			return fmt.Errorf("%w: no road to %s", errLayout, s.name)
		}
		r.lay(best, laneWidth)
	}
	return nil
}

// fieldGates are the tiles a lane may come to a field by: its gates, or the
// middle of each side when it has none.
func (b *builder) fieldGates(f *field) []sim.TilePos {
	r := f.rect()
	var gates []sim.TilePos
	for _, id := range f.objects {
		if !f.pen || b.asset(id).IsObstacle {
			continue
		}
		t := f.move(b.old[id])
		// Just outside the side the gate is in.
		switch {
		case t.Y == r.y0:
			gates = append(gates, sim.TilePos{X: t.X, Y: r.y0 - 1})
		case t.Y == r.y1:
			gates = append(gates, sim.TilePos{X: t.X, Y: r.y1 + 1})
		case t.X == r.x0:
			gates = append(gates, sim.TilePos{X: r.x0 - 1, Y: t.Y})
		case t.X == r.x1:
			gates = append(gates, sim.TilePos{X: r.x1 + 1, Y: t.Y})
		}
	}
	if len(gates) > 0 {
		return gates
	}
	c := r.center()
	return []sim.TilePos{{X: c.X, Y: r.y1 + 1}, {X: c.X, Y: r.y0 - 1}, {X: r.x0 - 1, Y: c.Y}, {X: r.x1 + 1, Y: c.Y}}
}

// survey works out the price of every tile, before the first search.
func (r *roadmaker) survey() {
	r.prices = make([]float64, mapW*mapH)
	r.reached = make([]float64, mapW*mapH)
	r.came = make([]int, mapW*mapH)
	for i := range r.prices {
		r.prices[i] = r.cost(sim.TilePos{X: i % mapW, Y: i / mapW})
	}
}

// price is the cost of t from the survey, noWay off the map.
func (r *roadmaker) price(t sim.TilePos) float64 {
	if !inMap(t) {
		return noWay
	}
	return r.prices[cell(t)]
}

// cost is what one more tile of road costs, and noWay where none can go.
func (r *roadmaker) cost(t sim.TilePos) float64 {
	b := r.b
	if b.solid[cell(t)] || isWater(b.land[cell(t)]) {
		return noWay
	}
	if b.road[cell(t)] {
		return costRoad
	}
	c := costGround + costHills*r.hill(t)
	if b.shore[cell(t)] <= 2 {
		c += costShore
	}
	for _, d := range fourWays {
		if n := t.Add(d); inMap(n) && b.solid[cell(n)] {
			c += costWall
		}
	}
	return c
}

// hill is the height of the ground at t, 0 to 1, smooth between the hills.
func (r *roadmaker) hill(t sim.TilePos) float64 {
	x, y := float64(t.X)/hillSize, float64(t.Y)/hillSize
	i, j := int(x), int(y)
	fx, fy := x-float64(i), y-float64(j)
	top := r.hills[j][i]*(1-fx) + r.hills[j][i+1]*fx
	low := r.hills[j+1][i]*(1-fx) + r.hills[j+1][i+1]*fx
	return top*(1-fy) + low*fy
}

// slantWays are the slanting steps of a road, each with the two of fourWays that it goes
// between.
var slantWays = [4]struct {
	sim.TileOffset
	across, down int
}{
	{sim.TileOffset{DX: 1, DY: 1}, 0, 2},
	{sim.TileOffset{DX: 1, DY: -1}, 0, 3},
	{sim.TileOffset{DX: -1, DY: 1}, 1, 2},
	{sim.TileOffset{DX: -1, DY: -1}, 1, 3},
}

type step struct {
	at   int // the tile, as cell counts them
	cost float64
}

// before puts the cheapest step first. Two steps never compare equal: the same tile is
// only put in again at a lower cost. So the order does not depend on how the heap works.
func (s step) before(o step) bool {
	if s.cost != o.cost {
		return s.cost < o.cost
	}
	return s.at < o.at
}

// frontier is a binary heap of steps, the first one at the front. container/heap does
// the same, but it takes its items as interface values, and Go allocates memory for each
// one of those. A village takes millions of steps.
type frontier []step

func (f *frontier) push(s step) {
	h := append(*f, s)
	i := len(h) - 1
	for i > 0 {
		up := (i - 1) / 2
		if !s.before(h[up]) {
			break
		}
		h[i] = h[up]
		i = up
	}
	h[i] = s
	*f = h
}

func (f *frontier) pop() step {
	h := *f
	first, s := h[0], h[len(h)-1]
	h = h[:len(h)-1]
	*f = h
	if len(h) == 0 {
		return first
	}
	// The last step goes to the front, and down past each one that comes before it.
	i := 0
	for {
		down := 2*i + 1
		if down >= len(h) {
			break
		}
		if down+1 < len(h) && h[down+1].before(h[down]) {
			down++
		}
		if !h[down].before(s) {
			break
		}
		h[i] = h[down]
		i = down
	}
	h[i] = s
	return first
}

// find is the cheapest road from a tile to the nearest goal, or nil.
func (r *roadmaker) find(from sim.TilePos, goal func(sim.TilePos) bool) ([]sim.TilePos, float64) {
	if r.price(from) == noWay {
		return nil, 0
	}
	for i := range r.reached {
		r.reached[i], r.came[i] = noWay, -1
	}
	r.reached[cell(from)] = 0
	r.open = append(r.open[:0], step{cell(from), 0})
	for len(r.open) > 0 {
		s := r.open.pop()
		if s.cost > r.reached[s.at] {
			continue
		}
		at := sim.TilePos{X: s.at % mapW, Y: s.at / mapW}
		if goal(at) {
			var path []sim.TilePos
			for i := s.at; i >= 0; i = r.came[i] {
				path = append(path, sim.TilePos{X: i % mapW, Y: i / mapW})
			}
			slices.Reverse(path)
			return path, s.cost
		}
		// The four straight ways first: the slanting ones need their prices.
		var straight [4]float64
		for i, d := range fourWays {
			n := at.Add(d)
			straight[i] = r.price(n)
			r.reach(s, n, s.cost+straight[i])
		}
		for _, d := range slantWays {
			// Not between two corners.
			if straight[d.across] == noWay || straight[d.down] == noWay {
				continue
			}
			n := at.Add(d.TileOffset)
			r.reach(s, n, s.cost+r.price(n)*math.Sqrt2)
		}
		for _, c := range r.b.sites[at] {
			extra := costBridge
			if r.b.bridges[c.bridge] {
				extra = 0
			}
			r.reach(s, c.far, s.cost+r.price(c.far)+(extra+math.Abs(float64(c.far.X-at.X))))
		}
	}
	return nil, 0
}

// reach notes that there is a way to n over s that costs c, if it is the cheapest yet.
// Off the map c is noWay, and that is never cheaper.
func (r *roadmaker) reach(s step, n sim.TilePos, c float64) {
	if c == noWay || c >= r.reached[cell(n)] {
		return
	}
	r.reached[cell(n)], r.came[cell(n)] = c, s.at
	r.open.push(step{cell(n), c})
}

// lay puts a road down along a path, its sides a little ragged, and a bridge
// where the path crosses water.
func (r *roadmaker) lay(path []sim.TilePos, width int) {
	b := r.b
	pave := func(t sim.TilePos) bool {
		if !inMap(t) || b.solid[cell(t)] || isWater(b.land[cell(t)]) {
			return false
		}
		if b.land[cell(t)] != sim.TerrainCobblestone {
			b.land[cell(t)] = sim.TerrainDirt
		}
		b.road[cell(t)] = true
		r.prices[cell(t)] = costRoad
		return true
	}
	lo, hi := -((width - 1) / 2), width/2
	for i, t := range path {
		if i > 0 && t.Chebyshev(path[i-1]) > 1 {
			for _, c := range b.sites[path[i-1]] {
				if c.far != t {
					continue
				}
				b.bridges[c.bridge] = true
				// The road runs on under the deck's ends, or it would be drawn to start
				// half a tile behind the planks.
				deck := footprint(b.asset(b.plan.bridges[0]), c.bridge)
				rect{deck.x0, max(deck.y0, t.Y+lo), deck.x1, min(deck.y1, t.Y+hi)}.each(func(n sim.TilePos) { pave(n) })
			}
		}
		rect{t.X + lo, t.Y + lo, t.X + hi, t.Y + hi}.each(func(n sim.TilePos) {
			if pave(n) && b.rng.IntN(12) == 0 {
				pave(n.Add(fourWays[b.rng.IntN(4)]))
			}
		})
	}
}
