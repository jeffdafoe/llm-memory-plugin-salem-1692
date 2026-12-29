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

// road_blockage_internal_test.go — LLM-1629. The rows of the walk table on the ticket. The
// clock is synctest's, as in road_signs_internal_test.go.

// blockWorld is signWorld with thick woods along the north and the west edge, 12 tiles deep,
// and a road out through each: the north road at x 0 to 1, and the west road at y 0 to 2. The
// north road is one tile wide at one place, 6 tiles from the edge. The nearest place to its
// sign has its middle one row farther out: beside the sign itself is open grass. post1 stands at the
// north road and post2 at the west road.
func blockWorld(t *testing.T) *World {
	t.Helper()
	w := signWorld(t)
	land := w.Terrain.Where()
	for y := land.Y; y < land.Y+land.H; y++ {
		for x := land.X; x < land.X+land.W; x++ {
			if y < land.Y+12 || x < land.X+12 {
				paint(w, x, y, TerrainThickWoods)
			}
		}
	}
	for d := range 20 {
		for n := range 3 {
			paint(w, land.X+d, n, TerrainDirt)
			if n < 2 {
				paint(w, n, land.Y+d, TerrainDirt)
			}
		}
	}
	paint(w, 1, land.Y+6, TerrainThickWoods)
	// A clearing in which each post stands.
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			paint(w, 3+dx, land.Y+8+dy, TerrainLightGrass)
			paint(w, land.X+8+dx, 4+dy, TerrainLightGrass)
		}
	}
	w.VillageObjects["post1"].Pos = TilePos{X: 3, Y: land.Y + 8}.Center()
	w.VillageObjects["post2"].Pos = TilePos{X: land.X + 8, Y: 4}.Center()
	door := 0
	w.Assets["house"] = &Asset{ID: "house", IsObstacle: true, FootprintLeft: 1, FootprintRight: 1, DoorOffsetX: &door, DoorOffsetY: &door}
	w.VillageObjects["tavern"].AssetID = "house"
	for id, look := range roadBlockLooks {
		a := &Asset{ID: id, Name: "Road " + string(look.Kind), Category: "road-blockage", DefaultState: "default", IsObstacle: true}
		before, after := (look.Width-1)/2, look.Width/2
		if look.WestEast {
			a.FootprintTop, a.FootprintBottom, a.FootprintLeft, a.FootprintRight = before, after, 1, 1
		} else {
			a.FootprintLeft, a.FootprintRight, a.FootprintTop, a.FootprintBottom = before, after, 1, 1
		}
		w.Assets[id] = a
	}
	w.Assets[RoadCutGrowthAssetID] = &Asset{ID: RoadCutGrowthAssetID, DefaultState: "default"}
	return w
}

func paint(w *World, x, y int, tile byte) { w.Terrain.Data[w.Terrain.Index(x, y)] = tile }

// lies is what lies on the roads: "washout 0,-130 1 wide".
func lies(w *World) []string {
	out := []string{}
	for _, o := range w.VillageObjects {
		if kind := o.RoadBlockage(); kind != "" {
			l := lineOf(o)
			out = append(out, fmt.Sprintf("%s %d,%d %d wide", kind, l.First.X, l.First.Y, l.Width))
		}
	}
	slices.Sort(out)
	return out
}

func liesNow(t *testing.T, w *World, what string, want ...string) {
	t.Helper()
	if got := lies(w); !slices.Equal(got, append([]string{}, want...)) {
		t.Errorf("%s: on the roads lies %q, want %q", what, got, want)
	}
}

// wayOut reports whether somebody finds a way from the tavern to a tile at the edge.
func wayOut(t *testing.T, w *World, edge TilePos) bool {
	t.Helper()
	grid, err := buildWalkGrid(w)
	if err != nil {
		t.Fatal(err)
	}
	return FindPath(grid, TilePos{X: 5, Y: 5}, edge) != nil
}

// closeRoad has a road that was open and is shut now, with a snowdrift on it: which of the
// others lies there is chosen by chance.
func closeRoad(t *testing.T, w *World, post VillageObjectID, id, name string) {
	t.Helper()
	w.SetVillageRoads([]VillageRoad{road(id, name, true, "a")}, true)
	tick(t, w)
	leadTo(t, w, post, id)
	tick(t, w)
	w.SetVillageRoads([]VillageRoad{road(id, name, false, "")}, true)
	// With snow on the village it is always a drift.
	w.Environment.SnowCoverX100 = 50 * 100
	w.Settings.SnowTierDusting, w.Settings.SnowTierLight, w.Settings.SnowTierDeep = 1, 20, 60
	wait(t, w, RoadNewsDelay)
}

