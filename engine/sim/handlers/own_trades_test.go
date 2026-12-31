package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// own_trades_test.go — LLM-1601: when the harness reads a villager's trades, and that they
// are in every prompt of the turn.

// scriptedTrades answers every read with the same rows, or with err.
type scriptedTrades struct {
	rows  []sim.CourtRecordRow
	err   error
	hang  bool
	reads []string // "villager start end"
}

func (s *scriptedTrades) LoadOwnTrades(ctx context.Context, villager sim.ActorID, start, end time.Time) ([]sim.CourtRecordRow, error) {
	s.reads = append(s.reads, string(villager)+" "+start.UTC().Format("01-02T15:04")+" "+end.UTC().Format("01-02T15:04"))
	if s.hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return s.rows, s.err
}

func soldTo(id, name string, at time.Time) sim.CourtRecordRow {
	return sim.CourtRecordRow{At: at, ActorID: "alice", Kind: sim.ActionTypeSettled, Payload: map[string]any{
		"settlement": "sale", "counterparty": name, "counterparty_actor_id": id, "text": name + " bought 2 shovels from you for 20 coins."}}
}

func TestOwnTradesFor(t *testing.T) {
	now := time.Date(2026, 12, 27, 14, 39, 0, 0, time.UTC)
	rows := []sim.CourtRecordRow{soldTo("bob", "Bob Hale", now.Add(-time.Hour))}
	bob := []sim.TradePartner{{ID: "bob", Name: "Bob Hale"}}
	for _, c := range []struct {
		name   string
		reader *scriptedTrades
		named  []sim.TradePartner
		loc    *time.Location
		reads  string
		shown  bool
	}{
		{"somebody is named", &scriptedTrades{rows: rows}, bob, time.FixedZone("EST", -5*3600), "alice 12-21T05:00 12-27T14:39", true},
		{"a village with no time zone", &scriptedTrades{rows: rows}, bob, nil, "alice 12-21T00:00 12-27T14:39", true},
		{"nobody is named: no read", &scriptedTrades{rows: rows}, nil, nil, "", false},
		{"no trades with him", &scriptedTrades{}, bob, nil, "alice 12-21T00:00 12-27T14:39", false},
		{"the read fails", &scriptedTrades{rows: rows, err: errors.New("no database")}, bob, nil, "alice 12-21T00:00 12-27T14:39", false},
		{"the read hangs", &scriptedTrades{hang: true}, bob, nil, "alice 12-21T00:00 12-27T14:39", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, err := NewHarness(HarnessConfig{Client: llm.NewFakeClient(), Registry: NewRegistry(), OwnTrades: c.reader})
			if err != nil {
				t.Fatal(err)
			}
			got := h.ownTradesFor(context.Background(), &sim.Snapshot{PublishedAt: now, VillageLocation: c.loc}, "alice", perception.Payload{NamedAbsent: c.named})
			if reads := strings.Join(c.reader.reads, " | "); reads != c.reads {
				t.Errorf("read %q, want %q", reads, c.reads)
			}
			if (len(got) == 1) != c.shown {
				t.Errorf("got %+v", got)
			}
		})
	}
	h, err := NewHarness(HarnessConfig{Client: llm.NewFakeClient(), Registry: NewRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	if got := h.ownTradesFor(context.Background(), &sim.Snapshot{PublishedAt: now}, "alice", perception.Payload{NamedAbsent: bob}); got != nil {
		t.Errorf("without a reader: %+v", got)
	}
}

// A whole turn: Carl names Bob, who is not there. The trades with Bob are in the prompt of
// every call, the one after the self-state refresh too, and not in what is kept as history.
func TestHarness_OwnTradesOnEveryRoundOfTheTurn(t *testing.T) {
	r := NewRegistry()
	eatFn := func(in HandlerInput) (sim.Command, error) {
		return sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors[in.ActorID].Goods.Spend("bread", 1)
			return sim.ConsumeResult{Kind: "bread", Requested: 1, Consumed: 1}, nil
		}}, nil
	}
	if err := r.RegisterCommit("eat", json.RawMessage(`{"type":"object"}`), passthroughDecode, eatFn, false); err != nil {
		t.Fatal(err)
	}
	if err := r.RegisterTerminal("done"); err != nil {
		t.Fatal(err)
	}
	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "eat", `{}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "done", `{}`)}}},
	)
	now := time.Now()
	reader := &scriptedTrades{rows: []sim.CourtRecordRow{soldTo("bob", "Bob Hale", now.Add(-time.Hour))}}
	f := newIntegrationFixtureWith(t, HarnessConfig{Client: client, Registry: r, OwnTrades: reader})
	defer f.stop()

	if _, err := f.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["bob"] = &sim.Actor{ID: "bob", DisplayName: "Bob Hale", Kind: sim.KindNPCStateful}
		world.Actors["carl"] = &sim.Actor{ID: "carl", DisplayName: "Carl Dunn", Kind: sim.KindNPCStateful, CurrentHuddleID: "h1"}
		alice := world.Actors["alice"]
		alice.Kind = sim.KindNPCStateful
		alice.LLMAgent = "zbbs-alice"
		alice.CurrentHuddleID = "h1"
		alice.Goods = sim.GoodsOf(map[sim.ItemKind]int{"bread": 3})
		world.Huddles["h1"] = &sim.Huddle{ID: "h1", Members: map[sim.ActorID]struct{}{"alice": {}, "carl": {}}, StartedAt: now}
		world.Huddles["h1"].AppendUtterance("carl", "Carl Dunn", "What did you sell to Bob Hale?", now.Add(-time.Second), 9)
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	seedDueWarrant(t, f.world, now)
	if _, err := f.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["alice"].Warrants = []sim.WarrantMeta{{TriggerActorID: "carl", SourceEventID: 9, RootEventID: 9, SourceActorID: "carl", HuddleID: "h1", OccurredAt: now.Add(-time.Second),
			Reason: sim.NPCSpeechWarrantReason{SpeechID: 9, Speaker: "carl", Excerpt: "What did you sell to Bob Hale?"}}}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.world.Send(sim.EvaluateReactors(now)); err != nil {
		t.Fatal(err)
	}
	if rec := f.waitForTerminalTelemetry(t); rec.Kind == "failed" || rec.Kind == "stale" {
		t.Fatalf("tick did not complete cleanly: kind=%q", rec.Kind)
	}

	if len(reader.reads) != 1 {
		t.Errorf("reads %q, want one for the turn", reader.reads)
	}
	reqs := client.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests: got %d, want 2", len(reqs))
	}
	if reqs[0].EphemeralContext == reqs[1].EphemeralContext {
		t.Error("the self-state was not refreshed between the calls, so this does not test it")
	}
	for i, req := range reqs {
		if !strings.Contains(req.EphemeralContext, "Bob Hale bought 2 shovels from you for 20 coins.") {
			t.Errorf("call %d has no trades:\n%s", i+1, req.EphemeralContext)
		}
		for _, m := range req.Messages {
			if strings.Contains(m.Content, "shovels") {
				t.Errorf("call %d keeps the trades as history: %q", i+1, m.Content)
			}
		}
	}
}
