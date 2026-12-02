package sim_test

import (
	"math/rand"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// visitor_fixed_id_test.go — LLM-1114: a persona name is one fixed man, so he
// spawns under one fixed actor id on every visit. His contact trail with the
// village survives his absence, and an order from one visit can never settle
// into the next.

const (
	fixedIDPasser    = "Ephraim Pollard"
	fixedIDVillager  = sim.ActorID("ezekiel")
	fixedIDReturnRow = sim.RecurringVisitorID("rvis-00001114")
)

// fixedIDWorld is the visitor world with a tavern, one villager, passer spawns
// on, and a returner row for name that is due now, so the next spawn is that
// man (pickDueReturner prefers a due returner over a fresh pick).
func fixedIDWorld(t *testing.T, name string) (*sim.World, func()) {
	t.Helper()
	vw := newVisitorWorld()
	vw.seedTavern(t)
	vw.handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		fixedIDVillager: {
			ID: fixedIDVillager, DisplayName: "Ezekiel Crane", Kind: sim.KindNPCStateful,
			State: sim.StateIdle, Coins: 20, RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
	})
	w, cancel := vw.load(t)
	withWorld(t, w, func(world *sim.World) {
		world.Settings.VisitorPasserSpawnChancePermille = 1000
		world.Settings.VisitorMaxConcurrent = 2
		world.RecurringVisitors = map[sim.RecurringVisitorID]*sim.RecurringVisitor{
			fixedIDReturnRow: {
				ID: fixedIDReturnRow, Name: name, Archetype: "circuit preacher", Origin: "Lynn",
				Disposition: "weary", VisitCount: 1, NextReturnAt: visitorSpawnDaytime.Add(-time.Hour),
				Acquaintances: map[sim.ActorID]*sim.RecurringAcquaintance{},
			},
		}
	})
	return w, cancel
}

// tickVisitors runs one visitor cascade tick at now.
func tickVisitors(t *testing.T, w *sim.World, now time.Time) {
	t.Helper()
	if _, err := w.Send(sim.TickVisitorCascade(sim.VisitorTickInputs{Now: now, Rand: rand.New(rand.NewSource(7))})); err != nil {
		t.Fatalf("TickVisitorCascade at %v: %v", now, err)
	}
}

// dueAgain makes the returner row due at `at`, so the next afternoon tick
// brings him back.
func dueAgain(t *testing.T, w *sim.World, at time.Time) {
	t.Helper()
	withWorld(t, w, func(world *sim.World) {
		world.RecurringVisitors[fixedIDReturnRow].NextReturnAt = at
	})
}

// TestVisitorPersonas_FixedIDs: every persona carries one id in the visitor mint
// shape, and no two share one.
func TestVisitorPersonas_FixedIDs(t *testing.T) {
	seen := map[sim.ActorID]string{}
	for _, p := range sim.VisitorPersonas() {
		if !sim.IsVisitorActorID(p.ID) {
			t.Errorf("persona %s has id %q, not in the vstr-<8hex> shape", p.Name, p.ID)
		}
		if other, dup := seen[p.ID]; dup {
			t.Errorf("personas %s and %s share id %s", other, p.Name, p.ID)
		}
		seen[p.ID] = p.Name
	}
}

// TestSpawn_PersonaSpawnsUnderHisFixedID: a table name arrives under the table's
// id, whoever picks him (a fresh pick here, for several seeds).
func TestSpawn_PersonaSpawnsUnderHisFixedID(t *testing.T) {
	for seed := int64(1); seed <= 6; seed++ {
		vw := newVisitorWorld()
		vw.seedTavern(t)
		w, cancel := vw.load(t)
		withWorld(t, w, func(world *sim.World) {
			world.Settings.VisitorPasserSpawnChancePermille = 1000
			world.Settings.VisitorMaxConcurrent = 2
		})
		if _, err := w.Send(sim.TickVisitorCascade(sim.VisitorTickInputs{Now: visitorSpawnDaytime, Rand: rand.New(rand.NewSource(seed))})); err != nil {
			cancel()
			t.Fatalf("seed %d: TickVisitorCascade: %v", seed, err)
		}
		var id sim.ActorID
		var name string
		for aid, a := range w.Published().Actors {
			if a.VisitorState != nil {
				id, name = aid, a.DisplayName
			}
		}
		p := personaOf(t, name)
		if id != p.ID {
			t.Errorf("seed %d: %s spawned as %s, want his fixed id %s", seed, name, id, p.ID)
		}
		cancel()
	}
}

