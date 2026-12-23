package sim

// sale_receivers.go — LLM-1520: who gets the goods of a sale. One person may pay
// for another: the sale's consumers then name the one who gets the goods, and the
// buyer only pays. Everyone who is told of the sale (the buyer, the seller, the
// player's client) reads the receivers here, so that nobody is told that the
// buyer has what went to someone else.

// SaleReceivers splits the consumers of a sale into the people other than the
// buyer, and whether the buyer gets a share too. No consumers means the buyer alone.
func SaleReceivers(buyer ActorID, consumers []ActorID) (others []ActorID, buyerToo bool) {
	if len(consumers) == 0 {
		return nil, true
	}
	for _, id := range consumers {
		if id == buyer {
			buyerToo = true
		} else {
			others = append(others, id)
		}
	}
	return others, buyerToo
}

// SaleReceiversPhrase names everyone who gets goods of the sale ("Ann", "Ann and
// Bob"), or is "" when that is the buyer alone.
func SaleReceiversPhrase(w *World, buyer ActorID, consumers []ActorID) string {
	others, buyerToo := SaleReceivers(buyer, consumers)
	if len(others) == 0 {
		return ""
	}
	ids := others
	if buyerToo {
		ids = append([]ActorID{buyer}, others...)
	}
	return joinWithAnd(displayNames(w, ids))
}

// displayNames is the display names of the people of ids who are still in the world.
func displayNames(w *World, ids []ActorID) []string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if name := actorDisplayName(w, id); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// payerNamesReceiver reports whether the payer of a quote may say that someone
// else gets the goods. The quote names nobody, so its price is for one person's
// share, and the payer names one person. In talk it is often the payer who knows
// who the goods are for ("draw the lad a cup, and I'll pay").
func payerNamesReceiver(w *World, quote *SceneQuote, consumerIDs []ActorID) bool {
	if len(quote.ConsumerIDs) > 0 || len(consumerIDs) != 1 {
		return false
	}
	// A room, a mend and the wright's work are done for the buyer only.
	return len(quote.Lines) > 0 && !buyerOnlyService(w, quote.Lines[0].ItemKind)
}
