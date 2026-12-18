package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1386: with live pricing, a wares line that would say nothing but its
// village price and "unsold" joins one grouped line at the end of the list; a
// steady good gets no movement words; an unsold good with more to say keeps its
// own line and the short unsold words.

func renderWares(items ...TradeValueItem) string {
	var b strings.Builder
	renderTradeValue(&b, &TradeValueView{Items: items})
	return b.String()
}

func TestWaresUnsoldGoodsShareOneLine(t *testing.T) {
	got := renderWares(
		TradeValueItem{ItemLabel: "Belt", Low: 2, High: 4, VillageUnit: 3, Movement: sim.MarketMovementUnsold},
		TradeValueItem{ItemLabel: "Bread", Low: 1, High: 2, VillageUnit: 2, Movement: sim.MarketMovementSlow, RecentUnit: 3},
		TradeValueItem{ItemLabel: "Boots", Low: 6, High: 10, VillageUnit: 8, Movement: sim.MarketMovementUnsold},
		TradeValueItem{ItemLabel: "Cloak", Low: 7, High: 12, VillageUnit: 9, Movement: sim.MarketMovementUnsold, PaidUnit: 7},
		TradeValueItem{ItemLabel: "Wool", Low: 1, High: 3, VillageUnit: 2, Movement: sim.MarketMovementSteady},
		TradeValueItem{ItemLabel: "Witch bottle", Low: 1, High: 1, VillageUnit: 1, Movement: sim.MarketMovementUnsold},
	)
	for _, want := range []string{
		"- Bread: the village price is about 2 coins each, and few are buying; of late you have sold for about 3 coins each.\n",
		// A paid clause keeps the cloak on its own line, with the short words.
		"- Cloak: the village price is about 9 coins each, and stock on offer has sat unsold this past while; you have lately paid about 7 coins each for it.\n",
		// Steady says nothing about movement.
		"- Wool: the village price is about 2 coins each.\n",
		// The grouped line closes the list, in list order, singular coin kept.
		"- These have sat unsold this past while. The village price is about: Belt 3 coins each, Boots 8 coins each, Witch bottle 1 coin each.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}
	for _, gone := range []string{"- Belt:", "- Boots:", "- Witch bottle:", "what is for sale has sat unsold", "steadily"} {
		if strings.Contains(got, gone) {
			t.Errorf("%q should not be in:\n%s", gone, got)
		}
	}
	if !strings.HasSuffix(strings.TrimRight(got, "\n"), "Witch bottle 1 coin each.") {
		t.Errorf("the grouped line should close the list:\n%s", got)
	}
}

func TestWaresAllUnsoldIsOneLine(t *testing.T) {
	got := renderWares(
		TradeValueItem{ItemLabel: "Belt", Low: 2, High: 4, VillageUnit: 3, Movement: sim.MarketMovementUnsold},
		TradeValueItem{ItemLabel: "Boots", Low: 6, High: 10, VillageUnit: 8, Movement: sim.MarketMovementUnsold},
	)
	want := "## What your wares fetch\n" +
		"What your wares fetch in coin — use it to set a fair price or weigh a trade:\n" +
		"- These have sat unsold this past while. The village price is about: Belt 3 coins each, Boots 8 coins each.\n" +
		"\n" // the blank line that closes the section
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWaresNoUnsoldNoGroupedLine(t *testing.T) {
	got := renderWares(
		TradeValueItem{ItemLabel: "Nail", Low: 1, High: 2, VillageUnit: 2, Movement: sim.MarketMovementSnappedUp},
		// Pricing off or not yet priced: no village price, so "unsold" can't apply.
		TradeValueItem{ItemLabel: "Belt", Low: 2, High: 4, Movement: sim.MarketMovementUnsold},
	)
	if strings.Contains(got, "These have sat unsold") {
		t.Errorf("no grouped line expected:\n%s", got)
	}
	for _, want := range []string{
		"- Nail: the village price is about 2 coins each, and folk snap up all there is.\n",
		"- Belt: 2 to 4 coins each.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}
}

// A lone unsold good keeps its own line rather than a list of one.
func TestWaresOneUnsoldKeepsItsOwnLine(t *testing.T) {
	got := renderWares(
		TradeValueItem{ItemLabel: "Belt", Low: 2, High: 4, VillageUnit: 3, Movement: sim.MarketMovementUnsold},
		TradeValueItem{ItemLabel: "Nail", Low: 1, High: 2, VillageUnit: 2, Movement: sim.MarketMovementSlow},
	)
	if want := "- Belt: the village price is about 3 coins each, and stock on offer has sat unsold this past while.\n"; !strings.Contains(got, want) {
		t.Errorf("want %q in:\n%s", want, got)
	}
	if strings.Contains(got, "These have sat unsold") {
		t.Errorf("a list of one:\n%s", got)
	}
}
