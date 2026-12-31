package sim_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// order_ready_test.go — LLM-1362. The finished mark and its deadline, and the errand
// that carries word of a finished order.

const (
	ezekiel   = sim.ActorID("ezekiel")
	elizabeth = sim.ActorID("elizabeth")
	zechariah = sim.ActorID("zechariah")
	smithy    = sim.StructureID("smithy")
	farm      = sim.StructureID("farm")
	alehouse  = sim.StructureID("tavern")
)

// Order 18215 as it was lived, in UTC: paid at 13:09, made by 15:51, lapsed at 06:09
// the next morning. The smithy is open 7 AM to 4 PM village time.
var (
	paidAt     = time.Date(2026, 12, 13, 13, 9, 0, 0, time.UTC)
	madeAt     = time.Date(2026, 12, 13, 15, 51, 0, 0, time.UTC)
	lapsedAt   = time.Date(2026, 12, 14, 6, 9, 0, 0, time.UTC)
	nextClose  = time.Date(2026, 12, 14, 21, 0, 0, 0, time.UTC) // 4 PM on the 14th
	villageLoc = mustLocation("America/New_York")
)

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// orderReadyWorld is the smithy with Ezekiel in it, Elizabeth at her farm, the Tavern
// and the messenger. Ezekiel holds shovels of them.
func orderReadyWorld(t *testing.T, shovels int, orders ...*sim.Order) (*sim.World, func()) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"shovel": {Name: "shovel", DisplayLabel: "Shovel", DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels", Category: sim.ItemCategoryMaterial},
	})
	handles.Recipes.Seed(map[sim.ItemKind]*sim.ItemRecipe{
		"shovel": {OutputItem: "shovel", OutputQty: 1, RateQty: 1, RatePerHours: 4},
	})
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{"house": {ID: "house", Category: "structure"}})
	objects := map[sim.VillageObjectID]*sim.VillageObject{}
	structures := map[sim.StructureID]*sim.Structure{}
	for id, at := range map[sim.StructureID]struct {
		pos  sim.WorldPos
		name string
	}{
		smithy:   {sim.WorldPos{X: 320, Y: 320}, "Blacksmith"},
		farm:     {sim.WorldPos{X: 960, Y: 320}, "Ellis Farm"},
		alehouse: {sim.WorldPos{X: 320, Y: 960}, "Tavern"},
	} {
		objects[sim.VillageObjectID(id)] = &sim.VillageObject{ID: sim.VillageObjectID(id), AssetID: "house", Pos: at.pos, DisplayName: at.name}
		structures[id] = &sim.Structure{ID: id, DisplayName: at.name}
	}
	handles.VillageObjects.Seed(objects)
	handles.Structures.Seed(structures)
	opens, closes := 420, 960
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		ezekiel: {
			ID: ezekiel, DisplayName: "Ezekiel Crane", Kind: sim.KindNPCShared, LLMAgent: "va", State: sim.StateIdle,
			WorkStructureID: smithy, InsideStructureID: smithy, Pos: objects["smithy"].Pos.Tile(),
			ScheduleStartMin: &opens, ScheduleEndMin: &closes,
			Coins: 9, Goods: sim.GoodsOf(map[sim.ItemKind]int{"shovel": shovels}),
			RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "shovel", Source: sim.RestockSourceProduce, Max: 3}}},
		},
		elizabeth: {
			ID: elizabeth, DisplayName: "Elizabeth Ellis", Kind: sim.KindNPCShared, LLMAgent: "va", State: sim.StateIdle,
			WorkStructureID: farm, InsideStructureID: farm, Pos: objects["farm"].Pos.Tile(), Coins: 20,
		},
		zechariah: {
			ID: zechariah, DisplayName: "Zechariah Fox", Kind: sim.KindDecorative, State: sim.StateIdle,
			Pos: sim.WorldPos{X: 640, Y: 640}.Tile(), Attributes: map[string][]byte{sim.AttrMessenger: {}},
		},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	w.Settings.Location = villageLoc
	for _, o := range orders {
		w.Orders[o.ID] = o
	}
	sim.RegisterSummonSubscriber(w)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	return w, func() { cancel(); <-done }
}

// elizabethsOrder is Elizabeth's prepaid order for qty shovels, as minted at paidAt.
func elizabethsOrder(id sim.OrderID, qty int) *sim.Order {
	return &sim.Order{
		ID: id, LedgerID: sim.LedgerID(id), State: sim.OrderStateReady, BuyerID: elizabeth, SellerID: ezekiel,
		Item: "shovel", Qty: qty, Amount: 9 * qty, ConsumerIDs: []sim.ActorID{elizabeth},
		CreatedAt: paidAt, ReadyBy: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), ExpiresAt: lapsedAt,
	}
}

// sweepOrders runs one order sweep at a moment.
func sweepOrders(t *testing.T, w *sim.World, at time.Time) {
	t.Helper()
	if _, err := w.Send(sim.EvaluateOrderSweep(at)); err != nil {
		t.Fatalf("EvaluateOrderSweep: %v", err)
	}
}

// --- finished, and until when -------------------------------------------------

// The live case. The batch lands, and from that moment the order is finished and
// keeps until the smithy closes the next day. It does not lapse that night.
func TestOrderFinished_BatchLandsAndTheOrderOutlivesTheNight(t *testing.T) {
	w, stop := orderReadyWorld(t, 0, elizabethsOrder(18215, 1))
	defer stop()
	mustSend(t, w, func(world *sim.World) {
		world.Actors[ezekiel].ProductionActivity = &sim.ProductionActivity{
			Item: "shovel", BatchQty: 1, RemainingSeconds: 60, LastProgressAt: madeAt.Add(-time.Minute),
		}
	})
	if _, err := w.Send(sim.ApplyProduceTick(madeAt)); err != nil {
		t.Fatalf("ApplyProduceTick: %v", err)
	}
	o := readOrders(t, w)[18215]
	if o.GoodsReadyAt == nil || !o.GoodsReadyAt.Equal(madeAt) {
		t.Fatalf("GoodsReadyAt = %v, want %v", o.GoodsReadyAt, madeAt)
	}
	if !o.ExpiresAt.Equal(nextClose) {
		t.Errorf("ExpiresAt = %v, want the smithy's close the next day, %v", o.ExpiresAt, nextClose)
	}
	if got := sim.OrderExpiryKnownToBuyer(&o, madeAt); !got.Equal(lapsedAt) {
		t.Errorf("the deadline she may be shown = %v, want the one she agreed, %v", got, lapsedAt)
	}
	if got := sim.OrderExpiryKnownToBuyer(&o, lapsedAt); !got.IsZero() {
		t.Errorf("the deadline she may be shown once hers has passed = %v, want none", got)
	}
	if o.WordGivenAt != nil {
		t.Errorf("WordGivenAt = %v: the buyer knows nothing when the batch lands", o.WordGivenAt)
	}
	sweepOrders(t, w, lapsedAt.Add(time.Minute))
	if o := readOrders(t, w)[18215]; o.State != sim.OrderStateReady {
		t.Fatalf("state after the night = %s, want ready", o.State)
	}
	// Still not collected at closing time: it lapses as before, and a full prepay
	// comes back.
	sweepOrders(t, w, nextClose)
	if o := readOrders(t, w)[18215]; o.State != sim.OrderStateExpired {
		t.Errorf("state at closing time = %s, want expired", o.State)
	}
	if got := readHoldings(t, w, elizabeth).Coins; got != 29 {
		t.Errorf("Elizabeth has %d coins, want 29 (her 9 back)", got)
	}
}

