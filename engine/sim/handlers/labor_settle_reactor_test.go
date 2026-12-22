package handlers_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/handlers"
)

// labor_settle_reactor_test.go — LLM-498 coverage of handleLaborSettledWarrants
// (wired by RegisterLaborHandlers). Driven through the REAL completion sweep
// (sim.EvaluateLaborLedgerSweep over a seeded Working offer past its window),
// so LaborResolved emits through the production settle path — the same posture
// as labor_reactor_test.go's solicit-driven offer coverage. Reuses
// buildReactorWorld / readWarrants / firstByKind / countByKind from the
// sibling reactor test files (same handlers_test package).

// seedAndSweepWorkingOffer registers the labor subscribers registerTimes times,
// seeds one Working labor offer already past its window (worker mirror set, the
// state AcceptWork would have left), then runs one completion sweep — settling
// the offer and emitting LaborResolved inline.
func seedAndSweepWorkingOffer(t *testing.T, w *sim.World, workerID, employerID sim.ActorID, reward int, registerTimes int) {
	t.Helper()
	now := time.Now().UTC()
	started := now.Add(-30 * time.Minute)
	until := now.Add(-time.Minute)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for i := 0; i < registerTimes; i++ {
			handlers.RegisterLaborHandlers(world)
		}
		world.LaborLedger[1] = &sim.LaborOffer{
			ID:            1,
			WorkerID:      workerID,
			EmployerID:    employerID,
			Reward:        reward,
			DurationMin:   30,
			State:         sim.LaborStateWorking,
			HuddleID:      "h1",
			AcceptedAt:    &started,
			WorkStartedAt: &started,
			WorkingUntil:  &until,
		}
		worker := world.Actors[workerID]
		worker.State = sim.StateLaboring
		worker.LaborID = 1
		worker.LaboringUntil = &until
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed working offer: %v", err)
	}
	if _, err := w.Send(sim.EvaluateLaborLedgerSweep(now)); err != nil {
		t.Fatalf("EvaluateLaborLedgerSweep: %v", err)
	}
}

// TestSubscriber_LaborSettled_StampsBothParties is the core LLM-498 assertion:
// a mid-shift settle wakes BOTH parties with their own side's pre-rendered
// narration, so the worker doesn't role-play being owed and the employer
// doesn't pay a second time.
func TestSubscriber_LaborSettled_StampsBothParties(t *testing.T) {
	w, stop := buildReactorWorld(t, []reactorActor{
		{id: "anne", displayName: "Anne", kind: sim.KindNPCShared, huddleID: "h1", coins: 0},
		{id: "prudence", displayName: "Prudence", kind: sim.KindNPCStateful, huddleID: "h1", coins: 50},
	})
	defer stop()
	seedAndSweepWorkingOffer(t, w, "anne", "prudence", 5, 1)

	workerWarrants := readWarrants(t, w, "anne")
	m, ok := firstByKind(workerWarrants, sim.WarrantKindLaborSettled)
	if !ok {
		t.Fatalf("worker carries no labor-settled warrant; got %d warrants: %+v", len(workerWarrants), workerWarrants)
	}
	reason, ok := m.Reason.(sim.LaborSettledWarrantReason)
	if !ok {
		t.Fatalf("worker warrant reason is %T, want LaborSettledWarrantReason", m.Reason)
	}
	if reason.LaborID != 1 || reason.Counterparty != "prudence" {
		t.Errorf("worker reason = %+v, want labor 1 / counterparty prudence", reason)
	}
	if want := "Your work for Prudence is done — you've been paid 5 coins, as agreed."; reason.NarrationText != want {
		t.Errorf("worker narration = %q, want %q", reason.NarrationText, want)
	}
	if m.TriggerActorID != "prudence" {
		t.Errorf("worker warrant TriggerActorID = %q, want prudence", m.TriggerActorID)
	}

	employerWarrants := readWarrants(t, w, "prudence")
	m, ok = firstByKind(employerWarrants, sim.WarrantKindLaborSettled)
	if !ok {
		t.Fatalf("employer carries no labor-settled warrant; got %d warrants: %+v", len(employerWarrants), employerWarrants)
	}
	reason, ok = m.Reason.(sim.LaborSettledWarrantReason)
	if !ok {
		t.Fatalf("employer warrant reason is %T, want LaborSettledWarrantReason", m.Reason)
	}
	if reason.LaborID != 1 || reason.Counterparty != "anne" {
		t.Errorf("employer reason = %+v, want labor 1 / counterparty anne", reason)
	}
	if want := "Anne's work for you is done — you've paid 5 coins for it, as agreed."; reason.NarrationText != want {
		t.Errorf("employer narration = %q, want %q", reason.NarrationText, want)
	}
}

