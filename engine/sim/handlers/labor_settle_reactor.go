package handlers

import (
	"log"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// labor_settle_reactor.go — LLM-498. The LaborResolved(Completed) subscriber
// that surfaces a PAID labor settle to BOTH parties' next perception, the labor
// analog of production_cycle_reactor.go's completion beat.
//
// Why it exists: settleCompletedLabor transfers the reward at the completion
// sweep — mid-shift, with neither party's turn in flight — and until LLM-498
// nothing carried the outcome into perception. The salient facts it writes feed
// the consolidation layer, not the next turn; the only narration was the LLM-190
// shop-closed close-out, which fires solely when the employer is a keeper now
// off shift. Live trace (2026-07-19, Ellis Farm): the settle paid Abraham Warren
// in full, he then asked to "settle up", and Elizabeth Ellis — whose perception
// held ONLY his settle-up line — paid a second wage for the same job. Each side
// now gets a pre-rendered self-perception line (the ProductionDone posture):
// the worker reads the wage as received, the employer as already paid.
//
// The stiffed completion (FailedUnavailable with WorkPerformed=true) is NOT
// stamped by handleLaborSettledWarrants — "you've been paid, as agreed" must
// never render over an unpaid settle. It gets its own beat from
// handleLaborUnpaidWarrants below (LLM-1014). Declined/Expired terminals never
// had a payment to report.

// handleLaborSettledWarrants is the LaborResolved subscriber. Fires only on the
// Completed terminal — the one terminal where the reward actually transferred —
// and stamps LaborSettledWarrantReason on worker and employer, each with its
// own side's narration (names + exact quantities verbatim). The warrant's
// DedupDiscriminator is uint64(LaborID), so each party gets at most one settle
// beat per job even under a double registration.
func handleLaborSettledWarrants(w *sim.World, evt sim.Event) {
	res, ok := evt.(*sim.LaborResolved)
	if !ok || res.TerminalState != sim.LaborTerminalStateCompleted {
		return
	}
	nameOf := func(id sim.ActorID) string {
		if a := w.Actors[id]; a != nil {
			return a.DisplayName
		}
		return ""
	}
	now := time.Now().UTC()
	stamp := func(partyID, counterpartyID sim.ActorID, narration string) {
		party, ok := w.Actors[partyID]
		if !ok || party == nil {
			return
		}
		if party.Kind != sim.KindNPCStateful && party.Kind != sim.KindNPCShared {
			// A PC carries its continuity through the player and a decorative
			// actor never takes a turn — the labor-offer reactor's skip.
			return
		}
		meta := sim.WarrantMeta{
			TriggerActorID: counterpartyID,
			Force:          false,
			Reason: sim.LaborSettledWarrantReason{
				LaborID:       res.LaborID,
				Counterparty:  counterpartyID,
				NarrationText: narration,
			},
			SourceEventID: res.EventID(),
			RootEventID:   res.RootEventID(),
			SourceActorID: counterpartyID,
			HuddleID:      res.HuddleID,
			SceneID:       res.SceneID,
			OccurredAt:    res.At,
		}
		if _, err := sim.StampWarrant(partyID, meta, now).Fn(w); err != nil {
			log.Printf(
				"handlers: labor-settle-reactor StampWarrant for %q (labor %d, event %d): %v",
				partyID, res.LaborID, res.EventID(), err,
			)
		}
	}
	stamp(res.WorkerID, res.EmployerID,
		sim.LaborSettledWorkerNarration(nameOf(res.EmployerID), res.Reward, res.RewardItems))
	stamp(res.EmployerID, res.WorkerID,
		sim.LaborSettledEmployerNarration(nameOf(res.WorkerID), res.Reward, res.RewardItems))
}

// handleLaborUnpaidWarrants is the LaborResolved subscriber for an unpaid finish
// (LLM-1014): the employer could not pay the wage at the completion sweep. Before
// it, neither stateful party heard of it — the settle beat above skips this
// terminal, and the LLM-165 relationship facts persist only for a shared-VA
// party. Each party sim.LaborUnpaidNotices names gets a LaborUnpaidWarrantReason
// with its own line, so its next turn knows the job is over and the wage did not
// change hands.
//
// Delivery is the party's next eligible turn, if that comes before the warrant
// expires. A sleeping party keeps the warrant open (the reactor never interrupts
// sleep), but MaxWarrantAge can expire it on a long sleep. For a non-visitor
// party the labor_unpaid ring entry and durable row (cascade
// handleLaborUnpaidActionLog) still carry the line to its consolidation and day
// note, subject to the action log's usual best-effort durable write.
func handleLaborUnpaidWarrants(w *sim.World, evt sim.Event) {
	res, ok := evt.(*sim.LaborResolved)
	if !ok || !res.UnpaidFinish() {
		return
	}
	now := time.Now().UTC()
	for _, n := range sim.LaborUnpaidNotices(w, res) {
		party := w.Actors[n.PartyID]
		if party == nil || (party.Kind != sim.KindNPCStateful && party.Kind != sim.KindNPCShared) {
			// A PC carries its continuity through the player; a decorative never
			// takes a turn. Same skip as the settle beat.
			continue
		}
		meta := sim.WarrantMeta{
			TriggerActorID: n.CounterpartyID,
			Reason: sim.LaborUnpaidWarrantReason{
				LaborID:       res.LaborID,
				Counterparty:  n.CounterpartyID,
				NarrationText: n.Text,
			},
			SourceEventID: res.EventID(),
			RootEventID:   res.RootEventID(),
			SourceActorID: n.CounterpartyID,
			HuddleID:      res.HuddleID,
			SceneID:       res.SceneID,
			OccurredAt:    res.At,
		}
		if _, err := sim.StampWarrant(n.PartyID, meta, now).Fn(w); err != nil {
			log.Printf(
				"handlers: labor-unpaid StampWarrant for %q (labor %d, event %d): %v",
				n.PartyID, res.LaborID, res.EventID(), err,
			)
		}
	}
}
