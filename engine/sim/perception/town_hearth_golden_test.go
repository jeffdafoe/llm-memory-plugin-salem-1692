package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// town_hearth_golden_test.go — LLM-1580: the fire in the Meeting House, which the town pays
// for and its constable keeps in.

// constableByTheTownsFire is Constable Gideon Marsh at his post at 8:10 on a winter day.
func constableByTheTownsFire(pile int, change func(*sim.Snapshot, *sim.ActorSnapshot)) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now, start, end := 8*60+10, 8*60, 18*60
	gideon := &sim.ActorSnapshot{
		Kind: sim.KindNPCStateful, DisplayName: "Constable Gideon Marsh", Role: "constable", State: sim.StateIdle,
		Pos: sim.WorldPos{X: 560, Y: -1488}.Tile(), InsideStructureID: "meeting_house", WorkStructureID: "meeting_house",
		ScheduleStartMin: &start, ScheduleEndMin: &end, Coins: 15,
		Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{}, AttributeSlugs: []string{sim.AttrConstable},
	}
	snap := &sim.Snapshot{
		PublishedAt: hearthClock, LocalDateUTC: hearthClock, LocalMinuteOfDay: &now, NeedThresholds: sim.NeedThresholds{}, Assets: emptyAssetSet,
		HearthLowMinutes: 60, TownHearth: "meeting_house",
		Environment: sim.WorldEnvironment{Weather: "clear", TownWood: pile},
		Actors:      map[sim.ActorID]*sim.ActorSnapshot{"gideon": gideon},
		Structures:  map[sim.StructureID]*sim.Structure{"meeting_house": plainStructure("meeting_house", "Meeting House")},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{"meeting_house": {ID: "meeting_house", DisplayName: "Meeting House",
			Pos: sim.WorldPos{X: 560, Y: -1488}, Tags: []string{sim.TagMeetingHouse, sim.TagHearth}}},
	}
	if change != nil {
		change(snap, gideon)
	}
	return snap, "gideon", nil
}

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{name: "constable_at_the_towns_cold_hearth", summary: "a winter morning, nobody is cold: the constable is to feed the town's fire off the town's pile (LLM-1580)",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return constableByTheTownsFire(12, nil) }},
		perceptionScenario{name: "constable_at_the_towns_bare_woodpile", summary: "the town has no wood: he reads why there is no fire, and is offered nothing (LLM-1580)",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return constableByTheTownsFire(0, nil) }},
		perceptionScenario{name: "constable_woken_for_the_towns_low_fire", summary: "the wake for the town's fire as it burns down (LLM-1580)",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, id, _ := constableByTheTownsFire(5, func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
					s.VillageObjects["meeting_house"].HearthLitUntil = hearthClock.Add(30 * time.Minute)
				})
				return snap, id, []sim.WarrantMeta{{TriggerActorID: id, Reason: sim.HearthLowWarrantReason{HearthID: "meeting_house", Town: true}}}
			}},
	)
}

// When he reads of the fire, and when the tool goes with it.
func TestTownHearth_WhenItIsSaid(t *testing.T) {
	month := func(m time.Month) func(*sim.Snapshot, *sim.ActorSnapshot) {
		return func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.LocalDateUTC = time.Date(2026, m, 5, 0, 0, 0, 0, time.UTC)
		}
	}
	for _, tc := range []struct {
		name         string
		pile         int
		change       func(*sim.Snapshot, *sim.ActorSnapshot)
		said, stokes bool
	}{
		{"a winter morning", 4, nil, true, true},
		{"March", 4, month(time.March), true, true},
		{"April", 4, month(time.April), false, false},
		{"April, in a storm", 4, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			month(time.April)(s, a)
			s.Environment.Weather = sim.WeatherStorm
		}, true, true},
		{"a bare pile", 0, nil, true, false},
		{"a bare pile, wood of his own", 0, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Inventory["firewood"] = 5 }, true, false},
		{"it burns well", 4, func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.VillageObjects["meeting_house"].HearthLitUntil = hearthClock.Add(2 * time.Hour)
		}, false, false},
		{"embers that last till he goes", 4, func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			ten := 17*60 + 10
			s.LocalMinuteOfDay, s.VillageObjects["meeting_house"].HearthLitUntil = &ten, hearthClock.Add(55*time.Minute)
		}, false, false},
		{"embers that do not", 4, func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			ten := 17*60 + 10
			s.LocalMinuteOfDay, s.VillageObjects["meeting_house"].HearthLitUntil = &ten, hearthClock.Add(45*time.Minute)
		}, true, true},
		{"after his hours", 4, func(s *sim.Snapshot, _ *sim.ActorSnapshot) { late := 19 * 60; s.LocalMinuteOfDay = &late }, false, false},
		{"he is out of doors", 4, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.InsideStructureID = "" }, false, false},
		{"he is feeding it", 4, func(_ *sim.Snapshot, a *sim.ActorSnapshot) {
			a.SourceActivityKind, a.SourceActivityObjectID = sim.SourceActivityStoke, "meeting_house"
		}, false, false},
		{"he is no constable", 4, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.AttributeSlugs = nil }, false, false},
		{"the town keeps no hearth", 4, func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.TownHearth = "" }, false, false},
	} {
		snap, id, warrants := constableByTheTownsFire(tc.pile, tc.change)
		p := Build(snap, id, warrants)
		if said := strings.Contains(combinedPrompt(Render(p, DefaultRenderConfig())), "## The town's fire"); said != tc.said || p.Hearth.OffersStoke() != tc.stokes {
			t.Errorf("%s: said %v, stoke offered %v; want %v, %v", tc.name, said, p.Hearth.OffersStoke(), tc.said, tc.stokes)
		}
	}
}
