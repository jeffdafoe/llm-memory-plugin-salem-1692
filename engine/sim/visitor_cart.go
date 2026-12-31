package sim

import (
	"log"
	"math/rand"
	"time"
)

// visitor_cart.go — LLM-1582. A traveler who comes with a horse and a cart.
//
//	spawn        ──▶ at the map's edge, on a road, the cart behind him (bringVisitorCart)
//	on the road  ──▶ he leads it to the hitching post nearest his first stop
//	tied up      ──▶ on foot from there, like any traveler (visitorHasTiedUp)
//	his stay     ──▶ the cart stands at the post, and shows what he has (tendVisitorCart)
//	daybreak     ──▶ he walks back to it and leads it out by a road (leaveWithCart)
//	at the edge  ──▶ both are gone
//
// Nothing of this can hold him up: where there is no post, no way for a cart, or the
// cart is stuck, he comes, stays and leaves on foot. The cart is his (Cart.Owner), and
// goes when he goes, however that is. A cart that is stuck on its way in stands there
// till he goes home; one that is stuck on its way out is given up (goHomeWithCart).

const (
	// visitorPostReach is how far a hitching post may be from where he is bound.
	visitorPostReach = 14
	// visitorCartTries is at how many of the roads' ends he looks for a way in. A search
	// costs the most when there is none.
	visitorCartTries = 8
	// visitorCartGivesUp is how long after daybreak a traveler tries to get his cart away.
	visitorCartGivesUp = 2 * time.Minute
	// visitorCartApples is how many apples are seen as one basket.
	visitorCartApples = 10
)

func visitorCartID(id ActorID) CartID { return CartID("cart-" + string(id)) }

// visitorCart returns the cart that a traveler came with, nil for one who came on foot.
func visitorCart(w *World, id ActorID) *Cart { return w.Environment.Carts[visitorCartID(id)] }

// visitorCartLoad is what of his goods is seen lying on the cart.
func visitorCartLoad(a *Actor) CartLoad {
	load, room := CartLoad{}, cartBuilds[CartKindHorse].room
	for _, one := range []struct {
		good string
		many int
	}{
		{"keg", a.Goods.Count(CiderKeg)},
		{"basket", (a.Goods.Count(ciderApples) + visitorCartApples - 1) / visitorCartApples},
	} {
		if many := min(one.many, room); many > 0 {
			load[one.good] = many
			room -= many
		}
	}
	return load
}

// hitchingPostNear returns the hitching post nearest to a building's visitors.
func hitchingPostNear(w *World, sid StructureID) (VillageObjectID, bool) {
	obj := w.VillageObjects[VillageObjectID(sid)]
	if obj == nil {
		return "", false
	}
	at, ok := effectiveObjectLoiterTile(w, obj.ID)
	if !ok {
		at = obj.Pos.Tile()
	}
	best, far := VillageObjectID(""), visitorPostReach+1
	for id, post := range w.VillageObjects {
		if post == nil || !isHitchingPost(w, post) {
			continue
		}
		if d := post.Pos.Tile().Chebyshev(at); d < far || d == far && id < best {
			best, far = id, d
		}
	}
	return best, best != ""
}

// roadEnds lists the blocks at the map's edge where a road leads out, each with the way
// a cart faces that comes in there.
func roadEnds(ground *cartGround) map[GridPoint]cartHeading {
	ends := map[GridPoint]cartHeading{}
	add := func(p GridPoint, in cartHeading) {
		if !ground.holdsBlock(p) {
			return // land that is one tile wide has no room for a cart
		}
		for _, t := range cartBlockTiles(p) {
			if !ground.road[ground.Index(t.X, t.Y)] {
				return
			}
		}
		if ground.fits(p) {
			ends[p] = in
		}
	}
	// The last block in the east and the south: it is two tiles wide and high.
	east, south := ground.X+ground.W-2, ground.Y+ground.H-2
	for x := ground.X; x <= east; x++ {
		add(GridPoint{X: x, Y: ground.Y}, 1)
		add(GridPoint{X: x, Y: south}, 3)
	}
	for y := ground.Y; y <= south; y++ {
		add(GridPoint{X: ground.X, Y: y}, 0)
		add(GridPoint{X: east, Y: y}, 2)
	}
	return ends
}

