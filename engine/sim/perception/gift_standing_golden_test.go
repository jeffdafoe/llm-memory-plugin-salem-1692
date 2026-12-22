package perception

import (
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// gift_standing_golden_test.go — LLM-1417. A giver whose gift waits for an answer. The
// section names withdraw_pay, which handlers.gateTools offers off the same view. Being
// in the scenario list also puts this giver before the court (TestNoTradeToolIsNamedAtCourt),
// where the tool is withheld and the section must therefore be silent.

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "giver_waits_on_gift",
		summary: "LLM-1417: Joseph Scott has offered Lewis Walker a sack of flour and a flask of water, and Lewis has yet to " +
			"answer. The golden pins the section that tells him to wait, with the offer id that withdraw_pay needs.",
		build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			snap, joseph, _ := flourAndWaterGift(sim.PayTerminalStateDeclined)
			gift := snap.PayLedger[77]
			gift.State = sim.PayLedgerStatePending
			gift.ResolvedAt = gift.ExpiresAt // the zero time: it has not ended
			return snap, joseph, nil
		},
	})
}
