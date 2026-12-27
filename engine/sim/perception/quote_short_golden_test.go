package perception

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// quote_short_golden_test.go — LLM-1598: what somebody reads of an offer that his purse does
// not cover, and LLM-1597: of one that only his bed-and-board coins cover.

const (
	shortCarter = sim.ActorID("vstr-90d2918d")
	shortLewis  = sim.ActorID("lewis")
	shortJohn   = sim.ActorID("john")
	shortTavern = sim.StructureID("tavern")
)

func shortKinds() map[sim.ItemKind]*sim.ItemKindDef {
	eases := func(need sim.NeedKey, n int) []sim.ItemSatisfaction {
		return []sim.ItemSatisfaction{{Attribute: need, Immediate: n}}
	}
	return map[sim.ItemKind]*sim.ItemKindDef{
		"stew":        {Name: "stew", DisplayLabelSingular: "bowl of stew", DisplayLabelPlural: "bowls of stew", Satisfies: eases("hunger", 4)},
		"cider":       {Name: "cider", DisplayLabelSingular: "mug of cider", DisplayLabelPlural: "mugs of cider", Satisfies: eases("thirst", 4)},
		"journeycake": {Name: "journeycake", DisplayLabelSingular: "journeycake", DisplayLabelPlural: "journeycakes", Capabilities: []string{"portable"}, Satisfies: eases("hunger", 4)},
		"nail":        {Name: "nail", DisplayLabelSingular: "nail", DisplayLabelPlural: "nails"},
		"firewood":    {Name: "firewood", DisplayLabelSingular: "bundle of firewood", DisplayLabelPlural: "bundles of firewood"},
	}
}

// shortOffer is one offer that John makes, standing or just now made.
type shortOffer struct {
	lines       []sim.QuoteLine
	amount      int
	eatHere     bool
	makeToOrder bool
	justMade    bool
}

// tavernOffersScenario is a buyer in the Tavern with John Ellis, who has made him offers.
func tavernOffersScenario(buyer sim.ActorID, tune func(*sim.ActorSnapshot), offers ...shortOffer) func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		now := 18*60 + 23
		published := time.Date(2026, 12, 26, 23, 23, 0, 0, time.UTC)
		known := map[string]sim.Acquaintance{"John Ellis": {}, "Lewis Walker": {}, "Master Whitcombe the carter": {}}
		carter := &sim.ActorSnapshot{
			Kind: sim.KindNPCShared, DisplayName: "Master Whitcombe the carter", State: sim.StateIdle,
			Needs: map[sim.NeedKey]int{"hunger": 10, "thirst": 8}, Inventory: map[sim.ItemKind]int{},
			VisitorState: &sim.VisitorState{
				Archetype: sim.CarterArchetype, Origin: "Ipswich", Disposition: "wry", Phase: sim.VisitorPhaseLodging,
			},
		}
		lewis := &sim.ActorSnapshot{
			Kind: sim.KindNPCShared, DisplayName: "Lewis Walker", State: sim.StateIdle, HomeStructureID: "cottage",
			Needs: map[sim.NeedKey]int{"hunger": 10}, Inventory: map[sim.ItemKind]int{},
		}
		john := &sim.ActorSnapshot{
			Kind: sim.KindNPCStateful, DisplayName: "John Ellis", Role: "tavernkeeper", State: sim.StateIdle, WorkStructureID: shortTavern,
			Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{"stew": 9, "cider": 9, "journeycake": 9, "nail": 30},
			BusinessownerState: &sim.BusinessownerState{Flavor: "tavernkeeper"},
		}
		actors := map[sim.ActorID]*sim.ActorSnapshot{shortCarter: carter, shortLewis: lewis, shortJohn: john}
		members := map[sim.ActorID]struct{}{}
		for id, a := range actors {
			a.InsideStructureID, a.CurrentHuddleID, a.Acquaintances = shortTavern, "h1", known
			members[id] = struct{}{}
		}
		tune(actors[buyer])
		recipes := map[sim.ItemKind]*sim.ItemRecipe{}
		for _, o := range offers {
			if o.makeToOrder { // he can be asked to make it
				kind := o.lines[0].ItemKind
				recipes[kind] = &sim.ItemRecipe{OutputItem: kind, OutputQty: 1, RateQty: 5, RatePerHours: 1}
				john.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: kind, Source: sim.RestockSourceProduce, Max: 50}}}
			}
		}
		snap := &sim.Snapshot{
			PublishedAt: published, LocalMinuteOfDay: &now, NeedThresholds: sim.NeedThresholds{}, ItemKinds: shortKinds(), Recipes: recipes, Actors: actors,
			Quotes: map[sim.QuoteID]*sim.SceneQuote{}, Scenes: map[sim.SceneID]*sim.Scene{},
			Huddles:    map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", Members: members}},
			Structures: map[sim.StructureID]*sim.Structure{shortTavern: plainStructure(shortTavern, "Tavern")},
			VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
				"tavern": {ID: "tavern", Tags: []string{sim.TagBusiness, sim.VisitorTagTavern}},
			},
		}
		var warrants []sim.WarrantMeta
		for i, o := range offers {
			id := sim.QuoteID(i + 2)
			snap.Quotes[id] = &sim.SceneQuote{
				ID: id, SceneID: "sc1", SellerID: shortJohn, TargetBuyer: buyer, Lines: o.lines, Amount: o.amount, ConsumeNow: o.eatHere,
				MakeToOrder: o.makeToOrder, State: sim.SceneQuoteStateActive, CreatedAt: published.Add(-time.Minute), ExpiresAt: published.Add(10 * time.Minute),
			}
			if o.justMade {
				warrants = append(warrants, sim.WarrantMeta{TriggerActorID: shortJohn, OccurredAt: published, Reason: sim.SceneQuoteTargetedWarrantReason{
					QuoteID: id, SellerID: shortJohn, Lines: o.lines, Amount: o.amount, ConsumeNow: o.eatHere, MakeToOrder: o.makeToOrder,
				}})
			}
		}
		return snap, buyer, warrants
	}
}

