package sim

import (
	"sort"
	"time"
)

// labor_arrival.go — LLM-229. The ActorArrived subscriber that starts a hired
// worker's work window once they (and the owner) are at the employer's
// workplace.
//
// AcceptWork flips an off-site hire to LaborStateEnRoute and walks the worker to
// the employer's post instead of starting the work in place (labor_commands.go).
// The work window must not start until the worker is actually AT the post WITH
// the owner present — a worker never enters an establishment ahead of its owner.
// Two arrivals drive the flip to Working:
//
//   - the WORKER arrives at the workplace: if the owner is already there, start
//     the job; if not, wait at the loiter pin (EnRouteWaiting) for the owner.
//   - the OWNER arrives at their own workplace: pull in any workers of theirs
//     who were waiting at the loiter — send each inside, which fires another
//     worker-arrival that starts the job.
//
// A worker who arrives at the loiter pin of an interior shop with the owner
// present is sent inside first (sendWorkerToWorkplace → enter); it is the SECOND
// arrival (now inside) that starts the job. For a doorless stall the staff pin
// IS the post, so the first arrival with the owner present starts it.
//
// The bounded-wait backstop (labor_settle.go) voids an EnRoute offer that never
// reaches this flip — a walk deadlock, or an owner who never shows — past its
// EnRouteDeadline, so nothing here needs a timeout of its own.

// handleLaborArrivalOnArrival is the ActorArrived subscriber that advances an
// EnRoute labor offer toward Working (LLM-229). It reacts to two arrivals: the
// worker reaching the workplace, and the employer reaching their own post (which
// releases workers waiting on them). Non-labor arrivals fall through cheaply (an
// empty ledger, or an arriver who holds no EnRoute offer as worker or employer).
// Runs on the world goroutine — w.emit dispatches subscribers synchronously, and
// the walk this issues emits only ActorMoveStarted (the resulting ActorArrived
// fires on a later locomotion tick, so there is no re-entrant arrival cascade).
func handleLaborArrivalOnArrival(w *World, evt Event) {
	arr, ok := evt.(*ActorArrived)
	if !ok {
		return
	}
	if len(w.LaborLedger) == 0 {
		return
	}
	// Either party of a booked job, wherever they went: what is told of it if it lapses
	// follows from who came to the shop (labor_lapse.go).
	for _, o := range w.LaborLedger {
		if o != nil && !o.StartsAt.IsZero() && (o.State == LaborStateBooked || o.State == LaborStateEnRoute) &&
			(o.WorkerID == arr.ActorID || o.EmployerID == arr.ActorID) {
			watchBooking(w, o, arr.At)
		}
	}
	// The arriver as WORKER: their own relocation reached a destination.
	if offer := workerEnRouteOffer(w, arr.ActorID); offer != nil {
		advanceEnRouteOffer(w, offer, arr.At)
	}
	// The arriver as EMPLOYER: reaching their own post releases workers who were
	// waiting at the loiter for them to show. LaborID order so the pull-in (and
	// any resulting speech / action-log beat) is deterministic, not map-ordered.
	for _, offer := range employerEnRouteOffers(w, arr.ActorID) {
		advanceEnRouteOffer(w, offer, arr.At)
	}
}

