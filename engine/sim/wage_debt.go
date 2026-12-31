package sim

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"time"
)

// wage_debt.go — LLM-1536: a wage that an employer could not pay when the job ended, and
// how it is paid afterwards.
//
// A finished job settles all or nothing (settleCompletedLabor). Until this file nothing kept
// what stayed unpaid, and no tool of a villager moves plain coins (LLM-726). Malcolm Reid was
// one coin short, sold his iron nine minutes later, said "here it comes now, counted into
// your palm", and no coin moved. Both believed that it had, and the Magistrate had to order
// the whole wage.
//
// So the engine keeps the debt, both sides read of it until it is paid, and the employer has
// a tool for it (pay_wage) while the worker is in his conversation. The old pay tool settled
// debts that villagers only remembered. This one pays only a debt that the engine recorded,
// and never more than is left of it.

// WageDebt is what an employer still owes for one finished job. It is there until nothing is
// left of it, and has no time limit.
type WageDebt struct {
	LaborID    LaborID
	EmployerID ActorID
	WorkerID   ActorID
	Coins      int
	Goods      []ItemKindQty // one line for each kind, each with a quantity above zero
	Since      time.Time     // when the job ended, to the microsecond, as the table keeps it
}

// Clone copies the debt with its goods.
func (d *WageDebt) Clone() *WageDebt {
	if d == nil {
		return nil
	}
	cp := *d
	cp.Goods = cloneItemKindQtys(d.Goods)
	return &cp
}

func (d *WageDebt) paid() bool { return d.Coins <= 0 && len(d.Goods) == 0 }

// owedQty is how many of a good are left to hand over.
func (d *WageDebt) owedQty(kind ItemKind) int {
	for _, g := range d.Goods {
		if g.Kind == kind {
			return g.Qty
		}
	}
	return 0
}

// take lowers the debt by what was handed over. The caller has checked that it is owed.
func (d *WageDebt) take(coins int, goods []ItemKindQty) {
	d.Coins -= coins
	handed := make(map[ItemKind]int, len(goods))
	for _, g := range goods {
		handed[g.Kind] += g.Qty
	}
	var left []ItemKindQty
	for _, g := range d.Goods {
		if g.Qty -= handed[g.Kind]; g.Qty > 0 {
			left = append(left, g)
		}
	}
	d.Goods = left
}

// cloneWageDebts copies the map for a snapshot or a checkpoint. nil for no debts.
func cloneWageDebts(in map[LaborID]*WageDebt) map[LaborID]*WageDebt {
	if len(in) == 0 {
		return nil
	}
	out := make(map[LaborID]*WageDebt, len(in))
	for id, d := range in {
		if d != nil {
			out[id] = d.Clone()
		}
	}
	return out
}

// SortedWageDebts lists the debts that match, the oldest first.
func SortedWageDebts(debts map[LaborID]*WageDebt, match func(*WageDebt) bool) []*WageDebt {
	var out []*WageDebt
	for _, d := range debts {
		if d != nil && match(d) {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Since.Equal(out[j].Since) {
			return out[i].Since.Before(out[j].Since)
		}
		return out[i].LaborID < out[j].LaborID
	})
	return out
}

// openWageDebt records the wage of a finished job that the employer could not cover. Called
// by settleCompletedLabor, which has just found the job unpayable.
//
// No debt when a party is gone, or when the employer could cover the wage (the worker's purse
// or pack was full). None with a traveler, who leaves the village and is not there to pay.
// None for a player, who has no such tool; no player can take a worker on today.
func openWageDebt(w *World, offer *LaborOffer, now time.Time) {
	employer, worker := w.Actors[offer.EmployerID], w.Actors[offer.WorkerID]
	if employer == nil || worker == nil || employer.Kind == KindPC ||
		isVisitorParty(w, employer.ID) || isVisitorParty(w, worker.ID) ||
		employerCanCoverLaborReward(w, employer, offer) {
		return
	}
	d := &WageDebt{
		LaborID:    offer.ID,
		EmployerID: employer.ID,
		WorkerID:   worker.ID,
		Coins:      offer.Reward,
		Goods:      cloneItemKindQtys(offer.RewardItems),
		Since:      now.Truncate(time.Microsecond),
	}
	if d.paid() {
		return // a job for nothing
	}
	if w.WageDebts == nil {
		w.WageDebts = make(map[LaborID]*WageDebt)
	}
	w.WageDebts[offer.ID] = d
}

// WageDebtsBetween lists what employer owes worker, the oldest first.
func (w *World) WageDebtsBetween(employer, worker ActorID) []*WageDebt {
	return SortedWageDebts(w.WageDebts, func(d *WageDebt) bool {
		return d.EmployerID == employer && d.WorkerID == worker
	})
}

