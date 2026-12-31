package perception

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// forage.go — LLM-59, re-based on earned memory by LLM-79. The "## Your bushes
// to harvest" perception section: the produce/harvest-side mirror of restock.go's
// "## Restocking". Surfaces, to a grower-seller whose harvested stock of an item
// is running low, their own forage-to-sell bushes for that item so they can walk
// over and restock — the on-hand/cap, the ripe count across their bushes, and a
// move_to handle to the ripest one.
//
// OWNER-ONLY and DISTANCE-INDEPENDENT — the opposite gating from the wild-bush
// proximity cue (findGatherableCue, build.go): a passer-by only learns of a
// commons bush when adjacent, but a grower must stand aware of their OWN farm —
// wherever it sits — to decide to make the trip. Without this a grower whose
// farm is off their daily path (Prudence Ward: apothecary on the east side,
// berry plot in the NW corner) never gets cued to it and never harvests, so the
// whole forage-to-sell farm is dead content.
//
// SOURCED FROM EARNED MEMORY (LLM-79), not an omniscient world scan: the bushes
// come from the grower's durable known-places set (LLM-77 seeds an owner's owned
// gatherables into it at load), intersected with still-being-owned + still a
// forage source (the liveness re-check). For a present owner the two are the same
// set, but the cue is now a READ of remembered world-knowledge rather than the
// engine god-injecting the owner's farm — the no-omniscience posture the
// world-memory epic (LLM-76) applies across perception. A remembered gather
// source the actor no longer owns (sold the plot) or that's gone falls out.
//
// Gates on the same RestockReorderThresholdMet(on-hand, cap, RestockReorderPct)
// as the buy side (default 25% of cap), so "low" means the same thing for a
// grower as for a reseller. The grower's own LLM decides whether and how much to
// harvest, then walks there with move_to — the cue steers move_to ONLY (LLM-79);
// the at-bush proximity cue (findGatherableCue) advertises the gather tool once
// the grower arrives, so this distant cue never names a tool that isn't callable
// yet (LLM-66: advertise a tool only with its triggering cue; the LLM-59
// gather-from-afar reject loop). No new commit tool, the same LLM-decided posture
// as buy-side restock.

// ForageView is the content-gated forage cue. A nil view (or a view with both
// slices empty) means render omits the whole thing. It carries two independent
// sections:
//   - Items — "## Your bushes to harvest": the actor's OWN bushes for a low item,
//     owner-only and distance-independent (LLM-79).
//   - WildSources — "## Free sources you can gather from": the LLM-253 ranged cue
//     for a forager carrying sim.AttrForageRange — the nearest ripe UNOWNED source
//     for a low item the actor owns no bush for, at any distance. A distinct section
//     so it never claims to be "your bushes."
//
// Both live on one view (not two payload fields) so the whole cue defers together
// on a live sale (customerEngaged) and a single p.Forage != nil signal drives the
// duty-steer suppression (build.go) whether the errand is an owned harvest or a
// wild trek.
type ForageView struct {
	Items       []ForageItemView
	WildSources []WildForageItemView
	// Herd — "## Your cows" (LLM-797): a low item the milking animals give.
	Herd []HerdItemView
}

// ForageErrandKind names which side of the forage cue carries the ripe stock, and
// so whose property the at-post step-out reframe may call it (LLM-622). The two
// sides are different claims — Items are the grower's OWN owner-gated bushes,
// WildSources are unowned commons — and a single reframe line for both sent a
// miller to "your own bushes" directly above a section saying no one owns the well.
type ForageErrandKind uint8

const (
	// ForageErrandNone: nothing ripe anywhere the cue names, so there is no errand
	// to reframe the stabilizer for.
	ForageErrandNone ForageErrandKind = iota
	// ForageErrandOwnBushes: the grower's own bushes carry ripe stock.
	ForageErrandOwnBushes
	// ForageErrandFreeSources: only unowned commons sources do.
	ForageErrandFreeSources
	// ForageErrandHerd: only the cows do (LLM-797).
	ForageErrandHerd
)

