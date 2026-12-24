package villagegen

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	lotsGate  = sim.VillageObjectID("019d98c9-a0f8-72fc-94b7-208641bcbf13")
	graveGate = sim.VillageObjectID("a04cf6ee-e695-5b68-8de2-ad2c771f1b14")

	graveGrass = 4 // clumps outside the wall, which may step aside for a road
)

// villageWithYards is the starter village with the burying ground and the house lots
// in it, where our own village has them. The starter file is older than both, so they
// are read out of the migrations that made them.
func villageWithYards(t testing.TB) Map {
	t.Helper()
	m := loadVillage(t)
	if m.Objects[lotsGate] != nil || m.Objects[graveGate] != nil {
		t.Fatal("starter.sql has the yards now: use loadVillage in place of villageWithYards")
	}
	read := func(file string) string {
		sql, err := os.ReadFile("../../../migrations/" + file)
		if err != nil {
			t.Fatal(err)
		}
		return string(sql)
	}
	number := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	assets := map[string]sim.AssetID{}
	for id, a := range m.Assets {
		assets[a.Name] = id
	}
	add := func(id, name, x, y string) {
		px, err := strconv.ParseFloat(x, 64)
		if err != nil {
			t.Fatal(err)
		}
		py, err := strconv.ParseFloat(y, 64)
		if err != nil {
			t.Fatal(err)
		}
		if assets[name] == "" {
			t.Fatalf("no asset %q", name)
		}
		o := &sim.VillageObject{ID: sim.VillageObjectID(id), AssetID: assets[name], Pos: sim.WorldPos{X: px, Y: py}}
		m.Objects[o.ID] = o
	}
	at := func(x, y int) int { return cell(sim.VillageTile{X: x, Y: y}.Grid()) }

	graves, lots := read("LLM-1557-burying-ground_up.sql"), read("LLM-1556-house-lots_up.sql")
	for _, a := range regexp.MustCompile(`\('([0-9a-f-]{36})', '([^']+)', '(burying-ground|nature)', (true|false), (\d), (\d), (\d), (\d)\)`).FindAllStringSubmatch(graves, -1) {
		id := sim.AssetID(a[1])
		m.Assets[id] = &sim.Asset{ID: id, Name: a[2], Category: a[3], IsObstacle: a[4] == "true",
			FootprintLeft: number(a[5]), FootprintRight: number(a[6]), FootprintTop: number(a[7]), FootprintBottom: number(a[8])}
		assets[a[2]] = id
	}
	for _, a := range regexp.MustCompile(`\('([0-9a-f-]{36})', '(Survey [^']+)'\)`).FindAllStringSubmatch(lots, -1) {
		id := sim.AssetID(a[1])
		m.Assets[id] = &sim.Asset{ID: id, Name: a[2], Category: catSurvey, IsObstacle: true}
		assets[a[2]] = id
	}

	placed := regexp.MustCompile(`\('([0-9a-f-]{36})', '([^']+)', ([\d.]+), ([\d.]+)\)`)
	for _, sql := range []string{graves, lots} {
		for _, p := range placed.FindAllStringSubmatch(sql, -1) {
			add(p[1], p[2], p[3], p[4])
		}
	}
	add(string(lotsGate), "High Stone Gate", "2512", "755.2")
	name := func(id sim.VillageObjectID, name string, dx, dy int) {
		o := m.Objects[id]
		o.DisplayName, o.LoiterOffsetX, o.LoiterOffsetY = name, &dx, &dy
	}
	name(lotsGate, "House Lots", 0, 4)
	name(graveGate, "Burying Ground", 2, -2)
	stands := regexp.MustCompile(`\('([0-9a-f-]{36})', 'grave-\d+', \d+, (-?\d+)\)`).FindAllStringSubmatch(read("LLM-1563-look-closely_up.sql"), -1)
	for _, s := range stands {
		name(sim.VillageObjectID(s[1]), "", 0, number(s[2]))
	}

	for y := 11; y <= 20; y++ {
		for x := 127; x <= 141; x++ {
			m.Terrain.Data[at(x, y)] = sim.TerrainRoughGrass
		}
	}
	for _, p := range [][2]int{{134, 18}, {134, 19}, {133, 20}, {134, 20}, {133, 21}, {134, 21}} {
		m.Terrain.Data[at(p[0], p[1])] = sim.TerrainDirt
	}
	m.Terrain.Data[at(132, 21)], m.Terrain.Data[at(137, 22)] = sim.TerrainDarkGrass, sim.TerrainDarkGrass
	rows := regexp.MustCompile(`\((\d+), (\d+), (\d+), (?:true|false), (\d)\)`).FindAllStringSubmatch(lots, -1)
	for _, r := range rows {
		for x := number(r[2]); x <= number(r[3]); x++ {
			m.Terrain.Data[at(x, number(r[1]))] = byte(number(r[4]))
		}
	}

	count := map[string]int{}
	for _, o := range m.Objects {
		count[m.Assets[o.AssetID].Category]++
	}
	rough, cleared := yardTiles(m.Terrain.Data)
	if count[catBurying] != 32 || count[catSurvey] != 16 || len(stands) != 14 || rough != 146 || cleared != 193 {
		t.Fatalf("read %d stones, %d stakes, %d standing places, %d and %d tiles out of the migrations",
			count[catBurying], count[catSurvey], len(stands), rough, cleared)
	}
	return m
}

