package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSmithyObjectMigration_Integration replays the LLM-1264 Smithy migration
// over a seeded Blacksmith placement. The fixture migrates an EMPTY database,
// where neither the Wood stall nor the Blacksmith exists, so without this the
// repoint, its guards and the down would ship untested.
func TestSmithyObjectMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1264-smithy-object_up.sql"), read("LLM-1264-smithy-object_down.sql")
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
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := f.Pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	const (
		smithyArt = "36325a9e-5fe5-43c0-b457-721daa683558"
		woodArt   = "5073eb02-6f3f-4191-aced-242d8502d153"
		smithy    = "8e43e86f-29a2-465b-bd51-a54e2bc03c9a"
	)
	type placed struct {
		asset string
		x, y  float64
		state string
	}
	where := func() placed {
		t.Helper()
		var p placed
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, x, y, current_state FROM village_object WHERE id = $1`, smithy).
			Scan(&p.asset, &p.x, &p.y, &p.state); err != nil {
			t.Fatalf("read the Blacksmith: %v", err)
		}
		return p
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// the Blacksmith and the Smithy asset rows exactly as they were.
	refused := func(sql, name, want string) {
		t.Helper()
		before, assets := where(), count(`SELECT count(*) FROM asset WHERE id = $1`, smithyArt)
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := where(); after != before {
			t.Errorf("%s: the refused run changed the Blacksmith from %+v to %+v", name, before, after)
		}
		if n := count(`SELECT count(*) FROM asset WHERE id = $1`, smithyArt); n != assets {
			t.Errorf("%s: the refused run changed the Smithy asset rows (%d -> %d)", name, assets, n)
		}
	}

	// The fixture ran the up on an empty database: the asset is there, with its
	// four states, each tagged, and nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, smithyArt); n != 4 {
		t.Fatalf("fresh database: %d Smithy states, want 4", n)
	}
	if n := count(`SELECT count(*) FROM asset_state s JOIN asset_state_tag t ON t.state_id = s.id WHERE s.asset_id = $1`, smithyArt); n != 4 {
		t.Fatalf("fresh database: %d Smithy state tags, want 4", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, smithyArt); n != 0 {
		t.Fatalf("down left the Smithy asset")
	}

	// The live world before LLM-1264: the Blacksmith in the Wood stall.
	exec(`INSERT INTO asset (id, name, category, default_state) VALUES ($1, 'Market Stall (Wood)', 'structure', 'open')`, woodArt)
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h) VALUES
	        ($1, 'open', 'res://assets/structures/stall-wood.png', 0, 0, 160, 240),
	        ($1, 'closed', 'res://assets/structures/stall-wood.png', 160, 0, 160, 240)`, woodArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, tags) VALUES ($1, 752, 624, $2, 'open', '{business,smithy,market_stall}')`, smithy, woodArt)
	run(up, "up")
	if got, want := where(), (placed{smithyArt, 752, 624, "open"}); got != want {
		t.Fatalf("after the up the Blacksmith is %+v, want %+v", got, want)
	}
	var tags []string
	if err := f.Pool.QueryRow(ctx, `SELECT tags FROM village_object WHERE id = $1`, smithy).Scan(&tags); err != nil {
		t.Fatalf("read tags: %v", err)
	}
	if strings.Join(tags, ",") != "business,smithy,market_stall" {
		t.Errorf("the up changed the Blacksmith's tags to %v", tags)
	}

	// A rerun finds it on the Smithy and writes nothing to it.
	var xmin string
	if err := f.Pool.QueryRow(ctx, `SELECT xmin::text FROM village_object WHERE id = $1`, smithy).Scan(&xmin); err != nil {
		t.Fatalf("read xmin: %v", err)
	}
	run(up, "up rerun")
	var again string
	if err := f.Pool.QueryRow(ctx, `SELECT xmin::text FROM village_object WHERE id = $1`, smithy).Scan(&again); err != nil {
		t.Fatalf("read xmin: %v", err)
	}
	if again != xmin {
		t.Errorf("the up rerun rewrote the Blacksmith")
	}

	// A rerun writes the Smithy's catalog rows again as authored: an editor
	// change to its debris slot is undone.
	exec(`UPDATE asset_slot SET offset_x = 40 WHERE asset_id = $1`, smithyArt)
	run(up, "up rerun over an edited slot")
	if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id = $1 AND (slot_name, offset_x, offset_y) = ('debris', 8, 22)`, smithyArt); n != 1 {
		t.Errorf("the up rerun did not restore the Smithy's debris slot")
	}

	// The down's refusals: another placement in the Smithy, a moved Blacksmith,
	// a Blacksmith in a state the Wood stall no longer has.
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('019e0000-0000-7000-8000-000000001264', 100, 100, $1, 'open')`, smithyArt)
	refused(down, "down with another placement in the Smithy", "another placement stands in the Smithy")
	exec(`DELETE FROM village_object WHERE id = '019e0000-0000-7000-8000-000000001264'`)
	exec(`UPDATE village_object SET y = 640 WHERE id = $1`, smithy)
	refused(down, "down with the Blacksmith moved", "was moved since the up")
	exec(`UPDATE village_object SET y = 624 WHERE id = $1`, smithy)
	exec(`UPDATE village_object SET current_state = 'closed' WHERE id = $1`, smithy)
	exec(`DELETE FROM asset_state WHERE asset_id = $1 AND state = 'closed'`, woodArt)
	refused(down, "down with the Wood stall's closed state gone", "has not got the Blacksmith's state")
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h) VALUES ($1, 'closed', 'res://assets/structures/stall-wood.png', 160, 0, 160, 240)`, woodArt)
	exec(`UPDATE village_object SET current_state = 'open' WHERE id = $1`, smithy)

	// The down puts it back in the Wood stall and removes the Smithy; a rerun
	// changes nothing.
	run(down, "down")
	if got, want := where(), (placed{woodArt, 752, 624, "open"}); got != want {
		t.Fatalf("after the down the Blacksmith is %+v, want %+v", got, want)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, smithyArt); n != 0 {
		t.Fatalf("down left the Smithy asset")
	}
	run(down, "down rerun")

	// The up's refusals, from the Wood stall: moved, in other art, in a state
	// the Smithy has not got.
	exec(`UPDATE village_object SET x = 760 WHERE id = $1`, smithy)
	refused(up, "up with the Blacksmith moved", "is not at (752, 624)")
	exec(`UPDATE village_object SET x = 752, current_state = 'broken' WHERE id = $1`, smithy)
	refused(up, "up with an odd state", "a state the Smithy has not got")
	exec(`UPDATE village_object SET current_state = 'closed' WHERE id = $1`, smithy)
	exec(`INSERT INTO asset (id, name, category) VALUES ('019e0000-0000-7000-8000-00000000a264', 'Other', 'structure')`)
	exec(`UPDATE village_object SET asset_id = '019e0000-0000-7000-8000-00000000a264' WHERE id = $1`, smithy)
	refused(up, "up from other art", "art other than the Wood stall")
	exec(`UPDATE village_object SET asset_id = $2 WHERE id = $1`, smithy, woodArt)

	// From the closed state the up converts and keeps it closed.
	run(up, "up from closed")
	if got, want := where(), (placed{smithyArt, 752, 624, "closed"}); got != want {
		t.Fatalf("after the up from closed the Blacksmith is %+v, want %+v", got, want)
	}
}
