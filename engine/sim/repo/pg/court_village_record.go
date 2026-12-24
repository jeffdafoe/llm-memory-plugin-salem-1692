package pg

import (
	"context"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// court_village_record.go — the record of the whole village, for the court's search
// (LLM-1562).

// loadVillageRecordSQL is every row of a time, whoever wrote it.
//
// The table is never trimmed and has no index on occurred_at alone, so there is one branch
// for each way through idx_agent_action_log_npc (actor_id, occurred_at): the rows of every
// actor, and the rows without an id, which are the travelers' and the Magistrate's. No row is
// in both, so UNION ALL is enough. An actor who is deleted takes his rows with him (the
// foreign key cascades), so none are missed here.
//
// $1/$2 the window, $3 the row cap.
const loadVillageRecordSQL = `
SELECT occurred_at, action_type, payload, speaker_name, source
  FROM (
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id = ANY(ARRAY(SELECT id FROM actor))
       AND al.occurred_at >= $1 AND al.occurred_at < $2 AND al.result = 'ok'
    UNION ALL
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id IS NULL
       AND al.occurred_at >= $1 AND al.occurred_at < $2 AND al.result = 'ok'
  ) rows
 ORDER BY occurred_at ASC, id ASC
 LIMIT $3`

// LoadVillageRecord returns every row in [start, end), oldest first, at most limit rows.
func (r *ActionLogRepo) LoadVillageRecord(ctx context.Context, start, end time.Time, limit int) ([]sim.SimDayEvent, error) {
	return r.queryDealings(ctx, "of the village", loadVillageRecordSQL, start, end, limit)
}
