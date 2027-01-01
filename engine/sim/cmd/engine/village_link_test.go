package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/httpapi"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Run(m)) }

// linkPatience only ends a test that fails.
const linkPatience = 60 * time.Second

// connected is one engine of TestTwoVillages, as main starts it.
type connected struct {
	t        *testing.T
	name, id string
	world    *sim.World
	link     *villagelink.Link
	got      chan wire.Message
	began    chan struct{} // the handler of "slow" has a message
	hold     chan struct{} // and waits for this
	stop     func()
	diskFull atomic.Bool // no save succeeds
	disk     sync.Mutex  // a save waits while a test has it
	url      string      // of its routes. A bearer token is the login of the same name
	days     *visitDays  // what its llm-memory-api has got of days in other villages
	kinds    *pg.ItemKindsRepo
}

// anyLogin takes each token for the login of the same name.
type anyLogin struct{}

func (anyLogin) Verify(token string) httpapi.VerifyResult {
	if token == "" {
		return httpapi.VerifyResult{Reason: "missing"}
	}
	return httpapi.VerifyResult{Valid: true, User: &httpapi.AuthUser{Username: token, Realms: []string{"salem"}}}
}

// linkTo is for a village that has joined the coordinator at url with this key already. The file
// is as the engine writes it (villagelink/file.go).
func linkTo(t *testing.T, url, key string) villagelink.Config {
	t.Helper()
	dir := t.TempDir()
	file := fmt.Sprintf(`{"state":"joined","address":%q,"key":%q,"since":"2026-12-29T12:00:00Z","answer_read":true}`, url, key)
	if err := os.WriteFile(filepath.Join(dir, "coordinator.json"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	return villagelink.Config{StateDir: dir}
}

func startVillage(t *testing.T, dsn, url, key string) *connected {
	t.Helper()
	return startVillageWith(t, dsn, url, key, &promptReader{kinds: map[string]int{}, spoken: map[string]int{}})
}

// startVillageWith is startVillage with this model for everybody.
func startVillageWith(t *testing.T, dsn, url, key string, model llm.Client) *connected {
	t.Helper()
	return startVillageAt(t, dsn, linkTo(t, url, key), model)
}

// startVillageAt is startVillage with this way to a coordinator, or with none yet.
func startVillageAt(t *testing.T, dsn string, way villagelink.Config, model llm.Client) *connected {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	repo := pg.NewRepository(pool)
	world, err := pg.LoadWorld(t.Context(), repo, true)
	if err != nil {
		t.Fatal(err)
	}
	actionLog := pg.NewActionLogRepo(pool)
	world.SetActionLogSink(actionLog)
	world.Settings.CheckpointInterval = 500 * time.Millisecond // the link waits for the first save
	e := &connected{
		t: t, name: world.Settings.VillageName, id: world.Settings.VillageID, world: world,
		link: newVillageLink(world, way),
		days: &visitDays{}, kinds: pg.NewItemKindsRepo(pool),
		got: make(chan wire.Message, 100), began: make(chan struct{}, 1000), hold: make(chan struct{}),
	}
	e.link.Handle("talk", func(_ context.Context, m wire.Message) { e.got <- m })
	e.link.Handle("slow", func(ctx context.Context, _ wire.Message) {
		e.began <- struct{}{}
		select {
		case <-e.hold:
		case <-ctx.Done():
		}
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	e.url = "http://" + listener.Addr().String()
	stop, done := make(chan struct{}, 1), make(chan error, 1)
	go func() {
		done <- run(runtime{
			HTTPListener: listener, Auth: anyLogin{}, SpriteWriter: pg.NewSpritesRepo(pool), ItemKindWriter: e.kinds,
			World: world, LLMClient: model, VillageLink: e.link,
			ActionLog: actionLog, VisitLog: pg.NewSimPushStore(pool), VisitPush: e.days,
			Save: func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
				if e.diskFull.Load() {
					return errors.New("the disk is full")
				}
				e.disk.Lock()
				defer e.disk.Unlock()
				return pg.SaveWorld(ctx, repo, cp)
			},
		}, stopSignals{force: stop, graceful: make(chan struct{}, 1)})
	}()
	stopped := false
	e.stop = func() {
		if stopped {
			return
		}
		stopped = true
		stop <- struct{}{}
		if err := <-done; err != nil {
			t.Error(err)
		}
		pool.Close()
	}
	t.Cleanup(e.stop)
	return e
}

// until waits until is says yes. It looks at each change of the link, so that no short state is
// missed, and also in between: is may ask the world, which changes without the link (LLM-1667).
func (e *connected) until(what string, is func(villagelink.Status) bool) {
	e.t.Helper()
	late := time.After(linkPatience)
	again := time.NewTicker(20 * time.Millisecond)
	defer again.Stop()
	for {
		s, changed := e.link.Status()
		if is(s) {
			return
		}
		select {
		case <-changed:
		case <-again.C:
		case <-late:
			e.t.Fatalf("%s: it did not happen: %s; %+v", e.name, what, s)
		}
	}
}

func (e *connected) untilRoad(open bool) {
	e.t.Helper()
	e.until(fmt.Sprintf("the road is open: %v", open), func(s villagelink.Status) bool {
		return s.Linked && len(s.Roads) == 1 && s.Roads[0].Open == open
	})
}

// session is the one of the open road.
func (e *connected) session() string {
	s, _ := e.link.Status()
	if len(s.Roads) != 1 {
		e.t.Fatalf("%s: %+v", e.name, s)
	}
	return s.Roads[0].Session
}

// forget drops the messages that have come and that no test has looked at. Without it, a
// second copy of a message from saysUntil would be taken for the next message.
func (e *connected) forget() {
	for {
		select {
		case <-e.got:
		default:
			return
		}
	}
}

// says sends a message to another village and waits until it is there. It must come over
// the present session of the road.
func (e *connected) says(to *connected, text string) {
	e.t.Helper()
	id, err := e.link.Send(to.id, "talk", text)
	if err != nil {
		e.t.Fatalf("%s to %s: %v", e.name, to.name, err)
	}
	select {
	case m := <-to.got:
		if m.From != e.id || m.ID != id || m.Session != to.session() || string(m.Body) != fmt.Sprintf("%q", text) {
			e.t.Errorf("%s got %+v with %s", to.name, m, m.Body)
		}
	case <-time.After(linkPatience):
		e.t.Fatalf("%s did not get %q", to.name, text)
	}
}

// begins waits until the slow handler has a message.
func (e *connected) begins() {
	e.t.Helper()
	select {
	case <-e.began:
	case <-time.After(linkPatience):
		e.t.Fatalf("%s works on no message", e.name)
	}
}

// saysUntil is says after a flood: it sends again until one arrives, as everybody must who
// needs an answer.
func (e *connected) saysUntil(to *connected, text string) {
	e.t.Helper()
	for late := time.Now().Add(linkPatience); time.Now().Before(late); {
		if _, err := e.link.Send(to.id, "talk", text); err != nil && err != villagelink.ErrQueueFull {
			e.t.Fatal(err)
		}
		select {
		case m := <-to.got:
			if m.From != e.id || string(m.Body) != fmt.Sprintf("%q", text) {
				e.t.Errorf("%s got %+v with %s", to.name, m, m.Body)
			}
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	e.t.Fatalf("%s never got %q", to.name, text)
}

// answers asks the world's goroutine something, many times.
func (e *connected) answers() {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(e.t.Context(), linkPatience)
	defer cancel()
	for range 20 {
		if _, err := e.world.SendContext(ctx, sim.Command{Fn: func(*sim.World) (any, error) { return nil, nil }}); err != nil {
			e.t.Fatalf("the world of %s does not answer: %v", e.name, err)
		}
	}
}

// What the village tells of itself is what the alarms of the umbilical see. The clock is
// synctest's.
func TestVillageHealth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo, _ := mem.NewRepository()
		world, err := sim.LoadWorld(t.Context(), repo)
		if err != nil {
			t.Fatal(err)
		}
		saves := &sim.CheckpointHealth{}
		says := func() string {
			var r wire.Report
			villageHealth(world, saves)(&r)
			return fmt.Sprintf("%v %d %d %d", *r.Saved, *r.FailedSaves, *r.WorldTimeouts, *r.StoppedTickers)
		}
		expect := func(want string) {
			t.Helper()
			if got := says(); got != want {
				t.Errorf("saved, failed saves, world timeouts, stopped tickers: %s, want %s", got, want)
			}
		}
		expect("false 0 0 0")
		saves.RecordSuccess(time.Now(), nil)
		expect("true 0 0 0")
		saves.RecordFailure(time.Now(), nil)
		saves.RecordFailure(time.Now(), nil)
		expect("true 2 0 0")
		saves.RecordSuccess(time.Now(), nil)

		// Nobody runs this world, so it answers no question, and no clock in it goes.
		world.RegisterTicker("a clock", time.Minute)
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); sim.RunWorldCommandProbe(ctx, world) }()
		time.Sleep(time.Minute)
		var r wire.Report
		villageHealth(world, saves)(&r)
		if *r.WorldTimeouts < 2 || *r.StoppedTickers != 0 {
			t.Errorf("after a minute: %s", says())
		}
		time.Sleep(10 * time.Minute)
		villageHealth(world, saves)(&r)
		if *r.StoppedTickers != 1 {
			t.Errorf("after ten more: %s", says())
		}
		cancel()
		<-done
	})
}

