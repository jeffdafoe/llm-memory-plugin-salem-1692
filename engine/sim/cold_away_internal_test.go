package sim

import (
	"testing"
	"time"
)

// cold_away_internal_test.go — LLM-1364. A player who is away does not
// get colder; everything else about the cold sweep is the same for them.

// coldPlayer turns the test world's villager into a player character.
func coldPlayer(a *Actor) {
	a.Kind = KindPC
	a.LLMAgent = ""
	a.LoginUsername = "player1"
}

// seenAgo sets when the server last saw the player's client.
func seenAgo(a *Actor, ago time.Duration) {
	seen := time.Now().UTC().Add(-ago)
	a.LastPCSeenAt = &seen
}

// TestAdjustCold_AwayPlayer walks who is there against which way the cold is
// moving. Ten minutes each, from cold 10 with a stored fraction of 0.40.
func TestAdjustCold_AwayPlayer(t *testing.T) {
	type expect struct{ cold, carry int }
	held := expect{10, 40}

	weathers := []struct {
		name      string
		set       func(w *World, a *Actor, hearth *VillageObject)
		unchecked expect // where the plain rate takes the actor
		rising    bool
	}{
		{"frost night outdoors", func(w *World, a *Actor, _ *VillageObject) {}, expect{12, 40}, true},
		{"storm outdoors by day", func(w *World, a *Actor, _ *VillageObject) {
			w.Environment.Weather = WeatherStorm
			w.Phase = PhaseDay
		}, expect{20, 40}, true},
		{"storm under a roof with no fire", func(w *World, a *Actor, _ *VillageObject) {
			w.Environment.Weather = WeatherStorm
			w.Phase = PhaseDay
			a.InsideStructureID = "tavern"
		}, expect{12, 90}, true},
		// 40 − 500 = −460: four units off, −60 left over.
		{"clear day outdoors", func(w *World, a *Actor, _ *VillageObject) {
			w.Phase = PhaseDay
		}, expect{6, -60}, false},
		{"storm by a lit fire", func(w *World, a *Actor, hearth *VillageObject) {
			w.Environment.Weather = WeatherStorm
			a.InsideStructureID = "tavern"
			hearth.HearthLitUntil = time.Now().UTC().Add(2 * time.Hour)
		}, expect{0, 0}, false},
	}

	who := []struct {
		name string
		set  func(a *Actor)
		away bool
	}{
		{"villager", func(a *Actor) {}, false},
		{"player with a live client", func(a *Actor) { coldPlayer(a); seenAgo(a, 0) }, false},
		{"player inside the presence window", func(a *Actor) { coldPlayer(a); seenAgo(a, DefaultPCPresenceStaleAfter-10*time.Second) }, false},
		{"player just gone stale", func(a *Actor) { coldPlayer(a); seenAgo(a, DefaultPCPresenceStaleAfter+time.Second) }, true},
		{"player long away", func(a *Actor) { coldPlayer(a); seenAgo(a, 8*time.Hour) }, true},
		{"player with no stamp, as after a restart", coldPlayer, true},
	}

	for _, weather := range weathers {
		for _, actor := range who {
			t.Run(weather.name+"/"+actor.name, func(t *testing.T) {
				w, a, hearth := frostTestWorld()
				weather.set(w, a, hearth)
				actor.set(a)
				a.Needs[ColdNeedKey] = 10
				a.ColdCarryX100 = 40

				adjustColdMinutes(t, w, 10)

				want := weather.unchecked
				if actor.away && weather.rising {
					want = held
				}
				if a.Needs[ColdNeedKey] != want.cold || a.ColdCarryX100 != want.carry {
					t.Errorf("cold=%d carry=%d, want %d/%d", a.Needs[ColdNeedKey], a.ColdCarryX100, want.cold, want.carry)
				}
			})
		}
	}
}

// TestAdjustCold_PlayerComesBack: a night away adds nothing, and the stored
// fraction does not turn into a jump. The cold goes on from where the player left.
func TestAdjustCold_PlayerComesBack(t *testing.T) {
	w, a, _ := frostTestWorld()
	coldPlayer(a)
	check := func(step string, cold, carry int) {
		t.Helper()
		if a.Needs[ColdNeedKey] != cold || a.ColdCarryX100 != carry {
			t.Fatalf("%s: cold=%d carry=%d, want %d/%d", step, a.Needs[ColdNeedKey], a.ColdCarryX100, cold, carry)
		}
	}

	seenAgo(a, 0)
	adjustColdMinutes(t, w, 8) // 8 × 20 = 160
	check("8 minutes in the frost", 1, 60)

	seenAgo(a, time.Hour)
	adjustColdMinutes(t, w, 600)
	check("a night away", 1, 60)

	seenAgo(a, 0)
	adjustColdMinutes(t, w, 1)
	check("back for 1 minute", 1, 80)
	adjustColdMinutes(t, w, 1)
	check("back for 2 minutes", 2, 0)

	// Away over dawn: the cold fades by itself, and the next night adds nothing.
	seenAgo(a, time.Hour)
	w.Phase = PhaseDay
	adjustColdMinutes(t, w, 10)
	check("a day away", 0, 0)
	w.Phase = PhaseNight
	adjustColdMinutes(t, w, 600)
	check("a second night away", 0, 0)
}
