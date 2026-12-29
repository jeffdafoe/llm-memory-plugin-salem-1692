package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// Many guests over the real coordinator, with all of its limits and those of the link
// (LLM-1641). The two worlds have only the travelers, and make no snapshot after each command:
// this tests the road and not the village. Their clock is the test's, and goes a minute in each
// round, so that the leases must be renewed. What happens when something is lost is in package
// sim (journey_lists_internal_test.go).

// roadEnd is one of the two villages.
type roadEnd struct {
	t    *testing.T
	id   string
	link *villagelink.Link

	mu       sync.Mutex
	w        *sim.World
	now      time.Time
	sent     int // messages
	bytes    int
	commands int
	heard    map[string]int // by kind
}

func newRoadEnd(t *testing.T, id, name, url, key string) *roadEnd {
	t.Helper()
	repo, _ := mem.NewRepository()
	w, err := sim.LoadWorld(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	w.Settings.VillageID, w.Settings.VillageName = id, name
	saved := true
	e := &roadEnd{t: t, id: id, w: w, now: time.Now(), heard: map[string]int{}}
	c := linkTo(t, url, key)
	c.VillageID, c.VillageName = id, func() string { return name }
	c.Health = func(r *wire.Report) { r.Saved = &saved }
	c.OnRoads = func(roads []wire.Road, linked bool) {
		var list []sim.VillageRoad
		for _, r := range roads {
			list = append(list, sim.VillageRoad{VillageID: r.VillageID, Name: r.Name, Open: r.Open, Session: r.Session})
		}
		w.SetVillageRoads(list, linked)
	}
	e.link = villagelink.New(c)
	return e
}

// do runs a command and sends what it says, as journeyKeeper does.
func (e *roadEnd) do(cmd func(now time.Time) sim.Command) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.commands++
	res, err := cmd(e.now).Fn(e.w)
	if err != nil {
		e.t.Error(err)
		return
	}
	for _, m := range res.(sim.JourneyStep).Say {
		body, err := json.Marshal(m.Body)
		if err != nil {
			e.t.Error(err)
		}
		e.sent++
		e.bytes += len(body)
		if _, err := e.link.Send(m.To, m.Kind, m.Body); err != nil {
			e.t.Errorf("a %s does not go out: %v", m.Kind, err)
		}
	}
}

func (e *roadEnd) save() {
	e.do(func(now time.Time) sim.Command { return sim.JourneysSaved(e.w.BuildCheckpointSnapshot(), now) })
}

func (e *roadEnd) has(kind string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.heard[kind]
}

func TestManyGuestsOverTheCoordinator(t *testing.T) {
	t.Parallel()
	guests := 2000
	if n, err := strconv.Atoi(os.Getenv("CROWD")); err == nil {
		guests = n
	}
	const salemID, beverlyID, minutes = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", 25
	two := newTwoVillages(t)
	salem := newRoadEnd(t, salemID, "Salem", two.url, two.keys["Salem"])
	beverly := newRoadEnd(t, beverlyID, "Beverly", two.url, two.keys["Beverly"])
	for i := range guests {
		id, trip := sim.ActorID(fmt.Sprintf("55555555-5555-4555-8555-%012d", i)), fmt.Sprintf("44444444-4444-4444-8444-%012d", i)
		here, err := sim.GuestActorID(salemID, id)
		if err != nil {
			t.Fatal(err)
		}
		salem.w.AwayActors[id] = &sim.Actor{ID: id, DisplayName: "Tobias Reed", Kind: sim.KindNPCStateful, LLMAgent: "an-agent", Needs: map[sim.NeedKey]int{},
			Away: &sim.AwayRecord{Status: sim.AwayTraveling, Since: salem.now, Coins: 40,
				Trip: &sim.Trip{ID: trip, VillageID: beverlyID, VillageName: "Beverly", Nights: 3, HeardAt: salem.now}}}
		beverly.w.Actors[here] = &sim.Actor{ID: here, DisplayName: "Tobias Reed of Salem", Kind: sim.KindNPCShared, Coins: 40, Needs: map[sim.NeedKey]int{},
			Guest: &sim.GuestMark{VillageID: salemID, VillageName: "Salem", HomeActorID: id, Trip: trip, Visit: sim.GuestVisit{Since: beverly.now}}}
	}
	for _, e := range []*roadEnd{salem, beverly} {
		e.save() // the road is shut yet
		for _, kind := range sim.JourneyKinds {
			e.link.Handle(kind, func(_ context.Context, m wire.Message) {
				e.do(func(now time.Time) sim.Command {
					e.heard[m.Kind]++
					return sim.HearJourney(m.From, m.Kind, m.Body, now)
				})
			})
		}
		done := make(chan struct{})
		go func() { defer close(done); e.link.Run(t.Context()) }()
		t.Cleanup(func() { <-done })
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for late := time.Now().Add(linkPatience); !ok(); time.Sleep(2 * time.Millisecond) {
			if time.Now().After(late) {
				t.Fatalf("%s: that never comes. Beverly has heard %v and Salem %v", what, beverly.heard, salem.heard)
			}
		}
	}
	until("the road", func() bool {
		return beverly.w.RoadsOpenNow()[salemID] && salem.w.RoadsOpenNow()[beverlyID]
	})
	lists := (guests + 499) / 500
	for minute := 1; minute <= minutes; minute++ {
		for _, e := range []*roadEnd{salem, beverly} {
			e.mu.Lock()
			e.now = e.now.Add(time.Minute)
			if minute == 3 { // from here on there is nothing but the lists
				e.sent, e.bytes, e.commands = 0, 0, 0
			}
			e.mu.Unlock()
		}
		beverly.do(sim.TendJourneys)
		until("the answers", func() bool { return beverly.has("journey_leased") >= minute*lists })
		salem.do(sim.TendJourneys)
		beverly.save()
	}
	beverly.mu.Lock()
	defer beverly.mu.Unlock()
	salem.mu.Lock()
	defer salem.mu.Unlock()
	if n := len(beverly.w.Actors); n != guests || len(beverly.w.AwayActors) != 0 {
		t.Errorf("after %d minutes %d of %d guests are in Beverly, and %d are held", minutes, n, guests, len(beverly.w.AwayActors))
	}
	for _, e := range []*roadEnd{salem, beverly} {
		if s, _ := e.link.Status(); s.Refused != 0 || s.Dropped != 0 {
			t.Errorf("%+v", s)
		}
		each := func(n int) float64 { return float64(n) / (minutes - 2) }
		if each(e.sent) > float64(lists)+0.1 || each(e.bytes) > 60*wire.Rate {
			t.Errorf("too much for a minute: %.1f messages, %.0f bytes", each(e.sent), each(e.bytes))
		}
		t.Logf("%s, each minute for %d guests: %.0f messages, %.0f bytes, %.0f commands", e.w.Settings.VillageName, guests, each(e.sent), each(e.bytes), each(e.commands))
	}
}
