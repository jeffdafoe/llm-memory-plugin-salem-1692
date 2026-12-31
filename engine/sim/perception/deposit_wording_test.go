package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// deposit_wording_test.go — LLM-1424: what a seller reads about an offer he could take
// as an order counts only the units he can spare, as accept does.

// spareStockCase is one situation of the smith Bob, who makes nails, when Alice asks
// for some.
type spareStockCase struct {
	name       string
	held, owed int
	worn       bool // the good is a garment, so he wears one of the units
	qty        int
	eatNow     bool
	barter     bool
	item       sim.ItemKind // "" is nail; "widget" is not his to make
	order      bool         // accept takes it as an order, so a deposit counts
	sold       bool         // accept hands the goods over and charges the whole price
}

var spareStockCases = []spareStockCase{
	{name: "owes none, holds enough", held: 3, qty: 3, sold: true},
	{name: "owes none, holds too few", held: 2, qty: 3, order: true},
	{name: "holds none", qty: 1, order: true},
	{name: "owes some, the rest covers it", held: 5, owed: 2, qty: 3, sold: true},
	{name: "owes some, the rest does not cover it", held: 4, owed: 2, qty: 3, order: true},
	{name: "owes all", held: 1, owed: 1, qty: 1, order: true},
	{name: "owes more than he holds", held: 1, owed: 4, qty: 1, order: true},
	{name: "wears his only one", held: 1, worn: true, qty: 1, order: true},
	{name: "wears one, has another", held: 2, worn: true, qty: 1, sold: true},
	{name: "wears one, owes one", held: 2, owed: 1, worn: true, qty: 1, order: true},
	{name: "owes all, not his to make", held: 1, owed: 1, qty: 1, item: "widget"},
	{name: "owes all, paid in goods", held: 1, owed: 1, qty: 1, barter: true},
	{name: "owes all, to use now", held: 1, owed: 1, qty: 1, eatNow: true},
}

// offerWithDeposit runs the situation in a live world and leaves Alice's offer of 18
// coins, 5 of them down, waiting for Bob.
func (tc spareStockCase) offerWithDeposit(t *testing.T) (*sim.World, func(), sim.LedgerID, time.Time) {
	t.Helper()
	w, stop := buildParityWorld(t, 0)
	now := time.Now().UTC()
	item := tc.item
	if item == "" {
		item = "nail"
	}
	send(t, w, func(world *sim.World) (any, error) {
		world.Actors["bob"].Goods = sim.GoodsOf(map[sim.ItemKind]int{item: tc.held})
		if tc.worn {
			world.ItemKinds[item].WearMinutes = 600 // what makes a kind a garment
		}
		if tc.owed > 0 {
			world.Orders[900] = &sim.Order{
				ID: 900, State: sim.OrderStateReady, SellerID: "bob", BuyerID: "carol",
				Item: item, Qty: tc.owed, ConsumerIDs: []sim.ActorID{"carol"},
				CreatedAt: now, ExpiresAt: now.Add(time.Hour),
			}
		}
		return nil, nil
	})
	send(t, w, func(world *sim.World) (any, error) { return sim.EnsureColocatedHuddle("alice", now).Fn(world) })
	send(t, w, func(world *sim.World) (any, error) {
		alice := world.Actors["alice"]
		// Written to the ledger directly: some of these shapes the pay tool refuses
		// before they reach a seller, and the cue must agree with accept on all.
		e := &sim.PayLedgerEntry{
			ID: 77, BuyerID: "alice", SellerID: "bob", ItemKind: item, Qty: tc.qty, Amount: 18, Deposit: 5,
			ConsumeNow: tc.eatNow, ConsumerIDs: []sim.ActorID{"alice"}, State: sim.PayLedgerStatePending,
			HuddleID: alice.CurrentHuddleID, CreatedAt: now, ExpiresAt: now.Add(3 * time.Minute),
		}
		if tc.barter {
			alice.Goods = sim.GoodsOf(map[sim.ItemKind]int{"widget": 1})
			e.PayItems = []sim.ItemKindQty{{Kind: "widget", Qty: 1}}
		}
		world.PayLedger[77] = e
		return nil, nil
	})
	return w, stop, 77, now
}

