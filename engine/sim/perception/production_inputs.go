package perception

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// production_inputs.go — LLM-82. The "## Keeping up production" section: the
// producer-side mirror of "## Restocking". Where Restocking tells a reseller
// WHERE to buy a low bought-in good, this tells a PRODUCER that a good it buys
// is also an INPUT it consumes to make something, how much runway it has left
// (current input stock expressed as units of the output it can still produce),
// and that it is running low — the WHY behind the trip.
//
// The split is deliberate (the LLM-64 contradiction guard): this section never
// names a supplier, a structure_id, or pay_with_item — it motivates, and the
// adjacent "## Restocking" section (which fires on the SAME reorder threshold for
// a buy-input) carries the where/how. Two cues both issuing a buy instruction is
// exactly the contradiction trap; keeping this one to "you make X with Y, here's
// your runway, you're low" keeps them complementary.
//
// Gating mirrors Restocking exactly: an input surfaces only when it is a `buy`
// entry on the actor's restock policy AND below the shared reorder threshold
// (sim.RestockReorderThresholdMet, the same gate the warrant and Restocking use).
// Self-produced inputs (a produce/forage entry, e.g. John's own water) carry no
// buy cap and never surface — the actor makes them itself. So this section only
// ever appears alongside a Restocking line for the same item, annotating it with
// the production dependency and runway.

// ProductionInputsView is the content-gated "## Keeping up production" section.
// A nil view (or empty Items+Boosts) means render omits the section.
type ProductionInputsView struct {
	Items  []ProductionInputView
	Boosts []ProductionBoostView // optional-booster lines (LLM-248)
	Speeds []ProductionSpeedView // speed-booster lines (LLM-511)
}

// ProductionSpeedView is one low OPTIONAL speed booster (LLM-511): an item the
// actor buys, that a recipe the actor produces consumes at START to make the
// batch quicker (rate-side sibling of ProductionBoostView), currently below its
// reorder threshold. Like a boost booster there is no runway — production
// continues without it — so the line motivates the buy with the forgone speed.
type ProductionSpeedView struct {
	SpeedLabel string       // display label of the speed booster ("bar iron")
	SpeedKind  sim.ItemKind // sort-key parity with the label

	OutputLabel string       // display label of the good it speeds ("shovels")
	OutputKind  sim.ItemKind // tie-break sort key

	CurrentQty int // on-hand quantity of the speed booster
}

// ProductionBoostView is one low OPTIONAL booster (LLM-248): an item the actor
// buys, that a recipe the actor produces consumes electively for bonus yield,
// currently below its reorder threshold. Unlike a required input there is no
// runway — production continues without it — so the line motivates the buy with
// the forgone bonus instead ("each batch made with it yields N extra").
type ProductionBoostView struct {
	BoostLabel string       // display label of the booster ("sage")
	BoostKind  sim.ItemKind // sort-key parity with the label
	CurrentQty int          // on-hand quantity of the booster

	OutputLabel string       // display label of the good it boosts ("milk")
	OutputKind  sim.ItemKind // tie-break sort key

	BonusQty int // extra output units per boosted execution
}

// ProductionInputView is one low production input: an item the actor buys, that
// is also consumed by a recipe the actor produces, and is currently below its
// reorder threshold. One view per (produced good, input) pair — an input feeding
// two of the actor's recipes surfaces once per recipe, since the runway is
// per-good.
type ProductionInputView struct {
	InputLabel string       // display label of the consumed input ("skillet")
	InputKind  sim.ItemKind // unexported sort key parity with the label
	CurrentQty int          // on-hand quantity of the input

	OutputLabel string       // display label of the good it helps make ("stew")
	OutputKind  sim.ItemKind // tie-break sort key

	// RunwayUnits is how many more of the output good the current input stock can
	// back: currentQty * outputQty / inputQtyPerBatch. For a bulk input consumed
	// in step with the output (carrots: 30 per 30-stew batch) it is the effective
	// per-unit rate. A soft signal, not a guarantee — production is batch-atomic,
	// so a sub-batch input stock can't actually mint a partial batch; the number
	// conveys relative urgency.
	//
	// For a durable TOOL input (LLM-330, Tool true) the math is wear-based
	// instead: sim.ToolRunwayUses (spares at full durability plus the wear left
	// on the in-use unit) × outputQty per execution — the recipe's input qty is
	// an on-hand requirement, not a per-batch draw, so it doesn't divide.
	RunwayUnits int

	// Tool marks a durable-tool input (catalog DurabilityUses > 0, LLM-330):
	// the line phrases wear ("wearing down"), not stock burn, and RunwayUnits
	// carries the wear-based runway above.
	Tool bool
}

