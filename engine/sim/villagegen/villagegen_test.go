package villagegen

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// loadVillage reads testdata/village.json: our village's map on 2026-12-23,
// without its players and its bought art.
func loadVillage(t testing.TB) Map {
	t.Helper()
	raw, err := os.ReadFile("testdata/village.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Terrain []string
		Assets  []struct {
			ID, Name, Category string
			Footprint          [4]int // left, top, right, bottom
			Door               *[2]int
			Obstacle, Passage  bool
		}
		Objects []struct {
			ID, Asset, Owner string
			X, Y             float64
			Loiter           *[2]int
			Tags, Refreshes  []string
		}
		Actors []struct {
			ID, Inside, Home, Work string
			X, Y                   int
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	m := Map{
		Terrain: &sim.Terrain{},
		Assets:  map[sim.AssetID]*sim.Asset{},
		Objects: map[sim.VillageObjectID]*sim.VillageObject{},
		Actors:  map[sim.ActorID]*sim.Actor{},
	}
	for _, row := range doc.Terrain {
		for _, c := range row {
			m.Terrain.Data = append(m.Terrain.Data, byte(c-'0'))
		}
	}
	for _, a := range doc.Assets {
		s := &sim.Asset{
			ID: sim.AssetID(a.ID), Name: a.Name, Category: a.Category,
			FootprintLeft: a.Footprint[0], FootprintTop: a.Footprint[1],
			FootprintRight: a.Footprint[2], FootprintBottom: a.Footprint[3],
			IsObstacle: a.Obstacle, IsPassage: a.Passage,
		}
		if a.Door != nil {
			s.DoorOffsetX, s.DoorOffsetY = &a.Door[0], &a.Door[1]
		}
		m.Assets[s.ID] = s
	}
	for _, o := range doc.Objects {
		v := &sim.VillageObject{
			ID: sim.VillageObjectID(o.ID), AssetID: sim.AssetID(o.Asset),
			Pos: sim.WorldPos{X: o.X, Y: o.Y}, Tags: o.Tags, OwnerActorID: sim.ActorID(o.Owner),
		}
		if o.Loiter != nil {
			v.LoiterOffsetX, v.LoiterOffsetY = &o.Loiter[0], &o.Loiter[1]
		}
		for _, r := range o.Refreshes {
			v.Refreshes = append(v.Refreshes, &sim.ObjectRefresh{Attribute: sim.NeedKey(r)})
		}
		m.Objects[v.ID] = v
	}
	for _, a := range doc.Actors {
		m.Actors[sim.ActorID(a.ID)] = &sim.Actor{
			ID: sim.ActorID(a.ID), Pos: sim.TilePos{X: a.X, Y: a.Y},
			InsideStructureID: sim.StructureID(a.Inside),
			HomeStructureID:   sim.StructureID(a.Home), WorkStructureID: sim.StructureID(a.Work),
		}
	}
	return m
}

func mustGenerate(t testing.TB, m Map, seed uint64) *Layout {
	t.Helper()
	l, err := Generate(m, seed)
	if err != nil {
		t.Fatalf("seed %d: %v", seed, err)
	}
	return l
}

// Every seed gives a village that works. Generate has checked each one with the
// engine's walk grid, so a seed that cannot be laid out is an error here.
func TestGenerateManySeeds(t *testing.T) {
	seeds := 200
	if testing.Short() {
		seeds = 20
	}
	m := loadVillage(t)
	layouts := make([]*Layout, seeds)
	t.Run("seeds", func(t *testing.T) {
		const parts = 8
		for part := 0; part < parts; part++ {
			t.Run("", func(t *testing.T) {
				t.Parallel()
				for seed := part; seed < seeds; seed += parts {
					layouts[seed] = mustGenerate(t, m, uint64(seed))
					checkLayout(t, m, layouts[seed])
				}
			})
		}
	})
	if t.Failed() {
		return
	}
	squares := map[sim.TilePos]bool{}
	attempts := 0
	for _, l := range layouts {
		squares[l.Square] = true
		attempts += l.Attempt + 1
	}
	t.Logf("%d seeds took %d attempts", seeds, attempts)
	if len(squares) < seeds*3/4 {
		t.Errorf("%d seeds gave only %d different squares", seeds, len(squares))
	}
	if attempts > seeds*3 {
		t.Errorf("%d seeds took %d attempts: the rules leave too little room", seeds, attempts)
	}
}

// checkLayout checks what the walk grid does not.
func checkLayout(t *testing.T, m Map, l *Layout) {
	t.Helper()
	if len(l.Objects)+len(l.Removed) != len(m.Objects) || len(l.Actors) != len(m.Actors) {
		t.Fatalf("seed %d: %d objects and %d removed of %d, %d actors of %d",
			l.Seed, len(l.Objects), len(l.Removed), len(m.Objects), len(l.Actors), len(m.Actors))
	}
	owner := map[sim.TilePos]sim.VillageObjectID{}
	for id, pos := range l.Objects {
		a := m.Assets[m.Objects[id].AssetID]
		if a.Category != catStructure {
			continue
		}
		footprint(a, pos.Tile()).each(func(n sim.TilePos) {
			if other, ok := owner[n]; ok {
				t.Errorf("seed %d: %s and %s stand on the same tile", l.Seed, id, other)
			}
			owner[n] = id
			if v := l.Terrain.Data[cell(n)]; isWater(v) {
				t.Errorf("seed %d: %s stands in water", l.Seed, a.Name)
			}
		})
	}
	for id, pos := range l.Objects {
		o := m.Objects[id]
		a := m.Assets[o.AssetID]
		if a.Category == catStructure || a.IsPassage {
			continue
		}
		at := pos.Tile()
		if _, ok := owner[at]; ok {
			t.Errorf("seed %d: %s stands in a building", l.Seed, a.Name)
		}
		if a.IsObstacle && l.Terrain.Data[cell(at)] == sim.TerrainDirt {
			t.Errorf("seed %d: %s stands on a road or a field", l.Seed, a.Name)
		}
		wasWater := isWater(m.Terrain.Data[cell(o.Pos.Tile())])
		if isWater(l.Terrain.Data[cell(at)]) && !wasWater {
			t.Errorf("seed %d: %s went into the water", l.Seed, a.Name)
		}
	}
	// The roads are one network, and every building is on it.
	roads := roadsFromSquare(m, l)
	for id, pos := range l.Objects {
		o := m.Objects[id]
		a := m.Assets[o.AssetID]
		if a.Category != catStructure {
			continue
		}
		dx, dy := sim.EffectiveLoiterOffset(o, a)
		pin := pos.Tile().Add(sim.TileOffset{DX: dx, DY: dy})
		if !roads[pin] {
			t.Errorf("seed %d: no road comes to %s", l.Seed, a.Name)
		}
	}
	for id, at := range l.Actors {
		was := isWater(m.Terrain.Data[cell(m.Actors[id].Pos)])
		if now := isWater(l.Terrain.Data[cell(at)]); now != was {
			t.Errorf("seed %d: actor %s was on water: %v, is on water: %v", l.Seed, id, was, now)
		}
		if s := m.Actors[id].InsideStructureID; s != "" && owner[at] != sim.VillageObjectID(s) {
			t.Errorf("seed %d: actor %s is inside %s but stands at %v", l.Seed, id, s, at)
		}
	}
}

// roadsFromSquare is every road tile joined to the square by road and bridge.
func roadsFromSquare(m Map, l *Layout) map[sim.TilePos]bool {
	deck := map[sim.TilePos]bool{}
	bridge := func(a *sim.Asset, pos sim.WorldPos) {
		footprint(a, pos.Tile()).each(func(n sim.TilePos) { deck[n] = true })
	}
	for id, pos := range l.Objects {
		if a := m.Assets[m.Objects[id].AssetID]; a.IsPassage {
			bridge(a, pos)
		}
	}
	for _, pos := range l.NewBridges {
		bridge(m.Assets[m.Objects[l.BridgeLike].AssetID], pos)
	}
	seen := map[sim.TilePos]bool{l.Square: true}
	queue := []sim.TilePos{l.Square}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, d := range fourWays {
			n := at.Add(d)
			if inMap(n) && !seen[n] && (deck[n] || isRoad(l.Terrain.Data[cell(n)])) {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return seen
}

func TestGenerateSameSeedSameVillage(t *testing.T) {
	m := loadVillage(t)
	a, b := mustGenerate(t, m, 7), mustGenerate(t, m, 7)
	if !reflect.DeepEqual(a, b) {
		t.Error("two runs of one seed differ")
	}
	if reflect.DeepEqual(a.Terrain.Data, mustGenerate(t, m, 8).Terrain.Data) {
		t.Error("two seeds give the same land")
	}
}

// Generate reads the map and leaves it alone.
func TestGenerateKeepsItsInput(t *testing.T) {
	m, fresh := loadVillage(t), loadVillage(t)
	mustGenerate(t, m, 3)
	if !reflect.DeepEqual(m, fresh) {
		t.Error("Generate changed the map it was given")
	}
}

func TestGenerateRefusesBadMaps(t *testing.T) {
	m := loadVillage(t)
	if _, err := Generate(Map{Assets: m.Assets, Objects: m.Objects}, 1); err == nil {
		t.Error("no error for a map without terrain")
	}
	m.Objects["lost"] = &sim.VillageObject{ID: "lost", AssetID: "none"}
	if _, err := Generate(m, 1); err == nil {
		t.Error("no error for an object with an unknown asset")
	}
}

// What is attached to an object goes with it, on a bridge too, and leaves with a
// bridge that is gone.
func TestGenerateOverlays(t *testing.T) {
	m := loadVillage(t)
	lamps := map[sim.VillageObjectID]sim.VillageObjectID{}
	for id, o := range m.Objects {
		if a := m.Assets[o.AssetID]; a.IsPassage || a.Category == catStructure {
			lamps["lamp-"+id] = id
		}
	}
	for lamp, on := range lamps {
		o := *m.Objects[on]
		o.ID, o.AttachedTo, o.Tags = lamp, on, nil
		o.Pos.X += 20
		m.Objects[lamp] = &o
	}
	removed := 0
	for seed := uint64(0); seed < 10; seed++ {
		l := mustGenerate(t, m, seed)
		for lamp, on := range lamps {
			to, ok := l.Objects[on]
			at, lit := l.Objects[lamp]
			if ok != lit {
				t.Errorf("seed %d: object kept: %v, its lamp kept: %v", seed, ok, lit)
			}
			if ok && (sim.WorldPos{X: to.X + 20, Y: to.Y}).Dist(at) > 0.001 {
				t.Errorf("seed %d: the lamp is at %v, its object at %v", seed, at, to)
			}
			if !ok {
				removed++
				if slices.Index(l.Removed, lamp) > slices.Index(l.Removed, on) || !slices.Contains(l.Removed, lamp) {
					t.Errorf("seed %d: the lamp must be deleted before its bridge: %v", seed, l.Removed)
				}
			}
		}
	}
	if removed == 0 {
		t.Error("no seed removed a bridge, so that case was not tested")
	}
}

// A bridge moves, and whoever stood on it is not left in the river.
func TestGeneratePeopleOnBridges(t *testing.T) {
	m := loadVillage(t)
	var people []sim.ActorID
	for id, o := range m.Objects {
		if m.Assets[o.AssetID].IsPassage {
			p := sim.ActorID("on-" + id)
			m.Actors[p] = &sim.Actor{ID: p, Pos: o.Pos.Tile()}
			people = append(people, p)
		}
	}
	for seed := uint64(0); seed < 10; seed++ {
		l := mustGenerate(t, m, seed)
		objects := map[sim.VillageObjectID]*sim.VillageObject{}
		for id, pos := range l.Objects {
			o := *m.Objects[id]
			o.Pos = pos
			objects[id] = &o
		}
		for i, pos := range l.NewBridges {
			o := *m.Objects[l.BridgeLike]
			o.Pos = pos
			objects[sim.VillageObjectID(rune('a'+i))] = &o
		}
		grid, err := sim.NewWalkGrid(l.Terrain, m.Assets, objects)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range people {
			if at := l.Actors[p]; !grid.CanWalk(at.X, at.Y) {
				t.Errorf("seed %d: %s is at %v, where nobody can walk", seed, p, at)
			}
		}
	}
}
