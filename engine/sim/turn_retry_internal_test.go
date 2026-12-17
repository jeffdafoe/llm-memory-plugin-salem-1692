package sim

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// turn_retry_internal_test.go — LLM-1369. The clock is the test's own, and a turn is
// completed by hand, as the worker does it. The same through the real worker and
// harness is in handlers/turn_retry_test.go.

type retryTest struct {
	t     *testing.T
	w     *World
	now   time.Time
	calls map[ActorID]int
	seen  map[ActorID][]WarrantMeta // the batch of the last turn
}

func newRetryTest(t *testing.T, people ...*Actor) *retryTest {
	t.Helper()
	r := &retryTest{t: t, w: courtVillage(people...), now: courtNow, calls: map[ActorID]int{}, seen: map[ActorID][]WarrantMeta{}}
	r.w.Settings.ReactorJitterMin, r.w.Settings.ReactorJitterMax = time.Second, 2*time.Second
	r.w.subscribers = []EventSubscriber{SubscriberFunc(func(_ *World, e Event) {
		if due, ok := e.(*ReactorTickDue); ok {
			r.calls[due.ActorID]++
			r.seen[due.ActorID] = due.Warrants
		}
	})}
	return r
}

func (r *retryTest) run(c Command) any {
	r.t.Helper()
	res, err := c.Fn(r.w)
	if err != nil {
		r.t.Fatal(err)
	}
	return res
}

// pass moves the clock on by seconds. Every turn that starts ends at once, with the
// result that end makes of its batch.
func (r *retryTest) pass(long time.Duration, end func([]WarrantMeta) TickResult) (last CompleteReactorTickResult) {
	r.t.Helper()
	for until := r.now.Add(long); r.now.Before(until); {
		r.now = r.now.Add(time.Second)
		r.run(EvaluateReactors(r.now))
		for id, a := range r.w.Actors {
			if a.TickInFlight {
				last = r.run(CompleteReactorTick(id, a.TickAttemptID, end(r.seen[id]), r.now)).(CompleteReactorTickResult)
			}
		}
	}
	return last
}

func failedCall(batch []WarrantMeta) TickResult {
	return TickResult{TerminalStatus: TickStatusFailedBeforeRender, LLMErrorClass: "transport", FailedBatch: batch, FailureMayPass: true}
}

func refusedCall(batch []WarrantMeta) TickResult {
	return TickResult{TerminalStatus: TickStatusFailedBeforeRender, LLMErrorClass: "budget_exceeded", FailedBatch: batch}
}

// answeredCall is a turn that worked. It showed the first notice, if there is one.
func answeredCall([]WarrantMeta) TickResult {
	return TickResult{TerminalStatus: TickStatusSuccess, ModelAnswered: true, ShownNotices: []NoticeID{1}}
}

func (r *retryTest) line(to *Actor, id SpeechID) {
	r.t.Helper()
	if !tryStampWarrant(r.w, to, WarrantMeta{TriggerActorID: "anne", Reason: NPCSpeechWarrantReason{SpeechID: id, Speaker: "anne", Excerpt: "Good day."}}, r.now) {
		r.t.Fatal("the line was not stamped")
	}
}

func kindsOf(list []WarrantMeta) []WarrantKind {
	var out []WarrantKind
	for _, m := range list {
		out = append(out, m.Kind())
	}
	return out
}

