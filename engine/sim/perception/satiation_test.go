package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// satiation_test.go — ZBBS-HOME-304. Covers the firing gate (per-need red
// threshold), the consume-first own-stock line, vendor seller cues via the
// shared finder, tiredness-isolation (tiredness items don't leak into the
// eat/drink section), and the render shape.

// foodDrinkCatalog: bread/stew ease hunger, water eases thirst, ale is a belly-
// filling DRINK easing both thirst and hunger (the LLM-318 mixed-attribute case —
// a drink whose hunger relief is a bonus), coca_tea eases tiredness (the
// isolation control — must NOT appear in satiation).
func foodDrinkCatalog() map[sim.ItemKind]*sim.ItemKindDef {
	return map[sim.ItemKind]*sim.ItemKindDef{
		"bread":    {Name: "bread", DisplayLabel: "bread", Category: sim.ItemCategoryFood, Capabilities: []string{"portable"}, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 6}}},
		"stew":     {Name: "stew", DisplayLabel: "stew", Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 12}}},
		"water":    {Name: "water", DisplayLabel: "water", Category: sim.ItemCategoryDrink, Satisfies: []sim.ItemSatisfaction{{Attribute: "thirst", Immediate: 5}}},
		"ale":      {Name: "ale", DisplayLabel: "ale", Category: sim.ItemCategoryDrink, Satisfies: []sim.ItemSatisfaction{{Attribute: "thirst", Immediate: 4}, {Attribute: "hunger", Immediate: 2}}},
		"coca_tea": {Name: "coca_tea", DisplayLabel: "coca tea", Category: sim.ItemCategoryDrink, Satisfies: []sim.ItemSatisfaction{{Attribute: "tiredness", Immediate: 12}}},
	}
}

func TestBuildSatiation_NotPressing_Nil(t *testing.T) {
	subj := &sim.ActorSnapshot{
		Needs: map[sim.NeedKey]int{"hunger": 1, "thirst": 1},
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 3}),
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		ItemKinds: foodDrinkCatalog(),
	}
	if v := buildSatiation(snap, "ezekiel", subj); v != nil {
		t.Errorf("want nil when no consumable need is pressing, got %+v", v)
	}
}

// TestBuildSatiation_FeltSurfacesResolution — ZBBS-WORK-414. The eat/drink
// section gates on AWARENESS (the NeedSilent floor) — the same boundary the
// "You feel …" line fires on — NOT the red threshold. A felt-but-sub-red need
// surfaces its full resolution (so a thirsty NPC sees the free well before it is
// parched), and time of day no longer matters. A below-floor need stays gated.
// Subsumes the old morning-only hunger relaxation (HOME-465).
func TestBuildSatiation_FeltSurfacesResolution(t *testing.T) {
	const silentFloor = 8   // mirrors sim's unexported needSilentFloor
	mild := silentFloor + 2 // felt, but below the red threshold
	if mild >= sim.DefaultHungerRedThreshold || mild >= sim.DefaultThirstRedThreshold {
		t.Fatalf("test setup: mild value %d must be below both red thresholds", mild)
	}
	morning := 8 * 60
	afternoon := 15 * 60

	newSnap := func(minute *int, need int) (*sim.Snapshot, *sim.ActorSnapshot) {
		subj := &sim.ActorSnapshot{
			Needs: map[sim.NeedKey]int{"hunger": need, "thirst": need},
			Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 3, "water": 2}),
		}
		return &sim.Snapshot{
			Actors:           map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
			ItemKinds:        foodDrinkCatalog(),
			LocalMinuteOfDay: minute,
		}, subj
	}

	// Felt-but-sub-red surfaces BOTH hunger (bread) and thirst (water); morning,
	// afternoon, and an unset clock all surface — the morning-only relaxation is gone.
	for _, minute := range []*int{&morning, &afternoon, nil} {
		snap, subj := newSnap(minute, mild)
		v := buildSatiation(snap, "ezekiel", subj)
		if v == nil || len(v.Needs) != 2 {
			t.Fatalf("felt mild (minute=%v): want both needs surfaced, got %+v", minute, v)
		}
	}

	// Below the silent floor: still gated (covers the floor boundary).
	snap, subj := newSnap(&morning, silentFloor-1)
	if v := buildSatiation(snap, "ezekiel", subj); v != nil {
		t.Errorf("below floor: want nil, got %+v", v)
	}
}

func TestBuildSatiation_OwnStockHunger(t *testing.T) {
	subj := &sim.ActorSnapshot{
		Needs: map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold},
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 3, "stew": 1, "coca_tea": 5}), // coca_tea is tiredness — must not appear
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need (hunger), got %+v", v)
	}
	n := v.Needs[0]
	if n.Need != "hunger" || n.Verb != "eat" {
		t.Errorf("need/verb = %q/%q, want hunger/eat", n.Need, n.Verb)
	}
	if len(n.OwnStock) != 2 {
		t.Fatalf("want 2 own-stock satisfiers (bread, stew; coca tea excluded), got %+v", n.OwnStock)
	}
	// Strongest first: stew (12) before bread (6).
	if n.OwnStock[0].Label != "stew" || n.OwnStock[0].Magnitude != 12 || n.OwnStock[1].Label != "bread" {
		t.Errorf("own-stock order wrong (want stew then bread): %+v", n.OwnStock)
	}
}

// TestBuildSatiation_DrinkNotOfferedAsFood — LLM-318. A belly-filling drink
// (ale eases thirst AND hunger) is not food: its hunger relief is a bonus, so it
// must NOT appear in the hunger "what you can eat" line next to bread. It still
// surfaces under thirst as a drink ("consume to drink"). Guards both the
// dropDrinkSatisfiers hunger filter and that thirst is left untouched.
func TestBuildSatiation_DrinkNotOfferedAsFood(t *testing.T) {
	// Hungry-only actor holding bread + ale: the hunger own-stock line shows
	// bread alone — ale, a drink, is dropped and never rendered here.
	hungry := &sim.ActorSnapshot{
		Needs: map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold},
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 2, "ale": 3}),
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": hungry},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", hungry)
	if v == nil || len(v.Needs) != 1 || v.Needs[0].Need != "hunger" {
		t.Fatalf("want 1 pressing need (hunger), got %+v", v)
	}
	if own := v.Needs[0].OwnStock; len(own) != 1 || own[0].Label != "bread" {
		t.Fatalf("hunger own-stock: want [bread] only (ale is a drink, dropped), got %+v", own)
	}
	var hb strings.Builder
	renderSatiation(&hb, v)
	if got := hb.String(); !strings.Contains(got, "consume to eat") || strings.Contains(got, "ale") {
		t.Errorf("hunger render should read 'consume to eat' with no ale, got:\n%s", got)
	}

	// Thirsty-only actor holding ale: ale surfaces under thirst, reading "drink".
	thirsty := &sim.ActorSnapshot{
		Needs: map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold},
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"ale": 3}),
	}
	snap2 := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": thirsty},
		ItemKinds: foodDrinkCatalog(),
	}
	v2 := buildSatiation(snap2, "ezekiel", thirsty)
	if v2 == nil || len(v2.Needs) != 1 || v2.Needs[0].Need != "thirst" {
		t.Fatalf("want 1 pressing need (thirst), got %+v", v2)
	}
	tn := v2.Needs[0]
	if tn.Verb != "drink" {
		t.Errorf("thirst verb = %q, want drink", tn.Verb)
	}
	if len(tn.OwnStock) != 1 || tn.OwnStock[0].Label != "ale" {
		t.Fatalf("thirst own-stock: want [ale], got %+v", tn.OwnStock)
	}
	var tb strings.Builder
	renderSatiation(&tb, v2)
	if got := tb.String(); !strings.Contains(got, "ale") || !strings.Contains(got, "consume to drink") {
		t.Errorf("thirst render should read 'ale ... consume to drink', got:\n%s", got)
	}
}

