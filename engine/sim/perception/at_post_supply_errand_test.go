package perception

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// walkToBulletRE matches exactly the destination-bearing buy bullet
// renderWalkToVendors emits — "  - buy from <place> (destination: <id>)". It is
// the off-scene walk-to marker every supply cue shares, and the ONLY thing that
// contradicts the at-post stabilizer. Anchored on BOTH "- buy from " and
// "(destination: " on one line so it can't match a co-present "Buy it now" prose
// line (no bullet), a blocked-supplier "<place> sells <item>, but…" line (no
// destination), or the duty/anchors destination tokens (no "buy from" bullet) —
// the false positives a bare "- buy from " check would admit (code_review).
var walkToBulletRE = regexp.MustCompile(`(?m)^\s*- buy from .*\(destination: `)

// at_post_supply_errand_test.go — LLM-491. The at-post duty stabilizer
// (renderDutySteer) has two forms: the default "stay and look after your work"
// and, when a supply cue in the SAME prompt sends the subject off to buy
// something, a reconciled "going to fetch it and coming back is part of minding
// your trade" step-out line. Before LLM-491 only the forage cue (own bushes) got a
// reconciled form; the four BUY-side supply cues — "## Restocking", the
// buy-nails-at-post repair, the season's shovels, and a cold owner's hearth —
// rendered their off-scene "(destination: <id>)" bullets while the stabilizer
// still said "stay". The live trigger was Josiah Thorne, pinned to the General
// Store and handed James Farm's destination id for the wheat he was low on, in one
// turn (huddle hud-eb0280e0bc4342584a012eb60cee10e0, 2026-07-20).
//
// The golden scenario below pins the restock arm end-to-end: a keeper at his post,
// resale stock low, the only supplier off-scene → the reconciled step-out line, not
// the bare stay form. The cross-scenario invariant then holds the whole class: over
// every scenario in the matrix, an at-post subject whose prompt names an off-scene
// buy supplier must never also carry the bare stay steer.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "vendor_at_post_restock_supplier_offscene",
			summary: "LLM-491: a keeper (John Ellis) on shift INSIDE his own tavern (at post) is out of a bought-in " +
				"resale good (ale) with the only supplier — the distributor's General Store — off-scene. The at-post " +
				"stabilizer must render its reconciled step-out form ('you are at your post … going to fetch it and " +
				"coming back is part of minding your trade'), NOT the bare 'stay and look after your work', because the " +
				"'## Restocking' section in the same prompt hands him a '(destination: general_store)' walk-to bullet. " +
				"Isolates the reconciliation from the salt-booster framing of cook_out_of_salt_vendor_stocked. " +
				"Cross-scenario guard: TestGoldensAtPostSteerNeverContradictsSupplyErrand.",
			build: vendorAtPostRestockSupplierOffscene,
		},
	)
}

// vendorAtPostRestockSupplierOffscene builds the LLM-491 restock-arm fixture: John
// Ellis on shift standing inside his own Ellis Tavern (WorkStructureID ==
// InsideStructureID, so the duty steer resolves to AtPost), out of ale he buys to
// resell (a `buy` restock entry at 0 on hand, below the reorder threshold), with
// the distributor-tagged General Store — Josiah's post, off-scene — holding ale.
// The distributor resolves as the walk-to supplier (isRestockSupplierOf admits a
// distributor-tagged structure without it producing the good), so "## Restocking"
// renders a "(destination: general_store)" bullet — exactly the off-scene errand
// the at-post stabilizer must reconcile with rather than contradict.
func vendorAtPostRestockSupplierOffscene() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		keeperID = sim.ActorID("john")
		josiahID = sim.ActorID("josiah")
		tavern   = sim.StructureID("ellis_tavern")
	)
	start, end := 360, 1080 // 06:00–18:00
	now := 600              // 10:00 — on shift
	keeper := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "John Ellis",
		Role:              "tavernkeeper",
		State:             sim.StateIdle,
		WorkStructureID:   tavern,
		InsideStructureID: tavern,
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		Coins:             30,
		Needs:             map[sim.NeedKey]int{},
		Goods:             sim.GoodsOf(map[sim.ItemKind]int{"ale": 0}),
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "ale", Source: sim.RestockSourceBuy, Max: 6},
		}},
	}
	josiah := distributorKeeper(sim.TilePos{X: -59, Y: -96}, "")
	josiah.Goods = sim.GoodsOf(map[sim.ItemKind]int{"ale": 6})
	vobjs, structs := distributorObjects()
	vobjs[sim.VillageObjectID(tavern)] = &sim.VillageObject{ID: sim.VillageObjectID(tavern), Pos: sim.WorldPos{X: 640, Y: 640}}
	structs[tavern] = plainStructure(tavern, "Ellis Tavern")
	snap := &sim.Snapshot{
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{keeperID: keeper, josiahID: josiah},
		Structures:       structs,
		VillageObjects:   vobjs,
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"ale": {Name: "ale", DisplayLabel: "ale", DisplayLabelSingular: "mug of ale", DisplayLabelPlural: "ale", Category: sim.ItemCategoryFood, Capabilities: []string{"portable"}},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"ale": {OutputItem: "ale", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3},
		},
		RestockReorderPct: 25,
	}
	return snap, keeperID, nil
}