func TestTurnRetryWhatComesBack(t *testing.T) {
	line := NPCSpeechWarrantReason{SpeechID: 7, Speaker: "anne"}
	for _, tc := range []struct {
		name   string
		batch  []WarrantMeta
		notice bool
		fail   func([]WarrantMeta) TickResult
		back   []WarrantKind
		lost   []WarrantKind
	}{
		{name: "a villager's line", batch: []WarrantMeta{{Reason: line}}, fail: failedCall, back: []WarrantKind{WarrantKindNPCSpoke}},
		{name: "a player's line", batch: []WarrantMeta{{Reason: PCSpeechWarrantReason{SpeechID: 7}}}, fail: failedCall, back: []WarrantKind{WarrantKindPCSpoke}},
		{name: "a nudge", batch: []WarrantMeta{{Force: true, Reason: AdminDirectiveWarrantReason{Message: "go"}}}, fail: failedCall, back: []WarrantKind{WarrantKindImpulse}},
		{name: "an offer", batch: []WarrantMeta{{Reason: PayOfferWarrantReason{LedgerID: 3}}}, fail: failedCall, back: []WarrantKind{WarrantKindPayOffer}},
		{name: "a need", batch: []WarrantMeta{{Reason: NeedThresholdWarrantReason{Need: "hunger"}}}, fail: failedCall},
		{name: "a line and a need", batch: []WarrantMeta{{Reason: NeedThresholdWarrantReason{Need: "hunger"}}, {Reason: line}}, fail: failedCall, back: []WarrantKind{WarrantKindNPCSpoke}},
		{name: "a notice", batch: []WarrantMeta{{Reason: ChangeNoticeWarrantReason{}}}, notice: true, fail: failedCall, back: []WarrantKind{WarrantKindChangeNotice}},
		{name: "a line, no budget", batch: []WarrantMeta{{Reason: line}}, fail: refusedCall, lost: []WarrantKind{WarrantKindNPCSpoke}},
		{name: "a notice, no budget", batch: []WarrantMeta{{Reason: ChangeNoticeWarrantReason{}}}, notice: true, fail: refusedCall},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := courtVillager("josiah", "store")
			r := newRetryTest(t, a)
			if tc.notice {
				a.Notices = []ChangeNotice{{ID: 1, OccurredAt: r.now, Data: LodgingEndedChange{InnName: "the Inn"}}}
			}
			for _, m := range tc.batch {
				tryStampWarrant(r.w, a, m, r.now)
			}
			res := r.pass(3*time.Second, tc.fail)
			if got := kindsOf(a.Warrants); !slices.Equal(got, tc.back) {
				t.Errorf("came back: %v, want %v", got, tc.back)
			}
			if got := kindsOf(res.Lost); !slices.Equal(got, tc.lost) {
				t.Errorf("lost: %v, want %v", got, tc.lost)
			}
			if tc.notice && len(a.Notices) != 1 {
				t.Error("the notice is gone from the inbox")
			}
			r.pass(20*time.Second, answeredCall)
			if r.calls[a.ID] != 1 {
				t.Fatalf("%d calls within 20 s, want 1", r.calls[a.ID])
			}
			r.pass(20*time.Second, answeredCall)
			want := 1
			if tc.back != nil {
				want = 2
			}
			if r.calls[a.ID] != want {
				t.Errorf("%d calls after the wait, want %d", r.calls[a.ID], want)
			}
		})
	}
}

func TestTurnRetryIsOneUntilACallWorks(t *testing.T) {
	a := courtVillager("josiah", "store")
	r := newRetryTest(t, a)
	step := func(id SpeechID, end func([]WarrantMeta) TickResult, want int, why string) {
		t.Helper()
		r.line(a, id)
		before := r.calls[a.ID]
		r.pass(3*time.Minute, end)
		if got := r.calls[a.ID] - before; got != want {
			t.Fatalf("%s: %d calls, want %d", why, got, want)
		}
	}
	step(1, failedCall, 2, "the first line has a retry")
	step(2, failedCall, 1, "a new line has none while the model is down")
	step(3, refusedCall, 1, "nor has one that fails in another way")
	step(4, answeredCall, 1, "the model is back")
	step(5, failedCall, 2, "a later failure has its retry again")
}

func TestTurnRetryWait(t *testing.T) {
	t.Run("a new line does not cut it short", func(t *testing.T) {
		a := courtVillager("josiah", "store")
		r := newRetryTest(t, a)
		r.line(a, 1)
		r.pass(3*time.Second, failedCall)
		r.line(a, 2)
		r.pass(20*time.Second, answeredCall)
		if r.calls[a.ID] != 1 {
			t.Fatalf("%d calls before the wait is over, want 1", r.calls[a.ID])
		}
		r.pass(20*time.Second, answeredCall)
		if got := kindsOf(r.seen[a.ID]); r.calls[a.ID] != 2 || len(got) != 2 {
			t.Errorf("%d calls, the last with %v; want one retry with both lines", r.calls[a.ID], got)
		}
	})
	t.Run("a nudge does", func(t *testing.T) {
		a := courtVillager("josiah", "store")
		r := newRetryTest(t, a)
		r.line(a, 1)
		r.pass(3*time.Second, failedCall)
		r.run(NudgeActor(a.ID, AdminDirectiveWarrantReason{Message: "go"}, r.now))
		r.pass(3*time.Second, answeredCall)
		if got := kindsOf(r.seen[a.ID]); r.calls[a.ID] != 2 || len(got) != 2 {
			t.Errorf("%d calls, the last with %v; want the nudge at once, with the line", r.calls[a.ID], got)
		}
	})
	t.Run("a line that came during the call waits with it", func(t *testing.T) {
		a := courtVillager("josiah", "store")
		r := newRetryTest(t, a)
		r.line(a, 1)
		r.pass(3*time.Second, func(batch []WarrantMeta) TickResult {
			r.line(a, 2)
			return failedCall(batch)
		})
		r.pass(20*time.Second, answeredCall)
		if r.calls[a.ID] != 1 || len(a.Warrants) != 2 {
			t.Errorf("%d calls and %v waiting, want 1 call and both lines", r.calls[a.ID], kindsOf(a.Warrants))
		}
	})
}

