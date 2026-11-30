package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pin_overlap_test.go — LLM-1053. Two tests decide "is the actor at this
// source": move_to no-ops per object (sim.ActorAtObjectPin), while every
// in-place drink resolves ONE object for the tile (findRefreshObjectNear →
// sim.ResolveLoiteringObject: nearest pin, ties by lowest id). Where another
// named object's pin overlaps a well's, the actor can stand at the well by the
// first test while the second gives the tile to the other object: a walk to the
// well no-ops and no drink comes. The eat/drink list must not offer that well,
// and must not let it hide a same-name well the actor can use.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "thirsty_at_well_behind_bench",
			summary: "LLM-1053: Joseph stands on the pin of the well by the Mill, red on thirst, but a bench's pin " +
				"sits on the same tile and the bench's id sorts first, so the in-place drink resolves the tile to " +
				"the bench. A walk to that well no-ops and no drink comes there, so the list leaves it out and " +
				"offers the centre well, with a destination that lands.",
			build: thirstyAtWellBehindBenchScenario,
		},
	)
}

// overlapBenchID sorts before "mill_well", so ResolveLoiteringObject gives a tile
// both pins cover equally to the bench (ties break by lowest id).
const overlapBenchID = sim.VillageObjectID("a_bench")

// thirstyAtWellBehindBenchScenario: the public-works fixture with the mill well
// mended, a named bench (no refresh rows) whose pin is the well's pin, and
// Joseph (who stands on that tile) red on thirst. The centre well, also named
// "Well", is the only other free drink.
func thirstyAtWellBehindBenchScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := publicWorksSnapshot(100)
	well := snap.VillageObjects["mill_well"]
	well.DamagedAt = time.Time{}
	zero := 0
	snap.VillageObjects[overlapBenchID] = &sim.VillageObject{
		ID: overlapBenchID, DisplayName: "Bench", Pos: well.Pos,
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
	}
	j := snap.Actors[pwJoseph]
	j.Pos = well.Pos.Tile()
	j.Needs = map[sim.NeedKey]int{"thirst": sim.NeedMax * 9 / 10}
	return snap, pwJoseph, nil
}

// TestFreeSourceBehindAnotherPinIsLeftOut is the LLM-1053 Done when: two pins
// overlap at the actor's tile, the resolver picks the non-source, and the actor
// did not walk to the well (no visit target, LLM-1064). The list
// does not offer the well the actor cannot use, and the same-name well it can
// use survives the per-label dedup with a destination: a move_to there is not a
// no-op, and its pin resolves to that well (the tile the arrival drink resolves
// from, when the arrival parks on the pin).
func TestFreeSourceBehindAnotherPinIsLeftOut(t *testing.T) {
	snap, actorID, _ := thirstyAtWellBehindBenchScenario()
	a := snap.Actors[actorID]
	if !sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, a.Pos, "mill_well") {
		t.Fatal("fixture: the actor is not at mill_well's pin")
	}
	if got, _ := sim.ResolveLoiteringObject(snap.VillageObjects, snap.Assets, a.Pos, sim.LoiterAttributionTiles); got != overlapBenchID {
		t.Fatalf("fixture: the tile resolves to %q, want the bench", got)
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "thirst")
	if len(free) != 1 || free[0].ObjectID != "centre_well" || free[0].Here {
		t.Fatalf("free sources = %+v, want only centre_well, not Here", free)
	}

	// The path the prompt names: a walk to the centre well goes somewhere, and
	// its pin resolves to it.
	if sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, a.Pos, "centre_well") {
		t.Fatal("fixture: a move_to to centre_well would no-op")
	}
	pin, ok := sim.ObjectLoiterPin(snap.VillageObjects, snap.Assets, "centre_well")
	if !ok {
		t.Fatal("centre_well has no loiter pin")
	}
	if got, _ := sim.ResolveLoiteringObject(snap.VillageObjects, snap.Assets, pin, sim.LoiterAttributionTiles); got != "centre_well" {
		t.Fatalf("centre_well's pin resolves to %q, not to centre_well", got)
	}

	section := eatDrinkSection(combinedPrompt(Render(Build(snap, actorID, nil), DefaultRenderConfig())))
	if !strings.Contains(section, "(destination: centre_well)") {
		t.Errorf("eat/drink list does not offer the centre well:\n%s", section)
	}
	if strings.Contains(section, "you are at the Well") || strings.Contains(section, "(destination: mill_well)") {
		t.Errorf("eat/drink list offers the well the actor cannot use:\n%s", section)
	}
}