// Errand reports whether the kind names an errand there is wording for. Written
// as a closed whitelist rather than `!= ForageErrandNone` so an out-of-range value
// fails CLOSED (code_review): the duty steer suppresses the to-work yank on this
// predicate while render only reframes for a kind it recognises, and a value that
// suppressed the yank without producing a reframe would leave the actor unpinned
// with nothing in the prompt accounting for it — the LLM-620 shape exactly. A kind
// added here without its render arm therefore does nothing at all, instead of
// half-acting. Kept beside the constants so the two stay in view of each other.
func (k ForageErrandKind) Errand() bool {
	switch k {
	case ForageErrandOwnBushes, ForageErrandFreeSources, ForageErrandHerd:
		return true
	}
	return false
}

// ActionableErrand reports which side of this cue has ripe stock to walk out to.
// Own bushes win when both do: the owned wording is true in that case, and it is
// the more specific claim.
//
// The cue renders on LOW STOCK, not ripeness, so it can say "walk out to your
// bushes to restock" and "none ripe yet" in one block — a want with no step to
// take, which counted as an errand and suppressed shift duty indefinitely
// (LLM-620).
//
// RipeUnits alone covers the LLM-617 AtRipeBush case: buildForage accumulates it
// BEFORE the at-pin skip, so a grower standing on his only ripe bush still reads as
// mid-errand — he cannot walk anywhere, but gather is right there.
func (v *ForageView) ActionableErrand() ForageErrandKind {
	if v == nil {
		return ForageErrandNone
	}
	for _, it := range v.Items {
		if it.RipeUnits > 0 {
			return ForageErrandOwnBushes
		}
	}
	for _, w := range v.WildSources {
		if w.RipeUnits > 0 {
			return ForageErrandFreeSources
		}
	}
	for _, h := range v.Herd {
		if len(h.Ready) > 0 {
			return ForageErrandHerd
		}
	}
	return ForageErrandNone
}

// Actionable reports whether there is ripe stock anywhere this cue names. The
// forage-side twin of RestockingView.Actionable, gating the same suppression.
// Delegates to ActionableErrand so ripeness keeps one definition.
func (v *ForageView) Actionable() bool {
	return v.ActionableErrand() != ForageErrandNone
}

// ForageItemView is one low `forage` item the grower could replenish by
// harvesting: its label, current on-hand vs the cap it tops up toward, how many
// of the grower's own bushes carry it, the total ripe units across them, and the
// move_to handle of the ripest bush the grower is not ALREADY standing at
// (surfaced as a structure_id, the same as satiation's free-source navigation).
//
// MoveHandle "" has two distinct causes, told apart by AtRipeBush:
//   - RipeUnits 0: the grower owns bushes for the item but none are ripe this tick.
//   - AtRipeBush true: bushes are ripe, but the grower already stands at every one
//     of them, so there is nowhere left to walk (LLM-617).
type ForageItemView struct {
	ItemLabel  string
	CurrentQty int
	Cap        int
	BushCount  int
	RipeUnits  int
	MoveHandle sim.VillageObjectID

	// SourceLabel is the display name of the grower's only source for this item
	// (LLM-1261), "" when he owns more than one. One source is named, several are
	// counted (ownSourcesClause). Naming it keeps the line true for a pit or a well
	// as well as a bush, the same source-agnostic posture as the wild cue
	// (LLM-254). Attributable() guarantees the name is non-empty.
	SourceLabel string

	// AtRipeBush reports that every ripe bush for this item was dropped from the
	// handle because the grower is already standing at it (LLM-617). Splits the
	// empty MoveHandle so render can say "you are standing at one" instead of the
	// "none ripe yet" line, which would be a flat lie with ripe stock in reach.
	AtRipeBush bool

	// kind is the final sort tie-break for two kinds sharing a display label.
	// Unexported — never rendered. Same posture as RestockItemView.kind.
	kind sim.ItemKind
}

