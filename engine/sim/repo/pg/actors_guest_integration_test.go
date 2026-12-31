package pg

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_guest_integration_test.go — LLM-1544, real pg: a guest from another village is
// saved and loaded as a guest, goes home and comes again as the same person, and the people
// here still know him.

func guestArrival(name string, home sim.ActorID, trip string, coins int) sim.GuestArrival {
	return sim.GuestArrival{
		Mark: sim.GuestMark{VillageID: "11111111-1111-4111-8111-111111111111", VillageName: "Andover", HomeActorID: home, Trip: trip},
		Name: name, Coins: coins, Nights: 2, Shop: "Ellis's Tavern", Pack: sim.PackOf(sim.Lot{Kind: "coat", Qty: 2, Worn: []int{30}}, sim.Lot{Kind: "salt", Qty: 3, Bought: sim.Purchase{Seller: "John Ellis of Andover", At: time.Unix(1_790_000_000, 0).UTC()}}),
	}
}

const (
	firstTrip  = "99999999-0000-4000-8000-000000000001"
	secondTrip = "99999999-0000-4000-8000-000000000002"
)

func (v *awayVillage) do(c sim.Command) any {
	v.t.Helper()
	res, err := c.Fn(v.w)
	if err != nil {
		v.t.Fatal(err)
	}
	return res
}

func TestIntegration_Guest_ComesAgainAndIsKnown(t *testing.T) {
	v := newAwayVillage(t)
	// The guest is the John Ellis of Andover: every install has the same ids.
	id := v.do(sim.GuestArrives(guestArrival("John Ellis", awayJohn, firstTrip, 40), v.now)).(sim.ActorID)
	if id == awayJohn {
		t.Fatal("the guest has the id of our own John Ellis")
	}
	came, leaves := v.w.Actors[id].Guest.Visit.Since, v.w.Actors[id].Guest.Visit.LeavesOn
	if came.IsZero() || !leaves.After(came.Add(24*time.Hour)) {
		t.Fatalf("he came at %v for two nights, until %v", came, leaves)
	}
	check := func(when string, a *sim.Actor, trip string) {
		t.Helper()
		if a == nil {
			t.Fatalf("%s: he is not there", when)
		}
		if a.DisplayName != "John Ellis of Andover" || a.Kind != sim.KindNPCShared || a.LLMAgent != "" || a.Guest == nil ||
			*a.Guest != (sim.GuestMark{VillageID: "11111111-1111-4111-8111-111111111111", VillageName: "Andover", HomeActorID: awayJohn, Trip: trip,
				Visit: sim.GuestVisit{Since: came, LeavesOn: leaves, Shop: "Ellis's Tavern", Count: map[string]int{firstTrip: 1, secondTrip: 2}[trip]}}) {
			t.Errorf("%s: %q, kind %v, agent %q, from %+v", when, a.DisplayName, a.Kind, a.LLMAgent, a.Guest)
		}
		if r := a.Relationships[awayHannah]; r == nil || len(r.SalientFacts) != 1 {
			t.Errorf("%s: he remembers of Hannah %+v", when, r)
		}
		hannah := v.w.Actors[awayHannah]
		if r := hannah.Relationships[id]; r == nil || len(r.SalientFacts) != 1 || r.SummaryText != "He pays at once." {
			t.Errorf("%s: Hannah remembers of him %+v", when, r)
		}
		if _, known := hannah.Acquaintances["John Ellis of Andover"]; !known {
			t.Errorf("%s: Hannah knows %v", when, hannah.Acquaintances)
		}
		if r := hannah.Relationships[awayJohn]; r == nil || r.SummaryText != "An honest shopkeeper." {
			t.Errorf("%s: what she thinks of our own John is %+v", when, r)
		}
		if n := v.count(`SELECT count(*) FROM agent_action_log WHERE actor_id = $1`, string(id)); n != 1 {
			t.Errorf("%s: %d lines of him in the log, want 1", when, n)
		}
	}
	v.do(sim.RecordInteraction(awayHannah, id, sim.InteractionHeard, "I keep the tavern at home.", v.now))
	v.do(sim.RecordInteraction(id, awayHannah, sim.InteractionHeard, "Good day.", v.now))
	v.w.Actors[awayHannah].Relationships[id].SummaryText = "He pays at once."
	v.w.Actors[awayHannah].Acquaintances = map[string]sim.Acquaintance{"John Ellis of Andover": {FirstInteractedAt: v.now}}
	v.save("with him here")
	v.exec(`INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name)
		VALUES ($1, now(), 'agent', 'spoke', '{"text": "Good day."}', 'ok', 'John Ellis of Andover')`, string(id))

	v.start()
	// After a restart nobody knows yet if his home still has him on this journey (LLM-1546).
	a := v.w.AwayActors[id]
	check("after a restart", a, firstTrip)
	if a.Coins != 40 || a.Goods.Count("salt") != 3 || a.Goods.Count("coat") != 2 || a.Goods.Row("salt").Bought.Seller != "John Ellis of Andover" || a.Away.Status != sim.AwayHeld || a.Away.Coins != 0 || a.Away.Pack.Len() != 0 {
		t.Errorf("after a restart he has %d coins and %v", a.Coins, a.Goods.Counts())
	}
	if our := v.w.Actors[awayJohn]; our == nil || our.Guest != nil || our.DisplayName != "John Ellis" || our.Coins != 60 {
		t.Errorf("our own John Ellis is %+v", our)
	}

	v.do(sim.GuestLeaves(id, v.now))
	v.restart("after he left")
	if v.w.Actors[id] != nil {
		t.Fatal("he has gone home and is in the village")
	}
	gone := v.w.AwayActors[id]
	check("gone home, after a restart", gone, firstTrip)
	if gone.Away.Status != sim.AwayLeft || gone.Away.Coins != 40 || gone.Away.Pack.Len() != 2 || gone.Coins != 0 || gone.Goods.Len() != 0 {
		t.Errorf("he left with %+v, and %d coins and %v are still here", gone.Away, gone.Coins, gone.Goods.Counts())
	}
	v.restart("once more")

	if back := v.do(sim.GuestArrives(guestArrival("John Ellis", awayJohn, secondTrip, 7), v.now)); back != id {
		t.Errorf("at the second visit his id is %v, was %v", back, id)
	}
	v.restart("at his second visit")
	check("at his second visit", v.w.AwayActors[id], secondTrip)
	if a := v.w.AwayActors[id]; a.Coins != 7 || a.Goods.Count("salt") != 3 || a.Away.Status != sim.AwayHeld || len(v.w.AwayActors) != 1 {
		t.Errorf("at his second visit he has %d coins and %v, %d people are away", a.Coins, a.Goods.Counts(), len(v.w.AwayActors))
	}
}

