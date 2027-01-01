package sim

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
)

// cart_round.go — LLM-1578. The round of the yard's ox cart: once a day a man of the yard
// brings the loads that are paid for (cart_load.go) to the buyers' doors.
//
// A cart with a Home is a yard's cart. tendCartRounds looks after each of them every
// CartRoundTickInterval:
//
//	at home, 4 in the afternoon, a load to bring, no storm, light, the man free
//	   ──▶ he walks to the cart ──▶ loads up (SetOut) ──▶ next door ──▶ the load goes into
//	       the buyer's stock, he stands there a minute ──▶ next door … ──▶ home
//
//	a storm at 4      ──▶ he goes when it is over, if it is still light; else the next day
//	a storm on the way──▶ he finishes the round
//	a trip cut short  ──▶ he tries again, then goes on to the next door
//	out, or not at home, and nobody on a round with it (a restart, or he gave up)
//	                  ──▶ somebody brings the rest, and the cart home
//
// The engine sends him, like the town crier: the buyers have paid, and it must not hang on
// a model's memory. While he is on the round nothing else takes him away (onCartRound);
// when he stands at a door he has his turns and can talk.
//
// What must outlive a restart is little and lies in the cart itself: where it stands, its
// Home, SetOut and Out. The loads that are on it are the open orders that lay ready at
// SetOut, so there is no list of them that could disagree. Where he is on the round is worked out
// anew from that, in memory.

const (
	// CartRoundTickInterval is how often the rounds are looked after.
	CartRoundTickInterval = 2 * time.Second
	// CartRoundMinute is when the round sets out: 4 in the afternoon. The Tavern is open
	// then, and it is light.
	CartRoundMinute = 16 * 60
	// cartRoundLoads is how long he takes to load up, cartRoundStands how long he stands
	// at a door.
	cartRoundLoads  = 15 * time.Second
	cartRoundStands = time.Minute
	// After a trip that was cut short he waits cartRoundWaits and tries again, up to
	// cartRoundTries times for one door. Then he goes on without it. When he cannot get
	// the cart home he leaves it and comes back for it after cartRoundRests.
	cartRoundWaits = 20 * time.Second
	cartRoundTries = 4
	cartRoundRests = 10 * time.Minute
	// cartRoundLasts is how long a load on a cart that is out does not lapse. A round takes
	// a quarter of an hour; past this nobody is coming with it, and the buyer gets the
	// coins back.
	cartRoundLasts = 6 * time.Hour
	// cartDoorNear is how far from a buyer's door the cart may stand and still serve it
	// when he did not come for that one. He stops two tiles off where he can.
	cartDoorNear = 3
)

// CartStand is where a cart belongs: its block and the way the team faces there.
type CartStand struct {
	At     Position
	Facing string
}

func (c *Cart) atHome() bool { return c.Home != nil && c.At == c.Home.At }

// cartRound is a round under way. In memory only (see above).
type cartRound struct {
	driver  ActorID
	loaded  bool              // he has loaded up, or took over a cart that was out
	looked  bool              // he has looked whether a load belongs where he took it over
	driving bool              // he was leading it when we last looked
	bound   VillageObjectID   // the place he makes for, empty for home
	until   time.Time         // he stands till then
	tries   int               // trips to where he is bound that were cut short
	left    []VillageObjectID // places that he could not get to on this round
	brought string            // what he has just set down, for his page: "12 bundles of firewood at the Inn"
}

// onCartRound reports whether somebody is out with a yard's cart, on the road, at a door
// or on the way to the cart.
//
// MUST be called from inside a Command.Fn.
func onCartRound(w *World, id ActorID) bool {
	for _, r := range w.cartRounds {
		if r.driver == id {
			return true
		}
	}
	return false
}

// yardOf is the place a cart belongs to: where its owner works.
func yardOf(w *World, c *Cart) StructureID {
	if owner := w.Actors[c.Owner]; owner != nil {
		return owner.WorkStructureID
	}
	return ""
}

