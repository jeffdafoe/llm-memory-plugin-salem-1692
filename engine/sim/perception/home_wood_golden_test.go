package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// home_wood_golden_test.go — LLM-1581: a family that sees its firewood running out, and the
// town's woodpile.

const (
	woodDay    = sim.DefaultHomeFireHoursPerDay * 60 * 100 // a day of winter fire
	woodBundle = sim.DefaultHomeWoodMinutesPerBundle * 100
)

// scottsWithWood is the Scotts' house on January 13, 78 days before the spring, with so many
// days of fire by the wall. Joseph has the coin and buys for it; Constance has little.
func scottsWithWood(reads sim.ActorID, minute, days int, change func(*sim.Snapshot, *sim.ActorSnapshot)) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	wood, dx, dy := days*woodDay, 0, 1
	millStart, millEnd := 7*60, 18*60
	at := func(x, y int) sim.WorldPos { return sim.WorldPos{X: float64(x*32 + 16), Y: float64(y*32 + 16)} }
	person := func(name string, coins int) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: name, State: sim.StateIdle, Pos: at(30, -69).Tile(), HomeStructureID: "scott_house",
			InsideStructureID: "scott_house", Coins: coins, Needs: map[sim.NeedKey]int{}}
	}
	jotham := person("Jotham Garrick", 40)
	jotham.HomeStructureID, jotham.InsideStructureID, jotham.WorkStructureID, jotham.Pos = "garrick_house", "sawmill", "sawmill", at(-27, -16).Tile()
	jotham.ScheduleStartMin, jotham.ScheduleEndMin, jotham.Goods = &millStart, &millEnd, sim.GoodsOf(map[sim.ItemKind]int{"firewood": 40})
	jotham.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "firewood", Source: sim.RestockSourceProduce, Max: 42}}}
	phase := sim.PhaseDay
	if minute >= 19*60 || minute < 7*60 {
		phase = sim.PhaseNight
	}
	snap := &sim.Snapshot{
		PublishedAt: hearthClock, LocalDateUTC: time.Date(2027, time.January, 13, 0, 0, 0, 0, time.UTC), LocalMinuteOfDay: &minute, Phase: phase,
		NeedThresholds: sim.NeedThresholds{}, ColdFrostPerMinuteX100: 20, ColdHomePerMinuteX100: 3,
		HomeWood: sim.HomeWoodRules{On: true, Percent: 100, DayNeed: woodDay, DaysToSpring: 78, Line: 78 * woodDay, Bundle: woodBundle, SharePurse: 30, ShareLoad: 10},
		Environment: sim.WorldEnvironment{Weather: "clear", TownWood: 6, TownShare: sim.TownShare{SetAside: 40},
			Carts: map[sim.CartID]*sim.Cart{"ox-cart": {ID: "ox-cart", Kind: sim.CartKindOx, Owner: "jotham", At: at(-30, -11).Tile(), Facing: "west"}}},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{"firewood": {Name: "firewood", DisplayLabel: "firewood", DisplayLabelSingular: "bundle of firewood",
			DisplayLabelPlural: "bundles of firewood", CarryMax: 5, Capabilities: []string{"portable"}}},
		Assets: map[sim.AssetID]*sim.Asset{"woodpile": {ID: "woodpile", Category: "prop"}},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{"joseph": person("Joseph Scott", 20), "constance": person("Constance Scott", 6), "jotham": jotham},
		Structures: map[sim.StructureID]*sim.Structure{"scott_house": plainStructure("scott_house", "Scott Residence"),
			"garrick_house": plainStructure("garrick_house", "Garrick Residence"), "sawmill": plainStructure("sawmill", "Sawmill")},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"scott_house":   {ID: "scott_house", DisplayName: "Scott Residence", Pos: at(30, -70), HomeWood: &wood},
			"garrick_house": {ID: "garrick_house", DisplayName: "Garrick Residence", Pos: at(-46, -12)},
			"sawmill":       {ID: "sawmill", DisplayName: "Sawmill", Pos: at(-27, -16), OwnerActorID: "jotham", Tags: []string{sim.TagBusiness}},
			"town_pile": {ID: "town_pile", DisplayName: "Town Woodpile", AssetID: "woodpile", Pos: at(22, -42), LoiterOffsetX: &dx, LoiterOffsetY: &dy,
				Tags: []string{sim.TagTownWood}},
		},
	}
	if change != nil {
		change(snap, snap.Actors[reads])
	}
	return snap, reads, nil
}

