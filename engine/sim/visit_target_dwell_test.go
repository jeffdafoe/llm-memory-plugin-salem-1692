package sim

import (
	"testing"
	"time"
)

// visit_target_dwell_test.go — LLM-1064. The re-drink (rearmDwellAtSource) and
// the dwell drip (actorAtCreditObject) use the same rule as the arrival drink:
// the object the actor walked to (VisitTargetObjectID) wins while the actor
// stands within one of its pin, even where another object's pin wins the tile.

// rearmTestWorldWithBench is rearmTestWorld plus a named bench whose pin sits 2
// tiles east of the well's pin, and the actor moved onto the ring tile between
// them: Chebyshev 1 from both pins, which the nearest-pin resolver gives to the
// bench (its id sorts first).
func rearmTestWorldWithBench(t *testing.T) (*World, *Actor) {
	t.Helper()
	w, actor, well := rearmTestWorld()
	zero := 0
	w.VillageObjects["a_bench"] = &VillageObject{
		ID: "a_bench", DisplayName: "Bench", AssetID: "bench",
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		Pos: WorldPos{X: well.Pos.X + 2*TileSize, Y: well.Pos.Y},
	}
	w.Assets["bench"] = &Asset{ID: "bench"}
	pin := well.Pos.Tile()
	actor.Pos = TilePos{X: pin.X + 1, Y: pin.Y}
	if id, _ := resolveLoiteringObject(w, actor.Pos, LoiterAttributionTiles); id != "a_bench" {
		t.Fatalf("fixture: the actor's tile resolves to %q, want the bench", id)
	}
	return w, actor
}

// TestVisitTarget_NoTargetKeepsTheNearestPinRule: an actor placed on the tile
// (no walk, no target) still resolves to the bench and gets no re-drink — the
// rule only changes for the actor who walked to the well.
func TestVisitTarget_NoTargetKeepsTheNearestPinRule(t *testing.T) {
	w, actor := rearmTestWorldWithBench(t)
	if _, err := ApplyDwellTick(time.Unix(1_700_000_000, 0).UTC()).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 13 {
		t.Errorf("thirst = %d, want 13 (no re-drink without a walked-to target)", got)
	}
}

// TestVisitTarget_RedrinkAndDripAtTheWalkedToWell: the same tile, but the actor
// walked to the well. The re-drink bursts at the well and stamps its credit, and
// the drip keeps running there (actorAtCreditObject), down to the floor.
func TestVisitTarget_RedrinkAndDripAtTheWalkedToWell(t *testing.T) {
	w, actor := rearmTestWorldWithBench(t)
	actor.VisitTargetObjectID = "well"
	t0 := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(t0).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 5 {
		t.Fatalf("thirst = %d, want 5 (13 - 8 re-drink burst at the well)", got)
	}
	if _, ok := thirstCreditFor(actor, "well"); !ok {
		t.Fatal("no thirst dwell credit at the well after the re-drink")
	}
	if _, err := ApplyDwellTick(t0.Add(30 * time.Minute)).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0+30m: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 3 {
		t.Errorf("thirst = %d, want 3 (the drip continued at the well)", got)
	}
}

// TestVisitTarget_DripSurvivesLosingTheTarget (LLM-1064): the drip checks the
// credit's own object, not the transient visit target, so a credit begun at the
// walked-to well keeps dripping after the target is gone (a reload drops it).
func TestVisitTarget_DripSurvivesLosingTheTarget(t *testing.T) {
	w, actor := rearmTestWorldWithBench(t)
	actor.VisitTargetObjectID = "well"
	t0 := time.Unix(1_700_000_000, 0).UTC()
	if _, err := ApplyDwellTick(t0).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 5 {
		t.Fatalf("thirst = %d, want 5 after the re-drink", got)
	}
	actor.VisitTargetObjectID = "" // as after a reload
	if _, err := ApplyDwellTick(t0.Add(30 * time.Minute)).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0+30m: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 3 {
		t.Errorf("thirst = %d, want 3 (the drip continues without the target)", got)
	}
}

// TestVisitTarget_IndoorActorIgnoresTheTarget (LLM-1064): an actor inside a
// building is not at an outdoor source, whatever its last walk was.
func TestVisitTarget_IndoorActorIgnoresTheTarget(t *testing.T) {
	w, actor := rearmTestWorldWithBench(t)
	actor.VisitTargetObjectID = "well"
	actor.InsideStructureID = "some_house"
	if id, obj := refreshObjectHere(w, actor); obj != nil && id == "well" {
		t.Errorf("refreshObjectHere = %q for an indoor actor, want not the well", id)
	}
}

// TestVisitTarget_CompletionSurvivesLosingTheTarget (LLM-1064): a drink started
// at the walked-to well lands when it completes even if the target is gone by
// then — the completion checks that the actor is still within reach of the
// drink's own object.
func TestVisitTarget_CompletionSurvivesLosingTheTarget(t *testing.T) {
	w, actor := rearmTestWorldWithBench(t)
	actor.VisitTargetObjectID = "well"
	now := time.Unix(1_700_000_000, 0).UTC()
	if r := startRefreshHere(w, actor.ID, actor, "", now); !r.Started || r.ObjectID != "well" {
		t.Fatalf("start = %+v, want a drink at the well", r)
	}
	actor.VisitTargetObjectID = ""
	if n := CompleteDueSourceActivities(w, now.Add(time.Hour)); n != 1 {
		t.Fatalf("completed %d, want 1", n)
	}
	if got := actor.Needs["thirst"]; got >= 13 {
		t.Errorf("thirst = %d, want below 13 (the drink landed at the well)", got)
	}
}

// TestVisitTarget_RepairDrinksAtTheMendedSite (LLM-1064): the repair drink names
// its site. An earlier walk's target (another source in reach) does not veto it,
// and neither does the nearest-pin resolver picking the bench.
func TestVisitTarget_RepairDrinksAtTheMendedSite(t *testing.T) {
	w, actor := rearmTestWorldWithBench(t)
	zero := 0
	well := w.VillageObjects["well"]
	// A spring whose pin is the actor's own tile, and the actor's earlier walk.
	w.VillageObjects["spring"] = &VillageObject{
		ID: "spring", DisplayName: "Spring", AssetID: "well-stone",
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		Pos:       WorldPos{X: well.Pos.X + TileSize, Y: well.Pos.Y},
		Refreshes: []*ObjectRefresh{{Attribute: "thirst", Amount: -3}},
	}
	actor.VisitTargetObjectID = "spring"
	now := time.Unix(1_700_000_000, 0).UTC()
	if r := startRefreshHere(w, actor.ID, actor, "well", now); !r.Started || r.ObjectID != "well" {
		t.Fatalf("repair start = %+v, want a drink at the mended well", r)
	}
	if n := CompleteDueSourceActivities(w, now.Add(time.Hour)); n != 1 {
		t.Fatalf("completed %d, want 1", n)
	}
	if got := actor.Needs["thirst"]; got != 5 {
		t.Errorf("thirst = %d, want 5 (13 - 8 at the well, not the spring's -3)", got)
	}
}