// cartRoundDriver picks who goes: a hand of the yard, and its owner only when there is
// none.
func cartRoundDriver(w *World, c *Cart, now time.Time) *Actor {
	yard := yardOf(w, c)
	if yard == "" {
		return nil
	}
	if c.Kind == CartKindPack {
		return packhorseLeader(w, c, now)
	}
	var best *Actor
	for _, a := range w.Actors {
		if a.WorkStructureID == yard && a.ID != c.Owner && isAgentNPC(a) && (best == nil || a.ID < best.ID) {
			best = a
		}
	}
	if best == nil {
		best = w.Actors[c.Owner]
	}
	return best
}

// ofTheHouse reports whether somebody lives in the owner's house.
func ofTheHouse(owner, a *Actor) bool {
	return owner.HomeStructureID != "" && owner.HomeStructureID == a.HomeStructureID
}

// packhorseLeader picks who leads the packhorse: somebody of the owner's house without a
// workplace of their own who is free now, so that the owner stays at his work, else a hand of
// the mill, else the owner.
func packhorseLeader(w *World, c *Cart, now time.Time) *Actor {
	owner := w.Actors[c.Owner]
	best, rank := owner, 2
	for _, a := range w.Actors {
		if a.ID == c.Owner || !freeForRound(w, a, now) {
			continue
		}
		of := 2
		switch {
		case a.WorkStructureID == "" && ofTheHouse(owner, a):
			of = 0
		case a.WorkStructureID == owner.WorkStructureID:
			of = 1
		}
		if of < rank || of == rank && of < 2 && a.ID < best.ID {
			best, rank = a, of
		}
	}
	return best
}

// packhorseTakes is how many of these orders, oldest first, hang on the horse at once. Never
// none: no order is for more than it carries (Loads.Judge).
func packhorseTakes(loads []*Order) int {
	kegs := 0
	for i, o := range loads {
		if kegs += o.Qty; kegs > packhorseKegs {
			return max(i, 1)
		}
	}
	return len(loads)
}

// freeForRound reports whether a man can be sent now. One who is asleep, at a job or in
// the middle of something is sent when he is done, and one who talks with a player when
// they have finished.
func freeForRound(w *World, a *Actor, now time.Time) bool {
	if a == nil || !isAgentNPC(a) || actorAsleepAt(a, now) || actorIsResting(a, now) || a.SourceActivity != nil || a.State == StateLaboring ||
		RouteInFlight(w, a.ID) || atCourt(w, a) {
		return false
	}
	if h := w.Huddles[a.CurrentHuddleID]; h != nil {
		for id := range h.Members {
			if other := w.Actors[id]; other != nil && other.Kind == KindPC {
				return false
			}
		}
	}
	return true
}

