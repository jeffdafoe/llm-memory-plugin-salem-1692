package main

import (
	"errors"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator"
)

// eventually waits for something in the world of an engine.
func (e *connected) eventually(what string, is func(*sim.World) bool) {
	e.t.Helper()
	for late := time.Now().Add(linkPatience); ; time.Sleep(20 * time.Millisecond) {
		if ask(e, func(w *sim.World) (bool, error) { return is(w), nil }) {
			return
		}
		if time.Now().After(late) {
			e.t.Fatalf("%s: it did not happen: %s", e.name, what)
		}
	}
}

// LLM-1546: a villager of Salem goes to Beverly and is called home, with two real engines, the
// real coordinator and real time. Beverly's engine is stopped and started while he is there.
// What can go wrong on the way is in TestJourneys.
func TestAJourneyOfTwoEngines(t *testing.T) {
	t.Parallel()
	two := newTwoVillages(t)
	salem := startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	beverly := startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	salem.untilWorldKnows(beverly.id, true)
	beverly.untilWorldKnows(salem.id, true)
	salem.putSign(beverly.id)
	beverly.putSign(salem.id)

	var who sim.ActorID
	var name string
	for late := time.Now().Add(linkPatience); who == ""; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(late) {
			t.Fatal("nobody can go")
		}
		who = ask(salem, func(w *sim.World) (sim.ActorID, error) {
			for id, a := range w.Actors {
				if a.Coins < 3 {
					continue
				}
				if res, err := sim.StartJourney(id, beverly.id, 1, 3, nil, time.Now()).Fn(w); err == nil {
					name = res.(sim.AwayPerson).DisplayName
					return id, nil
				} else if errors.Is(err, sim.ErrNoTerms) {
					return "", nil
				}
			}
			return "", nil
		})
	}
	guest, err := sim.GuestActorID(salem.id, who)
	if err != nil {
		t.Fatal(err)
	}
	here := func(w *sim.World) bool { return w.Actors[guest] != nil }
	beverly.eventually("he comes in", here)
	if got := ask(beverly, func(w *sim.World) (string, error) { return w.Actors[guest].DisplayName, nil }); got != name+" of Salem" {
		t.Errorf("in Beverly he is %q", got)
	}
	seesHim := func(want string) {
		t.Helper()
		var seen struct{ Journeys []coordinator.Journey }
		two.look("/api/travelers", &seen)
		if len(seen.Journeys) != 1 || seen.Journeys[0].State != want || seen.Journeys[0].Name != name || seen.Journeys[0].To != "Beverly" {
			t.Errorf("the coordinator sees %+v, want %s %s", seen.Journeys, name, want)
		}
	}
	seesHim("there")

	beverly.stop()
	beverly = startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	if ask(beverly, func(w *sim.World) (bool, error) { return here(w), nil }) {
		t.Error("Beverly has him in the village before his home has said that he may be there")
	}
	beverly.eventually("he goes on", here)

	called := ask(salem, func(w *sim.World) (sim.AwayPerson, error) {
		res, err := sim.BringBack(who, time.Now()).Fn(w)
		if err != nil {
			return sim.AwayPerson{}, err
		}
		return res.(sim.AwayPerson), nil
	})
	if !called.CalledHome || called.Trip == nil {
		t.Errorf("%+v", called)
	}
	ask(beverly, func(w *sim.World) (bool, error) { // he is at the sign, unless his day had something else for him
		if a, sign := w.Actors[guest], w.SignTo(salem.id, sim.TilePos{}); a != nil && sign != nil {
			_, err := sim.SetActorPosition(guest, sim.TilePos{X: sign.Pos.Tile().X, Y: sign.Pos.Tile().Y + 1}, time.Now()).Fn(w)
			return true, err
		}
		return true, nil
	})
	salem.eventually("he is home", func(w *sim.World) bool { return w.Actors[who] != nil && w.AwayActors[who] == nil })
	beverly.eventually("Beverly knows that he is home", func(w *sim.World) bool {
		a := w.AwayActors[guest]
		return a != nil && a.Away.Status == sim.AwayLeft && a.Away.Settled
	})

	// The coordinator has added up his journey, for each village by what the other one says
	// (LLM-1640). He took 3 coins, and nobody knows what he did with them.
	var seen struct{ Villages []coordinator.VillageBalance }
	carried := func(village, by string) coordinator.Flow {
		for _, v := range seen.Villages {
			for _, told := range v.By {
				if v.Name == village && told.Name == by {
					return told.Flow
				}
			}
		}
		return coordinator.Flow{}
	}
	for late := time.Now().Add(linkPatience); ; time.Sleep(50 * time.Millisecond) {
		two.look("/api/travelers", &struct{}{}) // it asks both villages
		two.look("/api/balance", &seen)
		if carried("Beverly", "Salem").Trips > 0 && carried("Salem", "Beverly").Trips > 0 {
			break
		}
		if time.Now().After(late) {
			t.Fatalf("the journey is not counted: %+v", seen)
		}
	}
	if in, out := carried("Beverly", "Salem"), carried("Salem", "Beverly"); in.Trips != 1 || in.CoinsIn != 3 || out.Trips != 1 || out.CoinsOut != 3 {
		t.Errorf("Beverly %+v, Salem %+v", in, out)
	}
}
