package perception

import (
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// quote_take_paid_ahead_golden_test.go — LLM-1183. A buyer takes a quote and pays the
// whole price for something the seller still owes: a good he has yet to make, or
// a wright's work done later on site. The handover line must not ask him to hand
// anything over, and must agree with his orders in the same prompt.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "smith_quote_taken_in_full",
			summary: "LLM-1183: the smith's turn just after Elizabeth took his quote for 3 shovels he has yet to make and paid " +
				"all 18 coins. The handover line says they were paid for in advance, which agrees with '## Orders to deliver'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, smithID, _ := smithAndElizabethShovels(false, true)
				return snap, smithID, []sim.WarrantMeta{{
					TriggerActorID: "elizabeth",
					Reason: sim.ServeHandoverWarrantReason{
						LedgerID: 16312, Buyer: "elizabeth", ItemKind: "shovel", Qty: 3,
						Amount: 18, PaidAhead: true, ResolvedEventID: 9,
					},
					SourceEventID: 9,
				}}
			},
		},
		perceptionScenario{
			name: "wright_quote_taken_in_full",
			summary: "LLM-1183: Lewis's turn just after Ezekiel took his quote to mend the Blacksmith and paid all 16 coins. " +
				"The work is still to do, so the handover line says it was paid for in advance, which agrees with his rounds.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := wrightVillageBase(200, 0)
				bookWright(snap, 51, sim.BusinessRepairKind, 16, 0)
				huddleUp(snap)
				return snap, "lewis", []sim.WarrantMeta{{
					TriggerActorID: "ezekiel",
					Reason: sim.ServeHandoverWarrantReason{
						LedgerID: 51, Buyer: "ezekiel", ItemKind: sim.BusinessRepairKind, Qty: 1,
						Amount: 16, PaidAhead: true, ResolvedEventID: 9,
					},
					SourceEventID: 9,
				}}
			},
		},
	)
}