// TestSpawn_NameOutsideTableGetsRandomID: a returner row whose name is not in the
// persona table (one from before LLM-686) still spawns under a fresh random id,
// never a persona's.
func TestSpawn_NameOutsideTableGetsRandomID(t *testing.T) {
	const name = "Obadiah Pratt"
	if _, ok := sim.VisitorPersonaByName(name); ok {
		t.Fatalf("%s is in the persona table; the test needs a name outside it", name)
	}
	w, stop := fixedIDWorld(t, name)
	defer stop()
	tickVisitors(t, w, visitorSpawnDaytime)
	got := spawnedVisitor(t, w)
	var id sim.ActorID
	for aid, a := range w.Published().Actors {
		if a == got {
			id = aid
		}
	}
	if !sim.IsVisitorActorID(id) {
		t.Fatalf("%s spawned as %q, not a visitor-shaped id", got.DisplayName, id)
	}
	for _, p := range sim.VisitorPersonas() {
		if p.ID == id {
			t.Errorf("%s spawned under %s's fixed id %s", got.DisplayName, p.Name, id)
		}
	}
}

// TestVisitorReturn_SameIDKeepsContactAndClosesOrders walks one man across two
// visits:
//
//	visit 1: Ephraim Pollard arrives under his fixed id, has a word with Ezekiel,
//	         books a lodging-like order from Ezekiel for a night after he leaves
//	         (he is the buyer, 5 coins paid), and sells Ezekiel something he has
//	         not handed over (he is the seller, 3 coins taken);
//	departure: both open orders expire as he leaves — his 5 come back to him
//	         out of Ezekiel's purse, Ezekiel's 3 come back out of his;
//	visit 2: he arrives under the same id; Ezekiel's contact with him is still
//	         on the record; the buyer order's own deadline passes during the
//	         visit and moves no coin, because it already closed at departure.
func TestVisitorReturn_SameIDKeepsContactAndClosesOrders(t *testing.T) {
	persona, ok := sim.VisitorPersonaByName(fixedIDPasser)
	if !ok {
		t.Fatalf("%s is not a table persona", fixedIDPasser)
	}
	w, stop := fixedIDWorld(t, fixedIDPasser)
	defer stop()

	// Visit 1.
	tickVisitors(t, w, visitorSpawnDaytime)
	vid := persona.ID
	if w.Published().Actors[vid] == nil {
		t.Fatalf("visit 1: %s is not in the village under his fixed id %s", fixedIDPasser, vid)
	}
	contactAt := visitorSpawnDaytime.Add(30 * time.Minute)
	orderDeadline := visitorSpawnDaytime.Add(50 * time.Hour) // during visit 2 below
	var villagerCoins int
	withWorld(t, w, func(world *sim.World) {
		// The default recall horizon (8 hours) usually lapses before a man comes
		// back; this test asks whether the record survives his absence under the
		// same id, so the horizon is widened past the two visits.
		world.Settings.ContactRecallHorizon = 72 * time.Hour
		world.RecordContact(fixedIDVillager, vid, contactAt)
		world.RecordContact(vid, fixedIDVillager, contactAt)
		// He paid Ezekiel 5 for an order that comes due after he has gone.
		world.Actors[fixedIDVillager].Coins += 5
		world.Orders[901] = &sim.Order{
			ID: 901, State: sim.OrderStateReady, BuyerID: vid, SellerID: fixedIDVillager,
			Item: "stew", Qty: 1, Amount: 5, ConsumerIDs: []sim.ActorID{vid},
			CreatedAt: contactAt, ReadyBy: contactAt, ExpiresAt: orderDeadline,
		}
		// Ezekiel paid him 3 for goods he never handed over.
		world.Actors[vid].Coins += 3
		world.Actors[fixedIDVillager].Coins -= 3
		world.Orders[902] = &sim.Order{
			ID: 902, State: sim.OrderStateReady, BuyerID: fixedIDVillager, SellerID: vid,
			Item: "stew", Qty: 1, Amount: 3, ConsumerIDs: []sim.ActorID{fixedIDVillager},
			CreatedAt: contactAt, ReadyBy: contactAt, ExpiresAt: orderDeadline,
		}
		villagerCoins = world.Actors[fixedIDVillager].Coins
	})

	// Departure: noon village time the next day — past his daybreak deadline and
	// the cleanup grace, before the afternoon spawn window.
	departure := visitorSpawnDaytime.Add(20 * time.Hour)
	tickVisitors(t, w, departure)
	if w.Published().Actors[vid] != nil {
		t.Fatalf("departure: %s is still in the village", fixedIDPasser)
	}
	withWorld(t, w, func(world *sim.World) {
		for _, oid := range []sim.OrderID{901, 902} {
			if o := world.Orders[oid]; o == nil || o.State != sim.OrderStateExpired {
				t.Errorf("departure: order %d = %+v, want expired as he left", oid, o)
			}
		}
		// Ezekiel handed back the 5 and got back his 3. A refund to a buyer who
		// is already gone is blocked (no coin moves), so Ezekiel's purse proves
		// the settlement ran while the traveler was still here.
		if got, want := world.Actors[fixedIDVillager].Coins, villagerCoins-5+3; got != want {
			t.Errorf("departure: Ezekiel holds %d, want %d (5 refunded to the traveler, 3 back from him)", got, want)
		}
	})

	// Visit 2: due again, back the next afternoon.
	dueAgain(t, w, departure)
	tickVisitors(t, w, visitorSpawnDaytime.Add(48*time.Hour))
	if w.Published().Actors[vid] == nil {
		t.Fatalf("visit 2: %s is not back under his fixed id %s", fixedIDPasser, vid)
	}
	visit2 := visitorSpawnDaytime.Add(49 * time.Hour)
	if tier, _ := w.Published().ContactTierFor(fixedIDVillager, vid, visit2); tier == sim.ContactTierNone {
		t.Errorf("visit 2: Ezekiel has no contact on record with %s; the visit-1 word is lost", fixedIDPasser)
	}

	// The order's own deadline passes during visit 2: nothing moves.
	var before2, villagerBefore int
	withWorld(t, w, func(world *sim.World) {
		before2 = world.Actors[vid].Coins
		villagerBefore = world.Actors[fixedIDVillager].Coins
	})
	if _, err := w.Send(sim.EvaluateOrderSweep(orderDeadline.Add(time.Hour))); err != nil {
		t.Fatalf("EvaluateOrderSweep: %v", err)
	}
	withWorld(t, w, func(world *sim.World) {
		if got := world.Actors[vid].Coins; got != before2 {
			t.Errorf("visit 2: the traveler's purse moved %d -> %d on a visit-1 order", before2, got)
		}
		if got := world.Actors[fixedIDVillager].Coins; got != villagerBefore {
			t.Errorf("visit 2: Ezekiel's purse moved %d -> %d on a visit-1 order", villagerBefore, got)
		}
	})
}

