package sim

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// cart_internal_test.go — LLM-1578, the ox cart's behaviour. The village is drawn as text: '#' road, '.'
// grass, '~' water, 'H' a building's wall, 'c' a crate on the road and 'l' a lamp on
// the grass (neither of them stops people). Tile (0,0) of the picture is cartTestAt.

var cartTestAt = GridPoint{X: 0, Y: -36}

func cartTile(x, y int) GridPoint { return GridPoint{X: cartTestAt.X + x, Y: cartTestAt.Y + y} }

func cartVillage(t *testing.T, picture string, people ...*Actor) *World {
	t.Helper()
	w := &World{
		Terrain: &Terrain{Area: StartArea(), Data: make([]byte, StartMapW*StartMapH)}, Structures: map[StructureID]*Structure{}, Actors: map[ActorID]*Actor{},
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
			w.Terrain.Data[StartArea().Index(p.X, p.Y)] = land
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
	ground, err := newCartGround(w, "c", nil)
	if err != nil {
		t.Fatal(err)
	}
	from, to := cartTile(5, 2), cartTile(15, 11)
	way, touched := ground.way(from, 0, newCartRig(cartBuilds[CartKindOx], from, 0), map[GridPoint]int{to: 0})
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
	if got := ground.touchedOn(straight, newCartRig(cartBuilds[CartKindOx], straight[0], 0)); len(got) != 1 || got[0] != cartTile(8, 3) {
		t.Errorf("the straight line touches %v, want the crate", got)
	}
}

// Cutting a corner beside a lamp: the block's tiles are free, but the cart swings
// over the lamp behind the oxen.
func TestOxCartSwingsWideInATurn(t *testing.T) {
	w := cartVillage(t, cornerRoad)
	ground, _ := newCartGround(w, "c", nil)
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
	for _, p := range ground.touchedOn(tight, newCartRig(cartBuilds[CartKindOx], tight[0], 0)) {
		if p == lamp {
			return
		}
	}
	t.Errorf("nothing seen at the lamp %v", lamp)
}

func TestOxCartNeverGoesStraightBack(t *testing.T) {
	w := cartVillage(t, strings.Repeat("..............................\n", 14))
	ground, _ := newCartGround(w, "c", nil)
	way, touched := ground.way(cartTile(15, 6), 0, newCartRig(cartBuilds[CartKindOx], cartTile(15, 6), 0), map[GridPoint]int{cartTile(4, 6): 0}) // facing east, bound west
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
	ground, _ := newCartGround(w, "c", nil)
	grid, _ := buildWalkGrid(w)
	step := cartTile(8, 2)
	stops := ground.stopsNear(grid, step)
	way, _ := ground.way(cartTile(1, 5), 0, newCartRig(cartBuilds[CartKindOx], cartTile(1, 5), 0), stops)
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

// Each kind goes as a client draws it, by the client's own numbers.
func TestCartsMatchTheClient(t *testing.T) {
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
	for kind, of := range map[CartKind][2]string{CartKindOx: {"ox_cart.gd", "PACE_OX"}, CartKindHorse: {"horse_cart.gd", "PACE_HORSE"}, CartKindPack: {"pack_horse.gd", "PACE_HORSE"}} {
		build := cartBuilds[kind]
		if got := number("drawn_cart.gd", "ROUNDING"); got != build.rounding {
			t.Errorf("client ROUNDING %v, engine %v for %s", got, build.rounding, kind)
		}
		if got := number(of[0], "REACH"); got != build.reach {
			t.Errorf("client REACH %v in %s, engine %v", got, of[0], build.reach)
		}
		if got := number("village_cart.gd", of[1]); got*float64(build.stepDivisor) != 1 {
			t.Errorf("client %s %v, engine a step every %d ticks", of[1], got, build.stepDivisor)
		}
	}
}

type cartEvents struct {
	started, arrived, stopped int
	moved                     []GridPoint
	carts                     []*Cart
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
		case *CartChanged:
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
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	mustRun(t, w, LoadCart("c", CartLoad{"wood": 3, "boards": 1}, now))
	trip := mustRun(t, w, DriveCart("amos", "c", cartTile(20, 0), now)).(CartTrip)
	if trip.Touches != 0 || trip.Tiles < 10 {
		t.Fatalf("trip %+v", trip)
	}
	amos := w.Actors["amos"]
	if !LeadsCart(w, "amos") || amos.Pos != w.Environment.Carts["c"].At || !RouteInFlight(w, "amos") {
		t.Fatalf("he does not lead it: %+v, he at %v", w.Environment.Carts["c"], amos.Pos)
	}
	// Nobody sends him off meanwhile, and nobody else takes the cart.
	if _, err := MoveActor("amos", NewPositionDestination(cartTile(2, 5)), true, now).Fn(w); !errors.Is(err, ErrLeadsCart) {
		t.Errorf("sent away from the oxen: %v", err)
	}
	if _, err := PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(9, 2), Facing: "east"}, now).Fn(w); !errors.Is(err, ErrCartOut) {
		t.Errorf("placed anew while it is out: %v", err)
	}
	if _, err := DriveCart("amos", "c", cartTile(2, 0), now).Fn(w); !errors.Is(err, ErrCartOut) {
		t.Errorf("taken twice: %v", err)
	}
	tickCart(t, w, now, 2*4)
	if len(e.moved) != 4 {
		t.Errorf("%d tiles in 8 ticks, want 4: half a walker's pace", len(e.moved))
	}
	tickCart(t, w, now, 2*trip.Tiles)
	cart := w.Environment.Carts["c"]
	if cart.Driver != "" || cart.At != trip.Stop || cart.Load["wood"] != 3 || cart.Load["boards"] != 1 || cart.Facing != "east" {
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
		"far away":     {func(a *Actor) { a.Pos = cartTile(20, 5) }, ErrCartTooFar},
		"asleep":       {func(a *Actor) { a.SleepingUntil = &later }, ErrCannotDriveNow},
		"at a job":     {func(a *Actor) { a.State = StateLaboring }, ErrCannotDriveNow},
		"at his meal":  {func(a *Actor) { a.SourceActivity = &SourceActivity{} }, ErrCannotDriveNow},
		"in the house": {func(a *Actor) { a.InsideStructureID = "inn" }, ErrCannotDriveNow},
		"a player":     {func(a *Actor) { a.Kind = KindPC }, ErrCannotDriveNow},
	} {
		a := driver(5, 5)
		tc.change(a)
		w := cartVillage(t, straightRoad, a)
		mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
		if _, err := DriveCart("amos", "c", cartTile(20, 0), now).Fn(w); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
		if a.MoveIntent != nil || w.Environment.Carts["c"].Driver != "" {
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
		"on a crate":                      {8, 2, "east", ErrCartNoRoom},
		"the cart behind it over a lamp":  {15, 6, "south", nil},
		"the cart behind it in the crate": {10, 2, "east", ErrCartNoRoom},
		"no such way":                     {12, 1, "up", ErrCartFacing},
	} {
		if _, err := PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(tc.x, tc.y), Facing: tc.facing}, now).Fn(w); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

func TestOxCartGoesRoundSomebodyStanding(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	e := watchCart(w)
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	trip := mustRun(t, w, DriveCart("amos", "c", cartTile(24, 0), now)).(CartTrip)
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
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 1), Facing: "east"}, now))
	mustRun(t, w, DriveCart("amos", "c", cartTile(26, 1), now))
	w.Actors["ruth"] = &Actor{ID: "ruth", Kind: KindNPCStateful, Pos: cartTile(12, 2)}
	tickCart(t, w, now, 2*8)
	held := len(e.moved)
	at := w.Environment.Carts["c"].At
	if at.X+2 > cartTile(12, 0).X {
		t.Fatalf("it did not wait: at %v", at)
	}
	tickCart(t, w, now, 2)
	if len(e.moved) != held {
		t.Error("it moved while it should wait")
	}
	tickCart(t, w, now, 2*(cartPatience+30))
	if e.arrived != 1 {
		t.Errorf("held for good at %v", w.Environment.Carts["c"].At)
	}
}

