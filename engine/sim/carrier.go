package sim

import "time"

// carrier.go — LLM-1713. What brings a load to its buyer. Wood goes by the sawmill's ox cart
// (LLM-1578). Kegs of cider go by the mill's packhorse, and always: a business that taps cider
// orders a keg and it is brought, however few there are and wherever the buyer stands.
//
//	                     ox cart                        packhorse
//	brings               firewood, boards               kegs of cider
//	what is ordered      more than an armful            every keg for a business that buys them
//	on it at once        all that is ready              packhorseKegs, the oldest orders first
//	goes out             once a day, at 4               by daylight, when a keg waits
//	led by               a hand of the yard,            somebody of the owner's house who is
//	                     else its owner                 free, else the owner
//
// Everything else is the same: the order holds the coins (cart_load.go), the round
// (cart_round.go), the way and the steps (cart.go, where the packhorse is a cart without one).

// CiderItemKind is a mug of cider, drawn from a keg.
const CiderItemKind ItemKind = "cider"

const (
	// packhorseKegs is how many kegs hang on it, one on each side.
	packhorseKegs = 2
	// From PackhorseMinute on it goes out, until packhorseLastBefore minutes before dusk.
	PackhorseMinute     = 8 * 60
	packhorseLastBefore = 60
	// packhorseRests is how long it stands at home between two rounds. It also keeps it from
	// setting out again at once for a door that it could not get to.
	packhorseRests = 30 * time.Minute
	// KegsRunLow is how many mugs are left when one who taps cider orders the next keg.
	KegsRunLow = 8
)

// Carrier is what brings a good, and its name in a sentence: "the ox cart", "for the cart".
type Carrier struct {
	Kind  CartKind
	Name  string
	Short string
}

var (
	oxCartCarrier    = Carrier{Kind: CartKindOx, Name: "ox cart", Short: "cart"}
	packhorseCarrier = Carrier{Kind: CartKindPack, Name: "packhorse", Short: "packhorse"}
)

// CarrierOf is what brings this good when somebody orders a load of it.
func CarrierOf(kind ItemKind) Carrier {
	if kind == CiderKeg {
		return packhorseCarrier
	}
	return oxCartCarrier
}

// Carrier is what this cart is called.
func (c *Cart) Carrier() Carrier {
	if c.Kind == CartKindPack {
		return packhorseCarrier
	}
	return oxCartCarrier
}

// AlwaysBrought reports whether the good is brought to a business that buys it in, however
// little of it there is.
func AlwaysBrought(kind ItemKind) bool { return CarrierOf(kind).Kind == CartKindPack }

// carrierOfLoad is the name of what brings this order, "" for one that nothing brings or that the
// ox cart does: saved notices name only the other one.
func carrierOfLoad(o *Order) string {
	if by := CarrierOf(o.Item); o.CartFee > 0 && by.Kind != CartKindOx {
		return by.Name
	}
	return ""
}

// RestockDue reports whether a keeper is to buy more of a good of his restock lines: have is
// what he owns of a good, making what he has a batch of in the works, and coming what is paid
// for and still to be brought of this one.
// The wake and every line that speaks of buying ask this one.
//
// A keg is the exception to the two batches that a maker keeps of everything else
// (ReorderFloors): one fills twenty mugs, so he orders the next when he has none and the mugs
// of the last one run low. The keg that he is tapping is spent from the start of the batch and
// its mugs are not there before the end of it: until then he waits for those.
func RestockDue(policy *RestockPolicy, e RestockEntry, have func(ItemKind) int, making ItemKind, coming, pct, floor int) bool {
	if e.Item == CiderKeg && policy.Produces(CiderItemKind) {
		return pct > 0 && making != CiderItemKind && have(CiderKeg)+coming <= 0 && have(CiderItemKind) <= KegsRunLow
	}
	return RestockReorderThresholdMet(have(e.Item)+coming, e.Cap(), pct, floor)
}