// cartLoads lists the open loads that a yard's cart is to bring, oldest first. onRound:
// only those that lie on it now, which are the ones that lay ready when it set out.
func cartLoads(w *World, c *Cart, onRound bool) []*Order {
	yard, loads := yardOf(w, c), loadsOfWorld(w)
	var out []*Order
	if onRound && !c.Out {
		return nil
	}
	for _, o := range w.Orders {
		if o == nil || o.State != OrderStateReady || o.CartFee == 0 || o.GoodsReadyAt == nil || CarrierOf(o.Item).Kind != c.Kind {
			continue
		}
		seller, buyer := w.Actors[o.SellerID], w.Actors[o.BuyerID]
		if seller == nil || seller.ID != c.Owner && (yard == "" || seller.WorkStructureID != yard) {
			continue
		}
		if place, _ := loads.BoundFor(o); buyer == nil || w.VillageObjects[VillageObjectID(place)] == nil {
			continue
		}
		if onRound && (o.GoodsReadyAt.After(c.SetOut) || c.Kind == CartKindPack && !slices.Contains(c.Aboard, o.ID)) {
			continue
		}
		out = append(out, o)
	}
	slices.SortFunc(out, func(a, b *Order) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// cartLoadIsOut reports whether a load lies on a cart that is out on its round. It asks
// the cart and not whoever drives it, who may still be on the way to it after a restart.
func cartLoadIsOut(w *World, id OrderID, now time.Time) bool {
	for _, c := range yardCarts(w) {
		if now.Before(c.SetOut.Add(cartRoundLasts)) && slices.ContainsFunc(cartLoads(w, c, true), func(o *Order) bool { return o.ID == id }) {
			return true
		}
	}
	return false
}

// yardCarts lists the carts that go on rounds, one of a kind for each yard: with two, both would set
// out with the same loads. One that is out stays the yard's until it is home, whatever is
// put beside it meanwhile.
func yardCarts(w *World) []*Cart {
	var out []*Cart
	for _, c := range cartsInOrder(w) {
		yard := yardOf(w, c)
		if c.Home == nil || c.Kind != CartKindOx && c.Kind != CartKindPack || yard == "" {
			continue
		}
		i := slices.IndexFunc(out, func(other *Cart) bool { return yardOf(w, other) == yard && other.Kind == c.Kind })
		switch {
		case i < 0:
			out = append(out, c)
		case c.Out && !out[i].Out:
			out[i] = c
		}
	}
	return out
}

// cartHasWork reports whether a cart that stands in the yard has something to bring: a
// load that is ready, wood of the town's from an earlier round, or enough that the town would
// buy now.
func cartHasWork(w *World, c *Cart, now time.Time) bool {
	return len(cartLoads(w, c, false)) > 0 || len(townStops(w, c)) > 0 || townWoodWanted(w, c, now).qty >= townWoodLeast
}

// cartStops lists the places that the cart still has something for on this round, each
// once: the business or the house of the buyers of its loads, and where the town's wood goes. The
// loads themselves stay bound to their orders.
func cartStops(w *World, c *Cart, onRound bool) []VillageObjectID {
	var out []VillageObjectID
	loads := loadsOfWorld(w)
	for _, o := range cartLoads(w, c, onRound) {
		if place, _ := loads.BoundFor(o); !slices.Contains(out, VillageObjectID(place)) {
			out = append(out, VillageObjectID(place))
		}
	}
	for _, place := range townStops(w, c) {
		if !slices.Contains(out, place) {
			out = append(out, place)
		}
	}
	return out
}

// loadShown is what is seen on the cart with these loads and this much of the town's wood.
func loadShown(loads []*Order, townWood int) CartLoad {
	wood, boards, kegs := townWood, 0, 0
	for _, o := range loads {
		if o.Item == CiderKeg {
			kegs += o.Qty
		} else if o.Item == BoardItemKind {
			boards += o.Qty
		} else {
			wood += o.Qty
		}
	}
	shown := CartLoad{}
	switch {
	case wood > 16:
		shown["wood"] = 3
	case wood > 8:
		shown["wood"] = 2
	case wood > 0:
		shown["wood"] = 1
	}
	switch {
	case boards > 4:
		shown["boards"] = 2
	case boards > 0:
		shown["boards"] = 1
	}
	if kegs > 0 {
		shown["keg"] = min(kegs, packhorseKegs)
	}
	return shown
}

// SendCartRound has a yard's cart go out as soon as it can, whatever the hour and whether
// it was out today or not: for an operator who wants to see it. It still needs a load.
func SendCartRound(id CartID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		c := w.Environment.Carts[id]
		switch {
		case c == nil:
			return nil, ErrNoCart
		case !slices.Contains(yardCarts(w), c):
			return nil, ErrCartNoYard
		case !c.atHome() || c.Out || w.cartRounds[id] != nil:
			return nil, ErrCartOut
		}
		markFinishedOrders(w, "", now)
		if !cartHasWork(w, c, now) {
			return nil, ErrCartNoLoads
		}
		w.cartRoundAsked = id
		return c, nil
	}}
}

// roundDue reports whether a cart that stands at home sets out now.
func roundDue(w *World, c *Cart, now time.Time) bool {
	if w.cartRoundAsked == c.ID {
		return true
	}
	loc := w.Settings.Location
	if loc == nil {
		loc = time.UTC
	}
	dusk := 19 * 60
	if _, minute, ok := worldDawnDuskMinutes(w); ok {
		dusk = minute
	}
	if c.Kind == CartKindPack {
		minute := localMinuteOfDay(w, now)
		return minute >= PackhorseMinute && minute < dusk-packhorseLastBefore && w.Phase != PhaseNight &&
			strings.TrimSpace(w.Environment.Weather) != WeatherStorm && !now.Before(c.SetOut.Add(packhorseRests))
	}
	today, last := now.In(loc), c.SetOut.In(loc)
	return localMinuteOfDay(w, now) >= CartRoundMinute && localMinuteOfDay(w, now) < dusk && w.Phase != PhaseNight &&
		strings.TrimSpace(w.Environment.Weather) != WeatherStorm &&
		(c.SetOut.IsZero() || today.YearDay() != last.YearDay() || today.Year() != last.Year())
}

