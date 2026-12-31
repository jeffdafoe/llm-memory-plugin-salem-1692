package sim

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// wage_debt_internal_test.go — LLM-1536: which unpaid jobs leave a debt, what an employer can
// pay on it, and how a court ruling settles it. The rows, the coin record and the prompt are
// tested where they are written.

var wageDebtNow = time.Date(2026, 12, 24, 16, 37, 0, 0, time.UTC)

// wageDebtWorld is the Bloomery after Silence's four hours: Malcolm was one coin short.
func wageDebtWorld() *World {
	w := &World{
		ItemKinds: map[ItemKind]*ItemKindDef{
			"milk":  {Name: "milk", DisplayLabelSingular: "jug of milk", DisplayLabelPlural: "jugs of milk"},
			"wheat": {Name: "wheat", DisplayLabelSingular: "sheaf of wheat", DisplayLabelPlural: "sheaves of wheat"},
		},
		LaborLedger: map[LaborID]*LaborOffer{},
	}
	w.Actors = map[ActorID]*Actor{
		"malcolm": {ID: "malcolm", DisplayName: "Malcolm Reid", Kind: KindNPCStateful, Coins: 5, CurrentHuddleID: "h1"},
		"silence": {ID: "silence", DisplayName: "Silence Walker", Kind: KindNPCStateful, Coins: 1, CurrentHuddleID: "h1"},
		"josiah":  {ID: "josiah", DisplayName: "Josiah Thorne", Kind: KindNPCStateful, Coins: 9, CurrentHuddleID: "h1"},
	}
	return w
}

func finishJob(w *World, id LaborID, reward int, goods ...ItemKindQty) {
	until := wageDebtNow
	o := &LaborOffer{ID: id, WorkerID: "silence", EmployerID: "malcolm", State: LaborStateWorking, Reward: reward, RewardItems: goods, DurationMin: 240, WorkingUntil: &until}
	w.LaborLedger[id] = o
	settleCompletedLabor(w, o, wageDebtNow)
}

func TestSettleCompletedLabor_LeavesADebtOnlyWhenTheEmployerWasShort(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(w *World)
		goods []ItemKindQty
		want  bool
	}{
		{name: "a coin short", want: true},
		{name: "has the coins, not the goods", setup: func(w *World) { w.Actors["malcolm"].Coins = 50 }, goods: []ItemKindQty{{Kind: "milk", Qty: 1}}, want: true},
		{name: "could pay", setup: func(w *World) { w.Actors["malcolm"].Coins = 6 }},
		{name: "employer gone", setup: func(w *World) { delete(w.Actors, "malcolm") }},
		{name: "worker gone", setup: func(w *World) { delete(w.Actors, "silence") }},
		{name: "employer is a traveler", setup: func(w *World) { w.Actors["malcolm"].VisitorState = &VisitorState{} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := wageDebtWorld()
			if tc.setup != nil {
				tc.setup(w)
			}
			finishJob(w, 145, 6, tc.goods...)
			d := w.WageDebts[145]
			if (d != nil) != tc.want {
				t.Fatalf("debt = %+v, want one: %v", d, tc.want)
			}
			if d != nil && (d.Coins != 6 || !reflect.DeepEqual(d.Goods, tc.goods) || d.EmployerID != "malcolm" || d.WorkerID != "silence" || !d.Since.Equal(wageDebtNow)) {
				t.Errorf("debt = %+v, want the whole agreed wage", d)
			}
		})
	}
}

func payWage(w *World, by ActorID, id LaborID, coins int, goods ...PayItemInput) (WagePaidResult, error) {
	res, err := PayWage(by, id, coins, goods, "", false, wageDebtNow.Add(10*time.Minute)).Fn(w)
	if err != nil {
		return WagePaidResult{}, err
	}
	return res.(WagePaidResult), nil
}

