package pg

// Real-pg integration tests for the last-sighting record (LLM-1110). Run against
// embedded Postgres with the prod-baseline schema + post-baseline migrations
// applied; skipped under `go test -short`.
//
// They prove what the in-memory fake cannot: that a sighting and the coverage
// start survive a genuine SaveWorld → LoadWorld through the real columns (the
// restart the whole table exists for), that the batched unnest upsert replaces
// rows, and that the window delete removes exactly the rows the loader would
// refuse.

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// sightingWorld sets up a checkpointable world holding the given records and
// coverage start. Times are truncated to microseconds to match timestamptz.
func sightingWorld(repo sim.Repository, since time.Time, recs map[sim.ActorID]map[sim.ActorID]sim.SightingRecord) *sim.World {
	w := checkpointableWorld(repo)
	w.Environment.SightingsSince = since.UTC().Truncate(time.Microsecond)
	w.SightingLedger = make(map[sim.ActorID]map[sim.ActorID]sim.SightingRecord)
	for viewer, bySeen := range recs {
		w.SightingLedger[viewer] = make(map[sim.ActorID]sim.SightingRecord)
		for seen, rec := range bySeen {
			rec.At = rec.At.UTC().Truncate(time.Microsecond)
			w.SightingLedger[viewer][seen] = rec
		}
	}
	return w
}

// TestIntegration_Sighting_RoundTrip — a restart keeps what Moses saw, where,
// and since when the record runs.
func TestIntegration_Sighting_RoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	since := now.Add(-10 * 24 * time.Hour)
	w := sightingWorld(repo, since, map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
		"moses": {
			"elizabeth": {At: now.Add(-26 * time.Hour), PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"},
			"josiah":    {At: now.Add(-2 * time.Hour), PlaceKind: sim.SightingPlaceRoad},
		},
	})
	cp := w.BuildCheckpointSnapshot()
	cp.StampSightingWindow(now)
	if err := SaveWorld(ctx, repo, cp); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	if got := loaded.SightingLedger["moses"]["elizabeth"]; got != w.SightingLedger["moses"]["elizabeth"] {
		t.Errorf("moses→elizabeth after reload = %+v, want %+v", got, w.SightingLedger["moses"]["elizabeth"])
	}
	if got := loaded.SightingLedger["moses"]["josiah"]; got != w.SightingLedger["moses"]["josiah"] {
		t.Errorf("moses→josiah after reload = %+v, want %+v", got, w.SightingLedger["moses"]["josiah"])
	}
	if !loaded.Environment.SightingsSince.Equal(w.Environment.SightingsSince) {
		t.Errorf("SightingsSince after reload = %v, want %v", loaded.Environment.SightingsSince, w.Environment.SightingsSince)
	}
}

// TestIntegration_Sighting_NoCoverageIsNull — a world that has not swept yet
// stores NULL and reloads as zero (so no "have not seen" line can render).
func TestIntegration_Sighting_NoCoverageIsNull(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	w := sightingWorld(repo, time.Time{}, nil)
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	var since *time.Time
	if err := f.Pool.QueryRow(ctx, `SELECT sightings_since FROM world_state WHERE id = 1`).Scan(&since); err != nil {
		t.Fatalf("read sightings_since: %v", err)
	}
	if since != nil {
		t.Errorf("sightings_since = %v, want NULL before the first sweep", *since)
	}
	loaded, err := LoadWorld(ctx, repo, true)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	if !loaded.Environment.SightingsSince.IsZero() {
		t.Errorf("SightingsSince after reload = %v, want zero", loaded.Environment.SightingsSince)
	}
}

// TestIntegration_Sighting_UpsertReplacesRow — a newer sighting replaces the
// row (time AND place), and the row count does not grow.
func TestIntegration_Sighting_UpsertReplacesRow(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	w := sightingWorld(repo, now.Add(-time.Hour*48), map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
		"moses": {"elizabeth": {At: now.Add(-26 * time.Hour), PlaceKind: sim.SightingPlaceInside, PlaceID: "inn"}},
	})
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld 1: %v", err)
	}
	later := sim.SightingRecord{At: now.Add(-5 * time.Minute), PlaceKind: sim.SightingPlaceNear, PlaceID: "well"}
	w.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{"moses": {"elizabeth": later}}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld 2: %v", err)
	}
	pairs, err := repo.Sightings.LoadAll(ctx)
	if err != nil {
		t.Fatalf("Sightings.LoadAll: %v", err)
	}
	if len(pairs) != 1 {
		t.Fatalf("stored %d row(s), want 1: %+v", len(pairs), pairs)
	}
	p := pairs[0]
	if p.ViewerID != "moses" || p.SeenID != "elizabeth" || !p.At.Equal(later.At) || p.PlaceKind != later.PlaceKind || p.PlaceID != later.PlaceID {
		t.Errorf("row = %+v, want the later sighting %+v", p, later)
	}
}

