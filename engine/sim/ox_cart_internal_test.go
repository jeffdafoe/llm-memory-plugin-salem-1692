package sim

import (
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ox_cart_internal_test.go — LLM-1578. The village is drawn as text: '#' road, '.'
// grass, '~' water, 'H' a building's wall, 'c' a crate on the road and 'l' a lamp on
// the grass (neither of them stops people). Tile (0,0) of the picture is cartTestAt.

var cartTestAt = GridPoint{X: 100, Y: 100}

func cartTile(x, y int) GridPoint { return GridPoint{X: cartTestAt.X + x, Y: cartTestAt.Y + y} }

func cartVillage(t *testing.T, picture string, people ...*Actor) *World {
	t.Helper()
	w := &World{
		Terrain: &Terrain{Data: make([]byte, MapW*MapH)}, Structures: map[StructureID]*Structure{}, Actors: map[ActorID]*Actor{},
		Assets: map[AssetID]*Asset{
			"wall":  {ID: "wall", Category: "structure", IsObstacle: true},
			"crate": {ID: "crate", Category: "prop"},
			"tree":  {ID: "tree", Category: "tree", IsObstacle: true},
			"fern":  {ID: "fern", Category: "nature"},
		},
		VillageObjects: map[VillageObjectID]*VillageObject{},
	}
	for i := range w.Terrain.Data {
		w.Terrain.Data[i] = TerrainDeepWater // nothing leads round the picture
	}
	for y, line := range strings.Split(strings.Trim(picture, "\n"), "\n") {
		for x, ch := range strings.TrimSpace(line) {
			p := cartTile(x, y)
			land := map[rune]byte{'#': TerrainDirt, 'c': TerrainDirt, '.': TerrainLightGrass, 'H': TerrainLightGrass, 'l': TerrainLightGrass, '~': TerrainDeepWater}[ch]
			w.Terrain.Data[p.Y*MapW+p.X] = land
			if asset := map[rune]AssetID{'c': "crate", 'l': "crate", 'H': "wall"}[ch]; asset != "" {
				putCartObject(w, asset, p)
			}
		}
	}
	for _, a := range people {
		w.Actors[a.ID] = a
	}
	return w
}

func putCartObject(w *World, asset AssetID, p GridPoint) VillageObjectID {
	id := VillageObjectID(string(asset) + strconv.Itoa(p.X) + "," + strconv.Itoa(p.Y))
	w.VillageObjects[id] = &VillageObject{ID: id, AssetID: asset, Pos: p.Center()}
	return id
}

// A road east, then a corner south, with a crate on the road and lamps in both
// corners of the grass beside the turn.
const cornerRoad = `
....................
####################
####################
########c###########
####################
.............l####l.
..............####..
..............####..
..............####..
..............####..
..............####..
..............####..
..............####..
`

func driver(x, y int) *Actor {
	return &Actor{ID: "amos", DisplayName: "Amos", Kind: KindNPCStateful, Pos: cartTile(x, y)}
}

func mustRun(t *testing.T, w *World, c Command) any {
	t.Helper()
	out, err := c.Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOxCartWayKeepsClearOfThings(t *testing.T) {
	w := cartVillage(t, cornerRoad)
	ground, err := newCartGround(w, nil)
	if err != nil {
		t.Fatal(err)
	}
	from, to := cartTile(5, 2), cartTile(15, 11)
	way, touched := ground.way(from, 0, map[GridPoint]int{to: 0})
	if way == nil || len(touched) > 0 {
		t.Fatalf("way %v, touching %v", way, touched)
	}
	if way[0] != from || way[len(way)-1] != to {
		t.Errorf("the way goes from %v to %v", way[0], way[len(way)-1])
	}
	turns := 0
	for i := 1; i < len(way); i++ {
		if cartHeadingOf(way[i-1], way[i]) == cartAnyway {
			t.Fatalf("no step from %v to %v", way[i-1], way[i])
		}
		if i > 1 && cartHeadingOf(way[i-2], way[i-1]) != cartHeadingOf(way[i-1], way[i]) {
			turns++
		}
	}
	if turns > 3 {
		t.Errorf("%d turns round one crate and one corner: %v", turns, way)
	}
	// The straight line between the same places, as somebody might draw it, does go
	// over the crate: the check sees it.
	var straight []GridPoint
	for x := 5; x <= 15; x++ {
		straight = append(straight, cartTile(x, 2))
	}
	if got := ground.touchedOn(straight, 0); len(got) != 1 || got[0] != cartTile(8, 3) {
		t.Errorf("the straight line touches %v, want the crate", got)
	}
}

// Cutting a corner beside a lamp: the block's tiles are free, but the cart swings
// over the lamp behind the oxen.
func TestOxCartSwingsWideInATurn(t *testing.T) {
	w := cartVillage(t, cornerRoad)
	ground, _ := newCartGround(w, nil)
	var tight []GridPoint
	for x := 5; x <= 14; x++ {
		tight = append(tight, cartTile(x, 4-1))
	}
	tight[3], tight[4] = cartTile(8, 3), cartTile(9, 3)
	for y := 4; y <= 10; y++ {
		tight = append(tight, cartTile(14, y))
	}
	for _, p := range tight[5:] {
		if !ground.fits(p) {
			t.Fatalf("the block does not fit at %v; the test means to show more than that", p)
		}
	}
	lamp := cartTile(13, 5)
	for _, p := range ground.touchedOn(tight, 0) {
		if p == lamp {
			return
		}
	}
	t.Errorf("nothing seen at the lamp %v", lamp)
}

func TestOxCartNeverGoesStraightBack(t *testing.T) {
	w := cartVillage(t, strings.Repeat("..............................\n", 14))
	ground, _ := newCartGround(w, nil)
	way, touched := ground.way(cartTile(15, 6), 0, map[GridPoint]int{cartTile(4, 6): 0}) // facing east, bound west
	if way == nil || len(touched) > 0 {
		t.Fatalf("way %v touching %v", way, touched)
	}
	if h := cartHeadingOf(way[0], way[1]); h == 2 {
		t.Error("the first step is backwards, into its own cart")
	}
}

func TestOxCartStopsByTheDoorNotInIt(t *testing.T) {
	w := cartVillage(t, `
......HHHHH.........
......HHHHH.........
....................
....................
####################
####################
####################
....................
`)
	ground, _ := newCartGround(w, nil)
	grid, _ := buildWalkGrid(w)
	step := cartTile(8, 2)
	stops := ground.stopsNear(grid, step)
	way, _ := ground.way(cartTile(1, 5), 0, stops)
	if way == nil {
		t.Fatal("no way")
	}
	end := way[len(way)-1]
	if cartBlockIsAt(end, step) {
		t.Errorf("it stands at the door's step: %v", end)
	}
	if end.Y != cartTestAt.Y+4 || end.Chebyshev(step) > 3 {
		t.Errorf("it stands at %v, want on the near side of the road by the door %v", end, step)
	}
}

// It goes as a client draws it: twice as slowly as people, and by the client's own
// numbers.
func TestOxCartMatchesTheClient(t *testing.T) {
	number := func(file, name string) float64 {
		src, err := os.ReadFile("../../client/scripts/" + file)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`(?m)^const ` + name + ` := ([0-9.]+)`).FindSubmatch(src)
		if m == nil {
			t.Fatalf("no %s in %s", name, file)
		}
		v, _ := strconv.ParseFloat(string(m[1]), 64)
		return v
	}
	if got := number("ox_cart.gd", "ROUNDING"); got != oxCartRounding {
		t.Errorf("client ROUNDING %v, engine %v", got, oxCartRounding)
	}
	if got := number("ox_cart.gd", "REACH"); got != oxCartReach {
		t.Errorf("client REACH %v, engine %v", got, oxCartReach)
	}
	if got := number("world.gd", "OX_CART_PACE"); got*OxCartStepDivisor != 1 {
		t.Errorf("client OX_CART_PACE %v, engine a step every %d ticks", got, OxCartStepDivisor)
	}
}

type cartEvents struct {
	started, arrived, stopped int
	moved                     []GridPoint
	carts                     []*OxCart
	last                      *ActorArrived
}

func watchCart(w *World) *cartEvents {
	e := &cartEvents{}
	w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
		switch ev := evt.(type) {
		case *ActorMoveStarted:
			e.started++
		case *ActorMoved:
			e.moved = append(e.moved, ev.ToPosition)
		case *ActorArrived:
			e.arrived++
			e.last = ev
		case *ActorMoveStopped:
			e.stopped++
		case *OxCartChanged:
			e.carts = append(e.carts, ev.Cart)
		}
	}))
	return e
}

