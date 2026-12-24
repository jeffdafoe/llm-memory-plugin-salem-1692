package villagegen

import "github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"

// A yard is a place that is not one building but many separate things on ground of its
// own: the burying ground (LLM-1557) and the house lots (LLM-1556). It moves whole, and
// is not mirrored with the land, because its gate, its pixels and the spots where
// visitors stand are made for one way round.

// yardKind is one kind of yard.
type yardKind struct {
	category string // of the pieces that make it
	gap      int    // pieces this near each other are one yard
	lo, hi   float64
}

var yardKinds = []yardKind{
	{category: catBurying, gap: 4, lo: 45, hi: 70},
	// The stakes of one lot stand up to nine tiles apart.
	{category: catSurvey, gap: 9, lo: 34, hi: 58},
}

// gateReach is how far from the pieces of a yard its gate may stand, if it is not one
// of them.
const gateReach = 4

type yard struct {
	block
	kind   yardKind
	gate   sim.VillageObjectID // the thing with the place's name, if any
	ground map[sim.TilePos]byte
}

// planYards finds the yards of the old map, and what goes with each: all that stands
// in it but buildings, its ground, and the road from its gate.
func (b *builder) planYards(p *plan) {
	for _, kind := range yardKinds {
		var pieces []sim.VillageObjectID
		for _, id := range b.ids {
			if b.m.Objects[id].AttachedTo == "" && b.asset(id).Category == kind.category {
				pieces = append(pieces, id)
			}
		}
		for _, group := range b.cluster(pieces, kind.gap) {
			y := &yard{kind: kind, ground: map[sim.TilePos]byte{}}
			y.from = footprint(b.asset(group[0]), b.old[group[0]])
			for _, id := range group {
				y.from = y.from.around(footprint(b.asset(id), b.old[id]))
				p.inYard[id] = y
			}
			p.yards = append(p.yards, y)
		}
	}
	// Each yard has its own pieces and its gate before any takes what stands about, so
	// that two yards side by side do not take from each other.
	for _, y := range p.yards {
		if y.gate = b.gateOf(p, y); y.gate != "" {
			p.inYard[y.gate] = y
			y.from = y.from.around(footprint(b.asset(y.gate), b.old[y.gate]))
		}
	}
	for _, y := range p.yards {
		b.growYard(p, y)
		b.fillYard(p, y)
	}
}

// goesAlong reports that a thing in the yard's box goes with the yard.
func (b *builder) goesAlong(p *plan, y *yard, id sim.VillageObjectID) bool {
	if owner := p.inYard[id]; owner != nil {
		return owner == y
	}
	a := b.asset(id)
	return b.m.Objects[id].AttachedTo == "" && !a.IsPassage && a.Category != catStructure && a.Category != catWater
}

// growYard widens the yard's box over the ground of its kind that runs on past the
// pieces, and over the whole of any solid thing that stands in it.
func (b *builder) growYard(p *plan, y *yard) {
	for was := (rect{}); was != y.from; {
		was = y.from
		was.grow(1).each(func(t sim.TilePos) {
			if isYardGround(b.m.Terrain.Data[cell(t)]) {
				y.from = y.from.around(rect{t.X, t.Y, t.X, t.Y})
			}
		})
		for _, id := range b.ids {
			if a := b.asset(id); a.IsObstacle && was.has(b.old[id]) && b.goesAlong(p, y, id) {
				y.from = y.from.around(footprint(a, b.old[id]))
			}
		}
	}
}

// gateOf is the thing that carries a yard's name: one of its pieces, or a gate beside
// them. A bush has a name too, so a name alone does not make a gate.
func (b *builder) gateOf(p *plan, y *yard) sim.VillageObjectID {
	for _, id := range b.ids {
		if p.inYard[id] == y && b.m.Objects[id].DisplayName != "" {
			return id
		}
	}
	for _, id := range b.ids {
		o := b.m.Objects[id]
		if o.DisplayName != "" && o.AttachedTo == "" && p.inYard[id] == nil && b.asset(id).Category == catFence && y.from.grow(gateReach).has(b.old[id]) {
			return id
		}
	}
	return ""
}

func (b *builder) fillYard(p *plan, y *yard) {
	for _, id := range b.ids {
		a := b.asset(id)
		if !b.goesAlong(p, y, id) {
			continue
		}
		switch t := b.old[id]; {
		case y.from.has(t):
			y.objects = append(y.objects, id)
			p.inYard[id] = y
		case y.from.grow(1).has(t) && a.Category == catNature && !a.IsObstacle:
			p.byYard[id] = y // grass at the foot of the wall
		}
	}
	y.from.each(func(t sim.TilePos) {
		if v := b.m.Terrain.Data[cell(t)]; isYardGround(v) {
			y.ground[t] = v
		}
	})
	if y.gate == "" {
		return
	}
	// Of the roads only the one that runs in at the gate. Another may touch the yard.
	// The gate itself may stand beside it.
	var queue []sim.TilePos
	footprint(b.asset(y.gate), b.old[y.gate]).grow(1).each(func(t sim.TilePos) { queue = append(queue, t) })
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		if _, done := y.ground[t]; done || !inMap(t) || !y.from.has(t) || !isRoad(b.m.Terrain.Data[cell(t)]) {
			continue
		}
		y.ground[t] = b.m.Terrain.Data[cell(t)]
		for _, d := range fourWays {
			queue = append(queue, t.Add(d))
		}
	}
}

func (b *builder) placeYard(y *yard) error {
	if err := b.placeBlock(&y.block, "the yard of "+y.kind.category, y.kind.lo, y.kind.hi); err != nil {
		return err
	}
	for t, v := range y.ground {
		b.land[cell(y.move(t))] = v
	}
	return nil
}

// yardGate is the tile outside a yard that the lane to it starts from: before the
// gate, on the side of the yard that the gate is nearest to.
func (b *builder) yardGate(y *yard) sim.TilePos {
	t, r := b.old[y.gate], y.from
	out, along := sim.TileOffset{DY: 1}, sim.TileOffset{DX: -1}
	least := r.y1 - t.Y
	if d := t.Y - r.y0; d < least {
		least, out = d, sim.TileOffset{DY: -1}
	}
	if d := t.X - r.x0; d < least {
		least, out, along = d, sim.TileOffset{DX: -1}, sim.TileOffset{DY: -1}
	}
	if d := r.x1 - t.X; d < least {
		least, out, along = d, sim.TileOffset{DX: 1}, sim.TileOffset{DY: -1}
	}
	// A lane covers its path and the next tile, so that it meets the yard's own road
	// when it starts at the first of the two.
	if isRoad(y.ground[t.Add(along)]) {
		t = t.Add(along)
	}
	for i := 0; i <= least; i++ {
		t = t.Add(out)
	}
	return y.move(t)
}
