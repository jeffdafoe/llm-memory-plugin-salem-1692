package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

func dutyMinPtr(n int) *int { return &n }

// dutySnap builds a minimal snapshot carrying the village clock + dawn/dusk
// window the duty-steer cue reads.
func dutySnap(nowMin, dawn, dusk int) *sim.Snapshot {
	m := nowMin
	return &sim.Snapshot{LocalMinuteOfDay: &m, DawnMinute: dawn, DuskMinute: dusk, DawnDuskMinuteOK: true}
}

var dutyAnchors = &AnchorsView{
	WorkID: "tavern", WorkLabel: "the Tavern",
	HomeID: "cottage", HomeLabel: "Ellis Cottage",
}

// dutySteer wraps buildDutySteer with the no-suppression defaults (no actor id,
// no restock errand, no forage errand, no upkeep errand) for the pre-Option-B
// decision-table tests; the ZBBS-HOME-400 / LLM-90 / LLM-277 suppression signals
// get their own dedicated tests.
func dutySteer(snap *sim.Snapshot, a *sim.ActorSnapshot, anchors *AnchorsView) *DutySteerView {
	return buildDutySteer(snap, "", a, anchors, false, ForageErrandNone, false)
}

// TestMinuteInWindow covers the half-open window check incl. wrap-midnight and
// the empty (start==end) window. ZBBS-HOME-352.
func TestMinuteInWindow(t *testing.T) {
	cases := []struct {
		start, end, now int
		want            bool
	}{
		{420, 1140, 420, true},   // start inclusive
		{420, 1140, 1139, true},  // before end
		{420, 1140, 1140, false}, // end exclusive
		{420, 1140, 419, false},  // before start
		{960, 180, 1000, true},   // wrap: evening on-shift
		{960, 180, 60, true},     // wrap: after midnight, still on
		{960, 180, 960, true},    // wrap: at start
		{960, 180, 180, false},   // wrap: end exclusive
		{960, 180, 500, false},   // wrap: midday off
		{600, 600, 600, false},   // empty window is never on
	}
	for _, c := range cases {
		if got := minuteInWindow(c.start, c.end, c.now); got != c.want {
			t.Errorf("minuteInWindow(%d,%d,%d) = %v, want %v", c.start, c.end, c.now, got, c.want)
		}
	}
}

// TestBuildDutySteer exercises the cue's decision table. ZBBS-HOME-352.
func TestBuildDutySteer(t *testing.T) {
	agentSched := func(inside sim.StructureID) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind:              sim.KindNPCStateful,
			ScheduleStartMin:  dutyMinPtr(960), // 16:00
			ScheduleEndMin:    dutyMinPtr(180), // 03:00 (wrap)
			InsideStructureID: inside,
		}
	}

	t.Run("on shift, away from work -> toWork", func(t *testing.T) {
		v := dutySteer(dutySnap(1100, 420, 1140), agentSched("general_store"), dutyAnchors)
		if v == nil || !v.ToWork || v.TargetID != "tavern" || v.TargetLabel != "the Tavern" {
			t.Fatalf("want toWork=tavern, got %+v", v)
		}
	})
	t.Run("on shift, at work -> atPost stabilizer (ZBBS-WORK-431)", func(t *testing.T) {
		v := dutySteer(dutySnap(1100, 420, 1140), agentSched("tavern"), dutyAnchors)
		if v == nil || !v.AtPost || v.ToWork {
			t.Fatalf("want atPost stabilizer at post, got %+v", v)
		}
		// LLM-40: the stabilizer carries the effective close time (schedule end).
		if v.ShiftEndMin == nil || *v.ShiftEndMin != 180 {
			t.Fatalf("want ShiftEndMin=180 (03:00 schedule end), got %v", v.ShiftEndMin)
		}
	})
	t.Run("on shift, at work, forage errand -> atPost with ForageErrand (LLM-90)", func(t *testing.T) {
		// Same at-post stabilizer, but a bare sell-shelf (an actionable forage errand →
		// render flips the stay-put line for a step-out-and-return one). Still AtPost
		// (the post is her home base) — the kind only modifies the rendered line.
		//
		// The kind travels through UNCHANGED (LLM-622): buildDutySteer must not
		// collapse it back to a yes/no, or render loses the distinction between the
		// grower's own bushes and an unowned commons source.
		for _, kind := range []ForageErrandKind{ForageErrandOwnBushes, ForageErrandFreeSources} {
			v := buildDutySteer(dutySnap(1100, 420, 1140), "prudence", agentSched("tavern"), dutyAnchors, false, kind, false)
			if v == nil || !v.AtPost || v.ToWork || v.ForageErrand != kind {
				t.Fatalf("want atPost stabilizer carrying ForageErrand %d, got %+v", kind, v)
			}
		}
	})
	// The off-shift cases sit at 05:00 — after the 03:00 close, before the 07:00
	// dawn — the post-shift wind-down. 10:00 is the pre-shift morning (LLM-707).
	t.Run("off shift, away from home -> home", func(t *testing.T) {
		v := dutySteer(dutySnap(300, 420, 1140), agentSched("tavern"), dutyAnchors)
		if v == nil || v.ToWork || v.TargetID != "cottage" {
			t.Fatalf("want home=cottage, got %+v", v)
		}
	})
	t.Run("off shift, at home -> nil", func(t *testing.T) {
		if v := dutySteer(dutySnap(300, 420, 1140), agentSched("cottage"), dutyAnchors); v != nil {
			t.Fatalf("want nil (at home), got %+v", v)
		}
	})
	t.Run("unscheduled NPC uses dawn/dusk window", func(t *testing.T) {
		a := &sim.ActorSnapshot{Kind: sim.KindNPCShared, InsideStructureID: "general_store"}
		v := dutySteer(dutySnap(600, 420, 1140), a, dutyAnchors) // 10:00 in [07:00,19:00)
		if v == nil || !v.ToWork {
			t.Fatalf("want toWork via dawn/dusk fallback, got %+v", v)
		}
	})
	t.Run("unscheduled + unknown window -> nil", func(t *testing.T) {
		a := &sim.ActorSnapshot{Kind: sim.KindNPCShared, InsideStructureID: "general_store"}
		if v := dutySteer(dutySnap(600, 0, 0), a, dutyAnchors); v != nil {
			t.Fatalf("want nil (no schedule, no window), got %+v", v)
		}
	})
	t.Run("degenerate dawn==dusk window -> nil", func(t *testing.T) {
		a := &sim.ActorSnapshot{Kind: sim.KindNPCShared, InsideStructureID: "general_store"}
		if v := dutySteer(dutySnap(600, 720, 720), a, dutyAnchors); v != nil {
			t.Fatalf("want nil (empty dawn==dusk window), got %+v", v)
		}
	})
	t.Run("partial dawn/dusk parse (OK=false) -> nil", func(t *testing.T) {
		a := &sim.ActorSnapshot{Kind: sim.KindNPCShared, InsideStructureID: "general_store"}
		m := 600
		// dawn parsed, dusk failed → OK=false → must not derive a bogus window.
		snap := &sim.Snapshot{LocalMinuteOfDay: &m, DawnMinute: 420, DuskMinute: 0, DawnDuskMinuteOK: false}
		if v := dutySteer(snap, a, dutyAnchors); v != nil {
			t.Fatalf("want nil (partial parse, OK=false), got %+v", v)
		}
	})
	t.Run("partial schedule (end nil) falls back to dawn/dusk", func(t *testing.T) {
		// Only ScheduleStartMin set → not "both bounds" → uses the dawn/dusk
		// window [07:00,19:00); now=10:00 is on-shift → toWork.
		a := &sim.ActorSnapshot{Kind: sim.KindNPCStateful, ScheduleStartMin: dutyMinPtr(960), InsideStructureID: "general_store"}
		if v := dutySteer(dutySnap(600, 420, 1140), a, dutyAnchors); v == nil || !v.ToWork {
			t.Fatalf("want toWork via dawn/dusk fallback (partial schedule), got %+v", v)
		}
	})
	t.Run("PC -> nil", func(t *testing.T) {
		a := agentSched("general_store")
		a.Kind = sim.KindPC
		if v := dutySteer(dutySnap(1100, 420, 1140), a, dutyAnchors); v != nil {
			t.Fatalf("want nil (PC out of scope), got %+v", v)
		}
	})
	t.Run("nil clock -> nil", func(t *testing.T) {
		snap := &sim.Snapshot{DawnMinute: 420, DuskMinute: 1140} // LocalMinuteOfDay nil
		if v := dutySteer(snap, agentSched("general_store"), dutyAnchors); v != nil {
			t.Fatalf("want nil (clock unknown), got %+v", v)
		}
	})
	t.Run("nil actor -> nil (no panic)", func(t *testing.T) {
		// Pins the guard-ordering fix: the a.Kind deref must not run before the
		// nil check (code_review, HOME-400 Option B).
		if v := dutySteer(dutySnap(1100, 420, 1140), nil, dutyAnchors); v != nil {
			t.Fatalf("want nil (nil actor), got %+v", v)
		}
	})
	t.Run("nil snapshot -> nil", func(t *testing.T) {
		if v := dutySteer(nil, agentSched("general_store"), dutyAnchors); v != nil {
			t.Fatalf("want nil (nil snapshot), got %+v", v)
		}
	})
	t.Run("nil anchors -> nil", func(t *testing.T) {
		if v := dutySteer(dutySnap(1100, 420, 1140), agentSched("general_store"), nil); v != nil {
			t.Fatalf("want nil (no anchors), got %+v", v)
		}
	})
}

