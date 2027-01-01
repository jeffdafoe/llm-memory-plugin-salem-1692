package sim_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// newWatchPay is a watch hut of Moses's with his crib, and a town chest. Noon, so that no step
// of a test goes over midnight by itself.
func newWatchPay(t *testing.T, chest, corn int) *watchHut {
	t.Helper()
	h := newWatchHut(t)
	h.now = time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	h.seen()
	h.w.Settings.PublicWorksChestReserve = 50
	h.w.Environment.TownChest = chest
	h.w.Actors["moses"] = &sim.Actor{ID: "moses", Kind: sim.KindNPCStateful, LLMAgent: "moses", DisplayName: "Moses James", State: sim.StateIdle, Pos: sim.TilePos{X: 40, Y: 40}}
	h.w.Actors["ann"].DisplayName = "Ann"
	h.w.VillageObjects["hut"].OwnerActorID = "moses"
	h.w.Assets["crib"] = &sim.Asset{ID: "crib", Name: "Corn Crib", States: []sim.AssetState{{State: "fill0", Tags: []string{sim.TagFillPrefix + "0"}}}}
	most := 480
	h.w.VillageObjects["crib"] = &sim.VillageObject{ID: "crib", AssetID: "crib", OwnerActorID: "moses", CurrentState: "fill0",
		Refreshes: []*sim.ObjectRefresh{{AvailableQuantity: &corn, MaxQuantity: &most, GatherItem: sim.CornItem}}}
	return h
}

func (h *watchHut) corn() int { return *h.w.VillageObjects["crib"].Refreshes[0].AvailableQuantity }

// keep lets a player keep a whole watch and come down again.
func (h *watchHut) keep(who sim.ActorID, sheaves int) sim.WatchOutcome {
	h.t.Helper()
	h.do(sim.PlayInWatchHut, who, nil)
	got, err := sim.EndWatchInHut(who, "hut", &sheaves, h.now).Fn(h.w)
	if err != nil {
		h.t.Fatal(err)
	}
	h.do(sim.LeaveWatchHut, who, nil)
	h.after(time.Minute)
	return got.(sim.WatchOutcome)
}

func (h *watchHut) brings(who sim.ActorID, sheaves, coins, baskets int, words string) {
	h.t.Helper()
	purse, chest, corn := h.w.Actors[who].Coins, h.w.Environment.TownChest, h.corn()
	got := h.keep(who, sheaves)
	if got.Coins != coins || got.Baskets != baskets || got.Words != words {
		h.t.Errorf("%s, %d sheaves: %+v, want %d coins, %d baskets, %q", who, sheaves, got, coins, baskets, words)
	}
	if h.w.Actors[who].Coins != purse+coins || h.w.Environment.TownChest != chest-coins || h.corn() != corn-baskets {
		h.t.Errorf("%s, %d sheaves: purse %d, chest %d, corn %d do not fit %+v", who, sheaves, h.w.Actors[who].Coins, h.w.Environment.TownChest, h.corn(), got)
	}
}

const (
	hadYours  = "The town pays for one watch a day, and you have had yours."
	lostWatch = "The town pays nothing for a watch that is lost."
)

// What is left of 20 sheaves, for a player's first watch of a day with a full enough crib.
func TestWatchPay_BySheaves(t *testing.T) {
	for _, tc := range []struct{ sheaves, coins, baskets int }{
		{20, 12, 0}, {19, 11, 0}, {17, 10, 0}, {16, 10, 1}, {11, 7, 1}, {10, 6, 2}, {4, 2, 2}, {3, 2, 3}, {1, 1, 3}, {0, 0, 3},
		{-5, 0, 3}, {99, 12, 0},
	} {
		got := newWatchPay(t, 1000, 400).keep("ann", tc.sheaves)
		if got.Coins != tc.coins || got.Baskets != tc.baskets {
			t.Errorf("%d sheaves: %d coins and %d baskets, want %d and %d", tc.sheaves, got.Coins, got.Baskets, tc.coins, tc.baskets)
		}
	}
}

// One paid watch a day for each player, and three baskets a day for the village.
func TestWatchPay_ADay(t *testing.T) {
	h := newWatchPay(t, 1000, 400)
	h.brings("ann", 10, 6, 2, "Moses James hands you 6 coins out of the town chest.\n2 corn are gone from the crib.")
	h.brings("ann", 20, 0, 0, hadYours)
	// The village stops and starts again: the day's record is what was saved of it.
	saved, err := json.Marshal(h.w.Environment.WatchDay)
	if err != nil {
		t.Fatal(err)
	}
	h.w.Environment.WatchDay = sim.WatchDay{}
	if err := json.Unmarshal(saved, &h.w.Environment.WatchDay); err != nil {
		t.Fatalf("saved as %s: %v", saved, err)
	}
	h.brings("ben", 0, 0, 1, lostWatch+"\n1 corn is gone from the crib.")
	h.brings("ben", 20, 0, 0, hadYours) // the lost one was his first
	h.brings("ann", 0, 0, 0, hadYours)
	h.after(24 * time.Hour)
	h.brings("ann", 20, 12, 0, "Moses James hands you 12 coins out of the town chest.")
	h.brings("ben", 0, 0, 3, lostWatch+"\n3 corn are gone from the crib.")
}

