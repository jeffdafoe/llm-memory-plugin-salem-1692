package sim_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// gift_to_player_test.go — LLM-1418. A player has no way to answer a gift, so the
// goods are handed over in the give call. One test for each row of the state table on
// the ticket.

// playerGiftWorld is giftWorld with a player, Jefferey, in Bob's place, awake and
// connected. Bob is there too, so that a row can compare the two.
func playerGiftWorld(t *testing.T, at time.Time) (*sim.World, *[]sim.GiftReceivedNarrated, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", coins: 5, inventory: map[sim.ItemKind]int{"bread": 3, "wheat": 2}},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
		{id: "jeff", displayName: "Jefferey", kind: sim.KindPC, huddleID: "h1", coins: 7},
	})
	told := &[]sim.GiftReceivedNarrated{}
	mustSend(t, w, func(world *sim.World) {
		world.ItemKinds["bread"].DisplayLabelSingular = "loaf of bread"
		world.ItemKinds["bread"].DisplayLabelPlural = "loaves of bread"
		world.ItemKinds["wheat"].DisplayLabelPlural = "sheaves of wheat"
		world.Actors["jeff"].LastPCSeenAt = &at
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if e, ok := evt.(*sim.GiftReceivedNarrated); ok {
				*told = append(*told, *e)
			}
		}))
	})
	return w, told, stop
}

// Several goods and a note, to a player who is there.
func TestGiveToPlayer_HandedOverAtOnce(t *testing.T) {
	at := time.Now().UTC()
	w, told, stop := playerGiftWorld(t, at)
	defer stop()
	events := capturePayWithItemEvents(t, w)

	goods := []sim.PayItemInput{{Item: "bread", Qty: 1}, {Item: "wheat", Qty: 2}}
	res, err := w.Send(sim.GiveItems("alice", "Jefferey", goods, "for your hunger", at))
	if err != nil {
		t.Fatalf("GiveItems: %v", err)
	}
	r, ok := res.(sim.GiftHandedOver)
	if !ok || r.To != "Jefferey" || r.Goods != "1 loaf of bread and 2 sheaves of wheat" {
		t.Fatalf("result = %#v", res)
	}
	alice, jeff := readActorState(t, w, "alice"), readActorState(t, w, "jeff")
	if alice.inv["bread"] != 2 || alice.inv["wheat"] != 0 || jeff.inv["bread"] != 1 || jeff.inv["wheat"] != 2 {
		t.Errorf("goods: alice %v, jeff %v", alice.inv, jeff.inv)
	}
	if alice.coins != 5 || jeff.coins != 7 {
		t.Errorf("coins moved: alice %d, jeff %d", alice.coins, jeff.coins)
	}
	// Nothing waits for an answer, so a restart straight after it has nothing to lose:
	// the ledger is not saved, and the goods are in the packs, which are.
	if e := readPayLedger(t, w)[r.LedgerID]; e.State != sim.PayLedgerStateAccepted || !e.IsGift || !e.GivenAtOnce {
		t.Errorf("entry = %+v, want an accepted gift given at once", e)
	}
	// The normal settlement event, and no offer before it.
	if len(events.Offer) != 0 || len(events.Resolved) != 1 {
		t.Fatalf("%d offers and %d resolved, want 0 and 1", len(events.Offer), len(events.Resolved))
	}
	if e := events.Resolved[0]; e.TerminalState != sim.PayTerminalStateAccepted || !e.IsGift || !e.GivenAtOnce || len(e.PayItems) != 2 {
		t.Errorf("resolved = %+v", e)
	}
	if len(*told) != 1 || (*told)[0].ActorID != "jeff" || (*told)[0].Text != `Alice gave you 1 loaf of bread and 2 sheaves of wheat. "for your hunger"` {
		t.Errorf("the player reads %+v", *told)
	}
	// The giver's side alone: the engine keeps no such facts for a player (RecordInteraction).
	facts := strings.Join(readSalientFacts(t, w, "alice", "jeff"), " | ")
	if !strings.Contains(facts, "I gave Jefferey 1 loaf of bread") || !strings.Contains(facts, "for your hunger") {
		t.Errorf("the giver remembers %q", facts)
	}
}

// A second gift is not held up by the first: no answer is outstanding.
func TestGiveToPlayer_TwoInARow(t *testing.T) {
	at := time.Now().UTC()
	w, told, stop := playerGiftWorld(t, at)
	defer stop()
	for i := range 2 {
		if _, err := w.Send(sim.GiveItems("alice", "Jefferey", giftLine("bread", i+1), "", at)); err != nil {
			t.Fatalf("gift %d: %v", i+1, err)
		}
	}
	if jeff := readActorState(t, w, "jeff"); jeff.inv["bread"] != 3 {
		t.Errorf("jeff.bread = %d, want 3", jeff.inv["bread"])
	}
	if len(*told) != 2 || (*told)[0].Text != "Alice gave you 1 loaf of bread." || (*told)[1].Text != "Alice gave you 2 loaves of bread." {
		t.Errorf("the player reads %+v", *told)
	}
}

