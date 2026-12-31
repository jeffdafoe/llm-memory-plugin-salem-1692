package sim

import (
	"testing"
	"time"
)

// home_wood_internal_test.go — LLM-1581. The wood of the homes: how much a house needs, what
// burns it, and what a house without any is like. The town's pile is in
// town_share_internal_test.go.

var (
	wolfMoon = time.Date(2027, time.January, 13, 12, 0, 0, 0, time.UTC) // noon, no Location: read in UTC
	aBundle  = DefaultHomeWoodMinutesPerBundle * 100
	aDay     = DefaultHomeFireHoursPerDay * 60 * 100 // of winter fire
	// anEmptyDay is a day of it in a house that stands empty while they all work.
	anEmptyDay = DefaultHomeFireHoursEmptyDays * 60 * 100
)

// woodVillage is the street of town_wood_internal_test.go with three houses: Elizabeth's, who
// is poor, the Scotts', and the Colbys', in which nobody has turns of their own.
func woodVillage(t *testing.T) *World {
	t.Helper()
	w := townVillage(t)
	s := &w.Settings
	s.HomeWoodEnabled, s.HomeWoodMinutesPerBundle, s.HomeFireHoursPerDay = true, DefaultHomeWoodMinutesPerBundle, DefaultHomeFireHoursPerDay
	s.HomeFireHoursEmptyDays = DefaultHomeFireHoursEmptyDays
	s.HomeFireWinterPercent, s.HomeFireSpringPercent, s.HomeFireSummerPercent, s.HomeFireAutumnPercent = 100, 25, 0, 25
	s.ColdHomePerMinuteX100, s.TownSharePurse, s.TownShareLoad = DefaultColdHomePerMinuteX100, DefaultTownSharePurse, DefaultTownShareLoad
	s.ColdFrostPerMinuteX100, s.ColdClearRecoveryPerMinuteX100, s.ColdWarmRecoveryPerMinuteX100 = DefaultColdFrostPerMinuteX100, DefaultColdClearRecoveryPerMinuteX100, DefaultColdWarmRecoveryPerMinuteX100
	s.NeedThresholds = DefaultNeedThresholds()
	for i, id := range []VillageObjectID{"ellis", "scott", "colby"} {
		w.VillageObjects[id] = &VillageObject{ID: id, AssetID: "door", Pos: cartTile(60+4*i, 20).Center()}
	}
	lives := func(id ActorID, home StructureID, coins int, kind ActorKind) {
		a := carter(id, 1, 1)
		if kind != KindDecorative {
			a.LLMAgent = "zbbs"
		}
		a.Kind, a.HomeStructureID, a.InsideStructureID, a.Coins = kind, home, home, coins
		a.Needs, a.RecentActions = map[NeedKey]int{}, NewRingBuffer[Action](4)
		w.Actors[id] = a
	}
	lives("elizabeth", "ellis", 14, KindNPCShared)
	lives("joseph", "scott", 120, KindNPCShared)
	lives("constance", "scott", 38, KindNPCShared)
	lives("ruth", "colby", 15, KindDecorative)
	return w
}

func woodOf(w *World, home VillageObjectID) int { return *w.VillageObjects[home].HomeWood }

func putWood(w *World, home VillageObjectID, wood int) { w.VillageObjects[home].HomeWood = &wood }

func TestDaysToSpring(t *testing.T) {
	for _, tc := range []struct {
		m         time.Month
		day, want int
	}{{time.December, 1, 121}, {time.December, 31, 91}, {time.January, 13, 78}, {time.February, 28, 32}, {time.February, 29, 32}, {time.March, 1, 31}, {time.March, 31, 1}, {time.April, 1, 0}, {time.November, 30, 0}} {
		if got := daysToSpring(tc.m, tc.day); got != tc.want {
			t.Errorf("%s %d: %d days, want %d", tc.m, tc.day, got, tc.want)
		}
	}
}

