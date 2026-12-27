package villagegen

import (
	"container/heap"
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

// roadmaker finds the cheapest way for a new road.
type roadmaker struct {
	b     *builder
	hills [][]float64
}

func (b *builder) layRoads() error {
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
	if err := r.highways(); err != nil {
		return err
	}
	return r.lanes()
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

// cost is what one more tile of road costs, and false where none can go.
func (r *roadmaker) cost(t sim.TilePos) (float64, bool) {
	b := r.b
	if !inMap(t) || b.solid[cell(t)] || isWater(b.land[cell(t)]) {
		return 0, false
	}
	if b.road[cell(t)] {
		return costRoad, true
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
	return c, true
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

var eightWays = [8]sim.TileOffset{
	{DX: 1}, {DX: -1}, {DY: 1}, {DY: -1},
	{DX: 1, DY: 1}, {DX: 1, DY: -1}, {DX: -1, DY: 1}, {DX: -1, DY: -1},
}

type step struct {
	at   sim.TilePos
	cost float64
}

type frontier []step

func (f frontier) Len() int { return len(f) }
func (f frontier) Less(i, j int) bool {
	if f[i].cost != f[j].cost {
		return f[i].cost < f[j].cost
	}
	return cell(f[i].at) < cell(f[j].at)
}
func (f frontier) Swap(i, j int) { f[i], f[j] = f[j], f[i] }
func (f *frontier) Push(x any)   { *f = append(*f, x.(step)) }
func (f *frontier) Pop() any {
	old := *f
	last := old[len(old)-1]
	*f = old[:len(old)-1]
	return last
}

// find is the cheapest road from a tile to the nearest goal, or nil.
func (r *roadmaker) find(from sim.TilePos, goal func(sim.TilePos) bool) ([]sim.TilePos, float64) {
	if _, ok := r.cost(from); !ok {
		return nil, 0
	}
	cost := make([]float64, mapW*mapH)
	came := make([]int, mapW*mapH)
	for i := range cost {
		cost[i], came[i] = math.Inf(1), -1
	}
	cost[cell(from)] = 0
	open := &frontier{{from, 0}}
	for open.Len() > 0 {
		s := heap.Pop(open).(step)
		if s.cost > cost[cell(s.at)] {
			continue
		}
		if goal(s.at) {
			var path []sim.TilePos
			for i := cell(s.at); i >= 0; i = came[i] {
				path = append(path, sim.TilePos{X: i % mapW, Y: i / mapW})
			}
			slices.Reverse(path)
			return path, s.cost
		}
		to := func(n sim.TilePos, times, extra float64) {
			c, ok := r.cost(n)
			if !ok {
				return
			}
			if c = s.cost + c*times + extra; c < cost[cell(n)] {
				cost[cell(n)], came[cell(n)] = c, cell(s.at)
				heap.Push(open, step{n, c})
			}
		}
		for i, d := range eightWays {
			n := s.at.Add(d)
			if i < 4 {
				to(n, 1, 0)
				continue
			}
			// Not between two corners.
			_, across := r.cost(sim.TilePos{X: n.X, Y: s.at.Y})
			_, down := r.cost(sim.TilePos{X: s.at.X, Y: n.Y})
			if across && down {
				to(n, math.Sqrt2, 0)
			}
		}
		for _, c := range r.b.sites[s.at] {
			extra := costBridge
			if r.b.bridges[c.bridge] {
				extra = 0
			}
			to(c.far, 1, extra+math.Abs(float64(c.far.X-s.at.X)))
		}
	}
	return nil, 0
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
