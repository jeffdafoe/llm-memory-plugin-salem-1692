package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// bought_from_test.go — LLM-1462. Every way goods enter a pack either records the
// seller (a purchase of his own) or forgets the one on record (everything else).

const formerSeller = "Prudence Ward"

// holdBought gives the actor one unit of kind that he bought of formerSeller.
func holdBought(t *testing.T, w *sim.World, id sim.ActorID, kind sim.ItemKind) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		a := world.Actors[id]
		if a.Inventory == nil {
			a.Inventory = map[sim.ItemKind]int{}
		}
		a.Inventory[kind] = 1
		a.BoughtFrom = map[sim.ItemKind]sim.Purchase{kind: {Seller: formerSeller, At: time.Now().UTC().Add(-48 * time.Hour)}}
	})
}

func boughtFrom(t *testing.T, w *sim.World, id sim.ActorID, kind sim.ItemKind) (held int, p sim.Purchase) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		held, p = world.Actors[id].Inventory[kind], world.Actors[id].BoughtFrom[kind]
	})
	return held, p
}

// wantForgotten: more of kind arrived, and nobody is named as its seller.
func wantForgotten(t *testing.T, w *sim.World, id sim.ActorID, kind sim.ItemKind) {
	t.Helper()
	held, p := boughtFrom(t, w, id, kind)
	if held < 2 {
		t.Fatalf("%s holds %d %s, want the one he had and more", id, held, kind)
	}
	if p != (sim.Purchase{}) {
		t.Errorf("%s's %s still reads as bought of %q", id, kind, p.Seller)
	}
}

