package perception

import (
	"fmt"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// order_from_maker.go — LLM-1430. Where a villager gets a good she needs for upkeep or to
// wear: shovels for a farm, nails for a repair, working clothes. Somebody makes these to
// order, so an empty shelf is not the end of the errand. The cues that ask for such a good
// ("## Farm upkeep", "## Your business", "## Nails to mend your business", "## Your
// clothes") resolve it here. Before this, a smith with no shovel in hand was named by none
// of them, although he took the order as soon as he was asked.
//
// A shop's restocking keeps findItemVendors, which names a maker only while he holds some:
// an order there can send a keeper to a maker who has nothing to work with. Hunger and
// thirst read the shelf alone; an order feeds nobody tonight.

// upkeepBuy is where she can get the good.
type upkeepBuy struct {
	// SellerName and SellerID are a seller beside her now; he comes before Vendors.
	// Whether she buys from him, orders or holds off is classifyCoPresentBuy's to say.
	SellerName string
	SellerID   sim.ActorID
	// Vendors are the places to walk to: shops with some to spare or, when there is
	// none she can use, the makers she can order from.
	Vendors []RestockVendor
	// ToOrder: the seller, or every one of Vendors, has none to spare and makes the good.
	ToOrder bool
	// Blocked are the shops and makers she cannot use now, and why.
	Blocked []RestockBlockedSupplier
}

// found reports whether there is anywhere at all to get the good.
func (u upkeepBuy) found() bool {
	return u.SellerID != "" || len(u.Vendors) > 0
}

// findUpkeepBuy resolves kind for an upkeep cue, first match wins:
//
//  1. a seller beside her with some to spare,
//  2. a maker beside her who already has her offer or her order, so that she waits for him
//     and is not sent elsewhere to buy it a second time,
//  3. the shops with some to spare that she can use (findItemVendors' tests: not
//     remembered shut, no dead-ended bargain there, she can pay),
//  4. a maker beside her, to order from now,
//  5. the makers she can walk to and order from, under the same tests.
//
// onOrder says that she is waiting for an order of this good already, one too small for
// what she needs. 4 and 5 are then left out: she is not told to order again (LLM-518). A
// cue whose need is covered by an order does not ask at all.
//
// She learns that he makes the good, and nothing of what he owes others or has to work with.
func findUpkeepBuy(snap *sim.Snapshot, buyerID sim.ActorID, buyerSnap *sim.ActorSnapshot, kind sim.ItemKind, onOrder bool) upkeepBuy {
	var shelf, makers []vendorOffer
	for _, o := range supplierOffers(snap, buyerID, kind) {
		if o.Spare > 0 {
			shelf = append(shelf, o)
		} else {
			makers = append(makers, o) // he holds some, all owed or kept for his own use
		}
	}
	eachMakerOffer(snap, buyerID, kind, func(o vendorOffer) { makers = append(makers, o) })

	sc := buyerCoPresenceScope(snap, buyerSnap)
	shops, blocked := vendorsFromOffers(snap, buyerID, buyerSnap, kind, shelf, false)
	if name, id := coPresentFromOffers(snap, sc, shelf); id != "" {
		return upkeepBuy{SellerName: name, SellerID: id, Vendors: shops}
	}
	var hers []vendorOffer
	for _, o := range makers {
		if hasPendingOfferTo(snap, buyerID, o.VendorID, kind) || hasOpenOrderWith(snap, buyerID, o.VendorID, kind) {
			hers = append(hers, o)
		}
	}
	if name, id := coPresentFromOffers(snap, sc, hers); id != "" {
		return upkeepBuy{SellerName: name, SellerID: id, ToOrder: true}
	}
	if len(shops) > 0 {
		return upkeepBuy{Vendors: shops}
	}
	if onOrder {
		return upkeepBuy{Blocked: blocked}
	}
	if name, id := coPresentFromOffers(snap, sc, makers); id != "" {
		return upkeepBuy{SellerName: name, SellerID: id, ToOrder: true}
	}
	vendors, closed := vendorsFromOffers(snap, buyerID, buyerSnap, kind, makers, true)
	return upkeepBuy{Vendors: vendors, ToOrder: len(vendors) > 0, Blocked: append(blocked, closed...)}
}

// upkeepErrandHere reports whether the seller beside her is a reason to be away from her
// post. One with none to spare, whom she cannot order from now (she has no coin, he said
// no twice, her order is with him already), is not: the return-to-post steer takes her
// home, as it does for shovels on order (LLM-518).
func upkeepErrandHere(seller string, stock int, block copresentBuyBlock) bool {
	return seller != "" && !(stock <= 0 && block.holdsOff())
}

// mustOrder reports whether the places to walk to are makers she has to order from. A list
// from findUpkeepBuy is all shops or all makers.
func mustOrder(vendors []RestockVendor) bool {
	return len(vendors) > 0 && vendors[0].ToOrder
}

// knownKeeperName is the keeper's name when the subject knows him, "" otherwise.
func knownKeeperName(snap *sim.Snapshot, subject *sim.ActorSnapshot, keeper sim.ActorID) string {
	k := snap.Actors[keeper]
	if k == nil {
		return ""
	}
	if _, acquainted := subject.Acquaintances[k.DisplayName]; !acquainted {
		return ""
	}
	return k.DisplayName
}

// walkToOrder is the instruction above a list of makers. It takes the place of "Use
// move_to to reach a supplier, then pay_with_item once you arrive:".
const walkToOrder = "Use move_to to reach the maker, then place your order with pay_with_item once you arrive:\n"

// renderWalkToMaker writes renderWalkToVendors' bullet for a maker to order from, with the
// same destination token: "  - Ezekiel Crane at the Blacksmith makes them to order
// (destination: <id>), about 9 coins each".
func renderWalkToMaker(b *strings.Builder, vd RestockVendor) {
	place := sim.WithDefiniteArticle(sanitizeInline(vd.StructureLabel))
	if vd.Maker != "" {
		fmt.Fprintf(b, "  - %s at %s makes them to order", sanitizeInline(vd.Maker), place)
	} else {
		fmt.Fprintf(b, "  - %s makes them to order", capitalizeFirst(place))
	}
	fmt.Fprintf(b, " (destination: %s)", vd.StructureID)
	if vd.CostText != "" {
		fmt.Fprintf(b, ", %s", vd.CostText)
	}
	b.WriteString("\n")
}
