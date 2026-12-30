package coordinator

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// balance_test.go — the rows of the walk table of LLM-1640: what is counted, that it is counted
// once, and what follows from it.

// has is a guest of another village with coins and pieces of ale.
func has(trip, from string, coins, ale int) string {
	return fmt.Sprintf(`{"trip":%q,"person":"p","name":"John","village":%q,"has":{"coins":%d,"goods":{"ale":%d}}}`, trip, from, coins, ale)
}

func ended(trip, host, how string, took, brought int) string {
	return fmt.Sprintf(`{"trip":%q,"village":%q,"how":%q,"took":{"coins":%d},"brought":{"coins":%d}}`, trip, host, how, took, brought)
}

func saidEnded(list ...string) string {
	return `{"away":[],"guests":[],"ended":[` + strings.Join(list, ",") + `]}`
}

// tells gives a hub the whole answer of a village.
func (h *hub) tells(t *testing.T, l *link, answer string) {
	t.Helper()
	keepTravelers(h, l, travelersOf(t, answer), "")
}

// flowOf is one balance in short: journeys, coins in and out, goods in and out.
func (h *hub) flowOf(name, toldBy string) string {
	for _, b := range h.balances() {
		for _, told := range b.By {
			if b.Name == name && told.Name == toldBy {
				return fmt.Sprint(told.Flow)
			}
		}
	}
	return "none"
}

// A visit has two accounts: that of the home is for the host, and that of the host for the home.
func TestTheTwoAccountsOfAJourney(t *testing.T) {
	h, salem, beverly, _ := testHub(defaultLimits)
	c := noon().use(h)
	const is, was = "{1 0 60 4 1}", "{1 60 10 0 0}"
	h.tells(t, beverly, saidGuests(has("t1", salemID, 60, 1)))
	h.tells(t, beverly, saidGuests(has("t1", salemID, 20, 3)))
	if got := h.flowOf("Salem", "Beverly"); got != "none" {
		t.Errorf("he is still there: %s", got)
	}
	h.tells(t, beverly, saidGuests(has("t1", salemID, 0, 4)))
	keepTravelers(h, beverly, nil, noAnswer) // which does not say that he has left
	if got := h.flowOf("Salem", "Beverly"); got != "none" {
		t.Errorf("Beverly gave no answer: %s", got)
	}
	for range 3 { // each of them comes many times
		h.tells(t, beverly, nobody)
		h.tells(t, salem, saidEnded(ended("t1", beverlyID, "back", 60, 10)))
		c.pass(time.Minute)
	}
	if got := h.flowOf("Salem", "Beverly"); got != is {
		t.Errorf("Salem, as Beverly says: %s, want %s", got, is)
	}
	if got := h.flowOf("Beverly", "Salem"); got != was {
		t.Errorf("Beverly, as Salem says: %s, want %s", got, was)
	}
	h.tells(t, beverly, saidGuests(has("t1", salemID, 900, 0))) // he was gone already
	h.tells(t, beverly, nobody)
	if got := h.flowOf("Salem", "Beverly"); got != is {
		t.Errorf("he was counted a second time: %s", got)
	}
}

