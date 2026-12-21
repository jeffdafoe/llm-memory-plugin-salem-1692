package sim

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// court_call_internal_test.go — LLM-1322, the rows of the walk table. The turns go
// through EvaluateReactors, so "gets a turn" means that one really started.

// courtNow is 11:40; the court sits at noon and must be over at 12:45.
var courtNow = time.Date(2026, 12, 16, 11, 40, 0, 0, time.UTC)

const (
	courtHouse  = StructureID("meeting_house")
	courtMatter = "Anne Walker says that Josiah Thorne sold her bent pins."
)

// courtVillage is a village with a Meeting House that Gideon the constable keeps, a
// Church with the same tag, and josiah at his store.
func courtVillage(people ...*Actor) *World {
	gideon := courtVillager("gideon", courtHouse)
	gideon.WorkStructureID = courtHouse
	gideon.Attributes = map[string][]byte{AttrConstable: nil}
	w := sleepTestWorld(append(people, gideon)...)
	w.Settings.DawnTime, w.Settings.DuskTime = "07:00", "19:00"
	w.Settings.LodgingBedtimeHour = 22
	w.tickAdmission = alwaysAdmit{}
	w.reactorEval.scheduled = true // no timer: the test runs the scans
	w.Structures = map[StructureID]*Structure{}
	w.VillageObjects = map[VillageObjectID]*VillageObject{}
	for _, id := range []StructureID{"church", courtHouse, "store", "home"} {
		w.Structures[id] = &Structure{ID: id, DisplayName: string(id)}
		w.VillageObjects[VillageObjectID(id)] = &VillageObject{ID: VillageObjectID(id)}
	}
	w.VillageObjects["church"].Tags = []string{TagMeetingHouse}
	w.VillageObjects[VillageObjectID(courtHouse)].Tags = []string{TagMeetingHouse}
	return w
}

// courtVillager works at the store from 8 to 6 and stands inside at.
func courtVillager(id ActorID, at StructureID) *Actor {
	start, end := 480, 1080
	return &Actor{
		ID: id, DisplayName: string(id), Kind: KindNPCStateful, State: StateIdle,
		HomeStructureID: "home", WorkStructureID: "store", InsideStructureID: at,
		ScheduleStartMin: &start, ScheduleEndMin: &end, Needs: map[NeedKey]int{},
	}
}

func courtRequest(summoned ...ActorID) CourtCallRequest {
	return CourtCallRequest{Matter: courtMatter, Summoned: summoned, SitsAt: courtNow.Add(20 * time.Minute), Until: courtNow.Add(65 * time.Minute)}
}

func mustCall(t *testing.T, w *World, summoned ...ActorID) CourtCallReport {
	t.Helper()
	res, err := CallToCourt(courtRequest(summoned...), courtNow).Fn(w)
	if err != nil {
		t.Fatalf("CallToCourt: %v", err)
	}
	return res.(CourtCallReport)
}

// reactorTurns runs the reactor at now and returns every turn that started. The
// scan is repeated because people in one conversation take their turns one after
// another. The turns are over when it returns.
func reactorTurns(t *testing.T, w *World, now time.Time) []*ReactorTickDue {
	t.Helper()
	var got []*ReactorTickDue
	w.subscribers = []EventSubscriber{SubscriberFunc(func(_ *World, e Event) {
		if due, ok := e.(*ReactorTickDue); ok {
			got = append(got, due)
		}
	})}
	for range w.Actors {
		for _, a := range w.Actors {
			if a.WarrantDueAt != nil {
				due := now
				a.WarrantDueAt = &due
			}
		}
		if _, err := EvaluateReactors(now).Fn(w); err != nil {
			t.Fatalf("EvaluateReactors: %v", err)
		}
		for _, a := range w.Actors {
			a.TickInFlight, a.inFlightScope = false, ""
		}
	}
	return got
}

// courtTurns runs the tick that gives out turns at now and the reactor just after,
// and returns the court's reason for every turn that started with one.
func courtTurns(t *testing.T, w *World, now time.Time) map[ActorID]*CourtCallWarrantReason {
	t.Helper()
	tendCourtCall(w, now)
	return courtReasons(t, reactorTurns(t, w, now))
}

func courtReasons(t *testing.T, turns []*ReactorTickDue) map[ActorID]*CourtCallWarrantReason {
	t.Helper()
	got := map[ActorID]*CourtCallWarrantReason{}
	for _, due := range turns {
		for _, m := range due.Warrants {
			if r, ok := m.Reason.(CourtCallWarrantReason); ok {
				if got[due.ActorID] != nil {
					t.Errorf("%s is told twice at once", due.ActorID)
				}
				got[due.ActorID] = &r
			}
		}
	}
	return got
}

// courtTurn is courtTurns for one villager: nil when they got no turn with the call.
func courtTurn(t *testing.T, w *World, id ActorID, now time.Time) *CourtCallWarrantReason {
	t.Helper()
	return courtTurns(t, w, now)[id]
}