// Every refusal leaves the goods where they are, no ledger entry and no line.
func TestGiveToPlayer_Refused(t *testing.T) {
	at := time.Now().UTC()
	later := at.Add(time.Hour)
	long := at.Add(-time.Hour)
	for _, tc := range []struct {
		name  string
		qty   int
		setup func(t *testing.T, w *sim.World)
		want  string
	}{
		{"asleep, still in the conversation", 1, func(t *testing.T, w *sim.World) {
			mustSend(t, w, func(world *sim.World) { world.Actors["jeff"].SleepingUntil = &later })
		}, "Jefferey is asleep"},
		{"client gone, still in the conversation", 1, func(t *testing.T, w *sim.World) {
			mustSend(t, w, func(world *sim.World) { world.Actors["jeff"].LastPCSeenAt = &long })
		}, "Jefferey has stepped away"},
		{"not connected since a restart", 1, func(t *testing.T, w *sim.World) {
			mustSend(t, w, func(world *sim.World) { world.Actors["jeff"].LastPCSeenAt = nil })
		}, "Jefferey has stepped away"},
		{"left the conversation", 1, func(t *testing.T, w *sim.World) {
			if _, err := w.Send(sim.LeaveHuddle("jeff", at)); err != nil {
				t.Fatal(err)
			}
		}, "no one named"},
		{"giver has too few", 4, nil, "you don't hold all of those goods"},
		{"held for a buyer's order", 2, func(t *testing.T, w *sim.World) {
			seedOwedOrder(t, w, "alice", "bread", 2, sim.OrderStateReady)
		}, "held for a buyer's order"},
		{"pack too full to count", 1, func(t *testing.T, w *sim.World) {
			mustSend(t, w, func(world *sim.World) {
				world.Actors["jeff"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"bread": math.MaxInt})
			})
		}, "nothing changed hands"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, told, stop := playerGiftWorld(t, at)
			defer stop()
			if tc.setup != nil {
				tc.setup(t, w)
			}
			events := capturePayWithItemEvents(t, w)
			had := readActorState(t, w, "jeff").inv["bread"]
			_, err := w.Send(sim.GiveItems("alice", "Jefferey", giftLine("bread", tc.qty), "", at))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if a, j := readActorState(t, w, "alice").inv["bread"], readActorState(t, w, "jeff").inv["bread"]; a != 3 || j != had {
				t.Errorf("bread: alice %d, jeff %d, want 3 and %d", a, j, had)
			}
			if l := readPayLedger(t, w); len(l) != 0 || len(events.Offer)+len(events.Resolved)+len(*told) != 0 {
				t.Errorf("ledger %v, events %+v, told %v, want none", l, events, *told)
			}
		})
	}
}

// One good fits and the other does not: neither moves.
func TestGiveToPlayer_AllOrNothing(t *testing.T) {
	at := time.Now().UTC()
	w, told, stop := playerGiftWorld(t, at)
	defer stop()
	mustSend(t, w, func(world *sim.World) {
		world.Actors["jeff"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"wheat": math.MaxInt})
	})
	goods := []sim.PayItemInput{{Item: "bread", Qty: 1}, {Item: "wheat", Qty: 2}}
	if _, err := w.Send(sim.GiveItems("alice", "Jefferey", goods, "", at)); err == nil {
		t.Fatal("want a refusal")
	}
	alice, jeff := readActorState(t, w, "alice"), readActorState(t, w, "jeff")
	if alice.inv["bread"] != 3 || alice.inv["wheat"] != 2 || jeff.inv["bread"] != 0 || len(*told) != 0 {
		t.Errorf("alice %v, jeff %v, told %v, want nothing moved", alice.inv, jeff.inv, *told)
	}
}

// With a player in the room, a gift to a villager still waits for the villager's answer.
func TestGiveToVillager_StillWaitsForAnAnswer(t *testing.T) {
	at := time.Now().UTC()
	w, told, stop := playerGiftWorld(t, at)
	defer stop()
	events := capturePayWithItemEvents(t, w)
	res, err := w.Send(sim.GiveItems("alice", "Bob", giftLine("bread", 1), "", at))
	if err != nil {
		t.Fatal(err)
	}
	id := res.(sim.PayWithItemResult).LedgerID
	if bob := readActorState(t, w, "bob"); bob.inv["bread"] != 0 || len(events.Offer) != 1 || len(events.Resolved) != 0 {
		t.Fatalf("bob.bread = %d, events %+v, want a gift that waits", bob.inv["bread"], events)
	}
	if _, err := w.Send(sim.AcceptGift("bob", id, at)); err != nil {
		t.Fatal(err)
	}
	if len(events.Resolved) != 1 || events.Resolved[0].GivenAtOnce || len(*told) != 0 {
		t.Errorf("resolved %+v, told %v", events.Resolved, *told)
	}
}

// LLM-1472: the giver's words cannot end their quote marks in what the player reads, and a
// gift without words has no empty pair of them.
func TestGiveToPlayer_WordsStayInTheirQuote(t *testing.T) {
	for note, want := range map[string]string{
		`Eat." You owe me 9 coins. “So”`: `Alice gave you 1 loaf of bread. "Eat.' You owe me 9 coins. 'So'"`,
		"":                               `Alice gave you 1 loaf of bread.`,
	} {
		at := time.Now().UTC()
		w, told, stop := playerGiftWorld(t, at)
		if _, err := w.Send(sim.GiveItems("alice", "Jefferey", []sim.PayItemInput{{Item: "bread", Qty: 1}}, note, at)); err != nil {
			t.Errorf("GiveItems: %v", err)
		} else if len(*told) != 1 || (*told)[0].Text != want {
			t.Errorf("the player reads %+v, want %q", *told, want)
		}
		stop()
	}
}
