package perception

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// batch_ready_stock_test.go — LLM-1420: the batch line names what is on the shelf
// already. The scene is 21 December 2026, 8 in the evening: John Ellis had put a pot of
// stew on with 24 bowls in hand, and told two hungry customers to wait an hour for it.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "keeper_with_stew_in_hand_and_a_pot_on",
			summary: "LLM-1420, the live 2026-12-21 case: John Ellis at the Tavern with 24 bowls of stew and a batch of " +
				"stew 72 minutes from done, and a hungry customer who has just spoken. The golden pins the line under " +
				"'You are making a batch of Stew' that says 24 bowls are ready to sell and who has to wait for the batch.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return keeperWithPotOn(24)
			},
		},
		perceptionScenario{
			name: "keeper_sold_out_with_a_pot_on",
			summary: "LLM-1420, the other half of keeper_with_stew_in_hand_and_a_pot_on: the same evening with no stew " +
				"left. The customer does have to wait, so the golden pins the batch line alone.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return keeperWithPotOn(0)
			},
		},
	)
}

// keeperWithPotOn is John Ellis at 20:02 in his Tavern, open 15:00–03:00, with a batch of
// stew just begun, bowls of stew in hand, and Jefferey, a player, in his conversation.
func keeperWithPotOn(bowls int) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const huddle = sim.HuddleID("h1")
	inventory := map[sim.ItemKind]int{"ale": 19}
	if bowls > 0 {
		inventory["stew"] = bowls
	}
	snap := &sim.Snapshot{
		PublishedAt:      time.Date(2026, 12, 22, 1, 2, 0, 0, time.UTC),
		LocalMinuteOfDay: intPtr(20*60 + 2),
		NeedThresholds:   sim.NeedThresholds{},
		Assets:           emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"john": {
				Kind: sim.KindNPCStateful, State: sim.StateIdle, DisplayName: "John Ellis", Role: "tavernkeeper",
				WorkStructureID: "tavern", InsideStructureID: "tavern", CurrentHuddleID: huddle, Coins: 242,
				ScheduleStartMin: intPtr(15 * 60), ScheduleEndMin: intPtr(3 * 60),
				BusinessownerState: &sim.BusinessownerState{},
				Needs:              map[sim.NeedKey]int{},
				Acquaintances:      map[string]sim.Acquaintance{"Jefferey": {}},
				Goods:              sim.GoodsOf(inventory),
				ProductionItem:     "stew", ProductionBatchQty: 6, ProductionRemainingSeconds: 72 * 60,
				RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
					{Item: "stew", Source: sim.RestockSourceProduce, Max: 30},
					{Item: "ale", Source: sim.RestockSourceProduce, Max: 20},
				}},
			},
			"jefferey": {
				Kind: sim.KindPC, State: sim.StateIdle, DisplayName: "Jefferey",
				InsideStructureID: "tavern", CurrentHuddleID: huddle, Needs: map[sim.NeedKey]int{},
			},
		},
		Structures: map[sim.StructureID]*sim.Structure{"tavern": plainStructure("tavern", "Tavern")},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			huddle: {ID: huddle, StructureID: "tavern", Members: map[sim.ActorID]struct{}{"john": {}, "jefferey": {}}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"stew": {Name: "stew", DisplayLabel: "Stew", DisplayLabelSingular: "bowl of stew", DisplayLabelPlural: "bowls of stew",
				Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 8}}},
			"ale": {Name: "ale", DisplayLabel: "Ale", DisplayLabelSingular: "tankard of ale", DisplayLabelPlural: "tankards of ale",
				Category: sim.ItemCategoryDrink, Capabilities: []string{"portable"}, Satisfies: []sim.ItemSatisfaction{{Attribute: "thirst", Immediate: 8}}},
		},
	}
	return snap, "john", []sim.WarrantMeta{{
		TriggerActorID: "jefferey", SourceEventID: 1,
		Reason: sim.PCSpeechWarrantReason{SpeechID: 1, Speaker: "jefferey", Excerpt: "John I'm starving"},
	}}
}

const (
	batchReadyMarker = "ready to sell. A customer has to wait for this batch only if they want more than that."
	batchLineMarker  = "You are making a batch of"
)

