package cascade

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1331. What a villager reads of their own trades before the court comes out of the
// rows that these handlers write. The events go through the handlers, the payloads through
// JSON as they do in the database, and the lines must come out right: a key that is
// renamed on one side only fails here.
func TestCourtDealingsReadWhatTheHandlersWrite(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
		world.Settings.Location = time.UTC // the hours below are UTC
	})

	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	next := func() time.Time { at = at.Add(time.Minute); return at }
	accepted := sim.PayTerminalStateAccepted
	invokeOnWorld(t, w, func(world *sim.World) {
		// A sale, handed over at once.
		now := next()
		handleOrderDeliveredActionLog(world, &sim.OrderDelivered{OrderID: 1, BuyerID: "hannah", SellerID: "bob", Item: "flour", Qty: 5, At: now})
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 1, BuyerID: "hannah", SellerID: "bob", ItemKind: "flour", QtyPerConsumer: 5,
			Amount: 52, Charged: 52, TerminalState: accepted, At: now})
		// A meal, for goods.
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 2, BuyerID: "hannah", SellerID: "bob", ItemKind: "stew", QtyPerConsumer: 1,
			ConsumeNow: true, PayItems: []sim.ItemKindQty{{Kind: "skillet", Qty: 1}}, TerminalState: accepted, At: next()})
		// Several goods in one sale.
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 3, BuyerID: "hannah", SellerID: "bob",
			Lines: []sim.QuoteLine{{ItemKind: "ale", Qty: 1}, {ItemKind: "bread", Qty: 2}}, Amount: 6, Charged: 6, TerminalState: accepted, At: next()})
		// A deposit on an order.
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 4, BuyerID: "hannah", SellerID: "bob", ItemKind: "shovel", QtyPerConsumer: 4,
			Amount: 20, Charged: 5, TerminalState: accepted, At: next()})
		handleOrderDeliveredActionLog(world, &sim.OrderDelivered{OrderID: 4, BuyerID: "hannah", SellerID: "bob", Item: "shovel", Qty: 4, At: next()})
		// A gift: its giver is the "buyer" of nothing.
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 5, BuyerID: "hannah", SellerID: "bob", IsGift: true,
			PayItems: []sim.ItemKindQty{{Kind: "milk", Qty: 1}}, TerminalState: accepted, At: next()})
		// An offer that came to nothing.
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 6, BuyerID: "hannah", SellerID: "bob", ItemKind: "axe", QtyPerConsumer: 1,
			Amount: 9, TerminalState: sim.PayTerminalStateDeclined, At: next()})
		// Coins by hand.
		handlePaidActionLog(world, &sim.Paid{BuyerID: "hannah", SellerID: "bob", Amount: 3, ForText: "the old debt", At: next()})
		// A job done, and one that goes on.
		handleHiredActionLog(world, &sim.LaborOfferAccepted{LaborID: 1, WorkerID: "hannah", EmployerID: "bob", Reward: 6, At: next()})
		handleLaborResolvedActionLog(world, &sim.LaborResolved{LaborID: 1, WorkerID: "hannah", EmployerID: "bob", Reward: 6,
			TerminalState: sim.LaborTerminalStateCompleted, At: next()})
		// A job done, and Bob has not the coins for it.
		handleHiredActionLog(world, &sim.LaborOfferAccepted{LaborID: 3, WorkerID: "hannah", EmployerID: "bob", Reward: 9000, At: next()})
		handleLaborUnpaidActionLog(world, &sim.LaborResolved{LaborID: 3, WorkerID: "hannah", EmployerID: "bob", InitiatedBy: "hannah", Reward: 9000,
			TerminalState: sim.LaborTerminalStateFailedUnavailable, WorkPerformed: true, At: next()})
		handleHiredActionLog(world, &sim.LaborOfferAccepted{LaborID: 2, WorkerID: "hannah", EmployerID: "bob", Reward: 2,
			StartsAt: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC), At: next()}) // for the next morning
		// Work for goods, begun and done.
		handleHiredActionLog(world, &sim.LaborOfferAccepted{LaborID: 4, WorkerID: "hannah", EmployerID: "bob", RewardItems: []sim.ItemKindQty{{Kind: "milk", Qty: 1}}, At: next()})
		handleHiredActionLog(world, &sim.LaborOfferAccepted{LaborID: 5, WorkerID: "hannah", EmployerID: "bob", RewardItems: []sim.ItemKindQty{{Kind: "ale", Qty: 2}}, At: next()})
		handleLaborResolvedActionLog(world, &sim.LaborResolved{LaborID: 5, WorkerID: "hannah", EmployerID: "bob", RewardItems: []sim.ItemKindQty{{Kind: "ale", Qty: 2}},
			TerminalState: sim.LaborTerminalStateCompleted, At: next()})
	})

	rows := rowsAsRead(t, rec, sim.CourtDealingKinds)
	matter := &sim.CourtCase{FiledByID: "bob", FiledByName: "Bob", Parties: []sim.CourtParty{{ActorID: "bob", Name: "Bob"}}}
	got := sim.CourtDealingsFrom(matter, rows, map[sim.ActorID]string{"hannah": "Hannah", "bob": "Bob"}, nil, time.UTC, at)["hannah"]
	want := []string{
		"Today (Tuesday), 9:01 in the morning: You paid Bob 52 coins for 5 flour.",
		"Today (Tuesday), 9:02 in the morning: You gave Bob 1 skillet for 1 stew.",
		"Today (Tuesday), 9:03 in the morning: You paid Bob 6 coins for 1 ale and 2 bread.",
		"Today (Tuesday), 9:04 in the morning: You paid Bob 5 of the 20 coins agreed for 4 shovel, ahead of time.",
		"Today (Tuesday), 9:05 in the morning: Bob filled your order of 4 shovel.",
		"Today (Tuesday), 9:06 in the morning: You gave Bob 1 milk as a gift.",
		`Today (Tuesday), 9:08 in the morning: You paid Bob 3 coins, and said it was for "the old debt".`,
		"Today (Tuesday), 9:10 in the morning: You finished your work for Bob, and Bob paid you 6 coins.",
		"Today (Tuesday), 9:12 in the morning: You finished the work for Bob, but Bob could not pay the 9000 coins agreed for it.",
		"Today (Tuesday), 9:13 in the morning: Bob hired you to work, for 2 coins, to begin the next day at 9 in the morning.",
		"Today (Tuesday), 9:14 in the morning: Bob hired you to work, for 1 milk.",
		"Today (Tuesday), 9:16 in the morning: You finished your work for Bob, and Bob paid you 2 ale.",
	}
	if len(got) != 1 || !slices.Equal(got[0].Lines, want) {
		t.Errorf("Hannah reads %v\nwant %v", got, want)
	}
}

