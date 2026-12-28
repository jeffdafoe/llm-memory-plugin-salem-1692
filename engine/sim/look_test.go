package sim_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// lookWorld loads a village with a stone at tile (-50, -86) whose visitors stand at
// its foot, and a wide thing at (-20, -56) whose visitors stand six tiles off.
func lookWorld(t *testing.T) *sim.World {
	t.Helper()
	repo, h := mem.NewRepository()
	at := func(x, y int) sim.WorldPos {
		return sim.WorldPos{X: float64(x)*sim.TileSize + 5, Y: float64(y)*sim.TileSize + 5}
	}
	pin := func(n int) *int { return &n }
	h.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"stone": {ID: "stone", Pos: at(-50, -86), LoiterOffsetX: pin(0), LoiterOffsetY: pin(1)},
		"wide":  {ID: "wide", Pos: at(-20, -56), LoiterOffsetX: pin(0), LoiterOffsetY: pin(6)},
		"plain": {ID: "plain", Pos: at(-50, -84)},
		"blank": {ID: "blank", Pos: at(-49, -85)},
	})
	h.Looks.Seed(map[sim.TextKey]string{
		{Group: "yard", Index: 1, Language: "en"}: "# A NAME",
		{Group: "yard", Index: 1, Language: "fr"}: "# UN NOM",
		{Group: "yard", Index: 3, Language: "en"}: "a heart",
	}, map[sim.VillageObjectID]sim.ObjectLook{
		"stone": {Picture: "stone-1", TextGroup: "yard", TextIndex: 1},
		"wide":  {Picture: "tree-1", TextGroup: "yard", TextIndex: 3},
		"blank": {Picture: "stone-2", TextGroup: "yard", TextIndex: 4},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	w.Actors["pc"] = &sim.Actor{ID: "pc", Kind: sim.KindPC, Pos: sim.TilePos{X: -50, Y: -85}}
	return w
}

func TestLookAt(t *testing.T) {
	w := lookWorld(t)
	look := func(id sim.VillageObjectID) (sim.LookResult, error) {
		res, err := sim.LookAt("pc", id).Fn(w)
		out, _ := res.(sim.LookResult)
		return out, err
	}
	if got, err := look("stone"); err != nil || got.Picture != "stone-1" || got.Text != "# A NAME" {
		t.Errorf("beside the stone: %+v, %v", got, err)
	}
	for id, why := range map[sim.VillageObjectID]string{"plain": "a thing with no look", "blank": "a look without its text", "gone": "no such thing"} {
		if _, err := look(id); !errors.Is(err, sim.ErrLookNothing) {
			t.Errorf("%s: %v, want ErrLookNothing", why, err)
		}
	}
	for _, c := range []struct {
		id   sim.VillageObjectID
		x, y int
		near bool
	}{
		{"stone", -47, -86, true}, {"stone", -46, -86, false}, {"stone", -50, -90, false},
		// Beside where the visitors of the wide thing stand, far from its own tile.
		{"wide", -19, -48, true}, {"wide", -20, -47, false},
	} {
		w.Actors["pc"].Pos = sim.TilePos{X: c.x, Y: c.y}
		if _, err := look(c.id); (err == nil) != c.near || (err != nil && !errors.Is(err, sim.ErrLookTooFar)) {
			t.Errorf("%s from (%d, %d): %v, want near = %v", c.id, c.x, c.y, err, c.near)
		}
	}
	w.Actors["pc"].Pos = sim.TilePos{X: -50, Y: -85}
	w.Actors["pc"].InsideStructureID = "house"
	if _, err := look("stone"); !errors.Is(err, sim.ErrLookTooFar) {
		t.Errorf("from inside a house: %v, want ErrLookTooFar", err)
	}
}

// A change puts new maps into the world: a snapshot read without a lock aliases the
// old one, so writing to that would be a race.
func TestSetLookAndText(t *testing.T) {
	w := lookWorld(t)
	oldLooks, oldTexts := w.Looks, w.Texts
	run := func(c sim.Command) {
		t.Helper()
		if _, err := c.Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	run(sim.SetText(sim.TextKey{Group: "yard", Index: 2, Language: "en"}, "a mark"))
	run(sim.SetObjectLook("plain", &sim.ObjectLook{Picture: "tree-1", TextGroup: "yard", TextIndex: 2}))
	res, err := sim.LookAt("pc", "plain").Fn(w)
	if err != nil || res.(sim.LookResult).Text != "a mark" {
		t.Errorf("a new thing to look at: %+v, %v", res, err)
	}
	run(sim.SetObjectLook("stone", nil))
	if _, err := sim.LookAt("pc", "stone").Fn(w); !errors.Is(err, sim.ErrLookNothing) {
		t.Errorf("a look taken away: %v", err)
	}
	run(sim.SetText(sim.TextKey{Group: "yard", Index: 1, Language: "en"}, ""))
	if len(w.Texts) != 3 || len(oldTexts) != 3 || len(oldLooks) != 3 || oldLooks["stone"].Picture == "" || oldTexts[sim.TextKey{Group: "yard", Index: 1, Language: "en"}] == "" {
		t.Errorf("the old maps were written to: %v, %v; now %v", oldTexts, oldLooks, w.Texts)
	}
	if _, err := sim.SetObjectLook("gone", nil).Fn(w); !errors.Is(err, sim.ErrVillageObjectNotFound) {
		t.Errorf("no such object: %v", err)
	}
}

func TestTextKeyValidate(t *testing.T) {
	for _, k := range []sim.TextKey{{"yard", 0, "en"}, {"burying-ground", 14, "en-GB"}} {
		if err := k.Validate(); err != nil {
			t.Errorf("%+v: %v", k, err)
		}
	}
	for _, k := range []sim.TextKey{{"", 1, "en"}, {"Yard", 1, "en"}, {"../x", 1, "en"}, {"yard", -1, "en"}, {"yard", 1, ""}, {"yard", 1, "english"}} {
		if err := k.Validate(); !errors.Is(err, sim.ErrTextInvalid) {
			t.Errorf("%+v: %v, want ErrTextInvalid", k, err)
		}
	}
	if err := (sim.ObjectLook{Picture: "a/b", TextGroup: "yard"}).Validate(); !errors.Is(err, sim.ErrTextInvalid) {
		t.Errorf("a picture with a path: %v", err)
	}
}
