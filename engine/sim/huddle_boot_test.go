package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestReformHuddlesOnBoot: the people of an indoor conversation are in one again
// after a restart, quietly; whoever left, sleeps or has a walk to resume is not.
func TestReformHuddlesOnBoot(t *testing.T) {
	cases := []struct {
		name   string
		change func(charlie *sim.Actor) // charlie is the third of three in the Tavern
		in     bool
	}{
		{"still there", func(*sim.Actor) {}, true},
		{"elsewhere", func(a *sim.Actor) { a.InsideStructureID = "smithy" }, false},
		{"asleep", func(a *sim.Actor) { a.State = sim.StateSleeping }, false},
		{"walk to resume", func(a *sim.Actor) { a.ResumeDestination = &sim.MoveDestination{} }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, cancel := buildHuddleTestWorld(t)
			defer cancel()
			now := time.Now().UTC()
			people := []sim.ActorID{"alice", "bob", "charlie"}
			var before sim.HuddleID
			sendT(t, w, sim.Command{Fn: func(world *sim.World) (any, error) {
				for _, id := range people {
					world.Actors[id].InsideStructureID = "tavern"
					res, err := sim.JoinHuddle(id, "tavern", "", now).Fn(world)
					if err != nil {
						return nil, err
					}
					before = res.(sim.JoinHuddleResult).HuddleID
				}
				// The restart loses every pending turn.
				for _, id := range people {
					world.Actors[id].Warrants = nil
				}
				tc.change(world.Actors["charlie"])
				sim.ReformHuddlesOnBoot(world, now.Add(time.Minute))
				return nil, nil
			}})

			snap := w.Published()
			id := snap.Actors["alice"].CurrentHuddleID
			if id == "" || id == before {
				t.Fatalf("alice's huddle = %q, want a new one (was %q)", id, before)
			}
			if len(snap.Huddles) != 1 {
				t.Errorf("huddles = %d, want 1", len(snap.Huddles))
			}
			if got := snap.Actors["bob"].CurrentHuddleID; got != id {
				t.Errorf("bob's huddle = %q, want alice's %q", got, id)
			}
			want := sim.HuddleID("")
			if tc.in {
				want = id
			}
			if got := snap.Actors["charlie"].CurrentHuddleID; got != want {
				t.Errorf("charlie's huddle = %q, want %q", got, want)
			}
			if _, member := snap.Huddles[id].Members["charlie"]; member != tc.in {
				t.Errorf("charlie in the huddle's members = %v, want %v", member, tc.in)
			}
			onScene := false
			for _, s := range snap.Scenes {
				if _, ok := s.Huddles[id]; ok {
					onScene = true
				}
			}
			if !onScene {
				t.Error("the new huddle is on no scene; buying and selling there would be refused")
			}
			for _, p := range people {
				for _, k := range []sim.WarrantKind{sim.WarrantKindHuddleJoined, sim.WarrantKindHuddlePeerJoined} {
					if actorHasWarrantKind(t, w, p, k) {
						t.Errorf("%s has a %q warrant; a restart must cost no turns", p, k)
					}
				}
			}
		})
	}
}

// One person left is no conversation.
func TestReformHuddlesOnBoot_OneLeft(t *testing.T) {
	w, cancel := buildHuddleTestWorld(t)
	defer cancel()
	now := time.Now().UTC()
	sendT(t, w, sim.Command{Fn: func(world *sim.World) (any, error) {
		for _, id := range []sim.ActorID{"alice", "bob"} {
			world.Actors[id].InsideStructureID = "tavern"
			if _, err := sim.JoinHuddle(id, "tavern", "", now).Fn(world); err != nil {
				return nil, err
			}
		}
		world.Actors["bob"].InsideStructureID = ""
		sim.ReformHuddlesOnBoot(world, now)
		return nil, nil
	}})
	snap := w.Published()
	if len(snap.Huddles) != 0 || snap.Actors["alice"].CurrentHuddleID != "" {
		t.Errorf("huddles = %d, alice in %q; want none", len(snap.Huddles), snap.Actors["alice"].CurrentHuddleID)
	}
}
