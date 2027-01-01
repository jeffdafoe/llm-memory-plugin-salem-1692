package perception

import (
	"fmt"
	"maps"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// idle_hand.go — the hire cues' production facts: how much work a hand could
// speed up.
//
// A hired hand at the keeper's post adds LaborProduceBoostPct of the keeper's
// base rate to a RUNNING batch (sim.produceRateScalePct). The boost shortens the
// work; it never adds a unit the keeper's makings and store room do not already
// allow. So what a hand is worth to a producer is bounded by the work in hand,
// and the hire cues used to say nothing about it.
//
// Two shapes, one view:
//
//   - Idle (LLM-1039). No batch in the works and none able to start — every good
//     either has no room under its carry cap for a whole batch, or lacks its
//     makings. The boost has nothing to act on: "there is no batch a hand could
//     speed up just now." Live: the miller, flour at 18 of 20 (a batch is 5),
//     hired five hands across two days who ground nothing.
//   - Short work in hand (LLM-1099). A batch is running or can start, but the
//     batches the makings and room allow come to less work than the hire would
//     last. The line gives the work in hand on the keeper's own and with a hand,
//     and says that after it there is no batch to speed up. Live: in November the
//     miller ground about an hour a day and paid 308 coins for 58 jobs of four
//     hours or more, each next to a running batch, so the idle line never showed.
//
// Two kinds of batch need care in that second shape (LLM-1596), both from the
// smith, who makes four of his five goods with water and never read a line:
//
//   - Goods that share makings. What the makings allow depends on which good he
//     starts, so the line gives the most the work can come to, and says "at most".
//   - A good that sits unsold. He can always start one more skillet, but with
//     skillets on the shelf and none sold this past week it is no work worth a
//     hand. Such batches are left out of the figures and named after them. One that
//     is already in the works counts: a hand does hurry it.
//
// Both state the production fact as a scene and leave the hire decision to the
// model — offer_work and accept_work are untouched. They speak only of
// production ("no batch a hand could speed up"): a hand may still stoke a hearth
// or mind the shop, and the line must not read as a verdict on the hire.
//
// The idle line and the "## Your trade" menu (buildForgeChoice) are mutually
// exclusive, not exact complements: both read produceBatchReady, the menu lists
// the goods a batch could start for, and the idle line shows only when there are
// none. The work-in-hand line can sit beside the menu: a batch that can start is
// work in hand.

// Somebody who makes nothing can still have work for a hand: his hand helps whoever
// makes the goods at his workplace (Snapshot.HandHelpsMaker, LLM-1709). He reads the same two
// lines about that maker, by name. Live: Enos Garrick, who only fells logs, took on a hand
// for the saw on a morning when his father's stores had room for one batch of boards.

// IdleHandView is the content-gated hire-cue production view. nil means neither the
// subject nor anyone at his workplace makes anything, or a hand has work to speed up for
// as long as any hire lasts, and render writes nothing. Either the idle fields (Full,
// Short) or InHand is set, never both.
type IdleHandView struct {
	// Full names the goods whose stores have no room for another whole batch,
	// in policy order. Labels as shortageGoodLabel gives them ("flour",
	// "shovels").
	Full []string
	// Short lists the goods that lack their makings, in policy order.
	Short []IdleHandShort
	// InHand is the work a hand could speed up when there is some (LLM-1099).
	// Whether it renders depends on how long the hire would last, which only
	// render knows, so build always fills it when there is work and the boost is
	// on.
	InHand *WorkInHand
	// Maker is the label of the one who makes the goods, when that is not the subject
	// but somebody at his workplace. "" when the subject makes them himself.
	Maker string
}

// IdleHandShort is one good the keeper cannot start a batch of for want of its
// inputs.
type IdleHandShort struct {
	Good    string   // the good's label ("flour")
	Missing []string // the missing inputs' labels ("wheat"), as missingProduceInputs gives them
}

// WorkInHand is the production the keeper has in hand right now: the batch in
// the works plus the whole batches the held makings and free store room allow
// after it. Minutes are whole and at least 1 when there is any work, for the
// prose; the show/hide decision reads WithHandSeconds, so rounding never moves it.
// All three are 0 when Unsold names the only batches that could start.
type WorkInHand struct {
	// Running is the label of the good whose batch is in the works, "" when none.
	Running string
	// More lists the further whole batches, by good, in policy order.
	More []WorkInHandGood
	// AloneMinutes is the work at the keeper's base rate. WithHandMinutes is the
	// same work with one hand at the post (base × 100 / (100 + boost), the scale
	// produceRateScalePct applies), and WithHandSeconds the same unrounded.
	AloneMinutes    int
	WithHandMinutes int
	WithHandSeconds int64
	// MakingsShort is set when goods share makings that may not stretch to all the
	// batches in More.
	MakingsShort bool
	// AtMost is set when the figures are the most the work can come to, not the
	// exact sum: the makings are short, or a hastening input (bar iron) would go to
	// one batch or another.
	AtMost bool
	// Unsold names the goods the stores allow a batch of whose stock has not sold
	// this past week. Their batches are not in the figures.
	Unsold []string
}

// WorkInHandGood is a count of whole batches of one good.
type WorkInHandGood struct {
	Good    string
	Batches int
}

// maxProjectedBatches is a backstop on the work-in-hand projection's loop.
// The projection already stops once the work outlasts the longest hire, which
// any live recipe reaches in a few batches; this only guards a pathological
// catalog (a near-zero cycle, an absurd boost). Hitting it gives no line: the
// projection has not shown that nothing more can start.
const maxProjectedBatches = 1000

// buildIdleHand returns the view for the subject's hire cues, or nil. Pure over
// the snapshot.
//
// Not gated on location: offer_work brings the hand to the employer's post
// wherever the deal is struck, and the stores are the stores.
//
// Suppressed while the subject's own business is worn to the repair threshold:
// a hired hand mends the employer's stall (sim.WearableStallToMend), so there is
// real work for one, and a line saying otherwise would steer a keeper off the
// help that reopens a degraded shop. The same suppression covers the full
// production block (pct 0), which only happens while degraded.
func buildIdleHand(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) *IdleHandView {
	if snap == nil || actorSnap == nil || snap.Recipes == nil {
		return nil
	}
	if !snap.IsMaker(actorSnap) {
		makerID := makerBeside(snap, actorID)
		if makerID == "" {
			return nil // a hand's worth to them is not output
		}
		// A hand mends only his employer's own stall, so the maker's is no work for him.
		view := buildMakersIdleHand(snap, makerID, snap.Actors[makerID])
		if view != nil {
			view.Maker = employerLabelFor(snap, actorSnap, makerID)
		}
		return view
	}
	// Not while the mend is the wright's paid work (LLM-1092): a hand may not
	// do it then, so there is no stall for him to mend.
	if stall := sim.OwnedWearableStall(snap.VillageObjects, actorID); stall != nil &&
		sim.StallRepairable(stall, snap.StallWearRepairThreshold, snap.StallWearDegradeThreshold) &&
		!repairIsWrightsWork(snap, stall) {
		return nil // a hand has a stall to mend
	}
	return buildMakersIdleHand(snap, actorID, actorSnap)
}

// makerBeside is the one at the subject's workplace whom the subject's hand would help,
// or "" when there is none. With two makers there a line about one would say too little
// about the work, so that gives "" too; no workplace has two today.
func makerBeside(snap *sim.Snapshot, actorID sim.ActorID) sim.ActorID {
	found := sim.ActorID("")
	for id, other := range snap.Actors {
		if id == actorID || other == nil || !snap.IsMaker(other) || !snap.HandHelpsMaker(actorID, id) {
			continue
		}
		if found != "" {
			return ""
		}
		found = id
	}
	return found
}

// buildMakersIdleHand is the view of one maker's goods, whoever reads it.
func buildMakersIdleHand(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) *IdleHandView {
	if batchRunning(actorSnap) {
		return buildWorkInHand(snap, actorID, actorSnap) // a batch is running — the boost hurries it
	}
	view := &IdleHandView{}
	for _, e := range actorSnap.RestockPolicy.ProduceEntries() {
		recipe := snap.Recipes[e.Item]
		if recipe == nil || recipe.RateQty <= 0 || recipe.RatePerHours <= 0 {
			continue // not makeable — the same validity test as buildForgeChoice
		}
		// The same readiness test the "## Your trade" menu filters on. A good that
		// passes both axes is a batch a hand could hurry, so the idle line is false
		// and the work-in-hand line takes over.
		_, fitsCap, inputsReady := produceBatchReady(snap, actorID, actorSnap, e, recipe)
		if fitsCap && inputsReady {
			return buildWorkInHand(snap, actorID, actorSnap)
		}
		label := shortageGoodLabel(snap.ItemKinds[e.Item], string(e.Item))
		// No room first: a good with no room for a whole batch is idle whatever
		// its makings, and buying the makings would not change it.
		if !fitsCap {
			view.Full = append(view.Full, label)
			continue
		}
		view.Short = append(view.Short, IdleHandShort{Good: label, Missing: missingProduceInputs(snap, actorSnap, e.Item)})
	}
	if len(view.Full) == 0 && len(view.Short) == 0 {
		return nil // only a batch that lands in a moment, of a good off his list
	}
	return view
}

// batchRunning reports whether the subject has a batch in the works with work
// left on it. A production marker with no seconds left is a batch that lands on
// the next produce sweep: it is not work a hand could speed up, and its output
// is not yet in the stores, so it counts as neither.
func batchRunning(actorSnap *sim.ActorSnapshot) bool {
	return actorSnap.ProductionItem != "" && actorSnap.ProductionRemainingSeconds > 0
}

// producedGoodsChain reports whether one good the subject makes is an input of
// another, a hastening one included. Then making the second makes room for more of
// the first, so the room the stores have now is no bound on the work, and the line
// stays out.
func producedGoodsChain(snap *sim.Snapshot, entries []sim.RestockEntry) bool {
	outputs := map[sim.ItemKind]bool{}
	for _, e := range entries {
		if sim.CycleDurationSeconds(snap.Recipes[e.Item]) > 0 {
			outputs[e.Item] = true
		}
	}
	for item := range outputs {
		for _, in := range snap.Recipes[item].Inputs {
			if in.Qty > 0 && outputs[in.Item] {
				return true
			}
		}
		for _, si := range snap.Recipes[item].SpeedInputs {
			if speedInputApplies(si) && outputs[si.Item] {
				return true
			}
		}
	}
	return false
}

// buildWorkInHand projects the running batch and the whole batches that could
// follow it from what the subject holds now, and returns the work-in-hand view,
// or nil when the boost is off (a hand then speeds nothing, and there is no
// "with a hand" figure to give), a hand is already working for the subject (the
// "on your own" figure would be false), the subject's business is degraded (its
// production runs at a sapped or blocked rate this estimate does not model),
// one of the subject's goods is made from another (producedGoodsChain), there is
// no work, or the work outlasts the longest hire (the line could never show).
//
// The projection runs over a copy of the inventory. A running batch counts its
// remaining work and adds its batch to the stores, because it lands before the
// next batch can start and so takes room from it. Then each good is counted on its
// own (batchesAlone) and the counts are added up. For goods that share no makings,
// or whose makings stretch to all of them, that is all the work there is; for the
// rest it is an upper bound (WorkInHand.MakingsShort, AtMost). The figures err only towards more
// work, so the line never tells a keeper he has less for a hand than he has. A
// duration is an estimate in any case ("about"): the base rate, before any cold sap.
//
// It does not look ahead to sales: the room is the room the stores have now, so
// selling stock can only lengthen the work, which the next prompt will show.
func buildWorkInHand(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) *IdleHandView {
	boost := snap.LaborProduceBoostPct
	if boost <= 0 || subjectHasWorkingHand(snap, actorID) || ownerBusinessDegraded(snap, actorID) {
		return nil
	}
	entries := actorSnap.RestockPolicy.ProduceEntries()
	if producedGoodsChain(snap, entries) {
		return nil
	}
	// withHand is the work's wall time with one hand at the post, by the integer
	// scale produceRateScalePct applies. int64: seconds × 100 cannot overflow.
	withHand := func(seconds int64) int64 { return seconds * 100 / int64(100+boost) }
	// Past this the hand has work for the whole of any hire, so no line can show.
	longestHire := int64(sim.MaxLaborDurationMinutes) * 60

	// The running batch goes into the stores, so they are reckoned beside the pack.
	stores := actorSnap.Goods.Counts()

	var seconds int64
	inHand := &WorkInHand{}
	if batchRunning(actorSnap) {
		item := actorSnap.ProductionItem
		seconds += actorSnap.ProductionRemainingSeconds
		batch := actorSnap.ProductionBatchQty
		if batch < 1 {
			batch = 1
			if r := snap.Recipes[item]; r != nil && r.OutputQty > 1 {
				batch = r.OutputQty
			}
		}
		stores[item] += batch
		inHand.Running = shortageGoodLabel(snap.ItemKinds[item], string(item))
	}

	// How many batches of each good could follow, each good alone on the whole of
	// the stores. Goods that share an input are each given all of it, so together
	// they may be more than the makings cover, never fewer.
	type goodInHand struct {
		recipe  *sim.ItemRecipe
		batches int
		unsold  bool
	}
	goods := make([]goodInHand, len(entries))
	counted := map[sim.ItemKind]int{}    // required inputs of the batches in the figures
	claimed := map[sim.ItemKind]int{}    // every input any batch could take, hastening ones too
	users := map[sim.ItemKind]int{}      // how many of the goods in the figures need the item
	mostAtOnce := map[sim.ItemKind]int{} // the most of the item that one of their batches needs
	for i, e := range entries {
		g := goodInHand{
			recipe:  snap.Recipes[e.Item],
			batches: batchesAlone(snap, actorID, actorSnap, stores, e),
			unsold:  sitsUnsold(snap, actorID, e.Item, stores[e.Item]),
		}
		if g.batches >= maxProjectedBatches {
			return nil // the count was cut short, so neither its work nor its claims are known
		}
		goods[i] = g
		if g.batches == 0 {
			continue
		}
		for _, in := range g.recipe.Inputs {
			claimed[in.Item] += g.batches * max(in.Qty, 0)
			if !g.unsold {
				counted[in.Item] += g.batches * max(in.Qty, 0)
				users[in.Item]++
				mostAtOnce[in.Item] = max(mostAtOnce[in.Item], in.Qty)
			}
		}
		for _, si := range g.recipe.SpeedInputs {
			claimed[si.Item] += g.batches * max(si.Qty, 0)
		}
	}
	for i, e := range entries {
		g := goods[i]
		if g.batches == 0 {
			continue
		}
		label := shortageGoodLabel(snap.ItemKinds[e.Item], string(e.Item))
		if g.unsold {
			inHand.Unsold = append(inHand.Unsold, label)
			continue
		}
		work, exact := batchesWork(g.recipe, g.batches, stores, claimed, !snap.SpeedInputsByWorkload)
		seconds += work
		inHand.AtMost = inHand.AtMost || !exact
		inHand.More = append(inHand.More, WorkInHandGood{Good: label, Batches: g.batches})
	}
	for item, qty := range counted {
		short := qty > stores[item]
		if durability := sim.DurableToolUses(snap.ItemKinds, item); durability > 0 {
			// A tool is worn, not used up, so its uses are the measure. They settle it
			// only when a batch needs one tool: a batch that needs two at once can be
			// stopped by the break of one, and which batch breaks it depends on the order.
			runway := sim.ToolRunwayUses(actorSnap.Goods, item, stores[item], durability)
			short = users[item] > 1 && (mostAtOnce[item] > 1 || int64(qty) > runway)
		}
		inHand.MakingsShort = inHand.MakingsShort || short
	}
	inHand.AtMost = inHand.AtMost || inHand.MakingsShort
	if withHand(seconds) >= longestHire || (seconds <= 0 && len(inHand.Unsold) == 0) {
		return nil
	}
	if seconds > 0 {
		inHand.AloneMinutes = wholeMinutes(seconds)
		inHand.WithHandSeconds = withHand(seconds)
		inHand.WithHandMinutes = wholeMinutes(inHand.WithHandSeconds)
	}
	return &IdleHandView{InHand: inHand}
}

// batchesAlone counts the whole batches of one good that the stores allow when
// nothing else is made from them: while a batch fits under the cap and the
// makings are held. A batch takes its inputs out as StartProductionCycle does
// (spendInputs). It stops at maxProjectedBatches.
func batchesAlone(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, stores sim.Counts, e sim.RestockEntry) int {
	recipe := snap.Recipes[e.Item]
	if sim.CycleDurationSeconds(recipe) <= 0 {
		return 0 // not makeable
	}
	batchQty := max(recipe.OutputQty, 1)
	inv := maps.Clone(stores)
	// Each durable tool's remaining uses across every unit held, filled on first use.
	toolUses := map[sim.ItemKind]int64{}
	n := 0
	for n < maxProjectedBatches {
		// Reserved units take no room under the cap (LLM-1252), as in
		// produceBatchReady.
		if e.Cap() > 0 && sim.UnreservedStock(snap.Orders, actorID, e.Item, inv[e.Item])+batchQty > e.Cap() {
			break // no room for a whole batch
		}
		if !sim.HasProduceInputs(recipe, inv) {
			break
		}
		spendInputs(snap, actorSnap, inv, toolUses, recipe)
		inv[e.Item] += batchQty
		n++
	}
	return n
}

// batchesWork is the work, in seconds, of n batches of one good. A speed input (the
// bar iron that halves a shovel's time, LLM-511) shortens only the batches that are
// certain to get it: those the stores cover after every other claim on the item, by
// any good, is met in full. What is not certain runs at the base rate, so the sum is
// never less than the work there is. exact is false when a batch that was counted at
// the base rate could get the input after all, in some order of the work. hasten is
// false when his workload decides over each batch as it starts (LLM-1673): what is
// ahead of him then can change with every batch, so none is certain to get the input.
// All are counted at the base rate, and a held input makes the sum inexact.
func batchesWork(recipe *sim.ItemRecipe, n int, stores, claimed map[sim.ItemKind]int, hasten bool) (seconds int64, exact bool) {
	exact = true
	for batch := 1; batch <= n; batch++ {
		cycle := sim.CycleDurationSeconds(recipe)
		for _, si := range recipe.SpeedInputs {
			if !speedInputApplies(si) {
				continue
			}
			others := claimed[si.Item] - n*si.Qty
			switch need := batch * si.Qty; {
			case hasten && stores[si.Item]-others >= need:
				cycle = sim.SpeededCycleSeconds(cycle, si.RatePct)
			case stores[si.Item] >= need:
				exact = false
			}
		}
		seconds += cycle
	}
	return seconds, exact
}

// speedInputApplies is the validity test StartProductionCycle makes before it
// spends a speed input: a positive quantity and a real speedup.
func speedInputApplies(si sim.SpeedInput) bool {
	return si.Qty > 0 && si.RatePct > 100
}

// sitsUnsold reports whether more of a good would only add to stock that does not
// sell: he has some free to sell, and has sold none this past week, the same read
// that the "## Your trade" menu gives as "none sold this past week". An empty
// shelf, or one held for buyers' orders, is a reason to make the good, so it never
// counts as unsold.
func sitsUnsold(snap *sim.Snapshot, actorID sim.ActorID, item sim.ItemKind, held int) bool {
	if sim.UnreservedStock(snap.Orders, actorID, item, held) <= 0 {
		return false
	}
	units, _ := sellerRecentSales(snap, actorID, item, restockSalesWindow)
	return units == 0
}

// spendInputs takes one batch's required inputs out of inv, as StartProductionCycle does:
// a durable tool wears one use per unit of the recipe's quantity and leaves the stores
// when its uses run out; any other input is consumed. toolUses carries each tool's uses
// left from one batch to the next, filled on first use. An input there is too little of
// goes to none.
func spendInputs(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, inv map[sim.ItemKind]int, toolUses map[sim.ItemKind]int64, recipe *sim.ItemRecipe) {
	for _, in := range recipe.Inputs {
		if in.Qty <= 0 {
			continue
		}
		if durability := sim.DurableToolUses(snap.ItemKinds, in.Item); durability > 0 {
			uses, seen := toolUses[in.Item]
			if !seen {
				uses = sim.ToolRunwayUses(actorSnap.Goods, in.Item, inv[in.Item], durability)
			}
			uses = max(uses-int64(in.Qty), 0)
			toolUses[in.Item] = uses
			// Units still held = the uses left, rounded up to whole units.
			inv[in.Item] = int((uses + int64(durability) - 1) / int64(durability))
			continue
		}
		inv[in.Item] = max(inv[in.Item]-in.Qty, 0)
	}
}

// subjectHasWorkingHand reports whether any hand helps the subject with his goods now
// (a Working labor offer of his, or of somebody whose hands help him).
func subjectHasWorkingHand(snap *sim.Snapshot, actorID sim.ActorID) bool {
	for _, o := range snap.LaborLedger {
		if o != nil && o.State == sim.LaborStateWorking && snap.HandHelpsMaker(o.EmployerID, actorID) {
			return true
		}
	}
	return false
}

// wholeMinutes rounds seconds to the nearest minute, at least 1 for any work.
func wholeMinutes(seconds int64) int {
	m := int((seconds + 30) / 60)
	if m < 1 {
		return 1
	}
	return m
}

// idleHandShows reports whether the view renders anything for a hire of
// jobMinutes: the idle line always, the work-in-hand line only when one hand
// would finish the work before the hire ends.
func idleHandShows(v *IdleHandView, jobMinutes int) bool {
	if v == nil {
		return false
	}
	if len(v.Full) > 0 || len(v.Short) > 0 {
		return true
	}
	// Unrounded: 3 h 59 m 40 s of work is shorter than a 4-hour job even though
	// it reads "about 4 hours".
	return v.InHand != nil && v.InHand.WithHandSeconds < int64(jobMinutes)*60
}

// renderIdleHand writes the one scene line for a hire of jobMinutes.
// Content-gated: writes nothing when idleHandShows is false.
func renderIdleHand(b *strings.Builder, v *IdleHandView, jobMinutes int) {
	if !idleHandShows(v, jobMinutes) {
		return
	}
	if v.InHand != nil {
		renderWorkInHand(b, v.InHand, v.Maker)
		return
	}
	// "your stores have", or "Jotham Garrick's stores have" when he only works beside
	// the one who makes the goods.
	stores, hasNot := "your stores", "you have not"
	if v.Maker != "" {
		stores, hasNot = sanitizeInline(v.Maker)+"'s stores", sanitizeInline(v.Maker)+" has not"
	}
	var clauses []string
	// "No room for a whole batch", not "full until some is sold": 18 of 20 is not
	// full, and a batch larger than the whole cap fits no matter what is sold.
	if len(v.Full) > 0 {
		clauses = append(clauses, stores+" have no room for a whole batch of "+joinGoods(v.Full))
	}
	for _, s := range v.Short {
		if len(s.Missing) == 0 {
			clauses = append(clauses, hasNot+" the makings for another batch of "+sanitizeInline(s.Good))
			continue
		}
		// Lower-cased: catalog display labels are capitalized ("Wheat") for menus,
		// and this line names no tool argument that needs the exact label.
		clauses = append(clauses, hasNot+" the "+strings.ToLower(missingInputsPhrase(s.Missing))+" for another batch of "+sanitizeInline(s.Good))
	}
	line := strings.Join(clauses, ", and ")
	first, size := utf8.DecodeRuneInString(line) // it can be a name's
	b.WriteString(string(unicode.ToUpper(first)) + line[size:] + " — there is no batch a hand could speed up just now.\n")
}

// renderWorkInHand writes the work-in-hand line: what the work is, how long it
// takes alone and with a hand, and what is left after it. One sentence of
// fact and one of consequence, the idle line's register:
//
//	The batch of flour now in the works is all the work in hand: about 1 hour
//	on your own, or about 40 minutes with a hand helping. After that there is
//	no batch a hand could speed up.
//	The batch of flour now in the works, and the 1 more batch of flour your
//	makings and store room allow, are all the work in hand: ...
//	The 2 batches of flour your makings and store room allow are all the work
//	in hand: ...
//
// When goods share makings that do not stretch to all of them:
//
//	The batch of nails now in the works, and as many of the 9 more batches of
//	nails and 1 batch of shovels as your makings stretch to, are all the work in
//	hand: at most about 4 hours on your own, or about 3 hours with a hand helping.
//
// When a good that sits unsold was left out, the last sentence says so. It does not
// say that such a batch could still start then: the work before it may take the last
// of the makings.
//
//	... After that there is no batch a hand could speed up, leaving aside more
//	skillets, of which none sold this past week.
//
// and when that is all there is, it is the whole line.
//
// maker is the one who makes the goods, for a reader who only works beside him:
//
//	The 1 batch of boards Jotham Garrick's makings and store room allow is all the
//	work in hand: about 2 hours for Jotham Garrick alone, or ...
func renderWorkInHand(b *strings.Builder, w *WorkInHand, maker string) {
	who, whose, alone := "you", "your", "on your own"
	if maker != "" {
		who = sanitizeInline(maker)
		whose, alone = who+"'s", "for "+who+" alone"
	}
	if w.WithHandSeconds <= 0 {
		b.WriteString("The only batches " + who + " could start are of " + joinGoods(w.Unsold) +
			", and none sold this past week. There is no other work in hand that a hand could speed up.\n")
		return
	}
	batches := make([]string, 0, len(w.More))
	total := 0
	for _, g := range w.More {
		// "1 more batch of flour" after a running batch of flour; every other good
		// drops the "more".
		more := ""
		if w.Running == g.Good {
			more = "more "
		}
		noun := "batches"
		if g.Batches == 1 {
			noun = "batch"
		}
		batches = append(batches, fmt.Sprintf("%d %s%s of %s", g.Batches, more, noun, sanitizeInline(g.Good)))
		total += g.Batches
	}
	further := "the " + joinPhrases(batches) + " " + whose + " makings and store room allow"
	most := ""
	if w.MakingsShort {
		further = "as many of the " + joinPhrases(batches) + " as " + whose + " makings stretch to"
	}
	if w.AtMost {
		most = "at most "
	}
	var sentence string
	switch {
	case w.Running != "" && len(batches) == 0:
		sentence = "The batch of " + sanitizeInline(w.Running) + " now in the works is all the work in hand:"
	case w.Running != "":
		sentence = "The batch of " + sanitizeInline(w.Running) + " now in the works, and " + further + ", are all the work in hand:"
	default:
		verb := "are"
		if total == 1 {
			verb = "is"
		}
		sentence = strings.ToUpper(further[:1]) + further[1:] + " " + verb + " all the work in hand:"
	}
	b.WriteString(sentence + " " + most + "about " + humanizeWorkMinutes(w.AloneMinutes) + " " + alone + ", or about " +
		humanizeWorkMinutes(w.WithHandMinutes) + " with a hand helping. ")
	b.WriteString("After that there is no batch a hand could speed up")
	if len(w.Unsold) > 0 {
		b.WriteString(", leaving aside more " + joinGoods(w.Unsold) + ", of which none sold this past week")
	}
	b.WriteString(".\n")
}

// idleHandInOffers reports whether the work-offers section will carry the line:
// it renders there once when a pending offer is a hand offering to work for the
// subject and the line shows for the longest such offer. The offer_work cue then
// omits it, so a prompt with both a pending offer and another hireable hand
// prints the line once, by the decision.
func idleHandInOffers(idle *IdleHandView, offers []LaborOfferView) bool {
	handOffers := false
	for _, o := range offers {
		if !o.SubjectIsWorker() {
			handOffers = true
			break
		}
	}
	return handOffers && idleHandShows(idle, longestHandOffer(offers))
}

// longestHandOffer is the longest job, in minutes, among the offers in which a
// hand offers to work for the subject; 0 when there are none.
func longestHandOffer(offers []LaborOfferView) int {
	longest := 0
	for _, o := range offers {
		if o.SubjectIsWorker() {
			continue
		}
		if o.DurationMin > longest {
			longest = o.DurationMin
		}
	}
	return longest
}

// joinGoods joins sanitized good labels for prose: "flour", "nails and
// shovels", "nails, shovels and skillets".
func joinGoods(labels []string) string {
	clean := make([]string, len(labels))
	for i, l := range labels {
		clean[i] = sanitizeInline(l)
	}
	return joinPhrases(clean)
}

// joinPhrases joins already-clean phrases for prose, the joinGoods shape.
func joinPhrases(clean []string) string {
	switch len(clean) {
	case 0:
		return ""
	case 1:
		return clean[0]
	}
	return strings.Join(clean[:len(clean)-1], ", ") + " and " + clean[len(clean)-1]
}
