package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// gift_outcome_test.go — LLM-1412. A giver whose gift was taken read "Lewis Walker
// accepted your offer of 0 for .": the warrant carried neither the gift flag nor the
// goods, so the line was the one for a purchase. The table below has one row for each
// way a gift can end.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "giver_reads_gift_taken",
			summary: "LLM-1412: Joseph Scott gave Lewis Walker a sack of flour and a flask of water, and Lewis has just taken " +
				"them (live 2026-12-22 13:17 UTC). The golden pins one line that names both goods and no price, says they are " +
				"handed over, and is not said again by '## How your gift offers ended'; the trail says 'gave', not 'paid'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return flourAndWaterGift(sim.PayTerminalStateAccepted)
			},
		},
		perceptionScenario{
			name: "giver_reads_gift_turned_down",
			summary: "The same gift, turned down. The golden pins that the line names the goods and that nothing changed hands, " +
				"with no price in it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return flourAndWaterGift(sim.PayTerminalStateDeclined)
			},
		},
	)
}

// flourAndWaterGift is Joseph's turn just after his gift to Lewis ended in state,
// with the warrant that the engine stamps for it.
func flourAndWaterGift(state sim.PayTerminalState) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		farm     = sim.StructureID("scott_farm")
		huddleID = sim.HuddleID("farm_huddle")
	)
	now := 497 // 08:17
	published := time.Date(2026, 12, 22, 13, 17, 23, 0, time.UTC)
	resolved := published.Add(-5 * time.Second)
	person := func(name, role, knows string, inv map[sim.ItemKind]int) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind: sim.KindNPCStateful, DisplayName: name, Role: role, State: sim.StateIdle, Pos: sim.TilePos{X: -90, Y: -126},
			InsideStructureID: farm, CurrentHuddleID: huddleID, Coins: 20, Needs: map[sim.NeedKey]int{}, Goods: sim.GoodsOf(inv),
			Acquaintances: map[string]sim.Acquaintance{knows: {}},
		}
	}
	goods := []sim.ItemKindQty{{Kind: "flour", Qty: 1}, {Kind: "water", Qty: 1}}
	snap := &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &now,
		Assets:           emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"joseph": person("Joseph Scott", "farmer", "Lewis Walker", map[sim.ItemKind]int{"flour": 6, "water": 2}),
			"lewis":  person("Lewis Walker", "laborer", "Joseph Scott", map[sim.ItemKind]int{}),
		},
		PayLedger: map[sim.LedgerID]*sim.PayLedgerEntry{77: {
			ID: 77, BuyerID: "joseph", SellerID: "lewis", IsGift: true, PayItems: goods, HuddleID: huddleID,
			State: sim.PayLedgerState(state), ResolvedAt: resolved,
		}},
		Structures: map[sim.StructureID]*sim.Structure{farm: plainStructure(farm, "Scott Farm")},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			huddleID: {ID: huddleID, Members: map[sim.ActorID]struct{}{"joseph": {}, "lewis": {}}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"flour": {Name: "flour", DisplayLabel: "flour", DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour",
				Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}},
			"water": {Name: "water", DisplayLabel: "water", DisplayLabelSingular: "flask of water", DisplayLabelPlural: "flasks of water",
				Category: sim.ItemCategoryDrink, Capabilities: []string{"portable"}},
		},
	}
	if state == sim.PayTerminalStateAccepted {
		snap.ActionLog = []sim.ActionLogEntry{{ActorID: "joseph", OccurredAt: resolved, ActionType: sim.ActionTypePaid,
			HuddleID: huddleID, CounterpartyName: "Lewis Walker", PayItems: goods, IsGift: true}}
	}
	return snap, "joseph", []sim.WarrantMeta{{TriggerActorID: "lewis", OccurredAt: resolved, Reason: sim.PayResolvedWarrantReason{
		LedgerID: 77, Seller: "lewis", TerminalState: state, IsGift: true, PayItems: goods, ResolvedEventID: 5,
	}}}
}

