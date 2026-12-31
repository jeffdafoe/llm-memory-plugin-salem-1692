package perception

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// restock_wake_hold_test.go — LLM-1380. A restock wake pointed at "## Restocking"
// in a prompt that left the section out: Elizabeth Ellis, settled in the Tavern of an
// evening, was told "Your stock of Sage is running low — see Restocking" and answered
// done(). The producer now asks sim.RestockCuesWithheld, the predicate Build
// suppresses the cues with, before it stamps; a wake that meets a prompt without the
// section anyway (the actor settled, was summoned or came to a sitting court between
// the stamp and the prompt) names no section.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "reseller_settled_in_tavern_evening_low_sage",
			summary: "LLM-1380: Elizabeth Ellis, a shopkeeper who buys in sage, is out of it and settled in the Tavern at " +
				"18:30, off her 06:00–18:00 day. PW Apothecary sells sage. The walk-away errand cues yield to the room, " +
				"so '## Restocking' is ABSENT, and a restock wake stamped before she settled reads as the bare " +
				"'Your stock of sage is running low.' with no 'see Restocking' pointing at a section she cannot find " +
				"(live: she answered done(), then walked home before she walked to the Apothecary).",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return resellerLowSageEvening(sageTavern)
			},
		},
		perceptionScenario{
			name: "reseller_evening_at_home_low_sage",
			summary: "LLM-1380 foil: the same shopkeeper and wake at home at 18:30. Nothing withholds the cue there, so " +
				"'## Restocking' names PW Apothecary and the wake line points at it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return resellerLowSageEvening(sageHome)
			},
		},
	)
}

const (
	sageHome   = sim.StructureID("ellis_residence")
	sageStore  = sim.StructureID("ellis_store")
	sageTavern = sim.StructureID("tavern")
	sageApoth  = sim.StructureID("pw_apothecary")
	sageCourt  = sim.StructureID("meeting_house")
)

// resellerLowSageEvening is the live Elizabeth Ellis case at 18:30: a shared-VA
// shopkeeper on a 06:00–18:00 day, homed, out of the sage she buys in (cap 4), with a
// restock wake for it. Prudence Ward forages sage and keeps PW Apothecary, where she
// holds 6. inside is where Elizabeth stands.
func resellerLowSageEvening(inside sim.StructureID) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		elizabethID = sim.ActorID("elizabeth")
		prudenceID  = sim.ActorID("prudence")
	)
	start, end := 360, 1080
	now := 1110 // 18:30
	tavernPos := sim.WorldPos{X: 400, Y: 400}
	elizabeth := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Elizabeth Ellis",
		Role:              "shopkeeper",
		State:             sim.StateIdle,
		HomeStructureID:   sageHome,
		WorkStructureID:   sageStore,
		InsideStructureID: inside,
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		Coins:             40,
		Needs:             map[sim.NeedKey]int{},
		Goods:             sim.GoodsOf(map[sim.ItemKind]int{"sage": 0}),
		RestockPolicy:     buyPolicy("sage", 4),
	}
	prudence := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Prudence Ward",
		Role:              "apothecary",
		State:             sim.StateIdle,
		WorkStructureID:   sageApoth,
		InsideStructureID: sageApoth,
		Needs:             map[sim.NeedKey]int{},
		Goods:             sim.GoodsOf(map[sim.ItemKind]int{"sage": 6}),
		RestockPolicy:     foragePolicy("sage", 12),
	}
	snap := &sim.Snapshot{
		PublishedAt:          time.Date(2026, 12, 17, 23, 30, 0, 0, time.UTC),
		LocalMinuteOfDay:     &now,
		LodgingBedtimeMinute: 1320,
		NeedThresholds:       sim.NeedThresholds{},
		Actors:               map[sim.ActorID]*sim.ActorSnapshot{elizabethID: elizabeth, prudenceID: prudence},
		Structures: map[sim.StructureID]*sim.Structure{
			sageHome:   plainStructure(sageHome, "Ellis Residence"),
			sageStore:  plainStructure(sageStore, "Ellis Store"),
			sageTavern: plainStructure(sageTavern, "the Tavern"),
			sageApoth:  plainStructure(sageApoth, "PW Apothecary"),
			sageCourt:  plainStructure(sageCourt, "Meeting House"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			sim.VillageObjectID(sageTavern): {Tags: []string{sim.VisitorTagTavern}, Pos: tavernPos},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"sage": {Name: "sage", DisplayLabel: "sage", Category: sim.ItemCategoryFood},
		},
		RestockReorderPct: 25,
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"sage": {OutputItem: "sage", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
		},
	}
	wake := sim.WarrantMeta{
		TriggerActorID: elizabethID,
		Reason:         sim.RestockWarrantReason{Item: "sage", Source: sim.RestockSourceBuy},
	}
	return snap, elizabethID, []sim.WarrantMeta{wake}
}

