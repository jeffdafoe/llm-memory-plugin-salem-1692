package handlers_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The giver's warrant says that it is about a gift and names the goods, however the
// gift ends (LLM-1412). Each row ends one through the real command.
func TestSubscriber_GiftResolved_WarrantCarriesTheGift(t *testing.T) {
	now := time.Now().UTC()
	send := func(t *testing.T, w *sim.World, c sim.Command) {
		t.Helper()
		if _, err := w.Send(c); err != nil {
			t.Fatal(err)
		}
	}
	change := func(f func(*sim.World)) sim.Command {
		return sim.Command{Fn: func(w *sim.World) (any, error) { f(w); return nil, nil }}
	}
	for _, tc := range []struct {
		name  string // what sets the row apart from another with the same state
		state sim.PayTerminalState
		end   func(t *testing.T, w *sim.World, id sim.LedgerID)
		// told is false for the end the giver drives: its tool call told it already.
		told bool
	}{
		{"giver in debt", sim.PayTerminalStateAccepted, func(t *testing.T, w *sim.World, id sim.LedgerID) {
			// A gift asks for no coin, so an empty purse cannot stop it.
			send(t, w, change(func(w *sim.World) { w.Actors["alice"].Coins = -5 }))
			send(t, w, sim.AcceptGift("bob", id, now))
		}, true},
		{"", sim.PayTerminalStateDeclined, func(t *testing.T, w *sim.World, id sim.LedgerID) {
			send(t, w, sim.DeclineGift("bob", id, "", now))
		}, true},
		{"by the sweep", sim.PayTerminalStateExpired, func(t *testing.T, w *sim.World, _ sim.LedgerID) {
			send(t, w, sim.EvaluatePayLedgerSweep(now.Add(time.Hour)))
		}, true},
		{"taken too late", sim.PayTerminalStateExpired, func(t *testing.T, w *sim.World, id sim.LedgerID) {
			send(t, w, sim.AcceptGift("bob", id, now.Add(time.Hour)))
		}, true},
		{"", sim.PayTerminalStateFailedInsufficientGoods, func(t *testing.T, w *sim.World, id sim.LedgerID) {
			send(t, w, change(func(w *sim.World) { w.Actors["alice"].Inventory["bread"] = 0 }))
			send(t, w, sim.AcceptGift("bob", id, now))
		}, true},
		{"", sim.PayTerminalStateFailedUnavailable, func(t *testing.T, w *sim.World, id sim.LedgerID) {
			send(t, w, change(func(w *sim.World) { w.Actors["alice"].CurrentHuddleID = "" }))
			send(t, w, sim.AcceptGift("bob", id, now))
		}, true},
		{"", sim.PayTerminalStateWithdrawnByBuyer, func(t *testing.T, w *sim.World, id sim.LedgerID) {
			send(t, w, sim.WithdrawPay("alice", id, "", now))
		}, false},
	} {
		t.Run(string(tc.state)+" "+tc.name, func(t *testing.T) {
			w, stop := buildReactorWorld(t, []reactorActor{
				{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"bread": 3}},
				{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
			})
			defer stop()
			res, err := w.Send(sim.GiveItems("alice", "Bob", []sim.PayItemInput{{Item: "bread", Qty: 2}}, "", now))
			if err != nil {
				t.Fatal(err)
			}
			id := res.(sim.PayWithItemResult).LedgerID
			tc.end(t, w, id)

			var state sim.PayLedgerState
			send(t, w, change(func(w *sim.World) { state = w.PayLedger[id].State }))
			if state != sim.PayLedgerState(tc.state) {
				t.Fatalf("the gift ended %q, want %q", state, tc.state)
			}
			meta, ok := firstByKind(readWarrants(t, w, "alice"), sim.WarrantKindPayResolved)
			if ok != tc.told {
				t.Fatalf("giver has a warrant = %v, want %v", ok, tc.told)
			}
			if !ok {
				return
			}
			r := meta.Reason.(sim.PayResolvedWarrantReason)
			if !r.IsGift || r.TerminalState != tc.state || !reflect.DeepEqual(r.PayItems, []sim.ItemKindQty{{Kind: "bread", Qty: 2}}) {
				t.Errorf("warrant = %+v, want the gift of 2 bread, %s", r, tc.state)
			}
		})
	}
}
