package sim_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

const moses sim.ActorID = "moses"

// oldCorn is the id of the field that placeOldCorn makes.
const oldCorn = "old"

func intOf(n int) *int { return &n }

// fieldAssets is the part of the catalog that fields use, with the footprints of the real one.
func fieldAssets() map[sim.AssetID]*sim.Asset {
	zigzag := zigzagTestAsset()
	zigzag.ID = sim.AssetZigzagFence
	gate := gateTestAsset()
	gate.ID, gate.FootprintLeft, gate.FootprintRight = sim.AssetFenceGate, 2, 1
	assets := map[sim.AssetID]*sim.Asset{
		zigzag.ID: zigzag, gate.ID: gate, fenceTestAssetID: fenceTestAsset(),
		"house": {ID: "house", Name: "House", Category: "structure", DefaultState: "default", IsObstacle: true, AnchorX: 0.5, AnchorY: 0.85,
			FootprintLeft: 1, FootprintRight: 1, FootprintTop: 1, DoorOffsetX: intOf(0), DoorOffsetY: intOf(1), States: []sim.AssetState{{ID: 900, State: "default"}}},
		"oak":   {ID: "oak", Name: "Oak", Category: "tree", DefaultState: "default", IsObstacle: true, States: []sim.AssetState{{ID: 901, State: "default"}}},
		"lamp":  {ID: "lamp", Name: "Lamp Post", Category: "prop", DefaultState: "default", States: []sim.AssetState{{ID: 902, State: "default"}}},
		"apple": {ID: "apple", Name: "Apple Tree", Category: "crops", DefaultState: "default", IsObstacle: true, States: []sim.AssetState{{ID: 903, State: "default"}}},
		sim.AssetCornCrib: {ID: sim.AssetCornCrib, Name: "Corn Crib", Category: "prop", DefaultState: "fill4", IsObstacle: true, FootprintLeft: 2, FootprintRight: 1, FootprintTop: 1,
			States: []sim.AssetState{{ID: 904, State: "fill0", Tags: []string{"fill-0"}}, {ID: 905, State: "fill4", Tags: []string{"fill-1"}}}},
	}
	for n, crop := range []struct {
		id   sim.AssetID
		name string
		item sim.ItemKind
	}{{"019e5f00-c401-7a10-9e00-000000000576", "Wheat", "wheat"}, {"019e5f00-c401-7a10-9e00-000000000603", "Carrots", "carrots"}} {
		a := &sim.Asset{ID: crop.id, Name: crop.name, Category: "crops", DefaultState: "growth-6", AnchorX: 0.5, AnchorY: 0.85,
			RefreshDefaults: []*sim.ObjectRefresh{{GatherItem: crop.item, AvailableQuantity: intOf(2), MaxQuantity: intOf(2), RefreshMode: sim.RefreshModePeriodic, RefreshPeriodHours: intOf(168)}}}
		for i := 1; i <= 6; i++ {
			tag := fmt.Sprintf("growth-%d", i)
			a.States = append(a.States, sim.AssetState{ID: sim.AssetStateID(1000 + 10*n + i), State: tag, Tags: []string{tag}})
		}
		assets[a.ID] = a
	}
	for n, name := range map[int]string{1: "Corn", 2: "Corn 2", 3: "Corn 3", 6: "Corn 4"} {
		autumn := []string{"month-9", "month-10", "month-11"}
		if n < 3 {
			autumn = append(autumn, "harvest-24")
		}
		id := sim.AssetID(fmt.Sprintf("16230000-0000-4000-8000-00000000000%d", n))
		assets[id] = &sim.Asset{ID: id, Name: name, Category: "crops", DefaultState: "tall", AnchorX: 0.4375, AnchorY: 0.88, States: []sim.AssetState{
			{ID: sim.AssetStateID(1100 + 10*n), State: "tall", Tags: []string{"month-7", "month-8"}},
			{ID: sim.AssetStateID(1101 + 10*n), State: "autumn", Tags: autumn},
			{ID: sim.AssetStateID(1102 + 10*n), State: "stubble", Tags: []string{"month-12", "month-1", "month-2", "month-3"}},
		}}
	}
	return assets
}

type fieldWorld struct {
	*testing.T
	w      *sim.World
	events []sim.Event
}

// buildFieldWorld is open grass with Moses, who harvests all three crops and works at a house
// north of the origin, at tile (0,-20), and a cow far away.
func buildFieldWorld(t *testing.T) *fieldWorld {
	t.Helper()
	data := make([]byte, sim.StartMapW*sim.StartMapH)
	for i := range data {
		data[i] = sim.TerrainLightGrass
	}
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(&sim.Terrain{Area: sim.StartArea(), Data: data})
	handles.Assets.Seed(fieldAssets())
	handles.Sprites.Seed(map[sim.SpriteID]*sim.Sprite{cowSpriteID: {ID: cowSpriteID, Name: "Cow", Behaviors: []string{sim.BehaviorGrazer}}})
	farm := sim.TilePos{X: 0, Y: -20}
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"farm": {ID: "farm", AssetID: "house", DisplayName: "James Farm", CurrentState: "default", Pos: farm.Center(), Tags: []string{}},
	})
	policy := &sim.RestockPolicy{}
	for _, item := range []sim.ItemKind{"wheat", "carrots", "corn"} {
		policy.Restock = append(policy.Restock, sim.RestockEntry{Item: item, Source: sim.RestockSourceForage, Max: 30})
	}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		moses: {ID: moses, DisplayName: "Moses James", Kind: sim.KindNPCShared, Pos: sim.TilePos{X: 0, Y: -17}, WorkStructureID: "farm", RestockPolicy: policy},
		"ann": {ID: "ann", DisplayName: "Ann", Kind: sim.KindNPCShared, Pos: sim.TilePos{X: 3, Y: -17}},
		cowID: {ID: cowID, DisplayName: "Cow", Kind: sim.KindDecorative, SpriteID: cowSpriteID, Pos: sim.TilePos{X: 90, Y: 50}},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	f := &fieldWorld{T: t, w: w}
	w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) { f.events = append(f.events, evt) }))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); w.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	f.do(func(w *sim.World) { w.Settings.RestockReorderPct = 50 })
	return f
}