// TestGoldensAtPostSteerNeverContradictsSupplyErrand is the LLM-491 cross-scenario
// invariant. Over every scenario in the matrix: whenever the subject is standing at
// its own post (the AtPost duty stabilizer) AND the rendered prompt names an
// off-scene buy supplier — the "  - buy from <place> (destination: <id>)" bullet
// renderWalkToVendors is the sole producer of, shared by all four supply cues —
// the prompt must NOT also carry the bare "stay and look after your work" steer.
// That pairing is the exact contradiction the ticket exists to remove: one section
// pins the keeper to his post while another hands him a place to walk to.
//
// Keyed on the RENDERED buy bullet, not on the SupplyErrand flag, on purpose: a
// future fifth at-post walk-to cue that renders a buy bullet but isn't threaded
// into hasAtPostSupplyErrand would leave the bare stay form standing beside it, and
// this fails loudly rather than shipping the contradiction. vendor_at_post_restock_
// supplier_offscene keeps it non-vacuous (an at-post subject with a buy bullet in
// the fixture).
func TestGoldensAtPostSteerNeverContradictsSupplyErrand(t *testing.T) {
	const bareStay = "stay and look after your work"
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			p := Build(snap, actorID, warrants)
			if p.DutySteer == nil || !p.DutySteer.AtPost {
				return // invariant N/A — subject isn't standing at its post
			}
			out := combinedPrompt(Render(p, DefaultRenderConfig()))
			if !walkToBulletRE.MatchString(out) {
				return // no off-scene buy supplier named — nothing to contradict
			}
			// LLM-1261: with a batch in flight the stay form carries the batch
			// deferral, which answers the walk-to bullet ("once it is done")
			// rather than contradicting it.
			if strings.Contains(out, bareStay) && !strings.Contains(out, dutySteerBatchDeferMarker) {
				t.Errorf("scenario %q: the at-post steer renders its bare 'stay and look after your work' form while an off-scene buy supplier is named in the same prompt — the LLM-491 contradiction:\n%s", sc.name, out)
			}
		})
	}
}

// TestGoldensBatchInFlightNotSentToFetch is the LLM-1261 cross-scenario
// invariant. A batch only advances while its maker stays inside the work
// structure, so over every scenario in the matrix: a subject at its post with a
// batch in flight must never carry the "going to fetch it and coming back"
// step-out line. When a supply cue in the same prompt names a walk-to supplier,
// the steer must instead carry the batch deferral. The one exception is a cold
// hearth's walk-to for wood: the fire boost is read when the batch lands, so
// fetching wood mid-batch is right, and keeper_low_hearth_short_wood_with_supplier
// keeps the step-out line. ironmaster_batch_in_flight_low_firewood and
// producer_input_below_batch_floor_reorders keep the deferral arm non-vacuous.
func TestGoldensBatchInFlightNotSentToFetch(t *testing.T) {
	deferred := 0
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		a := snap.Actors[actorID]
		if a == nil || !batchRunning(a) {
			continue // no batch with work left on it
		}
		p := Build(snap, actorID, warrants)
		if p.DutySteer == nil || !p.DutySteer.AtPost || p.Hearth.HasWalkToSupplier() {
			continue // not at post (the batch is paused anyway), or the hearth exception
		}
		out := combinedPrompt(Render(p, DefaultRenderConfig()))
		if strings.Contains(out, dutySteerFetchMarker) {
			t.Errorf("scenario %q: a batch is in flight at his post, but the steer sends him out (%q) — the trip pauses the batch:\n%s", sc.name, dutySteerFetchMarker, out)
		}
		// A hired job's hold and the forage step-out win over every supply form
		// in renderDutySteer, so the deferral is owed only where the supply arm
		// is the one that speaks.
		supplyArmSpeaks := !p.DutySteer.HeldByJob && p.DutySteer.ForageErrand == ForageErrandNone
		if supplyArmSpeaks && walkToBulletRE.MatchString(out) {
			if !strings.Contains(out, dutySteerBatchDeferMarker) {
				t.Errorf("scenario %q: a batch is in flight and a walk-to supplier is named, but the steer lacks the deferral (%q):\n%s", sc.name, dutySteerBatchDeferMarker, out)
			}
			deferred++
		}
	}
	if deferred == 0 {
		t.Fatal("no scenario has an at-post batch in flight beside a walk-to supplier, so the invariant checks nothing")
	}
}