func tickCart(t *testing.T, w *World, now time.Time, n int) {
	t.Helper()
	for range n {
		mustRun(t, w, EvaluateLocomotion(now))
	}
}

const straightRoad = `
..............................
..............................
##############################
##############################
##############################
..............................
..............................
`

func TestOxCartTrip(t *testing.T) {
	now := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)
	w := cartVillage(t, straightRoad, driver(5, 5))
	e := watchCart(w)
	mustRun(t, w, PlaceOxCart(cartTile(5, 2), "east", now))
	mustRun(t, w, LoadOxCart(3, 1, now))
	trip := mustRun(t, w, DriveOxCart("amos", cartTile(20, 0), now)).(OxCartTrip)
	if trip.Touches != 0 || trip.Tiles < 10 {
		t.Fatalf("trip %+v", trip)
	}
	amos := w.Actors["amos"]
	if !LeadsOxCart(w, "amos") || amos.Pos != w.Environment.OxCart.At || !RouteInFlight(w, "amos") {
		t.Fatalf("he does not lead it: %+v, he at %v", w.Environment.OxCart, amos.Pos)
	}
	// Nobody sends him off meanwhile, and nobody else takes the cart.
	if _, err := MoveActor("amos", NewPositionDestination(cartTile(2, 5)), true, now).Fn(w); !errors.Is(err, ErrLeadsOxCart) {
		t.Errorf("sent away from the oxen: %v", err)
	}
	if _, err := PlaceOxCart(cartTile(9, 2), "east", now).Fn(w); !errors.Is(err, ErrOxCartOut) {
		t.Errorf("placed anew while it is out: %v", err)
	}
	if _, err := DriveOxCart("amos", cartTile(2, 0), now).Fn(w); !errors.Is(err, ErrOxCartOut) {
		t.Errorf("taken twice: %v", err)
	}
	tickCart(t, w, now, 2*4)
	if len(e.moved) != 4 {
		t.Errorf("%d tiles in 8 ticks, want 4: half a walker's pace", len(e.moved))
	}
	tickCart(t, w, now, 2*trip.Tiles)
	cart := w.Environment.OxCart
	if cart.Driver != "" || cart.At != trip.Stop || cart.Wood != 3 || cart.Boards != 1 || cart.Facing != "east" {
		t.Errorf("the cart at the end: %+v, want it at %v", cart, trip.Stop)
	}
	if e.started != 1 || e.arrived != 1 || e.stopped != 0 || amos.MoveIntent != nil {
		t.Errorf("events %+v", e)
	}
	// He is on their left, north of a team that faces east, and off their block.
	if want := (GridPoint{X: cart.At.X, Y: cart.At.Y - 1}); amos.Pos != want || e.last.FinalPosition != want {
		t.Errorf("he stands at %v and arrived at %v, want %v", amos.Pos, e.last.FinalPosition, want)
	}
	if got := e.carts[len(e.carts)-1]; got != cart {
		t.Errorf("the last cart told of is %+v", got)
	}
}

