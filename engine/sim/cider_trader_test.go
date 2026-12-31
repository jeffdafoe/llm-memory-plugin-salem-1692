package sim_test

import (
	"math/rand"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cider_trader_test.go — LLM-1561, the cider mill's out-of-town trader: he comes on his own
// days, buys one keg, and offers his apples after it, in the months without apples only.

// seedCiderMill is the mill with Reuben at work in it: kegs to sell, room for apples.
func (vw *visitorWorld) seedCiderMill(t *testing.T) {
	t.Helper()
	vw.seedTavern(t)
	vw.handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"cider_mill": {ID: "cider_mill", AssetID: "tavern-asset", Pos: sim.WorldPos{X: 480, Y: 480}, EntryPolicy: sim.EntryPolicyOpen,
			OwnerActorID: "reuben", Tags: []string{sim.TagBusiness, sim.TagCiderMill}},
	})
	vw.handles.Structures.Seed(map[sim.StructureID]*sim.Structure{"cider_mill": {ID: "cider_mill", DisplayName: "Cider Mill"}})
	vw.handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"reuben": {
			ID: "reuben", DisplayName: "Reuben Winslade", Kind: sim.KindNPCStateful, State: sim.StateIdle,
			WorkStructureID: "cider_mill", InsideStructureID: "cider_mill", Pos: sim.WorldPos{X: 480, Y: 480}.Tile(),
			Needs: map[sim.NeedKey]int{}, Coins: 40,
			Goods:              sim.GoodsOf(map[sim.ItemKind]int{"cider_keg": 30, "cider": 12, "apples": 4}),
			BusinessownerState: &sim.BusinessownerState{Flavor: "reserved"},
			RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
				{Item: "cider", Source: sim.RestockSourceProduce, Max: 30},
				{Item: "cider_keg", Source: sim.RestockSourceProduce, Max: 45},
				{Item: "apples", Source: sim.RestockSourceBuy, Max: 40},
			}},
		},
		"prudence": {
			ID: "prudence", DisplayName: "Prudence Ward", Kind: sim.KindNPCStateful, State: sim.StateIdle,
			WorkStructureID: "tavern", Needs: map[sim.NeedKey]int{},
			RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "apples", Source: sim.RestockSourceForage, Max: 40}}},
		},
	})
	vw.handles.Recipes.Seed(map[sim.ItemKind]*sim.ItemRecipe{
		"cider":     {OutputItem: "cider", OutputQty: 20, RateQty: 40, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3, Inputs: []sim.RecipeInput{{Item: "cider_keg", Qty: 1}}},
		"cider_keg": {OutputItem: "cider_keg", OutputQty: 1, RateQty: 1, RatePerHours: 4, WholesalePrice: 36, RetailPrice: 44, Inputs: []sim.RecipeInput{{Item: "apples", Qty: 10}}},
	})
	vw.handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"cider":     {Name: "cider", DisplayLabel: "Cider", Capabilities: []string{"portable"}},
		"cider_keg": {Name: "cider_keg", DisplayLabel: "Keg of cider", DisplayLabelSingular: "keg of cider", DisplayLabelPlural: "kegs of cider", Capabilities: []string{"portable"}},
		"apples":    {Name: "apples", DisplayLabel: "Apples", DisplayLabelSingular: "apple", DisplayLabelPlural: "apples", Capabilities: []string{"portable"}},
	})
}

