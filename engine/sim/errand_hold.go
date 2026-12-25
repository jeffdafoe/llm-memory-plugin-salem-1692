package sim

import "time"

// errand_hold.go — LLM-1380. The tests behind the cases in which perception leaves
// the restock cues ("## Restocking" and the forage sections) out of an NPC's prompt
// for a reason other than its stock: settled in the tavern for the evening (or
// walking in to an operator's party), a live summons, the court in session, and the
// degeneracy thinning. They live here, over the published Snapshot, so that
// perception.Build and the restock producer (restock_tick.go) read the SAME tests:
// a restock wake whose cue does not render is a wake loop, and two copies of these
// tests would drift. Pure over the snapshot, like the rest of perception.

// SummonCueRenderTTL is the read-time age cap on the target-side cue —
// defense in depth behind the errand machine's own clears (the errand TTL is
// 10 minutes and its terminal paths drop the cue; this only matters if a
// stamped cue somehow outlives its errand's cleanup). Mirrors the
// businessRememberedShut read-time decay posture: stale state fades on read,
// no sweep needed.
const SummonCueRenderTTL = 15 * time.Minute

// ResolveStructureLabel resolves a StructureID to its human label. ok is true
// when the id names a structure (or shared village_object — structures share
// ids with village_objects) PRESENT in the snapshot, false when the id is empty
// or absent. A present structure with no DisplayName returns ("", true): the
// caller still surfaces the actionable id and renders a generic phrase.
func ResolveStructureLabel(snap *Snapshot, sid StructureID) (string, bool) {
	if sid == "" {
		return "", false
	}
	if st := snap.Structures[sid]; st != nil {
		return st.DisplayName, true
	}
	if obj := snap.VillageObjects[VillageObjectID(sid)]; obj != nil {
		return obj.DisplayName, true
	}
	return "", false
}

// StructureForRoom returns the structure that contains roomID, or nil when
// no structure declares it. Linear over the snapshot's structures/rooms —
// fine at Salem's scale (mirrors findRoom, which works on the live world).
// RoomID is a globally unique per-instance id (legacy BIGSERIAL — see
// RoomID), so at most one structure declares a given room and the
// first match is unambiguous despite the map-iteration order.
func StructureForRoom(snap *Snapshot, roomID RoomID) *Structure {
	for _, s := range snap.Structures {
		if s == nil {
			continue
		}
		for _, r := range s.Rooms {
			if r != nil && r.ID == roomID {
				return s
			}
		}
	}
	return nil
}

// InnLabel is the display name of an inn structure, or "the inn" when it has none.
func InnLabel(s *Structure) string {
	if s.DisplayName != "" {
		return s.DisplayName
	}
	return "the inn"
}

// SubjectIsHomed reports whether the actor has a home structure that resolves in
// the snapshot — the same notion buildAnchors uses to set AnchorsView.HomeID.
func SubjectIsHomed(snap *Snapshot, a *ActorSnapshot) bool {
	if a == nil || a.HomeStructureID == "" {
		return false
	}
	_, ok := ResolveStructureLabel(snap, a.HomeStructureID)
	return ok
}

// LodgerInn resolves the inn structure (id + display label) where the actor
// holds its soonest-expiring active ledger room grant, or ok=false when it holds
// none (i.e. isn't a lodger). The grant selection matches buildLodgingView and
// the engine's soonestActiveLedgerGrant, so the wind-down cue, the lodging
// section, and the engine warrant all point at the same inn. ZBBS-WORK-387.
func LodgerInn(snap *Snapshot, a *ActorSnapshot) (StructureID, string, bool) {
	now := snap.PublishedAt
	var best *RoomAccess
	for _, ra := range a.RoomAccess {
		if !IsActiveLedgerGrant(ra, now) {
			continue
		}
		// Tie-break equal expiries by RoomID — deterministic across the map's
		// randomized iteration order, and matching the engine's
		// soonestActiveLedgerGrant so the cue and the warrant pick the same inn
		// when an actor holds two equally-expiring grants (ZBBS-WORK-387).
		if best == nil || ra.ExpiresAt.Before(*best.ExpiresAt) ||
			(ra.ExpiresAt.Equal(*best.ExpiresAt) && ra.RoomID < best.RoomID) {
			best = ra
		}
	}
	if best == nil {
		return "", "", false
	}
	s := StructureForRoom(snap, best.RoomID)
	if s == nil {
		return "", "", false
	}
	return s.ID, InnLabel(s), true
}

