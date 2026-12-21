package handlers

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// harness_change_notice_test.go — LLM-1012, the worker path end to end: the
// real RunTick builds the prompt the model receives, reports the notice ids it
// wrote on TickResult.ShownNotices, and the normal CompleteReactorTick clears
// exactly those. A notice recorded after the turn read its snapshot is not in
// the prompt and stays for the next turn.
func TestHarness_ChangeNoticesShownThenCleared(t *testing.T) {
	w, cancel := newHarnessWorldWithAgent(t, "attempt-A", "zbbs-josiah")
	defer cancel()
	now := time.Now().UTC()

	record := func(inn string, at time.Time) sim.NoticeID {
		t.Helper()
		res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			a := world.Actors["alice"]
			if !sim.RecordChangeNotice(world, a, sim.LodgingEndedChange{InnName: inn, RoomID: 4}, at) {
				return sim.NoticeID(0), nil
			}
			return a.Notices[len(a.Notices)-1].ID, nil
		}})
		if err != nil {
			t.Fatalf("RecordChangeNotice: %v", err)
		}
		id := res.(sim.NoticeID)
		if id == 0 {
			t.Fatal("RecordChangeNotice refused the notice")
		}
		return id
	}
	shown := record("the Tavern", now.Add(-time.Hour))

	// The model call blocks until the test releases it, so the second change
	// can land while the worker is waiting on the model — after the snapshot the
	// prompt was built from, before the turn reports.
	inner := llm.NewFakeClient(llm.ScriptedTurn{Response: llm.Response{
		ToolCalls: []llm.RawToolCall{newToolCall("c-term", 0, "done", `{}`)},
	}})
	client := &blockingClient{inner: inner, started: make(chan struct{}), release: make(chan struct{})}
	h, _ := newTestHarness(t, client, 0, 0)
	done := make(chan sim.TickResult, 1)
	go func() {
		done <- h.RunTick(context.Background(), w, newTestJob("attempt-A", []sim.WarrantMeta{{Reason: sim.ChangeNoticeWarrantReason{}}}))
	}()
	select {
	case <-client.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the model was never called")
	}
	late := record("the Mill House", now)
	close(client.release)
	var result sim.TickResult
	select {
	case result = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunTick did not return")
	}
	if result.TerminalStatus != sim.TickStatusDone {
		t.Fatalf("status = %v, want Done", result.TerminalStatus)
	}

	// The model's request carried the first notice under its heading, and not
	// the one that arrived during the call.
	reqs := inner.Requests()
	if len(reqs) == 0 {
		t.Fatal("the model was never called")
	}
	var prompt strings.Builder
	for _, m := range reqs[0].Messages {
		prompt.WriteString(m.Content)
	}
	if !strings.Contains(prompt.String(), "## While you were not looking\nYour stay at the Tavern ended at checkout") {
		t.Fatalf("the request the model received does not carry the notice:\n%s", prompt.String())
	}
	if strings.Contains(prompt.String(), "the Mill House") {
		t.Fatal("the request carried a notice recorded after its snapshot")
	}
	if len(result.ShownNotices) != 1 || result.ShownNotices[0] != shown {
		t.Fatalf("TickResult.ShownNotices = %v, want [%d]", result.ShownNotices, shown)
	}

	if _, err := w.Send(sim.CompleteReactorTick("alice", "attempt-A", result, now.Add(time.Second))); err != nil {
		t.Fatalf("CompleteReactorTick: %v", err)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors["alice"]
		if len(a.Notices) != 1 || a.Notices[0].ID != late {
			t.Errorf("after the turn: notices %+v, want only the late one (%d)", a.Notices, late)
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("inspect: %v", err)
	}
}

// blockingClient holds the first model call until release is closed, so a test
// can change the world while the worker waits on the model.
type blockingClient struct {
	inner   *llm.FakeClient
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (c *blockingClient) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	c.once.Do(func() { close(c.started) })
	<-c.release
	return c.inner.Complete(ctx, req)
}