// coinsOf sets a traveler's wallet, what is left of his budget, and what of that he keeps for
// bed and board.
func coinsOf(wallet, budget, kept int) func(*sim.ActorSnapshot) {
	return func(a *sim.ActorSnapshot) {
		a.Coins, a.VisitorState.SpendBudget, a.VisitorState.KeptForBoard = wallet, budget, kept
	}
}

func init() {
	supper := shortOffer{lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}, {ItemKind: "cider", Qty: 1}}, amount: 10, eatHere: true}
	supperNow := supper
	supperNow.justMade = true
	nails := shortOffer{lines: []sim.QuoteLine{{ItemKind: "nail", Qty: 10}}, amount: 10}
	stew := shortOffer{lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, amount: 6, eatHere: true}
	cakes := shortOffer{lines: []sim.QuoteLine{{ItemKind: "journeycake", Qty: 2}}, amount: 4}
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "carter_spent_out_offered_supper",
			summary: "LLM-1598: the live scene of 2026-12-26 at the Tavern. Master Whitcombe has spent his buying purse, and a " +
				"10-coin supper stands in his name. Live the line told him to call pay_with_item with amount 10, and he was " +
				"refused twelve times. The golden pins that it says he has not the coin, names no call, and lets it pass: he " +
				"has no goods left to trade.",
			build: tavernOffersScenario(shortCarter, coinsOf(20, 0, 0), supper),
		},
		perceptionScenario{
			name: "carter_spent_out_offered_supper_just_now",
			summary: "LLM-1598: the same supper, offered this minute, with a bundle of firewood in his cart. The warrant line " +
				"says the same as the standing one, and names the way that is open to him: goods in trade.",
			build: tavernOffersScenario(shortCarter, func(a *sim.ActorSnapshot) {
				coinsOf(20, 0, 0)(a)
				a.Inventory["firewood"] = 2
			}, supperNow),
		},
		perceptionScenario{
			name: "visitor_bed_and_board_left_offered_goods_and_food",
			summary: "LLM-1597, LLM-1598: a carter with nothing but 16 coins for bed and board, and three offers before him. The " +
				"nails are not for those coins. The stew is, and its line is the ordinary one. The journeycakes are offered to " +
				"carry off, which those coins do not pay for, and the line says that they do if he has them here himself.",
			build: tavernOffersScenario(shortCarter, coinsOf(36, 16, 16), nails, stew, cakes),
		},
		perceptionScenario{
			name: "visitor_two_coins_short_of_a_supper",
			summary: "LLM-1598: 8 coins kept for bed and board, and a 10-coin supper. He may ask for a part of it with what he " +
				"has, and the call says consume_now true: those coins pay for nothing to carry off. He has goods to trade too, " +
				"so the line gives him two ways and tells him to choose one.",
			build: tavernOffersScenario(shortCarter, func(a *sim.ActorSnapshot) {
				coinsOf(8, 8, 8)(a)
				a.Inventory["firewood"] = 2
			}, supper),
		},
		perceptionScenario{
			name: "villager_two_coins_short_of_an_offer",
			summary: "LLM-1598: the rule holds for villagers. Lewis Walker has 8 coins, and a 10-coin supper stands in his name. " +
				"He reads that he has not the coin for it and that he may ask for a part of it with what he has.",
			build: tavernOffersScenario(shortLewis, func(a *sim.ActorSnapshot) { a.Coins = 8 }, supper),
		},
		perceptionScenario{
			name: "villager_short_of_a_lot_made_to_order",
			summary: "LLM-1598: 40 nails to be made for 12 coins, and Lewis Walker has 8. An order takes a part now and the rest " +
				"later, so the line names the deposit that he can pay. It speaks of no goods: an order is for coin alone.",
			build: tavernOffersScenario(shortLewis, func(a *sim.ActorSnapshot) {
				a.Coins = 8
				a.Inventory["firewood"] = 2
			}, shortOffer{lines: []sim.QuoteLine{{ItemKind: "nail", Qty: 40}}, amount: 12, makeToOrder: true}),
		},
	)
}

