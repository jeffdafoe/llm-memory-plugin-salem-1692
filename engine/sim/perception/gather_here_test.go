package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// gather_here_test.go — LLM-1063. An NPC eats at a bush only through gather ->
// consume (LLM-87), and gather takes no source argument: sim.ResolveGatherSource
// picks the object. Its nearest-object gate gives nothing when a named object
// that is not gatherable (a bench) owns the actor's tile, unless the actor
// walked to the bush. The eat/drink list must not tell an actor it is at a bush
// that gather will not harvest, and must not drop a bush that gather will
// harvest because the in-place drink resolves the tile to another object.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "hungry_at_bush_behind_bench",
			summary: "LLM-1063: Joseph stands on the pin of a stocked raspberry bush, red on hunger, but a bench's pin " +
				"sits on the same tile and the bench's id sorts first, so gather resolves the tile to the bench and " +
				"harvests nothing. The list does not say he is at the bush; it offers the other raspberry bush, " +
				"with a destination.",
			build: hungryAtBushBehindBenchScenario,
		},
	)
}

// bushBehindBenchPos is the shared anchor of the bench and the bush. It is far
// from every object of the public-works fixture.
var bushBehindBenchPos = sim.WorldPos{X: 1200, Y: 1200}

// raspberryBush is a free raspberry bush at pos with its pin on its anchor. Its
// one row is the eat-and-pick shape (hunger, Amount < 0, a GatherItem, finite
// stock), which no NPC in-place path applies (npcAutoAppliesRefreshRow).
func raspberryBush(id sim.VillageObjectID, pos sim.WorldPos, stock int) *sim.VillageObject {
	zero, full := 0, 3
	return &sim.VillageObject{
		ID: id, DisplayName: "Raspberry Bush", Pos: pos,
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		Refreshes: []*sim.ObjectRefresh{{Attribute: "hunger", Amount: -1, GatherItem: "raspberries", AvailableQuantity: &stock, MaxQuantity: &full}},
	}
}

// hungryAtBushBehindBenchScenario: the public-works fixture, a stocked bush
// (rasp_bush) and a named bench (a_bench, no refresh rows, id sorts first) that
// share one pin, a second stocked raspberry bush (rasp_far) away from it, and
// Joseph on the shared pin, red on hunger, with no walked-to target.
func hungryAtBushBehindBenchScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := publicWorksSnapshot(100)
	zero := 0
	snap.VillageObjects[overlapBenchID] = &sim.VillageObject{
		ID: overlapBenchID, DisplayName: "Bench", Pos: bushBehindBenchPos,
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
	}
	snap.VillageObjects["rasp_bush"] = raspberryBush("rasp_bush", bushBehindBenchPos, 3)
	snap.VillageObjects["rasp_far"] = raspberryBush("rasp_far", sim.WorldPos{X: 1600, Y: 600}, 3)
	j := snap.Actors[pwJoseph]
	j.Pos = bushBehindBenchPos.Tile()
	j.Needs = map[sim.NeedKey]int{"hunger": sim.NeedMax * 9 / 10}
	return snap, pwJoseph, nil
}

// TestFreeSourceBushBehindBenchIsNotHere is the first LLM-1063 Done when: a
// stocked bush whose pin covers the actor's tile while a lower-id bench's pin
// owns it, and no walked-to target. Gather harvests nothing there, so the bush
// is not offered as "you are at it"; the same-name bush the actor can gather
// after a walk is offered instead, with its destination.
func TestFreeSourceBushBehindBenchIsNotHere(t *testing.T) {
	snap, actorID, _ := hungryAtBushBehindBenchScenario()
	a := snap.Actors[actorID]
	if !sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, a.Pos, "rasp_bush") {
		t.Fatal("fixture: the actor is not at rasp_bush's pin")
	}
	if got, _ := sim.ResolveLoiteringObject(snap.VillageObjects, snap.Assets, a.Pos, sim.LoiterAttributionTiles); got != overlapBenchID {
		t.Fatalf("fixture: the tile resolves to %q, want the bench", got)
	}
	if got, _, _ := sim.ResolveGatherSource(snap.VillageObjects, snap.Assets, a.Pos, actorID, "", nil, nil); got != "" {
		t.Fatalf("fixture: gather resolves to %q, want nothing", got)
	}
	if sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, a.Pos, "rasp_far") {
		t.Fatal("fixture: a move_to to rasp_far would no-op")
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 1 || free[0].ObjectID != "rasp_far" || free[0].Here {
		t.Fatalf("free sources = %+v, want only rasp_far, not Here", free)
	}

	section := eatDrinkSection(combinedPrompt(Render(Build(snap, actorID, nil), DefaultRenderConfig())))
	if !strings.Contains(section, "(destination: rasp_far)") {
		t.Errorf("eat/drink list does not offer rasp_far:\n%s", section)
	}
	if strings.Contains(section, "you are at the Raspberry Bush") || strings.Contains(section, "(destination: rasp_bush)") {
		t.Errorf("eat/drink list offers the bush gather will not harvest:\n%s", section)
	}
}

