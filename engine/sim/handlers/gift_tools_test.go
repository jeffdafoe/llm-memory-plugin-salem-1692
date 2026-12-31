package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// gift_tools_test.go — LLM-1417. What a villager reads from the three tools that act
// on a gift (accept_gift, decline_gift, withdraw_pay), through the real handlers on a
// running world. Bob has offered Alice his 2 loaves of bread.

const giftTestAttempt = sim.TickAttemptID("attempt-A")

// giftWorldWithOffer starts the world and mints Bob's gift. Both villagers get a model
// name, so that the result of a call that ends the turn is persisted and can be read.
func giftWorldWithOffer(t *testing.T) (*sim.World, sim.LedgerID, context.CancelFunc) {
	t.Helper()
	w, stop := buildFailedAcceptWorld(t)
	now := time.Now().UTC()
	v, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for _, a := range world.Actors {
			a.LLMAgent = "test-" + string(a.ID)
		}
		if _, err := sim.EnsureColocatedHuddle("bob", now).Fn(world); err != nil {
			return nil, err
		}
		res, err := sim.GiveItems("bob", "Alice", []sim.PayItemInput{{Item: "bread", Qty: 2}}, "", now).Fn(world)
		if err != nil {
			return nil, err
		}
		return res.(sim.PayWithItemResult).LedgerID, nil
	}})
	if err != nil {
		stop()
		t.Fatalf("mint the gift: %v", err)
	}
	return w, v.(sim.LedgerID), stop
}

// giftTurn runs one turn of actor with the scripted calls, one call to a round.
func giftTurn(t *testing.T, w *sim.World, actor sim.ActorID, calls ...llm.RawToolCall) (*llm.FakeClient, sim.TickResult) {
	t.Helper()
	return runGiftTurn(t, w, actor, func(c *llm.FakeClient) llm.Client { return c }, nil, calls...)
}

// runGiftTurn is giftTurn with the model's client wrapped and, when eat is not nil, one
// more tool: a call that changes the pack and so has the prompt drawn again.
func runGiftTurn(t *testing.T, w *sim.World, actor sim.ActorID, wrap func(*llm.FakeClient) llm.Client, eat CommitFn, calls ...llm.RawToolCall) (*llm.FakeClient, sim.TickResult) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for _, a := range world.Actors {
			a.TickInFlight = false // the turn before this one is over
		}
		world.Actors[actor].TickInFlight = true
		world.Actors[actor].TickAttemptID = giftTestAttempt
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	r := gatingTestRegistry(t)
	if err := RegisterGiveFamily(r); err != nil {
		t.Fatal(err)
	}
	if err := RegisterMoveTo(r); err != nil {
		t.Fatal(err)
	}
	if eat != nil {
		if err := r.RegisterCommit("eat", json.RawMessage(`{"type":"object"}`), passthroughDecode, eat, false); err != nil {
			t.Fatal(err)
		}
	}
	var script []llm.ScriptedTurn
	for _, c := range append(calls, newToolCall("end", 0, "done", `{}`)) {
		script = append(script, llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{c}}})
	}
	client := llm.NewFakeClient(script...)
	h, err := NewHarness(HarnessConfig{Client: wrap(client), MindRoad: nearRoad{wrap(client)}, Registry: r})
	if err != nil {
		t.Fatal(err)
	}
	return client, h.RunTick(context.Background(), w, tickJob{actorID: actor, attemptID: giftTestAttempt, rootEventID: 1})
}

// giftCallResult is what the model reads for one call. A call that ends the turn has
// no later request to carry its result, so that one is read from the persisted batch.
func giftCallResult(client *llm.FakeClient, callID string) string {
	if got := toolResultFor(client, callID); got != "" {
		return got
	}
	for _, p := range client.PersistRequests() {
		for _, res := range p.Results {
			if res.ID == callID {
				return res.Content
			}
		}
	}
	return ""
}

func ledgerArgs(id sim.LedgerID) string {
	return fmt.Sprintf(`{"ledger_id": %d}`, id)
}