// A year of laying in: it only grows from April to December, only falls to the spring, and
// has no jump where the one meets the other.
func TestHomeWoodByNow_AYear(t *testing.T) {
	s := &WorldSettings{HomeFireWinterPercent: 100}
	at := func(d time.Time) int { return homeWoodByNow(s, DefaultHomeFireHoursPerDay, d.Month(), d.Day()) }
	if got := at(time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)); got != 0 {
		t.Errorf("April 1: %d", got)
	}
	if got := at(time.Date(2027, 12, 1, 0, 0, 0, 0, time.UTC)); got != 121*aDay {
		t.Errorf("December 1: %d, want a whole winter", got)
	}
	for d := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC); d.Before(time.Date(2028, 3, 31, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 1) {
		a, b := at(d), at(d.AddDate(0, 0, 1))
		stocking := d.Month() >= time.April && d.Month() <= time.November
		if stocking && b <= a || !stocking && b > a || max(a-b, b-a) > aDay+1 {
			t.Fatalf("%s: from %d to %d", d.Format("January 2"), a, b)
		}
	}
}

func TestTendHomeWood_WhatBurns(t *testing.T) {
	asleep := func(w *World, ids ...ActorID) {
		for _, id := range ids {
			w.Actors[id].State = StateSleeping
		}
	}
	for _, tc := range []struct {
		name   string
		at     time.Time
		wood   int
		change func(*World)
		burned int // of the Scotts' wood in ten minutes
		out    bool
	}{
		{"a winter's day", wolfMoon, 78 * aDay, nil, 1000, false},
		{"April", wolfMoon.AddDate(0, 3, 0), 78 * aDay, nil, 250, false},
		{"July", wolfMoon.AddDate(0, 6, 0), 78 * aDay, nil, 0, false},
		{"July, and no wood", wolfMoon.AddDate(0, 6, 0), 0, nil, 0, false},
		{"October", wolfMoon.AddDate(0, 9, 0), 78 * aDay, nil, 250, false},
		{"nobody is in", wolfMoon, 78 * aDay, func(w *World) {
			w.Actors["joseph"].InsideStructureID, w.Actors["constance"].InsideStructureID = "", "ellis"
		}, 0, false},
		{"only a player is in", wolfMoon, 78 * aDay, func(w *World) {
			w.Actors["joseph"].InsideStructureID, w.Actors["constance"].InsideStructureID = "", ""
			w.Actors["wendy"] = &Actor{ID: "wendy", Kind: KindPC, InsideStructureID: "scott"}
		}, 0, false},
		{"all asleep, and enough wood", wolfMoon, 78 * aDay, func(w *World) { asleep(w, "joseph", "constance") }, 1000, false},
		{"all asleep, and half of it", wolfMoon, 78*aDay/2 - 1, func(w *World) { asleep(w, "joseph", "constance") }, 0, true},
		{"one still up, and half of it", wolfMoon, 78*aDay/2 - 1, func(w *World) { asleep(w, "joseph") }, 1000, false},
		{"the last of it", wolfMoon, 400, nil, 400, true},
		{"none", wolfMoon, 0, nil, 0, true},
		{"the rule is off", wolfMoon, 0, func(w *World) { w.Settings.HomeWoodEnabled = false }, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := woodVillage(t)
			for _, home := range []VillageObjectID{"ellis", "scott", "colby"} {
				putWood(w, home, tc.wood)
			}
			if tc.change != nil {
				tc.change(w)
			}
			tendHomeWood(w, 10, tc.at)
			if got := tc.wood - woodOf(w, "scott"); got != tc.burned {
				t.Errorf("%d burned, want %d", got, tc.burned)
			}
			if got := w.VillageObjects["scott"].HomeFireOut; got != tc.out {
				t.Errorf("the fire is out: %v, want %v", got, tc.out)
			}
		})
	}
}

// What the clients are told: once when it goes out, once when it can burn again.
func TestTendHomeWood_TellsOnce(t *testing.T) {
	w := woodVillage(t)
	var told []bool
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if c, ok := e.(*HomeFireChanged); ok && c.ObjectID == "scott" {
			told = append(told, c.Out)
		}
	}))
	putWood(w, "scott", 1500)
	for range 4 {
		tendHomeWood(w, 10, wolfMoon)
	}
	putWood(w, "scott", aBundle)
	tendHomeWood(w, 1, wolfMoon)
	tendHomeWood(w, 1, wolfMoon)
	if len(told) != 2 || !told[0] || told[1] {
		t.Errorf("told %v, want out and then not", told)
	}
}

