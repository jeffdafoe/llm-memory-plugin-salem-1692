package sim

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// payment_words.go — LLM-1425. How the engine says what was paid: "1 bar of iron and 3
// coins". Goods have the counting noun of the catalog, the words the live cues use, and
// never the raw key ("1 iron").
//
// The functions take the item catalog and not the World, because the readers of the
// action log have only a snapshot. World.ItemKinds and Snapshot.ItemKinds are the same map.

// goodNoun is the word that follows a count of a good: "loaf of bread" for 1, "loaves
// of bread" for more. A good that is not in the catalog, or that has no words there,
// goes by its key with spaces: "fried meat". Lowercased, because a kind with no counting
// noun falls back to its title-case display label ("Bread"), which reads wrong
// mid-sentence.
func goodNoun(kinds map[ItemKind]*ItemKindDef, kind ItemKind, qty int) string {
	noun := kinds[kind].InProse(kinds[kind].CountNoun(qty)) // CountNoun of a missing kind is ""
	if noun == "" {
		noun = strings.ReplaceAll(string(kind), "_", " ")
	}
	return noun
}

// countGood is one good with its count, "3 loaves of bread".
func countGood(kinds map[ItemKind]*ItemKindDef, kind ItemKind, qty int) string {
	return strconv.Itoa(qty) + " " + goodNoun(kinds, kind, qty)
}

// CountGood is countGood for the packages that read the durable record: the
// Magistrate's session (court).
func CountGood(kinds map[ItemKind]*ItemKindDef, kind ItemKind, qty int) string {
	return countGood(kinds, kind, qty)
}

// countedGoods is each of the goods with its count.
func countedGoods(kinds map[ItemKind]*ItemKindDef, goods []ItemKindQty) []string {
	parts := make([]string, 0, len(goods))
	for _, g := range goods {
		if g.Kind == "" || g.Qty <= 0 {
			continue
		}
		parts = append(parts, countGood(kinds, g.Kind, g.Qty))
	}
	return parts
}

// nameGoods is countedGoods for a text with a length limit: it names the first most
// goods, and "other goods" stands for the rest. With a most of 0 it says "goods".
func nameGoods(kinds map[ItemKind]*ItemKindDef, goods []ItemKindQty, most int) []string {
	parts := countedGoods(kinds, goods)
	switch {
	case len(parts) <= most:
		return parts
	case most <= 0:
		return []string{"goods"}
	default:
		return append(parts[:most], "other goods")
	}
}

// formatPayment is what one side gives, or offers to give: goods, coins, or both.
//
//	formatPayment(nil, 5, nil)                          → "5 coins"
//	formatPayment(kinds, 0, [{iron,1}])                 → "1 bar of iron"
//	formatPayment(kinds, 3, [{water,6}])                → "6 flasks of water and 3 coins"
//	formatPayment(kinds, 3, [{nail,5},{hammer,2}])      → "5 nails, 2 hammers, and 3 coins"
//
// kinds is the item catalog; a payment that can only be coins passes nil. "nothing"
// stands for an empty payment, which the intake gates reject.
func formatPayment(kinds map[ItemKind]*ItemKindDef, amount int, payItems []ItemKindQty) string {
	return formatPaymentNaming(kinds, amount, payItems, len(payItems))
}

// FormatPayment is formatPayment for the packages that show the action log: the talk
// panel (httpapi) and the narrative consolidation (cascade).
func FormatPayment(kinds map[ItemKind]*ItemKindDef, amount int, payItems []ItemKindQty) string {
	return formatPayment(kinds, amount, payItems)
}

// formatPaymentNaming is formatPayment that names at most most goods (nameGoods).
func formatPaymentNaming(kinds map[ItemKind]*ItemKindDef, amount int, payItems []ItemKindQty, most int) string {
	parts := nameGoods(kinds, payItems, most)
	if amount > 0 {
		parts = append(parts, coinsPhrase(amount))
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return joinWithAnd(parts)
}

// mostNamedGoods is the largest number of goods to name with which a text still fits, or
// 0 when it does not fit even with one. No list has more goods than MaxPayWithItemPayItems or
// MaxPayWithItemLines, so the first try names them all.
func mostNamedGoods(fits func(most int) bool) int {
	most := max(MaxPayWithItemPayItems, MaxPayWithItemLines)
	for most > 0 && !fits(most) {
		most--
	}
	return most
}

// payFactNoteRunes is how much the goods must leave room for behind them: the words, with
// what leads to them, the quote marks and the full stop.
const payFactNoteRunes = 40

// withTheWords leads to the payer's own words at the end of a fact:
//
//	Hannah Boggs paid me 5 coins for 1 bowl of stew, with the words "my thanks".
const withTheWords = ", with the words "

// quoteMarksAndStop is what a fact with words has around them: two quote marks and the
// full stop.
const quoteMarksAndStop = 3

// factWithWords is a remembered fact that ends with words a person chose: the sentence,
// lead, and the words in quote marks. The memory prompt calls these facts the true record
// (cascade.buildConsolidationPrompt), so the words must read as said, not as recorded
// (LLM-1450).
//
// The words are cut here, to what the sentence leaves of MaxSalientFactTextLen. A cut in
// NewSalientFact would take the closing quote mark.
func factWithWords(sentence, lead, words string) string {
	words = plainWords(words)
	room := MaxSalientFactTextLen - utf8.RuneCountInString(sentence+lead) - quoteMarksAndStop
	if words == "" || room <= 0 {
		return sentence + "."
	}
	return sentence + lead + `"` + capRunesMarked(words, room) + `".`
}

// fitPayFact is factWithWords for a deal, whose sentence names the goods. A cut in the
// words is marked and reads as one. A cut in the sentence loses what the deal was, so the
// sentence names fewer goods until it fits (LLM-1425: a lot of eight goods on each side
// does not).
func fitPayFact(lead, words string, sentence func(most int) string) string {
	ending := 1 // the full stop
	if n := utf8.RuneCountInString(plainWords(words)); n > 0 {
		ending = min(utf8.RuneCountInString(lead)+n+quoteMarksAndStop, payFactNoteRunes)
	}
	most := mostNamedGoods(func(most int) bool {
		return utf8.RuneCountInString(sentence(most)) <= MaxSalientFactTextLen-ending
	})
	return factWithWords(sentence(most), lead, words)
}

// fitGoodFact is a remembered fact about one good. good is the good in words, and it
// becomes "goods" when the whole fact would not fit in MaxSalientFactTextLen, so the fact
// is not cut in the middle. That takes a very long noun or very long names.
func fitGoodFact(good string, fact func(good string) string) string {
	if text := fact(good); fitsFact(text) {
		return text
	}
	return fact("goods")
}

// fitsFact reports whether NewSalientFact keeps the whole text.
func fitsFact(text string) bool {
	return utf8.RuneCountInString(text) <= MaxSalientFactTextLen
}
