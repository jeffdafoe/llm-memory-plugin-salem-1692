package sim

import (
	"context"
	"log"
	"slices"
	"time"
)

// garment_wear.go — LLM-422. Clothing wear: garments worn by a WORKING actor
// degrade and eventually need replacing, turning the LLM-410 clothing goods
// from a durable-forever one-time equip into a RECURRING market (the wholesale
// factor keeps a reason to come). The worked-MINUTE sibling of per-use tool
// durability (tool_wear.go / LLM-330): a tool's life is produce executions, a
// garment's is time worn under labor.
//
// The model, mirroring tool wear:
//   - A kind whose catalog def carries WearMinutes > 0 is a wearable garment.
//   - Each garment keeps its own wear. Actor.GarmentWear is the unit IN USE, the
//     only one that wears; a worn spare keeps its wear in Actor.WornSpares, and
//     the rest are fresh. A missing GarmentWear entry means the unit in use is
//     fresh, or that none has been taken up.
//   - A per-minute sweep (RunGarmentWearTicker) draws GarmentWearPerMinute worked
//     minutes off the in-use unit of every garment a WORKING actor holds. At 0 the
//     unit is spent (inventory -1, delete-on-zero), the next use takes up a fresh
//     unit, and the count drop trips the untouched restock/rebuy loop — the
//     recurring demand this ticket exists to create.
//
// Who wears (actorWearsGarments): a worker or business person actively working —
// NOT the clothing STOCKHOLDERS (the distributor + the visiting factor), whose
// held garments are sale stock, not clothing they wear. That exclusion is what
// keeps a coat on a distributor's shelf from wearing out just because he stands
// his shift; inventory carries no personal-vs-stock split, so the wearer set is
// drawn on role + posture instead.
//
// Cold coupling: a warms garment (coat/cloak) that has worn threadbare warms
// LESS — actorWarmGarmentTier feeds coldRatePerMinuteX100 a worse outdoor-storm
// cap than a sound one, so replacing a failing coat has real mechanical stakes
// (LLM-412's live cold need), not just flavor.

// Default WorldSettings knobs for garment wear (LLM-422).
const (
	// DefaultGarmentWearPerMinute is the worked-minutes of wear a garment's
	// in-use unit takes per real minute its bearer spends in a working posture.
	// 1 = one worked minute wears one minute of budget; the budgets on the item
	// kinds (item_kind.wear_minutes) are calibrated in these units. 0 disables
	// garment wear entirely — the feature off-switch, mirroring StallWearPerCoin
	// and cold's outdoors off-switch.
	DefaultGarmentWearPerMinute = 1

	// DefaultGarmentThreadbareFractionX100 is the fraction (×100, so 20 = 20%) of
	// a garment's budget below which its in-use unit reads THREADBARE — worn thin
	// enough that a warms garment stops warming fully (actorWarmGarmentTier) and
	// the cold self-line nudges toward a replacement. The last fifth of a coat's
	// life is when the wind starts getting through.
	DefaultGarmentThreadbareFractionX100 = 20
)

// WarmGarmentTier grades the cold relief an actor's best warms garment provides,
// accounting for wear (LLM-422). A sound coat is full relief; a threadbare one
// helps but the wind gets through; none is no relief. Ordered so a higher tier
// is better relief (the resolver keeps the best across an actor's warms kinds).
type WarmGarmentTier int

const (
	WarmGarmentNone       WarmGarmentTier = iota // no warms garment held
	WarmGarmentThreadbare                        // only a worn-thin warms garment (last fraction of its budget)
	WarmGarmentSound                             // a sound warms garment — a fresh spare or an in-use unit above the threadbare line
)

// GarmentWearMinutes resolves kind's per-unit worked-minute budget from the
// catalog: > 0 marks the kind a wearable garment lasting that many worked
// minutes. 0 for a durable-forever good, a kind absent from the catalog, or a
// nil map. The worked-minute sibling of DurableToolUses. Exported so perception
// (over snap.ItemKinds) and the wear sweep (over w.ItemKinds) share one
// definition of "is this a wearable garment".
func GarmentWearMinutes(kinds map[ItemKind]*ItemKindDef, kind ItemKind) int {
	if def := kinds[kind]; def != nil && def.WearMinutes > 0 {
		return def.WearMinutes
	}
	return 0
}

