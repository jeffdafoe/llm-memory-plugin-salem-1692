package sim

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// partyRoom is a party of three in the Tavern with John Ellis (its keeper) and a
// player, all in one conversation.
func partyRoom(now time.Time) *World {
	people := []*Actor{
		{ID: "john", Kind: KindNPCStateful, WorkStructureID: "tavern", BusinessownerState: &BusinessownerState{}},
		{ID: "lewis", Kind: KindNPCStateful, Attributes: map[string][]byte{AttrFiddler: nil}},
		{ID: "anne", Kind: KindNPCStateful},
		{ID: "moses", Kind: KindNPCStateful},
		{ID: "jeff", Kind: KindPC, LastPCSeenAt: &now},
	}
	w := keeperTavernWorld(false, people...)
	w.VillageObjects = map[VillageObjectID]*VillageObject{"tavern": {ID: "tavern", Tags: []string{VisitorTagTavern}}}
	h := &Huddle{ID: "hud", StructureID: "tavern", Members: map[ActorID]struct{}{}, ConversationSince: now.Add(-time.Hour)}
	for _, a := range people {
		placeInside(w, "tavern", a.ID)
		a.CurrentHuddleID = "hud"
		h.Members[a.ID] = struct{}{}
	}
	w.Huddles = map[HuddleID]*Huddle{"hud": h}
	w.party = &tavernParty{
		At: "tavern", Guests: map[ActorID]struct{}{"lewis": {}, "anne": {}, "moses": {}},
		Until: now.Add(time.Hour), LastPlayerAt: now, NextMoment: now.Add(time.Minute),
	}
	return w
}

func urged(w *World) int {
	n := 0
	for _, a := range w.Actors {
		for _, m := range a.Warrants {
			if _, ok := m.Reason.(AdminDirectiveWarrantReason); ok {
				n++
			}
		}
	}
	return n
}

// Every few minutes one guest is moved to liven up the room, and the age of the
// conversation starts over.
func TestTavernPartyMoment(t *testing.T) {
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	w := partyRoom(now)
	tendTavernParty(w, now)
	if n := urged(w); n != 0 {
		t.Fatalf("%d guests moved before the first moment is due", n)
	}
	at := now.Add(time.Minute)
	w.Actors["jeff"].LastPCSeenAt = &at
	tendTavernParty(w, at)
	if n := urged(w); n != 1 {
		t.Errorf("%d guests moved, want 1", n)
	}
	if got := w.Huddles["hud"].ConversationSince; !got.Equal(at) {
		t.Errorf("ConversationSince = %v, want %v", got, at)
	}
}

// Food and drink are ordered by somebody who has the buying tool: a guest in
// conversation.
func TestTavernPartyOrderNeedsConversation(t *testing.T) {
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	for range 20 {
		w := partyRoom(now)
		w.party.Moments = 1 // partyDrink
		w.party.NextMoment = now
		w.Actors["lewis"].CurrentHuddleID, w.Actors["anne"].CurrentHuddleID = "", ""
		tendTavernParty(w, now)
		if len(w.Actors["moses"].Warrants) != 1 || urged(w) != 1 {
			t.Fatalf("the order did not go to Moses, the guest in conversation")
		}
	}
}

func TestTavernPartyEnds(t *testing.T) {
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		change func(w *World)
		after  time.Duration
		over   bool
	}{
		{"under way", func(*World) {}, 10 * time.Second, false},
		{"its time is up", func(*World) {}, time.Hour, true},
		{"the player has just left", func(w *World) { delete(w.actorsByStructure["tavern"], "jeff") }, 14 * time.Minute, false},
		{"the player is long gone", func(w *World) { delete(w.actorsByStructure["tavern"], "jeff") }, 15 * time.Minute, true},
		{"every guest has left", func(w *World) {
			for id := range w.party.Guests {
				w.Actors[id].InsideStructureID = ""
			}
		}, 10 * time.Second, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := partyRoom(now)
			tc.change(w)
			at := now.Add(tc.after)
			tendTavernParty(w, at)
			if over := w.party == nil; over != tc.over {
				t.Errorf("over = %v, want %v", over, tc.over)
			}
		})
	}
}

// Those waiting come one by one while there is room. Until then they are no
// guests, and the party does not end for want of any.
func TestTavernPartyGuestsArriveOneByOne(t *testing.T) {
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	w := partyRoom(now)
	w.party.Guests = map[ActorID]struct{}{}
	w.party.Waiting = []ActorID{"anne", "lewis", "moses"}
	w.party.Places = 2
	w.party.NextArrival = now.Add(time.Second)
	// Anne has taken a job since the call.
	w.LaborLedger = map[LaborID]*LaborOffer{1: {ID: 1, WorkerID: "anne", State: LaborStateWorking}}
	tendTavernParty(w, now)
	if w.party == nil || len(w.party.Guests) != 0 {
		t.Fatalf("before the first is due: %+v", w.party)
	}
	at := now.Add(time.Second)
	tendTavernParty(w, at)
	tendTavernParty(w, at)
	if partyPlace(w, "lewis") == "" || partyPlace(w, "anne") != "" || len(w.party.Guests) != 1 {
		t.Fatalf("guests = %v, want Lewis alone", w.party.Guests)
	}
	tendTavernParty(w, at.Add(2*partyArrivalGap))
	if partyPlace(w, "moses") == "" {
		t.Errorf("guests = %v, want Moses too", w.party.Guests)
	}
}