func TestOxCartAndATreeAcrossTheRoad(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	e := watchCart(w)
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	trip := mustRun(t, w, DriveCart("amos", "c", cartTile(24, 0), now)).(CartTrip)
	tickCart(t, w, now, 4)
	putCartObject(w, "tree", cartTile(15, 3))
	tickCart(t, w, now, 3*trip.Tiles)
	if e.arrived != 1 || e.stopped != 0 {
		t.Fatalf("a tree with grass beside it: %d arrivals, %d stops", e.arrived, e.stopped)
	}

	w = cartVillage(t, straightRoad, driver(5, 5))
	e = watchCart(w)
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	mustRun(t, w, DriveCart("amos", "c", cartTile(24, 0), now))
	for y := range 7 {
		putCartObject(w, "tree", cartTile(15, y))
	}
	tickCart(t, w, now, 200)
	amos, cart := w.Actors["amos"], w.Environment.Carts["c"]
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
		mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
		mustRun(t, w, DriveCart("amos", "c", cartTile(24, 0), now))
		tickCart(t, w, now, 6)
		at := w.Environment.Carts["c"].At
		take(t, w)
		tickCart(t, w, now, 6)
		if c := w.Environment.Carts["c"]; c.Driver != "" || c.At != at {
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
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 1), Facing: "east"}, now))
	mustRun(t, w, LoadCart("c", CartLoad{"wood": 2}, now))
	trip := mustRun(t, w, DriveCart("amos", "c", cartTile(13, 11), now)).(CartTrip)
	tickCart(t, w, now, 9)

	saved, dest := *w.Environment.Carts["c"], cloneMoveDestination(w.Actors["amos"].MoveIntent.Destination)
	saved.Driver = ""
	again := cartVillage(t, cornerRoad, &Actor{ID: "amos", Kind: KindNPCStateful, Pos: w.Actors["amos"].Pos, ResumeDestination: &dest})
	again.Environment.Carts = map[CartID]*Cart{"c": &saved}
	e := watchCart(again)
	if res := mustRun(t, again, ResumeCheckpointedWalks(now)).(ResumeWalksResult); res.Resumed != 1 {
		t.Fatalf("resumed %+v", res)
	}
	tickCart(t, again, now, 3*trip.Tiles)
	if c := again.Environment.Carts["c"]; e.arrived != 1 || c.At != trip.Stop || c.Load["wood"] != 2 {
		t.Errorf("after the restart: %d arrivals, cart %+v, want it at %v with its load", e.arrived, c, trip.Stop)
	}
}

