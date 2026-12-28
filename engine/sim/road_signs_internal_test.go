package sim

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// road_signs_internal_test.go — LLM-1545. The rows of the walk table on the ticket that need
// no database and no second engine. The clock is synctest's: time.Sleep takes no time.

const (
	salemID          = "00000000-0000-4000-8000-000000000001"
	beverlyID        = "00000000-0000-4000-8000-000000000002"
	ipswichID        = "00000000-0000-4000-8000-000000000003"
	lynnID           = "00000000-0000-4000-8000-000000000004"
	andoverVillageID = "00000000-0000-4000-8000-000000000005"
)

// signWorld is a village on grass with a tavern at tile (0,0), two signposts and a lamp.
// Nobody runs it: the tests call what the ticker calls.
func signWorld(t *testing.T) *World {
	t.Helper()
	w := bnWorld(3)
	w.LoadedAt, w.AwayActors = time.Now(), map[ActorID]*Actor{}
	w.rebuildIndices()
	w.Settings.VillageID = salemID
	w.Terrain = &Terrain{Area: StartArea(), Data: slices.Repeat([]byte{TerrainLightGrass}, StartMapW*StartMapH)}
	w.Assets["post"] = &Asset{ID: "post", Name: "Wood Sign Post", Category: AssetCategorySign}
	bnPlace(w, "tavern", "Tavern", 0)
	w.VillageObjects["tavern"].Tags = []string{VisitorTagTavern}
	for i, id := range []VillageObjectID{"post1", "post2"} {
		w.VillageObjects[id] = &VillageObject{ID: id, AssetID: "post", Pos: WorldPos{X: float64(20+30*i) * TileSize}}
	}
	w.VillageObjects["lamp"] = &VillageObject{ID: "lamp", AssetID: "a", Pos: WorldPos{X: 5 * TileSize}}
	return w
}

func road(id, name string, open bool, session string) VillageRoad {
	return VillageRoad{VillageID: id, Name: name, Open: open, Session: session}
}

// tick is one beat of the road ticker.
func tick(t *testing.T, w *World) { t.Helper(); awayDo(t, w, SettleRoads(time.Now())) }

// wait lets the ticker beat for so long.
func wait(t *testing.T, w *World, d time.Duration) {
	t.Helper()
	for range d / RoadTickInterval {
		time.Sleep(RoadTickInterval)
		tick(t, w)
	}
}

func leadTo(t *testing.T, w *World, sign VillageObjectID, ids ...string) SetRoadSignResult {
	t.Helper()
	return awayDo(t, w, SetRoadSign(sign, ids, false, time.Now())).(SetRoadSignResult)
}

