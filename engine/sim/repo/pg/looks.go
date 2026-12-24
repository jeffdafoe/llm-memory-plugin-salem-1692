package pg

import (
	"context"
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LooksRepo reads and writes game_text and object_look (LLM-1563): the words that
// players find, and the placed objects that show them. Reference data: the
// checkpoint does not touch either table.
type LooksRepo struct {
	pool Pool
}

// NewLooksRepo constructs a LooksRepo. Loading is wired by pg.NewRepository; the
// writes by cmd/engine.
func NewLooksRepo(pool Pool) *LooksRepo {
	return &LooksRepo{pool: pool}
}

// LoadTexts loads every text in every language.
func (r *LooksRepo) LoadTexts(ctx context.Context) (map[sim.TextKey]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT text_group, text_index, language, body FROM game_text`)
	if err != nil {
		return nil, fmt.Errorf("pg looks LoadTexts query: %w", err)
	}
	defer rows.Close()
	out := make(map[sim.TextKey]string)
	for rows.Next() {
		var key sim.TextKey
		var body string
		if err := rows.Scan(&key.Group, &key.Index, &key.Language, &body); err != nil {
			return nil, fmt.Errorf("pg looks LoadTexts scan: %w", err)
		}
		out[key] = body
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg looks LoadTexts iter: %w", err)
	}
	return out, nil
}

// LoadLooks loads every object that can be looked at.
func (r *LooksRepo) LoadLooks(ctx context.Context) (map[sim.VillageObjectID]sim.ObjectLook, error) {
	rows, err := r.pool.Query(ctx, `SELECT object_id::text, picture, text_group, text_index FROM object_look`)
	if err != nil {
		return nil, fmt.Errorf("pg looks LoadLooks query: %w", err)
	}
	defer rows.Close()
	out := make(map[sim.VillageObjectID]sim.ObjectLook)
	for rows.Next() {
		var id string
		var look sim.ObjectLook
		if err := rows.Scan(&id, &look.Picture, &look.TextGroup, &look.TextIndex); err != nil {
			return nil, fmt.Errorf("pg looks LoadLooks scan: %w", err)
		}
		out[sim.VillageObjectID(id)] = look
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg looks LoadLooks iter: %w", err)
	}
	return out, nil
}

const saveTextSQL = `
INSERT INTO game_text (text_group, text_index, language, body)
VALUES ($1, $2, $3, $4)
ON CONFLICT (text_group, text_index, language) DO UPDATE SET body = EXCLUDED.body, updated_at = now()`

// SaveText stores one text; an empty body removes it.
func (r *LooksRepo) SaveText(ctx context.Context, key sim.TextKey, body string) error {
	var err error
	if body == "" {
		_, err = r.pool.Exec(ctx, `DELETE FROM game_text WHERE text_group = $1 AND text_index = $2 AND language = $3`, key.Group, key.Index, key.Language)
	} else {
		_, err = r.pool.Exec(ctx, saveTextSQL, key.Group, key.Index, key.Language, body)
	}
	if err != nil {
		return fmt.Errorf("pg looks SaveText: %w", err)
	}
	return nil
}

const saveLookSQL = `
INSERT INTO object_look (object_id, picture, text_group, text_index)
VALUES ($1::uuid, $2, $3, $4)
ON CONFLICT (object_id) DO UPDATE SET picture = EXCLUDED.picture, text_group = EXCLUDED.text_group, text_index = EXCLUDED.text_index`

// SaveLook stores what one object shows; nil removes it. An object placed since the
// last checkpoint has no row to refer to yet, and the write fails.
func (r *LooksRepo) SaveLook(ctx context.Context, id sim.VillageObjectID, look *sim.ObjectLook) error {
	var err error
	if look == nil {
		_, err = r.pool.Exec(ctx, `DELETE FROM object_look WHERE object_id = $1::uuid`, string(id))
	} else {
		_, err = r.pool.Exec(ctx, saveLookSQL, string(id), look.Picture, look.TextGroup, look.TextIndex)
	}
	if err != nil {
		return fmt.Errorf("pg looks SaveLook: %w", err)
	}
	return nil
}