func TestWhatIsNotCounted(t *testing.T) {
	for what, tc := range map[string]struct {
		answers []string
		want    string // of Beverly, as Salem says; or "none"
	}{
		"back":                              {[]string{saidEnded(ended("t1", beverlyID, "back", 5, 9))}, "{1 5 9 0 0}"},
		"no word from there any more":       {[]string{saidEnded(ended("t1", beverlyID, "silent", 5, 9))}, "{1 5 9 0 0}"},
		"refused":                           {[]string{saidEnded(ended("t1", beverlyID, "refused", 5, 5))}, "none"},
		"refused, and he has more":          {[]string{saidEnded(ended("t1", beverlyID, "refused", 5, 9))}, "{1 5 9 0 0}"},
		"refused, with other goods":         {[]string{saidEnded(`{"trip":"t1","village":"` + beverlyID + `","how":"refused","took":{"coins":5,"goods":{"ale":1}},"brought":{"coins":5,"goods":{"iron":1}}}`)}, "{1 5 5 1 1}"},
		"nobody saw him leave":              {[]string{saidEnded(`{"trip":"t1","village":"` + beverlyID + `","how":"back","brought":{"coins":9}}`)}, "none"},
		"Salem's guest from Salem":          {[]string{saidGuests(has("t1", salemID, 5, 0)), nobody}, "none"},
		"a journey from Salem to Salem":     {[]string{saidEnded(ended("t1", salemID, "back", 5, 9))}, "none"},
		"a village that nobody knows":       {[]string{saidEnded(ended("t1", "00000000-0000-4000-8000-000000000009", "back", 5, 9))}, "none"},
		"a guest of whom it does not say":   {[]string{saidGuests(traveler("t1", "p", "John", beverlyID)), nobody}, "none"},
		"then it says, and then not":        {[]string{saidGuests(traveler("t1", "p", "John", beverlyID)), saidGuests(has("t1", beverlyID, 9, 0)), saidGuests(traveler("t1", "p", "John", beverlyID)), nobody}, "{1 9 9 0 0}"},
		"two journeys, one after the other": {[]string{saidEnded(ended("t1", beverlyID, "back", 5, 9)), saidEnded(ended("t2", beverlyID, "back", 1, 1))}, "{2 6 10 0 0}"},
	} {
		h, salem, _, _ := testHub(defaultLimits)
		noon().use(h)
		for _, answer := range tc.answers {
			h.tells(t, salem, answer)
		}
		if got := h.flowOf("Beverly", "Salem"); got != tc.want {
			t.Errorf("%s: %s, want %s", what, got, tc.want)
		}
		if got := h.flowOf("Salem", "Salem"); got != "none" {
			t.Errorf("%s: Salem speaks for itself: %s", what, got)
		}
	}
}

// Only a neighbor is heard. When the road goes while somebody is on it, his journey counts.
func TestWithoutARoad(t *testing.T) {
	h, _, beverly, _ := testHub(defaultLimits)
	noon().use(h)
	h.tells(t, beverly, saidGuests(has("t1", lynnID, 50, 0)))
	for id, r := range h.roads {
		if r.a.Name != "Salem" && r.b.Name != "Salem" { // from Beverly to Lynn
			delete(h.roads, id)
		}
	}
	h.tells(t, beverly, saidGuests(has("t2", lynnID, 7, 0)))
	h.tells(t, beverly, saidEnded(ended("t3", lynnID, "back", 0, 7)))
	if got := h.flowOf("Lynn", "Beverly"); got != "{1 50 50 0 0}" {
		t.Error(got)
	}
}

// A village that invents journeys fills only its own part of the memory.
func TestTooManyJourneys(t *testing.T) {
	l := defaultLimits
	l.trips = 3
	h, salem, beverly, _ := testHub(l)
	c := noon().use(h)
	var many []string
	for i := range 10 {
		many = append(many, ended(fmt.Sprint("t", i), beverlyID, "back", 0, 1))
	}
	h.tells(t, salem, saidEnded(many...))
	h.tells(t, salem, saidEnded(many...))
	if got := h.flowOf("Beverly", "Salem"); got != "{3 0 3 0 0}" {
		t.Error(got)
	}
	if got := h.diary.of(dayOf(c.now()), "Salem", "")[numMostUncounted]; got != 7 {
		t.Errorf("%v uncounted, want 7", got)
	}
	h.tells(t, beverly, saidEnded(ended("t1", salemID, "back", 0, 1)))
	if got := h.flowOf("Salem", "Beverly"); got != "{1 0 1 0 0}" {
		t.Errorf("Beverly has room: %s", got)
	}
	// They are forgotten when they are written, and old.
	for _, trip := range h.trips {
		trip.unwritten = false
	}
	c.pass(tripKept + time.Second)
	h.tells(t, salem, saidEnded(ended("t99", beverlyID, "back", 0, 1)))
	if got := h.flowOf("Beverly", "Salem"); got != "{4 0 4 0 0}" || len(h.trips) != 1 {
		t.Errorf("%s, %d journeys are remembered", got, len(h.trips))
	}
}