// TestBoot_ClosesOrdersOfATravelerDroppedAtRehydrate: a traveler whose stay ended
// while the engine was down is not rehydrated, so cleanup never closed his
// orders. The boot pass closes every Ready order where he is buyer or seller —
// his deadline may still be days out — and leaves a live traveler's order and a
// residents' order alone.
func TestBoot_ClosesOrdersOfATravelerDroppedAtRehydrate(t *testing.T) {
	persona, ok := sim.VisitorPersonaByName(fixedIDPasser)
	if !ok {
		t.Fatalf("%s is not a table persona", fixedIDPasser)
	}
	gone := persona.ID
	const live = sim.ActorID("vstr-0000beef")
	repo, _ := mem.NewRepository()
	w := sim.NewWorld(repo)
	at := time.Now().UTC()
	w.Actors[fixedIDVillager] = &sim.Actor{ID: fixedIDVillager, DisplayName: "Ezekiel Crane", Kind: sim.KindNPCStateful, Coins: 10}
	w.Actors[live] = &sim.Actor{ID: live, DisplayName: "Silas Withrow the cheese-buyer", Kind: sim.KindNPCShared, VisitorState: &sim.VisitorState{}}
	order := func(id sim.OrderID, buyer, seller sim.ActorID) *sim.Order {
		return &sim.Order{
			ID: id, State: sim.OrderStateReady, BuyerID: buyer, SellerID: seller, Item: "stew", Qty: 1, Amount: 4,
			ConsumerIDs: []sim.ActorID{buyer}, CreatedAt: at.Add(-time.Hour), ExpiresAt: at.Add(48 * time.Hour),
		}
	}
	w.Orders[1] = order(1, gone, fixedIDVillager)     // he paid; he is gone
	w.Orders[2] = order(2, fixedIDVillager, gone)     // he sold; he is gone
	w.Orders[3] = order(3, live, fixedIDVillager)     // a traveler still here
	w.Orders[4] = order(4, fixedIDVillager, "joseph") // residents only
	sim.CloseDepartedVisitorOrdersOnLoad(w, at)
	for id, want := range map[sim.OrderID]sim.OrderState{1: sim.OrderStateExpired, 2: sim.OrderStateExpired, 3: sim.OrderStateReady, 4: sim.OrderStateReady} {
		if got := w.Orders[id].State; got != want {
			t.Errorf("order %d state = %q, want %q", id, got, want)
		}
	}
	// Order 1: no one to refund, the keeper keeps the 4. Order 2: Ezekiel gets
	// his 4 back with no one to debit.
	if got := w.Actors[fixedIDVillager].Coins; got != 14 {
		t.Errorf("Ezekiel holds %d, want 14 (his 4 back on the order the traveler sold)", got)
	}
}