// RunCartRoundTicker looks after the rounds until ctx is done.
func RunCartRoundTicker(ctx context.Context, w *World) {
	t := time.NewTicker(CartRoundTickInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.beatTicker("cart_round")
			if _, err := w.SendContext(ctx, TendCartRounds(time.Now().UTC())); err != nil && ctx.Err() == nil {
				log.Printf("sim/cart_round: tick failed: %v", err)
			}
		}
	}
}

// TendCartRounds is one look at every yard's cart.
func TendCartRounds(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		for _, c := range yardCarts(w) {
			tendCartRound(w, c.ID, now)
		}
		for id := range w.cartRounds {
			if w.Environment.Carts[id] == nil {
				delete(w.cartRounds, id) // an operator took the cart away
			}
		}
		return nil, nil
	}}
}

func tendCartRound(w *World, id CartID, now time.Time) {
	c, r := w.Environment.Carts[id], w.cartRounds[id]
	if r == nil {
		if r = beginCartRound(w, c, now); r == nil {
			// In the yard at night only the cart stands there.
			// A packhorse is led in for the night.
			if alone := c.atHome() && !c.Out && c.Driver == "" && w.Phase == PhaseNight; alone != c.Unhitched {
				changed := *c
				changed.Unhitched = alone
				setCart(w, id, &changed, now)
			}
			return
		}
	}
	a := w.Actors[r.driver]
	if a == nil || !mayTakeCart(w, a, c) {
		log.Printf("sim/cart_round: %s has lost %s, who was out with it", id, r.driver)
		delete(w.cartRounds, id)
		return
	}
	if c.Driver != "" { // on the road, or an operator has sent somebody else
		r.driving = c.Driver == a.ID
		return
	}
	if r.driving {
		r.driving = false
		r.brought = ""
		if bringLoads(w, c, a, r, now) {
			r.tries, r.bound, r.until = 0, "", now.Add(cartRoundStands)
			return
		}
		if c.atHome() && r.bound == "" {
			endCartRound(w, id, now)
			return
		}
		// Cut short: something is in the way, or he was taken off it.
		r.tries++
		r.until = now.Add(cartRoundWaits)
		return
	}
	if now.Before(r.until) || a.MoveIntent != nil {
		return
	}
	if a.InsideStructureID != "" || a.Pos.Chebyshev(c.At) > cartReachTiles {
		if err := moveOnRound(w, a, NewPositionDestination(besideCart(w, c)), now); err != nil {
			log.Printf("sim/cart_round: %s cannot get to %s: %v", a.ID, id, err)
			delete(w.cartRounds, id) // he is free again; it is tried anew later
			w.restCartRound(id, now)
		}
		return
	}
	if r.loaded && !r.looked {
		// He took it over, perhaps right at a door.
		r.looked = true
		if bringLoads(w, c, a, r, now) {
			r.until = now.Add(cartRoundStands)
			return
		}
	}
	if !r.loaded {
		loads := cartLoads(w, c, false)
		laden := *c
		buyTownWood(w, &laden, a, now)
		if len(loads) == 0 && len(townStops(w, &laden)) == 0 {
			endCartRound(w, id, now)
			return
		}
		laden.Aboard = nil
		if c.Kind == CartKindPack {
			loads = loads[:packhorseTakes(loads)]
			for _, o := range loads {
				laden.Aboard = append(laden.Aboard, o.ID)
			}
		}
		r.loaded, r.looked, r.until = true, true, now.Add(cartRoundLoads)
		laden.SetOut, laden.Out, laden.Load = now, true, loadShown(loads, laden.TownsWood())
		setCart(w, id, &laden, now)
		if w.cartRoundAsked == id {
			w.cartRoundAsked = ""
		}
		log.Printf("sim/cart_round: %s sets out with %s, %d load(s) and %d bundles of the town's", a.ID, id, len(loads), laden.TownsWood())
		return
	}
	driveOnRound(w, c, a, r, now)
}

