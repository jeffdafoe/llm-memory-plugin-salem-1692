package sim

import (
	"testing"
	"time"
)

// labor_busy_internal_test.go — LLM-1498: work for pay does not begin while its worker is
// at a timed task. The two sides of an offer, every task, and each place the work can be.

var busyNoon = lbAt(17, 12, 0)

const busyHuddle HuddleID = "hud"

// busyHireWorld is lbWorld at noon, the store open, with Josiah and Lewis in conversation.
func busyHireWorld() *World {
	w := lbWorld()
	w.Huddles = map[HuddleID]*Huddle{busyHuddle: {ID: busyHuddle, StructureID: "tavern", StartedAt: busyNoon,
		Members: map[ActorID]struct{}{"josiah": {}, "lewis": {}}}}
	w.Scenes = map[SceneID]*Scene{"sc": {ID: "sc", OriginAt: busyNoon, Bound: NewUnboundedBound(),
		Huddles: map[HuddleID]struct{}{busyHuddle: {}}}}
	w.Structures["tavern"] = &Structure{ID: "tavern", DisplayName: "Tavern"}
	w.Actors["cow"] = &Actor{ID: "cow", DisplayName: "Cow 2"}
	for _, id := range []ActorID{"josiah", "lewis"} {
		w.Actors[id].Kind = KindNPCStateful
		w.Actors[id].CurrentHuddleID = busyHuddle
	}
	RebuildIndicesForTest(w)
	return w
}

// busyOffer has byOwner's side make the offer and returns it with who must answer.
func busyOffer(t *testing.T, w *World, byOwner bool, start LaborStart) (*LaborOffer, ActorID) {
	t.Helper()
	cmd, answers := SolicitWorkStarting("lewis", "Josiah Thorne", 10, nil, 240, start, busyNoon), ActorID("josiah")
	if byOwner {
		cmd, answers = OfferWorkStarting("josiah", "Lewis Walker", 10, nil, 240, start, busyNoon), "lewis"
	}
	if _, err := cmd.Fn(w); err != nil {
		t.Fatalf("offer: %v", err)
	}
	for _, o := range w.LaborLedger {
		return o, answers
	}
	t.Fatal("no offer stands")
	return nil, ""
}

