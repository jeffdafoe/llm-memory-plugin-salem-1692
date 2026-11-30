package cascade

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// action_log_seller_settled_test.go — LLM-1019. The seller of an ordinary sale
// gets its own `settled` entry and row: a bare pay, an accepted pay-with-item on
// the slow path (accept_pay) and on the fast path (a quote take), and a
// commission accept. The buyer's `paid` entry and row are unchanged, and the
// seller never gets a `paid` row, so the coin record counts each sale once.
//
// These tests drive the real commands (sim.Pay, sim.AcceptPay, sim.PayWithItem)
// with the action-log subscribers attached, so they prove the events the engine
// emits, not hand-built ones.

func durableRowsExceptType(rows []sim.DurableActionLogRow, t sim.ActionType) []sim.DurableActionLogRow {
	var out []sim.DurableActionLogRow
	for _, r := range rows {
		if r.ActionType != t {
			out = append(out, r)
		}
	}
	return out
}

// buildSellerSaleWorld seeds a smith who makes nails (so a stockless accept is a
// commission) and keeps two bowls of stew; it is a shared NPC, so it is also a
// narrative-consolidation candidate. A shared-NPC buyer, Alice, with coins and pebbles to barter, and a
// player, Jefferey (only a player can make a bare pay). All three share huddle h1
// and scene sc1. The two sale subscribers and a recording sink are attached.
func buildSellerSaleWorld(t *testing.T, smithNails int) (*sim.World, *recordingActionLogSink, func()) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"nail":   {Name: "nail", DisplayLabel: "Nail", DisplayLabelSingular: "nail", DisplayLabelPlural: "nails", Category: sim.ItemCategoryMaterial, SortOrder: 310},
		"pebble": {Name: "pebble", DisplayLabel: "Pebble", DisplayLabelSingular: "pebble", DisplayLabelPlural: "pebbles", Category: sim.ItemCategoryMaterial, SortOrder: 330},
		// A food, for an eat-here (consume_now) sale, which mints no Order.
		"stew": {
			Name: "stew", DisplayLabel: "Stew", DisplayLabelSingular: "stew", DisplayLabelPlural: "stew",
			Category: sim.ItemCategoryFood, SortOrder: 110,
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 4}},
		},
	})
	handles.Recipes.Seed(map[sim.ItemKind]*sim.ItemRecipe{
		"nail": {OutputItem: "nail", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
	})
	smithInv := map[sim.ItemKind]int{"stew": 2}
	if smithNails > 0 {
		smithInv["nail"] = smithNails
	}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"smith": {
			ID: "smith", DisplayName: "Smith", Kind: sim.KindNPCShared, State: sim.StateIdle,
			CurrentHuddleID: "h1", WorkStructureID: "forge", Inventory: smithInv,
			RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "nail", Source: sim.RestockSourceProduce, Max: 20}}},
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
		"alice": {
			ID: "alice", DisplayName: "Alice", Kind: sim.KindNPCShared, State: sim.StateIdle,
			CurrentHuddleID: "h1", Coins: 50, Inventory: map[sim.ItemKind]int{"pebble": 3},
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
		"jeff": {
			ID: "jeff", DisplayName: "Jefferey", LoginUsername: "jeff", Kind: sim.KindPC, State: sim.StateIdle,
			CurrentHuddleID: "h1", Coins: 20,
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
	})

	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	stop := func() { cancel(); <-done }

	rec := &recordingActionLogSink{}
	now := time.Now().UTC()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.SetActionLogSink(rec)
		world.Subscribe(sim.SubscriberFunc(handlePaidActionLog))
		world.Subscribe(sim.SubscriberFunc(handlePayResolvedActionLog))
		world.Huddles["h1"] = &sim.Huddle{
			ID:        "h1",
			Members:   map[sim.ActorID]struct{}{"smith": {}, "alice": {}, "jeff": {}},
			StartedAt: now,
		}
		world.Scenes["sc1"] = &sim.Scene{
			ID:       "sc1",
			OriginAt: now,
			Bound:    sim.NewUnboundedBound(),
			Huddles:  map[sim.HuddleID]struct{}{"h1": {}},
		}
		// No index rebuild: LoadWorld already indexed each actor's
		// CurrentHuddleID, and these two maps are not indexed.
		return nil, nil
	}}); err != nil {
		stop()
		t.Fatalf("seed: %v", err)
	}
	return w, rec, stop
}

