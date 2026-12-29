package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// fakeRoad is a home that gives one answer.
type fakeRoad struct {
	answer MindAnswer
	err    error
	asked  []MindCall
	told   []MindCall
}

func (r *fakeRoad) Ask(_ context.Context, _ string, c MindCall) (MindAnswer, error) {
	r.asked = append(r.asked, c)
	return r.answer, r.err
}
func (r *fakeRoad) Tell(_ string, c MindCall) { r.told = append(r.told, c) }

func mindOver(t *testing.T, road *fakeRoad, here bool) guestMind {
	return guestMind{road: road, guest: &sim.GuestMark{VillageID: "salem", Trip: awayTrip}, turn: t.Context(), here: func() bool { return here }}
}

var guestRequest = llm.Request{
	SceneID: "turn-1", ConversationID: "hud-1", EphemeralContext: "a scene", StableContext: "You are somebody else.",
	NearbyPeople: []string{"John Ellis of Beverly"}, Model: hisHome, SimActorName: "Josiah Thorne of Salem",
	Tools:    []llm.ToolSpec{{Name: "speak", Description: "say it", Schema: json.RawMessage(`{}`)}, {Name: "recall", Schema: json.RawMessage(`{}`)}},
	Messages: []llm.Message{{Role: llm.RoleUser, Content: "he reads this"}},
}

func TestGuestMind_WhatHisHomeHears(t *testing.T) {
	road := &fakeRoad{answer: MindAnswer{Trip: awayTrip, Turn: "turn-1", Thought: true, Does: []MindAct{{"c1", "speak", json.RawMessage(`{"text":"a"}`)}, {"c2", "done", json.RawMessage(`{}`)}}}}
	mind := mindOver(t, road, true)
	resp, err := mind.Complete(t.Context(), guestRequest)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.ToolCalls) != 2 || resp.ToolCalls[1].Index != 1 || resp.ToolCalls[1].Name != "done" || resp.ToolCalls[0].ID != "c1" || resp.Content == "" {
		t.Errorf("%+v", resp)
	}
	c := road.asked[0]
	if c.Turn != "turn-1" || c.Trip != awayTrip || c.Reads != "he reads this" || c.Results != nil || c.Scene != "a scene" || len(c.Tools) != 1 || c.Tools[0].Name != "speak" || !slices.Equal(c.Near, guestRequest.NearbyPeople) {
		t.Errorf("%+v", c)
	}

	// The second call has only what is new.
	next := guestRequest
	next.Messages = append(slices.Clone(next.Messages), llm.Message{Role: llm.RoleAssistant, ToolCalls: resp.ToolCalls},
		llm.Message{Role: llm.RoleTool, ToolCallID: "c1", Content: "[ok]"}, llm.Message{Role: llm.RoleTool, ToolCallID: "c2", Content: "[no]"})
	if _, err := mind.Complete(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	if c := road.asked[1]; c.Reads != "" || !slices.Equal(c.Results, []MindResult{{"c1", "[ok]"}, {"c2", "[no]"}}) {
		t.Errorf("%+v", c)
	}
	if err := mind.PersistToolResults(t.Context(), llm.PersistRequest{SceneID: "turn-1", Results: []llm.ToolResult{{ID: "c1", Content: "[ok]"}}}); err != nil {
		t.Fatal(err)
	}
	if len(road.told) != 1 || road.told[0].Turn != "turn-1" || len(road.told[0].Results) != 1 || road.told[0].Tools != nil {
		t.Errorf("%+v", road.told)
	}
}

func TestGuestMind_NoAnswer(t *testing.T) {
	act := func(id, name, args string) MindAnswer {
		return MindAnswer{Trip: awayTrip, Turn: "turn-1", Does: []MindAct{{id, name, json.RawMessage(args)}}}
	}
	for name, c := range map[string]struct {
		road fakeRoad
		want llm.ErrorClass
	}{
		"the road is shut":        {fakeRoad{err: errors.New("impassable")}, llm.ErrorTransport},
		"no turns":                {fakeRoad{answer: MindAnswer{Problem: string(sim.MindNoTurns)}}, llm.ErrorBudgetExceeded},
		"later":                   {fakeRoad{answer: MindAnswer{Problem: string(sim.MindLater)}}, llm.ErrorRateLimited},
		"not here":                {fakeRoad{answer: MindAnswer{Problem: string(sim.MindNotHere)}}, llm.ErrorTransport},
		"a word that is new":      {fakeRoad{answer: MindAnswer{Problem: "asleep"}}, llm.ErrorTransport},
		"too big for the road":    {fakeRoad{answer: MindAnswer{Problem: mindTooBig}}, llm.ErrorTooLarge},
		"for another turn":        {fakeRoad{answer: MindAnswer{Trip: awayTrip, Turn: "turn-0"}}, llm.ErrorMalformed},
		"for another trip":        {fakeRoad{answer: MindAnswer{Trip: "x", Turn: "turn-1"}}, llm.ErrorMalformed},
		"a tool with a bad name":  {fakeRoad{answer: act("c1", "Speak\nnow", `{}`)}, llm.ErrorMalformed}, // M20
		"a tool with a bad id":    {fakeRoad{answer: act("", "speak", `{}`)}, llm.ErrorMalformed},
		"arguments that are none": {fakeRoad{answer: act("c1", "speak", `{`)}, llm.ErrorMalformed},
	} {
		_, err := mindOver(t, &c.road, true).Complete(t.Context(), guestRequest)
		if err == nil || llm.Classify(err) != c.want {
			t.Errorf("%s: %v, want %s", name, err, c.want)
		}
	}

	gone := &fakeRoad{} // M7
	if _, err := mindOver(t, gone, false).Complete(t.Context(), guestRequest); err == nil || len(gone.asked) != 0 {
		t.Errorf("he has left, and his home is asked: %v, %+v", err, gone.asked)
	}
	ends, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := mindOver(t, &fakeRoad{err: ends.Err()}, true).Complete(ends, guestRequest); llm.Classify(err) != llm.ErrorContextCancelled {
		t.Errorf("the engine stops: %v", err)
	}
}

