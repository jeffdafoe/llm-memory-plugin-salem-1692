package sim

import (
	"errors"
	"log"
	"maps"
	"math"
	"slices"
	"time"
)

// cart.go — LLM-1578, LLM-1582. The carts of the village on the map, and driving them.
//
// A cart (WorldEnvironment.Carts) is one of the kinds in cartBuilds: the lumberyard's
// ox cart, or a small one behind a horse, which anybody may have. It stands on a block
// of 2x2 tiles. A villager who takes it (DriveCart) leads it over a way of its own
// (cart_way.go); while he does, his own tile is the block's north-west one and the
// client draws him beside the team. When he gets there he stands beside it, and the
// cart stays where it is.
//
//	DriveCart ──▶ way found and checked ──▶ MoveIntent{Kind: cart, Position: the last block}
//	locomotion tick, every stepDivisor-th ──▶ advanceCart, one tile:
//	    the next tiles are driven in the head first, the cart swinging behind
//	    something new stands there ──▶ a new way from here, or it stops there
//	    another cart comes there  ──▶ cart_traffic.go
//	    a person stands there      ──▶ round them, else wait, else past them
//	    a step ──▶ CartChanged, which the client follows, and nothing else
//	the last block ──▶ he steps beside it, ActorArrived
//
// While a man leads a cart, nothing else sends him anywhere: MoveActor refuses,
// RouteInFlight counts him as carried, and the reactor holds his turns.
//
// Saved: the carts in world_state.carts, and a trip as the driver's move_destination,
// both in the same checkpoint. After a restart ResumeCheckpointedWalks gives him the
// cart again and the way is found anew.

const (
	// cartReachTiles is how near a man must be to take a cart.
	cartReachTiles = 4
	// cartPatience is how many steps a cart waits (about 13 seconds behind oxen): for
	// people who stand in its way and leave no room, before it goes past them; and
	// before a thing that shuts its way ends the trip.
	cartPatience = 10
	// cartRoundPeople is how many tiles longer a way round people may be. They will
	// move on, so it does not go over the other bridge for them.
	cartRoundPeople = 12
	// cartLooksAhead is how many tiles ahead he watches.
	cartLooksAhead = 5
	// cartTrail is how many blocks of the way it came a client is told: over these the
	// cart has swung into its place behind the team, to within a few pixels.
	cartTrail = 8
)

// MoveDestinationCart is a walk that leads a cart: CartID says which. Position is the
// block it goes to, and ObjectID the hitching post there, if it goes to one.
const MoveDestinationCart MoveDestinationKind = "cart"

var (
	ErrNoCart         = errors.New("there is no such cart in the village")
	ErrCartOut        = errors.New("the cart is out with somebody")
	ErrCartNoWay      = errors.New("the cart cannot get there")
	ErrCartNoRoom     = errors.New("the cart does not fit there")
	ErrCartFacing     = errors.New("facing must be east, south, west or north")
	ErrCartKind       = errors.New("no such kind of cart")
	ErrCartLoad       = errors.New("no such load")
	ErrCartTooFar     = errors.New("too far from the cart to take it")
	ErrCartNotTheirs  = errors.New("the cart belongs to somebody else")
	ErrCartNoYard     = errors.New("the cart belongs to no yard, and goes on no round")
	ErrCartNoLoads    = errors.New("there is no load for the cart to bring")
	ErrCannotDriveNow = errors.New("cannot take the cart now")
	ErrOnCartRound    = errors.New("you are out bringing loads that are paid for — see the round through first")
	ErrLeadsCart      = errors.New("you are leading a cart, and cannot leave it on the road — see it to its place first")
)

// CartID names a cart for as long as it is in the village, over restarts too.
type CartID string

// CartKind is what draws a cart, and with it its size, its pace and what it carries.
type CartKind string

const (
	CartKindOx    CartKind = "ox"
	CartKindHorse CartKind = "horse"
	// CartKindPack is a horse that carries its load on its back (LLM-1713): a cart without one.
	CartKindPack CartKind = "pack"
)

