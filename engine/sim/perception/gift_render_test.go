package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// gift_render_test.go — LLM-138. Renders the three gift sections so the exact
// model-facing copy is asserted (and visible via -v).

func giftGoods(item sim.ItemKind, qty int) []sim.ItemKindQty {
	return []sim.ItemKindQty{{Kind: item, Qty: qty}}
}

func TestRenderGiftsForMe_RecipientCue(t *testing.T) {
	var b strings.Builder
	renderGiftsForMe(&b, []GiftOfferView{
		{LedgerID: 17, GiverName: "Ezekiel Crane", Goods: giftGoods("blueberries", 3)},
	}, nil)
	out := b.String()
	t.Logf("\n%s", out)
	for _, want := range []string{
		"## Gifts offered to you",
		"Ezekiel Crane offers to give you 3 blueberries, free (offer id 17).",
		"call accept_gift with the offer id as ledger_id",
		"decline_gift",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("recipient gift cue missing %q\n%s", want, out)
		}
	}
}

func TestRenderGiftsFromMe_GiverStanding(t *testing.T) {
	var b strings.Builder
	renderGiftsFromMe(&b, []StandingGiftView{
		{LedgerID: 17, RecipientName: "Lewis Walker", Goods: giftGoods("blueberries", 3)},
	}, nil)
	out := b.String()
	t.Logf("\n%s", out)
	for _, want := range []string{
		"## Gifts you have offered",
		"You have offered 3 blueberries to Lewis Walker as a gift — they have yet to answer (offer id 17).",
		"withdraw_pay recalls it",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("giver standing gift cue missing %q\n%s", want, out)
		}
	}
}

func TestRenderSettledGiftsFromMe_GiverResolution(t *testing.T) {
	var b strings.Builder
	renderSettledGiftsFromMe(&b, []SettledGiftView{
		{LedgerID: 17, RecipientName: "Lewis Walker", Goods: giftGoods("blueberries", 3), State: sim.PayTerminalStateAccepted},
		{LedgerID: 18, RecipientName: "Prudence Ward", Goods: giftGoods("bread", 1), State: sim.PayTerminalStateDeclined},
	}, nil)
	out := b.String()
	t.Logf("\n%s", out)
	for _, want := range []string{
		"## How your gift offers ended",
		"1. Lewis Walker took your gift of 3 blueberries — it is already handed over.\n",
		"2. Prudence Ward turned down your gift of 1 bread — nothing changed hands.\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("giver resolution gift cue missing %q\n%s", want, out)
		}
	}
}

// TestGiftSections_ContentGated: each section renders nothing for an empty view.
func TestGiftSections_ContentGated(t *testing.T) {
	var b strings.Builder
	renderGiftsForMe(&b, nil, nil)
	renderGiftsFromMe(&b, nil, nil)
	renderSettledGiftsFromMe(&b, nil, nil)
	if b.Len() != 0 {
		t.Errorf("gift sections should content-gate to empty, got:\n%s", b.String())
	}
}
