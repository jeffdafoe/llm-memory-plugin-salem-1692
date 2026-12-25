package sim

import (
	"slices"
	"time"
)

// cart_traffic.go — LLM-1582. Carts mind each other, and people mind carts.
//
// A cart that stands is part of the ground (newCartGround). One that is on the road is
// seen a few tiles ahead, with the tiles it goes over next (mindOtherCart):
//
//	there is room      ──▶ round it
//	there is none      ──▶ he waits: mostly the other one is past in a moment
//	it comes towards him, and has no room either
//	                   ──▶ one of the two gives way: he drives off the other's way,
//	                       turns the cart by hand there if it still stands in it, waits
//	                       (goOnFromAside), and goes on
//
// So two carts never go through each other and never wait for each other for good.
// People go round a cart as they go round people (walk_round.go).

const (
	// cartGivesWayAfter is how many steps the one who has the right of way waits before
	// he gives way himself, because the other one cannot.
	cartGivesWayAfter = 8
	// cartHoldsLong is how many steps a cart waits for another one at a time, and
	// cartHoldsInAll on a whole trip. Then the trip ends there, and the other finds a way
	// round a cart that stands.
	cartHoldsLong  = 90
	cartHoldsInAll = 240
	// cartGivesWayMost is how often he gives way on a trip.
	cartGivesWayMost = 4
	// cartTurnsForCarts is how often he takes another way round carts on one trip. After
	// that he waits: two who both go round each other could do it for ever.
	cartTurnsForCarts = 6
	// cartAsideReach is how far off he looks for a place to let the other one by, and
	// cartWayMinded how much of the other's way he keeps clear of there.
	cartAsideReach = 20
	cartWayMinded  = 40
	// cartAsideTries is how many such places he tries at each distance (cartAsideRoom).
	cartAsideTries = 4
)

// cartAsideRoom is how many tiles off the other's way the team stands there, tried in
// this order: the farther, the surer that the cart behind it is off that way as well.
var cartAsideRoom = [4]int{5, 3, 2, 1}

// cartTraffic counts what other carts have cost a trip so far, over all the ways it took.
type cartTraffic struct {
	turned, gaveWay, held int
}

// everyTile is a ground on which nothing is free, to ask which tiles something is over.
var everyTile = func() *cartGround {
	g := &cartGround{blocked: make([]bool, MapW*MapH)}
	for i := range g.blocked {
		g.blocked[i] = true
	}
	return g
}()

// cartStandsOn is the tiles under a cart and its team now.
func cartStandsOn(w *World, c *Cart) map[GridPoint]bool {
	on := tileSet(tilesOfBlock(c.At))
	rigOf(w, c).touches(everyTile, on)
	return on
}

func tilesOfBlock(p GridPoint) []GridPoint {
	tiles := cartBlockTiles(p)
	return tiles[:]
}

// cartGoesOver is the tiles that a cart is over when it is led along way, which begins
// where it stands. The ones it is on now are among them.
func cartGoesOver(w *World, c *Cart, way []GridPoint) map[GridPoint]bool {
	over := cartStandsOn(w, c)
	rig := rigOf(w, c).clone()
	for i := 1; i < len(way); i++ {
		rig.step(way[i-1], way[i], cartTouching{everyTile, over})
		for _, t := range cartBlockTiles(way[i]) {
			over[t] = true
		}
	}
	return over
}

// cartWayAhead is the next blocks of a cart's way, up to so many, the one it is on
// first. nil while it stands.
func cartWayAhead(w *World, c *Cart, most int) []GridPoint {
	a, st := w.Actors[c.Driver], w.cartStates[c.ID]
	if a == nil || a.MoveIntent == nil || st == nil || st.trip == nil || st.trip.at >= len(a.MoveIntent.Path) {
		return nil
	}
	way := a.MoveIntent.Path[st.trip.at:]
	return way[:min(len(way), most+1)]
}

// movingCarts is the tiles that carts on the road near a place take, now and next, one
// cart left out.
func movingCarts(w *World, but CartID, near Position) []Position {
	var out []Position
	for _, c := range cartsInOrder(w) {
		if c.ID != but && c.Driver != "" && c.At.Chebyshev(near) <= 3*cartLooksAhead {
			for tile := range cartGoesOver(w, c, cartWayAhead(w, c, cartLooksAhead)) {
				out = append(out, tile)
			}
		}
	}
	return out
}

func meet(a, b map[GridPoint]bool) bool {
	for tile := range a {
		if b[tile] {
			return true
		}
	}
	return false
}