func ciderTraderWorld(t *testing.T, change func(*sim.World)) (*sim.World, func(time.Time) sim.VisitorCascadeTelemetry, func(func(*sim.World))) {
	t.Helper()
	vw := newVisitorWorld()
	vw.seedCiderMill(t)
	w, cancel := vw.load(t)
	t.Cleanup(cancel)
	in := func(fn func(*sim.World)) {
		t.Helper()
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { fn(world); return nil, nil }}); err != nil {
			t.Fatal(err)
		}
	}
	in(func(world *sim.World) {
		rollsOff(world)
		world.Settings.CiderTraderDays = 7
		world.Settings.ShortagePeddlerDays = 3
		world.Settings.ShortagePeddlerBatches = 1 // no matter to him
		world.Settings.VillageMonthOverride = 1
		world.Settings.WinterRegrowFactors, _ = sim.ParseWinterRegrowFactors(sim.DefaultWinterRegrowFactors)
		world.Environment.MarketPrices = map[sim.ItemKind]sim.MarketPrice{sim.CiderKeg: {Price: 40}}
		if change != nil {
			change(world)
		}
	})
	tick := func(at time.Time) sim.VisitorCascadeTelemetry {
		t.Helper()
		res, err := w.Send(sim.TickVisitorCascade(sim.VisitorTickInputs{Now: at, Rand: rand.New(rand.NewSource(42))}))
		if err != nil {
			t.Fatal(err)
		}
		return res.(sim.VisitorCascadeTelemetry)
	}
	return w, tick, in
}

func theTrader(t *testing.T, w *sim.World) *sim.Actor {
	t.Helper()
	for _, a := range w.Actors {
		if a.VisitorState != nil {
			return a
		}
	}
	t.Fatal("no traveller in the village")
	return nil
}

// He arrives with apples and the price of a keg, buys the keg, and only then has his
// apples to offer. Those sold, he is done, and he does not come again for a week.
func TestTheCiderTrader(t *testing.T) {
	now := visitorSpawnDaytime
	_, tick, in := ciderTraderWorld(t, func(w *sim.World) {
		// Reuben has stood without apples for days: the trader's load is the answer.
		w.Environment.InputShortages = []sim.InputShortage{{KeeperID: "reuben", Item: "apples", Days: 1, LastSeenAt: now.Add(-16 * time.Hour)}}
	})
	if tm := tick(now); tm.Spawned != 1 || tm.SpawnedTrader != 1 || tm.SpawnedPeddler != 0 || tm.SpawnedCarter != 0 {
		t.Fatalf("spawned %+v, want the trader alone", tm)
	}
	in(func(w *sim.World) {
		a := theTrader(t, w)
		tr := a.VisitorState.Trade
		if tr == nil || tr.Direction != sim.TradeDirectionBuy || tr.Good != sim.CiderKeg || tr.Counterparty != "cider_mill" || tr.Keeper != "reuben" {
			t.Fatalf("errand %+v, want a keg from Reuben at the mill", tr)
		}
		if th := tr.Then; th == nil || !th.Peddler || th.Good != "apples" || th.Keeper != "reuben" || th.ShipmentQty != 20 {
			t.Fatalf("and then %+v, want 20 apples for Reuben", tr.Then)
		}
		if a.Goods.Count("apples") != 20 || a.Goods.Count(sim.CiderKeg) != 0 || a.Coins != 70 || a.VisitorState.SpendBudget != 70 {
			t.Errorf("he has %v and %d coins to spend of %d", a.Goods.Counts(), a.VisitorState.SpendBudget, a.Coins)
		}
		if a.VisitorState.Archetype != "cider-buyer" {
			t.Errorf("he is called a %q", a.VisitorState.Archetype)
		}
		if !w.Environment.LastCiderTraderAt.Equal(now) || !w.Environment.InputShortages[0].LastPeddlerAt.Equal(now) {
			t.Errorf("not marked as come: %v, %+v", w.Environment.LastCiderTraderAt, w.Environment.InputShortages)
		}
	})

	tick(now.Add(time.Minute))
	in(func(w *sim.World) {
		if tr := theTrader(t, w).VisitorState.Trade; tr.Good != sim.CiderKeg || tr.Settled {
			t.Errorf("without a keg he is at %+v", tr)
		}
		a := theTrader(t, w)
		a.Goods.Add(sim.CiderKeg, 1) // Reuben has sold him one
		a.Goods.Set("apples", 18)    // and has had two apples off him already
	})
	tick(now.Add(2 * time.Minute))
	in(func(w *sim.World) {
		tr := theTrader(t, w).VisitorState.Trade
		if tr.Direction != sim.TradeDirectionSell || !tr.Peddler || tr.Good != "apples" || tr.Keeper != "reuben" || tr.ShipmentQty != 18 || tr.Settled || tr.Then != nil {
			t.Fatalf("with his keg he is at %+v, want 18 apples to offer", tr)
		}
		tr.Delivered = 18
	})
	tick(now.Add(3 * time.Minute))
	in(func(w *sim.World) {
		a := theTrader(t, w)
		if !a.VisitorState.Trade.Settled {
			t.Error("his apples are sold and he is not done")
		}
		delete(w.Actors, a.ID) // he has gone home
	})
	if tm := tick(now.Add(6 * 24 * time.Hour)); tm.Spawned != 0 {
		t.Errorf("he came again after six days")
	}
	if tm := tick(now.Add(7 * 24 * time.Hour)); tm.SpawnedTrader != 1 {
		t.Errorf("he did not come after a week: %s", tm.SpawnSkipReason)
	}
}