// buildProductionInputs builds the producer-input view for actorSnap, or nil when
// the actor produces nothing with a bought, below-threshold input, restock is
// disabled (RestockReorderPct == 0), or the recipe catalog/policy is absent. Pure
// over the snapshot.
//
// Every line is additionally gated on an ACTIONABLE buy path for the input
// (itemHasActionableBuyPath — the same LLM-216 item gate buildRestocking
// applies), so this section renders only alongside a "## Restocking" line for
// the same item, as the LLM-64 split intends. Without the gate, an
// unobtainable input (no vendor anywhere — the live Hannah Boggs water case)
// would get a motivate-line with no act-half, and the model improvises on the
// dead end (LLM-260).
func buildProductionInputs(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) *ProductionInputsView {
	if snap == nil || actorSnap == nil || actorSnap.RestockPolicy == nil || snap.Recipes == nil {
		return nil
	}
	pct := snap.RestockReorderPct
	if pct <= 0 {
		return nil // producer/feature disabled
	}
	// LLM-298: this section is pure buy-motivation — keep an input stocked so you can
	// keep making your product. A conserving keeper (coin-poor + overstocked) is told to
	// hold off buying and sell down first, and the "## Restocking" cue for the same input
	// already carries that steer; a "you're running low on X" motivate-line here would
	// dangle a second want with no legal outlet — the live sage→stew case, where it fed
	// futile `produce Stew` retries. Suppress the whole section while conserving.
	if merchantConserve(snap, actorID, actorSnap).Active {
		return nil
	}
	// LLM-446: suppress only on a FULL production block (degraded at pct 0) — then
	// an input buy has no outlet until the shop is mended and the "## Your business"
	// cue carries that. At a positive pct a degraded keeper still produces (slowed),
	// so keeping inputs stocked stays a live, actionable want.
	if ownerBusinessProduceBlocked(snap, actorID) {
		return nil
	}
	// The items the actor restocks by buying, and their caps — the gate for which
	// inputs are a buy-restock concern (a self-produced input has no buy entry,
	// derived or otherwise, and is excluded). Mirrors the set "## Restocking"
	// works from: the EFFECTIVE demand (LLM-260), so an unsourced recipe input
	// gets its runway line without a hand-authored buy entry.
	buyCaps := map[sim.ItemKind]int{}
	for _, e := range sim.EffectiveBuyEntries(snap.Recipes, actorSnap.RestockPolicy) {
		buyCaps[e.Item] = e.Cap()
	}
	if len(buyCaps) == 0 {
		return nil
	}
	// Batch floors for required inputs (LLM-279) — the same floor the warrant and
	// "## Restocking" use, so this runway line surfaces on the identical trigger.
	// Elective boosters below keep the plain cap fraction (floor 0): a missing
	// booster never stalls production.
	floors := sim.ReorderFloors(snap.Recipes, actorSnap.RestockPolicy)
	var items []ProductionInputView
	var boosts []ProductionBoostView
	var speeds []ProductionSpeedView
	workload := snap.SpeedInputWorkload(actorID, actorSnap)
	for _, pe := range actorSnap.RestockPolicy.ProduceEntries() {
		recipe := snap.Recipes[pe.Item]
		if recipe == nil || recipe.OutputQty <= 0 {
			continue
		}
		// LLM-1379, live pricing only: a glutted good — unsold in the village this
		// past while, at a price under what its makings cost him (marketGlut) —
		// gets no "running low" line for its makings. Those lines motivate keeping
		// the bench supplied to make MORE of it, which is the wrong pull for a
		// good that sits unsold and would sell at a loss. The "## Your trade" scene
		// and the wares cue state the loss instead. "## Restocking" still lists
		// the input: it may feed other goods, and the buy stays his to make.
		if _, _, glut := marketGlut(snap, actorID, pe.Item); glut {
			continue
		}
		// Optional boosters (LLM-248): same buy-entry + below-threshold gate as
		// required inputs, but the line motivates with the forgone bonus rather
		// than a runway (production continues without a booster).
		for _, bi := range recipe.BoostInputs {
			if bi.Qty <= 0 || bi.BonusQty <= 0 {
				continue
			}
			cap, isBuy := buyCaps[bi.Item]
			if !isBuy {
				continue
			}
			current := actorSnap.Owned().Count(bi.Item)
			if current < 0 {
				current = 0
			}
			if !sim.RestockReorderThresholdMet(current, cap, pct, 0) {
				continue // elective booster — cap fraction only, no batch floor
			}
			if !itemHasActionableBuyPath(snap, actorID, actorSnap, bi.Item) {
				continue // no vendor — Restocking omits it (LLM-216), so the booster motivation stays silent too
			}
			boosts = append(boosts, ProductionBoostView{
				BoostLabel:  itemDisplayLabel(snap, bi.Item),
				BoostKind:   bi.Item,
				CurrentQty:  current,
				OutputLabel: itemDisplayLabel(snap, pe.Item),
				OutputKind:  pe.Item,
				BonusQty:    bi.BonusQty,
			})
		}
		// Speed boosters (LLM-511): identical elective gate to the boost boosters
		// above — a low, buyable speed input motivates a buy with the forgone speed,
		// no runway (production continues at base rate without it).
		for _, si := range recipe.SpeedInputs {
			if si.Qty <= 0 || si.RatePct <= 100 {
				continue
			}
			if !workload.Wants(pe.Item) {
				continue // time enough without it, and the batch would not take it (LLM-1673)
			}
			cap, isBuy := buyCaps[si.Item]
			if !isBuy {
				continue
			}
			current := actorSnap.Owned().Count(si.Item)
			if current < 0 {
				current = 0
			}
			if !sim.RestockReorderThresholdMet(current, cap, pct, 0) {
				continue // elective — cap fraction only, no batch floor
			}
			if !itemHasActionableBuyPath(snap, actorID, actorSnap, si.Item) {
				continue // no vendor — Restocking omits it (LLM-216), so the speed motivation stays silent too
			}
			speeds = append(speeds, ProductionSpeedView{
				SpeedLabel:  itemDisplayLabel(snap, si.Item),
				SpeedKind:   si.Item,
				OutputLabel: itemDisplayLabel(snap, pe.Item),
				OutputKind:  pe.Item,
				CurrentQty:  current,
			})
		}
		for _, in := range recipe.Inputs {
			if in.Qty <= 0 {
				continue
			}
			cap, isBuy := buyCaps[in.Item]
			if !isBuy {
				continue // self-produced/foraged input — not a buy-restock concern
			}
			current := actorSnap.Owned().Count(in.Item)
			if current < 0 {
				current = 0 // a corrupt negative on-hand reads as "out", not a negative runway
			}
			coming := 0
			if sim.AlwaysBrought(in.Item) {
				coming = sim.LoadsOfSnapshot(snap).OnOrder(actorID, in.Item)
			}
			if !sim.RestockDue(actorSnap.RestockPolicy, sim.RestockEntry{Item: in.Item, Max: cap}, actorSnap.Owned().Count, actorSnap.ProductionItem, coming, pct, floors[in.Item]) {
				continue // not low yet — the same batch-floored gate Restocking uses
			}
			if !itemHasActionableBuyPath(snap, actorID, actorSnap, in.Item) {
				continue // no vendor — Restocking omits it (LLM-216), so the runway line stays silent too (LLM-260)
			}
			// int64 multiply + clamp guards a corrupt/imported catalog with huge
			// quantities from overflowing int before the divide — the same posture
			// RestockReorderThresholdMet and buyerLastPaidAffordableQty take.
			// A durable tool (LLM-330) runs on wear, not per-batch draw: uses
			// left across the on-hand stock, over the recipe's per-execution
			// draw (in.Qty uses per execution), × outputQty. The uses figure is
			// clamped BEFORE the multiply so huge onHand × durability values
			// can't overflow int64 mid-expression.
			var runway int64
			tool := false
			if durability := sim.DurableToolUses(snap.ItemKinds, in.Item); durability > 0 {
				tool = true
				uses := sim.ToolRunwayUses(actorSnap.Goods, in.Item, current, durability)
				if uses > int64(math.MaxInt32) {
					uses = int64(math.MaxInt32)
				}
				runway = uses * int64(recipe.OutputQty) / int64(in.Qty)
			} else {
				runway = int64(current) * int64(recipe.OutputQty) / int64(in.Qty)
			}
			if runway > int64(math.MaxInt32) {
				runway = int64(math.MaxInt32)
			}
			items = append(items, ProductionInputView{
				InputLabel:  itemDisplayLabel(snap, in.Item),
				InputKind:   in.Item,
				CurrentQty:  current,
				OutputLabel: itemDisplayLabel(snap, pe.Item),
				OutputKind:  pe.Item,
				RunwayUnits: int(runway),
				Tool:        tool,
			})
		}
	}
	if len(items) == 0 && len(boosts) == 0 && len(speeds) == 0 {
		return nil
	}
	// Deterministic order: by output good, then input, then the underlying kinds as
	// tie-breaks so two labels colliding still order stably across snapshots.
	sort.Slice(items, func(i, j int) bool {
		if items[i].OutputLabel != items[j].OutputLabel {
			return items[i].OutputLabel < items[j].OutputLabel
		}
		if items[i].OutputKind != items[j].OutputKind {
			return items[i].OutputKind < items[j].OutputKind
		}
		if items[i].InputLabel != items[j].InputLabel {
			return items[i].InputLabel < items[j].InputLabel
		}
		return items[i].InputKind < items[j].InputKind
	})
	sort.Slice(boosts, func(i, j int) bool {
		if boosts[i].OutputLabel != boosts[j].OutputLabel {
			return boosts[i].OutputLabel < boosts[j].OutputLabel
		}
		if boosts[i].OutputKind != boosts[j].OutputKind {
			return boosts[i].OutputKind < boosts[j].OutputKind
		}
		if boosts[i].BoostLabel != boosts[j].BoostLabel {
			return boosts[i].BoostLabel < boosts[j].BoostLabel
		}
		return boosts[i].BoostKind < boosts[j].BoostKind
	})
	sort.Slice(speeds, func(i, j int) bool {
		if speeds[i].OutputLabel != speeds[j].OutputLabel {
			return speeds[i].OutputLabel < speeds[j].OutputLabel
		}
		if speeds[i].OutputKind != speeds[j].OutputKind {
			return speeds[i].OutputKind < speeds[j].OutputKind
		}
		if speeds[i].SpeedLabel != speeds[j].SpeedLabel {
			return speeds[i].SpeedLabel < speeds[j].SpeedLabel
		}
		return speeds[i].SpeedKind < speeds[j].SpeedKind
	})
	return &ProductionInputsView{Items: items, Boosts: boosts, Speeds: speeds}
}