// WildForageItemView is one low forage item a ranged forager (sim.AttrForageRange)
// can replenish from an UNOWNED wild source at any distance (LLM-253). Distinct
// from ForageItemView: the source is not the actor's own, so it carries the
// source's own name and a qualitative distance + direction — this cue crosses the
// whole map, unlike the distance-independent owned-bush cue. MoveHandle steers
// move_to ONLY; the at-bush proximity cue (findGatherableCue) advertises gather
// once the forager arrives, so this distant cue never names a tool that isn't
// callable yet (the LLM-59 gather-from-afar reject loop).
type WildForageItemView struct {
	ItemLabel   string
	SourceLabel string
	CurrentQty  int
	Cap         int
	RipeUnits   int
	Distance    string // qualitativeDistance phrase, e.g. "a long walk"
	Direction   string // 8-point compass bearing; empty when coincident
	MoveHandle  sim.VillageObjectID

	// kind is the sort tie-break for two kinds sharing a display label. Unexported
	// — never rendered. Same posture as ForageItemView.kind.
	kind sim.ItemKind
}

// buildForage builds the forage view for actorSnap, or nil when the actor holds
// no `forage` entry below the reorder threshold, remembers no still-owned forage
// bush for a low item (LLM-79 — sourced from the known-places set, not a world
// scan), restock is disabled (RestockReorderPct == 0), a customer is engaged at
// the stall (customerEngaged — see below), or it carries no RestockPolicy. Pure
// over the snapshot.
//
// customerEngaged defers the whole harvest cue while a sale is live at the stall
// — a buyer's pending offer awaiting her decision, a co-present customer in the
// huddle, or a quote she has standing out to a buyer (LLM-90). The harvest cue
// steers her to WALK OFF to her bushes; firing it mid-sale would invite the weak
// model to abandon a customer mid-transaction. Deferring keeps the at-post
// stabilizer in force (it isn't flipped to the step-out line, since that keys on
// p.Forage != nil), so she finishes the deal; the errand is level-triggered and
// the cue returns the moment the stall is clear.
func buildForage(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, customerEngaged bool) *ForageView {
	if snap == nil || actorSnap == nil || actorSnap.RestockPolicy == nil {
		return nil
	}
	if customerEngaged {
		return nil // don't pull a grower off a live sale to go harvest
	}
	pct := snap.RestockReorderPct
	if pct <= 0 {
		return nil // restock feature disabled
	}
	// A ranged forager (LLM-253) also gets wild UNOWNED sources for low items it
	// owns no bush for — computed inside the same low-item loop so it shares the
	// threshold gate and the customerEngaged deferral above.
	tagged := hasForageRange(actorSnap)
	var items []ForageItemView
	var wild []WildForageItemView
	var herd []HerdItemView
	for _, e := range actorSnap.RestockPolicy.ForageEntries() {
		cap := e.Cap()
		current := actorSnap.Owned().Count(e.Item)
		if !sim.RestockReorderThresholdMet(current, cap, pct, 0) { // forage stock is not a recipe input — cap fraction only
			continue
		}
		// An item the cows give is fetched from the herd (LLM-797), never from a
		// bush or a wild source — the same ground the forage wake names.
		if hv, ok := buildHerdItem(snap, actorSnap, e.Item); ok {
			herd = append(herd, hv)
			continue
		}
		// Scan the grower's REMEMBERED gather bushes for this item (LLM-79): the
		// known-places set, not an omniscient world scan. A bush qualifies when the
		// grower remembers gathering this item there (the "gather:<item>" affordance
		// LLM-77 seeds for an owner's owned gatherables) AND it is still live, still
		// the grower's own, and still a forage source — the liveness re-check that
		// drops a sold-off or removed plot and a wild bush the grower merely
		// gathered at (not their own to restock from). Deterministic move handle:
		// the ripest bush, ties broken by the lowest object id.
		affordance := "gather:" + string(e.Item)
		bushCount := 0
		ripeUnits := 0
		var moveHandle sim.VillageObjectID
		bestStock := -1
		atRipeBush := false
		sourceLabel := ""
		for ref, kp := range actorSnap.KnownPlaces {
			// Object-kind only: the VillageObjectID cast is sound only for an object
			// ref — a structure ref shares its id with its placement object, so an
			// unchecked cast could resolve a different object. gather:<item> is only
			// ever recorded for object places, so this also guards a future
			// cross-kind affordance vocabulary (code_review).
			if kp == nil || kp.Kind != sim.PlaceKindObject || !kp.HasAffordance(affordance) {
				continue
			}
			id := sim.VillageObjectID(ref)
			obj := snap.VillageObjects[id]
			if !obj.Attributable() || obj.OwnerActorID != actorID {
				continue
			}
			stock, ok := obj.ForageStock(e.Item)
			if !ok {
				continue
			}
			bushCount++
			ripeUnits += stock
			sourceLabel = obj.DisplayName
			if stock <= 0 {
				continue
			}
			// A bush the grower already stands at is NOT a walk destination: move_to
			// bounces it as a no-op, the tick ends on that terminal verb, and the
			// unchanged cue re-issues the same handle next tick — the LLM-617 wedge.
			// Skip it for the handle (the counts above still include it, since they
			// describe the plot, not the steer) and let a farther ripe sibling carry
			// the steer instead.
			//
			// sim.ActorAtObjectPin is the canonical known-place predicate (LLM-550) and
			// the one move_to's own no-op guard resolves through, so the cue and the
			// command share a definition of "at" and cannot drift. It must be this one
			// and not sim.ResolveGatherSource: that answers the INVERSE question — which
			// place is he at, nearest wins — so a nearer depleted bush shadows the one
			// asked about. An actor in the gap between those two questions is precisely
			// the LLM-617 wedge. It fails closed to false on an unresolvable pin, which
			// is also what move_to does there (the walk proceeds), so a dangling asset
			// can never strip a grower's only steer.
			if sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, actorSnap.Pos, id) {
				atRipeBush = true
				continue
			}
			if moveHandle == "" || stock > bestStock || (stock == bestStock && id < moveHandle) {
				bestStock = stock
				moveHandle = id
			}
		}
		if bushCount == 0 {
			// Owns no bush for this low item. A ranged forager (sim.AttrForageRange,
			// LLM-253) can still be pointed at the nearest ripe UNOWNED wild source
			// for it — the gap the owner-only cue here and the proximity-only at-bush
			// cue both leave open. Untagged: nothing to point at, as before.
			if tagged {
				if wv, ok := nearestWildForageSource(snap, actorSnap, e.Item, current, cap); ok {
					wild = append(wild, wv)
				}
			}
			continue
		}
		items = append(items, ForageItemView{
			ItemLabel:  itemDisplayLabel(snap, e.Item),
			CurrentQty: current,
			Cap:        cap,
			BushCount:  bushCount,
			RipeUnits:  ripeUnits,
			MoveHandle: moveHandle,
			// Named only when it is his one source; several are counted instead.
			SourceLabel: singleSourceLabel(bushCount, sourceLabel),
			// Only meaningful once no handle survived: with a farther ripe bush to
			// walk to, the steer is what the grower needs, not a note about where
			// they stand.
			AtRipeBush: moveHandle == "" && atRipeBush,
			kind:       e.Item,
		})
	}
	if len(items) == 0 && len(wild) == 0 && len(herd) == 0 {
		return nil
	}
	// Deterministic section order — by item label, then the underlying kind as a
	// tie-break for two kinds sharing a display label (ForageEntries order is
	// stable, but the sort makes the section robust to policy reordering too).
	sort.Slice(items, func(i, j int) bool {
		if items[i].ItemLabel != items[j].ItemLabel {
			return items[i].ItemLabel < items[j].ItemLabel
		}
		return items[i].kind < items[j].kind
	})
	sort.Slice(wild, func(i, j int) bool {
		if wild[i].ItemLabel != wild[j].ItemLabel {
			return wild[i].ItemLabel < wild[j].ItemLabel
		}
		return wild[i].kind < wild[j].kind
	})
	sort.Slice(herd, func(i, j int) bool { return herd[i].ItemLabel < herd[j].ItemLabel })
	return &ForageView{Items: items, WildSources: wild, Herd: herd}
}