// Each tool in each state that a gift can be in when the call lands. The state is
// reached through the real command or sweep where there is one.
func TestGiftTools_WhatTheVillagerReads(t *testing.T) {
	const closed = "[error] the gift with offer id %d is no longer on offer — "
	run := func(f func(id sim.LedgerID, now time.Time) sim.Command) func(*sim.World, sim.LedgerID) error {
		return func(world *sim.World, id sim.LedgerID) error {
			_, err := f(id, time.Now().UTC()).Fn(world)
			return err
		}
	}
	takeGift := run(func(id sim.LedgerID, now time.Time) sim.Command { return sim.AcceptGift("alice", id, now) })
	loseGoods := func(world *sim.World, _ sim.LedgerID) error {
		world.Actors["bob"].Goods.Set("bread", 1)
		return nil
	}
	part := func(world *sim.World, _ sim.LedgerID) error {
		world.Actors["bob"].CurrentHuddleID = ""
		return nil
	}
	lapse := func(world *sim.World, id sim.LedgerID) error {
		world.PayLedger[id].ExpiresAt = time.Now().UTC().Add(-time.Second)
		return nil
	}
	then := func(first, second func(*sim.World, sim.LedgerID) error) func(*sim.World, sim.LedgerID) error {
		return func(world *sim.World, id sim.LedgerID) error {
			if err := first(world, id); err != nil {
				return err
			}
			return second(world, id)
		}
	}
	const (
		turnedDown = "[ok] You turned down the gift — nothing changed hands."
		withdrew   = "[ok] You withdrew your offer of a gift — nothing changed hands."
	)

	for _, tc := range []struct {
		state   string
		arrange func(*sim.World, sim.LedgerID) error
		before  sim.PayLedgerState // the state the call finds
		// What each tool says. An empty decline or withdraw means the same as accept:
		// a gift that has ended reads alike from all three.
		accept, decline, withdraw string
		afterAccept               sim.PayLedgerState
	}{
		{state: "standing", before: sim.PayLedgerStatePending,
			accept:  "[ok] You took the gift — the goods are in your pack.",
			decline: turnedDown, withdraw: withdrew, afterAccept: sim.PayLedgerStateAccepted},
		{state: "standing, past its time", arrange: lapse, before: sim.PayLedgerStatePending,
			accept:  "[ok] You were too late to take the gift, and the offer has lapsed — nothing changed hands.",
			decline: turnedDown, withdraw: withdrew, afterAccept: sim.PayLedgerStateExpired},
		{state: "standing, giver lost the goods", arrange: loseGoods, before: sim.PayLedgerStatePending,
			accept:  "[ok] You would have taken the gift, but the giver no longer had all of it to spare — nothing changed hands.",
			decline: turnedDown, withdraw: withdrew, afterAccept: sim.PayLedgerStateFailedInsufficientGoods},
		{state: "standing, conversation over", arrange: part, before: sim.PayLedgerStatePending,
			accept:  "[ok] You would have taken the gift, but the two of you were no longer in that conversation — nothing changed hands.",
			decline: turnedDown, withdraw: withdrew, afterAccept: sim.PayLedgerStateFailedUnavailable},
		{state: "taken", arrange: takeGift, before: sim.PayLedgerStateAccepted,
			accept: closed + "it was taken, and is already handed over."},
		{state: "turned down",
			arrange: run(func(id sim.LedgerID, now time.Time) sim.Command { return sim.DeclineGift("alice", id, "", now) }),
			before:  sim.PayLedgerStateDeclined,
			accept:  closed + "it was turned down, and nothing changed hands."},
		{state: "expired by the sweep",
			arrange: then(lapse, run(func(_ sim.LedgerID, now time.Time) sim.Command { return sim.EvaluatePayLedgerSweep(now) })),
			before:  sim.PayLedgerStateExpired,
			accept:  closed + "it was not taken in time, and nothing changed hands."},
		{state: "withdrawn",
			arrange: run(func(id sim.LedgerID, now time.Time) sim.Command { return sim.WithdrawPay("bob", id, "", now) }),
			before:  sim.PayLedgerStateWithdrawnByBuyer,
			accept:  closed + "the giver withdrew it, and nothing changed hands."},
		{state: "ended for want of the goods", arrange: then(loseGoods, takeGift), before: sim.PayLedgerStateFailedInsufficientGoods,
			accept: closed + "the giver no longer had all of it to spare, and nothing changed hands."},
		{state: "ended because they had parted", arrange: then(part, takeGift), before: sim.PayLedgerStateFailedUnavailable,
			accept: closed + "the two of you were no longer in that conversation, and nothing changed hands."},
	} {
		for _, call := range []struct {
			tool  string
			by    sim.ActorID
			want  string
			after sim.PayLedgerState
		}{
			{"accept_gift", "alice", tc.accept, tc.afterAccept},
			{"decline_gift", "alice", tc.decline, sim.PayLedgerStateDeclined},
			{"withdraw_pay", "bob", tc.withdraw, sim.PayLedgerStateWithdrawnByBuyer},
		} {
			t.Run(tc.state+"/"+call.tool, func(t *testing.T) {
				w, id, stop := giftWorldWithOffer(t)
				defer stop()
				if tc.arrange != nil {
					if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { return nil, tc.arrange(world, id) }}); err != nil {
						t.Fatal(err)
					}
				}
				if got := ledgerState(t, w, id); got != tc.before {
					t.Fatalf("the call finds the gift %q, want %q", got, tc.before)
				}
				want, after := call.want, call.after
				if tc.before != sim.PayLedgerStatePending {
					want, after = fmt.Sprintf(tc.accept, id), tc.before
				}

				held := breadHeld(t, w)
				client, _ := giftTurn(t, w, call.by, newToolCall("c1", 0, call.tool, ledgerArgs(id)))

				if got := giftCallResult(client, "c1"); got != want {
					t.Errorf("reads  %q\n want %q", got, want)
				}
				if got := ledgerState(t, w, id); got != after {
					t.Errorf("the gift is %q after the call, want %q", got, after)
				}
				// The goods move on one row of the table and on no other.
				if after == sim.PayLedgerStateAccepted && tc.before == sim.PayLedgerStatePending {
					held = [2]int{held[0] + 2, held[1] - 2}
				}
				if got := breadHeld(t, w); got != held {
					t.Errorf("bread held by Alice and Bob = %v, want %v", got, held)
				}
			})
		}
	}
}

