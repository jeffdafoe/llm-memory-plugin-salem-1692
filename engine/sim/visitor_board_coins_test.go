package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// visitor_board_coins_test.go — LLM-1597: the first 20 coins of a visitor's purse pay only for
// a room, or for food and drink he has on the spot himself.

// boardWorld is a visitor in one conversation with a shopkeeper who has everything he could
// want and a room to let. The goods stand for the live catalog: cheese and journeycake can be
// carried off, stew cannot, and nails and raw meat are never eaten.
func boardWorld(t *testing.T, purse int) (*sim.World, func()) {
	t.Helper()
	stock := map[sim.ItemKind]int{}
	for _, k := range []sim.ItemKind{"stew", "ale", "water", "cheese", "journeycake", "nail", "meat"} {
		stock[k] = 40
	}
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "whitcombe", displayName: "Master Whitcombe", kind: sim.KindNPCShared, huddleID: "h1", coins: purse},
		{id: "hannah", displayName: "Hannah Boggs", kind: sim.KindNPCStateful, huddleID: "h1", inventory: stock},
		{id: "lewis", displayName: "Lewis Walker", kind: sim.KindNPCStateful, huddleID: "h1"},
	})
	addBundleCatalogKinds(t, w, "cheese", "journeycake")
	seedLodgingFixture(t, w, "hannah", []*sim.Room{{ID: 1, StructureID: "inn", Kind: sim.RoomKindPrivate}})
	mustSend(t, w, func(world *sim.World) {
		for _, k := range []sim.ItemKind{"nail", "meat"} {
			world.ItemKinds[k] = &sim.ItemKindDef{Name: k, DisplayLabel: string(k), Category: sim.ItemCategoryMaterial}
		}
		a := world.Actors["whitcombe"]
		a.Needs = map[sim.NeedKey]int{"hunger": 12, "thirst": 6}
		a.VisitorState = &sim.VisitorState{SpendBudget: purse, KeptForBoard: min(purse, 20)}
	})
	return w, stop
}

// purchase is one try of the visitor to buy, by an offer the seller takes.
type purchase struct {
	lines  []sim.QuoteLineInput
	coins  int
	eat    bool
	people []string
}

func (p purchase) try(t *testing.T, w *sim.World) error {
	t.Helper()
	at := time.Now().UTC()
	res, err := w.Send(sim.PayWithItem("whitcombe", "Hannah Boggs", "", 0, p.coins, p.eat, p.people, nil, 0, 0, "", at,
		sim.PayWithItemOpts{Lines: p.lines}))
	if err != nil {
		return err
	}
	r := res.(sim.PayWithItemResult)
	if r.State == sim.PayLedgerStatePending {
		if _, err := w.Send(sim.AcceptPay("hannah", r.LedgerID, at)); err != nil {
			t.Fatalf("AcceptPay: %v", err)
		}
		if got := readPayLedger(t, w)[r.LedgerID].State; got != sim.PayLedgerStateAccepted {
			t.Fatalf("the offer he could make = %q at the accept, want accepted: the two gates disagree", got)
		}
	}
	return nil
}

func lots(kindQty ...any) []sim.QuoteLineInput {
	var out []sim.QuoteLineInput
	for i := 0; i < len(kindQty); i += 2 {
		out = append(out, sim.QuoteLineInput{ItemName: kindQty[i].(string), Qty: kindQty[i+1].(int)})
	}
	return out
}

// wantCoins checks what the visitor can put into goods, and what he keeps for bed and board.
func wantCoins(t *testing.T, w *sim.World, when string, goods, kept int) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		a := world.Actors["whitcombe"]
		if g, b := a.SpendableCoins(sim.CoinForGoods), a.SpendableCoins(sim.CoinForBoard); g != goods || b-g != kept {
			t.Errorf("%s: %d for goods and %d kept, want %d and %d", when, g, b-g, goods, kept)
		}
	})
}

