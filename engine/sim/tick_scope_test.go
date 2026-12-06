package sim_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// tick_scope_test.go — LLM-1230. The conversation scope gate: with more than one
// tick worker, turns in one conversation still run one at a time, and turns in
// different conversations run side by side. Built on admission_wait_test.go's
// world, so the pool always has room and only the scope gate can hold a turn.

// addStructures registers bare structures so JoinHuddle accepts them.
func addStructures(t *testing.T, w *sim.World, ids ...sim.StructureID) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for _, id := range ids {
			world.Structures[id] = &sim.Structure{ID: id, DisplayName: string(id)}
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("add structures: %v", err)
	}
}

// joinAt puts each actor inside structure sid and into its conversation.
func joinAt(t *testing.T, w *sim.World, sid sim.StructureID, ids ...sim.ActorID) {
	t.Helper()
	now := time.Now().UTC()
	for _, id := range ids {
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors[id].InsideStructureID = sid
			return nil, nil
		}}); err != nil {
			t.Fatalf("move %s inside: %v", id, err)
		}
		if _, err := w.Send(sim.JoinHuddle(id, sid, "", now)); err != nil {
			t.Fatalf("JoinHuddle(%s, %s): %v", id, sid, err)
		}
	}
}

// startOutdoor puts the actors in one open-ground conversation, anchored where
// they stand (a fresh test actor is at the origin).
func startOutdoor(t *testing.T, w *sim.World, ids ...sim.ActorID) {
	t.Helper()
	if _, err := w.Send(sim.StartOutdoorHuddle(ids, sim.Position{}, 0, nil, time.Now().UTC())); err != nil {
		t.Fatalf("StartOutdoorHuddle: %v", err)
	}
}

// clearCycles drops whatever warrant cycles the joins opened, so each test opens
// exactly the cycles it means to.
func clearCycles(t *testing.T, w *sim.World) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for _, a := range world.Actors {
			a.WarrantedSince, a.WarrantDueAt, a.Warrants = nil, nil, nil
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("clear cycles: %v", err)
	}
}

// scopeDeferrals counts the actor's `deferred` records from the scope gate.
func scopeDeferrals(tel *recordingTelemetry, id sim.ActorID) int {
	n := 0
	for _, r := range tel.snapshot() {
		if r.Kind == "deferred" && r.ActorID == id && r.Detail["gate"] == "scope" {
			n++
		}
	}
	return n
}

// TestEvaluateReactors_ScopeGate_OneTurnPerConversation: two members of one
// conversation — indoors and outdoors — are never in flight together, even with
// free slots for both. The second runs once the first finishes, and its wait is
// logged once however many scans it spans.
func TestEvaluateReactors_ScopeGate_OneTurnPerConversation(t *testing.T) {
	for _, place := range []string{"indoors", "outdoors"} {
		t.Run(place, func(t *testing.T) {
			w, adm, tel, served := buildAdmissionWaitWorld(t, []sim.ActorID{"bea", "cal"})
			if place == "indoors" {
				addStructures(t, w, "tavern")
				joinAt(t, w, "tavern", "bea", "cal")
			} else {
				startOutdoor(t, w, "bea", "cal")
			}
			clearCycles(t, w)
			now := time.Now().UTC()
			openDueCycle(t, w, "bea", now, now)
			openDueCycle(t, w, "cal", now, now)

			for i := 0; i < 5; i++ {
				scanWithSlots(t, w, adm, 2, now)
				now = now.Add(time.Second)
			}
			if len(*served) != 1 {
				t.Fatalf("served with one conversation and 2 free slots = %v, want exactly one", *served)
			}
			first := (*served)[0]
			second := sim.ActorID("cal")
			if first == "cal" {
				second = "bea"
			}
			if got := scopeDeferrals(tel, second); got != 1 {
				t.Errorf("%s's scope deferrals over a 5-scan wait = %d, want 1", second, got)
			}

			finishTick(t, w, first)
			scanWithSlots(t, w, adm, 2, now)
			if got, want := fmt.Sprint(*served), fmt.Sprint([]sim.ActorID{first, second}); got != want {
				t.Errorf("served after the first turn finished = %s, want %s", got, want)
			}
		})
	}
}

