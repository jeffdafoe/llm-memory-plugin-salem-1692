package perception

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// fiddler_job_golden_test.go — LLM-1478. The scene is 22 December 2026 in the
// evening: Lewis Walker serviced the Tavern's coppers and taps for John Ellis, and
// the engine had him play the fiddle at the same time.
//
// Who plays comes from a world that runs the real pass (jobEveningMusic), so these
// goldens fail if the engine lets a fiddler at a job play.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "fiddler_at_a_job_in_the_tavern",
			summary: "LLM-1478: Lewis Walker, the fiddler, services the Tavern's equipment at 20:00 with Goodwife Bishop " +
				"there to hear him. The golden pins the job line and the absence of 'You are playing your fiddle'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return fiddlerAtAJob("lewis") },
		},
		perceptionScenario{
			name: "fiddler_seen_at_a_job_in_the_tavern",
			summary: "LLM-1478: the same evening on Goodwife Bishop's turn. The golden pins the absence of " +
				"'(playing the fiddle)' on his name.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return fiddlerAtAJob("bishop") },
		},
	)
}

// fiddlerAtAJob is fiddleInTheTavern (LLM-1205) with Lewis at the equipment job and
// the music that the engine makes of it.
func fiddlerAtAJob(subject sim.ActorID) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, warrants := fiddleInTheTavern(subject)
	snap.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		"tavern": {ID: "tavern", DisplayName: "Tavern", Tags: []string{sim.VisitorTagTavern}},
	}
	snap.Actors["lewis"].SourceActivityKind = sim.SourceActivityService
	snap.Actors["lewis"].SourceActivityObjectID = "tavern"
	snap.Music = jobEveningMusic().atTheJob
	return snap, id, warrants
}

// fiddleTavern is the live Tavern: dancing needs a building with a floor plan.
const fiddleTavern = sim.StructureID("019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9")

// jobEvening is who plays in the Tavern at night while Lewis works and after.
type jobEvening struct{ atTheJob, afterIt sim.Music }

// jobEveningMusic runs the engine's own pass on Lewis and Goodwife Bishop in the
// Tavern at night. Once for the package: every scenario build asks for it.
var jobEveningMusic = sync.OnceValue(func() jobEvening {
	now := time.Now().UTC()
	repo, handles := mem.NewRepository()
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{fiddleTavern: plainStructure(fiddleTavern, "Tavern")})
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{"bldg": {ID: "bldg", Category: "structure"}})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(fiddleTavern): {ID: sim.VillageObjectID(fiddleTavern), AssetID: "bldg", DisplayName: "Tavern", Tags: []string{sim.VisitorTagTavern}},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"lewis": {
			ID: "lewis", DisplayName: "Lewis Walker", Kind: sim.KindNPCStateful, State: sim.StateIdle,
			InsideStructureID: fiddleTavern, Attributes: map[string][]byte{sim.AttrFiddler: nil},
		},
		"bishop": {ID: "bishop", DisplayName: "Goodwife Bishop", Kind: sim.KindNPCStateful, State: sim.StateIdle, InsideStructureID: fiddleTavern},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		panic(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	played := func(job *sim.SourceActivity) sim.Music {
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Phase = sim.PhaseNight
			world.Actors["lewis"].SourceActivity = job
			return nil, nil
		}}); err != nil {
			panic(err)
		}
		if _, err := w.Send(sim.EvaluateFamiliarTick(now)); err != nil {
			panic(err)
		}
		return w.Published().Music
	}
	return jobEvening{
		atTheJob: played(sim.RestoredWrightJob(sim.SourceActivityService, sim.VillageObjectID(fiddleTavern), 1, now, now.Add(time.Hour))),
		afterIt:  played(nil),
	}
})

// The world behind the goldens has music in it once the job is over, so their
// silence comes from the job.
func TestFiddlerPlaysAfterTheJob(t *testing.T) {
	want := sim.Music{ActorID: "lewis", StructureID: fiddleTavern}
	if got := jobEveningMusic(); got.atTheJob != (sim.Music{}) || got.afterIt != want {
		t.Errorf("music at the job %+v and after it %+v, want none and then %+v", got.atTheJob, got.afterIt, want)
	}
}
