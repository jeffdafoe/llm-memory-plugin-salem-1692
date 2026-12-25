package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// factor_golden_test.go — golden scenarios + cross-scenario invariants for the wholesale factor,
// now the SELL instance of a merchant errand (LLM-455, generalizing LLM-410). His trade steer is
// folded into the errand-anchored "## Your rounds" surface (at the distributor: the two-way deal
// naming pay_with_item; between legs: the steer to the distributor with the other shops cast as
// talk-only social calls). The distributor keeper's heads-up is the generalized "## A trader's
// come to deal" cue. Registered into perceptionScenarios so TestPerceptionGoldens covers them.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "factor_at_distributor",
			summary: "LLM-455: a Boston factor stands in the General Store with the distributor co-present. " +
				"'## Your rounds' cues the two-way deal — sell his bale, buy the surplus — and names pay_with_item " +
				"for the buy leg.",
			build: factorAtDistributorScenario,
		},
		perceptionScenario{
			name: "factor_seeks_distributor",
			summary: "LLM-455: a factor between legs, out in the open, with a weaver's shop also open. '## Your " +
				"rounds' points him at the distributor's store (his errand counterparty) with a bearing, and casts " +
				"the weaver as a talk-only social call (no trading there).",
			build: factorSeeksDistributorScenario,
		},
		perceptionScenario{
			name: "distributor_views_factor",
			summary: "LLM-455: the distributor's own view with a factor co-present. '## A trader's come to deal' " +
				"tells the keeper who he is and that he deals both ways, and names pay_with_item for the leg the " +
				"keeper drives (buying the factor's bale). LLM-647: the cue lists the factor's actual pack with " +
				"the keeper's own worth per good (catalog-seeded here — coat and cloak price, the silver_locket " +
				"doesn't and renders without a figure) plus the weigh-his-asks counsel, so an above-market ask " +
				"has counter-pressure in the scene.",
			build: distributorViewsFactorScenario,
		},
		perceptionScenario{
			name: "distributor_views_factor_holding_his_own_goods",
			summary: "LLM-875: the live Josiah/Tobias churn. Earlier in the visit the distributor paid the factor " +
				"5 wheat and 2 cheese as barter goods; the factor still holds them beside his own Boston coats, " +
				"cloaks and lockets. The pack line in '## A trader's come to deal' says the wheat and cheese are " +
				"the same ones the factor had off him earlier; the Boston goods get no such clause.",
			build: distributorViewsFactorHoldingHisOwnGoodsScenario,
		},
		perceptionScenario{
			name: "customer_views_factor_at_the_store",
			summary: "LLM-1587: the live Anne Walker scene. A villager with two spools of thread to spare stands at " +
				"the General Store's counter with its keeper and the factor. The factor deals with the keeper alone, " +
				"so nothing here may cast him as her buyer: '## A trader's come to deal' is the keeper's cue and " +
				"stays out of her prompt. An offer she makes him with sell is refused by the engine " +
				"(quoteErrandRefusal).",
			build: customerViewsFactorAtTheStoreScenario,
		},
	)
}

// customerViewsFactorAtTheStoreScenario is distributor_views_factor seen by a
// third person in the same conversation, who keeps no shop and holds a little
// thread the factor may not buy from her.
func customerViewsFactorAtTheStoreScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const anneID = sim.ActorID("anne")
	snap, _, _ := distributorViewsFactorScenario()
	snap.Actors[anneID] = &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Anne Walker",
		State:             sim.StateIdle,
		Pos:               sim.VillageTile{X: -18, Y: -72}.Grid(),
		InsideStructureID: "general_store",
		CurrentHuddleID:   "h1",
		Coins:             14,
		Inventory:         map[sim.ItemKind]int{"thread": 2},
		Needs:             map[sim.NeedKey]int{},
	}
	snap.Huddles["h1"].Members[anneID] = struct{}{}
	return snap, anneID, nil
}

// distributorViewsFactorHoldingHisOwnGoodsScenario is distributor_views_factor
// after a barter leg: the factor's pack also holds 5 wheat and 2 cheese that
// Josiah paid him with, recorded in the factor's ReceivedFrom (LLM-875).
func distributorViewsFactorHoldingHisOwnGoodsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, josiahID, warrants := distributorViewsFactorScenario()
	factor := snap.Actors["vstr-0000fac0"]
	factor.Inventory["wheat"] = 5
	factor.Inventory["cheese"] = 2
	factor.VisitorState.ReceivedFrom = map[sim.ActorID]map[sim.ItemKind]int{
		josiahID: {"wheat": 5, "cheese": 2},
	}
	return snap, josiahID, warrants
}