// TestSubscriber_LaborSettled_UnpaidCompletionStampsNothing — the stiffed path
// (the employer can no longer cover the reward at settle: FailedUnavailable
// with WorkPerformed=true) must NOT get the paid beat: "you've been paid, as
// agreed" over an unpaid settle would be a lie. It gets the LLM-1014 unpaid
// beat instead (TestSubscriber_LaborUnpaid_StampsBothParties).
func TestSubscriber_LaborSettled_UnpaidCompletionStampsNothing(t *testing.T) {
	w, stop := buildReactorWorld(t, []reactorActor{
		{id: "anne", displayName: "Anne", kind: sim.KindNPCShared, huddleID: "h1", coins: 0},
		{id: "prudence", displayName: "Prudence", kind: sim.KindNPCStateful, huddleID: "h1", coins: 0},
	})
	defer stop()
	seedAndSweepWorkingOffer(t, w, "anne", "prudence", 5, 1)

	// Prove the sweep actually took the stiffed-completion path (the employer's
	// empty purse resolved the finished job unpaid) before asserting the absence
	// of the warrant — otherwise a future eligibility change could leave the
	// offer un-swept and this test would pass without exercising the path.
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		offer := world.LaborLedger[1]
		if offer == nil {
			return sim.LaborLedgerState(""), nil
		}
		return offer.State, nil
	}})
	if err != nil {
		t.Fatalf("read offer state: %v", err)
	}
	if got := res.(sim.LaborLedgerState); got != sim.LaborStateFailedUnavailable {
		t.Fatalf("offer state after sweep = %q, want %q (the stiffed-completion path)", got, sim.LaborStateFailedUnavailable)
	}

	for _, id := range []sim.ActorID{"anne", "prudence"} {
		if got := countByKind(readWarrants(t, w, id), sim.WarrantKindLaborSettled); got != 0 {
			t.Errorf("%s: labor-settled warrants = %d, want 0 on an unpaid completion", id, got)
		}
	}
}

// TestSubscriber_LaborSettled_SkipsPCParty — a PC employer deliberates through
// the UI, not the reactor, so no warrant lands on it; the NPC worker's own
// settle beat still stamps.
func TestSubscriber_LaborSettled_SkipsPCParty(t *testing.T) {
	w, stop := buildReactorWorld(t, []reactorActor{
		{id: "anne", displayName: "Anne", kind: sim.KindNPCShared, huddleID: "h1", coins: 0},
		{id: "patron", displayName: "Patron", kind: sim.KindPC, huddleID: "h1", coins: 50},
	})
	defer stop()
	seedAndSweepWorkingOffer(t, w, "anne", "patron", 5, 1)

	if got := countByKind(readWarrants(t, w, "patron"), sim.WarrantKindLaborSettled); got != 0 {
		t.Errorf("PC employer labor-settled warrants = %d, want 0", got)
	}
	if _, ok := firstByKind(readWarrants(t, w, "anne"), sim.WarrantKindLaborSettled); !ok {
		t.Error("NPC worker should still carry its settle warrant when the employer is a PC")
	}
}

