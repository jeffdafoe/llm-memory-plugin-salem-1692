package sim

import "time"

// bought_from.go — LLM-1462: who the goods in a pack were bought of.
//
// A villager's prompt names what he carries. Without the seller beside it, the model
// made up where a good came from, said it aloud and saved it in his notes. A wrong
// seller from the engine would be worse than none, so the record is kept only while it
// must be true, and every doubt ends in silence:
//
//   - units are not told apart, so an entry stands for every held unit of the kind;
//   - Put, which every arrival goes through (goods.go), forgets the entry. A good that is
//     made, picked, given, earned or taken as payment therefore clears it;
//   - only PutBought, the arrival of a purchase, sets it again, and only when the pack
//     held none of the kind, or held units that were all bought of the same seller.
//     Bought of one seller at two times, it keeps the seller and drops the time: when
//     one unit is gone, nobody can say which day the other is from;
//   - it is forgotten with the last unit.
//
// So a new way to get goods that nobody thought of here gives no seller, not a wrong
// one.
//
// The seller is kept as a name and not an id: a peddler is gone from the world a day
// later, and the buyer still knows who sold him the salt. Two sellers of one name are
// one seller here, as they are in his acquaintances: what he is told is the name.

// Purchase is who a good was bought of, and when. A zero At means at more than one time.
type Purchase struct {
	Seller string
	At     time.Time
}

func (a *Actor) putBought(kind ItemKind, qty int, worn []int, seller string, at time.Time) {
	a.Goods.PutBought(Lot{Kind: kind, Qty: qty, Worn: worn}, seller, at)
}

func (a *Actor) putBack(kind ItemKind, qty int, worn []int, bought Purchase) {
	a.Goods.PutBack(Lot{Kind: kind, Qty: qty, Worn: worn, Bought: bought})
}

// purchaseTime is at when receiver is the buyer, and the zero time when somebody else
// bought the goods for him: to him they are a gift.
func purchaseTime(receiver *Actor, buyer ActorID, at time.Time) time.Time {
	if receiver == nil || receiver.ID != buyer {
		return time.Time{}
	}
	return at
}
