package sim

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// pay_offer_lines.go — LLM-1316. A buyer's own offer (pay_with_item) can list
// several goods under one payment, the same {item, qty} lines a seller's lot has.
//
// Before this an offer named one good. A buyer who bargained for flour and meat
// together put the whole price on the flour, the seller accepted the words, only
// the flour moved, and the buyer then paid for the meat again.
//
// The stored shape follows the bundle quote-take (LLM-101): PayLedgerEntry.Lines
// holds the goods and the scalar ItemKind / Qty stay empty. An offer whose lines
// come down to one good is stored in the scalars, so a one-good offer is the same
// entry however it was written. Code that asks what an offer is for goes through
// SaleLines, AsksFor or saleKinds, never through ItemKind alone.

// MaxPayWithItemLines caps the different goods in one offer: the same cap as a
// seller's lot, so either side can put forward what the other can.
const MaxPayWithItemLines = MaxSceneQuoteLines

// SaleLines returns the goods an offer is for as {item, qty} lines, whichever
// shape holds them. Nil when it is for no goods at all (a gift: its goods are in
// PayItems).
func (e *PayLedgerEntry) SaleLines() []QuoteLine {
	if e == nil {
		return nil
	}
	if len(e.Lines) > 0 {
		return e.Lines
	}
	if e.ItemKind == "" || e.Qty < 1 {
		return nil
	}
	return []QuoteLine{{ItemKind: e.ItemKind, Qty: e.Qty}}
}

// AsksFor reports whether kind is one of the goods the offer is for.
func (e *PayLedgerEntry) AsksFor(kind ItemKind) bool {
	if e == nil || kind == "" {
		return false
	}
	return slices.Contains(e.saleKinds(), kind)
}

// saleKinds returns the kinds an offer is for. A gift yields its empty ItemKind,
// as the scalar field reads.
func (e *PayLedgerEntry) saleKinds() []ItemKind {
	if len(e.Lines) == 0 {
		return []ItemKind{e.ItemKind}
	}
	kinds := make([]ItemKind, len(e.Lines))
	for i, ln := range e.Lines {
		kinds[i] = ln.ItemKind
	}
	return kinds
}

// readOfferLines settles how a pay_with_item call names its goods. lines is
// empty for the plain item + qty form, which passes through unchanged. Repeated
// goods are added together, and lines that come down to one good are handed back
// as item and qty. Otherwise the goods come back as lots, with item empty and
// qty 0.
//
// A caller that fills item and qty beside lines is understood when they repeat
// one of the lines. When they do not, there is no telling whether they are one
// more good or a slip, and the price covers one reading only, so it is refused.
func readOfferLines(w *World, itemName string, qty int, lines []QuoteLineInput) (item string, itemQty int, lots []QuoteLineInput, err error) {
	if len(lines) == 0 {
		return itemName, qty, nil, nil
	}
	// The same good under two spellings must merge, so compare catalog kinds. A
	// name with no kind keeps its own text; it is refused later, with a steer.
	key := func(name string) string {
		if kind, ok := resolveItemKind(w, name); ok {
			return "kind:" + string(kind)
		}
		return "name:" + strings.ToLower(strings.TrimSpace(name))
	}
	index := map[string]int{}
	for _, ln := range lines {
		if ln.Qty < 1 || ln.Qty > MaxPayWithItemQty {
			return "", 0, nil, fmt.Errorf("each good in lines needs a qty between 1 and %d (got %d for %q).", MaxPayWithItemQty, ln.Qty, ln.ItemName)
		}
		k := key(ln.ItemName)
		pos, seen := index[k]
		if !seen {
			index[k] = len(lots)
			lots = append(lots, ln)
			continue
		}
		sum, err := addChecked(lots[pos].Qty, ln.Qty)
		if err != nil || sum > MaxPayWithItemQty {
			return "", 0, nil, fmt.Errorf("the quantities of %q in lines add up to too many — offer for fewer.", ln.ItemName)
		}
		lots[pos].Qty = sum
	}
	if len(lots) > MaxPayWithItemLines {
		return "", 0, nil, fmt.Errorf("too many different goods in one offer (got %d, max %d) — split them into separate offers.", len(lots), MaxPayWithItemLines)
	}
	if strings.TrimSpace(itemName) != "" {
		pos, named := index[key(itemName)]
		if !named || (qty != 0 && qty != lots[pos].Qty) {
			return "", 0, nil, errors.New("name every good you want in lines, each with its qty, and leave item and qty out.")
		}
	}
	if len(lots) == 1 {
		return lots[0].ItemName, lots[0].Qty, nil, nil
	}
	return "", 0, lots, nil
}

