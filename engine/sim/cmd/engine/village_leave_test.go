package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// sendsSomebody sends one villager with 3 coins to another village, as soon as that is possible, and
// returns his id at home and as a guest.
func (e *connected) sendsSomebody(to *connected) (who, guest sim.ActorID) {
	e.t.Helper()
	for late := time.Now().Add(linkPatience); who == ""; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(late) {
			e.t.Fatalf("nobody can go from %s to %s", e.name, to.name)
		}
		who = ask(e, func(w *sim.World) (sim.ActorID, error) {
			for id, a := range w.Actors {
				if a.Coins < 3 || a.Guest != nil {
					continue
				}
				if _, err := sim.StartJourney(id, to.id, 1, 3, nil, time.Now()).Fn(w); err == nil {
					return id, nil
				} else if errors.Is(err, sim.ErrNoTerms) {
					return "", nil
				}
			}
			return "", nil
		})
	}
	guest, err := sim.GuestActorID(e.id, who)
	if err != nil {
		e.t.Fatal(err)
	}
	to.eventually("somebody of "+e.name+" comes in", func(w *sim.World) bool { return w.Actors[guest] != nil })
	return who, guest
}

// goesByTheSign lets a guest who has been called home walk there. Nobody waits five minutes for the
// fog here; TestJourneys has that.
func (e *connected) goesByTheSign(guest sim.ActorID, home string) {
	e.t.Helper()
	e.eventually("the fog comes for him", func(w *sim.World) bool { return w.Published().GuestFogs[guest] != (sim.GuestFog{}) })
	ask(e, func(w *sim.World) (any, error) {
		at := w.SignTo(home, sim.TilePos{}).Pos.Tile()
		var last error
		for d := 5; d > 3; d-- { // not where he counts as being there already
			for _, step := range []sim.TilePos{{X: d}, {X: -d}, {Y: d}, {Y: -d}} {
				if _, last = sim.SetActorPosition(guest, sim.TilePos{X: at.X + step.X, Y: at.Y + step.Y}, time.Now()).Fn(w); last != nil {
					continue
				}
				if _, last = sim.MoveToDestination(guest, "the road home", nil, sim.RememberedPlaces{}, time.Now()).Fn(w); last == nil {
					return true, nil
				}
			}
		}
		return false, last
	})
}

// purses is all the coins of the villagers of a village, at home and on the road. A traveler from out
// of town does not count: one can come in the middle of a test, from 15:00 on, with coins of his own.
func (e *connected) purses() int {
	return ask(e, func(w *sim.World) (int, error) {
		n := 0
		for _, people := range []map[sim.ActorID]*sim.Actor{w.Actors, w.AwayActors} {
			for _, a := range people {
				if a.Guest == nil && a.VisitorState == nil {
					if n += a.Coins; a.Away != nil {
						n += a.Away.Coins
					}
				}
			}
		}
		return n, nil
	})
}

