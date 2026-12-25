package sim

import (
	"maps"
	"slices"
	"time"
)

// walk_round.go — how a walker keeps clear of other people, and how the clients
// hear of it (LLM-1583).
//
// A client draws a walk along the path it was told, and up to one tile ahead of the
// engine's tile. So a walker goes round people before standing next to them, and
// every change of the path is told.

const (
	// walkLooksAhead is how many tiles ahead a walker sees somebody who stands in
	// the way.
	walkLooksAhead = 3
	// walkSeesOncoming is the same for somebody who comes the other way: the two
	// close in on each other by two tiles a tick.
	walkSeesOncoming = 5
	// walkRoundPeople is how many tiles longer the way round them may be. Where it
	// is longer, the walker goes on, and waits and squeezes past as
	// advanceActorViaReroute has it. It stays below LivelockNoProgressThreshold: on
	// the way round, the distance to the goal does not shrink for as many ticks.
	walkRoundPeople = 4
	// walkRoundCart is walkRoundPeople for a cart, which with its team is up to five
	// tiles long and two wide. Below LivelockNoProgressThreshold for the same reason.
	walkRoundCart = 7
	// walkCrowd is how near other people who stand about are kept clear of too, so
	// that the way round one of them does not lead into the next.
	walkCrowd = 6
)

// chooseWay returns the way a walker goes on by, from the tile they stand on. path is
// the shortest one. They keep to the way they are on while it still leads there and is
// not much longer: whoever has stepped aside for somebody would else step back at
// once. Where the way runs into somebody who stands there or comes towards them, or into a
// cart, they go round, if that is not much longer either.
//
// MUST be called from inside a Command.Fn.
func chooseWay(w *World, actor *Actor, grid *WalkGrid, path []GridPoint) []GridPoint {
	if mi := actor.MoveIntent; mi.PushingThrough || mi.NoProgressTicks >= LivelockNoProgressThreshold {
		// A way round would lead back out again, or has led nowhere so far: straight on,
		// and past whoever stands there (advanceActorLocomotion).
		return path
	}
	shortest, longest := path, len(path)+walkRoundPeople
	carts := cartsNear(w, actor.Pos)
	if len(carts) > 0 {
		longest = len(path) + walkRoundCart
	}
	if on := wayTheyAreOn(actor, grid, path[len(path)-1]); on != nil && len(on) <= longest {
		path = on
	}
	people := peopleInTheWay(w, actor, path)
	var cart []GridPoint
	if ahead := path[1:min(len(path), 1+walkSeesOncoming)]; slices.ContainsFunc(ahead, func(tile GridPoint) bool { return carts[tile] }) {
		cart = slices.Collect(maps.Keys(carts))
	}
	if len(people) == 0 && len(cart) == 0 {
		return path
	}
	here, goal := path[0], path[len(path)-1]
	// Round all of them, or else round the cart, or else round the people.
	for _, avoid := range [3][]GridPoint{append(slices.Clone(people), cart...), cart, people} {
		avoid = slices.DeleteFunc(slices.Clone(avoid), func(tile GridPoint) bool { return tile == here || tile == goal })
		if len(avoid) == 0 {
			continue
		}
		if round := FindPathBlocking(grid, here, goal, avoid); len(round) >= 2 && len(round) <= longest {
			return round
		}
		if len(people) == 0 || len(cart) == 0 {
			break // the other tries are the same one
		}
	}
	return shortest // and wait, or squeeze past (advanceActorViaReroute)
}

// cartsNear is the tiles under the carts near a walker, with those that a cart on the
// road goes over next.
func cartsNear(w *World, at Position) map[GridPoint]bool {
	var near map[GridPoint]bool
	for _, c := range w.Environment.Carts {
		if c.At.Chebyshev(at) > 2*walkCrowd {
			continue
		}
		if near == nil {
			near = map[GridPoint]bool{}
		}
		maps.Copy(near, cartGoesOver(w, c, cartWayAhead(w, c, walkLooksAhead)))
	}
	return near
}

// wayTheyAreOn returns the told way from the walker's tile on, or nil when it does not
// lead to goal, or something has been put in it.
func wayTheyAreOn(actor *Actor, grid *WalkGrid, goal GridPoint) []GridPoint {
	ahead := toldAhead(actor)
	if len(ahead) == 0 || ahead[len(ahead)-1] != goal {
		return nil
	}
	for _, tile := range ahead {
		if !grid.CanWalk(tile.X, tile.Y) {
			return nil
		}
	}
	told := actor.MoveIntent.Path
	return told[len(told)-len(ahead)-1:]
}

// peopleInTheWay returns the tiles to keep clear of for whoever is in the way over the
// next tiles of path, none when nobody is: their own, those that somebody who comes
// towards the walker goes over next, and those of others who stand about.
func peopleInTheWay(w *World, actor *Actor, path []GridPoint) []GridPoint {
	ahead := path[1:min(len(path), 1+walkSeesOncoming)]
	var blocked, standing []GridPoint
	for _, other := range w.Actors {
		// Somebody inside a building keeps the tile of its door.
		if other == actor || other.InsideStructureID != "" || actor.Pos.Chebyshev(other.Pos) > walkCrowd {
			continue
		}
		at := GridPoint{X: other.Pos.X, Y: other.Pos.Y}
		coming := toldAhead(other)
		if len(coming) == 0 {
			standing = append(standing, at)
		}
		i := slices.Index(ahead, at)
		switch {
		case i < 0:
		case len(coming) == 0:
			if i < walkLooksAhead {
				blocked = append(blocked, at)
			}
		case coming[0] == path[i]:
			// path[i] is the tile before ahead[i]. Somebody who goes the same way,
			// or crosses it, is gone when the walker comes there.
			blocked = append(append(blocked, at), coming[:min(len(coming), walkSeesOncoming)]...)
		}
	}
	if len(blocked) == 0 {
		return nil
	}
	return append(blocked, standing...)
}

// toldAhead returns the tiles a walker is still to go of the told path, nil for
// somebody who stands or waits.
func toldAhead(a *Actor) []GridPoint {
	if a.MoveIntent == nil {
		return nil
	}
	here := GridPoint{X: a.Pos.X, Y: a.Pos.Y}
	for i, tile := range a.MoveIntent.Path {
		if tile == here {
			return a.MoveIntent.Path[i+1:]
		}
	}
	return nil
}

// tellWay tells the clients the way a walker is on, from the tile they stand on, if
// it is not the one last told. A way of that one tile says that they wait there.
//
// MUST be called from inside a Command.Fn, after the step.
func tellWay(w *World, actor *Actor, attemptID MovementAttemptID, way []GridPoint, now time.Time) {
	mi := actor.MoveIntent
	if mi == nil || mi.AttemptID != attemptID || len(way) == 0 || onToldWay(actor, way) {
		return
	}
	mi.Path = way
	w.emit(&ActorWayChanged{ActorID: actor.ID, Path: way, MovementAttemptID: attemptID, At: now})
}

// onToldWay reports whether way leads on as the clients were told.
func onToldWay(actor *Actor, way []GridPoint) bool {
	told := actor.MoveIntent.Path
	ahead := toldAhead(actor)
	return len(told) > 0 && told[len(told)-len(ahead)-1] == way[0] && slices.Equal(ahead, way[1:])
}
