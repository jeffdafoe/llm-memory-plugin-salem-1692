package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// hearth_golden_test.go — LLM-412 golden fixtures: the cold need's situated
// self line (every exposure branch) and the hearth stoke cue (owner + hired),
// plus the cross-scenario free-relief invariant.

// hearthClock is the fixed publish instant every LLM-412 fixture uses as the
// fire clock (Snapshot.PublishedAt), so HearthLitUntil offsets are
// deterministic across re-renders.
var hearthClock = time.Date(2026, time.January, 5, 12, 0, 0, 0, time.UTC)

// coldOutdoorsInStorm: red cold, outdoors, storm — the roof steer with the
// subject's own home as the concrete free destination.
func coldOutdoorsInStorm() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720 // 12:00
	lewis := &sim.ActorSnapshot{
		Kind:        sim.KindNPCStateful,
		DisplayName: "Lewis Walker",
		State:       sim.StateIdle,
		Pos:         sim.WorldPos{X: 500, Y: 500}.Tile(),
		// Outdoors: InsideStructureID empty.
		HomeStructureID: "walker_house",
		Coins:           3,
		Needs:           map[sim.NeedKey]int{sim.ColdNeedKey: 17}, // past the default red 16
	}
	snap := &sim.Snapshot{
		PublishedAt:      hearthClock,
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Assets:           emptyAssetSet,
		HearthLowMinutes: 60,
		Environment:      sim.WorldEnvironment{Weather: sim.WeatherStorm},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{"lewis": lewis},
		Structures: map[sim.StructureID]*sim.Structure{
			"walker_house": plainStructure("walker_house", "Walker House"),
		},
	}
	return snap, "lewis", nil
}

// coldInUnheatedRoomStorm: mild cold, inside a plain hearthless structure,
// storm — the roof branch: no fire warms the room, so the cold still creeps in.
func coldInUnheatedRoomStorm() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	lewis := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Lewis Walker",
		State:             sim.StateIdle,
		Pos:               sim.WorldPos{X: 100, Y: 100}.Tile(),
		InsideStructureID: "meeting_house",
		Coins:             3,
		Needs:             map[sim.NeedKey]int{sim.ColdNeedKey: 11}, // mild ("chilled")
	}
	snap := &sim.Snapshot{
		ColdStormIndoorsPerMinuteX100: sim.DefaultColdStormIndoorsPerMinuteX100,
		ColdNightMultiplierX100:       sim.DefaultColdNightMultiplierX100,

		PublishedAt:      hearthClock,
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Assets:           emptyAssetSet,
		HearthLowMinutes: 60,
		Environment:      sim.WorldEnvironment{Weather: sim.WeatherStorm},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{"lewis": lewis},
		Structures: map[sim.StructureID]*sim.Structure{
			"meeting_house": plainStructure("meeting_house", "Meeting House"),
		},
	}
	return snap, "lewis", nil
}

// warmByLitFire: a chilled subject inside the tavern whose hearth is LIT —
// the warm branch, and no hearth cue (not his fire, and it needs no wood).
func warmByLitFire() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	lewis := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Lewis Walker",
		State:             sim.StateIdle,
		Pos:               sim.WorldPos{X: 100, Y: 100}.Tile(),
		InsideStructureID: "tavern",
		Coins:             3,
		Needs:             map[sim.NeedKey]int{sim.ColdNeedKey: 11},
	}
	snap := &sim.Snapshot{
		PublishedAt:      hearthClock,
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Assets:           emptyAssetSet,
		HearthLowMinutes: 60,
		Environment:      sim.WorldEnvironment{Weather: sim.WeatherStorm},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{"lewis": lewis},
		Structures: map[sim.StructureID]*sim.Structure{
			"tavern": plainStructure("tavern", "Tavern"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"tavern": {
				ID:             "tavern",
				DisplayName:    "Tavern",
				Pos:            sim.WorldPos{X: 100, Y: 100},
				OwnerActorID:   "hannah",
				Tags:           []string{sim.TagBusiness, sim.TagHearth},
				HearthLitUntil: hearthClock.Add(3 * time.Hour), // burning well
			},
		},
	}
	return snap, "lewis", nil
}

