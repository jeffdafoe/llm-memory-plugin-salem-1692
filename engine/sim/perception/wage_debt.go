package perception

import (
	"fmt"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// wage_debt.go — LLM-1536: what both sides read of a wage that was not paid when the job
// ended (sim/wage_debt.go). The line stands on every turn until the wage is paid. Told only
// once, an employer spoke of paying, and he and the worker both believed that he had.

// WageDebtView is one unpaid wage, for either side. Other is the other party.
type WageDebtView struct {
	LaborID     sim.LaborID
	Other       sim.ActorID
	SubjectOwes bool // the subject is the employer
	Coins       int
	Goods       []sim.ItemKindQty
	When        string // the day the work was finished, in words
	WithYou     bool   // the other party is in the subject's conversation
	HasSome     bool   // the employer holds some of what is owed; only for the employer
	// AtCourt: the court holds the subject. The debt stays a fact, and there is no tool.
	AtCourt bool
}

func (v WageDebtView) canPay() bool {
	return v.SubjectOwes && v.WithYou && v.HasSome && !v.AtCourt
}

// CanPayWage reports whether pay_wage is on offer: a line of the prompt names it. The line
// and the tool read the same views.
func CanPayWage(p Payload) bool {
	for _, v := range p.WageDebts {
		if v.canPay() {
			return true
		}
	}
	return false
}

// buildWageDebts lists the unpaid wages of the subject, owed and due, the oldest first. One
// with somebody who has left the village is left out.
func buildWageDebts(snap *sim.Snapshot, subject sim.ActorID) []WageDebtView {
	if snap == nil || len(snap.WageDebts) == 0 {
		return nil
	}
	me := snap.Actors[subject]
	if me == nil {
		return nil
	}
	var out []WageDebtView
	for _, d := range sim.SortedWageDebts(snap.WageDebts, func(d *sim.WageDebt) bool {
		return d.EmployerID == subject || d.WorkerID == subject
	}) {
		v := WageDebtView{
			LaborID:     d.LaborID,
			Other:       d.WorkerID,
			SubjectOwes: d.EmployerID == subject,
			Coins:       d.Coins,
			Goods:       d.Goods,
			When:        workDayProse(d.Since, snap.PublishedAt, snap.VillageLocation),
		}
		if !v.SubjectOwes {
			v.Other = d.EmployerID
		}
		other := snap.Actors[v.Other]
		if other == nil {
			continue
		}
		v.WithYou = me.CurrentHuddleID != "" && me.CurrentHuddleID == other.CurrentHuddleID && me.MoveDestKind == ""
		if v.SubjectOwes {
			v.HasSome = sim.WagePaymentPossible(snap.ItemKinds, snap.Recipes, sim.SnapshotBarterHolder(snap, subject, me), me.SpendableCoins(sim.CoinForGoods), d)
		}
		out = append(out, v)
	}
	return out
}

// workDayProse names the day on which the work was finished: "today", "yesterday", "on
// Thursday", and "some days ago" when the name of the weekday would mean another day.
func workDayProse(at, now time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	at, now = at.In(loc), now.In(loc)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	switch {
	case !at.Before(midnight):
		return "today"
	case !at.Before(midnight.AddDate(0, 0, -1)):
		return "yesterday"
	case !at.Before(midnight.AddDate(0, 0, -6)):
		return "on " + at.Weekday().String()
	}
	return "some days ago"
}

func renderWageDebts(b *strings.Builder, debts []WageDebtView, nameOf func(sim.ActorID) string, nouns itemNouns) {
	if len(debts) == 0 {
		return
	}
	for _, v := range debts {
		other, owed := nameOf(v.Other), formatOfferPayment(v.Coins, v.Goods, nouns)
		if !v.SubjectOwes {
			fmt.Fprintf(b, "%s still owes you %s for work you finished %s. It has not been put into your hand.\n", other, owed, v.When)
			continue
		}
		fmt.Fprintf(b, "You still owe %s %s for work they finished for you %s.", other, owed, v.When)
		switch {
		case v.canPay():
			fmt.Fprintf(b, " They are here with you: hand it over with pay_wage (labor_id %d), all of it or as much as you have, with your words in say. Only pay_wage pays it; saying so does not.", v.LaborID)
		case v.WithYou && !v.AtCourt:
			b.WriteString(" They are here with you, but you have none of it to hand over now.")
		default:
			b.WriteString(" It has not been put into their hand.")
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}
