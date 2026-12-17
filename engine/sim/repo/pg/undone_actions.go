package pg

import (
	"context"
	"fmt"
)

// undone_actions.go — LLM-1370. What a crash undid, marked in the action log.
//
// Purses, packs and orders are saved at the checkpoint. A row of agent_action_log is
// written at once, so it outlives a crash that the deed itself does not. Each row carries
// a number (durable_seq) that the world goroutine gives out when the deed is done, and
// each checkpoint saves the last number it has seen (world_state.durable_log_seq), in the
// same transaction as the purses. A row with a higher number tells of something that the
// saved world does not know.
//
// The order comes from that number, not from a time or from the row's id. A clock can
// jump, and a deed can be in the save while its row still waits in the write queue and
// gets its id later.
//
// A start goes on counting from the saved number, so after a crash a new row can have the
// number of an undone one. That does no harm: a row is judged once, at the start that
// marks it, and a marked row stays marked.
//
// A graceful stop can leave a row to mark too: the village goes on for a moment between
// the last checkpoint and the end of the world goroutine, and what is done then is not
// saved.

// UndoneActionsRepo is the pg sim.UndoneActionsRepo.
type UndoneActionsRepo struct {
	pool Pool
}

// markUndoneActionsSQL marks the rows that are newer than the save. Served by
// ix_agent_action_log_durable_seq.
//
// The rows stay. Who counts coins, rules on dealings or tells a day reads result = 'ok'.
//
// What the magistrate's recovery needs is not marked: the `ruled` rows of a case, the
// payment it ordered and its `brought_case` row. A ruling that a crash cut off is not
// undone. The runner reads it from these rows and carries it out again with the same
// words and the same sum, and it writes no second payment row (loadCourtRecordSQL). That
// holds only while the saved world has the case; without it nothing is ever recovered,
// so then they are undone like the rest.
//
// A row without a number was written before LLM-1370 and is never marked.
const markUndoneActionsSQL = `
UPDATE agent_action_log al
   SET result = 'undone'
 WHERE al.durable_seq > (SELECT durable_log_seq FROM world_state WHERE id = 1)
   AND al.result = 'ok'
   AND NOT EXISTS (
       SELECT 1 FROM court_case c
        WHERE (al.action_type IN ('ruled', 'brought_case') AND c.id = al.payload->>'case_id')
           OR (al.action_type = 'paid' AND c.id = al.payload->>'court_case_id')
   )`

// MarkUndone runs markUndoneActionsSQL. One statement, so a start that dies in it has
// marked all or nothing, and a start that is made again finds the same save and marks the
// same rows.
func (r *UndoneActionsRepo) MarkUndone(ctx context.Context) (int, error) {
	tag, err := r.pool.Exec(ctx, markUndoneActionsSQL)
	if err != nil {
		return 0, fmt.Errorf("pg undone actions MarkUndone: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
