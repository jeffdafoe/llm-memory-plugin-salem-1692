package sim

import (
	"math"
	"time"
)

// pricing.go — LLM-1379. One market price per good for the whole village,
// worked out from supply and demand and SHOWN to villagers, never enforced.
//
// This file holds the price rules as one pure function (stepMarketPrice), so
// every rule can be tested without a world. pricing_recompute.go reads the
// village (sales, unmet demand, stock, recipes) into a marketReading per good
// and calls it; pricing_settings.go holds the knobs.
//
// The rules, in the order they are tried:
//
//  1. pricing_overrides: "off" gives the good no price; "pin" fixes it.
//  2. Not selling: no sale in pricing_stale_days while sellers hold stock —
//     the price drifts down by pricing_stale_step_pct_per_day.
//  3. Too little data: fewer than pricing_min_sales sales and unmet orders in
//     the window — the price drifts back toward the reference by
//     pricing_reversion_pct_per_day.
//  4. The market: cover = supply ÷ demand a day, against
//     pricing_target_cover_days. Inside pricing_deadband_pct of the target,
//     no change. Outside it, the price moves pricing_sensitivity_pct a day for
//     each doubling (or halving) of cover against the target — down when cover
//     is long, up when it is short.
//
// Every rule-driven move (rules 2-4) is cut to pricing_max_step_pct_per_day,
// and every rate is per day, prorated to the time since the good was last
// priced (at most one recompute interval). So the recompute interval only sets
// how finely the price moves, not how fast. Then the limits: the floor and
// ceiling (percent of the reference, per good if overridden), and for a made
// good the cost floor — its makings at their own market prices plus
// pricing_cost_margin_pct. The limits are hard and are NOT held to the step
// cap: a raised floor, or a jump in an input's price, moves the final price as
// far as the limit says at once. The cost floor is applied last and wins over
// the ceiling: a good is never priced under what it costs to make.
//
// A meal eaten on the spot carries one thing more, on top of all that: a coin or
// two when its cook is not much richer than the ordinary villager
// (pricing_purse.go).

// MarketPrice is one good's price state, persisted at checkpoint in
// world_state.market_prices (JSON, keyed by good).
type MarketPrice struct {
	// Price is in coins, kept fractional: a 2-coin loaf moving 10% a day in
	// hourly steps moves less than a hundredth of a coin at a time.
	Price float64 `json:"price"`
	// Rule is the rule that set the price at the last recompute (pricingRule*).
	Rule string `json:"rule"`
	// Limit is the limit that bound it then, empty when none did.
	Limit string `json:"limit,omitempty"`
	// UpdatedAt is when the price was last worked out; the next move is
	// prorated from it.
	UpdatedAt time.Time `json:"updated_at"`
	// Movement is how the good was moving at that recompute (market_movement.go),
	// the tier the prompt turns into words. Saved with the price only because it
	// rides the same struct; the first recompute after a boot works it out again.
	Movement MarketMovement `json:"movement,omitempty"`
	// PurseLift is the coins a meal's price carries on top of Price because its
	// cook's purse is no longer far above the ordinary one (pricing_purse.go), and
	// PurseLiftAt when that was last worked out. Zero for every other good.
	PurseLift   int       `json:"purse_lift,omitempty"`
	PurseLiftAt time.Time `json:"purse_lift_at,omitzero"`
}

// CounterPrice is the price a buyer meets: the market price and the purse lift.
// Prompts read this; the market rules read Price.
func (m MarketPrice) CounterPrice() float64 { return m.Price + float64(m.PurseLift) }

// The rule that set a price, as /pricing and the shadow log report it.
const (
	pricingRuleStart      = "start"       // first time priced: set at the reference
	pricingRulePinned     = "pinned"      // pricing_overrides pin
	pricingRuleStale      = "stale"       // not selling: drifting down
	pricingRuleReversion  = "reversion"   // too little data: drifting to the reference
	pricingRuleDeadband   = "deadband"    // cover close enough to the target: held
	pricingRuleMarketUp   = "market_up"   // cover short: rising
	pricingRuleMarketDown = "market_down" // cover long: falling
)

// The limit that bound a price.
const (
	pricingLimitStepCap   = "step_cap"   // the move was cut to the daily cap
	pricingLimitReference = "reference"  // reversion reached the reference and stopped there
	pricingLimitFloor     = "floor"      // held up at the floor
	pricingLimitCeiling   = "ceiling"    // held down at the ceiling
	pricingLimitCostFloor = "cost_floor" // held up at makings plus margin
)

// marketReading is what the engine read about one good for one recompute.
type marketReading struct {
	// Reference is the middle of the recipe's wholesale and retail prices.
	Reference float64
	// Previous is the price before this step; 0 = never priced.
	Previous float64
	// Elapsed is the time since the good was last priced, already capped at one
	// recompute interval by the caller.
	Elapsed time.Duration
	// DemandPerDay is weighted demand: units at the last buyer plus unmet
	// demand at pricing_unmet_demand_weight_pct, over the window, per day.
	DemandPerDay float64
	// Supply is units held by the good's sellers.
	Supply int
	// DataPoints is counted sales plus unmet orders and standing shortages —
	// the observations the too-little-data rule counts.
	DataPoints int
	// Stale is true when no sale of the good is on record within
	// pricing_stale_days (and that rule is on).
	Stale bool
	// CostFloor is makings at market prices plus the margin, per unit; 0 when
	// the good has no recipe inputs or an input has no price to read.
	CostFloor float64
	// Override is the good's pricing_overrides entry, if it has one.
	Override *PricingOverride
}

