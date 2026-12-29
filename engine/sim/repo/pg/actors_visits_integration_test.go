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
		{Trip: firstTrip, VillageID: andover, VillageName: "Andover", Began: at.Add(-2 * time.Hour), LetIn: at.Add(-time.Hour)},
	}
	want := john.Visits
	v.do(sim.TakeVisitDay(andover, firstTrip, at.Format("2006-01-02"), []sim.VisitPerson{{
		ID: "77777777-7777-4777-8777-777777777777", Name: "John Ellis", Known: true,
		Facts: []sim.VisitFact{{At: at, Kind: sim.InteractionPaid, Text: "I paid John Ellis of Andover 5 coins."}},
	}}, v.now))
	peer, err := sim.GuestActorID(andover, "77777777-7777-4777-8777-777777777777")
	if err != nil {
		t.Fatal(err)
	}
	want = []sim.VillageVisit{want[0], want[1]}
	want[1].Told, want[1].Met = at.Format("2006-01-02"), []sim.ActorID{peer}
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

// A villager who is sent off from the middle of a talk has no row at home that says so. What is
// said there after that is not in his day (LLM-1550), until he says something there again. For a
// guest the visit is the time in which he is here, so his day keeps it.
func TestLoadDayEvents_NotWhileHeIsAway(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	const him, bob = "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"
	seedActorForLog(t, ctx, f.Pool, him, "Ezekiel")
	seedActorForLog(t, ctx, f.Pool, bob, "Bob")
	insertAgentActionRow(t, ctx, f.Pool, him, "spoke", "Ezekiel", "hud-1", `{"text":"hello"}`, loadDayStart.Add(9*time.Hour), "ok")
	for hour, text := range map[int]string{10: "before", 12: "away", 15: "back"} {
		insertAgentActionRow(t, ctx, f.Pool, bob, "spoke", "Bob", "hud-1", `{"text":"`+text+`"}`, loadDayStart.Add(time.Duration(hour)*time.Hour), "ok")
	}
	if _, err := f.Pool.Exec(ctx, `INSERT INTO actor_visit (actor_id, trip, village_id, village, began_at, ended_at) VALUES ($1, $2, $2, 'Andover', $3, $4)`,
		him, firstTrip, loadDayStart.Add(11*time.Hour), loadDayStart.Add(14*time.Hour)); err != nil {
		t.Fatal(err)
	}
	heard := func() (texts []any) {
		t.Helper()
		events, err := NewActionLogRepo(f.Pool).LoadDayEvents(ctx, him, loadDayStart, loadDayEnd)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			texts = append(texts, e.Payload["text"])
		}
		return texts
	}
	if got := heard(); !reflect.DeepEqual(got, []any{"hello", "before"}) {
		t.Errorf("one of our own hears %v", got)
	}
	// The next day: he has not been in that talk since the day before.
	next, err := NewActionLogRepo(f.Pool).LoadDayEvents(ctx, him, loadDayStart.Add(13*time.Hour), loadDayEnd)
	if err != nil || len(next) != 0 {
		t.Errorf("a day that begins while he is away has %v, %v", next, err)
	}
	insertAgentActionRow(t, ctx, f.Pool, him, "spoke", "Ezekiel", "hud-1", `{"text":"again"}`, loadDayStart.Add(16*time.Hour), "ok")
	insertAgentActionRow(t, ctx, f.Pool, bob, "spoke", "Bob", "hud-1", `{"text":"welcome"}`, loadDayStart.Add(17*time.Hour), "ok")
	if got := heard(); !reflect.DeepEqual(got, []any{"hello", "before", "again", "welcome"}) {
		t.Errorf("after he has come back to the talk he hears %v", got)
	}
	if _, err := f.Pool.Exec(ctx, `UPDATE actor SET guest_village_id = $2, guest_village = 'Andover', guest_home_id = $2, guest_trip = $2 WHERE id = $1`, him, firstTrip); err != nil {
		t.Fatal(err)
	}
	if got := heard(); len(got) != 6 {
		t.Errorf("a guest hears %v", got)
	}
}
