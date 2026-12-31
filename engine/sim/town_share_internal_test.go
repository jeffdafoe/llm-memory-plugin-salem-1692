package sim

import (
	"strings"
	"testing"
	"time"
)

// town_share_internal_test.go — LLM-1581. Who may take of the town's wood, who takes, and what
// the constable gets to know.

// atThePile puts Elizabeth at the town's pile with so many bundles at home.
func atThePile(t *testing.T, bundles, setAside, forTheFire int) (*World, *Actor) {
	t.Helper()
	w := woodVillage(t)
	putWood(w, "ellis", bundles*aBundle)
	w.Environment.TownShare.SetAside, w.Environment.TownWood = setAside, forTheFire
	a := w.Actors["elizabeth"]
	a.InsideStructureID = ""
	at, ok := effectiveObjectLoiterTile(w, "pile")
	if !ok {
		t.Fatal("the pile has no place to stand")
	}
	a.Pos = at
	return w, a
}

// notices are what the constable has been told of the town's wood.
func notices(w *World) string {
	var out []string
	for _, n := range w.Actors["gideon"].Notices {
		if k := n.Data.Kind(); k == NoticeKindTownWoodTaken || k == NoticeKindTownWoodMissing {
			out = append(out, n.Data.Line())
		}
	}
	return strings.Join(out, "\n")
}

func TestShareOf(t *testing.T) {
	rules := HomeWoodRules{On: true, Percent: 100, DayNeed: aDay, DaysToSpring: 78, Bundle: aBundle, SharePurse: 30, ShareLoad: 10}
	week := 7 * aDay
	home := func(wood int) *VillageObject { return &VillageObject{ID: "ellis", HomeWood: &wood} }
	had := func(ago time.Duration) TownShare {
		return TownShare{SetAside: 5, Loads: map[StructureID]time.Time{"ellis": wolfMoon.Add(-ago)}}
	}
	poor := House{Home: true, Thinks: true, Coins: 29}
	for _, tc := range []struct {
		name string
		town TownShare
		home *VillageObject
		h    House
		want ShareRight
	}{
		{"poor and short", TownShare{SetAside: 5}, home(week), poor, ShareYes},
		{"a little more than a week", TownShare{SetAside: 5}, home(week + 1), poor, ShareNoWant},
		{"30 coins", TownShare{SetAside: 5}, home(0), House{Home: true, Coins: 30}, ShareHasCoin},
		{"sells wood", TownShare{SetAside: 5}, home(0), House{Home: true, SellsWood: true}, ShareSellsWood},
		{"six days after a load", had(6 * 24 * time.Hour), home(0), poor, ShareHadLoad},
		{"seven days after", had(7 * 24 * time.Hour), home(0), poor, ShareYes},
		{"nothing is set aside", TownShare{}, home(0), poor, ShareGone},
		{"never given wood", TownShare{SetAside: 5}, &VillageObject{ID: "ellis"}, poor, ShareNoWant},
	} {
		if got := ShareOf(tc.town, rules, tc.home, tc.h, wolfMoon); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

// By right, and then a second load in the same week: with the constable by, and without.
func TestTakeTownWood_TheShareAndMore(t *testing.T) {
	for _, tc := range []struct {
		name    string
		gideon  func(*Actor)
		seen    bool
		missing int
	}{
		{"he is in the Meeting House beside it", nil, true, 0},
		{"he is asleep there", func(a *Actor) { a.State = StateSleeping }, false, 10},
		{"he is on his rounds", func(a *Actor) { a.InsideStructureID, a.Pos = "", cartTile(2, 2) }, false, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, a := atThePile(t, 1, 25, 6)
			if tc.gideon != nil {
				tc.gideon(w.Actors["gideon"])
			}
			first, err := takeTownWood(w, a.ID, wolfMoon)
			if err != nil || !first.ByRight || first.Bundles != 10 {
				t.Fatalf("the first load: %+v, %v", first, err)
			}
			if got := notices(w); got != "" || w.Environment.TownShare.Missing != 0 {
				t.Fatalf("a load by right: the constable is told %q, %d missing", got, w.Environment.TownShare.Missing)
			}
			second, err := takeTownWood(w, a.ID, wolfMoon.Add(time.Hour))
			if err != nil || second.ByRight || second.Bundles != 10 {
				t.Fatalf("the second load: %+v, %v", second, err)
			}
			if got := woodOf(w, "ellis"); got != 21*aBundle || a.Goods.Count("firewood") != 0 {
				t.Errorf("at home %d bundles, in the pack %d", got/aBundle, a.Goods.Count("firewood"))
			}
			if w.Environment.TownShare.SetAside != 5 || w.Environment.TownWood != 6 {
				t.Errorf("%d and %d are left", w.Environment.TownShare.SetAside, w.Environment.TownWood)
			}
			if got := strings.Contains(notices(w), "elizabeth"); got != tc.seen || w.Environment.TownShare.Missing != tc.missing {
				t.Errorf("he is told %q; %d missing, want %d", notices(w), w.Environment.TownShare.Missing, tc.missing)
			}
		})
	}
}

// Everybody can walk to the pile from anywhere: by the id that the page at home gives, and by
// what it is called there and on the map.
func TestMoveTo_TheTownsWoodpile(t *testing.T) {
	for _, said := range []string{"pile", "Town Woodpile", "the town woodpile", "the town's woodpile"} {
		w, a := atThePile(t, 0, 20, 0)
		w.VillageObjects["pile"].DisplayName = "Town Woodpile"
		a.Pos.X += 5
		if _, err := MoveToDestination(a.ID, said, nil, RememberedPlaces{}, wolfMoon).Fn(w); err != nil {
			t.Errorf("%q: %v", said, err)
		} else if a.MoveIntent == nil || a.MoveIntent.Destination.ObjectID == nil || *a.MoveIntent.Destination.ObjectID != "pile" {
			t.Errorf("%q: she walks to %+v", said, a.MoveIntent)
		}
	}
}

// The wood set aside goes first, then that for the fire; never more than there is.
func TestTakeTownWood_TheLastOfIt(t *testing.T) {
	w, a := atThePile(t, 0, 4, 3)
	if got, err := takeTownWood(w, a.ID, wolfMoon); err != nil || !got.ByRight || got.Bundles != 4 || w.Environment.TownWood != 3 {
		t.Fatalf("by right she has only what is set aside: %+v, %v, %d for the fire", got, err, w.Environment.TownWood)
	}
	if got, err := takeTownWood(w, a.ID, wolfMoon); err != nil || got.ByRight || got.Bundles != 3 || w.Environment.TownWood != 0 {
		t.Fatalf("then the wood for the fire: %+v, %v, %d for the fire", got, err, w.Environment.TownWood)
	}
	if _, err := takeTownWood(w, a.ID, wolfMoon); err == nil || !strings.Contains(err.Error(), "bare") {
		t.Errorf("a bare pile: %v", err)
	}
	if got := w.VillageObjects["pile"].CurrentState; got != "empty" {
		t.Errorf("it looks %q", got)
	}
}

// A load that lights the fire again is told to the clients at once, also before the first sweep
// after a start, when the world has told nobody that it was out.
func TestTakeTownWood_TellsOfTheFire(t *testing.T) {
	w, a := atThePile(t, 0, 20, 0)
	var told []bool
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if c, ok := e.(*HomeFireChanged); ok {
			told = append(told, c.Out)
		}
	}))
	if _, err := takeTownWood(w, a.ID, wolfMoon); err != nil {
		t.Fatal(err)
	}
	if len(told) == 0 || told[len(told)-1] || w.VillageObjects["ellis"].HomeFireOut {
		t.Errorf("told %v", told)
	}
}