// seedPendingOffer puts a pending pay-with-item offer from alice to smith on the
// ledger, as a slow-path pay_with_item would have minted it.
func seedPendingOffer(t *testing.T, w *sim.World, e sim.PayLedgerEntry) {
	t.Helper()
	invokeOnWorld(t, w, func(world *sim.World) {
		cp := e
		world.PayLedger[e.ID] = &cp
	})
}

// sellerSettled returns the single settled ring entry and durable row for the
// seller, failing the test when there is not exactly one of each.
func sellerSettled(t *testing.T, w *sim.World, rec *recordingActionLogSink, seller sim.ActorID) (sim.ActionLogEntry, sim.DurableActionLogRow) {
	t.Helper()
	ring := ringEntriesOfType(readActionLog(t, w), sim.ActionTypeSettled)
	rows := durableRowsOfType(rec.snapshot(), sim.ActionTypeSettled)
	if len(ring) != 1 || len(rows) != 1 {
		t.Fatalf("settled ring entries = %+v, durable rows = %+v; want one of each", ring, rows)
	}
	if ring[0].ActorID != seller || rows[0].ActorID != seller {
		t.Fatalf("settled entry actor = %q, row actor = %q, want the seller %q", ring[0].ActorID, rows[0].ActorID, seller)
	}
	// No huddle: the line belongs to the seller's memory, not to the
	// conversation's transcript or talk panel, where the buyer's `paid` line
	// already shows the sale.
	if ring[0].HuddleID != "" || rows[0].HuddleID != "" {
		t.Errorf("settled HuddleID ring=%q row=%q, want empty", ring[0].HuddleID, rows[0].HuddleID)
	}
	if rows[0].Source != "engine" || rows[0].SpeakerName != "Smith" {
		t.Errorf("settled row source/speaker = %q/%q, want engine/Smith", rows[0].Source, rows[0].SpeakerName)
	}
	return ring[0], rows[0]
}

// buyerPaidOnly checks the buyer side is what it was before LLM-1019: one `paid`
// ring entry and one `paid` durable row, both the buyer's, and no `paid` row for
// anyone else.
func buyerPaidOnly(t *testing.T, w *sim.World, rec *recordingActionLogSink, buyer sim.ActorID, wantRecipientID string, wantAmount int) sim.DurableActionLogRow {
	t.Helper()
	ring := ringEntriesOfType(readActionLog(t, w), sim.ActionTypePaid)
	rows := durableRowsOfType(rec.snapshot(), sim.ActionTypePaid)
	if len(ring) != 1 || len(rows) != 1 {
		t.Fatalf("paid ring entries = %+v, durable rows = %+v; want one of each (the buyer's)", ring, rows)
	}
	if ring[0].ActorID != buyer || rows[0].ActorID != buyer {
		t.Fatalf("paid actor ring=%q row=%q, want the buyer %q", ring[0].ActorID, rows[0].ActorID, buyer)
	}
	if ring[0].CounterpartyName != "Smith" || ring[0].Amount != wantAmount || ring[0].HuddleID != "h1" {
		t.Errorf("buyer ring entry = %+v", ring[0])
	}
	p := rows[0].Payload
	if p["recipient"] != "Smith" || p["recipient_actor_id"] != wantRecipientID || p["amount"] != wantAmount || rows[0].HuddleID != "h1" {
		t.Errorf("buyer paid row = %+v", rows[0])
	}
	return rows[0]
}

// noCoinFromSeller checks the in-memory coin record holds the payment once,
// buyer to seller, and nothing from the seller back.
func noCoinFromSeller(t *testing.T, w *sim.World, buyer sim.ActorID, wantPaid int, at time.Time) {
	t.Helper()
	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		d := snap.CoinDealingsFor(buyer, "smith", at.Add(time.Minute))
		if d.PaidCount != 1 || d.PaidTotal != wantPaid || d.ReceivedCount != 0 {
			t.Errorf("%s->smith coin record = %+v, want one %d-coin payment and nothing back", buyer, d, wantPaid)
		}
	})
}

