package pg

import (
	"context"
	"fmt"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_away.go — LLM-1542: the part of the actor table that says who is not in the
// village. actor.presence, away_since and away_coins are columns of his row, so they are
// saved with it or not at all. The goods he took are in actor_away_item.
//
// ActorsRepo writes all of it, and gets everybody in one map (CheckpointSnapshot.
// Everybody). LoadAll gives everybody back in one map too, those who are away with
// Actor.Away set, and World.PlaceLoadedActors divides them.

// presenceHere is the value of actor.presence for everybody in the village. The other two
// are the values of sim.AwayStatus.
const presenceHere = "here"

func presenceArg(r *sim.AwayRecord) string {
	if r == nil {
		return presenceHere
	}
	return string(r.Status)
}

func awaySinceArg(r *sim.AwayRecord) any {
	if r == nil {
		return nil // NULL
	}
	return r.Since
}

func awayCoinsArg(r *sim.AwayRecord) int {
	if r == nil {
		return 0
	}
	return r.Coins
}

// awayFromSQL is the reverse. The CHECK actor_presence_since gives everybody who is not
// here a time, so since is nil only for somebody who is here.
func awayFromSQL(presence string, since *time.Time, coins int) *sim.AwayRecord {
	if presence == presenceHere || since == nil {
		return nil
	}
	return &sim.AwayRecord{Status: sim.AwayStatus(presence), Since: *since, Coins: coins}
}

const loadAllAwayItemsSQL = `
SELECT actor_id::text, item_kind, quantity, worn, bought_from, bought_at
  FROM actor_away_item
 ORDER BY actor_id, item_kind`

const deleteAwayItemsSQL = `DELETE FROM actor_away_item`

const insertAwayItemSQL = `
INSERT INTO actor_away_item (actor_id, item_kind, quantity, worn, bought_from, bought_at)
VALUES ($1, $2, $3, $4, $5, $6)`

// loadAllAwayItems puts the goods into the packs of the people who are away. A row of
// somebody who is here belongs to nobody's pack, and to load it would lose the goods
// without a word, so it stops the start like the other orphan rows.
func (r *ActorsRepo) loadAllAwayItems(ctx context.Context, actors map[sim.ActorID]*sim.Actor) error {
	rows, err := r.pool.Query(ctx, loadAllAwayItemsSQL)
	if err != nil {
		return fmt.Errorf("pg actors LoadAll away items query: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			actorID, kind string
			g             sim.AwayGoods
			seller        *string
			boughtAt      *time.Time
		)
		if err := rows.Scan(&actorID, &kind, &g.Qty, &g.Worn, &seller, &boughtAt); err != nil {
			return fmt.Errorf("pg actors LoadAll away items scan: %w", err)
		}
		a := actors[sim.ActorID(actorID)]
		if a == nil || a.Away == nil {
			return fmt.Errorf("pg actors LoadAll: away item %s of actor_id=%s, who is not away", kind, actorID)
		}
		g.Kind = sim.ItemKind(kind)
		g.Bought = sim.Purchase{Seller: deref(seller), At: derefTime(boughtAt)}
		a.Away.Pack = append(a.Away.Pack, g)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("pg actors LoadAll away items iter: %w", err)
	}
	return nil
}

// saveAwayItems replaces the whole table, as for wage_debt: it is nearly always empty,
// and the goods of somebody who is home again must not stay behind.
func saveAwayItems(ctx context.Context, tx sim.Tx, actors []*sim.Actor) error {
	if _, err := tx.Exec(ctx, deleteAwayItemsSQL); err != nil {
		return fmt.Errorf("pg actors SaveSnapshot: delete away items: %w", err)
	}
	for _, a := range actors {
		if a.Away == nil {
			continue
		}
		for _, g := range a.Away.Pack {
			if _, err := tx.Exec(ctx, insertAwayItemSQL,
				string(a.ID), string(g.Kind), g.Qty, g.Worn, nilOnEmpty(g.Bought.Seller), nilOnZeroTime(g.Bought.At),
			); err != nil {
				return fmt.Errorf("pg actors SaveSnapshot: insert away item actor=%s item=%s: %w", a.ID, g.Kind, err)
			}
		}
	}
	return nil
}
