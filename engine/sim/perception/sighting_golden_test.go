package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// sighting_golden_test.go — LLM-1110 golden scenarios, the cross-scenario
// invariant, and unit tests for "## When you last saw them": a true line about
// an absent person named in the conversation, and nothing for anyone present.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "sighting_neighbor_seen_yesterday_at_inn",
			summary: "LLM-1110: Constable Marsh asks Moses James, in the Inn, when he last saw Elizabeth Ellis. Moses " +
				"saw her at the Inn yesterday evening: '## When you last saw them' says so, with the place and the " +
				"time. No instruction rides with it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return sightingScenario("seen_yesterday") },
		},
		perceptionScenario{
			name: "sighting_neighbor_not_seen_this_week",
			summary: "LLM-1110: the same question; Moses has not seen Elizabeth Ellis inside the seven-day window, and " +
				"the record covers the whole window: 'You have not seen Elizabeth Ellis this past week.'",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return sightingScenario("not_seen") },
		},
		perceptionScenario{
			name: "sighting_named_villager_present_no_line",
			summary: "LLM-1110: the same question, but Elizabeth Ellis is standing in the conversation. She is in the " +
				"scene, so no sighting line renders.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return sightingScenario("present") },
		},
	)
}

const (
	sightMoses     = sim.ActorID("moses")
	sightMarsh     = sim.ActorID("marsh")
	sightElizabeth = sim.ActorID("elizabeth")
	sightHuddle    = sim.HuddleID("h-inn")
)

// sightPublished is 13:38 UTC on 2026-12-02, 8:38 in the morning in the
// village (EST). The village day began at 05:00 UTC.
var (
	sightPublished = time.Date(2026, 12, 2, 13, 38, 0, 0, time.UTC)
	sightDayStart  = time.Date(2026, 12, 2, 5, 0, 0, 0, time.UTC)
)

const sightQuestion = "Passing the Ellis place this morning I found it shut. When last did you see Elizabeth Ellis " +
	"about her business, and did you see aught of a stranger at her gate?"

// sightingScenario: Moses James in the Inn's common room, in conversation with
// Constable Marsh, who has just asked about Elizabeth Ellis. mode:
//   - "seen_yesterday": Moses saw her at the Inn at 18:30 village time yesterday;
//   - "not_seen": no sighting, the record began three weeks ago;
//   - "present": she is in the conversation too.
func sightingScenario(mode string) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := sightingBaseSnapshot()
	snap.Huddles[sightHuddle].RecentUtterances = []sim.Utterance{
		{SpeakerID: sightMarsh, SpeakerName: "Gideon Marsh", Text: sightQuestion, At: sightPublished.Add(-20 * time.Second)},
	}
	switch mode {
	case "seen_yesterday":
		snap.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
			sightMoses: {sightElizabeth: {At: time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC), PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}},
		}
	case "present":
		eliz := snap.Actors[sightElizabeth]
		eliz.InsideStructureID = "inn"
		eliz.CurrentHuddleID = sightHuddle
		snap.Huddles[sightHuddle].Members[sightElizabeth] = struct{}{}
	}
	return snap, sightMoses, nil
}

// sightingBaseSnapshot is the shared fixture: the Inn, Moses and Marsh in its
// common room in one conversation, Elizabeth away at her farm, and a sighting
// record that began on 2026-11-11.
func sightingBaseSnapshot() *sim.Snapshot {
	acquainted := map[string]sim.Acquaintance{"Gideon Marsh": {}, "Elizabeth Ellis": {}}
	return &sim.Snapshot{
		PublishedAt:       sightPublished,
		LocalDateStartsAt: sightDayStart,
		SightingsSince:    time.Date(2026, 11, 11, 15, 0, 0, 0, time.UTC),
		Structures: map[sim.StructureID]*sim.Structure{
			"inn":  {ID: "inn", DisplayName: "Inn"},
			"farm": {ID: "farm", DisplayName: "Ellis Farm"},
		},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			sightMoses: {
				Kind: sim.KindNPCShared, DisplayName: "Moses James", Role: "farmer", State: sim.StateIdle,
				Needs: map[sim.NeedKey]int{}, InsideStructureID: "inn", CurrentHuddleID: sightHuddle,
				Acquaintances: acquainted,
			},
			sightMarsh: {
				Kind: sim.KindNPCStateful, DisplayName: "Gideon Marsh", Role: "constable", State: sim.StateIdle,
				Needs: map[sim.NeedKey]int{}, InsideStructureID: "inn", CurrentHuddleID: sightHuddle,
			},
			sightElizabeth: {
				Kind: sim.KindNPCStateful, DisplayName: "Elizabeth Ellis", Role: "dairymaid", State: sim.StateIdle,
				Needs: map[sim.NeedKey]int{}, InsideStructureID: "farm",
			},
		},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			sightHuddle: {ID: sightHuddle, Members: map[sim.ActorID]struct{}{sightMoses: {}, sightMarsh: {}}},
		},
	}
}

