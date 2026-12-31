package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1099: the work in hand. The miller paid 308 coins in November for 58 jobs
// of four hours or more, each beside a running batch of about an hour, so the
// LLM-1039 idle line never showed. These pin the projection and the line.

// millWorkInHandFixture is the live miller of 2026-12-02: flour produced 5 from
// 5 wheat at 4 an hour (a 75-minute batch), cap 20, boost 50.
func millWorkInHandFixture(flour, wheat int) (*sim.Snapshot, *sim.ActorSnapshot) {
	joseph := &sim.ActorSnapshot{
		DisplayName: "Joseph Scott",
		Goods:       sim.GoodsOf(map[sim.ItemKind]int{"flour": flour, "wheat": wheat}),
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "flour", Source: sim.RestockSourceProduce, Max: 20},
			{Item: "wheat", Source: sim.RestockSourceBuy, Max: 50},
		}},
	}
	snap := &sim.Snapshot{
		LaborProduceBoostPct: 50,
		Actors:               map[sim.ActorID]*sim.ActorSnapshot{"joseph": joseph},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"flour": {OutputItem: "flour", OutputQty: 5, RateQty: 4, RatePerHours: 1, Inputs: []sim.RecipeInput{{Item: "wheat", Qty: 5}}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"flour": {Name: "flour", DisplayLabel: "Flour", DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour"},
			"wheat": {Name: "wheat", DisplayLabel: "Wheat"},
		},
	}
	soldThisWeek(snap, "joseph", "flour")
	return snap, joseph
}

// soldThisWeek records one sale of each good by the seller, a day before the
// snapshot, so that stock of it does not read as unsold (sitsUnsold).
func soldThisWeek(snap *sim.Snapshot, seller sim.ActorID, items ...sim.ItemKind) {
	if snap.PublishedAt.IsZero() {
		snap.PublishedAt = time.Date(2026, 12, 27, 12, 56, 0, 0, time.UTC)
	}
	if snap.PriceBook == nil {
		snap.PriceBook = map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{}
	}
	for _, item := range items {
		sales := sim.NewRingBuffer[sim.PriceObservation](4)
		sales.Push(sim.PriceObservation{BuyerID: "moses", Amount: 4, Qty: 1, Consumers: 1, At: snap.PublishedAt.Add(-24 * time.Hour)})
		snap.PriceBook[sim.PriceBookKey{SellerID: seller, Item: item}] = sales
	}
}

func TestWorkInHand_RunningBatchTakesTheRoom(t *testing.T) {
	// The live state: 15 flour on hand and a 5-flour batch running, so the bins
	// are at the cap of 20 when it lands, and the 13 wheat start nothing more.
	snap, joseph := millWorkInHandFixture(15, 13)
	joseph.ProductionItem = "flour"
	joseph.ProductionBatchQty = 5
	joseph.ProductionRemainingSeconds = 3675
	v := buildIdleHand(snap, "joseph", joseph)
	if v == nil || v.InHand == nil {
		t.Fatalf("want the work-in-hand view, got %+v", v)
	}
	if len(v.InHand.More) != 0 {
		t.Fatalf("no batch fits after the running one, got %+v", v.InHand.More)
	}
	// 3675 s = 61 min alone; 3675 × 100 / 150 = 2450 s = 41 min with a hand.
	if v.InHand.AloneMinutes != 61 || v.InHand.WithHandMinutes != 41 {
		t.Fatalf("minutes: got alone %d, with hand %d", v.InHand.AloneMinutes, v.InHand.WithHandMinutes)
	}
	want := "The batch of flour now in the works is all the work in hand: about 1 hour 1 minute on your own, or about 41 minutes with a hand helping. After that there is no batch a hand could speed up.\n"
	if got := renderIdleHandText(v); got != want {
		t.Fatalf("line:\n got %q\nwant %q", got, want)
	}
}