// TestSupplyDeferredForBatchEdges pins the cases the matrix invariant above
// skips or cannot tell apart (code_review, LLM-1261): the deferral must not
// fire for a batch with no work left, nor when a cold hearth asks for wood, even
// with an ordinary restock walk-to beside it.
func TestSupplyDeferredForBatchEdges(t *testing.T) {
	render := func(snap *sim.Snapshot, actorID sim.ActorID) (*Payload, string) {
		p := Build(snap, actorID, nil)
		return &p, combinedPrompt(Render(p, DefaultRenderConfig()))
	}

	t.Run("batch_finished_sends_him_for_firewood", func(t *testing.T) {
		snap, actorID, _ := ironmasterBatchInFlightLowFirewood()
		snap.Actors[actorID].ProductionRemainingSeconds = 0 // lands on the next produce sweep
		p, out := render(snap, actorID)
		if p.DutySteer == nil || !p.DutySteer.AtPost || !walkToBulletRE.MatchString(out) {
			t.Fatalf("precondition: want an at-post subject with a walk-to supplier:\n%s", out)
		}
		if p.DutySteer.SupplyDeferredForBatch || strings.Contains(out, dutySteerBatchDeferMarker) || !strings.Contains(out, dutySteerFetchMarker) {
			t.Errorf("the batch has no work left, so the steer should send him for firewood, not defer:\n%s", out)
		}
	})

	t.Run("hearth_and_restock_keep_the_step_out", func(t *testing.T) {
		snap, actorID, _ := keeperLowHearthShortWoodWithSupplier()
		hannah := snap.Actors[actorID]
		hannah.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "porridge", Source: sim.RestockSourceProduce, Max: 20},
			{Item: sim.FirewoodItemKind, Source: sim.RestockSourceBuy, Max: 4},
		}}
		snap.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
			sim.FirewoodItemKind: {Name: sim.FirewoodItemKind, DisplayLabel: "firewood", DisplayLabelSingular: "bundle of firewood", DisplayLabelPlural: "bundles of firewood", Capabilities: []string{"portable"}},
		}
		snap.RestockReorderPct = 25
		p, out := render(snap, actorID)
		if p.DutySteer == nil || !p.DutySteer.AtPost || !batchRunning(hannah) || !p.Hearth.HasWalkToSupplier() || !p.Restocking.HasWalkToSupplier() {
			t.Fatalf("precondition: want an at-post subject with a running batch, a hearth walk-to and a restock walk-to (hearth=%v restock=%v):\n%s",
				p.Hearth.HasWalkToSupplier(), p.Restocking.HasWalkToSupplier(), out)
		}
		if p.DutySteer.SupplyDeferredForBatch || !strings.Contains(out, dutySteerFetchMarker) {
			t.Errorf("a cold hearth asks for wood mid-batch, so the step-out line must stay:\n%s", out)
		}
	})

	t.Run("hearth_alone_keeps_the_step_out", func(t *testing.T) {
		snap, actorID, _ := keeperLowHearthShortWoodWithSupplier()
		p, out := render(snap, actorID)
		if p.DutySteer == nil || !p.DutySteer.AtPost || !batchRunning(snap.Actors[actorID]) || !p.Hearth.HasWalkToSupplier() {
			t.Fatalf("precondition: want an at-post subject with a running batch and a hearth walk-to:\n%s", out)
		}
		if p.DutySteer.SupplyDeferredForBatch || !strings.Contains(out, dutySteerFetchMarker) {
			t.Errorf("a cold hearth asks for wood mid-batch, so the step-out line must stay:\n%s", out)
		}
	})
}

