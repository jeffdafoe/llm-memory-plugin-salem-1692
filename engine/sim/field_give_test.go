package sim_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// field_give_test.go — LLM-1668: a field gets another farmer.

const ann sim.ActorID = "ann"

// annCanFarm gives Ann a place of work, east of James Farm, and a trade.
func (f *fieldWorld) annCanFarm() {
	house := f.place("house", 20, -20)
	f.do(func(w *sim.World) {
		w.VillageObjects[house].DisplayName = "Ann's House"
		w.Actors[ann].WorkStructureID = sim.StructureID(house)
		w.Actors[ann].Attributes = map[string][]byte{"herbalist": []byte(`{"flavor":"kind","restock":[{"item":"sage","source":"forage","max":5}]}`)}
		sim.RebuildRestockPolicy(w.Actors[ann])
	})
}

// give looks first, and checks that the look changes nothing.
func (f *fieldWorld) give(id string, to sim.ActorID) *sim.FieldPlan {
	f.Helper()
	before, key := f.all(), f.standing(id).Key
	r, err := f.w.Send(sim.PlanGiveField(id, key, to, "tester"))
	if err != nil {
		f.Fatalf("look: %v", err)
	}
	if !slices.Equal(before, f.all()) {
		f.Fatal("the look has changed the village")
	}
	look := r.(*sim.FieldPlan)
	r, err = f.w.Send(sim.GiveField(id, look.Given.Key, to, "tester"))
	if err != nil {
		f.Fatalf("give: %v", err)
	}
	p := r.(*sim.FieldPlan)
	if p.Given.Crib != look.Given.Crib || !slices.Equal(p.Given.Lines, look.Given.Lines) || (p.Crib == nil) != (look.Crib == nil) {
		f.Errorf("the look was %+v, done is %+v", look.Given, p.Given)
	}
	return p
}

// sent is what somebody's turn tells him to harvest: how many plants of each.
func (f *fieldWorld) sent(id sim.ActorID) map[string]int {
	out := map[string]int{}
	if v := perception.Build(f.w.Published(), id, nil).Forage; v != nil {
		for _, item := range v.Items {
			out[item.ItemLabel] = item.BushCount
		}
	}
	return out
}

func (f *fieldWorld) limits(id sim.ActorID) map[sim.ItemKind]int {
	out := map[sim.ItemKind]int{}
	f.do(func(w *sim.World) {
		for _, e := range w.Actors[id].RestockPolicy.ForageEntries() {
			out[e.Item] = e.Max
		}
	})
	return out
}

func TestGiveField(t *testing.T) {
	f := buildFieldWorld(t)
	f.annCanFarm()
	f.do(func(w *sim.World) { w.Actors[moses].RestockPolicy.Restock[1].Max = 17 }) // carrots
	spec := wheatAt(20, 10, 33, 21)
	spec.Beds = []sim.FieldBed{bedOf("carrots", 20, 10, 26, 21)}
	laid := f.lay(spec)
	other := f.lay(wheatAt(40, 10, 51, 19)) // stays with Moses
	before := f.plants(laid.FieldID)
	if got := f.standing(laid.FieldID); got.Farmer != "Moses James" || len(got.Takers) != 1 || got.Takers[0] != (sim.FieldFarmer{ID: ann, Name: "Ann"}) {
		t.Errorf("it can be given to %+v", got.Takers)
	}
	f.do(func(*sim.World) { f.events = nil })
	p := f.give(laid.FieldID, ann)
	if want := []sim.GivenLine{{Name: "Wheat", Max: 30}, {Name: "Carrots", Max: 17}}; !slices.Equal(p.Given.Lines, want) || p.Given.From != "Moses James" || p.Given.To != "Ann" || p.Given.Crib != "" {
		t.Errorf("Ann gets %+v", p.Given)
	}
	after := f.plants(laid.FieldID)
	for id, was := range before {
		if now := after[id]; now.OwnerActorID != ann || now.Pos != was.Pos || stockOf(now) != stockOf(was) {
			t.Fatalf("a plant is %+v", now)
		}
	}
	// She is sent there on the same day, and he is not any more.
	if got := f.sent(ann); got["wheat"]+got["carrots"] != len(before) {
		t.Errorf("Ann is told of %v, there are %d", got, len(before))
	}
	if got := f.sent(moses); got["wheat"] != len(other.Plants) || got["carrots"] != 0 {
		t.Errorf("Moses is told of %v, he has %d", got, len(other.Plants))
	}
	f.do(func(w *sim.World) {
		for id := range before {
			if _, knows := w.Actors[moses].KnownPlaces[sim.PlaceRef(id)]; knows {
				t.Fatal("Moses still knows a plant of it")
			}
		}
		if raw := string(w.Actors[ann].Attributes["herbalist"]); !strings.Contains(raw, `"carrots"`) || !strings.Contains(raw, `"kind"`) || !strings.Contains(raw, `"sage"`) {
			t.Errorf("what is saved of Ann is %s", raw)
		}
		told := 0
		for _, e := range f.events {
			if e, ok := e.(*sim.VillageObjectsChanged); ok {
				for _, o := range e.Objects {
					if o.Place != nil && o.Place.Owner == ann {
						told++
					}
				}
			}
		}
		if told != len(before) {
			t.Errorf("the pages hear of %d new owners", told)
		}
	})
	if got := f.limits(ann); got["wheat"] != 30 || got["carrots"] != 17 || got["sage"] != 5 {
		t.Errorf("Ann's limits are %v", got)
	}

	// Undone: his again, and her lines are gone but for the one that was set by hand since.
	if got := f.last().What; got != "Field given away to Ann (wheat and carrots)" {
		t.Errorf("the step is called %q", got)
	}
	f.do(func(w *sim.World) {
		w.Actors[ann].Attributes["herbalist"] = []byte(strings.Replace(string(w.Actors[ann].Attributes["herbalist"]), `"max":30`, `"max":12`, 1))
		sim.RebuildRestockPolicy(w.Actors[ann])
	})
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); err != nil {
		t.Fatal(err)
	}
	if got := f.sent(moses); got["wheat"]+got["carrots"] != len(before)+len(other.Plants) {
		t.Errorf("after the undo Moses is told of %v", got)
	}
	if got := f.sent(ann); got["wheat"]+got["carrots"] != 0 {
		t.Errorf("after the undo Ann is told of %v", got)
	}
	if got := f.limits(ann); got["wheat"] != 12 || got["carrots"] != 0 || got["sage"] != 5 {
		t.Errorf("after the undo Ann's limits are %v", got)
	}
}