// TestEvaluateReactors_ScopeGate_SeparateConversationsRunTogether: turns in two
// buildings, an outdoor conversation, and a villager in no conversation all go
// out in one scan.
func TestEvaluateReactors_ScopeGate_SeparateConversationsRunTogether(t *testing.T) {
	ids := []sim.ActorID{"bea", "cal", "dan", "eve"}
	w, adm, tel, served := buildAdmissionWaitWorld(t, ids)
	addStructures(t, w, "tavern", "smithy")
	joinAt(t, w, "tavern", "bea")
	joinAt(t, w, "smithy", "cal")
	startOutdoor(t, w, "dan")
	clearCycles(t, w)
	now := time.Now().UTC()
	for _, id := range ids {
		openDueCycle(t, w, id, now, now)
	}

	scanWithSlots(t, w, adm, len(ids), now)
	if len(*served) != len(ids) {
		t.Errorf("served = %v, want all of %v in one scan", *served, ids)
	}
	for _, id := range ids {
		if got := scopeDeferrals(tel, id); got != 0 {
			t.Errorf("%s scope deferrals = %d, want 0", id, got)
		}
	}
}

// TestEvaluateReactors_ScopeGate_UnhuddledInsideWaits: a villager standing in a
// building but not yet in its conversation would join it the moment they spoke,
// so they wait for a turn in flight there — and two such villagers wait for each
// other, so they cannot both greet a newcomer at once.
func TestEvaluateReactors_ScopeGate_UnhuddledInsideWaits(t *testing.T) {
	w, adm, _, served := buildAdmissionWaitWorld(t, []sim.ActorID{"bea", "cal", "dan"})
	addStructures(t, w, "tavern")
	joinAt(t, w, "tavern", "bea")
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["cal"].InsideStructureID = "tavern"
		world.Actors["dan"].InsideStructureID = "tavern"
		return nil, nil
	}}); err != nil {
		t.Fatalf("move inside: %v", err)
	}
	clearCycles(t, w)
	now := time.Now().UTC()

	// Bea's turn is in flight; Cal and Dan wait for it.
	openDueCycle(t, w, "bea", now, now)
	scanWithSlots(t, w, adm, 3, now)
	openDueCycle(t, w, "cal", now, now)
	openDueCycle(t, w, "dan", now, now)
	scanWithSlots(t, w, adm, 3, now.Add(time.Second))
	if got, want := fmt.Sprint(*served), "[bea]"; got != want {
		t.Fatalf("served while bea is in flight = %s, want %s", got, want)
	}

	// With Bea done, only one of the two unhuddled villagers goes.
	finishTick(t, w, "bea")
	scanWithSlots(t, w, adm, 3, now.Add(2*time.Second))
	if len(*served) != 2 {
		t.Errorf("served after bea finished = %v, want bea plus one of cal/dan", *served)
	}
}

// TestEvaluateReactors_ScopeGate_KeepsPlaceInLine: a villager held back by its
// conversation keeps its place in line, so when the turn ahead of it finishes it
// is served before newcomers that came due later.
func TestEvaluateReactors_ScopeGate_KeepsPlaceInLine(t *testing.T) {
	ids := []sim.ActorID{"bea", "cal"}
	for i := 0; i < 20; i++ {
		ids = append(ids, sim.ActorID(fmt.Sprintf("newcomer-%02d", i)))
	}
	w, adm, _, served := buildAdmissionWaitWorld(t, ids)
	addStructures(t, w, "tavern")
	joinAt(t, w, "tavern", "bea", "cal")
	clearCycles(t, w)
	now := time.Now().UTC()

	openDueCycle(t, w, "bea", now, now)
	scanWithSlots(t, w, adm, 1, now)
	openDueCycle(t, w, "cal", now, now)
	scanWithSlots(t, w, adm, 1, now.Add(time.Second)) // cal is held by the scope gate
	now = now.Add(2 * time.Second)
	for _, id := range ids[2:] {
		openDueCycle(t, w, id, now, now)
	}

	finishTick(t, w, "bea")
	scanWithSlots(t, w, adm, 1, now)
	if got, want := fmt.Sprint(*served), "[bea cal]"; got != want {
		t.Errorf("served = %s, want %s (cal ahead of the newcomers)", got, want)
	}
}

