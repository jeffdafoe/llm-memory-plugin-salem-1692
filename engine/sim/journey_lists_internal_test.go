package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The lists between two villages (LLM-1641), with many guests and without a database: two
// worlds that have only people. The rows N1 to N19 are those of the walk table on LLM-1641. A
// journey as a whole is tested in cmd/engine (journeys_rows_test.go).

// crowd is two villages with many guests, and the road between them.
type crowd struct {
	t             *testing.T
	now           time.Time
	salem         *crowdVillage // the home of the guests
	beverly       *crowdVillage
	session       int
	letters       []crowdLetter
	lose          func(from string, m JourneyMessage) bool
	twice         bool
	said          map[string]int // how often each kind was said
	messages, big int            // how many there were, and the bytes of the biggest one
}

type crowdVillage struct {
	c        *crowd
	id, name string
	w        *World
	other    *crowdVillage
	saved    *CheckpointSnapshot
	noSaves  bool
}

type crowdLetter struct {
	to, from *crowdVillage
	kind     string
	body     []byte
}

func crowdTrip(i int) string { return fmt.Sprintf("44444444-4444-4444-8444-%012d", i) }
func crowdID(i int) ActorID  { return ActorID(fmt.Sprintf("55555555-5555-4555-8555-%012d", i)) }

func crowdName(i int) string {
	name := []byte("Taaaa")
	for at := len(name) - 1; i > 0; at, i = at-1, i/26 {
		name[at] = byte('a' + i%26)
	}
	return string(name)
}

// newCrowd has n villagers of Salem in Beverly. Both villages have saved that.
func newCrowd(t *testing.T, n int) *crowd {
	t.Helper()
	c := &crowd{t: t, now: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC), said: map[string]int{}}
	c.salem = &crowdVillage{c: c, id: salemID, name: "Salem"}
	c.beverly = &crowdVillage{c: c, id: beverlyID, name: "Beverly"}
	c.salem.other, c.beverly.other = c.beverly, c.salem
	for _, v := range []*crowdVillage{c.salem, c.beverly} {
		v.w = v.empty()
	}
	c.travel(c.salem, 0, n)
	for _, v := range []*crowdVillage{c.salem, c.beverly} {
		v.saved = v.w.BuildCheckpointSnapshot()
		v.w.loadJourneys()
	}
	c.roads()
	return c
}

func (v *crowdVillage) empty() *World {
	w := NewWorld(Repository{})
	w.Settings.VillageID, w.Settings.VillageName, w.Settings.Location = v.id, v.name, time.UTC
	w.Settings.JourneyMaxCoins, w.Settings.JourneyMaxGoods = DefaultJourneyMaxCoins, DefaultJourneyMaxGoods
	w.ItemKinds = map[ItemKind]*ItemKindDef{"ale": {Name: "ale"}}
	return w
}

// travel puts the people from i up to end of one village into the other one.
func (c *crowd) travel(home *crowdVillage, i, end int) {
	for ; i < end; i++ {
		id := crowdID(i)
		home.w.AwayActors[id] = &Actor{ID: id, DisplayName: crowdName(i), Kind: KindNPCStateful, LLMAgent: "an-agent", Needs: map[NeedKey]int{},
			Away: &AwayRecord{Status: AwayTraveling, Since: c.now, Coins: 40,
				Trip: &Trip{ID: crowdTrip(i), VillageID: home.other.id, VillageName: home.other.name, Nights: 3, HeardAt: c.now}}}
		guest, err := GuestActorID(home.id, id)
		if err != nil {
			c.t.Fatal(err)
		}
		a := &Actor{ID: guest, DisplayName: guestName(crowdName(i), home.name), Kind: KindNPCShared, Coins: 40, Needs: map[NeedKey]int{}, State: StateIdle,
			Guest: &GuestMark{VillageID: home.id, VillageName: home.name, HomeActorID: id, Trip: crowdTrip(i), Visit: GuestVisit{Since: c.now}}}
		home.other.w.Actors[guest] = a
		home.other.w.outdoorActors[guest] = struct{}{}
	}
}

// roads opens the road with a new session. What was on its way is lost.
func (c *crowd) roads() {
	c.session++
	c.letters = nil
	for _, v := range []*crowdVillage{c.salem, c.beverly} {
		v.w.SetVillageRoads([]VillageRoad{{VillageID: v.other.id, Name: v.other.name, Open: true, Session: fmt.Sprint(c.session)}}, true)
	}
}

func (v *crowdVillage) do(cmd Command) {
	v.c.t.Helper()
	res, err := cmd.Fn(v.w)
	if err != nil {
		v.c.t.Fatalf("%s: %v", v.name, err)
	}
	for _, m := range res.(JourneyStep).Say {
		v.c.said[m.Kind]++
		if v.c.lose != nil && v.c.lose(v.name, m) {
			continue
		}
		body, err := json.Marshal(m.Body)
		if err != nil {
			v.c.t.Fatal(err)
		}
		v.c.messages++
		v.c.big = max(v.c.big, len(body))
		for range 1 + map[bool]int{true: 1}[v.c.twice] {
			v.c.letters = append(v.c.letters, crowdLetter{to: v.other, from: v, kind: m.Kind, body: body})
		}
	}
}

func (v *crowdVillage) save() {
	v.c.t.Helper()
	if !v.noSaves {
		v.saved = v.w.BuildCheckpointSnapshot()
		v.do(JourneysSaved(v.saved, v.c.now))
	}
}

