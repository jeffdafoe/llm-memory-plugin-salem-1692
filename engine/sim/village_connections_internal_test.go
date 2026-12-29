package sim

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

const (
	listedBeverly = "00000000-0000-4000-8000-0000000000b1"
	listedLynn    = "00000000-0000-4000-8000-0000000000b2"
)

// Each row is what the coordinator says of Beverly, and if we have a sign to it.
func TestHowAConnectionStands(t *testing.T) {
	road := func(open bool) []VillageRoad {
		session := ""
		if open {
			session = "s"
		}
		return []VillageRoad{{VillageID: listedBeverly, Name: "Beverly", Open: open, Session: session}}
	}
	in := func(change func(*ListedVillage)) []ListedVillage {
		v := ListedVillage{VillageID: listedBeverly, Name: "Beverly", Online: true}
		change(&v)
		return []ListedVillage{v, {VillageID: listedLynn, Name: "Lynn"}}
	}
	plain := func(*ListedVillage) {}
	for _, tc := range []struct {
		name     string
		sign     bool
		roads    []VillageRoad
		list     []ListedVillage // nil: an old coordinator
		unlinked bool
		want     string // state, name, online, their sign; "" for no connection
	}{
		{name: "nothing", list: in(plain)},
		{name: "our sign only", sign: true, list: in(plain), want: "waiting Beverly true false"},
		{name: "our sign only, they are away", sign: true, list: in(func(v *ListedVillage) { v.Online = false }), want: "waiting Beverly false false"},
		{name: "their sign only", list: in(func(v *ListedVillage) { v.Wants = true }), want: "wanted Beverly true true"},
		{name: "both signs, the road is not there yet", sign: true, list: in(func(v *ListedVillage) { v.Wants = true }), want: "opening Beverly true true"},
		{name: "open", sign: true, roads: road(true), list: in(func(v *ListedVillage) { v.Wants = true }), want: "connected Beverly true true"},
		{name: "open, the list is a moment older", sign: true, roads: road(true), list: in(func(v *ListedVillage) { v.Online = false }), want: "connected Beverly true false"},
		{name: "open by command", roads: road(true), list: in(plain), want: "connected Beverly true false"},
		{name: "away", sign: true, roads: road(false), list: in(func(v *ListedVillage) { v.Wants, v.Online = true, false }), want: "offline Beverly false true"},
		{name: "one of the two is not sane", sign: true, roads: road(false), list: in(func(v *ListedVillage) { v.Wants = true }), want: "shut Beverly true true"},
		{name: "parted", sign: true, list: in(func(v *ListedVillage) { v.Wants, v.Parted = true, true }), want: "parted Beverly true true"},
		{name: "parted without signs", list: in(func(v *ListedVillage) { v.Parted = true })},
		{name: "revoked, with a road", sign: true, roads: road(false), list: []ListedVillage{}, want: "shut Beverly false false"},
		{name: "not in the list", sign: true, list: []ListedVillage{}, want: "unknown  false false"},
		{name: "an old coordinator, no road", sign: true, want: "unknown  false false"},
		{name: "an old coordinator, a road", sign: true, roads: road(true), want: "connected Beverly true false"},
		{name: "no link", sign: true, unlinked: true, want: "no_link  false false"},
		{name: "no link and no sign", unlinked: true},
	} {
		w := &World{}
		if !tc.unlinked {
			w.SetVillageRoads(tc.roads, true)
			w.SetVillageList(tc.list)
		}
		s := &Snapshot{VillageObjects: map[VillageObjectID]*VillageObject{"post": {ID: "post"}}}
		if tc.sign {
			s.VillageObjects["post"].LeadsTo = []string{listedBeverly}
		}
		got := ""
		for _, c := range w.VillageConnections(s, w.VillageList(), !tc.unlinked) {
			got += fmt.Sprintf("%s %s %v %v", c.State, c.Name, c.Online, c.TheirSign)
			if (c.Sign != nil) != tc.sign {
				t.Errorf("%s: our sign is %v", tc.name, c.Sign)
			}
		}
		if got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The list: who is online comes first, what is no village is left out, and an empty list is
// not the same as none.
func TestTheVillageList(t *testing.T) {
	w := &World{}
	if w.VillageList() != nil {
		t.Error("there is a list before one came")
	}
	w.SetVillageList([]ListedVillage{
		{VillageID: listedLynn, Name: "Lynn"}, {VillageID: listedBeverly, Name: "Rowley", Online: true},
		{VillageID: "x", Name: "Ipswich"}, {VillageID: "00000000-0000-4000-8000-0000000000b3", Name: "<b>Bold</b>"},
	})
	list := w.VillageList().Sorted()
	if len(list) != 2 || list[0].Name != "Rowley" || list[1].Name != "Lynn" {
		t.Errorf("the list: %+v", list)
	}
	w.SetVillageList([]ListedVillage{})
	if list := w.VillageList(); list == nil || len(list) != 0 {
		t.Errorf("an empty list: %v", list)
	}
	w.SetVillageList(nil)
	if w.VillageList() != nil {
		t.Error("without a link there is a list")
	}
}

// Which ids a sign takes, and that it has its name from the list before there is a road.
func TestASignAsksForARoad(t *testing.T) {
	now := time.Now()
	w := &World{
		Assets: map[AssetID]*Asset{"post": {ID: "post", Category: AssetCategorySign}},
		VillageObjects: map[VillageObjectID]*VillageObject{
			"one": {ID: "one", AssetID: "post"}, "two": {ID: "two", AssetID: "post", Pos: WorldPos{X: 320}},
		},
		LoadedAt: now,
	}
	set := func(id VillageObjectID, villages ...string) (SetRoadSignResult, error) {
		res, err := SetRoadSign(id, villages, false, now).Fn(w)
		out, _ := res.(SetRoadSignResult)
		return out, err
	}
	const stranger = "00000000-0000-4000-8000-0000000000ff"
	// Without a list nobody can say which villages there are.
	if got, err := set("one", stranger); err != nil || got.Words != "Road out of the village" {
		t.Errorf("without a list: %+v %v", got, err)
	}
	const revoked = "00000000-0000-4000-8000-0000000000fd"
	w.SetVillageRoads([]VillageRoad{{VillageID: revoked, Name: "Rowley"}}, true)
	w.SetVillageList([]ListedVillage{{VillageID: listedBeverly, Name: "Beverly"}, {VillageID: listedLynn, Name: "Lynn"}})
	var unknown *UnknownVillageError
	if _, err := set("two", "00000000-0000-4000-8000-0000000000fe"); !errors.As(err, &unknown) || unknown.VillageID != "00000000-0000-4000-8000-0000000000fe" {
		t.Errorf("a village that is not in the list: %v", err)
	}
	if _, err := set("two", revoked); !errors.As(err, &unknown) || unknown.VillageID != revoked {
		t.Errorf("a revoked village with a road: %v", err)
	}
	// The road to a new village can be open before the list has it.
	const early = "00000000-0000-4000-8000-0000000000fc"
	w.SetVillageRoads([]VillageRoad{{VillageID: early, Name: "Ipswich", Open: true, Session: "s"}}, true)
	for _, to := range [][]string{{early}, nil} {
		if _, err := set("two", to...); err != nil {
			t.Errorf("an open road, and the list is not there yet: %v", err)
		}
	}
	w.SetVillageRoads(nil, true)
	// What the sign has already may stay beside a new one, and go to another sign.
	for _, to := range []VillageObjectID{"two", "one"} {
		if _, err := SetRoadSign(to, []string{stranger}, true, now).Fn(w); err != nil {
			t.Errorf("moved to the sign %s: %v", to, err)
		}
	}
	if got, err := set("one", stranger, listedLynn); err != nil || got.Words != "Lynn Road" {
		t.Errorf("a second village: %+v %v", got, err)
	}
	if got, err := set("two", listedBeverly); err != nil || got.DisplayName != "Beverly road" || got.Words != "Beverly Road" {
		t.Errorf("from the list: %+v %v", got, err)
	}
	if err := w.JourneyTo(listedBeverly); !errors.Is(err, ErrNoRoadYet) {
		t.Errorf("a journey: %v", err)
	}
	// Ten seconds later it is all the same, and the list itself did not come in.
	w.settleRoads(now.Add(10 * time.Second))
	delete(w.KnownVillages, revoked)
	delete(w.KnownVillages, early)
	if len(w.KnownVillages) != 3 || w.VillageObjects["two"].DisplayName != "Beverly road" {
		t.Errorf("known: %+v", w.KnownVillages)
	}
	// A new name renames the sign. Without a link it keeps it.
	w.SetVillageList([]ListedVillage{{VillageID: listedBeverly, Name: "Rowley"}})
	w.settleRoads(now.Add(20 * time.Second))
	w.SetVillageList(nil)
	w.SetVillageRoads(nil, false)
	w.settleRoads(now.Add(time.Hour))
	if got := w.VillageObjects["two"].DisplayName; got != "Rowley road" {
		t.Errorf("the sign is called %q", got)
	}
	w.published.Store(&Snapshot{VillageObjects: w.VillageObjects})
	if ids, ok := w.SignedVillages(); !ok || !slices.Equal(ids, []string{listedBeverly, listedLynn, stranger}) {
		t.Errorf("our signs lead to %v", ids)
	}
	if _, ok := (&World{}).SignedVillages(); ok {
		t.Error("a village that is not there yet says where its signs lead")
	}
}
