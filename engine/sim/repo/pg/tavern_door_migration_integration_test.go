package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTavernDoorMigration_Integration replays LLM-1225 (the Tavern's door to
// the east end) over a seeded Tavern placement and torch where LLM-1224 left
// them. The fixture migrates an empty database, where neither exists.
func TestTavernDoorMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1225-tavern-door_up.sql"), read("LLM-1225-tavern-door_down.sql")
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
		tavernArt = "c0931ece-b4ae-4e51-9ba8-a095b7687300"
		tavern    = "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
		torch     = "019d9d15-a920-711b-a921-b561807542d2"
	)
	type state struct {
		doorX, doorY, slotX, slotY, pinX, pinY int
		torchX, torchY                         float64
	}
	read3 := func() state {
		t.Helper()
		var s state
		if err := f.Pool.QueryRow(ctx, `SELECT door_offset_x, door_offset_y FROM asset WHERE id = $1`, tavernArt).Scan(&s.doorX, &s.doorY); err != nil {
			t.Fatalf("read the asset: %v", err)
		}
		if err := f.Pool.QueryRow(ctx, `SELECT offset_x, offset_y FROM asset_slot WHERE asset_id = $1 AND slot_name = 'debris'`, tavernArt).Scan(&s.slotX, &s.slotY); err != nil {
			t.Fatalf("read the slot: %v", err)
		}
		if err := f.Pool.QueryRow(ctx, `SELECT loiter_offset_x, loiter_offset_y FROM village_object WHERE id = $1`, tavern).Scan(&s.pinX, &s.pinY); err != nil {
			t.Fatalf("read the Tavern: %v", err)
		}
		if err := f.Pool.QueryRow(ctx, `SELECT x, y FROM village_object WHERE id = $1`, torch).Scan(&s.torchX, &s.torchY); err != nil {
			t.Fatalf("read the torch: %v", err)
		}
		return s
	}
	after := state{1, 1, -8, 52, -1, 2, 1424, 720}
	before := state{-3, 0, -48, 28, -4, 1, 1488, 720}

	// The world as LLM-1224 left it.
	run(down, "down")
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, loiter_offset_x, loiter_offset_y)
	      VALUES ($1, 1520, 656, $2, 'default', -4, 1)`, tavern, tavernArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ($1, 1488, 720, $2)`, torch, tavernArt)
	if got := read3(); got != before {
		t.Fatalf("seed = %+v, want %+v", got, before)
	}
	for pass := 1; pass <= 2; pass++ {
		run(up, "up")
		if got := read3(); got != after {
			t.Errorf("pass %d: %+v, want %+v", pass, got, after)
		}
	}
	run(down, "down")
	if got := read3(); got != before {
		t.Errorf("down: %+v, want %+v", got, before)
	}

	// A pin edited since is kept on the way down; the torch still goes back.
	run(up, "up")
	exec(`UPDATE village_object SET loiter_offset_x = 0, loiter_offset_y = 3 WHERE id = $1`, tavern)
	run(down, "down with the pin edited")
	if got := read3(); got.pinX != 0 || got.pinY != 3 || got.torchX != 1488 || got.torchY != 720 {
		t.Errorf("down with the pin edited: pin (%d, %d), torch (%v, %v); want the pin kept at (0, 3) and the torch back at (1488, 720)", got.pinX, got.pinY, got.torchX, got.torchY)
	}
	exec(`UPDATE village_object SET loiter_offset_x = -4, loiter_offset_y = 1 WHERE id = $1`, tavern)

	// The lit light moves with the lantern, and back.
	light := func() (x, y, pair int) {
		t.Helper()
		if err := f.Pool.QueryRow(ctx, `SELECT l.offset_x, l.offset_y, l.pair_offset_x FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
		                                 WHERE s.asset_id = $1 AND s.state = 'lit'`, tavernArt).Scan(&x, &y, &pair); err != nil {
			t.Fatalf("read the light: %v", err)
		}
		return
	}
	run(up, "up")
	if x, y, pair := light(); x != -30 || y != -40 || pair != 40 {
		t.Errorf("up: light (%d, %d) pair %d, want (-30, -40) pair 40", x, y, pair)
	}
	run(down, "down")
	if x, y, pair := light(); x != -20 || y != -40 || pair != 50 {
		t.Errorf("down: light (%d, %d) pair %d, want (-20, -40) pair 50", x, y, pair)
	}

	// A torch moved elsewhere since is left there, both ways.
	exec(`UPDATE village_object SET x = 1300, y = 800 WHERE id = $1`, torch)
	run(up, "up with the torch moved")
	if got := read3(); got.torchX != 1300 || got.torchY != 800 {
		t.Errorf("up moved a torch moved since to (%v, %v)", got.torchX, got.torchY)
	}
	run(down, "down with the torch moved")
	if got := read3(); got.torchX != 1300 || got.torchY != 800 {
		t.Errorf("down moved a torch moved since to (%v, %v)", got.torchX, got.torchY)
	}

	// A visitors' pin set to something else stops the up, which changes nothing.
	exec(`UPDATE village_object SET loiter_offset_x = 5, loiter_offset_y = 5 WHERE id = $1`, tavern)
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), "visitors' pin") {
		t.Errorf("up with the pin moved: err = %v, want the refusal", err)
	}
	if got := read3(); got.doorX != -3 || got.doorY != 0 {
		t.Errorf("refused up changed the door tile to (%d, %d)", got.doorX, got.doorY)
	}
}
