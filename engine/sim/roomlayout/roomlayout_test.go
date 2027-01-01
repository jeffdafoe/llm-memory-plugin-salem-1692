package roomlayout

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

const tavern = "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
const inn = "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
const workshop = "019e0e3c-56fb-71a2-96b3-0f0740b6077b"
const mill = "b6f5fdfb-ca48-492d-978e-55239b8e53a1"
const meetingHouse = "019d9dd0-27db-728f-843a-5c9276b340d1"
const ciderMill = "019d98b1-5e4d-73fa-9fd3-21b119c37965"

func TestSeedParses(t *testing.T) {
	// The Inn's room is its footprint; the Tavern's runs on west of the stairs
	// (LLM-1213), a row deeper for the strip in front of the near benches
	// (LLM-1356); the Workshop has its own shop (LLM-1246), the Mill its stone
	// floor (LLM-1258), two rows deeper for the stage across its back; the
	// Meeting House its great room (LLM-1304), its building's footprint; the cider mill
	// one room with its press and its kegs (LLM-1561).
	for id, size := range map[string][2]int{tavern: {18, 8}, inn: {8, 7}, workshop: {7, 7}, mill: {10, 9}, meetingHouse: {11, 10}, ciderMill: {10, 8}} {
		l := For(id)
		if l == nil {
			t.Fatalf("no plan for %s", id)
		}
		if l.Width() != size[0] || l.Height() != size[1] {
			t.Errorf("%s: grid %dx%d, want %dx%d", l.Name, l.Width(), l.Height(), size[0], size[1])
		}
	}
	if For("nowhere") != nil {
		t.Error("a structure without a room has a plan")
	}
	if got := len(All()); got != 6 {
		t.Errorf("All() = %d plans, want 6", got)
	}
}

func TestPlaceKeeperPCAndGuests(t *testing.T) {
	l := For(tavern)
	taken := map[Square]bool{}
	if s, ok := l.Place(RoleKeeper, "john", taken); !ok || s != l.Keeper.Square {
		t.Errorf("keeper placed at %v %v, want the keeper's place %v", s, ok, l.Keeper.Square)
	}
	if s, ok := l.Place(RolePC, "jeff", taken); !ok || s != l.Door.Square {
		t.Errorf("player placed at %v %v, want the door %v", s, ok, l.Door.Square)
	}
	stations := map[Square]bool{}
	for _, st := range l.Stations {
		stations[st.Square] = true
	}
	// Guests fill the stations first — each its own, but for the stage, the
	// dance floor and the blanket behind the stage — then plain floor.
	kept := 2 + len(l.Places(UseDance))
	for i := 0; i < len(l.Stations)-kept; i++ {
		s, ok := l.Place(RoleGuest, "guest"+string(rune('a'+i)), taken)
		if !ok || !stations[s] || taken[s] || l.SetAside(s) {
			t.Fatalf("guest %d placed at %v %v: want a free station", i, s, ok)
		}
		taken[s] = true
	}
	floor, ok := l.Place(RoleGuest, "late", taken)
	if !ok || stations[floor] || floor == l.Door.Square || floor == l.Keeper.Square || !l.Open(floor) {
		t.Fatalf("with the stations full a guest went to %v %v: want plain open floor", floor, ok)
	}
	// A guest is never put on the stage, the dance floor, the door or the keeper's place, even free.
	for {
		s, ok := l.Place(RoleGuest, "crowd", taken)
		if !ok {
			break
		}
		if s == l.Door.Square || s == l.Keeper.Square || l.SetAside(s) {
			t.Fatalf("a guest was put on %v", s)
		}
		taken[s] = true
	}
	// The keeper's place taken: the keeper is placed like a guest.
	taken = map[Square]bool{l.Keeper.Square: true}
	if s, ok := l.Place(RoleKeeper, "john", taken); !ok || s == l.Keeper.Square {
		t.Errorf("keeper's place taken: placed at %v %v", s, ok)
	}
}

func TestPlaceSpreadsGuests(t *testing.T) {
	l := For(inn)
	first := map[Square]bool{}
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		s, _ := l.Place(RoleGuest, id, map[Square]bool{})
		first[s] = true
	}
	if len(first) < 2 {
		t.Errorf("eight guests alone in the room all start on %v: the hash should spread them", first)
	}
}

// LLM-781: guests take the Tavern's seats and its three bar places before the
// hearth (the keeper's work place, in the middle of the room) — whatever their
// id hashes to — and the hearth only once those are full.
func TestPlaceGuestsSeatsAndBarBeforeTheHearth(t *testing.T) {
	l := For(tavern)
	hearth := l.StationFor(UseStoke)
	if hearth == nil {
		t.Fatal("the Tavern has no hearth station")
	}
	bar := 0
	for _, st := range l.Stations {
		if st.has(UseDrink) {
			bar++
			if st.Serve == nil || st.Facing != "east" {
				t.Errorf("bar place %q: serve %v facing %q, want a serve point and facing the bar (east)", st.ID, st.Serve, st.Facing)
			} else if up := st.At.Y - st.Serve.Y; up != 8 {
				// The client's eating hand reaches a dish 8 px above the feet (LLM-1204).
				t.Errorf("bar place %q: served %d px above the feet, want 8", st.ID, up)
			}
		}
	}
	if bar != 3 {
		t.Fatalf("the Tavern has %d bar places, want 3", bar)
	}
	for i := 0; i < 50; i++ {
		id := "guest" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		if s, _ := l.Place(RoleGuest, id, map[Square]bool{}); s == hearth.Square {
			t.Fatalf("guest %q alone in the room was put at the hearth", id)
		}
	}
	taken := map[Square]bool{}
	for i := 0; i < len(l.Stations)-3-len(l.Places(UseDance)); i++ { // all but the hearth, the stage, the blanket and the dance floor
		s, ok := l.Place(RoleGuest, "g"+string(rune('a'+i)), taken)
		if !ok || s == hearth.Square {
			t.Fatalf("guest %d went to %v %v before the other stations were full", i, s, ok)
		}
		taken[s] = true
	}
	if s, ok := l.Place(RoleGuest, "last", taken); !ok || s != hearth.Square {
		t.Errorf("the other stations full: a guest went to %v %v, want the hearth %v", s, ok, hearth.Square)
	}
}