// warmGarmentGoldenCatalog is the minimal item catalog the LLM-410 warm-garment
// fixtures need: coat + cloak carrying the warms capability, so the cold self-line's
// garment branch (the carry-check and the vendor finder) resolves. Labels match the
// seed migration so the rendered cue reads as it will in production.
func warmGarmentGoldenCatalog() map[sim.ItemKind]*sim.ItemKindDef {
	return map[sim.ItemKind]*sim.ItemKindDef{
		"coat":  {Name: "coat", DisplayLabel: "Coat", DisplayLabelSingular: "coat", DisplayLabelPlural: "coats", Category: "clothing", Capabilities: []string{sim.CapabilityWarms}, WearMinutes: 600},
		"cloak": {Name: "cloak", DisplayLabel: "Cloak", DisplayLabelSingular: "cloak", DisplayLabelPlural: "cloaks", Category: "clothing", Capabilities: []string{sim.CapabilityWarms}, WearMinutes: 600},
	}
}

// coldOutdoorsInStormCoated: the same red-cold storm-outdoors scene as
// coldOutdoorsInStorm, but Lewis is CARRYING a coat (CapabilityWarms). The garment
// confirming line renders after the unconditional free-relief steer, and no buy
// nudge (he already has one).
func coldOutdoorsInStormCoated() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	lewis := &sim.ActorSnapshot{
		Kind:            sim.KindNPCStateful,
		DisplayName:     "Lewis Walker",
		State:           sim.StateIdle,
		Pos:             sim.WorldPos{X: 500, Y: 500}.Tile(),
		HomeStructureID: "walker_house",
		Coins:           3,
		Needs:           map[sim.NeedKey]int{sim.ColdNeedKey: 17}, // past the default red 16
		Inventory:       map[sim.ItemKind]int{"coat": 1},
	}
	snap := &sim.Snapshot{
		PublishedAt:      hearthClock,
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Assets:           emptyAssetSet,
		HearthLowMinutes: 60,
		Environment:      sim.WorldEnvironment{Weather: sim.WeatherStorm},
		ItemKinds:        warmGarmentGoldenCatalog(),
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{"lewis": lewis},
		Structures: map[sim.StructureID]*sim.Structure{
			"walker_house": plainStructure("walker_house", "Walker House"),
		},
	}
	return snap, "lewis", nil
}

// coldOutdoorsInStormCoatForSale: red cold, outdoors, storm, Lewis carrying NO
// coat — but Josiah Thorne holds coats + a cloak at the General Store. The
// vendor-gated buy nudge renders after the free-relief steer; contrast
// cold_outdoors_in_storm, whose world has no seller, so no nudge renders.
func coldOutdoorsInStormCoatForSale() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	start, end := 360, 1080
	lewis := &sim.ActorSnapshot{
		Kind:            sim.KindNPCStateful,
		DisplayName:     "Lewis Walker",
		State:           sim.StateIdle,
		Pos:             sim.WorldPos{X: 500, Y: 500}.Tile(),
		HomeStructureID: "walker_house",
		Coins:           20,
		Needs:           map[sim.NeedKey]int{sim.ColdNeedKey: 17},
	}
	// Far from Lewis — a seller of record, not co-present (the firewood-supplier
	// pattern): the cue names the WORKPLACE, not proximity.
	josiah := &sim.ActorSnapshot{
		Kind:             sim.KindNPCStateful,
		DisplayName:      "Josiah Thorne",
		Role:             "merchant",
		State:            sim.StateIdle,
		Pos:              sim.WorldPos{X: 2000, Y: 2000}.Tile(),
		ScheduleStartMin: &start,
		ScheduleEndMin:   &end,
		WorkStructureID:  "general_store",
		Coins:            40,
		Needs:            map[sim.NeedKey]int{},
		Inventory:        map[sim.ItemKind]int{"coat": 2, "cloak": 1},
	}
	snap := &sim.Snapshot{
		PublishedAt:      hearthClock,
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Assets:           emptyAssetSet,
		HearthLowMinutes: 60,
		Environment:      sim.WorldEnvironment{Weather: sim.WeatherStorm},
		ItemKinds:        warmGarmentGoldenCatalog(),
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{"lewis": lewis, "josiah": josiah},
		Structures: map[sim.StructureID]*sim.Structure{
			"walker_house":  plainStructure("walker_house", "Walker House"),
			"general_store": plainStructure("general_store", "General Store"),
		},
	}
	return snap, "lewis", nil
}

