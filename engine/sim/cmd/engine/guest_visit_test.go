package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/handlers"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
)

const salemOfTheGuest = "11111111-1111-4111-8111-111111111111"

// TestAGuestsVisit runs a whole visit in the real engine on an artificial clock (LLM-1547).
// Josiah Thorne of Salem comes to Beverly in the evening, takes a bed, buys bread, sleeps, and
// walks to the Salem road in the morning. The engine is stopped while he sleeps and started
// from its save.
//
// His mind is a few rules that act only on what the prompt says and on the tools that it
// offers (visitorsMind). So each step shows that the prompt has what he needs for it, in the
// words that the tools take, and that he is woken often enough to do it.
func TestAGuestsVisit(t *testing.T) {
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}
	dsn := newBeverly(t)
	old := log.Writer()
	log.SetOutput(io.Discard)
	if os.Getenv("VISIT_LOG") != "" {
		log.SetOutput(old)
	}
	defer log.SetOutput(old)

	synctest.Test(t, func(t *testing.T) {
		loc, err := time.LoadLocation(sim.DefaultTimezone)
		if err != nil {
			t.Fatal(err)
		}
		clock := func(day, hour, minute int) time.Time {
			return time.Date(2026, time.October, day, hour, minute, 0, 0, loc)
		}
		time.Sleep(time.Until(clock(6, 18, 40)))
		pool, err := pgxpool.New(t.Context(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		repo := pg.NewRepository(pool)
		mind := &visitorsMind{promptReader: promptReader{kinds: map[string]int{}, spoken: map[string]int{}}}

		// lease says for his home that he may be here, for longer than the visit. Without a word
		// from there a guest is held (LLM-1546), also in a village without a link.
		long := time.Now().Add(48 * time.Hour)
		lease := func(w *sim.World, step any) error {
			for _, m := range step.(sim.JourneyStep).Say {
				if m.Kind != "journey_lease" {
					continue
				}
				if _, err := sim.HearJourney(m.To, "journey_leased", yesTo(t, m), long).Fn(w); err != nil {
					return err
				}
			}
			return nil
		}

		// from starts the engine from its last save, does what comes first, and lets it run
		// until something is true or the hour has come. It stops it with a save.
		from := func(first sim.Command, until func(w *sim.World, a *sim.Actor) bool, late time.Time) (reached bool) {
			t.Helper()
			world, err := pg.LoadWorld(t.Context(), repo, true)
			if err != nil {
				t.Fatalf("the engine does not start: %v", err)
			}
			world.SetVillageRoads([]sim.VillageRoad{{VillageID: salemOfTheGuest, Name: "Salem", Open: true, Session: "1"}}, true)
			// After a start he is held until his home has said it again.
			res, err := sim.TendJourneys(long).Fn(world)
			if err == nil {
				err = lease(world, res)
			}
			if err != nil {
				t.Fatal(err)
			}
			stop, done := make(chan struct{}, 1), make(chan error, 1)
			go func() {
				done <- run(runtime{World: world, LLMClient: mind, MindRoad: &mindAtHand{model: mind, who: func() string { return string(mind.guest) }}, Save: func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
					err := pg.SaveWorld(ctx, repo, cp)
					// The stop cancels a save that is under way, and makes the final one after it.
					if err != nil && !errors.Is(ctx.Err(), context.Canceled) {
						t.Errorf("a save failed: %v", err)
					}
					return err
				}}, stopSignals{force: stop, graceful: make(chan struct{}, 1)})
			}()
			time.Sleep(15 * time.Second) // the sign has its name with the first beat of the roads
			if first.Fn != nil {
				if _, err := world.Send(first); err != nil {
					t.Fatal(err)
				}
			}
			for !reached && time.Now().Before(late) {
				time.Sleep(10 * time.Second)
				res, err := world.Send(sim.Command{Fn: func(w *sim.World) (any, error) { return until(w, w.Actors[mind.guest]), nil }})
				if err != nil {
					t.Fatal(err)
				}
				reached = res.(bool)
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

		comes := sim.Command{Fn: func(w *sim.World) (any, error) {
			land := w.Terrain.Where()
			road := sim.TilePos{X: land.X, Y: land.Y}
			for ; ; road.Y++ {
				b, ok := w.Terrain.At(road.X, road.Y)
				if !ok {
					return nil, fmt.Errorf("no road leaves the starter village in the west")
				}
				if b == sim.TerrainDirt || b == sim.TerrainCobblestone {
					break
				}
			}
			at := sim.TilePos{X: road.X + 3, Y: road.Y}.Center()
			made, err := sim.CreateVillageObject(signPostAsset, at.X, at.Y, "", "the test").Fn(w)
			if err != nil {
				return nil, err
			}
			if _, err := sim.SetRoadSign(made.(sim.CreateObjectResult).Object.ID, []string{salemOfTheGuest}, false, time.Now()).Fn(w); err != nil {
				return nil, err
			}
			for _, a := range w.Actors { // whoever keeps a house for travelers has bread
				if o := w.VillageObjects[sim.VillageObjectID(a.WorkStructureID)]; o != nil && o.HasTag("lodging") {
					a.Goods.Add("bread", 6)
				}
			}
			id, err := sim.GuestArrives(sim.GuestArrival{
				Mark: sim.GuestMark{VillageID: salemOfTheGuest, VillageName: "Salem", HomeActorID: "33333333-3333-4333-8333-333333333333", Trip: "44444444-4444-4444-8444-444444444444"},
				Name: "Josiah Thorne", Coins: 40, Nights: 1, Shop: "General Store", Pack: sim.PackOf(sim.Lot{Kind: "flour", Qty: 4}),
			}, time.Now().UTC()).Fn(w)
			if err != nil {
				return nil, err
			}
			mind.guest = id.(sim.ActorID)
			if !sim.GuestAtRoadHome(w, w.Actors[mind.guest]) {
				t.Errorf("he does not come in at the sign, but at %v", w.Actors[mind.guest].Pos)
			}
			// He came without the messages of a journey. After a save his home is asked.
			cp, err := sim.CheckpointSnapshotCommand().Fn(w)
			if err != nil {
				return nil, err
			}
			step, err := sim.JourneysSaved(cp.(*sim.CheckpointSnapshot), long).Fn(w)
			if err != nil {
				return nil, err
			}
			return nil, lease(w, step)
		}}
		if !from(comes, func(_ *sim.World, a *sim.Actor) bool { return a.State == sim.StateSleeping }, clock(6, 21, 0)) {
			t.Fatalf("he does not go to bed. He did: %v\nHis last prompt:\n%s", mind.did, mind.last)
		}
		slept := time.Now()

		time.Sleep(time.Until(clock(7, 6, 45)))
		var coins, bread, rooms int
		// Some seconds after he has come to the sign, the journeys send him home.
		home := func(w *sim.World, a *sim.Actor) bool {
			if a != nil {
				rooms = len(a.RoomAccess)
				return false
			}
			a = w.AwayActors[mind.guest]
			if a == nil || a.Away.Status != sim.AwayLeft {
				t.Errorf("he is gone, and not home: %+v", a)
				return true
			}
			coins, bread = a.Away.Coins, 0
			for kind, qty := range a.Away.Pack.Kinds() {
				if kind == "bread" {
					bread = qty
				}
			}
			return true
		}
		if !from(sim.Command{}, home, clock(7, 9, 0)) {
			t.Fatalf("he does not go home. He did: %v\nHis last prompt:\n%s", mind.did, mind.last)
		}
		t.Logf("in bed at %s, gone at %s, %d turns: %v", slept.In(loc).Format("15:04"), time.Now().In(loc).Format("15:04"), mind.turns, mind.did)
		if coins >= 40 || bread == 0 || rooms == 0 {
			t.Errorf("he goes home with %d coins and %d loaves, and had %d rooms", coins, bread, rooms)
		}
		if n := slices.Index(mind.did, "turn_in"); n < 0 || slices.Contains(mind.did[:n], "move_to the Salem road") {
			t.Errorf("he did %v", mind.did)
		}
		// 14 hours at the pace of a guest, without the time asleep, and what he does himself.
		if mind.turns > 60 {
			t.Errorf("the visit took %d turns", mind.turns)
		}

		world, err := pg.LoadWorld(t.Context(), repo, true)
		if err != nil {
			t.Fatal(err)
		}
		if a := world.AwayActors[mind.guest]; a == nil || a.Away.Status != sim.AwayLeft || a.Away.Coins != coins {
			t.Errorf("after he has left he is %+v", a)
		}
	})
}

// visitorsMind is the model of everybody. Those who live here take every offer and do nothing
// else.
type visitorsMind struct {
	promptReader
	guest  sim.ActorID
	turns  int
	did    []string
	last   string // his last prompt
	keeper string // who let him the bed, as he calls them
}

var (
	aPlaceToGo  = regexp.MustCompile(`takes you home \(destination: ([^)]+)\)`)
	aBedForHim  = regexp.MustCompile(`Call pay_with_item with seller "([^"]+)", item "nights_stay"`)
	anInnByName = regexp.MustCompile(`heard named in Beverly: (?:[^\n]*; )?([^;\n]+) \(rooms and meals\)`)
	anOffer     = regexp.MustCompile(`offer id (\d+)`)
)

func (m *visitorsMind) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(req.Tools) == 0 {
		return llm.Response{Content: "nothing notable"}, nil
	}
	name, args := "done", map[string]any{}
	prompt := req.Messages[0].Content + "\n" + req.EphemeralContext
	can := func(tool string) bool {
		return slices.ContainsFunc(req.Tools, func(t llm.ToolSpec) bool { return t.Name == tool })
	}
	first := req.Messages[0].Role == llm.RoleUser // one action in each turn
	if req.SimActorID != string(m.guest) {
		if offer := anOffer.FindStringSubmatch(prompt); first && offer != nil && can("accept_pay") {
			name, args = "accept_pay", map[string]any{"ledger_id": json.Number(offer[1]), "say": "Done, and welcome."}
		}
	} else {
		m.last = prompt
		m.turns++
		if first {
			name, args = m.decide(prompt, can)
		}
		if name != "done" {
			did := name
			if to, ok := args["destination"]; ok {
				did += " " + to.(string)
			}
			m.did = append(m.did, did)
		}
	}
	raw, err := json.Marshal(args)
	return llm.Response{ToolCalls: []llm.RawToolCall{{ID: "1", Name: name, Arguments: raw}}}, err
}

func (m *visitorsMind) decide(prompt string, can func(string) bool) (string, map[string]any) {
	has := func(words string) bool { return strings.Contains(prompt, words) }
	road, bed, inn := aPlaceToGo.FindStringSubmatch(prompt), aBedForHim.FindStringSubmatch(prompt), anInnByName.FindStringSubmatch(prompt)
	switch {
	case road != nil && can("move_to") && !has("You are at the signpost of the Salem road"):
		return "move_to", map[string]any{"destination": road[1]}
	case road != nil:
	case bed != nil && can("pay_with_item"):
		m.keeper = bed[1]
		return "pay_with_item", map[string]any{"seller": bed[1], "item": "nights_stay", "qty": 1, "consume_now": false, "amount": 4, "say": "A bed for the night, if you please."}
	case has("## Your lodging") && !has("loaves of bread") && !has("loaf of bread") && can("pay_with_item"):
		return "pay_with_item", map[string]any{"seller": m.keeper, "item": "bread", "qty": 2, "consume_now": false, "amount": 4, "say": "And bread for the road."}
	case has("## Your lodging") && can("turn_in"):
		return "turn_in", map[string]any{"say": "Good night to you."}
	case inn != nil && !has("(rooms and meals), right here") && !has("You are inside the Inn") && !has("You are inside the Tavern") && can("move_to"):
		return "move_to", map[string]any{"destination": inn[1]}
	}
	return "done", map[string]any{}
}

// mindAtHand is the mind of a guest without another village: this model answers for him.
type mindAtHand struct {
	model llm.Client
	who   func() string // his id here
}

func (m *mindAtHand) Ask(ctx context.Context, _ string, c handlers.MindCall) (handlers.MindAnswer, error) {
	req := llm.Request{SceneID: c.Turn, EphemeralContext: c.Scene, NearbyPeople: c.Near, SimActorID: m.who()}
	for _, r := range c.Results {
		req.Messages = append(req.Messages, llm.Message{Role: llm.RoleTool, ToolCallID: r.ID, Content: r.Says})
	}
	if c.Reads != "" {
		req.Messages = []llm.Message{{Role: llm.RoleUser, Content: c.Reads}}
	}
	for _, t := range c.Tools {
		req.Tools = append(req.Tools, llm.ToolSpec{Name: t.Name, Description: t.About, Schema: t.Schema})
	}
	resp, err := m.model.Complete(ctx, req)
	if err != nil {
		return handlers.MindAnswer{}, err
	}
	a := handlers.MindAnswer{Trip: c.Trip, Turn: c.Turn, Thought: resp.Content != ""}
	for _, call := range resp.ToolCalls {
		a.Does = append(a.Does, handlers.MindAct{ID: call.ID, Name: call.Name, Arguments: call.Arguments})
	}
	return a, nil
}

func (m *mindAtHand) Tell(string, handlers.MindCall) {}
