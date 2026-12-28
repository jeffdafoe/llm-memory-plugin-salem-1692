package sim

import (
	"strings"
	"testing"
	"time"
)

// labor_booking_wake_internal_test.go — LLM-1414: a villager who has promised a job gets up
// for it. Live on 2026-12-22, Lewis Walker (own shift from 9) had promised to be at the Mill
// at 7, slept until 8:14 and began at 8:17.

// wbBedtime is when the bed sweep takes the villagers of these tests, 9 hours before 7.
var wbBedtime = lbAt(16, 22, 0)

// wbWorld is lbWorld with Lewis in his own home, on his own shift from 9 to 19, and
// Josiah's shop opening at opens (minute of the day).
func wbWorld(opens int) *World {
	w := lbWorld()
	w.Settings.LodgingBedtimeHour = 22
	w.Settings.LaborBookingWakeLead = DefaultLaborBookingWakeLead
	w.Structures["home"] = &Structure{ID: "home", DisplayName: "Walker Residence"}
	w.Structures["inn"] = &Structure{ID: "inn", DisplayName: "Inn", Rooms: []*Room{
		{ID: 1, StructureID: "inn", Kind: RoomKindPrivate, Name: "bedroom_1"},
	}}
	w.Actors["josiah"].ScheduleStartMin = lrIntp(opens)
	lewis := w.Actors["lewis"]
	lewis.HomeStructureID, lewis.InsideStructureID = "home", "home"
	lewis.ScheduleStartMin, lewis.ScheduleEndMin = lrIntp(9*60), lrIntp(19*60)
	return w
}

func wbLodger(w *World) {
	a := w.Actors["lewis"]
	a.HomeStructureID, a.InsideStructureID = "", "inn"
	a.ScheduleStartMin, a.ScheduleEndMin = nil, nil
	expires := lbAt(30, 0, 0)
	a.RoomAccess = map[RoomAccessKey]*RoomAccess{
		{RoomID: 1, Source: AccessSourceLedger}: {RoomID: 1, Source: AccessSourceLedger, Active: true, ExpiresAt: &expires},
	}
}

func wbSweepLabor(t *testing.T, w *World, now time.Time) {
	t.Helper()
	if _, err := EvaluateLaborLedgerSweep(now).Fn(w); err != nil {
		t.Fatal(err)
	}
}