// coldOutdoorsInStormThreadbareCoat: the same red-cold storm-outdoors scene, but
// Lewis's single coat has worn THREADBARE (its in-use unit is deep into its last
// fifth — 60 worked minutes of a 600 budget, below the 20% threadbare line), and
// Josiah holds coats at the General Store. The garment line escalates from the
// coated confirming note to the "worn thin, replace it" nudge with a destination-
// bearing steer — the LLM-422 wear stakes — after the unconditional free-relief
// line. The sweep caps his outdoor accrual at the WORSE threadbare rate.
func coldOutdoorsInStormThreadbareCoat() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	start, end := 360, 1080
	lewis := &sim.ActorSnapshot{
		Kind:            sim.KindNPCStateful,
		DisplayName:     "Lewis Walker",
		State:           sim.StateIdle,
		Pos:             sim.WorldPos{X: 500, Y: 500}.Tile(),
		HomeStructureID: "walker_house",
		Coins:           20,
		Needs:           map[sim.NeedKey]int{sim.ColdNeedKey: 17}, // past the default red 16
		Inventory:       map[sim.ItemKind]int{"coat": 1},
		GarmentWear:     map[sim.ItemKind]int{"coat": 60}, // 60 of 600 → threadbare (< 20%)
	}
	// A coat seller of record, not co-present — the cue names the WORKPLACE.
	josiah := &sim.ActorSnapshot{
		Kind:             sim.KindNPCStateful,
		DisplayName:      "Josiah Thorne",
		Role:             "merchant",
		State:            sim.StateIdle,
		Pos:              sim.WorldPos{X: 2000, Y: 2000}.Tile(),
		ScheduleStartMin: &start,
		ScheduleEndMin:   &end,
		WorkStructureID:  "general_store",
		Coins:            40,
		Needs:            map[sim.NeedKey]int{},
		Inventory:        map[sim.ItemKind]int{"coat": 2},
	}
	snap := &sim.Snapshot{
		PublishedAt:                   hearthClock,
		LocalMinuteOfDay:              &now,
		NeedThresholds:                sim.NeedThresholds{},
		Assets:                        emptyAssetSet,
		HearthLowMinutes:              60,
		GarmentThreadbareFractionX100: 20,
		Environment:                   sim.WorldEnvironment{Weather: sim.WeatherStorm},
		ItemKinds:                     warmGarmentGoldenCatalog(),
		Actors:                        map[sim.ActorID]*sim.ActorSnapshot{"lewis": lewis, "josiah": josiah},
		Structures: map[sim.StructureID]*sim.Structure{
			"walker_house":  plainStructure("walker_house", "Walker House"),
			"general_store": plainStructure("general_store", "General Store"),
		},
	}
	return snap, "lewis", nil
}

// The frost and snow fixtures (LLM-1361) reuse the storm scenes above and change
// only the time of year, the hour and the sky.

// inJanuary moves a scene to a January date, so its storm is a snowstorm.
func inJanuary(snap *sim.Snapshot, id sim.ActorID, warrants []sim.WarrantMeta) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap.LocalDateUTC = time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC)
	return snap, id, warrants
}

// onFrostNight moves a scene to ten at night in January under a clear sky, with
// the frost at its default rate.
func onFrostNight(snap *sim.Snapshot, id sim.ActorID, warrants []sim.WarrantMeta) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	night := 1320 // 22:00
	snap, id, warrants = inJanuary(snap, id, warrants)
	snap.LocalMinuteOfDay = &night
	snap.Phase = sim.PhaseNight
	snap.Environment.Weather = sim.WeatherClear
	snap.ColdFrostPerMinuteX100 = sim.DefaultColdFrostPerMinuteX100
	return snap, id, warrants
}

func coldOutdoorsInSnowstorm() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return inJanuary(coldOutdoorsInStormCoatForSale())
}

func coldOutdoorsOnFrostNight() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return onFrostNight(coldOutdoorsInStorm())
}

// keeperAtDeadHearthStorm: the tavern keeper at her post, storm running, fire
// OUT, enough firewood in hand, a chilled guest in the room — the full-dress
// "## Your hearth" cue plus the HearthLow warrant line.
func keeperAtDeadHearthStorm() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	start, end := 360, 1080
	hannah := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		Pos:               sim.WorldPos{X: 100, Y: 100}.Tile(),
		InsideStructureID: "tavern",
		WorkStructureID:   "tavern",
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		Coins:             25,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{sim.FirewoodItemKind: 2},
	}
	lewis := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Lewis Walker",
		State:             sim.StateIdle,
		Pos:               sim.WorldPos{X: 101, Y: 100}.Tile(),
		InsideStructureID: "tavern",
		Needs:             map[sim.NeedKey]int{sim.ColdNeedKey: 12}, // a chilled guest — the escalation beat
	}
	snap := &sim.Snapshot{
		PublishedAt:       hearthClock,
		LocalMinuteOfDay:  &now,
		NeedThresholds:    sim.NeedThresholds{},
		Assets:            emptyAssetSet,
		HearthLowMinutes:  60,
		StokeWoodPerStoke: 1,
		Environment:       sim.WorldEnvironment{Weather: sim.WeatherStorm},
		Actors:            map[sim.ActorID]*sim.ActorSnapshot{"hannah": hannah, "lewis": lewis},
		Structures: map[sim.StructureID]*sim.Structure{
			"tavern": plainStructure("tavern", "Tavern"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"tavern": {
				ID:           "tavern",
				DisplayName:  "Tavern",
				Pos:          sim.WorldPos{X: 100, Y: 100},
				OwnerActorID: "hannah",
				Tags:         []string{sim.TagBusiness, sim.TagHearth},
				// HearthLitUntil zero — the fire is out.
			},
		},
	}
	warrants := []sim.WarrantMeta{{
		TriggerActorID: "hannah",
		Reason:         sim.HearthLowWarrantReason{HearthID: "tavern"},
	}}
	return snap, "hannah", warrants
}

