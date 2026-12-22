package sim_test

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pay_offer_lines_test.go — LLM-1316. A buyer's own offer for several goods under
// one payment, through every way it can end. The trigger is the Inn on 2026-12-15:
// Hannah Boggs bargained with Josiah Thorne for 5 sacks of flour and 2 cuts of meat at 52 coins,
// could put only the flour in the offer, and then paid for the meat a second time.

type goodsWant = map[sim.ItemKind]int

// buildFlourAndMeatWorld is Hannah (buyer, 80 coins) and Josiah (seller) in one
// conversation, with Anne beside them. The subscribers that remember a trade are
// wired, as they are live.
func buildFlourAndMeatWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "hannah", displayName: "Hannah Boggs", kind: sim.KindNPCShared, huddleID: "h1", coins: 80},
		{id: "josiah", displayName: "Josiah Thorne", kind: sim.KindNPCStateful, huddleID: "h1", coins: 10,
			inventory: map[sim.ItemKind]int{"flour": 20, "meat": 6, "stew": 4, "nail": 9}},
		{id: "anne", displayName: "Anne Walker", kind: sim.KindNPCShared, huddleID: "h1", coins: 5},
	})
	mustSend(t, w, func(world *sim.World) {
		good := func(kind sim.ItemKind, singular, plural string) {
			world.ItemKinds[kind] = &sim.ItemKindDef{Name: kind, DisplayLabel: string(kind), DisplayLabelSingular: singular,
				DisplayLabelPlural: plural, Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}}
		}
		good("flour", "sack of flour", "sacks of flour")
		good("meat", "cut of meat", "cuts of meat")
		good("nail", "nail", "nails")
		world.Actors["josiah"].WorkStructureID = "general_store"
		sim.RegisterOutOfStockSubscriber(world)
		sim.RegisterSaleStandoffSubscriber(world)
		sim.RegisterTradeReversalSubscriber(world)
	})
	return w, stop
}

var flourAndMeat = []sim.QuoteLineInput{{ItemName: "flour", Qty: 5}, {ItemName: "meat", Qty: 2}}

// lotCall is one pay_with_item call from Hannah to Josiah; send makes it.
type lotCall struct {
	item      string
	qty       int
	lines     []sim.QuoteLineInput
	amount    int
	consume   bool
	consumers []string
	payItems  []sim.PayItemInput
	quote     sim.QuoteID
	parent    sim.LedgerID
	days      int
	deposit   int
}

func (c lotCall) send(w *sim.World) (sim.PayWithItemResult, error) {
	res, err := w.Send(sim.PayWithItem("hannah", "Josiah Thorne", c.item, c.qty, c.amount, c.consume, c.consumers, c.payItems,
		c.quote, c.parent, "", time.Now().UTC(), sim.PayWithItemOpts{Lines: c.lines, ReadyInDays: c.days, Deposit: c.deposit}))
	if err != nil {
		return sim.PayWithItemResult{}, err
	}
	return res.(sim.PayWithItemResult), nil
}

func (c lotCall) mustSend(t *testing.T, w *sim.World) sim.PayWithItemResult {
	t.Helper()
	res, err := c.send(w)
	if err != nil {
		t.Fatalf("pay_with_item %+v: %v", c, err)
	}
	return res
}

func placeFlourAndMeat(t *testing.T, w *sim.World) sim.LedgerID {
	t.Helper()
	res := lotCall{lines: flourAndMeat, amount: 52}.mustSend(t, w)
	if res.State != sim.PayLedgerStatePending {
		t.Fatalf("offer state = %q, want pending", res.State)
	}
	return res.LedgerID
}

// wantHoldings checks coins and the given goods; a good left out is not checked.
func wantHoldings(t *testing.T, w *sim.World, id sim.ActorID, coins int, goods goodsWant) {
	t.Helper()
	got := readBundleActorState(t, w, id)
	if got.coins != coins {
		t.Errorf("%s coins = %d, want %d", id, got.coins, coins)
	}
	for kind, n := range goods {
		if got.inv[kind] != n {
			t.Errorf("%s %s = %d, want %d", id, kind, got.inv[kind], n)
		}
	}
}

func wantNothingMoved(t *testing.T, w *sim.World) {
	t.Helper()
	wantHoldings(t, w, "hannah", 80, goodsWant{"flour": 0, "meat": 0})
	wantHoldings(t, w, "josiah", 10, goodsWant{"flour": 20, "meat": 6})
}

func wantState(t *testing.T, what string, state any, err error, want sim.PayLedgerState) {
	t.Helper()
	if err != nil || state != want {
		t.Fatalf("%s = %v, %v, want %q", what, state, err, want)
	}
}

func remembers(t *testing.T, w *sim.World, id sim.ActorID, key sim.ObservedStateKey) bool {
	t.Helper()
	var out bool
	mustSend(t, w, func(world *sim.World) { out = world.Actors[id].Observed.Active(key, time.Now().UTC()) })
	return out
}

// factsAbout returns everything subject remembers of other, as one text.
func factsAbout(t *testing.T, w *sim.World, subject, other sim.ActorID) string {
	t.Helper()
	var out []string
	mustSend(t, w, func(world *sim.World) {
		if rel := world.Actors[subject].Relationships[other]; rel != nil {
			for _, f := range rel.SalientFacts {
				out = append(out, f.Text)
			}
		}
	})
	return strings.Join(out, "\n")
}

