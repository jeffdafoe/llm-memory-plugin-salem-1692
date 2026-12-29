package sim

import (
	"errors"
	"fmt"
	"log"
	"time"
)

// labor_booking.go — LLM-1352: a job agreed now that begins when the employer's shop
// next opens.
//
// Villagers agree aloud on work "come morning". Whoever makes the offer says which of
// the two it is, a job for now or one for the next opening (LaborStart), and the engine
// works the opening out from the employer's posted hours, so the model never names a
// clock time. The offer carries it as LaborOffer.StartsAt, and an accept ahead of that
// time makes the offer `booked`: nobody walks, no mirror is set, and the worker lives as
// he would without it.
//
// The ledger sweep takes it from there (tendBookedOffer). At the opening it sends the
// worker to the shop, and from then on the offer is an ordinary en_route one, with its
// wait for the owner and its void. A booking therefore always ends by itself.

// LaborStart is when an offered job begins.
type LaborStart string

const (
	// LaborStartNow: the job begins with the accept.
	LaborStartNow LaborStart = "now"
	// LaborStartNextOpening: it begins when the employer's workplace next opens.
	LaborStartNextOpening LaborStart = "next_opening"
)

// NextOpening is the next instant after now at which a shop with the posted hours
// [start, end) opens, as a UTC instant. ok is false for a shop that never shuts (the hours
// cover the whole day) and so never opens anew. Built from the calendar date, not by adding 24 hours, so the hour
// stays right across a daylight-saving change (see shiftEndInstant).
func NextOpening(start, end int, now time.Time, loc *time.Location) (time.Time, bool) {
	if (end-start)%(24*60) == 0 || now.IsZero() {
		return time.Time{}, false
	}
	if loc == nil {
		loc = time.UTC
	}
	local := now.In(loc)
	opens := time.Date(local.Year(), local.Month(), local.Day(), start/60, start%60, 0, 0, loc)
	if !opens.After(now) {
		opens = time.Date(local.Year(), local.Month(), local.Day()+1, start/60, start%60, 0, 0, loc)
	}
	return opens.UTC(), true
}

// LaborStartProse names the moment a booked job begins, in village time: "tomorrow at 9
// in the morning". "" for a job that begins at once (a zero startsAt).
func LaborStartProse(startsAt, now time.Time, loc *time.Location) string {
	if startsAt.IsZero() || now.IsZero() {
		return ""
	}
	if loc == nil {
		loc = time.UTC
	}
	s, n := startsAt.In(loc), now.In(loc)
	clock := ClockHourProse(s.Hour()*60 + s.Minute())
	// Whole calendar days apart, counted in UTC so a clock change cannot shift it.
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	switch days := int(day(s).Sub(day(n)) / (24 * time.Hour)); days {
	case 0:
		return "today at " + clock
	case 1:
		return "tomorrow at " + clock
	case -1:
		return "yesterday at " + clock
	default:
		return "on " + s.Weekday().String() + " at " + clock
	}
}

// BookingCrowdsNow reports whether a worker promised from startsAt has no room left
// before it for another job: even the shortest one would run into it, begun after the
// longest wait for its owner when mayWait. Shared by the
// seek-work producer and perception, so that nobody is sent looking for work he would
// have to refuse.
func BookingCrowdsNow(startsAt, now time.Time, mayWait bool) bool {
	until := now.Add(MinLaborDurationMinutes * time.Minute)
	if mayWait {
		until = until.Add(LaborEnRouteWaitDefault)
	}
	return !startsAt.IsZero() && until.After(startsAt)
}

// DefaultLaborBookingWakeLead is how long before a promised job its worker gets up, when
// labor_booking_wake_lead_minutes is not set (LLM-1414).
const DefaultLaborBookingWakeLead = 30 * time.Minute