// TestBuildSatiation_SnackLoopReopensMealDirectory — LLM-307. Below the red tier,
// the LLM-139 consume-first suppression hides the walk-to directory behind any own
// stock. This narrows it to be meal-aware: snack-only stock (all below
// satiationMealFloor) can't resolve a persisting hunger, so it must NOT hide a
// reachable meal — the directory re-opens with a bridging line. A meal on hand
// still suppresses; snack-only with no meal reachable still suppresses (the bridge
// would point at a meal that isn't there); and at the red tier the full directory
// rides WITHOUT a bridge (the sub-red construct doesn't apply). Uses a free public
// source as the reachable option — satiationDirectoryHasMeal treats free sources
// and vendors alike, so it exercises the same gate with minimal fixture.
func TestBuildSatiation_SnackLoopReopensMealDirectory(t *testing.T) {
	const mild = 14 // felt (>= silent floor 10), below the red threshold (18)
	cat := map[sim.ItemKind]*sim.ItemKindDef{
		"raspberries": {Name: "raspberries", DisplayLabel: "Raspberries", Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 2}}}, // a nibble
		"cheese":      {Name: "cheese", DisplayLabel: "Cheese", Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 8}}},           // a good meal
	}
	// freeSource is a public object easing hunger by mag on arrival (Amount is the
	// negative arrival decrement — a well/orchard shape). mag >= satiationMealFloor
	// reads as a reachable meal; below it, another snack.
	freeSource := func(mag int) *sim.VillageObject {
		z := 0
		return &sim.VillageObject{
			ID: "src", DisplayName: "Orchard", Pos: sim.WorldPos{X: 200, Y: 200},
			LoiterOffsetX: &z, LoiterOffsetY: &z,
			Refreshes: []*sim.ObjectRefresh{{Attribute: "hunger", Amount: -mag}},
		}
	}
	build := func(carry sim.ItemKind, hunger, sourceMag int) SatiationNeedView {
		subj := &sim.ActorSnapshot{
			Pos:   sim.WorldPos{X: 100, Y: 100}.Tile(),
			Needs: map[sim.NeedKey]int{"hunger": hunger},
			Goods: sim.GoodsOf(map[sim.ItemKind]int{carry: 3}),
		}
		snap := &sim.Snapshot{
			Actors:         map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
			ItemKinds:      cat,
			VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{"src": freeSource(sourceMag)},
		}
		v := buildSatiation(snap, "ezekiel", subj)
		if v == nil || len(v.Needs) != 1 {
			t.Fatalf("carry=%s hunger=%d source=%d: want 1 need, got %+v", carry, hunger, sourceMag, v)
		}
		return v.Needs[0]
	}

	// Snack-only + a reachable MEAL: directory re-opens with the bridge.
	if n := build("raspberries", mild, 8); !n.BridgeToMeal || len(n.FreeSources) == 0 {
		t.Errorf("snack + reachable meal: want bridge + directory, got bridge=%v free=%+v", n.BridgeToMeal, n.FreeSources)
	}
	// MEAL on hand + a reachable meal: LLM-139 suppression stands (the foil).
	if n := build("cheese", mild, 8); n.BridgeToMeal || len(n.FreeSources) != 0 {
		t.Errorf("meal on hand: want suppression, got bridge=%v free=%+v", n.BridgeToMeal, n.FreeSources)
	}
	// Snack-only but only a SNACK reachable: still suppressed — no meal to point at.
	if n := build("raspberries", mild, 2); n.BridgeToMeal || len(n.FreeSources) != 0 {
		t.Errorf("snack + no reachable meal: want suppression, got bridge=%v free=%+v", n.BridgeToMeal, n.FreeSources)
	}
	// Snack-only at the RED tier: full directory rides, but no bridge (sub-red only).
	if n := build("raspberries", sim.DefaultHungerRedThreshold, 8); n.BridgeToMeal || len(n.FreeSources) == 0 {
		t.Errorf("snack at red: want directory without bridge, got bridge=%v free=%+v", n.BridgeToMeal, n.FreeSources)
	}
}

// Two own-stock item kinds with the SAME display label and SAME magnitude must
// order deterministically via the ItemKind tie-break, since Inventory is a map.
// (code_review)
func TestBuildSatiation_OwnStockDeterministicTieBreak(t *testing.T) {
	subj := &sim.ActorSnapshot{
		Needs: map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold},
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"ration_a": 2, "ration_b": 2}),
	}
	// Both kinds: same label "ration", same hunger magnitude 5 — only ItemKind differs.
	cat := map[sim.ItemKind]*sim.ItemKindDef{
		"ration_a": {Name: "ration_a", DisplayLabel: "ration", Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 5}}},
		"ration_b": {Name: "ration_b", DisplayLabel: "ration", Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 5}}},
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		ItemKinds: cat,
	}
	var first []sim.ItemKind
	for i := 0; i < 25; i++ {
		v := buildSatiation(snap, "ezekiel", subj)
		if v == nil || len(v.Needs) != 1 || len(v.Needs[0].OwnStock) != 2 {
			t.Fatalf("want 2 own-stock items, got %+v", v)
		}
		got := []sim.ItemKind{v.Needs[0].OwnStock[0].kind, v.Needs[0].OwnStock[1].kind}
		if first == nil {
			first = got
			continue
		}
		if got[0] != first[0] || got[1] != first[1] {
			t.Fatalf("nondeterministic own-stock order: first=%v now=%v", first, got)
		}
	}
	// ItemKind ascending: ration_a before ration_b.
	if first[0] != "ration_a" || first[1] != "ration_b" {
		t.Errorf("tie-break order = %v, want [ration_a ration_b]", first)
	}
}

