package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStallNamesMigration_Integration replays the LLM-1267 stall rename over
// seeded stall assets. The fixture migrates an EMPTY database, where none of
// the three stalls exists, so without this the rename, its guard and the down
// would ship untested.
func TestStallNamesMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1267-stall-names_up.sql"), read("LLM-1267-stall-names_down.sql")
	run := func(sql, name string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("run %s: %v", name, err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", strings.Join(strings.Fields(sql)[0:3], " "), err)
		}
	}
	const (
		wood  = "5073eb02-6f3f-4191-aced-242d8502d153"
		tiled = "80c83812-f661-4f1d-8b70-99a5449814b2"
		fancy = "ab66597b-cf67-4a7a-a48f-d0fbc36117a4"
	)
	ids := []string{wood, tiled, fancy}
	// names reads the three stalls' names in ids order; "" for an absent one.
	names := func() []string {
		t.Helper()
		out := make([]string, len(ids))
		for i, id := range ids {
			var name string
			err := f.Pool.QueryRow(ctx, `SELECT coalesce((SELECT name FROM asset WHERE id = $1), '')`, id).Scan(&name)
			if err != nil {
				t.Fatalf("read %s: %v", id, err)
			}
			out[i] = name
		}
		return out
	}
	want := func(label string, expected ...string) {
		t.Helper()
		if got := names(); strings.Join(got, "|") != strings.Join(expected, "|") {
			t.Errorf("%s: names %q, want %q", label, got, expected)
		}
	}
	xmins := func() string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(ctx, `SELECT string_agg(xmin::text, ',' ORDER BY id) FROM asset WHERE id = ANY($1::uuid[])`, ids).Scan(&s); err != nil {
			t.Fatalf("read xmin: %v", err)
		}
		return s
	}

	// The fixture ran the up on an empty database: no stalls, nothing made.
	want("fresh database", "", "", "")

	// Two of the three before LLM-1267: the absent one is left alone.
	exec(`INSERT INTO asset (id, name, category, default_state) VALUES
	        ($1, 'Market Stall (Wood)', 'structure', 'open'),
	        ($2, 'Market Stall (Tiled)', 'structure', 'open')`, wood, tiled)
	run(up, "up over two stalls")
	want("up over two stalls", "Market Stall (Grey)", "Market Stall (Brown)", "")

	// All three: the up renames the third and leaves the renamed two unwritten.
	exec(`INSERT INTO asset (id, name, category, default_state) VALUES ($1, 'Market Stall (Fancy)', 'structure', 'open')`, fancy)
	var renamed string
	if err := f.Pool.QueryRow(ctx, `SELECT string_agg(xmin::text, ',' ORDER BY id) FROM asset WHERE id = ANY($1::uuid[])`, []string{wood, tiled}).Scan(&renamed); err != nil {
		t.Fatalf("read xmin: %v", err)
	}
	run(up, "up over three stalls")
	want("up over three stalls", "Market Stall (Grey)", "Market Stall (Brown)", "Market Stall (Red)")
	var again string
	if err := f.Pool.QueryRow(ctx, `SELECT string_agg(xmin::text, ',' ORDER BY id) FROM asset WHERE id = ANY($1::uuid[])`, []string{wood, tiled}).Scan(&again); err != nil {
		t.Fatalf("read xmin: %v", err)
	}
	if again != renamed {
		t.Errorf("the up rewrote stalls it had already renamed")
	}

	// A rerun writes nothing.
	before := xmins()
	run(up, "up rerun")
	if xmins() != before {
		t.Errorf("the up rerun rewrote the stalls")
	}

	// The down puts the old names back; its rerun writes nothing either.
	run(down, "down")
	want("down", "Market Stall (Wood)", "Market Stall (Tiled)", "Market Stall (Fancy)")
	before = xmins()
	run(down, "down rerun")
	if xmins() != before {
		t.Errorf("the down rerun rewrote the stalls")
	}

	// A stall renamed in the editor since fails the up, and the transaction
	// leaves every stall as it was, the ones the loop reached first included.
	exec(`UPDATE asset SET name = 'Corner Booth' WHERE id = $1`, fancy)
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), `is not named "Market Stall (Fancy)"`) {
		t.Errorf("up over an edited name: err = %v, want the refusal", err)
	}
	want("refused up", "Market Stall (Wood)", "Market Stall (Tiled)", "Corner Booth")

	// The same for the down, from the new names.
	exec(`UPDATE asset SET name = 'Market Stall (Fancy)' WHERE id = $1`, fancy)
	run(up, "up again")
	exec(`UPDATE asset SET name = 'Corner Booth' WHERE id = $1`, tiled)
	if _, err := f.Pool.Exec(ctx, down); err == nil || !strings.Contains(err.Error(), `is not named "Market Stall (Brown)"`) {
		t.Errorf("down over an edited name: err = %v, want the refusal", err)
	}
	want("refused down", "Market Stall (Grey)", "Corner Booth", "Market Stall (Red)")
}
