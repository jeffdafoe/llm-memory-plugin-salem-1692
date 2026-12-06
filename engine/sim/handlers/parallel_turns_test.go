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
		// Short pacing, so a retried turn (scope_busy) comes due again
		// within the test's time rather than after the 5 s per-actor gap.
		world.Settings.MinReactorTickGap = time.Millisecond
		world.Settings.ReactorJitterMin = time.Millisecond
		world.Settings.ReactorJitterMax = 2 * time.Millisecond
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

// sayRegistry registers a terminal `say` tool that puts "the line from <actor>"
// into the speaker's conversation, the way a spoken line lands in the huddle's
// recent-conversation ring.
func sayRegistry(t *testing.T) *Registry {
	t.Helper()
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
	return r
}

// requestText is everything a request showed the model: the per-turn context
// (where the "## Recent conversation here" section goes) and the messages.
func requestText(req llm.Request) string {
	var b strings.Builder
	b.WriteString(req.EphemeralContext)
	for _, m := range req.Messages {
		b.WriteString(m.Content)
	}
	return b.String()
}

// speakFirstClient answers the first call with one `say` tool call and every
// later call with nothing, and keeps every request, so a test can read what the
// second turn's prompt showed. The first call waits for release when it is set,
// else for hold; later calls wait for hold.
type speakFirstClient struct {
	hold    time.Duration
	release chan struct{}

	mu       sync.Mutex
	requests []llm.Request
}

func (c *speakFirstClient) requestCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.requests)
}

func (c *speakFirstClient) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	c.mu.Lock()
	c.requests = append(c.requests, req)
	first := len(c.requests) == 1
	c.mu.Unlock()
	var released <-chan struct{}
	if first {
		released = c.release
	}
	select {
	case <-released:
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
	r := sayRegistry(t)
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
	if prompt := requestText(client.requests[1]); !strings.Contains(prompt, "the line from ") {
		t.Errorf("the second turn's prompt does not carry the first turn's reply:\n%s", prompt)
	}
}

// TestParallelTurns_WalkedInWhileQueuedRetries: Cal is at the model in the
// Tavern. Bea's turn is queued while she is outdoors — no conversation, so the
// evaluator lets it through — and her walk carries her into the Tavern
// conversation before her prompt is built. At prompt build the scope claim finds
// Cal's turn holding the Tavern, so Bea's turn goes back for a retry without
// reaching the model. Once Cal's reply has landed, Bea's retried turn runs and
// its prompt carries that reply.
func TestParallelTurns_WalkedInWhileQueuedRetries(t *testing.T) {
	ids := []sim.ActorID{"bea", "cal"}
	client := &speakFirstClient{hold: 10 * time.Second, release: make(chan struct{})}
	w, tel, _ := newParallelFixture(t, ids, 3, client, sayRegistry(t))

	now := time.Now()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Structures["tavern"] = &sim.Structure{ID: "tavern", DisplayName: "Tavern"}
		world.Actors["cal"].InsideStructureID = "tavern"
		for _, id := range ids {
			world.Actors[id].Kind = sim.KindNPCStateful
		}
		// Bea's walk-in, timed to land after her turn is queued and before
		// its worker reads the world: this subscriber runs inline in the
		// same emit that queued the job, so the worker's first world command
		// sees her already inside and in the conversation.
		moved := false
		world.Subscribe(sim.SubscriberFunc(func(world *sim.World, evt sim.Event) {
			if e, ok := evt.(*sim.ReactorTickDue); ok && e.ActorID == "bea" && !moved {
				moved = true
				world.Actors["bea"].InsideStructureID = "tavern"
				if _, err := sim.JoinHuddle("bea", "tavern", "", time.Now()).Fn(world); err != nil {
					t.Errorf("bea JoinHuddle: %v", err)
				}
			}
		}))
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := w.Send(sim.JoinHuddle("cal", "tavern", "", now)); err != nil {
		t.Fatalf("JoinHuddle(cal): %v", err)
	}

	// Cal's turn reaches the model and is held there.
	seedDueWarrantFor(t, w, "cal", now)
	if _, err := w.Send(sim.EvaluateReactors(now)); err != nil {
		t.Fatalf("EvaluateReactors: %v", err)
	}
	eventually(t, "cal at the model", func() bool { return client.requestCount() == 1 })

	// Bea's turn is queued from outdoors, then sent back at prompt build.
	seedDueWarrantFor(t, w, "bea", time.Now())
	if _, err := w.Send(sim.EvaluateReactors(time.Now())); err != nil {
		t.Fatalf("EvaluateReactors: %v", err)
	}
	eventually(t, "bea's turn sent back for a retry", func() bool {
		for _, r := range tel.snapshot() {
			if r.ActorID == "bea" && r.Detail["stale_stage"] == "scope_busy" {
				return true
			}
		}
		return false
	})
	if got := client.requestCount(); got != 1 {
		t.Fatalf("model calls while cal's turn is held = %d, want 1 (bea must not reach the model)", got)
	}

	// Cal speaks; Bea's retried turn then runs and sees the line.
	close(client.release)
	eventually(t, "bea's retried turn ran", func() bool {
		if _, err := w.Send(sim.EvaluateReactors(time.Now())); err != nil {
			t.Fatalf("EvaluateReactors: %v", err)
		}
		return client.requestCount() == 2 && finishedActors(tel)["cal"]
	})
	client.mu.Lock()
	defer client.mu.Unlock()
	if prompt := requestText(client.requests[1]); !strings.Contains(prompt, "the line from cal") {
		t.Errorf("bea's prompt does not carry cal's reply:\n%s", prompt)
	}
}
