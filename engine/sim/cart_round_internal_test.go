package sim

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// cart_round_internal_test.go — LLM-1578. A street with the yard at its west end and two
// buyers on it: the Inn in the middle and the Tavern at the east end. Pictures as in
// cart_internal_test.go.
const roundStreet = `
......................................................
.....HHHH..............HHHH....................HHHH...
.....HHHH..............HHHH....................HHHH...
......................................................
######################################################
######################################################
######################################################
######################################################
......................................................
......................................................
`

// fourOClock is a clear winter afternoon in a village on UTC.
var fourOClock = time.Date(2026, 12, 28, 16, 0, 0, 0, time.UTC)

const ox = CartID("ox-cart")

func roundVillage(t *testing.T) *World {
	t.Helper()
	jotham, enos := carter("jotham", 8, 3), carter("enos", 9, 3)
	hannah, john := carter("hannah", 25, 2), carter("john", 49, 2)
	w := cartVillage(t, roundStreet, jotham, enos, hannah, john)
	w.Settings.DawnTime, w.Settings.DuskTime = "07:00", "19:00"
	w.Phase = PhaseDay
	w.Orders, w.Huddles, w.Scenes = map[OrderID]*Order{}, map[HuddleID]*Huddle{}, map[SceneID]*Scene{}
	w.ItemKinds = map[ItemKind]*ItemKindDef{
		"firewood": {Name: "firewood", DisplayLabelSingular: "bundle of firewood", DisplayLabelPlural: "bundles of firewood", Capabilities: []string{"portable"}},
		"board":    {Name: "board", DisplayLabelSingular: "board", DisplayLabelPlural: "boards", Capabilities: []string{"portable"}},
	}
	for id, at := range map[StructureID]GridPoint{"mill": cartTile(6, 2), "inn": cartTile(24, 2), "tavern": cartTile(48, 2)} {
		name := map[StructureID]string{"mill": "Sawmill", "inn": "Inn", "tavern": "Tavern"}[id]
		w.Structures[id] = &Structure{ID: id, DisplayName: name}
		dx, dy := 1, 1
		w.VillageObjects[VillageObjectID(id)] = &VillageObject{ID: VillageObjectID(id), AssetID: "door", DisplayName: name, Pos: at.Center(), LoiterOffsetX: &dx, LoiterOffsetY: &dy}
	}
	w.Assets["door"] = &Asset{ID: "door", Category: "structure"}
	for _, a := range w.Actors {
		a.RecentActions = NewRingBuffer[Action](4)
	}
	jotham.WorkStructureID, enos.WorkStructureID, hannah.WorkStructureID, john.WorkStructureID = "mill", "mill", "inn", "tavern"
	jotham.Goods = GoodsOf(map[ItemKind]int{"firewood": 40, "board": 10})
	jotham.Coins, enos.Coins = 5, 1
	for _, a := range []*Actor{enos, hannah, john} {
		a.Goods = Goods{}
	}
	hannah.InsideStructureID, john.InsideStructureID = "inn", "tavern"
	mustRun(t, w, PlaceCart(Cart{ID: ox, Kind: CartKindOx, Owner: "jotham", At: cartTile(8, 5), Facing: "east",
		Home: &CartStand{At: cartTile(8, 5), Facing: "east"}}, fourOClock))
	return w
}

// orderLoad is a load that is paid for and lies ready in the yard.
func orderLoad(w *World, id OrderID, buyer ActorID, item ItemKind, qty int, at time.Time) *Order {
	o := &Order{ID: id, LedgerID: LedgerID(id), State: OrderStateReady, BuyerID: buyer, SellerID: "jotham", Item: item, Qty: qty, Amount: 8, CartFee: CartLoadFee,
		ConsumerIDs: []ActorID{buyer}, CreatedAt: at, ReadyBy: at, ExpiresAt: at.Add(cartLoadWaits)}
	w.Orders[id] = o
	markFinishedOrders(w, "", at)
	return o
}

// liveOn lets the village live on from now for so long: every walker's step and every look
// at the rounds. It returns the time then.
func liveOn(t *testing.T, w *World, now time.Time, long time.Duration, watch func(time.Time)) time.Time {
	t.Helper()
	end := now.Add(long)
	for look := now; now.Before(end); now = now.Add(LocomotionTickInterval) {
		mustRun(t, w, EvaluateLocomotion(now))
		if !now.Before(look) {
			mustRun(t, w, TendCartRounds(now))
			look = look.Add(CartRoundTickInterval)
		}
		if watch != nil {
			watch(now)
		}
	}
	return now
}