// TestBuildDutyPending — ZBBS-HOME-442. The pre-suppression "to-work duty
// applies" predicate the noop-skip gate consumes. The load-bearing case is the
// divergence — the to-work STEER is nil but duty-pending stays true — which keeps
// the gate from skip-locking an off-post NPC (the Josiah HOME-441 failure). Since
// ZBBS-HOME-463 that divergence is driven by a RED need (or a restock errand /
// pending offer), not a mild need: a mild need now renders the steer, so steer and
// duty-pending agree there.
func TestBuildDutyPending(t *testing.T) {
	agentSched := func(inside sim.StructureID) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind:              sim.KindNPCStateful,
			ScheduleStartMin:  dutyMinPtr(540),  // 9:00
			ScheduleEndMin:    dutyMinPtr(1260), // 21:00
			InsideStructureID: inside,
		}
	}

	t.Run("off-post on-shift -> pending", func(t *testing.T) {
		if !buildDutyPending(dutySnap(600, 420, 1140), agentSched(""), dutyAnchors) {
			t.Fatal("want duty-pending for an off-post on-shift agent")
		}
	})
	t.Run("mild need: steer renders AND duty pending (no divergence since HOME-463)", func(t *testing.T) {
		// HOME-463 removed the Option B mild-need steer suppression, so at mild the
		// to-work steer renders — steer and duty-pending now agree (no divergence).
		snap := dutySnap(600, 420, 1140)
		snap.NeedThresholds = sim.DefaultNeedThresholds()
		a := agentSched("")
		a.Needs = map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold - 4} // mild band
		if v := buildDutySteer(snap, "", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("a mild need must NOT nil the to-work steer since HOME-463, got %+v", v)
		}
		if !buildDutyPending(snap, a, dutyAnchors) {
			t.Fatal("want duty-pending for an off-post on-shift agent")
		}
	})
	t.Run("red need: steer suppressed, duty still pending", func(t *testing.T) {
		// The red-need gate (HOME-362) is deliberately NOT mirrored here —
		// duty-pending is a pure "duty applies" predicate. Harmless to the
		// gate: a red need already opens it via the needs condition.
		snap := dutySnap(600, 420, 1140)
		snap.NeedThresholds = sim.DefaultNeedThresholds()
		a := agentSched("")
		a.Needs = map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold + 2}
		if v := buildDutySteer(snap, "", a, dutyAnchors, false, ForageErrandNone, false); v != nil {
			t.Fatalf("precondition: red need must nil the steer, got %+v", v)
		}
		if !buildDutyPending(snap, a, dutyAnchors) {
			t.Fatal("want duty-pending at red (pure predicate)")
		}
	})
	t.Run("at post -> not pending", func(t *testing.T) {
		if buildDutyPending(dutySnap(600, 420, 1140), agentSched("tavern"), dutyAnchors) {
			t.Fatal("want no duty-pending at post")
		}
	})
	t.Run("off shift -> not pending", func(t *testing.T) {
		if buildDutyPending(dutySnap(300, 420, 1140), agentSched(""), dutyAnchors) {
			t.Fatal("want no duty-pending off shift (5:00 before a 9:00 start)")
		}
	})
	t.Run("unscheduled NPC uses dawn/dusk window", func(t *testing.T) {
		a := &sim.ActorSnapshot{Kind: sim.KindNPCShared, InsideStructureID: ""}
		if !buildDutyPending(dutySnap(600, 420, 1140), a, dutyAnchors) {
			t.Fatal("want duty-pending via dawn/dusk fallback")
		}
	})
	t.Run("unscheduled + unknown window -> not pending", func(t *testing.T) {
		a := &sim.ActorSnapshot{Kind: sim.KindNPCShared, InsideStructureID: ""}
		if buildDutyPending(dutySnap(600, 0, 0), a, dutyAnchors) {
			t.Fatal("want no duty-pending without a usable window")
		}
	})
	t.Run("no work anchor -> not pending", func(t *testing.T) {
		anchors := &AnchorsView{HomeID: "cottage", HomeLabel: "Ellis Cottage"}
		if buildDutyPending(dutySnap(600, 420, 1140), agentSched(""), anchors) {
			t.Fatal("want no duty-pending without a work anchor")
		}
	})
	t.Run("PC -> not pending", func(t *testing.T) {
		a := agentSched("")
		a.Kind = sim.KindPC
		if buildDutyPending(dutySnap(600, 420, 1140), a, dutyAnchors) {
			t.Fatal("want no duty-pending for a PC")
		}
	})
	t.Run("nil clock / nil actor / nil snap / nil anchors -> not pending", func(t *testing.T) {
		noClock := &sim.Snapshot{DawnMinute: 420, DuskMinute: 1140, DawnDuskMinuteOK: true}
		if buildDutyPending(noClock, agentSched(""), dutyAnchors) {
			t.Fatal("want no duty-pending with a nil clock")
		}
		if buildDutyPending(dutySnap(600, 420, 1140), nil, dutyAnchors) {
			t.Fatal("want no duty-pending with a nil actor")
		}
		if buildDutyPending(nil, agentSched(""), dutyAnchors) {
			t.Fatal("want no duty-pending with a nil snapshot")
		}
		if buildDutyPending(dutySnap(600, 420, 1140), agentSched(""), nil) {
			t.Fatal("want no duty-pending with nil anchors")
		}
	})
}