// keeperRedColdWithBatchOnStorm: the dead-hearth storm scene with Hannah herself
// red-cold and a porridge batch on, which goes at half its pace for it (LLM-1503).
func keeperRedColdWithBatchOnStorm() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, warrants := keeperAtDeadHearthStorm()
	snap.ColdProduceSapPct = sim.DefaultColdProduceSapPct
	snap.Recipes = boostedPorridgeRecipes()
	hannah := snap.Actors[id]
	hannah.Needs[sim.ColdNeedKey] = 18
	hannah.RestockPolicy = producePolicy("porridge", 20)
	hannah.ProductionItem = "porridge"
	hannah.ProductionBatchQty = 10
	hannah.ProductionRemainingSeconds = 2400
	return snap, id, warrants
}

// keeperMidStokeNoRestoke: Hannah mid-stoke of her own tavern hearth (a stoke
// SourceActivity in flight), the fire still reading OUT because the extension
// lands only at completion, wood still in hand under a storm. The "## Your
// hearth" cue and the stoke tool must both be SUPPRESSED — re-advertising stoke
// to an actor already mid-stoke baits the "already busy — finish what you're
// doing before tending the fire" reject (StartStoke gate). What renders instead
// is the mid-activity coda that holds her in place to done(). LLM-435.
func keeperMidStokeNoRestoke() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	start, end := 360, 1080
	hannah := &sim.ActorSnapshot{
		Kind:                   sim.KindNPCStateful,
		DisplayName:            "Hannah Boggs",
		Role:                   "innkeeper",
		State:                  sim.StateIdle,
		Pos:                    sim.WorldPos{X: 100, Y: 100}.Tile(),
		InsideStructureID:      "tavern",
		WorkStructureID:        "tavern",
		ScheduleStartMin:       &start,
		ScheduleEndMin:         &end,
		Coins:                  25,
		Needs:                  map[sim.NeedKey]int{},
		Inventory:              map[sim.ItemKind]int{sim.FirewoodItemKind: 2},
		SourceActivityKind:     sim.SourceActivityStoke,
		SourceActivityObjectID: "tavern",
	}
	snap := &sim.Snapshot{
		PublishedAt:       hearthClock,
		LocalMinuteOfDay:  &now,
		NeedThresholds:    sim.NeedThresholds{},
		Assets:            emptyAssetSet,
		HearthLowMinutes:  60,
		StokeWoodPerStoke: 1,
		Environment:       sim.WorldEnvironment{Weather: sim.WeatherStorm},
		Actors:            map[sim.ActorID]*sim.ActorSnapshot{"hannah": hannah},
		Structures: map[sim.StructureID]*sim.Structure{
			"tavern": plainStructure("tavern", "Tavern"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"tavern": {
				ID:           "tavern",
				DisplayName:  "Tavern",
				Pos:          sim.WorldPos{X: 100, Y: 100},
				OwnerActorID: "hannah",
				Tags:         []string{sim.TagBusiness, sim.TagHearth},
				// HearthLitUntil zero — fire out mid-window; the extension lands at completion.
			},
		},
	}
	return snap, "hannah", nil
}

