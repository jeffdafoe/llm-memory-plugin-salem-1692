package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// visit_days_rows_test.go — LLM-1550: one test for each row of the walk table on that ticket,
// about the days of a visit that the host sends home. The two villages, the road and the clock
// are those of journeys_test.go, and take and tell are the real ones of village_days.go. The
// log of the host and llm-memory-api are the test's.

// visitDays is what one village has for the days.
type visitDays struct {
	log  map[sim.ActorID][]sim.SimDayEvent // of the host
	mu   sync.Mutex                        // for the test with two engines
	got  []string                          // what llm-memory-api of the home has been given
	down bool                              // it does not answer
}

func (d *visitDays) DayEvents(_ context.Context, id sim.ActorID, from, until time.Time) ([]sim.SimDayEvent, error) {
	var out []sim.SimDayEvent
	for _, e := range d.log[id] {
		if !e.At.Before(from) && e.At.Before(until) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (d *visitDays) PostVisitDay(_ context.Context, agent, prefix, name, day, village string, events []sim.SimDayEvent) error {
	if d.down {
		return errors.New("memory-api does not answer")
	}
	var lines []string
	for _, e := range events {
		lines = append(lines, fmt.Sprintf("%s %s %v", e.Speaker, e.Kind, e.Payload["text"]))
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.got = append(d.got, fmt.Sprintf("%s|%s|%s|%s|%s: %s", agent, prefix, name, village, day, strings.Join(lines, "; ")))
	return nil
}

func (d *visitDays) keeper(v *roadside) *dayKeeper {
	return &dayKeeper{
		idle:    func() bool { return false },
		written: func(context.Context) error { return nil },
		do:      func(_ context.Context, cmd func(time.Time) sim.Command) (any, error) { return cmd(v.j.now).Fn(v.w) },
		send: func(to, kind string, body any) error {
			raw, err := json.Marshal(body)
			if err != nil {
				return err
			}
			v.j.said[kind]++
			if !v.j.open || v.j.lose[kind] {
				return nil
			}
			l := letter{v, v.other, kind, raw, v.j.session}
			v.j.letters = append(v.j.letters, l)
			if v.j.twice {
				v.j.letters = append(v.j.letters, l)
			}
			return nil
		},
		log: d, push: d, rest: map[string]time.Time{}, line: make(chan wire.Message, 1), waits: map[string]bool{},
	}
}

// withDays makes John Ellis a villager who shares his agent, and gives both villages a log. It
// is nine in the morning.
func (j *journeyTest) withDays() {
	at := time.Date(j.now.Year(), j.now.Month(), j.now.Day(), 14, 0, 0, 0, time.UTC)
	j.now = at.AddDate(0, 0, 1)
	for _, v := range []*roadside{j.salem, j.beverly} {
		v.days = &visitDays{log: map[sim.ActorID][]sim.SimDayEvent{}}
	}
	john := j.salem.person(johnEllis)
	john.Kind, john.LLMAgent = sim.KindNPCShared, "salem-vendor"
	j.salem.save()
	j.settle()
}

// talks lets him deal with Beverly's Hannah: it is in the log, and between the two of them.
func (j *journeyTest) talks(words string) {
	j.t.Helper()
	j.now = j.now.Add(time.Minute) // he has come, and does not leave in the same moment
	defer func() { j.now = j.now.Add(time.Minute) }()
	hannah := j.beverly.person("Hannah Boggs")
	say := func(speaker string, kind sim.ActionType, payload map[string]any) {
		j.beverly.days.log[j.guest] = append(j.beverly.days.log[j.guest], sim.SimDayEvent{At: j.now.UTC(), Kind: kind, Speaker: speaker, Payload: payload})
	}
	say("John Ellis of Salem", sim.ActionTypeSpoke, map[string]any{"text": words})
	say("Hannah Boggs", sim.ActionTypeSpoke, map[string]any{"text": "Ask John Ellis at the Tavern."})
	say("Hannah Boggs", sim.ActionTypeSpoke, map[string]any{"text": "Farewell, John Ellis of Salem."})
	say("John Ellis of Salem", sim.ActionTypeSettled, map[string]any{"text": "Hannah Boggs bought 1 ale from you."})
	j.beverly.must(sim.RecordInteraction(j.guest, hannah.ID, sim.InteractionSpoke, words, j.now.UTC()))
	j.beverly.must(sim.RecordInteraction(j.guest, hannah.ID, sim.InteractionPaid, "I paid Hannah Boggs 5 coins.", j.now.UTC()))
	j.beverly.w.Actors[j.guest].Acquaintances = map[string]sim.Acquaintance{"Hannah Boggs": {FirstInteractedAt: j.now.UTC()}}
}

const hannahElsewhere = "Hannah Boggs of Beverly"

// knows is the facts that he has at home about Beverly's Hannah, one letter for each talk.
func (j *journeyTest) knows() string {
	id := j.idElsewhere("Hannah Boggs")
	rel := j.salem.person(johnEllis).Relationships[id]
	if rel == nil {
		return "nobody"
	}
	var out []string
	for _, f := range rel.SalientFacts {
		if f.Kind == sim.InteractionSpoke {
			out = append(out, f.Text)
		} else if f.Text != "I paid Hannah Boggs of Beverly 5 coins." {
			j.t.Errorf("a fact is %q", f.Text)
		}
	}
	return strings.Join(out, " ")
}

func (j *journeyTest) idElsewhere(name string) sim.ActorID {
	id, err := sim.GuestActorID(j.beverly.id, j.beverly.person(name).ID)
	if err != nil {
		j.t.Fatal(err)
	}
	return id
}

// remembers compares the facts at home and the days that llm-memory-api has, each once or
// more often. days are counted from the one on which he went.
func (j *journeyTest) remembers(facts string, first time.Time, days ...string) {
	j.t.Helper()
	if got := j.knows(); got != facts {
		j.t.Errorf("he knows %q of her, want %q", got, facts)
	}
	var want []string
	for i, words := range days {
		if words == "" {
			continue
		}
		day := first.AddDate(0, 0, i).UTC().Format("2006-01-02")
		var lines []string
		for _, w := range strings.Fields(words) {
			lines = append(lines, "John Ellis spoke "+w, "Hannah Boggs of Beverly spoke Ask John Ellis at the Tavern.", "Hannah Boggs of Beverly spoke Farewell, John Ellis.", "John Ellis settled Hannah Boggs of Beverly bought 1 ale from you.")
		}
		want = append(want, "salem-vendor|john-ellis/|John Ellis|Beverly|"+day+": "+strings.Join(lines, "; "))
	}
	got := slices.Compact(slices.Clone(j.salem.days.got)) // memory-api replaces the same day
	if !slices.Equal(got, want) {
		j.t.Errorf("llm-memory-api has\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// saveBoth is the save that each engine makes in a minute.
func (j *journeyTest) saveBoth() {
	j.salem.save()
	j.beverly.save()
	j.settle()
}

// night lets the time go by until ten in the morning UTC of the next day.
func (j *journeyTest) night() {
	j.t.Helper()
	next := time.Date(j.now.Year(), j.now.Month(), j.now.Day(), 14, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	for j.now.Before(next) {
		j.now = j.now.Add(4 * time.Minute)
		if j.now.Sub(next).Abs() < 14*time.Hour && j.now.Minute()%20 < 4 {
			j.saveBoth()
		}
		j.settle()
	}
}

func (j *journeyTest) visit() sim.VillageVisit {
	j.t.Helper()
	john := j.salem.person(johnEllis)
	if len(john.Visits) == 0 {
		j.t.Fatal("he has no visit")
	}
	return john.Visits[len(john.Visits)-1]
}

var visitDayRows = []struct {
	name string
	do   func(*journeyTest)
}{
	{"V1 two nights", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.saveBoth()
		if j.said[sim.VisitDayKind] != 0 {
			j.t.Fatal("a day that is not over is told")
		}
		j.night()
		j.is("away", "here")
		j.remembers("one", first, "one") // while he is away
		j.talks("two")
		j.now = j.now.Add(time.Minute)
		j.leaves()
		j.settle()
		j.is("home", "left, settled")
		j.remembers("one two", first, "one", "two")
		if n := j.said[sim.VisitDayKind]; n != 2 {
			j.t.Errorf("%d messages for two days", n)
		}
		j.pass(20*time.Minute, time.Minute)
		if n := j.said[sim.VisitDayKind]; n != 2 {
			j.t.Errorf("what is answered is said again: %d messages", n)
		}
		john := j.salem.person(johnEllis)
		if _, known := john.Acquaintances[hannahElsewhere]; !known {
			j.t.Error("he does not know her by name when they meet at home")
		}
		// Salem's own Hannah has nothing of it.
		if rel := john.Relationships[j.salem.person("Hannah Boggs").ID]; rel != nil {
			j.t.Errorf("his neighbor has %+v", rel)
		}
		if v := j.visit(); v.VillageName != "Beverly" || v.Ended.IsZero() || !v.Began.Before(v.Ended) {
			j.t.Errorf("the visit is %+v", v)
		}
	}},
	{"D1 the message is lost", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.lose[sim.VisitDayKind] = true
		j.leaves()
		j.settle()
		j.pass(11*time.Minute, time.Minute)
		if n := j.said[sim.VisitDayKind]; n != 3 {
			j.t.Errorf("said %d times in eleven minutes, want 3", n)
		}
		j.remembers("nobody", first)
		j.lose[sim.VisitDayKind] = false
		j.pass(5*time.Minute, time.Minute)
		j.remembers("one", first, "one")
	}},
	{"D1 the answer is lost", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.lose[sim.VisitDayHad] = true
		j.leaves()
		j.settle()
		j.pass(11*time.Minute, time.Minute)
		j.remembers("one", first, "one")
		if n := len(j.salem.days.got); n != 1 {
			j.t.Errorf("llm-memory-api got the day %d times", n)
		}
		j.lose[sim.VisitDayHad] = false
		j.pass(5*time.Minute, time.Minute)
		before := j.said[sim.VisitDayKind]
		j.pass(20*time.Minute, time.Minute)
		if j.said[sim.VisitDayKind] != before {
			j.t.Error("it is still said")
		}
	}},
	{"D2 all comes twice", func(j *journeyTest) {
		first := j.now
		j.twice = true
		j.comes()
		j.talks("one")
		j.night()
		j.talks("two")
		j.leaves()
		j.settle()
		j.remembers("one two", first, "one", "two")
	}},
	{"D3 the road is shut for days", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.lose[sim.VisitDayKind] = true
		j.leaves()
		j.settle()
		j.is("home", "left, settled")
		j.roads(false)
		j.now = j.now.Add(5 * 24 * time.Hour)
		j.settle()
		j.lose[sim.VisitDayKind] = false
		j.roads(true)
		j.settle()
		j.remembers("one", first, "one")
	}},
	{"D3 too late", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.lose[sim.VisitDayKind] = true
		j.leaves()
		j.settle()
		j.now = j.now.Add(8 * 24 * time.Hour)
		j.lose[sim.VisitDayKind] = false
		j.settle()
		before := j.said[sim.VisitDayKind]
		j.pass(20*time.Minute, time.Minute)
		if j.said[sim.VisitDayKind] != before {
			j.t.Error("a day is said that nobody takes any more")
		}
		j.remembers("nobody", first)
		if n := len(j.salem.person(johnEllis).Visits); n != 0 {
			j.t.Errorf("%d visits are still kept", n)
		}
	}},
	{"D4 two days wait", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.lose[sim.VisitDayKind] = true
		j.talks("one")
		j.night()
		j.talks("two")
		j.leaves()
		j.settle()
		j.remembers("nobody", first)
		j.lose[sim.VisitDayKind] = false
		j.pass(6*time.Minute, time.Minute)
		j.remembers("one two", first, "one", "two") // the older one first
	}},
	{"H1 the host dies before the day is saved", func(j *journeyTest) {
		j.comes()
		j.talks("one")
		j.saveBoth()
		j.now = time.Date(j.now.Year(), j.now.Month(), j.now.Day(), 23, 57, 0, 0, time.UTC)
		j.settle()
		j.talks("lost")
		j.now = j.now.Add(2 * time.Minute)
		j.beverly.wantsSave = false
		j.beverly.tick()
		if j.said[sim.VisitDayKind] != 0 {
			j.t.Error("a day is told that is in no save")
		}
	}},
	{"H2 the host dies before it saves the answer", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.leaves()
		j.settle()
		j.remembers("one", first, "one")
		j.beverly.crash()
		j.settle()
		if n := j.said[sim.VisitDayKind]; n != 2 {
			j.t.Errorf("said %d times, want 2", n)
		}
		j.beverly.save()
		j.beverly.crash()
		j.settle()
		if n := j.said[sim.VisitDayKind]; n != 2 {
			j.t.Errorf("the answer is not saved: said %d times", n)
		}
		j.remembers("one", first, "one")
	}},
	{"H3 home dies before its save", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.leaves()
		j.beverly.save()
		for len(j.salem.days.got) == 0 { // until llm-memory-api has it
			if len(j.letters) == 0 {
				j.salem.save()
				j.beverly.tick()
			}
			j.deliver()
		}
		if j.said[sim.VisitDayHad] != 0 {
			j.t.Error("it is answered before the save")
		}
		j.salem.crash()
		j.settle()
		j.pass(6*time.Minute, time.Minute)
		j.remembers("one", first, "one")
		if n := len(j.salem.days.got); n != 2 { // remembers takes the same log twice for one
			j.t.Errorf("llm-memory-api got the day %d times, want 2", n)
		}
	}},
	{"H4 home dies after its save", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.lose[sim.VisitDayHad] = true
		j.leaves()
		j.settle()
		j.salem.crash()
		j.lose[sim.VisitDayHad] = false
		j.settle()
		j.remembers("one", first, "one")
		before := j.said[sim.VisitDayKind]
		j.pass(20*time.Minute, time.Minute)
		if j.said[sim.VisitDayKind] > before+1 {
			j.t.Error("it is still said")
		}
	}},
	{"N1 home is offline at midnight", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.saveBoth()
		j.now = time.Date(j.now.Year(), j.now.Month(), j.now.Day(), 23, 58, 0, 0, time.UTC)
		j.settle()
		j.salem.dies()
		for range 30 {
			j.now = j.now.Add(time.Minute)
			j.beverly.tick()
			j.beverly.save()
		}
		j.is("away", "held")
		j.salem.crash() // it starts again
		j.settle()
		j.saveBoth()
		j.is("away", "here")
		j.remembers("one", first, "one")
	}},
	{"N2 memory-api is down", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.salem.days.down = true
		j.leaves()
		j.settle()
		j.is("home", "left, settled") // it does not hold him up
		j.pass(11*time.Minute, time.Minute)
		j.remembers("nobody", first)
		j.salem.days.down = false
		j.pass(6*time.Minute, time.Minute)
		j.remembers("one", first, "one")
	}},
	{"C1 only the hours in Beverly", func(j *journeyTest) {
		first := j.now
		j.comes()
		// Before he came and after he left, as when somebody talks on where he stood.
		j.beverly.days.log[j.guest] = []sim.SimDayEvent{{At: j.now.Add(-time.Hour).UTC(), Kind: sim.ActionTypeSpoke, Speaker: "Hannah Boggs", Payload: map[string]any{"text": "before"}}}
		j.now = j.now.Add(time.Minute)
		j.talks("one")
		j.now = j.now.Add(time.Minute)
		j.leaves()
		j.beverly.days.log[j.guest] = append(j.beverly.days.log[j.guest], sim.SimDayEvent{At: j.now.Add(time.Second).UTC(), Kind: sim.ActionTypeSpoke, Speaker: "Hannah Boggs", Payload: map[string]any{"text": "after"}})
		j.now = j.now.Add(time.Minute)
		j.settle()
		j.remembers("one", first, "one")
	}},
	{"E1 the journey ends without a word", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.saveBoth()
		j.roads(false)
		if !j.callsHome() {
			j.t.Fatal("he is home at once")
		}
		j.pass(quarter, time.Minute)
		j.is("home", "held")
		if j.visit().Ended.IsZero() {
			j.t.Error("the visit goes on")
		}
		j.roads(true)
		j.settle()
		j.is("home", "left, settled")
		j.remembers("one", first, "one")
	}},
	{"E2 refused", func(j *journeyTest) {
		j.beverly.w.Settings.GuestsMaxPresent = 0
		j.goes()
		j.settle()
		j.is("home", "unknown")
		if n := len(j.salem.person(johnEllis).Visits); n != 0 {
			j.t.Errorf("he has %d visits and was never there", n)
		}
	}},
	{"E2 never let in", func(j *journeyTest) {
		j.lose["journey_guest"] = true
		j.goes()
		j.settle()
		j.callsHome()
		j.settle()
		j.is("home", "unknown")
		if n := len(j.salem.person(johnEllis).Visits); n != 0 {
			j.t.Errorf("he has %d visits and was never there", n)
		}
	}},
	{"E2 a day before he is let in", func(j *journeyTest) {
		j.lose["journey_lease"] = true
		j.goes()
		j.settle()
		trip := j.salem.person(johnEllis).Away.Trip.ID
		body := sim.VisitDay{Trip: trip, Day: j.now.UTC().Format("2006-01-02"), Events: []sim.VisitEvent{{At: j.now.UTC(), Kind: sim.ActionTypeSpoke, Payload: map[string]any{"text": "lies"}}}}
		if err := j.beverly.days.keeper(j.beverly).send(j.salem.id, sim.VisitDayKind, body); err != nil {
			j.t.Fatal(err)
		}
		j.settle()
		if len(j.salem.days.got) != 0 || len(j.salem.person(johnEllis).Visits) != 0 {
			j.t.Errorf("a village that does not have him tells of him: %q", j.salem.days.got)
		}
	}},
	{"E2 the day before the one on which he is let in", func(j *journeyTest) {
		// Five minutes before midnight UTC: whoever is not asked for within a quarter of an hour
		// is home again (W14 in travel_rows_test.go).
		j.now = time.Date(j.now.Year(), j.now.Month(), j.now.Day(), 23, 55, 0, 0, time.UTC)
		j.lose["journey_lease"] = true
		j.goes()
		left := j.now
		j.settle()
		j.now = j.now.Add(10 * time.Minute)
		j.lose["journey_lease"] = false
		j.settle()
		j.is("away", "here")
		first := j.now
		body := sim.VisitDay{Trip: j.salem.person(johnEllis).Away.Trip.ID, Day: left.UTC().Format("2006-01-02"),
			Events: []sim.VisitEvent{{At: left.UTC(), Kind: sim.ActionTypeSpoke, Payload: map[string]any{"text": "lies"}}}}
		if err := j.beverly.days.keeper(j.beverly).send(j.salem.id, sim.VisitDayKind, body); err != nil {
			j.t.Fatal(err)
		}
		j.settle()
		if len(j.salem.days.got) != 0 || j.visit().Told != "" {
			j.t.Errorf("it is taken: %q, %+v", j.salem.days.got, j.visit())
		}
		j.talks("one")
		j.leaves()
		j.settle()
		j.remembers("one", first, "one")
	}},
	{"N2 memory-api is down over a night", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.salem.days.down = true
		j.night()
		j.talks("two")
		j.leaves()
		j.settle()
		j.remembers("nobody", first)
		j.salem.days.down = false
		j.pass(12*time.Minute, time.Minute)
		j.remembers("one two", first, "one", "two")
	}},
	{"V2 the same village again", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.lose[sim.VisitDayKind] = true // the first visit waits until the second one
		j.leaves()
		j.settle()
		j.now = j.now.Add(time.Hour)
		j.comes()
		j.talks("two")
		j.now = j.now.Add(time.Minute)
		j.leaves()
		j.settle()
		j.lose[sim.VisitDayKind] = false
		j.pass(6*time.Minute, time.Minute)
		if got := j.knows(); got != "one two" {
			j.t.Errorf("he knows %q", got)
		}
		if n := len(j.salem.person(johnEllis).Visits); n != 2 {
			j.t.Errorf("%d visits, want 2", n)
		}
		// Two visits on one day are one log for llm-memory-api, and the second one replaces the
		// first. So it must have all of the day.
		last := j.salem.days.got[len(j.salem.days.got)-1]
		if !strings.Contains(last, first.Format("2006-01-02")) || !strings.Contains(last, "spoke one") || !strings.Contains(last, "spoke two") {
			j.t.Errorf("the last log is %s", last)
		}
	}},
	{"R1 the host comes from a backup", func(j *journeyTest) {
		first := j.now
		j.comes()
		j.talks("one")
		j.leaves()
		j.beverly.save()
		backup := j.beverly.backup()
		j.settle()
		j.remembers("one", first, "one")
		j.beverly.restore(backup, quarter)
		j.settle()
		j.remembers("one", first, "one")
	}},
	{"R2 R3 the home comes from a backup", func(j *journeyTest) {
		backup := j.salem.backup()
		j.comes()
		j.talks("one")
		j.lose[sim.VisitDayKind] = true
		j.leaves()
		j.settle()
		j.salem.restore(backup, quarter)
		j.lose[sim.VisitDayKind] = false
		j.settle()
		before := j.said[sim.VisitDayKind]
		j.pass(20*time.Minute, time.Minute)
		if before == 0 || j.said[sim.VisitDayKind] != before {
			j.t.Errorf("a home that knows nothing of it does not answer: said %d and %d times", before, j.said[sim.VisitDayKind])
		}
	}},
	{"O2 an older home", func(j *journeyTest) {
		j.comes()
		j.talks("one")
		j.salem.days = nil // it does not know the message
		j.lose[sim.VisitDayKind] = true
		j.leaves()
		j.settle()
		j.is("home", "left, settled")
		before := j.said[sim.VisitDayKind]
		j.now = j.now.Add(8 * 24 * time.Hour)
		j.pass(20*time.Minute, time.Minute)
		if j.said[sim.VisitDayKind] != before {
			j.t.Error("the host never stops")
		}
	}},
	{"A1 an agent of his own", func(j *journeyTest) {
		first := j.now
		john := j.salem.person(johnEllis)
		john.Kind, john.LLMAgent = sim.KindNPCStateful, "zbbs-john-ellis"
		j.salem.save()
		j.comes()
		j.talks("one")
		j.leaves()
		j.settle()
		if got := j.knows(); got != "" { // no words, only the deal, which knows looks at
			j.t.Errorf("he knows %q", got)
		}
		if n := len(j.salem.person(johnEllis).Relationships[j.idElsewhere("Hannah Boggs")].SalientFacts); n != 1 {
			j.t.Errorf("%d facts, want the deal alone", n)
		}
		if len(j.salem.days.got) != 1 || !strings.HasPrefix(j.salem.days.got[0], "zbbs-john-ellis||John Ellis|Beverly|"+first.Format("2006-01-02")) {
			j.t.Errorf("llm-memory-api has %q", j.salem.days.got)
		}
	}},
	{"every save and start holds the people of Beverly", func(j *journeyTest) {
		j.comes()
		j.talks("one")
		j.leaves()
		j.settle()
		j.salem.save()
		j.salem.crash()
		j.settle()
		if got := j.knows(); got != "one" {
			j.t.Errorf("after a restart he knows %q", got)
		}
		id := j.idElsewhere("Hannah Boggs")
		is := j.salem.w.AwayActors[id]
		if is == nil || is.DisplayName != hannahElsewhere || !is.Guest.NeverHere() {
			t := j.t
			t.Fatalf("Beverly's Hannah is %+v at home", is)
		}
		// She comes on a visit herself: the same person, on her first visit.
		j.salem.must(sim.GuestArrives(sim.GuestArrival{
			Mark: sim.GuestMark{VillageID: j.beverly.id, VillageName: "Beverly", HomeActorID: j.beverly.person("Hannah Boggs").ID, Trip: "55555555-5555-4555-8555-555555555555"},
			Name: "Hannah Boggs", Sprite: is.SpriteID, Coins: 5,
		}, j.now))
		if here := j.salem.w.Actors[id]; here == nil || here.Guest.Visit.Count != 1 || j.knows() != "one" {
			j.t.Errorf("she is %+v, and he knows %q", here, j.knows())
		}
		j.salem.save()
	}},
}
