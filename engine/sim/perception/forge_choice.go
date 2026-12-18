package perception

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// forge_choice.go — the "## Your trade" cue (LLM-116, redesigned in LLM-319).
// Production is opt-in per batch: at the workplace, with nothing in the works,
// this cue presents each good the actor can make AS A SCENE — stock and
// sell-through compiled into felt business language, the way needs render as
// peckish/hungry/starving rather than numbers — and the actor decides whether
// to start a batch. Never an instruction: the scene is the argument, the model
// draws the conclusion, and "no" is a legitimate outcome (the broke-keeper
// agency LLM-319 exists to grant). Shown to every producer, single- and
// multi-output alike; a one-good keeper's choice is the go/no-go on another
// batch.
//
// The demand read reuses sellerRecentSales over restockSalesWindow — the same
// weekly signal "## Restocking" shows a reseller, kept consistent so the two
// cues can't disagree on "what's moving". A request the seller cannot fill never
// becomes a sale, so that read is blind to a good the village has run dry of;
// the LLM-656 shortage record (WorldEnvironment.InputShortages) supplies that
// signal, and a good of the producer's that stands in it leads the scene
// (LLM-658).
//
// This cue's presence gates the produce tool (gateTools offerCraft), so while
// a batch is in flight — buildForgeChoice returns nil then — the tool
// disappears with the cue, and the standing "You are making a batch of X" line
// (InFlightProduction) is what renders instead. The quietest idle tier still
// renders its soft line for the same reason: an empty cue would strip the tool
// from a keeper who might judge a batch worthwhile anyway.

// ForgeChoiceView is the content-gated "## Your trade" section. A nil view (or
// empty Items) means render omits the section.
type ForgeChoiceView struct {
	Items []ForgeChoiceItem
}

// StockTier is the engine-computed judgment of how much of a good the producer
// holds against its carry cap — the fullness axis of the trade scene.
type StockTier int

const (
	StockEmpty StockTier = iota // none on hand
	StockLow                    // at or below a third of cap
	StockAmple                  // below cap with room for a whole batch
	StockFull                   // a whole batch wouldn't fit — a start would be rejected
)

// MovementTier is the engine-computed judgment of the good's recent
// sell-through (units over restockSalesWindow, measured against the batch
// size) — the demand axis of the trade scene.
type MovementTier int

const (
	MovementNone   MovementTier = iota // nothing sold this window
	MovementSlow                       // less than a batch sold
	MovementSteady                     // a batch or more sold
	MovementBrisk                      // two batches or more sold
)

// ForgeChoiceItem is one good the producer makes, reduced to the judgments the
// scene renders from. Noun is the catalog plural display phrase ("nails",
// "porridge") — used verbatim in the prose, and it resolves as a produce
// argument (resolveItemKind matches plural phrases, LLM-113), so the scene
// keeps the tool binding exact without quoting numbers.
type ForgeChoiceItem struct {
	Noun        string
	itemKind    sim.ItemKind // unexported sort tiebreak
	BatchQty    int
	WorkPhrase  string    // humanized cycle work ("an hour and a quarter")
	Stock       StockTier // measured on UNRESERVED stock (LLM-1252)
	AllOwed     bool      // some in hand, every one held for a buyer's order: Stock reads Empty
	Movement    MovementTier
	HasInputs   bool           // the recipe requires inputs at all
	InputsReady bool           // one batch's inputs are on hand (LLM-257); always true for a listed good — LLM-324 drops input-short ones
	SoldUnits   int            // raw units for narration order (demand first)
	Shortage    *ForgeShortage // a standing village shortage of this good (LLM-658); nil when none

	// MissingSpeeds lists the display labels of the recipe's speed inputs
	// (LLM-511), in recipe order, when NONE of them would apply to this batch.
	// Non-empty means the scene says the batch runs without them (LLM-1006):
	// left unsaid, a smith with no bar iron read the shovel line's "you have the
	// makings" as not covering iron and stopped forging. Empty when any speed
	// input applies, because then the base-rate WorkPhrase is not the batch's time
	// and "takes about 4 hours without X" would be false.
	MissingSpeeds []string

	// Glut marks a good the village has left unsold this past while at a village
	// price under what its makings cost the producer (marketGlut, LLM-1379; live
	// pricing only). The scene then drops its "running low" nudge and states the
	// loss instead: an empty shelf alone is no reason to make more of a good that
	// does not sell and would sell at a loss. The good stays on the menu — the
	// produce tool rides this cue, and the choice stays the keeper's.
	// GlutVillageUnit and GlutCost are the two figures the loss line names.
	Glut            bool
	GlutVillageUnit int
	GlutCost        makingsCost
}