// While he leads the oxen nothing but a player's word or the operator's turns him.
func TestOxCartDriverIsNotDisturbed(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	amos := w.Actors["amos"]
	idle := []WarrantMeta{{Reason: IdleBackstopWarrantReason{}}}
	amos.Warrants = idle
	if ok, _ := actorCanReactNow(w, amos, now); !ok {
		t.Fatal("standing about, he takes his turn; the test shows nothing otherwise")
	}
	mustRun(t, w, DriveCart("amos", "c", cartTile(24, 0), now))
	amos.Warrants = idle
	if ok, _ := actorCanReactNow(w, amos, now); ok {
		t.Error("he takes a turn on the road with the oxen")
	}
	amos.Warrants = append(idle, WarrantMeta{Reason: AdminDirectiveWarrantReason{}})
	if ok, _ := actorCanReactNow(w, amos, now); !ok {
		t.Error("the operator cannot reach him")
	}
}

// drivenOver drives the steps the engine reported once more, with a rig of its own, and
// lists what the oxen and the cart were over.
func drivenOver(t *testing.T, w *World, from GridPoint, facing string, moved []GridPoint) []GridPoint {
	t.Helper()
	ground, err := newCartGround(w, "c", nil)
	if err != nil {
		t.Fatal(err)
	}
	way := append([]GridPoint{from}, moved...)
	for i := 1; i < len(way); i++ {
		if cartHeadingOf(way[i-1], way[i]) == cartAnyway {
			t.Fatalf("step %d goes from %v to %v", i, way[i-1], way[i])
		}
	}
	return ground.touchedOn(way, newCartRig(cartBuilds[CartKindOx], from, (&Cart{Facing: facing}).heading()))
}

// A way may come over the same block twice, from two sides. Each step is taken.
func TestOxCartWayThatCrossesItself(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, strings.Repeat("####################\n", 14), driver(3, 5))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(4, 6), Facing: "east"}, now))
	mustRun(t, w, DriveCart("amos", "c", cartTile(15, 6), now))
	e := watchCart(w)
	var loop []GridPoint
	for x := 4; x <= 10; x++ {
		loop = append(loop, cartTile(x, 6))
	}
	loop = append(loop, cartTile(10, 5), cartTile(10, 4), cartTile(9, 4), cartTile(8, 4), cartTile(7, 4), cartTile(7, 5), cartTile(7, 6), cartTile(7, 7), cartTile(7, 8))
	startCartWalk(w, w.Actors["amos"], "c", loop, nil, nil, loop[len(loop)-1], "", now)
	tickCart(t, w, now, 2*len(loop)+2)
	if len(e.moved) != len(loop)-1 || e.arrived != 1 {
		t.Fatalf("%d steps and %d arrivals, want %d and 1", len(e.moved), e.arrived, len(loop)-1)
	}
	for i, p := range e.moved {
		if p != loop[i+1] {
			t.Fatalf("step %d to %v, want %v", i, p, loop[i+1])
		}
	}
}