// The table: each state, for somebody summoned and for somebody invited.
func TestCourtCallWhoGetsATurn(t *testing.T) {
	inTwoHours := courtNow.Add(2 * time.Hour)
	for _, tc := range []struct {
		name              string
		change            func(w *World, a *Actor)
		summoned, invited bool
	}{
		{"keeper at the post", func(*World, *Actor) {}, true, true},
		{"hired hand on a job", func(w *World, a *Actor) {
			boss := courtVillager("boss", "store")
			w.Actors["boss"] = boss
			a.State, a.LaboringUntil = StateLaboring, &inTwoHours
			w.LaborLedger = map[LaborID]*LaborOffer{1: {ID: 1, WorkerID: a.ID, EmployerID: "boss", State: LaborStateWorking, WorkingUntil: &inTwoHours}}
		}, true, true},
		{"asleep", func(_ *World, a *Actor) {
			a.State, a.SleepingUntil, a.InsideStructureID = StateSleeping, &inTwoHours, "home"
		}, true, false},
		{"urgent need", func(_ *World, a *Actor) { a.Needs["hunger"] = NeedMax }, true, false},
		{"walking somewhere", func(_ *World, a *Actor) {
			a.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("store")}
		}, false, false},
		{"in a conversation", func(w *World, a *Actor) {
			w.Huddles = map[HuddleID]*Huddle{"hud": {ID: "hud", StructureID: "store", Members: map[ActorID]struct{}{a.ID: {}, "anne": {}}}}
			w.Actors["anne"] = courtVillager("anne", "store")
			a.CurrentHuddleID, w.Actors["anne"].CurrentHuddleID = "hud", "hud"
		}, true, true},
		{"at a meal", func(_ *World, a *Actor) {
			ticks := 10
			a.DwellCredits = map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {RemainingTicks: &ticks}}
		}, true, true},
		{"on a break", func(_ *World, a *Actor) { a.State, a.BreakUntil = StateResting, &inTwoHours }, true, false},
		{"at a short activity", func(_ *World, a *Actor) {
			a.SourceActivity = &SourceActivity{Kind: SourceActivityHarvest, Until: courtNow.Add(HarvestActivityDuration)}
		}, false, false},
		{"at a long activity", func(_ *World, a *Actor) {
			a.SourceActivity = &SourceActivity{Kind: SourceActivityBake, Until: courtNow.Add(40 * time.Minute)}
		}, true, false},
		{"at a long activity, over five minutes before", func(_ *World, a *Actor) {
			a.SourceActivity = &SourceActivity{Kind: SourceActivityRepair, Until: courtNow.Add(15 * time.Minute)}
		}, false, false},
		{"at a long activity, over a second later than that", func(_ *World, a *Actor) {
			a.SourceActivity = &SourceActivity{Kind: SourceActivityRepair, Until: courtNow.Add(15*time.Minute + time.Second)}
		}, true, false},
		{"already in the Meeting House", func(_ *World, a *Actor) { a.InsideStructureID = courtHouse }, true, true},
		{"a traveler", func(_ *World, a *Actor) { a.VisitorState = &VisitorState{} }, false, false},
		{"a player", func(_ *World, a *Actor) { a.Kind = KindPC }, false, false},
		{"scenery", func(_ *World, a *Actor) { a.Kind = KindDecorative }, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, summoned := range []bool{true, false} {
				a := courtVillager("josiah", "store")
				w := courtVillage(a)
				tc.change(w, a)
				want := tc.invited
				if summoned {
					want = tc.summoned
					mustCall(t, w, a.ID)
				} else {
					mustCall(t, w)
				}
				got := courtTurn(t, w, a.ID, courtNow)
				if (got != nil) != want {
					t.Errorf("summoned=%v: turn = %v, want %v", summoned, got != nil, want)
				}
				if got != nil && got.Summoned != summoned {
					t.Errorf("summoned=%v: the turn says %v", summoned, got.Summoned)
				}
			}
		})
	}
}

// Without the call, a hand on a job and somebody on a break are left alone: the
// call is what lets the turn through.
func TestCourtCallIsWhatWakesAHiredHand(t *testing.T) {
	until := courtNow.Add(time.Hour)
	a := courtVillager("silence", "store")
	a.State, a.LaboringUntil = StateLaboring, &until
	w := courtVillage(a)
	a.Warrants = []WarrantMeta{{Reason: IdleBackstopWarrantReason{}}}
	if ok, _ := actorCanReactNow(w, a, courtNow); ok {
		t.Fatal("an idle wake reaches a hired hand, so this test shows nothing")
	}
	for _, r := range []CourtCallWarrantReason{{Summoned: true}, {}, {Over: true}} {
		a.Warrants = []WarrantMeta{{Reason: r}}
		if ok, _ := actorCanReactNow(w, a, courtNow); !ok {
			t.Errorf("%+v does not reach a hired hand", r)
		}
	}
	// On a break only the summons comes through.
	a.State, a.LaboringUntil, a.BreakUntil = StateResting, nil, &until
	for r, want := range map[CourtCallWarrantReason]bool{{Summoned: true}: true, {}: false, {Over: true}: false, {Summoned: true, Over: true}: false} {
		a.Warrants = []WarrantMeta{{Reason: r}}
		if ok, _ := actorCanReactNow(w, a, courtNow); ok != want {
			t.Errorf("%+v on a break: %v, want %v", r, ok, want)
		}
	}
}

