package sim

import (
	"testing"
	"time"
)

// errand_hold_test.go — LLM-1380. The restock producer asks RestockCuesWithheld,
// the predicate perception suppresses the restock cues with, so no restock wake is
// stamped for a prompt that will not carry "## Restocking". The producer tests run
// EvaluateRestock at a fixed instant (the world's Location is UTC), never time.Now():
// the producer reads the evening window off that instant, so a wall-clock test would
// pass or fail by the hour it ran.

const (
	holdHome    = StructureID("home")
	holdTavern  = StructureID("tavern")
	holdMeeting = StructureID("meeting_house")
)

// holdWorld is the live Elizabeth Ellis case: a shared-VA shopkeeper on a 06:00–18:00
// day, homed, out of sage she buys in, with a first-hand sage supplier open for
// business. A Tavern stands in the village. Where she stands is up to each test.
func holdWorld(inside StructureID) (*World, *Actor) {
	start, end := 360, 1080
	a := reseller("elizabeth", KindNPCShared, "sage", 4, 0)
	a.HomeStructureID = holdHome
	a.InsideStructureID = inside
	a.ScheduleStartMin, a.ScheduleEndMin = &start, &end
	w := restockWorld(a)
	addSupplier(w, "prudence", "sage")
	w.Structures[holdHome] = &Structure{ID: holdHome, DisplayName: "Ellis Residence"}
	w.Structures[holdTavern] = &Structure{ID: holdTavern, DisplayName: "the Tavern"}
	w.Structures[holdMeeting] = &Structure{ID: holdMeeting, DisplayName: "Meeting House"}
	w.VillageObjects = map[VillageObjectID]*VillageObject{
		VillageObjectID(holdTavern): {ID: VillageObjectID(holdTavern), Tags: []string{VisitorTagTavern}},
	}
	return w, a
}

// holdAt is minute (minute-of-day) on 2026-12-17 in UTC, the test world's Location.
func holdAt(minute int) time.Time {
	return time.Date(2026, 12, 17, 0, minute, 0, 0, time.UTC)
}

// publishAt republishes w with its clock pinned at minute and the 22:00 bedtime that
// closes the evening window, and returns that instant.
func publishAt(t *testing.T, w *World, minute int) time.Time {
	t.Helper()
	w.republish()
	snap := w.published.Load()
	if snap == nil || snap.Actors["elizabeth"] == nil {
		t.Fatal("republish did not publish the reseller")
	}
	at := holdAt(minute)
	snap.PublishedAt = at
	snap.LocalMinuteOfDay = &minute
	snap.LodgingBedtimeMinute = 1320
	return at
}

// stampsRestock runs one restock pass at now and reports whether the reseller was woken.
func stampsRestock(t *testing.T, w *World, a *Actor, now time.Time) bool {
	t.Helper()
	if _, err := EvaluateRestock(now).Fn(w); err != nil {
		t.Fatalf("EvaluateRestock: %v", err)
	}
	return hasWarrantKind(a, WarrantKindRestock)
}

// TestEvaluateRestock_SettledInTavernEveningNoWarrant is the live case: low on sage,
// settled in the Tavern at 18:30 for her evening. Perception leaves "## Restocking"
// out, so the producer must not wake her to "see Restocking".
func TestEvaluateRestock_SettledInTavernEveningNoWarrant(t *testing.T) {
	w, a := holdWorld(holdTavern)
	now := publishAt(t, w, 1110)
	if stampsRestock(t, w, a, now) {
		t.Fatalf("settled in the Tavern for the evening: want no restock wake, got kinds %v", warrantKinds(a))
	}
}

// TestEvaluateRestock_EveningAtHomeStillWarrants is the foil: the same evening at
// home. Nothing withholds the cue there, so the wake stands (whether evening
// restocking should wait for the morning is a separate question).
func TestEvaluateRestock_EveningAtHomeStillWarrants(t *testing.T) {
	w, a := holdWorld(holdHome)
	now := publishAt(t, w, 1110)
	if !stampsRestock(t, w, a, now) {
		t.Fatal("at home in the evening: want a restock wake")
	}
}

// TestEvaluateRestock_TavernOnShiftStillWarrants: in the Tavern at noon, on shift,
// she is not in her evening, so the cue renders and the wake stands.
func TestEvaluateRestock_TavernOnShiftStillWarrants(t *testing.T) {
	w, a := holdWorld(holdTavern)
	now := publishAt(t, w, 720)
	if !stampsRestock(t, w, a, now) {
		t.Fatal("in the Tavern on shift: want a restock wake")
	}
}