// twoVillages is what TestTwoVillages and TestRoadSignsOfTwoVillages start from: the
// databases of Salem and Beverly, made from the same starter data, and a coordinator that has
// a road between them.
type twoVillages struct {
	salemDSN, beverlyDSN, url string
	coordinatorDSN            string            // its database
	keys                      map[string]string // by the name of the village
	store                     *coordinator.Store
	// command makes a change in the coordinator, and waits until it is live.
	command func(func() (string, error))
	// look reads a route of the coordinator's umbilical.
	look func(path string, seen any)
}

// twoDatabases makes a Salem and a Beverly from the same starter data, and returns the names
// of the two databases.
func twoDatabases(t *testing.T) (salem, beverly string) {
	t.Helper()
	beverlyDSN := newBeverly(t) // skips in -short mode
	beverly = beverlyDSN[strings.LastIndex(beverlyDSN, "/")+1:]
	beverly, _, _ = strings.Cut(beverly, "?")
	salem = beverly + "_salem"
	pgtest.Exec(t, pgtest.Address(t, "postgres"), "CREATE DATABASE "+salem+" TEMPLATE "+beverly+pgtest.CopyFiles)
	t.Cleanup(func() {
		pgtest.Exec(t, pgtest.Address(t, "postgres"), "DROP DATABASE "+salem+" WITH (FORCE)")
	})
	pgtest.Exec(t, pgtest.Address(t, salem), `UPDATE setting SET value = 'Salem' WHERE key = 'village_name'`)
	pgtest.Exec(t, pgtest.Address(t, salem), `UPDATE setting SET value = gen_random_uuid() WHERE key = 'village_id'`)
	return salem, beverly
}