func TestTheSignFollowsTheRoad(t *testing.T) {
	const open, shut, none = "The Beverly road", "The Beverly road is impassable", "no road" // none: the sign has only the name
	list := func(w *World, isOpen bool, session string) {
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", isOpen, session)}, true)
	}
	for name, c := range map[string]struct {
		row  int
		run  func(t *testing.T, w *World, says func(string), leave func(error))
		shut bool // the road is shut at the start, and the sign says so
	}{
		"the neighbor stops, and comes back": {row: 2, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			list(w, false, "")
			leave(ErrRoadImpassable) // before the next tick
			wait(t, w, RoadNewsDelay-RoadTickInterval)
			says(open)
			wait(t, w, RoadTickInterval)
			says(shut)
			wait(t, w, 15*time.Minute)
			list(w, true, "b") // row 4
			leave(nil)
			wait(t, w, RoadNewsDelay-RoadTickInterval)
			says(shut)
			wait(t, w, RoadTickInterval)
			says(open)
		}},
		"a short stop": {row: 3, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			list(w, false, "")
			wait(t, w, 3*time.Minute)
			list(w, true, "b")
			leave(nil)
			wait(t, w, time.Hour)
			says(open)
		}},
		"open for a second, between two ticks": {row: 5, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			list(w, false, "")
			wait(t, w, 4*time.Minute)
			time.Sleep(time.Second)
			list(w, true, "b")
			time.Sleep(time.Second)
			list(w, false, "")
			leave(ErrRoadImpassable)
			wait(t, w, 4*time.Minute)
			says(open)
			wait(t, w, time.Minute+RoadTickInterval)
			says(shut)
		}},
		"a new session, and nobody saw the road shut": {row: 6, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			list(w, true, "b")
			leave(nil)
			wait(t, w, time.Hour)
			says(open)
		}},
		"a new session while the sign says impassable": {row: 6, shut: true, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			list(w, true, "c")
			wait(t, w, 4*time.Minute)
			list(w, true, "b")
			wait(t, w, 4*time.Minute)
			says(shut)
			wait(t, w, time.Minute)
			says(open)
		}},
		"our link ends, and comes back at once": {row: 7, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.SetVillageRoads(nil, false)
			leave(ErrRoadImpassable)
			wait(t, w, 2*time.Minute)
			list(w, true, "b")
			leave(nil)
			wait(t, w, time.Hour)
			says(open)
		}},
		"our link ends for good": {row: 10, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.SetVillageRoads(nil, false)
			wait(t, w, RoadNewsDelay)
			says(shut)
			wait(t, w, 24*time.Hour)
			says(shut)
			leave(ErrRoadImpassable)
		}},
		"the link ends before the first list": {row: 10, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.neighbors.now.Store(nil)
			w.SetVillageRoads(nil, false)
			w.VillageObjects["post1"].LeadsTo = nil
			wait(t, w, time.Hour)
			if w.KnownVillages[beverlyID].Name != "Beverly" {
				t.Errorf("the name is lost: %v", w.KnownVillages)
			}
		}},
		"the road is parted": {row: 16, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.SetVillageRoads([]VillageRoad{road(ipswichID, "Ipswich", true, "i")}, true)
			leave(ErrRoadImpassable)
			wait(t, w, RoadNewsDelay-RoadTickInterval)
			says(open)
			wait(t, w, RoadTickInterval)
			says(none)
			leave(ErrNoRoadYet)
			w.SetVillageRoads([]VillageRoad{road(ipswichID, "Ipswich", true, "i")}, true) // Beverly's old entry stays
			time.Sleep(time.Second)
			w.SetVillageRoads([]VillageRoad{road(ipswichID, "Ipswich", true, "i")}, true) // and is dropped
			if n := len(w.neighbors.now.Load().roads); n != 1 {
				t.Errorf("%d roads are kept", n)
			}
			wait(t, w, time.Hour)
			says(none)
			leadTo(t, w, "post1")
			tick(t, w)
			if _, ok := w.KnownVillages[beverlyID]; ok || w.KnownVillages[ipswichID].Name != "Ipswich" {
				t.Errorf("without a sign: %v", w.KnownVillages)
			}
		}},
		"our restart, the sign said open": {row: 11, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.neighbors.now.Store(nil)
			w.LoadedAt = time.Now()
			leave(ErrRoadImpassable)
			wait(t, w, time.Minute)
			list(w, true, "b")
			leave(nil)
			wait(t, w, time.Hour)
			says(open)
		}},
		"our restart, and no link after it": {row: 10, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.neighbors.now.Store(nil)
			w.LoadedAt = time.Now()
			wait(t, w, RoadNewsDelay-RoadTickInterval)
			says(open)
			wait(t, w, RoadTickInterval)
			says(shut)
		}},
		"our restart, the sign said impassable": {row: 12, shut: true, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.neighbors.now.Store(nil)
			w.LoadedAt = time.Now()
			wait(t, w, time.Minute)
			list(w, true, "b")
			leave(nil)
			wait(t, w, RoadNewsDelay-RoadTickInterval)
			says(shut)
			wait(t, w, RoadTickInterval)
			says(open)
		}},
		"the road is parted while it is impassable, and joined again": {row: 16, shut: true, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.SetVillageRoads(nil, true)
			tick(t, w)
			says(none) // it was shut for long enough already
			list(w, false, "")
			wait(t, w, time.Hour)
			says(none)
			list(w, true, "b")
			tick(t, w)
			says(open)
		}},
		"our restart, and the road was parted meanwhile": {row: 16, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.neighbors.now.Store(nil)
			w.LoadedAt = time.Now()
			w.SetVillageRoads(nil, true)
			tick(t, w)
			says(open)
			wait(t, w, RoadNewsDelay)
			says(none)
		}},
		"the neighbor gets another name": {row: 15, run: func(t *testing.T, w *World, says func(string), leave func(error)) {
			w.SetVillageRoads([]VillageRoad{road(beverlyID, "Wenham", true, "a")}, true)
			tick(t, w)
			says("The Wenham road")
			if got := w.VillageObjects["post1"].DisplayName; got != "Wenham road" {
				t.Errorf("it is called %q", got)
			}
			if _, ok := resolveRoadSignByName(w, bnActor("", ""), "the Beverly road"); ok {
				t.Error("the old name still leads there")
			}
		}},
	} {
		t.Run(fmt.Sprintf("row %d: %s", c.row, name), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w := signWorld(t)
				list(w, true, "a")
				leadTo(t, w, "post1", beverlyID)
				if c.shut {
					list(w, false, "")
					wait(t, w, RoadNewsDelay)
				}
				says := func(want string) {
					t.Helper()
					if noRoad := w.KnownVillages[beverlyID].NoRoad; noRoad != (want == none) {
						t.Errorf("no road: %v, want %q", noRoad, want)
					}
					if want == none {
						want = open
					}
					if got := RoadState(w.VillageObjects["post1"], w.KnownVillages); got != want {
						t.Errorf("at the sign: %q, want %q", got, want)
					}
				}
				leave := func(want error) {
					t.Helper()
					if err := w.JourneyTo(beverlyID); !errors.Is(err, want) {
						t.Errorf("a journey: %v, want %v", err, want)
					}
				}
				if c.shut {
					says(shut)
				} else {
					says(open)
					leave(nil)
				}
				c.run(t, w, says, leave)
			})
		})
	}
}

