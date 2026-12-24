package perception

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// carter_golden_test.go — golden scenarios for the carter (sim/carter.go), the
// inside-supply visitor: a route of legs through the village, buying residue
// from its holders for coin and selling it to keepers who hold a line for it.
// A buy leg is mechanical — the engine settles it as he stands with the holder,
// so both cues only say what is happening; a sell leg is the peddler's offer
// with the goods' provenance and his ask spelled out.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "carter_at_holder",
			summary: "Carter: on a BUY leg, standing at Ellis Farm with Elizabeth Ellis, whose 25 wheat he has come for. " +
				"'## Your rounds' tells him the bargain settles itself — no haggling, no tool — and his commerce tools are withheld.",
			build: carterAtHolderScenario,
		},
		perceptionScenario{
			name: "holder_views_carter",
			summary: "Carter: Elizabeth Ellis's own view with the carter co-present on his buy leg. '## A trader's come to deal' " +
				"says he has come for the wheat she has no trade for and counts out the coin himself — nothing for her to do.",
			build: holderViewsCarterScenario,
		},
		perceptionScenario{
			name: "holder_views_carter_with_customer",
			summary: "Carter: Elizabeth Ellis at her post with the carter on his buy leg AND a weaver come to buy. " +
				"'## Custom at hand' names the weaver only — the carter's buy settles itself, so he is not custom to pitch (LLM-1049).",
			build: holderViewsCarterWithCustomerScenario,
		},
		perceptionScenario{
			name: "carter_at_keepers_shop",
			summary: "Carter: on a SELL leg at the Mill with Joseph Scott, carrying the 25 wheat off Elizabeth Ellis's shelves. " +
				"'## Your rounds' steers him to make the offer with sell (item, qty, his ask in amount, target_buyer).",
			build: carterAtKeepersShopScenario,
		},
		perceptionScenario{
			name: "keeper_views_carter",
			summary: "Carter: Joseph Scott's own view with the carter co-present on his sell leg. '## A trader's come to deal' " +
				"names the wheat, whose shelves it came off, what he makes with it, lists the lot, and hands him pay_with_item.",
			build: keeperViewsCarterScenario,
		},
		perceptionScenario{
			name: "carter_back_at_keeper_with_goods",
			summary: "Carter: back at the Mill minutes after trading and talking with Joseph Scott there, a fresh lot for him in the pack. " +
				"The contact brake ('little left unsaid') stays silent for the keeper he still carries goods for, so nothing argues with 'Offer it'.",
			build: carterBackAtKeeperScenario,
		},
	)
}

const (
	carterScenarioFarm   = sim.StructureID("farm")
	carterScenarioMill   = sim.StructureID("mill")
	carterScenarioHuddle = sim.HuddleID("h1")
	carterID             = sim.ActorID("vstr-0000cart")
	carterHolderID       = sim.ActorID("liz")
	carterKeeperID       = sim.ActorID("joseph")
)

func carterLegs(buyDone bool) []sim.CarterLeg {
	return []sim.CarterLeg{
		{Buy: true, Good: "wheat", Qty: 25, Counterparty: carterScenarioFarm, Keeper: carterHolderID, Unit: 1, Done: buyDone},
		{Good: "wheat", Qty: 25, Counterparty: carterScenarioMill, Keeper: carterKeeperID, Unit: 1},
	}
}

// carterActor is the carter on his buy leg (at the farm, empty-packed) or his
// sell leg (at the mill, carrying the wheat), the current leg projected onto
// the errand the way sim.projectCarterLeg does.
func carterActor(selling bool) *sim.ActorSnapshot {
	trade := &sim.TradeErrand{Direction: sim.TradeDirectionSell, Carter: true, Legs: carterLegs(selling),
		Good: "wheat", Counterparty: carterScenarioFarm, Keeper: carterHolderID}
	inside := carterScenarioFarm
	pos := sim.VillageTile{X: -50, Y: -102}.Grid()
	coins := 45
	inventory := map[sim.ItemKind]int{}
	if selling {
		trade.Counterparty, trade.Keeper, trade.ShipmentQty = carterScenarioMill, carterKeeperID, 25
		inside = carterScenarioMill
		pos = sim.VillageTile{X: -30, Y: -82}.Grid()
		coins = 20
		inventory = map[sim.ItemKind]int{"wheat": 25}
	}
	return &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Asa Larkin the carter",
		State:             sim.StateIdle,
		Pos:               pos,
		InsideStructureID: inside,
		CurrentHuddleID:   carterScenarioHuddle,
		Coins:             coins,
		Inventory:         inventory,
		Needs:             map[sim.NeedKey]int{},
		VisitorState: &sim.VisitorState{
			SpendBudget: 45,
			Archetype:   sim.CarterArchetype,
			Origin:      "Ipswich",
			Disposition: "plainspoken",
			Phase:       sim.VisitorPhaseMakingRounds,
			Trade:       trade,
		},
	}
}