// TestPromisedHandIsUpForHisJob runs the sleep and the labor sweep once a minute from
// bedtime to 10:00, as the engine does, and reads when Lewis gets up and when he is sent. The
// village has no ground to walk on, so once he is sent he stays where he is: the bed sweep
// gets every chance at him until the job is void for want of an arrival.
//
// The two sweeps have a timer each, so either can be first in a minute. Each case runs both
// ways.
func TestPromisedHandIsUpForHisJob(t *testing.T) {
	// night is how one night went. sent is when the job left booked, and as what.
	type night struct {
		woke, sent time.Time
		as         LaborLedgerState
		bedAgain   bool // after the wake he went back to bed
	}
	sentAt := func(woke, sent time.Time) night { return night{woke: woke, sent: sent, as: LaborStateEnRoute} }
	cases := []struct {
		name  string
		opens int // the shop's opening, and the start of the job
		setup func(w *World)
		// at runs before the sweeps of its minute.
		at   map[time.Time]func(w *World)
		want night
		// laborFirst is the night when the labor sweep is first, if it differs.
		laborFirst *night
	}{
		{name: "Lewis's case: the shop opens at 7, his own shift at 9", opens: 7 * 60,
			want: sentAt(lbAt(17, 6, 30), lbAt(17, 7, 0))},
		{name: "a shop that opens at 6", opens: 6 * 60,
			want: sentAt(lbAt(17, 5, 30), lbAt(17, 6, 0))},
		{name: "a hand without posted hours, who would wake at dawn", opens: 7 * 60,
			setup: func(w *World) { w.Actors["lewis"].ScheduleStartMin, w.Actors["lewis"].ScheduleEndMin = nil, nil },
			want:  sentAt(lbAt(17, 6, 30), lbAt(17, 7, 0))},
		{name: "a lodger", opens: 7 * 60, setup: wbLodger,
			want: sentAt(lbAt(17, 6, 30), lbAt(17, 7, 0))},
		{name: "a lodger, a shop that opens at 6", opens: 6 * 60, setup: wbLodger,
			want: sentAt(lbAt(17, 5, 30), lbAt(17, 6, 0))},
		{name: "a lodger whose job is at the inn he sleeps in", opens: 6 * 60,
			setup: func(w *World) {
				wbLodger(w)
				w.Actors["josiah"].WorkStructureID, w.Actors["josiah"].InsideStructureID = "inn", "inn"
			},
			// He is there already, so the work begins at once and runs to 10:00.
			want: night{woke: lbAt(17, 5, 30), sent: lbAt(17, 6, 0), as: LaborStateWorking}},
		{name: "a shop that opens an hour after his own shift begins", opens: 10 * 60,
			want: sentAt(lbAt(17, 9, 0), lbAt(17, 10, 0))},
		{name: "nothing promised", opens: 7 * 60,
			setup: func(w *World) { delete(w.LaborLedger, 1) },
			want:  night{woke: lbAt(17, 9, 0)}},
		{name: "called off while he sleeps", opens: 7 * 60,
			at: map[time.Time]func(w *World){lbAt(17, 3, 0): func(w *World) {
				lapseBooking(w, w.LaborLedger[1], BookingLapse{Outcome: BookingCalledOff, By: LaborRoleEmployer}, lbAt(17, 3, 0))
			}},
			want: night{woke: lbAt(17, 9, 0)}},
		{name: "lapsed while he sleeps, the owner has left the village", opens: 7 * 60,
			at:   map[time.Time]func(w *World){lbAt(17, 3, 0): func(w *World) { delete(w.Actors, "josiah") }},
			want: night{woke: lbAt(17, 9, 0)}},
		// When a villager is removed, only the labor sweep takes his jobs off the ledger.
		{name: "the owner leaves the village in the minute of the wake", opens: 7 * 60,
			at:         map[time.Time]func(w *World){lbAt(17, 6, 30): func(w *World) { delete(w.Actors, "josiah") }},
			want:       night{woke: lbAt(17, 6, 30), bedAgain: true},
			laborFirst: &night{woke: lbAt(17, 9, 0)}},
		{name: "called off after he got up", opens: 7 * 60,
			at: map[time.Time]func(w *World){lbAt(17, 6, 40): func(w *World) {
				lapseBooking(w, w.LaborLedger[1], BookingLapse{Outcome: BookingCalledOff, By: LaborRoleEmployer}, lbAt(17, 6, 40))
			}},
			want: night{woke: lbAt(17, 6, 30), bedAgain: true}},
		{name: "the lead is raised to an hour in the night", opens: 7 * 60,
			at:   map[time.Time]func(w *World){lbAt(17, 3, 0): func(w *World) { wbSetLead(w, "60") }},
			want: sentAt(lbAt(17, 6, 0), lbAt(17, 7, 0))},
		{name: "the lead is raised past the moment it is", opens: 7 * 60,
			at:   map[time.Time]func(w *World){lbAt(17, 5, 0): func(w *World) { wbSetLead(w, "180") }},
			want: sentAt(lbAt(17, 5, 0), lbAt(17, 7, 0))},
		{name: "the lead is set to 0", opens: 7 * 60,
			setup: func(w *World) { wbSetLead(w, "0") },
			want:  sentAt(lbAt(17, 7, 0), lbAt(17, 7, 0)),
			// Still asleep when the labor sweep looks, he is sent by the next one.
			laborFirst: &night{woke: lbAt(17, 7, 0), sent: lbAt(17, 7, 1), as: LaborStateEnRoute}},
		// Dawn is at 7, so the bed sweep would still take him for the whole of this time.
		{name: "thirsty past an opening before dawn", opens: 6 * 60,
			at: map[time.Time]func(w *World){
				lbAt(17, 5, 0):  func(w *World) { w.Actors["lewis"].Needs = map[NeedKey]int{"thirst": NeedMax} },
				lbAt(17, 6, 40): func(w *World) { w.Actors["lewis"].Needs = nil },
			},
			want: sentAt(lbAt(17, 5, 30), lbAt(17, 6, 40))},
	}
	for _, tc := range cases {
		for _, laborFirst := range []bool{false, true} {
			order := ", sleep sweep first"
			want := tc.want
			if laborFirst {
				order = ", labor sweep first"
				if tc.laborFirst != nil {
					want = *tc.laborFirst
				}
			}
			t.Run(tc.name+order, func(t *testing.T) {
				w := wbWorld(tc.opens)
				w.LaborLedger[1] = lbBooking(1, lbAt(17, tc.opens/60, tc.opens%60))
				if tc.setup != nil {
					tc.setup(w)
				}
				lewis := w.Actors["lewis"]
				sleepSweep(t, w, wbBedtime)
				if lewis.SleepingUntil == nil {
					t.Fatal("fixture: the sweep did not bed him")
				}
				var got night
				for now := wbBedtime.Add(time.Minute); !now.After(lbAt(17, 10, 5)); now = now.Add(time.Minute) {
					if do := tc.at[now]; do != nil {
						do(w)
					}
					if laborFirst {
						wbSweepLabor(t, w, now)
						sleepSweep(t, w, now)
					} else {
						sleepSweep(t, w, now)
						wbSweepLabor(t, w, now)
					}
					asleep := lewis.SleepingUntil != nil
					if !asleep && got.woke.IsZero() {
						got.woke = now
					}
					o := w.LaborLedger[1]
					begun := o != nil && (o.State == LaborStateEnRoute || o.State == LaborStateWorking)
					if begun && got.sent.IsZero() {
						got.sent, got.as = now, o.State
					}
					if !got.sent.IsZero() && !begun {
						break // the job is over, and his night is his own again
					}
					got.bedAgain = got.bedAgain || (asleep && !got.woke.IsZero())
				}
				if got != want {
					t.Errorf("the night went %+v, want %+v", got, want)
				}
			})
		}
	}
}

