package sim

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// Object-refresh — in-memory port of engine/object_refresh.go and
// engine/object_refresh_tick.go.
//
// Two mechanisms work together:
//
//  1. ApplyObjectRefreshAtArrival — when an actor arrives at a village
//     object within tolerance of a refresh-tagged object, the object's
//     configured attribute drops apply to the actor. Multi-attribute
//     objects (shaded oak: tiredness + hunger) apply all rows. Finite-
//     supply rows (well with available_quantity=10) decrement; depleted
//     rows are silent skips. Per-row dwell config (ZBBS-172) seeds an
//     actor_dwell_credit upsert for the per-minute dwell tick to honor.
//
//  2. RunObjectRefreshRegen — wakes every minute. continuous-mode rows
//     accrue one unit every (period_hours / max_quantity) hours; periodic-
//     mode rows jump to max_quantity once period_hours have elapsed since
//     the anchor. Both clamp at max_quantity.
//
// SPATIAL LOOKUP. ApplyObjectRefreshAtArrival resolves the loitering
// object via resolveLoiteringObject (the v2 port of v1
// resolveLoiteringStructure: nearest named object whose loiter pin is
// within LoiterAttributionTiles king's-move tiles of the actor), then
// checks that object for refresh rows. This is the faithful v1 reverse
// lookup; the earlier Euclidean-tolerance stub is gone.

// RefreshMode controls how a finite-supply refresh row replenishes.
type RefreshMode string

const (
	// RefreshModeContinuous accrues one unit every (RefreshPeriodHours /
	// MaxQuantity) hours. Wells, berry bushes — smooth recharge.
	RefreshModeContinuous RefreshMode = "continuous"
	// RefreshModePeriodic jumps to MaxQuantity once RefreshPeriodHours
	// have elapsed since LastRefreshAt. Crops, harvests — discrete refill.
	RefreshModePeriodic RefreshMode = "periodic"
)

// ObjectRefresh is one (object, attribute) refresh policy. The legacy
// schema uses (object_id, attribute) as the composite key; in sim the
// owning VillageObject carries them as a slice (per-aggregate model).
type ObjectRefresh struct {
	Attribute NeedKey
	Amount    int // negative — the decrement applied to the actor on arrival

	// Optional finite supply. AvailableQuantity == nil means infinite —
	// no decrement, no regen, the well never runs dry. When non-nil,
	// MaxQuantity must also be non-nil (paired by the legacy CHECK
	// constraint).
	AvailableQuantity  *int
	MaxQuantity        *int
	RefreshMode        RefreshMode
	RefreshPeriodHours *int
	LastRefreshAt      *time.Time // regen anchor; nil = stamp on first tick

	// Optional dwell-credit config (ZBBS-172). When set, the arrival also
	// upserts an actor_dwell_credit row so subsequent dwell ticks credit
	// the actor while they stay at the object.
	DwellDelta         *int // negative
	DwellPeriodMinutes *int

	// GatherItem, when non-empty, marks this refresh row's source object as
	// HARVESTABLE (ZBBS-WORK-328): an actor loitering at the owning village
	// object can mint GatherItem into their inventory — an NPC via the
	// `gather` tool, a PC via POST /api/village/pc/gather. Both actor kinds
	// draw down the SAME AvailableQuantity counter (one shared stock per
	// source) and the regen tick refills it. Empty = not gatherable (the
	// common case; most refresh rows are consume-in-place only).
	//
	// The yield rides on the same refresh row as the arrival need-drop: a well
	// or an eat+pick bush is one shared stock — drinking in place and filling a
	// pail both deplete it. A gather row MAY also be PURE-MATERIAL (yield-only):
	// it carries Amount == 0 (see IsYieldOnly), so arrival applies no need and
	// stamps no dwell, while Gather still harvests it and the regen tick still
	// refills its finite supply — the forage-to-sell mode (LLM-24). The row's
	// Amount is the mode readout: < 0 = eat+pick (well=thirst, bush=hunger),
	// == 0 = forage-to-sell.
	GatherItem ItemKind
}

// IsGatherable reports whether an actor can harvest a portable item from
// this refresh row's source (the `gather` tool / pc/gather). ZBBS-WORK-328.
// Trim-aware: a whitespace-only gather_item (hand/admin-edited) is NOT
// gatherable, so it never advertises the tool or renders a cue only to be
// rejected at command time by resolveItemKind.
func (r *ObjectRefresh) IsGatherable() bool {
	return strings.TrimSpace(string(r.GatherItem)) != ""
}

// IsFinite reports whether this refresh row has a tracked supply.
func (r *ObjectRefresh) IsFinite() bool {
	return r.AvailableQuantity != nil
}

// HasStock reports whether this row has anything left to give: an infinite
// (untracked-supply) row always does; a finite row only with a positive count.
// The AvailableQuantity nil-check is belt-and-suspenders even though IsFinite()
// == (AvailableQuantity != nil) — a finite row with a nil count reads as
// depleted/malformed, never a panic. The single source of truth for the stock
// half of the gather predicate, shared by FirstGatherableRow (the command path)
// and findGatherableCue (the perception cue) so they never disagree (LLM-98).
func (r *ObjectRefresh) HasStock() bool {
	return !r.IsFinite() || (r.AvailableQuantity != nil && *r.AvailableQuantity > 0)
}

