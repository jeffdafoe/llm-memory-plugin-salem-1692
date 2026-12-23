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

// Several goods on one offer go to the one the payer names too. A lot is taken whole,
// on the seller's terms: the payer's own word on eat here or take away is not read
// (LLM-101), so false still settles here.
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

// A refused treat moves no coins and no goods: the one named has left the
// conversation, or the sale is of something done for its buyer only.
func TestTreat_RefusedMovesNothing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		lines  []sim.QuoteLine
		before func(world *sim.World)
		want   string
	}{
		{"he has left", oneWater, func(world *sim.World) {
			delete(world.Huddles["h1"].Members, "jefferey")
			world.Actors["jefferey"].CurrentHuddleID = ""
			sim.RebuildIndicesForTest(world)
		}, "Jefferey"},
		{"a room is for its buyer", []sim.QuoteLine{{ItemKind: "nights_stay", Qty: 1}}, func(world *sim.World) {
			world.ItemKinds["nights_stay"] = &sim.ItemKindDef{Name: "nights_stay", DisplayLabel: "Night's stay",
				Category: sim.ItemCategoryMaterial, Capabilities: []string{"service", "lodging"}}
			// John keeps an inn with a room, so the refusal is for the other person.
			world.Actors["john"].WorkStructureID = "tavern"
			world.Structures["tavern"] = &sim.Structure{ID: "tavern", DisplayName: "Tavern",
				Rooms: []*sim.Room{{ID: 1, StructureID: "tavern", Kind: sim.RoomKindPrivate}}}
		}, "can't be booked for someone else"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := time.Now().UTC()
			w, stop := tavernTreat(t, at, tc.lines)
			defer stop()
			if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { tc.before(world); return nil, nil }}); err != nil {
				t.Fatal(err)
			}
			_, err := w.Send(sim.PayWithItem("whitcombe", "", "", 0, 1, true, []string{"Jefferey"}, nil, 12, 0, "", at))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want a refusal that says %q", err, tc.want)
			}
			t.Logf("refused: %v", err)
			if got, want := readTreated(t, w, "whitcombe"), (treated{coins: 5, thirst: 19}); got != want {
				t.Errorf("payer = %+v, want %+v", got, want)
			}
			if got, want := readTreated(t, w, "john"), (treated{water: 20, bread: 5}); got != want {
				t.Errorf("seller = %+v, want %+v", got, want)
			}
		})
	}
}

// Goods bought for another that are still to be made are handed to nobody, and the
// event says so.
func TestTreat_StillToBeMade(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
	defer stop()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["jefferey"] = &sim.Actor{ID: "jefferey", DisplayName: "Jefferey", Kind: sim.KindPC, State: sim.StateIdle,
			CurrentHuddleID: "h1", Inventory: map[sim.ItemKind]int{}, RecentActions: sim.NewRingBuffer[sim.Action](4)}
		world.Huddles["h1"].Members["jefferey"] = struct{}{}
		sim.RebuildIndicesForTest(world)
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	events := capturePayWithItemEvents(t, w)
	at := time.Now().UTC()
	seedLedgerEntry(t, w, sim.PayLedgerEntry{
		ID: 1, BuyerID: "alice", SellerID: "smith", ConsumerIDs: []sim.ActorID{"jefferey"},
		ItemKind: "nail", Qty: 1, Amount: 6, State: sim.PayLedgerStatePending,
		CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute), SceneID: "sc1", HuddleID: "h1",
	})
	if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	if got := readHoldings(t, w, "jefferey").inv["nail"]; got != 0 {
		t.Errorf("he has %d nails, want none yet", got)
	}
	if len(events.Resolved) != 1 || !events.Resolved[0].StillToCome {
		t.Errorf("resolved = %+v, want one that is still to come", events.Resolved)
	}
}
