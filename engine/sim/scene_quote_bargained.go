package sim

import (
	"slices"
	"sort"
	"time"
)

// scene_quote_bargained.go — LLM-1460.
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
	var ids []QuoteID
	for id, q := range w.Quotes {
		if q == nil || q.State != SceneQuoteStateActive || q.SellerID != giver.ID || len(q.Lines) == 0 {
			continue
		}
		if q.TargetBuyer != receiver.ID && (q.TargetBuyer != "" || quoteStillCoverable(w, q)) {
			continue
		}
		outsideTheSale := func(ln QuoteLine) bool { return !slices.Contains(sold, ln.ItemKind) }
		if slices.ContainsFunc(q.Lines, outsideTheSale) {
			continue
		}
		ids = append(ids, id)
	}
	// Go walks a map in random order; sort so the events come out the same way
	// each time.
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		q := w.Quotes[id]
		flipQuoteTerminal(w, w.Scenes[q.SceneID], q, SceneQuoteStateBargained, SceneQuoteExpiredReasonBargained, at)
	}
}
