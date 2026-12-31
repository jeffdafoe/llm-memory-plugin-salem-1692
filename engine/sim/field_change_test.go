package sim_test

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// field_change_test.go — LLM-1668: a field that stands is made larger or smaller and moved, and
// what the field tool did is taken back.

func (f *fieldWorld) standing(id string) sim.StandingField {
	f.Helper()
	r, err := f.w.Send(sim.LookAtField(id))
	if err != nil {
		f.Fatalf("look at %s: %v", id, err)
	}
	return r.(sim.StandingField)
}

// changeTo is a change of the field to the outline with these corners, after a move.
func (f *fieldWorld) changeTo(id string, dx, dy, x1, y1, x2, y2 int) sim.FieldChange {
	f.Helper()
	return sim.FieldChange{FieldID: id, Key: f.standing(id).Key, Shift: sim.TileOffset{DX: dx, DY: dy},
		From: sim.TilePos{X: x1, Y: y1}, To: sim.TilePos{X: x2, Y: y2}}
}

// change looks first, and checks that the look changes nothing and is what then happens.
func (f *fieldWorld) change(c sim.FieldChange) *sim.FieldPlan {
	f.Helper()
	before := f.all()
	r, err := f.w.Send(sim.PlanFieldChange(c, "tester"))
	if err != nil {
		f.Fatalf("look: %v", err)
	}
	if !slices.Equal(before, f.all()) {
		f.Fatal("the look has changed the village")
	}
	look := r.(*sim.FieldPlan)
	f.do(func(*sim.World) { f.events = nil })
	r, err = f.w.Send(sim.ChangeField(c, "tester"))
	if err != nil {
		f.Fatalf("change: %v", err)
	}
	p := r.(*sim.FieldPlan)
	if looks(p) != looks(look) || len(p.Kept) != len(look.Kept) || !slices.Equal(p.Gone, look.Gone) {
		f.Error("the look was not what happened")
	}
	return p
}

// plants is the plants of a field by id, as they are now.
func (f *fieldWorld) plants(id string) map[sim.VillageObjectID]*sim.VillageObject {
	out := map[sim.VillageObjectID]*sim.VillageObject{}
	f.do(func(w *sim.World) {
		for oid, o := range w.VillageObjects {
			if o.HasTag("field:"+id) && w.Assets[o.AssetID].Category == "crops" {
				out[oid] = sim.CloneVillageObject(o)
			}
		}
	})
	return out
}

func stockOf(o *sim.VillageObject) string {
	out := ""
	for _, r := range o.Refreshes {
		out += fmt.Sprint(*r.AvailableQuantity, " ", *r.MaxQuantity, " ", r.LastRefreshAt)
	}
	return out
}

// sound checks that the fence of a field is one closed ring on its outline with a gate, that each
// piece has the picture of its tile, that no piece is left elsewhere, and who gets in.
func (f *fieldWorld) sound(id string, inside sim.TilePos) {
	f.Helper()
	at := f.standing(id)
	f.do(func(w *sim.World) {
		pieces, gate := map[sim.TilePos]*sim.VillageObject{}, map[sim.TilePos]bool{}
		for _, o := range w.VillageObjects {
			switch {
			case o.AssetID == at.Fence:
				pieces[o.Pos.Tile()] = o
			case o.AssetID == sim.AssetFenceGate && o.HasTag("field:"+id):
				for dx := -2; dx <= 1; dx++ {
					gate[sim.TilePos{X: o.Pos.Tile().X + dx, Y: o.Pos.Tile().Y}] = true
				}
			}
		}
		o := at.Outline
		for y := o.Y; y < o.Y+o.H; y++ {
			for x := o.X; x < o.X+o.W; x++ {
				if x > o.X && x < o.X+o.W-1 && y > o.Y && y < o.Y+o.H-1 {
					continue
				}
				if t := (sim.TilePos{X: x, Y: y}); (pieces[t] != nil) == gate[t] {
					f.Errorf("on the line at %v: fence %v, gate %v", t, pieces[t] != nil, gate[t])
				}
			}
		}
		for t, piece := range pieces {
			if piece.HasTag("field:"+id) && (t.X > o.X && t.X < o.X+o.W-1 && t.Y > o.Y && t.Y < o.Y+o.H-1 || !o.Has(t.X, t.Y)) {
				f.Errorf("a piece of it is left at %v", t)
			}
			if odd := strings.HasSuffix(piece.CurrentState, "-odd"); odd != ((t.X+t.Y)&1 == 1) {
				f.Errorf("at %v is the picture %s", t, piece.CurrentState)
			}
		}
		if len(gate) != 4 {
			f.Errorf("the gate covers %v", gate)
		}
	})
	if person, cow := f.ways(sim.TilePos{X: 0, Y: -17}, inside); !person || cow {
		f.Errorf("into the field: a person %v, a cow %v", person, cow)
	}
}

