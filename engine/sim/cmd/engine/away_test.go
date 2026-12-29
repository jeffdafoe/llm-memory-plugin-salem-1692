package main

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
)

// TestVillageWithoutItsShopkeeper runs the whole engine, with all that ticks in it, while
// the man who supplies everybody is on a journey (LLM-1542). It is stopped and started
// from its own save with him away, and then he comes home.
//
//	FULL_DAY=1 go test ./sim/cmd/engine -run TestVillageWithoutItsShopkeeper -v -timeout 40m
//
// has him away for a whole day. Without it he is away for some minutes of the afternoon.
func TestVillageWithoutItsShopkeeper(t *testing.T) {
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}
	part := 4 * time.Minute
	if os.Getenv("FULL_DAY") != "" {
		part = 12 * time.Hour
	}
	dsn := newBeverly(t)
	old := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(old)

	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(time.Date(2026, time.October, 6, 19, 0, 0, 0, time.UTC))) // 3 in the afternoon
		pool, err := pgxpool.New(t.Context(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		repo := pg.NewRepository(pool)
		model := &awayWatcher{promptReader: promptReader{kinds: map[string]int{}, spoken: map[string]int{}}, turns: map[string]*awayTurns{}}
		// runFor starts the engine from its last save, runs it, and stops it, which saves.
		// The turns are counted under phase as soon as the command has run and every turn
		// from before it is over; without a command, from the start.
		runFor := func(phase string, length time.Duration, then sim.Command) {
			t.Helper()
			world, err := pg.LoadWorld(t.Context(), repo, true)
			if err != nil {
				t.Fatalf("the engine does not start: %v", err)
			}
			if then.Fn == nil {
				model.count(phase)
			}
			stop, done := make(chan struct{}, 1), make(chan error, 1)
			go func() {
				done <- run(runtime{World: world, LLMClient: model, Save: func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
					err := pg.SaveWorld(ctx, repo, cp)
					// The stop cancels a save that is under way, and makes the final one after it.
					if err != nil && !errors.Is(ctx.Err(), context.Canceled) {
						t.Errorf("a save failed: %v", err)
					}
					return err
				}}, stopSignals{force: stop, graceful: make(chan struct{}, 1)})
			}()
			time.Sleep(10 * time.Second)
			if then.Fn != nil {
				if _, err := world.Send(then); err != nil {
					t.Fatal(err)
				}
			}
			synctest.Wait() // until all goroutines of the engine wait for something
			model.count(phase)
			time.Sleep(length)
			model.count("")
			if p := world.CommandPanicHealthSnapshot(); p.Count != 0 {
				t.Errorf("the engine recovered from %d panics: %+v", p.Count, p)
			}
			stop <- struct{}{}
			if err := <-done; err != nil {
				t.Error(err)
			}
		}

		// The new install has no shared past: give everybody his acquaintance.
		var keeper *sim.Actor
		runFor("", 0, sim.Command{Fn: func(w *sim.World) (any, error) {
			var ids []sim.ActorID
			for id, a := range w.Actors {
				if st := w.VillageObjects[sim.VillageObjectID(a.WorkStructureID)]; st != nil && st.HasTag(sim.TagDistributor) {
					ids = append(ids, id)
				}
			}
			keeper = sim.CloneActor(w.Actors[slices.MinFunc(ids, cmp.Compare[sim.ActorID])])
			for id, a := range w.Actors {
				if id != keeper.ID && a.Kind != sim.KindDecorative {
					if a.Acquaintances == nil {
						a.Acquaintances = map[string]sim.Acquaintance{}
					}
					a.Acquaintances[keeper.DisplayName] = sim.Acquaintance{}
				}
			}
			return nil, nil
		}})

		model.watch(keeper)
		runFor("away", part, sim.SendAway(keeper.ID, 5, nil, time.Now().UTC()))
		runFor("away after a restart", part, sim.Command{})

		from := make(chan sim.Position, 1)
		runFor("home", part, sim.Command{Fn: func(w *sim.World) (any, error) {
			res, err := sim.BringBack(keeper.ID, time.Now().UTC()).Fn(w)
			if err == nil {
				from <- w.Actors[keeper.ID].Pos
			}
			return res, err
		}})
		for _, phase := range []string{"away", "away after a restart", "home"} {
			n, home := model.turns[phase], phase == "home"
			if n == nil || n.others == 0 || (n.his > 0) != home || (n.told > 0) == home {
				t.Errorf("%s: %+v; want turns of the others always, his only at home, and the others told only while he is away", phase, n)
			}
			t.Logf("%s: %+v", phase, n)
		}
		world, err := pg.LoadWorld(t.Context(), repo, true)
		if err != nil {
			t.Fatal(err)
		}
		home := world.Actors[keeper.ID]
		if home == nil || home.RestockPolicy == nil || home.WorkStructureID != keeper.WorkStructureID || home.Coins < 5 {
			t.Errorf("he came home as %+v", home)
		}
		t.Logf("%s came in at %v", keeper.DisplayName, <-from)
	})
}

// awayWatcher is the model. It counts who takes a turn in each phase, and how many of the
// others read that the man it watches is away.
type awayWatcher struct {
	promptReader
	amu   sync.Mutex
	man   *sim.Actor
	phase string // "" = not counted
	turns map[string]*awayTurns
}

type awayTurns struct{ his, others, told int }

func (m *awayWatcher) watch(a *sim.Actor) {
	m.amu.Lock()
	defer m.amu.Unlock()
	m.man = a
}

func (m *awayWatcher) count(phase string) {
	m.amu.Lock()
	defer m.amu.Unlock()
	m.phase = phase
}

func (m *awayWatcher) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	m.note(req)
	return m.promptReader.Complete(ctx, req)
}

func (m *awayWatcher) note(req llm.Request) {
	m.amu.Lock()
	defer m.amu.Unlock()
	if m.phase == "" || m.man == nil || len(req.Tools) == 0 {
		return
	}
	n := m.turns[m.phase]
	if n == nil {
		n = &awayTurns{}
		m.turns[m.phase] = n
	}
	if req.SimActorID == string(m.man.ID) {
		n.his++
		return
	}
	n.others++
	prompt := req.StableContext + req.EphemeralContext
	for _, msg := range req.Messages {
		prompt += msg.Content
	}
	if strings.Contains(prompt, m.man.DisplayName+" left the village ") {
		n.told++
	}
}