func (f *fieldWorld) do(fn func(w *sim.World)) {
	f.Helper()
	if _, err := f.w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { fn(w); return nil, nil }}); err != nil {
		f.Fatal(err)
	}
}

func (f *fieldWorld) place(asset sim.AssetID, x, y int) sim.VillageObjectID {
	f.Helper()
	c := sim.TilePos{X: x, Y: y}.Center()
	r, err := f.w.Send(sim.CreateVillageObject(asset, c.X, c.Y, "", "tester"))
	if err != nil {
		f.Fatal(err)
	}
	return r.(sim.CreateObjectResult).Object.ID
}

// placeOldCorn is a field like the live one: plants on tiles 10 to 17 and 10 to 24, a crib
// outside of it with the same tag.
func (f *fieldWorld) placeOldCorn() {
	f.do(func(w *sim.World) {
		add := func(id string, asset sim.AssetID, x, y int) *sim.VillageObject {
			o := &sim.VillageObject{ID: sim.VillageObjectID(id), AssetID: asset, CurrentState: "stubble", Pos: sim.TilePos{X: x, Y: y}.Center(),
				OwnerActorID: moses, Tags: []string{"field:" + oldCorn}}
			w.VillageObjects[o.ID] = o
			return o
		}
		for y := 10; y <= 24; y += 2 {
			for x := 10; x <= 17; x++ {
				add(fmt.Sprintf("corn-%d-%d", x, y), "16230000-0000-4000-8000-000000000001", x, y)
			}
		}
		crib := add("crib", sim.AssetCornCrib, 19, 4)
		crib.DisplayName, crib.CurrentState = "Corn Crib", "fill4"
		crib.Refreshes = []*sim.ObjectRefresh{{GatherItem: "corn", AvailableQuantity: intOf(400), MaxQuantity: intOf(480), RefreshMode: sim.RefreshModePeriodic}}
	})
}

func wheatAt(x1, y1, x2, y2 int) sim.FieldSpec {
	return sim.FieldSpec{Crop: "wheat", Farmer: moses, Fence: sim.AssetZigzagFence, From: sim.TilePos{X: x1, Y: y1}, To: sim.TilePos{X: x2, Y: y2}}
}

func (f *fieldWorld) lay(spec sim.FieldSpec) *sim.FieldPlan {
	f.Helper()
	r, err := f.w.Send(sim.LayField(spec, "tester"))
	if err != nil {
		f.Fatalf("lay: %v", err)
	}
	return r.(*sim.FieldPlan)
}

func (f *fieldWorld) plan(spec sim.FieldSpec) *sim.FieldPlan {
	f.Helper()
	r, err := f.w.Send(sim.PlanField(spec, "tester"))
	if err != nil {
		f.Fatalf("plan: %v", err)
	}
	return r.(*sim.FieldPlan)
}

// all is every object of the village in words, to see if anything has changed.
func (f *fieldWorld) all() (out []string) {
	f.do(func(w *sim.World) {
		for id, o := range w.VillageObjects {
			out = append(out, fmt.Sprintf("%s %s %s %v %v %s", id, o.AssetID, o.CurrentState, o.Pos, o.Tags, o.OwnerActorID))
		}
	})
	slices.Sort(out)
	return out
}

// ways says if a person and a cow can walk from a to b.
func (f *fieldWorld) ways(a, b sim.TilePos) (person, cow bool) {
	f.do(func(w *sim.World) {
		people, _ := sim.BuildWalkGrid(w)
		cows, _ := sim.BuildGrazerWalkGrid(w)
		person, cow = sim.FindPath(people, a, b) != nil, sim.FindPath(cows, a, b) != nil
	})
	return person, cow
}

// forage is the item that Moses's turn tells him to harvest, and from how many plants.
func (f *fieldWorld) forage() map[string]int {
	out := map[string]int{}
	if v := perception.Build(f.w.Published(), moses, nil).Forage; v != nil {
		for _, item := range v.Items {
			out[item.ItemLabel] = item.BushCount
		}
	}
	return out
}

func codes(p *sim.FieldPlan) (out []string) {
	for _, one := range p.Problems {
		if !slices.Contains(out, one.Code) {
			out = append(out, one.Code)
		}
	}
	return out
}

