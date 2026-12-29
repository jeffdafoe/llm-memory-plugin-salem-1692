package pg

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_journey_integration_test.go — LLM-1546, real pg: what a village keeps of a journey,
// and the migration. The journeys themselves are tested in cmd/engine (journeys_test.go).

// journeyVillage has John away on a journey to Andover, a guest who is here, one who is held,
// and two who have gone home, of whom one is settled.
func journeyVillage(t *testing.T) (v *awayVillage, ids map[string]sim.ActorID) {
	t.Helper()
	v = newAwayVillage(t)
	v.do(sim.SendAway(awayJohn, 15, nil, v.now))
	v.w.AwayActors[awayJohn].Away.Trip = &sim.Trip{ID: firstTrip, VillageID: "11111111-1111-4111-8111-111111111111", VillageName: "Andover", Nights: 2, Carries: 7, HeardAt: v.now.UTC().Truncate(time.Microsecond)}
	ids = map[string]sim.ActorID{}
	for i, who := range []string{"here", "held", "left", "settled"} {
		home := sim.ActorID(strings.Replace("77777777-7777-4777-8777-77777777777x", "x", string(rune('0'+i)), 1))
		in := guestArrival("Tobias "+string(rune('A'+i)), home, firstTrip, 10+i)
		ids[who] = v.do(sim.GuestArrives(in, v.now)).(sim.ActorID)
	}
	held := v.w.Actors[ids["held"]]
	delete(v.w.Actors, held.ID)
	held.Away = &sim.AwayRecord{Status: sim.AwayHeld, Since: v.now}
	v.w.AwayActors[held.ID] = held
	v.do(sim.GuestLeaves(ids["left"], v.now))
	v.do(sim.GuestLeaves(ids["settled"], v.now))
	v.w.AwayActors[ids["settled"]].Away.Settled = true
	return v, ids
}

func TestIntegration_Journey_SavedAndLoaded(t *testing.T) {
	v, ids := journeyVillage(t)
	trip := *v.w.AwayActors[awayJohn].Away.Trip
	since := v.w.Actors[ids["here"]].Guest.Visit.Since
	for _, when := range []string{"after a restart", "after another"} {
		v.restart(when)
		john := v.w.AwayActors[awayJohn]
		got := *john.Away.Trip
		got.HeardAt = got.HeardAt.UTC()
		if !reflect.DeepEqual(got, trip) || john.Away.Coins != 15 {
			t.Errorf("%s John is on %+v with %d coins, want %+v", when, got, john.Away.Coins, trip)
		}
		for who, want := range map[string]struct {
			status  sim.AwayStatus
			settled bool
		}{"here": {sim.AwayHeld, false}, "held": {sim.AwayHeld, false}, "left": {sim.AwayLeft, false}, "settled": {sim.AwayLeft, true}} {
			a := v.w.AwayActors[ids[who]]
			if a == nil || a.Away.Status != want.status || a.Away.Settled != want.settled || !a.Guest.Visit.Since.Equal(since) {
				t.Errorf("%s, %q: %+v", when, who, a)
				continue
			}
			if coins := a.Coins + a.Away.Coins; coins < 10 || want.status == sim.AwayHeld && a.Coins != coins {
				t.Errorf("%s, %q has %d coins here and %d with him", when, who, a.Coins, a.Away.Coins)
			}
		}
	}
	v.do(sim.TendJourneys(v.now)) // the engine runs, and an hour later nobody can have him any more
	v.do(sim.BringBack(awayJohn, v.now.Add(time.Hour)))
	v.save("he is home")
	if n := v.count(`SELECT count(*) FROM actor_journey WHERE trip IS NOT NULL`); n != 0 {
		t.Error("his journey is still there")
	}
}

func TestIntegration_Journey_Migration(t *testing.T) {
	v, ids := journeyVillage(t)
	v.save("with a journey and guests")
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	run := func(name string) error {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		_, err = v.f.Pool.Exec(t.Context(), string(sql))
		if err != nil { // the transaction of the file is still open on that connection
			_, _ = v.f.Pool.Exec(t.Context(), "ROLLBACK")
		}
		return err
	}
	const up, down = "LLM-1546b-journeys_up.sql", "LLM-1546b-journeys_down.sql"
	if err := run(up); err != nil {
		t.Fatal("the up, run again:", err)
	}
	v.start()
	if v.w.AwayActors[awayJohn].Away.Trip == nil || !v.w.AwayActors[ids["settled"]].Away.Settled || v.w.AwayActors[ids["left"]].Away.Settled {
		t.Error("the up, run again, changed a journey")
	}
	if err := run(down); err == nil || !strings.Contains(err.Error(), "John Ellis") {
		t.Fatalf("the down, with John in another village: %v", err)
	}
	v.do(sim.TendJourneys(v.now)) // the engine runs, and an hour later nobody can have him any more
	v.do(sim.BringBack(awayJohn, v.now.Add(time.Hour)))
	v.save("he is home")
	if err := run(down); err == nil || !strings.Contains(err.Error(), "Tobias A of Andover, Tobias B of Andover.") {
		t.Fatalf("the down, with one guest here and one held: %v", err)
	}
	v.do(sim.GuestLeaves(ids["here"], v.now))
	v.do(sim.GuestLeaves(ids["held"], v.now))
	v.save("nobody travels")
	if err := run(down); err != nil {
		t.Fatal(err)
	}
	if err := run(up); err != nil {
		t.Fatal(err)
	}
	v.start()
	// Nobody knows any more if his home has heard that he has left, so it is told again.
	if a := v.w.AwayActors[ids["held"]]; a == nil || a.Away.Status != sim.AwayLeft || a.Away.Settled || a.Away.Coins != 11 {
		t.Errorf("after down and up the guest is %+v", a)
	}
	v.save("after down and up")
}
