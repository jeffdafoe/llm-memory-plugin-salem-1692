package pg

import (
	"context"
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagepeople"
)

// village_people.go — gives a new install people of its own (LLM-1555).

// MoveIn puts the people of v in the places of the starter village's people: their
// names, looks and accounts, and the names of the buildings that are called after
// them. The village gets its name too (village_name, LLM-1541). All in one transaction, and only on a new starter village, before its layout
// (LayVillageOut). Until then it can run again, with the same result.
func MoveIn(ctx context.Context, pool Pool, v *villagepeople.Village, name string) error {
	name, err := sim.ParseVillageName(name)
	if err != nil {
		return fmt.Errorf("move in: %w", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("move in: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockStarterVillage(ctx, tx); err != nil {
		return err
	}

	// one is for a statement that must change exactly one row.
	one := func(what, sql string, args ...any) error {
		tag, err := tx.Exec(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("move in: %s: %w", what, err)
		}
		if n := tag.RowsAffected(); n != 1 {
			return fmt.Errorf("move in: %s: %d rows, want 1", what, n)
		}
		return nil
	}

	sprites := NewSpritesRepo(tx)
	var before, worn []string
	for _, p := range v.People {
		var old string
		if err := tx.QueryRow(ctx, `SELECT sprite_id::text FROM actor WHERE id = $1::uuid AND login_username IS NULL`,
			string(p.Actor)).Scan(&old); err != nil {
			return fmt.Errorf("move in: the place of %s (%s): %w", p.Name, p.Actor, err)
		}
		look, err := sim.NewOutfitSprite(p.Actor, p.Name, p.Layers)
		if err != nil {
			return fmt.Errorf("move in: the look of %s: %w", p.Name, err)
		}
		if err := sprites.UpsertRigSprite(ctx, look); err != nil {
			return fmt.Errorf("move in: %w", err)
		}
		before, worn = append(before, old), append(worn, string(look.ID))
		if err := one(p.Name, `UPDATE actor SET display_name = $2, sprite_id = $3::uuid WHERE id = $1::uuid`,
			string(p.Actor), p.Name, string(look.ID)); err != nil {
			return err
		}
		if p.Mind == nil {
			continue
		}
		if err := one("the account of "+p.Name, `UPDATE actor SET llm_memory_agent = $2 WHERE id = $1::uuid`,
			string(p.Actor), p.Mind.Agent); err != nil {
			return err
		}
	}
	for _, b := range v.Buildings {
		if err := one(b.Name, `UPDATE structure SET display_name = $2 WHERE id = $1`, string(b.Structure), b.Name); err != nil {
			return err
		}
		// The object of a building may have no name of its own, and keeps none.
		if _, err := tx.Exec(ctx, `UPDATE village_object SET display_name = $2 WHERE id::text = $1 AND display_name <> ''`,
			string(b.Structure), b.Name); err != nil {
			return fmt.Errorf("move in: the object of %s: %w", b.Name, err)
		}
	}
	// The looks of our own villagers have their names, and nobody wears them now.
	if _, err := tx.Exec(ctx, `
DELETE FROM npc_sprite s
 WHERE s.id::text = ANY($1::text[]) AND NOT s.id::text = ANY($2::text[])
   AND NOT EXISTS (SELECT 1 FROM actor a WHERE a.sprite_id = s.id)`, before, worn); err != nil {
		return fmt.Errorf("move in: remove the old looks: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO setting (key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`,
		sim.VillageNameSettingKey, name); err != nil {
		return fmt.Errorf("move in: name the village: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("move in: commit: %w", err)
	}
	return nil
}
