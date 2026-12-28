package pg

import (
	"context"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// villageWithYards is the starter village with the burying ground and the house lots
// in it, made by their own migrations where the Church and the mansion stood, as in our
// own village. The starter file is older than both.
func villageWithYards(t *testing.T) *integrationFixture {
	t.Helper()
	f := livingVillage(t)
	if n := count(t, f, `SELECT count(*) FROM structure WHERE id IN ('`+buryingGate+`', '`+lotsGate+`')`); n != 0 {
		t.Fatal("starter.sql has the yards now: use livingVillage in place of villageWithYards")
	}
	execAll(t, f,
		`INSERT INTO asset (id, name, category, is_obstacle, footprint_left, footprint_right, footprint_top) VALUES
		   ('`+buryingChurchArt+`', 'Blue Monastery', 'structure', true, 6, 5, 19), ('`+lotsCastle+`', 'Blue Castle', 'structure', true, 10, 9, 11)`,
		`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h) VALUES
		   ('`+buryingChurchArt+`', 'default', '/tilesets/church.png', 0, 0, 1, 1), ('`+lotsCastle+`', 'default', '/tilesets/castle.png', 0, 0, 1, 1)`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, placed_by) VALUES
		   ('`+buryingChurch+`', 4310.23, 476.86, '`+buryingChurchArt+`', 'Church', 'open', ''),
		   ('`+lotsMansion+`', 2441.72, 1145.72, '`+lotsCastle+`', 'Large Mansion', 'open', ''),
		   ('`+lotsGate+`', 2472.36, 1219.01, (SELECT id FROM asset WHERE name = 'High Stone Gate'), '', 'closed', '')`,
		`INSERT INTO structure (id, display_name) VALUES ('`+buryingChurch+`', 'Church'), ('`+lotsMansion+`', 'Large Mansion')`)
	// The land in the starter file has no moat any more, and the migration wants one.
	land := buryingLand(t, f)
	for _, at := range lotsMoat(t) {
		land[lotsCell(at[0], at[1])] = sim.TerrainDeepWater
	}
	if _, err := f.Pool.Exec(t.Context(), `UPDATE village_terrain SET data = $1`, land); err != nil {
		t.Fatal(err)
	}
	execAll(t, f, buryingSQL(t, "up"), lotsSQL(t, "up"),
		// It has run here, when there were no graves yet, and does its work only once.
		`DROP TABLE llm1563_stand`, readMigrationsFile(t, "LLM-1563-look-closely_up.sql"))
	return f
}

// The next starter village has the burying ground and the house lots in it, and a new
// install gets both whole: every piece and every tile of their ground in its place to the
// others, and a way in on foot. The stones have no words there, so they do not open.
func TestIntegration_NewInstallHasTheYardsWhole(t *testing.T) {
	live := villageWithYards(t)
	v := mustExport(t, live)
	f := newFixture(t)
	execAll(t, f, `INSERT INTO world_state (id, phase) VALUES (1, 'day') ON CONFLICT DO NOTHING`, string(v.SQL))
	was, err := LoadWorld(t.Context(), NewRepository(live.Pool), false)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := LayVillageOut(t.Context(), f.Pool, 21)
	if err != nil {
		t.Fatal(err)
	}
	w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
	if err != nil {
		t.Fatal(err)
	}
	grid, err := sim.NewWalkGrid(w.Terrain, w.Assets, w.VillageObjects)
	if err != nil {
		t.Fatal(err)
	}
	reached := map[sim.TilePos]bool{}
	start := layout.Square.Add(sim.TileOffset{DY: 3})
	for queue := []sim.TilePos{start}; len(queue) > 0; queue = queue[1:] {
		for _, d := range []sim.TileOffset{{DX: 1}, {DX: -1}, {DY: 1}, {DY: -1}} {
			if n := queue[0].Add(d); !reached[n] && grid.CanWalk(n.X, n.Y) {
				reached[n] = true
				queue = append(queue, n)
			}
		}
	}

	for _, yard := range []struct {
		name, gate, category string
		pieces               int
		ground               byte
		tiles                int
		road                 []sim.VillageTile // through the gate, half of it new and half its own
	}{
		{"Burying Ground", buryingGate, "burying-ground", 32, sim.TerrainRoughGrass, 146,
			[]sim.VillageTile{{X: 133, Y: 22}, {X: 134, Y: 22}, {X: 133, Y: 21}, {X: 134, Y: 21}}},
		{"House Lots", lotsGate, "survey", lotsStakes, sim.TerrainCleared, lotsCleared,
			[]sim.VillageTile{{X: 77, Y: 22}, {X: 78, Y: 22}, {X: 77, Y: 23}, {X: 78, Y: 23}}},
	} {
		gate := sim.VillageObjectID(yard.gate)
		if s := w.Structures[sim.StructureID(gate)]; s == nil || s.DisplayName != yard.name {
			t.Errorf("%s: no place of that name in the new village", yard.name)
			continue
		}
		from, to := was.VillageObjects[gate].Pos, w.VillageObjects[gate].Pos
		pieces := 0
		for id, o := range was.VillageObjects {
			if was.Assets[o.AssetID].Category != yard.category {
				continue
			}
			n := w.VillageObjects[id]
			if n == nil || (sim.WorldPos{X: o.Pos.X + to.X - from.X, Y: o.Pos.Y + to.Y - from.Y}).Dist(n.Pos) > 0.01 {
				t.Errorf("%s: piece %s is not in its place", yard.name, id)
				continue
			}
			pieces++
		}
		dx, dy := to.Tile().X-from.Tile().X, to.Tile().Y-from.Tile().Y
		tiles, all := 0, 0
		for i, tile := range was.Terrain.Data {
			if tile == yard.ground && w.Terrain.Data[i+dy*sim.StartMapW+dx] == yard.ground {
				tiles++
			}
			if w.Terrain.Data[i] == yard.ground {
				all++
			}
		}
		if pieces != yard.pieces || tiles != yard.tiles || all != yard.tiles {
			t.Errorf("%s: %d pieces and %d tiles in place, %d tiles in all; want %d and %d", yard.name, pieces, tiles, all, yard.pieces, yard.tiles)
		}
		for _, at := range yard.road {
			at := at.Grid().Add(sim.TileOffset{DX: dx, DY: dy})
			if v := w.Terrain.Data[at.Y*sim.StartMapW+at.X]; v != sim.TerrainDirt && v != sim.TerrainCobblestone {
				t.Errorf("%s: the road does not run in at the gate", yard.name)
				break
			}
		}
		o := w.VillageObjects[gate]
		x, y := sim.EffectiveLoiterOffset(o, w.Assets[o.AssetID])
		if pin := o.Pos.Tile().Add(sim.TileOffset{DX: x, DY: y}); !reached[pin] {
			t.Errorf("%s: no way on foot to where its visitors stand", yard.name)
		}
	}
	graves := column(t, f, `SELECT object_id::text FROM object_look`)
	if len(graves) != 14 {
		t.Errorf("%d graves have a look, want 14", len(graves))
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go w.Run(ctx)
	if _, err := w.Send(sim.Command{Fn: func(*sim.World) (any, error) { return nil, nil }}); err != nil { // published by now
		t.Fatal(err)
	}
	for _, id := range graves {
		if w.Published().CanLook(sim.VillageObjectID(id)) {
			t.Errorf("grave %s opens, with no words on it", id)
		}
	}
}