// A drink is waited for however near the court is, also by somebody on a break.
func TestCourtCallWaitsForADrink(t *testing.T) {
	a := courtVillager("josiah", "store")
	until := courtNow.Add(time.Hour)
	w := courtVillage(a)
	mustCall(t, w, a.ID)
	withdrawCourtWakes(w)
	near := courtNow.Add(18 * time.Minute)
	a.BreakUntil = &until
	a.SourceActivity = &SourceActivity{Kind: SourceActivityRefresh, Until: near.Add(WellDrinkDuration)}
	if courtTurn(t, w, a.ID, near) != nil {
		t.Error("the summons comes in the middle of a drink")
	}
	a.SourceActivity = nil
	if courtTurn(t, w, a.ID, near.Add(10*time.Second)) == nil {
		t.Error("no summons after the drink")
	}
}

// Things change between the wake and the turn. A call that is no longer due is
// taken off, whatever else the turn is for, and it comes back when it is due again.
func TestCourtCallIsCheckedAgainWhenTheTurnStarts(t *testing.T) {
	until := courtNow.Add(time.Hour)
	late := courtNow.Add(20 * time.Minute)
	for _, tc := range []struct {
		name     string
		summoned bool
		change   func(a *Actor)
		at       time.Time
		want     bool
	}{
		{"invited, nothing changes", false, func(*Actor) {}, courtNow, true},
		{"invited, hungry by now", false, func(a *Actor) { a.Needs["hunger"] = NeedMax }, courtNow, false},
		{"invited, set out for home", false, func(a *Actor) { a.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("home")} }, courtNow, false},
		{"invited, lay down", false, func(a *Actor) { a.BreakUntil = &until }, courtNow, false},
		{"invited, the court sits by now", false, func(*Actor) {}, late, false},
		{"summoned, hungry by now", true, func(a *Actor) { a.Needs["hunger"] = NeedMax }, courtNow, true},
		{"summoned, set out for the court", true, func(a *Actor) { a.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination(courtHouse)} }, courtNow, false},
		{"summoned for the first time, the court sits by now", true, func(*Actor) {}, late, true},
		{"summoned for the first time, the court has sat a while", true, func(*Actor) {}, late.Add(time.Minute), true},
	} {
		a := courtVillager("josiah", "store")
		w := courtVillage(a)
		var ids []ActorID
		if tc.summoned {
			ids = append(ids, a.ID)
		}
		mustCall(t, w, ids...)
		a.Warrants = append(a.Warrants, WarrantMeta{Reason: NPCSpeechWarrantReason{SpeechID: 7}})
		a.State = StateIdle
		tc.change(a)
		turns := reactorTurns(t, w, tc.at)
		if got := courtReasons(t, turns)[a.ID] != nil; got != tc.want {
			t.Errorf("%s: the turn carries the call: %v, want %v", tc.name, got, tc.want)
		}
		if g := w.courtCall.seen(a.ID); !tc.summoned && (g.Turns > 0) != tc.want {
			t.Errorf("%s: %d turns counted", tc.name, g.Turns)
		}
		heard := slices.ContainsFunc(turns, func(d *ReactorTickDue) bool {
			return d.ActorID == a.ID && slices.ContainsFunc(d.Warrants, func(m WarrantMeta) bool { return m.Kind() == WarrantKindNPCSpoke })
		})
		if resting := a.BreakUntil != nil; heard == resting {
			t.Errorf("%s: a turn for what was said to him: %v", tc.name, heard)
		}
	}

	// The need eases before the court sits: one invitation.
	hungry := courtVillager("anne", "store")
	hungry.Needs["hunger"] = NeedMax
	v := courtVillage(hungry)
	mustCall(t, v)
	if courtTurn(t, v, "anne", courtNow) != nil {
		t.Error("invited while she is starving")
	}
	hungry.Needs["hunger"] = 0
	if courtTurn(t, v, "anne", courtNow.Add(time.Minute)) == nil || courtTurn(t, v, "anne", courtNow.Add(2*time.Minute)) != nil {
		t.Error("she has eaten, and does not get one invitation")
	}

	// A reminder waiting when the court sits is not sent.
	a := courtVillager("josiah", "store")
	w := courtVillage(a)
	mustCall(t, w, a.ID)
	courtTurn(t, w, a.ID, courtNow)
	tendCourtCall(w, courtNow.Add(19*time.Minute))
	if !hasCourtCallWarrant(a.Warrants) {
		t.Fatal("no reminder is waiting")
	}
	if n := len(reactorTurns(t, w, late)); n != 0 {
		t.Errorf("%d turns for a reminder that is too late", n)
	}
}

