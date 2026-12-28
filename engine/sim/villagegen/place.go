package villagegen

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	squareRadius = 4.3 // of the cobbles
	squareGround = 5   // tiles kept clear each way from the middle

	// draws is how many places are tried for one building; the best is taken.
	draws = 6000

	// margin is the ground kept between two buildings.
	margin = 4

	noTile = math.MaxFloat64
)

// want scores a tile for a building: lower is better, noTile is never.
type want func(sim.TilePos) float64

// between wants a tile lo to hi tiles from c.
func between(c sim.TilePos, lo, hi float64) want {
	return func(t sim.TilePos) float64 {
		d := dist(c, t)
		return 4 * (max(0, lo-d) + max(0, d-hi))
	}
}

func (b *builder) placeAll() error {
	if err := b.placeSquare(); err != nil {
		return err
	}
	// Round the square, in no fixed order but for the meeting house, which is
	// always among the first.
	core := slices.Clone(b.plan.core)
	b.rng.Shuffle(len(core), func(i, j int) { core[i], core[j] = core[j], core[i] })
	slices.SortStableFunc(core, func(x, y sim.VillageObjectID) int { return b.rank(x) - b.rank(y) })
	for i, id := range core {
		out := 9 + 2.2*float64(i)
		if err := b.place(id, between(b.square, out-2, out+4)); err != nil {
			return err
		}
	}
	for _, id := range b.plan.water {
		if err := b.place(id, func(t sim.TilePos) float64 {
			wet := b.shore[cell(t)]
			if wet > 12 {
				return noTile
			}
			d := dist(b.square, t)
			return float64(3*max(0, wet-6)) + max(0, 32-d) + max(0, d-65)
		}); err != nil {
			return err
		}
	}
	// The yards before the fields: they are the largest.
	for _, y := range b.plan.yards {
		if err := b.placeYard(y); err != nil {
			return err
		}
	}
	for _, f := range b.plan.fields {
		if err := b.placeField(f); err != nil {
			return err
		}
	}
	for _, id := range b.plan.farms {
		near := b.square
		if f := b.fieldOf(b.m.Objects[id].OwnerActorID); f != nil {
			r := f.rect()
			near = r.center()
			if err := b.place(id, func(t sim.TilePos) float64 { return 4 * max(0, gapTo(r, t)-6) }); err != nil {
				return err
			}
			continue
		}
		if err := b.place(id, between(near, 25, 45)); err != nil {
			return err
		}
	}
	return b.placeHouses()
}

func (b *builder) rank(id sim.VillageObjectID) int {
	if slices.Contains(b.m.Objects[id].Tags, sim.TagMeetingHouse) {
		return 0
	}
	return 1
}

// placeSquare finds dry, wide ground near the middle of the map.
func (b *builder) placeSquare() error {
	land := 0
	for _, v := range b.land {
		if !isWater(v) {
			land++
		}
	}
	for try := 0; try < draws; try++ {
		t := sim.TilePos{X: west + mapW*3/10 + b.rng.IntN(mapW*4/10), Y: north + mapH*3/10 + b.rng.IntN(mapH*4/10)}
		if b.shore[cell(t)] < 14 {
			continue
		}
		reach := b.reachFrom(t)
		n := 0
		for _, ok := range reach {
			if ok {
				n++
			}
		}
		if n*2 < land {
			continue
		}
		b.square, b.inReach = t, reach
		ground := rect{t.X, t.Y, t.X, t.Y}.grow(squareGround)
		ground.each(func(t sim.TilePos) { b.used[cell(t)] = true })
		return nil
	}
	return fmt.Errorf("%w: no ground for the square", errLayout)
}

// open reports that r and a margin round it are free, dry, on the map and can
// be come to by road.
func (b *builder) open(r rect, m int) bool {
	g := r.grow(m)
	if g.x0 < west+2 || g.y0 < north+2 || g.x1 > east-2 || g.y1 > south-2 {
		return false
	}
	for y := g.y0; y <= g.y1; y++ {
		for x := g.x0; x <= g.x1; x++ {
			i := cell(sim.TilePos{X: x, Y: y})
			if b.used[i] || !b.inReach[i] {
				return false
			}
		}
	}
	return true
}