func TestBuildSatiation_VendorCueThirst(t *testing.T) {
	// Coins so the vendor clears the LLM-222 means-to-pay gate; this test's focus
	// is the vendor cue shape (label/magnitude/id), not affordability.
	subj := &sim.ActorSnapshot{Coins: 10, Needs: map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold}}
	vendor := &sim.ActorSnapshot{WorkStructureID: "well_house", Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 9})}
	snap := &sim.Snapshot{
		Actors:     map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj, "wally": vendor},
		Structures: map[sim.StructureID]*sim.Structure{"well_house": {ID: "well_house", DisplayName: "Well House"}},
		ItemKinds:  foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need (thirst), got %+v", v)
	}
	n := v.Needs[0]
	if n.Need != "thirst" || n.Verb != "drink" {
		t.Errorf("need/verb = %q/%q, want thirst/drink", n.Need, n.Verb)
	}
	if len(n.OwnStock) != 0 {
		t.Errorf("want no own-stock (actor carries nothing), got %+v", n.OwnStock)
	}
	if len(n.Vendors) != 1 {
		t.Fatalf("want 1 vendor cue, got %+v", n.Vendors)
	}
	vd := n.Vendors[0]
	if vd.StructureLabel != "Well House" || vd.Dishes[0].ItemLabel != "water" || vd.Dishes[0].Magnitude != 5 || vd.Dishes[0].CostText != "ask the seller" {
		t.Errorf("vendor cue wrong (no price history → ask the seller): %+v", vd)
	}
	if vd.StructureID != "well_house" {
		t.Errorf("vendor StructureID = %q, want 'well_house' (the move_to target)", vd.StructureID)
	}
}

// TestBuildSatiation_VendorEatHereFact (ZBBS-WORK-405): a vendor cue for an
// eat-here-only kind (consumable, neither service nor portable) states the
// disposition fact on the line, so the buyer plans a sit-down rather than a
// carry-out the clamp would quietly rewrite. A portable kind carries no tag.
func TestBuildSatiation_VendorEatHereFact(t *testing.T) {
	// Coins so both vendors clear the LLM-222 means-to-pay gate; this test's focus
	// is the eat-here disposition fact, not affordability.
	subj := &sim.ActorSnapshot{Coins: 10, Needs: map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold}}
	cook := &sim.ActorSnapshot{WorkStructureID: "tavern", Goods: sim.GoodsOf(map[sim.ItemKind]int{"stew": 5})}
	baker := &sim.ActorSnapshot{WorkStructureID: "bakery", Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 5})}
	snap := &sim.Snapshot{
		Actors: map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj, "cook": cook, "baker": baker},
		Structures: map[sim.StructureID]*sim.Structure{
			"tavern": {ID: "tavern", DisplayName: "The Tavern"},
			"bakery": {ID: "bakery", DisplayName: "The Bakery"},
		},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 || len(v.Needs[0].Vendors) != 2 {
		t.Fatalf("want 2 vendor cues (tavern stew + bakery bread), got %+v", v)
	}
	var b strings.Builder
	renderSatiation(&b, v)
	out := b.String()
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "stew") && strings.Contains(line, "The Tavern") {
			if !strings.Contains(line, ", to eat there") {
				t.Errorf("stew vendor line missing the eat-here fact:\n%s", line)
			}
			// The positive check above also passes on the old, longer phrase
			// (it contains ", to eat there"), so pin the parenthetical's removal.
			if strings.Contains(line, "it can't be carried away") {
				t.Errorf("stew vendor line should not carry the redundant carry-away parenthetical:\n%s", line)
			}
		}
		if strings.Contains(line, "bread") {
			if strings.Contains(line, "to eat there") {
				t.Errorf("bread (portable) vendor line must NOT carry the eat-here fact:\n%s", line)
			}
		}
	}
}

// TestBuildSatiation_RememberedShutVendorDropped — LLM-222. A vendor the buyer
// remembers finding shut is DROPPED from the eat/drink buy cue, not annotated —
// mirroring LLM-216's restock drop. The annotate-only posture (the old ZBBS-HOME-
// 353 "found it shut up" note) left the weak model touring the dead end. The
// nearer remembered-shut Tavern is gone; only the farther open Inn (never found
// shut) remains, with no shut note. The buyer holds coins so the surviving Inn
// clears the means-to-pay gate — this isolates the seller-availability drop.
func TestBuildSatiation_RememberedShutVendorDropped(t *testing.T) {
	now := time.Date(2026, 5, 30, 12, 0, 0, 0, time.UTC)
	origin := sim.WorldToTile(0, 0)
	subj := &sim.ActorSnapshot{
		Pos:   origin,
		Coins: 10,
		Needs: map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold},
		// He remembers the nearer Tavern shut; the farther Inn he has not visited.
		Observed: sim.NewObservedStates(map[sim.ObservedStateKey]time.Time{
			{StructureID: "tavern", Condition: sim.ObservedClosed}: now.Add(-time.Hour),
		}),
	}
	// Both keepers awake — the drop is driven by the buyer's memory, not their state.
	tavernCook := &sim.ActorSnapshot{State: sim.StateIdle, WorkStructureID: "tavern", Goods: sim.GoodsOf(map[sim.ItemKind]int{"stew": 5})}
	innCook := &sim.ActorSnapshot{State: sim.StateIdle, WorkStructureID: "inn", Goods: sim.GoodsOf(map[sim.ItemKind]int{"stew": 5})}
	snap := &sim.Snapshot{
		PublishedAt: now,
		Actors:      map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj, "john": tavernCook, "hannah": innCook},
		Structures: map[sim.StructureID]*sim.Structure{
			"tavern": {ID: "tavern", DisplayName: "The Tavern"},
			"inn":    {ID: "inn", DisplayName: "The Inn"},
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"tavern": {ID: "tavern", Pos: sim.WorldPos{X: 32, Y: 0}}, // ~1 tile away
			"inn":    {ID: "inn", Pos: sim.WorldPos{X: 320, Y: 0}},   // ~10 tiles away
		},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 || len(v.Needs[0].Vendors) != 1 {
		t.Fatalf("want exactly 1 vendor cue (the open Inn; the shut Tavern dropped), got %+v", v)
	}
	if got := v.Needs[0].Vendors[0].StructureID; got != "inn" {
		t.Errorf("surviving vendor = %q, want the open Inn ('tavern' must be dropped as remembered-shut)", got)
	}
	var b strings.Builder
	renderSatiation(&b, v)
	out := b.String()
	if strings.Contains(out, "The Tavern") {
		t.Errorf("remembered-shut Tavern must be dropped from the buy cue entirely:\n%s", out)
	}
	if strings.Contains(out, "found it shut up") {
		t.Errorf("the buy cue must no longer carry the experiential shut annotation (LLM-222 drops shut vendors):\n%s", out)
	}
}

