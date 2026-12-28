package sim

import (
	"container/heap"
	"math/rand/v2"
	"slices"
	"testing"
)

// findPathReference is FindPath written the plain way, with maps and container/heap.
func findPathReference(g *WalkGrid, start, goal GridPoint) []GridPoint {
	if start == goal {
		return []GridPoint{start}
	}
	if !g.CanWalk(goal.X, goal.Y) {
		return nil
	}

	manhattan := func(a, b GridPoint) int {
		dx := a.X - b.X
		dy := a.Y - b.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		return (dx + dy) * pathCostScale
	}

	openSet := &referenceQueue{}
	heap.Init(openSet)
	heap.Push(openSet, &referenceItem{pos: start, gCost: 0, fCost: manhattan(start, goal)})

	cameFrom := map[GridPoint]GridPoint{}
	gScore := map[GridPoint]int{start: 0}
	closed := map[GridPoint]bool{}

	neighbors := []GridPoint{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}

	for openSet.Len() > 0 {
		current := heap.Pop(openSet).(*referenceItem)
		if current.pos == goal {
			// Reconstruct path.
			path := []GridPoint{goal}
			cursor := goal
			for cursor != start {
				cursor = cameFrom[cursor]
				path = append([]GridPoint{cursor}, path...)
			}
			return path
		}
		closed[current.pos] = true

		for _, d := range neighbors {
			next := GridPoint{current.pos.X + d.X, current.pos.Y + d.Y}
			if closed[next] {
				continue
			}
			if !g.CanWalk(next.X, next.Y) {
				continue
			}
			tentativeG := current.gCost + g.stepCost(next.X, next.Y)
			if existing, ok := gScore[next]; ok && tentativeG >= existing {
				continue
			}
			cameFrom[next] = current.pos
			gScore[next] = tentativeG
			heap.Push(openSet, &referenceItem{
				pos:   next,
				gCost: tentativeG,
				fCost: tentativeG + manhattan(next, goal),
			})
		}
	}
	return nil
}

type referenceItem struct {
	pos   GridPoint
	gCost int // actual cost from start
	fCost int // g + h
	index int // heap index
}

type referenceQueue []*referenceItem

func (q referenceQueue) Len() int           { return len(q) }
func (q referenceQueue) Less(i, j int) bool { return q[i].fCost < q[j].fCost }
func (q referenceQueue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
	q[i].index = i
	q[j].index = j
}
func (q *referenceQueue) Push(x interface{}) {
	item := x.(*referenceItem)
	item.index = len(*q)
	*q = append(*q, item)
}
func (q *referenceQueue) Pop() interface{} {
	old := *q
	n := len(old)
	x := old[n-1]
	*q = old[:n-1]
	return x
}

// Every search gives the very same way as the reference, also where two ways cost the
// same: on open ground, in a maze, with no way at all, and from off the map.
func TestFindPath_SameWayAsTheReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(1599, 1))
	for _, ground := range []struct {
		name  string
		costs []uint8 // drawn for each tile, 0 is a wall
	}{
		{"open ground", []uint8{3}},
		{"roads and grass", []uint8{1, 1, 3, 3, 3, OverhangSurcharge}},
		{"a maze", []uint8{0, 1, 1, 3}},
		{"islands", []uint8{0, 0, 1, 3}},
	} {
		t.Run(ground.name, func(t *testing.T) {
			g := &WalkGrid{Area: Area{W: StartMapW, H: StartMapH}, cost: make([]uint8, StartMapW*StartMapH)}
			for i := range g.cost {
				g.cost[i] = ground.costs[rng.IntN(len(ground.costs))]
			}
			ways, none := 0, 0
			for n := range 100 {
				from := GridPoint{X: rng.IntN(StartMapW+6) - 3, Y: rng.IntN(StartMapH+6) - 3}
				reach := 5 + rng.IntN(60)
				to := GridPoint{X: from.X + rng.IntN(2*reach) - reach, Y: from.Y + rng.IntN(2*reach) - reach}
				if n%20 == 0 { // now and then across the whole map
					to = GridPoint{X: rng.IntN(StartMapW), Y: rng.IntN(StartMapH)}
				}
				want := findPathReference(g, from, to)
				if got := FindPath(g, from, to); !slices.Equal(got, want) || (got == nil) != (want == nil) {
					t.Fatalf("from %v to %v: got %v, want %v", from, to, got, want)
				}
				if want == nil {
					none++
				} else {
					ways++
				}
			}
			if ways == 0 || none == 0 {
				t.Errorf("%d ways and %d with none: this does not show both", ways, none)
			}
		})
	}
}

// The odd places to start from, and many searches at once on one grid, as they never
// share their memory. Run with -race this shows that they do not.
func TestFindPath_OddStartsAndManyAtOnce(t *testing.T) {
	g := &WalkGrid{Area: Area{W: StartMapW, H: StartMapH}, cost: make([]uint8, StartMapW*StartMapH)}
	for i := range g.cost {
		g.cost[i] = 3
	}
	g.cost[g.Index(50, 50)] = 0
	wall, inside, corner := GridPoint{X: 50, Y: 50}, GridPoint{X: 58, Y: 53}, GridPoint{X: StartMapW - 1, Y: StartMapH - 1}
	for _, c := range []struct {
		name     string
		from, to GridPoint
		way      bool
	}{
		{"out of a wall", wall, inside, true},
		{"into a wall", inside, wall, false},
		{"stays in a wall", wall, wall, true},
		{"from one tile west of the map", GridPoint{X: -1, Y: 7}, GridPoint{X: 4, Y: 9}, true},
		{"from one tile south of the map", GridPoint{X: StartMapW - 1, Y: StartMapH}, GridPoint{X: StartMapW - 6, Y: StartMapH - 4}, true},
		{"from beside the corner of the map", GridPoint{X: StartMapW, Y: StartMapH}, corner, false},
		{"from two tiles off the map", GridPoint{X: -2, Y: 7}, GridPoint{X: 4, Y: 9}, false},
		{"stays off the map", GridPoint{X: -9, Y: -9}, GridPoint{X: -9, Y: -9}, true},
		{"off the map", inside, GridPoint{X: -1, Y: 7}, false},
		{"from corner to corner", GridPoint{}, corner, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			want := findPathReference(g, c.from, c.to)
			if (want != nil) != c.way {
				t.Fatalf("the reference has the way %v", want)
			}
			for range 20 {
				if got := FindPath(g, c.from, c.to); !slices.Equal(got, want) || (got == nil) != (want == nil) {
					t.Fatalf("got %v, want %v", got, want)
				}
			}
		})
	}
}
