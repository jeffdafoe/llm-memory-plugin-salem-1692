package sim

import (
	"testing"
	"time"
)

// enroute_check_internal_test.go — LLM-1407. The rows of the en-route check's walk
// table that read package internals: how the kind is classified, the restart, and
// who is in scope. The rows that need a real world (where he stands, walks, the
// job's end, the pacing) are in labor_enroute_check_test.go.

// The kind sends a worker to his job and its producer stamps it again while the
// cause stands; its own backoff paces it, and a waiting employer means eco does not.
func TestEnRouteCheck_Classification(t *testing.T) {
	m := WarrantMeta{Reason: EnRouteCheckWarrantReason{}}
	if m.Kind() != WarrantKindEnRouteCheck {
		t.Fatalf("Kind() = %q", m.Kind())
	}
	if !CourtSilencesKind(WarrantKindEnRouteCheck) {
		t.Error("the court must silence the en-route check: it sends him to work")
	}
	if !askedAgain(m) {
		t.Error("askedAgain: the sweep stamps the check again at its next due time while the job stands")
	}
	if isAmbientWarrantKind(WarrantKindEnRouteCheck) {
		t.Error("ambient would let the stale-wake decay slow it a second time on top of its own backoff")
	}
	s := WorldSettings{EcoEnabled: true, EcoEconomyGap: time.Hour, EcoSocialGap: time.Hour}
	if gap := ecoWarrantGap(WarrantKindEnRouteCheck, s); gap != 0 {
		t.Errorf("eco gap = %v, want 0: an employer waits and the deadline voids the job", gap)
	}
}

// Restart: the pacing is transient, and a load starts it again from the base.
func TestEnRouteCheck_PacingResetOnLoad(t *testing.T) {
	next := time.Now()
	a := &Actor{ID: "w", SeekWorkNextWarrantAt: &next, SeekWorkBackoffLevel: 3, SeekWorkEnRouteJob: 7}
	resetReactorStateOnLoad(a)
	if a.SeekWorkNextWarrantAt != nil || a.SeekWorkBackoffLevel != 0 || a.SeekWorkEnRouteJob != 0 {
		t.Errorf("after load: next=%v level=%d job=%d, want all cleared", a.SeekWorkNextWarrantAt, a.SeekWorkBackoffLevel, a.SeekWorkEnRouteJob)
	}
}

// Scope: only a workless worker. A worker with a workplace of his own is woken by
// shift duty, and a villager without the worker attribute takes no jobs.
func TestEnRouteCheck_OnlyWorklessWorkers(t *testing.T) {
	worker := homedWorker("w")
	w := workerShiftWorld(worker)
	w.LaborLedger = map[LaborID]*LaborOffer{
		1: {ID: 1, WorkerID: "w", EmployerID: "e", State: LaborStateEnRoute},
	}
	if worklessWorkerEnRouteOffer(w, worker) == nil {
		t.Fatal("a workless worker on his way to a job is in scope")
	}

	worker.WorkStructureID = "shop1"
	w.Structures = map[StructureID]*Structure{"shop1": {}}
	if worklessWorkerEnRouteOffer(w, worker) != nil {
		t.Error("a worker with a workplace of his own is left to shift duty")
	}

	worker.WorkStructureID = ""
	delete(worker.Attributes, AttrWorker)
	if worklessWorkerEnRouteOffer(w, worker) != nil {
		t.Error("a villager without the worker attribute is not in scope")
	}

	worker.Attributes[AttrWorker] = []byte{}
	w.LaborLedger[1].State = LaborStateWorking
	if worklessWorkerEnRouteOffer(w, worker) != nil {
		t.Error("a job already begun is not en route")
	}
}

// enRouteCheckWorld is a workless worker (inside his home, away from the farm)
// holding an en-route job for an employer whose workplace is the farm. The farm has
// no wait spot in this world, so he reads as away wherever he stands outdoors.
func enRouteCheckWorld() (*World, *Actor, *LaborOffer) {
	worker := homedWorker("w")
	employer := &Actor{ID: "e", Kind: KindNPCStateful, WorkStructureID: "farm"}
	w := workerShiftWorld(worker, employer)
	w.Structures = map[StructureID]*Structure{"farm": {}}
	offer := &LaborOffer{ID: 1, WorkerID: "w", EmployerID: "e", State: LaborStateEnRoute,
		EnRouteDeadline: seekNoon.Add(LaborEnRouteWaitDefault)}
	w.LaborLedger = map[LaborID]*LaborOffer{1: offer}
	return w, worker, offer
}

func hasEnRouteCheckWarrant(a *Actor) bool {
	for _, k := range warrantKinds(a) {
		if k == WarrantKindEnRouteCheck {
			return true
		}
	}
	return false
}

// The base world: found away at noon, checked 90 s later.
func TestEnRouteCheck_InternalWorldWakes(t *testing.T) {
	w, a, _ := enRouteCheckWorld()
	evalSeekWork(t, w, seekNoon)
	tm := evalSeekWork(t, w, seekNoon.Add(defaultSeekWorkBackstopBaseDelay))
	if tm.EnRouteCheck != 1 || !hasEnRouteCheckWarrant(a) {
		t.Fatalf("not checked 90 s after he was found away; telemetry=%+v", tm)
	}
}

