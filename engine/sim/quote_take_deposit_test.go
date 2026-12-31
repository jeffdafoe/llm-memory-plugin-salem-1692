package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// quote_take_deposit_test.go — LLM-1124. A deposit on an offer that takes an open
// quote for work still to be done charges only the deposit. The quote-take path
// dropped it and took the whole price at once, so nothing was left to pay at
// delivery and a lapsed order put the whole price at risk.

// takeQuoteModes are the two ways an offer takes an open quote: naming it, and
// matching it with a bare offer on the same terms.
var takeQuoteModes = []struct {
	name     string
	explicit bool
}{
	{"explicit quote_id", true},
	{"auto-match", false},
}

// TestQuoteTake_Deposit_Commission walks the whole deal: alice takes smith's quote
// for a nail he has yet to make with 5 of 15 coins down, then pays the other 10
// when he hands it over.
func TestQuoteTake_Deposit_Commission(t *testing.T) {
	for _, mode := range takeQuoteModes {
		t.Run(mode.name, func(t *testing.T) {
			w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
			defer stop()
			at := time.Now().UTC()
			quoteID := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}}, 15, at)
			var named sim.QuoteID
			if mode.explicit {
				named = quoteID
			}

			res, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 15, false, nil, nil, named, 0, "", at,
				sim.PayWithItemOpts{Deposit: 5}))
			if err != nil {
				t.Fatalf("PayWithItem: %v", err)
			}
			r := res.(sim.PayWithItemResult)
			if !r.FastPath || !r.Commissioned || r.BalanceDue != 10 {
				t.Fatalf("result = %+v, want a fast-path commission with 10 coins still due", r)
			}
			if q, _ := readQuote(t, w, quoteID); q.State != sim.SceneQuoteStateTaken {
				t.Errorf("quote.State = %q, want taken", q.State)
			}
			alice, smith := readHoldings(t, w, "alice"), readHoldings(t, w, "smith")
			if alice.Coins != 45 || smith.Coins != 5 {
				t.Errorf("coins alice=%d smith=%d, want 45 / 5 (only the deposit moved)", alice.Coins, smith.Coins)
			}
			o := readOrders(t, w)[sim.OrderID(r.LedgerID)]
			if o.State != sim.OrderStateReady || o.Amount != 15 || o.Deposit != 5 || sim.OrderBalanceDue(&o) != 10 {
				t.Fatalf("order = %+v, want Ready, 15 coins with 5 down and 10 due", o)
			}

			mustSend(t, w, func(world *sim.World) {
				world.Actors["smith"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"nail": 1})
			})
			if _, err := w.Send(sim.DeliverOrder("smith", o.ID, at.Add(time.Hour))); err != nil {
				t.Fatalf("DeliverOrder: %v", err)
			}
			alice, smith = readHoldings(t, w, "alice"), readHoldings(t, w, "smith")
			if alice.Coins != 35 || smith.Coins != 15 || alice.inv["nail"] != 1 {
				t.Errorf("after delivery alice=%d coins, %d nails, smith=%d coins; want 35, 1, 15 (the balance collected)",
					alice.Coins, alice.inv["nail"], smith.Coins)
			}
		})
	}
}

// TestQuoteTake_Deposit_WrightService is the same deal for the wright's work: a
// deposit on it is always honored, and the job takes the rest.
func TestQuoteTake_Deposit_WrightService(t *testing.T) {
	for _, item := range []sim.ItemKind{"equipment_service", sim.BusinessRepairKind} {
		for _, mode := range takeQuoteModes {
			t.Run(string(item)+" "+mode.name, func(t *testing.T) {
				w, stop := buildWrightWorld(t)
				defer stop()
				at := time.Now().UTC()
				res, err := w.Send(sim.SceneQuoteCreate("lewis", []sim.QuoteLineInput{{ItemName: string(item), Qty: 1}}, 10, false, "", nil, at))
				if err != nil {
					t.Fatalf("SceneQuoteCreate: %v", err)
				}
				var named sim.QuoteID
				if mode.explicit {
					named = res.(sim.SceneQuoteCreateResult).QuoteID
				}

				res, err = w.Send(sim.PayWithItem("ezekiel", "Lewis Walker", string(item), 1, 10, false, nil, nil, named, 0, "", at,
					sim.PayWithItemOpts{Deposit: 4}))
				if err != nil {
					t.Fatalf("PayWithItem: %v", err)
				}
				r := res.(sim.PayWithItemResult)
				if !r.FastPath || !r.ServiceBooked || r.BalanceDue != 6 {
					t.Fatalf("result = %+v, want a fast-path booking with 6 coins still due", r)
				}
				if e, l := coinsOf(t, w, "ezekiel"), coinsOf(t, w, "lewis"); e != 46 || l != 4 {
					t.Errorf("coins ezekiel=%d lewis=%d, want 46 / 4 (only the deposit moved)", e, l)
				}
				o := orderOf(t, w, sim.OrderID(r.LedgerID))
				if o == nil || o.State != sim.OrderStateReady || o.Deposit != 4 || sim.OrderBalanceDue(o) != 6 {
					t.Fatalf("order = %+v, want Ready with 4 down and 6 due", o)
				}
			})
		}
	}
}

// TestQuoteTake_Deposit_GoodsOnHandChargeFullPrice: goods handed over at the take
// are paid in full, whatever deposit the buyer named.
func TestQuoteTake_Deposit_GoodsOnHandChargeFullPrice(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), map[sim.ItemKind]int{"nail": 1}, 50, nil)
	defer stop()
	at := time.Now().UTC()
	quoteID := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}}, 15, at)

	res, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 15, false, nil, nil, quoteID, 0, "", at,
		sim.PayWithItemOpts{Deposit: 5}))
	if err != nil {
		t.Fatalf("PayWithItem: %v", err)
	}
	if r := res.(sim.PayWithItemResult); !r.TookHome || r.BalanceDue != 0 {
		t.Errorf("result = %+v, want the goods handed over with nothing due", r)
	}
	if alice := readHoldings(t, w, "alice"); alice.Coins != 35 || alice.inv["nail"] != 1 {
		t.Errorf("alice = %d coins, %d nails; want 35, 1", alice.Coins, alice.inv["nail"])
	}
}

// TestQuoteTake_Deposit_BundleChargesFullPrice: a bundle is handed over at the
// take, so it is paid in full too.
func TestQuoteTake_Deposit_BundleChargesFullPrice(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNailAndWidget(), map[sim.ItemKind]int{"nail": 1, "widget": 1}, 50, nil)
	defer stop()
	at := time.Now().UTC()
	quoteID := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}, {ItemName: "widget", Qty: 1}}, 15, at)

	if _, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 15, false, nil, nil, quoteID, 0, "", at,
		sim.PayWithItemOpts{Deposit: 5})); err != nil {
		t.Fatalf("PayWithItem: %v", err)
	}
	if alice := readHoldings(t, w, "alice"); alice.Coins != 35 || alice.inv["nail"] != 1 || alice.inv["widget"] != 1 {
		t.Errorf("alice = %d coins, %v; want 35 coins, a nail and a widget", alice.Coins, alice.inv)
	}
}