// TestEvaluateRestock_PartyGuestOnShiftNoWarrant: an operator's party call holds at
// any hour, so a guest standing in the Tavern at noon, on shift and not moving, is
// settled for the party and the cue is withheld. Its foil is
// TestEvaluateRestock_TavernOnShiftStillWarrants: the same fixture with no party.
func TestEvaluateRestock_PartyGuestOnShiftNoWarrant(t *testing.T) {
	w, a := holdWorld(holdTavern)
	w.party = &tavernParty{At: holdTavern, Guests: map[ActorID]struct{}{a.ID: {}}}
	now := publishAt(t, w, 720)
	if stampsRestock(t, w, a, now) {
		t.Fatalf("party guest in the Tavern on shift: want no restock wake, got kinds %v", warrantKinds(a))
	}
}

// TestEvaluateRestock_SummonedNoWarrant: a live summons makes "## You have been
// summoned" the one movement voice, and perception leaves the restock cues out.
func TestEvaluateRestock_SummonedNoWarrant(t *testing.T) {
	w, a := holdWorld(holdHome)
	a.PendingSummon = &PendingSummon{SummonerName: "John Ellis", Place: "the Tavern", At: holdAt(715)}
	now := publishAt(t, w, 720)
	if stampsRestock(t, w, a, now) {
		t.Fatalf("summoned: want no restock wake, got kinds %v", warrantKinds(a))
	}
}

// TestEvaluateRestock_AtSittingCourtNoWarrant: in the Meeting House while the
// Magistrate sits there, quietForCourt takes every errand for goods out of the
// prompt. She is not answering a call, so tryStampWarrant's court gate does not
// apply; RestockCuesWithheld reads the AtCourt projection instead.
func TestEvaluateRestock_AtSittingCourtNoWarrant(t *testing.T) {
	w, a := holdWorld(holdMeeting)
	w.courtRoom = &courtRoom{At: holdMeeting}
	now := publishAt(t, w, 720)
	if stampsRestock(t, w, a, now) {
		t.Fatalf("at a sitting court: want no restock wake, got kinds %v", warrantKinds(a))
	}
}

// TestEvaluateRestock_DegeneracyThinnedNoWarrant: Stage-1 thinning drops the restock
// cue (thinDegenerateSteer). The observer is on, and the actor is flagged.
func TestEvaluateRestock_DegeneracyThinnedNoWarrant(t *testing.T) {
	w, a := holdWorld(holdHome)
	w.Settings.DegeneracyThinAfterTicks = 3
	a.DegenStage = DegeneracyFlagged
	now := publishAt(t, w, 720)
	if stampsRestock(t, w, a, now) {
		t.Fatalf("degeneracy-thinned: want no restock wake, got kinds %v", warrantKinds(a))
	}
}

// TestEvaluateRestock_ShiftEndsAfterLastPublish: the snapshot was published at 17:59,
// while she was still on shift, and no command has run since; the scan runs at 18:30.
// The producer reads the evening window off its own clock, not the publish's, so it
// sees her settled in the Tavern as the prompt will, and holds the wake.
func TestEvaluateRestock_ShiftEndsAfterLastPublish(t *testing.T) {
	w, a := holdWorld(holdTavern)
	publishAt(t, w, 1079)
	if stampsRestock(t, w, a, holdAt(1110)) {
		t.Fatalf("shift ended after the last publish: want no restock wake, got kinds %v", warrantKinds(a))
	}
}

// TestEvaluateRestock_SummonsAgesOutAfterLastPublish is the reverse: a summons 14
// minutes old at the publish is past its 15-minute read-time TTL by the scan, so the
// prompt will carry "## Restocking" again and the wake stands.
func TestEvaluateRestock_SummonsAgesOutAfterLastPublish(t *testing.T) {
	w, a := holdWorld(holdHome)
	a.PendingSummon = &PendingSummon{SummonerName: "John Ellis", Place: "the Tavern", At: holdAt(706)}
	publishAt(t, w, 720)
	if !stampsRestock(t, w, a, holdAt(722)) {
		t.Fatal("summons aged out after the last publish: want a restock wake")
	}
}

// TestEvaluateRestock_WithheldAlsoHoldsForageWake: the forage cues are withheld on the
// same tests, so a grower settled in the Tavern is not woken to harvest either.
func TestEvaluateRestock_WithheldAlsoHoldsForageWake(t *testing.T) {
	w, a := holdWorld(holdTavern)
	a.RestockPolicy = &RestockPolicy{Restock: []RestockEntry{
		{Item: "raspberries", Source: RestockSourceForage, Max: 20},
	}}
	a.Goods = GoodsOf(map[ItemKind]int{"raspberries": 0})
	w.VillageObjects["bush1"] = forageBushObj(a.ID, "raspberries", 6)
	rememberForageBush(a, "raspberries", "bush1")
	now := publishAt(t, w, 1110)
	if stampsRestock(t, w, a, now) {
		t.Fatalf("grower settled in the Tavern: want no forage wake, got kinds %v", warrantKinds(a))
	}
	// Foil: the same grower at noon is woken.
	now = publishAt(t, w, 720)
	if !stampsRestock(t, w, a, now) {
		t.Fatal("grower in the Tavern at noon: want a forage wake")
	}
}