// TestBuildDutySteer_MidMealSuppressesGoHome — ZBBS-WORK-386. The off-shift
// "head home now" cue yields while the NPC holds a live item-source dwell credit
// (mid-meal), so it isn't prompted to abandon the meal mid-dwell (the Prudence
// stew walk-away). Object-source dwell (resting at a tree/well) is out of scope
// and does not suppress.
func TestBuildDutySteer_MidMealSuppressesGoHome(t *testing.T) {
	// Off shift (now=05:00 vs schedule 16:00-03:00 wrap, before dawn — the post-shift
	// wind-down, not the LLM-707 pre-shift morning), away from home → go-home arm.
	base := func() *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind:              sim.KindNPCStateful,
			ScheduleStartMin:  dutyMinPtr(960),
			ScheduleEndMin:    dutyMinPtr(180),
			InsideStructureID: "tavern",
		}
	}

	// Precondition: with no dwell, the go-home cue fires.
	if v := dutySteer(dutySnap(300, 420, 1140), base(), dutyAnchors); v == nil || v.ToWork || v.TargetID != "cottage" {
		t.Fatalf("precondition: want home=cottage, got %+v", v)
	}

	// A live item-source dwell credit (mid-meal) suppresses the go-home cue.
	eating := base()
	eating.DwellCredits = map[sim.DwellCreditKey]*sim.DwellCredit{
		{ObjectID: "tavern", Attribute: "hunger", Source: sim.DwellSourceItem}: {
			ObjectID: "tavern", Attribute: "hunger", Source: sim.DwellSourceItem,
		},
	}
	if v := dutySteer(dutySnap(300, 420, 1140), eating, dutyAnchors); v != nil {
		t.Errorf("mid-meal should suppress the go-home cue, got %+v", v)
	}

	// An object-source dwell (resting) is out of scope — the go-home cue still fires.
	resting := base()
	resting.DwellCredits = map[sim.DwellCreditKey]*sim.DwellCredit{
		{ObjectID: "well", Attribute: "thirst", Source: sim.DwellSourceObject}: {
			ObjectID: "well", Attribute: "thirst", Source: sim.DwellSourceObject,
		},
	}
	if v := dutySteer(dutySnap(300, 420, 1140), resting, dutyAnchors); v == nil || v.ToWork {
		t.Errorf("object-source dwell should NOT suppress the go-home cue, got %+v", v)
	}
}

// wantNoYank asserts the mid-business suppression contract as LLM-620 amended it:
// the to-work YANK is held off, and what remains is the status-only AwayFromPost
// arm — never a movement instruction, never a destination id.
//
// These cases returned nil outright before LLM-620, which suppressed more than the
// yank: it removed the only text tying the ambient hour to the actor's own shift,
// and the model then invented one ("Morning's come", live, at 18:10 mid-shift).
// Asserting the arm's PRESENCE here is what stops a future simplification from
// quietly restoring the nil and the confabulation with it.
func wantNoYank(t *testing.T, v *DutySteerView, why string) {
	t.Helper()
	switch {
	case v == nil:
		t.Fatalf("want the status-only away-from-post arm (%s), got nil — the shift fact must survive the suppression", why)
	case v.ToWork:
		t.Fatalf("want no to-work yank (%s), got ToWork set: %+v", why, v)
	case !v.AwayFromPost:
		t.Fatalf("want AwayFromPost set (%s), got %+v", why, v)
	case v.TargetID != "":
		t.Fatalf("the status arm must carry no destination id (%s) — that token is what the model echoes into move_to: %+v", why, v)
	}
}