// garmentUnitThreadbare reports whether an in-use garment unit with `remaining`
// worked minutes left of a `budget` is threadbare — worn into the last
// fractionX100 percent of its life. A missing/zero remaining means a fresh unit
// (no wear entry yet — full budget), never threadbare; a remaining above budget
// (an operator retuned the budget down live) is likewise treated as fresh, the
// applyGarmentWear clamp posture. budget <= 0 (not a garment) is never
// threadbare.
func garmentUnitThreadbare(budget, remaining, fractionX100 int) bool {
	if budget <= 0 || fractionX100 <= 0 {
		return false
	}
	if remaining <= 0 || remaining > budget {
		remaining = budget
	}
	return remaining*100 < budget*fractionX100
}

// soundUnitHeld reports whether any of the qty units of a garment kind is above
// the threadbare line: a fresh one, the one in use, or a worn spare.
func soundUnitHeld(budget, qty, inUse int, wornSpares []int, fractionX100 int) bool {
	worn := wornSpares
	if inUse > 0 {
		worn = append([]int{inUse}, wornSpares...)
	}
	return qty > len(worn) || slices.ContainsFunc(worn, func(left int) bool {
		return !garmentUnitThreadbare(budget, left, fractionX100)
	})
}

// IsWorkGarment reports whether kind is a working garment — a wearable garment
// (WearMinutes > 0) that does NOT carry `warms` (LLM-589). The split is what
// keeps the two clothing cues from covering the same ground: outerwear
// (coat/cloak) is the cold self-line's business, and everything else worn at
// labour (linens, woolens, homespun) is the working-clothes cue's.
//
// Derived from capability + budget rather than a hardcoded kind list, matching
// ResolveWarmGarmentTier's posture — a garment added to the catalog later joins
// the right cue on its own, with no code change and no name to keep in sync.
// It also avoids modelling who may wear what: an actor needs SOME sound working
// garment, not a gendered one, and the engine carries no sex to gate that on.
func IsWorkGarment(kinds map[ItemKind]*ItemKindDef, kind ItemKind) bool {
	def := kinds[kind]
	return def != nil && def.WearMinutes > 0 && !def.HasCapability(CapabilityWarms)
}

// ResolveWorkGarmentTier grades whether the actor has something fit to work in,
// accounting for wear (LLM-589). Same shape and the same tiers as
// ResolveWarmGarmentTier — best across every working kind held, any unit above
// the threadbare line reads SOUND — so the
// two clothing surfaces grade wear identically and can never disagree about what
// "worn thin" means. Pure over the maps + threshold so the perception build and
// any live read resolve the same tier from the same inputs.
func ResolveWorkGarmentTier(kinds map[ItemKind]*ItemKindDef, inventory, garmentWear map[ItemKind]int, wornSpares map[ItemKind][]int, thresholdFractionX100 int) WarmGarmentTier {
	best := WarmGarmentNone
	for kind, qty := range inventory {
		if qty <= 0 || !IsWorkGarment(kinds, kind) {
			continue
		}
		if best < WarmGarmentThreadbare {
			best = WarmGarmentThreadbare
		}
		if soundUnitHeld(kinds[kind].WearMinutes, qty, garmentWear[kind], wornSpares[kind], thresholdFractionX100) {
			return WarmGarmentSound
		}
	}
	return best
}

// ResolveWarmGarmentTier grades the cold relief the actor's warms garments give,
// accounting for wear (LLM-422). The best tier across every warms kind held wins:
// a kind is SOUND if any unit held is above the threadbare line; THREADBARE if
// held but only as worn-thin units; NONE if no warms garment at all. Pure over the
// maps + the threshold fraction so the live sweep (actorWarmGarmentTier)
// and perception (actorSnapWarmGarmentTier) resolve the SAME tier from the same
// inputs — the shared-predicate posture (sim.AtBusiness).
func ResolveWarmGarmentTier(kinds map[ItemKind]*ItemKindDef, inventory, garmentWear map[ItemKind]int, wornSpares map[ItemKind][]int, thresholdFractionX100 int) WarmGarmentTier {
	best := WarmGarmentNone
	for kind, qty := range inventory {
		if qty <= 0 {
			continue
		}
		def := kinds[kind]
		if def == nil || !def.HasCapability(CapabilityWarms) {
			continue
		}
		// Holding any warms garment is at least threadbare-tier relief.
		if best < WarmGarmentThreadbare {
			best = WarmGarmentThreadbare
		}
		// Sound is the top tier, so the first sound kind short-circuits.
		if soundUnitHeld(def.WearMinutes, qty, garmentWear[kind], wornSpares[kind], thresholdFractionX100) {
			return WarmGarmentSound
		}
	}
	return best
}

