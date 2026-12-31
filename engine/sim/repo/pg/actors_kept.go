package pg

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_kept.go — LLM-1683: the table kept_good, the goods that one of our own people has from
// another village and that this one has no entry for (sim.KeptGood): those that he has brought
// home (Actor.Kept), and those that he has with him there (Actor.Away.Kept). They are no rows of
// `thing`, whose kind must be one of the catalog. ActorsRepo writes them in the transaction of the
// actors, because a good moves from here into a pack.

const loadAllKeptSQL = `SELECT actor_id::text, on_journey, good FROM kept_good ORDER BY actor_id, on_journey, n`

const deleteKeptSQL = `DELETE FROM kept_good`

const insertKeptSQL = `INSERT INTO kept_good (actor_id, on_journey, n, good) VALUES ($1, $2, $3, $4)`

func (r *ActorsRepo) loadAllKept(ctx context.Context, actors map[sim.ActorID]*sim.Actor) error {
	rows, err := r.pool.Query(ctx, loadAllKeptSQL)
	if err != nil {
		return fmt.Errorf("pg actors LoadAll kept goods query: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			actorID   string
			onJourney bool
			raw       []byte
			good      sim.KeptGood
		)
		if err := rows.Scan(&actorID, &onJourney, &raw); err != nil {
			return fmt.Errorf("pg actors LoadAll kept goods scan: %w", err)
		}
		if err := json.Unmarshal(raw, &good); err != nil {
			return fmt.Errorf("pg actors LoadAll: a kept good of actor_id=%s: %w", actorID, err)
		}
		a := actors[sim.ActorID(actorID)]
		switch {
		case a != nil && !onJourney:
			a.Kept = append(a.Kept, good)
		case a != nil && a.Away != nil:
			a.Away.Kept = append(a.Away.Kept, good)
		default: // the next save would delete it
			return fmt.Errorf("pg actors LoadAll: a kept good of actor_id=%s, who is not on a journey", actorID)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("pg actors LoadAll kept goods iter: %w", err)
	}
	return nil
}

// saveKept replaces the whole table, as saveJourneys does.
func saveKept(ctx context.Context, tx sim.Tx, actors []*sim.Actor) error {
	if _, err := tx.Exec(ctx, deleteKeptSQL); err != nil {
		return fmt.Errorf("pg actors SaveSnapshot: delete kept goods: %w", err)
	}
	insert := func(a *sim.Actor, onJourney bool, goods []sim.KeptGood) error {
		for n, good := range goods {
			raw, err := json.Marshal(good)
			if err == nil {
				_, err = tx.Exec(ctx, insertKeptSQL, string(a.ID), onJourney, n, raw)
			}
			if err != nil {
				return fmt.Errorf("pg actors SaveSnapshot: insert a kept good of %s: %w", a.ID, err)
			}
		}
		return nil
	}
	for _, a := range actors {
		if err := insert(a, false, a.Kept); err != nil {
			return err
		}
		if a.Away != nil {
			if err := insert(a, true, a.Away.Kept); err != nil {
				return err
			}
		}
	}
	return nil
}