// atTheTownsPile puts the reader of the scene before the pile.
func atTheTownsPile(change func(*sim.Snapshot, *sim.ActorSnapshot)) func(*sim.Snapshot, *sim.ActorSnapshot) {
	return func(s *sim.Snapshot, a *sim.ActorSnapshot) {
		a.InsideStructureID, a.Pos = "", sim.WorldPos{X: 22*32 + 16, Y: -41*32 + 16}.Tile()
		if change != nil {
			change(s, a)
		}
	}
}

func hadItsLoad(s *sim.Snapshot, _ *sim.ActorSnapshot) {
	s.Environment.TownShare.Loads = map[sim.StructureID]time.Time{"scott_house": s.PublishedAt.Add(-24 * time.Hour)}
}

func gideonNear(s *sim.Snapshot, _ *sim.ActorSnapshot) {
	s.Actors["gideon"] = &sim.ActorSnapshot{Kind: sim.KindNPCStateful, DisplayName: "Constable Gideon Marsh", State: sim.StateIdle,
		Pos: sim.WorldPos{X: 20*32 + 16, Y: -44*32 + 16}.Tile(), AttributeSlugs: []string{sim.AttrConstable}, Needs: map[sim.NeedKey]int{}}
}

func init() {
	add := func(name, summary string, reads sim.ActorID, minute, days int, change func(*sim.Snapshot, *sim.ActorSnapshot)) {
		perceptionScenarios = append(perceptionScenarios, perceptionScenario{name: name, summary: "LLM-1581: " + summary,
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return scottsWithWood(reads, minute, days, change)
			}})
	}
	const morning, evening = 10 * 60, 18 * 60
	add("wood_will_not_last_he_knows", "an evening at home, seven weeks of fire and eleven of winter. Joseph buys for the house and has counted.", "joseph", evening, 49, nil)
	add("wood_will_not_last_she_sees", "the same evening, his wife: she sees that the pile is low, and has no number.", "constance", evening, 49, nil)
	add("wood_under_half_he_can_buy", "a morning, three weeks of fire: he reads the way to the Sawmill.", "joseph", morning, 21, nil)
	add("wood_for_a_week_with_a_share", "a morning, five days of fire and little coin: the Sawmill, and the town's pile by right.", "joseph", morning, 5, nil)
	add("wood_for_a_week_share_taken", "the same, a day after the house had its load: the law is told as it is.", "joseph", morning, 5, hadItsLoad)
	add("no_wood_at_home_she_sees", "no wood at all, in the evening.", "constance", evening, 0, nil)
	add("chilled_in_a_house_without_fire", "a frost night in that house: the cold has come in, and goes no further than a chill.", "constance", 23*60, 0, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Needs[sim.ColdNeedKey] = 12 })
	add("slept_cold", "the morning after it.", "constance", 7*60+20, 0, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Needs[sim.ColdNeedKey], a.SleptCold = 13, true })
	add("at_the_towns_woodpile_by_right", "at the pile, the house in want and its load due.", "joseph", morning, 5, atTheTownsPile(nil))
	add("at_the_towns_woodpile_again_unseen", "at the pile the day after, the constable away: more would be taking from others.", "joseph", morning, 5, atTheTownsPile(hadItsLoad))
	add("at_the_towns_woodpile_again_seen", "the same, with the constable near.", "joseph", morning, 5, atTheTownsPile(func(s *sim.Snapshot, a *sim.ActorSnapshot) { hadItsLoad(s, a); gideonNear(s, a) }))
}