// When he brings apples, and when he does not come at all.
func TestTheCiderTraderComesOrNot(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*sim.World)
		comes  bool
		apples int
	}{
		{"winter, and Prudence has some left", func(w *sim.World) { w.Actors["prudence"].Goods.Set("apples", 3) }, true, 0},
		{"harvest, and Prudence has just sold out", func(w *sim.World) { w.Settings.VillageMonthOverride = 10 }, true, 0},
		{"spring", func(w *sim.World) { w.Settings.VillageMonthOverride = 4 }, true, 0},
		{"the end of winter", func(w *sim.World) { w.Settings.VillageMonthOverride = 3 }, true, 20},
		{"a village whose trees bear in winter", func(w *sim.World) { w.Settings.WinterRegrowFactors = map[sim.ItemKind]int{"apples": 50} }, true, 0},
		{"no room for a batch", func(w *sim.World) { w.Actors["reuben"].Goods.Set("apples", 31) }, true, 0},
		{"room for a batch and a half", func(w *sim.World) { w.Actors["reuben"].Goods.Set("apples", 25) }, true, 15},
		{"no keg to sell", func(w *sim.World) { w.Actors["reuben"].Goods.Set(sim.CiderKeg, 0) }, false, 0},
		{"the keeper is out", func(w *sim.World) { w.Actors["reuben"].InsideStructureID = "" }, false, 0},
		{"the keeper is asleep", func(w *sim.World) { w.Actors["reuben"].State = sim.StateSleeping }, false, 0},
		{"turned off", func(w *sim.World) { w.Settings.CiderTraderDays = 0 }, false, 0},
		{"no market price: the catalog's", func(w *sim.World) { w.Environment.MarketPrices = nil }, true, 20},
		{"no mill in this village", func(w *sim.World) { delete(w.Actors, "reuben") }, false, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, tick, in := ciderTraderWorld(t, c.change)
			tm := tick(visitorSpawnDaytime)
			if (tm.SpawnedTrader == 1) != c.comes {
				t.Fatalf("came: %v, want %v (%s)", tm.SpawnedTrader == 1, c.comes, tm.SpawnSkipReason)
			}
			in(func(w *sim.World) {
				if !c.comes {
					if !w.Environment.LastCiderTraderAt.IsZero() {
						t.Error("marked as come")
					}
					return
				}
				a := theTrader(t, w)
				if a.Goods.Count("apples") != c.apples || (a.VisitorState.Trade.Then != nil) != (c.apples > 0) {
					t.Errorf("he brings %d apples and then does %+v, want %d", a.Goods.Count("apples"), a.VisitorState.Trade.Then, c.apples)
				}
			})
		})
	}
}