// TestBuildDutySteer_OptionBSuppression — ZBBS-HOME-400, amended by ZBBS-HOME-463
// and LLM-620. The to-work cue is suppressed while the agent is mid-business — an
// active restock errand or a pending outgoing offer — matching the shift-duty
// warrant, and what renders instead is the status-only arm (wantNoYank). A RED need
// suppresses both arms via the separate gate above and still yields nil, because
// there duty framing itself is unwanted, not merely its imperative. A merely MILD
// need no longer suppresses the commute (HOME-463). The go-home arm is never
// suppressed by these signals.
func TestBuildDutySteer_OptionBSuppression(t *testing.T) {
	// On-shift (now 18:20 in [16:00,03:00)), away from work — the baseline that
	// fires the to-work cue when no suppressor is present.
	onShiftAway := func() (*sim.Snapshot, *sim.ActorSnapshot) {
		return dutySnap(1100, 420, 1140), &sim.ActorSnapshot{
			Kind:              sim.KindNPCStateful,
			ScheduleStartMin:  dutyMinPtr(960),
			ScheduleEndMin:    dutyMinPtr(180),
			InsideStructureID: "general_store",
		}
	}

	t.Run("baseline (no suppressor) -> toWork", func(t *testing.T) {
		snap, a := onShiftAway()
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork with no suppressor, got %+v", v)
		}
	})
	t.Run("active restock errand suppresses toWork", func(t *testing.T) {
		snap, a := onShiftAway()
		wantNoYank(t, buildDutySteer(snap, "moses", a, dutyAnchors, true, ForageErrandNone, false), "restock errand")
	})
	t.Run("active forage errand suppresses toWork (LLM-90)", func(t *testing.T) {
		// A grower walking out to restock a bare shelf is the harvest-side twin of the
		// restock errand — the trip away from post IS the errand, so the to-work yank
		// must defer it too (else it drags her back before she reaches the bushes).
		//
		// BOTH kinds defer it (LLM-622). Whose stock she is fetching decides only the
		// at-post wording; the walk is the same walk. Without the free-source case a
		// later narrowing back to owned bushes would keep the wording fix and quietly
		// reintroduce the commute oscillation for a commons forager (code_review).
		for _, kind := range []ForageErrandKind{ForageErrandOwnBushes, ForageErrandFreeSources} {
			snap, a := onShiftAway()
			wantNoYank(t, buildDutySteer(snap, "moses", a, dutyAnchors, false, kind, false), "forage errand")
		}
	})
	t.Run("an out-of-range forage kind does NOT suppress toWork (LLM-622)", func(t *testing.T) {
		// ForageErrandKind.Errand() is a closed whitelist, so a value render has no arm
		// for cannot suppress the yank. Suppressing without reframing would leave the
		// actor off post with nothing in the prompt accounting for it — the LLM-620
		// shape. Unreachable from ActionableErrand; pinned because the type is exported.
		snap, a := onShiftAway()
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandKind(200), false); v == nil || !v.ToWork {
			t.Fatalf("an unrecognised forage kind must fail closed to the ordinary yank, got %+v", v)
		}
	})
	t.Run("active upkeep errand suppresses toWork (LLM-277)", func(t *testing.T) {
		// An owner who has left her post to buy nails to mend her worn business
		// (StallRepairBuy) or the shovels the season owes (FarmUpkeep) is on a supply
		// errand — the walk to the smith IS the errand, the buy-side twin of restock —
		// so the to-work yank must defer it, else she is dragged home before she buys.
		snap, a := onShiftAway()
		wantNoYank(t, buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, true), "upkeep errand")
	})
	t.Run("mild (sub-red) need does NOT suppress toWork", func(t *testing.T) {
		snap, a := onShiftAway()
		// hunger 10 with the default red threshold (20) is MILD ([8,20)). Since
		// HOME-463 only a RED need defers the commute, so a peckish NPC still
		// clocks in (the mild gate that stranded chronically-needy NPCs is gone).
		a.Needs = map[sim.NeedKey]int{"hunger": 10}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (mild need must NOT suppress since HOME-463), got %+v", v)
		}
	})
	// Moses James cycle (2026-06-24): a felt (sub-red) need ALONE doesn't suppress
	// (above), but once the NPC has walked to a source it can use right here, the
	// to-work yank must hold off so it can finish — else it ping-pongs post<->source
	// without ever consuming until the need goes red. atResolvableSatiationSource.
	t.Run("at a free source for a felt need suppresses toWork", func(t *testing.T) {
		snap, a := onShiftAway()
		a.Pos = sim.WorldToTile(0, 0)
		a.Needs = map[sim.NeedKey]int{"thirst": 11} // felt (>= floor 10), not red (< 12)
		snap.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
			"well": thirstWell("well", "Well", 0, 0, -8), // at the actor's tile
		}
		wantNoYank(t, buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false), "at a free water source — finish the errand")
	})
	t.Run("at a vendor for a felt need WITH coins suppresses toWork", func(t *testing.T) {
		snap, a := onShiftAway() // a.InsideStructureID = "general_store"
		a.Needs = map[sim.NeedKey]int{"thirst": 11}
		a.Coins = 20
		seller := &sim.ActorSnapshot{WorkStructureID: "general_store", Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 9})}
		snap.Actors = map[sim.ActorID]*sim.ActorSnapshot{"moses": a, "wally": seller}
		snap.Structures = map[sim.StructureID]*sim.Structure{"general_store": {ID: "general_store", DisplayName: "General Store"}}
		snap.ItemKinds = foodDrinkCatalog()
		wantNoYank(t, buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false), "standing at a stall he can pay — finish the buy")
	})
	t.Run("at a paid vendor but BROKE does NOT suppress (HOME-463 guard)", func(t *testing.T) {
		snap, a := onShiftAway()
		a.Needs = map[sim.NeedKey]int{"thirst": 11}
		a.Coins = 0 // can't transact → march to work, don't park at the stall
		seller := &sim.ActorSnapshot{WorkStructureID: "general_store", Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 9})}
		snap.Actors = map[sim.ActorID]*sim.ActorSnapshot{"moses": a, "wally": seller}
		snap.Structures = map[sim.StructureID]*sim.Structure{"general_store": {ID: "general_store", DisplayName: "General Store"}}
		snap.ItemKinds = foodDrinkCatalog()
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (broke NPC at a paid stall still marches to work), got %+v", v)
		}
	})
	t.Run("a SILENT (sub-floor) need at a source does NOT suppress", func(t *testing.T) {
		snap, a := onShiftAway()
		a.Pos = sim.WorldToTile(0, 0)
		a.Needs = map[sim.NeedKey]int{"thirst": 9} // below the silent floor (10) → not felt
		snap.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
			"well": thirstWell("well", "Well", 0, 0, -8),
		}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (need below floor isn't felt — no errand to finish), got %+v", v)
		}
	})
	t.Run("own vendorship does NOT self-suppress (no other seller)", func(t *testing.T) {
		// The actor itself holds a satisfier and has a work structure, so it would
		// look like a vendor — but findVendorConsumables excludes the buyer as a
		// seller, so there is no buy path here and the yank must hold. Locks
		// eachVendorOffer's self-exclusion (the dutyAnchors work is "tavern", so
		// the actor at general_store is still away from its post).
		snap, a := onShiftAway()
		a.Needs = map[sim.NeedKey]int{"thirst": 11}
		a.Coins = 20
		a.WorkStructureID = "general_store"
		a.Goods = sim.GoodsOf(map[sim.ItemKind]int{"water": 9})
		snap.Actors = map[sim.ActorID]*sim.ActorSnapshot{"moses": a}
		snap.Structures = map[sim.StructureID]*sim.Structure{"general_store": {ID: "general_store", DisplayName: "General Store"}}
		snap.ItemKinds = foodDrinkCatalog()
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (own vendorship must not self-suppress), got %+v", v)
		}
	})
	t.Run("integration: buildSatiation offers the vendor AND buildDutySteer suppresses", func(t *testing.T) {
		// The actual Moses shape: on-shift, away from post, felt thirst, standing
		// at a paid vendor it can afford. The buy cue offers it and the duty steer
		// holds — locking the cue<->suppressor interaction, not buildDutySteer alone.
		snap, a := onShiftAway() // InsideStructureID = "general_store"
		a.Needs = map[sim.NeedKey]int{"thirst": 11}
		a.Coins = 20
		seller := &sim.ActorSnapshot{WorkStructureID: "general_store", Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 9})}
		snap.Actors = map[sim.ActorID]*sim.ActorSnapshot{"moses": a, "wally": seller}
		snap.Structures = map[sim.StructureID]*sim.Structure{"general_store": {ID: "general_store", DisplayName: "General Store"}}
		snap.ItemKinds = foodDrinkCatalog()
		sat := buildSatiation(snap, "moses", a)
		if sat == nil || len(sat.Needs) != 1 || len(sat.Needs[0].Vendors) != 1 {
			t.Fatalf("precondition: want the thirst vendor cue, got %+v", sat)
		}
		wantNoYank(t, buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false), "cue offers the buy here; duty must not yank him off it")
	})
	t.Run("red need suppresses toWork", func(t *testing.T) {
		snap, a := onShiftAway()
		// hunger 22 >= the red threshold (20) → caught by the red-need gate
		// (HOME-362) above the switch, which suppresses both duty arms.
		a.Needs = map[sim.NeedKey]int{"hunger": 22}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v != nil {
			t.Fatalf("want nil (red need suppresses to-work), got %+v", v)
		}
	})
	t.Run("pending outgoing offer suppresses toWork", func(t *testing.T) {
		snap, a := onShiftAway()
		snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{
			1: {BuyerID: "moses", State: sim.PayLedgerStatePending},
		}
		wantNoYank(t, buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false), "pending outgoing offer")
	})
	// ZBBS-WORK-431: a seller's active scene_quote addressed to the buyer is an
	// in-progress purchase — the buyer-side complement to the pending-outgoing-offer
	// suppressor — so the to-work yank holds off rather than dragging the buyer out
	// of the deal (the Prudence shop↔General-Store bounce).
	t.Run("offered quote to buyer suppresses toWork", func(t *testing.T) {
		snap, a := onShiftAway()
		snap.Quotes = map[sim.QuoteID]*sim.SceneQuote{
			2: {ID: 2, SellerID: "josiah", TargetBuyer: "moses", State: sim.SceneQuoteStateActive},
		}
		wantNoYank(t, buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false), "an offered quote to this buyer")
	})
	t.Run("a quote to SOMEONE ELSE does not suppress", func(t *testing.T) {
		snap, a := onShiftAway()
		snap.Quotes = map[sim.QuoteID]*sim.SceneQuote{
			2: {ID: 2, SellerID: "josiah", TargetBuyer: "hannah", State: sim.SceneQuoteStateActive},
		}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (another buyer's quote is irrelevant), got %+v", v)
		}
	})
	t.Run("a public (untargeted) quote does not suppress", func(t *testing.T) {
		snap, a := onShiftAway()
		snap.Quotes = map[sim.QuoteID]*sim.SceneQuote{
			2: {ID: 2, SellerID: "josiah", TargetBuyer: "", State: sim.SceneQuoteStateActive},
		}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (a public quote pins no particular buyer), got %+v", v)
		}
	})
	t.Run("a terminal (expired) quote does not suppress", func(t *testing.T) {
		snap, a := onShiftAway()
		snap.Quotes = map[sim.QuoteID]*sim.SceneQuote{
			2: {ID: 2, SellerID: "josiah", TargetBuyer: "moses", State: sim.SceneQuoteStateExpired},
		}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (an expired quote is irrelevant), got %+v", v)
		}
	})
	t.Run("a pending offer by SOMEONE ELSE does not suppress", func(t *testing.T) {
		snap, a := onShiftAway()
		snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{
			1: {BuyerID: "hannah", State: sim.PayLedgerStatePending},
		}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (another actor's offer is irrelevant), got %+v", v)
		}
	})
	t.Run("own NON-pending (accepted) offer does not suppress", func(t *testing.T) {
		// Only a Pending offer signals "waiting for the seller's accept_pay"; a
		// terminal entry must not keep suppressing the cue (code_review).
		snap, a := onShiftAway()
		snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{
			1: {BuyerID: "moses", State: sim.PayLedgerStateAccepted},
		}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (own terminal offer is irrelevant), got %+v", v)
		}
	})
	t.Run("a silent (sub-mild) need does not suppress", func(t *testing.T) {
		// hunger 5 is below the silent floor (8). Since HOME-463 no sub-red need
		// suppresses the to-work commute; this remains a valid lower-boundary case.
		snap, a := onShiftAway()
		a.Needs = map[sim.NeedKey]int{"hunger": 5}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, false, ForageErrandNone, false); v == nil || !v.ToWork {
			t.Fatalf("want toWork (sub-red need does not suppress), got %+v", v)
		}
	})
	t.Run("go-home arm is NOT suppressed by these signals", func(t *testing.T) {
		// Off-shift (now 05:00, after the 03:00 close and before dawn), away from home,
		// WITH a mild need + restock errand + own pending offer → still steers home.
		snap := dutySnap(300, 420, 1140)
		snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{
			1: {BuyerID: "moses", State: sim.PayLedgerStatePending},
		}
		a := &sim.ActorSnapshot{
			Kind:              sim.KindNPCStateful,
			ScheduleStartMin:  dutyMinPtr(960),
			ScheduleEndMin:    dutyMinPtr(180),
			InsideStructureID: "tavern",
			Needs:             map[sim.NeedKey]int{"hunger": 10},
		}
		if v := buildDutySteer(snap, "moses", a, dutyAnchors, true, ForageErrandNone, false); v == nil || v.ToWork || v.TargetID != "cottage" {
			t.Fatalf("want home=cottage (go-home arm not suppressed), got %+v", v)
		}
	})
}