// crash is the death of the engine and its start from the last save.
func (v *crowdVillage) crash() {
	v.w = v.empty()
	everybody := map[ActorID]*Actor{}
	for _, people := range []map[ActorID]*Actor{v.saved.Actors, v.saved.AwayActors} {
		for id, a := range people {
			everybody[id] = CloneActor(a)
		}
	}
	v.w.PlaceLoadedActors(everybody)
	v.w.loadJourneys()
	v.c.roads()
}

func (c *crowd) deliver() {
	for len(c.letters) > 0 {
		l := c.letters[0]
		c.letters = c.letters[1:]
		l.to.do(HearJourney(l.from.id, l.kind, l.body, c.now))
	}
}

func (c *crowd) tick() {
	for _, v := range []*crowdVillage{c.beverly, c.salem} {
		v.w.tendTravelers(c.now)
		v.do(TendJourneys(c.now))
	}
	c.deliver()
}

// pass is what two engines do in that time: a tick each 5 seconds and a save each minute.
func (c *crowd) pass(d time.Duration) {
	c.t.Helper()
	for end := c.now.Add(d); c.now.Before(end); {
		c.now = c.now.Add(JourneyTick)
		c.tick()
		if c.now.Second() == 30 {
			c.beverly.save()
			c.salem.save()
			c.deliver()
		}
		c.nobodyTwice()
	}
}

func (c *crowd) nobodyTwice() {
	c.t.Helper()
	for id := range c.salem.w.Actors {
		guest, err := GuestActorID(salemID, id)
		if err != nil {
			continue
		}
		if c.beverly.w.Actors[guest] != nil {
			c.t.Fatalf("%s is active in both villages", id)
		}
	}
}

// are compares how many are here, held, and have left in Beverly, and how many are home.
func (c *crowd) are(when string, here, held, left, home int) {
	c.t.Helper()
	got := [4]int{len(c.beverly.w.Actors), 0, 0, len(c.salem.w.Actors)}
	for _, a := range c.beverly.w.AwayActors {
		if a.isAway(AwayHeld) {
			got[1]++
		} else {
			got[2]++
		}
	}
	if want := [4]int{here, held, left, home}; got != want {
		c.t.Fatalf("%s: here, held, left, home: %v, want %v", when, got, want)
	}
}

func (c *crowd) guest(i int) *Actor {
	id, err := GuestActorID(salemID, crowdID(i))
	if err != nil {
		c.t.Fatal(err)
	}
	return c.beverly.w.anyActor(id)
}

// has reports whether a list has a line for somebody.
func has(m JourneyMessage, i int) bool { return slices.Contains(m.Body.Trips, crowdTrip(i)) }

// crowdSize is how many guests TestListsOfAnHour has. CROWD=10000 is for a longer look.
var crowdSize = func() int {
	if n, err := strconv.Atoi(os.Getenv("CROWD")); err == nil {
		return n
	}
	return 1200
}()

func TestListsOfAnHour(t *testing.T) {
	n := crowdSize
	lists := (n + linesInList - 1) / linesInList
	c := newCrowd(t, n)
	c.pass(time.Minute)
	c.are("after a minute", n, 0, 0, 0)
	c.said, c.messages, c.big = map[string]int{}, 0, 0
	c.pass(time.Hour)
	c.are("after an hour", n, 0, 0, 0)
	if c.said[journeyLease] != lists*60 || c.said[journeyLeased] != lists*60 || c.messages != 2*lists*60 {
		t.Errorf("%d guests make %v in an hour, want %d lists and as many answers each minute and no more", n, c.said, lists)
	}
	if c.big > 40*linesInList {
		t.Errorf("the biggest message has %d bytes", c.big)
	}
	t.Logf("%d guests: %d messages an hour, the biggest has %d bytes", n, c.messages, c.big)
}

// N8c: the first yes begins the visit of each one. Without it neverLetIn would have them home
// after a quarter of an hour without a word.
func TestAYesBeginsTheVisit(t *testing.T) {
	c := newCrowd(t, 50)
	c.pass(time.Minute)
	c.lose = func(string, JourneyMessage) bool { return true }
	c.pass(HomeWait + 5*time.Minute)
	c.are("after a quarter of an hour without a word", 0, 50, 0, 0)
	c.lose = nil
	c.pass(time.Minute)
	c.are("then", 50, 0, 0, 0)
}

