package sim_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// change_notice_test.go — LLM-1012. The notice inbox: a change recorded outside
// the actor's turn survives sleep and the warrant eviction, renders on the next
// turn, and is cleared only by a turn that showed it and answered. The worker
// path end to end (the real harness forwarding ShownNotices) is
// handlers/harness_change_notice_test.go.

// maxWarrantAge is pinned on the test world so eviction times derive from it.
const maxWarrantAge = 90 * time.Second

// noticeWorld is buildPR3aWorld with MaxWarrantAge pinned.
func noticeWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	w, cancel, _ := buildPR3aWorld(t)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Settings.MaxWarrantAge = maxWarrantAge
		return nil, nil
	}}); err != nil {
		cancel()
		t.Fatalf("pin MaxWarrantAge: %v", err)
	}
	return w, cancel
}

// stayEnded is a payload for the tests; any kind behaves the same in the inbox.
func stayEnded(inn string) sim.LodgingEndedChange {
	return sim.LodgingEndedChange{InnName: inn, RoomID: 7, ExpiresAt: time.Date(2026, 11, 30, 11, 0, 0, 0, time.UTC)}
}

// recordNotice records data on the actor and returns the new notice's id, or 0
// when RecordChangeNotice refused it.
func recordNotice(t *testing.T, w *sim.World, id sim.ActorID, data sim.NoticeData, at time.Time) sim.NoticeID {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors[id]
		if !sim.RecordChangeNotice(world, a, data, at) {
			return sim.NoticeID(0), nil
		}
		return a.Notices[len(a.Notices)-1].ID, nil
	}})
	if err != nil {
		t.Fatalf("RecordChangeNotice: %v", err)
	}
	return res.(sim.NoticeID)
}

func putToBed(t *testing.T, w *sim.World, id sim.ActorID, until time.Time) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors[id]
		a.State = sim.StateSleeping
		u := until
		a.SleepingUntil = &u
		return nil, nil
	}}); err != nil {
		t.Fatalf("put to bed: %v", err)
	}
}

func countNoticeWarrants(a *sim.Actor) int {
	n := 0
	for _, m := range a.Warrants {
		if m.Kind() == sim.WarrantKindChangeNotice {
			n++
		}
	}
	return n
}

// renderFor builds and renders the actor's prompt off the published snapshot,
// the way the tick worker does.
func renderFor(t *testing.T, w *sim.World, id sim.ActorID, warrants []sim.WarrantMeta) perception.RenderedPrompt {
	t.Helper()
	p := perception.Build(w.Published(), id, warrants)
	return perception.Render(p, perception.DefaultRenderConfig())
}

// emitTick runs the evaluator at `at` and returns the attempt id and batch of
// the ReactorTickDue it emitted for the actor, captured off the event itself.
// Fails when the evaluator emitted no tick for the actor.
func emitTick(t *testing.T, w *sim.World, id sim.ActorID, at time.Time) (sim.TickAttemptID, []sim.WarrantMeta) {
	t.Helper()
	var got *sim.ReactorTickDue
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if due, ok := evt.(*sim.ReactorTickDue); ok && due.ActorID == id && got == nil {
				got = due
			}
		}))
		_, err := sim.EvaluateReactors(at).Fn(world)
		return nil, err
	}}); err != nil {
		t.Fatalf("EvaluateReactors: %v", err)
	}
	if got == nil {
		t.Fatalf("no tick emitted for %s at %v", id, at)
	}
	return got.AttemptID, got.Warrants
}

func complete(t *testing.T, w *sim.World, attempt sim.TickAttemptID, result sim.TickResult, at time.Time) sim.CompleteReactorTickResult {
	t.Helper()
	res, err := w.Send(sim.CompleteReactorTick("alice", attempt, result, at))
	if err != nil {
		t.Fatalf("CompleteReactorTick: %v", err)
	}
	return res.(sim.CompleteReactorTickResult)
}

