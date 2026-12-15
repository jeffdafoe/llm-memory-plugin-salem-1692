package sim

import (
	"log"
	"slices"
	"time"
)

// court_after.go — LLM-1327, the minutes after the Magistrate has left. The people who
// were there may stay and talk it over: for those minutes nothing calls them to work or
// home, as while the court sat (answersCourt).
//
// It also keeps the room from starting to talk all at once. Ten people who all get a turn
// at the moment he goes would all speak at the same time. So his going gives nobody a
// turn (courtQuiets). Each of them gets one here, one after the other, and a line said
// meanwhile asks one person to answer, not everybody (SpeechListeners).
//
// World.courtAfter is in memory only. After an engine restart everybody is an ordinary
// villager again.

// courtPartingGap is the time between two of those turns. A turn takes a few seconds, and
// a player needs the rest to read what was said.
const courtPartingGap = 15 * time.Second

// courtAfter is the time after a court (World.courtAfter); nil when there is none.
type courtAfter struct {
	At    StructureID
	Until time.Time
	// Stayed is who was there when he left and has not gone since.
	Stayed map[ActorID]struct{}
	// Queue is who still gets a turn with the news that he has left, NextAt when.
	Queue  []ActorID
	NextAt time.Time
}

// beginCourtAfter starts the time after the court c. Those whom its matters concern get
// the first turns, then the others by id. MUST be called from inside a Command.Fn,
// before he is taken out of the room.
func beginCourtAfter(w *World, c *courtRoom, now time.Time) {
	after := &courtAfter{At: c.At, Until: now.Add(courtPace(&w.Settings).Linger), Stayed: map[ActorID]struct{}{}, NextAt: now}
	for id := range w.actorsByStructure[c.At] {
		a := w.Actors[id]
		if a == nil || !isAgentNPC(a) || actorAsleepAt(a, now) || audienceRoomScope(w, a) != 0 {
			continue
		}
		if here, _ := courtWhere(a, c.At); !here {
			continue
		}
		after.Stayed[id] = struct{}{}
		after.Queue = append(after.Queue, id)
	}
	slices.Sort(after.Queue)
	rank := map[ActorID]int{} // -1 goes before everybody else's 0
	for _, id := range c.Cases {
		if m := w.CourtCases[id]; m != nil {
			for _, who := range courtRecipients(m) {
				rank[who] = -1
			}
		}
	}
	slices.SortStableFunc(after.Queue, func(a, b ActorID) int { return rank[a] - rank[b] })
	w.courtAfter = after
}

// tendCourtAfter gives out the turns, notes who has gone, and ends the time when it is up.
// Nobody is woken for that end: from then on their work and home call them as on any day.
// It runs on the familiar tick. MUST be called from inside a Command.Fn.
func tendCourtAfter(w *World, now time.Time) {
	after := w.courtAfter
	if after == nil {
		return
	}
	if !now.Before(after.Until) || w.Structures[after.At] == nil {
		w.courtAfter = nil
		log.Printf("sim/court_after: the time after the court is over")
		return
	}
	for id := range after.Stayed {
		a := w.Actors[id]
		if a == nil || actorAsleepAt(a, now) {
			delete(after.Stayed, id)
			continue
		}
		if here, _ := courtWhere(a, after.At); !here {
			delete(after.Stayed, id)
		}
	}
	for len(after.Queue) > 0 && !now.Before(after.NextAt) {
		id := after.Queue[0]
		after.Queue = after.Queue[1:]
		if _, stayed := after.Stayed[id]; !stayed {
			continue
		}
		if tryStampWarrant(w, w.Actors[id], WarrantMeta{
			TriggerActorID: id,
			Reason:         CourtCallWarrantReason{Over: true, Sat: true, Left: true},
		}, now) {
			after.NextAt = now.Add(courtPartingGap)
		}
	}
}

// noteCourtAfterTurn: a turn of theirs starts for another reason, such as a word said to
// them. Its prompt tells them that he has left, so they need no turn for that.
func noteCourtAfterTurn(w *World, id ActorID) {
	if after := w.courtAfter; after != nil {
		after.Queue = slices.DeleteFunc(after.Queue, func(q ActorID) bool { return q == id })
	}
}

// staysAfterCourt reports whether a was at the court when it ended and is still there.
func staysAfterCourt(w *World, a *Actor, now time.Time) bool {
	after := w.courtAfter
	if after == nil || a == nil || !now.Before(after.Until) {
		return false
	}
	if _, stayed := after.Stayed[a.ID]; !stayed {
		return false
	}
	here, _ := courtWhere(a, after.At)
	return here
}

// afterCourtHuddle reports whether id is the conversation that goes on where the court was.
func afterCourtHuddle(w *World, id HuddleID) bool {
	if w.courtAfter == nil || id == "" {
		return false
	}
	h := w.Huddles[id]
	return h != nil && h.ConcludedAt == nil && h.StructureID == w.courtAfter.At
}