// breadHeld is the loaves that Alice and Bob carry.
func breadHeld(t *testing.T, w *sim.World) [2]int {
	t.Helper()
	v, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return [2]int{world.Actors["alice"].Goods.Count("bread"), world.Actors["bob"].Goods.Count("bread")}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return v.([2]int)
}

// The giver's turn: the cue names withdraw_pay, the tool is among those offered, and
// the id in the cue is the id that the tool needs.
func TestGiverWithdrawsAGift_FromTheCue(t *testing.T) {
	w, id, stop := giftWorldWithOffer(t)
	defer stop()

	client, _ := giftTurn(t, w, "bob")
	first := client.Requests()[0]
	if !strings.Contains(first.EphemeralContext, "withdraw_pay recalls it") {
		t.Fatalf("the giver does not read the cue:\n%s", first.EphemeralContext)
	}
	if specNameSet(first.Tools)["withdraw_pay"] != 1 {
		t.Errorf("the cue names withdraw_pay, but it is not among the tools offered: %v", specNameSet(first.Tools))
	}
	shown := regexp.MustCompile(`as a gift — they have yet to answer \(offer id (\d+)\)`).FindStringSubmatch(first.EphemeralContext)
	if shown == nil {
		t.Fatalf("the cue gives no offer id:\n%s", first.EphemeralContext)
	}

	giftTurn(t, w, "bob", newToolCall("c1", 0, "withdraw_pay", `{"ledger_id": `+shown[1]+`}`))
	if got := ledgerState(t, w, id); got != sim.PayLedgerStateWithdrawnByBuyer {
		t.Errorf("the gift is %q, want withdrawn", got)
	}

	// Nothing stands now, so neither the cue nor the tool does.
	client, _ = giftTurn(t, w, "bob")
	next := client.Requests()[0]
	if strings.Contains(next.EphemeralContext, "withdraw_pay") || specNameSet(next.Tools)["withdraw_pay"] != 0 {
		t.Errorf("with no gift standing the giver still has withdraw_pay:\n%s", next.EphemeralContext)
	}
}

// withdraw_pay is offered for the villager's own gift, and not for one offered to them.
func TestGateTools_WithdrawPay_OwnGift(t *testing.T) {
	r := gatingTestRegistry(t)
	for _, tc := range []struct {
		name string
		p    perception.Payload
		want int
	}{
		{"nothing standing", perception.Payload{}, 0},
		{"a gift offered to them", perception.Payload{GiftsForMe: []perception.GiftOfferView{{}}}, 0},
		{"their own gift, ended", perception.Payload{SettledGiftsFromMe: []perception.SettledGiftView{{}}}, 0},
		{"their own gift, standing", perception.Payload{GiftsFromMe: []perception.StandingGiftView{{}}}, 1},
		{"their own purchase offer", perception.Payload{PendingOffersFromMe: []perception.PendingOfferView{{}}}, 1},
	} {
		if got := specNameSet(gateTools(r, tc.p, nil))["withdraw_pay"]; got != tc.want {
			t.Errorf("%s: withdraw_pay offered %d times, want %d", tc.name, got, tc.want)
		}
	}
}

