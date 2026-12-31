package sim

import (
	"context"
	"log"
	"sort"
	"time"
)

// Dwell tick — in-memory port of engine/dwell_tick.go's
// dispatchObjectRefreshDwell + applyDwellCredit.
//
// Per-minute handler converting dwell credits into need recovery for
// actors still present at the pinned object. Algorithm:
//
//   For each actor, for each DwellCredit:
//     1. If not ripe (LastCreditedAt + period > now), skip.
//     2. If actor is no longer at the credit's object (loiter check),
//        emit DwellEnded{WalkedAway}, delete the credit, continue.
//     3. If credit.Attribute is unknown to the Needs registry, emit
//        DwellEnded{CatalogUnknown}, delete the credit, continue.
//     4. Apply DwellDelta to actor.Needs[attribute] via ClampNeed.
//     5. Decide terminating reason (in order of precedence):
//          - item-exhausted: source=item && RemainingTicks <= 1
//          - floor-hit: pre>0 && post==0
//        Non-terminating: advance LastCreditedAt by exactly
//        DwellPeriodMinutes (residual time carries forward; phase
//        doesn't drift) and decrement RemainingTicks for item-source
//        credits.
//     6. Emit DwellTickApplied for the applied credit. If terminating,
//        emit DwellEnded with the appropriate reason and delete the
//        credit (floor-hit terminates the credit too — parity with v1's
//        "you feel full → meal done" intent). Stamp DwellCompletion in
//        the result for ALL actor kinds (NPCs included — perception
//        gating happens at subscriber layer, not at emit).
//
// LOITER LOOKUP. actorAtCreditObject resolves the actor's tile through
// resolveLoiteringObject (the v2 port of v1 resolveLoiteringStructure) and
// checks it still owns the credit's pinned object — walking off the loiter
// pin ends the dwell, matching v1.
//
// HUB BROADCAST STUB. The DwellTickResult.Completions slice carries the
// pre-rendered narration lines for callers/tests that want to observe
// the per-credit outcome without subscribing to events. The same
// narration is also available via DwellEnded subscribers (the proper
// channel post-Hub-port). PC-only gating dropped — every actor's
// completion is collected; render-time filtering (PC HUD vs LLM
// perception) lives in subscriber/Hub layers.

// DwellCompletion is a per-credit narration emission produced by
// ApplyDwellTick. Pre-substrate stub left in place for backward-compat
// with callers/tests that observed the result struct; new code should
// subscribe to DwellEnded events instead. Hub layer (when ported) will
// fan these out as private room_event broadcasts for PCs.
type DwellCompletion struct {
	ActorID       ActorID
	StructureID   StructureID // actor's InsideStructureID at apply time — scope for room_event broadcast
	Attribute     NeedKey
	Source        DwellCreditSource
	ItemExhausted bool
	FloorHit      bool
	WalkedAway    bool
	Text          string // pre-rendered narration, "" if no vocab matches
	At            time.Time
}

// DwellTickResult is what ApplyDwellTick returns: number of credits
// that fired plus any completion narrations.
type DwellTickResult struct {
	Applied     int
	Completions []DwellCompletion
}

// ApplyDwellTick walks every actor's DwellCredits, applies ripe ones,
// expires departed/exhausted ones, emits the per-credit event stream
// (DwellTickApplied + DwellEnded), and collects pre-rendered narration
// in the result for any actor.
//
// All work happens inside the world goroutine — the command channel
// serializes against concurrent state changes, so the legacy
// row-locking dance isn't needed here.
func ApplyDwellTick(now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			res := DwellTickResult{}
			nowMinute := localMinuteOfDay(w, now)

			// Iterate actors in sorted order so DwellTickApplied /
			// DwellEnded event sequencing across actors is deterministic
			// — useful for golden-file tests and admin replay.
			actorIDs := make([]ActorID, 0, len(w.Actors))
			for id := range w.Actors {
				actorIDs = append(actorIDs, id)
			}
			sort.Slice(actorIDs, func(i, j int) bool { return actorIDs[i] < actorIDs[j] })

			for _, actorID := range actorIDs {
				actor := w.Actors[actorID]
				if actor == nil {
					continue
				}
				// LLM-281: re-arm the drink for a present, red, credit-less actor
				// standing on a dwell source's pin. Runs BEFORE the credit walk
				// (and before the nil-credits skip) so a placed / checkpoint-loaded
				// actor — one that never fired an ActorArrived and so holds no
				// credit map at all — still gets the arrival drink applied here.
				rearmDwellAtSource(w, actor, now, nowMinute)
				if actor.DwellCredits == nil {
					continue
				}
				processActorDwellTick(w, actor, now, &res)
			}
			return res, nil
		},
	}
}