func yardTiles(land []byte) (rough, cleared int) {
	for _, v := range land {
		switch v {
		case sim.TerrainRoughGrass:
			rough++
		case sim.TerrainCleared:
			cleared++
		}
	}
	return rough, cleared
}

// checkYards: each yard is in one piece, the way round it was, on its own ground and no
// other, and the road from the square runs in at its gate.
func checkYards(t *testing.T, m Map, l *Layout) {
	t.Helper()
	roads := roadsFromSquare(m, l)
	for _, y := range []struct {
		category string
		gate     sim.VillageObjectID
		ground   byte
		in       []sim.VillageTile // its own road, from the two tiles before the gate
		no       sim.VillageTile   // beside the gate, where no road comes
	}{
		{catBurying, graveGate, sim.TerrainRoughGrass,
			[]sim.VillageTile{{X: 133, Y: 22}, {X: 134, Y: 22}, {X: 133, Y: 21}, {X: 134, Y: 21}, {X: 134, Y: 18}}, sim.VillageTile{X: 138, Y: 21}},
		{catSurvey, lotsGate, sim.TerrainCleared,
			// Bits of the old way round the moat still lie there on our own map.
			[]sim.VillageTile{{X: 77, Y: 22}, {X: 78, Y: 22}, {X: 77, Y: 23}, {X: 78, Y: 23}, {X: 77, Y: 46}, {X: 78, Y: 46}}, sim.VillageTile{X: 84, Y: 23}},
	} {
		was, is := m.Objects[y.gate].Pos, l.Objects[y.gate]
		dx, dy := is.Tile().X-was.Tile().X, is.Tile().Y-was.Tile().Y
		moved := func(at sim.TilePos) sim.TilePos { return sim.TilePos{X: at.X + dx, Y: at.Y + dy} }
		box := footprint(m.Assets[m.Objects[y.gate].AssetID], was.Tile())
		stray := 0
		for id, o := range m.Objects {
			a := m.Assets[o.AssetID]
			if a.Category != y.category {
				continue
			}
			box = box.around(footprint(a, o.Pos.Tile()))
			to, ok := l.Objects[id]
			if !ok || (sim.WorldPos{X: o.Pos.X + is.X - was.X, Y: o.Pos.Y + is.Y - was.Y}).Dist(to) > 0.001 {
				t.Errorf("seed %d: %s %s left its place in the yard", l.Seed, a.Name, id)
			}
		}
		// Its grass goes along, and nothing of the village comes in.
		here := box.grow(0)
		here.x0, here.x1, here.y0, here.y1 = box.x0+dx, box.x1+dx, box.y0+dy, box.y1+dy
		for id, o := range m.Objects {
			a := m.Assets[o.AssetID]
			to, ok := l.Objects[id]
			if !ok {
				continue // a bridge that the new roads do not need
			}
			if a.Category == catStructure {
				footprint(a, to.Tile()).each(func(n sim.TilePos) {
					if here.has(n) {
						t.Errorf("seed %d: %s stands in the yard of %s", l.Seed, a.Name, y.category)
					}
				})
			}
			if o.AttachedTo == "" && box.has(o.Pos.Tile()) != here.has(to.Tile()) {
				t.Errorf("seed %d: %s was in the yard of %s: %v, is in it: %v", l.Seed, a.Name, y.category, box.has(o.Pos.Tile()), here.has(to.Tile()))
			}
			if a.Category == catNature && !box.has(o.Pos.Tile()) && box.grow(1).has(o.Pos.Tile()) && to.Tile() != moved(o.Pos.Tile()) {
				stray++
			}
		}
		if stray > graveGrass {
			t.Errorf("seed %d: %d clumps of grass left the wall of %s", l.Seed, stray, y.category)
		}
		had, has := 0, 0
		for i, v := range m.Terrain.Data {
			if v == y.ground {
				had++
				if at := moved(sim.TilePos{X: i % mapW, Y: i / mapW}); l.Terrain.Data[cell(at)] != y.ground {
					t.Errorf("seed %d: the ground of %s is gone at %v", l.Seed, y.category, at)
				}
			}
			if l.Terrain.Data[i] == y.ground {
				has++
			}
		}
		if has != had {
			t.Errorf("seed %d: %d tiles of the ground of %s, want %d", l.Seed, has, y.category, had)
		}
		here.grow(clearOfThing).each(func(at sim.TilePos) {
			if l.Terrain.Data[cell(at)] == sim.TerrainThickWoods {
				t.Errorf("seed %d: the woods come up to %s at %v", l.Seed, y.category, at)
			}
		})
		if isRoad(l.Terrain.Data[cell(moved(y.no.Grid()))]) {
			t.Errorf("seed %d: a bit of another road lies in the yard of %s", l.Seed, y.category)
		}
		for _, at := range y.in {
			if !roads[moved(at.Grid())] {
				t.Errorf("seed %d: the road does not run in at the gate of %s", l.Seed, y.category)
				break
			}
		}
	}
}