// beginCartRound returns a round that is to begin now, or that has to be taken up where
// the cart stands, nil when there is nothing to do or nobody free.
func beginCartRound(w *World, c *Cart, now time.Time) *cartRound {
	idle := c.atHome() && !c.Out
	// Led by somebody: after a restart he first ends the trip he was on
	// (ResumeCheckpointedWalks).
	if c.Driver != "" || now.Before(w.cartRoundRests[c.ID]) || idle && !roundDue(w, c, now) {
		return nil
	}
	a := cartRoundDriver(w, c, now)
	if !freeForRound(w, a, now) {
		return nil
	}
	if idle {
		markFinishedOrders(w, "", now)
		if !cartHasWork(w, c, now) {
			return nil
		}
	}
	r := &cartRound{driver: a.ID, loaded: !idle}
	if w.cartRounds == nil {
		w.cartRounds = map[CartID]*cartRound{}
	}
	w.cartRounds[c.ID] = r
	log.Printf("sim/cart_round: %s goes for %s, which stands at (%d,%d), in the yard: %v", a.ID, c.ID, c.At.X, c.At.Y, idle)
	return r
}

// endCartRound turns the cart as it belongs, empties it and lets the man go. Wood of the
// town's that he could not bring stays on it for the next round.
func endCartRound(w *World, id CartID, now time.Time) {
	delete(w.cartRounds, id)
	c := *w.Environment.Carts[id]
	c.Load, c.Out, c.Aboard = nil, false, nil
	if n := c.TownsWood(); n > 0 {
		c.Load = loadShown(nil, n)
	}
	setCart(w, id, &c, now)
	turned := newCartRig(cartBuilds[c.Kind], c.At, (&Cart{Facing: c.Home.Facing}).heading())
	if ground, err := newCartGround(w, id, movingCarts(w, id, c.At)); err == nil {
		under := map[GridPoint]bool{}
		if turned.touches(ground, under); len(under) == 0 {
			turnCartByHand(w, id, c.Home.Facing, now)
		}
	}
	log.Printf("sim/cart_round: %s is home", id)
}

func (w *World) restCartRound(id CartID, now time.Time) {
	if w.cartRoundRests == nil {
		w.cartRoundRests = map[CartID]time.Time{}
	}
	w.cartRoundRests[id] = now.Add(cartRoundRests)
}

// moveOnRound walks the man of a round; nobody else can meanwhile (MoveActor).
func moveOnRound(w *World, a *Actor, to MoveDestination, now time.Time) error {
	w.cartRoundMoves = true
	defer func() { w.cartRoundMoves = false }()
	_, err := MoveActor(a.ID, to, true, now).Fn(w)
	return err
}

// driveOnRound sends him to the nearest door that still waits, or home.
func driveOnRound(w *World, c *Cart, a *Actor, r *cartRound, now time.Time) {
	if r.tries >= cartRoundTries {
		if r.bound == "" {
			// He cannot get home. He leaves it, and somebody comes for it later.
			log.Printf("sim/cart_round: %s cannot get %s home from (%d,%d)", a.ID, c.ID, c.At.X, c.At.Y)
			delete(w.cartRounds, c.ID)
			w.restCartRound(c.ID, now)
			return
		}
		log.Printf("sim/cart_round: %s cannot get %s to %s; what is for there waits for the next round", a.ID, c.ID, r.bound)
		r.left, r.tries = append(r.left, r.bound), 0
	}
	next, near := VillageObjectID(""), 0
	for _, place := range cartStops(w, c, true) {
		if slices.Contains(r.left, place) {
			continue
		}
		if d := w.VillageObjects[place].Pos.Tile().Chebyshev(c.At); next == "" || d < near {
			next, near = place, d
		}
	}
	if next != r.bound {
		r.bound, r.tries = next, 0
	}
	if next == "" && c.atHome() {
		endCartRound(w, c.ID, now)
		return
	}
	w.cartRoundMoves = true
	defer func() { w.cartRoundMoves = false }()
	var err error
	if next != "" {
		_, err = DriveCartToObject(a.ID, c.ID, next, now).Fn(w)
	} else {
		_, err = driveCartToBlock(w, a.ID, c.ID, c.Home.At, "", now)
	}
	if err != nil {
		log.Printf("sim/cart_round: %s, bound for %q: %v", c.ID, next, err)
		r.tries++
		r.until = now.Add(cartRoundWaits)
		return
	}
	r.driving = true
}