// processActorDwellTick is the per-actor pass of ApplyDwellTick. Walks
// the actor's DwellCredits, applies ripe ones, emits per-credit events,
// and appends completion narrations to res. Extracted from the Command
// Fn for readability — the nested two-pass loop was the dominant cost
// of the original.
func processActorDwellTick(w *World, actor *Actor, now time.Time, res *DwellTickResult) {
	// Pass 1: collect terminating-without-apply credits (walked-away,
	// catalog-unknown) and ripe applies. The two-pass shape avoids
	// mutating the map mid-iteration.
	var walkedAway []DwellCreditKey
	var catalogUnknown []DwellCreditKey
	var staleAtFloor []DwellCreditKey
	type fired struct {
		key         DwellCreditKey
		credit      *DwellCredit
		itemExhaust bool
		floorHit    bool
		preNeed     int
		postNeed    int
	}
	var fires []fired

	// Stable key order so events from one actor's tick fire in a
	// deterministic order — golden tests + admin replay sanity.
	keys := make([]DwellCreditKey, 0, len(actor.DwellCredits))
	for k := range actor.DwellCredits {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Source != keys[j].Source {
			return keys[i].Source < keys[j].Source
		}
		if keys[i].Attribute != keys[j].Attribute {
			return keys[i].Attribute < keys[j].Attribute
		}
		return keys[i].ObjectID < keys[j].ObjectID
	})

	for _, key := range keys {
		credit := actor.DwellCredits[key]
		if credit == nil {
			continue
		}
		nextAt := credit.LastCreditedAt.Add(time.Duration(credit.DwellPeriodMinutes) * time.Minute)
		if nextAt.After(now) {
			continue // not ripe
		}
		if _, known := FindNeed(credit.Attribute); !known {
			log.Printf("sim/dwell_tick: actor %s credit unknown attribute %q (removing)",
				actor.ID, credit.Attribute)
			catalogUnknown = append(catalogUnknown, key)
			continue
		}
		if !actorAtCreditObject(w, actor, credit) {
			walkedAway = append(walkedAway, key)
			continue
		}
		// LLM-376: retire a stale OBJECT dwell credit whose need is already at
		// the floor. floorHit below fires only on a preNeed>0 -> postNeed==0
		// transition, so a credit born (or persisted in actor_dwell_credit at
		// last checkpoint) at the floor never terminates and pins the actor with
		// a permanent "you are drinking … until quenched" cue. Retire it silently
		// (audit-only, no completion narration — nothing was recovered), distinct
		// from a real floor-hit finish. Object-only: item dwells self-terminate
		// via RemainingTicks / floor-hit and carry the coins-paid framing.
		if credit.Source == DwellSourceObject && actor.Needs[credit.Attribute] <= 0 {
			staleAtFloor = append(staleAtFloor, key)
			continue
		}

		preNeed := actor.Needs[credit.Attribute]
		if actor.Needs == nil {
			actor.Needs = make(map[NeedKey]int)
		}
		actor.Needs[credit.Attribute] = ClampNeed(preNeed + credit.DwellDelta)
		postNeed := actor.Needs[credit.Attribute]

		itemExhaust := credit.Source == DwellSourceItem &&
			credit.RemainingTicks != nil &&
			*credit.RemainingTicks <= 1
		floorHit := preNeed > 0 && postNeed == 0
		fires = append(fires, fired{
			key:         key,
			credit:      credit,
			itemExhaust: itemExhaust,
			floorHit:    floorHit,
			preNeed:     preNeed,
			postNeed:    postNeed,
		})
	}

	// Pass 2: emit walked-away terminals first (no apply event, no
	// payoff), then process ripe fires. The order matters only for
	// event-log readability and admin replay; subscribers don't depend
	// on it.
	for _, k := range walkedAway {
		credit := actor.DwellCredits[k]
		if credit == nil {
			continue
		}
		stampDwellEnd(w, actor, credit, DwellEndWalkedAway, now, res)
		delete(actor.DwellCredits, k)
	}
	for _, k := range catalogUnknown {
		credit := actor.DwellCredits[k]
		if credit == nil {
			continue
		}
		stampDwellEnd(w, actor, credit, DwellEndCatalogUnknown, now, res)
		delete(actor.DwellCredits, k)
	}
	for _, k := range staleAtFloor {
		credit := actor.DwellCredits[k]
		if credit == nil {
			continue
		}
		stampDwellEnd(w, actor, credit, DwellEndStaleAtFloor, now, res)
		delete(actor.DwellCredits, k)
	}

	for _, f := range fires {
		// Per the new design (call 4), floor-hit terminates the credit
		// the same way item-exhausted does — the meal is over once
		// you're full. Item-exhausted wins precedence when both apply
		// (parity with the legacy DwellCompletionNarration
		// precedence).
		terminating := f.itemExhaust || f.floorHit
		if !terminating {
			f.credit.LastCreditedAt = f.credit.LastCreditedAt.Add(
				time.Duration(f.credit.DwellPeriodMinutes) * time.Minute)
			if f.credit.Source == DwellSourceItem && f.credit.RemainingTicks != nil {
				rem := *f.credit.RemainingTicks - 1
				f.credit.RemainingTicks = &rem
			}
		}
		res.Applied++

		// Emit DwellTickApplied for the applied credit. RemainingTicks
		// is the POST-decrement count (so the final tick reports 0
		// alongside the DwellEnded{ItemExhausted} event below).
		var remaining *int
		if f.credit.RemainingTicks != nil {
			rt := *f.credit.RemainingTicks
			if terminating && f.itemExhaust {
				rt = 0
			}
			remaining = &rt
		}
		w.emit(&DwellTickApplied{
			ActorID:        actor.ID,
			ObjectID:       f.credit.ObjectID,
			Source:         f.credit.Source,
			Kind:           f.credit.Kind,
			Attribute:      f.credit.Attribute,
			NeedDelta:      f.postNeed - f.preNeed,
			NewNeedValue:   f.postNeed,
			RemainingTicks: remaining,
			PeriodMinutes:  f.credit.DwellPeriodMinutes,
			At:             now,
		})

		if terminating {
			reason := DwellEndItemExhausted
			if !f.itemExhaust && f.floorHit {
				reason = DwellEndFloorHit
			}
			stampDwellEnd(w, actor, f.credit, reason, now, res)
			delete(actor.DwellCredits, f.key)
		}
	}
}