func carterHolder(withWheat bool) *sim.ActorSnapshot {
	inventory := map[sim.ItemKind]int{"milk": 2, "cheese": 3}
	if withWheat {
		inventory["wheat"] = 25
	}
	return &sim.ActorSnapshot{
		Kind:               sim.KindNPCShared,
		DisplayName:        "Elizabeth Ellis",
		Role:               "dairykeeper",
		State:              sim.StateIdle,
		Pos:                sim.VillageTile{X: -49, Y: -102}.Grid(),
		WorkStructureID:    carterScenarioFarm,
		InsideStructureID:  carterScenarioFarm,
		HomeStructureID:    carterScenarioFarm,
		CurrentHuddleID:    carterScenarioHuddle,
		Coins:              1,
		Inventory:          inventory,
		Needs:              map[sim.NeedKey]int{},
		BusinessownerState: &sim.BusinessownerState{Flavor: "dairykeeper"},
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "milk", Source: sim.RestockSourceProduce, Max: 30},
			{Item: "cheese", Source: sim.RestockSourceProduce, Max: 15},
		}},
	}
}

func carterKeeper() *sim.ActorSnapshot {
	return &sim.ActorSnapshot{
		Kind:               sim.KindNPCShared,
		DisplayName:        "Joseph Scott",
		Role:               "miller",
		State:              sim.StateIdle,
		Pos:                sim.VillageTile{X: -29, Y: -82}.Grid(),
		WorkStructureID:    carterScenarioMill,
		InsideStructureID:  carterScenarioMill,
		HomeStructureID:    carterScenarioMill,
		CurrentHuddleID:    carterScenarioHuddle,
		Coins:              700,
		Inventory:          map[sim.ItemKind]int{"wheat": 3, "flour": 10},
		Needs:              map[sim.NeedKey]int{},
		BusinessownerState: &sim.BusinessownerState{Flavor: "miller"},
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "flour", Source: sim.RestockSourceProduce, Max: 20},
			{Item: "wheat", Source: sim.RestockSourceBuy, Max: 50},
		}},
	}
}

