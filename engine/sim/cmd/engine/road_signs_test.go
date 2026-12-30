package main

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

// the "Wood Sign Post" of the starter catalog
const signPostAsset sim.AssetID = "796d76b4-9a3b-4541-9852-98d389c1906a"

// ask runs f on the world's goroutine.
func ask[T any](e *connected, f func(*sim.World) (T, error)) T {
	e.t.Helper()
	res, err := e.world.SendContext(e.t.Context(), sim.Command{Fn: func(w *sim.World) (any, error) { return f(w) }})
	if err != nil {
		e.t.Fatalf("%s: %v", e.name, err)
	}
	return res.(T)
}

// roadInTheWest is the last tile of the road that leaves the starter village in the west, at
// a place where somebody can stand before a sign beside it (putSign, one tile down). The road
// may slant, and then the woods begin right below its upper edge.
func roadInTheWest(w *sim.World) (sim.TilePos, error) {
	land := w.Terrain.Where()
	for road := (sim.TilePos{X: land.X, Y: land.Y}); ; road.Y++ {
		b, ok := w.Terrain.At(road.X, road.Y)
		if !ok {
			return road, errors.New("no road leaves the starter village in the west")
		}
		before, _ := w.Terrain.At(road.X+3, road.Y+1)
		paved := func(tile byte) bool { return tile == sim.TerrainDirt || tile == sim.TerrainCobblestone }
		if paved(b) && paved(before) {
			return road, nil
		}
	}
}

// putSign puts a signpost beside a road that leaves the map, and lets it lead to another
// village. It returns the sign and the last tile of that road.
func (e *connected) putSign(to string) (sign sim.VillageObjectID, road sim.TilePos) {
	e.t.Helper()
	sign = ask(e, func(w *sim.World) (sim.VillageObjectID, error) {
		var err error
		if road, err = roadInTheWest(w); err != nil {
			return "", err
		}
		at := sim.TilePos{X: road.X + 3, Y: road.Y}.Center()
		made, err := sim.CreateVillageObject(signPostAsset, at.X, at.Y, "", "the test").Fn(w)
		if err != nil {
			return "", err
		}
		id := made.(sim.CreateObjectResult).Object.ID
		_, err = sim.SetRoadSign(id, []string{to}, false, time.Now()).Fn(w)
		return id, err
	})
	return sign, road
}

// untilWorldKnows waits until the link has told the world of the road: the link itself knows it
// a moment before.
func (e *connected) untilWorldKnows(other string, open bool) {
	e.t.Helper()
	e.untilRoad(open)
	for late := time.Now().Add(linkPatience); e.world.RoadsOpenNow()[other] != open; time.Sleep(time.Millisecond) {
		if time.Now().After(late) {
			e.t.Fatalf("the world of %s never hears that the road is open: %v", e.name, open)
		}
	}
}

