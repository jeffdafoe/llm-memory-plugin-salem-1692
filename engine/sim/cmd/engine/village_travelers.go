package main

import (
	"errors"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// villageTravelers answers the coordinator's question who is traveling (LLM-1604): our own
// people who are away, and the guests from other villages. It reads the published snapshot,
// so it does not wait for the world.
//
// Somebody whom an operator took out of the village without another one has no journey, and
// those fields stay empty.
func villageTravelers(world *sim.World) villagelink.Answerer {
	return func() (any, error) {
		snap := world.Published()
		if snap == nil {
			return nil, errors.New("the village has not begun")
		}
		t := wire.Travelers{Away: []wire.Traveler{}, Guests: []wire.Traveler{}}
		guest := func(g *sim.GuestMark, name string, kind sim.ActorKind, held bool) {
			t.Guests = append(t.Guests, wire.Traveler{
				Trip: g.Trip, Person: string(g.HomeActorID), Name: name, Player: kind == sim.KindPC, Village: g.VillageID, Since: g.Visit.Since.UTC(), Held: held,
			})
		}
		for _, p := range snap.Away {
			switch p.Status {
			case sim.AwayTraveling:
				who := wire.Traveler{Person: string(p.ID), Name: p.DisplayName, Player: p.Kind == sim.KindPC, Since: p.Since.UTC()}
				if p.Trip != nil {
					who.Trip, who.Village = p.Trip.ID, p.Trip.VillageID
				}
				t.Away = append(t.Away, who)
			case sim.AwayHeld:
				guest(p.Guest, p.BareName(), p.Kind, true)
			}
		}
		for _, a := range snap.Actors {
			if a.Guest != nil {
				guest(a.Guest, a.BareName(), a.Kind, false)
			}
		}
		t.Refused, t.Overdue = snap.JourneysRefused, snap.JourneysOverdue
		return t, nil
	}
}