func TestNoWorkBeginsDuringATimedTask(t *testing.T) {
	tasks := []struct {
		act   SourceActivity
		words string
	}{
		{SourceActivity{Kind: SourceActivityService, ObjectID: "tavern", OrderID: 7}, "servicing the equipment at the Tavern"},
		{SourceActivity{Kind: SourceActivityRepair, ObjectID: "tavern"}, "mending at the Tavern"},
		{SourceActivity{Kind: SourceActivityStoke, ObjectID: "tavern"}, "tending the fire at the Tavern"},
		{SourceActivity{Kind: SourceActivityHarvest, ObjectID: "tavern"}, "gathering at the Tavern"},
		{SourceActivity{Kind: SourceActivityBake, ObjectID: "tavern"}, "baking bread at the Tavern"},
		{SourceActivity{Kind: SourceActivityMilk, AnimalID: "cow"}, "milking Cow 2"},
		{SourceActivity{Kind: SourceActivityRefresh, ObjectID: "nowhere"}, "busy"},
	}
	places := []struct {
		name  string
		set   func(w *World)
		after LaborLedgerState // what the same offer becomes once he is free
	}{
		{"at the workplace, both there", func(w *World) {
			w.Actors["josiah"].InsideStructureID, w.Actors["lewis"].InsideStructureID = "store", "store"
		}, LaborStateWorking},
		{"away from the workplace", func(*World) {}, LaborStateEnRoute},
		{"an employer with no workplace", func(w *World) { w.Actors["josiah"].WorkStructureID = "" }, LaborStateWorking},
		{"a player as the employer", func(w *World) {
			w.Actors["josiah"].Kind, w.Actors["josiah"].WorkStructureID = KindPC, ""
		}, LaborStateWorking},
	}
	for _, place := range places {
		for _, task := range tasks {
			for _, byOwner := range []bool{true, false} {
				name := place.name + "/" + task.words + "/the hand asks"
				want := "Lewis Walker is " + task.words + " just now, so nobody is hired yet — ask them again when they are done."
				if byOwner {
					name = place.name + "/" + task.words + "/the owner offers"
					want = "you are " + task.words + " just now, so you have not taken the job — finish that first, and tell them you are free when it is done."
				}
				t.Run(name, func(t *testing.T) {
					w := busyHireWorld()
					place.set(w)
					o, answers := busyOffer(t, w, byOwner, LaborStartNow)
					// He turns to the task after the offer is made and before it is answered.
					act := task.act
					act.StartedAt, act.Until = busyNoon, busyNoon.Add(time.Hour)
					lewis := w.Actors["lewis"]
					lewis.SourceActivity = &act

					at := busyNoon.Add(time.Minute)
					_, err := AcceptWork(answers, o.ID, at).Fn(w)
					if err == nil || err.Error() != want {
						t.Errorf("err = %v\nwant  %s", err, want)
					}
					if o.State != LaborStatePending || o.AcceptedAt != nil || o.ResolvedAt != nil {
						t.Errorf("the offer is %s (accepted %v, resolved %v), want it as it was", o.State, o.AcceptedAt, o.ResolvedAt)
					}
					if lewis.SourceActivity != &act || lewis.MoveIntent != nil || lewis.LaborID != 0 || lewis.State == StateLaboring {
						t.Errorf("Lewis: task %v, walking %v, job %d, %s; want him left at his task", lewis.SourceActivity, lewis.MoveIntent != nil, lewis.LaborID, lewis.State)
					}

					// The very same offer is good once he is done.
					lewis.SourceActivity = nil
					if _, err := AcceptWork(answers, o.ID, at.Add(time.Minute)).Fn(w); err != nil || o.State != place.after {
						t.Errorf("when he is done: %v, offer %s, want %s", err, o.State, place.after)
					}
				})
			}
		}
	}
}

// What a busy worker does not change: a promise for the opening, a refusal, and an offer
// that is over or can come to nothing.
func TestTimedTaskLeavesOtherAnswersAlone(t *testing.T) {
	for _, byOwner := range []bool{true, false} {
		busy := func(start LaborStart) (*World, *LaborOffer, ActorID) {
			w := busyHireWorld()
			o, answers := busyOffer(t, w, byOwner, start)
			w.Actors["lewis"].SourceActivity = &SourceActivity{Kind: SourceActivityService, ObjectID: "tavern", StartedAt: busyNoon, Until: busyNoon.Add(time.Hour)}
			return w, o, answers
		}
		at := busyNoon.Add(time.Minute)
		want := func(what string, w *World, o *LaborOffer, err error, state LaborLedgerState) {
			t.Helper()
			if err != nil || o.State != state {
				t.Errorf("byOwner=%v, %s: %v, offer %s, want %s", byOwner, what, err, o.State, state)
			}
			if w.Actors["lewis"].SourceActivity == nil {
				t.Errorf("byOwner=%v, %s: his task is gone", byOwner, what)
			}
		}

		w, o, answers := busy(LaborStartNextOpening)
		_, err := AcceptWork(answers, o.ID, at).Fn(w)
		want("work for the next opening", w, o, err, LaborStateBooked)

		// The opening passed while the offer stood: that is work for now.
		w, o, answers = busy(LaborStartNextOpening)
		o.StartsAt = at.Add(-time.Second)
		if _, err := AcceptWork(answers, o.ID, at).Fn(w); err == nil || o.State != LaborStatePending || o.StartsAt.IsZero() {
			t.Errorf("byOwner=%v, an opening that has passed: %v, offer %s starts %v, want a refusal and the offer as it was", byOwner, err, o.State, o.StartsAt)
		}

		w, o, answers = busy(LaborStartNow)
		_, err = DeclineWork(answers, o.ID, at).Fn(w)
		want("declined", w, o, err, LaborStateDeclined)

		w, o, answers = busy(LaborStartNow)
		_, err = AcceptWork(answers, o.ID, o.ExpiresAt).Fn(w)
		want("past its time", w, o, err, LaborStateExpired)

		w, o, answers = busy(LaborStartNow)
		w.Actors["lewis"].CurrentHuddleID = ""
		_, err = AcceptWork(answers, o.ID, at).Fn(w)
		want("he left the conversation", w, o, err, LaborStateFailedUnavailable)

		w, o, answers = busy(LaborStartNow)
		w.Actors["josiah"].Coins = 0
		_, err = AcceptWork(answers, o.ID, at).Fn(w)
		want("the purse is empty", w, o, err, LaborStateFailedUnavailable)

		// Over and not yet swept: he is free.
		w, o, answers = busy(LaborStartNow)
		w.Actors["lewis"].SourceActivity.Until = at
		if _, err := AcceptWork(answers, o.ID, at).Fn(w); err != nil || o.State != LaborStateEnRoute {
			t.Errorf("byOwner=%v, a task that is over: %v, offer %s, want en route", byOwner, err, o.State)
		}
	}
}