// departAndCheck spawns the due passer, runs setup with his id, then ticks past
// his departure (noon village time the next day, before the afternoon window).
func departAndCheck(t *testing.T, w *sim.World, setup func(world *sim.World, vid sim.ActorID)) sim.ActorID {
	t.Helper()
	persona, _ := sim.VisitorPersonaByName(fixedIDPasser)
	tickVisitors(t, w, visitorSpawnDaytime)
	if w.Published().Actors[persona.ID] == nil {
		t.Fatalf("%s is not in the village under %s", fixedIDPasser, persona.ID)
	}
	withWorld(t, w, func(world *sim.World) { setup(world, persona.ID) })
	tickVisitors(t, w, visitorSpawnDaytime.Add(20*time.Hour))
	if w.Published().Actors[persona.ID] != nil {
		t.Fatalf("%s did not leave", fixedIDPasser)
	}
	return persona.ID
}

// TestDeparture_OrdersBoughtForHim: an order a resident bought for the traveler
// closes as he leaves and the resident is refunded — alone, or shared with
// another consumer (deliver_order needs every consumer present, so with him gone
// no one could collect it, and left open it would be his on his next visit).
func TestDeparture_OrdersBoughtForHim(t *testing.T) {
	w, stop := fixedIDWorld(t, fixedIDPasser)
	defer stop()
	deadline := visitorSpawnDaytime.Add(50 * time.Hour)
	var before int
	departAndCheck(t, w, func(world *sim.World, vid sim.ActorID) {
		before = world.Actors[fixedIDVillager].Coins
		world.Actors["joseph"] = &sim.Actor{ID: "joseph", DisplayName: "Joseph Scott", Kind: sim.KindNPCStateful, Coins: 10}
		world.Actors["joseph"].Coins += 4 // Ezekiel paid Joseph 4 for a meal for the traveler
		world.Actors[fixedIDVillager].Coins -= 4
		world.Orders[903] = &sim.Order{
			ID: 903, State: sim.OrderStateReady, BuyerID: fixedIDVillager, SellerID: "joseph", Item: "stew", Qty: 1, Amount: 4,
			ConsumerIDs: []sim.ActorID{vid}, CreatedAt: visitorSpawnDaytime, ExpiresAt: deadline,
		}
		world.Orders[904] = &sim.Order{
			ID: 904, State: sim.OrderStateReady, BuyerID: fixedIDVillager, SellerID: "joseph", Item: "stew", Qty: 1, Amount: 0,
			ConsumerIDs: []sim.ActorID{vid, fixedIDVillager}, CreatedAt: visitorSpawnDaytime, ExpiresAt: deadline,
		}
	})
	withWorld(t, w, func(world *sim.World) {
		if got := world.Orders[903].State; got != sim.OrderStateExpired {
			t.Errorf("order bought for him alone = %q, want expired as he left", got)
		}
		if got := world.Orders[904].State; got != sim.OrderStateExpired {
			t.Errorf("shared order = %q, want expired as he left", got)
		}
		if got := world.Actors[fixedIDVillager].Coins; got != before {
			t.Errorf("Ezekiel holds %d, want %d (his 4 back)", got, before)
		}
	})
}