// IsYieldOnly reports whether this is a pure-material gather source — a row
// that mints GatherItem into inventory with NO consume-in-place need drop and
// no dwell. Such a row carries Amount == 0: ApplyObjectRefreshAtArrival skips
// it (no need applied, no dwell credit, no arrival supply decrement) while
// Gather still harvests it and the regen tick still refills its finite supply.
// This is the forage-to-sell mode (LLM-24); a need-bearing gather row
// (Amount < 0) is eat+pick. The DB CHECK and ValidateObjectRefreshes both
// enforce that a zero-amount row is legal only when it is gatherable.
func (r *ObjectRefresh) IsYieldOnly() bool {
	return r.Amount == 0 && r.IsGatherable()
}

// IsInfiniteInPlaceNeed reports whether this row satisfies a need in place and
// never runs dry: a need-bearing row (Amount < 0) with an untracked (infinite)
// supply — a well's drink row is the canonical case. It means the OWNING object
// stays usable in place even when a SEPARATE finite gather row on the same
// object (the well's water-pail forage) is spent, so the client must not paint
// that object "picked clean" (LLM-282). Nil-safe.
func (r *ObjectRefresh) IsInfiniteInPlaceNeed() bool {
	return r != nil && r.Amount < 0 && !r.IsFinite()
}

// npcAutoAppliesRefreshRow reports whether an NPC's in-place refresh paths
// (arrival, dwell re-arm) may auto-apply row r: a need-bearing row that is
// NOT a bush row. A bush row — finite AND gatherable, the eat+pick shape —
// is gather->consume territory for an NPC (LLM-87): the NPC has the tools
// and decides for itself how much to take, so no in-place path may draw it.
// Yield-only rows (Amount == 0) never auto-apply for anyone. PCs are not
// gated by this — they have no gather->consume loop for eating in place.
// Nil-safe. LLM-288.
func npcAutoAppliesRefreshRow(r *ObjectRefresh) bool {
	return r != nil && r.Amount < 0 && !(r.IsFinite() && r.IsGatherable())
}

// IsForageToSellFor reports whether this row is a forage-to-sell source for item:
// a finite (tracked-supply) yield-only gather row whose GatherItem is item. This
// is the single row-shape predicate behind BOTH the forage WARRANT's actionability
// gate (sim — VillageObject.HasForageSourceFor → actorRemembersForageSource) and
// the forage CUE's bush scan (VillageObject.ForageStock), so the wake and
// the "## Your bushes to harvest" section can never disagree on what counts as a
// harvestable own-bush (a forage warrant must not fire against a section that
// won't render — code_review LLM-90). Nil-safe.
func (r *ObjectRefresh) IsForageToSellFor(item ItemKind) bool {
	return r != nil && r.IsFinite() && r.IsYieldOnly() && r.GatherItem == item && !r.spentStore()
}

// spentStore reports an empty store: a finite row with no regrow period, such as the corn
// crib between its last ear and the next harvest (LLM-1623). Nothing comes back by itself,
// so its owner is neither woken for it nor told to check back later, as he is for a bush.
func (r *ObjectRefresh) spentStore() bool {
	return r.RefreshPeriodHours == nil && !r.HasStock()
}

// IsStore reports a source of goods that never refills by itself, such as the corn crib. What
// is taken from it is gone until somebody fills it, so it is not picked clean like a bush
// (HarvestQty). A tree or a crop has a regrow period and is none. Nil-safe.
func (r *ObjectRefresh) IsStore() bool {
	return r != nil && r.IsFinite() && r.IsYieldOnly() && r.RefreshPeriodHours == nil
}

// HarvestQty is how much one harvest takes from row, for somebody with this restock policy who
// owns these goods in all, and can carry load more of what row gives (GatherLoad). StartHarvest and the cue at the source both ask it, so nobody is offered a
// store that he has no room for.
//
//   - A source that grows back is picked clean (LLM-87).
//   - From a store he takes what he still has room for under his forage line (LLM-1654): the
//     village lives on it for a year. 0 when he has no room. Without a line, or with one that
//     has no cap, a trip is the limit.
//   - A source without a count gives one.
func HarvestQty(row *ObjectRefresh, policy *RestockPolicy, owned map[ItemKind]int, load int) int {
	switch {
	case row == nil || !row.HasStock():
		return 0
	case !row.IsFinite():
		return 1
	case !row.IsStore():
		return *row.AvailableQuantity
	}
	room, good := load, ItemKind(strings.TrimSpace(string(row.GatherItem)))
	for _, line := range policy.ForageEntries() {
		if ItemKind(strings.TrimSpace(string(line.Item))) == good && line.Cap() > 0 {
			room = line.Cap() - owned[good]
			break
		}
	}
	return max(0, min(room, load, *row.AvailableQuantity))
}