// stampDwellEnd emits DwellEnded for a terminating credit and appends a
// DwellCompletion narration line to res. Shared by the walked-away
// (no-apply) and item-exhausted / floor-hit (apply-then-end) paths.
// The PC-only gating that the pre-substrate path used is gone —
// every actor produces a Completion; subscribers and Hub layer pick
// who gets the narration rendered.
func stampDwellEnd(w *World, actor *Actor, credit *DwellCredit, reason DwellEndReason, now time.Time, res *DwellTickResult) {
	w.emit(&DwellEnded{
		ActorID:   actor.ID,
		ObjectID:  credit.ObjectID,
		Source:    credit.Source,
		Kind:      credit.Kind,
		Attribute: credit.Attribute,
		Reason:    reason,
		At:        now,
	})
	text := DwellCompletionNarration(credit.Attribute, credit.Source,
		reason == DwellEndItemExhausted,
		reason == DwellEndFloorHit,
		reason == DwellEndWalkedAway,
	)
	res.Completions = append(res.Completions, DwellCompletion{
		ActorID:       actor.ID,
		StructureID:   actor.InsideStructureID,
		Attribute:     credit.Attribute,
		Source:        credit.Source,
		ItemExhausted: reason == DwellEndItemExhausted,
		FloorHit:      reason == DwellEndFloorHit,
		WalkedAway:    reason == DwellEndWalkedAway,
		Text:          text,
		At:            now,
	})
}

