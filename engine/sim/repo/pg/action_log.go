package pg

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sync/atomic"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log.go — durable agent_action_log sink (ZBBS-WORK-376).
//
// Persists committed action rows (the structured sim.DurableActionLogRow the
// cascade action-log subscribers build) to the agent_action_log audit table.
// llm-memory-api's daily sim-conversation push reads that table to feed the
// four stateful NPCs' nightly dream memory. This is the engine half v1 had
// (engine/sim_conversation_push.go, package main) that the v2 rewrite never
// ported, so that durable memory has been frozen since cutover.
//
// Async by design. Append is called inline on the world goroutine (inside the
// action-log event subscribers); it only enqueues onto a buffered channel and
// returns immediately, so the hot action-emit path never blocks on PG. A single
// writer goroutine (Run) drains the channel and INSERTs off the world goroutine
// — the same "keep the slow Tx off the world goroutine" posture the checkpoint
// flow uses (engine/sim/checkpoint.go: clone on-goroutine, write off-goroutine).
//
// On a full buffer Append drops + counts rather than blocking: a backlog means
// the writer is stalled (PG slow/down), and stalling the single world goroutine
// is worse than losing audit rows the operator already has bigger alarms for
// (checkpoints fail against the same DB). A crash loses only the in-flight
// buffer — an accepted window for an audit trail.
//
// A row outlives a crash that its deed does not: purses and packs are saved at the
// checkpoint. The next start marks such rows result = 'undone' (undone_actions.go,
// LLM-1370). A read that takes a row as a fact must ask for result = 'ok'.

// actionLogBufferSize bounds the in-memory queue between the world goroutine
// and the writer. At Hannah scale (<10 NPCs, low TPS) the writer keeps it
// near-empty; the buffer only absorbs cascade fan-out bursts. Sized generously
// so a drop means a genuinely stalled writer, not a normal burst.
const actionLogBufferSize = 4096

// actionLogWriteTimeout bounds a single INSERT so a wedged DB can't hang the
// writer goroutine forever.
const actionLogWriteTimeout = 5 * time.Second

// insertActionLogSQL appends one audit row. id is BIGSERIAL (DB-assigned);
// result is 'ok' (v2 logs committed actions only; a start after a crash may turn it
// into 'undone'); error is left NULL; durable_seq is NULL for a row without a number;
// huddle_id is NULL for outdoor / pre-huddle actions; actor_id is NULL when the
// author is outside the actor aggregate (a transient visitor — LLM-573), in
// which case speaker_name is the only identity the row carries. payload is cast
// from a JSON text param to jsonb in SQL so the bind value is a plain string.
//
// ledger_id is the typed mirror of payload.ledger_id (LLM-494), computed in SQL
// from the very jsonb this row stores, using the SAME guard as the migration
// backfill — so the column equals the payload extraction with no Go-side type or
// range gap to drift through. agent_action_log is append-only (this sink only
// INSERTs; nothing updates payload), so a row's column stays correct for life —
// there is no payload-mutation path that could desync it. The guard is bounded:
// the anchored, length-limited regex admits only a canonical decimal of at most
// 19 digits, so the ::bigint cast is never reached for an out-of-range or
// arbitrarily long string (no unbounded numeric parse), and the 19-digit arm
// range-checks against bigint's max lexicographically before casting. Anything
// else — absent, non-numeric, or > bigint — lands NULL.
const insertActionLogSQL = `
INSERT INTO agent_action_log
    (actor_id, occurred_at, source, action_type, payload, result, speaker_name, huddle_id, durable_seq, ledger_id)
VALUES ($1, $2, $3, $4, $5::jsonb, 'ok', $6, $7, $8,
        CASE
            WHEN ($5::jsonb->>'ledger_id') ~ '^[0-9]{1,18}$'
                THEN ($5::jsonb->>'ledger_id')::bigint
            WHEN ($5::jsonb->>'ledger_id') ~ '^[0-9]{19}$'
             AND ($5::jsonb->>'ledger_id') <= '9223372036854775807'
                THEN ($5::jsonb->>'ledger_id')::bigint
        END)`

// actionLogItem is one place in the queue: a row, or the mark of somebody who waits in Written.
type actionLogItem struct {
	row     sim.DurableActionLogRow
	written chan struct{} // not nil for a mark: closed when all before it is written
}

// ActionLogRepo is the durable sim.ActionLogSink. Construct with
// NewActionLogRepo, install on the World via SetActionLogSink, and run its
// writer goroutine via Run for the life of the process.
type ActionLogRepo struct {
	pool    Pool
	ch      chan actionLogItem
	dropped atomic.Uint64
}

// NewActionLogRepo builds the sink. The caller installs it on the World
// (SetActionLogSink) and starts Run in a goroutine.
func NewActionLogRepo(pool Pool) *ActionLogRepo {
	return &ActionLogRepo{
		pool: pool,
		ch:   make(chan actionLogItem, actionLogBufferSize),
	}
}

// Append enqueues a row for the writer goroutine. Non-blocking: on a full
// buffer it drops + counts rather than stall the world goroutine. ctx is
// unused (the enqueue can't block long enough to need cancellation) — it exists
// to satisfy sim.ActionLogSink. Always returns nil; INSERT errors surface on
// the writer goroutine.
func (r *ActionLogRepo) Append(_ context.Context, row sim.DurableActionLogRow) error {
	select {
	case r.ch <- actionLogItem{row: row}:
	default:
		n := r.dropped.Add(1)
		// Loud on the first drop, then sparse, so a stalled writer is visible
		// without flooding the log on a sustained backlog.
		if n == 1 || n%256 == 0 {
			log.Printf("pg action_log: buffer full, dropped %d audit row(s) (writer stalled?)", n)
		}
	}
	return nil
}

// Written waits until the writer is done with every row that was appended before the call, so
// that a reader of the table does not come too early (LLM-1697). It does not say that they are
// all there: a row that the database refused, or that Append dropped, stays lost as always. It
// needs a running Run, and ends with ctx. Never call it on the world goroutine.
func (r *ActionLogRepo) Written(ctx context.Context) error {
	mark := actionLogItem{written: make(chan struct{})}
	select {
	case r.ch <- mark:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-mark.written:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run is the writer goroutine: drain the queue and INSERT each row until ctx is
// cancelled, then make a best-effort final drain of whatever is still buffered
// (so a graceful shutdown doesn't truncate the day) and return. Start it in a
// goroutine after construction; on shutdown cancel ctx AFTER the world goroutine
// has stopped (no more Appends incoming) and BEFORE closing the pool, then wait
// for Run to return.
func (r *ActionLogRepo) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			r.drainRemaining()
			return
		case item := <-r.ch:
			r.work(item)
		}
	}
}

