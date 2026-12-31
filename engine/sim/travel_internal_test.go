package sim

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// travel_internal_test.go — LLM-1551: who can choose a journey and when, what he takes, and what
// becomes of him on the way to the sign. The names of the rows are those of the walk table on the
// ticket. The rows with a second village are in cmd/engine (travel_rows_test.go).

// travelVillage is a village on grass with a sign for Beverly 20 tiles from Lewis Walker, a hand
// with 60 coins and no work today, and an open road. It is one in the afternoon of a day on
// which he thinks of a journey.
func travelVillage(t *testing.T) (*World, *Actor) {
	t.Helper()
	w := signWorld(t)
	w.Settings.VillageName, w.Settings.Location = "Salem", time.UTC
	w.Settings.DawnTime, w.Settings.DuskTime = "07:00", "19:00"
	w.Settings.JourneyMaxCoins, w.Settings.JourneyMaxGoods = 500, 60
	w.Settings.TravelMaxAway, w.Settings.TravelEveryDays = 1, 1
	w.ItemKinds = map[ItemKind]*ItemKindDef{
		"bread":  {Name: "bread", Capabilities: []string{"portable"}, Satisfies: []ItemSatisfaction{{Attribute: "hunger", Immediate: 4}}},
		"cheese": {Name: "cheese", Capabilities: []string{"portable"}, Satisfies: []ItemSatisfaction{{Attribute: "hunger", Immediate: 6}}},
		"stew":   {Name: "stew", Satisfies: []ItemSatisfaction{{Attribute: "hunger", Immediate: 9}}},
		"ale":    {Name: "ale", Capabilities: []string{"portable"}, Satisfies: []ItemSatisfaction{{Attribute: "thirst", Immediate: 9}}},
		"cloak":  {Name: "cloak", Capabilities: []string{CapabilityWarms}, WearMinutes: 100},
		"vest":   {Name: "vest", WearMinutes: 100},
		"nail":   {Name: "nail"},
	}
	lewis := travelMan(w, "lewis", "Lewis Walker")
	RegisterTravel(w)
	now := time.Now().UTC()
	time.Sleep(time.Date(now.Year(), now.Month(), now.Day()+1, 13, 0, 0, 0, time.UTC).Sub(now))
	w.LoadedAt = time.Now()
	w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "a")}, true)
	tick(t, w)
	leadTo(t, w, "post1", beverlyID)
	w.journeysNow(time.Now()).terms[beverlyID] = JourneyBody{Kinds: []ItemKind{"bread", "cheese", "cloak", "vest"}, MaxCoins: 300, MaxGoods: 40}
	tick(t, w)
	return w, lewis
}

func travelMan(w *World, id ActorID, name string) *Actor {
	a := &Actor{ID: id, DisplayName: name, Kind: KindNPCShared, LLMAgent: VendorAgentName, State: StateIdle, Coins: 60,
		Attributes: map[string][]byte{AttrWorker: nil}, Needs: map[NeedKey]int{},
		Goods: GoodsOf(map[ItemKind]int{"bread": 3, "cheese": 1, "stew": 2, "cloak": 2, "vest": 1, "nail": 50})}
	w.Actors[id] = a
	w.outdoorActors[id] = struct{}{}
	return a
}

func offered(w *World, a *Actor) string {
	a.ThoughtOfTravel = time.Now()
	var out []string
	for _, o := range w.publishedActorSnapshot(a, time.Now(), nil, nil).Travel {
		out = append(out, fmt.Sprint(o.Village, " ", o.MaxNights))
	}
	return strings.Join(out, ", ")
}

func choose(w *World, id ActorID, nights int) (TravelChosen, error) {
	w.Actors[id].ThoughtOfTravel = time.Now()
	res, err := ChooseTravel(id, "Beverly", nights, "", false, time.Now().UTC()).Fn(w)
	out, _ := res.(TravelChosen)
	return out, err
}

// arrives puts him at the sign, as the end of the walk that he is on.
func arrives(w *World, a *Actor) {
	walk := a.MoveIntent
	a.MoveIntent = nil
	a.Pos = w.VillageObjects[*walk.Destination.ObjectID].Pos.Tile()
	a.Pos.X--
	w.emit(&ActorArrived{ActorID: a.ID, FinalPosition: a.Pos, DestObjectID: *walk.Destination.ObjectID, MovementAttemptID: walk.AttemptID, At: time.Now()})
}