// Rows 9, 17, 23 and 31, and what a sign refuses.
func TestSetRoadSign(t *testing.T) {
	w := signWorld(t)
	var events []Event
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) { events = append(events, e) }))
	refuse := func(id VillageObjectID, want error, ids ...string) {
		t.Helper()
		if _, err := SetRoadSign(id, ids, false, time.Now()).Fn(w); !errors.Is(err, want) {
			t.Errorf("%s to %v: %v, want %v", id, ids, err, want)
		}
	}
	w.SetVillageRoads([]VillageRoad{
		road(beverlyID, "Beverly", true, "b"), road(ipswichID, "Ipswich", false, ""), road("", "Lynn", false, ""),
		road(lynnID, "Not A Village Of Ours", true, "x"), road("no uuid", "Wenham", true, "x"),
	}, true)
	refuse("post1", ErrBadSignVillages, "")
	refuse("post1", ErrBadSignVillages, salemID)
	if len(w.KnownVillages) != 2 {
		t.Errorf("known are %v", w.KnownVillages) // two of the list are left out, for the name and the id
	}
	many := []string{"abcdef00-0000-4000-8000-000000000000"}
	for i := range MaxSignVillages {
		many = append(many, fmt.Sprintf("abcdef00-0000-4000-8000-00000000000%d", i+1))
	}
	refuse("post1", ErrBadSignVillages, many[0], strings.ToUpper(many[0]))
	refuse("post1", ErrBadSignVillages, many...)
	refuse("lamp", ErrNotASign, beverlyID)
	refuse("tavern", ErrNotASign, beverlyID)
	refuse("nothing", ErrVillageObjectNotFound, beverlyID)
	if len(events) > 0 || len(w.roadSigns()) > 0 {
		t.Fatalf("a refusal has changed something: %v", events)
	}
	if err := w.JourneyTo(beverlyID); err != ErrNoRoadSign {
		t.Errorf("a journey without a sign: %v", err)
	}

	for _, c := range []struct {
		ids         []string
		name, words string
	}{
		{[]string{beverlyID}, "Beverly road", "Beverly Road"},
		{[]string{ipswichID}, "Ipswich road", "Ipswich Road"},
		{[]string{ipswichID, beverlyID}, "Ipswich and Beverly road", "Ipswich and Beverly Road"},
		{nil, "", ""},
	} {
		events = nil
		got := leadTo(t, w, "post1", c.ids...)
		if got.DisplayName != c.name || got.Words != c.words || w.VillageObjects["post1"].DisplayName != c.name {
			t.Errorf("%v: %+v", c.ids, got)
		}
		changed := 0
		for _, e := range events {
			if e, ok := e.(*RoadSignChanged); ok && e.Words == c.words && len(e.LeadsTo) == len(c.ids) {
				changed++
			}
		}
		if changed != 1 {
			t.Errorf("%v: %d events in %v", c.ids, changed, events)
		}
	}
	events = nil
	leadTo(t, w, "post1")
	if len(events) > 0 {
		t.Errorf("no change, but %v", events)
	}

	leadTo(t, w, "post1", ipswichID, beverlyID)
	if err := w.JourneyTo(beverlyID); err != nil {
		t.Errorf("one shut village shuts the other: %v", err)
	}
	if err := w.JourneyTo(ipswichID); err != ErrNoRoadYet {
		t.Errorf("to Ipswich: %v", err)
	}
	if _, err := SetVillageObjectDisplayName("post1", "Old Path").Fn(w); err != ErrSignNamesItself {
		t.Errorf("another name: %v", err)
	}
	if got := andList([]string{"Beverly", "Ipswich", "Lynn"}); got != "Beverly, Ipswich and Lynn" {
		t.Error(got)
	}
}

// Six long names do not fit into the column, and a save would fail on them.
func TestALongSignNameFits(t *testing.T) {
	known, o := map[string]KnownVillage{}, &VillageObject{}
	for i := range MaxSignVillages {
		id := fmt.Sprint(i)
		known[id] = KnownVillage{Name: strings.Repeat(string(rune('A'+i)), 40)}
		o.LeadsTo = append(o.LeadsTo, id)
	}
	if name := roadSignName(o, known); len(name) > MaxVillageObjectDisplayNameLen || !strings.HasPrefix(name, "AAAA") {
		t.Errorf("%d: %s", len(name), name)
	}
	if words := RoadSignWords(o, known); strings.Count(words, " and ") != 1 || !strings.Contains(words, "FFFF") {
		t.Error(words)
	}
}

