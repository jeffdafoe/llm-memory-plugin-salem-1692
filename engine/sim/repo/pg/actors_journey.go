package pg

import (
	"context"
	"fmt"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_journey.go — LLM-1546: the table actor_journey. It has a row for each of our own
// people who is in another village (Actor.Away.Trip), and one for each guest who has gone
// home and whose home knows it (Actor.Away.Settled). ActorsRepo writes it in the transaction
// of the actors: what one village tells another must be saved together with where the person
// is and what he has.

const loadAllJourneysSQL = `
SELECT actor_id::text, trip::text, village_id::text, village, nights, carries, heard_at
  FROM actor_journey`

const deleteJourneysSQL = `DELETE FROM actor_journey`

const insertJourneySQL = `
INSERT INTO actor_journey (actor_id, trip, village_id, village, nights, carries, heard_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)`

// loadAllJourneys gives each person his part. A row of somebody who is not on a journey stops
// the start: whoever is then in two villages is found too late.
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
			nights              *int
			carries             int64
			heard               *time.Time
		)
		if err := rows.Scan(&actorID, &trip, &villageID, &in, &nights, &carries, &heard); err != nil {
			return fmt.Errorf("pg actors LoadAll journeys scan: %w", err)
		}
		a := actors[sim.ActorID(actorID)]
		switch {
		case a != nil && trip != nil && a.Away != nil && a.Away.Status == sim.AwayTraveling:
			a.Away.Trip = &sim.Trip{ID: *trip, VillageID: deref(villageID), VillageName: deref(in), Nights: *nights, Carries: carries, HeardAt: derefTime(heard)}
		case a != nil && trip == nil && a.Guest != nil && a.Away != nil && a.Away.Status == sim.AwayLeft:
			a.Away.Settled = true
		default:
			return fmt.Errorf("pg actors LoadAll: a journey of actor_id=%s, who is not on one", actorID)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("pg actors LoadAll journeys iter: %w", err)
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
		case a.Away != nil && a.Away.Settled:
			_, err = tx.Exec(ctx, insertJourneySQL, string(a.ID), nil, nil, nil, nil, 0, nil)
		case a.Away != nil && a.Away.Trip != nil:
			t := a.Away.Trip
			_, err = tx.Exec(ctx, insertJourneySQL, string(a.ID), t.ID, t.VillageID, t.VillageName, t.Nights, t.Carries, t.HeardAt)
		}
		if err != nil {
			return fmt.Errorf("pg actors SaveSnapshot: insert journey of %s: %w", a.ID, err)
		}
	}
	return nil
}