// PromisedJobUpFor returns the promised job that workerID must be out of bed for at now, or
// nil (LLM-1414): from lead before its start until it is done, called off or lapsed. A
// worker who is held at the opening is still expected, and one who was sent or has begun
// before dawn is still inside the hours in which the bed sweep takes people. A job for now
// (no StartsAt) does not count.
//
// It takes the ledger and not the World because the Snapshot has one of the same type: the
// sleep gates and the go-home duty here, and perception's turn_in cue and duty steer, ask
// this one function.
func PromisedJobUpFor(ledger map[LaborID]*LaborOffer, workerID ActorID, now time.Time, lead time.Duration) *LaborOffer {
	var best *LaborOffer
	for _, o := range ledger {
		if o == nil || o.WorkerID != workerID || o.StartsAt.IsZero() || now.Before(o.StartsAt.Add(-lead)) {
			continue
		}
		switch o.State {
		case LaborStateBooked, LaborStateEnRoute, LaborStateWorking:
			if best == nil || o.ID < best.ID {
				best = o
			}
		}
	}
	return best
}

// upForPromisedJob is PromisedJobUpFor in the live world. The wake sweep and every way into
// bed ask it, so that the bed sweep, which runs right after the wake sweep, cannot undo the
// wake. The go-home duty asks it too, and leaves him where he is (shiftDutyTarget, LLM-1415).
// The lead is read at every call, so a live change of the setting counts from the next sweep.
// World-goroutine-only.
func upForPromisedJob(w *World, a *Actor, now time.Time) *LaborOffer {
	return PromisedJobUpFor(w.LaborLedger, a.ID, now, w.Settings.LaborBookingWakeLead)
}

// HireDueBefore returns a job that workerID has taken and that begins before by: one he was
// sent to, or one booked for an opening ahead of it. Nil when there is none. A task that
// runs until by would keep him from it (LLM-1498: a bake, which lasts until dusk). It takes
// the ledger for the reason PromisedJobUpFor does: perception asks it too. A booked job
// whose hour has passed counts until it begins or lapses (LLM-1522): its worker is expected.
func HireDueBefore(ledger map[LaborID]*LaborOffer, workerID ActorID, by time.Time) *LaborOffer {
	var best *LaborOffer
	for _, o := range ledger {
		if o == nil || o.WorkerID != workerID {
			continue
		}
		if o.State != LaborStateEnRoute && (o.State != LaborStateBooked || !o.StartsAt.Before(by)) {
			continue
		}
		if best == nil || o.ID < best.ID {
			best = o
		}
	}
	return best
}

// refuseTaskPastPromisedJob refuses a timed task of length takes that would still run when
// a job the worker has promised begins, or nil when there is no such job (LLM-1522).
// bookingHeld waits for a timed task to end, so the job would begin late. The town's repair
// and the wright's paid jobs ask it; their cues withhold the same tasks on HireDueBefore.
// World-goroutine-only.
func refuseTaskPastPromisedJob(w *World, worker *Actor, takes time.Duration, now time.Time) error {
	hire := HireDueBefore(w.LaborLedger, worker.ID, now.Add(takes))
	if hire == nil {
		return nil
	}
	employer := actorDisplayName(w, hire.EmployerID)
	if employer == "" {
		employer = "someone"
	}
	when := LaborStartProse(hire.StartsAt, now, w.Settings.Location)
	if !hire.StartsAt.After(now) {
		if when != "" {
			when = " " + when
		}
		return ModelFacingError{Msg: fmt.Sprintf(
			"you were to begin work for %s%s, and they expect you. Go to that job first.", employer, when)}
	}
	return ModelFacingError{Msg: fmt.Sprintf(
		"you have promised to begin work for %s %s, and this work takes about %s, so it would run past that. Keep your word to them first.",
		employer, when, HumanizeWorkDuration(int64(takes/time.Second)))}
}

// workerBooking returns the job workerID has promised and not begun, or nil. The mints
// allow one at a time; the lowest LaborID wins if more ever appear, for determinism.
// World-goroutine-only.
func workerBooking(w *World, workerID ActorID) *LaborOffer {
	var best *LaborOffer
	for _, o := range w.LaborLedger {
		if o == nil || o.State != LaborStateBooked || o.WorkerID != workerID {
			continue
		}
		if best == nil || o.ID < best.ID {
			best = o
		}
	}
	return best
}

// nextShopOpening is the next opening of the employer's workplace after at. ok is false
// for an employer with no workplace (a visitor, a villager without a trade) and for one
// whose hours never open anew: there is no later moment for the two to meet.
func nextShopOpening(w *World, employer *Actor, at time.Time) (time.Time, bool) {
	if !LaborHoldsWorker(employer.WorkStructureID) {
		return time.Time{}, false
	}
	start, end, ok := effectiveShiftWindow(w, employer)
	if !ok {
		return time.Time{}, false
	}
	return NextOpening(start, end, at, w.Settings.Location)
}