func TestListsThatGetLost(t *testing.T) {
	t.Run("N1 a list, now and then", func(t *testing.T) {
		c := newCrowd(t, 3)
		n := 0
		c.lose = func(_ string, m JourneyMessage) bool { n++; return m.Kind == journeyLease && n%4 != 0 }
		c.pass(time.Hour)
		c.are("at the end", 3, 0, 0, 0)
	})
	t.Run("N1 and N2 are asked again after 15 seconds", func(t *testing.T) {
		for _, kind := range []string{journeyLease, journeyLeased} {
			c := newCrowd(t, 3)
			c.pass(5 * time.Minute)
			c.lose = func(_ string, m JourneyMessage) bool { return m.Kind == kind }
			before := c.said[journeyLease]
			c.pass(3 * time.Minute)
			if n := c.said[journeyLease] - before; n < 9 || n > 12 {
				t.Errorf("%s is lost: asked %d times in three minutes", kind, n)
			}
			c.are(kind, 3, 0, 0, 0)
			c.lose = nil
			c.pass(time.Hour)
			c.are(kind+", and again", 3, 0, 0, 0)
		}
	})
	t.Run("no answer at all", func(t *testing.T) {
		c := newCrowd(t, 3)
		c.pass(time.Minute)
		c.lose = func(_ string, m JourneyMessage) bool { return m.Kind == journeyLeased }
		c.pass(12 * time.Minute)
		c.are("then", 0, 3, 0, 0)
		c.pass(time.Hour)
		if n := len(c.beverly.w.journeys.asks); n > 41 { // one in 15 seconds, for ten minutes
			t.Errorf("%d questions are kept", n)
		}
		c.lose = nil
		c.pass(20 * time.Second)
		c.are("when there is one", 3, 0, 0, 0)
	})
	t.Run("a guest who is held is asked for each 15 seconds", func(t *testing.T) {
		c := newCrowd(t, 3)
		c.pass(5 * time.Minute)
		c.beverly.w.hold(c.guest(1), c.now)
		// Salem says something each time, and not yes.
		c.salem.w.journeys.recalled[crowdTrip(1)] = true
		c.lose = func(_ string, m JourneyMessage) bool { return m.Kind == journeyRecall }
		before := c.said[journeyLease]
		c.pass(3 * time.Minute)
		if n := c.said[journeyLease] - before; n < 10 || n > 13 {
			t.Errorf("he is asked for %d times in three minutes", n)
		}
	})
	t.Run("there is room for the first piece only", func(t *testing.T) {
		c := newCrowd(t, 1200)
		at, n := time.Time{}, 0
		c.lose = func(_ string, m JourneyMessage) bool {
			if m.Kind != journeyLease {
				return false
			}
			if !c.now.Equal(at) {
				at, n = c.now, 0
			}
			n++
			return n > 1
		}
		c.pass(time.Minute)
		c.are("after a minute", 1200, 0, 0, 0)
		c.pass(time.Hour)
		c.are("after an hour", 1200, 0, 0, 0)
	})
	t.Run("N3 everything comes twice", func(t *testing.T) {
		c := newCrowd(t, 700)
		c.twice = true
		c.pass(20 * time.Minute)
		c.are("at the end", 700, 0, 0, 0)
	})
	t.Run("N6 one piece of three", func(t *testing.T) {
		c := newCrowd(t, 1200)
		c.pass(2 * time.Minute)
		c.lose = func(_ string, m JourneyMessage) bool { return has(m, 0) }
		c.pass(9 * time.Minute)
		c.are("before the lease is over", 1200, 0, 0, 0)
		c.pass(2 * time.Minute)
		c.are("after it", 700, 500, 0, 0)
		c.lose = nil
		c.pass(time.Minute)
		c.are("when it comes again", 1200, 0, 0, 0)
	})
}

// late takes the lists that Beverly says now off the road, and returns them with their answers.
func (c *crowd) late() (asks, answers []crowdLetter) {
	c.t.Helper()
	c.deliver()
	delete(c.beverly.w.journeys.listed, salemID)
	c.beverly.do(TendJourneys(c.now))
	asks, c.letters = c.letters, nil
	for _, l := range asks {
		c.salem.do(HearJourney(l.from.id, l.kind, l.body, c.now))
	}
	answers, c.letters = c.letters, nil
	if len(asks) != 1 || len(answers) != 1 {
		c.t.Fatalf("%d lists and %d answers", len(asks), len(answers))
	}
	return asks, answers
}

func (c *crowd) beverlyHears(l crowdLetter) {
	c.t.Helper()
	c.beverly.do(HearJourney(salemID, l.kind, l.body, c.now))
}