// place puts a building on the best tile of many drawn at random.
func (b *builder) place(id sim.VillageObjectID, w want) error {
	a := b.asset(id)
	best, at := noTile, sim.TilePos{}
	for i := 0; i < draws; i++ {
		t := sim.TilePos{X: west + b.rng.IntN(mapW), Y: north + b.rng.IntN(mapH)}
		s := w(t)
		if s == noTile {
			continue
		}
		s += 6 * b.rng.Float64()
		if s < best && b.open(footprint(a, t), margin-1) {
			best, at = s, t
		}
	}
	if best == noTile {
		return fmt.Errorf("%w: no ground for %s (%s)", errLayout, a.Name, id)
	}
	b.at[id] = at
	r := footprint(a, at)
	r.each(func(t sim.TilePos) { b.solid[cell(t)] = true })
	r.grow(1).each(func(t sim.TilePos) { b.used[cell(t)] = true })
	return nil
}

// placeBlock finds ground for f, lo to hi tiles from the square, and takes it.
func (b *builder) placeBlock(f *block, what string, lo, hi float64) error {
	w, h := f.from.x1-f.from.x0, f.from.y1-f.from.y0
	best := noTile
	for i := 0; i < draws; i++ {
		r := rect{x0: west + b.rng.IntN(mapW), y0: north + b.rng.IntN(mapH)}
		r.x1, r.y1 = r.x0+w, r.y0+h
		d := dist(b.square, r.center())
		s := 3*max(0, lo-d) + 2*max(0, d-hi) + 20*b.rng.Float64()
		if s < best && b.open(r, 3) {
			best, f.to = s, sim.TilePos{X: r.x0, Y: r.y0}
		}
	}
	if best == noTile {
		return fmt.Errorf("%w: no ground for %s %d by %d", errLayout, what, w+1, h+1)
	}
	r := f.rect()
	r.each(func(t sim.TilePos) { b.solid[cell(t)] = true })
	r.grow(2).each(func(t sim.TilePos) { b.used[cell(t)] = true })
	return nil
}

// placeField puts a field at the edge of the village and lays its soil.
func (b *builder) placeField(f *field) error {
	if err := b.placeBlock(&f.block, "a field", 42, 62); err != nil {
		return err
	}
	r := f.rect()
	r.each(func(t sim.TilePos) {
		edge := min(t.X-r.x0, r.x1-t.X, t.Y-r.y0, r.y1-t.Y)
		if f.soil && (edge > 0 || b.rng.IntN(10) < 6) {
			b.land[cell(t)] = sim.TerrainDirt
		}
	})
	return nil
}

// fieldOf is the field a farm's owner has the most of; a farmer with no crops
// keeps the beasts.
func (b *builder) fieldOf(owner sim.ActorID) *field {
	var most *field
	n := 0
	for _, f := range b.plan.fields {
		c := 0
		for _, id := range f.objects {
			if owner != "" && b.m.Objects[id].OwnerActorID == owner {
				c++
			}
		}
		if c > n {
			most, n = f, c
		}
	}
	if most != nil {
		return most
	}
	for _, f := range b.plan.fields {
		if f.pen {
			return f
		}
	}
	return nil
}

// gapTo is how far t is outside r.
func gapTo(r rect, t sim.TilePos) float64 {
	return math.Hypot(float64(max(0, r.x0-t.X, t.X-r.x1)), float64(max(0, r.y0-t.Y, t.Y-r.y1)))
}

