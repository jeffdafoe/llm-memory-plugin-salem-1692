package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// hearth_cooking_golden_test.go — LLM-474 fixtures. Hannah Boggs at her post
// with porridge on the books, across the four fire states the cue distinguishes:
// burning well, ebbing, dead, and no fireplace at all.
//
// The porridge recipe carries the hearth_lit BoostState in every fixture except
// the hearthless one, so the discriminator under test is the FIRE (and the
// presence of a hearth object), never the recipe.

// cookHearthClock is the fixed fire clock these fixtures measure burn time
// against — the hearth goldens' convention, restated here so the two files can
// drift apart without silently coupling.
var cookHearthClock = time.Date(2026, 7, 19, 12, 0, 0, 0, time.UTC)

// boostedPorridgeRecipes is the catalog every cooking fixture shares: porridge
// with a live-fire bonus. OutputQty/prices mirror the live catalog closely
// enough to read true without pinning the golden to production tuning.
func boostedPorridgeRecipes() map[sim.ItemKind]*sim.ItemRecipe {
	return map[sim.ItemKind]*sim.ItemRecipe{
		"porridge": {
			OutputItem: "porridge", OutputQty: 10, RateQty: 10, RatePerHours: 1,
			Inputs:         []sim.RecipeInput{{Item: "flour", Qty: 2}, {Item: "water", Qty: 5}},
			BoostState:     []sim.BoostState{{State: sim.BoostStateHearthLit, BonusQty: 3}},
			WholesalePrice: 2, RetailPrice: 3,
		},
	}
}

// cookAtHearth is the shared fixture body. litUntil sets the fire state relative
// to cookHearthClock; hearthTagged decides whether the Inn has a fireplace at
// all; wood is the firewood Hannah carries; batchOn puts a porridge batch on the
// fire, which is what lets the stoke cue speak under a calm sky.
func cookAtHearth(litUntil time.Duration, hearthTagged bool, wood int, batchOn bool) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 720
	start, end := 360, 1080
	inventory := map[sim.ItemKind]int{}
	if wood > 0 {
		inventory[sim.FirewoodItemKind] = wood
	}
	hannah := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		Pos:               sim.WorldPos{X: 100, Y: 100}.Tile(),
		InsideStructureID: "inn",
		WorkStructureID:   "inn",
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		Coins:             25,
		Needs:             map[sim.NeedKey]int{},
		Goods:             sim.GoodsOf(inventory),
		RestockPolicy:     producePolicy("porridge", 20),
	}
	if !batchOn {
		// The makings for a batch: with an empty pot the cooking line speaks only
		// of dishes she could start now (LLM-1219).
		hannah.Goods.Set("flour", 2)
		hannah.Goods.Set("water", 5)
	}
	if batchOn {
		hannah.ProductionItem = "porridge"
		hannah.ProductionBatchQty = 10
		hannah.ProductionRemainingSeconds = 2400
	}
	tags := []string{sim.TagBusiness}
	if hearthTagged {
		tags = append(tags, sim.TagHearth)
	}
	inn := &sim.VillageObject{
		ID:           "inn",
		DisplayName:  "Inn",
		Pos:          sim.WorldPos{X: 100, Y: 100},
		OwnerActorID: "hannah",
		Tags:         tags,
	}
	if hearthTagged {
		inn.HearthLitUntil = cookHearthClock.Add(litUntil)
	}
	snap := &sim.Snapshot{
		PublishedAt:       cookHearthClock,
		LocalMinuteOfDay:  &now,
		NeedThresholds:    sim.NeedThresholds{},
		Assets:            emptyAssetSet,
		HearthLowMinutes:  60,
		StokeWoodPerStoke: 1,
		Environment:       sim.WorldEnvironment{Weather: sim.WeatherClear},
		Actors:            map[sim.ActorID]*sim.ActorSnapshot{"hannah": hannah},
		Structures: map[sim.StructureID]*sim.Structure{
			"inn": plainStructure("inn", "Inn"),
		},
		VillageObjects:    map[sim.VillageObjectID]*sim.VillageObject{"inn": inn},
		Recipes:           boostedPorridgeRecipes(),
		RestockReorderPct: 25,
	}
	return snap, "hannah", nil
}

// cookAtBurningHearth: the fire is well in (four hours of burn left, far above
// the 60-min low line). The cooking stake renders its warm tier and the stoke
// cue is ABSENT — the case that forced this to be a separate view from
// HearthView, which gates the stoke tool and is nil while a fire burns well.
func cookAtBurningHearth() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return cookAtHearth(4*time.Hour, true, 2, false)
}

// cookAtEbbingHearth: embers — under the low line but still lit — with a
// porridge batch on. Both sections render: "## Your hearth" carries the remedy
// (wood in hand, stoke now) and the cooking line carries the stake. Neither
// repeats the other.
func cookAtEbbingHearth() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return cookAtHearth(30*time.Minute, true, 2, true)
}

