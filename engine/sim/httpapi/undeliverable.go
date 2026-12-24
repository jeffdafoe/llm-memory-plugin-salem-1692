package httpapi

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// undeliverable.go — private frames with nobody to send them to (LLM-1530).
//
// A frame for one player goes only to the sockets of that player's login. When
// the hub cannot find the login it drops the frame, because the other choice is
// to show a private message to every player. That drop is always a bug, and the
// player who lost the message cannot see it, so it is logged, counted, and
// raised as the private_event_undeliverable alarm (alarms.go).
//
// A player who is known but has no open connection is NOT a drop: the frame has
// its login and simply matches no socket.

// undeliverableAlarmWindow is how long the alarm keeps firing after the last
// drop, and so also what separates one run of drops from the next. The same hour
// as sim.CommandPanicAlarmWindow, for the same reason: nothing stays visibly
// broken after the drop. The alarm prose says "an hour"; change it with this.
const undeliverableAlarmWindow = time.Hour

// loginOf returns the login of the player actorID, or "" and why there is none.
// World goroutine only: it reads live actors.
func loginOf(w *sim.World, actorID sim.ActorID) (login, reason string) {
	if w == nil {
		return "", "no world to look the actor up in"
	}
	if actorID == "" {
		return "", "the event names no actor"
	}
	a := w.Actors[actorID]
	if a == nil {
		return "", "no such actor"
	}
	if a.LoginUsername == "" {
		return "", "the actor has no login"
	}
	return a.LoginUsername, ""
}

// undeliverableHealth records the dropped private frames. The world goroutine
// writes it and umbilical handlers read it, hence the mutex. The zero value is
// ready to use.
type undeliverableHealth struct {
	mu   sync.Mutex
	snap undeliverableSnapshot
}

// undeliverableSnapshot is a copy of the record. count, firstAt and lastAt
// describe the current run (see undeliverableAlarmWindow); total counts every
// drop since the engine started.
type undeliverableSnapshot struct {
	total   uint64
	count   int
	firstAt time.Time
	lastAt  time.Time
	// last describes the latest drop. It never holds the frame's text.
	last string
}

// record notes one dropped frame, then logs it. In that order, so the alarm has
// the drop even if the log write is slow.
func (h *undeliverableHealth) record(now time.Time, frame WireFrame, reason string) {
	what := describePrivateFrame(frame) + ": " + reason
	h.note(now, what)
	log.Printf("httpapi: DROPPED private event, no player to send it to: %s", what)
}

func (h *undeliverableHealth) note(now time.Time, what string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.snap.count == 0 || now.Sub(h.snap.lastAt) >= undeliverableAlarmWindow {
		h.snap.count = 0
		h.snap.firstAt = now
	}
	h.snap.total++
	h.snap.count++
	h.snap.lastAt = now
	h.snap.last = what
}

func (h *undeliverableHealth) snapshot() undeliverableSnapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.snap
}

// describePrivateFrame names a frame by its type, its kind when it has one, and
// the actor it is for. Only these: the payload is private to the player, and the
// result goes into the log and the alarm.
func describePrivateFrame(frame WireFrame) string {
	kind := ""
	switch d := frame.Data.(type) {
	case roomEventWireDTO:
		kind = d.Kind
	case clientTriggerWireDTO:
		kind = d.Kind
	}
	if kind == "" {
		return fmt.Sprintf("%s for actor %q", frame.Type, frame.ForActor)
	}
	return fmt.Sprintf("%s (%s) for actor %q", frame.Type, kind, frame.ForActor)
}