// A guest on the way in stays a guest; one who walked out is let go.
func TestTavernPartyLetsGuestsLeave(t *testing.T) {
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	w := partyRoom(now)
	w.Actors["anne"].InsideStructureID = ""
	w.Actors["anne"].MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("tavern")}
	w.Actors["moses"].InsideStructureID = ""
	w.Actors["moses"].MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("home")}
	tendTavernParty(w, now)
	if partyPlace(w, "anne") != "tavern" || partyPlace(w, "moses") != "" {
		t.Errorf("guests = %v, want anne and not moses", w.party.Guests)
	}
}

// Nobody answers for the whole room.
func TestPartyListeners(t *testing.T) {
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	everyone := []ActorID{"john", "lewis", "anne", "moses"}
	for range 20 { // the answerers are drawn at random
		w := partyRoom(now)
		if got := PartyListeners(w, &Spoke{SpeakerID: "jeff", HuddleID: "hud", RecipientIDs: everyone, At: now}); len(got) != 2 || got[0] != "john" {
			t.Fatalf("a player to the room: %v, want the keeper and one more", got)
		}
		if got := PartyListeners(w, &Spoke{SpeakerID: "anne", HuddleID: "hud", RecipientIDs: []ActorID{"john", "lewis", "moses", "jeff"}, At: now}); len(got) != 1 || got[0] == "jeff" {
			t.Fatalf("a villager to the room: %v, want one villager", got)
		}
	}
	for range 20 {
		w := partyRoom(now)
		w.Actors["lewis"].SourceActivity = &SourceActivity{}
		if got := PartyListeners(w, &Spoke{SpeakerID: "anne", HuddleID: "hud", RecipientIDs: []ActorID{"lewis", "moses"}, At: now}); !slices.Equal(got, []ActorID{"moses"}) {
			t.Fatalf("with Lewis at his meal: %v, want Moses", got)
		}
	}
	w := partyRoom(now)
	if got := PartyListeners(w, &Spoke{SpeakerID: "jeff", HuddleID: "hud", AddressedID: "moses", RecipientIDs: []ActorID{"anne"}, At: now}); len(got) != 0 {
		t.Errorf("to somebody out of earshot: %v, want nobody", got)
	}
	if got := PartyListeners(w, &Spoke{SpeakerID: "jeff", HuddleID: "hud", AddressedID: "moses", RecipientIDs: everyone, At: now}); !slices.Equal(got, []ActorID{"moses"}) {
		t.Errorf("a player to Moses: %v", got)
	}
	w.party = nil
	if got := PartyListeners(w, &Spoke{SpeakerID: "jeff", HuddleID: "hud", RecipientIDs: everyone, At: now}); !slices.Equal(got, everyone) {
		t.Errorf("an ordinary evening: %v, want everybody", got)
	}
}

// The fiddle plays at a party before dark too.
func TestMusicAtAPartyByDay(t *testing.T) {
	now := time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)
	w := partyRoom(now)
	w.Phase = PhaseDay
	if got := musicNow(w, now); got.ActorID != "lewis" {
		t.Errorf("musicNow = %+v, want Lewis playing", got)
	}
}

// Several leave at once: their places go one by one, with the usual gap, to those
// waiting, each asked once. When nobody waits any more the empty party ends.
func TestTavernPartyPlacesAreFilledOnceEach(t *testing.T) {
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	w := partyRoom(now)
	w.party.NextMoment = now.Add(time.Hour)
	walkOut := func(ids ...ActorID) {
		for _, id := range ids {
			w.Actors[id].InsideStructureID = ""
		}
	}
	for _, id := range []ActorID{"ruth", "silas"} { // in the room, but no guests yet
		w.Actors[id] = &Actor{ID: id, Kind: KindNPCStateful}
		placeInside(w, "tavern", id)
	}
	w.party.Waiting = []ActorID{"ruth", "silas"}
	walkOut("lewis", "anne", "moses")
	tendTavernParty(w, now)
	if partyPlace(w, "ruth") == "" || len(w.party.Guests) != 1 {
		t.Fatalf("guests = %v, want Ruth alone", w.party.Guests)
	}
	walkOut("ruth") // nobody is left, but Silas may still come
	tendTavernParty(w, now.Add(partyArrivalGap-time.Second))
	if w.party == nil || len(w.party.Guests) != 0 {
		t.Fatalf("party = %+v, want it to wait, and Silas not asked yet", w.party)
	}
	at := now.Add(2 * partyArrivalGap)
	tendTavernParty(w, at)
	if partyPlace(w, "silas") == "" || len(w.party.Guests) != 1 {
		t.Fatalf("guests = %v, want Silas alone", w.party.Guests)
	}
	walkOut("silas")
	tendTavernParty(w, at.Add(2*partyArrivalGap))
	if w.party != nil {
		t.Errorf("everyone has come and gone, and the party goes on: %+v", w.party)
	}
}

