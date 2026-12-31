package handlers_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/handlers"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// TestSellAcceptsTheListedCount ties the prompt to the tool (LLM-1421): the count beside a
// good in "Your goods to sell" is the most that `sell` accepts from the shelf. One more is
// refused, or is an order to make when she makes the good herself.
// The world is live, so the list comes from the published snapshot and the tool from the
// world itself: the two views that must not drift apart.
func TestSellAcceptsTheListedCount(t *testing.T) {
	for _, tc := range []struct {
		name       string
		item       sim.ItemKind // "" is bread
		held, owed int
		garment    bool // one unit is the one on her back
		makes      bool // she makes the good, so she can sell past her shelf
		want       int
		refusal    string // what sell says to one more; "" is that it takes the order
	}{
		{name: "owes none", held: 5, want: 5, refusal: "insufficient stock"},
		{name: "owes some", held: 5, owed: 2, want: 3, refusal: "insufficient stock"},
		{name: "owes all", held: 2, owed: 2, refusal: "free to sell"},
		{name: "owes more than she holds", held: 2, owed: 6, refusal: "free to sell"},
		{name: "eat-here, owes some", item: "stew", held: 5, owed: 2, want: 3, refusal: "insufficient stock"},
		{name: "wears one", held: 3, garment: true, want: 2, refusal: "you can spare only 2"},
		{name: "owes one and wears one", held: 3, owed: 1, garment: true, want: 1, refusal: "you can spare only 1"},
		{name: "makes it, owes some", held: 5, owed: 2, makes: true, want: 3},
		{name: "makes it, owes all", held: 2, owed: 2, makes: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := tc.item
			if item == "" {
				item = "bread"
			}
			w, stop := buildArrivalWorld(t)
			defer stop()
			sell := func(item sim.ItemKind, qty int) (toOrder bool, err error) {
				cmd, err := handlers.HandleSceneQuote(handlers.HandlerInput{
					ActorID: "seller", AttemptID: "tk-1",
					Args: handlers.SceneQuoteArgs{Lines: []handlers.SceneQuoteLineArg{{ItemKind: string(item), Qty: qty}}, Amount: 6},
				})
				if err != nil {
					t.Fatalf("HandleSceneQuote: %v", err)
				}
				res, err := w.Send(cmd)
				if err != nil {
					return false, err
				}
				return w.Published().Quotes[res.(sim.SceneQuoteCreateResult).QuoteID].MakeToOrder, nil
			}
			// The first sell puts the two in a conversation, which the list needs.
			stockSeller(t, w, "ale", 1)
			if _, err := sell("ale", 1); err != nil {
				t.Fatalf("sell the ale: %v", err)
			}
			if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
				seller := world.Actors["seller"]
				seller.WorkStructureID = "farm"
				seller.BusinessownerState = &sim.BusinessownerState{}
				seller.Goods = sim.GoodsOf(map[sim.ItemKind]int{item: tc.held})
				if tc.garment {
					world.ItemKinds[item].WearMinutes = 600
				}
				if tc.makes {
					seller.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: item, Source: sim.RestockSourceProduce, Max: 10}}}
					world.Recipes = map[sim.ItemKind]*sim.ItemRecipe{item: {OutputItem: item, OutputQty: 1, RateQty: 1, RatePerHours: 1}}
				}
				if tc.owed > 0 {
					now := time.Now()
					world.Orders[7] = &sim.Order{
						ID: 7, State: sim.OrderStateReady, SellerID: "seller", BuyerID: "buyer", Item: item, Qty: tc.owed,
						ConsumerIDs: []sim.ActorID{"buyer"}, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
					}
				}
				return nil, nil
			}}); err != nil {
				t.Fatalf("setup: %v", err)
			}

			listed, snap := 0, w.Published()
			if v := perception.Build(snap, "seller", nil).OfferableCustomers; v != nil {
				for _, g := range v.Goods {
					if g.Label == snap.ItemKinds[item].DisplayLabel {
						listed = g.OnHand
					}
				}
			} else if tc.want > 0 {
				t.Fatal("no for-sale list")
			}
			if listed != tc.want {
				t.Fatalf("%d listed, want %d", listed, tc.want)
			}
			// One more first: a posted offer does not reserve stock, but nothing here should
			// lean on that.
			toOrder, err := sell(item, listed+1)
			switch {
			case tc.refusal == "":
				if err != nil || !toOrder {
					t.Errorf("sell %d with %d listed: to order = %v, err %v, want an order", listed+1, listed, toOrder, err)
				}
			case err == nil:
				t.Errorf("sell accepted %d with %d listed", listed+1, listed)
			case !strings.Contains(err.Error(), tc.refusal):
				t.Errorf("sell refused with %q, want %q in it", err, tc.refusal)
			}
			if listed > 0 {
				if toOrder, err := sell(item, listed); err != nil || toOrder {
					t.Errorf("sell %d, the listed count: to order = %v, err %v, want a sale from the shelf", listed, toOrder, err)
				}
			}
		})
	}
}
