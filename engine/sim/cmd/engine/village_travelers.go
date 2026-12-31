package main

import (
	"cmp"
	"errors"
	"slices"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// travelersInPiece is how many bytes a piece of the answer has. One person more can be on top.
const travelersInPiece = 128 << 10

// villageTravelers answers the coordinator's question who is traveling (LLM-1604): our own
// people who are away, and the guests from other villages, with what they have. It reads the
// published snapshot, so it does not wait for the world.
//
// There can be thousands, so the answer goes in pieces (LLM-1641). All of them are made with the
// first question, and are of one moment. The link asks from one goroutine, so there is no lock.
//
// Somebody whom an operator took out of the village without another one has no journey, and
// those fields stay empty.
func villageTravelers(world *sim.World) func(have string) (any, error) {
	var left []wire.Travelers // the pieces that nobody has asked for yet
	next := ""                // and the Have that asks for the first of them
	return func(have string) (any, error) {
		if have == "" {
			snap := world.Published()
			if snap == nil {
				return nil, errors.New("the village has not begun")
			}
			var err error
			if left, err = inPieces(travelersIn(snap)); err != nil {
				return nil, err
			}
		} else if have != next || len(left) == 0 {
			return nil, errors.New("there is no such piece")
		}
		piece := left[0]
		left, next = left[1:], piece.Next
		return piece, nil
	}
}

func travelersIn(snap *sim.Snapshot) wire.Travelers {
	t := wire.Travelers{Refused: snap.JourneysRefused, Overdue: snap.JourneysOverdue}
	guest := func(g *sim.GuestMark, name string, kind sim.ActorKind, held bool, has *wire.Purse) {
		t.Guests = append(t.Guests, wire.Traveler{
			Trip: g.Trip, Person: string(g.HomeActorID), Name: name, Player: kind == sim.KindPC, Village: g.VillageID, Since: g.Visit.Since.UTC(), Held: held, Has: has,
		})
	}
	for _, p := range snap.Away {
		switch p.Status {
		case sim.AwayTraveling:
			has := &wire.Purse{Coins: p.Coins}
			for kind, qty := range p.Pack.Kinds() {
				addGoods(has, kind, qty)
			}
			who := wire.Traveler{Person: string(p.ID), Name: p.DisplayName, Player: p.Kind == sim.KindPC, Since: p.Since.UTC(), Took: purseForTheWire(p.Took), Has: has}
			if p.Trip != nil {
				who.Trip, who.Village = p.Trip.ID, p.Trip.VillageID
			}
			t.Away = append(t.Away, who)
		case sim.AwayHeld:
			guest(p.Guest, p.BareName(), p.Kind, true, purseForTheWire(p.Own))
		}
	}
	for _, a := range snap.Actors {
		if a.Guest != nil {
			guest(a.Guest, a.BareName(), a.Kind, false, purseForTheWire(&sim.Purse{Coins: a.Coins, Goods: a.Goods.Counts()}))
		}
	}
	slices.SortFunc(t.Guests, func(a, b wire.Traveler) int {
		return cmp.Or(cmp.Compare(a.Village, b.Village), cmp.Compare(a.Trip, b.Trip))
	})
	for _, e := range snap.JourneysEnded {
		t.Ended = append(t.Ended, wire.Ended{Trip: e.Trip, Village: e.VillageID, How: e.How, Took: purseForTheWire(e.Took), Brought: purseForTheWire(&e.Brought)})
	}
	return t
}

func purseForTheWire(p *sim.Purse) *wire.Purse {
	if p == nil {
		return nil
	}
	out := &wire.Purse{Coins: p.Coins}
	for kind, n := range p.Goods {
		addGoods(out, kind, n)
	}
	return out
}

func addGoods(p *wire.Purse, kind sim.ItemKind, n int) {
	if n <= 0 {
		return
	}
	if p.Goods == nil {
		p.Goods = map[string]int{}
	}
	p.Goods[string(kind)] += n
}

// inPieces cuts an answer. Each piece has the Next that asks for the one behind it. The lists of
// a piece are never nil: a list that is missing is no answer.
func inPieces(all wire.Travelers) ([]wire.Travelers, error) {
	empty := wire.Travelers{Away: []wire.Traveler{}, Guests: []wire.Traveler{}, Refused: all.Refused, Overdue: all.Overdue}
	pieces, size := []wire.Travelers{empty}, 0
	add := func(what any, put func(piece *wire.Travelers)) error {
		line, err := wire.Encode(what)
		if err != nil {
			return err
		}
		if size > 0 && size+len(line) > travelersInPiece {
			pieces[len(pieces)-1].Next = wire.Random(8)
			pieces, size = append(pieces, empty), 0
		}
		size += len(line) + 1
		put(&pieces[len(pieces)-1])
		return nil
	}
	for _, t := range all.Away {
		if err := add(t, func(p *wire.Travelers) { p.Away = append(p.Away, t) }); err != nil {
			return nil, err
		}
	}
	for _, t := range all.Guests {
		if err := add(t, func(p *wire.Travelers) { p.Guests = append(p.Guests, t) }); err != nil {
			return nil, err
		}
	}
	for _, e := range all.Ended {
		if err := add(e, func(p *wire.Travelers) { p.Ended = append(p.Ended, e) }); err != nil {
			return nil, err
		}
	}
	return pieces, nil
}
