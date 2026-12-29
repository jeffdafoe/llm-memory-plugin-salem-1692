package pg

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// road_blockage_integration_test.go — LLM-1629, real pg: the assets of the migration are the
// ones that the engine means, and what lies on a road is still there after a restart.

func TestRoadBlockageMigration_Integration(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	up, down := readMigrationsFile(t, "LLM-1629-road-blockage_up.sql"), readMigrationsFile(t, "LLM-1629-road-blockage_down.sql")
	check := func(what string, want int) {
		t.Helper()
		rows, err := f.Pool.Query(t.Context(), `SELECT a.id, a.name, a.is_obstacle, a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom,
			a.anchor_x * s.src_w * a.render_scale / 32, a.anchor_y * s.src_h * a.render_scale / 32
			FROM asset a JOIN asset_state s ON s.asset_id = a.id AND s.state = a.default_state WHERE a.category = 'road-blockage'`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			var id, name string
			var solid bool
			var l, r, top, b int
			var ax, ay float64 // from the frame's corner to the place where it stands, in tiles
			if err := rows.Scan(&id, &name, &solid, &l, &r, &top, &b, &ax, &ay); err != nil {
				t.Fatal(err)
			}
			n++
			if id == string(sim.RoadCutGrowthAssetID) {
				if solid {
					t.Errorf("%s: the stumps are in the way", what)
				}
				continue
			}
			kind := (&sim.VillageObject{AssetID: sim.AssetID(id)}).RoadBlockage()
			way, wide, across, first := "north to south", l+r+1, l, ax
			if top+b > 0 || strings.Contains(name, "west to east") {
				way, wide, across, first = "west to east", top+b+1, top, ay
			}
			if want := fmt.Sprintf("Road %s, %s, %d wide", kind, way, wide); name != want || !solid || kind == "" {
				t.Errorf("%s: %s is %q, solid %v, want %q", what, id, name, solid, want)
			}
			// Half a tile of the picture lies before the first tile of the road.
			if want := 1 + float64(across); first < want-0.001 || first > want+0.001 {
				t.Errorf("%s: %s stands %.3f tiles into its picture, want %.0f", what, name, first, want)
			}
		}
		if err := rows.Err(); err != nil || n != want {
			t.Errorf("%s: %d assets, want %d (%v)", what, n, want, err)
		}
	}
	check("fresh", 25)
	for _, step := range []struct {
		sql, what string
		want      int
	}{{up, "a rerun", 25}, {down, "taken back", 0}, {up, "again", 25}} {
		if _, err := f.Pool.Exec(t.Context(), step.sql); err != nil {
			t.Fatalf("%s: %v", step.what, err)
		}
		check(step.what, step.want)
	}
}

// Rows 7 to 9 of the walk table, on the land of a new village.
func TestIntegration_RoadBlockageOverRestarts(t *testing.T) {
	t.Parallel()
	v := &awayVillage{t: t, f: livingVillage(t)}
	v.repo = NewRepository(v.f.Pool)
	v.start()

	// A sign at each road that leaves the map.
	land := v.w.Terrain.Where()
	var signs []sim.VillageObjectID
	for _, side := range []sim.Side{sim.SideNorth, sim.SideEast, sim.SideSouth, sim.SideWest} {
		for _, run := range v.w.Terrain.EdgeRuns(side) {
			if run.Kind != "road" {
				continue
			}
			at := map[sim.Side]sim.TilePos{
				sim.SideNorth: {X: run.From, Y: land.Y + 7}, sim.SideSouth: {X: run.From, Y: land.Y + land.H - 8},
				sim.SideWest: {X: land.X + 7, Y: run.From}, sim.SideEast: {X: land.X + land.W - 8, Y: run.From},
			}[side]
			o := v.do(sim.CreateVillageObject(v.postAsset(), at.Center().X, at.Center().Y, "", "")).(sim.CreateObjectResult).Object
			v.do(sim.SetRoadSign(o.ID, []string{fmt.Sprintf("33333333-3333-4333-8333-%012d", len(signs))}, false, time.Now()))
			signs = append(signs, o.ID)
		}
	}
	if len(signs) < 2 {
		t.Fatalf("the village has %d roads", len(signs))
	}
	v.do(sim.SettleRoads(time.Now()))
	lies := func() map[sim.VillageObjectID]sim.TilePos {
		out := map[sim.VillageObjectID]sim.TilePos{}
		for id, o := range v.w.VillageObjects {
			if o.RoadBlockage() != "" {
				out[id] = o.Pos.Tile()
			}
		}
		return out
	}
	before := lies()
	if len(before) == 0 {
		t.Fatalf("nothing lies on any of the %d roads", len(signs))
	}
	t.Logf("%d of %d roads of a new village can be closed", len(before), len(signs))
	v.save("closed")
	v.start()
	if len(v.w.BlockedRoads) == 0 {
		t.Error("the signs do not know what lies there before the first tick")
	}
	v.do(sim.SettleRoads(time.Now()))
	after := lies()
	for id, at := range before {
		if after[id] != at {
			t.Errorf("%s lay at %v and is at %v", id, at, after[id])
		}
	}
	if len(after) != len(before) {
		t.Errorf("%d things lie on the roads, and %d did", len(after), len(before))
	}
	v.save("after a restart")
}

func (v *awayVillage) postAsset() sim.AssetID {
	v.t.Helper()
	for id, a := range v.w.Assets {
		if a.Name == "Wood Sign Post" {
			return id
		}
	}
	v.t.Fatal("no signpost in the catalog")
	return ""
}