// A guest asked by name comes on top of the places, and gives none back.
func TestInvitedGuestUsesNoPlace(t *testing.T) {
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	w := partyRoom(now)
	w.party.Invited = map[ActorID]struct{}{}
	for _, id := range []ActorID{"ruth", "silas"} {
		w.Actors[id] = &Actor{ID: id, DisplayName: string(id), Kind: KindNPCStateful}
		placeInside(w, "tavern", id)
	}
	w.party.Waiting = []ActorID{"ruth", "silas"}
	res, err := InviteToTavernParty("Ruth", now).Fn(w)
	if err != nil || res.(TavernInviteResult).Outcome != TavernInviteHere {
		t.Fatalf("Ruth, in the room already: %+v, %v", res, err)
	}
	if !slices.Equal(w.party.Waiting, []ActorID{"silas"}) || w.party.Places != 0 || partyPlace(w, "ruth") == "" {
		t.Errorf("waiting %v, places %d, guests %v", w.party.Waiting, w.party.Places, w.party.Guests)
	}
	w.Actors["ruth"].InsideStructureID = ""
	tendTavernParty(w, now)
	if partyPlace(w, "ruth") != "" || partyPlace(w, "silas") != "" || w.party.Places != 0 {
		t.Errorf("after Ruth left: places %d, guests %v", w.party.Places, w.party.Guests)
	}
}

// Who cannot be asked, and what the operator reads. Nobody refused becomes a guest.
func TestInviteToTavernPartyRefusals(t *testing.T) {
	now := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	start, end := 540, 1260
	later := now.Add(time.Hour)
	for _, tc := range []struct {
		name   string
		asked  string
		change func(w *World, ruth *Actor)
		want   error
		says   string
	}{
		{"no party", "Ruth Hale", func(w *World, _ *Actor) { w.party = nil }, ErrTavernPartyOff, "nobody is called"},
		{"its time is up", "Ruth Hale", func(w *World, _ *Actor) { w.party.Until = now }, ErrTavernPartyOff, "nobody is called"},
		{"an unknown name", "Ruth Hall", func(*World, *Actor) {}, ErrTavernPartyNoSuchName, `"Ruth Hall"`},
		{"an animal", "Sheep", func(w *World, _ *Actor) {
			w.Actors["sheep"] = &Actor{ID: "sheep", DisplayName: "Sheep", Kind: KindDecorative}
		}, ErrTavernPartyNoSuchName, `"Sheep"`},
		{"two of the name", "Ruth Hale", func(w *World, _ *Actor) {
			w.Actors["r2"] = &Actor{ID: "r2", DisplayName: "Ruth Hale", Kind: KindNPCShared}
		}, ErrTavernPartyNamesakes, "more than one"},
		{"a player", "Ruth Hale", func(_ *World, a *Actor) { a.Kind = KindPC }, ErrTavernPartyNotFree, "only a villager"},
		{"a traveler", "Ruth Hale", func(_ *World, a *Actor) { a.VisitorState = &VisitorState{} }, ErrTavernPartyNotFree, "a traveler"},
		{"on shift", "Ruth Hale", func(_ *World, a *Actor) { a.ScheduleStartMin, a.ScheduleEndMin = &start, &end }, ErrTavernPartyNotFree, "on shift"},
		{"on a break", "Ruth Hale", func(_ *World, a *Actor) { a.BreakUntil = &later }, ErrTavernPartyNotFree, "on a break"},
		{"hired", "Ruth Hale", func(w *World, _ *Actor) {
			w.LaborLedger = map[LaborID]*LaborOffer{1: {ID: 1, WorkerID: "ruth", State: LaborStateEnRoute}}
		}, ErrTavernPartyNotFree, "hired"},
		{"on a round", "Ruth Hale", func(w *World, _ *Actor) {
			w.ActiveRoutes = map[ActorID]*NPCRoute{"ruth": {}}
		}, ErrTavernPartyNotFree, "out on a round"},
		{"at a meal", "Ruth Hale", func(_ *World, a *Actor) { a.SourceActivity = &SourceActivity{} }, ErrTavernPartyNotFree, "in the middle"},
		{"starving", "Ruth Hale", func(_ *World, a *Actor) { a.Needs = map[NeedKey]int{"hunger": NeedMax} }, ErrTavernPartyNotFree, "urgent need"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := partyRoom(now)
			w.party.Invited = map[ActorID]struct{}{}
			w.party.Waiting = []ActorID{"ruth"}
			ruth := &Actor{ID: "ruth", DisplayName: "Ruth Hale", Kind: KindNPCStateful}
			w.Actors["ruth"] = ruth
			placeInside(w, "tavern", "ruth")
			tc.change(w, ruth)
			_, err := InviteToTavernParty(tc.asked, now).Fn(w)
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("err = %v, want %q with %q", err, tc.want, tc.says)
			}
			if partyPlace(w, "ruth") != "" || (w.party != nil && len(w.party.Waiting) != 1) {
				t.Errorf("the refusal changed the party: %+v", w.party)
			}
		})
	}
}