// TestRenderDutySteer covers the prose for both directions, the label fallback,
// and the nil omission. ZBBS-HOME-352.
func TestRenderDutySteer(t *testing.T) {
	render := func(v *DutySteerView) string {
		var b strings.Builder
		renderDutySteer(&b, v)
		return b.String()
	}

	if got := render(nil); got != "" {
		t.Errorf("nil should render nothing, got %q", got)
	}

	work := render(&DutySteerView{ToWork: true, TargetID: "tavern", TargetLabel: "the Tavern"})
	if !strings.Contains(work, "working hours") || !strings.Contains(work, "the Tavern") || !strings.Contains(work, "destination: tavern") {
		t.Errorf("toWork prose missing pieces, got %q", work)
	}

	home := render(&DutySteerView{ToWork: false, TargetID: "cottage", TargetLabel: "Ellis Cottage"})
	if !strings.Contains(home, "head home to Ellis Cottage") || !strings.Contains(home, "destination: cottage") {
		t.Errorf("home prose missing pieces, got %q", home)
	}

	homeNoLabel := render(&DutySteerView{ToWork: false, TargetID: "cottage"})
	if !strings.Contains(homeNoLabel, "head home (destination: cottage)") {
		t.Errorf("home no-label fallback missing id, got %q", homeNoLabel)
	}

	// ZBBS-WORK-431: the at-post stabilizer is placeless (the actor is already
	// there) and tells it to stay and mind its work. LLM-337 dropped the explicit
	// "wait here ... wandering off" anti-wander pin (a weak-model crutch), so the
	// line carries the mild duty steer but no longer that pin.
	atPost := render(&DutySteerView{AtPost: true})
	if !strings.Contains(atPost, "at your post") || !strings.Contains(atPost, "stay and look after your work") {
		t.Errorf("atPost prose missing pieces, got %q", atPost)
	}
	if strings.Contains(atPost, "wandering off") {
		t.Errorf("atPost should no longer carry the removed anti-wander pin, got %q", atPost)
	}
	if strings.Contains(atPost, "destination") {
		t.Errorf("atPost prose should be placeless (no structure_id), got %q", atPost)
	}
	if strings.Contains(atPost, "you close at") {
		t.Errorf("atPost without ShiftEndMin should omit the close clause, got %q", atPost)
	}

	// LLM-40: with the effective close time set, the stabilizer states it
	// (period-voiced) so "stay open later" is a bounded decision.
	atPostClose := render(&DutySteerView{AtPost: true, ShiftEndMin: dutyMinPtr(1260)})
	if !strings.Contains(atPostClose, "you close at 9 in the evening") {
		t.Errorf("atPost with ShiftEndMin should state the close time, got %q", atPostClose)
	}

	// LLM-90: an at-post grower with a bare sell-shelf gets the step-out-and-return
	// line instead of the generic "stay and look after your work" steer, so the
	// stabilizer agrees with the "## Your own sources to restock from" cue rather than pinning
	// her against it. The close time still renders.
	atPostForage := render(&DutySteerView{AtPost: true, ForageErrand: ForageErrandOwnBushes, ShiftEndMin: dutyMinPtr(1260)})
	if !strings.Contains(atPostForage, "your shelves are bare") || !strings.Contains(atPostForage, "step out to your own land to restock") {
		t.Errorf("atPost+forage prose missing the step-out pieces, got %q", atPostForage)
	}
	if strings.Contains(atPostForage, "wandering off") {
		t.Errorf("atPost+forage must NOT pin with the 'wandering off' line, got %q", atPostForage)
	}
	if !strings.Contains(atPostForage, "you close at 9 in the evening") {
		t.Errorf("atPost+forage should still state the close time, got %q", atPostForage)
	}

	// LLM-622: the same step-out reframe for an errand whose only ripe stock is an
	// UNOWNED commons source must claim no ownership. The owned wording sat directly
	// above the "## Free sources you can gather from" section, which says no one owns
	// them — one line called the well the miller's bushes and the next did not.
	atPostWild := render(&DutySteerView{AtPost: true, ForageErrand: ForageErrandFreeSources, ShiftEndMin: dutyMinPtr(1260)})
	if !strings.Contains(atPostWild, "your shelves are bare") || !strings.Contains(atPostWild, "step out to gather what you need") {
		t.Errorf("atPost+wild-forage prose missing the step-out pieces, got %q", atPostWild)
	}
	if strings.Contains(atPostWild, "your own") {
		t.Errorf("atPost+wild-forage must not call an unowned source the subject's own, got %q", atPostWild)
	}
	if !strings.Contains(atPostWild, "you close at 9 in the evening") {
		t.Errorf("atPost+wild-forage should still state the close time, got %q", atPostWild)
	}

	// The none case falls through to the plain stabilizer — no step-out line at all.
	atPostNoErrand := render(&DutySteerView{AtPost: true, ForageErrand: ForageErrandNone, ShiftEndMin: dutyMinPtr(1260)})
	if !strings.Contains(atPostNoErrand, "stay and look after your work") || strings.Contains(atPostNoErrand, "step out") {
		t.Errorf("atPost with no forage errand must render the plain stabilizer, got %q", atPostNoErrand)
	}
}

