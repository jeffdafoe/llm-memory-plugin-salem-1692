package sim

import "fmt"

// mending.go — LLM-625. Clothing repair: a "mending"-capability service item
// that, when bought, restores the BUYER's worn garment units instead of
// transferring goods — the lodging pattern (a service whose delivery routes to
// an effect) applied to garment wear (garment_wear.go / LLM-422).
//
// Why a service and not a recipe: wear is not a property of the garment — it
// is a per-actor counter on the wearer's IN-USE unit (Actor.GarmentWear), and
// nothing in commerce moves that counter, so a garment on a shelf is pristine
// by definition. The loss the village feels is the in-use unit being DESTROYED
// at 0 worked minutes on the wearer's back. Repair therefore has to touch the
// wearer, which is exactly what a bought service delivering an effect does.
//
// The model:
//   - The mender is resolved from WHERE THE SELLER WORKS: a structure carrying
//     TagMending (operator-assignable via /object/add-tag, the TagDistributor /
//     TagWholesaler vocabulary — no actor is named in code).
//   - Each mend consumes MendThreadPerMend of the seller's thread
//     (factorThreadKind, an imported factor ware — LLM-442's iron pattern), so
//     mending keeps the wholesale factor load-bearing for clothing: he shifts
//     from selling garment bales to selling material.
//   - One mend restores EVERY worn garment unit the buyer carries, work and
//     warms kinds alike (Jeff, 2026-08-12): the buyer brings their mending to
//     the shop, not one sleeve at a time. Restoring = deleting the GarmentWear
//     entry — the canonical "no entry = fresh" posture of applyGarmentWear.
//   - Mending conserves garments; it cannot create them. An actor holding no
//     garment at all has nothing to mend and is rejected at the accept gate.

// TagMending marks a structure whose keeper offers clothing repair — the
// seller-eligibility anchor for the "mending" service item, resolved from
// where the seller WORKS (the TagDistributor posture). Operator-assignable
// live via /object/add-tag.
const TagMending = "mending"

// CapabilityMending is the item-capability token that routes a bought service
// to garment repair at delivery (transferOrderGoods) — the "lodging" idiom.
// A mending item must also carry "service" (no inventory backing).
const CapabilityMending = "mending"

// MendThreadPerMend is how much of the seller's thread one mend consumes.
// One spool mends a whole wardrobe visit: the price of the visit (the mending
// item's retail) is the economic lever, not the material burn.
const MendThreadPerMend = 1

// MendThreadKind is the imported material a mend consumes — the factor-borne
// supply line (visitor.go factorThreadKind names the same kind for the pack).
const MendThreadKind = ItemKind("thread")

// ValidateMendingDelivery is the ONE non-mutating statement of every
// precondition a mend must meet, shared by the accept/fast-path gates, the
// commit-time preflight (code_review: coins move before the delivery branch in
// commitPayTransfer and an error return does not roll them back, so every way
// a mend can fail must be checkable BEFORE payment), and the delivery arm
// itself. nil means the mend can be delivered right now.
func ValidateMendingDelivery(w *World, seller, buyer *Actor, kind ItemKind) error {
	if !itemHasCapability(w, kind, "service") {
		return fmt.Errorf("item %q has the mending capability without service — misconfigured catalog", kind)
	}
	if seller == nil {
		return fmt.Errorf("mending: no seller")
	}
	if !ActorIsMender(w.VillageObjects, StructureID(seller.WorkStructureID)) {
		return fmt.Errorf("%s does not work at a mending shop", seller.DisplayName)
	}
	if seller.Inventory[MendThreadKind] < MendThreadPerMend {
		return fmt.Errorf("%s has no thread to mend with", seller.DisplayName)
	}
	if buyer == nil {
		return fmt.Errorf("mending: no buyer")
	}
	if len(WornGarmentKinds(w.ItemKinds, buyer.Inventory, buyer.GarmentWear, buyer.WornSpares)) == 0 {
		return fmt.Errorf("%s has nothing worn to mend", buyer.DisplayName)
	}
	return nil
}

// IsMendingStructure reports whether obj carries the mending tag. Nil-safe,
// no-owner-required — the IsDistributorStructure posture.
func IsMendingStructure(obj *VillageObject) bool {
	return obj != nil && obj.HasTag(TagMending)
}

// ActorIsMender reports whether the actor stationed at workStructureID offers
// mending — their workplace carries TagMending. Takes the object map so it
// serves both the live World and a perception Snapshot (structure and object
// share the same id). An actor with no workplace is never a mender.
func ActorIsMender(objects map[VillageObjectID]*VillageObject, workStructureID StructureID) bool {
	if workStructureID == "" {
		return false
	}
	return IsMendingStructure(objects[VillageObjectID(workStructureID)])
}

// WornGarmentKinds lists the wearable kinds of which the actor holds a worn unit:
// the one in use (a GarmentWear entry inside (0, budget)) or a worn spare. These
// are exactly the units a mend restores. Sorted-stable is
// not needed: callers either test emptiness (the accept gate) or delete every
// listed entry (delivery).
func WornGarmentKinds(kinds map[ItemKind]*ItemKindDef, inventory, garmentWear map[ItemKind]int, wornSpares map[ItemKind][]int) []ItemKind {
	var worn []ItemKind
	for kind, held := range inventory {
		budget := GarmentWearMinutes(kinds, kind)
		if budget <= 0 || held <= 0 {
			continue
		}
		if left := garmentWear[kind]; (left > 0 && left < budget) || len(wornSpares[kind]) > 0 {
			worn = append(worn, kind)
		}
	}
	return worn
}

// MendGarments restores every worn garment unit the actor carries: each listed
// kind's wear is deleted, so the in-use unit and the spares read fresh (full
// budget) to the wear sweep and both clothing tiers (ResolveWorkGarmentTier /
// ResolveWarmGarmentTier). Returns the kinds mended, empty when the actor had
// nothing worn.
func MendGarments(kinds map[ItemKind]*ItemKindDef, a *Actor) []ItemKind {
	if a == nil {
		return nil
	}
	worn := WornGarmentKinds(kinds, a.Inventory, a.GarmentWear, a.WornSpares)
	for _, kind := range worn {
		delete(a.GarmentWear, kind)
		delete(a.WornSpares, kind)
	}
	return worn
}