func TestGiveFieldRefused(t *testing.T) {
	f := buildFieldWorld(t)
	f.annCanFarm()
	laid := f.lay(wheatAt(20, 10, 33, 21))
	key := f.standing(laid.FieldID).Key
	before := f.all()
	try := func(what string, to sim.ActorID, want error) {
		t.Helper()
		if _, err := f.w.Send(sim.GiveField(laid.FieldID, key, to, "tester")); !errors.Is(err, want) {
			t.Errorf("%s: %v", what, err)
		}
	}
	try("who has it", moses, sim.ErrFieldTaker)
	try("nobody", "", sim.ErrFieldTaker)
	try("a cow", cowID, sim.ErrFieldTaker)
	f.do(func(w *sim.World) {
		w.Actors[ann].Attributes["herbalist"] = []byte(`{"restock":[{"item":"wheat","source":"buy","max":20}]}`)
		sim.RebuildRestockPolicy(w.Actors[ann])
	})
	try("who buys wheat", ann, sim.ErrFieldTaker)
	if got := f.standing(laid.FieldID).Takers; len(got) != 0 {
		t.Errorf("offered are %+v", got)
	}
	f.do(func(w *sim.World) { w.Actors[ann].RestockPolicy, w.Actors[ann].Attributes = nil, nil })
	try("who has no trade", ann, sim.ErrFieldTaker)
	if _, err := f.w.Send(sim.GiveField(laid.FieldID, "another", ann, "tester")); !errors.Is(err, sim.ErrFieldChanged) {
		t.Errorf("a field as it was before: %v", err)
	}
	if !slices.Equal(before, f.all()) {
		t.Error("something has changed")
	}
}

// Behind the river she cannot get to it.
func TestGiveFieldThatCannotBeReached(t *testing.T) {
	f := buildFieldWorld(t)
	f.annCanFarm()
	laid := f.lay(wheatAt(20, 10, 33, 21))
	f.do(func(w *sim.World) { // water around her house
		land := w.Terrain.Where()
		for y := -26; y <= -14; y++ {
			for x := 14; x <= 26; x++ {
				if y == -26 || y == -14 || x == 14 || x == 26 {
					w.Terrain.Data[land.Index(x, y)] = sim.TerrainDeepWater
				}
			}
		}
	})
	r, err := f.w.Send(sim.PlanGiveField(laid.FieldID, f.standing(laid.FieldID).Key, ann, "tester"))
	if err != nil {
		t.Fatal(err)
	}
	var refused sim.ErrFieldRefused
	if _, err := f.w.Send(sim.GiveField(laid.FieldID, r.(*sim.FieldPlan).Given.Key, ann, "tester")); !errors.As(err, &refused) || !slices.Contains(codes(refused.Plan), "no_way") {
		t.Errorf("behind the water: %v", err)
	}
	if got := f.limits(ann); got["wheat"] != 0 {
		t.Errorf("Ann has a line all the same: %v", got)
	}
}

