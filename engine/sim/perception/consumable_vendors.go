package perception

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// consumable_vendors.go — the shared "who sells a consumable that eases need N"
// finder behind two perception surfaces: the recovery-options remedy arm
// (tiredness, ZBBS-HOME-299) and the satiation seller cues (hunger/thirst,
// ZBBS-HOME-304). Both surfaces frame the result differently, but the scan is
// identical, so it lives here rather than being duplicated.

// vendorOffer is one (vendor, item) sale opportunity surfaced by the shared
// structural-vendorship scan (eachVendorOffer) — the neutral tuple every
// consuming finder maps into its own bullet shape. Structure is the resolved
// (non-nil) workplace; StructureID is its key (what a buyer's move_to needs).
type vendorOffer struct {
	VendorID    sim.ActorID
	Structure   *sim.Structure
	StructureID sim.StructureID
	Kind        sim.ItemKind
	// Spare is how many the vendor can sell now: held less what other buyers are owed
	// and what he keeps for his own use (sim.SpareQty, LLM-1424). MakesToOrder says
	// whether he can take an order for more. The scan yields a held good even when
	// both say no; each reader decides what it needs.
	Spare        int
	MakesToOrder bool
}

// canSupply reports whether a buyer who can wait gets the good here: from the shelf, or
// made to order. A shop whose every shovel is owed is still the place to go for one
// (the LLM-619 defect was a maker who dropped off the list). Someone who means to eat
// or wear the good now must read Spare instead.
func (o vendorOffer) canSupply() bool {
	return o.Spare > 0 || o.MakesToOrder
}

// eachVendorOffer is the shared structural-vendorship scan behind every "who
// sells X" perception surface: the need-keyed consumable finder
// (findVendorConsumables) and the item-keyed restock supplier finder
// (findItemVendors, restock.go). It calls fn once for every (vendor, item) where
// a non-PC actor OTHER than buyerID, stationed at a resolvable WorkStructureID,
// holds qty>0 of the item. Each caller applies its own match predicate + mapping
// inside fn. Iteration order is snap.Actors / Inventory map order — callers that
// need stable output sort their own result (this scan promises no order).
//
// Vendorship is inferred STRUCTURALLY — v2 has no standing "vendor" capability
// (v1's serve-tool attribute is gone; sales run through the buyer's
// pay_with_item against a co-present seller). The cue names the WORKPLACE, not
// the vendor's current location, and carries NO transient break/sleep/shift gate
// — availability is resolved on arrival by the transaction layer (pay_with_item
// co-presence + AcceptPay's seller-break gate).
//
// A maker who holds none of his good is not yielded: eachMakerOffer finds him, for the
// cues that can send a buyer to order.
func eachVendorOffer(snap *sim.Snapshot, buyerID sim.ActorID, fn func(vendorOffer)) {
	eachVendor(snap, buyerID, func(vendorID sim.ActorID, vendor *sim.ActorSnapshot, st *sim.Structure, sellsTo func(sim.ItemKind) bool) {
		vendor = vendor.WithShelf() // the shop has it, also while he is out
		spokenFor := sim.SpokenFor(snap.ItemKinds, snap.Recipes, sim.SnapshotBarterHolder(snap, vendorID, vendor))
		for kind, qty := range vendor.Goods.Kinds() {
			if qty <= 0 || !sellsTo(kind) {
				continue
			}
			fn(vendorOffer{
				VendorID:    vendorID,
				Structure:   st,
				StructureID: vendor.WorkStructureID,
				Kind:        kind,

				Spare:        sim.SpareQty(vendor.Goods, spokenFor, kind),
				MakesToOrder: sim.CommissionableKind(snap.Recipes, snap.ItemKinds, vendor.RestockPolicy, kind),
			})
		}
	})
}

// eachMakerOffer calls fn for every keeper who makes kind to order and holds none of it
// (LLM-1430) — the makers eachVendorOffer cannot see, because it walks what a keeper
// holds. The two scans never yield the same (vendor, item). Same vendors otherwise, and
// no order either.
func eachMakerOffer(snap *sim.Snapshot, buyerID sim.ActorID, kind sim.ItemKind, fn func(vendorOffer)) {
	eachVendor(snap, buyerID, func(vendorID sim.ActorID, vendor *sim.ActorSnapshot, st *sim.Structure, sellsTo func(sim.ItemKind) bool) {
		if vendor.Owned().Count(kind) > 0 || !sellsTo(kind) ||
			!sim.CommissionableKind(snap.Recipes, snap.ItemKinds, vendor.RestockPolicy, kind) {
			return
		}
		fn(vendorOffer{VendorID: vendorID, Structure: st, StructureID: vendor.WorkStructureID, Kind: kind, MakesToOrder: true})
	})
}