// actorWarmGarmentTier grades the live actor's warms-garment cold relief over the
// world catalog + settings — the sim-side read behind coldRatePerMinuteX100's
// tiered outdoor-storm cap (LLM-422).
func actorWarmGarmentTier(w *World, a *Actor) WarmGarmentTier {
	return ResolveWarmGarmentTier(w.ItemKinds, a.Inventory, a.GarmentWear, a.WornSpares, w.Settings.GarmentThreadbareFractionX100)
}

// garmentWearResult reports one sweep's wear on one garment kind, for the sweep's
// telemetry (touched count) and tests. No player-facing narration: unlike a
// produce tool result, garment wear happens in the background of a work sweep,
// so its escalation surfaces through perception's threadbare cue, not a per-tick
// message.
type garmentWearResult struct {
	Item        ItemKind
	MinutesLeft int  // worked minutes remaining on the in-use unit after this draw
	Spent       bool // this draw used up at least one unit (inventory already decremented)
	OnHand      int  // units still in inventory after any spend (includes the in-use one)
}

// applyGarmentWear draws `minutes` of worked wear off the actor's in-use unit of
// a garment kind (the worked-minute sibling of applyToolWear). A missing/zero
// wear entry takes up a fresh unit at full budget first (an entry above budget
// clamps — the live-retune-down case). Each time the in-use unit reaches 0 it is
// spent (inventory -1, delete-on-zero) and the next unit is taken up; wear stops
// once the bearer runs out of the garment (you can't wear what you no longer
// hold — the leftover wear is lost, not banked). budget must be > 0 (the caller
// gates on GarmentWearMinutes); minutes > 0.
func applyGarmentWear(a *Actor, kind ItemKind, budget, minutes int) garmentWearResult {
	onHand := a.Inventory[kind]
	if onHand <= 0 || budget <= 0 || minutes <= 0 {
		return garmentWearResult{Item: kind, MinutesLeft: a.GarmentWear[kind], OnHand: onHand}
	}
	if a.GarmentWear == nil {
		a.GarmentWear = make(map[ItemKind]int)
	}
	wear := a.GarmentWear[kind]
	if wear <= 0 {
		wear = a.takeUpUnit(kind, onHand, budget)
	}
	wear = min(wear, budget) // a live retune down
	spent := 0
	for minutes > 0 {
		if minutes < wear {
			wear -= minutes
			break
		}
		// minutes >= wear: the in-use unit is worn through.
		minutes -= wear
		spent++
		if spent >= onHand {
			// Out of this garment — the last unit is gone; drop any leftover wear.
			wear = 0
			break
		}
		wear = a.takeUpUnit(kind, onHand-spent, budget)
	}
	if spent > 0 {
		a.Inventory[kind] -= spent
		if a.Inventory[kind] <= 0 {
			a.removeStock(kind)
		}
	}
	// Persist a partially-worn in-use unit; drop the entry when it's fresh
	// (wear == budget → canonical "no entry = fresh"), spent out, or unbacked.
	if wear > 0 && wear < budget && a.Inventory[kind] > 0 {
		a.GarmentWear[kind] = wear
	} else {
		delete(a.GarmentWear, kind)
	}
	return garmentWearResult{Item: kind, MinutesLeft: a.GarmentWear[kind], Spent: spent > 0, OnHand: a.Inventory[kind]}
}