// cribsOf is the corn in each crib of somebody.
func (f *fieldWorld) cribs(owner sim.ActorID) (corn []int) {
	f.do(func(w *sim.World) {
		for _, o := range w.VillageObjects {
			if o.AssetID == sim.AssetCornCrib && o.OwnerActorID == owner {
				corn = append(corn, *o.Refreshes[0].AvailableQuantity)
			}
		}
	})
	slices.Sort(corn)
	return corn
}

// The crib goes with the only corn of the old farmer. With other corn it stays with him, and the
// new farmer gets one of her own.
func TestGiveFieldOfCorn(t *testing.T) {
	f := buildFieldWorld(t)
	f.annCanFarm()
	f.placeOldCorn()
	p := f.give(oldCorn, ann)
	if p.Given.Crib != "goes" || p.Given.Baskets != 400 || p.Crib != nil || p.Given.Lines[0] != (sim.GivenLine{Name: "Corn", Max: 30}) {
		t.Errorf("given is %+v, crib %v", p.Given, p.Crib)
	}
	if a, m := f.cribs(ann), f.cribs(moses); !slices.Equal(a, []int{400}) || len(m) != 0 {
		t.Errorf("the cribs: Ann %v, Moses %v", a, m)
	}
	before := f.all()
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.cribs(moses), []int{400}) || slices.Equal(before, f.all()) {
		t.Errorf("after the undo Moses has %v", f.cribs(moses))
	}

	second := f.lay(cornAt(30, 10, 44, 22))
	before = f.all()
	// The crib of somebody else on the field: a look does not make it his.
	f.do(func(w *sim.World) { w.VillageObjects["crib"].OwnerActorID = cowID })
	look := func() *sim.FieldPlan {
		r, err := f.w.Send(sim.PlanGiveField(oldCorn, f.standing(oldCorn).Key, ann, "tester"))
		if err != nil {
			t.Fatal(err)
		}
		return r.(*sim.FieldPlan)
	}
	if p := look(); p.Given.Crib != "" || p.Crib == nil {
		t.Errorf("with the crib of somebody else: %+v, a new crib %v", p.Given, p.Crib)
	}
	f.give(oldCorn, ann) // and neither does the giving
	f.do(func(w *sim.World) {
		if o := w.VillageObjects["crib"]; o.OwnerActorID != cowID || *o.Refreshes[0].AvailableQuantity != 400 {
			t.Errorf("the crib is of %q", o.OwnerActorID)
		}
	})
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); err != nil {
		t.Fatal(err)
	}
	f.do(func(w *sim.World) { w.VillageObjects["crib"].OwnerActorID = moses })
	// Something comes to stand where the new crib was shown.
	first := look()
	at := first.Crib.Pos.Tile()
	lamp := f.place("lamp", at.X, at.Y)
	if _, err := f.w.Send(sim.GiveField(oldCorn, first.Given.Key, ann, "tester")); !errors.Is(err, sim.ErrFieldChanged) {
		t.Errorf("a crib elsewhere than it was shown: %v", err)
	}
	if _, err := f.w.Send(sim.DeleteVillageObject(lamp)); err != nil {
		t.Fatal(err)
	}
	// The other corn goes between the look and the giving: then the crib would go along, and
	// nobody was told so.
	shown := look().Given.Key
	if _, err := f.w.Send(sim.RemoveField(second.FieldID)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Send(sim.GiveField(oldCorn, shown, ann, "tester")); !errors.Is(err, sim.ErrFieldChanged) {
		t.Errorf("other terms than those shown: %v", err)
	}
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); err != nil {
		t.Fatal(err)
	}
	p = f.give(oldCorn, ann)
	if p.Given.Crib != "stays" || p.Crib == nil || p.Gate != nil {
		t.Errorf("given is %+v, a new crib %v", p.Given, p.Crib)
	}
	if a, m := f.cribs(ann), f.cribs(moses); !slices.Equal(a, []int{0}) || !slices.Equal(m, []int{400}) {
		t.Errorf("the cribs: Ann %v, Moses %v", a, m)
	}
	f.do(func(w *sim.World) {
		if o := w.VillageObjects["crib"]; !slices.Equal(o.Tags, []string{"field:" + second.FieldID}) {
			t.Errorf("the crib of Moses is part of %v", o.Tags)
		}
	})
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); err != nil {
		t.Fatal(err)
	}
	if got := f.all(); !slices.Equal(got, before) {
		t.Errorf("after the undo\n%s\nwas\n%s", strings.Join(got, "\n"), strings.Join(before, "\n"))
	}
}