// TestFreeSourceBehindAnotherPinAtItsDestinationIsKept (LLM-1064): the actor
// stands at no well, and the nearer well's own pin is shared with a bench whose
// id sorts first. A walk there still drinks at the well — it ends within reach of
// the well's pin and makes it the visit target, which the in-place drink prefers
// — so the nearer well is the one offered, with its destination.
func TestFreeSourceBehindAnotherPinAtItsDestinationIsKept(t *testing.T) {
	snap, actorID, _ := thirstyAtWellBehindBenchScenario()
	a := snap.Actors[actorID]
	a.Pos = sim.WorldPos{X: 1000, Y: 1000}.Tile() // nearer the mill well than the centre well
	if sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, a.Pos, "mill_well") {
		t.Fatal("fixture: the actor is at mill_well's pin")
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "thirst")
	if len(free) != 1 || free[0].ObjectID != "mill_well" || free[0].Here {
		t.Fatalf("free sources = %+v, want only mill_well, not Here", free)
	}
}

// TestFreeSourceBehindAnotherPinIsKeptForTheActorWhoWalkedThere (LLM-1064): the
// same shared tile as the Done-when case, but the actor walked to the mill well
// (VisitTargetObjectID). The in-place drink prefers the walked-to well, so it is
// usable and listed as Here.
func TestFreeSourceBehindAnotherPinIsKeptForTheActorWhoWalkedThere(t *testing.T) {
	snap, actorID, _ := thirstyAtWellBehindBenchScenario()
	a := snap.Actors[actorID]
	a.VisitTargetObjectID = "mill_well"

	free := gatherFreeSatiationSources(snap, actorID, a, "thirst")
	if len(free) != 1 || free[0].ObjectID != "mill_well" || !free[0].Here {
		t.Fatalf("free sources = %+v, want only mill_well, marked Here", free)
	}
}

// TestFreeSourceOverlapSameNameSiblingStays (LLM-1053): two same-name wells share
// a pin, the actor stands on it, and the tile resolves to a_well (its id sorts
// first). mill_well's anchor is the nearer one, so before LLM-1053 it sorted
// first and won the per-label dedup though the in-place drink goes to a_well.
// Now a_well, the one the drink resolves to, is the one listed, as Here.
func TestFreeSourceOverlapSameNameSiblingStays(t *testing.T) {
	snap, actorID, _ := thirstyAtWellBehindBenchScenario()
	delete(snap.VillageObjects, overlapBenchID)
	mill := snap.VillageObjects["mill_well"]
	sibling := *mill
	sibling.ID = "a_well"
	// Anchor 2 tiles east, pin pulled back 2 tiles west: the same pin as the
	// mill well, from a farther anchor.
	sibling.Pos = sim.WorldPos{X: mill.Pos.X + 2*sim.TileSize, Y: mill.Pos.Y}
	minusTwo, zero := -2, 0
	sibling.LoiterOffsetX = &minusTwo
	sibling.LoiterOffsetY = &zero
	snap.VillageObjects["a_well"] = &sibling
	a := snap.Actors[actorID]
	millPin, _ := sim.ObjectLoiterPin(snap.VillageObjects, snap.Assets, "mill_well")
	sibPin, _ := sim.ObjectLoiterPin(snap.VillageObjects, snap.Assets, "a_well")
	if millPin != sibPin || a.Pos != millPin {
		t.Fatalf("fixture: pins %v / %v, actor %v — want one shared pin under the actor", millPin, sibPin, a.Pos)
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "thirst")
	if len(free) != 1 || free[0].ObjectID != "a_well" || !free[0].Here {
		t.Fatalf("free sources = %+v, want only a_well, marked Here", free)
	}
}

