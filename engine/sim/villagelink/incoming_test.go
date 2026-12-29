package villagelink

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

const lynn = "33333333-3333-4333-8333-333333333333"

// logged collects the log until the test ends.
func logged(t *testing.T) func() string {
	var mu sync.Mutex
	var out bytes.Buffer
	old := log.Writer()
	log.SetOutput(writerFunc(func(p []byte) (int, error) { mu.Lock(); defer mu.Unlock(); return out.Write(p) }))
	t.Cleanup(func() { log.SetOutput(old) })
	return func() string { mu.Lock(); defer mu.Unlock(); return out.String() }
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"it cannot save":                        "it cannot save",
		"a\nb\x1b[31mc\u202ed\u2028e\x00":       "ab[31mcde",
		"\xff\xfeno text":                       "no text",
		strings.Repeat("ä", 300):                strings.Repeat("ä", maxText),
		"Zoë says: <script>alert(1)</script> 💌": "Zoë says: <script>alert(1)</script> 💌", // a page shows it as text
	} {
		if got := Clean(in, maxText); got != want {
			t.Errorf("%q becomes %q, want %q", in, got, want)
		}
	}
}

// What is left of a list. The village is Salem.
func TestListsOfTheCoordinator(t *testing.T) {
	logged(t)
	many := func(n int) (list []wire.Road) {
		for i := range n {
			letters := string([]rune{'A' + rune(i/676%26), 'a' + rune(i/26%26), 'a' + rune(i%26)})
			list = append(list, wire.Road{Name: letters + "ham", VillageID: fmt.Sprintf("44444444-4444-4444-8444-%012d", i)})
		}
		return list
	}
	is := func(name, id string) wire.Road { return wire.Road{Name: name, VillageID: id} }
	for what, tc := range map[string]struct {
		list []wire.Road
		want string
	}{
		"nothing":                       {nil, ""},
		"good ones":                     {[]wire.Road{is("Beverly", beverly), is("Lynn", "")}, "Beverly Lynn"},
		"an id in capitals":             {[]wire.Road{is("Beverly", strings.ToUpper(beverly))}, "Beverly"},
		"a name twice":                  {[]wire.Road{is("Beverly", beverly), is("Lynn", lynn), is("Beverly", "")}, "Lynn"},
		"names that look alike":         {[]wire.Road{is("St Johns", beverly), is("St-Johns", lynn)}, ""},
		"an id twice":                   {[]wire.Road{is("Beverly", beverly), is("Lynn", strings.ToUpper(beverly))}, ""},
		"our name":                      {[]wire.Road{is("Salem", beverly), is("Lynn", lynn)}, "Lynn"},
		"our id":                        {[]wire.Road{is("Beverly", salem), is("Lynn", lynn)}, "Lynn"},
		"no name of a village":          {[]wire.Road{is("[b]Beverly[/b]", beverly), is("", lynn)}, ""},
		"no id":                         {[]wire.Road{is("Beverly", "x")}, ""},
		"a session that is no session":  {[]wire.Road{{Name: "Beverly", VillageID: beverly, Session: strings.Repeat("x", 1000)}}, ""},
		"a session with a line break":   {[]wire.Road{{Name: "Beverly", VillageID: beverly, Session: "a\nb"}}, ""},
		"as many as there may be":       {many(256), "256"},
		"more":                          {many(300), "256"},
		"a bad one does not take place": {append([]wire.Road{is("", lynn)}, many(256)...), "256"},
	} {
		l := newLink(config("wss://a.example.com/link"))
		var villages []wire.Village
		for _, r := range tc.list {
			villages = append(villages, wire.Village{Name: r.Name, ID: r.VillageID})
		}
		names, listed := []string{}, []string{}
		for _, r := range l.goodRoads(tc.list) {
			if r.VillageID != strings.ToLower(r.VillageID) {
				t.Errorf("%s: the id %s", what, r.VillageID)
			}
			names = append(names, r.Name)
		}
		for _, v := range l.goodVillages(villages) {
			listed = append(listed, v.Name)
		}
		got, also := strings.Join(names, " "), strings.Join(listed, " ")
		if len(names) > 10 {
			got, also = fmt.Sprint(len(names)), fmt.Sprint(len(listed))
		}
		if got != tc.want {
			t.Errorf("%s: the roads %q, want %q", what, got, tc.want)
		}
		// In the list of the villages each one has an id, and there is no session.
		if want := strings.Replace(tc.want, "Beverly Lynn", "Beverly", 1); also != want && !strings.HasPrefix(what, "a session") {
			t.Errorf("%s: the villages %q, want %q", what, also, want)
		}
	}
}

