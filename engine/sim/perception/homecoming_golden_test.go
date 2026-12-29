package perception

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// homecoming_golden_test.go — LLM-1550: a villager at home in the days after a visit.

const beverlyID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

// homeAgain is the sighting scene with Moses James back from Beverly two hours before now. He
// dealt with Beverly's Hannah Boggs and John Ellis, and met its Josiah Thorne.
func homeAgain(change func(*sim.Snapshot, *sim.ActorSnapshot)) *sim.Snapshot {
	snap, _, _ := sightingScenario("seen_yesterday")
	snap.VillageName, snap.VillageLocation = "Salem", time.UTC
	moses := snap.Actors[sightMoses]
	ended := snap.PublishedAt.Add(-2 * time.Hour)
	began := ended.Add(-18 * time.Hour)
	moses.Visits = []sim.VillageVisit{{Trip: "t", VillageID: beverlyID, VillageName: "Beverly", Began: began, Ended: ended}}
	moses.Relationships = map[sim.ActorID]*sim.Relationship{}
	for i, p := range []struct{ name, summary string }{
		{"Hannah Boggs of Beverly", "Mistress Boggs keeps an orderly house. She named four coins for the bed and held to it."},
		{"John Ellis of Beverly", "John Ellis keeps a straight count, and turned down my flour without a hard word."},
		{"Moses James of Beverly", ""},
		{"Josiah Thorne of Beverly", ""},
	} {
		id := sim.ActorID(p.name)
		at := began.Add(time.Duration(i+1) * time.Hour)
		moses.Visits[0].Met = append(moses.Visits[0].Met, id)
		moses.Relationships[id] = &sim.Relationship{SummaryText: p.summary, InteractionCount: 9 - i, LastInteractionAt: &at}
		snap.Away = append(snap.Away, sim.AwayPerson{ID: id, DisplayName: p.name, Kind: sim.KindNPCShared, Status: sim.AwayLeft,
			Guest: &sim.GuestMark{VillageID: beverlyID, VillageName: "Beverly"}})
	}
	at := began.Add(3 * time.Hour)
	moses.Relationships["Moses James of Beverly"].SalientFacts = []sim.SalientFact{
		sim.NewSalientFact(began.Add(-time.Hour), sim.InteractionPaid, "Of an earlier visit."),
		sim.NewSalientFact(at, sim.InteractionHeard, "You carry my name, sir."),
		sim.NewSalientFact(at, sim.InteractionPaid, "I paid Moses James of Beverly 2 coins for 1 sack of flour."),
	}
	snap.Away = append(snap.Away, sim.AwayPerson{ID: "hannah", DisplayName: "Hannah Boggs", Status: sim.AwayTraveling, Since: began})
	if change != nil {
		change(snap, moses)
	}
	return snap
}

func init() {
	// The Hannah Boggs of Salem comes in and speaks to him.
	withHannah := func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
		snap.Away = slices.DeleteFunc(snap.Away, func(p sim.AwayPerson) bool { return p.ID == "hannah" })
		hannah := *snap.Actors[sightMarsh]
		hannah.DisplayName, hannah.Role = "Hannah Boggs", "innkeeper"
		snap.Actors[sightMoses].Acquaintances["Hannah Boggs"] = sim.Acquaintance{}
		snap.Actors["hannah"] = &hannah
		for _, h := range snap.Huddles {
			if _, in := h.Members[sightMoses]; in {
				h.Members["hannah"] = struct{}{}
			}
		}
	}
	for name, c := range map[string]struct {
		summary string
		change  func(*sim.Snapshot, *sim.ActorSnapshot)
	}{
		"home_again_from_another_village": {"LLM-1550: Moses James came home from Beverly this morning. He reads so first, " +
			"with what he thinks of two people. Of a third there is only the deal, and of the last only that he met him. Beverly's " +
			"Hannah Boggs and Moses James have the names of a neighbor and of himself.", nil},
		"home_again_with_her_namesake_here": {"LLM-1550: Hannah Boggs of Salem stands before him. What he dealt with Hannah Boggs " +
			"of Beverly is left out: he answered her with it when she asked about the last business between them.", withHannah},
		"home_again_with_an_agent_of_his_own": {"LLM-1550: the same for a villager with an agent of his own, two days later. What he " +
			"thinks of people is in his files, so he reads only the names.", func(snap *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Kind = sim.KindNPCStateful
			for _, r := range a.Relationships {
				r.SummaryText = ""
			}
			v := &a.Visits[0]
			v.Began, v.Ended = v.Began.Add(-48*time.Hour), v.Ended.Add(-48*time.Hour)
			for _, r := range a.Relationships {
				for i := range r.SalientFacts {
					r.SalientFacts[i].At = r.SalientFacts[i].At.Add(-48 * time.Hour)
				}
			}
		}},
	} {
		perceptionScenarios = append(perceptionScenarios, perceptionScenario{
			name: name, summary: c.summary,
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return homeAgain(c.change), sightMoses, nil },
		})
	}
}

func homecomingText(snap *sim.Snapshot, id sim.ActorID) string {
	var b strings.Builder
	renderHomecoming(&b, buildHomecoming(snap, snap.Actors[id], nil))
	return b.String()
}

