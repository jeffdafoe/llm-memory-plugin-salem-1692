package sim

import (
	"log"
	"time"
)

// journey_leave.go — LLM-1638: this village leaves its coordinator. Before the link ends, everybody
// who is between two villages goes home. The steps of the link are in villagelink/leave.go.
//
// From the moment in which the world hears of it (SetCoordinator) nobody sets out (JourneyTo) and
// nobody comes in (roomForGuest), also not somebody who waits at the door already. Then the engine
// runs CallEverybodyHome every few seconds until it says that all is done:
//
//   - Our own people are called home, and come as always: with the word of the host, or without it
//     as soon as they cannot be active there any more (mayTakeBack). It is never done before the
//     last of them is home, however long that takes.
//   - Guests are called home too, and go in the fog. One who is held is sent off at once, because
//     nobody will let him go on. After guestsGoBy nobody is asked any more.
//   - The homes of the guests should hear what they have with them. For that it waits until
//     guestsGoBy, and not longer. A home that did not hear it has him back with what it was told last.
//
// A new start of the engine begins the 15 minutes of mayTakeBack again, because what this village
// has allowed is in memory only. Nothing else has to be remembered: whoever was called is called
// again.

// guestsGoBy is how long after the beginning the last guest is sent off, and nobody waits for the
// word of a home any more.
const guestsGoBy = 20 * time.Minute

// leavingCoordinator is on while the village leaves.
type leavingCoordinator struct {
	on bool
	// first is when this process heard of it, by the steady clock. The time in the file is only
	// that of the wall, and somebody can set that one back.
	first time.Time
}

// SetCoordinator is the command with which the link says which coordinator it is now, "" for none,
// and whether the village leaves it. The engine also runs it before the world runs.
func SetCoordinator(address string, leaving bool, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if w.Settings.CoordinatorAddress != address {
			w.closeVisitsForGood()
		}
		w.Settings.CoordinatorAddress = address
		switch {
		case !leaving:
			w.leaving = leavingCoordinator{}
		case !w.leaving.on:
			w.leaving = leavingCoordinator{on: true, first: now}
		}
		return nil, nil
	}}
}

// closeVisitsForGood ends what the homes of the guests who have left have not heard: what they had with
// them, and the days of their visits. Those villages were at another coordinator. Whoever comes with
// their ids at the next one would get all of it, and they themselves will not hear it any more.
func (w *World) closeVisitsForGood() {
	for _, a := range w.AwayActors {
		if a.Guest == nil || !a.isAway(AwayLeft) {
			continue
		}
		a.Away.Settled = true
		if len(a.Visits) > 0 {
			a.Visits = nil
		}
	}
}

// CallEverybodyHome calls home whoever is between two villages, and returns true when nobody is any
// more and nothing is waited for. since is when the village began to leave. It can run any number of
// times.
func CallEverybodyHome(since, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if !w.leaving.on {
			w.leaving = leavingCoordinator{on: true, first: now}
		}
		w.journeysNow(now)
		late := longestSince(since, now) >= guestsGoBy || longestSince(w.leaving.first, now) >= guestsGoBy
		var travelers []ActorID
		for id, a := range w.AwayActors {
			if a.trip() != nil {
				travelers = append(travelers, id)
			}
		}
		for _, id := range travelers {
			if _, err := BringBack(id, now).Fn(w); err != nil {
				log.Printf("sim/journey: %s cannot be called home: %v", id, err) // he is away on a journey
			}
		}
		for _, a := range w.sortedGuests() {
			switch {
			case late || a.isAway(AwayHeld):
				w.sendGuestOff(a, false, now)
			default:
				w.callHome(a, now)
			}
		}
		done := len(w.sortedGuests()) == 0
		open := w.roadsPassable()
		for _, a := range w.AwayActors {
			switch {
			case a.trip() != nil:
				done = false
			case late || a.Guest == nil || a.Guest.NeverHere() || !a.isAway(AwayLeft) || a.Away.Settled:
			case open[a.Guest.VillageID] || longestSince(a.Away.Since, now) < guestsGoBy:
				// One who left long ago, and whose home was never heard of again, is not waited for.
				done = false
			}
		}
		return done, nil
	}}
}

// LeavingUntil is when a village that leaves is done at the latest, as far as one can say now. A new
// start of the engine makes it later. Any goroutine may ask.
func (w *World) LeavingUntil(since time.Time) time.Time {
	until := since.Add(guestsGoBy)
	if s := w.Published(); s != nil {
		for _, p := range s.Away {
			if p.Status == AwayTraveling && p.Trip != nil && p.BackBy.After(until) {
				until = p.BackBy
			}
		}
	}
	return until.Round(0).UTC()
}
