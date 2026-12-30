package sim

import (
	"log"
	"maps"
	"time"
)

// traveler_mind.go — LLM-1549: a villager who is in another village thinks at home. The host
// sends his scene over the road, his home asks his own agent, and the host gets what he does
// (handlers/mind_road.go has the messages). This file has what the two worlds keep of it.
//
// Home: who may think (TravelerThinks). The other village can send anything, and each answer
// costs us a call to a model and shows something of our villager. So it is answered only for
// one of our own villagers, on an open trip, to the village that has him on a lease in this
// moment, and only so many times a day.
//
// Host: a guest whose mind does not answer (noteGuestMind). He stands quiet and is asked again
// at a slower and slower pace. After an hour he is called home, on the same way as when his
// home calls him (callHome). When it is the road that is shut, his lease ends long before.

const (
	// DefaultTravelerTurnsPerDay: a whole day has 30 to 80 calls in the trials of LLM-1637, and
	// a day on which something changes for him all the time about 200 (paceGuests).
	DefaultTravelerTurnsPerDay = 400
	// maxCallsPerTurn is how many calls belong to one turn. The harness of the host makes at
	// most 9 (handlers.DefaultIterationBudget and DefaultMaxObservationRounds).
	maxCallsPerTurn = 10

	// silentMind is how long his mind may be silent before he is called home.
	silentMind = time.Hour
	// silentGap: when no try was made for so long, the hour begins again. He slept, or he was
	// at work, and nobody knows if his mind was silent then. It is longer than guestNightPace.
	silentGap = 40 * time.Minute
	// The wait before the next try, which doubles with each failure.
	firstMindWait   = 30 * time.Second // as turnRetryDelay
	longestMindWait = 5 * time.Minute  // as DefaultVisitorPaceInterval
)

// MindRefusal is why a home does not answer for its villager. The word goes to the host.
type MindRefusal string

const (
	MindNotHere MindRefusal = "not_here" // no villager of ours whom this village has now
	MindNoTurns MindRefusal = "no_turns" // for today
	MindLater   MindRefusal = "later"    // his agent is busy
)

func (r MindRefusal) Error() string { return string(r) }

// travelerTurns counts the turns of one of our villagers who is away.
type travelerTurns struct {
	day   time.Time // the village date
	used  int
	turn  string // the last one, with its trip, and its calls
	calls int
}

// TravelerMind is one of our villagers who is away, as he thinks.
type TravelerMind struct {
	ID   ActorID
	Self *ActorSnapshot
	// Snap is our village, with him in it although he is away.
	Snap *Snapshot
	// Village is the name of the village where he is.
	Village string
}

// TravelerThinks reports whether the village that has one of our villagers may ask his mind,
// and returns him. turn is an id that the host chose for this turn of his. A turn that comes
// back after another one counts again. With look true it costs nothing and is not counted: the
// host only tells what his last tools said, or we look if he is still there. The error is a
// MindRefusal.
func TravelerThinks(village, trip, turn string, look bool, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		j := w.journeysNow(now)
		a := traveler(w.AwayActors, tripKey{village, trip})
		// A player has no mind of ours.
		if a == nil || !isAgentNPC(a) || a.LLMAgent == "" {
			return nil, MindNotHere
		}
		// The village that has him asks for his lease each minute. After a recall it gets none, so
		// this goes on for the rest of the last one. By then the fog has closed (guest_fog.go), and
		// before that he can say farewell.
		if at, ok := j.answered[trip]; !ok || longestSince(at, now) >= LeaseTime {
			return nil, MindNotHere
		}
		if !look {
			if err := w.countTravelerTurn(a, trip+" "+turn, now); err != nil {
				return nil, err
			}
		}
		self := snapshotActor(a, w.TickCounter, false)
		return TravelerMind{ID: a.ID, Self: self, Snap: w.Published().WithActor(a.ID, self), Village: a.Away.Trip.VillageName}, nil
	}}
}

// countTravelerTurn takes one call from what he may have today. The count is in memory: only
// we can start our engine again, and not the other village.
func (w *World) countTravelerTurn(a *Actor, turn string, now time.Time) error {
	j := w.journeysNow(now)
	c := j.turns[a.ID]
	if today := w.Published().LocalDateUTC; c == nil || !c.day.Equal(today) {
		c = &travelerTurns{day: today}
		j.turns[a.ID] = c
	}
	if c.turn == turn && c.calls > 0 {
		if c.calls >= maxCallsPerTurn {
			return MindNoTurns
		}
		c.calls++
		return nil
	}
	if c.used >= w.Settings.TravelerTurnsPerDay {
		return MindNoTurns
	}
	// He may share his agent with others here, and memory-api would silence all of them.
	if !checkAgentRateGate(w, a.LLMAgent, now) {
		return MindLater
	}
	recordAgentTick(w, a.LLMAgent, now)
	c.used++
	c.turn, c.calls = turn, 1
	if c.used == w.Settings.TravelerTurnsPerDay {
		log.Printf("sim/journey: %s in %s has used the last of %d turns for today", a.DisplayName, a.Away.Trip.VillageName, c.used)
	}
	return nil
}

// mindSilence is a guest whose mind did not answer the last time.
type mindSilence struct {
	since, last time.Time // the first and the last failure in a row
	until       time.Time // no try before
	wait        time.Duration
}

// noteGuestMind keeps how the mind of a guest did in the turn that has just ended.
func (w *World) noteGuestMind(a *Actor, result TickResult, now time.Time) {
	if !a.GuestIsVillager() {
		return
	}
	j, key := w.journeysNow(now), a.guestKey()
	s, silent := j.silent[key]
	switch {
	case result.ModelAnswered:
		if silent {
			log.Printf("sim/journey: the mind of %s answers again, after %s", a.DisplayName, now.Sub(s.since).Round(time.Second))
			delete(j.silent, key)
		}
		return
	case result.LLMErrorClass == "" || result.TerminalStatus == TickStatusShutdown:
		return // nobody asked it
	}
	// He did not get to think about where he is, so this turn does not slow down his pace
	// (guestPaceIsStale). The waits below are what holds him back.
	delete(a.StaleWake, WarrantKindGuestPace)
	maps.DeleteFunc(j.silent, func(_ tripKey, s mindSilence) bool { return now.Sub(s.last) >= silentGap })
	if s, silent = j.silent[key]; !silent {
		s = mindSilence{since: now, wait: firstMindWait}
		log.Printf("sim/journey: the mind of %s does not answer (%s)", a.DisplayName, result.LLMErrorClass)
	} else {
		s.wait = min(2*s.wait, longestMindWait)
	}
	s.last, s.until = now, now.Add(s.wait)
	j.silent[key] = s
	if now.Sub(s.since) >= silentMind {
		log.Printf("sim/journey: %s goes home: no word from his mind since %s", a.DisplayName, s.since.UTC().Format(time.DateTime))
		w.callHome(a, now)
	}
}

// guestMindWait is until when a guest is not woken because his mind is silent, or zero.
func (w *World) guestMindWait(a *Actor, now time.Time) time.Time {
	if !a.GuestIsVillager() {
		return time.Time{}
	}
	if s, ok := w.journeys.silent[a.guestKey()]; ok && now.Before(s.until) {
		return s.until
	}
	return time.Time{}
}

// tickLane is the queue for a turn of this actor. A guest has one of his own: his turns wait
// for another village, and the people who live here must not wait for it too.
func tickLane(w *World, a *Actor) TickLane {
	if a.GuestIsVillager() {
		return TickLaneGuest
	}
	return WarrantCycleLane(w, a.Warrants)
}
