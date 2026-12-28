package villagegen

import (
	"encoding/hex"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/starterfile"
)

// onWiderMap puts the starter village's 220x180 tiles into the land that
// migrations/LLM-1526b-wider-map_up.sql draws round them.
func onWiderMap(t testing.TB, old []byte) []byte {
	t.Helper()
	sql, err := os.ReadFile("../../../migrations/LLM-1526b-wider-map_up.sql")
	if err != nil {
		t.Fatal(err)
	}
	rows := regexp.MustCompile(`(?m)^ {8}'([1-6]{260}|[1-6]{40})',?$`).FindAllSubmatch(sql, -1)
	if len(rows) != mapH || len(old) != 220*180 {
		t.Fatalf("%d rows of new land for %d old tiles", len(rows), len(old))
	}
	var land []byte
	for y, row := range rows {
		for _, digit := range row[1] {
			land = append(land, digit-'0')
		}
		if y >= mapH-180 {
			land = append(land, old[(y-mapH+180)*220:][:220]...)
		}
	}
	return land
}

// loadVillage reads the starter village that a new install is laid out from,
// migrations/starter.sql.
func loadVillage(t testing.TB) Map {
	t.Helper()
	raw, err := os.ReadFile("../../../migrations/starter.sql")
	if err != nil {
		t.Fatal(err)
	}
	file := string(raw)
	number := func(s string) float64 {
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	whole := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	truth := func(s string) bool {
		if s != "true" && s != "false" {
			t.Fatalf("%q is not true or false", s)
		}
		return s == "true"
	}
	offset := func(s string, ok bool) *int {
		if !ok {
			return nil
		}
		n := whole(s)
		return &n
	}
	old := false
	m := Map{
		Terrain: &sim.Terrain{Area: sim.StartArea()},
		Assets:  map[sim.AssetID]*sim.Asset{},
		Objects: map[sim.VillageObjectID]*sim.VillageObject{},
		Actors:  map[sim.ActorID]*sim.Actor{},
	}
	for _, row := range starterfile.Rows(t, file, "village_terrain") {
		if m.Terrain.Data, err = hex.DecodeString(row["data"]); err != nil {
			t.Fatal(err)
		}
		if row["width"] == "220" {
			m.Terrain.Data = onWiderMap(t, m.Terrain.Data)
			row["width"], row["height"], old = "260", "204", true
		}
		if whole(row["width"]) != mapW || whole(row["height"]) != mapH || len(m.Terrain.Data) != mapW*mapH {
			t.Fatalf("the land is %s x %s with %d tiles", row["width"], row["height"], len(m.Terrain.Data))
		}
	}
	for _, row := range starterfile.Rows(t, file, "asset") {
		a := &sim.Asset{
			ID: sim.AssetID(row["id"]), Name: row["name"], Category: row["category"],
			FootprintLeft: whole(row["footprint_left"]), FootprintRight: whole(row["footprint_right"]),
			FootprintTop: whole(row["footprint_top"]), FootprintBottom: whole(row["footprint_bottom"]),
			IsObstacle: truth(row["is_obstacle"]), IsPassage: truth(row["is_passage"]),
			AnchorX: number(row["anchor_x"]), AnchorY: number(row["anchor_y"]), RenderScale: number(row["render_scale"]),
		}
		x, hasX := row["door_offset_x"]
		y, hasY := row["door_offset_y"]
		a.DoorOffsetX, a.DoorOffsetY = offset(x, hasX), offset(y, hasY)
		m.Assets[a.ID] = a
	}
	for _, row := range starterfile.Rows(t, file, "asset_state") {
		a := m.Assets[sim.AssetID(row["asset_id"])]
		a.States = append(a.States, sim.AssetState{State: row["state"], SrcW: whole(row["src_w"]), SrcH: whole(row["src_h"])})
	}
	for _, row := range starterfile.Rows(t, file, "village_object") {
		o := &sim.VillageObject{
			ID: sim.VillageObjectID(row["id"]), AssetID: sim.AssetID(row["asset_id"]),
			DisplayName: row["display_name"], CurrentState: row["current_state"], Pos: sim.WorldPos{X: number(row["x"]), Y: number(row["y"])},
			AttachedTo: sim.VillageObjectID(row["attached_to"]), OwnerActorID: sim.ActorID(row["owner_actor_id"]),
		}
		if strings.ContainsAny(row["tags"], `"\`) {
			t.Fatalf("this test cannot read the tags %s", row["tags"])
		}
		if tags := strings.Trim(row["tags"], "{}"); tags != "" {
			o.Tags = strings.Split(tags, ",")
		}
		x, hasX := row["loiter_offset_x"]
		y, hasY := row["loiter_offset_y"]
		o.LoiterOffsetX, o.LoiterOffsetY = offset(x, hasX), offset(y, hasY)
		m.Objects[o.ID] = o
	}
	for _, row := range starterfile.Rows(t, file, "object_refresh") {
		o := m.Objects[sim.VillageObjectID(row["object_id"])]
		o.Refreshes = append(o.Refreshes, &sim.ObjectRefresh{Attribute: sim.NeedKey(row["attribute"])})
	}
	for _, row := range starterfile.Rows(t, file, "actor") {
		at := sim.VillageTile{X: whole(row["current_x"]), Y: whole(row["current_y"])}
		if old {
			// The file is from before LLM-1526, whose migrations a new install runs on it:
			// it has the narrower land and counts the actors' tiles from its corner.
			at.X, at.Y = at.X-60, at.Y-112
		}
		a := &sim.Actor{
			ID: sim.ActorID(row["id"]), Pos: at.Grid(),
			InsideStructureID: sim.StructureID(row["inside_structure_id"]),
			HomeStructureID:   sim.StructureID(row["home_structure_id"]), WorkStructureID: sim.StructureID(row["work_structure_id"]),
		}
		m.Actors[a.ID] = a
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
	// Every other seed has crates, lamps, torches and wood piles that nobody can walk
	// through (LLM-1579).
	villages := [2]Map{villageWithYards(t), withSolidProps(villageWithYards(t))}
	layouts := make([]*Layout, seeds)
	t.Run("seeds", func(t *testing.T) {
		const parts = 8
		for part := 0; part < parts; part++ {
			t.Run("", func(t *testing.T) {
				t.Parallel()
				for seed := part; seed < seeds; seed += parts {
					m := villages[seed/parts%2]
					layouts[seed] = mustGenerate(t, m, uint64(seed))
					checkLayout(t, m, layouts[seed])
					checkYards(t, m, layouts[seed])
					checkSight(t, m, layouts[seed])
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
		// A crop belongs on the soil of its field, which no road crosses, and a gate
		// stone at the end of its yard's own path.
		if a.IsObstacle && a.Category != catCrops && a.Category != catBurying && l.Terrain.Data[cell(at)] == sim.TerrainDirt {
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

// Thick woods close the edge of the map. Only roads and water lead through, with the
// verge that belongs to them, and the woods keep off whatever stands in the village.
func TestGenerateWoods(t *testing.T) {
	m := villageWithYards(t)
	for seed := uint64(0); seed < 12; seed++ {
		l := mustGenerate(t, m, seed)
		land := l.Terrain.Data
		near := func(at sim.TilePos, reach int, is func(byte) bool) bool {
			found := false
			rect{at.X, at.Y, at.X, at.Y}.grow(reach).each(func(n sim.TilePos) {
				found = found || inMap(n) && is(land[cell(n)])
			})
			return found
		}
		woods, bare := 0, 0
		for i, v := range land {
			at := sim.TilePos{X: i % mapW, Y: i / mapW}
			if v == sim.TerrainThickWoods {
				woods++
				continue
			}
			if fromEdge(at) == 0 && !isRoad(v) && !near(at, clearOfWater, isWater) {
				bare++
			}
		}
		if share := float64(woods) / (mapW * mapH); share < 0.08 || share > 0.35 {
			t.Errorf("seed %d: woods on %.0f%% of the map", seed, share*100)
		}
		if bare > 0 {
			t.Errorf("seed %d: %d tiles of open grass at the edge of the map", seed, bare)
		}
		for id, pos := range l.Objects {
			a := m.Assets[m.Objects[id].AssetID]
			if a.Category == catWater {
				continue
			}
			footprint(a, pos.Tile()).grow(clearOfThing).each(func(n sim.TilePos) {
				if inMap(n) && land[cell(n)] == sim.TerrainThickWoods {
					t.Errorf("seed %d: the woods come up to %s", seed, a.Name)
				}
			})
		}
	}
}

// The woods of the village that is laid out anew do not stay where they stood: only the
// new layout says where they grow.
func TestGenerateTakesTheOldWoodsUp(t *testing.T) {
	m := loadVillage(t)
	plain := mustGenerate(t, m, 5)
	for y := range mapH {
		for x := range 40 {
			if i := y*mapW + x; m.Terrain.Data[i] == sim.TerrainDarkGrass {
				m.Terrain.Data[i] = sim.TerrainThickWoods
			}
		}
	}
	if !reflect.DeepEqual(plain.Terrain.Data, mustGenerate(t, m, 5).Terrain.Data) {
		t.Error("woods on the old map change the new layout")
	}
}
