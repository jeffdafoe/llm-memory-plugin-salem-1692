package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cold_shop_hours_golden_test.go — LLM-1363: the two storm lines held against what
// the engine does. Outdoors, the cloak tail gives a destination only to a shop that
// is open; indoors, the line says the cold grows exactly when the sweep raises it.

type sceneBuilder func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta)

// atShopHour sets the village clock to minute, with the phase that goes with it
// (the live village: day from 07:00, night from 19:00), and opens the General
// Store from 09:00 to 21:00, the live hours. So at 20:00 it is night and the shop
// is open, and at 08:00 it is day and the shop is shut.
func atShopHour(build sceneBuilder, minute int) sceneBuilder {
	return func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		snap, id, warrants := build()
		opens, shuts := 540, 1260
		snap.LocalMinuteOfDay = &minute
		snap.Phase = sim.PhaseDay
		if minute < 420 || minute >= 1140 {
			snap.Phase = sim.PhaseNight
		}
		snap.Actors["josiah"].ScheduleStartMin = &opens
		snap.Actors["josiah"].ScheduleEndMin = &shuts
		return snap, id, warrants
	}
}

// inWinter is inJanuary for a builder.
func inWinter(build sceneBuilder) sceneBuilder {
	return func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return inJanuary(build()) }
}

// frostAt is atShopHour under the clear January sky of onFrostNight.
func frostAt(build sceneBuilder, minute int) sceneBuilder {
	return atShopHour(func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return onFrostNight(build()) }, minute)
}

// rememberingShut gives Lewis a live memory of finding the General Store shut.
func rememberingShut(build sceneBuilder) sceneBuilder {
	return func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		snap, id, warrants := build()
		snap.Actors[id].Observed = shutMemory(snap.PublishedAt.Add(-time.Hour))
		return snap, id, warrants
	}
}

// shutMemory is the memory of having found the General Store shut at the instant at.
func shutMemory(at time.Time) sim.ObservedStates {
	return sim.NewObservedStates(map[sim.ObservedStateKey]time.Time{
		{StructureID: "general_store", Condition: sim.ObservedClosed}: at,
	})
}

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "cold_outdoors_in_night_storm_shop_shut",
			summary: "LLM-1363: cold_outdoors_in_storm_coat_for_sale at ten at night, when the General Store (9 to 9) is " +
				"shut. The cloak is named with the hour the shop opens and no (destination: …): a walk to a shut door is " +
				"only more time in the storm. The free relief, any roof and his own home, still leads.",
			build: atShopHour(coldOutdoorsInStormCoatForSale, 1320),
		},
		perceptionScenario{
			name:    "cold_outdoors_in_night_snowstorm_shop_shut",
			summary: "LLM-1363: the same night in January, so the storm is snow. The shop line does not change.",
			build:   inWinter(atShopHour(coldOutdoorsInStormCoatForSale, 1320)),
		},
		perceptionScenario{
			name: "cold_outdoors_in_night_storm_shop_open",
			summary: "LLM-1363: the same storm at eight in the evening. Night began at seven, but the General Store is open " +
				"until nine, so the walk makes sense and the destination stands. The shop's hours decide, not the dark.",
			build: atShopHour(coldOutdoorsInStormCoatForSale, 1200),
		},
		perceptionScenario{
			name: "cold_outdoors_in_morning_storm_before_opening",
			summary: "LLM-1363: the same storm at eight in the morning. It is day, but the shop opens at nine, so there is no " +
				"destination yet and the line gives the hour.",
			build: atShopHour(coldOutdoorsInStormCoatForSale, 480),
		},
		perceptionScenario{
			name: "cold_outdoors_in_storm_shop_found_shut",
			summary: "LLM-1363: noon, inside the shop's hours, but Lewis went there not long ago and found nobody. The rule of " +
				"the other walk-to lines (businessRememberedShut): not a destination until the memory fades.",
			build: rememberingShut(atShopHour(coldOutdoorsInStormCoatForSale, 720)),
		},
		perceptionScenario{
			name: "cold_outdoors_in_night_storm_threadbare_coat_shop_shut",
			summary: "LLM-1363: cold_outdoors_in_storm_threadbare_coat at ten at night. The coat is worn thin and the shop is " +
				"shut: the same rule as for a man with no coat.",
			build: atShopHour(coldOutdoorsInStormThreadbareCoat, 1320),
		},
		perceptionScenario{
			name:    "cold_outdoors_in_night_storm_threadbare_coat_shop_open",
			summary: "LLM-1363: the same threadbare coat at eight in the evening, with the shop still open: the destination stands.",
			build:   atShopHour(coldOutdoorsInStormThreadbareCoat, 1200),
		},
		perceptionScenario{
			name: "cold_outdoors_on_frost_evening_shop_open",
			summary: "LLM-1363: a frost night at eight in the evening. The frost's cloak line follows the same rule as the " +
				"storm's: the shop is open until nine, so it is a place to walk to. Contrast " +
				"cold_outdoors_on_frost_night_coat_for_sale, where it is shut.",
			build: frostAt(coldOutdoorsInStormCoatForSale, 1200),
		},
		perceptionScenario{
			name: "cold_in_unheated_room_storm_no_creep",
			summary: "LLM-1363: cold_in_unheated_room_storm with cold_storm_indoors_per_minute_x100 at 0. The sweep holds the " +
				"cold still under a roof, so the line says he grows no colder, and not that the cold creeps in.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, id, warrants := coldInUnheatedRoomStorm()
				snap.ColdStormIndoorsPerMinuteX100 = 0
				return snap, id, warrants
			},
		},
	)
}