// atTheYard puts the reader of the scene in the Sawmill with Jotham, talking with him.
func atTheYard(change func(*sim.Snapshot, *sim.ActorSnapshot)) func(*sim.Snapshot, *sim.ActorSnapshot) {
	return func(s *sim.Snapshot, a *sim.ActorSnapshot) {
		jotham := s.Actors["jotham"]
		a.InsideStructureID, a.Pos, a.CurrentHuddleID, jotham.CurrentHuddleID = "sawmill", jotham.Pos, "h1", "h1"
		a.Coins, s.Actors["constance"].Coins = 60, 0
		a.Acquaintances, jotham.Acquaintances = map[string]sim.Acquaintance{"Jotham Garrick": {}}, map[string]sim.Acquaintance{a.DisplayName: {}}
		s.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{}
		s.Huddles = map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{"joseph": {}, "jotham": {}}, StartedAt: s.PublishedAt.Add(-5 * time.Minute)}}
		if change != nil {
			change(s, a)
		}
	}
}

// atHisBusiness puts the reader in the mill that is theirs, in its hours. The Sawmill is open from
// seven to six.
func atHisBusiness(change func(*sim.Snapshot, *sim.ActorSnapshot)) func(*sim.Snapshot, *sim.ActorSnapshot) {
	return func(s *sim.Snapshot, a *sim.ActorSnapshot) {
		start, end := 6*60, 22*60
		a.ScheduleStartMin, a.ScheduleEndMin, a.WorkStructureID, a.InsideStructureID = &start, &end, "mill", "mill"
		a.BusinessownerState = &sim.BusinessownerState{}
		s.Structures["mill"] = plainStructure("mill", "Mill")
		if change != nil {
			change(s, a)
		}
	}
}

// stillToMake: Jotham has so many bundles with him, three on his shelf, and makes more to order. In his own shop, which
// has no use for firewood, Joseph can take all of what is there.
func stillToMake(has int, inHisShop bool) func(*sim.Snapshot, *sim.ActorSnapshot) {
	return func(s *sim.Snapshot, joseph *sim.ActorSnapshot) {
		s.Actors["jotham"].Goods, s.Actors["jotham"].Shelved = sim.GoodsOf(map[sim.ItemKind]int{"firewood": has}), sim.GoodsOf(map[sim.ItemKind]int{"firewood": 3})
		s.Recipes = map[sim.ItemKind]*sim.ItemRecipe{"firewood": {OutputItem: "firewood", OutputQty: 6, RateQty: 6, RatePerHours: 1}}
		joseph.AtOwnShop = inHisShop
	}
}

// layingIn puts the scene on a day outside the winter, on which a house should have so many days
// of winter fire.
func layingIn(month time.Month, line int, change func(*sim.Snapshot, *sim.ActorSnapshot)) func(*sim.Snapshot, *sim.ActorSnapshot) {
	return func(s *sim.Snapshot, a *sim.ActorSnapshot) {
		s.LocalDateUTC = time.Date(2027, month, 20, 0, 0, 0, 0, time.UTC)
		percent := map[bool]int{true: 0, false: 25}[sim.SeasonOf(month) == sim.SeasonSummer]
		s.HomeWood.Percent, s.HomeWood.DayNeed, s.HomeWood.DaysToSpring, s.HomeWood.Line = percent, woodDay*percent/100, 0, line*woodDay
		s.Actors["joseph"].Coins, s.Actors["constance"].Coins = 60, 0
		if change != nil {
			change(s, a)
		}
	}
}

func loadForTheHouse(s *sim.Snapshot, _ *sim.ActorSnapshot) {
	at := s.PublishedAt.Add(-time.Minute)
	s.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{42: {ID: 42, State: sim.PayLedgerStateAccepted, BuyerID: "joseph", SellerID: "jotham", ItemKind: "firewood", Qty: 12, Amount: 14, CartFee: 2, CreatedAt: at, ResolvedAt: at, HuddleID: "h1"}}
	s.Orders = map[sim.OrderID]*sim.Order{42: {ID: 42, LedgerID: 42, State: sim.OrderStateReady, BuyerID: "joseph", SellerID: "jotham", Item: "firewood", Qty: 12, Amount: 14, CartFee: 2,
		ConsumerIDs: []sim.ActorID{"joseph"}, CreatedAt: at, ReadyBy: s.LocalDateUTC, ExpiresAt: at.Add(48 * time.Hour)}}
}

