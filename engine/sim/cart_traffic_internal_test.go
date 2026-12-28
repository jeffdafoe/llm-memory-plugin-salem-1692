package sim

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

// cart_traffic_internal_test.go — LLM-1582. Pictures as in cart_internal_test.go.

func carter(id ActorID, x, y int) *Actor {
	return &Actor{ID: id, DisplayName: string(id), Kind: KindNPCStateful, Pos: cartTile(x, y)}
}

func putCart(t *testing.T, w *World, id CartID, kind CartKind, x, y int, facing string, now time.Time) {
	t.Helper()
	mustRun(t, w, PlaceCart(Cart{ID: id, Kind: kind, At: cartTile(x, y), Facing: facing}, now))
}

// tickApart ticks until nobody is on the road, and holds that no two carts are ever over
// the same tile. It returns the ticks it took.
func tickApart(t *testing.T, w *World, now time.Time, most int) int {
	t.Helper()
	for tick := 1; tick <= most; tick++ {
		tickCart(t, w, now, 1)
		carts := cartsInOrder(w)
		out := false
		for i, a := range carts {
			out = out || a.Driver != ""
			on := cartStandsOn(w, a)
			for _, b := range carts[i+1:] {
				if other := cartStandsOn(w, b); meet(on, other) {
					t.Fatalf("tick %d: %s at %v %s goes through %s at %v %s", tick, a.ID, a.At, a.Facing, b.ID, b.At, b.Facing)
				}
			}
		}
		if !out {
			return tick
		}
	}
	for _, c := range cartsInOrder(w) {
		a := w.Actors[c.Driver]
		if a != nil {
			t.Errorf("%s at %v is still on the road to %v: %+v", c.ID, c.At, *a.MoveIntent.Destination.Position, *w.stateOf(c.ID).trip)
		}
	}
	t.Fatalf("they are not there after %d ticks", most)
	return 0
}

// Two roads: a wide one, and one that is only as wide as a cart between two greens.
const narrowRoad = `
..........~~~~~~~~~~~~~~~..........
..........~~~~~~~~~~~~~~~..........
..........~~~~~~~~~~~~~~~..........
###################################
###################################
..........~~~~~~~~~~~~~~~..........
..........~~~~~~~~~~~~~~~..........
..........~~~~~~~~~~~~~~~..........
`

func TestCartsThatMeet(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name, picture string
		y, width      int
		most          int
	}{
		{"on a wide road", straightRoad, 2, 30, 200},
		{"on a road between waters", narrowRoad, 3, 35, 500},
	} {
		for _, kinds := range [][2]CartKind{{CartKindOx, CartKindOx}, {CartKindOx, CartKindHorse}, {CartKindHorse, CartKindOx}, {CartKindHorse, CartKindHorse}} {
			for late := range 3 { // so that they meet in different places
				t.Run(fmt.Sprintf("%s, %s and %s, %d", tc.name, kinds[0], kinds[1], late), func(t *testing.T) {
					w := cartVillage(t, tc.picture, carter("amos", 5, tc.y+2), carter("ned", tc.width-7, tc.y+2))
					putCart(t, w, "a", kinds[0], 5, tc.y, "east", now)
					putCart(t, w, "b", kinds[1], tc.width-7, tc.y, "west", now)
					if _, err := driveCartToBlock(w, "amos", "a", cartTile(tc.width-3, tc.y+3), "", now); err != nil {
						t.Fatal(err)
					}
					tickCart(t, w, now, late*3)
					if _, err := driveCartToBlock(w, "ned", "b", cartTile(5, 0), "", now); err != nil {
						t.Fatal(err)
					}
					e := watchCart(w)
					ticks := tickApart(t, w, now, tc.most)
					if e.stopped != 0 || e.arrived != 2 {
						t.Errorf("%d arrivals and %d stops after %d ticks", e.arrived, e.stopped, ticks)
					}
				})
			}
		}
	}
}