// TestOfferForSeveralGoods_SettlesOnce is the 2026-12-15 exchange with the offer
// Hannah meant: one offer, one payment, both goods.
func TestOfferForSeveralGoods_SettlesOnce(t *testing.T) {
	w, stop := buildFlourAndMeatWorld(t)
	defer stop()
	events := capturePayWithItemEvents(t, w)
	id := placeFlourAndMeat(t, w)

	wantLines := []sim.QuoteLine{{ItemKind: "flour", Qty: 5}, {ItemKind: "meat", Qty: 2}}
	entry := ledgerState(t, w, id)
	if entry.ItemKind != "" || entry.Qty != 0 || !reflect.DeepEqual(entry.Lines, wantLines) || entry.Amount != 52 {
		t.Fatalf("entry = %+v, want the two lines at 52 and empty scalars", entry)
	}
	if len(events.Offer) != 1 || !reflect.DeepEqual(events.Offer[0].Lines, wantLines) || events.Offer[0].Goods != "5 sacks of flour and 2 cuts of meat" {
		t.Errorf("PayOfferReceived = %+v, want both goods", events.Offer)
	}
	// Her words and her offer now agree, so there is nothing to warn about.
	var words sim.DealWords
	mustSend(t, w, func(world *sim.World) {
		words = sim.DealWordsFor(world, id, "Five sacks of your flour at eight coin the sack, and two cuts of meat at six — fifty-two coin counted clean into your hand")
	})
	if len(words.Named) != 0 {
		t.Errorf("deal words = %+v, want none", words)
	}

	state, err := w.Send(sim.AcceptPay("josiah", id, time.Now().UTC()))
	wantState(t, "accept", state, err, sim.PayLedgerStateAccepted)
	wantHoldings(t, w, "hannah", 28, goodsWant{"flour": 5, "meat": 2})
	wantHoldings(t, w, "josiah", 62, goodsWant{"flour": 15, "meat": 4})
	if len(events.Resolved) != 1 || !reflect.DeepEqual(events.Resolved[0].Lines, wantLines) || events.Resolved[0].Charged != 52 {
		t.Errorf("PayWithItemResolved = %+v, want both goods and 52 charged", events.Resolved)
	}
	if got, want := factsAbout(t, w, "hannah", "josiah"), "I paid Josiah Thorne 52 coins for 5 sacks of flour and 2 cuts of meat."; !strings.Contains(got, want) {
		t.Errorf("Hannah remembers %q, want %q", got, want)
	}
	for _, kind := range []sim.ItemKind{"flour", "meat"} {
		if !remembers(t, w, "josiah", sim.ObservedStateKey{PeerID: "hannah", ItemKind: kind, Condition: sim.ObservedSoldToPeer}) {
			t.Errorf("Josiah does not remember selling Hannah %s", kind)
		}
	}
	if _, err := w.Send(sim.AcceptPay("josiah", id, time.Now().UTC())); err == nil {
		t.Error("a settled offer was accepted a second time")
	}
}

// TestOfferLines_HowTheGoodsAreWritten: the same goods however they are written,
// and no guess where the two forms disagree.
func TestOfferLines_HowTheGoodsAreWritten(t *testing.T) {
	two := []sim.QuoteLine{{ItemKind: "flour", Qty: 5}, {ItemKind: "meat", Qty: 2}}
	withSecond := func(item string, qty int) []sim.QuoteLineInput {
		return []sim.QuoteLineInput{{ItemName: "flour", Qty: 5}, {ItemName: item, Qty: qty}}
	}
	for _, tc := range []struct {
		name      string
		call      lotCall
		item      sim.ItemKind // one-good result
		qty       int
		lines     []sim.QuoteLine // several-good result
		wantError string
	}{
		{name: "one line is item and qty", call: lotCall{lines: flourAndMeat[:1]}, item: "flour", qty: 5},
		{name: "repeats of one good add up", call: lotCall{lines: []sim.QuoteLineInput{{ItemName: "flour", Qty: 2}, {ItemName: "sacks of flour", Qty: 3}}}, item: "flour", qty: 5},
		{name: "repeats inside a longer list add up", call: lotCall{lines: []sim.QuoteLineInput{{ItemName: "flour", Qty: 2}, {ItemName: "meat", Qty: 2}, {ItemName: "Flour", Qty: 3}}}, lines: two},
		{name: "item and qty that repeat a line", call: lotCall{item: "flour", qty: 5, lines: flourAndMeat}, lines: two},
		{name: "item alone that repeats a line", call: lotCall{item: "meat", lines: flourAndMeat}, lines: two},
		{name: "item that is not in lines", call: lotCall{item: "nail", qty: 3, lines: flourAndMeat}, wantError: "name every good you want in lines"},
		{name: "qty that disagrees with its line", call: lotCall{item: "flour", qty: 4, lines: flourAndMeat}, wantError: "name every good you want in lines"},
		{name: "a line with no quantity", call: lotCall{lines: withSecond("meat", 0)}, wantError: "needs a qty"},
		{name: "a good that does not exist", call: lotCall{lines: withSecond("fizzbuzz", 1)}, wantError: `unknown item kind "fizzbuzz"`},
		{name: "coins as a good", call: lotCall{lines: withSecond("coins", 1)}, wantError: "coins aren't a good to buy"},
		{name: "a deposit on several goods", call: lotCall{lines: flourAndMeat, deposit: 5}, wantError: "a deposit is for one good"},
		{name: "several goods booked ahead", call: lotCall{lines: flourAndMeat, days: 2}, wantError: "only a room can be booked ahead"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			tc.call.amount = 52
			res, err := tc.call.send(w)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("err = %v, want %q", err, tc.wantError)
				}
				if n := len(readPayLedger(t, w)); n != 0 {
					t.Errorf("%d ledger entries after a refusal, want none", n)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			e := ledgerState(t, w, res.LedgerID)
			if e.ItemKind != tc.item || e.Qty != tc.qty || !reflect.DeepEqual(e.Lines, tc.lines) {
				t.Errorf("entry holds %q ×%d, lines %v; want %q ×%d, lines %v", e.ItemKind, e.Qty, e.Lines, tc.item, tc.qty, tc.lines)
			}
		})
	}
}