// cartBuild is what one kind of cart is. The client draws the team and the cart by the
// same numbers; TestCartsMatchTheClient holds them together.
type cartBuild struct {
	// stepDivisor is how many locomotion ticks a step takes: 2 is half a walker's pace.
	stepDivisor int
	rounding    float64 // px of the way over which the team's line is averaged
	reach       float64 // px from the middle of the team to the middle of the axle
	// What the ground under the team and under the cart is taken to be, px: half its
	// length along the way and half its width across it.
	teamHalfLength, teamHalfWidth float64
	cartHalfLength, cartHalfWidth float64
	// goods is what can be seen lying on it, each with its fullest level, and room how
	// many levels fit on it together.
	goods map[string]int
	room  int
}

var cartBuilds = map[CartKind]*cartBuild{
	CartKindOx: {
		stepDivisor: 2, rounding: 64, reach: 78,
		teamHalfLength: 30, teamHalfWidth: 26, cartHalfLength: 36, cartHalfWidth: 20,
		goods: map[string]int{"wood": 3, "boards": 2}, room: 5,
	},
	// Four places on the cart, for one piece of anything each.
	CartKindHorse: {
		stepDivisor: 1, rounding: 64, reach: 65,
		teamHalfLength: 28, teamHalfWidth: 12, cartHalfLength: 28, cartHalfWidth: 18,
		goods: map[string]int{"basket": 4, "keg": 4, "sack": 4, "bundle": 4, "crate": 4}, room: 4,
	},
	// The axle is the horse itself: it has to lie somewhere behind the team, or there is no
	// way that it faces.
	CartKindPack: {
		stepDivisor: 1, rounding: 64, reach: 8,
		teamHalfLength: 28, teamHalfWidth: 14, cartHalfLength: 8, cartHalfWidth: 8,
		goods: map[string]int{"keg": packhorseKegs}, room: packhorseKegs,
	},
}

// cartFacings names the headings, in cartStep's order.
var cartFacings = [4]string{"east", "south", "west", "north"}

// CartLoad is what is seen lying on a cart: cartBuild.goods to its level. REPLACED whole
// on every change.
type CartLoad map[string]int

// Cart is a cart as it stands or goes. REPLACED whole on every change, never edited in
// place, so the snapshot and the checkpoint may share it.
type Cart struct {
	ID   CartID
	Kind CartKind
	// Owner is whose it is: only the owner and those who work at the same place take it.
	// Empty: anybody may.
	Owner  ActorID
	At     Position // the north-west tile of the block its team stands on
	Facing string   // the way the team faces: one of cartFacings
	// Driver is who leads it now; empty while it stands. Not saved: the driver's own
	// walk says it.
	Driver ActorID
	Load   CartLoad
	// Post is the hitching post the team is tied to, empty when it is not.
	Post VillageObjectID
	// Home is where a yard's cart belongs; nil for every other. A cart with a home goes
	// out on a round every day that there is a load to bring (cart_round.go). SetOut is
	// when it last did, and Out is true from then until it is home again.
	Home   *CartStand
	SetOut time.Time
	Out    bool
	// Aboard names the orders that a packhorse has taken on this round: not all that were ready
	// hang on it. REPLACED whole. Nil for an ox cart, which takes them all.
	Aboard []OrderID
	// TownWood is how many bundles of firewood on it are the town's (town_wood.go). They
	// stay on it until it stands at the Meeting House, also over a night in the yard.
	TownWood int
	// ShareWood is for the houses in want and goes on the town's pile too; HouseWood is what
	// the town has bought for a house, by house (town_lays_in.go). The map is REPLACED whole.
	ShareWood int
	HouseWood map[StructureID]int
	// Unhitched: the cart stands there without its team, as a yard's cart does at night.
	Unhitched bool

	// The last blocks it came over, oldest first, for a client that comes when the
	// cart is not straight behind its team (Trail), and for the engine after a restart
	// (rigOf).
	trail   [cartTrail]Position
	trailed int
}

// Trail is the way the cart has come, up to cartTrail blocks, oldest first and
// without the one it is on. Empty: it stands straight behind its team.
func (c *Cart) Trail() []Position {
	return append([]Position(nil), c.trail[:c.trailed]...)
}

// CameOver gives a cart from outside the engine the way it has come, as Trail has it. A
// way that does not lead to where it stands, step by step, is left out.
func (c *Cart) CameOver(trail []Position) {
	c.trailed = 0
	if len(trail) > cartTrail {
		return
	}
	for i, p := range trail {
		next := c.At
		if i+1 < len(trail) {
			next = trail[i+1]
		}
		if cartHeadingOf(p, next) == cartAnyway {
			return
		}
	}
	c.trailed = copy(c.trail[:], trail)
}