// TestRestockCuesWithheld covers the predicate over hand-built snapshots, one row per
// arm and the cases that must NOT withhold.
func TestRestockCuesWithheld(t *testing.T) {
	published := time.Date(2026, 12, 17, 23, 30, 0, 0, time.UTC)
	start, end := 360, 1080
	base := func(minute int, inside StructureID) (*Snapshot, *ActorSnapshot) {
		a := &ActorSnapshot{
			Kind:              KindNPCShared,
			HomeStructureID:   holdHome,
			InsideStructureID: inside,
			ScheduleStartMin:  &start,
			ScheduleEndMin:    &end,
		}
		snap := &Snapshot{
			PublishedAt:          published,
			LocalMinuteOfDay:     &minute,
			LodgingBedtimeMinute: 1320,
			Actors:               map[ActorID]*ActorSnapshot{"elizabeth": a},
			Structures: map[StructureID]*Structure{
				holdHome:   {ID: holdHome},
				holdTavern: {ID: holdTavern},
			},
			VillageObjects: map[VillageObjectID]*VillageObject{
				VillageObjectID(holdTavern): {Tags: []string{VisitorTagTavern}},
			},
		}
		return snap, a
	}
	cases := []struct {
		name string
		set  func() (*Snapshot, *ActorSnapshot)
		want bool
	}{
		{"settled in the tavern of an evening", func() (*Snapshot, *ActorSnapshot) { return base(1110, holdTavern) }, true},
		{"in the tavern on shift", func() (*Snapshot, *ActorSnapshot) { return base(720, holdTavern) }, false},
		{"at home of an evening", func() (*Snapshot, *ActorSnapshot) { return base(1110, holdHome) }, false},
		{"walking out of the tavern of an evening", func() (*Snapshot, *ActorSnapshot) {
			snap, a := base(1110, holdTavern)
			a.MoveDestKind, a.MoveDestStructureID = MoveDestinationStructureEnter, holdHome
			return snap, a
		}, false},
		{"walking in to an operator's party", func() (*Snapshot, *ActorSnapshot) {
			snap, a := base(720, "")
			a.PartyAt = holdTavern
			a.MoveDestKind, a.MoveDestStructureID = MoveDestinationStructureEnter, holdTavern
			return snap, a
		}, true},
		{"walking in to the tavern with no party, on shift", func() (*Snapshot, *ActorSnapshot) {
			snap, a := base(720, "")
			a.MoveDestKind, a.MoveDestStructureID = MoveDestinationStructureEnter, holdTavern
			return snap, a
		}, false},
		{"a live summons", func() (*Snapshot, *ActorSnapshot) {
			snap, a := base(720, holdHome)
			a.PendingSummon = &PendingSummon{At: published.Add(-time.Minute)}
			return snap, a
		}, true},
		{"a summons past its read-time TTL", func() (*Snapshot, *ActorSnapshot) {
			snap, a := base(720, holdHome)
			a.PendingSummon = &PendingSummon{At: published.Add(-SummonCueRenderTTL - time.Minute)}
			return snap, a
		}, false},
		{"at a sitting court", func() (*Snapshot, *ActorSnapshot) {
			snap, a := base(720, holdHome)
			a.AtCourt = true
			return snap, a
		}, true},
		{"degeneracy flagged", func() (*Snapshot, *ActorSnapshot) {
			snap, a := base(720, holdHome)
			a.DegenStage = DegeneracyFlagged
			return snap, a
		}, true},
		{"degeneracy throttled", func() (*Snapshot, *ActorSnapshot) {
			snap, a := base(720, holdHome)
			a.DegenStage = DegeneracyThrottled
			return snap, a
		}, true},
	}
	for _, c := range cases {
		snap, a := c.set()
		if got := RestockCuesWithheld(snap, a); got != c.want {
			t.Errorf("%s: RestockCuesWithheld = %v, want %v", c.name, got, c.want)
		}
	}
	snap, a := base(1110, holdTavern)
	if RestockCuesWithheld(nil, a) || RestockCuesWithheld(snap, nil) {
		t.Error("a nil snapshot or actor must not withhold")
	}
}