// TestGoldensSightingNeverNamesSomeoneHere — across the whole matrix, a
// sighting line never names the subject or anyone the scene shows, and every
// line names an actor that exists. Vacuity-guarded: the matrix must render at
// least one sighting line.
func TestGoldensSightingNeverNamesSomeoneHere(t *testing.T) {
	sawLine := false
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			p := Build(snap, actorID, warrants)
			present := presentActorIDs(p.Surroundings)
			for _, v := range p.Sightings {
				sawLine = true
				var id sim.ActorID
				for aid, a := range snap.Actors {
					if a == nil {
						continue
					}
					name := sanitizeInline(a.DisplayName)
					if a.VisitorState != nil {
						name = sanitizeInline(travelerPersonaName(a.DisplayName))
					}
					if name == v.Name {
						id = aid
					}
				}
				for _, gone := range snap.Away { // LLM-1542: on a journey
					if gone.DisplayName == v.Name {
						id = gone.ID
					}
				}
				// LLM-1114: a traveler who has left is no actor, but his persona
				// is one fixed man with one fixed id.
				if p, ok := sim.VisitorPersonaByName(v.Name); ok && id == "" {
					id = p.ID
				}
				if id == "" {
					t.Errorf("sighting line names %q, who is no actor and no traveler", v.Name)
					continue
				}
				if id == actorID || present[id] {
					t.Errorf("sighting line names %q, who is here", v.Name)
				}
			}
		})
	}
	if !sawLine {
		t.Fatal("no scenario renders a sighting line: the invariant checks nothing")
	}
}

func TestSightingGoldens_Lines(t *testing.T) {
	cases := []struct {
		mode string
		want string
	}{
		{"seen_yesterday", "- You last saw Elizabeth Ellis at the Inn yesterday evening.\n"},
		{"not_seen", "- You have not seen Elizabeth Ellis this past week.\n"},
	}
	for _, tc := range cases {
		snap, id, w := sightingScenario(tc.mode)
		out := combinedPrompt(Render(Build(snap, id, w), DefaultRenderConfig()))
		if !strings.Contains(out, "## When you last saw them\n"+tc.want) {
			t.Errorf("%s: missing line %q in:\n%s", tc.mode, tc.want, out)
		}
	}
	snap, id, w := sightingScenario("present")
	if out := combinedPrompt(Render(Build(snap, id, w), DefaultRenderConfig())); strings.Contains(out, "When you last saw them") {
		t.Errorf("present: a sighting section rendered for someone in the conversation:\n%s", out)
	}
}

// sightingWith runs buildSightings on the base fixture with the given spoken
// lines (as Marsh) and returns the rendered lines.
func sightingWith(t *testing.T, snap *sim.Snapshot, lines ...string) []string {
	t.Helper()
	var utts []sim.Utterance
	for _, l := range lines {
		utts = append(utts, sim.Utterance{SpeakerID: sightMarsh, SpeakerName: "Gideon Marsh", Text: l, At: sightPublished.Add(-time.Minute)})
	}
	snap.Huddles[sightHuddle].RecentUtterances = utts
	p := Build(snap, sightMoses, nil)
	var out []string
	for _, v := range p.Sightings {
		out = append(out, sightingLine(v))
	}
	return out
}

func addSightActor(snap *sim.Snapshot, id sim.ActorID, name string) {
	snap.Actors[id] = &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: name, State: sim.StateIdle, Needs: map[sim.NeedKey]int{}}
}

