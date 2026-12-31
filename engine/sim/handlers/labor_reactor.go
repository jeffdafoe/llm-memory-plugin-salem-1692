package handlers

import (
	"log"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// labor_reactor.go — LLM-187. The LaborOfferReceived subscriber that turns a
// labor offer into a reactor warrant on whoever must ANSWER it, the labor analog
// of pay_with_item_reactor.go's handlePayOfferReceivedWarrants.
//
// Why it exists: a mint inserts a pending LaborOffer (labor_commands.go) but the
// offer alone does not wake the other party. The decision section and the
// accept_work/decline_work tool gate are both correct — buildLaborOffersForMe
// scans the ledger and gateTools advertises the tools when a pending offer
// stands — but they only take effect on a tick that party actually takes.
// Without a warrant they are woken only incidentally (e.g. the other speaks
// again, firing the speech reactor), so an offer made into a lull goes unseen
// and expires at LaborLedgerTTLDefault (3 min). Live trace: hud-e8a494cc… —
// Anne Walker solicited twice, Prudence Ward never ticked during either window,
// accept_work never fired, the hire was wholly confabulated. events_labor.go
// documented this subscriber from the start ("a later subscriber stamps the
// employer's warrant"); it was never built.
//
// Since LLM-346 the offer may be minted from either side, so the warrant lands on
// the RESPONDER rather than always on the employer. The failure it guards against
// is identical in the new direction: Prudence asks Lewis to lend a hand, Lewis
// never ticks, and her offer expires against a worker standing at her door.

// handleLaborOfferReceivedWarrants is the LaborOfferReceived subscriber. Stamps
// LaborOfferWarrantReason on the RESPONDER — the party who did not mint the offer
// — so their next reactor tick perceives the pending offer and decides
// accept_work / decline_work. That is the employer on a solicit_work and the
// worker on an offer_work (LLM-346); the initiator needs no wake, they just
// acted. The warrant's DedupDiscriminator is uint64(LaborID), so a duplicate
// registration (or a future restart re-stamp) dedupes cleanly against this stamp.
func handleLaborOfferReceivedWarrants(w *sim.World, evt sim.Event) {
	offer, ok := evt.(*sim.LaborOfferReceived)
	if !ok {
		return
	}
	stampLaborOffer(w, offer, 0, offer.EventID(), offer.RootEventID(), offer.At)
}

// handleTaskDoneLaborOffer wakes the employer again when the worker who offered to work
// for him has finished the timed task that kept the job from beginning (LLM-1498).
// accept_work was refused meanwhile, or not shown, and the first wake is spent, so without
// this the offer would run out though it is good again. It listens to the cancelled task
// too: one that landed nothing also leaves the worker free. A task longer than the offer's
// 3 minutes outlives it, and then nobody is woken.
func handleTaskDoneLaborOffer(w *sim.World, evt sim.Event) {
	var workerID sim.ActorID
	var at time.Time
	switch e := evt.(type) {
	case *sim.SourceActivityCompleted:
		if e.Continues {
			return // another drink or bite follows: still busy (LLM-1694)
		}
		workerID, at = e.ActorID, e.At
	case *sim.SourceActivityCancelled:
		workerID, at = e.ActorID, e.At
	default:
		return
	}
	o := sim.PendingOfferFreedByTask(w, workerID, at)
	if o == nil {
		return
	}
	// Not taken up yet: the turn that the first wake brings will see him free.
	if employer := w.Actors[o.EmployerID]; employer != nil {
		for _, m := range employer.Warrants {
			if r, ok := m.Reason.(sim.LaborOfferWarrantReason); ok && r.LaborID == o.ID {
				return
			}
		}
	}
	// The offer as it was first told, with the event that freed it: that is the new wake's
	// dedup key, because the first wake's key is spent.
	again := &sim.LaborOfferReceived{
		LaborID: o.ID, WorkerID: o.WorkerID, EmployerID: o.EmployerID, InitiatedBy: o.InitiatedBy,
		Reward: o.Reward, RewardItems: o.RewardItems, DurationMin: o.DurationMin, StartsAt: o.StartsAt,
		SceneID: o.SceneID, HuddleID: o.HuddleID, ExpiresAt: o.ExpiresAt, At: at,
	}
	stampLaborOffer(w, again, evt.EventID(), evt.EventID(), evt.RootEventID(), at)
}

// stampLaborOffer puts the offer to its responder as a warrant, caused by the given event.
// taskDone is LaborOfferWarrantReason.TaskDone: zero for the first wake.
func stampLaborOffer(w *sim.World, offer *sim.LaborOfferReceived, taskDone, eventID, rootID sim.EventID, at time.Time) {
	responderID := offer.Responder()
	initiatorID := offer.InitiatedBy
	if initiatorID == "" {
		initiatorID = offer.WorkerID // legacy solicit-shaped event
	}
	if responderID == "" {
		return
	}
	responder, ok := w.Actors[responderID]
	if !ok || responder == nil {
		return
	}
	if responder.Kind != sim.KindNPCStateful && responder.Kind != sim.KindNPCShared {
		// PC or decorative responder. PCs don't deliberate via the reactor
		// (a player hiring or taking a job acts through the UI surface), and a
		// decorative actor can't deliberate at all. Defensive skip, mirroring the
		// pay reactor's non-NPC-seller skip.
		return
	}

	now := time.Now().UTC()
	meta := sim.WarrantMeta{
		TriggerActorID: initiatorID,
		Force:          false,
		Reason: sim.LaborOfferWarrantReason{
			LaborID:     offer.LaborID,
			Worker:      offer.WorkerID,
			Employer:    offer.EmployerID,
			InitiatedBy: initiatorID,
			Reward:      offer.Reward,
			RewardItems: offer.RewardItems,
			DurationMin: offer.DurationMin,
			ExpiresAt:   offer.ExpiresAt,
			TaskDone:    taskDone,
		},
		SourceEventID: eventID,
		RootEventID:   rootID,
		SourceActorID: initiatorID,
		HuddleID:      offer.HuddleID,
		SceneID:       offer.SceneID,
		OccurredAt:    at,
	}
	if _, err := sim.StampWarrant(responderID, meta, now).Fn(w); err != nil {
		log.Printf(
			"handlers: labor-reactor StampWarrant for responder %q (labor %d, event %d): %v",
			responderID, offer.LaborID, eventID, err,
		)
	}
}

// RegisterLaborHandlers wires the labor event subscribers into the world:
// the LLM-187 offer wake (handleLaborOfferReceivedWarrants), its second wake when the
// worker's timed task is over (handleTaskDoneLaborOffer, LLM-1498), the LLM-498
// settle beat (handleLaborSettledWarrants, labor_settle_reactor.go) and its
// LLM-1014 unpaid twin (handleLaborUnpaidNotices, same file), which records a
// change notice rather than stamping a warrant.
// Separate from RegisterLaborFamily (which registers the solicit_work /
// accept_work / decline_work TOOLS in the command registry) — this registers
// the world-event SUBSCRIBERS, the same split as RegisterPayWithItemHandlers vs
// the pay command registration. Must run on the world goroutine — call before
// World.Run or from inside a Command.Fn.
//
// Idempotency: registering twice would invoke each subscriber twice per event,
// but tryStampWarrant's source-aware dedup catches the duplicates —
// (WarrantKindLaborOffer, LaborID) and (WarrantKindLaborSettled, LaborID) are
// the keys, identical both times, so the second stamp is dropped at the
// open-cycle dedup gate. The unpaid notice dedups per party and LaborID while
// the notice is pending (sim.RecordLaborUnpaidNotices), which covers a second
// registration; it does not cover a replay after the notice was acknowledged or
// aged out.
func RegisterLaborHandlers(w *sim.World) {
	if w == nil {
		panic("handlers: RegisterLaborHandlers requires a non-nil world")
	}
	w.Subscribe(sim.SubscriberFunc(handleLaborOfferReceivedWarrants))
	w.Subscribe(sim.SubscriberFunc(handleTaskDoneLaborOffer))
	w.Subscribe(sim.SubscriberFunc(handleLaborSettledWarrants))
	w.Subscribe(sim.SubscriberFunc(handleLaborUnpaidNotices))
	w.Subscribe(sim.SubscriberFunc(handleLaborLapseNotices))
}