// Work that was waiting when the summons came gets no turn. What was said to the
// villager does, alone.
func TestCourtCallWithdrawsWaitingWork(t *testing.T) {
	for _, spoken := range []bool{false, true} {
		a := courtVillager("josiah", courtHouse)
		w := courtVillage(a)
		tryStampWarrant(w, a, WarrantMeta{Reason: ShiftDutyWarrantReason{ToWork: true, TargetStructureID: "store"}}, courtNow)
		if spoken {
			tryStampWarrant(w, a, WarrantMeta{Reason: NPCSpeechWarrantReason{SpeechID: 7}}, courtNow)
		}
		mustCall(t, w)
		withdrawCourtWakes(w)
		turns := reactorTurns(t, w, courtNow)
		switch {
		case !spoken && len(turns) != 0:
			t.Errorf("a turn for work: %+v", turns[0].Warrants)
		case spoken && (len(turns) != 1 || len(turns[0].Warrants) != 1 || turns[0].Warrants[0].Kind() != WarrantKindNPCSpoke):
			t.Errorf("turns = %+v, want one for what was said", turns)
		}
	}
}

// No second wake while the turn with the first is still going on; and the end of
// the court reaches somebody whose turn is going on when it ends.
func TestCourtCallDuringATurn(t *testing.T) {
	a := courtVillager("josiah", "store")
	w := courtVillage(a)
	mustCall(t, w, a.ID)
	courtTurn(t, w, a.ID, courtNow)
	a.TickInFlight = true
	tendCourtCall(w, courtNow.Add(6*time.Minute))
	if len(a.Warrants) != 0 {
		t.Errorf("a wake is added in the middle of a turn: %+v", a.Warrants)
	}
	a.InsideStructureID = courtHouse
	if _, err := EndCourtCall(courtNow.Add(7 * time.Minute)).Fn(w); err != nil {
		t.Fatal(err)
	}
	a.TickInFlight = false
	if r := courtTurn(t, w, a.ID, courtNow.Add(8*time.Minute)); r == nil || !r.Over {
		t.Errorf("after his turn: %+v, want word of the end", r)
	}
	if r := courtTurn(t, w, a.ID, courtNow.Add(9*time.Minute)); r != nil {
		t.Errorf("told again: %+v", r)
	}
}

// Word that the last court is over does not stand in the way of a new call.
func TestCourtCallAfterAnother(t *testing.T) {
	a := courtVillager("josiah", courtHouse)
	w := courtVillage(a)
	mustCall(t, w)
	if _, err := EndCourtCall(courtNow).Fn(w); err != nil {
		t.Fatal(err)
	}
	if !hasCourtWarrant(a.Warrants) {
		t.Fatal("no word of the end is waiting")
	}
	mustCall(t, w, a.ID)
	if r := courtReasons(t, reactorTurns(t, w, courtNow))[a.ID]; r == nil || r.Over || !r.Summoned {
		t.Errorf("the turn is for %+v, want the new summons alone", r)
	}
}

// Somebody whose arrival showed them the call is not woken for it again.
func TestCourtCallReadOnArrival(t *testing.T) {
	for _, at := range []StructureID{"store", courtHouse} { // "elsewhere", and the room
		a := courtVillager("josiah", at)
		w := courtVillage(a)
		mustCall(t, w)
		withdrawCourtWakes(w)
		tryStampWarrant(w, a, WarrantMeta{Reason: ArrivalWarrantReason{AtStructureID: at}}, courtNow)
		turns := reactorTurns(t, w, courtNow)
		if len(turns) != 1 || turns[0].ActorID != a.ID || turns[0].Warrants[0].Kind() != WarrantKindArrived {
			t.Fatalf("turns = %+v, want one for his arrival", turns)
		}
		if courtTurn(t, w, a.ID, courtNow.Add(time.Minute)) != nil {
			t.Errorf("at %s: a second turn for the same call", at)
		}
	}
}

// Who leaves just before the court sits is still summoned, also when the next look
// comes just after. Who turns back at the door has not left.
func TestCourtCallLeavingAtNoon(t *testing.T) {
	sits := courtNow.Add(20 * time.Minute)
	a := courtVillager("josiah", courtHouse)
	w := courtVillage(a)
	mustCall(t, w, a.ID)
	tendCourtCall(w, sits.Add(-time.Second))
	a.InsideStructureID = "store"
	tendCourtCall(w, sits.Add(time.Second))
	if !w.courtCall.summons(a.ID) {
		t.Error("he left before the court sat, and the summons is gone")
	}
	a.InsideStructureID = courtHouse
	tendCourtCall(w, sits.Add(3*time.Second))
	a.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("store")}
	tendCourtCall(w, sits.Add(5*time.Second))
	if w.courtCall.summons(a.ID) {
		t.Error("he walks out of the court, and the summons stands")
	}
	a.MoveIntent = nil
	tendCourtCall(w, sits.Add(7*time.Second))
	if !w.courtCall.summons(a.ID) {
		t.Error("he stopped at the door, and the summons is gone")
	}
}

// Somebody walking, or busy for a moment, gets the call when that is over.
func TestCourtCallWaitsForTheArrival(t *testing.T) {
	a := courtVillager("josiah", "")
	a.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("store")}
	w := courtVillage(a)
	mustCall(t, w)
	if courtTurn(t, w, a.ID, courtNow) != nil {
		t.Fatal("a turn on the road")
	}
	a.MoveIntent, a.InsideStructureID = nil, "store"
	if courtTurn(t, w, a.ID, courtNow.Add(time.Minute)) == nil {
		t.Error("no turn on arrival")
	}
}

