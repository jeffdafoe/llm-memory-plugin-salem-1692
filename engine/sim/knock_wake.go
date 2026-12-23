package sim

import (
	"log"
	"time"
)

// knock_wake.go — LLM-18. A player's knock at a house that lets rooms wakes the
// keeper who sleeps inside, so that a late guest can still get a bed.
//
// The knock does not end the sleep, it interrupts it. The keeper gets up and comes
// to the door, but the house stays shut: he is not there for the day's trade, and
// nobody else walks in (tendingState). When the guest is dealt with he goes back to
// bed, at any hour, and sleeps until the time he would have woken anyway. All of
// that hangs on Actor.KnockWake, which is set here and lives until the sleep really
// ends (wakeNPC). While it stands a second knock wakes nobody: one waking for each
// keeper in one sleep, so that a player cannot keep him awake.
//
// The save knows nothing of it. A keeper who is up for a knock is written down as
// the sleeper he was (SavedRest), so an engine restart puts him back to bed, with
// the house shut, and only the memory that he was woken is lost.

const (
	// knockWakeLimit is the longest a knock keeps a keeper out of bed, counted from
	// the waking. Later knockers get what is left of it, and not a new one.
	knockWakeLimit = 20 * time.Minute

	// knockWakeSilence is how long he waits at the door for somebody who says
	// nothing. It is longer than an offer of payment stands (PayLedgerTTLDefault), so
	// the silence while one waits for its answer does not send him to bed.
	knockWakeSilence = 5 * time.Minute
)

// KnockWake is a sleep that a knock has interrupted. It is never changed once made,
// so the copies of an actor may share it.
type KnockWake struct {
	// Structure and Room are where he slept, and where he goes back to bed.
	Structure StructureID
	Room      RoomID
	// Guest is who knocked.
	Guest ActorID
	// At is when the knock woke him, Until when the sleep would have ended.
	At    time.Time
	Until time.Time
}

// UpForKnock is the knock that has a out of bed now, or nil: nobody knocked, or he
// is asleep again.
func (a *Actor) UpForKnock() *KnockWake {
	if a == nil || a.SleepingUntil != nil {
		return nil
	}
	return a.KnockWake
}

// SavedRest is what a checkpoint writes down of an actor's rest.
type SavedRest struct {
	State         ActorState
	SleepingUntil *time.Time
	BreakUntil    *time.Time
	Room          RoomID
}

// SavedRest returns the rest to write down for a. For a keeper who is up for a knock it
// is the sleep he goes back to: loaded as an ordinary waking, it would open the house in
// the middle of the night, and a keeper who sleeps by day would not get back to bed at
// all (his bed hours are over). A break goes, as it does at every bed-down.
func (a *Actor) SavedRest() SavedRest {
	if kw := a.UpForKnock(); kw != nil && a.InsideStructureID == kw.Structure {
		until := kw.Until
		return SavedRest{State: StateSleeping, SleepingUntil: &until, Room: kw.Room}
	}
	return SavedRest{State: a.State, SleepingUntil: a.SleepingUntil, BreakUntil: a.BreakUntil, Room: a.InsideRoomID}
}

// tendingState is a's state for the question whether his house is open: a keeper who
// is up only for a knock counts as asleep. He talks to whoever is at the door, but
// he has not opened.
func tendingState(a *Actor) ActorState {
	if a.UpForKnock() != nil {
		return StateSleeping
	}
	return a.State
}

// TendingState is tendingState over a published snapshot.
func (a *ActorSnapshot) TendingState() ActorState {
	if a.UpForKnock != nil {
		return StateSleeping
	}
	return a.State
}

// structureLetsRooms reports whether the structure has a private bedroom to let.
func structureLetsRooms(w *World, structureID StructureID) bool {
	s := w.Structures[structureID]
	if s == nil {
		return false
	}
	for _, r := range s.Rooms {
		if r != nil && r.Kind == RoomKindPrivate {
			return true
		}
	}
	return false
}

// keeperKnockWakes returns the keeper whom a player's knock at structureID would
// wake, or nil. The house is a walk-in business that is shut and that lets rooms (a
// home, the mill and a workshop stay silent), and the keeper sleeps inside it and has
// not been woken in this sleep.
//
// MUST be called from inside a Command.Fn.
func keeperKnockWakes(w *World, structureID StructureID) *Actor {
	vobj, _, ok := villageObjectForStructure(w, structureID)
	if !ok || !structureLetsRooms(w, structureID) || !businessLocked(w, structureID, vobj) {
		return nil
	}
	for _, id := range insideAssociatedActors(w, structureID) {
		a := w.Actors[id]
		if isAgentNPC(a) && actorIsEstablishmentKeeper(a, structureID) && a.SleepingUntil != nil && a.KnockWake == nil {
			return a
		}
	}
	return nil
}

// knockWouldBeAnswered reports whether a player who knocks at structureID now gets an
// answer: somebody is up inside, or the knock would wake the keeper. The knock and the
// note at the door (LeaveDoorNote) both go by it, so a player is never told that
// somebody is in and also that nobody answers.
func knockWouldBeAnswered(w *World, structureID StructureID) bool {
	return len(receptiveKnockReceivers(w, structureID)) > 0 || keeperKnockWakes(w, structureID) != nil
}

// wakeKeeperForKnock gets the keeper of structureID out of bed for guest's knock, if
// it wakes one, and reports whether it did. A keeper whose sleep is over already, and
// who only waits for the wake sweep to notice, gets up for the day.
func wakeKeeperForKnock(w *World, structureID StructureID, guest ActorID, now time.Time) bool {
	a := keeperKnockWakes(w, structureID)
	if a == nil {
		return false
	}
	kw := &KnockWake{Structure: structureID, Room: a.InsideRoomID, Guest: guest, At: now, Until: *a.SleepingUntil}
	if sleepIsOver(w, a, kw, now) {
		wakeNPC(w, a, now)
	} else {
		getUp(w, a, kw, now)
		log.Printf("sim/knock_wake: %s woken by a knock at %s (sleep runs until %s)", a.ID, structureID, kw.Until.Format(time.RFC3339))
	}
	return true
}

// sleepIsOver reports whether the sleep that a knock interrupted would have ended by
// now: its time is up, his working day has begun, or a promised job has him up.
func sleepIsOver(w *World, a *Actor, kw *KnockWake, now time.Time) bool {
	return !now.Before(kw.Until) || actorOnShift(w, a, localMinuteOfDay(w, now)) || upForPromisedJob(w, a, now) != nil
}

// sleepWaitsHere reports whether a was woken by a knock, stands in the house where he
// slept, and would still be asleep without it: his bed waits for him there, whatever the
// hour.
func sleepWaitsHere(w *World, a *Actor, now time.Time) bool {
	kw := a.UpForKnock()
	return kw != nil && a.InsideStructureID == kw.Structure && !sleepIsOver(w, a, kw, now)
}

// attendsKnock reports whether a who is up for a knock is still busy with it: a player
// is in his conversation, somebody has said or done something in it lately, and he has
// not been up too long.
func attendsKnock(w *World, a *Actor, now time.Time) bool {
	kw := a.UpForKnock()
	if kw == nil || !now.Before(kw.At.Add(knockWakeLimit)) || !actorInActiveHuddle(w, a) {
		return false
	}
	h := w.Huddles[a.CurrentHuddleID]
	if !now.Before(h.LastActivityAt.Add(knockWakeSilence)) {
		return false
	}
	for id := range h.Members {
		if other := w.Actors[id]; other != nil && other.Kind == KindPC {
			return true
		}
	}
	return false
}