// TestDeparture_DepositCommissionWithGoodsMadeIsForfeit: the traveler put down a
// deposit on goods the keeper has already made, and leaves without collecting.
// Buyer's fault (LLM-357): the keeper keeps the deposit, the goods are his to
// sell again, and he is told so.
func TestDeparture_DepositCommissionWithGoodsMadeIsForfeit(t *testing.T) {
	w, stop := fixedIDWorld(t, fixedIDPasser)
	defer stop()
	var coins int
	departAndCheck(t, w, func(world *sim.World, vid sim.ActorID) {
		ez := world.Actors[fixedIDVillager]
		ez.Coins += 2 // the deposit
		if ez.Inventory == nil {
			ez.Inventory = map[sim.ItemKind]int{}
		}
		ez.Inventory["stew"] = 1 // made, waiting for him
		coins = ez.Coins
		world.Orders[905] = &sim.Order{
			ID: 905, State: sim.OrderStateReady, BuyerID: vid, SellerID: fixedIDVillager, Item: "stew", Qty: 1,
			Amount: 6, Deposit: 2, ConsumerIDs: []sim.ActorID{vid},
			CreatedAt: visitorSpawnDaytime, ExpiresAt: visitorSpawnDaytime.Add(50 * time.Hour),
		}
	})
	// Read on the world goroutine, assert on the test goroutine: Fatalf ends the
	// goroutine it runs on, which inside withWorld would be the world loop.
	var state sim.OrderState
	var ezCoins, ezStew int
	forfeit := false
	withWorld(t, w, func(world *sim.World) {
		state = world.Orders[905].State
		ez := world.Actors[fixedIDVillager]
		ezCoins, ezStew = ez.Coins, ez.Inventory["stew"]
		for _, n := range ez.Notices {
			if c, ok := n.Data.(sim.OrderLapsedChange); ok && c.Forfeited {
				forfeit = true
			}
		}
	})
	if state != sim.OrderStateExpired {
		t.Fatalf("commission = %q, want expired as he left", state)
	}
	if ezCoins != coins {
		t.Errorf("Ezekiel holds %d, want %d (he keeps the deposit)", ezCoins, coins)
	}
	if ezStew != 1 {
		t.Errorf("Ezekiel's stew = %d, want 1 (the goods stay his)", ezStew)
	}
	if !forfeit {
		t.Error("Ezekiel has no forfeit notice")
	}
}

// TestDeparture_PreDeployTravelerRecordsMoveToFixedID: a persona who arrived
// before LLM-1114 carries a random id. As he leaves, the sightings and contacts
// under that id move to his fixed id, so the village's memory of him is found
// where the sighting line looks for an absent persona.
func TestDeparture_PreDeployTravelerRecordsMoveToFixedID(t *testing.T) {
	persona, _ := sim.VisitorPersonaByName(fixedIDPasser)
	const oldID = sim.ActorID("vstr-0000c0de")
	w, stop := fixedIDWorld(t, "Obadiah Pratt") // the due row is someone else
	defer stop()
	seenAt := visitorSpawnDaytime.Add(time.Hour)
	withWorld(t, w, func(world *sim.World) {
		world.Settings.ContactRecallHorizon = 72 * time.Hour
		world.Actors[oldID] = &sim.Actor{
			ID: oldID, DisplayName: fixedIDPasser + " the itinerant musician", Kind: sim.KindNPCShared,
			VisitorState: &sim.VisitorState{Archetype: "itinerant musician", ExpiresAt: visitorSpawnDaytime.Add(10 * time.Hour), Phase: sim.VisitorPhaseDeparting},
		}
		world.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
			fixedIDVillager: {oldID: {At: seenAt, PlaceKind: sim.SightingPlaceRoad}},
			oldID:           {fixedIDVillager: {At: seenAt, PlaceKind: sim.SightingPlaceRoad}},
		}
		world.RecordContact(fixedIDVillager, oldID, seenAt)
		world.RecordContact(oldID, fixedIDVillager, seenAt)
	})
	tickVisitors(t, w, visitorSpawnDaytime.Add(20*time.Hour))
	if w.Published().Actors[oldID] != nil {
		t.Fatal("the pre-deploy traveler did not leave")
	}
	snap := w.Published()
	// The raw ledger, not Snapshot.LastSighting: that read applies the seven-day
	// window against the snapshot's wall-clock publish time, and this test's
	// clock is pinned to a July afternoon.
	if rec, ok := snap.SightingLedger[fixedIDVillager][persona.ID]; !ok || !rec.At.Equal(seenAt) {
		t.Errorf("Ezekiel's sighting of him under the fixed id = %+v (ok=%v), want the one at %v", rec, ok, seenAt)
	}
	if _, ok := snap.SightingLedger[fixedIDVillager][oldID]; ok {
		t.Error("a sighting is still keyed by the old id")
	}
	if _, ok := snap.SightingLedger[persona.ID][fixedIDVillager]; !ok {
		t.Error("his own sighting of Ezekiel did not move to the fixed id")
	}
	if _, ok := snap.SightingLedger[oldID]; ok {
		t.Error("his own view is still keyed by the old id")
	}
	if tier, _ := snap.ContactTierFor(fixedIDVillager, persona.ID, seenAt.Add(time.Hour)); tier == sim.ContactTierNone {
		t.Error("Ezekiel's contact with him did not move to the fixed id")
	}
	if tier, _ := snap.ContactTierFor(persona.ID, fixedIDVillager, seenAt.Add(time.Hour)); tier == sim.ContactTierNone {
		t.Error("his contact with Ezekiel did not move to the fixed id")
	}
}
