package pg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_guest_player_integration_test.go — LLM-1552, real pg: a guest who is a player.

func TestIntegration_GuestPlayer(t *testing.T) {
	v := newAwayVillage(t)
	run := func(name string) error {
		t.Helper()
		dir, err := findMigrationsDir()
		if err != nil {
			t.Fatal(err)
		}
		sql, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		_, err = v.f.Pool.Exec(t.Context(), string(sql))
		if err != nil {
			_, _ = v.f.Pool.Exec(t.Context(), "ROLLBACK")
		}
		return err
	}
	const up, down = "LLM-1552-guest-players_up.sql", "LLM-1552-guest-players_down.sql"
	in := guestArrival("Jeff Cole", awayJohn, firstTrip, 40)
	in.Login = "jeff"
	old := v.do(sim.GuestArrives(in, v.now)).(sim.ActorID)
	v.restart("while he is here")
	if a := v.w.AwayActors[old]; a == nil || a.LoginUsername != "jeff@andover" || !a.GuestIsPlayer() {
		t.Fatalf("after a restart he is %+v", a)
	}
	if err := run(down); err == nil || !strings.Contains(err.Error(), "Jeff Cole of Andover") {
		t.Fatalf("the down, with a player held: %v", err)
	}

	// The same login for another character, in one save. Either row can be written first, so
	// there are some of them.
	v.do(sim.GuestLeaves(old, v.now))
	v.save("he has gone")
	last := old
	for i, home := range []sim.ActorID{awayHannah, awayJohn, awayHannah, awayJohn} {
		in := guestArrival([]string{"Jeff Dane", "Jeff Cole"}[i%2], home, secondTrip, 1)
		in.Login = "jeff"
		id := v.do(sim.GuestArrives(in, v.now)).(sim.ActorID)
		v.save("the login has moved")
		if v.w.AwayActors[last].LoginUsername != "" {
			t.Fatal("two have the login")
		}
		v.do(sim.GuestLeaves(id, v.now))
		v.save("he has gone again")
		last = id
	}

	for _, name := range []string{down, up, up} {
		if err := run(name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	v.start()
	if a := v.w.AwayActors[last]; a == nil || a.LoginUsername != "" || a.Guest == nil {
		t.Errorf("after down and up he is %+v", a)
	}
	v.save("after down and up")
}
