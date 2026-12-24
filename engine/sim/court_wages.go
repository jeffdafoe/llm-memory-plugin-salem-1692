package sim

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// court_wages.go — LLM-1536: the court and the wages that went unpaid when a job ended
// (wage_debt.go). An employer can pay such a wage afterwards, in full or in part, so the
// Magistrate must see what is left of it, and a payment that he orders for it must lower it.
// Else the employer pays the same wage twice, once in court and once with pay_wage.

// courtUnpaidWagesText is the wages still unpaid between two villagers, both ways, for the
// read of the two. "" when there are none. It stands after the open orders.
func courtUnpaidWagesText(w *World, a, b ActorID, loc *time.Location) string {
	debts := SortedWageDebts(w.WageDebts, func(d *WageDebt) bool {
		return (d.EmployerID == a && d.WorkerID == b) || (d.EmployerID == b && d.WorkerID == a)
	})
	if len(debts) == 0 {
		return ""
	}
	lines := make([]string, 0, len(debts))
	for _, d := range debts {
		employer, worker := actorDisplayName(w, d.EmployerID), actorDisplayName(w, d.WorkerID)
		lines = append(lines, fmt.Sprintf(
			"- Wage %d. %s still owes %s %s for work that ended on %s. What was paid on it since is already taken off. When a ruling that %s pay %s is for this wage, name %d in settles_wages.",
			d.LaborID, employer, worker, formatPayment(w.ItemKinds, d.Coins, d.Goods), d.Since.In(loc).Format("Jan 2, 3:04 PM"), employer, worker, d.LaborID))
	}
	return "\n\nWages still unpaid between them now:\n" + strings.Join(lines, "\n")
}

// courtWagesToSettle checks the unpaid wages that a pay ruling settles. The magistrate must
// say whether the payment is for one, when the payer owes the payee any: a payment for a
// broken shovel leaves the wage as it was, and only he knows which it is.
//
// A recovered ruling settles what the record says. A wage that is no longer owed was paid
// another way since, so the case is left for the operator, as with an order.
func courtWagesToSettle(w *World, r CourtRuling, payer, payee CourtParty) ([]LaborID, error) {
	owed := w.WageDebtsBetween(payer.ActorID, payee.ActorID)
	isOwed := func(id LaborID) bool {
		return slices.ContainsFunc(owed, func(d *WageDebt) bool { return d.LaborID == id })
	}
	if r.Recovered {
		for _, id := range r.RecoveredSettledWages {
			if !isOwed(id) {
				return nil, fmt.Errorf("court: the recorded ruling settled wage %d, which %s no longer owes %s; left for the operator", id, payer.Name, payee.Name)
			}
		}
		return append([]LaborID(nil), r.RecoveredSettledWages...), nil
	}
	if r.SettlesWages == nil && len(owed) > 0 {
		var list []string
		for _, d := range owed {
			list = append(list, fmt.Sprintf("wage %d, %s", d.LaborID, formatPayment(w.ItemKinds, d.Coins, d.Goods)))
		}
		return nil, ModelFacingError{Msg: fmt.Sprintf(
			"%s still owes %s for finished work: %s. Say in settles_wages which of these the payment is for, or give an empty list when it is for something else.",
			payer.Name, payee.Name, strings.Join(list, "; "))}
	}
	var out []LaborID
	for _, id := range r.SettlesWages {
		if !isOwed(id) {
			return nil, ModelFacingError{Msg: fmt.Sprintf(
				"wage %d is not one that %s still owes %s; read_record for the two of them lists the ones that are.", id, payer.Name, payee.Name)}
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// courtSettleWages closes the wages that the ruling settled. The court's sum is the last word
// on them, also when it is less than the wage. When the payer's purse held less than the sum,
// what moved is taken off, the oldest wage first, and the rest stays owed.
func courtSettleWages(w *World, c *CourtCase) {
	debts := make([]*WageDebt, 0, len(c.SettledWages))
	for _, d := range w.WageDebtsBetween(c.PayerID, c.PayeeID) {
		if slices.Contains(c.SettledWages, d.LaborID) {
			debts = append(debts, d)
		}
	}
	moved := c.AmountPaid
	for _, d := range debts {
		if c.AmountPaid < c.AmountOrdered {
			part := min(moved, d.Coins)
			moved -= part
			d.take(part, nil)
			if !d.paid() {
				continue
			}
		}
		delete(w.WageDebts, d.LaborID)
	}
}

// courtRecordedSettledWages reads settled_wages of a `ruled` row strictly: absent means none,
// and anything but a non-empty list of different whole numbers above zero is an error.
func courtRecordedSettledWages(p map[string]any) ([]LaborID, error) {
	v, present := p["settled_wages"]
	if !present {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("not a non-empty array: %v", v)
	}
	out := make([]LaborID, 0, len(list))
	for _, x := range list {
		f, ok := x.(float64)
		if !ok || f != math.Trunc(f) || f < 1 || f > maxCourtRecordedOrderID || slices.Contains(out, LaborID(f)) {
			return nil, fmt.Errorf("bad job number: %v", x)
		}
		out = append(out, LaborID(f))
	}
	return out, nil
}
