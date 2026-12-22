package cascade

import (
	"reflect"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log_gift_settled_test.go — LLM-1419. The one who takes a gift gets their own
// `settled` entry and row. Before it only the giver had one, and the receiver's day
// note held the talk about the gift but not the goods.
//
// The tests use the world of the seller tests (buildSellerSaleWorld) and the real
// commands: Alice gives, and the Smith or the player Jefferey takes.

// offerGift has Alice offer one nail and two pebbles, with a note.
func offerGift(t *testing.T, w *sim.World, to string, at time.Time) sim.PayWithItemResult {
	t.Helper()
	invokeOnWorld(t, w, func(world *sim.World) {
		world.Actors["alice"].Inventory["nail"] = 1
		world.Actors["jeff"].LastPCSeenAt = &at // a player takes a gift only while connected
	})
	res, err := w.Send(sim.GiveItems("alice", to, []sim.PayItemInput{{Item: "nail", Qty: 1}, {Item: "pebble", Qty: 2}}, "for your trouble", at))
	if err != nil {
		t.Fatalf("GiveItems: %v", err)
	}
	if done, ok := res.(sim.GiftHandedOver); ok {
		return sim.PayWithItemResult{LedgerID: done.LedgerID, State: sim.PayLedgerStateAccepted}
	}
	return res.(sim.PayWithItemResult)
}

func TestGiftSettled_ReceiverGetsOneEntryAndOneRow(t *testing.T) {
	for _, tc := range []struct {
		receiver sim.ActorID
		name     string
	}{
		{"smith", "Smith"},
		// A player gets the row too, as a player who sells does.
		{"jeff", "Jefferey"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, rec, stop := buildSellerSaleWorld(t, 0)
			defer stop()
			at := time.Now().UTC()
			gift := offerGift(t, w, tc.name, at)
			id := gift.LedgerID
			// A gift to a player can be handed over at the offer (LLM-1418), and then
			// there is nothing left to accept.
			if gift.State == sim.PayLedgerStatePending {
				if _, err := w.Send(sim.AcceptGift(tc.receiver, id, at)); err != nil {
					t.Fatalf("AcceptGift: %v", err)
				}
			}
			// Taking it again must add nothing. What the command answers is not the
			// matter here; the counts below are.
			_, _ = w.Send(sim.AcceptGift(tc.receiver, id, at))

			ring := ringEntriesOfType(readActionLog(t, w), sim.ActionTypeSettled)
			rows := durableRowsOfType(rec.snapshot(), sim.ActionTypeSettled)
			if len(ring) != 1 || len(rows) != 1 {
				t.Fatalf("settled entries = %+v, rows = %+v; want one of each", ring, rows)
			}
			// The giver's own note is not in the line: it is speech, not fact.
			const want = "Alice gave you 1 nail and 2 pebbles as a gift."
			e, r := ring[0], rows[0]
			if e.ActorID != tc.receiver || e.Text != want || e.CounterpartyName != "Alice" || e.Amount != 0 || e.HuddleID != "" {
				t.Errorf("entry = %+v, want the receiver's, text %q, no coins, no huddle", e, want)
			}
			if r.ActorID != tc.receiver || r.SpeakerName != tc.name || r.Source != "engine" || r.HuddleID != "" {
				t.Errorf("row = %+v, want the receiver's, from the engine, no huddle", r)
			}
			// The whole payload, so that a price or a key that another reader looks
			// for cannot come in unseen.
			if wantPayload := map[string]any{
				"settlement": "gift", "counterparty": "Alice", "counterparty_actor_id": "alice", "amount": 0, "text": want,
				"ledger_id": id, "goods": []map[string]any{{"item": "nail", "qty": 1}, {"item": "pebble", "qty": 2}},
			}; !reflect.DeepEqual(r.Payload, wantPayload) {
				t.Errorf("payload = %+v\nwant      %+v", r.Payload, wantPayload)
			}

			// The giver's side is what it was, and there is no second `paid` row.
			paidRing := ringEntriesOfType(readActionLog(t, w), sim.ActionTypePaid)
			paid := durableRowsOfType(rec.snapshot(), sim.ActionTypePaid)
			if len(paidRing) != 1 || len(paid) != 1 {
				t.Fatalf("paid entries = %+v, rows = %+v; want the giver's one of each", paidRing, paid)
			}
			if g := paidRing[0]; g.ActorID != "alice" || !g.IsGift || g.Text != "" || g.Amount != 0 || g.CounterpartyName != tc.name || len(g.PayItems) != 2 {
				t.Errorf("giver's entry = %+v", g)
			}
			if wantPayload := map[string]any{
				"recipient": tc.name, "recipient_actor_id": string(tc.receiver), "amount": 0, "for": "", "ledger_id": id, "consume_now": false,
				"pay_items": []map[string]any{{"item": "nail", "qty": 1}, {"item": "pebble", "qty": 2}},
			}; paid[0].ActorID != "alice" || !reflect.DeepEqual(paid[0].Payload, wantPayload) {
				t.Errorf("giver's row = %+v\nwant payload %+v", paid[0], wantPayload)
			}
			invokeOnWorld(t, w, func(world *sim.World) {
				if len(world.CoinRecord) != 0 {
					t.Errorf("coin record = %+v, want empty: no coin moved", world.CoinRecord)
				}
			})
		})
	}
}

