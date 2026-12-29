package villagelink

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// own_test.go — this village is the one on the coordinator's own server (LLM-1638, part 4). The
// way with the real coordinator is in cmd/engine.

const code = "K7QM-2XRD"

func asks(name, code string) wire.Request {
	return wire.Request{Code: code, Name: name, Address: "https://" + strings.ToLower(name) + ".example.com", Since: time.Date(2026, 12, 30, 14, 2, 11, 0, time.UTC)}
}

func requests(list ...wire.Request) wire.Requests {
	return wire.Requests{Type: wire.TypeRequests, Requests: list}
}

// What the coordinator sends is looked at, because it may be somebody else's.
func TestTheRequestsOfTheCoordinator(t *testing.T) {
	logged(t)
	l := newLink(config("wss://a.example.com/link"))
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	l.clock = func() time.Time { return now }
	with := func(change func(*wire.Request)) wire.Request {
		r := asks("Beverly", code)
		change(&r)
		return r
	}
	many := make([]wire.Request, wire.MaxRequests+5)
	for i := range many {
		many[i] = asks("Beverly", fmt.Sprintf("0000-%04d", i))
	}
	for what, tc := range map[string]struct {
		list []wire.Request
		want int
	}{
		"one":                      {[]wire.Request{asks("Beverly", code)}, 1},
		"two with one name":        {[]wire.Request{asks("Beverly", code), asks("Beverly", "0000-0001")}, 2},
		"none":                     {[]wire.Request{}, 0},
		"a code twice":             {[]wire.Request{asks("Beverly", code), asks("Lynn", code), asks("Ipswich", "0000-0001")}, 1},
		"our own name":             {[]wire.Request{asks("Salem", code)}, 0},
		"no name of a village":     {[]wire.Request{asks("[b]x[/b]", code)}, 0},
		"no code":                  {[]wire.Request{asks("Beverly", "")}, 0},
		"a code with a line break": {[]wire.Request{asks("Beverly", code+"\n")}, 0},
		"a long code":              {[]wire.Request{asks("Beverly", strings.Repeat("0", 1000))}, 0},
		"a page that is a script":  {[]wire.Request{with(func(r *wire.Request) { r.Address = "javascript:alert(1)" })}, 0},
		"an address with a path":   {[]wire.Request{with(func(r *wire.Request) { r.Address += "/x" })}, 0},
		"a turned address":         {[]wire.Request{with(func(r *wire.Request) { r.Address += "\u202e" })}, 0},
		"a long address":           {[]wire.Request{with(func(r *wire.Request) { r.Address = "https://" + strings.Repeat("a", 300) })}, 0},
		"a sentence as known":      {[]wire.Request{with(func(r *wire.Request) { r.Known = "all is well" })}, 0},
		"a word of a newer one":    {[]wire.Request{with(func(r *wire.Request) { r.Known = "from_the_future" })}, 1},
		"too many":                 {many, wire.MaxRequests},
	} {
		if got := l.goodRequests(tc.list); got == nil || len(got) != tc.want {
			t.Errorf("%s: %+v, want %d", what, got, tc.want)
		}
	}
	if l.goodRequests(nil) != nil {
		t.Error("null became a list")
	}
	for _, since := range []time.Time{{}, now.Add(time.Hour), time.Date(9999, 12, 31, 23, 59, 0, 0, time.FixedZone("", -12*3600))} {
		got := l.goodRequests([]wire.Request{with(func(r *wire.Request) { r.Since = since })})
		if len(got) != 1 || !got[0].Since.Equal(now) {
			t.Errorf("since %s: %+v", since, got)
		}
		if _, err := json.Marshal(got); err != nil {
			t.Error(err)
		}
	}
}

// hears waits until the list has so many requests; -1 is for "not our own".
func (l *Link) hears(t *testing.T, want int) {
	t.Helper()
	until(t, l, fmt.Sprintf("%d requests", want), func(Status) bool {
		list, told := l.Requests()
		return told && (want < 0 && list == nil || list != nil && len(list) == want)
	})
}

