package sim

import (
	"testing"
	"time"
)

// home_fire_internal_test.go — LLM-1366. Whose fire warms whom, in the sweep.

func TestColdRatePerMinuteX100_HomeFire(t *testing.T) {
	const (
		byFire   = -DefaultColdWarmRecoveryPerMinuteX100
		bareRoof = -DefaultColdClearRecoveryPerMinuteX100
	)
	now := time.Now().UTC()
	villager := func(home, inside StructureID) *Actor {
		return &Actor{ID: "anne", Kind: KindNPCShared, LLMAgent: "anne", HomeStructureID: home, InsideStructureID: inside}
	}
	tests := []struct {
		name string
		// subject: who the rate is for. other, owner: more actors in the village, or nil.
		subject *Actor
		other   *Actor
		owner   *Actor
		hearth  time.Time // how long the Tavern's fire burns; zero is out
		calm    int       // under a clear sky by day, and on a frost night
		storm   int       // in a storm by day
	}{
		{name: "villager in their own home", subject: villager("walker_house", "walker_house"), calm: byFire, storm: byFire},
		{name: "villager alone in a neighbour's home", subject: villager("walker_house", "scott_house"),
			other: &Actor{ID: "joseph", Kind: KindNPCShared, HomeStructureID: "scott_house"}, calm: byFire, storm: byFire},
		{name: "villager with no home, a guest in one", subject: villager("", "scott_house"),
			other: &Actor{ID: "joseph", Kind: KindNPCShared, HomeStructureID: "scott_house", InsideStructureID: "scott_house"}, calm: byFire, storm: byFire},
		{name: "home of a villager who is only scenery", subject: villager("", "colby_house"),
			other: &Actor{ID: "ruth", Kind: KindDecorative, HomeStructureID: "colby_house"}, calm: byFire, storm: byFire},

		{name: "villager in a room that is nobody's home", subject: villager("walker_house", "meeting_house"),
			calm: bareRoof, storm: DefaultColdStormIndoorsPerMinuteX100},

		{name: "player in a home with its villager in", subject: &Actor{ID: "wendy", Kind: KindPC, LoginUsername: "wendy", InsideStructureID: "scott_house"},
			other: villager("scott_house", "scott_house"), calm: byFire, storm: byFire},
		{name: "player in an owner's home with only a scenery villager in", subject: &Actor{ID: "wendy", Kind: KindPC, LoginUsername: "wendy", InsideStructureID: "scott_house"},
			other: &Actor{ID: "ruth", Kind: KindDecorative, HomeStructureID: "colby_house", InsideStructureID: "scott_house"},
			owner: villager("scott_house", ""), calm: byFire, storm: byFire},
		{name: "player alone in a villager's home", subject: &Actor{ID: "wendy", Kind: KindPC, LoginUsername: "wendy", InsideStructureID: "scott_house"},
			other: villager("scott_house", ""), calm: bareRoof, storm: DefaultColdStormIndoorsPerMinuteX100},
		{name: "player in their own tent", subject: &Actor{ID: "wendy", Kind: KindPC, LoginUsername: "wendy", HomeStructureID: "tent", InsideStructureID: "tent"},
			calm: bareRoof, storm: DefaultColdStormIndoorsPerMinuteX100},
		{name: "villager visiting a player's tent", subject: villager("walker_house", "tent"),
			other: &Actor{ID: "wendy", Kind: KindPC, HomeStructureID: "tent", InsideStructureID: "tent"},
			calm:  bareRoof, storm: DefaultColdStormIndoorsPerMinuteX100},

		// The Tavern is John Ellis's home and a hearth: fed, or cold.
		{name: "keeper at home, hearth out", subject: villager("tavern", "tavern"),
			calm: bareRoof, storm: DefaultColdStormIndoorsPerMinuteX100},
		{name: "keeper at home, hearth lit", subject: villager("tavern", "tavern"), hearth: now.Add(time.Hour),
			calm: byFire, storm: byFire},
		{name: "guest of the keeper, hearth out", subject: villager("walker_house", "tavern"),
			other: &Actor{ID: "john", Kind: KindNPCStateful, HomeStructureID: "tavern", InsideStructureID: "tavern"},
			calm:  bareRoof, storm: DefaultColdStormIndoorsPerMinuteX100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, _, hearth := frostTestWorld()
			hearth.HearthLitUntil = tt.hearth
			w.Actors = map[ActorID]*Actor{tt.subject.ID: tt.subject}
			if tt.other != nil {
				w.Actors[tt.other.ID] = tt.other
			}
			if tt.owner != nil {
				w.Actors[tt.owner.ID] = tt.owner
			}
			if got := coldRatePerMinuteX100(w, tt.subject, now); got != tt.calm {
				t.Errorf("frost night: rate = %d, want %d", got, tt.calm)
			}
			w.Phase = PhaseDay
			if got := coldRatePerMinuteX100(w, tt.subject, now); got != tt.calm {
				t.Errorf("clear day: rate = %d, want %d", got, tt.calm)
			}
			w.Environment.Weather = WeatherStorm
			if got := coldRatePerMinuteX100(w, tt.subject, now); got != tt.storm {
				t.Errorf("storm by day: rate = %d, want %d", got, tt.storm)
			}
			w.Phase = PhaseNight
			want := tt.storm
			if want > 0 {
				want = want * DefaultColdNightMultiplierX100 / 100
			}
			if got := coldRatePerMinuteX100(w, tt.subject, now); got != want {
				t.Errorf("storm at night: rate = %d, want %d", got, want)
			}
		})
	}
}