// A gift that is not taken leaves no row with anyone.
func TestGiftSettled_NoRowForAGiftNotTaken(t *testing.T) {
	at := time.Now().UTC()
	late := at.Add(24 * time.Hour)
	for _, tc := range []struct {
		name string
		end  func(sim.LedgerID) sim.Command
		want sim.PayLedgerState
	}{
		{"declined", func(id sim.LedgerID) sim.Command { return sim.DeclineGift("smith", id, "", at) }, sim.PayLedgerStateDeclined},
		{"withdrawn", func(id sim.LedgerID) sim.Command { return sim.WithdrawPay("alice", id, "", at) }, sim.PayLedgerStateWithdrawnByBuyer},
		{"expired at the sweep", func(sim.LedgerID) sim.Command { return sim.EvaluatePayLedgerSweep(late) }, sim.PayLedgerStateExpired},
		{"expired at a late accept", func(id sim.LedgerID) sim.Command { return sim.AcceptGift("smith", id, late) }, sim.PayLedgerStateExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, rec, stop := buildSellerSaleWorld(t, 0)
			defer stop()
			id := offerGift(t, w, "Smith", at).LedgerID
			if _, err := w.Send(tc.end(id)); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			invokeOnWorld(t, w, func(world *sim.World) {
				if e := world.PayLedger[id]; e == nil || e.State != tc.want {
					t.Errorf("the gift ended as %+v, want state %s", e, tc.want)
				}
			})
			if log, rows := readActionLog(t, w), rec.snapshot(); len(log) != 0 || len(rows) != 0 {
				t.Errorf("log = %+v, rows = %+v; want none", log, rows)
			}
		})
	}
}

// The goods that the buyer pays with have the same words as the goods sold, alone and
// beside coins.
func TestSettledNarrations_GoodsPaidInCatalogWords(t *testing.T) {
	w := &sim.World{ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
		"iron":     {Name: "iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron"},
		"water":    {Name: "water", DisplayLabelSingular: "flask of water", DisplayLabelPlural: "flasks of water"},
		"porridge": {Name: "porridge", DisplayLabelSingular: "bowl of porridge", DisplayLabelPlural: "bowls of porridge"},
		"cheese":   {Name: "cheese", DisplayLabelSingular: "wedge of cheese", DisplayLabelPlural: "wedges of cheese"},
	}}
	porridge := []sim.ItemKindQty{{Kind: "porridge", Qty: 1}}
	iron := []sim.ItemKindQty{{Kind: "iron", Qty: 1}}
	water := []sim.ItemKindQty{{Kind: "water", Qty: 6}}
	cheeseAndWater := []sim.ItemKindQty{{Kind: "cheese", Qty: 1}, {Kind: "water", Qty: 1}}
	for _, tc := range []struct{ name, got, want string }{
		{"goods", sim.SaleSettledNarration(w, "Malcolm Reid", porridge, 0, iron),
			"Malcolm Reid bought 1 bowl of porridge from you for 1 bar of iron."},
		{"goods and coins", sim.SaleSettledNarration(w, "Malcolm Reid", iron, 42, water),
			"Malcolm Reid bought 1 bar of iron from you for 6 flasks of water and 42 coins."},
		{"two goods and a coin", sim.SaleSettledNarration(w, "Malcolm Reid", porridge, 1, cheeseAndWater),
			"Malcolm Reid bought 1 bowl of porridge from you for 1 wedge of cheese, 1 flask of water, and 1 coin."},
		{"coins alone, as before", sim.SaleSettledNarration(w, "Malcolm Reid", porridge, 4, nil),
			"Malcolm Reid bought 1 bowl of porridge from you for 4 coins."},
		{"an order", sim.CommissionSettledNarration(w, "Malcolm Reid", iron, 5, water, 0),
			"Malcolm Reid ordered 1 bar of iron from you and paid 6 flasks of water and 5 coins in advance."},
		{"a wage", sim.WageSettledNarration(w, "Lewis Walker", 2, porridge),
			"You paid Lewis Walker 1 bowl of porridge and 2 coins for the work done for you, as agreed."},
		{"a gift", sim.GiftSettledNarration(w, "Josiah Thorne", cheeseAndWater),
			"Josiah Thorne gave you 1 wedge of cheese and 1 flask of water as a gift."},
		{"a gift, giver unknown", sim.GiftSettledNarration(w, "", iron), "Someone gave you 1 bar of iron as a gift."},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}
