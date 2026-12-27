package perception

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// quote_short.go — LLM-1598: an offer whose price the subject cannot pay. Until this, the
// offer's line told every buyer to call pay_with_item with that amount. Master Whitcombe the
// carter read that his purse was spent and, a few lines on, to pay 10 coins for a supper; he
// was refused twelve times in a quarter of an hour. The line now says that he has not the coin,
// and names only the ways that are open to him.

// QuoteShort is what a buyer who cannot pay an offer's price can still do about it.
type QuoteShort struct {
	// Coins is what the subject can put into this purchase, less than the price.
	Coins int
	// EatHere: a visitor's bed-and-board coins would pay the price if he has the good here
	// himself (LLM-1597). The offer is for one good to carry off.
	EatHere bool
	// Deposit: the goods or the work come later, so the subject can put down Coins now and
	// owe the rest.
	Deposit bool
	// Goods: the subject has goods to spare, and this can be paid for with goods.
	Goods bool
	// ConsumeNow: the offer is for food to have here. An offer of his own for it has to say so
	// too, or his bed-and-board coins would not pay for it.
	ConsumeNow bool
}

// buildQuoteShorts judges every offer that the subject can read this turn: those that stand,
// and those that his warrants announce, whose quote may be gone from the snapshot. An offer
// that he can pay has no entry. The price is held against the same figure as at the pay gate
// (sim.SaleCoinUse, SpendableCoins).
func buildQuoteShorts(snap *sim.Snapshot, subject sim.ActorID, subjectSnap *sim.ActorSnapshot, warrants []sim.WarrantMeta) map[sim.QuoteID]QuoteShort {
	if snap == nil || subjectSnap == nil {
		return nil
	}
	out := map[sim.QuoteID]QuoteShort{}
	judge := func(id sim.QuoteID, seller sim.ActorID, lines []sim.QuoteLine, amount int, consumeNow, makeToOrder bool, consumers []sim.ActorID) {
		// Food that cannot be carried off is had here, whatever the offer says (the clamp in
		// PayWithItem).
		consumeNow = consumeNow || slices.ContainsFunc(lines, func(ln sim.QuoteLine) bool { return snap.ItemKinds[ln.ItemKind].EatHereOnly() })
		coins := max(subjectSnap.SpendableCoins(sim.SaleCoinUse(snap.ItemKinds, subjectSnap.Needs, subject, lines, consumeNow, consumers)), 0)
		if amount <= coins {
			return
		}
		short := QuoteShort{Coins: coins, ConsumeNow: consumeNow}
		except, work := sim.ItemKind(""), false
		if len(lines) == 1 {
			except = lines[0].ItemKind
			_, work = sim.WrightServiceOf(snap.ItemKinds, except)
			short.EatHere = !consumeNow && subjectSnap.SpendableCoins(sim.CoinForBoard) >= amount &&
				sim.SaleCoinUse(snap.ItemKinds, subjectSnap.Needs, subject, lines, true, consumers) == sim.CoinForBoard
			short.Deposit = work || (makeToOrder && sellerMustMake(snap, seller, lines[0], consumers))
		}
		// The wright's work and an order to a maker are paid in coin alone.
		short.Goods = !work && !makeToOrder &&
			sim.HoldsBarterableGoodsExcept(snap.ItemKinds, snap.Recipes, sim.SnapshotBarterHolder(snap, subject, subjectSnap), except)
		out[id] = short
	}
	for id, q := range snap.Quotes {
		if standing(q) && q.SellerID != subject && (q.TargetBuyer == "" || q.TargetBuyer == subject) {
			judge(id, q.SellerID, q.Lines, q.Amount, q.ConsumeNow, q.MakeToOrder, q.ConsumerIDs)
		}
	}
	for _, w := range warrants {
		// The quote itself is the better witness while it stands.
		if r, ok := w.Reason.(sim.SceneQuoteTargetedWarrantReason); ok && !standing(snap.Quotes[r.QuoteID]) {
			judge(r.QuoteID, r.SellerID, r.Lines, r.Amount, r.ConsumeNow, r.MakeToOrder, r.ConsumerIDs)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func standing(q *sim.SceneQuote) bool { return q != nil && q.State == sim.SceneQuoteStateActive }

// sellerMustMake reports whether the seller of a make-to-order lot still has some of it to
// make: what isCommissionOrder asks at the take, over the snapshot. Once he holds it all it is
// handed over at the sale, and a deposit counts for nothing (sim.DepositHonored).
func sellerMustMake(snap *sim.Snapshot, seller sim.ActorID, ln sim.QuoteLine, consumers []sim.ActorID) bool {
	s := snap.Actors[seller]
	if s == nil || !sim.CommissionableOffer(snap.Recipes, snap.ItemKinds, s.RestockPolicy, ln.ItemKind, false, false, false) {
		return false
	}
	spare := sim.SpareQty(s.Inventory, sim.SpokenFor(snap.ItemKinds, snap.Recipes, sim.SnapshotBarterHolder(snap, seller, s)), ln.ItemKind)
	return spare < ln.Qty*max(len(consumers), 1)
}

// worthOffering is whether what the buyer has comes near enough to the price to say so: half
// of it. To put 37 coins to a price of 160 is no offer.
func worthOffering(coins, price int) bool {
	return coins > 0 && coins >= price-coins
}

// quoteShortInstruction stands in the place of the take-instruction for a buyer who cannot
// pay the price. The quote_id stays in the line, as it does while a take is withheld.
func quoteShortInstruction(quoteID sim.QuoteID, lines []sim.QuoteLine, amount int, short QuoteShort, ability quoteTakeAbility) string {
	lead := fmt.Sprintf(" You have not the coin for it (quote_id %d).", quoteID)
	if ability.pay != PayAvailable {
		return lead
	}
	eat := ""
	if short.ConsumeNow {
		eat = ", with consume_now true"
	}
	var ways []string
	forSelf := len(ability.buyFor) == 0
	if len(lines) == 1 {
		terms := fmt.Sprintf("item %q, qty %d", string(lines[0].ItemKind), lines[0].Qty)
		if short.EatHere {
			ways = append(ways, fmt.Sprintf("What you keep for bed and board would pay for it if you have it here yourself: call pay_with_item with quote_id %d, %s, amount %d, and consume_now true.", quoteID, terms, amount))
		}
		switch near := worthOffering(short.Coins, amount); {
		case !forSelf || !near:
		case short.Deposit:
			ways = append(ways, fmt.Sprintf("You can put down %s now and owe the rest until it is done: call pay_with_item with quote_id %d, %s, amount %d, and deposit %d.",
				coinsPhrase(short.Coins), quoteID, terms, amount, short.Coins))
		default:
			ways = append(ways, fmt.Sprintf("You have %s to put to it, and may offer that: call pay_with_item with no quote_id, %s, and amount %d%s.",
				coinsPhrase(short.Coins), terms, short.Coins, eat))
		}
		if short.Goods && forSelf && ability.canBarter {
			ways = append(ways, fmt.Sprintf("You could offer goods you carry instead: call offer_trade with the goods you'll give and want_item %q.", string(lines[0].ItemKind)))
		}
	} else {
		if worthOffering(short.Coins, amount) {
			ways = append(ways, fmt.Sprintf("You have %s to put to it, and may ask for a part of it: call pay_with_item with no quote_id, the goods you want in lines, and an amount up to %d%s.", coinsPhrase(short.Coins), short.Coins, eat))
		}
		if short.Goods && ability.canBarter {
			ways = append(ways, fmt.Sprintf("You could offer goods you carry instead: call pay_with_item with no quote_id, the goods you want in lines, and what you give in pay_items%s.", eat))
		}
	}
	if len(ways) == 0 {
		return lead + " Tell them so, or let it pass."
	}
	if len(ways) > 1 {
		lead += " Choose one."
	}
	return lead + " " + strings.Join(ways, " ") + " Or let it pass."
}

// payMeans is what somebody could pay with at all, for a cue that tells him to buy at no named
// price. The zero value is coin.
type payMeans string

const (
	payWithCoin    payMeans = ""
	payWithGoods   payMeans = "goods"
	payWithNothing payMeans = "nothing"
)

func meansToPay(snap *sim.Snapshot, id sim.ActorID, a *sim.ActorSnapshot, use sim.CoinUse) payMeans {
	switch {
	case a.SpendableCoins(use) > 0:
		return payWithCoin
	case holdsBarterableGoods(snap, id, a):
		return payWithGoods
	default:
		return payWithNothing
	}
}

// arg names the argument to pay with. Nobody with nothing to pay with is told to pay.
func (m payMeans) arg() string {
	if m == payWithGoods {
		return "goods you carry in pay_items (you have no coin for this)"
	}
	return "coins in amount"
}

// markMeans tells the trading cues what the subject has to pay with.
func markMeans(p *Payload, snap *sim.Snapshot, id sim.ActorID, a *sim.ActorSnapshot) {
	if p.TravelerRounds != nil && p.TravelerRounds.Errand != nil {
		p.TravelerRounds.Errand.Means = meansToPay(snap, id, a, sim.CoinForGoods)
	}
	if p.TravelerSeekBed != nil {
		p.TravelerSeekBed.Means = meansToPay(snap, id, a, sim.CoinForBoard)
	}
	if p.ErrandVisit != nil {
		p.ErrandVisit.Means = meansToPay(snap, id, a, sim.CoinForGoods)
	}
}