// Rows 1, 2, 6, 7 and 11: the way is shut and open again, and the narrowest place is taken.
func TestAClosedRoadIsBlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		edge := TilePos{X: 0, Y: land.Y}
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "a")}, true)
		leadTo(t, w, "post1", beverlyID)
		tick(t, w)
		liesNow(t, w, "open")

		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, "")}, true)
		wait(t, w, RoadNewsDelay-RoadTickInterval)
		liesNow(t, w, "shut for less than five minutes")
		if !wayOut(t, w, edge) {
			t.Error("there is no way out while the road is open")
		}
		wait(t, w, RoadTickInterval)
		got := lies(w)
		if len(got) != 1 || !strings.HasSuffix(got[0], fmt.Sprintf(" 0,%d 2 wide", land.Y+5)) ||
			!strings.HasPrefix(got[0], "washout") && !strings.HasPrefix(got[0], "mire") {
			t.Fatalf("on the road lies %q", got)
		}
		if wayOut(t, w, edge) || !wayOut(t, w, TilePos{X: land.X, Y: 1}) {
			t.Error("the closed road can be walked, or the other one cannot")
		}
		id := w.VillageObjects["post1"].ID
		if w.BlockedRoads[id] == "" || w.BlockedRoads["post2"] != "" {
			t.Errorf("the signs: %v", w.BlockedRoads)
		}
		// Snow does not change what lies there, and nor does the time.
		w.Environment.SnowCoverX100 = 50 * 100
		wait(t, w, time.Hour)
		liesNow(t, w, "with snow", got...)
		// A restart reads it out of the save.
		w.BlockedRoads = nil
		w.loadBlockedRoads()
		if w.BlockedRoads[id] == "" {
			t.Error("after a restart the sign does not know")
		}

		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "b")}, true)
		wait(t, w, RoadNewsDelay)
		liesNow(t, w, "open again")
		if !wayOut(t, w, edge) || len(w.BlockedRoads) != 0 || len(w.VillageObjects) != 4 {
			t.Errorf("open again: %v, %d objects", w.BlockedRoads, len(w.VillageObjects))
		}
	})
}

// Rows 3 to 5: the growth over a road that was never open, and its stumps.
func TestTheGrowthIsCutOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		leadTo(t, w, "post1", beverlyID)
		tick(t, w)
		liesNow(t, w, "no road yet", fmt.Sprintf("growth 0,%d 2 wide", land.Y+5))
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "a")}, true)
		tick(t, w)
		liesNow(t, w, "open")
		stumps := func() (at []TilePos) {
			for _, o := range w.VillageObjects {
				if o.AssetID == RoadCutGrowthAssetID {
					at = append(at, o.Pos.Tile())
					if left := time.Until(o.ExpiresAt); left > roadStumpTime || left < roadStumpTime-time.Hour {
						t.Errorf("a stump stands for %v", left)
					}
				}
			}
			slices.SortFunc(at, func(a, b TilePos) int { return a.X - b.X })
			return at
		}
		if got := stumps(); !slices.Equal(got, []TilePos{{X: -1, Y: land.Y + 5}, {X: 2, Y: land.Y + 5}}) {
			t.Errorf("stumps at %v", got)
		}
		if !wayOut(t, w, TilePos{X: 0, Y: land.Y}) {
			t.Error("the stumps are in the way")
		}
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, "")}, true)
		wait(t, w, RoadNewsDelay)
		if len(lies(w)) != 1 || w.BlockedRoads["post1"] == RoadGrowth || len(stumps()) != 0 {
			t.Errorf("closed again: %q, stumps at %v", lies(w), stumps())
		}
		// A sign that goes leaves nothing behind (row 16).
		awayDo(t, w, DeleteVillageObject("post1"))
		tick(t, w)
		liesNow(t, w, "no sign")
		leadTo(t, w, "post2", ipswichID)
		tick(t, w)
		awayDo(t, w, DeleteVillageObject("post2"))
		tick(t, w)
		if liesNow(t, w, "no sign at the other road"); len(stumps()) != 0 {
			t.Error("nobody has cut anything there")
		}
	})
}

