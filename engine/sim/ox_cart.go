package sim

import (
	"errors"
	"log"
	"time"
)

// ox_cart.go — LLM-1578. The lumberyard's ox cart on the map, and driving it.
//
// There is one cart, or none (WorldEnvironment.OxCart). It stands on a block of 2x2
// tiles. A villager who takes it (DriveOxCart) leads it over a way of its own
// (ox_cart_way.go) at half a walker's pace; while he does, his own tile is the
// block's north-west one and the client draws him beside the oxen. When he gets
// there he stands beside them, and the cart stays where it is.
//
//	DriveOxCart ──▶ way found and checked ──▶ MoveIntent{Kind: ox_cart, Position: the last block}
//	locomotion tick, every OxCartStepDivisor-th ──▶ advanceOxCart, one tile:
//	    something new stands in the way ──▶ a new way from here, or it stops there
//	    a person stands in the way      ──▶ round them, else wait, else past them
//	the last block ──▶ he steps beside it, ActorArrived
//
// While a man leads the cart, nothing else sends him anywhere: MoveActor refuses,
// RouteInFlight counts him as carried, and the reactor holds his turns.
//
// Saved: the cart in world_state.ox_cart, and the trip as the driver's
// move_destination, both in the same checkpoint. After a restart
// ResumeCheckpointedWalks gives him the cart again and the way is found anew.

const (
	// OxCartStepDivisor slows the cart to half a walker's pace: a step on every
	// second locomotion tick. The client's world.gd OX_CART_PACE is the other side.
	OxCartStepDivisor = 2
	// oxCartReachTiles is how near a man must be to take the cart.
	oxCartReachTiles = 4
	// oxCartPatience is how many steps the cart waits for people who stand in its
	// way and leave no room, before it goes past them (about 13 seconds).
	oxCartPatience = 10
	// OxCartMaxWood and OxCartMaxBoards are full loads, in the levels that the
	// client has pictures for.
	OxCartMaxWood   = 3
	OxCartMaxBoards = 2
)

// MoveDestinationOxCart is a walk that leads the ox cart. Position is the block the
// cart goes to.
const MoveDestinationOxCart MoveDestinationKind = "ox_cart"

var (
	ErrNoOxCart       = errors.New("there is no ox cart in the village")
	ErrOxCartOut      = errors.New("the ox cart is out with somebody")
	ErrOxCartNoWay    = errors.New("the ox cart cannot get there")
	ErrOxCartNoRoom   = errors.New("the ox cart does not fit there")
	ErrOxCartFacing   = errors.New("facing must be east, south, west or north")
	ErrOxCartLoad     = errors.New("no such load")
	ErrOxCartTooFar   = errors.New("too far from the ox cart to take it")
	ErrCannotDriveNow = errors.New("cannot take the ox cart now")
	ErrLeadsOxCart    = errors.New("you are leading the oxen, and cannot leave them on the road — see the cart to its place first")
)

// oxCartFacings names the headings, in cartStep's order.
var oxCartFacings = [4]string{"east", "south", "west", "north"}

// OxCart is the cart as it stands or goes. REPLACED whole on every change, never
// edited in place, so the snapshot and the checkpoint may share it.
type OxCart struct {
	At     Position // the north-west tile of the block its team stands on
	Facing string   // the way the team faces: one of oxCartFacings
	// Driver is who leads it now; empty while it stands. Not saved: the driver's own
	// walk says it.
	Driver ActorID
	Wood   int // 0 to OxCartMaxWood
	Boards int // 0 to OxCartMaxBoards
}

func (c *OxCart) heading() cartHeading {
	for h, name := range oxCartFacings {
		if c.Facing == name {
			return cartHeading(h)
		}
	}
	return cartAnyway
}

// Valid reports whether a cart from outside the engine is one it can have.
func (c *OxCart) Valid() bool {
	return c.heading() != cartAnyway && inCartMap(c.At) && c.Wood >= 0 && c.Wood <= OxCartMaxWood && c.Boards >= 0 && c.Boards <= OxCartMaxBoards
}

// OxCartChanged is emitted when the cart is put down or taken away, taken or left
// standing, or loaded otherwise. Not for its steps. Cart is nil when it is gone.
type OxCartChanged struct {
	EventBase
	Cart *OxCart
	At   time.Time
}