// The day is the village's own, not that of the clock in London.
func TestWatchPay_TheVillagesDay(t *testing.T) {
	h := newWatchPay(t, 1000, 400)
	h.w.Settings.Location = time.FixedZone("village", -5*3600)
	h.now = time.Date(2027, 1, 2, 23, 30, 0, 0, time.UTC) // half past six in the evening
	h.seen()
	h.brings("ann", 20, 12, 0, "Moses James hands you 12 coins out of the town chest.")
	h.after(time.Hour)
	h.brings("ann", 20, 0, 0, hadYours)
	h.after(5 * time.Hour)
	h.brings("ann", 20, 12, 0, "Moses James hands you 12 coins out of the town chest.")
}

func TestWatchPay_TheChestKeepsItsReserve(t *testing.T) {
	h := newWatchPay(t, 55, 400)
	h.brings("ann", 20, 5, 0, "Moses James hands you 5 coins out of the town chest.")
	h.brings("ben", 20, 0, 0, "The town chest has no coins to spare for your watch.")
}

// The crib stays half full at least.
func TestWatchPay_ACribThatIsLow(t *testing.T) {
	for corn, baskets := range map[int]int{100: 0, 240: 0, 241: 1, 242: 2, 243: 3} {
		if got := newWatchPay(t, 1000, corn).keep("ann", 0); got.Baskets != baskets {
			t.Errorf("%d in the crib: %d gone, want %d", corn, got.Baskets, baskets)
		}
	}
}

// Nobody's hut, or that of a farmer who is in another village.
func TestWatchPay_NoFarmer(t *testing.T) {
	h := newWatchPay(t, 1000, 400)
	delete(h.w.Actors, "moses")
	h.brings("ann", 0, 0, 3, lostWatch+"\n3 corn are gone from the crib.")
	h.w.VillageObjects["hut"].OwnerActorID = ""
	h.brings("ben", 10, 6, 0, "The town pays you 6 coins.")
}

// An answer that got lost is given again and brings nothing more; a watch without the game,
// as on a phone, brings nothing and is not the day's first.
func TestWatchPay_SaidTwiceAndNoGame(t *testing.T) {
	h := newWatchPay(t, 1000, 400)
	h.do(sim.PlayInWatchHut, "ann", nil)
	h.do(overNoGame, "ann", nil)
	h.do(sim.LeaveWatchHut, "ann", nil)
	h.do(sim.PlayInWatchHut, "ann", nil)
	sheaves := 15
	var got []sim.WatchOutcome
	for range 2 {
		out, err := sim.EndWatchInHut("ann", "hut", &sheaves, h.now).Fn(h.w)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, out.(sim.WatchOutcome))
	}
	if got[0].Coins != 9 || got[0].Baskets != 1 || got[1] != got[0] {
		t.Errorf("answers %+v", got)
	}
	if h.w.Actors["ann"].Coins != 9 || h.w.Environment.TownChest != 991 || h.corn() != 399 {
		t.Errorf("purse %d, chest %d, corn %d", h.w.Actors["ann"].Coins, h.w.Environment.TownChest, h.corn())
	}
	// Somebody who is not up there gets nothing for saying it.
	out, err := sim.EndWatchInHut("ben", "hut", &sheaves, h.now).Fn(h.w)
	if err != nil || out.(sim.WatchOutcome) != (sim.WatchOutcome{}) {
		t.Errorf("ben: %+v, %v", out, err)
	}
}

// What the farmer hears, and what the record of the day says.
func TestWatchPay_TheFarmerHears(t *testing.T) {
	h := newWatchPay(t, 1000, 400)
	h.keep("ann", 20)
	h.keep("ann", 20) // no pay and no loss: nothing to hear
	h.keep("ann", 5)
	h.keep("ben", 10)
	var lines []string
	for _, n := range h.w.Actors["moses"].Notices {
		lines = append(lines, n.Data.(sim.WatchKeptChange).Line())
	}
	want := []string{
		"Ann kept watch over your corn from the watch hut. The town has paid 12 coins for it out of the town chest, so you owe nothing. Nothing is missing from your crib.",
		"Ann kept watch over your corn from the watch hut. The animals got in all the same, and 2 corn are gone from your crib.",
		"ben kept watch over your corn from the watch hut. The town has paid 6 coins for it out of the town chest, so you owe nothing. The animals got in all the same, and 1 corn is gone from your crib.",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("he hears\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if day := h.w.Environment.WatchDay; day.Day != "2027-01-02" || day.Lost != 3 || !slices.Equal(day.Watched, []sim.ActorID{"ann", "ben"}) {
		t.Errorf("the day: %+v", day)
	}
}