// Rows 12, 13 and 17 to 19.
func TestABlockageFollowsTheLand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		closeRoad(t, w, "post1", beverlyID, "Beverly")
		liesNow(t, w, "in the snow", fmt.Sprintf("snowdrift 0,%d 2 wide", land.Y+5))
		wait(t, w, 20*time.Minute)
		// The coordinator takes the road off its list: it is no road any more.
		w.SetVillageRoads(nil, true)
		wait(t, w, 2*RoadNewsDelay)
		if !w.KnownVillages[beverlyID].NoRoad {
			t.Fatal("there is a road")
		}
		liesNow(t, w, "off the list", fmt.Sprintf("snowdrift 0,%d 2 wide", land.Y+5))

		// The road gets wider beside it, and it stays where it is.
		paint(w, 1, land.Y+6, TerrainDirt)
		tick(t, w)
		if got := lies(w); len(got) != 1 || !strings.HasPrefix(got[0], "snowdrift 0,") || !strings.HasSuffix(got[0], " 2 wide") || wayOut(t, w, TilePos{Y: land.Y}) {
			t.Errorf("wider: %q", got)
		}
		snap := func() *Snapshot {
			return &Snapshot{Terrain: w.Terrain, Assets: w.Assets, VillageObjects: w.VillageObjects, Structures: w.Structures}
		}
		if why := snap().RoadCannotClose(w.VillageObjects["post1"]); why != "" {
			t.Errorf("it cannot be closed: %s", why)
		}
		// All the woods round it are cleared.
		was := slices.Clone(w.Terrain.Data)
		for y := land.Y; y < land.Y+12; y++ {
			for x := -20; x < 20; x++ {
				if x < 0 || x > 1 {
					paint(w, x, y, TerrainLightGrass)
				}
			}
		}
		tick(t, w)
		liesNow(t, w, "open land")
		if why := snap().RoadCannotClose(w.VillageObjects["post1"]); !strings.Contains(why, "walk around") {
			t.Errorf("the owner reads %q", why)
		}
		w.Terrain.Data = was
		tick(t, w)
		// Spring comes.
		w.Environment.SnowCoverX100, w.Settings.VillageMonthOverride = 0, 1
		for _, o := range w.VillageObjects {
			if o.RoadBlockage() != "" {
				w.removeRoadBlockage(o, time.Now())
			}
		}
		w.placeRoadBlockage(roadLine{First: TilePos{X: 0, Y: land.Y + 4}, Width: 2}, RoadSnowdrift, time.Now())
		tick(t, w)
		liesNow(t, w, "January without snow", fmt.Sprintf("snowdrift 0,%d 2 wide", land.Y+4))
		w.Settings.VillageMonthOverride = 4
		tick(t, w)
		liesNow(t, w, "April", fmt.Sprintf("washout 0,%d 2 wide", land.Y+4))
		if w.BlockedRoads["post1"] != RoadWashout {
			t.Errorf("the sign: %v", w.BlockedRoads)
		}

		// The land grows, and the sign is far from the new edge. Then that is taken back, which
		// is refused for a thing that stands there.
		grown, _, err := w.Terrain.Grow(SideNorth, 12, nil)
		if err != nil {
			t.Fatal(err)
		}
		small := w.Terrain
		w.placeRoadBlockage(roadLine{First: TilePos{X: 0, Y: land.Y - 3}, Width: 2}, RoadMire, time.Now())
		awayDo(t, w, SetTerrain(grown))
		if err := landInUse(w, small.Area); err != nil {
			t.Errorf("the growth cannot be taken back: %v", err)
		}
		tick(t, w)
		liesNow(t, w, "grown")
		if why := snap().RoadCannotClose(w.VillageObjects["post1"]); !strings.Contains(why, "no road leaves the map") {
			t.Errorf("the owner reads %q", why)
		}
		// The owner is told to move that sign, and not the one in the west (LLM-1618).
		leadTo(t, w, "post2", ipswichID)
		if left := SignsLeftBehind(small, grown, w.VillageObjects); len(left) != 1 || left[0].ID != "post1" {
			t.Errorf("left behind: %v", left)
		}
		// A sign three rows from the edge is still at the end of the road after five more rows.
		near := *w.VillageObjects["post1"]
		near.Pos = TilePos{X: 2, Y: land.Y + 3}.Center()
		for rows, want := range map[int]int{5: 0, 6: 1} {
			grown, _, err := small.Grow(SideNorth, rows, nil)
			if err != nil {
				t.Fatal(err)
			}
			if left := SignsLeftBehind(small, grown, map[VillageObjectID]*VillageObject{near.ID: &near}); len(left) != want {
				t.Errorf("%d rows leave %d signs behind, want %d", rows, len(left), want)
			}
		}
		// Who comes from Beverly still arrives at the sign where it stands.
		if at, ok := arrivalPlace(w, bnActor("tavern", ""), beverlyID); !ok || at.Chebyshev(w.VillageObjects["post1"].Pos.Tile()) > 1 {
			t.Errorf("arrives at %v %v", at, ok)
		}
		// The sign is moved to the road's new end, and the closed road is closed again.
		awayDo(t, w, MoveVillageObject("post1", TilePos{X: 2}.Center().X, TilePos{Y: grown.Y + 6}.Center().Y))
		tick(t, w)
		if got := lies(w); !slices.Contains(got, fmt.Sprintf("growth 0,%d 2 wide", grown.Y+5)) || wayOut(t, w, TilePos{Y: grown.Y}) {
			t.Errorf("moved to the new end: %q", got)
		}
		if err := landInUse(w, small.Area); err == nil || !strings.Contains(err.Error(), "Beverly road") {
			t.Errorf("the sign is not in the way: %v", err)
		}
	})
}

// Rows 14, 15 and 20 to 22.
func TestSignsAndTheRoadTheyStandAt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		north := fmt.Sprintf("snowdrift 0,%d 2 wide", land.Y+5)
		closeRoad(t, w, "post1", beverlyID, "Beverly")
		liesNow(t, w, "one sign", north)
		var object VillageObjectID
		for id, o := range w.VillageObjects {
			if o.RoadBlockage() != "" {
				object = id
			}
		}
		// Along the same road.
		awayDo(t, w, MoveVillageObject("post1", TilePos{X: 2}.Center().X, TilePos{Y: land.Y + 8}.Center().Y))
		tick(t, w)
		if liesNow(t, w, "moved a little", north); w.VillageObjects[object] == nil {
			t.Error("it is another object")
		}
		// To the west road, with its kind, though the snow is gone.
		w.Environment.SnowCoverX100, w.Settings.VillageMonthOverride = 0, 1
		at := TilePos{X: land.X + 7, Y: 5}.Center()
		awayDo(t, w, MoveVillageObject("post1", at.X, at.Y))
		tick(t, w)
		if got := lies(w); len(got) != 1 || !strings.HasPrefix(got[0], "snowdrift -") || !strings.HasSuffix(got[0], ",0 3 wide") {
			t.Errorf("at the other road: %q", got)
		}
		if !wayOut(t, w, TilePos{Y: land.Y}) || wayOut(t, w, TilePos{X: land.X, Y: 1}) {
			t.Error("the wrong road is closed")
		}
		// A second sign at the west road leads to a village that can be reached.
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, ""), road(ipswichID, "Ipswich", true, "i")}, true)
		leadTo(t, w, "post2", ipswichID)
		tick(t, w)
		liesNow(t, w, "one of two signs is open")
		// Both shut: one thing for both.
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, ""), road(ipswichID, "Ipswich", false, "")}, true)
		wait(t, w, RoadNewsDelay)
		if got := lies(w); len(got) != 1 || w.BlockedRoads["post1"] == "" || w.BlockedRoads["post1"] != w.BlockedRoads["post2"] {
			t.Errorf("both shut: %q, %v", got, w.BlockedRoads)
		}
		// One sign for two villages, and one of them can be reached.
		awayDo(t, w, SetRoadSign("post1", []string{beverlyID, ipswichID}, true, time.Now()))
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, ""), road(ipswichID, "Ipswich", true, "j")}, true)
		wait(t, w, RoadNewsDelay)
		liesNow(t, w, "one of two villages is open")
	})
}

