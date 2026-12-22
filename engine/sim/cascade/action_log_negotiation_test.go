package cascade

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log_negotiation_test.go — LLM-283: the offered / declined / countered
// subscribers make a pay-ledger haggle visible in the Village feed. Each asserts
// the in-memory ring row (what the feed renders) AND the durable mirror payload
// (the ledger_id-keyed barter-tracing side benefit), plus the terminal-state and
// gift filters that keep the rows scoped to genuine purchase negotiation.

type negotiationPayload struct {
	LedgerID       uint64 `json:"ledger_id"`
	Item           string `json:"item"`
	Qty            int    `json:"qty"`
	Amount         int    `json:"amount"`
	OriginalAmount int    `json:"original_amount"`
	Buyer          string `json:"buyer"`
	Seller         string `json:"seller"`
	PayItems       []struct {
		Item string `json:"item"`
		Qty  int    `json:"qty"`
	} `json:"pay_items"`
	Lines []struct {
		Item string `json:"item"`
		Qty  int    `json:"qty"`
	} `json:"lines"`
}

func decodeNegotiationPayload(t *testing.T, p map[string]any) negotiationPayload {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	var out negotiationPayload
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	return out
}

// TestHandleOfferedActionLog_RingAndDurable: a buyer's pending offer logs a
// buyer-side ring row (seller counterparty, coin amount, item summary) and a
// durable row carrying ledger_id + terms. Qty scales across group consumers.
func TestHandleOfferedActionLog_RingAndDurable(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleOfferedActionLog(world, &sim.PayOfferReceived{
			LedgerID: 501, BuyerID: "hannah", SellerID: "bob", ItemKind: "ale",
			QtyPerConsumer: 2, ConsumerIDs: []sim.ActorID{"hannah", "bob"},
			Amount: 8, HuddleID: "h1", At: at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("ring rows = %d, want 1", len(got))
	}
	e := got[0]
	if e.ActorID != "hannah" || e.ActionType != sim.ActionTypeOffered {
		t.Errorf("actor/type = %q/%q, want hannah/offered", e.ActorID, e.ActionType)
	}
	// qty = QtyPerConsumer(2) * consumers(2) = 4.
	if e.CounterpartyName != "Bob" || e.Amount != 8 || e.Text != "4x ale" {
		t.Errorf("counterparty/amount/text = %q/%d/%q, want Bob/8/4x ale", e.CounterpartyName, e.Amount, e.Text)
	}
	if e.HuddleID != "h1" {
		t.Errorf("huddle = %q, want h1", e.HuddleID)
	}

	rows := rec.snapshot()
	if len(rows) != 1 {
		t.Fatalf("durable rows = %d, want 1", len(rows))
	}
	if rows[0].ActionType != sim.ActionTypeOffered || rows[0].SpeakerName != "Hannah" {
		t.Errorf("durable type/speaker = %q/%q, want offered/Hannah", rows[0].ActionType, rows[0].SpeakerName)
	}
	p := decodeNegotiationPayload(t, rows[0].Payload)
	if p.LedgerID != 501 || p.Item != "ale" || p.Qty != 4 || p.Amount != 8 || p.Seller != "Bob" {
		t.Errorf("payload = %+v, want ledger 501 / ale / qty 4 / amount 8 / seller Bob", p)
	}
}

// TestHandleOfferedActionLog_BarterCarriesPayItems: a goods-only barter offer
// (Amount 0, give-goods in PayItems) carries the give side onto the ring entry —
// so the feed renders "offers X <goods> for Y" instead of dropping the give side
// (LLM-431) — and records it in the durable pay_items payload for audit parity.
func TestHandleOfferedActionLog_BarterCarriesPayItems(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	at := time.Now().UTC()
	give := []sim.ItemKindQty{{Kind: "stew", Qty: 1}}
	invokeOnWorld(t, w, func(world *sim.World) {
		handleOfferedActionLog(world, &sim.PayOfferReceived{
			LedgerID: 511, BuyerID: "hannah", SellerID: "bob", ItemKind: "firewood",
			QtyPerConsumer: 3, Amount: 0, PayItems: give, HuddleID: "h1", At: at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("ring rows = %d, want 1", len(got))
	}
	e := got[0]
	// Amount 0 (goods-only barter); the wanted item stays in Text, the give-goods
	// ride in PayItems for the renderer.
	if e.Amount != 0 || e.Text != "3x firewood" {
		t.Errorf("amount/text = %d/%q, want 0/3x firewood", e.Amount, e.Text)
	}
	if len(e.PayItems) != 1 || e.PayItems[0].Kind != "stew" || e.PayItems[0].Qty != 1 {
		t.Errorf("ring PayItems = %+v, want [{stew 1}]", e.PayItems)
	}

	// Defensive-copy contract: mutating the caller's give slice after the handler
	// returns must not reach the stored entry — the handler snapshots PayItems
	// rather than aliasing the event's backing array.
	give[0].Qty = 99
	after := readActionLog(t, w)
	if len(after) != 1 || len(after[0].PayItems) != 1 || after[0].PayItems[0].Qty != 1 {
		t.Errorf("ring PayItems mutated through caller slice = %+v, want [{stew 1}]", after[0].PayItems)
	}

	rows := rec.snapshot()
	if len(rows) != 1 {
		t.Fatalf("durable rows = %d, want 1", len(rows))
	}
	p := decodeNegotiationPayload(t, rows[0].Payload)
	if p.Amount != 0 || p.Item != "firewood" || p.Qty != 3 || p.Seller != "Bob" {
		t.Errorf("payload terms = amount %d / item %q / qty %d / seller %q, want 0/firewood/3/Bob", p.Amount, p.Item, p.Qty, p.Seller)
	}
	if len(p.PayItems) != 1 || p.PayItems[0].Item != "stew" || p.PayItems[0].Qty != 1 {
		t.Errorf("durable pay_items = %+v, want [{stew 1}]", p.PayItems)
	}
}

// TestHandleDeclinedActionLog_OnlyDeclinedTerminal: only the Declined terminal
// logs a row (accepted/expired/etc. are handled elsewhere or not at all), and it
// is seller-side with the buyer as counterparty.
func TestHandleDeclinedActionLog_OnlyDeclinedTerminal(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleDeclinedActionLog(world, &sim.PayWithItemResolved{
			LedgerID: 601, BuyerID: "hannah", SellerID: "bob", ItemKind: "milk", QtyPerConsumer: 2,
			Amount: 4, TerminalState: sim.PayTerminalStateAccepted, HuddleID: "h1", At: at,
		})
		handleDeclinedActionLog(world, &sim.PayWithItemResolved{
			LedgerID: 602, BuyerID: "hannah", SellerID: "bob", ItemKind: "milk", QtyPerConsumer: 2,
			Amount: 4, TerminalState: sim.PayTerminalStateExpired, HuddleID: "h1", At: at,
		})
		handleDeclinedActionLog(world, &sim.PayWithItemResolved{
			LedgerID: 603, BuyerID: "hannah", SellerID: "bob", ItemKind: "milk", QtyPerConsumer: 2,
			Amount: 4, TerminalState: sim.PayTerminalStateDeclined, HuddleID: "h1", At: at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("ring rows = %d, want 1 (declined terminal only)", len(got))
	}
	e := got[0]
	if e.ActorID != "bob" || e.ActionType != sim.ActionTypeDeclined || e.CounterpartyName != "Hannah" {
		t.Errorf("actor/type/counterparty = %q/%q/%q, want bob/declined/Hannah", e.ActorID, e.ActionType, e.CounterpartyName)
	}
}

// TestHandleCounteredActionLog_RingAndDurable: a seller's counter logs a
// seller-side ring row at the counter price, and a durable row carrying the
// parent ledger_id plus the original amount (the price MOVE, not just the new
// number).
func TestHandleCounteredActionLog_RingAndDurable(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleCounteredActionLog(world, &sim.PayCountered{
			ParentID: 701, BuyerID: "hannah", SellerID: "bob", ItemKind: "milk", QtyPerConsumer: 3,
			OriginalAmount: 3, CounterAmount: 5, HuddleID: "h1", At: at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("ring rows = %d, want 1", len(got))
	}
	e := got[0]
	if e.ActorID != "bob" || e.ActionType != sim.ActionTypeCountered || e.CounterpartyName != "Hannah" {
		t.Errorf("actor/type/counterparty = %q/%q/%q, want bob/countered/Hannah", e.ActorID, e.ActionType, e.CounterpartyName)
	}
	if e.Amount != 5 || e.Text != "3x milk" {
		t.Errorf("amount/text = %d/%q, want 5/3x milk", e.Amount, e.Text)
	}

	rows := rec.snapshot()
	if len(rows) != 1 {
		t.Fatalf("durable rows = %d, want 1", len(rows))
	}
	p := decodeNegotiationPayload(t, rows[0].Payload)
	if p.LedgerID != 701 || p.Amount != 5 || p.OriginalAmount != 3 || p.Buyer != "Hannah" {
		t.Errorf("payload = %+v, want ledger 701 / amount 5 / original 3 / buyer Hannah", p)
	}
}

// LLM-1432: the goods that a seller asks for in a counter are in the durable row, under
// the key of the buyer's offer. A counter in coins has no such key.
func TestHandleCounteredActionLog_RowHasTheGoodsAskedFor(t *testing.T) {
	for _, tc := range []struct {
		name  string
		coins int
		goods []sim.ItemKindQty
		want  string // pay_items in the row, as the database gets it
	}{
		{"goods", 0, []sim.ItemKindQty{{Kind: "skillet", Qty: 1}, {Kind: "nail", Qty: 6}}, `[{"item":"skillet","qty":1},{"item":"nail","qty":6}]`},
		{"goods and coins", 4, []sim.ItemKindQty{{Kind: "skillet", Qty: 1}}, `[{"item":"skillet","qty":1}]`},
		{"coins", 5, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildActionLogCascadeWorld(t)
			defer stop()
			rec := &recordingActionLogSink{}
			invokeOnWorld(t, w, func(world *sim.World) {
				world.SetActionLogSink(rec)
				handleCounteredActionLog(world, &sim.PayCountered{ParentID: 701, BuyerID: "hannah", SellerID: "bob", ItemKind: "milk", QtyPerConsumer: 3,
					OriginalAmount: 3, CounterAmount: tc.coins, CounterPayItems: tc.goods, At: time.Now().UTC()})
			})
			rows := rec.snapshot()
			if len(rows) != 1 {
				t.Fatalf("durable rows = %d, want 1", len(rows))
			}
			got := ""
			if goods, ok := rows[0].Payload["pay_items"]; ok {
				raw, err := json.Marshal(goods)
				if err != nil {
					t.Fatal(err)
				}
				got = string(raw)
			}
			if got != tc.want || rows[0].Payload["amount"] != tc.coins {
				t.Errorf("pay_items = %s, amount = %v; want %s and %d", got, rows[0].Payload["amount"], tc.want, tc.coins)
			}
		})
	}
}

// TestHandleNegotiationActionLog_SkipsGifts: give_goods / decline_gift ride the
// same PayOfferReceived / PayWithItemResolved{Declined} events, but a one-way
// gift isn't a purchase haggle — the IsGift entry is skipped so no negotiation
// row (with its backwards buy-phrasing) is written.
func TestHandleNegotiationActionLog_SkipsGifts(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		if world.PayLedger == nil {
			world.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{}
		}
		world.PayLedger[801] = &sim.PayLedgerEntry{ID: 801, IsGift: true}
		world.PayLedger[802] = &sim.PayLedgerEntry{ID: 802, IsGift: true}
		handleOfferedActionLog(world, &sim.PayOfferReceived{
			LedgerID: 801, BuyerID: "hannah", SellerID: "bob", ItemKind: "milk", QtyPerConsumer: 1,
			HuddleID: "h1", At: at,
		})
		handleDeclinedActionLog(world, &sim.PayWithItemResolved{
			LedgerID: 802, BuyerID: "hannah", SellerID: "bob", ItemKind: "milk", QtyPerConsumer: 1,
			TerminalState: sim.PayTerminalStateDeclined, HuddleID: "h1", At: at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 0 {
		t.Fatalf("ring rows = %d, want 0 (gifts skipped)", len(got))
	}
}

// TestNegotiationActionLog_SeveralGoods: an offer for several goods, its decline
// and its counter each name every good, in the feed and in the durable row
// (LLM-1316). The scalar item is empty for such an offer.
func TestNegotiationActionLog_SeveralGoods(t *testing.T) {
	lines := []sim.QuoteLine{{ItemKind: "flour", Qty: 5}, {ItemKind: "meat", Qty: 1}}
	two := []sim.ActorID{"hannah", "bob"}
	at := time.Now().UTC()
	for name, emit := range map[string]func(*sim.World){
		"offered": func(w *sim.World) {
			handleOfferedActionLog(w, &sim.PayOfferReceived{LedgerID: 7, BuyerID: "hannah", SellerID: "bob", Lines: lines, ConsumerIDs: two, Amount: 52, At: at})
		},
		"declined": func(w *sim.World) {
			handleDeclinedActionLog(w, &sim.PayWithItemResolved{LedgerID: 7, BuyerID: "hannah", SellerID: "bob", Lines: lines, ConsumerIDs: two, Amount: 52, TerminalState: sim.PayTerminalStateDeclined, At: at})
		},
		"countered": func(w *sim.World) {
			handleCounteredActionLog(w, &sim.PayCountered{ParentID: 7, BuyerID: "hannah", SellerID: "bob", Lines: lines, ConsumerIDs: two, OriginalAmount: 52, CounterAmount: 60, At: at})
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := buildActionLogCascadeWorld(t)
			defer stop()
			rec := &recordingActionLogSink{}
			invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec); emit(world) })
			if got := readActionLog(t, w); len(got) != 1 || got[0].Text != "10x flour, 2x meat" {
				t.Errorf("feed rows = %+v, want one naming 10x flour, 2x meat", got)
			}
			rows := rec.snapshot()
			if len(rows) != 1 {
				t.Fatalf("durable rows = %d, want 1", len(rows))
			}
			p := decodeNegotiationPayload(t, rows[0].Payload)
			if len(p.Lines) != 2 || p.Lines[0].Item != "flour" || p.Lines[0].Qty != 10 || p.Lines[1].Item != "meat" || p.Lines[1].Qty != 2 {
				t.Errorf("durable lines = %+v, want flour 10 and meat 2", p.Lines)
			}
		})
	}
}

// LLM-1425: the paid and the offered entry hold the goods of the deal as data, for a
// reader to name in words. The stored text keeps the form that BoughtInWords parses.
func TestActionLog_EntryHoldsTheGoodsBought(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{
		"flour": {DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour"},
		"meat":  {DisplayLabelSingular: "cut of meat", DisplayLabelPlural: "cuts of meat"},
	}
	lot := []sim.QuoteLine{{ItemKind: "flour", Qty: 2}, {ItemKind: "meat", Qty: 1}}
	two := []sim.ActorID{"hannah", "bob"}
	at := time.Now().UTC()
	for _, tc := range []struct {
		name        string
		event       sim.Event
		text, words string
	}{
		{"paid for one", &sim.PayWithItemResolved{BuyerID: "hannah", SellerID: "bob", ItemKind: "meat", QtyPerConsumer: 1, Amount: 3, Charged: 3,
			TerminalState: sim.PayTerminalStateAccepted, At: at}, "meat", "1 cut of meat"},
		{"paid for a lot for two", &sim.PayWithItemResolved{BuyerID: "hannah", SellerID: "bob", Lines: lot, ConsumerIDs: two, Amount: 9, Charged: 9,
			TerminalState: sim.PayTerminalStateAccepted, At: at}, "4x flour, 2x meat", "4 sacks of flour and 2 cuts of meat"},
		{"gave", &sim.PayWithItemResolved{BuyerID: "hannah", SellerID: "bob", IsGift: true, PayItems: []sim.ItemKindQty{{Kind: "meat", Qty: 1}},
			TerminalState: sim.PayTerminalStateAccepted, At: at}, "", ""},
		{"offered for two", &sim.PayOfferReceived{BuyerID: "hannah", SellerID: "bob", ItemKind: "flour", QtyPerConsumer: 1, ConsumerIDs: two, Amount: 3, At: at},
			"2x flour", "2 sacks of flour"},
		{"offered for a lot", &sim.PayOfferReceived{BuyerID: "hannah", SellerID: "bob", Lines: lot, Amount: 3, At: at}, "2x flour, meat", "2 sacks of flour and 1 cut of meat"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildActionLogCascadeWorld(t)
			defer stop()
			rec := &recordingActionLogSink{}
			invokeOnWorld(t, w, func(world *sim.World) {
				world.SetActionLogSink(rec)
				handlePayResolvedActionLog(world, tc.event)
				handleOfferedActionLog(world, tc.event)
			})
			entries := 0
			for _, e := range readActionLog(t, w) {
				if e.ActorID != "hannah" {
					continue
				}
				if e.Text != tc.text || e.ForWords(kinds) != tc.words {
					t.Errorf("entry stores %q and reads %q, want %q and %q", e.Text, e.ForWords(kinds), tc.text, tc.words)
				}
				entries++
			}
			paidRows := 0
			for _, row := range rec.snapshot() {
				if row.ActorID == "hannah" && row.ActionType == sim.ActionTypePaid {
					paidRows++
					if row.Payload["for"] != tc.text {
						t.Errorf("the durable row is for %q, want %q", row.Payload["for"], tc.text)
					}
				}
			}
			wantPaid := 0
			if _, ok := tc.event.(*sim.PayWithItemResolved); ok {
				wantPaid = 1
			}
			if entries != 1 || paidRows != wantPaid {
				t.Errorf("%d entries and %d paid rows of the buyer, want 1 and %d", entries, paidRows, wantPaid)
			}
		})
	}
}

// LLM-1429: a delivered, a consumed and a gathered entry hold the goods as data too. The
// stored text and the durable row have the keys, as before.
func TestActionLog_EntryHoldsTheGoodsMoved(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{"flour": {DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour"}}
	at := time.Now().UTC()
	for _, tc := range []struct {
		item        sim.ItemKind
		qty         int
		text, words string
	}{
		{"flour", 1, "flour", "1 sack of flour"},
		{"flour", 5, "5x flour", "5 sacks of flour"},
		{"horn_comb", 2, "2x horn_comb", "2 horn comb"}, // not in the catalog
	} {
		w, stop := buildActionLogCascadeWorld(t)
		rec := &recordingActionLogSink{}
		invokeOnWorld(t, w, func(world *sim.World) {
			world.SetActionLogSink(rec)
			handleOrderDeliveredActionLog(world, &sim.OrderDelivered{OrderID: 1, SellerID: "bob", BuyerID: "hannah", Item: tc.item, Qty: tc.qty, At: at})
			handleConsumedActionLog(world, &sim.ItemConsumed{ActorID: "bob", Kind: tc.item, Qty: tc.qty, At: at})
			handleGatheredActionLog(world, &sim.ItemGathered{ActorID: "bob", ObjectID: "well", Item: tc.item, Qty: tc.qty, At: at})
		})
		entries, rows := readActionLog(t, w), rec.snapshot()
		stop()
		if len(entries) != 3 || len(rows) != 3 {
			t.Fatalf("%d entries and %d rows, want 3 of each", len(entries), len(rows))
		}
		for i, e := range entries {
			if e.Text != tc.text || e.ForWords(kinds) != tc.words {
				t.Errorf("%s stores %q and reads %q, want %q and %q", e.ActionType, e.Text, e.ForWords(kinds), tc.text, tc.words)
			}
			if p := rows[i].Payload; p["item"] != string(tc.item) || p["qty"] != tc.qty {
				t.Errorf("the durable %s row has %v, want the key %q and %d", rows[i].ActionType, p, tc.item, tc.qty)
			}
		}
	}
}

// LLM-1439: the row of a refusal holds the whole offer. The key is there for an offer in
// coins too, because its absence is what marks an older row.
func TestHandleDeclinedActionLog_RowHasTheWholeOffer(t *testing.T) {
	for _, tc := range []struct {
		name  string
		goods []sim.ItemKindQty
		want  string
	}{
		{"goods", []sim.ItemKindQty{{Kind: "skillet", Qty: 1}}, `[{"item":"skillet","qty":1}]`},
		{"coins", nil, `[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildActionLogCascadeWorld(t)
			defer stop()
			rec := &recordingActionLogSink{}
			invokeOnWorld(t, w, func(world *sim.World) {
				world.SetActionLogSink(rec)
				handleDeclinedActionLog(world, &sim.PayWithItemResolved{LedgerID: 9, BuyerID: "hannah", SellerID: "bob", ItemKind: "milk", QtyPerConsumer: 3,
					Amount: 4, PayItems: tc.goods, TerminalState: sim.PayTerminalStateDeclined, At: time.Now().UTC()})
			})
			rows := rec.snapshot()
			if len(rows) != 1 {
				t.Fatalf("durable rows = %d, want 1", len(rows))
			}
			raw, err := json.Marshal(rows[0].Payload["pay_items"])
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != tc.want {
				t.Errorf("pay_items = %s, want %s", raw, tc.want)
			}
		})
	}
}

// LLM-1439: the entry in memory of a job or a counter holds the goods, for the talk panel
// and for the villager's own trail.
func TestActionLog_EntryHoldsThePayInGoods(t *testing.T) {
	goods := []sim.ItemKindQty{{Kind: "milk", Qty: 2}}
	at := time.Now().UTC()
	for kind, emit := range map[sim.ActionType]func(*sim.World){
		sim.ActionTypeSolicitedWork: func(w *sim.World) {
			handleSolicitedWorkActionLog(w, &sim.LaborOfferReceived{LaborID: 1, WorkerID: "hannah", EmployerID: "bob", InitiatedBy: "hannah", RewardItems: goods, At: at})
		},
		sim.ActionTypeOfferedWork: func(w *sim.World) {
			handleSolicitedWorkActionLog(w, &sim.LaborOfferReceived{LaborID: 1, WorkerID: "hannah", EmployerID: "bob", InitiatedBy: "bob", RewardItems: goods, At: at})
		},
		sim.ActionTypeHired: func(w *sim.World) {
			handleHiredActionLog(w, &sim.LaborOfferAccepted{LaborID: 1, WorkerID: "hannah", EmployerID: "bob", RewardItems: goods, At: at})
		},
		sim.ActionTypeLabored: func(w *sim.World) {
			handleLaborResolvedActionLog(w, &sim.LaborResolved{LaborID: 1, WorkerID: "hannah", EmployerID: "bob", RewardItems: goods, TerminalState: sim.LaborTerminalStateCompleted, At: at})
		},
		sim.ActionTypeCountered: func(w *sim.World) {
			handleCounteredActionLog(w, &sim.PayCountered{ParentID: 7, BuyerID: "hannah", SellerID: "bob", ItemKind: "stew", QtyPerConsumer: 1, CounterPayItems: goods, At: at})
		},
	} {
		w, stop := buildActionLogCascadeWorld(t)
		invokeOnWorld(t, w, emit)
		entries := readActionLog(t, w)
		stop()
		// The first entry is the act itself. A paid job adds the employer's `settled` one.
		if len(entries) == 0 || entries[0].ActionType != kind || len(entries[0].PayItems) != 1 || entries[0].PayItems[0] != goods[0] {
			t.Errorf("%s: entries = %+v, want the first with 2 milk in PayItems", kind, entries)
		}
	}
}
