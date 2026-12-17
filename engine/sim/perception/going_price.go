package perception

import (
	"math"
	"sort"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// going_price.go — what a good "has lately been going for", as a prompt states it.
//
// The figure is the MIDDLE SALE of the window (the median of the price per unit
// of each sale), not the coins of the window divided by its units (LLM-1360).
// A buyer names the price he is shown, so the next sale is made at that price and
// the figure confirms itself. With an average, one odd sale starts that loop: in
// December 2026 a mixed purchase booked as 4 flour for 60 coins moved flour from
// 5 to 8 a sack, and it stayed there after the odd sale left the window.
//
// The middle SALE and not the middle unit: each sale has one vote whatever its
// size, so one large odd sale cannot move the figure either.
//
// With one or two sales there is no middle that could outvote an odd one, and the
// figure is that sale, or the midpoint of the two. Accepted: the catalog is only a
// seed, and real trades win over it as soon as there are any (LLM-295).
//
// Use this where a prompt STATES a price or tells an actor what to ask. Verdicts on
// what the actor really earned (AtOrBelowCost, MakingsMargin) and unit counts stay
// on the window's real totals: sellerRecentSales and buyerRecentPurchases.

// goingPrice is a price per unit, kept as a fraction so each caller can round it
// its own way. The zero value means that no sale is on record.
type goingPrice struct {
	coins, units int64
}

// known reports whether any sale is behind the price.
func (p goingPrice) known() bool { return p.units > 0 }

// nearest is the price in whole coins, half rounded up: the figure a prompt shows.
func (p goingPrice) nearest() int {
	if !p.known() {
		return 0
	}
	whole, rem := p.coins/p.units, p.coins%p.units
	if rem >= p.units-rem { // rem*2 >= units, written so it cannot overflow
		whole++
	}
	return clampToInt(whole)
}

// floor is the price rounded down, for "does the rate cover this ask".
func (p goingPrice) floor() int {
	if !p.known() {
		return 0
	}
	return clampToInt(p.coins / p.units)
}

// ceil is the price rounded up, for a cost that must not be understated.
func (p goingPrice) ceil() int {
	if !p.known() {
		return 0
	}
	whole := p.coins / p.units
	if p.coins%p.units > 0 {
		whole++
	}
	return clampToInt(whole)
}

func clampToInt(n int64) int {
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int(n)
}

// saleRates collects the price per unit of each sale in a window. The order of
// collection does not matter (a scan over the price book is a map scan), because
// middle sorts by price.
type saleRates []goingPrice

// add files one sale. A sale with no coins or no units carries no price. Both
// ingestion paths already refuse such a row; a fixture or a hand-seeded row does
// not pass them.
//
// Coins and units are capped at MaxInt32, so the cross-multiplies in middle stay
// inside int64: two products of two such numbers add up to less than 1<<63. No real
// sale is near the cap; a row past it is corrupt and its price means nothing.
func (r *saleRates) add(obs sim.PriceObservation) {
	coins, units := int64(obs.Amount), observationUnits(obs)
	if coins <= 0 || units <= 0 {
		return
	}
	*r = append(*r, goingPrice{coins: min(coins, math.MaxInt32), units: min(units, math.MaxInt32)})
}

// middle is the middle sale by price per unit. With an even number of sales it is
// the midpoint of the two middle ones. Compared and summed as fractions, so
// nothing is rounded before the caller rounds the result.
func (r saleRates) middle() goingPrice {
	n := len(r)
	if n == 0 {
		return goingPrice{}
	}
	sorted := append(saleRates(nil), r...)
	sort.Slice(sorted, func(i, j int) bool {
		// a/b < c/d, cross-multiplied
		return sorted[i].coins*sorted[j].units < sorted[j].coins*sorted[i].units
	})
	hi := sorted[n/2]
	if n%2 == 1 {
		return hi
	}
	lo := sorted[n/2-1]
	if lo.units == hi.units {
		return goingPrice{coins: lo.coins + hi.coins, units: 2 * lo.units}
	}
	return goingPrice{
		coins: lo.coins*hi.units + hi.coins*lo.units,
		units: 2 * lo.units * hi.units,
	}
}

// sellerGoingPrice is the middle price the seller has been getting for item over
// the window. The price half of sellerRecentSales, over the same sales.
func sellerGoingPrice(snap *sim.Snapshot, sellerID sim.ActorID, item sim.ItemKind, window time.Duration) goingPrice {
	var rates saleRates
	eachSellerSale(snap, sellerID, item, window, rates.add)
	return rates.middle()
}

// buyerGoingPrice is the middle price the buyer has been paying for item over the
// window, across every seller. The price half of buyerRecentPurchases, over the
// same purchases.
func buyerGoingPrice(snap *sim.Snapshot, buyerID sim.ActorID, item sim.ItemKind, window time.Duration) goingPrice {
	if snap == nil {
		return goingPrice{}
	}
	var rates saleRates
	sim.EachBuyerPurchase(snap.PriceBook, buyerID, item, snap.PublishedAt.Add(-window), rates.add)
	return rates.middle()
}
