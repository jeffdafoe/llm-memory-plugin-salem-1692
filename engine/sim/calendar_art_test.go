package sim

import (
	"math"
	"testing"
	"time"
)

func cornAsset() *Asset {
	return &Asset{ID: "corn", DefaultState: "tall", States: []AssetState{
		{ID: 1, State: "shoots", Tags: []string{"month-4", "month-5"}},
		{ID: 2, State: "half", Tags: []string{"month-6"}},
		{ID: 3, State: "tall", Tags: []string{"month-7", "month-8"}},
		{ID: 4, State: "shock", Tags: []string{"month-9", "month-10", "month-11"}},
		{ID: 5, State: "bare", Tags: []string{"month-12", "month-1", "month-2", "month-3"}},
	}}
}

// cribAsset has its fillings in no order, and each again in snow.
func cribAsset() *Asset {
	a := &Asset{ID: "crib", DefaultState: "fill4"}
	id := AssetStateID(1)
	for _, s := range []struct{ state, tag string }{
		{"fill4", "fill-76"}, {"fill0", "fill-0"}, {"fill2", "fill-26"}, {"fill1", "fill-1"}, {"fill3", "fill-51"},
	} {
		a.States = append(a.States,
			AssetState{ID: id, State: s.state, Tags: []string{s.tag}},
			AssetState{ID: id + 20, State: "winter-snowy-" + s.state, Tags: []string{TagSeasonPrefix + "winter-snowy", s.tag}})
		id++
	}
	return a
}

func crib(have, room int) *VillageObject {
	return &VillageObject{ID: "crib", AssetID: "crib", CurrentState: "?", Refreshes: []*ObjectRefresh{
		{GatherItem: "corn", AvailableQuantity: &have, MaxQuantity: &room, RefreshMode: RefreshModePeriodic},
	}}
}

// The minute sweep walks the corn through the year of the village, stock or no stock.
func TestTheSweepShowsTheCornOfTheMonth(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("no time zones: %v", err)
	}
	w := NewWorld(Repository{})
	w.Settings.Location = loc
	corn := &VillageObject{ID: "c", AssetID: "corn", CurrentState: "tall"}
	w.Assets = map[AssetID]*Asset{"corn": cornAsset()}
	w.VillageObjects = map[VillageObjectID]*VillageObject{"c": corn}

	want := []string{"bare", "bare", "bare", "shoots", "shoots", "half", "tall", "tall", "shock", "shock", "shock", "bare"}
	for i, state := range want {
		regenObjectRefresh(w, time.Date(2027, time.Month(i+1), 15, 17, 0, 0, 0, time.UTC))
		if corn.CurrentState != state {
			t.Errorf("month %d: %q, want %q", i+1, corn.CurrentState, state)
		}
	}
	// The night to April 1, by the clock of the village: midnight there is 04:00 UTC.
	corn.CurrentState = "shoots"
	for _, c := range []struct {
		hour int
		want string
	}{{2, "bare"}, {4, "shoots"}} {
		regenObjectRefresh(w, time.Date(2027, time.April, 1, c.hour, 0, 0, 0, time.UTC))
		if corn.CurrentState != c.want {
			t.Errorf("April 1, %d:00 UTC: %q, want %q", c.hour, corn.CurrentState, c.want)
		}
	}
	// The operator's month counts, as for the trees.
	w.Settings.VillageMonthOverride = 10
	regenObjectRefresh(w, time.Date(2027, time.April, 5, 12, 0, 0, 0, time.UTC))
	if corn.CurrentState != "shock" {
		t.Errorf("October by override: %q, want shock", corn.CurrentState)
	}
}

// A month without a picture leaves the plant as it is.
func TestAMonthWithoutAPictureChangesNothing(t *testing.T) {
	w := NewWorld(Repository{})
	w.Assets = map[AssetID]*Asset{"a": {ID: "a", DefaultState: "x", States: []AssetState{
		{ID: 1, State: "x", Tags: []string{"month-7"}},
		{ID: 2, State: "typo", Tags: []string{"month-", "month-13", "month-07", "month-+8", "month-0"}},
	}}}
	obj := &VillageObject{ID: "o", AssetID: "a", CurrentState: "typo"}
	w.VillageObjects = map[VillageObjectID]*VillageObject{"o": obj}
	regenObjectRefresh(w, time.Date(2027, time.August, 15, 12, 0, 0, 0, time.UTC))
	if obj.CurrentState != "typo" {
		t.Errorf("August: %q", obj.CurrentState)
	}
	regenObjectRefresh(w, time.Date(2027, time.July, 15, 12, 0, 0, 0, time.UTC))
	if obj.CurrentState != "x" {
		t.Errorf("July: %q", obj.CurrentState)
	}
}

