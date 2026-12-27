package sim

import (
	"math"
	"testing"
)

// visitor_spend_internal_test.go — unit coverage for the LLM-644 trip-budget
// primitives. The door-level behavior (Pay's gate, the plan codec, spawn
// seeding) is covered where each door lives; this file pins the arithmetic
// every door shares.

func TestSpendableCoins(t *testing.T) {
	cases := []struct {
		name    string
		coins   int
		visitor *VisitorState
		want    int
	}{
		{"resident is uncapped", 131, nil, 131},
		{"visitor capped by budget", 131, &VisitorState{SpendBudget: 40}, 40},
		{"visitor capped by wallet", 10, &VisitorState{SpendBudget: 40}, 10},
		{"visitor budget spent", 131, &VisitorState{SpendBudget: 0}, 0},
		{"visitor broke", 0, &VisitorState{SpendBudget: 40}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &Actor{Coins: tc.coins, VisitorState: tc.visitor}
			if got := a.SpendableCoins(CoinForBoard); got != tc.want {
				t.Errorf("Actor.SpendableCoins() = %d; want %d", got, tc.want)
			}
			var vsSnap *VisitorState
			if tc.visitor != nil {
				vsSnap = &VisitorState{SpendBudget: tc.visitor.SpendBudget}
			}
			s := &ActorSnapshot{Coins: tc.coins, VisitorState: vsSnap}
			if got := s.SpendableCoins(CoinForBoard); got != tc.want {
				t.Errorf("ActorSnapshot.SpendableCoins() = %d; want %d", got, tc.want)
			}
		})
	}
}

func TestDrawVisitorSpend(t *testing.T) {
	// Resident: no-op by construction.
	resident := &Actor{Coins: 50}
	drawVisitorSpend(resident, 10, CoinForGoods)

	v := &Actor{Coins: 50, VisitorState: &VisitorState{SpendBudget: 12}}
	drawVisitorSpend(v, 10, CoinForGoods)
	if v.VisitorState.SpendBudget != 2 {
		t.Errorf("SpendBudget after draw 10 = %d; want 2", v.VisitorState.SpendBudget)
	}
	// Over-draw clamps at 0 (settle-time coin movement must not wedge on a
	// stale budget), and a zero/negative amount is a no-op.
	drawVisitorSpend(v, 10, CoinForGoods)
	if v.VisitorState.SpendBudget != 0 {
		t.Errorf("SpendBudget after over-draw = %d; want 0 (clamped)", v.VisitorState.SpendBudget)
	}
	drawVisitorSpend(v, 0, CoinForGoods)
	drawVisitorSpend(v, -3, CoinForGoods)
	if v.VisitorState.SpendBudget != 0 {
		t.Errorf("SpendBudget after no-op draws = %d; want 0", v.VisitorState.SpendBudget)
	}
	drawVisitorSpend(nil, 5, CoinForGoods)
}

func TestRefundVisitorSpendSaturates(t *testing.T) {
	v := &Actor{VisitorState: &VisitorState{SpendBudget: math.MaxInt - 2}}
	refundVisitorSpend(v, 5)
	if v.VisitorState.SpendBudget != math.MaxInt {
		t.Errorf("SpendBudget = %d; want saturation at MaxInt, not a wrap", v.VisitorState.SpendBudget)
	}
}

func TestRefundVisitorSpend(t *testing.T) {
	v := &Actor{Coins: 50, VisitorState: &VisitorState{SpendBudget: 3}}
	refundVisitorSpend(v, 4)
	if v.VisitorState.SpendBudget != 7 {
		t.Errorf("SpendBudget after refund 4 = %d; want 7", v.VisitorState.SpendBudget)
	}
	refundVisitorSpend(v, 0)
	refundVisitorSpend(v, -2)
	if v.VisitorState.SpendBudget != 7 {
		t.Errorf("SpendBudget after no-op refunds = %d; want 7", v.VisitorState.SpendBudget)
	}
	resident := &Actor{Coins: 50}
	refundVisitorSpend(resident, 4)
	refundVisitorSpend(nil, 4)
}