func TestSellerSettled_BarePay(t *testing.T) {
	w, rec, stop := buildSellerSaleWorld(t, 0)
	defer stop()
	at := time.Now().UTC()

	if _, err := w.Send(sim.Pay("jeff", "Smith", 3, "mending the gate.", at)); err != nil {
		t.Fatalf("Pay: %v", err)
	}

	// The payer's own words stay in the payload, not in the memory line: they are
	// player-written, and the line reaches the seller in the engine's voice.
	want := "Jefferey paid you 3 coins."
	e, r := sellerSettled(t, w, rec, "smith")
	if e.Text != want || e.CounterpartyName != "Jefferey" || e.Amount != 3 {
		t.Errorf("seller ring entry = %+v\nwant text %q", e, want)
	}
	p := r.Payload
	if p["settlement"] != "payment" || p["counterparty"] != "Jefferey" || p["counterparty_actor_id"] != "jeff" ||
		p["amount"] != 3 || p["for"] != "mending the gate." || p["text"] != want {
		t.Errorf("seller payload = %+v", p)
	}

	paid := buyerPaidOnly(t, w, rec, "jeff", "smith", 3)
	if paid.Payload["for"] != "mending the gate." {
		t.Errorf("buyer paid payload = %+v", paid.Payload)
	}
	noCoinFromSeller(t, w, "jeff", 3, at)
}

// Slow path: the seller accepts a pending barter offer (coin and goods) for goods
// it holds, so the goods are handed over at accept.
func TestSellerSettled_AcceptedPayWithItem_SlowPath(t *testing.T) {
	w, rec, stop := buildSellerSaleWorld(t, 5)
	defer stop()
	at := time.Now().UTC()
	seedPendingOffer(t, w, sim.PayLedgerEntry{
		ID: 1, BuyerID: "alice", SellerID: "smith", ItemKind: "nail", Qty: 2, Amount: 3,
		PayItems: []sim.ItemKindQty{{Kind: "pebble", Qty: 1}},
		State:    sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute),
		SceneID: "sc1", HuddleID: "h1",
	})

	if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}

	want := "Alice bought 2 nails from you for 1 pebble and 3 coins."
	e, r := sellerSettled(t, w, rec, "smith")
	if e.Text != want || e.CounterpartyName != "Alice" || e.Amount != 3 {
		t.Errorf("seller ring entry = %+v\nwant text %q", e, want)
	}
	p := r.Payload
	if p["settlement"] != "sale" || p["counterparty"] != "Alice" || p["counterparty_actor_id"] != "alice" ||
		p["amount"] != 3 || p["ledger_id"] != sim.LedgerID(1) || p["took_quote"] != false || p["text"] != want {
		t.Errorf("seller payload = %+v", p)
	}
	if goods, _ := p["goods"].([]map[string]any); len(goods) != 1 || goods[0]["item"] != "nail" || goods[0]["qty"] != 2 {
		t.Errorf("seller goods = %+v, want [{nail 2}]", p["goods"])
	}
	if pay, _ := p["pay_items"].([]map[string]any); len(pay) != 1 || pay[0]["item"] != "pebble" || pay[0]["qty"] != 1 {
		t.Errorf("seller pay_items = %+v, want [{pebble 1}]", p["pay_items"])
	}
	if _, ok := p["price"]; ok {
		t.Errorf("seller payload has price %v on a full payment", p["price"])
	}

	paid := buyerPaidOnly(t, w, rec, "alice", "smith", 3)
	if paid.Payload["for"] != "2x nail" || paid.Payload["ledger_id"] != sim.LedgerID(1) {
		t.Errorf("buyer paid payload = %+v", paid.Payload)
	}
	noCoinFromSeller(t, w, "alice", 3, at)
}