// ForgeShortage is a standing village shortage of a good the producer makes
// (LLM-658), read off the LLM-656 record: which shop has gone without it, the
// good in bulk ("meat"), and for how many game-days. Demand the sales read
// cannot see — a request the seller cannot fill never becomes a sale.
type ForgeShortage struct {
	Where string // the short keeper's shop, else the keeper's name
	Good  string
	Days  int
}

// offers reports whether a batch of kind can be started now. Nil-safe: no view,
// nothing to start.
func (v *ForgeChoiceView) offers(kind sim.ItemKind) bool {
	if v == nil {
		return false
	}
	for _, it := range v.Items {
		if it.itemKind == kind {
			return true
		}
	}
	return false
}

// buildForgeChoice builds the trade-scene view for a producer AT its
// workplace with nothing in the works, else nil. Pure over the snapshot.
// Gated on: a RestockPolicy with at least one recipe-backed produce entry, the
// recipe catalog present, the actor physically inside its work structure
// (production only advances there — produce_tick's own gate), and NO in-flight
// production cycle (the tool must not be re-offered mid-batch; its cue
// carries the tool, LLM-319).
//
// The menu lists ONLY goods the actor could start a batch of right now — the
// same craftableNow gate shouldChooseProduction (the wake warrant) and
// StartProductionCycle (the produce tool) apply. A good at cap or short an input
// is dropped, and when none survive the view is nil → offerCraft false → the
// produce tool is not advertised, so the cue can never invite a batch the tool
// would then reject (LLM-324).
//
// A good that stands in the village shortage record leads the menu regardless
// of its sell-through (LLM-658), but only once it has passed the craftability
// filter: a shortage of a good the producer is himself short an input for
// stays dropped — the input line is that fix, not this one.
func buildForgeChoice(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) *ForgeChoiceView {
	if snap == nil || actorSnap == nil || actorSnap.RestockPolicy == nil || snap.Recipes == nil {
		return nil
	}
	if actorSnap.WorkStructureID == "" || actorSnap.InsideStructureID != actorSnap.WorkStructureID {
		return nil // only at the post
	}
	if actorSnap.ProductionItem != "" {
		return nil // a batch is in the works — the standing in-progress line renders instead
	}
	// LLM-446: only a FULL production block (degraded at pct 0) suppresses the
	// choice — inviting a batch the tick would pause (and StartProductionCycle
	// rejects) would be a false affordance. At a positive pct a degraded keeper
	// still chooses batches — slowed production is the way out of the
	// sole-nail-producer self-repair deadlock, so the invitation must survive.
	if ownerBusinessProduceBlocked(snap, actorID) {
		return nil
	}
	var items []ForgeChoiceItem
	for _, e := range actorSnap.RestockPolicy.ProduceEntries() {
		recipe := snap.Recipes[e.Item]
		if recipe == nil || recipe.RateQty <= 0 || recipe.RatePerHours <= 0 {
			continue
		}
		// Craftability filter (LLM-324): a capped or input-short good is dropped so it
		// never enters the menu that advertises the produce tool. produceBatchReady is
		// the shared test (the idle-hand line reads it too).
		batchQty, fitsCap, inputsReady := produceBatchReady(snap, actorID, actorSnap, e, recipe)
		if !fitsCap || !inputsReady {
			continue
		}
		soldUnits, _ := sellerRecentSales(snap, actorID, e.Item, restockSalesWindow)
		glutPrice, glutCost, glut := marketGlut(snap, actorID, e.Item)
		items = append(items, ForgeChoiceItem{
			Noun:        itemPlural(snap, e.Item),
			itemKind:    e.Item,
			BatchQty:    batchQty,
			WorkPhrase:  sim.HumanizeWorkDuration(sim.CycleDurationSeconds(recipe)),
			Stock:       stockTier(sim.UnreservedStock(snap.Orders, actorID, e.Item, actorSnap.Inventory[e.Item]), e.Cap(), batchQty),
			AllOwed:     actorSnap.Inventory[e.Item] > 0 && sim.UnreservedStock(snap.Orders, actorID, e.Item, actorSnap.Inventory[e.Item]) == 0,
			Movement:    movementTier(soldUnits, batchQty),
			HasInputs:   len(recipe.Inputs) > 0,
			InputsReady: inputsReady,
			SoldUnits:   soldUnits,
			Shortage:    standingShortage(snap, actorSnap, e.Item),

			MissingSpeeds: missingSpeedInputs(snap, recipe, actorSnap.Inventory),

			Glut:            glut,
			GlutVillageUnit: glutPrice.Unit,
			GlutCost:        glutCost,
		})
	}
	if len(items) == 0 {
		return nil // not a producer, or nothing craftable right now (LLM-324)
	}
	// A standing shortage first (longest-standing leading), then highest recent
	// demand, then noun, then kind.
	sort.Slice(items, func(i, j int) bool {
		si, sj := items[i].Shortage, items[j].Shortage
		if (si != nil) != (sj != nil) {
			return si != nil
		}
		if si != nil && si.Days != sj.Days {
			return si.Days > sj.Days
		}
		if items[i].SoldUnits != items[j].SoldUnits {
			return items[i].SoldUnits > items[j].SoldUnits
		}
		if items[i].Noun != items[j].Noun {
			return items[i].Noun < items[j].Noun
		}
		return items[i].itemKind < items[j].itemKind
	})
	return &ForgeChoiceView{Items: items}
}