// Walk table: off shift. The job, not the shift, is what he owes, so the sweep
// checks him at night too (seek-work would skip him).
func TestEnRouteCheck_OffShiftStillWakes(t *testing.T) {
	w, a, offer := enRouteCheckWorld()
	offer.EnRouteDeadline = seekNight.Add(LaborEnRouteWaitDefault)
	evalSeekWork(t, w, seekNight)
	if tm := evalSeekWork(t, w, seekNight.Add(defaultSeekWorkBackstopBaseDelay)); tm.EnRouteCheck != 1 || !hasEnRouteCheckWarrant(a) {
		t.Fatalf("not checked off shift; telemetry=%+v", tm)
	}
}

// Walk table: a red need comes first, as for seek-work. The pacing is not started
// either: the first wake counts from the first sweep that finds him free for a turn.
func TestEnRouteCheck_YieldsToRedNeed(t *testing.T) {
	w, a, _ := enRouteCheckWorld()
	a.Needs = map[NeedKey]int{"hunger": 24} // >= red 18
	tm := evalSeekWork(t, w, seekNoon)
	if tm.SkippedRedNeed != 1 || a.SeekWorkNextWarrantAt != nil {
		t.Fatalf("red need: SkippedRedNeed=%d next=%v, want 1 and no pacing; telemetry=%+v", tm.SkippedRedNeed, a.SeekWorkNextWarrantAt, tm)
	}
	a.Needs["hunger"] = 0
	later := seekNoon.Add(10 * time.Minute)
	evalSeekWork(t, w, later)
	if a.SeekWorkNextWarrantAt == nil || !a.SeekWorkNextWarrantAt.Equal(later.Add(defaultSeekWorkBackstopBaseDelay)) {
		t.Errorf("first wake due %v, want 90 s after the need passed (%v)", a.SeekWorkNextWarrantAt, later.Add(defaultSeekWorkBackstopBaseDelay))
	}
}

// Walk table: mid eat, drink or harvest he is not checked.
func TestEnRouteCheck_NotDuringSourceActivity(t *testing.T) {
	w, a, _ := enRouteCheckWorld()
	a.SourceActivity = &SourceActivity{}
	evalSeekWork(t, w, seekNoon)
	if tm := evalSeekWork(t, w, seekNoon.Add(10*time.Minute)); tm.EnRouteCheck != 0 || tm.SkippedEnRouteHeld != 1 {
		t.Errorf("checked mid source activity; telemetry=%+v", tm)
	}
}

// Walk table: at or past the deadline, while the ledger still reads en_route
// because the ledger sweep has not yet run, he is not checked.
func TestEnRouteCheck_NotAtTheDeadline(t *testing.T) {
	w, a, offer := enRouteCheckWorld()
	evalSeekWork(t, w, seekNoon)
	if tm := evalSeekWork(t, w, offer.EnRouteDeadline); tm.EnRouteCheck != 0 || hasEnRouteCheckWarrant(a) {
		t.Errorf("checked at the deadline; telemetry=%+v", tm)
	}
	if tm := evalSeekWork(t, w, offer.EnRouteDeadline.Add(-time.Second)); tm.EnRouteCheck != 1 {
		t.Errorf("not checked a second before the deadline; telemetry=%+v", tm)
	}
}

// Walk table: the employer's workplace does not resolve (a dangling id). There is
// no post to reach; the deadline voids the job, and no check sends him after it.
func TestEnRouteCheck_NotForAnUnresolvableWorkplace(t *testing.T) {
	w, a, _ := enRouteCheckWorld()
	w.Structures = map[StructureID]*Structure{}
	evalSeekWork(t, w, seekNoon)
	if tm := evalSeekWork(t, w, seekNoon.Add(10*time.Minute)); tm.EnRouteCheck != 0 || hasEnRouteCheckWarrant(a) {
		t.Errorf("checked for a job whose workplace does not resolve; telemetry=%+v", tm)
	}
}

// Walk table: a turn pending or running holds the first delay, as a red need does.
// The due time stays unset while he is held, and is set 90 s after the first sweep
// that finds him free.
func TestEnRouteCheck_FirstDelayWaitsForAFreeTurn(t *testing.T) {
	for _, tc := range []struct {
		name  string
		hold  func(a *Actor)
		clear func(a *Actor)
	}{
		{"turn pending", func(a *Actor) { at := seekNoon; a.WarrantedSince = &at }, func(a *Actor) { a.WarrantedSince = nil }},
		{"turn running", func(a *Actor) { a.TickInFlight = true }, func(a *Actor) { a.TickInFlight = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, a, _ := enRouteCheckWorld()
			tc.hold(a)
			evalSeekWork(t, w, seekNoon)
			evalSeekWork(t, w, seekNoon.Add(5*time.Minute))
			if a.SeekWorkNextWarrantAt != nil {
				t.Fatalf("due time set while held: %v", a.SeekWorkNextWarrantAt)
			}
			tc.clear(a)
			free := seekNoon.Add(6 * time.Minute)
			evalSeekWork(t, w, free)
			if a.SeekWorkNextWarrantAt == nil || !a.SeekWorkNextWarrantAt.Equal(free.Add(defaultSeekWorkBackstopBaseDelay)) {
				t.Errorf("first wake due %v, want %v", a.SeekWorkNextWarrantAt, free.Add(defaultSeekWorkBackstopBaseDelay))
			}
		})
	}
}