// LLM-1638, part 3, with two real engines and real coordinators. Beverly leaves while somebody of it is
// away and a guest is there, and its engine starts again in the middle of it. Nobody is lost, doubled or
// robbed. Then both villages go to another coordinator. Their old signs lead nowhere there, until each
// owner has said that it is the same village.
func TestAVillageLeavesWhilePeopleTravel(t *testing.T) {
	t.Parallel()
	two := newTwoVillagesApart(t)
	// startVillage makes a new file for each start, and this one has to keep it.
	way := linkTo(t, two.url, two.keys["Beverly"])
	start := func() *connected {
		return startVillageAt(t, two.beverlyDSN, way, &promptReader{kinds: map[string]int{}, spoken: map[string]int{}})
	}
	salemWay := linkTo(t, two.url, two.keys["Salem"])
	salem := startVillageAt(t, two.salemDSN, salemWay, &promptReader{kinds: map[string]int{}, spoken: map[string]int{}})
	beverly := start()
	beverly.untilListed("Salem true")
	salem.untilListed("Beverly true")
	beverly.putSign(salem.id)
	salem.putSign(beverly.id)
	beverly.untilWorldKnows(salem.id, true)
	salem.untilWorldKnows(beverly.id, true)
	salems, beverlys := salem.purses(), beverly.purses()

	ours, oursThere := beverly.sendsSomebody(salem)
	theirs, theirsHere := salem.sendsSomebody(beverly)

	if err := beverly.link.Leave(t.Context()); err != nil {
		t.Fatal(err)
	}
	beverly.eventually("the fog comes for the guest", func(w *sim.World) bool { return w.Published().GuestFogs[theirsHere] != (sim.GuestFog{}) })
	if why := ask(beverly, func(w *sim.World) (error, error) { return w.JourneyTo(salem.id), nil }); !errors.Is(why, sim.ErrRoadImpassable) {
		t.Errorf("a journey from a village that leaves: %v", why)
	}
	beverly.stop()
	beverly = start()
	if m := beverly.link.Membership(); m.State != villagelink.Leaving {
		t.Errorf("after a new start it is %s", m.State)
	}
	// The guest is held at the start, so he is sent off at once.
	salem.eventually("the villager of Salem is home", func(w *sim.World) bool { return w.Actors[theirs] != nil && w.AwayActors[theirs] == nil })
	if beverly.link.Membership().State != villagelink.Leaving {
		t.Error("it has left with somebody of its own away")
	}
	salem.goesByTheSign(oursThere, beverly.id)
	beverly.until("it has left", func(villagelink.Status) bool { return beverly.link.Membership().State == villagelink.None })
	if m := beverly.link.Membership(); m.Unconfirmed != "" || m.Address != "" {
		t.Errorf("%+v", m)
	}
	where := func(e *connected, own, guest sim.ActorID) string {
		return ask(e, func(w *sim.World) (string, error) {
			return fmt.Sprint(w.Actors[own] != nil, w.AwayActors[own] != nil, w.Actors[guest] != nil, w.AwayActors[guest] != nil && w.AwayActors[guest].Away.Status == sim.AwayLeft), nil
		})
	}
	if b, s := where(beverly, ours, theirsHere), where(salem, theirs, oursThere); b != "true false false true" || s != b {
		t.Errorf("at home, away, the guest here, the guest gone: %s in Beverly and %s in Salem", b, s)
	}
	if s, b := salem.purses(), beverly.purses(); s != salems || b != beverlys {
		t.Errorf("Salem had %d coins and has %d, and Beverly had %d and has %d", salems, s, beverlys, b)
	}
	history, err := two.store.History(t.Context(), 1<<60)
	if err != nil || history[0].Action != "left" || history[0].Who != "the village Beverly" {
		t.Errorf("%v, the coordinator has written %+v", err, history[0])
	}
	salem.untilState(beverly.id, sim.ConnectionShut) // it is in the list no more

	// Another coordinator, which has invited both.
	other := newCoordinator(t, nil, "Salem", "Beverly")
	if err := salem.link.Leave(t.Context()); err != nil {
		t.Fatal(err)
	}
	salem.until("it has left too", func(villagelink.Status) bool { return salem.link.Membership().State == villagelink.None })
	for _, e := range []*connected{salem, beverly} {
		key, err := villagelink.NewKey(other.keys[e.name])
		if err != nil {
			t.Fatal(err)
		}
		if err := e.link.Join(t.Context(), other.url, key); err != nil {
			t.Fatal(err)
		}
	}
	yes := func(e, to *connected) {
		t.Helper()
		e.untilState(to.id, sim.ConnectionOldSign)
		ask(e, func(w *sim.World) (any, error) {
			_, err := sim.OpenOldRoad(to.id, "https://"+map[*connected]string{salem: "salem", beverly: "beverly"}[to]+".example.com", time.Now()).Fn(w)
			return true, err
		})
	}
	yes(salem, beverly)
	beverly.untilState(salem.id, sim.ConnectionOldSign)
	if s, _ := salem.link.Status(); len(s.Roads) != 0 {
		t.Errorf("one owner has said yes, and there is a road: %+v", s.Roads)
	}
	yes(beverly, salem)
	salem.untilWorldKnows(beverly.id, true)
	beverly.untilWorldKnows(salem.id, true)
	salem.says(beverly, "Here we are again.")
}

