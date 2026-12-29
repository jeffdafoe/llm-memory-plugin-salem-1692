package pg

import (
	"context"
	"fmt"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// AttentionRepo reads and writes player_letter and attention_seen (LLM-1642): the letters
// of each player, and what he has seen on the list "For your attention".
//
// A checkpoint makes the tables equal to the records it is given, and writes only the rows
// that differ. Letters stay for a long time, so nearly every checkpoint writes nothing.
type AttentionRepo struct {
	pool Pool
}

const loadLettersSQL = `
SELECT actor_id, id, kind, title, body, sent_at, read_at, kept
  FROM player_letter
 ORDER BY actor_id, sent_at, position`

const loadAttentionSeenSQL = `
SELECT actor_id, kind, item, seen_at
  FROM attention_seen
 ORDER BY actor_id, seen_at, kind, item`

// upsertLettersSQL writes all letters in one statement; unnest makes rows of the arrays.
// Only read_at and kept can change after a letter was sent. The WHERE leaves a row alone
// that is right already.
const upsertLettersSQL = `
INSERT INTO player_letter (actor_id, id, position, kind, title, body, sent_at, read_at, kept)
SELECT * FROM unnest($1::text[], $2::text[], $3::integer[], $4::text[], $5::text[], $6::text[], $7::timestamptz[], $8::timestamptz[], $9::boolean[])
ON CONFLICT (actor_id, id) DO UPDATE SET
    position = EXCLUDED.position,
    read_at  = EXCLUDED.read_at,
    kept     = EXCLUDED.kept
 WHERE (player_letter.position, player_letter.read_at, player_letter.kept)
       IS DISTINCT FROM (EXCLUDED.position, EXCLUDED.read_at, EXCLUDED.kept)`

const deleteLettersSQL = `
DELETE FROM player_letter l
 WHERE NOT EXISTS (SELECT 1 FROM unnest($1::text[], $2::text[]) AS k(actor_id, id)
                    WHERE k.actor_id = l.actor_id AND k.id = l.id)`

const upsertAttentionSeenSQL = `
INSERT INTO attention_seen (actor_id, kind, item, seen_at)
SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::timestamptz[])
ON CONFLICT (actor_id, kind, item) DO UPDATE SET seen_at = EXCLUDED.seen_at
 WHERE attention_seen.seen_at IS DISTINCT FROM EXCLUDED.seen_at`

const deleteAttentionSeenSQL = `
DELETE FROM attention_seen s
 WHERE NOT EXISTS (SELECT 1 FROM unnest($1::text[], $2::text[], $3::text[]) AS k(actor_id, kind, item)
                    WHERE k.actor_id = s.actor_id AND k.kind = s.kind AND k.item = s.item)`

const advisoryLockAttentionSQL = `SELECT pg_advisory_xact_lock(hashtext('attention_snapshot'), 0)`

// LoadAll loads the record of each player who has one.
func (r *AttentionRepo) LoadAll(ctx context.Context) (map[sim.ActorID]*sim.PlayerAttention, error) {
	out := make(map[sim.ActorID]*sim.PlayerAttention)
	of := func(id sim.ActorID) *sim.PlayerAttention {
		if out[id] == nil {
			out[id] = &sim.PlayerAttention{}
		}
		return out[id]
	}
	letters, err := r.pool.Query(ctx, loadLettersSQL)
	if err != nil {
		return nil, fmt.Errorf("pg attention LoadAll letters: %w", err)
	}
	defer letters.Close()
	for letters.Next() {
		var (
			actor sim.ActorID
			l     sim.PlayerLetter
			read  *time.Time
		)
		if err := letters.Scan(&actor, &l.ID, &l.Kind, &l.Title, &l.Body, &l.SentAt, &read, &l.Kept); err != nil {
			return nil, fmt.Errorf("pg attention LoadAll scan letter: %w", err)
		}
		l.ReadAt = derefTime(read)
		p := of(actor)
		p.Letters = append(p.Letters, l)
	}
	if err := letters.Err(); err != nil {
		return nil, fmt.Errorf("pg attention LoadAll iter letters: %w", err)
	}
	seen, err := r.pool.Query(ctx, loadAttentionSeenSQL)
	if err != nil {
		return nil, fmt.Errorf("pg attention LoadAll seen: %w", err)
	}
	defer seen.Close()
	for seen.Next() {
		var (
			actor sim.ActorID
			i     sim.SeenItem
		)
		if err := seen.Scan(&actor, &i.Kind, &i.Item, &i.At); err != nil {
			return nil, fmt.Errorf("pg attention LoadAll scan seen: %w", err)
		}
		p := of(actor)
		p.Seen = append(p.Seen, i)
	}
	if err := seen.Err(); err != nil {
		return nil, fmt.Errorf("pg attention LoadAll iter seen: %w", err)
	}
	return out, nil
}

// SaveSnapshot makes the two tables equal to players, inside the checkpoint Tx.
func (r *AttentionRepo) SaveSnapshot(ctx context.Context, tx sim.Tx, players map[sim.ActorID]*sim.PlayerAttention) error {
	if tx == nil {
		return fmt.Errorf("pg attention SaveSnapshot: nil tx")
	}
	if _, err := tx.Exec(ctx, advisoryLockAttentionSQL); err != nil {
		return fmt.Errorf("pg attention SaveSnapshot: advisory lock: %w", err)
	}
	// Not nil: an empty array deletes every row, and a NULL one would too, but by luck.
	letterOf, letterIDs, kinds, titles, bodies := []string{}, []string{}, []string{}, []string{}, []string{}
	positions, sent, read, kept := []int32{}, []time.Time{}, []*time.Time{}, []bool{}
	seenBy, seenKinds, seenItems, seenAt := []string{}, []string{}, []string{}, []time.Time{}
	for actor, p := range players {
		if p == nil {
			continue
		}
		for i, l := range p.Letters {
			letterOf, letterIDs = append(letterOf, string(actor)), append(letterIDs, l.ID)
			positions, kinds = append(positions, int32(i)), append(kinds, string(l.Kind))
			titles, bodies = append(titles, l.Title), append(bodies, l.Body)
			sent, kept = append(sent, l.SentAt), append(kept, l.Kept)
			var at *time.Time
			if !l.ReadAt.IsZero() {
				at = &l.ReadAt
			}
			read = append(read, at)
		}
		for _, i := range p.Seen {
			seenBy, seenKinds = append(seenBy, string(actor)), append(seenKinds, string(i.Kind))
			seenItems, seenAt = append(seenItems, i.Item), append(seenAt, i.At)
		}
	}
	for _, step := range []struct {
		what, sql string
		args      []any
	}{
		{"delete letters", deleteLettersSQL, []any{letterOf, letterIDs}},
		{"write letters", upsertLettersSQL, []any{letterOf, letterIDs, positions, kinds, titles, bodies, sent, read, kept}},
		{"delete seen", deleteAttentionSeenSQL, []any{seenBy, seenKinds, seenItems}},
		{"write seen", upsertAttentionSeenSQL, []any{seenBy, seenKinds, seenItems, seenAt}},
	} {
		if _, err := tx.Exec(ctx, step.sql, step.args...); err != nil {
			return fmt.Errorf("pg attention SaveSnapshot: %s: %w", step.what, err)
		}
	}
	return nil
}
