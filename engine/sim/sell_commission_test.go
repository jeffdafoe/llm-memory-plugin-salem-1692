package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// sell_commission_test.go — a maker with an empty shelf can offer, with the
// `sell` tool, a good he makes to order, and the buyer's take mints the
// commission order. The sale cue has told him to do exactly that since LLM-619,
// but only the buyer-offer accept path waived stock; quote create refused the
// offer, so Ezekiel Crane retried sell until his turn budget ran out and his
// reply to Elizabeth Ellis was never heard (2026-11-29).

// readQuote returns a copy of one SceneQuote, read on the world goroutine.
func readQuote(t *testing.T, w *sim.World, id sim.QuoteID) (sim.SceneQuote, bool) {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		q := world.Quotes[id]
		if q == nil {
			return nil, nil
		}
		return *q, nil
	}})
	if err != nil {
		t.Fatalf("readQuote: %v", err)
	}
	if res == nil {
		return sim.SceneQuote{}, false
	}
	return res.(sim.SceneQuote), true
}

func produceNailAndWidget() []sim.RestockEntry {
	return []sim.RestockEntry{
		{Item: "nail", Source: sim.RestockSourceProduce, Max: 20},
		{Item: "widget", Source: sim.RestockSourceProduce, Max: 20},
	}
}

// postQuote posts a take-home quote from smith and returns its id.
func postQuote(t *testing.T, w *sim.World, lines []sim.QuoteLineInput, amount int, at time.Time) sim.QuoteID {
	t.Helper()
	res, err := w.Send(sim.SceneQuoteCreate("smith", lines, amount, false, "", nil, at))
	if err != nil {
		t.Fatalf("SceneQuoteCreate: %v", err)
	}
	return res.(sim.SceneQuoteCreateResult).QuoteID
}

// TestSell_Commission_StocklessQuoteTakeMintsOrder: smith makes nails but holds
// none. His quote for 2 posts, survives the coverage reconcile, and alice's take
// moves her coins and mints a Ready commission order for both nails — no goods
// change hands.
func TestSell_Commission_StocklessQuoteTakeMintsOrder(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
	defer stop()
	at := time.Now().UTC()

	qid := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 2}}, 12, at)

	// Every command runs reconcileQuoteCoverage before republish, so this read
	// shows whether the reconcile shortfall'd the stockless lot.
	if q, ok := readQuote(t, w, qid); !ok || q.State != sim.SceneQuoteStateActive {
		t.Fatalf("quote after reconcile = %+v (found %v), want active — a make-to-order lot is never backed by stock", q, ok)
	}

	res, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 2, 12, false, nil, nil, qid, 0, "", at))
	if err != nil {
		t.Fatalf("PayWithItem take: %v", err)
	}
	if r := res.(sim.PayWithItemResult); !r.FastPath || r.State != sim.PayLedgerStateAccepted || !r.Commissioned || r.TookHome {
		t.Fatalf("take result = %+v, want fast-path accepted, commissioned, nothing taken home", r)
	}

	alice := readHoldings(t, w, "alice")
	smith := readHoldings(t, w, "smith")
	if alice.Coins != 38 || smith.Coins != 12 {
		t.Errorf("coins alice=%d smith=%d, want 38 / 12 (prepaid)", alice.Coins, smith.Coins)
	}
	if alice.inv["nail"] != 0 || smith.inv["nail"] != 0 {
		t.Errorf("nails alice=%d smith=%d, want 0 / 0 (nothing forged yet)", alice.inv["nail"], smith.inv["nail"])
	}

	orders := readOrders(t, w)
	if len(orders) != 1 {
		t.Fatalf("orders = %+v, want one commission order", orders)
	}
	for _, o := range orders {
		if o.State != sim.OrderStateReady || o.Item != "nail" || o.Qty != 2 || o.BuyerID != "alice" || o.SellerID != "smith" {
			t.Errorf("order = %+v, want Ready nail×2 alice→smith", o)
		}
		if !o.ExpiresAt.After(at.Add(sim.OrderTTLDefault)) {
			t.Errorf("order window %v must be the forge lead time, not the takeaway TTL", o.ExpiresAt.Sub(at))
		}
	}
	if q, _ := readQuote(t, w, qid); q.State != sim.SceneQuoteStateTaken {
		t.Errorf("quote.State = %q, want taken", q.State)
	}
}

// TestSell_Commission_NotProducedStillRejects: a good the seller does not make
// still needs stock, and at zero the reject says nothing is free to sell rather
// than "quote a smaller quantity".
func TestSell_Commission_NotProducedStillRejects(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
	defer stop()

	_, err := w.Send(sim.SceneQuoteCreate("smith", []sim.QuoteLineInput{{ItemName: "widget", Qty: 1}}, 6, false, "", nil, time.Now().UTC()))
	if err == nil || !strings.Contains(err.Error(), "no widget free to sell") {
		t.Fatalf("err = %v, want 'no widget free to sell'", err)
	}
	if strings.Contains(err.Error(), "smaller quantity") {
		t.Errorf("a zero-stock reject must not suggest a smaller quantity: %q", err)
	}
}