func TestBuildSatiation_VendorPriceFromPriceBook(t *testing.T) {
	// Coins comfortably above the last-paid price (1) so the vendor clears the
	// LLM-222 means-to-pay gate; this test's focus is the CostText from the price
	// book, not affordability.
	subj := &sim.ActorSnapshot{Coins: 10, Needs: map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold}}
	vendor := &sim.ActorSnapshot{WorkStructureID: "well_house", Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 9})}
	pb := sim.NewRingBuffer[sim.PriceObservation](4)
	pb.Push(sim.PriceObservation{BuyerID: "ezekiel", Amount: 1, Qty: 1, Consumers: 1, At: time.Now().UTC()})
	snap := &sim.Snapshot{
		Actors:     map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj, "wally": vendor},
		Structures: map[sim.StructureID]*sim.Structure{"well_house": {ID: "well_house", DisplayName: "Well House"}},
		ItemKinds:  foodDrinkCatalog(),
		PriceBook: map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{
			{SellerID: "wally", Item: "water"}: pb,
		},
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 || len(v.Needs[0].Vendors) != 1 {
		t.Fatalf("want 1 vendor cue, got %+v", v)
	}
	if got := v.Needs[0].Vendors[0].Dishes[0].CostText; got != "~1 coins" {
		t.Errorf("CostText = %q, want '~1 coins' (last-paid)", got)
	}
}

func TestBuildSatiation_BothNeeds_HungerFirst(t *testing.T) {
	subj := &sim.ActorSnapshot{
		Needs: map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold, "thirst": sim.DefaultThirstRedThreshold},
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 2, "water": 2}),
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 2 {
		t.Fatalf("want 2 pressing needs, got %+v", v)
	}
	if v.Needs[0].Need != "hunger" || v.Needs[1].Need != "thirst" {
		t.Errorf("need order = %q,%q; want hunger,thirst", v.Needs[0].Need, v.Needs[1].Need)
	}
}

// huddleWith wires a subject + peers into a single huddle and returns the snapshot
// pieces a co-present-peer test needs: the subject's CurrentHuddleID is stamped
// and the Huddle.Members set lists everyone (subject self-excluded by the gather).
func huddleWith(members ...sim.ActorID) (sim.HuddleID, *sim.Huddle) {
	m := make(map[sim.ActorID]struct{}, len(members))
	for _, id := range members {
		m[id] = struct{}{}
	}
	return "huddle-1", &sim.Huddle{ID: "huddle-1", Members: m}
}

// TestBuildSatiation_CoPresentPeer_Acquainted: a huddle peer carrying a satisfier
// for a pressing need surfaces as a co-present offer with the felt amount and the
// peer's name (acquainted), and NO structure_id appears on the rendered line.
func TestBuildSatiation_CoPresentPeer_Acquainted(t *testing.T) {
	hid, h := huddleWith("ezekiel", "hannah")
	subj := &sim.ActorSnapshot{
		Coins:           5, // means to pay — clears the LLM-242 peer-offer gate (orthogonal to this test)
		Needs:           map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold},
		CurrentHuddleID: hid,
		Acquaintances:   map[string]sim.Acquaintance{"Hannah": {}},
	}
	peer := &sim.ActorSnapshot{
		DisplayName: "Hannah", Role: "baker",
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"stew": 2, "coca_tea": 1}), // coca_tea is tiredness — must not appear
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj, "hannah": peer},
		Huddles:   map[sim.HuddleID]*sim.Huddle{hid: h},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need (hunger), got %+v", v)
	}
	n := v.Needs[0]
	if len(n.CoPresentPeers) != 1 {
		t.Fatalf("want 1 co-present peer offer (stew; coca tea excluded), got %+v", n.CoPresentPeers)
	}
	pr := n.CoPresentPeers[0]
	if pr.PeerLabel != "Hannah" {
		t.Errorf("peer label = %q, want acquaintance name 'Hannah'", pr.PeerLabel)
	}
	if pr.ItemLabel != "stew" || pr.Magnitude != 12 {
		t.Errorf("peer offer item/mag = %q/%d, want stew/12", pr.ItemLabel, pr.Magnitude)
	}

	var b strings.Builder
	renderSatiation(&b, v)
	out := b.String()
	want := "Hannah is here with you, carrying stew (a hearty meal) — you could offer to buy it from them now with pay_with_item, paying with coins or goods you carry (pay_items). No need to walk anywhere."
	if !strings.Contains(out, want) {
		t.Errorf("co-present line missing/!exact:\nwant: %s\ngot:\n%s", want, out)
	}
	if strings.Contains(out, "destination") {
		t.Errorf("co-present peer line must carry NO structure_id, got:\n%s", out)
	}
}

// TestBuildSatiation_CoPresentPeer_PendingOfferSuppressed (ZBBS-HOME-424): a
// (peer, item) pair the subject ALREADY has a pending pay-ledger offer on is
// not re-cued — the cross-tick duplicate gate (ZBBS-WORK-391) rejects the
// very pay_with_item the line urges, so cueing it manufactures error loops.
// Other peers carrying the same satisfier stay listed as alternatives.
func TestBuildSatiation_CoPresentPeer_PendingOfferSuppressed(t *testing.T) {
	hid, h := huddleWith("hannah", "john", "ezekiel")
	subj := &sim.ActorSnapshot{
		Coins:           5, // means to pay — clears the LLM-242 peer-offer gate (orthogonal to this test)
		Needs:           map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold},
		CurrentHuddleID: hid,
		Acquaintances:   map[string]sim.Acquaintance{"John Ellis": {}, "Ezekiel Crane": {}},
	}
	john := &sim.ActorSnapshot{DisplayName: "John Ellis", Role: "tavernkeeper", Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 9})}
	ezekiel := &sim.ActorSnapshot{DisplayName: "Ezekiel Crane", Role: "blacksmith", Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 1})}
	now := time.Now().UTC()
	snap := &sim.Snapshot{
		PublishedAt: now,
		Actors:      map[sim.ActorID]*sim.ActorSnapshot{"hannah": subj, "john": john, "ezekiel": ezekiel},
		Huddles:     map[sim.HuddleID]*sim.Huddle{hid: h},
		ItemKinds:   foodDrinkCatalog(),
		PayLedger: map[sim.LedgerID]*sim.PayLedgerEntry{
			11: {ID: 11, BuyerID: "hannah", SellerID: "john", ItemKind: "water",
				State: sim.PayLedgerStatePending, ExpiresAt: now.Add(10 * time.Minute)},
		},
	}
	v := buildSatiation(snap, "hannah", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need, got %+v", v)
	}
	peers := v.Needs[0].CoPresentPeers
	if len(peers) != 1 || peers[0].PeerLabel != "Ezekiel Crane" {
		t.Fatalf("want only Ezekiel's water offer (John's suppressed by pending offer 11), got %+v", peers)
	}

	// An expired-but-unswept entry must NOT suppress (mirrors the duplicate
	// gate's expiry skip — the gate would let a fresh offer through).
	snap.PayLedger[11].ExpiresAt = now.Add(-time.Minute)
	v = buildSatiation(snap, "hannah", subj)
	if got := len(v.Needs[0].CoPresentPeers); got != 2 {
		t.Fatalf("expired entry must not suppress — want 2 peer offers, got %d", got)
	}
}