// renderProductionInputs writes the "## Keeping up production" section. Content-
// gated: a nil/empty view writes nothing. Each line states the production
// dependency, the on-hand input count (count-led like "## Restocking", so no
// item-noun pluralization), the runway in output units, and the running-low flag.
// It deliberately carries no supplier, structure_id, or pay_with_item — the
// adjacent "## Restocking" section carries the buy (LLM-64 split).
func renderProductionInputs(b *strings.Builder, v *ProductionInputsView) {
	if v == nil || (len(v.Items) == 0 && len(v.Boosts) == 0 && len(v.Speeds) == 0) {
		return
	}
	b.WriteString("## Keeping up production\n")
	for _, it := range v.Items {
		// A durable tool (LLM-330) wears; it isn't burned per batch. Same
		// count-led shape, wear-phrased, so the model reads "replace soon",
		// not "consumed with the pot".
		if it.Tool {
			fmt.Fprintf(b, "- The %s you make %s with is wearing down — %d on hand, good for about %d more before you need another.\n",
				sanitizeInline(it.InputLabel), sanitizeInline(it.OutputLabel), it.CurrentQty, it.RunwayUnits)
			continue
		}
		fmt.Fprintf(b, "- You use %s to make %s — %d on hand, enough for about %d more, and you're running low.\n",
			sanitizeInline(it.InputLabel), sanitizeInline(it.OutputLabel), it.CurrentQty, it.RunwayUnits)
	}
	// Elective lines (boosters and speed boosters) sit under their own lead-in and
	// never borrow the required-input "running low" tail (LLM-1006). Sharing the
	// list and the tail with the lines above read as a requirement: the live smith,
	// shown "A measure of bar iron makes each batch of Shovel quick work — 0 on
	// hand, and you're running low" beside the horseshoe/whetstone input lines,
	// reasoned "no iron — can't make shovels" and stopped forging a recipe that
	// needs only water. Each line now says outright that a batch goes ahead
	// without the item.
	if len(v.Boosts) > 0 || len(v.Speeds) > 0 {
		b.WriteString(electiveLeadIn + "\n")
	}
	// Booster lines (LLM-248): elective, so no runway — the motivation is the
	// forgone bonus. Same no-supplier / no-tool-name discipline (LLM-64 split);
	// the adjacent "## Restocking" line carries the where/how.
	for _, bo := range v.Boosts {
		fmt.Fprintf(b, "- A measure of %s in each batch of %s adds %d extra to the yield. You have %d on hand; %s\n",
			sanitizeInline(bo.BoostLabel), sanitizeInline(bo.OutputLabel), bo.BonusQty, bo.CurrentQty, boostWithoutClause)
	}
	// Speed booster lines (LLM-511): like the boost lines, elective and runway-free
	// — the motivation is the forgone quickness, not a stall. Same no-supplier /
	// no-mechanics discipline (LLM-64 split); the adjacent "## Restocking" line
	// carries the where/how. The exact rate stays out of the scene (scenes, not
	// stats): "quick work" carries the felt speed, the tool result carries the
	// precise "ready in about N".
	for _, sp := range v.Speeds {
		// Parallels the boost line above: state what the input DOES (makes the batch
		// quick), then the on-hand count — never "with X in hand" beside "0 on hand",
		// which reads as a contradiction (code_review).
		fmt.Fprintf(b, "- A measure of %s makes each batch of %s quick work — shaped from what you have rather than made from scratch. You have %d on hand; %s\n",
			sanitizeInline(sp.SpeedLabel), sanitizeInline(sp.OutputLabel), sp.CurrentQty, speedWithoutClause)
	}
	b.WriteString("\n")
}

// The elective-line vocabulary (LLM-1006). Constants so the cross-scenario
// invariant in speed_golden_test.go checks the exact phrases render
// emits rather than a copy that could drift.
const (
	// electiveLeadIn separates the elective lines from the required-input lines
	// above them, so the two kinds never share one list rhythm.
	electiveLeadIn = "Worth having, though a batch goes ahead without them:"
	// boostWithoutClause / speedWithoutClause close each elective line: what the
	// batch looks like without the item (smaller / slower), never a stall.
	boostWithoutClause = "without it a batch still goes ahead, only smaller."
	speedWithoutClause = "without it a batch still goes ahead, only slower."
)