func TestSeedHomeWood(t *testing.T) {
	w := woodVillage(t)
	tendHomeWood(w, 0, wolfMoon)
	full := 78 * aDay
	if got := woodOf(w, "scott"); got != full {
		t.Errorf("the Scotts begin with %d, want %d", got, full)
	}
	missing := full / 2 / aBundle
	if got := woodOf(w, "ellis"); got != full-missing*aBundle {
		t.Errorf("Elizabeth has little coin and begins with %d, want about half, %d", got, full-missing*aBundle)
	}
	if got := woodOf(w, "colby"); got != full {
		t.Errorf("the Colbys can do nothing about it and begin with %d, want %d", got, full)
	}
	if got := w.Environment.TownShare.SetAside; got != missing {
		t.Errorf("%d bundles are set aside, want the half that Elizabeth lacks, %d", got, missing)
	}
	if w.VillageObjects["inn"].HomeWood != nil || w.VillageObjects[VillageObjectID(hall)].HomeWood != nil {
		t.Error("a building where nobody lives has wood")
	}
	refreshObjectStockState(w, w.VillageObjects["pile"])
	if got := w.VillageObjects["pile"].CurrentState; got != "default" {
		t.Errorf("the town's pile looks %q", got)
	}
	// Only once, also when the house is out of wood.
	putWood(w, "scott", 0)
	tendHomeWood(w, 0, wolfMoon)
	if got := woodOf(w, "scott"); got != 0 {
		t.Errorf("the Scotts were given %d more", got)
	}

	// No pile to put the other half on: she has all of it.
	w = woodVillage(t)
	delete(w.VillageObjects, "pile")
	tendHomeWood(w, 0, wolfMoon)
	if got := woodOf(w, "ellis"); got != full || w.Environment.TownShare.SetAside != 0 {
		t.Errorf("without a town's pile Elizabeth begins with %d, and %d are set aside", got, w.Environment.TownShare.SetAside)
	}

	// Off: nothing is given out.
	w = woodVillage(t)
	w.Settings.HomeWoodEnabled = false
	tendHomeWood(w, 1, wolfMoon)
	if w.VillageObjects["scott"].HomeWood != nil || w.Environment.TownShare.SetAside != 0 {
		t.Error("with the rule off a house was given wood")
	}
}

// A house that stands empty while they all work burns less, so it has to lay in less and it
// saves later. With somebody in it who has no workplace the fire never goes out.
func TestHomeWood_WhoIsInByDay(t *testing.T) {
	w := woodVillage(t)
	w.VillageObjects["inn"] = &VillageObject{ID: "inn", AssetID: "door"}
	house := func() House { return HouseOf(w.VillageObjects, "scott", w.household()) }
	works := func(at StructureID, ids ...ActorID) {
		for _, id := range ids {
			w.Actors[id].WorkStructureID = at
		}
	}
	for _, tc := range []struct {
		name              string
		joseph, constance StructureID // where they work
		day               int
	}{
		{"nobody has a workplace", "", "", aDay},
		{"one of the two has", "inn", "", aDay},
		{"the other has", "", "inn", aDay},
		{"both have", "inn", "hall", anEmptyDay},
		{"one works at home", "inn", "scott", aDay},
	} {
		t.Run(tc.name, func(t *testing.T) {
			works(tc.joseph, "joseph")
			works(tc.constance, "constance")
			rules := homeWoodRules(w, wolfMoon).For(house())
			if rules.DayNeed != tc.day || rules.Line != 78*tc.day || rules.For(house()) != rules {
				t.Errorf("a day takes %d, want %d, and they should have %d; asked twice %d", rules.DayNeed, tc.day, rules.Line, rules.For(house()).DayNeed)
			}
			w.VillageObjects["scott"].HomeWood = nil
			tendHomeWood(w, 0, wolfMoon)
			if got := woodOf(w, "scott"); got != 78*tc.day {
				t.Errorf("they begin with %d, want %d", got, 78*tc.day)
			}
			for _, id := range []ActorID{"joseph", "constance"} {
				w.Actors[id].State = StateSleeping
			}
			for _, half := range []int{78 * tc.day / 2, 78*tc.day/2 - 1} {
				putWood(w, "scott", half)
				tendHomeWood(w, 0, wolfMoon)
				if got, want := w.VillageObjects["scott"].HomeFireOut, half < 78*tc.day/2; got != want {
					t.Errorf("asleep with %d: the fire is out: %v, want %v", half, got, want)
				}
			}
		})
	}

	// With the hours of one kind of house set to 0, the other kind keeps its own.
	w.Settings.HomeFireHoursPerDay = 0
	for constance, day := range map[StructureID]int{"": 0, "inn": DefaultHomeFireHoursEmptyDays * 60 * 100} {
		works("inn", "joseph")
		works(constance, "constance")
		w.VillageObjects["scott"].HomeWood = nil
		tendHomeWood(w, 0, wolfMoon)
		if got := homeWoodRules(w, wolfMoon).For(house()); got.DayNeed != day || got.Line != 78*day || woodOf(w, "scott") != 78*day {
			t.Errorf("no hours for a house with somebody in, she works at %q: a day takes %d, they should have %d and begin with %d, want %d a day", constance, got.DayNeed, got.Line, woodOf(w, "scott"), day)
		}
	}
	w.Settings.HomeFireHoursPerDay = DefaultHomeFireHoursPerDay

	// The share goes by the same week. What lasts six days with somebody always in lasts eleven
	// in a house that is empty by day.
	works("inn", "joseph", "constance")
	putWood(w, "scott", 6*aDay)
	w.Actors["joseph"].Coins, w.Actors["constance"].Coins = 1, 1
	w.Environment.TownShare.SetAside = 10
	share := func() ShareRight {
		return ShareOf(w.Environment.TownShare, homeWoodRules(w, wolfMoon), w.VillageObjects["scott"], house(), wolfMoon)
	}
	if got := share(); got != ShareNoWant {
		t.Errorf("both work, eleven days of wood: %s", got)
	}
	works("", "constance")
	if got := share(); got != ShareYes {
		t.Errorf("Constance is in all day, six days of wood: %s", got)
	}
}

