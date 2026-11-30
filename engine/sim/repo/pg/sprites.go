package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// SpritesRepo loads the character-sprite catalog — npc_sprite rows plus
// their tileset packs and the per-(direction, animation) animation rows —
// flattened into sim.Sprite aggregates keyed by the npc_sprite.id UUID.
// Reference state: read-only, no checkpoint path. Admin edits write directly
// to the underlying tables through the editor port; the world rebuilds the
// map wholesale via LoadAll at startup (and on SIGHUP when that lands).
//
// Port of v1's loadNPCSprites catalog assembly (engine/npcs.go). Parallel to
// AssetsRepo but a distinct catalog — character sprites use a row-indexed
// directional animation model that the asset src-rect model can't represent.
type SpritesRepo struct {
	pool Pool
}

// NewSpritesRepo constructs a SpritesRepo against the given pool. Normal
// wiring path is pg.NewRepository.
func NewSpritesRepo(pool Pool) *SpritesRepo {
	return &SpritesRepo{pool: pool}
}

// loadAllSpritePacksSQL reads the tileset packs that npc_sprite.pack_id
// points at. Same source table as the asset catalog's packs; pack_group /
// pack_source are not modeled on sim.TilesetPack.
const loadAllSpritePacksSQL = `
SELECT id, name, url
  FROM tileset_pack
 ORDER BY name`

// loadAllSpritesSQL reads the sprite rows. pack_id is nullable (varchar) so
// it scans into a *string; it has an FK to tileset_pack, so a dangling ref is
// unreachable in valid data (the attach guard below is defensive only — see
// LoadAll's orphan note).
const loadAllSpritesSQL = `
SELECT id::text, name, sheet, frame_width, frame_height, pack_id, behaviors, render_scale, anchor_y, rig, layers
  FROM npc_sprite
 ORDER BY name`

// loadAllSpriteAnimationsSQL pulls every animation row in one pass. The
// ORDER BY makes each sprite's aggregated Animations slice deterministic
// across reloads (the query plan would otherwise be free to reorder), so
// anything that serializes / compares the slice stays stable.
const loadAllSpriteAnimationsSQL = `
SELECT sprite_id::text, direction, animation, row_index, frame_count, frame_rate
  FROM npc_sprite_animation
 ORDER BY sprite_id, direction, animation`

// LoadAll assembles the sprite catalog: load packs, load the sprite rows
// (attaching the Pack pointer), then attach animation rows to their parent.
// Three queries, no N+1.
//
// Runs against the pool directly (no Tx) — read-only restart path, same
// posture as the other read-side repos.
//
// Orphan handling differs from the asset catalog: npc_sprite has tighter
// referential integrity. Both npc_sprite.pack_id (FK to tileset_pack) and
// npc_sprite_animation.sprite_id (FK to npc_sprite ON DELETE CASCADE) are
// enforced, so a dangling pack ref or orphan animation row is unreachable in
// valid schema. The skip-and-log guards below are therefore defensive only
// (schema-drift insurance, matching the asset repo's shape) rather than
// handling a reachable prod case. The sprite map keeps a loud duplicate-key
// guard (id is the PK).
func (r *SpritesRepo) LoadAll(ctx context.Context) (map[sim.SpriteID]*sim.Sprite, error) {
	packs, err := r.loadPacks(ctx)
	if err != nil {
		return nil, err
	}
	sprites, err := r.loadSprites(ctx, packs)
	if err != nil {
		return nil, err
	}
	if err := r.attachAnimations(ctx, sprites); err != nil {
		return nil, err
	}
	return sprites, nil
}

// loadPacks reads tileset_pack into TilesetPack values keyed by id.
func (r *SpritesRepo) loadPacks(ctx context.Context) (map[string]*sim.TilesetPack, error) {
	rows, err := r.pool.Query(ctx, loadAllSpritePacksSQL)
	if err != nil {
		return nil, fmt.Errorf("pg sprites LoadAll: tileset_pack query: %w", err)
	}
	defer rows.Close()

	packs := make(map[string]*sim.TilesetPack)
	for rows.Next() {
		var p sim.TilesetPack
		if err := rows.Scan(&p.ID, &p.Name, &p.URL); err != nil {
			return nil, fmt.Errorf("pg sprites LoadAll: tileset_pack scan: %w", err)
		}
		if _, exists := packs[p.ID]; exists {
			return nil, fmt.Errorf("pg sprites LoadAll: duplicate tileset_pack %q", p.ID)
		}
		packs[p.ID] = &p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg sprites LoadAll: tileset_pack iter: %w", err)
	}
	return packs, nil
}