// advanceEnRouteOffer moves one EnRoute offer forward given the current
// positions of its worker and employer: start the work window when the worker is
// at the post with the owner present; send the worker in when the owner is
// present but the worker is still outside; otherwise record that the worker came
// and found the owner out (EnRouteWaiting, perception phrasing). Safe to call on either
// party's arrival, and a no-op once the offer has left EnRoute.
// World-goroutine-only.
func advanceEnRouteOffer(w *World, offer *LaborOffer, at time.Time) {
	if offer.State != LaborStateEnRoute {
		return
	}
	worker := w.Actors[offer.WorkerID]
	employer := w.Actors[offer.EmployerID]
	if worker == nil || employer == nil {
		return // a vanished party — the bounded-wait backstop voids the offer
	}
	ws := employer.WorkStructureID
	if ws == "" {
		return // no post to reach — the backstop voids it
	}
	// Everything below is gated on the worker having actually REACHED the
	// workplace (atWorkplaceVicinity). This matters because advanceEnRouteOffer
	// runs on the EMPLOYER's arrival too, across all their en-route offers: a
	// worker still walking across town must not be pulled early or restarted —
	// they fall through untouched and their OWN arrival handles them.
	ownerPresent := actorAtWorkpost(w, employer, ws)
	switch {
	case !atWorkplaceVicinity(w, worker, ws):
		// The worker is not at the workplace: still on his way, or gone again after
		// he found the owner out. EnRouteWaiting stays as it is on purpose — it is
		// the record that he was there, and perception checks where he is now
		// (LLM-1358).
		return
	case ownerPresent && actorAtWorkpost(w, worker, ws):
		// The pay was agreed the day before or earlier, and may be gone: then a booked job
		// does not begin, rather than go unpaid after hours of work (LLM-1352). A job for
		// now was checked at the accept, minutes ago.
		if !offer.StartsAt.IsZero() && !employerCanCoverLaborReward(w, employer, offer) {
			lapseBooking(w, offer, BookingLapse{Outcome: BookingOwnerCannotPay, Payment: formatPayment(w.ItemKinds, offer.Reward, offer.RewardItems)}, at)
			return
		}
		// Worker at the post with the owner present — the work begins.
		startLaborWork(w, offer, worker, employer, at)
	case ownerPresent:
		// The owner is here and the worker has reached the loiter of an interior
		// shop (not yet inside) — send them in. The enter-arrival that follows
		// starts the job. Re-issuing to a worker already walking in is a
		// MoveToStructure no-op (its same-structure destination guard), so a
		// repeat employer arrival can't churn the walk.
		offer.EnRouteWaiting = false
		sendWorkerToWorkplace(w, worker, employer, false, at)
	default:
		// Owner absent and the worker is at the workplace. Record that he came and
		// found the owner out; the self-state line reads it. What keeps him from
		// going in ahead of the owner is workerHiredAt, not this branch.
		offer.EnRouteWaiting = true
	}
}

// handleLaborWalkInStopped is the ActorMoveStopped subscriber that sends a hired
// worker back to the wait spot when the shop refuses his walk in (LLM-1405).
//
// The owner's arrival calls a waiting worker in (advanceEnRouteOffer). If she
// leaves before he is inside, workerHiredAt no longer admits him to an owner-only
// shop, and the locomotion ticker stops his walk at the next step with
// MoveStoppedInvalidated, somewhere between the wait spot and the door. Nothing
// else moves him, and her next arrival calls in only a worker at the wait spot, so
// without this the job sat until the deadline voided it. Walking him back to the
// spot puts him where her next arrival finds him, and his own arrival there records
// the wait again (EnRouteWaiting). The new walk survives the stop because the
// ticker clears only the intent that stopped (clearStoppedMoveIntent).
//
// Only that refusal is answered: the owner-only gate turned him away because the
// owner is not at her post (ownerAwayRefusedWalkIn). Any other reason the walk in
// became invalid (the shop shut, the shop removed) would refuse him again or leave
// no spot to wait at, and every other stop (blocked, unreachable, a cancel) is left
// to the en-route deadline, as before. A stop whose walk a subscriber that ran
// earlier in this emit already replaced is not his current walk, and is left alone.
// World-goroutine-only.
func handleLaborWalkInStopped(w *World, evt Event) {
	st, ok := evt.(*ActorMoveStopped)
	if !ok || st.Reason != MoveStoppedInvalidated || len(w.LaborLedger) == 0 {
		return
	}
	dest := st.Destination
	if dest.Kind != MoveDestinationStructureEnter || dest.StructureID == nil {
		return
	}
	offer := workerEnRouteOffer(w, st.ActorID)
	if offer == nil {
		return
	}
	worker := w.Actors[offer.WorkerID]
	employer := w.Actors[offer.EmployerID]
	if worker == nil || employer == nil {
		return
	}
	if worker.MoveIntent == nil || worker.MoveIntent.AttemptID != st.MovementAttemptID {
		return
	}
	ws := employer.WorkStructureID
	if ws == "" || *dest.StructureID != ws || !ownerAwayRefusedWalkIn(w, worker, employer, ws, st.At) {
		return
	}
	// The owner is away, so sendWorkerToWorkplace walks him to the wait spot, not in.
	sendWorkerToWorkplace(w, worker, employer, false, st.At)
}

