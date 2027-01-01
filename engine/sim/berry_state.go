package sim

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// berry_state.go — derived visual state for gatherable / refreshable sources
// (LLM-12, extended for staged crops in LLM-576). Which visual a placed source
// renders is DERIVED from its finite gatherable supply — the same tag-driven
// model the day/night phase flip (world_phase.go) and structure occupancy
// (occupancy.go) use.
//
// Two tag vocabularies, checked in order:
//
//   - CROP (LLM-576): states tagged 'growth-1'..'growth-N'. The HIGHEST-numbered
//     stage is ripe and renders whenever there is stock; the lower stages render
//     while the source is spent, selected by how far the regrow period has run.
//     A forest tree (LLM-1527) is such a crop: stump, sapling, half-grown, full.
//     Its states carry a season tag as well, and stage and season are picked
//     together.
//   - BUSH (LLM-12): states tagged 'berries' + 'bare'. Binary — berries whenever
//     there is stock.
//
// An asset with season art (season_art.go, LLM-849) also picks its season look
// here: the bush's stock half and season half together, or the season look
// alone for a tree or forest prop with no stock.
//
// A fence with season art (the zigzag rail fence, LLM-1634) picks here too: the piece it
// has, in the season's look.
//
// Two more kinds of thing pick here, in calendar_art.go (LLM-1623): a plant whose look
// follows the month (corn), and a store that shows how full it is (the crib).
//
// Crop and bush derive RIPENESS from the same predicate (any finite gatherable row with
// units left), which is what keeps "looks ready" and "can be gathered"
// identical: an unripe crop has no stock, so ResolveGatherSource, the at-source
// cue and the forage move handle all refuse it for the same reason the art shows
// it green. Only the immature stages are time-derived, and they exist purely to
// render — nothing reads them.
//
// Recomputed wherever supply changes, all on the world goroutine:
//   - eating in place — ApplyObjectRefreshAtArrival decrements a finite row;
//   - picking — Gather decrements the shared stock;
//   - regrowth — regenObjectRefresh refills it.
//
// regenObjectRefresh also calls this for EVERY object on its one-minute tick
// regardless of whether supply moved, which is what advances a crop through its
// immature stages without a second sweep.
//
// A real flip emits VillageObjectStateChanged → object_state_changed, so the
// client re-renders berries appearing / vanishing, or wheat greening up.

// Asset-state tags marking the berries / bare visual variants.
const (
	TagBerries = "berries"
	TagBare    = "bare"

	// TagGrowthPrefix marks a staged crop's visual variants — 'growth-1' through
	// 'growth-N', ordered by the trailing integer. N is read from the asset, not
	// fixed here, so a crop with three stages works as well as one with five.
	TagGrowthPrefix = "growth-"
)

// refreshObjectBerryState recomputes obj's supply-derived visual and applies it
// if it changed. No-op unless the object's asset carries a recognised tag set —
// otherwise there's no defined vocabulary to pick from, so the object simply
// doesn't participate (a plain well or a decorative tree is untouched). A real
// flip emits VillageObjectStateChanged via setVillageObjectStateInline.
//
// now dates the crop stage selection; it is unused on the binary bush path.
//
// MUST be called from inside a Command.Fn (reads/writes world maps, emits).
func refreshObjectBerryState(w *World, obj *VillageObject, now time.Time) {
	if w == nil || obj == nil {
		return
	}
	if target := lookNow(w, obj, now); target != "" && target != obj.CurrentState {
		setVillageObjectStateInline(w, obj, target)
	}
}

