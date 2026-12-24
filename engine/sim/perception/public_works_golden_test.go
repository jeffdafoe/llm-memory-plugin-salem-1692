package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// public_works_golden_test.go — golden scenarios + a cross-scenario invariant for
// LLM-654 public works: a broken well, the hand's "## The town's works" bounty
// (walk-to, then call repair at the well), the constable's standing fact, the
// empty-chest silence, and a thirsty villager who is never offered the broken
// well. Registered into perceptionScenarios so TestPerceptionGoldens covers them
// and the terminal-verb invariant sweeps their imperatives.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "hand_hears_of_broken_well",
			summary: "LLM-654: the well by the Mill is broken and the chest can pay. Anne, a worker at home across " +
				"the village, gets '## The town's works': the windlass is down, the town pays 12 coins, about an hour " +
				"of work, no nails — and a walk-to by bearing and id. It names no second tool (repair is offered only " +
				"at the well).",
			build: handHearsOfBrokenWellScenario,
		},
		perceptionScenario{
			name: "hand_at_broken_well_offered_repair",
			summary: "LLM-654: Anne stands at the broken well. The cue switches to the act-now line — call repair " +
				"and stay put — the same signal that hands her the repair tool.",
			build: handAtBrokenWellScenario,
		},
		perceptionScenario{
			name: "constable_knows_the_well_is_broken",
			summary: "LLM-654: Gideon the constable hears the standing fact — the well is broken and the town has " +
				"posted 12 coins for the mending, open to any hand. No imperative, no tool: he hires no one.",
			build: constableKnowsWellIsBrokenScenario,
		},
		perceptionScenario{
			name: "hand_broken_well_chest_cannot_pay",
			summary: "LLM-654: the same broken well, but the chest holds less than bounty + reserve. The hand hears " +
				"nothing of it — the town cannot pay, so there is no work on offer.",
			build: handBrokenWellChestLowScenario,
		},
		perceptionScenario{
			name: "thirsty_villager_passes_a_broken_well",
			summary: "LLM-654: thirsty Joseph (not a worker) stands beside the broken well. His drink options list " +
				"only the sound well across the village — the broken one is never offered — and he hears no bounty.",
			build: thirstyVillagerPassesBrokenWellScenario,
		},
		perceptionScenario{
			name: "hand_hears_of_storm_damaged_shop",
			summary: "LLM-675: a storm has torn at the General Store (both wells sound). Anne, a worker at home, " +
				"hears it under '## The town's works': it takes in no new stock until mended, the town pays 25 coins " +
				"for about two hours of work, no nails — and a walk-to by the store's id. No second tool.",
			build: handHearsOfDamagedShopScenario,
		},
		perceptionScenario{
			name: "hand_in_damaged_shop_offered_repair",
			summary: "LLM-675: Anne stands inside the damaged General Store. The cue names only that site and " +
				"switches to 'Call repair' — the signal that hands her the repair tool.",
			build: handInDamagedShopScenario,
		},
		perceptionScenario{
			name: "hand_in_damaged_shop_promised_work_soon",
			summary: "LLM-1522: the same, but Anne has promised Gideon work at the Meeting House in 30 minutes, and the mending " +
				"takes 2 hours. The golden pins the promise and its hour, and that the town's work is not offered.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return handInDamagedShopPromised(30 * time.Minute), pwAnne, nil
			},
		},
		perceptionScenario{
			name: "hand_in_damaged_shop_promised_work_later",
			summary: "LLM-1522: the same with the job 3 hours off. The mending ends before it, so the golden pins 'Call repair' " +
				"beside the promise.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return handInDamagedShopPromised(3 * time.Hour), pwAnne, nil
			},
		},
		perceptionScenario{
			name: "keeper_of_damaged_shop_hears_town_pays",
			summary: "LLM-675: Josiah keeps the storm-damaged General Store and stands in it. He is told what the " +
				"storm did, that he can take in no new shelf stock and works slowly until it is mended, and that the " +
				"town pays a hand 25 coins — the work is not his. No repair tool, no '## Your business' mend.",
			build: keeperOfDamagedShopScenario,
		},
		perceptionScenario{
			name: "constable_knows_shop_and_well_are_damaged",
			summary: "LLM-675: the mill well is broken and the General Store damaged at once. Gideon hears both " +
				"standing facts, each with the bounty the town has posted — 12 for the well, 25 for the store.",
			build: constableKnowsShopAndWellScenario,
		},
		perceptionScenario{
			name: "hand_after_shop_mended_hears_nothing",
			summary: "LLM-675: the General Store has been mended and both wells are sound. Anne hears nothing of " +
				"the town's works.",
			build: handAfterShopMendedScenario,
		},
		perceptionScenario{
			name: "hand_hears_of_fallen_tree_on_road",
			summary: "LLM-677: a fallen maple lies across the road by the Mill (both wells sound). Anne, a worker at home, " +
				"hears it under '## The town's works': walkers must go around it until it is cleared, the town pays 10 " +
				"coins to whoever clears it, about an hour of work — and a walk-to by the tree's id. No second tool.",
			build: handHearsOfFallenTreeScenario,
		},
		perceptionScenario{
			name: "hand_at_fallen_tree_offered_repair",
			summary: "LLM-677: Anne stands on the road just south of the fallen maple, at its loiter pin (LLM-1239). The cue names " +
				"only that site and switches to 'Call repair' — the signal that hands her the repair tool.",
			build: handAtFallenTreeScenario,
		},
		perceptionScenario{
			name: "constable_knows_the_road_is_blocked",
			summary: "LLM-677: Gideon hears the standing fact — a fallen maple lies across the road by the Mill, and the " +
				"town has posted 10 coins for the clearing, open to any hand. No imperative, no tool.",
			build: constableKnowsRoadIsBlockedScenario,
		},
		perceptionScenario{
			name: "constable_in_damaged_shop_with_a_hand_hires_no_one",
			summary: "Gideon calls at the storm-damaged General Store on his round while Anne, a worker, stands in it " +
				"(live 10-09: he offer_work'd Anne the town's 25 for the Tavern, cut it to 4 from his own purse, and she " +
				"sat at the Meeting House). Both the hire line for Anne and the town's works render; the works section " +
				"closes with: no one hires for the town's works or shares out the pay.",
			build: constableInDamagedShopWithHandScenario,
		},
		perceptionScenario{
			name: "keeper_of_damaged_shop_with_a_hand_hires_no_one",
			summary: "Josiah keeps the storm-damaged General Store and Anne, a worker, stands in it with him (live 10-04: " +
				"Elizabeth Ellis offer_work'd Lewis the town's 25 for her own farm, twice). The keeper's line carries " +
				"the same close: no one hires for the town's works or shares out the pay.",
			build: keeperOfDamagedShopWithHandScenario,
		},
		perceptionScenario{
			name: "constable_one_bounty_posted_one_unpaid",
			summary: "The mill well is broken and the General Store damaged, and the chest (70) covers the well's 12 " +
				"over the 50 reserve but not the store's 25. Gideon hears the well's posted bounty and that the chest " +
				"cannot pay for the store's mending; the no-hire close speaks only of posted sums, so it does not " +
				"contradict the unpaid site.",
			build: constableOneBountyPostedOneUnpaidScenario,
		},
		perceptionScenario{
			name: "keeper_of_damaged_shop_while_a_hand_mends_it",
			summary: "Patience, a hand, has the town's mending of the storm-damaged General Store in hand, and Anne, " +
				"another hand, waits on Josiah in the shop (live 10-14: Prudence read 'the town pays a hand 25 coins' an " +
				"hour into Patience's mending of her Apothecary, hired Silence for it and paid her 25 of her own). Josiah " +
				"reads that Patience is at the mending at the town's charge — no bounty — and the no-hire close.",
			build: keeperOfDamagedShopWhileAHandMendsScenario,
		},
		perceptionScenario{
			name: "constable_while_a_hand_mends_the_shop",
			summary: "The mill well is broken and Patience is at the town's mending of the General Store. Gideon hears " +
				"the well's posted bounty and, for the store, that Patience is at the mending just now — no second " +
				"posting for a job already taken.",
			build: constableWhileAHandMendsScenario,
		},
		perceptionScenario{
			name: "hand_hears_nothing_of_shop_a_hand_is_mending",
			summary: "The mill well is broken and Patience is at the town's mending of the General Store. Anne, another " +
				"hand, hears only the well — the store's work is already taken.",
			build: handWhileAnotherHandMendsScenario,
		},
	)
}