func TestFieldMadeLarger(t *testing.T) {
	f := buildFieldWorld(t)
	spec := wheatAt(20, 10, 33, 21)
	spec.Beds = []sim.FieldBed{bedOf("carrots", 20, 10, 25, 21)}
	laid := f.lay(spec)
	before := f.plants(laid.FieldID)
	p := f.change(f.changeTo(laid.FieldID, 0, 0, 14, 10, 39, 25)) // west, east and south
	after := f.plants(laid.FieldID)
	if len(p.Gone) > 0 || len(p.Kept) != len(before) || len(after) != len(before)+len(p.Plants) {
		t.Errorf("kept %d of %d, %d new, %d gone, %d stand", len(p.Kept), len(before), len(p.Plants), len(p.Gone), len(after))
	}
	for id, was := range before {
		if now := after[id]; now == nil || now.Pos != was.Pos || stockOf(now) != stockOf(was) || now.CurrentState != was.CurrentState {
			t.Fatalf("a plant that stood is %+v, was %+v", now, was)
		}
	}
	west, east, south, ripe := 0, 0, 0, 0
	for _, o := range p.Plants {
		at, wheat := o.Pos.Tile(), o.DisplayName == "Wheat"
		if at.X > 20 && at.X < 33 && at.Y > 10 && at.Y < 21 {
			t.Errorf("a new plant on the old ground at %v", at)
		}
		if at.X <= 14 || at.X >= 39 || at.Y <= 10 || at.Y >= 25 {
			t.Errorf("a new plant outside at %v", at)
		}
		if at.X < 20 {
			west++
			if wheat {
				t.Errorf("wheat beside the carrots at %v", at)
			}
		}
		if at.X > 33 {
			east++
			if !wheat {
				t.Errorf("carrots beside the wheat at %v", at)
			}
		}
		if at.Y > 21 {
			south++
		}
		if *o.Refreshes[0].AvailableQuantity > 0 {
			ripe++
		}
		for _, other := range after {
			if other.ID != o.ID && math.Abs(other.Pos.X-o.Pos.X) < 13 && math.Abs(other.Pos.Y-o.Pos.Y) < 13 {
				t.Errorf("%s and %s stand in each other at %v", o.DisplayName, other.DisplayName, o.Pos)
			}
		}
	}
	if west < 15 || east < 10 || south < 15 || ripe > len(p.Plants)/3 {
		t.Errorf("new are %d in the west, %d in the east, %d in the south; %d are ripe", west, east, south, ripe)
	}
	if got := f.standing(laid.FieldID); got.Outline != (sim.Area{X: 14, Y: 10, W: 26, H: 16}) || got.Fence != sim.AssetZigzagFence || len(got.Crops) != 2 {
		t.Errorf("it stands as %+v", got)
	}
	f.sound(laid.FieldID, sim.TilePos{X: 37, Y: 23})
	if known := f.forage(); known["wheat"]+known["carrots"] != len(after) {
		t.Errorf("Moses knows of %v, there are %d", known, len(after))
	}
	for _, at := range p.Earth {
		if at.X > 22 && at.X < 31 && at.Y > 12 && at.Y < 19 {
			t.Errorf("the old ground is painted again at %v", at)
		}
	}
}

// New columns go on where the old ones are.
func TestFieldLargerGoesOnInItsRows(t *testing.T) {
	f := buildFieldWorld(t)
	laid := f.lay(wheatAt(20, 10, 34, 20))
	p := f.change(f.changeTo(laid.FieldID, 0, 0, 20, 10, 34, 30))
	for _, o := range p.Plants {
		near := math.Inf(1)
		for _, old := range p.Kept {
			near = min(near, math.Abs(old.Pos.X-o.Pos.X))
		}
		if near > 7 {
			t.Errorf("a new plant is %v px beside the old columns", near)
		}
	}
	if len(p.Plants) < 30 {
		t.Errorf("only %d new plants", len(p.Plants))
	}
}

