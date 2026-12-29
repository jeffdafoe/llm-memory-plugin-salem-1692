package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// Two real engines and the real coordinator (LLM-1638, part 4). Salem is the village on the
// coordinator's own server. Beverly asks to join, an admin of Salem sees it in the game, compares
// the code and approves, with nothing but the routes that the page uses. Then Beverly is
// connected.
func TestAnAdminOfTheOwnVillageLetsAnotherIn(t *testing.T) {
	t.Parallel()
	net := &theInternet{engines: map[string]string{}}
	two := newTwoVillagesWith(t, &http.Client{Transport: net}, "Salem")
	two.command(func() (string, error) { return two.store.SetOwn(t.Context(), "Salem") })
	salem := startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	beverly := startVillageAt(t, two.beverlyDSN, villagelink.Config{StateDir: t.TempDir(), VillageAddress: "https://beverly.example.com", AskEvery: 100 * time.Millisecond},
		&promptReader{kinds: map[string]int{}, spoken: map[string]int{}})
	net.leads("beverly.example.com", beverly.url)

	jeff, ann := &browser{e: salem, login: "jeff"}, &browser{e: salem, login: "ann"}
	for name, b := range map[string]*browser{"Jeff Cole": jeff, "Ann Cole": ann} {
		if status, out := b.calls("POST", "pc/create", `{"character_name":"`+name+`"}`); status != 200 {
			t.Fatal(status, out)
		}
	}
	ask(salem, func(w *sim.World) (bool, error) {
		for _, a := range w.Actors {
			if a.LoginUsername != "" {
				a.IsAdmin = a.LoginUsername == "jeff"
			}
		}
		return true, nil
	})
	frames := make(chan string, 1000)
	socket, _, err := websocket.Dial(t.Context(), strings.Replace(salem.url, "http", "ws", 1)+"/api/village/events", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer jeff"}, "Origin": {salem.url}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer socket.CloseNow()
	socket.SetReadLimit(1 << 20)
	go func() {
		for {
			_, frame, err := socket.Read(t.Context())
			if err != nil {
				return
			}
			if strings.Contains(string(frame), `"type":"coordinator_changed"`) {
				frames <- string(frame)
			}
		}
	}()
	// line is the title of the line about requests on the list of a player, or "".
	line := func(me map[string]any) string {
		lines, _ := inside(me, "attention", "lines").([]any)
		for _, l := range lines {
			if l := l.(map[string]any); l["kind"] == "join_requests" {
				return l["title"].(string)
			}
		}
		return ""
	}
	panel := func() (asking []any) {
		t.Helper()
		status, out := jeff.calls("GET", "coordinator", "")
		if status != 200 {
			t.Fatal(status, out)
		}
		asking, _ = out["requests"].([]any)
		return asking
	}
	jeff.until("nobody asks yet", func(me map[string]any) bool { return panel() != nil && len(panel()) == 0 && line(me) == "" })

	// What came until now was about the connection of Salem.
	for quiet := false; !quiet; {
		select {
		case <-frames:
		case <-time.After(3 * time.Second):
			quiet = true
		}
	}
	if err := beverly.link.Join(t.Context(), two.url, villagelink.Key{}); err != nil {
		t.Fatal(err)
	}
	const title = "Beverly would like to join your coordinator"
	jeff.until("the line", func(me map[string]any) bool { return line(me) == title })
	select {
	case <-frames:
	case <-time.After(linkPatience):
		t.Error("no frame coordinator_changed")
	}
	asking := panel()
	if len(asking) != 1 {
		t.Fatalf("%v", asking)
	}
	request := asking[0].(map[string]any)
	code := request["code"].(string)
	if request["name"] != "Beverly" || request["address"] != "https://beverly.example.com" || code != beverly.link.Membership().Code {
		t.Errorf("Salem sees %v, and Beverly has the code %s", request, beverly.link.Membership().Code)
	}

	// Ann is no admin.
	yes := `{"code":"` + code + `","approve":true}`
	if _, me := ann.calls("POST", "pc/me", ""); line(me) != "" {
		t.Error("Ann has the line")
	}
	if status, _ := ann.calls("GET", "coordinator", ""); status != 403 {
		t.Errorf("Ann reads who asks: %d", status)
	}
	if status, _ := ann.calls("POST", "admin/coordinator/decide", yes); status != 403 {
		t.Errorf("Ann decides: %d", status)
	}
	// Beverly is not the coordinator's own village.
	if list, told := beverly.link.Requests(); list != nil || told {
		t.Errorf("Beverly is told of %v", list)
	}

	if status, out := jeff.calls("POST", "admin/coordinator/decide", yes); status != 200 || len(out["requests"].([]any)) != 0 {
		t.Fatal(status, out)
	}
	beverly.until("Beverly is in", func(s villagelink.Status) bool {
		return s.Linked && beverly.link.Membership().State == villagelink.Joined
	})
	jeff.until("the line is gone", func(me map[string]any) bool { return line(me) == "" })
	salem.untilListed("Beverly true")
	history, err := two.store.History(t.Context(), 1<<60)
	if err != nil || history[0].Action != "approve" || history[0].Who != "jeff, in the village Salem" {
		t.Errorf("%v, %+v", err, history[0])
	}
}

// The line follows the list, stays over a short break, and goes when nobody can say for a while
// whether it is still right, and at once when this village is not the coordinator's own any more.
func TestTheLineAboutRequests(t *testing.T) {
	t.Parallel()
	known := func(name, code, known string) wire.Request {
		return wire.Request{Code: code, Name: name, Address: "https://" + strings.ToLower(name) + ".example.com", Since: time.Now(), Known: known}
	}
	type step struct {
		say any  // to the village; nil: nothing
		end bool // the connection ends after it
	}
	steps := make(chan step)
	coordinator := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		say := func(v any) {
			data, _ := wire.Encode(v)
			_ = conn.Write(t.Context(), websocket.MessageText, data)
		}
		say(wire.Roads{Type: wire.TypeRoads})
		conn.CloseRead(t.Context())
		for {
			select {
			case <-t.Context().Done():
				return
			case s := <-steps:
				if s.say != nil {
					say(s.say)
				}
				if s.end {
					return
				}
			}
		}
	}))
	defer coordinator.Close()

	repo, _ := mem.NewRepository()
	world, err := sim.LoadWorld(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	world.Settings.VillageName, world.Settings.VillageID = "Salem", "11111111-1111-4111-8111-111111111111"
	link := newVillageLink(world, linkTo(t, "ws"+strings.TrimPrefix(coordinator.URL, "http")+"/link", wire.NewKey()))
	news := newCoordinatorNews(world, link)
	news.pause, news.forget = 5*time.Millisecond, 3*time.Second
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go world.Run(ctx)
	go link.Run(ctx)
	go news.run(ctx)
	title := func() string {
		if s := world.Published(); s != nil && s.Attention != nil {
			for _, l := range s.Attention.Lines {
				return l.Title
			}
		}
		return ""
	}
	until := func(what string, is func() bool) {
		t.Helper()
		for late := time.Now().Add(linkPatience); !is(); time.Sleep(2 * time.Millisecond) {
			if time.Now().After(late) {
				t.Fatalf("it did not happen: %s; the line is %q", what, title())
			}
		}
	}
	list := func(r ...wire.Request) wire.Requests { return wire.Requests{Type: wire.TypeRequests, Requests: r} }
	beverly, lynn := known("Beverly", "K7QM-2XRD", ""), known("Lynn", "0000-0001", wire.KnownRevoked)
	const one = "Beverly would like to join your coordinator"

	steps <- step{say: list(beverly, lynn)}
	until("the line, without Lynn", func() bool { return title() == one })
	ipswich := known("Ipswich", "0000-0002", wire.KnownMember)
	steps <- step{say: list(beverly, ipswich, lynn)}
	until("two", func() bool { return title() == "2 villages would like to join your coordinator" })
	steps <- step{say: list(lynn)}
	until("only one that was revoked", func() bool { return title() == "" })
	steps <- step{say: list(beverly)}
	until("one again", func() bool { return title() == one })

	// A short break.
	steps <- step{end: true}
	until("the break", func() bool { s, _ := link.Status(); return !s.Linked })
	until("the connection", func() bool { s, _ := link.Status(); return s.Linked })
	if title() != one {
		t.Errorf("after a short break the line is %q", title())
	}
	steps <- step{say: list(beverly)}
	until("the list again", func() bool { _, told := link.Requests(); return told })
	time.Sleep(50 * time.Millisecond)
	if title() != one {
		t.Errorf("with the same list the line is %q", title())
	}
	// A coordinator that comes back as an older one, and says nothing about requests.
	began := time.Now()
	steps <- step{end: true}
	until("nobody knows for a while", func() bool { return title() == "" })
	if took := time.Since(began); took < 2*time.Second {
		t.Errorf("it is gone after %s", took)
	}
	steps <- step{say: list(beverly)}
	until("back", func() bool { return title() == one })
	// Not our own any more.
	began = time.Now()
	steps <- step{say: list()}
	until("not our own", func() bool { return title() == "" })
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("it is gone only after %s", took)
	}
	// We leave.
	steps <- step{say: list(beverly)}
	until("once more", func() bool { return title() == one })
	began = time.Now()
	if err := link.Leave(ctx); err != nil {
		t.Fatal(err)
	}
	until("after leaving", func() bool { return title() == "" })
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("it is gone only after %s", took)
	}
}