// The five pictures of the crib, at their edges.
func TestTheCribShowsHowFullItIs(t *testing.T) {
	summer := time.Date(2027, time.July, 15, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		have, room int
		want       string
	}{
		{0, 480, "fill0"}, {1, 480, "fill1"}, {120, 480, "fill1"}, {121, 480, "fill2"}, {240, 480, "fill2"},
		{241, 480, "fill3"}, {360, 480, "fill3"}, {361, 480, "fill4"}, {400, 480, "fill4"}, {480, 480, "fill4"},
		{math.MaxInt32, math.MaxInt32, "fill4"}, {math.MaxInt32/2 + 1, math.MaxInt32, "fill3"},
	} {
		w := NewWorld(Repository{})
		w.Assets = map[AssetID]*Asset{"crib": cribAsset()}
		obj := crib(c.have, c.room)
		w.VillageObjects = map[VillageObjectID]*VillageObject{"crib": obj}
		regenObjectRefresh(w, summer)
		if obj.CurrentState != c.want {
			t.Errorf("%d of %d: %q, want %q", c.have, c.room, obj.CurrentState, c.want)
		}
	}
}

// Snow lies on the crib whatever is in it, and nothing fills it by itself: its row has no
// period.
func TestTheCribInSnowKeepsItsFill(t *testing.T) {
	w := NewWorld(Repository{})
	w.Settings.SnowTierDusting, w.Settings.SnowTierLight, w.Settings.SnowTierDeep = DefaultSnowTierDusting, DefaultSnowTierLight, DefaultSnowTierDeep
	w.Environment.SnowCoverX100 = 4500
	w.Assets = map[AssetID]*Asset{"crib": cribAsset()}
	obj := crib(100, 480)
	w.VillageObjects = map[VillageObjectID]*VillageObject{"crib": obj}
	for _, now := range []time.Time{time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC), time.Date(2028, 2, 10, 12, 0, 0, 0, time.UTC)} {
		regenObjectRefresh(w, now)
		if obj.CurrentState != "winter-snowy-fill1" || *obj.Refreshes[0].AvailableQuantity != 100 {
			t.Errorf("%s: %q with %d", now.Format("2006-01"), obj.CurrentState, *obj.Refreshes[0].AvailableQuantity)
		}
	}
}

// Taking corn out shows at once, not only at the next sweep.
func TestTakingFromTheCribShowsAtOnce(t *testing.T) {
	w := NewWorld(Repository{})
	w.Assets = map[AssetID]*Asset{"crib": cribAsset()}
	obj := crib(130, 480)
	obj.CurrentState = "fill2"
	w.VillageObjects = map[VillageObjectID]*VillageObject{"crib": obj}
	moses := &Actor{ID: "moses", Inventory: map[ItemKind]int{}}
	w.Actors = map[ActorID]*Actor{"moses": moses}
	at := time.Date(2027, time.July, 15, 12, 0, 0, 0, time.UTC)
	if _, err := applyGatherMint(w, moses, "crib", obj, obj.Refreshes[0], "corn", 30, at); err != nil {
		t.Fatal(err)
	}
	if obj.CurrentState != "fill1" || *obj.Refreshes[0].AvailableQuantity != 100 || moses.Inventory["corn"] != 30 {
		t.Errorf("%q with %d in the crib and %d taken", obj.CurrentState, *obj.Refreshes[0].AvailableQuantity, moses.Inventory["corn"])
	}
}

// Growth stages win over both new kinds of tag, and a thing with neither keeps its way.
func TestOtherThingsKeepTheirWay(t *testing.T) {
	w := NewWorld(Repository{})
	w.Assets = map[AssetID]*Asset{"wheat": {ID: "wheat", DefaultState: "ripe", States: []AssetState{
		{ID: 1, State: "cut", Tags: []string{"growth-1"}},
		{ID: 2, State: "ripe", Tags: []string{"growth-2"}},
		{ID: 3, State: "odd", Tags: []string{"month-7", "fill-0"}},
	}}}
	wheat := crib(2, 2)
	wheat.AssetID = "wheat"
	w.VillageObjects = map[VillageObjectID]*VillageObject{"wheat": wheat}
	regenObjectRefresh(w, time.Date(2027, time.July, 15, 12, 0, 0, 0, time.UTC))
	if wheat.CurrentState != "ripe" {
		t.Errorf("ripe wheat in July: %q", wheat.CurrentState)
	}
	if FollowsTheYear(heapAsset()) || fillTag(heapAsset(), nil) != "" {
		t.Error("the apple heap is taken for a plant with a year or a store")
	}
	row := crib(3, 4).Refreshes[0]
	if got := fillTag(&Asset{States: []AssetState{{State: "a", Tags: []string{"fill-", "fill-x", "fill--1", "fill-05"}}}}, row); got != "" {
		t.Errorf("malformed tags gave %q", got)
	}
}
