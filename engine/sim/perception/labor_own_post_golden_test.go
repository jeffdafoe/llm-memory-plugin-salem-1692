package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// labor_own_post_golden_test.go — LLM-1106 fixtures. A keeper with his OWN
// on-shift post takes a hired job at another keeper's post. The live case: Lewis
// Walker (the wright, Lewis's Workshop, open 08:00–18:00) solicited work from
// Hannah Boggs at the Inn mid-afternoon; the contract held him at the Inn. His
// prompt then carried two movement voices: the labor cue ("stay with it until
// it's done" / "head back there" / "follow after them") and the duty steer ("make
// your way to Lewis's Workshop (destination: …) now" or, at his Workshop, "stay
// and look after your work"). He walked Inn → Workshop → Inn and then asked
// Hannah every turn whether he could leave.
//
// The existing LLM-268 labor fixtures (labor_offpost_golden_test.go) use a worker
// with no post of her own, so none of them renders the duty steer beside the
// labor cue. These three do:
//
//   - at the employer's post, employer present
//   - at the employer's post, employer away (gone to the General Store)
//   - wandered back to his own post
//
// Each pins exactly one movement voice: the labor cue. The duty steer keeps only
// the shift fact (the hour and his close time).

const (
	ownPostLewisID  = sim.ActorID("lewis")
	ownPostHannahID = sim.ActorID("hannah")
	ownPostWorkshop = sim.StructureID("workshop")
	ownPostInn      = sim.StructureID("inn")
	ownPostHome     = sim.StructureID("walker_residence")
	ownPostStore    = sim.StructureID("general_store")
)

// laborOwnPostBase builds the shared fixture at 16:14 local: Lewis (scheduled
// 08:00–18:00 at his Workshop, homed at the Walker Residence) holds a Working job
// for Hannah (innkeeper, post the Inn) with about 1 hour 15 minutes left. Both
// stand inside the Inn; callers move them.
func laborOwnPostBase() (lewis, hannah *sim.ActorSnapshot, snap *sim.Snapshot) {
	minuteOfDay := 16*60 + 14
	published := time.Date(2026, 12, 2, 16, 14, 0, 0, time.UTC)
	workingUntil := published.Add(75 * time.Minute)
	acceptedAt := published.Add(-165 * time.Minute)
	lewis = &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Lewis Walker",
		Role:              "wright",
		State:             sim.StateLaboring,
		WorkStructureID:   ownPostWorkshop,
		HomeStructureID:   ownPostHome,
		InsideStructureID: ownPostInn,
		ScheduleStartMin:  dutyMinPtr(8 * 60),
		ScheduleEndMin:    dutyMinPtr(18 * 60),
		Coins:             12,
		Needs:             map[sim.NeedKey]int{},
		Acquaintances:     map[string]sim.Acquaintance{"Hannah Boggs": {}},
	}
	hannah = &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		WorkStructureID:   ownPostInn,
		InsideStructureID: ownPostInn,
		ScheduleStartMin:  dutyMinPtr(6 * 60),
		ScheduleEndMin:    dutyMinPtr(22 * 60),
		Coins:             40,
		Needs:             map[sim.NeedKey]int{},
		Acquaintances:     map[string]sim.Acquaintance{"Lewis Walker": {}},
	}
	snap = &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &minuteOfDay,
		DawnMinute:       7 * 60,
		DuskMinute:       19 * 60,
		DawnDuskMinuteOK: true,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{ownPostLewisID: lewis, ownPostHannahID: hannah},
		Structures: map[sim.StructureID]*sim.Structure{
			ownPostWorkshop: plainStructure(ownPostWorkshop, "Lewis's Workshop"),
			ownPostInn:      plainStructure(ownPostInn, "Inn"),
			ownPostHome:     plainStructure(ownPostHome, "Walker Residence"),
		},
		LaborLedger: map[sim.LaborID]*sim.LaborOffer{
			129: {
				ID:           129,
				WorkerID:     ownPostLewisID,
				EmployerID:   ownPostHannahID,
				Reward:       6,
				DurationMin:  240,
				State:        sim.LaborStateWorking,
				AcceptedAt:   &acceptedAt,
				WorkingUntil: &workingUntil,
			},
		},
		ItemKinds: foodDrinkCatalog(),
	}
	return lewis, hannah, snap
}

// keeperHiredAtEmployerPost — Lewis inside the Inn with Hannah present: the
// committed case. The labor cue says stay with it; the duty steer must not say
// "make your way to Lewis's Workshop".
func keeperHiredAtEmployerPost() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	_, _, snap := laborOwnPostBase()
	return snap, ownPostLewisID, nil
}

// keeperHiredEmployerAway — Lewis at the Inn, Hannah gone to the General Store
// (16:09 in the live trace). The labor cue's "follow after them" is the one
// movement voice; the duty steer must not send him to his Workshop instead.
func keeperHiredEmployerAway() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	_, hannah, snap := laborOwnPostBase()
	hannah.InsideStructureID = ownPostStore
	snap.Structures[ownPostStore] = plainStructure(ownPostStore, "General Store")
	return snap, ownPostLewisID, nil
}

