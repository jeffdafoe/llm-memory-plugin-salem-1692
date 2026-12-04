package sim_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// admission_wait_test.go — what happens to a villager whose turn is due while
// the tick pool is full: it keeps its place in line, and it logs the wait once.

// slotAdmission admits until its slots run out. The test's subscriber takes a
// slot per emitted tick, the way the real pool's queue fills during a scan.
type slotAdmission struct{ slots int }

func (s *slotAdmission) CanAdmit(sim.TickLane) bool { return s.slots > 0 }

// buildAdmissionWaitWorld is buildPR3aWorld with the given actors and a
// slotAdmission installed. The evaluator's self re-arm is pushed out of reach so
// only the test's own scans run. The returned slice collects, in order, the
// actors whose ticks were emitted.
func buildAdmissionWaitWorld(t *testing.T, ids []sim.ActorID) (*sim.World, *slotAdmission, *recordingTelemetry, *[]sim.ActorID) {
	t.Helper()
	w, cancel, tel := buildPR3aWorld(t)
	t.Cleanup(cancel)
	adm := &slotAdmission{}
	served := &[]sim.ActorID{}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Settings.ReactorEvaluatorCadence = time.Hour
		world.SetTickAdmissionController(adm)
		for _, id := range ids {
			world.Actors[id] = &sim.Actor{ID: id, DisplayName: string(id)}
		}
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if e, ok := evt.(*sim.ReactorTickDue); ok {
				adm.slots--
				*served = append(*served, e.ActorID)
			}
		}))
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return w, adm, tel, served
}

// scanWithSlots runs one evaluator scan with n free slots in the pool.
func scanWithSlots(t *testing.T, w *sim.World, adm *slotAdmission, n int, now time.Time) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		adm.slots = n
		return nil, nil
	}}); err != nil {
		t.Fatalf("set slots: %v", err)
	}
	if _, err := w.Send(sim.EvaluateReactors(now)); err != nil {
		t.Fatalf("EvaluateReactors: %v", err)
	}
}

// openDueCycle opens a warrant cycle through the real stamping path at openedAt,
// due from dueAt on.
func openDueCycle(t *testing.T, w *sim.World, id sim.ActorID, openedAt, dueAt time.Time) {
	t.Helper()
	meta := sim.WarrantMeta{Reason: sim.BasicWarrantReason{K: sim.WarrantKindNPCSpoke}}
	if _, err := w.Send(sim.StampWarrant(id, meta, openedAt)); err != nil {
		t.Fatalf("StampWarrant: %v", err)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors[id].WarrantDueAt = &dueAt
		return nil, nil
	}}); err != nil {
		t.Fatalf("set due: %v", err)
	}
}

// finishTick frees the actor for another turn.
func finishTick(t *testing.T, w *sim.World, id sim.ActorID) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors[id].TickInFlight = false
		return nil, nil
	}}); err != nil {
		t.Fatalf("finish tick: %v", err)
	}
}

// admissionDeferrals counts the actor's `deferred` records from a full pool.
func admissionDeferrals(tel *recordingTelemetry, id sim.ActorID) int {
	n := 0
	for _, r := range tel.snapshot() {
		if r.Kind == "deferred" && r.ActorID == id && r.Detail["gate"] == "admission" {
			n++
		}
	}
	return n
}

// TestEvaluateReactors_FreedSlotGoesToLongestWait: when the pool frees one slot
// at a time, the villagers turned away earlier are served first, in the order
// they were turned away, ahead of any number of newcomers. Before this, the scan
// took whoever Go's random map order reached first, and the constable stood at
// the Tavern for over five minutes while others had several turns each.
func TestEvaluateReactors_FreedSlotGoesToLongestWait(t *testing.T) {
	waiters := []sim.ActorID{"first", "second", "third"}
	ids := append([]sim.ActorID(nil), waiters...)
	for i := 0; i < 30; i++ {
		ids = append(ids, sim.ActorID(fmt.Sprintf("newcomer-%02d", i)))
	}
	w, adm, _, served := buildAdmissionWaitWorld(t, ids)
	now := time.Now().UTC()

	// Each waiter comes due and is turned away one second after the last.
	for _, id := range waiters {
		openDueCycle(t, w, id, now, now)
		scanWithSlots(t, w, adm, 0, now)
		now = now.Add(time.Second)
	}
	for _, id := range ids[len(waiters):] {
		openDueCycle(t, w, id, now, now)
	}

	for range waiters {
		scanWithSlots(t, w, adm, 1, now)
		now = now.Add(time.Second)
	}
	if got, want := fmt.Sprint(*served), fmt.Sprint(waiters); got != want {
		t.Errorf("served order = %s, want %s", got, want)
	}
}