// ownerAwayFromShutPost reports whether the employer keeps a workplace, is not at it, and
// it is shut. A job for now has nowhere to happen then (LLM-1203). The sim side of
// perception's awayFromShutPost, clause for clause; like it, it is false when the hours
// cannot be resolved.
func ownerAwayFromShutPost(w *World, employer *Actor, at time.Time) bool {
	ws := employer.WorkStructureID
	if !LaborHoldsWorker(ws) || actorAtWorkpost(w, employer, ws) {
		return false
	}
	if ClosedForDay(employer, at) {
		return true
	}
	if employer.OpenUntil != nil && employer.OpenUntil.After(at) {
		return false
	}
	start, end, ok := effectiveShiftWindow(w, employer)
	return ok && !minuteInShiftWindow(start, end, localMinuteOfDay(w, at))
}

// resolveLaborStart turns the start an offer names into the instant it begins: zero for
// now. It refuses a start this pair cannot keep, and says which one they can, worded for
// the caller (the worker in solicit_work, the employer in offer_work). World-goroutine-only.
func resolveLaborStart(w *World, verb string, worker, employer *Actor, callerIsWorker bool, start LaborStart, durationMin int, at time.Time) (time.Time, error) {
	booking := workerBooking(w, worker.ID)
	switch start {
	case LaborStartNow:
		if ownerAwayFromShutPost(w, employer, at) {
			if callerIsWorker {
				return time.Time{}, fmt.Errorf(
					"%s's workplace is shut and they are away from it, so no work can begin now — offer it with starts \"next_opening\".",
					employer.DisplayName,
				)
			}
			return time.Time{}, errors.New(
				"your workplace is shut and you are away from it, so no work can begin now — offer it with starts \"next_opening\".",
			)
		}
		if booking == nil {
			return time.Time{}, nil
		}
		// Counted from the latest moment it can begin: a hand who is sent to the shop may
		// wait there for the owner first.
		until := at.Add(time.Duration(durationMin) * time.Minute)
		if ws := employer.WorkStructureID; LaborHoldsWorker(ws) && !(actorAtWorkpost(w, worker, ws) && actorAtWorkpost(w, employer, ws)) {
			until = until.Add(LaborEnRouteWaitDefault)
		}
		until = clampWorkingUntilToEmployerClose(w, employer, until, at)
		if !until.After(booking.StartsAt) {
			return time.Time{}, nil
		}
		when := LaborStartProse(booking.StartsAt, at, w.Settings.Location)
		if callerIsWorker {
			return time.Time{}, fmt.Errorf(
				"you have promised to begin work for %s %s, and this job would run into it — keep your word to them first.",
				actorDisplayName(w, booking.EmployerID), when,
			)
		}
		return time.Time{}, fmt.Errorf(
			"%s has promised to begin work elsewhere %s, and this job would run into it — ask someone else, or wait until that is done.",
			worker.DisplayName, when,
		)
	case LaborStartNextOpening:
		opens, ok := nextShopOpening(w, employer, at)
		if !ok {
			if callerIsWorker {
				return time.Time{}, fmt.Errorf(
					"%s keeps no workplace that opens, so there is nowhere to meet later — offer it with starts \"now\".",
					employer.DisplayName,
				)
			}
			return time.Time{}, errors.New("you keep no workplace that opens, so there is nowhere to meet later — offer it with starts \"now\".")
		}
		if booking != nil {
			when := LaborStartProse(booking.StartsAt, at, w.Settings.Location)
			if callerIsWorker {
				return time.Time{}, fmt.Errorf(
					"you have already promised to begin work for %s %s — do that job before you promise another.",
					actorDisplayName(w, booking.EmployerID), when,
				)
			}
			return time.Time{}, fmt.Errorf(
				"%s has already promised to begin work for someone %s — ask them again when that is done.",
				worker.DisplayName, when,
			)
		}
		return opens, nil
	default:
		return time.Time{}, fmt.Errorf("%s: starts must be \"now\" or \"next_opening\" (got %q)", verb, start)
	}
}

