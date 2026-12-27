package perception

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// smith_work_in_hand_golden_test.go — golden scenarios for LLM-1596: the hire cues
// say how much work a hand could speed up for a smith whose goods share makings and
// whose one open shelf is of a good nobody buys. The matrix-wide guard is
// TestGoldensWorkInHandOnlyInAHireDecision.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "smith_full_shelves_unsold_skillet_running_hand_present",
			summary: "LLM-1596, Ezekiel Crane's morning of 2026-12-27: nails, shovels, whetstones and horseshoes at their " +
				"caps, a skillet in the works with 3 hours left, 3 skillets on the shelf and none sold this week, 13 coins, " +
				"and Nathaniel Cole, who takes work for pay, beside him. Live, his prompt had no line, because four of his five goods " +
				"use water, and he hired Nathaniel for 12. The golden pins the work-in-hand line ahead of the offer_work cue: " +
				"the running skillet is all the work, and after it only more unsold skillets.",
			build: smithUnsoldSkilletRunningHandPresent,
		},
		perceptionScenario{
			name: "smith_full_shelves_only_unsold_skillets_hand_present",
			summary: "LLM-1596: the same morning a minute earlier, before he started the skillet. '## Your trade' offers the " +
				"skillet and says none sold this past week; the hire cue says the same of the only batches he could start, " +
				"and gives no hours.",
			build: smithOnlyUnsoldSkilletsHandPresent,
		},
		perceptionScenario{
			name: "smith_shovels_on_iron_hand_offers_work",
			summary: "LLM-1596, 2026-12-25 16:33: a skillet with 11 minutes left, room for 2 shovels, 4 bars of iron, and Anne " +
				"Walker's own 4-hour offer pending. The iron halves the shovels' time, so all the work is about 4 hours alone " +
				"and under 3 with a hand, shorter than the job: the line sits under the work-offers header, ahead of her offer.",
			build: smithShovelsOnIronHandOffersWork,
		},
	)
}

// smithHireSnapshot is Ezekiel at his forge with one worker beside him, on the live
// recipes (smithFixture).
func smithHireSnapshot(workerName string, inv map[sim.ItemKind]int, coins int) (*sim.Snapshot, sim.ActorID, sim.ActorID) {
	const (
		smithID  = sim.ActorID("ezekiel")
		workerID = sim.ActorID("worker")
		forge    = sim.StructureID("smithy")
		huddle   = sim.HuddleID("h1")
	)
	snap, smith := smithFixture(inv)
	now := 7*60 + 56 // on shift
	snap.LocalMinuteOfDay = &now
	smith.Kind = sim.KindNPCStateful
	smith.Role = "blacksmith"
	smith.State = sim.StateIdle
	smith.InsideStructureID, smith.WorkStructureID = forge, forge
	smith.CurrentHuddleID = huddle
	smith.Coins = coins
	smith.Needs = map[sim.NeedKey]int{}
	smith.Acquaintances = map[string]sim.Acquaintance{workerName: {}}
	snap.Actors[workerID] = &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       workerName,
		Role:              "laborer",
		State:             sim.StateIdle,
		InsideStructureID: forge,
		CurrentHuddleID:   huddle,
		Coins:             26,
		Needs:             map[sim.NeedKey]int{},
		AttributeSlugs:    []string{sim.AttrWorker},
		Acquaintances:     map[string]sim.Acquaintance{"Ezekiel Crane": {}},
	}
	snap.Structures = map[sim.StructureID]*sim.Structure{forge: plainStructure(forge, "Blacksmith")}
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{huddle: {ID: huddle, Members: map[sim.ActorID]struct{}{smithID: {}, workerID: {}}}}
	return snap, smithID, workerID
}

func smithOnlyUnsoldSkilletsHandPresent() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, smithID, _ := smithHireSnapshot("Nathaniel Cole",
		map[sim.ItemKind]int{"nail": 20, "shovel": 3, "whetstone": 4, "horseshoe": 2, "skillet": 3, "water": 17, "iron": 5}, 13)
	return snap, smithID, nil
}

func smithUnsoldSkilletRunningHandPresent() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, smithID, _ := smithOnlyUnsoldSkilletsHandPresent()
	smith := snap.Actors[smithID]
	smith.ProductionItem, smith.ProductionBatchQty, smith.ProductionRemainingSeconds = "skillet", 1, int64(3*time.Hour/time.Second)
	return snap, smithID, nil
}

func smithShovelsOnIronHandOffersWork() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, smithID, anneID := smithHireSnapshot("Anne Walker",
		map[sim.ItemKind]int{"nail": 20, "shovel": 1, "whetstone": 4, "horseshoe": 2, "skillet": 2, "water": 11, "iron": 4}, 30)
	smith := snap.Actors[smithID]
	smith.ProductionItem, smith.ProductionBatchQty, smith.ProductionRemainingSeconds = "skillet", 1, 11*60
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{
		166: {ID: 166, WorkerID: anneID, EmployerID: smithID, Reward: 8, DurationMin: 240, State: sim.LaborStatePending, HuddleID: "h1"},
	}
	return snap, smithID, nil
}