// TestNotice_AsleepSurvivesEvictionAndRendersOnWakingTurn is the first Done
// when test: a notice recorded while the actor sleeps outlives the MaxWarrantAge
// eviction, the wake asks for a turn, and that turn shows it under "## While
// you slept" and clears it.
func TestNotice_AsleepSurvivesEvictionAndRendersOnWakingTurn(t *testing.T) {
	w, cancel := noticeWorld(t)
	defer cancel()
	now := time.Now().UTC()
	wakeAt := now.Add(8 * time.Hour)
	putToBed(t, w, "alice", wakeAt)

	noticeID := recordNotice(t, w, "alice", stayEnded("the Tavern"), now)
	if noticeID == 0 {
		t.Fatal("RecordChangeNotice refused an NPC")
	}
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if len(a.Notices) != 1 || !a.Notices[0].Asleep {
			t.Fatalf("notices = %+v, want one recorded asleep", a.Notices)
		}
		if countNoticeWarrants(a) != 0 {
			t.Error("a sleeper got a change_notice warrant; the wake should ask, not the record")
		}
	})

	// Another stimulus arrives while she sleeps and ages past MaxWarrantAge:
	// the evaluator evicts the whole cycle. The notice must survive it.
	seedDueWarrant(t, w, "alice", []sim.WarrantMeta{{Reason: sim.BasicWarrantReason{K: sim.WarrantKindArrived}}}, now)
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if a.WarrantedSince == nil {
			t.Fatal("no open cycle before the eviction scan")
		}
	})
	if _, err := w.Send(sim.EvaluateReactors(now.Add(maxWarrantAge + time.Second))); err != nil {
		t.Fatalf("EvaluateReactors: %v", err)
	}
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if a.WarrantedSince != nil || a.TickInFlight {
			t.Fatal("the shelved cycle was not evicted (or a sleeper ticked); the test does not reach the eviction")
		}
		if len(a.Notices) != 1 {
			t.Fatalf("the warrant eviction took the notice: %+v", a.Notices)
		}
	})

	// Morning: the sleep sweep wakes her, and the wake asks for a turn.
	morning := wakeAt.Add(time.Second)
	if _, err := w.Send(sim.WakeExpiredNPCSleepers(morning)); err != nil {
		t.Fatalf("WakeExpiredNPCSleepers: %v", err)
	}
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if countNoticeWarrants(a) != 1 {
			t.Fatalf("the wake stamped %d change_notice warrants, want 1", countNoticeWarrants(a))
		}
	})

	attempt, batch := emitTick(t, w, "alice", morning.Add(time.Minute))
	if len(batch) != 1 || batch[0].Kind() != sim.WarrantKindChangeNotice {
		t.Fatalf("the waking turn's batch = %v, want the change_notice warrant", batch)
	}
	rendered := renderFor(t, w, "alice", batch)
	if !strings.Contains(rendered.Text, "## While you slept\nYour stay at the Tavern ended at checkout, and the room there is no longer yours.") {
		t.Fatalf("waking turn does not show the notice under the asleep heading:\n%s", rendered.Text)
	}
	if strings.Contains(rendered.Text, "routine check-in") {
		t.Errorf("a turn the notices carry must not call itself a routine check-in:\n%s", rendered.Text)
	}
	if len(rendered.ShownNotices) != 1 || rendered.ShownNotices[0] != noticeID {
		t.Fatalf("ShownNotices = %v, want [%d]", rendered.ShownNotices, noticeID)
	}

	complete(t, w, attempt, sim.TickResult{TerminalStatus: sim.TickStatusSuccess, ShownNotices: rendered.ShownNotices},
		morning.Add(time.Minute+5*time.Second))
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if len(a.Notices) != 0 {
			t.Errorf("the answering turn did not clear the shown notice: %+v", a.Notices)
		}
		if countNoticeWarrants(a) != 0 {
			t.Error("a change_notice warrant is still waiting with nothing pending")
		}
	})
}

