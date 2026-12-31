package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// theInternet leads each host name to an engine of the test. nginx passes /api on in a real one.
type theInternet struct {
	mu      sync.Mutex
	engines map[string]string // host → the address of its engine
}

func (n *theInternet) leads(host, engine string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.engines[host] = engine
}

func (n *theInternet) RoundTrip(r *http.Request) (*http.Response, error) {
	n.mu.Lock()
	engine := n.engines[r.URL.Host]
	n.mu.Unlock()
	to, err := url.Parse(engine)
	if err != nil || engine == "" {
		return nil, errors.New("nobody is there")
	}
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = to.Scheme, to.Host
	return http.DefaultTransport.RoundTrip(r)
}

// request is one entry of the coordinator's GET /api/requests.
type request struct{ Code, Name, Address, Known string }

// decide approves or refuses, as the owner of the coordinator does.
func (two twoVillages) decide(t *testing.T, what, code string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"code": code})
	address := strings.TrimSuffix(strings.Replace(two.url, "ws:", "http:", 1), "/link") + "/api/requests/" + what
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if text, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d %s", what, resp.StatusCode, text)
	}
}

// Two real engines and the real coordinator (LLM-1638). Beverly has no coordinator. Its owner
// asks one, is refused and reads that, asks again and is let in, and a road opens. All of this
// without a new start. Then it starts again, loses its key, and leaves.
func TestAVillageJoinsByItsAddress(t *testing.T) {
	t.Parallel()
	net := &theInternet{engines: map[string]string{}}
	two := newTwoVillagesWith(t, &http.Client{Transport: net}, "Salem")
	salem := startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	model := &promptReader{kinds: map[string]int{}, spoken: map[string]int{}}
	way := villagelink.Config{StateDir: t.TempDir(), VillageAddress: "https://beverly.example.com", AskEvery: 100 * time.Millisecond}
	start := func() *connected {
		e := startVillageAt(t, two.beverlyDSN, way, model)
		net.leads("beverly.example.com", e.url)
		return e
	}
	beverly := start()
	state := func(want villagelink.State) villagelink.Membership {
		t.Helper()
		beverly.until(string(want), func(villagelink.Status) bool { return beverly.link.Membership().State == want })
		return beverly.link.Membership()
	}
	setting := func() string {
		return ask(beverly, func(w *sim.World) (string, error) { return w.Settings.CoordinatorAddress, nil })
	}
	// asks joins, and returns what the owner of the coordinator sees of it.
	asks := func() request {
		t.Helper()
		if err := beverly.link.Join(t.Context(), two.url, villagelink.Key{}); err != nil {
			t.Fatal(err)
		}
		beverly.until("the code", func(villagelink.Status) bool { return beverly.link.Membership().Code != "" })
		var list struct{ Requests []request }
		two.look("/api/requests", &list)
		if len(list.Requests) != 1 || list.Requests[0].Code != beverly.link.Membership().Code || list.Requests[0].Name != "Beverly" || list.Requests[0].Address != "https://beverly.example.com" {
			t.Fatalf("the owner sees %+v, and Beverly has the code %s", list.Requests, beverly.link.Membership().Code)
		}
		return list.Requests[0]
	}
	if m := beverly.link.Membership(); m.State != villagelink.None || setting() != "" {
		t.Fatalf("at first: %+v", m)
	}

	first := asks()
	if first.Known != "" || setting() != two.url {
		t.Errorf("a new village: known %q, and the setting is %q", first.Known, setting())
	}
	two.decide(t, "refuse", first.Code)
	if m := state(villagelink.Declined); m.AnswerRead || m.Code != "" {
		t.Errorf("refused: %+v", m)
	}
	beverly.answers()

	if err := beverly.link.Leave(t.Context()); err != nil {
		t.Fatal(err)
	}
	second := asks()
	if second.Code == first.Code {
		t.Error("it came with the key that was refused")
	}
	two.decide(t, "approve", second.Code)
	state(villagelink.Joined)
	beverly.untilListed("Salem true")
	salem.untilListed("Beverly true")
	signOfBeverly, _ := beverly.putSign(salem.id)
	salem.putSign(beverly.id)
	beverly.untilWorldKnows(salem.id, true)
	salem.untilWorldKnows(beverly.id, true)
	salem.says(beverly, "Welcome.")

	// The key is in no answer that anybody can read, and in no setting.
	beverly.stop()
	key := keyIn(t, way.StateDir)
	db, err := pgx.Connect(t.Context(), two.beverlyDSN)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(t.Context(), `SELECT key, value FROM setting`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name, value string
		if err := rows.Scan(&name, &value); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(value, key) || name == sim.CoordinatorAddressSettingKey && value != two.url {
			t.Errorf("the setting %s", name)
		}
	}
	if err := errors.Join(rows.Err(), db.Close(t.Context())); err != nil {
		t.Fatal(err)
	}

	// A new start goes on with it.
	beverly = start()
	beverly.untilWorldKnows(salem.id, true)

	// C5: the file is lost. The village knows that, and the same coordinator lets it in again.
	beverly.stop()
	way.StateDir = t.TempDir()
	beverly = start()
	if m := beverly.link.Membership(); m.State != villagelink.Lost || m.Address != two.url {
		t.Errorf("without its file: %+v", m)
	}
	if again := asks(); again.Known != "member" {
		t.Errorf("a village that has lost its key is %q", again.Known)
	} else {
		two.decide(t, "approve", again.Code)
	}
	beverly.untilWorldKnows(salem.id, true)

	// It leaves. The sign stays, and its road is impassable.
	if err := beverly.link.Leave(t.Context()); err != nil {
		t.Fatal(err)
	}
	if m := state(villagelink.None); m.Unconfirmed != "" {
		t.Errorf("after it left: %+v", m)
	}
	// The engine empties the setting just after the state, and that is no change of the link.
	beverly.until("the empty setting", func(villagelink.Status) bool { return setting() == "" })
	if why := ask(beverly, func(w *sim.World) (error, error) { return w.JourneyTo(salem.id), nil }); why == nil {
		t.Error("somebody can go there after that")
	}
	if leads := ask(beverly, func(w *sim.World) (int, error) { return len(w.VillageObjects[signOfBeverly].LeadsTo), nil }); leads != 1 {
		t.Error("the sign is gone")
	}
	salem.untilState(beverly.id, sim.ConnectionShut) // it is in the list no more
	beverly.answers()
}