// Row 24, and what a blockage may never do: shut somebody off from a place.
func TestNothingIsShutOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		// A clearing behind the narrow place, with a well in it.
		for y := land.Y + 3; y < land.Y+6; y++ {
			for x := 2; x < 6; x++ {
				paint(w, x, y, TerrainLightGrass)
			}
		}
		w.VillageObjects["well"] = &VillageObject{ID: "well", AssetID: "a", DisplayName: "Old Well", Pos: TilePos{X: 4, Y: land.Y + 4}.Center()}
		closeRoad(t, w, "post1", beverlyID, "Beverly")
		liesNow(t, w, "past the well", fmt.Sprintf("snowdrift 0,%d 2 wide", land.Y+1))
		// A house right at the edge. Then there is no place at all.
		bnPlace(w, "hut", "Hut", 0)
		w.VillageObjects["hut"].Pos = TilePos{X: 1, Y: land.Y}.Center()
		w.VillageObjects["hut"].AssetID = "hut"
		x, y := 0, 0
		w.Assets["hut"] = &Asset{ID: "hut", IsObstacle: true, DoorOffsetX: &x, DoorOffsetY: &y}
		tick(t, w)
		liesNow(t, w, "a hut at the edge")
		delete(w.VillageObjects, "hut")
		delete(w.Structures, "hut")
		tick(t, w)
		if len(lies(w)) != 1 {
			t.Error("the hut is gone, and the road is open")
		}

		// A bridge at the narrow place: it lies elsewhere.
		w2 := blockWorld(t)
		w2.Assets["bridge"] = &Asset{ID: "bridge", IsPassage: true}
		w2.VillageObjects["bridge"] = &VillageObject{ID: "bridge", AssetID: "bridge", Pos: TilePos{X: 0, Y: land.Y + 6}.Center()}
		closeRoad(t, w2, "post1", beverlyID, "Beverly")
		if got := lies(w2); len(got) != 1 || !strings.HasSuffix(got[0], "2 wide") {
			t.Errorf("with a bridge: %q", got)
		}
	})
}

// Rows 1, 9, 25, 27 and 28: nobody is caught, and a walk ends well.
func TestNobodyIsShutIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		put := func(id ActorID, x, y int) *Actor {
			a := &Actor{ID: id, DisplayName: string(id), Pos: TilePos{X: x, Y: y}, Kind: KindNPCShared}
			w.Actors[id] = a
			w.outdoorActors[id] = struct{}{}
			return a
		}
		behind, on, near := put("behind", 0, land.Y+1), put("on", 0, land.Y+6), put("near", 0, land.Y+7)
		comer := put("comer", 0, land.Y+3)
		awayDo(t, w, MoveActor("comer", NewStructureEnterDestination("tavern"), true, time.Now()))
		walker, leaver := put("walker", 1, land.Y+15), put("leaver", 0, land.Y+16)
		awayDo(t, w, MoveActor("walker", NewPositionDestination(TilePos{X: 0, Y: land.Y}), true, time.Now()))
		leaver.VisitorState = &VisitorState{Phase: VisitorPhaseDeparting, ExpiresAt: time.Now().Add(time.Hour)}
		awayDo(t, w, MoveActor("leaver", NewPositionDestination(TilePos{X: 0, Y: land.Y}), true, time.Now()))
		w.Environment.Carts = map[CartID]*Cart{"ox": {ID: "ox", Kind: CartKindOx, At: TilePos{X: 0, Y: land.Y + 2}, Facing: "north"}}

		closeRoad(t, w, "post1", beverlyID, "Beverly")
		liesNow(t, w, "closed", fmt.Sprintf("snowdrift 0,%d 2 wide", land.Y+5))
		if near.Pos != (TilePos{X: 0, Y: land.Y + 7}) {
			t.Errorf("he stood on the near side and is at %v", near.Pos)
		}
		seen := map[TilePos]ActorID{}
		for _, a := range []*Actor{behind, on, near, comer} {
			if other, taken := seen[a.Pos]; taken || a.Pos.Y <= land.Y+6 || a.Pos.Y > land.Y+10 || !wayOut(t, w, a.Pos) {
				t.Errorf("%s is at %v (%s is there too)", a.ID, a.Pos, other)
			}
			seen[a.Pos] = a.ID
		}
		if at := w.Environment.Carts["ox"].At; at.Y <= land.Y+6 || at.Y > land.Y+25 {
			t.Errorf("the cart is at %v", at)
		}
		if leaver.MoveIntent == nil || leaver.MoveIntent.Destination.Position.X != land.X {
			t.Errorf("the traveler goes to %+v, want the west road", leaver.MoveIntent)
		}
		if m := comer.MoveIntent; comer.Pos.Y <= land.Y+6 || m == nil || *m.Destination.StructureID != "tavern" {
			t.Errorf("who was coming in is at %v with %+v", comer.Pos, m)
		}
		for range 5 {
			awayDo(t, w, EvaluateLocomotion(time.Now()))
		}
		if walker.MoveIntent != nil || walker.Pos.Y <= land.Y+6 {
			t.Errorf("the walk goes on at %v: %+v", walker.Pos, walker.MoveIntent)
		}
		// Somebody is put behind it in another way.
		on.Pos = TilePos{X: 0, Y: land.Y}
		tick(t, w)
		if on.Pos.Y <= land.Y+6 {
			t.Errorf("he is shut in at %v", on.Pos)
		}
	})
}

