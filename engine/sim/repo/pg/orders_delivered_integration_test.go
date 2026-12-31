package pg

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// orders_delivered_integration_test.go — LLM-1368. A hand-over by deliver_order moves
// goods, and for a deposit order coins, and closes the order. All of it is saved in one
// checkpoint, so a crash at any moment brings back either the whole hand-over or none.

const (
	handoverFriend = sim.ActorID("33333333-cccc-4ccc-8ccc-333333333333")
	handoverSmithy = sim.StructureID("44444444-dddd-4ddd-8ddd-444444444444")
)

// handoverCase is one order: what it costs, and who gets a shovel each.
type handoverCase struct {
	name      string
	amount    int
	deposit   int // 0 = paid in full when it was placed
	consumers []sim.ActorID
}

var handoverCases = []handoverCase{
	{"paid in full", 9, 0, []sim.ActorID{readyBuyer}},
	{"deposit with a balance", 9, 5, []sim.ActorID{readyBuyer}},
	{"several recipients", 18, 0, []sim.ActorID{readyBuyer, handoverFriend}},
	{"several recipients and a balance", 18, 8, []sim.ActorID{readyBuyer, handoverFriend}},
}

func (c handoverCase) paidAtOrder() int {
	if c.deposit > 0 {
		return c.deposit
	}
	return c.amount
}

// handoverShop is a village saved with the goods made and the order open. w is the
// running copy; restart throws it away and loads the last save, as a crash and a boot do.
type handoverShop struct {
	t    *testing.T
	c    handoverCase
	f    *integrationFixture
	repo sim.Repository
	w    *sim.World
}

const buyerPurse = 20 // before the order was placed

func newHandoverShop(t *testing.T, c handoverCase) *handoverShop {
	t.Helper()
	f := newFixture(t)
	if _, err := f.Pool.Exec(t.Context(),
		`INSERT INTO item_kind (name, display_label, category) VALUES ('shovel', 'Shovel', 'material') ON CONFLICT DO NOTHING`,
	); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}
	s := &handoverShop{t: t, c: c, f: f, repo: NewRepository(f.Pool)}

	w := checkpointableWorld(s.repo)
	w.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(handoverSmithy): {ID: sim.VillageObjectID(handoverSmithy), AssetID: sim.AssetID(uuidAssetWell), EntryPolicy: sim.EntryPolicyOpen},
	}
	w.Structures = map[sim.StructureID]*sim.Structure{handoverSmithy: {ID: handoverSmithy, DisplayName: "Blacksmith"}}
	person := func(id sim.ActorID, name string, coins, shovels int) *sim.Actor {
		inv := map[sim.ItemKind]int{}
		if shovels > 0 {
			inv["shovel"] = shovels
		}
		return &sim.Actor{ID: id, DisplayName: name, Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName,
			State: sim.StateIdle, Coins: coins, Goods: sim.GoodsOf(inv), InsideStructureID: handoverSmithy}
	}
	w.Actors = map[sim.ActorID]*sim.Actor{
		readyBuyer:     person(readyBuyer, "Elizabeth Ellis", buyerPurse-c.paidAtOrder(), 0),
		handoverFriend: person(handoverFriend, "Moses James", 0, 0),
		readySeller:    person(readySeller, "Ezekiel Crane", c.paidAtOrder(), len(c.consumers)),
	}
	placed := time.Now().UTC().Add(-5 * time.Hour).Truncate(time.Microsecond)
	w.Orders = map[sim.OrderID]*sim.Order{1: {
		ID: 1, LedgerID: 1, State: sim.OrderStateReady, Item: "shovel", Qty: 1, Amount: c.amount, Deposit: c.deposit,
		BuyerID: readyBuyer, SellerID: readySeller, ConsumerIDs: c.consumers,
		CreatedAt: placed, ReadyBy: night(placed), ExpiresAt: time.Now().UTC().Add(6 * time.Hour),
	}}
	s.w = w
	s.save()
	s.restart()
	return s
}