func (OxCartChanged) isSimEvent() {}

// setOxCart puts a changed cart in the world and tells everybody.
func setOxCart(w *World, c *OxCart, now time.Time) {
	w.Environment.OxCart = c
	w.emit(&OxCartChanged{Cart: c, At: now})
}

// LeadsOxCart reports whether the actor is on the road with the cart.
//
// MUST be called from inside a Command.Fn.
func LeadsOxCart(w *World, id ActorID) bool {
	c := w.Environment.OxCart
	return id != "" && c != nil && c.Driver == id
}

// PlaceOxCart puts the cart in the village, or puts it somewhere else.
func PlaceOxCart(at Position, facing string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		c := &OxCart{At: at, Facing: facing}
		if c.heading() == cartAnyway {
			return nil, ErrOxCartFacing
		}
		if was := w.Environment.OxCart; was != nil {
			if was.Driver != "" {
				return nil, ErrOxCartOut
			}
			c.Wood, c.Boards = was.Wood, was.Boards
		}
		ground, err := newCartGround(w, nil)
		if err != nil {
			return nil, err
		}
		rig, under := newCartRig(at, c.heading()), map[GridPoint]bool{}
		if rig.touches(ground, under); !ground.fits(at) || len(under) > 0 {
			return nil, ErrOxCartNoRoom
		}
		setOxCart(w, c, now)
		return c, nil
	}}
}

// RemoveOxCart takes a standing cart out of the village.
func RemoveOxCart(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		c := w.Environment.OxCart
		if c == nil {
			return nil, ErrNoOxCart
		}
		if c.Driver != "" {
			return nil, ErrOxCartOut
		}
		setOxCart(w, nil, now)
		return nil, nil
	}}
}

// LoadOxCart sets what is seen lying on the cart.
func LoadOxCart(wood, boards int, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		was := w.Environment.OxCart
		if was == nil {
			return nil, ErrNoOxCart
		}
		if wood < 0 || wood > OxCartMaxWood || boards < 0 || boards > OxCartMaxBoards {
			return nil, ErrOxCartLoad
		}
		c := *was
		c.Wood, c.Boards = wood, boards
		setOxCart(w, &c, now)
		return &c, nil
	}}
}

// OxCartTrip is what DriveOxCart answers.
type OxCartTrip struct {
	Tiles int
	Stop  Position
	// Touches is how many blocked tiles even the best way goes over: 0 for a clear one.
	Touches int
}

// DriveOxCart has a villager take the cart and lead it to where it can serve
// somebody who stands at a tile: the step of a door, a woodpile.
func DriveOxCart(id ActorID, to Position, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		return driveOxCart(w, id, now, func(ground *cartGround, grid *WalkGrid) map[GridPoint]int {
			return ground.stopsNear(grid, to)
		})
	}}
}

// DriveOxCartToObject is DriveOxCart to a building's step or an object's side.
func DriveOxCartToObject(id ActorID, object VillageObjectID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		obj := w.VillageObjects[object]
		if obj == nil {
			return nil, ErrVillageObjectNotFound
		}
		at, ok := effectiveObjectLoiterTile(w, object)
		if !ok {
			at = obj.Pos.Tile()
		}
		return DriveOxCart(id, at, now).Fn(w)
	}}
}

// resumeOxCart sends a driver on to the block he was bound for (after a restart).
func resumeOxCart(w *World, id ActorID, block Position, now time.Time) error {
	_, err := driveOxCart(w, id, now, func(ground *cartGround, _ *WalkGrid) map[GridPoint]int {
		return map[GridPoint]int{block: 0}
	})
	return err
}

