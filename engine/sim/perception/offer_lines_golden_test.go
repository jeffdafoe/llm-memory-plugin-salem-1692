package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// offer_lines_golden_test.go — LLM-1316. A buyer's offer for several goods, as each
// side reads it. Modelled on the Inn on 2026-12-15: Hannah Boggs offers Josiah
// Thorne 52 coins for 5 flour and 2 meat.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "seller_weighs_offer_for_several_goods",
			summary: "LLM-1316: Josiah Thorne has Hannah Boggs's offer of 52 coins for 5 sacks of flour and 2 cuts of meat, and " +
				"holds enough of both. The golden pins one offer line that names BOTH goods, 'all together', with one offer id. " +
				"In the live case his line named the flour alone while her words named both, and he took the price for the flour.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return flourAndMeatOffer("josiah", nil)
			},
		},
		perceptionScenario{
			name: "seller_short_of_one_good_in_offer",
			summary: "The same offer when Josiah holds 3 sacks of flour and no meat. Accept refuses the offer as a whole, so the " +
				"golden pins that the line names each good he is short of and that he cannot hand over all of it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return flourAndMeatOffer("josiah", func(s *sim.Snapshot, _ *sim.PayLedgerEntry) {
					s.Actors["josiah"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"flour": 3, "nail": 9})
				})
			},
		},
		perceptionScenario{
			name: "buyer_waits_on_offer_for_several_goods",
			summary: "Hannah's side while the offer stands: one '## Offers you have standing' line with both goods, so she does " +
				"not offer for the meat again.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return flourAndMeatOffer("hannah", nil)
			},
		},
		perceptionScenario{
			name: "buyer_reads_counter_for_several_goods",
			summary: "Josiah countered at 60. The golden pins that the counter is for both goods, and that the line gives her the " +
				"lines to copy: an answer that names the flour alone would pay the whole price for the flour.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return flourAndMeatOffer("hannah", func(s *sim.Snapshot, e *sim.PayLedgerEntry) {
					e.State, e.CounterAmount, e.ResolvedAt = sim.PayLedgerStateCountered, 60, s.PublishedAt.Add(-30*time.Second)
				})
			},
		},
		perceptionScenario{
			name: "buyer_settled_offer_for_several_goods",
			summary: "Josiah accepted. The golden pins Hannah's side: the warrant line and the settled line both name the flour and " +
				"the meat, say all of it is in her pack, and tell her not to offer for any of it again. In the live case her next " +
				"prompt showed no meat, and she paid 12 coins more for it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, id, _ := flourAndMeatOffer("hannah", func(s *sim.Snapshot, e *sim.PayLedgerEntry) {
					e.State, e.ResolvedAt = sim.PayLedgerStateAccepted, s.PublishedAt.Add(-30*time.Second)
					s.Actors["hannah"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"flour": 5, "meat": 2})
					s.Actors["hannah"].Coins = 28
				})
				e := snap.PayLedger[18416]
				return snap, id, []sim.WarrantMeta{{TriggerActorID: "josiah", Reason: sim.PayResolvedWarrantReason{
					LedgerID: e.ID, Seller: "josiah", Amount: e.Amount, Lines: e.Lines, TerminalState: sim.PayTerminalStateAccepted, ResolvedEventID: 5,
				}}}
			},
		},
	)
}

// flourAndMeatOffer is the pair in conversation at the Inn with Hannah's offer on
// the ledger, seen by subject. change edits the snapshot and the offer.
func flourAndMeatOffer(subject sim.ActorID, change func(*sim.Snapshot, *sim.PayLedgerEntry)) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		inn      = sim.StructureID("inn")
		huddleID = sim.HuddleID("inn_huddle")
	)
	now := 842 // 14:02
	published := time.Date(2026, 12, 15, 14, 2, 30, 0, time.UTC)
	person := func(name, role string, coins int, inv map[sim.ItemKind]int, knows string) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind: sim.KindNPCStateful, DisplayName: name, Role: role, State: sim.StateIdle, Pos: sim.TilePos{X: -90, Y: -126},
			InsideStructureID: inn, CurrentHuddleID: huddleID, Coins: coins, Needs: map[sim.NeedKey]int{}, Goods: sim.GoodsOf(inv),
			Acquaintances: map[string]sim.Acquaintance{knows: {}},
		}
	}
	good := func(kind sim.ItemKind, singular, plural string) *sim.ItemKindDef {
		return &sim.ItemKindDef{Name: kind, DisplayLabel: plural, DisplayLabelSingular: singular, DisplayLabelPlural: plural,
			Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}}
	}
	offer := &sim.PayLedgerEntry{
		ID: 18416, BuyerID: "hannah", SellerID: "josiah", Amount: 52, HuddleID: huddleID, State: sim.PayLedgerStatePending,
		Lines:     []sim.QuoteLine{{ItemKind: "flour", Qty: 5}, {ItemKind: "meat", Qty: 2}},
		ExpiresAt: published.Add(3 * time.Minute),
	}
	snap := &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &now,
		Assets:           emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"hannah": person("Hannah Boggs", "innkeeper", 80, map[sim.ItemKind]int{}, "Josiah Thorne"),
			"josiah": person("Josiah Thorne", "storekeeper", 40, map[sim.ItemKind]int{"flour": 20, "meat": 6, "nail": 9}, "Hannah Boggs"),
		},
		PayLedger:  map[sim.LedgerID]*sim.PayLedgerEntry{18416: offer},
		Structures: map[sim.StructureID]*sim.Structure{inn: plainStructure(inn, "Inn")},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			huddleID: {ID: huddleID, Members: map[sim.ActorID]struct{}{"hannah": {}, "josiah": {}}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"flour": good("flour", "sack of flour", "sacks of flour"),
			"meat":  good("meat", "cut of meat", "cuts of meat"),
			"nail":  good("nail", "nail", "nails"),
		},
	}
	if change != nil {
		change(snap, offer)
	}
	return snap, subject, nil
}