// factorActor builds the standard factor subject snapshot used by the scenarios.
func factorActor(pos sim.TilePos, inside sim.StructureID, huddle sim.HuddleID) *sim.ActorSnapshot {
	return &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Master Whitcombe the factor",
		State:             sim.StateIdle,
		Pos:               pos,
		InsideStructureID: inside,
		CurrentHuddleID:   huddle,
		Coins:             180,
		Inventory:         map[sim.ItemKind]int{"coat": 3, "cloak": 3, "silver_locket": 2},
		Needs:             map[sim.NeedKey]int{},
		VisitorState: &sim.VisitorState{
			// LLM-644: budget = purse, as at spawn.
			SpendBudget: 180,
			Archetype:   sim.FactorArchetype,
			Origin:      sim.FactorOrigin,
			Disposition: "mercenary",
			Phase:       sim.VisitorPhaseMakingRounds,
			// The factor is the SELL instance of a merchant errand (LLM-455): his counterparty
			// is the distributor's General Store.
			Trade: &sim.TradeErrand{Direction: sim.TradeDirectionSell, Good: "iron", Counterparty: "general_store"},
		},
	}
}

// distributorKeeper builds Josiah, the distributor keeper, at the distributor-tagged store.
func distributorKeeper(pos sim.TilePos, huddle sim.HuddleID) *sim.ActorSnapshot {
	return &sim.ActorSnapshot{
		Kind:               sim.KindNPCStateful,
		DisplayName:        "Josiah Thorne",
		Role:               "storekeeper",
		State:              sim.StateIdle,
		Pos:                pos,
		WorkStructureID:    "general_store",
		InsideStructureID:  "general_store",
		CurrentHuddleID:    huddle,
		Coins:              60,
		Needs:              map[sim.NeedKey]int{},
		BusinessownerState: &sim.BusinessownerState{Flavor: "storekeeper"},
	}
}

// distributorObjects returns the General Store village-object (distributor-tagged) + structure.
func distributorObjects() (map[sim.VillageObjectID]*sim.VillageObject, map[sim.StructureID]*sim.Structure) {
	return map[sim.VillageObjectID]*sim.VillageObject{
			"general_store": {ID: "general_store", Pos: sim.WorldPos{X: 320, Y: 320}, Tags: []string{sim.TagBusiness, sim.TagDistributor}},
		},
		map[sim.StructureID]*sim.Structure{
			"general_store": plainStructure("general_store", "The General Store"),
		}
}

func factorAtDistributorScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const factorID = sim.ActorID("vstr-0000fac0")
	const josiahID = sim.ActorID("josiah")
	now := 540 // 09:00 daytime
	factor := factorActor(sim.VillageTile{X: -20, Y: -72}.Grid(), "general_store", "h1")
	josiah := distributorKeeper(sim.VillageTile{X: -19, Y: -72}.Grid(), "h1")
	vobjs, structs := distributorObjects()
	snap := &sim.Snapshot{
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{factorID: factor, josiahID: josiah},
		Structures:       structs,
		VillageObjects:   vobjs,
		Huddles: map[sim.HuddleID]*sim.Huddle{
			"h1": {Members: map[sim.ActorID]struct{}{factorID: {}, josiahID: {}}},
		},
	}
	return snap, factorID, nil
}

func factorSeeksDistributorScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		factorID = sim.ActorID("vstr-0000fac0")
		josiahID = sim.ActorID("josiah")
		weaverID = sim.ActorID("goodwife-mary")
		weaver   = sim.StructureID("weaver")
	)
	now := 600                                                         // 10:00 daytime
	factor := factorActor(sim.VillageTile{X: 20, Y: 8}.Grid(), "", "") // out in the open, no huddle
	josiah := distributorKeeper(sim.VillageTile{X: 40, Y: -12}.Grid(), "")
	// A weaver's shop is also open — the ordinary rounds cue WOULD list it, but a factor's
	// cue must not: he trades with no one but the distributor.
	weav := &sim.ActorSnapshot{
		Kind:               sim.KindNPCStateful,
		DisplayName:        "Goodwife Mary",
		Role:               "weaver",
		State:              sim.StateIdle,
		Pos:                sim.VillageTile{X: 35, Y: 8}.Grid(),
		WorkStructureID:    weaver,
		InsideStructureID:  weaver,
		Needs:              map[sim.NeedKey]int{},
		BusinessownerState: &sim.BusinessownerState{Flavor: "weaver"},
	}
	vobjs, structs := distributorObjects()
	vobjs[sim.VillageObjectID(weaver)] = &sim.VillageObject{ID: sim.VillageObjectID(weaver), Pos: sim.WorldPos{X: 1120, Y: 256}, Tags: []string{sim.TagBusiness}}
	structs[weaver] = plainStructure(weaver, "Weaver's")
	snap := &sim.Snapshot{
		LocalMinuteOfDay: &now,
		DawnMinute:       360,
		DuskMinute:       1080,
		DawnDuskMinuteOK: true,
		NeedThresholds:   sim.NeedThresholds{},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			factorID: factor, josiahID: josiah, weaverID: weav,
		},
		Structures:     structs,
		VillageObjects: vobjs,
	}
	return snap, factorID, nil
}

func distributorViewsFactorScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const factorID = sim.ActorID("vstr-0000fac0")
	const josiahID = sim.ActorID("josiah")
	now := 540 // 09:00 daytime
	factor := factorActor(sim.VillageTile{X: -20, Y: -72}.Grid(), "general_store", "h1")
	josiah := distributorKeeper(sim.VillageTile{X: -19, Y: -72}.Grid(), "h1")
	vobjs, structs := distributorObjects()
	snap := &sim.Snapshot{
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{factorID: factor, josiahID: josiah},
		Structures:       structs,
		VillageObjects:   vobjs,
		// Catalog seeds for the LLM-647 pack-worth line: the keeper has no ledger
		// history here, so coat and cloak price off the catalog while the
		// silver_locket (no recipe) stays unpriced and must render without a figure.
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"coat":  {WholesalePrice: 5},
			"cloak": {WholesalePrice: 4},
		},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			"h1": {Members: map[sim.ActorID]struct{}{factorID: {}, josiahID: {}}},
		},
	}
	return snap, josiahID, nil // subject is the DISTRIBUTOR, not the factor
}

// TestGoldensErrandVisitCueOnlyForKeeper — "## A trader's come to deal" (LLM-455) may render
// only for a resident KEEPER subject at his own post, never a visitor: a businessowner, or
// the owner of the business he works (the wright's shape, LLM-657 — the sweep's own
// keeper test). It is the counterparty keeper's heads-up that the merchant he's bound to
// is co-present.
func TestGoldensErrandVisitCueOnlyForKeeper(t *testing.T) {
	const marker = "## A trader's come to deal"
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			out := renderScenario(sc)
			if !strings.Contains(out, marker) {
				return
			}
			snap, actorID, _ := sc.build()
			a := snap.Actors[actorID]
			if a == nil || a.VisitorState != nil || a.WorkStructureID == "" {
				t.Errorf("scenario %q: %q rendered for a non-keeper subject", sc.name, marker)
				return
			}
			obj := snap.VillageObjects[sim.VillageObjectID(a.WorkStructureID)]
			ownsPost := obj != nil && obj.HasTag(sim.TagBusiness) && obj.OwnerActorID == actorID
			if a.BusinessownerState == nil && !ownsPost {
				t.Errorf("scenario %q: %q rendered for a subject who neither keeps nor owns his post", sc.name, marker)
			}
		})
	}
}

// TestGoldensMerchantRoundsConfinesCommerce — a merchant on his rounds carries "## Your rounds"
// (the factor cue is folded into it, LLM-455), and whenever that cue lists other open shops it
// spells out that they are talk-only ("no trading there") — the legible half of the errand
// commerce-confinement.
func TestGoldensMerchantRoundsConfinesCommerce(t *testing.T) {
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			out := renderScenario(sc)
			snap, actorID, _ := sc.build()
			a := snap.Actors[actorID]
			isMerchant := a != nil && a.VisitorState != nil && a.VisitorState.Trade != nil
			if !isMerchant {
				return
			}
			onRounds := a.VisitorState.Phase == sim.VisitorPhaseArriving ||
				a.VisitorState.Phase == sim.VisitorPhaseMakingRounds ||
				a.VisitorState.Phase == sim.VisitorPhasePresent
			if onRounds && !strings.Contains(out, "## Your rounds") {
				t.Errorf("scenario %q: a merchant on his rounds lacks '## Your rounds'", sc.name)
			}
			if strings.Contains(out, "to look in on and pass the news") && !strings.Contains(out, "no trading there") {
				t.Errorf("scenario %q: rounds listed other shops without the talk-only confinement", sc.name)
			}
		})
	}
}