// visitorCartStart picks where a cart comes in that is bound for a post: a road's end
// with a clear way from there.
func visitorCartStart(w *World, post VillageObjectID, r *rand.Rand) (at GridPoint, facing string, ok bool) {
	ground, err := newCartGround(w, "", nil)
	if err != nil {
		return at, "", false
	}
	ends := roadEnds(ground)
	order := sortedTiles(ends)
	r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	goals := roomAtPost(ground, cartBuilds[CartKindHorse], w.VillageObjects[post].Pos.Tile())
	if len(goals) == 0 {
		return at, "", false
	}
	for _, p := range order[:min(len(order), visitorCartTries)] {
		rig := newCartRig(cartBuilds[CartKindHorse], p, ends[p])
		if way, touched := ground.way(p, ends[p], rig, goals); way != nil && len(touched) == 0 {
			return p, cartFacings[ends[p]], true
		}
	}
	return at, "", false
}

// bringVisitorCart puts his cart behind a traveler who stands at a road's end, and has
// him lead it to the post. False: he goes on foot, and there is no cart.
//
// MUST be called from inside a Command.Fn, after the clients know of him.
func bringVisitorCart(w *World, a *Actor, post VillageObjectID, facing string, now time.Time) bool {
	id := visitorCartID(a.ID)
	cart := Cart{ID: id, Kind: CartKindHorse, Owner: a.ID, At: a.Pos, Facing: facing, Load: visitorCartLoad(a)}
	if _, err := PlaceCart(cart, now).Fn(w); err != nil {
		log.Printf("sim/visitor_cart: %s comes on foot: %v", a.DisplayName, err)
		return false
	}
	trip, err := DriveCartToObject(a.ID, id, post, now).Fn(w)
	if err != nil {
		log.Printf("sim/visitor_cart: %s comes on foot: %v", a.DisplayName, err)
		setCart(w, id, nil, now)
		return false
	}
	log.Printf("sim/visitor_cart: %s comes with a horse and cart, %d tiles to the post %s", a.DisplayName, trip.(CartTrip).Tiles, post)
	return true
}

// visitorDroveCart is told when somebody has led a cart to the end of a trip. A
// traveler who has tied up goes to his first stop; one who is on his way home is gone.
//
// MUST be called from inside a Command.Fn, last thing: he may be gone after it.
func visitorDroveCart(w *World, a *Actor, c *Cart, now time.Time) {
	vs := a.VisitorState
	if vs == nil || c.Owner != a.ID {
		return
	}
	if vs.Phase == VisitorPhaseDeparting {
		if atMapEdge(w.Terrain.Where(), c.At) {
			log.Printf("sim/visitor_cart: %s has left with his cart", a.DisplayName)
			removeVisitor(w, a.ID, a, now, inputsRandOrDefault(nil))
		}
		return
	}
	if c.Post == "" {
		return
	}
	if dest, _, ok := pickArrivalDestination(w, vs.Trade); ok {
		issueVisitorWalk(w, a.ID, dest, now)
	}
}

// atMapEdge reports whether a cart's block touches the edge of the land.
func atMapEdge(land Area, p GridPoint) bool {
	return p.X == land.X || p.Y == land.Y || p.X == land.X+land.W-2 || p.Y == land.Y+land.H-2
}

// tendVisitorCarts looks after the travelers' carts at every visitor tick.
func tendVisitorCarts(w *World, now time.Time) {
	for _, c := range cartsInOrder(w) {
		if !IsVisitorActorID(c.Owner) || c.ID != visitorCartID(c.Owner) {
			continue
		}
		a := w.Actors[c.Owner]
		switch {
		case a == nil:
			if c.Driver == "" {
				setCart(w, c.ID, nil, now) // whoever took him out of the village left it
			}
		case c.Driver != "" || a.VisitorState == nil:
		case a.VisitorState.Phase == VisitorPhaseDeparting:
			goHomeWithCart(w, a, c, now)
		default:
			tendVisitorCart(w, a, c, now)
		}
	}
}