// TestAdjustCold_HomeFireFollowsThePeople: the fire goes with the last villager
// out, and a player left behind has only the roof.
func TestAdjustCold_HomeFireFollowsThePeople(t *testing.T) {
	w, host, _ := frostTestWorld()
	host.HomeStructureID, host.InsideStructureID = "walker_house", "walker_house"
	player := &Actor{ID: "wendy", Kind: KindPC, LoginUsername: "wendy", InsideStructureID: "walker_house",
		Needs: map[NeedKey]int{ColdNeedKey: 20}}
	w.Actors[player.ID] = player

	adjustColdMinutes(t, w, 4) // by the fire: 2 a minute
	if player.Needs[ColdNeedKey] != 12 {
		t.Fatalf("cold with the host in = %d, want 12", player.Needs[ColdNeedKey])
	}
	host.InsideStructureID = ""
	adjustColdMinutes(t, w, 4) // a bare roof: half a one
	if player.Needs[ColdNeedKey] != 10 {
		t.Fatalf("cold after the host left = %d, want 10", player.Needs[ColdNeedKey])
	}
}

// TestActorActionableRedNeed_HomeFire: red cold wakes nobody in a warm home in a
// storm, and still wakes somebody under a bare roof.
func TestActorActionableRedNeed_HomeFire(t *testing.T) {
	now := time.Now().UTC()
	w, a, _ := frostTestWorld()
	w.Environment.Weather = WeatherStorm
	a.Needs[ColdNeedKey] = NeedMax
	a.HomeStructureID, a.InsideStructureID = "walker_house", "walker_house"
	if key, ok := actorActionableRedNeed(w, a, now, 22*60); ok {
		t.Errorf("at home by the fire: actionable %q, want none", key)
	}
	a.InsideStructureID = "meeting_house"
	if _, ok := actorActionableRedNeed(w, a, now, 22*60); !ok {
		t.Error("under a bare roof in a storm: not actionable, want cold")
	}
}

// TestAdjustCold_KeeperAtHomeStillFeedsTheHearth: the Tavern is its keeper's
// home, and a storm still wakes them to its dead fire.
func TestAdjustCold_KeeperAtHomeStillFeedsTheHearth(t *testing.T) {
	w, _, _ := frostTestWorld()
	w.Environment.Weather = WeatherStorm
	keeper := &Actor{ID: "hannah", Kind: KindNPCStateful, LLMAgent: "hannah", Needs: map[NeedKey]int{},
		HomeStructureID: "tavern", InsideStructureID: "tavern"}
	w.Actors[keeper.ID] = keeper
	adjustColdMinutes(t, w, 4) // 37 a minute at night
	if keeper.Needs[ColdNeedKey] != 1 {
		t.Errorf("keeper's cold = %d, want 1 (the dead hearth gives no warmth)", keeper.Needs[ColdNeedKey])
	}
	if !hasWarrantKind(keeper, WarrantKindHearthLow) {
		t.Error("the storm did not wake the keeper to the dead fire")
	}
}
