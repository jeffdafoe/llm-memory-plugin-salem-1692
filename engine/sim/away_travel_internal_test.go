package sim

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// away_travel_internal_test.go — LLM-1542: who may go, what becomes of all that hangs on
// him, and that he comes back as he was. The save is in repo/pg, a whole village without
// its keeper in cmd/engine.

var awayNow = time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)

// awayTown has John, who keeps the Inn and lives there, Hannah, and Wendy, a player who is
// connected. All three stand in the Inn.
func awayTown(t *testing.T) (w *World, john, hannah, wendy *Actor) {
	t.Helper()
	w = NewWorld(Repository{})
	w.Settings = WorldSettings{Location: time.UTC, LodgingCheckOutHour: 11, LodgingDefaultWeeklyRate: 28, DawnTime: "07:00", DuskTime: "19:00"}
	dx, dy := 0, 2
	w.Assets = map[AssetID]*Asset{"house": {ID: "house", Category: "structure", DoorOffsetX: &dx, DoorOffsetY: &dy}}
	w.VillageObjects["inn"] = &VillageObject{ID: "inn", AssetID: "house", Pos: WorldPos{X: 320, Y: 320}, Tags: []string{TagBusiness, "lodging"}, EntryPolicy: EntryPolicyOpen}
	w.Structures["inn"] = &Structure{ID: "inn", DisplayName: "Inn", Rooms: []*Room{
		{ID: 1, StructureID: "inn", Kind: RoomKindCommon, Name: "common"},
		{ID: 2, StructureID: "inn", Kind: RoomKindPrivate, Name: "bedroom_1"},
		{ID: 3, StructureID: "inn", Kind: RoomKindPrivate, Name: "bedroom_2"},
	}}
	for _, kind := range []ItemKind{"flour", "coat", "salt"} {
		w.ItemKinds[kind] = &ItemKindDef{Name: kind, DisplayLabel: string(kind)}
	}
	w.ItemKinds["coat"].WearMinutes = 100
	seen := awayNow
	john = &Actor{ID: "john", DisplayName: "John Ellis", Kind: KindNPCShared, LLMAgent: VendorAgentName, HomeStructureID: "inn", WorkStructureID: "inn",
		State: StateIdle, Coins: 60, Needs: map[NeedKey]int{"hunger": 5}, Goods: GoodsOf(map[ItemKind]int{"flour": 20, "coat": 3, "salt": 4}).WithGarmentWear(map[ItemKind]int{"coat": 40}).WithSpares(map[ItemKind][]int{"coat": {70}}).WithBought(map[ItemKind]Purchase{"flour": {Seller: "Joseph Scott", At: awayNow.Add(-time.Hour)}, "salt": {Seller: "Silas Thorne"}})}
	hannah = &Actor{ID: "hannah", DisplayName: "Hannah Boggs", Kind: KindNPCShared, LLMAgent: VendorAgentName, State: StateIdle, Coins: 50}
	wendy = &Actor{ID: "wendy", DisplayName: "Wendy", Kind: KindPC, LoginUsername: "wendy", LastPCSeenAt: &seen, State: StateIdle, Coins: 30}
	for _, a := range []*Actor{john, hannah, wendy} {
		w.Actors[a.ID] = a
		w.outdoorActors[a.ID] = struct{}{}
		a.Pos = w.VillageObjects["inn"].Pos.Tile()
		setActorInsideStructure(w, a, "inn")
	}
	return w, john, hannah, wendy
}

