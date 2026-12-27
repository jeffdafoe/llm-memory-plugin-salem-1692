package sim

import (
	"fmt"
	"log"
	"maps"
	"math"
	"slices"
)

// Visitor spend budget (LLM-644). A traveler's buying power is what he
// ARRIVED with, not what the village has since paid him: SpendBudget seeds
// equal to the purse at spawn and only ever goes down as he pays coin out.
// Sales still credit Coins — those takings leave the map with him at
// despawn, which is what makes a forced-seller factor a net coin drain.
//
// The first visitorBoardCoins of that budget are kept for bed and board (LLM-1597,
// VisitorState.KeptForBoard), so a caller also says what the coins are for (CoinUse).
//
// Every door coin can leave an actor by must ask SpendableCoins and settle
// with drawVisitorSpend (see the VisitorState.SpendBudget doc). The doors:
//
//   - Pay (pay_commands.go) — bare transfer; gate + draw, as goods: what it is
//     for is only in the payer's words
//   - commitPayTransfer (pay_with_item_commands.go) — quote/deposit charge;
//     gated upstream by buyerCanAfford, draw at commit; entryCoinUse says which
//   - deliver_order balance (order_commands.go) — gate + draw (orderCoinUse)
//   - the wright's balance (wright_service.go) — takes what there is, as goods
//   - lodging auto-renewal (lodger_rebook.go) — gate + draw, as board
//   - labor settle (labor_settle.go) — gated at accept/settle via
//     employerCanCoverLaborReward → buyerCanAfford; draw at transfer, as goods.
//     From the hire until then the coins are held out of the budget (LLM-1588, below)
//   - pay_wage (wage_debt.go) — gate only: a traveler never has a wage debt
//   - the carter's buy leg (carter.go) — caps the lot at the figure + draw, as goods
//   - order refund (order.go) — coin RETURNING to a visitor buyer restores
//     the budget it was drawn from (refundVisitorSpend)
//   - AdjustActorHoldings (holdings_commands.go) — operator fiat; a positive
//     coin delta raises the budget too, and not the part kept for bed and board;
//     a debit needs nothing (SpendableCoins min()s against the wallet)
//
// A payment that the court orders (court.go) asks none of this: it comes out of the wallet.

// visitorBoardCoins is how much of his arrival purse a visitor keeps for bed and board, all
// of it when he comes with less. A room is 4, a stew and ale 7 to 10, a morning porridge
// about 5. Before this Master Whitcombe the carter spent his last 20 coins on cheese and
// meat to take away, and could not pay for his supper. The carter's purse and route are
// planned with the same 20 (planCarterRoute, dueCarter), so it is one constant.
const visitorBoardCoins = 20

// CoinUse is what coins are to be spent on, as far as a visitor's purse goes. For everybody
// else both uses give the same figure.
type CoinUse string

const (
	// CoinForBoard is a room, or food and drink that he has on the spot himself.
	CoinForBoard CoinUse = "board"
	// CoinForGoods is everything else: goods, food to carry off, a treat for somebody, a
	// service, a wage, and a payment for nothing the engine knows of.
	CoinForGoods CoinUse = "goods"
)

// SaleCoinUse says which coins of a visiting buyer a sale is paid from. The whole price is one
// or the other, because a lot of several goods has no price for each: it is bed and board only
// when every line of it is, and one skirt in the lot makes it goods.
//
// needs are the buyer's own. Of food that he has on the spot he eats no more than they can
// take, line after line, and the rest goes into his pack (deliverBundleLines), so a lot with
// units left over is food to carry off, whatever the offer calls it.
func SaleCoinUse(kinds map[ItemKind]*ItemKindDef, needs map[NeedKey]int, buyer ActorID, lines []QuoteLine, consumeNow bool, consumers []ActorID) CoinUse {
	if len(lines) == 0 || slices.ContainsFunc(consumers, func(id ActorID) bool { return id != buyer }) {
		return CoinForGoods
	}
	left := make(map[NeedKey]int, len(needs)) // what is still to be eased after each line
	maps.Copy(left, needs)
	for _, ln := range lines {
		def := kinds[ln.ItemKind]
		switch {
		case def == nil:
			return CoinForGoods
		case def.HasCapability("lodging"):
		case !consumeNow || !def.Consumable() || unitsNeedsAbsorb(left, def, ln.Qty) < ln.Qty:
			return CoinForGoods
		default:
			for _, s := range def.Satisfies {
				if s.Immediate > 0 {
					left[s.Attribute] = ClampNeed(left[s.Attribute] - s.Immediate*ln.Qty)
				}
			}
		}
	}
	return CoinForBoard
}

// entryCoinUse is SaleCoinUse for an offer in the pay ledger.
func entryCoinUse(w *World, buyer *Actor, entry *PayLedgerEntry) CoinUse {
	return SaleCoinUse(w.ItemKinds, buyer.Needs, buyer.ID, entry.SaleLines(), entry.ConsumeNow, entry.ConsumerIDs)
}