func TestPayWage_InTwoParts(t *testing.T) {
	w := wageDebtWorld()
	finishJob(w, 145, 6)
	res, err := payWage(w, "malcolm", 145, 5)
	if err != nil {
		t.Fatal(err)
	}
	if res.WorkerName != "Silence Walker" || res.Payment != "5 coins" || res.Left != "1 coin" {
		t.Errorf("result = %+v", res)
	}
	if m, s := w.Actors["malcolm"].Coins, w.Actors["silence"].Coins; m != 0 || s != 6 {
		t.Errorf("purses %d and %d, want 0 and 6", m, s)
	}
	if d := w.WageDebts[145]; d == nil || d.Coins != 1 {
		t.Fatalf("debt = %+v, want 1 coin left", d)
	}
	w.Actors["malcolm"].Coins = 30
	if _, err := payWage(w, "malcolm", 145, 2); err == nil || !strings.Contains(err.Error(), "you owe Silence Walker 1 coin.") {
		t.Errorf("paying more than is left: %v", err)
	}
	if res, err = payWage(w, "malcolm", 145, 1); err != nil || res.Left != "" {
		t.Fatalf("the last coin: %+v, %v", res, err)
	}
	if len(w.WageDebts) != 0 || w.Actors["malcolm"].Coins != 29 || w.Actors["silence"].Coins != 7 {
		t.Errorf("after: debts %v, purses %d and %d", w.WageDebts, w.Actors["malcolm"].Coins, w.Actors["silence"].Coins)
	}
	if _, err := payWage(w, "malcolm", 145, 1); err == nil {
		t.Error("a wage that is paid was paid again")
	}
}

func TestPayWage_GoodsAndCoins(t *testing.T) {
	w := wageDebtWorld()
	finishJob(w, 145, 6, ItemKindQty{Kind: "milk", Qty: 2})
	w.Actors["malcolm"].Goods = GoodsOf(map[ItemKind]int{"milk": 1, "wheat": 4})
	for name, goods := range map[string]PayItemInput{
		"a good that is not owed": {Item: "wheat", Qty: 1},
		"more than is owed":       {Item: "milk", Qty: 3},
		"more than he has":        {Item: "milk", Qty: 2},
	} {
		if _, err := payWage(w, "malcolm", 145, 0, goods); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	if w.Actors["malcolm"].Goods.Count("milk") != 1 || w.WageDebts[145].owedQty("milk") != 2 {
		t.Fatal("a refused payment moved something")
	}
	res, err := payWage(w, "malcolm", 145, 0, PayItemInput{Item: "milk", Qty: 1})
	if err != nil || res.Payment != "1 jug of milk" || res.Left != "1 jug of milk and 6 coins" {
		t.Fatalf("goods alone: %+v, %v", res, err)
	}
	w.Actors["malcolm"].Coins = 6
	w.Actors["malcolm"].Goods.Set("milk", 1)
	if res, err = payWage(w, "malcolm", 145, 6, PayItemInput{Item: "milk", Qty: 1}); err != nil || res.Left != "" {
		t.Fatalf("the rest: %+v, %v", res, err)
	}
	if s := w.Actors["silence"]; s.Goods.Count("milk") != 2 || s.Coins != 7 || len(w.WageDebts) != 0 {
		t.Errorf("Silence has %d milk and %d coins, debts %v", s.Goods.Count("milk"), s.Coins, w.WageDebts)
	}
}

func TestPayWage_Refusals(t *testing.T) {
	for _, tc := range []struct {
		name  string
		by    ActorID
		id    LaborID
		coins int
		setup func(w *World)
		want  string
	}{
		{name: "no such debt", by: "malcolm", id: 9, coins: 1, want: "you owe no wage"},
		{name: "somebody else's debt", by: "josiah", id: 145, coins: 1, want: "you owe no wage"},
		{name: "the worker himself", by: "silence", id: 145, coins: 1, want: "you owe no wage"},
		{name: "nothing", by: "malcolm", id: 145, want: "you owe Silence Walker 6 coins"},
		{name: "less than nothing", by: "malcolm", id: 145, coins: -3, want: "0 or more"},
		{name: "more than the purse", by: "malcolm", id: 145, coins: 6, want: "you have only 5 coins"},
		{name: "the worker is elsewhere", by: "malcolm", id: 145, coins: 5, setup: func(w *World) { w.Actors["silence"].CurrentHuddleID = "h2" }, want: "not in your conversation"},
		{name: "in no conversation", by: "malcolm", id: 145, coins: 5, setup: func(w *World) {
			w.Actors["silence"].CurrentHuddleID, w.Actors["malcolm"].CurrentHuddleID = "", ""
		}, want: "not in your conversation"},
		{name: "walking", by: "malcolm", id: 145, coins: 5, setup: func(w *World) { w.Actors["malcolm"].MoveIntent = &MoveIntent{} }, want: "walking"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := wageDebtWorld()
			finishJob(w, 145, 6)
			if tc.setup != nil {
				tc.setup(w)
			}
			if _, err := payWage(w, tc.by, tc.id, tc.coins); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
			if d := w.WageDebts[145]; d == nil || d.Coins != 6 || w.Actors["malcolm"].Coins != 5 || w.Actors["silence"].Coins != 1 {
				t.Errorf("a refused payment changed something: debt %+v", d)
			}
		})
	}
}

