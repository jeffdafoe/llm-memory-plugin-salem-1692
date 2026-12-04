package perception

import (
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// quote_take_deposit_golden_test.go — LLM-1124. Elizabeth Ellis takes the smith's
// open quote for 3 shovels he has yet to make, with 5 of the 18 coins down. One
// golden for each side of the deal just struck: neither may read as paid in full.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "smith_quote_taken_with_deposit",
			summary: "LLM-1124: the smith's turn just after Elizabeth took his quote with a 5-coin deposit. The handover " +
				"line says what she paid and what is still to come, and does not tell him to hand over shovels he has " +
				"not made. The order book carries the same balance.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, smithID, _ := shovelQuoteTakenWithDeposit()
				return snap, smithID, []sim.WarrantMeta{{
					TriggerActorID: "elizabeth",
					Reason: sim.ServeHandoverWarrantReason{
						LedgerID: 16312, Buyer: "elizabeth", ItemKind: "shovel", Qty: 3,
						Amount: 18, Deposit: 5, ResolvedEventID: 9,
					},
					SourceEventID: 9,
				}}
			},
		},
		perceptionScenario{
			name: "buyer_took_quote_with_deposit",
			summary: "LLM-1124: Elizabeth's side of the same deal. The settled-offers line says she paid a 5-coin deposit, " +
				"not the 18-coin price, which agrees with the balance on the orders she is waiting on.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, _, buyerID := shovelQuoteTakenWithDeposit()
				return snap, buyerID, nil
			},
		},
	)
}

// shovelQuoteTakenWithDeposit is smithAndElizabethShovels two minutes after a
// quote take that put 5 of 18 coins down, with the accepted ledger entry the take
// leaves behind.
func shovelQuoteTakenWithDeposit() (*sim.Snapshot, sim.ActorID, sim.ActorID) {
	snap, smithID, _ := smithAndElizabethShovels(false, true)
	order := snap.Orders[16312]
	order.LedgerID = 16312
	order.Deposit = 5
	snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{
		16312: {
			ID: 16312, BuyerID: order.BuyerID, SellerID: smithID,
			ItemKind: "shovel", Qty: 3, Amount: 18, Deposit: 5,
			ConsumerIDs: order.ConsumerIDs,
			State:       sim.PayLedgerStateAccepted,
			CreatedAt:   order.CreatedAt,
			ResolvedAt:  order.CreatedAt,
		},
	}
	return snap, smithID, order.BuyerID
}
