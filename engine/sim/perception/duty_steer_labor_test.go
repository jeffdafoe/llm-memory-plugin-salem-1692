package perception

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// duty_steer_labor_test.go — LLM-1106. A keeper with an own on-shift post who
// takes a hired job at another keeper's post is held there by the job, and the
// labor cue is then the single movement voice. The duty steer keeps the shift
// fact (the hour, the close time) but issues no movement instruction of its own:
// no to-work yank with a destination, no at-post "stay and look after your work",
// no off-shift go-home. A post-less hire holds no one (LLM-982), so the normal
// steer stays for that case.

const (
	heldWorkerID   = sim.ActorID("lewis")
	heldEmployerID = sim.ActorID("hannah")
)

// heldJobSnap returns the duty-steer clock snapshot (dutySnap: now 18:20, inside
// the subject's 16:00–03:00 schedule) with a labor ledger holding one job of the
// given state for the subject. employerPost is the employer's WorkStructureID:
// "" makes it a post-less hire (sim.LaborHoldsWorker false).
func heldJobSnap(nowMin int, state sim.LaborLedgerState, employerPost sim.StructureID) *sim.Snapshot {
	snap := dutySnap(nowMin, 420, 1140)
	until := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)
	o := &sim.LaborOffer{ID: 1, WorkerID: heldWorkerID, EmployerID: heldEmployerID, State: state}
	if state == sim.LaborStateWorking {
		o.WorkingUntil = &until
	}
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{1: o}
	snap.Actors = map[sim.ActorID]*sim.ActorSnapshot{
		heldEmployerID: {Kind: sim.KindNPCStateful, WorkStructureID: employerPost},
	}
	return snap
}

// heldWorker is the subject: a scheduled agent (16:00–03:00) whose own post is
// dutyAnchors' tavern, standing wherever inside says.
func heldWorker(inside sim.StructureID) *sim.ActorSnapshot {
	return &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		ScheduleStartMin:  dutyMinPtr(960),
		ScheduleEndMin:    dutyMinPtr(180),
		InsideStructureID: inside,
	}
}

