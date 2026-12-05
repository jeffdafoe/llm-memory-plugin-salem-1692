package sim

import "fmt"

// saleGoodsPhrase names what a sale is for, as the player's talk log reads it:
// "a horn lantern", "3 bowls of stew", "a horn lantern and a tallow candle"
// (LLM-1206). lines are a bundle's goods; without any, the one kind and qty are
// used. It is "" when there is no bought good (a gift).
func saleGoodsPhrase(w *World, kind ItemKind, qty int, lines []QuoteLine) string {
	if len(lines) == 0 {
		if kind == "" {
			return ""
		}
		lines = []QuoteLine{{ItemKind: kind, Qty: qty}}
	}
	parts := make([]string, 0, len(lines))
	for _, l := range lines {
		parts = append(parts, saleGoodPhrase(w, l.ItemKind, l.Qty))
	}
	return joinWithAnd(parts)
}

func saleGoodPhrase(w *World, kind ItemKind, qty int) string {
	if qty > 1 {
		return fmt.Sprintf("%d %s", qty, giftItemLabel(w, kind, qty))
	}
	noun := giftItemLabel(w, kind, 1)
	// A good with one form for both counts ("fried meat", "sage") takes no article.
	if noun == giftItemLabel(w, kind, 2) {
		return noun
	}
	return WithIndefiniteArticle(noun)
}