// Everybody who is not a guest with a mind elsewhere thinks here, and so does a player who is a
// guest: nobody asks for him (M25).
func TestMindFor(t *testing.T) {
	own, road := llm.NewFakeClient(), &fakeRoad{}
	guest := &sim.GuestMark{VillageID: "salem", Trip: awayTrip}
	for name, c := range map[string]struct {
		actor sim.ActorSnapshot
		road  MindRoad
		here  bool
	}{
		"lives here":             {sim.ActorSnapshot{Kind: sim.KindNPCShared, LLMAgent: "salem-vendor"}, road, true},
		"a guest":                {sim.ActorSnapshot{Kind: sim.KindNPCShared, Guest: guest}, road, false},
		"a player who visits":    {sim.ActorSnapshot{Kind: sim.KindPC, Guest: guest}, road, true},
		"a guest without a link": {sim.ActorSnapshot{Kind: sim.KindNPCShared, Guest: guest}, nil, false},
	} {
		h := &Harness{client: own, mindRoad: c.road}
		client, model, end := h.mindFor(t.Context(), nil, tickJob{}, &c.actor)
		end()
		if here := client == llm.Client(own); here != c.here || here && model != c.actor.LLMAgent {
			t.Errorf("%s: thinks here: %v, as %q", name, here, model)
		}
	}
}

// nearRoad is the mind of a guest without another village: this model answers for him.
type nearRoad struct{ model llm.Client }

func (r nearRoad) Ask(ctx context.Context, _ string, c MindCall) (MindAnswer, error) {
	req := llm.Request{SceneID: c.Turn, EphemeralContext: c.Scene, NearbyPeople: c.Near, Messages: []llm.Message{{Role: llm.RoleUser, Content: c.Reads}}}
	if len(c.Results) > 0 {
		req.Messages = nil
		for _, res := range c.Results {
			req.Messages = append(req.Messages, toolResultMsg(res.ID, res.Says))
		}
	}
	for _, t := range c.Tools {
		req.Tools = append(req.Tools, llm.ToolSpec{Name: t.Name, Description: t.About, Schema: t.Schema})
	}
	resp, err := r.model.Complete(ctx, req)
	a := MindAnswer{Trip: c.Trip, Turn: c.Turn, Thought: resp.Content != ""}
	for _, call := range resp.ToolCalls {
		a.Does = append(a.Does, MindAct{ID: call.ID, Name: call.Name, Arguments: call.Arguments})
	}
	return a, err
}

func (r nearRoad) Tell(_ string, c MindCall) {
	if keeps, ok := r.model.(llm.ToolResultPersister); ok {
		_ = keeps.PersistToolResults(context.Background(), llm.PersistRequest{Model: hisHome, SceneID: c.Turn, Results: toolResults(c.Results)})
	}
}

// Without a link nobody is asked, and least of all the host's own model.
func TestGuestMind_NoLink(t *testing.T) {
	own := llm.NewFakeClient()
	h := &Harness{client: own}
	client, model, end := h.mindFor(t.Context(), worldWithAttempt(t), tickJob{actorID: "g", attemptID: "a"}, &sim.ActorSnapshot{Kind: sim.KindNPCShared, Guest: &sim.GuestMark{}})
	defer end()
	if _, err := client.Complete(t.Context(), guestRequest); llm.Classify(err) != llm.ErrorTransport {
		t.Errorf("%v", err)
	}
	if err := client.(llm.ToolResultPersister).PersistToolResults(t.Context(), llm.PersistRequest{}); err != nil {
		t.Error(err)
	}
	if own.CallCount() != 0 || model != hisHome {
		t.Errorf("the host's model was asked %d times, as %q", own.CallCount(), model)
	}
}

// worldWithAttempt has the guest "g" in the turn "a".
func worldWithAttempt(t *testing.T) *sim.World {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{"g": {ID: "g", Kind: sim.KindNPCShared}})
	w, err := sim.LoadWorld(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	go w.Run(t.Context())
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		w.Actors["g"].TickInFlight, w.Actors["g"].TickAttemptID = true, "a"
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Send(sim.Command{Fn: func(*sim.World) (any, error) { return nil, nil }}); err != nil {
		t.Fatal(err)
	}
	return w
}