// keeperLowHearthShortWoodWithSupplier: calm sky, embers, no wood in hand, and
// a firewood supplier of record (Ezekiel at the Blacksmith) — the
// destination-bearing buy steer, the firewood twin of the LLM-274 nail steer.
func keeperLowHearthShortWoodWithSupplier() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	start, end := 360, 1080
	hannah := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		Pos:               sim.WorldPos{X: 100, Y: 100}.Tile(),
		InsideStructureID: "tavern",
		WorkStructureID:   "tavern",
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		Coins:             25,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{},
		RestockPolicy:     producePolicy("porridge", 20),
		// A porridge batch on the fire: under a calm sky with nobody cold, a
		// boosted batch is what makes a low fire worth wood.
		ProductionItem:             "porridge",
		ProductionBatchQty:         10,
		ProductionRemainingSeconds: 2400,
	}
	ezekiel := &sim.ActorSnapshot{
		Kind:             sim.KindNPCStateful,
		DisplayName:      "Ezekiel Crane",
		Role:             "blacksmith",
		State:            sim.StateIdle,
		Pos:              sim.WorldPos{X: 2000, Y: 2000}.Tile(), // far away — a supplier of record, not co-present
		ScheduleStartMin: &start,
		ScheduleEndMin:   &end,
		WorkStructureID:  "blacksmith",
		Coins:            0,
		Needs:            map[sim.NeedKey]int{},
		Inventory:        map[sim.ItemKind]int{sim.FirewoodItemKind: 8},
		RestockPolicy:    producePolicy(sim.FirewoodItemKind, 10),
	}
	snap := &sim.Snapshot{
		PublishedAt:       hearthClock,
		LocalMinuteOfDay:  &now,
		NeedThresholds:    sim.NeedThresholds{},
		Assets:            emptyAssetSet,
		HearthLowMinutes:  60,
		StokeWoodPerStoke: 1,
		Environment:       sim.WorldEnvironment{Weather: sim.WeatherClear},
		Actors:            map[sim.ActorID]*sim.ActorSnapshot{"hannah": hannah, "ezekiel": ezekiel},
		Recipes:           boostedPorridgeRecipes(),
		Structures: map[sim.StructureID]*sim.Structure{
			"tavern":     plainStructure("tavern", "Tavern"),
			"blacksmith": plainStructure("blacksmith", "Blacksmith"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"tavern": {
				ID:             "tavern",
				DisplayName:    "Tavern",
				Pos:            sim.WorldPos{X: 100, Y: 100},
				OwnerActorID:   "hannah",
				Tags:           []string{sim.TagBusiness, sim.TagHearth},
				HearthLitUntil: hearthClock.Add(30 * time.Minute), // embers — under the 60-min low line
			},
		},
	}
	return snap, "hannah", nil
}

// hiredWorkerAtEmployerLowHearth: a Working hire inside the employer's tavern
// during a storm, embers, wood in hand — the hired framing + the hired wake.
func hiredWorkerAtEmployerLowHearth() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	anne := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Anne Walker",
		State:             sim.StateLaboring,
		Pos:               sim.WorldPos{X: 100, Y: 100}.Tile(),
		InsideStructureID: "tavern",
		Coins:             4,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{sim.FirewoodItemKind: 1},
	}
	hannah := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		Pos:               sim.WorldPos{X: 101, Y: 100}.Tile(),
		InsideStructureID: "tavern",
		WorkStructureID:   "tavern",
		Coins:             25,
		Needs:             map[sim.NeedKey]int{},
	}
	snap := &sim.Snapshot{
		PublishedAt:       hearthClock,
		LocalMinuteOfDay:  &now,
		NeedThresholds:    sim.NeedThresholds{},
		Assets:            emptyAssetSet,
		HearthLowMinutes:  60,
		StokeWoodPerStoke: 1,
		Environment:       sim.WorldEnvironment{Weather: sim.WeatherStorm},
		Actors:            map[sim.ActorID]*sim.ActorSnapshot{"anne": anne, "hannah": hannah},
		Structures: map[sim.StructureID]*sim.Structure{
			"tavern": plainStructure("tavern", "Tavern"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"tavern": {
				ID:             "tavern",
				DisplayName:    "Tavern",
				Pos:            sim.WorldPos{X: 100, Y: 100},
				OwnerActorID:   "hannah",
				Tags:           []string{sim.TagBusiness, sim.TagHearth},
				HearthLitUntil: hearthClock.Add(30 * time.Minute), // embers
			},
		},
		LaborLedger: map[sim.LaborID]*sim.LaborOffer{
			1: {ID: 1, WorkerID: "anne", EmployerID: "hannah", State: sim.LaborStateWorking},
		},
	}
	warrants := []sim.WarrantMeta{{
		TriggerActorID: "anne",
		Reason:         sim.HearthStokeHiredWarrantReason{HearthID: "tavern"},
	}}
	return snap, "anne", warrants
}