// placeHouses puts the houses of the outlying workers by their work, and the
// rest in three loose clusters round the square.
func (b *builder) placeHouses() error {
	turn := b.rng.Float64() * 2 * math.Pi
	var hubs [3]sim.TilePos
	for i := range hubs {
		a, r := turn+float64(i)*2*math.Pi/3, 28+10*b.rng.Float64()
		hubs[i] = sim.TilePos{X: b.square.X + int(r*math.Cos(a)), Y: b.square.Y + int(r*math.Sin(a))}
	}
	houses := slices.Clone(b.plan.houses)
	b.rng.Shuffle(len(houses), func(i, j int) { houses[i], houses[j] = houses[j], houses[i] })
	n := 0
	for _, id := range houses {
		w := between(hubs[n%len(hubs)], 0, 15)
		if work, ok := b.plan.nearWork[id]; ok {
			w = between(b.at[work], 7, 15)
		} else {
			n++
		}
		if err := b.place(id, w); err != nil {
			return err
		}
	}
	return nil
}

// placeLoose puts everything that is not a building: what belongs to a building
// or a field goes with it, and wild things keep their ground unless something
// new stands there.
func (b *builder) placeLoose() error {
	for id, at := range b.at {
		// Standing room round the walls, where the visitors wait.
		footprint(b.asset(id), at).grow(2).each(func(t sim.TilePos) { b.solid[cell(t)] = true })
	}
	for t := range b.bridges {
		// A deck's ends lie on the banks.
		footprint(b.asset(b.plan.bridges[0]), t).each(func(t sim.TilePos) { b.solid[cell(t)] = true })
	}
	if b.plan.well != "" {
		b.settle(b.plan.well, sim.TilePos{X: b.square.X, Y: b.square.Y + 1})
	}
	scene := b.seen()
	square := rect{b.square.X, b.square.Y, b.square.X, b.square.Y}.grow(squareGround)
	for _, id := range b.ids {
		if _, done := b.at[id]; done || b.m.Objects[id].AttachedTo != "" || b.asset(id).IsPassage {
			continue
		}
		a, home := b.asset(id), b.flip(b.old[id])
		if f := b.plan.inField[id]; f != nil {
			b.at[id] = f.move(b.old[id])
			continue
		}
		if y := b.plan.inYard[id]; y != nil {
			b.at[id] = y.move(b.old[id])
			continue
		}
		moved := false // or about to be: the search below sets it too
		if y := b.plan.byYard[id]; y != nil {
			home, moved = y.move(b.old[id]), true
		}
		if s, ok := b.plan.member[id]; ok {
			by := sim.TileOffset{DX: b.old[id].X - b.old[s].X, DY: b.old[id].Y - b.old[s].Y}
			if n := b.old[id].Manhattan(b.old[s]); n > memberReach {
				// An outhouse from far off comes nearer, on the same side.
				by.DX, by.DY = by.DX*memberReach/n, by.DY*memberReach/n
			}
			home, moved = b.at[s].Add(by), true
		}
		// What floats stays on its water, under a bridge too.
		if a.Category == catWater && isWater(b.land[cell(home)]) {
			b.at[id] = home
			continue
		}
		outhouse := b.plan.member[id] != "" && b.m.Objects[id].HasTag(sim.TagOuthouse)
		free := func(t sim.TilePos) bool {
			if a.Category == catTree && square.has(t) {
				return false
			}
			// What moves does not go to the edge of the map, or it would keep the woods
			// from closing there.
			if moved && fromEdge(t) <= clearOfThing {
				return false
			}
			if outhouse && t.Manhattan(b.at[b.plan.member[id]]) > memberReach {
				return false
			}
			pos := b.keepOffset(id, t)
			if !scene.leaves(b.m.Objects[id], a, pos) {
				return false
			}
			ok := true
			r := footprint(a, t)
			for y := r.y0; y <= r.y1 && ok; y++ {
				for x := r.x0; x <= r.x1 && ok; x++ {
					n := sim.TilePos{X: x, Y: y}
					ok = inMap(n) && !b.solid[cell(n)] && !b.road[cell(n)] && !isWater(b.land[cell(n)]) &&
						!(moved && b.taken[cell(n)])
					if ok {
						// The ground that is drawn here may be that of the next tile. A water
						// plant at the edge of its water is right to stand in it.
						v := b.land[cell(drawnTile(b.keepOffset(id, n)))]
						ok = !isRoad(v) && (!isWater(v) || a.Category == catWater)
					}
				}
			}
			return ok
		}
		to, ok := home, free(home)
		for r := 1; r < 40 && !ok; r++ {
			moved = true
			for try := 0; try < 8*r && !ok; try++ {
				to = sim.TilePos{X: home.X + b.rng.IntN(2*r+1) - r, Y: home.Y + b.rng.IntN(2*r+1) - r}
				ok = free(to)
			}
		}
		if !ok {
			return fmt.Errorf("%w: no ground for %s (%s)", errLayout, a.Name, id)
		}
		b.settle(id, to)
		scene.add(b.m.Objects[id], a, b.keepOffset(id, to))
	}
	return nil
}

