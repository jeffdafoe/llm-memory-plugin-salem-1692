package sim

import "time"

// bought_from.go — LLM-1462: who the goods in a pack were bought of.
//
// A villager's prompt names what he carries. Without the seller beside it, the model
// made up where a good came from, said it aloud and saved it in his notes. A wrong
// seller from the engine would be worse than none, so every doubt ends in silence:
//
//   - each thing in a pack has its seller (goods.go). Only PutBought, the arrival of a
//     purchase, sets one. A good that is made, picked, given, earned or taken as payment
//     has none;
//   - BoughtOf names a seller only when all units of the kind that somebody has are his.
//     So with some of his own among them, or some of a second seller, it is silent, and
//     when those are gone it names him again;
//   - bought of one seller at two times, it keeps the seller and drops the time: when
//     one unit is gone, nobody can say which day the other is from.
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

// purchaseTime is at when receiver is the buyer, and the zero time when somebody else
// bought the goods for him: to him they are a gift.
func purchaseTime(receiver *Actor, buyer ActorID, at time.Time) time.Time {
	if receiver == nil || receiver.ID != buyer {
		return time.Time{}
	}
	return at
}