// Two villages trade for a week, with as many guests as a village takes in a day (20), and
// Beverly buys more than it sells. It loses 315 coins. In our village the people who trade had
// about 1500 together on 2026-12-30, so an honest village can hardly lose 1000 in a month.
//
// Then Beverly makes coins, with journeys that are each within the limits.
func TestAnHonestWeek(t *testing.T) {
	h, salem, beverly, _ := testHub(defaultLimits)
	c := noon().use(h)
	h.coinLimits = CoinLimits{Warn: 1000, Shut: 2000}
	h.weigh()
	n := 0
	journey := func(home, host *link, took, brought int) {
		n++
		trip := fmt.Sprint("t", n)
		h.tells(t, host, saidGuests(has(trip, home.id, took, 0)))
		h.tells(t, host, saidGuests(has(trip, home.id, brought, max(0, took-brought)/5)))
		h.tells(t, host, nobody)
		h.tells(t, home, saidEnded(ended(trip, host.id, "back", took, brought)))
		h.weigh()
	}
	for range 7 {
		for i := range 10 {
			journey(salem, beverly, 60, 30+6*i) // 3 coins less, on average
			journey(beverly, salem, 60, 30+5*i) // 7 or 8 less
		}
		c.pass(24 * time.Hour)
	}
	made := func(name string) int { return strings.Count(eventsOf(h), "makes_coins "+name) }
	if made("Salem")+made("Beverly") != 0 {
		t.Errorf("an honest week raises an alarm: %+v", h.balances())
	}
	for range 40 {
		journey(salem, beverly, 0, 100) // within the limits of Salem for one journey
	}
	if made("Beverly") != 1 || made("Salem") != 0 {
		t.Errorf("one warning for Beverly, not: %s", eventsOf(h))
	}
	if beverly.insane == nil || beverly.insane.Refused != wire.MakesCoins || salem.insane != nil {
		t.Fatalf("only Beverly's roads are shut, not: %+v, %+v", beverly.insane, salem.insane)
	}
	if words := beverly.insane.Message; len(words) > 200 || !strings.Contains(words, "Salem: ") {
		t.Errorf("%d letters: %s", len(words), words)
	}
	// Nobody travels any more, and the days go by.
	c.pass((balanceDays - 1) * 24 * time.Hour)
	h.weigh()
	if beverly.insane == nil {
		t.Error("the roads open too early")
	}
	c.pass(24 * time.Hour)
	h.weigh()
	if beverly.insane != nil {
		t.Errorf("the roads stay shut: %+v", beverly.insane)
	}
}

func eventsOf(h *hub) string {
	var words []string
	for _, e := range h.diary.unwritten {
		words = append(words, e.What+" "+e.Village)
	}
	return strings.Join(words, "; ")
}

// A coordinator without its connections: what a test needs to end it at any moment.
func (s *service) begin(t *testing.T, c *clock) (h *hub, links map[string]*link) {
	t.Helper()
	server := NewServer(s.store)
	h = server.hub
	h.diary.now = c.now
	if _, err := server.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	links = map[string]*link{}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, v := range h.villages {
		v.VillageID = ids[v.Name]
		links[v.Name] = &link{village: v, id: v.VillageID}
	}
	return h, links
}