// TestOfferLines_ServicesAreSoldAlone: a room, a mend and the wright's work each
// settle their own way, so none of them can be one of several goods.
func TestOfferLines_ServicesAreSoldAlone(t *testing.T) {
	for _, capability := range []string{"service", "lodging", sim.CapabilityMending, sim.CapabilityBusinessRepair} {
		t.Run(capability, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			mustSend(t, w, func(world *sim.World) {
				world.ItemKinds["favor"] = &sim.ItemKindDef{Name: "favor", DisplayLabel: "favor", Capabilities: []string{capability}}
			})
			_, err := lotCall{lines: []sim.QuoteLineInput{{ItemName: "flour", Qty: 1}, {ItemName: "favor", Qty: 1}}, amount: 9}.send(w)
			if err == nil || !strings.Contains(err.Error(), "favor can't share an offer with other goods") {
				t.Errorf("err = %v, want the sold-alone refusal", err)
			}
		})
	}
}

// TestOfferForSeveralGoods_ShortOfOne: the offer moves whole or not at all. Short
// of any good, the seller is told which, the offer stays open for them to decline,
// and nothing moves.
func TestOfferForSeveralGoods_ShortOfOne(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*sim.World)
		want   []string
	}{
		{"none of the second good", func(w *sim.World) { delete(w.Actors["josiah"].Inventory, "meat") }, []string{"you hold no meat"}},
		{"too little of the first", func(w *sim.World) { w.Actors["josiah"].Inventory["flour"] = 3 }, []string{"enough flour (have 3, need 5)"}},
		{"both short", func(w *sim.World) {
			w.Actors["josiah"].Inventory["flour"] = 3
			delete(w.Actors["josiah"].Inventory, "meat")
		}, []string{"enough flour", "you hold no meat"}},
		{"the second good is owed on an order", func(w *sim.World) {
			w.Orders[900] = &sim.Order{ID: 900, State: sim.OrderStateReady, SellerID: "josiah", BuyerID: "anne", Item: "meat", Qty: 5, ConsumerIDs: []sim.ActorID{"anne"}}
		}, []string{"enough meat (have 6, 5 of them owed on orders, need 2)"}},
		{"a good he makes is still not a commission", func(w *sim.World) {
			delete(w.Actors["josiah"].Inventory, "meat")
			w.Actors["josiah"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "meat", Source: sim.RestockSourceProduce, Max: 9}}}
			w.Recipes = map[sim.ItemKind]*sim.ItemRecipe{"meat": {OutputItem: "meat", OutputQty: 1, RateQty: 1, RatePerHours: 1}}
		}, []string{"you hold no meat"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			id := placeFlourAndMeat(t, w)
			mustSend(t, w, tc.change)
			holdings := func() [2]pwiBundleState {
				return [2]pwiBundleState{readBundleActorState(t, w, "hannah"), readBundleActorState(t, w, "josiah")}
			}
			before := holdings()
			_, err := w.Send(sim.AcceptPay("josiah", id, time.Now().UTC()))
			var facing sim.ModelFacingError
			if !errors.As(err, &facing) {
				t.Fatalf("accept err = %v, want a model-facing refusal", err)
			}
			for _, want := range append(tc.want, "decline_pay it") {
				if !strings.Contains(facing.Msg, want) {
					t.Errorf("refusal %q lacks %q", facing.Msg, want)
				}
			}
			if strings.Contains(facing.Msg, "counter_pay") {
				t.Errorf("refusal %q names counter_pay, which cannot drop a good", facing.Msg)
			}
			if after := holdings(); !reflect.DeepEqual(before, after) {
				t.Errorf("a refused accept moved something: %+v -> %+v", before, after)
			}
			if st := ledgerState(t, w, id).State; st != sim.PayLedgerStatePending {
				t.Errorf("state = %q, want still pending", st)
			}
		})
	}
}

// TestOfferForSeveralGoods_CounterAtTheOfferedPrice: a counter at or under the
// offer is a yes, so it settles all the goods — or, short of one, fails the offer,
// and Hannah remembers only the good he was out of.
func TestOfferForSeveralGoods_CounterAtTheOfferedPrice(t *testing.T) {
	t.Run("settles", func(t *testing.T) {
		w, stop := buildFlourAndMeatWorld(t)
		defer stop()
		id := placeFlourAndMeat(t, w)
		state, err := w.Send(sim.CounterPay("josiah", id, 50, nil, "", time.Now().UTC()))
		wantState(t, "counter", state, err, sim.PayLedgerStateAccepted)
		wantHoldings(t, w, "hannah", 28, goodsWant{"flour": 5, "meat": 2})
	})
	t.Run("short of one good", func(t *testing.T) {
		w, stop := buildFlourAndMeatWorld(t)
		defer stop()
		id := placeFlourAndMeat(t, w)
		mustSend(t, w, func(world *sim.World) { delete(world.Actors["josiah"].Inventory, "meat") })
		state, err := w.Send(sim.CounterPay("josiah", id, 50, nil, "", time.Now().UTC()))
		wantState(t, "counter", state, err, sim.PayLedgerStateFailedInsufficientStock)
		wantHoldings(t, w, "hannah", 80, goodsWant{"flour": 0, "meat": 0})
		for kind, want := range map[sim.ItemKind]bool{"meat": true, "flour": false} {
			key := sim.ObservedStateKey{StructureID: "general_store", ItemKind: kind, Condition: sim.ObservedOutOfStock}
			if got := remembers(t, w, "hannah", key); got != want {
				t.Errorf("remembers the store out of %s = %v, want %v", kind, got, want)
			}
		}
	})
}

