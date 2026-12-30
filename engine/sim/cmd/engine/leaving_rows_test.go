package main

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// leaving_rows_test.go — LLM-1638, part 3: a village leaves its coordinator while somebody is between
// two villages, and the fog. The rows have the names of the walk table on the ticket. As in
// journeys_test.go, two worlds with two databases, and check looks after everything that happens that
// nobody is in two villages.

// leavingRows is what the link does with a village that leaves (villagelink/leave.go).
type leavingRows struct {
	since time.Time // zero: it does not leave
	still bool      // the next steps do not come
	done  bool      // the last one said that nobody is between two villages any more
}

func (l *leavingRows) load(v *roadside) {
	if !l.since.IsZero() { // as newVillageLink, before the world runs
		v.must(sim.SetCoordinator("", true, v.j.now))
	}
}

func (l *leavingRows) step(v *roadside) {
	if !l.since.IsZero() && !l.still {
		l.done = v.must(sim.CallEverybodyHome(l.since, v.j.now)).(bool)
	}
}

// leavesItsCoordinator is the order of the owner.
func (v *roadside) leavesItsCoordinator() {
	v.leaving = leavingRows{since: v.j.now.UTC().Truncate(time.Millisecond)}
	v.must(sim.SetCoordinator("", true, v.j.now))
}

func (v *roadside) isDone(want bool) {
	v.j.t.Helper()
	if v.leaving.done != want {
		v.j.t.Fatalf("%s has everybody at home: %v, want %v. At home he is %q, and in Beverly %q", v.name, v.leaving.done, want, v.j.atHome(), v.j.atHost())
	}
}

// reads returns the notices that John Ellis finds at home.
func (j *journeyTest) reads(want string) {
	j.t.Helper()
	var all []string
	for _, n := range j.salem.person(johnEllis).Notices {
		all = append(all, n.Data.Line())
	}
	if !slices.ContainsFunc(all, func(line string) bool { return strings.Contains(line, want) }) || want == "" && len(all) > 0 {
		j.t.Errorf("he reads %q, want %q", all, want)
	}
}

const (
	inAFog   = "In Beverly a strange fog came in around you"
	onTheWay = "You had set out for Beverly when a strange fog came down on the road"
)