func TestFieldMadeSmaller(t *testing.T) {
	f := buildFieldWorld(t)
	laid := f.lay(wheatAt(20, 10, 39, 25))
	before := f.plants(laid.FieldID)
	p := f.change(f.changeTo(laid.FieldID, 0, 0, 24, 10, 34, 20))
	after := f.plants(laid.FieldID)
	if len(p.Plants) > 0 || len(after) != len(p.Kept) || len(p.Kept)+len(p.Gone) != len(before) || len(p.Gone) == 0 {
		t.Errorf("%d kept, %d new, %d gone of %d", len(p.Kept), len(p.Plants), len(p.Gone), len(before))
	}
	for id, was := range before {
		at := was.Pos.Tile()
		stays := at.X > 24 && at.X < 34 && at.Y > 10 && at.Y < 20
		if now := after[id]; (now != nil) != stays || now != nil && (now.Pos != was.Pos || stockOf(now) != stockOf(was)) {
			t.Errorf("the plant on %v is %+v", at, now)
		}
	}
	f.sound(laid.FieldID, sim.TilePos{X: 28, Y: 16})
	if known := f.forage(); known["wheat"] != len(after) {
		t.Errorf("Moses knows of %v, there are %d", known, len(after))
	}
}

// Moved by an odd number of tiles over its own old place, and onto a tree. Everything keeps its id.
func TestFieldMoved(t *testing.T) {
	f := buildFieldWorld(t)
	oak := f.place("oak", 40, 20)
	laid := f.lay(wheatAt(20, 10, 33, 22))
	before := f.plants(laid.FieldID)
	p := f.change(f.changeTo(laid.FieldID, 9, 4, 29, 14, 42, 26))
	after := f.plants(laid.FieldID)
	if len(p.Plants) > 0 || len(after)+len(p.Gone) != len(before) || len(p.Gone) > 1 {
		t.Errorf("%d stand, %d stood, %d new, %d gone", len(after), len(before), len(p.Plants), len(p.Gone))
	}
	beside := 0
	for id, now := range after {
		was := before[id]
		if was == nil || stockOf(now) != stockOf(was) {
			t.Fatalf("a plant is %+v, was %+v", now, was)
		}
		if now.Pos.X != was.Pos.X+9*32 || now.Pos.Y != was.Pos.Y+4*32 {
			beside++
		}
		if now.Pos.Tile() == (sim.TilePos{X: 40, Y: 20}) {
			t.Error("a plant stands on the oak")
		}
	}
	if beside > 3 {
		t.Errorf("%d plants stand elsewhere, for one oak", beside)
	}
	f.do(func(w *sim.World) {
		if w.VillageObjects[oak] == nil {
			t.Error("the oak is gone")
		}
		// The pages hear of it in a few frames, and where each plant stands.
		places, groups := 0, 0
		for _, e := range f.events {
			switch e := e.(type) {
			case *sim.VillageObjectsChanged:
				groups++
				for _, o := range e.Objects {
					if o.Place != nil && w.VillageObjects[o.ID].Pos == o.Place.Pos {
						places++
					}
				}
			case *sim.VillageObjectMoved, *sim.VillageObjectDeleted, *sim.VillageObjectCreated:
				t.Errorf("an event of its own: %T", e)
			}
		}
		if places != len(after) || groups > 3 {
			t.Errorf("told of %d places in %d groups", places, groups)
		}
	})
	f.sound(laid.FieldID, sim.TilePos{X: 36, Y: 22})
	if known := f.forage(); known["wheat"] != len(after) {
		t.Errorf("Moses knows of %v, there are %d", known, len(after))
	}
}

