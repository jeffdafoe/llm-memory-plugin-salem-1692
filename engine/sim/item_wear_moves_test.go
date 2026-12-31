package sim_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// item_wear_moves_test.go — LLM-1192. Each garment or tool keeps its own wear,
// whoever holds it.

// wornUnits lists the wear left on each worn unit of kind the actor holds.
func wornUnits(t *testing.T, w *sim.World, id sim.ActorID, kind sim.ItemKind) []int {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors[id]
		units := slices.Clone(a.Goods.Row(kind).Spares)
		if left := a.Goods.Row(kind).GarmentLeft + a.Goods.Row(kind).ToolLeft; left > 0 {
			units = append(units, left)
		}
		slices.Sort(units)
		return units, nil
	}})
	if err != nil {
		t.Fatalf("wornUnits: %v", err)
	}
	return res.([]int)
}

func wantWorn(t *testing.T, w *sim.World, id sim.ActorID, kind sim.ItemKind, want ...int) {
	t.Helper()
	if got := wornUnits(t, w, id, kind); !slices.Equal(got, want) {
		t.Errorf("%s's worn %s = %v, want %v", id, kind, got, want)
	}
}

// setPack puts qty of kind in the actor's pack, the one in use with left to go.
func setPack(t *testing.T, w *sim.World, id sim.ActorID, kind sim.ItemKind, qty, left int) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors[id]
		row := a.Goods.Row(kind)
		row.Qty = qty
		if left > 0 && kind == "skillet" {
			row.ToolLeft = left
		} else if left > 0 {
			row.GarmentLeft = left
		}
		a.Goods.Restore(kind, row)
		return nil, nil
	}}); err != nil {
		t.Fatalf("setPack: %v", err)
	}
}

// give has from hand one of kind to the other, who takes it.
func give(t *testing.T, w *sim.World, from, to sim.ActorID, kind sim.ItemKind) {
	t.Helper()
	at := time.Now().UTC()
	name := map[sim.ActorID]string{"alice": "Alice", "bob": "Bob"}[to]
	res, err := w.Send(sim.GiveItems(from, name, giftLine(kind, 1), "", at))
	if err != nil {
		t.Fatalf("GiveItems: %v", err)
	}
	if _, err := w.Send(sim.AcceptGift(to, res.(sim.PayWithItemResult).LedgerID, at.Add(time.Second))); err != nil {
		t.Fatalf("AcceptGift: %v", err)
	}
}

func TestGivenAwayAndBack_IsAsWornAsBefore(t *testing.T) {
	bobs := map[string]struct{ qty, left int }{
		"bob holds none":             {0, 0},
		"bob holds a fresh one":      {1, 0},
		"bob wears his own":          {1, 15},
		"bob has a fresh spare also": {2, 15},
	}
	for name, bob := range bobs {
		for _, kind := range []sim.ItemKind{"homespun", "skillet"} {
			t.Run(name+"/"+string(kind), func(t *testing.T) {
				w, stop := wornGoodsWorld(t, 1)
				defer stop()
				setPack(t, w, "alice", kind, 1, 5)
				setPack(t, w, "bob", kind, bob.qty, bob.left)
				before := wornUnits(t, w, "bob", kind)

				give(t, w, "alice", "bob", kind)
				wantWorn(t, w, "alice", kind)
				wantWorn(t, w, "bob", kind, append([]int{5}, before...)...)

				give(t, w, "bob", "alice", kind)
				wantWorn(t, w, "alice", kind, 5)
				wantWorn(t, w, "bob", kind, before...)

				// A new one is fresh, whatever is in the pack.
				if _, err := w.Send(sim.AdjustActorHoldings("alice", 0, []sim.ActorInventoryRow{{ItemKind: string(kind), Quantity: 1}})); err != nil {
					t.Fatalf("give alice a new %s: %v", kind, err)
				}
				wantWorn(t, w, "alice", kind, 5)
			})
		}
	}
}

