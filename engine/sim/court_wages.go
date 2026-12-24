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

// CourtSettledWage is one unpaid wage that a pay ruling settled. Owed is what was still owed
// on it before the ruling, in words. A recovery compares all of it: job numbers start again
// after a restart, so the number alone does not say which wage it was.
type CourtSettledWage struct {
	LaborID LaborID
	Owed    string
	Since   string // when the job ended, as RFC 3339
}

func courtSettledWage(w *World, d *WageDebt) CourtSettledWage {
	return CourtSettledWage{LaborID: d.LaborID, Owed: formatPayment(w.ItemKinds, d.Coins, d.Goods), Since: d.Since.UTC().Format(time.RFC3339Nano)}
}

// courtWagesToSettle checks the unpaid wages that a pay ruling settles. The magistrate must
// say whether the payment is for one, when the payer owes the payee any: a payment for a
// broken shovel leaves the wage as it was, and only he knows which it is.
//
// A recovered ruling settles what the record says, as long as each wage stands as it stood
// then. A crash also takes back what the employer had paid on it since the last save. The
// ruling was only for the rest, and would close the whole wage. So a wage that is gone, or
// that has another sum, is left for the operator, as an order is.
func courtWagesToSettle(w *World, r CourtRuling, payer, payee CourtParty) ([]CourtSettledWage, error) {
	owed := map[LaborID]CourtSettledWage{}
	var list []string
	for _, d := range w.WageDebtsBetween(payer.ActorID, payee.ActorID) {
		owed[d.LaborID] = courtSettledWage(w, d)
		list = append(list, fmt.Sprintf("wage %d, %s", d.LaborID, owed[d.LaborID].Owed))
	}
	if r.Recovered {
		for _, s := range r.RecoveredSettledWages {
			if owed[s.LaborID] != s {
				return nil, fmt.Errorf("court: the recorded ruling settled the wage %+v, and what %s owes %s by that number is now %+v; left for the operator",
					s, payer.Name, payee.Name, owed[s.LaborID])
			}
		}
		return slices.Clone(r.RecoveredSettledWages), nil
	}
	if r.SettlesWages == nil && len(owed) > 0 {
		return nil, ModelFacingError{Msg: fmt.Sprintf(
			"%s still owes %s for finished work: %s. Say in settles_wages which of these the payment is for, or give an empty list when it is for something else.",
			payer.Name, payee.Name, strings.Join(list, "; "))}
	}
	var out []CourtSettledWage
	for _, id := range r.SettlesWages {
		wage, isOwed := owed[id]
		if !isOwed {
			return nil, ModelFacingError{Msg: fmt.Sprintf(
				"wage %d is not one that %s still owes %s; read_record for the two of them lists the ones that are.", id, payer.Name, payee.Name)}
		}
		if !slices.ContainsFunc(out, func(s CourtSettledWage) bool { return s.LaborID == id }) {
			out = append(out, wage)
		}
	}
	return out, nil
}

// courtWageShortfall is what the payer still owes after a ruling on an unpaid wage: the part
// of the sum that his purse did not hold. 0 for every other ruling, where the court asks no
// more than there was.
func courtWageShortfall(c *CourtCase) int {
	if len(c.SettledWages) == 0 {
		return 0
	}
	return max(c.AmountOrdered-c.AmountPaid, 0)
}

// courtAsksNoMore ends the sentence on a sum that the payer could not cover. In the past
// tense for a wage: the ruling is told for days, and the rest may have been paid since.
func courtAsksNoMore(c *CourtCase) string {
	short := courtWageShortfall(c)
	switch {
	case short == 0:
		return "the court asks no more"
	case c.AmountPaid <= 0:
		return "the whole sum was left owing as wages"
	case short == 1:
		return "the other coin was left owing as wages"
	}
	return fmt.Sprintf("the other %d coins were left owing as wages", short)
}

// courtSettleWages puts the court's sum in the place of the wages that it settled, coins and
// goods. The sum is the last word on them, also when it is less than they were. What the
// payer's purse did not hold of it stays owed, on the newest of them, and no more than that:
// the wages together then come to exactly what is left of the sum. An order that the same
// ruling ended is always covered by what moved (ApplyCourtRuling), so the rest is all wages.
func courtSettleWages(w *World, c *CourtCase) {
	short := courtWageShortfall(c)
	debts := w.WageDebtsBetween(c.PayerID, c.PayeeID)
	for _, d := range slices.Backward(debts) {
		if !slices.ContainsFunc(c.SettledWages, func(s CourtSettledWage) bool { return s.LaborID == d.LaborID }) {
			continue
		}
		if short > 0 {
			d.Coins, d.Goods, short = short, nil, 0
			continue
		}
		delete(w.WageDebts, d.LaborID)
	}
}

// courtSettledWagesPayload is the settled_wages value of a `ruled` row.
func courtSettledWagesPayload(wages []CourtSettledWage) []map[string]any {
	out := make([]map[string]any, 0, len(wages))
	for _, s := range wages {
		out = append(out, map[string]any{"labor_id": uint64(s.LaborID), "owed": s.Owed, "since": s.Since})
	}
	return out
}

// courtRecordedSettledWages reads settled_wages of a `ruled` row strictly: absent means none,
// and anything but a non-empty list of different jobs with what was owed is an error.
func courtRecordedSettledWages(p map[string]any) ([]CourtSettledWage, error) {
	v, present := p["settled_wages"]
	if !present {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("not a non-empty array: %v", v)
	}
	var out []CourtSettledWage
	for _, x := range list {
		m, _ := x.(map[string]any)
		id, isNumber := m["labor_id"].(float64)
		owed, _ := m["owed"].(string)
		since, _ := m["since"].(string)
		if !isNumber || id != math.Trunc(id) || id < 1 || id > maxCourtRecordedOrderID || owed == "" || since == "" ||
			slices.ContainsFunc(out, func(s CourtSettledWage) bool { return s.LaborID == LaborID(id) }) {
			return nil, fmt.Errorf("not a job, what was owed and since when: %v", x)
		}
		out = append(out, CourtSettledWage{LaborID: LaborID(id), Owed: owed, Since: since})
	}
	return out, nil
}
