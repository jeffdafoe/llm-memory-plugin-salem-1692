package pg

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1561: the cider mill's trader over a restart (sim/cider_trader.go).

// Both his errands ride the plan: the keg he is after and the apples that follow it.
func TestVisitorPlanCiderTraderRoundTrip(t *testing.T) {
	then := &sim.TradeErrand{Direction: sim.TradeDirectionSell, Good: "apples", Counterparty: "mill", Keeper: "reuben", Peddler: true, ShipmentQty: 20}
	a := &sim.Actor{ID: "vstr-0000c1de", Goods: sim.GoodsOf(map[sim.ItemKind]int{"apples": 20}), Coins: 70, VisitorState: &sim.VisitorState{
		SpendBudget: 70,
		Trade:       &sim.TradeErrand{Direction: sim.TradeDirectionBuy, Good: sim.CiderKeg, Counterparty: "mill", Keeper: "reuben", Then: then},
	}}
	js, err := encodeVisitorPlan(a)
	if err != nil {
		t.Fatal(err)
	}
	load := func(js string) *sim.TradeErrand {
		t.Helper()
		lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
		if err := applyVisitorPlan([]byte(js), lv); err != nil {
			t.Fatal(err)
		}
		return lv.VisitorState.Trade
	}
	got := load(js)
	if got == nil || got.Direction != sim.TradeDirectionBuy || got.Good != sim.CiderKeg || got.Keeper != "reuben" || got.Then == nil {
		t.Fatalf("the errand came back as %+v", got)
	}
	if n := got.Then; n.Direction != then.Direction || n.Good != then.Good || n.Counterparty != then.Counterparty || n.Keeper != then.Keeper || !n.Peddler || n.ShipmentQty != 20 || n.Then != nil {
		t.Errorf("what follows came back as %+v, want %+v", n, then)
	}
	// What follows is not whole: he still buys his keg.
	if got := load(strings.Replace(js, `"good":"apples"`, `"good":""`, 1)); got == nil || got.Good != sim.CiderKeg || got.Then != nil {
		t.Errorf("with a broken second errand: %+v", got)
	}
	// Nobody else's document has the key.
	a.VisitorState.Trade.Then = nil
	if js, err = encodeVisitorPlan(a); err != nil || strings.Contains(js, `"then"`) {
		t.Errorf("a plain buyer's plan: %s, %v", js, err)
	}
}

// When he last came is kept, so a restart does not bring him again.
func TestCiderTraderComesNoSoonerForARestart_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	came := time.Date(2027, 1, 14, 20, 30, 0, 0, time.UTC)
	for _, want := range []time.Time{{}, came} {
		w := checkpointableWorld(repo)
		w.Environment.LastCiderTraderAt = want
		w.Settings.CiderTraderDays = 9
		if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
			t.Fatal(err)
		}
		again, err := LoadWorld(ctx, repo, true)
		if err != nil {
			t.Fatal(err)
		}
		if got := again.Environment.LastCiderTraderAt; !got.Equal(want) {
			t.Errorf("last came %v, want %v", got, want)
		}
		if again.Settings.CiderTraderDays != 9 {
			t.Errorf("he comes every %d days, want 9", again.Settings.CiderTraderDays)
		}
	}
}
