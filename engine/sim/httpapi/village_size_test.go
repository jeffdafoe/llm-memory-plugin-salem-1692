package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

// Villages of different size run at the same time with the same code (LLM-1611). In each
// one a player walks to the first and to the last tile of the land, and what is asked for
// one tile further is refused.
func TestVillagesOfDifferentSize(t *testing.T) {
	for _, land := range []sim.Area{
		sim.StartArea(),
		{X: -40, Y: -30, W: 230, H: 210}, // grown to the north and the west
		{X: 90, Y: 120, W: 60, H: 50},    // small, and tile (0,0) is not on it
		{X: 0, Y: 100, W: 512, H: 60},    // wider than ours
	} {
		t.Run(fmt.Sprintf("%dx%d", land.W, land.H), func(t *testing.T) {
			t.Parallel()
			w := seededWorld(t)
			seedAdmin(t, w, "the-player", "tester")
			first, last := land.Tile(0), land.Tile(land.Size()-1)
			grass := &sim.Terrain{Area: land, Data: bytes.Repeat([]byte{sim.TerrainLightGrass}, land.Size())}
			if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
				world.Terrain = grass
				clear(world.VillageObjects) // the seeded one stands off the small land
				world.Actors["the-player"].Pos = sim.TilePos{X: 110, Y: 140}
				return nil, nil
			}}); err != nil {
				t.Fatal(err)
			}
			srv, writer := NewServer(w, okAuth{}), &stubTerrainWriter{}
			srv.SetTerrainWriter(writer)

			dto := loadTerrain(t, srv)
			if got := (sim.Area{X: dto.FirstX, Y: dto.FirstY, W: dto.MapW, H: dto.MapH}); got != land || dto.PadX != sim.PadX || dto.PadY != sim.PadY {
				t.Errorf("the client is told of the land %+v and world (0,0) on tile (%d,%d)", got, dto.PadX, dto.PadY)
			}

			// To the corners and back in.
			now := time.Now().UTC()
			for _, to := range []sim.TilePos{first, last} {
				move := func(at sim.TilePos) int {
					return post(t, srv, "/api/village/pc/move", fmt.Sprintf(`{"destination":{"kind":"position","position":{"x":%d,"y":%d}}}`, at.X, at.Y)).Code
				}
				if code := move(to); code != http.StatusOK && code != http.StatusAccepted {
					t.Fatalf("a walk to %v: status %d", to, code)
				}
				there := false
				for range land.W + land.H + 400 {
					now = now.Add(time.Second)
					if _, err := w.Send(sim.EvaluateLocomotion(now)); err != nil {
						t.Fatal(err)
					}
					if there = w.Published().Actors["the-player"].Pos == to; there {
						break
					}
				}
				if !there {
					t.Fatalf("on the way to %v he got to %v", to, w.Published().Actors["the-player"].Pos)
				}
				for _, off := range []sim.TilePos{{X: first.X - 1, Y: to.Y}, {X: to.X, Y: first.Y - 1}, {X: last.X + 1, Y: to.Y}, {X: to.X, Y: last.Y + 1}} {
					if code := move(off); code != http.StatusUnprocessableEntity {
						t.Errorf("a walk to %v, off the land: status %d", off, code)
					}
				}
			}

			// An object, at the pixels of a tile.
			place := func(at sim.TilePos) int {
				px := at.Center()
				return doReq(t, srv, http.MethodPost, "/api/village/admin/object/create", fmt.Sprintf(`{"asset_id":"asset-y","x":%f,"y":%f}`, px.X, px.Y)).Code
			}
			for _, at := range []sim.TilePos{{X: first.X, Y: first.Y + 5}, {X: last.X, Y: last.Y - 5}} {
				if code := place(at); code != http.StatusOK {
					t.Errorf("an object on %v: status %d", at, code)
				}
			}
			if code := place(sim.TilePos{X: first.X - 1, Y: first.Y}); code != http.StatusUnprocessableEntity {
				t.Errorf("an object west of the land: status %d", code)
			}

			var list VillageMapDTO
			if err := json.Unmarshal(get(t, srv, "/api/village/map").Body.Bytes(), &list); err != nil {
				t.Fatal(err)
			}
			if want := (villagemap.Rect{X: land.X, Y: land.Y, W: land.W, H: land.H}); list.Picture.Part != want || list.FirstX != land.X || list.FirstY != land.Y || list.MapW != land.W || list.MapH != land.H {
				t.Errorf("the map shows %+v, want %+v", list, want)
			}

			// Painting has the size of this village.
			save := func(a sim.Area, base string) int {
				data := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{sim.TerrainDirt}, a.Size()))
				return doReq(t, srv, http.MethodPut, "/api/village/terrain", fmt.Sprintf(`{"width":%d,"height":%d,"data":%q,"base":%q}`, a.W, a.H, data, base)).Code
			}
			other := sim.Area{W: land.W, H: land.H + 1}
			if code := save(other, dto.Version); code != http.StatusBadRequest {
				t.Errorf("land of another size, painted on this version: status %d", code)
			}
			if code := save(other, "older"); code != http.StatusConflict {
				t.Errorf("land of another size, painted on another version: status %d", code)
			}
			if code := save(land, dto.Version); code != http.StatusOK {
				t.Errorf("land of this size: status %d", code)
			}
			if after := loadTerrain(t, srv); after.FirstX != land.X || after.FirstY != land.Y || after.Version == dto.Version || len(writer.saved) != 1 {
				t.Errorf("after the save the land begins at (%d,%d), saved %d times", after.FirstX, after.FirstY, len(writer.saved))
			}
		})
	}
}
