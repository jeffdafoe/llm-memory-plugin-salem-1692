package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1530 — a player's private events reach only that player's sockets, and
// one the engine cannot place is dropped and raises an alarm.

const secretText = "SECRET words for one player"

// privateEvents is one of every event that is for one player only, for actorID.
func privateEvents(actorID sim.ActorID) map[string]sim.Event {
	now := time.Now().UTC()
	return map[string]sim.Event{
		"PCRelocatedToCommon":     &sim.PCRelocatedToCommon{ActorID: actorID, StructureID: "inn", Reason: "lodging_checkout", Text: secretText, At: now},
		"ObjectConditionNarrated": &sim.ObjectConditionNarrated{ActorID: actorID, ObjectID: "well", Text: secretText, At: now},
		"PCRepairNarrated":        &sim.PCRepairNarrated{ActorID: actorID, ObjectID: "well", Text: secretText, At: now},
		"StallConditionNarrated":  &sim.StallConditionNarrated{ActorID: actorID, StructureID: "inn", Text: secretText, At: now},
		"PCOmenNarrated":          &sim.PCOmenNarrated{ActorID: actorID, Text: secretText, At: now},
		"KnockUnansweredNarrated": &sim.KnockUnansweredNarrated{ActorID: actorID, StructureID: "inn", Text: secretText, At: now},
		"DoorNoteLeft":            &sim.DoorNoteLeft{ActorID: actorID, StructureID: "inn", Text: secretText, At: now},
		"CourtNewsNarrated":       &sim.CourtNewsNarrated{ActorID: actorID, Text: secretText, At: now},
		"GiftReceivedNarrated":    &sim.GiftReceivedNarrated{ActorID: actorID, Text: secretText, At: now},
		"PCNeedsChanged":          &sim.PCNeedsChanged{ActorID: actorID, Needs: map[sim.NeedKey]int{"hunger": 3}},
		"PCIdlePromptShown":       &sim.PCIdlePromptShown{ActorID: actorID, At: now},
		"PCIdlePromptCleared":     &sim.PCIdlePromptCleared{ActorID: actorID, At: now},
		// These two carry their own login; here they have none, so the hub must
		// find it the same way.
		"ClientTrigger": &sim.ClientTrigger{ActorID: actorID, Kind: "treeline_figure", Detail: json.RawMessage(`{"s":"` + secretText + `"}`)},
		"StoryChanged":  &sim.StoryChanged{ActorID: actorID, View: sim.StoryView{Prose: secretText}},
		"AttentionChanged": &sim.AttentionChanged{ActorID: actorID, View: sim.AttentionView{Lines: []sim.AttentionLineView{
			{Kind: sim.AttentionLetters, Title: secretText},
		}}},
		"CoordinatorChanged": &sim.CoordinatorChanged{ActorID: actorID},
	}
}

// broadcastEvents stay visible to every player, though each is about one.
func broadcastEvents(actorID sim.ActorID) map[string]sim.Event {
	now := time.Now().UTC()
	return map[string]sim.Event{
		"PCSleepStarted":         &sim.PCSleepStarted{ActorID: actorID, WakeAt: now, At: now},
		"PCSleepEnded":           &sim.PCSleepEnded{ActorID: actorID, Reason: "woke", At: now},
		"ActorArrivalNarrated":   &sim.ActorArrivalNarrated{ActorID: actorID, ActorName: "Bram", StructureID: "inn", Text: "Bram comes in.", At: now},
		"ActorDepartureNarrated": &sim.ActorDepartureNarrated{ActorID: actorID, ActorName: "Bram", StructureID: "inn", Text: "Bram leaves.", At: now},
		"ActorRepairNarrated":    &sim.ActorRepairNarrated{ActorID: actorID, ActorName: "Bram", StructureID: "inn", Text: "Bram mends it.", At: now},
		"DoorNotePinned":         &sim.DoorNotePinned{StructureID: "inn", HasNote: true},
	}
}

// onWorld runs fn on the world goroutine, where Hub.Handle runs.
func onWorld(t *testing.T, w *sim.World, fn func(*sim.World)) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		fn(world)
		return nil, nil
	}}); err != nil {
		t.Fatalf("world command: %v", err)
	}
}