func TestCartRound_BringsTheLoadsAndComesHome(t *testing.T) {
	w := roundVillage(t)
	orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
	orderLoad(w, 2, "john", "firewood", 12, fourOClock.Add(-2*time.Hour))
	late := (*Order)(nil)

	before := liveOn(t, w, fourOClock.Add(-time.Minute), 58*time.Second, nil)
	if c := w.Environment.Carts[ox]; !c.atHome() || c.Load != nil || w.cartRounds[ox] != nil {
		t.Fatalf("before four it is %+v", c)
	}
	var loads []int // what lay on it, each change
	var stood []time.Duration
	var since time.Time
	spoken := []string{}
	w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
		if s, ok := evt.(*Spoke); ok {
			spoken = append(spoken, s.Text)
		}
	}))
	liveOn(t, w, before, 10*time.Minute, func(now time.Time) {
		c := w.Environment.Carts[ox]
		if n := c.Load["wood"]; len(loads) == 0 || loads[len(loads)-1] != n {
			loads = append(loads, n)
		}
		out := !c.atHome()
		if out && c.Driver == "" && since.IsZero() {
			since = now
		} else if c.Driver != "" && !since.IsZero() {
			stood, since = append(stood, now.Sub(since)), time.Time{}
		}
		if out && late == nil { // ordered while he is out: it is not on the cart
			late = orderLoad(w, 3, "hannah", "board", 4, now)
		}
	})
	c := w.Environment.Carts[ox]
	if !c.atHome() || c.Facing != "east" || len(c.Load) != 0 || w.cartRounds[ox] != nil {
		t.Errorf("after the round it is %+v, round %+v", c, w.cartRounds[ox])
	}
	if fmt.Sprint(loads) != "[0 3 2 0]" {
		t.Errorf("the load went %v, want 22, then the 12 that are left, then none", loads)
	}
	if len(stood) != 2 || stood[0] < cartRoundStands || stood[0] > cartRoundStands+5*time.Second {
		t.Errorf("he stood %v at the doors, want a minute at two", stood)
	}
	hannah, john, jotham, enos := w.Actors["hannah"], w.Actors["john"], w.Actors["jotham"], w.Actors["enos"]
	if hannah.Goods.Count("firewood") != 10 || john.Goods.Count("firewood") != 12 || jotham.Goods.Count("firewood") != 18 {
		t.Errorf("firewood: the Inn %d, the Tavern %d, the yard %d", hannah.Goods.Count("firewood"), john.Goods.Count("firewood"), jotham.Goods.Count("firewood"))
	}
	if jotham.Coins != 5+12 || enos.Coins != 1+4 {
		t.Errorf("coins: Jotham %d, Enos %d, want 17 and 5", jotham.Coins, enos.Coins)
	}
	if w.Orders[1].State != OrderStateDelivered || w.Orders[2].State != OrderStateDelivered || late == nil || late.State != OrderStateReady {
		t.Errorf("orders %s, %s and the late one %+v", w.Orders[1].State, w.Orders[2].State, late)
	}
	if len(spoken) != 2 || spoken[0] != "hannah! Your 10 bundles of firewood, from jotham." {
		t.Errorf("he called %q", spoken)
	}
	if len(hannah.Notices) != 1 || len(jotham.Notices) != 2 {
		t.Errorf("notices: the buyer %d, the seller %d", len(hannah.Notices), len(jotham.Notices))
	}

	// One round a day: the late load goes the next afternoon.
	liveOn(t, w, fourOClock.Add(30*time.Minute), 3*time.Minute, nil)
	if late.State != OrderStateReady || !w.Environment.Carts[ox].atHome() {
		t.Errorf("a second round on the same day")
	}
	liveOn(t, w, fourOClock.AddDate(0, 0, 1), 6*time.Minute, nil)
	if late.State != OrderStateDelivered {
		t.Errorf("the late load is %s after the next day's round", late.State)
	}
}

