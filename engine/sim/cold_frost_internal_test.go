package sim

import (
	"testing"
	"time"
)

// cold_frost_internal_test.go — LLM-1361. The frost branch of the cold exposure
// model: which nights freeze, who the frost bites, and how it takes turns with a
// storm. Dates are fixed, or set through the month override where the sweep reads
// the real clock, so nothing here depends on the day the tests run.

// villageTime is an instant given in the village's own zone.
func villageTime(t *testing.T, value string) (time.Time, *time.Location) {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load zone: %v", err)
	}
	at, err := time.ParseInLocation("2006-01-02 15:04", value, loc)
	if err != nil {
		t.Fatalf("parse %q: %v", value, err)
	}
	return at.UTC(), loc
}

// frostTestWorld is coldTestWorld under a clear sky at night in January, with
// the frost at its default rate and the actor outdoors.
func frostTestWorld() (*World, *Actor, *VillageObject) {
	w, a, hearth := coldTestWorld(WeatherClear, PhaseNight)
	w.Settings.ColdFrostPerMinuteX100 = DefaultColdFrostPerMinuteX100
	w.Settings.ColdThreadbareGarmentPerMinuteX100 = DefaultColdThreadbareGarmentPerMinuteX100
	w.Settings.GarmentThreadbareFractionX100 = DefaultGarmentThreadbareFractionX100
	w.Settings.VillageMonthOverride = int(time.January)
	w.ItemKinds = warmGarmentCatalog()
	w.ItemKinds["coat"].WearMinutes = 600
	return w, a, hearth
}

func wearSoundCoat(a *Actor) {
	a.Goods = GoodsOf(map[ItemKind]int{"coat": 1})
	a.Goods = GoodsOf(a.Goods.Counts())
}

func wearThreadbareCoat(a *Actor) {
	a.Goods = GoodsOf(map[ItemKind]int{"coat": 1})
	a.Goods = a.Goods.WithGarmentWear(map[ItemKind]int{"coat": 60}) // 60 of 600, under the 20% line
}

