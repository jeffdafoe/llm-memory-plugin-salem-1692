package pg

import (
	"context"
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// ChangeNoticesRepo reads and writes change_notice (LLM-1373): the notices that no turn
// has told their villager yet, of residents and travelers alike.
//
// Each checkpoint replaces the whole table. A notice has no lasting id to update a row
// by, and the table is nearly always empty (about four notices a day).
type ChangeNoticesRepo struct {
	pool Pool
}

const loadChangeNoticesSQL = `
SELECT actor_id, kind, occurred_at, asleep, data::text
  FROM change_notice
 ORDER BY position`

const insertChangeNoticeSQL = `
INSERT INTO change_notice (position, actor_id, kind, occurred_at, asleep, data)
VALUES ($1, $2, $3, $4, $5, $6::json)`

const deleteChangeNoticesSQL = `DELETE FROM change_notice`

const advisoryLockChangeNoticesSQL = `SELECT pg_advisory_xact_lock(hashtext('change_notice_snapshot'), 0)`

// LoadAll loads every saved notice, each villager's in the order of his inbox. It does
// not look into the data: the world decides what it can read.
func (r *ChangeNoticesRepo) LoadAll(ctx context.Context) ([]sim.StoredNotice, error) {
	rows, err := r.pool.Query(ctx, loadChangeNoticesSQL)
	if err != nil {
		return nil, fmt.Errorf("pg change_notices LoadAll query: %w", err)
	}
	defer rows.Close()
	var out []sim.StoredNotice
	for rows.Next() {
		var n sim.StoredNotice
		if err := rows.Scan(&n.ActorID, &n.Kind, &n.OccurredAt, &n.Asleep, &n.Data); err != nil {
			return nil, fmt.Errorf("pg change_notices LoadAll scan: %w", err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg change_notices LoadAll iter: %w", err)
	}
	return out, nil
}

// SaveSnapshot replaces the table's content inside the checkpoint Tx.
func (r *ChangeNoticesRepo) SaveSnapshot(ctx context.Context, tx sim.Tx, notices []sim.StoredNotice) error {
	if tx == nil {
		return fmt.Errorf("pg change_notices SaveSnapshot: nil tx")
	}
	if _, err := tx.Exec(ctx, advisoryLockChangeNoticesSQL); err != nil {
		return fmt.Errorf("pg change_notices SaveSnapshot: advisory lock: %w", err)
	}
	if _, err := tx.Exec(ctx, deleteChangeNoticesSQL); err != nil {
		return fmt.Errorf("pg change_notices SaveSnapshot: delete: %w", err)
	}
	for i, n := range notices {
		if _, err := tx.Exec(ctx, insertChangeNoticeSQL,
			i, string(n.ActorID), string(n.Kind), n.OccurredAt, n.Asleep, n.Data,
		); err != nil {
			return fmt.Errorf("pg change_notices SaveSnapshot: insert actor=%s kind=%s: %w", n.ActorID, n.Kind, err)
		}
	}
	return nil
}