// tendVisitorCart shows on a standing cart what its traveler has now, and has him lead
// it on when the trip to the post ended on the way (a restart: his walks are not saved).
func tendVisitorCart(w *World, a *Actor, c *Cart, now time.Time) {
	if load := visitorCartLoad(a); !sameLoad(load, c.Load) {
		if _, err := LoadCart(c.ID, load, now).Fn(w); err != nil {
			log.Printf("sim/visitor_cart: %s: load %v: %v", c.ID, load, err)
		}
	}
	if c.Post != "" || a.MoveIntent != nil || a.Pos.Chebyshev(c.At) > cartReachTiles {
		return
	}
	dest, _, ok := pickArrivalDestination(w, a.VisitorState.Trade)
	if !ok {
		return
	}
	if post, ok := hitchingPostNear(w, dest); ok {
		if _, err := DriveCartToObject(a.ID, c.ID, post, now).Fn(w); err != nil {
			// It stands there till he goes home. He goes on on foot.
			log.Printf("sim/visitor_cart: %s leaves his cart where it is: %v", a.DisplayName, err)
			issueVisitorWalk(w, a.ID, dest, now)
		}
	}
}

func sameLoad(a, b CartLoad) bool {
	if len(a) != len(b) {
		return false
	}
	for good, level := range a {
		if b[good] != level {
			return false
		}
	}
	return true
}

// leaveWithCart is one try of a departing traveler to get away with his cart: he walks
// to it, or takes it and leads it out by the nearest road's end. It is called again at
// every tick until he is off. False when he can do neither now.
func leaveWithCart(w *World, a *Actor, c *Cart, now time.Time) bool {
	if a.MoveIntent != nil {
		return true
	}
	if a.InsideStructureID != "" || a.Pos.Chebyshev(c.At) > cartReachTiles {
		if _, err := MoveActor(a.ID, NewPositionDestination(besideCart(w, c)), true, now).Fn(w); err != nil {
			log.Printf("sim/visitor_cart: %s cannot get to his cart: %v", a.DisplayName, err)
			return false
		}
		return true
	}
	_, err := driveCart(w, a.ID, c.ID, "", now, func(ground *cartGround, _ *WalkGrid) map[GridPoint]int {
		goals := map[GridPoint]int{}
		for p := range roadEnds(ground) {
			goals[p] = 0
		}
		return goals
	})
	if err != nil {
		log.Printf("sim/visitor_cart: %s cannot get his cart away: %v", a.DisplayName, err)
		return false
	}
	return true
}

// goHomeWithCart is leaveWithCart for one who is on his way home already. If he still
// cannot get the cart away visitorCartGivesUp after his time was over, he goes on foot,
// and nobody sees the cart again.
func goHomeWithCart(w *World, a *Actor, c *Cart, now time.Time) {
	if leaveWithCart(w, a, c, now) || now.Before(a.VisitorState.ExpiresAt.Add(visitorCartGivesUp)) {
		return
	}
	removeVisitorCart(w, a.ID, now)
	beginVisitorDespawn(w, a.ID, a, now, inputsRandOrDefault(nil))
}

// besideCart is where somebody stands who is about to take a cart: the driver's place
// at its team.
func besideCart(w *World, c *Cart) Position {
	probe := &Actor{Pos: c.At}
	stepBesideCart(w, probe, c)
	return probe.Pos
}

// removeVisitorCart takes a traveler's cart out of the village with him.
func removeVisitorCart(w *World, id ActorID, now time.Time) {
	if visitorCart(w, id) != nil {
		setCart(w, visitorCartID(id), nil, now)
	}
}