// A horse comes up behind the slower oxen.
func TestCartBehindASlowerOne(t *testing.T) {
	now := time.Now()
	for name, picture := range map[string]string{"with room beside": straightRoad, "with none": narrowRoad} {
		t.Run(name, func(t *testing.T) {
			w := cartVillage(t, picture, carter("amos", 12, 4), carter("ned", 4, 4))
			putCart(t, w, "oxen", CartKindOx, 12, 3, "east", now)
			putCart(t, w, "horse", CartKindHorse, 4, 3, "east", now)
			if _, err := driveCartToBlock(w, "amos", "oxen", cartTile(26, 3), "", now); err != nil {
				t.Fatal(err)
			}
			if _, err := driveCartToBlock(w, "ned", "horse", cartTile(20, 3), "", now); err != nil {
				t.Fatal(err)
			}
			e := watchCart(w)
			tickApart(t, w, now, 200)
			if e.arrived != 2 || e.stopped != 0 {
				t.Errorf("%d arrivals and %d stops", e.arrived, e.stopped)
			}
		})
	}
}

func TestCartGoesRoundOneThatStands(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, carter("amos", 4, 4))
	putCart(t, w, "a", CartKindHorse, 4, 2, "east", now)
	putCart(t, w, "stands", CartKindOx, 15, 2, "east", now)
	if _, err := driveCartToBlock(w, "amos", "a", cartTile(26, 2), "", now); err != nil {
		t.Fatal(err)
	}
	tickApart(t, w, now, 100)
	if got := w.Environment.Carts["a"].At; got != cartTile(26, 2) {
		t.Errorf("it is at %v", got)
	}
	if _, err := PlaceCart(Cart{ID: "third", Kind: CartKindHorse, At: cartTile(14, 2), Facing: "east"}, now).Fn(w); !errors.Is(err, ErrCartNoRoom) {
		t.Errorf("put down on the one that stands: %v", err)
	}
}

// People go round a cart that stands across their way, and are not shut in by one.
func TestPeopleGoRoundACart(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, carter("ruth", 4, 3))
	putCart(t, w, "stands", CartKindOx, 15, 2, "east", now)
	mustRun(t, w, MoveActor("ruth", NewPositionDestination(cartTile(26, 3)), true, now))
	on := cartStandsOn(w, w.Environment.Carts["stands"])
	ticks := 0
	for ; w.Actors["ruth"].MoveIntent != nil && ticks < 60; ticks++ {
		tickCart(t, w, now, 1)
		if at := w.Actors["ruth"].Pos; on[at] {
			t.Fatalf("she walks through the cart at %v", at)
		}
	}
	if ticks > 22+walkRoundCart {
		t.Errorf("%d ticks for 22 tiles and a cart", ticks)
	}

	lane := cartVillage(t, narrowRoad, carter("ruth", 4, 3))
	putCart(t, lane, "stands", CartKindOx, 18, 3, "east", now)
	mustRun(t, lane, MoveActor("ruth", NewPositionDestination(cartTile(30, 3)), true, now))
	tickCart(t, lane, now, 60)
	if at := lane.Actors["ruth"].Pos; at != cartTile(30, 3) {
		t.Errorf("a cart in the only way shuts her in at %v", at)
	}
}

func TestCartIsTakenByItsOwnersPeople(t *testing.T) {
	now := time.Now()
	ned, hand, amos := carter("ned", 5, 4), carter("hand", 6, 4), carter("amos", 7, 4)
	ned.WorkStructureID, hand.WorkStructureID, amos.WorkStructureID = "mill", "mill", "inn"
	for id, want := range map[ActorID]error{"ned": nil, "hand": nil, "amos": ErrCartNotTheirs} {
		w := cartVillage(t, straightRoad, ned, hand, amos)
		for _, a := range w.Actors {
			a.MoveIntent = nil
		}
		w.Actors["ned"].Pos, w.Actors["hand"].Pos, w.Actors["amos"].Pos = cartTile(5, 4), cartTile(6, 4), cartTile(7, 4)
		mustRun(t, w, PlaceCart(Cart{ID: "a", Kind: CartKindHorse, Owner: "ned", At: cartTile(5, 2), Facing: "east"}, now))
		if _, err := driveCartToBlock(w, id, "a", cartTile(20, 2), "", now); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", id, err, want)
		}
	}
}