// MaxRefreshAttributeLen caps a refresh row's attribute name, matching the
// object_refresh.attribute varchar(32) column in the prod baseline.
const MaxRefreshAttributeLen = 32

// MaxGatherItemLen caps a refresh row's gather_item name, matching the
// object_refresh.gather_item varchar(32) column (ZBBS-WORK-328). The item is
// validated against the live catalog at gather time, not here — this is just
// the column-width guard so the editor's set-refresh route returns a clean 400
// rather than a Postgres truncation error at the next checkpoint.
const MaxGatherItemLen = 32

// ErrInvalidRefresh is returned by ValidateObjectRefreshes when a proposed
// refresh row set fails validation (→ 400 at the HTTP layer). The detail is
// wrapped via fmt.Errorf("%w: ...") so callers map it by errors.Is while still
// surfacing which row/field was wrong.
var ErrInvalidRefresh = errors.New("invalid object refresh")

// ValidateObjectRefreshes checks a proposed refresh row set against the
// object_refresh CHECK constraints (migrations/schema.sql) and the sim's
// finite/regen/dwell invariants, so the editor's set-refresh route returns a
// clean 400 rather than a generic 500 from a Postgres constraint violation at
// the next checkpoint. Returns ErrInvalidRefresh on the first violation.
//
// Rules:
//   - attribute: non-empty, <= MaxRefreshAttributeLen runes, a known need
//     (FindNeed — mirrors the refresh_attribute FK), and unique within the set
//     (the (object_id, attribute) primary key).
//   - amount: < 0 (object_refresh_amount_negative) — it is the decrement
//     applied to the actor on arrival, not a restoration.
//   - finite pair: available_quantity and max_quantity are both set or both nil
//     (quantity_pair). When set: available >= 0 (quantity_nonneg), max > 0
//     (max_positive), available <= max (available_le_max).
//   - regen only when finite: an infinite row (available_quantity nil) carries
//     no supply to replenish, so it must omit refresh_mode and
//     refresh_period_hours. A finite row's mode must be "continuous" or
//     "periodic" (mode_check); its period, when set, must be > 0
//     (period_positive) — a finite row may legitimately omit the period to mean
//     "depletes and never refills".
//   - dwell pair: dwell_delta and dwell_period_minutes are both set or both nil
//     (dwell_pair). When set: dwell_delta < 0 (dwell_amount_negative),
//     dwell_period_minutes > 0 (dwell_period_positive).
func ValidateObjectRefreshes(rows []*ObjectRefresh) error {
	seen := make(map[NeedKey]bool, len(rows))        // need rows, unique per attribute
	seenGather := make(map[ItemKind]bool, len(rows)) // clean yield rows, unique per gather_item
	for _, r := range rows {
		if r == nil {
			return fmt.Errorf("%w: nil refresh row", ErrInvalidRefresh)
		}

		// label names the row in error messages: its need when it carries one, else
		// its gather item — a yield-only row now carries no attribute (LLM-264).
		label := string(r.Attribute)
		if label == "" {
			label = "gather:" + string(r.GatherItem)
		}

		// The attribute is optional on a yield-only row (LLM-264 — the column is
		// nullable, since such a row eases no need) but REQUIRED on a need-bearing
		// row (checked in the amount branch below). Whenever an attribute IS present
		// — on either row type — it must be a known, unique need, mirroring the
		// refresh_attribute FK and the (object_id, attribute) unique constraint.
		if r.Attribute != "" {
			if utf8.RuneCountInString(string(r.Attribute)) > MaxRefreshAttributeLen {
				return fmt.Errorf("%w: attribute %q exceeds %d characters", ErrInvalidRefresh, r.Attribute, MaxRefreshAttributeLen)
			}
			if _, known := FindNeed(r.Attribute); !known {
				return fmt.Errorf("%w: unknown attribute %q", ErrInvalidRefresh, r.Attribute)
			}
			if seen[r.Attribute] {
				return fmt.Errorf("%w: duplicate attribute %q", ErrInvalidRefresh, r.Attribute)
			}
			seen[r.Attribute] = true
		}

		// amount is the mode discriminant (LLM-24): < 0 = need-bearing (decrements
		// the actor on arrival), == 0 = yield-only (forage-to-sell, no need applied),
		// > 0 = invalid (it would RAISE a need). A yield-only row must be gatherable
		// and carry no dwell (arrival skips it, so a dwell credit could never be
		// stamped); a need-bearing row must name the need it eases.
		if r.Amount > 0 {
			return fmt.Errorf("%w: amount for %q must be negative", ErrInvalidRefresh, label)
		}
		if r.Amount == 0 {
			if !r.IsGatherable() {
				return fmt.Errorf("%w: amount for %q may be zero only on a gather source (set gather_item)", ErrInvalidRefresh, label)
			}
			if r.DwellDelta != nil || r.DwellPeriodMinutes != nil {
				return fmt.Errorf("%w: yield-only gather source %q must not configure a dwell", ErrInvalidRefresh, label)
			}
			// A clean yield-only row (no attribute) is unique per (object,
			// gather_item), mirroring the object_refresh_yield_key partial index. A
			// legacy yield row still carrying an attribute is deduped by that
			// attribute in the need branch above (object_refresh_need_key).
			if r.Attribute == "" {
				if seenGather[r.GatherItem] {
					return fmt.Errorf("%w: duplicate yield-only gather item %q", ErrInvalidRefresh, r.GatherItem)
				}
				seenGather[r.GatherItem] = true
			}
		} else if r.Attribute == "" {
			return fmt.Errorf("%w: attribute is required on a need-bearing (amount < 0) row", ErrInvalidRefresh)
		}

		if (r.AvailableQuantity == nil) != (r.MaxQuantity == nil) {
			return fmt.Errorf("%w: available_quantity and max_quantity for %q must both be set or both omitted", ErrInvalidRefresh, label)
		}
		if r.AvailableQuantity != nil {
			if *r.AvailableQuantity < 0 {
				return fmt.Errorf("%w: available_quantity for %q must be >= 0", ErrInvalidRefresh, label)
			}
			if *r.MaxQuantity <= 0 {
				return fmt.Errorf("%w: max_quantity for %q must be > 0", ErrInvalidRefresh, label)
			}
			if *r.AvailableQuantity > *r.MaxQuantity {
				return fmt.Errorf("%w: available_quantity for %q cannot exceed max_quantity", ErrInvalidRefresh, label)
			}
		}

		if r.IsFinite() {
			switch r.RefreshMode {
			case RefreshModeContinuous, RefreshModePeriodic:
			default:
				return fmt.Errorf(`%w: refresh_mode for %q must be "continuous" or "periodic"`, ErrInvalidRefresh, label)
			}
			if r.RefreshPeriodHours != nil && *r.RefreshPeriodHours <= 0 {
				return fmt.Errorf("%w: refresh_period_hours for %q must be > 0", ErrInvalidRefresh, label)
			}
		} else {
			if r.RefreshMode != "" {
				return fmt.Errorf("%w: refresh_mode for %q is only valid on a finite (available/max) row", ErrInvalidRefresh, label)
			}
			if r.RefreshPeriodHours != nil {
				return fmt.Errorf("%w: refresh_period_hours for %q is only valid on a finite (available/max) row", ErrInvalidRefresh, label)
			}
		}

		if (r.DwellDelta == nil) != (r.DwellPeriodMinutes == nil) {
			return fmt.Errorf("%w: dwell_delta and dwell_period_minutes for %q must both be set or both omitted", ErrInvalidRefresh, label)
		}
		if r.DwellDelta != nil {
			if *r.DwellDelta >= 0 {
				return fmt.Errorf("%w: dwell_delta for %q must be negative", ErrInvalidRefresh, label)
			}
			if *r.DwellPeriodMinutes <= 0 {
				return fmt.Errorf("%w: dwell_period_minutes for %q must be > 0", ErrInvalidRefresh, label)
			}
		}

		if utf8.RuneCountInString(string(r.GatherItem)) > MaxGatherItemLen {
			return fmt.Errorf("%w: gather_item %q for %q exceeds %d characters", ErrInvalidRefresh, r.GatherItem, label, MaxGatherItemLen)
		}
	}
	return nil
}