// Row 27: a cart that somebody leads out of the village when the road closes behind them.
func TestACartIsLedOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		amos := &Actor{ID: "amos", DisplayName: "Amos", Kind: KindNPCShared, Pos: TilePos{X: 0, Y: land.Y + 5}}
		w.Actors["amos"], w.outdoorActors["amos"] = amos, struct{}{}
		w.Environment.Carts = map[CartID]*Cart{"c": {ID: "c", Kind: CartKindHorse, At: TilePos{X: 0, Y: land.Y + 4}, Facing: "north"}}
		awayDo(t, w, DriveCart("amos", "c", TilePos{X: 0, Y: land.Y}, time.Now()))
		if w.Environment.Carts["c"].Driver != "amos" {
			t.Fatal("he does not lead it")
		}
		closeRoad(t, w, "post1", beverlyID, "Beverly")
		c := w.Environment.Carts["c"]
		if c.Driver != "" || c.At.Y <= land.Y+6 || amos.MoveIntent != nil || amos.Pos.Y <= land.Y+6 || amos.Pos.Chebyshev(c.At) > cartReachTiles {
			t.Errorf("the cart %+v, Amos at %v with %+v", c, amos.Pos, amos.MoveIntent)
		}
		if !wayOut(t, w, amos.Pos) {
			t.Error("he cannot get to the village")
		}
	})
}

// What a player reads who wants to go on.
func TestWordsAtAClosedRoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		closeRoad(t, w, "post1", beverlyID, "Beverly")
		s := &Snapshot{Terrain: w.Terrain, Assets: w.Assets, VillageObjects: w.VillageObjects, KnownVillages: w.KnownVillages, BlockedRoads: w.BlockedRoads}
		const drift = "The Beverly road is impassable. A wall of drifted snow lies across it there."
		if code, words := s.BeyondTheEdge(TilePos{X: 0, Y: land.Y - 1}); code != EdgeRoad || words != drift {
			t.Errorf("beyond the edge: %s %q", code, words)
		}
		for y, want := range map[int]string{0: drift, 5: drift, 6: drift, 7: "", 20: ""} {
			if got := s.BehindClosedRoad(TilePos{X: 0, Y: land.Y + y}); got != want {
				t.Errorf("row %d: %q", y, got)
			}
		}
		if got := s.BehindClosedRoad(TilePos{X: 9, Y: land.Y + 3}); got != "" {
			t.Errorf("in the woods: %q", got)
		}
		for _, kind := range roadBlockKinds {
			if kind.Scene() == "" || kind.Short() == "" {
				t.Errorf("%s has no words", kind)
			}
		}
		if !saysHowTheRoadIs("The Beverly road is snowed in", "Beverly") {
			t.Error("the talk of it is not understood")
		}
	})
}

// Rows 25 and 26: a traveler still comes in, by another road or on the near side.
func TestTravelersAtAClosedRoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		comes := func(what string, want func(TilePos) bool) {
			t.Helper()
			grid, err := buildWalkGrid(w)
			if err != nil {
				t.Fatal(err)
			}
			seen := map[TilePos]bool{}
			for seed := range int64(40) {
				at, ok := pickVisitorEdgeTileFor(w, grid, "tavern", TilePos{}, rand.New(rand.NewSource(seed)))
				if !ok || !want(at) {
					t.Fatalf("%s: he comes in at %v, %v", what, at, ok)
				}
				seen[at] = true
			}
			if len(seen) < 2 {
				t.Errorf("%s: always at %v", what, seen)
			}
		}
		comes("both open", func(p TilePos) bool { return p.Y == land.Y || p.X == land.X })
		closeRoad(t, w, "post1", beverlyID, "Beverly")
		comes("the north road closed", func(p TilePos) bool { return p.X == land.X })
		leadTo(t, w, "post2", ipswichID)
		tick(t, w)
		if len(lies(w)) != 2 {
			t.Fatalf("%q", lies(w))
		}
		comes("both closed", func(p TilePos) bool { return (p.Y > land.Y+6 || p.X > land.X) && wayOut(t, w, p) })

		// The road ends where it is closed, and there is only grass on the near side.
		was := slices.Clone(w.Terrain.Data)
		for i, b := range w.Terrain.Data {
			if p := w.Terrain.Tile(i); b == TerrainDirt && p.Y > land.Y+6 && p.X > land.X+7 {
				w.Terrain.Data[i] = TerrainLightGrass
			}
		}
		comes("closed, and no street", func(p TilePos) bool { return wayOut(t, w, p) })
		w.Terrain.Data = was

		// Whoever comes home from Beverly stands at its sign.
		home := &Actor{ID: "home", HomeStructureID: "tavern"}
		if at, ok := arrivalPlace(w, home, beverlyID); !ok || at.Chebyshev(w.VillageObjects["post1"].Pos.Tile()) != 1 {
			t.Errorf("he comes home at %v, %v", at, ok)
		}
	})
}