// SubjectNightPlace returns the structure the actor winds down to for the night and
// a display label for it: its home if homed, else the inn where it holds an active
// lodging grant (LodgerInn). ok=false when the actor has neither — the genuinely
// homeless, who have no evening to spend. This is the "has somewhere to pass the
// evening" notion the living-evening scope keys on (LLM-311): a rent-a-room lodger
// (Ezekiel) has an evening exactly as a homed agent does, so the social-hour cue and
// the off-shift wind-down suppression must treat its rented inn as its home for the
// night. Home wins when both resolve.
func SubjectNightPlace(snap *Snapshot, a *ActorSnapshot) (StructureID, string, bool) {
	if SubjectIsHomed(snap, a) {
		// ResolveStructureLabel is guaranteed ok here — SubjectIsHomed just checked it.
		label, _ := ResolveStructureLabel(snap, a.HomeStructureID)
		return a.HomeStructureID, label, true
	}
	return LodgerInn(snap, a)
}

// SubjectIsWorker reports whether the subject carries the AttrWorker marker,
// read from the snapshot's sorted AttributeSlugs projection (LLM-26).
func SubjectIsWorker(actorSnap *ActorSnapshot) bool {
	if actorSnap == nil {
		return false
	}
	for _, slug := range actorSnap.AttributeSlugs {
		if slug == AttrWorker {
			return true
		}
	}
	return false
}

// ShiftWindowBounds resolves the actor's effective shift window: its own
// schedule when both bounds are set, else the world day-active (dawn/dusk)
// window from the snapshot. ok=false when neither is usable. Shared by
// buildDutySteer and buildDutyPending so the cue and the gate signal agree
// on what "the shift window" is.
//
// The day-active fallback: DawnDuskMinuteOK rejects a partial/failed parse
// (which would otherwise derive a bogus window from one good + one zero
// bound); the inequality rejects a degenerate dawn==dusk empty window that
// reads as off-shift all day and would emit a perpetual "head home" cue
// (code_review).
func ShiftWindowBounds(snap *Snapshot, a *ActorSnapshot) (start, end int, ok bool) {
	// Nil-safe on its own: both current callers pre-check, but the helper's
	// contract shouldn't depend on that — a future caller skipping the guard
	// would panic on the field derefs below (code_review, HOME-442).
	if snap == nil || a == nil {
		return 0, 0, false
	}
	switch {
	case a.ScheduleStartMin != nil && a.ScheduleEndMin != nil:
		return *a.ScheduleStartMin, *a.ScheduleEndMin, true
	case snap.DawnDuskMinuteOK && snap.DawnMinute != snap.DuskMinute:
		return snap.DawnMinute, snap.DuskMinute, true
	default:
		return 0, 0, false
	}
}

// InEveningWindow reports whether the snapshot clock is inside the post-work
// evening window [shift-end, 22:00) for a homed day-shift agent — the slice
// during which the evening leisure cue (LLM-149) replaces the off-shift go-home
// wind-down steer. The window's open is the actor's effective shift end; its
// close is snap.LodgingBedtimeMinute (the 22:00 lodger bedtime — the same gate
// Lever 1 beds homed agents at, so cue and bedtime agree). Requires a normal
// (non-wrapping) shift whose end precedes the bedtime; wrap/night shifts and
// shifts running to or past bedtime have no evening (the in-scope day-workers
// end 19:00–21:00).
//
// LLM-352: an UNSCHEDULED worker is day-active on the world's dawn/dusk window
// (LLM-137), so ShiftWindowBounds supplies its shift end and its evening becomes
// [dusk, bedtime) exactly like a dawn→dusk-scheduled worker's — the four labor
// vendors (the Walkers) were previously shut out because this keyed on a present
// schedule row. An unscheduled NON-worker has no shift at all (actorOnShift keeps
// it always-off — home is its resting state, HOME-204), so it gets no post-work
// evening: worker-gating here keeps InEveningWindow in step with actorOnShift
// rather than diverging via an ungated fallback. (See the HOME-204 tension noted
// on LLM-352 — leaving non-worker residents on the HOME-204 rule is deliberate.)
func InEveningWindow(snap *Snapshot, a *ActorSnapshot) bool {
	if snap == nil || a == nil || snap.LocalMinuteOfDay == nil {
		return false
	}
	// A fully-scheduled actor's own window governs; a fully-UNSCHEDULED actor gets
	// the dawn/dusk fallback only if it is a worker (day-active). A partial schedule
	// (exactly one bound set) is malformed and earns no evening — matching the
	// pre-LLM-352 reject — and an unscheduled non-worker has no post-work evening
	// (home is its resting state, HOME-204).
	scheduled := a.ScheduleStartMin != nil && a.ScheduleEndMin != nil
	unscheduledWorker := a.ScheduleStartMin == nil && a.ScheduleEndMin == nil && SubjectIsWorker(a)
	if !scheduled && !unscheduledWorker {
		return false
	}
	shiftStart, shiftEnd, ok := ShiftWindowBounds(snap, a)
	if !ok {
		return false
	}
	if shiftStart >= shiftEnd {
		return false // wrap/degenerate shift — no simple post-work evening
	}
	bedtime := snap.LodgingBedtimeMinute
	if shiftEnd >= bedtime {
		return false // shift runs to/past bedtime — no evening window
	}
	nowMin := *snap.LocalMinuteOfDay
	return nowMin >= shiftEnd && nowMin < bedtime
}

