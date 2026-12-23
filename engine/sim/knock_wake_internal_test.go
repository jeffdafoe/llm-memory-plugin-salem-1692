package sim

import (
	"testing"
	"time"
)

// knock_wake_internal_test.go — LLM-18. What the village sees of a keeper who is up only
// for a knock, and what a checkpoint writes down. The knock itself: knock_wake_test.go.

var wokenNight = time.Date(2026, 6, 24, 2, 10, 0, 0, time.UTC)

// wokenKeeper is a live-in keeper whom a knock has got out of bed at wokenNight.
func wokenKeeper(id ActorID) *Actor {
	start, end := 9*60, 21*60
	k := closeupKeeper(id)
	k.State = StateIdle
	k.ScheduleStartMin, k.ScheduleEndMin = &start, &end
	k.KnockWake = &KnockWake{Structure: "tavern", Room: 1, Guest: "guest", At: wokenNight, Until: wokenNight.Add(8 * time.Hour)}
	return k
}

// The turn-out of the evening's guests goes on although the keeper is up again, and no
// party is called to his house.
func TestWokenKeeperHasNotReopened(t *testing.T) {
	k := wokenKeeper("john")
	w := keeperTavernWorld(true, k)
	w.VillageObjects = map[VillageObjectID]*VillageObject{"tavern": {ID: "tavern", Tags: []string{TagBusiness, VisitorTagTavern}}}
	placeInside(w, "tavern", "john")
	if establishmentHasAwakeKeeperPresent(w, "tavern", "", wokenNight) || keeperPresentAt(w, "tavern") || businessTendedAt(w, "tavern") {
		t.Error("a keeper up for a knock counts as open for business")
	}
	if _, ok := attendedTavern(w, wokenNight); ok {
		t.Error("the villagers can be called to a tavern whose keeper answers a knock")
	}
	k.KnockWake = nil
	if !establishmentHasAwakeKeeperPresent(w, "tavern", "", wokenNight) || !keeperPresentAt(w, "tavern") {
		t.Error("a keeper who is up counts as absent")
	}
}