// Rows 21, 22, 24 and 26: where somebody arrives.
func TestArrivalPlace(t *testing.T) {
	w := signWorld(t)
	land := w.Terrain.Where()
	// A road that enters at the north edge.
	for d := range 10 {
		w.Terrain.Data[w.Terrain.Index(0, land.Y+d)] = TerrainDirt
	}
	w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "b")}, true)
	guest := &Actor{ID: "guest"}
	arrives := func(what string, want VillageObjectID) {
		t.Helper()
		at, ok := arrivalPlace(w, guest, beverlyID)
		switch {
		case !ok:
			t.Errorf("%s: nowhere", what)
		case want == "" && at.Y != land.Y:
			t.Errorf("%s: at %v, want the road at the edge", what, at)
		case want != "" && at.Chebyshev(w.VillageObjects[want].Pos.Tile()) != 1:
			t.Errorf("%s: at %v, want beside %s", what, at, want)
		}
	}
	arrives("no sign", "")
	leadTo(t, w, "post2", beverlyID)
	arrives("one sign", "post2")
	awayDo(t, w, SetRoadSign("post1", []string{beverlyID}, true, time.Now()))
	arrives("the other sign", "post1")
	w.VillageObjects["post1"].Pos = WorldPos{X: 40 * TileSize, Y: 40 * TileSize}
	arrives("it has moved", "post1")
	w.VillageObjects["post1"].Pos = TilePos{X: 40, Y: land.Y + land.H - 1}.Center()
	arrives("at the last row", "post1")
	// The first one stands in a stream, and only its west side has a way in. Whoever comes finds
	// that side, whatever tile his id would give him.
	at := w.VillageObjects["post1"].Pos.Tile()
	stream := func(x int, tile byte) {
		for y := range land.H {
			w.Terrain.Data[w.Terrain.Index(x, land.Y+y)] = tile
		}
	}
	stream(at.X, TerrainDeepWater)
	for i := range 40 {
		guest.ID = ActorID(fmt.Sprint("guest", i))
		if got, ok := arrivalPlace(w, guest, beverlyID); !ok || got.X != at.X-1 || got.Chebyshev(at) != 1 {
			t.Fatalf("%s arrives at %v, and the sign is at %v", guest.ID, got, at)
		}
		w.Actors[guest.ID] = guest
		if _, err := MoveToDestination(guest.ID, "post1", nil, RememberedPlaces{}, time.Now()).Fn(w); err != nil {
			t.Fatalf("%s: %v", guest.ID, err)
		}
		delete(w.Actors, guest.ID)
		guest.MoveIntent = nil
	}
	stream(at.X, TerrainLightGrass)
	// Water all around it.
	for y := at.Y - 3; y < land.Y+land.H; y++ {
		for x := at.X - 3; x <= at.X+3; x++ {
			if x == at.X-3 || x == at.X+3 || y == at.Y-3 {
				w.Terrain.Data[w.Terrain.Index(x, y)] = TerrainDeepWater
			}
		}
	}
	arrives("no way from it", "")

	if got := w.SignTo(beverlyID, TilePos{}); got == nil || got.ID != "post1" || w.SignTo(ipswichID, TilePos{}) != nil {
		t.Errorf("the sign: %v", got)
	}
}

// A guest comes in at the sign for his own village.
func TestGuestArrivesAtTheSign(t *testing.T) {
	w := signWorld(t)
	w.Settings.VillageName = "Salem"
	w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "b")}, true)
	leadTo(t, w, "post1", beverlyID)
	id := awayDo(t, w, GuestArrives(GuestArrival{
		Mark: GuestMark{VillageID: beverlyID, VillageName: "Beverly", HomeActorID: lynnID, Trip: ipswichID}, Name: "John Ellis",
	}, time.Now())).(ActorID)
	if d := w.Actors[id].Pos.Chebyshev(w.VillageObjects["post1"].Pos.Tile()); d != 1 {
		t.Errorf("he is %d tiles from the sign", d)
	}
}

