package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// sale_receivers_test.go — LLM-1520.

// A call that leaves consume_now out is told apart from one that says false. The
// first case is Master Whitcombe's own call, live on 2026-12-23.
func TestDecodePayWithItem_ConsumeNowLeftOut(t *testing.T) {
	for raw, want := range map[string][2]bool{ // {ConsumeNow, ConsumeNowUnstated}
		`{"quote_id":12,"item":"water","qty":1,"amount":1}`: {false, true},
		`{"quote_id":12,"amount":1,"consume_now":null}`:     {false, true},
		`{"quote_id":12,"amount":1,"consume_now":false}`:    {false, false},
		`{"quote_id":12,"amount":1,"consume_now":"true"}`:   {true, false},
	} {
		got, err := DecodePayWithItemArgs(json.RawMessage(raw))
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		args := got.(PayWithItemArgs)
		if args.ConsumeNow != want[0] || args.ConsumeNowUnstated != want[1] {
			t.Errorf("%s: ConsumeNow %v, unstated %v; want %v", raw, args.ConsumeNow, args.ConsumeNowUnstated, want)
		}
	}
}

// The payer is never told that goods bought for someone else are in the payer's pack.
func TestSettledPayContent_ForSomeoneElse(t *testing.T) {
	args := PayWithItemArgs{Seller: "John Ellis", Item: "water", Qty: 1, Amount: 1, QuoteID: 12}
	for _, tc := range []struct {
		name string
		r    sim.PayWithItemResult
		want string
	}{
		{"drunk here", sim.PayWithItemResult{Receivers: []string{"Jefferey"}}, " Jefferey has it now, not you."},
		{"taken away", sim.PayWithItemResult{Receivers: []string{"Jefferey"}, TookHome: true}, " Jefferey has it now, not you."},
		{"taken away by both", sim.PayWithItemResult{Receivers: []string{"Jefferey"}, BuyerToo: true, TookHome: true}, " Your share is in your pack, and Jefferey has theirs."},
	} {
		got := settledPayContent(args, tc.r, "")
		if !strings.Contains(got, tc.want) || strings.Contains(got, "The goods are in your pack") {
			t.Errorf("%s: %q, want it to say %q", tc.name, got, tc.want)
		}
	}
}