// Fast path: the buyer takes the seller's posted quote. The seller does nothing
// at all; this row is its only memory of the sale.
func TestSellerSettled_AcceptedPayWithItem_FastPathQuoteTake(t *testing.T) {
	w, rec, stop := buildSellerSaleWorld(t, 5)
	defer stop()
	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		world.Quotes[8] = &sim.SceneQuote{
			ID: 8, SceneID: "sc1", SellerID: "smith",
			Lines: []sim.QuoteLine{{ItemKind: "nail", Qty: 3}}, Amount: 6, State: sim.SceneQuoteStateActive,
			CreatedAt: at, ExpiresAt: at.Add(10 * time.Minute),
		}
		world.Scenes["sc1"].QuoteIDs = append(world.Scenes["sc1"].QuoteIDs, 8)
	})

	res, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 3, 6, false, nil, nil, 8, 0, "", at))
	if err != nil {
		t.Fatalf("PayWithItem: %v", err)
	}
	if r, ok := res.(sim.PayWithItemResult); !ok || !r.FastPath || r.State != sim.PayLedgerStateAccepted {
		t.Fatalf("PayWithItem result = %+v, want an accepted fast-path take", res)
	}

	want := "Alice bought 3 nails from you for 6 coins."
	e, r := sellerSettled(t, w, rec, "smith")
	if e.Text != want || e.CounterpartyName != "Alice" || e.Amount != 6 {
		t.Errorf("seller ring entry = %+v\nwant text %q", e, want)
	}
	p := r.Payload
	if p["settlement"] != "sale" || p["counterparty_actor_id"] != "alice" || p["amount"] != 6 || p["took_quote"] != true || p["text"] != want {
		t.Errorf("seller payload = %+v", p)
	}
	if goods, _ := p["goods"].([]map[string]any); len(goods) != 1 || goods[0]["item"] != "nail" || goods[0]["qty"] != 3 {
		t.Errorf("seller goods = %+v, want [{nail 3}]", p["goods"])
	}
	if _, ok := p["pay_items"]; ok {
		t.Errorf("seller payload has pay_items %v on a coin-only take", p["pay_items"])
	}

	buyerPaidOnly(t, w, rec, "alice", "smith", 6)
	noCoinFromSeller(t, w, "alice", 6, at)

	// The seller's line reaches its narrative consolidation, and the buyer's
	// consolidation (a huddle-mate) does not carry it.
	res, err = w.Send(sim.FindNarrativeConsolidationCandidates(at.Add(time.Minute), 10))
	if err != nil {
		t.Fatalf("FindNarrativeConsolidationCandidates: %v", err)
	}
	found := map[sim.ActorID]bool{}
	alicePaid := false
	for _, c := range res.([]sim.NarrativeCandidate) {
		for _, ev := range c.Events {
			if ev.ActionType == sim.ActionTypeSettled && ev.Text == want {
				found[c.ActorID] = true
			}
			if c.ActorID == "alice" && ev.ActionType == sim.ActionTypePaid {
				alicePaid = true
			}
		}
	}
	// Alice must be a candidate with her own paid event, so her missing settled
	// line means something.
	if !alicePaid {
		t.Fatalf("alice has no consolidation candidate carrying her paid event: %+v", res)
	}
	if !found["smith"] || found["alice"] {
		t.Errorf("settled line found in consolidation for %v, want smith only", found)
	}
}

// A goods-only barter: no coin moves. The seller's line names the goods it took
// in trade, and the coin record stays empty.
func TestSellerSettled_AcceptedPayWithItem_GoodsOnlyBarter(t *testing.T) {
	w, rec, stop := buildSellerSaleWorld(t, 5)
	defer stop()
	at := time.Now().UTC()
	seedPendingOffer(t, w, sim.PayLedgerEntry{
		ID: 1, BuyerID: "alice", SellerID: "smith", ItemKind: "nail", Qty: 1, Amount: 0,
		PayItems: []sim.ItemKindQty{{Kind: "pebble", Qty: 2}},
		State:    sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute),
		SceneID: "sc1", HuddleID: "h1",
	})

	if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}

	// formatPayment names a pay item by its raw kind, as the buyer's lines do.
	want := "Alice bought 1 nail from you for 2 pebble."
	e, r := sellerSettled(t, w, rec, "smith")
	if e.Text != want || e.Amount != 0 {
		t.Errorf("seller ring entry = %+v\nwant text %q", e, want)
	}
	p := r.Payload
	if p["settlement"] != "sale" || p["amount"] != 0 || p["text"] != want {
		t.Errorf("seller payload = %+v", p)
	}
	if pay, _ := p["pay_items"].([]map[string]any); len(pay) != 1 || pay[0]["item"] != "pebble" || pay[0]["qty"] != 2 {
		t.Errorf("seller pay_items = %+v, want [{pebble 2}]", p["pay_items"])
	}

	buyerPaidOnly(t, w, rec, "alice", "smith", 0)
	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		if d := snap.CoinDealingsFor("alice", "smith", at.Add(time.Minute)); d.PaidCount != 0 || d.ReceivedCount != 0 {
			t.Errorf("alice->smith coin record = %+v, want nothing: no coin moved", d)
		}
	})
}