// cloneObjectRefresh returns a deep copy of r so stored world state never
// aliases a caller-owned ObjectRefresh or its pointer fields, and so a result
// snapshot read off the world goroutine can't race the regen tick mutating a
// live row's AvailableQuantity.
func cloneObjectRefresh(r *ObjectRefresh) *ObjectRefresh {
	c := *r // value fields: Attribute, Amount, RefreshMode, GatherItem
	c.AvailableQuantity = copyIntPtr(r.AvailableQuantity)
	c.MaxQuantity = copyIntPtr(r.MaxQuantity)
	c.RefreshPeriodHours = copyIntPtr(r.RefreshPeriodHours)
	c.LastRefreshAt = copyTimePtr(r.LastRefreshAt)
	c.DwellDelta = copyIntPtr(r.DwellDelta)
	c.DwellPeriodMinutes = copyIntPtr(r.DwellPeriodMinutes)
	return &c
}

// copyTimePtr returns a fresh pointer to a copy of *p, or nil when p is nil.
func copyTimePtr(p *time.Time) *time.Time {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// intPtrEqual reports whether two *int hold the same value (both nil counts as
// equal). Used to decide whether a refresh row's regen schedule is unchanged.
func intPtrEqual(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// HasDwell reports whether this row also credits per-minute dwell.
func (r *ObjectRefresh) HasDwell() bool {
	return r.DwellDelta != nil && r.DwellPeriodMinutes != nil
}

// RefreshHit is one applied attribute drop returned by
// ApplyObjectRefreshAtArrival — used by audit logging and (when ported)
// the Hub broadcast.
type RefreshHit struct {
	ObjectID  VillageObjectID
	Attribute NeedKey
	Amount    int // amount actually applied (matches the row Amount)
	NewValue  int // post-clamp actor need value
}

// ArrivalRefreshResult is the command-reply payload — hits applied plus
// any dwell credits that were stamped/refreshed.
type ArrivalRefreshResult struct {
	ObjectID VillageObjectID
	Hits     []RefreshHit
}

// ApplyObjectRefreshAtArrival returns a Command that resolves the village
// object the actor is loitering at (resolveLoiteringObject, Chebyshev <= 1
// tile to the loiter pin), and — if that object carries refresh rows —
// applies them to the actor's needs, decrements finite supplies, and
// upserts dwell credits for any rows with dwell config.
//
// Resolves off actor.Pos directly: arrival is "this actor is now standing
// here," so the actor's own tile is the query point (no external x,y).
//
// Returns ArrivalRefreshResult with empty Hits if no named object owns the
// actor's tile, if the resolved object has no refresh rows (resolve-then-
// check, faithful to v1: loitering at a bench next to a well gets you the
// bench, not the well), or if every row was depleted / unknown attribute.
// Errors on missing actor.
//
// TODO(rewrite): the Hub/WS layer now exists (state flips ride
// object_state_changed), but a finite-supply DECREMENT here does not yet
// surface to clients — wire a supply-update broadcast (and a per-actor
// refresh-event line) over the hub when supply UI is needed.
//
// TODO(rewrite): when agent_action_log sink is wired in, append an
// 'engine'-source log row capturing the hits.
func ApplyObjectRefreshAtArrival(actorID ActorID) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			actor, ok := w.Actors[actorID]
			if !ok {
				return nil, fmt.Errorf("actor %q not found", actorID)
			}

			objID, obj := refreshObjectHere(w, actor) // the walk's target first (LLM-1064)
			if obj == nil {
				return ArrivalRefreshResult{}, nil
			}
			// Strict owner-gate (LLM-50 D2): no passive eat/refresh at an object
			// owned by someone else. A yield-only farm bush already no-ops via
			// the amount==0 branch in applyObjectRefreshEffect; this also covers
			// an owned eat-in-place source (e.g. a future owned fruit tree).
			if obj.OwnedByOther(actorID) {
				return ArrivalRefreshResult{}, nil
			}
			return applyObjectRefreshEffect(w, actorID, objID, obj, time.Now().UTC()), nil
		},
	}
}