func TestBuildSightings_NameMatching(t *testing.T) {
	cases := []struct {
		name  string
		setup func(snap *sim.Snapshot)
		lines []string
		want  []string
	}{
		{
			name:  "a lone first name carried by one villager matches",
			lines: []string{"Have you seen Elizabeth about?"},
			want:  []string{"You have not seen Elizabeth Ellis this past week."},
		},
		{
			name:  "a surname with a title matches",
			lines: []string{"Is Goody Ellis about today?"},
			want:  []string{"You have not seen Elizabeth Ellis this past week."},
		},
		{
			name:  "a surname two villagers share matches neither",
			setup: func(snap *sim.Snapshot) { addSightActor(snap, "john", "John Ellis") },
			lines: []string{"Is Goody Ellis about today?"},
			want:  nil,
		},
		{
			name:  "the full name still matches when the surname is shared",
			setup: func(snap *sim.Snapshot) { addSightActor(snap, "john", "John Ellis") },
			lines: []string{"I mean elizabeth ellis, the dairy woman."},
			want:  []string{"You have not seen Elizabeth Ellis this past week."},
		},
		{
			name:  "a name word opening a sentence is not a name",
			setup: func(snap *sim.Snapshot) { addSightActor(snap, "mercy", "Mercy Lewis") },
			lines: []string{"Mercy, what a morning. Will it rain?"},
			want:  nil,
		},
		{
			name:  "a lowercase word is not a name",
			setup: func(snap *sim.Snapshot) { addSightActor(snap, "hope", "Hope Carter") },
			lines: []string{"I have some hope of rain."},
			want:  nil,
		},
		{
			name:  "a title alone never matches",
			setup: func(snap *sim.Snapshot) { addSightActor(snap, "stark", "Goodman Stark") },
			lines: []string{"I spoke with a Goodman from Lynn."},
			want:  nil,
		},
		{
			name:  "a display name with a title matches without it",
			setup: func(snap *sim.Snapshot) { addSightActor(snap, "stark", "Goodman Abel Stark") },
			lines: []string{"Where is Abel Stark keeping?"},
			want:  []string{"You have not seen Goodman Abel Stark this past week."},
		},
		{
			name: "a full name is consumed, so its words never match a lone name",
			setup: func(snap *sim.Snapshot) {
				addSightActor(snap, "smith", "John Smith")
				addSightActor(snap, "mary", "Goody Mary John")
			},
			lines: []string{"I saw John Smith at the mill."},
			want:  []string{"You have not seen John Smith this past week."},
		},
		{
			name: "two villagers with the same name match neither",
			setup: func(snap *sim.Snapshot) {
				addSightActor(snap, "e2", "Elizabeth Ellis")
			},
			lines: []string{"Have you seen Elizabeth Ellis?"},
			want:  nil,
		},
		{
			name: "a name does not run across the end of a sentence",
			setup: func(snap *sim.Snapshot) {
				// Both words are shared, so only the two-word run could name
				// Elizabeth Ellis — and it crosses a full stop.
				addSightActor(snap, "john", "John Ellis")
				addSightActor(snap, "proctor", "Elizabeth Proctor")
			},
			lines: []string{"Ask Elizabeth. Ellis can wait."},
			want:  nil,
		},
		{
			name:  "the subject's own name gets no line",
			lines: []string{"Moses James, I would have a word."},
			want:  nil,
		},
		{
			name: "at most three, in the order named",
			setup: func(snap *sim.Snapshot) {
				addSightActor(snap, "a1", "Abigail Hobbs")
				addSightActor(snap, "a2", "Bridget Bishop")
				addSightActor(snap, "a3", "Sarah Good")
			},
			lines: []string{"Have you seen Sarah Good, or Bridget Bishop?", "Or Abigail Hobbs, or Elizabeth Ellis?"},
			want: []string{
				"You have not seen Sarah Good this past week.",
				"You have not seen Bridget Bishop this past week.",
				"You have not seen Abigail Hobbs this past week.",
			},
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

// A name in a speech warrant's excerpt ("## Since your last turn") triggers the
// line as well as one in the conversation ring.
func TestBuildSightings_SpeechWarrantExcerpt(t *testing.T) {
	snap := sightingBaseSnapshot()
	w := []sim.WarrantMeta{{Reason: sim.NPCSpeechWarrantReason{SpeechID: 7, Speaker: sightMarsh, Excerpt: "Have you seen Elizabeth Ellis?"}}}
	p := Build(snap, sightMoses, w)
	if len(p.Sightings) != 1 || p.Sightings[0].Name != "Elizabeth Ellis" {
		t.Errorf("Sightings = %+v, want one line for Elizabeth Ellis", p.Sightings)
	}
}

// A player subject reads no prompt: no lines.
func TestBuildSightings_PlayerSubject(t *testing.T) {
	snap := sightingBaseSnapshot()
	snap.Actors[sightMoses].Kind = sim.KindPC
	if got := sightingWith(t, snap, sightQuestion); len(got) != 0 {
		t.Errorf("a player subject got sighting lines: %q", got)
	}
}

// Before the first sweep the engine knows nothing either way: no "have not
// seen" line, but a recorded sighting still renders.
func TestBuildSightings_NoCoverageYet(t *testing.T) {
	snap := sightingBaseSnapshot()
	snap.SightingsSince = time.Time{}
	if got := sightingWith(t, snap, sightQuestion); len(got) != 0 {
		t.Errorf("no coverage: got %q, want no line", got)
	}
	snap.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
		sightMoses: {sightElizabeth: {At: sightPublished.Add(-5 * time.Hour), PlaceKind: sim.SightingPlaceRoad}},
	}
	got := sightingWith(t, snap, sightQuestion)
	if len(got) != 1 || got[0] != "You last saw Elizabeth Ellis on the road last night." {
		t.Errorf("no coverage, one sighting: got %q", got)
	}
}

// The "have not seen" line claims only what the record covers: it may round
// down, never up. "" = no line. Render time is 08:38 village time on 12-02.
func TestBuildSightings_NotSeenSinceCoverageStart(t *testing.T) {
	cases := []struct {
		since time.Time
		want  string
	}{
		// Began this morning (07:00 / 07:38 / 08:18): the next boundary, noon,
		// has not come, so there is nothing to claim yet.
		{sightPublished.Add(-20 * time.Minute), ""},
		{sightPublished.Add(-time.Hour), ""},
		{time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC), ""},
		// Began at 03:00 today: from 05:00 on is covered.
		{time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC), "You have not seen Elizabeth Ellis since this morning."},
		// Began at 11:50 yesterday: rounded FORWARD to noon, not back to 05:00.
		{time.Date(2026, 12, 1, 16, 50, 0, 0, time.UTC), "You have not seen Elizabeth Ellis since yesterday afternoon."},
		// Began exactly on a boundary (17:00 yesterday).
		{time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC), "You have not seen Elizabeth Ellis since yesterday evening."},
		{time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC), "You have not seen Elizabeth Ellis since yesterday evening."},
		// 47h38m back, but two calendar days back: claim from yesterday's first hour.
		{time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC), "You have not seen Elizabeth Ellis since the night before last."},
		{sightPublished.Add(-48 * time.Hour), "You have not seen Elizabeth Ellis these two days."},
		// 65h38m: two whole days, not three.
		{time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC), "You have not seen Elizabeth Ellis these two days."},
		{sightPublished.Add(-sim.SightingWindow + time.Second), "You have not seen Elizabeth Ellis these six days."},
		{sightPublished.Add(-sim.SightingWindow), "You have not seen Elizabeth Ellis this past week."},
	}
	for _, tc := range cases {
		snap := sightingBaseSnapshot()
		snap.SightingsSince = tc.since
		got := sightingWith(t, snap, sightQuestion)
		if tc.want == "" {
			if len(got) != 0 {
				t.Errorf("since %v: got %q, want no line", tc.since, got)
			}
			continue
		}
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("since %v: got %q, want %q", tc.since, got, tc.want)
		}
	}
}