// cookAtEbbingHearthNothingOn: the same embers and wood in hand, calm sky, but
// no batch on and nobody cold. The stoke cue stays silent — a low fire costs
// nothing here yet — while the cooking line still states the stake for the next
// batch. The live case: John Ellis kept the Tavern fire in all day for a bread
// bonus, some thirty sticks a week.
func cookAtEbbingHearthNothingOn() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return cookAtHearth(30*time.Minute, true, 2, false)
}

// cookAtColdHearthNothingOn (LLM-778): the fire out, six firewood in hand (as
// John Ellis carried), calm sky, nobody cold, nothing in the pot. The stoke cue
// and tool stay silent, so the cooking line must not put the fire's cost in
// the present: it ties the fire to the next batch. The old present-tense line
// had John promising to light a hearth he had no tool for, and inventing a
// "striker" he was waiting on.
func cookAtColdHearthNothingOn() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return cookAtHearth(-time.Hour, true, 6, false)
}

// cookAtColdHearthShelvesFull (LLM-1219): the same cold hearth and empty pot,
// with the makings in hand but no room for another batch. The produce tool is not
// offered, so nothing may speak of the pot: John Ellis, told of an empty pot he
// could not fill, ate bowl after bowl of stew instead.
func cookAtColdHearthShelvesFull() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, warrants := cookAtHearth(-time.Hour, true, 6, false)
	snap.Actors[id].Goods.Set("porridge", 18) // cap 20, and a batch makes 10
	return snap, id, warrants
}

// cookAtColdHearthNothingOnStorm (LLM-778, code_review): the same cold hearth
// and empty pot, but a storm overhead — so the fire has work now (the cold
// room) and "## Your hearth" offers stoke. The cooking line beside it speaks only
// of the pot ("the empty pot needs no fire"), so it cannot read as putting the
// fire off while the hearth section asks for it now.
func cookAtColdHearthNothingOnStorm() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, warrants := cookAtHearth(-time.Hour, true, 6, false)
	snap.Environment.Weather = sim.WeatherStorm
	return snap, id, warrants
}

// TestColdHearthNothingOnStormStillOffersStoke pins that branch: the hearth view
// is built (so stoke is offered), "## Your hearth" asks for the fire now, and the
// cooking line is scoped to the pot, never to the hearth as a whole.
func TestColdHearthNothingOnStormStillOffersStoke(t *testing.T) {
	snap, id, warrants := cookAtColdHearthNothingOnStorm()
	p := Build(snap, id, warrants)
	if p.Hearth == nil {
		t.Fatalf("no Hearth view under a storm: the stoke cue and tool would be missing")
	}
	got := combinedPrompt(Render(p, DefaultRenderConfig()))
	for _, want := range []string{"## Your hearth", "use the stoke tool now", "the empty pot needs no fire"} {
		if !strings.Contains(got, want) {
			t.Errorf("storm, empty pot: want %q in the prompt:\n%s", want, got)
		}
	}
	if strings.Contains(got, "no matter while nothing cooks") {
		t.Errorf("the cooking line speaks of the whole hearth, not the pot")
	}
}

// TestColdHearthNothingOnOffersNoStoke pins the payload side of LLM-778: with
// the hearth cold and nothing in the pot under a calm sky, the build carries the
// cooking view (cold, empty pot) and NO hearth view — the stoke tool rides the
// hearth view — and the rendered line speaks of the next batch, not of now.
func TestColdHearthNothingOnOffersNoStoke(t *testing.T) {
	snap, id, warrants := cookAtColdHearthNothingOn()
	p := Build(snap, id, warrants)
	if p.Hearth != nil {
		t.Fatalf("Hearth view built: the stoke cue and tool would be offered with nothing in the pot")
	}
	c := p.HearthCooking
	if c == nil || c.Lit || c.InPot != "" {
		t.Fatalf("HearthCooking = %+v, want a cold hearth with an empty pot", c)
	}
	got := combinedPrompt(Render(p, DefaultRenderConfig()))
	if !strings.Contains(got, "stands empty and the hearth under it is cold — the empty pot needs no fire") || !strings.Contains(got, "once a batch goes on") {
		t.Errorf("cooking line does not tie the cold fire to the next batch:\n%s", got)
	}
	if strings.Contains(got, "There is no fire under your pot") {
		t.Errorf("the old present-tense line is back")
	}
}

// cookAtDeadHearthNoWood: the fire is out, she carries none, and a porridge
// batch is on. The cooking line takes its coldest tier; the wood steer stays
// where it belongs, in the hearth section.
func cookAtDeadHearthNoWood() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return cookAtHearth(-time.Hour, true, 0, true)
}

// cookAtHearthlessKitchen: the same cook and the same boosted recipe in a
// kitchen with NO hearth object. Nothing renders — this is the fixture that pins
// the promise that every non-hearth kitchen in the village is untouched.
func cookAtHearthlessKitchen() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return cookAtHearth(0, false, 0, false)
}