// TestRender_DutySteerCarriesStructureID is the load-bearing contract test: the
// full rendered prompt must carry the duty target's structure_id so the model
// can act via move_to without depending on another section being present
// (code_review). ZBBS-HOME-352.
func TestRender_DutySteerCarriesStructureID(t *testing.T) {
	p := Payload{
		ActorID:   "moses",
		DutySteer: &DutySteerView{ToWork: true, TargetID: "tavern", TargetLabel: "the Tavern"},
	}
	out := Render(p, DefaultRenderConfig())
	if !strings.Contains(combinedPrompt(out), "destination: tavern") {
		t.Errorf("rendered prompt must carry the duty target structure_id, got:\n%s", combinedPrompt(out))
	}
}

// TestBuildDutySteer_OpenUntilSuppression — ZBBS-WORK-387. A stay_open "open
// until" commitment suppresses the off-shift wind-down cue, but yields to peak
// exhaustion (the needs floor wins) and is inert once lapsed.
func TestBuildDutySteer_OpenUntilSuppression(t *testing.T) {
	now := lodgingNow
	mkSnap := func() *sim.Snapshot {
		m := 600 // 10:00 — off the 16:00–03:00 schedule below
		return &sim.Snapshot{LocalMinuteOfDay: &m, PublishedAt: now, NeedThresholds: sim.DefaultNeedThresholds()}
	}
	base := func() *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind:              sim.KindNPCStateful,
			ScheduleStartMin:  dutyMinPtr(960),
			ScheduleEndMin:    dutyMinPtr(180),
			InsideStructureID: "tavern", // off-shift, away from home (cottage) → wind-down
			Needs:             map[sim.NeedKey]int{"tiredness": 0},
		}
	}

	// Precondition: no commitment → wind-down fires (home=cottage).
	if v := buildDutySteer(mkSnap(), "ez", base(), dutyAnchors, false, ForageErrandNone, false); v == nil || v.ToWork || v.TargetID != "cottage" {
		t.Fatalf("precondition: want home=cottage, got %+v", v)
	}

	// Unlapsed OpenUntil, not peak → suppressed.
	committed := base()
	committed.OpenUntil = ptrTime(now.Add(2 * time.Hour))
	if v := buildDutySteer(mkSnap(), "ez", committed, dutyAnchors, false, ForageErrandNone, false); v != nil {
		t.Errorf("OpenUntil (not peak) should suppress the wind-down, got %+v", v)
	}

	// At peak exhaustion the wind-down CUE is silenced by the red-need gate
	// (hasRedNeed, HOME-362) regardless of OpenUntil — peak is a strict subset of
	// red. The "peak overrides the commitment" property lives on the engine side
	// (the force-bed MarchHome), asserted in sim/stay_open_test.go; the cue layer
	// just goes quiet here.
	peak := base()
	peak.OpenUntil = ptrTime(now.Add(2 * time.Hour))
	peak.Needs["tiredness"] = 24
	if v := buildDutySteer(mkSnap(), "ez", peak, dutyAnchors, false, ForageErrandNone, false); v != nil {
		t.Errorf("at peak the wind-down cue should be silent (red-need gate), got %+v", v)
	}

	// Lapsed OpenUntil → inert.
	lapsed := base()
	lapsed.OpenUntil = ptrTime(now.Add(-time.Hour))
	if v := buildDutySteer(mkSnap(), "ez", lapsed, dutyAnchors, false, ForageErrandNone, false); v == nil || v.TargetID != "cottage" {
		t.Errorf("lapsed OpenUntil should not suppress, got %+v", v)
	}
}