func TestWorkInHand_RunningBatchAndMore(t *testing.T) {
	// 5 flour + 5 running = 10; then 15 and 20 fit, a third would not (25).
	// 13 wheat cover two batches. 30 min running + 2 × 75 = 180 min.
	snap, joseph := millWorkInHandFixture(5, 13)
	joseph.ProductionItem = "flour"
	joseph.ProductionBatchQty = 5
	joseph.ProductionRemainingSeconds = 1800
	v := buildIdleHand(snap, "joseph", joseph)
	if v == nil || v.InHand == nil || len(v.InHand.More) != 1 || v.InHand.More[0].Batches != 2 {
		t.Fatalf("want 2 more batches of flour, got %+v", v)
	}
	if v.InHand.AloneMinutes != 180 || v.InHand.WithHandMinutes != 120 {
		t.Fatalf("minutes: got alone %d, with hand %d", v.InHand.AloneMinutes, v.InHand.WithHandMinutes)
	}
	want := "The batch of flour now in the works, and the 2 more batches of flour your makings and store room allow, are all the work in hand: about 3 hours on your own, or about 2 hours with a hand helping. After that there is no batch a hand could speed up.\n"
	if got := renderIdleHandText(v); got != want {
		t.Fatalf("line:\n got %q\nwant %q", got, want)
	}
}

func TestWorkInHand_NoBatchRunningOneCanStart(t *testing.T) {
	// The miller_room_for_a_batch golden's stores: 13 flour (a batch fits, 18;
	// a second would not), 14 wheat.
	snap, joseph := millWorkInHandFixture(13, 14)
	v := buildIdleHand(snap, "joseph", joseph)
	want := "The 1 batch of flour your makings and store room allow is all the work in hand: about 1 hour 15 minutes on your own, or about 50 minutes with a hand helping. After that there is no batch a hand could speed up.\n"
	if got := renderIdleHandText(v); got != want {
		t.Fatalf("line:\n got %q\nwant %q", got, want)
	}
}

func TestWorkInHand_SharedInputGivesTheMostItCanBe(t *testing.T) {
	// Nails (1 iron, 1 hour) and shovels (2 iron, 2 hours) share 3 iron: 3 batches
	// of nails or 1 of shovels, but not all four. Each is counted on the whole of
	// the iron: 3 + 2 = 5 hours, more than any order of work can come to, and the
	// line says "at most".
	snap, smith := idleHandFixture(map[sim.ItemKind]int{"iron": 3})
	smith.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "nail", Source: sim.RestockSourceProduce, Max: 40},
		{Item: "shovel", Source: sim.RestockSourceProduce, Max: 10},
	}}
	want := "As many of the 3 batches of nails and 1 batch of shovels as your makings stretch to are all the work in hand: " +
		"at most about 5 hours on your own, or about 3 hours 20 minutes with a hand helping. After that there is no batch a hand could speed up.\n"
	if got := renderIdleHandText(buildIdleHand(snap, "ezekiel", smith)); got != want {
		t.Fatalf("line:\n got %q\nwant %q", got, want)
	}
	// Iron for all of them: the sum is exact again, and the line says so.
	smith.Goods.Set("iron", 5)
	smith.RestockPolicy.Restock[0].Max, smith.RestockPolicy.Restock[1].Max = 30, 2
	v := buildIdleHand(snap, "ezekiel", smith)
	if v == nil || v.InHand == nil || v.InHand.AtMost || v.InHand.AloneMinutes != 300 {
		t.Fatalf("5 iron cover 3 nail batches and 1 of shovels: want 300 exact minutes, got %+v", v)
	}
}