func TestHomecoming_WhenAndWho(t *testing.T) {
	later := func(d time.Duration) func(*sim.Snapshot, *sim.ActorSnapshot) {
		return func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { snap.PublishedAt = snap.PublishedAt.Add(d) }
	}
	for name, c := range map[string]struct {
		change func(*sim.Snapshot, *sim.ActorSnapshot)
		want   string // the beginning, or "" for nothing
	}{
		"on the day":    {nil, "You came home to Salem this morning, from your visit to Beverly.\nThe people you dealt with there:\n- Hannah Boggs of Beverly, who is not your neighbor Hannah Boggs: "},
		"two days on":   {later(48 * time.Hour), "You came home to Salem two days ago, from your visit to Beverly.\n"},
		"three days on": {later(72 * time.Hour), ""},
		"still away":    {func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Visits[0].Ended = time.Time{} }, ""},
		"never away":    {func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Visits = nil }, ""},
		"a guest":       {func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Guest = &sim.GuestMark{VillageName: "Beverly"} }, ""},
		"no word of the people": {func(snap *sim.Snapshot, a *sim.ActorSnapshot) { a.Relationships = nil },
			"You came home to Salem this morning, from your visit to Beverly.\n\n"},
		"the last of two visits": {func(_ *sim.Snapshot, a *sim.ActorSnapshot) {
			v := a.Visits[0]
			v.VillageName, v.Met, v.Began, v.Ended = "Ipswich", nil, v.Ended.Add(10*time.Minute), v.Ended.Add(time.Hour)
			a.Visits = append(a.Visits, v)
		}, "You came home to Salem this afternoon, from your visit to Ipswich.\n\n"},
	} {
		got := homecomingText(homeAgain(c.change), sightMoses)
		if c.want == "" && got != "" || !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// A guest from Beverly with whom he talks at home is no part of the journey. And whom he met
	// there stays a part of it, also when they meet again.
	snap := homeAgain(func(snap *sim.Snapshot, a *sim.ActorSnapshot) {
		now := snap.PublishedAt
		a.Relationships["guest"] = &sim.Relationship{SummaryText: "GUEST", InteractionCount: 50, LastInteractionAt: &now}
		snap.Actors["guest"] = &sim.ActorSnapshot{DisplayName: "Ann Hale of Beverly", Guest: &sim.GuestMark{VillageID: beverlyID, VillageName: "Beverly"}}
		a.Relationships["Hannah Boggs of Beverly"].LastInteractionAt = &now
	})
	if got := homecomingText(snap, sightMoses); strings.Contains(got, "GUEST") || !strings.Contains(got, "- Hannah Boggs of Beverly") {
		t.Errorf("whom he met: %q", got)
	}
	// Hannah Boggs of Salem comes to him: nothing of the other one is there. A guest of that name
	// from a third village is no neighbor.
	snap = homeAgain(func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
		snap.Actors["hannah"] = &sim.ActorSnapshot{DisplayName: "Hannah Boggs"}
		snap.Actors["guest"] = &sim.ActorSnapshot{DisplayName: "Hannah Boggs", Guest: &sim.GuestMark{VillageName: "Ipswich"}}
	})
	for with, there := range map[sim.ActorID]bool{"hannah": false, "guest": true} {
		var b strings.Builder
		renderHomecoming(&b, buildHomecoming(snap, snap.Actors[sightMoses], []HuddleMember{{ID: with}}))
		if got := b.String(); strings.Contains(got, "Hannah Boggs of Beverly") != there || !strings.Contains(got, "John Ellis of Beverly") {
			t.Errorf("with %s: %q", with, got)
		}
	}
	// recall has the same rule for who is with him: also when they have not begun to speak.
	snap = homeAgain(func(snap *sim.Snapshot, a *sim.ActorSnapshot) {
		snap.Actors["hannah"] = &sim.ActorSnapshot{DisplayName: "Hannah Boggs", Kind: sim.KindNPCShared}
		a.CurrentHuddleID, a.ColocatedAudienceIDs = "", []sim.ActorID{"hannah"}
	})
	if got := Build(snap, sightMoses, nil).Homecoming; got == nil || slices.ContainsFunc(got.Dealt, func(p HomecomingPeer) bool { return p.Name == "Hannah Boggs of Beverly" }) {
		t.Errorf("Hannah stands beside him: %+v", got)
	}
	for _, p := range BuildRecallFacts(snap, sightMoses).People {
		if p.WithHim != (p.Name == "Hannah Boggs") {
			t.Errorf("recall: %+v", p)
		}
	}
	// A neighbor of his is no part of the journey, whatever they had to do that day.
	snap = homeAgain(func(snap *sim.Snapshot, a *sim.ActorSnapshot) {
		at := a.Visits[0].Began.Add(time.Hour)
		a.Relationships[sightElizabeth] = &sim.Relationship{SummaryText: "NEIGHBOR", InteractionCount: 50, LastInteractionAt: &at}
	})
	if got := homecomingText(snap, sightMoses); strings.Contains(got, "NEIGHBOR") {
		t.Errorf("a neighbor stands among the people of Beverly: %q", got)
	}
}
