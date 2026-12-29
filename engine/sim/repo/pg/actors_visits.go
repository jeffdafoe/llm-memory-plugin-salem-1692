package pg

import (
	"context"
	"fmt"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_visits.go — LLM-1550: the table actor_visit, the stays in another village of the last
// days (Actor.Visits): for one of our own people where he was, and for a guest his stays here.
// ActorsRepo writes it in the transaction of the actors: that a day of a visit is taken must be
// saved together with the facts of that day.

const loadAllVisitsSQL = `
SELECT actor_id::text, trip::text, village_id::text, village, began_at, ended_at, told::text, met::text[], let_in_at
  FROM actor_visit
 ORDER BY actor_id, began_at, trip`

const deleteVisitsSQL = `DELETE FROM actor_visit`

const insertVisitSQL = `
INSERT INTO actor_visit (actor_id, trip, village_id, village, began_at, ended_at, told, met, let_in_at)
VALUES ($1, $2, $3, $4, $5, $6, $7::text::date, $8::text[]::uuid[], $9)`

func (r *ActorsRepo) loadAllVisits(ctx context.Context, actors map[sim.ActorID]*sim.Actor) error {
	rows, err := r.pool.Query(ctx, loadAllVisitsSQL)
	if err != nil {
		return fmt.Errorf("pg actors LoadAll visits query: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			actorID string
			v       sim.VillageVisit
			ended   *time.Time
			told    *string
			met     []string
			letIn   *time.Time
		)
		if err := rows.Scan(&actorID, &v.Trip, &v.VillageID, &v.VillageName, &v.Began, &ended, &told, &met, &letIn); err != nil {
			return fmt.Errorf("pg actors LoadAll visits scan: %w", err)
		}
		a := actors[sim.ActorID(actorID)]
		if a == nil {
			return fmt.Errorf("pg actors LoadAll: a visit of actor_id=%s, who is not there", actorID)
		}
		v.Began, v.Told = v.Began.UTC(), deref(told)
		if ended != nil {
			v.Ended = ended.UTC()
		}
		if letIn != nil {
			v.LetIn = letIn.UTC()
		}
		for _, id := range met {
			v.Met = append(v.Met, sim.ActorID(id))
		}
		a.Visits = append(a.Visits, v)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("pg actors LoadAll visits iter: %w", err)
	}
	return nil
}

// saveVisits replaces the whole table, as saveJourneys does.
func saveVisits(ctx context.Context, tx sim.Tx, actors []*sim.Actor) error {
	if _, err := tx.Exec(ctx, deleteVisitsSQL); err != nil {
		return fmt.Errorf("pg actors SaveSnapshot: delete visits: %w", err)
	}
	for _, a := range actors {
		for _, v := range a.Visits {
			met := make([]string, len(v.Met)) // never NULL
			for i, id := range v.Met {
				met[i] = string(id)
			}
			if _, err := tx.Exec(ctx, insertVisitSQL, string(a.ID), v.Trip, v.VillageID, v.VillageName, v.Began, nilOnZeroTime(v.Ended), nilOnEmpty(v.Told), met, nilOnZeroTime(v.LetIn)); err != nil {
				return fmt.Errorf("pg actors SaveSnapshot: insert visit of %s: %w", a.ID, err)
			}
		}
	}
	return nil
}