func TestCartLoads(t *testing.T) {
	for _, tc := range []struct {
		kind CartKind
		load CartLoad
		want bool
	}{
		{CartKindOx, CartLoad{"wood": 3, "boards": 2}, true},
		{CartKindOx, CartLoad{"wood": 4}, false},
		{CartKindOx, CartLoad{"keg": 1}, false},
		{CartKindHorse, CartLoad{"keg": 1, "basket": 3}, true},
		{CartKindHorse, CartLoad{"keg": 2, "basket": 3}, false},
		{CartKindHorse, CartLoad{"keg": 0}, false},
		{CartKindHorse, nil, true},
	} {
		if got := cartBuilds[tc.kind].carries(tc.load); got != tc.want {
			t.Errorf("%s with %v: %v", tc.kind, tc.load, got)
		}
	}
}

// The team is tied up beside the post and looks at it, from whichever side it came.
func TestCartAtAHitchingPost(t *testing.T) {
	now := time.Now()
	for _, from := range []int{4, 24} {
		w := cartVillage(t, straightRoad, carter("ned", from, 4))
		w.Assets["post"] = &Asset{ID: "post", Name: HitchingPostAsset, Category: "prop"}
		post := putCartObject(w, "post", cartTile(15, 5))
		facing := map[int]string{4: "east", 24: "west"}[from]
		putCart(t, w, "a", CartKindHorse, from, 2, facing, now)
		mustRun(t, w, DriveCartToObject("ned", "a", post, now))
		tickApart(t, w, now, 100)
		c := w.Environment.Carts["a"]
		if _, ok := stopsAtPost(cartTile(15, 5))[c.At]; !ok || c.Post != post {
			t.Errorf("from %d: it stands at %v, tied to %q", from, c.At, c.Post)
		}
		if want := map[bool]string{true: "east", false: "west"}[c.At.X < cartTile(15, 0).X]; c.Facing != want {
			t.Errorf("from %d: at %v it faces %s", from, c.At, c.Facing)
		}
		w.Actors["ned"].Pos = c.At
		mustRun(t, w, DriveCart("ned", "a", cartTile(from, 0), now))
		if got := w.Environment.Carts["a"].Post; got != "" {
			t.Errorf("on the road and still tied to %q", got)
		}
	}
}

// The only way leads the team past a cart that stands, but the body behind it would go
// over it in the turn. Then there is no way, however much a bush in its place would do.
func TestCartNeverBrushesOneThatStands(t *testing.T) {
	now := time.Now()
	const bend = `
~~~~~~~~~~~~~~~~~~~~~~~~~~
~~~~~~~~~~~~~~~~~~~~~~~~~~
~~##################~~~~~~
~~##################~~~~~~
~~~~~~~~~~~~~~#####~~~~~~~
~~~~~~~~~~~~~~#####~~~~~~~
~~~~~~~~~~~~~~#####~~~~~~~
~~~~~~~~~~~~~~#####~~~~~~~
~~~~~~~~~~~~~~#####~~~~~~~
~~~~~~~~~~~~~~#####~~~~~~~
~~~~~~~~~~~~~~#####~~~~~~~
~~~~~~~~~~~~~~#####~~~~~~~
`
	setUp := func() (*World, *Cart) {
		w := cartVillage(t, bend, carter("ned", 8, 3))
		putCart(t, w, "a", CartKindOx, 8, 2, "east", now)
		return w, w.Environment.Carts["a"]
	}
	goals := map[GridPoint]int{cartTile(17, 9): 0}
	w, c := setUp()
	free, err := newCartGround(w, "a", nil)
	if err != nil {
		t.Fatal(err)
	}
	way, _ := free.way(c.At, c.heading(), rigOf(w, c), goals)
	if way == nil {
		t.Fatal("no way round the bend at all; the test shows nothing")
	}
	// Every tile that only the body comes over, one at a time under another cart.
	block := map[GridPoint]bool{}
	for _, p := range way {
		for _, tile := range cartBlockTiles(p) {
			block[tile] = true
		}
	}
	tried := 0
	for tile := range cartGoesOver(w, c, way) {
		if block[tile] || free.isBlocked(tile.X, tile.Y) || cartStandsOn(w, c)[tile] {
			continue
		}
		tried++
		ground, _ := newCartGround(w, "a", nil)
		ground.block(tile.X, tile.Y)
		ground.carts = map[GridPoint]bool{tile: true}
		if got, touched := ground.way(c.At, c.heading(), rigOf(w, c), goals); got != nil {
			for _, p := range touched {
				if p == tile {
					t.Errorf("a way over the cart at %v is taken", tile)
				}
			}
			if slices.Contains(ground.touchedOn(got, rigOf(w, c)), tile) {
				t.Errorf("the body goes over the cart at %v and nobody says so", tile)
			}
		}
	}
	if tried == 0 {
		t.Fatal("the body never leaves the team's blocks; the test shows nothing")
	}
}

