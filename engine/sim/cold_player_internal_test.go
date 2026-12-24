package sim

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

// cold_player_internal_test.go — LLM-1503. A player who is cold grows weary, and
// is told: through the real sweep, minute by minute.

// coldPlayerWorld is a frost night with a player outdoors at their client.
func coldPlayerWorld() (*World, *Actor, *VillageObject, *pcEventRecorder) {
	w, a, hearth := frostTestWorld()
	coldPlayer(a)
	seenAgo(a, 0)
	w.Settings.ColdWearyChilledPerMinuteX100 = DefaultColdWearyChilledPerMinuteX100
	w.Settings.ColdWearyRedPerMinuteX100 = DefaultColdWearyRedPerMinuteX100
	rec := &pcEventRecorder{}
	w.Subscribe(SubscriberFunc(rec.handle))
	return w, a, hearth, rec
}

// toldLines is the text of each popup sent so far.
func toldLines(t *testing.T, rec *pcEventRecorder) []string {
	t.Helper()
	lines := []string{}
	for _, event := range rec.events {
		trigger, ok := event.(*ClientTrigger)
		if !ok {
			continue
		}
		var detail struct{ Text string }
		if err := json.Unmarshal(trigger.Detail, &detail); err != nil {
			t.Fatalf("detail %s: %v", trigger.Detail, err)
		}
		if trigger.Kind != "notice" || trigger.Login != "player1" {
			t.Errorf("sent as kind %q to %q, want notice to player1", trigger.Kind, trigger.Login)
		}
		lines = append(lines, detail.Text)
	}
	return lines
}

