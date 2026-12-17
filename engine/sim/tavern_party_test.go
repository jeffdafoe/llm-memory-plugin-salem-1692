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

// partyDo runs f inside the world.
func partyDo(t *testing.T, w *sim.World, f func(*sim.World)) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { f(w); return nil, nil }}); err != nil {
		t.Fatal(err)
	}
}

func walkingToTavern(t *testing.T, w *sim.World, id sim.ActorID) bool {
	t.Helper()
	m := moveIntentOf(t, w, id)
	return m != nil && m.Destination.StructureID != nil && *m.Destination.StructureID == "tavern"
}

// A guest who leaves gives the place to the next villager waiting, even when he was
// the only guest, but not when the party is nearly over.
func TestTavernPartyPlaceOfAGuestWhoLeft(t *testing.T) {
	for _, tc := range []struct {
		name  string
		left  time.Duration // how long the party still has when he leaves
		asked bool
	}{
		{"an hour to go", time.Hour, true},
		{"fifteen minutes to go", 15 * time.Minute, true},
		{"a few minutes to go", 14 * time.Minute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lewis := villager("lewis")
			lewis.Attributes = map[string][]byte{sim.AttrFiddler: nil}
			w, now := partyWorld(t, lewis, villager("anne"))
			at := now.Add(time.Minute)
			if _, err := w.Send(sim.StartTavernParty(1, tc.left+time.Minute, now)); err != nil {
				t.Fatalf("StartTavernParty: %v", err)
			}
			if !walkingToTavern(t, w, "lewis") || walkingToTavern(t, w, "anne") {
				t.Fatal("with room for one, the fiddler alone should be on his way")
			}
			partyDo(t, w, func(w *sim.World) { w.Actors["lewis"].MoveIntent = nil })
			if _, err := w.Send(sim.EvaluateFamiliarTick(at)); err != nil {
				t.Fatal(err)
			}
			if got := walkingToTavern(t, w, "anne"); got != tc.asked {
				t.Errorf("anne set off = %v, want %v", got, tc.asked)
			}
			if walkingToTavern(t, w, "lewis") {
				t.Error("the engine asked the one who left again")
			}
			// With nobody left and nobody coming, the party is over.
			if _, err := w.Send(sim.EndTavernParty(at)); errors.Is(err, sim.ErrTavernPartyOff) == tc.asked {
				t.Errorf("ending it = %v, want it still on: %v", err, tc.asked)
			}
		})
	}
}

// An operator asks a sleeper who is no guest: they are woken, walk to the Tavern and
// are a guest, so nothing sends them home from there.
func TestInviteToTavernParty(t *testing.T) {
	asleepUntil := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	lewis := villager("lewis")
	lewis.DisplayName, lewis.HomeStructureID = "Lewis Walker", "cottage"
	lewis.ScheduleStartMin, lewis.ScheduleEndMin = intp(540), intp(1080)
	w, now := partyWorld(t, villager("anne"), lewis)
	partyDo(t, w, func(w *sim.World) {
		w.Actors["lewis"].BreakUntil = &asleepUntil // not free when the village is called
	})
	if _, err := w.Send(sim.StartTavernParty(1, time.Hour, now)); err != nil {
		t.Fatalf("StartTavernParty: %v", err)
	}
	partyDo(t, w, func(w *sim.World) {
		a := w.Actors["lewis"]
		a.BreakUntil = nil
		a.SleepingUntil, a.State = &asleepUntil, sim.StateSleeping
	})

	res, err := w.Send(sim.InviteToTavernParty("lewis walker", now))
	if err != nil {
		t.Fatalf("InviteToTavernParty: %v", err)
	}
	want := sim.TavernInviteResult{ActorID: "lewis", Name: "Lewis Walker", Outcome: sim.TavernInviteComing, Woken: true, Until: now.Add(time.Hour)}
	if res != want {
		t.Errorf("result = %+v, want %+v", res, want)
	}
	if !walkingToTavern(t, w, "lewis") {
		t.Error("lewis is not walking to the Tavern")
	}
	partyDo(t, w, func(w *sim.World) {
		if w.Actors["lewis"].SleepingUntil != nil {
			t.Error("lewis is still asleep")
		}
	})
	partyDo(t, w, func(*sim.World) {}) // a command after the invitation: the snapshot is fresh
	if got := w.Published().Actors["lewis"].PartyAt; got != "tavern" {
		t.Errorf("PartyAt = %q, want tavern", got)
	}
	again, err := w.Send(sim.InviteToTavernParty("Lewis Walker", now))
	if err != nil || again.(sim.TavernInviteResult).Outcome != sim.TavernInviteAlready {
		t.Errorf("asked twice: %+v, %v", again, err)
	}
}