func carterSnapshot(selling bool) *sim.Snapshot {
	now := 960 // 16:00, the afternoon he arrives in
	actors := map[sim.ActorID]*sim.ActorSnapshot{
		carterID:       carterActor(selling),
		carterHolderID: carterHolder(!selling),
		carterKeeperID: carterKeeper(),
	}
	members := map[sim.ActorID]struct{}{carterID: {}, carterHolderID: {}}
	if selling {
		members = map[sim.ActorID]struct{}{carterID: {}, carterKeeperID: {}}
	}
	return &sim.Snapshot{
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           actors,
		Structures: map[sim.StructureID]*sim.Structure{
			carterScenarioFarm: plainStructure(carterScenarioFarm, "Ellis Farm"),
			carterScenarioMill: plainStructure(carterScenarioMill, "Mill"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			sim.VillageObjectID(carterScenarioFarm): {ID: sim.VillageObjectID(carterScenarioFarm), Pos: sim.WorldPos{X: 160, Y: 160},
				Tags: []string{sim.TagBusiness, "farm", "wholesaler"}, OwnerActorID: carterHolderID},
			sim.VillageObjectID(carterScenarioMill): {ID: sim.VillageObjectID(carterScenarioMill), Pos: sim.WorldPos{X: 480, Y: 480},
				Tags: []string{sim.TagBusiness, "wholesaler"}, OwnerActorID: carterKeeperID},
		},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			carterScenarioHuddle: {ID: carterScenarioHuddle, Members: members},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"flour": {OutputItem: "flour", OutputQty: 5, RateQty: 4, RatePerHours: 1, WholesalePrice: 3, RetailPrice: 4,
				Inputs: []sim.RecipeInput{{Item: "wheat", Qty: 5}}},
			"wheat":  {OutputItem: "wheat", OutputQty: 1, RateQty: 3, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
			"milk":   {OutputItem: "milk", OutputQty: 4, RateQty: 4, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
			"cheese": {OutputItem: "cheese", OutputQty: 1, RateQty: 2, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 4, Inputs: []sim.RecipeInput{{Item: "milk", Qty: 3}}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"wheat":  {Name: "wheat", DisplayLabel: "Wheat", DisplayLabelSingular: "sheaf of wheat", DisplayLabelPlural: "sheaves of wheat", Capabilities: []string{"portable"}},
			"flour":  {Name: "flour", DisplayLabel: "Flour", DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour", Capabilities: []string{"portable"}},
			"milk":   {Name: "milk", DisplayLabel: "Milk", Capabilities: []string{"portable"}},
			"cheese": {Name: "cheese", DisplayLabel: "Cheese", DisplayLabelSingular: "wheel of cheese", DisplayLabelPlural: "wheels of cheese", Capabilities: []string{"portable"}, Category: sim.ItemCategoryFood},
		},
	}
}

func carterAtHolderScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return carterSnapshot(false), carterID, nil
}

func holderViewsCarterScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return carterSnapshot(false), carterHolderID, nil
}

const carterCustomerID = sim.ActorID("hannah")

// holderViewsCarterWithCustomerScenario is the live LLM-1049 situation with a
// second party in the room: the carter on his buy leg at the holder's post, and
// a villager who could be custom. Live (2026-11-29) the holder's prompt listed
// the carter in "## Custom at hand" beside "nothing for you to do", and she
// called sell to him five times. With a real customer present the section still
// renders, so the golden shows the carter dropped from it rather than the whole
// section going quiet.
func holderViewsCarterWithCustomerScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := carterSnapshot(false)
	snap.Actors[carterCustomerID] = &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Hannah Pratt",
		Role:              "weaver",
		State:             sim.StateIdle,
		Pos:               sim.VillageTile{X: -48, Y: -102}.Grid(),
		InsideStructureID: carterScenarioFarm,
		CurrentHuddleID:   carterScenarioHuddle,
		Coins:             30,
		Inventory:         map[sim.ItemKind]int{},
		Needs:             map[sim.NeedKey]int{},
	}
	snap.Huddles[carterScenarioHuddle].Members[carterCustomerID] = struct{}{}
	return snap, carterHolderID, nil
}

func carterAtKeepersShopScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return carterSnapshot(true), carterID, nil
}

func keeperViewsCarterScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return carterSnapshot(true), carterKeeperID, nil
}