const pwPatience = sim.ActorID("patience")

// patienceMendsStore adds Patience, a hand, inside the General Store with the
// town's repair window on it — the state StartRepair leaves for a public-works
// mending.
func patienceMendsStore(snap *sim.Snapshot) {
	start, end := 480, 1080
	snap.Actors[pwPatience] = &sim.ActorSnapshot{
		Kind:                      sim.KindNPCShared,
		DisplayName:               "Patience Walker",
		State:                     sim.StateIdle,
		Pos:                       sim.WorldPos{X: 1600, Y: 1200}.Tile(),
		InsideStructureID:         "store",
		HomeStructureID:           "walker_home",
		ScheduleStartMin:          &start,
		ScheduleEndMin:            &end,
		Coins:                     20,
		Needs:                     map[sim.NeedKey]int{},
		Inventory:                 map[sim.ItemKind]int{},
		AttributeSlugs:            []string{sim.AttrWorker},
		SourceActivityKind:        sim.SourceActivityRepair,
		SourceActivityObjectID:    "store",
		SourceActivityPublicWorks: true,
	}
}

func keeperOfDamagedShopWhileAHandMendsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := damagedShopSnapshot(100, false, true)
	patienceMendsStore(snap)
	handInStoreWith(snap, pwJosiah)
	return snap, pwJosiah, nil
}

func constableWhileAHandMendsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := damagedShopSnapshot(100, true, true)
	patienceMendsStore(snap)
	return snap, pwGideon, nil
}

func handWhileAnotherHandMendsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := damagedShopSnapshot(100, true, true)
	patienceMendsStore(snap)
	return snap, pwAnne, nil
}

// TestGoldensSiteBeingMendedPostsNoBounty — across the whole matrix, a damaged
// site another actor has the town's repair window on is never offered as open
// work: no line of "## The town's works" that names it posts or pays a bounty,
// and the keeper and constable read who is at the mending. The mender is found
// by its own scan of the snapshot, not the code under test. Vacuity-guarded on
// each audience.
func TestGoldensSiteBeingMendedPostsNoBounty(t *testing.T) {
	seen := map[string]bool{}
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			subject := snap.Actors[actorID]
			if subject == nil {
				return
			}
			type mended struct{ label, mender string }
			var sites []mended
			for _, obj := range damagedSites(snap) {
				for id, a := range snap.Actors {
					if a != nil && a.SourceActivityKind == sim.SourceActivityRepair &&
						a.SourceActivityPublicWorks && a.SourceActivityObjectID == obj.ID {
						lead := a.DisplayName + " is"
						if id == actorID {
							lead = "You are"
						}
						sites = append(sites, mended{sim.DamageSiteLabel(snap.VillageObjects, snap.Structures, snap.Assets, obj), lead})
					}
				}
			}
			if len(sites) == 0 {
				return
			}
			p := Build(snap, actorID, warrants)
			out := combinedPrompt(Render(p, DefaultRenderConfig()))
			section := ""
			if i := strings.Index(out, "## The town's works\n"); i >= 0 {
				section = out[i:]
				if j := strings.Index(section, "\n\n"); j >= 0 {
					section = section[:j]
				}
			}
			audience := "hand"
			switch {
			case isConstableSnapshot(subject):
				audience = "constable"
			case p.PublicWorks != nil && p.PublicWorks.Keeper:
				audience = "keeper"
			case !sim.SubjectIsWorker(subject):
				return
			}
			seen[audience] = true
			for _, s := range sites {
				for _, line := range strings.Split(section, "\n") {
					if strings.Contains(line, s.label) && (strings.Contains(line, "has posted") || strings.Contains(line, "The town pays")) {
						t.Errorf("%q hears %s offered while %s mends it:\n%s", subject.DisplayName, s.label, s.mender, section)
					}
				}
				if audience != "hand" && !strings.Contains(section, s.mender+" at the ") {
					t.Errorf("%q is not told %s is at the mending of %s:\n%s", subject.DisplayName, s.mender, s.label, section)
				}
			}
		})
	}
	for _, who := range []string{"constable", "keeper", "hand"} {
		if !seen[who] {
			t.Fatalf("invariant is vacuous: no scenario shows the %s a site another hand is mending", who)
		}
	}
}

