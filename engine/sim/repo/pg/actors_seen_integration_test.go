package pg

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_seen_integration_test.go — LLM-1693, real pg: what a player has seen is there after a
// restart, on every place where a player can be, and the migration.

// lookRound lets the world run one empty command, because the look is part of its loop.
func (v *awayVillage) lookRound() {
	v.t.Helper()
	ctx, cancel := context.WithCancel(v.t.Context())
	ended := make(chan struct{})
	go func() { defer close(ended); v.w.Run(ctx) }()
	_, err := v.w.SendContext(ctx, sim.Command{Fn: func(*sim.World) (any, error) { return nil, nil }})
	cancel()
	<-ended
	if err != nil {
		v.t.Fatal(err)
	}
}

func TestIntegration_SeenGround(t *testing.T) {
	v := newAwayVillage(t)
	near, far := sim.TilePos{X: 0, Y: 0}, sim.TilePos{X: 70, Y: 20}
	if n := v.count(`SELECT count(*) FROM actor_seen_ground`); n != 0 {
		t.Fatalf("%d rows before anybody has looked", n)
	}
	// From before the migration: the first snapshot has what is round her, and the rest is dark.
	at := v.w.Actors[awayWendy].Pos
	if g := v.w.Published().Actors[awayWendy].Seen; !g.Has(at.X, at.Y) || g.Has(far.X, far.Y) {
		t.Fatalf("at the start: her tile %v, far off %v", g.Has(at.X, at.Y), g.Has(far.X, far.Y))
	}
	v.w.Actors[awayWendy].Pos = near
	v.lookRound()
	v.save("at the first place")
	v.w.Actors[awayWendy].Pos = far
	v.lookRound()

	// A crash: what she saw since the last save is lost, and nothing else.
	v.start()
	if g := v.w.Actors[awayWendy].Seen; !g.Has(near.X, near.Y) || g.Has(far.X, far.Y) {
		t.Fatalf("after a crash: near %v, far %v", g.Has(near.X, near.Y), g.Has(far.X, far.Y))
	}
	v.w.Actors[awayWendy].Pos = far
	v.lookRound()
	want := v.w.Actors[awayWendy].Seen
	same := func(when string, a *sim.Actor, want *sim.SeenGround) {
		t.Helper()
		if a == nil || a.Seen == nil || a.Seen.Area() != want.Area() || !bytes.Equal(a.Seen.Bits(), want.Bits()) {
			t.Fatalf("%s she has seen something else", when)
		}
	}
	v.restart("a restart")
	same("after a restart", v.w.Actors[awayWendy], want)

	// A save with nothing new leaves the row alone.
	const version = `SELECT xmin::text::bigint FROM actor_seen_ground WHERE actor_id = $1`
	before := v.count(version, string(awayWendy))
	v.save("nothing new")
	if after := v.count(version, string(awayWendy)); after != before {
		t.Error("a save with nothing new writes the row")
	}

	// While she is in another village her own one keeps it.
	v.putAway(awayWendy, sim.AwayTraveling)
	v.restart("while she is away")
	same("while she is away", v.w.AwayActors[awayWendy], want)

	// A guest comes, goes home, and comes again after a restart.
	in := guestArrival("Jeff", "77777777-7777-4777-8777-777777777701", firstTrip, 10)
	in.Login = "jeff"
	jeff := v.do(sim.GuestArrives(in, v.now)).(sim.ActorID)
	v.w.Actors[jeff].Pos = near
	v.lookRound()
	seen := v.w.Actors[jeff].Seen
	v.do(sim.GuestLeaves(jeff, v.now))
	v.restart("the guest is at home")
	same("at home the guest", v.w.AwayActors[jeff], seen)
	in.Mark.Trip = secondTrip
	if again := v.do(sim.GuestArrives(in, v.now)).(sim.ActorID); again != jeff {
		t.Fatalf("he is %s, and was %s", again, jeff)
	}
	same("on his second visit the guest", v.w.Actors[jeff], seen)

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
	run("LLM-1693-seen-ground_up.sql") // again
	if n := v.count(`SELECT count(*) FROM actor_seen_ground`); n != 2 {
		t.Errorf("%d rows after the up was run again, want 2", n)
	}
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE actor_seen_ground SET height = height + 8`); err == nil {
		t.Error("the table takes a row whose bits do not fit its land")
	}
	run("LLM-1693-seen-ground_down.sql")
	run("LLM-1693-seen-ground_up.sql")
	if n := v.count(`SELECT count(*) FROM actor_seen_ground`); n != 0 {
		t.Errorf("%d rows after down and up", n)
	}
}