// TestFreeSourceBushBehindBenchWithoutSiblingIsLeftOut: the same tile with no
// other raspberry bush in the village. Nothing is offered in its place.
func TestFreeSourceBushBehindBenchWithoutSiblingIsLeftOut(t *testing.T) {
	snap, actorID, _ := hungryAtBushBehindBenchScenario()
	delete(snap.VillageObjects, "rasp_far")
	a := snap.Actors[actorID]

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 0 {
		t.Fatalf("free sources = %+v, want none", free)
	}
}

// TestFreeSourceBushBehindBenchIsHereForTheActorWhoWalkedThere: the same tile,
// but the actor walked to the bush (GatherTargetObjectID). walkedToGatherSeed
// skips the nearest-object gate for a walked-to source, so gather harvests the
// bush and it is listed as Here.
func TestFreeSourceBushBehindBenchIsHereForTheActorWhoWalkedThere(t *testing.T) {
	snap, actorID, _ := hungryAtBushBehindBenchScenario()
	a := snap.Actors[actorID]
	a.GatherTargetObjectID = "rasp_bush"

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 1 || free[0].ObjectID != "rasp_bush" || !free[0].Here {
		t.Fatalf("free sources = %+v, want only rasp_bush, marked Here", free)
	}
}

// TestFreeSourceOnlyTheBushGatherPicksIsHere: two stocked bushes of different
// kinds share one pin, and the raspberry bush's id sorts first. The actor
// restocks blueberries by foraging and holds none, so gather, with the actor's
// own restock inputs, prefers the blueberry bush (LLM-93). Only that bush is
// listed as Here; gather never harvests the raspberry bush from this tile.
func TestFreeSourceOnlyTheBushGatherPicksIsHere(t *testing.T) {
	snap, actorID, a := mixedBushFixture(t)
	snap.RestockReorderPct = 25
	snap.VillageObjects["a_rasp"] = raspberryBush("a_rasp", bushBehindBenchPos, 3)
	blue := raspberryBush("blue_bush", bushBehindBenchPos, 3)
	blue.DisplayName = "Blueberry Bush"
	blue.Refreshes[0].GatherItem = "blueberries"
	snap.VillageObjects["blue_bush"] = blue
	a.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "blueberries", Source: sim.RestockSourceForage, Max: 10}}}
	if got, _, _ := sim.ResolveGatherSource(snap.VillageObjects, snap.Assets, a.Pos, actorID, "", nil, nil); got != "a_rasp" {
		t.Fatalf("fixture: without restock inputs gather resolves to %q, want a_rasp", got)
	}
	low := sim.LowForageItems(a.RestockPolicy, a.Goods.Counts(), snap.RestockReorderPct)
	if got, _, _ := sim.ResolveGatherSource(snap.VillageObjects, snap.Assets, a.Pos, actorID, "", low, sim.ForageItems(a.RestockPolicy)); got != "blue_bush" {
		t.Fatalf("fixture: with the actor's restock inputs gather resolves to %q, want blue_bush", got)
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 1 || free[0].ObjectID != "blue_bush" || !free[0].Here {
		t.Fatalf("free sources = %+v, want only blue_bush, marked Here", free)
	}
}

// mixedBush is a raspberry bush that also carries an NPC-auto hunger row (an
// infinite row with no GatherItem, the shape an NPC eats from in place), so it
// is on both the drink path and the gather path for hunger.
func mixedBush(id sim.VillageObjectID, pos sim.WorldPos, gatherStock int) *sim.VillageObject {
	obj := raspberryBush(id, pos, gatherStock)
	obj.Refreshes = append([]*sim.ObjectRefresh{{Attribute: "hunger", Amount: -2}}, obj.Refreshes...)
	return obj
}