// bringLoads hands over what is for the place he was bound for, if the cart stands where it
// can serve that door, and what is for any other door right here: after a restart nobody
// knows where he was bound.
func bringLoads(w *World, c *Cart, a *Actor, r *cartRound, now time.Time) bool {
	grid, err := buildWalkGrid(w)
	if err != nil {
		return false
	}
	ground, err := newCartGround(w, c.ID, nil)
	if err != nil {
		return false
	}
	isHere := func(place VillageObjectID) bool {
		at, ok := effectiveObjectLoiterTile(w, place)
		if !ok {
			at = w.VillageObjects[place].Pos.Tile()
		}
		_, serves := ground.stopsNear(grid, at)[c.At]
		return serves && (place == r.bound || c.At.Chebyshev(at) <= cartDoorNear)
	}
	var brought []string
	for _, o := range cartLoads(w, c, true) {
		buyer := w.Actors[o.BuyerID]
		place, _ := loadsOfWorld(w).BoundFor(o)
		if !isHere(VillageObjectID(place)) {
			continue
		}
		if err := handOverCartLoad(w, o, buyer, a, now); err != nil {
			log.Printf("sim/cart_round: order %d: %v", o.ID, err)
			continue
		}
		brought = append(brought, countGood(w.ItemKinds, o.Item, o.Qty)+" at "+WithDefiniteArticle(structureLabel(w, place)))
	}
	lighter := *w.Environment.Carts[c.ID]
	for _, place := range townStops(w, &lighter) {
		if isHere(place) {
			n := bringTownsWood(w, &lighter, place, now)
			brought = append(brought, countGood(w.ItemKinds, FirewoodItemKind, n)+" at "+WithDefiniteArticle(damageObjectName(w, w.VillageObjects[place])))
		}
	}
	if len(brought) == 0 {
		return false
	}
	r.brought = strings.Join(brought, " and ")
	lighter.Load = loadShown(cartLoads(w, c, true), lighter.TownsWood())
	setCart(w, c.ID, &lighter, now)
	return true
}

// handOverCartLoad puts one load in its buyer's stock, whether they are there or not, and
// closes the order, which pays the seller and the driver (settleCartLoad). It is
// deliver_order for goods that nobody could hand across a counter. Firewood for a house goes on
// its pile, not in a pack.
func handOverCartLoad(w *World, o *Order, buyer, driver *Actor, now time.Time) error {
	seller := w.Actors[o.SellerID]
	place, toHouse := loadsOfWorld(w).BoundFor(o)
	if err := transferOrderGoods(w, o, seller, []*Actor{buyer}, now); err != nil {
		return err
	}
	if toHouse {
		buyer.Goods.Spend(o.Item, o.Qty)
		addHomeWood(w, VillageObjectID(place), o.Qty, now)
	}
	// Closed before anything is said about it, as in handOverOrder.
	o.broughtBy = driver.ID
	by := CarrierOf(o.Item)
	finalizeOrderTerminal(w, o, OrderStateDelivered, now)
	change := CartLoadBroughtChange{
		Role: OrderRoleBuyer, DriverName: driver.DisplayName, SellerName: seller.DisplayName, BuyerName: buyer.DisplayName,
		Goods: countGood(w.ItemKinds, o.Item, o.Qty), Place: WithDefiniteArticle(structureLabel(w, place)), Coins: o.Amount - o.CartFee, ToHouse: toHouse, Carrier: by.Name,
	}
	emitSummonSpoke(w, driver.ID, driver.CurrentHuddleID, []ActorID{buyer.ID}, change.Spoken(), now)
	RecordChangeNotice(w, buyer, change, now)
	change.Role = OrderRoleSeller
	RecordChangeNotice(w, seller, change, now)
	for _, f := range []struct {
		of, about ActorID
		kind      InteractionKind
		text      string
	}{
		{seller.ID, buyer.ID, InteractionDelivered, fmt.Sprintf("%s took %s to %s for me with the %s.", driver.DisplayName, change.Goods, buyer.DisplayName, by.Name)},
		{buyer.ID, seller.ID, InteractionReceived, fmt.Sprintf("%s's %s brought me the %s I had paid for.", seller.DisplayName, by.Name, change.Goods)},
	} {
		if _, err := RecordInteraction(f.of, f.about, f.kind, f.text, now).Fn(w); err != nil {
			log.Printf("sim/cart_round: RecordInteraction %q about %q: %v", f.of, f.about, err)
		}
	}
	return nil
}

