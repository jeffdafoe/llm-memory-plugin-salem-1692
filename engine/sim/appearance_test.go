package sim

import (
	"testing"
	"time"
)

func appearanceSnap(minute int) *Snapshot {
	return &Snapshot{
		VillageObjects: map[VillageObjectID]*VillageObject{
			"tavern": {Tags: []string{"business", "lodging", "tavern"}},
			"mill":   {Tags: []string{"business"}},
			// Wholesaler-tagged like the Mill, with clothes of its own.
			"bloomery": {Tags: []string{"business", TagWholesaler, "bloomery"}},
		},
		PublishedAt:                   time.Date(1692, 6, 1, 12, 0, 0, 0, time.UTC),
		LocalMinuteOfDay:              &minute,
		GarmentThreadbareFractionX100: 20,
		ItemKinds: map[ItemKind]*ItemKindDef{
			"vest":  {Name: "vest", WearMinutes: 100},
			"shirt": {Name: "shirt", WearMinutes: 100},
			"cloak": {Name: "cloak", WearMinutes: 100, Capabilities: []string{CapabilityWarms}},
		},
	}
}

func TestSnapshotAppearance_WorkClothes(t *testing.T) {
	start, end := 900, 180 // the tavern's hours: past midnight
	later := appearanceSnap(0).PublishedAt.Add(time.Hour)
	for _, c := range []struct {
		name   string
		minute int
		change func(*ActorSnapshot)
		want   string
	}{
		{"in hours", 1000, nil, "tavern"},
		{"after midnight", 100, nil, "tavern"},
		{"out of hours", 600, nil, ""},
		{"asleep in hours", 1000, func(a *ActorSnapshot) { a.State = StateSleeping }, ""},
		{"on a break", 1000, func(a *ActorSnapshot) { a.State = StateResting }, ""},
		{"closed early", 1000, func(a *ActorSnapshot) { a.ClosedUntil = &later }, ""},
		{"hours but no post", 1000, func(a *ActorSnapshot) { a.WorkStructureID = "" }, ""},
		{"a post with no such clothes", 1000, func(a *ActorSnapshot) { a.WorkStructureID = "mill" }, ""},
		{"the bloomery", 1000, func(a *ActorSnapshot) { a.WorkStructureID = "bloomery" }, "bloomery"},
		{"a player", 1000, func(a *ActorSnapshot) { a.Kind = KindPC }, ""},
	} {
		a := &ActorSnapshot{Kind: KindNPCStateful, WorkStructureID: "tavern", ScheduleStartMin: &start, ScheduleEndMin: &end}
		if c.change != nil {
			c.change(a)
		}
		if got := SnapshotAppearance(appearanceSnap(c.minute), "a", a).WorkClothes; got != c.want {
			t.Errorf("%s: work clothes %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSnapshotAppearance_Clothes(t *testing.T) {
	for _, c := range []struct {
		name string
		inv  map[ItemKind]int
		left map[ItemKind]int
		post StructureID
		want ClothesWear
	}{
		{"fresh", map[ItemKind]int{"vest": 1}, nil, "", ClothesSound},
		{"half gone is still sound", map[ItemKind]int{"vest": 1}, map[ItemKind]int{"vest": 50}, "", ClothesSound},
		{"under half", map[ItemKind]int{"vest": 1}, map[ItemKind]int{"vest": 49}, "", ClothesWorn},
		{"the last fifth", map[ItemKind]int{"vest": 1}, map[ItemKind]int{"vest": 19}, "", ClothesThreadbare},
		{"a spare does not hide it", map[ItemKind]int{"vest": 2}, map[ItemKind]int{"vest": 19}, "", ClothesThreadbare},
		{"the most worn shows", map[ItemKind]int{"vest": 1, "shirt": 1}, map[ItemKind]int{"shirt": 30}, "", ClothesWorn},
		{"a cloak is not day clothes", map[ItemKind]int{"vest": 1, "cloak": 1}, map[ItemKind]int{"cloak": 5}, "", ClothesSound},
		{"none, no post: not kept track of", nil, nil, "", ClothesSound},
		{"none, with a post: worn out", nil, nil, "tavern", ClothesThreadbare},
	} {
		a := &ActorSnapshot{Kind: KindNPCStateful, WorkStructureID: c.post, Goods: GoodsOf(c.inv).WithWear(c.left)}
		if got := SnapshotAppearance(appearanceSnap(0), "a", a).Clothes; got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// A visiting clothier's stock is not what he has on.
	factor := &ActorSnapshot{Kind: KindNPCShared, VisitorState: &VisitorState{Trade: &TradeErrand{}},
		Goods: GoodsOf(map[ItemKind]int{"vest": 1}).WithWear(map[ItemKind]int{"vest": 5})}
	if got := SnapshotAppearance(appearanceSnap(0), "a", factor).Clothes; got != ClothesSound {
		t.Errorf("a clothing seller: %v, want sound", got)
	}
}

// Each change is announced once.
func TestAnnounceAppearances(t *testing.T) {
	start, end := 0, 1000
	snap := appearanceSnap(500)
	snap.Actors = map[ActorID]*ActorSnapshot{
		"john": {Kind: KindNPCStateful, WorkStructureID: "tavern", ScheduleStartMin: &start, ScheduleEndMin: &end, Goods: GoodsOf(map[ItemKind]int{"vest": 1})},
		"idle": {Kind: KindNPCStateful},
	}
	w := &World{}
	w.published.Store(snap)
	var got []ActorID
	w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
		if e, ok := evt.(*NPCAppearanceChanged); ok {
			got = append(got, e.ActorID)
		}
	}))
	run := func() int {
		n, err := AnnounceAppearances().Fn(w)
		if err != nil {
			t.Fatal(err)
		}
		return n.(int)
	}
	if n := run(); n != 1 || len(got) != 1 || got[0] != "john" {
		t.Fatalf("first: %d changes, %v", n, got)
	}
	if n := run(); n != 0 {
		t.Fatalf("nothing changed, %d announced", n)
	}
	*snap.LocalMinuteOfDay = 1200 // off at the end of the day
	if n := run(); n != 1 {
		t.Fatalf("shift over: %d changes, want 1", n)
	}
}

// What somebody is making shows only while the work on it goes forward: awake, inside
// their own workplace (LLM-1561).
func TestSnapshotAppearance_Making(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*ActorSnapshot)
		want   ItemKind
	}{
		{"at work", func(*ActorSnapshot) {}, "cider_keg"},
		{"no batch on", func(a *ActorSnapshot) { a.ProductionItem = "" }, ""},
		{"stepped out", func(a *ActorSnapshot) { a.InsideStructureID = "" }, ""},
		{"at somebody else's", func(a *ActorSnapshot) { a.InsideStructureID = "inn" }, ""},
		{"asleep", func(a *ActorSnapshot) { a.State = StateSleeping }, ""},
		{"resting", func(a *ActorSnapshot) { a.State = StateResting }, ""},
		{"a player", func(a *ActorSnapshot) { a.Kind = KindPC }, ""},
	} {
		a := &ActorSnapshot{Kind: KindNPCStateful, WorkStructureID: "mill", InsideStructureID: "mill", ProductionItem: "cider_keg"}
		c.change(a)
		if got := SnapshotAppearance(appearanceSnap(720), "a", a).Making; got != c.want {
			t.Errorf("%s: making %q, want %q", c.name, got, c.want)
		}
	}
}