// TestBuildDutySteer_LodgerWindsDownToInn — ZBBS-WORK-387. A lodger (no home,
// active ledger grant) winds down toward the inn it rents, with Lodging set.
func TestBuildDutySteer_LodgerWindsDownToInn(t *testing.T) {
	m := 600                                                                 // off-shift
	lodgerAnchors := &AnchorsView{WorkID: "smithy", WorkLabel: "The Smithy"} // no home
	subj := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		ScheduleStartMin:  dutyMinPtr(960),
		ScheduleEndMin:    dutyMinPtr(180),
		InsideStructureID: "smithy", // away from the inn
		WorkStructureID:   "smithy",
		RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
			{RoomID: 2, Source: sim.AccessSourceLedger}: ledgerAccess(2, 72*time.Hour),
		},
	}
	structs := map[sim.StructureID]*sim.Structure{"inn": innStructureN("inn", "Hannah's Inn", 1)}
	snap := &sim.Snapshot{LocalMinuteOfDay: &m, PublishedAt: lodgingNow, Structures: structs, NeedThresholds: sim.DefaultNeedThresholds()}

	v := buildDutySteer(snap, "ezekiel", subj, lodgerAnchors, false, ForageErrandNone, false)
	if v == nil || v.ToWork || v.TargetID != "inn" || !v.Lodging {
		t.Fatalf("want lodger wind-down to inn (Lodging=true), got %+v", v)
	}

	// Already at the inn → nil.
	subj.InsideStructureID = "inn"
	if v := buildDutySteer(snap, "ezekiel", subj, lodgerAnchors, false, ForageErrandNone, false); v != nil {
		t.Errorf("lodger at the inn should have no wind-down cue, got %+v", v)
	}
}

// TestBuildDutySteer_HomelessNudgeAtPost — ZBBS-WORK-387. A homeless keeper (no
// home, no grant) gets a placeless wind-down nudge (TargetID == "") only while
// still at its work post; off the post it gets nothing (recovery_options + the
// homeless rest floor take over).
func TestBuildDutySteer_HomelessNudgeAtPost(t *testing.T) {
	m := 600
	anchors := &AnchorsView{WorkID: "smithy", WorkLabel: "The Smithy"} // no home
	snap := &sim.Snapshot{LocalMinuteOfDay: &m, PublishedAt: lodgingNow, NeedThresholds: sim.DefaultNeedThresholds()}

	atPost := &sim.ActorSnapshot{
		Kind: sim.KindNPCStateful, ScheduleStartMin: dutyMinPtr(960), ScheduleEndMin: dutyMinPtr(180),
		WorkStructureID: "smithy", InsideStructureID: "smithy",
	}
	if v := buildDutySteer(snap, "vagrant", atPost, anchors, false, ForageErrandNone, false); v == nil || v.ToWork || v.TargetID != "" || v.Lodging {
		t.Fatalf("want placeless homeless wind-down (empty TargetID), got %+v", v)
	}

	offPost := &sim.ActorSnapshot{
		Kind: sim.KindNPCStateful, ScheduleStartMin: dutyMinPtr(960), ScheduleEndMin: dutyMinPtr(180),
		WorkStructureID: "smithy", InsideStructureID: "market",
	}
	if v := buildDutySteer(snap, "vagrant", offPost, anchors, false, ForageErrandNone, false); v != nil {
		t.Errorf("homeless off the post should get no wind-down cue, got %+v", v)
	}
}

func TestStayOpenReason(t *testing.T) {
	if r := stayOpenReason(true, false, false); !strings.Contains(r, "orders") {
		t.Errorf("owed-orders reason, got %q", r)
	}
	if r := stayOpenReason(false, true, false); !strings.Contains(r, "customer") {
		t.Errorf("co-present-buyer reason, got %q", r)
	}
	if r := stayOpenReason(false, false, true); !strings.Contains(r, "offer") {
		t.Errorf("pending-offer reason, got %q", r)
	}
	if r := stayOpenReason(false, true, true); !strings.Contains(r, "customer") {
		t.Errorf("a customer comes before an offer of his own, got %q", r)
	}
	if r := stayOpenReason(false, false, false); r != "" {
		t.Errorf("no signal → empty, got %q", r)
	}
	if r := stayOpenReason(true, true, true); !strings.Contains(r, "orders") {
		t.Errorf("owed orders should take precedence, got %q", r)
	}
}

// TestRenderDutySteer_WindDownVariants covers the ZBBS-WORK-387 prose: lodger,
// homeless (placeless), and the stay_open clause (encouraged + discretionary,
// both naming until_hour).
func TestRenderDutySteer_WindDownVariants(t *testing.T) {
	render := func(v *DutySteerView) string {
		var b strings.Builder
		renderDutySteer(&b, v)
		return b.String()
	}

	lodger := render(&DutySteerView{TargetID: "inn", TargetLabel: "Hannah's Inn", Lodging: true})
	if !strings.Contains(lodger, "rented room at Hannah's Inn") || !strings.Contains(lodger, "destination: inn") {
		t.Errorf("lodger prose missing pieces, got %q", lodger)
	}

	homeless := render(&DutySteerView{})
	if !strings.Contains(homeless, "find yourself a place to rest") || strings.Contains(homeless, "destination") {
		t.Errorf("homeless prose should be placeless, got %q", homeless)
	}

	enc := render(&DutySteerView{TargetID: "cottage", TargetLabel: "Ellis Cottage", OfferStayOpen: true, StayOpenReason: "you still have orders to deliver"})
	if !strings.Contains(enc, "stay_open") || !strings.Contains(enc, "until_hour") || !strings.Contains(enc, "orders to deliver") {
		t.Errorf("encouraged stay-open prose missing pieces, got %q", enc)
	}

	disc := render(&DutySteerView{TargetID: "cottage", TargetLabel: "Ellis Cottage", OfferStayOpen: true})
	if !strings.Contains(disc, "stay_open") || !strings.Contains(disc, "until_hour") {
		t.Errorf("discretionary stay-open prose missing pieces, got %q", disc)
	}
}