// The cart is told of at every step, before he is told to have arrived: the client goes
// by nothing else.
func TestOxCartTellsEveryStep(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	e := watchCart(w)
	mustRun(t, w, DriveCart("amos", "c", cartTile(20, 0), now))
	tickCart(t, w, now, 60)
	if len(e.carts) != len(e.moved)+2 { // taken, each step, left standing
		t.Fatalf("told of the cart %d times on %d steps", len(e.carts), len(e.moved))
	}
	for i, p := range e.moved {
		if c := e.carts[i+1]; c.At != p || c.Driver != "amos" {
			t.Errorf("step %d to %v was told as %+v", i, p, c)
		}
	}
}

func TestOxCartATreeThatOnlyTheCartWouldHit(t *testing.T) {
	now := time.Now()
	const wide = `
..............................
##############################
##############################
##############################
##############################
...............#####..........
...............#####..........
...............#####..........
...............#####..........
...............#####..........
...............#####..........
...............#####..........
`
	w := cartVillage(t, wide, driver(5, 5))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	e := watchCart(w)
	trip := mustRun(t, w, DriveCart("amos", "c", cartTile(17, 11), now)).(CartTrip)
	way := w.Actors["amos"].MoveIntent.Path
	// The tiles no block of the way covers, but that the cart swings over.
	tree := GridPoint{}
	for y := range 12 {
		for x := range 30 {
			p := cartTile(x, y)
			covered := false
			for _, b := range way {
				for _, tile := range cartBlockTiles(b) {
					covered = covered || tile == p
				}
			}
			if covered || tree != (GridPoint{}) {
				continue
			}
			id := putCartObject(w, "tree", p)
			ground, _ := newCartGround(w, "c", nil)
			if len(ground.touchedOn(way, newCartRig(cartBuilds[CartKindOx], way[0], 0))) > 0 {
				tree = p
			} else {
				delete(w.VillageObjects, id)
			}
		}
	}
	if tree == (GridPoint{}) {
		t.Fatal("the cart swings over nothing beside its way; the test shows nothing")
	}
	tickCart(t, w, now, 4*trip.Tiles+4*cartPatience)
	if e.arrived != 1 {
		t.Fatalf("it did not get there: cart %+v", w.Environment.Carts["c"])
	}
	if got := drivenOver(t, w, way[0], "east", e.moved); len(got) > 0 {
		t.Errorf("a tree at %v, and it went over %v", tree, got)
	}
}

// She stands in a lane; it waits for her, goes past, and right behind her a tree has
// come down. It must wait for that anew, not give up on the spot, and stop short of it.
func TestOxCartAThingBehindSomebody(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, `
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
##############################
##############################
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
`, driver(6, 1))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 1), Facing: "east"}, now))
	e := watchCart(w)
	mustRun(t, w, DriveCart("amos", "c", cartTile(26, 1), now))
	w.Actors["ruth"] = &Actor{ID: "ruth", Kind: KindNPCStateful, Pos: cartTile(12, 2)}
	passed := false
	for range 200 {
		tickCart(t, w, now, 1)
		if !passed && w.Environment.Carts["c"].At.X >= cartTile(10, 0).X {
			passed = true
			putCartObject(w, "tree", cartTile(16, 1))
		}
		if passed && w.stateOf("c").trip != nil && w.stateOf("c").trip.heldByThis == 1 {
			if w.stateOf("c").trip.heldByFolk < cartPatience {
				t.Fatal("it does not come from a wait; the test shows nothing")
			}
			tickCart(t, w, now, 2*(cartPatience-3))
			if e.stopped != 0 {
				t.Fatal("it gave up at once")
			}
			break
		}
	}
	tickCart(t, w, now, 4*cartPatience)
	if !passed || e.stopped != 1 || w.Environment.Carts["c"].At.X+1 >= cartTile(16, 0).X {
		t.Errorf("passed %v, stopped %d times, the cart %+v", passed, e.stopped, w.Environment.Carts["c"])
	}
}

