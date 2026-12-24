package villagegen

import (
	"math"
	"math/rand/v2"
	"slices"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The thick woods round the village (LLM-1564), so that nobody sees that the map is
// a rectangle. Nobody can walk in them, and only roads and water lead through.

const (
	// The woods are woodsLeast tiles deep, and up to the sum of the other three more.
	// Those are smooth noise, a value every wavesSize, ripplesSize and grainSize tiles.
	woodsLeast   = 2.0
	woodsWaves   = 10.0
	woodsRipples = 4.0
	woodsGrain   = 3.5
	wavesSize    = 17
	ripplesSize  = 7
	grainSize    = 3
	// The corners of the land are rounded to this radius.
	cornerRadius = 30.0

	// Open ground left at the water and round whatever stands there. verge has it for a road.
	clearOfWater = 1
	clearOfThing = 4

	// Open land cut off by the woods, with no road and nothing on it, becomes woods too
	// when it is smaller than this many tiles and no further than pocketReach from the edge.
	pocketSize  = 600
	pocketReach = 30
)

// fromEdge is how many tiles lie between t and the edge of the map.
func fromEdge(t sim.TilePos) int { return min(t.X, t.Y, mapW-1-t.X, mapH-1-t.Y) }

// verge is the open ground beside a road, in tiles. The woods close in on a road that
// leaves the map, until their crowns meet over it. The road itself stays open:
// travelers come and go there.
func verge(edge int) int {
	switch {
	case edge >= 10:
		return 2
	case edge >= 6:
		return 1
	}
	return 0
}

// smoothNoise is a value from 0 to 1 for each tile, smooth between points size apart.
func smoothNoise(rng *rand.Rand, size int) func(t sim.TilePos) float64 {
	points := make([][]float64, mapH/size+2)
	for y := range points {
		points[y] = make([]float64, mapW/size+2)
		for x := range points[y] {
			points[y][x] = rng.Float64()
		}
	}
	return func(t sim.TilePos) float64 {
		i, j := t.X/size, t.Y/size
		fx, fy := float64(t.X%size)/float64(size), float64(t.Y%size)/float64(size)
		fx, fy = fx*fx*(3-2*fx), fy*fy*(3-2*fy)
		top := points[j][i]*(1-fx) + points[j][i+1]*fx
		low := points[j+1][i]*(1-fx) + points[j+1][i+1]*fx
		return top*(1-fy) + low*fy
	}
}

// edgeBand marks every tile near enough to the edge of the map for woods, whatever is on it.
func edgeBand(seed uint64) []bool {
	rng := rand.New(rand.NewPCG(seed, 1564))
	waves, ripples, grain := smoothNoise(rng, wavesSize), smoothNoise(rng, ripplesSize), smoothNoise(rng, grainSize)
	band := make([]bool, mapW*mapH)
	for i := range band {
		t := sim.TilePos{X: i % mapW, Y: i / mapW}
		ex, ey := float64(min(t.X, mapW-1-t.X)), float64(min(t.Y, mapH-1-t.Y))
		edge := min(ex, ey)
		if ex < cornerRadius && ey < cornerRadius {
			edge = cornerRadius - math.Hypot(cornerRadius-ex, cornerRadius-ey)
		}
		band[i] = edge < woodsLeast+woodsWaves*waves(t)+woodsRipples*ripples(t)+woodsGrain*grain(t)
	}
	return band
}

// growWoods plants the woods on the finished layout. verify then sees to it that they
// cut nothing off.
func (b *builder) growWoods(l *Layout) {
	things := make([]bool, mapW*mapH)
	thing := func(id sim.VillageObjectID, at sim.TilePos) {
		a := b.asset(id)
		if a.Category == catWater {
			return // fish and reeds
		}
		footprint(a, at).grow(clearOfThing).each(func(t sim.TilePos) {
			if inMap(t) {
				things[cell(t)] = true
			}
		})
	}
	for id, pos := range l.Objects {
		thing(id, pos.Tile())
	}
	for _, y := range b.plan.yards {
		y.rect().grow(clearOfThing).each(func(t sim.TilePos) { things[cell(t)] = true })
	}
	for _, pos := range l.NewBridges {
		thing(l.BridgeLike, pos.Tile())
	}

	closed := slices.Clone(things)
	for i, v := range b.land {
		road := isRoad(v)
		if !road && !isWater(v) {
			continue
		}
		at := sim.TilePos{X: i % mapW, Y: i / mapW}
		rect{at.X, at.Y, at.X, at.Y}.grow(max(verge(mapW), clearOfWater)).each(func(t sim.TilePos) {
			if !inMap(t) {
				return
			}
			clear := clearOfWater
			if road {
				clear = verge(fromEdge(t))
			}
			if at.Chebyshev(t) <= clear {
				closed[cell(t)] = true
			}
		})
	}
	for i, in := range edgeBand(b.seed + uint64(b.attempt)) {
		if in && !closed[i] {
			b.land[i] = sim.TerrainThickWoods
		}
	}
	b.fillPockets(things, closed)
}

// fillPockets turns the small bits of land that the woods cut off into woods.
func (b *builder) fillPockets(things, closed []bool) {
	seen := make([]bool, mapW*mapH)
	for i := range seen {
		seen[i] = b.land[i] == sim.TerrainThickWoods || isWater(b.land[i])
	}
	for i := range seen {
		if seen[i] {
			continue
		}
		seen[i] = true
		part, inUse, edge := []int{i}, false, mapW
		for n := 0; n < len(part); n++ {
			t := sim.TilePos{X: part[n] % mapW, Y: part[n] / mapW}
			inUse = inUse || things[part[n]] || isRoad(b.land[part[n]])
			edge = min(edge, fromEdge(t))
			for _, d := range fourWays {
				if next := t.Add(d); inMap(next) && !seen[cell(next)] {
					seen[cell(next)] = true
					part = append(part, cell(next))
				}
			}
		}
		if inUse || len(part) >= pocketSize || edge > pocketReach {
			continue
		}
		for _, p := range part {
			if !closed[p] {
				b.land[p] = sim.TerrainThickWoods
			}
		}
	}
}