func TestOxCartIsTakenOnlyByAFreeManBesideIt(t *testing.T) {
	now := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	for name, tc := range map[string]struct {
		change func(*Actor)
		want   error
	}{
		"far away":     {func(a *Actor) { a.Pos = cartTile(20, 5) }, ErrOxCartTooFar},
		"asleep":       {func(a *Actor) { a.SleepingUntil = &later }, ErrCannotDriveNow},
		"at a job":     {func(a *Actor) { a.State = StateLaboring }, ErrCannotDriveNow},
		"at his meal":  {func(a *Actor) { a.SourceActivity = &SourceActivity{} }, ErrCannotDriveNow},
		"in the house": {func(a *Actor) { a.InsideStructureID = "inn" }, ErrCannotDriveNow},
		"a player":     {func(a *Actor) { a.Kind = KindPC }, ErrCannotDriveNow},
	} {
		a := driver(5, 5)
		tc.change(a)
		w := cartVillage(t, straightRoad, a)
		mustRun(t, w, PlaceOxCart(cartTile(5, 2), "east", now))
		if _, err := DriveOxCart("amos", cartTile(20, 0), now).Fn(w); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
		if a.MoveIntent != nil || w.Environment.OxCart.Driver != "" {
			t.Errorf("%s: refused, but the cart is on its way", name)
		}
	}
}