// lookNow is the state that obj shows at now, and "" when it stays as it is. It changes
// nothing, so it also serves a plant that is not in the village yet (field_plan.go).
//
// MUST be called from inside a Command.Fn (reads world maps).
func lookNow(w *World, obj *VillageObject, now time.Time) string {
	asset, ok := w.Assets[obj.AssetID]
	if !ok || asset == nil {
		return ""
	}

	row, hasStock := gatherableSupply(obj)

	// The season looks of this month under the snow that lies now (season_art.go).
	looks := seasonLooksNow(w, now)

	target := ""
	switch {
	case hasStock && obj.Felled() && asset.StateForTag(StateFelled) != nil:
		// A felled tree lies there until its logs are taken (felling.go). Only its look
		// follows the year.
		target = seasonState(asset, StateFelled, looks)
	case len(growthStates(asset)) > 0:
		target = cropStageState(asset, row, hasStock, now, regrowPct(w, row, now), looks)
	case FollowsTheYear(asset):
		target = monthState(asset, cornMonth(w, asset, now), looks)
		if isHusked(w, asset, obj.CurrentState, target, now) {
			return ""
		}
	case fillTag(asset, row) != "":
		target = seasonState(asset, fillTag(asset, row), looks)
	case asset.StateForTag(TagFenceH) != nil:
		// A fence keeps the piece its neighbours gave it (fence.go) and takes only that
		// piece's look. One with no season art, or on a break, stays as it is.
		piece := fencePieceOfState(asset.FindState(obj.CurrentState))
		if piece == "" || !hasSeasonArt(asset) {
			return ""
		}
		target = seasonState(asset, piece, looks)
	default:
		// The stock half: a bush with berries / bare states shows one or the
		// other. stockTag stays "" for an asset that is not stock-tracked.
		stockTag := ""
		if asset.StateForTag(TagBerries) != nil && asset.StateForTag(TagBare) != nil {
			stockTag = TagBare
			if hasStock {
				stockTag = TagBerries
			}
		}
		// The season half (season_art.go): an asset with season art picks the
		// stock and the season together, under the snow that lies now.
		switch {
		case hasSeasonArt(asset):
			target = seasonState(asset, stockTag, looks)
		case stockTag != "":
			target = asset.StateForTag(stockTag).State
		default:
			return "" // not state-tracked
		}
	}
	return target
}

// gatherableSupply reports whether obj has pickable stock, and returns the row
// whose regrow clock dates the crop stage. Stock is narrower than "any finite
// row" on purpose — a source with a second, non-gatherable finite supply (e.g.
// sap) must not falsely read as ripe.
//
// The row is a finite gatherable one, stocked or not — the crop stage needs a
// clock precisely when the plant is EMPTY, so this cannot return only stocked
// rows — and it is chosen INDEPENDENTLY of which rows happen to hold stock, or a
// multi-row source would switch stage clocks as its rows empty and refill.
//
// Which one is settled by the lowest (GatherItem, Attribute) — see
// refreshOrderKey — rather than by slice position. That pair is unique per object
// under the table's two indexes (object_refresh_object_attribute_key and
// object_refresh_yield_key), so it is a total order. Moot for a crop, which
// carries exactly one gatherable row, but a bush can carry a need-bearing row
// that is ALSO gatherable (the raspberry bushes do), so the multi-row case is
// real (code_review).
//
// The pg loader now returns rows in this same order (loadAllSQLOR ORDER BY), so
// the two agree and position would in fact work. Selecting by key anyway keeps
// this correct for slices the loader did not build — the in-memory repo, test
// fixtures, anything constructing an object directly — so the rule lives with
// the code that depends on it rather than in a query it cannot see.
func gatherableSupply(obj *VillageObject) (row *ObjectRefresh, hasStock bool) {
	for _, r := range obj.Refreshes {
		if r == nil || !r.IsFinite() || !r.IsGatherable() {
			continue
		}
		if row == nil || refreshOrderKey(r) < refreshOrderKey(row) {
			row = r
		}
		// Defensive deref rather than leaning on IsFinite's contract alone.
		if r.AvailableQuantity != nil && *r.AvailableQuantity > 0 {
			hasStock = true
		}
	}
	return row, hasStock
}

// refreshOrderKey is the stable sort key for a refresh row within one object:
// gather item then attribute, NUL-joined so the pair can't alias a single
// concatenated string ("ab"+"c" vs "a"+"bc").
func refreshOrderKey(r *ObjectRefresh) string {
	return string(r.GatherItem) + "\x00" + string(r.Attribute)
}

// growthStage is one stage of a crop: its ordinal and the tag its states carry.
type growthStage struct {
	stage int
	tag   string
}