// eachVendor calls fn for every keeper a buyer could trade with: a non-PC actor other than
// the buyer, stationed at a workplace that resolves. sellsTo reports whether he may sell a
// good to this buyer (the wholesale rule below).
func eachVendor(snap *sim.Snapshot, buyerID sim.ActorID, fn func(vendorID sim.ActorID, vendor *sim.ActorSnapshot, st *sim.Structure, sellsTo func(sim.ItemKind) bool)) {
	if snap == nil {
		return
	}
	// Wholesale tier (LLM-223, generalized to the wholesaler tag in LLM-252):
	// wholesaler-tagged sellers (farms, mill) sell only to the village
	// distributor. For every other buyer, drop wholesale offers from this scan so
	// perception never points a gated buyer at a wholesale source — the restock
	// buy directory AND the satiation/consumption cues both ride this shared scan,
	// so a hungry or restocking buyer is routed to the distributor (or nowhere)
	// rather than lured to a source the PayWithItem backstop then rejects. The
	// distributor himself still perceives the wholesale sources as suppliers, and a
	// transformer perceives them for its own production inputs only (LLM-477).
	// Resolved once for the scan; an empty buyerID (an unbuyer-scoped scan, e.g. a
	// min-price venue sweep) yields the zero allowance, which denies everything —
	// harmless, as such a caller filters the offers it wants and never follows a
	// wholesale source.
	var allowance sim.WholesaleAllowance
	if buyer := snap.Actors[buyerID]; buyer != nil {
		allowance = sim.BuyerWholesaleAllowance(snap.VillageObjects, snap.Recipes, buyer.WorkStructureID, buyer.RestockPolicy)
	}
	anyWholesale := allowance.Any()
	for vendorID, vendor := range snap.Actors {
		if vendor == nil || vendorID == buyerID || vendor.Kind == sim.KindPC {
			continue
		}
		if vendor.WorkStructureID == "" {
			continue
		}
		st := snap.Structures[vendor.WorkStructureID]
		if st == nil {
			continue
		}
		// The wholesale test is now per-ITEM (a transformer's grant covers only its
		// production inputs), so the vendor-level skip is just the fast path for the
		// common buyer who may take nothing at all from a wholesale source.
		vendorIsWholesale := sim.SellerAtWholesaler(snap.VillageObjects, vendor.WorkStructureID)
		if vendorIsWholesale && !anyWholesale {
			continue
		}
		fn(vendorID, vendor, st, func(kind sim.ItemKind) bool {
			return !vendorIsWholesale || allowance.Allows(kind)
		})
	}
}

// vendorConsumable is one (vendor, item) sale opportunity for a given need —
// the neutral shape the two consuming surfaces map into their own bullets.
type vendorConsumable struct {
	StructureLabel string          // the vendor's workplace, where the buyer walks to
	StructureID    sim.StructureID // the workplace's key — what the buyer passes to move_to
	ItemLabel      string          // the consumable's display label
	Magnitude      int             // immediate need eased per unit (positive)
	WholeMeal      int             // immediate + slow part per unit (itemWholeMealMagnitude, LLM-1317)
	CostText       string          // per-buyer last-paid (per unit when multi-unit, LLM-620), or the caller's fallback; a dear meal shows its fair price (buyerPriceHint)
	costCoins      int             // the price in CostText for ONE unit, 0 when unknown (LLM-176 affordability)
	VendorID       sim.ActorID     // for the caller's deterministic sourceKey
	ItemKind       sim.ItemKind
}

