package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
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
	hold     chan struct{} // the handler of "slow" waits for it
	stop     func()
}

func startVillage(t *testing.T, dsn, url, key string) *connected {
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
	e := &connected{
		t: t, name: world.Settings.VillageName, id: world.Settings.VillageID, world: world,
		link: newVillageLink(world, url, key),
		got:  make(chan wire.Message, 100), hold: make(chan struct{}),
	}
	e.link.Handle("talk", func(_ context.Context, m wire.Message) { e.got <- m })
	e.link.Handle("slow", func(ctx context.Context, _ wire.Message) {
		select {
		case <-e.hold:
		case <-ctx.Done():
		}
	})
	stop, done := make(chan struct{}, 1), make(chan error, 1)
	go func() {
		done <- run(runtime{
			World: world, LLMClient: &promptReader{kinds: map[string]int{}, spoken: map[string]int{}}, VillageLink: e.link,
			Save: func(ctx context.Context, cp *sim.CheckpointSnapshot) error { return pg.SaveWorld(ctx, repo, cp) },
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

func (e *connected) until(what string, is func(villagelink.Status) bool) {
	e.t.Helper()
	late := time.After(linkPatience)
	for {
		s, changed := e.link.Status()
		if is(s) {
			return
		}
		select {
		case <-changed:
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

// says sends a message to another village and waits until it is there.
func (e *connected) says(to *connected, text string) {
	e.t.Helper()
	id, err := e.link.Send(to.id, "talk", text)
	if err != nil {
		e.t.Fatalf("%s to %s: %v", e.name, to.name, err)
	}
	select {
	case m := <-to.got:
		if m.From != e.id || m.ID != id || string(m.Body) != fmt.Sprintf("%q", text) {
			e.t.Errorf("%s got %+v with %s", to.name, m, m.Body)
		}
	case <-time.After(linkPatience):
		e.t.Fatalf("%s did not get %q", to.name, text)
	}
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

// Two real engines with a village each, and the real coordinator between them, over real
// connections and on a real PostgreSQL (LLM-1543). Both villages come from the same
// starter data, as all installs do. The rows of the walk tables that need no engine are
// tested in packages coordinator and villagelink.
func TestTwoVillages(t *testing.T) {
	beverlyDSN := newBeverly(t) // skips in -short mode
	old := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(old)
	from := beverlyDSN[strings.LastIndex(beverlyDSN, "/")+1:]
	from, _, _ = strings.Cut(from, "?")
	pgtest.Exec(t, pgtest.Address(t, "postgres"), "CREATE DATABASE salem_of_two TEMPLATE "+from)
	salemDSN := pgtest.Address(t, "salem_of_two")
	pgtest.Exec(t, salemDSN, `UPDATE setting SET value = 'Salem' WHERE key = 'village_name'`)
	pgtest.Exec(t, salemDSN, `UPDATE setting SET value = gen_random_uuid() WHERE key = 'village_id'`)

	pool, err := pgxpool.New(t.Context(), pgtest.Database(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store, err := coordinator.OpenStore(t.Context(), pool, t.TempDir())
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
	go func() { served <- coordinator.NewServer(store).Serve(ctx, listener) }()
	defer func() {
		cancel()
		if err := <-served; err != nil {
			t.Error(err)
		}
	}()
	command := func(f func() (string, error)) {
		t.Helper()
		if live, err := store.Confirm(t.Context(), linkPatience, f); err != nil || !live {
			t.Fatal(live, err)
		}
	}
	keys := map[string]string{}
	for _, name := range []string{"Salem", "Beverly"} {
		command(func() (stamp string, err error) {
			keys[name], stamp, err = store.Invite(t.Context(), name, "https://"+strings.ToLower(name)+".example.com")
			return stamp, err
		})
	}
	command(func() (string, error) { return store.JoinRoad(t.Context(), "Salem", "Beverly") })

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

	// A flood. Beverly works on the first message and does not come to the others. Neither
	// world waits, and the road stays open.
	for range 300 {
		if _, err := salem.link.Send(beverly.id, "slow", strings.Repeat("x", 20<<10)); err != nil && err != villagelink.ErrQueueFull {
			t.Fatal(err)
		}
	}
	salem.answers()
	beverly.answers()
	close(beverly.hold)
	salem.until("all went out", func(s villagelink.Status) bool { return s.Sent > 1 })
	salem.untilRoad(true)
	beverly.says(salem, "What was that?")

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

	// A village without the setting has no link.
	if newVillageLink(salem.world, "", keys["Salem"]) != nil {
		t.Error("a link without an address")
	}
}