func TestParseRejectsBadPlans(t *testing.T) {
	good := `{"structure_id": "s", "grid": ["..", ".."], "door": {"square": [0, 1], "at": [8, 30]}, "keeper": {"square": [1, 0], "at": [24, 14]}, "stations": [%s]}`
	cases := map[string]string{
		"ragged grid":        `{"structure_id": "s", "grid": ["..", "."], "door": {"square": [0, 1], "at": [8, 30]}, "keeper": {"square": [1, 0], "at": [24, 14]}, "stations": []}`,
		"station on a wall":  strings.Replace(good, `[%s]`, `[{"id": "x", "square": [0, 0], "at": [8, 14]}]`, 1),
		"shared square":      strings.Replace(good, `[%s]`, `[{"id": "x", "square": [0, 1], "at": [8, 14]}]`, 1),
		"drawn outside":      strings.Replace(good, `[%s]`, `[{"id": "x", "square": [1, 1], "at": [40, 14]}]`, 1),
		"bar place unserved": strings.Replace(good, `[%s]`, `[{"id": "x", "square": [1, 1], "at": [24, 30], "use": ["drink"]}]`, 1),
	}
	cases["station on a wall"] = strings.Replace(cases["station on a wall"], `["..", ".."]`, `["#.", ".."]`, 1)
	for name, room := range cases {
		if _, err := Parse([]byte(`{"rooms": [` + room + `]}`)); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
	ok := strings.Replace(good, `[%s]`, `[{"id": "x", "square": [1, 1], "at": [24, 30]}]`, 1)
	if _, err := Parse([]byte(`{"rooms": [` + ok + `]}`)); err != nil {
		t.Errorf("a good plan was rejected: %v", err)
	}
}

func TestPathWalksTheFloor(t *testing.T) {
	l := For(tavern)
	// Door to the round table's west seat: west along the strip in front of
	// the near benches, then up to the seat (LLM-1356) — one step at a time,
	// never through a wall or the table.
	path := l.Path(l.Door.Square, Square{11, 6})
	if path == nil || path[0] != l.Door.Square || path[len(path)-1] != (Square{11, 6}) {
		t.Fatalf("door to west seat = %v", path)
	}
	for i := 1; i < len(path); i++ {
		dx, dy := path[i].X-path[i-1].X, path[i].Y-path[i-1].Y
		if dx*dx+dy*dy != 1 || !l.Walkable(path[i]) {
			t.Fatalf("step %v -> %v in %v is not one walkable square", path[i-1], path[i], path)
		}
	}
	if len(path) != 5 {
		t.Errorf("door to west seat took %d squares, want the shortest (5): %v", len(path), path)
	}
	if got := l.Path(l.Door.Square, l.Door.Square); len(got) != 1 {
		t.Errorf("staying put = %v, want just the square", got)
	}
	// Nobody but the keeper walks to the keeper's place, or onto a wall.
	if got := l.Path(l.Door.Square, l.Keeper.Square); got != nil {
		t.Errorf("a path to the keeper's place: %v", got)
	}
	if got := l.Path(l.Door.Square, Square{12, 6}); got != nil {
		t.Errorf("a path onto the table: %v", got)
	}
	for _, id := range []string{inn, tavern} {
		l := For(id)
		if got := l.Path(l.Door.Square, l.KeeperDoor.Square); got != nil {
			t.Errorf("%s: a path up the keeper's stairs: %v", l.Name, got)
		}
		// The keeper's own way from the stairs to behind the counter.
		if got := l.KeeperPath(l.KeeperDoor.Square, l.Keeper.Square); got == nil {
			t.Errorf("%s: the keeper cannot walk from the stairs to their place", l.Name)
		}
	}
}

func TestParseRejectsACutOffStation(t *testing.T) {
	room := `{"structure_id": "s", "grid": [".#.", "..."], "door": {"square": [0, 1], "at": [8, 30]}, "keeper": {"square": [1, 1], "at": [24, 30]}, "stations": [{"id": "x", "square": [2, 0], "at": [40, 14]}]}`
	if _, err := Parse([]byte(`{"rooms": [` + room + `]}`)); err == nil || !strings.Contains(err.Error(), "cannot be walked to") {
		t.Errorf("a station cut off by the keeper's place parsed: %v", err)
	}
}

// The keeper walks out from behind the counter by squares nobody else may use,
// to the station where the fire is fed.
func TestKeeperPathToTheHearth(t *testing.T) {
	for _, id := range []string{tavern, inn} {
		l := For(id)
		hearth := l.StationFor(UseStoke)
		if hearth == nil {
			t.Fatalf("%s: no stoke station", l.Name)
		}
		path := l.KeeperPath(l.Keeper.Square, hearth.Square)
		if path == nil || path[0] != l.Keeper.Square || path[len(path)-1] != hearth.Square {
			t.Fatalf("%s: keeper to hearth = %v", l.Name, path)
		}
		back := l.KeeperPath(hearth.Square, l.Keeper.Square)
		if len(back) != len(path) {
			t.Errorf("%s: the way back %v is not the way there %v", l.Name, back, path)
		}
		usedKeeperWay := false
		for _, s := range path {
			if l.Grid[s.Y][s.X] == 'k' {
				usedKeeperWay = true
				if l.Walkable(s) || l.Path(l.Door.Square, s) != nil {
					t.Errorf("%s: a guest may walk on the keeper's way %v", l.Name, s)
				}
			}
		}
		if !usedKeeperWay {
			t.Errorf("%s: keeper to hearth %v did not come out by the keeper's way", l.Name, path)
		}
	}
	if For(tavern).StationFor("nothing") != nil {
		t.Error("StationFor found a station for an unknown use")
	}
}

// LLM-1480: the Tavern's bar has a flap at the wall, [17,6], and it is the one
// way from the keeper's place to the room: to every station, and to the front
// door and the stairs he comes and goes by. The square beside his place is his to
// stand on but leads nowhere.
func TestTavernKeeperGoesByTheFlap(t *testing.T) {
	l := For(tavern)
	flap := Square{X: 17, Y: 6}
	if l.Walkable(flap) {
		t.Error("a guest may walk through the bar's flap")
	}
	to := []Square{l.Door.Square}
	for _, st := range l.Stations {
		to = append(to, st.Square)
	}
	// Down the stairs only: no walk ends on the stairs' own square.
	if down := l.KeeperPath(l.KeeperDoor.Square, l.Keeper.Square); !slices.Contains(down, flap) {
		t.Errorf("the way down the stairs to the keeper's place is not by the flap: %v", down)
	}
	for _, s := range to {
		for _, path := range [][]Square{l.KeeperPath(l.Keeper.Square, s), l.KeeperPath(s, l.Keeper.Square)} {
			if path == nil {
				t.Errorf("no way between the keeper's place and %v", s)
			} else if !slices.Contains(path, flap) {
				t.Errorf("the way between the keeper's place and %v is not by the flap: %v", s, path)
			}
		}
	}
	// With the flap walled up in a copy of the plan there is no way at all, not a
	// longer one.
	walled := *l
	walled.Grid = slices.Clone(l.Grid)
	walled.Grid[flap.Y] = walled.Grid[flap.Y][:flap.X] + "#"
	for _, s := range to {
		if path := walled.KeeperPath(walled.Keeper.Square, s); path != nil {
			t.Errorf("a way to %v that is not by the flap: %v", s, path)
		}
	}
}

// LLM-1482: the Inn's keeper goes out past the end of the desk, by [3,4] and
// [4,4], and never from [3,4] down through the desk's front to [3,5]. Every
// station is still reached, there and back.
func TestInnKeeperGoesRoundTheDesk(t *testing.T) {
	l := For(inn)
	behind, front, end := Square{X: 3, Y: 4}, Square{X: 3, Y: 5}, Square{X: 4, Y: 4}
	to := []Square{l.Door.Square, front}
	for _, st := range l.Stations {
		to = append(to, st.Square)
	}
	for _, s := range to {
		for _, path := range [][]Square{l.KeeperPath(l.Keeper.Square, s), l.KeeperPath(s, l.Keeper.Square)} {
			if path == nil {
				t.Errorf("no way between the keeper's place and %v", s)
				continue
			}
			if !slices.Contains(path, end) {
				t.Errorf("the way between the keeper's place and %v is not round the desk: %v", s, path)
			}
			for i := 1; i < len(path); i++ {
				if (path[i-1] == behind && path[i] == front) || (path[i-1] == front && path[i] == behind) {
					t.Errorf("the way between the keeper's place and %v goes through the desk: %v", s, path)
				}
			}
		}
	}
}

func TestParseRejectsAWorkStationTheKeeperCannotReach(t *testing.T) {
	room := `{"structure_id": "s", "grid": ["#.", ".."], "door": {"square": [0, 1], "at": [8, 30]}, "keeper": {"square": [1, 0], "at": [24, 14]}, "stations": [{"id": "x", "square": [1, 1], "at": [24, 30], "use": ["stoke"]}]}`
	if _, err := Parse([]byte(`{"rooms": [` + room + `]}`)); err != nil {
		t.Fatalf("a reachable work station was rejected: %v", err)
	}
	// The keeper boxed into a corner: the work station is walkable from the door
	// but not from the keeper's place.
	boxed := `{"structure_id": "s", "grid": [".#.", "#.."], "door": {"square": [1, 1], "at": [24, 30]}, "keeper": {"square": [0, 0], "at": [8, 14]}, "stations": [{"id": "x", "square": [2, 0], "at": [40, 14], "use": ["stoke"]}]}`
	if _, err := Parse([]byte(`{"rooms": [` + boxed + `]}`)); err == nil || !strings.Contains(err.Error(), "keeper's place") {
		t.Errorf("a work station the keeper cannot reach parsed: %v", err)
	}
}

// The keeper leaves and returns to their place only by the keeper's way when
// the room has one — at the Inn, never from Hannah's place [2,4] straight down
// through the desk to [2,5].
func TestKeeperLeavesOnlyByTheKeepersWay(t *testing.T) {
	l := For(inn)
	chair := Square{X: 0, Y: 6}
	for _, path := range [][]Square{l.KeeperPath(l.Keeper.Square, chair), l.KeeperPath(chair, l.Keeper.Square)} {
		if path == nil {
			t.Fatal("no keeper path between the keeper's place and the rocking chair")
		}
		for i := 1; i < len(path); i++ {
			a, b := path[i-1], path[i]
			if a == l.Keeper.Square || b == l.Keeper.Square {
				other := a
				if a == l.Keeper.Square {
					other = b
				}
				if l.Grid[other.Y][other.X] != 'k' {
					t.Errorf("keeper path %v steps %v -> %v, not by the keeper's way", path, a, b)
				}
			}
		}
	}
	// A room with no keeper's way: the keeper steps off their place freely.
	room := `{"structure_id": "s", "grid": ["..", ".."], "door": {"square": [0, 1], "at": [8, 30]}, "keeper": {"square": [1, 0], "at": [24, 14]}, "stations": []}`
	plans, err := Parse([]byte(`{"rooms": [` + room + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	if p := plans["s"].KeeperPath(Square{X: 1, Y: 0}, Square{X: 1, Y: 1}); len(p) != 2 {
		t.Errorf("no keeper's way: path %v, want one step", p)
	}
}

// LLM-782: the homes' plans are kept by house type. Each home of a type
// resolves to it; a structure's own plan wins; All lists only structures' own.
func TestHouseTypePlans(t *testing.T) {
	for _, asset := range []string{"Red House (Medium)", "House West (Medium)", "Red House (Small)", "Red House (Tiny)", "House West (Small)", "House South (Small)", "Blue House (Tiny)", "House North (Small)"} {
		l := Resolve("some-home", asset)
		if l == nil || l.Art == "" || l.StructureID != "" {
			t.Fatalf("%s: plan %v, want a house-type plan with its art", asset, l)
		}
		if l.Height() < 7 || l.StructureID != "" {
			t.Errorf("%s: %d rows", asset, l.Height())
		}
		if l.StationFor(UseSleep) == nil {
			t.Errorf("%s: no bed", asset)
		}
	}
	// LLM-1275: House South (Small) is laid out on the Red House (Small)'s
	// room, the hearth at the west end and the door a little east of the
	// middle, where the painted house has its chimney and its door.
	if got := Resolve("some-home", "House South (Small)"); got == nil || got.Art != "home_red_small" {
		t.Errorf("House South (Small): plan %v, want home_red_small", got)
	}
	// LLM-1292: House North (Small) is laid out on the Blue House (Tiny)'s
	// room, the brick hearth at the west end under its brick stack.
	if got := Resolve("some-home", "House North (Small)"); got == nil || got.Art != "home_blue_tiny" {
		t.Errorf("House North (Small): plan %v, want home_blue_tiny", got)
	}
	// LLM-1278: House West (Medium) is laid out on the Red House (Medium)'s
	// room, mirrored so the hearth is at the east end under the painted
	// house's chimney.
	if got := Resolve("some-home", "House West (Medium)"); got == nil || got.Art != "home_red_medium" ||
		got != Resolve("some-home", "Red House (Medium)") {
		t.Errorf("House West (Medium): plan %v, want the Red House (Medium)'s home_red_medium", got)
	} else if i := slices.IndexFunc(got.Stations, func(st Station) bool { return st.ID == "hearth" }); i < 0 || got.Stations[i].Square.X <= got.Width()/2 {
		t.Errorf("House West (Medium): no hearth station in the east half: %v", got.Stations)
	}
	// LLM-1301: the Ironmaster's Cottage has its own room, its footprint's
	// 6 x 6 tiles (smaller than the plans above): one bed, the hearth in the
	// east half under the cottage's outside chimney, the door on the bottom
	// row a little west of the middle, under the painted front door.
	if got := Resolve("some-home", "Ironmaster's Cottage"); got == nil || got.Art != "home_ironmaster" || got.StructureID != "" {
		t.Errorf("Ironmaster's Cottage: plan %v, want the house-type plan home_ironmaster", got)
	} else {
		if got.Width() != 6 || got.Height() != 6 {
			t.Errorf("Ironmaster's Cottage: %d x %d, want 6 x 6", got.Width(), got.Height())
		}
		if bed := got.StationFor(UseSleep); bed == nil {
			t.Error("Ironmaster's Cottage: no bed")
		}
		if i := slices.IndexFunc(got.Stations, func(st Station) bool { return st.ID == "hearth" }); i < 0 || got.Stations[i].Square.X < got.Width()/2 {
			t.Errorf("Ironmaster's Cottage: no hearth station in the east half: %v", got.Stations)
		}
		if got.Door.Square != (Square{X: 2, Y: 5}) {
			t.Errorf("Ironmaster's Cottage: door at %v, want [2, 5]", got.Door.Square)
		}
		// The stool is at the table's east end. The way the pathfinder finds
		// to it from the door must not pass the keeper's square by the
		// hearth, which is not walked through (code_review).
		if i := slices.IndexFunc(got.Stations, func(st Station) bool { return st.ID == "stool" }); i < 0 {
			t.Error("Ironmaster's Cottage: no stool")
		} else if p := got.Path(got.Door.Square, got.Stations[i].Square); p == nil || slices.Contains(p, got.Keeper.Square) {
			t.Errorf("Ironmaster's Cottage: the way from the door to the stool is %v", p)
		}
	}
	if Resolve(tavern, "Red House (Medium)") != For(tavern) {
		t.Error("a structure's own plan does not win over its house type's")
	}
	if Resolve("some-home", "Market Stall (Wood)") != nil || Resolve("", "Red House (Medium)") != nil {
		t.Error("a house type without a plan, or no structure, resolved to one")
	}
	if For("asset:Red House (Medium)") != nil {
		t.Error("For reaches a house-type plan by its key")
	}
	l := Resolve("some-home", "Red House (Medium)")
	named := l.ForStructure("cole", "Cole Residence")
	if named.StructureID != "cole" || named.Name != "Cole Residence" || l.StructureID != "" || l.Name == "Cole Residence" {
		t.Errorf("ForStructure: copy %q %q, shared plan now %q %q", named.StructureID, named.Name, l.StructureID, l.Name)
	}
	if For(tavern).ForStructure(tavern, "Tavern") != For(tavern) {
		t.Error("ForStructure copied a structure's own plan")
	}
}

// A bed is only ever a sleeper's: never placed for someone awake, never
// walked on, picked free from the id's hash.
func TestBeds(t *testing.T) {
	l := Resolve("some-home", "Red House (Medium)")
	beds := map[Square]bool{}
	for _, st := range l.Stations {
		if st.has(UseSleep) {
			beds[st.Square] = true
			if l.Walkable(st.Square) || !l.IsBed(st.Square) {
				t.Errorf("bed %v: walkable %v, IsBed %v", st.Square, l.Walkable(st.Square), l.IsBed(st.Square))
			}
		}
	}
	taken := map[Square]bool{}
	for i := 0; i < 40; i++ {
		s, ok := l.Place(RoleGuest, string(rune('a'+i)), taken)
		if !ok {
			break
		}
		if beds[s] {
			t.Fatalf("an awake guest was placed on the bed %v", s)
		}
		taken[s] = true
	}
	taken = map[Square]bool{}
	for range beds {
		s, ok := l.Bed("x", taken)
		if !ok || !beds[s] || taken[s] {
			t.Fatalf("Bed gave %v %v with %v taken", s, ok, taken)
		}
		taken[s] = true
	}
	if _, ok := l.Bed("x", taken); ok {
		t.Error("a bed was found with every bed taken")
	}
	if _, ok := For(tavern).Bed("x", nil); ok {
		t.Error("the Tavern has a bed")
	}
}

func TestParseRejectsBadHomePlans(t *testing.T) {
	home := `{"assets": ["Hut"], "art": "hut", "grid": ["..", ".b"], "door": {"square": [0, 1], "at": [8, 30]}, "keeper": {"square": [1, 0], "at": [24, 14]}, "stations": [%s]}`
	bed := `{"id": "bed", "square": [1, 1], "at": [24, 30], "pose": "sleep", "use": ["sleep"]}`
	cases := map[string]string{
		"no art":             strings.Replace(strings.Replace(home, `"art": "hut", `, ``, 1), `%s`, bed, 1),
		"structure and type": strings.Replace(strings.Replace(home, `{"assets"`, `{"structure_id": "s", "assets"`, 1), `%s`, bed, 1),
		"bed on the floor":   strings.Replace(strings.Replace(home, `".b"`, `".."`, 1), `%s`, bed, 1),
		"seat on a bed":      strings.Replace(home, `%s`, `{"id": "x", "square": [1, 1], "at": [24, 30]}`, 1),
		"bed with no id":     strings.Replace(home, `%s`, `{"square": [1, 1], "at": [24, 30], "pose": "sleep", "use": ["sleep"]}`, 1),
		"bed not posed":      strings.Replace(home, `%s`, `{"id": "bed", "square": [1, 1], "at": [24, 30], "use": ["sleep"]}`, 1),
		"posed, not a bed":   strings.Replace(strings.Replace(home, `".b"`, `".."`, 1), `%s`, `{"id": "x", "square": [1, 1], "at": [24, 30], "pose": "sleep"}`, 1),
	}
	for name, room := range cases {
		if _, err := Parse([]byte(`{"rooms": [` + room + `]}`)); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
	// A bed is never walked to, so one the door cannot reach is fine.
	if _, err := Parse([]byte(`{"rooms": [` + strings.Replace(home, `%s`, bed, 1) + `]}`)); err != nil {
		t.Errorf("a good home plan was rejected: %v", err)
	}
	two := strings.Replace(home, `%s`, bed, 1)
	if _, err := Parse([]byte(`{"rooms": [` + two + `, ` + two + `]}`)); err == nil {
		t.Error("a house type listed twice parsed")
	}
}

// LLM-788: on plain floor a newcomer takes the square with the most room round
// it — not the next one along, beside whoever came in first.
func TestPlaceSpreadsOnPlainFloor(t *testing.T) {
	room := `{"structure_id": "s", "grid": [".......", "......."], "door": {"square": [0, 1], "at": [8, 30]}, "keeper": {"square": [6, 1], "at": [104, 30]}, "stations": []}`
	plans, err := Parse([]byte(`{"rooms": [` + room + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	l := plans["s"]
	taken := map[Square]bool{}
	first, _ := l.Place(RoleGuest, "a", taken)
	taken[first] = true
	second, _ := l.Place(RoleGuest, "b", taken)
	if Room(second, map[Square]bool{first: true}) < 3 {
		t.Errorf("second guest at %v, beside the first at %v; want room between them", second, first)
	}
	if got := Room(Square{X: 2, Y: 0}, map[Square]bool{{X: 3, Y: 1}: true}); got != 1 {
		t.Errorf("a diagonal neighbour is right beside: Room = %d, want 1", got)
	}
	if got := Roomiest([]Square{{X: 1, Y: 0}, {X: 5, Y: 0}}, map[Square]bool{{X: 0, Y: 0}: true}); got != (Square{X: 5, Y: 0}) {
		t.Errorf("Roomiest = %v, want the far square", got)
	}
}

// LLM-1246: the wright's chores, turning the grindstone and hammering, are
// drawn only facing east (the figures' east_crank and east_smith), so a plan
// with one facing any other way is refused; the Workshop's own are east.
func TestCrankAndSmithChoresFaceEast(t *testing.T) {
	room := `{"structure_id": "s", "grid": ["..", ".."], "door": {"square": [0, 1], "at": [8, 30]}, "keeper": {"square": [1, 0], "at": [24, 14]}, "stations": [], "chores": [{"id": "c", "do": "%s", "who": ["keeper"], "square": [0, 0], "facing": "%s"}]}`
	for _, do := range []string{DoCrank, DoSmith} {
		if _, err := Parse([]byte(`{"rooms": [` + fmt.Sprintf(room, do, "west") + `]}`)); err == nil {
			t.Errorf("a %s chore facing west parsed", do)
		}
		if _, err := Parse([]byte(`{"rooms": [` + fmt.Sprintf(room, do, "east") + `]}`)); err != nil {
			t.Errorf("a %s chore facing east was refused: %v", do, err)
		}
	}
	if _, err := Parse([]byte(`{"rooms": [` + fmt.Sprintf(room, "plane", "east") + `]}`)); err == nil {
		t.Error("a chore with an unknown motion parsed")
	}
	l := For(workshop)
	got := map[string]bool{}
	for _, c := range l.Chores {
		got[c.Do] = true
		if c.For(ByKeeper) && l.KeeperPath(l.Keeper.Square, c.Square) == nil {
			t.Errorf("the Workshop's %s chore cannot be reached from Lewis's place", c.ID)
		}
	}
	if !got[DoCrank] || !got[DoSmith] || !got[DoSweep] {
		t.Errorf("the Workshop's chores do %v, want crank, smith and sweep", got)
	}
}

// LLM-1258: the Mill's chores, dressing the spare stone (the wright's
// hammering, facing east) and sweeping, are each reachable from Joseph's
// place at the ark.
func TestMillChoresReachable(t *testing.T) {
	l := For(mill)
	if l == nil {
		t.Fatal("no plan for the Mill")
	}
	got := map[string]bool{}
	for _, c := range l.Chores {
		got[c.Do] = true
		if c.For(ByKeeper) && l.KeeperPath(l.Keeper.Square, c.Square) == nil {
			t.Errorf("the Mill's %s chore cannot be reached from Joseph's place", c.ID)
		}
	}
	if !got[DoSmith] || !got[DoSweep] {
		t.Errorf("the Mill's chores do %v, want smith and sweep", got)
	}
}

// LLM-1304: the Meeting House. Gideon's place is behind his table at the
// front right, facing the room; the door is in the middle of the near wall,
// under the building's double door; every seat is a seat (the deacons' two
// facing the room, the benches' facing the pulpit), each reachable from the
// door.
// Whoever comes down the stairs or out of a door upstairs is put on its station
// and drawn with its facing, so that must not be toward the way they came by
// (LLM-1481). The Tap is where the door or the stairs are drawn.
func TestWaysFaceIntoTheRoom(t *testing.T) {
	seen := 0
	for _, l := range uniquePlans() {
		for _, st := range l.Stations {
			if st.Leads == "" || st.Tap == nil {
				continue
			}
			seen++
			dx := st.Tap[0] + st.Tap[2]/2 - st.At.X
			dy := st.Tap[1] + st.Tap[3]/2 - st.At.Y
			toward := "north"
			switch {
			case max(dx, -dx) > max(dy, -dy) && dx > 0:
				toward = "east"
			case max(dx, -dx) > max(dy, -dy):
				toward = "west"
			case dy > 0:
				toward = "south"
			}
			if st.Facing == toward {
				t.Errorf("%s: %s faces %s, back toward the way it leads (%s)", l.Name, st.ID, st.Facing, st.Leads)
			}
		}
	}
	if seen != 13 {
		t.Errorf("checked %d ways, want the 2 stair feet, the 10 hall doors and the blanket", seen)
	}
}

func TestMeetingHousePlan(t *testing.T) {
	l := For(meetingHouse)
	if l == nil {
		t.Fatal("no plan for the Meeting House")
	}
	if l.Keeper == nil || l.Keeper.Square != (Square{8, 8}) || l.Keeper.Facing != "south" {
		t.Errorf("the keeper's place is %+v, want (8, 8) facing south behind the table", l.Keeper)
	}
	if l.Door.Square != (Square{5, 9}) || l.Door.At != (Point{88, 159}) {
		t.Errorf("the door is %v at %v, want (5, 9) at (88, 159), the middle of the near wall", l.Door.Square, l.Door.At)
	}
	seats := map[string]int{}
	for _, st := range l.Stations {
		if st.Kind != "seat" {
			continue
		}
		if st.Pose != "seat" {
			t.Errorf("%s is a seat without the seat pose", st.ID)
		}
		want := "north"
		if strings.HasPrefix(st.ID, "deacon_") {
			want = "south"
		}
		if st.Facing != want {
			t.Errorf("%s faces %s, want %s", st.ID, st.Facing, want)
		}
		if l.Path(l.Door.Square, st.Square) == nil {
			t.Errorf("%s at %v cannot be walked to from the door", st.ID, st.Square)
		}
		seats[strings.SplitN(st.ID, "_", 2)[0]]++
	}
	if !maps.Equal(seats, map[string]int{"deacon": 2, "west": 6, "east": 4}) {
		t.Errorf("seats by side = %v, want 2 deacons, 6 on the men's side, 4 on the women's", seats)
	}
}

// LLM-1326: the Magistrate's place is the pulpit, on the back wall over the
// deacons' seat. Nobody else can be put there or walk there, and a plan whose
// court stood on open floor, or ran off the room, is refused.
func TestMeetingHouseCourt(t *testing.T) {
	l := For(meetingHouse)
	if l == nil || l.Court == nil {
		t.Fatal("the Meeting House has no place for the court")
	}
	c := l.Court
	if c.Square != (Square{5, 2}) || c.At != (Point{88, 47}) || c.Facing != "south" || len(c.Way) != 2 {
		t.Errorf("the court's place is %+v, want the pulpit at (5, 2), facing the benches, up the stair", c)
	}
	if l.Walkable(c.Square) || l.Path(l.Door.Square, c.Square) != nil || l.KeeperPath(l.Keeper.Square, c.Square) != nil {
		t.Error("somebody else can walk to the pulpit")
	}
	taken := map[Square]bool{}
	for i := 0; ; i++ {
		s, ok := l.Place(RoleGuest, fmt.Sprintf("guest-%d", i), taken)
		if !ok {
			break
		}
		if s == c.Square {
			t.Fatal("a guest was put in the pulpit")
		}
		taken[s] = true
	}

	good := `{"rooms": [{"structure_id": "x", "name": "X", "grid": ["###", "...", "..."], "door": {"square": [1, 2], "at": [24, 47]},
		"keeper": {"square": [0, 1], "at": [8, 30]}, "stations": [], "court": {"square": [1, 0], "at": [24, 14], "facing": "south", "door": [4, 20], "way": [[10, 18]]}}]}`
	if _, err := Parse([]byte(good)); err != nil {
		t.Fatalf("a good court is refused: %v", err)
	}
	for name, change := range map[string][2]string{
		"on open floor":   {`"square": [1, 0], "at": [24, 14]`, `"square": [1, 1], "at": [24, 14]`},
		"off the grid":    {`"square": [1, 0], "at": [24, 14]`, `"square": [3, 0], "at": [24, 14]`},
		"facing nowhere":  {`"facing": "south", "door"`, `"door"`},
		"a way off it":    {`[[10, 18]]`, `[[10, 48]]`},
		"a door off it":   {`"door": [4, 20]`, `"door": [-1, 20]`},
		"drawn out of it": {`"at": [24, 14]`, `"at": [48, 14]`},
	} {
		bad := strings.Replace(good, change[0], change[1], 1)
		if bad == good {
			t.Fatalf("%s: the case changes nothing", name)
		}
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("a court %s is accepted", name)
		}
	}
}

// seatsCrossed counts the seats a path crosses on the way: every square but
// its first and its last.
func seatsCrossed(l *Layout, path []Square) []Square {
	var out []Square
	for i := 1; i < len(path)-1; i++ {
		if l.seatSquare(path[i]) {
			out = append(out, path[i])
		}
	}
	return out
}

// reachableAroundSeats: whether `to` can be reached from `from` with every seat
// but the two ends closed — a plain breadth-first search, apart from path's.
func reachableAroundSeats(l *Layout, from, to Square) bool {
	seen := map[Square]bool{from: true}
	queue := []Square{from}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if at == to {
			return true
		}
		for _, d := range [4]Square{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
			next := Square{at.X + d.X, at.Y + d.Y}
			if seen[next] || !l.Walkable(next) || (l.seatSquare(next) && next != to) {
				continue
			}
			seen[next] = true
			queue = append(queue, next)
		}
	}
	return false
}

func TestPathGoesRoundTheSeats(t *testing.T) {
	// The Tavern's dance floor from the door: along the strip in front of the
	// near benches, never over them (LLM-1357).
	l := For(tavern)
	path := l.Path(l.Door.Square, l.Stations[slices.IndexFunc(l.Stations, func(st Station) bool { return st.ID == "dance_1" })].Square)
	if path == nil {
		t.Fatal("no way from the door to dance_1")
	}
	if crossed := seatsCrossed(l, path); len(crossed) != 0 {
		t.Errorf("door to dance_1 crosses seats %v: %v", crossed, path)
	}
	// The keeper's own walks too: from behind the bar to the dance floor.
	if kp := l.KeeperPath(l.Keeper.Square, Square{0, 6}); kp == nil || len(seatsCrossed(l, kp)) != 0 {
		t.Errorf("keeper to dance_1 = %v, crossing %v", kp, seatsCrossed(l, kp))
	}

	// Every plan, every station, from the door: still reached, and over no
	// seat whenever there is a way round. A plan with no way round (the
	// Tavern's far benches, the aisle behind the table) still gets there.
	var plans []*Layout
	seen := map[*Layout]bool{}
	for _, p := range layouts {
		if !seen[p] {
			seen[p] = true
			plans = append(plans, p)
		}
	}
	for _, p := range plans {
		for _, st := range p.Stations {
			if !p.Walkable(st.Square) {
				continue
			}
			got := p.Path(p.Door.Square, st.Square)
			if got == nil {
				t.Errorf("%s %s: cannot be reached from the door", p.Name, st.ID)
				continue
			}
			if crossed := seatsCrossed(p, got); len(crossed) != 0 && reachableAroundSeats(p, p.Door.Square, st.Square) {
				t.Errorf("%s %s: the path crosses seats %v though there is a way round: %v", p.Name, st.ID, crossed, got)
			}
		}
	}
}

func TestPathCrossesASeatOnlyWhenItMust(t *testing.T) {
	// A station with no way round the seats (a chair before a home's hearth,
	// one of the Inn's benches beside the other) is still reached, over a
	// seat: closing seats to people passing would cut these off.
	must := 0
	seen := map[*Layout]bool{}
	for _, p := range layouts {
		if seen[p] {
			continue
		}
		seen[p] = true
		for _, st := range p.Stations {
			if !p.Walkable(st.Square) || reachableAroundSeats(p, p.Door.Square, st.Square) {
				continue
			}
			must++
			if got := p.Path(p.Door.Square, st.Square); got == nil || len(seatsCrossed(p, got)) == 0 {
				t.Errorf("%s %s: path %v, want one over a seat", p.Name, st.ID, got)
			}
		}
	}
	if must == 0 {
		t.Error("no station without a way round the seats: this test checks nothing")
	}
}

func TestPathCrossesTheFewestSeats(t *testing.T) {
	// From the door (0, 1) to t (4, 1): over the top, 6 steps past two seats,
	// or round the bottom, 8 steps past one. With no way round, the fewest seats.
	room := `{"structure_id": "s", "grid": [".....", ".###.", ".###.", ".....", "##.##"],
		"door": {"square": [0, 1], "at": [8, 30]}, "keeper": {"square": [2, 4], "at": [40, 78]},
		"stations": [{"id": "a", "kind": "seat", "pose": "seat", "square": [1, 0], "at": [24, 14]},
			{"id": "b", "kind": "seat", "pose": "seat", "square": [3, 0], "at": [56, 14]},
			{"id": "c", "kind": "seat", "pose": "seat", "square": [2, 3], "at": [40, 62]},
			{"id": "t", "kind": "stand", "square": [4, 1], "at": [72, 30]}],
		"pieces": [{"id": "ca", "kind": "chair", "squares": [[1, 0]]}, {"id": "cb", "kind": "chair", "squares": [[3, 0]]},
			{"id": "cc", "kind": "chair", "squares": [[2, 3]]}]}`
	plans, err := Parse([]byte(`{"rooms": [` + room + `]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	l := plans["s"]
	path := l.Path(l.Door.Square, Square{4, 1})
	if crossed := seatsCrossed(l, path); len(crossed) != 1 || crossed[0] != (Square{2, 3}) || len(path) != 9 {
		t.Errorf("door to t = %v, crossing %v; want round the bottom, over the one seat", path, crossed)
	}
}

// The pot is stirred and the cider press worked only with a batch on (LLM-1561); the
// rest of a room's work goes on any day.
func TestWorkThatNeedsABatch(t *testing.T) {
	for do, want := range map[string]bool{DoStir: true, DoPull: true, DoWipe: false, DoSweep: false, DoCrank: false, DoSmith: false, DoBend: false} {
		if got := (Chore{Do: do}).NeedsBatch(); got != want {
			t.Errorf("%s needs a batch: %v, want %v", do, got, want)
		}
	}
	pressing := 0
	for _, c := range For(ciderMill).Chores {
		if c.NeedsBatch() {
			pressing++
		}
	}
	press := Chore{Do: DoPull, Of: "cider_keg"}
	for making, want := range map[string]bool{"cider_keg": true, "cider": false, "": false} {
		if got := press.On(making); got != want {
			t.Errorf("the press with a batch of %q on: %v, want %v", making, got, want)
		}
	}
	if !(Chore{Do: DoStir}).On("stew") || (Chore{Do: DoStir}).On("") || !(Chore{Do: DoSweep}).On("") {
		t.Error("a pot is stirred with any batch on, and a floor swept without one")
	}
	if pressing != 1 {
		t.Errorf("%d kinds of work in the cider mill need a batch, want the press alone", pressing)
	}
}