// applyObjectRefreshEffect applies obj's refresh rows to the actor's needs,
// decrements finite supplies, upserts dwell credits (stamped at now), and
// recomputes the bush's berry/bare visual — the EFFECT half of an eat/drink in
// place. Caller has already resolved the loitering object and passed the owner
// gate. Shared by the instant ApplyObjectRefreshAtArrival primitive (now = wall
// clock) and the timed completion sweep (now = the sweep's instant, so dwell
// credits agree with the harvest path's ItemGathered.At). Returns the hits
// applied (empty when every row was depleted / yield-only / unknown-attribute).
func applyObjectRefreshEffect(w *World, actorID ActorID, objID VillageObjectID, obj *VillageObject, now time.Time) ArrivalRefreshResult {
	return applyObjectRefreshRows(w, actorID, objID, obj, nil, now)
}

// applyObjectRefreshRows is applyObjectRefreshEffect restricted to the rows keep
// accepts; a nil keep applies every row, as an arrival does. The re-drink
// (rearmDwellAtSource, LLM-1048) passes the row shape its gate checked for the
// one need it chose, so it cannot re-burst a need whose drip is already armed,
// skip the burst gap through a sibling row, or draw a PC's bush row beside a
// well's drink row. A skipped row changes nothing: no need, no stock, no
// credit, and it is not a hit (so no damage use and no free-source memory).
func applyObjectRefreshRows(w *World, actorID ActorID, objID VillageObjectID, obj *VillageObject, keep func(*ObjectRefresh) bool, now time.Time) ArrivalRefreshResult {
	actor, ok := w.Actors[actorID]
	if !ok {
		return ArrivalRefreshResult{}
	}
	if actor.Needs == nil {
		actor.Needs = make(map[NeedKey]int)
	}
	if actor.DwellCredits == nil {
		actor.DwellCredits = make(map[DwellCreditKey]*DwellCredit)
	}

	// A broken well (LLM-654) is out of use: nothing applies, whichever path
	// reached here (arrival, a timed drink landing, a dwell re-arm).
	if obj.Damaged() {
		return ArrivalRefreshResult{ObjectID: objID}
	}

	var hits []RefreshHit
	for _, r := range obj.Refreshes {
		if keep != nil && !keep(r) {
			continue // a re-drink applies only the rows its gate checked (LLM-1048)
		}
		if r.IsFinite() && *r.AvailableQuantity <= 0 {
			continue // dry well, empty bush
		}
		// LLM-87 row-level enforcement (LLM-288): an NPC never auto-consumes a
		// BUSH row (finite + gatherable eat+pick) through any in-place path —
		// arrival or dwell re-arm — it gathers->consumes instead. Filtered here,
		// at the effect, so a MIXED object (an infinite drink row beside a
		// finite eat+pick row) can keep its in-place rows working without the
		// bush row ever being auto-drawn. The call-site gates only decide
		// whether an in-place refresh is worth starting; this is what makes
		// applying it safe.
		if actor.Kind != KindPC && !npcAutoAppliesRefreshRow(r) {
			continue
		}
		if r.Amount == 0 {
			// Yield-only (forage-to-sell) gather source (LLM-24): no
			// consume-in-place need to apply, so skip the need drop, the
			// dwell upsert, and the arrival supply decrement — Gather
			// draws the stock down and the regen tick refills it. (A
			// non-gatherable zero-amount row is a misconfiguration the
			// editor validation rejects; skipping it here is the safe
			// no-op if one ever slips in.) Skipped BEFORE the need lookup
			// below: a yield-only row now carries no attribute (LLM-264),
			// so FindNeed("") would spuriously log it as an unknown
			// attribute on every arrival.
			continue
		}
		if _, known := FindNeed(r.Attribute); !known {
			log.Printf("sim/object_refresh: %s has unknown attribute %q (skipped)",
				objID, r.Attribute)
			continue
		}
		newValue := ClampNeed(actor.Needs[r.Attribute] + r.Amount)
		actor.Needs[r.Attribute] = newValue

		if r.IsFinite() {
			drawDownStock(r, 1, now)
		}

		hits = append(hits, RefreshHit{
			ObjectID:  objID,
			Attribute: r.Attribute,
			Amount:    r.Amount,
			NewValue:  newValue,
		})

		// LLM-376: only arm the open-ended dwell when the arrival application
		// left an unmet need to keep recovering. If the burst alone drove the
		// need to the floor (newValue == 0) there is nothing left to drip — and
		// a credit born AT the floor is immortal: the floor-hit terminator in
		// dwell_tick.go fires only on a preNeed>0 -> postNeed==0 transition, so a
		// credit whose need is already 0 never terminates and pins the actor with
		// a permanent "you are drinking here … until your thirst is quenched" cue
		// (Lewis stuck at the well for 3+ hours).
		if r.HasDwell() && newValue > 0 {
			key := DwellCreditKey{
				ObjectID:  objID,
				Attribute: r.Attribute,
				Source:    DwellSourceObject,
			}
			actor.DwellCredits[key] = &DwellCredit{
				ObjectID:           objID,
				Attribute:          r.Attribute,
				Source:             DwellSourceObject,
				LastCreditedAt:     now,
				RemainingTicks:     nil, // source=object: open-ended
				DwellDelta:         *r.DwellDelta,
				DwellPeriodMinutes: *r.DwellPeriodMinutes,
			}
			w.emit(&SourceDwellStarted{ActorID: actorID, ObjectID: objID, Attribute: r.Attribute, At: now})
		}
	}
	// A drink that landed is one unit toward the well's damage hazard (LLM-654).
	if len(hits) > 0 {
		accrueDamageUse(obj, 1)
	}
	// Eating in place may have drained a finite bush — recompute its
	// berries/bare visual so a picked-clean bush goes bare.
	refreshObjectBerryState(w, obj, now)
	// LLM-56: push the PC's updated needs to its HUD immediately (the hub turns
	// this into a pc_needs_changed WS frame), so each bite ticks the bar down in
	// real time instead of waiting for the next ~10s /pc/me poll — smooth
	// per-bite eating during the LLM-55 auto-repeat. PC-only (NPC needs aren't
	// client-rendered) and only when a need actually moved (hits non-empty).
	if len(hits) > 0 && actor.Kind == KindPC {
		needs := make(map[NeedKey]int, len(actor.Needs))
		for k, v := range actor.Needs {
			needs[k] = v
		}
		w.emit(&PCNeedsChanged{ActorID: actorID, Needs: needs})
	}
	// LLM-77: an NPC that just ate/drank in place here now KNOWS this is a free
	// source for each need it satisfied — durable world-memory (known_place.go).
	// This path emits no event, so capture is an inline call. Yield-only farm
	// bushes produce no hits (the amount==0 branch above), so they are never
	// recorded as a free source; the NPC gate is inside the recorder.
	recordFreeSourceExperience(actor, objID, hits, now)
	return ArrivalRefreshResult{ObjectID: objID, Hits: hits}
}