// judge is a coordinator whose own village this is. It gives each decision to the test.
func judge(t *testing.T, list wire.Requests, says func(conn *websocket.Conn, d wire.Decide)) (l *Link) {
	t.Helper()
	l = newLink(config(coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads())
		say(t, conn, list)
		for {
			_, frame, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var d wire.Decide
			if json.Unmarshal(frame, &d) != nil || d.Type != wire.TypeDecide {
				t.Errorf("the coordinator got %s", frame)
				return
			}
			says(conn, d)
		}
	})))
	l.limits = fastLimits
	return l
}

func answers(d wire.Decide, problem string) wire.Decided {
	return wire.Decided{Type: wire.TypeDecided, ID: d.ID, Code: d.Code, Problem: problem}
}

func TestAnAdminDecides(t *testing.T) {
	t.Parallel()
	got := make(chan wire.Decide, 10)
	member := asks("Beverly", code)
	member.Known = wire.KnownMember
	l := judge(t, requests(member, asks("Lynn", "0000-0001"), wire.Request{Code: "0000-0003", Name: "Ipswich", Address: "https://" + key}), func(conn *websocket.Conn, d wire.Decide) {
		got <- d
		// Answers that nobody waits for come first.
		say(t, conn, wire.Decided{Type: wire.TypeDecided, ID: d.ID, Code: "0000-0009", Problem: "wrong"})
		say(t, conn, wire.Decided{Type: wire.TypeDecided, ID: "another", Code: d.Code, Problem: "wrong"})
		if d.Code == "0000-0002" {
			say(t, conn, answers(d, "\u202e"))
			return
		}
		if d.Code != code {
			say(t, conn, answers(d, "no\nvillage asks with "+key[:30]+"\u200b"+key[30:]))
			return
		}
		say(t, conn, answers(d, ""))
	})
	if err := l.Decide(t.Context(), code, true, nil, "jeff"); !errors.Is(err, ErrNotOwn) {
		t.Errorf("before the link runs: %v", err)
	}
	start(t, l)
	l.hears(t, 2) // and not the one with our key in it
	before, _ := l.Requests()
	if err := l.Decide(t.Context(), " k7qm-2xrd ", true, nil, "je\u202eff"); err != nil {
		t.Fatal(err)
	}
	if d := <-got; d.Code != code || !d.Approve || d.By != "jeff" || d.ID == "" || d.Known != wire.KnownMember {
		t.Errorf("%+v", d)
	}
	// It is off the list at once, and the list that somebody has already is not changed.
	if list, _ := l.Requests(); len(list) != 1 || list[0].Name != "Lynn" || before[0].Name != "Beverly" {
		t.Errorf("%+v, %+v", list, before)
	}
	var problem ErrProblem
	if err := l.Decide(t.Context(), "OOOO-oOOl", false, nil, ""); !errors.As(err, &problem) || problem.Words != "novillage asks with (key)" {
		t.Errorf("%v", err)
	}
	if d := <-got; d.Approve || d.By != "somebody" {
		t.Errorf("%+v", d)
	}
	l.hears(t, 1)
	seen := wire.KnownBack // on a page that is older than the list
	if err := l.Decide(t.Context(), "0000-0002", false, &seen, "jeff"); !errors.As(err, &problem) || problem.Words == "" {
		t.Errorf("a reason that cannot be read: %v", err)
	}
	if d := <-got; d.Known != seen {
		t.Errorf("%+v", d)
	}
	for _, code := range []string{"", "K7QM2XRD", "K7QM-2XRD-1", "K7QM-2XR\n"} {
		if err := l.Decide(t.Context(), code, true, nil, "jeff"); !errors.Is(err, ErrNoCode) {
			t.Errorf("%q: %v", code, err)
		}
	}
	if len(got) != 0 {
		t.Error("a bad code went out")
	}
}

// The coordinator does not answer in time. Its late answer is not taken for the next one.
func TestALateAnswer(t *testing.T) {
	t.Parallel()
	var first *wire.Decide
	l := judge(t, requests(asks("Beverly", code)), func(conn *websocket.Conn, d wire.Decide) {
		if first == nil {
			first = &d
			return
		}
		say(t, conn, answers(*first, "")) // the approval was done
		say(t, conn, answers(d, "this village was approved already"))
	})
	l.limits.decide = 2 * time.Second // the second answer must come in this time, also on a slow machine
	start(t, l)
	l.hears(t, 1)
	if err := l.Decide(t.Context(), code, true, nil, "jeff"); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("no answer: %v", err)
	}
	l.hears(t, 1)
	var problem ErrProblem
	if err := l.Decide(t.Context(), code, false, nil, "ann"); !errors.As(err, &problem) {
		t.Errorf("the refusal after it: %v", err)
	}
}