// TestNotice_MidTurnArrivalNotAcknowledged is the second Done when test: a
// notice recorded while a turn is in flight (after its snapshot) is not in that
// turn's ShownNotices, so the turn's completion leaves it — and its warrant —
// for the next turn.
func TestNotice_MidTurnArrivalNotAcknowledged(t *testing.T) {
	w, cancel := noticeWorld(t)
	defer cancel()
	now := time.Now().UTC()

	first := recordNotice(t, w, "alice", stayEnded("the Tavern"), now)
	attempt, batch := emitTick(t, w, "alice", now.Add(time.Second))
	rendered := renderFor(t, w, "alice", batch)
	if len(rendered.ShownNotices) != 1 || rendered.ShownNotices[0] != first {
		t.Fatalf("the turn showed %v, want [%d]", rendered.ShownNotices, first)
	}

	// The second change lands mid-turn, after the snapshot was read.
	late := recordNotice(t, w, "alice", stayEnded("the Mill House"), now.Add(2*time.Second))
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if countNoticeWarrants(a) != 1 {
			t.Fatalf("a mid-turn notice stamped %d change_notice warrants, want 1 (the follow-up turn)", countNoticeWarrants(a))
		}
	})

	complete(t, w, attempt, sim.TickResult{TerminalStatus: sim.TickStatusSuccess, ShownNotices: rendered.ShownNotices}, now.Add(3*time.Second))
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if len(a.Notices) != 1 || a.Notices[0].ID != late {
			t.Fatalf("after the turn: notices %+v, want only the mid-turn one (%d)", a.Notices, late)
		}
		if countNoticeWarrants(a) != 1 {
			t.Error("the follow-up change_notice warrant did not survive the completion")
		}
	})
}

// TestNotice_ShownNoticeDischargesMidTurnWarrant: a notice recorded after the
// emit but before the snapshot stamps a follow-up warrant AND renders in the
// in-flight turn. When that turn answers, nothing is pending, so the follow-up
// warrant goes too rather than costing a second turn with nothing to say.
func TestNotice_ShownNoticeDischargesMidTurnWarrant(t *testing.T) {
	w, cancel := noticeWorld(t)
	defer cancel()
	now := time.Now().UTC()

	seedDueWarrant(t, w, "alice", []sim.WarrantMeta{{Reason: sim.BasicWarrantReason{K: sim.WarrantKindArrived}}}, now)
	attempt, batch := emitTick(t, w, "alice", now)
	noticeID := recordNotice(t, w, "alice", stayEnded("the Tavern"), now.Add(time.Second))
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if countNoticeWarrants(a) != 1 {
			t.Fatalf("the mid-turn record stamped %d change_notice warrants, want 1", countNoticeWarrants(a))
		}
	})
	rendered := renderFor(t, w, "alice", batch)
	if len(rendered.ShownNotices) != 1 || rendered.ShownNotices[0] != noticeID {
		t.Fatalf("ShownNotices = %v, want [%d]", rendered.ShownNotices, noticeID)
	}
	complete(t, w, attempt, sim.TickResult{TerminalStatus: sim.TickStatusDone, ShownNotices: rendered.ShownNotices}, now.Add(2*time.Second))
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if len(a.Notices) != 0 || a.WarrantedSince != nil || len(a.Warrants) != 0 {
			t.Errorf("after an answering turn that showed everything: notices=%d warrants=%d since=%v",
				len(a.Notices), len(a.Warrants), a.WarrantedSince)
		}
	})
}

