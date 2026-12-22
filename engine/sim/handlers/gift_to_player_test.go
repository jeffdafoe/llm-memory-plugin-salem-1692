package handlers_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The giver of a gift to a player reads of it in the result of the give call, so
// nothing wakes them to tell it again (LLM-1418).
func TestSubscriber_GiftToPlayer_DoesNotWakeTheGiver(t *testing.T) {
	now := time.Now().UTC()
	w, stop := buildReactorWorld(t, []reactorActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"bread": 3}},
		{id: "jeff", displayName: "Jefferey", kind: sim.KindPC, huddleID: "h1"},
	})
	defer stop()
	if _, err := w.Send(sim.StampPCSeen("jeff")); err != nil {
		t.Fatal(err)
	}
	res, err := w.Send(sim.GiveItems("alice", "Jefferey", []sim.PayItemInput{{Item: "bread", Qty: 2}}, "", now))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := res.(sim.GiftHandedOver); !ok {
		t.Fatalf("result = %#v, want the gift handed over", res)
	}
	for _, id := range []sim.ActorID{"alice", "jeff"} {
		if got := readWarrants(t, w, id); len(got) != 0 {
			t.Errorf("%s has warrants %+v, want none", id, got)
		}
	}
}