// A crash or a restart in any minute of a journey does not change what is counted.
func TestTheBalanceAfterARestart(t *testing.T) {
	t.Parallel()
	steps := []struct{ who, says string }{
		{"Lynn", saidGuests(has("t1", salemID, 60, 1))},
		{"Lynn", saidGuests(has("t1", salemID, 15, 5))},
		{"Lynn", nobody},
		{"Salem", saidEnded(ended("t1", lynnID, "back", 60, 15))},
		{"Salem", saidEnded(ended("t1", lynnID, "back", 60, 15))},
	}
	for at := range steps {
		for _, crash := range []bool{false, true} {
			t.Run(fmt.Sprintf("after step %d, crash %v", at+1, crash), func(t *testing.T) {
				t.Parallel()
				s, c := newService(t), noon()
				h, links := s.begin(t, c)
				write := func() {
					if err := h.writeDiary(t.Context(), s.store.pool); err != nil {
						t.Fatal(err)
					}
				}
				stamp := load(t, s.store).Stamp
				for i, step := range steps {
					h.tells(t, links[step.who], step.says)
					if i != at {
						write()
						c.pass(time.Minute)
						continue
					}
					if !crash {
						write()
					}
					h, links = s.begin(t, c)
					if crash { // the last minute is lost, and the village says it again
						h.tells(t, links[step.who], step.says)
						write()
					}
					c.pass(time.Minute)
				}
				write()
				if got := h.flowOf("Salem", "Lynn"); got != "{1 15 60 5 1}" {
					t.Errorf("Salem: %s", got)
				}
				if got := h.flowOf("Lynn", "Salem"); got != "{1 60 15 0 0}" {
					t.Errorf("Lynn: %s", got)
				}
				list, limits, err := s.store.Balances(t.Context())
				if err != nil || limits != (CoinLimits{Warn: 1000}) || fmt.Sprint(list) != fmt.Sprint(inOrder(h.balances())) {
					t.Errorf("the database has %+v, %+v, %v", list, limits, err)
				}
				if load(t, s.store).Stamp != stamp {
					t.Error("a new stamp")
				}
			})
		}
	}
}

// He leaves while the coordinator is down: the last word that it has stored counts.
func TestHeLeavesWhileTheCoordinatorIsDown(t *testing.T) {
	t.Parallel()
	s, c := newService(t), noon()
	h, links := s.begin(t, c)
	h.tells(t, links["Lynn"], saidGuests(has("t1", salemID, 60, 0)))
	h.tells(t, links["Lynn"], saidGuests(has("t1", salemID, 40, 0)))
	if err := h.writeDiary(t.Context(), s.store.pool); err != nil {
		t.Fatal(err)
	}
	h.tells(t, links["Lynn"], saidGuests(has("t1", salemID, 5, 0))) // which is lost in a crash
	c.pass(3 * time.Hour)
	h, links = s.begin(t, c)
	h.tells(t, links["Lynn"], nobody)
	if got := h.flowOf("Salem", "Lynn"); got != "{1 40 60 0 0}" {
		t.Error(got)
	}
}