// A closed road at the very edge does not hide an open one on the same side.
func TestAnOpenRoadBesideAClosedOne(t *testing.T) {
	w := blockWorld(t)
	land := w.Terrain.Where()
	for d := range 12 {
		paint(w, 30, land.Y+d, TerrainDirt)
		for y := range 3 {
			paint(w, land.X+d, y, TerrainThickWoods) // no west road
		}
	}
	w.placeRoadBlockage(roadLine{First: TilePos{X: 0, Y: land.Y}, Width: 2}, RoadMire, time.Now())
	grid, err := buildWalkGrid(w)
	if err != nil {
		t.Fatal(err)
	}
	byIt := 0
	for seed := range int64(20) {
		at, ok := pickVisitorEdgeTileFor(w, grid, "tavern", TilePos{}, rand.New(rand.NewSource(seed)))
		if !ok || at.X < 2 && at.X >= 0 {
			t.Fatalf("he comes in at %v, %v", at, ok)
		}
		if at == (TilePos{X: 30, Y: land.Y}) {
			byIt++
		}
	}
	if byIt == 0 {
		t.Error("nobody comes by the open road")
	}
}

// Two roads that lie close together, each with a mire: the words are those of the right one.
// And two roads that leave the village as one: the owner reads why the closed one stays free.
func TestTwoRoadsCloseTogether(t *testing.T) {
	w := blockWorld(t)
	land := w.Terrain.Where()
	for d := range 12 {
		paint(w, 7, land.Y+d, TerrainDirt)
		paint(w, 8, land.Y+d, TerrainDirt)
	}
	for dx := range 3 {
		paint(w, 9+dx, land.Y+8, TerrainLightGrass)
	}
	w.VillageObjects["post2"].Pos = TilePos{X: 10, Y: land.Y + 8}.Center()
	w.VillageObjects["post1"].LeadsTo, w.VillageObjects["post2"].LeadsTo = []string{beverlyID}, []string{ipswichID}
	snap := func() *Snapshot {
		return &Snapshot{Terrain: w.Terrain, Assets: w.Assets, VillageObjects: w.VillageObjects, Structures: w.Structures, KnownVillages: w.KnownVillages, BlockedRoads: w.BlockedRoads}
	}
	w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly"}, ipswichID: {Name: "Ipswich"}}
	w.placeRoadBlockage(roadLine{First: TilePos{X: 0, Y: land.Y + 6}, Width: 1}, RoadMire, time.Now())
	w.placeRoadBlockage(roadLine{First: TilePos{X: 7, Y: land.Y + 6}, Width: 2}, RoadMire, time.Now())
	w.settleRoadBlockages(time.Now())
	if got := lies(w); len(got) != 2 || len(w.BlockedRoads) != 2 {
		t.Fatalf("on the roads lies %q, %v", got, w.BlockedRoads)
	}
	for x, name := range map[int]string{0: "Beverly", 7: "Ipswich", 8: "Ipswich"} {
		if got := snap().BehindClosedRoad(TilePos{X: x, Y: land.Y + 2}); !strings.HasPrefix(got, "The "+name+" road is impassable.") {
			t.Errorf("at x %d: %q", x, got)
		}
	}
	// The second road joins the first behind its narrow place, and is open.
	for y := land.Y + 5; y < land.Y+12; y++ {
		paint(w, 7, y, TerrainThickWoods)
		paint(w, 8, y, TerrainThickWoods)
	}
	for x := range 7 {
		paint(w, x, land.Y+3, TerrainDirt)
	}
	for y := range 3 {
		paint(w, 0, land.Y+y, TerrainDirt)
		paint(w, 1, land.Y+y, TerrainThickWoods)
	}
	w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly"}, ipswichID: {Name: "Ipswich", Open: true}}
	if why := snap().RoadCannotClose(w.VillageObjects["post1"]); why != "" {
		t.Errorf("it can be closed farther out: %q", why)
	}
	for y := range 3 { // now the first road is four tiles wide there
		for x := -2; x < 2; x++ {
			paint(w, x, land.Y+y, TerrainDirt)
		}
	}
	if why := snap().RoadCannotClose(w.VillageObjects["post1"]); !strings.Contains(why, "another road, which is open") {
		t.Errorf("the owner reads %q", why)
	}
}

// One road opens for the first time in the moment in which the sign of another one closes.
func TestOneRoadOpensAndAnotherCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		land := w.Terrain.Where()
		closeRoad(t, w, "post2", ipswichID, "Ipswich") // the snow is there now
		w.removeRoadBlockage(w.VillageObjects[func() VillageObjectID {
			for id, o := range w.VillageObjects {
				if o.RoadBlockage() != "" {
					return id
				}
			}
			return ""
		}()], time.Now())
		leadTo(t, w, "post1", beverlyID)
		w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly", NoRoad: true}, ipswichID: {Name: "Ipswich", Open: true}}
		w.settleRoadBlockages(time.Now())
		liesNow(t, w, "before", fmt.Sprintf("growth 0,%d 2 wide", land.Y+5))
		w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly", Open: true}, ipswichID: {Name: "Ipswich"}}
		w.settleRoadBlockages(time.Now())
		stumps := 0
		for _, o := range w.VillageObjects {
			if o.AssetID == RoadCutGrowthAssetID {
				stumps++
			}
		}
		if got := lies(w); len(got) != 1 || !strings.HasPrefix(got[0], "snowdrift -") || stumps != 2 {
			t.Errorf("on the roads lies %q, with %d stumps", got, stumps)
		}
	})
}

