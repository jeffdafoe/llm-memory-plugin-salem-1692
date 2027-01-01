package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestTavernStoreRoomMigration_Integration (LLM-1702): the up gives the Tavern its store room
// once, and no other building; the down takes it away, and whoever was in it is in the
// building's common room again.
func TestTavernStoreRoomMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	exec := func(label, sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	run := func(name string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		exec(name, string(b))
	}
	const (
		tavern = "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
		inn    = "11111111-1702-4000-8000-000000000001"
		guest  = "11111111-1702-4000-8000-000000000002"
	)
	stores := func() string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(ctx, `SELECT coalesce(string_agg(structure_id || ' ' || kind || ' ' || name, '; '), '')
		                                  FROM structure_room WHERE kind::text = 'store' OR name = 'store'`).Scan(&s); err != nil {
			t.Fatalf("stores: %v", err)
		}
		return s
	}

	exec("structures", `INSERT INTO structure (id, display_name) VALUES ($1, 'Tavern'), ($2, 'Inn') ON CONFLICT (id) DO NOTHING`, tavern, inn)
	run("LLM-1702-room-kind-store_up.sql")
	for range 2 {
		run("LLM-1702b-tavern-store-room_up.sql")
		if got, want := stores(), tavern+" store store"; got != want {
			t.Fatalf("after the up: %q, want %q", got, want)
		}
	}

	exec("somebody in it", `INSERT INTO actor (id, display_name, current_x, current_y, inside_structure_id, inside_room_id)
	        SELECT $1, 'Guest', 0, 0, $2, id FROM structure_room WHERE name = 'store'`, guest, tavern)
	run("LLM-1702b-tavern-store-room_down.sql")
	run("LLM-1702-room-kind-store_down.sql")
	if got := stores(); got != "" {
		t.Errorf("after the down: %q, want no store", got)
	}
	var out bool
	if err := f.Pool.QueryRow(ctx, `SELECT inside_room_id IS NULL AND inside_structure_id IS NOT NULL FROM actor WHERE id = $1`, guest).Scan(&out); err != nil {
		t.Fatalf("the guest: %v", err)
	}
	if !out {
		t.Error("the guest is still in the room that is gone, or out of the building")
	}
}