// TestNotice_FailedTurnAcknowledgesNothing is the third Done when test, over
// every status that is not an answer. Each completion is handed the ids the
// prompt really showed (adversarially, for the statuses that never render), the
// notice stays, and a change_notice warrant waits for the next turn — the
// failed-after-render turn consumed the one that woke it.
func TestNotice_FailedTurnAcknowledgesNothing(t *testing.T) {
	statuses := []sim.TickTerminalStatus{
		sim.TickStatusFailedAfterRender,
		sim.TickStatusFailedBeforeRender,
		sim.TickStatusShutdown,
		sim.TickStatusStale,
		sim.TickStatusSkipped,
		sim.TickStatusUnknown,
	}
	for _, status := range statuses {
		t.Run(fmt.Sprintf("status_%d", status), func(t *testing.T) {
			w, cancel := noticeWorld(t)
			defer cancel()
			now := time.Now().UTC()
			noticeID := recordNotice(t, w, "alice", stayEnded("the Tavern"), now)
			attempt, batch := emitTick(t, w, "alice", now.Add(time.Second))
			rendered := renderFor(t, w, "alice", batch)
			if len(rendered.ShownNotices) != 1 || rendered.ShownNotices[0] != noticeID {
				t.Fatalf("ShownNotices = %v, want [%d]: nothing to withhold", rendered.ShownNotices, noticeID)
			}
			result := sim.TickResult{TerminalStatus: status, ShownNotices: rendered.ShownNotices}
			if status == sim.TickStatusFailedBeforeRender || status == sim.TickStatusShutdown {
				result.UnaddressedWarrants = batch
			}
			complete(t, w, attempt, result, now.Add(2*time.Second))
			inspectActor(t, w, "alice", func(a *sim.Actor) {
				if len(a.Notices) != 1 {
					t.Errorf("status %d cleared the notice", status)
				}
				if countNoticeWarrants(a) != 1 {
					t.Errorf("status %d left %d change_notice warrants waiting, want 1", status, countNoticeWarrants(a))
				}
			})
		})
	}

	t.Run("superseded attempt", func(t *testing.T) {
		w, cancel := noticeWorld(t)
		defer cancel()
		now := time.Now().UTC()
		noticeID := recordNotice(t, w, "alice", stayEnded("the Tavern"), now)
		attempt, batch := emitTick(t, w, "alice", now.Add(time.Second))
		rendered := renderFor(t, w, "alice", batch)
		if len(rendered.ShownNotices) != 1 || rendered.ShownNotices[0] != noticeID {
			t.Fatalf("ShownNotices = %v, want [%d]", rendered.ShownNotices, noticeID)
		}
		res := complete(t, w, "an-older-attempt", sim.TickResult{TerminalStatus: sim.TickStatusSuccess, ShownNotices: rendered.ShownNotices}, now.Add(2*time.Second))
		if !res.Stale {
			t.Fatal("a mismatched attempt was not reported stale")
		}
		inspectActor(t, w, "alice", func(a *sim.Actor) {
			if len(a.Notices) != 1 {
				t.Error("a stale completion cleared the notice")
			}
			if !a.TickInFlight || a.TickAttemptID != attempt {
				t.Errorf("a stale completion disturbed the live attempt: inFlight=%v attempt=%q, want %q", a.TickInFlight, a.TickAttemptID, attempt)
			}
		})
	})
}

// TestNotice_CarriedWarrantDroppedWhenLastNoticeExpired: a failed-before-render
// turn carries its batch forward, change_notice included. If the last notice
// aged out meanwhile, that warrant must not survive to cost a turn; the other
// carried warrants must.
func TestNotice_CarriedWarrantDroppedWhenLastNoticeExpired(t *testing.T) {
	w, cancel := noticeWorld(t)
	defer cancel()
	now := time.Now().UTC()
	recordNotice(t, w, "alice", stayEnded("the Tavern"), now)
	seedDueWarrant(t, w, "alice", []sim.WarrantMeta{
		{Reason: sim.ChangeNoticeWarrantReason{}},
		{Reason: sim.BasicWarrantReason{K: sim.WarrantKindArrived}},
	}, now.Add(time.Second))
	attempt, batch := emitTick(t, w, "alice", now.Add(time.Second))
	later := now.Add(sim.NoticeRetention + time.Minute)
	complete(t, w, attempt, sim.TickResult{TerminalStatus: sim.TickStatusFailedBeforeRender, UnaddressedWarrants: batch}, later)
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if len(a.Notices) != 0 {
			t.Fatalf("the expired notice is still pending: %+v", a.Notices)
		}
		if countNoticeWarrants(a) != 0 {
			t.Error("the carried change_notice warrant survived an empty inbox")
		}
		if len(a.Warrants) != 1 || a.Warrants[0].Kind() != sim.WarrantKindArrived {
			t.Errorf("carried warrants = %v, want the arrival only", a.Warrants)
		}
	})
}

