package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// sighting_visitor_golden_test.go — LLM-1114 golden scenarios: a traveler is one
// fixed man with one fixed actor id, so "## When you last saw them" can speak
// truly of a traveler who has left the village.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "sighting_departed_visitor_seen_two_days_ago",
			summary: "LLM-1114: Constable Marsh asks Moses James whether he saw Caleb Wendell, the Boston factor, on the road " +
				"this week. Caleb left the village two days ago; Moses saw him at the Inn that evening. The line " +
				"is read from the record under Caleb's fixed id: 'You last saw Caleb Wendell at the Inn two days ago.'",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return visitorSightingScenario("departed") },
		},
		perceptionScenario{
			name: "sighting_visitor_persona_not_seen_since_coverage",
			summary: "LLM-1114: the same question about Caleb Wendell, who has not been seen in the window. The record " +
				"began yesterday morning, so the line claims only that span: 'You have not seen Caleb Wendell since " +
				"yesterday afternoon.'",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return visitorSightingScenario("not_seen") },
		},
		perceptionScenario{
			name: "sighting_named_visitor_present_no_line",
			summary: "LLM-1114: the same question, but Caleb Wendell the provisioner is standing in the conversation " +
				"under his fixed id. He is in the scene, so no sighting line renders.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return visitorSightingScenario("present") },
		},
	)
}

const sightVisitorQuestion = "Did you see aught of Caleb Wendell, the Boston factor, on the road this week?"

// calebID is Caleb Wendell's fixed actor id from the persona table.
func calebID() sim.ActorID {
	p, ok := sim.VisitorPersonaByName("Caleb Wendell")
	if !ok {
		panic("Caleb Wendell is not a visitor persona")
	}
	return p.ID
}

// visitorSightingScenario: Moses James in the Inn, asked by Constable Marsh about
// Caleb Wendell. mode:
//   - "departed": Caleb is gone; Moses saw him at the Inn at 18:30 village time
//     two days ago, under his fixed id;
//   - "not_seen": no sighting; the record began at 10:00 village time yesterday;
//   - "present": Caleb is in the conversation, a live visitor under his fixed id.
func visitorSightingScenario(mode string) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := sightingBaseSnapshot()
	snap.Huddles[sightHuddle].RecentUtterances = []sim.Utterance{
		{SpeakerID: sightMarsh, SpeakerName: "Gideon Marsh", Text: sightVisitorQuestion, At: sightPublished.Add(-20 * time.Second)},
	}
	caleb := calebID()
	switch mode {
	case "departed":
		snap.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
			sightMoses: {caleb: {At: time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC), PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}},
		}
	case "not_seen":
		snap.SightingsSince = time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	case "present":
		snap.Actors[caleb] = &sim.ActorSnapshot{
			Kind: sim.KindNPCShared, DisplayName: "Caleb Wendell the provisioner", State: sim.StateIdle,
			Needs: map[sim.NeedKey]int{}, InsideStructureID: "inn", CurrentHuddleID: sightHuddle,
			VisitorState: &sim.VisitorState{Archetype: "provisioner", Origin: sim.FactorOrigin, Phase: sim.VisitorPhasePresent},
		}
		snap.Huddles[sightHuddle].Members[caleb] = struct{}{}
		snap.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
			sightMoses: {caleb: {At: sightPublished.Add(-time.Minute), PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}},
		}
	}
	return snap, sightMoses, nil
}

func TestVisitorSightingGoldens_Lines(t *testing.T) {
	cases := []struct {
		mode string
		want string
	}{
		{"departed", "- You last saw Caleb Wendell at the Inn two days ago.\n"},
		{"not_seen", "- You have not seen Caleb Wendell since yesterday afternoon.\n"},
	}
	for _, tc := range cases {
		snap, id, w := visitorSightingScenario(tc.mode)
		out := combinedPrompt(Render(Build(snap, id, w), DefaultRenderConfig()))
		if !strings.Contains(out, "## When you last saw them\n"+tc.want) {
			t.Errorf("%s: missing line %q in:\n%s", tc.mode, tc.want, out)
		}
	}
	snap, id, w := visitorSightingScenario("present")
	if out := combinedPrompt(Render(Build(snap, id, w), DefaultRenderConfig())); strings.Contains(out, "When you last saw them") {
		t.Errorf("present: a sighting section rendered for a traveler in the conversation:\n%s", out)
	}
}

// TestBuildSightings_TravelerNames — matching rules for travelers.
func TestBuildSightings_TravelerNames(t *testing.T) {
	caleb := calebID()
	seenCaleb := func(snap *sim.Snapshot) {
		snap.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
			sightMoses: {caleb: {At: time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC), PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}},
		}
	}
	const sawCaleb = "You last saw Caleb Wendell at the Inn two days ago."
	cases := []struct {
		name  string
		setup func(snap *sim.Snapshot)
		lines []string
		want  []string
	}{
		{
			name:  "an absent traveler's lone surname matches when no one else carries it",
			setup: seenCaleb,
			lines: []string{"Was that Wendell at the Inn?"},
			want:  []string{sawCaleb},
		},
		{
			name: "a resident sharing the traveler's surname makes the lone surname ambiguous",
			setup: func(snap *sim.Snapshot) {
				seenCaleb(snap)
				addSightActor(snap, "ruth", "Ruth Wendell")
			},
			lines: []string{"Was that Wendell at the Inn?"},
			want:  nil,
		},
		{
			name: "the full name still names the traveler when the surname is shared",
			setup: func(snap *sim.Snapshot) {
				seenCaleb(snap)
				addSightActor(snap, "ruth", "Ruth Wendell")
			},
			lines: []string{"Have you seen Caleb Wendell?"},
			want:  []string{sawCaleb},
		},
		{
			name:  "a title alone never names a traveler",
			lines: []string{"I met a Brother on the road, and Master Whitcombe's cart was not with him."},
			want:  []string{"You have not seen Master Whitcombe this past week."},
		},
		{
			name: "a live traveler under a random id keeps his name; the fixed id does not double it",
			setup: func(snap *sim.Snapshot) {
				snap.Actors["vstr-0000abcd"] = &sim.ActorSnapshot{
					Kind: sim.KindNPCShared, DisplayName: "Caleb Wendell the provisioner", State: sim.StateIdle,
					Needs: map[sim.NeedKey]int{}, InsideStructureID: "farm",
					VisitorState: &sim.VisitorState{Archetype: "provisioner", Phase: sim.VisitorPhasePresent},
				}
				snap.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
					sightMoses: {"vstr-0000abcd": {At: time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC), PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}},
				}
			},
			lines: []string{"Have you seen Caleb Wendell?"},
			want:  []string{"You last saw Caleb Wendell at the Inn yesterday evening."},
		},
		{
			name: "a live traveler's calling is not read as a name",
			setup: func(snap *sim.Snapshot) {
				snap.Actors[caleb] = &sim.ActorSnapshot{
					Kind: sim.KindNPCShared, DisplayName: "Caleb Wendell the provisioner", State: sim.StateIdle,
					Needs: map[sim.NeedKey]int{}, InsideStructureID: "farm",
					VisitorState: &sim.VisitorState{Archetype: "provisioner", Phase: sim.VisitorPhasePresent},
				}
			},
			lines: []string{"The Provisioner came by."},
			want:  nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := sightingBaseSnapshot()
			if tc.setup != nil {
				tc.setup(snap)
			}
			got := sightingWith(t, snap, tc.lines...)
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("lines = %q, want %q", got, tc.want)
			}
		})
	}
}