// coldLinesOf renders the subject's cold lines alone.
func coldLinesOf(snap *sim.Snapshot, a *sim.ActorSnapshot) string {
	var b strings.Builder
	renderColdSelf(&b, buildColdSelf(snap, "", a))
	return b.String()
}

// TestColdSelf_CloakSellerFollowsTheShop walks the shop's axes in every exposed
// scene: rain, snow and frost, with no cloak and with a threadbare one. An open shop
// is a destination; a shut one is named, says why, and is no destination.
func TestColdSelf_CloakSellerFollowsTheShop(t *testing.T) {
	const walkTo = "(destination: general_store)"
	type change func(snap *sim.Snapshot, lewis, josiah *sim.ActorSnapshot)
	shops := []struct {
		name   string
		minute int
		change change
		shut   string // "" when the shop is worth the walk
	}{
		{"evening, still open", 1200, nil, ""},
		{"a minute before closing", 1259, nil, ""},
		{"at closing", 1260, nil, "stays shut for the day — it opens at 9 in the morning"},
		{"after midnight", 120, nil, "stays shut until 9 in the morning"},
		{"staying open late", 1320, func(s *sim.Snapshot, _, josiah *sim.ActorSnapshot) {
			until := s.PublishedAt.Add(time.Hour)
			josiah.OpenUntil = &until
		}, ""},
		{"closed early", 1200, func(s *sim.Snapshot, _, josiah *sim.ActorSnapshot) {
			until := s.PublishedAt.Add(time.Hour)
			josiah.ClosedUntil = &until
		}, "stays shut for the day — it opens at 9 in the morning"},
		{"found shut inside its hours", 1200, func(s *sim.Snapshot, lewis, _ *sim.ActorSnapshot) {
			lewis.Observed = shutMemory(s.PublishedAt)
		}, "found it shut up"},
		{"the memory has faded", 1200, func(s *sim.Snapshot, lewis, _ *sim.ActorSnapshot) {
			lewis.Observed = shutMemory(s.PublishedAt.Add(-sim.ClosedBusinessMemoryTTL - time.Minute))
		}, ""},
		{"found shut, and out of hours", 1320, func(s *sim.Snapshot, lewis, _ *sim.ActorSnapshot) {
			lewis.Observed = shutMemory(s.PublishedAt)
		}, "stays shut for the day — it opens at 9 in the morning"},
		// Already on the way there: an old memory does not turn him round, but the
		// posted hours do.
		{"walking there with a memory of finding it shut", 1200, func(s *sim.Snapshot, lewis, _ *sim.ActorSnapshot) {
			lewis.Observed = shutMemory(s.PublishedAt)
			lewis.MoveDestKind = sim.MoveDestinationStructureVisit
			lewis.MoveDestStructureID = "general_store"
		}, ""},
		{"walking there as it closes", 1260, func(_ *sim.Snapshot, lewis, _ *sim.ActorSnapshot) {
			lewis.MoveDestKind = sim.MoveDestinationStructureVisit
			lewis.MoveDestStructureID = "general_store"
		}, "stays shut for the day — it opens at 9 in the morning"},
		{"sells no cloak", 1200, func(_ *sim.Snapshot, _, josiah *sim.ActorSnapshot) { josiah.Goods = sim.Goods{} }, "nowhere"},
		{"another shop is open", 1320, func(s *sim.Snapshot, _, josiah *sim.ActorSnapshot) {
			opens, shuts := 0, 1440
			other := *josiah
			other.WorkStructureID = "tailor"
			other.ScheduleStartMin, other.ScheduleEndMin = &opens, &shuts
			s.Actors["prudence"] = &other
			s.Structures["tailor"] = plainStructure("tailor", "Tailor")
		}, "elsewhere"},
	}
	scenes := []struct {
		name string
		at   func(minute int) sceneBuilder
	}{
		{"rain, no cloak", func(m int) sceneBuilder { return atShopHour(coldOutdoorsInStormCoatForSale, m) }},
		{"rain, threadbare", func(m int) sceneBuilder { return atShopHour(coldOutdoorsInStormThreadbareCoat, m) }},
		{"snow, no cloak", func(m int) sceneBuilder { return inWinter(atShopHour(coldOutdoorsInStormCoatForSale, m)) }},
		{"snow, threadbare", func(m int) sceneBuilder { return inWinter(atShopHour(coldOutdoorsInStormThreadbareCoat, m)) }},
		{"frost, no cloak", func(m int) sceneBuilder { return frostAt(coldOutdoorsInStormCoatForSale, m) }},
		{"frost, threadbare", func(m int) sceneBuilder { return frostAt(coldOutdoorsInStormThreadbareCoat, m) }},
	}
	for _, scene := range scenes {
		for _, shop := range shops {
			t.Run(scene.name+"/"+shop.name, func(t *testing.T) {
				snap, id, _ := scene.at(shop.minute)()
				if shop.change != nil {
					shop.change(snap, snap.Actors[id], snap.Actors["josiah"])
				}
				got := coldLinesOf(snap, snap.Actors[id])
				// The free relief stands, and comes before any word of a cloak.
				free, paid, _ := strings.Cut(got, "(destination: walker_house)")
				if !strings.Contains(free, "Any roof will stop") || strings.Contains(free, "cloak") || paid == "" {
					t.Errorf("the free way out should lead:\n%s", got)
				}
				switch shop.shut {
				case "nowhere":
					if strings.Contains(paid, "General Store") || strings.Contains(paid, "(destination:") {
						t.Errorf("nobody sells a cloak, so no shop should be named:\n%s", got)
					}
				case "":
					if !strings.Contains(got, walkTo) || strings.Contains(got, "shut") {
						t.Errorf("an open shop should be a destination and not read as shut:\n%s", got)
					}
				case "elsewhere":
					if strings.Contains(got, "General Store") || !strings.Contains(got, "(destination: tailor)") {
						t.Errorf("only the open shop should be named:\n%s", got)
					}
				default:
					if strings.Contains(paid, "(destination:") || strings.Contains(paid, "move_to") {
						t.Errorf("a shut shop must not be a destination:\n%s", got)
					}
					if !strings.Contains(got, "The General Store has one for sale") || !strings.Contains(got, shop.shut) {
						t.Errorf("want the shop named and %q:\n%s", shop.shut, got)
					}
				}
			})
		}
	}
}