// drainRemaining writes every row still buffered at shutdown, then returns. The
// non-blocking default case stops the loop once the buffer is empty. Each
// writeOne uses its own fresh context, so the cancelled Run ctx doesn't abort
// these final writes.
func (r *ActionLogRepo) drainRemaining() {
	for {
		select {
		case item := <-r.ch:
			r.work(item)
		default:
			return
		}
	}
}

func (r *ActionLogRepo) work(item actionLogItem) {
	if item.written != nil {
		close(item.written)
		return
	}
	r.writeOne(item.row)
}

// writeOne INSERTs a single row against the pool. Errors are logged, not
// returned — best-effort audit sink, and the recorded action has already
// committed in-memory. A per-write timeout (fresh, Background-derived) keeps a
// wedged DB from hanging the writer and survives Run-ctx cancellation during
// the shutdown drain.
func (r *ActionLogRepo) writeOne(row sim.DurableActionLogRow) {
	payload, err := json.Marshal(row.Payload)
	if err != nil {
		log.Printf("pg action_log: marshal payload for actor %q action %q: %v", row.ActorID, row.ActionType, err)
		return
	}
	if len(payload) == 0 {
		payload = []byte("{}")
	}

	// huddle_id is a nullable uuid: empty HuddleID → SQL NULL, not "".
	var huddle any
	if row.HuddleID != "" {
		huddle = string(row.HuddleID)
	}

	// actor_id is a nullable uuid with a FK to actor(id). An empty ActorID means
	// the beat's author is not in the actor aggregate — a transient visitor, whose
	// id World.AppendActionLogDurable blanks (LLM-573) — so it must go in as SQL
	// NULL: "" is not a uuid and would fail the type cast the way the raw "vstr-"
	// id did. speaker_name carries who it was.
	var actor any
	if row.ActorID != "" {
		actor = string(row.ActorID)
	}

	var seq any
	if row.Seq > 0 {
		seq = row.Seq
	}

	ctx, cancel := context.WithTimeout(context.Background(), actionLogWriteTimeout)
	defer cancel()
	// ledger_id is derived in SQL from $5 (the payload) — see insertActionLogSQL.
	if _, err := r.pool.Exec(ctx, insertActionLogSQL,
		actor,                  // $1 actor_id (uuid or NULL)
		row.OccurredAt,         // $2 occurred_at
		row.Source,             // $3 source
		string(row.ActionType), // $4 action_type
		string(payload),        // $5 payload (::jsonb in SQL; also the ledger_id source)
		row.SpeakerName,        // $6 speaker_name
		huddle,                 // $7 huddle_id (uuid or NULL)
		seq,                    // $8 durable_seq (NULL for a row that no world numbered)
	); err != nil {
		log.Printf("pg action_log: insert actor %q action %q: %v", row.ActorID, row.ActionType, err)
	}
}

// saysWhereSQL is true for a row that tells where its author stood: in the conversation of
// its huddle_id, or in none. The engine rows in the list have no huddle on purpose and tell
// nothing (LoadDayEvents, "NULL-huddle invariant").
const saysWhereSQL = `NOT (source = 'engine' AND huddle_id IS NULL
                AND action_type IN ('order_lapsed', 'booking_lapsed', 'farm_tools_worn', 'refunded', 'settled', 'labor_unpaid', 'labor_lapsed', 'produced'))`

// loadDayEventsSQL pulls one actor's day of agent_action_log rows for the daily
// sim-conversation push — the actor's own committed actions PLUS the speech it
// overheard from huddle-mates while co-present. See LoadDayEvents for the CTE
// walkthrough and the v2-vs-v1 differences.
//
// The table is never trimmed and has no index on occurred_at alone, so `rows` has one branch
// for each index, not one OR over the window (LLM-1506): the actor's own rows through
// idx_agent_action_log_npc (actor_id, occurred_at), and the speech through
// idx_agent_action_log_huddle (huddle_id, occurred_at), one range for each stay. UNION drops
// the second copy of a row that both branches find, which is the actor's own speech. It
// compares all the columns, and the id is one of them, so two rows that say the same both
// stay.
//
// LATERAL runs the inner SELECT once for each stay, and OFFSET 0 (which skips nothing) keeps
// Postgres from turning that into a plain join. With a plain join it expected so many rows
// from long conversations that it read all of the log and joined the stays to that.
const loadDayEventsSQL = `
WITH departures AS (
    SELECT NULL::text AS huddle_id, v.began_at AS occurred_at, 9223372036854775807::bigint AS id
      FROM actor_visit v JOIN actor me ON me.id = v.actor_id
     WHERE v.actor_id = $1 AND me.guest_village_id IS NULL
),
actor_seed AS (
    SELECT huddle_id
      FROM (
        (SELECT huddle_id, occurred_at, id
           FROM agent_action_log
          WHERE actor_id = $1
            AND occurred_at < $2
            AND result = 'ok'
            AND ` + saysWhereSQL + `
          ORDER BY occurred_at DESC, id DESC
          LIMIT 1)
        UNION ALL
        SELECT huddle_id, occurred_at, id FROM departures WHERE occurred_at < $2
      ) before
     ORDER BY occurred_at DESC, id DESC
     LIMIT 1
),
actor_raw AS (
    SELECT huddle_id, $2::timestamptz AS occurred_at, 0::bigint AS id
      FROM actor_seed
    UNION ALL
    SELECT huddle_id, occurred_at, id
      FROM agent_action_log
     WHERE actor_id = $1
       AND occurred_at >= $2
       AND occurred_at < $3
       AND result = 'ok'
       AND ` + saysWhereSQL + `
    UNION ALL
    SELECT huddle_id, occurred_at, id
      FROM departures
     WHERE occurred_at >= $2 AND occurred_at < $3
),
actor_rows AS (
    SELECT huddle_id,
           occurred_at,
           LEAD(occurred_at) OVER (ORDER BY occurred_at, id) AS next_at
      FROM actor_raw
),
my_intervals AS (
    SELECT huddle_id,
           occurred_at AS start_at,
           COALESCE(next_at, $3::timestamptz) AS end_at
      FROM actor_rows
     WHERE huddle_id IS NOT NULL
),
rows AS (
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id = $1
       AND al.occurred_at >= $2 AND al.occurred_at < $3 AND al.result = 'ok'
    UNION
    SELECT heard.id, heard.occurred_at, heard.action_type, heard.payload, heard.speaker_name, heard.source
      FROM my_intervals mi
     CROSS JOIN LATERAL (
        SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
          FROM agent_action_log al
         WHERE al.huddle_id = mi.huddle_id
           AND al.occurred_at >= mi.start_at AND al.occurred_at < mi.end_at
           AND al.action_type = 'spoke' AND al.result = 'ok'
        OFFSET 0
     ) heard
)
SELECT occurred_at, action_type, payload, speaker_name, source
  FROM rows
 ORDER BY occurred_at ASC, id ASC`