// A skillet, because a garment someone wears is not for sale or pay (SpokenFor).
func TestWearGoesWithTheGoods_EveryWayTheyChangeHands(t *testing.T) {
	ways := map[string]func(t *testing.T, w *sim.World){
		"sale": func(t *testing.T, w *sim.World) {
			acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "bob", SellerID: "alice", ItemKind: "skillet", Qty: 1, Amount: 4})
		},
		"served now": func(t *testing.T, w *sim.World) {
			acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "bob", SellerID: "alice", ItemKind: "skillet", Qty: 1, Amount: 4, ConsumeNow: true})
		},
		"payment in goods": func(t *testing.T, w *sim.World) {
			acceptSeeded(t, w, sim.PayLedgerEntry{BuyerID: "alice", SellerID: "bob", ItemKind: "stew", Qty: 1, PayItems: []sim.ItemKindQty{{Kind: "skillet", Qty: 1}}})
		},
		"bundle": func(t *testing.T, w *sim.World) {
			at := time.Now().UTC()
			// A spare homespun to sell: the one she wears is not for sale (LLM-1255).
			setPack(t, w, "alice", "homespun", 2, 5)
			seedQuote(t, w, sim.SceneQuote{
				ID: 7, SceneID: "sc1", SellerID: "alice", Amount: 4, State: sim.SceneQuoteStateActive, ExpiresAt: at.Add(10 * time.Minute),
				Lines: []sim.QuoteLine{{ItemKind: "homespun", Qty: 1}, {ItemKind: "skillet", Qty: 1}},
			})
			if _, err := w.Send(sim.PayWithItem("bob", "Alice", "homespun", 1, 4, false, nil, nil, 7, 0, "", at)); err != nil {
				t.Fatalf("take the bundle: %v", err)
			}
		},
		"wage": func(t *testing.T, w *sim.World) {
			now := time.Now().UTC()
			accepted, until := now.Add(-31*time.Minute), now.Add(-time.Minute)
			seedLaborOffer(t, w, sim.LaborOffer{
				ID: 1, WorkerID: "bob", EmployerID: "alice", RewardItems: []sim.ItemKindQty{{Kind: "skillet", Qty: 1}},
				DurationMin: 30, State: sim.LaborStateWorking, HuddleID: "h1", SceneID: "sc1", AcceptedAt: &accepted, WorkingUntil: &until,
			})
			if _, err := w.Send(sim.EvaluateLaborLedgerSweep(now)); err != nil {
				t.Fatalf("EvaluateLaborLedgerSweep: %v", err)
			}
		},
	}
	for way, move := range ways {
		t.Run(way, func(t *testing.T) {
			w, stop := wornGoodsWorld(t, 1)
			defer stop()
			move(t, w)
			if h := readHoldings(t, w, "bob"); h.inv["skillet"] != 1 {
				t.Fatalf("bob holds %d skillets, want 1", h.inv["skillet"])
			}
			wantWorn(t, w, "bob", "skillet", 2)
			wantWorn(t, w, "alice", "skillet")
		})
	}
}

// The smith hands over the one he made, not a worn one he took in meanwhile. If
// the worn one is all he has left, it arrives as new.
func TestMadeToOrder_IsNew(t *testing.T) {
	for name, c := range map[string]struct {
		held  int
		keeps []int
	}{
		"the new one is there": {3, []int{2, 5}},
		"only worn ones left":  {2, []int{2}},
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := wornGoodsWorld(t, 1)
			defer stop()
			at := time.Now().UTC()
			if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
				a := world.Actors["alice"]
				a.Goods.Set("skillet", c.held) // 2 uses left on her own, and a worn spare
				a.Goods = a.Goods.WithSpares(map[sim.ItemKind][]int{"skillet": {5}})
				world.Orders[9] = &sim.Order{
					ID: 9, State: sim.OrderStateReady, Item: "skillet", Qty: 1, SellerID: "alice", BuyerID: "bob",
					ConsumerIDs: []sim.ActorID{"bob"}, CreatedAt: at, ExpiresAt: at.Add(time.Hour),
				}
				return nil, nil
			}}); err != nil {
				t.Fatalf("seed the order: %v", err)
			}
			if _, err := w.Send(sim.DeliverOrder("alice", 9, at.Add(time.Minute))); err != nil {
				t.Fatalf("DeliverOrder: %v", err)
			}
			if h := readHoldings(t, w, "bob"); h.inv["skillet"] != 1 {
				t.Fatalf("bob holds %d skillets, want 1", h.inv["skillet"])
			}
			wantWorn(t, w, "bob", "skillet")
			wantWorn(t, w, "alice", "skillet", c.keeps...)
		})
	}
}

// A worn one paid toward another of its kind is not the one handed back.
func TestTradeIn_BuyerGetsTheSellersOwn(t *testing.T) {
	w, stop := wornGoodsWorld(t, 1)
	defer stop()
	setPack(t, w, "bob", "skillet", 1, 15)
	acceptSeeded(t, w, sim.PayLedgerEntry{
		BuyerID: "alice", SellerID: "bob", ItemKind: "skillet", Qty: 1,
		PayItems: []sim.ItemKindQty{{Kind: "skillet", Qty: 1}},
	})
	wantWorn(t, w, "alice", "skillet", 15)
	wantWorn(t, w, "bob", "skillet", 2)
}
