package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// wage_debt_golden_test.go — LLM-1536: Josiah could not pay Lewis when the job ended this
// afternoon. The two are in the Tavern in one conversation (bookingScene).

func owe(snap *sim.Snapshot, coins, purse int, goods ...sim.ItemKindQty) {
	snap.WageDebts = map[sim.LaborID]*sim.WageDebt{145: {
		LaborID: 145, EmployerID: leftShopJosiah, WorkerID: leftShopLewis, Coins: coins, Goods: goods,
		Since: snap.PublishedAt.Add(-3 * time.Hour),
	}}
	snap.Actors[leftShopJosiah].Coins = purse
}

func init() {
	scene := func(name, summary string, subject sim.ActorID, setup func(snap *sim.Snapshot)) perceptionScenario {
		return perceptionScenario{name: name, summary: summary, build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			snap := bookingScene(20*60 + 5)
			setup(snap)
			return snap, subject, nil
		}}
	}
	perceptionScenarios = append(perceptionScenarios,
		scene("employer_owes_wage_worker_here",
			"LLM-1536: Josiah owes Lewis 6 coins for finished work, has coins again, and Lewis is with him. The golden pins the "+
				"line that names pay_wage. Live, Malcolm Reid was told of the debt once, said that he paid it, and paid nothing.",
			leftShopJosiah, func(snap *sim.Snapshot) { owe(snap, 6, 30) }),
		scene("employer_owes_wage_with_empty_purse",
			"LLM-1536: the same, but Josiah has no coin. The golden pins that he still reads the debt, and that no tool is named.",
			leftShopJosiah, func(snap *sim.Snapshot) { owe(snap, 6, 0) }),
		scene("employer_owes_wage_worker_away",
			"LLM-1536: Lewis is not in the conversation. The golden pins the debt as a fact, with no tool.",
			leftShopJosiah, func(snap *sim.Snapshot) {
				owe(snap, 6, 30)
				snap.Actors[leftShopLewis].CurrentHuddleID, snap.Actors[leftShopLewis].InsideStructureID = "", ""
			}),
		scene("employer_owes_rest_of_wage",
			"LLM-1536: 5 of the 6 coins are paid. The golden pins that the line gives what is left.",
			leftShopJosiah, func(snap *sim.Snapshot) { owe(snap, 1, 30) }),
		scene("worker_is_owed_wage",
			"LLM-1536: Lewis's side. The golden pins that he reads what he is still owed and that he has not been given it.",
			leftShopLewis, func(snap *sim.Snapshot) { owe(snap, 6, 30) }),
	)
}

// The line that names pay_wage and the tool come and go together, and the debt itself is read
// in every case.
func TestWageDebt_LineAndToolAgree(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(snap *sim.Snapshot)
		want  bool
	}{
		{"has coins, worker here", func(snap *sim.Snapshot) { owe(snap, 6, 1) }, true},
		{"no coins", func(snap *sim.Snapshot) { owe(snap, 6, 0) }, false},
		{"owes goods that he has", func(snap *sim.Snapshot) {
			owe(snap, 0, 0, sim.ItemKindQty{Kind: "cheese", Qty: 2})
			snap.Actors[leftShopJosiah].Goods = sim.GoodsOf(map[sim.ItemKind]int{"cheese": 1})
		}, true},
		{"owes goods, has coins only", func(snap *sim.Snapshot) {
			owe(snap, 0, 30, sim.ItemKindQty{Kind: "cheese", Qty: 2})
			snap.Actors[leftShopJosiah].Goods = sim.Goods{}
		}, false},
		{"worker in another conversation", func(snap *sim.Snapshot) { owe(snap, 6, 30); snap.Actors[leftShopLewis].CurrentHuddleID = "h9" }, false},
		{"walking", func(snap *sim.Snapshot) { owe(snap, 6, 30); snap.Actors[leftShopJosiah].MoveDestKind = "structure" }, false},
	} {
		snap := bookingScene(20*60 + 5)
		tc.setup(snap)
		p := Build(snap, leftShopJosiah, nil)
		out := combinedPrompt(Render(p, DefaultRenderConfig()))
		if named := strings.Contains(out, "pay_wage (labor_id 145)"); named != tc.want || CanPayWage(p) != tc.want {
			t.Errorf("%s: line names the tool %v, tool offered %v, want %v", tc.name, named, CanPayWage(p), tc.want)
		}
		if !strings.Contains(out, "You still owe Lewis Walker") {
			t.Errorf("%s: the debt is not in the prompt", tc.name)
		}
	}
	snap := bookingScene(20*60 + 5)
	owe(snap, 6, 30)
	if CanPayWage(Build(snap, leftShopLewis, nil)) {
		t.Error("the worker is offered pay_wage")
	}
	snap.WageDebts = nil
	if out := bookingPrompt(snap, leftShopJosiah); strings.Contains(out, "still owe") {
		t.Error("a wage line with nothing owed")
	}
}

func TestWorkDayProse(t *testing.T) {
	loc := time.FixedZone("ET", -5*3600)
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, loc) // a Thursday
	for want, at := range map[string]time.Time{
		"today":         now.Add(-8 * time.Hour),
		"yesterday":     now.Add(-10 * time.Hour),
		"on Friday":     now.AddDate(0, 0, -6),
		"some days ago": now.AddDate(0, 0, -7),
	} {
		if got := workDayProse(at.UTC(), now.UTC(), loc); got != want {
			t.Errorf("%v: %q, want %q", at, got, want)
		}
	}
}