func TestAnswersInTime(t *testing.T) {
	lease := func(c *crowd, i int) time.Duration {
		at, ok := c.beverly.w.journeys.leases[c.guest(i).guestKey()]
		if !ok {
			return -1
		}
		return c.now.Sub(at)
	}
	t.Run("N4 it comes late", func(t *testing.T) {
		c := newCrowd(t, 2)
		_, answers := c.late()
		c.now = c.now.Add(9 * time.Minute)
		c.beverlyHears(answers[0])
		if d := lease(c, 1); d != 9*time.Minute {
			t.Errorf("the lease counts from %v ago, and not from the question", d)
		}
	})
	t.Run("N4 it comes too late", func(t *testing.T) {
		c := newCrowd(t, 2)
		_, answers := c.late()
		c.now = c.now.Add(LeaseTime)
		c.beverlyHears(answers[0])
		if d := lease(c, 1); d != -1 {
			t.Errorf("a lease from %v ago", d)
		}
	})
	t.Run("N5 an older one after a newer one", func(t *testing.T) {
		c := newCrowd(t, 2)
		_, first := c.late()
		c.now = c.now.Add(time.Minute)
		_, second := c.late()
		c.beverlyHears(second[0])
		c.beverlyHears(first[0])
		if d := lease(c, 1); d != 0 {
			t.Errorf("the lease counts from %v ago", d)
		}
	})
	t.Run("N3 an ask is used up", func(t *testing.T) {
		c := newCrowd(t, 2)
		_, answers := c.late()
		c.beverlyHears(answers[0])
		clear(c.beverly.w.journeys.leases)
		c.beverlyHears(answers[0])
		if d := lease(c, 1); d != -1 {
			t.Error("the second copy gives a lease")
		}
	})
	t.Run("N7 somebody comes in after the list", func(t *testing.T) {
		c := newCrowd(t, 2)
		_, answers := c.late()
		c.travel(c.salem, 2, 3)
		c.beverlyHears(answers[0])
		c.now = c.now.Add(time.Minute)
		if asks, _ := c.late(); strings.Contains(string(asks[0].body), crowdTrip(2)) {
			t.Error("he is in a list, and his coming is not saved")
		}
		c.now = c.now.Add(-time.Minute)
		if lease(c, 1) != 0 || lease(c, 2) != -1 {
			t.Errorf("leases from %v and %v ago", lease(c, 1), lease(c, 2))
		}
	})
	t.Run("N10 he has left meanwhile", func(t *testing.T) {
		c := newCrowd(t, 2)
		_, answers := c.late()
		c.beverly.w.sendGuestOff(c.guest(0), false, c.now)
		c.beverlyHears(answers[0])
		c.are("then", 1, 0, 1, 0)
	})
	t.Run("X11b he was refused meanwhile", func(t *testing.T) {
		c := newCrowd(t, 2)
		_, answers := c.late()
		c.beverly.w.journeys.forgetAsks(c.guest(0).guestKey())
		c.beverlyHears(answers[0])
		if lease(c, 0) != -1 || lease(c, 1) != 0 {
			t.Errorf("leases from %v and %v ago", lease(c, 0), lease(c, 1))
		}
	})
	t.Run("N11 it does not fit", func(t *testing.T) {
		c := newCrowd(t, 3)
		asks, _ := c.late()
		var list JourneyBody
		if err := json.Unmarshal(asks[0].body, &list); err != nil {
			t.Fatal(err)
		}
		hear := func(from string, b JourneyBody) {
			t.Helper()
			body, err := json.Marshal(b)
			if err != nil {
				t.Fatal(err)
			}
			c.beverly.do(HearJourney(from, journeyLeased, body, c.now))
		}
		zeros := make([]int64, 3)
		const lynn = "33333333-3333-4333-8333-333333333333"
		for what, b := range map[string]JourneyBody{
			"too short": {Ask: list.Ask, May: "yy", Heard: zeros}, "too long": {Ask: list.Ask, May: "yyyy", Heard: zeros},
			"no numbers": {Ask: list.Ask, May: "yyy"}, "another ask": {Ask: "x", May: "yyy", Heard: zeros}, "nothing": {},
		} {
			if hear(salemID, b); len(c.beverly.w.journeys.leases) != 0 {
				t.Fatalf("%s: there are leases", what)
			}
		}
		if hear(lynn, JourneyBody{Ask: list.Ask, May: "yyy", Heard: zeros}); len(c.beverly.w.journeys.leases) != 0 {
			t.Fatal("another village answers for them")
		}
		// Each letter belongs to its own line.
		hear(salemID, JourneyBody{Ask: list.Ask, May: "cxy", Heard: []int64{0, 0, -5}})
		for i := range 3 {
			if want := []time.Duration{-1, -1, 0}[slices.Index(list.Trips, crowdTrip(i))]; lease(c, i) != want {
				t.Errorf("line %d: a lease from %v ago", slices.Index(list.Trips, crowdTrip(i)), lease(c, i))
			}
		}
		if closed := slices.IndexFunc([]int{0, 1, 2}, func(i int) bool { return list.Trips[0] == crowdTrip(i) }); !c.guest(closed).isAway(AwayLeft) {
			t.Error("the one who is closed is still there")
		}
	})
}

// What home says of each line.
func TestTheLettersOfAList(t *testing.T) {
	c := newCrowd(t, 5)
	c.pass(time.Minute)
	w := c.salem.w
	c.salem.do(BringBackForTest(crowdID(1), c.now)) // N8: he is called home
	a := w.AwayActors[crowdID(2)]
	w.journeys.saved[a.ID].Away.Trip.Carries = 5 // what he has after a crash
	w.comeHome(a, EndBack, 40, nil, c.now)       // N9: he has just come home, and that is not saved
	c.travel(c.salem, 5, 6)                      // and he is not saved either
	delete(w.AwayActors, crowdID(3))             // nobody knows of him any more
	delete(w.journeys.saved, crowdID(3))
	w.AwayActors[crowdID(4)].Away.Trip.VillageID = "33333333-3333-4333-8333-333333333333" // X9: he is in another village
	w.journeys.saved[crowdID(4)] = w.AwayActors[crowdID(4)]
	w.AwayActors[crowdID(0)].Away.Trip.Carries = 7
	delete(w.journeys.answered, crowdTrip(1))
	list := JourneyBody{Ask: "a", Here: true, Trips: []string{"", "x", neverHere}}
	for i := range 6 {
		list.Trips = append(list.Trips, crowdTrip(i))
	}
	list.Trips = append(list.Trips, crowdTrip(0)) // twice
	body, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	c.letters = nil
	c.salem.do(HearJourney(beverlyID, journeyLease, body, c.now))
	var got JourneyBody
	if len(c.letters) != 1 {
		t.Fatalf("%d answers", len(c.letters))
	}
	if err := json.Unmarshal(c.letters[0].body, &got); err != nil {
		t.Fatal(err)
	}
	if got.May != "ccc"+"ynnccn"+"y" || fmt.Sprint(got.Heard) != "[0 0 0 7 1 5 0 0 0 7]" {
		t.Errorf("Salem says %q and %v", got.May, got.Heard)
	}
	if _, ok := w.journeys.answered[crowdTrip(1)]; ok {
		t.Error("a man who is called home counts as somebody with a lease")
	}
}

