package sim

import (
	"fmt"
	"log"
	"time"
)

// travel_end.go — LLM-1551: a villager comes home from another village in any case.
//
// After his nights he goes by himself: his prompt tells him so on the last morning
// (guest_visit.go). If he does not, the host calls him home some hours later. If the host does
// not do that, his home does. And if he never came in, he is not waited for.

const (
	// stayMargin is how long after daybreak of his last morning a guest may still be here. In
	// the trials they left within half an hour.
	stayMargin = 4 * time.Hour
	// overdueMargin is the same for his home. The other village can have other hours of the day.
	overdueMargin = 12 * time.Hour
)

// endLongStays calls each guest home who stays on after his last morning. A guest without the
// dates of his visit goes when nobody can have asked for so many nights. Players go when they
// like.
func (w *World) endLongStays(now time.Time) {
	for _, a := range w.Actors {
		if !a.GuestIsVillager() || a.Guest.Visit.Since.IsZero() {
			continue
		}
		leaves := a.Guest.Visit.LeavesOn
		if leaves.IsZero() {
			leaves = a.Guest.Visit.Since.Add((MaxGuestNights + 1) * 24 * time.Hour)
		}
		if _, going := w.journeys.leaving[a.guestKey()]; !going && now.Sub(leaves) >= stayMargin {
			log.Printf("sim/travel: %s meant to leave at %s and is called home", a.DisplayName, leaves.Format(time.DateTime))
			w.callHome(a, now)
		}
	}
}

// callOverdueHome calls our own villagers home who are away for longer than they said.
func (w *World) callOverdueHome(now time.Time) {
	for _, a := range w.AwayActors {
		t := a.trip()
		if t == nil || !isAgentNPC(a) || t.Nights < 1 || w.journeys.recalled[t.ID] {
			continue
		}
		if now.Sub(guestLeavesOn(w, a.Away.Since, t.Nights)) >= overdueMargin {
			log.Printf("sim/travel: %s should be back from %s and is called home", a.DisplayName, t.VillageName)
			w.journeysNow(now).recalled[t.ID] = true
		}
	}
}

// neverLetIn reports whether one of our villagers set out and the other village has not even
// asked for him (journey_lease), for so long that no word is on its way any more: the road has
// closed behind him. Without this he would be nowhere until SilentHost.
func (w *World) neverLetIn(a *Actor, now time.Time) bool {
	return isAgentNPC(a) && a.visitOn(a.Away.Trip.ID) < 0 && now.Sub(a.Away.Since) >= HomeWait
}

// tellRefused tells a villager who is home again why the other village did not take him.
func (w *World) tellRefused(a *Actor, village, reason string, now time.Time) {
	why := "they would not let you in"
	switch reason {
	case RefusedFull, RefusedToday:
		why = "they had no room for one more guest"
	case RefusedTooMuch:
		why = "you brought more than a guest may bring there"
	case RefusedLeaving:
		why = "they were taking in nobody from the road any more"
	}
	w.turnBack(a, fmt.Sprintf("You set out for %s, but %s, and you came home again.", village, why), now)
}