// comeFrom adds the block it leaves to the trail.
func (c *Cart) comeFrom(at Position) {
	if c.trailed == len(c.trail) {
		copy(c.trail[:], c.trail[1:])
		c.trailed--
	}
	c.trail[c.trailed] = at
	c.trailed++
}

func (c *Cart) heading() cartHeading {
	for h, name := range cartFacings {
		if c.Facing == name {
			return cartHeading(h)
		}
	}
	return cartAnyway
}

// Valid reports whether a cart from outside the engine is one it can have. If its places
// are on the map is for standsOn to say.
func (c *Cart) Valid() bool {
	if c.Home != nil && (&Cart{Facing: c.Home.Facing}).heading() == cartAnyway {
		return false
	}
	return c.ID != "" && cartBuilds[c.Kind] != nil && c.TownWood >= 0 && c.ShareWood >= 0 && !slices.ContainsFunc(slices.Collect(maps.Values(c.HouseWood)), func(n int) bool { return n < 0 }) && c.heading() != cartAnyway && cartBuilds[c.Kind].carries(c.Load)
}

// standsOn reports whether the cart's place and its home are on this land.
func (c *Cart) standsOn(land Area) bool {
	return land.holdsBlock(c.At) && (c.Home == nil || land.holdsBlock(c.Home.At))
}

// dropCartsOffTheMap leaves out a saved cart that no tile of the land is under, at the
// start of the engine. No way could be found for it.
func (w *World) dropCartsOffTheMap() {
	for id, c := range w.Environment.Carts {
		if !c.standsOn(w.Terrain.Where()) {
			log.Printf("sim/cart: the cart %s at %v is not on the map and is left out", id, c.At)
			delete(w.Environment.Carts, id)
		}
	}
}

func (b *cartBuild) carries(load CartLoad) bool {
	all := 0
	for good, level := range load {
		if level < 1 || level > b.goods[good] {
			return false
		}
		all += level
	}
	return all <= b.room
}

// cartState is what the engine knows of a cart beyond what is told and saved.
type cartState struct {
	rig  *cartRig       // how the team and the cart stand to each other; nil: not worked out yet (rigOf)
	beat int            // counts locomotion ticks for its pace
	trip *cartOnTheRoad // the trip under way, nil while the cart stands
}

// stateOf returns a cart's state, a new one for a cart that has none yet.
func (w *World) stateOf(id CartID) *cartState {
	st := w.cartStates[id]
	if st == nil {
		st = &cartState{}
		if w.cartStates == nil {
			w.cartStates = map[CartID]*cartState{}
		}
		w.cartStates[id] = st
	}
	return st
}

// rigOf is how a cart stands on the ground now. After a restart it is led over the last
// blocks it came by once more: it stood there swung out, and must not take other ground.
func rigOf(w *World, c *Cart) *cartRig {
	st := w.stateOf(c.ID)
	if st.rig == nil {
		way := append(c.Trail(), c.At)
		heading := c.heading()
		if len(way) > 1 {
			heading = cartHeadingOf(way[0], way[1])
		}
		st.rig = newCartRig(cartBuilds[c.Kind], way[0], heading)
		for i := 1; i < len(way); i++ {
			st.rig.step(way[i-1], way[i])
		}
	}
	return st.rig
}

// cartOnTheRoad is what the engine knows of a trip under way. Not saved: after a restart
// the way is found anew, with the cart straight behind the team.
type cartOnTheRoad struct {
	at int // the block of the walk's Path on which the team stands
	// over is what the way goes over all the same, because there is none that is clear.
	over map[GridPoint]bool
	// folk is where people stood when the way was found: it goes round them where it can.
	folk map[GridPoint]bool
	// Steps it has waited: for people, for a thing, and for another cart.
	heldByFolk, heldByThis, heldByCart int
	traffic                            cartTraffic
	// aside is the facing to which they turn the cart by hand at the end of a way that only
	// makes way for another one; empty: it stands clear as it comes there.
	aside string
}

// CartChanged is emitted when a cart is put down or taken away, taken or left
// standing, loaded otherwise, and for every tile it goes. Cart is nil when it is gone.
type CartChanged struct {
	EventBase
	ID   CartID
	Cart *Cart
	At   time.Time
}

func (CartChanged) isSimEvent() {}