// What each purchase is paid from, for a man with 10 coins for goods and 20 kept. All cost 12,
// so the ones that count as goods are refused.
func TestVisitorBoardCoins_WhatCounts(t *testing.T) {
	cases := []struct {
		name  string
		buy   purchase
		board bool
		says  string // in the refusal
	}{
		{"a room", purchase{lines: lots("nights_stay", 1)}, true, ""},
		{"a bowl of stew", purchase{lines: lots("stew", 1), eat: true}, true, ""},
		{"stew and ale", purchase{lines: lots("stew", 1, "ale", 1), eat: true}, true, ""},
		{"stew, named as his own", purchase{lines: lots("stew", 1), eat: true, people: []string{"Master Whitcombe"}}, true, ""},
		{"stew asked for to take away, which it cannot be", purchase{lines: lots("stew", 1)}, true, ""},
		{"cheese to eat here", purchase{lines: lots("cheese", 2), eat: true}, true, ""},

		{"cheese to take away", purchase{lines: lots("cheese", 2)}, false, "consume_now true"},
		{"more cheese than he can eat", purchase{lines: lots("cheese", 30), eat: true}, false, "eat and drink here yourself"},
		{"nails", purchase{lines: lots("nail", 12)}, false, "have 10 to spend, need 12"},
		{"a mixed lot", purchase{lines: lots("stew", 1, "nail", 1), eat: true}, false, "The 20 coins you keep for bed and board"},
		{"stew for a friend", purchase{lines: lots("stew", 1), eat: true, people: []string{"Lewis Walker"}}, false, "eat and drink here yourself"},
		{"stew for both of them", purchase{lines: lots("stew", 1), eat: true, people: []string{"Master Whitcombe", "Lewis Walker"}}, false, "eat and drink here yourself"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := boardWorld(t, 30)
			defer stop()
			tc.buy.coins = 12
			err := tc.buy.try(t, w)
			if tc.board {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				wantCoins(t, w, "after it", 10, 8)
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("err = %v, want a refusal that says %q", err, tc.says)
			}
			if tc.says != "consume_now true" && strings.Contains(err.Error(), "consume_now") {
				t.Errorf("%v: to have it here would not pay for it", err)
			}
			wantCoins(t, w, "after the refusal", 10, 20)
			// Within the coins for goods the same purchase goes through, and leaves the kept part.
			tc.buy.coins = 7
			if err := tc.buy.try(t, w); err != nil {
				t.Fatalf("at 7 coins: %v", err)
			}
			wantCoins(t, w, "after 7 coins of goods", 3, 20)
		})
	}
}

// Bed and board comes out of the kept coins first, so what he may put into goods does not
// shrink while they last; then it comes out of the rest.
func TestVisitorBoardCoins_KeptCoinsGoFirst(t *testing.T) {
	w, stop := boardWorld(t, 40)
	defer stop()
	steps := []struct {
		when        string
		buy         purchase
		goods, kept int
	}{
		{"the room", purchase{lines: lots("nights_stay", 1), coins: 4}, 20, 16},
		{"supper", purchase{lines: lots("stew", 1), coins: 10, eat: true}, 20, 6},
		{"nails", purchase{lines: lots("nail", 5), coins: 5}, 15, 6},
		{"a late bowl, dearer than what is kept", purchase{lines: lots("stew", 1), coins: 9, eat: true}, 12, 0},
		{"nails with the last of it", purchase{lines: lots("nail", 12), coins: 12}, 0, 0},
	}
	for _, s := range steps {
		if err := s.buy.try(t, w); err != nil {
			t.Fatalf("%s: %v", s.when, err)
		}
		wantCoins(t, w, s.when, s.goods, s.kept)
	}
}