// restockWakeSeeRE captures the section a restock wake line points at. Not anchored
// at the line end: a carried-forward wake carries an interval stamp after the period
// ("… see Restocking. (4m ago)").
var restockWakeSeeRE = regexp.MustCompile(`is running low — see ([^\n.]+)\.`)

// TestGoldensRestockWakeNeverPointsAtMissingSection is the LLM-1380 cross-scenario
// invariant: a restock wake line that says "see X" only renders in a prompt that
// carries "## X". It covers the buy side ("Restocking") and every forage section a
// forage wake can name (LLM-685).
func TestGoldensRestockWakeNeverPointsAtMissingSection(t *testing.T) {
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			out := renderScenario(sc)
			for _, m := range restockWakeSeeRE.FindAllStringSubmatch(out, -1) {
				// The heading line exactly: a longer heading or an inline mention of the
				// name is not the section the wake points at.
				heading := regexp.MustCompile(`(?m)^## ` + regexp.QuoteMeta(m[1]) + `$`)
				if !heading.MatchString(out) {
					t.Errorf("scenario %q: a restock wake points at %q but the prompt has no '## %s' section:\n%s",
						sc.name, m[1], m[1], out)
				}
			}
		})
	}
}

// withheldStates are the states sim.RestockCuesWithheld names, each applied to a
// fixture whose actor stands at home of an evening, plus the at-home foil.
var withheldStates = []struct {
	name     string
	inside   sim.StructureID
	set      func(snap *sim.Snapshot, a *sim.ActorSnapshot)
	withheld bool
}{
	{"at home of an evening", sageHome, nil, false},
	{"settled in the tavern of an evening", sageTavern, nil, true},
	{"walking in to an operator's party", "", func(snap *sim.Snapshot, a *sim.ActorSnapshot) {
		a.PartyAt = sageTavern
		a.MoveDestKind, a.MoveDestStructureID = sim.MoveDestinationStructureEnter, sageTavern
	}, true},
	{"summoned", sageHome, func(snap *sim.Snapshot, a *sim.ActorSnapshot) {
		a.PendingSummon = &sim.PendingSummon{SummonerName: "John Ellis", Place: "the Tavern", At: snap.PublishedAt.Add(-time.Minute)}
	}, true},
	{"at a sitting court", sageCourt, func(snap *sim.Snapshot, a *sim.ActorSnapshot) {
		a.AtCourt = true
	}, true},
	{"degeneracy flagged", sageHome, func(snap *sim.Snapshot, a *sim.ActorSnapshot) {
		a.DegenStage = sim.DegeneracyFlagged
	}, true},
}

// TestRestockWakeSeeREMatchesStampedWake keeps the invariant above honest: a wake
// carried forward from an earlier turn renders with an interval stamp, and the
// matcher must still find its pointer, or the invariant would pass by skipping it.
func TestRestockWakeSeeREMatchesStampedWake(t *testing.T) {
	snap, id, warrants := resellerLowSageEvening(sageHome)
	warrants[0].OccurredAt = snap.PublishedAt.Add(-4 * time.Minute)
	out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
	if !strings.Contains(out, "see Restocking. (4m ago)\n") {
		t.Fatalf("fixture should render a stamped wake line:\n%s", out)
	}
	m := restockWakeSeeRE.FindAllStringSubmatch(out, -1)
	if len(m) != 1 || m[0][1] != "Restocking" {
		t.Errorf("matcher should find the stamped pointer once, got %v", m)
	}
}

// TestRestockCuesWithheldLeavesRestockingOut is the lockstep between the predicate
// the producer asks and what Build renders: in every state sim.RestockCuesWithheld
// names, the low sage that renders "## Restocking" at home renders no section, and
// the wake line names none. The foil row (at home, nothing withheld) keeps the
// fixture honest: there the section and the pointer both render.
func TestRestockCuesWithheldLeavesRestockingOut(t *testing.T) {
	for _, c := range withheldStates {
		snap, id, warrants := resellerLowSageEvening(c.inside)
		a := snap.Actors[id]
		if c.set != nil {
			c.set(snap, a)
		}
		if got := sim.RestockCuesWithheld(snap, a); got != c.withheld {
			t.Fatalf("%s: sim.RestockCuesWithheld = %v, want %v", c.name, got, c.withheld)
		}
		p := Build(snap, id, warrants)
		out := combinedPrompt(Render(p, DefaultRenderConfig()))
		if c.withheld {
			if p.Restocking != nil || strings.Contains(out, "## Restocking") {
				t.Errorf("%s: the producer withholds the wake, so Build must leave '## Restocking' out:\n%s", c.name, out)
			}
			if strings.Contains(out, "see Restocking") || !strings.Contains(out, "1. Your stock of sage is running low.\n") {
				t.Errorf("%s: want the bare low-stock wake line, no pointer:\n%s", c.name, out)
			}
			continue
		}
		if !strings.Contains(out, "## Restocking") || !strings.Contains(out, "see Restocking.") {
			t.Errorf("%s: want '## Restocking' and the wake pointing at it:\n%s", c.name, out)
		}
	}
}

