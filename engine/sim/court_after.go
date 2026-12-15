package sim

import (
	"log"
	"slices"
	"time"
)

// court_after.go — LLM-1327 and LLM-1332, the minutes after the Magistrate has left. The
// people who were there may stay and talk it over: meanwhile nothing calls them to work or
// home, as while the court sat (answersCourt).
//
// It also keeps the room from starting to talk all at once. Ten people who all get a turn
// at the moment he goes would all speak at the same time. So his going gives nobody a
// turn (courtQuiets). Each of them gets one here, one after the other, and a line said
// meanwhile asks one person to answer, not everybody (SpeechListeners).
//
// When the talk is over, they are let go, again one after the other. Speaking ends a
// villager's turn, so somebody who says goodbye has no step left to walk with. On any
// other day the next wake for work sends them off. Here that wake is silent, so without an
// end to the silence they would say goodbye and then stand there. Letting somebody go
// gives them a turn and nothing more: the engine walks nobody, and they choose.
//
// World.courtAfter is in memory only. After an engine restart everybody is an ordinary
// villager again.

const (
	// courtPartingGap is the time between two turns with the news that he has left. A turn
	// takes a few seconds, and a player needs the rest to read what was said.
	courtPartingGap = 15 * time.Second
	// courtLeavingGap is the time between two who are let go, so that they do not walk out
	// as one crowd.
	courtLeavingGap = 10 * time.Second
	// courtLastFarewell is how long the room stays as it is after the last one was let go:
	// while they walk out, their going gives nobody a turn (courtQuiets).
	courtLastFarewell = time.Minute
)

// courtAfter is the time after a court (World.courtAfter); nil when there is none.
type courtAfter struct {
	At StructureID
	// Until is when letting them go begins at the latest, also in the middle of a talk.
	Until time.Time
	// Ends is when the whole state goes, once nobody is held any more: at Until, or
	// courtLastFarewell after the last one was let go.
	Ends time.Time
	// Held is who was there when he left, has not gone since and has not been let go.
	// Nothing calls them away. Free is who has been let go and is still there.
	Held map[ActorID]struct{}
	Free map[ActorID]struct{}
	// Order is in which order they get their turns, both with the news and to go.
	Order []ActorID
	// Queue is who still gets a turn with the news that he has left.
	Queue []ActorID
	// NextAt is the earliest time for the next turn, with the news or to go.
	NextAt time.Time
	// QuietSince is the last line said in the room, or the last turn with the news.
	QuietSince time.Time
	// Spoke is which players have said something since he left.
	Spoke map[ActorID]struct{}
	// Leaving: the talk is over, and they are being let go.
	Leaving bool
}

// beginCourtAfter starts the time after the court c. Those whom its matters concern get
// the first turns, then the others by id. MUST be called from inside a Command.Fn,
// before he is taken out of the room.
func beginCourtAfter(w *World, c *courtRoom, now time.Time) {
	until := now.Add(courtPace(&w.Settings).Linger)
	after := &courtAfter{
		At: c.At, Until: until, Ends: until, NextAt: now, QuietSince: now,
		Held: map[ActorID]struct{}{}, Free: map[ActorID]struct{}{}, Spoke: map[ActorID]struct{}{},
	}
	for id := range w.actorsByStructure[c.At] {
		a := w.Actors[id]
		if a == nil || !isAgentNPC(a) || actorAsleepAt(a, now) || audienceRoomScope(w, a) != 0 {
			continue
		}
		if here, _ := courtWhere(a, c.At); !here {
			continue
		}
		after.Held[id] = struct{}{}
		after.Order = append(after.Order, id)
	}
	slices.Sort(after.Order)
	rank := map[ActorID]int{} // -1 goes before everybody else's 0
	for _, id := range c.Cases {
		if m := w.CourtCases[id]; m != nil {
			for _, who := range courtRecipients(m) {
				rank[who] = -1
			}
		}
	}
	slices.SortStableFunc(after.Order, func(a, b ActorID) int { return rank[a] - rank[b] })
	after.Queue = slices.Clone(after.Order)
	w.courtAfter = after
}

// forgetCourtAfter ends the time after the last court at once, because a new one opens.
// Turns that were still to come because of it are taken back, also when the time itself has
// just ended. MUST be called from inside a Command.Fn.
func forgetCourtAfter(w *World) {
	w.courtAfter = nil
	for _, a := range w.Actors {
		if a != nil {
			withdrawWakes(a, isAfterCourtWake)
		}
	}
}

// isAfterCourtWake reports whether m is a turn given out here: the news that he has left,
// or word that they are let go.
func isAfterCourtWake(m WarrantMeta) bool {
	r, ok := m.Reason.(CourtCallWarrantReason)
	return ok && (r.Left || r.Free)
}

// tendCourtAfter gives out the turns with the news, notes who has gone, and lets people
// go when the talk is over or the time is up. It runs on the familiar tick. MUST be called
// from inside a Command.Fn.
func tendCourtAfter(w *World, now time.Time) {
	after := w.courtAfter
	if after == nil {
		return
	}
	for _, group := range []map[ActorID]struct{}{after.Held, after.Free} {
		for id := range group {
			a := w.Actors[id]
			if a == nil {
				delete(group, id)
				continue
			}
			if here, _ := courtWhere(a, after.At); !here || actorAsleepAt(a, now) {
				// A turn on the road would only stop them, and to a sleeper it would come
				// when they wake, long after the court.
				delete(group, id)
				withdrawWakes(a, isAfterCourtWake)
			}
		}
	}
	if w.Structures[after.At] == nil || (len(after.Held) == 0 && !now.Before(after.Ends)) {
		w.courtAfter = nil
		log.Printf("sim/court_after: the time after the court is over")
		return
	}
	if !after.Leaving {
		timeUp := !now.Before(after.Until)
		if timeUp || courtTalkIsOver(w, after, now) {
			// When the time is up, somebody can still be waiting for the news. The turn that
			// lets them go tells them.
			after.Leaving = true
			log.Printf("sim/court_after: letting %d go, the time is up: %v", len(after.Held), timeUp)
		}
	}
	if after.Leaving {
		letOneGo(w, after, now)
		return
	}
	for len(after.Queue) > 0 && !now.Before(after.NextAt) {
		id := after.Queue[0]
		after.Queue = after.Queue[1:]
		if _, held := after.Held[id]; !held {
			continue
		}
		if tryStampWarrant(w, w.Actors[id], WarrantMeta{
			TriggerActorID: id,
			Reason:         CourtCallWarrantReason{Over: true, Sat: true, Left: true},
		}, now) {
			after.NextAt = now.Add(courtPartingGap)
			after.QuietSince = now
		}
	}
}