// TestPublicWorksViewerIsTheMender — a constable or keeper who is also a hand
// (MayTakePublicWorks reads only the worker attribute) may hold the town's
// repair window on the site themselves. They read that they are at the
// mending, never the site's open bounty.
func TestPublicWorksViewerIsTheMender(t *testing.T) {
	for _, tc := range []struct {
		name    string
		subject sim.ActorID
	}{{"constable", pwGideon}, {"keeper", pwJosiah}} {
		t.Run(tc.name, func(t *testing.T) {
			snap := damagedShopSnapshot(100, false, true)
			a := snap.Actors[tc.subject]
			a.AttributeSlugs = append(a.AttributeSlugs, sim.AttrWorker)
			a.SourceActivityKind = sim.SourceActivityRepair
			a.SourceActivityObjectID = "store"
			a.SourceActivityPublicWorks = true
			out := combinedPrompt(Render(Build(snap, tc.subject, nil), DefaultRenderConfig()))
			if !strings.Contains(out, "You are at the mending just now") {
				t.Errorf("%s mending the store is not told so:\n%s", a.DisplayName, out)
			}
			if strings.Contains(out, "has posted 25") || strings.Contains(out, "pays a hand 25") {
				t.Errorf("%s mending the store reads its bounty as open:\n%s", a.DisplayName, out)
			}
		})
	}
}

func constableOneBountyPostedOneUnpaidScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return damagedShopSnapshot(70, true, true), pwGideon, nil
}

// handInStoreWith puts Anne inside the General Store in one conversation with
// the subject, so the subject's prompt carries the offer_work line for her.
func handInStoreWith(snap *sim.Snapshot, subject sim.ActorID) {
	const huddle = sim.HuddleID("store_talk")
	anne, other := snap.Actors[pwAnne], snap.Actors[subject]
	for _, a := range []*sim.ActorSnapshot{anne, other} {
		a.Pos = sim.WorldPos{X: 1600, Y: 1200}.Tile()
		a.InsideStructureID = "store"
		a.CurrentHuddleID = huddle
	}
	anne.Acquaintances = map[string]sim.Acquaintance{other.DisplayName: {}}
	other.Acquaintances = map[string]sim.Acquaintance{anne.DisplayName: {}}
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{
		huddle: {ID: huddle, Members: map[sim.ActorID]struct{}{pwAnne: {}, subject: {}}},
	}
}

func constableInDamagedShopWithHandScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := damagedShopSnapshot(100, false, true)
	handInStoreWith(snap, pwGideon)
	return snap, pwGideon, nil
}

func keeperOfDamagedShopWithHandScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := damagedShopSnapshot(100, false, true)
	handInStoreWith(snap, pwJosiah)
	return snap, pwJosiah, nil
}

// TestGoldensOpenTownWorksSayNoOneHires — across the whole matrix, every
// "## The town's works" that names an open bounty (to a hand, the constable or
// a damaged shop's keeper) also says no one hires for it. Live, all three
// audiences offer_work'd villagers for the town's job. Vacuity-guarded on each
// audience.
func TestGoldensOpenTownWorksSayNoOneHires(t *testing.T) {
	seen := map[string]bool{}
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			if snap.Actors[actorID] == nil {
				return
			}
			p := Build(snap, actorID, warrants)
			if p.PublicWorks == nil {
				return
			}
			open := false
			for _, s := range p.PublicWorks.Sites {
				open = open || s.BountyOpen
			}
			if !open {
				return
			}
			switch {
			case p.PublicWorks.Constable:
				seen["constable"] = true
			case p.PublicWorks.Keeper:
				seen["keeper"] = true
			default:
				seen["hand"] = true
			}
			out := combinedPrompt(Render(p, DefaultRenderConfig()))
			if !strings.Contains(out, publicWorksNoHireLine) {
				t.Errorf("%q hears of an open town bounty but not that no one hires for it:\n%s", snap.Actors[actorID].DisplayName, out)
			}
		})
	}
	for _, who := range []string{"constable", "keeper", "hand"} {
		if !seen[who] {
			t.Fatalf("invariant is vacuous: no scenario shows the %s an open town bounty", who)
		}
	}
}

const pwJosiah = sim.ActorID("josiah")