// findVendorConsumables scans for sellers of an item that eases `need` and
// returns one entry per (vendor, item), sorted deterministically by
// (StructureLabel, VendorID, ItemKind) so callers get a stable order without
// re-sorting (snap.Actors / Inventory are maps).
//
// Vendorship is inferred STRUCTURALLY — v2 has no standing "vendor" capability
// (v1's serve-tool attribute is gone; sales run through the buyer's
// pay_with_item against a co-present seller). A vendor is a non-PC actor
// stationed at a resolvable WorkStructureID who can spare an item the
// catalog says eases `need` on the immediate hit. The cue is surfaced at that
// WORKPLACE, not the vendor's current location (ZBBS-HOME-299 decision): a
// stable "this is where it's sold" signal, so it carries NO transient
// break/sleep/shift gate — availability is resolved on arrival by the
// transaction layer (pay_with_item co-presence + AcceptPay's seller-break gate).
//
// Excluded: the buyer themselves, PCs (they don't sell through the NPC commerce
// path), vendors with no workplace, and vendors whose WorkStructureID doesn't
// resolve to a structure in the snapshot (the "buy at X" cue would name an
// unactionable destination). costFallback is the cost text when the buyer has
// no prior purchase of this item from this seller in the PriceBook.
func findVendorConsumables(snap *sim.Snapshot, buyerID sim.ActorID, need sim.NeedKey, costFallback string) []vendorConsumable {
	if snap == nil || len(snap.ItemKinds) == 0 {
		return nil
	}
	var out []vendorConsumable
	eachVendorOffer(snap, buyerID, func(o vendorOffer) {
		// Only food he can spare, and an order will not do: the buyer is hungry now
		// (LLM-1424). The Tavern keeps its last carrots for the stew.
		if o.Spare <= 0 {
			return
		}
		mag := itemNeedMagnitude(snap, o.Kind, need)
		if mag <= 0 {
			return
		}
		costText, costCoins := buyerPriceHint(snap, buyerID, o.VendorID, o.Kind, costFallback)
		out = append(out, vendorConsumable{
			StructureLabel: vendorStructureLabel(o.Structure),
			StructureID:    o.StructureID,
			ItemLabel:      itemDisplayLabel(snap, o.Kind),
			Magnitude:      mag,
			WholeMeal:      itemWholeMealMagnitude(snap, o.Kind, need),
			CostText:       costText,
			costCoins:      costCoins,
			VendorID:       o.VendorID,
			ItemKind:       o.Kind,
		})
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].StructureLabel != out[j].StructureLabel {
			return out[i].StructureLabel < out[j].StructureLabel
		}
		if out[i].VendorID != out[j].VendorID {
			return out[i].VendorID < out[j].VendorID
		}
		return out[i].ItemKind < out[j].ItemKind
	})
	return out
}

