package perception

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// hire_off_shift_golden_test.go — LLM-1203: an owner whose business is shut, and who
// is away from it, is not offered a hire for now: accept_work would send the hand to the
// shut post at once. What is left to him is a job for the next opening (LLM-1352).

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "owner_off_shift_in_tavern_hires_for_morning",
			summary: "LLM-1203: Elizabeth Ellis's farm closed at 18:30 and she sits in the Tavern at 19:16 with Constance " +
				"Scott, a worker. Live, she was offered the hire, asked for 'four hours of your morning', and Constance " +
				"was sent to the empty farm that night. The golden pins a cue that offers the next opening only.",
			build: ownerOffShiftInTavern,
		},
		perceptionScenario{
			name: "owner_on_shift_in_tavern_can_hire",
			summary: "The control: the same pair in the same Tavern at 15:00, inside Elizabeth's hours. The offer_work " +
				"cue names Constance — the owner can walk back to the farm and the job starts there.",
			build: ownerOnShiftInTavern,
		},
		perceptionScenario{
			name: "owner_off_shift_at_post_can_hire",
			summary: "The other control: 19:16 again, but Elizabeth and Constance are both at the farm. A hire starts in " +
				"place, so the offer_work cue stays.",
			build: ownerOffShiftAtPost,
		},
	)
}

// elizabethHireSnapshot puts Elizabeth Ellis (Ellis Farm, 9:30–18:30) and Constance
// Scott, a worker, in one conversation at `where` at the given minute of the day.
func elizabethHireSnapshot(where sim.StructureID, minute int) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		elizabethID = sim.ActorID("elizabeth")
		constanceID = sim.ActorID("constance")
		huddle      = sim.HuddleID("h1")
	)
	elizabeth := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Elizabeth Ellis",
		Role:              "dairykeeper",
		State:             sim.StateIdle,
		InsideStructureID: where,
		WorkStructureID:   "farm",
		ScheduleStartMin:  intPtr(570),
		ScheduleEndMin:    intPtr(1110),
		CurrentHuddleID:   huddle,
		Coins:             175,
		Needs:             map[sim.NeedKey]int{},
		Acquaintances:     map[string]sim.Acquaintance{"Constance Scott": {}},
	}
	constance := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Constance Scott",
		Role:              "laborer",
		State:             sim.StateIdle,
		InsideStructureID: where,
		CurrentHuddleID:   huddle,
		Coins:             20,
		Needs:             map[sim.NeedKey]int{},
		AttributeSlugs:    []string{sim.AttrWorker},
		Acquaintances:     map[string]sim.Acquaintance{"Elizabeth Ellis": {}},
	}
	return &sim.Snapshot{
		PublishedAt:          time.Date(2026, 12, 4, minute/60, minute%60, 0, 0, time.UTC),
		LocalMinuteOfDay:     intPtr(minute),
		LodgingBedtimeMinute: 1320,
		NeedThresholds:       sim.NeedThresholds{},
		Actors:               map[sim.ActorID]*sim.ActorSnapshot{elizabethID: elizabeth, constanceID: constance},
		Structures: map[sim.StructureID]*sim.Structure{
			"farm":   plainStructure("farm", "Ellis Farm"),
			"tavern": plainStructure("tavern", "Tavern"),
		},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			huddle: {ID: huddle, Members: map[sim.ActorID]struct{}{elizabethID: {}, constanceID: {}}},
		},
		ItemKinds: foodDrinkCatalog(),
	}, elizabethID, nil
}

func ownerOffShiftInTavern() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return elizabethHireSnapshot("tavern", 19*60+16)
}

func ownerOnShiftInTavern() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return elizabethHireSnapshot("tavern", 15*60)
}

func ownerOffShiftAtPost() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return elizabethHireSnapshot("farm", 19*60+16)
}

// TestHireableWorkersNeedAnOpenOrAttendedPost pins who may hire for now: an owner
// inside operating hours or at the post, and an employer with no post at all.
func TestHireableWorkersNeedAnOpenOrAttendedPost(t *testing.T) {
	const evening = 19*60 + 16
	cases := []struct {
		name   string
		where  sim.StructureID
		minute int
		mutate func(snap *sim.Snapshot, owner *sim.ActorSnapshot)
		want   bool
	}{
		{name: "off shift, in the tavern", where: "tavern", minute: evening, want: false},
		{name: "before opening, in the tavern", where: "tavern", minute: 7*60 + 20, want: false},
		{name: "on shift, in the tavern", where: "tavern", minute: 15 * 60, want: true},
		{name: "off shift, at the post", where: "farm", minute: evening, want: true},
		{name: "off shift, staying open", where: "tavern", minute: evening, want: true,
			mutate: func(snap *sim.Snapshot, owner *sim.ActorSnapshot) {
				until := snap.PublishedAt.Add(time.Hour)
				owner.OpenUntil = &until
			}},
		{name: "on shift, closed early", where: "tavern", minute: 15 * 60, want: false,
			mutate: func(snap *sim.Snapshot, owner *sim.ActorSnapshot) {
				until := snap.PublishedAt.Add(time.Hour)
				owner.ClosedUntil = &until
			}},
		{name: "closed early, clock unknown", where: "tavern", minute: 15 * 60, want: false,
			mutate: func(snap *sim.Snapshot, owner *sim.ActorSnapshot) {
				until := snap.PublishedAt.Add(time.Hour)
				owner.ClosedUntil = &until
				snap.LocalMinuteOfDay = nil
			}},
		{name: "no work post", where: "tavern", minute: evening, want: true,
			mutate: func(_ *sim.Snapshot, owner *sim.ActorSnapshot) { owner.WorkStructureID = "" }},
		{name: "clock unknown", where: "tavern", minute: evening, want: true,
			mutate: func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { snap.LocalMinuteOfDay = nil }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, ownerID, warrants := elizabethHireSnapshot(tc.where, tc.minute)
			if tc.mutate != nil {
				tc.mutate(snap, snap.Actors[ownerID])
			}
			p := Build(snap, ownerID, warrants)
			if got := len(p.HireNow) > 0; got != tc.want {
				t.Errorf("hireable now = %v (%v), want %v", got, p.HireNow, tc.want)
			}
		})
	}
}