// Two fields of corn with a crib each come to one farmer, and he gives one away. The crib that he
// keeps is part of no field, because the other one has its own.
func TestGiveOneOfTwoFieldsWithCribs(t *testing.T) {
	f := buildFieldWorld(t)
	f.annCanFarm()
	f.placeOldCorn()
	f.give(oldCorn, ann)
	second := f.lay(cornAt(30, 10, 44, 22)) // Moses has no crib any more, so a new one comes with it
	f.give(second.FieldID, ann)
	if got := f.cribs(ann); !slices.Equal(got, []int{0, 400}) {
		t.Fatalf("Ann's cribs hold %v", got)
	}
	f.give(oldCorn, moses)
	tagged := map[string]int{}
	f.do(func(w *sim.World) {
		for _, o := range w.VillageObjects {
			if o.AssetID == sim.AssetCornCrib {
				for _, tag := range o.Tags {
					tagged[tag]++
				}
			}
		}
	})
	if tagged["field:"+second.FieldID] != 1 || !slices.Equal(f.cribs(ann), []int{0, 400}) || !slices.Equal(f.cribs(moses), []int{0}) {
		t.Errorf("cribs by field %v; Ann has %v, Moses %v", tagged, f.cribs(ann), f.cribs(moses))
	}
}

// He is away when his field is given to Ann. She gets his limit, and he has it again after the undo.
func TestGiveTheFieldOfSomebodyAway(t *testing.T) {
	f := buildFieldWorld(t)
	f.annCanFarm()
	f.do(func(w *sim.World) { w.Actors[moses].RestockPolicy.Restock[0].Max = 70 })
	laid := f.lay(wheatAt(20, 10, 33, 21))
	key := f.standing(laid.FieldID).Key
	f.do(func(w *sim.World) { // in one step, as in TestUndoGiveWhileAway
		him := w.Actors[moses]
		w.AwayActors = map[sim.ActorID]*sim.Actor{moses: him}
		delete(w.Actors, moses)
		defer func() { w.Actors[moses], w.AwayActors = him, nil }()
		r, err := sim.PlanGiveField(laid.FieldID, key, ann, "tester").Fn(w)
		if err != nil {
			t.Error(err)
			return
		}
		given := r.(*sim.FieldPlan).Given
		if given.From != "Moses James" || given.Lines[0].Max != 70 {
			t.Errorf("given is %+v", given)
		}
		if _, err := sim.GiveField(laid.FieldID, given.Key, ann, "tester").Fn(w); err != nil {
			t.Error(err)
			return
		}
		ref := sim.PlaceRef(laid.Plants[0].ID)
		if him.KnownPlaces[ref] != nil {
			t.Error("he still knows it")
		}
		step, _ := sim.LastFieldStep().Fn(w)
		if _, err := sim.UndoField(step.(sim.FieldStep).ID).Fn(w); err != nil || him.KnownPlaces[ref] == nil {
			t.Errorf("after the undo he does not know it: %v", err)
		}
	})
}

// She is away when it is undone: her lines go all the same.
func TestUndoGiveWhileAway(t *testing.T) {
	f := buildFieldWorld(t)
	f.annCanFarm()
	laid := f.lay(wheatAt(20, 10, 33, 21))
	f.give(laid.FieldID, ann)
	undo := sim.UndoField(f.last().ID)
	f.do(func(w *sim.World) { // all in one step: somebody away needs more than this test has
		a := w.Actors[ann]
		w.AwayActors = map[sim.ActorID]*sim.Actor{ann: a}
		delete(w.Actors, ann)
		_, err := undo.Fn(w)
		w.Actors[ann], w.AwayActors = a, nil
		if err != nil || strings.Contains(string(a.Attributes["herbalist"]), "wheat") || a.KnownPlaces[sim.PlaceRef(laid.Plants[0].ID)] != nil {
			t.Errorf("%v, she still has %s", err, a.Attributes["herbalist"])
		}
	})
}

// With two cribs the corn goes where there is more room.
func TestHarvestFillsBothCribs(t *testing.T) {
	f := buildFieldWorld(t)
	f.placeOldCorn()
	f.do(func(w *sim.World) {
		two := sim.CloneVillageObject(w.VillageObjects["crib"])
		two.ID, two.Pos = "a-crib", sim.TilePos{X: 30, Y: 4}.Center()
		two.Refreshes[0].AvailableQuantity = intOf(300)
		w.VillageObjects[two.ID] = two
		n := 0
		for _, o := range w.VillageObjects {
			if strings.HasPrefix(string(o.ID), "corn-") && n < 6 {
				o.CurrentState = "autumn"
				n++
			}
		}
		at := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
		sim.RegrowObjects(at).Fn(w)
	})
	if got := f.cribs(moses); got[0]+got[1] != 700+6*24 || got[1] > 424 {
		t.Errorf("the cribs hold %v", got)
	}
}