// growthStates returns asset's crop stages ordered by their trailing integer,
// or nil when the asset carries none (every non-crop asset, so this is also the
// "is this a crop?" test). A stage counts once, however many states show it: a
// forest tree has one state for each stage and season look (LLM-1527). A
// malformed or non-positive suffix is skipped rather than defaulting to a stage
// number, so a typo drops one variant instead of silently colliding with a real
// stage.
func growthStates(asset *Asset) []growthStage {
	var out []growthStage
	for i := range asset.States {
		for _, t := range asset.States[i].Tags {
			if !strings.HasPrefix(t, TagGrowthPrefix) {
				continue
			}
			n, err := strconv.Atoi(strings.TrimPrefix(t, TagGrowthPrefix))
			if err != nil || n < 1 {
				break
			}
			if !slices.ContainsFunc(out, func(g growthStage) bool { return g.stage == n }) {
				out = append(out, growthStage{stage: n, tag: t})
			}
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].stage < out[j].stage })
	return out
}

// cropStageState picks which growth stage a crop renders.
//
// Ripe (the highest stage) whenever there is stock — so a plant seeded full by
// asset_refresh_default lands ripe the moment it is placed, and a plant stays
// ripe until someone actually harvests it rather than aging out from under the
// gather cue.
//
// Spent plants walk the lower stages across the regrow period: with N stages the
// N-1 immature ones each hold period/(N-1), so the plant is visibly further along
// each time the period is a stage older. Returns "" when there is nothing sane to
// render (no stages, or a spent plant on a row with no regrow clock — leave the
// visual alone rather than snapping it to a stage the clock can't justify).
//
// pct is the regrow scale regenRefreshRow applies to the same row (the winter
// factor, LLM-848), so the stages stretch with the slower regrow and the plant
// is not shown at its last stage for weeks before it ripens.
//
// looks is the season look chain (seasonLookChain). It picks among the states of
// the stage: a sapling in snow, a half-grown maple in October (LLM-1527). A crop
// with no season art has only summer states, and every chain ends in summer.
func cropStageState(asset *Asset, row *ObjectRefresh, hasStock bool, now time.Time, pct int, looks []string) string {
	stage, ok := cropStage(growthStates(asset), row, hasStock, now, pct)
	if !ok {
		return ""
	}
	return seasonState(asset, stage.tag, looks)
}

// cropStage is the stage half of cropStageState: which of stages the plant is at.
// ok is false only for an asset without stages.
func cropStage(stages []growthStage, row *ObjectRefresh, hasStock bool, now time.Time, pct int) (stage growthStage, ok bool) {
	if len(stages) == 0 {
		return growthStage{}, false
	}
	ripe := stages[len(stages)-1]
	if hasStock {
		return ripe, true
	}
	immature := stages[:len(stages)-1]
	if len(immature) == 0 {
		return ripe, true // single-stage crop: nothing to show but the one variant
	}
	// A spent plant with no anchor has not started regrowing that we can date
	// (freshly loaded, or a hand-built row) — show it just cut.
	if row == nil || row.LastRefreshAt == nil || row.RefreshPeriodHours == nil || *row.RefreshPeriodHours <= 0 {
		return immature[0], true
	}
	// Bound the hours BEFORE converting: time.Duration is int64 nanoseconds, so
	// anything past ~292 years wraps the multiply — and it can wrap onto a
	// plausible POSITIVE value, which a post-hoc period <= 0 check would miss.
	// scaledRegrowPeriod carries that bound.
	period, valid := scaledRegrowPeriod(*row.RefreshPeriodHours, pct)
	if !valid || period <= 0 {
		return immature[0], true
	}
	elapsed := now.Sub(*row.LastRefreshAt)
	if elapsed <= 0 {
		return immature[0], true // clock skew / a future anchor: treat as just cut
	}
	// Overdue (regen has not run since the period elapsed — an outage, or a row
	// whose anchor predates the engine) holds at the last immature stage.
	// Returning here ALSO keeps the index arithmetic below overflow-free: it
	// bounds elapsed by period before any division.
	if elapsed >= period {
		return immature[len(immature)-1], true
	}
	// Divide the period into stage-width slices and count how many have passed,
	// rather than scaling elapsed by the stage count. `elapsed * len(immature)`
	// would overflow int64 for a stale enough anchor (a 1970 anchor overflows at
	// six immature stages), and the wrap goes NEGATIVE — which the upper clamp
	// alone would not catch, so it would index off the front of the slice.
	stageWidth := period / time.Duration(len(immature))
	if stageWidth <= 0 {
		return immature[0], true // more stages than the period has nanoseconds
	}
	idx := int(elapsed / stageWidth)
	if idx >= len(immature) {
		idx = len(immature) - 1
	}
	return immature[idx], true
}