func driveOxCart(w *World, id ActorID, now time.Time, goalsOf func(*cartGround, *WalkGrid) map[GridPoint]int) (OxCartTrip, error) {
	var trip OxCartTrip
	c, a := w.Environment.OxCart, w.Actors[id]
	switch {
	case a == nil:
		return trip, ErrActorNotFound
	case c == nil:
		return trip, ErrNoOxCart
	case c.Driver != "":
		return trip, ErrOxCartOut
	case a.Kind == KindPC || actorIsAmbient(w, a) || actorAsleepAt(a, now) || actorIsResting(a, now) || a.SourceActivity != nil ||
		a.State == StateLaboring || a.InsideStructureID != "" || RouteInFlight(w, id):
		return trip, ErrCannotDriveNow
	case a.Pos.Chebyshev(c.At) > oxCartReachTiles:
		return trip, ErrOxCartTooFar
	}
	ground, err := newCartGround(w, standingFolk(w, id))
	if err != nil {
		return trip, err
	}
	grid, err := buildWalkGrid(w)
	if err != nil {
		return trip, err
	}
	goals := goalsOf(ground, grid)
	way, touched := ground.way(c.At, c.heading(), goals)
	if way == nil {
		// Boxed in the way it faces: they turn it by hand where it stands.
		way, touched = ground.way(c.At, cartAnyway, goals)
	}
	if way == nil {
		return trip, ErrOxCartNoWay
	}
	if len(touched) > 0 {
		log.Printf("sim/ox_cart: %s has no clear way: %d tile(s) in it, the first at (%d,%d)", id, len(touched), touched[0].X, touched[0].Y)
	}
	leaveCurrentHuddle(w, a, now)
	taken := *c
	taken.Driver = id
	setOxCart(w, &taken, now)
	w.oxCartBeat = OxCartStepDivisor - 1 // the first tick steps
	startOxCartWalk(w, a, way, now)
	return OxCartTrip{Tiles: len(way) - 1, Stop: way[len(way)-1], Touches: len(touched)}, nil
}

// startOxCartWalk puts the driver on a way, which begins where the cart stands, and
// announces it.
func startOxCartWalk(w *World, a *Actor, way []GridPoint, now time.Time) {
	end := way[len(way)-1]
	a.Pos = way[0]
	updateInsideStructureIDFromTileOwnership(w, a)
	a.GatherTargetObjectID, a.VisitTargetObjectID, a.HerdTargetID = "", "", ""
	a.MoveAttemptCounter++
	dest := MoveDestination{Kind: MoveDestinationOxCart, Position: &end}
	a.MoveIntent = &MoveIntent{Destination: dest, AttemptID: a.MoveAttemptCounter, Path: way, BestRemaining: -1}
	w.emit(&ActorMoveStarted{
		ActorID:           a.ID,
		FromPosition:      way[0],
		TargetPosition:    end,
		Path:              way,
		DestinationKind:   MoveDestinationOxCart,
		MovementAttemptID: a.MoveAttemptCounter,
		At:                now,
	})
}

// standingFolk are the tiles of the people and animals who stand about outdoors,
// the driver left out. Those who walk will be gone when the cart comes.
func standingFolk(w *World, driver ActorID) []Position {
	var out []Position
	for id, a := range w.Actors {
		if a != nil && id != driver && a.MoveIntent == nil && a.InsideStructureID == "" {
			out = append(out, a.Pos)
		}
	}
	return out
}

// releaseLostOxCart leaves the cart standing when its driver is no longer on his way
// with it: stopped, moved by an operator, or gone from the village.
func releaseLostOxCart(w *World, now time.Time) {
	c := w.Environment.OxCart
	if c == nil || c.Driver == "" {
		return
	}
	a := w.Actors[c.Driver]
	if a != nil && a.MoveIntent != nil && a.MoveIntent.Destination.Kind == MoveDestinationOxCart {
		return
	}
	left := *c
	left.Driver = ""
	setOxCart(w, &left, now)
	if a != nil && a.Pos == c.At {
		from := a.Pos
		stepBesideOxCart(w, a, &left)
		if a.Pos != from {
			w.emit(&ActorTeleported{ActorID: a.ID, FromPosition: from, ToPosition: a.Pos, InsideStructureID: a.InsideStructureID, At: now})
		}
	}
}

// stepBesideOxCart puts the driver where the client draws him, on the left of his
// team. He stays on the team's tile when he can stand on neither side.
func stepBesideOxCart(w *World, a *Actor, c *OxCart) {
	grid, err := buildWalkGrid(w)
	if err != nil {
		return
	}
	d := cartStep[c.heading()]
	left := GridPoint{X: d.Y, Y: -d.X}
	for _, side := range [2]GridPoint{left, {X: -left.X, Y: -left.Y}} {
		// Beside the rear of the block, where the pair is (half of oxCartRounding
		// behind its middle), and one tile past the block's edge on that side.
		p := c.At
		if side.X != 0 {
			p.X += (1 + 3*side.X) / 2
			p.Y += (1 - d.Y) / 2
		} else {
			p.X += (1 - d.X) / 2
			p.Y += (1 + 3*side.Y) / 2
		}
		if _, indoors := structureContainingTile(w, p); !indoors && grid.CanWalk(p.X, p.Y) {
			a.Pos = p
			return
		}
	}
}

