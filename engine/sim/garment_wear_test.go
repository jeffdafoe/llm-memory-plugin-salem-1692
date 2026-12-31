package sim

import (
	"testing"
	"time"
)

// garment_wear_test.go — LLM-422. Internal tests for the garment-wear mechanics
// (applyGarmentWear / GarmentWearMinutes), the warms-garment wear tier
// (ResolveWarmGarmentTier), the wear-eligibility gate (actorWearsGarments), the
// per-minute sweep (WearGarments), and the threadbare cold coupling
// (coldRatePerMinuteX100).

// garmentTestCatalog: a warm garment (coat, budget 600), a plain non-warms
// garment (breeches, budget 480), and a non-garment (bread). Data-driven — the
// wear mechanic keys on WearMinutes, the relief on the warms capability.
func garmentTestCatalog() map[ItemKind]*ItemKindDef {
	return map[ItemKind]*ItemKindDef{
		"coat":    {Name: "coat", DisplayLabel: "coat", Category: "clothing", Capabilities: []string{CapabilityWarms}, WearMinutes: 600},
		"woolens": {Name: "woolens", DisplayLabel: "woolens", Category: "clothing", WearMinutes: 480},
		"bread":   {Name: "bread", DisplayLabel: "bread", Category: ItemCategoryFood},
	}
}

func TestGarmentWearMinutes(t *testing.T) {
	kinds := garmentTestCatalog()
	if got := GarmentWearMinutes(kinds, "coat"); got != 600 {
		t.Errorf("coat budget = %d, want 600", got)
	}
	if got := GarmentWearMinutes(kinds, "woolens"); got != 480 {
		t.Errorf("breeches budget = %d, want 480", got)
	}
	if got := GarmentWearMinutes(kinds, "bread"); got != 0 {
		t.Errorf("non-garment bread budget = %d, want 0", got)
	}
	if got := GarmentWearMinutes(kinds, "phantom"); got != 0 {
		t.Errorf("absent kind budget = %d, want 0", got)
	}
	if got := GarmentWearMinutes(nil, "coat"); got != 0 {
		t.Errorf("nil catalog budget = %d, want 0", got)
	}
}

func TestApplyGarmentWear(t *testing.T) {
	const budget = 100

	// Partial wear on a fresh in-use unit: no spend, entry written.
	a := &Actor{Goods: GoodsOf(map[ItemKind]int{"coat": 1})}
	res := applyGarmentWear(a, "coat", budget, 30)
	if res.Spent || res.MinutesLeft != 70 || res.OnHand != 1 {
		t.Errorf("partial wear: %+v, want {left:70 spent:false onhand:1}", res)
	}
	if a.Goods.Row("coat").GarmentLeft != 70 || a.Goods.Count("coat") != 1 {
		t.Errorf("partial wear state: wear=%d inv=%d", a.Goods.Row("coat").GarmentLeft, a.Goods.Count("coat"))
	}

	// Wear exactly through one unit with a spare behind it: spend 1, next unit
	// taken up fresh (no entry = canonical fresh), inventory drops to the spare.
	a = &Actor{Goods: GoodsOf(map[ItemKind]int{"coat": 2})}
	res = applyGarmentWear(a, "coat", budget, 100)
	if !res.Spent || res.OnHand != 1 {
		t.Errorf("spend-one: %+v, want {spent:true onhand:1}", res)
	}
	if a.Goods.Row("coat").GarmentLeft != 0 {
		t.Errorf("spend-one left a wear entry on the fresh spare: %d", a.Goods.Row("coat").GarmentLeft)
	}

	// Last unit worn out: inventory + wear both cleared, leftover wear lost.
	a = &Actor{Goods: GoodsOf(map[ItemKind]int{"coat": 1})}
	res = applyGarmentWear(a, "coat", budget, 250) // 250 > the single unit's 100
	if !res.Spent || res.OnHand != 0 {
		t.Errorf("last-unit: %+v, want {spent:true onhand:0}", res)
	}
	if a.Goods.Len() != 0 {
		t.Errorf("last-unit left an inventory row: %d", a.Goods.Count("coat"))
	}
	if a.Goods.Row("coat").GarmentLeft != 0 {
		t.Errorf("last-unit left a wear entry")
	}

	// Wear through two whole units and partway into a third.
	a = &Actor{Goods: GoodsOf(map[ItemKind]int{"coat": 3})}
	res = applyGarmentWear(a, "coat", budget, 250) // 100 + 100 + 50
	if !res.Spent || res.OnHand != 1 || res.MinutesLeft != 50 {
		t.Errorf("multi-unit: %+v, want {spent:true onhand:1 left:50}", res)
	}
	if a.Goods.Count("coat") != 1 || a.Goods.Row("coat").GarmentLeft != 50 {
		t.Errorf("multi-unit state: inv=%d wear=%d", a.Goods.Count("coat"), a.Goods.Row("coat").GarmentLeft)
	}

	// Clamp: a wear entry above the (retuned-down) budget is treated as fresh.
	a = &Actor{Goods: GoodsOf(map[ItemKind]int{"coat": 1}).WithGarmentWear(map[ItemKind]int{"coat": 150})}
	res = applyGarmentWear(a, "coat", budget, 30)
	if res.MinutesLeft != 70 {
		t.Errorf("clamp: left=%d, want 70 (150 clamped to fresh 100, then -30)", res.MinutesLeft)
	}

	// No-op guards: nothing on hand, zero budget, zero minutes.
	a = &Actor{}
	if res = applyGarmentWear(a, "coat", budget, 30); res.Spent || res.OnHand != 0 {
		t.Errorf("no-inventory: %+v, want no-op", res)
	}
	a = &Actor{Goods: GoodsOf(map[ItemKind]int{"coat": 1})}
	if res = applyGarmentWear(a, "coat", 0, 30); res.Spent {
		t.Errorf("zero-budget spent a unit: %+v", res)
	}
	if res = applyGarmentWear(a, "coat", budget, 0); res.Spent {
		t.Errorf("zero-minutes spent a unit: %+v", res)
	}
}