// restart loads the village from the last save and puts everyone in one conversation.
func (s *handoverShop) restart() {
	s.t.Helper()
	w, err := LoadWorld(s.t.Context(), s.repo, true /*requireAllImpl*/)
	if err != nil {
		s.t.Fatalf("LoadWorld: %v", err)
	}
	s.w = w
	now := time.Now().UTC()
	scene := s.mustDo("CreateScene", sim.CreateScene("test", sim.NewStructureBound(handoverSmithy), now)).(sim.SceneID)
	for _, id := range []sim.ActorID{readySeller, readyBuyer, handoverFriend} {
		s.mustDo("JoinHuddle "+string(id), sim.JoinHuddle(id, handoverSmithy, scene, now))
	}
}

// The world is not running, so a command is called directly on this goroutine.
func (s *handoverShop) mustDo(what string, c sim.Command) any {
	s.t.Helper()
	res, err := c.Fn(s.w)
	if err != nil {
		s.t.Fatalf("%s: %v", what, err)
	}
	return res
}

func (s *handoverShop) save() { s.t.Helper(); s.write(s.snapshot()) }

func (s *handoverShop) snapshot() *sim.CheckpointSnapshot {
	cp := s.w.BuildCheckpointSnapshot()
	cp.ClampToPersistable()
	return cp
}

func (s *handoverShop) write(cp *sim.CheckpointSnapshot) {
	s.t.Helper()
	if err := SaveWorld(s.t.Context(), s.repo, cp); err != nil {
		s.t.Fatalf("SaveWorld: %v", err)
	}
}

func (s *handoverShop) deliver() {
	s.t.Helper()
	s.mustDo("DeliverOrder", sim.DeliverOrder(readySeller, 1, time.Now().UTC()))
}

// refused checks that the order cannot be handed over a second time.
func (s *handoverShop) refused(want string) {
	s.t.Helper()
	if _, err := sim.DeliverOrder(readySeller, 1, time.Now().UTC()).Fn(s.w); err == nil || !strings.Contains(err.Error(), want) {
		s.t.Errorf("a second DeliverOrder = %v, want a refusal with %q", err, want)
	}
}

// wantPacks checks goods and coins: all still as before the hand-over, or all moved.
func (s *handoverShop) wantPacks(when string, handed bool) {
	s.t.Helper()
	sellerShovels, sellerCoins, buyerCoins, each := len(s.c.consumers), s.c.paidAtOrder(), buyerPurse-s.c.paidAtOrder(), 0
	if handed {
		sellerShovels, sellerCoins, buyerCoins, each = 0, s.c.amount, buyerPurse-s.c.amount, 1
	}
	seller, buyer := s.w.Actors[readySeller], s.w.Actors[readyBuyer]
	if seller.Goods.Count("shovel") != sellerShovels || seller.Coins != sellerCoins || buyer.Coins != buyerCoins {
		s.t.Errorf("%s: seller has %d shovels and %d coins, buyer %d coins; want %d, %d, %d",
			when, seller.Goods.Count("shovel"), seller.Coins, buyer.Coins, sellerShovels, sellerCoins, buyerCoins)
	}
	for _, id := range s.c.consumers {
		if got := s.w.Actors[id].Goods.Count("shovel"); got != each {
			s.t.Errorf("%s: %s has %d shovels, want %d", when, s.w.Actors[id].DisplayName, got, each)
		}
	}
}

// wantRow checks the order as it is in the database.
func (s *handoverShop) wantRow(when, status string) {
	s.t.Helper()
	var got string
	var delivered *time.Time
	if err := s.f.Pool.QueryRow(s.t.Context(),
		`SELECT fulfillment_status, delivered_on FROM pay_ledger WHERE id = 1`).Scan(&got, &delivered); err != nil {
		s.t.Fatalf("%s: read pay_ledger: %v", when, err)
	}
	if got != status || (delivered != nil) != (status == "delivered") {
		s.t.Errorf("%s: saved order is %q with delivered_on %v, want %q", when, got, delivered, status)
	}
}