// keeperHiredWanderedToOwnPost — Lewis back inside his own Workshop while the job
// holds him at the Inn (16:11 in the live trace). The labor cue's "head back
// there" is the one movement voice; the at-post stabilizer must not tell him to
// stay and look after his work.
func keeperHiredWanderedToOwnPost() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	lewis, _, snap := laborOwnPostBase()
	lewis.InsideStructureID = ownPostWorkshop
	return snap, ownPostLewisID, []sim.WarrantMeta{{
		TriggerActorID: ownPostLewisID,
		Reason:         sim.ReturnToPostWarrantReason{},
		OccurredAt:     snap.PublishedAt,
	}}
}

// keeperHiredEnRoute — Lewis has accepted the job and is walking to the Inn
// (EnRoute: the work window starts when he arrives with Hannah there). The
// relocation cue "make your way to their workplace" is the one movement voice;
// the duty steer must not send him to his Workshop instead.
func keeperHiredEnRoute() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	lewis, _, snap := laborOwnPostBase()
	lewis.State = sim.StateIdle
	lewis.InsideStructureID = ""
	lewis.Pos = sim.TilePos{X: -60, Y: -96}
	o := snap.LaborLedger[129]
	o.State = sim.LaborStateEnRoute
	o.WorkingUntil = nil
	return snap, ownPostLewisID, nil
}

// TestGoldensHeldKeeperKeepsLaborCue: the LLM-1106 fixtures keep the labor cue
// that is meant to be the single movement voice, and the anchors carry no tail
// of their own. The invariant below checks what must be absent; this checks the
// one voice that must be present, so a change that silenced both would not pass.
func TestGoldensHeldKeeperKeepsLaborCue(t *testing.T) {
	byName := map[string]perceptionScenario{}
	for _, sc := range perceptionScenarios {
		byName[sc.name] = sc
	}
	cases := map[string]string{
		"keeper_hired_at_employer_post":     "Stay with it until it's done",
		"keeper_hired_employer_away":        "follow after them with move_to",
		"keeper_hired_wandered_to_own_post": "Head back there with move_to",
		"keeper_hired_en_route":             "make your way to their workplace",
	}
	for name, cue := range cases {
		sc, ok := byName[name]
		if !ok {
			t.Fatalf("scenario %q is missing from the matrix", name)
		}
		out := renderScenario(sc)
		if !strings.Contains(out, cue) {
			t.Errorf("%s: the labor cue %q is gone from the prompt", name, cue)
		}
		for _, tail := range []string{"whenever you wish", "head home after you close"} {
			if strings.Contains(out, tail) {
				t.Errorf("%s: held by a job, but the anchors still say %q", name, tail)
			}
		}
	}
}

// TestGoldensNoDutyMovementWhileHeldByJob is the LLM-1106 cross-scenario
// invariant: whenever a hired job holds the subject (a Working job at an
// employer's post, or an accepted job he is walking to), the duty steer issues no
// movement instruction. The labor cue is the single movement voice. Checked on
// the built payload (the steer is one of its fact arms or absent) and on the
// rendered prompt (no to-post line carrying a destination, no "stay and look
// after your work"). Both markers are render.go's own constants, so a reword
// keeps the test live. Applicability is decided outside the subtests, and the test
// fails rather than passing vacuously when no scenario applies.
func TestGoldensNoDutyMovementWhileHeldByJob(t *testing.T) {
	var held []perceptionScenario
	for _, sc := range perceptionScenarios {
		snap, actorID, _ := sc.build()
		if laborHoldsSubject(snap, actorID) {
			held = append(held, sc)
		}
	}
	// The three LLM-1106 fixtures are the ones that put a duty steer beside the
	// labor cue; require them, so the invariant cannot go vacuous on a rename.
	want := map[string]bool{
		"keeper_hired_at_employer_post":     false,
		"keeper_hired_employer_away":        false,
		"keeper_hired_wandered_to_own_post": false,
		"keeper_hired_en_route":             false,
	}
	for _, sc := range held {
		if _, ok := want[sc.name]; ok {
			want[sc.name] = true
		}
	}
	for name, seen := range want {
		if !seen {
			t.Fatalf("scenario %q is missing or no longer holds its subject — the LLM-1106 invariant would go vacuous", name)
		}
	}
	for _, sc := range held {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			p := Build(snap, actorID, warrants)
			if v := p.DutySteer; v != nil {
				fact := v.AwayFromPost || v.PreShift || v.ClosedForDay || (v.AtPost && v.HeldByJob)
				if !fact || v.ToWork || v.TargetID != "" {
					t.Errorf("held by a job, but the duty steer is a movement arm: %+v", v)
				}
			}
			out := combinedPrompt(Render(p, DefaultRenderConfig()))
			for _, line := range strings.Split(out, "\n") {
				if strings.Contains(line, dutySteerToPostMarker) && strings.Contains(line, "(destination:") {
					t.Errorf("held by a job, but the prompt yanks him to his post: %q", line)
				}
			}
			if strings.Contains(out, dutySteerStayMarker) {
				t.Errorf("held by a job, but the prompt tells him to %q", dutySteerStayMarker)
			}
			// The anchors tails: literals, kept live by the unheld controls in
			// TestRenderAnchors_HeldByJobDropsMoveTails.
			for _, tail := range []string{"whenever you wish", "head home after you close"} {
				if strings.Contains(out, tail) {
					t.Errorf("held by a job, but the anchors still say %q", tail)
				}
			}
		})
	}
}