// An order that is not made lapses when it always did.
func TestOrderFinished_UnmadeOrderKeepsItsDeadline(t *testing.T) {
	w, stop := orderReadyWorld(t, 1, elizabethsOrder(1, 2)) // one of two made
	defer stop()
	sweepOrders(t, w, madeAt)
	if o := readOrders(t, w)[1]; o.GoodsReadyAt != nil || !o.ExpiresAt.Equal(lapsedAt) {
		t.Fatalf("order = %+v, want it unfinished with its own deadline", o)
	}
	sweepOrders(t, w, lapsedAt)
	if o := readOrders(t, w)[1]; o.State != sim.OrderStateExpired {
		t.Errorf("state = %s, want expired", o.State)
	}
}

func TestFinishedOrderDeadline(t *testing.T) {
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, 12, day, hour, minute, 0, 0, villageLoc)
	}
	num := func(n int) *int { return &n }
	for _, tc := range []struct {
		name       string
		start, end *int
		now, want  time.Time
	}{
		{"finished in the working day: the next day's close", num(420), num(960), at(13, 10, 51), at(14, 16, 0)},
		{"finished before he opens: that day's close", num(420), num(960), at(14, 6, 30), at(14, 16, 0)},
		{"finished as he opens: that day's close", num(420), num(960), at(14, 7, 0), at(14, 16, 0)},
		{"finished after close: the next day's", num(420), num(960), at(14, 17, 0), at(15, 16, 0)},
		{"a night shift closes the day after it opens", num(900), num(180), at(14, 12, 0), at(15, 3, 0)},
		{"a night shift, finished after midnight", num(900), num(180), at(15, 1, 0), at(16, 3, 0)},
		{"open until midnight", num(420), num(1440), at(13, 10, 0), at(15, 0, 0)},
		{"no hours of his own: dawn to dusk", nil, nil, at(13, 10, 0), at(14, 19, 0)},
		{"empty hours: a plain day", num(420), num(420), at(13, 10, 0), at(14, 10, 0)},
		{"across the clock change, by the clock on the wall", num(420), num(960),
			time.Date(2026, 10, 31, 10, 0, 0, 0, villageLoc), time.Date(2026, 11, 1, 16, 0, 0, 0, villageLoc)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &sim.World{}
			w.Settings.Location, w.Settings.DawnTime, w.Settings.DuskTime = villageLoc, "07:00", "19:00"
			got := sim.FinishedOrderDeadline(w, &sim.Actor{ScheduleStartMin: tc.start, ScheduleEndMin: tc.end}, tc.now)
			if !got.Equal(tc.want) {
				t.Errorf("deadline = %v, want %v", got.In(villageLoc), tc.want)
			}
		})
	}
}

// Who the stock goes to: the older order first, and what is set by stays set by.
func TestMarkFinishedOrders_DealsOutTheStock(t *testing.T) {
	finished := func(t *testing.T, w *sim.World) map[sim.OrderID]bool {
		out := map[sim.OrderID]bool{}
		for id, o := range readOrders(t, w) {
			out[id] = o.GoodsReadyAt != nil
		}
		return out
	}
	stock := func(t *testing.T, w *sim.World, n int, at time.Time) {
		mustSend(t, w, func(world *sim.World) { world.Actors[ezekiel].Goods.Set("shovel", n) })
		sweepOrders(t, w, at)
	}
	w, stop := orderReadyWorld(t, 0, elizabethsOrder(1, 2), elizabethsOrder(2, 1), elizabethsOrder(3, 1))
	defer stop()

	stock(t, w, 1, madeAt)
	if got := finished(t, w); got[1] || got[2] || got[3] {
		t.Fatalf("with 1 shovel: %v, want none: it is the first of the older order's two", got)
	}
	stock(t, w, 3, madeAt.Add(time.Hour))
	if got := finished(t, w); !got[1] || !got[2] || got[3] {
		t.Fatalf("with 3 shovels: %v, want orders 1 and 2", got)
	}
	first := readOrders(t, w)[1]
	sweepOrders(t, w, madeAt.Add(2*time.Hour))
	if again := readOrders(t, w)[1]; !again.GoodsReadyAt.Equal(*first.GoodsReadyAt) || !again.ExpiresAt.Equal(first.ExpiresAt) {
		t.Errorf("a second sweep moved the mark or the deadline: %+v then %+v", first, again)
	}
	// He uses two up. Order 1 keeps none of its two; order 2 keeps its one.
	stock(t, w, 1, madeAt.Add(3*time.Hour))
	if got := finished(t, w); got[1] || !got[2] || got[3] {
		t.Fatalf("after using two: %v, want only order 2", got)
	}
	// He makes them again the next day: finished again, with a new day to collect.
	stock(t, w, 3, madeAt.Add(14*time.Hour))
	if o := readOrders(t, w)[1]; o.GoodsReadyAt == nil || !o.GoodsReadyAt.After(*first.GoodsReadyAt) {
		t.Errorf("order 1 made again = %+v, want a new mark", o)
	}
}

// Goods set by for one buyer are not handed to another whose order is not made.
func TestDeliverOrder_LeavesSetByGoodsAlone(t *testing.T) {
	jamesOrder := elizabethsOrder(2, 1)
	jamesOrder.BuyerID, jamesOrder.ConsumerIDs = "james", []sim.ActorID{"james"}
	w, stop := orderReadyWorld(t, 1, elizabethsOrder(1, 1), jamesOrder)
	defer stop()
	sweepOrders(t, w, madeAt) // order 1 takes the only shovel
	mustSend(t, w, func(world *sim.World) {
		world.Actors["james"] = &sim.Actor{ID: "james", DisplayName: "Moses James", Kind: sim.KindNPCShared, CurrentHuddleID: "h"}
		world.Actors[ezekiel].CurrentHuddleID = "h"
		world.Huddles["h"] = &sim.Huddle{ID: "h", StartedAt: madeAt, Members: map[sim.ActorID]struct{}{"james": {}, ezekiel: {}}}
	})
	_, err := w.Send(sim.DeliverOrder(ezekiel, 2, madeAt))
	if err == nil || !strings.Contains(err.Error(), "set by") {
		t.Fatalf("DeliverOrder = %v, want a refusal: the shovel is set by for order 1", err)
	}
	if got := readHoldings(t, w, ezekiel).inv["shovel"]; got != 1 {
		t.Errorf("Ezekiel holds %d shovels, want 1", got)
	}
}

// The marks are a minute old at most, and a handover does not go by a stale one: two
// orders are finished, he uses a shovel up, and the last one is the older order's.
func TestDeliverOrder_StaleMarkDoesNotTakeTheLastShovel(t *testing.T) {
	jamesOrder := elizabethsOrder(2, 1)
	jamesOrder.BuyerID, jamesOrder.ConsumerIDs = "james", []sim.ActorID{"james"}
	w, stop := orderReadyWorld(t, 2, elizabethsOrder(1, 1), jamesOrder)
	defer stop()
	sweepOrders(t, w, madeAt)
	mustSend(t, w, func(world *sim.World) {
		world.Actors["james"] = &sim.Actor{ID: "james", DisplayName: "Moses James", Kind: sim.KindNPCShared, CurrentHuddleID: "h"}
		world.Actors[ezekiel].CurrentHuddleID = "h"
		world.Actors[ezekiel].Goods.Set("shovel", 1)
		world.Huddles["h"] = &sim.Huddle{ID: "h", StartedAt: madeAt, Members: map[sim.ActorID]struct{}{"james": {}, ezekiel: {}}}
	})
	if _, err := w.Send(sim.DeliverOrder(ezekiel, 2, madeAt)); err == nil || !strings.Contains(err.Error(), "set by") {
		t.Fatalf("DeliverOrder = %v, want a refusal", err)
	}
	if o := readOrders(t, w)[1]; o.GoodsReadyAt == nil {
		t.Errorf("the older order lost its shovel: %+v", o)
	}
}