// The model is down for an hour. Everybody is awake and has a notice waiting, somebody
// speaks to each of them every four minutes, and an operator nudges each every ten.
func TestTurnRetryHourWithoutTheModel(t *testing.T) {
	var people []*Actor
	for i := range 16 {
		people = append(people, courtVillager(ActorID(fmt.Sprintf("villager%02d", i)), "store"))
	}
	r := newRetryTest(t, people...)
	wakes := map[ActorID]int{}
	for _, a := range people {
		RecordChangeNotice(r.w, a, LodgingEndedChange{InnName: "the Inn"}, r.now)
		wakes[a.ID]++
	}
	r.pass(2*time.Minute, failedCall)
	for minute := 2; minute < 60; minute++ {
		for i, a := range people {
			if minute%4 == 0 {
				r.line(a, SpeechID(minute*100+i))
				wakes[a.ID]++
			}
			if minute%10 == 1 {
				r.run(NudgeActor(a.ID, AdminDirectiveWarrantReason{Message: "go"}, r.now))
				wakes[a.ID]++
			}
		}
		r.pass(time.Minute, failedCall)
	}
	for _, a := range people {
		if extra := r.calls[a.ID] - wakes[a.ID]; extra != 1 {
			t.Errorf("%s: %d calls for %d wakes, want one more than wakes", a.ID, r.calls[a.ID], wakes[a.ID])
		}
	}
	for _, a := range people {
		if len(a.Notices) != 1 {
			t.Fatalf("%s lost the notice", a.ID)
		}
	}
	// The model is back: the first turn shows the notice.
	before := r.calls[people[0].ID]
	r.line(people[0], 9999)
	r.pass(time.Minute, func(batch []WarrantMeta) TickResult {
		res := answeredCall(batch)
		res.ShownNotices = []NoticeID{people[0].Notices[0].ID}
		return res
	})
	if len(people[0].Notices) != 0 || r.calls[people[0].ID] != before+1 {
		t.Errorf("%d notices and %d calls after the model is back, want 0 and 1", len(people[0].Notices), r.calls[people[0].ID]-before)
	}
}

func TestTurnRetryOfTheCallToCourt(t *testing.T) {
	a := courtVillager("josiah", "store")
	r := newRetryTest(t, a)
	mustCall(t, r.w)
	invited := func() bool { return hasCourtCallWarrant(r.seen[a.ID]) }
	tend := func(long time.Duration, end func([]WarrantMeta) TickResult) {
		for until := r.now.Add(long); r.now.Before(until); {
			r.pass(2*time.Second, end)
			tendCourtCall(r.w, r.now)
		}
	}
	tend(4*time.Second, failedCall)
	if r.calls[a.ID] != 1 || !invited() {
		t.Fatalf("%d calls, invited %v", r.calls[a.ID], invited())
	}
	r.seen[a.ID] = nil
	tend(40*time.Second, failedCall)
	if r.calls[a.ID] != 2 || !invited() {
		t.Fatalf("%d calls, invited %v; want the invitation once more", r.calls[a.ID], invited())
	}
	tend(5*time.Minute, failedCall)
	if r.calls[a.ID] != 2 {
		t.Errorf("%d calls, want no third", r.calls[a.ID])
	}
}

