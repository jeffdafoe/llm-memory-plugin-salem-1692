package sim

import (
	"slices"
	"sort"
	"time"
)

// scene_quote_bargained.go — LLM-1460, LLM-1467: a sale closes the seller's other
// offers of the goods, so that he does not read them as promises he broke.
//
// A seller offers goods, the buyer bids lower, and he accepts the bid. The goods
// are sold, but on her terms, so nothing took his own offer and it stayed open.
// Live (2026-12-22) it cost Asa Larkin the sale: the coverage reconcile found the
// offer with no stock behind it and told him that he could not keep it, seconds
// after he had handed over exactly those goods, and he denied the sale. With stock
// left the offer stood at the old price, for her to take as a second sale.

// closeBargainedQuotes closes the giver's open offers that an accepted sale to the
// receiver has settled. sold is the kinds that went from the giver to the receiver.
//
// An offer addressed to the receiver closes whatever quantity was sold: the two
// have agreed on new terms, and he can offer her more (Jeff, 2026-12-22). A public
// offer still stands for everyone else, so it closes only when this sale left him
// too little to cover it: the goods were sold, not lost, and there is nothing for
// him to own up to. An offer that also holds goods outside the sale is left alone,
// as closeCarterQuotes leaves it.
//
// MUST run in the command that made the sale, after the goods have moved. The
// coverage reconcile runs when that command ends, and it would mark the offer as
// one he could not keep. For the same reason "too little to cover it" can only be
// this sale's doing: the reconcile has already cleared what earlier commands left.
func closeBargainedQuotes(w *World, giver, receiver *Actor, sold []ItemKind, at time.Time) {
	for _, q := range openQuotesForSoldGoods(w, giver, sold) {
		if q.TargetBuyer == receiver.ID || (q.TargetBuyer == "" && !quoteStillCoverable(w, q)) {
			flipQuoteTerminal(w, w.Scenes[q.SceneID], q, SceneQuoteStateBargained, SceneQuoteExpiredReasonBargained, at)
		}
	}
}

// closeSoldOutQuotes closes the seller's other open offers of goods that he has just
// sold on terms of his own or a carter's: the buyer took one of his posted offers, or
// the carter bought the stock (LLM-1467). An offer closes only when the sale left him
// too little to cover it, and only if it is addressed to this buyer or to anyone.
//
// That is narrower than closeBargainedQuotes. There the two agreed on new terms, so
// every offer of the goods to her is finished. Here she took one offer as it stood,
// and she may want a second one that he can still cover. An offer to somebody else
// that the sale left short is a promise he broke, so the coverage reconcile gets it.
//
// MUST run in the command that made the sale, after the goods have moved, for the
// reason that closeBargainedQuotes gives. This asks only whether an offer is short now,
// and takes the sale to be the cause, so nothing else in that command may have left one
// short before. A take has its command to itself. The pacing pass can hold two carters'
// purchases: the first closes the public offers that it leaves short, and
// settleCarterBuyLeg closes the second carter's own offers before it calls this.
func closeSoldOutQuotes(w *World, seller, buyer *Actor, sold []ItemKind, at time.Time) {
	for _, q := range openQuotesForSoldGoods(w, seller, sold) {
		if (q.TargetBuyer == buyer.ID || q.TargetBuyer == "") && !quoteStillCoverable(w, q) {
			flipQuoteTerminal(w, w.Scenes[q.SceneID], q, SceneQuoteStateSoldOut, SceneQuoteExpiredReasonSoldOut, at)
		}
	}
}

// openQuotesForSoldGoods returns the giver's open offers that hold nothing but the
// goods in sold, lowest id first. It returns a list, not a walk of w.Quotes, because
// Go walks a map in random order and the callers' events must come out the same way
// each time.
func openQuotesForSoldGoods(w *World, giver *Actor, sold []ItemKind) []*SceneQuote {
	outsideTheSale := func(ln QuoteLine) bool { return !slices.Contains(sold, ln.ItemKind) }
	var open []*SceneQuote
	for _, q := range w.Quotes {
		if q == nil || q.State != SceneQuoteStateActive || q.SellerID != giver.ID || len(q.Lines) == 0 {
			continue
		}
		if !slices.ContainsFunc(q.Lines, outsideTheSale) {
			open = append(open, q)
		}
	}
	sort.Slice(open, func(i, j int) bool { return open[i].ID < open[j].ID })
	return open
}
