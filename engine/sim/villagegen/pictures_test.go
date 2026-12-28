package villagegen

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// withSolidProps makes the small props solid that the starter village lets people walk
// through.
func withSolidProps(m Map) Map {
	for _, a := range m.Assets {
		for _, name := range []string{"Crate", "Lamp Post", "Torch", "Wood Pile", "Wood Shelter", "Bloomery Woodpile"} {
			if strings.HasPrefix(a.Name, name) {
				a.IsObstacle = true
			}
		}
	}
	return m
}

// checkSight checks what a player sees of the layout and the walk grid does not know:
// what the pictures hide, and which ground is drawn under a thing's foot.
func checkSight(t *testing.T, m Map, l *Layout) {
	t.Helper()
	type thing struct {
		*sim.Asset
		id   sim.VillageObjectID
		at   sim.WorldPos
		seen box
	}
	var things, buildings, bridges []thing
	var well thing
	for id, pos := range l.Objects {
		o := m.Objects[id]
		a := m.Assets[o.AssetID]
		if o.AttachedTo != "" {
			continue
		}
		this := thing{a, id, pos, picture(o, a, pos)}
		switch {
		case a.IsPassage:
			bridges = append(bridges, this)
		case a.Category == catStructure:
			buildings = append(buildings, this)
		default:
			things = append(things, this)
		}
		if a.Name == "Well (Roofed)" {
			well = this
		}
	}
	for _, pos := range l.NewBridges {
		bridges = append(bridges, thing{Asset: m.Assets[m.Objects[l.BridgeLike].AssetID], at: pos})
	}
	if well.Asset == nil || well.seen.area() == 0 {
		t.Fatalf("seed %d: no well, or no picture of it", l.Seed)
	}

	// The client draws the stored tile at half a tile up and left of a point.
	drawn := func(x, y float64) byte {
		return l.Terrain.Data[cell(sim.WorldPos{X: x - 16, Y: y - 16}.Tile())]
	}

	moved := func(id sim.VillageObjectID) sim.WorldPos {
		return sim.WorldPos{X: l.Objects[id].X - m.Objects[id].Pos.X, Y: l.Objects[id].Y - m.Objects[id].Pos.Y}
	}
	inYard := func(id sim.VillageObjectID) bool {
		return moved(id).Dist(moved(lotsGate)) < 0.001 || moved(id).Dist(moved(graveGate)) < 0.001
	}

	decks := map[sim.TilePos]bool{}
	for _, b := range bridges {
		footprint(b.Asset, b.at.Tile()).each(func(n sim.TilePos) { decks[n] = true })
	}
	hidden := map[sim.VillageObjectID]float64{}
	for _, th := range things {
		if th.Category != catWater {
			footprint(th.Asset, th.at.Tile()).each(func(n sim.TilePos) {
				if decks[n] {
					t.Errorf("seed %d: %s stands on a bridge", l.Seed, th.Name)
				}
			})
		}
		if th.Category == catTree && !inYard(th.id) {
			c := crown(th.seen)
			if c.overlap(well.seen) > 0 {
				t.Errorf("seed %d: %s hides the town well", l.Seed, th.Name)
			}
			for _, b := range buildings {
				if th.at.Y > b.at.Y {
					hidden[b.id] += c.overlap(b.seen) / b.seen.area()
				}
			}
		}
		for _, b := range buildings {
			if b.DoorOffsetX == nil || th.Category != catProp && th.Category != catSign {
				continue
			}
			door := b.at.Tile().Add(sim.TileOffset{DX: *b.DoorOffsetX, DY: *b.DoorOffsetY}).Origin()
			if th.seen.overlap(box{door.X, door.Y - 32, door.X + 32, door.Y + 16}) > 0 {
				t.Errorf("seed %d: %s stands before the door of %s", l.Seed, th.Name, b.Name)
			}
		}
		// A gate belongs in its lane, a crop or a farmer's bush on its soil, the well on
		// its cobbles, and what stands in a yard where it stood before.
		planted := th.Category == catBush && m.Objects[th.id].OwnerActorID != ""
		if !planted && th.id != well.id && !inYard(th.id) && !slices.Contains([]string{catFence, catCrops, catBurying, catSurvey, catWater}, th.Category) {
			if v := drawn(th.at.X, th.at.Y); isRoad(v) || isWater(v) {
				t.Errorf("seed %d: %s is seen standing on ground %d", l.Seed, th.Name, v)
			}
		}
		if m.Objects[th.id].HasTag(sim.TagOuthouse) {
			steps := mapW + mapH
			for _, b := range buildings {
				steps = min(steps, th.at.Tile().Manhattan(b.at.Tile()))
			}
			if steps > memberReach {
				t.Errorf("seed %d: an outhouse stands %d steps from every building", l.Seed, steps)
			}
		}
	}
	for _, b := range buildings {
		if hidden[b.id] > mostHidden+1e-9 {
			t.Errorf("seed %d: trees hide %.0f%% of %s", l.Seed, 100*hidden[b.id], b.Name)
		}
	}
	for _, b := range bridges {
		deck := footprint(b.Asset, b.at.Tile())
		west, east := sim.TilePos{X: deck.x0, Y: deck.y0}.Origin(), sim.TilePos{X: deck.x1 + 1, Y: deck.y1 + 1}.Origin()
		for y := west.Y + 1; y < east.Y; y += 4 {
			if isWater(drawn(west.X-4, y)) || isWater(drawn(east.X+4, y)) {
				t.Errorf("seed %d: a bridge ends over water", l.Seed)
				break
			}
		}
		// The road is drawn from half a tile into its first tile, so it must begin under
		// the deck's east end to meet the planks.
		meets := false
		for y := deck.y0; y <= deck.y1; y++ {
			at := cell(sim.TilePos{X: deck.x1, Y: y})
			meets = meets || isRoad(l.Terrain.Data[at]) && isRoad(l.Terrain.Data[at+1])
		}
		if !meets {
			t.Errorf("seed %d: the road does not come up to a bridge", l.Seed)
		}
	}
}

