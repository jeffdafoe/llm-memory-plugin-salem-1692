package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// gift_goods_test.go — LLM-1129. A gift may hand over goods the giver keeps for
// its own use, which a barter may not. Neither may hand over goods a buyer has
// paid for.

// reservedGiftWorld gives alice 2 wheat she keeps to work with and the one
// homespun she is wearing.
func reservedGiftWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"wheat": 2, "homespun": 1}},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"stew": 5}},
	})
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds["homespun"] = &sim.ItemKindDef{Name: "homespun", WearMinutes: 600}
		world.Actors["alice"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "wheat", Source: sim.RestockSourceBuy, Max: 6}}}
		return nil, nil
	}}); err != nil {
		stop()
		t.Fatalf("seed alice: %v", err)
	}
	return w, stop
}

func TestGift_GoodsKeptForUse_OfferToAccept(t *testing.T) {
	for _, tc := range []struct {
		item sim.ItemKind
		qty  int
	}{
		{"wheat", 2},
		{"homespun", 1},
	} {
		t.Run(string(tc.item), func(t *testing.T) {
			w, stop := reservedGiftWorld(t)
			defer stop()
			at := time.Now().UTC()

			res, err := w.Send(sim.GiveItems("alice", "Bob", giftLine(tc.item, tc.qty), "", at))
			if err != nil {
				t.Fatalf("GiveItems: %v", err)
			}
			id := res.(sim.PayWithItemResult).LedgerID
			if _, err := w.Send(sim.AcceptGift("bob", id, at.Add(time.Second))); err != nil {
				t.Fatalf("AcceptGift: %v", err)
			}
			if got := readPayLedger(t, w)[id].State; got != sim.PayLedgerStateAccepted {
				t.Fatalf("gift state = %q, want accepted", got)
			}
			if h := readHoldings(t, w, "alice"); h.inv[tc.item] != 0 {
				t.Errorf("alice still holds %d %s", h.inv[tc.item], tc.item)
			}
			if h := readHoldings(t, w, "bob"); h.inv[tc.item] != tc.qty {
				t.Errorf("bob holds %d %s, want %d", h.inv[tc.item], tc.item, tc.qty)
			}
		})
	}
}

// The same goods stay out of a barter, at the offer and at the accept.
func TestBarter_GoodsKeptForUse_Refused(t *testing.T) {
	for _, item := range []sim.ItemKind{"wheat", "homespun"} {
		t.Run(string(item), func(t *testing.T) {
			w, stop := reservedGiftWorld(t)
			defer stop()
			at := time.Now().UTC()

			_, err := w.Send(sim.PayWithItem("alice", "Bob", "stew", 1, 0, false, nil, giftLine(item, 1), 0, 0, "", at))
			if err == nil || !strings.Contains(err.Error(), "you can spare only 0 of your") {
				t.Fatalf("want a refused barter offer, got %v", err)
			}

			seedLedgerEntry(t, w, sim.PayLedgerEntry{
				ID: 50, BuyerID: "alice", SellerID: "bob", ItemKind: "stew", Qty: 1,
				PayItems: []sim.ItemKindQty{{Kind: item, Qty: 1}},
				State:    sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute),
				SceneID: "sc1", HuddleID: "h1",
			})
			if _, err := w.Send(sim.AcceptPay("bob", 50, at.Add(time.Second))); err != nil {
				t.Fatalf("AcceptPay: %v", err)
			}
			if got := readPayLedger(t, w)[50].State; got != sim.PayLedgerStateFailedInsufficientGoods {
				t.Fatalf("barter state = %q, want failed_insufficient_goods", got)
			}
		})
	}
}

// A gift leaves the units a buyer has paid for in the pack.
func TestGiveItems_OwedGoodsReject(t *testing.T) {
	w, stop := giftWorld(t) // alice holds 3 bread
	defer stop()
	seedOwedOrder(t, w, "alice", "bread", 2, sim.OrderStateReady)
	at := time.Now().UTC()

	_, err := w.Send(sim.GiveItems("alice", "Bob", giftLine("bread", 2), "", at))
	if err == nil || !strings.Contains(err.Error(), "you can give only 1 of your 3 bread — the rest is held for a buyer's order") {
		t.Fatalf("want owed-goods gift reject, got %v", err)
	}
	if ledger := readPayLedger(t, w); len(ledger) != 0 {
		t.Fatalf("a refused gift minted a ledger entry: %+v", ledger)
	}
	res, err := w.Send(sim.GiveItems("alice", "Bob", giftLine("bread", 1), "", at))
	if err != nil {
		t.Fatalf("the loaf nobody is owed should be free to give: %v", err)
	}
	if _, err := w.Send(sim.AcceptGift("bob", res.(sim.PayWithItemResult).LedgerID, at.Add(time.Second))); err != nil {
		t.Fatalf("AcceptGift: %v", err)
	}
	if h := readHoldings(t, w, "alice"); h.inv["bread"] != 2 {
		t.Errorf("alice.bread = %d, want the 2 owed loaves", h.inv["bread"])
	}
	if h := readHoldings(t, w, "bob"); h.inv["bread"] != 1 {
		t.Errorf("bob.bread = %d, want 1", h.inv["bread"])
	}
}

// A buyer pays for the bread while the gift waits for an answer.
func TestAcceptGift_OwedGoodsFlipTerminal(t *testing.T) {
	w, stop := giftWorld(t)
	defer stop()
	at := time.Now().UTC()
	res, err := w.Send(sim.GiveItems("alice", "Bob", giftLine("bread", 2), "", at))
	if err != nil {
		t.Fatalf("GiveItems: %v", err)
	}
	id := res.(sim.PayWithItemResult).LedgerID
	seedOwedOrder(t, w, "alice", "bread", 2, sim.OrderStateReady)
	if _, err := w.Send(sim.AcceptGift("bob", id, at.Add(time.Second))); err != nil {
		t.Fatalf("AcceptGift: %v", err)
	}
	if got := readPayLedger(t, w)[id].State; got != sim.PayLedgerStateFailedInsufficientGoods {
		t.Fatalf("gift state = %q, want failed_insufficient_goods", got)
	}
	if h := readHoldings(t, w, "alice"); h.inv["bread"] != 3 {
		t.Errorf("alice.bread = %d, want 3", h.inv["bread"])
	}
}