// BringBackForTest is BringBack with the answer that do wants.
func BringBackForTest(id ActorID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		_, err := BringBack(id, now).Fn(w)
		return JourneyStep{}, err
	}}
}

func TestSomeAreCalledHome(t *testing.T) {
	const n = 600
	start := func(t *testing.T) *crowd {
		c := newCrowd(t, n)
		c.pass(5 * time.Minute)
		for _, i := range []int{0, 299, n - 1} {
			c.salem.do(BringBackForTest(crowdID(i), c.now))
		}
		return c
	}
	t.Run("N8", func(t *testing.T) {
		c := start(t)
		c.pass(7 * time.Minute) // nobody can walk here, so they go after 5
		c.are("then", n-3, 0, 3, 3)
		c.pass(time.Hour)
		c.are("later", n-3, 0, 3, 3)
	})
	t.Run("N8b and Beverly does not listen", func(t *testing.T) {
		c := start(t)
		c.lose = func(_ string, m JourneyMessage) bool { return m.Kind == journeyRecall }
		c.pass(8 * time.Minute)
		c.are("while their last lease is good", n, 0, 0, 0)
		c.pass(3 * time.Minute)
		c.are("when it is over", n-3, 3, 0, 0)
		c.pass(5 * time.Minute)
		c.are("when it is over at home too", n-3, 0, 3, 3)
	})
}

func TestGoodsOfAList(t *testing.T) {
	coins := func(c *crowd, i, want int) {
		c.t.Helper()
		if got := c.salem.w.AwayActors[crowdID(i)].Away.Coins; got != want {
			c.t.Fatalf("Salem thinks that he has %d coins, want %d", got, want)
		}
	}
	start := func(t *testing.T) *crowd {
		c := newCrowd(t, 5)
		c.pass(3 * time.Minute)
		c.said = map[string]int{}
		return c
	}
	t.Run("only what is new goes over, in one message", func(t *testing.T) {
		c := start(t)
		c.pass(10 * time.Minute)
		if c.said[journeyCarries] != 0 {
			t.Fatalf("goods that are known are said %d times", c.said[journeyCarries])
		}
		c.guest(1).Coins, c.guest(3).Coins = 31, 33
		c.guest(3).Goods = GoodsOf(map[ItemKind]int{"ale": 2})
		c.pass(10 * time.Minute)
		coins(c, 1, 31)
		coins(c, 3, 33)
		coins(c, 2, 40)
		if c.said[journeyCarries] != 1 {
			t.Errorf("they are said %d times", c.said[journeyCarries])
		}
		if pack := c.salem.w.AwayActors[crowdID(3)].Away.Pack; len(pack) != 1 || pack[0].Kind != "ale" || pack[0].Qty != 2 {
			t.Errorf("his pack: %+v", pack)
		}
	})
	t.Run("N12 they are lost", func(t *testing.T) {
		c := start(t)
		c.lose = func(_ string, m JourneyMessage) bool { return m.Kind == journeyCarries }
		c.guest(1).Coins = 31
		c.pass(3 * time.Minute)
		coins(c, 1, 40)
		c.lose = nil
		c.pass(time.Minute + 2*JourneyTick)
		coins(c, 1, 31)
	})
	t.Run("N13 Salem dies before it has saved them", func(t *testing.T) {
		c := start(t)
		c.salem.noSaves = true
		c.guest(1).Coins = 31
		c.pass(3 * time.Minute)
		coins(c, 1, 31)
		c.salem.crash()
		coins(c, 1, 40)
		c.pass(3 * JourneyTick)
		coins(c, 1, 31)
	})
	t.Run("X7 an older word", func(t *testing.T) {
		c := start(t)
		c.guest(1).Coins = 31
		c.pass(time.Minute)
		at := c.salem.w.AwayActors[crowdID(1)].Away.Trip.Carries
		for _, n := range []int64{at, at - 1, -1} {
			body := fmt.Sprintf(`{"goods":[{"trip":%q,"carries":%d,"coins":99}]}`, crowdTrip(1), n)
			c.salem.do(HearJourney(beverlyID, journeyCarries, []byte(body), c.now))
			coins(c, 1, 31)
		}
	})
	t.Run("X8 Beverly starts again, and counts on", func(t *testing.T) {
		c := start(t)
		for range 3 {
			c.guest(1).Coins--
			c.pass(time.Minute)
		}
		c.beverly.crash()
		c.pass(time.Minute)
		c.guest(1).Coins = 20
		c.pass(time.Minute)
		coins(c, 1, 20)
	})
	t.Run("a full message and a new one", func(t *testing.T) {
		var step JourneyStep
		goods := make([]TripGoods, 1300)
		for i := range goods {
			goods[i] = TripGoods{Trip: crowdTrip(i), Carries: 1}
		}
		goods[1200].Pack = []JourneyGoods{{Kind: ItemKind(strings.Repeat("k", 2*goodsInMessage)), Qty: 1}}
		sayGoods(salemID, goods, goodsAtOnce, &step)
		var lines []int
		var trips []string
		for _, m := range step.Say {
			lines = append(lines, len(m.Body.Goods))
			for _, g := range m.Body.Goods {
				trips = append(trips, g.Trip)
			}
		}
		if fmt.Sprint(lines) != "[500 500 200 1 99]" || len(slices.Compact(trips)) != len(goods) {
			t.Errorf("messages with %v lines, %d in all", lines, len(trips))
		}
		if n := sayGoods(salemID, goods, 2, &JourneyStep{}); n != 2 {
			t.Errorf("%d messages, and there is room for 2", n)
		}
	})
}

