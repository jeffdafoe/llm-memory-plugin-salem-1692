package coordinator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// watch_test.go — the rows of the walk tables of LLM-1604: questions, who travels, the last
// messages, the events and the daily numbers.

// clock is one that a test sets.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) pass(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// noon of today, so that the numbers are not older than what a read shows.
func noon() *clock { return &clock{t: time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)} }

// watched is a panel with a clock of its own, in which nothing happens by itself: the test
// calls minute. Nobody waits for less than patience.
func watched(t *testing.T) (*panel, *clock) {
	t.Helper()
	p, c := newPanel(t), noon()
	p.hub.diary.now = c.now
	p.hub.limits.every, p.hub.limits.answer, p.hub.limits.diary = time.Hour, patience, patience
	p.serve("127.0.0.1:0")
	return p, c
}

// use gives a hub of testHub this clock, and forgets what was written down with the real one.
func (c *clock) use(h *hub) *clock {
	h.diary = newDiary()
	h.diary.now = c.now
	h.pass()
	return c
}

func (v *fakeVillage) say(answer string) { v.says.Store(&answer) }

// asked is the id of the next question.
func (v *fakeVillage) asked() string {
	v.t.Helper()
	select {
	case q := <-v.asks:
		if q.Question != wire.AskTravelers {
			v.t.Errorf("%s was asked %+v", v.name, q)
		}
		return q.ID
	case <-time.After(patience):
		v.t.Fatalf("%s was not asked", v.name)
		return ""
	}
}

func traveler(trip, person, name, village string) string {
	return fmt.Sprintf(`{"trip":%q,"person":%q,"name":%q,"village":%q,"since":"2026-12-28T10:00:00Z"}`, trip, person, name, village)
}

func saidAway(list ...string) string { return `{"away":[` + strings.Join(list, ",") + `],"guests":[]}` }
func saidGuests(list ...string) string {
	return `{"away":[],"guests":[` + strings.Join(list, ",") + `]}`
}

const nobody = `{"away":[],"guests":[]}`

func saidHas(purse string) string {
	return `{"away":[],"guests":[{"trip":"t2","person":"p2","name":"John","village":"` + salemID + `","has":` + purse + `}]}`
}

type travelersReply struct {
	Journeys []Journey
	Villages []travelsView
}

func (r travelersReply) problem(name string) string {
	for _, v := range r.Villages {
		if v.Name == name {
			return v.Problem
		}
	}
	return "it is not in the list"
}

func see[T any](p *panel, path string) T {
	p.t.Helper()
	var seen T
	if r := p.get(path, keeper); r.status != http.StatusOK || json.Unmarshal([]byte(r.text), &seen) != nil {
		p.t.Errorf("%s: %d %s", path, r.status, r.text)
	}
	return seen
}

func inShort(list []Journey) string {
	var words []string
	for _, j := range list {
		word := fmt.Sprintf("%s %s: %s-%s", j.State, j.Name, j.From, j.To)
		if j.Fault {
			word += " FAULT"
		}
		words = append(words, word)
	}
	slices.Sort(words)
	return strings.Join(words, "; ")
}

// Each row of the table of the ticket, over real connections and the real route.
func TestWhoTravels(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	salem, beverly, lynn := p.connect("Salem"), p.connect("Beverly"), p.connect("Lynn")
	salem.say(saidAway(traveler("t1", "p1", "Josiah Thorne", beverlyID), traveler("t2", "p2", "John Ellis", beverlyID)))
	beverly.say(saidGuests(traveler("t1", "p1", "Josiah Thorne", salemID), traveler("t3", "p3", "Hannah Boggs", salemID)))
	lynn.say(nobody)
	want := "on_the_way John Ellis: Salem-Beverly; only_host Hannah Boggs: Salem-Beverly; there Josiah Thorne: Salem-Beverly"
	seen := see[travelersReply](p, "/api/travelers")
	if got := inShort(seen.Journeys); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	for _, j := range seen.Journeys {
		if j.Since.IsZero() || (j.State == stateThere) != j.DiffersSince.IsZero() {
			t.Errorf("%+v", j)
		}
	}
	for _, v := range seen.Villages {
		if v.Problem != "" || !v.AsOf.Equal(c.now()) {
			t.Errorf("%+v", v)
		}
	}
	c.pass(5 * time.Minute)
	seen = see[travelersReply](p, "/api/travelers")
	if len(seen.Journeys) != 3 {
		t.Fatalf("%+v", seen)
	}
	if got := inShort(seen.Journeys); got != "on_the_way John Ellis: Salem-Beverly FAULT; only_host Hannah Boggs: Salem-Beverly FAULT; there Josiah Thorne: Salem-Beverly" {
		t.Errorf("after five minutes: %s", got)
	}
	if !seen.Journeys[0].Fault || seen.Journeys[2].Fault {
		t.Errorf("the faults are not first: %+v", seen.Journeys)
	}

	// Row A12: a village goes away while it is asked. Nobody waits longer for it.
	beverly.says.Store(nil)
	for len(beverly.asks) > 0 {
		<-beverly.asks
	}
	done := make(chan travelersReply, 1)
	go func() { done <- see[travelersReply](p, "/api/travelers") }()
	beverly.asked()
	beverly.CloseNow()
	seen = <-done
	if got := inShort(seen.Journeys); got != "unknown Hannah Boggs: Salem-Beverly; unknown John Ellis: Salem-Beverly; unknown Josiah Thorne: Salem-Beverly" {
		t.Errorf("without Beverly: %s", got)
	}
	if got := seen.problem("Beverly"); got != "Beverly is not connected" {
		t.Error(got)
	}
	// It comes back and says the same. The time of the differences begins again.
	beverly = p.connect("Beverly")
	beverly.say(saidGuests(traveler("t3", "p3", "Hannah Boggs", salemID)))
	for _, j := range see[travelersReply](p, "/api/travelers").Journeys {
		if j.Fault || j.State == stateUnknown || !j.DiffersSince.Equal(c.now()) {
			t.Errorf("after the break: %+v", j)
		}
	}
}

// A connection that ends takes the time of a difference with it, also when nobody looked
// before the village was back.
func TestABreakThatNobodySaw(t *testing.T) {
	h, a, b, _ := testHub(defaultLimits)
	now := noon().use(h)
	keepTravelers(h, a, travelersOf(t, saidAway(traveler("t1", "p1", "John", beverlyID))), "")
	keepTravelers(h, b, travelersOf(t, nobody), "")
	h.journeys()
	now.pass(5 * time.Minute)
	v := b.village
	b.conn = closedConn(t)
	h.end(b, websocket.StatusNormalClosure, "test")
	v.link = &link{village: v, id: v.VillageID, wake: make(chan struct{}, 1), done: make(chan struct{})}
	keepTravelers(h, v.link, travelersOf(t, nobody), "")
	if got := inShort(h.journeys()); got != "on_the_way John: Salem-Beverly" {
		t.Error(got)
	}
}