// Without its gate a yard has no name and nobody is sent there, and it is still whole.
func TestGenerateYardWithoutItsGate(t *testing.T) {
	m := villageWithYards(t)
	delete(m.Objects, lotsGate)
	for seed := uint64(0); seed < 8; seed++ {
		l := mustGenerate(t, m, seed)
		first := sim.VillageObjectID("9852ac45-6555-5f13-98fe-b4d045854dce")
		was, is := m.Objects[first].Pos, l.Objects[first]
		for id, o := range m.Objects {
			if m.Assets[o.AssetID].Category == catSurvey &&
				(sim.WorldPos{X: o.Pos.X + is.X - was.X, Y: o.Pos.Y + is.Y - was.Y}).Dist(l.Objects[id]) > 0.001 {
				t.Errorf("seed %d: stake %s left its lot", seed, id)
			}
		}
		if _, cleared := yardTiles(l.Terrain.Data); cleared != 193 {
			t.Errorf("seed %d: %d tiles of cleared ground, want 193", seed, cleared)
		}
	}
}

// A village without the yards has none of their ground, and one gravestone that somebody
// put down for looks makes no yard.
func TestGenerateNoYards(t *testing.T) {
	m := villageWithYards(t)
	for id, o := range m.Objects {
		if c := m.Assets[o.AssetID].Category; id == lotsGate || c == catSurvey || c == catBurying {
			delete(m.Objects, id)
		}
	}
	stone := *villageWithYards(t).Objects[graveGate]
	stone.DisplayName = ""
	m.Objects[stone.ID] = &stone
	for seed := uint64(0); seed < 4; seed++ {
		if rough, cleared := yardTiles(mustGenerate(t, m, seed).Terrain.Data); rough+cleared > 0 {
			t.Errorf("seed %d: %d tiles of rough grass and %d of cleared ground left behind", seed, rough, cleared)
		}
	}
}