// When it goes, and when it stays.
func TestCartRound_WhenItGoes(t *testing.T) {
	storm := func(w *World) { w.Environment.Weather = WeatherStorm }
	for _, tc := range []struct {
		name   string
		at     time.Time
		change func(*World)
		goes   bool
	}{
		{"at four", fourOClock, nil, true},
		{"before four", fourOClock.Add(-5 * time.Minute), nil, false},
		{"late in the afternoon", fourOClock.Add(2*time.Hour + 50*time.Minute), nil, true},
		{"after dusk", fourOClock.Add(3 * time.Hour), nil, false},
		{"in a storm", fourOClock, storm, false},
		{"in a storm, but asked", fourOClock, func(w *World) { storm(w); w.cartRoundAsked = ox }, true},
		{"nothing to bring", fourOClock, func(w *World) { delete(w.Orders, 1) }, false},
		{"a load that is still to be made", fourOClock, func(w *World) {
			w.Actors["jotham"].Goods.Set("firewood", 3)
			markFinishedOrders(w, "", fourOClock)
		}, false},
		{"it was out today", fourOClock.Add(time.Hour), func(w *World) {
			c := *w.Environment.Carts[ox]
			c.SetOut = fourOClock
			w.Environment.Carts = map[CartID]*Cart{ox: &c}
		}, false},
		{"he sleeps", fourOClock, func(w *World) { w.Actors["enos"].State = StateSleeping }, false},
		{"he is at a job", fourOClock, func(w *World) { w.Actors["enos"].State = StateLaboring }, false},
		{"a player talks with him", fourOClock, func(w *World) {
			w.Actors["wendy"] = &Actor{ID: "wendy", Kind: KindPC, Pos: cartTile(9, 2), CurrentHuddleID: "h"}
			w.Actors["enos"].CurrentHuddleID = "h"
			w.Huddles["h"] = &Huddle{ID: "h", Members: map[ActorID]struct{}{"enos": {}, "wendy": {}}}
		}, false},
		{"a cart without a home", fourOClock, func(w *World) {
			c := *w.Environment.Carts[ox]
			c.Home = nil
			w.Environment.Carts = map[CartID]*Cart{ox: &c}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := roundVillage(t)
			orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
			if tc.change != nil {
				tc.change(w)
			}
			liveOn(t, w, tc.at, time.Minute, nil)
			if c := w.Environment.Carts[ox]; c.At != cartTile(8, 5) != tc.goes {
				t.Errorf("a minute later it is at %v, driver %q", c.At, c.Driver)
			}
		})
	}
}

// A storm on the way does not turn him back; one at four holds him up until it is over.
func TestCartRound_Storm(t *testing.T) {
	w := roundVillage(t)
	o := orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
	w.Environment.Weather = WeatherStorm
	now := liveOn(t, w, fourOClock, 15*time.Minute, nil)
	w.Environment.Weather = WeatherClear
	now = liveOn(t, w, now, 40*time.Second, nil)
	w.Environment.Weather = WeatherStorm
	liveOn(t, w, now, 5*time.Minute, nil)
	if o.State != OrderStateDelivered || !w.Environment.Carts[ox].atHome() {
		t.Errorf("the load is %s, the cart at %v", o.State, w.Environment.Carts[ox].At)
	}
}

// stopAndStart is what a restart keeps: the carts without their drivers, and the drivers'
// walks.
func stopAndStart(t *testing.T, w *World, now time.Time) {
	t.Helper()
	carts := map[CartID]*Cart{}
	for id, c := range w.Environment.Carts {
		saved := *c
		saved.Driver = ""
		carts[id] = &saved
	}
	for _, a := range w.Actors {
		if a.MoveIntent != nil {
			dest := cloneMoveDestination(a.MoveIntent.Destination)
			a.ResumeDestination, a.MoveIntent = &dest, nil
		}
	}
	w.Environment.Carts, w.cartStates, w.cartRounds, w.cartRoundRests = carts, nil, nil, nil
	mustRun(t, w, ResumeCheckpointedWalks(now))
}

