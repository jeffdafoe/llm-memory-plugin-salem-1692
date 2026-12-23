package villagegen

import (
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// verify walks the finished layout by the engine's own rules. Every building and
// everything a villager eats, drinks or picks from must be reached on foot from
// the square, and a road must run in from at least two edges of the map.
func (b *builder) verify(l *Layout) error {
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
		return err
	}
	// The road south of the well.
	start := sim.TilePos{X: l.Square.X, Y: l.Square.Y + 3}
	if !grid.CanWalk(start.X, start.Y) {
		return fmt.Errorf("%w: the square is blocked", errLayout)
	}
	seen := walkFrom(grid, start)

	for _, id := range b.ids {
		pos, ok := l.Objects[id]
		if !ok {
			continue
		}
		o, a, at := objects[id], b.asset(id), pos.Tile()
		if !inMap(at) {
			return fmt.Errorf("%w: %s (%s) is off the map", errLayout, a.Name, id)
		}
		building := a.Category == catStructure && o.AttachedTo == ""
		if building && a.DoorOffsetX != nil && a.DoorOffsetY != nil {
			if door := standAt(o, a, at); !inMap(door) || !seen[cell(door)] {
				return fmt.Errorf("%w: no way to the door of %s (%s)", errLayout, a.Name, id)
			}
		}
		if !building && len(o.Refreshes) == 0 {
			continue
		}
		dx, dy := sim.EffectiveLoiterOffset(o, a)
		pin := at.Add(sim.TileOffset{DX: dx, DY: dy})
		near := false
		rect{pin.X - 1, pin.Y - 1, pin.X + 1, pin.Y + 1}.each(func(t sim.TilePos) {
			near = near || seen[cell(t)]
		})
		if !near {
			return fmt.Errorf("%w: no way to %s (%s)", errLayout, a.Name, id)
		}
	}
	if n := edgesReached(l.Terrain.Data, seen); n < 2 {
		return fmt.Errorf("%w: the village has roads to %d edges of the map", errLayout, n)
	}
	return nil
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

func edgesReached(land []byte, seen []bool) int {
	var edge [4]bool
	for i, v := range land {
		if !isRoad(v) || !seen[i] {
			continue
		}
		x, y := i%mapW, i/mapW
		edge[0] = edge[0] || y == 0
		edge[1] = edge[1] || y == mapH-1
		edge[2] = edge[2] || x == 0
		edge[3] = edge[3] || x == mapW-1
	}
	n := 0
	for _, ok := range edge {
		if ok {
			n++
		}
	}
	return n
}