// TestIntegration_Guest_CrashAtEachStep: a crash is a world that is loaded from its last
// save. He is here, gone or never came, as that save says, and always one person.
func TestIntegration_Guest_CrashAtEachStep(t *testing.T) {
	v := newAwayVillage(t)
	where := func(id sim.ActorID) string {
		here, away := v.w.Actors[id] != nil, v.w.AwayActors[id] != nil
		if away && !here && v.w.AwayActors[id].Away.Status == sim.AwayHeld {
			return "held"
		}
		return map[[2]bool]string{{true, false}: "here", {false, true}: "gone", {false, false}: "unknown", {true, true}: "both"}[[2]bool{here, away}]
	}
	id, err := sim.GuestActorID("11111111-1111-4111-8111-111111111111", awayJohn)
	if err != nil {
		t.Fatal(err)
	}
	step := func(what string, c sim.Command, before, after string) {
		t.Helper()
		v.do(c)
		v.start() // without a save
		if got := where(id); got != before {
			t.Errorf("%s, crash before the save: %s, want %s", what, got, before)
		}
		v.do(c)
		v.restart("after " + what)
		if got := where(id); got != after {
			t.Errorf("%s, crash after the save: %s, want %s", what, got, after)
		}
	}
	step("he comes", sim.GuestArrives(guestArrival("John Ellis", awayJohn, firstTrip, 40), v.now), "unknown", "held")
	step("he leaves", sim.GuestLeaves(id, v.now), "held", "gone")
	step("he comes again", sim.GuestArrives(guestArrival("John Ellis", awayJohn, secondTrip, 40), v.now), "gone", "held")
}