// rowsAsRead is what the sink was given, of these kinds, as it comes out of the database.
func rowsAsRead(t *testing.T, rec *recordingActionLogSink, kinds []sim.ActionType) (rows []sim.CourtRecordRow) {
	t.Helper()
	for _, r := range rec.snapshot() {
		if !slices.Contains(kinds, r.ActionType) {
			continue
		}
		raw, err := json.Marshal(r.Payload)
		if err != nil {
			t.Fatal(err)
		}
		row := sim.CourtRecordRow{At: r.OccurredAt, ActorID: r.ActorID, Kind: r.ActionType}
		if err := json.Unmarshal(raw, &row.Payload); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

// LLM-1601. The same for a villager who is asked about somebody: both sides of a trade read
// it from their own rows, and a traveler is found by either.
func TestOwnTradesReadWhatTheHandlersWrite(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	larkin, ok := sim.VisitorPersonaByName("Asa Larkin")
	if !ok {
		t.Fatal("Asa Larkin is not a visitor persona")
	}
	rec := &recordingActionLogSink{}
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	next := func() time.Time { at = at.Add(time.Minute); return at }
	accepted := sim.PayTerminalStateAccepted
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
		world.Actors[larkin.ID] = &sim.Actor{ID: larkin.ID, DisplayName: "Asa Larkin the salt-peddler", VisitorState: &sim.VisitorState{}}
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 1, BuyerID: "hannah", SellerID: "bob", ItemKind: "flour", QtyPerConsumer: 5,
			Amount: 52, Charged: 52, TerminalState: accepted, At: next()})
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 2, BuyerID: "hannah", SellerID: larkin.ID, ItemKind: "salt", QtyPerConsumer: 2,
			Amount: 10, Charged: 10, TerminalState: accepted, At: next()})
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 3, BuyerID: larkin.ID, SellerID: "hannah", ItemKind: "stew", QtyPerConsumer: 1,
			ConsumeNow: true, Amount: 5, Charged: 5, TerminalState: accepted, At: next()})
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 4, BuyerID: "bob", SellerID: "hannah", IsGift: true,
			PayItems: []sim.ItemKindQty{{Kind: "milk", Qty: 1}}, TerminalState: accepted, At: next()})
		handlePaidActionLog(world, &sim.Paid{BuyerID: "hannah", SellerID: "bob", Amount: 3, ForText: "ten sacks of salt", At: next()}) // no trade
	})
	peddler := sim.TradePartner{ID: larkin.ID, Name: larkin.Name, Traveler: true}
	for _, c := range []struct {
		who  sim.ActorID
		with sim.TradePartner
		want []string
	}{
		{"hannah", sim.TradePartner{ID: "bob", Name: "Bob"}, []string{"9:01 in the morning: You paid Bob 52 coins for 5 flour.", "9:04 in the morning: Bob gave you 1 milk as a gift."}},
		{"bob", sim.TradePartner{ID: "hannah", Name: "Hannah"}, []string{"9:01 in the morning: Hannah bought 5 flour from you for 52 coins.", "9:04 in the morning: You gave Hannah 1 milk as a gift."}},
		{"hannah", peddler, []string{"9:02 in the morning: You paid Asa Larkin the salt-peddler 10 coins for 2 salt.", "9:03 in the morning: Asa Larkin the salt-peddler bought 1 stew from you for 5 coins."}},
		{"bob", peddler, nil},
	} {
		var own []sim.CourtRecordRow // the database gives a villager only their own rows
		for _, r := range rowsAsRead(t, rec, sim.OwnTradeKinds) {
			if r.ActorID == c.who {
				own = append(own, r)
			}
		}
		var got []string
		for _, d := range sim.OwnTradesFrom(own, []sim.TradePartner{c.with}, nil, time.UTC, at) {
			for _, line := range d.Lines {
				got = append(got, strings.TrimPrefix(line, "Today (Tuesday), "))
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s about %s reads %q\nwant %q", c.who, c.with.Name, got, c.want)
		}
	}
}