// wageGoodsToSpare is how many of an owed good the employer can hand over: what a wage may be
// paid from (employerCanCoverLaborReward), so not his makings, nor what a buyer has paid for.
func wageGoodsToSpare(kinds map[ItemKind]*ItemKindDef, recipes map[ItemKind]*ItemRecipe, h BarterHolder, d *WageDebt) bool {
	if len(d.Goods) == 0 {
		return false
	}
	spokenFor := SpokenFor(kinds, recipes, h)
	for _, g := range d.Goods {
		if SpareQty(h.Inventory, spokenFor, g.Kind) > 0 {
			return true
		}
	}
	return false
}

// WagePaymentPossible reports whether the employer holds any of what he owes. The prompt asks
// it, for the line that names pay_wage and for the tool itself. PayWage asks the same two
// questions, coins to spend and goods to spare, of the sum it is given.
func WagePaymentPossible(kinds map[ItemKind]*ItemKindDef, recipes map[ItemKind]*ItemRecipe, h BarterHolder, spendable int, d *WageDebt) bool {
	return (d.Coins > 0 && spendable > 0) || wageGoodsToSpare(kinds, recipes, h, d)
}

// WagePayment is the part of a Paid event that only a late wage has.
type WagePayment struct {
	LaborID LaborID
	Goods   []ItemKindQty // handed over with the coins, or in their place
	Payment string        // what was handed over, in words
	Left    string        // what is still owed, in words; "" when the wage is paid in full
}

// WagePaidResult is PayWage's value.
type WagePaidResult struct {
	WorkerName string
	Payment    string
	Left       string // "" when nothing is owed any more
	Announced  bool
	SayRefused string
}

// PayWage returns the Command for an employer to hand over all or part of a wage that he owes
// (LLM-1536). The coins and goods come out of one recorded debt and are never more than is
// left of it. The two must be together. say is spoken after the coins have moved, and the
// payment stands when the words are refused (SpeakAlongside).
func PayWage(employerID ActorID, laborID LaborID, coins int, goods []PayItemInput, say string, hasNewNews bool, at time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			employer := w.Actors[employerID]
			if employer == nil {
				return nil, fmt.Errorf("PayWage: employer %q not in world", employerID)
			}
			d := w.WageDebts[laborID]
			if d == nil || d.EmployerID != employerID {
				return nil, fmt.Errorf("pay_wage: you owe no wage with the id %d — re-check the labor_id.", laborID)
			}
			worker := w.Actors[d.WorkerID]
			name := actorDisplayName(w, d.WorkerID)
			if employer.MoveIntent != nil {
				return nil, errors.New("pay_wage: you are walking — pay the wage when you stand with them.")
			}
			if answersCourt(w, employer, at) {
				return nil, errors.New("pay_wage: you are answering the Magistrate's court — pay the wage afterwards.")
			}
			if worker == nil || employer.CurrentHuddleID == "" || worker.CurrentHuddleID != employer.CurrentHuddleID {
				return nil, fmt.Errorf("pay_wage: %s is not in your conversation — a wage is paid into their hand, when you are together.", name)
			}
			owed := formatPayment(w.ItemKinds, d.Coins, d.Goods)
			items, err := resolvePayItems(w, employerID, "pay_wage", goods)
			if err != nil {
				return nil, err
			}
			if coins < 0 {
				return nil, fmt.Errorf("pay_wage: amount must be 0 or more (got %d)", coins)
			}
			if coins == 0 && len(items) == 0 {
				return nil, fmt.Errorf("pay_wage: say how much you hand over — you owe %s %s.", name, owed)
			}
			if coins > d.Coins {
				return nil, fmt.Errorf("pay_wage: that is more than the wage — you owe %s %s.", name, owed)
			}
			for _, it := range items {
				if it.Qty > d.owedQty(it.Kind) {
					return nil, fmt.Errorf("pay_wage: %s is not what you owe — you owe %s %s.",
						inputCountPhrase(w, it.Kind, it.Qty), name, owed)
				}
			}
			if !buyerCanAfford(employer, coins, CoinForGoods) {
				return nil, fmt.Errorf("pay_wage: you have only %s — hand over what you have, and the rest stays owed.", coinsPhrase(employer.SpendableCoins(CoinForGoods)))
			}
			if short := spokenForShortfall(w, employer, items); len(short) > 0 {
				return nil, fmt.Errorf("pay_wage: you cannot spare %s — hand over what you can, and the rest stays owed.",
					formatPayment(w.ItemKinds, 0, short))
			}
			if worker.Coins > math.MaxInt-coins {
				return nil, fmt.Errorf("pay_wage: %s cannot take more coins", name)
			}
			for _, it := range items {
				if worker.Inventory[it.Kind] > math.MaxInt-it.Qty {
					return nil, fmt.Errorf("pay_wage: %s cannot take more goods", name)
				}
			}

			// Everything is checked, so nothing below can stop halfway.
			employer.Coins -= coins
			worker.Coins += coins
			for _, it := range items {
				lot, _ := employer.Goods.Take(it.Kind, it.Qty)
				worker.Goods.Put(lot)
			}
			d.take(coins, items)
			left := ""
			if d.paid() {
				delete(w.WageDebts, laborID)
			} else {
				left = formatPayment(w.ItemKinds, d.Coins, d.Goods)
			}
			payment := formatPayment(w.ItemKinds, coins, items)

			w.emit(&Paid{
				BuyerID:  employerID,
				SellerID: worker.ID,
				Amount:   coins,
				ForText:  wagePaidFor(left),
				At:       at,
				Wage:     &WagePayment{LaborID: laborID, Goods: cloneItemKindQtys(items), Payment: payment, Left: left},
			})
			touchHuddleProgress(w, employer.CurrentHuddleID, at)

			employerFact, workerFact := wagePaidFacts(w.ItemKinds, employer.DisplayName, worker.DisplayName, coins, items, d)
			if _, err := RecordInteraction(employerID, worker.ID, InteractionPaid, employerFact, at).Fn(w); err != nil {
				log.Printf("sim.PayWage: RecordInteraction %q→%q: %v", employerID, worker.ID, err)
			}
			if _, err := RecordInteraction(worker.ID, employerID, InteractionPaidBy, workerFact, at).Fn(w); err != nil {
				log.Printf("sim.PayWage: RecordInteraction %q→%q: %v", worker.ID, employerID, err)
			}

			res := WagePaidResult{WorkerName: name, Payment: payment, Left: left}
			if say != "" {
				res.Announced, res.SayRefused = SpeakAlongside(w, employerID, say, name, hasNewNews, at,
					fmt.Sprintf("pay_wage paid on labor %d", laborID))
			}
			return res, nil
		},
	}
}

