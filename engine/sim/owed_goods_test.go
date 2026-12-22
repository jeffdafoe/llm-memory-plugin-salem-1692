package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// owed_goods_test.go — LLM-1125. Goods a seller owes on a Ready order cannot go
// out again as the payment in a barter or as a hired hand's wage.

// seedOwedOrder leaves sellerID owing carol qty of item on an order in the given
// state. Carol needs no actor: only the order is read.
func seedOwedOrder(t *testing.T, w *sim.World, sellerID sim.ActorID, item sim.ItemKind, qty int, state sim.OrderState) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		if world.Orders == nil {
			world.Orders = map[sim.OrderID]*sim.Order{}
		}
		world.Orders[900] = &sim.Order{
			ID: 900, State: state, SellerID: sellerID, BuyerID: "carol",
			Item: item, Qty: qty, Amount: 10, ConsumerIDs: []sim.ActorID{"carol"},
			ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed order: %v", err)
	}
}

func owedGoodsBarterWorld(t *testing.T, bread int) (*sim.World, func()) {
	t.Helper()
	return buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"bread": bread}},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"stew": 5}},
	})
}

func offerBread(w *sim.World, qty int, at time.Time) (any, error) {
	return w.Send(sim.PayWithItem("alice", "Bob", "stew", 1, 0, false, nil,
		[]sim.PayItemInput{{Item: "bread", Qty: qty}}, 0, 0, "", at))
}

func TestPayWithItem_Barter_OwedGoodsReject(t *testing.T) {
	w, stop := owedGoodsBarterWorld(t, 3)
	defer stop()
	seedOwedOrder(t, w, "alice", "bread", 2, sim.OrderStateReady)
	at := time.Now().UTC()

	_, err := offerBread(w, 2, at)
	if err == nil || !strings.Contains(err.Error(), "you can spare only 1 of your 3 bread — the rest is held for a buyer's order") {
		t.Fatalf("want owed-goods mint reject, got %v", err)
	}
	if ledger := readPayLedger(t, w); len(ledger) != 0 {
		t.Fatalf("a refused offer minted a ledger entry: %+v", ledger)
	}
	if _, err := offerBread(w, 1, at); err != nil {
		t.Fatalf("the loaf nobody is owed should be spare: %v", err)
	}
}

// A finished order claims nothing.
func TestPayWithItem_Barter_FinishedOrderFreesGoods(t *testing.T) {
	for _, state := range []sim.OrderState{sim.OrderStateDelivered, sim.OrderStateExpired} {
		w, stop := owedGoodsBarterWorld(t, 2)
		seedOwedOrder(t, w, "alice", "bread", 2, state)
		if _, err := offerBread(w, 2, time.Now().UTC()); err != nil {
			t.Errorf("order %s still holds the goods back: %v", state, err)
		}
		stop()
	}
}

// The goods were spare when she offered them and sold before he answered.
func TestAcceptPay_Barter_OwedGoodsFlipTerminal(t *testing.T) {
	w, stop := owedGoodsBarterWorld(t, 2)
	defer stop()
	at := time.Now().UTC()
	res, err := offerBread(w, 2, at)
	if err != nil {
		t.Fatalf("PayWithItem: %v", err)
	}
	id := res.(sim.PayWithItemResult).LedgerID
	seedOwedOrder(t, w, "alice", "bread", 1, sim.OrderStateReady)
	if _, err := w.Send(sim.AcceptPay("bob", id, at.Add(time.Second))); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	if entry := readPayLedger(t, w)[id]; entry.State != sim.PayLedgerStateFailedInsufficientGoods {
		t.Fatalf("state = %q, want failed_insufficient_goods", entry.State)
	}
	if h := readHoldings(t, w, "alice"); h.inv["bread"] != 2 {
		t.Errorf("alice.bread = %d, want 2 (the owed loaf stays)", h.inv["bread"])
	}
	if h := readHoldings(t, w, "bob"); h.inv["stew"] != 5 {
		t.Errorf("bob.stew = %d, want 5 (neither leg moves)", h.inv["stew"])
	}
}

func TestCounterPay_Barter_OwedGoodsReject(t *testing.T) {
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", coins: 10, inventory: map[sim.ItemKind]int{"bread": 2}},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"stew": 5}},
	})
	defer stop()
	seedOwedOrder(t, w, "alice", "bread", 2, sim.OrderStateReady)
	at := time.Now().UTC()
	seedLedgerEntry(t, w, sim.PayLedgerEntry{
		ID: 1, BuyerID: "alice", SellerID: "bob", ItemKind: "stew", Qty: 1, Amount: 2,
		State: sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute),
		SceneID: "sc1", HuddleID: "h1",
	})
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds["bread"].DisplayLabelPlural = "loaves of bread"
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	_, err := w.Send(sim.CounterPay("bob", 1, 0, []sim.PayItemInput{{Item: "bread", Qty: 1}}, "", at))
	if err == nil || !strings.Contains(err.Error(), "Alice can spare only 0 of their 2 loaves of bread — the rest is held for a buyer's order") {
		t.Fatalf("want owed-goods counter reject, got %v", err)
	}
}