// TestCarterCuesCarryTheHandoff pins the load-bearing tokens beneath the goldens:
// on the buy leg neither side is handed a tool (the engine settles it); on the
// sell leg the carter is told to make the offer with sell against the keeper by
// name, with his ask and the exact catalog kind, and the keeper is told whose
// shelves the goods came off, what they are for, and handed pay_with_item
// against the carter by name.
func TestCarterCuesCarryTheHandoff(t *testing.T) {
	buying := renderScenario(perceptionScenario{build: carterAtHolderScenario})
	// The rate is the leg's own (1 coin), the one the settle pays (LLM-1049), so
	// he cannot agree aloud to the holder's higher ask.
	for _, want := range []string{"come for the wheat they've no trade for — up to 25 of it, at a coin apiece, 25 coins for the full lot", "at that rate and no other", "no haggling wanted"} {
		if !strings.Contains(buying, want) {
			t.Errorf("carter's buy-leg rounds cue lacks %q:\n%s", want, buying)
		}
	}
	for _, never := range []string{"call sell", "pay_with_item"} {
		if strings.Contains(buying, never) {
			t.Errorf("carter's buy-leg rounds cue hands him a tool (%q) — the engine settles the buy:\n%s", never, buying)
		}
	}
	holder := renderScenario(perceptionScenario{build: holderViewsCarterScenario})
	for _, want := range []string{"Asa Larkin the carter, a carter out of Ipswich, has come for the wheat you've no trade for — up to 25 of it, at a coin apiece, 25 coins for the full lot", "that lot needs nothing from you"} {
		if !strings.Contains(holder, want) {
			t.Errorf("holder's cue lacks %q:\n%s", want, holder)
		}
	}
	// The carter is her only company, so with him not custom the sell cue is
	// gone entirely: nothing in her prompt argues with "that lot needs nothing
	// from you".
	if strings.Contains(holder, "## Custom at hand") {
		t.Errorf("holder's prompt cues her to sell to the carter on his buy leg (LLM-1049):\n%s", holder)
	}
	withCustomer := renderScenario(perceptionScenario{build: holderViewsCarterWithCustomerScenario})
	if !strings.Contains(withCustomer, "## Custom at hand\nthe weaver is here with you.") {
		t.Errorf("holder's custom cue should name the weaver alone:\n%s", withCustomer)
	}
	selling := renderScenario(perceptionScenario{build: carterAtKeepersShopScenario})
	for _, want := range []string{
		"You're with Joseph Scott at Mill", "off Elizabeth Ellis's shelves",
		`call sell with item "wheat", qty 25, about 50 coin for the lot in amount`, `target_buyer "Joseph Scott"`,
	} {
		if !strings.Contains(selling, want) {
			t.Errorf("carter's sell-leg rounds cue lacks %q:\n%s", want, selling)
		}
	}
	keeper := renderScenario(perceptionScenario{build: keeperViewsCarterScenario})
	for _, want := range []string{
		"Asa Larkin the carter, a carter out of Ipswich, has come to you with wheat off Elizabeth Ellis's shelves — the makings of your flour",
		"In his pack: 25 sheaves of wheat",
		`pay_with_item (seller "Asa Larkin the carter", item "wheat"`,
	} {
		if !strings.Contains(keeper, want) {
			t.Errorf("keeper's cue lacks %q:\n%s", want, keeper)
		}
	}
}

// carterBackAtKeeperScenario is the live first run (2026-09-18): the carter back
// at a keeper he traded and talked with minutes ago, a fresh lot for that keeper
// in his pack. The contact brake ("little left unsaid") would argue against the
// rounds cue's "Offer it", and the carter walked off with the goods unsold.
func carterBackAtKeeperScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := carterSnapshot(true)
	snap.PublishedAt = time.Date(1692, 9, 18, 16, 0, 0, 0, time.UTC)
	snap.Actors[carterID].Acquaintances = map[string]sim.Acquaintance{"Joseph Scott": {}}
	return withContacts(snap, carterID, carterKeeperID, 8*time.Minute, 7*time.Minute, 6*time.Minute, 5*time.Minute), carterID, nil
}

// TestCarterContactBrakeYieldsToGoodsInHand: with the lot still in his pack the
// brake line is absent and the offer stands; once the pack is empty the same
// history renders the brake as for anyone else — the control that proves the
// fixture's contact trail actually reaches the weighted tier.
func TestCarterContactBrakeYieldsToGoodsInHand(t *testing.T) {
	const brake = "little left unsaid"
	carrying := renderScenario(perceptionScenario{build: carterBackAtKeeperScenario})
	if strings.Contains(carrying, brake) {
		t.Errorf("the contact brake rendered against a keeper he still carries goods for:\n%s", carrying)
	}
	if !strings.Contains(carrying, `call sell with item "wheat"`) {
		t.Errorf("the sell cue is missing on the return call:\n%s", carrying)
	}
	sold := renderScenario(perceptionScenario{build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		snap, id, w := carterBackAtKeeperScenario()
		snap.Actors[carterID].Inventory = map[sim.ItemKind]int{}
		return snap, id, w
	}})
	if !strings.Contains(sold, brake) {
		t.Errorf("control: with the pack empty the brake should render — the fixture's contact trail is not reaching the weighted tier:\n%s", sold)
	}
}

