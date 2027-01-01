package sim

import (
	"errors"
	"fmt"
	"log"
	"time"
)

// watch_hut.go — LLM-1623. The night watch is played in the watch hut by the corn, by one
// player at a time. The game itself runs in the client alone; the engine only knows who is up
// in the hut. The client walks the player there and then posts /pc/watch-hut with a moment:
// play (they climb up, or begin another watch), over (the watch has ended) or down.
//
// Nobody is put out while a watch goes on. Who stays sitting there for WatchHutLinger after
// it has ended falls out (Jeff, 2027-01-01).
//
// As in an outhouse, the sim has the player at the foot of the ladder the whole time; only the
// clients draw them up there. The hold is transient: after a restart the hut is free, and the
// client of somebody who still plays takes it again with their next move.

// TagWatchHut is the per-instance tag that makes a placement a watch hut.
const TagWatchHut = "watch-hut"

// WatchHutLinger is how long a player may sit in the hut after their watch has ended.
const WatchHutLinger = time.Minute

var (
	// ErrNotWatchHut — the object is not tagged a watch hut.
	ErrNotWatchHut = errors.New("that is not a watch hut")
	// ErrWatchHutOutOfReach — the player is not at the ladder.
	ErrWatchHutOutOfReach = errors.New("You are not close enough to climb up.")
	// ErrWatchHutInUse — somebody else is up there.
	ErrWatchHutInUse = errors.New("Somebody is up there already, keeping watch.")
)

// WatchHutMove is what becomes of a player in a watch hut.
type WatchHutMove string

const (
	WatchHutUp   WatchHutMove = "up"
	WatchHutDown WatchHutMove = "down"
	WatchHutFell WatchHutMove = "fell"
)

// watchHutStay is one player's time in a hut. FallsAt is zero while a watch goes on. Outcome is
// what the last one brought.
type watchHutStay struct {
	ActorID ActorID
	FallsAt time.Time
	Outcome WatchOutcome
}

// WatchHutChanged is emitted when a player climbs up, climbs down or falls out. Wire-only.
type WatchHutChanged struct {
	EventBase
	ObjectID VillageObjectID
	ActorID  ActorID
	Move     WatchHutMove
	At       time.Time
}

func (WatchHutChanged) isSimEvent() {}

// WatchKept: a player's watch has come to its end, by the word of their client. No client hears
// of it; the player's story does.
type WatchKept struct {
	EventBase
	ActorID ActorID
	At      time.Time
}

func (WatchKept) isSimEvent() {}

// watchHutHolder gives who is up in a hut, or "". A player who walked away, lies in bed or has
// closed the page is not, whatever they last said.
func watchHutHolder(w *World, objectID VillageObjectID, now time.Time) ActorID {
	stay, ok := w.watchHutStays[objectID]
	if !ok {
		return ""
	}
	actor := w.Actors[stay.ActorID]
	if actor == nil || actor.SleepingUntil != nil || !atWatchHut(w, actor, objectID) || PCPresenceStale(actor.LastPCSeenAt, now, PCPresenceStaleAfter(w)) {
		return ""
	}
	return stay.ActorID
}

// endAbandonedWatchHutStays ends the stay of everybody who is no longer there, and tells the
// clients. Without it they would be up there again as soon as they came back. Runs with the
// presence sweep, every PCPresenceSweepInterval.
func endAbandonedWatchHutStays(w *World, now time.Time) {
	for id := range w.watchHutStays { // Go allows deleting from a map while ranging over it
		if watchHutHolder(w, id, now) == "" {
			leaveWatchHut(w, id, WatchHutDown, now)
		}
	}
}

// watchHutHolders gives every hut with somebody in it, nil when there is none.
func watchHutHolders(w *World, now time.Time) map[VillageObjectID]ActorID {
	var out map[VillageObjectID]ActorID
	for id := range w.watchHutStays {
		if who := watchHutHolder(w, id, now); who != "" {
			if out == nil {
				out = make(map[VillageObjectID]ActorID)
			}
			out[id] = who
		}
	}
	return out
}

func atWatchHut(w *World, actor *Actor, objectID VillageObjectID) bool {
	pin, ok := effectiveObjectLoiterTile(w, objectID)
	return ok && actor.InsideStructureID == "" && pin.Chebyshev(actor.Pos) <= LoiterAttributionTiles
}