func TestPendingOfferFreedByTask(t *testing.T) {
	at := busyNoon.Add(time.Minute)
	for _, tc := range []struct {
		name    string
		byOwner bool
		start   LaborStart
		change  func(w *World, o *LaborOffer)
		freed   bool
	}{
		{"he asked for the work", false, LaborStartNow, func(*World, *LaborOffer) {}, true},
		{"the owner asked him", true, LaborStartNow, func(*World, *LaborOffer) {}, false},
		{"work for the next opening", false, LaborStartNextOpening, func(*World, *LaborOffer) {}, false},
		{"he is at another task", false, LaborStartNow, func(w *World, _ *LaborOffer) {
			w.Actors["lewis"].SourceActivity = &SourceActivity{Kind: SourceActivityRefresh, Until: at.Add(time.Second)}
		}, false},
		{"he has left", false, LaborStartNow, func(w *World, _ *LaborOffer) { w.Actors["lewis"].CurrentHuddleID = "" }, false},
		{"the owner has left", false, LaborStartNow, func(w *World, _ *LaborOffer) { w.Actors["josiah"].CurrentHuddleID = "" }, false},
		{"the offer has run out", false, LaborStartNow, func(_ *World, o *LaborOffer) { o.ExpiresAt = at }, false},
		{"it was declined", false, LaborStartNow, func(_ *World, o *LaborOffer) { o.State = LaborStateDeclined }, false},
	} {
		w := busyHireWorld()
		o, _ := busyOffer(t, w, tc.byOwner, tc.start)
		tc.change(w, o)
		if got := PendingOfferFreedByTask(w, "lewis", at) == o; got != tc.freed {
			t.Errorf("%s: freed = %v, want %v", tc.name, got, tc.freed)
		}
	}
}

// The other direction: which hires keep a hand from a task that lasts until `by`.
func TestHireDueBefore(t *testing.T) {
	by := lbAt(17, 19, 0)
	for _, tc := range []struct {
		name  string
		offer LaborOffer
		due   bool
	}{
		{"sent to the job", LaborOffer{State: LaborStateEnRoute}, true},
		{"booked for this afternoon", LaborOffer{State: LaborStateBooked, StartsAt: lbAt(17, 15, 0)}, true},
		{"booked for tomorrow", LaborOffer{State: LaborStateBooked, StartsAt: lbAt(18, 9, 0)}, false},
		{"not answered yet", LaborOffer{State: LaborStatePending}, false},
		{"at the work", LaborOffer{State: LaborStateWorking}, false},
		{"done", LaborOffer{State: LaborStateCompleted}, false},
	} {
		tc.offer.ID, tc.offer.WorkerID, tc.offer.EmployerID = 1, "lewis", "josiah"
		ledger := map[LaborID]*LaborOffer{1: &tc.offer}
		if got := HireDueBefore(ledger, "lewis", by) != nil; got != tc.due {
			t.Errorf("%s: due = %v, want %v", tc.name, got, tc.due)
		}
		if HireDueBefore(ledger, "josiah", by) != nil {
			t.Errorf("%s: it counts for the employer", tc.name)
		}
	}
}