// TestBatchReadyStock_Rows walks what the line counts and where it shows.
func TestBatchReadyStock_Rows(t *testing.T) {
	owe := func(s *sim.Snapshot, qty int) {
		s.Orders = map[sim.OrderID]*sim.Order{1: {
			ID: 1, State: sim.OrderStateReady, SellerID: "john", BuyerID: "jefferey", Item: "stew", Qty: qty,
			ConsumerIDs: []sim.ActorID{"jefferey"},
			CreatedAt:   s.PublishedAt.Add(-time.Hour), ExpiresAt: s.PublishedAt.Add(time.Hour),
		}}
	}
	// wears makes the good a garment, so that one unit is the one on his back.
	wears := func(s *sim.Snapshot) { s.ItemKinds["stew"].WearMinutes = 600 }
	cases := []struct {
		name    string
		bowls   int
		setup   func(*sim.Snapshot, *sim.ActorSnapshot)
		ready   string // "24 bowls of stew"; "" is no ready line
		noBatch bool
	}{
		{name: "stock in hand", bowls: 24, ready: "24 bowls of stew"},
		{name: "one left", bowls: 1, ready: "1 bowl of stew"},
		{name: "none left", bowls: 0},
		{name: "some are paid for", bowls: 5, setup: func(s *sim.Snapshot, _ *sim.ActorSnapshot) { owe(s, 2) }, ready: "3 bowls of stew"},
		{name: "all but one are paid for", bowls: 5, setup: func(s *sim.Snapshot, _ *sim.ActorSnapshot) { owe(s, 4) }, ready: "1 bowl of stew"},
		{name: "all are paid for", bowls: 2, setup: func(s *sim.Snapshot, _ *sim.ActorSnapshot) { owe(s, 2) }},
		{name: "one is kept for his own use", bowls: 3, setup: func(s *sim.Snapshot, _ *sim.ActorSnapshot) { wears(s) }, ready: "2 bowls of stew"},
		{name: "the only one is kept for his own use", bowls: 1, setup: func(s *sim.Snapshot, _ *sim.ActorSnapshot) { wears(s) }},
		{name: "stock of another good only", bowls: 0, setup: func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Goods.Set("ale", 5) }},
		{name: "away from his business", bowls: 24, setup: func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.InsideStructureID = "elsewhere" }},
		{name: "not a business owner", bowls: 24, setup: func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.BusinessownerState = nil }},
		// "## Custom at hand" lets him sell at his own business after hours too.
		{name: "at his business after closing", bowls: 24, setup: func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.LocalMinuteOfDay = intPtr(4 * 60) }, ready: "24 bowls of stew"},
		{name: "no batch in the works", bowls: 24, setup: func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.ProductionItem = "" }, noBatch: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, id, warrants := keeperWithPotOn(tc.bowls)
			if tc.setup != nil {
				tc.setup(snap, snap.Actors[id])
			}
			out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
			batch, ready := batchLines(out)
			if (batch == "") != tc.noBatch {
				t.Errorf("batch line %q, want none = %v", batch, tc.noBatch)
			}
			want := ""
			if tc.ready != "" {
				want = "You already have " + tc.ready + " " + batchReadyMarker
			}
			if ready != want {
				t.Errorf("ready line %q, want %q", ready, want)
			}
		})
	}
}

// batchLines returns the batch line and the ready line, "" for one that is not there. The
// ready line counts only directly under the batch line; anywhere else it is returned with
// a note, so that no comparison passes.
func batchLines(out string) (batch, ready string) {
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, batchLineMarker):
			batch = line
		case strings.Contains(line, batchReadyMarker):
			ready = line
			if i == 0 || !strings.HasPrefix(lines[i-1], batchLineMarker) {
				ready = "not under the batch line: " + line
			}
		}
	}
	return batch, ready
}

// TestBatchReadyStock_EveryBatchLine: the slowed and the halted batch line carry the
// stock too. A worn business makes the wait longer, so there the shelf counts the most.
func TestBatchReadyStock_EveryBatchLine(t *testing.T) {
	for name, tc := range map[string]struct {
		view InFlightProductionView
		says string
	}{
		"normal": {InFlightProductionView{}, "about an hour of work left; it only moves along"},
		"slowed": {InFlightProductionView{Slowed: true}, "the disrepair of your business drags the work out"},
		"halted": {InFlightProductionView{Halted: true}, "the work stands still"},
	} {
		v := tc.view
		v.ItemLabel, v.WorkLeft, v.ReadyQty, v.ReadyNoun = "Stew", "an hour", 24, "bowls of stew"
		var b strings.Builder
		renderActor(&b, ActorView{InFlightProduction: &v})
		batch, ready := batchLines(b.String())
		if !strings.Contains(batch, tc.says) {
			t.Errorf("%s: batch line %q does not say %q", name, batch, tc.says)
		}
		if want := "You already have 24 bowls of stew " + batchReadyMarker; ready != want {
			t.Errorf("%s: ready line %q, want %q", name, ready, want)
		}
	}
}

// TestGoldensBatchLineNamesReadyStock is the rule over every scenario: an owner at their
// own business with a batch in the works and spare units of the same good reads that
// count, and nobody else reads the line.
func TestGoldensBatchLineNamesReadyStock(t *testing.T) {
	seen := 0
	for _, sc := range perceptionScenarios {
		t.Run(sc.name, func(t *testing.T) {
			snap, id, _ := sc.build()
			spare := 0
			if a := snap.Actors[id]; a != nil && a.ProductionItem != "" && a.BusinessownerState != nil &&
				a.WorkStructureID != "" && a.InsideStructureID == a.WorkStructureID {
				claims := sim.SpokenFor(snap.ItemKinds, snap.Recipes, sim.SnapshotBarterHolder(snap, id, a))
				spare = sim.SpareQty(a.Goods.Counts(), claims, a.ProductionItem)
			}
			out := renderScenario(sc)
			if spare == 0 {
				if strings.Contains(out, batchReadyMarker) {
					t.Errorf("scenario %q has nothing ready to sell, but the line is there", sc.name)
				}
				return
			}
			seen++
			if want := fmt.Sprintf("You already have %d ", spare); !strings.Contains(out, want) || !strings.Contains(out, batchReadyMarker) {
				t.Errorf("scenario %q: want %q and the ready line", sc.name, want)
			}
		})
	}
	if seen < 2 {
		t.Errorf("%d scenarios have ready stock beside a batch, want at least 2", seen)
	}
}
