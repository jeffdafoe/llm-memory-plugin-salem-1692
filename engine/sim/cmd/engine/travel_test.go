package main

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
)

// travelersMind chooses a journey as soon as the prompt speaks of one and the tool is there.
// Everybody else does nothing.
type travelersMind struct {
	promptReader
	travels int             // how often he chose it
	tool    map[string]bool // to whom it was offered
	section map[string]bool // who read of a journey that he could choose
	news    string          // what somebody else read of him while he was away
}

var aVillageToSee = regexp.MustCompile(`you could go and see (\w+) for once`)

func (m *travelersMind) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(req.Tools) == 0 {
		return llm.Response{Content: "nothing notable"}, nil
	}
	name, args := "done", map[string]any{}
	village := aVillageToSee.FindStringSubmatch(req.EphemeralContext)
	offered := slices.ContainsFunc(req.Tools, func(t llm.ToolSpec) bool { return t.Name == "travel" })
	if village != nil {
		m.section[req.SimActorID] = true
	}
	if offered {
		m.tool[req.SimActorID] = true
	}
	if village != nil && offered && req.Messages[0].Role == llm.RoleUser {
		name, args = "travel", map[string]any{"village": village[1], "nights": 1, "say": "I am off to see the world."}
		m.travels++
	}
	if _, line, ok := strings.Cut(req.EphemeralContext, "## Away from the village\n"); ok {
		m.news, _, _ = strings.Cut(line, "\n")
	}
	raw, err := json.Marshal(args)
	return llm.Response{ToolCalls: []llm.RawToolCall{{ID: "1", Name: name, Arguments: raw}}}, err
}