func awayDo(t *testing.T, w *World, c Command) any {
	t.Helper()
	res, err := c.Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// owned is all that John has: at home, and on the road.
func owned(a *Actor) (coins int, goods map[ItemKind]int) {
	coins, goods = a.Coins, maps.Clone(a.Goods.Counts())
	if a.Away != nil {
		coins += a.Away.Coins
		for _, g := range a.Away.Pack {
			goods[g.Kind] += g.Qty
		}
	}
	return coins, goods
}

func TestAway_GoingAndComingBack(t *testing.T) {
	w, john, hannah, _ := awayTown(t)
	scene := awayDo(t, w, CreateScene("test", NewStructureBound("inn"), awayNow)).(SceneID)
	awayDo(t, w, JoinHuddle("john", "inn", scene, awayNow))
	awayDo(t, w, JoinHuddle("hannah", "inn", scene, awayNow))
	huddle := w.Huddles[john.CurrentHuddleID]
	john.Relationships = map[ActorID]*Relationship{"hannah": {SummaryText: "She pays on time."}}
	john.ProductionActivity = &ProductionActivity{Item: "flour", BatchQty: 5, RemainingSeconds: 900, LastProgressAt: awayNow}
	john.DwellCredits = map[DwellCreditKey]*DwellCredit{{ObjectID: "bench"}: {ObjectID: "bench"}}
	john.MoveIntent = &MoveIntent{AttemptID: 3, Destination: NewStructureEnterDestination("inn")}
	coins, goods := owned(john)
	var seen []string
	w.Subscribe(SubscriberFunc(func(w *World, evt Event) {
		switch e := evt.(type) {
		case *ActorDeparted:
			seen = append(seen, fmt.Sprintf("gone, still to be found: %t", w.Actors[e.ActorID] != nil))
		case *ActorMoveStopped:
			seen = append(seen, "his walk is "+string(e.Reason))
		case *NPCCreated:
			seen = append(seen, fmt.Sprintf("back, to be found: %t", w.Actors[e.ActorID] != nil))
		}
	}))
	same := func(when string) {
		t.Helper()
		c, g := owned(john)
		if c != coins || !maps.Equal(g, goods) {
			t.Errorf("%s: %d coins and %v, want %d and %v", when, c, g, coins, goods)
		}
	}

	awayDo(t, w, SendAway("john", 15, []ActorInventoryRow{{ItemKind: "Flour", Quantity: 5}, {ItemKind: "coat", Quantity: 3}, {ItemKind: "salt", Quantity: 4}}, awayNow))
	same("while he is away")
	if w.Actors["john"] != nil || w.AwayActors["john"] != john || john.Away.Coins != 15 || john.Coins != 45 || john.Goods.Count("flour") != 15 {
		t.Errorf("he took %+v and left %d coins and %v", john.Away, john.Coins, john.Goods.Counts())
	}
	for name, index := range map[string]map[ActorID]struct{}{"outdoors": w.outdoorActors, "in the Inn": w.actorsByStructure["inn"], "in the conversation": w.actorsByHuddle[huddle.ID]} {
		if _, in := index["john"]; in {
			t.Errorf("he is still in the index of those %s", name)
		}
	}
	if _, in := huddle.Members["john"]; in {
		t.Error("he is still in the conversation")
	}
	if john.InsideStructureID != "" || len(john.DwellCredits) != 0 {
		t.Errorf("away and in %q, with %d dwell credits", john.InsideStructureID, len(john.DwellCredits))
	}

	res := awayDo(t, w, BringBack("john", awayNow.Add(50*time.Hour))).(AwayPerson)
	same("back home")
	if w.Actors["john"] != john || len(w.AwayActors) != 0 || john.Away != nil || john.Coins != coins || res.Coins != 15 {
		t.Errorf("after his return: %+v", john.Away)
	}
	if john.Goods.Row("flour").Bought.Seller != "Joseph Scott" || !john.Goods.Row("flour").Bought.At.Equal(awayNow.Add(-time.Hour)) || john.Goods.Row("salt").Bought.Seller != "Silas Thorne" {
		t.Errorf("who he bought of: %+v", john.Goods.Rows())
	}
	// Three coats: a new one, one worn to 70 and the one he wore, at 40.
	if worn := slices.Sorted(slices.Values(john.Goods.Row("coat").Spares)); !slices.Equal(worn, []int{40, 70}) || john.Goods.Row("coat").GarmentLeft != 0 {
		t.Errorf("his coats came home with wear %v and %v", worn, john.Goods.Row("coat"))
	}
	if john.Needs["hunger"] != 5 || john.Relationships["hannah"] == nil || john.HomeStructureID != "inn" {
		t.Errorf("needs %v, relationships %v, home %q", john.Needs, john.Relationships, john.HomeStructureID)
	}
	if p := john.ProductionActivity; p == nil || p.RemainingSeconds != 900 || !p.LastProgressAt.IsZero() {
		t.Errorf("his batch: %+v, want it as he left it, with its clock not started", p)
	}
	if want := []string{"his walk is " + string(MoveStoppedCancelled), "gone, still to be found: true", "back, to be found: true"}; !slices.Equal(seen, want) {
		t.Errorf("the client was told %q, want %q", seen, want)
	}
	_ = hannah
}

// TestAway_WhatKeepsHim: each thing that needs him here keeps him, says so, and lets him go
// when it is over. Nothing has changed after a refusal.
func TestAway_WhatKeepsHim(t *testing.T) {
	later := awayNow.Add(time.Hour)
	order := func(o Order) func(*World, *Actor) {
		return func(w *World, _ *Actor) { o.ID, o.State = 7, OrderStateReady; w.Orders[7] = &o }
	}
	noOrder := func(w *World, _ *Actor) { w.Orders[7].State = OrderStateDelivered }
	job := func(o LaborOffer) func(*World, *Actor) {
		return func(w *World, _ *Actor) { o.ID = 8; w.LaborLedger[8] = &o }
	}
	noJob := func(w *World, _ *Actor) { delete(w.LaborLedger, 8) }
	for name, c := range map[string]struct {
		set, clear func(*World, *Actor)
		want       string
	}{
		"he sells an order":          {order(Order{SellerID: "john", BuyerID: "hannah", Item: "flour"}), noOrder, "order 7"},
		"he waits for an order":      {order(Order{SellerID: "hannah", BuyerID: "john", Item: "flour"}), noOrder, "order 7"},
		"an order is bought for him": {order(Order{SellerID: "hannah", BuyerID: "wendy", ConsumerIDs: []ActorID{"john"}, Item: "flour"}), noOrder, "order 7"},
		"he has a booking":           {job(LaborOffer{WorkerID: "john", EmployerID: "hannah", State: LaborStateBooked}), noJob, "job 8"},
		"he is on the way to a job":  {job(LaborOffer{WorkerID: "john", EmployerID: "hannah", State: LaborStateEnRoute}), noJob, "job 8"},
		"he has a hired hand":        {job(LaborOffer{WorkerID: "hannah", EmployerID: "john", State: LaborStateWorking}), noJob, "job 8"},
		"he owes wages": {func(w *World, _ *Actor) {
			w.WageDebts = map[LaborID]*WageDebt{9: {LaborID: 9, EmployerID: "john", WorkerID: "hannah", Coins: 3}}
		}, func(w *World, _ *Actor) { w.WageDebts = nil }, "job 9"},
		"he is owed wages": {func(w *World, _ *Actor) {
			w.WageDebts = map[LaborID]*WageDebt{9: {LaborID: 9, EmployerID: "hannah", WorkerID: "john", Coins: 3}}
		}, func(w *World, _ *Actor) { w.WageDebts = nil }, "job 9"},
		"his case is pending": {func(w *World, _ *Actor) {
			w.CourtCases["c"] = &CourtCase{ID: "c", Status: CourtCaseStatusPending, Parties: []CourtParty{{ActorID: "john"}}}
		}, func(w *World, _ *Actor) { w.CourtCases["c"].Status = CourtCaseStatusRuled }, "court case"},
		"he is sent for": {func(w *World, _ *Actor) {
			w.SummonErrands = map[ErrandID]*summonErrand{1: {ID: 1, SummonerID: "hannah", TargetID: "john"}}
		}, func(w *World, _ *Actor) { w.SummonErrands = nil }, "sent for"},
		"the court has called him": {func(w *World, _ *Actor) {
			w.courtCall = &courtCall{CalledAt: awayNow, At: "inn", SitsAt: later, Until: later.Add(time.Hour), Summoned: map[ActorID]struct{}{"john": {}}, Seen: map[ActorID]*courtCalled{}}
		}, func(w *World, _ *Actor) { w.courtCall = nil }, "court calls"},
		"he is expected": {func(_ *World, a *Actor) { a.PendingSummon = &PendingSummon{} }, func(_ *World, a *Actor) { a.PendingSummon = nil }, "meeting place"},
		"he sleeps":      {func(_ *World, a *Actor) { a.State, a.SleepingUntil = StateSleeping, &later }, func(w *World, a *Actor) { wakeNPC(w, a, awayNow) }, "asleep"},
		"he is on a round": {func(w *World, _ *Actor) {
			w.ActiveRoutes = map[ActorID]*NPCRoute{"john": {Phase: RoutePhaseActive}}
		}, func(w *World, _ *Actor) { w.ActiveRoutes = nil }, "round"},
		"he is at something": {func(_ *World, a *Actor) { a.SourceActivity = &SourceActivity{Until: later} }, func(_ *World, a *Actor) { a.SourceActivity = nil }, "middle of something"},
	} {
		t.Run(name, func(t *testing.T) {
			w, john, _, _ := awayTown(t)
			c.set(w, john)
			_, err := SendAway("john", 10, nil, awayNow).Fn(w)
			var kept ErrCannotGo
			if !errors.As(err, &kept) || !strings.Contains(kept.Reason, c.want) || kept.Name != "John Ellis" {
				t.Fatalf("got %v, want a refusal that names %q", err, c.want)
			}
			if w.Actors["john"] != john || john.Coins != 60 || john.InsideStructureID != "inn" || len(w.AwayActors) != 0 {
				t.Error("the refusal has changed him")
			}
			c.clear(w, john)
			if _, err := SendAway("john", 10, nil, awayNow).Fn(w); err != nil {
				t.Errorf("it is over, and still: %v", err)
			}
		})
	}
}

// TestAway_WhatDoesNotKeepHim: a keeper has lodgers all the time, and works all the time.
func TestAway_WhatDoesNotKeepHim(t *testing.T) {
	w, john, _, _ := awayTown(t)
	until := awayNow.Add(20 * time.Hour)
	awayDo(t, w, AssignBedroomForLodger("inn", "wendy", 1, until))
	awayDo(t, w, AssignBedroomForLodger("inn", "john", 2, until)) // and he rents one himself
	john.ProductionActivity = &ProductionActivity{Item: "flour", BatchQty: 5, RemainingSeconds: 900}
	john.State, john.BreakUntil = StateResting, &until
	w.ActiveRoutes = map[ActorID]*NPCRoute{"john": {Phase: RoutePhaseBeat}} // a constable owes a round all day
	awayDo(t, w, SendAway("john", 0, nil, awayNow))
	if w.ActiveRoutes["john"] != nil || john.BreakUntil != nil || john.State != StateIdle {
		t.Errorf("away with route %v, break until %v, %s", w.ActiveRoutes["john"], john.BreakUntil, john.State)
	}
}

func TestAway_WhoCannotBeSent(t *testing.T) {
	w, _, _, _ := awayTown(t)
	w.Actors["cow"] = &Actor{ID: "cow", DisplayName: "Cow", Kind: KindDecorative}
	w.Actors["peddler"] = &Actor{ID: "peddler", DisplayName: "Silas", Kind: KindNPCShared, VisitorState: &VisitorState{}}
	w.Actors[MagistrateActorID] = &Actor{ID: MagistrateActorID, DisplayName: "The Magistrate", Kind: KindNPCShared}
	for id, want := range map[ActorID]error{"wendy": ErrNotAVillager, "cow": ErrNotAVillager, "peddler": ErrNotAVillager, MagistrateActorID: ErrNotAVillager, "nobody": ErrActorNotFound} {
		if _, err := SendAway(id, 0, nil, awayNow).Fn(w); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", id, err, want)
		}
	}
	for name, c := range map[string]struct {
		coins int
		goods []ActorInventoryRow
		want  error
	}{
		"too many coins":    {61, nil, ErrHoldingsUnderflow},
		"coins below zero":  {-1, nil, ErrHoldingsUnderflow},
		"too much flour":    {0, []ActorInventoryRow{{"flour", 21}}, ErrHoldingsUnderflow},
		"no flour":          {0, []ActorInventoryRow{{"flour", 0}}, ErrInvalidInventory},
		"flour below zero":  {0, []ActorInventoryRow{{"flour", -2}}, ErrInvalidInventory},
		"flour twice":       {0, []ActorInventoryRow{{"flour", 1}, {"Flour", 1}}, ErrInvalidInventory},
		"unknown good":      {0, []ActorInventoryRow{{"moon", 1}}, ErrUnknownItemKind},
		"one good, one bad": {5, []ActorInventoryRow{{"flour", 1}, {"moon", 1}}, ErrUnknownItemKind},
	} {
		if _, err := SendAway("john", c.coins, c.goods, awayNow).Fn(w); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if john := w.Actors["john"]; john == nil || john.Coins != 60 || john.Goods.Count("flour") != 20 {
		t.Errorf("a refusal has changed him: %+v", john)
	}
}

// TestAway_TwoCommandsForOnePerson: the second one finds nobody to move, and moves nothing.
func TestAway_TwoCommandsForOnePerson(t *testing.T) {
	w, john, _, _ := awayTown(t)
	if _, err := BringBack("john", awayNow).Fn(w); !errors.Is(err, ErrNotAway) {
		t.Errorf("brought back while he is here: %v", err)
	}
	awayDo(t, w, SendAway("john", 15, nil, awayNow))
	var kept ErrCannotGo
	if _, err := SendAway("john", 15, nil, awayNow).Fn(w); !errors.As(err, &kept) || john.Away.Coins != 15 || john.Coins != 45 {
		t.Errorf("sent twice: %v, purse %d, home %d", err, john.Away.Coins, john.Coins)
	}
	awayDo(t, w, BringBack("john", awayNow))
	if _, err := BringBack("john", awayNow).Fn(w); !errors.Is(err, ErrNotAway) || john.Coins != 60 {
		t.Errorf("brought back twice: %v, %d coins", err, john.Coins)
	}
	// A player has a way of her own, and what is more than the columns hold is not taken in.
	for name, c := range map[string]struct {
		a    *Actor
		want error
	}{
		"a player":       {&Actor{Kind: KindPC, Coins: 1, Away: &AwayRecord{Status: AwayTraveling, Coins: 2}}, ErrNotAVillager},
		"too many coins": {&Actor{Kind: KindNPCShared, Coins: 1 << 30, Away: &AwayRecord{Status: AwayTraveling, Coins: 1 << 30}}, ErrHoldingsOverflow},
		"too many goods": {&Actor{Kind: KindNPCShared, Goods: GoodsOf(map[ItemKind]int{"flour": 32760}), Away: &AwayRecord{Status: AwayTraveling, Pack: []AwayGoods{{Kind: "flour", Qty: 8}}}}, ErrHoldingsOverflow},
	} {
		c.a.ID = "x"
		w.AwayActors["x"] = c.a
		was := CloneActor(c.a)
		if _, err := BringBack("x", awayNow).Fn(w); !errors.Is(err, c.want) || w.Actors["x"] != nil || w.AwayActors["x"] != c.a || c.a.Coins != was.Coins || !maps.Equal(c.a.Goods.Counts(), was.Goods.Counts()) || !reflect.DeepEqual(c.a.Away, was.Away) {
			t.Errorf("%s: %v, and he has %+v", name, err, c.a)
		}
		delete(w.AwayActors, "x")
	}
	// A guest who has gone home has another village to come from.
	w.AwayActors["guest"] = &Actor{ID: "guest", Away: &AwayRecord{Status: AwayLeft}}
	if _, err := BringBack("guest", awayNow).Fn(w); !errors.Is(err, ErrNotAway) {
		t.Errorf("a guest who left was brought back: %v", err)
	}
}

// TestAway_TheTurnInFlightEndsWithoutEffect: the model answers for a man who has left. Its
// answer is dropped while he is away, and also when he is back before it comes.
func TestAway_TheTurnInFlightEndsWithoutEffect(t *testing.T) {
	w, john, _, _ := awayTown(t)
	w.eventSeq = 1
	tick := func(when string) {
		t.Helper()
		ran := false
		tool := Command{Fn: func(*World) (any, error) { ran = true; return nil, nil }}
		if _, err := RunTickToolCommand("john", "attempt-1", 1, tool).Fn(w); err == nil || ran {
			t.Errorf("%s: his tool call ran (%v)", when, err)
		}
		res, err := CompleteReactorTick("john", "attempt-1", TickResult{}, awayNow).Fn(w)
		if done, ok := res.(CompleteReactorTickResult); err == nil && (!ok || !done.Stale) {
			t.Errorf("%s: his turn was completed: %+v", when, res)
		}
	}
	john.TickInFlight, john.TickAttemptID = true, "attempt-1"
	since := awayNow
	john.WarrantedSince, john.WarrantDueAt = &since, &since
	awayDo(t, w, SendAway("john", 0, nil, awayNow))
	tick("away")
	if john.WarrantedSince != nil || john.TickInFlight {
		t.Error("he is away and has a turn to take")
	}
	awayDo(t, w, BringBack("john", awayNow))
	tick("back")
	// He is home and thinks about a new turn. The old answer does not touch it.
	john.TickInFlight, john.TickAttemptID = true, "attempt-2"
	tick("back and thinking")
	if !john.TickInFlight || john.TickAttemptID != "attempt-2" {
		t.Errorf("the old answer ended his new turn: %t %q", john.TickInFlight, john.TickAttemptID)
	}
	ran := false
	if _, err := RunTickToolCommand("john", "attempt-2", 1, Command{Fn: func(*World) (any, error) { ran = true; return nil, nil }}).Fn(w); err != nil || !ran {
		t.Errorf("his new turn cannot act: %v", err)
	}
}

// TestAway_ADealThatWasOnTheTable: an offer that nobody had taken is not a reason to stay.
// Nobody can take it while he is away, and no coin moves.
func TestAway_ADealThatWasOnTheTable(t *testing.T) {
	for _, job := range []LaborID{3, 4} { // he offers to work, and he offers work
		for _, away := range []bool{false, true} {
			t.Run(fmt.Sprintf("job offer %d, away=%t", job, away), func(t *testing.T) { dealOnTheTable(t, job, away) })
		}
	}
}

func dealOnTheTable(t *testing.T, job LaborID, away bool) {
	w, john, hannah, _ := awayTown(t)
	scene := awayDo(t, w, CreateScene("test", NewStructureBound("inn"), awayNow)).(SceneID)
	awayDo(t, w, JoinHuddle("john", "inn", scene, awayNow))
	awayDo(t, w, JoinHuddle("hannah", "inn", scene, awayNow))
	h := john.CurrentHuddleID
	entry := func(id LedgerID, buyer, seller ActorID) {
		w.PayLedger[id] = &PayLedgerEntry{ID: id, BuyerID: buyer, SellerID: seller, ItemKind: "flour", Qty: 1, Amount: 4, State: PayLedgerStatePending,
			HuddleID: h, SceneID: scene, CreatedAt: awayNow, ExpiresAt: awayNow.Add(3 * time.Minute)}
	}
	hannah.Goods.Set("flour", 5)
	entry(1, "john", "hannah")
	entry(2, "hannah", "john")
	worker, employer := ActorID("john"), ActorID("hannah")
	if job == 4 {
		worker, employer = employer, worker
	}
	offer := &LaborOffer{ID: job, WorkerID: worker, EmployerID: employer, InitiatedBy: "john", Reward: 4, DurationMin: 60, State: LaborStatePending,
		HuddleID: h, SceneID: scene, CreatedAt: awayNow, ExpiresAt: awayNow.Add(3 * time.Minute)}
	w.LaborLedger[job] = offer
	if away {
		awayDo(t, w, SendAway("john", 15, nil, awayNow))
	}
	at := awayNow.Add(time.Minute)
	_, _ = AcceptPay("hannah", 1, at).Fn(w)
	_, _ = AcceptPay("john", 2, at).Fn(w)
	_, _ = AcceptWork("hannah", job, at).Fn(w)
	if !away { // or the offers of this test were no good, and it shows nothing
		if len(w.Orders) != 2 || offer.State != LaborStateWorking {
			t.Errorf("with John here: orders %+v, job %s: the offers cannot be taken", w.Orders, offer.State)
		}
		return
	}
	if offer.State == LaborStateWorking || offer.State == LaborStateEnRoute || offer.State == LaborStateBooked {
		t.Errorf("a job was agreed with a man who is away: %s", offer.State)
	}
	awayDo(t, w, EvaluatePayLedgerSweep(awayNow.Add(4*time.Minute)))
	awayDo(t, w, EvaluateLaborLedgerSweep(awayNow.Add(4*time.Minute)))
	for id, e := range w.PayLedger {
		if e.State == PayLedgerStatePending || e.State == PayLedgerStateAccepted {
			t.Errorf("offer %d is %s after its time", id, e.State)
		}
	}
	if offer.State != LaborStateExpired && offer.State != LaborStateFailedUnavailable {
		t.Errorf("the job offer is %s after its time", offer.State)
	}
	if john.Coins != 45 || hannah.Coins != 50 || hannah.Goods.Count("flour") != 5 || john.Goods.Count("flour") != 20 {
		t.Errorf("John %d coins %v, Hannah %d coins %v: something was traded", john.Coins, john.Goods.Counts(), hannah.Coins, hannah.Goods.Counts())
	}
	if len(w.Orders) != 0 {
		t.Errorf("an order was made with a man who is away: %+v", w.Orders)
	}
}

// TestAway_HisBusiness: a walk-in business locks while its keeper is away, and nobody is
// there to buy of at a stall, which has no lock.
func TestAway_HisBusiness(t *testing.T) {
	w, _, _, _ := awayTown(t)
	inn := w.VillageObjects["inn"]
	open := func() bool { return effectiveEntryPolicy(w, "inn", inn, awayNow) == EntryPolicyOpen }
	if !open() {
		t.Fatal("the Inn is shut with John in it")
	}
	awayDo(t, w, SendAway("john", 0, nil, awayNow))
	if open() {
		t.Error("the Inn is open with John away")
	}
	inn.Tags = append(inn.Tags, TagMarketStall)
	if businessLocked(w, "inn", inn) || keeperPresentAt(w, "inn") {
		t.Error("a stall: it has no lock, and nobody may be there to sell")
	}
	inn.Tags = inn.Tags[:len(inn.Tags)-1]
	john := w.AwayActors["john"]
	awayDo(t, w, BringBack("john", awayNow))
	john.Pos = inn.Pos.Tile()
	setActorInsideStructure(w, john, "inn")
	if !open() {
		t.Error("John is back in the Inn, and it is shut")
	}
}

// TestAway_ThePlayerWhoLodgesThere keeps the room without paying while the keeper is away,
// and pays again when he is back. Without a keeper of any kind it ends, as before.
func TestAway_ThePlayerWhoLodgesThere(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(*testing.T, *World)
		coins int
		kept  bool
	}{
		{"keeper at home", func(*testing.T, *World) {}, 26, true},
		{"keeper away", func(t *testing.T, w *World) { awayDo(t, w, SendAway("john", 0, nil, awayNow)) }, 30, true},
		{"keeper back", func(t *testing.T, w *World) {
			awayDo(t, w, SendAway("john", 0, nil, awayNow))
			awayDo(t, w, BringBack("john", awayNow))
		}, 26, true},
		{"no keeper at all", func(_ *testing.T, w *World) { delete(w.Actors, "john") }, 30, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, john, _, wendy := awayTown(t)
			ends := awayNow.Add(3 * time.Hour) // in the last hours, when the night is renewed
			awayDo(t, w, AssignBedroomForLodger("inn", "wendy", 1, ends))
			c.setup(t, w)
			awayDo(t, w, RebookLodgersDue(awayNow))
			awayDo(t, w, ExpireRoomAccess(ends.Add(time.Minute)))
			grant := wendy.RoomAccess[RoomAccessKey{RoomID: 2, Source: AccessSourceLedger}]
			if wendy.Coins != c.coins || grant.Active != c.kept {
				t.Errorf("she has %d coins and the room %t, want %d and %t", wendy.Coins, grant.Active, c.coins, c.kept)
			}
			if john.Coins != 60+30-c.coins {
				t.Errorf("the keeper has %d coins, want what she paid: %d", john.Coins, 60+30-c.coins)
			}
		})
	}
}