func (s *handoverShop) wantOpen(when string) {
	s.t.Helper()
	s.wantRow(when, "ready")
	if o := s.w.Orders[1]; o == nil || o.State != sim.OrderStateReady {
		s.t.Errorf("%s: order = %+v, want it open", when, o)
	}
	s.wantPacks(when, false)
}

func (s *handoverShop) wantClosed(when string) {
	s.t.Helper()
	s.wantRow(when, "delivered")
	if o := s.w.Orders[1]; o != nil {
		s.t.Errorf("%s: order = %+v, want it not loaded", when, o)
	}
	s.wantPacks(when, true)
}

// A crash before the next save undoes the whole hand-over: the goods and any balance are
// back, the order is open, and it can be handed over again.
func TestIntegration_CrashAfterDeliverOrderUndoesAllOfIt(t *testing.T) {
	for _, c := range handoverCases {
		t.Run(c.name, func(t *testing.T) {
			s := newHandoverShop(t, c)
			s.deliver()
			s.wantPacks("after the hand-over", true)
			s.wantRow("after the hand-over, before a save", "ready")

			s.restart() // no save in between
			s.wantOpen("after the crash")

			s.mustDo("DeliverOrder again", sim.DeliverOrder(readySeller, 1, time.Now().UTC()))
			s.save()
			s.restart()
			s.wantClosed("after the second hand-over")
		})
	}
}

// Once it is saved, the hand-over stays. The delivered order is written again by every
// later save of the same run, and that changes nothing.
func TestIntegration_SavedDeliverOrderStays(t *testing.T) {
	for _, c := range handoverCases {
		t.Run(c.name, func(t *testing.T) {
			s := newHandoverShop(t, c)
			s.deliver()
			for range 2 {
				s.refused("already delivered")
				s.save()
				s.wantRow("in the same run", "delivered")
				s.wantPacks("in the same run", true)
			}
			s.restart()
			s.wantClosed("after a boot")
			s.refused("not found")
			s.save()
			s.restart()
			s.wantClosed("after a second boot")
		})
	}
}

// A save copies the village first and writes the copy afterwards, while the village runs
// on. A hand-over between the two is not in that save, and is whole in the next one.
func TestIntegration_DeliverOrderDuringASave(t *testing.T) {
	for _, c := range handoverCases {
		t.Run(c.name, func(t *testing.T) {
			s := newHandoverShop(t, c)
			before := s.snapshot()
			s.deliver()
			s.write(before)
			running := s.w
			s.restart() // a look at what a crash right now would bring back
			s.wantOpen("after the save it missed")
			s.w = running
			s.save()
			s.restart()
			s.wantClosed("after the next save")
		})
	}
}

// failingActors is the database failing in the middle of a save, at the packs. It notes
// how order 1 reads inside that transaction: written already, and not yet committed.
type failingActors struct {
	sim.ActorsRepo
	orderByThen *string
}

var errSaveCutShort = errors.New("the database is gone")

func (a failingActors) SaveSnapshot(ctx context.Context, tx sim.Tx, _ map[sim.ActorID]*sim.Actor) error {
	if err := tx.QueryRow(ctx, `SELECT fulfillment_status FROM pay_ledger WHERE id = 1`).Scan(a.orderByThen); err != nil {
		return err
	}
	return errSaveCutShort
}

// A save that fails after the orders were written leaves the last good save as it was.
// The next one that works has the whole hand-over.
func TestIntegration_FailedSaveAfterDeliverOrder(t *testing.T) {
	for _, c := range handoverCases {
		t.Run(c.name, func(t *testing.T) {
			s := newHandoverShop(t, c)
			s.deliver()
			broken := s.repo
			var orderByThen string
			broken.Actors = failingActors{s.repo.Actors, &orderByThen}
			if err := SaveWorld(t.Context(), broken, s.snapshot()); !errors.Is(err, errSaveCutShort) {
				t.Fatalf("SaveWorld = %v, want it cut short at the packs", err)
			}
			if orderByThen != "delivered" {
				t.Fatalf("the order was %q when the save broke off, want it written already", orderByThen)
			}
			running := s.w
			s.restart()
			s.wantOpen("after the failed save")
			s.w = running
			s.save()
			s.restart()
			s.wantClosed("after the next save")
		})
	}
}

