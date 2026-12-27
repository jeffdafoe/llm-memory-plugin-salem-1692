package sim

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
)

func TestComputeCoinSupply(t *testing.T) {
	// nil snapshot → zero value, no panic (the ConfigWarnings nil-safety posture).
	if got := ComputeCoinSupply(nil); got != (CoinSupply{}) {
		t.Errorf("nil snapshot = %+v, want zero value", got)
	}

	snap := &Snapshot{
		Actors: map[ActorID]*ActorSnapshot{
			"hannah": {Kind: KindNPCShared, Coins: 25},  // resident NPC
			"josiah": {Kind: KindNPCStateful, Coins: 3}, // resident NPC
			"bram":   {Kind: KindPC, Coins: 100},        // PC — resident (coin that stays)
			"factor": {Kind: KindNPCShared, Coins: 200, // transient visitor — passing through
				VisitorState: &VisitorState{Archetype: "peddler"}},
			"pauper": {Kind: KindNPCShared, Coins: 0, // broke visitor — still a holder, adds 0 to Visitor
				VisitorState: &VisitorState{Archetype: "pilgrim"}},
			"statue": {Kind: KindDecorative, Coins: 999}, // scenery — excluded (LLM-410 req)
			"ghost":  nil,                                // nil entry — skipped, no panic
		},
		Environment: WorldEnvironment{TownChest: 42},

		VisitorCoinBandLowPerVillager:  53,
		VisitorCoinBandHighPerVillager: 76,
	}

	got := ComputeCoinSupply(snap)
	want := CoinSupply{
		Total:    25 + 3 + 100 + 200, // statue's 999 excluded; pauper adds 0; chest not a purse
		Resident: 25 + 3 + 100,
		Visitor:  200, // pauper the broke visitor contributes 0
		Holders:  5,   // hannah, josiah, bram, factor, pauper — statue + nil ghost excluded
		Chest:    42,
		Band:     CoinBand{Villagers: 2, Low: 106, High: 152}, // hannah and josiah; bram is a player
	}
	if got != want {
		t.Errorf("ComputeCoinSupply = %+v, want %+v", got, want)
	}
}

// A decorative actor holding coin (a data anomaly, or a decorative given a purse
// some day) never enters the supply — the explicit LLM-410 exclusion.
func TestComputeCoinSupply_ExcludesDecorativeWithCoins(t *testing.T) {
	snap := &Snapshot{Actors: map[ActorID]*ActorSnapshot{
		"statue": {Kind: KindDecorative, Coins: 500},
	}}
	if got := ComputeCoinSupply(snap); got != (CoinSupply{}) {
		t.Errorf("decorative-only supply = %+v, want zero value", got)
	}
}

// coinBandVillage is n resident villagers holding coinsEach, beside everyone who
// must not count as a head: a player, a visitor and a decorative actor.
func coinBandVillage(n, coinsEach int) map[ActorID]*Actor {
	actors := map[ActorID]*Actor{
		"player":  {ID: "player", Kind: KindPC},
		"factor":  {ID: "factor", Kind: KindNPCShared, Coins: 5000, VisitorState: &VisitorState{Archetype: "factor"}},
		"washing": {ID: "washing", Kind: KindDecorative, Coins: 5000},
		"ghost":   nil,
	}
	for i := 0; i < n; i++ {
		id := ActorID(fmt.Sprintf("villager-%02d", i))
		kind := KindNPCStateful
		if i%2 == 1 {
			kind = KindNPCShared // both NPC kinds are villagers
		}
		actors[id] = &Actor{ID: id, Kind: kind, Coins: coinsEach}
	}
	return actors
}

// LLM-1595: the limits follow the resident head count, and only that.
func TestEffectiveCoinBand(t *testing.T) {
	for _, c := range []struct {
		name            string
		villagers       int
		perLow, perHigh int
		want            CoinBand
	}{
		{"the village of 2026-12-27", 21, 53, 76, CoinBand{Villagers: 21, Low: 1113, High: 1596}},
		{"one more villager lifts both limits", 22, 53, 76, CoinBand{Villagers: 22, Low: 1166, High: 1672}},
		{"not configured stays not configured", 21, 0, 0, CoinBand{Villagers: 21}},
		{"no low limit", 21, 0, 76, CoinBand{Villagers: 21, High: 1596}},
		{"nobody lives here", 0, 53, 76, CoinBand{}},
		{"an absurd setting does not wrap around", 2, 53, math.MaxInt, CoinBand{Villagers: 2, Low: 106, High: math.MaxInt}},
		{"a negative row edited by hand is off", 21, -5, 76, CoinBand{Villagers: 21, High: 1596}},
	} {
		w := &World{Actors: coinBandVillage(c.villagers, 10)}
		w.Settings.VisitorCoinBandLowPerVillager = c.perLow
		w.Settings.VisitorCoinBandHighPerVillager = c.perHigh
		if got := effectiveCoinBand(w); got != c.want {
			t.Errorf("%s: band = %+v, want %+v", c.name, got, c.want)
		}
	}
}

// The operator's gauge must show the limits the spawn valve uses: the snapshot
// reading and the world reading agree, through the real publish.
func TestCoinSupplyBand_SnapshotAgreesWithWorld(t *testing.T) {
	w := NewWorld(Repository{})
	w.Actors = coinBandVillage(21, 10)
	delete(w.Actors, "ghost") // the publish clones every actor
	w.Settings.VisitorCoinBandLowPerVillager = 53
	w.Settings.VisitorCoinBandHighPerVillager = 76
	got := ComputeCoinSupply(w.buildPublishedSnapshot())
	if want := effectiveCoinBand(w); got.Band != want || want.High != 1596 {
		t.Errorf("snapshot band = %+v, world band = %+v, want both with high 1596", got.Band, want)
	}
	if got.Resident != residentCoinOnMap(w) {
		t.Errorf("resident = %d, world says %d", got.Resident, residentCoinOnMap(w))
	}
}

// Adding a villager opens a band that the same coin had closed, for both users.
func TestCoinBand_BothUsersFollowTheHeadCount(t *testing.T) {
	village := func(n int) *World {
		w := &World{Actors: coinBandVillage(n, 0)}
		w.Actors["player"].Coins = 1600 // a player's coin is part of the resident sum
		w.Settings.VisitorCoinBandHighPerVillager = 76
		w.Settings.VisitorMerchantCorrectionChancePermille = 1000
		return w
	}
	r := rand.New(rand.NewSource(1))

	over := village(21) // 1600 coins, limit 1596
	if got := rollVisitorSpawn(over, r); !got.Corrective || got.Direction != TradeDirectionSell {
		t.Errorf("21 villagers: roll = %+v, want a corrective seller", got)
	}
	if carterBandOpen(over) {
		t.Error("21 villagers: the carter's band is open over the limit")
	}

	under := village(22) // limit 1672
	if got := rollVisitorSpawn(under, r); got.Corrective {
		t.Errorf("22 villagers: roll = %+v, want no correction", got)
	}
	if !carterBandOpen(under) {
		t.Error("22 villagers: the carter's band is shut under the limit")
	}
}
