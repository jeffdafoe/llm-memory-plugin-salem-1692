package sim_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// partyWorld is a village at 20:00 with a tavern and its keeper, and the people
// given, who start on the grass unless they say otherwise.
func partyWorld(t *testing.T, people ...*sim.Actor) (*sim.World, time.Time) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"house": {ID: "house", Category: "structure", DoorOffsetX: intp(0), DoorOffsetY: intp(2)},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"tavern":  {ID: "tavern", AssetID: "house", Pos: sim.WorldPos{X: 320, Y: 320}, Tags: []string{sim.VisitorTagTavern}},
		"cottage": {ID: "cottage", AssetID: "house", Pos: sim.WorldPos{X: 960, Y: 320}},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"tavern":  {ID: "tavern", DisplayName: "Tavern"},
		"cottage": {ID: "cottage", DisplayName: "Cottage"},
	})
	actors := map[sim.ActorID]*sim.Actor{
		"john": {ID: "john", DisplayName: "John Ellis", Kind: sim.KindNPCStateful, InsideStructureID: "tavern",
			WorkStructureID: "tavern", HomeStructureID: "tavern", ScheduleStartMin: intp(900), ScheduleEndMin: intp(180),
			BusinessownerState: &sim.BusinessownerState{}},
	}
	for i, a := range people {
		if a.Pos == (sim.TilePos{}) {
			a.Pos = sim.TilePos{X: sim.PadX + i, Y: sim.PadY}
		}
		actors[a.ID] = a
	}
	handles.Actors.Seed(actors)
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go w.Run(ctx)
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		w.Settings.Location = time.UTC
		w.Settings.DawnTime, w.Settings.DuskTime = "07:00", "19:00"
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	return w, now
}

func villager(id sim.ActorID) *sim.Actor {
	return &sim.Actor{ID: id, DisplayName: string(id), Kind: sim.KindNPCStateful, State: sim.StateIdle}
}

// A call wakes the sleeping fiddler and sets them walking into the Tavern. The
// others follow later, and whoever is at work or in urgent need is left alone.
func TestStartTavernPartyCallsWhoIsFree(t *testing.T) {
	asleepUntil := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	lewis := villager("lewis")
	lewis.Attributes = map[string][]byte{sim.AttrFiddler: nil}
	lewis.SleepingUntil, lewis.State = &asleepUntil, sim.StateSleeping
	anne := villager("anne")
	josiah := villager("josiah")
	josiah.ScheduleStartMin, josiah.ScheduleEndMin = intp(540), intp(1260)
	moses := villager("moses")
	moses.Needs = map[sim.NeedKey]int{"hunger": 24}
	traveler := villager("traveler")
	traveler.VisitorState = &sim.VisitorState{}
	w, now := partyWorld(t, lewis, anne, josiah, moses, traveler)

	res, err := w.Send(sim.StartTavernParty(9, time.Hour, now))
	if err != nil {
		t.Fatalf("StartTavernParty: %v", err)
	}
	out := res.(sim.TavernPartyResult)
	if want := []string{"lewis", "anne"}; !slices.Equal(out.Guests, want) {
		t.Errorf("guests = %v, want %v (the fiddler first)", out.Guests, want)
	}
	headingIn := func(id sim.ActorID) bool {
		m := moveIntentOf(t, w, id)
		return m != nil && m.Destination.StructureID != nil && *m.Destination.StructureID == "tavern"
	}
	if !headingIn("lewis") || headingIn("anne") {
		t.Errorf("walking into the tavern: lewis %v, anne %v, want the fiddler alone", headingIn("lewis"), headingIn("anne"))
	}
	if _, err := w.Send(sim.EvaluateFamiliarTick(now.Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	if !headingIn("anne") {
		t.Error("a minute later anne has not set off")
	}
	for _, id := range []sim.ActorID{"josiah", "moses", "traveler", "john"} {
		if m := moveIntentOf(t, w, id); m != nil {
			t.Errorf("%s was set walking", id)
		}
	}
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		if w.Actors["lewis"].SleepingUntil != nil {
			t.Error("the fiddler is still asleep")
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Send(sim.StartTavernParty(9, time.Hour, now)); !errors.Is(err, sim.ErrTavernPartyOn) {
		t.Errorf("a second call = %v, want ErrTavernPartyOn", err)
	}
}

// With no keeper up at the Tavern nobody is called, and nobody is woken.
func TestStartTavernPartyNeedsAKeeper(t *testing.T) {
	w, now := partyWorld(t, villager("anne"))
	asleepUntil := now.Add(time.Hour)
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		w.Actors["john"].SleepingUntil = &asleepUntil
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Send(sim.StartTavernParty(9, time.Hour, now)); !errors.Is(err, sim.ErrTavernNotAttended) {
		t.Errorf("err = %v, want ErrTavernNotAttended", err)
	}
	if m := moveIntentOf(t, w, "anne"); m != nil {
		t.Error("anne was set walking")
	}
}

// Ending the party turns back a guest still on the way.
func TestEndTavernPartyTurnsBackWhoIsOnTheWay(t *testing.T) {
	anne := villager("anne")
	anne.HomeStructureID = "cottage"
	w, now := partyWorld(t, anne)
	if _, err := w.Send(sim.StartTavernParty(9, time.Hour, now)); err != nil {
		t.Fatalf("StartTavernParty: %v", err)
	}
	if _, err := w.Send(sim.EndTavernParty(now)); err != nil {
		t.Fatalf("EndTavernParty: %v", err)
	}
	m := moveIntentOf(t, w, "anne")
	if m == nil || m.Destination.StructureID == nil || *m.Destination.StructureID != "cottage" {
		t.Errorf("anne is not walking home: %+v", m)
	}
}