// wbSetLead changes the setting as the operator's route does.
func wbSetLead(w *World, minutes string) {
	if _, err := ApplySetting(&w.Settings, "labor_booking_wake_lead_minutes", minutes); err != nil {
		panic(err)
	}
}

// TestOwnerIsNotWokenForAHand: the promise is the worker's. The owner opens at 7, wakes at 7.
func TestOwnerIsNotWokenForAHand(t *testing.T) {
	w := wbWorld(7 * 60)
	w.LaborLedger[1] = lbBooking(1, lbAt(17, 7, 0))
	josiah := w.Actors["josiah"]
	josiah.HomeStructureID, josiah.InsideStructureID = "home", "home"
	sleepSweep(t, w, wbBedtime)
	sleepSweep(t, w, lbAt(17, 6, 59))
	if josiah.SleepingUntil == nil {
		t.Error("the owner was woken for a job he only waits for")
	}
	sleepSweep(t, w, lbAt(17, 7, 0))
	if josiah.SleepingUntil != nil {
		t.Error("the owner slept into his own opening")
	}
}

// TestPromisedHandGoesToNoBedBeforeHisJob covers every way into bed with less than the lead
// left: the arrival, the bed sweep and turn_in. The minute before, each of them takes him.
func TestPromisedHandGoesToNoBedBeforeHisJob(t *testing.T) {
	ways := []struct {
		name string
		bed  func(t *testing.T, w *World, now time.Time)
	}{
		{"he comes home", func(_ *testing.T, w *World, now time.Time) {
			a := w.Actors["lewis"]
			handleAutoSleepOnArrival(w, &ActorArrived{ActorID: a.ID, FinalStructureID: a.InsideStructureID, At: now})
		}},
		{"the bed sweep, in the minute of the wake sweep", sleepSweep},
		{"turn_in", func(t *testing.T, w *World, now time.Time) {
			_, err := TurnIn("lewis", "", false, now).Fn(w)
			if asleep := w.Actors["lewis"].SleepingUntil != nil; asleep != (err == nil) {
				t.Errorf("turn_in: asleep %v, error %v", asleep, err)
			}
			if err != nil && !strings.Contains(err.Error(), "you have promised to begin work for Josiah Thorne today at 7 in the morning") {
				t.Errorf("the refusal gives the wrong reason: %v", err)
			}
		}},
	}
	for _, way := range ways {
		for _, who := range []struct {
			name  string
			setup func(w *World)
		}{{"at home", func(*World) {}}, {"lodger", wbLodger}} {
			t.Run(way.name+", "+who.name, func(t *testing.T) {
				for _, c := range []struct {
					now  time.Time
					beds bool
				}{
					{lbAt(17, 6, 29), true},
					{lbAt(17, 6, 30), false},
					{lbAt(17, 6, 45), false},
				} {
					w := wbWorld(7 * 60)
					who.setup(w)
					w.LaborLedger[1] = lbBooking(1, lbAt(17, 7, 0))
					way.bed(t, w, c.now)
					if got := w.Actors["lewis"].SleepingUntil != nil; got != c.beds {
						t.Errorf("at %s: in bed %v, want %v", c.now.Format("15:04"), got, c.beds)
					}
				}
			})
		}
	}
}