// The crib goes with a field of corn, with what is in it. It stands still when the field only gets
// larger, unless that is where it stands.
func TestFieldOfCornMovedWithItsCrib(t *testing.T) {
	f := buildFieldWorld(t)
	f.placeOldCorn()
	crib := func() (at sim.TilePos, corn int) {
		f.do(func(w *sim.World) {
			o := w.VillageObjects["crib"]
			at, corn = o.Pos.Tile(), *o.Refreshes[0].AvailableQuantity
		})
		return at, corn
	}
	if _, err := f.w.Send(sim.FenceField(oldCorn, sim.AssetZigzagFence, "tester")); err != nil {
		t.Fatal(err)
	}
	o := f.standing(oldCorn).Outline
	f.change(f.changeTo(oldCorn, 0, 0, o.X, o.Y, o.X+o.W-1, o.Y+o.H+3))
	if at, _ := crib(); at != (sim.TilePos{X: 19, Y: 4}) {
		t.Errorf("the crib has gone to %v", at)
	}
	o = f.standing(oldCorn).Outline
	p := f.change(f.changeTo(oldCorn, 21, 5, o.X+21, o.Y+5, o.X+o.W+20, o.Y+o.H+4))
	if at, corn := crib(); at != (sim.TilePos{X: 40, Y: 9}) || corn != 400 || p.Crib == nil || !p.CribStands {
		t.Errorf("the crib is at %v with %d", at, corn)
	}
	// Up over the crib: it stands beside the field then.
	o = f.standing(oldCorn).Outline
	f.change(f.changeTo(oldCorn, 0, 0, o.X, o.Y-8, o.X+o.W-1, o.Y+o.H-1))
	if at, corn := crib(); f.standing(oldCorn).Outline.Has(at.X, at.Y) || corn != 400 {
		t.Errorf("the crib is at %v with %d", at, corn)
	}
	f.do(func(w *sim.World) {
		n := 0
		for _, o := range w.VillageObjects {
			if o.AssetID == sim.AssetCornCrib {
				n++
			}
		}
		if n != 1 {
			t.Errorf("there are %d cribs", n)
		}
	})
}

