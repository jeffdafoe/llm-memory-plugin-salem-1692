package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestNoticeBoardObstacleMigration_Integration replays the LLM-1249 migration
// over a seeded Notice Board asset. The board is live-only (made in the
// editor), so the fixture's empty database has no such asset and the up and
// down would otherwise ship untested.
func TestNoticeBoardObstacleMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(b)
	}
	up, down := read("LLM-1249-notice-board-obstacle_up.sql"), read("LLM-1249-notice-board-obstacle_down.sql")
	run := func(sql, name string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("run %s: %v", name, err)
		}
	}
	const board = "df06e1c7-3912-4846-b828-6c0435af8c01"
	type shape struct {
		obstacle   bool
		l, r, t, b int
	}
	read1 := func() shape {
		t.Helper()
		var s shape
		if err := f.Pool.QueryRow(ctx, `SELECT is_obstacle, footprint_left, footprint_right, footprint_top, footprint_bottom FROM asset WHERE id = $1`, board).
			Scan(&s.obstacle, &s.l, &s.r, &s.t, &s.b); err != nil {
			t.Fatalf("read the Notice Board: %v", err)
		}
		return s
	}

	// The fixture ran the up on an empty database: no board, nothing made.
	var n int
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM asset WHERE id = $1`, board).Scan(&n); err != nil || n != 0 {
		t.Fatalf("fresh database: %d Notice Board assets (err %v), want 0", n, err)
	}

	// A walk-through board with a footprint other than the live one: the up
	// sets only the flag and keeps whatever footprint the editor authored.
	if _, err := f.Pool.Exec(ctx, `INSERT INTO asset (id, name, category, is_obstacle, footprint_left, footprint_right, footprint_top, footprint_bottom)
	                               VALUES ($1, 'Notice Board', 'prop', false, 2, 0, 3, 1)`, board); err != nil {
		t.Fatalf("seed the Notice Board: %v", err)
	}

	want := shape{obstacle: true, l: 2, r: 0, t: 3, b: 1}
	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := read1(); got != want {
			t.Errorf("pass %d: the Notice Board is %+v, want %+v", pass, got, want)
		}
	}

	run(down, "down")
	if got, w := read1(), (shape{obstacle: false, l: 2, r: 0, t: 3, b: 1}); got != w {
		t.Errorf("down: the Notice Board is %+v, want %+v", got, w)
	}
}