func (b *builder) settle(id sim.VillageObjectID, t sim.TilePos) {
	b.at[id] = t
	footprint(b.asset(id), t).grow(1).each(func(n sim.TilePos) { b.taken[cell(n)] = true })
}

func sortedActors(actors map[sim.ActorID]*sim.Actor) []sim.ActorID {
	return slices.Sorted(maps.Keys(actors))
}

// placeActors puts whoever is indoors at the same building's door, the beasts in
// their pen, and everyone else where they stood, or on the nearest ground that
// can be walked to from the square. What swims stays on its water, which has not
// moved; whoever stands over water on a bridge does not swim. reached is the ground that can be walked to.
func (b *builder) placeActors(reached []bool) (map[sim.ActorID]sim.TilePos, error) {
	deck := map[sim.TilePos]bool{}
	for _, id := range b.plan.bridges {
		footprint(b.asset(id), b.old[id]).each(func(t sim.TilePos) { deck[t] = true })
	}
	out := make(map[sim.ActorID]sim.TilePos, len(b.m.Actors))
	for _, id := range sortedActors(b.m.Actors) {
		a := b.m.Actors[id]
		if !inMap(a.Pos) {
			return nil, fmt.Errorf("villagegen: actor %s stands off the map at %v", id, a.Pos)
		}
		if s := sim.VillageObjectID(a.InsideStructureID); s != "" {
			if at, ok := b.at[s]; ok {
				out[id] = standAt(b.m.Objects[s], b.asset(s), at)
				if !inMap(out[id]) || !reached[cell(out[id])] {
					return nil, fmt.Errorf("%w: actor %s is shut in", errLayout, id)
				}
				continue
			}
		}
		if isWater(b.m.Terrain.Data[cell(a.Pos)]) && !deck[a.Pos] {
			out[id] = b.flip(a.Pos)
			continue
		}
		var pen *field
		for _, f := range b.plan.fields {
			if f.pen && f.from.has(a.Pos) {
				pen = f
			}
		}
		if pen != nil {
			out[id] = pen.move(a.Pos)
			if !reached[cell(out[id])] {
				return nil, fmt.Errorf("%w: no way to the pen of actor %s", errLayout, id)
			}
			continue
		}
		out[id] = nearest(b.flip(a.Pos), reached)
	}
	return out, nil
}

// nearest is the marked tile closest to t. The square is always marked.
func nearest(t sim.TilePos, marked []bool) sim.TilePos {
	best, least := t, math.Inf(1)
	for i, ok := range marked {
		n := tileAt(i)
		if d := dist(t, n); ok && d < least {
			best, least = n, d
		}
	}
	return best
}

// standAt is a building's door tile, or its visitors' spot when it has no door.
func standAt(o *sim.VillageObject, a *sim.Asset, at sim.TilePos) sim.TilePos {
	if a.DoorOffsetX != nil && a.DoorOffsetY != nil {
		return at.Add(sim.TileOffset{DX: *a.DoorOffsetX, DY: *a.DoorOffsetY})
	}
	dx, dy := sim.EffectiveLoiterOffset(o, a)
	return at.Add(sim.TileOffset{DX: dx, DY: dy})
}