// produceBatchReady is the per-good batch-readiness test the "## Your trade" menu
// (buildForgeChoice) and the idle-hand line (buildIdleHand) share, so the two can
// never disagree on whether a batch of a good could start right now. It returns
// the batch size (OutputQty floored at 1) and the two axes.
//
// It mirrors craftableNow's two snapshot-visible axes — a whole batch must fit
// under the carry cap AND the inputs must be on hand (the same HasProduceInputs
// the tool consumes on). makeableRecipe, its third axis, is the caller's
// recipe-validity check. The cap headroom is computed DIRECTLY (batchFitsCap:
// uncapped, else onHand+batch <= cap), NOT read off stockTier — stockTier
// short-circuits to StockEmpty at zero on hand, which would hide a batch larger
// than the whole cap (batchQty > cap) and wrongly list a good the tool rejects
// (code_review).
//
// The stock measured against the cap is the UNRESERVED stock
// (sim.UnreservedStock, LLM-1252) — what the engine's craftableNow measures —
// so units held for a buyer's order never read as a full shelf.
func produceBatchReady(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, e sim.RestockEntry, recipe *sim.ItemRecipe) (batchQty int, fitsCap, inputsReady bool) {
	batchQty = recipe.OutputQty
	if batchQty < 1 {
		batchQty = 1
	}
	free := sim.UnreservedStock(snap.Orders, actorID, e.Item, actorSnap.Inventory[e.Item])
	fitsCap = e.Cap() <= 0 || free+batchQty <= e.Cap()
	inputsReady = sim.HasProduceInputs(recipe, actorSnap.Inventory)
	return batchQty, fitsCap, inputsReady
}