// Two unpaid jobs of one worker are two debts, and each payment is on the one it names.
func TestPayWage_TwoDebtsToOneWorker(t *testing.T) {
	w := wageDebtWorld()
	finishJob(w, 145, 6)
	finishJob(w, 146, 8)
	if _, err := payWage(w, "malcolm", 146, 5); err != nil {
		t.Fatal(err)
	}
	if w.WageDebts[145].Coins != 6 || w.WageDebts[146].Coins != 3 {
		t.Errorf("debts %d and %d, want 6 and 3", w.WageDebts[145].Coins, w.WageDebts[146].Coins)
	}
}

// ---- the court -------------------------------------------------------

// owedInCourt is courtWorld with a wage of 6 coins that Josiah owes Lewis, and a case of the two.
func owedInCourt(t *testing.T, purse int) (*World, *recordingActionLogSink, *CourtCase) {
	t.Helper()
	w, sink := courtOrdersWorld()
	w.Actors["josiah"].Coins = purse
	w.WageDebts = map[LaborID]*WageDebt{145: {LaborID: 145, EmployerID: "josiah", WorkerID: "lewis", Coins: 6, Since: courtMorning}}
	return w, sink, fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
}

func wageRuling(amount int, settles []LaborID) CourtRuling {
	r := payRuling(amount)
	r.SettlesWages = settles
	return r
}

func TestApplyCourtRuling_AndTheUnpaidWage(t *testing.T) {
	for _, tc := range []struct {
		name    string
		purse   int
		amount  int
		settles []LaborID
		left    int // coins still owed after it, 0 for no debt
	}{
		{"the whole wage", 100, 6, []LaborID{145}, 0},
		{"the court says less is owed, and that is the last word", 100, 4, []LaborID{145}, 0},
		{"the purse holds less than the sum", 2, 6, []LaborID{145}, 4},
		{"less is owed, and the purse holds less than that", 1, 4, []LaborID{145}, 3},
		{"an empty purse", 0, 6, []LaborID{145}, 6},
		{"for something else", 100, 6, []LaborID{}, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, _, c := owedInCourt(t, tc.purse)
			if _, err := ApplyCourtRuling(c.ID, wageRuling(tc.amount, tc.settles), courtMorning.Add(time.Hour)).Fn(w); err != nil {
				t.Fatal(err)
			}
			left := 0
			if d := w.WageDebts[145]; d != nil {
				left = d.Coins
			}
			if left != tc.left {
				t.Errorf("%d coins still owed, want %d", left, tc.left)
			}
		})
	}
}