func TestBuildDutySteer_LaborHoldDefersMovement(t *testing.T) {
	t.Run("on shift, held at the employer's post -> status fact, no yank", func(t *testing.T) {
		snap := heldJobSnap(1100, sim.LaborStateWorking, "inn")
		v := buildDutySteer(snap, heldWorkerID, heldWorker("inn"), dutyAnchors, false, ForageErrandNone, false)
		wantNoYank(t, v, "held by a labor job")
		if !v.HeldByJob {
			t.Fatalf("want HeldByJob on the held to-work arm, got %+v", v)
		}
		if v.ShiftEndMin == nil || *v.ShiftEndMin != 180 {
			t.Fatalf("the status fact keeps the close time, got %v", v.ShiftEndMin)
		}
	})
	t.Run("on shift, held, wandered outdoors -> status fact, no yank", func(t *testing.T) {
		snap := heldJobSnap(1100, sim.LaborStateWorking, "inn")
		wantNoYank(t, buildDutySteer(snap, heldWorkerID, heldWorker(""), dutyAnchors, false, ForageErrandNone, false), "held, off both posts")
	})
	t.Run("on shift, en route to a job -> status fact, no yank", func(t *testing.T) {
		snap := heldJobSnap(1100, sim.LaborStateEnRoute, "inn")
		v := buildDutySteer(snap, heldWorkerID, heldWorker(""), dutyAnchors, false, ForageErrandNone, false)
		wantNoYank(t, v, "en route to a job")
		if !v.HeldByJob {
			t.Fatalf("want HeldByJob while en route, got %+v", v)
		}
	})
	t.Run("on shift, held, back at own post -> at-post fact, held", func(t *testing.T) {
		snap := heldJobSnap(1100, sim.LaborStateWorking, "inn")
		v := buildDutySteer(snap, heldWorkerID, heldWorker("tavern"), dutyAnchors, false, ForageErrandNone, false)
		if v == nil || !v.AtPost || !v.HeldByJob || v.ToWork || v.TargetID != "" {
			t.Fatalf("want AtPost+HeldByJob with no target, got %+v", v)
		}
		if v.ShiftEndMin == nil || *v.ShiftEndMin != 180 {
			t.Fatalf("the at-post fact keeps the close time, got %v", v.ShiftEndMin)
		}
	})
	t.Run("on shift, held, own post, forage errand -> still held (no step-out line)", func(t *testing.T) {
		snap := heldJobSnap(1100, sim.LaborStateWorking, "inn")
		v := buildDutySteer(snap, heldWorkerID, heldWorker("tavern"), dutyAnchors, false, ForageErrandOwnBushes, false)
		if v == nil || !v.AtPost || !v.HeldByJob {
			t.Fatalf("want AtPost+HeldByJob, got %+v", v)
		}
		if out := renderDutySteerString(v); strings.Contains(out, "step out") {
			t.Fatalf("a held worker must not be sent out to forage by the duty steer: %q", out)
		}
	})
	t.Run("off shift, held, away from home -> nil (no go-home voice)", func(t *testing.T) {
		// 05:00: after the 03:00 close, before the 07:00 dawn — the wind-down slot.
		snap := heldJobSnap(300, sim.LaborStateWorking, "inn")
		if v := buildDutySteer(snap, heldWorkerID, heldWorker("inn"), dutyAnchors, false, ForageErrandNone, false); v != nil {
			t.Fatalf("a held worker past his own close gets no go-home steer, got %+v", v)
		}
	})
	t.Run("off shift, held, at own post -> nil (no go-home, no stay-open)", func(t *testing.T) {
		snap := heldJobSnap(300, sim.LaborStateWorking, "inn")
		if v := buildDutySteer(snap, heldWorkerID, heldWorker("tavern"), dutyAnchors, false, ForageErrandNone, false); v != nil {
			t.Fatalf("want nil, got %+v", v)
		}
	})
	t.Run("pre-shift morning, held -> the pre-shift fact stands", func(t *testing.T) {
		// 10:00 is after dawn and before the 16:00 open: a fact with no verb.
		snap := heldJobSnap(600, sim.LaborStateWorking, "inn")
		v := buildDutySteer(snap, heldWorkerID, heldWorker("inn"), dutyAnchors, false, ForageErrandNone, false)
		if v == nil || !v.PreShift || v.TargetID != "" {
			t.Fatalf("want the PreShift fact, got %+v", v)
		}
	})
	t.Run("post-less hire holds no one -> normal to-work yank stays", func(t *testing.T) {
		snap := heldJobSnap(1100, sim.LaborStateWorking, "")
		v := buildDutySteer(snap, heldWorkerID, heldWorker("inn"), dutyAnchors, false, ForageErrandNone, false)
		if v == nil || !v.ToWork || v.HeldByJob || v.TargetID != "tavern" {
			t.Fatalf("a post-less hire must keep the normal to-work steer (LLM-982), got %+v", v)
		}
	})
	t.Run("post-less hire at own post -> normal stabilizer stays", func(t *testing.T) {
		snap := heldJobSnap(1100, sim.LaborStateWorking, "")
		v := buildDutySteer(snap, heldWorkerID, heldWorker("tavern"), dutyAnchors, false, ForageErrandNone, false)
		if v == nil || !v.AtPost || v.HeldByJob {
			t.Fatalf("want the normal AtPost stabilizer, got %+v", v)
		}
	})
	t.Run("unresolvable employer reads as held", func(t *testing.T) {
		// laborOfferHoldsWorker: an employer missing from the snapshot holds the
		// worker, the same as the reactor's laborPinsWorker.
		snap := heldJobSnap(1100, sim.LaborStateWorking, "inn")
		delete(snap.Actors, heldEmployerID)
		wantNoYank(t, buildDutySteer(snap, heldWorkerID, heldWorker("inn"), dutyAnchors, false, ForageErrandNone, false), "employer unresolvable")
	})
	t.Run("someone else's job does not hold the subject", func(t *testing.T) {
		snap := heldJobSnap(1100, sim.LaborStateWorking, "inn")
		snap.LaborLedger[1].WorkerID = "someone_else"
		if v := buildDutySteer(snap, heldWorkerID, heldWorker("inn"), dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want the normal to-work steer, got %+v", v)
		}
	})
	t.Run("a pending offer does not hold the subject", func(t *testing.T) {
		snap := heldJobSnap(1100, sim.LaborStatePending, "inn")
		if v := buildDutySteer(snap, heldWorkerID, heldWorker("inn"), dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want the normal to-work steer, got %+v", v)
		}
	})
}