// Past the edge of the map the client repeats the last tile, for each tile of a wide
// thing by itself.
func TestDrawnTileAtTheEdge(t *testing.T) {
	first := sim.TilePos{X: west, Y: north}
	corner := first.Origin()
	for _, c := range []struct {
		dx, dy float64
		want   sim.TilePos
	}{
		{10, 10, first},
		{42, 10, first},
		{10, 42, first},
		{42 + 10, 42 + 10, sim.TilePos{X: west + 1, Y: north + 1}},
	} {
		if got := drawnTile(sim.WorldPos{X: corner.X + c.dx, Y: corner.Y + c.dy}); got != c.want {
			t.Errorf("%v from the corner: tile %v is drawn, want %v", c, got, c.want)
		}
	}
}

// theOuthouse is one of the outhouses of the starter village.
func theOuthouse(t *testing.T, m Map) *sim.VillageObject {
	t.Helper()
	for _, id := range newBuilder(m, 1, 0).ids {
		if m.Objects[id].HasTag(sim.TagOuthouse) {
			return m.Objects[id]
		}
	}
	t.Fatal("the starter village has no outhouse")
	return nil
}

// An outhouse comes along with its building from any distance.
func TestGenerateFarOuthouse(t *testing.T) {
	m := loadVillage(t)
	far := theOuthouse(t, m)
	far.Pos = sim.TilePos{X: west + 20, Y: south - 19}.Center()
	least := mapW + mapH
	for _, o := range m.Objects {
		if m.Assets[o.AssetID].Category == catStructure && o.AttachedTo == "" {
			least = min(least, o.Pos.Tile().Manhattan(far.Pos.Tile()))
		}
	}
	if least <= 2*memberReach {
		t.Fatalf("the outhouse is only %d steps from a building, so this tests nothing", least)
	}
	for seed := uint64(0); seed < 4; seed++ {
		l := mustGenerate(t, m, seed)
		steps := mapW + mapH
		for id, pos := range l.Objects {
			if m.Assets[m.Objects[id].AssetID].Category == catStructure && m.Objects[id].AttachedTo == "" {
				steps = min(steps, pos.Tile().Manhattan(l.Objects[far.ID].Tile()))
			}
		}
		if steps > memberReach {
			t.Errorf("seed %d: the outhouse stands %d steps from every building", seed, steps)
		}
	}
}

// With no ground near its building for the outhouse the layout is drawn again: it is
// not put elsewhere.
func TestPlaceLooseNoGroundForTheOuthouse(t *testing.T) {
	m := loadVillage(t)
	id := theOuthouse(t, m).ID
	b := newBuilder(m, 1, 0)
	b.plan = b.makePlan()
	b.prepareLand()
	b.findCrossings()
	if err := errors.Join(b.placeAll(), b.layRoads()); err != nil {
		t.Fatal(err)
	}
	at := b.at[b.plan.member[id]]
	rect{at.X, at.Y, at.X, at.Y}.grow(memberReach).each(func(n sim.TilePos) { b.solid[cell(n)] = true })
	if err := b.placeLoose(); !errors.Is(err, errLayout) || !strings.Contains(err.Error(), string(id)) {
		t.Errorf("the outhouse has no ground, and the error is %v", err)
	}
}

// An asset without a picture, as in a village made for a test, hides nothing.
func TestPictureOfNothing(t *testing.T) {
	if p := picture(&sim.VillageObject{}, &sim.Asset{RenderScale: 2}, sim.WorldPos{X: 5, Y: 5}); p.area() != 0 {
		t.Errorf("an asset without states has the picture %v", p)
	}
	if d := doorway(&sim.Asset{}, sim.TilePos{X: 3, Y: 3}); d.area() != 0 {
		t.Errorf("a building without a door has the doorway %v", d)
	}
}

// The crowns before a building may hide a little of it together, not a little each.
func TestSceneryCountsAllCrowns(t *testing.T) {
	house := &facade{picture: box{0, 0, 200, 100}, foot: 80}
	s := &scenery{buildings: []*facade{house}}
	tree := &sim.Asset{Category: catTree, AnchorX: 0.5, AnchorY: 1, RenderScale: 1,
		States: []sim.AssetState{{SrcW: 100, SrcH: 100}}}
	o := &sim.VillageObject{}
	// The crown is 70 wide, and starts 95 above the foot: 15 of it lie on the house.
	if at := (sim.WorldPos{X: 50, Y: 180}); !s.leaves(o, tree, at) {
		t.Fatal("one tree with its tips before the house is refused")
	} else {
		s.add(o, tree, at)
	}
	if s.leaves(o, tree, sim.WorldPos{X: 150, Y: 180}) {
		t.Error("a second tree hides more than may be hidden")
	}
	if !s.leaves(o, tree, sim.WorldPos{X: 150, Y: 80}) {
		t.Error("a tree behind the house is refused")
	}
}
