package handlers

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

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

// The whole path of a treat: Alice's call names Carol and leaves consume_now out, as
// the models do. Carol drinks, Alice pays, and Alice is told who has it.
func TestPayWithItem_TreatEndToEnd(t *testing.T) {
	w := buildPayResponseWorld(t)
	w.Actors["bob"].Inventory["ale"] = 3
	alice := w.Actors["alice"]
	alice.Needs = map[sim.NeedKey]int{"thirst": 19}
	carol := &sim.Actor{ID: "carol", DisplayName: "Carol", Kind: sim.KindPC, State: sim.StateIdle,
		InsideStructureID: "tavern", Needs: map[sim.NeedKey]int{"thirst": 19},
		Inventory: map[sim.ItemKind]int{}, RecentActions: sim.NewRingBuffer[sim.Action](4)}
	w.Actors["carol"] = carol
	// The three talk together: a conversation, and the scene it is in.
	for _, id := range []sim.ActorID{"alice", "carol"} {
		if _, err := sim.EnsureColocatedHuddle(id, time.Now().UTC()).Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	if carol.CurrentHuddleID == "" || carol.CurrentHuddleID != alice.CurrentHuddleID {
		t.Fatalf("Carol is in %q and Alice in %q, want one conversation", carol.CurrentHuddleID, alice.CurrentHuddleID)
	}
	var scene sim.SceneID
	for id, sc := range w.Scenes {
		if _, in := sc.Huddles[alice.CurrentHuddleID]; in {
			scene = id
		}
	}
	w.Quotes[12] = &sim.SceneQuote{ID: 12, SceneID: scene, SellerID: "bob", TargetBuyer: "alice", ConsumeNow: true,
		Lines: []sim.QuoteLine{{ItemKind: "ale", Qty: 1}}, Amount: 1,
		State: sim.SceneQuoteStateActive, ExpiresAt: time.Now().Add(10 * time.Minute)}
	coins := alice.Coins

	_, text := placeFromJSON(t, w, `{"quote_id":12,"item":"ale","qty":1,"amount":1,"consumers":["Carol"],"say":"A coin it is. Hand it to Carol."}`)
	if carol.Needs["thirst"] >= 19 || alice.Needs["thirst"] != 19 {
		t.Errorf("thirst: Carol %d, Alice %d; want only Carol's to fall from 19", carol.Needs["thirst"], alice.Needs["thirst"])
	}
	if alice.Coins != coins-1 || alice.Inventory["ale"] != 0 || carol.Inventory["ale"] != 0 {
		t.Errorf("Alice has %d coins and %d ale, Carol %d ale; want %d, 0 and 0", alice.Coins, alice.Inventory["ale"], carol.Inventory["ale"], coins-1)
	}
	if !strings.Contains(text, "Carol has it now, not you.") {
		t.Errorf("Alice is told %q, want who has it", text)
	}
}