// TestBuildSatiation_CoPresentPeer_Unacquainted: an unacquainted peer is named by
// the acquaintance-gated descriptor ("the <role>"), never their DisplayName.
func TestBuildSatiation_CoPresentPeer_Unacquainted(t *testing.T) {
	hid, h := huddleWith("ezekiel", "stranger")
	subj := &sim.ActorSnapshot{
		Coins:           5, // means to pay — clears the LLM-242 peer-offer gate (orthogonal to this test)
		Needs:           map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold},
		CurrentHuddleID: hid,
		// No Acquaintances — subject does not know the peer.
	}
	peer := &sim.ActorSnapshot{
		DisplayName: "Goodwife Mercy", Role: "herbalist",
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 4}),
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj, "stranger": peer},
		Huddles:   map[sim.HuddleID]*sim.Huddle{hid: h},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 || len(v.Needs[0].CoPresentPeers) != 1 {
		t.Fatalf("want 1 co-present peer offer, got %+v", v)
	}
	pr := v.Needs[0].CoPresentPeers[0]
	if pr.PeerLabel != "the herbalist" {
		t.Errorf("unacquainted peer label = %q, want descriptor 'the herbalist'", pr.PeerLabel)
	}
	if strings.Contains(pr.PeerLabel, "Mercy") {
		t.Errorf("unacquainted peer must NOT be named by DisplayName, got %q", pr.PeerLabel)
	}
}

// TestBuildSatiation_CoPresentPeer_NoOfferWhenNoSatisfierOrNotPressing: a peer
// carrying only a non-satisfier yields no co-present offer; and the whole
// co-present scan is gated by the SAME pressing-need threshold as the rest of the
// section (a peer carrying a satisfier for a NON-pressing need surfaces nothing).
func TestBuildSatiation_CoPresentPeer_NoOfferWhenNoSatisfierOrNotPressing(t *testing.T) {
	// (a) Peer carries no satisfier for the pressing need → no offer (but the
	// need still presses via own-stock so the section can exist).
	hid, h := huddleWith("ezekiel", "hannah")
	subj := &sim.ActorSnapshot{
		Needs:           map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold},
		CurrentHuddleID: hid,
		Goods:           sim.GoodsOf(map[sim.ItemKind]int{"bread": 1}),
		Acquaintances:   map[string]sim.Acquaintance{"Hannah": {}},
	}
	peer := &sim.ActorSnapshot{DisplayName: "Hannah", Goods: sim.GoodsOf(map[sim.ItemKind]int{"coca_tea": 3})} // tiredness only
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj, "hannah": peer},
		Huddles:   map[sim.HuddleID]*sim.Huddle{hid: h},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want hunger section (own stock), got %+v", v)
	}
	if len(v.Needs[0].CoPresentPeers) != 0 {
		t.Errorf("peer carries no hunger satisfier → want no co-present offer, got %+v", v.Needs[0].CoPresentPeers)
	}

	// (b) Need not pressing → whole section nil even though the peer carries a
	// satisfier.
	subj2 := &sim.ActorSnapshot{
		Needs:           map[sim.NeedKey]int{"hunger": 1},
		CurrentHuddleID: hid,
		Acquaintances:   map[string]sim.Acquaintance{"Hannah": {}},
	}
	peer2 := &sim.ActorSnapshot{DisplayName: "Hannah", Goods: sim.GoodsOf(map[sim.ItemKind]int{"stew": 5})}
	snap2 := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj2, "hannah": peer2},
		Huddles:   map[sim.HuddleID]*sim.Huddle{hid: h},
		ItemKinds: foodDrinkCatalog(),
	}
	if v := buildSatiation(snap2, "ezekiel", subj2); v != nil {
		t.Errorf("hunger not pressing → want nil section, got %+v", v)
	}
}

// TestBuildSatiation_PeerAlsoVendor_BothAffordances: a peer who is ALSO a
// structural vendor (huddle peer + WorkStructureID + stock) surfaces in BOTH the
// co-present list AND the walk-to vendor list — they're different affordances —
// and the existing vendor cue is byte-for-byte unchanged by the new peer scan.
func TestBuildSatiation_PeerAlsoVendor_BothAffordances(t *testing.T) {
	hid, h := huddleWith("ezekiel", "wally")
	subj := &sim.ActorSnapshot{
		Coins:           10, // clears the LLM-222 means-to-pay gate so the vendor cue stays
		Needs:           map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold},
		CurrentHuddleID: hid,
		Acquaintances:   map[string]sim.Acquaintance{"Wally": {}},
	}
	// Wally is co-present in the huddle AND stationed at a resolvable workplace
	// holding water — both a peer and a structural vendor.
	wally := &sim.ActorSnapshot{
		DisplayName: "Wally", WorkStructureID: "well_house",
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"water": 9}),
	}
	snap := &sim.Snapshot{
		Actors:     map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj, "wally": wally},
		Huddles:    map[sim.HuddleID]*sim.Huddle{hid: h},
		Structures: map[sim.StructureID]*sim.Structure{"well_house": {ID: "well_house", DisplayName: "Well House"}},
		ItemKinds:  foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need (thirst), got %+v", v)
	}
	n := v.Needs[0]
	if len(n.CoPresentPeers) != 1 || n.CoPresentPeers[0].PeerLabel != "Wally" || n.CoPresentPeers[0].ItemLabel != "water" {
		t.Errorf("want co-present offer from Wally for water, got %+v", n.CoPresentPeers)
	}
	// The existing workplace-vendor cue is UNCHANGED — same assertions as
	// TestBuildSatiation_VendorCueThirst.
	if len(n.Vendors) != 1 {
		t.Fatalf("want the existing vendor cue intact (1), got %+v", n.Vendors)
	}
	vd := n.Vendors[0]
	if vd.StructureLabel != "Well House" || vd.Dishes[0].ItemLabel != "water" || vd.Dishes[0].Magnitude != 5 ||
		vd.Dishes[0].CostText != "ask the seller" || vd.StructureID != "well_house" {
		t.Errorf("existing vendor cue changed by the peer scan: %+v", vd)
	}
}

// thirstWell builds a free public water source — a VillageObject carrying a
// thirst arrival-refresh, no Structure shell — for the free-source tests.
// ZBBS-HOME-359.
func thirstWell(id sim.VillageObjectID, name string, x, y float64, amount int) *sim.VillageObject {
	return &sim.VillageObject{
		ID: id, DisplayName: name, Pos: sim.WorldPos{X: x, Y: y},
		Refreshes: []*sim.ObjectRefresh{{Attribute: "thirst", Amount: amount}},
	}
}