func TestWhoCanChooseAJourney(t *testing.T) {
	atWork := func(w *World, a *Actor, tags ...string) {
		bnPlace(w, "shop", "The Shop", 3)
		w.VillageObjects["shop"].Tags = append([]string{TagBusiness}, tags...)
		a.WorkStructureID = "shop"
		delete(a.Attributes, AttrWorker)
	}
	for name, c := range map[string]struct {
		change func(w *World, a *Actor)
		want   string
	}{
		"a hand with no work today":  {func(*World, *Actor) {}, "Beverly 3"},
		"no road sign (W22)":         {func(w *World, _ *Actor) { w.VillageObjects["post1"].LeadsTo = nil }, ""},
		"none may be away":           {func(w *World, _ *Actor) { w.Settings.TravelMaxAway = 0 }, ""},
		"nobody goes by himself":     {func(w *World, _ *Actor) { w.Settings.TravelEveryDays = 0 }, ""},
		"coins for two nights":       {func(_ *World, a *Actor) { a.Coins = 44 }, "Beverly 2"},
		"he has to look for work":    {func(_ *World, a *Actor) { a.Coins = 24 }, ""},
		"a player":                   {func(_ *World, a *Actor) { a.Kind = KindPC }, ""},
		"a guest of another village": {func(_ *World, a *Actor) { a.Guest = &GuestMark{VillageID: beverlyID, VillageName: "Beverly"} }, ""},
		"an invented traveler":       {func(_ *World, a *Actor) { a.VisitorState = &VisitorState{} }, ""},
		"the constable":              {func(_ *World, a *Actor) { a.Attributes[AttrConstable] = nil }, ""},
		"the smith":                  {func(w *World, a *Actor) { atWork(w, a, "smithy"); a.Coins = 20 }, "Beverly 1"},
		"the smith has no coins":     {func(w *World, a *Actor) { atWork(w, a, "smithy"); a.Coins = 14 }, ""},
		"the innkeeper":              {func(w *World, a *Actor) { atWork(w, a, "lodging") }, ""},
		"the tavernkeeper":           {func(w *World, a *Actor) { atWork(w, a, VisitorTagTavern) }, ""},
		"the storekeeper":            {func(w *World, a *Actor) { atWork(w, a, TagDistributor) }, ""},
		"a farmer":                   {func(w *World, a *Actor) { atWork(w, a, TagWholesaler) }, ""},
		"a farmer, and another works there": {func(w *World, a *Actor) {
			atWork(w, a, TagWholesaler)
			travelMan(w, "moses", "Moses James").WorkStructureID = "shop"
		}, "Beverly 3"},
		"hungry":                   {func(_ *World, a *Actor) { a.Needs["hunger"] = 24 }, ""},
		"asleep":                   {func(_ *World, a *Actor) { a.State = StateSleeping }, ""},
		"he turned back today":     {func(w *World, a *Actor) { a.TurnedBackOn = w.villageDate(time.Now()) }, ""},
		"he turned back yesterday": {func(w *World, a *Actor) { a.TurnedBackOn = w.villageDate(time.Now().Add(-24 * time.Hour)) }, "Beverly 3"},
		"home again since six days": {func(_ *World, a *Actor) {
			a.Visits = []VillageVisit{{Trip: "t", VillageID: beverlyID, Ended: time.Now().Add(-6 * 24 * time.Hour)}}
		}, ""},
		"home again since nearly a week": {func(_ *World, a *Actor) {
			a.Visits = []VillageVisit{{Trip: "t", VillageID: beverlyID, Ended: time.Now().Add(time.Second - travelRest)}}
		}, ""},
		"home again since a week": {func(_ *World, a *Actor) {
			a.Visits = []VillageVisit{{Trip: "t", VillageID: beverlyID, Ended: time.Now().Add(-travelRest)}}
		}, "Beverly 3"},
		"another is away": {func(w *World, _ *Actor) {
			anne := travelMan(w, "anne", "Anne Walker")
			if _, err := SendAway("anne", 0, nil, time.Now()).Fn(w); err != nil || !anne.isAway(AwayTraveling) {
				panic(err)
			}
		}, ""},
		"another is away and two may be": {func(w *World, _ *Actor) {
			w.Settings.TravelMaxAway = 2
			travelMan(w, "anne", "Anne Walker")
			SendAway("anne", 0, nil, time.Now()).Fn(w)
		}, "Beverly 3"},
		"a player is away": {func(w *World, _ *Actor) {
			anne := travelMan(w, "wendy", "Wendy")
			anne.Kind = KindPC
			delete(w.Actors, "wendy")
			anne.Away, w.AwayActors["wendy"] = &AwayRecord{Status: AwayTraveling}, anne
		}, "Beverly 3"},
		"the sign says impassable": {func(w *World, _ *Actor) {
			w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly"}}
		}, ""},
		"no road yet": {func(w *World, _ *Actor) {
			w.KnownVillages = map[string]KnownVillage{beverlyID: {Name: "Beverly", NoRoad: true}}
		}, ""},
		"he believes that it is impassable": {func(_ *World, a *Actor) { a.RoadNews = map[string]RoadNews{beverlyID: {AsOf: time.Now()}} }, ""},
		"he believes that it is open":       {func(_ *World, a *Actor) { a.RoadNews = map[string]RoadNews{beverlyID: {Open: true, AsOf: time.Now()}} }, "Beverly 3"},
		"it has just closed, and he does not know": {func(w *World, _ *Actor) {
			w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, "")}, true)
		}, "Beverly 3"},
		"Beverly has not said what a guest may bring (W12)": {func(w *World, _ *Actor) { delete(w.journeys.terms, beverlyID) }, ""},
		"Beverly takes few coins":                           {func(w *World, _ *Actor) { w.journeys.terms[beverlyID] = JourneyBody{MaxCoins: 30} }, "Beverly 2"},
		"an open order": {func(w *World, a *Actor) {
			w.Orders = map[OrderID]*Order{1: {ID: 1, State: OrderStateReady, BuyerID: a.ID}}
		}, ""},
		"a promised job": {func(w *World, a *Actor) {
			w.LaborLedger = map[LaborID]*LaborOffer{1: {ID: 1, State: LaborStateBooked, WorkerID: a.ID}}
		}, ""},
		"somebody works for him": {func(w *World, a *Actor) {
			w.LaborLedger = map[LaborID]*LaborOffer{1: {ID: 1, State: LaborStateWorking, EmployerID: a.ID}}
		}, ""},
		"a court case": {func(w *World, a *Actor) {
			w.CourtCases = map[CourtCaseID]*CourtCase{"c": {ID: "c", Status: CourtCaseStatusPending, FiledByID: a.ID}}
		}, ""},
		"before dawn":           {func(*World, *Actor) { time.Sleep(17 * time.Hour) }, ""},
		"at dawn":               {func(*World, *Actor) { time.Sleep(18 * time.Hour) }, "Beverly 3"},
		"two hours before dusk": {func(*World, *Actor) { time.Sleep(4 * time.Hour) }, ""},
		"a little before that":  {func(*World, *Actor) { time.Sleep(4*time.Hour - time.Minute) }, "Beverly 3"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w, lewis := travelVillage(t)
				if name != "a hand with no work today" && offered(w, lewis) != "Beverly 3" {
					t.Fatalf("before the change he can go to %q", offered(w, lewis))
				}
				c.change(w, lewis)
				if got := offered(w, lewis); got != c.want {
					t.Errorf("he can go to %q, want %q", got, c.want)
				}
				// The command says the same as the offer.
				if _, err := choose(w, "lewis", 1); (err == nil) != (c.want != "") {
					t.Errorf("offered %q, and the command says %v", c.want, err)
				}
			})
		})
	}
}