// TestSubscriber_LaborSettled_DedupesDoubleRegister — the settle beat fires
// once per party per job: a double registration invokes the subscriber twice,
// but the (WarrantKindLaborSettled, LaborID) dedup key collapses the stamps.
func TestSubscriber_LaborSettled_DedupesDoubleRegister(t *testing.T) {
	w, stop := buildReactorWorld(t, []reactorActor{
		{id: "anne", displayName: "Anne", kind: sim.KindNPCShared, huddleID: "h1", coins: 0},
		{id: "prudence", displayName: "Prudence", kind: sim.KindNPCStateful, huddleID: "h1", coins: 50},
	})
	defer stop()
	seedAndSweepWorkingOffer(t, w, "anne", "prudence", 5, 2)

	for _, id := range []sim.ActorID{"anne", "prudence"} {
		if got := countByKind(readWarrants(t, w, id), sim.WarrantKindLaborSettled); got != 1 {
			t.Errorf("%s: labor-settled warrants = %d, want 1 (double-register must dedupe)", id, got)
		}
	}
}

// readUnpaidNotices returns the labor-unpaid notice lines pending on an actor
// (LLM-1012), and how many change_notice warrants it carries.
func readUnpaidNotices(t *testing.T, w *sim.World, id sim.ActorID) (lines []string, noticeWarrants int) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors[id]
		if a == nil {
			return nil, nil
		}
		for _, n := range a.Notices {
			if c, ok := n.Data.(sim.LaborUnpaidChange); ok {
				lines = append(lines, c.Line())
			}
		}
		for _, m := range a.Warrants {
			if m.Kind() == sim.WarrantKindChangeNotice {
				noticeWarrants++
			}
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("readUnpaidNotices: %v", err)
	}
	return lines, noticeWarrants
}

// TestSubscriber_LaborUnpaid_NoticesBothParties is the LLM-1014 assertion, now
// delivered through the notice inbox (LLM-1012): a finished job the employer
// cannot pay at the sweep leaves BOTH parties a notice with their own unpaid
// line and asks for a turn, and neither gets the paid beat.
func TestSubscriber_LaborUnpaid_NoticesBothParties(t *testing.T) {
	w, stop := buildReactorWorld(t, []reactorActor{
		{id: "anne", displayName: "Anne", kind: sim.KindNPCStateful, huddleID: "h1", coins: 0},
		{id: "prudence", displayName: "Prudence", kind: sim.KindNPCStateful, huddleID: "h1", coins: 2},
	})
	defer stop()
	seedAndSweepWorkingOffer(t, w, "anne", "prudence", 5, 2) // registered twice: still one notice each

	cases := []struct {
		party sim.ActorID
		want  string
	}{
		{"anne", "You finished the work for Prudence, but Prudence could not pay the 5 coins agreed for it."},
		{"prudence", "Anne finished the work for you, but you could not pay the 5 coins agreed for it."},
	}
	for _, c := range cases {
		lines, asks := readUnpaidNotices(t, w, c.party)
		if len(lines) != 1 || lines[0] != c.want {
			t.Errorf("%s unpaid notices = %q, want [%q]", c.party, lines, c.want)
		}
		if asks != 1 {
			t.Errorf("%s change_notice warrants = %d, want 1", c.party, asks)
		}
		if got := countByKind(readWarrants(t, w, c.party), sim.WarrantKindLaborSettled); got != 0 {
			t.Errorf("%s: labor-settled warrants = %d, want 0 on an unpaid finish", c.party, got)
		}
	}
}

// TestSubscriber_LaborUnpaid_PaidJobNoticesNothing — a Completed job is
// unchanged: the settle beat, and no unpaid notice on either side.
func TestSubscriber_LaborUnpaid_PaidJobNoticesNothing(t *testing.T) {
	w, stop := buildReactorWorld(t, []reactorActor{
		{id: "anne", displayName: "Anne", kind: sim.KindNPCStateful, huddleID: "h1", coins: 0},
		{id: "prudence", displayName: "Prudence", kind: sim.KindNPCStateful, huddleID: "h1", coins: 50},
	})
	defer stop()
	seedAndSweepWorkingOffer(t, w, "anne", "prudence", 5, 1)

	for _, id := range []sim.ActorID{"anne", "prudence"} {
		if lines, _ := readUnpaidNotices(t, w, id); len(lines) != 0 {
			t.Errorf("%s: unpaid notices %q, want none on a paid job", id, lines)
		}
		if got := countByKind(readWarrants(t, w, id), sim.WarrantKindLaborSettled); got != 1 {
			t.Errorf("%s: labor-settled warrants = %d, want 1", id, got)
		}
	}
}