// TestGoldensColdAlwaysShowsFreeRelief is the LLM-412 cross-scenario
// invariant: whenever a rendered prompt surfaces the subject's cold (any tier
// phrase), it must also name at least one FREE relief path — a roof, the fire
// it is already standing by, or the clearing sky. A cold line with no free way
// out is an absorbing-state generator (the LLM-406 trap), so this runs over
// the whole matrix: a future exposure branch can't ship a dead end.
func TestGoldensColdAlwaysShowsFreeRelief(t *testing.T) {
	coldLeads := []string{
		"You're chilled",
		"You're cold through to your clothes",
		"You're perished with cold",
	}
	freeRelief := []string{
		"Any roof will stop the worst of it",              // outdoors in a storm: shelter, free
		"Any roof will stop the frost",                    // outdoors on a frost night: shelter, free
		"You do best under it until the storm has passed", // indoors unheated: already sheltering, and it ends
		"working the chill out of you",                    // by a lit fire: already warming
		"the chill is easing off you on its own",          // clear sky: passing on its own
		"the day will ease it",                            // in a house without fire on a frost night: the roof bounds it, and it passes
	}
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			got := renderScenario(sc)
			surfaced := false
			for _, lead := range coldLeads {
				if strings.Contains(got, lead) {
					surfaced = true
					break
				}
			}
			if !surfaced {
				return
			}
			for _, relief := range freeRelief {
				if strings.Contains(got, relief) {
					return
				}
			}
			t.Errorf("scenario %q surfaces cold but names no FREE relief path:\n%s", sc.name, got)
		})
	}
}

// batchAfterTick runs one minute of the real produce tick on the subject and
// returns the seconds of work it took off the batch, all that was left if it landed.
func batchAfterTick(t *testing.T, snap *sim.Snapshot, a *sim.ActorSnapshot, cold int) int64 {
	t.Helper()
	now := time.Now().UTC()
	actor := &sim.Actor{
		ID: "hannah", Kind: a.Kind, WorkStructureID: a.WorkStructureID, InsideStructureID: a.InsideStructureID,
		Needs:     map[sim.NeedKey]int{sim.ColdNeedKey: cold},
		Inventory: map[sim.ItemKind]int{},
	}
	if a.ProductionItem != "" {
		actor.ProductionActivity = &sim.ProductionActivity{
			Item: a.ProductionItem, BatchQty: a.ProductionBatchQty,
			RemainingSeconds: a.ProductionRemainingSeconds, LastProgressAt: now.Add(-time.Minute),
		}
	}
	w := &sim.World{
		Settings: sim.WorldSettings{
			ColdProduceSapPct:         snap.ColdProduceSapPct,
			StallDegradedProducePct:   snap.StallDegradedProducePct,
			StallWearDegradeThreshold: snap.StallWearDegradeThreshold,
			NeedThresholds:            sim.DefaultNeedThresholds(),
		},
		Recipes:        snap.Recipes,
		VillageObjects: snap.VillageObjects,
		Actors:         map[sim.ActorID]*sim.Actor{actor.ID: actor},
	}
	if _, err := sim.ApplyProduceTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyProduceTick: %v", err)
	}
	if actor.ProductionActivity == nil {
		return a.ProductionRemainingSeconds
	}
	return a.ProductionRemainingSeconds - actor.ProductionActivity.RemainingSeconds
}