// Two deposits, two shovels made, one used up since. When both orders run out, the one
// shovel keeps one deposit: the order whose goods are there is the buyer's fault, the
// other is the seller's, and that deposit goes back.
func TestOneShovelKeepsOneDeposit(t *testing.T) {
	first, second := elizabethsOrder(1, 1), elizabethsOrder(2, 1)
	first.Deposit, second.Deposit = 4, 3
	w, stop := orderReadyWorld(t, 2, first, second)
	defer stop()
	sweepOrders(t, w, madeAt)
	mustSend(t, w, func(world *sim.World) { world.Actors[ezekiel].Goods.Set("shovel", 1) })
	sweepOrders(t, w, nextClose)
	for id, o := range readOrders(t, w) {
		if o.State != sim.OrderStateExpired {
			t.Errorf("order %d is %s, want expired", id, o.State)
		}
	}
	if her, his := readHoldings(t, w, elizabeth).Coins, readHoldings(t, w, ezekiel); her != 23 || his.Coins != 6 || his.inv["shovel"] != 1 {
		t.Errorf("Elizabeth has %d coins, Ezekiel %d and %d shovels; want 23, 6 and 1", her, his.Coins, his.inv["shovel"])
	}
}

// Goods that arrive after the deadline do not bring the order back: it lapses at the
// next sweep, and a kept deposit stays kept.
func TestOrderFinished_TooLateIsTooLate(t *testing.T) {
	late := elizabethsOrder(1, 1)
	late.Deposit = 4
	w, stop := orderReadyWorld(t, 1, late)
	defer stop()
	sweepOrders(t, w, lapsedAt)
	if o := readOrders(t, w)[1]; o.State != sim.OrderStateExpired || o.GoodsReadyAt != nil {
		t.Errorf("order = %+v, want it lapsed", o)
	}
	if got := readHoldings(t, w, elizabeth).Coins; got != 20 {
		t.Errorf("Elizabeth has %d coins, want 20: the deposit is forfeit, as before", got)
	}
}

// She had word, he used the shovel up, and she came for it. Until she stands in the
// shop her line goes by the word. Then it is taken back, so nothing sends her again,
// and when he has made another he can send word again.
func TestWordIsTakenBackWhenSheFindsNoGoods(t *testing.T) {
	w, stop := wordWorld(t)
	defer stop()
	mustSend(t, w, func(world *sim.World) {
		world.Orders[1].WordGivenAt = &madeAt
		world.Actors[ezekiel].Goods.Set("shovel", 0)
	})
	sweepOrders(t, w, madeAt.Add(time.Hour))
	if o := readOrders(t, w)[1]; o.GoodsReadyAt != nil || o.WordGivenAt == nil {
		t.Fatalf("order = %+v, want it unfinished and the word standing", o)
	}
	mustSend(t, w, func(world *sim.World) { world.Actors[elizabeth].InsideStructureID = smithy })
	sweepOrders(t, w, madeAt.Add(2*time.Hour))
	if o := readOrders(t, w)[1]; o.WordGivenAt != nil {
		t.Fatalf("order = %+v, want the word taken back", o)
	} else if got := sim.OrderExpiryKnownToBuyer(&o, madeAt.Add(2*time.Hour)); !got.Equal(nextClose) {
		t.Errorf("the deadline she may be shown = %v, want the one she was told, %v", got, nextClose)
	}
	mustSend(t, w, func(world *sim.World) {
		world.Actors[elizabeth].InsideStructureID = farm
		world.Actors[ezekiel].Goods.Set("shovel", 1)
	})
	if _, err := w.Send(sim.SendOrderMessenger(ezekiel, 1, "", madeAt.Add(5*time.Hour))); err != nil {
		t.Errorf("SendOrderMessenger for the new shovel: %v", err)
	}
}

// --- sending word ---------------------------------------------------------------

// wordWorld is the smithy with one finished order, made at madeAt, with 5 of its 9
// coins still due: the messenger brings word of it.
func wordWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	o := elizabethsOrder(1, 1)
	o.Deposit = 4
	return finishedWorld(t, o)
}

// goodsWorld is the same with the order paid in full: the messenger carries it.
func goodsWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	return finishedWorld(t, elizabethsOrder(1, 1))
}

func finishedWorld(t *testing.T, o *sim.Order) (*sim.World, func()) {
	t.Helper()
	w, stop := orderReadyWorld(t, 1, o)
	sweepOrders(t, w, madeAt)
	return w, stop
}

// sendMessenger sends the messenger for order 1 and returns the errand.
func sendMessenger(t *testing.T, w *sim.World) sim.ErrandID {
	t.Helper()
	if _, err := w.Send(sim.SendOrderMessenger(ezekiel, 1, "Tell her the shovel is done.", madeAt)); err != nil {
		t.Fatalf("SendOrderMessenger: %v", err)
	}
	ids := errandStates(t, w)
	if len(ids) != 1 {
		t.Fatalf("errands = %v, want one", ids)
	}
	for id := range ids {
		return id
	}
	return 0
}

func errandStates(t *testing.T, w *sim.World) map[sim.ErrandID]string {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { return sim.ErrandStates(world), nil }})
	if err != nil {
		t.Fatal(err)
	}
	return res.(map[sim.ErrandID]string)
}

func wantErrandState(t *testing.T, w *sim.World, id sim.ErrandID, want string) {
	t.Helper()
	if got := errandStates(t, w)[id]; got != want {
		t.Fatalf("errand state = %q, want %q", got, want)
	}
}

// putMessengerAt stands him where his walk ends, then lands the walk: these tests
// drive the errand, not the locomotion.
func putMessengerAt(t *testing.T, w *sim.World, id sim.ErrandID, place sim.StructureID) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		m := world.Actors[zechariah]
		m.Pos = world.VillageObjects[sim.VillageObjectID(place)].Pos.Tile()
		m.MoveIntent = nil
	})
	arriveLeg(t, w, id, zechariah)
}

// toBuyer takes the errand to the beat beside the buyer's farm.
func toBuyer(t *testing.T, w *sim.World, id sim.ErrandID) {
	t.Helper()
	wantErrandState(t, w, id, "messenger_to_shop")
	putMessengerAt(t, w, id, smithy)
	runCommission(t, w, id)
	wantErrandState(t, w, id, "messenger_to_target")
	putMessengerAt(t, w, id, farm)
}

// notices returns the lines in an actor's inbox.
func notices(t *testing.T, w *sim.World, id sim.ActorID) []string {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		var out []string
		for _, n := range world.Actors[id].Notices {
			out = append(out, n.Data.(interface{ Line() string }).Line())
		}
		return out, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return res.([]string)
}