func TestTakeTownWood_Refusals(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		change     func(*World, *Actor)
	}{
		{"the rule is off", "no firewood of the town's", func(w *World, _ *Actor) { w.Settings.HomeWoodEnabled = false }},
		{"no pile", "no firewood of the town's", func(w *World, _ *Actor) { delete(w.VillageObjects, "pile") }},
		{"elsewhere", "not at the town's woodpile", func(_ *World, a *Actor) { a.Pos = cartTile(2, 2) }},
		{"indoors", "not at the town's woodpile", func(_ *World, a *Actor) { a.InsideStructureID = hall }},
		{"no home", "no house here", func(_ *World, a *Actor) { a.HomeStructureID = "" }},
		{"wood enough", "enough at your house", func(w *World, _ *Actor) { putWood(w, "ellis", 78*aDay) }},
		{"a player", "no firewood of the town's", func(_ *World, a *Actor) { a.Kind = KindPC }},
	} {
		w, a := atThePile(t, 0, 20, 5)
		tc.change(w, a)
		if _, err := takeTownWood(w, a.ID, wolfMoon); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
		if w.Environment.TownShare.SetAside != 20 || w.Environment.TownWood != 5 {
			t.Errorf("%s: wood is gone", tc.name)
		}
	}
}

// With the rule switched off again nothing of it goes on, and nothing of it is lost.
func TestTownShare_SwitchedOff(t *testing.T) {
	w := woodVillage(t)
	w.Settings.HomeWoodEnabled, w.Environment.TownWood = false, 0
	w.Environment.TownShare = TownShare{SetAside: 20, Missing: 10}
	tendHomeWood(w, 1, time.Date(2027, 1, 13, 17, 0, 0, 0, time.UTC))
	refreshObjectStockState(w, w.VillageObjects["pile"])
	if got := notices(w); got != "" || w.Environment.TownShare.SetAside != 20 || w.Environment.TownShare.Missing != 10 {
		t.Errorf("the constable reads %q; the share is %+v", got, w.Environment.TownShare)
	}
	if got := w.VillageObjects["pile"].CurrentState; got != "empty" {
		t.Errorf("the town's pile looks %q", got)
	}
}

// He finds what is missing late in the day, in the Meeting House, once, and not who took it.
func TestCountTownPile(t *testing.T) {
	w := woodVillage(t)
	w.Environment.TownShare.Missing = 10
	gideon := w.Actors["gideon"]
	at := func(hour int) { countTownPile(w, time.Date(2027, 1, 13, hour, 0, 0, 0, time.UTC)) }
	at(15)
	gideon.InsideStructureID = ""
	at(17)
	if got := notices(w); got != "" {
		t.Fatalf("too early, or out of the house: %q", got)
	}
	gideon.InsideStructureID = hall
	at(17)
	at(18)
	got := notices(w)
	if strings.Count(got, "10 bundles of firewood are gone") != 1 || strings.Contains(got, "elizabeth") || w.Environment.TownShare.Missing != 0 {
		t.Errorf("he reads %q; %d missing", got, w.Environment.TownShare.Missing)
	}
}