func TestBoughtFrom_ForgottenWhenMoreArrivesAnotherWay(t *testing.T) {
	ways := map[string]func(t *testing.T){
		"baked": func(t *testing.T) {
			w, stop, now := buildBakeTestWorld(t)
			defer stop()
			res, err := w.Send(sim.StartOrJoinBake("alice", "", false, now))
			if err != nil {
				t.Fatalf("StartOrJoinBake: %v", err)
			}
			holdBought(t, w, "alice", "bread")
			after := res.(sim.SourceActivityStartResult).Until.Add(time.Second)
			mustSend(t, w, func(world *sim.World) { sim.CompleteDueSourceActivities(world, after) })
			wantForgotten(t, w, "alice", "bread")
		},
		"made at work": func(t *testing.T) {
			now := time.Now().UTC()
			w, stop := buildCycleTestWorld(t, []sim.RestockEntry{{Item: "bread", Source: sim.RestockSourceProduce, Max: 10}}, nil)
			defer stop()
			holdBought(t, w, "hannah", "bread")
			startCycle(t, w, "hannah", "bread", now)
			for _, at := range []time.Time{now.Add(30 * time.Minute), now.Add(70 * time.Minute)} {
				if _, err := w.Send(sim.ApplyProduceTick(at)); err != nil {
					t.Fatalf("ApplyProduceTick: %v", err)
				}
			}
			wantForgotten(t, w, "hannah", "bread")
		},
		"picked": func(t *testing.T) {
			w, stop := buildGatherTestWorld(t)
			defer stop()
			placeAt(t, w, "hannah", "bush")
			holdBought(t, w, "hannah", "berries")
			if _, err := w.Send(sim.Gather("hannah", 1, time.Now().UTC())); err != nil {
				t.Fatalf("Gather: %v", err)
			}
			wantForgotten(t, w, "hannah", "berries")
		},
		"milked": func(t *testing.T) {
			w := buildDairyWorld(t)
			holdBought(t, w, dairyID, "milk")
			if _, err := w.Send(sim.StartHarvest(dairyID, 0)); err != nil {
				t.Fatalf("StartHarvest: %v", err)
			}
			finishWindow(t, w, dairyID)
			wantForgotten(t, w, dairyID, "milk")
		},
		"operator adds": func(t *testing.T) {
			w, stop := wornGoodsWorld(t, 1)
			defer stop()
			holdBought(t, w, "bob", "skillet")
			if _, err := w.Send(sim.AdjustActorHoldings("bob", 0, []sim.ActorInventoryRow{{ItemKind: "skillet", Quantity: 1}})); err != nil {
				t.Fatalf("AdjustActorHoldings: %v", err)
			}
			wantForgotten(t, w, "bob", "skillet")
		},
		"editor replaces the pack": func(t *testing.T) {
			w, stop := wornGoodsWorld(t, 1)
			defer stop()
			holdBought(t, w, "bob", "skillet")
			if _, err := w.Send(sim.SetActorInventory("bob", []sim.ActorInventoryRow{{ItemKind: "skillet", Quantity: 3}})); err != nil {
				t.Fatalf("SetActorInventory: %v", err)
			}
			if held, _ := boughtFrom(t, w, "bob", "skillet"); held != 3 {
				t.Fatalf("bob holds %d, want the 3 the editor set", held)
			}
			wantForgotten(t, w, "bob", "skillet")
		},
		"given": func(t *testing.T) {
			w, stop := wornGoodsWorld(t, 1)
			defer stop()
			holdBought(t, w, "bob", "skillet")
			give(t, w, "alice", "bob", "skillet")
			wantForgotten(t, w, "bob", "skillet")
		},
		"taken as payment": func(t *testing.T) {
			w, stop := wornGoodsWorld(t, 1)
			defer stop()
			mustSend(t, w, func(world *sim.World) { world.Actors["bob"].Inventory["stew"] = 5 })
			holdBought(t, w, "bob", "skillet")
			acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "alice", SellerID: "bob", ItemKind: "stew", Qty: 1, PayItems: []sim.ItemKindQty{{Kind: "skillet", Qty: 1}}})
			wantForgotten(t, w, "bob", "skillet")
		},
		"earned as a wage": func(t *testing.T) {
			w, stop := wornGoodsWorld(t, 1)
			defer stop()
			holdBought(t, w, "bob", "skillet")
			now := time.Now().UTC()
			accepted, until := now.Add(-31*time.Minute), now.Add(-time.Minute)
			seedLaborOffer(t, w, sim.LaborOffer{
				ID: 1, WorkerID: "bob", EmployerID: "alice", RewardItems: []sim.ItemKindQty{{Kind: "skillet", Qty: 1}},
				DurationMin: 30, State: sim.LaborStateWorking, HuddleID: "h1", SceneID: "sc1", AcceptedAt: &accepted, WorkingUntil: &until,
			})
			if _, err := w.Send(sim.EvaluateLaborLedgerSweep(now)); err != nil {
				t.Fatalf("EvaluateLaborLedgerSweep: %v", err)
			}
			wantForgotten(t, w, "bob", "skillet")
		},
		"bought of another": func(t *testing.T) {
			w, stop := wornGoodsWorld(t, 1)
			defer stop()
			holdBought(t, w, "bob", "skillet")
			acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "bob", SellerID: "alice", ItemKind: "skillet", Qty: 1, Amount: 4})
			wantForgotten(t, w, "bob", "skillet")
		},
		"tent and wards come back": func(t *testing.T) {
			w := wardCampWorld(t)
			now := pitchAll(t, w)
			if _, err := w.Send(sim.UseItem("pc", sim.HorseshoeKind, sim.ItemActionHang, now)); err != nil {
				t.Fatalf("hang: %v", err)
			}
			holdBought(t, w, "pc", sim.HorseshoeKind)
			mustSend(t, w, func(world *sim.World) {
				pc := world.Actors["pc"]
				pc.Inventory[sim.TentItemKind] = 1
				pc.BoughtFrom[sim.TentItemKind] = pc.BoughtFrom[sim.HorseshoeKind]
			})
			if _, err := w.Send(sim.StrikeTent("pc", now)); err != nil {
				t.Fatalf("StrikeTent: %v", err)
			}
			landBeats(t, w, now, 4)
			wantForgotten(t, w, "pc", sim.HorseshoeKind)
			wantForgotten(t, w, "pc", sim.TentItemKind)
		},
	}
	for name, way := range ways {
		t.Run(name, way)
	}
}

