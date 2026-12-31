package perception

import (
	"fmt"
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
			Kind: sim.KindNPCStateful, DisplayName: name, Role: role, State: sim.StateIdle, Pos: sim.TilePos{X: -90, Y: -126},
			InsideStructureID: tavern, CurrentHuddleID: huddleID, Coins: coins, Needs: map[sim.NeedKey]int{}, Goods: sim.GoodsOf(inv),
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

// offerRow returns the prompt line that asks for an answer to offer id.
func offerRow(prompt string, id sim.LedgerID) string {
	for _, l := range strings.Split(prompt, "\n") {
		if strings.Contains(l, " offers ") && strings.Contains(l, fmt.Sprintf("(offer id %d)", id)) {
			return l
		}
	}
	return ""
}

// TestGoldensOfferLineNamesGoodsOnlySpokenOf: in every scenario, the row of each
// offer a seller weighs ends with the goods only the words named, and an offer
// whose words agree says nothing of the kind.
func TestGoldensOfferLineNamesGoodsOnlySpokenOf(t *testing.T) {
	with, without := 0, 0
	for _, sc := range perceptionScenarios {
		snap, actorID, _ := sc.build()
		var out string
		for _, e := range snap.PayLedger {
			if e == nil || e.IsGift || e.State != sim.PayLedgerStatePending || e.SellerID != actorID {
				continue
			}
			if out == "" {
				out = renderScenario(sc)
			}
			row := offerRow(out, e.ID)
			if row == "" {
				t.Errorf("scenario %q: no row for offer %d", sc.name, e.ID)
				continue
			}
			want := alsoSpokenOfPhrase(e.AlsoSpokenOf)
			if want == "" {
				without++
				if strings.Contains(row, "their words also named") {
					t.Errorf("scenario %q: offer %d's words agree with it, and its row says they do not: %s", sc.name, e.ID, row)
				}
				continue
			}
			with++
			if !strings.HasSuffix(row, want) {
				t.Errorf("scenario %q: offer %d's row = %q, want it to end %q", sc.name, e.ID, row, want)
			}
		}
	}
	if with == 0 || without == 0 {
		t.Fatalf("offers with named goods %d, without %d: need both", with, without)
	}
}

// TestOfferWords_EachOfferItsOwn: of two waiting offers only the one whose words
// went past it carries the note, and the close of the prompt points at sell only
// for a seller who has such an offer and may call sell.
func TestOfferWords_EachOfferItsOwn(t *testing.T) {
	const lot = "or with sell, if the other goods their words named should go in the same deal"
	prompt := func(change func(*sim.Snapshot)) string {
		snap, id, _ := shovelsAndStockingsOffer()
		snap.PayLedger[18575] = &sim.PayLedgerEntry{ID: 18575, BuyerID: "josiah", SellerID: "lewis", ItemKind: "stockings", Qty: 1,
			Amount: 4, HuddleID: "tavern_huddle", State: sim.PayLedgerStatePending, ExpiresAt: snap.PublishedAt.Add(time.Minute)}
		if change != nil {
			change(snap)
		}
		return combinedPrompt(Render(Build(snap, id, nil), DefaultRenderConfig()))
	}

	out := prompt(nil)
	if got, want := offerRow(out, 18574), "1. Josiah Thorne offers 28 coins for 3 shovels to keep (offer id 18574) — their words also named the pair of stockings, which this offer does not cover"; got != want {
		t.Errorf("row = %q, want %q", got, want)
	}
	if got, want := offerRow(out, 18575), "2. Josiah Thorne offers 4 coins for 1 pair of stockings to keep (offer id 18575)"; got != want {
		t.Errorf("row = %q, want %q", got, want)
	}
	if !strings.Contains(out, lot) {
		t.Error("the close does not name sell, so it sends him back to the offer as it stands")
	}
	if out := prompt(func(s *sim.Snapshot) { s.PayLedger[18574].AlsoSpokenOf = nil }); strings.Contains(out, lot) {
		t.Error("the close names sell for offers whose words agree with them")
	}
	// Alone, he has no sell (CanOfferLot): the fact stands, the pointer goes.
	out = prompt(func(s *sim.Snapshot) {
		s.Actors["lewis"].CurrentHuddleID = ""
		s.Huddles = nil
	})
	if !strings.Contains(offerRow(out, 18574), "their words also named the pair of stockings") || strings.Contains(out, lot) {
		t.Errorf("want the fact without the sell pointer for a seller who cannot call it:\n%s", out)
	}
	// Josiah has left and John is here: sell is open, but not to the man who offered.
	out = prompt(func(s *sim.Snapshot) {
		john := *s.Actors["josiah"]
		john.DisplayName = "John Ellis"
		s.Actors["john"] = &john
		s.Actors["josiah"].CurrentHuddleID = ""
		s.Huddles["tavern_huddle"].Members = map[sim.ActorID]struct{}{"lewis": {}, "john": {}}
	})
	if !strings.Contains(out, offerLotPointer) {
		t.Fatalf("fixture: sell is not open to Lewis:\n%s", out)
	}
	if !strings.Contains(offerRow(out, 18574), "their words also named the pair of stockings") || strings.Contains(out, lot) {
		t.Errorf("want the fact without the sell pointer when the buyer has left the conversation:\n%s", out)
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
