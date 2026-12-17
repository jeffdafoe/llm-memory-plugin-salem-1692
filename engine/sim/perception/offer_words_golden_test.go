package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// offer_words_golden_test.go — LLM-1371. The seller reads which goods a buyer's
// words named and the offer does not carry. Modelled on the Tavern on 2026-12-16:
// Josiah Thorne said "twenty-eight the lot — three shovels and the pair of
// stockings" on an offer for the shovels alone, and Lewis Walker took the 28 coins
// and kept the stockings.

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "wright_weighs_offer_whose_words_name_another_good",
		summary: "LLM-1371: Lewis Walker has Josiah Thorne's offer of 28 coins for 3 shovels, whose words also named the pair " +
			"of stockings. The golden pins that the offer line says so, and that the close of the section tells him how to sell " +
			"both together. In the live case the line held only the shovels, and Josiah paid 4 coins for stockings he never got.",
		build: shovelsAndStockingsOffer,
	})
}

func shovelsAndStockingsOffer() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		tavern   = sim.StructureID("tavern")
		huddleID = sim.HuddleID("tavern_huddle")
	)
	now := 1127 // 18:47
	published := time.Date(2026, 12, 16, 23, 47, 24, 0, time.UTC)
	person := func(name, role string, coins int, inv map[sim.ItemKind]int, knows string) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind: sim.KindNPCStateful, DisplayName: name, Role: role, State: sim.StateIdle, Pos: sim.TilePos{X: 10, Y: 10},
			InsideStructureID: tavern, CurrentHuddleID: huddleID, Coins: coins, Needs: map[sim.NeedKey]int{}, Inventory: inv,
			Acquaintances: map[string]sim.Acquaintance{knows: {}},
		}
	}
	good := func(kind sim.ItemKind, label, singular, plural string) *sim.ItemKindDef {
		return &sim.ItemKindDef{Name: kind, DisplayLabel: label, DisplayLabelSingular: singular, DisplayLabelPlural: plural,
			Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}}
	}
	snap := &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &now,
		Assets:           emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"lewis":  person("Lewis Walker", "wright", 24, map[sim.ItemKind]int{"shovel": 3, "stockings": 2}, "Josiah Thorne"),
			"josiah": person("Josiah Thorne", "storekeeper", 90, map[sim.ItemKind]int{"stockings": 5}, "Lewis Walker"),
		},
		PayLedger: map[sim.LedgerID]*sim.PayLedgerEntry{18574: {
			ID: 18574, BuyerID: "josiah", SellerID: "lewis", ItemKind: "shovel", Qty: 3, Amount: 28, HuddleID: huddleID,
			AlsoSpokenOf: []string{"pair of stockings"},
			State:        sim.PayLedgerStatePending,
			ExpiresAt:    published.Add(3 * time.Minute),
		}},
		Structures: map[sim.StructureID]*sim.Structure{tavern: plainStructure(tavern, "Tavern")},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			huddleID: {ID: huddleID, Members: map[sim.ActorID]struct{}{"lewis": {}, "josiah": {}}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"shovel":    good("shovel", "Shovel", "shovel", "shovels"),
			"stockings": good("stockings", "Stockings", "pair of stockings", "pairs of stockings"),
		},
	}
	return snap, "lewis", nil
}

// TestGoldensOfferLineNamesGoodsOnlySpokenOf: a pending offer's line says which
// goods the words named beside it when there are some, and says nothing when the
// words and the offer agree.
func TestGoldensOfferLineNamesGoodsOnlySpokenOf(t *testing.T) {
	with, without := 0, 0
	for _, sc := range perceptionScenarios {
		snap, actorID, _ := sc.build()
		var named []string
		offers := 0
		for _, e := range snap.PayLedger {
			if e == nil || e.IsGift || e.State != sim.PayLedgerStatePending || e.SellerID != actorID {
				continue
			}
			offers++
			named = append(named, e.AlsoSpokenOf...)
		}
		if offers == 0 {
			continue
		}
		out := renderScenario(sc)
		if len(named) == 0 {
			without++
			if strings.Contains(out, "which this offer does not cover") {
				t.Errorf("scenario %q: the words and the offers agree, and the prompt says they do not", sc.name)
			}
			continue
		}
		with++
		for _, g := range named {
			if !strings.Contains(out, "their words also named the "+g) {
				t.Errorf("scenario %q: the buyer spoke of %q beside his offer, and the prompt does not say so", sc.name, g)
			}
		}
	}
	if with == 0 || without == 0 {
		t.Fatalf("scenarios with named goods %d, without %d: need both", with, without)
	}
}

func TestAlsoSpokenOfPhrase(t *testing.T) {
	for _, tc := range []struct {
		goods []string
		want  string
	}{
		{nil, ""},
		{[]string{"water"}, " — their words also named the water, which this offer does not cover"},
		{[]string{"ale", "bread", "stew"}, " — their words also named the ale, the bread and the stew, which this offer does not cover"},
	} {
		if got := alsoSpokenOfPhrase(tc.goods); got != tc.want {
			t.Errorf("alsoSpokenOfPhrase(%q) = %q, want %q", tc.goods, got, tc.want)
		}
	}
}