// laborAcceptStart settles at the accept when the job begins, because the offer may have
// stood for minutes: a shop can shut and an opening can pass meanwhile. It is still for
// later (booked), or it is for now, which must hold now. ok is false when neither does.
// World-goroutine-only.
func laborAcceptStart(w *World, offer *LaborOffer, worker, employer *Actor, at time.Time) (booked, ok bool) {
	if offer.StartsAt.After(at) {
		return true, workerBooking(w, worker.ID) == nil
	}
	_, err := resolveLaborStart(w, "accept_work", worker, employer, offer.EmployerInitiated(), LaborStartNow, offer.DurationMin, at)
	return false, err == nil
}

// bookingLatestStart is the last moment at which a booked worker is still sent to the
// shop: the shortest job must fit before closing time. Never sooner than the ordinary
// wait after the opening, for a shop with hours shorter than that, and never later than
// its closing.
func bookingLatestStart(w *World, worker, employer *Actor, startsAt time.Time) time.Time {
	latest := bookingLatestStartAt(w, employer, startsAt)
	// The shortest job must also be done before a guest goes home (LLM-1637).
	if g := worker.Guest; g != nil && !g.HasTimeForJob(latest, MinLaborDurationMinutes) {
		return g.Visit.LeavesOn.Add(-MinLaborDurationMinutes * time.Minute)
	}
	return latest
}

// bookingLatestStartAt is bookingLatestStart by the hours of the shop alone.
func bookingLatestStartAt(w *World, employer *Actor, startsAt time.Time) time.Time {
	latest := startsAt.Add(LaborEnRouteWaitDefault)
	_, end, ok := effectiveShiftWindow(w, employer)
	if !ok {
		return latest
	}
	closes := shiftEndInstant(w, startsAt, end)
	if last := closes.Add(-MinLaborDurationMinutes * time.Minute); last.After(latest) {
		return last
	}
	if closes.Before(latest) {
		return closes
	}
	return latest
}

// bookingHeld reports whether the worker cannot set out for his booked job just now: he
// sleeps, rests, eats, is walking, is in a pressing need, is on another job, or one of
// the two answers the court. The shift-duty producer spares a keeper in a red need the
// same way: he sees to it first. The sweep asks again within the minute.
func bookingHeld(w *World, worker, employer *Actor, now time.Time) bool {
	return actorAsleepAt(worker, now) ||
		worker.State == StateResting ||
		(worker.BreakUntil != nil && worker.BreakUntil.After(now)) ||
		worker.SourceActivity != nil ||
		worker.MoveIntent != nil ||
		anyNeedRedOrWorse(w, worker) ||
		workerHasLiveJob(w, worker.ID) ||
		answersCourt(w, worker, now) ||
		answersCourt(w, employer, now)
}

// tendBookedOffer moves one booked offer along: nothing before its time, then the worker
// is sent to the shop as at an ordinary accept, and it is voided when one of the two is
// gone or the day is too far on. World-goroutine-only.
func tendBookedOffer(w *World, offer *LaborOffer, now time.Time) {
	worker := w.Actors[offer.WorkerID]
	employer := w.Actors[offer.EmployerID]
	if worker == nil || employer == nil || !LaborHoldsWorker(employer.WorkStructureID) {
		lapseBooking(w, offer, unkeptBooking(w, offer), now)
		return
	}
	watchBooking(w, offer, now)
	if now.Before(offer.StartsAt) {
		return
	}
	if now.After(bookingLatestStart(w, worker, employer, offer.StartsAt)) {
		lapseBooking(w, offer, unkeptBooking(w, offer), now)
		return
	}
	if bookingHeld(w, worker, employer, now) {
		return
	}
	log.Printf("sim/labor: booked offer %d is due (starts_at=%s) — sending worker %s to employer %s", offer.ID, offer.StartsAt.Format(time.RFC3339), offer.WorkerID, offer.EmployerID)
	// The 30 minutes run from here, not from the opening: the worker may wake after it.
	offer.State = LaborStateEnRoute
	offer.EnRouteDeadline = clampWorkingUntilToEmployerClose(w, employer, now.Add(LaborEnRouteWaitDefault), now)
	// Already there: no arrival will follow to move the offer on.
	if atWorkplaceVicinity(w, worker, employer.WorkStructureID) {
		advanceEnRouteOffer(w, offer, now)
		return
	}
	sendWorkerToWorkplace(w, worker, employer, true, now)
}