// findWarmGarmentVendors returns the workplaces selling a warm garment (a
// CapabilityWarms good — coat or cloak) — the vendor-gated destinations for the
// cold "buy a coat" nudge (LLM-410). Built on the shared structural-vendorship
// scan: any non-PC keeper with a warms-capable good to spare at a resolvable workplace
// (the coat he wears is not for sale, and one made to order warms nobody tonight),
// one entry per structure (lowest VendorID the representative), sorted by label
// then structure for a stable cue. Empty when nothing warm is for sale — which is
// exactly what makes the nudge vendor-gated: no supply, no cue, so the steer never
// dangles before the seed stock (or the factor channel) exists.
//
// Buyer-unscoped (empty buyerID): the scan reads the caller as a non-distributor,
// so a wholesale-only warm-garment source would be dropped — correct for an
// ordinary villager — and the self-vendor case can't arise, since a keeper holding
// a coat already reads as warm (actorSnapHasWarmGarment) and never reaches this cue.
func findWarmGarmentVendors(snap *sim.Snapshot) []RestockVendor {
	if snap == nil || len(snap.ItemKinds) == 0 {
		return nil
	}
	type pick struct {
		vendorID  sim.ActorID
		structure *sim.Structure
	}
	best := map[sim.StructureID]pick{}
	eachVendorOffer(snap, "", func(o vendorOffer) {
		def := snap.ItemKinds[o.Kind]
		if o.Spare <= 0 || def == nil || !def.HasCapability(sim.CapabilityWarms) {
			return
		}
		if cur, ok := best[o.StructureID]; ok && cur.vendorID <= o.VendorID {
			return // keep the lowest VendorID at this structure
		}
		best[o.StructureID] = pick{vendorID: o.VendorID, structure: o.Structure}
	})
	if len(best) == 0 {
		return nil
	}
	out := make([]RestockVendor, 0, len(best))
	for structureID, p := range best {
		out = append(out, RestockVendor{
			StructureLabel: vendorStructureLabel(p.structure),
			StructureID:    structureID,
			VendorID:       p.vendorID,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StructureLabel != out[j].StructureLabel {
			return out[i].StructureLabel < out[j].StructureLabel
		}
		return out[i].StructureID < out[j].StructureID
	})
	return out
}

// OwnStockItem is one satisfier the actor already carries — the consume-first
// half of both the satiation section (hunger/thirst) and the recovery-options
// tiredness own-stock line. Shared so "you carry X — consume" reads identically
// across needs.
type OwnStockItem struct {
	Label     string // "coca tea"
	Magnitude int    // immediate need eased per unit

	// TradeStock is true when this satisfier is one of the actor's own trade
	// goods (in its RestockPolicy) — merchandise/ingredients it produces, buys,
	// or forages, not personal provisions. The satiation own-stock cue uses it
	// to demote trade stock to a desperation-only option (LLM-134) so a producer
	// isn't nudged to graze the goods it sells. The recovery-options tiredness
	// caller ignores the flag.
	TradeStock bool

	// kind is the final sort tie-break so two item kinds that share a display
	// label AND magnitude order deterministically (Inventory is a map).
	// Unexported — never rendered.
	kind sim.ItemKind
}

// gatherOwnStock returns the actor's own inventory items that ease `need` on the
// immediate hit, strongest-first (ties by label, then ItemKind for determinism
// — Inventory is a map). Empty when the actor carries no satisfier.
func gatherOwnStock(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, need sim.NeedKey) []OwnStockItem {
	if snap == nil || actorSnap == nil {
		return nil
	}
	var out []OwnStockItem
	for kind, qty := range actorSnap.Goods.Kinds() {
		if qty <= 0 {
			continue
		}
		mag := itemNeedMagnitude(snap, kind, need)
		if mag <= 0 {
			continue
		}
		out = append(out, OwnStockItem{
			Label:     itemDisplayLabel(snap, kind),
			Magnitude: mag,
			// Effective-policy check (LLM-260): a DERIVED buy input — a recipe
			// ingredient of something the actor produces, with no hand-authored
			// entry — is trade stock too, so Hannah's porridge milk demotes from
			// her casual-eating cue the same way John's explicit stew carrots do.
			TradeStock: sim.ManagesEffective(snap.Recipes, actorSnap.RestockPolicy, kind),
			kind:       kind,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Magnitude != out[j].Magnitude {
			return out[i].Magnitude > out[j].Magnitude
		}
		if out[i].Label != out[j].Label {
			return out[i].Label < out[j].Label
		}
		return out[i].kind < out[j].kind
	})
	return out
}

// renderOwnStockLine renders "<item> (<felt amount>), <item> (<felt amount>)"
// for an own-stock list — e.g. "cheese (a good meal), bread (a small bite)".
// Shared by the satiation section (need = hunger/thirst) and the
// recovery-options tiredness line (need = tiredness). The felt phrase replaces
// the raw "(~N)" magnitude the LLM couldn't calibrate against (ZBBS-HOME-339).
//
// needLevel is the actor's CURRENT level of the need, for the ZBBS-WORK-392
// sufficiency clause (see feltAmountWithSufficiency); the recovery-options
// tiredness caller passes 0 to keep its line bare.
func renderOwnStockLine(items []OwnStockItem, need sim.NeedKey, needLevel int) string {
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = fmt.Sprintf("%s (%s)", sanitizeInline(it.Label), feltAmountWithSufficiency(it.Magnitude, need, needLevel))
	}
	return strings.Join(parts, ", ")
}

// feltAmountWithSufficiency renders the felt tier, appending the per-unit
// sufficiency fact when a SINGLE unit would fully zero the actor's current
// need: "a hearty meal — a single one would fully satisfy your hunger"
// (ZBBS-WORK-392, the perception half of the Prudence over-buy fix — the
// WORK-391 clamp makes the waste mechanically impossible; this makes the buy
// decision informed in the first place). Facts only, never a quantity
// recommendation (the c′ intent rule): the clause renders ONLY when one unit
// suffices — "you would need three" reads as a buy-three nudge, and
// under-buying self-corrects (still hungry next tick, cue still present). A
// reseller correctly ignores the fact; a needLevel of 0 (caller without a
// live level, or need not pressing) renders the bare tier.
func feltAmountWithSufficiency(magnitude int, need sim.NeedKey, needLevel int) string {
	felt := itemFeltAmount(magnitude, need)
	if magnitude > 0 && needLevel > 0 && magnitude >= needLevel {
		if phrase := needSufficiencyPhrase(need); phrase != "" {
			felt += " — a single one would fully " + phrase
		}
	}
	return felt
}

// needSufficiencyPhrase is the per-need tail of the sufficiency clause, kept
// in the same felt-language register as itemFeltAmount. Explicitly scoped to
// the needs with authored prose — an unsupported need (e.g. a future caller
// passing a live tiredness level through the shared renderOwnStockLine)
// renders the bare tier rather than accidental bad prose like "satisfy your
// tiredness" (code_review).
func needSufficiencyPhrase(need sim.NeedKey) string {
	switch need {
	case "hunger":
		return "satisfy your hunger"
	case "thirst":
		return "quench your thirst"
	default:
		return ""
	}
}

// itemFeltAmount maps an item's immediate need-satisfaction magnitude to a
// felt-language phrase, per need — the v1 vocabulary restored (the v2 rewrite
// regressed to raw "(~N)"). Bands are calibrated against the live v2 item
// catalog (item_satisfies) so each catalogued satisfier lands in a distinct
// phrase:
//
//	hunger:    ale/berries 2, carrots 3, bread/stew 4, cheese 8, meat 10
//	thirst:    ale 4, milk 6, water 8
//	tiredness: coca tea 12
//
// ZBBS-HOME-339.
func itemFeltAmount(amount int, need sim.NeedKey) string {
	switch need {
	case "thirst":
		switch {
		case amount <= 4:
			return "a sip"
		case amount <= 7:
			return "a drink"
		default:
			return "a deep drink"
		}
	case "tiredness":
		switch {
		case amount <= 4:
			return "a small revival"
		case amount <= 7:
			return "a fair revival"
		case amount <= 11:
			return "a strong revival"
		default:
			return "a thorough waking"
		}
	default: // hunger
		switch {
		case amount <= 2:
			return "a nibble"
		case amount <= 4:
			return "a small bite"
		case amount <= 8:
			return "a good meal"
		default:
			return "a hearty meal"
		}
	}
}

// itemNeedMagnitude returns the immediate `need` a unit of kind eases per the
// item catalog, or 0 when the kind is unknown or eases no `need` on the
// immediate hit. Pure slow-burn items (Immediate==0, dwell-only) return 0 —
// they aren't "buy and consume now" satisfiers in the MVP.
//
// First-match is correct: ItemKindDef.Satisfies holds at most one entry per
// attribute (the v1 item_satisfies PK is (item_kind, attribute), enforced at
// load — see ItemKindDef.Satisfies), so there is no second entry for `need` to
// stack or out-rank.
func itemNeedMagnitude(snap *sim.Snapshot, kind sim.ItemKind, need sim.NeedKey) int {
	def := snap.ItemKinds[kind]
	if def == nil {
		return 0
	}
	for _, s := range def.Satisfies {
		if s.Attribute == need {
			return s.Immediate
		}
	}
	return 0
}

// itemWholeMealMagnitude returns everything a unit of kind eases `need` by when
// the eater stays to finish it: the immediate hit plus the slow part (the dwell
// triple's per-tick amount over all its ticks). It exists for ORDERING dishes
// (LLM-1317): porridge fills 10 at once and 6 more over its sitting, so it is the
// bigger meal than a fried meat's 12, which the immediate hit alone ranks first.
//
// Deliberately separate from itemNeedMagnitude. The snack/meal floor
// (isMealClassSatisfier) and the sufficiency clause (feltAmountWithSufficiency)
// ask what the first bite does, because the slow part is lost if the eater walks off.
func itemWholeMealMagnitude(snap *sim.Snapshot, kind sim.ItemKind, need sim.NeedKey) int {
	def := snap.ItemKinds[kind]
	if def == nil {
		return 0
	}
	for _, s := range def.Satisfies {
		if s.Attribute != need {
			continue
		}
		if s.HasDwell() {
			return s.Immediate + s.DwellAmount*s.DwellTotalTicks
		}
		return s.Immediate
	}
	return 0
}

// feltDishAmount is the buy cues' felt phrase for one dish: the immediate tier
// (with its sufficiency fact), plus, for a dish with a slow part, the fact that it
// goes on easing the need only while the eater stays with it (LLM-1317). Without
// that, porridge and fried meat both read "a hearty meal" and nothing tells the
// buyer which one is the longer meal, or that leaving early wastes it.
//
// The slow part is left out when one unit already covers the whole need at once:
// there is nothing left for it to ease.
func feltDishAmount(magnitude, wholeMeal int, need sim.NeedKey, needLevel int) string {
	felt := feltAmountWithSufficiency(magnitude, need, needLevel)
	if wholeMeal <= magnitude || (needLevel > 0 && magnitude >= needLevel) {
		return felt
	}
	switch need {
	case "hunger":
		return felt + ", and it keeps filling you if you stay to finish it"
	case "thirst":
		return felt + ", and it keeps easing your thirst if you stay to finish it"
	default:
		return felt
	}
}

// itemDisplayLabel resolves a consumable's human label from the catalog,
// falling back to the raw kind when unknown or unlabeled.
func itemDisplayLabel(snap *sim.Snapshot, kind sim.ItemKind) string {
	if def := snap.ItemKinds[kind]; def != nil && def.DisplayLabel != "" {
		return def.DisplayLabel
	}
	return string(kind)
}

// vendorStructureLabel names the workplace where a consumable is bought, with a
// generic fallback when the structure has no display name.
func vendorStructureLabel(s *sim.Structure) string {
	if s.DisplayName != "" {
		return s.DisplayName
	}
	return "the shop"
}

// closedBusinessAnnotation is the in-world suffix appended to a supplier cue
// pointing at a business the subject remembers finding shut (ZBBS-HOME-353).
// Phrased as recalled experience, not a live status read, so it reads as the
// NPC's own knowledge — and it deprioritizes rather than forbids (the memory
// decays, so a flat "it's closed" would be wrong once a keeper returns).
const closedBusinessAnnotation = " — though you went there not long ago and found it shut up, no one tending it"

// businessRememberedShut reports whether the subject has an experiential memory
// (ZBBS-HOME-353) of arriving at structureID and finding it shut, still within
// its TTL of the snapshot clock. Perception uses it to annotate a supplier cue
// pointing at a remembered-shut business so the model deprioritizes the trip.
// The memory is stamped + self-cleared by the arrival subscriber
// (sim/closed_business.go); the TTL decay is applied by Observed.Active at read
// time so a stale "shut" naturally fades (the NPC retries) without the world
// goroutine sweeping the store. False when the subject has no such memory, the
// snapshot has no clock baseline, or the memory has expired.
func businessRememberedShut(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, structureID sim.StructureID) bool {
	if snap == nil || actorSnap == nil {
		return false
	}
	// Don't treat a place as remembered-shut while the actor is actively walking to
	// it (LLM-366): a mid-walk re-tick must not read a stale "shut" label and steer
	// the actor off the destination it just chose (ZBBS-HOME-405). The memory
	// survives for the NEXT decision; arrival re-observes the truth.
	if walkingToStructure(actorSnap, structureID) {
		return false
	}
	return actorSnap.Observed.Active(sim.ObservedStateKey{StructureID: structureID, Condition: sim.ObservedClosed}, snap.PublishedAt)
}

// outOfStockAnnotation is the in-world suffix appended to a buy cue for a
// (vendor, item) the subject remembers finding out of stock (ZBBS-HOME-363).
// Recalled experience, not a live read — it deprioritizes rather than forbids
// (the memory decays, and the vendor may have restocked since).
const outOfStockAnnotation = " — though you went there for it not long ago and found them out"

// businessRememberedOutOfStock reports whether the subject has a live
// experiential memory (ZBBS-HOME-363, within its TTL of the snapshot clock) of
// trying to buy itemKind at structureID and finding it out of stock. The
// per-(structure,item) sibling of businessRememberedShut: stamped + self-cleared
// by the PayWithItemResolved subscriber (sim/out_of_stock.go), TTL decay applied
// by Observed.Active at read time so a stale "dry" fades (the NPC retries).
func businessRememberedOutOfStock(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, structureID sim.StructureID, itemKind sim.ItemKind) bool {
	if snap == nil || actorSnap == nil {
		return false
	}
	// Same in-flight-destination guard as businessRememberedShut (LLM-366 /
	// ZBBS-HOME-405): don't let a stale "out of stock" memory steer the actor off a
	// shop it is currently walking to; arrival re-checks the shelves.
	if walkingToStructure(actorSnap, structureID) {
		return false
	}
	return actorSnap.Observed.Active(sim.ObservedStateKey{StructureID: structureID, ItemKind: itemKind, Condition: sim.ObservedOutOfStock}, snap.PublishedAt)
}

// businessRememberedSaleStandoff reports whether the subject has a live
// experiential memory (LLM-525, within its TTL of the snapshot clock) that its
// offers for itemKind at structureID dead-ended — turned down enough times in one
// conversation to trip the co-present standoff. The per-(structure,item) sibling of
// businessRememberedShut: stamped once the standoff latches and self-cleared on a
// later accepted buy by the PayWithItemResolved subscriber (sim/sale_standoff.go),
// TTL decay applied by Observed.Active at read time.
//
// Unlike the out-of-stock memory this one DROPS the supplier from the buy directory
// rather than annotating it (findItemVendors). The annotate-vs-drop question was
// settled by LLM-216: an annotated dead end still reads as a destination to a weak
// model, which then tours it. Here the touring IS the bug — the "hold off and come
// back later" soften has no effect if the directory re-issues the destination one
// step down the road.
func businessRememberedSaleStandoff(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, structureID sim.StructureID, itemKind sim.ItemKind) bool {
	if snap == nil || actorSnap == nil {
		return false
	}
	// Same in-flight-destination guard as businessRememberedShut (LLM-366 /
	// ZBBS-HOME-405): a mid-walk re-tick must not read the memory and steer the
	// actor off the shop it just chose to walk to. Arrival re-opens the question.
	if walkingToStructure(actorSnap, structureID) {
		return false
	}
	return actorSnap.Observed.Active(sim.ObservedStateKey{StructureID: structureID, ItemKind: itemKind, Condition: sim.ObservedSaleStandoff}, snap.PublishedAt)
}

// peerRememberedSoldTo reports whether the subject has a live experiential memory
// (LLM-555, within its TTL of the snapshot clock) of selling itemKind to peerID.
// The person-keyed sibling of businessRememberedSaleStandoff, and the perception
// half of the same question sim.ActorRecentlySoldTo asks on the live world — the
// reverse-pay gate refuses the offer, this drops the partner from the buy
// directory so the cue never proposes it. Stamped on the seller at accept by the
// PayWithItemResolved subscriber (sim/trade_reversal.go), TTL decay applied by
// Observed.Active at read time.
//
// No walkingToStructure guard, unlike its place-keyed siblings. That guard exists
// so a mid-walk re-tick cannot steer an actor off the shop it just chose to walk
// to, on the reasoning that arrival re-observes the truth. Nothing is re-observed
// here: whether you sold this person this good an hour ago is settled, and it
// reads the same on arrival as it did on departure.
func peerRememberedSoldTo(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, peerID sim.ActorID, itemKind sim.ItemKind) bool {
	if snap == nil || actorSnap == nil || peerID == "" || itemKind == "" {
		return false
	}
	return actorSnap.Observed.Active(sim.ObservedStateKey{PeerID: peerID, ItemKind: itemKind, Condition: sim.ObservedSoldToPeer}, snap.PublishedAt)
}

// soldToBarsBuyBack reports whether that memory takes the peer out of the buyer's
// suppliers of itemKind: not when the peer is the maker of the good and the buyer is not
// (sim.BuysFromMaker), the case in which the pay gates let the order through.
func soldToBarsBuyBack(snap *sim.Snapshot, buyerSnap *sim.ActorSnapshot, peerID sim.ActorID, itemKind sim.ItemKind) bool {
	if !peerRememberedSoldTo(snap, buyerSnap, peerID, itemKind) {
		return false
	}
	peer := snap.Actors[peerID]
	return peer == nil || !sim.BuysFromMaker(buyerSnap.RestockPolicy, peer.RestockPolicy, itemKind)
}

// walkingToStructure reports whether the actor's in-flight move targets
// structureID (an enter or a visit). It is the narrow HOME-405 guard for the
// remembered-shut / remembered-out-of-stock avoidance reads (LLM-366): an NPC
// weighing a cue about the very place it is walking to must not be steered off it
// by a stale memory — it chose to go re-check, and arrival re-observes the truth.
// Replaces the old commit-time memory wipe (move_to.go), which also erased the
// memory across decisions and let a workless NPC re-pick the same shut shop.
func walkingToStructure(actorSnap *sim.ActorSnapshot, structureID sim.StructureID) bool {
	if actorSnap == nil || structureID == "" {
		return false
	}
	return actorSnap.MoveDestStructureID == structureID &&
		(actorSnap.MoveDestKind == sim.MoveDestinationStructureEnter ||
			actorSnap.MoveDestKind == sim.MoveDestinationStructureVisit)
}