// singleSourceLabel is the name to give a grower's sources for one item: the
// source's own name when he owns exactly one, "" otherwise (render counts them).
func singleSourceLabel(count int, name string) string {
	if count == 1 {
		return name
	}
	return ""
}

// itemHasActionableForagePath reports whether the forage cue would name a RIPE
// source for kind — an owned, remembered bush with stock, or (for a ranged
// forager) an unowned wild source with stock. The harvest-side twin of
// itemHasActionableBuyPath: it answers "is there a gather the actor can take a
// step toward", by building the same view the cue renders from, so a steer that
// says "see to that first" on its strength always has the forage section's
// where/how beneath it (LLM-635). A bare `forage` policy entry is NOT enough —
// it only permits gathering; with no remembered/reachable source the cue is
// silent and so is this. Deliberately ignores the customer-engaged deferral:
// this is a path question ("can he"), not a this-tick render question, the same
// posture as the buy twin.
func itemHasActionableForagePath(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, kind sim.ItemKind) bool {
	v := buildForage(snap, actorID, actorSnap, false)
	if v == nil {
		return false
	}
	for _, it := range v.Items {
		if it.kind == kind && it.RipeUnits > 0 {
			return true
		}
	}
	for _, w := range v.WildSources {
		if w.kind == kind && w.RipeUnits > 0 {
			return true
		}
	}
	for _, h := range v.Herd {
		if h.kind == kind && len(h.Ready) > 0 {
			return true
		}
	}
	return false
}