// TestOfferForSeveralGoods_BuyerCannotPay: coins spent since the offer fail it
// whole.
func TestOfferForSeveralGoods_BuyerCannotPay(t *testing.T) {
	w, stop := buildFlourAndMeatWorld(t)
	defer stop()
	if _, err := (lotCall{lines: flourAndMeat, amount: 90}).send(w); err == nil || !strings.Contains(err.Error(), "offer for fewer goods") {
		t.Errorf("an offer over her purse: err = %v, want the fewer-goods steer", err)
	}
	id := placeFlourAndMeat(t, w)
	mustSend(t, w, func(world *sim.World) { world.Actors["hannah"].Coins = 20 })
	state, err := w.Send(sim.AcceptPay("josiah", id, time.Now().UTC()))
	wantState(t, "accept", state, err, sim.PayLedgerStateFailedInsufficientFunds)
	wantHoldings(t, w, "hannah", 20, goodsWant{"flour": 0, "meat": 0})
}

// TestOfferForSeveralGoods_EndsWithoutASale: decline, withdraw and expiry.
func TestOfferForSeveralGoods_EndsWithoutASale(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(sim.LedgerID) sim.Command
		want sim.PayLedgerState
		fact string
	}{
		{"decline", func(id sim.LedgerID) sim.Command { return sim.DeclinePay("josiah", id, "", time.Now().UTC()) },
			sim.PayLedgerStateDeclined, "Josiah Thorne declined my offer of 52 coins for 5 sacks of flour and 2 cuts of meat."},
		{"withdraw", func(id sim.LedgerID) sim.Command { return sim.WithdrawPay("hannah", id, "", time.Now().UTC()) },
			sim.PayLedgerStateWithdrawnByBuyer, ""},
		{"expiry", func(sim.LedgerID) sim.Command {
			return sim.EvaluatePayLedgerSweep(time.Now().UTC().Add(5 * time.Minute))
		},
			sim.PayLedgerStateExpired, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			events := capturePayWithItemEvents(t, w)
			id := placeFlourAndMeat(t, w)
			if _, err := w.Send(tc.end(id)); err != nil {
				t.Fatal(err)
			}
			if st := ledgerState(t, w, id).State; st != tc.want {
				t.Fatalf("state = %q, want %q", st, tc.want)
			}
			wantNothingMoved(t, w)
			if len(events.Resolved) != 1 || len(events.Resolved[0].Lines) != 2 || events.Resolved[0].Goods == "" {
				t.Errorf("resolved event = %+v, want both goods on it", events.Resolved)
			}
			if facts := factsAbout(t, w, "hannah", "josiah"); !strings.Contains(facts, tc.fact) {
				t.Errorf("Hannah remembers %q, want %q", facts, tc.fact)
			}
			// It is over, so she can offer again.
			placeFlourAndMeat(t, w)
		})
	}
}

// TestOfferForSeveralGoods_CounterAndAnswer: a counter re-prices all the goods.
// The answer that lists them settles at the new price. One that pays it all for
// part of them is refused.
func TestOfferForSeveralGoods_CounterAndAnswer(t *testing.T) {
	w, stop := buildFlourAndMeatWorld(t)
	defer stop()
	events := capturePayWithItemEvents(t, w)
	id := placeFlourAndMeat(t, w)
	state, err := w.Send(sim.CounterPay("josiah", id, 60, nil, "", time.Now().UTC()))
	wantState(t, "counter", state, err, sim.PayLedgerStateCountered)
	wantNothingMoved(t, w)
	if len(events.Counter) != 1 || len(events.Counter[0].Lines) != 2 || events.Counter[0].Goods != "5 sacks of flour and 2 cuts of meat" {
		t.Errorf("PayCountered = %+v, want both goods", events.Counter)
	}
	if got, want := factsAbout(t, w, "hannah", "josiah"), "Josiah Thorne countered my offer of 52 coins for 5 sacks of flour and 2 cuts of meat with 60 coins."; !strings.Contains(got, want) {
		t.Errorf("Hannah remembers %q, want %q", got, want)
	}

	for _, part := range []lotCall{
		{item: "flour", qty: 5, amount: 60, parent: id},
		{lines: []sim.QuoteLineInput{{ItemName: "flour", Qty: 5}, {ItemName: "meat", Qty: 1}}, amount: 61, parent: id},
	} {
		if _, err := part.send(w); err == nil || !strings.Contains(err.Error(), "list every one of those goods in lines") {
			t.Errorf("the whole price for part of the goods: err = %v, want a refusal", err)
		}
	}

	answer := lotCall{lines: flourAndMeat, amount: 60, parent: id}.mustSend(t, w)
	if e := ledgerState(t, w, answer.LedgerID); e.ParentID != id || e.Depth != 1 || len(e.Lines) != 2 {
		t.Fatalf("answer = %+v, want a child of offer %d with both goods", e, id)
	}
	state, err = w.Send(sim.AcceptPay("josiah", answer.LedgerID, time.Now().UTC()))
	wantState(t, "accept the answer", state, err, sim.PayLedgerStateAccepted)
	wantHoldings(t, w, "hannah", 20, goodsWant{"flour": 5, "meat": 2})
}

// TestOfferForSeveralGoods_CounterAnswersThatPass: the buyer may still change the
// terms when they answer a counter.
func TestOfferForSeveralGoods_CounterAnswersThatPass(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer lotCall
	}{
		{"part of the goods for less", lotCall{item: "flour", qty: 5, amount: 42}},
		{"other goods at the full price", lotCall{lines: []sim.QuoteLineInput{{ItemName: "flour", Qty: 5}, {ItemName: "nail", Qty: 2}}, amount: 60}},
		{"more of the same for the price", lotCall{lines: []sim.QuoteLineInput{{ItemName: "flour", Qty: 6}, {ItemName: "meat", Qty: 2}}, amount: 60}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			id := placeFlourAndMeat(t, w)
			if _, err := w.Send(sim.CounterPay("josiah", id, 60, nil, "", time.Now().UTC())); err != nil {
				t.Fatal(err)
			}
			tc.answer.parent = id
			tc.answer.mustSend(t, w)
		})
	}
}

