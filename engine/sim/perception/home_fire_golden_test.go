package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// home_fire_golden_test.go — LLM-1366. The prompt side of the fire in a
// villager's home (sim.HomeFireBurns).

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "chilled_at_home_in_snowstorm",
		summary: "LLM-1366: Lewis chilled in his own house in a snowstorm. A villager's home has a fire while a villager " +
			"is in it, so he reads the warm line (the fire here is working the chill out of him), not the bare roof of " +
			"cold_in_unheated_room_snowstorm, where the cold still creeps in.",
		build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			snap, lewis, warrants := atHome(coldOutdoorsInSnowstorm())
			snap.Actors[lewis].Needs[sim.ColdNeedKey] = 11 // mild ("chilled")
			return snap, lewis, warrants
		},
	}, perceptionScenario{
		name: "cold_at_home_on_frost_night",
		summary: "LLM-1366: Lewis, cold past red, home from a frost night. Contrast chilled_indoors_on_frost_night, a " +
			"room that is nobody's home: there only the roof helps.",
		build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			return atHome(coldOutdoorsOnFrostNight())
		},
	}, perceptionScenario{
		name: "keeper_cold_outdoors_home_hearth_out",
		summary: "LLM-1366: a keeper who lives over a hearth, outdoors on a frost night with that fire out. Her home is " +
			"named as shelter for free with no word of a fire: her fire burns only while it is fed.",
		build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			return homeWithHearth(time.Time{})
		},
	}, perceptionScenario{
		name:    "keeper_cold_outdoors_home_hearth_lit",
		summary: "LLM-1366: the same keeper while her hearth burns: the way home names the fire.",
		build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			return homeWithHearth(hearthClock.Add(3 * time.Hour))
		},
	})
}

// atHome puts a scene's subject inside their own home.
func atHome(snap *sim.Snapshot, id sim.ActorID, warrants []sim.WarrantMeta) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap.Actors[id].InsideStructureID = snap.Actors[id].HomeStructureID
	return snap, id, warrants
}

// homeWithHearth is the frost night with the subject's home tagged as a hearth,
// its fire burning until litUntil.
func homeWithHearth(litUntil time.Time) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, warrants := coldOutdoorsOnFrostNight()
	snap.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{"walker_house": {
		ID: "walker_house", DisplayName: "Walker House", OwnerActorID: id,
		Tags: []string{sim.TagHearth}, HearthLitUntil: litUntil,
	}}
	return snap, id, warrants
}

// TestColdSelf_LowHomeHearthIsNotPromised: the way home names a keeper's fire only
// while it will still burn when they get there.
func TestColdSelf_LowHomeHearthIsNotPromised(t *testing.T) {
	for _, tt := range []struct {
		left time.Duration
		want bool
	}{{0, false}, {time.Minute, false}, {59 * time.Minute, false}, {time.Hour, true}, {3 * time.Hour, true}} {
		snap, id, _ := homeWithHearth(hearthClock.Add(tt.left)) // "low" is under 60 minutes here
		var b strings.Builder
		renderColdSelf(&b, buildColdSelf(snap, id, snap.Actors[id]))
		if got := strings.Contains(b.String(), "the fire there will warm you through"); got != tt.want {
			t.Errorf("%v of fire left: promises the fire = %v, want %v:\n%s", tt.left, got, tt.want, b.String())
		}
	}
}

// TestColdSelf_HomeFireFollowsTheSweep holds the warm line against the real
// sweep: it says that the fire is working exactly where the cold falls at the
// rate of a fire.
func TestColdSelf_HomeFireFollowsTheSweep(t *testing.T) {
	const byFire = -10 * sim.DefaultColdWarmRecoveryPerMinuteX100 / 100 // ten minutes of it
	in := func(house sim.StructureID) func(*sim.Snapshot, *sim.ActorSnapshot) {
		return func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.InsideStructureID = house }
	}
	neighbour := func(kind sim.ActorKind, home, inside sim.StructureID) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{Kind: kind, HomeStructureID: home, InsideStructureID: inside}
	}
	tests := []struct {
		name   string
		change func(*sim.Snapshot, *sim.ActorSnapshot)
		warm   bool
	}{
		{"in his own home", in("walker_house"), true},
		{"in a neighbour's empty home: he is the villager in it", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.Actors["anne"] = neighbour(sim.KindNPCShared, "scott_house", "")
			a.InsideStructureID = "scott_house"
		}, true},
		{"in a home of people who are only scenery", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.Actors["ruth"] = neighbour(sim.KindDecorative, "colby_house", "colby_house")
			a.InsideStructureID = "colby_house"
		}, true},
		{"in a room that is nobody's home", in("meeting_house"), false},
		{"in a player's tent", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.Actors["wendy"] = neighbour(sim.KindPC, "tent", "tent")
			a.InsideStructureID = "tent"
		}, false},
		{"outdoors", in(""), false},
		{"in his own home over a hearth that is out", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{"walker_house": {ID: "walker_house", Tags: []string{sim.TagHearth}}}
			a.InsideStructureID = "walker_house"
		}, false},
		{"in his own home over a burning hearth", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.PublishedAt = time.Now() // the sweep reads the real clock
			s.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{"walker_house": {
				ID: "walker_house", Tags: []string{sim.TagHearth}, HearthLitUntil: s.PublishedAt.Add(time.Hour),
			}}
			a.InsideStructureID = "walker_house"
		}, true},
	}
	skies := []struct {
		name  string
		build func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta)
	}{
		{"frost night", coldOutdoorsOnFrostNight},
		{"snowstorm", coldOutdoorsInSnowstorm},
		{"rain", coldOutdoorsInStorm},
	}
	for _, sky := range skies {
		for _, tt := range tests {
			t.Run(sky.name+"/"+tt.name, func(t *testing.T) {
				snap, id, _ := sky.build()
				snap.ColdStormIndoorsPerMinuteX100 = sim.DefaultColdStormIndoorsPerMinuteX100
				a := snap.Actors[id]
				tt.change(snap, a)
				moved := coldAfterSweep(t, snap, a)
				if fast := moved == byFire; fast != tt.warm {
					t.Fatalf("the sweep moved the cold by %d in ten minutes, want warm=%v", moved, tt.warm)
				}
				var b strings.Builder
				renderColdSelf(&b, buildColdSelf(snap, "", a))
				if got := strings.Contains(b.String(), "the fire here is working the chill out of you"); got != tt.warm {
					t.Errorf("says the fire warms = %v, want %v:\n%s", got, tt.warm, b.String())
				}
			})
		}
	}
}