func TestBoughtFrom_ASaleRecordsTheSeller(t *testing.T) {
	bought := time.Now().UTC().Add(-3 * 24 * time.Hour).Truncate(time.Second)
	order := func(t *testing.T, w *sim.World, buyer sim.ActorID) {
		t.Helper()
		mustSend(t, w, func(world *sim.World) {
			world.Orders[9] = &sim.Order{
				ID: 9, State: sim.OrderStateReady, Item: "skillet", Qty: 1, SellerID: "alice", BuyerID: buyer,
				ConsumerIDs: []sim.ActorID{"bob"}, CreatedAt: bought, ExpiresAt: bought.Add(240 * time.Hour),
			}
		})
		if _, err := w.Send(sim.DeliverOrder("alice", 9, time.Now().UTC())); err != nil {
			t.Fatalf("DeliverOrder: %v", err)
		}
	}
	// bundle sells a skillet and a homespun together, to go to bob.
	bundle := func(t *testing.T, w *sim.World, buyer sim.ActorID, eatHere bool) {
		t.Helper()
		setPack(t, w, "alice", "homespun", 2, 5) // the one she wears is not for sale
		acceptSeeded(t, w, sim.PayLedgerEntry{
			BuyerID: buyer, SellerID: "alice", Amount: 4, ConsumeNow: eatHere, ConsumerIDs: []sim.ActorID{"bob"},
			Lines: []sim.QuoteLine{{ItemKind: "homespun", Qty: 1}, {ItemKind: "skillet", Qty: 1}},
		})
	}
	for name, c := range map[string]struct {
		move   func(t *testing.T, w *sim.World)
		seller string
		at     time.Time // zero: at the handover
	}{
		"for coin": {func(t *testing.T, w *sim.World) {
			acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "bob", SellerID: "alice", ItemKind: "skillet", Qty: 1, Amount: 4})
		}, "Alice", time.Time{}},
		"for goods": {func(t *testing.T, w *sim.World) {
			acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "bob", SellerID: "alice", ItemKind: "skillet", Qty: 1, PayItems: []sim.ItemKindQty{{Kind: "stew", Qty: 1}}})
		}, "Alice", time.Time{}},
		"left over from an eat-here sale": {func(t *testing.T, w *sim.World) {
			// Nobody can eat a skillet, so he keeps it all.
			acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "bob", SellerID: "alice", ItemKind: "skillet", Qty: 1, Amount: 4, ConsumeNow: true})
		}, "Alice", time.Time{}},
		"a bundle to take home":             {func(t *testing.T, w *sim.World) { bundle(t, w, "bob", false) }, "Alice", time.Time{}},
		"left over from an eat-here bundle": {func(t *testing.T, w *sim.World) { bundle(t, w, "bob", true) }, "Alice", time.Time{}},
		"a bundle somebody else paid for": {func(t *testing.T, w *sim.World) {
			mustSend(t, w, func(world *sim.World) {
				world.Actors["carol"] = &sim.Actor{ID: "carol", DisplayName: "Carol", Kind: sim.KindNPCShared, CurrentHuddleID: "h1", Coins: 50, Inventory: map[sim.ItemKind]int{}}
				world.Huddles["h1"].Members["carol"] = struct{}{}
			})
			bundle(t, w, "carol", false)
		}, "", time.Time{}},
		"ordered, handed over days later": {func(t *testing.T, w *sim.World) { order(t, w, "bob") }, "Alice", bought},
		"somebody else paid for it":       {func(t *testing.T, w *sim.World) { order(t, w, "carol") }, "", time.Time{}},
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := wornGoodsWorld(t, 1)
			defer stop()
			c.move(t, w)
			held, p := boughtFrom(t, w, "bob", "skillet")
			if held != 1 || p.Seller != c.seller {
				t.Fatalf("bob holds %d, bought of %q; want 1 of %q", held, p.Seller, c.seller)
			}
			if c.seller == "" {
				return
			}
			if !c.at.IsZero() && !p.At.Equal(c.at) || c.at.IsZero() && time.Since(p.At) > time.Minute {
				t.Errorf("bought at %v, want %v", p.At, c.at)
			}
			// The last one goes, and the record with it.
			if _, err := w.Send(sim.AdjustActorHoldings("bob", 0, []sim.ActorInventoryRow{{ItemKind: "skillet", Quantity: -1}})); err != nil {
				t.Fatalf("AdjustActorHoldings: %v", err)
			}
			if _, p := boughtFrom(t, w, "bob", "skillet"); p != (sim.Purchase{}) {
				t.Errorf("none left, but still bought of %q", p.Seller)
			}
		})
	}
}

// A meal eaten on the spot never reaches the pack, so there is nothing to record. What
// he could not eat goes in his pack, as bought.
func TestBoughtFrom_EatenOnTheSpot(t *testing.T) {
	for _, c := range []struct{ qty, kept int }{{1, 0}, {3, 2}} {
		w, stop := wornGoodsWorld(t, 1)
		mustSend(t, w, func(world *sim.World) { world.Actors["alice"].Needs = map[sim.NeedKey]int{"hunger": 1} })
		acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "alice", SellerID: "bob", ItemKind: "stew", Qty: c.qty, ConsumeNow: true})
		held, p := boughtFrom(t, w, "alice", "stew")
		if held != c.kept || (p.Seller == "Bob") != (c.kept > 0) {
			t.Errorf("ordered %d: alice holds %d, bought of %q; want %d left over", c.qty, held, p.Seller, c.kept)
		}
		stop()
	}
}