// hasForageRange reports whether the actor carries the sim.AttrForageRange
// capability marker (LLM-253), read from the snapshot's sorted AttributeSlugs
// projection — the same presence-only read as sim.SubjectIsWorker (LLM-26).
func hasForageRange(actorSnap *sim.ActorSnapshot) bool {
	if actorSnap == nil {
		return false
	}
	for _, slug := range actorSnap.AttributeSlugs {
		if slug == sim.AttrForageRange {
			return true
		}
	}
	return false
}

// nearestWildForageSource finds the nearest ripe UNOWNED forage-to-sell source for
// item across the whole map (the LLM-253 ranged cue) and renders it as a
// WildForageItemView, or ok=false when no unowned source for the item has stock
// this tick. "Unowned" means OwnerActorID == "" (a commons bush); an owned bush is
// the province of the owned-bush cue and is never surfaced here. Selection uses
// integer squared tile distance — no Sqrt and no float equality in the tie-break;
// the rendered phrase takes Sqrt once. Ordering is identical to the Euclidean
// qualitativeDistance calibration buildSeekWorkPlaces uses. Ties break by ripest
// then lowest id for determinism over unordered map iteration. Requires stock > 0
// so the cue never sends a forager on a long trek to an empty bush — the source
// reappears in a later tick once it regrows. snap/actorSnap non-nil is guaranteed
// by the sole caller (buildForage); guarded anyway for a nil-safe helper.
func nearestWildForageSource(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, item sim.ItemKind, current, capacity int) (WildForageItemView, bool) {
	if snap == nil || actorSnap == nil {
		return WildForageItemView{}, false
	}
	ax, ay := actorSnap.Pos.X, actorSnap.Pos.Y
	// sim.NearestWildForageSource is the selection the ranged forage WARRANT also
	// reads, so a wake always names the source this cue renders.
	best, bestStock, bestDist2, ok := sim.NearestWildForageSource(snap.VillageObjects, actorSnap.Pos, item)
	if !ok {
		return WildForageItemView{}, false
	}
	objTile := best.Pos.Tile()
	return WildForageItemView{
		ItemLabel:   itemDisplayLabel(snap, item),
		SourceLabel: best.DisplayName,
		CurrentQty:  current,
		Cap:         capacity,
		RipeUnits:   bestStock,
		Distance:    qualitativeDistance(math.Sqrt(float64(bestDist2))),
		Direction:   cardinalDirection(float64(ax), float64(ay), float64(objTile.X), float64(objTile.Y)),
		MoveHandle:  best.ID,
		kind:        item,
	}, true
}