// wagePaidFor is what a late payment was for, as the records and the talk panel say it after
// "paid 5 coins for".
func wagePaidFor(left string) string {
	if left == "" {
		return "wages owed for work, now paid in full"
	}
	return "wages owed for work, with " + left + " still to pay"
}

// wagePaidFacts is what the two remember of each other. d is the debt after the payment.
func wagePaidFacts(kinds map[ItemKind]*ItemKindDef, employerName, workerName string, coins int, goods []ItemKindQty, d *WageDebt) (employerFact, workerFact string) {
	facts := func(most int) (string, string) {
		payment := formatPaymentNaming(kinds, coins, goods, most)
		if d.paid() {
			return fmt.Sprintf("I paid %s %s that I owed for work. Nothing is owed on it any more.", workerName, payment),
				fmt.Sprintf("%s paid me %s that was owed for my work. Nothing is owed on it any more.", employerName, payment)
		}
		left := formatPaymentNaming(kinds, d.Coins, d.Goods, most)
		return fmt.Sprintf("I paid %s %s of the wage I owed. I still owe %s.", workerName, payment, left),
			fmt.Sprintf("%s paid me %s of the wage I was owed. I am still owed %s.", employerName, payment, left)
	}
	most := mostNamedGoods(func(most int) bool {
		a, b := facts(most)
		return fitsFact(a) && fitsFact(b)
	})
	return facts(most)
}

// LateWageSettledNarration is the worker's line for a payment on an unpaid wage.
func LateWageSettledNarration(employerName, payment, left string) string {
	if employerName == "" {
		employerName = "Your employer"
	}
	if left == "" {
		return fmt.Sprintf("%s paid you the %s still owed for your work. Nothing is owed on it any more.", employerName, payment)
	}
	return fmt.Sprintf("%s paid you %s of the wage owed for your work. You are still owed %s.", employerName, payment, left)
}

// rehydrateWageDebtsOnLoad loads the unpaid wages. A debt with a party that is gone, or with
// nothing left to pay, is dropped with a log line: nobody can pay it. After the actors.
//
// The job numbers go on above the highest one that is saved. A debt can be older than every
// saved contract, and a new job with its number would take its place in the map. So this
// raises the counter too, as rehydrateLaborContractsOnLoad does.
func (w *World) rehydrateWageDebtsOnLoad(ctx context.Context) error {
	if w.repo.WageDebts == nil {
		return nil // a repo without the tier (tests) has no saved debts
	}
	debts, err := w.repo.WageDebts.LoadAll(ctx)
	if err != nil {
		return err
	}
	w.WageDebts = make(map[LaborID]*WageDebt, len(debts))
	for _, d := range debts {
		if uint64(d.LaborID) > w.laborLedgerSeq {
			w.laborLedgerSeq = uint64(d.LaborID)
		}
		if w.hereOrHeld(d.EmployerID) == nil || w.hereOrHeld(d.WorkerID) == nil || d.Coins < 0 || d.paid() {
			log.Printf("sim: dropping the saved wage debt of labor %d (%q owes %q %d coins and %v): a party is gone, or nothing is owed", d.LaborID, d.EmployerID, d.WorkerID, d.Coins, d.Goods)
			continue
		}
		w.WageDebts[d.LaborID] = d.Clone()
	}
	return nil
}