// gates is a village in two halves, the second one south of row. One or two ways join them,
// and beside each a road runs out to the north edge. A road is too wide to be closed but in
// the gate where it meets the way, so closing it there closes the way too.
func gates(t *testing.T, ways int) (w *World, row int) {
	t.Helper()
	w = blockWorld(t)
	land := w.Terrain.Where()
	row = land.Y + 30
	for y := land.Y; y < land.Y+land.H; y++ {
		for x := land.X; x < land.X+land.W; x++ {
			tile := TerrainThickWoods
			inside := func(x0, x1, y0, y1 int) bool { return x >= x0 && x <= x1 && y >= y0 && y <= y1 }
			second := func(x0, x1, y0, y1 int) bool { return ways > 1 && inside(x0, x1, y0, y1) }
			switch {
			case y > row+1, inside(2, 20, row-20, row-8): // the two halves
				tile = TerrainLightGrass
			case inside(2, 2, row-7, row-1), second(20, 20, row-7, row-1): // the ways
				tile = TerrainLightGrass
			case inside(-3, 0, land.Y, row-2), inside(0, 0, row-1, row-1), inside(0, 2, row, row+1),
				second(22, 25, land.Y, row-2), second(22, 22, row-1, row-1), second(20, 22, row, row+1): // the roads and the gates
				tile = TerrainDirt
			}
			paint(w, x, y, tile)
		}
	}
	w.VillageObjects["post1"].Pos = TilePos{X: -5, Y: land.Y + 3}.Center()
	w.VillageObjects["post1"].LeadsTo = []string{beverlyID}
	w.VillageObjects["post2"].Pos = TilePos{X: 27, Y: land.Y + 3}.Center()
	if ways > 1 {
		w.VillageObjects["post2"].LeadsTo = []string{ipswichID}
	}
	w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly"}, ipswichID: {Name: "Ipswich"}}
	return w, row
}

// Closing a road never parts the village: not one road alone, and not two together.
func TestClosedRoadsDoNotPartTheVillage(t *testing.T) {
	for ways := 1; ways <= 2; ways++ {
		w, row := gates(t, ways)
		for beat := range 2 { // the second beat judges what lies there already
			w.settleRoadBlockages(time.Now())
			got := lies(w)
			if len(got) != ways-1 || ways > 1 && !strings.HasSuffix(got[0], fmt.Sprintf(" 0,%d 3 wide", row)) || !wayOut(t, w, TilePos{X: 10, Y: row - 10}) {
				t.Errorf("%d ways, beat %d: on the roads lies %q", ways, beat, got)
			}
		}
	}
}

// A road that is parted at the edge by a strip of grass is two ends, and one thing closes both.
func TestOneThingClosesAPartedRoad(t *testing.T) {
	w := blockWorld(t)
	land := w.Terrain.Where()
	for y := land.Y; y < land.Y+9; y++ {
		for x := -6; x < 9; x++ {
			switch {
			case y > land.Y+2 || x == 1:
				paint(w, x, y, TerrainLightGrass)
			case x == 0 || x == 2:
				paint(w, x, y, TerrainDirt)
			default:
				paint(w, x, y, TerrainThickWoods)
			}
		}
	}
	w.VillageObjects["post1"].Pos = TilePos{X: -2, Y: land.Y + 4}.Center()
	w.VillageObjects["post2"].Pos = TilePos{X: 4, Y: land.Y + 4}.Center()
	w.VillageObjects["post1"].LeadsTo, w.VillageObjects["post2"].LeadsTo = []string{beverlyID}, []string{ipswichID}
	w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly"}, ipswichID: {Name: "Ipswich"}}
	for beat := range 2 {
		w.settleRoadBlockages(time.Now())
		if got := lies(w); len(got) != 1 || !strings.HasSuffix(got[0], fmt.Sprintf(" 0,%d 3 wide", land.Y+1)) || len(w.BlockedRoads) != 2 {
			t.Errorf("beat %d: on the roads lies %q, %v", beat, got, w.BlockedRoads)
		}
	}
}

// The sign of a road that was never open is taken away in the moment in which another road
// closes: that one does not get the growth.
func TestGrowthStaysWithItsSign(t *testing.T) {
	w := blockWorld(t)
	w.Settings.SnowTierDusting, w.Settings.SnowTierLight, w.Settings.SnowTierDeep = 1, 20, 60
	w.Environment.SnowCoverX100 = 50 * 100
	w.VillageObjects["post1"].LeadsTo, w.VillageObjects["post2"].LeadsTo = []string{beverlyID}, []string{ipswichID}
	w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly", NoRoad: true}, ipswichID: {Name: "Ipswich", Open: true}}
	w.settleRoadBlockages(time.Now())
	if w.BlockedRoads["post1"] != RoadGrowth {
		t.Fatal(w.BlockedRoads)
	}
	awayDo(t, w, DeleteVillageObject("post1"))
	w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly", NoRoad: true}, ipswichID: {Name: "Ipswich"}}
	w.settleRoadBlockages(time.Now())
	if got := lies(w); len(got) != 1 || w.BlockedRoads["post2"] != RoadSnowdrift {
		t.Errorf("on the roads lies %q, %v", got, w.BlockedRoads)
	}
	// A sign that led to a village without a road leads to one with a closed road now.
	w.VillageObjects["post2"].LeadsTo = []string{beverlyID}
	w.BlockedRoads = nil
	for _, o := range w.VillageObjects {
		if o.RoadBlockage() != "" {
			w.removeRoadBlockage(o, time.Now())
		}
	}
	w.settleRoadBlockages(time.Now())
	if w.BlockedRoads["post2"] != RoadGrowth {
		t.Error(w.BlockedRoads)
	}
	w.VillageObjects["post2"].LeadsTo = []string{ipswichID}
	w.settleRoadBlockages(time.Now())
	if got := lies(w); len(got) != 1 || w.BlockedRoads["post2"] != RoadSnowdrift {
		t.Errorf("led elsewhere: %q, %v", got, w.BlockedRoads)
	}
}