// InEveningLeisure reports whether the actor is in its post-work evening: a day-shift
// agent WITH A NIGHT-PLACE (homed, or a lodger holding an active room grant — LLM-311)
// inside the [shift-end, 22:00) window. It is the predicate behind the living-evening
// gates that don't care whether the agent has left its doorstep yet — the off-shift
// wind-down suppression (both the homed and lodger arms), the "tavern's open" cue
// (buildEveningLeisure), and SettledAtLeisureVenue. An agent with no night-place at all
// is NOT in evening leisure: it has no evening, so the wind-down resumes (it beds /
// heads to its room at shift-end).
//
// LLM-353: coin no longer gates the evening. Salem pays in goods as readily as coin
// (pay_with_item carries a PayItems list beside its coin Amount), so a purse-empty agent
// with a full pack is not too poor for a mug of ale — the old canAffordLeisure floor
// measured the one field that isn't how the village pays. The model decides whether it
// wants a night out; a broke agent gets the invitation like anyone else. The two
// work-seeking suppressions no longer ride this predicate — afford-free, it degenerates
// to "off-shift with a bed" and would silence every homed worker's evening whether or not
// he ever went near the tavern. They key on tookEveningLeisure instead: on having
// actually gone to the pub.
func InEveningLeisure(snap *Snapshot, a *ActorSnapshot) bool {
	if a != nil && a.PartyAt != "" {
		return true // called to the Tavern by an operator, whatever the hour (LLM-1214)
	}
	_, _, hasNightPlace := SubjectNightPlace(snap, a)
	return hasNightPlace && InEveningWindow(snap, a)
}

// InsideLeisureVenue reports whether the actor is standing INSIDE a leisure venue —
// a structure whose shared-identity VillageObject carries the tavern venue tag. Keyed
// on the structure the actor actually occupies rather than on nearestTaggedVenue's
// pick, so a village with two taverns reads the one the agent is in (the nearest-venue
// comparison it replaces would have mistaken the farther tavern for "not at a venue").
func InsideLeisureVenue(snap *Snapshot, a *ActorSnapshot) bool {
	if snap == nil || a == nil || a.InsideStructureID == "" {
		return false
	}
	vobj := snap.VillageObjects[VillageObjectID(a.InsideStructureID)]
	return vobj != nil && vobj.HasTag(VisitorTagTavern)
}

// HeadingToLeisureVenue reports whether the actor has an active move that will carry it
// INTO a leisure venue — walking in to the tavern. Mirrors InsideLeisureVenue on the move
// destination: it is the same StructureEnter-aimed-at-a-tagged-venue shape buildEveningLeisure
// treats as "the invitation was acted on" (a move_to a structure resolves to a StructureEnter).
// Keyed on the destination carrying the venue tag rather than a specific venue id, so a
// village with two taverns reads whichever one the agent is walking to.
func HeadingToLeisureVenue(snap *Snapshot, a *ActorSnapshot) bool {
	if snap == nil || a == nil || a.MoveDestKind != MoveDestinationStructureEnter {
		return false
	}
	vobj := snap.VillageObjects[VillageObjectID(a.MoveDestStructureID)]
	return vobj != nil && vobj.HasTag(VisitorTagTavern)
}