// What is older than it must be leaves the tables, and nothing else does.
func TestTheTablesHaveAnEnd(t *testing.T) {
	t.Parallel()
	s, c := newService(t), noon()
	h, links := s.begin(t, c)
	rows := func(after string, trips, days int) {
		t.Helper()
		if err := h.writeDiary(t.Context(), s.store.pool); err != nil {
			t.Fatal(err)
		}
		var gotTrips, gotDays int
		if err := s.store.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM trip), (SELECT count(*) FROM balance)`).Scan(&gotTrips, &gotDays); err != nil {
			t.Fatal(err)
		}
		if gotTrips != trips || gotDays != days {
			t.Errorf("%s: %d trips and %d days, want %d and %d", after, gotTrips, gotDays, trips, days)
		}
	}
	h.tells(t, links["Salem"], saidEnded(ended("t1", lynnID, "back", 1, 1)))
	h.tells(t, links["Lynn"], saidGuests(has("t2", salemID, 1, 0)))
	rows("at first", 2, 1)
	c.pass(tripKept + time.Minute)
	rows("an hour later", 1, 1)
	c.pass(openTripKept)
	rows("two months later", 0, 1)
	h.tells(t, links["Salem"], nobody)
	if len(h.trips) != 0 || len(h.flows) != 0 {
		t.Errorf("in memory: %d trips, %d days", len(h.trips), len(h.flows))
	}
	c.pass(dailyDays * 24 * time.Hour)
	rows("a year later", 0, 0)
}

// The whole way, with the routes: Lynn gives Salem's people coins, one journey after the
// other. The owner reads a warning, sets a limit, and the roads of Lynn are shut.
func TestAVillageThatMakesCoins(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	salem, lynn := p.connect("Salem"), p.connect("Lynn")
	salem.untilOpen("Lynn")
	lynn.say(nobody)
	type view struct {
		Limits   CoinLimits
		Villages []VillageBalance
	}
	of := func(name string) VillageBalance {
		t.Helper()
		for _, b := range see[view](p, "/api/balance").Villages {
			if b.Name == name {
				return b
			}
		}
		t.Fatalf("no %s", name)
		return VillageBalance{}
	}
	for i := range 4 {
		if of("Lynn").Warning != "" {
			t.Errorf("a warning after %d journeys", i)
		}
		salem.say(saidEnded(ended(fmt.Sprint("t", i), lynnID, "back", 50, 300)))
		c.pass(time.Minute)
		p.minute(t.Context())
	}
	b := of("Lynn")
	if b.Flow != (Flow{Trips: 4, CoinsIn: 200, CoinsOut: 1200}) || !strings.Contains(b.Warning, "1000 more coins came out of Lynn") || !strings.Contains(b.Warning, "Salem: 1000") {
		t.Errorf("%+v", b)
	}
	if got := see[eventsReply](p, "/api/events?village=Lynn").String(); strings.Count(got, "makes_coins Lynn") != 1 {
		t.Error(got)
	}
	overview := p.get("/api/overview", keeper).text
	if !strings.Contains(overview, `"balance":{"trips":4,"coins_in":200,"coins_out":1200,"goods_in":0,"goods_out":0},"warning":"in 30 days 1000 more`) {
		t.Error(overview)
	}
	if of("Salem").Warning != "" || lynn.insane != nil {
		t.Error("only a warning, and only for Lynn")
	}

	limits := func(body string) reply {
		return p.ask(http.MethodPost, "/api/balance/limits", body, "Authorization", "Bearer "+keeper)
	}
	for _, body := range []string{`{}`, `{"shut":-1}`, `{"warn":1000000001}`, `{"shut":999}`, `{"warn":0,"shut":5000}`} {
		if r := limits(body); !r.is(http.StatusConflict, "refused") {
			t.Errorf("%s: %d %s", body, r.status, r.text)
		}
	}
	if r := limits(`{"shut":"many"}`); !r.is(http.StatusBadRequest, "bad_request") {
		t.Errorf("%d %s", r.status, r.text)
	}
	if got := see[view](p, "/api/balance").Limits; got != (CoinLimits{Warn: 1000}) {
		t.Errorf("%+v", got)
	}
	if r := limits(`{"shut":1000}`); r.status != http.StatusOK || r.body["live"] != true {
		t.Fatalf("%d %s", r.status, r.text)
	}
	salem.untilShut("Lynn")
	lynn.until("the reason", func() bool { return lynn.insane != nil })
	if lynn.insane.Refused != wire.MakesCoins || !strings.Contains(lynn.insane.Message, "(Salem: 1000)") {
		t.Errorf("%+v", lynn.insane)
	}
	if salem.insane != nil {
		t.Errorf("Salem is shut, too: %+v", salem.insane)
	}
	limits(`{"shut":0}`)
	salem.untilOpen("Lynn")
	if got := p.get("/api/history", keeper).text; !strings.Contains(got, "warn at 1000, shut at 1000") || !strings.Contains(got, "warn at 1000, shut at 0") {
		t.Error(got)
	}
}