// Nobody in the Colbys' house can buy or ask. In a village without an ox cart the town cannot
// have wood brought to them: their pile goes down with the winter, and never faster, however
// long the fire burns.
func TestTendHomeWood_AHouseOfScenery(t *testing.T) {
	w := woodVillage(t)
	w.Environment.Carts = nil
	tendHomeWood(w, 0, wolfMoon)
	for d := range 78 {
		at := wolfMoon.AddDate(0, 0, d)
		tendHomeWood(w, 24*60, at) // a fire all day and all night
		if got, want := woodOf(w, "colby"), (78-d)*aDay; got != want {
			t.Fatalf("%s: %d, want %d", at.Format("January 2"), got, want)
		}
		if w.VillageObjects["colby"].HomeFireOut {
			t.Fatalf("%s: their fire is out", at.Format("January 2"))
		}
	}
	if !w.VillageObjects["scott"].HomeFireOut {
		t.Error("the Scotts' wood lasted through the same fire")
	}
}

func TestLayPackWood(t *testing.T) {
	w := woodVillage(t)
	putWood(w, "ellis", 0)
	putWood(w, "scott", 0)
	w.Actors["elizabeth"].Goods.Set("firewood", 3)
	w.Actors["joseph"].Goods.Set("firewood", 4)
	w.Actors["joseph"].RestockPolicy = &RestockPolicy{Restock: []RestockEntry{{Item: "firewood", Source: RestockSourceForage}}}
	tendHomeWood(w, 0, wolfMoon)
	if got := woodOf(w, "ellis"); got != 3*aBundle || w.Actors["elizabeth"].Goods.Count("firewood") != 0 {
		t.Errorf("Elizabeth's pile has %d, her pack %d", got, w.Actors["elizabeth"].Goods.Count("firewood"))
	}
	if got := woodOf(w, "scott"); got != 0 || w.Actors["joseph"].Goods.Count("firewood") != 4 {
		t.Errorf("Joseph sells wood: his pile has %d, his pack %d", got, w.Actors["joseph"].Goods.Count("firewood"))
	}
	// On the way home it is still in the pack.
	w.Actors["elizabeth"].Goods.Set("firewood", 2)
	w.Actors["elizabeth"].InsideStructureID = ""
	tendHomeWood(w, 0, wolfMoon)
	if got := woodOf(w, "ellis"); got != 3*aBundle {
		t.Errorf("outdoors her pile has %d", got)
	}
}