// TestColdSelf_SlowWorkFollowsTheProduceTick (LLM-1503) holds the line about slow
// work against the real produce tick, one change from the keeper scene at a time:
// it is said exactly when the same minute does less for her than for a warm keeper.
func TestColdSelf_SlowWorkFollowsTheProduceTick(t *testing.T) {
	const half = "the work goes at half its pace."
	const slower = "the work goes slower for it."
	cases := []struct {
		name   string
		change func(snap *sim.Snapshot, hannah *sim.ActorSnapshot)
		want   string
	}{
		{"red-cold with a batch on", func(*sim.Snapshot, *sim.ActorSnapshot) {}, half},
		{"at the red line", func(_ *sim.Snapshot, h *sim.ActorSnapshot) { h.Needs[sim.ColdNeedKey] = sim.DefaultColdRedThreshold }, half},
		{"only chilled", func(_ *sim.Snapshot, h *sim.ActorSnapshot) {
			h.Needs[sim.ColdNeedKey] = sim.DefaultColdRedThreshold - 1
		}, ""},
		{"by a lit fire, still red-cold", func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.VillageObjects["tavern"].HearthLitUntil = hearthClock.Add(3 * time.Hour)
		}, half},
		{"no batch on", func(_ *sim.Snapshot, h *sim.ActorSnapshot) { h.ProductionItem, h.ProductionRemainingSeconds = "", 0 }, ""},
		{"away from the post", func(_ *sim.Snapshot, h *sim.ActorSnapshot) { h.InsideStructureID = "" }, ""},
		{"another share", func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.ColdProduceSapPct = 80 }, slower},
		{"the sap turned off with 0", func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.ColdProduceSapPct = 0 }, ""},
		{"the sap turned off with 100", func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.ColdProduceSapPct = 100 }, ""},
		{"a batch with no work left", func(_ *sim.Snapshot, h *sim.ActorSnapshot) { h.ProductionRemainingSeconds = 0 }, ""},
		{"the business worn, but still at work", func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.StallDegradedProducePct = 50
			s.StallWearRepairThreshold, s.StallWearDegradeThreshold = 180, 270
			s.VillageObjects["tavern"].Wear = 300
		}, half},
		{"the business worn to a stop", func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.StallDegradedProducePct = 0
			s.StallWearRepairThreshold, s.StallWearDegradeThreshold = 180, 270
			s.VillageObjects["tavern"].Wear = 300
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, id, _ := keeperRedColdWithBatchOnStorm()
			hannah := snap.Actors[id]
			tc.change(snap, hannah)
			cold, warm := batchAfterTick(t, snap, hannah, hannah.Needs[sim.ColdNeedKey]), batchAfterTick(t, snap, hannah, 0)
			if slowed := cold < warm; slowed != (tc.want != "") {
				t.Fatalf("the tick did %ds of work cold and %ds warm, want slowed=%v", cold, warm, tc.want != "")
			}
			var b strings.Builder
			renderColdSelf(&b, buildColdSelf(snap, id, hannah))
			got := b.String()
			if coldLineOf(got) == "" {
				t.Fatalf("no cold line at all: %q", got)
			}
			if tc.want == "" {
				if strings.Contains(got, "hands are stiff") {
					t.Errorf("says the work is slow when it is not: %q", got)
				}
			} else if !strings.Contains(got, "Your hands are stiff with it, and "+tc.want) {
				t.Errorf("want %q in %q", tc.want, got)
			}
		})
	}
}

// coldLineOf returns the subject's cold line from a rendered prompt, or "".
func coldLineOf(prompt string) string {
	for _, line := range strings.Split(prompt, "\n") {
		for _, lead := range []string{"You're chilled", "You're cold through to your clothes", "You're perished with cold"} {
			if strings.HasPrefix(line, lead) {
				return line
			}
		}
	}
	return ""
}

// TestGoldensColdLineNamesTheRightSky (LLM-1361) runs over the whole matrix: a
// cold line names snow only while it snows and rain only in a storm that is not
// snow, so a winter prompt never says both.
func TestGoldensColdLineNamesTheRightSky(t *testing.T) {
	seenSnow, seenRain := false, false
	for _, sc := range perceptionScenarios {
		line := coldLineOf(renderScenario(sc))
		if line == "" {
			continue
		}
		snap, _, _ := sc.build()
		month, _ := snap.VillageMonthDay()
		snowing := sim.Snowing(snap.Environment.Weather, month)
		raining := snap.Environment.Weather == sim.WeatherStorm && !snowing
		if strings.Contains(line, "the snow") {
			seenSnow = true
			if !snowing {
				t.Errorf("scenario %q names snow while none falls: %s", sc.name, line)
			}
		}
		if strings.Contains(line, "the rain") {
			seenRain = true
			if !raining {
				t.Errorf("scenario %q names rain while none falls: %s", sc.name, line)
			}
		}
	}
	if !seenSnow || !seenRain {
		t.Errorf("matrix covers snow=%v rain=%v, want both", seenSnow, seenRain)
	}
}