// Two admins at once: the second decision goes out when the first is answered.
func TestOneDecisionAtATime(t *testing.T) {
	t.Parallel()
	came, answer := make(chan wire.Decide, 2), make(chan string)
	l := judge(t, requests(asks("Beverly", code)), func(conn *websocket.Conn, d wire.Decide) {
		came <- d
		say(t, conn, answers(d, <-answer))
	})
	start(t, l)
	l.hears(t, 1)
	done := make(chan error, 2)
	waiting, leave := context.WithCancel(t.Context())
	go func() { done <- l.Decide(waiting, code, true, nil, "jeff") }()
	get(t, "the first decision", came)
	go func() { done <- l.Decide(context.Background(), code, true, nil, "jeff") }()
	// A third one, whose page is closed meanwhile, does not go out.
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := l.Decide(ctx, code, true, nil, "ann"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the third one: %v", err)
	}
	if len(came) != 0 {
		t.Error("two at once")
	}
	// Somebody goes away while the coordinator works on it: nobody knows if it will be done.
	leave()
	if err := get(t, "who has gone", done); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("who has gone reads %v", err)
	}
	answer <- ""
	get(t, "the second decision", came)
	answer <- ""
	if err := get(t, "an answer", done); err != nil {
		t.Error(err)
	}
}

// The connection ends while an admin waits, and the list ends with it.
func TestTheConnectionEndsDuringADecision(t *testing.T) {
	t.Parallel()
	l := judge(t, requests(asks("Beverly", code)), func(conn *websocket.Conn, _ wire.Decide) { conn.CloseNow() })
	l.limits.firstWait, l.limits.longestWait = time.Hour, time.Hour
	start(t, l)
	l.hears(t, 1)
	if err := l.Decide(t.Context(), code, true, nil, "jeff"); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("%v", err)
	}
	until(t, l, "the end", func(s Status) bool { return !s.Linked })
	if list, told := l.Requests(); list != nil || told {
		t.Errorf("without a link: %+v, %v", list, told)
	}
	if err := l.Decide(t.Context(), code, true, nil, "jeff"); !errors.Is(err, ErrNotOwn) {
		t.Errorf("after it: %v", err)
	}
}

// An older coordinator, and one whose own village is another one, get no decision: it would cost
// us the connection.
func TestNobodyDecidesForAnother(t *testing.T) {
	t.Parallel()
	next, end := make(chan wire.Requests), make(chan struct{})
	l := newLink(config(coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads())
		go func() {
			for list := range next {
				say(t, conn, list)
			}
		}()
		go func() {
			if _, frame, err := conn.Read(ctx); err == nil {
				t.Errorf("it got %s", frame)
			}
		}()
		<-end
	})))
	l.limits = fastLimits
	l.limits.firstWait, l.limits.longestWait = time.Hour, time.Hour
	start(t, l)
	until(t, l, "linked", func(s Status) bool { return s.Linked })
	if _, told := l.Requests(); told {
		t.Error("it was told of requests")
	}
	no := func(when string) {
		t.Helper()
		if err := l.Decide(t.Context(), code, true, nil, "jeff"); !errors.Is(err, ErrNotOwn) {
			t.Errorf("%s: %v", when, err)
		}
	}
	no("an older coordinator")
	next <- requests(asks("Beverly", code))
	l.hears(t, 1)
	next <- requests() // null
	l.hears(t, -1)
	no("another village is its own now")
	close(next)
	// Who looks only after the end of the connection hears it too.
	end <- struct{}{}
	until(t, l, "the end", func(s Status) bool { return !s.Linked })
	if list, told := l.Requests(); list != nil || !told {
		t.Errorf("after the end: %+v, %v", list, told)
	}
}