// TestBuildSatiation_FreeSourceThirst: a thirsty actor with a nearby well sees
// it as a free source carrying the object id (the move_to handle), with
// distance/direction in tile space — the gap this fixes (a thirsty NPC could
// never see the well unless already standing on it).
func TestBuildSatiation_FreeSourceThirst(t *testing.T) {
	origin := sim.WorldToTile(0, 0)
	subj := &sim.ActorSnapshot{Pos: origin, Needs: map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold}}
	snap := &sim.Snapshot{
		Actors:         map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{"well": thirstWell("well", "Well", 96, 0, -8)},
		ItemKinds:      foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need (thirst), got %+v", v)
	}
	n := v.Needs[0]
	if len(n.FreeSources) != 1 {
		t.Fatalf("want 1 free source (the well), got %+v", n.FreeSources)
	}
	fs := n.FreeSources[0]
	if fs.Label != "Well" || fs.ObjectID != "well" || fs.Magnitude != 8 {
		t.Errorf("free source = %+v, want Well/well/8", fs)
	}
	// 96px = 3 tiles east → "right nearby" (<5 tiles), bearing east. Wrong units
	// would land in a different bucket / direction (the HOME-297 unit bug).
	if fs.Distance != "right nearby" || fs.Direction != "east" {
		t.Errorf("want 3-tiles-east (right nearby / east), got dist=%q dir=%q", fs.Distance, fs.Direction)
	}
	// Render carries the object id as a structure_id so move_to can reach it.
	var b strings.Builder
	renderSatiation(&b, v)
	out := b.String()
	if !strings.Contains(out, "Free to drink nearby:") {
		t.Errorf("missing free-source header:\n%s", out)
	}
	if !strings.Contains(out, "- Well — a deep drink, free, right nearby east (destination: well)") {
		t.Errorf("free-source bullet missing/!exact:\n%s", out)
	}
}

// TestBuildSatiation_FreeSource_OwnedByOtherSkipped — LLM-50 D2: an owned
// free-eat/drink source is not surfaced to a non-owner. The well is the only
// source here and it's owned by someone else, so the thirst need yields no
// satiation section at all.
func TestBuildSatiation_FreeSource_OwnedByOtherSkipped(t *testing.T) {
	origin := sim.WorldToTile(0, 0)
	subj := &sim.ActorSnapshot{Pos: origin, Needs: map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold}}
	well := thirstWell("well", "Well", 96, 0, -8)
	well.OwnerActorID = "prudence" // owned by someone other than ezekiel
	snap := &sim.Snapshot{
		Actors:         map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{"well": well},
		ItemKinds:      foodDrinkCatalog(),
	}
	if v := buildSatiation(snap, "ezekiel", subj); v != nil {
		t.Errorf("an owned well should not surface to a non-owner; got %+v", v)
	}
}

// TestBuildSatiation_FreeSource_SkipsNonNeedAndDepleted: a hunger source must
// not surface for thirst, and a depleted (dry) thirst source is skipped — so a
// thirst-only actor near just those two gets no satiation section at all.
func TestBuildSatiation_FreeSource_SkipsNonNeedAndDepleted(t *testing.T) {
	// Actor at the origin so both objects (1 and 2 tiles away) are WITHIN the scene
	// radius — they reach the proximity arm and are dropped for need/depletion, not
	// for distance (which would mask the intent post-LLM-79).
	subj := &sim.ActorSnapshot{Pos: sim.WorldToTile(0, 0), Needs: map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold}}
	tree := &sim.VillageObject{ID: "tree", DisplayName: "fruit tree", Pos: sim.WorldPos{X: 32, Y: 0},
		Refreshes: []*sim.ObjectRefresh{{Attribute: "hunger", Amount: -6}}}
	zero, max := 0, 4
	dryWell := &sim.VillageObject{ID: "dry", DisplayName: "dry well", Pos: sim.WorldPos{X: 64, Y: 0},
		Refreshes: []*sim.ObjectRefresh{{Attribute: "thirst", Amount: -8, AvailableQuantity: &zero, MaxQuantity: &max}}}
	snap := &sim.Snapshot{
		Actors:         map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{"tree": tree, "dry": dryWell},
		ItemKinds:      foodDrinkCatalog(),
	}
	if v := buildSatiation(snap, "ezekiel", subj); v != nil {
		t.Errorf("thirst: a hunger source + a depleted well should yield no satiation section, got %+v", v)
	}
}

// TestBuildSatiation_FreeSourceNearestFirst: the memory ∪ proximity union orders
// nearest-first, matching the rest-spot ordering. "far" is beyond the scene
// radius and surfaces via the MEMORY arm (remembered free_source:thirst); "near"
// surfaces via the PROXIMITY arm — and the nearer one still leads (LLM-79).
func TestBuildSatiation_FreeSourceNearestFirst(t *testing.T) {
	origin := sim.WorldToTile(0, 0)
	subj := &sim.ActorSnapshot{
		Pos:   origin,
		Needs: map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold},
	}
	snap := &sim.Snapshot{
		Actors: map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"far":  thirstWell("far", "far well", 640, 0, -8),  // 20 tiles east
			"near": thirstWell("near", "near well", 64, 0, -8), // 2 tiles east
		},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 || len(v.Needs[0].FreeSources) != 2 {
		t.Fatalf("want both free sources (common knowledge), got %+v", v)
	}
	if v.Needs[0].FreeSources[0].ObjectID != "near" {
		t.Errorf("nearest free source must come first, got %+v", v.Needs[0].FreeSources)
	}
}

// TestBuildSatiation_FreeSource_DistantSurfaces_CommonKnowledge: free public
// sources are common knowledge (Jeff, 2026-06-24), so a far well (20 tiles) the
// actor has never used and does not remember still surfaces — no discovery gate.
// (Replaces the LLM-79 memory/no-omniscience pair, reversed by that decision.)
func TestBuildSatiation_FreeSource_DistantSurfaces_CommonKnowledge(t *testing.T) {
	origin := sim.WorldToTile(0, 0)
	subj := &sim.ActorSnapshot{Pos: origin, Needs: map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold}}
	snap := &sim.Snapshot{
		Actors:         map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{"farwell": thirstWell("farwell", "Old Well", 640, 0, -8)},
		ItemKinds:      foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 || len(v.Needs[0].FreeSources) != 1 {
		t.Fatalf("a distant free public source must surface (common knowledge), got %+v", v)
	}
	if v.Needs[0].FreeSources[0].ObjectID != "farwell" {
		t.Errorf("free source = %+v, want farwell", v.Needs[0].FreeSources[0])
	}
}