// TestAVillagerSetsOut is LLM-1551 in the real engine on an artificial clock. In a village
// without a road sign nobody reads of a journey. With one a hand of the village chooses it,
// walks to the sign on his own feet, and the engine is stopped and started on the way. At the
// sign he chooses once more, the journey begins, and his neighbors know of it. The other village
// is only a road that is open and nobody at its end, so he is home again after a quarter of an
// hour.
func TestAVillagerSetsOut(t *testing.T) {
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}
	t.Parallel()
	dsn := newBeverly(t)
	const lynn = "22222222-2222-4222-8222-222222222222"
	synctest.Test(t, func(t *testing.T) {
		loc, err := time.LoadLocation(sim.DefaultTimezone)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Until(time.Date(2026, time.October, 6, 9, 0, 0, 0, loc)))
		pool, err := pgxpool.New(t.Context(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		repo := pg.NewRepository(pool)
		mind := &travelersMind{promptReader: promptReader{kinds: map[string]int{}, spoken: map[string]int{}}, tool: map[string]bool{}, section: map[string]bool{}}
		var who sim.ActorID

		// from starts the engine from its last save and lets it run until something is true.
		from := func(first func(*sim.World) error, until func(*sim.World) bool, late time.Duration) (reached bool) {
			t.Helper()
			world, err := pg.LoadWorld(t.Context(), repo, true)
			if err != nil {
				t.Fatal(err)
			}
			stop, done := make(chan struct{}, 1), make(chan error, 1)
			go func() {
				done <- run(runtime{World: world, LLMClient: mind, Save: func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
					return pg.SaveWorld(ctx, repo, cp)
				}}, stopSignals{force: stop, graceful: make(chan struct{}, 1)})
			}()
			ask := func(f func(*sim.World) (any, error)) any {
				res, err := world.Send(sim.Command{Fn: f})
				if err != nil {
					t.Fatal(err)
				}
				return res
			}
			if first != nil {
				world.SetVillageRoads([]sim.VillageRoad{{VillageID: lynn, Name: "Lynn", Open: true, Session: "1"}}, true)
				ask(func(w *sim.World) (any, error) { return nil, first(w) })
				// The journeys see the road first: what was said before a road opened is forgotten.
				ask(func(w *sim.World) (any, error) { return sim.TendJourneys(time.Now()).Fn(w) })
				ask(func(w *sim.World) (any, error) {
					terms, _ := json.Marshal(sim.JourneyBody{Kinds: []sim.ItemKind{"bread"}, MaxCoins: 300, MaxGoods: 40})
					return sim.HearJourney(lynn, "journey_terms", terms, time.Now()).Fn(w)
				})
			}
			for end := time.Now().Add(late); !reached && time.Now().Before(end); {
				time.Sleep(time.Second)
				reached = ask(func(w *sim.World) (any, error) { return until(w), nil }).(bool)
			}
			if p := world.CommandPanicHealthSnapshot(); p.Count != 0 {
				t.Errorf("the engine recovered from %d panics: %+v", p.Count, p)
			}
			stop <- struct{}{}
			if err := <-done; err != nil {
				t.Error(err)
			}
			return reached
		}

		from(nil, func(w *sim.World) bool { w.Settings.TravelEveryDays = 1; return false }, 30*time.Minute)
		if len(mind.tool) != 0 || len(mind.section) != 0 || len(mind.kinds) != 0 {
			t.Fatalf("without a road sign %v are offered a journey and %v read of one", mind.tool, mind.section)
		}

		if !from(func(w *sim.World) error {
			road, err := roadInTheWest(w)
			if err != nil {
				return err
			}
			at := sim.TilePos{X: road.X + 3, Y: road.Y}.Center()
			made, err := sim.CreateVillageObject(signPostAsset, at.X, at.Y, "", "the test").Fn(w)
			if err != nil {
				return err
			}
			if _, err := sim.SetRoadSign(made.(sim.CreateObjectResult).Object.ID, []string{lynn}, false, time.Now()).Fn(w); err != nil {
				return err
			}
			for id, a := range w.Actors { // one hand has the coins for it, and nobody else
				_, hand := a.Attributes[sim.AttrWorker]
				if a.Coins = min(a.Coins, 10); hand && a.WorkStructureID == "" && a.HomeStructureID != "" && (who == "" || id < who) {
					who = id
				}
			}
			if a := w.Actors[who]; a != nil {
				a.Coins = 60
				for _, other := range w.Actors {
					if other.Acquaintances == nil {
						other.Acquaintances = map[string]sim.Acquaintance{}
					}
					other.Acquaintances[a.DisplayName] = sim.Acquaintance{}
				}
			}
			return nil
		}, func(w *sim.World) bool {
			return who != "" && w.Actors[who].TravelPlan != nil && w.Actors[who].MoveIntent != nil
		}, 4*time.Hour) {
			t.Fatalf("nobody sets out: the tool was offered to %v", mind.tool)
		}
		if len(mind.tool) != 1 || !mind.tool[string(who)] || len(mind.section) != 1 || !mind.section[string(who)] {
			t.Errorf("%s has the coins; offered to %v, read by %v", who, mind.tool, mind.section)
		}

		var cameToSign, left time.Time
		if !from(func(w *sim.World) error {
			if a := w.Actors[who]; a.TravelPlan != nil {
				t.Error("the plan is not in memory only")
			}
			return nil
		}, func(w *sim.World) bool {
			if a := w.Actors[who]; a != nil {
				if p := a.TravelPlan; p != nil && !p.AtSign.IsZero() && cameToSign.IsZero() {
					cameToSign = p.AtSign
				}
				return !left.IsZero() // home again
			}
			if left.IsZero() {
				left = w.AwayActors[who].Away.Since
				for id, a := range w.Actors { // the neighbors think of something
					if a.LLMAgent != "" && a.VisitorState == nil {
						_, _ = sim.NudgeActor(id, sim.BasicWarrantReason{K: sim.WarrantKindAdmin}, time.Now()).Fn(w)
					}
				}
			}
			return false
		}, 5*time.Hour) {
			t.Fatalf("he does not leave and come home. He chose it %d times", mind.travels)
		}
		if wait := left.Sub(cameToSign); wait < 0 || wait > sim.RoadTickInterval+time.Second {
			t.Errorf("he waits %s at the sign", wait)
		}
		if mind.travels != 2 {
			t.Errorf("he chose it %d times, want once before the restart and once after it", mind.travels)
		}
		if away := time.Since(left); away < sim.HomeWait || away > sim.HomeWait+time.Minute { // W14: Lynn never asks for him
			t.Errorf("he is home after %s", away)
		}
		if !strings.Contains(mind.news, " left for Lynn ") || !strings.HasSuffix(mind.news, "to stay there for one night, and is expected back tomorrow.") {
			t.Errorf("his neighbors read %q", mind.news)
		}
		t.Logf("he chose it %d times, came to the sign at %s and left at %s. A neighbor reads: %s", mind.travels, cameToSign.In(loc).Format(time.TimeOnly), left.In(loc).Format(time.TimeOnly), mind.news)
	})
}