var (
	// A call that takes a quote, up to the end of the sentence.
	quoteCallPattern = regexp.MustCompile(`pay_with_item with quote_id (\d+)[^.]*`)
	// Any amount that a line gives for a pay call.
	payAmountPattern = regexp.MustCompile(`(?:pay_with_item|pay_wage)[^.]*?\bamount (?:up to )?(\d+)`)
	depositPattern   = regexp.MustCompile(`\bdeposit (\d+)`)
	amountPattern    = regexp.MustCompile(`\bamount (\d+)`)
)

// TestGoldensNeverAskForCoinsHeCannotSpend — LLM-1598, over the whole matrix: no prompt tells
// its subject to pay an amount that he cannot spend. A named quote is held against what he can
// put into that very purchase, and any other call against what its own terms make it.
func TestGoldensNeverAskForCoinsHeCannotSpend(t *testing.T) {
	quotes, others := 0, 0
	for _, sc := range perceptionScenarios {
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			a := snap.Actors[actorID]
			if a == nil {
				return
			}
			offers := map[sim.QuoteID]*sim.SceneQuote{}
			for id, q := range snap.Quotes {
				offers[id] = q
			}
			for _, w := range warrants {
				if r, ok := w.Reason.(sim.SceneQuoteTargetedWarrantReason); ok {
					offers[r.QuoteID] = &sim.SceneQuote{Lines: r.Lines, Amount: r.Amount, ConsumeNow: r.ConsumeNow, ConsumerIDs: r.ConsumerIDs}
				}
			}
			for _, line := range strings.Split(renderScenario(sc), "\n") {
				for _, m := range payAmountPattern.FindAllStringSubmatch(line, -1) {
					call := m[0]
					if quoteCallPattern.MatchString(call) {
						continue // below
					}
					others++
					// Coins for bed and board pay only for a room, or for food that the call says is to
					// be had here. The amount can stand before that, so read the whole sentence.
					use := sim.CoinForGoods
					sentence := line[strings.Index(line, call):]
					sentence, _, _ = strings.Cut(sentence, ".")
					if strings.Contains(sentence, "consume_now true") || strings.Contains(sentence, "nights_stay") {
						use = sim.CoinForBoard
					}
					if n, _ := strconv.Atoi(m[1]); n > a.SpendableCoins(use) {
						t.Errorf("he can spend %d, and reads: %s", a.SpendableCoins(use), sentence)
					}
				}
				for _, m := range quoteCallPattern.FindAllStringSubmatch(line, -1) {
					call := m[0]
					id, _ := strconv.Atoi(m[1])
					q, amount := offers[sim.QuoteID(id)], amountPattern.FindStringSubmatch(call)
					if q == nil || amount == nil {
						t.Errorf("a take of no known offer, or with no amount: %s", call)
						continue
					}
					quotes++
					due, _ := strconv.Atoi(amount[1])
					if dep := depositPattern.FindStringSubmatch(call); dep != nil {
						due, _ = strconv.Atoi(dep[1])
					}
					eat := q.ConsumeNow || strings.Contains(call, "consume_now true")
					for _, ln := range q.Lines {
						eat = eat || snap.ItemKinds[ln.ItemKind].EatHereOnly()
					}
					if can := a.SpendableCoins(sim.SaleCoinUse(snap.ItemKinds, a.Needs, actorID, q.Lines, eat, q.ConsumerIDs)); due > can {
						t.Errorf("he can put %d into it, and reads: %s", can, call)
					}
				}
			}
		})
	}
	if quotes < 8 || others < 1 {
		t.Fatalf("%d takes and %d other payments read in the matrix: the patterns no longer match the lines", quotes, others)
	}
}