// It faces the end of a lane. They turn it by hand, and say so before it sets out.
func TestOxCartTurnedByHand(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, `
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
~~##############################~~~~
~~##############################~~~~
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
`, driver(24, 1))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(22, 1), Facing: "east"}, now))
	e := watchCart(w)
	mustRun(t, w, DriveCart("amos", "c", cartTile(3, 1), now))
	if len(e.carts) != 2 || e.carts[0].Facing != "west" || e.carts[0].Driver != "" || e.carts[0].At != cartTile(22, 1) || e.carts[1].Driver != "amos" {
		t.Fatalf("told of %+v", e.carts)
	}
	tickCart(t, w, now, 80)
	if e.arrived != 1 {
		t.Fatalf("it did not get there: %+v", w.Environment.Carts["c"])
	}
	if got := drivenOver(t, w, cartTile(22, 1), "west", e.moved); len(got) > 0 {
		t.Errorf("it went over %v", got)
	}

	// With water behind it that way there is no room to stand turned.
	w = cartVillage(t, `
~~~~~~~~~~~~~~~~
~~########################~~~~
~~########################~~~~
~~~~~~~~~~~~~~~~
`, driver(24, 1))
	w.Environment.Carts = map[CartID]*Cart{"c": &Cart{ID: "c", Kind: CartKindOx, At: cartTile(24, 1), Facing: "east"}}
	if _, err := DriveCart("amos", "c", cartTile(3, 1), now).Fn(w); !errors.Is(err, ErrCartNoWay) || w.Environment.Carts["c"].Facing != "east" {
		t.Errorf("turned into the water: %v, %+v", err, w.Environment.Carts["c"])
	}
}

// He is off on another walk before the engine sees that the cart was left: that walk
// begins where he stands, so he is not moved.
func TestOxCartLeftForAnotherWalk(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	mustRun(t, w, DriveCart("amos", "c", cartTile(24, 0), now))
	tickCart(t, w, now, 6)
	amos := w.Actors["amos"]
	at, to := amos.Pos, cartTile(2, 6)
	amos.MoveIntent = &MoveIntent{Destination: NewPositionDestination(to), AttemptID: 99, BestRemaining: -1}
	releaseLostCarts(w, now)
	if amos.Pos != at || amos.MoveIntent.AttemptID != 99 || w.Environment.Carts["c"].Driver != "" {
		t.Errorf("he stands at %v, not %v; cart %+v", amos.Pos, at, w.Environment.Carts["c"])
	}

	// And a walk with a cart that is not there ends.
	amos.MoveIntent = &MoveIntent{Destination: MoveDestination{Kind: MoveDestinationCart, CartID: "c", Position: &to}, AttemptID: 100, Path: []GridPoint{at, to}}
	e := watchCart(w)
	tickCart(t, w, now, 1)
	if amos.MoveIntent != nil || e.stopped != 1 || e.arrived != 0 {
		t.Errorf("walk %+v, %d stops, %d arrivals", amos.MoveIntent, e.stopped, e.arrived)
	}
}

// The first goal it comes to is the dearer one to end at.
func TestOxCartSearchEndsAtTheCheapestGoal(t *testing.T) {
	w := cartVillage(t, straightRoad)
	ground, _ := newCartGround(w, "c", nil)
	from, near, far := cartTile(5, 2), cartTile(9, 2), cartTile(13, 2)
	for _, tc := range []struct {
		nearPrice int
		want      GridPoint
	}{{0, near}, {3 * cartRoadCost, near}, {40 * cartRoadCost, far}} {
		way := ground.search(from, 0, map[GridPoint]int{near: tc.nearPrice, far: 0}, nil)
		if got := way[len(way)-1]; got != tc.want {
			t.Errorf("with %d for the near one it ends at %v, want %v", tc.nearPrice, got, tc.want)
		}
	}
}

// People at the roadside where he would walk: the team keeps far enough off that he
// does not walk through them.
func TestOxCartLeavesRoomForItsDriver(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	e := watchCart(w)
	mustRun(t, w, DriveCart("amos", "c", cartTile(24, 0), now))
	// North of the team as it goes east: on his way, and not on the oxen's.
	way := w.Actors["amos"].MoveIntent.Path
	ruth := cartLane(way[10], 0)[0]
	w.Actors["ruth"] = &Actor{ID: "ruth", Kind: KindNPCStateful, Pos: ruth}
	tickCart(t, w, now, 200)
	if e.arrived != 1 {
		t.Fatal("it did not get there")
	}
	at := cartTile(5, 2)
	for _, p := range e.moved {
		for _, tile := range cartLane(p, cartHeadingOf(at, p)) {
			if tile == ruth {
				t.Fatalf("at %v he walks through her at %v", p, ruth)
			}
		}
		at = p
	}
}

