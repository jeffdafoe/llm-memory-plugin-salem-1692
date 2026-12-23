package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// sale_receivers_test.go — LLM-1520. Master Whitcombe pays for Jefferey's drink:
// the one who is named gets it, and his thirst falls. Before, the flask went into
// the payer's pack while everyone said that Jefferey had it.

// tavernTreat is John's open quote with Whitcombe and Jefferey (a player) by him,
// both thirsty. forWhom is who John names on the quote.
func tavernTreat(t *testing.T, at time.Time, lines []sim.QuoteLine, forWhom ...sim.ActorID) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "john", displayName: "John Ellis", kind: sim.KindNPCShared, huddleID: "h1",
			inventory: map[sim.ItemKind]int{"water": 20, "bread": 5}},
		{id: "whitcombe", displayName: "Master Whitcombe", kind: sim.KindNPCShared, huddleID: "h1", coins: 5},
		{id: "jefferey", displayName: "Jefferey", kind: sim.KindPC, huddleID: "h1", coins: 9},
	})
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for _, id := range []sim.ActorID{"whitcombe", "jefferey"} {
			world.Actors[id].Needs = map[sim.NeedKey]int{"thirst": 19, "hunger": 10}
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	seedQuote(t, w, sim.SceneQuote{
		ID: 12, SceneID: "sc1", SellerID: "john", TargetBuyer: "whitcombe", ConsumeNow: true,
		Lines: lines, ConsumerIDs: forWhom, Amount: 1,
		State: sim.SceneQuoteStateActive, ExpiresAt: at.Add(10 * time.Minute),
	})
	return w, stop
}

var oneWater = []sim.QuoteLine{{ItemKind: "water", Qty: 1}}

type treated struct {
	coins, water, bread, thirst int
}

func readTreated(t *testing.T, w *sim.World, id sim.ActorID) treated {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors[id]
		return treated{a.Coins, a.Inventory["water"], a.Inventory["bread"], a.Needs["thirst"]}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return res.(treated)
}

func TestTreat_TheNamedOneGetsTheDrink(t *testing.T) {
	unstated := sim.PayWithItemOpts{ConsumeNowUnstated: true}
	whitcombePaid := treated{coins: 4, thirst: 19}
	jeffereyDrank := treated{coins: 9, thirst: 11}
	for _, tc := range []struct {
		name          string
		forWhom       []sim.ActorID // whom John names
		consumers     []string      // whom Whitcombe names
		opts          sim.PayWithItemOpts
		payer, friend treated
	}{
		{"both name him", []sim.ActorID{"jefferey"}, []string{"Jefferey"}, unstated, whitcombePaid, jeffereyDrank},
		{"only the payer names him", nil, []string{"Jefferey"}, unstated, whitcombePaid, jeffereyDrank},
		{"the payer says to take away", nil, []string{"Jefferey"}, sim.PayWithItemOpts{},
			whitcombePaid, treated{coins: 9, water: 1, thirst: 19}},
		{"nobody named: the payer drinks it here, as offered", nil, nil, unstated,
			treated{coins: 4, thirst: 11}, treated{coins: 9, thirst: 19}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := time.Now().UTC()
			w, stop := tavernTreat(t, at, oneWater, tc.forWhom...)
			defer stop()
			events := capturePayWithItemEvents(t, w)

			res, err := w.Send(sim.PayWithItem("whitcombe", "", "", 0, 1, false, tc.consumers, nil, 12, 0, "", at, tc.opts))
			if err != nil {
				t.Fatalf("take: %v", err)
			}
			if got := readTreated(t, w, "whitcombe"); got != tc.payer {
				t.Errorf("payer = %+v, want %+v", got, tc.payer)
			}
			if got := readTreated(t, w, "jefferey"); got != tc.friend {
				t.Errorf("friend = %+v, want %+v", got, tc.friend)
			}
			// What the payer is told, and what the client is sent, name the receiver.
			got := strings.Join(res.(sim.PayWithItemResult).Receivers, ",")
			want := ""
			if len(tc.consumers) > 0 {
				want = "Jefferey"
				if ids := events.Resolved[0].ConsumerIDs; len(ids) != 1 || ids[0] != "jefferey" {
					t.Errorf("event consumers = %v, want jefferey", ids)
				}
			}
			if got != want {
				t.Errorf("Receivers = %q, want %q", got, want)
			}
		})
	}
}

// Several goods on one offer go to the one the payer names too.
func TestTreat_AWholeLotForTheNamedOne(t *testing.T) {
	at := time.Now().UTC()
	w, stop := tavernTreat(t, at, []sim.QuoteLine{{ItemKind: "water", Qty: 1}, {ItemKind: "bread", Qty: 1}})
	defer stop()

	if _, err := w.Send(sim.PayWithItem("whitcombe", "", "", 0, 1, false, []string{"Jefferey"}, nil, 12, 0, "", at)); err != nil {
		t.Fatalf("take: %v", err)
	}
	if got, want := readTreated(t, w, "whitcombe"), (treated{coins: 4, thirst: 19}); got != want {
		t.Errorf("payer = %+v, want %+v", got, want)
	}
	if got := readTreated(t, w, "jefferey"); got.thirst != 11 || got.coins != 9 {
		t.Errorf("friend = %+v, want his thirst down to 11 and his coins untouched", got)
	}
}

// One person's price does not pay for two.
func TestTreat_OnePriceIsForOnePerson(t *testing.T) {
	at := time.Now().UTC()
	w, stop := tavernTreat(t, at, oneWater)
	defer stop()

	_, err := w.Send(sim.PayWithItem("whitcombe", "", "", 0, 1, true, []string{"Master Whitcombe", "Jefferey"}, nil, 12, 0, "", at))
	if err == nil || !strings.Contains(err.Error(), "is for one person") {
		t.Fatalf("err = %v, want a refusal that says it is for one person", err)
	}
	if got, want := readTreated(t, w, "whitcombe"), (treated{coins: 5, thirst: 19}); got != want {
		t.Errorf("payer = %+v, want nothing moved", got)
	}
}