// TestHarness_OperatorNewsToldOnce — LLM-1398, the news form of the operator's
// nudge end to end, for a sleeper: the nudge wakes him, the scheduler's own
// first turn (EvaluateReactors, the real ReactorTickDue batch) goes through the
// real RunTick, and the prompt the model receives holds the news exactly once,
// under "## While you were not looking", with no "insistent pull" frame and no
// "## Since your last turn" block. The real completion clears it.
func TestHarness_OperatorNewsToldOnce(t *testing.T) {
	w, _, cancel := newTestWorld(t, 0)
	defer cancel()
	now := time.Now().UTC()
	const news = "Word has come from the selectmen: the town has raised your wage as constable from twelve coins a day to sixteen."

	var due *sim.ReactorTickDue
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors["alice"]
		a.LLMAgent = "zbbs-josiah"
		until := now.Add(8 * time.Hour)
		a.State, a.SleepingUntil = sim.StateSleeping, &until
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, e sim.Event) {
			if d, ok := e.(*sim.ReactorTickDue); ok && d.ActorID == "alice" {
				due = d
			}
		}))
		return nil, nil
	}}); err != nil {
		t.Fatalf("setup: %v", err)
	}

	res, err := w.Send(sim.NudgeActorWithNews("alice", sim.NewOperatorNewsChange(news), now))
	if err != nil {
		t.Fatalf("NudgeActorWithNews: %v", err)
	}
	if got := res.(sim.NudgeResult); !got.Stamped || !got.News || !got.Woken {
		t.Fatalf("result = %+v, want stamped, news and woken", got)
	}

	// The scheduler's turn, at the deadline the stamp set: within the reactor
	// jitter (4 s by default), not hours away.
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors["alice"]
		if a.WarrantDueAt == nil {
			t.Error("the woken villager has no due turn")
			return nil, nil
		}
		at := *a.WarrantDueAt
		if at.Before(now) || at.After(now.Add(5*time.Second)) {
			t.Errorf("the turn is due at %v, want within 5s of the nudge at %v", at, now)
		}
		return sim.EvaluateReactors(at).Fn(world)
	}}); err != nil {
		t.Fatalf("EvaluateReactors: %v", err)
	}
	if due == nil {
		t.Fatal("no turn was scheduled for the woken villager")
	}

	client := llm.NewFakeClient(llm.ScriptedTurn{Response: llm.Response{
		ToolCalls: []llm.RawToolCall{newToolCall("c-term", 0, "done", `{}`)},
	}})
	h, _ := newTestHarness(t, client, 0, 0)
	result := h.RunTick(context.Background(), w, newTestJob(due.AttemptID, due.Warrants))
	if result.TerminalStatus != sim.TickStatusDone {
		t.Fatalf("status = %v, want Done", result.TerminalStatus)
	}
	reqs := client.Requests()
	if len(reqs) == 0 {
		t.Fatal("the model was never called")
	}
	var prompt strings.Builder
	for _, m := range reqs[0].Messages {
		prompt.WriteString(m.Content)
	}
	text := prompt.String()
	if n := strings.Count(text, news); n != 1 {
		t.Errorf("the news appears %d times in the prompt, want 1:\n%s", n, text)
	}
	if !strings.Contains(text, "## While you were not looking\n"+news) {
		t.Errorf("the news is not under the notice heading:\n%s", text)
	}
	for _, bad := range []string{"insistent pull", "## Since your last turn"} {
		if strings.Contains(text, bad) {
			t.Errorf("the prompt carries %q:\n%s", bad, text)
		}
	}
	if len(result.ShownNotices) != 1 {
		t.Fatalf("TickResult.ShownNotices = %v, want the news", result.ShownNotices)
	}

	if _, err := w.Send(sim.CompleteReactorTick("alice", due.AttemptID, result, now.Add(time.Second))); err != nil {
		t.Fatalf("CompleteReactorTick: %v", err)
	}
	left, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return len(world.Actors["alice"].Notices), nil
	}})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if left.(int) != 0 {
		t.Errorf("%d notices after the answered turn, want 0", left.(int))
	}
}