func travelersOf(t *testing.T, answer string) any {
	t.Helper()
	said, ok := readTravelers(json.RawMessage(answer))
	if !ok {
		t.Fatalf("it is refused: %s", answer)
	}
	all, next, ok := joinTravelers(nil, said)
	if !ok || next != "" {
		t.Fatalf("it is not a whole answer: %s", answer)
	}
	return all
}

// Rows A2 to A7, A9 and A10: whatever a village answers, its link and the others go on, and
// what it said before stays.
func TestBadAnswers(t *testing.T) {
	t.Parallel()
	p, _ := watched(t)
	salem, lynn := p.connect("Salem"), p.connect("Lynn")
	salem.untilOpen("Lynn")
	salem.say(nobody)
	lynn.say(saidGuests(traveler("t1", "p1", "Josiah Thorne", salemID)))
	const before = "only_host Josiah Thorne: Salem-Lynn"
	if got := inShort(see[travelersReply](p, "/api/travelers").Journeys); got != before {
		t.Fatal(got)
	}
	lynn.asked()
	lynn.says.Store(nil)
	works := func(what string) {
		t.Helper()
		salem.send(salem.roads["Lynn"], `"on"`)
		lynn.getsMessage()
		lynn.send(lynn.roads["Salem"], `"back"`) // behind all that Lynn has sent before
		salem.getsMessage()
		if t.Failed() {
			t.Fatalf("after %s", what)
		}
	}
	ask := func() (id string, done chan travelersReply) {
		t.Helper()
		done = make(chan travelersReply, 1)
		go func() { done <- see[travelersReply](p, "/api/travelers") }()
		return lynn.asked(), done
	}
	good := traveler("t2", "p2", "John Ellis", salemID)
	for what, tc := range map[string]struct{ answer, problem string }{
		"no such question":       {`"problem":"unknown_question"`, "unknown_question"},
		"it cannot":              {`"problem":"failed"`, "failed"},
		"it is too big for it":   {`"problem":"too_big"`, "too_big"},
		"a problem of its own":   {`"problem":"<img src=x>"`, "nonsense"},
		"nothing":                {`"more":1`, "nonsense"},
		"null":                   {`"answer":null`, "nonsense"},
		"an empty answer":        {`"answer":{}`, "nonsense"},
		"one list":               {`"answer":{"guests":[]}`, "nonsense"},
		"a problem of 7":         {`"problem":7,"answer":` + nobody, "nonsense"},
		"a guest without a trip": {`"answer":` + saidGuests(traveler("", "p2", "John", salemID)), "nonsense"},
		"a guest from nowhere":   {`"answer":` + saidGuests(traveler("t2", "p2", "John", "")), "nonsense"},
		"a word":                 {`"answer":"nobody"`, "nonsense"},
		"another shape":          {`"answer":{"away":7}`, "nonsense"},
		"no name":                {`"answer":` + saidGuests(traveler("t2", "p2", "", salemID)), "nonsense"},
		"a long name":            {`"answer":` + saidGuests(traveler("t2", "p2", strings.Repeat("x", 101), salemID)), "nonsense"},
		"a bad trip":             {`"answer":` + saidGuests(traveler("t 2", "p2", "John", salemID)), "nonsense"},
		"no person":              {`"answer":` + saidGuests(traveler("t2", "", "John", salemID)), "nonsense"},
		"a bad village":          {`"answer":` + saidGuests(traveler("t2", "p2", "John", "Salem")), "nonsense"},
		"one journey, two times": {`"answer":` + saidGuests(good, good), "nonsense"},
		"256 KiB and more":       {`"answer":` + saidGuests(traveler("t2", "p2", strings.Repeat("x", 257<<10), salemID)), "too_much"},
		"coins below zero":       {`"answer":` + saidHas(`{"coins":-1}`), "nonsense"},
		"too many coins":         {`"answer":` + saidHas(`{"coins":99999999999}`), "nonsense"},
		"goods below zero":       {`"answer":` + saidHas(`{"coins":1,"goods":{"ale":-1}}`), "nonsense"},
		"a kind that is a book":  {`"answer":` + saidHas(`{"coins":1,"goods":{"`+strings.Repeat("x", 61)+`":1}}`), "nonsense"},
		"an end without a trip":  {`"answer":{"away":[],"guests":[],"ended":[{"village":"` + salemID + `","how":"back"}]}`, "nonsense"},
		"an end of its own":      {`"answer":{"away":[],"guests":[],"ended":[{"trip":"t1","village":"` + salemID + `","how":"eaten"}]}`, "nonsense"},
		"a next with a space":    {`"answer":{"away":[],"guests":[],"next":"a b"}`, "nonsense"},
	} {
		id, done := ask()
		if err := lynn.write(`{"type":"answer","id":"` + id + `",` + tc.answer + `}`); err != nil {
			t.Fatal(err)
		}
		seen := <-done
		if got := seen.problem("Lynn"); got != "Lynn gave no good answer ("+tc.problem+")" {
			t.Errorf("%s: %q", what, got)
		}
		if got := inShort(seen.Journeys); got != "unknown Josiah Thorne: Salem-Lynn" {
			t.Errorf("%s: %s", what, got)
		}
		works(what)
	}

	// To another question, with an id of no shape, and what nobody asked. Then the right one,
	// and a second one for it.
	id, done := ask()
	for _, frame := range []string{answerTo("another", saidGuests(good)), `{"type":"answer","id":7,"answer":{}}`, `{"type":"answer"}`} {
		if err := lynn.write(frame); err != nil {
			t.Fatal(err)
		}
	}
	works("answers to no question")
	select {
	case seen := <-done:
		t.Fatalf("an answer to no question was taken: %+v", seen)
	default:
	}
	for _, said := range []string{nobody, saidGuests(good)} {
		if err := lynn.write(answerTo(id, said)); err != nil {
			t.Fatal(err)
		}
	}
	if seen := <-done; len(seen.Journeys) != 0 || seen.problem("Lynn") != "" {
		t.Errorf("the right answer: %+v", seen)
	}
	works("a second answer")
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()
	for _, v := range p.hub.villages {
		if n := len(v.travels.guests); n != 0 {
			t.Errorf("the second answer was taken: %d guests", n)
		}
	}
}

// Rows A1, A2, A8 and A15: a village that is not sane and does not answer, or late.
func TestAVillageThatDoesNotAnswer(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	p.hub.limits.every, p.hub.limits.answer = time.Hour, 20*time.Millisecond
	p.serve("127.0.0.1:0")
	salem := p.connect("Salem")
	if err := salem.write(`{"type":"report","report":{"name":"Salem","failed_saves":3}}`); err != nil {
		t.Fatal(err)
	}
	salem.until("the reason", func() bool { return salem.insane != nil })
	const want = "Salem gave no good answer (no_answer)"
	if got := see[travelersReply](p, "/api/travelers").problem("Salem"); got != want {
		t.Fatal(got)
	}
	if err := salem.write(answerTo(salem.asked(), nobody)); err != nil {
		t.Fatal(err)
	}
	// This report comes behind the answer. So when it is there, the answer was looked at.
	if err := salem.write(`{"type":"report","report":{"name":"Salem"}}`); err != nil {
		t.Fatal(err)
	}
	salem.until("it is sane", func() bool { return salem.insane == nil })
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()
	for _, v := range p.hub.villages {
		if v.Name == "Salem" && (!v.travels.at.IsZero() || p.hub.notAsked(v) != want) {
			t.Errorf("a late answer was taken: %+v", v.travels)
		}
	}
}