// mixedBushFixture puts the actor, red on hunger, on pos with no walked-to
// target, and removes the bench and the far bush of the base scenario.
func mixedBushFixture(t *testing.T) (*sim.Snapshot, sim.ActorID, *sim.ActorSnapshot) {
	t.Helper()
	snap, actorID, _ := hungryAtBushBehindBenchScenario()
	delete(snap.VillageObjects, overlapBenchID)
	delete(snap.VillageObjects, "rasp_bush")
	delete(snap.VillageObjects, "rasp_far")
	return snap, actorID, snap.Actors[actorID]
}

// TestFreeSourceMixedBushKeptWhenGatherPicksIt is the second LLM-1063 Done
// when: a stocked bush that also carries a same-need NPC-auto row. The actor's
// tile resolves to an empty sibling bush (its id sorts first), so the drink
// path gives the tile to the sibling, but gather prefers the stocked bush
// (LLM-93). The stocked bush stays listed, as Here.
func TestFreeSourceMixedBushKeptWhenGatherPicksIt(t *testing.T) {
	snap, actorID, a := mixedBushFixture(t)
	snap.VillageObjects["a_rasp"] = raspberryBush("a_rasp", bushBehindBenchPos, 0)
	snap.VillageObjects["rasp_mixed"] = mixedBush("rasp_mixed", bushBehindBenchPos, 3)
	if !snap.VillageObjects["rasp_mixed"].HasNPCAutoRefreshRow("hunger") {
		t.Fatal("fixture: rasp_mixed has no NPC-auto hunger row")
	}
	if got, _ := sim.ResolveLoiteringObject(snap.VillageObjects, snap.Assets, a.Pos, sim.LoiterAttributionTiles); got != "a_rasp" {
		t.Fatalf("fixture: the tile resolves to %q, want the empty a_rasp", got)
	}
	if got, _, _ := sim.ResolveGatherSource(snap.VillageObjects, snap.Assets, a.Pos, actorID, "", nil, nil); got != "rasp_mixed" {
		t.Fatalf("fixture: gather resolves to %q, want rasp_mixed", got)
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 1 || free[0].ObjectID != "rasp_mixed" || !free[0].Here {
		t.Fatalf("free sources = %+v, want only rasp_mixed, marked Here", free)
	}
}

// TestFreeSourceMixedBushEmptyGatherRowDoesNotSaveIt: gather resolves to the
// mixed bush (the actor walked to it, which skips the bench's gate), but its
// gather row is empty, and the drink path gives the tile to the bench. Neither
// path can feed the actor there, so the bush is left out.
func TestFreeSourceMixedBushEmptyGatherRowDoesNotSaveIt(t *testing.T) {
	snap, actorID, a := mixedBushFixture(t)
	zero := 0
	snap.VillageObjects[overlapBenchID] = &sim.VillageObject{
		ID: overlapBenchID, DisplayName: "Bench", Pos: bushBehindBenchPos,
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
	}
	snap.VillageObjects["rasp_mixed"] = mixedBush("rasp_mixed", bushBehindBenchPos, 0)
	// Only the gather target is set: the visit target would put the bush on the
	// drink path (LLM-1064), and this test isolates the gather path.
	a.GatherTargetObjectID = "rasp_mixed"
	if got, _, row := sim.ResolveGatherSource(snap.VillageObjects, snap.Assets, a.Pos, actorID, a.GatherTargetObjectID, nil, nil); got != "rasp_mixed" || row == nil || row.HasStock() {
		t.Fatalf("fixture: gather resolves to %q (row %+v), want rasp_mixed with an empty row", got, row)
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 0 {
		t.Fatalf("free sources = %+v, want none", free)
	}
}

// TestFreeSourceMixedBushBlockedGatherDoesNotSaveIt: a stocked mixed bush
// behind the bench, no walked-to target. The bench owns the tile for both the
// drink path and gather's nearest-object gate, so the bush is left out.
func TestFreeSourceMixedBushBlockedGatherDoesNotSaveIt(t *testing.T) {
	snap, actorID, a := mixedBushFixture(t)
	zero := 0
	snap.VillageObjects[overlapBenchID] = &sim.VillageObject{
		ID: overlapBenchID, DisplayName: "Bench", Pos: bushBehindBenchPos,
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
	}
	snap.VillageObjects["rasp_mixed"] = mixedBush("rasp_mixed", bushBehindBenchPos, 3)
	if got, _, _ := sim.ResolveGatherSource(snap.VillageObjects, snap.Assets, a.Pos, actorID, "", nil, nil); got != "" {
		t.Fatalf("fixture: gather resolves to %q, want nothing", got)
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 0 {
		t.Fatalf("free sources = %+v, want none", free)
	}
}