// quoteTakeLinesRefusal checks the goods a buyer listed beside a quote_id. A
// quote is taken whole, so a list that is not the quote's own goods means the
// buyer wants something else, and the take would charge for goods they did not
// ask for. Nil when they agree, and for a quote this buyer cannot take: the take
// reports that itself, and the refusal here names the quote's goods and price,
// which are not for someone the quote is not open to.
func quoteTakeLinesRefusal(w *World, buyer *Actor, quoteID QuoteID, lines []QuoteLineInput, at time.Time) error {
	quote := w.Quotes[quoteID]
	if buyer == nil || quote == nil || len(quote.Lines) == 0 || quote.State != SceneQuoteStateActive ||
		(!quote.ExpiresAt.IsZero() && !at.Before(quote.ExpiresAt)) || (quote.TargetBuyer != "" && quote.TargetBuyer != buyer.ID) {
		return nil
	}
	if sceneID, ok := resolveSellerScene(w, buyer.CurrentHuddleID); !ok || sceneID != quote.SceneID || bundleConsumersRefusal(w, buyer, quote) != nil {
		return nil
	}
	named := make([]QuoteLine, 0, len(lines))
	for _, ln := range lines {
		// Of the goods of other villages only those of the quote can be meant.
		kind, _ := resolveItemKindOf(w, ln.ItemName, func(learned ItemKind) bool {
			return slices.ContainsFunc(quote.Lines, func(l QuoteLine) bool { return l.ItemKind == learned })
		})
		named = append(named, QuoteLine{ItemKind: kind, Qty: ln.Qty})
	}
	if quoteLinesEqual(named, quote.Lines) {
		return nil
	}
	return fmt.Errorf(
		"quote %d is taken whole: %s for %s. To take it, send quote_id %d and amount %d and leave lines out. To buy other goods or only some of these, leave quote_id out and list what you want in lines.",
		quoteID, countedGoodsPhrase(w, quote.Lines), coinsPhrase(quote.Amount), quoteID, quote.Amount,
	)
}

// soldAlone reports whether kind is a service: a room, mending, the wright's
// work. Each is settled by its own order or effect, so it cannot share an offer
// with goods.
func soldAlone(w *World, kind ItemKind) bool {
	if itemHasCapability(w, kind, "service") || itemHasCapability(w, kind, "lodging") || itemHasCapability(w, kind, CapabilityMending) {
		return true
	}
	_, isWrightService := wrightServiceFor(w, kind)
	return isWrightService
}

// countedGoodsPhrase is "5 sacks of flour and 2 cuts of meat" for a list of goods.
func countedGoodsPhrase(w *World, lines []QuoteLine) string {
	parts := make([]string, len(lines))
	for i, ln := range lines {
		parts[i] = countedGood(w, ln.ItemKind, ln.Qty)
	}
	return joinWithAnd(parts)
}

// standingOfferFor returns the buyer's live pending offer to seller that already
// asks for one of goods, and which good, or nil. The lowest ledger id wins, so
// the refusal names the same offer each time.
//
// Two one-good offers clash only with the same disposition: "one to keep and one
// to eat now" is a real pair. When either is for several goods any shared good is
// a clash, because the engine, not the buyer, sets a lot's disposition, and an
// accepted lot beside an accepted single is the double payment LLM-1316 is about.
//
// answer says the new offer answers a counter. Between one-good offers that is
// exempt, as it always was; with several goods on either side it is not, because
// the buyer may have offered for one of them again while the counter stood. The
// countered offer itself is no longer pending, so it never clashes with its answer.
func standingOfferFor(w *World, buyerID, sellerID ActorID, goods []QuoteLine, consumeNow, answer bool, at time.Time) (*PayLedgerEntry, ItemKind) {
	var found *PayLedgerEntry
	var shared ItemKind
	for _, e := range w.PayLedger {
		if e == nil || e.State != PayLedgerStatePending || e.BuyerID != buyerID || e.SellerID != sellerID {
			continue
		}
		// A zero ExpiresAt (legacy/seeded entry) is treated as never-expiring
		// rather than always-expired — the gate must not wave a duplicate through
		// just because an entry predates TTL stamping.
		if !e.ExpiresAt.IsZero() && !at.Before(e.ExpiresAt) {
			continue
		}
		if len(goods) == 1 && len(e.Lines) == 0 && (answer || e.ConsumeNow != consumeNow) {
			continue
		}
		if found != nil && e.ID > found.ID {
			continue
		}
		for _, ln := range goods {
			if e.AsksFor(ln.ItemKind) {
				found, shared = e, ln.ItemKind
				break
			}
		}
	}
	return found, shared
}

