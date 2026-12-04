package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// one_mender_golden_test.go — LLM-1128. One person mends a worn business at a
// time: StartRepair refuses a second one, so while somebody is at the mending the
// repair cue names them and asks nobody else for it. The fixtures are the ones the
// repair cue already has (hired_worker_at_employer_worn_business,
// owner_degraded_mends_own_with_wright), with a mender put to work.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "hired_worker_while_owner_mends",
			summary: "LLM-1128: Lewis Walker, hired hand in Prudence Ward's worn PW Apothecary with nails for a mend, woken by " +
				"the hired-repair warrant while Prudence is already mending it. '## The business you're working at' says she is " +
				"at it; no repair imperative, and the 'you can repair it' wake line is gone.",
			build: hiredWorkerWhileOwnerMendsScenario,
		},
		perceptionScenario{
			name: "owner_degraded_while_wright_mends",
			summary: "LLM-1128: Lewis the wright is on Ezekiel's paid repair when a sale takes the Blacksmith past degrade, where " +
				"the owner may mend his own again. Ezekiel holds 5 nails and has been woken by the degrade crossing; '## Your " +
				"business' says Lewis is mending it, with no repair imperative.",
			build: ownerDegradedWhileWrightMendsScenario,
		},
		perceptionScenario{
			name: "wright_job_while_owner_mends",
			summary: "LLM-1128: the other way round. Ezekiel is mending his degraded Blacksmith himself when Lewis stands at it " +
				"with nails and a paid repair order. The rounds do not offer the start; the order closes when the owner's mend lands.",
			build: wrightJobWhileOwnerMendsScenario,
		},
	)
}

// putToMending gives the actor a live mend of the business's wear.
func putToMending(snap *sim.Snapshot, actor sim.ActorID, stall sim.VillageObjectID) {
	snap.Actors[actor].SourceActivityKind = sim.SourceActivityRepair
	snap.Actors[actor].SourceActivityObjectID = stall
}

func hiredWorkerWhileOwnerMendsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, lewis, warrants := hiredWorkerAtEmployerWornBusiness()
	putToMending(snap, "prudence", "apothecary")
	return snap, lewis, warrants
}

func ownerDegradedWhileWrightMendsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, ezekiel, _ := ownerDegradedMendsOwnWithWrightScenario()
	bookWright(snap, 51, sim.BusinessRepairKind, 16, 0)
	snap.Actors["lewis"].Pos = sim.WorldPos{X: 320, Y: 320}.Tile()
	putToMending(snap, "lewis", "smithy")
	return snap, ezekiel, []sim.WarrantMeta{{TriggerActorID: ezekiel, Reason: sim.StallRepairWarrantReason{StallID: "smithy"}}}
}

func wrightJobWhileOwnerMendsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, lewis, _ := wrightRepairJobHereWithNailsScenario()
	snap.VillageObjects["smithy"].Wear = 300
	putToMending(snap, "ezekiel", "smithy")
	return snap, lewis, nil
}

// TestGoldensNoSecondMender holds over the whole matrix: while someone else is
// mending a business's wear, the subject who could also mend it is offered neither
// the repair tool nor a line that asks for the mend.
func TestGoldensNoSecondMender(t *testing.T) {
	exercised := 0
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		if snap == nil {
			continue
		}
		stall, _ := sim.WearableStallToMend(snap.VillageObjects, snap.LaborLedger, actorID)
		if stall == nil {
			continue
		}
		mender, _ := sim.SnapshotStallMender(snap, stall.ID, actorID)
		if mender == "" {
			continue
		}
		exercised++
		if p := Build(snap, actorID, warrants); p.StallRepair.OffersRepair() {
			t.Errorf("scenario %q: the repair tool is offered while %s is mending", sc.name, mender)
		}
		out := renderScenario(sc)
		for _, invite := range []string{"use the repair tool", "you can repair it", "go to it and repair it", "## Nails to mend your business"} {
			if strings.Contains(out, invite) {
				t.Errorf("scenario %q: the prompt carries %q while %s is mending", sc.name, invite, mender)
			}
		}
	}
	if exercised < 2 {
		t.Errorf("exercised %d scenarios, want the hired hand's and the owner's", exercised)
	}
}

// The wright's side of the same rule.
func TestWrightRounds_NoStartWhileOwnerMends(t *testing.T) {
	snap, lewis, _ := wrightJobWhileOwnerMendsScenario()
	if p := Build(snap, lewis, nil); p.WrightRounds.StartsRepair() {
		t.Error("the rounds offer the paid repair while the owner is mending the business")
	}
	snap.Actors["ezekiel"].SourceActivityKind = ""
	if p := Build(snap, lewis, nil); !p.WrightRounds.StartsRepair() {
		t.Error("the rounds do not offer the paid repair once the owner has stopped")
	}
}

// An owner away from his worn business is not sent for nails while a hired hand is
// mending it.
func TestStallRepairBuy_SilentWhileSomeoneMends(t *testing.T) {
	for _, sc := range perceptionScenarios {
		snap, actorID, _ := sc.build()
		if snap == nil || snap.Actors[actorID] == nil || buildStallRepairBuy(snap, actorID, snap.Actors[actorID]) == nil {
			continue
		}
		stall := sim.OwnedWearableStall(snap.VillageObjects, actorID)
		snap.Actors["mender"] = &sim.ActorSnapshot{DisplayName: "Mender"}
		putToMending(snap, "mender", stall.ID)
		if v := buildStallRepairBuy(snap, actorID, snap.Actors[actorID]); v != nil {
			t.Errorf("scenario %q: the nail errand still shows while someone mends the business", sc.name)
		}
		return
	}
	t.Fatal("no scenario renders the nail errand")
}
