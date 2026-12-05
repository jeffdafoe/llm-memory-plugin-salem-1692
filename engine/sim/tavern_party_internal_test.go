package sim

import (
	"slices"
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