// A counter whose price he cannot pay is not there to be taken.
func TestCounterBeyondThePurse(t *testing.T) {
	const (
		take   = "To take a counter, make a fresh offer at their terms"
		answer = "You can answer with what you do have"
		giveUp = "You have nothing to answer with, so let it go."
	)
	for _, tc := range []struct {
		name    string
		coins   int
		wood    int
		deposit int
		asks    int // bundles of firewood that the counter wants besides, or alone
		price   int
		want    string
	}{
		{"he has it", 9, 0, 0, 0, 9, take},
		{"he has some", 6, 0, 0, 0, 9, answer},
		{"he has goods", 0, 2, 0, 0, 9, answer},
		{"he has nothing", 0, 0, 0, 0, 9, giveUp},
		{"his deposit is what falls due", 6, 0, 5, 0, 9, take},
		{"nor has he the deposit", 4, 0, 5, 0, 9, answer},
		{"goods asked, and he has them", 0, 3, 0, 3, 0, take},
		{"goods asked, and he has too few", 0, 2, 0, 3, 0, answer},
		{"goods asked, and he has nothing", 0, 0, 0, 3, 0, giveUp},
		{"both asked, and he has the coin alone", 9, 0, 0, 3, 9, answer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, buyer, _ := tavernOffersScenario(shortLewis, func(a *sim.ActorSnapshot) {
				a.Coins, a.Inventory["firewood"] = tc.coins, tc.wood
			})()
			snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{7: {
				ID: 7, BuyerID: buyer, SellerID: shortJohn, ItemKind: "nail", Qty: 3, Amount: 6, Deposit: tc.deposit, CounterAmount: tc.price,
				State: sim.PayLedgerStateCountered, SceneID: "sc1", HuddleID: "h1", ResolvedAt: snap.PublishedAt.Add(-time.Minute),
			}}
			if tc.asks > 0 {
				snap.PayLedger[7].CounterPayItems = []sim.ItemKindQty{{Kind: "firewood", Qty: tc.asks}}
			}
			got := combinedPrompt(Render(Build(snap, buyer, nil), DefaultRenderConfig()))
			for _, line := range []string{take, answer, giveUp} {
				if strings.Contains(got, line) != (line == tc.want) {
					t.Errorf("says %q = %t:\n%s", line, line != tc.want, got)
				}
			}
			if strings.Contains(got, "so you cannot take it at that") != (tc.want != take) {
				t.Errorf("the counter itself:\n%s", got)
			}
		})
	}
}

// A trader, and a man without a bed, are told to pay only with what they have.
func TestTradingCuesNameWhatHeHas(t *testing.T) {
	errand := func(e RoundsErrand) string {
		var b strings.Builder
		e.AtShop, e.KeeperName, e.ShopLabel, e.GoodKind, e.GoodLabel = true, "Josiah Thorne", "General Store", "milk", "milk"
		renderRoundsErrand(&b, &e, false)
		return b.String()
	}
	bed := func(m payMeans) string {
		var b strings.Builder
		renderTravelerSeekBed(&b, &TravelerSeekBedView{KeeperName: "John Ellis", InnLabel: "the Tavern", Means: m})
		return b.String()
	}
	visit := func(m payMeans) string {
		var b strings.Builder
		renderErrandVisit(&b, &ErrandVisitView{TraderName: "Tobias Hewes", Sell: true, Means: m})
		return b.String()
	}
	for name, cue := range map[string]func(payMeans) string{
		"a factor":         func(m payMeans) string { return errand(RoundsErrand{Means: m}) },
		"a buyer":          func(m payMeans) string { return errand(RoundsErrand{Buy: true, Means: m}) },
		"a keg's buyer":    func(m payMeans) string { return errand(RoundsErrand{Buy: true, One: true, AskPrice: 40, Means: m}) },
		"a bed":            bed,
		"a factor's visit": visit,
	} {
		if got := cue(payWithCoin); !strings.Contains(got, "coins in amount") {
			t.Errorf("%s, with coin: %s", name, got)
		}
		if got := cue(payWithGoods); strings.Contains(got, "coins in amount") || !strings.Contains(got, "in pay_items") {
			t.Errorf("%s, with goods only: %s", name, got)
		}
		if got := cue(payWithNothing); strings.Contains(got, "pay_with_item") {
			t.Errorf("%s, with nothing: %s", name, got)
		}
	}
}