// An eat-here sale (consume_now) mints no Order. It is still a sale for the
// seller, and the buyer's paid row is still the audit record.
func TestSellerSettled_AcceptedPayWithItem_EatHere(t *testing.T) {
	w, rec, stop := buildSellerSaleWorld(t, 0)
	defer stop()
	at := time.Now().UTC()
	seedPendingOffer(t, w, sim.PayLedgerEntry{
		ID: 1, BuyerID: "alice", SellerID: "smith", ItemKind: "stew", Qty: 1, Amount: 4, ConsumeNow: true,
		State: sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute),
		SceneID: "sc1", HuddleID: "h1",
	})

	countOrders := func() int {
		n := 0
		invokeOnWorld(t, w, func(world *sim.World) { n = len(world.Orders) })
		return n
	}
	ordersBefore := countOrders()
	if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	if n := countOrders(); n != ordersBefore {
		t.Fatalf("orders %d -> %d, want none minted: this test guards the orderless path", ordersBefore, n)
	}

	want := "Alice bought 1 stew from you for 4 coins."
	e, r := sellerSettled(t, w, rec, "smith")
	if e.Text != want || e.Amount != 4 {
		t.Errorf("seller ring entry = %+v\nwant text %q", e, want)
	}
	if p := r.Payload; p["settlement"] != "sale" || p["ledger_id"] != sim.LedgerID(1) || p["text"] != want {
		t.Errorf("seller payload = %+v", p)
	}
	paid := buyerPaidOnly(t, w, rec, "alice", "smith", 4)
	if paid.Payload["consume_now"] != true || paid.Payload["ledger_id"] != sim.LedgerID(1) {
		t.Errorf("buyer paid payload = %+v", paid.Payload)
	}
	noCoinFromSeller(t, w, "alice", 4, at)
}

// A commission: the smith makes nails but holds none, so the accept takes a
// deposit for goods still owed. The line must not say the goods were bought and
// handed over (LLM-1026).
func TestSellerSettled_AcceptedPayWithItem_CommissionSaysGoodsOwed(t *testing.T) {
	w, rec, stop := buildSellerSaleWorld(t, 0)
	defer stop()
	at := time.Now().UTC()
	seedPendingOffer(t, w, sim.PayLedgerEntry{
		ID: 1, BuyerID: "alice", SellerID: "smith", ItemKind: "nail", Qty: 1, Amount: 15, Deposit: 5,
		State: sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute),
		SceneID: "sc1", HuddleID: "h1",
	})

	if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}

	want := "Alice ordered 1 nail from you and paid 5 coins down, with 10 coins more due on delivery."
	e, r := sellerSettled(t, w, rec, "smith")
	if e.Text != want || e.Amount != 5 {
		t.Errorf("seller ring entry = %+v\nwant text %q", e, want)
	}
	p := r.Payload
	if p["settlement"] != "commission" || p["amount"] != 5 || p["price"] != 15 || p["balance_due"] != 10 || p["text"] != want {
		t.Errorf("seller payload = %+v", p)
	}

	buyerPaidOnly(t, w, rec, "alice", "smith", 5)
	noCoinFromSeller(t, w, "alice", 5, at)
}

// A gift rides the same event with the roles inverted (the "buyer" is the
// giver). It is not a sale, so the recipient gets no sale line.
func TestHandlePayResolvedActionLog_GiftWritesNoSellerSettledRow(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })
	invokeOnWorld(t, w, func(world *sim.World) {
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{
			LedgerID: 9, BuyerID: "hannah", SellerID: "bob",
			PayItems:      []sim.ItemKindQty{{Kind: "bread", Qty: 2}},
			TerminalState: sim.PayTerminalStateAccepted, IsGift: true, HuddleID: "h1", At: time.Now().UTC(),
		})
	})
	if n := len(ringEntriesOfType(readActionLog(t, w), sim.ActionTypeSettled)); n != 0 {
		t.Errorf("settled ring entries = %d, want 0 for a gift", n)
	}
	if n := len(durableRowsOfType(rec.snapshot(), sim.ActionTypeSettled)); n != 0 {
		t.Errorf("settled rows = %d, want 0 for a gift", n)
	}
}

// A free settlement (no coin, no goods) and an unknown buyer still read sensibly.
func TestSellerSettledNarrations(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"payment", sim.PaymentSettledNarration("Jefferey", 1), "Jefferey paid you 1 coin."},
		{"payment unknown payer", sim.PaymentSettledNarration("", 2), "Someone paid you 2 coins."},
		{"free take", sim.SaleSettledNarration(&sim.World{}, "Alice", []sim.ItemKindQty{{Kind: "stew", Qty: 1}}, 0, nil), "Alice took 1 stew from you, at no charge."},
		{"bundle", sim.SaleSettledNarration(&sim.World{}, "", []sim.ItemKindQty{{Kind: "stew", Qty: 2}, {Kind: "ale", Qty: 1}}, 5, nil), "A customer bought 2 stew and 1 ale from you for 5 coins."},
		{"commission prepaid", sim.CommissionSettledNarration(&sim.World{}, "Alice", []sim.ItemKindQty{{Kind: "shovel", Qty: 3}}, 9, nil, 0), "Alice ordered 3 shovel from you and paid 9 coins in advance."},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}