// LeavingLeisureVenue reports whether an actor standing inside a venue has already
// committed to a walk out of it. InsideStructureID tracks the actor's CURRENT TILE
// (reconcileInsideAndNarrateDeparture keeps it honest each locomotion tick), so
// "inside the tavern AND walking to the blacksmith" is a real state that persists for
// every tick the actor is still crossing the tavern floor — not a transient. The
// departure is therefore any active move intent, with one exception: a StructureEnter
// aimed at the venue the actor already occupies is an arrival that has just reconciled,
// not a departure. A StructureVisit aimed at the same venue IS a departure — visitor
// slots stand outside the walls.
//
// Total rather than precondition-bound: an actor standing nowhere in particular cannot
// be leaving a structure, so the outdoors case answers false rather than relying on
// callers to have checked InsideLeisureVenue first. code_review.
func LeavingLeisureVenue(a *ActorSnapshot) bool {
	if a == nil || a.InsideStructureID == "" || a.MoveDestKind == "" {
		return false
	}
	arrivingHere := a.MoveDestKind == MoveDestinationStructureEnter && a.MoveDestStructureID == a.InsideStructureID
	return !arrivingHere
}

// SettledAtLeisureVenue reports whether the actor is SETTLED in a leisure venue for its
// post-work evening (LLM-345) — inside, in-window, and not already walking out.
// This is the state in which the walk-away work-errand cues yield to the room (see Build).
//
// The "not leaving" half matters in both directions. An agent that has chosen to walk to
// the smith must not have the room re-argued at its back, and it must keep the upkeep cue
// that EXPLAINS the walk it is taking — suppressing the errand mid-errand would leave the
// prompt unable to account for its own in-flight move. code_review.
//
// InEveningLeisure already implies off-shift (its window opens at the actor's own shift
// end), so the tavernkeeper who lives and works in the tavern is excluded for free: his
// wrap schedule never enters an evening window, and his wares and restock cues survive in
// his own house. The one exception is an operator's party call (PartyAt), which makes
// InEveningLeisure true at any hour, on shift or off.
func SettledAtLeisureVenue(snap *Snapshot, a *ActorSnapshot) bool {
	return InsideLeisureVenue(snap, a) && !LeavingLeisureVenue(a) && InEveningLeisure(snap, a)
}

// SummonsActive reports whether the actor carries a live target-side summons
// — the single predicate behind the section, the steer suppressions, and the
// Build-level errand-cue nils, so they cannot drift. Age is measured against
// the snapshot's own publish instant (guarded against clock skew the same
// way businessRememberedShut is).
func SummonsActive(snap *Snapshot, actorSnap *ActorSnapshot) bool {
	if snap == nil || actorSnap == nil || actorSnap.PendingSummon == nil {
		return false
	}
	age := snap.PublishedAt.Sub(actorSnap.PendingSummon.At)
	if age < 0 {
		age = 0
	}
	return age <= SummonCueRenderTTL
}

// ErrandsYieldToLeisure reports whether the walk-away work-errand cues (restock,
// forage, nails for a mend, farm upkeep, working clothes, a ward) yield to the
// tavern for a's evening (LLM-345): settled in the venue, or walking in to it when an
// operator has called a party there (LLM-1214).
func ErrandsYieldToLeisure(snap *Snapshot, a *ActorSnapshot) bool {
	if a == nil {
		return false
	}
	return SettledAtLeisureVenue(snap, a) || (a.PartyAt != "" && HeadingToLeisureVenue(snap, a))
}

// DegeneracyThinned reports whether the degeneracy observer (LLM-94) has the actor
// at Stage 1 or higher (DegeneracyFlagged / DegeneracyThrottled): the stage at which
// perception drops the place-naming movement cues. The observer is OFF by default, so
// this is false for every actor unless an operator has enabled it and the actor has
// kept up a futile streak. False for a nil actor.
func DegeneracyThinned(a *ActorSnapshot) bool {
	if a == nil {
		return false
	}
	return a.DegenStage >= DegeneracyFlagged
}

// RestockCuesWithheld reports whether perception leaves the restock cues out of a's
// prompt for a reason that is not in its stock: the evening at the tavern
// (ErrandsYieldToLeisure), a live summons (SummonsActive), the court in session in
// the room it is in (AtCourt, from atCourt), the degeneracy thinning
// (DegeneracyThinned), or a round with the ox cart (CartRound, LLM-1578). firstActionableLowEntry asks it so that no restock wake is
// stamped for a prompt that will not carry the section the wake points at.
//
// A villager who is ANSWERING the court is not in this list: tryStampWarrant already
// refuses every restock wake for them (courtSilencesWarrant), and perception drops such
// a wake from their prompt (applyCourtCall).
func RestockCuesWithheld(snap *Snapshot, a *ActorSnapshot) bool {
	if snap == nil || a == nil {
		return false
	}
	return ErrandsYieldToLeisure(snap, a) || SummonsActive(snap, a) || a.AtCourt || DegeneracyThinned(a) || a.CartRound != nil
}