// orderCoinUse is the use of what is still to be paid on an order. An order is for a room or
// for goods to be handed over later: a meal on the spot makes none.
func orderCoinUse(w *World, o *Order) CoinUse {
	if itemHasCapability(w, o.Item, "lodging") {
		return CoinForBoard
	}
	return CoinForGoods
}

// SpendableCoins is the coin this actor can actually put into a purchase
// right now — the single affordability figure every gate, steer, and
// perception line should quote. For a resident it is the wallet. For a
// visitor it is the smaller of wallet and remaining spend budget, so a
// factor flush with bale proceeds still reads as spent-out once his
// arrival purse is gone — and less what he keeps for bed and board, unless
// use is that.
func (a *Actor) SpendableCoins(use CoinUse) int {
	return a.VisitorState.spendable(a.Coins, use)
}

// SpendableCoins is the ActorSnapshot mirror of Actor.SpendableCoins, for
// perception and other read-path consumers working over a published
// snapshot. Same semantics; the VisitorState clone carries the budget.
func (a *ActorSnapshot) SpendableCoins(use CoinUse) int {
	return a.VisitorState.spendable(a.Coins, use)
}

// KeptForBoard is how many of the coins in his purse a visitor can put into bed and board and
// into nothing else. 0 for a resident.
func (a *ActorSnapshot) KeptForBoard() int {
	return a.SpendableCoins(CoinForBoard) - a.SpendableCoins(CoinForGoods)
}

// keptForBoardNote ends a refusal of a visitor who has coins, but not for this. Empty for
// anybody else, and for bed and board itself.
func keptForBoardNote(a *Actor, use CoinUse) string {
	kept := a.SpendableCoins(CoinForBoard) - a.SpendableCoins(use)
	if kept <= 0 {
		return ""
	}
	return fmt.Sprintf(" The %s you keep for bed and board will pay only for a room, or for what you eat and drink here yourself.", coinsPhrase(kept))
}

// eatHereNote tells a visitor who asked for food to carry off, and has not the coin for that,
// that his bed-and-board coins would pay for the same food eaten here. Empty when they would
// not. quoteTake is a take of a seller's lot of several goods, whose terms are the seller's.
func eatHereNote(w *World, buyer *Actor, entry *PayLedgerEntry, charge int) string {
	if entry.ConsumeNow || (entry.QuoteID != 0 && len(entry.Lines) > 1) {
		return ""
	}
	use := SaleCoinUse(w.ItemKinds, buyer.Needs, buyer.ID, entry.SaleLines(), true, entry.ConsumerIDs)
	if use != CoinForBoard || buyer.SpendableCoins(CoinForBoard) < charge {
		return ""
	}
	return " To have it here, make the same call with consume_now true."
}

// spendable is what somebody with this visitor state, nil for a resident, can spend out of a
// wallet: no more than his budget, and nothing of the wages he has promised (LLM-1588). The
// promised coins are out of the budget already. They must stay out of the wallet's side too,
// because a wallet can fall below the budget: a payment that the court orders, or an
// operator's debit, takes coins and leaves the budget as it is. A wallet short in that way
// is short for goods first: what is left of it is his bed and board.
func (vs *VisitorState) spendable(wallet int, use CoinUse) int {
	if vs == nil {
		return wallet
	}
	if held := vs.promisedWages(); held > 0 {
		wallet = max(wallet-held, 0)
	}
	coins := min(vs.SpendBudget, wallet)
	if use == CoinForBoard {
		return coins
	}
	return max(coins-vs.KeptForBoard, 0)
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
//
// Bed and board comes out of the kept coins first, and out of the rest when they are gone
// (LLM-1597). The other way round, a man who had paid for his room and his supper would still
// have 20 coins locked, for a second one.
func drawVisitorSpend(a *Actor, amount int, use CoinUse) {
	if a == nil || a.VisitorState == nil || amount <= 0 {
		return
	}
	vs := a.VisitorState
	vs.SpendBudget = max(vs.SpendBudget-amount, 0)
	if use == CoinForBoard {
		vs.KeptForBoard = max(vs.KeptForBoard-amount, 0)
	}
	vs.KeptForBoard = min(vs.KeptForBoard, vs.SpendBudget) // a part of the budget, always
}

// refundVisitorSpend restores budget for coin returned to a visitor buyer
// (an order refund). Bounded in practice by what the refunded charge drew;
// no cap is kept because the budget is a remaining-allowance counter, not
// a mirror of the seed purse. The addition saturates at MaxInt (code_review):
// the wallet credit is overflow-guarded by its caller, but this independent
// counter is not, and a wrapped-negative budget would read as spendable 0
// with a fat wallet — a silently frozen visitor.
//
// None of it is kept for bed and board (LLM-1597). A refund is for goods never made, which
// took none of those coins. The one board payment that an order holds is a room booked ahead,
// and that order lapses after the traveler has left.
func refundVisitorSpend(a *Actor, amount int) {
	if a == nil || a.VisitorState == nil || amount <= 0 {
		return
	}
	vs := a.VisitorState
	if vs.SpendBudget > math.MaxInt-amount {
		vs.SpendBudget = math.MaxInt
		return
	}
	vs.SpendBudget += amount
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
	drawVisitorSpend(employer, offer.Reward, CoinForGoods)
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
