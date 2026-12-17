package perception

import (
	"fmt"
	"strings"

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

// IdleHandView is the content-gated hire-cue production view. nil means the
// subject makes nothing, or a hand has work to speed up for as long as any hire
// lasts, and render writes nothing. Either the idle fields (Full, Short) or
// InHand is set, never both.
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
}

// IdleHandShort is one good the keeper cannot start a batch of for want of its
// inputs.
type IdleHandShort struct {
	Good    string   // the good's label ("flour")
	Missing []string // the missing inputs' labels ("wheat"), as missingProduceInputs gives them
}

// WorkInHand is the production the keeper has in hand right now: the batch in
// the works plus the whole batches the held makings and free store room allow
// after it. Minutes are whole and at least 1, for the prose; the show/hide
// decision reads WithHandSeconds, so rounding never moves it.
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
	if snap == nil || actorSnap == nil || actorSnap.RestockPolicy == nil || snap.Recipes == nil {
		return nil
	}
	// Not while the mend is the wright's paid work (LLM-1092): a hand may not
	// do it then, so there is no stall for him to mend.
	if stall := sim.OwnedWearableStall(snap.VillageObjects, actorID); stall != nil &&
		sim.StallRepairable(stall, snap.StallWearRepairThreshold, snap.StallWearDegradeThreshold) &&
		!repairIsWrightsWork(snap, stall) {
		return nil // a hand has a stall to mend
	}
	if batchRunning(actorSnap) {
		return buildWorkInHand(snap, actorID, actorSnap) // a batch is running — the boost hurries it
	}
	view := &IdleHandView{}
	makes := false
	for _, e := range actorSnap.RestockPolicy.ProduceEntries() {
		recipe := snap.Recipes[e.Item]
		if recipe == nil || recipe.RateQty <= 0 || recipe.RatePerHours <= 0 {
			continue // not makeable — the same validity test as buildForgeChoice
		}
		makes = true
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
	if !makes {
		return nil // not a producer — a hand's worth to them is not output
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

// producedGoodsCompete reports whether the subject's makeable goods draw on one
// another: two of them share an input, or one is an input of another. Then
// what the makings and room allow depends on which good the keeper starts
// first (one iron in a one-hour nail batch or in a six-hour plough batch), so
// no single figure is "all the work in hand", and the line stays out. The
// miller, and every keeper who makes one good, never competes.
func producedGoodsCompete(snap *sim.Snapshot, entries []sim.RestockEntry) bool {
	usedBy := map[sim.ItemKind]bool{}
	outputs := map[sim.ItemKind]bool{}
	for _, e := range entries {
		recipe := snap.Recipes[e.Item]
		if sim.CycleDurationSeconds(recipe) <= 0 {
			continue // not makeable
		}
		outputs[e.Item] = true
		seen := map[sim.ItemKind]bool{} // one recipe listing an input twice is not a share
		for _, in := range recipe.Inputs {
			if in.Qty <= 0 || seen[in.Item] {
				continue
			}
			seen[in.Item] = true
			if usedBy[in.Item] {
				return true
			}
			usedBy[in.Item] = true
		}
	}
	for item := range usedBy {
		if outputs[item] {
			return true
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
// the subject's goods compete for makings (producedGoodsCompete), there is no
// work, or the work outlasts the longest hire (the line could never show).
//
// The projection runs over a copy of the inventory. A running batch counts its
// remaining work and adds its batch to the stores, because it lands before the
// next batch can start and so takes room from it. Then, for each produce entry,
// it starts batches while a whole batch fits under the cap and the makings are
// held. Because the goods do not compete, the order does not change the total,
// and when no entry can start another batch there is no more work: "all the
// work in hand" is exact, and only the duration is an estimate ("about": the
// base rate, before any cold sap). A batch takes its inputs out as
// StartProductionCycle does: a durable tool (catalog DurabilityUses > 0) is
// worn one use per unit of the recipe's quantity and leaves the stores when its
// uses run out (applyToolWear); any other input is consumed.
//
// It does not look ahead to sales: the room is the room the stores have now, so
// selling stock can only lengthen the work, which the next prompt will show.
func buildWorkInHand(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) *IdleHandView {
	boost := snap.LaborProduceBoostPct
	if boost <= 0 || subjectHasWorkingHand(snap, actorID) || ownerBusinessDegraded(snap, actorID) {
		return nil
	}
	entries := actorSnap.RestockPolicy.ProduceEntries()
	if producedGoodsCompete(snap, entries) {
		return nil
	}
	// withHand is the work's wall time with one hand at the post, by the integer
	// scale produceRateScalePct applies. int64: seconds × 100 cannot overflow.
	withHand := func(seconds int64) int64 { return seconds * 100 / int64(100+boost) }
	// Past this the hand has work for the whole of any hire, so no line can show.
	longestHire := int64(sim.MaxLaborDurationMinutes) * 60

	// Copy, because the projection takes inputs out and puts batches in, and the
	// snapshot's map is shared with every other reader.
	inv := make(map[sim.ItemKind]int, len(actorSnap.Inventory))
	for k, v := range actorSnap.Inventory {
		inv[k] = v
	}
	// toolUses is each durable tool's remaining uses across every unit held,
	// filled on first use from the same runway sum the production-inputs cue
	// uses (sim.ToolRunwayUses), so the two cannot drift.
	toolUses := map[sim.ItemKind]int64{}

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
		inv[item] += batch
		inHand.Running = shortageGoodLabel(snap.ItemKinds[item], string(item))
	}

	counts := make([]int, len(entries))
	total := 0
	// Passes, one batch of each good per pass, until a pass starts nothing. With
	// goods that do not compete a single pass per good would do; the passes
	// keep the walk the same shape whatever the policy order.
	for {
		started := false
		for i, e := range entries {
			recipe := snap.Recipes[e.Item]
			cycle := sim.CycleDurationSeconds(recipe)
			if cycle <= 0 {
				continue // not makeable
			}
			batchQty := recipe.OutputQty
			if batchQty < 1 {
				batchQty = 1
			}
			// Reserved units take no room under the cap (LLM-1252), as in
			// produceBatchReady.
			if e.Cap() > 0 && sim.UnreservedStock(snap.Orders, actorID, e.Item, inv[e.Item])+batchQty > e.Cap() {
				continue // no room for a whole batch
			}
			if !sim.HasProduceInputs(recipe, inv) {
				continue
			}
			spendInputs(snap, actorSnap, inv, toolUses, recipe)
			inv[e.Item] += batchQty
			seconds += cycle
			counts[i]++
			total++
			started = true
			if withHand(seconds) >= longestHire || total >= maxProjectedBatches {
				return nil
			}
		}
		if !started {
			break
		}
	}
	for i, n := range counts {
		if n > 0 {
			inHand.More = append(inHand.More, WorkInHandGood{Good: shortageGoodLabel(snap.ItemKinds[entries[i].Item], string(entries[i].Item)), Batches: n})
		}
	}
	if seconds <= 0 || withHand(seconds) >= longestHire {
		return nil
	}
	inHand.AloneMinutes = wholeMinutes(seconds)
	inHand.WithHandSeconds = withHand(seconds)
	inHand.WithHandMinutes = wholeMinutes(inHand.WithHandSeconds)
	return &IdleHandView{InHand: inHand}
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
				uses = sim.ToolRunwayUses(inv[in.Item], actorSnap.ToolWear[in.Item], actorSnap.WornSpares[in.Item], durability)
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

// subjectHasWorkingHand reports whether any hand is at work for the subject now
// (a Working labor offer with the subject as employer).
func subjectHasWorkingHand(snap *sim.Snapshot, actorID sim.ActorID) bool {
	for _, o := range snap.LaborLedger {
		if o != nil && o.EmployerID == actorID && o.State == sim.LaborStateWorking {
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
		renderWorkInHand(b, v.InHand)
		return
	}
	var clauses []string
	// "No room for a whole batch", not "full until some is sold": 18 of 20 is not
	// full, and a batch larger than the whole cap fits no matter what is sold.
	if len(v.Full) > 0 {
		clauses = append(clauses, "your stores have no room for a whole batch of "+joinGoods(v.Full))
	}
	for _, s := range v.Short {
		if len(s.Missing) == 0 {
			clauses = append(clauses, "you have not the makings for another batch of "+sanitizeInline(s.Good))
			continue
		}
		// Lower-cased: catalog display labels are capitalized ("Wheat") for menus,
		// and this line names no tool argument that needs the exact label.
		clauses = append(clauses, "you have not the "+strings.ToLower(missingInputsPhrase(s.Missing))+" for another batch of "+sanitizeInline(s.Good))
	}
	line := strings.Join(clauses, ", and ")
	b.WriteString(strings.ToUpper(line[:1]) + line[1:] + " — there is no batch a hand could speed up just now.\n")
}

// renderWorkInHand writes the work-in-hand line: what the work is, how long it
// takes alone and with a hand, and that nothing follows it. One sentence of
// fact and one of consequence, the idle line's register:
//
//	The batch of flour now in the works is all the work in hand: about 1 hour
//	on your own, or about 40 minutes with a hand helping. After that there is
//	no batch a hand could speed up.
//	The batch of flour now in the works, and the 1 more batch of flour your
//	makings and store room allow, are all the work in hand: ...
//	The 2 batches of flour your makings and store room allow are all the work
//	in hand: ...
func renderWorkInHand(b *strings.Builder, w *WorkInHand) {
	batches := make([]string, 0, len(w.More))
	total := 0
	for i, g := range w.More {
		// "1 more batch of flour" after a running batch; later goods, and every
		// good when nothing runs, drop the "more".
		more := ""
		if w.Running != "" && i == 0 {
			more = "more "
		}
		noun := "batches"
		if g.Batches == 1 {
			noun = "batch"
		}
		batches = append(batches, fmt.Sprintf("%d %s%s of %s", g.Batches, more, noun, sanitizeInline(g.Good)))
		total += g.Batches
	}
	var sentence string
	switch {
	case w.Running != "" && len(batches) == 0:
		sentence = "The batch of " + sanitizeInline(w.Running) + " now in the works is all the work in hand:"
	case w.Running != "":
		sentence = "The batch of " + sanitizeInline(w.Running) + " now in the works, and the " + joinPhrases(batches) +
			" your makings and store room allow, are all the work in hand:"
	default:
		verb := "are"
		if total == 1 {
			verb = "is"
		}
		sentence = "The " + joinPhrases(batches) + " your makings and store room allow " + verb + " all the work in hand:"
	}
	b.WriteString(sentence + " about " + humanizeWorkMinutes(w.AloneMinutes) + " on your own, or about " +
		humanizeWorkMinutes(w.WithHandMinutes) + " with a hand helping. After that there is no batch a hand could speed up.\n")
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