// TestRenderDutySteerBatchDeferralPrecedence pins where the deferral sits in
// renderDutySteer's AtPost arm: a hired job's hold and the forage step-out both
// win over it, as they win over every supply form.
func TestRenderDutySteerBatchDeferralPrecedence(t *testing.T) {
	closeAt := 1140
	base := DutySteerView{AtPost: true, ShiftEndMin: &closeAt, SupplyErrand: true, SupplyDeferredForBatch: true}
	cases := []struct {
		name      string
		mutate    func(v *DutySteerView)
		wantDefer bool
		wantText  string
	}{
		{"deferral_alone", func(v *DutySteerView) {}, true, dutySteerStayMarker},
		{"deferral_beats_elective", func(v *DutySteerView) { v.SupplyErrandElective = true }, true, dutySteerStayMarker},
		{"held_by_job_wins", func(v *DutySteerView) { v.HeldByJob = true }, false, "It is your working hours"},
		{"forage_wins", func(v *DutySteerView) { v.ForageErrand = ForageErrandOwnBushes }, false, "step out to your own land"},
	}
	for _, c := range cases {
		v := base
		c.mutate(&v)
		var b strings.Builder
		renderDutySteer(&b, &v)
		got := b.String()
		if strings.Contains(got, dutySteerBatchDeferMarker) != c.wantDefer || !strings.Contains(got, c.wantText) {
			t.Errorf("%s: wantDefer=%v, want text %q, got:\n%s", c.name, c.wantDefer, c.wantText, got)
		}
		if strings.Contains(got, dutySteerFetchMarker) || strings.Contains(got, electiveErrandLine) {
			t.Errorf("%s: a supply step-out form renders beside a running batch:\n%s", c.name, got)
		}
	}
}

