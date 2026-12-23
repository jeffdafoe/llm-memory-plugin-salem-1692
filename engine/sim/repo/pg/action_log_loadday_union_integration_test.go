package pg

import (
	"context"
	"fmt"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log_loadday_union_integration_test.go — a villager's day is read through the indexes
// (LLM-1506), and the rows are the ones that the query before that change returned.

// dayEventsOneScanSQL is loadDayEventsSQL as it was before LLM-1506: one scan with an OR in
// place of the UNION. It says plainly which rows belong to a day, so the test compares the
// query in use with it.
const dayEventsOneScanSQL = `
WITH actor_seed AS (
    SELECT huddle_id
      FROM agent_action_log
     WHERE actor_id = $1
       AND occurred_at < $2
       AND result = 'ok'
       AND ` + saysWhereSQL + `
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
)
SELECT al.occurred_at, al.action_type, al.payload, al.speaker_name, COALESCE(al.source, '')
  FROM agent_action_log al
 WHERE al.occurred_at >= $2
   AND al.occurred_at < $3
   AND al.result = 'ok'
   AND (
       al.actor_id = $1
       OR (
           al.action_type = 'spoke'
           AND al.huddle_id IS NOT NULL
           AND EXISTS (
               SELECT 1 FROM my_intervals mi
                WHERE mi.huddle_id = al.huddle_id
                  AND al.occurred_at >= mi.start_at
                  AND al.occurred_at <  mi.end_at
           )
       )
   )
 ORDER BY al.occurred_at ASC, al.id ASC`

// logScanRE finds the scans of the log in a plan, by table or by index.
var logScanRE = regexp.MustCompile(`Scan.* on agent_action_log`)

// boundedCondRE finds an index condition on both columns of an index of the log. occurred_at
// alone is not enough: it is the second column of both indexes, so Postgres then reads the
// index from end to end. The first column alone is all that the villager ever did.
var boundedCondRE = regexp.MustCompile(`Cond: .*\b(actor_id|huddle_id)\b.*\boccurred_at\b`)

// requireLogReadThroughIndex fails when the plan of a query has a scan of agent_action_log
// that grows with the age of the village.
func requireLogReadThroughIndex(t *testing.T, ctx context.Context, conn *pgxpool.Conn, name, sql string, args ...any) {
	t.Helper()
	rows, err := conn.Query(ctx, "EXPLAIN "+sql, args...)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	requireBoundedScans(t, name, plan)
}

// requireBoundedScans is the test of requireLogReadThroughIndex on the lines of a plan.
func requireBoundedScans(t *testing.T, name string, plan []string) {
	t.Helper()
	scans := 0
	for i, line := range plan {
		if !logScanRE.MatchString(line) {
			continue
		}
		scans++
		// The plan has the condition of an index scan on the next line.
		if i+1 == len(plan) || !boundedCondRE.MatchString(plan[i+1]) {
			t.Errorf("%s: this scan goes through the whole log: %s\n%s", name, strings.TrimSpace(line), strings.Join(plan, "\n"))
		}
	}
	if scans == 0 {
		t.Errorf("%s: no scan of agent_action_log in the plan:\n%s", name, strings.Join(plan, "\n"))
	}
}

// The log is never trimmed, so the read of one villager's day may not walk through all of it.
//
// The one conversation of seedLongLog that goes on all day is the worst case for the speech:
// a plain join of the stays with the log makes Postgres read all of the log.
func TestLoadDayEvents_GoesThroughAnIndex(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	seedLongLog(t, ctx, f.Pool)
	conn, err := f.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	requireLogReadThroughIndex(t, ctx, conn, "one day", loadDayEventsSQL, longLogVillager, loadDayStart, loadDayEnd)
	requireLogReadThroughIndex(t, ctx, conn, "seven days", loadDayEventsSQL, longLogVillager, loadDayEnd.AddDate(0, 0, -7), loadDayEnd)
	requireGenericPlanThroughIndex(t, ctx, conn, loadDayEventsSQL)
}

// longLogVillager is one of the 30 villagers of seedLongLog.
const longLogVillager = "00000000-0000-0000-0000-000000000007"

// seedLongLog writes a log that is big enough for Postgres to plan as it does on the live one:
// four weeks, a line each minute, and one conversation goes on all day.
func seedLongLog(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	for _, sql := range []string{
		`INSERT INTO actor (id, display_name, current_x, current_y)
		 SELECT ('00000000-0000-0000-0000-' || lpad(n::text, 12, '0'))::uuid, 'Villager ' || n, 0, 0
		   FROM generate_series(0, 29) n`,
		`INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name, huddle_id)
		 SELECT ('00000000-0000-0000-0000-' || lpad((n % 30)::text, 12, '0'))::uuid,
		        timestamptz '2026-06-03 00:00:00Z' - n * interval '1 minute',
		        'agent', 'spoke', '{"text":"a line"}', 'ok', 'Villager ' || n % 30, 'hud-' || n / 1440
		   FROM generate_series(1, 40000) n`,
		// The planner decides by what ANALYZE counts.
		`ANALYZE agent_action_log`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
}

// requireGenericPlanThroughIndex is requireLogReadThroughIndex for the plan that Postgres may
// keep for all values. pgx prepares each query, and after five runs Postgres can choose the
// generic plan, made without a look at the villager or the days. GENERIC_PLAN shows it, with
// $1 and the others still open, so this goes past pgx, which wants a value for each.
func requireGenericPlanThroughIndex(t *testing.T, ctx context.Context, conn *pgxpool.Conn, query string) {
	t.Helper()
	results, err := conn.Conn().PgConn().Exec(ctx, "EXPLAIN (GENERIC_PLAN) "+query).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var plan []string
	for _, row := range results[0].Rows {
		plan = append(plan, string(row[0]))
	}
	requireBoundedScans(t, "generic plan", plan)
}

// Random logs, read by the query in use and by the one before LLM-1506: the same rows in the
// same order. The logs have what a UNION could get wrong: the villager's own speech (both
// branches find it), rows that are the same in every column but the id (each one must stay),
// and many rows of one moment (the id decides their order).
func TestLoadDayEvents_SameRowsAsOneScan(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := NewActionLogRepo(f.Pool)
	actors := []string{
		"11111111-0000-0000-0000-000000001506",
		"22222222-0000-0000-0000-000000001506",
		"33333333-0000-0000-0000-000000001506",
	}
	speakers := []string{"Hannah Boggs", "John Ellis", "Ezekiel Crane"}
	for i, id := range actors {
		seedActorForLog(t, ctx, f.Pool, id, speakers[i])
	}
	windows := []struct {
		name       string
		start, end time.Time
	}{
		{"one day", loadDayStart, loadDayEnd},
		{"part of a day", loadDayStart.Add(5 * time.Hour), loadDayStart.Add(9 * time.Hour)},
		{"all of the log", loadDayStart.Add(-48 * time.Hour), loadDayEnd.Add(48 * time.Hour)},
		{"after the log", loadDayEnd.Add(48 * time.Hour), loadDayEnd.Add(72 * time.Hour)},
		{"empty window", loadDayStart, loadDayStart},
	}

	heard, twins, ownSpeech, sameMoment := 0, 0, 0, 0
	for seed := range uint64(12) {
		// A fixed seed: a failure can be run again.
		rng := rand.New(rand.NewPCG(1506, seed))
		// A log with few rows has long stays in one conversation, also over midnight. One
		// with many rows has stays that begin and end in one moment.
		size := 40
		if seed%2 == 1 {
			size = 500
		}
		if _, err := f.Pool.Exec(ctx, "TRUNCATE agent_action_log"); err != nil {
			t.Fatal(err)
		}
		insertRandomLog(t, ctx, f.Pool, rng, size, actors, speakers)

		for i, id := range actors {
			for _, w := range windows {
				want, err := r.queryDealings(ctx, "one scan", dayEventsOneScanSQL, id, w.start, w.end)
				if err != nil {
					t.Fatal(err)
				}
				got, err := r.LoadDayEvents(ctx, sim.ActorID(id), w.start, w.end)
				if err != nil {
					t.Fatal(err)
				}
				where := fmt.Sprintf("log %d, %s, %s", seed, speakers[i], w.name)
				if len(got) != len(want) {
					t.Fatalf("%s: %d rows, want %d", where, len(got), len(want))
				}
				for n := range want {
					if !reflect.DeepEqual(got[n], want[n]) {
						t.Fatalf("%s: row %d is %+v, want %+v", where, n, got[n], want[n])
					}
					if want[n].Speaker != speakers[i] {
						heard++
					} else if want[n].Kind == sim.ActionTypeSpoke {
						ownSpeech++
					}
					if n > 0 && reflect.DeepEqual(want[n], want[n-1]) {
						twins++
					} else if n > 0 && want[n].At.Equal(want[n-1].At) {
						sameMoment++
					}
				}
			}
		}
	}
	// The comparison is worth something only when the logs have these rows.
	if heard == 0 || twins == 0 || ownSpeech == 0 || sameMoment == 0 {
		t.Errorf("the logs have %d heard rows, %d twins, %d own lines and %d rows of one moment, want some of each", heard, twins, ownSpeech, sameMoment)
	}
}

// insertRandomLog writes size rows around loadDayStart: residents and a traveler (no id), in
// and out of a few conversations, on a grid of ten minutes.
func insertRandomLog(t *testing.T, ctx context.Context, pool *pgxpool.Pool, rng *rand.Rand, size int, actors, speakers []string) {
	t.Helper()
	huddles := []any{"hud-inn", "hud-tavern", "hud-store", nil}
	kinds := []string{"spoke", "spoke", "spoke", "paid", "walked", "consumed"}
	// These two stand in saysWhereSQL when the engine writes them with no huddle.
	engineKinds := []string{"settled", "order_lapsed", "estate_rate"}

	// A Batch sends all the inserts in one round trip, in this order.
	batch := &pgx.Batch{}
	var last []any
	for n := range size {
		row := last
		if row == nil || rng.IntN(8) > 0 {
			var actor any
			speaker := saltPeddler
			if who := rng.IntN(len(actors) + 1); who < len(actors) {
				actor, speaker = actors[who], speakers[who]
			}
			source, kind := "agent", kinds[rng.IntN(len(kinds))]
			if rng.IntN(5) == 0 {
				source, kind = "engine", engineKinds[rng.IntN(len(engineKinds))]
			}
			result := "ok"
			if rng.IntN(8) == 0 {
				result = "failed"
			}
			// From 12 hours before the day to 12 hours after it, both ends of it included.
			at := loadDayStart.Add(time.Duration(rng.IntN(6*48)-6*12) * 10 * time.Minute)
			row = []any{actor, at, source, kind, fmt.Sprintf(`{"n":%d}`, n), result, speaker, huddles[rng.IntN(len(huddles))]}
		}
		batch.Queue(`INSERT INTO agent_action_log
		    (actor_id, occurred_at, source, action_type, payload, result, speaker_name, huddle_id)
		 VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, $8)`, row...)
		last = row
	}
	if err := pool.SendBatch(ctx, batch).Close(); err != nil {
		t.Fatalf("insert random log: %v", err)
	}
}