// The save that a graceful stop makes: right after a hand-over, of a world that still
// runs, and then the world ends. Nothing of the hand-over is lost. (That a stop does make
// this save is cmd/engine's TestRun_GracefulStopCheckpointsBeforeTeardown.)
func TestIntegration_LastSaveRightAfterDeliverOrder(t *testing.T) {
	for _, c := range handoverCases {
		t.Run(c.name, func(t *testing.T) {
			s := newHandoverShop(t, c)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stopped := make(chan struct{})
			go func() {
				defer close(stopped)
				s.w.Run(ctx)
			}()
			if _, err := s.w.Send(sim.DeliverOrder(readySeller, 1, time.Now().UTC())); err != nil {
				t.Fatalf("DeliverOrder: %v", err)
			}
			save := func(ctx context.Context, cp *sim.CheckpointSnapshot) error { return SaveWorld(ctx, s.repo, cp) }
			if _, err := sim.CheckpointNow(ctx, s.w, save); err != nil {
				t.Fatalf("CheckpointNow: %v", err)
			}
			cancel()
			<-stopped

			s.restart()
			s.wantClosed("after the stop")
		})
	}
}

// Until the next boot the delivered order stays in the world beside the open ones. It is
// closed for everyone who looks at it there: it holds back no stock, does not lapse, and
// is not on the court's list of open orders.
func TestIntegration_DeliveredOrderInTheWorldIsClosed(t *testing.T) {
	for _, c := range handoverCases {
		t.Run(c.name, func(t *testing.T) {
			s := newHandoverShop(t, c)
			s.deliver()
			s.save()
			o := s.w.Orders[1]
			if o == nil || o.State != sim.OrderStateDelivered {
				t.Fatalf("order = %+v, want it in the world, delivered", o)
			}

			// He has made more since. None of them are owed to anyone.
			s.w.Actors[readySeller].Goods.Set("shovel", 2)
			if got := sim.UnreservedStock(s.w.Orders, readySeller, "shovel", 2); got != 2 {
				t.Errorf("free stock = %d of 2", got)
			}
			if owed := sim.ReadyOrderQtyBySeller(s.w.Orders, readySeller); len(owed) != 0 {
				t.Errorf("he still owes %v", owed)
			}
			later := &sim.Order{ID: 2, LedgerID: 2, State: sim.OrderStateReady, Item: "shovel", Qty: 1, BuyerID: handoverFriend,
				SellerID: readySeller, ConsumerIDs: []sim.ActorID{handoverFriend}}
			o.GoodsReadyAt = &o.CreatedAt // it was finished before it was handed over
			if got := sim.StockFreeForOrder(s.w.Orders, later, 2); got != 2 {
				t.Errorf("stock for the next order = %d of 2", got)
			}
			if _, ok := sim.CommissionTakenFor(s.w, readySeller, 1); ok {
				t.Error("it still reads as a commission just taken")
			}

			// Long after its deadline: no refund, no forfeit, no second closing.
			s.mustDo("EvaluateOrderSweep", sim.EvaluateOrderSweep(o.ExpiresAt.Add(48*time.Hour)))
			if o.State != sim.OrderStateDelivered {
				t.Errorf("after its deadline the order is %q", o.State)
			}
			open := s.mustDo("CourtOpenOrdersBetween", sim.CourtOpenOrdersBetween(readyBuyer, readySeller)).(string)
			if !strings.HasPrefix(open, "No order is open") {
				t.Errorf("the court reads: %s", open)
			}
			if _, err := sim.SendOrderMessenger(readySeller, 1, "It is done.", time.Now().UTC()).Fn(s.w); err == nil {
				t.Error("the messenger was sent with an order already handed over")
			}
			s.refused("already delivered")
			s.w.Actors[readySeller].Goods.Set("shovel", 0)
			s.wantPacks("after all of them", true)
		})
	}
}
