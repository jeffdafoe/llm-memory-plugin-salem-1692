package sim

import (
	"fmt"
	"slices"
	"time"
)

// own_trades.go — LLM-1601. A villager's own trades with somebody who is not here, for
// the turn on which that person is named to them.
//
// The Constable asked Ezekiel Crane about a carter who had bought eleven bundles of
// firewood of him three hours before. Nothing in Ezekiel's prompt said so, and he swore
// that he had sold no firewood all season.
//
// The court shows such a list already (court_dealings.go), but only of the people whom
// the case concerns, and from the rows of both sides. Here the villager's own rows are
// enough, and they have to be: a traveler's rows are kept without an id, so nothing
// finds the carter's `paid` row for the man who sold to him. The seller's own `settled`
// row names the buyer.

const (
	// maxOwnTradePeople is how many of those named get a list.
	maxOwnTradePeople = 2
	// maxOwnTradeLines is how many trades with one person are listed, the newest.
	maxOwnTradeLines = 4
)

// OwnTradeKinds are the rows of the action log that OwnTradesFrom reads: `paid` for what
// the villager bought or gave away, `settled` for what they sold or were given.
var OwnTradeKinds = []ActionType{ActionTypePaid, ActionTypeSettled}

// TradePartner is somebody whom the villager may have traded with. A traveler is a
// visitor persona: ID is his fixed id, and Name the name without the calling.
type TradePartner struct {
	ID       ActorID
	Name     string
	Traveler bool
}

// OwnTradesFrom sorts a villager's own rows, oldest first, into what they traded with each
// of people, in the order of people. Whoever they did not trade with is left out. Each
// line is from the villager's own side, with its day and hour.
//
// A payment for goods that are still to come reads like any other ("You paid ..."): the
// handover is a row of the seller's, which is not here.
func OwnTradesFrom(rows []CourtRecordRow, people []TradePartner, kinds map[ItemKind]*ItemKindDef, loc *time.Location, now time.Time) []CourtDealings {
	since := CourtDealingsSince(now, loc)
	var out []CourtDealings
	for _, p := range people {
		d := CourtDealings{With: p.ID}
		for _, r := range rows {
			name, ok := p.inRow(r)
			if !ok || r.At.Before(since) {
				continue
			}
			text := ownTradeText(name, r, kinds)
			if text == "" {
				continue
			}
			d.Name = name
			d.Lines = append(d.Lines, courtDealingWhen(r.At, loc, now)+": "+text)
		}
		if len(d.Lines) == 0 {
			continue
		}
		if len(d.Lines) > maxOwnTradeLines {
			d.Lines, d.More = d.Lines[len(d.Lines)-maxOwnTradeLines:], true
		}
		out = append(out, d)
		if len(out) == maxOwnTradePeople {
			break
		}
	}
	return out
}

// inRow reports whether p is the other person of one of the villager's own rows, and the
// name the row has for them. An id in the row decides, and every `paid` row has one. A
// `settled` row has none for a traveler (RecordPassiveSettlement), only the name with the
// calling of that visit: "Master Whitcombe the carter".
func (p TradePartner) inRow(r CourtRecordRow) (name string, ok bool) {
	idKey, nameKey := "recipient_actor_id", "recipient"
	if r.Kind == ActionTypeSettled {
		idKey, nameKey = "counterparty_actor_id", "counterparty"
	}
	name = rowText(r, nameKey)
	if name == "" {
		return "", false
	}
	if id := rowText(r, idKey); id != "" {
		return name, ActorID(id) == p.ID
	}
	return name, r.Kind == ActionTypeSettled && p.Traveler && personaNameFromDisplayName(name) == p.Name
}

// ownTradeText is one of the villager's own rows in words, or "" for a row that is no
// trade: coins by hand, a wage, a night's rent, a payment by order of the court. The
// prompt calls these lines certain, so every word is the engine's: goods from the catalog,
// and names that are the village's or that player_name.go has checked. What a payer said
// that coins were for stands only on the rows left out here.
func ownTradeText(other string, r CourtRecordRow, kinds map[ItemKind]*ItemKindDef) string {
	if r.Kind == ActionTypeSettled {
		sold := []SettlementKind{SettlementSale, SettlementCommission, SettlementCarterBuy, SettlementGift}
		if slices.Contains(sold, SettlementKind(rowText(r, "settlement"))) {
			return rowText(r, "text") // the engine wrote it for them, as "you"
		}
		return ""
	}
	_, sale := r.Payload["ledger_id"]
	_, balance := r.Payload["order_balance"]
	if r.Kind != ActionTypePaid || (!sale && !balance) {
		return ""
	}
	given := courtGiven(kinds, r, courtCoinsPaid(r), "pay_items")
	bought := BoughtInWords(kinds, rowText(r, "for"))
	verb := "gave"
	if _, goods := r.Payload["pay_items"]; !goods {
		verb = "paid"
	}
	switch {
	case given == "" && bought == "":
		return ""
	case given == "":
		return fmt.Sprintf("%s gave you %s for nothing.", other, bought)
	case bought == "":
		return fmt.Sprintf("You gave %s %s as a gift.", other, given)
	case balance:
		return fmt.Sprintf("You paid %s the last %s for %s.", other, given, bought)
	}
	return fmt.Sprintf("You %s %s %s for %s.", verb, other, given, bought)
}