// TestOfferForSeveralGoods_OneOpenOfferPerGood: while an offer stands, no second
// one to the same seller may ask for any of its goods, in either order. That pair
// is how the meat was paid for twice.
func TestOfferForSeveralGoods_OneOpenOfferPerGood(t *testing.T) {
	lot := lotCall{lines: flourAndMeat, amount: 52}
	for _, tc := range []struct {
		name          string
		first, second lotCall
		refused       bool
	}{
		{"the lot, then one of its goods", lot, lotCall{item: "meat", qty: 2, amount: 12}, true},
		{"one good, then a lot with it", lotCall{item: "flour", qty: 5, amount: 40}, lot, true},
		{"two lots that share one good", lot, lotCall{lines: []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}, {ItemName: "meat", Qty: 1}}, amount: 9}, true},
		{"shared good, other disposition", lotCall{lines: []sim.QuoteLineInput{{ItemName: "stew", Qty: 1}, {ItemName: "nail", Qty: 1}}, amount: 9}, lotCall{item: "nail", qty: 1, amount: 2}, true},
		{"the lot, then another good", lot, lotCall{item: "nail", qty: 3, amount: 6}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			tc.first.mustSend(t, w)
			_, err := tc.second.send(w)
			if tc.refused != (err != nil) {
				t.Fatalf("second offer err = %v, want refused = %v", err, tc.refused)
			}
			if tc.refused && !strings.Contains(err.Error(), "you already have an offer for") {
				t.Errorf("err = %v, want the standing-offer refusal", err)
			}
		})
	}
}