// TestBuildSatiation_FreeSource_SingleSourceOnce: a free source appears exactly
// once (the scan must not double-count an object).
func TestBuildSatiation_FreeSource_SingleSourceOnce(t *testing.T) {
	origin := sim.WorldToTile(0, 0)
	subj := &sim.ActorSnapshot{
		Pos:   origin,
		Needs: map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold},
	}
	snap := &sim.Snapshot{
		Actors:         map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{"well": thirstWell("well", "Well", 64, 0, -8)},
		ItemKinds:      foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 || len(v.Needs[0].FreeSources) != 1 {
		t.Fatalf("a free source must appear exactly once, got %+v", v)
	}
}

// TestRenderSatiation_FreeSourceBeforeVendor: a free public source renders
// AHEAD of paid vendors (free beats paid).
func TestRenderSatiation_FreeSourceBeforeVendor(t *testing.T) {
	var b strings.Builder
	renderSatiation(&b, &SatiationView{Needs: []SatiationNeedView{{
		Need: "thirst", Verb: "drink",
		FreeSources: []SatiationFreeSource{{Label: "Well", ObjectID: "well", Magnitude: 8, Distance: "right nearby", Direction: "north"}},
		Vendors:     []SatiationVendor{{StructureLabel: "The Tavern", StructureID: "tavern", Dishes: []SatiationDish{{ItemLabel: "ale", Magnitude: 4, CostText: "~2 coins"}}}},
	}}})
	out := b.String()
	freeIdx := strings.Index(out, "Free to drink nearby:")
	vendIdx := strings.Index(out, "Nearby to buy (thirst):")
	if freeIdx < 0 || vendIdx < 0 || freeIdx > vendIdx {
		t.Errorf("free sources must render before vendors:\n%s", out)
	}
	if !strings.Contains(out, "- Well — a deep drink, free, right nearby north (destination: well)") {
		t.Errorf("free-source bullet wrong:\n%s", out)
	}
}

func TestRenderSatiation_NilAndEmpty(t *testing.T) {
	var b strings.Builder
	renderSatiation(&b, nil)
	renderSatiation(&b, &SatiationView{})
	if b.String() != "" {
		t.Errorf("nil/empty view should render nothing, got %q", b.String())
	}
}

func TestRenderSatiation_Bullets(t *testing.T) {
	var b strings.Builder
	renderSatiation(&b, &SatiationView{Needs: []SatiationNeedView{
		{
			// Magnitudes match the live item catalog (item_satisfies) so the
			// expected felt phrases stay consistent with itemFeltAmount's
			// documented bands: cheese 8 → "a good meal", bread 4 → "a small
			// bite", meat 10 → "a hearty meal".
			Need: "hunger", Verb: "eat",
			OwnStock: []OwnStockItem{{Label: "cheese", Magnitude: 8}, {Label: "bread", Magnitude: 4}},
			Vendors:  []SatiationVendor{{StructureLabel: "The Tavern", Dishes: []SatiationDish{{ItemLabel: "meat", Magnitude: 10, CostText: "~2 coins"}}}},
		},
	}})
	out := b.String()
	if !strings.Contains(out, "## What you can eat or drink") {
		t.Errorf("missing header: %q", out)
	}
	if !strings.Contains(out, "You have cheese (a good meal), bread (a small bite) on hand — consume to eat.") {
		t.Errorf("own-stock line wrong: %q", out)
	}
	if !strings.Contains(out, "The Tavern — buy meat (a hearty meal), ~2 coins") {
		t.Errorf("vendor bullet wrong: %q", out)
	}
}

// TestRenderSatiation_StructureIDRendered pins the move_to contract for the
// eat/drink vendor bullets: a vendor whose workplace resolved renders a
// trailing (destination: …) the buyer passes straight to move_to (the tool
// rejects a bare name). An empty StructureID renders no suffix — and is only
// reachable via a malformed/manually-built view, since gatherSatiationVendors
// drops unactionable (no-workplace) vendors at build. Regression guard for the
// perception gap that starved NPCs by naming shops they could never walk to.
func TestRenderSatiation_StructureIDRendered(t *testing.T) {
	var b strings.Builder
	renderSatiation(&b, &SatiationView{Needs: []SatiationNeedView{
		{
			Need: "hunger", Verb: "eat",
			Vendors: []SatiationVendor{
				{StructureLabel: "The Tavern", StructureID: "tavern", Dishes: []SatiationDish{{ItemLabel: "ale", Magnitude: 4, CostText: "~2 coins"}}},
				{StructureLabel: "Roadside Stall", Dishes: []SatiationDish{{ItemLabel: "apple", Magnitude: 3, CostText: "ask the seller"}}},
			},
		},
	}})
	out := b.String()
	hasLine := func(want string) bool {
		for _, line := range strings.Split(out, "\n") {
			if strings.TrimSpace(line) == want {
				return true
			}
		}
		return false
	}
	if !hasLine("- The Tavern — buy ale (a small bite), ~2 coins (destination: tavern)") {
		t.Errorf("vendor bullet missing/!exact structure_id in:\n%s", out)
	}
	// A vendor whose workplace didn't resolve carries no id — no dangling suffix
	// (this empty-id row only reaches render via a manual view; build filters it).
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "- Roadside Stall") && strings.Contains(line, "destination") {
			t.Errorf("vendor with empty StructureID must not render a destination: %q", line)
		}
	}
}

// ---- ZBBS-WORK-392: per-unit sufficiency clause ----

// TestFeltAmountWithSufficiency pins the clause arithmetic: rendered only when
// one unit fully zeroes the CURRENT need (magnitude >= level), never as a
// "you would need N" quantity nudge, bare tier when no live level is passed.
func TestFeltAmountWithSufficiency(t *testing.T) {
	cases := []struct {
		name      string
		magnitude int
		need      sim.NeedKey
		level     int
		want      string
	}{
		{"one unit covers", 10, "hunger", 6, "a hearty meal — a single one would fully satisfy your hunger"},
		{"exact fit counts", 6, "hunger", 6, "a good meal — a single one would fully satisfy your hunger"},
		{"multi-unit need stays bare", 6, "hunger", 16, "a good meal"},
		{"thirst phrasing", 8, "thirst", 8, "a deep drink — a single one would fully quench your thirst"},
		{"no live level stays bare", 10, "hunger", 0, "a hearty meal"},
		{"zero magnitude stays bare", 0, "hunger", 6, "a nibble"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := feltAmountWithSufficiency(tc.magnitude, tc.need, tc.level); got != tc.want {
				t.Errorf("feltAmountWithSufficiency(%d, %s, %d) = %q, want %q", tc.magnitude, tc.need, tc.level, got, tc.want)
			}
		})
	}
}

// TestBuildSatiation_LevelCarried — the view carries the actor's live need
// level so render can compute sufficiency without re-reading the snapshot.
func TestBuildSatiation_LevelCarried(t *testing.T) {
	subj := &sim.ActorSnapshot{
		Needs: map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold},
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 1}),
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need, got %+v", v)
	}
	if v.Needs[0].Level != sim.DefaultHungerRedThreshold {
		t.Errorf("Level = %d, want %d", v.Needs[0].Level, sim.DefaultHungerRedThreshold)
	}
}