// On about one day in so many, each with a day of his own, and the same for the whole day.
func TestTheDaysOnWhichHeThinksOfAJourney(t *testing.T) {
	w := &World{Settings: WorldSettings{Location: time.UTC, TravelEveryDays: 14}}
	const people, days = 40, 700
	total, together := 0, 0
	for p := range people {
		a, n := &Actor{ID: ActorID(fmt.Sprintf("019da6a7-%04d", p))}, 0
		for d := range days {
			morning := time.Date(2026, 1, 1+d, 0, 0, 0, 0, time.UTC)
			if w.thinksOfTravel(a, morning) {
				n++
				if d > 0 && w.thinksOfTravel(a, morning.Add(-time.Hour)) {
					together++
				}
			}
			if w.thinksOfTravel(a, morning) != w.thinksOfTravel(a, morning.Add(24*time.Hour-time.Second)) {
				t.Fatal("the day changes in the middle of the day")
			}
		}
		if n < 25 || n > 80 {
			t.Errorf("person %d thinks of it on %d of %d days", p, n, days)
		}
		total += n
	}
	if each := float64(people*days) / float64(total); each < 13 || each > 15 {
		t.Errorf("once in %.1f days", each)
	}
	if share := float64(together) / float64(total); share < 0.03 || share > 0.12 {
		t.Errorf("%.2f of the days follow on another one", share) // by chance 1 in 14
	}
}