// actorAtCreditObject returns whether the actor is still at the credit's
// pinned place — actorPlace (the building it is inside, else the object whose
// loiter pin owns its tile) is that exact object. Walking off the pin, or out
// of the building, ends the dwell. The same single place is published as
// CurrentPlaceObjectID, so the tick keeps exactly the credits perception
// renders: an indoor meal stays, and an outdoor source's credit ends once the
// actor goes inside, even into a building whose interior tile is within a tile
// of that source's pin.
func actorAtCreditObject(w *World, actor *Actor, credit *DwellCredit) bool {
	id, ok := actorPlace(w, actor)
	if ok && id == credit.ObjectID {
		return true
	}
	// LLM-1064: outdoors, the credit's own object still counts while the actor
	// stands within reach of its pin, even where another object's pin wins the
	// tile. The credit is the record that a drink began there (possibly at a
	// walk's target the nearest-pin rule would not pick), and staying within
	// reach is staying put. It needs no transient state, so it survives a reload.
	return actor.InsideStructureID == "" && ActorAtObjectPin(w.VillageObjects, w.Assets, actor.Pos, credit.ObjectID)
}

// rearmDwellAtSource re-applies the arrival drink for an actor standing on a
// refresh source's loiter pin who is pressed by a red need that source eases and
// holds no live dwell credit for it (LLM-281). Drinking a well / resting at a
// tree is arrival-triggered — the SourceActivity completion stamps the open-ended
// credit — so an actor placed / checkpoint-loaded on the pin (never fired an
// ActorArrived), or one whose credit already terminated at the floor while it
// stayed put, never re-arms: move_to no-ops on the pin (LLM-209), so it can never
// emit a fresh arrival. With no credit ApplyDwellTick has nothing to drip, so the
// need pins red and the need_threshold warrant re-fires forever (Moses "sits at
// the fountain").
//
// The repair is mechanical — no LLM tick, no fake ActorArrived (drinking a free
// source is a transition, not a decision): reuse the arrival effect
// (applyObjectRefreshRows, limited to the chosen need's rows) so the re-drink is
// identical to arriving and drinking for that need. The burst (row Amount) clears
// the red state at once and the open-ended credit re-arms the per-minute drip
// that processActorDwellTick then drains to the floor.
//
// Gated to the exact trapped case so the normal arrival path is untouched:
//   - settled (no MoveIntent) and not mid-SourceActivity — a mover is passing
//     through, and an in-flight drink window stamps the credit itself on
//     completion, so skipping here avoids a double burst inside that ~3s window.
//   - actorActionableRedNeeds yields the pressing red needs using the SAME
//     predicate the warrant producers use — so the re-drink targets only needs
//     that would otherwise keep re-stamping the warrant, and inherits their
//     sleep / break / off-shift-tiredness suppression.
//   - genuinely credit-less for that (source, need): if a live credit already
//     exists, processActorDwellTick is already dripping it — re-drinking would
//     double the burst and reset the drip. actorActionableRedNeed only skips
//     FRESH credits (within the needs-tick window), so a credit whose period
//     exceeds that window can be ripe-but-stale; the explicit key check below is
//     what makes "credit-less" true rather than an emergent side effect.
//   - the source must ease that need in stock, by a dwell row or a burst-only
//     row (else the actor is parked at the WRONG source and should walk to the
//     right one — move_to is not no-op'd there, so there is no trap to repair).
//   - owner-gate + the NPC-at-a-finite-bush carve-out mirror the arrival path, so
//     a re-drink can never do what an arrival wouldn't.
//
// Every actionable red need is tried in Needs order, and the first one this
// source eases wins (LLM-1048). Taking only the first red need trapped a well
// mender red on hunger AND thirst: hunger comes first, a well has no hunger row,
// so the re-drink never fired and the actor stood at the well for hours.
//
// A burst-only row (a need row with no dwell) re-arms too (LLM-1048). At a well it
// opens a timed drink, which lasts until the thirst is gone (LLM-1694). Anywhere
// else it stamps no credit, so nothing else stops the next tick from bursting again
// while the need is still red; rearmBurstTooSoon allows at most one such burst per
// (source, need) every rearmBurstMinGap.
func rearmDwellAtSource(w *World, actor *Actor, now time.Time, nowMinute int) {
	if actor.MoveIntent != nil || actor.BusyAtSource(now) {
		return
	}
	objID, obj := refreshObjectHere(w, actor) // the walk's target first (LLM-1064)
	if obj == nil || obj.OwnedByOther(actor.ID) {
		return
	}
	for need := range actorActionableRedNeeds(w, actor, now, nowMinute) {
		if actorHoldsObjectDwellCredit(actor, objID, need) {
			continue // drip already armed — let processActorDwellTick run it, don't re-burst
		}
		// LLM-87: an NPC gathers→consumes at a finite bush rather than auto-eating in
		// place; only a well / tree (or a PC) drinks/rests here. Mirror the same
		// carve-out StartRefreshAtArrival applies so re-drink and arrival agree.
		// Row-aware (LLM-288): a finite gatherable row alone doesn't make a bush —
		// the post-LLM-254 Well carries a finite water-pail yield row NEXT TO its
		// infinite drink row, and the drink must survive. Only carve out when the
		// object has no NPC-auto-appliable row for THIS need; the row-level filter
		// in applyObjectRefreshEffect keeps a mixed object's bush rows safe when
		// the re-arm fires.
		if actor.Kind != KindPC && !obj.HasNPCAutoRefreshRow(need) {
			continue
		}
		// Only the rows the gate checked apply — this need's dwell rows, or else
		// its burst-only rows — not the whole object as an arrival does (LLM-1048).
		// Another row could re-burst a need whose drip is armed, skip the burst
		// gap, or draw a bush row beside a well's drink row.
		if objectHasInStockDwellRowFor(obj, need) {
			applyObjectRefreshRows(w, actor.ID, objID, obj, func(r *ObjectRefresh) bool { return isRearmDwellRow(r, need) }, now)
			return
		}
		if objectHasInStockBurstRowFor(obj, need) && obj.IsWell() {
			// LLM-1694: a well's drink is a timed visit that goes on until the thirst
			// is gone, so the re-drink opens that visit, as an arrival does.
			startRefreshHere(w, actor.ID, actor, objID, now)
			return
		}
		if objectHasInStockBurstRowFor(obj, need) && !actor.rearmBurstTooSoon(objID, need, now) {
			res := applyObjectRefreshRows(w, actor.ID, objID, obj, func(r *ObjectRefresh) bool { return isRearmBurstRow(r, need) }, now)
			if len(res.Hits) > 0 {
				actor.noteRearmBurst(objID, need, now) // the gap starts only from a burst that landed
			}
			return
		}
	}
}