// TestIntegration_Sighting_WindowDeletesStaleAndFuture — the checkpoint deletes
// rows past the window and rows stamped in the future, even when memory no
// longer holds them (a departed visitor's rows), and spares rows inside it.
func TestIntegration_Sighting_WindowDeletesStaleAndFuture(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	// Seed the table directly, as rows left by earlier checkpoints.
	for _, row := range []struct {
		viewer, seen string
		at           time.Time
	}{
		{"moses", "elizabeth", now.Add(-time.Hour)},
		// In the window but NOT in memory (the viewer was not swept this time):
		// the delete must spare it.
		{"moses", "db-only", now.Add(-3 * 24 * time.Hour)},
		// Exactly on the bounds: kept (the delete is strictly outside).
		{"moses", "at-cutoff", now.Add(-sim.SightingWindow)},
		{"moses", "at-upper", now.Add(sim.ContactFutureSkewTolerance)},
		{"moses", "vstr-0001", now.Add(-sim.SightingWindow - time.Hour)},
		{"vstr-0001", "moses", now.Add(-sim.SightingWindow - time.Hour)},
		{"moses", "bad-clock", now.Add(time.Hour)},
	} {
		if _, err := f.Pool.Exec(ctx,
			`INSERT INTO actor_sighting (actor_id, seen_id, seen_at, place_kind, place_id) VALUES ($1, $2, $3, 'road', '')`,
			row.viewer, row.seen, row.at); err != nil {
			t.Fatalf("seed %s→%s: %v", row.viewer, row.seen, err)
		}
	}

	// Memory holds only the live pair.
	w := sightingWorld(repo, now.Add(-30*24*time.Hour), map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
		"moses": {"elizabeth": {At: now.Add(-time.Hour), PlaceKind: sim.SightingPlaceRoad}},
	})
	cp := w.BuildCheckpointSnapshot()
	cp.StampSightingWindow(now)
	if err := SaveWorld(ctx, repo, cp); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}

	pairs, err := repo.Sightings.LoadAll(ctx)
	if err != nil {
		t.Fatalf("Sightings.LoadAll: %v", err)
	}
	kept := map[sim.ActorID]bool{}
	for _, p := range pairs {
		if p.ViewerID != "moses" {
			t.Errorf("row %s→%s survived; only moses rows are inside the window", p.ViewerID, p.SeenID)
			continue
		}
		kept[p.SeenID] = true
	}
	for _, want := range []sim.ActorID{"elizabeth", "db-only", "at-cutoff", "at-upper"} {
		if !kept[want] {
			t.Errorf("moses→%s was deleted; it is inside the window", want)
		}
	}
	for _, gone := range []sim.ActorID{"vstr-0001", "bad-clock"} {
		if kept[gone] {
			t.Errorf("moses→%s survived; it is outside the window", gone)
		}
	}
}

// TestIntegration_Sighting_NoWindowNoDelete — a snapshot that did not come
// through CheckpointNow (no window stamped) deletes nothing.
func TestIntegration_Sighting_NoWindowNoDelete(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := f.Pool.Exec(ctx,
		`INSERT INTO actor_sighting (actor_id, seen_id, seen_at, place_kind, place_id) VALUES ('moses', 'old', $1, 'road', '')`,
		now.Add(-sim.SightingWindow-time.Hour)); err != nil {
		t.Fatalf("seed: %v", err)
	}
	w := sightingWorld(repo, now, nil)
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	pairs, err := repo.Sightings.LoadAll(ctx)
	if err != nil {
		t.Fatalf("Sightings.LoadAll: %v", err)
	}
	if len(pairs) != 1 {
		t.Errorf("rows = %+v, want the old row kept when no window is set", pairs)
	}
}
