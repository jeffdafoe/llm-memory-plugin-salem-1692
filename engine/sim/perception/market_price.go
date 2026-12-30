package perception

import (
	"math"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// market_price.go — LLM-1379 part 2. The village market price in the prompt.
//
// The engine works out one price per good for the whole village from supply and
// demand (sim/pricing.go) and SHOWS it; nothing holds a villager to it. With
// pricing_engine_assist = live it reaches these places:
//
//   - "## What your wares fetch" (trade_value.go): the village price takes the
//     place of the fixed wholesale-retail range, with a few words on how the
//     good is moving. A wholesale maker's line gains an ask when the village is
//     short of his good (wholesaleAskUnit).
//   - "## Restocking" (restock.go): the buyer's overpay guard reads the village
//     price.
//   - A cooked meal whose price has moved on from what it has been going for
//     (mealPriceAt): the cook's wares line gets an ask that takes it there, and
//     the buyer's food cues show that price in place of the one he last paid.
//   - "## Your trade" (forge_choice.go) and "## Keeping up production"
//     (production_inputs.go): a glutted good — unsold this past while, and the
//     village price under what its makings cost the maker — loses its "running
//     low" nudge and states the loss instead. An empty shelf alone no longer
//     means "make more".
//
// With off or shadow every helper here reports nothing, so every prompt is
// byte-for-byte what it was before (TestGoldensPricingOffLeavesPromptsUnchanged).

// villagePrice is one good's live market price as a prompt shows it.
type villagePrice struct {
	// Unit is the price rounded to the nearest whole coin, never below 1: a
	// prompt names whole coins, and "about 0 coins" would read as free.
	Unit int
	// Price is the same price before rounding, for a figure worked out from it
	// (wholesaleAskUnit): rounding twice can move the result by a coin.
	Price float64
	// Movement is the engine's tier; movementPhrase picks the words.
	Movement sim.MarketMovement
	// Lifted marks a meal whose price carries coins for its cook's purse
	// (sim/pricing_purse.go). Unit and Price include them.
	Lifted bool
}

// liveVillagePrice returns item's market price when pricing is live and the good
// has one. ok is false with pricing off or in shadow, for a good the engine does
// not price (services, a good turned off by an override), and before the first
// recompute.
func liveVillagePrice(snap *sim.Snapshot, item sim.ItemKind) (villagePrice, bool) {
	if snap == nil || snap.PricingAssist != sim.PricingAssistLive {
		return villagePrice{}, false
	}
	// Reading a key that is not in a Go map gives the zero value, so a missing
	// good (or a nil map) lands here with Price 0.
	mp := snap.Environment.MarketPrices[item]
	if mp.Price <= 0 || math.IsNaN(mp.Price) || math.IsInf(mp.Price, 0) {
		return villagePrice{}, false
	}
	price := mp.CounterPrice()
	unit := int(math.Round(min(price, math.MaxInt32)))
	return villagePrice{Unit: max(unit, 1), Price: price, Movement: mp.Movement, Lifted: mp.PurseLift > 0}, true
}

// wholesaleAskUnit is what a wholesale maker should ask the shop for a good the
// village is short of (LLM-1486), in whole coins, or 0 for no ask.
//
// Without it his price can never rise: the wholesale line states what the shop
// has lately paid him, he sells at that, and the next line states it again. Live
// case: Malcolm Reid sold 98 bars of iron at 5 coins while the village price
// stood at 9.
//
// The ask is the maker's share of the village price, the share being the
// recipe's own wholesale / retail, rounded to the nearest coin. Two bounds, the
// second winning:
//   - at least a coin under the village price as shown, so the shop always has
//     something to sell it on for. It bites where the catalog gives the shop
//     no margin (flour 4/4, carrots 1/1), and on any good priced at a coin or
//     two, where a share can round up to the whole price. It keeps a 1-coin
//     good from being talked up to 2, which breaks the chain behind it
//     (LLM-627).
//   - never under makingsUnit, what one unit costs him in makings, rounded up.
//
// It only ever RAISES a price: an ask at or under lastUnit (the price his line
// already states) is no ask. Several makers are paid above the village price
// today, and a two-way rule would cut their income. It cannot climb sale by
// sale either: it follows the village price, which reads supply and demand and
// never what he was paid, and it goes quiet once his line states it.
func wholesaleAskUnit(vp villagePrice, wholesale, retail, makingsUnit, lastUnit int) int {
	if vp.Movement != sim.MarketMovementSnappedUp || wholesale <= 0 || retail <= 0 {
		return 0
	}
	share := vp.Price * float64(wholesale) / float64(retail)
	ask := int(math.Round(min(share, math.MaxInt32)))
	ask = max(min(ask, vp.Unit-1), makingsUnit)
	if ask <= lastUnit {
		return 0
	}
	return ask
}

// mealPrice is what a meal ought to fetch at one cook's counter (LLM-1650).
type mealPrice struct {
	// Unit is the price in whole coins, 0 for none.
	Unit int
	// Raises says the price also pulls a cheaper habit UP. Only a price lifted for
	// the cook's purse does: that lift is what keeps her from going broke, and it
	// would do nothing if she went on selling at the old price. A meal that merely
	// sells under the market price is left alone.
	Raises bool
}

// moves reports whether the price should take the place of last, what the meal has
// been going for (0 = no sale known, which has nothing to replace).
func (m mealPrice) moves(last int) bool {
	return m.Unit > 0 && last > 0 && (last > m.Unit || m.Raises && last < m.Unit)
}

// mealPriceAt works out mealPrice for one cook and dish: the village price, which
// carries the lift for the cook's purse (sim/pricing_purse.go), but never under
// what a serving's makings cost the cook, rounded up. The zero value (no price)
// means pricing is not live, the good is not a meal eaten on the spot, the seller
// does not cook it, or his week's sales of it really lost him coin. That last one is the loss verdict of
// the wares cue (makingsMarginBelowCost), whose own ask pushes the price up; the
// test sits here so that the cook's line, the buyer's cue and a barter offer all
// leave the price alone together.
//
// It is the one figure both sides of the counter read when a meal has been going
// for something else. Without it neither side could move a price: the
// cook's line repeated what she had lately sold at, the buyer's cue repeated what
// he had last paid, and each sale confirmed the next. Live case: Hannah Boggs
// sold porridge at 5 coins for weeks while the village price stood at 3.
//
// Only meals: everybody has to eat, there are two kitchens, and a meal cannot be
// carried off and sold on, so nothing else pulls a dear one back.
func mealPriceAt(snap *sim.Snapshot, sellerID sim.ActorID, item sim.ItemKind) mealPrice {
	vp, live := liveVillagePrice(snap, item)
	if !live || !snap.ItemKinds[item].EatHereOnly() {
		return mealPrice{}
	}
	seller := snap.Actors[sellerID]
	if seller == nil || !seller.RestockPolicy.Produces(item) {
		return mealPrice{}
	}
	unit := vp.Unit
	if cost := producedMakingsCost(snap, sellerID, snap.Recipes[item]); cost.known() {
		// coins per unit sold < real batch cost / batch size, multiplied out (int64
		// so a corrupt huge figure cannot wrap around).
		units, coins := sellerRecentSales(snap, sellerID, item, restockSalesWindow)
		if units > 0 && int64(coins)*int64(cost.Qty) < int64(cost.Real)*int64(units) {
			return mealPrice{}
		}
		unit = max(unit, (cost.Batch+cost.Qty-1)/cost.Qty)
	}
	return mealPrice{Unit: unit, Raises: vp.Lifted}
}

// buyerPriceHint is the price a food cue shows a buyer for one seller's good, and
// the same price as a number for "can these coins buy one?" (0 when unknown).
//
// It is what he last paid there, or fallback when he never bought it there. The
// one exception is a meal whose price has moved on from that (mealPrice.moves):
// then it is the new price, so that he and the cook open at the same one
// (LLM-1650). It never shows a price to a buyer who has none on record.
func buyerPriceHint(snap *sim.Snapshot, buyerID, sellerID sim.ActorID, item sim.ItemKind, fallback string) (string, int) {
	lastPaid := buyerLastPaidUnitCoins(snap, buyerID, sellerID, item)
	if meal := mealPriceAt(snap, sellerID, item); meal.moves(lastPaid) {
		return "~" + coinsPhrase(meal.Unit), meal.Unit
	}
	return buyerLastPaidText(snap, buyerID, sellerID, item, fallback), lastPaid
}

// movementPhrase is the words for a movement tier, or "" for none. Village-wide
// (the tier is read across every seller), and built so the verb never hangs on
// the good's own noun: "folk snap up all there is" reads right for flour and for
// nails alike. No numbers: the scene says how it moves, the price says what it
// fetches.
//
// LLM-1386: the steady tier has no words. A good that sells steadily needs no
// comment, and a reseller like Josiah, who lists some 47 goods, had the phrase
// on most of them; silence is the steady tier's volume.
func movementPhrase(m sim.MarketMovement) string {
	switch m {
	case sim.MarketMovementSnappedUp:
		return "folk snap up all there is"
	case sim.MarketMovementSlow:
		return "few are buying"
	case sim.MarketMovementUnsold:
		return "what is for sale has sat unsold this past while"
	}
	return ""
}

// unsoldWaresPhrase is the unsold words on a "## What your wares fetch" line
// (LLM-1386). Shorter than the movementPhrase wording, and it names what sat
// unsold, so it can't be read as the price having sat.
const unsoldWaresPhrase = "stock on offer has sat unsold this past while"

// makingsCost is what one batch of a made good costs its maker in makings, as
// the wares cue states it (LLM-226, LLM-475). Batch prices each input at the
// maker's middle purchase (what the line shows), Real at all his coins over all
// his units (what a loss verdict on real sales judges). Qty is the batch's output.
// Floor marks a sum missing an input with no price at all: the true cost is
// higher. The zero value means no cost basis.
type makingsCost struct {
	Batch, Real, Qty int
	Floor            bool
}

// known reports whether there is a cost basis to speak of.
func (c makingsCost) known() bool { return c.Batch > 0 && c.Qty > 0 }

// producedMakingsCost works out makingsCost for one recipe from the maker's own
// books. Shared by the wares cue and the trade scene, so a glut verdict in one
// and the cost figure in the other read the same sum.
//
// Each input is priced by the maker's own recent purchases, falling back to the
// input's catalog price (wholesale, else retail) when he has none. An input
// priceable by neither is left out and marks the sum a floor.
func producedMakingsCost(snap *sim.Snapshot, actorID sim.ActorID, recipe *sim.ItemRecipe) makingsCost {
	if snap == nil || recipe == nil || len(recipe.Inputs) == 0 {
		return makingsCost{}
	}
	c := makingsCost{Qty: max(recipe.OutputQty, 1)}
	for _, in := range recipe.Inputs {
		// LLM-475: a durable tool is a presence requirement that WEARS, never
		// an input consumed by the batch (tool_wear.go) — so it is not a cost
		// of these makings at all. Charging the whole skillet against every
		// serving told Hannah Boggs her fried meat cost ~10 coins to make when
		// the meat alone was ~5, and every honest sale read as a loss against
		// her never-sell-below-cost coda. No amortization: the tool's own
		// replacement is a restock the reorder floor already drives.
		if sim.DurableToolUses(snap.ItemKinds, in.Item) > 0 {
			continue
		}
		unitCost, realCost := 0, 0
		// History rounds UP, unlike paidUnit's nearest-rounding: paidUnit
		// reports what was paid, this feeds a don't-sell-below-this floor,
		// where rounding a bulk-bought cheap input (1 coin for 10 milk)
		// down to a free ingredient silently understates the cost the
		// clause exists to reveal. Zero-coin history is no price signal —
		// fall through to the catalog.
		if paid := buyerGoingPrice(snap, actorID, in.Item, restockSalesWindow); paid.known() {
			unitCost = paid.ceil()
			units, coins := buyerRecentPurchases(snap, actorID, in.Item, restockSalesWindow)
			realCost = goingPrice{coins: int64(coins), units: int64(units)}.ceil()
		} else if inRecipe := snap.Recipes[in.Item]; inRecipe != nil {
			unitCost = inRecipe.WholesalePrice
			if unitCost <= 0 {
				unitCost = inRecipe.RetailPrice
			}
			realCost = unitCost
		}
		if unitCost <= 0 {
			c.Floor = true
			continue
		}
		c.Batch += in.Qty * unitCost
		c.Real += in.Qty * realCost
	}
	if c.Batch <= 0 {
		// No positive input cost was found — no useful cost signal.
		return makingsCost{}
	}
	return c
}

// marketGlut is the live glut test for a good the actor makes: the village has
// held it unsold this past while AND its price is under what the makings cost
// him. Both, on purpose (the ticket's rule): an unsold good that still pays
// may just want a buyer, and a dear input alone is the cost-floor's business.
// Judged on the figures the prompt shows — the whole-coin village price against
// the makings at his middle purchases — so the "(a loss)" beside them can never
// contradict them. A floor sum still counts: the true cost is only higher.
//
// The verdict is about the village price, so the lines state it as such ("a
// loss at the village price"): beside it may stand the maker's own sale price or
// the shop's, either of which can be higher.
//
// Returns the village price and the cost basis too, for the lines that state
// them. ok is false outside live pricing, for a good with no makings, and for a
// good that is not glutted.
func marketGlut(snap *sim.Snapshot, actorID sim.ActorID, item sim.ItemKind) (villagePrice, makingsCost, bool) {
	vp, live := liveVillagePrice(snap, item)
	if !live || vp.Movement != sim.MarketMovementUnsold || snap.Recipes == nil {
		return villagePrice{}, makingsCost{}, false
	}
	// A standing village shortage of the good (a keeper has gone without it)
	// says it is wanted, whatever the hourly tier says: the shortage record is
	// re-checked every visitor tick, the tier only at each recompute, so the two
	// can briefly disagree. The shortage wins, and the trade scene leads with it.
	if actorSnap := snap.Actors[actorID]; actorSnap != nil && standingShortage(snap, actorSnap, item) != nil {
		return villagePrice{}, makingsCost{}, false
	}
	cost := producedMakingsCost(snap, actorID, snap.Recipes[item])
	if !cost.known() {
		return villagePrice{}, makingsCost{}, false
	}
	// price per unit < batch cost / batch size, multiplied out to stay in
	// whole numbers (int64 so a corrupt huge figure cannot wrap around).
	if int64(vp.Unit)*int64(cost.Qty) >= int64(cost.Batch) {
		return villagePrice{}, makingsCost{}, false
	}
	return vp, cost, true
}
