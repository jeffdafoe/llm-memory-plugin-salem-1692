package sim

import (
	"log"
	"sort"
	"time"
)

// pricing_purse.go — LLM-1650. The cook's purse in the price of a meal.
//
// Everybody has to eat and there are two kitchens, so what a meal costs decides
// how the village's coin is shared out. Supply and demand cannot settle that: at
// a dear price the coin gathers with the cooks and the others go broke, and at a
// cheap one the cooks themselves go broke. So a meal's price also reads how the
// purse of whoever cooks it stands against the ordinary villager's:
//
//	purse above  high x the median   +0 coins   the market price, as it is
//	purse between low and high       +1 coin
//	purse under  low x the median    +2 coins
//
// A rich cook asks the market price, her purse drains toward the others, and as
// it nears the line her price rises and holds it there. Nobody has to step in.
//
// The MEDIAN and not the average: two rich cooks pull an average up and so hide
// themselves in it, but they hardly move the middle purse.
//
// It only ever ADDS. The market price of a meal already sits near what it costs
// to make (the cost floor), so there is no room under it.
//
// The lift is kept apart from MarketPrice.Price, which the market rules move from
// one recompute to the next: added into it, it would be read as the price to move
// from, and pile up. CounterPrice is the two together, the price a prompt shows.
//
// It is worked out once a game-day, at the first recompute after the rotation, so
// a meal does not change price between two customers, and saved with the price, so
// a restart does not work it out again. To come DOWN a step the purse must also
// pass the line by one more median (purseLift): without that a purse resting on
// the line would move the price up and down every day.

const (
	// purseLiftMax is the most coins the rule adds.
	purseLiftMax = 2
	// PricingMaxPurseMultiple bounds the two settings: a mistyped huge one would
	// put every cook under the line for good.
	PricingMaxPurseMultiple = 1000
)

// purseLift is the rule: the coins to add for a purse against the median, coming
// from the lift of the day before. low above high is read as low = high.
func purseLift(before, purse, median, high, low int) int {
	if high <= 0 {
		return 0 // the off-switch
	}
	low = min(low, high)
	median = max(median, 1) // half the village at 0 coins must not make every purse a rich one
	at := func(high, low int) int {
		switch {
		case purse > high*median:
			return 0
		case purse >= low*median:
			return 1
		}
		return purseLiftMax
	}
	lift := at(high, low)
	if lift >= before {
		return lift // up at once
	}
	// Down only as far as the purse clears the raised lines.
	return min(before, at(high+1, low+1))
}

// medianPurse is the middle purse of the villagers: residents, never a player, a
// visitor or a decorative (marketResident). 0 with no villagers.
func medianPurse(w *World) int {
	var purses []int
	for _, a := range w.Actors {
		if marketResident(a) {
			purses = append(purses, a.Coins)
		}
	}
	n := len(purses)
	if n == 0 {
		return 0
	}
	sort.Ints(purses)
	if n%2 == 1 {
		return purses[n/2]
	}
	return (purses[n/2-1] + purses[n/2]) / 2
}

// cookPurse is the purse of the resident who cooks item, or the average when
// several do: a good has one market price, so they share one lift. ok is false
// when no resident cooks it.
func cookPurse(w *World, item ItemKind) (purse int, ok bool) {
	total, cooks := 0, 0
	for _, a := range w.Actors {
		if marketResident(a) && a.RestockPolicy.Produces(item) {
			total += a.Coins
			cooks++
		}
	}
	if cooks == 0 {
		return 0, false
	}
	return total / cooks, true
}

// applyPurseLift fills in the lift of one good's new price and the row that
// explains it. prev is the good's price before this recompute; median is
// medianPurse; today is the start of the game-day. A good that is not a meal eaten
// on the spot, one an operator pinned (the pin is the last word) and one nobody
// cooks have none.
func applyPurseLift(w *World, next *MarketPrice, row *PricingRow, prev MarketPrice, median int, today, now time.Time) {
	s := w.Settings.Pricing
	if s.MealPurseHigh <= 0 || next.Rule == pricingRulePinned || !w.ItemKinds[row.Item].EatHereOnly() {
		return
	}
	purse, ok := cookPurse(w, row.Item)
	if !ok {
		return
	}
	next.PurseLift, next.PurseLiftAt = prev.PurseLift, prev.PurseLiftAt
	if prev.PurseLiftAt.Before(today) {
		next.PurseLift = purseLift(prev.PurseLift, purse, median, s.MealPurseHigh, s.MealPurseLow)
		next.PurseLiftAt = now
		if next.PurseLift != prev.PurseLift {
			log.Printf("sim/pricing: %s purse lift %d -> %d (cook's purse %d, median %d)", row.Item, prev.PurseLift, next.PurseLift, purse, median)
		}
	}
	row.PurseLift, row.CookPurse, row.MedianPurse = next.PurseLift, purse, median
}