// ownerAwayRefusedWalkIn reports whether the owner-only gate of the employer's
// workplace refuses the worker because the owner is away: the workplace stands, it
// admits members only, he is not one, and the owner is not at her post (with her
// there, workerHiredAt would admit him). The same checks as the StructureEnter leg
// of resolvePathTarget. World-goroutine-only.
func ownerAwayRefusedWalkIn(w *World, worker, employer *Actor, ws StructureID, at time.Time) bool {
	if actorAtWorkpost(w, employer, ws) {
		return false
	}
	if _, ok := w.Structures[ws]; !ok {
		return false
	}
	vobj, _, ok := villageObjectForStructure(w, ws)
	if !ok {
		return false
	}
	return effectiveEntryPolicy(w, ws, vobj, at) == EntryPolicyOwner && !structureMembershipAllows(w, worker, ws, at)
}

// atWorkplaceVicinity reports whether the worker has reached the employer's
// workplace — inside it, at its staff pin, or standing at its outdoor loiter pin
// (the wait spot). Distinct from actorAtWorkpost, which for an interior shop
// requires being INSIDE: a worker waiting at the door for the owner is at the
// vicinity but not yet at the post. World-goroutine-only.
func atWorkplaceVicinity(w *World, a *Actor, ws StructureID) bool {
	// Indoors, the building he is in decides: the pin may lie within reach of a tile
	// inside the building next door (LLM-1358). Outdoors, the pin decides, for a
	// shop with a door and for a doorless stall, whose pin is also its post.
	if a.InsideStructureID != "" {
		return a.InsideStructureID == ws
	}
	pin, ok := effectiveLoiterTile(w, ws)
	if !ok {
		return false
	}
	return a.Pos.Chebyshev(pin) <= LoiterAttributionTiles
}

// workerEnRouteOffer returns workerID's EnRoute offer, or nil. At most one live
// job per worker (workerHasLiveJob gates accept), so the first match wins.
// World-goroutine-only.
func workerEnRouteOffer(w *World, workerID ActorID) *LaborOffer {
	for _, o := range w.LaborLedger {
		if o != nil && o.State == LaborStateEnRoute && o.WorkerID == workerID {
			return o
		}
	}
	return nil
}

// employerEnRouteOffers returns employerID's EnRoute offers, sorted by LaborID so
// releasing waiting workers on the employer's arrival is deterministic (an
// employer can have several — John Ellis hired two). Nil when none.
// World-goroutine-only.
func employerEnRouteOffers(w *World, employerID ActorID) []*LaborOffer {
	var ids []LaborID
	for id, o := range w.LaborLedger {
		if o != nil && o.State == LaborStateEnRoute && o.EmployerID == employerID {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]*LaborOffer, 0, len(ids))
	for _, id := range ids {
		out = append(out, w.LaborLedger[id])
	}
	return out
}

// RegisterLaborArrivalSubscriber wires the LLM-229 en-route → working arrival
// subscriber, and the LLM-1405 subscriber that walks a refused worker back to the
// wait spot. Call before World.Run or from inside a Command (world-goroutine-
// safe). Mirrors RegisterGatherTargetSubscriber — another ActorArrived subscriber.
func RegisterLaborArrivalSubscriber(w *World) {
	if w == nil {
		panic("sim: RegisterLaborArrivalSubscriber requires a non-nil world")
	}
	w.Subscribe(SubscriberFunc(handleLaborArrivalOnArrival))
	w.Subscribe(SubscriberFunc(handleLaborWalkInStopped))
}