// TestHasWalkToSupplierMatchesRenderedBullet is the LLM-491 parity guard the
// cross-scenario invariant alone can't give: it pins each of the four
// HasWalkToSupplier() helpers against what its OWN renderer actually prints. The
// invariant only fires on a helper that returns false while a bullet renders (the
// bare stay form leaks); the OTHER drift — a helper returning true while NO bullet
// renders — merely flips the stabilizer to the permissive step-out form with
// nothing to step out for, and slips past the invariant silently. Each helper
// mirrors a different renderer's branch tree by hand, so each branch is a place the
// two can diverge. This table walks every branch and asserts helper == rendered.
func TestHasWalkToSupplierMatchesRenderedBullet(t *testing.T) {
	vendor := RestockVendor{StructureLabel: "The General Store", StructureID: "general_store"}

	t.Run("restocking", func(t *testing.T) {
		cases := []struct {
			name string
			view *RestockingView
		}{
			{"empty", &RestockingView{}},
			{"conserve", &RestockingView{BuyerCoins: 1, Conserve: true, Items: []RestockItemView{{ItemLabel: "ale", Cap: 6, Vendors: []RestockVendor{vendor}}}}},
			{"all_blocked", &RestockingView{Items: []RestockItemView{{ItemLabel: "ale", Blocked: []RestockBlockedSupplier{{StructureLabel: "The General Store", Reason: restockBlockShut}}}}}},
			{"pending_offer", &RestockingView{Items: []RestockItemView{{ItemLabel: "ale", Cap: 6, CoPresentSeller: "Josiah Thorne", PendingOfferToCoPresentSeller: true, Vendors: []RestockVendor{vendor}}}}},
			{"blocked_item", &RestockingView{Items: []RestockItemView{{ItemLabel: "ale", Blocked: []RestockBlockedSupplier{{StructureLabel: "The General Store", Reason: restockBlockNoMeans}}}}}},
			{"copresent_seller", &RestockingView{Items: []RestockItemView{{ItemLabel: "ale", Cap: 6, CoPresentSeller: "Josiah Thorne", SellerStock: 6}}}},
			{"walk_to_vendor", &RestockingView{Items: []RestockItemView{{ItemLabel: "ale", Cap: 6, Vendors: []RestockVendor{vendor}}}}},
			{"item_no_vendor_no_block", &RestockingView{Items: []RestockItemView{{ItemLabel: "ale", Cap: 6}}}},
			{"mixed_copresent_and_walk_to", &RestockingView{Items: []RestockItemView{
				{ItemLabel: "milk", Cap: 6, CoPresentSeller: "Josiah Thorne", SellerStock: 6},
				{ItemLabel: "ale", Cap: 6, Vendors: []RestockVendor{vendor}},
			}}},
		}
		for _, c := range cases {
			assertParity(t, c.name, c.view.HasWalkToSupplier(), func(b *strings.Builder) { renderRestocking(b, c.view) })
		}
	})

	t.Run("stall_repair", func(t *testing.T) {
		cases := []struct {
			name string
			view *StallRepairView
		}{
			{"hired", &StallRepairView{Hired: true, NailsNeeded: 5, NailVendors: []RestockVendor{vendor}}},
			{"enough_nails", &StallRepairView{NailsNeeded: 5, NailsHeld: 5, HasEnoughNails: true, NailVendors: []RestockVendor{vendor}}},
			{"makes_nails", &StallRepairView{NailsNeeded: 5, MakesNails: true, NailVendors: []RestockVendor{vendor}}},
			{"conserve", &StallRepairView{NailsNeeded: 5, Conserve: true, NailVendors: []RestockVendor{vendor}}},
			{"walk_to_vendor", &StallRepairView{NailsNeeded: 5, NailVendors: []RestockVendor{vendor}}},
			{"no_vendor", &StallRepairView{NailsNeeded: 5}},
		}
		for _, c := range cases {
			assertParity(t, c.name, c.view.HasWalkToSupplier(), func(b *strings.Builder) { renderStallRepair(b, c.view) })
		}
	})

	t.Run("farm_upkeep", func(t *testing.T) {
		cases := []struct {
			name string
			view *FarmUpkeepView
		}{
			{"copresent_seller", &FarmUpkeepView{ShovelsOwed: 2, ShovelsShort: 2, CoPresentSeller: "Ezekiel Crane", SellerStock: 2, ShovelVendors: []RestockVendor{vendor}}},
			{"walk_to_vendor", &FarmUpkeepView{ShovelsOwed: 2, ShovelsShort: 2, ShovelVendors: []RestockVendor{vendor}}},
			{"no_vendor", &FarmUpkeepView{ShovelsOwed: 2, ShovelsShort: 2}},
		}
		for _, c := range cases {
			assertParity(t, c.name, c.view.HasWalkToSupplier(), func(b *strings.Builder) { renderFarmUpkeep(b, c.view) })
		}
	})

	t.Run("hearth", func(t *testing.T) {
		cases := []struct {
			name string
			view *HearthView
		}{
			{"hired", &HearthView{Hired: true, WoodNeeded: 2, WoodVendors: []RestockVendor{vendor}}},
			{"enough_wood", &HearthView{WoodNeeded: 2, WoodHeld: 2, HasEnoughWood: true, WoodVendors: []RestockVendor{vendor}}},
			{"conserve", &HearthView{WoodNeeded: 2, Conserve: true, WoodVendors: []RestockVendor{vendor}}},
			{"walk_to_vendor", &HearthView{WoodNeeded: 2, WoodVendors: []RestockVendor{vendor}}},
			{"no_vendor", &HearthView{WoodNeeded: 2}},
		}
		for _, c := range cases {
			assertParity(t, c.name, c.view.HasWalkToSupplier(), func(b *strings.Builder) { renderHearth(b, c.view) })
		}
	})

	t.Run("wright_rounds", func(t *testing.T) {
		cases := []struct {
			name string
			view *WrightRoundsView
		}{
			{"call_only", &WrightRoundsView{Call: &WrightCallView{OwnerName: "Joseph Scott", Business: "The Mill", Walk: "a fair walk east", Equipment: &WrightCallService{Gear: "millstones", MaterialWord: "stone"}}}},
			{"starts_here_short_ignored", &WrightRoundsView{Start: &WrightJobView{Business: "The Mill", Gear: "millstones", Need: 1, Have: 1}, Short: &WrightMaterialBuyView{Qty: 1, Plural: "whetstones", Vendors: []RestockVendor{vendor}}}},
			{"copresent_seller", &WrightRoundsView{Short: &WrightMaterialBuyView{Qty: 1, Plural: "whetstones", CoPresentSeller: "Ezekiel Crane", SellerStock: 2, Vendors: []RestockVendor{vendor}}}},
			{"trader_has_stone", &WrightRoundsView{Short: &WrightMaterialBuyView{Qty: 1, Plural: "whetstones", TraderHasMaterial: true, Vendors: []RestockVendor{vendor}}}},
			{"walk_to_vendor", &WrightRoundsView{Short: &WrightMaterialBuyView{Qty: 1, Plural: "whetstones", Vendors: []RestockVendor{vendor}}}},
			{"blocked", &WrightRoundsView{Short: &WrightMaterialBuyView{Qty: 1, Plural: "whetstones", VendorsBlocked: true}}},
			{"no_vendor", &WrightRoundsView{Short: &WrightMaterialBuyView{Qty: 1, Plural: "whetstones"}}},
		}
		for _, c := range cases {
			assertParity(t, c.name, c.view.HasWalkToSupplier(), func(b *strings.Builder) { renderWrightRounds(b, c.view) })
		}
	})
}