// TestSell_Commission_ConsumeNowTakeNeedsStock: disposition is the buyer's term
// at take. Eating a good on the spot is never a commission, so a consume-now take
// of a portable food the seller makes but holds none of hits the stock gate. (A
// nail cannot show this: LLM-744 settles a good that eases no need take-home
// whatever the buyer asks, so it stays a commission.)
func TestSell_Commission_ConsumeNowTakeNeedsStock(t *testing.T) {
	w, stop := buildCommissionWorld(t, []sim.RestockEntry{{Item: "loaf", Source: sim.RestockSourceProduce, Max: 20}}, nil, 50, nil)
	defer stop()
	at := time.Now().UTC()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds["loaf"] = &sim.ItemKindDef{
			Name: "loaf", DisplayLabel: "Loaf", DisplayLabelSingular: "loaf", DisplayLabelPlural: "loaves",
			Category: sim.ItemCategoryFood, Capabilities: []string{"portable"},
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 10}},
		}
		world.Recipes["loaf"] = &sim.ItemRecipe{OutputItem: "loaf", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 3}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed loaf: %v", err)
	}

	qid := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "loaf", Qty: 1}}, 3, at)
	_, err := w.Send(sim.PayWithItem("alice", "Smith", "loaf", 1, 3, true, nil, nil, qid, 0, "", at))
	if err == nil || !strings.Contains(err.Error(), "doesn't have enough loaf") {
		t.Fatalf("consume-now take: err = %v, want stock reject", err)
	}
	if orders := readOrders(t, w); len(orders) != 0 {
		t.Errorf("orders = %+v, want none", orders)
	}
}

// TestSell_Commission_BundleNeedsStock: a bundle is never a commission (the
// bundle settle path hands goods over at take), so a stockless bundle of goods
// the seller makes still rejects.
func TestSell_Commission_BundleNeedsStock(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNailAndWidget(), nil, 50, nil)
	defer stop()

	_, err := w.Send(sim.SceneQuoteCreate("smith", []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}, {ItemName: "widget", Qty: 1}}, 8, false, "", nil, time.Now().UTC()))
	if err == nil || !strings.Contains(err.Error(), "free to sell") {
		t.Fatalf("stockless bundle: err = %v, want stock reject", err)
	}
}

// TestSell_Commission_StockedLotStillShortfalls: a lot posted FROM stock is not
// a make-to-order lot. If the stock goes before a buyer takes it, the reconcile
// withdraws it as before (LLM-409) instead of letting a take turn it into a
// prepaid order the seller never offered.
func TestSell_Commission_StockedLotStillShortfalls(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), map[sim.ItemKind]int{"nail": 2}, 50, nil)
	defer stop()
	at := time.Now().UTC()

	qid := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 2}}, 12, at)
	if q, _ := readQuote(t, w, qid); q.MakeToOrder {
		t.Fatalf("a lot covered by stock must not be marked make-to-order: %+v", q)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["smith"].Goods.Set("nail", 0)
		return nil, nil
	}}); err != nil {
		t.Fatalf("drain nails: %v", err)
	}
	if q, _ := readQuote(t, w, qid); q.State != sim.SceneQuoteStateShortfall {
		t.Fatalf("quote.State = %q, want shortfall once the stock behind it is gone", q.State)
	}
}

// TestSell_Commission_RawConsumeNowTakeHomeOnlyIsCommission: a buyer who takes a
// make-to-order nail lot with consume_now=true still gets a commission. LLM-744
// settles a good that eases no need take-home, so the effective disposition is
// take-home: coins move, one order is minted, no goods change hands.
func TestSell_Commission_RawConsumeNowTakeHomeOnlyIsCommission(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
	defer stop()
	at := time.Now().UTC()

	qid := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}}, 6, at)
	if q, _ := readQuote(t, w, qid); !q.MakeToOrder {
		t.Fatalf("a stockless lot of a good the seller makes must be marked make-to-order: %+v", q)
	}
	res, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 6, true, nil, nil, qid, 0, "", at))
	if err != nil {
		t.Fatalf("consume-now take of a take-home-only good: %v", err)
	}
	if r := res.(sim.PayWithItemResult); !r.Commissioned || r.TookHome || r.BuyerAte != 0 {
		t.Errorf("take result = %+v, want a commission with nothing handed over or eaten", r)
	}
	if orders := readOrders(t, w); len(orders) != 1 {
		t.Errorf("orders = %+v, want exactly one commission order", orders)
	}
	alice := readHoldings(t, w, "alice")
	if alice.Coins != 44 || alice.inv["nail"] != 0 {
		t.Errorf("alice coins=%d nails=%d, want 44 / 0", alice.Coins, alice.inv["nail"])
	}
}

// TestSell_Commission_MadeBeforeTakeHandsOver: MakeToOrder allows deferred
// fulfilment, it does not force it. If the seller makes the goods before the
// buyer takes the lot, the take hands them over like any stocked sale.
func TestSell_Commission_MadeBeforeTakeHandsOver(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
	defer stop()
	at := time.Now().UTC()

	qid := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 2}}, 12, at)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["smith"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"nail": 2})
		return nil, nil
	}}); err != nil {
		t.Fatalf("forge nails: %v", err)
	}
	res, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 2, 12, false, nil, nil, qid, 0, "", at))
	if err != nil {
		t.Fatalf("take: %v", err)
	}
	if r := res.(sim.PayWithItemResult); !r.TookHome || r.Commissioned {
		t.Errorf("take result = %+v, want a handover (TookHome), not a commission", r)
	}
	if alice := readHoldings(t, w, "alice"); alice.inv["nail"] != 2 {
		t.Errorf("alice.nail = %d, want 2 handed over", alice.inv["nail"])
	}
}