// A record ahead of the render clock (load-time skew tolerance) renders
// nothing: not "a short while ago", and not a fall-through "have not seen".
func TestBuildSightings_FutureRecordSaysNothing(t *testing.T) {
	snap := sightingBaseSnapshot()
	snap.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
		sightMoses: {sightElizabeth: {At: sightPublished.Add(3 * time.Minute), PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}},
	}
	if got := sightingWith(t, snap, sightQuestion); len(got) != 0 {
		t.Errorf("a future-stamped record rendered %q, want no line", got)
	}
}

// A display name with initials matches as written; the full stops after the
// initials do not end a sentence. "D" is never matched alone.
func TestBuildSightings_Initials(t *testing.T) {
	snap := sightingBaseSnapshot()
	addSightActor(snap, "carter", "D. H. the carter")
	got := sightingWith(t, snap, "Have you seen D. H. the carter this week?")
	if len(got) != 1 || got[0] != "You have not seen D. H. the carter this past week." {
		t.Errorf("initials: got %q", got)
	}
	snap = sightingBaseSnapshot()
	addSightActor(snap, "carter", "D. H. the carter")
	if got := sightingWith(t, snap, "Mark it with a D. Then go."); len(got) != 0 {
		t.Errorf("a lone initial matched: %q", got)
	}
}