// TestGoldensOfferLineNamesEveryGood is the rule the live loss broke: wherever an
// offer for several goods is in front of someone who must act on it, the prompt
// names every good in it.
func TestGoldensOfferLineNamesEveryGood(t *testing.T) {
	checked := 0
	for _, sc := range perceptionScenarios {
		snap, actorID, _ := sc.build()
		var out string
		for _, e := range snap.PayLedger {
			if e == nil || len(e.Lines) < 2 || e.State != sim.PayLedgerStatePending || (e.BuyerID != actorID && e.SellerID != actorID) {
				continue
			}
			if out == "" {
				out = renderScenario(sc)
			}
			checked++
			if goods := formatQuoteLines(e.Lines, buildItemNouns(snap)); !strings.Contains(out, goods) {
				t.Errorf("scenario %q: offer %d is for %q, and the prompt does not say so", sc.name, e.ID, goods)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no scenario has a pending offer for several goods")
	}
}

// TestOfferForSeveralGoods_BuyCuesKnowIt: the cues that ask "have I an offer out
// for this?" find each good of the offer, and no other.
func TestOfferForSeveralGoods_BuyCuesKnowIt(t *testing.T) {
	snap, _, _ := flourAndMeatOffer("hannah", nil)
	for kind, want := range map[sim.ItemKind]bool{"flour": true, "meat": true, "nail": false} {
		if got := hasPendingOfferTo(snap, "hannah", "josiah", kind); got != want {
			t.Errorf("pending offer for %s = %v, want %v", kind, got, want)
		}
	}
	e := snap.PayLedger[18416]
	e.State, e.ResolvedAt = sim.PayLedgerStateDeclined, snap.PublishedAt
	again := *e
	again.ID = 18417
	snap.PayLedger[18417] = &again
	for kind, want := range map[sim.ItemKind]copresentBuyBlock{"meat": copresentBuyBlockedTerms, "nail": copresentBuyOK} {
		if got := coPresentBuyStandoff(snap, "hannah", "josiah", "inn_huddle", kind); got != want {
			t.Errorf("standoff over %s = %v, want %v", kind, got, want)
		}
	}
}

// TestOfferWorth_SeveralGoods: a barter payment is weighed against all the goods
// asked for, and one good with no known worth leaves the offer unjudged.
func TestOfferWorth_SeveralGoods(t *testing.T) {
	snap, _, _ := flourAndMeatOffer("josiah", nil)
	snap.Recipes = map[sim.ItemKind]*sim.ItemRecipe{
		"flour": {OutputItem: "flour", WholesalePrice: 8}, "meat": {OutputItem: "meat", WholesalePrice: 6}, "nail": {OutputItem: "nail", WholesalePrice: 1},
	}
	offer := sim.PayOfferWarrantReason{LedgerID: 1, Buyer: "hannah", Lines: snap.PayLedger[18416].Lines} // worth 52
	for _, tc := range []struct {
		coins, nails int
		want         offerWorth
	}{{42, 10, offerWorthFair}, {30, 10, offerWorthThin}, {10, 10, offerWorthShort}} {
		offer.Amount, offer.PayItems = tc.coins, []sim.ItemKindQty{{Kind: "nail", Qty: tc.nails}}
		if got := offerWorthOf(snap, "josiah", offer); got != tc.want {
			t.Errorf("%d coins and %d nails = %v, want %v", tc.coins, tc.nails, got, tc.want)
		}
	}
	delete(snap.Recipes, "meat")
	if got := offerWorthOf(snap, "josiah", offer); got != offerWorthUnknown {
		t.Errorf("with meat unpriced = %v, want unknown", got)
	}
}

// TestOfferLines_ForTwoPeople: a group's offer says the goods are for each of them,
// on both sides, and the counter asks for the same people again.
func TestOfferLines_ForTwoPeople(t *testing.T) {
	const each = "5 sacks of flour and 2 cuts of meat for each of 2 people"
	for _, subject := range []sim.ActorID{"josiah", "hannah"} {
		snap, id, _ := flourAndMeatOffer(subject, func(_ *sim.Snapshot, e *sim.PayLedgerEntry) { e.ConsumerIDs = []sim.ActorID{"hannah", "anne"} })
		if out := combinedPrompt(Render(Build(snap, id, nil), DefaultRenderConfig())); !strings.Contains(out, each) {
			t.Errorf("%s's prompt lacks %q", subject, each)
		}
	}
	snap, id, _ := flourAndMeatOffer("hannah", func(s *sim.Snapshot, e *sim.PayLedgerEntry) {
		e.ConsumerIDs = []sim.ActorID{"hannah", "anne"}
		e.State, e.CounterAmount, e.ResolvedAt = sim.PayLedgerStateCountered, 60, s.PublishedAt
	})
	out := combinedPrompt(Render(Build(snap, id, nil), DefaultRenderConfig()))
	if !strings.Contains(out, each) || !strings.Contains(out, "Name the same consumers too.") {
		t.Errorf("the counter does not carry the group:\n%s", out)
	}
}
