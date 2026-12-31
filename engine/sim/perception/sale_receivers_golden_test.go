package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// sale_receivers_golden_test.go — LLM-1520, the Tavern on 2026-12-23. Jefferey asked
// for water and Master Whitcombe paid for it. The payer and the seller each read who
// has the water, so neither tells Jefferey that he holds a cup he never got.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name:    "payer_after_buying_for_another",
			summary: "LLM-1520: Whitcombe's turn just after he paid for Jefferey's water. The settled line says that Jefferey had it, not that it is in Whitcombe's pack.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return waterForJefferey(), "whitcombe", nil
			},
		},
		perceptionScenario{
			name:    "seller_after_one_bought_for_another",
			summary: "LLM-1520: John's turn just after Whitcombe took his quote. The sale line says that the water was for Jefferey.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return waterForJefferey(), "john", []sim.WarrantMeta{{
					TriggerActorID: "whitcombe",
					Reason: sim.ServeHandoverWarrantReason{
						LedgerID: 19274, Buyer: "whitcombe", ItemKind: "water", Qty: 1, Amount: 1,
						ConsumeNow: true, ConsumerIDs: []sim.ActorID{"jefferey"}, ResolvedEventID: 9,
					},
					SourceEventID: 9,
				}}
			},
		},
		perceptionScenario{
			name:    "seller_offered_coin_for_another",
			summary: "LLM-1520: Whitcombe made an offer of his own for Jefferey's water. John reads who it is for before he answers.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := waterForJefferey()
				e := snap.PayLedger[19274]
				e.State, e.ResolvedAt = sim.PayLedgerStatePending, time.Time{}
				return snap, "john", nil
			},
		},
	)
}

// waterForJefferey is the Tavern with the three of them, and the sale just settled.
func waterForJefferey() *sim.Snapshot {
	const tavern = sim.StructureID("tavern")
	now := 17*60 + 41
	at := time.Date(2026, 12, 23, 22, 41, 46, 0, time.UTC)
	knows := func(names ...string) map[string]sim.Acquaintance {
		out := map[string]sim.Acquaintance{}
		for _, n := range names {
			out[n] = sim.Acquaintance{}
		}
		return out
	}
	return &sim.Snapshot{
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"john": {
				Kind: sim.KindNPCStateful, DisplayName: "John Ellis", Role: "tavernkeeper", State: sim.StateIdle,
				InsideStructureID: tavern, WorkStructureID: tavern, CurrentHuddleID: "h1", Coins: 236,
				Needs: map[sim.NeedKey]int{}, Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 19}),
				Acquaintances: knows("Master Whitcombe", "Jefferey"),
			},
			"whitcombe": {
				Kind: sim.KindNPCShared, DisplayName: "Master Whitcombe", Role: "carter", State: sim.StateIdle,
				InsideStructureID: tavern, CurrentHuddleID: "h1", Coins: 4,
				Needs: map[sim.NeedKey]int{}, Goods: sim.GoodsOf(map[sim.ItemKind]int{"journeycake": 1}),
				Acquaintances: knows("John Ellis", "Jefferey"),
			},
			"jefferey": {
				Kind: sim.KindPC, DisplayName: "Jefferey", InsideStructureID: tavern, CurrentHuddleID: "h1",
				Needs: map[sim.NeedKey]int{},
			},
		},
		Quotes: map[sim.QuoteID]*sim.SceneQuote{},
		PayLedger: map[sim.LedgerID]*sim.PayLedgerEntry{
			19274: {
				ID: 19274, BuyerID: "whitcombe", SellerID: "john", ItemKind: "water", Qty: 1, Amount: 1,
				ConsumeNow: true, ConsumerIDs: []sim.ActorID{"jefferey"}, State: sim.PayLedgerStateAccepted,
				HuddleID: "h1", CreatedAt: at.Add(-time.Second), ResolvedAt: at.Add(-time.Second), ExpiresAt: at.Add(3 * time.Minute),
			},
		},
		Scenes: map[sim.SceneID]*sim.Scene{},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{"john": {}, "whitcombe": {}, "jefferey": {}}},
		},
		Structures:  map[sim.StructureID]*sim.Structure{tavern: plainStructure(tavern, "Tavern")},
		PublishedAt: at,
	}
}

// The seller reads the receiver by name, on the sale and on an offer.
func TestSellerReadsWhoItIsFor(t *testing.T) {
	seen := 0
	for _, sc := range perceptionScenarios {
		if sc.name != "seller_after_one_bought_for_another" && sc.name != "seller_offered_coin_for_another" {
			continue
		}
		seen++
		if got := renderScenario(sc); !strings.Contains(got, "1 water for Jefferey") {
			t.Errorf("%s does not say that the water is for Jefferey:\n%s", sc.name, got)
		}
	}
	if seen != 2 {
		t.Fatalf("found %d of the 2 scenes", seen)
	}
}

func TestReceiversHaveIt(t *testing.T) {
	for want, o := range map[string]ResolvedOfferView{
		"Ann had it right away, not you":                                {Receivers: []string{"Ann"}, ConsumeNow: true},
		"Ann has it now, not you":                                       {Receivers: []string{"Ann"}},
		"Ann and Bob have it now, not you":                              {Receivers: []string{"Ann", "Bob"}},
		"you and Ann had it right away":                                 {Receivers: []string{"Ann"}, BuyerToo: true, ConsumeNow: true},
		"your share is in your pack now, and Ann has theirs":            {Receivers: []string{"Ann"}, BuyerToo: true},
		"Ann had it right away, not you; 2 uneaten went into your pack": {Receivers: []string{"Ann"}, ConsumeNow: true, KeptUnits: 2},
	} {
		if got := receiversHaveIt(o); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// A payer never reads that goods bought for someone else are the payer's.
func TestSettledOffer_ForAnotherIsNotInMyPack(t *testing.T) {
	for _, here := range []bool{true, false} {
		var b strings.Builder
		renderRecentlyResolvedOffersFromMe(&b, []ResolvedOfferView{{
			SellerName: "John Ellis", Item: "water", Qty: 1, People: 1, Amount: 1, Accepted: true,
			ConsumeNow: here, Receivers: []string{"Jefferey"},
		}}, nil)
		if got := b.String(); !strings.Contains(got, "Jefferey") || strings.Contains(got, "in your pack") || strings.Contains(got, "you had it") {
			t.Errorf("eat here %v: %s", here, got)
		}
	}
}