// standingShortage finds the longest-standing entry for `item` in the LLM-656
// shortage record, else nil. The daily sweep lists only (keeper, good) pairs
// where no village supplier holds any, and never a good the short keeper makes
// himself, so an entry for one of this producer's own goods is another keeper's
// demand that the sales read cannot see (LLM-658). Named for the keeper's post,
// falling back to the keeper himself; an entry whose keeper is gone from the
// snapshot is skipped — the next sweep drops it. The record is sorted by
// (keeper, item), so on equal days the first keeper's shop is named.
//
// The record is revalidated against the shelves once a visitor tick
// (pruneResolvedShortages), so it is at most a tick stale — except for the
// producer's own landing, whose done-wake renders before that tick: a producer
// holding any of the good is, by the sweep's own supplier test, the end of the
// shortage, so the entry is ignored here rather than let "none is to be had"
// stand beside her stock line.
func standingShortage(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, item sim.ItemKind) *ForgeShortage {
	if actorSnap.Inventory[item] > 0 {
		return nil
	}
	var best *ForgeShortage
	for _, s := range snap.Environment.InputShortages {
		if s.Item != item || s.Days < 1 {
			continue
		}
		keeper := snap.Actors[s.KeeperID]
		if keeper == nil || (best != nil && s.Days <= best.Days) {
			continue
		}
		where := keeper.DisplayName
		if st := snap.Structures[keeper.WorkStructureID]; st != nil && st.DisplayName != "" {
			where = st.DisplayName
		}
		if where == "" {
			where = "the village"
		}
		best = &ForgeShortage{Where: where, Good: shortageGoodLabel(snap.ItemKinds[item], string(item)), Days: s.Days}
	}
	return best
}

// shortageGoodLabel names a good the village has gone without. A count good
// takes its catalog plural ("whetstones", "nails"); a measured good — one whose
// plural is a measure phrase ("cuts of meat", "jugs of milk") — takes the bulk
// label instead ("meat", "milk"), since it is the good that is wanting, not
// the cuts.
func shortageGoodLabel(def *sim.ItemKindDef, kind string) string {
	if def != nil && def.DisplayLabelPlural != "" && !strings.Contains(def.DisplayLabelPlural, " of ") {
		return strings.ToLower(def.DisplayLabelPlural)
	}
	return bulkGoodLabel(def, kind)
}

// dayCountPhrase renders a game-day count as prose: "a day", "3 days".
func dayCountPhrase(n int) string {
	if n == 1 {
		return "a day"
	}
	return strconv.Itoa(n) + " days"
}

// missingProduceInputs returns the display labels of the required inputs the
// actor lacks for ONE batch of item — precisely the shortfall that makes
// buildForgeChoice drop the good (LLM-324) and so withdraws the produce tool.
// Empty when the recipe is unknown, inputless, or fully stocked. Sorted by label
// then kind so the prose is byte-stable across snapshots.
//
// LLM-635: the cues that steer toward MAKING a good — the mend steer's
// "nails are your own work" and the order book's "you've yet to make it" — read
// this so that, whenever the tool they lean on has been withdrawn for want of an
// input, they name that input instead of instructing an action the model has no
// tool for. Left unnamed, the live smith enumerated his tool list, found no
// "forge", and concluded that done() at his post forges — while three sections
// told him to forge. The label is the same catalog label "## Restocking" and
// "## Keeping up production" use, so the noun the model reads here is the one
// its buy/gather tools resolve.
func missingProduceInputs(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, item sim.ItemKind) []string {
	if snap == nil || actorSnap == nil || snap.Recipes == nil {
		return nil
	}
	return inputsShort(snap, actorSnap.Inventory, snap.Recipes[item])
}

// inputsShort is missingProduceInputs over any stock, not only what the actor holds now:
// the ready-time sum asks it of the stock he would have by then (LLM-688).
func inputsShort(snap *sim.Snapshot, stock map[sim.ItemKind]int, recipe *sim.ItemRecipe) []string {
	if recipe == nil {
		return nil
	}
	type short struct {
		label string
		kind  sim.ItemKind
	}
	var shorts []short
	for _, in := range recipe.Inputs {
		if in.Qty <= 0 || stock[in.Item] >= in.Qty {
			continue
		}
		shorts = append(shorts, short{label: itemDisplayLabel(snap, in.Item), kind: in.Item})
	}
	if len(shorts) == 0 {
		return nil
	}
	sort.Slice(shorts, func(i, j int) bool {
		if shorts[i].label != shorts[j].label {
			return shorts[i].label < shorts[j].label
		}
		return shorts[i].kind < shorts[j].kind
	})
	labels := make([]string, len(shorts))
	for i, s := range shorts {
		labels[i] = s.label
	}
	return labels
}

