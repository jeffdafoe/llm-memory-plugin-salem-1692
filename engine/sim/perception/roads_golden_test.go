package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// roads_golden_test.go — LLM-1545: what a villager reads of the roads to other villages.

const roadSign sim.VillageObjectID = "sign"

// roadScene is the Inn with Gideon Marsh asking Moses James something, and a sign to Ipswich
// at the west edge of the village.
func roadScene(asked string, open bool, news *sim.RoadNews) *sim.Snapshot {
	snap := sightingBaseSnapshot()
	snap.Huddles[sightHuddle].RecentUtterances = []sim.Utterance{
		{SpeakerID: sightMarsh, SpeakerName: "Gideon Marsh", Text: asked, At: sightPublished.Add(-20 * time.Second)},
	}
	snap.KnownVillages = map[string]sim.KnownVillage{ipswichID: {Name: "Ipswich", Open: open}}
	snap.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		roadSign: {ID: roadSign, AssetID: "post", DisplayName: "Ipswich road", LeadsTo: []string{ipswichID},
			Pos: sim.TilePos{X: sim.StartArea().X + 2, Y: -20}.Center()},
	}
	if news != nil {
		snap.Actors[sightMoses].RoadNews = map[string]sim.RoadNews{ipswichID: *news}
	}
	return snap
}

const roadQuestion = "Tell me, Moses, can a man get to Ipswich by the road just now?"

func roadAgo(d time.Duration) time.Time { return sightPublished.Add(-d) }

func init() {
	for name, c := range map[string]struct {
		summary string
		snap    func() *sim.Snapshot
	}{
		"road_impassable_asked_about": {
			"Gideon Marsh asks Moses if one can get to Ipswich. Moses read yesterday that the road is impassable.",
			func() *sim.Snapshot {
				return roadScene(roadQuestion, false, &sim.RoadNews{AsOf: roadAgo(22 * time.Hour), ChangedAt: roadAgo(22 * time.Hour)})
			},
		},
		"road_open_asked_about": {
			"The same question, and Moses read this morning that the road is open.",
			func() *sim.Snapshot {
				return roadScene(roadQuestion, true, &sim.RoadNews{Open: true, AsOf: roadAgo(3 * time.Hour)})
			},
		},
		"road_asked_about_and_never_heard": {
			"The same question, and Moses has not heard how the road is. He reads just that.",
			func() *sim.Snapshot { return roadScene(roadQuestion, false, nil) },
		},
		"road_impassable_told_an_hour_ago": {
			"Nobody speaks of Ipswich. Somebody told Moses two hours ago that the road is impassable, and that is news worth telling.",
			func() *sim.Snapshot {
				return roadScene("A cold day.", false, &sim.RoadNews{Told: true, AsOf: roadAgo(4 * time.Hour), ChangedAt: roadAgo(2 * time.Hour)})
			},
		},
		"road_that_is_not_open_yet_asked_about": {
			"The same question, and there is no road to Ipswich yet, only the signpost for one.",
			func() *sim.Snapshot {
				snap := roadScene(roadQuestion, false, nil)
				snap.KnownVillages[ipswichID] = sim.KnownVillage{Name: "Ipswich", NoRoad: true}
				return snap
			},
		},
		"road_sign_in_front_of_him": {
			"Moses stands alone at the sign to Ipswich, and the road is impassable.",
			func() *sim.Snapshot {
				snap := roadScene("", false, nil)
				snap.Huddles = nil
				m := snap.Actors[sightMoses]
				m.InsideStructureID, m.CurrentHuddleID = "", ""
				m.Pos = sim.TilePos{X: sim.StartArea().X + 3, Y: -20}
				return snap
			},
		},
		"road_washed_out_in_front_of_him": {
			"LLM-1629. The same place, and a brook has torn the road away there.",
			func() *sim.Snapshot {
				snap := roadScene("", false, nil)
				snap.Huddles = nil
				m := snap.Actors[sightMoses]
				m.InsideStructureID, m.CurrentHuddleID = "", ""
				m.Pos = sim.TilePos{X: sim.StartArea().X + 3, Y: -20}
				snap.BlockedRoads = map[sim.VillageObjectID]sim.RoadBlockKind{roadSign: sim.RoadWashout}
				return snap
			},
		},
		"road_snowed_in_and_he_is_asked_to_clear_it": {
			"LLM-1629. Gideon Marsh asks Moses to clear the road with him. Moses heard that a drift lies on it.",
			func() *sim.Snapshot {
				return roadScene("They say the Ipswich road is shut. Come and clear it with me, the town will surely pay you.", false,
					&sim.RoadNews{Told: true, AsOf: roadAgo(4 * time.Hour), ChangedAt: roadAgo(5 * time.Hour), Block: sim.RoadSnowdrift})
			},
		},
	} {
		perceptionScenarios = append(perceptionScenarios, perceptionScenario{
			name: name, summary: "LLM-1545: " + c.summary,
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return c.snap(), sightMoses, nil },
		})
	}
}

