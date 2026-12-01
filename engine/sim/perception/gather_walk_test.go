package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// gather_walk_test.go — LLM-1073. A free source the actor does NOT stand at is a
// walk destination. After the walk, gather harvests the object's FIRST gatherable
// row (sim.FirstGatherableRow), not a row picked by need. So the eat/drink list
// offers a walk to a gather-only source for a need only when that first row eases
// the need: an eat-and-pick row for it (Amount < 0) with stock.

// farBushPos is away from the actor's tile in mixedBushFixture
// (bushBehindBenchPos), so a source there is never Here.
var farBushPos = sim.WorldPos{X: 1600, Y: 600}

// yieldRow is a forage-to-sell row: no need (Amount 0), a GatherItem, finite
// stock. Gather harvests it; it eases nothing.
func yieldRow(item sim.ItemKind) *sim.ObjectRefresh {
	stock, full := 3, 3
	return &sim.ObjectRefresh{Amount: 0, GatherItem: item, AvailableQuantity: &stock, MaxQuantity: &full}
}

// gatherAtDestination returns the object and row gather harvests after the actor
// walks to id: the actor on the object's pin with id as its walked-to target, as
// the arrival leaves it (handleGatherTargetOnArrival). It passes the actor's own
// forage rights, as the gather command does. It moves the actor, so call it
// after the list assertions.
func gatherAtDestination(snap *sim.Snapshot, actorID sim.ActorID, id sim.VillageObjectID) (sim.VillageObjectID, *sim.ObjectRefresh) {
	a := snap.Actors[actorID]
	a.Pos = snap.VillageObjects[id].Pos.Tile()
	a.GatherTargetObjectID = id
	got, _, row := sim.ResolveGatherSource(snap.VillageObjects, snap.Assets, a.Pos, actorID, a.GatherTargetObjectID,
		nil, sim.ForageItems(a.RestockPolicy))
	return got, row
}

// TestFreeSourceFarYieldRowFirstIsNotListed is the first LLM-1073 Done when: a
// stocked raspberry bush the actor does not stand at, whose first gatherable row
// is yield-only and whose hunger row comes after it. Gather there would harvest
// the yield row and never ease hunger, so the bush is not offered for hunger.
// The rows are in the order the loader gives them (gather_item "blueberries"
// sorts before "raspberries", loadAllSQLOR).
func TestFreeSourceFarYieldRowFirstIsNotListed(t *testing.T) {
	snap, actorID, a := mixedBushFixture(t)
	bush := raspberryBush("rasp_yield_first", farBushPos, 3)
	bush.Refreshes = append([]*sim.ObjectRefresh{yieldRow("blueberries")}, bush.Refreshes...)
	snap.VillageObjects["rasp_yield_first"] = bush
	if sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, a.Pos, "rasp_yield_first") {
		t.Fatal("fixture: the actor stands at rasp_yield_first")
	}
	if row, _, ok := sim.FirstGatherableRow(bush); !ok || !row.IsYieldOnly() {
		t.Fatalf("fixture: first gatherable row = %+v, want the yield-only row", row)
	}
	if objectRefreshMagnitude(bush, "hunger") <= 0 {
		t.Fatal("fixture: rasp_yield_first does not ease hunger by magnitude")
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 0 {
		t.Fatalf("free sources = %+v, want none", free)
	}

	section := eatDrinkSection(combinedPrompt(Render(Build(snap, actorID, nil), DefaultRenderConfig())))
	if strings.Contains(section, "rasp_yield_first") {
		t.Errorf("eat/drink list offers the bush whose gather eases nothing:\n%s", section)
	}

	// After the walk gather never reaches the hunger row. For this actor, who
	// has no forage right to the yield row (MayGatherSource), it resolves
	// nothing at all.
	if got, row := gatherAtDestination(snap, actorID, "rasp_yield_first"); got != "" || row != nil {
		t.Errorf("after the walk gather resolves to %q (row %+v), want nothing", got, row)
	}
}