// The engine stops at every moment of a round, and right after each thing that happens on
// it. The rest is brought each time, nothing twice and nothing back to the buyer, and the
// cart gets home the same afternoon.
func TestCartRound_GoesOnAfterARestart(t *testing.T) {
	type moment struct {
		name string
		at   func(*World) bool
	}
	cart := func(w *World) *Cart { return w.Environment.Carts[ox] }
	moments := []moment{
		{"loaded, and still in the yard", func(w *World) bool { return cart(w).Out && cart(w).atHome() && w.Actors["enos"].MoveIntent == nil }},
		{"first tile", func(w *World) bool { return !cart(w).atHome() }},
		{"just before the first door", func(w *World) bool {
			mi := w.Actors["enos"].MoveIntent
			return mi != nil && cart(w).Driver != "" && len(mi.Path) > 1 && mi.Path[len(mi.Path)-2] == cart(w).At
		}},
		{"at the first door", func(w *World) bool { return w.Orders[1].State == OrderStateDelivered }},
		{"at the last door", func(w *World) bool { return w.Orders[2].State == OrderStateDelivered }},
		{"just before home", func(w *World) bool {
			return w.Orders[2].State == OrderStateDelivered && cart(w).Driver != "" && cart(w).At.Chebyshev(cart(w).Home.At) == 1
		}},
	}
	for after := 5; after < 300; after += 23 {
		start := time.Duration(after) * time.Second
		began := time.Time{}
		moments = append(moments, moment{start.String(), func(w *World) bool {
			if began.IsZero() {
				began = w.LoadedAt
			}
			return w.LoadedAt.Sub(began) >= start
		}})
	}
	for _, m := range moments {
		t.Run(m.name, func(t *testing.T) {
			w := roundVillage(t)
			orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
			orderLoad(w, 2, "john", "firewood", 12, fourOClock.Add(-time.Hour))
			now := fourOClock
			for {
				w.LoadedAt = now // the village's clock, for the moments that are times
				if m.at(w) {
					break
				}
				if now.After(fourOClock.Add(8 * time.Minute)) {
					t.Fatal("the moment never comes")
				}
				now = liveOn(t, w, now, CartRoundTickInterval, nil)
			}
			// Both loads would lapse now, if they did not lie on the cart.
			for _, o := range w.Orders {
				if o.State == OrderStateReady && cart(w).Out {
					o.ExpiresAt = now
				}
			}
			stopAndStart(t, w, now)
			restartExpirePendingOrders(w, now)
			mustRun(t, w, EvaluateOrderSweep(now))
			trips := map[MovementAttemptID]bool{}
			stops := 0
			w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
				if e, ok := evt.(*ActorMoveStarted); ok && e.DestinationKind == MoveDestinationCart {
					trips[e.MovementAttemptID] = true
				}
				if e, ok := evt.(*ActorArrived); ok && e.ActorID == "enos" {
					stops++
				}
			}))
			liveOn(t, w, now, 9*time.Minute, nil)
			if w.Orders[1].State != OrderStateDelivered || w.Orders[2].State != OrderStateDelivered || w.Actors["hannah"].Goods.Count("firewood") != 10 || w.Actors["john"].Goods.Count("firewood") != 12 {
				t.Errorf("orders %s and %s, the Inn has %d and the Tavern %d", w.Orders[1].State, w.Orders[2].State, w.Actors["hannah"].Goods.Count("firewood"), w.Actors["john"].Goods.Count("firewood"))
			}
			if w.Actors["hannah"].Coins != 0 || w.Actors["enos"].Coins != 5 || w.Actors["jotham"].Coins != 17 {
				t.Errorf("coins: Hannah %d, Enos %d, Jotham %d", w.Actors["hannah"].Coins, w.Actors["enos"].Coins, w.Actors["jotham"].Coins)
			}
			if c := cart(w); !c.atHome() || c.Out || len(c.Load) != 0 || w.cartRounds[ox] != nil {
				t.Errorf("the cart is %+v", c)
			}
			// He does not drive to a door that he stands at. The two doors and home are three
			// trips at most.
			if m.name == "just before the first door" && len(trips) > 3-1 {
				t.Errorf("%d trips after the restart: the one to the Tavern and the one home are enough", len(trips))
			}
		})
	}
}

// A load that cannot be handed over stays an open order, and nobody is paid for it.
func TestCartRound_AHandoverThatFails(t *testing.T) {
	w := roundVillage(t)
	o := orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
	jotham, hannah, enos := w.Actors["jotham"], w.Actors["hannah"], w.Actors["enos"]
	jotham.Goods.Set("firewood", 4) // and nobody has looked at the orders since
	if err := handOverCartLoad(w, o, hannah, enos, fourOClock); err == nil {
		t.Fatal("ten handed over out of four")
	}
	if o.State != OrderStateReady || o.broughtBy != "" || jotham.Goods.Count("firewood") != 4 || hannah.Goods.Count("firewood") != 0 || jotham.Coins != 5 || enos.Coins != 1 {
		t.Errorf("order %s, wood %d and %d, coins %d and %d", o.State, jotham.Goods.Count("firewood"), hannah.Goods.Count("firewood"), jotham.Coins, enos.Coins)
	}
	// A court that closes it hands nothing over, and he has no fee.
	finalizeOrderTerminal(w, o, OrderStateClosedByCourt, fourOClock)
	if hannah.Goods.Count("firewood") != 0 || jotham.Coins != 13 || enos.Coins != 1 {
		t.Errorf("after the court: wood %d, coins %d and %d", hannah.Goods.Count("firewood"), jotham.Coins, enos.Coins)
	}
}