// TestEvaluateReactors_ScopeGate_GateChangeLogged: a wait that moves from one
// gate to the other logs each, so the telemetry shows why the turn was held.
func TestEvaluateReactors_ScopeGate_GateChangeLogged(t *testing.T) {
	w, adm, tel, _ := buildAdmissionWaitWorld(t, []sim.ActorID{"bea", "cal"})
	addStructures(t, w, "tavern")
	joinAt(t, w, "tavern", "bea", "cal")
	clearCycles(t, w)
	now := time.Now().UTC()

	openDueCycle(t, w, "bea", now, now)
	scanWithSlots(t, w, adm, 1, now)
	openDueCycle(t, w, "cal", now, now)
	scanWithSlots(t, w, adm, 1, now.Add(time.Second)) // scope
	finishTick(t, w, "bea")
	scanWithSlots(t, w, adm, 0, now.Add(2*time.Second)) // admission
	scanWithSlots(t, w, adm, 0, now.Add(3*time.Second)) // admission again: no new record

	if got := scopeDeferrals(tel, "cal"); got != 1 {
		t.Errorf("cal's scope deferrals = %d, want 1", got)
	}
	if got := admissionDeferrals(tel, "cal"); got != 1 {
		t.Errorf("cal's admission deferrals = %d, want 1", got)
	}
}

// TestEvaluateReactors_ScopeGate_LeftMidTurnStaysReserved: Bea's turn was queued
// in the Tavern conversation. She walks out before it completes, but her turn
// still answers that conversation, so Cal waits for it.
func TestEvaluateReactors_ScopeGate_LeftMidTurnStaysReserved(t *testing.T) {
	w, adm, _, served := buildAdmissionWaitWorld(t, []sim.ActorID{"bea", "cal"})
	addStructures(t, w, "tavern")
	joinAt(t, w, "tavern", "bea", "cal")
	clearCycles(t, w)
	now := time.Now().UTC()

	openDueCycle(t, w, "bea", now, now)
	scanWithSlots(t, w, adm, 2, now)
	if _, err := w.Send(sim.LeaveHuddle("bea", now)); err != nil {
		t.Fatalf("LeaveHuddle: %v", err)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["bea"].InsideStructureID = ""
		return nil, nil
	}}); err != nil {
		t.Fatalf("walk out: %v", err)
	}

	openDueCycle(t, w, "cal", now, now)
	scanWithSlots(t, w, adm, 2, now.Add(time.Second))
	if got, want := fmt.Sprint(*served), "[bea]"; got != want {
		t.Fatalf("served while bea's Tavern turn is in flight = %s, want %s", got, want)
	}
	finishTick(t, w, "bea")
	scanWithSlots(t, w, adm, 2, now.Add(2*time.Second))
	if got, want := fmt.Sprint(*served), "[bea cal]"; got != want {
		t.Errorf("served after bea's turn finished = %s, want %s", got, want)
	}
}

// TestEvaluateReactors_ScopeGate_WalkedInMidTurnHolds: Bea's turn was queued
// outdoors with no conversation; her walk carries her into the Tavern before it
// runs. Her prompt will be built in the Tavern, so Cal waits for it.
func TestEvaluateReactors_ScopeGate_WalkedInMidTurnHolds(t *testing.T) {
	w, adm, _, served := buildAdmissionWaitWorld(t, []sim.ActorID{"bea", "cal"})
	addStructures(t, w, "tavern")
	joinAt(t, w, "tavern", "cal")
	clearCycles(t, w)
	now := time.Now().UTC()

	openDueCycle(t, w, "bea", now, now)
	scanWithSlots(t, w, adm, 2, now)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["bea"].InsideStructureID = "tavern"
		return nil, nil
	}}); err != nil {
		t.Fatalf("walk in: %v", err)
	}

	openDueCycle(t, w, "cal", now, now)
	scanWithSlots(t, w, adm, 2, now.Add(time.Second))
	if got, want := fmt.Sprint(*served), "[bea]"; got != want {
		t.Errorf("served while bea's turn is in flight in the Tavern = %s, want %s", got, want)
	}
}

// TestEvaluateReactors_ScopeGate_StallPin: a customer standing at an open
// stall's loiter pin, not yet in a conversation, would join the keeper's
// conversation on speaking, so they wait for the keeper's turn. A villager off
// the pin is in no conversation and goes at once.
func TestEvaluateReactors_ScopeGate_StallPin(t *testing.T) {
	w, pin, stop := buildStallEncounterWorld(t, sim.StateIdle)
	defer stop()
	adm := &slotAdmission{}
	served := &[]sim.ActorID{}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Settings.ReactorEvaluatorCadence = time.Hour
		world.SetTickAdmissionController(adm)
		world.Actors["buyer2"].Pos = sim.TilePos{X: pin.X + 20, Y: pin.Y + 20} // well off the pin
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
	now := time.Now().UTC()

	openDueCycle(t, w, "keeper", now, now)
	scanWithSlots(t, w, adm, 3, now)
	openDueCycle(t, w, "buyer1", now, now)
	openDueCycle(t, w, "buyer2", now, now)
	scanWithSlots(t, w, adm, 3, now.Add(time.Second))
	if got, want := fmt.Sprint(*served), "[keeper buyer2]"; got != want {
		t.Errorf("served = %s, want %s (buyer1 at the pin waits for the keeper)", got, want)
	}
}