// A road that is wider beside the middle row, or goes a step aside there: nobody can stand on
// what lies there, in none of its rows.
func TestNobodyStandsInThePicture(t *testing.T) {
	for name, rows := range map[string][3][2]int{
		"narrow in the middle": {{-1, 1}, {0, 0}, {-1, 1}},
		"a step aside":         {{0, 1}, {0, 1}, {1, 2}},
		"two steps":            {{0, 0}, {0, 1}, {1, 2}},
	} {
		w := blockWorld(t)
		land := w.Terrain.Where()
		for y := land.Y; y < land.Y+12; y++ {
			for x := -6; x < 9; x++ {
				tile := TerrainThickWoods
				in := [2]int{-3, 3} // too wide everywhere else
				if n := y - (land.Y + 4); n >= 0 && n < 3 {
					in = rows[n]
				}
				if x >= in[0] && x <= in[1] {
					tile = TerrainDirt
				}
				paint(w, x, y, tile)
			}
		}
		w.VillageObjects["post1"].Pos = TilePos{X: 5, Y: land.Y + 7}.Center()
		w.VillageObjects["post1"].LeadsTo = []string{beverlyID}
		w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly"}}
		w.settleRoadBlockages(time.Now())
		grid, err := buildWalkGrid(w)
		if err != nil {
			t.Fatal(err)
		}
		if len(lies(w)) != 1 || wayOut(t, w, TilePos{Y: land.Y}) {
			t.Errorf("%s: on the road lies %q", name, lies(w))
		}
		for y := land.Y + 4; y < land.Y+7; y++ {
			for x := -6; x < 9; x++ {
				if grid.CanWalk(x, y) {
					t.Errorf("%s: one can stand at (%d,%d)", name, x, y-land.Y)
				}
			}
		}
	}
}

// Nobody but the engine changes one.
func TestTheOwnerCannotTouchABlockage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := blockWorld(t)
		closeRoad(t, w, "post1", beverlyID, "Beverly")
		var o *VillageObject
		for _, one := range w.VillageObjects {
			if one.RoadBlockage() != "" {
				o = one
			}
		}
		before := *o
		for name, c := range map[string]Command{
			"move": MoveVillageObject(o.ID, 0, 0), "delete": DeleteVillageObject(o.ID), "own": SetVillageObjectOwner(o.ID, ""),
			"state": SetVillageObjectState(o.ID, "other"), "name": SetVillageObjectDisplayName(o.ID, "Mine"), "tag": AddVillageObjectTag(o.ID, "well"),
			"untag": RemoveVillageObjectTag(o.ID, "well"), "refresh": SetVillageObjectRefreshes(o.ID, nil), "policy": SetVillageObjectEntryPolicy(o.ID, EntryPolicyOpen),
			"loiter": SetVillageObjectLoiterOffset(o.ID, nil, nil), "look": SetObjectLook(o.ID, nil),
			"create": CreateVillageObject(o.AssetID, 0, 0, "", "jeff"), "attach": CreateVillageObject("a", 0, 0, o.ID, "jeff"),
		} {
			if _, err := c.Fn(w); !errors.Is(err, ErrRoadBlockage) {
				t.Errorf("%s: %v", name, err)
			}
		}
		if o.Pos != before.Pos || o.DisplayName != "" || PublicWorksKind(o) != "" || o.Attributable() {
			t.Errorf("it is %+v", o)
		}
	})
}

// Row 29, and a database without the assets.
func TestAVillageWithoutSignsHasNoBlockage(t *testing.T) {
	w := blockWorld(t)
	tick(t, w)
	if len(w.VillageObjects) != 4 || w.BlockedRoads != nil {
		t.Errorf("%d objects, %v", len(w.VillageObjects), w.BlockedRoads)
	}
	for id := range roadBlockLooks {
		delete(w.Assets, id)
	}
	leadTo(t, w, "post1", beverlyID)
	tick(t, w)
	if len(w.VillageObjects) != 4 || w.BlockedRoads != nil {
		t.Errorf("without assets: %d objects, %v", len(w.VillageObjects), w.BlockedRoads)
	}
}

func TestNewRoadBlockKind(t *testing.T) {
	end := &roadEnd{signs: []*VillageObject{{LeadsTo: []string{beverlyID, ipswichID}}}}
	none, shut := KnownVillage{NoRoad: true}, KnownVillage{}
	for _, c := range []struct {
		beverly, ipswich KnownVillage
		snow             SnowTier
		roll             float64
		want             RoadBlockKind
	}{
		{none, none, SnowTierDeep, 0, RoadGrowth},
		{none, shut, SnowTierNone, 0, RoadWashout},
		{shut, shut, SnowTierDusting, 0.9, RoadMire},
		{shut, shut, SnowTierLight, 0.9, RoadSnowdrift},
		{shut, shut, SnowTierDeep, 0, RoadSnowdrift},
	} {
		if got := newRoadBlockKind(end, map[string]KnownVillage{beverlyID: c.beverly, ipswichID: c.ipswich}, c.snow, c.roll); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	for id, look := range roadBlockLooks {
		o := &VillageObject{AssetID: id, Pos: TilePos{X: -3, Y: 7}.Center()}
		if l := lineOf(o); l.anchor() != o.Pos.Tile() || l.Width != look.Width || l.WestEast != look.WestEast {
			t.Errorf("%s: %+v", id, l)
		}
	}
	if len(roadBlockLooks) != 24 {
		t.Errorf("%d assets", len(roadBlockLooks))
	}
}