// renderDutySteerString renders one duty-steer view on its own.
func renderDutySteerString(v *DutySteerView) string {
	var b strings.Builder
	renderDutySteer(&b, v)
	return b.String()
}

// TestRenderDutySteer_HeldAtPostIsAFact: the held at-post view states the hour
// and the close time and nothing else. Every at-post variant that sends the
// keeper somewhere or pins him in place yields to the hold, because the labor
// cue in the same prompt owns his movement.
func TestRenderDutySteer_HeldAtPostIsAFact(t *testing.T) {
	end := 1080 // 18:00
	base := func() *DutySteerView {
		return &DutySteerView{AtPost: true, HeldByJob: true, ShiftEndMin: &end}
	}
	variants := map[string]*DutySteerView{"plain": base()}
	for _, kind := range []ForageErrandKind{ForageErrandOwnBushes, ForageErrandFreeSources, ForageErrandHerd} {
		v := base()
		v.ForageErrand = kind
		variants[fmt.Sprintf("forage%d", kind)] = v
	}
	supply := base()
	supply.SupplyErrand = true
	variants["supply"] = supply
	elective := base()
	elective.SupplyErrand, elective.SupplyErrandElective = true, true
	variants["elective"] = elective
	workAway := base()
	workAway.WorkAway = true
	variants["workAway"] = workAway

	want := "It is your working hours and you are at your post (you close at " + sim.ClockHourProse(end) + ").\n\n"
	for name, v := range variants {
		if got := renderDutySteerString(v); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	// Without a close time the line still states the hour fact only.
	v := base()
	v.ShiftEndMin = nil
	if got := renderDutySteerString(v); got != "It is your working hours and you are at your post.\n\n" {
		t.Errorf("no close time: got %q", got)
	}
}

// TestBuild_EveningLeisureYieldsToLaborHold: the evening "tavern's open" cue is
// the off-shift go-home steer's stand-in on the evening window, so it yields to a
// job that holds the worker for the same reason the steer does. A post-less hire
// holds no one, so its invitation stands.
func TestBuild_EveningLeisureYieldsToLaborHold(t *testing.T) {
	snap, actorID, _ := homedWorkerEveningTavernOpen()
	if v := Build(snap, actorID, nil).EveningLeisure; !v.Invitation() {
		t.Fatal("control: the evening invitation must render with no job")
	}
	const employer = sim.ActorID("employer_for_1106")
	until := snap.PublishedAt.Add(2 * time.Hour)
	snap.Actors[employer] = &sim.ActorSnapshot{Kind: sim.KindNPCStateful, DisplayName: "Hannah Boggs", WorkStructureID: "tavern"}
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{
		1: {ID: 1, WorkerID: actorID, EmployerID: employer, State: sim.LaborStateWorking, WorkingUntil: &until},
	}
	if v := Build(snap, actorID, nil).EveningLeisure; v != nil {
		t.Fatalf("held by a job: the evening invitation must yield, got %+v", v)
	}
	snap.Actors[employer].WorkStructureID = ""
	if v := Build(snap, actorID, nil).EveningLeisure; !v.Invitation() {
		t.Fatalf("a post-less hire holds no one: the invitation must stand, got %+v", v)
	}
}

// TestRenderAnchors_HeldByJobDropsMoveTails: while a hired job holds the
// subject, every anchors arm keeps its places and ids but drops the tail that
// invites or directs a move. Each case first renders the same arm unheld and
// requires the tail there, so the check cannot pass on a reworded tail.
func TestRenderAnchors_HeldByJobDropsMoveTails(t *testing.T) {
	both := func() *AnchorsView {
		return &AnchorsView{WorkLabel: "Lewis's Workshop", WorkID: "workshop", HomeLabel: "Walker Residence", HomeID: "walker_residence"}
	}
	cases := []struct {
		name   string
		view   func() *AnchorsView
		atPost bool
		inside sim.StructureID
		tail   string
		keep   string
	}{
		{"same place, away", func() *AnchorsView {
			return &AnchorsView{WorkLabel: "Tavern", WorkID: "tavern", HomeLabel: "Tavern", HomeID: "tavern", SamePlace: true}
		}, false, "", "whenever you wish", "(destination: tavern)"},
		{"at own post on shift", both, true, "workshop", "head home after you close", "(destination: workshop)"},
		{"inside home", both, false, "walker_residence", "whenever you wish", "(destination: workshop)"},
		{"inside work off shift", both, false, "workshop", "whenever you wish", "(destination: walker_residence)"},
		{"work only, away", func() *AnchorsView {
			return &AnchorsView{WorkLabel: "Lewis's Workshop", WorkID: "workshop"}
		}, false, "", "whenever you wish", "(destination: workshop)"},
		{"home only, away", func() *AnchorsView {
			return &AnchorsView{HomeLabel: "Walker Residence", HomeID: "walker_residence"}
		}, false, "", "whenever you wish", "(destination: walker_residence)"},
	}
	for _, c := range cases {
		var unheld strings.Builder
		renderAnchors(&unheld, c.view(), c.atPost, c.inside)
		if !strings.Contains(unheld.String(), c.tail) {
			t.Fatalf("%s: control — the unheld line must carry %q, got %q", c.name, c.tail, unheld.String())
		}
		v := c.view()
		v.HeldByJob = true
		var held strings.Builder
		renderAnchors(&held, v, c.atPost, c.inside)
		out := held.String()
		if strings.Contains(out, c.tail) {
			t.Errorf("%s: held by a job, the anchors still say %q: %q", c.name, c.tail, out)
		}
		if !strings.Contains(out, c.keep) {
			t.Errorf("%s: held by a job, the anchors lost the fact %q: %q", c.name, c.keep, out)
		}
	}
}

// TestBuild_EnRouteHoldOffShift: an accepted job the worker is still walking to
// holds him too (code_review, round 2). Off shift on the evening, the unheld
// control renders the tavern invitation and an anchors invitation; with the job
// EnRoute both go and the relocation cue stands. Catches a future gate that
// reads only Working jobs.
func TestBuild_EnRouteHoldOffShift(t *testing.T) {
	snap, actorID, _ := homedWorkerEveningTavernOpen()
	control := Build(snap, actorID, nil)
	if !control.EveningLeisure.Invitation() {
		t.Fatal("control: the evening invitation must render with no job")
	}
	controlOut := combinedPrompt(Render(control, DefaultRenderConfig()))
	if !strings.Contains(controlOut, "whenever you wish") {
		t.Fatalf("control: the anchors must carry an invitation off shift, got:\n%s", controlOut)
	}
	const employer = sim.ActorID("employer_for_1106")
	snap.Actors[employer] = &sim.ActorSnapshot{Kind: sim.KindNPCStateful, DisplayName: "Hannah Boggs", WorkStructureID: "tavern"}
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{
		1: {ID: 1, WorkerID: actorID, EmployerID: employer, State: sim.LaborStateEnRoute},
	}
	p := Build(snap, actorID, nil)
	if p.EveningLeisure != nil {
		t.Errorf("en route to a job: the evening invitation must yield, got %+v", p.EveningLeisure)
	}
	if p.DutySteer != nil {
		t.Errorf("en route to a job off shift: no duty steer, got %+v", p.DutySteer)
	}
	out := combinedPrompt(Render(p, DefaultRenderConfig()))
	if strings.Contains(out, "whenever you wish") {
		t.Errorf("en route to a job: the anchors still invite a move:\n%s", out)
	}
	if !strings.Contains(out, "make your way to their workplace") {
		t.Errorf("en route to a job: the relocation cue is gone:\n%s", out)
	}
}
