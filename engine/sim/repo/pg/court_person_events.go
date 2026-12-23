package pg

import (
	"context"
	"fmt"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// court_person_events.go — a villager's record as the court reads it (LLM-1513).
//
// A row of the log belongs to the one who acts: a handover is in the seller's day and not
// in the buyer's. The Magistrate read a buyer's day, saw the payment and no goods, and said
// in court that the goods never came. So the court also gets the rows of others that name
// the villager as the one who got something. The day notes do not get them, and go on with
// loadDayEventsSQL alone.

// receivedWhereSQL is the test that a row (al) of somebody else brought the villager ($1,
// named $4) goods or coins. An accepted gift is a `paid` row. The key that names the villager
// in these three kinds is the recipient; rowNamesVillagerSQL lets his id decide, and the
// name only for a row without one.
//
// A payment is left out when his own day has a `settled` row for it, which the engine
// writes at the same moment (sim.RecordPassiveSettlement): "Alice bought 3 nails from you
// for 6 coins" and "Alice paid Smith 6 coins for 3 nails" would read as two payments. His
// own row stays, because it also says when goods were ordered and not yet handed over. A
// payment without one (by order of the court, or from before those rows) is shown.
//
// The moment alone does not make the pair: one pass of the engine takes the rent of every
// lodger. The payer must be the same, by id, or by name for a traveler, who has no id in
// either row. A sale and a gift also have the number of the deal in both rows. IS NOT
// DISTINCT FROM is an = for which two NULLs are equal: no number in both, or no id in both.
var receivedWhereSQL = `al.action_type IN ('paid', 'delivered', 'refunded')
       AND ` + rowNamesVillagerSQL("$1", "$4") + `
       AND NOT (al.action_type = 'paid' AND EXISTS (
           SELECT 1 FROM day
            WHERE day.action_type = 'settled'
              AND day.occurred_at = al.occurred_at
              AND day.payload->>'ledger_id' IS NOT DISTINCT FROM al.payload->>'ledger_id'
              AND day.payload->>'counterparty_actor_id' IS NOT DISTINCT FROM al.actor_id::text
              AND (al.actor_id IS NOT NULL OR day.payload->>'counterparty' = al.speaker_name)))`

// loadPersonEventsSQL is the villager's day, whole and unchanged, and after it what he got.
//
// `day` is a WITH inside a WITH: loadDayEventsSQL is a complete query and goes in as it is.
// It does not return the id of a row, so row_number() keeps its order for rows of one
// moment.
//
// `received` has one branch for each way through idx_agent_action_log_npc (actor_id,
// occurred_at), because the log is never trimmed and has no index on occurred_at alone: the
// rows of each other villager, and the rows without an id, which are the travelers'. No row
// is in two branches, and none is in `day`, which has nothing of others but speech. So
// UNION ALL is enough.
//
// Of one moment, the villager's own rows come first: he paid, and then the other one handed
// over the goods.
//
// $1 the villager's id, $2/$3 the window (as in loadDayEventsSQL), $4 his name.
var loadPersonEventsSQL = `
WITH day AS (
    SELECT d.*, row_number() OVER () AS nr
      FROM (` + loadDayEventsSQL + `) d
),
received AS (
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id = ANY(ARRAY(SELECT id FROM actor WHERE id <> $1))
       AND al.occurred_at >= $2 AND al.occurred_at < $3 AND al.result = 'ok'
       AND ` + receivedWhereSQL + `
    UNION ALL
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id IS NULL
       AND al.occurred_at >= $2 AND al.occurred_at < $3 AND al.result = 'ok'
       AND ` + receivedWhereSQL + `
)
SELECT occurred_at, action_type, payload, speaker_name, source
  FROM (
    SELECT occurred_at, action_type, payload, speaker_name, source, 0 AS part, nr FROM day
    UNION ALL
    SELECT occurred_at, action_type, payload, speaker_name, source, 1 AS part, id FROM received
  ) record
 ORDER BY occurred_at ASC, part ASC, nr ASC`

// LoadPersonEvents returns the record of one villager in [start, end), oldest first: the
// rows of LoadDayEvents, and the rows of others that brought the villager goods or coins.
// See loadPersonEventsSQL.
func (r *ActionLogRepo) LoadPersonEvents(ctx context.Context, id sim.ActorID, name string, start, end time.Time) ([]sim.SimDayEvent, error) {
	return r.queryDealings(ctx, fmt.Sprintf("of %q", id), loadPersonEventsSQL, string(id), start, end, name)
}
