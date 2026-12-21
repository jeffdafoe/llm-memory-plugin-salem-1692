package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// labor_enroute_check_golden_test.go — LLM-1407. A workless worker who holds a job
// not yet begun and stands away from the workplace is woken by the en-route check
// (the seek-work sweep's fourth arm). The wake has no line of its own: it reads as
// a routine check-in, and the en-route self-state line says where the job stands.
// The scenes reuse the LLM-1358 run (labor_left_shop_golden_test.go), with Lewis a
// workless worker.

const enRouteCheckinMarker = "(nothing specific — this is a routine check-in)"

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "workless_worker_enroute_check_owner_out",
			summary: "LLM-1407: Lewis Walker, a workless worker, took a job for Josiah Thorne, found the General Store shut " +
				"and walked to the Tavern. The en-route check wakes him there. The golden pins the routine check-in with the " +
				"line that he went and Josiah was not in, and no seek-work cue (he holds a job).",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return enRouteCheckSnapshot(false)
			},
		},
		perceptionScenario{
			name: "workless_worker_enroute_check_owner_in",
			summary: "LLM-1407: the same job, with Josiah now at work in the General Store. His arrival calls in only a " +
				"worker at the wait spot, so the en-route check is what wakes Lewis in the Tavern. The golden pins the routine " +
				"check-in with 'make your way to their workplace, the General Store'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return enRouteCheckSnapshot(true)
			},
		},
	)
}

// enRouteCheckSnapshot is the LLM-1358 Tavern scene with Lewis a workless worker,
// woken by the en-route check.
func enRouteCheckSnapshot(ownerIn bool) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, subject, _ := leftShopSnapshot(leftShopRun().inTavern, ownerIn)
	snap.Actors[subject].AttributeSlugs = []string{sim.AttrWorker}
	return snap, subject, []sim.WarrantMeta{{
		TriggerActorID: subject,
		Reason:         sim.EnRouteCheckWarrantReason{},
		OccurredAt:     snap.PublishedAt,
	}}
}

// TestGoldensEnRouteCheckHasItsVoice is the LLM-1407 cross-scenario invariant: a
// wake by the en-route check has no line of its own, so in any scenario it wakes,
// the en-route self-state line must be there to carry it, and the wake itself must
// read as the routine check-in, never as a raw kind name.
func TestGoldensEnRouteCheckHasItsVoice(t *testing.T) {
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			_, _, warrants := sc.build()
			woken := false
			for _, m := range warrants {
				if m.Kind() == sim.WarrantKindEnRouteCheck {
					woken = true
				}
			}
			if !woken {
				return
			}
			out := renderScenario(sc)
			if !strings.Contains(out, "You've taken on a job for") {
				t.Errorf("scenario %q: woken by the en-route check with no en-route line to say why", sc.name)
			}
			if strings.Contains(out, string(sim.WarrantKindEnRouteCheck)) {
				t.Errorf("scenario %q: the raw kind %q shows in the prompt", sc.name, sim.WarrantKindEnRouteCheck)
			}
			if len(warrants) == 1 && !strings.Contains(out, enRouteCheckinMarker) {
				t.Errorf("scenario %q: a wake by the en-route check alone must read as the routine check-in", sc.name)
			}
		})
	}
}
