package villagegen

import (
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// verify walks the finished layout by the engine's own rules. Every building and
// everything a villager eats, drinks or picks from must be reached on foot from
// the square, so must what people visit in a yard, and a road must run in from at least two edges of the map. It
// returns the ground that can be walked to from the square.
func (b *builder) verify(l *Layout) ([]bool, error) {
	objects := make(map[sim.VillageObjectID]*sim.VillageObject, len(l.Objects))
	for id, pos := range l.Objects {
		o := *b.m.Objects[id]
		o.Pos = pos
		objects[id] = &o
	}
	for i, pos := range l.NewBridges {
		o := *b.m.Objects[l.BridgeLike]
		o.Pos = pos
		objects[sim.VillageObjectID(fmt.Sprintf("new-bridge-%d", i))] = &o
	}
	grid, err := sim.NewWalkGrid(l.Terrain, b.m.Assets, objects)
	if err != nil {
		return nil, err
	}
	// The road south of the well.
	start := sim.TilePos{X: l.Square.X, Y: l.Square.Y + 3}
	if !grid.CanWalk(start.X, start.Y) {
		return nil, fmt.Errorf("%w: the square is blocked", errLayout)
	}
	seen := walkFrom(grid, start)

	for _, id := range b.ids {
		pos, ok := l.Objects[id]
		if !ok {
			continue
		}
		o, a, at := objects[id], b.asset(id), pos.Tile()
		if !inMap(at) {
			return nil, fmt.Errorf("%w: %s (%s) is off the map", errLayout, a.Name, id)
		}
		building := a.Category == catStructure && o.AttachedTo == ""
		if building && a.DoorOffsetX != nil && a.DoorOffsetY != nil {
			if door := standAt(o, a, at); !inMap(door) || !seen[cell(door)] {
				return nil, fmt.Errorf("%w: no way to the door of %s (%s)", errLayout, a.Name, id)
			}
		}
		y := b.plan.inYard[id]
		inYard := y != nil && (id == y.gate || o.LoiterOffsetX != nil && o.LoiterOffsetY != nil)
		if !building && !inYard && len(o.Refreshes) == 0 {
			continue
		}
		// The engine sends a visitor to one of the eight tiles round the pin,
		// the first that is walkable, and refuses the walk when no path leads
		// there. The pin itself is its last resort. So each walkable one of the
		// nine must be reached, not only one of them.
		dx, dy := sim.EffectiveLoiterOffset(o, a)
		pin := at.Add(sim.TileOffset{DX: dx, DY: dy})
		near, cutOff := false, false
		rect{pin.X, pin.Y, pin.X, pin.Y}.grow(1).each(func(t sim.TilePos) {
			if !grid.CanWalk(t.X, t.Y) || building && footprint(a, at).has(t) {
				return
			}
			near = near || seen[cell(t)]
			cutOff = cutOff || !seen[cell(t)]
		})
		if !near || cutOff {
			return nil, fmt.Errorf("%w: no way to %s (%s)", errLayout, a.Name, id)
		}
	}
	if n := edgesReached(l.Terrain.Data, seen); n < 2 {
		return nil, fmt.Errorf("%w: the village has roads to %d edges of the map", errLayout, n)
	}
	return seen, nil
}

// walkFrom marks every tile a villager at t can walk to.
func walkFrom(grid *sim.WalkGrid, t sim.TilePos) []bool {
	seen := make([]bool, mapW*mapH)
	seen[cell(t)] = true
	queue := []sim.TilePos{t}
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		for _, d := range fourWays {
			if n := t.Add(d); grid.CanWalk(n.X, n.Y) && !seen[cell(n)] {
				seen[cell(n)] = true
				queue = append(queue, n)
			}
		}
	}
	return seen
}

// edgesReached counts the edges of the map that a road comes in from. A corner is
// on two edges and counts for neither.
func edgesReached(land []byte, seen []bool) int {
	var edge [4]bool
	for i, v := range land {
		if !isRoad(v) || !seen[i] {
			continue
		}
		x, y := tileAt(i).X, tileAt(i).Y
		if (x == west || x == east) && (y == north || y == south) {
			continue
		}
		edge[0] = edge[0] || y == north
		edge[1] = edge[1] || y == south
		edge[2] = edge[2] || x == west
		edge[3] = edge[3] || x == east
	}
	n := 0
	for _, ok := range edge {
		if ok {
			n++
		}
	}
	return n
}