// With two makers at the workplace, a hand of one who makes nothing is always seen at the
// same one's work, whatever order the map gives them in.
func TestSnapshotAppearance_MakingBesideTwoMakers(t *testing.T) {
	snap := appearanceSnap(720)
	maker := func(item ItemKind) *ActorSnapshot {
		return &ActorSnapshot{Kind: KindNPCStateful, WorkStructureID: "mill", InsideStructureID: "mill", ProductionItem: item}
	}
	snap.Actors = map[ActorID]*ActorSnapshot{"b": maker("cider"), "a": maker("cider_keg"), "c": maker("vinegar"), "enos": maker("")}
	for i := 0; i < 50; i++ {
		if got := makingBesideHand(snap, "enos", "mill"); got != "cider_keg" {
			t.Fatalf("making %q, want cider_keg", got)
		}
	}
}

// A hired hand helps to make what the keeper beside them makes; a customer does not.
func TestSnapshotAppearance_MakingAsAHiredHand(t *testing.T) {
	until := time.Now().Add(time.Hour)
	for _, c := range []struct {
		name   string
		change func(hand, keeper *ActorSnapshot, job *LaborOffer)
		want   ItemKind
	}{
		{"hired and at work", func(_, _ *ActorSnapshot, _ *LaborOffer) {}, "cider_keg"},
		{"a customer", func(hand, _ *ActorSnapshot, job *LaborOffer) { hand.State, job.WorkerID = StateIdle, "other" }, ""},
		{"hired by somebody else", func(_, _ *ActorSnapshot, job *LaborOffer) { job.EmployerID = "hannah" }, ""},
		{"hired by one who only fetches the apples", func(_, _ *ActorSnapshot, job *LaborOffer) { job.EmployerID = "enos" }, "cider_keg"},
		{"the keeper is out", func(_, keeper *ActorSnapshot, _ *LaborOffer) { keeper.InsideStructureID = "" }, ""},
		{"no batch on", func(_, keeper *ActorSnapshot, _ *LaborOffer) { keeper.ProductionItem = "" }, ""},
		{"on an errand", func(hand, _ *ActorSnapshot, _ *LaborOffer) { hand.InsideStructureID = "" }, ""},
	} {
		hand := &ActorSnapshot{Kind: KindNPCStateful, State: StateLaboring, InsideStructureID: "mill"}
		keeper := &ActorSnapshot{Kind: KindNPCStateful, WorkStructureID: "mill", InsideStructureID: "mill", ProductionItem: "cider_keg"}
		job := &LaborOffer{ID: 1, WorkerID: "jerusha", EmployerID: "reuben", State: LaborStateWorking, WorkingUntil: &until}
		c.change(hand, keeper, job)
		snap := appearanceSnap(720)
		// Hannah is busy with a batch of her own, at the Inn.
		hannah := &ActorSnapshot{Kind: KindNPCStateful, WorkStructureID: "inn", InsideStructureID: "inn", ProductionItem: "porridge"}
		snap.Actors = map[ActorID]*ActorSnapshot{"jerusha": hand, "reuben": keeper, "hannah": hannah,
			"enos": {Kind: KindNPCStateful, WorkStructureID: "mill", InsideStructureID: "mill"}}
		snap.LaborLedger = map[LaborID]*LaborOffer{1: job}
		if got := SnapshotAppearance(snap, "jerusha", hand).Making; got != c.want {
			t.Errorf("%s: making %q, want %q", c.name, got, c.want)
		}
	}
}