func TestPrivateFrames_ReachOnlyTheirPlayer(t *testing.T) {
	w := triggerWorld(t) // bram is alice's, cara is bob's
	hub := NewHub(sentinelTranslator)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go hub.Run(ctx)
	srv := NewServer(w, loginAuth{})
	srv.SetEventsHub(hub)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	alice := map[string]*websocket.Conn{"alice socket 1": dialEventsAs(t, ts, "alice"), "alice socket 2": dialEventsAs(t, ts, "alice")}
	bob := dialEventsAs(t, ts, "bob")
	waitConnected(t, hub, 3)

	// Each event is followed by a sentinel that everyone gets, so a socket that
	// must get nothing is known to have got nothing.
	send := func(evt sim.Event) {
		onWorld(t, w, func(world *sim.World) {
			hub.Handle(world, evt)
			hub.Handle(world, nil)
		})
	}
	got := func(conn *websocket.Conn) int {
		n := 0
		for _, typ := range framesUntilSentinel(t, conn) {
			if typ != "hello" {
				n++
			}
		}
		return n
	}
	for name, evt := range privateEvents("bram") {
		send(evt)
		for who, conn := range alice {
			if n := got(conn); n != 1 {
				t.Errorf("%s: %s got %d frames, want 1", name, who, n)
			}
		}
		if n := got(bob); n != 0 {
			t.Errorf("%s: bob got %d frames of alice's, want 0", name, n)
		}
	}
	for name, evt := range broadcastEvents("bram") {
		send(evt)
		for who, conn := range alice {
			if n := got(conn); n != 1 {
				t.Errorf("%s: %s got %d frames, want 1", name, who, n)
			}
		}
		if n := got(bob); n != 1 {
			t.Errorf("%s: bob got %d frames, want 1 (it is for everyone)", name, n)
		}
	}
	if n := hub.Stats().FramesUndeliverable; n != 0 {
		t.Errorf("frames_undeliverable = %d, want 0", n)
	}
}

// With no player to send it to, the frame goes nowhere, and the drop shows in
// the alarm, the log and the counter, none of which hold the private text.
func TestPrivateFrame_NoPlayerIsDroppedAndRecorded(t *testing.T) {
	w := triggerWorld(t)
	onWorld(t, w, func(world *sim.World) {
		world.Actors["nologin"] = &sim.Actor{ID: "nologin", DisplayName: "Nobody", Kind: sim.KindPC}
	})
	var logs lockedLog
	before := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(before) })

	for actorID, reason := range map[sim.ActorID]string{"gone": "no such actor", "nologin": "the actor has no login", "": "the event names no actor"} {
		for name, evt := range privateEvents(actorID) {
			hub := NewHub(TranslateEvent) // Run is not started: a frame let through stays queued
			logs.reset()
			onWorld(t, w, func(world *sim.World) { hub.Handle(world, evt) })

			if n := len(hub.broadcast); n != 0 {
				t.Errorf("%s for %q: %d frames queued, want 0", name, actorID, n)
			}
			if n := hub.Stats().FramesUndeliverable; n != 1 {
				t.Errorf("%s for %q: frames_undeliverable = %d, want 1", name, actorID, n)
			}
			alarm, ok := undeliverableAlarmOf(&Server{hub: hub}, time.Now().UTC())
			if !ok {
				t.Errorf("%s for %q: no alarm", name, actorID)
				continue
			}
			if alarm.Consecutive != 1 || !strings.Contains(alarm.Detail, reason) {
				t.Errorf("%s for %q: alarm = %+v, want one drop with reason %q", name, actorID, alarm, reason)
			}
			if !strings.Contains(logs.text(), reason) {
				t.Errorf("%s for %q: log = %q, want the reason %q", name, actorID, logs.text(), reason)
			}
			raised, _ := json.Marshal(alarm)
			if strings.Contains(string(raised), "SECRET") || strings.Contains(logs.text(), "SECRET") {
				t.Errorf("%s for %q: the private text is in the alarm or the log", name, actorID)
			}
		}
	}
}

// The player is known and simply has no socket open: normal, so no alarm.
func TestPrivateFrame_PlayerNotConnectedIsNoAlarm(t *testing.T) {
	w := triggerWorld(t)
	hub := NewHub(TranslateEvent)
	onWorld(t, w, func(world *sim.World) { hub.Handle(world, privateEvents("bram")["GiftReceivedNarrated"]) })
	if f, ok := queuedFrame(hub); !ok || f.target != "alice" {
		t.Errorf("queued=%v target=%q, want alice", ok, f.target)
	}
	if a, ok := undeliverableAlarmOf(&Server{hub: hub}, time.Now().UTC()); ok {
		t.Errorf("alarm fired for a player who is offline: %+v", a)
	}
}

func undeliverableAlarmOf(s *Server, now time.Time) (Alarm, bool) {
	for _, a := range s.evaluateAlarms(now) {
		if a.Kind == alarmKindPrivateEventUndeliverable {
			return a, true
		}
	}
	return Alarm{}, false
}