// A man stands on the near bridge. It does not go the long way over the other one for
// him; for a tree that lies there it does.
func TestOxCartGoesFarRoundForThingsOnly(t *testing.T) {
	now := time.Now()
	const twoBridges = `
##############################
##############################
##############################
##############~~~~############
##############~~~~############
##############~~~~############
##############~~~~############
##############~~~~############
##############~~~~############
##############~~~~############
##############~~~~############
##############~~~~############
##############~~~~############
##############~~~~############
##############################
##############################
##############~~~~############
##############~~~~############
`
	for _, tc := range []struct {
		name string
		put  func(*World)
		far  bool
	}{
		{"a man", func(w *World) {
			w.Actors["ruth"] = &Actor{ID: "ruth", Kind: KindNPCStateful, Pos: cartTile(15, 14)}
		}, false},
		{"a tree", func(w *World) { putCartObject(w, "tree", cartTile(15, 14)) }, true},
	} {
		w := cartVillage(t, twoBridges, driver(8, 13))
		mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(7, 14), Facing: "east"}, now))
		e := watchCart(w)
		mustRun(t, w, DriveCart("amos", "c", cartTile(27, 15), now))
		tc.put(w)
		tickCart(t, w, now, 400)
		far := false
		for _, p := range e.moved {
			far = far || p.Y < cartTile(0, 3).Y
		}
		if e.arrived != 1 || far != tc.far {
			t.Errorf("%s on the bridge: %d arrivals, by the far bridge %v, want %v", tc.name, e.arrived, far, tc.far)
		}
	}
}

// A tree falls on the way and somebody stands on the only other one. It takes that way
// all the same, waits for her there, and goes on when she has moved.
func TestOxCartSomebodyOnTheWayRoundATree(t *testing.T) {
	now := time.Now()
	const twoWays = `
############~~~~~~~~~~######
############################
############################
############~~~~~~~~~~######
############~~~~~~~~~~######
############~~~~~~~~~~######
############################
############################
############~~~~~~~~~~######
`
	w := cartVillage(t, twoWays, driver(8, 5))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(9, 6), Facing: "east"}, now))
	e := watchCart(w)
	mustRun(t, w, DriveCart("amos", "c", cartTile(26, 7), now))
	putCartObject(w, "tree", cartTile(13, 6))
	w.Actors["ruth"] = &Actor{ID: "ruth", Kind: KindNPCStateful, Pos: cartTile(14, 2)}
	waited := false
	for range 200 {
		tickCart(t, w, now, 1)
		if trip := w.stateOf("c").trip; trip != nil && trip.heldByFolk == 3 {
			waited = true
			delete(w.Actors, "ruth")
		}
	}
	if !waited || e.arrived != 1 || e.stopped != 0 {
		t.Errorf("waited for her %v, %d arrivals, %d stops, the cart %+v", waited, e.arrived, e.stopped, w.Environment.Carts["c"])
	}
}

func TestOxCartTrail(t *testing.T) {
	now := time.Now()
	w := cartVillage(t, straightRoad, driver(5, 5))
	mustRun(t, w, PlaceCart(Cart{ID: "c", Kind: CartKindOx, At: cartTile(5, 2), Facing: "east"}, now))
	if got := w.Environment.Carts["c"].Trail(); len(got) != 0 {
		t.Errorf("put there, it came from %v", got)
	}
	mustRun(t, w, DriveCart("amos", "c", cartTile(24, 0), now))
	way := w.Actors["amos"].MoveIntent.Path
	tickCart(t, w, now, 2*3)
	if got := w.Environment.Carts["c"].Trail(); !slices.Equal(got, way[:3]) {
		t.Errorf("after three tiles it came over %v, want %v", got, way[:3])
	}
	tickCart(t, w, now, 2*9)
	if got := w.Environment.Carts["c"].Trail(); !slices.Equal(got, way[12-cartTrail:12]) {
		t.Errorf("after twelve it came over %v, want %v", got, way[12-cartTrail:12])
	}
}