// refreshObjectHere returns the refresh object an actor's in-place effects use:
// the arrival drink, its completion re-check, the re-drink (rearmDwellAtSource)
// and the instant arrival apply. It is the object the actor's last object visit
// walked to (Actor.VisitTargetObjectID) while the actor still stands within
// LoiterAttributionTiles of its pin and it carries refresh rows; otherwise
// findRefreshObjectNear's single nearest-pin resolution.
//
// Why the walk's target wins (LLM-1064): the walk ends on the first ring tile of
// the target's pin the walker reaches, and a ring tile is 1 from that pin, so
// another named object whose pin lies within 2 tiles can win the tile in the
// nearest-pin resolver (ties by lowest id). The actor walked to the well and
// would drink nothing. The gather path settled the same question the same way
// (walkedToGatherSeed, LLM-93/618). An actor who did not walk here (placed,
// loaded from a checkpoint) has no target and keeps the nearest-pin rule.
// Outdoors only: an actor inside a building is not at an outdoor source,
// whatever its last walk was.
func refreshObjectHere(w *World, actor *Actor) (VillageObjectID, *VillageObject) {
	if actor.InsideStructureID == "" {
		if id, obj := refreshObjectAt(w, actor, actor.VisitTargetObjectID); obj != nil {
			return id, obj
		}
	}
	return findRefreshObjectNear(w, actor.Pos)
}