// assertParity renders one view and requires HasWalkToSupplier()'s answer to equal
// whether a destination-bearing walk-to bullet actually appears in that render.
func assertParity(t *testing.T, name string, helper bool, render func(*strings.Builder)) {
	t.Helper()
	var b strings.Builder
	render(&b)
	rendered := walkToBulletRE.MatchString(b.String())
	if helper != rendered {
		t.Errorf("%s: HasWalkToSupplier()=%v but a walk-to bullet %s in the render:\n%s",
			name, helper, map[bool]string{true: "IS present", false: "is NOT present"}[rendered], b.String())
	}
}

// TestBuildStallRepairBuyNilAtPost pins the premise that lets hasAtPostSupplyErrand
// safely EXCLUDE StallRepairBuy (LLM-491): the off-post repair-buy section
// (buildStallRepairBuy) returns nil the moment the owner stands at its own worn
// business — sim.AtBusiness short-circuits it (stall_repair.go), because the at-post
// "## Your business" cue owns the buy there. AtPost in the duty steer likewise
// requires standing inside the workplace, so the two states are mutually exclusive
// and no StallRepairBuy walk-to bullet can ever accompany the at-post stabilizer. If
// this gate ever loosens, StallRepairBuy would need adding to hasAtPostSupplyErrand.
func TestBuildStallRepairBuyNilAtPost(t *testing.T) {
	start, end := 360, 1080
	now := 600
	zero := 0
	owner := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Elizabeth Ellis",
		State:             sim.StateIdle,
		Pos:               sim.WorldPos{X: 100, Y: 100}.Tile(),
		InsideStructureID: "ellis_farm",
		WorkStructureID:   "ellis_farm",
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		Coins:             39,
		Needs:             map[sim.NeedKey]int{},
		Goods:             sim.GoodsOf(map[sim.ItemKind]int{"nail": 0}),
	}
	smith := &sim.ActorSnapshot{
		Kind:            sim.KindNPCStateful,
		DisplayName:     "Ezekiel Crane",
		State:           sim.StateIdle,
		Pos:             sim.WorldPos{X: 2000, Y: 2000}.Tile(),
		WorkStructureID: "blacksmith",
		Goods:           sim.GoodsOf(map[sim.ItemKind]int{"nail": 21}),
		RestockPolicy:   producePolicy("nail", 40),
	}
	snap := &sim.Snapshot{
		LocalMinuteOfDay:          &now,
		NeedThresholds:            sim.NeedThresholds{},
		Assets:                    emptyAssetSet,
		StallWearRepairThreshold:  400,
		StallWearDegradeThreshold: 600,
		StallNailsPerRepair:       5,
		Actors:                    map[sim.ActorID]*sim.ActorSnapshot{"elizabeth": owner, "ezekiel": smith},
		Structures:                map[sim.StructureID]*sim.Structure{"ellis_farm": plainStructure("ellis_farm", "Ellis Farm"), "blacksmith": plainStructure("blacksmith", "Blacksmith")},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"ellis_farm": {ID: "ellis_farm", DisplayName: "Ellis Farm", Pos: sim.WorldPos{X: 100, Y: 100}, OwnerActorID: "elizabeth", Tags: []string{sim.TagBusiness}, Wear: 450, LoiterOffsetX: &zero, LoiterOffsetY: &zero},
		},
	}
	if v := buildStallRepairBuy(snap, "elizabeth", owner); v != nil {
		t.Fatalf("buildStallRepairBuy must be nil for an owner standing at its own worn business (the off-post section can't co-occur with AtPost), got %+v", v)
	}
}