// All his apples are gone before he has the keg: the keg is the end of it.
func TestTheCiderTraderWithNoApplesLeft(t *testing.T) {
	now := visitorSpawnDaytime
	_, tick, in := ciderTraderWorld(t, nil)
	tick(now)
	in(func(w *sim.World) {
		a := theTrader(t, w)
		a.Goods = sim.GoodsOf(map[sim.ItemKind]int{sim.CiderKeg: 1})
	})
	tick(now.Add(time.Minute))
	in(func(w *sim.World) {
		if tr := theTrader(t, w).VisitorState.Trade; !tr.Settled || tr.Good != sim.CiderKeg || tr.Then != nil {
			t.Errorf("he is at %+v, want done", tr)
		}
	})
}

// One traveller a minute: a peddler with goods that a keeper has stood without comes first,
// and a carter who is after leftovers waits, and lends the trader nothing of his purse.
func TestTheCiderTraderAndTheOthers(t *testing.T) {
	now := visitorSpawnDaytime
	_, tick, in := ciderTraderWorld(t, func(w *sim.World) {
		w.Environment.InputShortages = []sim.InputShortage{{KeeperID: "reuben", Item: "apples", Days: 3, LastSeenAt: now.Add(-16 * time.Hour)}}
	})
	if tm := tick(now); tm.SpawnedPeddler != 1 || tm.SpawnedTrader != 0 {
		t.Errorf("with a peddler due: %+v", tm)
	}
	in(func(w *sim.World) {
		if !w.Environment.LastCiderTraderAt.IsZero() {
			t.Error("the trader is marked as come")
		}
	})

	leftovers := func(w *sim.World) {
		w.Settings.VisitorCoinBandHighPerVillager = 1000
		w.ItemKinds["iron"] = &sim.ItemKindDef{Name: "iron", DisplayLabel: "Iron", Capabilities: []string{"portable"}}
		w.Recipes["iron"] = &sim.ItemRecipe{OutputItem: "iron", OutputQty: 1, WholesalePrice: 3, RetailPrice: 5}
		p := w.Actors["prudence"]
		p.BusinessownerState = &sim.BusinessownerState{Flavor: "reserved"}
		p.InsideStructureID = "tavern"
		p.Goods.Set("iron", 40)
	}
	_, tick, _ = ciderTraderWorld(t, func(w *sim.World) { leftovers(w); w.Settings.CiderTraderDays = 0 })
	if tm := tick(now); tm.SpawnedCarter != 1 {
		t.Fatalf("no carter comes for the leftovers, so this shows nothing: %+v", tm)
	}
	_, tick, in = ciderTraderWorld(t, leftovers)
	if tm := tick(now); tm.SpawnedTrader != 1 || tm.SpawnedCarter != 0 {
		t.Errorf("with a carter planned: %+v", tm)
	}
	in(func(w *sim.World) {
		if a := theTrader(t, w); a.Coins != 70 || !w.Environment.LastCarterAt.IsZero() {
			t.Errorf("he has %d coins, want his own 70; a carter last came %v", a.Coins, w.Environment.LastCarterAt)
		}
	})
}