// TestIntegration_Guest_UniqueNames: the database refuses a second person with the name of
// a guest, and the engine refuses him first, so no save fails.
func TestIntegration_Guest_UniqueNames(t *testing.T) {
	v := newAwayVillage(t)
	id := v.do(sim.GuestArrives(guestArrival("John Ellis", awayJohn, firstTrip, 0), v.now)).(sim.ActorID)
	v.save("with the guest")
	for who, sql := range map[string]string{ // each has another constraint to break
		"a villager":                         `UPDATE actor SET display_name = 'John Ellis of Andover' WHERE id = '` + string(awayHannah) + `'`,
		"a player":                           `UPDATE actor SET display_name = 'John Ellis of Andover' WHERE id = '` + string(awayWendy) + `'`,
		"another guest":                      `INSERT INTO actor (id, display_name, current_x, current_y, guest_village_id, guest_village, guest_home_id, guest_trip) SELECT gen_random_uuid(), display_name, 0, 0, guest_village_id, guest_village, guest_home_id, guest_trip FROM actor WHERE id = '` + string(id) + `'`,
		"half a mark":                        `UPDATE actor SET guest_trip = NULL WHERE id = '` + string(id) + `'`,
		"a visit of somebody who lives here": `UPDATE actor SET guest_since = now() WHERE id = '` + string(awayHannah) + `'`,
		"no visit at all":                    `UPDATE actor SET guest_visits = 0 WHERE id = '` + string(id) + `'`,
	} {
		want := "actor_person_name_excl"
		switch who {
		case "half a mark":
			want = "actor_guest_whole"
		case "a visit of somebody who lives here", "no visit at all":
			want = "actor_guest_visit"
		}
		var refused *pgconn.PgError
		if _, err := v.f.Pool.Exec(t.Context(), sql); !errors.As(err, &refused) || refused.ConstraintName != want {
			t.Errorf("%s: the database says %v, want %s", who, err, want)
		}
	}
	// Another person of Andover with the same name, here and after the first has left.
	twin := sim.GuestArrives(guestArrival("John Ellis", awayHannah, firstTrip, 0), v.now)
	for _, when := range []string{"while he is here", "after he has left"} {
		if _, err := twin.Fn(v.w); !errors.Is(err, sim.ErrDisplayNameTaken) {
			t.Errorf("%s, his namesake from the same village: %v", when, err)
		}
		if _, err := sim.SetActorDisplayName(awayHannah, "John Ellis of Andover").Fn(v.w); !errors.Is(err, sim.ErrDisplayNameTaken) {
			t.Errorf("%s, Hannah takes his name: %v", when, err)
		}
		v.save(when)
		if v.w.Actors[id] != nil {
			v.do(sim.GuestLeaves(id, v.now))
		}
	}
}