// TestFreeSourceOverlapBushIsKept (LLM-1053): a bush carries no NPC-auto row; an
// NPC eats there through gather, which resolves its own source
// (ResolveGatherSource) and, among overlapping bushes, prefers one with stock
// (LLM-93). Here the actor's tile resolves to an empty sibling bush, yet gather
// picks the stocked one, so the stocked bush stays listed as Here. Dropping it
// by the drink resolver would hide a meal the actor can take.
func TestFreeSourceOverlapBushIsKept(t *testing.T) {
	snap, actorID, _ := thirstyAtWellBehindBenchScenario()
	delete(snap.VillageObjects, overlapBenchID)
	pos := sim.WorldPos{X: 1200, Y: 1200}
	zero, three, none := 0, 3, 0
	bush := func(id sim.VillageObjectID, stock *int) *sim.VillageObject {
		return &sim.VillageObject{
			ID: id, DisplayName: "Raspberry Bush", Pos: pos,
			LoiterOffsetX: &zero, LoiterOffsetY: &zero,
			Refreshes: []*sim.ObjectRefresh{{Attribute: "hunger", Amount: -1, GatherItem: "raspberries", AvailableQuantity: stock, MaxQuantity: &three}},
		}
	}
	snap.VillageObjects["a_rasp"] = bush("a_rasp", &none) // empty, and its id sorts first
	snap.VillageObjects["rasp_bush"] = bush("rasp_bush", &three)
	a := snap.Actors[actorID]
	a.Pos = pos.Tile()
	a.Needs = map[sim.NeedKey]int{"hunger": sim.NeedMax * 9 / 10}
	if got, _ := sim.ResolveLoiteringObject(snap.VillageObjects, snap.Assets, a.Pos, sim.LoiterAttributionTiles); got != "a_rasp" {
		t.Fatalf("fixture: the tile resolves to %q, want the empty a_rasp", got)
	}
	if got, _, _ := sim.ResolveGatherSource(snap.VillageObjects, snap.Assets, a.Pos, actorID, "", nil, nil); got != "rasp_bush" {
		t.Fatalf("fixture: gather resolves to %q, want rasp_bush", got)
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "hunger")
	if len(free) != 1 || free[0].ObjectID != "rasp_bush" || !free[0].Here {
		t.Fatalf("free sources = %+v, want rasp_bush, marked Here", free)
	}
}

// TestFreeSourceWalkedToWinsOverTheNearestPin (LLM-1064): two drink sources'
// pins both cover the actor's tile. The actor walked to the spring, while the
// nearest-pin resolver gives the tile to the well (its id sorts first). The
// in-place drink uses the spring, so the spring is listed as Here and the well
// is not listed at all (a walk there no-ops, and no drink comes from it).
func TestFreeSourceWalkedToWinsOverTheNearestPin(t *testing.T) {
	snap, actorID, _ := thirstyAtWellBehindBenchScenario()
	delete(snap.VillageObjects, overlapBenchID)
	delete(snap.VillageObjects, "centre_well")
	mill := snap.VillageObjects["mill_well"]
	spring := *mill
	spring.ID = "spring"
	spring.DisplayName = "Spring"
	spring.Pos = sim.WorldPos{X: mill.Pos.X + sim.TileSize, Y: mill.Pos.Y} // pin 1 tile east
	snap.VillageObjects["spring"] = &spring
	a := snap.Actors[actorID]
	a.Pos = sim.TilePos{X: mill.Pos.Tile().X, Y: mill.Pos.Tile().Y} // on the well's pin, 1 from the spring's
	a.VisitTargetObjectID = "spring"
	if got, _ := sim.ResolveLoiteringObject(snap.VillageObjects, snap.Assets, a.Pos, sim.LoiterAttributionTiles); got != "mill_well" {
		t.Fatalf("fixture: the tile resolves to %q, want mill_well", got)
	}

	free := gatherFreeSatiationSources(snap, actorID, a, "thirst")
	if len(free) != 1 || free[0].ObjectID != "spring" || !free[0].Here {
		t.Fatalf("free sources = %+v, want only spring, marked Here", free)
	}
}

// TestFreeSourceIndoorActorIgnoresTheVisitTarget (LLM-1064): indoors, the sim
// falls back to the nearest-pin rule whatever the last walk was, and so does the
// list: the walked-to well behind the bench is not offered as Here.
func TestFreeSourceIndoorActorIgnoresTheVisitTarget(t *testing.T) {
	snap, actorID, _ := thirstyAtWellBehindBenchScenario()
	a := snap.Actors[actorID]
	a.VisitTargetObjectID = "mill_well"
	a.InsideStructureID = "mill"

	free := gatherFreeSatiationSources(snap, actorID, a, "thirst")
	for _, fs := range free {
		if fs.ObjectID == "mill_well" {
			t.Fatalf("free sources = %+v, want no mill_well for an indoor actor", free)
		}
	}
}
