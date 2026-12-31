package sim

// stock_tier.go — how full somebody's store of a good is against his own limit for it (the
// cap of his restock entry). One judgment with two readers: his "## Your trade" section
// (perception/forge_choice.go), and the stacks in a yard that show it (yard_stock.go).

// StockTier is that judgment, lowest first.
type StockTier int

const (
	StockEmpty StockTier = iota // none on hand
	StockLow                    // at or below a third of cap
	StockAmple                  // below cap with room for a whole batch
	StockFull                   // a whole batch wouldn't fit — a start would be rejected
)

// StockTierOf reduces on-hand vs cap to the tier. Full means a whole batch wouldn't fit
// from a POSITIVE on-hand. It is no gate for making something: it short-circuits to Empty
// at zero on hand and would miss a batch larger than the whole cap, so buildForgeChoice
// tests the headroom directly (and a good that it lists is therefore never Full). An
// uncapped good (cap 0) never reads Full — there is no shelf to fill.
func StockTierOf(onHand, cap, batchQty int) StockTier {
	if onHand <= 0 {
		return StockEmpty
	}
	if cap <= 0 {
		return StockAmple
	}
	if onHand+batchQty > cap {
		return StockFull
	}
	if onHand*3 <= cap {
		return StockLow
	}
	return StockAmple
}