// TestNotice_SizeBoundAndOverflowMarker is the fourth Done when test: past
// MaxNoticesPerActor the oldest notices drop into the overflow marker, the
// marker renders first and is counted, a turn that showed an older marker
// cannot clear a newer one, and a turn that showed the current one clears it.
func TestNotice_SizeBoundAndOverflowMarker(t *testing.T) {
	w, cancel := noticeWorld(t)
	defer cancel()
	now := time.Now().UTC()
	putToBed(t, w, "alice", now.Add(8*time.Hour)) // no turns while the inbox fills

	total := sim.MaxNoticesPerActor + 3
	for i := 0; i < total; i++ {
		recordNotice(t, w, "alice", stayEnded(fmt.Sprintf("Inn %d", i)), now.Add(time.Duration(i)*time.Second))
	}
	var firstOverflow sim.NoticeID
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if len(a.Notices) != sim.MaxNoticesPerActor {
			t.Fatalf("inbox holds %d, want the bound %d", len(a.Notices), sim.MaxNoticesPerActor)
		}
		if !a.Notices[0].OccurredAt.Equal(now.Add(3 * time.Second)) {
			t.Errorf("oldest kept notice occurred at %v, want the 4th (the 3 oldest dropped)", a.Notices[0].OccurredAt)
		}
		if a.NoticeOverflow.Dropped != 3 || a.NoticeOverflow.ID == 0 {
			t.Fatalf("overflow = %+v, want 3 dropped with an id", a.NoticeOverflow)
		}
		firstOverflow = a.NoticeOverflow.ID
	})
	res, _ := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { return world.NoticesDropped(), nil }})
	if res.(uint64) != 3 {
		t.Errorf("NoticesDropped = %d, want 3", res.(uint64))
	}

	rendered := renderFor(t, w, "alice", nil)
	if !strings.Contains(rendered.Text, "## While you slept\nMore happened than you can call to mind just now.\n") {
		t.Fatalf("the overflow marker does not lead the section:\n%s", rendered.Text)
	}
	if len(rendered.ShownNotices) != sim.MaxNoticesPerActor+1 || rendered.ShownNotices[0] != firstOverflow {
		t.Fatalf("ShownNotices = %v, want the marker %d then every notice", rendered.ShownNotices, firstOverflow)
	}

	setInFlight := func(attempt sim.TickAttemptID) {
		t.Helper()
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			a := world.Actors["alice"]
			a.TickInFlight = true
			a.TickAttemptID = attempt
			return nil, nil
		}}); err != nil {
			t.Fatalf("arrange in-flight: %v", err)
		}
	}

	// One more drop after that render: the marker gets a new id and count, so
	// acknowledging what the render showed must not clear it.
	recordNotice(t, w, "alice", stayEnded("Inn Z"), now.Add(time.Minute))
	setInFlight("tk-overflow-1")
	complete(t, w, "tk-overflow-1", sim.TickResult{TerminalStatus: sim.TickStatusSuccess, ShownNotices: rendered.ShownNotices}, now.Add(2*time.Minute))
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if a.NoticeOverflow.ID == 0 || a.NoticeOverflow.ID == firstOverflow || a.NoticeOverflow.Dropped != 4 {
			t.Errorf("overflow after a newer drop = %+v, want a new id with 4 dropped", a.NoticeOverflow)
		}
		if len(a.Notices) != 1 {
			t.Errorf("%d notices left, want only the one recorded after the render", len(a.Notices))
		}
	})

	// A turn that shows the current marker clears it.
	second := renderFor(t, w, "alice", nil)
	setInFlight("tk-overflow-2")
	complete(t, w, "tk-overflow-2", sim.TickResult{TerminalStatus: sim.TickStatusSuccess, ShownNotices: second.ShownNotices}, now.Add(3*time.Minute))
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if a.NoticeOverflow.ID != 0 || len(a.Notices) != 0 {
			t.Errorf("after showing the current marker: overflow=%+v notices=%d, want both cleared", a.NoticeOverflow, len(a.Notices))
		}
	})
}

// TestNotice_RetentionPrunesInWorldState: a notice and an overflow marker older
// than NoticeRetention are pruned by the world, not just hidden by render, so
// an inbox of stale notices asks for no turn.
func TestNotice_RetentionPrunesInWorldState(t *testing.T) {
	w, cancel := noticeWorld(t)
	defer cancel()
	now := time.Now().UTC()
	old := now.Add(-sim.NoticeRetention - time.Hour)
	putToBed(t, w, "alice", now.Add(-time.Minute)) // window already over; the sweep wakes her

	if recordNotice(t, w, "alice", stayEnded("the Tavern"), old) == 0 {
		t.Fatal("RecordChangeNotice refused the notice")
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["alice"].NoticeOverflow = sim.NoticeOverflow{ID: 999, Dropped: 2, At: old}
		return nil, nil
	}}); err != nil {
		t.Fatalf("arrange overflow: %v", err)
	}
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if len(a.Notices) != 1 || a.NoticeOverflow.ID != 999 {
			t.Fatalf("fixture: notices=%d overflow=%+v, want both present before the wake", len(a.Notices), a.NoticeOverflow)
		}
	})
	if _, err := w.Send(sim.WakeExpiredNPCSleepers(now)); err != nil {
		t.Fatalf("WakeExpiredNPCSleepers: %v", err)
	}
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if a.SleepingUntil != nil {
			t.Fatal("the sweep did not wake her; the test does not reach the wake")
		}
		if len(a.Notices) != 0 || a.NoticeOverflow.ID != 0 {
			t.Errorf("stale inbox not pruned at wake: notices=%d overflow=%+v", len(a.Notices), a.NoticeOverflow)
		}
		if countNoticeWarrants(a) != 0 {
			t.Error("an inbox of stale notices asked for a turn")
		}
	})
}