func lastOutcome(t *testing.T, w *sim.World) sim.FinishedSummonErrand {
	t.Helper()
	res, err := w.Send(sim.SummonErrandsReport())
	if err != nil {
		t.Fatal(err)
	}
	recent := res.(sim.SummonErrandsReportResult).Recent
	if len(recent) == 0 {
		t.Fatal("no finished errand")
	}
	return recent[len(recent)-1]
}

// The whole way: he is sent, comes to the smithy, walks to the farm and gives word.
// The maker never leaves his shop, the goods never leave his pack, and the buyer
// learns of it only at the end.
func TestSendOrderMessenger_WordReachesTheBuyer(t *testing.T) {
	w, stop := wordWorld(t)
	defer stop()
	var said []string
	mustSend(t, w, func(world *sim.World) {
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if s, ok := evt.(*sim.Spoke); ok {
				said = append(said, string(s.SpeakerID)+": "+s.Text)
			}
		}))
	})
	id := sendMessenger(t, w)
	if o := readOrders(t, w)[1]; !o.ErrandOut || o.WordGivenAt != nil {
		t.Errorf("order while he is out = %+v", o)
	}
	toBuyer(t, w, id)
	if o := readOrders(t, w)[1]; o.WordGivenAt != nil {
		t.Error("word given before he spoke to her")
	}
	runDeliver(t, w, id)

	o := readOrders(t, w)[1]
	if o.WordGivenAt == nil || o.ErrandOut || o.State != sim.OrderStateReady {
		t.Errorf("order after the word = %+v", o)
	}
	if got := lastOutcome(t, w); got.Outcome != "word_given" || got.OrderID != 1 {
		t.Errorf("outcome = %+v, want word_given for order 1", got)
	}
	want := []string{"Zechariah Fox brought you word from Ezekiel Crane: the shovel you ordered is made, and waits for you at the Blacksmith. You have 5 coins still to pay when you collect."}
	if got := notices(t, w, elizabeth); len(got) != 1 || got[0] != want[0] {
		t.Errorf("her notices = %q, want %q", got, want)
	}
	if h := readHoldings(t, w, ezekiel); h.inv["shovel"] != 1 || h.Coins != 9 {
		t.Errorf("Ezekiel holds %d shovels and %d coins, want 1 and 9", h.inv["shovel"], h.Coins)
	}
	mustSend(t, w, func(world *sim.World) {
		if got := world.Actors[ezekiel]; got.InsideStructureID != smithy || got.MoveIntent != nil {
			t.Errorf("Ezekiel left his shop: %+v", got)
		}
		if world.Actors[elizabeth].PendingSummon != nil {
			t.Error("word of an order must not summon her")
		}
		wantSaid := []string{
			"ezekiel: Tell her the shovel is done.",
			"zechariah: At once.",
			"zechariah: Elizabeth Ellis, word from Ezekiel Crane: the shovel you ordered is made, and waits for you at the Blacksmith. There are 5 coins still to pay.",
		}
		if strings.Join(said, "\n") != strings.Join(wantSaid, "\n") {
			t.Errorf("said:\n%s\nwant:\n%s", strings.Join(said, "\n"), strings.Join(wantSaid, "\n"))
		}
	})
	// Once is enough.
	if _, err := w.Send(sim.SendOrderMessenger(ezekiel, 1, "", madeAt)); err == nil || !strings.Contains(err.Error(), "already had word") {
		t.Errorf("second send = %v, want a refusal", err)
	}
}

// Every way to come back with nothing done, with word or with the goods. Nothing moves in any of them: the goods
// are his, the order is open, she has no word, and he hears why.
func TestSendOrderMessenger_ComesBackWithoutGivingWord(t *testing.T) {
	asleep := func(world *sim.World) {
		until := madeAt.AddDate(10, 0, 0)
		world.Actors[elizabeth].SleepingUntil = &until
	}
	for _, tc := range []struct {
		name   string
		change func(*sim.World)
		why    sim.OrderErrandFailure
		line   string
	}{
		{"asleep", asleep, sim.OrderErrandAsleep, "Elizabeth Ellis was asleep"},
		{"at court", func(world *sim.World) { sim.OpenCourtAtForTest(world, farm) }, sim.OrderErrandAtCourt, "before the court"},
		{"gone from the village", func(world *sim.World) { delete(world.Actors, elizabeth) }, sim.OrderErrandNotFound, "without finding"},
		{"a player who is not in the game", func(world *sim.World) { world.Actors[elizabeth].Kind = sim.KindPC }, sim.OrderErrandNotFound, "without finding"},
		{"the goods are gone", func(world *sim.World) { world.Actors[ezekiel].Goods.Set("shovel", 0) }, sim.OrderErrandGoodsGone, "with nothing done for Elizabeth Ellis. You no longer hold the shovel you had set by for them."},
	} {
		for kind, world := range map[string]func(*testing.T) (*sim.World, func()){"word": wordWorld, "goods": goodsWorld} {
			t.Run(tc.name+", "+kind, func(t *testing.T) {
				w, stop := world(t)
				defer stop()
				id := sendMessenger(t, w)
				toBuyer(t, w, id)
				mustSend(t, w, tc.change)
				runDeliver(t, w, id)
				wantErrandState(t, w, id, "messenger_to_summoner")
				if o := readOrders(t, w)[1]; o.ErrandFailed != "" || !o.ErrandOut {
					t.Errorf("he is not back yet, but the order = %+v", o)
				}
				putMessengerAt(t, w, id, smithy)
				o, held := readOrders(t, w)[1], tc.why
				if held == sim.OrderErrandGoodsGone {
					held = "" // no waiting: he can send as soon as he has made more
				}
				if o.State != sim.OrderStateReady || o.WordGivenAt != nil || o.ErrandOut || o.ErrandFailed != held {
					t.Errorf("order = %+v, want it open, untold and failed %q", o, tc.why)
				}
				if h := readHoldings(t, w, ezekiel); h.Coins != 9 || (h.inv["shovel"] != 1 && tc.why != sim.OrderErrandGoodsGone) {
					t.Errorf("Ezekiel holds %d shovels and %d coins, want 1 and 9", h.inv["shovel"], h.Coins)
				}
				if got := notices(t, w, ezekiel); len(got) != 1 || !strings.Contains(got[0], tc.line) {
					t.Errorf("his notice = %q, want %q in it", got, tc.line)
				}
				if tc.why != sim.OrderErrandNotFound {
					if got := notices(t, w, elizabeth); len(got) != 0 {
						t.Errorf("she got %q", got)
					}
				}
				if len(errandStates(t, w)) != 0 {
					t.Error("the errand is still in flight")
				}
			})
		}
	}
}