// What the coordinator writes is cut, and the log does not grow with what it sends.
func TestTheWordsOfTheCoordinator(t *testing.T) {
	out := logged(t)
	bad := wire.Refusal{Refused: "in\nsane" + strings.Repeat("!", 100), Message: "a\nb" + strings.Repeat("c", 600)}
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		for i := range 100 {
			list := roads(roadTo("Beverly", beverly, "s"), roadTo("Beverly", lynn, "s"))
			if i%2 == 0 {
				list.Insane = &bad
			}
			say(t, conn, list)
		}
		list := roads(roadTo("Lynn", lynn, ""))
		list.Insane = &bad
		say(t, conn, list)
		silent(ctx, conn)
	})
	l := newLink(config(url))
	start(t, l)
	s := until(t, l, "the last list", func(s Status) bool { return len(s.Roads) == 1 })
	if s.Insane == nil || len(s.Insane.Refused) != maxWord || len(s.Insane.Message) != maxText || strings.ContainsAny(s.Insane.Refused+s.Insane.Message, "\n") {
		t.Errorf("%+v", s.Insane)
	}
	if n := strings.Count(out(), "\n"); n > linesPerMinute+1 {
		t.Errorf("%d lines in the log", n)
	}

	refused := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(bad)
	}))
	defer refused.Close()
	l = newLink(config("ws" + strings.TrimPrefix(refused.URL, "http")))
	start(t, l)
	s = until(t, l, "the refusal", func(s Status) bool { return s.LastFailure != nil })
	if f := s.LastFailure; strings.Contains(f.Message+f.Refused, "\n") || len(f.Message) > maxText+maxWord+2 || len(f.Refused) > maxWord {
		t.Errorf("%+v", f)
	}
}

// A village that floods us has a part of the queue, and the words of another one get through.
func TestOneVillageDoesNotPushTheOthersOut(t *testing.T) {
	const flood = 500
	said := func(from string, i int) wire.Message {
		return wire.Message{Type: wire.TypeMessage, From: from, Session: "s", ID: fmt.Sprint(i), Kind: "talk", Body: []byte("1")}
	}
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads(roadTo("Beverly", beverly, "s"), roadTo("Lynn", lynn, "s")))
		for i := range flood {
			say(t, conn, said(beverly, i))
		}
		say(t, conn, said(lynn, 0))
		silent(ctx, conn)
	})
	l := newLink(config(url))
	l.limits.handleRate, l.limits.handleBurst = 200, 5
	hold, got := make(chan struct{}), make(chan string, flood)
	l.Handle("talk", func(ctx context.Context, m wire.Message) {
		select {
		case <-hold:
		case <-ctx.Done():
		}
		got <- m.From
	})
	start(t, l)
	s := until(t, l, "all came in", func(s Status) bool { return s.Received == flood+1 })
	if most := flood - l.limits.inFramesOfOne; s.Dropped != most {
		t.Errorf("%d dropped, want %d", s.Dropped, most)
	}
	began := time.Now()
	close(hold)
	all, turn := l.limits.inFramesOfOne+1, 0
	for i := range all {
		select {
		case from := <-got:
			if from == lynn {
				turn = i + 1
			}
		case <-time.After(patience):
			t.Fatalf("only %d messages", i)
		}
	}
	// One of Beverly is in the handler when Lynn's comes, and at most one more goes before it.
	if turn == 0 || turn > 3 {
		t.Errorf("Lynn was heard at place %d", turn)
	}
	// Five at once, and then 5 ms for each.
	if took := time.Since(began); took < time.Duration(all-10)*5*time.Millisecond {
		t.Errorf("%d messages took %s", all, took)
	}
}

// Over the limit the reader waits. Its connection stays, although the answers to its pings are
// late: what comes in says that the coordinator is there.
func TestTheReaderSlowsAFloodDown(t *testing.T) {
	const frames = 60
	var connections atomic.Int32
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		connections.Add(1)
		say(t, conn, roads(roadTo("Beverly", beverly, "s")))
		for range frames {
			say(t, conn, map[string]string{"type": "from the future"})
		}
		say(t, conn, roads(roadTo("Lynn", lynn, "s")))
		silent(ctx, conn)
	})
	l := newLink(config(url))
	l.limits.inRate, l.limits.inBurst = 50*wire.MinCost, 5*wire.MinCost // a frame each 20 ms
	l.limits.ping, l.limits.pong = 50*time.Millisecond, 200*time.Millisecond
	began := time.Now()
	start(t, l)
	s := until(t, l, "the last list", func(s Status) bool { return len(s.Roads) == 1 && s.Roads[0].Name == "Lynn" })
	if took := time.Since(began); took < time.Second || s.LastFailure != nil || connections.Load() != 1 {
		t.Errorf("it took %s in %d connections, and the last failure is %+v", took, connections.Load(), s.LastFailure)
	}
}