// growerLowRaspberriesEvening is resellerLowSageEvening turned grower: Elizabeth
// sells raspberries from her own bush, has none, remembers the bush, and carries a
// forage wake for them. At home the "## Your own sources to restock from" section
// renders and the wake points at it.
func growerLowRaspberriesEvening(inside sim.StructureID) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, _ := resellerLowSageEvening(inside)
	a := snap.Actors[id]
	a.RestockPolicy = foragePolicy("raspberries", 10)
	a.Goods = sim.GoodsOf(map[sim.ItemKind]int{"raspberries": 0})
	a.KnownPlaces = remembersGather("raspberries", "bush1")
	snap.VillageObjects["bush1"] = forageBush(id, "raspberries", 6)
	wake := sim.WarrantMeta{
		TriggerActorID: id,
		Reason:         sim.RestockWarrantReason{Item: "raspberries", Source: sim.RestockSourceForage, Ground: sim.ForageGroundOwn},
	}
	return snap, id, []sim.WarrantMeta{wake}
}

// TestRestockCuesWithheldLeavesForageOut is the forage half of the lockstep: the
// producer holds forage wakes on the same predicate, so each withheld state must take
// the forage section out, and a forage wake that meets such a prompt must be bare.
func TestRestockCuesWithheldLeavesForageOut(t *testing.T) {
	const pointer = "see " + ownForageSection + "."
	for _, c := range withheldStates {
		snap, id, warrants := growerLowRaspberriesEvening(c.inside)
		a := snap.Actors[id]
		if c.set != nil {
			c.set(snap, a)
		}
		if got := sim.RestockCuesWithheld(snap, a); got != c.withheld {
			t.Fatalf("%s: sim.RestockCuesWithheld = %v, want %v", c.name, got, c.withheld)
		}
		p := Build(snap, id, warrants)
		out := combinedPrompt(Render(p, DefaultRenderConfig()))
		if c.withheld {
			if p.Forage != nil || strings.Contains(out, "## "+ownForageSection) {
				t.Errorf("%s: the producer withholds the wake, so Build must leave the forage section out:\n%s", c.name, out)
			}
			if strings.Contains(out, pointer) || !strings.Contains(out, "1. Your stock of raspberries is running low.\n") {
				t.Errorf("%s: want the bare low-stock wake line, no pointer:\n%s", c.name, out)
			}
			continue
		}
		if !strings.Contains(out, "## "+ownForageSection+"\n") || !strings.Contains(out, pointer) {
			t.Errorf("%s: want the forage section and the wake pointing at it:\n%s", c.name, out)
		}
	}
}

// TestRestockWakeForItemNotInSectionIsBare: the sage wake was stamped while sage was
// low; by the prompt sage is back on the shelf and only milk is low. "## Restocking"
// still renders, for milk, but it has nothing about sage, so the sage wake must not
// send her to it.
func TestRestockWakeForItemNotInSectionIsBare(t *testing.T) {
	snap, id, warrants := resellerLowSageEvening(sageHome)
	a := snap.Actors[id]
	a.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "sage", Source: sim.RestockSourceBuy, Max: 4},
		{Item: "milk", Source: sim.RestockSourceBuy, Max: 4},
	}}
	a.Goods = sim.GoodsOf(map[sim.ItemKind]int{"sage": 4, "milk": 0})
	prudence := snap.Actors["prudence"]
	prudence.Goods.Set("milk", 6)
	prudence.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "sage", Source: sim.RestockSourceForage, Max: 12},
		{Item: "milk", Source: sim.RestockSourceProduce, Max: 12},
	}}
	snap.ItemKinds["milk"] = &sim.ItemKindDef{Name: "milk", DisplayLabel: "milk", Category: sim.ItemCategoryFood}
	snap.Recipes["milk"] = &sim.ItemRecipe{OutputItem: "milk", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2}
	out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
	if !strings.Contains(out, "## Restocking\n") || !strings.Contains(out, "0 milk on hand") {
		t.Fatalf("fixture should render '## Restocking' for milk:\n%s", out)
	}
	if strings.Contains(out, "see Restocking") || !strings.Contains(out, "1. Your stock of sage is running low.\n") {
		t.Errorf("the sage wake must be bare when the section has no sage line:\n%s", out)
	}
}