// Every way a gift can end, in the words of both places that tell the giver. The
// last three cannot happen to a gift; their row shows that the line would be true.
func TestGiftOutcome_EveryTerminalState(t *testing.T) {
	const gift = "1 sack of flour and 1 flask of water"
	for _, tc := range []struct {
		state sim.PayTerminalState
		want  string
	}{
		{sim.PayTerminalStateAccepted, "Lewis Walker took your gift of " + gift + " — it is already handed over."},
		{sim.PayTerminalStateDeclined, "Lewis Walker turned down your gift of " + gift + " — nothing changed hands."},
		{sim.PayTerminalStateExpired, "You offered Lewis Walker a gift of " + gift + ", but it was not taken in time — nothing changed hands."},
		{sim.PayTerminalStateWithdrawnByBuyer, "You withdrew your offer to give Lewis Walker " + gift + " — nothing changed hands."},
		{sim.PayTerminalStateFailedInsufficientGoods, "Lewis Walker would have taken your gift of " + gift + ", but you no longer had all of it to spare — nothing changed hands."},
		{sim.PayTerminalStateFailedUnavailable, "Lewis Walker would have taken your gift of " + gift + ", but the two of you were no longer in that conversation — nothing changed hands."},
		{sim.PayTerminalStateFailedInsufficientFunds, "Your gift of " + gift + " to Lewis Walker came to nothing — nothing changed hands."},
		{sim.PayTerminalStateFailedInsufficientStock, "Your gift of " + gift + " to Lewis Walker came to nothing — nothing changed hands."},
		{sim.PayTerminalStateCountered, "Your gift of " + gift + " to Lewis Walker came to nothing — nothing changed hands."},
		{sim.PayTerminalStateSupersededByLot, "Your gift of " + gift + " to Lewis Walker came to nothing — nothing changed hands."},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			snap, joseph, warrants := flourAndWaterGift(tc.state)

			// On the turn that the warrant opens: its line, and not the section too.
			got := combinedPrompt(Render(Build(snap, joseph, warrants), DefaultRenderConfig()))
			if want := "1. " + tc.want + " (just now)\n"; !strings.Contains(got, want) {
				t.Errorf("the line is not %q:\n%s", want, got)
			}
			if strings.Contains(got, "## How your gift offers ended") || strings.Count(got, tc.want) != 1 {
				t.Errorf("the line and the section both tell it:\n%s", got)
			}

			// On a turn without the warrant: the section.
			got = combinedPrompt(Render(Build(snap, joseph, nil), DefaultRenderConfig()))
			if want := "## How your gift offers ended\n1. " + tc.want + "\n"; !strings.Contains(got, want) {
				t.Errorf("the section is not %q:\n%s", want, got)
			}
		})
	}
}

// A warrant that does not fit in the prompt is held back for the next turn. Until
// then the section still tells the giver what became of the gift.
func TestSettledGift_SectionStaysWhenItsLineIsHeldBack(t *testing.T) {
	snap, joseph, warrants := flourAndWaterGift(sim.PayTerminalStateAccepted)
	warrants = append([]sim.WarrantMeta{{TriggerActorID: "lewis", Reason: sim.NPCSpeechWarrantReason{Speaker: "lewis", Excerpt: "Good day."}}}, warrants...)
	cfg := DefaultRenderConfig()
	cfg.MaxWarrants = 1
	out := Render(Build(snap, joseph, warrants), cfg)
	if len(out.DroppedWarrants) != 1 {
		t.Fatalf("held back = %d warrants, want 1", len(out.DroppedWarrants))
	}
	if got := combinedPrompt(out); !strings.Contains(got, "## How your gift offers ended\n1. Lewis Walker took your gift") {
		t.Errorf("nothing tells the giver that the gift was taken:\n%s", got)
	}
}

// A barter also pays in goods, and is not a gift: a purchase and a bundle read as
// they did.
func TestPayResolvedLine_PurchasesUnchanged(t *testing.T) {
	pay := []sim.ItemKindQty{{Kind: "nail", Qty: 3}}
	lines := []sim.QuoteLine{{ItemKind: "ale", Qty: 1}, {ItemKind: "bread", Qty: 2}}
	for _, tc := range []struct {
		r    sim.PayResolvedWarrantReason
		want string
	}{
		{sim.PayResolvedWarrantReason{ItemKind: "stew", Qty: 2, Amount: 4, TerminalState: sim.PayTerminalStateAccepted}, "1. Bob accepted your offer of 4 for 2 stew.\n"},
		{sim.PayResolvedWarrantReason{ItemKind: "stew", Qty: 2, Amount: 4, PayItems: pay, TerminalState: sim.PayTerminalStateDeclined}, "1. Bob declined your offer for 2 stew.\n"},
		{sim.PayResolvedWarrantReason{Lines: lines, Amount: 6, TerminalState: sim.PayTerminalStateAccepted}, "1. Bob accepted your offer of 6 for 1 ale and 2 bread.\n"},
		{sim.PayResolvedWarrantReason{Lines: lines, Amount: 6, TerminalState: sim.PayTerminalStateExpired}, "1. Your offer to Bob for 1 ale and 2 bread fell through.\n"},
		{sim.PayResolvedWarrantReason{ItemKind: "stew", Qty: 2, CounterAmount: 7, TerminalState: sim.PayTerminalStateCountered}, "1. Bob countered: 7 coins for 2 stew.\n"},
	} {
		if got := renderPayResolvedWarrantLine(1, "Bob", tc.r, 400, nil); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