// A take of the seller's posted lot asks the same question as an offer of his own, and so does
// a deposit.
func TestVisitorBoardCoins_QuoteTake(t *testing.T) {
	w, stop := boardWorld(t, 20)
	defer stop()
	at := time.Now().UTC()
	post := func(amount int, eat bool, lines ...sim.QuoteLineInput) sim.QuoteID {
		t.Helper()
		res, err := w.Send(sim.SceneQuoteCreate("hannah", lines, amount, eat, "", nil, at))
		if err != nil {
			t.Fatalf("SceneQuoteCreate: %v", err)
		}
		return res.(sim.SceneQuoteCreateResult).QuoteID
	}
	take := func(id sim.QuoteID, amount int, opts sim.PayWithItemOpts) error {
		_, err := w.Send(sim.PayWithItem("whitcombe", "", "", 0, amount, false, nil, nil, id, 0, "", at, opts))
		return err
	}
	unstated := sim.PayWithItemOpts{ConsumeNowUnstated: true}

	goods := post(20, false, lots("cheese", 2, "meat", 3)...)
	err := take(goods, 20, unstated)
	if err == nil || !strings.Contains(err.Error(), "have 0 to spend, need 20") || !strings.Contains(err.Error(), "The 20 coins you keep") {
		t.Fatalf("the live sale of 2026-12-26: err = %v, want it refused with the reason", err)
	}
	if strings.Contains(err.Error(), "consume_now") {
		t.Errorf("%v: the terms of her lot are not his to change", err)
	}
	wantCoins(t, w, "after the refusal", 0, 20)

	if err := take(post(10, true, lots("stew", 1, "ale", 1)...), 10, unstated); err != nil {
		t.Fatalf("supper at her price: %v", err)
	}
	wantCoins(t, w, "after supper", 0, 10)
}

// The three visits that the ticket was written from, purchase by purchase as the pay ledger and
// the action log have them (goods paid with goods left out). It pins which are refused now, and
// what each man still has for a meal.
func TestVisitorBoardCoins_LiveVisits(t *testing.T) {
	type step struct {
		what    string
		buy     purchase
		refused bool
	}
	leg := func(what string, coins int) step {
		return step{what: "buy leg: " + what, buy: purchase{lines: lots("nail", coins), coins: coins}}
	}
	visits := []struct {
		name  string
		purse int
		steps []step
		goods int
		kept  int
	}{
		{"Master Whitcombe, 2026-12-23", 46, []step{
			leg("2 flour", 8), leg("2 flour", 8),
			{what: "10 nails", buy: purchase{lines: lots("nail", 10), coins: 10}},
			// The leg would now find no coin for these four. He had the ten that it was for.
			{what: "buy leg: 4 nails more", buy: purchase{lines: lots("nail", 4), coins: 4}, refused: true},
			{what: "a porridge", buy: purchase{lines: lots("stew", 1), coins: 3, eat: true}},
			{what: "6 journeycakes to take away", buy: purchase{lines: lots("journeycake", 6), coins: 12}, refused: true},
			// Paid with cakes that night, because 1 coin was left.
			{what: "the room", buy: purchase{lines: lots("nights_stay", 1), coins: 4}},
			{what: "a stew", buy: purchase{lines: lots("stew", 1), coins: 6, eat: true}},
			{what: "water for a boy", buy: purchase{lines: lots("water", 1), coins: 1, people: []string{"Lewis Walker"}}, refused: true},
		}, 0, 7},
		{"Tobias Hewes, 2026-12-24", 57, []step{
			{what: "10 parchment", buy: purchase{lines: lots("nail", 10), coins: 10}},
			{what: "2 lockets and 2 charms", buy: purchase{lines: lots("nail", 4), coins: 47}, refused: true},
			// Paid with a silver locket and a whalebone charm that night.
			{what: "the room", buy: purchase{lines: lots("nights_stay", 1), coins: 4}},
			{what: "a stew", buy: purchase{lines: lots("stew", 1), coins: 6, eat: true}},
			{what: "stew and ale", buy: purchase{lines: lots("stew", 1, "ale", 1), coins: 8, eat: true}},
		}, 27, 2},
		{"Master Whitcombe, 2026-12-26", 31, []step{
			leg("11 firewood", 11),
			{what: "2 cheese and 3 meat to take away", buy: purchase{lines: lots("cheese", 2, "meat", 3), coins: 20}, refused: true},
			// Paid with that cheese and meat, and a firewood.
			{what: "an ale", buy: purchase{lines: lots("ale", 1), coins: 1, eat: true}},
			{what: "the room", buy: purchase{lines: lots("nights_stay", 1), coins: 4}},
			{what: "stew and ale", buy: purchase{lines: lots("stew", 1, "ale", 1), coins: 8, eat: true}},
			// The second supper at 10 that he asked for twelve times is still 3 coins too dear.
			{what: "a second supper at 10", buy: purchase{lines: lots("stew", 1, "ale", 1), coins: 10, eat: true}, refused: true},
			{what: "the stew of it alone", buy: purchase{lines: lots("stew", 1), coins: 7, eat: true}},
		}, 0, 0},
	}
	for _, v := range visits {
		t.Run(v.name, func(t *testing.T) {
			w, stop := boardWorld(t, v.purse)
			defer stop()
			for _, s := range v.steps {
				err := s.buy.try(t, w)
				if (err != nil) != s.refused {
					t.Errorf("%s for %d: err = %v, want refused=%v", s.what, s.buy.coins, err, s.refused)
				}
				if err != nil && !strings.Contains(err.Error(), "insufficient coins") {
					t.Errorf("%s: refused for something else: %v", s.what, err)
				}
			}
			wantCoins(t, w, "at the end", v.goods, v.kept)
		})
	}
}