// rearmBurstMinGap is the least time between two re-drink bursts at a
// burst-only row for one (actor, source, need). A dwell row's own credit stops a
// second burst; a burst-only row has no credit, so without this gap a red actor
// would take the full burst every minute, far faster than any source's drip.
const rearmBurstMinGap = 15 * time.Minute

// rearmBurstKey names one (source, need) pair in Actor.rearmBursts.
type rearmBurstKey struct {
	ObjectID VillageObjectID
	Need     NeedKey
}

// rearmBurstTooSoon reports whether the actor took a burst-only re-drink for
// (objID, need) less than rearmBurstMinGap before now. A nil map reads as "never".
func (a *Actor) rearmBurstTooSoon(objID VillageObjectID, need NeedKey, now time.Time) bool {
	at, ok := a.rearmBursts[rearmBurstKey{ObjectID: objID, Need: need}]
	return ok && now.Sub(at) < rearmBurstMinGap
}

// noteRearmBurst records a burst-only re-drink at now. It first drops entries
// older than the gap, so the map holds only bursts that still block one.
func (a *Actor) noteRearmBurst(objID VillageObjectID, need NeedKey, now time.Time) {
	if a.rearmBursts == nil {
		a.rearmBursts = make(map[rearmBurstKey]time.Time)
	}
	for k, at := range a.rearmBursts {
		if now.Sub(at) >= rearmBurstMinGap {
			delete(a.rearmBursts, k)
		}
	}
	a.rearmBursts[rearmBurstKey{ObjectID: objID, Need: need}] = now
}

