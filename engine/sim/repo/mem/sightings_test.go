package mem

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The fake follows the pg contract (LLM-1110): upsert by pair, keep rows it is
// not handed, delete outside the window only when the window is set, refuse a
// bad pair without writing anything.
func TestSightingsRepo_FollowsThePgContract(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC)
	r := NewSightingsRepo()
	r.Seed([]sim.SightingPair{
		{ViewerID: "moses", SeenID: "elizabeth", At: now.Add(-time.Hour), PlaceKind: sim.SightingPlaceRoad},
		{ViewerID: "moses", SeenID: "josiah", At: now.Add(-2 * time.Hour), PlaceKind: sim.SightingPlaceRoad},
		{ViewerID: "moses", SeenID: "old", At: now.Add(-sim.SightingWindow - time.Hour), PlaceKind: sim.SightingPlaceRoad},
	})

	// An empty, unstamped checkpoint changes nothing.
	if err := r.SaveSnapshot(ctx, nil, nil, time.Time{}, time.Time{}); err != nil {
		t.Fatalf("empty save: %v", err)
	}
	if got, _ := r.LoadAll(ctx); len(got) != 3 {
		t.Fatalf("an empty unstamped save changed the rows: %+v", got)
	}

	// Upsert one pair, window stamped: the omitted in-window row stays, the old
	// row goes, the upserted row takes the new values.
	later := sim.SightingPair{ViewerID: "moses", SeenID: "elizabeth", At: now, PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}
	if err := r.SaveSnapshot(ctx, nil, []sim.SightingPair{later}, now.Add(-sim.SightingWindow), now.Add(5*time.Minute)); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, _ := r.LoadAll(ctx)
	if len(got) != 2 || got[0] != later || got[1].SeenID != "josiah" {
		t.Errorf("rows = %+v, want the updated elizabeth row and the kept josiah row", got)
	}

	// A bad pair is refused and nothing is written.
	bad := []sim.SightingPair{
		{ViewerID: "moses", SeenID: "new", At: now, PlaceKind: sim.SightingPlaceRoad},
		{ViewerID: "moses", SeenID: "moses", At: now, PlaceKind: sim.SightingPlaceRoad},
	}
	if err := r.SaveSnapshot(ctx, nil, bad, time.Time{}, time.Time{}); err == nil {
		t.Error("a self-pair was accepted")
	}
	if got, _ := r.LoadAll(ctx); len(got) != 2 {
		t.Errorf("a refused save wrote rows: %+v", got)
	}
}