// Two carts of one yard do not set out with the same loads, and one that comes while the
// other is out does not take its round away, though it is the first by name.
func TestCartRound_OneCartForAYard(t *testing.T) {
	for name, after := range map[string]time.Duration{"there from the start": 0, "put there while the other is out": 40 * time.Second} {
		t.Run(name, func(t *testing.T) {
			w := roundVillage(t)
			o := orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
			now := liveOn(t, w, fourOClock, after, nil)
			mustRun(t, w, PlaceCart(Cart{ID: "a-second", Kind: CartKindOx, Owner: "jotham", At: cartTile(16, 8), Facing: "east", Home: &CartStand{At: cartTile(16, 8), Facing: "east"}}, now))
			if o.State == OrderStateReady && w.Environment.Carts[ox].Out {
				o.ExpiresAt = now
				mustRun(t, w, EvaluateOrderSweep(now))
			}
			liveOn(t, w, now, 6*time.Minute, func(time.Time) {
				if w.Environment.Carts[ox].Out && w.Environment.Carts["a-second"].Out {
					t.Fatal("both are out")
				}
			})
			if w.Actors["hannah"].Goods.Count("firewood") != 10 || w.Actors["enos"].Coins != 3 || onCartRound(w, "enos") {
				t.Errorf("the Inn has %d, Enos %d coins, still on the round: %v", w.Actors["hannah"].Goods.Count("firewood"), w.Actors["enos"].Coins, onCartRound(w, "enos"))
			}
			for _, c := range w.Environment.Carts {
				if !c.atHome() || c.Out {
					t.Errorf("%s is at %v, out: %v", c.ID, c.At, c.Out)
				}
			}
			first := yardCarts(w)
			if len(first) != 1 || first[0].ID != "a-second" {
				t.Fatalf("at home again the yard's cart is %+v", first)
			}
			orderLoad(w, 2, "hannah", "firewood", 6, now)
			if _, err := SendCartRound(ox, now).Fn(w); !errors.Is(err, ErrCartNoYard) {
				t.Errorf("the other one is sent out too: %v", err)
			}
		})
	}
}

// People who stand all round the cart do not keep it there.
func TestCartRound_PeopleRoundTheCart(t *testing.T) {
	w := roundVillage(t)
	o := orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
	for y := 4; y <= 8; y++ {
		for _, x := range []int{4, 11, 12} {
			id := ActorID(fmt.Sprintf("folk-%d-%d", x, y))
			w.Actors[id] = carter(id, x, y)
		}
	}
	for x := 5; x <= 10; x++ {
		for _, y := range []int{4, 8} {
			id := ActorID(fmt.Sprintf("folk-%d-%d", x, y))
			w.Actors[id] = carter(id, x, y)
		}
	}
	liveOn(t, w, fourOClock, 7*time.Minute, nil)
	if o.State != OrderStateDelivered || !w.Environment.Carts[ox].atHome() {
		t.Errorf("the load is %s, the cart at %v", o.State, w.Environment.Carts[ox].At)
	}
}

// Neighbours: a load is set down at its own door, not at one from which it could be
// carried over.
func TestCartRound_EachAtItsOwnDoor(t *testing.T) {
	w := roundVillage(t)
	near := cartTile(31, 2)
	dx, dy := 1, 1
	w.Structures["shop"] = &Structure{ID: "shop", DisplayName: "Workshop"}
	w.VillageObjects["shop"] = &VillageObject{ID: "shop", AssetID: "door", DisplayName: "Workshop", Pos: near.Center(), LoiterOffsetX: &dx, LoiterOffsetY: &dy}
	lewis := carter("lewis", 32, 2)
	lewis.WorkStructureID, lewis.InsideStructureID, lewis.RecentActions = "shop", "shop", NewRingBuffer[Action](4)
	lewis.Goods = Goods{}
	w.Actors["lewis"] = lewis
	orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
	orderLoad(w, 2, "lewis", "board", 6, fourOClock.Add(-time.Hour))
	doors := map[ActorID]Position{"hannah": cartTile(25, 3), "lewis": cartTile(32, 3)}
	told := 0
	w.Subscribe(SubscriberFunc(func(w *World, evt Event) {
		if s, ok := evt.(*Spoke); ok {
			told++
			if c := w.Environment.Carts[ox]; c.At.Chebyshev(doors[s.RecipientIDs[0]]) > cartDoorNear {
				t.Errorf("%q at %v, their door is %v", s.Text, c.At, doors[s.RecipientIDs[0]])
			}
		}
	}))
	liveOn(t, w, fourOClock, 6*time.Minute, nil)
	if told != 2 {
		t.Errorf("%d loads brought", told)
	}
}