// PlayInWatchHut puts a player up in the hut, or keeps them there for another watch.
func PlayInWatchHut(actorID ActorID, objectID VillageObjectID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		actor := w.Actors[actorID]
		if actor == nil {
			return nil, fmt.Errorf("PlayInWatchHut: actor %q not in world", actorID)
		}
		if obj := w.VillageObjects[objectID]; obj == nil || !obj.HasTag(TagWatchHut) {
			return nil, ErrNotWatchHut
		}
		if !atWatchHut(w, actor, objectID) {
			return nil, ErrWatchHutOutOfReach
		}
		holder := watchHutHolder(w, objectID, now)
		if holder != "" && holder != actorID {
			return nil, ErrWatchHutInUse
		}
		// The clients still draw somebody up there whose time ended without a word.
		if old, ok := w.watchHutStays[objectID]; ok && old.ActorID != actorID {
			leaveWatchHut(w, objectID, WatchHutDown, now)
		}
		// Two huts side by side: up in one, and no longer in the other.
		for id, stay := range w.watchHutStays {
			if id != objectID && stay.ActorID == actorID {
				leaveWatchHut(w, id, WatchHutDown, now)
			}
		}
		if w.watchHutStays == nil {
			w.watchHutStays = make(map[VillageObjectID]watchHutStay)
		}
		w.watchHutStays[objectID] = watchHutStay{ActorID: actorID}
		if holder == "" {
			w.emit(&WatchHutChanged{ObjectID: objectID, ActorID: actorID, Move: WatchHutUp, At: now})
		}
		return nil, nil
	}}
}

// EndWatchInHut notes that the player's watch is over: from now on they may sit there for
// WatchHutLinger. It answers with the WatchOutcome, for who says it a second time too: the
// first answer may have been lost. sheaves is how many are left, nil for a watch without the
// game (on a phone), which brings nothing. Nothing for somebody who is not up there.
func EndWatchInHut(actorID ActorID, objectID VillageObjectID, sheaves *int, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		stay, ok := w.watchHutStays[objectID]
		if !ok || stay.ActorID != actorID {
			return WatchOutcome{}, nil
		}
		if !stay.FallsAt.IsZero() {
			return stay.Outcome, nil
		}
		if hut, player := w.VillageObjects[objectID], w.Actors[actorID]; sheaves != nil && hut != nil && player != nil {
			stay.Outcome = settleWatch(w, hut, player, *sheaves, now)
		}
		stay.FallsAt = now.Add(WatchHutLinger)
		w.watchHutStays[objectID] = stay
		armWatchHutFall(w, objectID, stay)
		w.emit(&WatchKept{ActorID: actorID, At: now})
		return stay.Outcome, nil
	}}
}

// LeaveWatchHut lets the player climb down. Nothing for somebody who is not up there.
func LeaveWatchHut(actorID ActorID, objectID VillageObjectID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if stay, ok := w.watchHutStays[objectID]; ok && stay.ActorID == actorID {
			leaveWatchHut(w, objectID, WatchHutDown, now)
		}
		return nil, nil
	}}
}

func leaveWatchHut(w *World, objectID VillageObjectID, move WatchHutMove, now time.Time) {
	who := w.watchHutStays[objectID].ActorID
	delete(w.watchHutStays, objectID)
	w.emit(&WatchHutChanged{ObjectID: objectID, ActorID: who, Move: move, At: now})
}

// watchHutAfterFunc schedules a fall. time.AfterFunc in production; tests swap it.
var watchHutAfterFunc = func(d time.Duration, f func()) { time.AfterFunc(d, f) }

// armWatchHutFall starts the one-shot timer for a fall. The callback runs on a goroutine of
// its own, so it goes back to the world's through SendContext; LifecycleContext ends with the
// engine. MUST be called from inside a Command.Fn.
func armWatchHutFall(w *World, objectID VillageObjectID, stay watchHutStay) {
	watchHutAfterFunc(max(time.Until(stay.FallsAt), 0), func() {
		ctx := w.LifecycleContext()
		if ctx.Err() != nil {
			return
		}
		if _, err := w.SendContext(ctx, fallOutOfWatchHut(objectID, stay.ActorID, stay.FallsAt, time.Now().UTC())); err != nil && ctx.Err() == nil {
			log.Printf("sim/watch-hut: the fall of %s from %s failed: %v", stay.ActorID, objectID, err)
		}
	})
}

// fallOutOfWatchHut ends the stay that the timer was armed for. Nothing when the player has
// begun another watch since, or left. One who is no longer at the hut is only let go.
func fallOutOfWatchHut(objectID VillageObjectID, actorID ActorID, fallsAt, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		stay, ok := w.watchHutStays[objectID]
		if !ok || stay.ActorID != actorID || !stay.FallsAt.Equal(fallsAt) {
			return nil, nil
		}
		move := WatchHutFell
		if watchHutHolder(w, objectID, now) == "" {
			move = WatchHutDown
		}
		leaveWatchHut(w, objectID, move, now)
		return nil, nil
	}}
}