func TestColdRatePerMinuteX100_Frost(t *testing.T) {
	const recover = -DefaultColdClearRecoveryPerMinuteX100
	type change func(w *World, a *Actor, hearth *VillageObject, now time.Time)
	inside := func(_ *World, a *Actor, _ *VillageObject, _ time.Time) { a.InsideStructureID = "tavern" }
	storm := func(w *World, _ *Actor, _ *VillageObject, _ time.Time) { w.Environment.Weather = WeatherStorm }
	setting := func(v int) change {
		return func(w *World, _ *Actor, _ *VillageObject, _ time.Time) { w.Settings.ColdFrostPerMinuteX100 = v }
	}
	sound := func(_ *World, a *Actor, _ *VillageObject, _ time.Time) { wearSoundCoat(a) }
	threadbare := func(_ *World, a *Actor, _ *VillageObject, _ time.Time) { wearThreadbareCoat(a) }
	month := func(m time.Month) change {
		return func(w *World, _ *Actor, _ *VillageObject, _ time.Time) { w.Settings.VillageMonthOverride = int(m) }
	}

	tests := []struct {
		name    string
		changes []change
		want    int
	}{
		{"outdoors", nil, DefaultColdFrostPerMinuteX100},
		{"by day", []change{func(w *World, _ *Actor, _ *VillageObject, _ time.Time) { w.Phase = PhaseDay }}, recover},
		{"empty weather reads as clear", []change{func(w *World, _ *Actor, _ *VillageObject, _ time.Time) { w.Environment.Weather = "" }}, DefaultColdFrostPerMinuteX100},

		// A roof alone is enough; a fire still warms.
		{"indoors, no fire", []change{inside}, recover},
		{"indoors, lit hearth", []change{inside, func(_ *World, _ *Actor, h *VillageObject, now time.Time) {
			h.HearthLitUntil = now.Add(time.Hour)
		}}, -DefaultColdWarmRecoveryPerMinuteX100},

		// Coats: a sound one leaves the ordinary recovery, not a standstill.
		{"sound coat", []change{sound}, recover},
		{"threadbare coat", []change{threadbare}, 10},
		{"threadbare coat, odd rate rounds up", []change{threadbare, setting(1)}, 1},

		// The night multiplier must not reach the frost.
		{"night multiplier off", []change{func(w *World, _ *Actor, _ *VillageObject, _ time.Time) {
			w.Settings.ColdNightMultiplierX100 = 0
		}}, DefaultColdFrostPerMinuteX100},
		{"night multiplier tripled", []change{func(w *World, _ *Actor, _ *VillageObject, _ time.Time) {
			w.Settings.ColdNightMultiplierX100 = 300
		}}, DefaultColdFrostPerMinuteX100},

		// The setting: off and negative both read as no frost, so a clear night recovers.
		{"setting 0", []change{setting(0)}, recover},
		{"setting 0, threadbare coat", []change{setting(0), threadbare}, recover},
		{"setting negative", []change{setting(-20)}, recover},
		{"setting negative, threadbare coat", []change{setting(-20), threadbare}, recover},
		{"setting raised", []change{setting(40)}, 40},

		// A storm replaces the frost, whatever is worn: the storm rates, with nothing added.
		{"storm outdoors", []change{storm}, 150},
		{"storm outdoors, sound coat", []change{storm, sound}, 37},
		{"storm outdoors, threadbare coat", []change{storm, threadbare}, 90},
		{"storm indoors", []change{storm, inside}, 37},
		{"storm indoors, lit hearth", []change{storm, inside, func(_ *World, _ *Actor, h *VillageObject, now time.Time) {
			h.HearthLitUntil = now.Add(time.Hour)
		}}, -DefaultColdWarmRecoveryPerMinuteX100},

		// Winter is December to March.
		{"december", []change{month(time.December)}, DefaultColdFrostPerMinuteX100},
		{"march", []change{month(time.March)}, DefaultColdFrostPerMinuteX100},
		{"april", []change{month(time.April)}, recover},
		{"july", []change{month(time.July)}, recover},
		{"november", []change{month(time.November)}, recover},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now, _ := villageTime(t, "2026-07-04 23:00") // a July night; the override sets the month
			w, a, hearth := frostTestWorld()
			for _, c := range tt.changes {
				c(w, a, hearth, now)
			}
			if got := coldRatePerMinuteX100(w, a, now); got != tt.want {
				t.Errorf("rate = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestColdRatePerMinuteX100_FrostByVillageDate reads the real village date (no
// override): the winter starts and ends at the village's midnight, not at UTC's.
func TestColdRatePerMinuteX100_FrostByVillageDate(t *testing.T) {
	tests := []struct {
		at    string
		frost bool
	}{
		{"2026-11-30 23:59", false}, // already December in UTC
		{"2026-12-01 00:00", true},
		{"2027-03-31 23:59", true}, // already April in UTC
		{"2027-04-01 00:00", false},
	}
	for _, tt := range tests {
		t.Run(tt.at, func(t *testing.T) {
			now, loc := villageTime(t, tt.at)
			w, a, _ := frostTestWorld()
			w.Settings.VillageMonthOverride = 0
			w.Settings.Location = loc
			want := -DefaultColdClearRecoveryPerMinuteX100
			if tt.frost {
				want = DefaultColdFrostPerMinuteX100
			}
			if got := coldRatePerMinuteX100(w, a, now); got != want {
				t.Errorf("rate = %d, want %d", got, want)
			}
		})
	}
}

// adjustColdMinutes runs the sweep one minute at a time, as the ticker does.
func adjustColdMinutes(t *testing.T, w *World, minutes int) {
	t.Helper()
	for range minutes {
		if _, err := AdjustCold(1).Fn(w); err != nil {
			t.Fatalf("AdjustCold: %v", err)
		}
	}
}

// TestAdjustCold_FrostNight pins the pace Jeff chose, from dusk: chilled (10)
// after 50 minutes, red (16) after 80, and dawn turns it round.
func TestAdjustCold_FrostNight(t *testing.T) {
	w, a, _ := frostTestWorld()
	w.Phase = PhaseDay
	adjustColdMinutes(t, w, 30)
	if a.Needs[ColdNeedKey] != 0 {
		t.Fatalf("cold before dusk = %d, want 0", a.Needs[ColdNeedKey])
	}
	w.Phase = PhaseNight
	adjustColdMinutes(t, w, 49)
	if a.Needs[ColdNeedKey] != 9 {
		t.Fatalf("cold after 49 minutes = %d, want 9", a.Needs[ColdNeedKey])
	}
	adjustColdMinutes(t, w, 1)
	if a.Needs[ColdNeedKey] != 10 {
		t.Fatalf("cold after 50 minutes = %d, want 10", a.Needs[ColdNeedKey])
	}
	adjustColdMinutes(t, w, 30)
	if a.Needs[ColdNeedKey] != 16 {
		t.Fatalf("cold after 80 minutes = %d, want 16", a.Needs[ColdNeedKey])
	}
	w.Phase = PhaseDay
	adjustColdMinutes(t, w, 32) // 16 at 0.5 a minute
	if a.Needs[ColdNeedKey] != 0 {
		t.Fatalf("cold 32 minutes after dawn = %d, want 0", a.Needs[ColdNeedKey])
	}
}

// TestAdjustCold_StormInsideFrostNight: 20 minutes of frost, a 10-minute storm,
// then frost again. Each part moves at its own rate and nothing is added twice.
func TestAdjustCold_StormInsideFrostNight(t *testing.T) {
	w, a, _ := frostTestWorld()
	adjustColdMinutes(t, w, 20) // 20 × 20 = 400
	if a.Needs[ColdNeedKey] != 4 {
		t.Fatalf("cold before the storm = %d, want 4", a.Needs[ColdNeedKey])
	}
	w.Environment.Weather = WeatherStorm
	adjustColdMinutes(t, w, 10) // 10 × 150 = 1500
	if a.Needs[ColdNeedKey] != 19 {
		t.Fatalf("cold after the storm = %d, want 19 (the storm rate alone; both rates would give 21)", a.Needs[ColdNeedKey])
	}
	w.Environment.Weather = WeatherClear
	adjustColdMinutes(t, w, 5)
	if a.Needs[ColdNeedKey] != 20 {
		t.Fatalf("cold 5 minutes after the storm = %d, want 20 (the frost goes on)", a.Needs[ColdNeedKey])
	}
	a.InsideStructureID = "tavern" // any roof, no fire
	adjustColdMinutes(t, w, 40)
	if a.Needs[ColdNeedKey] != 0 {
		t.Fatalf("cold after 40 minutes under a roof = %d, want 0", a.Needs[ColdNeedKey])
	}
}

// TestAdjustCold_FrostCarrySignFlip: stepping in and out of the frost works the
// fraction off in the new direction and never mints a unit.
func TestAdjustCold_FrostCarrySignFlip(t *testing.T) {
	w, a, _ := frostTestWorld()
	a.Needs[ColdNeedKey] = 5
	check := func(step string, cold, carry int) {
		t.Helper()
		if a.Needs[ColdNeedKey] != cold || a.ColdCarryX100 != carry {
			t.Fatalf("%s: cold=%d carry=%d, want %d/%d", step, a.Needs[ColdNeedKey], a.ColdCarryX100, cold, carry)
		}
	}
	adjustColdMinutes(t, w, 4)
	check("4 minutes out", 5, 80)
	a.InsideStructureID = "tavern"
	adjustColdMinutes(t, w, 3) // 80 − 150 = −70
	check("3 minutes in", 5, -70)
	adjustColdMinutes(t, w, 1) // −120
	check("4 minutes in", 4, -20)
	a.InsideStructureID = ""
	adjustColdMinutes(t, w, 5) // −20 + 100 = 80
	check("5 minutes out again", 4, 80)
	adjustColdMinutes(t, w, 1)
	check("6 minutes out again", 5, 0)
}

// TestActorActionableRedNeed_Frost: a red villager is woken while the frost
// bites, and left alone once under a roof, in a sound coat, by day, or asleep.
func TestActorActionableRedNeed_Frost(t *testing.T) {
	now, _ := villageTime(t, "2026-12-17 22:00")
	later := now.Add(time.Hour)
	tests := []struct {
		name   string
		change func(w *World, a *Actor)
		want   bool
	}{
		{"outdoors", func(*World, *Actor) {}, true},
		{"threadbare coat", func(_ *World, a *Actor) { wearThreadbareCoat(a) }, true},
		{"not yet red", func(_ *World, a *Actor) { a.Needs[ColdNeedKey] = DefaultColdRedThreshold - 1 }, false},
		{"under a roof, no fire", func(_ *World, a *Actor) { a.InsideStructureID = "tavern" }, false},
		{"sound coat", func(_ *World, a *Actor) { wearSoundCoat(a) }, false},
		{"by day", func(w *World, _ *Actor) { w.Phase = PhaseDay }, false},
		{"frost off", func(w *World, _ *Actor) { w.Settings.ColdFrostPerMinuteX100 = 0 }, false},
		{"asleep", func(_ *World, a *Actor) { a.SleepingUntil = &later }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, a, _ := frostTestWorld()
			a.Needs[ColdNeedKey] = DefaultColdRedThreshold
			tt.change(w, a)
			key, ok := actorActionableRedNeed(w, a, now, 22*60)
			if ok != tt.want || (ok && key != ColdNeedKey) {
				t.Errorf("actionable = %v (%q), want %v", ok, key, tt.want)
			}
		})
	}
}

// TestAdjustCold_FrostDoesNotWakeHearthOwner: the stoke wake stays storm-only.
func TestAdjustCold_FrostDoesNotWakeHearthOwner(t *testing.T) {
	w, _, _ := frostTestWorld()
	owner := &Actor{ID: "hannah", Kind: KindNPCStateful, LLMAgent: "hannah", Needs: map[NeedKey]int{}, InsideStructureID: "tavern"}
	w.Actors[owner.ID] = owner
	adjustColdMinutes(t, w, 5)
	if hasWarrantKind(owner, WarrantKindHearthLow) {
		t.Error("a frost night woke the keeper to stoke")
	}
	// The same keeper and the same dead fire in a storm: woken.
	w.Environment.Weather = WeatherStorm
	adjustColdMinutes(t, w, 1)
	if !hasWarrantKind(owner, WarrantKindHearthLow) {
		t.Error("control: a storm did not wake the keeper, so the frost check above proves nothing")
	}
}

// TestSnapshotCarriesColdSettings: the cold line in the prompt reads the settings
// the sweep uses.
func TestSnapshotCarriesColdSettings(t *testing.T) {
	w, _, _ := frostTestWorld()
	w.Settings.ColdFrostPerMinuteX100 = 33
	if got := w.buildPublishedSnapshot().ColdFrostPerMinuteX100; got != 33 {
		t.Errorf("snapshot frost setting = %d, want 33", got)
	}
	w.Settings.ColdStormIndoorsPerMinuteX100 = 7
	if got := w.buildPublishedSnapshot().ColdStormIndoorsPerMinuteX100; got != 7 {
		t.Errorf("snapshot indoor storm setting = %d, want 7", got)
	}
	w.Settings.ColdNightMultiplierX100 = 130
	if got := w.buildPublishedSnapshot().ColdNightMultiplierX100; got != 130 {
		t.Errorf("snapshot night multiplier = %d, want 130", got)
	}
}