func TestOfferWork_OwedGoodsWageRejects(t *testing.T) {
	w, stop := buildLaborWorld(t, offerHuddle, offerScene, []laborActor{
		{id: "prudence", displayName: "Prudence Ward", inventory: map[sim.ItemKind]int{"bread": 1}, huddleID: offerHuddle, workStruct: "apothecary", insideStruct: "apothecary"},
		{id: "lewis", displayName: "Lewis Walker", huddleID: offerHuddle, worker: true, insideStruct: "apothecary"},
	})
	defer stop()
	seedOwedOrder(t, w, "prudence", "bread", 1, sim.OrderStateReady)
	_, err := w.Send(sim.OfferWork("prudence", "Lewis Walker", 0, []sim.PayItemInput{{Item: "bread", Qty: 1}}, 240, time.Now().UTC()))
	if err == nil || !strings.Contains(err.Error(), "you cannot spare the 1 bread you offered as pay") {
		t.Fatalf("want owed-goods wage reject, got %v", err)
	}
}

// A customer pays for the loaf while the hand's offer waits for an answer.
func TestAcceptWork_OwedGoodsWageFailsUnavailable(t *testing.T) {
	w, stop := buildLaborWorld(t, "h1", "sc1", []laborActor{
		{id: "anne", displayName: "Anne", huddleID: "h1", worker: true},
		{id: "hannah", displayName: "Hannah", huddleID: "h1", inventory: map[sim.ItemKind]int{"bread": 1}},
	})
	defer stop()
	now := time.Now().UTC()
	seedLaborOffer(t, w, sim.LaborOffer{
		ID: 1, WorkerID: "anne", EmployerID: "hannah",
		RewardItems: []sim.ItemKindQty{{Kind: "bread", Qty: 1}},
		DurationMin: 240, State: sim.LaborStatePending,
		HuddleID: "h1", SceneID: "sc1",
		CreatedAt: now, ExpiresAt: now.Add(3 * time.Minute),
	})
	seedOwedOrder(t, w, "hannah", "bread", 1, sim.OrderStateReady)
	res, err := w.Send(sim.AcceptWork("hannah", 1, now))
	if err != nil {
		t.Fatalf("AcceptWork: %v", err)
	}
	if out, ok := res.(sim.LaborAcceptResult); !ok || out.State != sim.LaborStateFailedUnavailable {
		t.Errorf("accept result = %+v, want failed_unavailable", res)
	}
	if a := readActor(t, w, "anne"); a.LaborID != 0 {
		t.Errorf("anne started job %d, want none", a.LaborID)
	}
}

// The ticket's sequence: the hand is hired for a good, a customer then pays for
// that good, and the job ends. The customer's unit stays with the employer.
func TestLaborSettle_OwedGoodsAreNotTheWage(t *testing.T) {
	for _, tc := range []struct {
		name              string
		held              int
		wantState         sim.LaborLedgerState
		wantKept, wantPay int
	}{
		{"only the owed unit", 1, sim.LaborStateFailedUnavailable, 1, 0},
		{"one beyond the owed unit", 2, sim.LaborStateCompleted, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildLaborWorld(t, "h1", "sc1", []laborActor{
				{id: "anne", displayName: "Anne", huddleID: "h1", worker: true},
				{id: "hannah", displayName: "Hannah", huddleID: "h1", inventory: map[sim.ItemKind]int{"bread": tc.held}},
			})
			defer stop()
			now := time.Now().UTC()
			accepted := now.Add(-31 * time.Minute)
			until := now.Add(-time.Minute)
			seedLaborOffer(t, w, sim.LaborOffer{
				ID: 1, WorkerID: "anne", EmployerID: "hannah",
				RewardItems: []sim.ItemKindQty{{Kind: "bread", Qty: 1}},
				DurationMin: 30, State: sim.LaborStateWorking,
				HuddleID: "h1", SceneID: "sc1",
				AcceptedAt: &accepted, WorkingUntil: &until,
			})
			seedOwedOrder(t, w, "hannah", "bread", 1, sim.OrderStateReady)
			if _, err := w.Send(sim.EvaluateLaborLedgerSweep(now)); err != nil {
				t.Fatalf("EvaluateLaborLedgerSweep: %v", err)
			}
			if o := readLaborLedger(t, w)[1]; o.State != tc.wantState {
				t.Errorf("offer state = %q, want %q", o.State, tc.wantState)
			}
			if got := readInventoryMap(t, w, "hannah")["bread"]; got != tc.wantKept {
				t.Errorf("employer bread = %d, want %d", got, tc.wantKept)
			}
			if got := readInventoryMap(t, w, "anne")["bread"]; got != tc.wantPay {
				t.Errorf("worker bread = %d, want %d", got, tc.wantPay)
			}
		})
	}
}