// The whole deal through the real buying and selling: coin for the keg, then coin for the
// apples, and Reuben is the richer.
func TestTheCiderTradersDeal(t *testing.T) {
	const asa = "Asa Larkin the cider-buyer"
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "asa", displayName: asa, kind: sim.KindNPCShared, huddleID: "h1", coins: 70, inventory: map[sim.ItemKind]int{"apples": 20}},
		{id: "reuben", displayName: "Reuben Winslade", kind: sim.KindNPCStateful, huddleID: "h1", coins: 40, inventory: map[sim.ItemKind]int{sim.CiderKeg: 30, "apples": 4}},
	})
	defer stop()
	at := time.Now().UTC()
	apples := &sim.TradeErrand{Direction: sim.TradeDirectionSell, Good: "apples", Counterparty: "mill", Keeper: "reuben", Peddler: true, ShipmentQty: 20}
	mustSend(t, w, func(world *sim.World) {
		if world.VillageObjects == nil {
			world.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{}
		}
		for kind, label := range map[sim.ItemKind]string{sim.CiderKeg: "Keg of cider", "apples": "Apples"} {
			world.ItemKinds[kind] = &sim.ItemKindDef{Name: kind, DisplayLabel: label, Capabilities: []string{"portable"}}
		}
		world.VillageObjects["mill"] = &sim.VillageObject{ID: "mill", OwnerActorID: "reuben", Tags: []string{sim.TagBusiness, sim.TagCiderMill}}
		world.Actors["reuben"].WorkStructureID = "mill"
		world.Actors["reuben"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: sim.CiderKeg, Source: sim.RestockSourceProduce, Max: 45}, {Item: "apples", Source: sim.RestockSourceBuy, Max: 40}}}
		world.Actors["asa"].VisitorState = &sim.VisitorState{
			Phase: sim.VisitorPhaseMakingRounds, SpendBudget: 70, ExpiresAt: at.Add(12 * time.Hour),
			Trade: &sim.TradeErrand{Direction: sim.TradeDirectionBuy, Good: sim.CiderKeg, Counterparty: "mill", Keeper: "reuben", Then: apples},
		}
	})
	deal := func(buyer sim.ActorID, seller sim.ActorID, sellerName string, item string, qty, coins int) {
		t.Helper()
		res, err := w.Send(sim.PayWithItem(buyer, sellerName, item, qty, coins, false, nil, nil, 0, 0, "", at))
		if err != nil {
			t.Fatalf("%s wants %d %s: %v", buyer, qty, item, err)
		}
		if _, err := w.Send(sim.AcceptPay(seller, res.(sim.PayWithItemResult).LedgerID, at)); err != nil {
			t.Fatalf("%s sells %s: %v", seller, item, err)
		}
		if _, err := w.Send(sim.TickVisitorCascade(sim.VisitorTickInputs{Now: at, Rand: rand.New(rand.NewSource(1))})); err != nil {
			t.Fatal(err)
		}
	}
	deal("asa", "reuben", "Reuben Winslade", "cider_keg", 1, 40)
	mustSend(t, w, func(world *sim.World) {
		a, r := world.Actors["asa"], world.Actors["reuben"]
		if a.Goods.Count(sim.CiderKeg) != 1 || a.Coins != 30 || r.Coins != 80 || r.Goods.Count(sim.CiderKeg) != 29 {
			t.Errorf("after the keg: he has %v and %d coins, Reuben %v and %d", a.Goods.Counts(), a.Coins, r.Goods.Counts(), r.Coins)
		}
		if tr := a.VisitorState.Trade; tr.Good != "apples" || !tr.Peddler || tr.Settled || tr.ShipmentQty != 20 {
			t.Errorf("after the keg he is at %+v, want his 20 apples", tr)
		}
	})
	// A second keg is past his purse.
	if _, err := w.Send(sim.PayWithItem("asa", "Reuben Winslade", "cider_keg", 1, 40, false, nil, nil, 0, 0, "", at)); err == nil {
		t.Error("he can pay for a second keg")
	}
	deal("reuben", "asa", asa, "apples", 20, 24)
	mustSend(t, w, func(world *sim.World) {
		a, r := world.Actors["asa"], world.Actors["reuben"]
		if r.Goods.Count("apples") != 24 || r.Coins != 56 || a.Goods.Count("apples") != 0 {
			t.Errorf("after the apples: Reuben has %v and %d coins, the trader %v", r.Goods.Counts(), r.Coins, a.Goods.Counts())
		}
		if tr := a.VisitorState.Trade; !tr.Settled || tr.Delivered != 20 {
			t.Errorf("he is at %+v, want done", tr)
		}
	})
}
