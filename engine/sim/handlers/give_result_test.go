package handlers

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// give_result_test.go — LLM-1418. Whole turns of a villager, Bob, who gives to a
// player, through the real tool on a running world. He holds 2 loaves of bread.

// giveToPlayerWorld makes Alice, who is in the inn with Bob, a connected player.
func giveToPlayerWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	w, stop := buildFailedAcceptWorld(t)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		now := time.Now().UTC()
		alice := world.Actors["alice"]
		alice.Kind, alice.LastPCSeenAt = sim.KindPC, &now
		world.Actors["bob"].LLMAgent = "test-bob"
		return sim.EnsureColocatedHuddle("bob", now).Fn(world)
	}}); err != nil {
		stop()
		t.Fatal(err)
	}
	return w, stop
}

func breadOf(t *testing.T, w *sim.World, id sim.ActorID) int {
	t.Helper()
	v, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { return world.Actors[id].Goods.Count("bread"), nil }})
	if err != nil {
		t.Fatal(err)
	}
	return v.(int)
}

// The gift is done in the call. The same goods again in one turn are stopped, whatever
// the note says, and other goods are not.
func TestGiveToPlayer_ToldInTheResultAndNotRepeated(t *testing.T) {
	w, stop := giveToPlayerWorld(t)
	defer stop()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["bob"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"bread": 9, "stew": 9})
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	client, _ := giftTurn(t, w, "bob",
		newToolCall("g1", 0, "give", `{"with":"Alice","give":[{"item":"bread","qty":1}]}`),
		newToolCall("g2", 0, "give", `{"with":"alice","give":[{"item":"Bread","qty":1}],"for":"a kindness"}`),
		newToolCall("g3", 0, "give", `{"with":"Alice","give":[{"item":"bread","qty":2},{"item":"stew","qty":1}]}`),
		newToolCall("g4", 0, "give", `{"with":"Alice","give":[{"item":"stew","qty":1},{"item":"bread","qty":2}]}`),
	)
	for id, want := range map[string]string{
		"g1": "[ok] You gave Alice 1 loaf of bread as a gift. The goods are in their pack now — there is no answer to wait for.",
		"g2": "[error] you gave Alice 1 loaf of bread already this turn, and the goods are in their pack — do something different or call done().",
		"g3": "[ok] You gave Alice 2 loaves of bread and 1 bowl of stew as a gift. The goods are in their pack now — there is no answer to wait for.",
		"g4": "[error] you gave Alice 1 bowl of stew and 2 loaves of bread already this turn, and the goods are in their pack — do something different or call done().",
	} {
		if got := giftCallResult(client, id); got != want {
			t.Errorf("%s:\n got %q\nwant %q", id, got, want)
		}
	}
	if a := breadOf(t, w, "alice"); a != 3 {
		t.Errorf("alice.bread = %d, want 3", a)
	}
	// The next turn may give the same again.
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["bob"].TickAttemptID = "attempt-B"
		return sim.GiveItems("bob", "Alice", []sim.PayItemInput{{Item: "bread", Qty: 1}}, "", time.Now().UTC()).Fn(world)
	}}); err != nil {
		t.Errorf("the same gift on the next turn: %v", err)
	}
}

// A gift that was refused may be tried again in the same turn: here Bob gets the third
// loaf in between.
func TestGiveToPlayer_RefusedThenMade(t *testing.T) {
	w, stop := giveToPlayerWorld(t)
	defer stop()
	getLoaf := func(HandlerInput) (sim.Command, error) {
		return sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors["bob"].Goods.Add("bread", 1)
			return nil, nil
		}}, nil
	}
	const three = `{"with":"Alice","give":[{"item":"bread","qty":3}]}`
	client, _ := runGiftTurn(t, w, "bob", func(c *llm.FakeClient) llm.Client { return c }, getLoaf,
		newToolCall("g1", 0, "give", three),
		newToolCall("e1", 0, "eat", `{}`),
		newToolCall("g2", 0, "give", three),
	)
	if got := giftCallResult(client, "g1"); !strings.Contains(got, "you don't hold all of those goods") {
		t.Errorf("first give reads %q", got)
	}
	if got := giftCallResult(client, "g2"); !strings.HasPrefix(got, "[ok] You gave Alice 3 loaves of bread") {
		t.Errorf("second give reads %q", got)
	}
	if a := breadOf(t, w, "alice"); a != 3 {
		t.Errorf("alice.bread = %d, want 3", a)
	}
}

// A gift to a villager is not told as done, and a second one is refused as before, by the
// gift that still waits.
func TestGiveToVillager_ResultAndRepeatUnchanged(t *testing.T) {
	w, _, stop := giftWorldWithOffer(t) // Bob's 2 loaves are on offer to Alice, a villager
	defer stop()
	client, _ := giftTurn(t, w, "bob", newToolCall("g1", 0, "give", `{"with":"Alice","give":[{"item":"bread","qty":2}]}`))
	if got := giftCallResult(client, "g1"); !strings.Contains(got, "you already offered Alice a gift") {
		t.Errorf("the second offer reads %q", got)
	}
	call := &ValidatedCall{Name: "give", DecodedArgs: GiveArgs{With: "Alice"}}
	if got := commitResultContent(call, sim.PayWithItemResult{LedgerID: 8, State: sim.PayLedgerStatePending}); got != "[ok]" {
		t.Errorf("a new offer reads %q", got)
	}
}