// Rows 18 to 20, with move_to by each of the names.
func TestWalkingToASign(t *testing.T) {
	w := signWorld(t)
	w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "b"), road(ipswichID, "Ipswich", true, "i"), road(lynnID, "Lynn", true, "l")}, true)
	leadTo(t, w, "post1", beverlyID)
	leadTo(t, w, "post2", ipswichID, lynnID)
	a := bnActor("", "")
	a.Kind, a.State = KindNPCShared, StateIdle
	w.Actors[a.ID] = a
	for name, want := range map[string]VillageObjectID{
		"the Beverly road": "post1", "beverly": "post1", "the road to Beverly": "post1", "post1": "post1",
		"the road to Ipswich": "post2", "The Ipswich and Lynn road": "post2",
	} {
		a.MoveIntent = nil
		if _, err := MoveToDestination(a.ID, name, nil, RememberedPlaces{}, time.Now()).Fn(w); err != nil {
			t.Errorf("%q: %v", name, err)
		} else if got := *a.MoveIntent.Destination.ObjectID; got != want {
			t.Errorf("%q: he walks to %s", name, got)
		}
	}
	bnPlace(w, "inn", "Beverly", 9)
	if _, err := MoveToDestination(a.ID, "Beverly", nil, RememberedPlaces{}, time.Now()).Fn(w); err != nil || a.MoveIntent.Destination.StructureID == nil {
		t.Errorf("a building of that name does not win: %v %+v", err, a.MoveIntent)
	}

	a.MoveIntent = nil
	awayDo(t, w, MoveToDestination(a.ID, "post1", nil, RememberedPlaces{}, time.Now()))
	awayDo(t, w, MoveVillageObject("post1", 3*TileSize, 6*TileSize))
	leadTo(t, w, "post1", andoverVillageID)
	walk := func() {
		t.Helper()
		for range 200 {
			if a.MoveIntent == nil {
				return
			}
			grid, err := buildWalkGrid(w)
			if err != nil {
				t.Fatal(err)
			}
			advanceActorLocomotion(w, a, grid, time.Now())
		}
		t.Fatal("he walks for ever")
	}
	walk()
	if d := a.Pos.Chebyshev(TilePos{X: 3, Y: 6}); d > 1 {
		t.Errorf("the sign has moved, and he stands %d tiles from it", d)
	}

	awayDo(t, w, MoveToDestination(a.ID, "post2", nil, RememberedPlaces{}, time.Now()))
	awayDo(t, w, DeleteVillageObject("post2"))
	walk()
	if len(a.Notices) != 1 || a.Notices[0].Data.Line() != "You gave up your walk to the Ipswich and Lynn road: the signpost there has been taken down." {
		t.Errorf("he reads %+v", a.Notices)
	}
}

// What people know: who reads a sign, who is told, and what they keep. Rows 27 and 28.
func TestRoadNews(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := signWorld(t)
		list := func(open bool, session string) {
			w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", open, session)}, true)
		}
		list(false, "")
		leadTo(t, w, "post1", beverlyID) // at tile (20,0)
		person := func(id ActorID, x int, change func(*Actor)) *Actor {
			a := &Actor{ID: id, DisplayName: string(id), Kind: KindNPCShared, State: StateIdle, Pos: TilePos{X: x}}
			if change != nil {
				change(a)
			}
			w.Actors[id] = a
			return a
		}
		near := person("near", 20+RoadSignReach, nil)
		far := person("far", 21+RoadSignReach, nil)
		asleep := person("asleep", 20, func(a *Actor) { a.State = StateSleeping })
		inside := person("inside", 20, func(a *Actor) { a.InsideStructureID = "tavern" })
		duck := person("duck", 20, func(a *Actor) { a.Kind = KindDecorative })
		list(true, "a")
		tick(t, w)
		list(false, "")
		time.Sleep(RoadNewsDelay)
		near.RoadNews = nil
		constable := person("constable", -50, func(a *Actor) { a.Attributes = map[string][]byte{AttrConstable: nil} })
		tick(t, w)
		for _, a := range []*Actor{far, asleep, inside, duck} {
			if len(a.RoadNews) > 0 {
				t.Errorf("%s knows %v", a.ID, a.RoadNews)
			}
		}
		first := time.Now()
		for _, a := range []*Actor{near, constable} {
			if got := a.RoadNews[beverlyID]; got != (RoadNews{AsOf: first, ChangedAt: first.UTC()}) {
				t.Errorf("%s knows %+v", a.ID, got)
			}
		}

		// near goes home and tells far. What counts is that he speaks of the road's state.
		near.Pos.X = 0
		h := &Huddle{ID: "h", Members: map[ActorID]struct{}{"near": {}, "far": {}, "asleep": {}}}
		time.Sleep(time.Hour)
		for _, text := range []string{"My aunt lives in Beverly.", "The door is shut.", "Beverlyn is shut.", "The Ipswich road is open; John comes from Beverly."} {
			tellRoadNews(w, h, near, text)
			if len(far.RoadNews) > 0 {
				t.Errorf("%q tells him %v", text, far.RoadNews)
			}
		}
		tellRoadNews(w, h, near, "They say the BEVERLY road is shut, friend.")
		if got := far.RoadNews[beverlyID]; got != (RoadNews{AsOf: first, Told: true, ChangedAt: first.UTC()}) || len(asleep.RoadNews) > 0 {
			t.Errorf("far was told %+v", got)
		}

		// The road opens. far reads it, and near's old news does not change his mind.
		list(true, "b")
		time.Sleep(RoadNewsDelay)
		far.Pos.X = 20
		tick(t, w)
		read := RoadNews{Open: true, AsOf: time.Now(), ChangedAt: time.Now().UTC()}
		time.Sleep(time.Minute)
		tellRoadNews(w, h, near, "Beverly is shut off, the road is impassable.")
		if got := far.RoadNews[beverlyID]; got != read {
			t.Errorf("far knows %+v, want %+v", got, read)
		}
		if near.RoadNews[beverlyID].Open {
			t.Error("near knows what nobody has told him")
		}
		tellRoadNews(w, h, far, "No, the road to Beverly is open again.")
		if got := near.RoadNews[beverlyID]; !got.Open || !got.Told || got.AsOf != read.AsOf {
			t.Errorf("near was told %+v", got)
		}

		// A copy for the snapshot is not the live map.
		snap := snapshotActor(near, 0, false)
		delete(near.RoadNews, beverlyID)
		if len(snap.RoadNews) != 1 {
			t.Error("the snapshot shares the map")
		}
	})
}

