package sim

import "testing"

// LLM-1206: the player's talk log read "8 coins for horn_lantern and
// tallow_candle".
func TestSaleGoodsPhrase(t *testing.T) {
	w := &World{ItemKinds: map[ItemKind]*ItemKindDef{
		"horn_lantern":  {DisplayLabel: "Horn lantern", DisplayLabelSingular: "horn lantern", DisplayLabelPlural: "horn lanterns"},
		"tallow_candle": {DisplayLabel: "Tallow candle", DisplayLabelSingular: "tallow candle", DisplayLabelPlural: "tallow candles"},
		"stew":          {DisplayLabel: "Stew", DisplayLabelSingular: "bowl of stew", DisplayLabelPlural: "bowls of stew"},
		"axe":           {DisplayLabel: "Axe", DisplayLabelSingular: "axe", DisplayLabelPlural: "axes"},
		"fried_meat":    {DisplayLabel: "Fried Meat", DisplayLabelSingular: "fried meat", DisplayLabelPlural: "fried meat"},
		"sage":          {DisplayLabel: "Sage"},
	}}
	cases := []struct {
		name  string
		kind  ItemKind
		qty   int
		lines []QuoteLine
		want  string
	}{
		{"one good", "horn_lantern", 1, nil, "a horn lantern"},
		{"vowel", "axe", 1, nil, "an axe"},
		{"several", "stew", 3, nil, "3 bowls of stew"},
		{"one form for both counts", "fried_meat", 1, nil, "fried meat"},
		{"no counting noun", "sage", 1, nil, "sage"},
		{"no counting noun, several", "sage", 2, nil, "2 sage"},
		{"the live bundle", "", 0, []QuoteLine{{"horn_lantern", 1}, {"tallow_candle", 1}}, "a horn lantern and a tallow candle"},
		{"bundle of three", "", 0, []QuoteLine{{"stew", 2}, {"axe", 1}, {"fried_meat", 1}}, "2 bowls of stew, an axe, and fried meat"},
		{"gift", "", 0, nil, ""},
	}
	for _, c := range cases {
		if got := saleGoodsPhrase(w, c.kind, c.qty, c.lines); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