// damagedShopSnapshot is publicWorksSnapshot with the mill well set by
// wellBroken, plus Josiah's General Store — storm-damaged when shopDamaged,
// carrying its storm debris — and the business terms (25 coins, two hours).
func damagedShopSnapshot(chest int, wellBroken, shopDamaged bool) *sim.Snapshot {
	snap := publicWorksSnapshot(chest)
	if !wellBroken {
		snap.VillageObjects["mill_well"].DamagedAt = time.Time{}
	}
	zero := 0
	start, end := 480, 1080
	josiah := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Josiah Thorne",
		State:             sim.StateIdle,
		Pos:               sim.WorldPos{X: 1600, Y: 1200}.Tile(),
		InsideStructureID: "store",
		WorkStructureID:   "store",
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		Coins:             20,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{},
	}
	snap.Actors[pwJosiah] = josiah
	snap.Structures["store"] = plainStructure("store", "General Store")
	store := &sim.VillageObject{ID: "store", DisplayName: "General Store", Pos: sim.WorldPos{X: 1600, Y: 1200},
		OwnerActorID: pwJosiah, Tags: []string{sim.TagBusiness}, Wear: 60,
		LoiterOffsetX: &zero, LoiterOffsetY: &zero}
	snap.VillageObjects["store"] = store
	if shopDamaged {
		store.DamagedAt = time.Date(2026, 9, 25, 14, 0, 0, 0, time.UTC)
		snap.VillageObjects["store_debris"] = &sim.VillageObject{ID: "store_debris", AssetID: sim.DebrisAssetID,
			CurrentState: sim.DebrisStateStorm, AttachedTo: "store", Tags: []string{sim.TagDebris},
			Pos: sim.WorldPos{X: 1600, Y: 1200}}
	}
	snap.PublicWorksBusinessBounty = 25
	snap.PublicWorksBusinessRepairSeconds = 7200
	snap.StallWearRepairThreshold = 180
	snap.StallWearDegradeThreshold = 270
	return snap
}

func handHearsOfDamagedShopScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return damagedShopSnapshot(100, false, true), pwAnne, nil
}

func handInDamagedShopScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := damagedShopSnapshot(100, false, true)
	a := snap.Actors[pwAnne]
	a.Pos = sim.WorldPos{X: 1600, Y: 1200}.Tile()
	a.InsideStructureID = "store"
	return snap, pwAnne, nil
}

// handInDamagedShopPromised is handInDamagedShopScenario at 10:00, with a job at the
// Meeting House promised to Gideon that begins in `in`.
func handInDamagedShopPromised(in time.Duration) *sim.Snapshot {
	snap, _, _ := handInDamagedShopScenario()
	snap.PublishedAt = time.Date(2026, 9, 26, 10, 0, 0, 0, time.UTC)
	snap.Actors[pwAnne].Acquaintances = map[string]sim.Acquaintance{"Constable Gideon Marsh": {}}
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{39: {
		ID: 39, WorkerID: pwAnne, EmployerID: pwGideon, Reward: 6, DurationMin: 240,
		State: sim.LaborStateBooked, StartsAt: snap.PublishedAt.Add(in),
	}}
	return snap
}

func keeperOfDamagedShopScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return damagedShopSnapshot(100, false, true), pwJosiah, nil
}

func constableKnowsShopAndWellScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return damagedShopSnapshot(100, true, true), pwGideon, nil
}

func handAfterShopMendedScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return damagedShopSnapshot(100, false, false), pwAnne, nil
}

const (
	pwAnne   = sim.ActorID("anne")
	pwGideon = sim.ActorID("gideon")
	pwJoseph = sim.ActorID("joseph")
)