// TestSubscriber_LaborUnpaid_SkipsPCAndDedupes — a PC employer gets no notice
// (it never takes a turn); the NPC worker gets exactly one even with the
// subscriber registered twice (a pending notice for the same job is not
// recorded again).
func TestSubscriber_LaborUnpaid_SkipsPCAndDedupes(t *testing.T) {
	w, stop := buildReactorWorld(t, []reactorActor{
		{id: "anne", displayName: "Anne", kind: sim.KindNPCShared, huddleID: "h1", coins: 0},
		{id: "patron", displayName: "Patron", kind: sim.KindPC, huddleID: "h1", coins: 0},
	})
	defer stop()
	seedAndSweepWorkingOffer(t, w, "anne", "patron", 5, 2)

	if lines, _ := readUnpaidNotices(t, w, "patron"); len(lines) != 0 {
		t.Errorf("PC employer unpaid notices = %q, want none", lines)
	}
	if lines, _ := readUnpaidNotices(t, w, "anne"); len(lines) != 1 {
		t.Errorf("NPC worker unpaid notices = %q, want 1 (double registration must not tell twice)", lines)
	}
}

// TestSubscriber_LaborUnpaid_EmployerGoneBeforeSweep — the employer is removed
// from the world mid-job (an operator delete, or a visitor's stay ending). The
// real sweep resolves the job unpaid and the worker still gets the unpaid
// notice, with the fallback name.
func TestSubscriber_LaborUnpaid_EmployerGoneBeforeSweep(t *testing.T) {
	w, stop := buildReactorWorld(t, []reactorActor{
		{id: "anne", displayName: "Anne", kind: sim.KindNPCStateful, huddleID: "h1", coins: 0},
		{id: "prudence", displayName: "Prudence", kind: sim.KindNPCStateful, huddleID: "h1", coins: 50},
	})
	defer stop()
	now := time.Now().UTC()
	started := now.Add(-30 * time.Minute)
	until := now.Add(-time.Minute)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		handlers.RegisterLaborHandlers(world)
		world.LaborLedger[1] = &sim.LaborOffer{
			ID: 1, WorkerID: "anne", EmployerID: "prudence", Reward: 5, DurationMin: 30,
			State: sim.LaborStateWorking, HuddleID: "h1",
			AcceptedAt: &started, WorkStartedAt: &started, WorkingUntil: &until,
		}
		worker := world.Actors["anne"]
		worker.State = sim.StateLaboring
		worker.LaborID = 1
		worker.LaboringUntil = &until
		delete(world.Actors, "prudence")
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := w.Send(sim.EvaluateLaborLedgerSweep(now)); err != nil {
		t.Fatalf("EvaluateLaborLedgerSweep: %v", err)
	}

	lines, _ := readUnpaidNotices(t, w, "anne")
	if want := "You finished the work for your employer, but your employer could not pay the 5 coins agreed for it."; len(lines) != 1 || lines[0] != want {
		t.Errorf("worker unpaid notices = %q, want [%q]", lines, want)
	}
}

// exercise the narration fallbacks so a missing counterparty never renders a
// dangling possessive ("'s work for you is done").
func TestLaborSettledNarrationFallbacks(t *testing.T) {
	if got := sim.LaborSettledWorkerNarration(&sim.World{}, "", 5, nil); !strings.Contains(got, "your employer") {
		t.Errorf("worker narration with empty name = %q, want the 'your employer' fallback", got)
	}
	if got := sim.LaborSettledEmployerNarration(&sim.World{}, "", 5, nil); !strings.HasPrefix(got, "Your hired worker's work") {
		t.Errorf("employer narration with empty name = %q, want the 'Your hired worker' fallback", got)
	}
}
