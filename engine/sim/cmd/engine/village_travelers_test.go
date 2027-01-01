package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

func TestVillageTravelers(t *testing.T) {
	repo, _ := mem.NewRepository()
	world, err := sim.LoadWorld(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	go world.Run(t.Context())
	const beverly, trip = "22222222-2222-4222-8222-222222222222", "bbbbbbbb-0000-4000-8000-000000000001"
	since := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	if _, err := world.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		mark := &sim.GuestMark{VillageID: beverly, VillageName: "Beverly", HomeActorID: "john-at-home", Trip: trip, Visit: sim.GuestVisit{Since: since}}
		w.Actors["here"] = &sim.Actor{ID: "here", DisplayName: "Hannah Boggs", Kind: sim.KindNPCShared}
		w.Actors["guest"] = &sim.Actor{ID: "guest", DisplayName: "John Ellis of Beverly", Kind: sim.KindNPCShared, Guest: mark}
		for id, status := range map[sim.ActorID]sim.AwayStatus{"josiah": sim.AwayTraveling, "gone": sim.AwayLeft, "jeff": sim.AwayTraveling} {
			w.AwayActors[id] = &sim.Actor{ID: id, DisplayName: string(id), Kind: sim.KindNPCShared, Away: &sim.AwayRecord{Status: status, Since: since}}
		}
		w.AwayActors["jeff"].Kind = sim.KindPC
		w.AwayActors["gone"].Guest = mark
		held := *mark
		held.HomeActorID, held.Trip = "hannah-at-home", trip+"0"
		w.AwayActors["held"] = &sim.Actor{ID: "held", DisplayName: "Hannah Boggs of Beverly", Kind: sim.KindNPCShared, Guest: &held, Away: &sim.AwayRecord{Status: sim.AwayHeld, Since: since}}
		w.AwayActors["josiah"].Away.Trip = &sim.Trip{ID: trip, VillageID: beverly, VillageName: "Beverly"}
		w.AwayActors["josiah"].Away.Coins, w.AwayActors["josiah"].Away.Pack = 7, sim.PackOf(sim.Lot{Kind: "ale", Qty: 2}, sim.Lot{Kind: "nail", Qty: 60, Worn: []int{1}})
		w.Actors["guest"].Coins = 12
		w.Actors["guest"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"ale": 3, "bread": 0})
		w.AwayActors["held"].Coins = 5
		w.AwayActors["held"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"axe": 1})
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	said, err := villageTravelers(world)("")
	if err != nil {
		t.Fatal(err)
	}
	want := wire.Travelers{
		Away: []wire.Traveler{
			{Person: "jeff", Name: "jeff", Player: true, Since: since, Has: &wire.Purse{}},
			{Trip: trip, Person: "josiah", Name: "josiah", Village: beverly, Since: since, Has: &wire.Purse{Coins: 7, Goods: map[string]int{"ale": 2, "nail": 60}}},
		},
		Guests: []wire.Traveler{
			{Trip: trip, Person: "john-at-home", Name: "John Ellis", Village: beverly, Since: since, Has: &wire.Purse{Coins: 12, Goods: map[string]int{"ale": 3}}},
			{Trip: trip + "0", Person: "hannah-at-home", Name: "Hannah Boggs", Village: beverly, Since: since, Held: true, Has: &wire.Purse{Coins: 5, Goods: map[string]int{"axe": 1}}},
		},
	}
	got, _ := json.Marshal(said)
	if wants, _ := json.Marshal(want); string(got) != string(wants) {
		t.Errorf("got  %s\nwant %s", got, wants)
	}
}