// TestOfferForSeveralGoods_GatesEveryGood: a gate about the good applies to each
// good in the list, not only the first.
func TestOfferForSeveralGoods_GatesEveryGood(t *testing.T) {
	t.Run("wholesale", func(t *testing.T) {
		w, stop, at := tagWholesaleWorld(t)
		defer stop()
		makeMillTransformer(t, w)
		mustSend(t, w, func(world *sim.World) { world.Actors["moses"].Inventory["water"] = 10 })
		_, err := w.Send(sim.PayWithItem("hannah", "Moses James", "", 0, 6, false, nil, nil, 0, 0, "", at,
			sim.PayWithItemOpts{Lines: []sim.QuoteLineInput{{ItemName: "bread", Qty: 1}, {ItemName: "water", Qty: 3}}}))
		if err == nil || !strings.Contains(err.Error(), "buy your water") {
			t.Fatalf("err = %v, want the wholesale steer naming water", err)
		}
	})
	for _, tc := range []struct {
		name   string
		change func(*sim.World)
		want   string
	}{
		{"a good she sells him in this conversation", func(w *sim.World) {
			w.PayLedger[500] = &sim.PayLedgerEntry{ID: 500, BuyerID: "josiah", SellerID: "hannah", Amount: 9, HuddleID: "h1", SceneID: "sc1",
				Lines: []sim.QuoteLine{{ItemKind: "nail", Qty: 1}, {ItemKind: "meat", Qty: 1}}, State: sim.PayLedgerStateAccepted, ResolvedAt: time.Now().UTC()}
		}, "you're the one selling meat"},
		{"a good she sold him a while ago", func(w *sim.World) {
			w.Actors["hannah"].Observed.Observe(sim.ObservedStateKey{PeerID: "josiah", ItemKind: "meat", Condition: sim.ObservedSoldToPeer}, time.Now().UTC())
		}, "you sold meat to"},
		{"her own ware, which he cannot supply", func(w *sim.World) {
			delete(w.Actors["josiah"].Inventory, "meat")
			w.Actors["hannah"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "meat", Source: sim.RestockSourceProduce, Max: 5}}}
		}, "you sell meat"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			mustSend(t, w, tc.change)
			_, err := lotCall{lines: flourAndMeat, amount: 52}.send(w)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestOfferForSeveralGoods_EatHere: one good that can't be carried away makes the
// whole offer eat-here. What is eaten is eaten; the rest goes into her pack.
func TestOfferForSeveralGoods_EatHere(t *testing.T) {
	w, stop := buildFlourAndMeatWorld(t)
	defer stop()
	mustSend(t, w, func(world *sim.World) { world.Actors["hannah"].Needs = map[sim.NeedKey]int{"hunger": 4} })
	res := lotCall{lines: []sim.QuoteLineInput{{ItemName: "stew", Qty: 1}, {ItemName: "nail", Qty: 3}}, amount: 12}.mustSend(t, w)
	if e := ledgerState(t, w, res.LedgerID); !e.ConsumeNow || !res.EatHereClamped {
		t.Fatalf("consume_now = %v, clamped = %v, want both true", e.ConsumeNow, res.EatHereClamped)
	}
	state, err := w.Send(sim.AcceptPay("josiah", res.LedgerID, time.Now().UTC()))
	wantState(t, "accept", state, err, sim.PayLedgerStateAccepted)
	wantHoldings(t, w, "hannah", 68, goodsWant{"stew": 0, "nail": 3})
	wantHoldings(t, w, "josiah", 22, goodsWant{"stew": 3, "nail": 6})
	if kept := ledgerState(t, w, res.LedgerID).KeptUnits; kept != 3 {
		t.Errorf("KeptUnits = %d, want the 3 nails", kept)
	}

	// Goods nobody eats are never "consumed", whatever the buyer asked.
	takeHome := lotCall{lines: flourAndMeat, amount: 52, consume: true}.mustSend(t, w)
	if ledgerState(t, w, takeHome.LedgerID).ConsumeNow {
		t.Error("an offer for goods nobody eats was placed as eat-here")
	}
}

// TestOfferForSeveralGoods_ForTwoPeople: each person gets every quantity, and the
// stock test counts them all.
func TestOfferForSeveralGoods_ForTwoPeople(t *testing.T) {
	w, stop := buildFlourAndMeatWorld(t)
	defer stop()
	id := lotCall{lines: flourAndMeat, amount: 60, consumers: []string{"Hannah Boggs", "Anne Walker"}}.mustSend(t, w).LedgerID
	mustSend(t, w, func(world *sim.World) { world.Actors["josiah"].Inventory["meat"] = 3 })
	if _, err := w.Send(sim.AcceptPay("josiah", id, time.Now().UTC())); err == nil || !strings.Contains(err.Error(), "have 3, need 4") {
		t.Fatalf("err = %v, want 2 meat each counted for two people", err)
	}
	mustSend(t, w, func(world *sim.World) { world.Actors["josiah"].Inventory["meat"] = 4 })
	state, err := w.Send(sim.AcceptPay("josiah", id, time.Now().UTC()))
	wantState(t, "accept", state, err, sim.PayLedgerStateAccepted)
	wantHoldings(t, w, "hannah", 20, goodsWant{"flour": 5, "meat": 2})
	wantHoldings(t, w, "anne", 5, goodsWant{"flour": 5, "meat": 2})
}

// TestOfferForSeveralGoods_PaidInGoods: the payment side is untouched by lines.
func TestOfferForSeveralGoods_PaidInGoods(t *testing.T) {
	w, stop := buildFlourAndMeatWorld(t)
	defer stop()
	mustSend(t, w, func(world *sim.World) { world.Actors["hannah"].Inventory = map[sim.ItemKind]int{"bread": 6} })
	id := lotCall{lines: flourAndMeat, amount: 10, payItems: []sim.PayItemInput{{Item: "bread", Qty: 4}}}.mustSend(t, w).LedgerID
	state, err := w.Send(sim.AcceptPay("josiah", id, time.Now().UTC()))
	wantState(t, "accept", state, err, sim.PayLedgerStateAccepted)
	wantHoldings(t, w, "hannah", 70, goodsWant{"flour": 5, "meat": 2, "bread": 2})
	wantHoldings(t, w, "josiah", 20, goodsWant{"bread": 4})
}

// TestOfferForSeveralGoods_AgainstABundle: how an offer that lists goods meets a
// bundle the seller has put up (the LLM-561 case: wanting part of it).
func TestOfferForSeveralGoods_AgainstABundle(t *testing.T) {
	all := append([]sim.QuoteLineInput{{ItemName: "nail", Qty: 3}}, flourAndMeat...)
	for _, tc := range []struct {
		name      string
		call      lotCall
		want      sim.PayLedgerState
		wantError string
	}{
		{name: "every good at the price takes the bundle", call: lotCall{lines: all, amount: 50}, want: sim.PayLedgerStateAccepted},
		{name: "every good under the price is a haggle", call: lotCall{lines: all, amount: 45}, want: sim.PayLedgerStatePending},
		{name: "part of it is the buyer's own offer", call: lotCall{lines: flourAndMeat, amount: 50}, want: sim.PayLedgerStatePending},
		{name: "quote_id with the same goods listed", call: lotCall{lines: all, amount: 50, quote: 7}, want: sim.PayLedgerStateAccepted},
		{name: "quote_id with part of the goods listed", call: lotCall{lines: flourAndMeat, amount: 50, quote: 7}, wantError: "quote 7 is taken whole"},
		{name: "quote_id with one good listed", call: lotCall{lines: flourAndMeat[:1], amount: 50, quote: 7}, wantError: "quote 7 is taken whole"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			seedQuote(t, w, sim.SceneQuote{ID: 7, SceneID: "sc1", SellerID: "josiah", TargetBuyer: "hannah", Amount: 50,
				State: sim.SceneQuoteStateActive, ExpiresAt: time.Now().UTC().Add(10 * time.Minute),
				Lines: []sim.QuoteLine{{ItemKind: "meat", Qty: 2}, {ItemKind: "nail", Qty: 3}, {ItemKind: "flour", Qty: 5}}})
			res, err := tc.call.send(w)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("err = %v, want %q", err, tc.wantError)
				}
				wantNothingMoved(t, w)
				return
			}
			wantState(t, "offer", res.State, err, tc.want)
			if tc.want == sim.PayLedgerStateAccepted {
				wantHoldings(t, w, "hannah", 30, goodsWant{"flour": 5, "meat": 2, "nail": 3})
			} else {
				wantNothingMoved(t, w)
			}
		})
	}
}