// A checkpoint in the middle of it: the engine that loads it finds the keeper asleep where
// he was, in a shut house, and a new knock gets an answer.
func TestSavedRestOfAWokenKeeper(t *testing.T) {
	k := wokenKeeper("john")
	pause := wokenNight.Add(time.Hour)
	k.BreakUntil = &pause
	rest := k.SavedRest()
	if rest.State != StateSleeping || rest.SleepingUntil == nil || !rest.SleepingUntil.Equal(k.KnockWake.Until) || rest.Room != 1 || rest.BreakUntil != nil {
		t.Fatalf("saved as %+v, want the interrupted sleep alone", rest)
	}
	loaded := closeupKeeper("john")
	loaded.State, loaded.SleepingUntil, loaded.InsideRoomID = rest.State, rest.SleepingUntil, rest.Room
	loaded.ScheduleStartMin, loaded.ScheduleEndMin = k.ScheduleStartMin, k.ScheduleEndMin
	w := keeperTavernWorld(true, loaded)
	w.Assets = map[AssetID]*Asset{"house": {ID: "house"}}
	w.VillageObjects = map[VillageObjectID]*VillageObject{"tavern": {ID: "tavern", AssetID: "house", Tags: []string{TagBusiness}}}
	placeInside(w, "tavern", "john")
	if !businessLocked(w, "tavern", w.VillageObjects["tavern"]) {
		t.Error("the house is open after the restart")
	}
	if _, err := WakeExpiredNPCSleepers(wokenNight.Add(time.Minute)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if loaded.SleepingUntil == nil {
		t.Error("the keeper is up after the restart")
	}
	if !knockWouldBeAnswered(w, "tavern") {
		t.Error("the guest knocks again after the restart and nobody comes")
	}

	// Everybody else is saved as they are: back in bed, out of the house, never woken.
	k.State, k.SleepingUntil, k.BreakUntil, k.InsideRoomID = StateSleeping, &k.KnockWake.Until, nil, 1
	if got := k.SavedRest(); got != (SavedRest{State: StateSleeping, SleepingUntil: k.SleepingUntil, Room: 1}) {
		t.Errorf("back in bed, saved as %+v", got)
	}
	out := wokenKeeper("mary")
	out.InsideStructureID, out.BreakUntil = "", &pause
	if got := out.SavedRest(); got != (SavedRest{State: StateIdle, BreakUntil: &pause}) {
		t.Errorf("out of the house, saved as %+v", got)
	}
}

// Whoever is told of the waking already sees a shut house.
func TestNobodySeesTheHouseOpenAtTheKnock(t *testing.T) {
	k := wokenKeeper("john")
	until := k.KnockWake.Until
	k.State, k.SleepingUntil, k.InsideRoomID, k.KnockWake = StateSleeping, &until, 1, nil
	w := keeperTavernWorld(true, k)
	w.Phase = PhaseNight
	w.Assets = map[AssetID]*Asset{"house": {ID: "house", States: []AssetState{
		{State: "day", Tags: []string{TagDayActive}}, {State: "lit", Tags: []string{TagNightActive}}}}}
	w.VillageObjects = map[VillageObjectID]*VillageObject{"tavern": {ID: "tavern", AssetID: "house", CurrentState: "day", Tags: []string{TagBusiness}}}
	placeInside(w, "tavern", "john")
	events := 0
	w.Subscribe(SubscriberFunc(func(w *World, _ Event) {
		events++
		if keeperPresentAt(w, "tavern") {
			t.Error("the house is open while the waking is told")
		}
	}))
	if !wakeKeeperForKnock(w, "tavern", "guest", wokenNight) || events == 0 {
		t.Fatalf("harness: the keeper woken with %d events, want some", events)
	}
}

// A summons to court ends the sleep for good: he answers it, and the bed that waits for him
// does not hold him back.
func TestCourtSummonsInTheNightOfAKnock(t *testing.T) {
	for _, abed := range []bool{true, false} {
		until := courtNow.Add(3 * time.Hour)
		john := courtVillager("john", "home")
		late, end := 900, 1380
		john.ScheduleStartMin, john.ScheduleEndMin = &late, &end
		john.KnockWake = &KnockWake{Structure: "home", At: courtNow.Add(-time.Hour), Until: until}
		if abed {
			john.State, john.SleepingUntil = StateSleeping, &until
		}
		w := courtVillage(john)
		mustCall(t, w, "john")
		if john.SleepingUntil != nil || (abed && john.KnockWake != nil) {
			t.Fatalf("abed %v: sleeps until %v with mark %v, want up", abed, john.SleepingUntil, john.KnockWake)
		}
		if _, err := AutoBedAtHomeNPCs(courtNow.Add(time.Minute)).Fn(w); err != nil {
			t.Fatal(err)
		}
		if john.SleepingUntil != nil {
			t.Errorf("abed %v: put back to bed while the summons stands", abed)
		}
	}
}

// A keeper who walked out while he was up goes back to the same sleep when he comes home.
// In another bed it is a new sleep, and a knock may wake him again.
func TestWokenKeeperComesHome(t *testing.T) {
	k := wokenKeeper("john")
	k.InsideStructureID = ""
	w := keeperTavernWorld(true, k)
	at := wokenNight.Add(30 * time.Minute)
	if npcSleepHere(w, k, at) {
		t.Fatal("a keeper out of doors is put to bed")
	}
	// The go-home duty calls him like any villager who is off shift, by night and by day.
	for _, hour := range []int{3, 8} {
		if target, toWork, ok := shiftDutyTarget(w, k, hour*60, at); !ok || toWork || target != "tavern" {
			t.Errorf("at %d the duty sends him to %q (work %v, any %v), want home", hour, target, toWork, ok)
		}
	}
	k.InsideStructureID = "tavern"
	handleAutoSleepOnArrival(w, &ActorArrived{ActorID: "john", FinalStructureID: "tavern", At: at})
	if k.SleepingUntil == nil || !k.SleepingUntil.Equal(wokenNight.Add(8*time.Hour)) || k.KnockWake == nil {
		t.Errorf("home again he sleeps until %v with mark %v, want the same sleep", k.SleepingUntil, k.KnockWake)
	}

	far := wokenKeeper("mary")
	far.InsideStructureID = "elsewhere"
	w = keeperTavernWorld(true, far)
	executeNPCSleep(w, far, at)
	if far.KnockWake != nil {
		t.Error("the mark follows her into another bed")
	}
}