// A road that is not there yet is no closed road: it is spoken of only when asked for, and
// what he once knew of it does not count.
func TestRoadLineWithoutARoad(t *testing.T) {
	for said, want := range map[string]string{
		roadQuestion:  "- There is no road to Ipswich yet. A signpost for it stands in the west, and nobody can go there or come from there.",
		"A cold day.": "",
	} {
		snap := roadScene(said, false, &sim.RoadNews{AsOf: roadAgo(time.Hour), ChangedAt: roadAgo(time.Hour)})
		snap.KnownVillages[ipswichID] = sim.KnownVillage{Name: "Ipswich", NoRoad: true}
		text := combinedPrompt(Render(Build(snap, sightMoses, nil), DefaultRenderConfig()))
		_, section, _ := strings.Cut(text, "## The roads to other villages\n")
		if section, _, _ = strings.Cut(section, "\n\n"); section != want {
			t.Errorf("%q: %q", said, section)
		}
	}
}

// The sign itself has only the name, so the line says that nobody can go there.
func TestRoadSignWithoutARoad(t *testing.T) {
	snap := roadScene("", false, nil)
	snap.KnownVillages[ipswichID] = sim.KnownVillage{Name: "Ipswich", NoRoad: true}
	m := snap.Actors[sightMoses]
	m.InsideStructureID, m.CurrentHuddleID, m.Pos = "", "", sim.TilePos{X: sim.StartArea().X + 3, Y: -20}
	const want = "- You are at the signpost of the Ipswich road. It says: \"Ipswich Road.\" But there is no road to Ipswich yet, and nobody can go there or come from there.\n\n"
	if text := combinedPrompt(Render(Build(snap, sightMoses, nil), DefaultRenderConfig())); !strings.Contains(text, want) {
		t.Error(text)
	}
}

// The line in each case, and when there is none.
func TestRoadLines(t *testing.T) {
	const west = "The Ipswich road leaves the village to the west. "
	read := func(open bool, ago time.Duration) *sim.RoadNews {
		return &sim.RoadNews{Open: open, AsOf: roadAgo(ago)}
	}
	changed := func(n *sim.RoadNews, ago time.Duration) *sim.RoadNews { n.ChangedAt = roadAgo(ago); return n }
	told := func(n *sim.RoadNews) *sim.RoadNews { n.Told = true; return n }
	for name, c := range map[string]struct {
		said string
		news *sim.RoadNews
		want string
		shut bool // the lines about what is in the way
	}{
		"asked, never heard":               {"What of Ipswich?", nil, west + "You have not heard whether it is open or impassable just now. One sees it at the signpost there.", false},
		"asked, open":                      {"What of IPSWICH?", read(true, 3*time.Hour), west + "You saw at its signpost this morning that it is open.", false},
		"asked, open again":                {"What of Ipswich?", changed(read(true, 30*time.Minute), 4*time.Hour), west + "You saw at its signpost a short while ago that it is open again. That is news here: others may not have heard it.", false},
		"asked, open since two days ago":   {"What of Ipswich?", changed(read(true, 30*time.Minute), 48*time.Hour), west + "You saw at its signpost a short while ago that it is open.", false},
		"asked, told of it":                {"What of Ipswich?", told(read(false, 3*time.Hour)), west + "You were told that it is impassable: somebody saw it at its signpost this morning.", true},
		"not asked, and it is old":         {"A cold day.", changed(read(false, time.Hour), roadNewsFresh), "", false},
		"not asked, and it is new":         {"A cold day.", changed(read(false, time.Hour), roadNewsFresh-time.Second), west + "You saw at its signpost this morning that it is impassable. That is news here: others may not have heard it.", true},
		"not asked, and it was never news": {"A cold day.", read(true, time.Minute), "", false},
		"another word":                     {"The Ipswichers are a proud lot.", read(false, time.Hour), "", false},
	} {
		snap := roadScene(c.said, true, c.news)
		text := combinedPrompt(Render(Build(snap, sightMoses, nil), DefaultRenderConfig()))
		_, section, has := strings.Cut(text, "## The roads to other villages\n")
		section, _, _ = strings.Cut(section, "\n\n")
		line, rest, _ := strings.Cut(section, "\n")
		if has != (c.want != "") || line != strings.TrimSuffix("- "+c.want, "- ") || c.shut != strings.Contains(rest, "nobody here can clear it") {
			t.Errorf("%s:\n%s", name, section)
		}
	}
}