func TestARestartWithMany(t *testing.T) {
	const n = 1100
	t.Run("N14 of Salem", func(t *testing.T) {
		c := newCrowd(t, n)
		c.pass(5 * time.Minute)
		c.said = map[string]int{}
		c.salem.crash()
		c.pass(20 * time.Minute)
		c.are("then", n, 0, 0, 0)
		if c.said[journeyGuest] > 2*singlesAtOnceToVillage {
			t.Errorf("%d people are announced who are in Beverly's list", c.said[journeyGuest])
		}
	})
	t.Run("N14b the list comes before the first tick of Salem", func(t *testing.T) {
		c := newCrowd(t, n)
		c.pass(5 * time.Minute)
		for range 3 { // the road, again and again
			c.said = map[string]int{}
			c.roads()
			c.beverly.do(TendJourneys(c.now))
			c.deliver()
			c.pass(time.Minute)
			if c.said[journeyGuest] != 0 {
				t.Fatalf("%d people are announced who are in Beverly's list", c.said[journeyGuest])
			}
		}
	})
	t.Run("N15 of Beverly", func(t *testing.T) {
		c := newCrowd(t, n)
		c.pass(5 * time.Minute)
		c.beverly.crash()
		c.are("at the start", 0, n, 0, 0)
		c.pass(2 * JourneyTick)
		c.are("then", n, 0, 0, 0)
	})
	t.Run("R2 of Beverly, and they are home", func(t *testing.T) {
		c := newCrowd(t, n)
		c.pass(time.Minute)
		c.beverly.crash()
		clear(c.salem.w.AwayActors)
		c.salem.w.journeys.saved = map[ActorID]*Actor{}
		c.pass(2 * JourneyTick)
		c.are("then", 0, 0, n, 0)
	})
	t.Run("N16 Beverly does not know them", func(t *testing.T) {
		c := newCrowd(t, 45)
		clear(c.beverly.w.Actors)
		c.beverly.w.journeys.saved = map[ActorID]*Actor{}
		var each []int
		names := map[string]int{}
		for range 9 { // Beverly hears none of it
			c.now = c.now.Add(JourneyTick)
			res, err := TendJourneys(c.now).Fn(c.salem.w)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, m := range res.(JourneyStep).Say {
				if m.Kind == journeyGuest {
					n++
					names[m.Body.Name]++
				}
			}
			each = append(each, n)
		}
		if fmt.Sprint(each) != "[10 10 10 10 10 10 10 10 10]" || len(names) != 45 {
			t.Errorf("announced in each tick: %v, %d people of 45", each, len(names))
		}
	})
}

// N17: Beverly has guests of 100 villages, and all roads open in the same moment.
func TestListsForManyVillages(t *testing.T) {
	c := newCrowd(t, 0)
	w := c.beverly.w
	var roads []VillageRoad
	for i := range 100 {
		id := fmt.Sprintf("66666666-6666-4666-8666-%012d", i)
		roads = append(roads, VillageRoad{VillageID: id, Name: "V" + crowdName(i), Open: true, Session: "1"})
		guest := ActorID(fmt.Sprintf("77777777-7777-5777-8777-%012d", i))
		w.Actors[guest] = &Actor{ID: guest, DisplayName: crowdName(i), Kind: KindNPCShared, Needs: map[NeedKey]int{},
			Guest: &GuestMark{VillageID: id, VillageName: "V" + crowdName(i), HomeActorID: crowdID(i), Trip: crowdTrip(i), Visit: GuestVisit{Since: c.now}}}
	}
	w.loadJourneys()
	w.SetVillageRoads(roads, true)
	asked := map[string]int{}
	for tick := range 12 { // nobody answers
		c.now = c.now.Add(JourneyTick)
		res, err := TendJourneys(c.now).Fn(w)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, m := range res.(JourneyStep).Say {
			if m.Kind == journeyLease {
				n++
				asked[m.To]++
			}
		}
		if n > 20 {
			t.Fatalf("tick %d: %d lists", tick, n)
		}
		if tick == 4 && len(asked) != 100 {
			t.Fatalf("after 25 seconds %d villages of 100 are asked", len(asked))
		}
	}
	if least := slices.Min(slices.Collect(maps.Values(asked))); least < 2 { // each 25 seconds, and a lease has ten minutes
		t.Errorf("in a minute one village is asked only %d times", least)
	}
}

