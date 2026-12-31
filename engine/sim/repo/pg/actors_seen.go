package pg

import (
	"context"
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_seen.go — LLM-1693: the table actor_seen_ground, the ground that a player has seen
// (Actor.Seen). ActorsRepo writes it in the transaction of the actors.

const loadAllSeenSQL = `SELECT actor_id::text, corner_x, corner_y, width, height, seen FROM actor_seen_ground`

// upsertSeenSQL leaves a row alone that is right already. That is nearly every row at nearly
// every checkpoint, and each has some kilobytes.
const upsertSeenSQL = `
INSERT INTO actor_seen_ground AS was (actor_id, corner_x, corner_y, width, height, seen)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (actor_id) DO UPDATE
   SET corner_x = EXCLUDED.corner_x, corner_y = EXCLUDED.corner_y, width = EXCLUDED.width, height = EXCLUDED.height, seen = EXCLUDED.seen
 WHERE (was.corner_x, was.corner_y, was.width, was.height, was.seen)
       IS DISTINCT FROM (EXCLUDED.corner_x, EXCLUDED.corner_y, EXCLUDED.width, EXCLUDED.height, EXCLUDED.seen)`

func (r *ActorsRepo) loadAllSeen(ctx context.Context, actors map[sim.ActorID]*sim.Actor) error {
	rows, err := r.pool.Query(ctx, loadAllSeenSQL)
	if err != nil {
		return fmt.Errorf("pg actors LoadAll seen ground query: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			actorID string
			area    sim.Area
			bits    []byte
		)
		if err := rows.Scan(&actorID, &area.X, &area.Y, &area.W, &area.H, &bits); err != nil {
			return fmt.Errorf("pg actors LoadAll seen ground scan: %w", err)
		}
		a := actors[sim.ActorID(actorID)]
		if a == nil {
			return fmt.Errorf("pg actors LoadAll: seen ground of actor_id=%s, who is not there", actorID)
		}
		if a.Seen, err = sim.NewSeenGround(area, bits); err != nil {
			return fmt.Errorf("pg actors LoadAll: actor_id=%s: %w", actorID, err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("pg actors LoadAll seen ground iter: %w", err)
	}
	return nil
}

// saveSeen deletes nothing: a record never ends before the person, and then his row takes it
// along (ON DELETE CASCADE).
func saveSeen(ctx context.Context, tx sim.Tx, actors []*sim.Actor) error {
	for _, a := range actors {
		if a.Seen == nil {
			continue
		}
		area := a.Seen.Area()
		if _, err := tx.Exec(ctx, upsertSeenSQL, string(a.ID), area.X, area.Y, area.W, area.H, a.Seen.Bits()); err != nil {
			return fmt.Errorf("pg actors SaveSnapshot: seen ground of %s: %w", a.ID, err)
		}
	}
	return nil
}