// The wages that a ruling settled come to exactly what the purse did not hold of the sum: not
// to more, also when the court gave less than was owed, and not with goods beside it. A wage
// that he did not name stays as it was.
func TestApplyCourtRuling_ShortPurseAndTwoWages(t *testing.T) {
	w, _, c := owedInCourt(t, 4)
	w.WageDebts = map[LaborID]*WageDebt{
		1: {LaborID: 1, EmployerID: "josiah", WorkerID: "lewis", Coins: 3, Since: courtMorning.Add(-3 * time.Hour)},
		2: {LaborID: 2, EmployerID: "josiah", WorkerID: "lewis", Coins: 5, Goods: []ItemKindQty{{Kind: "shovel", Qty: 1}}, Since: courtMorning.Add(-2 * time.Hour)},
		3: {LaborID: 3, EmployerID: "josiah", WorkerID: "lewis", Coins: 7, Since: courtMorning.Add(-time.Hour)},
	}
	res, err := ApplyCourtRuling(c.ID, wageRuling(6, []LaborID{1, 2}), courtMorning.Add(time.Hour)).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.WageDebts) != 2 || w.WageDebts[2] == nil || w.WageDebts[2].Coins != 2 || w.WageDebts[2].Goods != nil || w.WageDebts[3].Coins != 7 {
		t.Errorf("debts after: %+v %+v %+v", w.WageDebts[1], w.WageDebts[2], w.WageDebts[3])
	}
	// The words of the ruling and the debt say the same.
	text := CourtRulingNarration(res.(CourtRulingApplied).Case, "josiah", false)
	if !strings.Contains(text, "The other 2 coins were left owing as wages.") || strings.Contains(text, "asks no more") {
		t.Errorf("Josiah reads %q", text)
	}
}

// One sum for an open order and a wage, and a short purse: what moved covers the order first
// (LLM-1312), so all that is missing is wages.
func TestApplyCourtRuling_OrderAndWageInOneSum(t *testing.T) {
	w, _, c := owedInCourt(t, 13)
	addOpenOrder(w, 1, "josiah", "lewis", "shovel", 1, 10, courtMorning.Add(-time.Hour), courtMorning.Add(48*time.Hour))
	r := wageRuling(16, []LaborID{145})
	r.EndsOrders = []OrderID{1}
	if _, err := ApplyCourtRuling(c.ID, r, courtMorning.Add(time.Hour)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if d := w.WageDebts[145]; w.Orders[1].State != OrderStateClosedByCourt || w.Actors["josiah"].Coins != 0 || d == nil || d.Coins != 3 {
		t.Errorf("order %s, purse %d, debt %+v; want it closed, 0 and 3 coins", w.Orders[1].State, w.Actors["josiah"].Coins, d)
	}
	short, _, c2 := owedInCourt(t, 9)
	addOpenOrder(short, 1, "josiah", "lewis", "shovel", 1, 10, courtMorning.Add(-time.Hour), courtMorning.Add(48*time.Hour))
	if _, err := ApplyCourtRuling(c2.ID, r, courtMorning.Add(time.Hour)).Fn(short); err == nil || short.Actors["josiah"].Coins != 9 || short.WageDebts[145].Coins != 6 {
		t.Errorf("a purse that does not cover the order: err %v, debt %+v", err, short.WageDebts[145])
	}
}

// He must say whether a payment is for a wage that is owed between the two, and a refusal
// tells him which there are. Nothing moves before he does.
func TestApplyCourtRuling_MustSayIfItIsForTheWage(t *testing.T) {
	for name, tc := range map[string]struct {
		ruling CourtRuling
		want   string
	}{
		"left out":         {wageRuling(6, nil), "wage 145, 6 coins"},
		"no such wage":     {wageRuling(6, []LaborID{7}), "wage 7 is not one"},
		"not a pay ruling": {CourtRuling{Result: CourtResultNoCase, Words: "No case.", SettlesWages: []LaborID{145}}, "only a pay order"},
	} {
		w, _, c := owedInCourt(t, 100)
		_, err := ApplyCourtRuling(c.ID, tc.ruling, courtMorning.Add(time.Hour)).Fn(w)
		var facing ModelFacingError
		if !errors.As(err, &facing) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q for the magistrate", name, err, tc.want)
		}
		if w.Actors["josiah"].Coins != 100 || w.WageDebts[145].Coins != 6 || w.CourtCases[c.ID].Status != CourtCaseStatusPending {
			t.Errorf("%s: a refused ruling changed something", name)
		}
	}
	// The other way round nothing is owed, so there is nothing to say.
	w, _, c := owedInCourt(t, 100)
	r := wageRuling(6, nil)
	r.Payer, r.Payee = r.Payee, r.Payer
	if _, err := ApplyCourtRuling(c.ID, r, courtMorning.Add(time.Hour)).Fn(w); err != nil {
		t.Errorf("the worker pays the employer: %v", err)
	}
}