func TestOxCartPlacedOnlyWhereItFits(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, cornerRoad)
	for name, tc := range map[string]struct {
		x, y   int
		facing string
		want   error
	}{
		"on the road":                     {12, 1, "east", nil},
		"on a crate":                      {8, 2, "east", ErrOxCartNoRoom},
		"the cart behind it over a lamp":  {15, 6, "south", nil},
		"the cart behind it in the crate": {10, 2, "east", ErrOxCartNoRoom},
		"no such way":                     {12, 1, "up", ErrOxCartFacing},
	} {
		if _, err := PlaceOxCart(cartTile(tc.x, tc.y), tc.facing, now).Fn(w); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

func TestOxCartGoesRoundSomebodyStanding(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	e := watchCart(w)
	mustRun(t, w, PlaceOxCart(cartTile(5, 2), "east", now))
	trip := mustRun(t, w, DriveOxCart("amos", cartTile(24, 0), now)).(OxCartTrip)
	// She comes to stand in the road when it is under way.
	ruth := &Actor{ID: "ruth", Kind: KindNPCStateful, Pos: cartTile(13, 2)}
	w.Actors["ruth"] = ruth
	way := w.Actors["amos"].MoveIntent.Path
	ruth.Pos = way[len(way)/2]
	tickCart(t, w, now, 3*trip.Tiles)
	for _, p := range e.moved {
		for _, tile := range cartBlockTiles(p) {
			if tile == ruth.Pos {
				t.Fatalf("the oxen went over her at %v: %v", ruth.Pos, e.moved)
			}
		}
	}
	if e.started != 2 || e.arrived != 1 {
		t.Errorf("%d ways and %d arrivals, want a second way round her, and one arrival", e.started, e.arrived)
	}
}

// A lane with no room beside it: it waits for her, and at last goes past, so that a
// sleeper in the road never holds it for good.
func TestOxCartWaitsThenPasses(t *testing.T) {
	now := time.Now()
	lane := `
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
##############################
##############################
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
`
	w := cartVillage(t, lane, driver(6, 1))
	e := watchCart(w)
	mustRun(t, w, PlaceOxCart(cartTile(5, 1), "east", now))
	mustRun(t, w, DriveOxCart("amos", cartTile(26, 1), now))
	w.Actors["ruth"] = &Actor{ID: "ruth", Kind: KindNPCStateful, Pos: cartTile(12, 2)}
	tickCart(t, w, now, 2*8)
	held := len(e.moved)
	at := w.Environment.OxCart.At
	if at.X+2 > cartTile(12, 0).X {
		t.Fatalf("it did not wait: at %v", at)
	}
	tickCart(t, w, now, 2)
	if len(e.moved) != held {
		t.Error("it moved while it should wait")
	}
	tickCart(t, w, now, 2*(oxCartPatience+30))
	if e.arrived != 1 {
		t.Errorf("held for good at %v", w.Environment.OxCart.At)
	}
}

func TestOxCartAndATreeAcrossTheRoad(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	e := watchCart(w)
	mustRun(t, w, PlaceOxCart(cartTile(5, 2), "east", now))
	trip := mustRun(t, w, DriveOxCart("amos", cartTile(24, 0), now)).(OxCartTrip)
	tickCart(t, w, now, 4)
	putCartObject(w, "tree", cartTile(15, 3))
	tickCart(t, w, now, 3*trip.Tiles)
	if e.arrived != 1 || e.stopped != 0 {
		t.Fatalf("a tree with grass beside it: %d arrivals, %d stops", e.arrived, e.stopped)
	}

	w = cartVillage(t, straightRoad, driver(5, 5))
	e = watchCart(w)
	mustRun(t, w, PlaceOxCart(cartTile(5, 2), "east", now))
	mustRun(t, w, DriveOxCart("amos", cartTile(24, 0), now))
	for y := range 7 {
		putCartObject(w, "tree", cartTile(15, y))
	}
	tickCart(t, w, now, 200)
	amos, cart := w.Actors["amos"], w.Environment.OxCart
	if e.stopped != 1 || e.arrived != 0 || amos.MoveIntent != nil || cart.Driver != "" {
		t.Fatalf("shut in: %d stops, %d arrivals, cart %+v", e.stopped, e.arrived, cart)
	}
	if amos.Pos == cart.At || cart.At.X >= cartTile(15, 0).X {
		t.Errorf("he stands at %v, the cart at %v", amos.Pos, cart.At)
	}
}

func TestOxCartLeftWhenItsDriverIsTaken(t *testing.T) {
	now := time.Now()
	for name, take := range map[string]func(*testing.T, *World){
		"stopped": func(t *testing.T, w *World) { mustRun(t, w, StopMove("amos", now)) },
		"moved":   func(t *testing.T, w *World) { mustRun(t, w, SetActorPosition("amos", cartTile(2, 6), now)) },
		"gone":    func(_ *testing.T, w *World) { delete(w.Actors, "amos") },
	} {
		w := cartVillage(t, straightRoad, driver(5, 5))
		mustRun(t, w, PlaceOxCart(cartTile(5, 2), "east", now))
		mustRun(t, w, DriveOxCart("amos", cartTile(24, 0), now))
		tickCart(t, w, now, 6)
		at := w.Environment.OxCart.At
		take(t, w)
		tickCart(t, w, now, 6)
		if c := w.Environment.OxCart; c.Driver != "" || c.At != at {
			t.Errorf("%s: the cart is %+v, want it standing at %v", name, c, at)
		}
		if a := w.Actors["amos"]; a != nil && a.Pos == at {
			t.Errorf("%s: he stands under the oxen", name)
		}
	}
}

// The engine stops in the middle of a trip. What is saved is the cart without its
// driver, and his own walk.
func TestOxCartGoesOnAfterARestart(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, cornerRoad, driver(5, 4))
	mustRun(t, w, PlaceOxCart(cartTile(5, 1), "east", now))
	mustRun(t, w, LoadOxCart(2, 0, now))
	trip := mustRun(t, w, DriveOxCart("amos", cartTile(13, 11), now)).(OxCartTrip)
	tickCart(t, w, now, 9)

	saved, dest := *w.Environment.OxCart, cloneMoveDestination(w.Actors["amos"].MoveIntent.Destination)
	saved.Driver = ""
	again := cartVillage(t, cornerRoad, &Actor{ID: "amos", Kind: KindNPCStateful, Pos: w.Actors["amos"].Pos, ResumeDestination: &dest})
	again.Environment.OxCart = &saved
	e := watchCart(again)
	if res := mustRun(t, again, ResumeCheckpointedWalks(now)).(ResumeWalksResult); res.Resumed != 1 {
		t.Fatalf("resumed %+v", res)
	}
	tickCart(t, again, now, 3*trip.Tiles)
	if c := again.Environment.OxCart; e.arrived != 1 || c.At != trip.Stop || c.Wood != 2 {
		t.Errorf("after the restart: %d arrivals, cart %+v, want it at %v with its load", e.arrived, c, trip.Stop)
	}
}

// While he leads the oxen nothing but a player's word or the operator's turns him.
func TestOxCartDriverIsNotDisturbed(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	mustRun(t, w, PlaceOxCart(cartTile(5, 2), "east", now))
	amos := w.Actors["amos"]
	idle := []WarrantMeta{{Reason: IdleBackstopWarrantReason{}}}
	amos.Warrants = idle
	if ok, _ := actorCanReactNow(w, amos, now); !ok {
		t.Fatal("standing about, he takes his turn; the test shows nothing otherwise")
	}
	mustRun(t, w, DriveOxCart("amos", cartTile(24, 0), now))
	amos.Warrants = idle
	if ok, _ := actorCanReactNow(w, amos, now); ok {
		t.Error("he takes a turn on the road with the oxen")
	}
	amos.Warrants = append(idle, WarrantMeta{Reason: AdminDirectiveWarrantReason{}})
	if ok, _ := actorCanReactNow(w, amos, now); !ok {
		t.Error("the operator cannot reach him")
	}
}