func TestAFloodOfLists(t *testing.T) {
	c := newCrowd(t, 1)
	c.pass(time.Minute)
	w := c.salem.w
	answers := func(from, kind, body string, n int) int {
		t.Helper()
		said := 0
		for range n {
			res, err := HearJourney(from, kind, []byte(body), c.now).Fn(w)
			if err != nil {
				t.Fatal(err)
			}
			said += len(res.(JourneyStep).Say)
		}
		return said
	}
	const lynn = "33333333-3333-4333-8333-333333333333"
	w.SetVillageRoads([]VillageRoad{{VillageID: beverlyID, Name: "Beverly", Open: true, Session: "1"}, {VillageID: lynn, Name: "Lynn", Open: true, Session: "2"}}, true)
	list := `{"ask":"a","here":true,"trips":["` + crowdTrip(0) + `"]}`
	c.now = c.now.Add(2 * time.Minute)
	// N18b: what is said of single persons has a count of its own.
	if n := answers(beverlyID, journeyBack, `{"trip":"`+crowdTrip(9)+`"}`, 1000); n != answersPerMinute {
		t.Errorf("%d answers of 1000", n)
	}
	if n := answers(beverlyID, journeyLease, list, 1000); n != listsPerMinute {
		t.Errorf("N18: %d lists are answered", n)
	}
	// Goods count with the lists: they have no answer, so nothing else would stop them.
	answers(beverlyID, journeyCarries, `{"goods":[{"trip":"`+crowdTrip(0)+`","carries":99,"coins":1}]}`, 1)
	if got := w.AwayActors[crowdID(0)].Away.Coins; got != 40 {
		t.Error("goods are taken over the limit")
	}
	if n := answers(lynn, journeyLease, list, 1); n != 1 {
		t.Error("another village gets no answer")
	}
	c.now = c.now.Add(time.Minute)
	if n := answers(beverlyID, journeyLease, list, 1); n != 1 {
		t.Error("no answer in the next minute")
	}
	// A list without "here" that has more than one line is a list too.
	two := `{"ask":"a","trips":["x","` + crowdTrip(0) + `"]}`
	if n := answers(beverlyID, journeyLease, two, 1000); n != listsPerMinute-1 {
		t.Errorf("%d lists without here are answered", n)
	}
}

func TestReadLists(t *testing.T) {
	lines := func(n int, line string) string {
		return "[" + strings.TrimSuffix(strings.Repeat(line+",", n), ",") + "]"
	}
	for what, tc := range map[string]struct {
		kind, body string
		good       bool
	}{
		"a long list":           {journeyLease, `{"ask":"a","trips":` + lines(maxLinesHeard, `"x"`) + `}`, true},
		"one that is too long":  {journeyLease, `{"ask":"a","trips":` + lines(maxLinesHeard+1, `"x"`) + `}`, false},
		"a trip too long":       {journeyLease, `{"ask":"a","trips":["` + strings.Repeat("x", 5000) + `"]}`, false},
		"too many letters":      {journeyLeased, `{"ask":"a","may":"` + strings.Repeat("y", maxLinesHeard+1) + `"}`, false},
		"too many numbers":      {journeyLeased, `{"ask":"a","heard":` + lines(maxLinesHeard+1, "1") + `}`, false},
		"too many with goods":   {journeyCarries, `{"goods":` + lines(maxLinesHeard+1, `{}`) + `}`, false},
		"goods of a long trip":  {journeyCarries, `{"goods":[{"trip":"` + strings.Repeat("x", 5000) + `"}]}`, false},
		"a number that is none": {journeyLeased, `{"ask":"a","heard":[1.5]}`, false},
	} {
		if _, err := ReadJourney(tc.kind, []byte(tc.body)); (err == nil) != tc.good {
			t.Errorf("%s: %v", what, err)
		}
	}
	b, err := ReadJourney(journeyCarries, []byte(`{"goods":[{"trip":"x","pack":`+lines(maxPackRead+5, `{"kind":"ale","qty":1,"worn":[1,2,3]}`)+`}]}`))
	if err != nil || len(b.Goods[0].Pack) != maxPackRead || len(b.Goods[0].Pack[0].Worn) != 1 {
		t.Errorf("a pack in goods is not cut: %v, %d", err, len(b.Goods[0].Pack))
	}
	all := `{"trip":"x","ask":"a","trips":["x"],"may":"y","heard":[1],"goods":[{"trip":"x"}]}`
	for kind, want := range map[string]string{journeyLease: "1 0 0 0", journeyLeased: "0 1 1 0", journeyCarries: "0 0 0 1", journeyGuest: "0 0 0 0"} {
		b, err := ReadJourney(kind, []byte(all))
		if got := fmt.Sprint(len(b.Trips), " ", len(b.May), " ", len(b.Heard), " ", len(b.Goods)); err != nil || got != want {
			t.Errorf("a %s keeps %q, want %q: %v", kind, got, want, err)
		}
	}
}

// N19: each of the two villages has guests of the other one, and the trips have the same ids.
func TestListsInBothDirections(t *testing.T) {
	c := newCrowd(t, 0)
	c.travel(c.salem, 0, 30)
	c.travel(c.beverly, 0, 40)
	for _, v := range []*crowdVillage{c.salem, c.beverly} {
		v.saved = v.w.BuildCheckpointSnapshot()
		v.w.loadJourneys()
	}
	is := func(when string, inBeverly, inSalem int) {
		t.Helper()
		if a, b := len(c.beverly.w.Actors), len(c.salem.w.Actors); a != inBeverly || b != inSalem {
			t.Fatalf("%s: %d are in Beverly and %d in Salem, want %d and %d", when, a, b, inBeverly, inSalem)
		}
	}
	pass := func(d time.Duration) { // nobodyTwice looks at one direction only
		for ; d > 0; d -= JourneyTick {
			c.now = c.now.Add(JourneyTick)
			c.tick()
		}
	}
	pass(20 * time.Minute)
	is("after some time", 30, 40)
	// Salem calls one of its people home, who has the same trip id as a man of Beverly.
	c.salem.do(BringBackForTest(crowdID(3), c.now))
	c.lose = func(_ string, m JourneyMessage) bool { return m.Kind == journeyRecall }
	pass(12 * time.Minute)
	is("when his lease is over", 29, 40)
}

