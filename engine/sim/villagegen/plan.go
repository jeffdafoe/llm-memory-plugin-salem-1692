package villagegen

import (
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	// memberReach is how far (in steps) a wood pile or a sign may stand from a
	// building and still belong to it.
	memberReach = 20

	// Crops this near each other are one field. An orchard's trees stand seven
	// tiles apart.
	cropGap  = 9
	fenceGap = 2

	// minField is the fewest crops or fence pieces that make a field, and the fewest
	// pieces that make a yard. One gravestone alone is only scenery.
	minField = 8
)

// The categories of the asset catalog that the plan reads.
const (
	catStructure = "structure"
	catCrops     = "crops"
	catBush      = "bush"
	catFence     = "fence"
	catProp      = "prop"
	catCamp      = "camp"
	catSign      = "sign"
	catTree      = "tree"
	catWater     = "water-features"
	catNature    = "nature"
	catBurying   = "burying-ground"
	catSurvey    = "survey"
)

// tagBloomery is the furnace's object tag; its bog ore comes out of wet ground.
const tagBloomery = "bloomery"

// millAsset is the one building whose picture has a water wheel.
const millAsset = "Mill"

// plan is what the map's objects are to each other. It is read off the old map,
// in the old map's coordinates.
type plan struct {
	bridges []sim.VillageObjectID
	core    []sim.VillageObjectID // the meeting house and the shops, round the square
	water   []sim.VillageObjectID // works that stand by water
	farms   []sim.VillageObjectID
	houses  []sim.VillageObjectID
	well    sim.VillageObjectID // the town well, for the middle of the square

	// nearWork is the outlying work of a house's people: they live by it.
	nearWork map[sim.VillageObjectID]sim.VillageObjectID
	fields   []*field
	yards    []*yard // see yards.go
	// member is the building a loose thing belongs to.
	member  map[sim.VillageObjectID]sim.VillageObjectID
	inField map[sim.VillageObjectID]*field
	inYard  map[sim.VillageObjectID]*yard
	byYard  map[sim.VillageObjectID]*yard // grows round the yard, outside it
}

// block is things and their ground, moved as one piece. It is never mirrored.
type block struct {
	objects []sim.VillageObjectID
	from    rect // where it lay on the old map
	to      sim.TilePos
}

func (f *block) rect() rect {
	return rect{f.to.X, f.to.Y, f.to.X + f.from.x1 - f.from.x0, f.to.Y + f.from.y1 - f.from.y0}
}

func (f *block) move(t sim.TilePos) sim.TilePos {
	return sim.TilePos{X: t.X - f.from.x0 + f.to.X, Y: t.Y - f.from.y0 + f.to.Y}
}

// field is a stretch of crops or a fenced pen.
type field struct {
	block
	soil bool // bare earth under the crops
	pen  bool
}

func (b *builder) makePlan() plan {
	p := plan{
		nearWork: map[sim.VillageObjectID]sim.VillageObjectID{},
		member:   map[sim.VillageObjectID]sim.VillageObjectID{},
		inField:  map[sim.VillageObjectID]*field{},
		inYard:   map[sim.VillageObjectID]*yard{},
		byYard:   map[sim.VillageObjectID]*yard{},
	}
	b.planYards(&p)
	var buildings, crops, fences []sim.VillageObjectID
	for _, id := range b.ids {
		o, a := b.m.Objects[id], b.asset(id)
		switch {
		case o.AttachedTo != "":
			// An overlay goes where its object goes.
		case p.inYard[id] != nil:
			// So does what stands in a yard.
		case a.IsPassage:
			p.bridges = append(p.bridges, id)
		case a.Category == catStructure:
			buildings = append(buildings, id)
			switch {
			case a.Name == millAsset || slices.Contains(o.Tags, tagBloomery):
				p.water = append(p.water, id)
			case slices.Contains(o.Tags, sim.TagFarm):
				p.farms = append(p.farms, id)
			case slices.Contains(o.Tags, sim.TagBusiness) || slices.Contains(o.Tags, sim.TagMeetingHouse):
				p.core = append(p.core, id)
			default:
				p.houses = append(p.houses, id)
			}
		case a.Category == catFence:
			fences = append(fences, id)
		case a.Category == catCrops || a.Category == catBush && o.OwnerActorID != "" || showsItsStore(a):
			// The crib stands at the head of its field and goes with it.
			crops = append(crops, id)
		}
	}
	p.fields = append(b.gather(crops, cropGap, false), b.gather(fences, fenceGap, true)...)
	for _, f := range p.fields {
		for _, id := range f.objects {
			p.inField[id] = f
		}
	}
	b.planHomes(&p)
	b.planMembers(&p, buildings)
	return p
}