// publicWorksSnapshot builds the shared fixture: the mill well broken (by the
// Mill), the centre well sound far away, Anne (a worker) at her home, Gideon
// the constable at the Meeting House, Joseph (not a worker) at the Mill. The
// chest holds `chest` against a bounty of 12 and a reserve of 50.
func publicWorksSnapshot(chest int) *sim.Snapshot {
	zero := 0
	now := 600
	start, end := 480, 1080
	broken := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	ip := func(v int) *int { return &v }
	wellRows := func() []*sim.ObjectRefresh {
		return []*sim.ObjectRefresh{
			{Attribute: "thirst", Amount: -8},
			{Amount: 0, GatherItem: "water", AvailableQuantity: ip(20), MaxQuantity: ip(20)},
		}
	}
	actor := func(name string, pos sim.WorldPos, inside sim.StructureID) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind:              sim.KindNPCShared,
			DisplayName:       name,
			State:             sim.StateIdle,
			Pos:               pos.Tile(),
			InsideStructureID: inside,
			ScheduleStartMin:  &start,
			ScheduleEndMin:    &end,
			Coins:             20,
			Needs:             map[sim.NeedKey]int{},
			Inventory:         map[sim.ItemKind]int{},
		}
	}
	anne := actor("Anne Walker", sim.WorldPos{X: 3000, Y: 600}, "walker_home")
	anne.AttributeSlugs = []string{sim.AttrWorker}
	anne.HomeStructureID = "walker_home"
	gideon := actor("Constable Gideon Marsh", sim.WorldPos{X: 2000, Y: 2000}, "meeting_house")
	gideon.Kind = sim.KindNPCStateful
	gideon.AttributeSlugs = []string{sim.AttrConstable}
	gideon.WorkStructureID = "meeting_house"
	joseph := actor("Joseph Scott", sim.WorldPos{X: 700, Y: 400}, "")
	joseph.WorkStructureID = "mill"

	return &sim.Snapshot{
		LocalMinuteOfDay:         &now,
		NeedThresholds:           sim.DefaultNeedThresholds(),
		Assets:                   emptyAssetSet,
		Environment:              sim.WorldEnvironment{TownChest: chest},
		PublicWorksBounty:        12,
		PublicWorksChestReserve:  50,
		PublicWorksRepairSeconds: 3600,
		Actors:                   map[sim.ActorID]*sim.ActorSnapshot{pwAnne: anne, pwGideon: gideon, pwJoseph: joseph},
		Structures: map[sim.StructureID]*sim.Structure{
			"mill":          plainStructure("mill", "Mill"),
			"meeting_house": plainStructure("meeting_house", "Meeting House"),
			"walker_home":   plainStructure("walker_home", "Walker Residence"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"mill": {ID: "mill", DisplayName: "Mill", Pos: sim.WorldPos{X: 500, Y: 400},
				LoiterOffsetX: &zero, LoiterOffsetY: &zero},
			"meeting_house": {ID: "meeting_house", DisplayName: "Meeting House", Pos: sim.WorldPos{X: 2000, Y: 2000},
				LoiterOffsetX: &zero, LoiterOffsetY: &zero},
			"walker_home": {ID: "walker_home", DisplayName: "Walker Residence", Pos: sim.WorldPos{X: 3000, Y: 600},
				LoiterOffsetX: &zero, LoiterOffsetY: &zero},
			"mill_well": {ID: "mill_well", DisplayName: "Well", Pos: sim.WorldPos{X: 700, Y: 400},
				Tags: []string{sim.TagWell}, LoiterOffsetX: &zero, LoiterOffsetY: &zero,
				DamagedAt: broken, Refreshes: wellRows()},
			"centre_well": {ID: "centre_well", DisplayName: "Well", Pos: sim.WorldPos{X: 2400, Y: 2400},
				Tags: []string{sim.TagWell}, LoiterOffsetX: &zero, LoiterOffsetY: &zero,
				Refreshes: wellRows()},
		},
	}
}

func handHearsOfBrokenWellScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return publicWorksSnapshot(100), pwAnne, nil
}

func handAtBrokenWellScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := publicWorksSnapshot(100)
	a := snap.Actors[pwAnne]
	a.Pos = sim.WorldPos{X: 700, Y: 400}.Tile()
	a.InsideStructureID = ""
	return snap, pwAnne, nil
}

func constableKnowsWellIsBrokenScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return publicWorksSnapshot(100), pwGideon, nil
}

func handBrokenWellChestLowScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return publicWorksSnapshot(61), pwAnne, nil
}

func thirstyVillagerPassesBrokenWellScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := publicWorksSnapshot(100)
	snap.Actors[pwJoseph].Needs = map[sim.NeedKey]int{"thirst": sim.NeedMax * 7 / 10}
	return snap, pwJoseph, nil
}