// TestNotice_RefusedForActorsWithoutTurns: a PC or a decorative never takes a
// turn, so the inbox refuses them (the warrant funnel's rule) and changes
// nothing.
func TestNotice_RefusedForActorsWithoutTurns(t *testing.T) {
	w, cancel := noticeWorld(t)
	defer cancel()
	now := time.Now().UTC()
	for _, kind := range []sim.ActorKind{sim.KindPC, sim.KindDecorative} {
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors["alice"].Kind = kind
			return nil, nil
		}}); err != nil {
			t.Fatalf("set kind: %v", err)
		}
		if recordNotice(t, w, "alice", stayEnded("the Tavern"), now) != 0 {
			t.Errorf("kind %v: RecordChangeNotice accepted an actor that never takes a turn", kind)
		}
		inspectActor(t, w, "alice", func(a *sim.Actor) {
			if len(a.Notices) != 0 || a.NoticeOverflow.ID != 0 || len(a.Warrants) != 0 || a.WarrantedSince != nil {
				t.Errorf("kind %v: a refused record changed state: notices=%d warrants=%d", kind, len(a.Notices), len(a.Warrants))
			}
		})
	}
}

// TestNotice_RefusesUndeliverablePayloads: a payload perception cannot say
// (nil, a pointer to a payload, a nil pointer) would never render and so never
// be acknowledged. RecordChangeNotice refuses it without touching the inbox or
// the warrants.
func TestNotice_RefusesUndeliverablePayloads(t *testing.T) {
	w, cancel := noticeWorld(t)
	defer cancel()
	now := time.Now().UTC()
	ended := stayEnded("the Tavern")
	var nilPtr *sim.LodgingEndedChange
	for name, data := range map[string]sim.NoticeData{
		"nil":         nil,
		"pointer":     &ended,
		"nil pointer": nilPtr,
		"empty line":  sim.LaborLapsedChange{LaborID: 3, Text: " "},
	} {
		if recordNotice(t, w, "alice", data, now) != 0 {
			t.Errorf("%s payload: RecordChangeNotice accepted it", name)
		}
	}
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if len(a.Notices) != 0 || len(a.Warrants) != 0 || a.WarrantedSince != nil {
			t.Errorf("a refused payload changed state: notices=%d warrants=%d", len(a.Notices), len(a.Warrants))
		}
	})
}

// TestNotice_LaborPayloadIsImmutable: changing the producer's reward slice
// after the record does not change the recorded line.
func TestNotice_LaborPayloadIsImmutable(t *testing.T) {
	items := []sim.ItemKindQty{{Kind: "milk", Qty: 1}}
	c := sim.NewLaborUnpaidChange(nil, 1, "employer", "Abraham Warren", 12, items)
	// The saved form has the items themselves; the line has only the words made of them.
	saved := func() string {
		raw, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		return c.Line() + string(raw)
	}
	before := saved()
	items[0] = sim.ItemKindQty{Kind: "cheese", Qty: 9}
	if after := saved(); after != before {
		t.Errorf("the payload changed with the producer's slice: %q then %q", before, after)
	}
}