// setCart puts a changed cart in the world, or takes one out (c is nil), and tells
// everybody. The map is copied: a snapshot may hold the old one.
func setCart(w *World, id CartID, c *Cart, now time.Time) {
	carts := maps.Clone(w.Environment.Carts)
	if carts == nil {
		carts = map[CartID]*Cart{}
	}
	if c == nil {
		delete(carts, id)
		delete(w.cartStates, id)
	} else {
		carts[id] = c
	}
	w.Environment.Carts = carts
	w.emit(&CartChanged{ID: id, Cart: c, At: now})
}

// cartsInOrder lists the carts by id, so that the same village always does the same.
func cartsInOrder(w *World) []*Cart {
	out := make([]*Cart, 0, len(w.Environment.Carts))
	for _, id := range slices.Sorted(maps.Keys(w.Environment.Carts)) {
		out = append(out, w.Environment.Carts[id])
	}
	return out
}

// cartLedBy returns the cart that an actor is on the road with, nil for none.
//
// MUST be called from inside a Command.Fn.
func cartLedBy(w *World, id ActorID) *Cart {
	if id == "" {
		return nil
	}
	for _, c := range w.Environment.Carts {
		if c.Driver == id {
			return c
		}
	}
	return nil
}

// LeadsCart reports whether the actor is on the road with a cart.
//
// MUST be called from inside a Command.Fn.
func LeadsCart(w *World, id ActorID) bool {
	return cartLedBy(w, id) != nil
}

// PlaceCart puts a cart in the village, or puts a standing one somewhere else: then it
// keeps its load and its owner unless c gives others.
func PlaceCart(c Cart, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		c.Driver, c.Post, c.trailed = "", "", 0
		if was := w.Environment.Carts[c.ID]; was != nil {
			if was.Driver != "" {
				return nil, ErrCartOut
			}
			if c.Kind == "" {
				c.Kind = was.Kind
			}
			if c.Kind != was.Kind {
				return nil, ErrCartKind // the clients draw it as what it was
			}
			if c.Load == nil {
				c.Load = was.Load
			}
			if c.Owner == "" {
				c.Owner = was.Owner
			}
			if c.Home == nil {
				c.Home = was.Home
			}
			c.SetOut, c.Out, c.Aboard, c.TownWood, c.ShareWood, c.HouseWood = was.SetOut, was.Out, was.Aboard, was.TownWood, was.ShareWood, was.HouseWood
		}
		build := cartBuilds[c.Kind]
		switch {
		case c.ID == "":
			return nil, ErrNoCart
		case build == nil:
			return nil, ErrCartKind
		case c.heading() == cartAnyway:
			return nil, ErrCartFacing
		case !build.carries(c.Load):
			return nil, ErrCartLoad
		}
		ground, err := newCartGround(w, c.ID, movingCarts(w, c.ID, c.At))
		if err != nil {
			return nil, err
		}
		rig, under := newCartRig(build, c.At, c.heading()), map[GridPoint]bool{}
		if rig.touches(ground, under); !ground.fits(c.At) || len(under) > 0 {
			return nil, ErrCartNoRoom
		}
		w.stateOf(c.ID).rig = nil
		setCart(w, c.ID, &c, now)
		return &c, nil
	}}
}

// RemoveCart takes a standing cart out of the village. The town's wood on it goes on the
// town's pile.
func RemoveCart(id CartID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		c := w.Environment.Carts[id]
		if c == nil {
			return nil, ErrNoCart
		}
		if c.Driver != "" {
			return nil, ErrCartOut
		}
		setCart(w, id, nil, now)
		takeOffTownsWood(w, c)
		return nil, nil
	}}
}

// LoadCart sets what is seen lying on a cart.
func LoadCart(id CartID, load CartLoad, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		was := w.Environment.Carts[id]
		if was == nil {
			return nil, ErrNoCart
		}
		if !cartBuilds[was.Kind].carries(load) {
			return nil, ErrCartLoad
		}
		c := *was
		c.Load = maps.Clone(load)
		setCart(w, id, &c, now)
		return &c, nil
	}}
}

// CartTrip is what DriveCart answers.
type CartTrip struct {
	Tiles int
	Stop  Position
	// Touches is how many blocked tiles even the best way goes over: 0 for a clear one.
	Touches int
}

