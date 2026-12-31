package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pay_with_item_maker_order_test.go — LLM-1689. A sale that is over does not stop an
// order to the person who makes the good. Live 2026-12-30: Reuben, who makes the cider,
// drank one mug at John's tavern. John's page told him to order more cider from Reuben,
// and the engine refused 15 orders because of that mug.
//
// Helpers (buildPayWithItemWorld, seedQuote, seedLedgerEntry, mustSend, rememberSoldTo)
// live in the other pay_with_item tests of this package. Bread stands for the cider.

func TestPayWithItem_OrderFromTheMaker(t *testing.T) {
	const (
		sellingSteer = "you're the one selling bread to Reuben"
		churnSteer   = "you don't buy your own goods straight back"
	)
	keeps := &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "bread", Source: sim.RestockSourceBuy, Max: 6}}}
	makes := &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "bread", Source: sim.RestockSourceProduce, Max: 30}}}
	at := time.Now().UTC()

	soldHimOneHere := func(t *testing.T, w *sim.World) {
		seedLedgerEntry(t, w, sim.PayLedgerEntry{
			ID: 300, BuyerID: "reuben", SellerID: "john", ItemKind: "bread", Qty: 1,
			Amount: 2, State: sim.PayLedgerStateAccepted, CreatedAt: at, ResolvedAt: at,
			SceneID: "sc1", HuddleID: "h1",
		})
		rememberSoldTo(t, w, "john", "reuben", "bread", at)
	}
	soldHimOneEarlier := func(t *testing.T, w *sim.World) {
		rememberSoldTo(t, w, "john", "reuben", "bread", at.Add(-time.Hour))
	}
	john := func(target sim.ActorID, expires time.Time) sim.SceneQuote {
		return sim.SceneQuote{
			ID: 40, SceneID: "sc1", SellerID: "john", TargetBuyer: target,
			Lines: []sim.QuoteLine{{ItemKind: "bread", Qty: 1}}, Amount: 2,
			State: sim.SceneQuoteStateActive, CreatedAt: at.Add(-time.Hour), ExpiresAt: expires,
		}
	}
	reubenAsks := func(t *testing.T, w *sim.World, expires time.Time) {
		seedLedgerEntry(t, w, sim.PayLedgerEntry{
			ID: 301, BuyerID: "reuben", SellerID: "john", ItemKind: "bread", Qty: 1, Amount: 2,
			State: sim.PayLedgerStatePending, CreatedAt: at.Add(-time.Hour), ExpiresAt: expires,
			SceneID: "sc1", HuddleID: "h1",
		})
	}
	later, past := at.Add(10*time.Minute), at.Add(-time.Second)

	for _, tc := range []struct {
		name         string
		john, reuben *sim.RestockPolicy
		set          []func(t *testing.T, w *sim.World)
		refused      string // "" = the offer is made, or settled when it takes a quote of his
	}{
		{"sold him one in this conversation", keeps, makes, []func(*testing.T, *sim.World){soldHimOneHere}, ""},
		{"sold him one an hour ago, elsewhere", keeps, makes, []func(*testing.T, *sim.World){soldHimOneEarlier}, ""},
		{"sold him one here, and he has plenty", keeps, makes, []func(*testing.T, *sim.World){soldHimOneHere, func(t *testing.T, w *sim.World) {
			mustSend(t, w, func(world *sim.World) { world.Actors["reuben"].Goods.Set("bread", 20) })
		}}, ""},
		{"no policy of his own", nil, makes, []func(*testing.T, *sim.World){soldHimOneHere}, ""},

		// Who makes the good decides it. These are LLM-189 and LLM-555 as before.
		{"he does not make it, sold here", keeps, keeps, []func(*testing.T, *sim.World){soldHimOneHere}, sellingSteer},
		{"he does not make it, sold earlier", keeps, keeps, []func(*testing.T, *sim.World){soldHimOneEarlier}, churnSteer},
		{"both make it, sold here", makes, makes, []func(*testing.T, *sim.World){soldHimOneHere}, sellingSteer},
		{"both make it, sold earlier", makes, makes, []func(*testing.T, *sim.World){soldHimOneEarlier}, churnSteer},
		{"the maker buys back what he sold", makes, keeps, []func(*testing.T, *sim.World){soldHimOneEarlier}, churnSteer},

		// A sale to the maker that is still open: most likely the seller's mistake.
		{"his own quote to the maker stands", keeps, makes, []func(*testing.T, *sim.World){func(t *testing.T, w *sim.World) { seedQuote(t, w, john("reuben", later)) }}, sellingSteer},
		{"the maker's offer waits for him, sold here", keeps, makes, []func(*testing.T, *sim.World){soldHimOneHere, func(t *testing.T, w *sim.World) { reubenAsks(t, w, later) }}, "settle it with accept_pay, offer id 301"},
		{"the maker's offer waits for him, sold earlier", keeps, makes, []func(*testing.T, *sim.World){soldHimOneEarlier, func(t *testing.T, w *sim.World) { reubenAsks(t, w, later) }}, churnSteer},

		// Without a sale of his own to the maker there is nothing to refuse, as before.
		{"the maker's offer waits for him, nothing sold", keeps, makes, []func(*testing.T, *sim.World){func(t *testing.T, w *sim.World) { reubenAsks(t, w, later) }}, ""},
		// A quote of the maker for him settles the direction (LLM-551), also against his own.
		{"each has a quote for the other", keeps, makes, []func(*testing.T, *sim.World){soldHimOneHere, func(t *testing.T, w *sim.World) {
			seedQuote(t, w, john("reuben", later))
			seedQuote(t, w, sim.SceneQuote{
				ID: 41, SceneID: "sc1", SellerID: "reuben", TargetBuyer: "john",
				Lines: []sim.QuoteLine{{ItemKind: "bread", Qty: 1}}, Amount: 2,
				State: sim.SceneQuoteStateActive, CreatedAt: at, ExpiresAt: later,
			})
		}}, ""},

		// And one that is not open any more, or was never for the maker alone.
		{"his quote to the maker has lapsed", keeps, makes, []func(*testing.T, *sim.World){soldHimOneHere, func(t *testing.T, w *sim.World) { seedQuote(t, w, john("reuben", past)) }}, ""},
		{"his quote is for the whole room", keeps, makes, []func(*testing.T, *sim.World){soldHimOneHere, func(t *testing.T, w *sim.World) { seedQuote(t, w, john("", later)) }}, ""},
		{"the maker's offer has lapsed", keeps, makes, []func(*testing.T, *sim.World){soldHimOneHere, func(t *testing.T, w *sim.World) { reubenAsks(t, w, past) }}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
				{id: "john", displayName: "John", kind: sim.KindNPCStateful, huddleID: "h1", coins: 60, inventory: map[sim.ItemKind]int{"bread": 2}},
				{id: "reuben", displayName: "Reuben", kind: sim.KindNPCStateful, huddleID: "h1", coins: 30, inventory: map[sim.ItemKind]int{"bread": 1}},
			})
			defer stop()
			mustSend(t, w, func(world *sim.World) {
				world.Actors["john"].RestockPolicy = tc.john
				world.Actors["reuben"].RestockPolicy = tc.reuben
			})
			for _, set := range tc.set {
				set(t, w)
			}

			res, err := w.Send(sim.PayWithItem("john", "Reuben", "bread", 6, 14, false, nil, nil, 0, 0, "", at))
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("err = %v, want a refusal with %q", err, tc.refused)
				}
				return
			}
			if err != nil {
				t.Fatalf("the order was refused: %v", err)
			}
			if got := res.(sim.PayWithItemResult).State; got != sim.PayLedgerStatePending {
				t.Errorf("state = %q, want pending: the maker answers the order", got)
			}
		})
	}
}