func TestCourtCallRepeats(t *testing.T) {
	w := courtVillage(courtVillager("josiah", "store"), courtVillager("anne", "home"))
	mustCall(t, w, "josiah")
	var asked, invited []int
	for m := 0; m < 65; m++ {
		turns := courtTurns(t, w, courtNow.Add(time.Duration(m)*time.Minute))
		if r := turns["josiah"]; r != nil {
			asked = append(asked, m)
			if r.Again != (m > 0) {
				t.Errorf("minute %d: Again = %v", m, r.Again)
			}
		}
		if turns["anne"] != nil {
			invited = append(invited, m)
		}
	}
	if !slices.Equal(asked, []int{0, 5, 10, 15}) {
		t.Errorf("summoned: turns at minutes %v, want 0, 5, 10, 15 and none once the court sits", asked)
	}
	if !slices.Equal(invited, []int{0}) {
		t.Errorf("invited: turns at minutes %v, want one", invited)
	}
}

// Who has set out or has come is not asked again; who turns back is.
func TestCourtCallStopsWhenAnswered(t *testing.T) {
	a := courtVillager("josiah", "store")
	w := courtVillage(a)
	mustCall(t, w, a.ID)
	courtTurn(t, w, a.ID, courtNow)
	a.InsideStructureID, a.MoveIntent = "", &MoveIntent{Destination: NewStructureEnterDestination(courtHouse)}
	if courtTurn(t, w, a.ID, courtNow.Add(6*time.Minute)) != nil {
		t.Error("asked again on the way there")
	}
	a.MoveIntent, a.InsideStructureID = nil, courtHouse
	if courtTurn(t, w, a.ID, courtNow.Add(7*time.Minute)) != nil {
		t.Error("asked again in the room")
	}
	a.InsideStructureID = "store"
	if courtTurn(t, w, a.ID, courtNow.Add(8*time.Minute)) == nil {
		t.Error("he left before the court sat, and is not asked again")
	}
}

// A wake that never became a turn is sent again.
func TestCourtCallLostWakeIsSentAgain(t *testing.T) {
	a := courtVillager("josiah", "store")
	w := courtVillage(a)
	mustCall(t, w)
	if !hasCourtCallWarrant(a.Warrants) {
		t.Fatal("the call stamped no wake")
	}
	clearWarrant(a) // what the rate limit does to a wake that waited too long
	if courtTurn(t, w, a.ID, courtNow.Add(2*time.Minute)) == nil {
		t.Error("the invitation is lost with its wake")
	}
}

// A break is cut short once.
func TestCourtCallCutsABreakOnce(t *testing.T) {
	a := courtVillager("josiah", "store")
	until := courtNow.Add(2 * time.Hour)
	a.State, a.BreakUntil = StateResting, &until
	w := courtVillage(a)
	mustCall(t, w, a.ID)
	if courtTurn(t, w, a.ID, courtNow) == nil || a.BreakUntil != nil {
		t.Fatalf("the summons did not end the break (until %v)", a.BreakUntil)
	}
	a.State, a.BreakUntil = StateResting, &until
	if courtTurn(t, w, a.ID, courtNow.Add(6*time.Minute)) != nil {
		t.Error("his second break is cut too")
	}
}

