package sim

import (
	"log"
	"math"
)

// Visitor spend budget (LLM-644). A traveler's buying power is what he
// ARRIVED with, not what the village has since paid him: SpendBudget seeds
// equal to the purse at spawn and only ever goes down as he pays coin out.
// Sales still credit Coins — those takings leave the map with him at
// despawn, which is what makes a forced-seller factor a net coin drain.
//
// Every door coin can leave an actor by must ask SpendableCoins and settle
// with drawVisitorSpend (see the VisitorState.SpendBudget doc). The doors:
//
//   - Pay (pay_commands.go) — bare transfer; gate + draw
//   - commitPayTransfer (pay_with_item_commands.go) — quote/deposit charge;
//     gated upstream by buyerCanAfford, draw at commit
//   - deliver_order balance (order_commands.go) — gate + draw
//   - lodging auto-renewal (lodger_rebook.go) — gate + draw
//   - labor settle (labor_settle.go) — gated at accept/settle via
//     employerCanCoverLaborReward → buyerCanAfford; draw at transfer. From the
//     hire until then the coins are held out of the budget (LLM-1588, below)
//   - order refund (order.go) — coin RETURNING to a visitor buyer restores
//     the budget it was drawn from (refundVisitorSpend)
//   - AdjustActorHoldings (holdings_commands.go) — operator fiat; a positive
//     coin delta raises the budget too, a debit needs nothing (SpendableCoins
//     min()s against the wallet)

// SpendableCoins is the coin this actor can actually put into a purchase
// right now — the single affordability figure every gate, steer, and
// perception line should quote. For a resident it is the wallet. For a
// visitor it is the smaller of wallet and remaining spend budget, so a
// factor flush with bale proceeds still reads as spent-out once his
// arrival purse is gone.
func (a *Actor) SpendableCoins() int {
	return a.VisitorState.spendable(a.Coins)
}

// SpendableCoins is the ActorSnapshot mirror of Actor.SpendableCoins, for
// perception and other read-path consumers working over a published
// snapshot. Same semantics; the VisitorState clone carries the budget.
func (a *ActorSnapshot) SpendableCoins() int {
	return a.VisitorState.spendable(a.Coins)
}

// spendable is what somebody with this visitor state, nil for a resident, can spend out of a
// wallet: no more than his budget, and nothing of the wages he has promised (LLM-1588). The
// promised coins are out of the budget already. They must stay out of the wallet's side too,
// because a wallet can fall below the budget: a payment that the court orders, or an
// operator's debit, takes coins and leaves the budget as it is.
func (vs *VisitorState) spendable(wallet int) int {
	if vs == nil {
		return wallet
	}
	if held := vs.promisedWages(); held > 0 {
		wallet = max(wallet-held, 0)
	}
	return min(vs.SpendBudget, wallet)
}

// promisedWages is the sum of the wages held.
func (vs *VisitorState) promisedWages() int {
	total := 0
	for _, held := range vs.WagesHeld {
		if held > math.MaxInt-total {
			return math.MaxInt
		}
		total += held
	}
	return total
}

// drawVisitorSpend records amount coins of visitor spending against the
// payer's budget. A no-op for residents. Clamps at 0 rather than erroring:
// the affordability gates upstream own rejection; by settle time the coin
// IS moving (a labor reward, a validated charge) and a stale budget must
// not be able to wedge a transfer that has already debited the wallet.
func drawVisitorSpend(a *Actor, amount int) {
	if a == nil || a.VisitorState == nil || amount <= 0 {
		return
	}
	if a.VisitorState.SpendBudget <= amount {
		a.VisitorState.SpendBudget = 0
		return
	}
	a.VisitorState.SpendBudget -= amount
}

// refundVisitorSpend restores budget for coin returned to a visitor buyer
// (an order refund). Bounded in practice by what the refunded charge drew;
// no cap is kept because the budget is a remaining-allowance counter, not
// a mirror of the seed purse. The addition saturates at MaxInt (code_review):
// the wallet credit is overflow-guarded by its caller, but this independent
// counter is not, and a wrapped-negative budget would read as spendable 0
// with a fat wallet — a silently frozen visitor.
func refundVisitorSpend(a *Actor, amount int) {
	if a == nil || a.VisitorState == nil || amount <= 0 {
		return
	}
	if a.VisitorState.SpendBudget > math.MaxInt-amount {
		a.VisitorState.SpendBudget = math.MaxInt
		return
	}
	a.VisitorState.SpendBudget += amount
}

// The wages a visitor has promised (LLM-1588). A hire is paid when the job ends, hours after
// it is agreed, and nothing else kept the coins for it: a trader hired Anne Walker for 8,
// spent his whole budget at the General Store within ten minutes, and could not pay her that
// evening with 51 coins of takings in his purse. So the wage comes out of the budget when the
// hire is agreed, and goes back in when the job ends, however it ends. The coins stay in his
// purse all the time. Goods promised as a wage are not held.
//
// VisitorState.WagesHeld keeps each hold under its job, so a hold is given back once and no
// more: releasing a job that holds nothing does nothing.

// holdVisitorWage sets the coin wage of an agreed hire aside. A no-op for a resident
// employer. The caller has checked that the employer can cover the reward.
// World-goroutine-only.
func holdVisitorWage(w *World, offer *LaborOffer) {
	employer := w.Actors[offer.EmployerID]
	if employer == nil || employer.VisitorState == nil || offer.Reward <= 0 {
		return
	}
	vs := employer.VisitorState
	if _, held := vs.WagesHeld[offer.ID]; held {
		return
	}
	if vs.WagesHeld == nil {
		vs.WagesHeld = make(map[LaborID]int)
	}
	vs.WagesHeld[offer.ID] = offer.Reward
	drawVisitorSpend(employer, offer.Reward)
}

// releaseVisitorWage puts what is held for one job back into the employer's budget.
func releaseVisitorWage(employer *Actor, id LaborID) {
	if employer == nil || employer.VisitorState == nil {
		return
	}
	held, ok := employer.VisitorState.WagesHeld[id]
	if !ok {
		return
	}
	delete(employer.VisitorState.WagesHeld, id)
	refundVisitorSpend(employer, held)
}

// releaseWagesOfLostJobsOnLoad gives back what is held for a job that did not come through a
// restart: rehydrateLaborContractsOnLoad drops a contract it cannot resume, and no sweep will
// ever end that job. Runs in FinalizeLoad after it, before any new job can take the same id.
func releaseWagesOfLostJobsOnLoad(w *World) {
	for id, a := range w.Actors {
		if a == nil || a.VisitorState == nil {
			continue
		}
		for laborID, held := range a.VisitorState.WagesHeld {
			offer := w.LaborLedger[laborID]
			if offer != nil && offer.EmployerID == id {
				continue
			}
			log.Printf("sim: visitor %q held %d coins for labor %d, which did not come through the restart — giving them back", id, held, laborID)
			releaseVisitorWage(a, laborID)
		}
	}
}

// PromisedWages is how many coins the visitor is keeping for hires he has agreed to: in his
// purse, not his to spend, and not takings. 0 for a resident.
func (a *ActorSnapshot) PromisedWages() int {
	if a.VisitorState == nil {
		return 0
	}
	return a.VisitorState.promisedWages()
}
