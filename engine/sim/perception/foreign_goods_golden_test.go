package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// foreign_goods_golden_test.go — LLM-1683: what a villager reads of a good that only another
// village has.

const eelPieOfBeverly = sim.ItemKind("eel_pie~beverly")

// foreignGoodScene is Moses James in the Inn with Gideon Marsh. Moses came home from Beverly with
// two slices of a pie that nobody here makes, and Gideon offers him a map of theirs.
func foreignGoodScene(change func(*sim.Snapshot, *sim.ActorSnapshot)) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := travelScene(func(snap *sim.Snapshot, m *sim.ActorSnapshot) {
		m.Travel = nil
		m.Coins = 12
		pie := sim.ItemKindDef{Name: eelPieOfBeverly, Category: sim.ItemCategoryFood, Capabilities: []string{"portable"},
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 5}},
			Origin:    &sim.GoodOrigin{VillageName: "Beverly", Key: "eel_pie", Label: "Eel pie", One: "slice of eel pie", Many: "slices of eel pie"}}.NamedAfterVillage()
		chart := sim.ItemKindDef{Name: "chart~beverly", Category: sim.ItemCategoryCraft, Capabilities: []string{"portable"},
			Origin: &sim.GoodOrigin{VillageName: "Beverly", Key: "chart", Label: "Harbor chart", One: "harbor chart", Many: "harbor charts"}}.NamedAfterVillage()
		snap.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
			"bread":         {Name: "bread", DisplayLabel: "Bread", DisplayLabelSingular: "loaf of bread", DisplayLabelPlural: "loaves of bread", Category: sim.ItemCategoryFood, Capabilities: []string{"portable"}},
			eelPieOfBeverly: &pie, chart.Name: &chart,
		}
		m.Goods = sim.GoodsOf(map[sim.ItemKind]int{eelPieOfBeverly: 2, "bread": 1})
		if change != nil {
			change(snap, m)
		}
	})
	return snap, sightMoses, []sim.WarrantMeta{{TriggerActorID: sightMarsh, SourceEventID: 1, Reason: sim.SceneQuoteTargetedWarrantReason{
		QuoteID: 1, SellerID: sightMarsh, Lines: []sim.QuoteLine{{ItemKind: "chart~beverly", Qty: 1}}, Amount: 9}}}
}

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "goods_of_another_village",
		summary: "LLM-1683: Moses James is home from Beverly with two slices of eel pie, which no one here makes, and Gideon Marsh offers him a harbor chart of Beverly. " +
			"Both have their village in their names, and he reads that nobody has sold one here yet. Bread is a good of the game, and nothing is said of it.",
		build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return foreignGoodScene(nil) },
	})
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name:    "goods_kept_after_a_journey",
		summary: "LLM-1683: Moses James is home from Beverly, and the village can have no more goods of others now. He reads that some of what he brought is put away for him.",
		build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			return travelScene(func(snap *sim.Snapshot, m *sim.ActorSnapshot) {
				travelAlone(snap, m, sim.TilePos{X: 1, Y: 0})
				m.Notices = []sim.ChangeNotice{{ID: 1, OccurredAt: snap.PublishedAt, Data: sim.GoodsKeptChange{Village: "Beverly"}}}
			}), sightMoses, nil
		},
	})
}

func TestTheFirstSaleOfAForeignGood(t *testing.T) {
	const pie, chart = "a slice of eel pie of Beverly", "a harbor chart of Beverly"
	for name, c := range map[string]struct {
		change func(*sim.Snapshot, *sim.ActorSnapshot)
		want   string
	}{
		"nobody has sold one": {nil, "Nobody has sold " + chart + " or " + pie + " here yet"},
		"somebody has sold a pie": {func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
			sales := sim.NewRingBuffer[sim.PriceObservation](4)
			sales.Push(sim.PriceObservation{BuyerID: sightMarsh, Amount: 4, Qty: 2, At: snap.PublishedAt})
			snap.PriceBook = map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{{SellerID: "ann", Item: eelPieOfBeverly}: sales}
		}, "Nobody has sold " + chart + " here yet"},
	} {
		text := combinedPrompt(Render(Build(foreignGoodScene(c.change)), DefaultRenderConfig()))
		if !strings.Contains(text, c.want) {
			t.Errorf("%s: %q is not in\n%s", name, c.want, text)
		}
	}
	alone := func(snap *sim.Snapshot, m *sim.ActorSnapshot) { travelAlone(snap, m, sim.TilePos{X: 1, Y: 0}) }
	if text := combinedPrompt(Render(Build(foreignGoodScene(alone)), DefaultRenderConfig())); strings.Contains(text, "Nobody has sold") {
		t.Error("he is alone, and reads of prices")
	}
}