// Whatever ways a trip takes for other carts, it ends: what they have cost it is counted
// over all of them.
func TestCartTrafficIsCountedOverTheWholeTrip(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, narrowRoad, carter("amos", 5, 5), carter("ned", 28, 5))
	putCart(t, w, "a", CartKindOx, 5, 3, "east", now)
	putCart(t, w, "b", CartKindHorse, 28, 3, "west", now)
	for _, one := range []struct {
		who ActorID
		id  CartID
		to  GridPoint
	}{{"amos", "a", cartTile(32, 6)}, {"ned", "b", cartTile(5, 0)}} {
		if _, err := driveCartToBlock(w, one.who, one.id, one.to, "", now); err != nil {
			t.Fatal(err)
		}
	}
	seen := cartTraffic{}
	for range 400 {
		tickCart(t, w, now, 1)
		trip := w.stateOf("b").trip
		if trip == nil {
			break
		}
		if trip.traffic.gaveWay < seen.gaveWay || trip.traffic.turned < seen.turned || trip.traffic.held < seen.held {
			t.Fatalf("forgotten on a new way: %+v after %+v", trip.traffic, seen)
		}
		seen = trip.traffic
	}
	if seen.gaveWay != 1 || seen.held == 0 {
		t.Fatalf("%+v: it never gave way; the test shows nothing", seen)
	}

	// One who has used it all up stops where he is.
	putCart(t, w, "b", CartKindHorse, 28, 3, "west", now)
	w.Actors["ned"].Pos, w.Actors["amos"].Pos = cartTile(28, 5), cartTile(5, 5)
	putCart(t, w, "a", CartKindOx, 5, 3, "east", now)
	if _, err := driveCartToBlock(w, "ned", "b", cartTile(5, 0), "", now); err != nil {
		t.Fatal(err)
	}
	if _, err := driveCartToBlock(w, "amos", "a", cartTile(32, 6), "", now); err != nil {
		t.Fatal(err)
	}
	w.stateOf("b").trip.traffic = cartTraffic{turned: cartTurnsForCarts, gaveWay: cartGivesWayMost, held: cartHoldsInAll - 3}
	w.stateOf("a").trip.traffic = w.stateOf("b").trip.traffic
	e := watchCart(w)
	tickCart(t, w, now, 200)
	if e.stopped == 0 {
		t.Error("nobody stopped, though both had waited long enough")
	}
	if meet(cartStandsOn(w, w.Environment.Carts["a"]), cartStandsOn(w, w.Environment.Carts["b"])) {
		t.Error("they stand in each other")
	}
}

// After a restart a cart stands on the ground it stood on, also when it was swung out.
func TestCartStandsAsBeforeAfterARestart(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, cornerRoad, carter("ned", 5, 4))
	putCart(t, w, "a", CartKindOx, 5, 1, "east", now)
	mustRun(t, w, DriveCart("ned", "a", cartTile(13, 11), now))
	swung, full := false, false
	for range 60 {
		tickCart(t, w, now, 1)
		c := w.Environment.Carts["a"]
		was := cartStandsOn(w, c)
		again := *c
		again.CameOver(c.Trail())
		w2 := cartVillage(t, cornerRoad)
		w2.Environment.Carts = map[CartID]*Cart{"a": &again}
		now, straight := cartStandsOn(w2, &again), tileSet(tilesOfBlock(c.At))
		newCartRig(cartBuilds[c.Kind], c.At, c.heading()).touches(cartFullGround(StartArea()), straight)
		swung = swung || !maps.Equal(was, straight)
		full = full || len(c.Trail()) == cartTrail && !maps.Equal(was, straight)
		if !maps.Equal(was, now) {
			t.Errorf("at %v it stood on %v, and after the restart on %v", c.At, was, now)
		}
	}
	if !full {
		t.Error("it was never swung out with a full trail; the test shows less than it says")
	}
	if !swung {
		t.Error("it was straight all the time; the test shows nothing")
	}
}