// LoadDayEvents returns one actor's agent_action_log rows for the [dayStart,
// dayEnd) window: the actor's own committed actions, PLUS speech it overheard
// from huddle-mates while it was co-present. The cross-actor speech is what
// makes the distilled note usable as dream input — a tavernkeeper's day
// reduces to a monologue without the customers' lines, and the model needs the
// full back-and-forth to reflect on the scene (ZBBS-WORK-376, ported from v1's
// engine/sim_conversation_push.go loadDayEvents).
//
// Cross-actor inclusion is bounded by per-huddle presence intervals, not "any
// huddle they touched today" — otherwise an actor who entered a tavern at 23:00
// would have their note flooded with that huddle's speech back to 00:00, from
// before they arrived. Three CTEs build the actor's presence intervals:
//
//   - actor_seed: the actor's most recent row from BEFORE the window (LIMIT 1,
//     DESC). Carries the huddle state at midnight when the actor sits silently
//     in a huddle that spans the day boundary — without it, a keeper who
//     entered at 22:00 yesterday and doesn't act until 09:00 today has no
//     in-window row to anchor an interval, and cross-actor speech from
//     00:00–09:00 is wrongly excluded.
//
//   - actor_raw / actor_rows: a virtual seed row stamped at $2 (day-start,
//     id 0 so it sorts first on a midnight tie — real ids are positive
//     BIGSERIAL) UNIONed with the in-window rows, with LEAD(occurred_at) over
//     the whole set. LEAD spans EVERY row, including NULL-huddle ones, so a
//     transition to elsewhere correctly bounds the preceding huddle's interval.
//
//   - my_intervals: the non-NULL-huddle rows, each [occurred_at, next_at)
//     (next_at falling back to dayEnd for the actor's last row of the day).
//
// The speech branch of `rows` then takes each `spoke` row whose occurred_at falls inside
// any such interval for the same huddle.
//
// A villager who is sent to another village from the middle of a talk has no row that ends his
// interval (LLM-1550). So `departures` has one for each visit in actor_visit, with no huddle, as
// when he walks away. For a guest actor_visit has the time in which he IS here.
//
// NULL-actor rows (LLM-573): a transient visitor's beats persist with actor_id
// NULL, since a "vstr-" id cannot satisfy the column's FK to actor(id). They
// never match the `al.actor_id = $1` branch — NULL equals nothing — so a visitor
// has no day of its own, which is right: it is gone by nightfall and no push
// ever asks for one. They DO reach a resident's day through the cross-actor leg,
// which keys on action_type + huddle_id, so the resident's transcript carries
// the visitor's half of the conversation rather than reading as a monologue.
// That leg is `spoke`-only, so a visitor's `paid` row is durable (and visible on
// /transcript and /settlements) without entering anyone's day note — the same
// treatment a resident buyer's `paid` row gets, and the seller's own `delivered`
// row already carries the amount.
//
// NULL-huddle invariant: the durable sink stamps huddle_id from the originating
// event's huddle (cascade/action_log.go) — spoke from spoke.HuddleID; paid /
// consumed / delivered / took_break from the actor's CurrentHuddleID; walked
// always "" (arrival precedes any huddle join). DurableActionLogRow.HuddleID ""
// becomes SQL NULL, and such a row acts as an interval boundary rather than
// presence. The exception is the engine-written types whose writers omit the
// huddle ON PURPOSE (LLM-1018): order_lapsed, booking_lapsed (LLM-1013),
// farm_tools_worn, refunded, settled, labor_unpaid (LLM-1014), labor_lapsed and
// produced (LLM-1538) record something that a sweep of the engine finished and say nothing about where the actor
// stood. actor_seed and actor_raw skip those, by explicit type, so they neither
// start nor end an interval; the final SELECT still returns
// them as the actor's own rows. Without the skip, a sweep row landing while a
// keeper sat in a busy huddle cut the speech she overheard until her next own
// row. The list is explicit because other engine rows (the estate rate, the
// court) stamp CurrentHuddleID, and a NULL there means the actor really was in
// no huddle — a boundary that must stay. A new engine type written without a
// huddle belongs in the list.
//
// v2 differences from v1:
//   - The cross-actor predicate keys on `spoke` only. v1 also matched `act`
//     (model-narrated physical actions); v2 dropped `act` entirely — the social
//     beat now rides on a real `spoke` row alongside the committed action — so
//     `spoke` is the sole overhearable cross-actor kind.
//   - huddle_id is TEXT here (`hud-<hex>` ids), not v1's uuid — ZBBS-WORK-239
//     dropped its scene_huddle FK and retyped it. The interval logic is
//     type-agnostic; the equality + IS NOT NULL checks port unchanged.
//
// Known limitation (carried from v1): a walk's prior huddle interval extends to
// the actor's arrival row rather than to the moment they actually left (no
// leave-huddle row is logged), so cross-actor speech at the FROM huddle during
// a walk can be attributed to the actor's day. Minor — the walk is short and
// the actor was adjacent to that scene moments earlier.
//
// Empty (non-nil) slice on no rows: a caller marshaling to JSON emits "[]" not
// "null", which the conversation-day endpoint requires.
func (r *ActionLogRepo) LoadDayEvents(ctx context.Context, actorID sim.ActorID, dayStart, dayEnd time.Time) ([]sim.SimDayEvent, error) {
	return queryDayEvents(ctx, r.pool, actorID, dayStart, dayEnd)
}