// A field is laid while the village runs: everything carries its tag, the farmer is told of
// it on his next turn, he gets in by the gate and a cow does not.
func TestLayField(t *testing.T) {
	f := buildFieldWorld(t)
	oak := f.place("oak", 24, 14)
	before := f.all()
	f.do(func(*sim.World) { f.events = nil })
	p := f.lay(wheatAt(20, 10, 31, 22))
	if len(p.Plants) < 30 || len(p.Fence) != 2*12+2*13-4-4 || p.Gate == nil || p.Crib != nil {
		t.Fatalf("laid %d plants, %d pieces of fence, gate %v, crib %v", len(p.Plants), len(p.Fence), p.Gate, p.Crib)
	}
	if got := p.Gate.Pos.Tile(); got.Y != 10 { // Moses works in the north
		t.Errorf("the gate is at %v, want the top side", got)
	}
	ripe := 0
	f.do(func(w *sim.World) {
		for _, part := range p.Parts() {
			o := w.VillageObjects[part.ID]
			if o == nil || !o.HasTag("field:"+p.FieldID) {
				t.Errorf("%s of %s is not in the village with the tag of the field", part.ID, part.AssetID)
				return
			}
		}
		stages := map[string]bool{}
		for _, o := range p.Plants {
			at := o.Pos.Tile()
			if at.X < 21 || at.X > 30 || at.Y < 11 || at.Y > 21 || at == (sim.TilePos{X: 24, Y: 14}) {
				t.Errorf("a plant stands at %v", at)
			}
			if o.OwnerActorID != moses || o.DisplayName != "Wheat" || len(o.Refreshes) != 1 {
				t.Errorf("a plant is %+v", o)
			}
			stages[o.CurrentState] = true
			if *o.Refreshes[0].AvailableQuantity > 0 {
				ripe++
				if o.CurrentState != "growth-6" {
					t.Errorf("a ripe plant shows %s", o.CurrentState)
				}
			} else if h := *o.Refreshes[0].RefreshPeriodHours; h < 120 || h > 216 || o.CurrentState == "growth-6" {
				t.Errorf("a plant with a period of %d h shows %s", h, o.CurrentState)
			}
		}
		if ripe == 0 || ripe > len(p.Plants)/3 || len(stages) < 5 {
			t.Errorf("%d of %d plants are ripe, and the field shows %v", ripe, len(p.Plants), stages)
		}
		if w.VillageObjects[oak] == nil {
			t.Error("the oak is gone")
		}
		// One event for each object would overrun the pages that are open.
		told := 0
		for _, evt := range f.events {
			switch e := evt.(type) {
			case *sim.VillageObjectsLaid:
				told += len(e.Objects)
				if len(e.Objects) > 50 {
					t.Errorf("one event has %d objects", len(e.Objects))
				}
			case *sim.VillageObjectCreated, *sim.VillageObjectTagsUpdated, *sim.VillageObjectDisplayNameChanged:
				t.Errorf("an event of its own: %T", e)
			}
		}
		if told != len(p.Parts()) {
			t.Errorf("the events tell of %d objects, laid are %d", told, len(p.Parts()))
		}
	})
	if got := f.forage(); got["Wheat"] != len(p.Plants) && got["wheat"] != len(p.Plants) {
		t.Errorf("Moses is told of %v, want %d plants of wheat", got, len(p.Plants))
	}
	outside, inside := sim.TilePos{X: 0, Y: -17}, sim.TilePos{X: 26, Y: 17}
	if person, cow := f.ways(outside, inside); !person || cow {
		t.Errorf("into the field: a person %v, a cow %v", person, cow)
	}
	// A second press on the button.
	laid := f.all()
	if _, err := f.w.Send(sim.LayField(wheatAt(20, 10, 31, 22), "tester")); !errors.As(err, new(sim.ErrFieldRefused)) {
		t.Errorf("a second field on the first one: %v", err)
	}
	if !slices.Equal(f.all(), laid) {
		t.Error("the second press has changed something")
	}

	r, err := f.w.Send(sim.CheckRemoveField(p.FieldID))
	if err != nil || r.(sim.RemovedField) != (sim.RemovedField{Plants: len(p.Plants), Fence: len(p.Fence), Gate: true}) || !slices.Equal(f.all(), laid) {
		t.Errorf("asked before the removal: %+v, %v", r, err)
	}
	if _, err := f.w.Send(sim.RemoveField(p.FieldID)); err != nil {
		t.Fatal(err)
	}
	if got := f.all(); !slices.Equal(got, before) {
		t.Errorf("after the removal the village has\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(before, "\n"))
	}
	f.do(func(w *sim.World) {
		for ref := range w.Actors[moses].KnownPlaces {
			if ref != "farm" {
				t.Errorf("Moses still knows %s", ref)
			}
		}
	})
	if _, err := f.w.Send(sim.RemoveField(p.FieldID)); !errors.Is(err, sim.ErrFieldNotFound) {
		t.Errorf("a second removal: %v", err)
	}
}

// The preview is what is laid, and asking for it changes nothing.
func TestPlanFieldIsWhatIsLaid(t *testing.T) {
	f := buildFieldWorld(t)
	look := func(p *sim.FieldPlan) (out []string) {
		for _, o := range p.Parts() {
			out = append(out, fmt.Sprint(o.AssetID, o.Pos))
		}
		return out
	}
	for _, crop := range []sim.ItemKind{"wheat", "carrots", "corn"} {
		spec := wheatAt(20, 10, 31, 22)
		spec.Crop = crop
		before := f.all()
		a, b := f.plan(spec), f.plan(spec)
		if !slices.Equal(f.all(), before) {
			t.Fatal("a plan has changed the village")
		}
		c := f.lay(spec)
		if !slices.Equal(look(a), look(b)) || !slices.Equal(look(a), look(c)) || !reflect.DeepEqual(a.Earth, c.Earth) {
			t.Errorf("%s: two plans and the field are not the same", crop)
		}
		if n := len(c.Plants); n < minPlants[crop] || n > maxPlants[crop] {
			t.Errorf("%s: %d plants on 10 x 11 tiles", crop, n)
		}
		if _, err := f.w.Send(sim.RemoveField(c.FieldID)); err != nil {
			t.Fatal(err)
		}
	}
}

// The live fields have about a plant on 2.2 tiles of wheat, 0.85 of carrots and 2 of corn.
var minPlants = map[sim.ItemKind]int{"wheat": 35, "carrots": 90, "corn": 40}
var maxPlants = map[sim.ItemKind]int{"wheat": 60, "carrots": 140, "corn": 65}

// A field that cannot be laid changes nothing, and the plan says why.
func TestFieldRefused(t *testing.T) {
	ground := func(x, y int, kind byte) func(*fieldWorld) {
		return func(f *fieldWorld) {
			f.do(func(w *sim.World) { w.Terrain.Data[w.Terrain.Index(x, y)] = kind })
		}
	}
	thing := func(asset sim.AssetID, x, y int) func(*fieldWorld) {
		return func(f *fieldWorld) { f.place(asset, x, y) }
	}
	for name, c := range map[string]struct {
		make func(*fieldWorld)
		spec sim.FieldSpec
		want string
	}{
		"a house inside":     {thing("house", 25, 16), wheatAt(20, 10, 31, 22), "building"},
		"an orchard inside":  {thing("apple", 25, 16), wheatAt(20, 10, 31, 22), "crop"},
		"a lamp inside":      {thing("lamp", 25, 16), wheatAt(20, 10, 31, 22), "thing"},
		"an oak on the line": {thing("oak", 20, 16), wheatAt(20, 10, 31, 22), "on_line"},
		"a lamp on the line": {thing("lamp", 20, 16), wheatAt(20, 10, 31, 22), "on_line"},
		"another fence there": {func(f *fieldWorld) {
			layFence(t, f.w, fenceTestAssetID, sim.TilePos{X: 20, Y: 16}, sim.TilePos{X: 20, Y: 16})
		}, wheatAt(20, 10, 31, 22), "on_line"},
		"water inside":          {ground(25, 16, sim.TerrainShallowWater), wheatAt(20, 10, 31, 22), "ground"},
		"water under the fence": {ground(20, 16, sim.TerrainDeepWater), wheatAt(20, 10, 31, 22), "ground"},
		"thick woods":           {ground(25, 16, sim.TerrainThickWoods), wheatAt(20, 10, 31, 22), "ground"},
		"a cobbled road":        {ground(25, 16, sim.TerrainCobblestone), wheatAt(20, 10, 31, 22), "ground"},
		"no room for the gate":  {nil, wheatAt(20, 10, 24, 22), "no_gate"},
		"tiny":                  {nil, wheatAt(20, 10, 22, 12), "too_small"},
		"huge":                  {nil, wheatAt(-90, -60, 90, 60), "too_large"},
		"too many plants":       {nil, wheatAt(20, 0, 60, 40), "too_large"},
		"off the land":          {nil, wheatAt(150, 10, 1<<40, 22), "off_land"},
	} {
		t.Run(name, func(t *testing.T) {
			f := buildFieldWorld(t)
			if c.make != nil {
				c.make(f)
			}
			before := f.all()
			if got := codes(f.plan(c.spec)); !slices.Equal(got, []string{c.want}) {
				t.Errorf("the plan says %v, want %s", got, c.want)
			}
			_, err := f.w.Send(sim.LayField(c.spec, "tester"))
			var refused sim.ErrFieldRefused
			if !errors.As(err, &refused) || refused.Error() == "" {
				t.Errorf("laid: %v", err)
			}
			if got := f.all(); !slices.Equal(got, before) {
				t.Errorf("a refused field has changed the village")
			}
			if len(f.forage()) > 0 {
				t.Error("Moses is told of a field that is not there")
			}
		})
	}
	f := buildFieldWorld(t)
	spec := wheatAt(20, 10, 31, 22)
	spec.Farmer = "ann"
	if _, err := f.w.Send(sim.LayField(spec, "tester")); !errors.Is(err, sim.ErrFieldFarmer) {
		t.Errorf("for Ann, who harvests nothing: %v", err)
	}
	spec.Farmer = "nobody" // has gone since the list was read
	if _, err := f.w.Send(sim.LayField(spec, "tester")); !errors.Is(err, sim.ErrFieldFarmer) {
		t.Errorf("for nobody: %v", err)
	}
	spec.Farmer, spec.Crop = moses, "tobacco"
	if _, err := f.w.Send(sim.LayField(spec, "tester")); !errors.Is(err, sim.ErrFieldCrop) {
		t.Errorf("tobacco: %v", err)
	}
	spec.Crop, spec.Fence = "wheat", "oak"
	if _, err := f.w.Send(sim.LayField(spec, "tester")); !errors.Is(err, sim.ErrFenceAssetUnsupported) {
		t.Errorf("an oak for a fence: %v", err)
	}
}

// A field across the only way to a house is refused, also when the house itself is clear of
// it. Water in the west and the east leaves a passage of ten tiles.
func TestFieldThatCutsOffADoor(t *testing.T) {
	f := buildFieldWorld(t)
	f.do(func(w *sim.World) {
		for x := w.Terrain.X; x < w.Terrain.X+w.Terrain.W; x++ {
			if x < 20 || x > 29 {
				w.Terrain.Data[w.Terrain.Index(x, 30)] = sim.TerrainDeepWater
			}
		}
	})
	f.place("house", 25, 45)
	p := f.plan(wheatAt(20, 25, 29, 33))
	if !slices.Contains(codes(p), "cuts_off") || !strings.Contains(fmt.Sprint(p.Problems), "House") {
		t.Errorf("the plan says %v", p.Problems)
	}
	if got := codes(f.plan(wheatAt(22, 25, 29, 33))); len(got) > 0 {
		t.Errorf("with two tiles left to walk: %v", got)
	}
}

// The same thing on many tiles is one problem, and names them all.
func TestFieldProblemsAreOnePerThing(t *testing.T) {
	f := buildFieldWorld(t)
	for x := 24; x < 28; x++ {
		f.place("apple", x, 16)
	}
	if p := f.plan(wheatAt(20, 10, 31, 22)); len(p.Problems) != 1 || len(p.Problems[0].Tiles) != 4 {
		t.Errorf("four apple trees are %+v", p.Problems)
	}
}

// Houses that were apart from the village before, behind a river, have a way between them too.
func TestFieldThatCutsOffADoorBehindTheRiver(t *testing.T) {
	f := buildFieldWorld(t)
	f.do(func(w *sim.World) {
		for x := w.Terrain.X; x < w.Terrain.X+w.Terrain.W; x++ {
			w.Terrain.Data[w.Terrain.Index(x, 8)] = sim.TerrainDeepWater
			if x < 20 || x > 29 {
				w.Terrain.Data[w.Terrain.Index(x, 30)] = sim.TerrainDeepWater
			}
		}
	})
	f.place("house", 25, 45)
	f.place("house", 25, 14)
	f.do(func(w *sim.World) { w.Actors[moses].WorkStructureID = "" }) // or he could not get there
	if got := codes(f.plan(wheatAt(20, 25, 29, 33))); !slices.Contains(got, "cuts_off") {
		t.Errorf("between the two houses the plan says %v", got)
	}
	// Plants in a pen that has no gate were never within reach, and are not cut off by a field
	// somewhere else.
	id := f.place("019e5f00-c401-7a10-9e00-000000000576", 60, 40)
	layFence(t, f.w, fenceTestAssetID, sim.TilePos{X: 57, Y: 36}, sim.TilePos{X: 63, Y: 46})
	f.do(func(w *sim.World) { w.Actors[moses].WorkStructureID = "farm" })
	if got := codes(f.plan(wheatAt(40, 15, 51, 25))); !slices.Equal(got, []string{"no_way"}) {
		t.Errorf("a field over the river: %v", got)
	}
	if got := f.plan(wheatAt(22, -10, 31, 0)); len(got.Problems) > 0 {
		t.Errorf("with the plant %s in a pen: %+v", id, got.Problems)
	}
}

// A well stands in the gap between two lands, and is used from both. A field that takes the
// way to it from one of them is refused, also when the other one is the larger.
func TestFieldThatCutsOffAWellFromOneSide(t *testing.T) {
	f := buildFieldWorld(t)
	f.do(func(w *sim.World) {
		for x := w.Terrain.X; x < w.Terrain.X+w.Terrain.W; x++ {
			w.Terrain.Data[w.Terrain.Index(x, 30)] = sim.TerrainDeepWater
		}
		well := &sim.VillageObject{ID: "well", AssetID: "lamp", DisplayName: "Well", CurrentState: "default", Tags: []string{},
			Pos: sim.TilePos{X: 25, Y: 30}.Center(), LoiterOffsetX: intOf(0), LoiterOffsetY: intOf(0)}
		w.VillageObjects[well.ID] = well
	})
	f.place("house", 60, 45)
	// The bank in the south is behind the fence: rows 31 and further.
	spec := wheatAt(20, 31, 31, 42)
	f.do(func(w *sim.World) { w.Actors[moses].WorkStructureID = "" })
	if p := f.plan(spec); !slices.Contains(codes(p), "cuts_off") || !strings.Contains(fmt.Sprint(p.Problems), "Well") {
		t.Errorf("the plan says %+v", p.Problems)
	}
}

// The gate opens to the farmer. Behind the bottom side is a pocket between water and field.
func TestTheGateOpensToTheFarmer(t *testing.T) {
	f := buildFieldWorld(t)
	f.do(func(w *sim.World) {
		w.VillageObjects["farm"].Pos = sim.TilePos{X: 26, Y: 45}.Center() // nearer to the bottom, but over the water
		for x := 19; x <= 32; x++ {
			for y := 10; y <= 25; y++ {
				if x == 19 || x == 32 || y == 25 {
					w.Terrain.Data[w.Terrain.Index(x, y)] = sim.TerrainDeepWater
				}
			}
		}
	})
	p := f.lay(wheatAt(20, 10, 31, 22))
	if got := p.Gate.Pos.Tile(); got.Y != 10 {
		t.Errorf("the gate is at %v", got)
	}
	if person, _ := f.ways(sim.TilePos{X: 26, Y: 47}, sim.TilePos{X: 26, Y: 17}); !person {
		t.Error("the farmer does not get in")
	}
}

// Both long sides are shared with fields that stand. The pages hear of it in a few events, and
// what the command gives back is not what stands in the village.
func TestFieldBetweenTwoOthers(t *testing.T) {
	f := buildFieldWorld(t)
	f.lay(wheatAt(20, 0, 30, 39))
	f.lay(wheatAt(37, 0, 47, 39))
	events := func(what string, do func()) {
		t.Helper()
		f.do(func(*sim.World) { f.events = nil })
		do()
		f.do(func(*sim.World) {
			if n := len(f.events); n == 0 || n > 10 {
				t.Errorf("%s: %d events", what, n)
			}
		})
	}
	before := f.all()
	var p *sim.FieldPlan
	events("laid", func() { p = f.lay(wheatAt(30, 0, 37, 39)) })
	f.do(func(w *sim.World) {
		for _, o := range p.Parts() {
			if w.VillageObjects[o.ID] == o {
				t.Error("the plan has the village's own object in it")
				return
			}
		}
		changed := 0
		for _, evt := range f.events {
			if e, ok := evt.(*sim.VillageObjectsChanged); ok {
				for _, o := range e.Objects {
					changed++
					if at := w.VillageObjects[o.ID]; at.CurrentState != o.State || !slices.Equal(at.Tags, o.Tags) || !at.HasTag("field:"+p.FieldID) {
						t.Errorf("told %+v, there is %+v", o, at)
					}
				}
			}
		}
		if changed != 80 {
			t.Errorf("told of %d shared pieces, want 80", changed)
		}
	})
	events("without its fence", func() {
		asked, _ := f.w.Send(sim.CheckRemoveFieldFence(p.FieldID))
		done, err := f.w.Send(sim.RemoveFieldFence(p.FieldID))
		if err != nil || asked != done || done.(sim.RemovedField).Kept != 80 {
			t.Errorf("asked %+v, done %+v, %v", asked, done, err)
		}
	})
	if _, err := f.w.Send(sim.CheckRemoveFieldFence(p.FieldID)); !errors.Is(err, sim.ErrFenceRunNotFound) {
		t.Errorf("asked for a fence that is gone: %v", err)
	}
	events("removed", func() { _, _ = f.w.Send(sim.RemoveField(p.FieldID)) })
	if got := f.all(); !slices.Equal(got, before) {
		t.Error("the two others are not as before")
	}
}

// The crib goes to a field and not to a plant that stands alone, and beside such a plant only
// it is in no field.
func TestCribAndCornPlacedByHand(t *testing.T) {
	f := buildFieldWorld(t)
	spec := wheatAt(20, 10, 33, 26)
	spec.Crop = "corn"
	p := f.lay(spec)
	loose := func(id string) {
		f.do(func(w *sim.World) {
			w.VillageObjects[sim.VillageObjectID(id)] = &sim.VillageObject{ID: sim.VillageObjectID(id), AssetID: "16230000-0000-4000-8000-000000000001",
				CurrentState: "stubble", OwnerActorID: moses, Pos: sim.TilePos{X: -40, Y: 20}.Center(), Tags: []string{}}
		})
	}
	loose("0-comes-first")
	spec.From.X, spec.To.X = 40, 53
	q := f.lay(spec)
	tags := func() (out []string) {
		f.do(func(w *sim.World) {
			if w.VillageObjects[p.Crib.ID] == nil {
				t.Error("the crib is gone")
				return
			}
			out = slices.Clone(w.VillageObjects[p.Crib.ID].Tags)
		})
		return out
	}
	for _, step := range []struct {
		field string
		want  []string
	}{{p.FieldID, []string{"field:" + q.FieldID}}, {q.FieldID, []string{}}} {
		if _, err := f.w.Send(sim.RemoveField(step.field)); err != nil {
			t.Fatal(err)
		}
		if got := tags(); !slices.Equal(got, step.want) {
			t.Errorf("the crib has %v, want %v", got, step.want)
		}
	}
}

// A standing field that nearly has the longest side: its closest fence fits.
func TestFenceALongField(t *testing.T) {
	f := buildFieldWorld(t)
	spec := wheatAt(20, 0, 26, 43)
	spec.Fence = ""
	p := f.lay(spec)
	if _, err := f.w.Send(sim.FenceField(p.FieldID, sim.AssetZigzagFence, "tester")); err != nil {
		t.Errorf("a field of 44 rows: %v", err)
	}
}

// The four plants of a corn field are one thing for the owner of the village.
func TestCornInTheWayIsCorn(t *testing.T) {
	f := buildFieldWorld(t)
	spec := wheatAt(20, 10, 33, 26)
	spec.Crop, spec.Fence = "corn", ""
	f.lay(spec)
	p := f.plan(wheatAt(24, 14, 33, 24))
	if len(p.Problems) < 2 || p.Problems[0].Text != "Another crop grows here: Corn." || p.Problems[1].Text != "Corn stands on the line of the fence." {
		t.Errorf("the plan says %+v", p.Problems)
	}
}

// Two fields share a side. The first goes, and the fence of the second stays whole.
func TestFieldsThatShareAFence(t *testing.T) {
	f := buildFieldWorld(t)
	empty := f.all()
	a := f.lay(wheatAt(20, 10, 31, 22))
	spec := wheatAt(31, 10, 42, 22)
	spec.Crop = "carrots"
	b := f.lay(spec)
	shared := 0
	f.do(func(w *sim.World) {
		for _, seg := range a.Fence {
			if w.VillageObjects[seg.ID].HasTag("field:" + b.FieldID) {
				shared++
			}
		}
	})
	if shared != 13 {
		t.Fatalf("they share %d pieces, want 13", shared)
	}
	if _, err := f.w.Send(sim.RemoveField(a.FieldID)); err != nil {
		t.Fatal(err)
	}
	if person, cow := f.ways(sim.TilePos{X: 0, Y: -17}, sim.TilePos{X: 36, Y: 17}); !person || cow {
		t.Errorf("into the field that stays: a person %v, a cow %v", person, cow)
	}
	f.do(func(w *sim.World) {
		for _, o := range w.VillageObjects {
			if o.HasTag("field:"+a.FieldID) || o.HasTag("fence-run:"+a.FieldID) {
				t.Errorf("%s still has a tag of the first field: %v", o.AssetID, o.Tags)
			}
			if o.Pos.Tile() == (sim.TilePos{X: 31, Y: 10}) && !strings.HasPrefix(o.CurrentState, "corner-tl") {
				t.Errorf("the corner shows %s", o.CurrentState)
			}
		}
	})
	if _, err := f.w.Send(sim.RemoveField(b.FieldID)); err != nil {
		t.Fatal(err)
	}
	if got := f.all(); !slices.Equal(got, empty) {
		t.Errorf("something is left: %v", got)
	}
}

// A fence is put around a field that stands. An oak on the closest line sends it further out,
// and the crib, which stands outside, does not count. Without the fence the corn stays.
func TestFenceAFieldThatStands(t *testing.T) {
	f := buildFieldWorld(t)
	f.placeOldCorn()
	f.place("oak", 9, 9) // on the corner of the closest line
	before := f.all()
	r, err := f.w.Send(sim.PlanFieldFence(oldCorn, sim.AssetZigzagFence, "tester"))
	if err != nil {
		t.Fatal(err)
	}
	if p := r.(*sim.FieldPlan); len(p.Problems) > 0 || !slices.Equal(f.all(), before) {
		t.Fatalf("the plan has %v", p.Problems)
	}
	fence := func() *sim.FieldPlan {
		t.Helper()
		r, err := f.w.Send(sim.FenceField(oldCorn, sim.AssetZigzagFence, "tester"))
		if err != nil {
			t.Fatal(err)
		}
		return r.(*sim.FieldPlan)
	}
	p := fence()
	if want := (sim.Area{X: 8, Y: 8, W: 11, H: 18}); p.Outline != want || len(p.Plants) > 0 || p.Crib != nil || p.Gate == nil {
		t.Errorf("the fence is %+v with gate %v, want %+v", p.Outline, p.Gate, want)
	}
	inside, outside := sim.TilePos{X: 12, Y: 13}, sim.TilePos{X: 0, Y: -17}
	if person, cow := f.ways(outside, inside); !person || cow {
		t.Errorf("into the corn: a person %v, a cow %v", person, cow)
	}
	if _, err := f.w.Send(sim.FenceField(oldCorn, sim.AssetZigzagFence, "tester")); !errors.As(err, new(sim.ErrFieldRefused)) {
		t.Errorf("a second fence: %v", err)
	}
	if _, err := f.w.Send(sim.RemoveFieldFence(oldCorn)); err != nil {
		t.Fatal(err)
	}
	if got := f.all(); !slices.Equal(got, before) {
		t.Errorf("after the removal of the fence\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(before, "\n"))
	}
	fence()
	if _, err := f.w.Send(sim.DeleteFenceRun(oldCorn)); err != nil { // the editor's old button
		t.Fatal(err)
	}
	if got := f.all(); !slices.Equal(got, before) {
		t.Errorf("after the removal of the fence run\n%s", strings.Join(got, "\n"))
	}
	// Many named plants inside do not make the field the village. James Farm is all that is
	// outside.
	wheat := f.lay(wheatAt(40, 10, 51, 22))
	if _, err := f.w.Send(sim.RemoveFieldFence(wheat.FieldID)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Send(sim.FenceField(wheat.FieldID, sim.AssetZigzagFence, "tester")); err != nil {
		t.Errorf("a fence around %d named plants: %v", len(wheat.Plants), err)
	}
	if _, err := f.w.Send(sim.RemoveField(wheat.FieldID)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Send(sim.FenceField("nothing", sim.AssetZigzagFence, "tester")); !errors.Is(err, sim.ErrFieldNotFound) {
		t.Errorf("around nothing: %v", err)
	}
	// Trees all along the west: there is no line, and the plan names what is on the closest.
	for y := 5; y <= 30; y++ {
		for x := 5; x <= 9; x++ {
			if x != 9 || y != 9 {
				f.place("oak", x, y)
			}
		}
	}
	r, err = f.w.Send(sim.PlanFieldFence(oldCorn, sim.AssetZigzagFence, "tester"))
	if err != nil || !slices.Contains(codes(r.(*sim.FieldPlan)), "on_line") {
		t.Errorf("in the woods: %v, %v", r, err)
	}
}

// Corn follows the year. The crib comes with the first field, empty, and a second field is
// told that its corn does not fit.
func TestFieldOfCorn(t *testing.T) {
	spec := wheatAt(20, 10, 33, 26)
	spec.Crop = "corn"
	for month, want := range map[time.Month]string{time.January: "stubble", time.August: "tall", time.September: "autumn", time.October: "stubble", time.December: "stubble"} {
		f := buildFieldWorld(t)
		now := time.Date(2027, month, 10, 12, 0, 0, 0, time.UTC)
		r, err := f.w.Send(sim.LayFieldAt(spec, now))
		if err != nil {
			t.Fatal(err)
		}
		p := r.(*sim.FieldPlan)
		shocks := 0
		for _, o := range p.Plants {
			if o.DisplayName != "" || len(o.Refreshes) > 0 {
				t.Fatalf("a plant has a name or a stock: %+v", o)
			}
			isShock := strings.HasSuffix(string(o.AssetID), "01") || strings.HasSuffix(string(o.AssetID), "02")
			if isShock {
				shocks++
			}
			if state := o.CurrentState; state != want && (isShock || month != time.October || state != "autumn") {
				t.Errorf("%s: a plant shows %s, want %s", month, state, want)
			}
		}
		if n := len(p.Plants); shocks*5 < n || shocks*2 > n {
			t.Errorf("%d of %d plants are shocks in autumn", shocks, n)
		}
		if p.Crib == nil || p.Crib.CurrentState != "fill0" || *p.Crib.Refreshes[0].AvailableQuantity != 0 || p.Outline.Has(p.Crib.Pos.Tile().X, p.Crib.Pos.Tile().Y) {
			t.Fatalf("the crib is %+v", p.Crib)
		}
		if month == time.October { // nothing was sown in spring, so nothing is husked
			if _, err := f.w.Send(sim.RegrowObjects(now.AddDate(0, 0, 30))); err != nil {
				t.Fatal(err)
			}
			f.do(func(w *sim.World) {
				if n := *w.VillageObjects[p.Crib.ID].Refreshes[0].AvailableQuantity; n != 0 {
					t.Errorf("laid in October, the field gives %d baskets", n)
				}
			})
		}
		if month != time.January {
			continue
		}
		if person, _ := f.ways(sim.TilePos{X: 0, Y: -17}, p.Crib.Pos.Tile().Add(sim.TileOffset{DY: 1})); !person {
			t.Error("nobody gets to the crib")
		}
		f.do(func(w *sim.World) {
			if w.Actors[moses].KnownPlaces[sim.PlaceRef(p.Crib.ID)] == nil {
				t.Error("Moses does not know his crib")
			}
		})
		// The second field.
		other := spec
		other.From.X, other.To.X = 40, 53
		q := f.lay(other)
		if q.Crib != nil || len(q.Warnings) != 1 || !strings.Contains(q.Warnings[0], "480") {
			t.Errorf("the second field has a crib %v and warns %q", q.Crib, q.Warnings)
		}
		// The first one goes, and its crib stays for the second.
		r, err = f.w.Send(sim.RemoveField(p.FieldID))
		if out := r.(sim.RemovedField); err != nil || !out.CribStays || out.Crib {
			t.Errorf("removed %+v, %v", out, err)
		}
		f.do(func(w *sim.World) {
			if crib := w.VillageObjects[p.Crib.ID]; crib == nil || !reflect.DeepEqual(crib.Tags, []string{"field:" + q.FieldID}) {
				t.Errorf("the crib is now %+v", crib)
			}
		})
		r, err = f.w.Send(sim.RemoveField(q.FieldID))
		if out := r.(sim.RemovedField); err != nil || !out.Crib {
			t.Errorf("removed %+v, %v", out, err)
		}
	}
}

// Whoever stands where the fence goes walks off it, in or out, and gets home.
func TestFieldLaidOverPeople(t *testing.T) {
	f := buildFieldWorld(t)
	f.do(func(w *sim.World) {
		w.Actors[moses].Pos = sim.TilePos{X: 20, Y: 16} // on the line
		w.Actors["ann"].Pos = sim.TilePos{X: 26, Y: 17} // inside
		w.Actors[cowID].Pos = sim.TilePos{X: 25, Y: 17}
	})
	p := f.lay(wheatAt(20, 10, 31, 22))
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "1") {
		t.Errorf("for the cow inside: %q", p.Warnings)
	}
	home := sim.TilePos{X: 0, Y: -17}
	for _, from := range []sim.TilePos{{X: 20, Y: 16}, {X: 26, Y: 17}} {
		if person, _ := f.ways(from, home); !person {
			t.Errorf("nobody gets home from %v", from)
		}
	}
}

// Snow lies: the new fence shows it at once. Without a fence there is no gate, and the plants
// go to the edge of the outline.
func TestFieldInSnowAndWithoutAFence(t *testing.T) {
	f := buildFieldWorld(t)
	f.do(func(w *sim.World) {
		w.Settings.SnowTierDusting, w.Settings.SnowTierLight, w.Settings.SnowTierDeep = 1, 20, 60
		w.Environment.SnowCoverX100 = 4500
	})
	for _, seg := range f.lay(wheatAt(20, 10, 31, 22)).Fence {
		if !strings.HasPrefix(seg.CurrentState, "winter-snowy-") {
			t.Fatalf("a piece shows %s", seg.CurrentState)
		}
	}
	spec := wheatAt(40, 10, 49, 20)
	spec.Fence = ""
	p := f.lay(spec)
	if len(p.Fence) > 0 || p.Gate != nil || !slices.ContainsFunc(p.Plants, func(o *sim.VillageObject) bool { return o.Pos.Tile().X == 40 }) {
		t.Errorf("without a fence: %d pieces, gate %v", len(p.Fence), p.Gate)
	}
}

// A plant that is placed by hand and given to a farmer is known to him at once, and one that
// is deleted is forgotten.
func TestOwnerKnowsWhatHeIsGiven(t *testing.T) {
	f := buildFieldWorld(t)
	id := f.place("019e5f00-c401-7a10-9e00-000000000576", 5, 5)
	if len(f.forage()) > 0 {
		t.Fatal("Moses knows a plant that is nobody's")
	}
	if _, err := f.w.Send(sim.SetVillageObjectOwner(id, moses)); err != nil {
		t.Fatal(err)
	}
	if len(f.forage()) != 1 {
		t.Error("Moses does not know the plant that he was given")
	}
	if _, err := f.w.Send(sim.DeleteVillageObject(id)); err != nil {
		t.Fatal(err)
	}
	f.do(func(w *sim.World) {
		if w.Actors[moses].KnownPlaces[sim.PlaceRef(id)] != nil {
			t.Error("Moses still knows the plant that is gone")
		}
	})
}