// TestGoldensCarterBuyLegNeverCustom is the LLM-1049 cross-scenario invariant: a
// carter on a buy leg from the subject is never custom to the subject. For every
// scenario where such a carter shares the subject's huddle, the "## Custom at
// hand" view is built twice through the production builder, once as published
// and once with the carter taken out of the huddle, and the two must be equal.
// The carter adds nothing to the section — no name, no producer note — and a
// regression that pitches him again shows up here even in a future scenario
// whose golden nobody reads closely. Guarded against going vacuous.
func TestGoldensCarterBuyLegNeverCustom(t *testing.T) {
	applied := 0
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		subject := snap.Actors[actorID]
		if subject == nil || subject.CurrentHuddleID == "" || snap.Huddles[subject.CurrentHuddleID] == nil {
			continue
		}
		var carters []sim.ActorID
		for id := range snap.Huddles[subject.CurrentHuddleID].Members {
			if id != actorID && carterBuyingFrom(snap, id, actorID) {
				carters = append(carters, id)
			}
		}
		if len(carters) == 0 {
			continue
		}
		applied++
		published := Build(snap, actorID, warrants).OfferableCustomers
		// A fresh fixture for the second build, so the removal cannot leak into
		// the first one's maps.
		without, _, warrants2 := sc.build()
		for _, id := range carters {
			delete(without.Huddles[subject.CurrentHuddleID].Members, id)
		}
		if alone := Build(without, actorID, warrants2).OfferableCustomers; !reflect.DeepEqual(published, alone) {
			t.Errorf("scenario %q: a carter on a buy leg from the subject changes '## Custom at hand' (with him %+v, without him %+v) — his buy settles itself, so he is never custom to pitch (LLM-1049)", sc.name, published, alone)
		}
	}
	if applied == 0 {
		t.Fatal("no scenario puts a carter on a buy leg in the subject's company — the LLM-1049 invariant is vacuous")
	}
}

// TestCarterBuyTermsWording pins the buy-leg price phrase outside the goldens,
// which only carry a one-coin rate at the holder's post: the plural rate, the
// one-coin lot, and the make-for-it cue a carter reads while still walking to
// the holder (LLM-1049).
func TestCarterBuyTermsWording(t *testing.T) {
	cases := []struct {
		qty, unit, price int
		want             string
	}{
		{25, 1, 25, "up to 25 of it, at a coin apiece, 25 coins for the full lot"},
		{10, 3, 30, "up to 10 of it, at 3 coins apiece, 30 coins for the full lot"},
		{1, 1, 1, "up to 1 of it, at a coin apiece, 1 coin for the full lot"},
	}
	for _, c := range cases {
		if got := carterBuyTerms(c.qty, c.unit, c.price); got != c.want {
			t.Errorf("carterBuyTerms(%d, %d, %d) = %q, want %q", c.qty, c.unit, c.price, got, c.want)
		}
	}
	var b strings.Builder
	renderRoundsErrand(&b, &RoundsErrand{Carter: true, BuyLeg: true, GoodLabel: "wheat", HolderName: "Elizabeth Ellis",
		ShopLabel: "Ellis Farm", LotQty: 10, LotUnit: 3, AskPrice: 30, Steps: 12, Direction: "east"}, false)
	if want := "make for it; you buy up to 10 of it, at 3 coins apiece, 30 coins for the full lot, the coin counted out of your purse."; !strings.Contains(b.String(), want) {
		t.Errorf("carter's walking buy-leg cue lacks %q:\n%s", want, b.String())
	}
}