// actorWearsGarments reports whether this actor wears (and so degrades) the
// garments they carry right now — the eligibility gate for the wear sweep.
// nowMinute is the village-local minute of day (localMinuteOfDay), which the
// business-person arm compares against the actor's shift window.
//
// Two conditions, both required:
//   - NOT a clothing STOCKHOLDER. The distributor and the visiting factor hold
//     garments as sale stock, not clothing they wear; inventory carries no
//     personal-vs-stock split, so their stock would otherwise wear out from them
//     standing a shift. They are the only clothing sellers (the factor deals only
//     with the distributor; everyone else buys from the distributor), so excluding
//     exactly these two keeps all sale stock pristine — resolved by existing role
//     predicates, no hardcoded ids.
//   - In a WORKING posture. Occupation/activity drives wear (Jeff): inside the
//     shift window and awake (the business-person case — a keeper wears his
//     working clothes through the whole working day, errands included),
//     fulfilling a hired labor stint (StateLaboring), at their post with a
//     production batch under way, or mid a timed source activity. An off-shift
//     idler, an unscheduled actor between jobs, and anyone asleep or resting
//     wear nothing.
//
// The one uncovered corner (documented, not a current case): an actor who BOTH
// holds clothing as sale stock AND does exertion work would wear a unit of stock.
// No live actor does both — the distributor is pure commerce and is excluded here
// regardless. The stall-wear "one wearable business per owner" convention has the
// same shape.
func actorWearsGarments(w *World, a *Actor, nowMinute int) bool {
	if a == nil {
		return false
	}
	return wearsGarments(
		ActorHasTradeErrand(a),
		ActorIsDistributor(w.VillageObjects, a.WorkStructureID),
		OnShiftAtMinute(a.ScheduleStartMin, a.ScheduleEndMin, nowMinute),
		a.State,
		actorBatchPinnedAtPost(a),
		a.SourceActivity != nil,
	)
}

// wearsGarments is the ONE definition of the garment-wear audience, stated over
// plain facts so the two views of an actor share it rather than each spelling it
// out: the live *Actor the wear sweep walks, and the *ActorSnapshot the
// perception layer reads (SnapshotWearsGarments). The cue that tells an actor his
// clothes are going must speak to exactly the set whose clothes are actually
// going, and two hand-copied predicates drift the first time either is edited.
//
// onShift is the business-person case (LLM-595): inside the actor's own shift
// window (OnShiftAtMinute — nil schedule bounds read as never on shift). This is
// a DERIVED fact, not an ActorState: the engine's soft state model never
// maintained a "working" state (the old StateWorking constant was declared but
// never assigned, so this arm of the audience never fired). Deliberately NOT
// gated on being at the workplace: a keeper in working hours wears his working
// clothes through the whole working day — including the walk to the store this
// very cue sends him on, where an at-post gate would silence the co-present
// buy-here imperative right at the seller (the LLM-589 dead-spot). The arm is
// gated on being awake instead: a keeper asleep or on a break mid-shift is not
// working, and his clothes take no wear from it.
//
// Sleep and rest are checked before every activity arm, not only the shift arm
// (LLM-1121): an activity can stay open on an actor who has gone to bed.
//
// producing means an open batch with its maker at their post, not merely an open
// batch. A batch advances only at the post (produceTickGate) and stays open until
// it lands, so a keeper who goes home mid-batch carries a paused one that is no
// work at all.
func wearsGarments(hasTradeErrand, isDistributor, onShift bool, state ActorState, producing, inSourceActivity bool) bool {
	if hasTradeErrand || isDistributor {
		return false
	}
	if state == StateSleeping || state == StateResting {
		return false
	}
	return onShift || state == StateLaboring || producing || inSourceActivity
}

// SnapshotWearsGarments is actorWearsGarments over a published snapshot — the
// same audience, resolved from the fields Snapshot carries. Exported for the
// perception layer (LLM-589), which renders the working-clothes cue and must not
// address anyone the sweep doesn't touch.
//
// Two known-narrow reads of the live predicate, both deliberate:
//
//   - The trade-errand exemption keys on VisitorState.Trade, NOT on being a
//     visitor at all. A passer-through with no errand wears his coat like anyone
//     else (see ActorHasTradeErrand) and is owed the cue like anyone else.
//   - Snapshot.SourceActivityKind is gated world-side on BusyAtSource, so an
//     expired-but-unswept activity window reads as not-engaged here while the
//     live sweep (a.SourceActivity != nil) still counts it. That gap is one
//     completion sweep wide and the snapshot's reading is the more honest of the
//     two, so it is left alone rather than papered over.
//
// A third, one-minute-wide gap comes with the business-person arm: the live
// sweep reads the clock at sweep time while this reads the publish-time
// LocalMinuteOfDay, so right at a shift boundary the two can disagree for one
// tick. Same acceptable-staleness shape as the BusyAtSource gap above.
func SnapshotWearsGarments(snap *Snapshot, a *ActorSnapshot) bool {
	if snap == nil || a == nil {
		return false
	}
	return wearsGarments(
		a.VisitorState != nil && a.VisitorState.Trade != nil,
		ActorIsDistributor(snap.VillageObjects, a.WorkStructureID),
		snap.LocalMinuteOfDay != nil &&
			OnShiftAtMinute(a.ScheduleStartMin, a.ScheduleEndMin, *snap.LocalMinuteOfDay),
		a.State,
		// actorBatchPinnedAtPost, over the snapshot's fields.
		a.WorkStructureID != "" && a.InsideStructureID == a.WorkStructureID && a.ProductionItem != "",
		a.SourceActivityKind != "",
	)
}