// TestOfferIsCommissionShaped_MatchesAccept: the seller reads "N down now as a deposit"
// exactly when accepting charges the deposit. The sim decides that by isCommissionOrder,
// so the test reads what accept took from the buyer's purse.
func TestOfferIsCommissionShaped_MatchesAccept(t *testing.T) {
	for _, tc := range spareStockCases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, id, now := tc.offerWithDeposit(t)
			defer stop()
			snap := w.Published()
			if got := offerIsCommissionShaped(snap, "bob", snap.PayLedger[id]); got != tc.order {
				t.Errorf("offerIsCommissionShaped = %v, want %v", got, tc.order)
			}
			section := promptSection(combinedPrompt(Render(Build(snap, "bob", nil), DefaultRenderConfig())), "## Offers awaiting your decision")
			if got := strings.Contains(section, "5 down now as a deposit, the remaining 13 when they collect"); got != tc.order {
				t.Errorf("deposit wording shown = %v, want %v:\n%s", got, tc.order, section)
			}

			type outcome struct {
				state sim.PayLedgerState
				paid  int
			}
			got := send(t, w, func(world *sim.World) (any, error) {
				before := world.Actors["alice"].Coins
				st, _ := sim.AcceptPay("bob", id, now).Fn(world) // a refusal is an outcome here, not a test error
				state, _ := st.(sim.PayLedgerState)
				return outcome{state: state, paid: before - world.Actors["alice"].Coins}, nil
			}).(outcome)
			wantPaid, wantState := 0, sim.PayLedgerStatePending // refused: the offer still waits for an answer
			switch {
			case tc.order:
				wantPaid, wantState = 5, sim.PayLedgerStateAccepted
			case tc.sold:
				wantPaid, wantState = 18, sim.PayLedgerStateAccepted
			}
			if got.paid != wantPaid || got.state != wantState {
				t.Errorf("accept left state %q and took %d coins, want %q and %d", got.state, got.paid, wantState, wantPaid)
			}
		})
	}
}

// TestGoodShortfall_SpareUnits pins what the offer line says of the seller's stock, and
// that it warns of an order in every situation where accept makes one.
func TestGoodShortfall_SpareUnits(t *testing.T) {
	want := map[string]string{
		"owes none, holds enough":               "",
		"owes none, holds too few":              "you hold only 2 nails: accept, and you take the deposit now and owe Alice 3 nails — all of them, handed over together once you have them",
		"holds none":                            "you hold no nails: accept, and you take the deposit now and owe Alice 1 nail you have yet to make",
		"owes some, the rest covers it":         "",
		"owes some, the rest does not cover it": "you hold 4 nails, 2 of them owed on earlier orders: accept, and you take the deposit now and owe Alice 3 nails — all of them, handed over together once you have them",
		"owes all":                              "you hold 1 nail, but every one is owed on earlier orders: accept, and you take the deposit now and owe Alice 1 nail you have yet to make",
		"owes more than he holds":               "you hold 1 nail, but every one is owed on earlier orders: accept, and you take the deposit now and owe Alice 1 nail you have yet to make",
		"wears his only one":                    "you hold 1 nail, your own clothes: accept, and you take the deposit now and owe Alice 1 nail you have yet to make",
		"wears one, has another":                "",
		"wears one, owes one":                   "you hold 2 nails, 1 of them owed on earlier orders and 1 your own clothes: accept, and you take the deposit now and owe Alice 1 nail you have yet to make",
		"owes all, not his to make":             "you hold 1 widget, but every one is owed on earlier orders",
		"owes all, paid in goods":               "you hold 1 nail, but every one is owed on earlier orders",
		"owes all, to use now":                  "you hold 1 nail, but every one is owed on earlier orders",
	}
	for _, tc := range spareStockCases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, _, _ := tc.offerWithDeposit(t)
			defer stop()
			section := promptSection(combinedPrompt(Render(Build(w.Published(), "bob", nil), DefaultRenderConfig())), "## Offers awaiting your decision")
			line, _, _ := strings.Cut(section[strings.Index(section, "1. "):], "\n")
			_, held, _ := strings.Cut(line, " — you hold ")
			if held != "" {
				held = "you hold " + held
			}
			// A ready time may follow; it has its own tests.
			if (want[tc.name] == "") != (held == "") || !strings.HasPrefix(held, want[tc.name]) {
				t.Errorf("line says %q\nwant %q\n%s", held, want[tc.name], line)
			}
			if !tc.order && strings.Contains(held, "accept, and you") {
				t.Errorf("an order is promised where accept makes none: %s", line)
			}
		})
	}
}