// TestEvaluateReactors_AdmissionWaitLoggedOnce: a wait writes one `deferred`
// record however many scans it spans, and the next wait writes its own. One
// record per scan filled the 2048-record telemetry ring in under two minutes.
func TestEvaluateReactors_AdmissionWaitLoggedOnce(t *testing.T) {
	w, adm, tel, served := buildAdmissionWaitWorld(t, []sim.ActorID{"bea"})
	now := time.Now().UTC()
	waitOut := func() {
		openDueCycle(t, w, "bea", now, now)
		for i := 0; i < 20; i++ {
			scanWithSlots(t, w, adm, 0, now)
			now = now.Add(time.Second)
		}
	}

	waitOut()
	if got := admissionDeferrals(tel, "bea"); got != 1 {
		t.Errorf("deferred records after one 20-scan wait = %d, want 1", got)
	}
	scanWithSlots(t, w, adm, 1, now)
	if len(*served) != 1 {
		t.Fatalf("bea was not served once a slot opened: %v", *served)
	}

	// Her tick finishes, and a later cycle has to wait again.
	finishTick(t, w, "bea")
	now = now.Add(time.Minute)
	waitOut()
	if got := admissionDeferrals(tel, "bea"); got != 2 {
		t.Errorf("deferred records after a second wait = %d, want 2", got)
	}
}

// TestEvaluateReactors_AdmissionWaitEndsWithItsCycle: a new cycle starts at the
// back of the line and logs its own wait, even when it opens at the very instant
// the last one was turned away.
func TestEvaluateReactors_AdmissionWaitEndsWithItsCycle(t *testing.T) {
	w, adm, tel, served := buildAdmissionWaitWorld(t, []sim.ActorID{"bea", "cal"})
	t0 := time.Now().UTC()

	// Bea is turned away at t0, then served.
	openDueCycle(t, w, "bea", t0, t0)
	scanWithSlots(t, w, adm, 0, t0)
	scanWithSlots(t, w, adm, 1, t0.Add(time.Second))
	finishTick(t, w, "bea")

	// Her next cycle opens with the timestamp of that refusal, but is not due
	// until after Cal has been turned away.
	openDueCycle(t, w, "bea", t0, t0.Add(40*time.Second))
	openDueCycle(t, w, "cal", t0.Add(30*time.Second), t0.Add(30*time.Second))
	scanWithSlots(t, w, adm, 0, t0.Add(30*time.Second))

	scanWithSlots(t, w, adm, 1, t0.Add(time.Minute))
	if got, want := fmt.Sprint(*served), "[bea cal]"; got != want {
		t.Errorf("served order = %s, want %s", got, want)
	}
	if got := admissionDeferrals(tel, "bea"); got != 2 {
		t.Errorf("bea's deferred records = %d, want 2 (one per cycle)", got)
	}
}

// TestEvaluateReactors_DueMidScanWaitsForNextScan: the scan's list is fixed when
// it starts, so an actor that a tick's subscriber makes due is picked up by the
// next scan, not this one.
func TestEvaluateReactors_DueMidScanWaitsForNextScan(t *testing.T) {
	w, adm, _, served := buildAdmissionWaitWorld(t, []sim.ActorID{"early", "late"})
	now := time.Now().UTC()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Subscribe(sim.SubscriberFunc(func(world *sim.World, evt sim.Event) {
			if e, ok := evt.(*sim.ReactorTickDue); ok && e.ActorID == "early" {
				late := world.Actors["late"]
				late.WarrantedSince, late.WarrantDueAt = &now, &now
				late.Warrants = []sim.WarrantMeta{{Reason: sim.BasicWarrantReason{K: sim.WarrantKindNPCSpoke}}}
			}
		}))
		return nil, nil
	}}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	openDueCycle(t, w, "early", now, now)

	scanWithSlots(t, w, adm, 2, now)
	if got, want := fmt.Sprint(*served), "[early]"; got != want {
		t.Errorf("served in the first scan = %s, want %s", got, want)
	}
	scanWithSlots(t, w, adm, 2, now)
	if got, want := fmt.Sprint(*served), "[early late]"; got != want {
		t.Errorf("served after the second scan = %s, want %s", got, want)
	}
}