func wantTold(t *testing.T, rec *pcEventRecorder, want ...string) {
	t.Helper()
	got := toldLines(t, rec)
	if len(got) != len(want) {
		t.Fatalf("told %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

const (
	toldChilledOut = "You are getting cold. Any roof will help, and a lit fire is better."
	toldChilledIn  = "The cold is creeping in. You need a lit fire."
	toldRedOut     = "You are chilled to the bone, and it is wearing you out. Get under a roof, or better, by a lit fire."
	toldRedIn      = "You are chilled to the bone, and it is wearing you out. You need a lit fire."
)

// TestColdPlayer_WearinessPace pins the costs Jeff approved (2026-12-24): what a
// player pays for a time out in the cold, from first chill until warm again.
func TestColdPlayer_WearinessPace(t *testing.T) {
	storm := func(w *World, _ *Actor) { w.Environment.Weather = WeatherStorm }
	day := func(w *World, _ *Actor) { w.Phase, w.Environment.Weather = PhaseDay, WeatherClear }
	roof := func(_ *World, a *Actor) { a.InsideStructureID = "smithy" }
	fire := func(w *World, a *Actor) {
		a.InsideStructureID = "tavern"
		w.VillageObjects["tavern"].HearthLitUntil = time.Now().UTC().Add(6 * time.Hour)
	}
	stay := func(*World, *Actor) {}
	cases := []struct {
		name     string
		start    func(*World, *Actor)
		minutes  int
		then     func(*World, *Actor)
		min, max int
	}{
		{"a 15 minute storm by day", func(w *World, a *Actor) { day(w, a); storm(w, a) }, 15, day, 0, 1},
		{"45 minutes on a frost night", stay, 45, roof, 0, 0},
		{"90 minutes, then a roof", stay, 90, roof, 3, 4},
		{"90 minutes, then a fire", stay, 90, fire, 2, 3},
		{"two hours, then a roof", stay, 120, roof, 7, 8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, a, _, _ := coldPlayerWorld()
			tc.start(w, a)
			adjustColdMinutes(t, w, tc.minutes)
			tc.then(w, a)
			adjustColdMinutes(t, w, 60)
			if a.Needs[ColdNeedKey] >= needSilentFloor {
				t.Fatalf("still cold (%d) after an hour of relief", a.Needs[ColdNeedKey])
			}
			if got := a.Needs["tiredness"]; got < tc.min || got > tc.max {
				t.Errorf("weariness %d, want %d to %d", got, tc.min, tc.max)
			}
		})
	}
}

// TestColdPlayer_WearinessRates counts one hour at each tier, held there.
func TestColdPlayer_WearinessRates(t *testing.T) {
	cases := []struct {
		name string
		cold int
		set  func(w *World, a *Actor)
		want int
	}{
		{"not yet chilled", 9, func(*World, *Actor) {}, 0},
		{"chilled", 10, func(*World, *Actor) {}, 3},
		{"just under very cold", 15, func(*World, *Actor) {}, 3},
		{"very cold", 16, func(*World, *Actor) {}, 6},
		{"perished", NeedMax, func(*World, *Actor) {}, 6},
		{"a villager", 20, func(_ *World, a *Actor) { a.Kind, a.LLMAgent, a.LoginUsername = KindNPCStateful, "lewis", "" }, 0},
		{"asleep", 20, func(_ *World, a *Actor) { until := time.Now().Add(8 * time.Hour); a.SleepingUntil = &until }, 0},
		{"away", 20, func(_ *World, a *Actor) { seenAgo(a, time.Hour) }, 0},
		{"turned off", 20, func(w *World, _ *Actor) { w.Settings.ColdWearyRedPerMinuteX100 = 0 }, 0},
		{"a bad negative setting", 20, func(w *World, _ *Actor) { w.Settings.ColdWearyRedPerMinuteX100 = -10 }, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, a, _, _ := coldPlayerWorld()
			w.Settings.ColdFrostPerMinuteX100 = 0
			w.Settings.ColdClearRecoveryPerMinuteX100 = 0 // the cold stays where it is
			a.Needs[ColdNeedKey] = tc.cold
			tc.set(w, a)
			adjustColdMinutes(t, w, 60)
			if got := a.Needs["tiredness"]; got != tc.want {
				t.Errorf("weariness after an hour = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestColdPlayer_WearinessStopsAtTheTop: the need is clamped like every other.
func TestColdPlayer_WearinessStopsAtTheTop(t *testing.T) {
	w, a, _, _ := coldPlayerWorld()
	a.Needs[ColdNeedKey], a.Needs["tiredness"] = NeedMax, NeedMax-1
	adjustColdMinutes(t, w, 120)
	if got := a.Needs["tiredness"]; got != NeedMax {
		t.Errorf("weariness = %d, want %d", got, NeedMax)
	}
}

// TestColdPlayer_ToldOnceATier follows a player through a frost night: told as
// they become chilled and very cold, not again while it goes on or as it hovers at
// the line, and told anew once they have been warm.
func TestColdPlayer_ToldOnceATier(t *testing.T) {
	w, a, _, rec := coldPlayerWorld()
	adjustColdMinutes(t, w, 49)
	wantTold(t, rec)
	adjustColdMinutes(t, w, 1)
	wantTold(t, rec, toldChilledOut)
	adjustColdMinutes(t, w, 29)
	wantTold(t, rec, toldChilledOut)
	adjustColdMinutes(t, w, 1)
	wantTold(t, rec, toldChilledOut, toldRedOut)
	adjustColdMinutes(t, w, 60) // to the top: no third line
	wantTold(t, rec, toldChilledOut, toldRedOut)

	// Under a roof to just under the line, and out again.
	a.InsideStructureID = "smithy"
	for a.Needs[ColdNeedKey] > needSilentFloor-1 {
		adjustColdMinutes(t, w, 1)
	}
	a.InsideStructureID = ""
	adjustColdMinutes(t, w, 10)
	if a.Needs[ColdNeedKey] < needSilentFloor {
		t.Fatalf("cold %d: not back over the line", a.Needs[ColdNeedKey])
	}
	wantTold(t, rec, toldChilledOut, toldRedOut)

	// Properly warm, and out again.
	a.InsideStructureID = "smithy"
	adjustColdMinutes(t, w, 60)
	a.InsideStructureID = ""
	adjustColdMinutes(t, w, 60)
	wantTold(t, rec, toldChilledOut, toldRedOut, toldChilledOut)
}

// TestColdPlayer_LineFitsThePlace: under a roof only a fire is better advice, and
// nobody is told who is already warming up, asleep, away, or a villager.
func TestColdPlayer_LineFitsThePlace(t *testing.T) {
	storm := func(w *World) { w.Environment.Weather = WeatherStorm }
	cases := []struct {
		name string
		cold int
		set  func(w *World, a *Actor, hearth *VillageObject)
		want []string
	}{
		{"indoors in a storm", 9, func(w *World, a *Actor, _ *VillageObject) { storm(w); a.InsideStructureID = "smithy" }, []string{toldChilledIn}},
		{"indoors in a storm, very cold", 15, func(w *World, a *Actor, _ *VillageObject) {
			storm(w)
			a.InsideStructureID = "smithy"
			a.ColdToldTier = NeedMild
		}, []string{toldRedIn}},
		{"back in the game already very cold", 18, func(*World, *Actor, *VillageObject) {}, []string{toldRedOut}},
		{"very cold by a fire", 24, func(w *World, a *Actor, hearth *VillageObject) {
			storm(w)
			a.InsideStructureID = "tavern"
			hearth.HearthLitUntil = time.Now().UTC().Add(time.Hour)
		}, nil},
		{"very cold under a roof on a frost night", 24, func(_ *World, a *Actor, _ *VillageObject) { a.InsideStructureID = "smithy" }, nil},
		{"asleep", 9, func(w *World, a *Actor, _ *VillageObject) {
			storm(w)
			a.InsideStructureID = "smithy"
			until := time.Now().Add(8 * time.Hour)
			a.SleepingUntil = &until
		}, nil},
		{"away", 9, func(_ *World, a *Actor, _ *VillageObject) { seenAgo(a, time.Hour) }, nil},
		{"a villager", 9, func(_ *World, a *Actor, _ *VillageObject) {
			a.Kind, a.LLMAgent, a.LoginUsername = KindNPCStateful, "lewis", ""
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, a, hearth, rec := coldPlayerWorld()
			a.Needs[ColdNeedKey] = tc.cold
			tc.set(w, a, hearth)
			adjustColdMinutes(t, w, 5)
			wantTold(t, rec, tc.want...)
		})
	}
}

// TestColdPlayer_ToldAnewAfterWarmingUnseen: a player who warms up asleep, or
// while away, is told again when they next get cold.
func TestColdPlayer_ToldAnewAfterWarmingUnseen(t *testing.T) {
	asleep := func(a *Actor) { until := time.Now().Add(8 * time.Hour); a.SleepingUntil = &until }
	cases := []struct {
		name      string
		goes      func(a *Actor)
		comesBack func(a *Actor)
	}{
		{"asleep", asleep, func(a *Actor) { a.SleepingUntil = nil }},
		{"away", func(a *Actor) { seenAgo(a, time.Hour) }, func(a *Actor) { seenAgo(a, 0) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, a, _, rec := coldPlayerWorld()
			adjustColdMinutes(t, w, 50)
			wantTold(t, rec, toldChilledOut)
			a.InsideStructureID = "smithy"
			tc.goes(a)
			adjustColdMinutes(t, w, 60)
			if a.Needs[ColdNeedKey] != 0 {
				t.Fatalf("cold %d, want 0 after an hour under a roof", a.Needs[ColdNeedKey])
			}
			// Back on the very sweep that takes them over the line, so that nothing
			// they did while there can have let the popup go again.
			a.Needs[ColdNeedKey], a.ColdCarryX100 = needSilentFloor-1, 80
			a.InsideStructureID = ""
			tc.comesBack(a)
			adjustColdMinutes(t, w, 1)
			wantTold(t, rec, toldChilledOut, toldChilledOut)
		})
	}
}

// TestColdPlayer_AbsurdSettingDoesNotOverflow: any number passes the settings
// route, and the most it can do is fill the need.
func TestColdPlayer_AbsurdSettingDoesNotOverflow(t *testing.T) {
	w, a, _, _ := coldPlayerWorld()
	w.Settings.ColdWearyRedPerMinuteX100 = math.MaxInt
	a.Needs[ColdNeedKey] = 20
	a.ColdWearyCarryX100 = 99
	adjustColdMinutes(t, w, 3)
	if got := a.Needs["tiredness"]; got != NeedMax {
		t.Errorf("weariness = %d, want %d", got, NeedMax)
	}
	if a.ColdWearyCarryX100 < 0 || a.ColdWearyCarryX100 >= 100 {
		t.Errorf("remainder = %d, want 0 to 99", a.ColdWearyCarryX100)
	}
}