func TestWhatHeTakes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, lewis := travelVillage(t)
		for nights, want := range map[int]string{
			1: "25 coins, [{cloak 1} {vest 1} {cheese 1} {bread 1}]",
			2: "40 coins, [{cloak 1} {vest 1} {cheese 1} {bread 3}]",
			3: "55 coins, [{cloak 1} {vest 1} {cheese 1} {bread 3}]",
		} {
			if got := fmt.Sprintf("%d coins, %v", travelPurse(lewis, nights), travelPack(w, lewis, nights)); got != want {
				t.Errorf("%d nights: %s, want %s", nights, got, want)
			}
		}
		lewis.Coins = 18
		if got := travelPurse(lewis, 1); got != 18 {
			t.Errorf("of 18 coins he takes %d", got)
		}
	})
}

func TestTheWayToTheSign(t *testing.T) {
	shuts := func(w *World) { w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", false, "")}, true) }
	atSign := func(a *Actor, w *World) { a.Pos = w.VillageObjects["post1"].Pos.Tile(); a.Pos.X-- }
	goes := func(t *testing.T, w *World, a *Actor, nights int) {
		t.Helper()
		got, err := choose(w, a.ID, nights)
		if err != nil || got.AtSign || a.MoveIntent == nil || w.travelPlan(a) == nil {
			t.Fatalf("%+v, %v, plan %+v", got, err, a.TravelPlan)
		}
	}
	for name, c := range map[string]struct {
		run  func(t *testing.T, w *World, a *Actor)
		told string // the end of the notice, or "" for none
		away bool
		// again: he can choose once more on this day.
		again bool
	}{
		"W1 he chooses and goes": {away: true, run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 2)
			if offered(w, a) != "" {
				t.Error("he can choose again on the way")
			}
			wait(t, w, time.Minute)
			if a.Away != nil {
				t.Error("the journey began before the sign")
			}
			arrives(w, a)
			tick(t, w)
		}},
		"W2 he stands at the sign": {away: true, run: func(t *testing.T, w *World, a *Actor) {
			atSign(a, w)
			if got, err := choose(w, a.ID, 1); err != nil || !got.AtSign || a.MoveIntent != nil || a.Away != nil {
				t.Fatalf("%+v, %v", got, err)
			}
			tick(t, w)
		}},
		"W3 the road closes on the way": {told: "the road could not be passed.", run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 1)
			shuts(w)
			tick(t, w)
			arrives(w, a)
			tick(t, w)
		}},
		"W4 the sign is taken away": {again: true, run: func(t *testing.T, w *World, a *Actor) {
			leadTo(t, w, "post2", ipswichID)
			w.VillageObjects["post3"] = &VillageObject{ID: "post3", AssetID: "post", Pos: WorldPos{X: 80 * TileSize}}
			goes(t, w, a, 1)
			awayDo(t, w, DeleteVillageObject("post1"))
			if !slices.ContainsFunc(a.Notices, func(n ChangeNotice) bool { return n.Kind() == NoticeKindSignGone }) {
				t.Error("he is not told that the sign is gone")
			}
			a.MoveIntent = nil // the walk ends, because the place is gone (locomotion)
			tick(t, w)
			awayDo(t, w, SetRoadSign("post3", []string{beverlyID}, false, time.Now()))
		}},
		"W5 he stops": {again: true, run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 1)
			awayDo(t, w, StopMove(a.ID, time.Now()))
			tick(t, w)
		}},
		"W5 he goes somewhere else, and to the sign later": {again: true, run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 1)
			awayDo(t, w, MoveToObject(a.ID, "lamp", time.Now()))
			if w.travelPlan(a) != nil {
				t.Error("he walks somewhere else, and still has the plan")
			}
			tick(t, w)
			awayDo(t, w, MoveToObject(a.ID, "post1", time.Now()))
			arrives(w, a)
			wait(t, w, time.Minute)
		}},
		"W6 he is hired on the way": {told: "somebody here still needs you.", run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 1)
			w.LaborLedger = map[LaborID]*LaborOffer{1: {ID: 1, State: LaborStateBooked, WorkerID: a.ID}}
			arrives(w, a)
			tick(t, w)
		}},
		"he spends his coins on the way": {told: "you have not enough coins left for it.", run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 3)
			a.Coins = 44
			arrives(w, a)
			tick(t, w)
		}},
		"the other one at the farm leaves while he walks": {told: "nobody else is there to do your work here.", run: func(t *testing.T, w *World, a *Actor) {
			bnPlace(w, "farm", "The Farm", 3)
			w.VillageObjects["farm"].Tags = []string{TagWholesaler}
			moses := travelMan(w, "moses", "Moses James")
			a.WorkStructureID, moses.WorkStructureID = "farm", "farm"
			goes(t, w, a, 1)
			w.Settings.TravelMaxAway = 2
			awayDo(t, w, SendAway("moses", 0, nil, time.Now()))
			arrives(w, a)
			tick(t, w)
		}},
		"W7 dusk comes on the way": {told: "it was too late in the day to set out.", run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 1)
			time.Sleep(6 * time.Hour)
			arrives(w, a)
			tick(t, w)
		}},
		"W7 the last minute before dusk": {away: true, run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 1)
			time.Sleep(6*time.Hour - time.Minute)
			arrives(w, a)
			tick(t, w)
		}},
		"W8 two at once": {away: true, run: func(t *testing.T, w *World, a *Actor) {
			anne := travelMan(w, "anne", "Anne Walker")
			goes(t, w, a, 1)
			var why ModelFacingError
			if _, err := choose(w, "anne", 1); !errors.As(err, &why) || !strings.Contains(why.Msg, "others are away already") || offered(w, anne) != "" {
				t.Errorf("the second one: %v", err)
			}
			arrives(w, a)
			tick(t, w)
		}},
		"W9 an operator sends somebody on the way": {told: "the village cannot spare one more.", run: func(t *testing.T, w *World, a *Actor) {
			travelMan(w, "anne", "Anne Walker")
			goes(t, w, a, 1)
			awayDo(t, w, StartJourney("anne", beverlyID, 3, 5, nil, time.Now()))
			arrives(w, a)
			tick(t, w)
		}},
		"W10 the engine restarts on the way": {again: true, run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 1)
			a.TravelPlan = nil // it is in memory only, and the walk goes on
			arrives(w, a)
			tick(t, w)
		}},
		"W12 Beverly says it a little later": {away: true, run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 1)
			terms := w.journeys.terms[beverlyID]
			delete(w.journeys.terms, beverlyID)
			arrives(w, a)
			wait(t, w, 40*time.Second)
			if a.Away != nil || w.travelPlan(a) == nil {
				t.Error("he does not wait")
			}
			w.journeys.terms[beverlyID] = terms
			tick(t, w)
		}},
		"W12 Beverly does not say it": {told: "the road could not be passed.", run: func(t *testing.T, w *World, a *Actor) {
			goes(t, w, a, 1)
			delete(w.journeys.terms, beverlyID)
			arrives(w, a)
			wait(t, w, 2*time.Minute)
			w.journeys.terms[beverlyID] = JourneyBody{MaxCoins: 300, MaxGoods: 40}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w, lewis := travelVillage(t)
				c.run(t, w, lewis)
				if (lewis.Away != nil) != c.away {
					t.Errorf("away: %+v", lewis.Away)
				}
				if c.away && (lewis.Away.Trip.VillageID != beverlyID || lewis.Goods.Count("nail") != 50 || lewis.Away.Coins < 25) {
					t.Errorf("he went with %+v and left %v", lewis.Away, lewis.Goods.Counts())
				}
				if lewis.TravelPlan != nil && c.told != "" {
					t.Errorf("he still means to go: %+v", lewis.TravelPlan)
				}
				told := ""
				if i := slices.IndexFunc(lewis.Notices, func(n ChangeNotice) bool { return n.Kind() == NoticeKindJourneyOff }); i >= 0 {
					told = lewis.Notices[i].Data.Line()
				}
				if (told == "") != (c.told == "") || !strings.HasSuffix(told, c.told) {
					t.Errorf("he is told %q, want %q", told, c.told)
				}
				if c.away {
					return
				}
				// W15: not again on this day after he turned back. That this alone is enough is a row
				// of TestWhoCanChooseAJourney.
				if turned := lewis.TurnedBackOn == w.villageDate(time.Now()); turned != (c.told != "") {
					t.Errorf("he turned back on %q", lewis.TurnedBackOn)
				}
				w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "b")}, true)
				w.LaborLedger = nil
				if got := offered(w, lewis); (got != "") != c.again {
					t.Errorf("he can go to %q on the same day", got)
				}
			})
		})
	}
}

