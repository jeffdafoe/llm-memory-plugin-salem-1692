package sim

import (
	"errors"
	"log"
	"math"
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
//	    the next tiles are driven in the head first, the cart swinging behind
//	    something new stands there ──▶ a new way from here, or it stops there
//	    a person stands there      ──▶ round them, else wait, else past them
//	    a step ──▶ OxCartChanged, which the client follows, and nothing else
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
	// second locomotion tick. The client's village_ox_cart.gd OX_CART_PACE is the other side.
	OxCartStepDivisor = 2
	// oxCartReachTiles is how near a man must be to take the cart.
	oxCartReachTiles = 4
	// oxCartPatience is how many steps the cart waits (about 13 seconds): for people
	// who stand in its way and leave no room, before it goes past them; and before a
	// thing that shuts its way ends the trip.
	oxCartPatience = 10
	// oxCartRoundPeople is how many tiles longer a way round people may be. They will
	// move on, so it does not go over the other bridge for them.
	oxCartRoundPeople = 12
	// oxCartLooksAhead is how many tiles ahead he watches.
	oxCartLooksAhead = 5
	// oxCartTrail is how many blocks of the way it came a client is told: over these the
	// cart has swung into its place behind the team, to within a few pixels.
	oxCartTrail = 8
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

	// The last blocks it came over, oldest first, for a client that comes when the
	// cart is not straight behind its team (Trail). Not saved: after a restart it is.
	trail   [oxCartTrail]Position
	trailed int
}

// Trail is the way the cart has come, up to oxCartTrail blocks, oldest first and
// without the one it is on. Empty: it stands straight behind its team.
func (c *OxCart) Trail() []Position {
	return append([]Position(nil), c.trail[:c.trailed]...)
}

// comeFrom adds the block it leaves to the trail.
func (c *OxCart) comeFrom(at Position) {
	if c.trailed == len(c.trail) {
		copy(c.trail[:], c.trail[1:])
		c.trailed--
	}
	c.trail[c.trailed] = at
	c.trailed++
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

// cartOnTheRoad is what the engine knows of a trip under way. Not saved: after a restart
// the way is found anew, with the cart straight behind the team.
type cartOnTheRoad struct {
	rig *cartRig // the pair and the cart as they are on the road now
	at  int      // the block of the walk's Path on which the team stands
	// over is what the way goes over all the same, because there is none that is clear.
	over map[GridPoint]bool
	// folk is where people stood when the way was found: it goes round them where it can.
	folk                   map[GridPoint]bool
	heldByFolk, heldByThis int // steps it has waited, for people and for a thing
}

// OxCartChanged is emitted when the cart is put down or taken away, taken or left
// standing, loaded otherwise, and for every tile it goes. Cart is nil when it is gone.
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
		w.oxCartRig = nil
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
		w.oxCartRig = nil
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
	standing := folkNearOxCart(w, id, c.At)
	ground, err := newCartGround(w, standing)
	if err != nil {
		return trip, err
	}
	grid, err := buildWalkGrid(w)
	if err != nil {
		return trip, err
	}
	goals := goalsOf(ground, grid)
	rig := w.oxCartRig
	if rig == nil {
		rig = newCartRig(c.At, c.heading())
	}
	way, touched := ground.way(c.At, c.heading(), rig, goals)
	if way == nil {
		// Boxed in the way it faces: they turn it by hand where it stands.
		if way, touched = turnOxCartByHand(w, ground, goals, now); way == nil {
			return trip, ErrOxCartNoWay
		}
		c, rig = w.Environment.OxCart, w.oxCartRig
	}
	if len(touched) > 0 {
		log.Printf("sim/ox_cart: %s has no clear way: %d tile(s) in it, the first at (%d,%d)", id, len(touched), touched[0].X, touched[0].Y)
	}
	leaveCurrentHuddle(w, a, now)
	taken := *c
	taken.Driver = id
	w.oxCartRig = rig
	setOxCart(w, &taken, now)
	w.oxCartBeat = OxCartStepDivisor - 1 // the first tick steps
	startOxCartWalk(w, a, way, touched, standing, now)
	return OxCartTrip{Tiles: len(way) - 1, Stop: way[len(way)-1], Touches: len(touched)}, nil
}

