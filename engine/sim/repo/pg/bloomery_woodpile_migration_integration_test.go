package pg

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestBloomeryWoodpileMigration_Integration replays LLM-1383, which adds the
// Bloomery Woodpile asset (the firewood cut out of the Bloomery's art) and
// moves the ironmaster's live "Furnace Wood Pile" onto it. The fixture has
// already run the up on a database with no placements, so the first check is
// the catalog alone. Then a pile is placed as it stands live (Wood Pile
// (Large) at (3216, 304), with its own stock row) and this checks that the up
// moves it onto the new asset at (3251, 271) and leaves its name, owner and
// stock alone; that a rerun repairs hand edits; that the down refuses,
// changing nothing, while another placement uses the asset; and that the
// down puts the pile back and takes the asset out.
func TestBloomeryWoodpileMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	root := filepath.Dir(dir)
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(b)
	}
	up, down := read("LLM-1383-bloomery-woodpile_up.sql"), read("LLM-1383-bloomery-woodpile_down.sql")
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
	text := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}

	// The painter's manifest is what the art dictates; the rows must match it.
	b, err := os.ReadFile(filepath.Join(root, "tools/structure-art/bloomery_woodpile.json"))
	if err != nil {
		t.Fatalf("read the manifest: %v", err)
	}
	var m bloomeryArtManifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("parse the manifest: %v", err)
	}
	// The full pile is this asset's one look; the low and the empty one beside it on the
	// sheet belong to Furnace Firewood (LLM-1529).
	if len(m.States) != 3 || m.States[0].State != "default" || m.States[0].SrcX != 0 || m.States[0].Tag != "" || m.Light != nil {
		t.Fatalf("the manifest is not three plain states, the full one first: %+v", m)
	}
	fh, err := os.Open(filepath.Join(root, m.SheetFile))
	if err != nil {
		t.Fatalf("open %s: %v", m.SheetFile, err)
	}
	cfg, err := png.DecodeConfig(fh)
	fh.Close()
	if err != nil {
		t.Fatalf("read %s: %v", m.SheetFile, err)
	}
	if cfg.Width != len(m.States)*m.Frame[0] || cfg.Height != m.Frame[1] || "client/"+strings.TrimPrefix(m.Sheet, "res://") != m.SheetFile {
		t.Errorf("%s is %dx%d at %q, want %d frames of %dx%d named by the sheet", m.SheetFile, cfg.Width, cfg.Height, m.Sheet, len(m.States), m.Frame[0], m.Frame[1])
	}
	woodpile := m.AssetID
	const (
		large = "74881601-00fd-4c07-898b-a9d3c155b4cc"
		pile  = "e726445c-0495-451b-9b0d-180695681d59"
		other = "11111111-1383-4000-8000-000000000001"
		owner = "11111111-1383-4000-8000-000000000002"
	)

	// catalog is the new asset's rows, whole, as one string.
	catalog := func() string {
		return text(`SELECT concat_ws(' | ',
		                (SELECT concat_ws(' ', name, category, default_state, anchor_x, anchor_y, layer, is_obstacle,
		                                  footprint_left, footprint_right, footprint_top, footprint_bottom, render_scale)
		                   FROM asset WHERE id = $1),
		                (SELECT string_agg(concat_ws(' ', state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate), ',')
		                   FROM asset_state WHERE asset_id = $1),
		                (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = $1),
		                (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1),
		                (SELECT count(*) FROM asset_slot WHERE asset_id = $1),
		                (SELECT string_agg(concat_ws(' ', coalesce(attribute, '-'), amount, available_quantity, max_quantity,
		                                             refresh_mode, refresh_period_hours, gather_item), ',')
		                   FROM asset_refresh_default WHERE asset_id = $1))`, woodpile)
	}
	s := m.States[0]
	wantCatalog := strings.Join([]string{
		strings.Join([]string{m.Name, "prop", "default",
			strconv.FormatFloat(float64(m.AnchorPx[0])/float64(m.Frame[0]), 'g', -1, 64), strconv.FormatFloat(float64(m.AnchorPx[1])/float64(m.Frame[1]), 'g', -1, 64),
			"objects", "f", "0", "0", "0", "0", strconv.FormatFloat(m.RenderScale, 'g', -1, 64)}, " "),
		strings.Join([]string{s.State, m.Sheet, strconv.Itoa(s.SrcX), strconv.Itoa(s.SrcY), strconv.Itoa(s.SrcW), strconv.Itoa(s.SrcH), "1", "0"}, " "),
		"0", "0", "0",
		"- 0 10 10 periodic 24 firewood",
	}, " | ")
	checkCatalog := func(when string) {
		t.Helper()
		if got := catalog(); got != wantCatalog {
			t.Errorf("%s: the catalog rows\n got %s\nwant %s", when, got, wantCatalog)
		}
	}
	// placed is the pile's row and its whole stock row: the columns this
	// migration writes and the ones it must leave alone. NULLs show as '-'.
	placed := func() string {
		return text(`SELECT concat_ws(' ', o.asset_id, o.x, o.y, o.current_state, o.display_name, coalesce(o.owner_actor_id::text, '-'),
		                    coalesce(r.attribute, '-'), r.amount, r.available_quantity, r.max_quantity, r.refresh_mode,
		                    r.refresh_period_hours, to_char(r.last_refresh_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'), coalesce(r.dwell_amount::text, '-'), r.gather_item)
		               FROM village_object o LEFT JOIN object_refresh r ON r.object_id = o.id WHERE o.id = $1`, pile)
	}
	// snapshot is every row a refused run could touch, whole, to show it
	// changed nothing.
	snapshot := func() string {
		return text(`SELECT concat_ws(' | ',
		                (SELECT string_agg(o::text, ',' ORDER BY o.id) FROM village_object o WHERE o.asset_id IN ($1, $2)),
		                (SELECT string_agg(s::text, ',' ORDER BY s.id) FROM asset_state s WHERE s.asset_id IN ($1, $2)),
		                (SELECT string_agg(a::text, ',' ORDER BY a.id) FROM asset a WHERE a.id IN ($1, $2)))`, woodpile, large)
	}
	refused := func(sql, name, want string) {
		t.Helper()
		before := snapshot()
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := snapshot(); after != before {
			t.Errorf("%s: the refused run changed\n%s\nto\n%s", name, before, after)
		}
	}

	checkCatalog("fresh database")

	// The pile as it stands live: in Wood Pile (Large), owned by the
	// ironmaster, its stock part used. A schema-only database may not have
	// that asset (LLM-968o only touches it where it exists), so give it a
	// minimal row and its one state.
	exec(`INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer)
	      VALUES ($1, 'Wood Pile (Large)', 'prop', 'default', 0.5, 0.85, 'objects') ON CONFLICT (id) DO NOTHING`, large)
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'default', 'res://assets/trees/wood-pile.png', 0, 0, 64, 64, 1, 0) ON CONFLICT (asset_id, state) DO NOTHING`, large)
	exec(`INSERT INTO actor (id, display_name, current_x, current_y) VALUES ($1, 'Malcolm Reid', 0, 0)`, owner)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, display_name, owner_actor_id)
	      VALUES ($1, 3216, 304, $2, 'default', 'Furnace Wood Pile', $3)`, pile, large, owner)
	exec(`INSERT INTO object_refresh (object_id, attribute, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, last_refresh_at, gather_item)
	      VALUES ($1, NULL, 0, 2, 4, 'periodic', 24, '2026-12-17 15:03:58+00', 'firewood')`, pile)
	stock := " default Furnace Wood Pile " + owner + " - 0 2 4 periodic 24 2026-12-17 15:03:58 - firewood"
	if got, want := placed(), large+" 3216 304"+stock; got != want {
		t.Fatalf("the placed pile is %q, want %q", got, want)
	}
	moved := woodpile + " 3251 271" + stock

	run(up, "up with the pile placed")
	checkCatalog("up with the pile placed")
	if got := placed(); got != moved {
		t.Errorf("up: the pile is %q, want %q", got, moved)
	}
	run(up, "rerun")
	checkCatalog("rerun")
	if got := placed(); got != moved {
		t.Errorf("rerun: the pile is %q, want %q", got, moved)
	}

	// Hand edits the rerun must undo: the pile dragged and showing a state
	// the asset does not have, an asset column, a stray state, a tag, a
	// light, a slot and a changed rest default.
	exec(`UPDATE village_object SET x = 3000, y = 200, current_state = 'stray' WHERE id = $1`, pile)
	exec(`UPDATE asset SET name = 'Logs', is_obstacle = true, footprint_left = 2 WHERE id = $1`, woodpile)
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'stray', 'res://x.png', 0, 0, 1, 1, 1, 0)`, woodpile)
	exec(`INSERT INTO asset_state_tag (state_id, tag) SELECT id, 'rotatable' FROM asset_state WHERE asset_id = $1 AND state = 'default'`, woodpile)
	exec(`INSERT INTO asset_state_light (state_id, color, radius) SELECT id, '#FFFFFF', 50 FROM asset_state WHERE asset_id = $1 AND state = 'default'`, woodpile)
	exec(`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 0, 0, $1)`, woodpile)
	exec(`UPDATE asset_refresh_default SET available_quantity = 2, max_quantity = 3 WHERE asset_id = $1`, woodpile)
	run(up, "up over hand edits")
	checkCatalog("up over hand edits")
	if got := placed(); got != moved {
		t.Errorf("up over hand edits: the pile is %q, want %q", got, moved)
	}

	// Another placement showing a hand-added state stops the up, which
	// would delete that state from under it.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'stray', 'res://x.png', 0, 0, 1, 1, 1, 0)`, woodpile)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ($1, 0, 0, $2, 'stray')`, other, woodpile)
	refused(up, "up with a placement in a hand-added state", "shows a state other than default")
	exec(`DELETE FROM village_object WHERE id = $1`, other)
	exec(`DELETE FROM asset_state WHERE asset_id = $1 AND state = 'stray'`, woodpile)

	// Another placement in the asset stops the down.
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ($1, 0, 0, $2, 'default')`, other, woodpile)
	refused(down, "down with another placement", "a placement other than the Furnace Wood Pile")
	checkCatalog("refused down")
	exec(`DELETE FROM village_object WHERE id = $1`, other)

	// So does Wood Pile (Large) without its default state: the pile would
	// go back to no art.
	exec(`UPDATE asset SET default_state = 'gone' WHERE id = $1`, large)
	refused(down, "down with no art to go back to", "has no art to go back to")
	exec(`UPDATE asset SET default_state = 'default' WHERE id = $1`, large)
	// And with no Wood Pile (Large) at all. Nothing places it now (the pile
	// was moved off it), so it can be taken out and put back.
	exec(`DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = $1`, large)
	exec(`DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = $1`, large)
	exec(`DELETE FROM asset_state WHERE asset_id = $1`, large)
	exec(`DELETE FROM asset_refresh_default WHERE asset_id = $1`, large)
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, large)
	exec(`DELETE FROM asset WHERE id = $1`, large)
	refused(down, "down with no Wood Pile (Large)", "has no art to go back to")
	exec(`INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer)
	      VALUES ($1, 'Wood Pile (Large)', 'prop', 'default', 0.5, 0.85, 'objects')`, large)
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'default', 'res://assets/trees/wood-pile.png', 0, 0, 64, 64, 1, 0)`, large)
	if got := placed(); got != moved {
		t.Errorf("refused downs: the pile is %q, want %q", got, moved)
	}

	run(down, "down")
	if got, want := placed(), large+" 3216 304"+stock; got != want {
		t.Errorf("down: the pile is %q, want %q", got, want)
	}
	if got := text(`SELECT concat_ws(' ', (SELECT count(*) FROM asset WHERE id = $1), (SELECT count(*) FROM asset_state WHERE asset_id = $1),
	                                      (SELECT count(*) FROM asset_refresh_default WHERE asset_id = $1))`, woodpile); got != "0 0 0" {
		t.Errorf("down left asset, states, rest defaults: %s", got)
	}
	run(down, "down again")
	run(up, "up after the down")
	checkCatalog("up after the down")
	if got := placed(); got != moved {
		t.Errorf("up after the down: the pile is %q, want %q", got, moved)
	}
}
