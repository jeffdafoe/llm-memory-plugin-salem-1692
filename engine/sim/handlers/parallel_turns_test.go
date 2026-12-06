package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// parallel_turns_test.go — LLM-1230. The real harness behind a pool of more than
// one worker: turns in different places run at the same time, turns in one
// conversation never do. Run under -race, these also cover the turn runner's
// shared state (prompt and chat sinks, the LLM client, the published snapshot)
// with several workers in it at once.

// overlapClient is an llm.Client that counts how many calls are in progress at
// once. Each call waits for release to close (or hold to pass), so a test can
// see whether several turns reach the model together.
type overlapClient struct {
	release chan struct{}
	hold    time.Duration

	mu     sync.Mutex
	active int
	peak   int
}

func (c *overlapClient) Complete(ctx context.Context, _ llm.Request) (llm.Response, error) {
	c.mu.Lock()
	c.active++
	if c.active > c.peak {
		c.peak = c.active
	}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.active--
		c.mu.Unlock()
	}()
	select {
	case <-c.release:
	case <-time.After(c.hold):
	case <-ctx.Done():
	}
	return llm.Response{Content: ""}, nil
}

func (c *overlapClient) peakCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.peak
}

// countingSink is a prompt and chat sink that only counts, so the race detector
// sees several workers write through both at once.
type countingSink struct {
	mu      sync.Mutex
	prompts int
	chats   int
}

func (s *countingSink) WritePrompt(sim.PromptRecord) { s.mu.Lock(); s.prompts++; s.mu.Unlock() }
func (s *countingSink) WriteChat(sim.ChatRecord)     { s.mu.Lock(); s.chats++; s.mu.Unlock() }

// newParallelFixture wires a running world with the given actors, a pool of
// workerCount workers, and the real harness over client.
func newParallelFixture(t *testing.T, ids []sim.ActorID, workerCount int, client llm.Client, r *Registry) (*sim.World, *recordingTelemetry, *countingSink) {
	t.Helper()
	w, tel, cancelWorld := newTestWorldWithActors(t, ids, workerCount)
	sink := &countingSink{}
	h, err := NewHarness(HarnessConfig{Client: client, Registry: r, PromptSink: sink, ChatSink: sink})
	if err != nil {
		cancelWorld()
		t.Fatalf("NewHarness: %v", err)
	}
	pool := NewTickWorkerPoolWithHarness(w, tel, h)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		RegisterTickHandlers(world, pool)
		// Short backoff so a turn the scope gate holds back is retried
		// within the test's time.
		world.Settings.AdmissionBackoff = 5 * time.Millisecond
		return nil, nil
	}}); err != nil {
		cancelWorld()
		t.Fatalf("RegisterTickHandlers: %v", err)
	}
	poolCtx, poolCancel := context.WithCancel(context.Background())
	pool.Start(poolCtx)
	t.Cleanup(func() {
		pool.Stop()
		poolCancel()
		pool.Wait()
		cancelWorld()
	})
	return w, tel, sink
}

// finishedActors returns the actors with a terminal telemetry record.
func finishedActors(tel *recordingTelemetry) map[sim.ActorID]bool {
	done := map[sim.ActorID]bool{}
	for _, r := range tel.snapshot() {
		switch r.Kind {
		case "completed", "failed", "stale":
			done[r.ActorID] = true
		}
	}
	return done
}

// TestParallelTurns_SeparatePlacesRunTogether: three villagers in no
// conversation, three workers — all three turns are at the model at once.
func TestParallelTurns_SeparatePlacesRunTogether(t *testing.T) {
	ids := []sim.ActorID{"bea", "cal", "dan"}
	client := &overlapClient{release: make(chan struct{}), hold: 10 * time.Second}
	w, tel, sink := newParallelFixture(t, ids, 3, client, NewRegistry())

	now := time.Now()
	for _, id := range ids {
		seedDueWarrantFor(t, w, id, now)
	}
	if _, err := w.Send(sim.EvaluateReactors(now)); err != nil {
		t.Fatalf("EvaluateReactors: %v", err)
	}
	eventually(t, "three turns at the model together", func() bool { return client.peakCalls() == len(ids) })

	close(client.release)
	eventually(t, "every turn finished", func() bool { return len(finishedActors(tel)) == len(ids) })
	sink.mu.Lock()
	prompts, chats := sink.prompts, sink.chats
	sink.mu.Unlock()
	if prompts < len(ids) || chats < len(ids) {
		t.Errorf("sink writes = %d prompts, %d chats; want at least %d of each", prompts, chats, len(ids))
	}
}