// TestOfferForSeveralGoods_AnsweredByALot: the seller's lot takes the place of the
// offer when it carries all of its goods, and leaves it when it does not.
func TestOfferForSeveralGoods_AnsweredByALot(t *testing.T) {
	for _, tc := range []struct {
		name string
		lot  []sim.QuoteLineInput
		want sim.PayLedgerState
	}{
		{"with one good more", append([]sim.QuoteLineInput{{ItemName: "nail", Qty: 1}}, flourAndMeat...), sim.PayLedgerStateSupersededByLot},
		{"without one of them", []sim.QuoteLineInput{{ItemName: "flour", Qty: 5}, {ItemName: "nail", Qty: 1}}, sim.PayLedgerStatePending},
		{"with too few of one", []sim.QuoteLineInput{{ItemName: "flour", Qty: 5}, {ItemName: "meat", Qty: 1}}, sim.PayLedgerStatePending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			id := placeFlourAndMeat(t, w)
			res, err := w.Send(sim.SceneQuoteCreate("josiah", tc.lot, 55, false, "Hannah Boggs", nil, time.Now().UTC()))
			if err != nil {
				t.Fatal(err)
			}
			if st := ledgerState(t, w, id).State; st != tc.want {
				t.Errorf("state = %q, want %q", st, tc.want)
			}
			var want []sim.SetAsideOffer
			if tc.want == sim.PayLedgerStateSupersededByLot {
				want = []sim.SetAsideOffer{{LedgerID: id, BuyerID: "hannah", BuyerName: "Hannah Boggs", Goods: "5 sacks of flour and 2 cuts of meat"}}
			}
			if aside := res.(sim.SceneQuoteCreateResult).SetAside; !reflect.DeepEqual(aside, want) {
				t.Errorf("set aside = %+v, want %+v", aside, want)
			}
		})
	}
}

// TestOfferForSeveralGoods_WithdrawnByAQuoteTake: taking the seller's quote for one
// of the goods closes the offer that would charge for it again.
func TestOfferForSeveralGoods_WithdrawnByAQuoteTake(t *testing.T) {
	for _, tc := range []struct {
		name string
		line sim.QuoteLine
		want sim.PayLedgerState
	}{
		{"one of its goods, as many", sim.QuoteLine{ItemKind: "meat", Qty: 2}, sim.PayLedgerStateWithdrawnByBuyer},
		{"one of its goods, fewer", sim.QuoteLine{ItemKind: "meat", Qty: 1}, sim.PayLedgerStatePending},
		{"another good", sim.QuoteLine{ItemKind: "nail", Qty: 2}, sim.PayLedgerStatePending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			id := placeFlourAndMeat(t, w)
			seedQuote(t, w, sim.SceneQuote{ID: 8, SceneID: "sc1", SellerID: "josiah", Lines: []sim.QuoteLine{tc.line}, Amount: 12,
				State: sim.SceneQuoteStateActive, ExpiresAt: time.Now().UTC().Add(10 * time.Minute)})
			res, err := lotCall{amount: 12, quote: 8}.send(w)
			wantState(t, "quote take", res.State, err, sim.PayLedgerStateAccepted)
			if st := ledgerState(t, w, id).State; st != tc.want {
				t.Errorf("state = %q, want %q", st, tc.want)
			}
		})
	}
}

// TestOfferForSeveralGoods_TurnedDownTwice: two refusals are a standoff over each
// good asked for, and over nothing else.
func TestOfferForSeveralGoods_TurnedDownTwice(t *testing.T) {
	w, stop := buildFlourAndMeatWorld(t)
	defer stop()
	for i := 0; i < sim.SaleStandoffDeclineThreshold; i++ {
		if _, err := w.Send(sim.DeclinePay("josiah", placeFlourAndMeat(t, w), "", time.Now().UTC())); err != nil {
			t.Fatal(err)
		}
	}
	for kind, want := range map[sim.ItemKind]bool{"flour": true, "meat": true, "nail": false, "": false} {
		key := sim.ObservedStateKey{StructureID: "general_store", ItemKind: kind, Condition: sim.ObservedSaleStandoff}
		if got := remembers(t, w, "hannah", key); got != want {
			t.Errorf("standoff over %q = %v, want %v", kind, got, want)
		}
	}
}

// TestOfferForSeveralGoods_AnswerBesideAFreshOffer: a countered offer is closed, so
// the buyer may offer for one of its goods again. They may not then also answer the
// counter: both would be open, and both would be paid.
func TestOfferForSeveralGoods_AnswerBesideAFreshOffer(t *testing.T) {
	w, stop := buildFlourAndMeatWorld(t)
	defer stop()
	id := placeFlourAndMeat(t, w)
	if _, err := w.Send(sim.CounterPay("josiah", id, 60, nil, "", time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	fresh := lotCall{item: "flour", qty: 5, amount: 40}.mustSend(t, w).LedgerID
	answer := lotCall{lines: flourAndMeat, amount: 60, parent: id}
	if _, err := answer.send(w); err == nil || !strings.Contains(err.Error(), "this one asks for flour again") {
		t.Fatalf("err = %v, want the standing-offer refusal", err)
	}
	if _, err := w.Send(sim.WithdrawPay("hannah", fresh, "", time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	answer.mustSend(t, w)
}

// TestOfferLines_AnotherBuyersQuoteStaysPrivate: a list that does not match a quote
// is answered with the quote's terms, but only to someone who can take it.
func TestOfferLines_AnotherBuyersQuoteStaysPrivate(t *testing.T) {
	for name, change := range map[string]func(*sim.SceneQuote){
		"for another buyer":        func(q *sim.SceneQuote) { q.TargetBuyer = "anne" },
		"expired":                  func(q *sim.SceneQuote) { q.ExpiresAt = time.Now().UTC().Add(-time.Minute) },
		"already taken":            func(q *sim.SceneQuote) { q.State = sim.SceneQuoteStateTaken },
		"of another scene":         func(q *sim.SceneQuote) { q.SceneID = "sc2" },
		"for other people":         func(q *sim.SceneQuote) { q.ConsumerIDs = []sim.ActorID{"anne"} },
		"for her and one who left": func(q *sim.SceneQuote) { q.ConsumerIDs = []sim.ActorID{"hannah", "gone"} },
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			quote := sim.SceneQuote{ID: 7, SceneID: "sc1", SellerID: "josiah", Amount: 37, State: sim.SceneQuoteStateActive,
				ExpiresAt: time.Now().UTC().Add(10 * time.Minute), Lines: []sim.QuoteLine{{ItemKind: "nail", Qty: 3}, {ItemKind: "stew", Qty: 1}}}
			change(&quote)
			seedQuote(t, w, quote)
			_, err := lotCall{lines: flourAndMeat, amount: 37, quote: 7}.send(w)
			if err == nil {
				t.Fatal("the quote was taken")
			}
			if strings.Contains(err.Error(), "nail") || strings.Contains(err.Error(), "taken whole") {
				t.Errorf("err = %v, which tells the quote's terms", err)
			}
			wantNothingMoved(t, w)
		})
	}
}

// TestOfferForSeveralGoods_LotIsForTheSamePeople: a lot answers a group's offer
// only when it is for that group. Enough goods for both, all handed to one of them,
// is another deal.
func TestOfferForSeveralGoods_LotIsForTheSamePeople(t *testing.T) {
	for _, tc := range []struct {
		name   string
		lot    []sim.QuoteLineInput
		people []string
		want   sim.PayLedgerState
	}{
		{"the buyer's share alone", flourAndMeat, nil, sim.PayLedgerStatePending},
		{"both shares to the buyer", []sim.QuoteLineInput{{ItemName: "flour", Qty: 10}, {ItemName: "meat", Qty: 4}}, nil, sim.PayLedgerStatePending},
		{"a share for each", flourAndMeat, []string{"Anne Walker", "Hannah Boggs"}, sim.PayLedgerStateSupersededByLot},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			id := lotCall{lines: flourAndMeat, amount: 60, consumers: []string{"Hannah Boggs", "Anne Walker"}}.mustSend(t, w).LedgerID
			if _, err := w.Send(sim.SceneQuoteCreate("josiah", tc.lot, 99, false, "Hannah Boggs", tc.people, time.Now().UTC())); err != nil {
				t.Fatal(err)
			}
			if st := ledgerState(t, w, id).State; st != tc.want {
				t.Errorf("state = %q, want %q", st, tc.want)
			}
		})
	}
}