func TestFieldChangeRefused(t *testing.T) {
	f := buildFieldWorld(t)
	laid := f.lay(wheatAt(20, 10, 33, 21))
	f.place("lamp", 40, 15)
	f.lay(wheatAt(20, 30, 33, 41))
	before := f.all()
	for name, c := range map[string]struct {
		change sim.FieldChange
		want   string
	}{
		"a lamp inside":      {f.changeTo(laid.FieldID, 0, 0, 20, 10, 43, 21), "thing"},
		"a lamp on the line": {f.changeTo(laid.FieldID, 0, 0, 20, 10, 40, 21), "on_line"},
		"over another field": {f.changeTo(laid.FieldID, 0, 15, 20, 25, 33, 36), "crop"},
		"off the land":       {f.changeTo(laid.FieldID, 0, 0, 20, 10, 9000, 21), "off_land"},
		"moved far away":     {f.changeTo(laid.FieldID, 1<<60, 0, 20, 10, 33, 21), "off_land"},
		"too small":          {f.changeTo(laid.FieldID, 0, 0, 20, 10, 22, 21), "too_small"},
		"too long":           {f.changeTo(laid.FieldID, 0, 0, 20, 10, 33, 60), "too_large"},
	} {
		var refused sim.ErrFieldRefused
		if _, err := f.w.Send(sim.ChangeField(c.change, "tester")); !errors.As(err, &refused) || !slices.Contains(codes(refused.Plan), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.w.Send(sim.LookAtField("nothing")); !errors.Is(err, sim.ErrFieldNotFound) {
		t.Errorf("no such field: %v", err)
	}
	if !slices.Equal(before, f.all()) {
		t.Error("something has changed")
	}
	// Two look at the field, and the first moves the plants inside of the same outline.
	first, second := f.changeTo(laid.FieldID, 1, 0, 20, 10, 33, 21), f.changeTo(laid.FieldID, 1, 0, 20, 10, 33, 21)
	f.change(first)
	if _, err := f.w.Send(sim.ChangeField(second, "tester")); !errors.Is(err, sim.ErrFieldChanged) {
		t.Errorf("a field that was changed meanwhile: %v", err)
	}
}

// What stands among the plants of a field is in nobody's way when only its outline changes.
func TestFieldChangeWithSomethingInside(t *testing.T) {
	f := buildFieldWorld(t)
	laid := f.lay(wheatAt(20, 10, 33, 21))
	f.place("lamp", 26, 15)
	f.change(f.changeTo(laid.FieldID, 0, 0, 20, 10, 36, 21))
}

// Two fields share a side. The one goes away from it: the side stays for the other one.
func TestFieldMovedFromASharedFence(t *testing.T) {
	f := buildFieldWorld(t)
	a := f.lay(wheatAt(20, 10, 31, 21))
	b := f.lay(wheatAt(31, 10, 42, 21))
	f.change(f.changeTo(a.FieldID, -7, 0, 13, 10, 24, 21))
	f.sound(a.FieldID, sim.TilePos{X: 18, Y: 16})
	f.sound(b.FieldID, sim.TilePos{X: 36, Y: 16})
	// And back to it.
	f.change(f.changeTo(a.FieldID, 7, 0, 20, 10, 31, 21))
	f.sound(a.FieldID, sim.TilePos{X: 25, Y: 16})
	f.sound(b.FieldID, sim.TilePos{X: 36, Y: 16})
}

func TestFieldWithoutAFenceChanged(t *testing.T) {
	f := buildFieldWorld(t)
	spec := wheatAt(20, 10, 33, 21)
	spec.Fence = ""
	laid := f.lay(spec)
	o := f.standing(laid.FieldID).Outline
	p := f.change(f.changeTo(laid.FieldID, 0, 3, o.X, o.Y+3, o.X+o.W+5, o.Y+o.H+2))
	if p.Gate != nil || len(p.Fence) > 0 || len(p.Plants) < 8 || len(p.Gone) > 0 {
		t.Errorf("gate %v, %d pieces, %d new, %d gone", p.Gate, len(p.Fence), len(p.Plants), len(p.Gone))
	}
}

func (f *fieldWorld) last() sim.FieldStep {
	r, _ := f.w.Send(sim.LastFieldStep())
	return r.(sim.FieldStep)
}

// Everything that the tool does is taken back, step by step, and each time the village is as it
// was before.
func TestUndoField(t *testing.T) {
	f := buildFieldWorld(t)
	loose := f.oldFields()
	f.place("oak", 45, 14)
	var was [][]string
	var what []string
	var id string
	do := func(name string, step func() sim.Command) any {
		was = append(was, f.all())
		r, err := f.w.Send(step())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		what = append(what, name)
		if got := f.last().What; got != name {
			t.Errorf("the step is called %q, want %q", got, name)
		}
		return r
	}
	spec := wheatAt(30, 10, 41, 21)
	id = do("Field laid (wheat)", func() sim.Command { return sim.LayField(spec, "tester") }).(*sim.FieldPlan).FieldID
	do("Field changed (wheat)", func() sim.Command {
		return sim.ChangeField(f.changeTo(id, 5, 1, 35, 11, 49, 22), "tester")
	})
	do("Fence removed (wheat)", func() sim.Command { return sim.RemoveFieldFence(id) })
	do("Fence put up (wheat)", func() sim.Command { return sim.FenceField(id, sim.AssetZigzagFence, "tester") })
	r, err := f.w.Send(sim.PlanMakeField(loose[0]))
	if err != nil {
		t.Fatal(err)
	}
	do("Plants made a field (wheat and carrots)", func() sim.Command { return sim.MakeField(loose[0], r.(sim.MadeField).Key) })
	do("Field removed (wheat)", func() sim.Command { return sim.RemoveField(id) })

	for i := len(was) - 1; i >= 0; i-- {
		step := f.last()
		if step.What != what[i] {
			t.Fatalf("the newest step is %q, want %q", step.What, what[i])
		}
		now := f.all()
		if _, err := f.w.Send(sim.PlanUndoField(step.ID)); err != nil || !slices.Equal(now, f.all()) {
			t.Fatalf("asked for %q: %v", step.What, err)
		}
		if _, err := f.w.Send(sim.UndoField(step.ID)); err != nil {
			t.Fatalf("undo of %q: %v", step.What, err)
		}
		if got := f.all(); !slices.Equal(got, was[i]) {
			t.Fatalf("after the undo of %q the village is another one:\n%s\nwas\n%s", step.What, strings.Join(got, "\n"), strings.Join(was[i], "\n"))
		}
		if known := f.forage(); known["wheat"] != 32+len(f.plants(id)) {
			t.Errorf("after the undo of %q Moses knows of %v", step.What, known)
		}
	}
	if _, err := f.w.Send(sim.UndoField("")); !errors.Is(err, sim.ErrNoFieldStep) || f.last().ID != "" {
		t.Errorf("nothing is left: %v", err)
	}
}

// What was harvested since stays harvested, and what is removed comes back with its stock.
func TestUndoKeepsTheStockOfNow(t *testing.T) {
	f := buildFieldWorld(t)
	laid := f.lay(wheatAt(20, 10, 33, 21))
	f.change(f.changeTo(laid.FieldID, 2, 0, 22, 10, 35, 21))
	one := laid.Plants[0].ID
	f.do(func(w *sim.World) { w.VillageObjects[one].Refreshes[0].AvailableQuantity = intOf(1) })
	r, err := f.w.Send(sim.UndoField(f.last().ID))
	if err != nil || r.(sim.UndoneField).Go != 0 || r.(sim.UndoneField).Return != 0 {
		t.Fatalf("%+v, %v", r, err)
	}
	before := f.plants(laid.FieldID)
	if o := before[one]; *o.Refreshes[0].AvailableQuantity != 1 || o.Pos != laid.Plants[0].Pos {
		t.Errorf("the plant is %+v", o)
	}
	if _, err := f.w.Send(sim.RemoveField(laid.FieldID)); err != nil {
		t.Fatal(err)
	}
	r, err = f.w.Send(sim.UndoField(f.last().ID))
	if err != nil || r.(sim.UndoneField).Return != len(before) {
		t.Fatalf("%+v, %v", r, err)
	}
	for id, o := range f.plants(laid.FieldID) {
		if stockOf(o) != stockOf(before[id]) {
			t.Errorf("a plant came back with %s, had %s", stockOf(o), stockOf(before[id]))
		}
	}
}

func TestUndoRefused(t *testing.T) {
	f := buildFieldWorld(t)
	laid := f.lay(wheatAt(20, 10, 33, 21))
	old := f.last().ID
	if _, err := f.w.Send(sim.RemoveField(laid.FieldID)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Send(sim.UndoField(old)); !errors.Is(err, sim.ErrFieldChanged) {
		t.Errorf("not the newest step: %v", err)
	}
	// Something has been built where the field was. When it is gone, the field can come back.
	lamp := f.place("lamp", 20, 15)
	before := f.all()
	var refused sim.ErrFieldRefused
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); !errors.As(err, &refused) || refused.Plan.Problems[0].Text != "Lamp Post is in the way." || !slices.Equal(before, f.all()) {
		t.Fatalf("a lamp in the way: %v", err)
	}
	if _, err := f.w.Send(sim.DeleteVillageObject(lamp)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); err != nil {
		t.Fatal(err)
	}
	// A plant of it was moved by hand since it was laid: that step is lost.
	if _, err := f.w.Send(sim.MoveVillageObject(laid.Plants[0].ID, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); !errors.Is(err, sim.ErrFieldStepLost) || f.last().ID != "" {
		t.Errorf("changed by hand: %v, the newest is %+v", err, f.last())
	}
}

// Something was hung on a part of the field since. The undo does not take it away.
func TestUndoLeavesWhatWasPutOnIt(t *testing.T) {
	f := buildFieldWorld(t)
	laid := f.lay(wheatAt(20, 10, 33, 21))
	r, err := f.w.Send(sim.CreateVillageObject("lamp", laid.Gate.Pos.X, laid.Gate.Pos.Y, laid.Gate.ID, "tester"))
	if err != nil {
		t.Fatal(err)
	}
	before := f.all()
	var refused sim.ErrFieldRefused
	if _, err := f.w.Send(sim.ChangeField(f.changeTo(laid.FieldID, 2, 0, 22, 10, 35, 21), "tester")); !errors.As(err, &refused) || refused.Plan.Problems[0].Text != "Lamp Post hangs on a part of the field." || !slices.Equal(before, f.all()) {
		t.Fatalf("a change with a lamp on the gate: %v", err)
	}
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); !errors.As(err, &refused) || !strings.Contains(refused.Plan.Problems[0].Text, "Lamp Post") || !slices.Equal(before, f.all()) {
		t.Fatalf("with a lamp on the gate: %v", err)
	}
	if _, err := f.w.Send(sim.DeleteVillageObject(r.(sim.CreateObjectResult).Object.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Send(sim.UndoField(f.last().ID)); err != nil {
		t.Errorf("without it: %v", err)
	}
}

func TestUndoTenSteps(t *testing.T) {
	f := buildFieldWorld(t)
	for i := range sim.MaxFieldSteps + 2 {
		f.lay(wheatAt(-90+13*i, 30, -80+13*i, 40))
	}
	n := 0
	for ; f.last().ID != ""; n++ {
		if _, err := f.w.Send(sim.UndoField(f.last().ID)); err != nil {
			t.Fatal(err)
		}
	}
	if n != sim.MaxFieldSteps {
		t.Errorf("%d steps were taken back", n)
	}
}