// Rows A11, A13 and A14, without a connection.
func TestOneQuestionAtATime(t *testing.T) {
	// The question ends by itself, also when nobody waits for it and nobody reads it.
	l := defaultLimits
	l.answer = time.Millisecond
	h, a, _, _ := testHub(l)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	open := func() (n int) {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(a.questions) + len(a.asked)
	}
	h.ask(gone, a.village, askTravelers)
	for end := time.Now().Add(patience); open() > 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the question does not end")
		}
	}

	l.answer = time.Hour
	h, a, b, _ := testHub(l)
	h.sendTest(b, a, "a message that came first")
	for range 3 { // three who ask and go away again
		h.ask(gone, a.village, askTravelers)
	}
	if len(a.questions) != 1 || len(a.asked) != 1 {
		t.Fatalf("%d questions wait, %d are open", len(a.questions), len(a.asked))
	}
	first := a.asked[wire.AskTravelers]
	if q, is := h.next(a).(wire.Question); !is || q.ID != first.id {
		t.Errorf("the next frame is not the question: %+v", q)
	}
	waited := make(chan struct{})
	go func() { h.ask(t.Context(), a.village, askTravelers); close(waited) }()
	h.conclude(a, first, nil, noAnswer)
	for over := false; !over; {
		select {
		case <-waited: // it waited for the same one
			over = true
		case <-time.After(time.Millisecond): // or it came later, and asked again
			h.mu.Lock()
			again := a.asked[wire.AskTravelers]
			h.mu.Unlock()
			if again != nil {
				h.conclude(a, again, nil, noAnswer)
			}
		}
	}
	if len(a.questions) != 0 || len(a.asked) != 0 {
		t.Errorf("%d questions wait, %d are open", len(a.questions), len(a.asked))
	}
}

// Rows B1 to B10.
func TestTheTwoHalvesOfAJourney(t *testing.T) {
	h, a, b, c := testHub(defaultLimits)
	now := noon().use(h)
	says := func(l *link, answer string) { t.Helper(); keepTravelers(h, l, travelersOf(t, answer), "") }
	is := func(what, want string) {
		t.Helper()
		if got := inShort(h.journeys()); got != want {
			t.Errorf("%s:\ngot  %s\nwant %s", what, got, want)
		}
	}
	john := func(village string) string { return traveler("t1", "p1", "John", village) }
	says(a, saidAway(john(beverlyID)))
	is("Beverly was not asked", "unknown John: Salem-Beverly")
	says(b, nobody)
	says(c, nobody)
	is("only the home", "on_the_way John: Salem-Beverly")
	now.pass(5*time.Minute - time.Second)
	is("just before the time", "on_the_way John: Salem-Beverly")
	says(b, saidGuests(john(salemID)))
	is("both", "there John: Salem-Beverly")
	says(b, nobody)
	is("again only the home", "on_the_way John: Salem-Beverly")
	now.pass(5*time.Minute - time.Second)
	is("the time began again", "on_the_way John: Salem-Beverly")
	now.pass(time.Second)
	is("for five minutes", "on_the_way John: Salem-Beverly FAULT")
	keepTravelers(h, b, nil, noAnswer)
	is("Beverly is silent", "unknown John: Salem-Beverly")
	if j := h.journeys()[0]; j.Message != "Beverly gave no good answer (no_answer)" {
		t.Errorf("%+v", j)
	}
	says(b, nobody)
	is("and speaks again", "on_the_way John: Salem-Beverly")
	says(a, nobody)
	is("he is back", "")
	says(b, saidGuests(john(salemID)))
	is("only the host", "only_host John: Salem-Beverly")
	now.pass(5 * time.Minute)
	is("for five minutes", "only_host John: Salem-Beverly FAULT")

	says(a, saidAway(john(beverlyID)))
	says(b, saidGuests(traveler("t1", "p2", "Hannah", salemID)))
	is("two people, after only the host", "conflict John: Salem-Beverly FAULT")
	says(b, saidGuests(john(salemID)))
	is("both", "there John: Salem-Beverly")
	says(b, saidGuests(traveler("t1", "p2", "Hannah", salemID)))
	is("two people", "conflict John: Salem-Beverly")
	now.pass(5 * time.Minute)
	is("for five minutes", "conflict John: Salem-Beverly FAULT")
	// Lynn says that she has him, and that Beverly has one of hers on the same journey.
	says(b, saidGuests(john(salemID)))
	says(c, `{"away":[`+john(beverlyID)+`],"guests":[`+john(salemID)+`]}`)
	is("a false word of Lynn", "on_the_way John: Lynn-Beverly; only_host John: Salem-Lynn; there John: Salem-Beverly")
	says(c, nobody)

	const strange = "44444444-4444-4444-8444-444444444444"
	says(a, saidAway(john(strange), traveler("", "p5", "Ezekiel", ""), traveler("t9", "p6", "Prudence", "")))
	says(b, saidGuests(john(strange)))
	is("villages that nobody knows, or none", "unknown Ezekiel: Salem-; unknown John: -Beverly; unknown John: Salem-; unknown Prudence: Salem-")
}