// TestRenderSatiation_SufficiencyClause — the clause lands on all three
// buy/eat arms (own stock, co-present peer, vendor) when one unit covers the
// level, and on NONE of them when the need is too deep for a single unit.
func TestRenderSatiation_SufficiencyClause(t *testing.T) {
	view := func(level int) *SatiationView {
		return &SatiationView{Needs: []SatiationNeedView{{
			Need: "hunger", Verb: "eat", Level: level,
			OwnStock:       []OwnStockItem{{Label: "stew", Magnitude: 12}},
			CoPresentPeers: []SatiationPeerOffer{{PeerLabel: "Hannah", ItemLabel: "bread", Magnitude: 6}},
			Vendors:        []SatiationVendor{{StructureLabel: "Tavern", StructureID: "s1", Dishes: []SatiationDish{{ItemLabel: "meat", Magnitude: 10, CostText: "ask the seller"}}}},
		}}}
	}

	var b strings.Builder
	renderSatiation(&b, view(6))
	out := b.String()
	for _, want := range []string{
		"stew (a hearty meal — a single one would fully satisfy your hunger)",
		"bread (a good meal — a single one would fully satisfy your hunger)",
		"buy meat (a hearty meal — a single one would fully satisfy your hunger)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered section missing %q:\n%s", want, out)
		}
	}

	b.Reset()
	renderSatiation(&b, view(20)) // deeper than any single unit (max magnitude 12)
	if strings.Contains(b.String(), "a single one") {
		t.Errorf("clause rendered for a need no single unit covers:\n%s", b.String())
	}
}

// TestFeltAmountWithSufficiency_UnsupportedNeedStaysBare — a need without
// authored clause prose (tiredness, via the shared renderOwnStockLine) renders
// the bare tier even at a covering magnitude, instead of accidental bad prose.
func TestFeltAmountWithSufficiency_UnsupportedNeedStaysBare(t *testing.T) {
	if got := feltAmountWithSufficiency(12, "tiredness", 6); got != "a thorough waking" {
		t.Errorf("unsupported need = %q, want bare tier %q", got, "a thorough waking")
	}
}

// LLM-134: below the red/distress tier, a producer's own TRADE stock (items in
// its RestockPolicy) is dropped from the eat cue so it isn't nudged to graze the
// goods it sells; personal food it carries still surfaces. John produces stew;
// the bread is personal provisions.
func TestBuildSatiation_OwnTradeStockDemotedBelowRed(t *testing.T) {
	subj := &sim.ActorSnapshot{
		// Mild hunger: felt (>= needSilentFloor) but below the red threshold (18).
		Needs:         map[sim.NeedKey]int{"hunger": 14},
		Goods:         sim.GoodsOf(map[sim.ItemKind]int{"stew": 5, "bread": 2}),
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "stew", Source: sim.RestockSourceProduce, Max: 30}}},
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"john": subj},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "john", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need, got %+v", v)
	}
	own := v.Needs[0].OwnStock
	if len(own) != 1 || own[0].Label != "bread" {
		t.Fatalf("want only personal bread (own stew demoted below red), got %+v", own)
	}
}

// LLM-134: at the red/distress tier the producer's own trade stock returns to
// the eat cue — the desperation last resort the own-stock line was built to be.
func TestBuildSatiation_OwnTradeStockReturnsAtRed(t *testing.T) {
	subj := &sim.ActorSnapshot{
		Needs:         map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold}, // 18 — red
		Goods:         sim.GoodsOf(map[sim.ItemKind]int{"stew": 5, "bread": 2}),
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "stew", Source: sim.RestockSourceProduce, Max: 30}}},
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"john": subj},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "john", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need, got %+v", v)
	}
	own := v.Needs[0].OwnStock
	// Both present, strongest-first: stew (12) before bread (6).
	if len(own) != 2 || own[0].Label != "stew" || own[1].Label != "bread" {
		t.Fatalf("want stew + bread at red (trade stock returns), got %+v", own)
	}
	if !own[0].TradeStock || own[1].TradeStock {
		t.Errorf("TradeStock flags wrong (stew=trade, bread=personal): %+v", own)
	}
}

// LLM-134: trade stock is demoted regardless of restock source — a buy-sourced
// recipe input (a tavernkeeper's bought stew carrots) is treated the same as a
// produced output, so an actor isn't nudged to graze its ingredients either.
// (code_review follow-up: cover a buy/input item, not just a produced output.)
func TestBuildSatiation_BuyInputAlsoDemotedBelowRed(t *testing.T) {
	subj := &sim.ActorSnapshot{
		Needs: map[sim.NeedKey]int{"hunger": 14}, // mild
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"stew": 5, "carrots": 8, "bread": 2}),
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "stew", Source: sim.RestockSourceProduce, Max: 30}, // output he makes
			{Item: "carrots", Source: sim.RestockSourceBuy, Max: 12},  // input he buys
		}},
	}
	cat := map[sim.ItemKind]*sim.ItemKindDef{
		"stew":    {Name: "stew", DisplayLabel: "stew", Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 12}}},
		"carrots": {Name: "carrots", DisplayLabel: "carrots", Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 3}}},
		"bread":   {Name: "bread", DisplayLabel: "bread", Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 6}}},
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"john": subj},
		ItemKinds: cat,
	}
	v := buildSatiation(snap, "john", subj)
	if v == nil || len(v.Needs) != 1 {
		t.Fatalf("want 1 pressing need, got %+v", v)
	}
	own := v.Needs[0].OwnStock
	// Only personal bread survives; the produced stew AND the bought-input carrots are both demoted.
	if len(own) != 1 || own[0].Label != "bread" {
		t.Fatalf("want only personal bread (produced stew + bought carrots both demoted), got %+v", own)
	}
}

// LLM-134 guard: an actor with NO restock manifest manages nothing, so all the
// food it carries is personal and surfaces at the felt floor exactly as before —
// the demotion only touches a producer's own trade goods.
func TestBuildSatiation_NonProducerStockNotDemoted(t *testing.T) {
	subj := &sim.ActorSnapshot{
		Needs: map[sim.NeedKey]int{"hunger": 14}, // mild
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"stew": 5, "bread": 2}),
		// No RestockPolicy — a customer carrying provisions, not a vendor.
	}
	snap := &sim.Snapshot{
		Actors:    map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": subj},
		ItemKinds: foodDrinkCatalog(),
	}
	v := buildSatiation(snap, "ezekiel", subj)
	if v == nil || len(v.Needs) != 1 || len(v.Needs[0].OwnStock) != 2 {
		t.Fatalf("want both items for a non-producer at mild hunger, got %+v", v)
	}
}