// DriveCart has a villager take a cart and lead it to where it can serve somebody who
// stands at a tile: the step of a door, a woodpile.
func DriveCart(id ActorID, cart CartID, to Position, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		return driveCart(w, id, cart, "", now, func(ground *cartGround, grid *WalkGrid) map[GridPoint]int {
			return ground.stopsNear(grid, to)
		})
	}}
}

// DriveCartToObject is DriveCart to a building's step or an object's side. At a hitching
// post the team is tied up.
func DriveCartToObject(id ActorID, cart CartID, object VillageObjectID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		obj := w.VillageObjects[object]
		if obj == nil {
			return nil, ErrVillageObjectNotFound
		}
		if isHitchingPost(w, obj) {
			return driveCart(w, id, cart, object, now, func(ground *cartGround, _ *WalkGrid) map[GridPoint]int {
				return roomAtPost(ground, cartBuilds[w.Environment.Carts[cart].Kind], obj.Pos.Tile())
			})
		}
		at, ok := effectiveObjectLoiterTile(w, object)
		if !ok {
			at = obj.Pos.Tile()
		}
		return DriveCart(id, cart, at, now).Fn(w)
	}}
}

// driveCartToBlock leads a cart to one block, or on to it after a restart. post is the
// hitching post there, if any.
func driveCartToBlock(w *World, id ActorID, cart CartID, block Position, post VillageObjectID, now time.Time) (CartTrip, error) {
	return driveCart(w, id, cart, post, now, func(*cartGround, *WalkGrid) map[GridPoint]int {
		return map[GridPoint]int{block: 0}
	})
}

// mayTakeCart: the owner, and those who work at the owner's place; a packhorse also those of
// the owner's house.
func mayTakeCart(w *World, a *Actor, c *Cart) bool {
	if c.Owner == "" || c.Owner == a.ID {
		return true
	}
	owner := w.Actors[c.Owner]
	return owner != nil && (owner.WorkStructureID != "" && owner.WorkStructureID == a.WorkStructureID || c.Kind == CartKindPack && ofTheHouse(owner, a))
}

func driveCart(w *World, id ActorID, cart CartID, post VillageObjectID, now time.Time, goalsOf func(*cartGround, *WalkGrid) map[GridPoint]int) (CartTrip, error) {
	var trip CartTrip
	c, a := w.Environment.Carts[cart], w.Actors[id]
	switch {
	case a == nil:
		return trip, ErrActorNotFound
	case c == nil:
		return trip, ErrNoCart
	case c.Driver != "":
		return trip, ErrCartOut
	case !mayTakeCart(w, a, c):
		return trip, ErrCartNotTheirs
	case a.Kind == KindPC || actorIsAmbient(w, a) || actorAsleepAt(a, now) || actorIsResting(a, now) || a.SourceActivity != nil ||
		a.State == StateLaboring || a.InsideStructureID != "" || w.ActiveRoutes[id].InFlight() || LeadsCart(w, id):
		return trip, ErrCannotDriveNow
	case onCartRound(w, id) && !w.cartRoundMoves:
		return trip, ErrOnCartRound
	case a.Pos.Chebyshev(c.At) > cartReachTiles:
		return trip, ErrCartTooFar
	}
	grid, err := buildWalkGrid(w)
	if err != nil {
		return trip, err
	}
	// Round a cart that comes by, if there is a way. Else he sets out all the same, and
	// minds it when he comes to it. The same for people who stand round him: they shut no
	// road, and he waits for them and then goes past (advanceCart).
	var way, touched []GridPoint
	var facing string
	avoid := inTheWayOfCart(w, id, c)
	for _, round := range [3][]Position{avoid, folkNearCart(w, id, c.At), nil} {
		ground, err := newCartGround(w, cart, round)
		if err != nil {
			return trip, err
		}
		if way, touched, facing = wayOrTurned(w, c, ground, goalsOf(ground, grid)); way != nil {
			avoid = round
			break
		}
	}
	if way == nil {
		return trip, ErrCartNoWay
	}
	if len(touched) > 0 {
		log.Printf("sim/cart: %s has no clear way: %d tile(s) in it, the first at (%d,%d)", id, len(touched), touched[0].X, touched[0].Y)
	}
	leaveCurrentHuddle(w, a, now)
	st := w.stateOf(cart)
	st.rig = rigOf(w, c)
	st.beat = cartBuilds[c.Kind].stepDivisor - 1 // the first tick steps
	turnCartByHand(w, cart, facing, now)
	taken := *w.Environment.Carts[cart]
	taken.Driver, taken.Post, taken.Unhitched = id, "", false
	setCart(w, cart, &taken, now)
	end := way[len(way)-1]
	startCartWalk(w, a, cart, way, touched, avoid, end, post, now)
	return CartTrip{Tiles: len(way) - 1, Stop: end, Touches: len(touched)}, nil
}