// TestBuildDutySteer_PreShiftMorning covers the LLM-707 arm: between dawn and the
// shift's opening the actor gets the status-only PreShift view wherever it stands —
// never the "working hours are over — head home" wind-down, never a destination.
// Live trigger: Elizabeth Ellis (9:30–18:30) at her farm before 9:30, sent home,
// pulled back by her own batch, a dozen or more round trips a morning.
func TestBuildDutySteer_PreShiftMorning(t *testing.T) {
	keeper := func(inside sim.StructureID) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind:              sim.KindNPCShared,
			ScheduleStartMin:  dutyMinPtr(570),  // 09:30
			ScheduleEndMin:    dutyMinPtr(1110), // 18:30
			WorkStructureID:   "tavern",
			InsideStructureID: inside,
		}
	}
	wantPreShift := func(t *testing.T, v *DutySteerView) {
		t.Helper()
		if v == nil || !v.PreShift || v.ToWork || v.AtPost || v.TargetID != "" {
			t.Fatalf("want status-only PreShift with no target, got %+v", v)
		}
		if v.ShiftStartMin == nil || *v.ShiftStartMin != 570 {
			t.Fatalf("want ShiftStartMin=570, got %v", v.ShiftStartMin)
		}
	}

	for _, inside := range []sim.StructureID{"tavern", "cottage", "general_store"} {
		t.Run("08:58 inside "+string(inside)+" -> PreShift", func(t *testing.T) {
			wantPreShift(t, dutySteer(dutySnap(538, 420, 1140), keeper(inside), dutyAnchors))
		})
	}
	t.Run("at dawn exactly -> PreShift", func(t *testing.T) {
		wantPreShift(t, dutySteer(dutySnap(420, 420, 1140), keeper("tavern"), dutyAnchors))
	})
	t.Run("a batch in the works at the post still reads PreShift", func(t *testing.T) {
		a := keeper("tavern")
		a.ProductionItem = "meat"
		wantPreShift(t, dutySteer(dutySnap(538, 420, 1140), a, dutyAnchors))
	})
	t.Run("before dawn, away from home -> wind-down home", func(t *testing.T) {
		v := dutySteer(dutySnap(390, 420, 1140), keeper("tavern"), dutyAnchors)
		if v == nil || v.PreShift || v.ToWork || v.TargetID != "cottage" {
			t.Fatalf("want home=cottage before dawn, got %+v", v)
		}
	})
	t.Run("at shift start -> on shift, not PreShift", func(t *testing.T) {
		v := dutySteer(dutySnap(570, 420, 1140), keeper("tavern"), dutyAnchors)
		if v == nil || !v.AtPost || v.PreShift {
			t.Fatalf("want AtPost at 09:30, got %+v", v)
		}
	})
	t.Run("after close, away from home -> wind-down home", func(t *testing.T) {
		v := dutySteer(dutySnap(1200, 420, 1140), keeper("tavern"), dutyAnchors)
		if v == nil || v.PreShift || v.ToWork || v.TargetID != "cottage" {
			t.Fatalf("want home=cottage after close, got %+v", v)
		}
	})
	t.Run("dawn/dusk window is never PreShift", func(t *testing.T) {
		a := &sim.ActorSnapshot{Kind: sim.KindNPCShared, InsideStructureID: "general_store"}
		if v := dutySteer(dutySnap(400, 420, 1140), a, dutyAnchors); v == nil || v.PreShift || v.TargetID != "cottage" {
			t.Fatalf("want wind-down home for an unscheduled actor before dawn, got %+v", v)
		}
	})
	t.Run("dawn/dusk unusable -> no PreShift, wind-down as before", func(t *testing.T) {
		m := 538
		snap := &sim.Snapshot{LocalMinuteOfDay: &m, DawnDuskMinuteOK: false}
		if v := dutySteer(snap, keeper("general_store"), dutyAnchors); v == nil || v.PreShift || v.TargetID != "cottage" {
			t.Fatalf("want wind-down home without a dawn, got %+v", v)
		}
	})
}

// TestBuildDutySteer_BatchAtPostSuppressesGoHome covers the LLM-707 mirror of
// shiftDutyTarget's mid-batch suppressor: off shift, at its own post with a batch
// in the works, the keeper gets no go-home line (the batch only advances there).
// Away from the post the batch is paused, so the wind-down stays live.
func TestBuildDutySteer_BatchAtPostSuppressesGoHome(t *testing.T) {
	// 05:00 against a 16:00–03:00 schedule: after close, before dawn.
	keeper := func(inside sim.StructureID) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind:              sim.KindNPCStateful,
			ScheduleStartMin:  dutyMinPtr(960),
			ScheduleEndMin:    dutyMinPtr(180),
			WorkStructureID:   "tavern",
			InsideStructureID: inside,
		}
	}
	idle := keeper("tavern")
	if v := dutySteer(dutySnap(300, 420, 1140), idle, dutyAnchors); v == nil || v.TargetID != "cottage" {
		t.Fatalf("precondition: idle keeper at post after close is sent home, got %+v", v)
	}
	busy := keeper("tavern")
	busy.ProductionItem = "ale"
	if v := dutySteer(dutySnap(300, 420, 1140), busy, dutyAnchors); v != nil {
		t.Errorf("a batch in the works at the post should suppress the go-home line, got %+v", v)
	}
	away := keeper("general_store")
	away.ProductionItem = "ale"
	if v := dutySteer(dutySnap(300, 420, 1140), away, dutyAnchors); v == nil || v.TargetID != "cottage" {
		t.Errorf("a paused batch away from the post should not suppress the go-home line, got %+v", v)
	}
}

// TestRenderDutySteer_PreShift covers the LLM-707 line: the opening hour, no
// destination, no stay_open, no "working hours are over".
func TestRenderDutySteer_PreShift(t *testing.T) {
	var b strings.Builder
	renderDutySteer(&b, &DutySteerView{PreShift: true, ShiftStartMin: dutyMinPtr(570)})
	got := b.String()
	if got != "Your working hours begin at 9:30 in the morning.\n\n" {
		t.Errorf("pre-shift line = %q", got)
	}
	var empty strings.Builder
	renderDutySteer(&empty, &DutySteerView{PreShift: true})
	if empty.String() != "" {
		t.Errorf("PreShift with no start should render nothing, got %q", empty.String())
	}
}