// The thought comes once on such a day, when he has been left alone, and stays for an hour.
func TestTheThoughtOfAJourney(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, lewis := travelVillage(t)
		anne := travelMan(w, "anne", "Anne Walker")
		anne.Coins = 5 // she looks for work
		thoughts := func(a *Actor) (n int) {
			for _, m := range a.Warrants {
				if m.Kind() == WarrantKindTravelThought {
					n++
				}
			}
			return n
		}
		can := func() bool { return len(w.publishedActorSnapshot(lewis, time.Now(), nil, nil).Travel) > 0 }
		if can() || thoughts(lewis) != 0 {
			t.Error("he thinks of it at once")
		}
		lewis.CurrentHuddleID = "talk"
		wait(t, w, 10*time.Minute)
		if can() || thoughts(lewis) != 0 {
			t.Error("he thinks of it in a conversation")
		}
		lewis.CurrentHuddleID = ""
		tick(t, w)
		if !can() || thoughts(lewis) != 1 {
			t.Fatalf("%d thoughts, and he can go: %v", thoughts(lewis), can())
		}
		lewis.Warrants, lewis.WarrantedSince = nil, nil // he has had his turn, and stays
		wait(t, w, travelThoughtLasts-RoadTickInterval)
		if !can() {
			t.Error("the thought does not stay for an hour")
		}
		wait(t, w, 2*time.Hour)
		if can() || thoughts(lewis) != 0 {
			t.Error("he thinks of it a second time on the same day")
		}
		wait(t, w, 18*time.Hour) // ten in the morning
		if thoughts(lewis) != 1 {
			t.Error("not on the next day either")
		}
		if thoughts(anne) != 0 {
			t.Error("somebody who cannot go thinks of it")
		}
	})
}

// What the command says to what a model can get wrong.
func TestChoosingWithTheWrongWords(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, lewis := travelVillage(t)
		lewis.Coins, lewis.ThoughtOfTravel = 31, time.Now()
		for _, c := range []struct {
			village string
			nights  int
			want    string // a part of the error, or "" when he goes
		}{
			{"Ipswich", 1, `leads to "Ipswich". You can go to Beverly.`},
			{"Beverly", 0, "for 1 to 2 nights"},
			{"Beverly", 3, "for 1 to 2 nights"},
			{"the Beverly road", 2, ""},
			{"Beverly", 2, "already on your way to Beverly"},
		} {
			_, err := ChooseTravel("lewis", c.village, c.nights, "", false, time.Now().UTC()).Fn(w)
			if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s for %d nights: %v, want %q", c.village, c.nights, err, c.want)
			}
		}
	})
}
