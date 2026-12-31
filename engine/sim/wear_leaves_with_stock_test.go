package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// wear_leaves_with_stock_test.go — LLM-1190. The wear on a garment or tool goes
// when the last unit leaves the pack, so the next one of that kind starts fresh.

// wornGoodsWorld gives alice a homespun and a skillet, both nearly worn out.
func wornGoodsWorld(t *testing.T, qty int) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"homespun": qty, "skillet": qty}},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1", coins: 50, inventory: map[sim.ItemKind]int{"stew": 5}},
	})
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds["homespun"] = &sim.ItemKindDef{Name: "homespun", WearMinutes: 600}
		world.ItemKinds["skillet"] = &sim.ItemKindDef{Name: "skillet", DurabilityUses: 20}
		world.Actors["alice"].Goods = world.Actors["alice"].Goods.WithGarmentWear(map[sim.ItemKind]int{"homespun": 5})
		world.Actors["alice"].Goods = world.Actors["alice"].Goods.WithToolWear(map[sim.ItemKind]int{"skillet": 2})
		return nil, nil
	}}); err != nil {
		stop()
		t.Fatalf("seed alice: %v", err)
	}
	return w, stop
}

// itemWearOf returns the wear entry for kind, garment or tool. 0 = fresh.
func itemWearOf(t *testing.T, w *sim.World, id sim.ActorID, kind sim.ItemKind) int {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors[id]
		return a.Goods.Row(kind).GarmentLeft + a.Goods.Row(kind).ToolLeft, nil
	}})
	if err != nil {
		t.Fatalf("itemWearOf: %v", err)
	}
	return res.(int)
}

func giveAway(t *testing.T, w *sim.World, kind sim.ItemKind) {
	t.Helper()
	at := time.Now().UTC()
	res, err := w.Send(sim.GiveItems("alice", "Bob", giftLine(kind, 1), "", at))
	if err != nil {
		t.Fatalf("GiveItems: %v", err)
	}
	if _, err := w.Send(sim.AcceptGift("bob", res.(sim.PayWithItemResult).LedgerID, at.Add(time.Second))); err != nil {
		t.Fatalf("AcceptGift: %v", err)
	}
}

// acceptSeeded settles a pending offer put straight into the ledger.
func acceptSeeded(t *testing.T, w *sim.World, e sim.PayLedgerEntry) {
	t.Helper()
	at := time.Now().UTC()
	e.ID, e.State, e.SceneID, e.HuddleID = 50, sim.PayLedgerStatePending, "sc1", "h1"
	e.CreatedAt, e.ExpiresAt = at, at.Add(3*time.Minute)
	seedLedgerEntry(t, w, e)
	if _, err := w.Send(sim.AcceptPay(e.SellerID, 50, at.Add(time.Second))); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	if got := readPayLedger(t, w)[50].State; got != sim.PayLedgerStateAccepted {
		t.Fatalf("offer state = %q, want accepted", got)
	}
}

func TestLastUnitLeaves_NextOneStartsFresh(t *testing.T) {
	ways := map[string]func(t *testing.T, w *sim.World, kind sim.ItemKind){
		"gift": giveAway,
		"sale": func(t *testing.T, w *sim.World, kind sim.ItemKind) {
			acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "bob", SellerID: "alice", ItemKind: kind, Qty: 1, Amount: 4})
		},
		"operator debit": func(t *testing.T, w *sim.World, kind sim.ItemKind) {
			if _, err := w.Send(sim.AdjustActorHoldings("alice", 0, []sim.ActorInventoryRow{{ItemKind: string(kind), Quantity: -1}})); err != nil {
				t.Fatalf("AdjustActorHoldings: %v", err)
			}
		},
		"editor replaces the pack": func(t *testing.T, w *sim.World, kind sim.ItemKind) {
			if _, err := w.Send(sim.SetActorInventory("alice", []sim.ActorInventoryRow{{ItemKind: "stew", Quantity: 1}})); err != nil {
				t.Fatalf("SetActorInventory: %v", err)
			}
		},
	}
	for way, leave := range ways {
		for _, kind := range []sim.ItemKind{"homespun", "skillet"} {
			t.Run(way+"/"+string(kind), func(t *testing.T) {
				w, stop := wornGoodsWorld(t, 1)
				defer stop()
				leave(t, w, kind)
				if h := readHoldings(t, w, "alice"); h.inv[kind] != 0 {
					t.Fatalf("alice still holds %d %s", h.inv[kind], kind)
				}
				if _, err := w.Send(sim.AdjustActorHoldings("alice", 0, []sim.ActorInventoryRow{{ItemKind: string(kind), Quantity: 1}})); err != nil {
					t.Fatalf("give alice a new %s: %v", kind, err)
				}
				if got := itemWearOf(t, w, "alice", kind); got != 0 {
					t.Errorf("the new %s starts with %d left of the old one's wear, want a fresh one", kind, got)
				}
			})
		}
	}
}

// With a spare in the pack, the spare goes and the worn one stays.
func TestSpareLeaves_WornOneKeepsItsWear(t *testing.T) {
	w, stop := wornGoodsWorld(t, 2)
	defer stop()
	giveAway(t, w, "homespun")
	if got := itemWearOf(t, w, "alice", "homespun"); got != 5 {
		t.Errorf("homespun wear = %d, want the 5 minutes left on the one she kept", got)
	}
}

// The editor's save sends the whole pack back, changed or not.
func TestSetActorInventory_KeepsWearOfGoodsStillHeld(t *testing.T) {
	w, stop := wornGoodsWorld(t, 1)
	defer stop()
	if _, err := w.Send(sim.SetActorInventory("alice", []sim.ActorInventoryRow{{ItemKind: "homespun", Quantity: 1}})); err != nil {
		t.Fatalf("SetActorInventory: %v", err)
	}
	if got := itemWearOf(t, w, "alice", "homespun"); got != 5 {
		t.Errorf("homespun wear = %d, want 5", got)
	}
	if got := itemWearOf(t, w, "alice", "skillet"); got != 0 {
		t.Errorf("skillet wear = %d, want none once it left the pack", got)
	}
}
