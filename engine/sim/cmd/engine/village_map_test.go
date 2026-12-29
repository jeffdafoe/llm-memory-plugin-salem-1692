package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

type seenMap struct {
	Village   string
	Connected bool
	Problem   string
	Map       *struct {
		Version string
		AsOf    time.Time `json:"as_of"`
		MapW    int       `json:"map_w"`
		MapH    int       `json:"map_h"`
		FirstX  int       `json:"first_x"`
		FirstY  int       `json:"first_y"`
		Names   []struct {
			Name    string
			Kind    string
			Area    villagemap.Rect
			LeadsTo []villagemap.Destination `json:"leads_to"`
			Note    *villagemap.Tile
		}
	}
}

// houseAsset is "House North (Small)" of the starter village. Not any asset of the category
// "structure" would do: the tent is one too, and the map leaves camps out (LLM-1647).
const houseAsset sim.AssetID = "177028b2-e591-4725-9d6d-e321c9f8d589"

// Two real engines and the real coordinator: each village has its own map there, with a new
// building after the next question, and also when the village is away (LLM-1612).
func TestMapsOfTwoVillages(t *testing.T) {
	t.Parallel()
	two := newTwoVillages(t)
	salem := startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	beverly := startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	salem.untilWorldKnows(beverly.id, true)

	see := func(e *connected) (seen seenMap) {
		t.Helper()
		two.look("/api/map?village="+e.name, &seen)
		return seen
	}
	until := func(e *connected, what string, is func(seenMap) bool) seenMap {
		t.Helper()
		for late := time.Now().Add(linkPatience); ; time.Sleep(20 * time.Millisecond) {
			seen := see(e)
			if seen.Map != nil && is(seen) {
				return seen
			}
			if time.Now().After(late) {
				t.Fatalf("%s: it did not happen: %s; %+v", e.name, what, seen)
			}
		}
	}
	has := func(seen seenMap, name string) bool {
		for _, n := range seen.Map.Names {
			if n.Name == name {
				return true
			}
		}
		return false
	}
	any := func(seenMap) bool { return true }
	first := until(beverly, "its first map", any)
	until(salem, "its first map", any)

	// Beverly gets more land, a house and a sign. Its map is not old yet, so it is not asked.
	sign, _ := beverly.putSign(salem.id)
	ask(beverly, func(w *sim.World) (bool, error) {
		grown, _, err := w.Terrain.Grow(sim.SideEast, 7, nil)
		if err != nil {
			return false, err
		}
		w.Terrain = grown
		made, err := sim.CreateVillageObject(houseAsset, 16, 16, "", "the test").Fn(w)
		if err != nil {
			return false, err
		}
		house := made.(sim.CreateObjectResult).Object.ID
		_, err = sim.SetVillageObjectDisplayName(house, "Goody <b>Nurse & Son").Fn(w)
		return true, err
	})
	if seen := see(beverly); seen.Map.Version != first.Map.Version {
		t.Error("a map that is not old was asked for")
	}
	older := func() {
		pgtest.Exec(t, two.coordinatorDSN, `UPDATE village_map SET as_of = as_of - interval '25 hours'`)
	}
	older()
	seen := until(beverly, "the new house", func(s seenMap) bool { return has(s, "Goody bNurse & Son") })
	salems := until(salem, "it is asked too", func(s seenMap) bool { return time.Since(s.Map.AsOf) < time.Hour })
	if seen.Map.MapW != first.Map.MapW+7 || salems.Map.MapW != first.Map.MapW || has(salems, "Goody bNurse & Son") {
		t.Errorf("the maps of the two: %d and %d tiles wide, and %d before", seen.Map.MapW, salems.Map.MapW, first.Map.MapW)
	}

	// The same names and pixels as on the village's own map.
	own := func(e *connected) *villagemap.Village {
		t.Helper()
		s := e.world.Published()
		m, err := villagemap.FromVillage(s.Terrain, s.Assets, s.VillageObjects, s.Structures, s.KnownVillages)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	for e, seen := range map[*connected]seenMap{salem: salems, beverly: seen} {
		m := own(e)
		land := m.Land()
		if (villagemap.Rect{X: seen.Map.FirstX, Y: seen.Map.FirstY, W: seen.Map.MapW, H: seen.Map.MapH}) != land || len(seen.Map.Names) != len(m.Names()) {
			t.Errorf("%s: %d names on %+v, want %d", e.name, len(seen.Map.Names), seen.Map, len(m.Names()))
		}
		want, err := m.Draw(villagemap.Options{Scale: 4})
		if err != nil {
			t.Fatal(err)
		}
		if got := picture(t, two.url, e.name); got.Bounds() != want.Bounds() || !slices.Equal(got.Pix, want.Pix) {
			t.Errorf("the picture of %s is not the one that the village draws", e.name)
		}
	}
	// The note at the sign, with the road as it is now.
	note := func(seen seenMap) string {
		t.Helper()
		for i, n := range own(beverly).Names() {
			if n.ID == string(sign) {
				if got := seen.Map.Names[i]; got.Note == nil || *got.Note != *n.Note {
					t.Errorf("the note: %+v", got)
				}
				return fmt.Sprintf("%+v", seen.Map.Names[i].LeadsTo)
			}
		}
		return "no sign"
	}
	if got := note(seen); got != fmt.Sprintf("%+v", []villagemap.Destination{{ID: salem.id, Name: "Salem", Open: true}}) {
		t.Errorf("the sign of Beverly leads to %s", got)
	}

	// Beverly is away, and its map is old.
	beverly.stop()
	beverly.untilNotSeen(func() bool { return see(beverly).Connected })
	older()
	away := see(beverly)
	if away.Map == nil || away.Map.Version != seen.Map.Version || time.Since(away.Map.AsOf) < 24*time.Hour {
		t.Errorf("while it is away: %+v", away)
	}
	if got := note(away); got != fmt.Sprintf("%+v", []villagemap.Destination{{ID: salem.id, Name: "Salem"}}) {
		t.Errorf("the sign of Beverly leads to %s", got)
	}
}

func (e *connected) untilNotSeen(is func() bool) {
	e.t.Helper()
	for late := time.Now().Add(linkPatience); is(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(late) {
			e.t.Fatalf("%s is still connected", e.name)
		}
	}
}

func picture(t *testing.T, url, village string) *image.Paletted {
	t.Helper()
	address := strings.TrimSuffix(strings.Replace(url, "ws:", "http:", 1), "/link")
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address+"/api/map.png?village="+village, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	file, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %v", resp.StatusCode, err)
	}
	img, err := png.Decode(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	return img.(*image.Paletted)
}

// Every village that is allowed has a map within the limits of the wire, also one whose
// ground is as wild as possible and whose things have long and odd names.
func TestMapForCoordinator(t *testing.T) {
	t.Parallel()
	dice := rand.New(rand.NewPCG(1, 2)) // the same land each time
	wild := func(w, h int) villagemap.Land {
		land := villagemap.Land{X: -5, W: w, H: h, Tiles: make([]byte, w*h)}
		for i := range land.Tiles {
			land.Tiles[i] = byte(1 + dice.IntN(9))
		}
		return land
	}
	things := []villagemap.Thing{
		{ID: "0", Name: "<>\n", Kind: villagemap.KindWell, Area: villagemap.Rect{W: 1, H: 1}},
		{ID: "1", Name: " The <i>Inn\u202e ", Kind: villagemap.KindBuilding, Area: villagemap.Rect{W: 2, H: 2}},
		{ID: "2", Name: strings.Repeat("ä", 200), Kind: villagemap.KindSign, Area: villagemap.Rect{W: 1, H: 1}, Note: &villagemap.Tile{X: 1}, LeadsTo: []villagemap.Destination{{ID: "a"}, {ID: "b"}}},
	}
	many := slices.Clone(things)
	for i := range 2 * wire.MaxMapNames {
		many = append(many, villagemap.Thing{ID: fmt.Sprint("m", i), Name: strings.Repeat("x", 100), Kind: villagemap.KindBuilding, Area: villagemap.Rect{X: i % 100, W: 1, H: 1}})
	}
	// Names that take more room than there is, of the most bytes that a character can have. The
	// picture keeps its room, and 374 of these fit beside it.
	long := slices.Clone(many)
	for i := range long[len(things):] {
		long[len(things)+i].Name = strings.Repeat("🏠", 100)
	}
	for _, tc := range []struct {
		w, h, names int
		things      []villagemap.Thing
	}{
		{1, 1, 2, things}, {260, 204, 2, things}, {512, 512, 2, things}, {sim.MaxMapSide, sim.MaxMapTiles / sim.MaxMapSide, 2, things},
		{256, sim.MaxMapSide, 2, things}, {512, 512, wire.MaxMapNames, many}, {512, 512, 374, long},
	} {
		v, err := villagemap.New(wild(tc.w, tc.h), tc.things)
		if err != nil {
			t.Fatal(err)
		}
		m, err := mapForCoordinator(v)
		if err != nil {
			t.Errorf("%d x %d: %v", tc.w, tc.h, err)
			continue
		}
		answer, _ := wire.Encode(m)
		frame, _ := wire.Encode(wire.Answer{Type: wire.TypeAnswer, ID: strings.Repeat("x", 16), Answer: answer})
		head, err := png.DecodeConfig(bytes.NewReader(m.PNG))
		if err != nil || len(m.PNG) > wire.MaxMapFile || len(frame) > wire.MaxFrame || head.Width != tc.w*m.Scale || head.Height != tc.h*m.Scale || m.Scale < 3 || len(m.Names) != tc.names {
			t.Errorf("%d x %d: scale %d, %d bytes, a frame of %d, %d names, %v", tc.w, tc.h, m.Scale, len(m.PNG), len(frame), len(m.Names), err)
		}
		sign := m.Names[len(m.Names)-1]
		if sign.Name != strings.Repeat("ä", 100) || sign.Note == nil || !slices.Equal(sign.LeadsTo, []string{"a", "b"}) {
			t.Errorf("the sign: %+v", sign)
		}
		if tc.names == 2 && m.Names[0].Name != "The iInn" {
			t.Errorf("the inn is called %q", m.Names[0].Name)
		}
		t.Logf("%d x %d: scale %d, %d KiB, a frame of %d KiB", tc.w, tc.h, m.Scale, len(m.PNG)>>10, len(frame)>>10)
	}
}