// She moved on while he walked: he goes after her, twice at most.
func TestSendOrderMessenger_FollowsABuyerWhoMovedOn(t *testing.T) {
	goTo := func(place sim.StructureID) func(*sim.World) {
		return func(world *sim.World) {
			a := world.Actors[elizabeth]
			a.InsideStructureID, a.Pos = place, world.VillageObjects[sim.VillageObjectID(place)].Pos.Tile()
		}
	}
	t.Run("he finds her at the Tavern", func(t *testing.T) {
		w, stop := wordWorld(t)
		defer stop()
		id := sendMessenger(t, w)
		toBuyer(t, w, id)
		mustSend(t, w, goTo(alehouse))
		runDeliver(t, w, id)
		wantErrandState(t, w, id, "messenger_to_target")
		putMessengerAt(t, w, id, alehouse)
		runDeliver(t, w, id)
		if o := readOrders(t, w)[1]; o.WordGivenAt == nil {
			t.Errorf("order = %+v, want word given at the Tavern", o)
		}
	})
	t.Run("he gives up after two", func(t *testing.T) {
		w, stop := wordWorld(t)
		defer stop()
		id := sendMessenger(t, w)
		toBuyer(t, w, id)
		for _, step := range []struct{ she, he sim.StructureID }{{alehouse, alehouse}, {farm, farm}, {alehouse, farm}} {
			mustSend(t, w, goTo(step.she))
			runDeliver(t, w, id)
			if step.he != step.she {
				break
			}
			wantErrandState(t, w, id, "messenger_to_target")
			putMessengerAt(t, w, id, step.he)
		}
		wantErrandState(t, w, id, "messenger_to_summoner")
	})
}

// What ends the errand before he sets out, or in the middle of it.
func TestSendOrderMessenger_EndsEarly(t *testing.T) {
	t.Run("the maker is not in his shop", func(t *testing.T) {
		w, stop := wordWorld(t)
		defer stop()
		id := sendMessenger(t, w)
		mustSend(t, w, func(world *sim.World) { world.Actors[ezekiel].InsideStructureID = "" })
		putMessengerAt(t, w, id, smithy)
		runCommission(t, w, id)
		if got := lastOutcome(t, w).Outcome; got != "sender_away" {
			t.Errorf("outcome = %q, want sender_away", got)
		}
		// Not a failure that holds the next offer back.
		if o := readOrders(t, w)[1]; o.ErrandOut || o.ErrandFailed != "" {
			t.Errorf("order = %+v, want it free to send again", o)
		}
	})
	t.Run("he handed it over himself meanwhile", func(t *testing.T) {
		w, stop := wordWorld(t)
		defer stop()
		id := sendMessenger(t, w)
		toBuyer(t, w, id)
		mustSend(t, w, func(world *sim.World) { world.Orders[1].State = sim.OrderStateDelivered })
		runDeliver(t, w, id)
		if got := lastOutcome(t, w).Outcome; got != "order_closed" {
			t.Errorf("outcome = %q, want order_closed", got)
		}
		if got := notices(t, w, elizabeth); len(got) != 0 {
			t.Errorf("she got %q for an order she has", got)
		}
	})
	t.Run("the time limit", func(t *testing.T) {
		w, stop := wordWorld(t)
		defer stop()
		id := sendMessenger(t, w)
		toBuyer(t, w, id)
		mustSend(t, w, func(world *sim.World) { sim.ExpireErrandForTest(world, id) })
		if o := readOrders(t, w)[1]; o.ErrandOut || o.ErrandFailed != sim.OrderErrandLost || o.WordGivenAt != nil {
			t.Errorf("order = %+v, want it untold and failed as lost", o)
		}
		if got := notices(t, w, ezekiel); len(got) != 1 || !strings.Contains(got[0], "never got as far as") {
			t.Errorf("his notice = %q", got)
		}
	})
}

// His lamps take him in the moment between his coming and his words, at the shop or at
// the farm: nothing is said, and the order stays untold.
func TestSendOrderMessenger_CalledAwayBeforeHeSpeaks(t *testing.T) {
	lamps := func(world *sim.World) { world.ActiveRoutes = map[sim.ActorID]*sim.NPCRoute{zechariah: {}} }
	for _, at := range []sim.StructureID{smithy, farm} {
		w, stop := wordWorld(t)
		id := sendMessenger(t, w)
		if at == smithy {
			putMessengerAt(t, w, id, smithy)
			mustSend(t, w, lamps)
			runCommission(t, w, id)
		} else {
			toBuyer(t, w, id)
			mustSend(t, w, lamps)
			runDeliver(t, w, id)
		}
		if o := readOrders(t, w)[1]; o.WordGivenAt != nil || o.ErrandOut || o.ErrandFailed != sim.OrderErrandLost {
			t.Errorf("called away at %s: order = %+v, want it untold and the errand lost", at, o)
		}
		stop()
	}
}

// The deadline passes while he is out: the order waits for the errand, then lapses.
func TestSendOrderMessenger_OrderDoesNotLapseUnderTheMessenger(t *testing.T) {
	w, stop := wordWorld(t)
	defer stop()
	id := sendMessenger(t, w)
	toBuyer(t, w, id)
	sweepOrders(t, w, nextClose.Add(time.Minute))
	if o := readOrders(t, w)[1]; o.State != sim.OrderStateReady {
		t.Fatalf("state = %s while the messenger is out, want ready", o.State)
	}
	runDeliver(t, w, id)
	sweepOrders(t, w, nextClose.Add(2*time.Minute))
	if o := readOrders(t, w)[1]; o.State != sim.OrderStateExpired {
		t.Errorf("state = %s after the errand, want expired", o.State)
	}
}

// One messenger, one errand at a time.
func TestSendOrderMessenger_Refusals(t *testing.T) {
	second := func(world *sim.World) {
		world.Orders[2] = elizabethsOrder(2, 1)
		world.Actors[ezekiel].Goods.Set("shovel", 2)
	}
	for _, tc := range []struct {
		name   string
		change func(*sim.World)
		order  sim.OrderID
		want   string
	}{
		{"no such order", func(*sim.World) {}, 9, "not an open order of yours"},
		{"another maker's", func(world *sim.World) { world.Orders[1].SellerID = "other" }, 1, "not an open order of yours"},
		{"closed", func(world *sim.World) { world.Orders[1].State = sim.OrderStateExpired }, 1, "not an open order of yours"},
		{"he used the shovel since the last sweep", func(world *sim.World) { world.Actors[ezekiel].Goods.Set("shovel", 0) }, 1, "not finished yet"},
		{"past its deadline, not swept yet", func(world *sim.World) { world.Orders[1].ExpiresAt = madeAt }, 1, "run out of time"},
		{"an errand failed half an hour ago", func(world *sim.World) {
			world.Orders[1].ErrandFailed, world.Orders[1].ErrandFailedAt = sim.OrderErrandAsleep, madeAt.Add(-30*time.Minute)
		}, 1, "Wait a while"},
		{"he is away from his shop", func(world *sim.World) { world.Actors[ezekiel].InsideStructureID = alehouse }, 1, "comes to your shop"},
		{"she is in the shop", func(world *sim.World) { world.Actors[elizabeth].InsideStructureID = smithy }, 1, "here with you"},
		{"the messenger is at his lamps", func(world *sim.World) { world.ActiveRoutes = map[sim.ActorID]*sim.NPCRoute{zechariah: {}} }, 1, "no messenger free"},
		{"the messenger is out", func(world *sim.World) {
			second(world)
			if _, err := sim.SendOrderMessenger(ezekiel, 1, "", madeAt).Fn(world); err != nil {
				t.Error(err)
			}
		}, 2, "already sent the messenger"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := wordWorld(t)
			defer stop()
			mustSend(t, w, tc.change)
			_, err := w.Send(sim.SendOrderMessenger(ezekiel, tc.order, "", madeAt))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("SendOrderMessenger = %v, want %q", err, tc.want)
			}
		})
	}
}

