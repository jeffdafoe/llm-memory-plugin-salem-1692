package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// coin_refusal_test.go — LLM-1598: a refusal for want of coin says what the buyer has, and
// only the ways out that are open to him.
func TestCoinRefusalNamesOnlyOpenWays(t *testing.T) {
	bread := []sim.QuoteLineInput{{ItemName: "bread", Qty: 2}}
	supper := []sim.QuoteLineInput{{ItemName: "stew", Qty: 1}, {ItemName: "ale", Qty: 1}}
	cases := []struct {
		name    string
		coins   int
		goods   bool // he has wheat to spare
		lines   []sim.QuoteLineInput
		quote   int // the price of her lot that he takes; 0: he makes the offer himself
		amount  int
		says    []string
		without []string
	}{
		{"her lot, no coin and no goods", 0, false, supper, 10, 10,
			[]string{"have 0 to spend, need 10", "Tell them so, or let it go."}, []string{"goods you carry", "offer of your own"}},
		{"her lot, no coin but goods", 0, true, supper, 10, 10,
			[]string{"Offer goods you carry instead", "no quote_id"}, []string{"Tell them so"}},
		{"her lot, some coin", 7, false, supper, 8, 8,
			[]string{"have 7 to spend, need 8", "with no quote_id, for 7 coins or less"}, []string{"goods you carry"}},
		{"her lot, some coin and goods", 7, true, supper, 8, 8,
			[]string{"for 7 coins or less, or pay with goods you carry"}, nil},
		{"her lot, and he names more than he has for no reason", 9, false, supper, 8, 12,
			[]string{"you named more than they ask", "with amount 8"}, []string{"more than you have"}},
		{"his own offer, no coin and no goods", 0, false, bread, 0, 6,
			[]string{"have 0 to spend, need 6", "Tell them so, or let it go."}, []string{"goods you carry", "even one", "lower the quantity"}},
		{"his own offer, no coin but goods", 0, true, bread, 0, 6,
			[]string{"Pay with goods you carry"}, []string{"quote_id", "even one"}},
		{"his own offer, coin for one", 4, false, bread, 0, 6,
			[]string{"you can afford 1; lower the quantity."}, []string{"goods you carry"}},
		{"his own offer, not coin for one", 2, true, bread, 0, 6,
			[]string{"can't afford even one", "offer no more than 2 coins, or pay with goods you carry"}, []string{"lower the quantity"}},
		{"his own offer for several goods", 4, false, supper, 0, 8,
			[]string{"offer for fewer goods."}, []string{"goods you carry"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pack := map[sim.ItemKind]int{}
			if tc.goods {
				pack["wheat"] = 3
			}
			w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
				{id: "lewis", displayName: "Lewis Walker", kind: sim.KindNPCShared, huddleID: "h1", coins: tc.coins, inventory: pack},
				{id: "john", displayName: "John Ellis", kind: sim.KindNPCStateful, huddleID: "h1",
					inventory: map[sim.ItemKind]int{"stew": 9, "ale": 9, "bread": 9}},
			})
			defer stop()
			at := time.Now().UTC()
			var id sim.QuoteID
			opts := sim.PayWithItemOpts{ConsumeNowUnstated: true}
			if tc.quote > 0 {
				res, err := w.Send(sim.SceneQuoteCreate("john", tc.lines, tc.quote, false, "", nil, at))
				if err != nil {
					t.Fatalf("SceneQuoteCreate: %v", err)
				}
				id = res.(sim.SceneQuoteCreateResult).QuoteID
			} else {
				opts.Lines = tc.lines
			}
			_, err := w.Send(sim.PayWithItem("lewis", "John Ellis", "", 0, tc.amount, false, nil, nil, id, 0, "", at, opts))
			if err == nil {
				t.Fatal("the offer went through")
			}
			for _, want := range tc.says {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("refusal %q does not say %q", err, want)
				}
			}
			for _, not := range append(tc.without, "smaller offer", "bed and board") {
				if strings.Contains(err.Error(), not) {
					t.Errorf("refusal %q says %q", err, not)
				}
			}
			if id != 0 && strings.Contains(sim.PlayerWords(err), "quote") {
				t.Errorf("a player reads %q, and he has never seen a quote_id", sim.PlayerWords(err))
			}
		})
	}
}