func TestCartKeepsItsKind(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad)
	putCart(t, w, "a", CartKindOx, 9, 2, "east", now)
	if _, err := PlaceCart(Cart{ID: "a", Kind: CartKindHorse, At: cartTile(15, 2), Facing: "east"}, now).Fn(w); !errors.Is(err, ErrCartKind) {
		t.Errorf("an ox cart made into a horse cart: %v", err)
	}
	mustRun(t, w, PlaceCart(Cart{ID: "a", At: cartTile(15, 2), Facing: "west"}, now))
	if c := w.Environment.Carts["a"]; c.Kind != CartKindOx || c.At != cartTile(15, 2) {
		t.Errorf("put elsewhere: %+v", c)
	}
}

// The engine stops while two carts are on a bridge as wide as one of them, and goes on:
// both get there. The one whose turn comes second is no cart that stands.
func TestTwoCartsGoOnAfterARestart(t *testing.T) {
	now := time.Now()
	const bridge = `
...............~~~~~~~~~~~~~~...............
...............~~~~~~~~~~~~~~...............
...............~~~~~~~~~~~~~~...............
############################################
############################################
...............~~~~~~~~~~~~~~...............
...............~~~~~~~~~~~~~~...............
...............~~~~~~~~~~~~~~...............
`
	for _, tc := range []struct {
		name   string
		x      int
		facing string
		to     GridPoint
	}{{"one behind the other", 16, "east", cartTile(42, 0)}, {"head-on", 36, "west", cartTile(5, 0)}} {
		for at := 1; at < 50; at += 6 {
			t.Run(fmt.Sprintf("%s, after %d ticks", tc.name, at), func(t *testing.T) {
				w := cartVillage(t, bridge, carter("amos", 7, 5), carter("ned", tc.x, 4))
				putCart(t, w, "a", CartKindOx, 7, 3, "east", now)
				putCart(t, w, "b", CartKindHorse, tc.x, 3, tc.facing, now)
				if _, err := driveCartToBlock(w, "ned", "b", tc.to, "", now); err != nil {
					t.Fatal(err)
				}
				if _, err := driveCartToBlock(w, "amos", "a", cartTile(42, 6), "", now); err != nil {
					t.Fatal(err)
				}
				e := watchCart(w)
				tickCart(t, w, now, at)
				for _, a := range w.Actors {
					if a.MoveIntent != nil {
						dest := cloneMoveDestination(a.MoveIntent.Destination)
						a.ResumeDestination, a.MoveIntent = &dest, nil
					}
				}
				carts := map[CartID]*Cart{}
				for id, c := range w.Environment.Carts {
					saved := *c
					saved.Driver = ""
					carts[id] = &saved
				}
				w.Environment.Carts, w.cartStates = carts, nil
				if res := mustRun(t, w, ResumeCheckpointedWalks(now)).(ResumeWalksResult); res.Dropped != 0 {
					t.Errorf("%d trips lost at the restart", res.Dropped)
				}
				tickApart(t, w, now, 600)
				if e.arrived != 2 || e.stopped != 0 {
					t.Errorf("%d arrivals and %d stops", e.arrived, e.stopped)
				}
			})
		}
	}
}

// One whose driver went to bed is left standing, and is in the way of the other again.
func TestCartOfASleeperStandsAfterARestart(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, carter("ned", 9, 4), carter("amos", 3, 4))
	putCart(t, w, "a", CartKindOx, 9, 2, "east", now)
	to := cartTile(25, 2)
	w.Actors["ned"].ResumeDestination = &MoveDestination{Kind: MoveDestinationCart, CartID: "a", Position: &to}
	ground, _ := newCartGround(w, "", nil)
	if len(ground.carts) != 0 {
		t.Error("it stands in the way although he is about to go on with it")
	}
	w.Actors["ned"].State = StateSleeping
	mustRun(t, w, ResumeCheckpointedWalks(now))
	if ground, _ = newCartGround(w, "", nil); len(ground.carts) == 0 {
		t.Error("he sleeps, and his cart is not in anybody's way")
	}
}