// Two real engines, the real coordinator and a sign in each village (LLM-1545). The five
// minutes until people know of a road are not waited for: the road ticker is called with a
// later time. The rows of the walk table that need one village only are in package sim.
func TestRoadSignsOfTwoVillages(t *testing.T) {
	t.Parallel()
	two := newTwoVillages(t)
	salem := startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	beverly := startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	salem.untilWorldKnows(beverly.id, true)
	beverly.untilWorldKnows(salem.id, true)

	sign, road := salem.putSign(beverly.id)
	signOfBeverly, _ := beverly.putSign(salem.id)
	words := func(e *connected, id sim.VillageObjectID) string {
		t.Helper()
		return ask(e, func(w *sim.World) (string, error) {
			return sim.RoadState(w.VillageObjects[id], w.KnownVillages), nil
		})
	}
	says := func(e *connected, id sim.VillageObjectID, want string) {
		t.Helper()
		if got := words(e, id); got != want {
			t.Errorf("the sign of %s says %q, want %q", e.name, got, want)
		}
	}
	journey := func(want error) {
		t.Helper()
		if got := ask(salem, func(w *sim.World) (bool, error) { return errors.Is(w.JourneyTo(beverly.id), want), nil }); !got {
			t.Errorf("a journey from Salem to Beverly does not say %v", want)
		}
	}
	fiveMinutesLater := func() {
		t.Helper()
		ask(salem, func(w *sim.World) (bool, error) {
			_, err := sim.SettleRoads(time.Now().Add(sim.RoadNewsDelay)).Fn(w)
			return true, err
		})
	}
	onTheMap := func() (villagemap.Thing, string) {
		t.Helper()
		s := salem.world.Published()
		m, err := villagemap.FromVillage(s.Terrain, s.Assets, s.VillageObjects, s.Structures, s.KnownVillages)
		if err != nil {
			t.Fatal(err)
		}
		names := m.Names()
		i := slices.IndexFunc(names, func(n villagemap.Thing) bool { return n.ID == string(sign) })
		if i < 0 {
			t.Fatal("the sign is not on the map")
		}
		return names[i], m.Version()
	}

	says(salem, sign, "The Beverly road")
	says(beverly, signOfBeverly, "The Salem road")
	journey(nil)
	there, openMap := onTheMap()
	if there.Name != "Beverly road" || there.Note == nil || *there.Note != (villagemap.Tile{X: road.X, Y: road.Y}) ||
		!slices.Equal(there.LeadsTo, []villagemap.Destination{{ID: beverly.id, Name: "Beverly", Open: true}}) {
		t.Errorf("on the map: %+v, note %+v", there, there.Note)
	}

	// A villager goes to the sign by its name.
	walker := ask(salem, func(w *sim.World) (sim.ActorID, error) {
		for id, a := range w.Actors {
			if a.Kind != sim.KindNPCShared || a.VisitorState != nil || sim.ActorIsConstable(a) {
				continue
			}
			if _, err := sim.SetActorPosition(id, road, time.Now()).Fn(w); err != nil {
				return "", err
			}
			_, err := sim.MoveToDestination(id, "the Beverly road", nil, sim.RememberedPlaces{}, time.Now()).Fn(w)
			return id, err
		}
		return "", errors.New("nobody lives here")
	})
	for late := time.Now().Add(linkPatience); ; time.Sleep(50 * time.Millisecond) {
		if near := ask(salem, func(w *sim.World) (bool, error) {
			a := w.Actors[walker]
			return a.MoveIntent == nil && a.Pos.Chebyshev(w.VillageObjects[sign].Pos.Tile()) <= 1, nil
		}); near {
			break
		}
		if time.Now().After(late) {
			t.Fatal("he does not get to the sign")
		}
	}

	// A guest from Beverly comes in there.
	guest := ask(salem, func(w *sim.World) (sim.TilePos, error) {
		id, err := sim.GuestArrives(sim.GuestArrival{Name: "Tobias Reed", Mark: sim.GuestMark{
			VillageID: beverly.id, VillageName: "Beverly",
			HomeActorID: "33333333-3333-4333-8333-333333333333", Trip: "44444444-4444-4444-8444-444444444444",
		}}, time.Now()).Fn(w)
		if err != nil {
			return sim.TilePos{}, err
		}
		return w.Actors[id.(sim.ActorID)].Pos, nil
	})
	if d := guest.Chebyshev(sim.TilePos{X: road.X + 3, Y: road.Y}); d != 1 {
		t.Errorf("the guest is %d tiles from the sign", d)
	}

	// He stays there for the next part, whatever his own day has for him.
	stay := func() {
		t.Helper()
		ask(salem, func(w *sim.World) (bool, error) {
			w.Actors[walker].State = sim.StateIdle
			_, err := sim.SetActorPosition(walker, road, time.Now()).Fn(w)
			return true, err
		})
	}

	// Beverly stops: no departure at once, and the sign follows after five minutes.
	beverly.stop()
	salem.untilWorldKnows(beverly.id, false)
	journey(sim.ErrRoadImpassable)
	says(salem, sign, "The Beverly road")
	if _, version := onTheMap(); version != openMap {
		t.Error("the map changes at once")
	}
	stay()
	fiveMinutesLater()
	says(salem, sign, "The Beverly road is impassable")
	there, version := onTheMap()
	if version == openMap || there.LeadsTo[0].Open || there.Note == nil {
		t.Errorf("on the map: %+v", there)
	}
	if knows := ask(salem, func(w *sim.World) (sim.RoadNews, error) { return w.Actors[walker].RoadNews[beverly.id], nil }); knows.Open || knows.AsOf.IsZero() || knows.ChangedAt.IsZero() {
		t.Errorf("he stands at the sign and knows %+v", knows)
	}

	// And back again. Beverly has its sign from its database, as it was.
	beverly = startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	says(beverly, signOfBeverly, "The Salem road")
	salem.untilWorldKnows(beverly.id, true)
	journey(nil)
	says(salem, sign, "The Beverly road is impassable")

	// Salem restarts now. Its sign says what it said, and then follows.
	salem.stop()
	salem = startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	says(salem, sign, "The Beverly road is impassable")
	salem.untilWorldKnows(beverly.id, true)
	fiveMinutesLater()
	says(salem, sign, "The Beverly road")
	if again, version := onTheMap(); version != openMap {
		t.Errorf("the map is another one than at first: %+v", again)
	}
}