// queryDayEvents runs loadDayEventsSQL against pool and decodes the rows into
// sim.SimDayEvent values. Shared by ActionLogRepo.LoadDayEvents and the
// daily-push SimPushStore (sim_push.go) so the cross-actor "heard" pull lives in
// exactly one place.
func queryDayEvents(ctx context.Context, pool Pool, actorID sim.ActorID, dayStart, dayEnd time.Time) ([]sim.SimDayEvent, error) {
	rows, err := pool.Query(ctx, loadDayEventsSQL, string(actorID), dayStart, dayEnd)
	if err != nil {
		return nil, fmt.Errorf("query day events for actor %q: %w", actorID, err)
	}
	defer rows.Close()

	events := []sim.SimDayEvent{}
	for rows.Next() {
		var (
			occurredAt time.Time
			actionType string
			payloadRaw []byte
			speaker    string
			source     string
		)
		if err := rows.Scan(&occurredAt, &actionType, &payloadRaw, &speaker, &source); err != nil {
			return nil, fmt.Errorf("scan day event for actor %q: %w", actorID, err)
		}
		payload := map[string]any{}
		if len(payloadRaw) > 0 {
			if err := json.Unmarshal(payloadRaw, &payload); err != nil {
				// One malformed payload shouldn't sink the whole day — emit the
				// event with an empty payload so the kind + timestamp + speaker
				// still reach the distiller.
				log.Printf("pg action_log: malformed payload on action_type=%s actor=%q: %v", actionType, actorID, err)
				payload = map[string]any{}
			}
		}
		events = append(events, sim.SimDayEvent{
			At:      occurredAt,
			Kind:    sim.ActionType(actionType),
			Payload: payload,
			Speaker: speaker,
			Source:  source,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate day events for actor %q: %w", actorID, err)
	}
	return events, nil
}

// loadHuddleTranscriptSQL pulls every committed agent_action_log row for one
// huddle, oldest-first — the durable, COMPLETE transcript of a single conversation
// (LLM-35). The rows that a crash undid are in it too, flagged (LLM-1370): what was done
// since the last DB checkpoint is what an operator looks for after a crash. Keyed on huddle_id, TEXT since ZBBS-WORK-239 §4b dropped
// its scene_huddle FK + retyped it, and backed by idx_agent_action_log_huddle.
// Returns every participant's rows (agent + player + engine), unlike
// loadDayEventsSQL which scopes to one actor's day via presence intervals.
const loadHuddleTranscriptSQL = `
SELECT occurred_at, source, action_type, payload, speaker_name, result = 'undone'
  FROM agent_action_log
 WHERE huddle_id = $1
   AND result IN ('ok', 'undone')
 ORDER BY occurred_at ASC, id ASC
 LIMIT $2`

// LoadHuddleTranscript returns up to `limit` committed action rows for huddleID,
// oldest-first across all participants — the durable companion to the live
// /huddle ring (LLM-35). The caller over-fetches by one row to turn a full LIMIT
// into a has_more truncation signal. payload.text is extracted into Text here so
// the read model stays lean; a malformed payload degrades to empty Text rather
// than failing the whole read, matching queryDayEvents.
func (r *ActionLogRepo) LoadHuddleTranscript(ctx context.Context, huddleID string, limit int) ([]sim.HuddleTranscriptRow, error) {
	rows, err := r.pool.Query(ctx, loadHuddleTranscriptSQL, huddleID, limit)
	if err != nil {
		return nil, fmt.Errorf("query huddle transcript for %q: %w", huddleID, err)
	}
	defer rows.Close()

	out := []sim.HuddleTranscriptRow{}
	for rows.Next() {
		var (
			occurredAt time.Time
			source     string
			actionType string
			payloadRaw []byte
			speaker    string
			undone     bool
		)
		if err := rows.Scan(&occurredAt, &source, &actionType, &payloadRaw, &speaker, &undone); err != nil {
			return nil, fmt.Errorf("scan huddle transcript row for %q: %w", huddleID, err)
		}
		out = append(out, sim.HuddleTranscriptRow{
			OccurredAt:  occurredAt,
			Source:      source,
			SpeakerName: speaker,
			ActionType:  sim.ActionType(actionType),
			Text:        huddleTranscriptText(payloadRaw, actionType, huddleID),
			Undone:      undone,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate huddle transcript for %q: %w", huddleID, err)
	}
	return out, nil
}

// huddleTranscriptText extracts the "text" field from a raw jsonb payload,
// returning "" for an absent/non-string text or a malformed payload. A bad
// payload logs and degrades rather than sinking the whole transcript — the same
// posture queryDayEvents takes on a malformed day-event row.
func huddleTranscriptText(raw []byte, actionType, huddleID string) string {
	if len(raw) == 0 {
		return ""
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		log.Printf("pg action_log: malformed payload on action_type=%s huddle=%q: %v", actionType, huddleID, err)
		return ""
	}
	text, _ := payload["text"].(string)
	return text
}

// loadSettlementsBaseSQL is the durable settlements read (LLM-105): every accepted
// pay-with-item settlement off the `paid` audit beat, most-recent first. The WHERE
// is extended with optional bound filters in LoadSettlements. result='ok' leaves out
// a payment that a crash undid (LLM-1370).
const loadSettlementsBaseSQL = `
SELECT occurred_at, actor_id, speaker_name, payload, huddle_id
  FROM agent_action_log
 WHERE action_type = 'paid'
   AND result = 'ok'`

// LoadSettlements returns up to `limit` accepted settlements, most-recent first,
// narrowed by filter (all fields optional). It reuses the bound-param incremental-
// WHERE shape of the raw-turns route so a value is never interpolated into SQL. A
// malformed payload on a row degrades that row to its bare columns rather than
// failing the whole read, matching queryDayEvents.
func (r *ActionLogRepo) LoadSettlements(ctx context.Context, filter sim.SettlementFilter, limit int) ([]sim.SettlementRow, error) {
	if limit <= 0 {
		// A non-positive limit asks for nothing — return empty rather than emit a
		// LIMIT 0 (or a query-time error on a negative LIMIT). The HTTP path always
		// passes >= 1 via parseActionsLimit, but this method is callable directly.
		return []sim.SettlementRow{}, nil
	}
	q := loadSettlementsBaseSQL
	args := []any{}
	add := func(clause string, val any) {
		args = append(args, val)
		q += fmt.Sprintf(clause, len(args))
	}
	if filter.ActorID != "" {
		// actor_id is a uuid column. Binding a non-uuid string against it is not
		// an empty match but a query ERROR ("invalid input syntax for type uuid"),
		// so an id that cannot appear there — a transient visitor's "vstr-" id,
		// whose rows carry actor_id NULL (LLM-573) — returns empty rather than
		// failing the read. Same posture as the out-of-range LedgerID below: a
		// value the column cannot hold matches nothing, so say so.
		if !sim.IsPersistedActorID(filter.ActorID) {
			return []sim.SettlementRow{}, nil
		}
		add(" AND actor_id = $%d", string(filter.ActorID))
	}
	if !filter.Since.IsZero() {
		add(" AND occurred_at >= $%d", filter.Since)
	}
	if !filter.Until.IsZero() {
		add(" AND occurred_at < $%d", filter.Until)
	}
	if filter.LedgerID != 0 {
		// ledger_id is a typed bigint column (LLM-494): a genuine numeric compare,
		// not the former text match on payload->>'ledger_id'. LedgerID is a uint64;
		// a value above bigint's range cannot exist in the column, so no settlement
		// can match — return empty rather than bind a wrapped negative value. Real
		// ids come from a sequence and are nowhere near that bound.
		if filter.LedgerID > math.MaxInt64 {
			return []sim.SettlementRow{}, nil
		}
		add(" AND ledger_id = $%d", int64(filter.LedgerID))
	}
	args = append(args, limit)
	q += fmt.Sprintf(" ORDER BY occurred_at DESC, id DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("query settlements: %w", err)
	}
	defer rows.Close()

	out := []sim.SettlementRow{}
	for rows.Next() {
		var (
			occurredAt time.Time
			actorID    sql.NullString // NULL when the buyer is a transient visitor (LLM-573)
			speaker    string
			payloadRaw []byte
			huddle     sql.NullString // huddle_id is nullable (outdoor / pre-huddle)
		)
		if err := rows.Scan(&occurredAt, &actorID, &speaker, &payloadRaw, &huddle); err != nil {
			return nil, fmt.Errorf("scan settlement row: %w", err)
		}
		row := sim.SettlementRow{
			OccurredAt: occurredAt,
			// "" when NULL. A visitor buyer has no actor row to point at, so the
			// settlement is identified by BuyerName — which is why speaker_name is
			// NOT NULL and denormalized onto every row.
			BuyerID:   sim.ActorID(actorID.String),
			BuyerName: speaker,
			HuddleID:  huddle.String, // "" when NULL (Valid == false)
		}
		fillSettlementPayload(payloadRaw, &row, actorID.String)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate settlements: %w", err)
	}
	return out, nil
}

// fillSettlementPayload decodes the `paid` row's jsonb payload onto row. Tolerant of
// pre-LLM-105 rows that lack pay_items/ledger_id/consume_now (those stay zero) and
// degrades a malformed payload to the bare row, matching huddleTranscriptText.
func fillSettlementPayload(raw []byte, row *sim.SettlementRow, actorID string) {
	if len(raw) == 0 {
		return
	}
	var p struct {
		Recipient  string `json:"recipient"`
		Amount     int    `json:"amount"`
		For        string `json:"for"`
		ConsumeNow bool   `json:"consume_now"`
		LedgerID   uint64 `json:"ledger_id"`
		Price      int    `json:"price"`
		Balance    uint64 `json:"order_balance"`
		PayItems   []struct {
			Item string `json:"item"`
			Qty  int    `json:"qty"`
		} `json:"pay_items"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		log.Printf("pg action_log: malformed paid payload for actor %q: %v", actorID, err)
		return
	}
	row.SellerName = p.Recipient
	row.Amount = p.Amount
	row.Item = p.For
	row.ConsumeNow = p.ConsumeNow
	row.LedgerID = sim.LedgerID(p.LedgerID)
	row.Price = p.Price
	row.BalanceOfOrder = p.Balance
	for _, pi := range p.PayItems {
		row.PayItems = append(row.PayItems, sim.ItemKindQty{Kind: sim.ItemKind(pi.Item), Qty: pi.Qty})
	}
}

// loadDealingsBetweenSQL pulls what passed between two villagers in a window,
// for the magistrates' read tools (LLM-695): every row of every conversation
// both were part of (the whole exchange, third parties included), plus each
// one's own rows that name the other — a payment, a delivery, a hire — wherever
// they stood. A row names the other by id where the writer stamped one, else by
// display name (older rows carry the name only — and the name as it is NOW, so
// a name-only row written before a rename is missed; rows since LLM-572 carry
// the id).
//
// Each id key decides over its paired name key (LLM-1102): recipient_actor_id
// over recipient, employer_actor_id over employer, payer_actor_id over payer.
// COALESCE does it: when the id key is present, `id = other` is true or false
// and that is the answer; only when the key is absent (->> gives NULL, so the
// comparison is NULL) does COALESCE fall through to the name test. So a row
// whose id names a traveler or another villager who shares the other party's
// name stays out, and a row whose id matches under a stale name comes in.
// worker / buyer / seller have no id key and match by name alone.
//
// A lapsed order or booking (order_lapsed, booking_lapsed) names the other
// party in `counterparty` / `counterparty_actor_id` (LLM-1097). For these the id
// decides when the row has one; the name is the fallback for a row written
// before the id was stamped. A row whose other party was a visitor carries
// `counterparty_visitor` and no id, and takes no name fallback: a visitor of the
// same name as a resident must not count as that resident.
//
// A finished job that went unpaid (labor_unpaid, LLM-1100), and a promised one that never
// began (labor_lapsed, LLM-1352, written the same way), use the same keys
// but matches by id only. Its writer (sim.RecordLaborUnpaid) has stamped the id
// for every resident counterparty since the row type was added, so a row
// without the id is one whose other party was a traveler or had left, and a
// name fallback would admit only those, under a resident's name.
//
// `settled` carries the same keys and stays out on purpose: a seller's
// `settled` row repeats a sale the buyer's `paid` row already shows (LLM-1019), and
// a gift's repeats the giver's `paid` row (LLM-1419).
//
// The table is never trimmed, so every branch is shaped to an index rather than
// one OR over a time range (there is no index on occurred_at alone): the shared
// conversations through idx_agent_action_log_huddle (huddle_id, occurred_at),
// each party's own rows through idx_agent_action_log_npc (actor_id,
// occurred_at). UNION drops a row two branches both return.
//
// $1/$2 actor ids, $3/$4 their display names, $5/$6 the window, $7 the row cap.
var loadDealingsBetweenSQL = `
WITH shared AS (
    SELECT huddle_id FROM agent_action_log
     WHERE actor_id = $1::uuid AND huddle_id IS NOT NULL
       AND occurred_at >= $5 AND occurred_at < $6
    INTERSECT
    SELECT huddle_id FROM agent_action_log
     WHERE actor_id = $2::uuid AND huddle_id IS NOT NULL
       AND occurred_at >= $5 AND occurred_at < $6
),
rows AS (
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
      JOIN shared s ON s.huddle_id = al.huddle_id
     WHERE al.occurred_at >= $5 AND al.occurred_at < $6 AND al.result = 'ok'
    UNION
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id = $1::uuid
       AND al.occurred_at >= $5 AND al.occurred_at < $6 AND al.result = 'ok'
       AND ` + rowNamesVillagerSQL("$2", "$4") + `
    UNION
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id = $2::uuid
       AND al.occurred_at >= $5 AND al.occurred_at < $6 AND al.result = 'ok'
       AND ` + rowNamesVillagerSQL("$1", "$3") + `
)
SELECT occurred_at, action_type, payload, speaker_name, source
  FROM rows
 ORDER BY occurred_at ASC, id ASC
 LIMIT $7`

// rowNamesVillagerSQL is the test of loadDealingsBetweenSQL that a row (al) names a villager
// as its other party. id and name are the query's parameters for the villager ("$2").
func rowNamesVillagerSQL(id, name string) string {
	return `(COALESCE(al.payload->>'recipient_actor_id' = ` + id + `::text, al.payload->>'recipient' = ` + name + `)
            OR COALESCE(al.payload->>'employer_actor_id' = ` + id + `::text, al.payload->>'employer' = ` + name + `)
            OR COALESCE(al.payload->>'payer_actor_id' = ` + id + `::text, al.payload->>'payer' = ` + name + `)
            OR ` + name + ` IN (al.payload->>'worker', al.payload->>'buyer', al.payload->>'seller')
            OR (al.action_type IN ('order_lapsed', 'booking_lapsed')
                AND COALESCE(al.payload->>'counterparty_actor_id' = ` + id + `::text,
                             al.payload->>'counterparty_visitor' IS NULL AND al.payload->>'counterparty' = ` + name + `))
            OR (al.action_type IN ('labor_unpaid', 'labor_lapsed') AND al.payload->>'counterparty_actor_id' = ` + id + `::text))`
}

// LoadDealingsBetween returns what passed between two villagers in [start, end),
// oldest first, at most limit rows. See loadDealingsBetweenSQL.
func (r *ActionLogRepo) LoadDealingsBetween(ctx context.Context, a, b sim.ActorID, aName, bName string, start, end time.Time, limit int) ([]sim.SimDayEvent, error) {
	return r.queryDealings(ctx, fmt.Sprintf("between %q and %q", a, b), loadDealingsBetweenSQL, string(a), string(b), aName, bName, start, end, limit)
}

// queryDealings runs a query that returns the five columns of a record row. what names the
// read in an error.
func (r *ActionLogRepo) queryDealings(ctx context.Context, what, query string, args ...any) ([]sim.SimDayEvent, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query dealings %s: %w", what, err)
	}
	defer rows.Close()
	events := []sim.SimDayEvent{}
	for rows.Next() {
		var (
			occurredAt time.Time
			actionType string
			payloadRaw []byte
			speaker    string
			source     string
		)
		if err := rows.Scan(&occurredAt, &actionType, &payloadRaw, &speaker, &source); err != nil {
			return nil, fmt.Errorf("scan dealings row: %w", err)
		}
		payload := map[string]any{}
		if len(payloadRaw) > 0 {
			if err := json.Unmarshal(payloadRaw, &payload); err != nil {
				payload = map[string]any{}
			}
		}
		events = append(events, sim.SimDayEvent{At: occurredAt, Kind: sim.ActionType(actionType), Payload: payload, Speaker: speaker, Source: source})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dealings rows: %w", err)
	}
	return events, nil
}

// A traveler in the record (LLM-1505). His rows have actor_id NULL and his name in
// speaker_name (LLM-573, World.AppendActionLogDurable). The Magistrate's rows are without
// an id too, so a NULL alone does not make a row a traveler's: the name must have the form
// "<name> the <trade>", which every traveler's has and "Magistrate" has not.
//
// The table is never trimmed, and has no index on speaker_name. A btree index holds NULLs,
// so "actor_id IS NULL" with a range of occurred_at goes through idx_agent_action_log_npc
// (actor_id, occurred_at) as an id does, and few rows are without an id. The speech goes
// through idx_agent_action_log_huddle. The rows of the others go through the first index
// again, once for each id in actor; the foreign key makes sure that no id is missing there.

// loadTravelerNamesSQL lists the travelers of the window: those with rows of their own, and
// those that a row of somebody else names. For the first the day before it is in too: a
// traveler can sit through midnight in a conversation, and then he is there on a day on
// which he does nothing.
//
// LATERAL unnest makes one row of each name in a log row, so that each can be tested.
//
// $1/$2 the window.
const loadTravelerNamesSQL = `
SELECT speaker_name AS name
  FROM agent_action_log
 WHERE actor_id IS NULL AND speaker_name LIKE '% the %'
   AND occurred_at >= $1::timestamptz - interval '1 day' AND occurred_at < $2 AND result = 'ok'
UNION
SELECT named.name
  FROM agent_action_log al
 CROSS JOIN LATERAL unnest(` + otherPartyNamesSQL + `) AS named(name)
 WHERE al.actor_id = ANY(ARRAY(SELECT id FROM actor))
   AND al.occurred_at >= $1 AND al.occurred_at < $2 AND al.result = 'ok'
   AND named.name LIKE '% the %'
UNION
SELECT named.name
  FROM agent_action_log al
 CROSS JOIN LATERAL unnest(` + otherPartyNamesSQL + `) AS named(name)
 WHERE al.actor_id IS NULL
   AND al.occurred_at >= $1 AND al.occurred_at < $2 AND al.result = 'ok'
   AND named.name LIKE '% the %'
 ORDER BY name`

// LoadTravelerNames returns those names, as the record has them.
func (r *ActionLogRepo) LoadTravelerNames(ctx context.Context, start, end time.Time) ([]string, error) {
	rows, err := r.pool.Query(ctx, loadTravelerNamesSQL, start, end)
	if err != nil {
		return nil, fmt.Errorf("query traveler names: %w", err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan traveler name: %w", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate traveler names: %w", err)
	}
	return names, nil
}

// otherPartyNamesSQL is the names of the other party in a row (al). A key that the row does
// not have is a NULL in the array.
const otherPartyNamesSQL = `ARRAY[al.payload->>'recipient', al.payload->>'employer', al.payload->>'payer',
                 al.payload->>'worker', al.payload->>'buyer', al.payload->>'seller',
                 CASE WHEN al.action_type IN ('order_lapsed', 'booking_lapsed', 'labor_unpaid', 'labor_lapsed')
                      THEN al.payload->>'counterparty' END]`

// rowNamesTravelerSQL is the test that a row (al) names the traveler as its other party. $1
// is his names. A name is enough: no villager is named that way, and a player cannot take a
// traveler's name (playerNameTaken). `settled` stays out too, as in loadDealingsBetweenSQL.
//
// && is true when the two arrays have a value in common; a NULL is like nothing.
const rowNamesTravelerSQL = `$1::text[] && ` + otherPartyNamesSQL

// loadTravelerEventsSQL is a traveler's record: his own rows, the speech of the
// conversations he was in, and the rows of the others that name him. The others' rows are
// here and not in a villager's day, because half of a sale to a traveler is only there: he
// is gone, and nobody can ask for the record of each one he may have met.
//
// presence is the intervals of LoadDayEvents: a row of his puts him in its conversation
// until his next row. The last one goes on to the end of the window, because the record has
// no row for his leaving.
//
// $1 his names, $2/$3 the window.
const loadTravelerEventsSQL = `
WITH own AS (
    SELECT id, occurred_at, action_type, payload, speaker_name, source, huddle_id
      FROM agent_action_log
     WHERE actor_id IS NULL AND speaker_name = ANY($1::text[])
       AND occurred_at >= $2::timestamptz - interval '1 day' AND occurred_at < $3 AND result = 'ok'
),
presence AS (
    SELECT huddle_id, GREATEST(occurred_at, $2::timestamptz) AS start_at,
           COALESCE(LEAD(occurred_at) OVER (ORDER BY occurred_at, id), $3::timestamptz) AS end_at
      FROM own
     WHERE ` + saysWhereSQL + `
),
rows AS (
    SELECT id, occurred_at, action_type, payload, speaker_name, COALESCE(source, '') AS source
      FROM own
     WHERE occurred_at >= $2
    UNION
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM presence p
      JOIN agent_action_log al ON al.huddle_id = p.huddle_id
       AND al.occurred_at >= p.start_at AND al.occurred_at < p.end_at
     WHERE al.action_type = 'spoke' AND al.result = 'ok'
    UNION
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id = ANY(ARRAY(SELECT id FROM actor))
       AND al.occurred_at >= $2 AND al.occurred_at < $3 AND al.result = 'ok'
       AND ` + rowNamesTravelerSQL + `
    UNION
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id IS NULL
       AND al.occurred_at >= $2 AND al.occurred_at < $3 AND al.result = 'ok'
       AND ` + rowNamesTravelerSQL + `
)
SELECT occurred_at, action_type, payload, speaker_name, source
  FROM rows
 ORDER BY occurred_at ASC, id ASC`

// LoadTravelerEvents returns the record of the traveler with these names in [start, end),
// oldest first. See loadTravelerEventsSQL.
func (r *ActionLogRepo) LoadTravelerEvents(ctx context.Context, names []string, start, end time.Time) ([]sim.SimDayEvent, error) {
	return r.queryDealings(ctx, fmt.Sprintf("of traveler %q", names), loadTravelerEventsSQL, names, start, end)
}

// loadTravelerDealingsSQL is loadDealingsBetweenSQL for a traveler and a villager. Whether
// both were in a conversation is asked from the day before the window on, because one that
// goes on past midnight can have the word of one of them only from before it.
//
// $1 the traveler's names, $2 the villager's id, $3 the villager's name, $4/$5 the window,
// $6 the row cap.
var loadTravelerDealingsSQL = `
WITH shared AS (
    SELECT huddle_id FROM agent_action_log
     WHERE actor_id IS NULL AND speaker_name = ANY($1::text[]) AND huddle_id IS NOT NULL
       AND occurred_at >= $4::timestamptz - interval '1 day' AND occurred_at < $5 AND result = 'ok'
    INTERSECT
    SELECT huddle_id FROM agent_action_log
     WHERE actor_id = $2::uuid AND huddle_id IS NOT NULL
       AND occurred_at >= $4::timestamptz - interval '1 day' AND occurred_at < $5 AND result = 'ok'
),
rows AS (
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
      JOIN shared s ON s.huddle_id = al.huddle_id
     WHERE al.occurred_at >= $4 AND al.occurred_at < $5 AND al.result = 'ok'
    UNION
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id IS NULL AND al.speaker_name = ANY($1::text[])
       AND al.occurred_at >= $4 AND al.occurred_at < $5 AND al.result = 'ok'
       AND ` + rowNamesVillagerSQL("$2", "$3") + `
    UNION
    SELECT al.id, al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '') AS source
      FROM agent_action_log al
     WHERE al.actor_id = $2::uuid
       AND al.occurred_at >= $4 AND al.occurred_at < $5 AND al.result = 'ok'
       AND ` + rowNamesTravelerSQL + `
)
SELECT occurred_at, action_type, payload, speaker_name, source
  FROM rows
 ORDER BY occurred_at ASC, id ASC
 LIMIT $6`

// LoadTravelerDealings returns what passed between a traveler and a villager in [start,
// end), oldest first, at most limit rows. See loadTravelerDealingsSQL.
func (r *ActionLogRepo) LoadTravelerDealings(ctx context.Context, names []string, villager sim.ActorID, villagerName string, start, end time.Time, limit int) ([]sim.SimDayEvent, error) {
	return r.queryDealings(ctx, fmt.Sprintf("between traveler %q and %q", names, villager), loadTravelerDealingsSQL, names, string(villager), villagerName, start, end, limit)
}

// loadDealingsSQL pulls the rows of some villagers that can be a dealing between two people
// (sim.CourtDealingKinds), for what each of them reads of their own trades when the court
// asks them (LLM-1331). Who the other person is stands in the payload under several keys,
// so sim.CourtDealingsFrom sorts them out. A trade between two of these villagers is found
// whoever wrote the row. Served by idx_agent_action_log_npc (actor_id, occurred_at).
//
// $1 actor ids, $2 the action types, $3/$4 the window.
const loadDealingsSQL = `
SELECT occurred_at, actor_id::text, action_type, payload
  FROM agent_action_log
 WHERE actor_id = ANY($1::uuid[]) AND action_type = ANY($2::text[])
   AND occurred_at >= $3 AND occurred_at < $4 AND result = 'ok'
 ORDER BY occurred_at ASC, id ASC`

// LoadDealings returns those rows, oldest first. An id that the table cannot hold (a
// traveler's) is left out: the log keeps such rows without an id.
func (r *ActionLogRepo) LoadDealings(ctx context.Context, ids []sim.ActorID, start, end time.Time) ([]sim.CourtRecordRow, error) {
	return r.loadDealingRows(ctx, ids, sim.CourtDealingKinds, start, end)
}

// LoadOwnTrades returns the villager's own rows that can be a trade (sim.OwnTradeKinds),
// oldest first, for sim.OwnTradesFrom (LLM-1601). None for a traveler, as in LoadDealings.
func (r *ActionLogRepo) LoadOwnTrades(ctx context.Context, villager sim.ActorID, start, end time.Time) ([]sim.CourtRecordRow, error) {
	return r.loadDealingRows(ctx, []sim.ActorID{villager}, sim.OwnTradeKinds, start, end)
}

func (r *ActionLogRepo) loadDealingRows(ctx context.Context, ids []sim.ActorID, types []sim.ActionType, start, end time.Time) ([]sim.CourtRecordRow, error) {
	var actors, kinds []string
	for _, id := range ids {
		if sim.IsPersistedActorID(id) {
			actors = append(actors, string(id))
		}
	}
	for _, k := range types {
		kinds = append(kinds, string(k))
	}
	if len(actors) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, loadDealingsSQL, actors, kinds, start, end)
	if err != nil {
		return nil, fmt.Errorf("query dealings: %w", err)
	}
	defer rows.Close()
	var out []sim.CourtRecordRow
	for rows.Next() {
		var (
			row           sim.CourtRecordRow
			actorID, kind string
			raw           []byte
		)
		if err := rows.Scan(&row.At, &actorID, &kind, &raw); err != nil {
			return nil, fmt.Errorf("scan dealings row: %w", err)
		}
		if err := json.Unmarshal(raw, &row.Payload); err != nil {
			continue // nothing can be said of it
		}
		row.ActorID, row.Kind = sim.ActorID(actorID), sim.ActionType(kind)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dealings rows: %w", err)
	}
	return out, nil
}

// loadCourtRecordSQL reads what the durable record holds for one court case —
// the crash-recovery lookup (LLM-695): every `ruled` row and the court's `paid`
// row, oldest first. Two branches, each served by its partial expression index
// (ix_agent_action_log_ruled_case_id, ix_agent_action_log_paid_court_case_id),
// so the lookup never scans the never-trimmed log. The start after a crash leaves the
// rows of a saved case good (undone_actions.go), so result = 'ok' holds back only those
// of a case that the crash took with it.
const loadCourtRecordSQL = `
SELECT id, occurred_at, action_type, payload, actor_id::text
  FROM agent_action_log
 WHERE action_type = 'ruled' AND payload->>'case_id' = $1 AND result = 'ok'
UNION ALL
SELECT id, occurred_at, action_type, payload, actor_id::text
  FROM agent_action_log
 WHERE action_type = 'paid' AND payload->>'court_case_id' = $1 AND result = 'ok'
 ORDER BY id ASC`

// LoadCourtRecord returns what the record holds for the case. found is true
// when any row exists — a ruling or a payment.
func (r *ActionLogRepo) LoadCourtRecord(ctx context.Context, caseID sim.CourtCaseID) (sim.CourtRecord, bool, error) {
	rec := sim.CourtRecord{RuledFor: map[sim.ActorID]bool{}}
	rows, err := r.pool.Query(ctx, loadCourtRecordSQL, string(caseID))
	if err != nil {
		return rec, false, fmt.Errorf("load court record %s: %w", caseID, err)
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var (
			id         int64
			at         time.Time
			actionType string
			raw        []byte
			actorID    *string
		)
		if err := rows.Scan(&id, &at, &actionType, &raw, &actorID); err != nil {
			return rec, false, fmt.Errorf("scan court record %s: %w", caseID, err)
		}
		found = true
		payload := map[string]any{}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return rec, false, fmt.Errorf("decode court record %s row %d: %w", caseID, id, err)
		}
		switch sim.ActionType(actionType) {
		case sim.ActionTypePaid:
			// A court payment row that cannot be read exactly is an error, never
			// a zero value: recovery then leaves the case for the operator.
			payee, _ := payload["recipient_actor_id"].(string)
			if actorID == nil || *actorID == "" || payee == "" {
				return rec, false, fmt.Errorf("court record %s row %d: payment lacks a payer or payee id", caseID, id)
			}
			amount, err := sim.CourtRecordedAmount(payload["amount"])
			if err != nil {
				return rec, false, fmt.Errorf("court record %s row %d: payment amount: %w", caseID, id, err)
			}
			rec.Payments = append(rec.Payments, sim.CourtPaymentRow{
				PayerID: sim.ActorID(*actorID),
				PayeeID: sim.ActorID(payee),
				Amount:  amount,
			})
		case sim.ActionTypeRuled:
			if actorID != nil {
				rec.RuledFor[sim.ActorID(*actorID)] = true
			}
			if rec.Ruling == nil {
				rec.Ruling, rec.RuledAt = payload, at
			}
			rec.Rulings = append(rec.Rulings, payload)
		}
	}
	if err := rows.Err(); err != nil {
		return rec, false, fmt.Errorf("iterate court record %s: %w", caseID, err)
	}
	return rec, found, nil
}
