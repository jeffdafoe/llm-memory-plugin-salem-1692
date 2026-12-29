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
		_, err = v.f.Pool.Exec(t.Context(), string(sql)) // after a fault the pool drops the connection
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

	// The new row gets the login before the old one loses it: the constraint must wait for the
	// end of the transaction, and still hold there.
	v.do(sim.GuestLeaves(old, v.now))
	other := guestArrival("Jeff Dane", awayHannah, secondTrip, 1)
	other.Login = "jane"
	next := v.do(sim.GuestArrives(other, v.now)).(sim.ActorID)
	v.save("two logins")
	const move, drop = `UPDATE actor SET login_username = 'jeff@andover' WHERE id = '`, `UPDATE actor SET login_username = NULL WHERE id = '`
	if _, err := v.f.Pool.Exec(t.Context(), move+string(next)+`'`); err == nil {
		t.Error("two rows have one login")
	}
	v.exec(`BEGIN; ` + move + string(next) + `'; ` + drop + string(old) + `'; COMMIT`)
	v.start()
	if v.w.AwayActors[next].LoginUsername != "jeff@andover" || v.w.AwayActors[old].LoginUsername != "" {
		t.Errorf("%q and %q", v.w.AwayActors[next].LoginUsername, v.w.AwayActors[old].LoginUsername)
	}
	v.do(sim.GuestLeaves(next, v.now))

	// The same by the engine itself, in one save.
	last := next
	for i, home := range []sim.ActorID{awayJohn, awayHannah, awayJohn, awayHannah} {
		in := guestArrival([]string{"Jeff Cole", "Jeff Dane"}[i%2], home, secondTrip, 1)
		in.Login = "jeff"
		id := v.do(sim.GuestArrives(in, v.now)).(sim.ActorID)
		v.restart("the login has moved")
		if v.w.AwayActors[last].LoginUsername != "" || v.w.AwayActors[id].LoginUsername != "jeff@andover" {
			t.Fatal("the login did not move")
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