func TestWorkInHand_IndependentGoodsAddUp(t *testing.T) {
	// Nails from iron, shovels from oak: no shared input, so the batches of each
	// are fixed and add up. 2 iron = 2 nail batches (2 h); 4 oak = 2 shovel
	// batches (4 h; the cap of 4 allows 2). 360 minutes alone, 360 × 100 / 150 =
	// 240 with a hand.
	snap, smith := idleHandFixture(map[sim.ItemKind]int{"iron": 2, "oak": 4})
	snap.Recipes["shovel"] = &sim.ItemRecipe{OutputItem: "shovel", OutputQty: 2, RateQty: 1, RatePerHours: 1, Inputs: []sim.RecipeInput{{Item: "oak", Qty: 2}}}
	snap.ItemKinds["oak"] = &sim.ItemKindDef{Name: "oak", DisplayLabel: "Oak"}
	smith.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "nail", Source: sim.RestockSourceProduce, Max: 40},
		{Item: "shovel", Source: sim.RestockSourceProduce, Max: 4},
	}}
	v := buildIdleHand(snap, "ezekiel", smith)
	if v == nil || v.InHand == nil || len(v.InHand.More) != 2 ||
		v.InHand.More[0].Batches != 2 || v.InHand.More[1].Batches != 2 {
		t.Fatalf("want 2 nail and 2 shovel batches, got %+v", v)
	}
	if v.InHand.AloneMinutes != 360 || v.InHand.WithHandMinutes != 240 {
		t.Fatalf("minutes: got alone %d, with hand %d", v.InHand.AloneMinutes, v.InHand.WithHandMinutes)
	}
	if smith.Goods.Count("iron") != 2 || smith.Goods.Count("oak") != 4 {
		t.Fatalf("the projection changed the snapshot's inventory: %+v", smith.Goods.Counts())
	}
}

func TestWorkInHand_StaleProductionMarkerIsNotRunning(t *testing.T) {
	// A marker with no seconds left lands on the next sweep: it is not a batch a
	// hand could hurry, and its output is not yet in the stores. Full bins
	// (flour 18 of 20) then give the idle line, not a work-in-hand line.
	snap, joseph := millWorkInHandFixture(18, 14)
	joseph.ProductionItem = "flour"
	joseph.ProductionBatchQty = 5
	joseph.ProductionRemainingSeconds = 0
	v := buildIdleHand(snap, "joseph", joseph)
	if v == nil || v.InHand != nil || len(v.Full) != 1 {
		t.Fatalf("stale marker, full bins: want the idle view, got %+v", v)
	}
}

func TestWorkInHand_RunningGoodOffPolicyStillCounts(t *testing.T) {
	// A batch whose good has left the policy still runs, and a hand still speeds
	// it: the line names it.
	snap, joseph := millWorkInHandFixture(0, 0)
	joseph.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "wheat", Source: sim.RestockSourceBuy, Max: 50}}}
	joseph.ProductionItem = "flour"
	joseph.ProductionBatchQty = 5
	joseph.ProductionRemainingSeconds = 1200
	v := buildIdleHand(snap, "joseph", joseph)
	if v == nil || v.InHand == nil || v.InHand.Running != "flour" || v.InHand.AloneMinutes != 20 {
		t.Fatalf("want the running flour batch, got %+v", v)
	}
}

func TestWorkInHand_DegradedBusinessGivesNoLine(t *testing.T) {
	// A degraded business produces at a sapped rate the estimate does not model.
	snap, joseph := millWorkInHandFixture(13, 14)
	stall := wornStallFixture("joseph", 300)
	snap.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{stall.ID: stall}
	snap.StallWearRepairThreshold = 180
	snap.StallWearDegradeThreshold = 270
	snap.StallDegradedProducePct = 50
	if v := buildWorkInHand(snap, "joseph", joseph); v != nil {
		t.Fatalf("degraded business: want nil, got %+v", v)
	}
}

func TestWorkInHand_DurableToolIsNotUsedUp(t *testing.T) {
	// A skillet is a durable tool (worn, not consumed, by a batch). One skillet
	// and 4 meat allow two batches; consuming the skillet would allow one.
	snap, _ := millWorkInHandFixture(0, 0)
	cook := &sim.ActorSnapshot{
		DisplayName: "John Ellis",
		Goods:       sim.GoodsOf(map[sim.ItemKind]int{"skillet": 1, "meat": 4}),
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "fried_meat", Source: sim.RestockSourceProduce, Max: 20},
		}},
	}
	snap.Actors["john"] = cook
	snap.Recipes["fried_meat"] = &sim.ItemRecipe{OutputItem: "fried_meat", OutputQty: 2, RateQty: 4, RatePerHours: 1,
		Inputs: []sim.RecipeInput{{Item: "meat", Qty: 2}, {Item: "skillet", Qty: 1}}}
	snap.ItemKinds["fried_meat"] = &sim.ItemKindDef{Name: "fried_meat", DisplayLabel: "Fried meat"}
	snap.ItemKinds["skillet"] = &sim.ItemKindDef{Name: "skillet", DisplayLabel: "Skillet", DurabilityUses: 10}
	snap.ItemKinds["meat"] = &sim.ItemKindDef{Name: "meat", DisplayLabel: "Meat"}
	v := buildIdleHand(snap, "john", cook)
	if v == nil || v.InHand == nil || len(v.InHand.More) != 1 || v.InHand.More[0].Batches != 2 {
		t.Fatalf("want 2 batches (the skillet stays), got %+v", v)
	}
}