// refreshObjectAt returns objID's object when it is a named refresh source and
// the actor stands within LoiterAttributionTiles of its pin — move_to's own
// "already there" test — whatever object the nearest-pin resolver would pick.
// nil for an empty id, a missing or unnamed object, one with no refresh rows,
// or an actor out of reach of its pin.
func refreshObjectAt(w *World, actor *Actor, objID VillageObjectID) (VillageObjectID, *VillageObject) {
	if objID == "" {
		return "", nil
	}
	obj := w.VillageObjects[objID]
	if !obj.Attributable() || len(obj.Refreshes) == 0 || !ActorAtObjectPin(w.VillageObjects, w.Assets, actor.Pos, objID) {
		return "", nil
	}
	return objID, obj
}

// findRefreshObjectNear resolves the named village object the actor is
// loitering at (resolveLoiteringObject, attribution radius) and returns it
// only if it carries refresh rows. Resolve-then-check, faithful to v1's
// object_refresh: a single loitering object owns the tile; if it has no
// refresh rows the actor gets nothing (the resolver does NOT skip past a
// refresh-less object to a refresh-bearing one farther away). Returns
// ("", nil) when no object owns the tile or the resolved one has no rows.
func findRefreshObjectNear(w *World, actorTile TilePos) (VillageObjectID, *VillageObject) {
	id, ok := resolveLoiteringObject(w, actorTile, LoiterAttributionTiles)
	if !ok {
		return "", nil
	}
	obj := w.VillageObjects[id]
	if obj == nil || len(obj.Refreshes) == 0 {
		return "", nil
	}
	return id, obj
}

// drawDownStock reduces a finite source's supply by n (clamped at 0). If the
// source was FULL before this draw, it anchors the regrow clock to now — so a
// periodic source regrows a full period AFTER the harvest rather than snapping
// straight back on the next regen tick. Without this, a long-idle full source
// carries a regen anchor many periods in the past, so the first regen tick after
// any draw sees elapsed >= period and refills it instantly (LLM-103). No-op for
// an infinite source or a non-positive n. Callers pass the command's wall clock.
// Pairs with the keep-anchor-current-while-full step in regenObjectRefresh,
// which also covers a draw-down path that bypasses this helper.
func drawDownStock(r *ObjectRefresh, n int, now time.Time) {
	// Self-contained nil guards rather than leaning on IsFinite()'s contract: a
	// nil AvailableQuantity is an infinite source (nothing to draw), matching the
	// belt-and-suspenders posture elsewhere in this file.
	if r == nil || n <= 0 || r.AvailableQuantity == nil {
		return
	}
	wasFull := r.MaxQuantity != nil && *r.AvailableQuantity >= *r.MaxQuantity
	next := *r.AvailableQuantity - n
	if next < 0 {
		next = 0
	}
	r.AvailableQuantity = &next
	if wasFull && r.MaxQuantity != nil && next < *r.MaxQuantity {
		t := now
		r.LastRefreshAt = &t
	}
}

// regenObjectRefresh applies one regen step to all refresh rows in the
// world. Continuous-mode rows accrue units since LastRefreshAt; periodic-
// mode rows jump to MaxQuantity once enough time has elapsed. Returns the
// count of rows whose AvailableQuantity changed.
//
// Exposed as a free function (not a Command) so RunObjectRefreshRegen
// can call it inside a single command — touching many rows at once is
// fine within the world goroutine.
//
// Unexported by design (see buildWalkGrid).
func regenObjectRefresh(w *World, now time.Time) int {
	// A new month or another tier of the snow changes hundreds of looks in this one step.
	defer tellStatesTogether(w, now)()
	touched := 0
	// Before the plants take the look of the month: on December 1 what still stands in the
	// field must be in the crib before it turns to stubble (corn_harvest.go).
	bringInTheHarvest(w, now)
	for _, obj := range w.VillageObjects {
		for _, r := range obj.Refreshes {
			// An item with none in winter (factor 0, winter_regrow.go) is held
			// empty instead of regrown.
			if winterDormant(w, r, now) {
				if holdDormantRow(r, now) {
					touched++
				}
				continue
			}
			if regenRefreshRow(r, now, regrowPct(w, r, now)) {
				touched++
			}
		}
		// Regrowth may have restocked a bush from empty — recompute its
		// berries/bare visual so berries reappear once supply is back. Run for
		// every object each tick: cheap (a no-op unless the asset is berry-tagged)
		// and it self-heals any visual that drifted from its supply. This sweep is
		// also what walks a staged crop (LLM-576) through its immature stages —
		// those are dated off the regrow clock, not off a supply change, so they
		// need a recompute on a tick rather than on an event.
		refreshObjectBerryState(w, obj, now)
		refreshObjectStockState(w, obj)
	}
	// A milking animal's row is a bush's row and regrows on the same tick
	// (LLM-797); its feed bonus lands on the refill that brings it back to full.
	for _, a := range w.Actors {
		if a != nil && regenLivestockYield(a.Yield, now) {
			touched++
		}
	}
	return touched
}