func TestUndeliverableAlarm_CountsARunAndClearsAfterTheWindow(t *testing.T) {
	hub := NewHub(dropTranslator)
	s := &Server{hub: hub}
	first := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	if _, ok := undeliverableAlarmOf(s, first); ok {
		t.Fatal("alarm fired before any drop")
	}
	frame := onlyFor("gone", WireFrame{Type: "pc_needs_changed"})
	hub.undeliverable.record(first, frame, "no such actor")
	last := first.Add(40 * time.Minute)
	hub.undeliverable.record(last, frame, "no such actor")

	a, ok := undeliverableAlarmOf(s, last.Add(undeliverableAlarmWindow-time.Second))
	if !ok || a.Consecutive != 2 || !a.Since.Equal(first) {
		t.Errorf("inside the window: alarm = %+v ok=%v, want 2 drops since %v", a, ok, first)
	}
	if _, ok := undeliverableAlarmOf(s, last.Add(undeliverableAlarmWindow)); ok {
		t.Error("the alarm still fires an hour after the last drop")
	}

	// A drop exactly one window later starts a new run; the total keeps counting.
	again := last.Add(undeliverableAlarmWindow)
	hub.undeliverable.record(again, frame, "no such actor")
	a, ok = undeliverableAlarmOf(s, again)
	if !ok || a.Consecutive != 1 || !a.Since.Equal(again) {
		t.Errorf("new run: alarm = %+v ok=%v, want 1 drop since %v", a, ok, again)
	}
	if n := hub.Stats().FramesUndeliverable; n != 3 {
		t.Errorf("frames_undeliverable = %d, want 3", n)
	}
}

// A private room_event reaches the hub as private whoever built it: the hub reads
// the payload, so a new event needs no marking of its own. A public one does not.
func TestRoomEvent_PayloadDecidesWhoGetsIt(t *testing.T) {
	w := triggerWorld(t)
	for _, tc := range []struct {
		name       string
		data       any
		target     string
		wantQueued bool
		wantTarget string
	}{
		{"private", roomEventWireDTO{ActorID: "bram", Kind: "new_kind", Private: true}, "", true, "alice"},
		{"private, as a pointer", &roomEventWireDTO{ActorID: "bram", Kind: "new_kind", Private: true}, "", true, "alice"},
		{"private, wrong target on the frame", roomEventWireDTO{ActorID: "bram", Kind: "new_kind", Private: true}, "bob", true, "alice"},
		{"private, no player", roomEventWireDTO{ActorID: "gone", Kind: "new_kind", Private: true}, "", false, ""},
		{"public", roomEventWireDTO{ActorID: "bram", Kind: "new_kind"}, "", true, ""},
	} {
		hub := NewHub(func(sim.Event) (WireFrame, bool) {
			return WireFrame{Type: "room_event", Target: tc.target, Data: tc.data}, true
		})
		onWorld(t, w, func(world *sim.World) { hub.Handle(world, nil) })
		f, queued := queuedFrame(hub)
		if queued != tc.wantQueued || f.target != tc.wantTarget {
			t.Errorf("%s: queued=%v target=%q, want %v %q", tc.name, queued, f.target, tc.wantQueued, tc.wantTarget)
		}
	}
}

// The login stamped on the event wins over the actor's: it is the engine that
// stamps it, from the player at emit time.
func TestPrivateFrame_StampedLoginWins(t *testing.T) {
	w := triggerWorld(t)
	for name, evt := range map[string]sim.Event{
		"ClientTrigger": &sim.ClientTrigger{ActorID: "cara", Login: "alice", Kind: "treeline_figure"},
		"StoryChanged":  &sim.StoryChanged{ActorID: "cara", Login: "alice"},
	} {
		hub := NewHub(TranslateEvent)
		onWorld(t, w, func(world *sim.World) { hub.Handle(world, evt) })
		if f, ok := queuedFrame(hub); !ok || f.target != "alice" {
			t.Errorf("%s: queued=%v target=%q, want alice", name, ok, f.target)
		}
	}
}

// lockedLog captures the process-wide log. Locked, because another goroutine may
// log while the test reads.
type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf.Reset()
}

func (l *lockedLog) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// queuedFrame takes a frame from a hub whose Run is not started, without waiting.
func queuedFrame(h *Hub) (hubFrame, bool) {
	select {
	case f := <-h.broadcast:
		return f, true
	default:
		return hubFrame{}, false
	}
}