func TestWorkInHand_HandAlreadyWorkingMeansNoLine(t *testing.T) {
	// "On your own" would be false while a hand is at work for him.
	snap, joseph := millWorkInHandFixture(13, 14)
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{
		1: {ID: 1, WorkerID: "silence", EmployerID: "joseph", State: sim.LaborStateWorking, DurationMin: 240},
	}
	if v := buildIdleHand(snap, "joseph", joseph); v != nil {
		t.Fatalf("a hand is already working: want nil, got %+v", v)
	}
	// Another keeper's hand does not count.
	snap.LaborLedger[1].EmployerID = "hannah"
	if v := buildIdleHand(snap, "joseph", joseph); v == nil || v.InHand == nil {
		t.Fatalf("another keeper's hand: want the work-in-hand view, got %+v", v)
	}
}

func TestWorkInHand_BoostOffMeansNoLine(t *testing.T) {
	snap, joseph := millWorkInHandFixture(13, 14)
	snap.LaborProduceBoostPct = 0
	if v := buildIdleHand(snap, "joseph", joseph); v != nil {
		t.Fatalf("boost off: a hand speeds nothing and there is no figure to give, want nil, got %+v", v)
	}
}

func TestWorkInHand_ShowsOnlyWhenShorterThanTheJob(t *testing.T) {
	// The gate reads unrounded seconds: 239 m 40 s reads "about 4 hours" but is
	// shorter than a 240-minute job.
	cases := []struct {
		withHandSeconds int64
		want            bool
	}{
		{240*60 - 20, true},  // just below
		{240 * 60, false},    // exactly at: the hand finishes as the job ends
		{240*60 + 20, false}, // just above
	}
	for _, c := range cases {
		v := &IdleHandView{InHand: &WorkInHand{Running: "flour", AloneMinutes: 360, WithHandMinutes: wholeMinutes(c.withHandSeconds), WithHandSeconds: c.withHandSeconds}}
		if got := idleHandShows(v, 240); got != c.want {
			t.Errorf("%d s of work against a 240-minute job: shows %v, want %v", c.withHandSeconds, got, c.want)
		}
		var b strings.Builder
		renderIdleHand(&b, v, 240)
		if (b.Len() > 0) != c.want {
			t.Errorf("%d s: render must follow idleHandShows, wrote %q", c.withHandSeconds, b.String())
		}
	}
	// The idle line ignores the job length.
	if !idleHandShows(&IdleHandView{Full: []string{"flour"}}, 0) {
		t.Fatal("the idle line shows for any hire")
	}
}

func TestIdleHandInOffers_NeedsAHandOffer(t *testing.T) {
	idle := &IdleHandView{Full: []string{"flour"}}
	asked := []LaborOfferView{{LaborID: 1, Employer: "hannah", EmployerInitiated: true, DurationMin: 480}}
	if idleHandInOffers(idle, asked) {
		t.Fatal("an offer in which the subject would be the worker carries no line")
	}
	short := &IdleHandView{InHand: &WorkInHand{Running: "flour", AloneMinutes: 61, WithHandMinutes: 41, WithHandSeconds: 2450}}
	offered := []LaborOfferView{{LaborID: 2, Worker: "silence", DurationMin: 240}}
	if !idleHandInOffers(short, offered) {
		t.Fatal("41 minutes of work against a 240-minute offer: want the line in the offers section")
	}
	long := &IdleHandView{InHand: &WorkInHand{Running: "flour", AloneMinutes: 600, WithHandMinutes: 400, WithHandSeconds: 400 * 60}}
	if idleHandInOffers(long, offered) {
		t.Fatal("400 minutes of work outlasts the 240-minute offer: want no line")
	}
}