// A present person with a valid sighting still gets no line — here co-present
// in the room but not in the conversation (the scene shows her).
func TestBuildSightings_CoPresentWithRecordNoLine(t *testing.T) {
	snap := sightingBaseSnapshot()
	moses := snap.Actors[sightMoses]
	moses.CurrentHuddleID = ""
	moses.ColocatedAudienceIDs = []sim.ActorID{sightElizabeth}
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{}
	snap.Actors[sightElizabeth].InsideStructureID = "inn"
	snap.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
		sightMoses: {sightElizabeth: {At: sightPublished.Add(-26 * time.Hour), PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}},
	}
	w := []sim.WarrantMeta{{Reason: sim.NPCSpeechWarrantReason{SpeechID: 7, Speaker: sightMarsh, Excerpt: "Have you seen Elizabeth Ellis?"}}}
	p := Build(snap, sightMoses, w)
	if len(p.Surroundings.CoPresent) == 0 {
		t.Fatal("fixture: Elizabeth is not co-present, the test proves nothing")
	}
	if len(p.Sightings) != 0 {
		t.Errorf("a co-present person got a sighting line: %+v", p.Sightings)
	}
}

// Calendar days follow the village time zone across a DST change. On
// 2026-11-01 New York fell back at 2:00 (EDT → EST), so that day was 25 hours
// long; a 24-hour step from the next midnight would put 23:30 on 10-31 into
// 11-01.
func TestSightingWhen_AcrossDST(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("no tz data: %v", err)
	}
	now := time.Date(2026, 11, 2, 10, 0, 0, 0, ny)
	snap := &sim.Snapshot{PublishedAt: now, VillageLocation: ny, LocalDateStartsAt: time.Date(2026, 11, 2, 0, 0, 0, 0, ny)}
	cases := []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 10, 31, 23, 30, 0, 0, ny), "two days ago"},
		{time.Date(2026, 11, 1, 0, 30, 0, 0, ny), "the night before last"},
		{time.Date(2026, 11, 1, 19, 0, 0, 0, ny), "yesterday evening"},
		{time.Date(2026, 11, 2, 6, 0, 0, 0, ny), "this morning"},
	}
	for _, tc := range cases {
		if got := sightingWhenPhrase(sightingWhen(snap, tc.at)); got != tc.want {
			t.Errorf("at %v: got %q, want %q", tc.at, got, tc.want)
		}
	}
}

func TestSightingWhenPhrases(t *testing.T) {
	snap := &sim.Snapshot{PublishedAt: sightPublished, LocalDateStartsAt: sightDayStart}
	// Village times on 2026-12-02 (EST = UTC-5), as UTC instants.
	local := func(day, hour, min int) time.Time {
		return time.Date(2026, 12, day, hour+5, min, 0, 0, time.UTC)
	}
	cases := []struct {
		at   time.Time
		want string
	}{
		{sightPublished.Add(-30 * time.Minute), "a short while ago"},
		{local(2, 3, 0), "last night"},
		{local(2, 6, 0), "this morning"},
		{local(1, 23, 0), "yesterday evening"},
		{local(1, 13, 0), "yesterday afternoon"},
		{local(1, 9, 0), "yesterday morning"},
		{local(1, 2, 0), "the night before last"},
		{local(29, 12, 0).AddDate(0, -1, 0), "three days ago"},
		{local(26, 12, 0).AddDate(0, -1, 0), "six days ago"},
	}
	for _, tc := range cases {
		if got := sightingWhenPhrase(sightingWhen(snap, tc.at)); got != tc.want {
			t.Errorf("at %v: got %q, want %q", tc.at, got, tc.want)
		}
	}
}

func TestSightingPlacePhrases(t *testing.T) {
	snap := &sim.Snapshot{
		Structures: map[sim.StructureID]*sim.Structure{"inn": {ID: "inn", DisplayName: "Inn"}, "hannahs": {ID: "hannahs", DisplayName: "Hannah's Inn"}},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"well": {ID: "well", DisplayName: "Well"},
		},
	}
	cases := []struct {
		rec  sim.SightingRecord
		want string
	}{
		{sim.SightingRecord{PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}, "at the Inn"},
		{sim.SightingRecord{PlaceKind: sim.SightingPlaceInside, PlaceID: "hannahs"}, "at Hannah's Inn"},
		{sim.SightingRecord{PlaceKind: sim.SightingPlaceNear, PlaceID: "well"}, "near the Well"},
		{sim.SightingRecord{PlaceKind: sim.SightingPlaceNear, PlaceID: "inn"}, "near the Inn"},
		{sim.SightingRecord{PlaceKind: sim.SightingPlaceRoad}, "on the road"},
		{sim.SightingRecord{PlaceKind: sim.SightingPlaceInside, PlaceID: "gone"}, ""},
		{sim.SightingRecord{PlaceKind: sim.SightingPlaceUnknown}, ""},
	}
	for _, tc := range cases {
		if got := sightingPlacePhrase(snap, tc.rec); got != tc.want {
			t.Errorf("%+v: got %q, want %q", tc.rec, got, tc.want)
		}
	}
}
