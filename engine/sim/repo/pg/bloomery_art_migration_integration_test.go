package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// bloomeryArtManifest is a painter's catalog manifest (tools/structure-art/
// bloomery.json and its siblings): what the art dictates for its catalog
// rows. The painter's --check holds the manifest to a fresh paint; this test
// holds the migrated rows to the manifest, so neither side can drift from
// the art without a failure.
type bloomeryArtManifest struct {
	AssetID     string  `json:"asset_id"`
	Name        string  `json:"name"`
	SheetFile   string  `json:"sheet_file"`
	Sheet       string  `json:"sheet"`
	RenderScale float64 `json:"render_scale"`
	Frame       [2]int  `json:"frame"`
	AnchorPx    [2]int  `json:"anchor_px"`
	States      []struct {
		State string `json:"state"`
		SrcX  int    `json:"src_x"`
		SrcY  int    `json:"src_y"`
		SrcW  int    `json:"src_w"`
		SrcH  int    `json:"src_h"`
		Tag   string `json:"tag"`
	} `json:"states"`
	Light *struct {
		State   string `json:"state"`
		OffsetX int    `json:"offset_x"`
		OffsetY int    `json:"offset_y"`
	} `json:"light"`
}

// TestBloomeryArtMigration_Integration replays the LLM-1261 migration, which
// adds three catalog assets and places nothing. The fixture has already run
// the up on its empty database. This holds the rows it wrote to the
// painters' manifests and to the sheets on disk; checks that a rerun repairs
// hand edits (an asset column, a stray state, a stray tag, a corrupted light
// and a stray light); that the down refuses, changing nothing, while a
// placement or a rest default (asset_refresh_default, whose foreign key would
// cascade it away) uses one of the assets; and that the down then removes
// all three and the up brings them back.
func TestBloomeryArtMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1261-bloomery-art_up.sql"), read("LLM-1261-bloomery-art_down.sql")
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
	// lines runs a query of one text column and returns its rows joined, for
	// comparing whole sets of rows at once.
	lines := func(sql string, args ...any) string {
		t.Helper()
		rows, err := f.Pool.Query(ctx, sql, args...)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatalf("scan: %v", err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return strings.Join(out, "\n")
	}

	var manifests []bloomeryArtManifest
	for _, p := range []string{"tools/structure-art/bloomery.json", "tools/structure-art/ironmaster_cottage.json", "tools/landscape-art/bog_ore_pit.json"} {
		b, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			t.Fatalf("read the manifest %s: %v", p, err)
		}
		var m bloomeryArtManifest
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("parse the manifest %s: %v", p, err)
		}
		manifests = append(manifests, m)
	}
	ids := []any{manifests[0].AssetID, manifests[1].AssetID, manifests[2].AssetID}
	bloomery, cottage, pit := ids[0], ids[1], ids[2]

	// Each manifest's sheet on disk is its states' frames side by side, so a
	// state's rectangle can only point at art that is there.
	for _, m := range manifests {
		// The res:// path the catalog gives Godot must name this very file:
		// res:// is the client folder.
		if want := "client/" + strings.TrimPrefix(m.Sheet, "res://"); !strings.HasPrefix(m.Sheet, "res://") || m.SheetFile != want {
			t.Errorf("%s: sheet %q does not name the file %q", m.Name, m.Sheet, m.SheetFile)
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
		if cfg.Width != m.Frame[0]*len(m.States) || cfg.Height != m.Frame[1] {
			t.Errorf("%s is %dx%d, not %d frames of %dx%d", m.SheetFile, cfg.Width, cfg.Height, len(m.States), m.Frame[0], m.Frame[1])
		}
		for i, s := range m.States {
			if s.SrcX != i*m.Frame[0] || s.SrcY != 0 || s.SrcW != m.Frame[0] || s.SrcH != m.Frame[1] {
				t.Errorf("%s %s: the manifest's frame is not the %dth of the sheet", m.Name, s.State, i+1)
			}
		}
	}

	// check holds every row the migration writes from the art to the
	// manifests: the anchor (the manifest's frame px over the frame size,
	// the same division the migration's SQL does), the render scale, the
	// states, their tags and the lights' places.
	check := func(when string) {
		t.Helper()
		for _, m := range manifests {
			var name string
			var ax, ay, scale float64
			if err := f.Pool.QueryRow(ctx, `SELECT name, anchor_x, anchor_y, render_scale FROM asset WHERE id = $1`, m.AssetID).
				Scan(&name, &ax, &ay, &scale); err != nil {
				t.Fatalf("%s: read %s: %v", when, m.Name, err)
			}
			wantAX := float64(m.AnchorPx[0]) / float64(m.Frame[0])
			wantAY := float64(m.AnchorPx[1]) / float64(m.Frame[1])
			if name != m.Name || ax != wantAX || ay != wantAY || scale != m.RenderScale {
				t.Errorf("%s: %s is (%q, anchor %v,%v, scale %v), want (%q, anchor %v,%v, scale %v)",
					when, m.AssetID, name, ax, ay, scale, m.Name, wantAX, wantAY, m.RenderScale)
			}
			var want []string
			for _, s := range m.States {
				want = append(want, fmt.Sprintf("%s %s %d %d %d %d %s", s.State, m.Sheet, s.SrcX, s.SrcY, s.SrcW, s.SrcH, s.Tag))
			}
			sort.Strings(want)
			got := lines(`SELECT s.state || ' ' || s.sheet || ' ' || s.src_x || ' ' || s.src_y || ' ' || s.src_w || ' ' || s.src_h || ' '
			                     || coalesce(string_agg(x.tag, ',' ORDER BY x.tag), '')
			                FROM asset_state s LEFT JOIN asset_state_tag x ON x.state_id = s.id
			               WHERE s.asset_id = $1 GROUP BY s.id ORDER BY 1`, m.AssetID)
			if got != strings.Join(want, "\n") {
				t.Errorf("%s: %s states\n got %s\nwant %s", when, m.Name, got, strings.Join(want, "\n"))
			}
			wantLight := ""
			if m.Light != nil {
				wantLight = fmt.Sprintf("%s %d %d", m.Light.State, m.Light.OffsetX, m.Light.OffsetY)
			}
			// The cottage's manifest is the turned art's (LLM-1261-cottage-turn
			// moves its light); this migration writes the unturned light,
			// which the whole-light check below holds.
			if m.AssetID == cottage {
				wantLight = "lit 4 -18"
			}
			gotLight := lines(`SELECT s.state || ' ' || l.offset_x || ' ' || l.offset_y
			                     FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1 ORDER BY 1`, m.AssetID)
			if gotLight != wantLight {
				t.Errorf("%s: %s lights %q, want %q", when, m.Name, gotLight, wantLight)
			}
		}
		// The two lights whole, every column the migration authors.
		if got, want := lines(`SELECT s.asset_id::text || ' ' || s.state || ' ' || l.color || ' ' || l.radius || ' ' || l.energy || ' '
		                               || l.offset_x || ' ' || l.offset_y || ' ' || l.flicker_amplitude || ' ' || l.flicker_period_ms || ' ' || l.pair_offset_x
		                          FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
		                         WHERE s.asset_id IN ($1, $2, $3) ORDER BY 1`, ids...),
			ids[0].(string)+" lit #FFA050 150 1 -27 -6 0.18 900 0\n"+ids[1].(string)+" lit #FFB872 110 1 4 -18 0.1 1500 0"; got != want {
			t.Errorf("%s: lights\n got %s\nwant %s", when, got, want)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id IN ($1, $2, $3) AND slot_name = 'debris'`, ids...); n != 2 {
			t.Errorf("%s: %d debris slots, want one on each building", when, n)
		}
		// What the game does with them, which the manifests do not carry:
		// the pit shows its ore first, and is walkable with no footprint; the
		// Bloomery keeps its worker in sight, the cottage does not; both
		// buildings are obstacles with their door on the front row.
		if n := count(`SELECT count(*) FROM asset WHERE id = $1 AND default_state = 'stocked' AND NOT is_obstacle
		                AND footprint_left = 0 AND footprint_right = 0 AND footprint_top = 0 AND footprint_bottom = 0
		                AND door_offset_x IS NULL AND door_offset_y IS NULL`, pit); n != 1 {
			t.Errorf("%s: the pit's asset row is not as authored", when)
		}
		if n := count(`SELECT count(*) FROM asset WHERE is_obstacle AND default_state = 'default' AND (door_offset_x, door_offset_y) = (-1, 1)
		                AND ((id = $1 AND visible_when_inside AND (footprint_left, footprint_right, footprint_top, footprint_bottom) = (3, 3, 4, 1))
		                  OR (id = $2 AND NOT visible_when_inside AND (footprint_left, footprint_right, footprint_top, footprint_bottom) = (3, 2, 4, 1)))`,
			bloomery, cottage); n != 2 {
			t.Errorf("%s: the buildings' footprints, doors and visible_when_inside are not as authored", when)
		}
	}

	// The fixture replayed every up, the cottage turn (a later migration)
	// included. Undo the turn once, so this test holds what slice 2 itself
	// writes: the cottage's door (-1, 1) and light (4, -18).
	run(read("LLM-1261-cottage-turn_down.sql"), "undo the cottage turn")
	check("fresh database")
	run(up, "rerun")
	check("rerun")

	// Hand edits the rerun must undo: an asset column, a stray state, a
	// stray tag, the lit light corrupted in every column, a light on a
	// default state.
	exec(`UPDATE asset SET footprint_left = 9, name = 'Forge', render_scale = 2, layer = 'ground', is_passage = true WHERE id = $1`, bloomery)
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'stray', 'res://x.png', 0, 0, 1, 1, 1, 0)`, pit)
	exec(`INSERT INTO asset_state_tag (state_id, tag) SELECT id, 'rotatable' FROM asset_state WHERE asset_id = $1 AND state = 'lit'`, cottage)
	exec(`UPDATE asset_state_light l SET color = '#000000', radius = 1, energy = 3, offset_x = 0, offset_y = 0,
	             flicker_amplitude = 0, flicker_period_ms = 0, pair_offset_x = 40
	        FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = $1 AND s.state = 'lit'`, bloomery)
	exec(`INSERT INTO asset_state_light (state_id, color, radius) SELECT id, '#FFFFFF', 50 FROM asset_state WHERE asset_id = $1 AND state = 'default'`, cottage)
	run(up, "up over hand edits")
	check("up over hand edits")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1 AND footprint_left = 3 AND name = 'Bloomery' AND layer = 'objects' AND NOT is_passage`, bloomery); n != 1 {
		t.Errorf("the up did not repair the Bloomery's hand edit")
	}

	// snapshot is the rows the down could change, whole, to show a refused
	// down changed nothing (check, run after it, covers the rest).
	snapshot := func() string {
		return lines(`SELECT 'a ' || a::text FROM asset a WHERE id IN ($1, $2, $3)
		              UNION ALL SELECT 's ' || s::text FROM asset_state s WHERE asset_id IN ($1, $2, $3)
		              UNION ALL SELECT 'r ' || r::text FROM asset_refresh_default r WHERE asset_id IN ($1, $2, $3)
		              UNION ALL SELECT 'o ' || o.id::text || ' ' || o.asset_id::text FROM village_object o WHERE asset_id IN ($1, $2, $3)
		              ORDER BY 1`, ids...)
	}
	refused := func(name, want string) {
		t.Helper()
		before := snapshot()
		if _, err := f.Pool.Exec(ctx, down); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := snapshot(); after != before {
			t.Errorf("%s: the refused down changed %s to %s", name, before, after)
		}
		check(name)
	}

	// A placement in one of the assets stops the down.
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('11111111-1261-4000-8000-000000000001', 0, 0, $1, 'stocked')`, pit)
	refused("down with a pit placed", "a placement stands in")
	exec(`DELETE FROM village_object WHERE id = '11111111-1261-4000-8000-000000000001'`)

	// So does a rest default with no placement (slice 3 rolled back out of
	// order): its ON DELETE CASCADE would take it silently. The replay's own
	// slice 3 (LLM-1261-smelting) gives the pit one; add one only if a later
	// change has taken that away.
	exec(`INSERT INTO asset_refresh_default (asset_id, amount, gather_item, available_quantity, max_quantity)
		SELECT $1::uuid, 0, 'bog_ore', 4, 4
		WHERE NOT EXISTS (SELECT 1 FROM asset_refresh_default WHERE asset_id = $1::uuid AND attribute IS NULL AND gather_item = 'bog_ore')`, pit)
	refused("down with a rest default", "a rest default (asset_refresh_default)")
	exec(`DELETE FROM asset_refresh_default WHERE asset_id = $1`, pit)

	run(down, "down")
	if n := count(`SELECT count(*) FROM asset WHERE id IN ($1, $2, $3)`, ids...); n != 0 {
		t.Errorf("down left %d of the assets", n)
	}
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id IN ($1, $2, $3)`, ids...); n != 0 {
		t.Errorf("down left %d states", n)
	}
	if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id IN ($1, $2, $3)`, ids...); n != 0 {
		t.Errorf("down left %d slots", n)
	}
	run(down, "down again")
	run(up, "up after the down")
	check("up after the down")
}