// crowdOf puts n people of Salem into the worlds of Salem and of Beverly.
func crowdOf(t *testing.T, salem, beverly *sim.World, n int) {
	t.Helper()
	since := time.Now().UTC().Truncate(time.Second)
	for i, w := range []*sim.World{salem, beverly} {
		if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
			for k := range n {
				id, trip := sim.ActorID(fmt.Sprintf("55555555-5555-4555-8555-%012d", k)), fmt.Sprintf("44444444-4444-4444-8444-%012d", k)
				if i == 0 {
					w.AwayActors[id] = &sim.Actor{ID: id, DisplayName: "Tobias Reed", Kind: sim.KindNPCShared, Away: &sim.AwayRecord{
						Status: sim.AwayTraveling, Since: since, Coins: k, Pack: sim.PackOf(sim.Lot{Kind: "ale", Qty: 2}, sim.Lot{Kind: "bread", Qty: 1}),
						Trip: &sim.Trip{ID: trip, VillageID: crowdBeverly, VillageName: "Beverly"}}}
					continue
				}
				w.Actors["guest "+id] = &sim.Actor{ID: "guest " + id, DisplayName: "Tobias Reed of Salem", Kind: sim.KindNPCShared, Coins: k, Goods: sim.GoodsOf(map[sim.ItemKind]int{"ale": 2}),
					Guest: &sim.GuestMark{VillageID: crowdSalem, VillageName: "Salem", HomeActorID: id, Trip: trip, Visit: sim.GuestVisit{Since: since}}}
			}
			return nil, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
}

const crowdSalem, crowdBeverly = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"

func aWorld(t *testing.T) *sim.World {
	t.Helper()
	repo, _ := mem.NewRepository()
	world, err := sim.LoadWorld(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	go world.Run(t.Context())
	return world
}

// The pieces of an answer are of one moment, and together they are all of it.
func TestTravelersInPieces(t *testing.T) {
	const n = 2500
	salem, beverly := aWorld(t), aWorld(t)
	crowdOf(t, salem, beverly, n)
	for name, world := range map[string]*sim.World{"Salem": salem, "Beverly": beverly} {
		ask := villageTravelers(world)
		seen, have, pieces := map[string]int{}, "", 0
		for {
			said, err := ask(have)
			if err != nil {
				t.Fatal(name, err)
			}
			piece := said.(wire.Travelers)
			if data, err := wire.Encode(piece); err != nil || len(data) > travelersInPiece+1000 || piece.Away == nil || piece.Guests == nil {
				t.Fatalf("%s: a piece with %d bytes: %v", name, len(data), err)
			}
			for _, one := range slices.Concat(piece.Away, piece.Guests) {
				seen[one.Trip]++
			}
			pieces++
			// All leave between two pieces. Nobody sees that in this answer.
			if _, err := world.Send(sim.Command{Fn: func(w *sim.World) (any, error) { clear(w.Actors); clear(w.AwayActors); return nil, nil }}); err != nil {
				t.Fatal(err)
			}
			if have = piece.Next; have == "" {
				break
			}
			if _, err := ask("another"); err == nil {
				t.Fatal("there is a piece that nobody made")
			}
		}
		if len(seen) != n || pieces < 3 {
			t.Errorf("%s tells of %d journeys in %d pieces", name, len(seen), pieces)
		}
		for trip, times := range seen {
			if times != 1 {
				t.Fatalf("%s tells %d times of %s", name, times, trip)
			}
		}
		if _, err := ask("x"); err == nil {
			t.Error("there is a piece after the last one")
		}
		if said, err := ask(""); err != nil || len(said.(wire.Travelers).Away)+len(said.(wire.Travelers).Guests) != 0 {
			t.Errorf("the next question has %+v, %v", said, err)
		}
	}
}

// Two villages with many travelers, and the real coordinator that asks them.
func TestManyTravelersOnThePage(t *testing.T) {
	t.Parallel()
	const n = 2500
	two := newTwoVillages(t)
	salem, beverly := aWorld(t), aWorld(t)
	crowdOf(t, salem, beverly, n)
	saved := true
	for _, v := range []struct {
		name, id string
		world    *sim.World
	}{{"Salem", crowdSalem, salem}, {"Beverly", crowdBeverly, beverly}} {
		c := linkTo(t, two.url, two.keys[v.name])
		c.VillageID, c.VillageName = v.id, func() string { return v.name }
		c.Health = func(r *wire.Report) { r.Saved = &saved }
		link := villagelink.New(c)
		link.AnswerNewer(wire.AskTravelers, villageTravelers(v.world))
		done := make(chan struct{})
		go func() { defer close(done); link.Run(t.Context()) }()
		t.Cleanup(func() { <-done })
	}
	var seen struct {
		Journeys    []coordinator.Journey
		All, Faults int
		Villages    []struct {
			Name, Problem string
			Away, Guests  int
		}
	}
	for late := time.Now().Add(linkPatience); ; time.Sleep(20 * time.Millisecond) {
		if two.look("/api/travelers", &seen); seen.All == n && seen.Journeys[0].State == "there" {
			break
		}
		if time.Now().After(late) {
			t.Fatalf("%d journeys, %+v", seen.All, seen.Villages)
		}
	}
	if len(seen.Journeys) != 1000 || seen.Faults != 0 {
		t.Errorf("the page has %d journeys and %d faults", len(seen.Journeys), seen.Faults)
	}
	for _, j := range seen.Journeys {
		if j.State != "there" || j.From != "Salem" || j.To != "Beverly" {
			t.Fatalf("%+v", j)
		}
	}
}

// lookAt switches the umbilical of the coordinator on, and returns a read of its routes.
func lookAt(t *testing.T, server *coordinator.Server, url string) func(path string, seen any) {
	t.Helper()
	memory := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"valid":true,"agent":"keeper","realms":["salem"],"permissions":{"plugins":["administer"]}}`)
	}))
	t.Cleanup(memory.Close)
	if err := server.EnableUmbilical(coordinator.UmbilicalSettings{Origin: "https://world.example.com", MemoryURL: memory.URL}); err != nil {
		t.Fatal(err)
	}
	address := strings.TrimSuffix(strings.Replace(url, "ws:", "http:", 1), "/link")
	return func(path string, seen any) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer token")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		text, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || json.Unmarshal(text, seen) != nil {
			t.Fatalf("%s: %d %s", path, resp.StatusCode, text)
		}
	}
}

// whoTravels is a part of TestTwoVillages: what the coordinator sees of a villager of Salem
// whom an operator took out of the village, and of a guest in Beverly of whom Salem knows
// nothing. A real journey is in TestAJourneyOfTwoEngines.
func whoTravels(t *testing.T, look func(path string, seen any), salem, beverly *connected) {
	t.Helper()
	var name string
	if _, err := salem.world.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		for id := range w.Actors {
			res, err := sim.SendAway(id, 0, nil, time.Now().UTC()).Fn(w)
			if err == nil {
				name = res.(sim.AwayPerson).DisplayName
				return nil, nil
			}
		}
		return nil, errors.New("nobody can go")
	}}); err != nil {
		t.Fatal(err)
	}
	var seen struct {
		Journeys []coordinator.Journey
		Villages []struct{ Name, Problem string }
	}
	// Beverly soon asks Salem for the guest, and sends him home when Salem does not know him. If
	// that is done before the coordinator has asked, the next one comes.
	var guestName string
	names := []string{"Goodman Test", "Goodman Trial", "Goodman Proof", "Goodman Check", "Goodman Probe"}
	for try := range names {
		guestName = names[try]
		home := sim.ActorID(fmt.Sprintf("aaaaaaaa-0000-4000-8000-%012d", try))
		if _, err := beverly.world.Send(sim.GuestArrives(sim.GuestArrival{
			Mark: sim.GuestMark{
				VillageID: salem.id, VillageName: "Salem",
				HomeActorID: home, Trip: fmt.Sprintf("bbbbbbbb-0000-4000-8000-%012d", try),
			},
			Name: guestName, Coins: 5,
		}, time.Now().UTC())); err != nil {
			t.Fatal(err)
		}
		seen.Journeys, seen.Villages = nil, nil
		look("/api/travelers", &seen)
		guest, err := sim.GuestActorID(salem.id, home)
		if err != nil {
			t.Fatal(err)
		}
		if ask(beverly, func(w *sim.World) (bool, error) { return w.Actors[guest] != nil, nil }) {
			break
		}
	}
	var got []string
	for _, j := range seen.Journeys {
		got = append(got, fmt.Sprintf("%s: %s from %s to %s", j.Name, j.State, j.From, j.To))
	}
	want := []string{name + ": unknown from Salem to ", guestName + ": only_host from Salem to Beverly"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("who travels:\ngot  %q\nwant %q", got, want)
	}
	for _, v := range seen.Villages {
		if v.Problem != "" {
			t.Errorf("%s: %s", v.Name, v.Problem)
		}
	}
}