// renderForage writes the "## Your own sources to restock from" section. Mirrors
// renderRestocking's shape: a one-line header, then one line per low item with
// the on-hand/cap, the source count (or its name) + ready count, and the move_to
// handle to the fullest source.
//
// Source-agnostic copy (LLM-1261): until the Bloomery's bog ore pit this cue only
// ever named a grower's berry bushes, and it told an ironmaster to "walk out to
// your bushes" for ore "ripe to pick". The wording now fits a bush, a pit or a
// well alike — the same move the wild cue made for the Well (LLM-254). It still
// never says "gather": that is the tool's name, and the LLM-59/79 posture keeps
// it out of this distant cue (the at-source cue advertises it on arrival).
func renderForage(b *strings.Builder, v *ForageView) {
	if v == nil || (len(v.Items) == 0 && len(v.WildSources) == 0 && len(v.Herd) == 0) {
		return
	}
	if len(v.Items) > 0 {
		b.WriteString("## " + ownForageSection + "\n")
		// LLM-643: the "walk out" instruction renders only when at least one listed
		// item has a ready source to WALK to. With nothing ready anywhere the old
		// unconditional header ordered a walk the item lines below immediately
		// contradicted ("none ready yet"), and the walk instruction fed the
		// farm↔house lap the anchors line invited (this is a want, not an errand —
		// LLM-620). With ready stock only underfoot (AtRipeBush), a walk order is
		// the LLM-617 no-op-move bait — the neutral header lets the item line ("you
		// are standing at it") and the at-source cue carry it. Per item,
		// MoveHandle/AtRipeBush ⟺ ripeUnits > 0: buildForage gives every ready
		// source one of the two, with no asset precondition (ActorAtObjectPin fails
		// closed to false, leaving the handle).
		hasMoveTarget, ripeUnderfoot := false, false
		for _, it := range v.Items {
			hasMoveTarget = hasMoveTarget || it.MoveHandle != ""
			ripeUnderfoot = ripeUnderfoot || it.AtRipeBush
		}
		switch {
		case hasMoveTarget:
			b.WriteString("Your stock of these is running low. They come from your own land — walk out to restock. You choose how much to take.\n")
		case ripeUnderfoot:
			b.WriteString("Your stock of these is running low. They come from your own land. You choose how much to take.\n")
		default:
			b.WriteString("Your stock of these is running low. They come from your own land, but none is ready to take just now.\n")
		}
		for _, it := range v.Items {
			headroom := it.Cap - it.CurrentQty
			if headroom < 0 {
				headroom = 0
			}
			fmt.Fprintf(b, "- %s: %d on hand of %d cap (room for %d more). %s",
				sanitizeInline(it.ItemLabel), it.CurrentQty, it.Cap, headroom, ownSourcesClause(it))
			// "it" for one source, "them" for several.
			pronoun, comesBack, where := "them", "they come back", "among them"
			if it.BushCount == 1 {
				pronoun, comesBack, where = "it", "it comes back", "at it"
			}
			switch {
			case it.MoveHandle != "":
				// Steer move_to ONLY — no `gather` mention (LLM-79 / LLM-59 fix). The
				// at-source proximity cue (findGatherableCue) advertises and steers
				// gather once the grower arrives; naming it here, where gather isn't
				// callable yet, drove the weak model to fixate on gather and skip the
				// walk (the LLM-59 reject-retry loop).
				fmt.Fprintf(b, ", %d ready to take now. Use move_to with destination \"%s\" to walk out to %s.\n",
					it.RipeUnits, it.MoveHandle, pronoun)
			case it.AtRipeBush:
				// Ready stock, but the grower stands at every ready source — there is no
				// walk left to steer (LLM-617). State where they are and name NO tool:
				// same LLM-59/79 posture as the branch above, and the at-source cue owns
				// the gather verb. Emitting the move_to handle here is precisely the
				// wedge; emitting "none ready yet" would contradict the count.
				fmt.Fprintf(b, ", %d ready to take now — and you are standing %s.\n", it.RipeUnits, where)
			default:
				fmt.Fprintf(b, ", none ready yet — %s in time, so check back later.\n", comesBack)
			}
		}
	}
	renderWildForage(b, v.WildSources)
	renderHerd(b, v.Herd)
}

