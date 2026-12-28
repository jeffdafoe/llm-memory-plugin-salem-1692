package villagegen

import "github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"

// What a player sees is not what the tiles say, in two ways. A picture is much larger
// than the ground its object stands on: a tree takes one tile, and its crown reaches
// nine tiles up. And the client draws the ground half a tile right of and below the
// tile that is stored, because each piece of drawn ground joins four stored tiles.
// The rules here are about what is seen.

const (
	// mostHidden is the share of a building's picture that all the crowns before it may
	// cover together.
	mostHidden = 0.08

	halfTile = sim.TileSize / 2
)

// box is a part of the picture of the village, in world pixels.
type box struct{ x0, y0, x1, y1 float64 }

func (p box) area() float64 { return max(0, p.x1-p.x0) * max(0, p.y1-p.y0) }

// overlap is how much of p and o lies on the same pixels.
func (p box) overlap(o box) float64 {
	return box{max(p.x0, o.x0), max(p.y0, o.y0), min(p.x1, o.x1), min(p.y1, o.y1)}.area()
}

// picture is where the client draws an object of asset a that stands at pos. It is
// empty for an asset that has no picture.
func picture(o *sim.VillageObject, a *sim.Asset, pos sim.WorldPos) box {
	if len(a.States) == 0 {
		return box{}
	}
	s := &a.States[0]
	for i := range a.States {
		if a.States[i].State == o.CurrentState {
			s = &a.States[i]
		}
	}
	w, h := float64(s.SrcW)*a.RenderScale, float64(s.SrcH)*a.RenderScale
	x, y := pos.X-a.AnchorX*w, pos.Y-a.AnchorY*h
	return box{x, y, x + w, y + h}
}

// crown is the part of a tree's picture that hides what is behind it. The rest is
// empty but for twigs and the foot of the trunk.
func crown(p box) box {
	w, h := p.x1-p.x0, p.y1-p.y0
	return box{p.x0 + 0.15*w, p.y0 + 0.05*h, p.x1 - 0.15*w, p.y0 + 0.9*h}
}

// doorway is where the door of a building at tile at is drawn: on its door tile and
// the tile above. It is empty for a building without a door.
func doorway(a *sim.Asset, at sim.TilePos) box {
	if a.DoorOffsetX == nil || a.DoorOffsetY == nil {
		return box{}
	}
	t := at.Add(sim.TileOffset{DX: *a.DoorOffsetX, DY: *a.DoorOffsetY}).Origin()
	return box{t.X, t.Y - sim.TileSize, t.X + sim.TileSize, t.Y + halfTile}
}

// drawnTile is the stored tile whose ground the client draws at pos. Past the edge of
// the map the client repeats the last tile.
func drawnTile(pos sim.WorldPos) sim.TilePos {
	t := sim.WorldPos{X: pos.X - halfTile, Y: pos.Y - halfTile}.Tile()
	return sim.TilePos{X: min(max(t.X, west), east), Y: min(max(t.Y, north), south)}
}

// scenery is what loose things must not hide.
type scenery struct {
	buildings []*facade
	doors     []box
	open      []box // the town well and the yards, which no crown may reach
}

// facade is a building as it is seen.
type facade struct {
	picture box
	foot    float64 // what stands south of this is drawn over the building
	hidden  float64 // the share of the picture that crowns cover
}

// seen collects the scenery once the buildings and the yards have their places.
func (b *builder) seen() *scenery {
	s := &scenery{}
	for _, id := range b.ids {
		at, ok := b.at[id]
		if !ok {
			continue
		}
		o, a, pos := b.m.Objects[id], b.asset(id), b.keepOffset(id, at)
		if id == b.plan.well {
			s.open = append(s.open, picture(o, a, pos))
			continue
		}
		s.buildings = append(s.buildings, &facade{picture: picture(o, a, pos), foot: pos.Y})
		s.doors = append(s.doors, doorway(a, at))
	}
	for _, y := range b.plan.yards {
		r := y.rect()
		from, to := sim.TilePos{X: r.x0, Y: r.y0}.Origin(), sim.TilePos{X: r.x1 + 1, Y: r.y1 + 1}.Origin()
		s.open = append(s.open, box{from.X, from.Y, to.X, to.Y})
	}
	return s
}

// covers is the share of the building that a crown at c covers, of a tree at pos.
func (f *facade) covers(c box, pos sim.WorldPos) float64 {
	if pos.Y <= f.foot || f.picture.area() == 0 {
		return 0
	}
	return f.picture.overlap(c) / f.picture.area()
}

// leaves reports that a thing at pos leaves the doors, the buildings, the yards and the
// well to be seen.
func (s *scenery) leaves(o *sim.VillageObject, a *sim.Asset, pos sim.WorldPos) bool {
	p := picture(o, a, pos)
	for _, d := range s.doors {
		if p.overlap(d) > 0 {
			return false
		}
	}
	if a.Category != catTree {
		return true
	}
	c := crown(p)
	for _, w := range s.open {
		if c.overlap(w) > 0 {
			return false
		}
	}
	for _, f := range s.buildings {
		if n := f.covers(c, pos); n > 0 && f.hidden+n > mostHidden {
			return false
		}
	}
	return true
}

// add notes that a tree stands at pos, so that the next one hides no more of the same
// building than is left to hide.
func (s *scenery) add(o *sim.VillageObject, a *sim.Asset, pos sim.WorldPos) {
	if a.Category != catTree {
		return
	}
	c := crown(picture(o, a, pos))
	for _, f := range s.buildings {
		f.hidden += f.covers(c, pos)
	}
}
