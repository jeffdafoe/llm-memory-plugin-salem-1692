package handlers

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1578: what buyer and seller read as the result of their calls when the load goes by
// the ox cart.
func TestCartLoadResults(t *testing.T) {
	load := sim.PayWithItemResult{CartFee: 2, CartTo: "Inn"}
	for name, tc := range map[string]struct {
		got  string
		want string
	}{
		"placed":  {cartLoadNote(load, false), "if they accept, the ox cart brings it to the Inn; 2 of your coins are for the cart"},
		"settled": {cartLoadNote(load, true), "the ox cart brings it to the Inn; do not wait for it"},
		"seller": {acceptSettleLead(payResponseResult{State: sim.PayLedgerStateAccepted,
			CartLoad: &sim.CartLoadTaken{OrderID: 42, BuyerName: "Hannah Boggs", Goods: "10 bundles of firewood", Charged: 8, Fee: 2, Place: "Inn"}}),
			"Hannah Boggs has paid 8 coins for 10 bundles of firewood. The ox cart brings the load to the Inn as order #42, so there is nothing for you to hand over. When it is there, 6 coins of that are yours, and 2 are for the cart."},
	} {
		if !strings.Contains(tc.got, tc.want) {
			t.Errorf("%s: %q, want %q in it", name, tc.got, tc.want)
		}
	}
	if note := cartLoadNote(sim.PayWithItemResult{TookHome: true}, true); note != "" {
		t.Errorf("goods she carries off: %q", note)
	}
}