// claimFor sends ClaimTickScope for the actor's current attempt.
func claimFor(t *testing.T, w *sim.World, id sim.ActorID) sim.TickScopeClaim {
	t.Helper()
	v, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.Actors[id].TickAttemptID, nil
	}})
	if err != nil {
		t.Fatalf("read attempt: %v", err)
	}
	reply, err := w.Send(sim.ClaimTickScope(id, v.(sim.TickAttemptID)))
	if err != nil {
		t.Fatalf("ClaimTickScope(%s): %v", id, err)
	}
	return reply.(sim.TickScopeClaim)
}

// TestClaimTickScope: the prompt-build claim. Two turns queued in one
// conversation (Bea's walk carried her in after hers was queued) do not wait on
// each other at the claim — the first to build its prompt claims the
// conversation, the second is sent back while the first runs, and claims once
// it completes. A superseded attempt claims nothing.
func TestClaimTickScope(t *testing.T) {
	w, adm, _, served := buildAdmissionWaitWorld(t, []sim.ActorID{"bea", "cal"})
	addStructures(t, w, "tavern")
	joinAt(t, w, "tavern", "cal")
	clearCycles(t, w)
	now := time.Now().UTC()

	// Both queued: Bea from outdoors, Cal in the Tavern.
	openDueCycle(t, w, "bea", now, now)
	openDueCycle(t, w, "cal", now, now)
	scanWithSlots(t, w, adm, 2, now)
	if len(*served) != 2 {
		t.Fatalf("queued = %v, want both", *served)
	}
	joinAt(t, w, "tavern", "bea") // her walk carries her in while queued

	if c := claimFor(t, w, "cal"); c.Busy {
		t.Fatalf("cal's claim with no other claim in the Tavern was Busy")
	}
	if c := claimFor(t, w, "bea"); !c.Busy {
		t.Errorf("bea's claim while cal's turn holds the Tavern was not Busy")
	}
	finishTick(t, w, "cal")
	if c := claimFor(t, w, "bea"); c.Busy {
		t.Errorf("bea's claim after cal's turn finished was Busy")
	}

	// A superseded attempt claims nothing and is not Busy: the harness's own
	// stale check reports it.
	reply, err := w.Send(sim.ClaimTickScope("cal", "no-such-attempt"))
	if err != nil {
		t.Fatalf("ClaimTickScope: %v", err)
	}
	if reply.(sim.TickScopeClaim).Busy {
		t.Errorf("a superseded attempt's claim was Busy")
	}
}

// TestClaimTickScope_SnapshotIsTheClaimedView: the prompt is rendered from the
// snapshot the claim built in the same command, so a walk that lands right after
// the claim — Bea stepping into the Tavern while Cal's turn holds it — is not in
// the view the claim checked and returned. Reading the next published snapshot
// instead would show her inside a conversation the claim never checked.
func TestClaimTickScope_SnapshotIsTheClaimedView(t *testing.T) {
	w, adm, _, _ := buildAdmissionWaitWorld(t, []sim.ActorID{"bea"})
	addStructures(t, w, "tavern")
	now := time.Now().UTC()
	openDueCycle(t, w, "bea", now, now)
	scanWithSlots(t, w, adm, 1, now)

	claim := claimFor(t, w, "bea")
	if claim.Busy || claim.Snapshot == nil {
		t.Fatalf("claim = %+v, want a snapshot", claim)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["bea"].InsideStructureID = "tavern"
		return nil, nil
	}}); err != nil {
		t.Fatalf("walk in: %v", err)
	}

	if got := claim.Snapshot.Actors["bea"].InsideStructureID; got != "" {
		t.Errorf("claim snapshot shows bea inside %q; want her outdoors, as the claim saw her", got)
	}
	if got := w.Published().Actors["bea"].InsideStructureID; got != "tavern" {
		t.Errorf("published snapshot shows bea inside %q; want tavern (the walk landed)", got)
	}
	if !claim.Snapshot.Actors["bea"].TickInFlight {
		t.Errorf("claim snapshot does not show bea's turn in flight")
	}
}