// KeptForBoard is a part of the budget whatever moves the coins, and bed and board uses it
// first (LLM-1597).
func TestKeptForBoard(t *testing.T) {
	visitor := func(wallet, budget, kept int) *Actor {
		return &Actor{Coins: wallet, VisitorState: &VisitorState{SpendBudget: budget, KeptForBoard: kept}}
	}
	want := func(a *Actor, when string, board, goods, kept int) {
		t.Helper()
		if b, g := a.SpendableCoins(CoinForBoard), a.SpendableCoins(CoinForGoods); b != board || g != goods || a.VisitorState.KeptForBoard != kept {
			t.Errorf("%s: board %d, goods %d, kept %d; want %d, %d, %d", when, b, g, a.VisitorState.KeptForBoard, board, goods, kept)
		}
	}

	a := visitor(50, 50, 20)
	want(a, "on arrival", 50, 30, 20)
	drawVisitorSpend(a, 14, CoinForBoard)
	want(a, "14 of bed and board", 36, 30, 6)
	refundVisitorSpend(a, 4)
	want(a, "4 back", 40, 34, 6)
	drawVisitorSpend(a, 1000, CoinForGoods)
	want(a, "a draw past the budget", 0, 0, 0)

	// A court order or an operator's debit takes coins and leaves the budget.
	want(visitor(15, 50, 20), "a wallet below what is kept", 15, 0, 20)
	want(visitor(0, 50, 20), "an empty wallet", 0, 0, 20)
	want(visitor(70, 12, 12), "came with 12, and has takings", 12, 0, 12)

	held := visitor(30, 22, 20)
	held.VisitorState.WagesHeld = map[LaborID]int{1: 8}
	want(held, "8 promised as a wage", 22, 2, 20)

	resident := &Actor{Coins: 30}
	if resident.SpendableCoins(CoinForGoods) != 30 || resident.SpendableCoins(CoinForBoard) != 30 || keptForBoardNote(resident, CoinForGoods) != "" {
		t.Error("a resident's purse is one figure")
	}
}

// The court takes its order out of the wallet, the kept coins with it.
func TestCourtPayOrderReachesKeptCoins(t *testing.T) {
	w, _ := courtWorld()
	payer := w.Actors["josiah"]
	payer.Coins, payer.VisitorState = 25, &VisitorState{SpendBudget: 25, KeptForBoard: 20}
	before := w.Actors["lewis"].Coins
	courtCarryOutPayOrder(w, &CourtCase{ID: "c1", PayerID: "josiah", PayeeID: "lewis", AmountPaid: 15}, courtMorning, false)
	if payer.Coins != 10 || w.Actors["lewis"].Coins != before+15 {
		t.Fatalf("purses %d and %d, want 10 and %d", payer.Coins, w.Actors["lewis"].Coins, before+15)
	}
	if b, g := payer.SpendableCoins(CoinForBoard), payer.SpendableCoins(CoinForGoods); b != 10 || g != 0 {
		t.Errorf("he has %d for bed and board and %d for goods, want 10 and 0", b, g)
	}
}

// Each line of a lot leaves less hunger for the next, as when it is served.
func TestSaleCoinUse_LinesShareOneHunger(t *testing.T) {
	kinds := map[ItemKind]*ItemKindDef{}
	for _, k := range []ItemKind{"cheese", "journeycake"} {
		kinds[k] = &ItemKindDef{Name: k, Capabilities: []string{"portable"}, Satisfies: []ItemSatisfaction{{Attribute: "hunger", Immediate: 4}}}
	}
	lot := []QuoteLine{{ItemKind: "cheese", Qty: 2}, {ItemKind: "journeycake", Qty: 2}}
	for hunger, want := range map[int]CoinUse{
		16: CoinForBoard, // four bites of 4
		13: CoinForBoard,
		12: CoinForGoods, // the second journeycake goes into his pack
		8:  CoinForGoods, // either line alone would do
	} {
		needs := map[NeedKey]int{"hunger": hunger}
		if got := SaleCoinUse(kinds, needs, "tobias", lot, true, nil); got != want {
			t.Errorf("hunger %d: the lot is %q, want %q", hunger, got, want)
		}
		if needs["hunger"] != hunger {
			t.Errorf("asking changed his hunger from %d to %d", hunger, needs["hunger"])
		}
	}
}