// marketStep is the outcome of one step for one good.
type marketStep struct {
	Price float64
	Rule  string
	Limit string
	// Cover is supply ÷ demand a day. CoverKnown is false when there is no
	// demand to divide by (the cover is endless or there is no market at all).
	Cover      float64
	CoverKnown bool
	// Floor and Ceiling are the limits in coins that applied.
	Floor, Ceiling float64
}

// stepMarketPrice applies the rules to one good. Pure: no world access, no
// clock — the caller passes everything in. ok is false when the good is
// turned off by an override and has no price at all.
func stepMarketPrice(r marketReading, s PricingSettings) (step marketStep, ok bool) {
	if r.Override != nil && r.Override.Off {
		return marketStep{}, false
	}
	if r.Override != nil && r.Override.Pin != nil {
		return marketStep{Price: *r.Override.Pin, Rule: pricingRulePinned}, true
	}
	if r.DemandPerDay > 0 {
		step.Cover = float64(r.Supply) / r.DemandPerDay
		step.CoverKnown = true
	}
	floorPct, ceilingPct := s.FloorPct, s.CeilingPct
	if r.Override != nil && r.Override.FloorPct != nil {
		floorPct = *r.Override.FloorPct
	}
	if r.Override != nil && r.Override.CeilingPct != nil {
		ceilingPct = *r.Override.CeilingPct
	}
	step.Floor = r.Reference * float64(floorPct) / 100
	step.Ceiling = r.Reference * float64(ceilingPct) / 100

	price := r.Previous
	if price <= 0 {
		// First time this good is priced: it starts at the reference and moves
		// from the next recompute on. Limits still apply below (a cost floor
		// can already hold it above the reference).
		price = r.Reference
		step.Rule = pricingRuleStart
	} else {
		// days is the fraction of a day this step covers; every per-day rate
		// below is multiplied by it.
		days := max(r.Elapsed.Hours()/24, 0)
		capPct := float64(s.MaxStepPctPerDay) * days
		var movePct float64
		switch {
		case r.Stale && r.Supply > 0:
			step.Rule = pricingRuleStale
			movePct = -float64(s.StaleStepPctPerDay) * days
		case r.DataPoints < s.MinSales:
			step.Rule = pricingRuleReversion
			movePct = float64(s.ReversionPctPerDay) * days
			if price > r.Reference {
				movePct = -movePct
			}
		default:
			movePct, step.Rule = marketMovePct(step.Cover, step.CoverKnown, r.Supply, s, days)
		}
		if math.Abs(movePct) > capPct {
			movePct = math.Copysign(capPct, movePct)
			step.Limit = pricingLimitStepCap
		}
		// A fall of 100% or more would make the price zero or negative; the
		// floor would catch it only if the floor is above zero.
		movePct = max(movePct, -99)
		next := price * (1 + movePct/100)
		if step.Rule == pricingRuleReversion && (price-r.Reference)*(next-r.Reference) <= 0 {
			// The drift crossed (or reached) the reference: stop on it rather
			// than overshoot to the far side.
			next = r.Reference
			step.Limit = pricingLimitReference
		}
		price = next
	}

	if price < step.Floor {
		price = step.Floor
		step.Limit = pricingLimitFloor
	}
	if price > step.Ceiling {
		price = step.Ceiling
		step.Limit = pricingLimitCeiling
	}
	if r.CostFloor > 0 && price < r.CostFloor {
		price = r.CostFloor
		step.Limit = pricingLimitCostFloor
	}
	step.Price = price
	return step, true
}

// marketMovePct is rule 4: the per-day move for a cover against the target,
// prorated to days. Returns the move in percent and the rule that names it.
func marketMovePct(cover float64, coverKnown bool, supply int, s PricingSettings, days float64) (float64, string) {
	target := float64(max(s.TargetCoverDays, 1))
	// Sensitivity 0 means the market rule moves nothing — even at endless or
	// zero cover, which the branches below would otherwise read as the largest
	// move there is (Inf × 0 is NaN in floating point, not 0).
	if s.SensitivityPct == 0 {
		return 0, pricingRuleDeadband
	}
	if !coverKnown {
		// No demand at all. With stock on hand that is endless cover, the far
		// end of "long"; with no stock either there is no market to read, and
		// the price is held. (A good with sales on record has demand, so this
		// is reached only when every counted sale was a resale.)
		if supply <= 0 {
			return 0, pricingRuleDeadband
		}
		return -math.Inf(1), pricingRuleMarketDown
	}
	if cover <= 0 {
		// Demand and nothing held: the shortest cover there is.
		return math.Inf(1), pricingRuleMarketUp
	}
	ratio := cover / target
	if math.Abs(ratio-1) <= float64(s.DeadbandPct)/100 {
		return 0, pricingRuleDeadband
	}
	// log2(ratio) counts doublings of cover over the target: +1 at twice the
	// target, -1 at half. The minus sign makes long cover push the price down.
	move := -float64(s.SensitivityPct) * math.Log2(ratio) * days
	if move > 0 {
		return move, pricingRuleMarketUp
	}
	return move, pricingRuleMarketDown
}

// referencePrice is the middle of a recipe's wholesale and retail prices; ok is
// false for a good with no recipe or no price on it.
func referencePrice(r *ItemRecipe) (float64, bool) {
	if r == nil || r.WholesalePrice <= 0 && r.RetailPrice <= 0 {
		return 0, false
	}
	return float64(r.WholesalePrice+r.RetailPrice) / 2, true
}