// The doors with no pay_with_item in them.
func TestVisitorBoardCoins_OtherDoors(t *testing.T) {
	at := hiredAt
	hireWorld := func(t *testing.T, wallet, budget, kept int) (*sim.World, func()) {
		w, stop := visitorHireWorld(t, wallet, budget, nil)
		inWorld(t, w, func(world *sim.World) { world.Actors["tobias"].VisitorState.KeptForBoard = kept })
		return w, stop
	}
	kept := func(t *testing.T, w *sim.World) (n int) {
		inWorld(t, w, func(world *sim.World) { n = world.Actors["tobias"].VisitorState.KeptForBoard })
		return n
	}

	t.Run("a bare payment", func(t *testing.T) {
		w, stop := hireWorld(t, 57, 57, 20)
		defer stop()
		if err := spend(t, w, 38); err == nil || !strings.Contains(err.Error(), "only 37 coins to spend") ||
			!strings.Contains(err.Error(), "The 20 coins you keep for bed and board") {
			t.Errorf("38 of 57: err = %v, want a refusal that names both parts", err)
		}
		if err := spend(t, w, 37); err != nil {
			t.Errorf("37 of 57: %v", err)
		}
		wantPurse(t, w, "after it", 20, 0, 0)
	})

	t.Run("a wage, set aside and paid", func(t *testing.T) {
		w, stop := hireWorld(t, 28, 28, 20)
		defer stop()
		if _, err := w.Send(sim.OfferWork("tobias", "Lewis Walker", 9, nil, 240, at)); err == nil ||
			!strings.Contains(err.Error(), "you have only 8 coins") || !strings.Contains(err.Error(), "bed and board") {
			t.Errorf("a wage of 9 out of 8: err = %v", err)
		}
		solicitHire(t, w, "anne", 8)
		wantPurse(t, w, "hired", 28, 0, 1)
		sweepAt(t, w, at.Add(4*time.Hour+time.Minute))
		wantPurse(t, w, "paid", 20, 0, 0)
		if got := readActor(t, w, "anne").Coins; got != 8 || kept(t, w) != 20 {
			t.Errorf("Anne has %d and he keeps %d, want 8 and 20", got, kept(t, w))
		}
	})

	t.Run("a wage given back goes to the rest", func(t *testing.T) {
		w, stop := hireWorld(t, 28, 28, 20)
		defer stop()
		solicitHire(t, w, "anne", 8)
		inWorld(t, w, func(world *sim.World) { delete(world.Actors, "anne") })
		sweepAt(t, w, at.Add(4*time.Hour+time.Minute))
		wantPurse(t, w, "after it", 28, 8, 0)
	})

	t.Run("an operator's grant goes to the rest", func(t *testing.T) {
		w, stop := hireWorld(t, 25, 25, 20)
		defer stop()
		if _, err := w.Send(sim.AdjustActorHoldings("tobias", 10, nil)); err != nil {
			t.Fatalf("AdjustActorHoldings: %v", err)
		}
		wantPurse(t, w, "after it", 35, 15, 0)
	})
}