// Two makers want him: the first call gets him, the second is refused, and a summons
// finds him busy too.
func TestSendOrderMessenger_TakesTheMessenger(t *testing.T) {
	w, stop := wordWorld(t)
	defer stop()
	mustSend(t, w, func(world *sim.World) {
		o := elizabethsOrder(2, 1)
		o.SellerID, o.GoodsReadyAt = "joseph", &madeAt
		world.Orders[2] = o
		world.Actors["joseph"] = &sim.Actor{ID: "joseph", DisplayName: "Joseph Scott", Kind: sim.KindNPCShared, WorkStructureID: alehouse, InsideStructureID: alehouse, Goods: sim.GoodsOf(map[sim.ItemKind]int{"shovel": 1})}
	})
	if got := w.Published().OrderMessenger; got != "Zechariah Fox" {
		t.Errorf("free messenger in the snapshot = %q, want Zechariah Fox", got)
	}
	sendMessenger(t, w)
	if got := w.Published().OrderMessenger; got != "" {
		t.Errorf("free messenger while he is out = %q, want none", got)
	}
	if _, err := w.Send(sim.SendOrderMessenger("joseph", 2, "", madeAt)); err == nil || !strings.Contains(err.Error(), "no messenger free") {
		t.Errorf("second maker = %v, want a refusal", err)
	}
}

// --- the messenger carries the goods ------------------------------------------

// A paid order: he takes the shovel to her. It is in Ezekiel's pack until the moment it
// is in hers, no coin moves, the order is closed, and both read that the deal is done.
func TestMessengerHandsOverAPaidOrder(t *testing.T) {
	w, stop := goodsWorld(t)
	defer stop()
	var said []string
	var delivered []sim.OrderDelivered
	mustSend(t, w, func(world *sim.World) {
		world.Subscribe(sim.SubscriberFunc(func(w *sim.World, evt sim.Event) {
			switch e := evt.(type) {
			case *sim.Spoke:
				said = append(said, string(e.SpeakerID)+": "+e.Text)
			case *sim.OrderDelivered:
				delivered = append(delivered, *e)
			}
			// Whoever hears of it finds it done: the order closed and both packs right.
			if his := w.Actors[ezekiel].Goods.Count("shovel"); his == 0 {
				if o := w.Orders[1]; o.State != sim.OrderStateDelivered || w.Actors[elizabeth].Goods.Count("shovel") != 1 {
					t.Errorf("%T: the shovel has left him, and the order is %s with %d shovels in her pack", evt, o.State, w.Actors[elizabeth].Goods.Count("shovel"))
				}
			}
		}))
	})
	holds := func(his, hers int) {
		t.Helper()
		h, e := readHoldings(t, w, ezekiel), readHoldings(t, w, elizabeth)
		if h.inv["shovel"] != his || e.inv["shovel"] != hers || h.Coins != 9 || e.Coins != 20 {
			t.Errorf("he holds %d shovels %d coins, she %d and %d; want %d / 9, %d / 20",
				h.inv["shovel"], h.Coins, e.inv["shovel"], e.Coins, his, hers)
		}
	}
	id := sendMessenger(t, w)
	toBuyer(t, w, id)
	holds(1, 0)
	runDeliver(t, w, id)
	holds(0, 1)

	o := readOrders(t, w)[1]
	if o.State != sim.OrderStateDelivered || o.DeliveredAt == nil || o.WordGivenAt != nil || o.ErrandOut {
		t.Errorf("order = %+v, want it delivered", o)
	}
	if got := lastOutcome(t, w).Outcome; got != "handed_over" {
		t.Errorf("outcome = %q, want handed_over", got)
	}
	for who, want := range map[sim.ActorID]string{
		elizabeth: "Zechariah Fox brought you the shovel you ordered from Ezekiel Crane, and you have it now. It was paid for when you ordered it, so you owe nothing more.",
		ezekiel:   "Zechariah Fox handed the shovel to Elizabeth Ellis for you. It was paid for when it was ordered, so the deal is settled and nothing more is owed on it.",
	} {
		if got := notices(t, w, who); len(got) != 1 || got[0] != want {
			t.Errorf("%s's notices = %q, want %q", who, got, want)
		}
	}
	mustSend(t, w, func(*sim.World) {
		want := []string{
			"ezekiel: Tell her the shovel is done.", "zechariah: At once.",
			"zechariah: Elizabeth Ellis, from Ezekiel Crane: here is the shovel you ordered.",
		}
		if strings.Join(said, "\n") != strings.Join(want, "\n") {
			t.Errorf("said:\n%s", strings.Join(said, "\n"))
		}
		if len(delivered) != 1 || !delivered[0].ByMessenger || delivered[0].OrderID != 1 {
			t.Errorf("delivered events = %+v, want one, by messenger", delivered)
		}
	})
	if facts := strings.Join(readSalientFacts(t, w, elizabeth, ezekiel), " | "); !strings.Contains(facts, "Ezekiel Crane sent me the shovel I ordered, by Zechariah Fox.") {
		t.Errorf("her memory of him = %q", facts)
	}
	// It moves once. The maker cannot hand it over again, and nothing lapses later.
	mustSend(t, w, func(world *sim.World) { world.Actors[ezekiel].Goods.Set("shovel", 1) })
	if _, err := w.Send(sim.DeliverOrder(ezekiel, 1, madeAt.Add(time.Hour))); err == nil || !strings.Contains(err.Error(), "already delivered") {
		t.Errorf("DeliverOrder after it = %v, want a refusal", err)
	}
	sweepOrders(t, w, nextClose.Add(time.Hour))
	holds(1, 1)
}

// The closed order must reach the store in the same save as the two packs. A save from
// just before the handover has the shovel with him and the order open, one from just
// after has it with her and the order delivered.
func TestMessengerHandoverIsSavedInOneStep(t *testing.T) {
	w, stop := goodsWorld(t)
	defer stop()
	save := func() (state sim.OrderState, his, hers int) {
		res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { return world.BuildCheckpointSnapshot(), nil }})
		if err != nil {
			t.Fatal(err)
		}
		cp := res.(*sim.CheckpointSnapshot)
		return cp.Orders[1].State, cp.Actors[ezekiel].Goods.Count("shovel"), cp.Actors[elizabeth].Goods.Count("shovel")
	}
	id := sendMessenger(t, w)
	toBuyer(t, w, id)
	if state, his, hers := save(); state != sim.OrderStateReady || his != 1 || hers != 0 {
		t.Errorf("saved before it: order %s, he %d, she %d", state, his, hers)
	}
	runDeliver(t, w, id)
	if state, his, hers := save(); state != sim.OrderStateDelivered || his != 0 || hers != 1 {
		t.Errorf("saved after it: order %s, he %d, she %d", state, his, hers)
	}
}

// She comes for it herself while he is on his way: the maker hands it over, and the
// messenger has nothing left to hand.
func TestMessengerFindsTheOrderHandedOver(t *testing.T) {
	w, stop := goodsWorld(t)
	defer stop()
	id := sendMessenger(t, w)
	toBuyer(t, w, id)
	mustSend(t, w, func(world *sim.World) {
		for _, who := range []sim.ActorID{ezekiel, elizabeth} {
			world.Actors[who].CurrentHuddleID = "h"
		}
		world.Actors[ezekiel].Goods.Set("shovel", 2) // and one for the shelf
		world.Huddles["h"] = &sim.Huddle{ID: "h", StartedAt: madeAt, Members: map[sim.ActorID]struct{}{elizabeth: {}, ezekiel: {}}}
	})
	if _, err := w.Send(sim.DeliverOrder(ezekiel, 1, madeAt)); err != nil {
		t.Fatalf("DeliverOrder: %v", err)
	}
	runDeliver(t, w, id)
	if his, hers := readHoldings(t, w, ezekiel).inv["shovel"], readHoldings(t, w, elizabeth).inv["shovel"]; his != 1 || hers != 1 {
		t.Errorf("he holds %d shovels and she %d, want 1 and 1", his, hers)
	}
	if got := lastOutcome(t, w).Outcome; got != "order_closed" {
		t.Errorf("outcome = %q, want order_closed", got)
	}
}

