package main

import (
	"cmp"
	"context"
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
		model := &awayWatcher{promptReader: promptReader{kinds: map[string]int{}, spoken: map[string]int{}}, turns: map[string]int{}}
		// runFor starts the engine from its last save, runs it, and stops it, which saves.
		runFor := func(length time.Duration, then sim.Command) {
			t.Helper()
			world, err := pg.LoadWorld(t.Context(), repo, true)
			if err != nil {
				t.Fatalf("the engine does not start: %v", err)
			}
			stop, done := make(chan struct{}, 1), make(chan error, 1)
			go func() {
				done <- run(runtime{World: world, LLMClient: model, Save: func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
					err := pg.SaveWorld(ctx, repo, cp)
					if err != nil {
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
			time.Sleep(length)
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
		runFor(0, sim.Command{Fn: func(w *sim.World) (any, error) {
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
		runFor(part, sim.SendAway(keeper.ID, 5, nil, time.Now().UTC()))
		runFor(part, sim.Command{}) // started again with him away
		if model.turns[string(keeper.ID)] > 0 {
			t.Errorf("%s took %d turns while away", keeper.DisplayName, model.turns[string(keeper.ID)])
		}
		if model.others == 0 || model.told == 0 {
			t.Errorf("%d turns of the others, %d of them told that he is away: this shows nothing", model.others, model.told)
		}
		model.watch(nil)

		from := make(chan sim.Position, 1)
		runFor(part, sim.Command{Fn: func(w *sim.World) (any, error) {
			res, err := sim.BringBack(keeper.ID, time.Now().UTC()).Fn(w)
			if err == nil {
				from <- w.Actors[keeper.ID].Pos
			}
			return res, err
		}})
		if model.turns[string(keeper.ID)] == 0 {
			t.Errorf("%s is home and has taken no turn", keeper.DisplayName)
		}
		world, err := pg.LoadWorld(t.Context(), repo, true)
		if err != nil {
			t.Fatal(err)
		}
		home := world.Actors[keeper.ID]
		if home == nil || home.RestockPolicy == nil || home.WorkStructureID != keeper.WorkStructureID || home.Coins < 5 {
			t.Errorf("he came home as %+v", home)
		}
		t.Logf("%s came in at %v; %d turns of the others while he was away", keeper.DisplayName, <-from, model.others)
	})
}

// awayWatcher is the model. It counts who takes a turn, and how many read that the man it
// watches is away.
type awayWatcher struct {
	promptReader
	amu          sync.Mutex
	gone         *sim.Actor
	turns        map[string]int
	others, told int
}

func (m *awayWatcher) watch(a *sim.Actor) {
	m.amu.Lock()
	defer m.amu.Unlock()
	m.gone = a
}

func (m *awayWatcher) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	m.amu.Lock()
	m.turns[req.SimActorID]++
	if m.gone != nil && len(req.Tools) > 0 {
		m.others++
		prompt := req.StableContext + req.EphemeralContext
		for _, msg := range req.Messages {
			prompt += msg.Content
		}
		if strings.Contains(prompt, m.gone.DisplayName+" left the village ") {
			m.told++
		}
	}
	m.amu.Unlock()
	return m.promptReader.Complete(ctx, req)
}