// A ruling that a crash cut off is finished from the record, with the wage that it settled.
func TestApplyCourtRuling_RecoversTheSettledWage(t *testing.T) {
	w, sink, c := owedInCourt(t, 100)
	at := courtMorning.Add(time.Hour)
	if _, err := ApplyCourtRuling(c.ID, wageRuling(6, []LaborID{145}), at).Fn(w); err != nil {
		t.Fatal(err)
	}
	rows := rulingRowsAsRecorded(t, sink)
	r, err := CourtRulingFromRecord(CourtRecord{Ruling: rows[0], Rulings: rows, RuledAt: at})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.RecoveredSettledWages, []CourtSettledWage{{LaborID: 145, Owed: "6 coins", Since: courtMorning.UTC().Format(time.RFC3339Nano)}}) {
		t.Fatalf("recovered wages = %v", r.RecoveredSettledWages)
	}
	r.Recovered = true
	again, _, c2 := owedInCourt(t, 100)
	if _, err := ApplyCourtRuling(c2.ID, r, at).Fn(again); err != nil || len(again.WageDebts) != 0 {
		t.Errorf("recovery: %v, debts %v", err, again.WageDebts)
	}
	// Paid another way since the crash: for the operator, and nothing moves.
	paid, _, c3 := owedInCourt(t, 100)
	paid.WageDebts = nil
	if _, err := ApplyCourtRuling(c3.ID, r, at).Fn(paid); err == nil || paid.Actors["josiah"].Coins != 100 {
		t.Errorf("a wage that is no longer owed: err %v, purse %d", err, paid.Actors["josiah"].Coins)
	}
	// The crash also took back 4 coins that he had paid before the ruling on the last 2.
	more, _, c4 := owedInCourt(t, 100)
	more.WageDebts[145].Coins = 10
	if _, err := ApplyCourtRuling(c4.ID, r, at).Fn(more); err == nil || more.Actors["josiah"].Coins != 100 || more.WageDebts[145].Coins != 10 {
		t.Errorf("a wage with another sum: err %v, purse %d, debt %+v", err, more.Actors["josiah"].Coins, more.WageDebts[145])
	}
	// Another wage of the same two, with the same number and the same sum.
	other, _, c5 := owedInCourt(t, 100)
	other.WageDebts[145].Since = courtMorning.Add(-72 * time.Hour)
	if _, err := ApplyCourtRuling(c5.ID, r, at).Fn(other); err == nil || other.Actors["josiah"].Coins != 100 || other.WageDebts[145] == nil {
		t.Errorf("another wage with this number: err %v, purse %d, debts %v", err, other.Actors["josiah"].Coins, other.WageDebts)
	}
	for _, bad := range []string{`[]`, `null`, `7`, `[145]`, `[{"labor_id":1.5,"owed":"x","since":"y"}]`, `[{"labor_id":0,"owed":"x","since":"y"}]`, `[{"labor_id":"145","owed":"x","since":"y"}]`,
		`[{"labor_id":145}]`, `[{"labor_id":145,"owed":"x"}]`, `[{"labor_id":145,"owed":"x","since":"y"},{"labor_id":145,"owed":"x","since":"y"}]`} {
		var v any
		if err := json.Unmarshal([]byte(bad), &v); err != nil {
			t.Fatal(err)
		}
		if _, err := courtRecordedSettledWages(map[string]any{"settled_wages": v}); err == nil {
			t.Errorf("settled_wages %s was read", bad)
		}
	}
}