func TestResolveWarmGarmentTier(t *testing.T) {
	kinds := garmentTestCatalog()
	const frac = 20 // threadbare below 20% of budget → coat threadbare under 120

	cases := []struct {
		name      string
		inventory map[ItemKind]int
		wear      map[ItemKind]int
		want      WarmGarmentTier
	}{
		{"no warms garment", map[ItemKind]int{"bread": 3, "woolens": 1}, nil, WarmGarmentNone},
		{"fresh coat", map[ItemKind]int{"coat": 1}, nil, WarmGarmentSound},
		{"worn but above the line", map[ItemKind]int{"coat": 1}, map[ItemKind]int{"coat": 200}, WarmGarmentSound},
		{"threadbare single coat", map[ItemKind]int{"coat": 1}, map[ItemKind]int{"coat": 60}, WarmGarmentThreadbare},
		{"threadbare in-use but a fresh spare", map[ItemKind]int{"coat": 2}, map[ItemKind]int{"coat": 60}, WarmGarmentSound},
		{"spent-qty coat ignored", map[ItemKind]int{"coat": 0}, nil, WarmGarmentNone},
	}
	for _, c := range cases {
		if got := ResolveWarmGarmentTier(kinds, GoodsOf(c.inventory).WithGarmentWear(c.wear), frac); got != c.want {
			t.Errorf("%s: tier = %d, want %d", c.name, got, c.want)
		}
	}

	// Best-across-kinds: a threadbare coat but a fresh cloak → sound (he'd wear the
	// good one). Add a cloak to the catalog for this case.
	kinds["cloak"] = &ItemKindDef{Name: "cloak", Category: "clothing", Capabilities: []string{CapabilityWarms}, WearMinutes: 600}
	inv := map[ItemKind]int{"coat": 1, "cloak": 1}
	wear := map[ItemKind]int{"coat": 60} // coat threadbare, cloak fresh
	if got := ResolveWarmGarmentTier(kinds, GoodsOf(inv).WithGarmentWear(wear), frac); got != WarmGarmentSound {
		t.Errorf("threadbare coat + fresh cloak: tier = %d, want Sound", got)
	}
}

// TestActorWearsGarments pins the eligibility gate: a scheduled keeper inside
// his shift window wears (the LLM-595 business-person case, derived from the
// shift window — position doesn't matter), a hired hand and anyone mid-activity
// wear, an off-shift or unscheduled idler doesn't, sleep and rest suspend the
// shift arm, and the clothing stockholders (distributor + factor) never wear
// their sale stock even while working.
func TestActorWearsGarments(t *testing.T) {
	w := &World{
		VillageObjects: map[VillageObjectID]*VillageObject{
			"store": {ID: "store", Tags: []string{TagDistributor}},
		},
	}
	start, end := 360, 1080 // 06:00–18:00
	const onShift = 600     // 10:00
	const offShift = 90     // 01:30
	scheduled := func(state ActorState) *Actor {
		return &Actor{State: state, WorkStructureID: "forge",
			ScheduleStartMin: &start, ScheduleEndMin: &end}
	}

	if !actorWearsGarments(w, scheduled(StateIdle), onShift) {
		t.Errorf("keeper inside his shift window should wear garments")
	}
	if actorWearsGarments(w, scheduled(StateIdle), offShift) {
		t.Errorf("keeper OFF shift should not wear garments")
	}
	// Asleep or on a break mid-shift: at the shop or not, he isn't working.
	if actorWearsGarments(w, scheduled(StateSleeping), onShift) {
		t.Errorf("keeper asleep mid-shift should not wear garments")
	}
	if actorWearsGarments(w, scheduled(StateResting), onShift) {
		t.Errorf("keeper on a break mid-shift should not wear garments")
	}
	// No schedule at all: OnShiftAtMinute reads nil bounds as never on shift.
	unscheduled := scheduled(StateIdle)
	unscheduled.ScheduleStartMin, unscheduled.ScheduleEndMin = nil, nil
	if actorWearsGarments(w, unscheduled, onShift) {
		t.Errorf("unscheduled keeper should not wear garments via the business-person arm")
	}

	laboring := &Actor{State: StateLaboring}
	if !actorWearsGarments(w, laboring, onShift) {
		t.Errorf("hired laborer (StateLaboring) should wear garments")
	}
	producing := &Actor{State: StateIdle, WorkStructureID: "forge", InsideStructureID: "forge",
		ProductionActivity: &ProductionActivity{}}
	if !actorWearsGarments(w, producing, onShift) {
		t.Errorf("mid production cycle should wear garments")
	}
	sourcing := &Actor{State: StateIdle, SourceActivity: &SourceActivity{}}
	if !actorWearsGarments(w, sourcing, onShift) {
		t.Errorf("mid source activity should wear garments")
	}

	idle := &Actor{State: StateIdle}
	if actorWearsGarments(w, idle, onShift) {
		t.Errorf("idle unscheduled actor should not wear garments")
	}
	walking := &Actor{State: StateWalking}
	if actorWearsGarments(w, walking, onShift) {
		t.Errorf("commuting unscheduled actor should not wear garments")
	}

	// The stockholder exclusion is scoped to the distributor-tagged workplace: a
	// working actor whose workplace is NOT the distributor (or is empty) still
	// wears — the exclusion doesn't over-fire (code_review).
	elsewhere := scheduled(StateIdle)
	elsewhere.WorkStructureID = "farm" // "farm" isn't the distributor tag
	if !actorWearsGarments(w, elsewhere, onShift) {
		t.Errorf("worker at a non-distributor workplace should wear garments")
	}

	// The distributor is on shift at his distributor-tagged store — his coats are
	// sale stock, not worn clothing, so he never wears them.
	distributor := scheduled(StateIdle)
	distributor.WorkStructureID = "store"
	if actorWearsGarments(w, distributor, onShift) {
		t.Errorf("distributor's sale stock must not wear (working at a distributor-tagged store)")
	}
	// A merchant visitor (here a factor) likewise holds trade stock, not worn
	// clothing — even mid a source activity, the exclusion wins.
	factor := &Actor{State: StateIdle, SourceActivity: &SourceActivity{}, VisitorState: &VisitorState{
		Trade: &TradeErrand{Direction: TradeDirectionSell, Counterparty: "store"}}}
	if actorWearsGarments(w, factor, onShift) {
		t.Errorf("merchant visitor's trade stock must not wear")
	}

	if actorWearsGarments(w, nil, onShift) {
		t.Errorf("nil actor should not wear garments")
	}
}