// What the court's own clock decides while a call is out.
func TestTurnRetryWhenTheCourtMovesOn(t *testing.T) {
	out := func(t *testing.T, summoned ...ActorID) (*retryTest, *Actor) { // a turn with the call is running
		t.Helper()
		a := courtVillager("josiah", "store")
		r := newRetryTest(t, a)
		mustCall(t, r.w, summoned...)
		return r, a
	}
	t.Run("a repeated summons is left to the court", func(t *testing.T) {
		r, a := out(t, "josiah")
		r.pass(3*time.Second, answeredCall)
		for range 4 * 30 { // past courtSummonsRepeat
			r.now = r.now.Add(3 * time.Second)
			tendCourtCall(r.w, r.now)
		}
		if !hasCourtCallWarrant(a.Warrants) {
			t.Fatal("the summons is not repeated")
		}
		r.pass(3*time.Second, failedCall)
		if a.WarrantedSince != nil || a.turnRetryUsed {
			t.Errorf("waiting: %v, retry used: %v; want neither", kindsOf(a.Warrants), a.turnRetryUsed)
		}
	})
	t.Run("the court is over", func(t *testing.T) {
		r, a := out(t)
		r.pass(3*time.Second, func(batch []WarrantMeta) TickResult {
			if r.w.courtCall != nil { // the constable has a turn too
				r.run(EndCourtCall(r.now))
			}
			return failedCall(batch)
		})
		if a.WarrantedSince != nil {
			t.Errorf("%v came back", kindsOf(a.Warrants))
		}
	})
	t.Run("a retry that never starts is not counted", func(t *testing.T) {
		r, a := out(t)
		r.pass(3*time.Second, failedCall)
		if !hasCourtCallWarrant(a.Warrants) {
			t.Fatal("the invitation did not come back")
		}
		r.run(EndCourtCall(r.now)) // withdraws it
		before := r.calls[a.ID]
		r.line(a, 1)
		r.pass(time.Minute, failedCall)
		if got := r.calls[a.ID] - before; got != 2 {
			t.Errorf("%d calls for the line, want it and its retry", got)
		}
	})
}

// The court gives its question again at once, and the line goes along with it.
func TestTurnRetryBesideACourtQuestion(t *testing.T) {
	c := newCourtTest(t)
	a := c.w.Actors["gideon"]
	c.callOn(a.DisplayName)
	tryStampWarrant(c.w, a, WarrantMeta{TriggerActorID: "john", Reason: NPCSpeechWarrantReason{SpeechID: 900, Speaker: "john"}}, c.now)
	batch := a.Warrants
	if !c.begin(a.ID) || len(batch) != 2 {
		t.Fatalf("no turn with both: %v", kindsOf(batch))
	}
	c.prompt(a.ID)
	mustCourt(t, c.w, CompleteReactorTick(a.ID, a.TickAttemptID, failedCall(batch), c.now))
	if got := kindsOf(a.Warrants); !slices.Equal(got, []WarrantKind{WarrantKindNPCSpoke, WarrantKindCourtQuestion}) {
		t.Fatalf("waiting: %v, want the line once and the question once", got)
	}
	if wait := a.WarrantDueAt.Sub(c.now); wait > time.Second {
		t.Errorf("the court waits %v for the question", wait)
	}
}

// The two limits together: the nudge keeps him up for the retry, and when that fails he
// goes back to bed instead of staying up for the rest of the ten minutes.
func TestTurnRetryOfASleepersNudge(t *testing.T) {
	a := courtVillager("josiah", "home")
	r := newRetryTest(t, a)
	r.now = time.Date(2026, 12, 17, 3, 0, 0, 0, time.UTC)
	r.run(AutoBedAtHomeNPCs(r.now))
	if !actorAsleepAt(a, r.now) {
		t.Fatal("the sweep did not bed him")
	}
	r.run(NudgeActor(a.ID, AdminDirectiveWarrantReason{Message: "go"}, r.now))
	r.pass(5*time.Second, failedCall)
	r.run(AutoBedAtHomeNPCs(r.now))
	if actorAsleepAt(a, r.now) {
		t.Fatal("he went to bed before the retry")
	}
	r.pass(40*time.Second, failedCall)
	if r.calls[a.ID] != 2 {
		t.Fatalf("%d calls, want 2", r.calls[a.ID])
	}
	r.run(AutoBedAtHomeNPCs(r.now))
	if !actorAsleepAt(a, r.now) {
		t.Error("he stays up for a nudge that is lost")
	}
}

func TestTurnRetryStartsAgainAfterARestart(t *testing.T) {
	a := &Actor{turnRetryUsed: true, turnRetryAt: courtNow}
	resetReactorStateOnLoad(a)
	if a.turnRetryUsed || !a.turnRetryAt.IsZero() {
		t.Error("the limit survived a restart")
	}
}