func TestCourtCallSleeper(t *testing.T) {
	until := courtNow.Add(3 * time.Hour)
	abed := func(id ActorID) *Actor {
		a := courtVillager(id, "home")
		late, end := 900, 1380 // works from 3 in the afternoon
		a.ScheduleStartMin, a.ScheduleEndMin = &late, &end
		a.State, a.SleepingUntil = StateSleeping, &until
		return a
	}
	john, anne := abed("john"), abed("anne")
	john.Needs["tiredness"] = NeedMax
	// An unscheduled villager at home is put to bed at any hour, so that is the
	// case in which the sweep would undo the knock.
	john.ScheduleStartMin, john.ScheduleEndMin = nil, nil
	w := courtVillage(john, anne)
	report := mustCall(t, w, "john")

	if john.SleepingUntil != nil || anne.SleepingUntil == nil {
		t.Fatalf("john sleeps until %v, anne until %v; want john alone woken", john.SleepingUntil, anne.SleepingUntil)
	}
	if len(report.Summoned) != 1 || !report.Summoned[0].Woken {
		t.Errorf("summoned = %+v, want john, woken", report.Summoned)
	}
	if slices.ContainsFunc(report.Invited, func(p CourtCallPerson) bool { return p.ID == "anne" }) {
		t.Error("a sleeper is listed as invited")
	}
	if r := courtTurn(t, w, "john", courtNow); r == nil || !r.Woken {
		t.Errorf("john's turn = %+v, want one that says he was woken", r)
	}
	if r := courtTurn(t, w, "john", courtNow.Add(6*time.Minute)); r == nil || r.Woken {
		t.Errorf("john's second turn = %+v, want one that does not say it again", r)
	}

	bed := func(now time.Time) {
		if _, err := AutoBedAtHomeNPCs(now).Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	bed(courtNow.Add(10 * time.Minute))
	if john.SleepingUntil != nil {
		t.Error("john is put back to bed while the summons stands")
	}
	if _, err := EndCourtCall(courtNow.Add(15 * time.Minute)).Fn(w); err != nil {
		t.Fatal(err)
	}
	bed(courtNow.Add(16 * time.Minute))
	if john.SleepingUntil == nil {
		t.Error("john may not sleep again after the court")
	}

	// Anne wakes by herself while a call stands: she is invited then.
	mustCall(t, w)
	wakeNPC(w, anne, courtNow)
	if courtTurn(t, w, "anne", courtNow.Add(time.Minute)) == nil {
		t.Error("awake now, and not invited")
	}
}

// The engine's own movers leave alone whoever answers the court, and nobody else.
func TestCourtCallHoldsOffTheMovers(t *testing.T) {
	duty := func(w *World, a *Actor, now time.Time) bool {
		_, _, ok := shiftDutyTarget(w, a, localMinuteOfDay(w, now), now)
		return ok
	}
	away := func() *Actor { return courtVillager("josiah", "") } // off his post, on shift

	a := away()
	w := courtVillage(a)
	if !duty(w, a, courtNow) {
		t.Fatal("no duty without a call, so this test shows nothing")
	}
	mustCall(t, w)
	if !duty(w, a, courtNow) {
		t.Error("an invitation silences the duty")
	}
	if !tryStampWarrant(w, a, WarrantMeta{Reason: ShiftDutyWarrantReason{}}, courtNow) {
		t.Error("an invitation stops the wake for work")
	}
	a.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination(courtHouse)}
	if duty(w, a, courtNow) {
		t.Error("called back to work on the way to court")
	}
	a.MoveIntent, a.InsideStructureID = nil, courtHouse
	if duty(w, a, courtNow) {
		t.Error("called back to work out of the Meeting House")
	}

	a = away()
	w = courtVillage(a)
	mustCall(t, w, a.ID)
	if duty(w, a, courtNow) {
		t.Error("a summons leaves the duty standing")
	}
	for _, r := range []WarrantReason{ShiftDutyWarrantReason{}, ReturnToPostWarrantReason{}, SeekWorkWarrantReason{},
		ConstableRoundsWarrantReason{}, RestockWarrantReason{}, FarmUpkeepWarrantReason{}, StallRepairHiredWarrantReason{},
		EnRouteCheckWarrantReason{}} {
		if tryStampWarrant(w, a, WarrantMeta{Reason: r}, courtNow) {
			t.Errorf("a summoned villager is woken for %s", r.Kind())
		}
	}
	for _, r := range []WarrantReason{NeedThresholdWarrantReason{Need: "hunger"}, NPCSpeechWarrantReason{SpeechID: 1}} {
		if !tryStampWarrant(w, a, WarrantMeta{Reason: r}, courtNow) {
			t.Errorf("a summoned villager is not woken for %s", r.Kind())
		}
	}

	// Off shift and worn out, he is marched home by the engine; not from here.
	start, end := 900, 1380
	a.ScheduleStartMin, a.ScheduleEndMin, a.Needs["tiredness"] = &start, &end, NeedMax
	if duty(w, a, courtNow) {
		t.Error("a worn-out villager is marched home while the summons stands")
	}
	w.courtCall = nil
	if !duty(w, a, courtNow) {
		t.Fatal("he would not be marched home anyway, so the line above shows nothing")
	}

	// Homeless, he is led to a place to rest.
	a.HomeStructureID = ""
	clearWarrant(a)
	red := w.Settings.NeedThresholds.Get(restFallbackTirednessNeed)
	rests := func() bool { return needsRestFallback(w, a, courtNow, localMinuteOfDay(w, courtNow), red) }
	if !rests() {
		t.Fatal("no rest march without a call, so this test shows nothing")
	}
	mustCall(t, w, a.ID)
	clearWarrant(a)
	if rests() {
		t.Error("led away to rest while the summons stands")
	}
}

// The constable is at his post, so a call finds him in the room: no new tour.
func TestCourtCallKeepsTheConstable(t *testing.T) {
	w := courtVillage()
	gideon := w.Actors["gideon"]
	if !ConstableRoundsDue(w, gideon, time.Hour, courtNow) {
		t.Fatal("no tour is due, so this test shows nothing")
	}
	mustCall(t, w)
	if ConstableRoundsDue(w, gideon, time.Hour, courtNow) {
		t.Error("he sets off on his rounds before the court")
	}
}