// The order he handed over himself is closed, and the messenger is still out with it.
// Nobody is sent with the next order until he is done.
func TestHandedOverOrderKeepsTheMessengerUntilHeIsDone(t *testing.T) {
	w, stop := orderReadyWorld(t, 2, elizabethsOrder(1, 1), elizabethsOrder(2, 1))
	defer stop()
	sweepOrders(t, w, madeAt)
	id := sendMessenger(t, w)
	toBuyer(t, w, id)
	together := func(huddle sim.HuddleID) {
		mustSend(t, w, func(world *sim.World) {
			for _, who := range []sim.ActorID{ezekiel, elizabeth} {
				world.Actors[who].CurrentHuddleID = huddle
			}
		})
	}
	mustSend(t, w, func(world *sim.World) {
		world.Huddles["h"] = &sim.Huddle{ID: "h", StartedAt: madeAt, Members: map[sim.ActorID]struct{}{elizabeth: {}, ezekiel: {}}}
	})
	together("h")
	if _, err := w.Send(sim.DeliverOrder(ezekiel, 1, madeAt)); err != nil {
		t.Fatalf("DeliverOrder: %v", err)
	}
	together("")

	if o := readOrders(t, w)[1]; o.State != sim.OrderStateDelivered || !o.ErrandOut {
		t.Fatalf("order 1 = %+v, want it delivered with the messenger still out", o)
	}
	if _, err := w.Send(sim.SendOrderMessenger(ezekiel, 2, "And the other one.", madeAt)); err == nil || !strings.Contains(err.Error(), "already sent the messenger out") {
		t.Errorf("a second errand = %v, want a refusal", err)
	}
	runDeliver(t, w, id)
	if got := lastOutcome(t, w).Outcome; got != "order_closed" {
		t.Errorf("outcome = %q, want order_closed", got)
	}
	if o := readOrders(t, w)[1]; o.ErrandOut || o.State != sim.OrderStateDelivered {
		t.Errorf("order 1 = %+v, want it delivered and no errand out", o)
	}
	if _, err := w.Send(sim.SendOrderMessenger(ezekiel, 2, "And the other one.", madeAt)); err != nil {
		t.Errorf("the errand for order 2 once he is free: %v", err)
	}
}

// What the maker reads when he comes back, against what is true by then.
func TestFailedErrandSaysOnlyWhatIsTrue(t *testing.T) {
	asleep := func(world *sim.World) {
		until := madeAt.AddDate(10, 0, 0)
		world.Actors[elizabeth].SleepingUntil = &until
	}
	const reason = "Zechariah Fox came back: Elizabeth Ellis was asleep, and was not woken."
	for _, tc := range []struct {
		name   string
		change func(*sim.World)
		want   string
	}{
		{"she knows nothing", func(*sim.World) {}, " The shovel is still yours to keep by for them, and they do not know yet that the order is made."},
		{"she had word before", func(world *sim.World) { world.Orders[1].WordGivenAt = &madeAt }, " The shovel is still yours to keep by for them."},
		{"he used the shovel meanwhile", func(world *sim.World) { world.Actors[ezekiel].Goods.Set("shovel", 0) }, " You no longer hold the shovel you had set by for them."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := goodsWorld(t)
			defer stop()
			id := sendMessenger(t, w)
			toBuyer(t, w, id)
			mustSend(t, w, asleep)
			mustSend(t, w, tc.change)
			runDeliver(t, w, id)
			putMessengerAt(t, w, id, smithy)
			if got := notices(t, w, ezekiel); len(got) != 1 || got[0] != reason+tc.want {
				t.Errorf("his notice = %q, want %q", got, reason+tc.want)
			}
		})
	}
}

// Three shovels ordered and one used up: the messenger finds her awake, hands over
// nothing, not even the two that are left, and the maker reads what is short.
func TestMessengerHandsOverNothingOfAShortOrder(t *testing.T) {
	w, stop := orderReadyWorld(t, 3, elizabethsOrder(1, 3))
	defer stop()
	sweepOrders(t, w, madeAt)
	id := sendMessenger(t, w)
	toBuyer(t, w, id)
	mustSend(t, w, func(world *sim.World) { world.Actors[ezekiel].Goods.Set("shovel", 2) })
	runDeliver(t, w, id)
	putMessengerAt(t, w, id, smithy)
	if his, hers := readHoldings(t, w, ezekiel).inv["shovel"], readHoldings(t, w, elizabeth).inv["shovel"]; his != 2 || hers != 0 {
		t.Errorf("he holds %d shovels and she %d, want 2 and 0", his, hers)
	}
	if o := readOrders(t, w)[1]; o.State != sim.OrderStateReady || o.GoodsReadyAt != nil {
		t.Errorf("order = %+v, want it open and not finished", o)
	}
	want := "Zechariah Fox came back with nothing done for Elizabeth Ellis. You no longer hold the 3 shovels you had set by for them."
	if got := notices(t, w, ezekiel); len(got) != 1 || got[0] != want {
		t.Errorf("his notice = %q, want %q", got, want)
	}
}

// Two paid orders of hers: one errand each, one shovel each.
func TestMessengerCarriesTwoOrdersOneAfterTheOther(t *testing.T) {
	w, stop := orderReadyWorld(t, 2, elizabethsOrder(1, 1), elizabethsOrder(2, 1))
	defer stop()
	sweepOrders(t, w, madeAt)
	for n := sim.OrderID(1); n <= 2; n++ {
		if _, err := w.Send(sim.SendOrderMessenger(ezekiel, n, "", madeAt)); err != nil {
			t.Fatalf("order %d: %v", n, err)
		}
		for id := range errandStates(t, w) {
			toBuyer(t, w, id)
			runDeliver(t, w, id)
		}
		if his, hers := readHoldings(t, w, ezekiel).inv["shovel"], readHoldings(t, w, elizabeth).inv["shovel"]; his != 2-int(n) || hers != int(n) {
			t.Errorf("after order %d he holds %d and she %d", n, his, hers)
		}
	}
}