// CartLoadBroughtChange is the news that the ox cart brought a load (LLM-1578), for
// either side. Role is OrderRoleBuyer or OrderRoleSeller.
type CartLoadBroughtChange struct {
	Role       string `json:"role"`
	DriverName string `json:"driver_name"`
	SellerName string `json:"seller_name"`
	BuyerName  string `json:"buyer_name"`
	Goods      string `json:"goods"`
	Place      string `json:"place"`
	Coins      int    `json:"coins"`              // the seller's part of the price
	ToHouse    bool   `json:"to_house,omitempty"` // on the pile of the buyer's house (LLM-1581)
	Carrier    string `json:"carrier,omitempty"`  // "packhorse"; empty on a saved notice from before it: the ox cart
}

func (c CartLoadBroughtChange) by() string {
	if c.Carrier == "" {
		return oxCartCarrier.Name
	}
	return c.Carrier
}

func (CartLoadBroughtChange) isNoticeData()    {}
func (CartLoadBroughtChange) Kind() NoticeKind { return NoticeKindCartLoadBrought }

// Line is the party's sentence. Like OrderBroughtChange's, both end on the deal being
// closed.
func (c CartLoadBroughtChange) Line() string {
	if c.Role == OrderRoleSeller {
		return fmt.Sprintf("%s brought %s to %s with the %s, and %s of what they paid are in your purse now. That order is settled.",
			c.DriverName, c.Goods, c.BuyerName, c.by(), coinCount(c.Coins))
	}
	if c.ToHouse {
		return fmt.Sprintf("%s brought %s to your house with the ox cart: the load you ordered from %s. It lies on the woodpile there now, and you owe nothing more.",
			c.DriverName, c.Goods, c.SellerName)
	}
	return fmt.Sprintf("%s brought %s to %s with the %s: the load you ordered from %s. You have it in your stock now, and you owe nothing more.",
		c.DriverName, c.Goods, c.Place, c.by(), c.SellerName)
}

// Spoken is what the driver calls in at the door.
func (c CartLoadBroughtChange) Spoken() string {
	return fmt.Sprintf("%s! Your %s, from %s.", c.BuyerName, c.Goods, c.SellerName)
}

// CartRoundView is a round as the one who drives it reads it, on his snapshot.
type CartRoundView struct {
	Pack    bool     // it is the packhorse, with kegs on it
	ToCart  bool     // he has yet to get to the cart
	Brought string   // what he has just set down here
	Next    []string // the places that still wait, "the Inn"; none: home
}

// cartRoundViewOf returns nil for somebody who is not on a round.
func cartRoundViewOf(w *World, id ActorID) *CartRoundView {
	for cart, r := range w.cartRounds {
		c := w.Environment.Carts[cart]
		if r.driver != id || c == nil {
			continue
		}
		v := &CartRoundView{Pack: c.Kind == CartKindPack, ToCart: !r.loaded, Brought: r.brought}
		for _, stop := range cartStops(w, c, r.loaded) {
			place := WithDefiniteArticle(structureLabel(w, StructureID(stop)))
			if !slices.Contains(v.Next, place) && !slices.Contains(r.left, stop) {
				v.Next = append(v.Next, place)
			}
		}
		return v
	}
	return nil
}
