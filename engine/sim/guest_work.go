package sim

import (
	"fmt"
	"time"
)

// guest_work.go — LLM-1637: a guest from another village may be hired for some hours.
//
// A guest who stays two nights has a whole day with nothing to do. In the trials the smith
// asked him to lend a hand, both agreed aloud, and no job came of it, because only a villager
// with the worker attribute can be hired. He does not get that attribute: it would also give
// him a shift, the town's repairs and the call to go from shop to shop for work. He can only
// say yes to somebody who has work, and ask whoever he is with.
//
// Only on a free day, so a visit of one night is as before, and only for work that is done
// before the morning on which he goes home.

// FreeDay reports whether this is a whole day of his visit: not the day on which he came,
// and not the one on which he goes home. False for somebody who is no guest, and for a guest
// without the dates of his visit.
func (g *GuestMark) FreeDay(now time.Time, loc *time.Location) bool {
	if g == nil || g.Visit.Since.IsZero() || g.Visit.LeavesOn.IsZero() {
		return false
	}
	if loc == nil {
		loc = time.UTC
	}
	date := func(t time.Time) string { return t.In(loc).Format(time.DateOnly) } // dates in this form sort
	today := date(now)
	return date(g.Visit.Since) < today && today < date(g.Visit.LeavesOn)
}

// HasTimeForJob reports whether a job would be done before he goes home. True for everybody
// who lives here.
func (g *GuestMark) HasTimeForJob(starts time.Time, minutes int) bool {
	return g == nil || g.Visit.LeavesOn.IsZero() || !starts.Add(time.Duration(minutes)*time.Minute).After(g.Visit.LeavesOn)
}

// endJobBeforeLeaving is the end of a job that begins now, and no later than the morning on
// which he goes home. The offer was checked for that, but it can be answered some minutes
// later, and a promised job can begin late. As when the shop shuts, he is paid in full.
func (g *GuestMark) endJobBeforeLeaving(until, now time.Time) time.Time {
	if g != nil && g.Visit.LeavesOn.After(now) && until.After(g.Visit.LeavesOn) {
		return g.Visit.LeavesOn
	}
	return until
}

// actorForHire reports whether somebody can work for pay here: a villager who is minded up as
// a worker, or a guest on a free day. A guest whom a player leads is not one.
func actorForHire(w *World, a *Actor, now time.Time) bool {
	return actorIsWorker(a) || a.GuestIsVillager() && a.Guest.FreeDay(now, w.Settings.Location)
}

// SubjectForHire is actorForHire on the snapshot.
func SubjectForHire(snap *Snapshot, a *ActorSnapshot) bool {
	return SubjectIsWorker(a) || a.GuestIsVillager() && a.Guest.FreeDay(snap.PublishedAt, snap.VillageLocation)
}

// guestLeavesBeforeJob is why a guest does not take a job that would keep him from his way
// home, worded for whoever made the call; nil when he has the time. startsAt is zero for a
// job that begins now, and then he may first wait at the shop for its owner.
func guestLeavesBeforeJob(w *World, worker *Actor, callerID ActorID, startsAt time.Time, durationMin int, now time.Time) error {
	if startsAt.IsZero() {
		startsAt = now.Add(LaborEnRouteWaitDefault)
	}
	if worker.Guest.HasTimeForJob(startsAt, durationMin) {
		return nil
	}
	leaves := LaborStartProse(worker.Guest.Visit.LeavesOn, now, w.Settings.Location)
	if worker.ID == callerID {
		return fmt.Errorf("you go home %s, and this job would not be done by then — offer only work that is.", leaves)
	}
	return fmt.Errorf("%s goes home %s, and this job would not be done by then — offer only work that is, or ask someone else.", worker.DisplayName, leaves)
}
