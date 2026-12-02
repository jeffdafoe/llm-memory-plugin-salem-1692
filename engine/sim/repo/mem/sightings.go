package mem

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// SightingsRepo is an in-memory implementation of sim.SightingsRepo (LLM-1110).
// It follows the pg tier's contract exactly: SaveSnapshot UPSERTS the supplied
// pairs by (viewer, seen) — rows it is not handed are kept — then, when both
// window bounds are set, deletes every row outside [staleBefore, validUntil].
// An empty or self-referential pair is an error, as in pg.
type SightingsRepo struct {
	rows map[[2]sim.ActorID]sim.SightingPair
}

func NewSightingsRepo() *SightingsRepo {
	return &SightingsRepo{rows: make(map[[2]sim.ActorID]sim.SightingPair)}
}

// Seed replaces the stored rows (test setup).
func (r *SightingsRepo) Seed(pairs []sim.SightingPair) {
	r.rows = make(map[[2]sim.ActorID]sim.SightingPair, len(pairs))
	for _, p := range pairs {
		r.rows[[2]sim.ActorID{p.ViewerID, p.SeenID}] = p
	}
}

// LoadAll returns every stored row, ordered (viewer, seen) for determinism.
// SightingPair holds only values, so the returned slice is the caller's own.
func (r *SightingsRepo) LoadAll(_ context.Context) ([]sim.SightingPair, error) {
	out := make([]sim.SightingPair, 0, len(r.rows))
	for _, p := range r.rows {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ViewerID != out[j].ViewerID {
			return out[i].ViewerID < out[j].ViewerID
		}
		return out[i].SeenID < out[j].SeenID
	})
	return out, nil
}

// SaveSnapshot mirrors the pg tier: validate, upsert, then the window delete.
// Validation runs before any write, so a bad pair leaves the store unchanged —
// the pg Tx would roll back the same way.
func (r *SightingsRepo) SaveSnapshot(_ context.Context, _ sim.Tx, pairs []sim.SightingPair, staleBefore, validUntil time.Time) error {
	for _, p := range pairs {
		if p.ViewerID == "" || p.SeenID == "" {
			return fmt.Errorf("mem sightings SaveSnapshot: empty pair id (viewer=%q seen=%q)", p.ViewerID, p.SeenID)
		}
		if p.ViewerID == p.SeenID {
			return fmt.Errorf("mem sightings SaveSnapshot: self-pair for %q", p.ViewerID)
		}
	}
	if r.rows == nil {
		r.rows = make(map[[2]sim.ActorID]sim.SightingPair)
	}
	for _, p := range pairs {
		r.rows[[2]sim.ActorID{p.ViewerID, p.SeenID}] = p
	}
	if !staleBefore.IsZero() && !validUntil.IsZero() {
		for k, p := range r.rows {
			if p.At.Before(staleBefore) || p.At.After(validUntil) {
				delete(r.rows, k)
			}
		}
	}
	return nil
}