// TestGoldensTownWorksReachOnlyHandsAndTheConstable — across the whole matrix,
// "## The town's works" renders only for a worker, the constable, or the keeper
// of a damaged business (LLM-675), and "Call repair" only for a worker standing
// at a damaged site (the one signal that also hands out the repair tool).
// Vacuity-guarded on both lines.
func TestGoldensTownWorksReachOnlyHandsAndTheConstable(t *testing.T) {
	sawSection, sawRepair := false, false
	keepsDamagedShop := func(snap *sim.Snapshot, id sim.ActorID) bool {
		for _, obj := range snap.VillageObjects {
			if obj.OwnerActorID == id && sim.PublicWorksKind(obj) == sim.PublicWorksBusiness && obj.Damaged() {
				return true
			}
		}
		return false
	}
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			a := snap.Actors[actorID]
			if a == nil {
				return
			}
			p := Build(snap, actorID, warrants)
			out := combinedPrompt(Render(p, DefaultRenderConfig()))
			if strings.Contains(out, "## The town's works") {
				sawSection = true
				if !sim.SubjectIsWorker(a) && !isConstableSnapshot(a) && !keepsDamagedShop(snap, actorID) {
					t.Errorf("%q is neither a hand, the constable nor a damaged shop's keeper and hears of the town's works:\n%s", a.DisplayName, out)
				}
			}
			if strings.Contains(out, "Call repair to take the work") {
				sawRepair = true
				if !p.PublicWorks.OffersRepair() {
					t.Errorf("%q is told to call repair but the tool gate would not offer it", a.DisplayName)
				}
			}
		})
	}
	if !sawSection || !sawRepair {
		t.Fatalf("invariant is vacuous: section seen=%v, repair line seen=%v", sawSection, sawRepair)
	}
}

// TestBrokenWellEasesNothing — the shared magnitude core the satiation and
// recovery scans read reports 0 for a broken well, so it is never offered.
func TestBrokenWellEasesNothing(t *testing.T) {
	snap := publicWorksSnapshot(100)
	if got := objectRefreshMagnitude(snap.VillageObjects["mill_well"], "thirst"); got != 0 {
		t.Errorf("broken well eases thirst by %d, want 0", got)
	}
	if got := objectRefreshMagnitude(snap.VillageObjects["centre_well"], "thirst"); got <= 0 {
		t.Errorf("sound well eases thirst by %d, want > 0", got)
	}
}

// TestDamagedShopKeeperIsNotAskedToMend (LLM-675) — the keeper of a damaged
// shop (wear under the mend line) is told of the town's work but is offered no
// mend of his own and no repair tool, and his shop reads out of trade — the
// "## Restocking" suppression keys on it.
func TestDamagedShopKeeperIsNotAskedToMend(t *testing.T) {
	snap, actorID, _ := keeperOfDamagedShopScenario()
	p := Build(snap, actorID, nil)
	if p.PublicWorks == nil || !p.PublicWorks.Keeper {
		t.Fatalf("keeper view = %+v, want the keeper's town's-works view", p.PublicWorks)
	}
	if p.PublicWorks.OffersRepair() || p.StallRepair != nil {
		t.Errorf("keeper offered a mend: town repair %v, own mend %+v", p.PublicWorks.OffersRepair(), p.StallRepair)
	}
	if !ownerBusinessDegraded(snap, actorID) {
		t.Error("a damaged shop does not read out of trade")
	}
	snap.VillageObjects["store"].DamagedAt = time.Time{}
	if ownerBusinessDegraded(snap, actorID) {
		t.Error("control: a sound shop under the degrade line reads out of trade")
	}
}

// TestPublicWorksSilentAtOwnStall — a hand who owns a stall and stands at it is
// offered no town's work there, even with the broken well at the same spot:
// StartRepair takes the own-stall branch first, so "call repair" would mend the
// stall, not the well. With the stall elsewhere the offer stands.
func TestPublicWorksSilentAtOwnStall(t *testing.T) {
	snap, actorID, _ := handAtBrokenWellScenario()
	zero := 0
	stall := &sim.VillageObject{ID: "anne_stall", DisplayName: "Anne's Stall", OwnerActorID: actorID,
		Tags: []string{sim.TagBusiness}, Pos: sim.WorldPos{X: 700, Y: 400}, LoiterOffsetX: &zero, LoiterOffsetY: &zero}
	snap.VillageObjects["anne_stall"] = stall
	if v := buildPublicWorks(snap, actorID, snap.Actors[actorID], false); v != nil {
		t.Errorf("hand at her own stall offered the town's work: %+v", v)
	}
	stall.Pos = sim.WorldPos{X: 6000, Y: 6000}
	if v := buildPublicWorks(snap, actorID, snap.Actors[actorID], false); !v.OffersRepair() {
		t.Errorf("control: with her stall elsewhere she should be offered repair, got %+v", v)
	}
}

