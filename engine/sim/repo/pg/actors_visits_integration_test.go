package pg

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_visits_integration_test.go — LLM-1550, real pg: the table actor_visit, the people of
// other villages who were never here, and the migration.

func TestIntegration_Visits_SavedLoadedAndMigrated(t *testing.T) {
	v := newAwayVillage(t)
	const andover = "11111111-1111-4111-8111-111111111111"
	v.w.KnownVillages = map[string]sim.KnownVillage{andover: {Name: "Andover"}}
	at := v.now.UTC().Truncate(time.Microsecond)
	john := v.w.Actors[awayJohn]
	john.Kind = sim.KindNPCShared
	john.Visits = []sim.VillageVisit{
		{Trip: "22222222-2222-4222-8222-222222222222", VillageID: andover, VillageName: "Andover", Began: at.Add(-50 * time.Hour), Ended: at.Add(-30 * time.Hour), Told: at.Add(-30 * time.Hour).Format("2006-01-02")},
		{Trip: firstTrip, VillageID: andover, VillageName: "Andover", Began: at.Add(-2 * time.Hour)},
	}
	want := john.Visits
	v.do(sim.TakeVisitDay(andover, firstTrip, at.Format("2006-01-02"), []sim.VisitPerson{{
		ID: "77777777-7777-4777-8777-777777777777", Name: "John Ellis", Known: true,
		Facts: []sim.VisitFact{{At: at, Kind: sim.InteractionPaid, Text: "I paid John Ellis of Andover 5 coins."}},
	}}, v.now))
	want[1].Told = at.Format("2006-01-02")
	peer, err := sim.GuestActorID(andover, "77777777-7777-4777-8777-777777777777")
	if err != nil {
		t.Fatal(err)
	}
	for _, when := range []string{"after a restart", "after another"} {
		v.restart(when)
		john = v.w.Actors[awayJohn]
		if !reflect.DeepEqual(john.Visits, want) {
			t.Errorf("%s: %+v, want %+v", when, john.Visits, want)
		}
		is := v.w.AwayActors[peer]
		if is == nil || !is.Guest.NeverHere() || is.DisplayName != "John Ellis of Andover" || is.Away.Status != sim.AwayLeft || !is.Away.Settled {
			t.Fatalf("%s: %+v", when, is)
		}
		if rel := john.Relationships[peer]; rel == nil || len(rel.SalientFacts) != 1 {
			t.Errorf("%s he remembers %+v", when, rel)
		}
	}

	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	run := func(name string) {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.f.Pool.Exec(t.Context(), string(sql)); err != nil {
			t.Fatal(name, err)
		}
	}
	guest := v.do(sim.GuestArrives(guestArrival("Tobias A", "77777777-7777-4777-8777-777777777770", firstTrip, 10), v.now)).(sim.ActorID)
	v.save("with a real guest")
	run("LLM-1550-actor-visits_up.sql") // again
	if n := v.count(`SELECT count(*) FROM actor_visit`); n != 3 {
		t.Errorf("%d visits after the up was run again", n)
	}
	run("LLM-1550-actor-visits_down.sql")
	if n := v.count(`SELECT count(*) FROM actor WHERE id = '` + string(peer) + `'`); n != 0 {
		t.Error("the down leaves somebody who was never here")
	}
	if n := v.count(`SELECT count(*) FROM actor WHERE id = '` + string(guest) + `'`); n != 1 {
		t.Error("the down takes a real guest")
	}
	run("LLM-1550-actor-visits_up.sql")
	v.start()
	if n := len(v.w.Actors[awayJohn].Visits); n != 0 {
		t.Errorf("%d visits after down and up", n)
	}
	v.save("after down and up")
}
