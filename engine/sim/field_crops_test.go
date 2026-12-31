package sim_test

import (
	"errors"
	"fmt"
	"hash/fnv"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// field_crops_test.go — LLM-1668: several crops behind one fence, and a field made of plants
// that stand already.

func bedOf(crop sim.ItemKind, x1, y1, x2, y2 int) sim.FieldBed {
	return sim.FieldBed{Crop: crop, From: sim.TilePos{X: x1, Y: y1}, To: sim.TilePos{X: x2, Y: y2}}
}

// cropsOn is which crops stand on which tiles of the plan.
func cropsOn(p *sim.FieldPlan) map[string][]sim.TilePos {
	out := map[string][]sim.TilePos{}
	for _, plant := range p.Plants {
		name := map[sim.AssetID]string{"019e5f00-c401-7a10-9e00-000000000576": "wheat", "019e5f00-c401-7a10-9e00-000000000603": "carrots"}[plant.AssetID]
		if name == "" {
			name = "corn"
		}
		out[name] = append(out[name], plant.Pos.Tile())
	}
	return out
}

func TestFieldWithSeveralCrops(t *testing.T) {
	f := buildFieldWorld(t)
	spec := wheatAt(10, 10, 27, 25)
	plain := f.plan(spec)
	// Carrots drawn from the lower right to the upper left and over the fence, corn over a corner of them.
	spec.Beds = []sim.FieldBed{bedOf("carrots", 17, 40, 2, 2), bedOf("corn", 14, 18, 22, 24)}
	look := f.plan(spec)
	laid := f.lay(spec)
	if len(laid.Problems) > 0 || laid.Gate == nil || laid.Crib == nil || laid.Outline != plain.Outline || len(laid.Fence) != len(plain.Fence) {
		t.Fatalf("not one field behind one fence: %+v", laid.Problems)
	}
	if got, want := fmt.Sprint(cropsOn(laid)), fmt.Sprint(cropsOn(look)); got != want {
		t.Errorf("the look was %s, laid is %s", want, got)
	}
	on := cropsOn(laid)
	for name, tiles := range on {
		for _, at := range tiles {
			want := "wheat"
			switch {
			case at.X >= 14 && at.X <= 22 && at.Y >= 18 && at.Y <= 24:
				want = "corn"
			case at.X <= 17:
				want = "carrots"
			}
			if name != want {
				t.Errorf("%s on %v, want %s", name, at, want)
			}
		}
	}
	var counted []sim.PlantedCrop
	for _, c := range []struct {
		item sim.ItemKind
		name string
	}{{"wheat", "Wheat"}, {"carrots", "Carrots"}, {"corn", "Corn"}} {
		if len(on[string(c.item)]) < 5 {
			t.Errorf("only %d plants of %s", len(on[string(c.item)]), c.name)
		}
		counted = append(counted, sim.PlantedCrop{Crop: c.item, Name: c.name, Plants: len(on[string(c.item)])})
	}
	if !reflect.DeepEqual(laid.Crops, counted) {
		t.Errorf("counted %+v, want %+v", laid.Crops, counted)
	}
	for i, a := range laid.Plants {
		for _, b := range laid.Plants[:i] {
			if dx, dy := a.Pos.X-b.Pos.X, a.Pos.Y-b.Pos.Y; a.AssetID != b.AssetID && dx*dx+dy*dy < 15*15 {
				t.Errorf("%s and %s stand in each other at %v", a.AssetID, b.AssetID, a.Pos)
			}
		}
	}
	if got := f.forage(); got["wheat"] != len(on["wheat"]) || got["carrots"] != len(on["carrots"]) {
		t.Errorf("Moses knows of %v", got)
	}
	if r, err := f.w.Send(sim.RemoveField(laid.FieldID)); err != nil || r.(sim.RemovedField).Plants != len(laid.Plants) || !r.(sim.RemovedField).Crib {
		t.Errorf("removed %+v, %v", r, err)
	}
}

// looks is a plan in words, without its new ids and the moments in it.
func looks(p *sim.FieldPlan) string {
	var out strings.Builder
	for _, o := range p.Parts() {
		fmt.Fprintf(&out, "%s %v", o.AssetID, o.Pos)
		for _, r := range o.Refreshes {
			fmt.Fprintf(&out, " %d/%d", *r.AvailableQuantity, *r.RefreshPeriodHours)
		}
		fmt.Fprintln(&out)
	}
	fmt.Fprintln(&out, p.Earth)
	return out.String()
}

// A field with one crop is laid as it was before there were parts: the sums are from the code of
// step 1 (LLM-1635).
func TestFieldWithOneCropIsAsBefore(t *testing.T) {
	f := buildFieldWorld(t)
	f.placeOldCorn() // with a crib, so that none is laid
	for crop, want := range map[sim.ItemKind]string{"wheat": "77fd53ac1d4a284a", "carrots": "47d0553f6d505816", "corn": "4270154648d2c44f"} {
		spec := wheatAt(30, 10, 47, 24)
		spec.Crop = crop
		sum := fnv.New64a()
		fmt.Fprint(sum, looks(f.plan(spec)))
		if got := fmt.Sprintf("%016x", sum.Sum64()); got != want {
			t.Errorf("%s is laid otherwise: %s, want %s", crop, got, want)
		}
	}
}

// A part that has no tile of its own counts for nothing: outside of the field, on its fence only,
// or under a later one. Its farmer is not asked for either.
func TestFieldBedWithoutGround(t *testing.T) {
	f := buildFieldWorld(t)
	f.do(func(w *sim.World) { // no corn for Moses
		w.Actors[moses].RestockPolicy = &sim.RestockPolicy{Restock: w.Actors[moses].RestockPolicy.Restock[:2]}
	})
	spec := wheatAt(10, 10, 27, 25)
	plain := looks(f.plan(spec))
	spec.Beds = []sim.FieldBed{bedOf("corn", 40, 40, 50, 50), bedOf("corn", 27, 10, 30, 19)}
	if p := f.plan(spec); looks(p) != plain || len(p.Crops) != 1 || p.Crib != nil {
		t.Errorf("parts outside of the field change it: %+v", p.Crops)
	}
	carrots := bedOf("carrots", 12, 12, 18, 20)
	spec.Beds = []sim.FieldBed{carrots}
	plain = looks(f.plan(spec))
	spec.Beds = []sim.FieldBed{bedOf("corn", 13, 13, 17, 19), carrots}
	if p := f.plan(spec); looks(p) != plain || len(p.Crops) != 2 {
		t.Errorf("a part that is covered changes the field: %+v", p.Crops)
	}
	spec = wheatAt(10, 10, 21, 19)
	spec.Beds = []sim.FieldBed{bedOf("carrots", 0, 0, 50, 50)}
	if p := f.plan(spec); len(p.Problems) > 0 || len(p.Crops) != 1 || p.Crops[0].Crop != "carrots" {
		t.Errorf("all of it is carrots: %+v, %+v", p.Crops, p.Problems)
	}
}

// Corn that is left with no room for a plant brings no crib.
func TestFieldOfCornWithoutCorn(t *testing.T) {
	f := buildFieldWorld(t)
	spec := cornAt(10, 10, 25, 22)
	for y := 11; y <= 21; y++ {
		f.place("oak", 11, y)
	}
	spec.Beds = []sim.FieldBed{bedOf("wheat", 12, 10, 25, 22)}
	if p := f.plan(spec); len(p.Problems) > 0 || p.Crib != nil || len(p.Crops) != 1 || p.Crops[0].Crop != "wheat" {
		t.Errorf("crib %v, crops %+v, problems %+v", p.Crib, p.Crops, p.Problems)
	}
}

func TestFieldBedsRefused(t *testing.T) {
	f := buildFieldWorld(t)
	before := f.all()
	spec := wheatAt(10, 10, 21, 19)
	for want, beds := range map[error][]sim.FieldBed{
		sim.ErrFieldCrop: {bedOf("tobacco", 12, 12, 15, 15)},
		sim.ErrFieldBeds: slices.Repeat([]sim.FieldBed{bedOf("carrots", 12, 12, 15, 15)}, sim.MaxFieldBeds+1),
	} {
		spec.Beds = beds
		if _, err := f.w.Send(sim.LayField(spec, "tester")); !errors.Is(err, want) {
			t.Errorf("%v, want %v", err, want)
		}
	}
	// Moses harvests wheat only, from now on.
	f.do(func(w *sim.World) {
		w.Actors[moses].RestockPolicy = &sim.RestockPolicy{Restock: w.Actors[moses].RestockPolicy.Restock[:1]}
	})
	spec.Beds = []sim.FieldBed{bedOf("carrots", 12, 12, 15, 15)}
	if _, err := f.w.Send(sim.LayField(spec, "tester")); !errors.Is(err, sim.ErrFieldFarmer) {
		t.Errorf("carrots for a farmer of wheat: %v", err)
	}
	if after := f.all(); !slices.Equal(before, after) {
		t.Errorf("something has changed")
	}
}

// A part full of trees gets no plants, and the owner is told where.
func TestFieldBedWithoutRoom(t *testing.T) {
	f := buildFieldWorld(t)
	for x := 13; x <= 15; x++ {
		for y := 13; y <= 15; y++ {
			f.place("oak", x, y)
		}
	}
	spec := wheatAt(10, 10, 25, 22)
	spec.Beds = []sim.FieldBed{bedOf("carrots", 14, 14, 14, 14)}
	p := f.plan(spec)
	if !slices.Equal(codes(p), []string{"too_small"}) || len(p.Problems[0].Tiles) != 1 || p.Problems[0].Text != "There is no room for carrots in the part that you drew." {
		t.Errorf("%+v", p.Problems)
	}
}

// oldFields is like the live ones: wheat beside carrots with no free column and one carrot in the
// wheat, owned by Moses, in no field. It gives the ids.
func (f *fieldWorld) oldFields() (ids []sim.VillageObjectID) {
	add := func(asset sim.AssetID, x, y int) {
		id := f.place(asset, x, y)
		if _, err := f.w.Send(sim.SetVillageObjectOwner(id, moses)); err != nil {
			f.Fatal(err)
		}
		ids = append(ids, id)
	}
	for y := 10; y <= 24; y += 2 {
		for x := 10; x <= 13; x++ {
			add("019e5f00-c401-7a10-9e00-000000000603", x, y)
		}
		for x := 14; x <= 20; x += 2 {
			add("019e5f00-c401-7a10-9e00-000000000576", x, y)
		}
	}
	add("019e5f00-c401-7a10-9e00-000000000603", 17, 15)
	return ids
}

func TestMakeFieldOfWhatStands(t *testing.T) {
	f := buildFieldWorld(t)
	ids := f.oldFields()
	const wheat = "019e5f00-c401-7a10-9e00-000000000576"
	far := f.place(wheat, 40, 10)         // too far away
	stranger := f.place(wheat, 22, 10)    // nobody's
	f.place("apple", 12, 26)              // no field crop
	corn := f.lay(cornAt(14, 28, 25, 37)) // in a field of its own, close by
	f.do(func(w *sim.World) {
		w.VillageObjects[ids[0]].LoiterOffsetX, w.VillageObjects[ids[0]].LoiterOffsetY = intOf(0), intOf(-2)
	})
	before, known := f.all(), f.forage()

	r, err := f.w.Send(sim.PlanMakeField(ids[5]))
	if err != nil {
		t.Fatal(err)
	}
	want := []sim.PlantedCrop{{Crop: "wheat", Name: "Wheat", Plants: 32}, {Crop: "carrots", Name: "Carrots", Plants: 33}}
	if look := r.(sim.MadeField); look.FieldID != "" || !reflect.DeepEqual(look.Crops, want) || !slices.Equal(before, f.all()) {
		t.Errorf("the look is %+v", look.Crops)
	}
	key := r.(sim.MadeField).Key
	bridge := f.place(wheat, 22, 14) // nobody's yet
	if _, err := f.w.Send(sim.SetVillageObjectOwner(bridge, moses)); err != nil {
		t.Fatal(err)
	}
	f.events = nil
	if _, err := f.w.Send(sim.MakeField(ids[5], key)); !errors.Is(err, sim.ErrFieldChanged) || len(f.events) > 0 {
		t.Errorf("with a plant more than he was asked about: %v, %d events", err, len(f.events))
	}
	if _, err := f.w.Send(sim.DeleteVillageObject(bridge)); err != nil {
		t.Fatal(err)
	}
	f.do(func(*sim.World) { f.events = nil })
	r, err = f.w.Send(sim.MakeField(ids[5], key))
	if err != nil {
		t.Fatal(err)
	}
	made := r.(sim.MadeField)
	slices.Sort(ids)
	if !slices.Equal(made.Plants, ids) || !reflect.DeepEqual(made.Crops, want) {
		t.Errorf("made of %d plants, %+v", len(made.Plants), made.Crops)
	}
	told := 0
	f.do(func(w *sim.World) {
		for _, id := range ids {
			o := w.VillageObjects[id]
			if !o.HasTag("field:"+made.FieldID) || o.LoiterOffsetX == nil || *o.LoiterOffsetX != 0 || *o.LoiterOffsetY != 1 || *o.Refreshes[0].AvailableQuantity != 2 || o.OwnerActorID != moses {
				t.Fatalf("a plant is %+v", o)
			}
		}
		for _, id := range append([]sim.VillageObjectID{far, stranger}, corn.Plants[0].ID) {
			if w.VillageObjects[id].HasTag("field:" + made.FieldID) {
				t.Errorf("%s is in the field too", id)
			}
		}
		for _, e := range f.events {
			if e, ok := e.(*sim.VillageObjectsChanged); ok {
				for _, o := range e.Objects {
					if o.Place == nil || o.Place.LoiterOffsetY == nil || o.Place.EffectiveY != 1 || len(o.Tags) != 1 {
						t.Errorf("the pages hear %+v", o)
					}
				}
				told += len(e.Objects)
			}
		}
	})
	if told != len(ids) || !reflect.DeepEqual(f.forage(), known) {
		t.Errorf("the pages hear of %d plants; Moses knows of %v, knew of %v", told, f.forage(), known)
	}

	// It is a field as any other: one fence goes around both crops, and Moses still gets in.
	if _, err := f.w.Send(sim.DeleteVillageObject(stranger)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Send(sim.RemoveField(corn.FieldID)); err != nil {
		t.Fatal(err)
	}
	r, err = f.w.Send(sim.FenceField(made.FieldID, sim.AssetZigzagFence, "tester"))
	if err != nil {
		t.Fatalf("the fence: %v", err)
	}
	fence := r.(*sim.FieldPlan)
	if fence.Gate == nil || !fence.Outline.Has(10, 10) || !fence.Outline.Has(20, 24) {
		t.Errorf("the fence is %+v", fence.Outline)
	}
	f.do(func(w *sim.World) {
		grid, _ := sim.BuildWalkGrid(w)
		for _, id := range ids {
			// He is at a plant within one tile of the place below it, which can be a tile of the fence.
			at, there := w.VillageObjects[id].Pos.Tile(), false
			for i := range 9 {
				there = there || sim.FindPath(grid, w.Actors[moses].Pos, sim.TilePos{X: at.X + i%3 - 1, Y: at.Y + i/3}) != nil
			}
			if !there {
				t.Errorf("Moses cannot get to the plant on %v", at)
			}
		}
	})
	if r, err := f.w.Send(sim.RemoveField(made.FieldID)); err != nil || r.(sim.RemovedField).Plants != len(ids) {
		t.Errorf("removed %+v, %v", r, err)
	}
}

func cornAt(x1, y1, x2, y2 int) sim.FieldSpec {
	spec := wheatAt(x1, y1, x2, y2)
	spec.Crop = "corn"
	return spec
}

func TestMakeFieldRefused(t *testing.T) {
	f := buildFieldWorld(t)
	const wheat = "019e5f00-c401-7a10-9e00-000000000576"
	laid := f.lay(wheatAt(10, 10, 21, 19))
	alone := f.place(wheat, 50, 10)
	for _, id := range []sim.VillageObjectID{"nothing", "farm", f.place("apple", 60, 10), laid.Plants[0].ID} {
		if _, err := f.w.Send(sim.MakeField(id, "")); !errors.Is(err, sim.ErrNoLoosePlant) {
			t.Errorf("%s: %v", id, err)
		}
	}
	var refused sim.ErrFieldRefused
	if _, err := f.w.Send(sim.MakeField(alone, "")); !errors.As(err, &refused) || refused.Plan.Problems[0].Code != "too_small" {
		t.Errorf("one plant: %v", err)
	}
	var one sim.VillageObjectID
	for i := range sim.MaxFieldPlants + 1 {
		one = f.place(wheat, -90+i%40, -40+i/40)
	}
	if _, err := f.w.Send(sim.PlanMakeField(one)); !errors.As(err, &refused) || refused.Plan.Problems[0].Code != "too_large" {
		t.Errorf("too many: %v", err)
	}
}