// wayOrTurned finds a cart's way to one of the goals. When it is boxed in the way it
// faces, they turn it by hand where it stands: facing is then the one from which it has
// the best way and room to stand, and else the one it has. A nil way: there is none.
func wayOrTurned(w *World, c *Cart, ground *cartGround, goals map[GridPoint]int) (way, touched []GridPoint, facing string) {
	if way, touched = ground.way(c.At, c.heading(), rigOf(w, c), goals); way != nil {
		return way, touched, c.Facing
	}
	for h, name := range cartFacings {
		if name == c.Facing {
			continue
		}
		turned, under := newCartRig(cartBuilds[c.Kind], c.At, cartHeading(h)), map[GridPoint]bool{}
		if turned.touches(ground, under); len(under) > 0 {
			continue
		}
		if got, over := ground.way(c.At, cartHeading(h), turned, goals); got != nil && (way == nil || len(over) < len(touched)) {
			way, touched, facing = got, over, name
		}
	}
	return way, touched, facing
}

// turnCartByHand turns a cart where it stands, and tells everybody. Nothing happens when
// it faces that way already.
func turnCartByHand(w *World, id CartID, facing string, now time.Time) {
	c := *w.Environment.Carts[id]
	if c.Facing == facing {
		return
	}
	c.Facing, c.trailed = facing, 0
	w.stateOf(id).rig = newCartRig(cartBuilds[c.Kind], c.At, c.heading())
	setCart(w, id, &c, now)
}

