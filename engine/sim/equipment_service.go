package sim

// equipment_service.go — LLM-648. Deep equipment maintenance: every owned
// business accrues EquipmentUse in proportion to its OUTPUT (produced batches
// and harvests from its owner's own sources), and only the village wright's
// bought "equipment_service" restores it — the mending idiom (a service whose
// delivery routes to an effect) applied to the tools of a trade.
//
// Why a second counter beside Wear: the two measure different things and are
// answered by different people. Wear is coin turned over at the counter and the
// OWNER mends it with nails (stall_wear.go — the smith's protected demand,
// LLM-442/511). EquipmentUse is the millstones dulling, the bellows cracking,
// the pruning knives going blunt — work only a travelling specialist does, for
// coin. (The wear of a tool in Goods, LLM-330, is a third and unrelated layer: durability
// of a CARRIED tool's in-use unit, answered by rebuying the tool. Business
// equipment is not an inventory item, which is why it needs a counter on the
// object instead.) That split is also the economic point: high-PRODUCTION actors are the
// village's coin pools, so the wright's bill lands on the wealthiest without
// the engine ever reading a purse — targeting is emergent and diegetic.
//
// The model, mirroring mending piece for piece:
//   - The wright is the KEEPER of a TagWright structure he works at
//     (operator-assignable via /object/add-tag + /object/set-owner — no actor
//     named in code). Stricter than mending's workplace-only gate; see
//     ActorIsWright.
//   - Each service consumes WhetstonesPerService of the seller's whetstones —
//     an Ezekiel-forged good with an iron input, so the service line deepens
//     the iron sink instead of reusing nails.
//   - One service restores the BUYER's owned business in full: EquipmentUse
//     resets to 0, when the wright's hour-long job inside the business lands
//     (LLM-1092, wright_service.go). Catalog w6/r10; the recirculation rate
//     scales through FREQUENCY — a business producing twice as much falls due
//     twice as often.
//   - Slice 1 carries no overdue penalty: the owner-side cue escalates by tier
//     and the sale is the only mechanism. If owners ignore the cue live, the
//     produce-pace penalty (the LLM-446 75% shape, never touching forage — the
//     LLM-634 lesson) is the follow-up.

// TagWright marks a structure whose keeper offers equipment service — the
// seller-eligibility anchor for the "equipment_service" item, resolved from
// where the seller WORKS (the TagMending posture). Operator-assignable live
// via /object/add-tag.
const TagWright = "wright"

// CapabilityEquipmentService is the item-capability token that routes a bought
// service to equipment restoration at delivery (transferOrderGoods) — the
// mending/lodging idiom. The item must also carry "service" (no inventory
// backing).
const CapabilityEquipmentService = "equipment_service"

// WhetstoneKind is the consumable a service draws from the seller — a forged
// good (iron x1, an Ezekiel recipe) so the wright's trade keeps the forge and
// the iron import line load-bearing.
const WhetstoneKind = ItemKind("whetstone")

// WhetstonesPerService is how many whetstones one service consumes. One stone
// services a whole visit: the service item's retail is the economic lever, not
// the material burn — the MendThreadPerMend posture.
const WhetstonesPerService = 1

// DefaultEquipmentServiceDueThreshold is the EquipmentUse level at which a
// business is DUE for service. Calibrated against observed output (2026-08-31):
// the top producers move ~130-190 units/week, the Inn/Tavern ~50-90 — so the
// wright calls on the rich roughly weekly and the rest fortnightly. 0 disables
// the mechanism entirely (no accrual, nothing due — the per-feature off-switch
// posture).
const DefaultEquipmentServiceDueThreshold = 100

// equipmentUseCapMultiple bounds EquipmentUse at this multiple of the due
// threshold. Accrual past "long overdue" tells the cue nothing new, and an
// unbounded counter on a never-serviced business is just a widening number a
// future penalty tier would have to clamp anyway.
const equipmentUseCapMultiple = 2

// IsWrightStructure reports whether obj carries the wright tag. Nil-safe,
// no-owner-required — the IsMendingStructure posture.
func IsWrightStructure(obj *VillageObject) bool {
	return obj != nil && obj.HasTag(TagWright)
}

// ActorIsWright reports whether the actor may offer equipment service: they
// work at a TagWright structure AND are its KEEPER (the structure's owner).
// Stricter than the ActorIsMender workplace-only posture on purpose
// (code_review): a hired hand assigned to the workshop must not be able to
// sell the service and burn the wright's whetstones on his behalf. Takes the
// object map so it serves both the live World and a perception Snapshot. An
// actor with no workplace is never a wright.
func ActorIsWright(objects map[VillageObjectID]*VillageObject, workStructureID StructureID, actorID ActorID) bool {
	if workStructureID == "" || actorID == "" {
		return false
	}
	obj := objects[VillageObjectID(workStructureID)]
	return IsWrightStructure(obj) && obj.OwnerActorID == actorID
}

// EquipmentServiceDue reports whether an owned business has accrued enough use
// to be worth the wright's visit. threshold <= 0 = the mechanism is off,
// nothing is ever due.
func EquipmentServiceDue(obj *VillageObject, threshold int) bool {
	return obj != nil && threshold > 0 && obj.EquipmentUse >= threshold
}

// AccrueEquipmentUse adds units of output to the owner's wearable business,
// capped at equipmentUseCapMultiple x threshold. The two callers are the
// production landing (landProductionCycle — every minted unit including
// booster bonuses) and the owned-source harvest (applyGatherMint — units
// gathered from a source whose OwnerActorID is the gatherer). A commons
// source (the village well) is nobody's equipment and accrues nothing.
// No-op when the mechanism is off (threshold <= 0), when the owner has no
// wearable business, or for non-positive units.
func AccrueEquipmentUse(w *World, ownerID ActorID, units int) {
	if w == nil || units <= 0 {
		return
	}
	threshold := w.Settings.EquipmentServiceDueThreshold
	if threshold <= 0 {
		return
	}
	stall := OwnedWearableStall(w.VillageObjects, ownerID)
	if stall == nil {
		return
	}
	next := stall.EquipmentUse + units
	if cap := threshold * equipmentUseCapMultiple; next > cap {
		next = cap
	}
	stall.EquipmentUse = next
}

// DueOwnedBusiness returns the buyer's wearable business when it is due for
// service, else nil — the buyer-side half of the delivery predicate, shared
// with the owner-side perception cue so the gate and the cue can never
// disagree on due-ness.
func DueOwnedBusiness(objects map[VillageObjectID]*VillageObject, ownerID ActorID, threshold int) *VillageObject {
	stall := OwnedWearableStall(objects, ownerID)
	if !EquipmentServiceDue(stall, threshold) {
		return nil
	}
	return stall
}

// The sale and the delivery of the service live in wright_service.go (LLM-1092):
// a sale mints an open order with no whetstone check, and the wright's on-site
// job inside the business resets EquipmentUse and draws the stone when it lands.
