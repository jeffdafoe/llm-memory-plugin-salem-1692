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
// never render over an unpaid settle. It gets its own change notice from
// handleLaborUnpaidNotices below (LLM-1014, delivered through LLM-1012's inbox). Declined/Expired terminals never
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
		sim.LaborSettledWorkerNarration(w, nameOf(res.EmployerID), res.Reward, res.RewardItems))
	stamp(res.EmployerID, res.WorkerID,
		sim.LaborSettledEmployerNarration(w, nameOf(res.WorkerID), res.Reward, res.RewardItems))
}

// handleLaborUnpaidNotices is the LaborResolved subscriber for an unpaid finish
// (LLM-1014): the employer could not pay the wage at the completion sweep. Before
// it, neither stateful party heard of it — the settle beat above skips this
// terminal, and the LLM-165 relationship facts persist only for a shared-VA
// party. Each party sim.LaborUnpaidNotices names gets a change notice
// (LLM-1012) with its own line, so a turn it takes next — after a night's sleep
// too — knows the job is over and the wage did not change hands.
//
// A notice, not a warrant: the sweep often ends a job while a party sleeps, and
// a sleeper's warrant ages out after MaxWarrantAge, while a notice waits for the
// party's next answering turn. The labor_unpaid ring entry and durable row
// (cascade handleLaborUnpaidActionLog) still carry the line to consolidation and
// the day note. sim.RecordLaborUnpaidNotices does the recording.
func handleLaborUnpaidNotices(w *sim.World, evt sim.Event) {
	res, ok := evt.(*sim.LaborResolved)
	if !ok || !res.UnpaidFinish() {
		return
	}
	sim.RecordLaborUnpaidNotices(w, res)
}

// handleLaborLapseNotices is the LaborResolved subscriber for a promised job that never
// began (LLM-1352). A notice, for handleLaborUnpaidNotices' reason: the one who stayed away
// may be asleep.
func handleLaborLapseNotices(w *sim.World, evt sim.Event) {
	if res, ok := evt.(*sim.LaborResolved); ok {
		sim.RecordLaborLapseNotices(w, res)
	}
}