// While he is on the round nobody sends him anywhere, and he does not walk off.
func TestCartRound_HoldsItsMan(t *testing.T) {
	w := roundVillage(t)
	orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
	enos := w.Actors["enos"]
	enos.Pos = cartTile(20, 9) // he has some way to the cart
	mustRun(t, w, PlaceCart(Cart{ID: "other", Kind: CartKindHorse, At: cartTile(18, 8), Facing: "west"}, fourOClock))
	at := map[string]bool{}
	liveOn(t, w, fourOClock, 5*time.Minute, func(now time.Time) {
		if w.cartRounds[ox] == nil {
			return
		}
		at[map[bool]string{true: "on the road", false: "on foot"}[w.Environment.Carts[ox].Driver != ""]] = true
		if _, err := MoveActor("enos", NewPositionDestination(cartTile(2, 9)), true, now).Fn(w); !errors.Is(err, ErrOnCartRound) && !errors.Is(err, ErrLeadsCart) {
			t.Fatalf("sent off: %v", err)
		}
		if !RouteInFlight(w, "enos") {
			t.Fatal("he counts as free")
		}
		if _, err := DriveCart("enos", "other", cartTile(2, 5), now).Fn(w); !errors.Is(err, ErrOnCartRound) && !errors.Is(err, ErrCannotDriveNow) {
			t.Fatalf("given another cart: %v", err)
		}
	})
	if len(at) != 2 || !w.Environment.Carts[ox].atHome() {
		t.Errorf("seen %v, the cart at %v", at, w.Environment.Carts[ox].At)
	}
	if _, err := MoveActor("enos", NewPositionDestination(cartTile(2, 9)), true, fourOClock.Add(time.Hour)).Fn(w); err != nil {
		t.Errorf("after the round: %v", err)
	}
}

// A door he cannot get to is left for the next round, and the others get their loads.
func TestCartRound_ADoorOutOfReach(t *testing.T) {
	w := roundVillage(t)
	inn := orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
	tavern := orderLoad(w, 2, "john", "firewood", 12, fourOClock.Add(-time.Hour))
	for y := 0; y < 10; y++ {
		putCartObject(w, "tree", cartTile(40, y)) // across the whole street
	}
	liveOn(t, w, fourOClock, 10*time.Minute, nil)
	c := w.Environment.Carts[ox]
	if inn.State != OrderStateDelivered || tavern.State != OrderStateReady || !c.atHome() || w.cartRounds[ox] != nil {
		t.Errorf("the Inn's load is %s, the Tavern's %s, the cart at %v", inn.State, tavern.State, c.At)
	}
	if len(c.Load) != 0 {
		t.Errorf("at home %v still lies on it: the wood is in the yard again", c.Load)
	}
}

// A load that is on the road does not lapse there.
func TestCartRound_ALoadOnTheRoadDoesNotLapse(t *testing.T) {
	w := roundVillage(t)
	o := orderLoad(w, 1, "john", "firewood", 12, fourOClock.Add(-time.Hour))
	now := liveOn(t, w, fourOClock, 40*time.Second, nil)
	o.ExpiresAt = now
	mustRun(t, w, EvaluateOrderSweep(now))
	if o.State != OrderStateReady {
		t.Fatalf("it is %s on the road", o.State)
	}
	liveOn(t, w, now, 5*time.Minute, nil)
	if o.State != OrderStateDelivered {
		t.Errorf("it is %s", o.State)
	}
}

