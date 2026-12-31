package pg

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// ThingsRepo reads and writes the table thing (LLM-1682): the goods of everybody, in packs, on
// the shelves of shops, and with people who are in another village.
//
// A save is two statements, whatever the number of things: it deletes the rows that are not in
// the save, and then writes the others. A row that has not changed is not written again. So the
// table needs no snapshot_gen like the others, which write each row at each save.
//
// It runs after the actors and the objects, because each row has a foreign key to its owner and
// one on a shelf has one to the shop.
type ThingsRepo struct {
	pool Pool
}

// The numbers of the things of one kind go up in the order in which they came, and the pack
// keeps that order.
const loadThingsSQL = `
SELECT id, kind, qty, wear_left, in_use, bought_from, bought_at, actor_id::text, place, object_id::text
  FROM thing
 ORDER BY id`

const lockThingsSQL = `SELECT pg_advisory_xact_lock(hashtext('thing_snapshot'), 0)`

const deleteThingsSQL = `DELETE FROM thing WHERE id <> ALL ($1::bigint[])`

// unnest makes rows out of the lists, one list for each column.
const upsertThingsSQL = `
INSERT INTO thing AS t (id, kind, qty, wear_left, in_use, bought_from, bought_at, actor_id, place, object_id)
SELECT * FROM unnest($1::bigint[], $2::text[], $3::integer[], $4::integer[], $5::boolean[], $6::text[],
                     $7::timestamptz[], $8::uuid[], $9::text[], $10::uuid[])
ON CONFLICT (id) DO UPDATE SET
    kind        = EXCLUDED.kind,
    qty         = EXCLUDED.qty,
    wear_left   = EXCLUDED.wear_left,
    in_use      = EXCLUDED.in_use,
    bought_from = EXCLUDED.bought_from,
    bought_at   = EXCLUDED.bought_at,
    actor_id    = EXCLUDED.actor_id,
    place       = EXCLUDED.place,
    object_id   = EXCLUDED.object_id
WHERE (t.kind, t.qty, t.wear_left, t.in_use, t.bought_from, t.bought_at, t.actor_id, t.place, t.object_id)
      IS DISTINCT FROM
      (EXCLUDED.kind, EXCLUDED.qty, EXCLUDED.wear_left, EXCLUDED.in_use, EXCLUDED.bought_from, EXCLUDED.bought_at,
       EXCLUDED.actor_id, EXCLUDED.place, EXCLUDED.object_id)`

// LoadAll loads every thing, ordered by number.
func (r *ThingsRepo) LoadAll(ctx context.Context) ([]sim.PlacedThing, error) {
	rows, err := r.pool.Query(ctx, loadThingsSQL)
	if err != nil {
		return nil, fmt.Errorf("pg things LoadAll query: %w", err)
	}
	defer rows.Close()
	var out []sim.PlacedThing
	for rows.Next() {
		var (
			id                 int64
			kind, owner, place string
			t                  sim.PlacedThing
			wear               *int
			seller, shop       *string
			boughtAt           *time.Time
		)
		if err := rows.Scan(&id, &kind, &t.Qty, &wear, &t.InUse, &seller, &boughtAt, &owner, &place, &shop); err != nil {
			return nil, fmt.Errorf("pg things LoadAll scan: %w", err)
		}
		t.ID, t.Kind = sim.ThingID(id), sim.ItemKind(kind)
		t.Owner, t.Place, t.Shop = sim.ActorID(owner), sim.ThingPlace(place), sim.VillageObjectID(deref(shop))
		t.Bought = sim.Purchase{Seller: deref(seller), At: derefTime(boughtAt)}
		if wear != nil {
			t.Left = *wear
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg things LoadAll iter: %w", err)
	}
	return out, nil
}

// SaveSnapshot makes the table equal to things inside the checkpoint Tx.
func (r *ThingsRepo) SaveSnapshot(ctx context.Context, tx sim.Tx, things []sim.PlacedThing) error {
	if tx == nil {
		return fmt.Errorf("pg things SaveSnapshot: nil tx")
	}
	n := len(things)
	var (
		ids, qtys             = make([]int64, n), make([]int32, n)
		kinds, owners, places = make([]string, n), make([]string, n), make([]string, n)
		inUse                 = make([]bool, n)
		wear                  = make([]*int32, n) // a nil in these is NULL
		sellers, shops        = make([]*string, n), make([]*string, n)
		boughtAt              = make([]*time.Time, n)
	)
	for i, t := range things {
		// Neither can be repaired here, and a row that says something else than the pack would
		// hide the fault.
		if strings.TrimSpace(string(t.Kind)) == "" || t.Qty <= 0 || t.Qty > 1<<31-1 || t.Left < 0 || t.Left > 1<<31-1 {
			return fmt.Errorf("pg things SaveSnapshot: %s cannot have %d of %q with %d wear left (%s)", t.Owner, t.Qty, t.Kind, t.Left, t.Place)
		}
		ids[i], qtys[i] = int64(t.ID), int32(t.Qty)
		kinds[i], owners[i], places[i] = string(t.Kind), string(t.Owner), string(t.Place)
		inUse[i] = t.InUse
		if t.Left > 0 {
			left := int32(t.Left)
			wear[i] = &left
		}
		if t.Bought.Seller != "" {
			sellers[i] = &t.Bought.Seller
		}
		if !t.Bought.At.IsZero() {
			boughtAt[i] = &t.Bought.At
		}
		if t.Shop != "" {
			shop := string(t.Shop)
			shops[i] = &shop
		}
	}
	if _, err := tx.Exec(ctx, lockThingsSQL); err != nil {
		return fmt.Errorf("pg things SaveSnapshot: advisory lock: %w", err)
	}
	if _, err := tx.Exec(ctx, deleteThingsSQL, ids); err != nil {
		return fmt.Errorf("pg things SaveSnapshot: delete: %w", err)
	}
	if _, err := tx.Exec(ctx, upsertThingsSQL, ids, kinds, qtys, wear, inUse, sellers, boughtAt, owners, places, shops); err != nil {
		return fmt.Errorf("pg things SaveSnapshot: write %d things: %w", n, err)
	}
	return nil
}