// advanceOxCart leads the cart one tile on. grid is this tick's walk grid.
//
// MUST be called from inside a Command.Fn, for an actor with an ox_cart walk.
func advanceOxCart(w *World, a *Actor, grid *WalkGrid, now time.Time) {
	c := w.Environment.OxCart
	mi := a.MoveIntent
	if c == nil || c.Driver != a.ID || mi.Destination.Position == nil {
		// The cart was taken from under him.
		emitMoveStopped(w, a, mi.Destination, MoveStoppedInvalidated, mi.AttemptID, now)
		clearStoppedMoveIntent(a, mi.AttemptID)
		return
	}
	w.oxCartBeat = (w.oxCartBeat + 1) % OxCartStepDivisor
	if w.oxCartBeat != 0 {
		return
	}
	at := -1
	for i, p := range mi.Path {
		if p == c.At {
			at = i
		}
	}
	if at < 0 || at == len(mi.Path)-1 {
		arriveWithOxCart(w, a, now)
		return
	}
	next := mi.Path[at+1]
	inTheWay, folk := false, false
	for _, t := range cartBlockTiles(next) {
		inTheWay = inTheWay || !grid.CanWalk(t.X, t.Y)
	}
	standing := standingFolk(w, a.ID)
	for _, p := range mi.Path[at+1 : min(at+3, len(mi.Path))] {
		for _, t := range cartBlockTiles(p) {
			for _, s := range standing {
				folk = folk || s == t
			}
		}
	}
	if inTheWay || (folk && mi.StuckTicks < oxCartPatience) {
		// A new way is looked for once each time it is held up.
		if mi.StuckTicks == 0 && turnOxCartAside(w, a, c, standing, now) {
			return
		}
		mi.StuckTicks++
		if inTheWay && mi.StuckTicks >= oxCartPatience {
			emitMoveStopped(w, a, mi.Destination, MoveStoppedBlocked, mi.AttemptID, now)
			clearStoppedMoveIntent(a, mi.AttemptID)
			releaseLostOxCart(w, now)
		}
		return
	}
	if !folk {
		mi.StuckTicks = 0
	}
	from, fromStructure := a.Pos, a.InsideStructureID
	moved := *c
	moved.At = next
	if h := cartHeadingOf(c.At, next); h != cartAnyway {
		moved.Facing = oxCartFacings[h]
	}
	w.Environment.OxCart = &moved
	a.Pos = next
	reconcileInsideAndNarrateDeparture(w, a, now)
	w.emit(&ActorMoved{
		ActorID: a.ID, FromPosition: from, ToPosition: next, FromStructureID: fromStructure, ToStructureID: a.InsideStructureID,
		MovementAttemptID: mi.AttemptID, At: now,
	})
	if at+1 == len(mi.Path)-1 && a.MoveIntent == mi {
		arriveWithOxCart(w, a, now)
	}
}

// turnOxCartAside looks for another way to the same place, round the people who
// stand about, and takes it if it is clear.
func turnOxCartAside(w *World, a *Actor, c *OxCart, standing []Position, now time.Time) bool {
	ground, err := newCartGround(w, standing)
	if err != nil {
		return false
	}
	way, touched := ground.way(c.At, c.heading(), map[GridPoint]int{*a.MoveIntent.Destination.Position: 0})
	if len(way) < 2 || len(touched) > 0 {
		return false
	}
	startOxCartWalk(w, a, way, now)
	return true
}

func arriveWithOxCart(w *World, a *Actor, now time.Time) {
	dest, attempt := a.MoveIntent.Destination, a.MoveIntent.AttemptID
	left := *w.Environment.OxCart
	left.Driver = ""
	setOxCart(w, &left, now)
	stepBesideOxCart(w, a, &left)
	finishArrival(w, a, dest, attempt, now)
}