// A frost night in a house without fire, by the real sweep: chilled, and never red.
func TestAdjustCold_AHomeWithoutFire(t *testing.T) {
	night := func(wood, cold int) (*World, *Actor) {
		w := woodVillage(t)
		w.Phase, w.Settings.VillageMonthOverride = PhaseNight, int(time.January)
		w.Environment.Weather = WeatherClear
		putWood(w, "ellis", wood)
		a := w.Actors["elizabeth"]
		a.State, a.Needs[ColdNeedKey] = StateSleeping, cold
		return w, a
	}
	minutes := func(w *World, n int) { // as the ticker does it
		for range n {
			mustRun(t, w, AdjustCold(1))
		}
	}
	red := DefaultNeedThresholds().Get(ColdNeedKey)
	w, a := night(0, 0)
	for hour := 1; hour <= 14; hour++ {
		minutes(w, 60)
		if got := a.Needs[ColdNeedKey]; hour == 5 && got >= 10 || hour == 6 && got < 10 || got >= red {
			t.Errorf("after %d hours the cold is %d", hour, got)
		}
	}
	if !a.SleptCold || a.Needs[ColdNeedKey] != red-1 {
		t.Errorf("at the end of the night: cold %d, slept cold %v", a.Needs[ColdNeedKey], a.SleptCold)
	}
	a.State, w.Phase = StateIdle, PhaseDay
	minutes(w, 60)
	if a.SleptCold || a.Needs[ColdNeedKey] != 0 {
		t.Errorf("an hour into the day: cold %d, slept cold %v", a.Needs[ColdNeedKey], a.SleptCold)
	}

	// A long step and a sharp setting stop there too, and leave nothing over.
	w, a = night(0, red-2)
	w.Settings.ColdHomePerMinuteX100, a.ColdCarryX100 = 250, 90
	mustRun(t, w, AdjustCold(30))
	now := time.Now().UTC()
	_, wakes := actorActionableRedNeed(w, a, now, localMinuteOfDay(w, now))
	if got := a.Needs[ColdNeedKey]; got != red-1 || a.ColdCarryX100 != 0 || wakes {
		t.Errorf("with a sharp setting: cold %d, %d over, wakes her %v; want %d, nothing and no", got, a.ColdCarryX100, wakes, red-1)
	}

	// In from the frost, red: it eases, and no further than that.
	w, a = night(0, red+3)
	minutes(w, 4)
	if got := a.Needs[ColdNeedKey]; got != red+1 {
		t.Errorf("colder than the house: %d after four minutes, want %d", got, red+1)
	}
	// The very minute that brings a sleeper down to that cold counts as sleeping in it.
	w, a = night(0, red)
	a.ColdCarryX100 = -50
	minutes(w, 1)
	if got := a.Needs[ColdNeedKey]; got != red-1 || !a.SleptCold {
		t.Errorf("down to the house's cold: %d, slept cold %v", got, a.SleptCold)
	}
	// With wood enough the fire burns through the night.
	w, a = night(121*aDay, 14)
	minutes(w, 10)
	if got := a.Needs[ColdNeedKey]; got != 0 {
		t.Errorf("by the fire: %d", got)
	}
	// A house that saves is as cold as one without, while they sleep.
	w, a = night(aDay, 0)
	minutes(w, 100)
	if got := a.Needs[ColdNeedKey]; got != 3 {
		t.Errorf("in a house that saves: %d after 100 minutes, want 3", got)
	}
	// Another roof keeps the frost out, as ever.
	w, a = night(0, 5)
	a.InsideStructureID = hall
	minutes(w, 10)
	if got := a.Needs[ColdNeedKey]; got != 0 {
		t.Errorf("under another roof: %d", got)
	}
}

func TestCloneVillageObject_HasItsOwnWood(t *testing.T) {
	w := woodVillage(t)
	putWood(w, "scott", 100)
	clone := CloneVillageObject(w.VillageObjects["scott"])
	*w.VillageObjects["scott"].HomeWood = 7
	if *clone.HomeWood != 100 {
		t.Errorf("the clone's wood went to %d with the world's", *clone.HomeWood)
	}
}

func TestHomePileLook(t *testing.T) {
	w := woodVillage(t)
	w.VillageObjects["hers"] = &VillageObject{ID: "hers", AssetID: "pile", CurrentState: "empty", OwnerActorID: "elizabeth", Tags: []string{TagHomeWood}}
	for _, tc := range []struct {
		wood int
		want string
	}{{121 * aDay, "default"}, {121 * aDay / 4, "default"}, {121*aDay/4 - 1, "low"}, {1, "low"}, {0, "empty"}} {
		putWood(w, "ellis", tc.wood)
		refreshObjectStockState(w, w.VillageObjects["hers"])
		if got := w.VillageObjects["hers"].CurrentState; got != tc.want {
			t.Errorf("with %d the pile looks %q, want %q", tc.wood, got, tc.want)
		}
	}
}