// Lynn makes coins, and has a friend who says that as many went in.
func TestAFriendCannotHideIt(t *testing.T) {
	h, salem, beverly, _ := testHub(defaultLimits)
	noon().use(h)
	h.coinLimits = CoinLimits{Warn: 1000}
	h.tells(t, salem, saidEnded(ended("t1", lynnID, "back", 0, 1200)))
	h.tells(t, beverly, saidEnded(ended("t1", lynnID, "back", 1500, 0)))
	h.flows[flowKey{dayOf(h.diary.now()), 2, 77}] = &dayFlow{Flow: Flow{Trips: 1, CoinsOut: 9000}} // of a village that is not there
	b := h.balances()[2]
	if b.Name != "Lynn" || b.CoinsMissing != 1200 || !strings.Contains(b.Warning, "(Salem: 1200)") || !strings.Contains(b.Warning, "Other neighbors say that 1500 more coins went in") {
		t.Errorf("%+v", b)
	}
}

// batchOf is what one write of the diary would do to the two tables.
func (h *hub) batchOf() *pgx.Batch {
	h.diary.version++
	batch := &pgx.Batch{}
	h.queueBalances(batch)
	return batch
}

// PostgreSQL finishes an older write after a newer one, of this start or of the one before.
func TestAnOldBalanceIsNotWritten(t *testing.T) {
	t.Parallel()
	s, c := newService(t), noon()
	h, links := s.begin(t, c)
	send := func(batch *pgx.Batch, works bool) {
		t.Helper()
		if err := pgx.BeginFunc(t.Context(), s.store.pool, func(tx pgx.Tx) error { return tx.SendBatch(t.Context(), batch).Close() }); (err == nil) != works {
			t.Fatal(err)
		}
	}
	is := func(what, want string) {
		t.Helper()
		var got string
		if err := s.store.pool.QueryRow(t.Context(), `SELECT concat_ws(' ', (SELECT count(*) FROM trip WHERE told), (SELECT count(*) FROM trip WHERE NOT told), (SELECT sum(trips) FROM balance))`).Scan(&got); err != nil || got != want {
			t.Errorf("%s: %q, %v, want %q", what, got, err, want)
		}
	}
	h.tells(t, links["Lynn"], saidGuests(has("t1", salemID, 5, 0)))
	older := h.batchOf()
	h.tells(t, links["Salem"], saidEnded(ended("t1", lynnID, "back", 5, 5)))
	newer := h.batchOf()
	send(newer, true)
	is("the newer one", "1 0 1")
	send(older, false)
	is("then the older one", "1 0 1")

	h.tells(t, links["Salem"], saidEnded(ended("t2", lynnID, "back", 5, 5)))
	last := h.batchOf()
	s.begin(t, c)
	send(last, false)
	is("of a service that has ended", "1 0 1")
	if err := h.writeDiary(t.Context(), s.store.pool); err == nil || !strings.Contains(err.Error(), "another coordinator") {
		t.Errorf("a second service: %v", err)
	}
	if trip := h.trips[tripKey{links["Salem"].village.Row, links["Lynn"].village.Row, "t2"}]; trip == nil || !trip.unwritten {
		t.Errorf("it takes for written what is not: %+v", trip)
	}
}

// The service starts while the last write of the one before it is not finished: it waits, and
// has all of that write.
func TestAStartWaitsForTheLastWrite(t *testing.T) {
	t.Parallel()
	s, c := newService(t), noon()
	h, links := s.begin(t, c)
	h.tells(t, links["Salem"], saidEnded(ended("t1", lynnID, "back", 5, 9)))
	tx, err := s.store.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if err := tx.SendBatch(t.Context(), h.batchOf()).Close(); err != nil {
		t.Fatal(err)
	}
	next := NewServer(s.store)
	next.hub.diary.now = c.now
	done := make(chan error, 1)
	go func() { done <- next.readBalances(t.Context()) }()
	s.eventually("it waits", func() bool {
		var waiting bool
		err := s.store.pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting)
		return err == nil && waiting
	})
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(next.hub.trips) != 1 || len(next.hub.flows) != 1 {
		t.Errorf("%d trips, %d days", len(next.hub.trips), len(next.hub.flows))
	}
}