// A gift that Alice has answered is not offered again when the prompt is drawn anew
// within the turn, whether or not the answer changed her pack. A second gift still is.
func TestAnsweredGift_IsNotOfferedAgainInTheSameTurn(t *testing.T) {
	const offered = "offers to give you 2 loaves of bread, free (offer id %d)"
	for _, tc := range []struct {
		name, tool string
		arrange    func(*sim.World)
		want       sim.PayLedgerState
	}{
		{"taken", "accept_gift", func(*sim.World) {}, sim.PayLedgerStateAccepted},
		{"turned down", "decline_gift", func(*sim.World) {}, sim.PayLedgerStateDeclined},
		{"could not be taken", "accept_gift", func(w *sim.World) { w.Actors["bob"].Goods.Set("bread", 0) }, sim.PayLedgerStateFailedInsufficientGoods},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, id, stop := giftWorldWithOffer(t)
			defer stop()
			other := id + 100
			if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
				tc.arrange(world)
				second := *world.PayLedger[id]
				second.ID = other
				world.PayLedger[other] = &second
				return nil, nil
			}}); err != nil {
				t.Fatal(err)
			}
			client, _ := giftTurn(t, w, "alice", newToolCall("c1", 0, tc.tool, ledgerArgs(id)))
			if got := ledgerState(t, w, id); got != tc.want {
				t.Fatalf("the gift is %q, want %q", got, tc.want)
			}
			reqs := client.Requests()
			if len(reqs) != 2 || !strings.Contains(reqs[0].EphemeralContext, fmt.Sprintf(offered, id)) {
				t.Fatalf("rounds = %d, want 2 with the gift offered in the first:\n%s", len(reqs), reqs[0].EphemeralContext)
			}
			if strings.Contains(reqs[1].EphemeralContext, fmt.Sprintf(offered, id)) {
				t.Errorf("the gift she answered is offered again:\n%s", reqs[1].EphemeralContext)
			}
			if !strings.Contains(reqs[1].EphemeralContext, fmt.Sprintf(offered, other)) {
				t.Errorf("the gift she did not answer is gone:\n%s", reqs[1].EphemeralContext)
			}
		})
	}
}

// hookedClient runs before just ahead of the first answer, while the model "thinks".
type hookedClient struct {
	*llm.FakeClient
	before func()
}

func (c *hookedClient) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	if c.before != nil {
		c.before()
		c.before = nil
	}
	return c.FakeClient.Complete(ctx, req)
}

// Bob takes the gift back while Alice is still deciding. She calls a tool that she was
// rightly offered, reads how the gift ended, and is not offered it again: not in the next
// request, and not when the prompt is drawn anew because she ate.
func TestGiftWithdrawnWhileTheRecipientDecides(t *testing.T) {
	w, id, stop := giftWorldWithOffer(t)
	defer stop()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["alice"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"stew": 2})
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	eat := func(in HandlerInput) (sim.Command, error) {
		return sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors[in.ActorID].Goods.Spend("stew", 1)
			return nil, nil
		}}, nil
	}
	client, _ := runGiftTurn(t, w, "alice", func(c *llm.FakeClient) llm.Client {
		return &hookedClient{c, func() {
			if _, err := w.Send(sim.WithdrawPay("bob", id, "", time.Now().UTC())); err != nil {
				t.Error(err)
			}
		}}
	}, eat, newToolCall("c1", 0, "accept_gift", ledgerArgs(id)), newToolCall("c2", 0, "eat", `{}`))

	reqs := client.Requests()
	if len(reqs) != 3 {
		t.Fatalf("rounds = %d, want 3", len(reqs))
	}
	tools := specNameSet(reqs[0].Tools)
	if !strings.Contains(reqs[0].EphemeralContext, "## Gifts offered to you") || tools["accept_gift"] != 1 || tools["decline_gift"] != 1 {
		t.Fatalf("the turn does not open with the gift and its tools (%v):\n%s", tools, reqs[0].EphemeralContext)
	}
	want := fmt.Sprintf("[error] the gift with offer id %d is no longer on offer — the giver withdrew it, and nothing changed hands.", id)
	if got := toolResultFor(client, "c1"); got != want {
		t.Errorf("reads  %q\n want %q", got, want)
	}
	if !strings.Contains(reqs[2].EphemeralContext, "stew (x1)") && !strings.Contains(reqs[2].EphemeralContext, "bowl of stew") {
		t.Fatalf("the prompt was not drawn again after she ate:\n%s", reqs[2].EphemeralContext)
	}
	for i, req := range reqs[1:] {
		if strings.Contains(req.EphemeralContext, "## Gifts offered to you") {
			t.Errorf("request %d offers the withdrawn gift again:\n%s", i+2, req.EphemeralContext)
		}
	}
}