// At night only the cart stands in the yard, and in the morning the oxen are there again.
func TestCartRound_NoOxenAtNight(t *testing.T) {
	w := roundVillage(t)
	for _, tc := range []struct {
		phase Phase
		want  bool
	}{{PhaseDay, false}, {PhaseNight, true}, {PhaseDay, false}} {
		w.Phase = tc.phase
		mustRun(t, w, TendCartRounds(fourOClock.Add(-4*time.Hour)))
		if got := w.Environment.Carts[ox].Unhitched; got != tc.want {
			t.Errorf("%s: unhitched %v", tc.phase, got)
		}
	}
	w.Phase = PhaseNight
	mustRun(t, w, TendCartRounds(fourOClock))
	mustRun(t, w, DriveCart("enos", ox, cartTile(30, 3), fourOClock))
	if w.Environment.Carts[ox].Unhitched {
		t.Error("on the road without oxen")
	}
}

// An operator can send it out at any hour, once there is something to bring.
func TestSendCartRound(t *testing.T) {
	night := fourOClock.Add(5 * time.Hour)
	for _, tc := range []struct {
		name   string
		change func(*World)
		want   error
	}{
		{"with a load", func(w *World) { orderLoad(w, 1, "hannah", "firewood", 10, fourOClock) }, nil},
		{"with none", func(*World) {}, ErrCartNoLoads},
		{"no such cart", func(w *World) { w.Environment.Carts = nil }, ErrNoCart},
		{"no yard's cart", func(w *World) {
			c := *w.Environment.Carts[ox]
			c.Home = nil
			w.Environment.Carts = map[CartID]*Cart{ox: &c}
		}, ErrCartNoYard},
	} {
		w := roundVillage(t)
		tc.change(w)
		if _, err := SendCartRound(ox, night).Fn(w); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
		if tc.want != nil {
			continue
		}
		liveOn(t, w, night, 5*time.Minute, nil)
		if w.Orders[1].State != OrderStateDelivered || !w.Environment.Carts[ox].atHome() || w.cartRoundAsked != "" {
			t.Errorf("%s: the load is %s, the cart at %v", tc.name, w.Orders[1].State, w.Environment.Carts[ox].At)
		}
	}
}

// Whom nobody is left to drive it for, and what he reads of the round.
func TestCartRoundView(t *testing.T) {
	w := roundVillage(t)
	orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
	orderLoad(w, 2, "john", "firewood", 12, fourOClock.Add(-time.Hour))
	w.Actors["enos"].Pos = cartTile(30, 9)
	seen := []string{}
	liveOn(t, w, fourOClock, 6*time.Minute, func(time.Time) {
		if cartRoundViewOf(w, "jotham") != nil {
			t.Fatal("Jotham reads that he drives it")
		}
		v := cartRoundViewOf(w, "enos")
		if v == nil || w.Environment.Carts[ox].Driver != "" {
			return // on the road he has no turns
		}
		if got := fmt.Sprintf("%v %q %q", v.ToCart, v.Brought, v.Next); len(seen) == 0 || seen[len(seen)-1] != got {
			seen = append(seen, got)
		}
	})
	want := []string{`true "" ["the Inn" "the Tavern"]`, `false "" ["the Inn" "the Tavern"]`, `false "10 bundles of firewood at the Inn" ["the Tavern"]`, `false "12 bundles of firewood at the Tavern" []`}
	if fmt.Sprint(seen) != fmt.Sprint(want) {
		t.Errorf("he read\n%q, want\n%q", seen, want)
	}
}

// A hand of the yard drives, whatever the ids are; its owner only when there is none.
func TestCartRoundDriver(t *testing.T) {
	w := roundVillage(t)
	abel := carter("abel", 9, 3) // comes before enos and jotham
	w.Actors["abel"] = abel
	own := func(id ActorID) *Cart {
		c := *w.Environment.Carts[ox]
		c.Owner = id
		return &c
	}
	abel.WorkStructureID = "mill"
	if got := cartRoundDriver(w, own("abel"), time.Now().UTC()); got == nil || got.ID != "enos" {
		t.Errorf("Abel's cart is driven by %+v", got)
	}
	abel.WorkStructureID = "inn"
	delete(w.Actors, "enos")
	if got := cartRoundDriver(w, own("jotham"), time.Now().UTC()); got == nil || got.ID != "jotham" {
		t.Errorf("with no hand it is driven by %+v", got)
	}
	if got := cartRoundDriver(w, own("nobody"), time.Now().UTC()); got != nil {
		t.Errorf("a cart that is nobody's is driven by %+v", got)
	}
}