// What a villager's snapshot says, before and after the court sits.
func TestCourtCallStanding(t *testing.T) {
	a := courtVillager("josiah", "store")
	w := courtVillage(a)
	before, sits := courtNow.Add(time.Minute), courtNow.Add(20*time.Minute)
	type standing struct{ any, summoned, here, coming bool }
	look := func(now time.Time) standing {
		tendCourtCall(w, now)
		c := w.publishedActorSnapshot(a, now, nil, nil).CourtCall
		if c == nil {
			return standing{}
		}
		if c.At != courtHouse || c.Matter != courtMatter || c.SitsMinute != 720 {
			t.Errorf("snapshot = %+v", c)
		}
		return standing{true, c.Summoned, c.Here, c.Coming}
	}
	check := func(what string, got, want standing) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %+v, want %+v", what, got, want)
		}
	}
	check("no call", look(before), standing{})

	mustCall(t, w)
	check("invited", look(before), standing{any: true})
	a.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination(courtHouse)}
	check("invited, on the way", look(before), standing{any: true, coming: true})
	a.MoveIntent, a.InsideStructureID = nil, courtHouse
	check("invited, there", look(sits), standing{any: true, here: true})
	a.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("store")}
	check("invited, walking out", look(sits), standing{})

	w.courtCall, a.MoveIntent, a.InsideStructureID = nil, nil, courtHouse
	mustCall(t, w)
	look(before)
	a.InsideStructureID = "store"
	check("invited, came and left before it sat", look(before), standing{})

	w.courtCall = nil
	mustCall(t, w)
	check("invited, never came, the court sits", look(sits), standing{})

	w.courtCall = nil
	mustCall(t, w, a.ID)
	check("summoned", look(before), standing{any: true, summoned: true})
	a.InsideStructureID = courtHouse
	check("summoned, there", look(before), standing{any: true, summoned: true, here: true})
	a.InsideStructureID = "store"
	check("summoned, left before it sat", look(before), standing{any: true, summoned: true})
	check("summoned, never back, the court sits", look(sits), standing{any: true, summoned: true})
	a.InsideStructureID = courtHouse
	look(sits)
	a.InsideStructureID = "store"
	check("summoned, left while it sat", look(sits), standing{})

	w.courtCall = nil
	mustCall(t, w, a.ID)
	if c := w.publishedActorSnapshot(a, courtNow.Add(65*time.Minute), nil, nil).CourtCall; c != nil {
		t.Errorf("past its time, and before the tick that ends it: %+v", c)
	}
}

// The end: cleared for everybody, with word to those there or on the way. Nobody
// is turned round.
func TestCourtCallEnds(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(w *World) (at time.Time)
		sat  bool
	}{
		{"by hand, before it sits", func(w *World) time.Time {
			at := courtNow.Add(10 * time.Minute)
			if _, err := EndCourtCall(at).Fn(w); err != nil {
				t.Fatal(err)
			}
			return at
		}, false},
		{"its time is up", func(w *World) time.Time {
			at := courtNow.Add(65 * time.Minute)
			tendCourtCall(w, at.Add(-time.Second))
			if w.courtCall == nil {
				t.Fatal("over a second early")
			}
			tendCourtCall(w, at)
			return at
		}, true},
		{"the Meeting House is gone", func(w *World) time.Time {
			delete(w.Structures, courtHouse)
			tendCourtCall(w, courtNow.Add(time.Minute))
			return courtNow.Add(time.Minute)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			there, coming, home := courtVillager("there", courtHouse), courtVillager("coming", ""), courtVillager("home", "store")
			walk := &MoveIntent{Destination: NewStructureEnterDestination(courtHouse)}
			coming.MoveIntent = walk
			w := courtVillage(there, coming, home)
			mustCall(t, w, home.ID, "gone") // a name that is nobody does no harm
			// A wake not taken yet is withdrawn with the call.
			if !hasCourtCallWarrant(home.Warrants) {
				t.Fatal("no wake pending")
			}
			at := tc.end(w)
			if w.courtCall != nil {
				t.Fatal("the call still stands")
			}
			if home.WarrantedSince != nil {
				t.Errorf("home keeps a wake for a court that is over: %+v", home.Warrants)
			}
			if coming.MoveIntent != walk {
				t.Error("the engine turned somebody round")
			}
			turns := courtTurns(t, w, at)
			for _, a := range []*Actor{there, coming} {
				if r := turns[a.ID]; r == nil || !r.Over || r.Sat != tc.sat {
					t.Errorf("%s: %+v, want word that it is over (sat=%v)", a.ID, r, tc.sat)
				}
			}
			if turns[home.ID] != nil || courtTurn(t, w, home.ID, at.Add(time.Minute)) != nil {
				t.Error("somebody who never came is told")
			}
			if st := w.publishedActorSnapshot(there, at, nil, nil); st.CourtCall != nil {
				t.Error("the snapshot still carries the call")
			}
		})
	}
}