// TestFreeSourceFarYieldRowFirstIsNotListedForAForager: the same bush, but the
// actor forages blueberries, so gather after the walk harvests the yield row.
// That still does not ease hunger, so the bush is not offered for hunger.
func TestFreeSourceFarYieldRowFirstIsNotListedForAForager(t *testing.T) {
	snap, actorID, a := mixedBushFixture(t)
	a.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "blueberries", Source: sim.RestockSourceForage, Max: 10}}}
	bush := raspberryBush("rasp_yield_first", farBushPos, 3)
	bush.Refreshes = append([]*sim.ObjectRefresh{yieldRow("blueberries")}, bush.Refreshes...)
	snap.VillageObjects["rasp_yield_first"] = bush

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 0 {
		t.Fatalf("free sources = %+v, want none", free)
	}

	if got, row := gatherAtDestination(snap, actorID, "rasp_yield_first"); got != "rasp_yield_first" || row == nil || !row.IsYieldOnly() {
		t.Errorf("after the walk gather resolves to %q (row %+v), want rasp_yield_first's yield row", got, row)
	}
}

// TestFreeSourceFarHungerRowFirstIsListed is the paired case: the same bush with
// the hunger row first, which the loader gives when the yield row's gather_item
// sorts after "raspberries". Gather there eases hunger, so the bush is offered,
// with a destination.
func TestFreeSourceFarHungerRowFirstIsListed(t *testing.T) {
	snap, actorID, a := mixedBushFixture(t)
	bush := raspberryBush("rasp_hunger_first", farBushPos, 3)
	bush.Refreshes = append(bush.Refreshes, yieldRow("seeds"))
	snap.VillageObjects["rasp_hunger_first"] = bush
	if row, _, ok := sim.FirstGatherableRow(bush); !ok || row.Attribute != "hunger" {
		t.Fatalf("fixture: first gatherable row = %+v, want the hunger row", row)
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 1 || free[0].ObjectID != "rasp_hunger_first" || free[0].Here {
		t.Fatalf("free sources = %+v, want only rasp_hunger_first, not Here", free)
	}

	section := eatDrinkSection(combinedPrompt(Render(Build(snap, actorID, nil), DefaultRenderConfig())))
	if !strings.Contains(section, "(destination: rasp_hunger_first)") {
		t.Errorf("eat/drink list does not offer rasp_hunger_first:\n%s", section)
	}

	if got, row := gatherAtDestination(snap, actorID, "rasp_hunger_first"); got != "rasp_hunger_first" || row == nil ||
		row.Attribute != "hunger" || row.Amount >= 0 {
		t.Errorf("after the walk gather resolves to %q (row %+v), want rasp_hunger_first's hunger row", got, row)
	}
}

// TestFreeSourceFarEmptyHungerRowIsNotListed: the hunger row is the first
// gatherable row but has no stock. The magnitude scan already drops it; this pins
// that the new check agrees.
func TestFreeSourceFarEmptyHungerRowIsNotListed(t *testing.T) {
	snap, actorID, a := mixedBushFixture(t)
	snap.VillageObjects["rasp_empty"] = raspberryBush("rasp_empty", farBushPos, 0)

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 0 {
		t.Fatalf("free sources = %+v, want none", free)
	}
}

// TestFreeSourceFarWellYieldRowFirstIsListed guards the drink path: a well the
// actor does not stand at, with an NPC-auto thirst row (infinite, no GatherItem)
// and a yield-only water-pail row, the live well shape. Its first gatherable row
// is the pail, but arrival applies the thirst row, so the well stays listed for
// thirst.
func TestFreeSourceFarWellYieldRowFirstIsListed(t *testing.T) {
	snap, actorID, a := mixedBushFixture(t)
	a.Needs = map[sim.NeedKey]int{"thirst": sim.NeedMax * 9 / 10}
	zero := 0
	well := &sim.VillageObject{
		ID: "far_well", DisplayName: "Far Well", Pos: farBushPos,
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		Refreshes: []*sim.ObjectRefresh{{Attribute: "thirst", Amount: -3}, yieldRow("water")},
	}
	snap.VillageObjects["far_well"] = well
	if row, _, ok := sim.FirstGatherableRow(well); !ok || !row.IsYieldOnly() {
		t.Fatalf("fixture: first gatherable row = %+v, want the pail row", row)
	}
	if !well.HasNPCAutoRefreshRow("thirst") {
		t.Fatal("fixture: far_well has no NPC-auto thirst row")
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "thirst")
	found := false
	for _, fs := range free {
		if fs.ObjectID == "far_well" && !fs.Here {
			found = true
		}
	}
	if !found {
		t.Fatalf("free sources = %+v, want far_well listed, not Here", free)
	}
}