// TestParallelTurns_OneConversationTakesTurns: three villagers in one Tavern
// conversation, three workers — every one gets a turn, and never two at once.
func TestParallelTurns_OneConversationTakesTurns(t *testing.T) {
	ids := []sim.ActorID{"bea", "cal", "dan"}
	client := &overlapClient{release: make(chan struct{}), hold: 20 * time.Millisecond}
	w, tel, _ := newParallelFixture(t, ids, 3, client, NewRegistry())

	now := time.Now()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Structures["tavern"] = &sim.Structure{ID: "tavern", DisplayName: "Tavern"}
		for _, id := range ids {
			world.Actors[id].InsideStructureID = "tavern"
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed tavern: %v", err)
	}
	for _, id := range ids {
		if _, err := w.Send(sim.JoinHuddle(id, "tavern", "", now)); err != nil {
			t.Fatalf("JoinHuddle(%s): %v", id, err)
		}
	}
	for _, id := range ids {
		seedDueWarrantFor(t, w, id, now)
	}

	// The evaluator re-arms itself, but drive it too so the test does not
	// depend on the default cadence.
	eventually(t, "every villager had a turn", func() bool {
		if _, err := w.Send(sim.EvaluateReactors(time.Now())); err != nil {
			t.Fatalf("EvaluateReactors: %v", err)
		}
		return len(finishedActors(tel)) == len(ids)
	})
	if got := client.peakCalls(); got != 1 {
		t.Errorf("turns at the model at once in one conversation = %d, want 1", got)
	}
}

// speakFirstClient answers the first call with one `say` tool call and every
// later call with nothing, and keeps every request, so a test can read what the
// second turn's prompt showed.
type speakFirstClient struct {
	hold time.Duration

	mu       sync.Mutex
	requests []llm.Request
}

func (c *speakFirstClient) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	c.mu.Lock()
	c.requests = append(c.requests, req)
	first := len(c.requests) == 1
	c.mu.Unlock()
	select {
	case <-time.After(c.hold):
	case <-ctx.Done():
	}
	if first {
		return llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "say", `{}`)}}, nil
	}
	return llm.Response{}, nil
}

// TestParallelTurns_NextTurnSeesTheReply: two villagers in one Tavern
// conversation come due together, with free workers for both. Whoever goes first
// speaks; the other's turn is built after that line landed, so its prompt
// carries it. Without the scope gate both prompts are built from the same
// snapshot and the second never sees the first's reply.
func TestParallelTurns_NextTurnSeesTheReply(t *testing.T) {
	ids := []sim.ActorID{"bea", "cal"}
	r := NewRegistry()
	say := func(in HandlerInput) (sim.Command, error) {
		return sim.Command{Fn: func(world *sim.World) (any, error) {
			a := world.Actors[in.ActorID]
			h := world.Huddles[a.CurrentHuddleID]
			h.AppendUtterance(a.ID, a.DisplayName, "the line from "+string(a.ID), time.Now(), 0)
			return nil, nil
		}}, nil
	}
	if err := r.RegisterCommit("say", json.RawMessage(`{"type":"object"}`), passthroughDecode, say, true); err != nil {
		t.Fatalf("register: %v", err)
	}
	client := &speakFirstClient{hold: 20 * time.Millisecond}
	w, tel, _ := newParallelFixture(t, ids, 3, client, r)

	now := time.Now()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Structures["tavern"] = &sim.Structure{ID: "tavern", DisplayName: "Tavern"}
		for _, id := range ids {
			world.Actors[id].InsideStructureID = "tavern"
			world.Actors[id].Kind = sim.KindNPCStateful
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed tavern: %v", err)
	}
	for _, id := range ids {
		if _, err := w.Send(sim.JoinHuddle(id, "tavern", "", now)); err != nil {
			t.Fatalf("JoinHuddle(%s): %v", id, err)
		}
	}
	for _, id := range ids {
		seedDueWarrantFor(t, w, id, now)
	}
	eventually(t, "both villagers had a turn", func() bool {
		if _, err := w.Send(sim.EvaluateReactors(time.Now())); err != nil {
			t.Fatalf("EvaluateReactors: %v", err)
		}
		return len(finishedActors(tel)) == len(ids)
	})

	client.mu.Lock()
	defer client.mu.Unlock()
	if len(client.requests) < 2 {
		t.Fatalf("model calls = %d, want at least 2", len(client.requests))
	}
	// The conversation section is part of the per-turn context, sent beside
	// the messages.
	var prompt strings.Builder
	prompt.WriteString(client.requests[1].EphemeralContext)
	for _, m := range client.requests[1].Messages {
		prompt.WriteString(m.Content)
	}
	if !strings.Contains(prompt.String(), "the line from ") {
		t.Errorf("the second turn's prompt does not carry the first turn's reply:\n%s", prompt.String())
	}
}