// courtTalkIsOver reports whether there is nothing more to wait for: everybody has had a
// turn with the news, nobody is about to speak, and the room has been quiet for a while.
func courtTalkIsOver(w *World, after *courtAfter, now time.Time) bool {
	if len(after.Queue) > 0 || now.Before(after.NextAt) {
		return false
	}
	for id := range after.Held {
		if a := w.Actors[id]; a.TickInFlight || awaitsCourtTalk(a) {
			return false
		}
	}
	staleAfter := PCPresenceStaleAfter(w)
	pace := courtPace(&w.Settings)
	wait, people := pace.Quiet, 0
	for id := range w.actorsByStructure[after.At] {
		a := w.Actors[id]
		if a == nil || !colocatedConversational(a, now, staleAfter) || audienceRoomScope(w, a) != 0 {
			continue
		}
		if a.Kind != KindPC {
			if here, _ := courtWhere(a, after.At); here {
				people++
			}
			continue
		}
		people++
		// A player who takes part reads the answer and then types, and the engine cannot
		// see them type. So they get the time they have when the Magistrate calls on them.
		if _, spoke := after.Spoke[id]; spoke {
			wait = max(wait, pace.PlayerWait)
		}
	}
	// With nobody to talk to there is no talk to wait for.
	return people <= 1 || now.Sub(after.QuietSince) >= wait
}

// awaitsCourtTalk reports whether a has a turn to come that belongs to the talk: somebody
// has spoken to them, or they are about to hear that he has left.
func awaitsCourtTalk(a *Actor) bool {
	return hasNPCSpeechWarrant(a.Warrants) || hasPCSpeechWarrant(a.Warrants) || hasCourtWarrant(a.Warrants)
}

// letOneGo lets the next one go, if it is time: from now on their work and home call them
// as on any day, and they get a turn. Without that turn they would all wait for the wake
// for work, which comes once a minute for the whole village, and go in the same second. It
// is also the only turn for somebody whom no work calls. If it is lost it is not repeated:
// they are an ordinary villager all the same.
func letOneGo(w *World, after *courtAfter, now time.Time) {
	if now.Before(after.NextAt) {
		return
	}
	for _, id := range after.Order {
		if _, held := after.Held[id]; !held {
			continue
		}
		delete(after.Held, id)
		a := w.Actors[id]
		if !courtMayCall(a) {
			continue // a traveler: nothing was kept from them
		}
		after.Free[id] = struct{}{}
		tryStampWarrant(w, a, WarrantMeta{
			TriggerActorID: id,
			Reason:         CourtCallWarrantReason{Over: true, Sat: true, Free: true},
		}, now)
		after.NextAt = now.Add(courtLeavingGap)
		if end := now.Add(courtLastFarewell); end.After(after.Ends) {
			after.Ends = end
		}
		return
	}
}

// noteCourtAfterTurn: a turn of theirs starts for another reason, such as a word said to
// them. Its prompt tells them that he has left, so they need no turn for that.
func noteCourtAfterTurn(w *World, id ActorID, now time.Time) {
	after := w.courtAfter
	if after == nil || !slices.Contains(after.Queue, id) {
		return
	}
	after.Queue = slices.DeleteFunc(after.Queue, func(q ActorID) bool { return q == id })
	after.QuietSince = now
}

// noteCourtAfterSpeech: a line was said where the court was, so the talk goes on. Called
// where a line is spoken (SpeakTo).
//
// Once they are being let go, villagers say goodbye to each other, and that stops nothing:
// if each goodbye held the others for another minute, they would stand there as long as
// before. A player who speaks then has something to say, and those still there stay to
// hear it.
func noteCourtAfterSpeech(w *World, a *Actor, now time.Time) {
	if a == nil || !afterCourtHuddle(w, a.CurrentHuddleID) {
		return
	}
	after := w.courtAfter
	after.QuietSince = now
	if a.Kind == KindPC {
		after.Spoke[a.ID] = struct{}{}
		if now.Before(after.Until) {
			after.Leaving = false
		}
	}
}

// staysAfterCourt reports whether a was at the court when it ended and is still there.
// free: they have been let go, and their day calls them again.
func staysAfterCourt(w *World, a *Actor) (here, free bool) {
	after := w.courtAfter
	if after == nil || a == nil {
		return false, false
	}
	_, held := after.Held[a.ID]
	_, free = after.Free[a.ID]
	if !held && !free {
		return false, false
	}
	here, _ = courtWhere(a, after.At)
	return here, free
}

// afterCourtHuddle reports whether id is the conversation that goes on where the court was.
func afterCourtHuddle(w *World, id HuddleID) bool {
	if w.courtAfter == nil || id == "" {
		return false
	}
	h := w.Huddles[id]
	return h != nil && h.ConcludedAt == nil && h.StructureID == w.courtAfter.At
}
