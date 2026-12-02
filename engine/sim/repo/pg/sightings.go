package pg

import (
	"context"
	"fmt"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// SightingsRepo reads and writes actor_sighting — whom each actor last saw,
// where and when (LLM-1110). One row per ordered (viewer, seen) pair.
//
// SaveSnapshot is ONE batched upsert followed by ONE predicate DELETE, both in
// the caller's checkpoint Tx. Batched (unnest over parallel arrays) rather than a
// statement per row because the row count is the number of pairs that have seen
// each other inside the window — hundreds, rewritten every checkpoint — and a
// round trip per row would hold the checkpoint Tx open far longer than the rest
// of the write.
type SightingsRepo struct {
	pool Pool
}

// NewSightingsRepo constructs a SightingsRepo against the given pool. Normal
// wiring is pg.NewRepository.
func NewSightingsRepo(pool Pool) *SightingsRepo {
	return &SightingsRepo{pool: pool}
}

const loadSightingsSQL = `
SELECT actor_id, seen_id, seen_at, place_kind, place_id
  FROM actor_sighting`

// upsertSightingsSQL writes every pair in one statement. unnest zips the five
// parallel arrays into rows. The in-memory ledger is authoritative (it holds the
// last sighting only), so a conflict replaces the whole row.
const upsertSightingsSQL = `
INSERT INTO actor_sighting (actor_id, seen_id, seen_at, place_kind, place_id)
SELECT * FROM unnest($1::text[], $2::text[], $3::timestamptz[], $4::text[], $5::text[])
ON CONFLICT (actor_id, seen_id) DO UPDATE SET
    seen_at    = EXCLUDED.seen_at,
    place_kind = EXCLUDED.place_kind,
    place_id   = EXCLUDED.place_id`

// deleteStaleSightingsSQL is the table's only reclamation path: rows past the
// window, and rows stamped beyond the future tolerance — exactly the rows
// sim.RehydrateSightingLedger would refuse to load. Without it the table grows
// for the life of the world, because a visitor whose name is outside the
// persona table gets a fresh actor id every visit and visitors are covered on
// purpose.
const deleteStaleSightingsSQL = `
DELETE FROM actor_sighting
 WHERE seen_at < $1 OR seen_at > $2`

// advisoryLockSightingsSQL serializes concurrent checkpoint writers on this
// table, matching actor_contact. Transaction-scoped.
const advisoryLockSightingsSQL = `SELECT pg_advisory_xact_lock(hashtext('actor_sighting_snapshot'), 0)`

// LoadAll reads every persisted row. A dumb read: the window and the validation
// live in sim.RehydrateSightingLedger, which owns the clock.
func (r *SightingsRepo) LoadAll(ctx context.Context) ([]sim.SightingPair, error) {
	rows, err := r.pool.Query(ctx, loadSightingsSQL)
	if err != nil {
		return nil, fmt.Errorf("pg sightings LoadAll query: %w", err)
	}
	defer rows.Close()

	var out []sim.SightingPair
	for rows.Next() {
		var (
			actorID, seenID, placeKind, placeID string
			seenAt                              time.Time
		)
		if err := rows.Scan(&actorID, &seenID, &seenAt, &placeKind, &placeID); err != nil {
			return nil, fmt.Errorf("pg sightings LoadAll scan: %w", err)
		}
		out = append(out, sim.SightingPair{
			ViewerID:  sim.ActorID(actorID),
			SeenID:    sim.ActorID(seenID),
			At:        seenAt,
			PlaceKind: sim.SightingPlaceKind(placeKind),
			PlaceID:   placeID,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg sightings LoadAll iter: %w", err)
	}
	return out, nil
}

// SaveSnapshot upserts the flattened ledger, then deletes rows outside
// [staleBefore, validUntil]. The delete runs after the upsert in the same Tx, so
// a pair this checkpoint refreshed is judged on its new time. Either bound unset
// skips the delete ("I don't know what time it is" deletes nothing).
//
// An empty or self-referential pair is an upstream bug: refuse it here so the
// failing checkpoint names it, rather than letting the CHECK constraint reject
// the whole batch with a less specific error.
func (r *SightingsRepo) SaveSnapshot(ctx context.Context, tx sim.Tx, pairs []sim.SightingPair, staleBefore, validUntil time.Time) error {
	if tx == nil {
		return fmt.Errorf("pg sightings SaveSnapshot: nil tx")
	}
	if len(pairs) == 0 && staleBefore.IsZero() {
		return nil
	}
	if _, err := tx.Exec(ctx, advisoryLockSightingsSQL); err != nil {
		return fmt.Errorf("pg sightings SaveSnapshot: advisory lock: %w", err)
	}

	if len(pairs) > 0 {
		viewers := make([]string, len(pairs))
		seen := make([]string, len(pairs))
		at := make([]time.Time, len(pairs))
		kinds := make([]string, len(pairs))
		places := make([]string, len(pairs))
		for i, p := range pairs {
			if p.ViewerID == "" || p.SeenID == "" {
				return fmt.Errorf("pg sightings SaveSnapshot: empty pair id (viewer=%q seen=%q)", p.ViewerID, p.SeenID)
			}
			if p.ViewerID == p.SeenID {
				return fmt.Errorf("pg sightings SaveSnapshot: self-pair for %q", p.ViewerID)
			}
			viewers[i] = string(p.ViewerID)
			seen[i] = string(p.SeenID)
			at[i] = p.At
			kinds[i] = string(p.PlaceKind)
			places[i] = p.PlaceID
		}
		if _, err := tx.Exec(ctx, upsertSightingsSQL, viewers, seen, at, kinds, places); err != nil {
			return fmt.Errorf("pg sightings SaveSnapshot: upsert %d row(s): %w", len(pairs), err)
		}
	}
	if !staleBefore.IsZero() && !validUntil.IsZero() {
		if _, err := tx.Exec(ctx, deleteStaleSightingsSQL, staleBefore, validUntil); err != nil {
			return fmt.Errorf("pg sightings SaveSnapshot: delete outside [%s, %s]: %w", staleBefore, validUntil, err)
		}
	}
	return nil
}
