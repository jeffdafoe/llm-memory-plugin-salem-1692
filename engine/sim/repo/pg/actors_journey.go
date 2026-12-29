package pg

import (
	"context"
	"fmt"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_journey.go — LLM-1546: the table actor_journey. It has a row for each of our own
// people who is in another village (Actor.Away.Trip), and one for each guest from another
// village, here or gone home (Guest.Since, Away.Settled). ActorsRepo writes it in the
// transaction of the actors: what one village tells another must be saved together with
// where the person is and what he has.

const loadAllJourneysSQL = `
SELECT actor_id::text, trip::text, village_id::text, village, carries, heard_at, arrived_at, settled
  FROM actor_journey`

const deleteJourneysSQL = `DELETE FROM actor_journey`

const insertJourneySQL = `
INSERT INTO actor_journey (actor_id, trip, village_id, village, carries, heard_at, arrived_at, settled)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

// loadAllJourneys gives each person his part. A row of somebody who is not on a journey, and
// a guest without one, stop the start: whoever is then in two villages is found too late.
func (r *ActorsRepo) loadAllJourneys(ctx context.Context, actors map[sim.ActorID]*sim.Actor) error {
	rows, err := r.pool.Query(ctx, loadAllJourneysSQL)
	if err != nil {
		return fmt.Errorf("pg actors LoadAll journeys query: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			actorID             string
			trip, villageID, in *string
			carries             int64
			heard, arrived      *time.Time
			settled             bool
		)
		if err := rows.Scan(&actorID, &trip, &villageID, &in, &carries, &heard, &arrived, &settled); err != nil {
			return fmt.Errorf("pg actors LoadAll journeys scan: %w", err)
		}
		a := actors[sim.ActorID(actorID)]
		switch {
		case a != nil && trip != nil && a.Away != nil && a.Away.Status == sim.AwayTraveling:
			a.Away.Trip = &sim.Trip{ID: *trip, VillageID: deref(villageID), VillageName: deref(in), Carries: carries, HeardAt: derefTime(heard)}
		case a != nil && trip == nil && a.Guest != nil:
			a.Guest.Since = derefTime(arrived)
			if a.Away != nil {
				a.Away.Settled = settled
			}
		default:
			return fmt.Errorf("pg actors LoadAll: a journey of actor_id=%s, who is not on one", actorID)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("pg actors LoadAll journeys iter: %w", err)
	}
	for id, a := range actors {
		if a.Guest != nil && a.Guest.Since.IsZero() {
			return fmt.Errorf("pg actors LoadAll: the guest %s has no row in actor_journey", id)
		}
	}
	return nil
}

// saveJourneys replaces the whole table, as saveAwayItems does.
func saveJourneys(ctx context.Context, tx sim.Tx, actors []*sim.Actor) error {
	if _, err := tx.Exec(ctx, deleteJourneysSQL); err != nil {
		return fmt.Errorf("pg actors SaveSnapshot: delete journeys: %w", err)
	}
	for _, a := range actors {
		var err error
		switch {
		case a.Guest != nil:
			_, err = tx.Exec(ctx, insertJourneySQL, string(a.ID), nil, nil, nil, 0, nil, a.Guest.Since, a.Away != nil && a.Away.Settled)
		case a.Away != nil && a.Away.Trip != nil:
			t := a.Away.Trip
			_, err = tx.Exec(ctx, insertJourneySQL, string(a.ID), t.ID, t.VillageID, t.VillageName, t.Carries, t.HeardAt, nil, false)
		}
		if err != nil {
			return fmt.Errorf("pg actors SaveSnapshot: insert journey of %s: %w", a.ID, err)
		}
	}
	return nil
}