// partialAnswerRefusal stops a buyer from paying a counter's whole price for part
// of its goods. A counter changes only the price, so a counter to a lot is for
// every good in it. An answer that names fewer of them but pays all that was
// asked is the LLM-1316 loss again, by way of the counter: the words say the lot,
// the offer moves one good. An answer for fewer goods at a lower price is a real
// bargain and passes.
func partialAnswerRefusal(w *World, parent *PayLedgerEntry, goods []QuoteLine, amount int, payItems []ItemKindQty) error {
	if parent == nil || len(parent.Lines) == 0 {
		return nil
	}
	asked := map[ItemKind]int{}
	for _, ln := range goods {
		asked[ln.ItemKind] += ln.Qty
	}
	fewer := false
	for _, ln := range parent.Lines {
		if asked[ln.ItemKind] < ln.Qty {
			fewer = true
		}
		delete(asked, ln.ItemKind)
	}
	// Anything left in asked was not in the countered offer: new terms, not part
	// of the old ones.
	if !fewer || len(asked) > 0 || amount < parent.CounterAmount {
		return nil
	}
	paying := map[ItemKind]int{}
	for _, pi := range payItems {
		paying[pi.Kind] += pi.Qty
	}
	for _, pi := range parent.CounterPayItems {
		if paying[pi.Kind] < pi.Qty {
			return nil
		}
	}
	return fmt.Errorf(
		"their counter of %s is for all of it: %s. To take it, list every one of those goods in lines. To buy only some of them, make a fresh offer without in_response_to, at a price for those alone.",
		formatPayment(w.ItemKinds, parent.CounterAmount, parent.CounterPayItems), countedGoodsPhrase(w, parent.Lines),
	)
}

// goodShortfall is one good of an offer the seller cannot cover from free stock.
type goodShortfall struct {
	kind                   ItemKind
	have, reserved, needed int
}

// offerStockShortfalls returns the goods of a several-good offer the seller
// cannot hand over now: held less what Ready orders already owe, against qty ×
// consumers. The test is gate 10's, per good. ok is false for a shape whose
// quantities overflow.
//
// Services get no pass here as they do in the one-good gate: an offer with lines
// never holds one (soldAlone), so a line with no stock behind it is short.
func offerStockShortfalls(w *World, seller *Actor, lines []QuoteLine, consumerIDs []ActorID) (short []goodShortfall, ok bool) {
	consumers := effectivePayConsumerCount(consumerIDs)
	for _, ln := range lines {
		if ln.Qty < 1 || ln.Qty > math.MaxInt/consumers {
			return nil, false
		}
		g := goodShortfall{
			kind:     ln.ItemKind,
			have:     seller.Goods.Count(ln.ItemKind),
			reserved: outstandingReadyOrderQty(w, seller.ID, ln.ItemKind),
			needed:   ln.Qty * consumers,
		}
		if g.have-g.reserved < g.needed {
			short = append(short, g)
		}
	}
	return short, true
}

// lotStockShortfallMessage is acceptStockShortfallMessage for an offer of several
// goods: it names each good the seller is short of. It names no counter, because a
// counter changes only the price and cannot drop the missing good.
func lotStockShortfallMessage(short []goodShortfall) string {
	parts := make([]string, len(short))
	for i, g := range short {
		switch {
		case g.have <= 0:
			parts[i] = fmt.Sprintf("you hold no %s", g.kind)
		case g.reserved > 0:
			parts[i] = fmt.Sprintf("you don't have enough %s (have %d, %d of them owed on orders, need %d)", g.kind, g.have, g.reserved, g.needed)
		default:
			parts[i] = fmt.Sprintf("you don't have enough %s (have %d, need %d)", g.kind, g.have, g.needed)
		}
	}
	return joinWithAnd(parts) + " — this offer is for all the goods together, so you can't accept it. decline_pay it, and say what you can sell them."
}

// forGoodsFact names an offer's goods in a remembered fact: " for 2 bowls of stew",
// " for 2 bowls of stew × 3", " for 5 sacks of flour and 2 cuts of meat", " for 5
// sacks of flour and 2 cuts of meat, for each of 3 people". "" for a gift, which
// asks for nothing. most is how many different goods it may name (nameGoods).
func forGoodsFact(kinds map[ItemKind]*ItemKindDef, goods []QuoteLine, consumerCount, most int) string {
	if len(goods) == 0 {
		return ""
	}
	lots := make([]ItemKindQty, len(goods))
	for i, ln := range goods {
		lots[i] = ItemKindQty{Kind: ln.ItemKind, Qty: ln.Qty}
	}
	phrase := " for " + joinWithAnd(nameGoods(kinds, lots, most))
	if consumerCount > 1 {
		if len(goods) == 1 {
			return fmt.Sprintf("%s × %d", phrase, consumerCount)
		}
		return fmt.Sprintf("%s, for each of %d people", phrase, consumerCount)
	}
	return phrase
}