// Row 25, and where the handwriting goes on the map.
func TestRoadLeavesAt(t *testing.T) {
	land := StartArea()
	last := TilePos{X: land.X + land.W - 1, Y: land.Y + land.H - 1}
	terrain := &Terrain{Area: land, Data: slices.Repeat([]byte{TerrainLightGrass}, land.W*land.H)}
	for x := range 60 { // a road to the west edge
		terrain.Data[terrain.Index(land.X+x, 10)] = TerrainDirt
	}
	// Around the south-east corner one road leaves in the south and one in the east.
	terrain.Data[terrain.Index(last.X-4, last.Y)] = TerrainCobblestone
	terrain.Data[terrain.Index(last.X, last.Y-4)] = TerrainCobblestone
	for _, c := range []struct{ sign, want TilePos }{
		{TilePos{X: land.X + 3, Y: 13}, TilePos{X: land.X, Y: 10}},
		{TilePos{X: land.X + noteAtEdge, Y: 10}, TilePos{X: land.X, Y: 10}},
		{TilePos{X: land.X + noteAtEdge + 1, Y: 10}, TilePos{X: land.X + noteAtEdge + 1, Y: 10}}, // it stands inside
		{TilePos{X: land.X + 3, Y: 50}, TilePos{X: land.X + 3, Y: 50}},                           // no road there
		{TilePos{X: last.X - 4, Y: last.Y - 2}, TilePos{X: last.X - 4, Y: last.Y}},
		{TilePos{X: last.X - 2, Y: last.Y - 4}, TilePos{X: last.X, Y: last.Y - 4}},
	} {
		if got := RoadLeavesAt(terrain, &VillageObject{Pos: c.sign.Center()}); got != c.want {
			t.Errorf("the sign at %v: %v, want %v", c.sign, got, c.want)
		}
	}
}

// What a player reads who wants to walk off the map.
func TestBeyondTheEdge(t *testing.T) {
	w := signWorld(t)
	land := w.Terrain.Where()
	asks := func(x, y int, code, words string) {
		t.Helper()
		snap := &Snapshot{Terrain: w.Terrain, VillageObjects: w.VillageObjects, KnownVillages: w.KnownVillages}
		if gotCode, got := snap.BeyondTheEdge(TilePos{X: x, Y: y}); gotCode != code || got != words {
			t.Errorf("(%d,%d): %s %q", x, y, gotCode, got)
		}
	}
	asks(land.X-1, 0, "", "")
	w.VillageObjects["post1"].Pos = TilePos{X: land.X + 4, Y: 0}.Center()
	w.VillageObjects["post2"].Pos = TilePos{X: 0, Y: land.Y + land.H - 30}.Center()
	w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, ""), road(ipswichID, "Ipswich", true, "i")}, true)
	leadTo(t, w, "post1", beverlyID)
	asks(land.X-1, 0, EdgeRoad, "The Beverly road. There is no way through to Beverly.")
	asks(0, land.Y-1, EdgeWoods, "There are only woods that way.")
	w.KnownVillages[beverlyID] = KnownVillage{Name: "Beverly"}
	leadTo(t, w, "post2", ipswichID)
	w.VillageObjects["post2"].Pos = TilePos{X: land.X + 1, Y: 5}.Center()
	asks(land.X-1, 5, EdgeRoad, "The Ipswich road.") // the nearer one, not the first by id
	w.VillageObjects["post2"].Pos = TilePos{X: 0, Y: land.Y + land.H - 30}.Center()
	asks(land.X-20, 3, EdgeRoad, "The Beverly road is impassable.")
	asks(0, land.Y+land.H+5, EdgeWoods, "There are only woods that way. The Beverly road leaves the village to the west. The Ipswich road leaves the village to the south.")
}

func TestRoadDirection(t *testing.T) {
	land := Area{X: -50, Y: -50, W: 101, H: 101}
	terrain := &Terrain{Area: land, Data: slices.Repeat([]byte{TerrainLightGrass}, land.W*land.H)}
	// A road over the north edge, far in the west: it leaves the village to the north.
	terrain.Data[terrain.Index(-40, -50)] = TerrainDirt
	if got := RoadDirection(terrain, &VillageObject{Pos: TilePos{X: -42, Y: -46}.Center()}); got != "north" {
		t.Errorf("by the road: %s", got)
	}
	for want, at := range map[string]TilePos{
		"east": {X: 50}, "northeast": {X: 50, Y: -50}, "north": {Y: -50}, "northwest": {X: -50, Y: -50},
		"west": {X: -50}, "southwest": {X: -50, Y: 50}, "south": {X: 3, Y: 50}, "southeast": {X: 50, Y: 50},
	} {
		if got := RoadDirection(terrain, &VillageObject{Pos: at.Center()}); got != want {
			t.Errorf("%v: %s, want %s", at, got, want)
		}
	}
}