// TestPublicWorksSilentWhileBusy — a hand at the broken well who is mid another
// activity (here, a harvest) is not offered the work or the repair tool:
// StartRepair would bounce the second window as busy.
func TestPublicWorksSilentWhileBusy(t *testing.T) {
	snap, actorID, _ := handAtBrokenWellScenario()
	if v := buildPublicWorks(snap, actorID, snap.Actors[actorID], false); !v.OffersRepair() {
		t.Fatalf("control: an idle hand at the well should be offered repair, got %+v", v)
	}
	snap.Actors[actorID].SourceActivityKind = sim.SourceActivityHarvest
	if v := buildPublicWorks(snap, actorID, snap.Actors[actorID], false); v != nil {
		t.Errorf("busy hand offered the town's work: %+v", v)
	}
}

// fallenTreeSnapshot is publicWorksSnapshot with both wells sound and a fallen
// maple (LLM-677, LLM-678) lying across the road about twelve tiles south of the
// Mill, on the road terms (10 coins, an hour). The asset carries the live 3x3
// footprint, so its loiter pin is the footprint's bottom row, a tile south of
// the anchor, and a hand stands at it on the row below (LLM-1239).
func fallenTreeSnapshot(chest int) *sim.Snapshot {
	snap := publicWorksSnapshot(chest)
	snap.VillageObjects["mill_well"].DamagedAt = time.Time{}
	snap.Assets = map[sim.AssetID]*sim.Asset{
		sim.FallenMapleAssetID: {ID: sim.FallenMapleAssetID, Name: "Fallen Maple", IsObstacle: true,
			FootprintLeft: 1, FootprintRight: 1, FootprintTop: 1, FootprintBottom: 1},
	}
	snap.VillageObjects["fallen_maple"] = &sim.VillageObject{ID: "fallen_maple", DisplayName: "Fallen maple",
		AssetID: sim.FallenMapleAssetID, CurrentState: "bare", Pos: sim.WorldPos{X: 600, Y: 800}, Tags: []string{sim.TagRoadObstacle},
		DamagedAt: time.Date(2026, 9, 25, 14, 0, 0, 0, time.UTC)}
	snap.PublicWorksRoadBounty = 10
	snap.PublicWorksRoadRepairSeconds = 3600
	return snap
}

func handHearsOfFallenTreeScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return fallenTreeSnapshot(100), pwAnne, nil
}

func handAtFallenTreeScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := fallenTreeSnapshot(100)
	a := snap.Actors[pwAnne]
	anchor := snap.VillageObjects["fallen_maple"].Pos.Tile()
	a.Pos = sim.TilePos{X: anchor.X, Y: anchor.Y + 2}
	a.InsideStructureID = ""
	return snap, pwAnne, nil
}

func constableKnowsRoadIsBlockedScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return fallenTreeSnapshot(100), pwGideon, nil
}

// TestPublicWorksNeverOffersAMinorWork — a minor work (LLM-690) is a player's
// job: a hand standing at a broken fence, and the constable, get no town's-works
// view of it.
func TestPublicWorksNeverOffersAMinorWork(t *testing.T) {
	snap, actorID, _ := handAtBrokenWellScenario()
	if v := buildPublicWorks(snap, actorID, snap.Actors[actorID], false); !v.OffersRepair() {
		t.Fatalf("control: a hand at the broken well should be offered repair, got %+v", v)
	}
	for _, obj := range snap.VillageObjects {
		obj.DamagedAt = time.Time{}
	}
	snap.VillageObjects["fence"] = &sim.VillageObject{ID: "fence", AssetID: "fence-asset", CurrentState: "h-broken-1", Tags: []string{sim.TagMinorWork},
		Pos: sim.WorldPos{X: 700, Y: 400}, DamagedAt: time.Now().UTC()}
	if sim.PublicWorksKind(snap.VillageObjects["fence"]) != sim.PublicWorksMinor {
		t.Fatal("control: the broken fence should read as a minor work")
	}
	if v := buildPublicWorks(snap, actorID, snap.Actors[actorID], false); v != nil {
		t.Errorf("a hand at a minor work got the town's works: %+v", v)
	}
	if v := buildPublicWorks(snap, pwGideon, snap.Actors[pwGideon], false); v != nil {
		t.Errorf("the constable got the town's works for a minor work: %+v", v)
	}
}