func init() {
	add := func(name, summary string, reads sim.ActorID, days int, change func(*sim.Snapshot, *sim.ActorSnapshot)) {
		perceptionScenarios = append(perceptionScenarios, perceptionScenario{name: name, summary: "LLM-1581: " + summary,
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return scottsWithWood(reads, 10*60, days, change)
			}})
	}
	add("laying_in_behind_in_autumn", "a morning in October, thirty days of fire where ninety should lie. He buys for the house and reads of the ox cart.", "joseph", 30, layingIn(time.October, 90, nil))
	add("laying_in_behind_in_summer", "the same in July, in the words of the summer.", "joseph", 10, layingIn(time.July, 50, nil))
	add("a_load_for_the_house_at_the_yard", "he stands with the sawyer: a load to the house by the ox cart, or an armful to carry.", "joseph", 30, atTheYard(nil))
	add("a_load_for_the_house_is_paid_for", "just after the sale: where the cart brings it, and no word of buying more.", "joseph", 30, atTheYard(loadForTheHouse))
	add("sawyer_and_a_house_that_lays_in", "Jotham reads that houses have firewood brought too, and whose house the load is for.", "jotham", 30, func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
		atTheYard(loadForTheHouse)(s, s.Actors["joseph"])
		s.Actors["jotham"].Coins = 40
	})
}

// When a house that is behind reads of it, and what its people can do beside the sawyer.
func TestHomeWood_LayingIn(t *testing.T) {
	const load, armful = "To have a load brought to your house by the ox cart", "a qty up to 5"
	for _, tc := range []struct {
		name        string
		reads       sim.ActorID
		days        int
		change      func(*sim.Snapshot, *sim.ActorSnapshot)
		says, never []string
	}{
		{"eight bundles behind", "joseph", 86, layingIn(time.October, 90, nil), nil, []string{"## The wood at home"}},
		{"ten", "joseph", 85, layingIn(time.October, 90, nil), []string{"The nights are drawing in", "(destination: sawmill)", "comes to your house by the ox cart"}, nil},
		{"his wife", "constance", 30, layingIn(time.October, 90, nil), nil, []string{"## The wood at home"}},
		{"one is on its way", "joseph", 83, layingIn(time.October, 90, loadForTheHouse), nil, []string{"buy from", "ox cart; less"}},
		{"he has paid for one, and now she has the most coin", "constance", 30, layingIn(time.October, 90, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			loadForTheHouse(s, a)
			a.Coins = 70
		}), nil, []string{"buy from"}},
		{"with four coins", "joseph", 30, layingIn(time.October, 90, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Coins = 4 }), []string{"Firewood that you buy and carry home"}, []string{"ox cart"}},
		{"with none", "joseph", 30, layingIn(time.October, 90, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Coins = 0 }), nil, []string{"## The wood at home"}},
		{"at the yard", "joseph", 30, atTheYard(nil), []string{load, "a qty from 6 to 20", armful}, nil},
		{"at the yard with a small purse", "joseph", 30, atTheYard(func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Coins = 5 }), []string{"a qty up to 5"}, []string{load}},
		{"at the yard with coins for a load", "joseph", 30, atTheYard(func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Coins = 8 }), []string{load, "a qty of 6", armful}, nil},
		{"at the yard with one coin less", "joseph", 30, atTheYard(func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Coins = 7 }), []string{armful}, []string{load}},
		{"at the yard, no ox cart", "joseph", 30, atTheYard(func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.Environment.Carts = nil }), []string{armful}, []string{load}},
		{"at the yard, and it is paid for", "joseph", 30, atTheYard(loadForTheHouse), []string{"the ox cart brings it to the Scott Residence"}, []string{load, "## The wood at home"}},
		{"he has none with him and makes it", "joseph", 30, atTheYard(stillToMake(0, false)), []string{"makes more to order", "brought to your house by the ox cart once it is made", "a qty from 6 to 20", armful}, []string{"your business"}},
		{"the same, and no ox cart", "joseph", 30, atTheYard(func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			stillToMake(0, false)(s, a)
			s.Environment.Carts = nil
		}), []string{"makes more to order", "Order no more than 5 at a time"}, []string{"ox cart"}},
		{"Jotham comes to his shop with none", "joseph", 30, atTheYard(stillToMake(0, true)), []string{"brought to your house by the ox cart once it is made", "a qty from 6 to 20", armful}, []string{"your business"}},
		{"with some", "joseph", 30, atTheYard(stillToMake(4, true)), []string{"a qty up to 4"}, []string{"ox cart"}},
		{"with plenty", "joseph", 30, atTheYard(stillToMake(30, true)), []string{"a qty up to 30"}, []string{"ox cart"}},
		{"at the yard with wood enough", "joseph", 78, atTheYard(nil), nil, []string{"## The wood at home"}},
		{"at the yard, starving", "joseph", 30, atTheYard(func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Needs["hunger"] = 24 }), nil, []string{"## The wood at home"}},
	} {
		snap, id, warrants := scottsWithWood(tc.reads, 10*60, tc.days, tc.change)
		text := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		for _, want := range tc.says {
			if !strings.Contains(text, want) {
				t.Errorf("%s: does not say %q:\n%s", tc.name, want, text)
			}
		}
		for _, not := range tc.never {
			if strings.Contains(text, not) {
				t.Errorf("%s: says %q:\n%s", tc.name, not, text)
			}
		}
	}
}