// Without a sign that leads somewhere there is nothing of it, whatever people know or say.
func TestNoSignNoRoads(t *testing.T) {
	for name, change := range map[string]func(*sim.Snapshot){
		"an ordinary post": func(s *sim.Snapshot) { s.VillageObjects[roadSign].LeadsTo = nil },
		"no post":          func(s *sim.Snapshot) { s.VillageObjects = nil },
		"the name is gone": func(s *sim.Snapshot) { s.KnownVillages = nil },
		"he is not a mind": func(s *sim.Snapshot) { s.Actors[sightMoses].Kind = sim.KindDecorative },
	} {
		snap := roadScene(roadQuestion, false, &sim.RoadNews{AsOf: sightPublished, ChangedAt: sightPublished})
		change(snap)
		if text := combinedPrompt(Render(Build(snap, sightMoses, nil), DefaultRenderConfig())); strings.Contains(text, "roads to other villages") {
			t.Errorf("%s: the section is there", name)
		}
	}
}

// What lies on a closed road (LLM-1629): at the sign as one sees it, and in few words for
// whoever is not there. Nobody can clear it, and nobody is paid to.
func TestRoadBlockageLines(t *testing.T) {
	const tail = "\nNobody can go to that village by this road or come from there, for it is as bad for miles further out. " +
		"All the shovels of this village would make no mark on it, and nobody here is paid to try."
	section := func(snap *sim.Snapshot) string {
		_, after, _ := strings.Cut(combinedPrompt(Render(Build(snap, sightMoses, nil), DefaultRenderConfig())), "## The roads to other villages\n")
		after, _, _ = strings.Cut(after, "\n\n")
		return after
	}
	for _, kind := range []sim.RoadBlockKind{sim.RoadWashout, sim.RoadSnowdrift, sim.RoadMire} {
		snap := roadScene("", false, nil)
		snap.BlockedRoads = map[sim.VillageObjectID]sim.RoadBlockKind{roadSign: kind}
		m := snap.Actors[sightMoses]
		m.InsideStructureID, m.CurrentHuddleID, m.Pos = "", "", sim.TilePos{X: sim.StartArea().X + 3, Y: -20}
		if got, want := section(snap), "- You are at the signpost of the Ipswich road. It says: \"Ipswich Road.\" The Ipswich road is impassable. "+kind.Scene()+tail; got != want {
			t.Errorf("at the sign:\n%s\nwant\n%s", got, want)
		}
		// He was there this morning. What lies there now he has not seen.
		snap = roadScene(roadQuestion, false, &sim.RoadNews{AsOf: roadAgo(3 * time.Hour), Block: kind})
		snap.BlockedRoads = map[sim.VillageObjectID]sim.RoadBlockKind{roadSign: sim.RoadGrowth}
		if got, want := section(snap), "- The Ipswich road leaves the village to the west. You saw at its signpost this morning that it is impassable. "+kind.Short()+tail; got != want {
			t.Errorf("asked:\n%s\nwant\n%s", got, want)
		}
	}
	snap := roadScene(roadQuestion, false, nil)
	snap.KnownVillages[ipswichID] = sim.KnownVillage{Name: "Ipswich", NoRoad: true}
	snap.BlockedRoads = map[sim.VillageObjectID]sim.RoadBlockKind{roadSign: sim.RoadGrowth}
	if got, want := section(snap), "- There is no road to Ipswich yet. A signpost for it stands in the west, and nobody can go there or come from there. "+sim.RoadGrowth.Short()+tail; got != want {
		t.Errorf("no road yet:\n%s\nwant\n%s", got, want)
	}
}