// missingInputsPhrase joins missing-input labels for prose: "water", "iron or
// water". Labels are sanitized here so every caller renders them the same way.
func missingInputsPhrase(labels []string) string {
	clean := make([]string, len(labels))
	for i, l := range labels {
		clean[i] = sanitizeInline(l)
	}
	return strings.Join(clean, " or ")
}

// stockTier reduces on-hand vs cap to the scene's fullness judgment, used for
// NARRATION only. Full means a whole batch wouldn't fit from a POSITIVE on-hand;
// the cue does NOT gate on it — buildForgeChoice computes batchFitsCap directly,
// because stockTier short-circuits to Empty at zero on hand and would miss a batch
// larger than the whole cap. A listed good is therefore never Full (the upstream
// filter dropped it), so the rendered tiers are Empty/Low/Ample. An uncapped good
// (cap 0) never reads Full — there is no shelf to fill.
func stockTier(onHand, cap, batchQty int) StockTier {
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

// movementTier reduces window sell-through to the scene's demand judgment,
// measured in batches — the natural unit of the decision being made.
func movementTier(soldUnits, batchQty int) MovementTier {
	if soldUnits <= 0 {
		return MovementNone
	}
	if batchQty < 1 {
		batchQty = 1
	}
	if soldUnits >= 2*batchQty {
		return MovementBrisk
	}
	if soldUnits >= batchQty {
		return MovementSteady
	}
	return MovementSlow
}

// renderForgeChoice writes the "## Your trade" scene. Content-gated: a
// nil/empty view writes nothing. One short paragraph per good — the situation
// (stock + sell-through, in felt language) then the affordance (batch size,
// work, means) — demand-first, closing with a neutral choice line that names
// the tool. No imperatives and no stat dumps: the scene escalates by tier
// ("you have no porridge left, and folk keep asking") and the model draws the
// conclusion.
func renderForgeChoice(b *strings.Builder, v *ForgeChoiceView) {
	if v == nil || len(v.Items) == 0 {
		return
	}
	b.WriteString("## Your trade\n")
	for _, it := range v.Items {
		b.WriteString(tradeGoodScene(it))
		b.WriteString("\n")
	}
	b.WriteString("Start a batch with produce, or see to other things.\n\n")
}

// tradeGoodScene phrases one good's situation + affordance. Noun-agreement-safe
// by construction: every template hangs its verb on "stock"/"stores"/"folk"/
// "a few"/"none", never on the noun itself, so mass nouns (porridge) and
// count nouns (nails) read equally well.
func tradeGoodScene(it ForgeChoiceItem) string {
	noun := sanitizeInline(it.Noun)
	var s strings.Builder

	// The situation: stock fullness, then sell-through. Only craftable goods reach
	// the scene (buildForgeChoice drops Full stores, LLM-324), so there is no
	// "no room for another batch" tier here — a good with no headroom isn't offered.
	switch it.Stock {
	case StockEmpty:
		if it.AllOwed {
			// LLM-1252: the stock in hand is all held for buyers' orders, so the
			// shelf is bare even though the pack is not.
			s.WriteString("Every one of your " + noun + " on hand is owed on an order")
		} else {
			s.WriteString("You have no " + noun + " on hand")
		}
	case StockLow:
		if it.Glut {
			// LLM-1379: the same stock, stated as a fact, not as a want.
			s.WriteString("You have some " + noun + " on hand")
		} else {
			s.WriteString("Your stock of " + noun + " is running low")
		}
	case StockAmple:
		s.WriteString("You have a fair stock of " + noun)
	}
	// The demand beat. A standing village shortage takes the slot (LLM-658): the
	// sell-through it would otherwise voice is exactly the read that cannot see a
	// good nobody has been able to buy, so the two must not stand side by side.
	if sh := it.Shortage; sh != nil {
		s.WriteString(", and " + sanitizeInline(sh.Where) + " has been without " + sanitizeInline(sh.Good) +
			" for " + dayCountPhrase(sh.Days) + " — none is to be had in the village.")
	} else if it.Glut {
		// LLM-1379: the village-wide read replaces the actor's own sell-through
		// here — his own week can look quiet for reasons of his own, and it is
		// the village's unsold stock that makes another batch a loss.
		s.WriteString(", but " + movementPhrase(sim.MarketMovementUnsold) + ".")
		s.WriteString(" The village price is about " + coinsPhrase(it.GlutVillageUnit) + " each, and the makings run you " +
			makingsCostPhrase(TradeValueItem{CostBatch: it.GlutCost.Batch, CostQty: it.GlutCost.Qty, CostFloor: it.GlutCost.Floor}) +
			makingsMarginPhrase(makingsMarginBelowCost) + ".")
	} else {
		switch it.Movement {
		case MovementBrisk:
			s.WriteString(", and folk keep asking for more.")
		case MovementSteady:
			s.WriteString("; sales were steady this past week.")
		case MovementSlow:
			s.WriteString("; only a few sold this past week.")
		case MovementNone:
			s.WriteString(", and none sold this past week.")
		}
	}

	// The affordance: what another batch takes, closed with a readiness beat on BOTH
	// branches so the scene never leaves "do I have what I need?" open for the model
	// to answer from its real-world prior — the LLM-509 confabulation (a blacksmith,
	// shown only the time for a pure-labor recipe, invented an iron requirement, a
	// supplier, and a debt to source it). Inputs are on hand by construction (LLM-324
	// drops input-short goods), so an inputs recipe reassures the makings are ready
	// and an origin recipe (no inputs) asserts everything needed is already at hand.
	work := it.WorkPhrase
	// LLM-1006: a speed booster the actor lacks is named as optional BEFORE the
	// readiness beat, so the line still ends on it (the LLM-509 invariant) and the
	// beat now plainly covers a batch made without the booster. WorkPhrase is the
	// base-rate cycle, which is exactly the no-booster time.
	if len(it.MissingSpeeds) > 0 {
		work += " without " + sanitizeInline(strings.Join(it.MissingSpeeds, " or ")) + " to hasten it"
	}
	if it.HasInputs {
		s.WriteString(" A batch — " + countPhrase(it.BatchQty) + " more — takes about " + work + ", and you have the makings.")
	} else {
		s.WriteString(" A batch — " + countPhrase(it.BatchQty) + " more — takes about " + work + ", and you have everything you need.")
	}
	return s.String()
}

// missingSpeedInputs returns the display labels of recipe's valid speed inputs,
// in recipe order, when none of them would apply to a batch started now; nil
// when there are none or when any one applies. "Applies" is the exact predicate
// StartProductionCycle uses (production_cycle_commands.go): qty >= 1, a real
// speedup (rate_pct > 100), and inventory >= qty. Speed inputs are independent of
// the required inputs and each other — the recipe/set authoring path
// (sim.ResolveRecipe) rejects an item listed as both, or twice — so the snapshot
// inventory is the inventory the sim checks.
func missingSpeedInputs(snap *sim.Snapshot, recipe *sim.ItemRecipe, inventory map[sim.ItemKind]int) []string {
	var out []string
	for _, si := range recipe.SpeedInputs {
		if si.Qty <= 0 || si.RatePct <= 100 {
			continue
		}
		if inventory[si.Item] >= si.Qty {
			return nil // this one applies, so the batch is not at base rate
		}
		out = append(out, itemDisplayLabel(snap, si.Item))
	}
	return out
}

// countPhrase renders a small batch count as prose ("10"). Kept as its own
// seam so the scene can grow word-counts ("ten") later without touching the
// templates.
func countPhrase(n int) string {
	return strconv.Itoa(n)
}

// recentProducedUnits totals the units of `item` the actor actually made within
// the trailing `window` (off the restart-lossy RecentProduce ring), using the
// snap.PublishedAt − window cutoff so "made" and "sold" share one reference
// instant. No longer narrated by the trade scene (stock fullness already
// carries accumulation); kept for the umbilical and tests.
func recentProducedUnits(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, item sim.ItemKind, window time.Duration) int {
	if snap == nil || actorSnap == nil {
		return 0
	}
	cutoff := snap.PublishedAt.Add(-window)
	total := 0
	for _, e := range actorSnap.RecentProduce {
		if e.Item != item || e.At.Before(cutoff) {
			continue
		}
		total += e.Qty
	}
	return total
}