// TestOfferForSeveralGoods_PackCannotHoldIt: a person whose pack cannot take their
// share of the second good stops the whole sale before anything moves.
func TestOfferForSeveralGoods_PackCannotHoldIt(t *testing.T) {
	for name, yes := range map[string]func(sim.LedgerID) sim.Command{
		"accept":                       func(id sim.LedgerID) sim.Command { return sim.AcceptPay("josiah", id, time.Now().UTC()) },
		"counter at the offered price": func(id sim.LedgerID) sim.Command { return sim.CounterPay("josiah", id, 60, nil, "", time.Now().UTC()) },
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := buildFlourAndMeatWorld(t)
			defer stop()
			id := lotCall{lines: flourAndMeat, amount: 60, consumers: []string{"Hannah Boggs", "Anne Walker"}}.mustSend(t, w).LedgerID
			mustSend(t, w, func(world *sim.World) { world.Actors["anne"].Inventory = map[sim.ItemKind]int{"meat": math.MaxInt} })
			if _, err := w.Send(yes(id)); err == nil {
				t.Fatal("the sale went through")
			}
			wantNothingMoved(t, w)
			wantHoldings(t, w, "anne", 5, goodsWant{"flour": 0})
			if st := ledgerState(t, w, id).State; st == sim.PayLedgerStateAccepted {
				t.Error("the refused sale is on record as accepted")
			}
		})
	}
}

// TestDeclinedGiftFactNamesNoPurchase: a gift asks for nothing, so the memory of a
// declined one has no "for".
func TestDeclinedGiftFactNamesNoPurchase(t *testing.T) {
	w, stop := buildFlourAndMeatWorld(t)
	defer stop()
	seedLedgerEntry(t, w, sim.PayLedgerEntry{ID: 70, BuyerID: "hannah", SellerID: "josiah", IsGift: true, HuddleID: "h1", SceneID: "sc1",
		PayItems: []sim.ItemKindQty{{Kind: "bread", Qty: 2}}, State: sim.PayLedgerStatePending, ExpiresAt: time.Now().UTC().Add(time.Minute)})
	if _, err := w.Send(sim.DeclineGift("josiah", 70, "", time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	if got := factsAbout(t, w, "hannah", "josiah"); !strings.Contains(got, "declined my offer of 2 bread.") {
		t.Errorf("Hannah remembers %q, want no purchase in it", got)
	}
}

// TestOfferForSeveralGoods_OtherDispositionIsAnotherDeal: the bundle is to take
// away, the buyer asks to eat there. The seller decides; nothing is taken for them.
func TestOfferForSeveralGoods_OtherDispositionIsAnotherDeal(t *testing.T) {
	for _, tc := range []struct {
		consume bool
		want    sim.PayLedgerState
	}{{false, sim.PayLedgerStateAccepted}, {true, sim.PayLedgerStatePending}} {
		w, stop := buildFlourAndMeatWorld(t)
		mustSend(t, w, func(world *sim.World) { world.Actors["josiah"].Inventory["bread"] = 2 })
		seedQuote(t, w, sim.SceneQuote{ID: 9, SceneID: "sc1", SellerID: "josiah", Amount: 6, State: sim.SceneQuoteStateActive,
			ExpiresAt: time.Now().UTC().Add(10 * time.Minute), Lines: []sim.QuoteLine{{ItemKind: "bread", Qty: 2}, {ItemKind: "nail", Qty: 1}}})
		res, err := lotCall{lines: []sim.QuoteLineInput{{ItemName: "bread", Qty: 2}, {ItemName: "nail", Qty: 1}}, amount: 6, consume: tc.consume}.send(w)
		wantState(t, "offer", res.State, err, tc.want)
		stop()
	}
}