// The link writes while the world reads. This is for the race detector.
func TestRoadsAreReadWhileTheLinkWrites(t *testing.T) {
	w := signWorld(t)
	w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "")}, true)
	leadTo(t, w, "post1", beverlyID)
	enough, done, writing := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-enough:
				return
			default:
			}
			w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", i%2 == 0, fmt.Sprint(i))}, rand.Intn(5) > 0)
			if i == 0 {
				close(writing)
			}
		}
	}()
	<-writing
	for range 500 {
		tick(t, w)
		_ = w.JourneyTo(beverlyID)
		_ = w.RoadsOpenNow()
	}
	close(enough)
	<-done
}

// A sign is named after its road, and is still a post: who mends its arm does not mend the
// road, and it takes the tile from no well beside it.
func TestARoadSignIsStillAPost(t *testing.T) {
	w := signWorld(t)
	w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, "")}, true)
	o := w.VillageObjects["post1"]
	at := o.Pos.Tile()
	leadTo(t, w, "post1", beverlyID)
	if got := damageObjectName(w, o); got != "Wood Sign Post" {
		t.Errorf("mended is the %q", got)
	}
	if got := sourceActivityObjectName(w, o) + sourceActivityWireLabel(w, o.ID); got != "Wood Sign Post" {
		t.Errorf("he is busy at the %q", got)
	}
	w.VillageObjects["zwell"] = &VillageObject{ID: "zwell", AssetID: "a", DisplayName: "Well", Pos: TilePos{X: at.X, Y: at.Y - 2}.Center()}
	if id, _ := resolveLoiteringObject(w, at, LoiterAttributionTiles); id != "zwell" {
		t.Errorf("he stands at %q", id)
	}
}

func TestSaysHowTheRoadIs(t *testing.T) {
	for _, c := range []struct {
		text, village string
		want          bool
	}{
		{"The road to Beverly, they say, is shut.", "Beverly", true},
		{"Beverly is cut off", "Beverly", true},
		{"Can one get through to Beverly?", "Beverly", true},
		{"Pass is impassable.", "Pass", true},
		{"I was born in Pass.", "Pass", false},
		{"The way to Clear Lake is long.", "Clear Lake", false},
		{"Clear Lake? The road is long. The door is open.", "Clear Lake", false},
		{"The Clear Lake road is open.", "Clear Lake", true},
		{"The road is shut.", "", false},
	} {
		if got := saysHowTheRoadIs(c.text, c.village); got != c.want {
			t.Errorf("%q of %s: %v", c.text, c.village, got)
		}
	}
}

// Row 32: a sign to a village to which there is no road yet. It is not "impassable", and
// nobody talks of it.
func TestNoRoadYet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := signWorld(t)
		constable := &Actor{ID: "constable", Kind: KindNPCShared, State: StateIdle, Attributes: map[string][]byte{AttrConstable: nil}}
		w.Actors[constable.ID] = constable
		is := func(name, words string, journey error) {
			t.Helper()
			o := w.VillageObjects["post1"]
			if got := RoadState(o, w.KnownVillages); o.DisplayName != name || got != words || w.JourneyTo(beverlyID) != journey {
				t.Errorf("%q says %q, and a journey %v; want %q, %q, %v", o.DisplayName, got, w.JourneyTo(beverlyID), name, words, journey)
			}
		}
		// Only the id is known, and there is no link at all.
		got := leadTo(t, w, "post1", beverlyID)
		if want := []SignRoad{{VillageID: beverlyID, NoRoad: true}}; got.Words != "Road out of the village" || !slices.Equal(SignRoads(w.VillageObjects["post1"], w.KnownVillages), want) {
			t.Errorf("%+v", got)
		}
		wait(t, w, time.Hour)
		is("road out of the village", "The road out of the village", ErrNoRoadYet)
		// The coordinator lists it, and its road has never been open.
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, "")}, true)
		wait(t, w, time.Hour)
		is("Beverly road", "The Beverly road", ErrNoRoadYet)
		tellRoadNews(w, &Huddle{Members: map[ActorID]struct{}{constable.ID: {}}}, &Actor{RoadNews: map[string]RoadNews{beverlyID: {AsOf: time.Now()}}}, "Beverly is shut.")
		if len(constable.RoadNews) > 0 {
			t.Errorf("the constable knows of a road that is not there: %v", constable.RoadNews)
		}
		// It opens: at once, and from then on it can be impassable.
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "b")}, true)
		tick(t, w)
		is("Beverly road", "The Beverly road", nil)
		if news := constable.RoadNews[beverlyID]; !news.Open || !news.ChangedAt.IsZero() {
			t.Errorf("the constable knows %+v", news)
		}
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, "")}, true)
		is("Beverly road", "The Beverly road", ErrRoadImpassable)
		wait(t, w, RoadNewsDelay)
		is("Beverly road", "The Beverly road is impassable", ErrRoadImpassable)

		// The road is taken away. What people knew of it is not told of the next one, which is
		// open for a moment only, between two ticks.
		w.SetVillageRoads(nil, true)
		wait(t, w, RoadNewsDelay+RoadTickInterval)
		if len(constable.RoadNews) > 0 {
			t.Errorf("the constable still knows %v", constable.RoadNews)
		}
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "c")}, true)
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, "")}, true)
		tick(t, w)
		is("Beverly road", "The Beverly road", ErrRoadImpassable)
		wait(t, w, RoadNewsDelay)
		is("Beverly road", "The Beverly road is impassable", ErrRoadImpassable)

		// Without its sign, a village of which only the id is known is forgotten.
		leadTo(t, w, "post2", lynnID)
		leadTo(t, w, "post2")
		tick(t, w)
		if _, known := w.KnownVillages[lynnID]; known {
			t.Errorf("known are %v", w.KnownVillages)
		}
	})
}