// TestCarterBuyingFromCases pins who the LLM-1049 filter takes out of
// "## Custom at hand", with each expected outcome written out rather than
// derived from carterBuyingFrom itself (code_review: an invariant that selects
// its cases with the helper under test would bless a helper that is wrong the
// same way everywhere).
func TestCarterBuyingFromCases(t *testing.T) {
	const mate = sim.ActorID("ruth")
	buy := func(keeper sim.ActorID, done bool) sim.CarterLeg {
		return sim.CarterLeg{Buy: true, Good: "wheat", Qty: 25, Counterparty: carterScenarioFarm, Keeper: keeper, Unit: 1, Done: done}
	}
	sell := sim.CarterLeg{Good: "wheat", Qty: 25, Counterparty: carterScenarioMill, Keeper: carterKeeperID, Unit: 1}
	cases := []struct {
		name    string
		legs    []sim.CarterLeg
		carter  bool
		subject sim.ActorID
		want    bool
	}{
		{"buy leg from the subject", []sim.CarterLeg{buy(carterHolderID, false), sell}, true, carterHolderID, true},
		{"buy leg from a shop-mate at the same post", []sim.CarterLeg{buy(mate, false), sell}, true, carterHolderID, false},
		{"sell leg to the subject", []sim.CarterLeg{buy(carterHolderID, true), sell}, true, carterKeeperID, false},
		{"sell leg, the holder after her buy settled", []sim.CarterLeg{buy(carterHolderID, true), sell}, true, carterHolderID, false},
		{"second buy from the same holder after the first settled", []sim.CarterLeg{buy(carterHolderID, true), buy(carterHolderID, false), sell}, true, carterHolderID, true},
		{"buy from someone else after hers settled", []sim.CarterLeg{buy(carterHolderID, true), buy(mate, false)}, true, carterHolderID, false},
		{"route finished", []sim.CarterLeg{buy(carterHolderID, true)}, true, carterHolderID, false},
		{"not a carter (legs ignored)", []sim.CarterLeg{buy(carterHolderID, false)}, false, carterHolderID, false},
	}
	for _, c := range cases {
		snap := carterSnapshot(false)
		snap.Actors[carterID].VisitorState.Trade.Legs = c.legs
		snap.Actors[carterID].VisitorState.Trade.Carter = c.carter
		if got := carterBuyingFrom(snap, carterID, c.subject); got != c.want {
			t.Errorf("%s: carterBuyingFrom = %v, want %v", c.name, got, c.want)
		}
	}
	if carterBuyingFrom(nil, carterID, carterHolderID) || carterBuyingFrom(carterSnapshot(false), "nobody", carterHolderID) {
		t.Error("carterBuyingFrom must be false for a nil snapshot or an absent member")
	}
}

// TestCarterBuyLegShopMateStillSeesCustom: a second keeper at the holder's post
// — a shop-mate the carter is not buying from — still has him in "## Custom at
// hand". The leg names the holder by id; the filter must not widen to the post.
func TestCarterBuyLegShopMateStillSeesCustom(t *testing.T) {
	const mate = sim.ActorID("ruth")
	snap := carterSnapshot(false)
	snap.Actors[mate] = &sim.ActorSnapshot{
		Kind:               sim.KindNPCShared,
		DisplayName:        "Ruth Ellis",
		Role:               "dairykeeper",
		State:              sim.StateIdle,
		Pos:                sim.VillageTile{X: -48, Y: -101}.Grid(),
		WorkStructureID:    carterScenarioFarm,
		InsideStructureID:  carterScenarioFarm,
		CurrentHuddleID:    carterScenarioHuddle,
		Coins:              5,
		Inventory:          map[sim.ItemKind]int{"cheese": 2},
		Needs:              map[sim.NeedKey]int{},
		BusinessownerState: &sim.BusinessownerState{Flavor: "dairykeeper"},
	}
	snap.Huddles[carterScenarioHuddle].Members[mate] = struct{}{}
	mateView := Build(snap, mate, nil).OfferableCustomers
	if mateView == nil {
		t.Fatal("the shop-mate has no '## Custom at hand' — the carter on a buy leg from someone else must still read as custom")
	}
	if !slices.Contains(mateView.CustomerNames, "a stranger") {
		t.Errorf("the shop-mate's custom list lacks the carter: %v", mateView.CustomerNames)
	}
	holderView := Build(snap, carterHolderID, nil).OfferableCustomers
	if holderView == nil || slices.Contains(holderView.CustomerNames, "a stranger") || !slices.Contains(holderView.CustomerNames, "Ruth Ellis") && !slices.Contains(holderView.CustomerNames, "the dairykeeper") {
		t.Errorf("the holder's custom list should hold the shop-mate and not the carter: %+v", holderView)
	}
}