// actorHoldsObjectDwellCredit reports whether actor already holds an
// object-source dwell credit for this (object, need) — i.e. the ongoing drip is
// already armed, so rearmDwellAtSource must not re-apply the arrival burst. The
// key matches exactly what applyObjectRefreshEffect stamps. Nil-safe: a nil
// DwellCredits map indexes to the zero value, reading as "no credit".
func actorHoldsObjectDwellCredit(actor *Actor, objID VillageObjectID, need NeedKey) bool {
	_, ok := actor.DwellCredits[DwellCreditKey{ObjectID: objID, Attribute: need, Source: DwellSourceObject}]
	return ok
}

// objectHasInStockDwellRowFor reports whether obj carries a dwell-bearing refresh
// row for need that still has stock to give — the gate for rearmDwellAtSource, so
// the re-drink only fires when standing here would actually re-arm an ongoing
// recovery on the pressing need. Mirrors the depleted-finite-row skip in
// applyObjectRefreshEffect (a dry source gives nothing).
func objectHasInStockDwellRowFor(obj *VillageObject, need NeedKey) bool {
	if obj.Damaged() {
		return false // a broken well (LLM-654) re-arms nothing
	}
	for _, r := range obj.Refreshes {
		if !isRearmDwellRow(r, need) {
			continue
		}
		if r.IsFinite() && (r.AvailableQuantity == nil || *r.AvailableQuantity <= 0) {
			continue
		}
		return true
	}
	return false
}

// objectHasInStockBurstRowFor reports whether obj carries a need row for need
// with NO dwell that an NPC may auto-apply and that still has stock — the
// burst-only half of the rearmDwellAtSource gate (LLM-1048). npcAutoAppliesRefreshRow
// keeps a bush row (finite + gatherable) out for every actor kind, so a red PC
// parked at a bush is not grazed by the re-arm either; the arrival path already
// handles bushes.
func objectHasInStockBurstRowFor(obj *VillageObject, need NeedKey) bool {
	if obj.Damaged() {
		return false // a broken well (LLM-654) re-arms nothing
	}
	for _, r := range obj.Refreshes {
		if isRearmBurstRow(r, need) && r.HasStock() {
			return true
		}
	}
	return false
}

// isRearmDwellRow and isRearmBurstRow are the two row shapes the re-drink acts
// on for need. Each is both the gate (objectHasInStock*RowFor) and the filter
// on what is applied (applyObjectRefreshRows), so the rows that pass the gate
// are exactly the rows that land (LLM-1048).
func isRearmDwellRow(r *ObjectRefresh, need NeedKey) bool {
	return r != nil && r.Attribute == need && r.HasDwell()
}

func isRearmBurstRow(r *ObjectRefresh, need NeedKey) bool {
	return r != nil && r.Attribute == need && !r.HasDwell() && npcAutoAppliesRefreshRow(r)
}

// DwellTickerInterval is how often RunDwellTicker wakes. Matches
// legacy 1-min cadence.
const DwellTickerInterval = time.Minute

// RunDwellTicker owns the dwell-tick goroutine. Wakes every
// DwellTickerInterval and submits an ApplyDwellTick command.
func RunDwellTicker(ctx context.Context, w *World) {
	t := time.NewTicker(DwellTickerInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.beatTicker("dwell")
			_, err := w.SendContext(ctx, ApplyDwellTick(time.Now().UTC()))
			if err != nil && ctx.Err() == nil {
				log.Printf("sim/dwell_ticker: %v", err)
			}
		}
	}
}