// Who reads of the wood, and when.
func TestHomeWood_WhenItIsSaid(t *testing.T) {
	for _, tc := range []struct {
		name         string
		reads        sim.ActorID
		minute, days int
		change       func(*sim.Snapshot, *sim.ActorSnapshot)
		said, ways   bool
	}{
		{"enough wood", "joseph", 18 * 60, 78, nil, false, false},
		{"nearly enough", "joseph", 18 * 60, 71, nil, false, false},
		{"short, in the evening", "joseph", 18 * 60, 60, nil, true, false},
		{"short, by day: eighteen days, more than a load", "joseph", 10 * 60, 60, nil, true, true},
		{"short, by day: she does not buy", "constance", 10 * 60, 60, nil, false, false},
		{"half, by day: he can go", "joseph", 10 * 60, 30, nil, true, true},
		{"half, by day: she does not buy", "constance", 10 * 60, 30, nil, false, false},
		{"half, in his hours", "joseph", 10 * 60, 30, func(_ *sim.Snapshot, a *sim.ActorSnapshot) {
			start, end := 7*60, 19*60
			a.ScheduleStartMin, a.ScheduleEndMin = &start, &end
		}, false, false},
		{"he hires out by the day, and daylight is his hours", "joseph", 10 * 60, 30, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.AttributeSlugs, s.DawnMinute, s.DuskMinute, s.DawnDuskMinuteOK = []string{sim.AttrWorker}, 7*60, 19*60, true
		}, true, true},
		{"at his own business in his hours", "joseph", 10 * 60, 30, atHisBusiness(nil), true, true},
		{"there in the evening: it is no place to worry", "joseph", 21 * 60, 30, atHisBusiness(nil), false, false},
		{"there, and the Sawmill is shut", "joseph", 18*60 + 30, 30, atHisBusiness(nil), false, false},
		{"there with no coin", "joseph", 10 * 60, 30, atHisBusiness(func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Coins = 0 }), false, false},
		{"there with a load on its way", "joseph", 10 * 60, 30, atHisBusiness(loadForTheHouse), false, false},
		{"there in autumn, behind", "joseph", 10 * 60, 30, layingIn(time.October, 90, atHisBusiness(nil)), true, true},
		{"his wife there: she does not buy", "constance", 10 * 60, 30, atHisBusiness(nil), false, false},
		{"half, at night", "joseph", 23 * 60, 30, nil, true, false},
		{"half, out of the house", "joseph", 18 * 60, 30, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.InsideStructureID = "" }, false, false},
		{"asleep", "joseph", 23 * 60, 30, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.State = sim.StateSleeping }, false, false},
		{"April, and no wood", "joseph", 18 * 60, 0, layingIn(time.April, 9, nil), true, true},
		{"April, with some", "joseph", 18 * 60, 8, layingIn(time.April, 9, nil), false, false},
		{"the rule is off", "joseph", 18 * 60, 0, func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.HomeWood = sim.HomeWoodRules{} }, false, false},
	} {
		snap, id, warrants := scottsWithWood(tc.reads, tc.minute, tc.days, tc.change)
		text := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		_, section, said := strings.Cut(text, "## The wood at home\n")
		section, _, _ = strings.Cut(section, "\n## ")
		if ways := strings.Contains(section, "destination: "); said != tc.said || ways != tc.ways {
			t.Errorf("%s: said %v with a way out %v, want %v, %v\n%s", tc.name, said, ways, tc.said, tc.ways, section)
		}
	}
}

