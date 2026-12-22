package perception

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// payment_words_golden_test.go — LLM-1425. The villager's own trail named goods by the raw
// key ("You paid Josiah Thorne 1 iron for 5x flour"), beside cues that said "1 bar of
// iron". TestGoldensOfferAndOrderLinesUseCountNouns reads the trail of every scenario, and
// this one has the payments for it to find.

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "trail_names_paid_goods_in_words",
		summary: "LLM-1425: Joseph Scott has just paid with coins, with a good, and with goods and coins, and has given a " +
			"gift. The golden pins that '## What you've recently done' names the goods on both sides of each deal in the " +
			"catalog's words, and that a payment for no goods reads as it did.",
		build: trailOfPayments,
	})
}

func trailOfPayments() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, joseph, _ := flourAndWaterGift(sim.PayTerminalStateAccepted)
	snap.PayLedger = nil
	snap.ItemKinds["iron"] = &sim.ItemKindDef{Name: "iron", DisplayLabel: "bar iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron",
		Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}}
	paid := func(ago time.Duration, coins int, with []sim.ItemKindQty, text string, bought ...sim.ItemKindQty) sim.ActionLogEntry {
		return sim.ActionLogEntry{ActorID: joseph, OccurredAt: snap.PublishedAt.Add(-ago), ActionType: sim.ActionTypePaid,
			CounterpartyName: "Lewis Walker", Amount: coins, PayItems: with, Text: text, Bought: bought}
	}
	snap.ActionLog = []sim.ActionLogEntry{
		paid(25*time.Minute, 4, nil, "a night's lodging"),
		paid(20*time.Minute, 52, nil, "5x flour", sim.ItemKindQty{Kind: "flour", Qty: 5}),
		paid(15*time.Minute, 0, []sim.ItemKindQty{{Kind: "iron", Qty: 1}}, "water", sim.ItemKindQty{Kind: "water", Qty: 1}),
		paid(10*time.Minute, 3, []sim.ItemKindQty{{Kind: "iron", Qty: 2}}, "flour, 2x water", sim.ItemKindQty{Kind: "flour", Qty: 1}, sim.ItemKindQty{Kind: "water", Qty: 2}),
		{ActorID: joseph, OccurredAt: snap.PublishedAt.Add(-5 * time.Minute), ActionType: sim.ActionTypePaid, CounterpartyName: "Lewis Walker",
			IsGift: true, PayItems: []sim.ItemKindQty{{Kind: "water", Qty: 2}}},
	}
	return snap, joseph, nil
}

// The trail takes the words from the catalog of the snapshot; the entry keeps its text.
func TestBuildSelfActions_GoodsBoughtInWords(t *testing.T) {
	snap, joseph, _ := trailOfPayments()
	var got []string
	for _, a := range buildSelfActions(snap, joseph, snap.Actors[joseph]) {
		got = append(got, a.Text)
	}
	want := []string{"", "1 sack of flour and 2 flasks of water", "1 flask of water", "5 sacks of flour", "a night's lodging"}
	if len(got) != len(want) {
		t.Fatalf("trail = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d is for %q, want %q", i, got[i], want[i])
		}
	}
	if snap.ActionLog[1].Text != "5x flour" {
		t.Errorf("the entry's own text changed to %q", snap.ActionLog[1].Text)
	}
}
