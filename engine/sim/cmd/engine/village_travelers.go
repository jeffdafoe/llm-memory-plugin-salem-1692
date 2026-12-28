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
// Of our own people the engine does not know yet which journey it is and where to
// (sim.AwayRecord), nor since when a guest is here. Those fields stay empty.
func villageTravelers(world *sim.World) villagelink.Answerer {
	return func() (any, error) {
		snap := world.Published()
		if snap == nil {
			return nil, errors.New("the village has not begun")
		}
		t := wire.Travelers{Away: []wire.Traveler{}, Guests: []wire.Traveler{}}
		for _, p := range snap.Away {
			if p.Status == sim.AwayTraveling { // and not a guest who has gone home
				t.Away = append(t.Away, wire.Traveler{Person: string(p.ID), Name: p.DisplayName, Player: p.Kind == sim.KindPC, Since: p.Since.UTC()})
			}
		}
		for _, a := range snap.Actors {
			if g := a.Guest; g != nil {
				t.Guests = append(t.Guests, wire.Traveler{
					Trip: g.Trip, Person: string(g.HomeActorID), Name: a.BareName(), Player: a.Kind == sim.KindPC, Village: g.VillageID,
				})
			}
		}
		return t, nil
	}
}
