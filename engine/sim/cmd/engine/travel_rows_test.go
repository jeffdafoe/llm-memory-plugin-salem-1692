package main

import (
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// travel_rows_test.go — LLM-1551: the rows of the walk table that need a second village: he does
// not get in, or he does not go home by himself. The others are in sim/travel_internal_test.go.

// told is what he reads of a journey that did not come about, or "".
func (j *journeyTest) told() string {
	for _, n := range j.salem.person(johnEllis).Notices {
		if n.Kind() == sim.NoticeKindJourneyOff {
			return n.Data.Line()
		}
	}
	return ""
}

func (j *journeyTest) isTold(want string) {
	j.t.Helper()
	if got := j.told(); got != want {
		j.t.Errorf("he is told %q, want %q", got, want)
	}
}

var travelRows = []struct {
	name string
	do   func(*journeyTest)
}{
	{"W13 Beverly has no room for him", func(j *journeyTest) {
		j.beverly.w.Settings.GuestsMaxPresent = 0
		j.goes()
		j.settle()
		j.is("home", "unknown")
		j.has(60, journeyAll)
		j.isTold("You set out for " + j.beverly.name + ", but they had no room for one more guest, and you came home again.")
	}},
	{"W14 the road shuts behind him, and he never came in", func(j *journeyTest) {
		j.goes()
		j.roads(false)
		j.pass(14*time.Minute, time.Minute)
		j.is("away", "unknown")
		j.isTold("")
		j.pass(2*time.Minute, time.Minute)
		j.is("home", "unknown")
		j.has(60, journeyAll)
		j.isTold("You set out for " + j.beverly.name + ", but the road could not be passed, and you came home again.")
		j.roads(true)
		j.pass(2*time.Minute, 5*time.Second)
		j.is("home", "unknown")
	}},
	{"W14 the same, and the engine restarts in between", func(j *journeyTest) {
		j.goes()
		j.salem.save()
		j.salem.dies()
		j.salem.crash()
		j.roads(false)
		j.pass(quarter+time.Minute, time.Minute) // it counts from its start
		j.is("home", "unknown")
		j.has(60, journeyAll)
		j.isTold("You set out for " + j.beverly.name + ", but the road could not be passed, and you came home again.")
	}},
	{"W17 he stays on, and Beverly calls him home", func(j *journeyTest) {
		j.comes()
		leaves := j.beverly.w.Actors[j.guest].Guest.Visit.LeavesOn
		j.waitUntil(leaves.Add(4*time.Hour - 2*time.Minute))
		j.is("away", "here")
		j.pass(8*time.Minute, time.Minute) // 5 of them for the walk, which nobody walks here
		j.is("home", "left, settled")
		j.has(60, journeyAll)
		j.isTold("")
	}},
	{"W17 a guest without the dates of his visit", func(j *journeyTest) {
		j.comes()
		a := j.beverly.w.Actors[j.guest]
		mark := *a.Guest
		// Nobody can have asked for so many nights: four days and four hours, less three minutes.
		mark.Visit.LeavesOn, mark.Visit.Since = time.Time{}, j.now.Add(3*time.Minute-100*time.Hour)
		a.Guest = &mark
		j.pass(2*time.Minute, time.Minute)
		j.is("away", "here")
		j.pass(8*time.Minute, time.Minute)
		j.is("home", "left, settled")
	}},
	{"W18 Beverly does not send him home, and Salem calls him", func(j *journeyTest) {
		j.comes()
		due := j.beverly.w.Actors[j.guest].Guest.Visit.LeavesOn.Add(12 * time.Hour)
		j.keepsHim()
		j.waitUntil(due.Add(-2 * time.Minute))
		j.is("away", "here")
		j.pass(4*time.Minute, time.Minute)
		if j.said["journey_recall"] == 0 {
			j.t.Error("he is not called home")
		}
		j.pass(8*time.Minute, time.Minute)
		j.is("home", "left, settled")
		j.has(60, journeyAll)
	}},
	{"W18 and Beverly does not listen", func(j *journeyTest) {
		j.lose["journey_recall"] = true
		j.beverly.w.Settings.DawnTime = "04:00" // it is Salem's dawn that counts
		j.comes()
		j.keepsHim()
		here := j.now.In(j.salem.w.Settings.Location)
		due := time.Date(here.Year(), here.Month(), here.Day()+1, 7+12, 0, 0, 0, here.Location())
		j.waitUntil(due.Add(-time.Minute))
		if j.said["journey_recall"] != 0 {
			j.t.Error("he is called home too early")
		}
		j.pass(2*time.Minute, time.Minute)
		if j.said["journey_recall"] == 0 {
			j.t.Error("he is not called home")
		}
		leases := j.said["journey_leased"]
		j.pass(12*time.Minute, time.Minute)
		if j.atHome() != "away" || j.said["journey_leased"] != leases {
			j.t.Errorf("he is %q while the last lease may be good, and there were %d new ones", j.atHome(), j.said["journey_leased"]-leases)
		}
		j.pass(4*time.Minute, time.Minute)
		j.is("home", "left, settled") // Beverly asks if he may still be there
		j.has(60, journeyAll)
	}},
	{"W19 the road is shut on his last morning", func(j *journeyTest) {
		j.comes()
		leaves := j.beverly.w.Actors[j.guest].Guest.Visit.LeavesOn
		j.waitUntil(leaves.Add(-time.Hour))
		j.roads(false)
		j.pass(11*time.Hour+30*time.Minute, 30*time.Minute)
		j.is("away", "held")
		j.pass(2*time.Hour, 30*time.Minute)
		j.is("home", "held")
		j.has(60, journeyAll)
		j.roads(true)
		j.pass(2*time.Minute, 5*time.Second)
		j.is("home", "left, settled")
		j.has(60, journeyAll)
	}},
	{"an operator sends the keeper of the Tavern", func(j *journeyTest) {
		// He would not go by his own choice, and nobody may. The operator's word counts.
		j.salem.w.Settings.TravelMaxAway, j.salem.w.Settings.TravelEveryDays = 0, 1
		if _, err := sim.ChooseTravel(j.who, j.beverly.name, 1, "", false, j.now).Fn(j.salem.w); err == nil || !strings.Contains(err.Error(), "you cannot set out") {
			j.t.Errorf("he chose it himself: %v", err)
		}
		j.comes()
	}},
}

// keepsHim has Beverly forget when he goes home, as a village that does not keep to it.
func (j *journeyTest) keepsHim() {
	a := j.beverly.w.Actors[j.guest]
	mark := *a.Guest
	mark.Visit.LeavesOn = j.now.Add(30 * 24 * time.Hour)
	a.Guest = &mark
}

// waitUntil lets time go by in steps that are shorter than a lease.
func (j *journeyTest) waitUntil(at time.Time) {
	j.t.Helper()
	for left := at.Sub(j.now); left > 0; left = at.Sub(j.now) {
		step := min(left, 5*time.Minute)
		j.pass(step, step)
	}
}
