package perception

import "github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"

// open_batch_clothes_golden_test.go — LLM-1121. A production batch stays open
// until it lands, so a keeper who goes home mid-batch still carries one. It used
// to count as work wherever he was, and the working-clothes cue followed him home.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "smith_worn_clothes_batch_left_at_forge",
			summary: "LLM-1121 audience boundary: the threadbare smith of smith_working_clothes_worn_thin, at home after " +
				"his shift with a batch of nails left unfinished at the forge. A batch moves forward only while he is at " +
				"his post, so a paused one takes no wear and earns no '## Your clothes' section. The golden pins silence. " +
				"Foil of smith_worn_clothes_off_shift — same hours, plus the open batch and the walk home.",
			build: smithWornClothesBatchLeftAtForge,
		},
	)
}

func smithWornClothesBatchLeftAtForge() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actorID, warrants := smithWorkingClothesWornThin()
	const home = sim.StructureID("crane_house")
	snap.Structures[home] = plainStructure(home, "Crane House")
	evening := 1200 // 20:00, two hours after his shift ends
	snap.LocalMinuteOfDay = &evening
	smith := snap.Actors[actorID]
	smith.HomeStructureID = home
	smith.InsideStructureID = home
	smith.ProductionItem = "nail"
	smith.ProductionBatchQty = 10
	smith.ProductionRemainingSeconds = 3600
	snap.ItemKinds["nail"] = &sim.ItemKindDef{Name: "nail", Capabilities: []string{"portable"}, DisplayLabel: "Nails",
		DisplayLabelSingular: "nail", DisplayLabelPlural: "nails"}
	return snap, actorID, warrants
}