// The setting follows the file (C6), and a village that only has the setting has lost its key
// (C5, C7: a copy of the database that starts elsewhere). An engine that dies after the village has
// left, and before the next save, has the old setting in its database.
func TestTheSettingFollowsTheFile(t *testing.T) {
	const here, before = "wss://world.example.com/link", "wss://old.example.com/link"
	for what, tc := range map[string]struct {
		file          villagelink.State // "": there is none
		setting, want string
		state         villagelink.State
	}{
		"nothing":                     {"", "", "", villagelink.None},
		"both":                        {villagelink.Joined, here, here, villagelink.Joined},
		"an older database":           {villagelink.Joined, before, here, villagelink.Joined},
		"a database from before that": {villagelink.Joined, "", here, villagelink.Joined},
		"no file":                     {"", here, here, villagelink.Lost},
		"left after the last save":    {villagelink.None, here, "", villagelink.None},
	} {
		repo, _ := mem.NewRepository()
		world, err := sim.LoadWorld(t.Context(), repo)
		if err != nil {
			t.Fatal(err)
		}
		world.Settings.CoordinatorAddress = tc.setting
		way := villagelink.Config{StateDir: t.TempDir()}
		switch tc.file {
		case villagelink.Joined:
			way = linkTo(t, here, wire.NewKey())
		case villagelink.None:
			if err := os.WriteFile(filepath.Join(way.StateDir, "coordinator.json"), []byte(`{"state":"none","since":"2026-12-30T12:00:00Z","answer_read":true}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		link := newVillageLink(world, way)
		if m := link.Membership(); m.State != tc.state || m.Address != tc.want || world.Settings.CoordinatorAddress != tc.want {
			t.Errorf("%s: %+v, and the setting is %q", what, m, world.Settings.CoordinatorAddress)
		}
	}
}

func TestVillageAddress(t *testing.T) {
	for raw, want := range map[string]string{
		"https://village.example.com": "https://village.example.com", "https://Village.Example.com/": "https://village.example.com",
		"": "", "village.example.com": "", "http://village.example.com": "", "https://village.example.com:8443": "", "https://": "", "https://a.example.com/x": "", "https://me:pw@a.example.com": "",
	} {
		if got := villageAddress(raw); got != want {
			t.Errorf("%q becomes %q", raw, got)
		}
	}
}

// Who keeps a village from leaving: our people on a journey, and guests, also one who is held.
// Not somebody whom an operator took out of the village without another one.
func TestWhoIsBetweenVillages(t *testing.T) {
	const salem = "11111111-1111-4111-8111-111111111111"
	repo, _ := mem.NewRepository()
	world, err := sim.LoadWorld(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	world.Settings.VillageName, world.Settings.VillageID = "Beverly", "22222222-2222-4222-8222-222222222222"
	k := newJourneyKeeper(world, newVillageLink(world, villagelink.Config{}), nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go world.Run(ctx)
	is := func(when string, away, guests int) {
		t.Helper()
		b, err := k.between(ctx)
		if err != nil || len(b.Away) != away || len(b.Guests) != guests || world.AnybodyBetweenVillages() != (away+guests > 0) || idle(world, k.link) != (away+guests == 0) {
			t.Errorf("%s: %+v, %v", when, b, err)
		}
	}
	do := func(f func(w *sim.World) error) {
		t.Helper()
		if _, err := world.SendContext(ctx, sim.Command{Fn: func(w *sim.World) (any, error) { return nil, f(w) }}); err != nil {
			t.Fatal(err)
		}
	}
	is("nobody", 0, 0)
	do(func(w *sim.World) error {
		w.AwayActors["josiah"] = &sim.Actor{ID: "josiah", DisplayName: "Josiah Thorne", Away: &sim.AwayRecord{Status: sim.AwayTraveling, Since: time.Now()}}
		return nil
	})
	is("away without another village", 0, 0)
	do(func(w *sim.World) error {
		w.AwayActors["josiah"].Away.Trip = &sim.Trip{ID: "44444444-4444-4444-8444-444444444444", VillageID: salem, VillageName: "Salem"}
		return nil
	})
	is("on a journey", 1, 0)
	do(func(w *sim.World) error {
		in := sim.GuestArrival{Name: "Tobias Reed", Mark: sim.GuestMark{VillageID: salem, VillageName: "Salem", HomeActorID: "33333333-3333-4333-8333-333333333333", Trip: "55555555-5555-4555-8555-555555555555"}}
		_, err := sim.GuestArrives(in, time.Now().UTC()).Fn(w)
		return err
	})
	is("and a guest", 1, 1)
	b, _ := k.between(ctx)
	if b.Away[0] != (villagelink.Traveler{Name: "Josiah Thorne", Village: "Salem"}) || b.Guests[0] != (villagelink.Traveler{Name: "Tobias Reed", Village: "Salem"}) {
		t.Errorf("%+v", b)
	}
	do(func(w *sim.World) error { _, err := sim.TendJourneys(time.Now()).Fn(w); return err })
	is("who is held, for he has no lease", 1, 1)
	do(func(w *sim.World) error {
		clear(w.AwayActors)
		clear(w.Actors)
		w.Actors["ann"] = &sim.Actor{ID: "ann", DisplayName: "Ann Hale", Kept: []sim.KeptGood{{From: salem}}}
		return nil
	})
	if world.AnybodyBetweenVillages() || idle(world, k.link) {
		t.Error("something is kept for somebody, and nobody looks after it")
	}
}

// keyIn is the key in the file.
func keyIn(t *testing.T, dir string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(dir, "coordinator.json"))
	var f struct{ Key string }
	if err = errors.Join(err, json.Unmarshal(text, &f)); err != nil || len(f.Key) != 64 {
		t.Fatalf("the file has a key of %d letters: %v", len(f.Key), err)
	}
	return f.Key
}
