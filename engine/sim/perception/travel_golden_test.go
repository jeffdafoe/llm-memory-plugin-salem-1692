package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// travel_golden_test.go — LLM-1551: what a villager reads on a day on which he could go to
// another village, on the way to the sign, and on a day on which he may not. When that is, the
// world decides: sim/travel_internal_test.go. Here the snapshot has its answer.

// travelScene is Moses James in the Inn with Gideon Marsh, and a sign to Ipswich at the west
// edge. He could go there for up to two nights.
func travelScene(change func(*sim.Snapshot, *sim.ActorSnapshot)) *sim.Snapshot {
	snap := roadScene("A cold day.", true, &sim.RoadNews{Open: true, AsOf: roadAgo(3 * time.Hour)})
	snap.VillageName, snap.VillageLocation = "Salem", time.UTC
	moses := snap.Actors[sightMoses]
	moses.Coins = 44
	moses.Travel = []sim.TravelOffer{{VillageID: ipswichID, Village: "Ipswich", MaxNights: 2}}
	if change != nil {
		change(snap, moses)
	}
	return snap
}

func travelAlone(snap *sim.Snapshot, m *sim.ActorSnapshot, at sim.TilePos) {
	snap.Huddles = nil
	m.InsideStructureID, m.CurrentHuddleID, m.Pos, m.Travel = "", "", at, nil
}

func init() {
	plan := sim.TravelPlan{VillageID: ipswichID, Village: "Ipswich", Sign: roadSign, Nights: 2, Walk: 7}
	for name, c := range map[string]struct {
		summary string
		change  func(*sim.Snapshot, *sim.ActorSnapshot)
	}{
		"travel_he_could_go_today": {"Moses James could go to Ipswich today. He read this morning that the road is open.", nil},
		"travel_keeper_who_knows_people_there": {"The smith could go. Nobody else keeps his smithy. He knows a woman of Ipswich, and " +
			"Gideon Marsh came home from there yesterday. Nobody has told him how the road is.",
			func(snap *sim.Snapshot, m *sim.ActorSnapshot) {
				snap.Structures["smithy"] = plainStructure("smithy", "Blacksmith")
				m.WorkStructureID, m.RoadNews = "smithy", nil
				m.Relationships = map[sim.ActorID]*sim.Relationship{"ann": {SummaryText: "She drives a fair bargain."}}
				snap.Away = append(snap.Away, sim.AwayPerson{ID: "ann", DisplayName: "Ann Hale of Ipswich", Status: sim.AwayLeft,
					Guest: &sim.GuestMark{VillageID: ipswichID, VillageName: "Ipswich"}})
				snap.Actors[sightMarsh].Visits = []sim.VillageVisit{{Trip: "t", VillageID: ipswichID, VillageName: "Ipswich",
					Began: roadAgo(50 * time.Hour), Ended: roadAgo(26 * time.Hour)}}
			}},
		"travel_another_is_away_and_he_may_not": {"The same day, and Elizabeth Ellis has gone to Ipswich before him. He is not offered the " +
			"journey, and reads where she is and until when.",
			func(snap *sim.Snapshot, m *sim.ActorSnapshot) {
				m.Travel = nil
				m.Acquaintances["Elizabeth Ellis"] = sim.Acquaintance{}
				snap.Away = append(snap.Away, sim.AwayPerson{ID: "elizabeth", DisplayName: "Elizabeth Ellis", Status: sim.AwayTraveling,
					Since: roadAgo(3 * time.Hour), Trip: &sim.Trip{ID: "t", VillageID: ipswichID, VillageName: "Ipswich", Nights: 2}})
			}},
		"travel_home_again_in_a_fog": {"LLM-1638. Moses was in Ipswich, was called home, and stands at the sign since a moment. He reads how he came.",
			func(snap *sim.Snapshot, m *sim.ActorSnapshot) {
				travelAlone(snap, m, sim.TilePos{X: 1, Y: 0})
				m.Travel = nil
				m.Notices = []sim.ChangeNotice{{ID: 1, OccurredAt: snap.PublishedAt, Data: sim.JourneyFogChange{Village: "Ipswich", There: true}}}
			}},
		"travel_on_the_way_to_the_sign": {"Moses has chosen to go for two nights, and walks to the sign.",
			func(snap *sim.Snapshot, m *sim.ActorSnapshot) {
				travelAlone(snap, m, sim.TilePos{X: 10, Y: 0})
				m.TravelPlan, m.MoveDestKind, m.MoveDestObjectID = &plan, sim.MoveDestinationObjectVisit, roadSign
			}},
		"travel_at_the_sign": {"He has come to the sign, and the journey begins in some seconds.",
			func(snap *sim.Snapshot, m *sim.ActorSnapshot) {
				travelAlone(snap, m, sim.TilePos{X: sim.StartArea().X + 3, Y: -20})
				there := plan
				there.AtSign = sightPublished
				m.TravelPlan = &there
			}},
	} {
		perceptionScenarios = append(perceptionScenarios, perceptionScenario{
			name: name, summary: "LLM-1551: " + c.summary,
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return travelScene(c.change), sightMoses, nil },
		})
	}
}