// TestNotice_VisitorHealedBreakGetsATurn: a visitor has no idle backstop, so a
// notice whose warrant aged out during a break must be asked for when the break
// ends however it ends. Here the break window is lost out of band (an orphaned
// StateResting), and the rest-state heal — not the sweep — ends it. The next
// evaluator scan must emit a tick carrying change_notice.
func TestNotice_VisitorHealedBreakGetsATurn(t *testing.T) {
	w, cancel := noticeWorld(t)
	defer cancel()
	now := time.Now().UTC()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors["alice"]
		a.VisitorState = &sim.VisitorState{}
		a.State = sim.StateResting
		until := now.Add(20 * time.Minute)
		a.BreakUntil = &until
		return nil, nil
	}}); err != nil {
		t.Fatalf("arrange visitor on a break: %v", err)
	}
	recordNotice(t, w, "alice", stayEnded("the Tavern"), now)
	if _, err := w.Send(sim.EvaluateReactors(now.Add(maxWarrantAge + time.Second))); err != nil {
		t.Fatalf("EvaluateReactors: %v", err)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors["alice"]
		if countNoticeWarrants(a) != 0 || a.TickInFlight {
			t.Fatal("the shelved cycle was not evicted without a tick; the test does not reach the heal")
		}
		a.BreakUntil = nil // the orphan: StateResting with no window
		return nil, nil
	}}); err != nil {
		t.Fatalf("orphan the break: %v", err)
	}
	res, err := w.Send(sim.HealOrphanedRestStates())
	if err != nil {
		t.Fatalf("HealOrphanedRestStates: %v", err)
	}
	if res.(int) != 1 {
		t.Fatalf("healed %v actors, want 1", res)
	}
	inspectActor(t, w, "alice", func(a *sim.Actor) {
		if a.State == sim.StateResting {
			t.Fatal("the heal left her resting")
		}
	})
	_, batch := emitTick(t, w, "alice", time.Now().UTC().Add(10*time.Second))
	found := false
	for _, m := range batch {
		if m.Kind() == sim.WarrantKindChangeNotice {
			found = true
		}
	}
	if !found {
		t.Errorf("the tick after the heal carries %v, want a change_notice", batch)
	}
}

// TestNotice_BreakEndAsksForTurn: an awake actor on a break gets a warrant that
// ages out while the break shelves it; the break ending — by the sweep, or by
// the rest-state reset — asks again.
func TestNotice_BreakEndAsksForTurn(t *testing.T) {
	for _, path := range []string{"sweep", "reset"} {
		t.Run(path, func(t *testing.T) {
			w, cancel := noticeWorld(t)
			defer cancel()
			now := time.Now().UTC()
			if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
				a := world.Actors["alice"]
				a.State = sim.StateResting
				until := now.Add(20 * time.Minute)
				a.BreakUntil = &until
				return nil, nil
			}}); err != nil {
				t.Fatalf("arrange break: %v", err)
			}
			recordNotice(t, w, "alice", stayEnded("the Tavern"), now)
			inspectActor(t, w, "alice", func(a *sim.Actor) {
				if countNoticeWarrants(a) != 1 {
					t.Fatalf("recording on a break stamped %d change_notice warrants, want 1", countNoticeWarrants(a))
				}
			})
			if _, err := w.Send(sim.EvaluateReactors(now.Add(maxWarrantAge + time.Second))); err != nil {
				t.Fatalf("EvaluateReactors: %v", err)
			}
			inspectActor(t, w, "alice", func(a *sim.Actor) {
				if countNoticeWarrants(a) != 0 || a.TickInFlight {
					t.Fatal("the shelved cycle was not evicted without a tick; the test does not reach the break end")
				}
			})
			end := now.Add(21 * time.Minute)
			if path == "sweep" {
				if _, err := w.Send(sim.ExpireEndedBreaks(end)); err != nil {
					t.Fatalf("ExpireEndedBreaks: %v", err)
				}
			} else {
				if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
					sim.ClearRestForReset(world, world.Actors["alice"])
					return nil, nil
				}}); err != nil {
					t.Fatalf("ClearRestForReset: %v", err)
				}
			}
			inspectActor(t, w, "alice", func(a *sim.Actor) {
				if a.BreakUntil != nil {
					t.Fatal("the break did not end")
				}
				if len(a.Notices) != 1 || countNoticeWarrants(a) != 1 {
					t.Errorf("after the break: notices=%d change_notice warrants=%d, want 1 and 1", len(a.Notices), countNoticeWarrants(a))
				}
			})
		})
	}
}