func TestIdleHandInOffers_LongestHandOfferDecides(t *testing.T) {
	// 300 minutes of work: shorter than the 480-minute hand offer, longer than the
	// 240-minute one. The longest hand offer decides; the 480-minute offer in
	// which the subject would be the worker does not count.
	v := &IdleHandView{InHand: &WorkInHand{Running: "flour", AloneMinutes: 450, WithHandMinutes: 300, WithHandSeconds: 300 * 60}}
	mixed := []LaborOfferView{
		{LaborID: 1, Worker: "silence", DurationMin: 240},
		{LaborID: 2, Worker: "anne", DurationMin: 480},
		{LaborID: 3, Employer: "hannah", EmployerInitiated: true, DurationMin: 480},
	}
	if got := longestHandOffer(mixed); got != 480 {
		t.Fatalf("longest hand offer: got %d, want 480", got)
	}
	if !idleHandInOffers(v, mixed) {
		t.Fatal("300 minutes of work against a 480-minute hand offer: want the line in the offers section")
	}
	onlyShort := []LaborOfferView{mixed[0], mixed[2]}
	if idleHandInOffers(v, onlyShort) {
		t.Fatal("the subject-as-worker offer must not lengthen the hand offers: want no line")
	}
	// The section prints it once, under the header; the offer_work cue then
	// gets nil from the caller (renderPayload), so the line is not repeated.
	var b strings.Builder
	renderLaborOffersIdle(&b, mixed, 50, true, v, func(id sim.ActorID) string { return string(id) }, itemNouns{})
	if n := strings.Count(b.String(), "all the work in hand"); n != 1 {
		t.Fatalf("offers section: line renders %d times, want 1:\n%s", n, b.String())
	}
}

func TestWorkInHand_ToolWithOneUseLeft(t *testing.T) {
	// One skillet with 1 use left (durability 10) and 6 meat: the first batch
	// wears it out and it leaves the stores, so only one batch is in hand.
	snap, _ := millWorkInHandFixture(0, 0)
	cook := &sim.ActorSnapshot{
		DisplayName: "John Ellis",
		Goods:       sim.GoodsOf(map[sim.ItemKind]int{"skillet": 1, "meat": 6}).WithToolWear(map[sim.ItemKind]int{"skillet": 1}),
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "fried_meat", Source: sim.RestockSourceProduce, Max: 20},
		}},
	}
	snap.Actors["john"] = cook
	snap.Recipes["fried_meat"] = &sim.ItemRecipe{OutputItem: "fried_meat", OutputQty: 2, RateQty: 4, RatePerHours: 1,
		Inputs: []sim.RecipeInput{{Item: "meat", Qty: 2}, {Item: "skillet", Qty: 1}}}
	snap.ItemKinds["fried_meat"] = &sim.ItemKindDef{Name: "fried_meat", DisplayLabel: "Fried meat"}
	snap.ItemKinds["skillet"] = &sim.ItemKindDef{Name: "skillet", DisplayLabel: "Skillet", DurabilityUses: 10}
	snap.ItemKinds["meat"] = &sim.ItemKindDef{Name: "meat", DisplayLabel: "Meat"}
	v := buildIdleHand(snap, "john", cook)
	if v == nil || v.InHand == nil || len(v.InHand.More) != 1 || v.InHand.More[0].Batches != 1 {
		t.Fatalf("want 1 batch (the skillet breaks on it), got %+v", v)
	}
	// A second, fresh skillet carries the rest: 1 + 10 uses, meat for 3 batches.
	cook.Goods.Set("skillet", 2)
	v = buildIdleHand(snap, "john", cook)
	if v == nil || v.InHand == nil || v.InHand.More[0].Batches != 3 {
		t.Fatalf("want 3 batches (meat runs out first), got %+v", v)
	}
}