func newTwoVillages(t *testing.T) twoVillages {
	t.Helper()
	two := newTwoVillagesApart(t)
	two.command(func() (string, error) { return two.store.JoinRoad(t.Context(), "Salem", "Beverly") })
	return two
}

// newTwoVillagesApart is newTwoVillages without a road.
func newTwoVillagesApart(t *testing.T) twoVillages {
	t.Helper()
	return newTwoVillagesWith(t, nil, "Salem", "Beverly")
}

// newTwoVillagesWith is newTwoVillages without a road, and only these have an invitation.
// outside is how the coordinator gets to the addresses of the villages (nil: as always).
func newTwoVillagesWith(t *testing.T, outside *http.Client, invited ...string) twoVillages {
	t.Helper()
	salem, beverly := twoDatabases(t)
	two := newCoordinator(t, outside, invited...)
	two.salemDSN, two.beverlyDSN = pgtest.Address(t, salem), pgtest.Address(t, beverly)
	return two
}

// newCoordinator is the coordinator of newTwoVillagesWith, without the databases of the villages.
func newCoordinator(t *testing.T, outside *http.Client, invited ...string) twoVillages {
	t.Helper()
	coordinatorDSN := pgtest.Database(t)
	pool, err := pgxpool.New(t.Context(), coordinatorDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store, err := coordinator.SetUp(t.Context(), pool, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "ws://" + listener.Addr().String() + "/link"
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	server := coordinator.NewServer(store)
	if err := server.CalledAt(url); err != nil {
		t.Fatal(err)
	}
	if outside != nil {
		server.LookWith(outside)
	}
	look := lookAt(t, server, url)
	go func() { served <- server.Serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
	command := func(f func() (string, error)) {
		t.Helper()
		if live, err := store.Confirm(t.Context(), linkPatience, f); err != nil || !live {
			t.Fatal(live, err)
		}
	}
	keys := map[string]string{}
	for _, name := range invited {
		command(func() (stamp string, err error) {
			keys[name], stamp, err = store.Invite(t.Context(), name, "https://"+strings.ToLower(name)+".example.com")
			return stamp, err
		})
	}
	return twoVillages{url: url, coordinatorDSN: coordinatorDSN, keys: keys, store: store, command: command, look: look}
}

// Two real engines with a village each, and the real coordinator between them, over real
// connections and on a real PostgreSQL (LLM-1543). Both villages come from the same
// starter data, as all installs do. The rows of the walk tables that need no engine are
// tested in packages coordinator and villagelink.
func TestTwoVillages(t *testing.T) {
	t.Parallel()
	two := newTwoVillages(t)
	salemDSN, beverlyDSN, url, keys, store, command := two.salemDSN, two.beverlyDSN, two.url, two.keys, two.store, two.command

	salem := startVillage(t, salemDSN, url, keys["Salem"])
	salem.untilRoad(false)
	if _, err := salem.link.Send("22222222-2222-4222-8222-222222222222", "talk", "hello?"); err != villagelink.ErrImpassable {
		t.Errorf("a message over an impassable road: %v", err)
	}
	beverly := startVillage(t, beverlyDSN, url, keys["Beverly"])
	if salem.name != "Salem" || beverly.name != "Beverly" || salem.id == beverly.id {
		t.Fatalf("%s %s, %s %s", salem.name, salem.id, beverly.name, beverly.id)
	}
	salem.untilRoad(true)
	beverly.untilRoad(true)
	salem.says(beverly, "Good day to you.")
	beverly.says(salem, "And to you.")
	whoTravels(t, two.look, salem, beverly)

	// A flood. Beverly works on the first message, and what comes after it fills her queue
	// until the engine drops the rest. Neither world waits, and the road stays open.
	before, _ := salem.link.Status()
	flood := func() {
		t.Helper()
		if _, err := salem.link.Send(beverly.id, "slow", strings.Repeat("x", 10<<10)); err != nil && err != villagelink.ErrQueueFull {
			t.Fatal(err)
		}
	}
	flood()
	beverly.begins()
	for late := time.Now().Add(linkPatience); ; {
		if s, _ := beverly.link.Status(); s.Dropped > 0 {
			break
		}
		if time.Now().After(late) {
			t.Fatal("Beverly's queue is never full")
		}
		flood()
	}
	salem.answers()
	beverly.answers()
	close(beverly.hold)
	beverly.begins() // with the next one
	beverly.says(salem, "What was that?")
	salem.saysUntil(beverly, "Nothing.")
	if after, _ := salem.link.Status(); !slices.Equal(after.Roads, before.Roads) {
		t.Errorf("the road was shut in between: %+v, %+v", before.Roads, after.Roads)
	}

	// Beverly cannot save. Nobody may travel there, but it stays connected.
	beverly.diskFull.Store(true)
	salem.untilRoad(false)
	beverly.until("the reason", func(s villagelink.Status) bool {
		return s.Linked && s.Insane != nil && s.Insane.Refused == wire.CannotSave
	})
	beverly.diskFull.Store(false)
	salem.untilRoad(true)
	beverly.untilRoad(true)
	if beverly.session() == before.Roads[0].Session {
		t.Error("the road has its old session")
	}
	// What came before the road was shut is here already. From now on, a message of the old
	// session would be a fault, and says finds it.
	beverly.forget()
	salem.says(beverly, "Is it mended?")

	// An engine stops, and comes back from its database.
	beverly.stop()
	salem.untilRoad(false)
	beverly = startVillage(t, beverlyDSN, url, keys["Beverly"])
	salem.untilRoad(true)
	beverly.untilRoad(true)
	salem.says(beverly, "There you are.")

	// Its key is revoked. Its people live on.
	command(func() (string, error) { return store.Revoke(t.Context(), "Beverly") })
	salem.untilRoad(false)
	beverly.until("the refusal", func(s villagelink.Status) bool {
		return !s.Linked && len(s.Roads) == 0 && s.LastFailure != nil && s.LastFailure.Refused == wire.WrongKey
	})
	beverly.answers()
}
