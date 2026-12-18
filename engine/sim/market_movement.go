package sim

// market_movement.go — LLM-1379 part 2. How a good is moving in the village,
// as one of four words: snapped up, steady, slow, unsold.
//
// The engine works the tier out here, from the same figures the price rules
// read (supply, demand a day, the sales on record); the prompt layer picks the
// words for it (perception/market_price.go). The felt-needs shape: the numbers
// stay in the engine, a villager reads a scene ("bar iron is snapped up as fast
// as it comes"), never a stat ("cover 0.2 days").
//
// The tiers follow the price rules on purpose, so the words and the price never
// pull against each other. Snapped up is cover short of the target beyond the
// deadband (the market rule is raising the price); slow is cover long beyond it
// (the price is falling); steady is inside the deadband (the price holds).
// Unsold is stock held with no sale this past while (the not-selling rule).

// MarketMovement is the tier. The empty value means there is nothing to say:
// no stock and too few sales to judge.
type MarketMovement string

const (
	MarketMovementSnappedUp MarketMovement = "snapped_up"
	MarketMovementSteady    MarketMovement = "steady"
	MarketMovementSlow      MarketMovement = "slow"
	MarketMovementUnsold    MarketMovement = "unsold"
)

// marketMovementOf is the tier of one good at one recompute. Pure, like
// stepMarketPrice. anySale is true when any sale of the good (resales too) is in
// the window: a good only resold this week (the distributor bought it, nobody
// has bought it from him yet) still changed hands, so it is not "unsold".
//
// It reads the reading, not the price step, so a pinned good still gets a
// tier: the pin fixes the price, not how fast the good sells.
func marketMovementOf(r marketReading, anySale bool, s PricingSettings) MarketMovement {
	if r.Supply > 0 && (r.Stale || !anySale) {
		return MarketMovementUnsold
	}
	if r.DataPoints < s.MinSales || r.DemandPerDay <= 0 {
		// Too few sales to say how fast it moves. With stock on the shelves
		// that is itself a slow good; with none there is nothing to say.
		if r.Supply > 0 {
			return MarketMovementSlow
		}
		return ""
	}
	if r.Supply <= 0 {
		// Wanted and none held: the shortest cover there is. The market rule
		// raises the price here before it looks at the deadband, so the words
		// must not say "steady" even with a deadband of 100% or more.
		return MarketMovementSnappedUp
	}
	target := float64(max(s.TargetCoverDays, 1))
	ratio := float64(r.Supply) / r.DemandPerDay / target
	band := float64(s.DeadbandPct) / 100
	switch {
	case ratio < 1-band:
		return MarketMovementSnappedUp
	case ratio > 1+band:
		return MarketMovementSlow
	}
	return MarketMovementSteady
}