// cartGoesOnTo is the tiles that a cart comes over next along way, those it is on now
// left out. Where it would run into something in stop it is taken to end.
func cartGoesOnTo(w *World, c *Cart, way []GridPoint, stop map[GridPoint]bool) map[GridPoint]bool {
	now, next := cartStandsOn(w, c), map[GridPoint]bool{}
	rig := rigOf(w, c).clone()
	for i := 1; i < len(way); i++ {
		step := tileSet(tilesOfBlock(way[i]))
		rig.step(way[i-1], way[i], cartTouching{everyTile, step})
		for tile := range step {
			if !now[tile] {
				next[tile] = true
			}
		}
		if meet(step, stop) {
			break
		}
	}
	return next
}

// cartAhead returns another cart on the road that this one has to mind over the next
// tiles of its way, nil for none: one that is there already, or one that comes to the
// same place and has the right of way. That is the one who is there already for the
// other, and else the one with the earlier id.
func cartAhead(w *World, c *Cart, ahead []GridPoint) *Cart {
	for _, other := range cartsInOrder(w) {
		if other.ID == c.ID || other.Driver == "" || other.At.Chebyshev(c.At) > 3*cartLooksAhead {
			continue
		}
		mine, theirs := cartStandsOn(w, c), cartStandsOn(w, other)
		next := cartGoesOnTo(w, c, ahead, theirs)
		if meet(next, theirs) {
			return other
		}
		theirNext := cartGoesOnTo(w, other, cartWayAhead(w, other, cartLooksAhead), mine)
		if meet(next, theirNext) && !meet(theirNext, mine) && c.ID > other.ID {
			return other
		}
	}
	return nil
}

// mindOtherCart is a step of a cart that would run into another one: round it, or it
// stands. left is how long its own way still is.
func mindOtherCart(w *World, a *Actor, c, other *Cart, trip *cartOnTheRoad, left int, now time.Time) {
	held := trip.heldByCart
	trip.heldByCart++
	trip.traffic.held++
	if held >= cartHoldsLong || trip.traffic.held >= cartHoldsInAll {
		stopCart(w, a, MoveStoppedBlocked, now)
		return
	}
	// Every third step: a search costs, and the other one has to move for a new answer.
	if held%3 == 0 && trip.traffic.turned < cartTurnsForCarts {
		trip.traffic.turned++
		if turnCartAside(w, a, c, inTheWayOfCart(w, a.ID, c), left+cartRoundPeople, now) {
			return
		}
		trip.traffic.turned--
	}
	towardsMe := meet(cartGoesOver(w, other, cartWayAhead(w, other, 2*cartLooksAhead)), cartStandsOn(w, c))
	if towardsMe && held%3 == 0 && trip.traffic.gaveWay < cartGivesWayMost && (c.ID > other.ID || held >= cartGivesWayAfter) {
		trip.traffic.gaveWay++
		if !giveWay(w, a, c, other, now) {
			trip.traffic.gaveWay--
		}
	}
}

// giveWay leads a cart to the nearest place where the other one can pass it.
func giveWay(w *World, a *Actor, c, other *Cart, now time.Time) bool {
	avoid := folkNearCart(w, a.ID, c.At)
	for tile := range cartStandsOn(w, other) {
		avoid = append(avoid, tile)
	}
	ground, err := newCartGround(w, c.ID, avoid)
	if err != nil {
		return false
	}
	clear := cartGoesOver(w, other, cartWayAhead(w, other, cartWayMinded))
	for _, room := range cartAsideRoom {
		places := map[GridPoint]int{}
		for y := c.At.Y - cartAsideReach; y <= c.At.Y+cartAsideReach; y++ {
			for x := c.At.X - cartAsideReach; x <= c.At.X+cartAsideReach; x++ {
				if p := (GridPoint{X: x, Y: y}); inCartMap(p) && ground.fits(p) && !tileNear(clear, p, room) {
					places[p] = 0
				}
			}
		}
		for range cartAsideTries {
			way, touched, facing := wayOrTurned(w, c, ground, places)
			if way == nil {
				break
			}
			end := way[len(way)-1]
			if len(touched) == 0 && !meet(cartEndsOn(w, c, facing, way), clear) {
				dest := a.MoveIntent.Destination
				turnCartByHand(w, c.ID, facing, now)
				startCartWalk(w, a, c.ID, way, nil, avoid, *dest.Position, postOf(dest), now)
				return true
			}
			// The team is off the way there, but not the cart behind it.
			for p := range places {
				if p.Chebyshev(end) <= 1 {
					delete(places, p)
				}
			}
		}
	}
	// None where the cart comes to stand clear by itself. Then a place where it is clear
	// when they turn it by hand.
	places := map[GridPoint]int{}
	turnTo := map[GridPoint]string{}
	for h, facing := range cartFacings {
		under := straightCart(cartBuilds[c.Kind], cartHeading(h))
		for y := c.At.Y - cartAsideReach; y <= c.At.Y+cartAsideReach; y++ {
			for x := c.At.X - cartAsideReach; x <= c.At.X+cartAsideReach; x++ {
				p := GridPoint{X: x, Y: y}
				if turnTo[p] == "" && inCartMap(p) && ground.fits(p) && !slices.ContainsFunc(under, func(off GridPoint) bool {
					tile := GridPoint{X: p.X + off.X, Y: p.Y + off.Y}
					return clear[tile] || ground.isBlocked(tile.X, tile.Y)
				}) {
					places[p], turnTo[p] = 0, facing
				}
			}
		}
	}
	for range cartAsideTries {
		way, touched, facing := wayOrTurned(w, c, ground, places)
		if way == nil {
			return false
		}
		end := way[len(way)-1]
		if len(touched) == 0 {
			dest := a.MoveIntent.Destination
			turnCartByHand(w, c.ID, facing, now)
			startCartWalk(w, a, c.ID, way, nil, avoid, *dest.Position, postOf(dest), now)
			w.stateOf(c.ID).trip.aside = turnTo[end]
			return true
		}
		delete(places, end)
	}
	return false
}