// The gate of the lots is a piece of fence, and it is not taken into a pen beside it.
func TestGenerateYardGateBesideAPen(t *testing.T) {
	m := villageWithYards(t)
	var fence sim.VillageObject
	for _, id := range slices.Sorted(maps.Keys(m.Objects)) {
		if o := m.Objects[id]; id != lotsGate && m.Assets[o.AssetID].Category == catFence {
			fence = *o
			break
		}
	}
	for i := range minField {
		o := fence
		o.ID = sim.VillageObjectID(fmt.Sprint("pen-", i))
		o.Pos = sim.VillageTile{X: 79 + i, Y: 22}.Grid().Center()
		m.Objects[o.ID] = &o
	}
	for seed := uint64(0); seed < 8; seed++ {
		checkYards(t, m, mustGenerate(t, m, seed))
	}
}

// A yard that nobody can walk into is no yard: there is no village with one.
func TestGenerateRefusesAShutYard(t *testing.T) {
	m := villageWithYards(t)
	for _, x := range []int{134, 135} {
		o := *m.Objects[graveGate]
		o.ID, o.DisplayName, o.LoiterOffsetX, o.LoiterOffsetY = sim.VillageObjectID(fmt.Sprint("shut-", x)), "", nil, nil
		o.Pos = sim.VillageTile{X: x, Y: 21}.Grid().Center()
		m.Objects[o.ID] = &o
	}
	if _, err := Generate(m, 1); !errors.Is(err, errLayout) || !strings.Contains(err.Error(), "no way to") {
		t.Errorf("err = %v, want no way in", err)
	}
}

// What belongs to a yard is found whole: ground that runs on past the stakes, all of a
// solid thing that stands half outside, and a path that the gate stands beside. A yard
// inside the box of another keeps its own pieces.
func TestPlanYards(t *testing.T) {
	m := villageWithYards(t)
	at := func(x, y int) sim.TilePos { return sim.VillageTile{X: x, Y: y}.Grid() }
	for x := 88; x <= 92; x++ {
		m.Terrain.Data[cell(at(x, 30))] = sim.TerrainCleared
	}
	m.Terrain.Data[cell(at(133, 21))] = sim.TerrainDarkGrass // under the gate stone
	m.Assets["wide"] = &sim.Asset{ID: "wide", Name: "Log", Category: catTree, IsObstacle: true, FootprintLeft: 6}
	m.Objects["log"] = &sim.VillageObject{ID: "log", AssetID: "wide", Pos: at(70, 37).Center()}
	var stake sim.AssetID
	for id, a := range m.Assets {
		if a.Category == catSurvey {
			stake = id
		}
	}
	for i := range minField {
		id := sim.VillageObjectID(fmt.Sprint("stake-", i))
		m.Objects[id] = &sim.VillageObject{ID: id, AssetID: stake, Pos: at(128+i, 16).Center()}
	}

	plan := newBuilder(m, 1, 0).makePlan()
	if len(plan.yards) != 3 {
		t.Fatalf("%d yards, want 3", len(plan.yards))
	}
	graves, lots := plan.inYard[graveGate], plan.inYard[lotsGate]
	if graves == nil || lots == nil || graves.gate != graveGate || lots.gate != lotsGate {
		t.Fatal("a yard has lost its gate")
	}
	if lots.ground[at(92, 30)] != sim.TerrainCleared {
		t.Error("the ground past the stakes is left behind")
	}
	if !lots.from.has(at(64, 37)) || plan.inYard["log"] != lots {
		t.Error("a thing in the yard has no ground kept for all of it")
	}
	if !isRoad(graves.ground[at(134, 18)]) {
		t.Error("the path beside the gate stone is left behind")
	}
	for id, o := range m.Objects {
		if c := m.Assets[o.AssetID].Category; c == catBurying || c == catSurvey {
			if y := plan.inYard[id]; y == nil || y.kind.category != c || !slices.Contains(y.objects, id) {
				t.Errorf("%s is not with the other pieces of its yard", id)
			}
		}
	}
}