var rowsOfLeaving = []struct {
	name string
	do   func(*journeyTest)
}{
	{"L1 nobody travels", func(j *journeyTest) {
		j.salem.leavesItsCoordinator()
		j.salem.tick()
		j.salem.isDone(true)
	}},
	{"L2 ours is away, and the host answers", func(j *journeyTest) {
		j.comes()
		j.buys()
		j.beverly.save()
		j.settle()
		j.salem.leavesItsCoordinator()
		j.settle()
		j.pass(4*time.Minute+30*time.Second, 10*time.Second)
		j.is("away", "here") // in the fog, and he does what he likes
		j.salem.isDone(false)
		if fog, ok := j.beverly.published().GuestFogs[j.guest]; !ok || fog.Closes.Sub(fog.Began) != 5*time.Minute {
			j.t.Errorf("the fog: %+v", fog)
		}
		j.pass(time.Minute, 10*time.Second)
		j.is("home", "left, settled")
		j.has(50, journeyBought)
		j.salem.isDone(true)
		j.reads(inAFog)
	}},
	{"L3 ours is away, and the host is silent", func(j *journeyTest) {
		j.comes()
		j.beverly.dies()
		j.salem.leavesItsCoordinator()
		j.pass(14*time.Minute+30*time.Second, 30*time.Second)
		j.salem.isDone(false)
		if j.atHome() != "away" {
			j.t.Fatal("he is home before his last lease is over for certain")
		}
		j.pass(time.Minute, 30*time.Second)
		j.salem.isDone(true)
		if j.atHome() != "home" {
			j.t.Fatal("he is not home")
		}
		j.has(60, journeyAll)
		j.reads(inAFog)
	}},
	{"L3b ours was never let in", func(j *journeyTest) {
		j.lose["journey_guest"] = true
		j.goes()
		j.settle()
		j.salem.leavesItsCoordinator()
		j.settle()
		j.is("home", "unknown")
		j.has(60, journeyAll)
		j.salem.isDone(true)
		j.reads(onTheWay)
	}},
	{"L4 a guest is here, and his home is silent", func(j *journeyTest) {
		j.comes()
		j.buys()
		j.beverly.save()
		j.salem.dies()
		j.beverly.leavesItsCoordinator()
		j.pass(9*time.Minute, 30*time.Second)
		if j.atHost() != "here" {
			j.t.Fatalf("on a lease he is %s", j.atHost())
		}
		j.pass(2*time.Minute, 30*time.Second)
		if j.atHost() != "left" {
			j.t.Fatalf("after his lease he is %s", j.atHost())
		}
		j.beverly.isDone(false) // his home may still come and hear what he has
		j.pass(9*time.Minute, 30*time.Second)
		j.beverly.isDone(true)
		// The road is gone for good. His home has him back by its clocks, with what it was told.
		j.salem.crash()
		j.roads(false)
		j.callsHome()
		j.pass(16*time.Minute, 30*time.Second)
		if j.atHome() != "home" {
			j.t.Fatalf("he is %s", j.atHome())
		}
	}},
	{"L4 and his home comes back in time", func(j *journeyTest) {
		j.comes()
		j.buys()
		j.beverly.save()
		j.salem.dies()
		j.beverly.leavesItsCoordinator()
		j.pass(12*time.Minute, 30*time.Second)
		j.beverly.isDone(false)
		j.salem.crash()
		j.settle()
		j.is("home", "left, settled")
		j.has(50, journeyBought)
		j.beverly.isDone(true)
	}},
	{"L4b he waits for his lease when it begins", func(j *journeyTest) {
		j.lose["journey_leased"] = true
		j.goes()
		j.settle()
		j.beverly.leavesItsCoordinator()
		j.lose["journey_leased"] = false
		j.pass(20*time.Second, 5*time.Second)
		j.is("home", "unknown")
		j.has(60, journeyAll)
		j.beverly.isDone(true)
		j.reads("they were taking in nobody from the road any more")
	}},
	{"L4b a player waits for his look when it begins", func(j *journeyTest) {
		j.asPlayer()
		j.noLooks = true
		j.salem.must(sim.StartPlayerJourney(wendy, j.beverly.id, j.now))
		j.settle()
		j.is("away", "unknown")
		j.beverly.leavesItsCoordinator()
		j.noLooks = false
		j.pass(20*time.Second, 5*time.Second)
		j.is("home", "unknown")
		if end := j.ended(sim.EndRefused); end.Reason != sim.RefusedLeaving {
			j.t.Errorf("%+v", end)
		}
	}},
	{"L2 a player is a guest, and the host leaves", func(j *journeyTest) {
		j.asPlayer()
		j.arrives()
		j.beverly.leavesItsCoordinator()
		j.pass(6*time.Minute, 10*time.Second)
		j.is("home", "left, settled")
		if end := j.ended(sim.EndBack); !end.Fog {
			j.t.Errorf("%+v", end)
		}
	}},
	{"L4c he is held, and a late yes comes", func(j *journeyTest) {
		j.comes()
		j.beverly.leavesItsCoordinator()
		j.beverly.leaving.still = true
		j.beverly.crash()
		j.settle()
		j.pass(time.Minute, 5*time.Second)
		if j.said["a yes"] < 2 {
			j.t.Error("his home says no yes, so this shows nothing")
		}
		j.is("away", "held")
		j.beverly.leaving.still = false
		j.settle()
		j.is("home", "left, settled")
		j.has(60, journeyAll)
		j.beverly.isDone(true)
	}},
	{"L4d his home does not let him go", func(j *journeyTest) {
		j.comes()
		j.lose["journey_back"] = true // it does as if it had not heard it
		j.beverly.leavesItsCoordinator()
		j.pass(6*time.Minute, 10*time.Second)
		if j.atHost() != "left" {
			j.t.Fatalf("he is %s, with a lease for ever", j.atHost())
		}
		j.beverly.isDone(false)
		j.pass(15*time.Minute, 30*time.Second)
		j.beverly.isDone(true)
	}},
	{"L4e the clock on the wall goes back", func(j *journeyTest) {
		j.comes()
		j.lose["journey_back"] = true
		j.beverly.leavesItsCoordinator()
		j.beverly.leaving.since = j.now.Add(1000 * time.Hour).UTC()
		j.pass(21*time.Minute, 30*time.Second)
		j.beverly.isDone(true)
	}},
	{"L5 the home starts again in minute 14", func(j *journeyTest) {
		j.comes()
		j.beverly.dies()
		j.salem.leavesItsCoordinator()
		j.pass(14*time.Minute, 30*time.Second)
		j.salem.crash()
		j.roads(false)
		j.pass(14*time.Minute, 30*time.Second) // 28 minutes after the beginning
		j.salem.isDone(false)
		if j.atHome() != "away" {
			j.t.Fatal("it has forgotten that it does not know when the last lease was")
		}
		j.pass(90*time.Second, 30*time.Second)
		j.salem.isDone(true)
		j.has(60, journeyAll)
	}},
	{"L5 the home starts again, and the host answers", func(j *journeyTest) {
		j.comes()
		j.salem.leavesItsCoordinator()
		j.settle()
		j.pass(2*time.Minute, 10*time.Second)
		j.salem.crash()
		j.settle()
		j.pass(4*time.Minute, 10*time.Second) // the first call counts, and the fog goes on
		j.is("home", "left, settled")
		j.salem.isDone(true)
		j.has(60, journeyAll)
	}},
	{"L5 the host starts again in the fog", func(j *journeyTest) {
		j.comes()
		j.beverly.leavesItsCoordinator()
		j.settle()
		j.pass(2*time.Minute, 10*time.Second)
		j.beverly.crash()
		j.settle()
		j.is("home", "left, settled")
		j.beverly.isDone(true)
		j.has(60, journeyAll)
		j.reads(inAFog)
	}},
	{"L6 it dies when all are home", func(j *journeyTest) {
		j.comes()
		j.salem.leavesItsCoordinator()
		j.pass(6*time.Minute, 10*time.Second)
		j.salem.isDone(true)
		j.salem.crash()
		j.salem.tick()
		j.salem.isDone(true)
		j.is("home", "left, settled")
	}},
	{"L9 nobody sets out from a village that leaves", func(j *journeyTest) {
		j.salem.leavesItsCoordinator()
		if _, err := sim.StartJourney(j.who, j.beverly.id, 1, 0, nil, j.now).Fn(j.salem.w); !errors.Is(err, sim.ErrRoadImpassable) {
			j.t.Errorf("a journey begins: %v", err)
		}
		j.salem.must(sim.SetCoordinator("", false, j.now))
		j.salem.leaving = leavingRows{}
		j.comes()
	}},
	{"both ends leave at once", func(j *journeyTest) {
		j.comes()
		j.salem.leavesItsCoordinator()
		j.beverly.leavesItsCoordinator()
		j.pass(6*time.Minute, 10*time.Second)
		j.is("home", "left, settled")
		j.salem.isDone(true)
		j.beverly.isDone(true)
		j.has(60, journeyAll)
	}},
	{"an old guest who was never heard of again is not waited for", func(j *journeyTest) {
		j.comes()
		j.lose["journey_back"] = true
		j.leaves()
		j.settle()
		j.pass(30*time.Minute, time.Minute)
		j.roads(false)
		j.beverly.leavesItsCoordinator()
		j.beverly.tick()
		j.beverly.isDone(true)
	}},
	{"F1 he is called while he sleeps", func(j *journeyTest) {
		j.comes()
		j.goesToBed(24 * time.Hour)
		j.callsHome()
		j.pass(6*time.Minute, 10*time.Second)
		j.is("home", "left, settled")
		j.reads(inAFog)
	}},
	{"F2 he is called twice", func(j *journeyTest) {
		j.comes()
		j.callsHome()
		j.settle()
		first := j.beverly.published().GuestFogs[j.guest]
		j.pass(3*time.Minute, 10*time.Second)
		j.beverly.must(sim.SendGuestHome(j.guest, j.now))
		if again := j.beverly.published().GuestFogs[j.guest]; first.Began.IsZero() || again != first {
			j.t.Errorf("the fog begins anew: %+v and %+v", first, again)
		}
		j.pass(2*time.Minute+20*time.Second, 10*time.Second)
		j.is("home", "left, settled")
	}},
	{"F3 the road shuts in the fog", func(j *journeyTest) {
		j.comes()
		j.callsHome()
		j.settle()
		j.pass(time.Minute, 10*time.Second)
		j.roads(false)
		j.pass(6*time.Minute, 10*time.Second)
		j.is("away", "here") // it does not lift yet
		j.pass(9*time.Minute, 10*time.Second)
		j.is("home", "held")
		j.reads(inAFog)
	}},
	{"he goes by the sign, and reads nothing of a fog", func(j *journeyTest) {
		j.comes()
		j.leaves()
		j.settle()
		j.is("home", "left, settled")
		if n := len(j.salem.person(johnEllis).Notices); n != 0 {
			j.t.Errorf("%d notices", n)
		}
	}},
	{"he stays on, and the host calls him", func(j *journeyTest) {
		j.comes()
		for range 24 * 60 {
			if j.atHome() == "home" {
				break
			}
			j.pass(2*time.Minute, time.Minute)
		}
		j.is("home", "left, settled")
		j.reads(inAFog)
	}},
}