// TestIntegration_Guest_NotInOurRecords: the nightly push writes into the memory of the
// agent on the row. A guest has none, and also with one he is not in the list.
func TestIntegration_Guest_NotInOurRecords(t *testing.T) {
	v := newAwayVillage(t)
	id := v.do(sim.GuestArrives(guestArrival("Josiah Thorne", awayJohn, firstTrip, 0), v.now)).(sim.ActorID)
	v.save("with the guest")
	v.exec(`UPDATE actor SET llm_memory_agent = 'zbbs-josiah-thorne' WHERE id = $1`, string(id))
	actors, err := NewSimPushStore(v.f.Pool).AgentizedActors(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range actors {
		if a.ID == id {
			t.Errorf("the push would write the day of a guest into %q", a.Agent)
		}
	}
	if len(actors) != 2 {
		t.Errorf("the push has %d people, want John and Hannah", len(actors))
	}
}

// TestIntegration_Guest_NotInTheStarterVillage: a new install does not get our guests.
func TestIntegration_Guest_NotInTheStarterVillage(t *testing.T) {
	f := livedInVillage(t)
	execAll(t, f, `INSERT INTO actor (id, display_name, current_x, current_y, guest_village_id, guest_village, guest_home_id, guest_trip)
		VALUES (gen_random_uuid(), 'Guestname of Andover', 0, 0, gen_random_uuid(), 'Andover', gen_random_uuid(), gen_random_uuid())`)
	if sql := string(mustExport(t, f).SQL); strings.Contains(sql, "Guestname") || !strings.Contains(sql, "INSERT") && !strings.Contains(sql, "COPY") {
		t.Error("the copy has a guest in it, or nothing")
	}
}

// TestIntegration_Guest_DownMigration: the guests go, and nobody else. The up runs twice
// without harm.
func TestIntegration_Guest_DownMigration(t *testing.T) {
	v := newAwayVillage(t)
	here := v.do(sim.GuestArrives(guestArrival("John Ellis", awayJohn, firstTrip, 40), v.now)).(sim.ActorID)
	gone := v.do(sim.GuestArrives(guestArrival("Hannah Boggs", awayHannah, firstTrip, 40), v.now)).(sim.ActorID)
	v.do(sim.GuestLeaves(gone, v.now))
	v.save("with both")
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
		v.exec(string(sql))
	}
	run("LLM-1544-guest-names_up.sql")
	if v.start(); v.w.AwayActors[here] == nil || v.w.AwayActors[gone] == nil {
		t.Fatal("the up, run again, lost a guest")
	}
	v.do(sim.GuestLeaves(here, v.now)) // or the first one of these stops
	v.save("nobody is here as a guest")
	run("LLM-1546b-journeys_down.sql")
	run("LLM-1544-guest-names_down.sql")
	run("LLM-1544-guest-names_up.sql")
	run("LLM-1546b-journeys_up.sql")
	v.start()
	if len(v.w.Actors) != 3 || len(v.w.AwayActors) != 0 || v.w.Actors[awayJohn].Coins != 60 {
		t.Errorf("after the down %d people are here and %d away", len(v.w.Actors), len(v.w.AwayActors))
	}
	v.restart("after the down")
}

// TestIntegration_Guest_StillKnownAfterARestart: a guest has gone home, and the engine has
// started again. The village still knows that there are two of the name. In one that never
// had a guest the answer is that from before.
func TestIntegration_Guest_StillKnownAfterARestart(t *testing.T) {
	for visited, want := range map[bool]string{true: "John Ellis is here, and that is somebody else", false: `no one named "John Ellis of Andover"`} {
		v := newAwayVillage(t)
		if visited {
			id := v.do(sim.GuestArrives(guestArrival("John Ellis", awayJohn, firstTrip, 0), v.now)).(sim.ActorID)
			v.do(sim.GuestLeaves(id, v.now))
		}
		v.restart("before they talk")
		v.w.Actors[awayHannah].Goods.Set("salt", 2)
		scene := v.do(sim.CreateScene("test", sim.NewStructureBound(awayStore), v.now)).(sim.SceneID)
		for _, id := range []sim.ActorID{awayHannah, awayJohn} {
			v.do(sim.JoinHuddle(id, awayStore, scene, v.now))
		}
		_, err := sim.GiveItems(awayHannah, "John Ellis of Andover", []sim.PayItemInput{{Item: "salt", Qty: 1}}, "", v.now).Fn(v.w)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("visited %t: %v, want %q", visited, err, want)
		}
	}
}

// TestIntegration_GuestVisit_Migration: the down of LLM-1547 leaves the guests, without
// what is known of their visit, and the up runs twice without harm. A guest without it loads.
func TestIntegration_GuestVisit_Migration(t *testing.T) {
	v := newAwayVillage(t)
	id := v.do(sim.GuestArrives(guestArrival("John Ellis", awayJohn, firstTrip, 40), v.now)).(sim.ActorID)
	v.save("with him")
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"LLM-1547-guest-visit_down.sql", "LLM-1547-guest-visit_up.sql", "LLM-1547-guest-visit_up.sql"} {
		sql, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		v.exec(string(sql))
	}
	v.start()
	if a := v.w.AwayActors[id]; a == nil || a.Guest == nil || a.Guest.VillageName != "Andover" || a.Guest.Visit != (sim.GuestVisit{}) || a.Coins != 40 {
		t.Errorf("he is %+v", a)
	}
	v.save("as he is")
	v.do(sim.GuestLeaves(id, v.now))
	v.do(sim.GuestArrives(guestArrival("John Ellis", awayJohn, secondTrip, 40), v.now))
	v.restart("at the next visit")
	if a := v.w.AwayActors[id]; a == nil || a.Guest.Visit.Count != 2 {
		t.Errorf("at the next visit he is %+v", a)
	}
}