// A village with a coordinator saves at once after its start, because no road opens before that. One
// without does not. The clock is synctest's.
func TestTheFirstSaveAfterAStart(t *testing.T) {
	for what, c := range map[string]struct {
		way  villagelink.Config
		want int
	}{"with a coordinator": {linkTo(t, "wss://world.example.com/link", strings.Repeat("ab", 32)), 1}, "alone": {villagelink.Config{}, 0}} {
		synctest.Test(t, func(t *testing.T) {
			repo, _ := mem.NewRepository()
			world, err := sim.LoadWorld(t.Context(), repo)
			if err != nil {
				t.Fatal(err)
			}
			saves := 0
			k := newJourneyKeeper(world, newVillageLink(world, c.way), func(context.Context) error { saves++; return nil })
			ctx, cancel := context.WithCancel(t.Context())
			go world.Run(ctx)
			done := make(chan struct{})
			go func() { defer close(done); k.run(ctx) }()
			time.Sleep(time.Second)
			cancel()
			<-done
			if saves != c.want {
				t.Errorf("%s: %d saves in the first second", what, saves)
			}
		})
	}
}

// L5: an engine that starts while the village leaves. The world knows it before it runs, so that no
// guest goes on, and the pages of the admins hear of each one who gets home.
func TestAnEngineStartsWhileTheVillageLeaves(t *testing.T) {
	const salem, home = "11111111-1111-4111-8111-111111111111", "wss://world.example.com/link"
	repo, _ := mem.NewRepository()
	world, err := sim.LoadWorld(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	world.Settings.VillageName, world.Settings.VillageID = "Beverly", "22222222-2222-4222-8222-222222222222"
	way := linkTo(t, home, strings.Repeat("ab", 32))
	file := `{"state":"leaving","address":"` + home + `","key":"` + strings.Repeat("ab", 32) + `","since":"2026-12-30T12:00:00Z","answer_read":true}`
	if err := os.WriteFile(filepath.Join(way.StateDir, "coordinator.json"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	link := newVillageLink(world, way)
	in := sim.GuestArrival{Name: "Tobias Reed", Mark: sim.GuestMark{VillageID: salem, VillageName: "Salem", HomeActorID: "33333333-3333-4333-8333-333333333333", Trip: "55555555-5555-4555-8555-555555555555"}}
	if _, err := sim.GuestArrives(in, time.Now().UTC()).Fn(world); err != nil {
		t.Fatal(err)
	}
	go world.Run(t.Context())
	news := newCoordinatorNews(world, link)
	// Before anybody was told to call the people home.
	res, err := world.SendContext(t.Context(), sim.HearJourney(salem, "journey_guest", []byte(`{"trip":"44444444-4444-4444-8444-444444444444","person":"66666666-6666-4666-8666-666666666666","name":"Ann Pike"}`), time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if say := res.(sim.JourneyStep).Say; len(say) != 0 { // there is no road, so the no is not said
		t.Errorf("another guest is answered %+v", say)
	}
	before, _ := news.look()
	k := newJourneyKeeper(world, link, nil)
	if done, err := k.callEverybodyHome(t.Context(), time.Now()); done || err != nil {
		t.Errorf("with a guest here: %v, %v", done, err)
	}
	if done, err := k.callEverybodyHome(t.Context(), time.Now().Add(-21*time.Minute)); !done || err != nil {
		t.Errorf("after 21 minutes: %v, %v", done, err)
	}
	after, _ := news.look()
	if len(before.travelers) != 1 || len(after.travelers) != 0 || before.membership.State != villagelink.Leaving {
		t.Errorf("the admins hear of %+v and then of %+v", before.travelers, after.travelers)
	}
}
