package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// garrick_golden_test.go — golden scenarios for the sawmill (LLM-1528). Jotham Garrick
// saws the logs that his son Enos fells and sells him; the mill is the workplace of both.
// The cues under test keep that turning:
//
//   - the sawyer's choice between boards and firewood;
//   - short of logs with his son in the room, "buy it here", from Enos by name;
//   - short of logs with his son out, no way to walk (he stands in the mill already);
//   - the son's own view: at the mill with few logs left, the way to a full-grown tree.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "sawyer_chooses_his_work",
			summary: "Sawmill: Jotham Garrick alone, 3 boards, 9 bundles of firewood, 14 logs. '## Your trade' offers both " +
				"batches: four boards in about 2 hours, six bundles of firewood in about an hour.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickSnapshot(14, 0, false), sawyerID, nil
			},
		},
		perceptionScenario{
			name: "sawyer_short_of_logs_son_in_the_mill",
			summary: "Sawmill: 1 log left, and Enos in the mill with 12. The restocking section says to buy them of Enos " +
				"here, and gives no destination.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickSnapshot(1, 12, true), sawyerID, nil
			},
		},
		perceptionScenario{
			name: "sawyer_short_of_logs_son_out",
			summary: "Sawmill: 1 log left, and Enos with 12 on his way in from the wood. The section names who has logs " +
				"and that he cannot trade now, and never sends the sawyer to the mill that he stands in.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickSnapshot(1, 12, false), sawyerID, nil
			},
		},
		perceptionScenario{
			name: "woodcutter_low_on_logs_at_the_mill",
			summary: "Sawmill: Enos Garrick at the mill in working hours with 4 logs (cap 48). He is pointed to the nearest " +
				"full-grown tree of the western wood, and the line that keeps him at his post lets him go.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickSnapshot(8, 4, true), woodcutterID, nil
			},
		},
	)
}

const (
	sawmillID    = sim.StructureID("sawmill")
	sawyerID     = sim.ActorID("jotham")
	woodcutterID = sim.ActorID("enos")
)