// The bytes are counted below the frames: here is one message in very many small pieces.
func TestTheBytesAreCountedInTheNetwork(t *testing.T) {
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		w, err := conn.Writer(ctx, websocket.MessageText)
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = w.Write([]byte(`{"type":"from the future","x":"` + strings.Repeat("x", 300<<10) + `"}`))
		_ = w.Close()
		say(t, conn, roads(roadTo("Lynn", lynn, "s")))
		silent(ctx, conn)
	})
	l := newLink(config(url))
	l.limits.inRate, l.limits.inBurst = 200<<10, 100<<10 // a second for what is over the burst
	began := time.Now()
	start(t, l)
	until(t, l, "the list", func(s Status) bool { return s.Linked })
	if took := time.Since(began); took < 900*time.Millisecond {
		t.Errorf("300 KiB came in %s", took)
	}
}

// Who gets a place in the queue, and in which order they have their turns.
func TestTheVillagesTakeTurns(t *testing.T) {
	from := func(village string, size int) message { return message{size: size, in: wire.Message{From: village}} }
	small := limits{inFrames: 6, inFramesOfOne: 4, queueBytes: 1000}
	var a arrivals
	lost := 0
	for _, village := range []string{"A", "A", "A", "A", "A", "B", "B", "C", "C", "D"} { // A has one too many
		lost += a.add(from(village, 10), small)
	}
	if lost != 4 || len(a.waiting) != 6 {
		t.Errorf("%d lost, %d wait", lost, len(a.waiting))
	}
	order := ""
	for m, ok := a.next(); ok; m, ok = a.next() {
		order += m.from()
		a.done(m)
	}
	// One of each, although A came first.
	if order != "ABCDAB" && order != "ABCDAC" && order != "ABCDBC" {
		t.Errorf("the turns were %s", order)
	}
	if a.bytes != 0 || len(a.villages) != 0 {
		t.Errorf("something is left: %+v", a)
	}

	// By bytes: one village has half of the room at the most, and a big one gives way.
	a = arrivals{}
	for _, tc := range []struct {
		m    message
		lost int
	}{{from("A", 400), 0}, {from("A", 200), 1}, {from("B", 400), 0}, {from("C", 100), 0}, {from("D", 300), 1}, {from("E", 501), 1}} {
		if lost := a.add(tc.m, small); lost != tc.lost {
			t.Errorf("%s with %d: %d lost, want %d", tc.m.from(), tc.m.size, lost, tc.lost)
		}
	}
	if a.bytes > small.queueBytes {
		t.Errorf("%d bytes wait", a.bytes)
	}

	// Nobody loses a message for one that has no room all the same.
	a = arrivals{}
	for _, m := range []message{from("A", 200), from("A", 10), from("B", 400), from("C", 300)} {
		a.add(m, small)
	}
	if lost := a.add(from("D", 400), small); lost != 1 || len(a.waiting) != 4 || a.bytes != 910 {
		t.Errorf("%d lost, %d wait with %d bytes", lost, len(a.waiting), a.bytes)
	}

	// Two that come back again and again do not keep a third one waiting.
	a = arrivals{}
	a.add(from("B", 10), small)
	first, _ := a.next()
	a.add(from("B", 10), small)
	a.done(first)
	order = ""
	for _, village := range []string{"A", "C", "A", "C"} {
		a.add(from(village, 10), small)
		m, _ := a.next()
		order += m.from()
		a.done(m)
	}
	if !strings.Contains(order, "B") {
		t.Errorf("B never had a turn: %s", order)
	}
}

// Whoever asks without a pause gets a fifth of a processor, and not all of it.
func TestTheAnswersHaveAShareOfTheTime(t *testing.T) {
	const questions, takes = 4, 20 * time.Millisecond
	took := make(chan time.Duration, 1)
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads())
		began := time.Now()
		for i := range questions {
			say(t, conn, wire.Question{Type: wire.TypeQuestion, ID: fmt.Sprint(i), Question: "slow"})
		}
		for range questions {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
		took <- time.Since(began)
		silent(ctx, conn)
	})
	l := newLink(config(url))
	l.Answer("slow", func() (any, error) { time.Sleep(takes); return 1, nil })
	start(t, l)
	select {
	case d := <-took:
		if least := questions*takes + (questions-1)*answerShare*takes; d < least {
			t.Errorf("%s for %d answers, want at least %s", d, questions, least)
		}
	case <-time.After(patience):
		t.Error("no answers")
	}
}
