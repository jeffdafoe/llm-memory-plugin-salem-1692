package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// quote_kept_for_use_test.go — LLM-1255. A seller cannot quote goods he keeps
// for his own use. Live 2026-12-06: Lewis Walker, the wright, sold Hannah Boggs
// the 10 nails he keeps for his mending jobs as "the mending of the Inn". His
// carry line called them "kept to work with — not for trade"; barter and labor
// pay already refused them, but sell did not.

// keptNailsWorld is a seller holding `held` nails with the given policy line
// for nails, and a buyer, in one conversation.
func keptNailsWorld(t *testing.T, held int, entry sim.RestockEntry) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "lewis", displayName: "Lewis", kind: sim.KindNPCShared, huddleID: "h1",
			inventory: map[sim.ItemKind]int{"nail": held}},
		{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1", coins: 50},
	})
	mustSend(t, w, func(world *sim.World) {
		world.ItemKinds["nail"] = &sim.ItemKindDef{Name: "nail", DisplayLabel: "nail", Capabilities: []string{"portable"}}
		world.Actors["lewis"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{entry}}
	})
	return w, stop
}

func quoteNails(w *sim.World, qty int, at time.Time) error {
	_, err := w.Send(sim.SceneQuoteCreate("lewis", []sim.QuoteLineInput{{ItemName: "nail", Qty: qty}}, 16, false, "Hannah", nil, at))
	return err
}

// The wright's nails are a buy line with no recipe: the cap reserves every one
// held, so none is for sale.
func TestQuoteKeptForUse_MakingsRefused(t *testing.T) {
	at := time.Now().UTC()
	w, stop := keptNailsWorld(t, 10, sim.RestockEntry{Item: "nail", Source: sim.RestockSourceBuy, Max: 10})
	defer stop()

	err := quoteNails(w, 10, at)
	if err == nil || !strings.Contains(err.Error(), "kept to work with") {
		t.Fatalf("err = %v, want a refusal naming the nails kept to work with", err)
	}
	if n := len(readLiveQuotes(t, w).Quotes); n != 0 {
		t.Errorf("quotes = %d, want 0", n)
	}
}

// Units held above the reservation are spare and still sell; the refusal names
// how many.
func TestQuoteKeptForUse_SurplusSells(t *testing.T) {
	at := time.Now().UTC()
	w, stop := keptNailsWorld(t, 12, sim.RestockEntry{Item: "nail", Source: sim.RestockSourceBuy, Max: 10})
	defer stop()

	if err := quoteNails(w, 3, at); err == nil || !strings.Contains(err.Error(), "spare only 2") {
		t.Fatalf("err = %v, want a refusal that he can spare only 2", err)
	}
	if err := quoteNails(w, 2, at); err != nil {
		t.Fatalf("quote of the 2 spare nails: %v", err)
	}
}

// Goods a seller makes are his wares: a produce line claims nothing, so the
// smith still sells his own nails.
func TestQuoteKeptForUse_OwnProduceSells(t *testing.T) {
	at := time.Now().UTC()
	w, stop := keptNailsWorld(t, 10, sim.RestockEntry{Item: "nail", Source: sim.RestockSourceProduce, Max: 20})
	defer stop()

	if err := quoteNails(w, 10, at); err != nil {
		t.Fatalf("smith's own nails: %v", err)
	}
}

// code_review: a lot posted from spare units is re-checked at the take. Lewis
// holds 12 and keeps 10; his quote for the 2 spare posts. A job then uses those
// 2 before Hannah takes it. The take is refused, and nothing moves.
func TestQuoteKeptForUse_TakeRechecksSpare(t *testing.T) {
	at := time.Now().UTC()
	w, stop := keptNailsWorld(t, 12, sim.RestockEntry{Item: "nail", Source: sim.RestockSourceBuy, Max: 10})
	defer stop()

	res, err := w.Send(sim.SceneQuoteCreate("lewis", []sim.QuoteLineInput{{ItemName: "nail", Qty: 2}}, 4, false, "Hannah", nil, at))
	if err != nil {
		t.Fatalf("quote of the 2 spare nails: %v", err)
	}
	qid := res.(sim.SceneQuoteCreateResult).QuoteID

	// One command, so the reconcile between commands cannot withdraw the lot
	// first: this pins the take's own gate.
	mustSend(t, w, func(world *sim.World) {
		world.Actors["lewis"].Goods.Set("nail", 10)
		_, err := sim.PayWithItem("hannah", "Lewis", "nail", 2, 4, false, nil, nil, qid, 0, "", at).Fn(world)
		if err == nil || !strings.Contains(err.Error(), "can no longer spare") {
			t.Errorf("take err = %v, want a refusal that he can no longer spare them", err)
		}
		if n := world.Actors["lewis"].Goods.Count("nail"); n != 10 {
			t.Errorf("Lewis nails = %d, want 10 (nothing moved)", n)
		}
		if h := world.Actors["hannah"]; h.Coins != 50 || h.Goods.Count("nail") != 0 {
			t.Errorf("Hannah = %d coins, %d nails; want 50 and 0 (nothing moved)", h.Coins, h.Goods.Count("nail"))
		}
	})
}

// code_review: the commission exemption covers only the forge. The smith makes
// widgets (a wearable kind here) and wears his only one. A quote for one is not
// sold off his back: it posts as made to order.
func TestQuoteKeptForUse_CommissionGoesToTheForge(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNailAndWidget(), map[sim.ItemKind]int{"widget": 1}, 50, nil)
	defer stop()
	at := time.Now().UTC()
	mustSend(t, w, func(world *sim.World) {
		world.ItemKinds["widget"].WearMinutes = 600
	})

	qid := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "widget", Qty: 1}}, 6, at)
	q, ok := readQuote(t, w, qid)
	if !ok || !q.MakeToOrder {
		t.Fatalf("quote = %+v (found %v), want a make-to-order lot — the widget he holds is the one he wears", q, ok)
	}

	// The take pays for a widget yet to be made: the one he wears stays on him.
	res, err := w.Send(sim.PayWithItem("alice", "Smith", "widget", 1, 6, false, nil, nil, qid, 0, "", at))
	if err != nil {
		t.Fatalf("take: %v", err)
	}
	if r := res.(sim.PayWithItemResult); r.State != sim.PayLedgerStateAccepted || !r.Commissioned || r.TookHome {
		t.Fatalf("take result = %+v, want accepted and commissioned, nothing taken home", r)
	}
	alice, smith := readHoldings(t, w, "alice"), readHoldings(t, w, "smith")
	if alice.Coins != 44 || smith.Coins != 6 {
		t.Errorf("coins alice=%d smith=%d, want 44 / 6 (paid now)", alice.Coins, smith.Coins)
	}
	if alice.inv["widget"] != 0 || smith.inv["widget"] != 1 {
		t.Errorf("widgets alice=%d smith=%d, want 0 / 1 (he keeps the one he wears)", alice.inv["widget"], smith.inv["widget"])
	}
	orders := readOrders(t, w)
	if len(orders) != 1 {
		t.Fatalf("orders = %+v, want one commission order", orders)
	}
	for _, o := range orders {
		if o.State != sim.OrderStateReady || o.Item != "widget" || o.Qty != 1 || o.BuyerID != "alice" || o.SellerID != "smith" {
			t.Errorf("order = %+v, want Ready widget×1 alice→smith", o)
		}
	}
}