// TestActorWearsGarments_ShiftWindowEdges pins the shift-window semantics the
// business-person arm inherits from OnShiftAtMinute, now that they decide wear
// and the working-clothes cue (LLM-595): the window is half-open [start, end)
// with midnight wrap (the 16:00–03:00 tavern shape), and start == end is an
// EMPTY window — never on shift, NOT all-day (minuteInShiftWindow's documented
// convention, shared with the sleep machine). Checked through both views of the
// predicate so the sweep and the cue can't drift apart at the edges.
func TestActorWearsGarments_ShiftWindowEdges(t *testing.T) {
	w := &World{}
	cases := []struct {
		name       string
		start, end int
		minute     int
		want       bool
	}{
		{"day shift, mid-shift", 360, 1080, 600, true},
		{"day shift, at start (inclusive)", 360, 1080, 360, true},
		{"day shift, at end (exclusive)", 360, 1080, 1080, false},
		{"day shift, before start", 360, 1080, 359, false},
		{"wrap shift, evening side", 960, 180, 1200, true},
		{"wrap shift, past-midnight side", 960, 180, 60, true},
		{"wrap shift, at start (inclusive)", 960, 180, 960, true},
		{"wrap shift, at end (exclusive)", 960, 180, 180, false},
		{"wrap shift, daytime gap", 960, 180, 600, false},
		{"start == end is empty, even at that minute", 600, 600, 600, false},
		{"start == end is empty, any minute", 600, 600, 900, false},
	}
	for _, c := range cases {
		start, end := c.start, c.end
		actor := &Actor{State: StateIdle, WorkStructureID: "forge",
			ScheduleStartMin: &start, ScheduleEndMin: &end}
		snap := &ActorSnapshot{State: StateIdle, WorkStructureID: "forge",
			ScheduleStartMin: &start, ScheduleEndMin: &end}
		minute := c.minute
		snapWorld := &Snapshot{VillageObjects: w.VillageObjects, LocalMinuteOfDay: &minute}
		if got := actorWearsGarments(w, actor, c.minute); got != c.want {
			t.Errorf("%s: actorWearsGarments = %v, want %v", c.name, got, c.want)
		}
		if got := SnapshotWearsGarments(snapWorld, snap); got != c.want {
			t.Errorf("%s: SnapshotWearsGarments = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestWearGarments_WrapShift applies actual wear across midnight: a tavern
// keeper on the 16:00–03:00 shape loses budget at 20:00 and at 01:00, and none
// at 10:00. The sweep resolves the village-local minute from the time it is
// handed, so the three sweeps differ only in clock.
func TestWearGarments_WrapShift(t *testing.T) {
	newKeeper := func() (*World, *Actor) {
		start, end := 960, 180
		keeper := &Actor{ID: "keeper", State: StateIdle, WorkStructureID: "tavern",
			ScheduleStartMin: &start, ScheduleEndMin: &end, Goods: GoodsOf(map[ItemKind]int{"coat": 1})}
		w := &World{
			Settings:  WorldSettings{GarmentWearPerMinute: 1, GarmentThreadbareFractionX100: 20},
			ItemKinds: garmentTestCatalog(),
			Actors:    map[ActorID]*Actor{"keeper": keeper},
		}
		return w, keeper
	}
	sweepAt := func(hour int) int {
		w, keeper := newKeeper()
		now := time.Date(2026, 1, 1, hour, 0, 0, 0, time.UTC) // no Location → UTC minutes
		if _, err := WearGarments(now, 10).Fn(w); err != nil {
			t.Fatalf("WearGarments at %02d:00: %v", hour, err)
		}
		return keeper.Goods.Row("coat").GarmentLeft
	}
	if wear := sweepAt(20); wear != 590 { // 600 - 10, evening side
		t.Errorf("evening-side sweep: coat wear = %v, want 590", wear)
	}
	if wear := sweepAt(1); wear != 590 { // past midnight, still on shift
		t.Errorf("past-midnight sweep: coat wear = %v, want 590", wear)
	}
	if wear := sweepAt(10); wear != 0 { // daytime gap of the wrap shift
		t.Errorf("daytime-gap sweep: coat wore off shift: %v", wear)
	}
}

// TestWearGarments runs the sweep: a working actor's held garment loses budget,
// an idle actor's doesn't, the distributor's stock is spared, non-garments are
// untouched, and GarmentWearPerMinute == 0 disables the whole sweep.
func TestWearGarments(t *testing.T) {
	// 10:00 UTC — minute 600, inside the 06:00–18:00 fixture shift (the world
	// has no Location set, so localMinuteOfDay reads UTC).
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	newWorld := func(per int) (*World, *Actor, *Actor, *Actor) {
		start, end := 360, 1080
		worker := &Actor{ID: "worker", State: StateIdle, WorkStructureID: "forge",
			ScheduleStartMin: &start, ScheduleEndMin: &end, Goods: GoodsOf(map[ItemKind]int{"coat": 1, "bread": 2})}
		idler := &Actor{ID: "idler", State: StateIdle, Goods: GoodsOf(map[ItemKind]int{"coat": 1})}
		distributor := &Actor{ID: "josiah", State: StateIdle, WorkStructureID: "store",
			ScheduleStartMin: &start, ScheduleEndMin: &end, Goods: GoodsOf(map[ItemKind]int{"coat": 2})}
		w := &World{
			Settings:  WorldSettings{GarmentWearPerMinute: per, GarmentThreadbareFractionX100: 20},
			ItemKinds: garmentTestCatalog(),
			VillageObjects: map[VillageObjectID]*VillageObject{
				"store": {ID: "store", Tags: []string{TagDistributor}},
			},
			Actors: map[ActorID]*Actor{"worker": worker, "idler": idler, "josiah": distributor},
		}
		return w, worker, idler, distributor
	}

	// Normal sweep: 30 worked minutes drawn from the worker's coat only.
	w, worker, idler, distributor := newWorld(1)
	if _, err := WearGarments(now, 30).Fn(w); err != nil {
		t.Fatalf("WearGarments: %v", err)
	}
	if worker.Goods.Row("coat").GarmentLeft != 570 { // 600 - 30
		t.Errorf("worker coat wear = %d, want 570", worker.Goods.Row("coat").GarmentLeft)
	}
	if worker.Goods.Row("bread").GarmentLeft != 0 {
		t.Errorf("bread (non-garment) accrued wear")
	}
	if idler.Goods.Row("coat").GarmentLeft != 0 {
		t.Errorf("idle actor's coat wore: %v", idler.Goods.Rows())
	}
	if distributor.Goods.Row("coat").GarmentLeft != 0 {
		t.Errorf("distributor's sale stock wore: %v", distributor.Goods.Rows())
	}

	// Off-switch: per-minute 0 disables the sweep entirely.
	w, worker, _, _ = newWorld(0)
	if _, err := WearGarments(now, 30).Fn(w); err != nil {
		t.Fatalf("WearGarments off: %v", err)
	}
	if worker.Goods.Row("coat").GarmentLeft != 0 {
		t.Errorf("wear accrued with GarmentWearPerMinute=0: %v", worker.Goods.Rows())
	}
}

// TestColdRatePerMinuteX100_ThreadbareGarment pins the LLM-422 wear coupling: a
// SOUND coat caps outdoor storm accrual at the sound rate, a THREADBARE one at
// the worse threadbare rate, and none at the full outdoor rate.
func TestColdRatePerMinuteX100_ThreadbareGarment(t *testing.T) {
	now := time.Now().UTC()
	w, a, _ := coldTestWorld(WeatherStorm, PhaseDay)
	w.ItemKinds = garmentTestCatalog()
	w.Settings.ColdThreadbareGarmentPerMinuteX100 = DefaultColdThreadbareGarmentPerMinuteX100
	w.Settings.GarmentThreadbareFractionX100 = DefaultGarmentThreadbareFractionX100
	a.Goods = GoodsOf(map[ItemKind]int{"coat": 1})

	// Sound coat (no wear entry): capped at the sound garment rate.
	if got := coldRatePerMinuteX100(w, a, now); got != DefaultColdWarmGarmentPerMinuteX100 {
		t.Errorf("sound coat outdoors = %d, want %d", got, DefaultColdWarmGarmentPerMinuteX100)
	}

	// Threadbare coat (60 of 600 → under the 20% line): capped at the WORSE rate.
	a.Goods = a.Goods.WithGarmentWear(map[ItemKind]int{"coat": 60})
	if got := coldRatePerMinuteX100(w, a, now); got != DefaultColdThreadbareGarmentPerMinuteX100 {
		t.Errorf("threadbare coat outdoors = %d, want %d", got, DefaultColdThreadbareGarmentPerMinuteX100)
	}

	// Night ordering (code_review): the garment cap is a PRE-night base — cap
	// first, THEN the night multiplier, exactly as it scales a roof. So a
	// threadbare coat outdoors at night is 60 * 150 / 100 = 90 (and a sound one
	// would be 25 -> 37), still under the uncoated night rate.
	w.Phase = PhaseNight
	wantThreadbareNight := DefaultColdThreadbareGarmentPerMinuteX100 * DefaultColdNightMultiplierX100 / 100
	if got := coldRatePerMinuteX100(w, a, now); got != wantThreadbareNight {
		t.Errorf("threadbare coat outdoors night = %d, want %d (cap then night multiplier)", got, wantThreadbareNight)
	}
	w.Phase = PhaseDay

	// Worn but above the line (200 of 600) → still sound.
	a.Goods = a.Goods.WithGarmentWear(map[ItemKind]int{"coat": 200})
	if got := coldRatePerMinuteX100(w, a, now); got != DefaultColdWarmGarmentPerMinuteX100 {
		t.Errorf("worn-but-sound coat outdoors = %d, want %d", got, DefaultColdWarmGarmentPerMinuteX100)
	}

	// Misconfigured NEGATIVE threadbare rate (code_review): ignored at the g >= 0
	// runtime guard — a garment never turns a storm into recovery — leaving the
	// full outdoor accrual, exactly as the sibling sound-garment knob behaves
	// (TestColdRatePerMinuteX100_WarmGarment). The house convention for every cold
	// knob is runtime-guard, not load-clamp, so an out-of-range value is inert.
	a.Goods = a.Goods.WithGarmentWear(map[ItemKind]int{"coat": 60}) // threadbare, so the threadbare rate is the one consulted
	w.Settings.ColdThreadbareGarmentPerMinuteX100 = -10
	if got := coldRatePerMinuteX100(w, a, now); got != DefaultColdStormOutdoorsPerMinuteX100 {
		t.Errorf("negative threadbare rate = %d, want %d (ignored, never recovery)", got, DefaultColdStormOutdoorsPerMinuteX100)
	}
	w.Settings.ColdThreadbareGarmentPerMinuteX100 = DefaultColdThreadbareGarmentPerMinuteX100

	// No coat: full outdoor accrual.
	a.Goods = Goods{}
	a.Goods = GoodsOf(a.Goods.Counts())
	if got := coldRatePerMinuteX100(w, a, now); got != DefaultColdStormOutdoorsPerMinuteX100 {
		t.Errorf("no coat outdoors = %d, want %d", got, DefaultColdStormOutdoorsPerMinuteX100)
	}
}

// TestSnapshotWearsGarmentsParity is the LLM-589 guard on the two views of the
// garment-wear audience: the live *Actor the sweep walks, and the *ActorSnapshot
// the perception layer reads to decide who hears the working-clothes cue. Both
// now route through wearsGarments, and this pins that they agree case by case —
// a cue that addresses anyone the sweep doesn't touch is telling an actor his
// clothes are going when they are not.
//
// The pairing is hand-built (snapshotActor fills most of ActorSnapshot, but the
// source-activity projection happens later in the publish loop, gated on
// BusyAtSource), so this test is parity over the FIELD MAPPING, not proof that
// the publisher fills those fields. The value is the audience arms: any edit to
// one predicate that the other doesn't follow lands here.
//
// The plain-visitor row is the one that caught a real bug: the first cut of the
// perception mirror dropped every visitor, where the sweep exempts only a
// visitor carrying a bound trade errand. A passer-through wears his clothes like
// anyone else and is owed the cue like anyone else.
func TestSnapshotWearsGarmentsParity(t *testing.T) {
	w := &World{
		VillageObjects: map[VillageObjectID]*VillageObject{
			"store": {ID: "store", Tags: []string{TagDistributor}},
		},
	}
	const nowMinute = 600 // 10:00
	minute := nowMinute
	snapWorld := &Snapshot{
		VillageObjects:   w.VillageObjects,
		LocalMinuteOfDay: &minute,
	}
	sellErrand := &TradeErrand{Direction: TradeDirectionSell, Counterparty: "store"}
	day := func() (*int, *int) { s, e := 360, 1080; return &s, &e }     // covers 600
	evening := func() (*int, *int) { s, e := 1140, 180; return &s, &e } // excludes 600
	// onShift pairs a live actor and its snapshot with identical business-person
	// facts: the given workplace and shift window (position plays no part).
	onShift := func(state ActorState, work StructureID, start, end *int) (*Actor, *ActorSnapshot) {
		return &Actor{State: state, WorkStructureID: work,
				ScheduleStartMin: start, ScheduleEndMin: end},
			&ActorSnapshot{State: state, WorkStructureID: work,
				ScheduleStartMin: start, ScheduleEndMin: end}
	}
	dayStart, dayEnd := day()
	eveStart, eveEnd := evening()
	keeper, keeperSnap := onShift(StateIdle, "forge", dayStart, dayEnd)
	offShift, offShiftSnap := onShift(StateIdle, "forge", eveStart, eveEnd)
	asleepMidShift, asleepMidShiftSnap := onShift(StateSleeping, "forge", dayStart, dayEnd)
	farmhand, farmhandSnap := onShift(StateIdle, "farm", dayStart, dayEnd)
	distributor, distributorSnap := onShift(StateIdle, "store", dayStart, dayEnd)
	errandVisitor, errandVisitorSnap := onShift(StateIdle, "forge", dayStart, dayEnd)
	errandVisitor.VisitorState = &VisitorState{Trade: sellErrand}
	errandVisitorSnap.VisitorState = &VisitorState{Trade: sellErrand}
	plainVisitor, plainVisitorSnap := onShift(StateIdle, "forge", dayStart, dayEnd)
	plainVisitor.VisitorState = &VisitorState{}
	plainVisitorSnap.VisitorState = &VisitorState{}

	cases := []struct {
		name  string
		actor *Actor
		snap  *ActorSnapshot
		want  bool
	}{
		{
			name:  "keeper inside his shift window",
			actor: keeper,
			snap:  keeperSnap,
			want:  true,
		},
		{
			name:  "keeper off shift",
			actor: offShift,
			snap:  offShiftSnap,
			want:  false,
		},
		{
			name:  "keeper asleep mid-shift",
			actor: asleepMidShift,
			snap:  asleepMidShiftSnap,
			want:  false,
		},
		{
			name:  "hired laborer",
			actor: &Actor{State: StateLaboring},
			snap:  &ActorSnapshot{State: StateLaboring},
			want:  true,
		},
		{
			name: "mid production cycle at his post",
			actor: &Actor{State: StateIdle, WorkStructureID: "forge", InsideStructureID: "forge",
				ProductionActivity: &ProductionActivity{Item: "bread"}},
			snap: &ActorSnapshot{State: StateIdle, WorkStructureID: "forge", InsideStructureID: "forge",
				ProductionItem: "bread"},
			want: true,
		},
		{
			name:  "mid source activity",
			actor: &Actor{State: StateIdle, SourceActivity: &SourceActivity{Kind: SourceActivityHarvest}},
			snap:  &ActorSnapshot{State: StateIdle, SourceActivityKind: SourceActivityHarvest},
			want:  true,
		},
		{
			name:  "idle",
			actor: &Actor{State: StateIdle},
			snap:  &ActorSnapshot{State: StateIdle},
			want:  false,
		},
		{
			name:  "commuting",
			actor: &Actor{State: StateWalking},
			snap:  &ActorSnapshot{State: StateWalking},
			want:  false,
		},
		{
			name:  "sleeping",
			actor: &Actor{State: StateSleeping},
			snap:  &ActorSnapshot{State: StateSleeping},
			want:  false,
		},
		{
			name:  "worker at a non-distributor workplace",
			actor: farmhand,
			snap:  farmhandSnap,
			want:  true,
		},
		{
			// His coats are sale stock, not clothing — and the cue must not steer
			// him to buy the shifts already on his own shelf.
			name:  "distributor on shift at his own store",
			actor: distributor,
			snap:  distributorSnap,
			want:  false,
		},
		{
			name:  "merchant visitor carrying a trade errand",
			actor: errandVisitor,
			snap:  errandVisitorSnap,
			want:  false,
		},
		{
			// A passer-through with no errand carries no trade stock, so his
			// clothes are just clothes — he wears them and he hears the cue.
			name:  "plain visitor with no trade errand",
			actor: plainVisitor,
			snap:  plainVisitorSnap,
			want:  true,
		},
	}

	for _, c := range cases {
		live := actorWearsGarments(w, c.actor, nowMinute)
		snapped := SnapshotWearsGarments(snapWorld, c.snap)
		if live != c.want {
			t.Errorf("%s: actorWearsGarments = %v, want %v", c.name, live, c.want)
		}
		if snapped != live {
			t.Errorf("%s: SnapshotWearsGarments = %v but actorWearsGarments = %v — the "+
				"wear sweep and the working-clothes cue disagree about this actor", c.name, snapped, live)
		}
	}

	if SnapshotWearsGarments(snapWorld, nil) {
		t.Errorf("nil snapshot should not wear garments")
	}
	if SnapshotWearsGarments(nil, keeperSnap) {
		t.Errorf("nil snapshot world should not wear garments")
	}
}

// TestWearsGarments_OpenBatch walks an unfinished production batch against where
// the actor is, what they are doing, and whether they are on shift (LLM-1121). A
// batch stays open until it lands, so it is still open when its maker goes home
// to bed. It is work that wears clothes only while its maker is awake and at their
// post; a paused one changes nothing. Both views of the
// audience are checked on each row.
func TestWearsGarments_OpenBatch(t *testing.T) {
	const (
		onShift  = 600  // 10:00
		offShift = 1380 // 23:00
	)
	start, end := 360, 1080 // 06:00–18:00
	cases := []struct {
		name     string
		state    ActorState
		workless bool
		inside   StructureID
		minute   int
		source   bool
		want     bool
	}{
		{name: "awake at post, off shift", state: StateIdle, inside: "forge", minute: offShift, want: true},
		{name: "asleep at home, off shift", state: StateSleeping, inside: "home", minute: offShift, want: false},
		{name: "asleep at post, off shift", state: StateSleeping, inside: "forge", minute: offShift, want: false},
		{name: "asleep at post, on shift", state: StateSleeping, inside: "forge", minute: onShift, want: false},
		{name: "resting at post, on shift", state: StateResting, inside: "forge", minute: onShift, want: false},
		{name: "resting at home, off shift", state: StateResting, inside: "home", minute: offShift, want: false},
		{name: "awake at home, off shift", state: StateIdle, inside: "home", minute: offShift, want: false},
		{name: "awake outdoors, off shift", state: StateWalking, inside: "", minute: offShift, want: false},
		{name: "away from post, on shift", state: StateIdle, inside: "home", minute: onShift, want: true},
		{name: "away from post, hired out", state: StateLaboring, inside: "farm", minute: offShift, want: true},
		{name: "away from post, at a source", state: StateIdle, inside: "", minute: offShift, source: true, want: true},
		{name: "asleep with a source activity open", state: StateSleeping, inside: "", minute: offShift, source: true, want: false},
		// No workplace and outdoors are both "", which must not read as "at his post".
		{name: "no workplace, outdoors", state: StateIdle, workless: true, inside: "", minute: offShift, want: false},
	}
	w := &World{}
	for _, c := range cases {
		work := StructureID("forge")
		if c.workless {
			work = ""
		}
		actor := &Actor{State: c.state, WorkStructureID: work, InsideStructureID: c.inside,
			ScheduleStartMin: &start, ScheduleEndMin: &end,
			ProductionActivity: &ProductionActivity{Item: "nail", BatchQty: 10, RemainingSeconds: 600}}
		snap := &ActorSnapshot{State: c.state, WorkStructureID: work, InsideStructureID: c.inside,
			ScheduleStartMin: &start, ScheduleEndMin: &end,
			ProductionItem: "nail", ProductionBatchQty: 10, ProductionRemainingSeconds: 600}
		if c.source {
			actor.SourceActivity = &SourceActivity{Kind: SourceActivityHarvest}
			snap.SourceActivityKind = SourceActivityHarvest
		}
		minute := c.minute
		if got := actorWearsGarments(w, actor, c.minute); got != c.want {
			t.Errorf("%s: actorWearsGarments = %v, want %v", c.name, got, c.want)
		}
		if got := SnapshotWearsGarments(&Snapshot{LocalMinuteOfDay: &minute}, snap); got != c.want {
			t.Errorf("%s: SnapshotWearsGarments = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestWearGarments_SleepWithOpenBatch runs the sweep itself over a full night for
// the LLM-1121 sequence: a smith asleep at home with a batch left open at his
// forge loses no wear off his coat.
func TestWearGarments_SleepWithOpenBatch(t *testing.T) {
	smith := &Actor{ID: "smith", State: StateSleeping, WorkStructureID: "forge", InsideStructureID: "home",
		Goods:              GoodsOf(map[ItemKind]int{"coat": 1}).WithGarmentWear(map[ItemKind]int{"coat": 500}),
		ProductionActivity: &ProductionActivity{Item: "nail", BatchQty: 10, RemainingSeconds: 600}}
	w := &World{
		Settings:  WorldSettings{GarmentWearPerMinute: 1, GarmentThreadbareFractionX100: 20},
		ItemKinds: garmentTestCatalog(),
		Actors:    map[ActorID]*Actor{"smith": smith},
	}
	night := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC)
	for i := 0; i < 480; i++ {
		if _, err := WearGarments(night.Add(time.Duration(i)*time.Minute), 1).Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	if got := smith.Goods.Row("coat").GarmentLeft; got != 500 {
		t.Errorf("coat has %d worked minutes left after a night's sleep, want 500", got)
	}
}

// TestResolveWorkGarmentTierFreshUnits pins the missing-wear-entry convention on
// the working-garment resolver (code_review raised it as a suspected inversion):
// no entry in GarmentWear means a FRESH unit at full budget, never a spent one.
// The convention lives in garmentUnitThreadbare, which clamps a remaining of 0
// (and any remaining above budget, the operator-retuned-live case) back up to the
// full budget before comparing. applyGarmentWear relies on the same reading — it
// deletes the entry rather than writing budget when a unit is taken up fresh, so
// "absent" is the normal state of a garment nobody has worked in yet.
func TestResolveWorkGarmentTierFreshUnits(t *testing.T) {
	kinds := garmentTestCatalog() // breeches: 480 minutes, no warms → a working garment
	const frac = 20

	// A single fresh working garment with a nil wear map — the state every
	// newly-bought garment is in.
	if got := ResolveWorkGarmentTier(kinds, GoodsOf(map[ItemKind]int{"woolens": 1}), frac); got != WarmGarmentSound {
		t.Errorf("fresh breeches, nil wear map: tier = %d, want Sound", got)
	}
	// Same, with the map present but carrying no entry for this kind.
	if got := ResolveWorkGarmentTier(kinds, GoodsOf(map[ItemKind]int{"woolens": 1}).WithGarmentWear(map[ItemKind]int{}), frac); got != WarmGarmentSound {
		t.Errorf("fresh breeches, empty wear map: tier = %d, want Sound", got)
	}
	// A partially populated map: the coat's entry must not be read as the
	// breeches' wear (and the coat, carrying warms, is not this cue's business).
	partial := map[ItemKind]int{"coat": 30}
	if got := ResolveWorkGarmentTier(kinds, GoodsOf(map[ItemKind]int{"woolens": 1, "coat": 1}).WithGarmentWear(partial), frac); got != WarmGarmentSound {
		t.Errorf("fresh breeches beside a threadbare coat: tier = %d, want Sound", got)
	}
	// And the positive control, so the two rows above can't pass by the resolver
	// simply never returning anything but Sound.
	worn := map[ItemKind]int{"woolens": 50} // 50 of 480 left — inside the last 20%
	if got := ResolveWorkGarmentTier(kinds, GoodsOf(map[ItemKind]int{"woolens": 1}).WithGarmentWear(worn), frac); got != WarmGarmentThreadbare {
		t.Errorf("breeches with 50 of 480 minutes left: tier = %d, want Threadbare", got)
	}
}

// TestRepublishCarriesTheGarmentWearAudienceFacts closes the gap
// TestSnapshotWearsGarmentsParity leaves open (code_review): that test pairs a
// live Actor with a hand-written ActorSnapshot, so it proves the two predicates
// agree on the same facts but not that the PUBLISHER actually puts those facts
// on the snapshot. SnapshotWearsGarments reads four of them, and two —
// ProductionItem and SourceActivityKind — are projected in republish() rather
// than carried straight across by snapshotActor. If either stopped being
// populated, the shared predicate would quietly read "not working" and the
// working-clothes cue would go silent for producers and foragers with nothing
// failing.
//
// The third actor is the BusyAtSource boundary the snapshot deliberately reads
// differently from the live sweep: an EXPIRED activity window publishes no
// SourceActivityKind, so perception sees not-engaged while actorWearsGarments
// still counts it. Pinned as expected divergence, not parity, so a future reader
// finds it stated rather than discovering it as a bug.
func TestRepublishCarriesTheGarmentWearAudienceFacts(t *testing.T) {
	now := time.Now()
	w := &World{}
	w.Actors = map[ActorID]*Actor{
		"baker": {
			ID:                 "baker",
			State:              StateIdle,
			WorkStructureID:    "bakery",
			InsideStructureID:  "bakery",
			ProductionActivity: &ProductionActivity{Item: "bread", BatchQty: 10, RemainingSeconds: 600},
		},
		"forager": {
			ID:    "forager",
			State: StateIdle,
			SourceActivity: &SourceActivity{Kind: SourceActivityHarvest, ObjectID: "bush",
				Until: now.Add(5 * time.Minute)},
		},
		"lapsed": {
			ID:    "lapsed",
			State: StateIdle,
			SourceActivity: &SourceActivity{Kind: SourceActivityHarvest, ObjectID: "bush",
				Until: now.Add(-5 * time.Minute)}, // window closed, sweep hasn't cleared it yet
		},
	}
	w.republish()
	snap := w.Published()
	if snap == nil {
		t.Fatal("republish published nothing")
	}

	baker := snap.Actors["baker"]
	if baker == nil || baker.ProductionItem != "bread" {
		t.Fatalf("published baker = %+v, want ProductionItem bread — the working-clothes cue "+
			"reads this field to know a producer is at work", baker)
	}
	forager := snap.Actors["forager"]
	if forager == nil || forager.SourceActivityKind != SourceActivityHarvest {
		t.Fatalf("published forager = %+v, want SourceActivityKind harvest", forager)
	}

	// Both must land in the audience through the published facts alone. The
	// minute is arbitrary — these actors qualify through the activity arms,
	// which don't consult the clock.
	const nowMinute = 600
	for _, id := range []ActorID{"baker", "forager"} {
		if !SnapshotWearsGarments(snap, snap.Actors[id]) {
			t.Errorf("%s is not in the garment-wear audience as PUBLISHED, though "+
				"actorWearsGarments counts them live", id)
		}
		if !actorWearsGarments(w, w.Actors[id], nowMinute) {
			t.Errorf("%s should wear garments live (fixture check)", id)
		}
	}

	// The documented one-sweep-wide divergence, asserted in both directions.
	lapsed := snap.Actors["lapsed"]
	if lapsed == nil || lapsed.SourceActivityKind != "" {
		t.Errorf("an expired activity window should publish no SourceActivityKind, got %+v", lapsed)
	}
	if SnapshotWearsGarments(snap, lapsed) {
		t.Errorf("perception should read an expired window as not-engaged")
	}
	if !actorWearsGarments(w, w.Actors["lapsed"], nowMinute) {
		t.Errorf("the live sweep still counts an expired-but-unswept window — if this " +
			"changed, the divergence documented on SnapshotWearsGarments is gone and the " +
			"comment should go with it")
	}
}