// No way into the Tavern: the one asked is left asleep and is no guest.
func TestInviteToTavernPartyNoWayThere(t *testing.T) {
	asleepUntil := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	w, now := partyWorld(t, villager("anne"), villager("ruth"))
	if _, err := w.Send(sim.StartTavernParty(1, time.Hour, now)); err != nil {
		t.Fatalf("StartTavernParty: %v", err)
	}
	asked := sim.ActorID("anne") // whichever of the two is not on the way
	if walkingToTavern(t, w, "anne") {
		asked = "ruth"
	}
	partyDo(t, w, func(w *sim.World) {
		w.Actors[asked].SleepingUntil = &asleepUntil
		w.VillageObjects["tavern"].EntryPolicy = sim.EntryPolicyClosed
	})
	_, err := w.Send(sim.InviteToTavernParty(string(asked), now))
	if !errors.Is(err, sim.ErrTavernPartyNotFree) {
		t.Errorf("err = %v, want ErrTavernPartyNotFree", err)
	}
	partyDo(t, w, func(w *sim.World) {
		if w.Actors[asked].SleepingUntil == nil {
			t.Error("woken for nothing")
		}
	})
	if got := w.Published().Actors[asked].PartyAt; got != "" {
		t.Errorf("PartyAt = %q, want none", got)
	}
}

// One who left can be asked back. On the way out but not yet let go, they keep the
// place they came with and give it back when they leave for good; once let go, they
// come on top of the one who took it.
func TestInviteAGuestWhoLeftBack(t *testing.T) {
	for _, tc := range []struct {
		name      string
		letGo     bool
		anneComes bool
	}{
		{"on the way out", false, false},
		{"let go, the place taken", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lewis := villager("lewis")
			lewis.Attributes = map[string][]byte{sim.AttrFiddler: nil}
			w, now := partyWorld(t, lewis, villager("anne"))
			if _, err := w.Send(sim.StartTavernParty(1, time.Hour, now)); err != nil {
				t.Fatalf("StartTavernParty: %v", err)
			}
			if _, err := w.Send(sim.MoveActor("lewis", sim.NewStructureEnterDestination("cottage"), true, now)); err != nil {
				t.Fatalf("lewis turning away: %v", err)
			}
			if !tc.letGo {
				partyDo(t, w, func(w *sim.World) { w.Actors["lewis"].InsideStructureID = "tavern" }) // still crossing the room
			}
			if tc.letGo {
				if _, err := w.Send(sim.EvaluateFamiliarTick(now.Add(time.Minute))); err != nil {
					t.Fatal(err)
				}
			}
			res, err := w.Send(sim.InviteToTavernParty("lewis", now.Add(time.Minute)))
			if err != nil || res.(sim.TavernInviteResult).Outcome != sim.TavernInviteComing {
				t.Fatalf("asked back: %+v, %v", res, err)
			}
			partyDo(t, w, func(w *sim.World) { w.Actors["lewis"].InsideStructureID = "" })
			if _, err := w.Send(sim.EvaluateFamiliarTick(now.Add(2 * time.Minute))); err != nil {
				t.Fatal(err)
			}
			if !walkingToTavern(t, w, "lewis") || walkingToTavern(t, w, "anne") != tc.anneComes {
				t.Errorf("walking in: lewis %v, anne %v, want true, %v", walkingToTavern(t, w, "lewis"), walkingToTavern(t, w, "anne"), tc.anneComes)
			}
			partyDo(t, w, func(w *sim.World) {
				w.Actors["lewis"].MoveIntent, w.Actors["lewis"].InsideStructureID = nil, ""
			})
			if _, err := w.Send(sim.EvaluateFamiliarTick(now.Add(3 * time.Minute))); err != nil {
				t.Fatal(err)
			}
			if !walkingToTavern(t, w, "anne") {
				t.Error("lewis left for good, and anne was never asked")
			}
		})
	}
}

// One asleep in a room of the Tavern itself is got up too. When the party ends
// before they are in the room, an invited guest is turned back like any other.
func TestInviteToTavernPartyASleeperUpstairs(t *testing.T) {
	asleepUntil := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	ruth := villager("ruth")
	ruth.InsideStructureID, ruth.HomeStructureID = "tavern", "cottage"
	ruth.BreakUntil = &asleepUntil // not free when the village is called
	w, now := partyWorld(t, villager("anne"), ruth)
	if _, err := w.Send(sim.StartTavernParty(1, time.Hour, now)); err != nil {
		t.Fatalf("StartTavernParty: %v", err)
	}
	partyDo(t, w, func(w *sim.World) {
		a := w.Actors["ruth"]
		a.BreakUntil = nil
		a.SleepingUntil, a.State = &asleepUntil, sim.StateSleeping
	})
	res, err := w.Send(sim.InviteToTavernParty("ruth", now))
	if err != nil {
		t.Fatalf("InviteToTavernParty: %v", err)
	}
	if out := res.(sim.TavernInviteResult); out.Outcome != sim.TavernInviteComing || !out.Woken {
		t.Errorf("result = %+v, want coming and woken", out)
	}
	partyDo(t, w, func(w *sim.World) {
		if w.Actors["ruth"].SleepingUntil != nil {
			t.Error("ruth is still asleep")
		}
		w.Actors["ruth"].InsideStructureID = "" // as one on the way from elsewhere
	})
	if _, err := w.Send(sim.EndTavernParty(now)); err != nil {
		t.Fatalf("EndTavernParty: %v", err)
	}
	m := moveIntentOf(t, w, "ruth")
	if m == nil || m.Destination.StructureID == nil || *m.Destination.StructureID != "cottage" {
		t.Errorf("ruth is not walking home: %+v", m)
	}
}