// turnOxCartByHand turns the standing cart to the facing from which it has the best
// way, if it has room to stand that way, and tells everybody of the turn.
func turnOxCartByHand(w *World, ground *cartGround, goals map[GridPoint]int, now time.Time) (way, touched []GridPoint) {
	c := *w.Environment.OxCart
	var rig *cartRig
	for h, facing := range oxCartFacings {
		if facing == c.Facing {
			continue
		}
		turned, under := newCartRig(c.At, cartHeading(h)), map[GridPoint]bool{}
		if turned.touches(ground, under); len(under) > 0 {
			continue
		}
		if got, over := ground.way(c.At, cartHeading(h), turned, goals); got != nil && (way == nil || len(over) < len(touched)) {
			way, touched, rig = got, over, turned
			c.Facing, c.trailed = facing, 0
		}
	}
	if way != nil {
		w.oxCartRig = rig
		setOxCart(w, &c, now)
	}
	return way, touched
}

// startOxCartWalk puts the driver on a way, which begins where the cart stands, and
// announces it. over is what the way touches all the same, standing the people it was
// found with.
func startOxCartWalk(w *World, a *Actor, way, over []GridPoint, standing []Position, now time.Time) {
	end := way[len(way)-1]
	w.oxCartTrip = &cartOnTheRoad{rig: w.oxCartRig, over: tileSet(over), folk: tileSet(standing)}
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

func tileSet(tiles []GridPoint) map[GridPoint]bool {
	set := make(map[GridPoint]bool, len(tiles))
	for _, p := range tiles {
		set[p] = true
	}
	return set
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

// folkNearOxCart are those of them whom a way from here has to mind. The others will
// have moved on by the time the cart comes to them, or are gone round then.
func folkNearOxCart(w *World, driver ActorID, at Position) []Position {
	var near []Position
	for _, p := range standingFolk(w, driver) {
		if p.Chebyshev(at) <= oxCartLooksAhead+3 {
			near = append(near, p)
		}
	}
	return near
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
	w.oxCartTrip = nil
	setOxCart(w, &left, now)
	// Not when he is off on another walk already: that one begins where he stands.
	if a != nil && a.MoveIntent == nil && a.Pos == c.At {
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

// advanceOxCart leads the cart one tile on.
//
// MUST be called from inside a Command.Fn, for an actor with an ox_cart walk.
func advanceOxCart(w *World, a *Actor, now time.Time) {
	c, mi, trip := w.Environment.OxCart, a.MoveIntent, w.oxCartTrip
	if c == nil || c.Driver != a.ID || trip == nil || trip.at >= len(mi.Path) || mi.Path[trip.at] != c.At {
		// The cart is not with him, or not where this walk has it.
		stopOxCart(w, a, MoveStoppedInvalidated, now)
		return
	}
	w.oxCartBeat = (w.oxCartBeat + 1) % OxCartStepDivisor
	if w.oxCartBeat != 0 {
		return
	}
	if trip.at == len(mi.Path)-1 {
		arriveWithOxCart(w, a, now)
		return
	}
	ahead := mi.Path[trip.at:min(trip.at+oxCartLooksAhead+1, len(mi.Path))]
	thing, folk, newFolk, err := lookAheadOfOxCart(w, a.ID, trip, ahead)
	if err != nil {
		stopOxCart(w, a, MoveStoppedInvalidated, now)
		return
	}
	switch {
	case thing:
		// Something was put there, or fell there, since the way was found.
		// Round the people too if it can be; else a way that they stand in now: he
		// minds them when he comes to them.
		if trip.heldByThis == 0 && (turnOxCartAside(w, a, c, folkNearOxCart(w, a.ID, c.At), math.MaxInt, now) ||
			turnOxCartAside(w, a, c, nil, math.MaxInt, now)) {
			return
		}
		if trip.heldByThis++; trip.heldByThis >= oxCartPatience {
			stopOxCart(w, a, MoveStoppedBlocked, now)
		}
		return
	case newFolk && turnOxCartAside(w, a, c, folkNearOxCart(w, a.ID, c.At), len(mi.Path)-trip.at+oxCartRoundPeople, now):
		return
	case folk && trip.heldByFolk < oxCartPatience:
		trip.heldByFolk++
		return
	}
	trip.heldByThis = 0
	if !folk {
		trip.heldByFolk = 0
	}

	next := mi.Path[trip.at+1]
	heading := cartHeadingOf(c.At, next)
	if heading == cartAnyway {
		stopOxCart(w, a, MoveStoppedInvalidated, now) // not a tile on: no way the search gives
		return
	}
	from, fromStructure := a.Pos, a.InsideStructureID
	moved := *c
	moved.At, moved.Facing = next, oxCartFacings[heading]
	moved.comeFrom(c.At)
	trip.at++
	trip.rig.step(c.At, next)
	a.Pos = next
	setOxCart(w, &moved, now)
	reconcileInsideAndNarrateDeparture(w, a, now)
	w.emit(&ActorMoved{
		ActorID: a.ID, FromPosition: from, ToPosition: next, FromStructureID: fromStructure, ToStructureID: a.InsideStructureID,
		MovementAttemptID: mi.AttemptID, At: now,
	})
	if a.MoveIntent == mi && w.oxCartTrip == trip && trip.at == len(mi.Path)-1 {
		arriveWithOxCart(w, a, now)
	}
}

// lookAheadOfOxCart drives the next tiles of the way in the head. thing: something
// the way was not found with is under the oxen or the cart there. folk: somebody
// stands there. newFolk: somebody stands there, or where the driver will walk, whom
// the way was not found with. Whom they are over already they do not see.
func lookAheadOfOxCart(w *World, driver ActorID, trip *cartOnTheRoad, ahead []GridPoint) (thing, folk, newFolk bool, err error) {
	ground, err := newCartGround(w, nil)
	if err != nil {
		return false, false, false, err
	}
	people := cartFolkGround(standingFolk(w, driver))
	rig := trip.rig.clone()
	things, thingsNow, who, whoNow := map[GridPoint]bool{}, map[GridPoint]bool{}, map[GridPoint]bool{}, map[GridPoint]bool{}
	rig.touches(ground, thingsNow)
	rig.touches(people, whoNow)
	for i := 1; i < len(ahead); i++ {
		rig.step(ahead[i-1], ahead[i], cartTouching{ground, things}, cartTouching{people, who})
		for _, t := range cartBlockTiles(ahead[i]) {
			if ground.isBlocked(t.X, t.Y) {
				things[t] = true
			}
		}
		for _, t := range cartLane(ahead[i], cartHeadingOf(ahead[i-1], ahead[i])) {
			newFolk = newFolk || people.isBlocked(t.X, t.Y) && !trip.folk[t]
		}
	}
	for p := range things {
		thing = thing || !thingsNow[p] && !trip.over[p]
	}
	for p := range who {
		if !whoNow[p] {
			folk = true
			newFolk = newFolk || !trip.folk[p]
		}
	}
	return thing, folk, newFolk, nil
}

// turnOxCartAside looks for another way to the same place, round what is there now and
// round the people standing where it is told, and takes it if it is clear and no longer
// than most. Those people are known then, whether there is a way round them or not.
func turnOxCartAside(w *World, a *Actor, c *OxCart, standing []Position, most int, now time.Time) bool {
	trip := w.oxCartTrip
	trip.folk = tileSet(standing)
	ground, err := newCartGround(w, standing)
	if err != nil {
		return false
	}
	way, touched := ground.way(c.At, c.heading(), trip.rig, map[GridPoint]int{*a.MoveIntent.Destination.Position: 0})
	if len(way) < 2 || len(way) > most || len(touched) > 0 {
		return false
	}
	startOxCartWalk(w, a, way, nil, standing, now)
	return true
}

func arriveWithOxCart(w *World, a *Actor, now time.Time) {
	dest, attempt := a.MoveIntent.Destination, a.MoveIntent.AttemptID
	left := *w.Environment.OxCart
	left.Driver = ""
	w.oxCartTrip = nil
	setOxCart(w, &left, now)
	stepBesideOxCart(w, a, &left)
	finishArrival(w, a, dest, attempt, now)
}

// stopOxCart ends a trip that cannot go on. The cart stands where it is.
func stopOxCart(w *World, a *Actor, why MoveStoppedReason, now time.Time) {
	mi := a.MoveIntent
	emitMoveStopped(w, a, mi.Destination, why, mi.AttemptID, now)
	clearStoppedMoveIntent(a, mi.AttemptID)
	releaseLostOxCart(w, now)
}