// garrickSnapshot is the yard at 10:00: Jotham at the mill with that many logs, Enos with
// his, in the mill or out, and two oaks in the western wood, the nearer one felled. The
// recipes are those of LLM-1528b-lumber-goods.
func garrickSnapshot(logs, sonsLogs int, sonIn bool) *sim.Snapshot {
	start, end := 420, 1080
	now := 600
	published := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	man := func(name, role string, coins int, knows string, inv map[sim.ItemKind]int, policy ...sim.RestockEntry) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind: sim.KindNPCStateful, DisplayName: name, Role: role, State: sim.StateIdle,
			WorkStructureID: sawmillID, InsideStructureID: sawmillID, ScheduleStartMin: &start, ScheduleEndMin: &end,
			Coins: coins, Goods: sim.GoodsOf(inv), Needs: map[sim.NeedKey]int{},
			Acquaintances: map[string]sim.Acquaintance{knows: {}},
			RestockPolicy: &sim.RestockPolicy{Restock: policy},
		}
	}
	jotham := man("Jotham Garrick", "sawyer", 41, "Enos Garrick", map[sim.ItemKind]int{"board": 3, "firewood": 9, "log": logs},
		sim.RestockEntry{Item: "board", Source: sim.RestockSourceProduce, Max: 20},
		sim.RestockEntry{Item: "firewood", Source: sim.RestockSourceProduce, Max: 42},
		sim.RestockEntry{Item: "log", Source: sim.RestockSourceBuy, Max: 24})
	jotham.BusinessownerState = &sim.BusinessownerState{Flavor: "flamboyant"}
	enos := man("Enos Garrick", "woodcutter", 12, "Jotham Garrick", map[sim.ItemKind]int{"log": sonsLogs},
		sim.RestockEntry{Item: "log", Source: sim.RestockSourceForage, Max: 48})
	enos.AttributeSlugs = []string{sim.AttrForageRange}
	if sonIn {
		jotham.ColocatedAudienceIDs, enos.ColocatedAudienceIDs = []sim.ActorID{woodcutterID}, []sim.ActorID{sawyerID}
	} else {
		enos.InsideStructureID = ""
	}

	vobjs, structs := distributorObjects()
	vobjs[sim.VillageObjectID(sawmillID)] = &sim.VillageObject{ID: sim.VillageObjectID(sawmillID), Pos: sim.WorldPos{X: -848, Y: -496},
		Tags: []string{sim.TagBusiness, "sawmill"}, OwnerActorID: sawyerID}
	structs[sawmillID] = plainStructure(sawmillID, "Sawmill")
	full, zero := 6, 0
	for id, tree := range map[sim.VillageObjectID]struct {
		x     float64
		stock int
	}{"oak_near": {-1700, 0}, "oak_far": {-2100, 6}} {
		left := tree.stock
		vobjs[id] = &sim.VillageObject{ID: id, DisplayName: "Red Oak", Pos: sim.WorldPos{X: tree.x, Y: -350}, LoiterOffsetX: &zero, LoiterOffsetY: &zero,
			Refreshes: []*sim.ObjectRefresh{{GatherItem: "log", AvailableQuantity: &left, MaxQuantity: &full}}}
	}
	jotham.Pos, enos.Pos = sim.WorldPos{X: -848, Y: -496}.Tile(), sim.WorldPos{X: -848, Y: -496}.Tile()

	kind := func(name sim.ItemKind, label, one, many string) *sim.ItemKindDef {
		return &sim.ItemKindDef{Name: name, DisplayLabel: label, DisplayLabelSingular: one, DisplayLabelPlural: many, Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"},
			CarryMax: map[sim.ItemKind]int{"firewood": 5, "board": 2, "log": 12}[name]}
	}
	ofLogs := []sim.RecipeInput{{Item: "log", Qty: 2}}
	return &sim.Snapshot{
		PublishedAt: published, LocalMinuteOfDay: &now, NeedThresholds: sim.NeedThresholds{},
		Actors:         map[sim.ActorID]*sim.ActorSnapshot{sawyerID: jotham, woodcutterID: enos},
		Structures:     structs,
		VillageObjects: vobjs,
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"log": kind("log", "Log", "log", "logs"), "board": kind("board", "Board", "board", "boards"),
			"firewood": kind("firewood", "Firewood", "bundle of firewood", "bundles of firewood"),
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"log":      {OutputItem: "log", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3},
			"board":    {OutputItem: "board", OutputQty: 4, RateQty: 2, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3, Inputs: ofLogs},
			"firewood": {OutputItem: "firewood", OutputQty: 6, RateQty: 6, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2, Inputs: ofLogs},
		},
		Assets:            emptyAssetSet,
		RestockReorderPct: 25,
		PricingAssist:     sim.PricingAssistLive,
	}
}

// TestGoldensSawmillLoopCues pins what each scene must and must not say.
func TestGoldensSawmillLoopCues(t *testing.T) {
	scene := func(name string) string {
		for _, sc := range perceptionScenarios {
			if sc.name == name {
				return renderScenario(sc)
			}
		}
		t.Fatalf("no scenario %q", name)
		return ""
	}
	work := promptSection(scene("sawyer_chooses_his_work"), "## Your trade")
	for _, want := range []string{"4 more", "6 more", "you have the makings"} {
		if !strings.Contains(work, want) {
			t.Errorf("choosing his work: missing %q:\n%s", want, work)
		}
	}
	in := restockingSection(scene("sawyer_short_of_logs_son_in_the_mill"))
	if !strings.Contains(in, "Enos Garrick is here with you and sells Log") || strings.Contains(in, "destination") {
		t.Errorf("his son is in the mill with logs, and he does not read to buy them here:\n%s", in)
	}
	out := scene("sawyer_short_of_logs_son_out")
	if s := restockingSection(out); !strings.Contains(s, "cannot trade with you just now") || strings.Contains(s, "destination") {
		t.Errorf("his son is out, and he does not read to wait for him:\n%s", out)
	}
	wood := scene("woodcutter_low_on_logs_at_the_mill")
	if !strings.Contains(wood, "oak_far") || strings.Contains(wood, "oak_near") {
		t.Errorf("he is not sent to the one full-grown tree:\n%s", wood)
	}
}