func TestWorkInHand_ChainedGoodsGiveNoLine(t *testing.T) {
	// Bread needs flour, which the same keeper makes: every batch of bread makes
	// room for more flour, so the room now is no bound on the work. The same
	// rule covers a durable tool the keeper makes for his own use.
	snap, joseph := millWorkInHandFixture(0, 5)
	joseph.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "bread", Source: sim.RestockSourceProduce, Max: 20},
		{Item: "flour", Source: sim.RestockSourceProduce, Max: 20},
	}}
	snap.Recipes["bread"] = &sim.ItemRecipe{OutputItem: "bread", OutputQty: 5, RateQty: 4, RatePerHours: 1,
		Inputs: []sim.RecipeInput{{Item: "flour", Qty: 2}}}
	snap.ItemKinds["bread"] = &sim.ItemKindDef{Name: "bread", DisplayLabel: "Bread", DisplayLabelPlural: "loaves"}
	if v := buildIdleHand(snap, "joseph", joseph); v != nil {
		t.Fatalf("chained goods: want nil, got %+v", v)
	}
}

func TestWorkInHand_ExactlyTheLongestHireGivesNoLine(t *testing.T) {
	// A one-hour batch is 40 minutes with a hand at boost 50. 12 batches = 480
	// minutes with a hand, exactly the longest hire: nil. 11 = 440: a line.
	snap, joseph := millWorkInHandFixture(0, 12)
	joseph.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "flour", Source: sim.RestockSourceProduce}}}
	snap.Recipes["flour"] = &sim.ItemRecipe{OutputItem: "flour", OutputQty: 1, RateQty: 1, RatePerHours: 1, Inputs: []sim.RecipeInput{{Item: "wheat", Qty: 1}}}
	if v := buildIdleHand(snap, "joseph", joseph); v != nil {
		t.Fatalf("480 minutes with a hand: want nil, got %+v", v.InHand)
	}
	joseph.Goods.Set("wheat", 11)
	if v := buildIdleHand(snap, "joseph", joseph); v == nil || v.InHand == nil || v.InHand.WithHandMinutes != 440 {
		t.Fatalf("440 minutes with a hand: want the line, got %+v", v)
	}
}

func TestWorkInHand_BackstopGivesNoLine(t *testing.T) {
	// A one-second batch (3600 a hour, 1 per batch): 2000 wheat would be 2000
	// batches, far under the time limit, so the 1000-batch backstop stops the
	// projection first, and a stopped projection makes no claim.
	snap, joseph := millWorkInHandFixture(0, 2000)
	joseph.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "flour", Source: sim.RestockSourceProduce}}}
	snap.Recipes["flour"] = &sim.ItemRecipe{OutputItem: "flour", OutputQty: 1, RateQty: 3600, RatePerHours: 1, Inputs: []sim.RecipeInput{{Item: "wheat", Qty: 1}}}
	if v := buildIdleHand(snap, "joseph", joseph); v != nil {
		t.Fatalf("backstop hit: want nil, got %+v", v.InHand)
	}
	// 500 wheat: 500 seconds of work, under the backstop — the line.
	joseph.Goods.Set("wheat", 500)
	if v := buildIdleHand(snap, "joseph", joseph); v == nil || v.InHand == nil {
		t.Fatalf("500 one-second batches: want the line, got %+v", v)
	}
}

func TestWorkInHand_WorkOutlastingTheLongestHireGivesNoLine(t *testing.T) {
	// 50 wheat, uncapped flour: 10 batches of 75 minutes = 750 minutes alone,
	// 500 with a hand — past the longest hire (480), so no line could ever show.
	snap, joseph := millWorkInHandFixture(0, 50)
	joseph.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "flour", Source: sim.RestockSourceProduce}}}
	if v := buildIdleHand(snap, "joseph", joseph); v != nil {
		t.Fatalf("work outlasts any hire: want nil, got %+v", v.InHand)
	}
	// 40 wheat: 8 batches, 600 alone, 400 with a hand — a line for a 480 hire.
	joseph.Goods.Set("wheat", 40)
	v := buildIdleHand(snap, "joseph", joseph)
	if v == nil || v.InHand == nil || v.InHand.WithHandMinutes != 400 {
		t.Fatalf("want 400 minutes with a hand, got %+v", v)
	}
}