const travelHeading = "## A journey to another village"

// When the section is there although he could go, and when it is not. The tool follows it
// (handlers TestTravelIsOfferedWithItsSection).
func TestTheJourneyGivesWay(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*sim.Snapshot, *sim.ActorSnapshot)
		want   bool
	}{
		"nothing else":       {nil, true},
		"he has no such day": {func(_ *sim.Snapshot, m *sim.ActorSnapshot) { m.Travel = nil }, false},
		"somebody waits for his answer to an offer": {func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
			snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{1: {ID: 1, BuyerID: sightMarsh, SellerID: sightMoses, ItemKind: "flour", Qty: 1,
				Amount: 3, State: sim.PayLedgerStatePending, CreatedAt: sightPublished, ExpiresAt: sightPublished.Add(time.Minute), HuddleID: sightHuddle}}
		}, false},
		"the court sits where he is": {func(_ *sim.Snapshot, m *sim.ActorSnapshot) { m.AtCourt = true }, false},
	} {
		p := Build(travelScene(c.change), sightMoses, nil)
		text := combinedPrompt(Render(p, DefaultRenderConfig()))
		if p.Travel.Offered() != c.want || strings.Contains(text, travelHeading) != c.want {
			t.Errorf("%s: offered %v, and the text has it: %v", name, p.Travel.Offered(), strings.Contains(text, travelHeading))
		}
	}
}

// On his way he reads of the journey, unless somebody calls him: at the sign it would tell him to
// wait there.
func TestACallComesBeforeTheJourney(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*sim.Snapshot, *sim.ActorSnapshot)
		want   bool
	}{
		"nobody calls": {func(*sim.Snapshot, *sim.ActorSnapshot) {}, true},
		"the court calls": {func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
			withCourtCall(snap, sightMoses, sim.CourtCallSnapshot{Summoned: true}, false)
		}, false},
	} {
		snap := travelScene(func(snap *sim.Snapshot, m *sim.ActorSnapshot) {
			withCourtClock(snap)
			travelAlone(snap, m, sim.TilePos{X: sim.StartArea().X + 3, Y: -20})
			m.TravelPlan = &sim.TravelPlan{VillageID: ipswichID, Village: "Ipswich", Sign: roadSign, Nights: 1, AtSign: sightPublished}
			c.change(snap, m)
		})
		if text := combinedPrompt(Render(Build(snap, sightMoses, nil), DefaultRenderConfig())); strings.Contains(text, travelHeading) != c.want {
			t.Errorf("%s: %s", name, text)
		}
	}
}

// Of the people whom he knows there, the one whose namesake is with him is left out
// (homecoming.go).
func TestTheJourneyNamesNoNamesakeOfWhoIsHere(t *testing.T) {
	snap := travelScene(func(snap *sim.Snapshot, m *sim.ActorSnapshot) {
		m.Relationships = map[sim.ActorID]*sim.Relationship{"g": {}, "ann": {}, "other": {}}
		ipswich := &sim.GuestMark{VillageID: ipswichID, VillageName: "Ipswich"}
		snap.Away = []sim.AwayPerson{
			{ID: "ann", DisplayName: "Ann Hale of Ipswich", Status: sim.AwayLeft, Guest: ipswich},
			{ID: "g", DisplayName: snap.Actors[sightMarsh].DisplayName + " of Ipswich", Status: sim.AwayLeft, Guest: ipswich},
			{ID: "other", DisplayName: "Ann Hale of Lynn", Status: sim.AwayLeft, Guest: &sim.GuestMark{VillageID: "lynn", VillageName: "Lynn"}},
		}
	})
	if got := Build(snap, sightMoses, nil).Travel.Offers[0].Knows; len(got) != 1 || got[0] != "Ann Hale of Ipswich" {
		t.Errorf("%q", got)
	}
}

func TestWhenSomebodyIsBack(t *testing.T) {
	snap := &sim.Snapshot{VillageLocation: time.UTC, PublishedAt: time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)} // a Tuesday
	for name, c := range map[string]struct {
		left   time.Duration // before now
		nights int
		want   string
	}{
		"today, for one night":           {2 * time.Hour, 1, "tomorrow"},
		"today, for two":                 {2 * time.Hour, 2, "on Thursday"},
		"yesterday, for one":             {20 * time.Hour, 1, "today"},
		"three days ago, for one":        {72 * time.Hour, 1, "before now"},
		"an operator who said no nights": {2 * time.Hour, 0, ""},
	} {
		if got := backWhen(snap, snap.PublishedAt.Add(-c.left), c.nights); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
