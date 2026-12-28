package villagegen

import (
	"slices"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

func isWater(b byte) bool { return b == sim.TerrainShallowWater || b == sim.TerrainDeepWater }

func isRoad(b byte) bool { return b == sim.TerrainDirt || b == sim.TerrainCobblestone }

// isYardGround reports ground that was made for a yard (yards.go).
func isYardGround(b byte) bool { return b == sim.TerrainRoughGrass || b == sim.TerrainCleared }

// prepareLand takes the roads, the field soil, the ground of the yards and the woods
// round the village up and mirrors what is left.
func (b *builder) prepareLand() {
	src := slices.Clone(b.m.Terrain.Data)
	for i, v := range src {
		if v == sim.TerrainThickWoods {
			src[i] = sim.TerrainDarkGrass
		}
	}
	bare := make([]byte, len(src))
	for y := north; y <= south; y++ {
		for x := west; x <= east; x++ {
			t := sim.TilePos{X: x, Y: y}
			v := src[cell(t)]
			if isRoad(v) || isYardGround(v) {
				v = b.grassNear(src, t)
			}
			bare[cell(b.flip(t))] = v
		}
	}
	b.land = bare
	b.shore = stepsFrom(func(i int) bool { return isWater(bare[i]) })
}

// grassNear picks the grass of some tile nearby, so that a road that is gone
// leaves the same mix of light and dark as the ground beside it.
func (b *builder) grassNear(src []byte, t sim.TilePos) byte {
	for r := 3; r < mapW; r += 2 {
		for try := 0; try < 8; try++ {
			n := sim.TilePos{X: t.X + b.rng.IntN(2*r+1) - r, Y: t.Y + b.rng.IntN(2*r+1) - r}
			if !inMap(n) {
				continue
			}
			if v := src[cell(n)]; v == sim.TerrainLightGrass || v == sim.TerrainDarkGrass {
				return v
			}
		}
	}
	return sim.TerrainLightGrass
}

var fourWays = [4]sim.TileOffset{{DX: 1}, {DX: -1}, {DY: 1}, {DY: -1}}

// stepsFrom is each tile's distance in steps to the nearest tile that is a
// source. A map with no source is far from it everywhere.
func stepsFrom(source func(i int) bool) []int {
	steps := make([]int, mapW*mapH)
	var queue []sim.TilePos
	for i := range steps {
		steps[i] = mapW + mapH
		if source(i) {
			steps[i] = 0
			queue = append(queue, tileAt(i))
		}
	}
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		for _, d := range fourWays {
			n := t.Add(d)
			if inMap(n) && steps[cell(n)] > steps[cell(t)]+1 {
				steps[cell(n)] = steps[cell(t)] + 1
				queue = append(queue, n)
			}
		}
	}
	return steps
}

// crossing is a place where a bridge fits: from the near bank to the far one.
type crossing struct {
	far    sim.TilePos
	bridge sim.TilePos // the bridge's anchor
}

// findCrossings lists every place the bridge fits, by bank: water under the
// deck and dry ground at both ends, on each row the deck covers. The ground must be
// drawn dry there too, half a tile right of and below the stored tiles. So the deck must
// reach one tile over the east bank, and the row above it must be dry at its ends.
func (b *builder) findCrossings() {
	b.sites = map[sim.TilePos][]crossing{}
	if len(b.plan.bridges) == 0 {
		return
	}
	a := b.asset(b.plan.bridges[0])
	for y := north + a.FootprintTop + 1; y < south-a.FootprintBottom; y++ {
		for x := west + a.FootprintLeft + 2; x < east-a.FootprintRight-1; x++ {
			t := sim.TilePos{X: x, Y: y}
			deck := footprint(a, t)
			// The deck's middle is over water, so that one stretch of river
			// does not offer a bridge that only touches its bank.
			if !isWater(b.land[cell(t)]) {
				continue
			}
			fits := true
			wet := func(x, y int) bool { return isWater(b.land[cell(sim.TilePos{X: x, Y: y})]) }
			for row := deck.y0; row <= deck.y1; row++ {
				if wet(deck.x0-1, row) || wet(deck.x1+1, row) {
					fits = false
				}
			}
			for row := deck.y0 - 1; row <= deck.y1; row++ {
				if wet(deck.x0-1, row) || wet(deck.x1, row) {
					fits = false
				}
			}
			if !fits {
				continue
			}
			left, right := sim.TilePos{X: deck.x0 - 1, Y: y}, sim.TilePos{X: deck.x1 + 1, Y: y}
			b.sites[left] = append(b.sites[left], crossing{far: right, bridge: t})
			b.sites[right] = append(b.sites[right], crossing{far: left, bridge: t})
		}
	}
}

// reachFrom marks the land that a road from t can come to.
func (b *builder) reachFrom(t sim.TilePos) []bool {
	seen := make([]bool, mapW*mapH)
	seen[cell(t)] = true
	queue := []sim.TilePos{t}
	visit := func(n sim.TilePos) {
		if inMap(n) && !seen[cell(n)] && !isWater(b.land[cell(n)]) {
			seen[cell(n)] = true
			queue = append(queue, n)
		}
	}
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		for _, d := range fourWays {
			visit(t.Add(d))
		}
		for _, c := range b.sites[t] {
			visit(c.far)
		}
	}
	return seen
}