// The other way round: Alice takes the gift while Bob decides to withdraw it. He reads
// that it is gone, and his prompt no longer tells him to wait for her answer. The offer
// he made to buy from her still stands. A call with a wrong id settles nothing.
func TestGiftTakenWhileTheGiverDecides(t *testing.T) {
	w, id, stop := giftWorldWithOffer(t)
	defer stop()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["bob"].Coins = 10
		return sim.PayWithItem("bob", "Alice", "stew", 1, 4, false, nil, nil, 0, 0, "", time.Now().UTC()).Fn(world)
	}}); err != nil {
		t.Fatal(err)
	}
	client, _ := runGiftTurn(t, w, "bob", func(c *llm.FakeClient) llm.Client {
		return &hookedClient{c, func() {
			if _, err := w.Send(sim.AcceptGift("alice", id, time.Now().UTC())); err != nil {
				t.Error(err)
			}
		}}
	}, nil, newToolCall("c1", 0, "withdraw_pay", `{"ledger_id": 999}`), newToolCall("c2", 0, "withdraw_pay", ledgerArgs(id)))

	reqs := client.Requests()
	if len(reqs) != 3 {
		t.Fatalf("rounds = %d, want 3", len(reqs))
	}
	const gift, purchase = "## Gifts you have offered", "## Offers you have standing"
	for i, wantGift := range []bool{true, true, false} {
		if got := strings.Contains(reqs[i].EphemeralContext, gift); got != wantGift {
			t.Errorf("request %d shows the gift = %v, want %v:\n%s", i+1, got, wantGift, reqs[i].EphemeralContext)
		}
		if !strings.Contains(reqs[i].EphemeralContext, purchase) {
			t.Errorf("request %d does not show his purchase offer:\n%s", i+1, reqs[i].EphemeralContext)
		}
	}
	want := fmt.Sprintf("[error] the gift with offer id %d is no longer on offer — it was taken, and is already handed over.", id)
	if got := toolResultFor(client, "c2"); got != want {
		t.Errorf("reads  %q\n want %q", got, want)
	}
}

// Somebody who is no party to a gift is not told how it ended.
func TestEndedGift_IsNotToldToTheWrongParty(t *testing.T) {
	w, id, stop := giftWorldWithOffer(t)
	defer stop()
	if _, err := w.Send(sim.AcceptGift("alice", id, time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	for tool, by := range map[string]sim.ActorID{"accept_gift": "bob", "decline_gift": "bob", "withdraw_pay": "alice"} {
		client, _ := giftTurn(t, w, by, newToolCall("c1", 0, tool, ledgerArgs(id)))
		if got := giftCallResult(client, "c1"); !strings.Contains(got, "only the ") || strings.Contains(got, "taken") {
			t.Errorf("%s by the wrong party reads %q", tool, got)
		}
	}
}

// A purchase offer that is withdrawn reads as it did before gifts had words of their
// own, both when it stands and when it does not.
func TestWithdrawPay_PurchaseReadsAsBefore(t *testing.T) {
	w, _, stop := giftWorldWithOffer(t)
	defer stop()
	v, err := w.Send(sim.PayWithItem("alice", "Bob", "stew", 1, 4, false, nil, nil, 0, 0, "", time.Now().UTC()))
	if err != nil {
		t.Fatal(err)
	}
	id := v.(sim.PayWithItemResult).LedgerID
	for _, want := range []string{
		"[ok]",
		fmt.Sprintf("[error] WithdrawPay: ledger %d is no longer pending (currently withdrawn_by_buyer) — nothing to withdraw.", id),
	} {
		client, _ := giftTurn(t, w, "alice", newToolCall("c1", 0, "withdraw_pay", ledgerArgs(id)))
		if got := giftCallResult(client, "c1"); got != want {
			t.Errorf("reads %q, want %q", got, want)
		}
	}
}