// The numbers of a journey, also over a break of the connection.
func TestTheNumbersOfAJourney(t *testing.T) {
	h, a, _, _ := testHub(defaultLimits)
	now := noon().use(h)
	player := `{"trip":"t2","person":"p2","name":"Jeff","player":true,"village":"` + beverlyID + `"}`
	old := traveler("", "p0", "Ezekiel", "")
	john := traveler("t1", "p1", "John", beverlyID)
	for _, said := range []string{
		saidAway(old), // before the service began: not counted
		saidAway(old, john), saidAway(old, john), saidAway(old, john, player), saidAway(john, player), saidAway(player), saidAway(),
	} {
		keepTravelers(h, a, travelersOf(t, said), "")
		keepTravelers(h, a, nil, noAnswer)      // which says nothing about anybody
		a = &link{village: a.village, id: a.id} // a new connection
	}
	want := numbers{
		numJourneysStarted + "villagers": 1, numJourneysEnded + "villagers": 2,
		numJourneysStarted + "players": 1, numJourneysEnded + "players": 1, numMostAway: 3,
	}
	if got := h.diary.of(dayOf(now.now()), "Salem", ""); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

type messagesReply struct {
	Messages []struct {
		At                 time.Time
		From, To, Kind, ID string
		Bytes              int
		Became             string
		Text               json.RawMessage
	}
	TextsUntil time.Time `json:"texts_until"`
}

func (r messagesReply) String() string {
	var words []string
	for _, m := range r.Messages {
		words = append(words, fmt.Sprintf("%s>%s %s %s %s", m.From, m.To, m.ID, m.Became, string(m.Text)))
	}
	return strings.Join(words, "; ")
}

func TestTheLastMessagesOfARoad(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	salem, lynn := p.connect("Salem"), p.connect("Lynn")
	salem.untilOpen("Lynn")
	const path = "/api/messages?a=lynn&b=Salem"
	is := func(what, path, want string) (seen messagesReply) {
		t.Helper()
		// "delivered" is written down just after the receiver has it.
		p.eventually(what+": "+want, func() bool {
			seen = see[messagesReply](p, path)
			return seen.String() == want || t.Failed()
		})
		return seen
	}
	exchange := func(from, to *fakeVillage, body string) {
		t.Helper()
		from.send(from.roads[to.name], body)
		to.getsMessage()
	}
	texts := func(on string, a, b string) reply {
		t.Helper()
		return p.ask(http.MethodPost, "/api/messages/texts", fmt.Sprintf(`{"a":%q,"b":%q,"on":%s}`, a, b, on), "Authorization", "Bearer "+keeper)
	}
	exchange(salem, lynn, `"one"`)
	exchange(lynn, salem, `"two"`)
	old := salem.roads["Lynn"]
	old.Session = "0123456789abcdef"
	salem.getsRefusal(salem.send(old, `"three"`), wire.Impassable)
	seen := is("without the texts", path+"&text=true", "Salem>Lynn Salem-2 impassable ; Lynn>Salem Lynn-1 delivered ; Salem>Lynn Salem-1 delivered ")
	if m := seen.Messages[2]; m.Kind != "talk" || m.Bytes < 100 || !m.At.Equal(c.now()) || !seen.TextsUntil.IsZero() {
		t.Errorf("%+v", m)
	}
	is("two of them", path+"&limit=1", "Salem>Lynn Salem-2 impassable ")

	// Row E6 and E7, and the history of who did it.
	if r := texts("true", "Salem", "Lynn"); r.status != http.StatusOK || r.body["until"] != c.now().Add(time.Hour).Format(time.RFC3339) {
		t.Errorf("%d %s", r.status, r.text)
	}
	exchange(salem, lynn, `"four"`)
	const four = "Salem>Lynn Salem-3 delivered "
	is("with a text", path+"&limit=1&text=true", four+`"four"`)
	is("not asked for", path+"&limit=1", four)
	if r := p.ask(http.MethodPost, "/api/messages/texts", `{"a":"Salem","b":"Lynn","on":false}`, "Authorization", "Bearer "+player); !r.is(http.StatusForbidden, "right") {
		t.Errorf("a player: %d %s", r.status, r.text)
	}
	is("a player changed nothing", path+"&limit=1&text=true", four+`"four"`)
	if r := texts("true", "Salem", "Beverly"); r.status != http.StatusOK {
		t.Errorf("%d %s", r.status, r.text)
	}
	is("the texts of another road", path+"&limit=1&text=true", four)
	texts("true", "Salem", "Lynn")
	exchange(salem, lynn, `"five"`)
	c.pass(time.Hour)
	salem.say(nobody)
	lynn.say(nobody)
	p.minute(t.Context()) // which deletes them, also when nobody looks
	p.hub.mu.Lock()
	for _, m := range p.hub.roadBetween("Salem", "Lynn").last {
		if m.Text != nil {
			t.Errorf("after an hour there is still %s", m.Text)
		}
	}
	p.hub.mu.Unlock()
	const five = "Salem>Lynn Salem-4 delivered "
	is("an hour later", path+"&limit=1&text=true", five)
	texts("true", "Salem", "Lynn")
	exchange(salem, lynn, `"six"`)
	if r := texts("false", "Salem", "Lynn"); r.status != http.StatusOK || r.body["on"] != false {
		t.Errorf("%d %s", r.status, r.text)
	}
	is("switched off", path+"&limit=1&text=true", "Salem>Lynn Salem-5 delivered ")
	entries, err := p.store.History(t.Context(), 1<<40)
	if err != nil || len(entries) < 5 || entries[0].Action != "keep no texts" || entries[1].About != "Salem - Lynn" || entries[1].Who != "keeper" {
		t.Errorf("the history: %+v %v", entries, err)
	}

	// What nobody can write down is not switched on, and switching off always works.
	texts("true", "Salem", "Lynn")
	pgtest.Exec(t, p.store.pool.Config().ConnString(), `ALTER TABLE history RENAME TO history_away`)
	if r := texts("false", "Salem", "Lynn"); r.status != http.StatusOK {
		t.Errorf("%d %s", r.status, r.text)
	}
	if r := texts("true", "Salem", "Lynn"); !r.is(503, "unavailable") {
		t.Errorf("%d %s", r.status, r.text)
	}
	pgtest.Exec(t, p.store.pool.Config().ConnString(), `ALTER TABLE history_away RENAME TO history`)
	exchange(salem, lynn, `"seven"`)
	is("still off", path+"&limit=1&text=true", "Salem>Lynn Salem-6 delivered ")

	for _, r := range []reply{texts("true", "Salem", "Nahant"), texts("true", "Beverly", "Lynn"), p.get("/api/messages?a=Salem", keeper)} {
		if !r.is(http.StatusConflict, "refused") {
			t.Errorf("without a road: %d %s", r.status, r.text)
		}
	}
	for _, r := range []reply{texts("null", "Salem", "Lynn"), texts("1", "Salem", "Lynn"), p.get(path+"&limit=0", keeper), p.get(path+"&limit=301", keeper), p.get(path+"&limit=x", keeper)} {
		if !r.is(http.StatusBadRequest, "bad_request") {
			t.Errorf("a bad request: %d %s", r.status, r.text)
		}
	}
	// Somebody switches it off while the history waits for who switched it on.
	tx, err := p.store.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `LOCK TABLE history IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	on, off := make(chan reply, 1), make(chan reply, 1)
	go func() { on <- texts("true", "Salem", "Lynn") }()
	p.waitingForTheStamp(1)
	go func() { off <- texts("false", "Salem", "Lynn") }()
	p.waitingForTheStamp(2)
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if first, second := <-on, <-off; !first.is(http.StatusConflict, "refused") || second.status != http.StatusOK {
		t.Errorf("on: %d %s, off: %d %s", first.status, first.text, second.status, second.text)
	}
	if got := see[messagesReply](p, path); !got.TextsUntil.IsZero() {
		t.Error("they are on, although switching them off was the last thing")
	}
	// Row E5.
	texts("true", "Salem", "Lynn")
	p.part("Salem", "Lynn")
	p.join("Salem", "Lynn")
	if got := see[messagesReply](p, path); len(got.Messages) != 0 || !got.TextsUntil.IsZero() {
		t.Errorf("a new road has old messages: %+v", got)
	}
}

// Rows E4 and E8, what becomes of a message, and the limits.
func TestWhatBecomesOfAMessage(t *testing.T) {
	h, a, b, c := testHub(limits{roadFrames: 2, roadBytes: 1 << 30, senderBytes: 1 << 30, allBytes: 1 << 30, refusals: 1000})
	now := noon().use(h)
	road := h.roadBetween("Salem", "Beverly")
	became := func() string {
		var words []string
		for _, m := range road.last {
			words = append(words, m.Became)
		}
		return strings.Join(words, " ")
	}
	for range 3 {
		h.sendTest(a, b, "x")
	}
	if got := became(); got != "waiting waiting busy" {
		t.Error(got)
	}
	h.next(b)
	h.wrote(b, true)
	h.next(b)
	h.sendTest(a, b, "x")
	if got := became(); got != "delivered waiting busy waiting" {
		t.Error(got)
	}
	b.conn = closedConn(t)
	h.end(b, websocket.StatusNormalClosure, "test") // one is being written, and one waits
	if got := became(); got != "delivered waiting busy dropped" {
		t.Error(got)
	}
	h.wrote(b, false)
	if got := became(); got != "delivered dropped busy dropped" {
		t.Error(got)
	}
	h.send(a, wire.Send{To: beverlyID, Session: "old"}, []byte("x"))
	h.send(a, wire.Send{To: "nobody"}, []byte("x"))
	if got := became(); got != "delivered dropped busy dropped impassable" {
		t.Error(got)
	}
	day := dayOf(now.now())
	n, r := h.diary.of(day, "Salem", ""), h.diary.of(day, road.a.Name, road.b.Name)
	if n[numSent] != 3 || n[numSentBytes] != 3 || n[numBusy] != 1 || n[numImpassable] != 2 || r[numMessages] != 3 || r[numBytes] != 3 || r[numBusy] != 1 || r[numDropped] != 2 {
		t.Errorf("Salem: %v, the road: %v", n, r)
	}

	// The last ones stay. The oldest texts go when they are too many.
	other := road
	road = h.roadBetween("Salem", "Lynn")
	h.keepTexts(road)
	body := json.RawMessage(strings.Repeat("x", 3<<20))
	for i := range keptMessages + 5 {
		m := wire.Send{ID: fmt.Sprint(i), To: c.id, Session: road.session, Body: body}
		h.send(a, m, []byte("x"))
	}
	if n := len(road.last); n != keptMessages || road.last[0].ID != "5" {
		t.Errorf("%d messages, the first is %s", n, road.last[0].ID)
	}
	if len(other.last) != 5 {
		t.Errorf("another road has only %d messages left", len(other.last))
	}
	withText := 0
	for _, m := range road.last {
		if m.Text != nil {
			withText++
		}
	}
	if withText != 2 || road.last[keptMessages-1].Text == nil || h.texts.bytes != 6<<20 {
		t.Errorf("%d texts with %d bytes", withText, h.texts.bytes)
	}
	h.endTexts(true)
	if h.texts.bytes != 0 || road.last[keptMessages-1].Text != nil {
		t.Error("the texts are still there")
	}
}

// The end of a link can come while a write succeeds.
func TestALinkEndsWhileAMessageIsWritten(t *testing.T) {
	h, a, b, _ := testHub(defaultLimits)
	h.sendTest(a, b, "x")
	h.sendTest(a, b, "x")
	if _, is := h.next(b).([]byte); !is {
		t.Fatal("the next frame is not the message")
	}
	b.conn = closedConn(t)
	h.end(b, websocket.StatusNormalClosure, "test")
	h.wrote(b, true)
	if last := h.roadBetween("Salem", "Beverly").last; last[0].Became != becameDelivered || last[1].Became != becameDropped {
		t.Errorf("%s, %s", last[0].Became, last[1].Became)
	}
}

type eventsReply struct {
	Events  []Event
	Next    string
	Written time.Time
}

func (r eventsReply) String() string {
	var words []string
	for _, e := range slices.Backward(r.Events) {
		word := strings.TrimSpace(e.What + " " + e.Village)
		if e.Other != "" {
			word += "-" + e.Other
		}
		if e.Reason != "" {
			word += " " + e.Reason
		}
		if e.Times > 1 {
			word += fmt.Sprint(" x", e.Times)
		}
		words = append(words, word)
	}
	return strings.Join(words, "; ")
}

type dailyReply struct{ Days []Day }

func (r dailyReply) village(name string) numbers {
	for _, v := range r.Days[0].Villages {
		if v.Name == name {
			return v.Numbers
		}
	}
	return nil
}

func (r dailyReply) road(a, b string) numbers {
	for _, road := range r.Days[0].Roads {
		if road.A == a && road.B == b {
			return road.Numbers
		}
	}
	return nil
}

// Rows D1 and D3: what happened and the numbers are there after a restart, the villages
// connect again, and no key has become invalid.
func TestAfterARestart(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	salem, lynn := p.connect("Salem"), p.connect("Lynn")
	salem.untilOpen("Lynn")
	stamp := load(t, p.store).Stamp // the first connections have stored their ids, and that changed it
	salem.say(nobody)
	lynn.say(nobody)
	p.minute(t.Context())
	salem.say(saidAway(traveler("t1", "p1", "Josiah Thorne", lynnID)))
	c.pass(90 * time.Second)
	p.minute(t.Context())
	h := p.header("Beverly", beverlyID)
	h.Set(wire.HeaderReport, `{"name":"Beverly","saved":false}`)
	for range 3 {
		p.dial(h) // refused
	}
	if err := lynn.write(`{"type":"report","report":{"name":"Lynn","failed_saves":3}}`); err != nil {
		t.Fatal(err)
	}
	salem.untilShut("Lynn")
	c.pass(30 * time.Second)
	if err := lynn.write(`{"type":"report","report":{"name":"Lynn"}}`); err != nil {
		t.Fatal(err)
	}
	salem.untilOpen("Lynn")
	c.pass(60 * time.Second)
	p.stop()

	again := &panel{service: &service{t: t, Server: NewServer(p.store), keys: p.keys}, memory: p.memory}
	again.hub.diary.now = c.now
	again.hub.limits.every, again.hub.limits.answer = time.Hour, patience
	if err := again.EnableUmbilical(p.settings()); err != nil {
		t.Fatal(err)
	}
	c.pass(time.Minute)
	again.serve("127.0.0.1:0")
	salem, lynn = again.connect("Salem"), again.connect("Lynn")
	salem.untilOpen("Lynn")
	c.pass(100 * time.Second)

	seen := see[eventsReply](again, "/api/events")
	got := map[string]int{}
	for _, what := range strings.Split(seen.String(), "; ") {
		got[what]++
	}
	for what, n := range map[string]int{
		"started": 2, "connected Salem": 2, "connected Lynn": 2, "refused Beverly cannot_save x3": 1, "insane Lynn cannot_save": 1, "sane Lynn": 1,
		"road_open Salem-Lynn x2": 1, "road_shut Salem-Lynn x2": 1, "disconnected Salem": 1, "disconnected Lynn": 1, "road_open Salem-Lynn": 1,
	} {
		if got[what] != n {
			t.Errorf("%q is there %d times and not %d, in: %s", what, got[what], n, seen)
		}
		delete(got, what)
	}
	if len(got) != 0 {
		t.Errorf("more events: %v", got)
	}
	if !seen.Written.Equal(c.now()) || seen.Next != "" {
		t.Errorf("written %v, next %q", seen.Written, seen.Next)
	}
	numbersOf := see[dailyReply](again, "/api/daily")
	if len(numbersOf.Days) != 1 || numbersOf.Days[0].Day != dayOf(c.now()) {
		t.Fatalf("%+v", numbersOf)
	}
	for what, both := range map[string][2]numbers{
		"Salem":        {numbersOf.village("Salem"), {numConnected: 280, numConnections: 2, numJourneysStarted + "villagers": 1, numMostAway: 1}},
		"Lynn":         {numbersOf.village("Lynn"), {numConnected: 280, numConnections: 2, numInsane: 30}},
		"the road":     {numbersOf.road("Salem", "Lynn"), {numOpen: 250, numShut: 30, numOpenings: 3}},
		"another road": {numbersOf.road("Salem", "Beverly"), {numShut: 280}},
		"Beverly":      {numbersOf.village("Beverly"), {numRefusals: 3}},
	} {
		if fmt.Sprint(both[0]) != fmt.Sprint(both[1]) {
			t.Errorf("%s:\ngot  %v\nwant %v", what, both[0], both[1])
		}
	}
	// Row D2: nothing of this has touched the stamp.
	if err := p.store.Note(t.Context(), "a note", ""); err != nil {
		t.Error(err)
	}
	if after := load(t, p.store); after.Stamp != stamp || validKeys(t, p.store) != "Beverly Lynn Salem" {
		t.Errorf("the stamp changed, or a key is not valid any more: %+v", after)
	}
}

// Row C1, and the rule that a relayed message waits for none of this: PostgreSQL has the
// write and does not answer. Meanwhile all goes on.
func TestNothingWaitsForTheDiary(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	salem, lynn := p.connect("Salem"), p.connect("Lynn")
	salem.untilOpen("Lynn")
	salem.say(nobody)
	lynn.say(nobody)
	tx, err := p.store.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(t.Context(), `LOCK TABLE event, daily IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	minute := make(chan struct{})
	go func() { defer close(minute); p.minute(t.Context()) }()
	p.waitingForTheStamp(1) // the write waits
	for i := range 50 {
		salem.send(salem.roads["Lynn"], fmt.Sprint(i))
		if got := lynn.getsMessage(); string(got.Body) != fmt.Sprint(i) {
			t.Fatalf("Lynn got %s", got.Body)
		}
	}
	lynn.CloseNow()
	salem.untilShut("Lynn")
	lynn = p.connect("Lynn")
	lynn.say(nobody)
	salem.untilOpen("Lynn")
	if got := see[travelersReply](p, "/api/travelers"); got.problem("Lynn") != "" {
		t.Errorf("%+v", got)
	}
	if got := see[messagesReply](p, "/api/messages?a=Salem&b=Lynn"); len(got.Messages) != 50 {
		t.Errorf("%d messages", len(got.Messages))
	}
	p.waitingForTheStamp(1) // and it still waits
	select {
	case <-minute:
		t.Error("the write did not wait")
	default:
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	<-minute
	c.pass(time.Second)
	// What happened while it was written is in the next one.
	if got := see[eventsReply](p, "/api/events?village=Lynn").String(); !strings.Contains(got, "connected Lynn x2") || !strings.Contains(got, "disconnected Lynn") {
		t.Error(got)
	}
}

// Rows C1 and C3 with a running service: writing does not work, and reading does. What was
// written is shown with its time, and what waits is written later.
func TestADatabaseThatIsFull(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	dsn := p.store.pool.Config().ConnString()
	p.connect("Salem").say(nobody)
	first := see[eventsReply](p, "/api/events")
	if first.String() != "started; connected Salem" || !first.Written.Equal(c.now()) {
		t.Fatalf("%s, written %v", first, first.Written)
	}
	pgtest.Exec(t, dsn, `ALTER TABLE daily ADD CONSTRAINT full_disk CHECK (false) NOT VALID`)
	written := c.now()
	c.pass(time.Minute)
	p.connect("Lynn").say(nobody)
	p.minute(t.Context())
	if got := see[eventsReply](p, "/api/events"); got.String() != first.String() || !got.Written.Equal(written) {
		t.Errorf("%s, written %v", got, got.Written)
	}
	if got := see[dailyReply](p, "/api/daily"); got.village("Salem")[numConnections] != 1 || got.village("Lynn") != nil {
		t.Errorf("%+v", got)
	}
	pgtest.Exec(t, dsn, `ALTER TABLE daily DROP CONSTRAINT full_disk`)
	p.minute(t.Context())
	events, _, err := p.store.Events(t.Context(), "Lynn", "")
	if err != nil || (eventsReply{Events: events}).String() != "connected Lynn; road_open Salem-Lynn" {
		t.Errorf("%+v %v", events, err)
	}
}

// Row E2.
func TestAVillageThatComesAndGoes(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	salem := p.connect("Salem")
	for range 5 {
		c.pass(time.Second)
		lynn := p.connect("Lynn")
		salem.untilOpen("Lynn")
		c.pass(time.Second)
		lynn.CloseNow()
		salem.untilShut("Lynn")
	}
	got := strings.Split(see[eventsReply](p, "/api/events?village=Lynn").String(), "; ")
	slices.Sort(got)
	if want := []string{"connected Lynn x5", "disconnected Lynn x5", "road_open Salem-Lynn x5", "road_shut Salem-Lynn x5"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if n := see[dailyReply](p, "/api/daily").village("Lynn"); n[numConnected] != 5 || n[numBreaks] != 5 {
		t.Errorf("%v", n)
	}
}

// Row A7: what nobody asked for is dropped, and counts in the allowance of the village.
func TestAnswersThatNobodyAskedFor(t *testing.T) {
	t.Parallel()
	s := startService(t, func(l *limits) { l.rate, l.burst, l.minCost = 1<<20, 10<<10, 4<<10 })
	salem := s.connect("Salem")
	for range 10 {
		if err := salem.write(answerTo("x", nobody)); err != nil {
			t.Fatal(err)
		}
	}
	s.eventually("it is slowed down", func() bool {
		s.hub.mu.Lock()
		defer s.hub.mu.Unlock()
		return s.hub.diary.of(dayOf(time.Now()), "Salem", "")[numSlowed] > 0
	})
}

// Rows C1, C3, C5 and C8: writes that fail, and an older one that comes late.
func TestAWriteThatFails(t *testing.T) {
	t.Parallel()
	s := newService(t)
	c := noon()
	h := s.hub
	h.diary.now = c.now
	h.limits.diary = patience
	dsn := s.store.pool.Config().ConnString()
	count := func(sql string) (n int) {
		t.Helper()
		if err := s.store.pool.QueryRow(t.Context(), sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	write := func() error { return h.writeDiary(t.Context(), s.store.pool) }
	v := &village{VillageRow: VillageRow{Name: "Salem"}}
	h.diary.happened(eventRefused, "Salem", "", "x", "it says \x00 and \xff") // row C7
	h.diary.count(v, numSent, 5)
	pgtest.Exec(t, dsn, `ALTER TABLE daily RENAME TO daily_away`)
	if write() == nil || len(h.diary.unwritten) != 1 || !h.diary.written.IsZero() || count(`SELECT count(*) FROM event`) != 0 {
		t.Error("half of a write is there, or nothing waits")
	}
	pgtest.Exec(t, dsn, `ALTER TABLE daily_away RENAME TO daily`)
	h.diary.happened(eventRefused, "Salem", "", "x", "it says \x00 and \xff")
	if err := write(); err != nil || len(h.diary.unwritten) != 0 || !h.diary.written.Equal(c.now()) {
		t.Fatal(err, h.diary.unwritten)
	}
	if err := write(); err != nil { // twice, as after a commit without an answer
		t.Fatal(err)
	}
	const all = `SELECT sum(times)::int + (SELECT sum((numbers->>'sent')::int) FROM daily)::int * 10 FROM event`
	if n := count(all); n != 52 {
		t.Errorf("%d, want 2 refusals and 5 messages", n)
	}
	if n := count(`SELECT count(*) FROM event WHERE message = 'it says ? and ?'`); n != 1 {
		t.Error("the reason is not the cleaned one")
	}
	// An older write that PostgreSQL works on only now.
	e := h.diary.last[eventKey{eventRefused, "Salem", "", "x"}]
	e.Times = 1
	h.diary.unwritten = []*Event{e}
	h.diary.version = 0
	h.diary.count(v, numSent, -4)
	if err := write(); err != nil {
		t.Fatal(err)
	}
	if n := count(all); n != 52 {
		t.Errorf("an older write won: %d", n)
	}
	// The time is over while it waits.
	tx, err := s.store.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `LOCK TABLE event IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	h.limits.diary = 50 * time.Millisecond
	h.diary.happened(eventSane, "Salem", "", "", "")
	if write() == nil || len(h.diary.unwritten) != 1 {
		t.Error("it did not give up")
	}
	_ = tx.Rollback(t.Context())
	h.limits.diary = patience
	if err := write(); err != nil || count(`SELECT count(*) FROM event`) != 2 {
		t.Error("it is not written after that", err)
	}
}

// Rows E1 to E3 and C4: what happens again and again is one row.
func TestTheSameThingAgain(t *testing.T) {
	h, _, _, _ := testHub(defaultLimits)
	c := noon().use(h)
	d := &h.diary
	first := c.now()
	for range 7 * 24 * 12 { // a week of tries, one each 5 minutes
		c.pass(5 * time.Minute)
		d.happened(eventRefused, "Salem", "", wire.CannotSave, "a")
	}
	if len(d.unwritten) != 1 || d.unwritten[0].Times != 2016 || !d.unwritten[0].At.Equal(first.Add(5*time.Minute)) || !d.unwritten[0].LastAt.Equal(c.now()) {
		t.Fatalf("%d rows, %+v", len(d.unwritten), d.unwritten[0])
	}
	d.happened(eventRefused, "Salem", "", wire.NameTaken, "b")
	d.happened(eventRefused, "Salem", "", wire.CannotSave, "c")
	d.happened(eventRefused, "Lynn", "", wire.CannotSave, "d")
	if len(d.unwritten) != 3 || d.unwritten[0].Message != "c" || d.unwritten[0].Times != 2017 {
		t.Errorf("%d rows, %+v", len(d.unwritten), d.unwritten[0])
	}
	c.pass(foldWithin + time.Second)
	d.happened(eventRefused, "Salem", "", wire.CannotSave, "e")
	if len(d.unwritten) != 4 || d.unwritten[3].Times != 1 {
		t.Errorf("%d rows after a break", len(d.unwritten))
	}
	for i := range maxUnwritten + 1 {
		d.happened(eventRefused, fmt.Sprint(i), "", "", "")
	}
	if len(d.unwritten) != maxUnwritten || d.lost != 5 || d.unwritten[0].Village != "1" {
		t.Errorf("%d rows, %d are lost, the first is %+v", len(d.unwritten), d.lost, d.unwritten[0])
	}
}

// Rows D4 and D5.
func TestMidnight(t *testing.T) {
	h, _, _, _ := testHub(defaultLimits)
	c := (&clock{t: time.Date(2026, 12, 28, 23, 59, 20, 0, time.UTC)}).use(h)
	c.pass(time.Minute)
	h.pass()
	c.pass(-30 * time.Second) // somebody sets this clock; a real one would go on
	h.pass()
	c.pass(5 * time.Second)
	h.pass()
	for day, want := range map[string]float64{"2026-12-28": 45, "2026-12-29": 20} {
		if got := h.diary.of(day, "Salem", "")[numConnected]; got != want {
			t.Errorf("%s: connected for %v seconds, want %v", day, got, want)
		}
	}
}

func TestTheEventsHaveAnEnd(t *testing.T) {
	t.Parallel()
	p := startPanel(t)
	pgtest.Exec(t, p.store.pool.Config().ConnString(), `
		INSERT INTO event (at, last_at, times, what, village, other, reason, message)
			SELECT now() - make_interval(days => i), now() - make_interval(days => i / 2), 1, 'sane', CASE i % 2 WHEN 0 THEN 'Old Town' ELSE 'x' END, '', '', '' FROM generate_series(1, 100) i;
		INSERT INTO event (at, last_at, times, what, village, other, reason, message)
			SELECT now() - interval '1 day', now() - interval '1 day', 1, 'sane', 'y' || i, '', '', '' FROM generate_series(1, 200) i;
		INSERT INTO daily (day, run, a, b, numbers, version)
			SELECT current_date - i, 'x', 'Old Town', '', '{"sent": 1, "most_away": 2, "open_seconds": 0.3}', 1 FROM generate_series(1, 500) i;
		INSERT INTO daily (day, run, a, b, numbers, version) VALUES (current_date - 1, 'y', 'Old Town', '', '{"sent": 2, "most_away": 1, "open_seconds": 0.3}', 1)`)
	seen, pages := map[int64]bool{}, 0
	for before := ""; ; pages++ {
		page := see[eventsReply](p, "/api/events?before="+before)
		for _, e := range page.Events {
			if seen[e.ID] || time.Since(e.LastAt) > 30*24*time.Hour {
				t.Errorf("a second time, or too old: %+v", e)
			}
			seen[e.ID] = true
		}
		if before = page.Next; before == "" || t.Failed() {
			break
		}
	}
	// The last 30 days: i / 2 is 0 to 29 for 1 to 59, the row of 30 days is just too old.
	if pages != 2 || len(seen) != 59+200+1 {
		t.Errorf("%d events on %d pages", len(seen), pages+1)
	}
	if n := len(see[eventsReply](p, "/api/events?village=old+town").Events); n != 29 {
		t.Errorf("%d events of one village", n)
	}
	daily := see[dailyReply](p, "/api/daily?days=400")
	if n := len(daily.Days); n < 399 || n > 400 {
		t.Errorf("%d days", n)
	}
	runs := 0
	for _, day := range see[dailyReply](p, "/api/daily?days=3").Days {
		if len(day.Villages) == 1 && fmt.Sprint(day.Villages[0].Numbers) == "map[most_away:2 open_seconds:1 sent:3]" {
			runs++
		}
	}
	if runs != 1 {
		t.Errorf("%d days have the numbers of both runs", runs)
	}
	for _, path := range []string{"/api/events?before=x", "/api/events?before=1", "/api/events?before=-1-1", "/api/daily?days=0", "/api/daily?days=401"} {
		if r := p.get(path, keeper); !r.is(http.StatusBadRequest, "bad_request") {
			t.Errorf("%s: %d %s", path, r.status, r.text)
		}
	}
}

// Rows Q1 to Q4 of LLM-1641: an answer in pieces, over a real connection.
func TestTravelersInPieces(t *testing.T) {
	t.Parallel()
	guest := func(n int) string { return traveler(fmt.Sprint("t", n), fmt.Sprint("p", n), "John Ellis", salemID) }
	piece := func(next string, guests ...string) string {
		return `{"away":[],"guests":[` + strings.Join(guests, ",") + `],"next":"` + next + `"}`
	}
	start := func(t *testing.T, change func(*limits)) (*panel, *fakeVillage) {
		p := newPanel(t)
		p.hub.limits.every, p.hub.limits.answer = time.Hour, patience
		change(&p.hub.limits)
		p.serve("127.0.0.1:0")
		return p, p.connect("Lynn")
	}
	question := func(t *testing.T, v *fakeVillage, have string) wire.Question {
		t.Helper()
		select {
		case q := <-v.asks:
			if q.Have != have {
				t.Fatalf("it is asked for %q, want %q", q.Have, have)
			}
			return q
		case <-time.After(patience):
			t.Fatal("it is not asked")
			return wire.Question{}
		}
	}
	reply := func(t *testing.T, v *fakeVillage, id, answer string) {
		t.Helper()
		if err := v.write(answerTo(id, answer)); err != nil {
			t.Fatal(err)
		}
	}
	look := func(p *panel) chan travelersReply {
		done := make(chan travelersReply, 1)
		go func() { done <- see[travelersReply](p, "/api/travelers") }()
		return done
	}
	guests := func(r travelersReply) int {
		return r.Villages[slices.IndexFunc(r.Villages, func(v travelsView) bool { return v.Name == "Lynn" })].Guests
	}

	t.Run("two pieces, and then one is missing", func(t *testing.T) {
		p, lynn := start(t, func(*limits) {})
		done := look(p)
		first := question(t, lynn, "")
		reply(t, lynn, first.ID, piece("n1", guest(1), guest(2)))
		second := question(t, lynn, "n1")
		reply(t, lynn, first.ID, piece("", guest(9))) // the first one once more: nobody waits for it
		select {
		case <-done:
			t.Fatal("half of an answer is shown")
		case <-time.After(20 * time.Millisecond):
		}
		reply(t, lynn, second.ID, piece("", guest(3)))
		if r := <-done; guests(r) != 3 || r.problem("Lynn") != "" {
			t.Fatalf("%d guests, %q", guests(r), r.problem("Lynn"))
		}

		p.hub.mu.Lock()
		p.hub.limits.answer = 50 * time.Millisecond
		p.hub.mu.Unlock()
		done = look(p)
		reply(t, lynn, question(t, lynn, "").ID, piece("n2", guest(4)))
		question(t, lynn, "n2") // and Lynn says nothing
		if r := <-done; guests(r) != 3 || r.problem("Lynn") != "Lynn gave no good answer (no_answer)" {
			t.Errorf("%d guests, %q", guests(r), r.problem("Lynn"))
		}
	})
	t.Run("one journey in two pieces", func(t *testing.T) {
		p, lynn := start(t, func(*limits) {})
		done := look(p)
		reply(t, lynn, question(t, lynn, "").ID, piece("n1", guest(1)))
		reply(t, lynn, question(t, lynn, "n1").ID, piece("", guest(1)))
		if r := <-done; guests(r) != 0 || r.problem("Lynn") != "Lynn gave no good answer (nonsense)" {
			t.Errorf("%d guests, %q", guests(r), r.problem("Lynn"))
		}
	})
	t.Run("only the last piece is too much", func(t *testing.T) {
		p, lynn := start(t, func(l *limits) { l.piecesBytes = 300 })
		done := look(p)
		reply(t, lynn, question(t, lynn, "").ID, piece("n1", guest(1)))
		reply(t, lynn, question(t, lynn, "n1").ID, piece("", guest(2), guest(3)))
		if r := <-done; guests(r) != 0 || r.problem("Lynn") != "Lynn gave no good answer (too_much)" {
			t.Errorf("%d guests, %q", guests(r), r.problem("Lynn"))
		}
	})
	t.Run("all pieces together take too long", func(t *testing.T) {
		p, lynn := start(t, func(l *limits) { l.piecesTime = 2 * time.Second }) // and one piece may take longer
		done := look(p)
		reply(t, lynn, question(t, lynn, "").ID, piece("n1", guest(1)))
		late, asked := question(t, lynn, "n1"), time.Now()
		if r := <-done; guests(r) != 0 || r.problem("Lynn") != "Lynn gave no good answer (no_answer)" || time.Since(asked) > patience/2 {
			t.Errorf("%d guests, %q after %v", guests(r), r.problem("Lynn"), time.Since(asked))
		}
		reply(t, lynn, late.ID, piece("", guest(2)))
		done = look(p)
		reply(t, lynn, question(t, lynn, "").ID, piece("", guest(3), guest(4), guest(5)))
		if r := <-done; guests(r) != 3 {
			t.Errorf("then it has %d guests", guests(r))
		}
	})
	for what, change := range map[string]func(*limits){
		"pieces without end": func(l *limits) { l.pieces = 5 },
		"bytes without end":  func(l *limits) { l.piecesBytes = 700 },
	} {
		t.Run(what, func(t *testing.T) {
			p, lynn := start(t, change)
			done := look(p)
			have := ""
			for n := range 5 {
				reply(t, lynn, question(t, lynn, have).ID, piece(fmt.Sprint("n", n), guest(n)))
				if have = fmt.Sprint("n", n); n == 4 {
					break
				}
			}
			if r := <-done; guests(r) != 0 || r.problem("Lynn") != "Lynn gave no good answer (too_much)" {
				t.Errorf("%d guests, %q", guests(r), r.problem("Lynn"))
			}
			salem := p.connect("Salem") // and the others go on
			done = look(p)
			reply(t, salem, question(t, salem, "").ID, nobody)
			reply(t, lynn, question(t, lynn, "").ID, piece("", guest(7)))
			if r := <-done; guests(r) != 1 {
				t.Errorf("then it has %d guests", guests(r))
			}
		})
	}
}
