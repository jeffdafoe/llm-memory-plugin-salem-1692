package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestStoreGuestMigration_Integration (LLM-1702): the look that the engine asks for by its name is
// there once after the up, also after a second one, and his row can be saved; the down takes the
// look and the two columns away.
func TestStoreGuestMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	run := func(name string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := f.Pool.Exec(ctx, string(b)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	looks := func() (n int) {
		t.Helper()
		sprites, err := NewSpritesRepo(f.Pool).LoadAll(ctx)
		if err != nil {
			t.Fatalf("sprites: %v", err)
		}
		for _, s := range sprites {
			if s.Name == sim.StoreGuestSpriteName && s.Rig == "salem_base" && !sim.IsStockSprite(s) {
				n++
			}
		}
		return n
	}
	columns := func() (n int) {
		t.Helper()
		if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		        WHERE table_name = 'recurring_visitor_acquaintance' AND column_name IN ('tales_told', 'all_told')`).Scan(&n); err != nil {
			t.Fatalf("columns: %v", err)
		}
		return n
	}
	for range 2 {
		run("LLM-1702c-store-guest_up.sql")
		if looks() != 1 || columns() != 2 {
			t.Fatalf("after the up: %d looks, %d columns, want 1 and 2", looks(), columns())
		}
	}
	// He has no origin and no bearing, which the table must allow.
	if _, err := f.Pool.Exec(ctx, `INSERT INTO recurring_visitor (id, name, archetype, origin, disposition, visit_count, first_seen_at, last_seen_at)
	        VALUES ('rvis-00001702', 'Abel Test', $1, '', '', 1, now(), now())`, sim.StoreGuestArchetype); err != nil {
		t.Errorf("his row: %v", err)
	}
	run("LLM-1702c-store-guest_down.sql")
	if looks() != 0 || columns() != 0 {
		t.Errorf("after the down: %d looks, %d columns, want none", looks(), columns())
	}
}
