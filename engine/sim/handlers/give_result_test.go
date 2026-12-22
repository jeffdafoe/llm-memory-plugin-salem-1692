package handlers

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// What the giver reads after the give call: a gift to a player is done (LLM-1418), one
// to a villager is not told as done.
func TestGiveResultContent(t *testing.T) {
	call := &ValidatedCall{Name: "give", DecodedArgs: GiveArgs{With: "jefferey"}}
	got := commitResultContent(call, sim.GiftHandedOver{LedgerID: 7, To: "Jefferey", Goods: "2 loaves of bread"})
	if want := "[ok] You gave Jefferey 2 loaves of bread as a gift. The goods are in their pack now — there is no answer to wait for."; got != want {
		t.Errorf("to a player:\n got %q\nwant %q", got, want)
	}
	if got := commitResultContent(call, sim.PayWithItemResult{LedgerID: 8, State: sim.PayLedgerStatePending}); got != "[ok]" {
		t.Errorf("to a villager: %q", got)
	}
}

// A gift to a player leaves nothing pending to refuse a repeat, so the same call twice in
// one turn is stopped by the guard on identical calls.
func TestGiveIsDedupedWithinATurn(t *testing.T) {
	give := func(qty int) *ValidatedCall {
		return &ValidatedCall{
			Name: "give", Entry: &RegistryEntry{Class: ClassCommit},
			DecodedArgs: GiveArgs{With: "Jefferey", Give: payItemList{{Item: "bread", Qty: qty}}},
		}
	}
	first, ok := genericCallKey(give(1))
	if !ok {
		t.Fatal("give is not guarded")
	}
	if again, _ := genericCallKey(give(1)); again != first {
		t.Error("the same gift has another key")
	}
	if other, _ := genericCallKey(give(2)); other == first {
		t.Error("another gift has the same key")
	}
}