// straightCart is the tiles under a cart that stands straight behind its team, as steps
// from its block.
func straightCart(build *cartBuild, heading cartHeading) []GridPoint {
	at := GridPoint{X: MapW / 2, Y: MapH / 2}
	on := tileSet(tilesOfBlock(at))
	newCartRig(build, at, heading).touches(everyTile, on)
	out := make([]GridPoint, 0, len(on))
	for tile := range on {
		out = append(out, GridPoint{X: tile.X - at.X, Y: tile.Y - at.Y})
	}
	return out
}

// tileNear reports whether one of the tiles is less than room tiles from the block at p.
func tileNear(tiles map[GridPoint]bool, p GridPoint, room int) bool {
	for y := p.Y - room + 1; y <= p.Y+room; y++ {
		for x := p.X - room + 1; x <= p.X+room; x++ {
			if tiles[GridPoint{X: x, Y: y}] {
				return true
			}
		}
	}
	return false
}

// cartEndsOn is the tiles under a cart when it has been turned to facing and led along way.
func cartEndsOn(w *World, c *Cart, facing string, way []GridPoint) map[GridPoint]bool {
	rig := rigOf(w, c).clone()
	if facing != c.Facing {
		turned := *c
		turned.Facing = facing
		rig = newCartRig(cartBuilds[c.Kind], c.At, turned.heading())
	}
	for i := 1; i < len(way); i++ {
		rig.step(way[i-1], way[i])
	}
	on := tileSet(tilesOfBlock(way[len(way)-1]))
	rig.touches(everyTile, on)
	return on
}

// goOnFromAside is a step of a cart that made way: it stands until there is a way on
// that is clear of the carts on the road.
func goOnFromAside(w *World, a *Actor, c *Cart, trip *cartOnTheRoad, now time.Time) {
	if trip.aside != "" {
		turnCartByHand(w, c.ID, trip.aside, now)
		trip.aside = ""
		return
	}
	held := trip.heldByCart
	trip.heldByCart++
	trip.traffic.held++
	if held >= cartHoldsLong || trip.traffic.held >= cartHoldsInAll {
		stopCart(w, a, MoveStoppedBlocked, now)
		return
	}
	if held%3 != 0 {
		return
	}
	avoid, alone := folkNearCart(w, a.ID, c.At), true
	for _, other := range cartsInOrder(w) {
		if other.ID != c.ID && other.Driver != "" && other.At.Chebyshev(c.At) <= cartWayMinded {
			alone = false
			for tile := range cartGoesOver(w, other, cartWayAhead(w, other, cartWayMinded)) {
				avoid = append(avoid, tile)
			}
		}
	}
	ground, err := newCartGround(w, c.ID, avoid)
	if err != nil {
		return
	}
	dest := a.MoveIntent.Destination
	way, touched, facing := wayOrTurned(w, c, ground, map[GridPoint]int{*dest.Position: 0})
	// With no other cart about, the best way will do, as when he set out.
	if len(way) < 2 || len(touched) > 0 && !alone {
		return
	}
	turnCartByHand(w, c.ID, facing, now)
	startCartWalk(w, a, c.ID, way, touched, avoid, *dest.Position, postOf(dest), now)
}