// Who buys is one whose firewood goes on the pile, also with less coin. In a house where that
// is nobody the one with the most coin knows the count, and is not told that it would.
func TestHomeWood_WhoBuys(t *testing.T) {
	furnace := &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "firewood", Source: sim.RestockSourceBuy, Max: 12}}}
	reads := func(who sim.ActorID, change func(*sim.Snapshot, *sim.ActorSnapshot)) (counts, buys bool) {
		snap, id, warrants := scottsWithWood(who, 10*60, 30, change)
		text := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		return strings.Contains(text, "You have counted the bundles"), strings.Contains(text, "carry home goes on the pile")
	}
	hisFurnace := func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.Actors["joseph"].RestockPolicy = furnace }
	if counts, buys := reads("joseph", hisFurnace); counts || buys {
		t.Errorf("he keeps wood for his furnace, and she does not: he counts %v, buys %v", counts, buys)
	}
	if counts, buys := reads("constance", hisFurnace); !counts || !buys {
		t.Errorf("then it is she: she counts %v, buys %v", counts, buys)
	}
	alone := func(s *sim.Snapshot, a *sim.ActorSnapshot) { hisFurnace(s, a); delete(s.Actors, "constance") }
	if counts, buys := reads("joseph", alone); !counts || buys {
		t.Errorf("alone he counts %v, and is told to buy for the pile %v", counts, buys)
	}
}

// The scene and the command agree on when wood can be taken.
func TestTownPile_WhenItIsOffered(t *testing.T) {
	for _, tc := range []struct {
		name    string
		days    int
		change  func(*sim.Snapshot, *sim.ActorSnapshot)
		offered bool
		right   sim.ShareRight
	}{
		{"by right", 5, nil, true, sim.ShareYes},
		{"had it", 5, hadItsLoad, true, sim.ShareHadLoad},
		{"short, and more than a week", 30, nil, true, sim.ShareNoWant},
		{"with coin", 5, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Coins = 100 }, true, sim.ShareHasCoin},
		{"nothing set aside", 5, func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.Environment.TownShare.SetAside = 0 }, true, sim.ShareGone},
		{"wood enough", 78, nil, false, ""},
		{"a bare pile", 5, func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.Environment.TownShare.SetAside, s.Environment.TownWood = 0, 0
		}, false, sim.ShareGone},
		{"three tiles off", 5, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Pos.X += 3 }, false, ""},
	} {
		snap, id, warrants := scottsWithWood("joseph", 10*60, tc.days, atTheTownsPile(tc.change))
		p := Build(snap, id, warrants)
		right := sim.ShareRight("")
		if p.TownPile != nil {
			right = p.TownPile.Right
		}
		if p.TownPile.OffersWood() != tc.offered || right != tc.right {
			t.Errorf("%s: offered %v, right %q; want %v, %q", tc.name, p.TownPile.OffersWood(), right, tc.offered, tc.right)
		}
		if says := strings.Contains(combinedPrompt(Render(p, DefaultRenderConfig())), "take_wood"); says != tc.offered {
			t.Errorf("%s: the scene names the tool: %v, want %v", tc.name, says, tc.offered)
		}
	}
}