// The board has only the name, however the road is.
func TestWordsOfAMixedSign(t *testing.T) {
	known := map[string]KnownVillage{"o": {Name: "Beverly", Open: true}, "s": {Name: "Ipswich"}, "n": {Name: "Lynn", NoRoad: true}, "id": {NoRoad: true}, "id2": {NoRoad: true}}
	for _, c := range []struct {
		ids                 []string
		words, state, noWay string
	}{
		{[]string{"o"}, "Beverly Road", "The Beverly road", ""},
		{[]string{"s"}, "Ipswich Road", "The Ipswich road is impassable", ""},
		{[]string{"o", "s"}, "Beverly and Ipswich Road", "The Beverly and Ipswich road. The way to Ipswich is impassable", ""},
		{[]string{"o", "s", "n"}, "Beverly, Ipswich and Lynn Road", "The Beverly, Ipswich and Lynn road. The way to Ipswich is impassable", "Lynn"},
		{[]string{"o", "id"}, "Beverly Road", "The Beverly road", "another village"},
		{[]string{"n", "id", "id2"}, "Lynn Road", "The Lynn road", "Lynn and another village"},
		{[]string{"id"}, "Road out of the village", "The road out of the village", "another village"},
	} {
		o := &VillageObject{LeadsTo: c.ids}
		if words, state, noWay := RoadSignWords(o, known), RoadState(o, known), NoRoadTo(o, known); words != c.words || state != c.state || noWay != c.noWay {
			t.Errorf("%v: %q, %q and no way to %q, want %+v", c.ids, words, state, noWay, c)
		}
	}
}

// Row 22: one sign for each village. A second one is refused, or takes the connection over.
func TestOneSignForEachVillage(t *testing.T) {
	w := signWorld(t)
	w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "b"), road(ipswichID, "Ipswich", true, "i")}, true)
	leadTo(t, w, "post1", beverlyID, ipswichID)
	leadTo(t, w, "post1", ipswichID, beverlyID) // the same sign may say it again, in another order

	_, err := SetRoadSign("post2", []string{lynnID, beverlyID}, false, time.Now()).Fn(w)
	var elsewhere *SignElsewhereError
	if !errors.As(err, &elsewhere) || *elsewhere != (SignElsewhereError{VillageID: beverlyID, SignID: "post1", SignName: "Ipswich and Beverly road", At: TilePos{X: 20}}) {
		t.Fatalf("a second sign: %v", err)
	}
	if _, known := w.KnownVillages[lynnID]; known || w.VillageObjects["post2"].IsRoadSign() {
		t.Error("the refusal has changed something")
	}

	before := w.VillageObjects["post1"].LeadsTo
	got := awayDo(t, w, SetRoadSign("post2", []string{beverlyID}, true, time.Now())).(SetRoadSignResult)
	if !slices.Equal(got.MovedFrom, []VillageObjectID{"post1"}) || got.Words != "Beverly Road" ||
		w.VillageObjects["post1"].DisplayName != "Ipswich road" || !slices.Equal(before, []string{ipswichID, beverlyID}) {
		t.Errorf("moved: %+v, %q, and the old list is %v", got, w.VillageObjects["post1"].DisplayName, before)
	}
	awayDo(t, w, SetRoadSign("post2", []string{ipswichID, beverlyID}, true, time.Now()))
	if o := w.VillageObjects["post1"]; o.IsRoadSign() || o.DisplayName != "" {
		t.Errorf("the old sign still leads to %v as %q", o.LeadsTo, o.DisplayName)
	}
}
