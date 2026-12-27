package villagegen

import (
	"cmp"
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The searches read the prices of the survey, and a new road changes them. So after each
// road that is laid, every price must still be what the tile costs.
func TestPricesFollowTheRoads(t *testing.T) {
	bridges := 0
	for seed := uint64(0); seed < 3; seed++ {
		b := newBuilder(loadVillage(t), seed, 0)
		b.plan = b.makePlan()
		b.prepareLand()
		b.findCrossings()
		if err := b.placeAll(); err != nil {
			t.Fatal(err)
		}
		r := b.newRoadmaker()
		before := slices.Clone(r.prices)
		check := func(when string) {
			t.Helper()
			for i, price := range r.prices {
				at := sim.TilePos{X: i % mapW, Y: i / mapW}
				if want := r.cost(at); price != want {
					t.Fatalf("seed %d, %s: the price of %v is %v, and it costs %v", seed, when, at, price, want)
				}
			}
		}
		check("before the first road")
		for _, id := range b.ids {
			at, ok := b.at[id]
			if !ok {
				continue
			}
			dx, dy := sim.EffectiveLoiterOffset(b.m.Objects[id], b.asset(id))
			path, _ := r.find(at.Add(sim.TileOffset{DX: dx, DY: dy}), func(t sim.TilePos) bool { return b.road[cell(t)] })
			if path == nil {
				t.Fatalf("seed %d: no road to %s", seed, id)
			}
			r.lay(path, laneWidth)
			check("with the road to " + string(id))
		}
		bridges += len(b.bridges)
		if err := errors.Join(r.highways(), r.lanes()); err != nil {
			t.Fatal(err)
		}
		check("with all roads")
		if slices.Equal(before, r.prices) {
			t.Errorf("seed %d: no road changed a price, so this tests nothing", seed)
		}
	}
	if bridges == 0 {
		t.Error("none of the roads laid one by one has a bridge, so that case was not tested")
	}
}

// A slanting step lies between the two straight ones that slantWays names. find looks at
// the prices of those two.
func TestSlantWaysGoBetweenTheirTwo(t *testing.T) {
	for _, d := range slantWays {
		a, b := fourWays[d.across], fourWays[d.down]
		if a.DX != d.DX || a.DY != 0 || b.DY != d.DY || b.DX != 0 {
			t.Errorf("%v is not between %v and %v", d.TileOffset, a, b)
		}
	}
}

// The steps come out of the heap cheapest first, and by tile where they cost the same,
// also when they go in between.
func TestFrontierGivesTheCheapestFirst(t *testing.T) {
	// Not by before, which is what the heap itself goes by.
	order := func(x, y step) int { return cmp.Or(cmp.Compare(x.cost, y.cost), cmp.Compare(x.at, y.at)) }
	rng := rand.New(rand.NewPCG(1, 1))
	for round := range 200 {
		var f frontier
		var left []step // what is in the heap, sorted
		for n := range 300 {
			if len(left) == 0 || rng.IntN(5) < 3 {
				s := step{at: rng.IntN(300)*300 + n, cost: float64(rng.IntN(20))}
				f.push(s)
				left = append(left, s)
				slices.SortFunc(left, order)
				continue
			}
			if got := f.pop(); got != left[0] {
				t.Fatalf("round %d: got %v, want %v", round, got, left[0])
			}
			left = left[1:]
		}
		for _, want := range left {
			if got := f.pop(); got != want {
				t.Fatalf("round %d, at the end: got %v, want %v", round, got, want)
			}
		}
	}
}