// coldAfterSweep runs the real cold sweep (sim.AdjustCold) for ten minutes over a
// world in the same state as the snapshot, and returns how far the cold moved.
func coldAfterSweep(t *testing.T, snap *sim.Snapshot, a *sim.ActorSnapshot) int {
	t.Helper()
	const start = 20 // room to fall by a fire for ten minutes, and to rise
	month, _ := snap.VillageMonthDay()
	actor := &sim.Actor{
		ID: "lewis", Kind: a.Kind, LLMAgent: "lewis",
		Needs:             map[sim.NeedKey]int{sim.ColdNeedKey: start},
		HomeStructureID:   a.HomeStructureID,
		InsideStructureID: a.InsideStructureID,
		Inventory:         a.Inventory,
		GarmentWear:       a.GarmentWear,
	}
	// The others count too: whose home it is, and who is in (sim.HomeFireBurns).
	actors := map[sim.ActorID]*sim.Actor{actor.ID: actor}
	for id, other := range snap.Actors {
		if other != a {
			actors[id] = &sim.Actor{ID: id, Kind: other.Kind, HomeStructureID: other.HomeStructureID, InsideStructureID: other.InsideStructureID}
		}
	}
	w := &sim.World{
		Settings: sim.WorldSettings{
			ColdFrostPerMinuteX100:             snap.ColdFrostPerMinuteX100,
			ColdStormOutdoorsPerMinuteX100:     sim.DefaultColdStormOutdoorsPerMinuteX100,
			ColdStormIndoorsPerMinuteX100:      snap.ColdStormIndoorsPerMinuteX100,
			ColdWarmGarmentPerMinuteX100:       sim.DefaultColdWarmGarmentPerMinuteX100,
			ColdThreadbareGarmentPerMinuteX100: sim.DefaultColdThreadbareGarmentPerMinuteX100,
			ColdNightMultiplierX100:            snap.ColdNightMultiplierX100,
			ColdWarmRecoveryPerMinuteX100:      sim.DefaultColdWarmRecoveryPerMinuteX100,
			ColdClearRecoveryPerMinuteX100:     sim.DefaultColdClearRecoveryPerMinuteX100,
			GarmentThreadbareFractionX100:      snap.GarmentThreadbareFractionX100,
			VillageMonthOverride:               int(month), // the sweep reads the real clock
		},
		Environment:    snap.Environment,
		Phase:          snap.Phase,
		ItemKinds:      snap.ItemKinds,
		VillageObjects: snap.VillageObjects,
		Actors:         actors,
	}
	if _, err := sim.AdjustCold(10).Fn(w); err != nil {
		t.Fatalf("AdjustCold: %v", err)
	}
	return actor.Needs[sim.ColdNeedKey] - start
}

// TestColdSelf_FrostLineFollowsTheSweep walks the frost's axes and holds the
// prompt against the real sweep in the same state: under a clear sky the line
// says the cold is growing exactly when the sweep raises it, and easing exactly
// when the sweep lowers it.
func TestColdSelf_FrostLineFollowsTheSweep(t *testing.T) {
	type change func(snap *sim.Snapshot, a *sim.ActorSnapshot)
	coated := func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		return onFrostNight(coldOutdoorsInStormCoated())
	}
	threadbare := func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		return onFrostNight(coldOutdoorsInStormThreadbareCoat())
	}
	inMonth := func(m time.Month) change {
		return func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.LocalDateUTC = time.Date(2026, m, 4, 0, 0, 0, 0, time.UTC)
		}
	}
	byDay := func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.Phase = sim.PhaseDay }
	indoors := func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.InsideStructureID = "meeting_house" } // nobody's home: no fire
	setting := func(v int) change {
		return func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.ColdFrostPerMinuteX100 = v }
	}
	tests := []struct {
		name    string
		build   func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta)
		change  change
		growing bool
	}{
		{"winter night outdoors", coldOutdoorsOnFrostNight, nil, true},
		{"threadbare coat", threadbare, nil, true},
		{"sound coat", coated, nil, false},
		{"winter day", coldOutdoorsOnFrostNight, byDay, false},
		{"december", coldOutdoorsOnFrostNight, inMonth(time.December), true},
		{"march", coldOutdoorsOnFrostNight, inMonth(time.March), true},
		{"april", coldOutdoorsOnFrostNight, inMonth(time.April), false},
		{"november", coldOutdoorsOnFrostNight, inMonth(time.November), false},
		{"july made january by the operator", coldOutdoorsOnFrostNight, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			inMonth(time.July)(s, a)
			s.VillageMonthOverride = 1
		}, true},
		{"under a roof", coldOutdoorsOnFrostNight, indoors, false},
		{"under a roof, threadbare coat", threadbare, indoors, false},
		{"frost off", coldOutdoorsOnFrostNight, setting(0), false},
		{"frost negative", threadbare, setting(-20), false},
		{"odd frost rate, threadbare coat", threadbare, setting(19), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap, id, _ := tt.build()
			a := snap.Actors[id]
			if tt.change != nil {
				tt.change(snap, a)
			}
			moved := coldAfterSweep(t, snap, a)
			if moved == 0 || (moved > 0) != tt.growing {
				t.Fatalf("the sweep moved the cold by %d, want growing=%v", moved, tt.growing)
			}
			var b strings.Builder
			renderColdSelf(&b, buildColdSelf(snap, "", a))
			line := b.String()
			if got := strings.Contains(line, "you grow colder the longer you stay out"); got != tt.growing {
				t.Errorf("says growing = %v while the sweep moved the cold by %d:\n%s", got, moved, line)
			}
			if got := strings.Contains(line, "the chill is easing off you on its own"); got == tt.growing {
				t.Errorf("says easing = %v while the sweep moved the cold by %d:\n%s", got, moved, line)
			}
		})
	}
}
