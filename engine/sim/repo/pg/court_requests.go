package pg

import (
	"context"
	"fmt"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// CourtRequestsRepo reads and writes court_visibility_request (LLM-1319). Unlike the cases
// it is not part of the checkpoint: the court's runner writes each request at once, because
// the world does not hold it and a checkpoint could not save it.
type CourtRequestsRepo struct {
	pool Pool
}

// NewCourtRequestsRepo constructs a CourtRequestsRepo.
func NewCourtRequestsRepo(pool Pool) *CourtRequestsRepo {
	return &CourtRequestsRepo{pool: pool}
}

const loadCourtRequestsSQL = `
SELECT case_id, want, why, scene_id, asked_at, mailed_at
  FROM court_visibility_request`

const saveCourtRequestSQL = `
INSERT INTO court_visibility_request (case_id, want, why, scene_id, asked_at, mailed_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (case_id) DO UPDATE SET
    want      = EXCLUDED.want,
    why       = EXCLUDED.why,
    scene_id  = EXCLUDED.scene_id,
    asked_at  = EXCLUDED.asked_at,
    mailed_at = EXCLUDED.mailed_at`

// LoadVisibilityRequests loads every request, in no order.
func (r *CourtRequestsRepo) LoadVisibilityRequests(ctx context.Context) ([]sim.CourtVisibilityRequest, error) {
	rows, err := r.pool.Query(ctx, loadCourtRequestsSQL)
	if err != nil {
		return nil, fmt.Errorf("pg court_requests load query: %w", err)
	}
	defer rows.Close()
	var out []sim.CourtVisibilityRequest
	for rows.Next() {
		var (
			q        sim.CourtVisibilityRequest
			id       string
			mailedAt *time.Time // NULL scans into a nil pointer
		)
		if err := rows.Scan(&id, &q.Want, &q.Why, &q.SceneID, &q.AskedAt, &mailedAt); err != nil {
			return nil, fmt.Errorf("pg court_requests load scan: %w", err)
		}
		q.CaseID = sim.CourtCaseID(id)
		if mailedAt != nil {
			q.MailedAt = *mailedAt
		}
		out = append(out, q)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg court_requests load iter: %w", err)
	}
	return out, nil
}

// SaveVisibilityRequest writes one request, in the place of an earlier one for the case.
func (r *CourtRequestsRepo) SaveVisibilityRequest(ctx context.Context, q sim.CourtVisibilityRequest) error {
	var mailedAt any
	if !q.MailedAt.IsZero() {
		mailedAt = q.MailedAt
	}
	if _, err := r.pool.Exec(ctx, saveCourtRequestSQL, string(q.CaseID), q.Want, q.Why, q.SceneID, q.AskedAt, mailedAt); err != nil {
		return fmt.Errorf("pg court_requests save %s: %w", q.CaseID, err)
	}
	return nil
}