// What he carries and what he only tells of.
func TestOrderIsCarried(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*sim.Order)
		want   bool
	}{
		{"paid in full", func(*sim.Order) {}, true},
		{"money due", func(o *sim.Order) { o.Deposit = 4 }, false},
		{"for somebody else", func(o *sim.Order) { o.ConsumerIDs = []sim.ActorID{"james"} }, false},
		{"as many as he can carry", func(o *sim.Order) { o.Qty = 5 }, true},
		{"more than he can carry", func(o *sim.Order) { o.Qty = 6 }, false},
		{"for her and somebody else", func(o *sim.Order) { o.ConsumerIDs = []sim.ActorID{elizabeth, "james"} }, false},
	} {
		o := elizabethsOrder(1, 1)
		tc.change(o)
		if got := sim.OrderIsCarried(map[sim.ItemKind]*sim.ItemKindDef{"shovel": {CarryMax: 5}}, o); got != tc.want {
			t.Errorf("%s: carried = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// --- in to the buyer, or to the door (LLM-1686) -------------------------------

// withDoors gives the houses walls and a door, so that one can be inside or outside them.
// Everybody at home stands at the door tile, which is the inside as the engine sees it.
func withDoors(world *sim.World) {
	zero, one, three := 0, 1, 3
	a := world.Assets["house"]
	a.FootprintLeft, a.FootprintRight, a.FootprintTop, a.FootprintBottom = 1, 1, 1, 1
	a.DoorOffsetX, a.DoorOffsetY = &zero, &one
	for id, o := range world.VillageObjects {
		o.LoiterOffsetX, o.LoiterOffsetY = &zero, &three
		for _, who := range world.Actors {
			if who.InsideStructureID == sim.StructureID(id) {
				who.Pos.Y++
			}
		}
	}
}

// walkMessenger lets him walk until he stands, and says where he is then: the building he is
// inside, or "" outdoors.
func walkMessenger(t *testing.T, w *sim.World) (inside sim.StructureID) {
	t.Helper()
	driveToArrival(t, w, zechariah, madeAt, 400)
	mustSend(t, w, func(world *sim.World) { inside = world.Actors[zechariah].InsideStructureID })
	return inside
}

// setOut takes the errand to where he leaves the smithy for the buyer.
func setOut(t *testing.T, w *sim.World) sim.ErrandID {
	t.Helper()
	id := sendMessenger(t, w)
	walkMessenger(t, w)
	runCommission(t, w, id)
	wantErrandState(t, w, id, "messenger_to_target")
	return id
}

func TestMessengerGoesInToTheBuyer(t *testing.T) {
	for name, tc := range map[string]struct {
		policy sim.EntryPolicy
		tags   []string
		inside sim.StructureID
	}{
		"a house that is open":             {sim.EntryPolicyOpen, nil, farm},
		"a private house":                  {sim.EntryPolicyOwner, nil, ""},
		"her shop, with her in it":         {sim.EntryPolicyOpen, []string{sim.TagBusiness}, farm},
		"her stall, where buyers stay out": {sim.EntryPolicyOwner, []string{sim.TagBusiness, sim.TagMarketStall}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := goodsWorld(t)
			defer stop()
			mustSend(t, w, func(world *sim.World) {
				withDoors(world)
				o := world.VillageObjects[sim.VillageObjectID(farm)]
				o.EntryPolicy, o.Tags = tc.policy, tc.tags
			})
			id := setOut(t, w)
			if got := walkMessenger(t, w); got != tc.inside {
				t.Fatalf("he stands inside %q, want %q", got, tc.inside)
			}
			wantErrandState(t, w, id, "messenger_at_target")
			runDeliver(t, w, id)
			if o := readOrders(t, w)[1]; o.State != sim.OrderStateDelivered {
				t.Errorf("order = %+v, want it handed over", o)
			}
			if got := walkMessenger(t, w); got != "" {
				t.Errorf("afterwards he is still inside %q", got)
			}
		})
	}
}

// Her shop locks when she goes out, while he is on his way in. He goes after her, and is not
// left standing until the time limit. If she is still there (somebody else kept it), he calls
// her from the door.
func TestMessengerFindsTheDoorShut(t *testing.T) {
	for name, tc := range map[string]struct {
		leaves    func(*sim.World)
		followUps int
	}{
		"she went out": {func(world *sim.World) {
			a := world.Actors[elizabeth]
			a.InsideStructureID, a.Pos = "", world.VillageObjects[sim.VillageObjectID(farm)].Pos.Tile()
			a.Pos.Y += 6
		}, 1},
		"the house was closed, and she is in it": {func(world *sim.World) {
			world.VillageObjects[sim.VillageObjectID(farm)].EntryPolicy = sim.EntryPolicyOwner
		}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := goodsWorld(t)
			defer stop()
			mustSend(t, w, func(world *sim.World) {
				withDoors(world)
				o := world.VillageObjects[sim.VillageObjectID(farm)]
				o.EntryPolicy, o.Tags = sim.EntryPolicyOpen, []string{sim.TagBusiness}
			})
			id := setOut(t, w)
			tickLoco(t, w, madeAt)
			mustSend(t, w, tc.leaves)
			if got := walkMessenger(t, w); got != "" {
				t.Fatalf("he stands inside %q, want him outdoors", got)
			}
			mustSend(t, w, func(world *sim.World) {
				if got := sim.ErrandFollowUps(world, id); got != tc.followUps {
					t.Errorf("he went after her %d times, want %d", got, tc.followUps)
				}
			})
			wantErrandState(t, w, id, "messenger_at_target")
			runDeliver(t, w, id)
			if o := readOrders(t, w)[1]; o.State != sim.OrderStateDelivered {
				t.Errorf("order = %+v, want it handed over", o)
			}
		})
	}
}

// More than an armful is not carried: he brings word, and she comes for it.
func TestMessengerDoesNotCarryMoreThanAnArmful(t *testing.T) {
	w, stop := orderReadyWorld(t, 8, elizabethsOrder(1, 8))
	defer stop()
	mustSend(t, w, func(world *sim.World) { world.ItemKinds["shovel"].CarryMax = 5 })
	sweepOrders(t, w, madeAt)
	id := sendMessenger(t, w)
	toBuyer(t, w, id)
	runDeliver(t, w, id)
	if o := readOrders(t, w)[1]; o.State != sim.OrderStateReady || o.WordGivenAt == nil {
		t.Errorf("order = %+v, want it open and her told", o)
	}
	if got := readHoldings(t, w, ezekiel).inv["shovel"]; got != 8 {
		t.Errorf("he holds %d shovels, want all 8 still", got)
	}
}

// One and several, in the words of each.
func TestOrderBroughtChangeCounts(t *testing.T) {
	c := sim.OrderBroughtChange{Role: sim.OrderRoleBuyer, MessengerName: "Zechariah Fox", SellerName: "Jotham Garrick", BuyerName: "Hannah Boggs", Goods: "4 bundles of firewood", Plural: true}
	if got, want := c.Spoken(), "Hannah Boggs, from Jotham Garrick: here are the 4 bundles of firewood you ordered."; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
	if got, want := c.Line(), "Zechariah Fox brought you the 4 bundles of firewood you ordered from Jotham Garrick, and you have them now. They were paid for when you ordered them, so you owe nothing more."; got != want {
		t.Errorf("she reads %q, want %q", got, want)
	}
	c.Role = sim.OrderRoleSeller
	if got, want := c.Line(), "Zechariah Fox handed the 4 bundles of firewood to Hannah Boggs for you. They were paid for when they were ordered, so the deal is settled and nothing more is owed on it."; got != want {
		t.Errorf("he reads %q, want %q", got, want)
	}
}

// A notice that was saved before Plural existed is still read.
func TestOrderBroughtChangeSavedBeforePlural(t *testing.T) {
	got, err := sim.ReadNoticeForTest(sim.NoticeKindOrderBrought, `{"role":"buyer","messenger_name":"Zechariah Fox","seller_name":"Ezekiel Crane","buyer_name":"Elizabeth Ellis","goods":"shovel"}`)
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := got.(sim.OrderBroughtChange); !ok || c.Goods != "shovel" || c.Plural {
		t.Errorf("got %+v", got)
	}
}