// WearGarments returns a Command that applies elapsedMinutes of garment wear to
// every working actor's in-use garment units. Driven once a minute by
// RunGarmentWearTicker; the elapsed count is capped there so a stalled ticker
// resuming can't shock-apply a backlog (the cold/needs no-catch-up posture — the
// sweep just resumes). now anchors the shift-window check of the business-person
// arm (LLM-595). Returns the number of actors whose garments moved, for the
// ticker telemetry.
func WearGarments(now time.Time, elapsedMinutes int) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if elapsedMinutes <= 0 {
				return 0, nil
			}
			per := w.Settings.GarmentWearPerMinute
			if per <= 0 {
				return 0, nil // wear disabled (off-switch)
			}
			nowMinute := localMinuteOfDay(w, now)
			draw := per * elapsedMinutes
			touched := 0
			for _, a := range w.Actors {
				if !actorWearsGarments(w, a, nowMinute) {
					continue
				}
				worn := false
				// Deleting the current key mid-range is legal in Go, and
				// applyGarmentWear only ever deletes the kind it is passed, so
				// this range is safe.
				for kind, qty := range a.Inventory {
					if qty <= 0 {
						continue
					}
					budget := GarmentWearMinutes(w.ItemKinds, kind)
					if budget <= 0 {
						continue // not a wearable garment
					}
					applyGarmentWear(a, kind, budget, draw)
					worn = true
				}
				if worn {
					touched++
				}
			}
			return touched, nil
		},
	}
}

// GarmentWearTickerInterval is how often RunGarmentWearTicker wakes. One minute
// matches the cold/tiredness cadence — fine enough for the slow economic
// pressure of clothing wearing out, trivially cheap over the actor set.
const GarmentWearTickerInterval = time.Minute

// RunGarmentWearTicker owns the garment-wear sweep goroutine. Wakes every
// GarmentWearTickerInterval and applies exactly one minute of wear — no catch-up
// across a stall (the sweep resumes rather than shock-applying a backlog, the
// cold ticker's LLM-393 posture).
//
// It also re-dresses players in what they still hold (ReconcilePCOutfits,
// LLM-710): once at start, so a player's outfit as loaded from its row does
// not show pieces sold before a restart, and after each wear tick, which is
// one of the ways a piece leaves a player's inventory.
//
// Last, at start and after each tick, it tells clients whose clothes look different
// now (AnnounceAppearances, LLM-1067).
func RunGarmentWearTicker(ctx context.Context, w *World) {
	reconcileOutfits := func() {
		if _, err := w.SendContext(ctx, ReconcilePCOutfits()); err != nil && ctx.Err() == nil {
			log.Printf("sim/garment_wear: outfit reconcile failed: %v", err)
		}
	}
	appearances := func() {
		if _, err := w.SendContext(ctx, AnnounceAppearances()); err != nil && ctx.Err() == nil {
			log.Printf("sim/garment_wear: appearances failed: %v", err)
		}
	}
	reconcileOutfits()
	appearances()
	t := time.NewTicker(GarmentWearTickerInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.beatTicker("garment_wear")
			if _, err := w.SendContext(ctx, WearGarments(time.Now(), 1)); err != nil && ctx.Err() == nil {
				log.Printf("sim/garment_wear: wear tick failed: %v", err)
			}
			reconcileOutfits()
			appearances()
		}
	}
}