// The deposit that the line names is one that the take accepts, and it is named only while the
// goods are still to be made. A villager with 8 coins, and a lot of 2 nails for 12.
func TestDepositInTheOfferLineIsHonored(t *testing.T) {
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(shortKinds())
	handles.Recipes.Seed(map[sim.ItemKind]*sim.ItemRecipe{"nail": {OutputItem: "nail", OutputQty: 1, RateQty: 5, RatePerHours: 1}})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		shortLewis: {ID: shortLewis, DisplayName: "Lewis Walker", Kind: sim.KindNPCShared, State: sim.StateIdle, Coins: 8,
			CurrentHuddleID: "h1", RecentActions: sim.NewRingBuffer[sim.Action](4)},
		shortJohn: {ID: shortJohn, DisplayName: "John Ellis", Kind: sim.KindNPCStateful, State: sim.StateIdle, CurrentHuddleID: "h1",
			RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "nail", Source: sim.RestockSourceProduce, Max: 50}}},
			RecentActions: sim.NewRingBuffer[sim.Action](4)},
	})
	w, err := sim.LoadWorld(t.Context(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	at := time.Now().UTC()
	set := func(fn func(*sim.World)) {
		t.Helper()
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { fn(world); return nil, nil }}); err != nil {
			t.Fatal(err)
		}
	}
	set(func(world *sim.World) {
		world.Huddles["h1"] = &sim.Huddle{ID: "h1", StartedAt: at, Members: map[sim.ActorID]struct{}{shortLewis: {}, shortJohn: {}}}
		world.Scenes["sc1"] = &sim.Scene{ID: "sc1", OriginAt: at, Bound: sim.NewUnboundedBound(), Huddles: map[sim.HuddleID]struct{}{"h1": {}}}
	})
	res, err := w.Send(sim.SceneQuoteCreate(shortJohn, []sim.QuoteLineInput{{ItemName: "nail", Qty: 2}}, 12, false, "Lewis Walker", nil, at))
	if err != nil {
		t.Fatalf("SceneQuoteCreate: %v", err)
	}
	id := res.(sim.SceneQuoteCreateResult).QuoteID
	line := func() string {
		snap := w.Published()
		for _, l := range strings.Split(combinedPrompt(Render(Build(snap, shortLewis, nil), DefaultRenderConfig())), "\n") {
			if strings.Contains(l, "(quote_id ") {
				return l
			}
		}
		return ""
	}
	set(func(world *sim.World) { world.Actors[shortJohn].Inventory = map[sim.ItemKind]int{"nail": 2} })
	if got := line(); got == "" || strings.Contains(got, "deposit") {
		t.Errorf("he holds both nails, so they are handed over at once: %q", got)
	}
	set(func(world *sim.World) { delete(world.Actors[shortJohn].Inventory, "nail") })
	got := line()
	m := depositPattern.FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("nothing is made yet, and the line names no deposit: %q", got)
	}
	deposit, _ := strconv.Atoi(m[1])
	if _, err := w.Send(sim.PayWithItem(shortLewis, "John Ellis", "nail", 2, 12, false, nil, nil, id, 0, "", at, sim.PayWithItemOpts{Deposit: deposit})); err != nil {
		t.Fatalf("the deposit of %d that he read: %v", deposit, err)
	}
	set(func(world *sim.World) {
		if got := world.Actors[shortLewis].Coins; got != 8-deposit {
			t.Errorf("he has %d coins left, want %d: the deposit is all that is taken now", got, 8-deposit)
		}
		if len(world.Orders) != 1 {
			t.Fatalf("%d orders, want his one", len(world.Orders))
		}
		for _, o := range world.Orders {
			if due := sim.OrderBalanceDue(o); due != 12-deposit {
				t.Errorf("%d still due on the order, want %d", due, 12-deposit)
			}
		}
	})
}