// loadSprites reads the npc_sprite rows into the keyed map, attaching the
// Pack pointer when pack_id resolves. The nullable pack_id scans straight
// into the struct's *string field.
func (r *SpritesRepo) loadSprites(ctx context.Context, packs map[string]*sim.TilesetPack) (map[sim.SpriteID]*sim.Sprite, error) {
	rows, err := r.pool.Query(ctx, loadAllSpritesSQL)
	if err != nil {
		return nil, fmt.Errorf("pg sprites LoadAll: npc_sprite query: %w", err)
	}
	defer rows.Close()

	sprites := make(map[sim.SpriteID]*sim.Sprite)
	for rows.Next() {
		var (
			id            string
			s             sim.Sprite
			behaviorsJSON []byte
			rig           *string
			layersJSON    []byte
		)
		if err := rows.Scan(&id, &s.Name, &s.Sheet, &s.FrameWidth, &s.FrameHeight, &s.PackID, &behaviorsJSON, &s.RenderScale, &s.AnchorY, &rig, &layersJSON); err != nil {
			return nil, fmt.Errorf("pg sprites LoadAll: npc_sprite scan: %w", err)
		}
		s.ID = sim.SpriteID(id)
		s.Animations = []sim.SpriteAnimation{}
		// behaviors is jsonb NOT NULL DEFAULT '[]' — a scan always yields
		// bytes. Reject malformed content loudly rather than silently
		// stripping a behavior the migration authored.
		if err := json.Unmarshal(behaviorsJSON, &s.Behaviors); err != nil {
			return nil, fmt.Errorf("pg sprites LoadAll: npc_sprite %s behaviors: %w", id, err)
		}
		// layers rides to the client verbatim, and only for a rig sprite — a
		// one-sheet sprite's default '[]' stays off its payload. The CHECK
		// constraint keeps it an array; json.Valid guards the copy anyway.
		if rig != nil {
			s.Rig = *rig
			if !json.Valid(layersJSON) {
				return nil, fmt.Errorf("pg sprites LoadAll: npc_sprite %s layers: invalid JSON", id)
			}
			s.Layers = json.RawMessage(layersJSON)
		}
		if s.PackID != nil {
			if pack, ok := packs[*s.PackID]; ok {
				s.Pack = pack
			} else {
				// pack_id has an FK to tileset_pack, so this branch is
				// unreachable in valid data — defensive only against schema
				// drift. Leave Pack nil (the in-memory model tolerates it)
				// and keep PackID as stored, but log the drift loudly.
				log.Printf("pg sprites LoadAll: npc_sprite %s references unknown tileset_pack %q — leaving Pack unset", id, *s.PackID)
			}
		}
		// id is the npc_sprite PK so a duplicate is unreachable in valid
		// data; guard loudly against schema drift rather than letting a
		// later row silently win.
		if _, exists := sprites[s.ID]; exists {
			return nil, fmt.Errorf("pg sprites LoadAll: duplicate npc_sprite %q", id)
		}
		sprites[s.ID] = &s
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg sprites LoadAll: npc_sprite iter: %w", err)
	}
	return sprites, nil
}

// attachAnimations reads npc_sprite_animation and appends each row to its
// parent sprite. Orphan rows (sprite_id not in the map) are skipped with a
// warning — see LoadAll's orphan note.
func (r *SpritesRepo) attachAnimations(ctx context.Context, sprites map[sim.SpriteID]*sim.Sprite) error {
	rows, err := r.pool.Query(ctx, loadAllSpriteAnimationsSQL)
	if err != nil {
		return fmt.Errorf("pg sprites LoadAll: npc_sprite_animation query: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			spriteID string
			a        sim.SpriteAnimation
		)
		if err := rows.Scan(&spriteID, &a.Direction, &a.Animation, &a.RowIndex, &a.FrameCount, &a.FrameRate); err != nil {
			return fmt.Errorf("pg sprites LoadAll: npc_sprite_animation scan: %w", err)
		}
		s, ok := sprites[sim.SpriteID(spriteID)]
		if !ok {
			log.Printf("pg sprites LoadAll: npc_sprite_animation (%s, %s) references unknown npc_sprite %s — skipping", a.Direction, a.Animation, spriteID)
			continue
		}
		s.Animations = append(s.Animations, a)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("pg sprites LoadAll: npc_sprite_animation iter: %w", err)
	}
	return nil
}

// upsertRigSpriteSQL writes one paper-doll sprite row (LLM-691) — a player's
// outfit from the character creator, or a villager's from the editor. The id
// is fixed per actor (sim.OutfitSpriteID), so a re-save updates the same row.
// A rig sprite has no npc_sprite_animation rows and no behaviors. The feet
// line is the rig's (LLM-966): a row moved off the farmer base keeps none of
// its old 0.9.
const upsertRigSpriteSQL = `
INSERT INTO npc_sprite (id, name, sheet, frame_width, frame_height, pack_id, behaviors, render_scale, anchor_y, rig, layers)
VALUES ($1::uuid, $2, $3, $4, $5, $6, '[]', $7, $8, $9, $10::jsonb)
ON CONFLICT (id) DO UPDATE
   SET name = EXCLUDED.name,
       sheet = EXCLUDED.sheet,
       frame_width = EXCLUDED.frame_width,
       frame_height = EXCLUDED.frame_height,
       pack_id = EXCLUDED.pack_id,
       render_scale = EXCLUDED.render_scale,
       anchor_y = EXCLUDED.anchor_y,
       rig = EXCLUDED.rig,
       layers = EXCLUDED.layers`

// UpsertRigSprite persists a paper-doll sprite. It runs before the world
// points an actor at the sprite: actor.sprite_id has a foreign key to
// npc_sprite, so the row must exist before a checkpoint can save the actor.
func (r *SpritesRepo) UpsertRigSprite(ctx context.Context, sp *sim.Sprite) error {
	if sp == nil || sp.Rig == "" {
		return fmt.Errorf("pg sprites UpsertRigSprite: not a rig sprite")
	}
	if _, err := r.pool.Exec(ctx, upsertRigSpriteSQL, string(sp.ID), sp.Name, sp.Sheet,
		sp.FrameWidth, sp.FrameHeight, sp.PackID, sp.RenderScale, sp.AnchorY, sp.Rig, string(sp.Layers)); err != nil {
		return fmt.Errorf("pg sprites UpsertRigSprite: exec: %w", err)
	}
	return nil
}