// regenRefreshRow applies one regen step to a single finite row: continuous-mode
// rows accrue units since LastRefreshAt; periodic-mode rows jump to MaxQuantity
// once enough time has elapsed. Reports whether AvailableQuantity changed. Shared
// by village objects and milking animals (LLM-797).
//
// pct scales the stored period (100 = as stored): the winter regrow factor
// (winter_regrow.go, LLM-848). The anchor arithmetic below works on the scaled
// period, so a season boundary changes the pace from the next tick without
// touching the anchor.
func regenRefreshRow(r *ObjectRefresh, now time.Time, pct int) bool {
	if r == nil || !r.IsFinite() {
		return false
	}
	if r.RefreshPeriodHours == nil || *r.RefreshPeriodHours <= 0 {
		return false
	}
	period, ok := scaledRegrowPeriod(*r.RefreshPeriodHours, pct)
	if !ok {
		return false
	}
	if r.LastRefreshAt == nil {
		// Just-edited or freshly-loaded — stamp the anchor on
		// this pass, no regen until next.
		t := now
		r.LastRefreshAt = &t
		return false
	}
	if *r.AvailableQuantity >= *r.MaxQuantity {
		// Keep the anchor current while the source sits full so a later
		// draw-down starts a fresh full-period regrow. Freezing it here let
		// a long-idle finite source (anchor many periods in the past) refill
		// straight to max on the FIRST tick after any harvest — a 6h wild
		// bush, idle for days, never appeared to deplete (LLM-103).
		t := now
		r.LastRefreshAt = &t
		return false // already full
	}
	elapsed := now.Sub(*r.LastRefreshAt)
	if elapsed <= 0 {
		return false
	}
	switch r.RefreshMode {
	case RefreshModeContinuous:
		// One unit every (period_hours / max_quantity) hours.
		unitSeconds := period.Seconds() / float64(*r.MaxQuantity)
		if unitSeconds <= 0 {
			return false
		}
		units := int(math.Floor(elapsed.Seconds() / unitSeconds))
		if units <= 0 {
			return false
		}
		room := *r.MaxQuantity - *r.AvailableQuantity
		if units > room {
			units = room
		}
		next := *r.AvailableQuantity + units
		r.AvailableQuantity = &next
		// Advance anchor by exactly the consumed time, keeping
		// the sub-unit residual for the next tick.
		adv := time.Duration(float64(units) * unitSeconds * float64(time.Second))
		newAnchor := r.LastRefreshAt.Add(adv)
		r.LastRefreshAt = &newAnchor
		return true
	case RefreshModePeriodic:
		if elapsed < period {
			return false
		}
		next := *r.MaxQuantity
		r.AvailableQuantity = &next
		// Advance anchor by exactly one period so a missed
		// tick during a long outage doesn't compound multiple
		// harvests.
		newAnchor := r.LastRefreshAt.Add(period)
		r.LastRefreshAt = &newAnchor
		return true
	default:
		log.Printf("sim/object_refresh_regen: unknown mode %q on %s (skipped)",
			r.RefreshMode, r.Attribute)
		return false
	}
}

// ObjectRefreshRegenInterval is how often RunObjectRefreshRegen wakes.
// Matches legacy cadence — one minute, fine-grained enough that
// continuous-mode regen lands close to the unit boundary in most cases.
const ObjectRefreshRegenInterval = time.Minute

// RegrowObjects is one pass of the regen at now, over every object: regrowth, the harvest and
// the looks of plants, bushes and stores. It answers how many rows grew back; what the
// harvest puts into a crib does not count.
func RegrowObjects(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) { return regenObjectRefresh(w, now), nil }}
}

// RunObjectRefreshRegen owns the regen ticker goroutine. Wakes every
// ObjectRefreshRegenInterval, submits a regen command that scans every
// refresh row and applies regen per mode.
func RunObjectRefreshRegen(ctx context.Context, w *World) {
	t := time.NewTicker(ObjectRefreshRegenInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.beatTicker("object_refresh_regen")
			_, err := w.SendContext(ctx, RegrowObjects(time.Now().UTC()))
			if err != nil && ctx.Err() == nil {
				log.Printf("sim/object_refresh_regen: tick failed: %v", err)
			}
		}
	}
}