// Many villages whose roads open again and again do not push out one whose road stays open.
func TestAListIsNotPushedOut(t *testing.T) {
	c := newCrowd(t, 0)
	w := c.beverly.w
	const many = 40
	village := func(i int) string { return fmt.Sprintf("66666666-6666-4666-8666-%012d", i) }
	for i := range many {
		for k := range 1 + max(0, i%4-2)*linesInList { // some need two pieces
			guest := ActorID(fmt.Sprintf("77777777-7777-5777-8%03d-%012d", i, k))
			w.Actors[guest] = &Actor{ID: guest, DisplayName: "V", Kind: KindNPCShared, Needs: map[NeedKey]int{},
				Guest: &GuestMark{VillageID: village(i), VillageName: "V", HomeActorID: crowdID(k), Trip: crowdTrip(i*1000 + k), Visit: GuestVisit{Since: c.now}}}
		}
	}
	w.loadJourneys()
	last := map[string]int{}
	for tick := range 30 {
		var roads []VillageRoad
		for i := range many {
			session := "steady"
			if i > 0 {
				session = fmt.Sprint(tick)
			}
			roads = append(roads, VillageRoad{VillageID: village(i), Name: "V" + crowdName(i), Open: true, Session: session})
		}
		w.SetVillageRoads(roads, true)
		c.now = c.now.Add(JourneyTick)
		res, err := TendJourneys(c.now).Fn(w)
		if err != nil {
			t.Fatal(err)
		}
		lists := 0
		for _, m := range res.(JourneyStep).Say {
			if m.Kind == journeyLease {
				lists++
				last[m.To] = tick
			}
		}
		if lists > listsAtOnce || lists < listsAtOnce-1 {
			t.Fatalf("tick %d: %d lists", tick, lists)
		}
		for i := range many {
			if at, ok := last[village(i)]; tick >= 6 && (!ok || tick-at > 6) {
				t.Fatalf("village %d waits since tick %d of %d", i, at, tick)
			}
		}
	}
}

// Goods for very many villages leave room for the lists in the link.
func TestGoodsLeaveRoom(t *testing.T) {
	c := newCrowd(t, 0)
	w := c.beverly.w
	var roads []VillageRoad
	for i := range 100 {
		id := fmt.Sprintf("66666666-6666-4666-8666-%012d", i)
		roads = append(roads, VillageRoad{VillageID: id, Name: "V" + crowdName(i), Open: true, Session: "1"})
		guest := ActorID(fmt.Sprintf("77777777-7777-5777-8777-%012d", i))
		w.Actors[guest] = &Actor{ID: guest, DisplayName: crowdName(i), Kind: KindNPCShared, Needs: map[NeedKey]int{},
			Guest: &GuestMark{VillageID: id, VillageName: "V" + crowdName(i), HomeActorID: crowdID(i), Trip: crowdTrip(i), Visit: GuestVisit{Since: c.now}}}
	}
	w.loadJourneys()
	w.SetVillageRoads(roads, true)
	w.journeysNow(c.now)
	for _, a := range w.Actors {
		w.journeys.numbers[a.guestKey()] = 0
		w.journeys.leases[a.guestKey()] = c.now
	}
	heard := map[string]bool{}
	for range 40 { // each list is answered, and says what was heard
		c.now = c.now.Add(JourneyTick)
		res, err := JourneysSaved(w.BuildCheckpointSnapshot(), c.now).Fn(w)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(res.(JourneyStep).Say); n > 60 {
			t.Fatalf("%d messages at once", n)
		}
		for say := res.(JourneyStep).Say; len(say) > 0; say = say[1:] {
			m := say[0]
			switch m.Kind {
			case journeyCarries:
				heard[m.To] = true
			case journeyLease:
				n := int64(0)
				if heard[m.To] {
					n = 1
				}
				var step JourneyStep
				w.hostHearsAnswer(m.To, JourneyBody{Ask: m.Body.Ask, May: "y", Heard: []int64{n}}, c.now, &step)
				say = append(say, step.Say...)
			}
		}
	}
	if len(heard) != 100 {
		t.Errorf("the goods of %d guests of 100 are told", len(heard))
	}
}

// One message to a village waits no longer because others have many.
func TestSinglesTakeTurns(t *testing.T) {
	c := newCrowd(t, 0)
	w := c.beverly.w
	w.journeysNow(c.now)
	village := func(i int) string { return fmt.Sprintf("66666666-6666-4666-8666-%012d", i) }
	last, longest := 0, 0
	for tick := range 60 {
		c.now = c.now.Add(JourneyTick)
		var all []single
		for i := range 16 {
			for k := range 20 {
				all = append(all, single{saying{journeyLease, tripKey{village(i), crowdTrip(k)}}, func() {}})
			}
		}
		said := false
		all = append(all, single{saying{journeyBack, tripKey{village(99), crowdTrip(0)}}, func() { said = true }})
		if w.saySingles(all, c.now); said {
			longest, last = max(longest, tick-last), tick
		}
	}
	if longest != 3 || last < 56 {
		t.Errorf("the one message is said each %d ticks, want 3 (15 seconds). The last time was tick %d", longest, last)
	}
}