// startCartWalk puts the driver on a way, which begins where the cart stands, and
// announces it. over is what the way touches all the same, avoid the tiles it was found
// round. to is where the trip ends: another block than the way's last when he only makes
// way for another cart.
func startCartWalk(w *World, a *Actor, cart CartID, way, over []GridPoint, avoid []Position, to GridPoint, post VillageObjectID, now time.Time) {
	trip := &cartOnTheRoad{over: tileSet(over), folk: tileSet(avoid)}
	if was := w.stateOf(cart).trip; was != nil {
		trip.traffic = was.traffic // another way on the same trip
	}
	w.stateOf(cart).trip = trip
	a.Pos = way[0]
	updateInsideStructureIDFromTileOwnership(w, a)
	a.GatherTargetObjectID, a.VisitTargetObjectID, a.HerdTargetID = "", "", ""
	a.MoveAttemptCounter++
	dest := MoveDestination{Kind: MoveDestinationCart, Position: &to, CartID: cart}
	if post != "" {
		dest.ObjectID = &post
	}
	a.MoveIntent = &MoveIntent{Destination: dest, AttemptID: a.MoveAttemptCounter, Path: way, BestRemaining: -1}
	w.emit(&ActorMoveStarted{
		ActorID:           a.ID,
		FromPosition:      way[0],
		TargetPosition:    way[len(way)-1],
		Path:              way,
		DestinationKind:   MoveDestinationCart,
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

// cartToGoOnWith is the cart that somebody was on the road with when the engine stopped,
// while ResumeCheckpointedWalks has not come to them yet, and empty for everybody else.
// Neither they nor the cart stand there: they are about to go on.
func cartToGoOnWith(a *Actor) CartID {
	if a == nil || a.ResumeDestination == nil || a.ResumeDestination.Kind != MoveDestinationCart {
		return ""
	}
	return a.ResumeDestination.CartID
}

// standingFolk are the tiles of the people and animals who stand about outdoors,
// the driver left out. Those who walk will be gone when the cart comes.
func standingFolk(w *World, driver ActorID) []Position {
	var out []Position
	for id, a := range w.Actors {
		if a != nil && id != driver && a.MoveIntent == nil && a.InsideStructureID == "" && cartToGoOnWith(a) == "" {
			out = append(out, a.Pos)
		}
	}
	return out
}

// folkNearCart are those of them whom a way from here has to mind. The others will
// have moved on by the time the cart comes to them, or are gone round then.
func folkNearCart(w *World, driver ActorID, at Position) []Position {
	var near []Position
	for _, p := range standingFolk(w, driver) {
		if p.Chebyshev(at) <= cartLooksAhead+3 {
			near = append(near, p)
		}
	}
	return near
}

// inTheWayOfCart are the tiles that a way from here is found round for now: of people
// who stand near it, and of carts that come by.
func inTheWayOfCart(w *World, driver ActorID, c *Cart) []Position {
	return append(folkNearCart(w, driver, c.At), movingCarts(w, c.ID, c.At)...)
}

// releaseLostCarts leaves a cart standing when its driver is no longer on his way with
// it: stopped, moved by an operator, or gone from the village.
func releaseLostCarts(w *World, now time.Time) {
	for _, c := range cartsInOrder(w) {
		if c.Driver == "" {
			continue
		}
		a := w.Actors[c.Driver]
		if a != nil && a.MoveIntent != nil && a.MoveIntent.Destination.Kind == MoveDestinationCart && a.MoveIntent.Destination.CartID == c.ID {
			continue
		}
		left := *c
		left.Driver = ""
		w.stateOf(c.ID).trip = nil
		setCart(w, c.ID, &left, now)
		// Not when he is off on another walk already: that one begins where he stands.
		if a != nil && a.MoveIntent == nil && a.Pos == c.At {
			from := a.Pos
			stepBesideCart(w, a, &left)
			if a.Pos != from {
				w.emit(&ActorTeleported{ActorID: a.ID, FromPosition: from, ToPosition: a.Pos, InsideStructureID: a.InsideStructureID, At: now})
			}
		}
	}
}

// stepBesideCart puts the driver where the client draws him, on the left of his
// team. He stays on the team's tile when he can stand on neither side.
func stepBesideCart(w *World, a *Actor, c *Cart) {
	grid, err := buildWalkGrid(w)
	if err != nil {
		return
	}
	d := cartStep[c.heading()]
	left := GridPoint{X: d.Y, Y: -d.X}
	for _, side := range [2]GridPoint{left, {X: -left.X, Y: -left.Y}} {
		// Beside the rear of the block, where the pair is (half of cartBuild.rounding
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

// advanceCart leads a cart one tile on.
//
// MUST be called from inside a Command.Fn, for an actor with a cart walk.
func advanceCart(w *World, a *Actor, now time.Time) {
	mi := a.MoveIntent
	id := mi.Destination.CartID
	c, st := w.Environment.Carts[id], w.cartStates[id]
	if c == nil || c.Driver != a.ID || st == nil || st.trip == nil || st.trip.at >= len(mi.Path) || mi.Path[st.trip.at] != c.At {
		// The cart is not with him, or not where this walk has it.
		stopCart(w, a, MoveStoppedInvalidated, now)
		return
	}
	trip := st.trip
	st.beat = (st.beat + 1) % cartBuilds[c.Kind].stepDivisor
	if st.beat != 0 {
		return
	}
	if trip.at == len(mi.Path)-1 {
		if c.At != *mi.Destination.Position {
			goOnFromAside(w, a, c, trip, now)
			return
		}
		arriveWithCart(w, a, now)
		return
	}
	ahead := mi.Path[trip.at:min(trip.at+cartLooksAhead+1, len(mi.Path))]
	thing, folk, newFolk, err := lookAheadOfCart(w, a.ID, c, trip, ahead)
	if err != nil {
		stopCart(w, a, MoveStoppedInvalidated, now)
		return
	}
	left := len(mi.Path) - trip.at
	if thing {
		// Something was put there, or fell there, since the way was found.
		// Round the people too if it can be; else a way that they stand in now: he
		// minds them when he comes to them.
		if trip.heldByThis == 0 && (turnCartAside(w, a, c, inTheWayOfCart(w, a.ID, c), math.MaxInt, now) ||
			turnCartAside(w, a, c, nil, math.MaxInt, now)) {
			return
		}
		if trip.heldByThis++; trip.heldByThis >= cartPatience {
			stopCart(w, a, MoveStoppedBlocked, now)
		}
		return
	}
	trip.heldByThis = 0
	if other := cartAhead(w, c, ahead); other != nil {
		mindOtherCart(w, a, c, other, trip, left, now)
		return
	}
	trip.heldByCart = 0
	switch {
	case newFolk && turnCartAside(w, a, c, inTheWayOfCart(w, a.ID, c), left+cartRoundPeople, now):
		return
	case folk && trip.heldByFolk < cartPatience:
		trip.heldByFolk++
		return
	case !folk:
		trip.heldByFolk = 0
	}

	next := mi.Path[trip.at+1]
	heading := cartHeadingOf(c.At, next)
	if heading == cartAnyway {
		stopCart(w, a, MoveStoppedInvalidated, now) // not a tile on: no way the search gives
		return
	}
	from, fromStructure := a.Pos, a.InsideStructureID
	moved := *c
	moved.At, moved.Facing = next, cartFacings[heading]
	moved.comeFrom(c.At)
	trip.at++
	st.rig.step(c.At, next)
	a.Pos = next
	setCart(w, id, &moved, now)
	reconcileInsideAndNarrateDeparture(w, a, now)
	w.emit(&ActorMoved{
		ActorID: a.ID, FromPosition: from, ToPosition: next, FromStructureID: fromStructure, ToStructureID: a.InsideStructureID,
		MovementAttemptID: mi.AttemptID, At: now,
	})
	if a.MoveIntent == mi && st.trip == trip && next == *mi.Destination.Position && trip.at == len(mi.Path)-1 {
		arriveWithCart(w, a, now)
	}
}

// lookAheadOfCart drives the next tiles of the way in the head. thing: something
// the way was not found with is under the team or the cart there. folk: somebody
// stands there. newFolk: somebody stands there, or where the driver will walk, whom
// the way was not found with. Whom they are over already they do not see.
func lookAheadOfCart(w *World, driver ActorID, c *Cart, trip *cartOnTheRoad, ahead []GridPoint) (thing, folk, newFolk bool, err error) {
	ground, err := newCartGround(w, c.ID, nil)
	if err != nil {
		return false, false, false, err
	}
	people := cartFolkGround(ground.Area, standingFolk(w, driver))
	rig := rigOf(w, c).clone()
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
		thing = thing || !thingsNow[p] && (!trip.over[p] || ground.carts[p])
	}
	for p := range who {
		if !whoNow[p] {
			folk = true
			newFolk = newFolk || !trip.folk[p]
		}
	}
	return thing, folk, newFolk, nil
}

// turnCartAside looks for another way to the same place, round what is there now and
// round the tiles it is told, and takes it if it is clear and no longer
// than most. Those are known then, whether there is a way round them or not.
func turnCartAside(w *World, a *Actor, c *Cart, avoid []Position, most int, now time.Time) bool {
	w.stateOf(c.ID).trip.folk = tileSet(avoid)
	ground, err := newCartGround(w, c.ID, avoid)
	if err != nil {
		return false
	}
	dest := a.MoveIntent.Destination
	way, touched := ground.way(c.At, c.heading(), rigOf(w, c), map[GridPoint]int{*dest.Position: 0})
	if len(way) < 2 || len(way) > most || len(touched) > 0 {
		return false
	}
	startCartWalk(w, a, c.ID, way, nil, avoid, *dest.Position, postOf(dest), now)
	return true
}

func postOf(dest MoveDestination) VillageObjectID {
	if dest.ObjectID == nil {
		return ""
	}
	return *dest.ObjectID
}

func arriveWithCart(w *World, a *Actor, now time.Time) {
	dest, attempt := a.MoveIntent.Destination, a.MoveIntent.AttemptID
	id := dest.CartID
	left := *w.Environment.Carts[id]
	left.Driver, left.Post = "", postOf(dest)
	w.stateOf(id).trip = nil
	setCart(w, id, &left, now)
	if left.Post != "" {
		faceThePost(w, id, now)
	}
	c := w.Environment.Carts[id]
	stepBesideCart(w, a, c)
	finishArrival(w, a, dest, attempt, now)
	if a.MoveIntent == nil {
		visitorDroveCart(w, a, c, now)
	}
}

// stopCart ends a trip that cannot go on. The cart stands where it is.
func stopCart(w *World, a *Actor, why MoveStoppedReason, now time.Time) {
	mi := a.MoveIntent
	emitMoveStopped(w, a, mi.Destination, why, mi.AttemptID, now)
	clearStoppedMoveIntent(a, mi.AttemptID)
	releaseLostCarts(w, now)
}