func TestCourtCallRefusals(t *testing.T) {
	w := courtVillage(courtVillager("josiah", "store"))
	call := func(change func(*CourtCallRequest)) error {
		req := courtRequest()
		change(&req)
		_, err := CallToCourt(req, courtNow).Fn(w)
		return err
	}
	for _, tc := range []struct {
		name   string
		change func(*CourtCallRequest)
		want   error
	}{
		{"no matter", func(r *CourtCallRequest) { r.Matter = " \n " }, ErrCourtNoMatter},
		{"too long a matter", func(r *CourtCallRequest) { r.Matter = string(make([]rune, MaxCourtMatterRunes+1)) + "x" }, ErrCourtMatterTooLong},
		{"sits now", func(r *CourtCallRequest) { r.SitsAt = courtNow }, ErrCourtCallTimes},
		{"over before it sits", func(r *CourtCallRequest) { r.Until = r.SitsAt }, ErrCourtCallTimes},
	} {
		if err := call(tc.change); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if w.courtCall != nil {
		t.Fatal("a refused call stands")
	}
	if _, err := EndCourtCall(courtNow).Fn(w); !errors.Is(err, ErrCourtNotCalled) {
		t.Errorf("ending nothing: %v", err)
	}
	if _, err := CourtCallStatus(courtNow).Fn(w); !errors.Is(err, ErrCourtNotCalled) {
		t.Errorf("reading nothing: %v", err)
	}
	mustCall(t, w, "josiah")
	first := w.courtCall
	if err := call(func(r *CourtCallRequest) { r.Matter = "another" }); !errors.Is(err, ErrCourtCalled) || w.courtCall != first || first.Matter != courtMatter {
		t.Errorf("a second call: %v, and the first is %+v", err, first)
	}
}

// Two buildings carry the tag; the court sits in the constable's.
func TestCourtMeetingHouse(t *testing.T) {
	w := courtVillage()
	if at, ok := courtMeetingHouse(w); !ok || at != courtHouse {
		t.Errorf("with the constable: %q %v", at, ok)
	}
	delete(w.Actors, "gideon")
	if at, ok := courtMeetingHouse(w); ok {
		t.Errorf("two tagged and no constable: %q, want none", at)
	}
	if _, err := CallToCourt(courtRequest(), courtNow).Fn(w); !errors.Is(err, ErrCourtNoMeetingHouse) {
		t.Errorf("the call: %v", err)
	}
	w.Structures[meetingHouseID] = &Structure{ID: meetingHouseID}
	if at, ok := courtMeetingHouse(w); !ok || at != meetingHouseID {
		t.Errorf("with the building the Magistrate sits in: %q %v", at, ok)
	}
	delete(w.Structures, meetingHouseID)
	w.VillageObjects["church"].Tags = nil
	if at, ok := courtMeetingHouse(w); !ok || at != courtHouse {
		t.Errorf("the only one tagged: %q %v", at, ok)
	}
}

func TestCourtCallReport(t *testing.T) {
	seen := courtNow
	jeff := &Actor{ID: "jeff", DisplayName: "Jeff", Kind: KindPC, InsideStructureID: courtHouse, LastPCSeenAt: &seen}
	gone := &Actor{ID: "gone", DisplayName: "Gone", Kind: KindPC, InsideStructureID: courtHouse}
	elias := courtVillager("elias", "")
	elias.VisitorState = &VisitorState{}
	elias.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination(courtHouse)}
	duck := &Actor{ID: "duck", DisplayName: "Duck", Kind: KindDecorative, InsideStructureID: courtHouse}
	w := courtVillage(courtVillager("josiah", "store"), courtVillager("anne", "store"), jeff, gone, elias, duck)
	res, err := CallToCourtByName(courtRequest(), []string{"Josiah", "Jeff"}, courtNow).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	r := res.(CourtCallReport)
	names := func(l []CourtCallPerson) (out []string) {
		for _, p := range l {
			out = append(out, p.Name+" "+p.Where)
		}
		return out
	}
	for _, tc := range []struct {
		what      string
		got, want []string
	}{
		{"summoned", names(r.Summoned), []string{"josiah away"}},
		{"invited", names(r.Invited), []string{"anne away", "gideon here"}},
		{"present", names(r.Present), []string{"Jeff here", "gideon here"}},
		{"coming", names(r.Coming), []string{"elias coming"}},
		{"not called", r.NotCalled, []string{"Jeff"}},
	} {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s = %v, want %v", tc.what, tc.got, tc.want)
		}
	}
	courtTurn(t, w, "josiah", courtNow)
	res, err = CourtCallStatus(courtNow).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	if r := res.(CourtCallReport); r.Summoned[0].Turns != 1 {
		t.Errorf("josiah has had %d turns, want 1", r.Summoned[0].Turns)
	}
	// Once the court sits, a villager who never had word of it is not on the list.
	w.courtCall.Seen["anne"].Turns = 0
	if r := courtCallReport(w, courtNow.Add(21*time.Minute)); !slices.Equal(names(r.Invited), []string{"gideon here"}) {
		t.Errorf("invited, the court sits: %v", names(r.Invited))
	}
	w.courtCall = nil
	if _, err := CallToCourtByName(courtRequest(), []string{"Nobody"}, courtNow).Fn(w); err == nil || w.courtCall != nil {
		t.Errorf("an unknown name: %v, call %v", err, w.courtCall)
	}
}

// The familiar tick is what keeps the call going, and a new world has none.
func TestCourtCallRunsOnTheFamiliarTick(t *testing.T) {
	w := courtVillage(courtVillager("josiah", "store"))
	mustCall(t, w)
	if _, err := EvaluateFamiliarTick(courtNow.Add(65 * time.Minute)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if w.courtCall != nil {
		t.Error("the call outlives its time")
	}
	if NewWorld(Repository{}).courtCall != nil {
		t.Error("a new world starts with a call")
	}
}
