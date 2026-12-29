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
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	said, err := villageTravelers(world)()
	if err != nil {
		t.Fatal(err)
	}
	want := wire.Travelers{
		Away: []wire.Traveler{
			{Person: "jeff", Name: "jeff", Player: true, Since: since},
			{Trip: trip, Person: "josiah", Name: "josiah", Village: beverly, Since: since},
		},
		Guests: []wire.Traveler{
			{Trip: trip + "0", Person: "hannah-at-home", Name: "Hannah Boggs", Village: beverly, Since: since, Held: true},
			{Trip: trip, Person: "john-at-home", Name: "John Ellis", Village: beverly, Since: since},
		},
	}
	if fmt.Sprintf("%+v", said) != fmt.Sprintf("%+v", want) {
		t.Errorf("got  %+v\nwant %+v", said, want)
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
	if _, err := beverly.world.Send(sim.GuestArrives(sim.GuestArrival{
		Mark: sim.GuestMark{
			VillageID: salem.id, VillageName: "Salem",
			HomeActorID: "aaaaaaaa-0000-4000-8000-000000000001", Trip: "bbbbbbbb-0000-4000-8000-000000000001",
		},
		Name: "Goodman Test", Coins: 5,
	}, time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	var seen struct {
		Journeys []coordinator.Journey
		Villages []struct{ Name, Problem string }
	}
	look("/api/travelers", &seen)
	var got []string
	for _, j := range seen.Journeys {
		got = append(got, fmt.Sprintf("%s: %s from %s to %s", j.Name, j.State, j.From, j.To))
	}
	want := []string{name + ": unknown from Salem to ", "Goodman Test: only_host from Salem to Beverly"}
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