// TestAway_SentFor: the villager who sends for him hears that he is away, not that there is
// no such man.
func TestAway_SentFor(t *testing.T) {
	w, _, _, _ := awayTown(t)
	awayDo(t, w, SendAway("john", 0, nil, awayNow))
	_, err := DispatchSummon("hannah", "John Ellis", "", "", awayNow).Fn(w)
	if err == nil || !strings.Contains(err.Error(), "John Ellis is away from the village") {
		t.Errorf("got %v", err)
	}
}

// TestAway_ComesInOnTheRoad: he stands on the road at the edge of the map, outdoors.
func TestAway_ComesInOnTheRoad(t *testing.T) {
	w, john, _, _ := awayTown(t)
	w.Terrain = &Terrain{Area: StartArea(), Data: make([]byte, StartMapW*StartMapH)}
	for i := range w.Terrain.Data {
		w.Terrain.Data[i] = TerrainLightGrass
	}
	for x := range StartMapW { // a road from the west edge to the east one
		w.Terrain.Data[StartArea().Index(StartMapX+x, -76)] = TerrainDirt
	}
	awayDo(t, w, SendAway("john", 0, nil, awayNow))
	awayDo(t, w, BringBack("john", awayNow))
	if john.Pos.Y != -76 || (john.Pos.X >= StartMapX+VisitorEdgeScanMaxDepth && john.Pos.X < StartMapX+StartMapW-VisitorEdgeScanMaxDepth) || john.InsideStructureID != "" {
		t.Errorf("he stands at %v in %q, want him on the road at the edge", john.Pos, john.InsideStructureID)
	}
	if _, out := w.outdoorActors["john"]; !out {
		t.Error("he is outdoors and not in the index of those who are")
	}
}

// TestAway_TheSnapshotNamesHim: neither among those who are here nor forgotten, and with the
// room that he still holds.
func TestAway_TheSnapshotNamesHim(t *testing.T) {
	w, _, _, _ := awayTown(t)
	awayDo(t, w, AssignBedroomForLodger("inn", "john", 2, awayNow.Add(20*time.Hour)))
	awayDo(t, w, SendAway("john", 15, nil, awayNow))
	w.republish()
	snap := w.Published()
	if snap.Actors["john"] != nil || len(snap.Away) != 1 {
		t.Fatalf("the snapshot has him %+v and away %+v", snap.Actors["john"], snap.Away)
	}
	if p := snap.Away[0]; p.ID != "john" || !p.Since.Equal(awayNow) || p.Status != AwayTraveling || p.WorkStructureID != "inn" || len(p.RoomAccess) != 1 {
		t.Errorf("away: %+v", p)
	}
}