// cluster puts things that stand within gap tiles of each other together, and leaves
// out groups of fewer than minField.
func (b *builder) cluster(ids []sim.VillageObjectID, gap int) [][]sim.VillageObjectID {
	var groups [][]sim.VillageObjectID
	seen := map[sim.VillageObjectID]bool{}
	for _, first := range ids {
		if seen[first] {
			continue
		}
		seen[first] = true
		group := []sim.VillageObjectID{first}
		for i := 0; i < len(group); i++ {
			for _, id := range ids {
				if !seen[id] && b.old[group[i]].Chebyshev(b.old[id]) <= gap {
					seen[id] = true
					group = append(group, id)
				}
			}
		}
		if len(group) >= minField {
			groups = append(groups, group)
		}
	}
	return groups
}

// gather makes fields of the crops or the fences.
func (b *builder) gather(ids []sim.VillageObjectID, gap int, pen bool) []*field {
	var fields []*field
	for _, group := range b.cluster(ids, gap) {
		f := &field{block: block{objects: group}, pen: pen}
		at := b.old[group[0]]
		f.from = rect{at.X, at.Y, at.X, at.Y}
		for _, id := range group {
			t := b.old[id]
			f.from = rect{min(f.from.x0, t.X), min(f.from.y0, t.Y), max(f.from.x1, t.X), max(f.from.y1, t.Y)}
		}
		earth, all := 0, 0
		f.from.each(func(t sim.TilePos) {
			all++
			if b.m.Terrain.Data[cell(t)] == sim.TerrainDirt {
				earth++
			}
		})
		f.soil = !pen && earth*2 > all
		if f.soil {
			f.from = f.from.grow(1)
		}
		fields = append(fields, f)
	}
	return fields
}

// planHomes finds the houses whose people work outside the village's middle.
func (b *builder) planHomes(p *plan) {
	outlying := map[sim.VillageObjectID]bool{}
	for _, id := range append(slices.Clone(p.water), p.farms...) {
		outlying[id] = true
	}
	for _, id := range sortedActors(b.m.Actors) {
		a := b.m.Actors[id]
		home, work := sim.VillageObjectID(a.HomeStructureID), sim.VillageObjectID(a.WorkStructureID)
		if outlying[work] && slices.Contains(p.houses, home) {
			p.nearWork[home] = work
		}
	}
}

// planMembers finds which building each loose thing belongs to, and the town
// well: the one with the most buildings round it.
func (b *builder) planMembers(p *plan, buildings []sim.VillageObjectID) {
	most := 0
	for _, id := range b.ids {
		o, a := b.m.Objects[id], b.asset(id)
		if o.AttachedTo != "" || a.IsPassage || a.Category == catStructure || p.inField[id] != nil || p.inYard[id] != nil {
			continue
		}
		prop := a.Category == catProp || a.Category == catCamp || a.Category == catSign
		if !prop && (o.OwnerActorID == "" || a.Category == catWater) {
			continue
		}
		reach := memberReach
		if o.HasTag(sim.TagOuthouse) {
			reach = mapW + mapH // it belongs to a building, however far off it stands
		}
		nearest, near, best := sim.VillageObjectID(""), 0, reach+1
		for _, s := range buildings {
			d := b.old[id].Manhattan(b.old[s])
			if d < best {
				nearest, best = s, d
			}
			if d <= 40 {
				near++
			}
		}
		if nearest != "" {
			p.member[id] = nearest
		}
		if a.Category == catProp && isWell(o) && near > most {
			p.well, most = id, near
		}
	}
	delete(p.member, p.well)
}

// showsItsStore reports a thing that shows how full it is (sim/calendar_art.go): a crib.
func showsItsStore(a *sim.Asset) bool {
	for _, s := range a.States {
		if slices.ContainsFunc(s.Tags, func(tag string) bool { return strings.HasPrefix(tag, sim.TagFillPrefix) }) {
			return true
		}
	}
	return false
}

// isWell reports a public source of drink that does not run dry.
func isWell(o *sim.VillageObject) bool {
	if o.OwnerActorID != "" {
		return false
	}
	for _, r := range o.Refreshes {
		if r.Attribute == "thirst" {
			return true
		}
	}
	return false
}