// ownForageSection is the owned forage cue's header, without the "## ". The
// restock wake line points at it by name (restockWarrantSection), so one constant
// keeps the pointer and the header from drifting apart.
const ownForageSection = "Your own sources to restock from"

// ownSourcesClause names what the grower owns for one item: the source itself
// when there is one ("You own one source of it (Bog Ore Pit)"), a count when
// there are several ("You own 3 sources of it"). The name is parenthesised rather
// than "You own the <name>": live sources are often named for their crop ("Wheat",
// "Carrots"), and "the Wheat" reads wrong. Sanitized: object names are editor text.
func ownSourcesClause(it ForageItemView) string {
	if it.SourceLabel != "" {
		return "You own one source of it (" + sanitizeInline(it.SourceLabel) + ")"
	}
	if it.BushCount == 1 {
		return "You own one source of it"
	}
	return fmt.Sprintf("You own %d sources of it", it.BushCount)
}

// renderWildForage writes the "## Free sources you can gather from" section — the
// LLM-253 ranged cue. Source-agnostic copy (LLM-254): the source's own name carries
// the noun ("The Well is…", "The Sage Bush is…"), so the section reads right for a
// stone well as well as a countryside bush — no "grows wild / ripe to pick" flavor.
// A distinct header from "## Your own sources to restock from" so it never claims the actor
// owns these; move_to ONLY, no `gather` mention (same LLM-59/79 posture as the owned
// cue — gather isn't callable until the forager arrives).
func renderWildForage(b *strings.Builder, sources []WildForageItemView) {
	if len(sources) == 0 {
		return
	}
	b.WriteString("## Free sources you can gather from\n")
	b.WriteString("You know of these unowned sources out in the town and countryside. No one owns them, so you may take freely — walk out to gather when your own stock runs low. You choose how much to take.\n")
	for _, it := range sources {
		headroom := it.Cap - it.CurrentQty
		if headroom < 0 {
			headroom = 0
		}
		// Direction is empty only if the source shares the actor's tile — not a real
		// case for a ranged cue, but fall back to the bare distance phrase then.
		where := it.Distance
		if it.Direction != "" {
			where = it.Distance + " to the " + it.Direction
		}
		fmt.Fprintf(b, "- %s: %d on hand of %d cap (room for %d more). The %s is %s, %d ready to gather now. Use move_to with destination \"%s\" to walk out to it.\n",
			sanitizeInline(it.ItemLabel), it.CurrentQty, it.Cap, headroom,
			sanitizeInline(it.SourceLabel), where, it.RipeUnits, it.MoveHandle)
	}
}