// TestColdSelf_StormRoofLineFollowsTheSweep holds the indoor storm line against the
// real sweep in the same state: it says the cold creeps in exactly when the sweep
// raises it, and never that the room is easing it.
func TestColdSelf_StormRoofLineFollowsTheSweep(t *testing.T) {
	for _, tt := range []struct {
		name    string
		setting int
		night   int // the night multiplier
		phase   sim.Phase
		growing bool
	}{
		{"day", sim.DefaultColdStormIndoorsPerMinuteX100, 150, sim.PhaseDay, true},
		{"night", sim.DefaultColdStormIndoorsPerMinuteX100, 150, sim.PhaseNight, true},
		{"day, no rise indoors", 0, 150, sim.PhaseDay, false},
		{"night, no rise indoors", 0, 150, sim.PhaseNight, false},
		{"night, a rise that the multiplier rounds away", 1, 50, sim.PhaseNight, false},
	} {
		for _, scene := range []struct {
			sky   string
			build sceneBuilder
		}{{"rain", coldInUnheatedRoomStorm}, {"snow", inWinter(coldInUnheatedRoomStorm)}} {
			t.Run(tt.name+"/"+scene.sky, func(t *testing.T) {
				snap, id, _ := scene.build()
				snap.ColdStormIndoorsPerMinuteX100 = tt.setting
				snap.ColdNightMultiplierX100 = tt.night
				snap.Phase = tt.phase
				a := snap.Actors[id]
				moved := coldAfterSweep(t, snap, a)
				if moved < 0 || (moved > 0) != tt.growing {
					t.Fatalf("the sweep moved the cold by %d, want growing=%v", moved, tt.growing)
				}
				line := coldLinesOf(snap, a)
				if got := strings.Contains(line, "the cold still creeps into you"); got != tt.growing {
					t.Errorf("says growing = %v while the sweep moved the cold by %d:\n%s", got, moved, line)
				}
				if got := strings.Contains(line, "you grow no colder"); got == tt.growing {
					t.Errorf("says holding = %v while the sweep moved the cold by %d:\n%s", got, moved, line)
				}
				if strings.Contains(line, "easing") {
					t.Errorf("says the chill is easing while the sweep moved the cold by %d:\n%s", moved, line)
				}
				if !strings.Contains(line, "The roof here keeps the "+scene.sky+" off you") {
					t.Errorf("does not credit the roof with keeping the %s off:\n%s", scene.sky, line)
				}
			})
		}
	}
}