// The deposit, the balance and the refund of an order for goods all move the coins that are
// not kept for bed and board.
func TestVisitorBoardCoins_OrderForGoods(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), nil, 32, nil)
	defer stop()
	at := time.Now().UTC()
	mustSend(t, w, func(world *sim.World) {
		world.Actors["alice"].VisitorState = &sim.VisitorState{SpendBudget: 32, KeptForBoard: 20}
	})
	goodsAndKept := func() (goods, kept int) {
		mustSend(t, w, func(world *sim.World) {
			a := world.Actors["alice"]
			goods, kept = a.SpendableCoins(sim.CoinForGoods), a.VisitorState.KeptForBoard
		})
		return goods, kept
	}
	_, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 15, false, nil, nil, 0, 0, "", at, sim.PayWithItemOpts{Deposit: 13}))
	if err == nil || !strings.Contains(err.Error(), "for the deposit (have 12 to spend, need 13)") || !strings.Contains(err.Error(), "bed and board") {
		t.Errorf("a deposit of 13 out of 12: err = %v", err)
	}
	commissionOfferWithDeposit(t, w, 1, "nail", 1, 15, 5, at)
	if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	if goods, kept := goodsAndKept(); goods != 7 || kept != 20 {
		t.Errorf("after the deposit: %d for goods, %d kept; want 7 and 20", goods, kept)
	}
	// The balance is 10 and he has 7 for goods.
	mustSend(t, w, func(world *sim.World) { world.Actors["smith"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"nail": 1}) })
	if _, err := w.Send(sim.DeliverOrder("smith", 1, at)); err == nil || !strings.Contains(err.Error(), "has 7 coins to spend, needs 10") {
		t.Errorf("the balance out of 7: err = %v", err)
	}
	// It lapses with nothing made, so the deposit comes back. He had the nail for a moment, and
	// the order was given two days more for that.
	mustSend(t, w, func(world *sim.World) { world.Actors["smith"].Goods.Set("nail", 0) })
	if _, err := w.Send(sim.EvaluateOrderSweep(at.Add(72 * time.Hour))); err != nil {
		t.Fatalf("EvaluateOrderSweep: %v", err)
	}
	if goods, kept := goodsAndKept(); goods != 12 || kept != 20 {
		t.Errorf("after the refund: %d for goods, %d kept; want 12 and 20", goods, kept)
	}
}

// He offers for two cheeses to eat here, and has eaten by the time she answers. One of them
// would go into his pack now, so his bed-and-board coins do not pay, and nothing moves.
func TestVisitorBoardCoins_EatenBeforeTheAnswer(t *testing.T) {
	w, stop := boardWorld(t, 20)
	defer stop()
	at := time.Now().UTC()
	res, err := w.Send(sim.PayWithItem("whitcombe", "Hannah Boggs", "cheese", 2, 8, true, nil, nil, 0, 0, "", at))
	if err != nil {
		t.Fatalf("PayWithItem: %v", err)
	}
	mustSend(t, w, func(world *sim.World) { world.Actors["whitcombe"].Needs["hunger"] = 1 })
	id := res.(sim.PayWithItemResult).LedgerID
	if _, err := w.Send(sim.AcceptPay("hannah", id, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	if got := readPayLedger(t, w)[id].State; got != sim.PayLedgerStateFailedInsufficientFunds {
		t.Errorf("offer = %q, want failed_insufficient_funds", got)
	}
	wantCoins(t, w, "after it", 0, 20)
	if got := readHoldings(t, w, "whitcombe").Coins; got != 20 {
		t.Errorf("wallet = %d, want 20", got)
	}
}