func TestCourtOpenOrdersBetween_ListsUnpaidWages(t *testing.T) {
	w, _, _ := owedInCourt(t, 100)
	for _, pair := range [][2]ActorID{{"josiah", "lewis"}, {"lewis", "josiah"}} {
		res, err := CourtOpenOrdersBetween(pair[0], pair[1]).Fn(w)
		if err != nil {
			t.Fatal(err)
		}
		if got := res.(string); !strings.Contains(got, "- Wage 145. Josiah Thorne still owes Lewis Walker 6 coins") || !strings.Contains(got, "settles_wages") {
			t.Errorf("read of %v = %q", pair, got)
		}
	}
	res, _ := CourtOpenOrdersBetween("josiah", "gideon").Fn(w)
	if strings.Contains(res.(string), "Wage") {
		t.Errorf("a wage of two others is listed: %q", res)
	}
}

// What a villager reads of a late payment when the Magistrate asks: both sides the same.
func TestCourtPaidText_LateWage(t *testing.T) {
	row := CourtRecordRow{ActorID: "malcolm", Kind: ActionTypePaid, At: wageDebtNow,
		Payload: map[string]any{"amount": float64(5), "wage_labor_id": float64(145), "for": "wages owed for work, with 1 coin still to pay"}}
	for me, want := range map[ActorID]string{
		"malcolm": "You paid Silence Walker 5 coins for wages owed for work, with 1 coin still to pay.",
		"silence": "Malcolm Reid paid you 5 coins for wages owed for work, with 1 coin still to pay.",
	} {
		other := map[ActorID]string{"malcolm": "Silence Walker", "silence": "Malcolm Reid"}[me]
		if got := courtDealingText(me, other, row, []CourtRecordRow{row}, nil); got != want {
			t.Errorf("%s reads %q, want %q", me, got, want)
		}
	}
}

// The remembered facts name what is left, and stay whole with a long list of goods.
func TestWagePaidFacts(t *testing.T) {
	e, s := wagePaidFacts(nil, "Malcolm Reid", "Silence Walker", 5, nil, &WageDebt{Coins: 1})
	if e != "I paid Silence Walker 5 coins of the wage I owed. I still owe 1 coin." || s != "Malcolm Reid paid me 5 coins of the wage I was owed. I am still owed 1 coin." {
		t.Errorf("in part: %q / %q", e, s)
	}
	e, s = wagePaidFacts(nil, "Malcolm Reid", "Silence Walker", 1, nil, &WageDebt{})
	if e != "I paid Silence Walker 1 coin that I owed for work. Nothing is owed on it any more." || s != "Malcolm Reid paid me 1 coin that was owed for my work. Nothing is owed on it any more." {
		t.Errorf("in full: %q / %q", e, s)
	}
	many := make([]ItemKindQty, MaxPayWithItemPayItems)
	for i := range many {
		many[i] = ItemKindQty{Kind: ItemKind(strings.Repeat(string(rune('a'+i)), 30)), Qty: 3}
	}
	if e, s = wagePaidFacts(nil, "Malcolm Reid", "Silence Walker", 5, many, &WageDebt{Coins: 1, Goods: many}); !fitsFact(e) || !fitsFact(s) {
		t.Errorf("facts of %d and %d characters", len(e), len(s))
	}
}