// TestThirstyHandGetsATurnBeforeHisJob: what the lead is for. A need held from the night asks
// for a turn as soon as he is up, so he can see to it before the opening.
func TestThirstyHandGetsATurnBeforeHisJob(t *testing.T) {
	w := wbWorld(7 * 60)
	w.Settings.NeedThresholds = NeedThresholds{"thirst": 18, "hunger": 18, "tiredness": 18}
	w.tickAdmission = alwaysAdmit{}
	w.reactorEval.scheduled = true // no timer: the test runs the scans
	w.LaborLedger[1] = lbBooking(1, lbAt(17, 7, 0))
	lewis := w.Actors["lewis"]
	lewis.Needs = map[NeedKey]int{"thirst": NeedMax}
	sleepSweep(t, w, wbBedtime)
	turnsAt := func(now time.Time) int {
		sleepSweep(t, w, now)
		if _, err := EvaluateRedNeedBackstop(now).Fn(w); err != nil {
			t.Fatal(err)
		}
		return len(turnsOf(t, w, "lewis", now))
	}
	if n := turnsAt(lbAt(17, 6, 29)); n != 0 {
		t.Errorf("asleep he got %d turns", n)
	}
	if n := turnsAt(lbAt(17, 6, 30)); n != 1 {
		t.Errorf("up and thirsty he got %d turns, want 1", n)
	}
}

// TestPromisedHandIsNotSentHomeBeforeHisJob: he went out before dawn, to drink. From 6:31 to
// 6:59 the shift-duty scan and the reactor run once a minute, and he gets no turn to be told
// to go home. With nothing promised he gets one a minute (the stale-wake decay, which spaces
// repeats out in the village, is off here). LLM-1415.
func TestPromisedHandIsNotSentHomeBeforeHisJob(t *testing.T) {
	night := func(setup func(w *World)) map[WarrantKind]int {
		w := wbWorld(7 * 60)
		w.Settings.NeedThresholds = NeedThresholds{"thirst": 18, "hunger": 18, "tiredness": 18}
		w.tickAdmission = alwaysAdmit{}
		w.reactorEval.scheduled = true // no timer: the test runs the scans
		w.LaborLedger[1] = lbBooking(1, lbAt(17, 7, 0))
		w.Actors["lewis"].InsideStructureID = ""
		setup(w)
		turns := map[WarrantKind]int{}
		for now := lbAt(17, 6, 31); now.Before(lbAt(17, 7, 0)); now = now.Add(time.Minute) {
			for _, c := range []Command{ShiftTick(now), EvaluateRedNeedBackstop(now)} {
				if _, err := c.Fn(w); err != nil {
					t.Fatal(err)
				}
			}
			for _, warrants := range turnsOf(t, w, "lewis", now) {
				for _, m := range warrants {
					turns[m.Kind()]++
				}
			}
		}
		return turns
	}
	if turns := night(func(*World) {}); len(turns) != 0 {
		t.Errorf("with a job at 7 he got turns %v, want none", turns)
	}
	if turns := night(func(w *World) { delete(w.LaborLedger, 1) }); turns[WarrantKindShiftDuty] != 29 {
		t.Errorf("with nothing promised he got %v, want 29 for shift duty", turns)
	}
	// Without the go-home turns, a red need must still get him one.
	turns := night(func(w *World) { w.Actors["lewis"].Needs = map[NeedKey]int{"thirst": NeedMax} })
	if turns[WarrantKindShiftDuty] != 0 || len(turns) == 0 {
		t.Errorf("parched he got turns %v, want some, and none for shift duty", turns)
	}
}

// TestTiredHandIsWalkedHomeBeforeHisJob: red tiredness still wins over the promise. One scan
// sets him walking home and asks for no turn (LLM-1415).
func TestTiredHandIsWalkedHomeBeforeHisJob(t *testing.T) {
	w := wbWorld(7 * 60)
	w.Settings.NeedThresholds = NeedThresholds{"thirst": 18, "hunger": 18, "tiredness": 18}
	w.LaborLedger[1] = lbBooking(1, lbAt(17, 7, 0))
	// Ground to walk on, and a door to walk to.
	grass := make([]byte, StartMapW*StartMapH)
	for i := range grass {
		grass[i] = TerrainLightGrass
	}
	w.Terrain = &Terrain{Area: StartArea(), Data: grass}
	pin := placeInteriorShop(w, "home")
	lewis := w.Actors["lewis"]
	lewis.InsideStructureID, lewis.Pos = "", TilePos{X: pin.X + 5, Y: pin.Y + 5}
	lewis.Needs = map[NeedKey]int{"tiredness": 20}
	if _, err := ShiftTick(lbAt(17, 6, 31)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if !alreadyEnRouteTo(lewis, "home") {
		t.Errorf("he is not on his way home: %+v", lewis.MoveIntent)
	}
	if len(lewis.Warrants) != 0 {
		t.Errorf("he is asked as well: %+v", lewis.Warrants)
	}
}
