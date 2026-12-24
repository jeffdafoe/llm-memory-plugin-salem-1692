package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// Terrain — in-memory port of village_terrain.go data shape.
//
// The terrain is a fixed-size grid of bytes (one byte per tile) loaded
// once at startup as reference state. The client uses a pad offset to
// map world-pixel coords to internal grid coords (world (0,0) is at
// internal tile (PadX, PadY)).

const (
	// TileSize is world pixels per tile. Both client and engine assume
	// this — coordinate math runs in tile units after dividing by it.
	TileSize = 32.0

	// PadX / PadY map world (0,0) to internal tile (PadX, PadY).
	// Matches client-side terrain rendering offset. They go up when the
	// map grows to the west or the north (LLM-1526); no saved place depends on them
	// (VillageTile).
	PadX = 100
	PadY = 136

	// MapW / MapH are the internal grid dimensions in tiles. Matches the
	// terrain blob's expected byte count (MapW * MapH).
	MapW = 260
	MapH = 204
)

// Terrain types — one byte per tile in the data blob. Names mirror
// legacy's terrainCost branches.
const (
	TerrainDirt         byte = 1
	TerrainLightGrass   byte = 2
	TerrainDarkGrass    byte = 3
	TerrainCobblestone  byte = 4
	TerrainShallowWater byte = 5
	TerrainDeepWater    byte = 6
	TerrainRoughGrass   byte = 7 // uncut grass, as in the burying ground (LLM-1557)
	TerrainThickWoods   byte = 8 // the woods round the village: the client draws trees there and nobody walks in (LLM-1564)
	TerrainCleared      byte = 9 // sod off and earth turned, ready to build on: the house lots (LLM-1556)
)

// Terrain holds the raw per-tile terrain bytes. Data is row-major,
// length must equal MapW * MapH.
//
// It is never changed in place: HTTP readers hold it outside the world goroutine
// (Snapshot.Terrain). SetTerrain puts a new one in its place.
type Terrain struct {
	Data []byte // length MapW * MapH; one tile per byte
}

// ErrInvalidTerrain is land that does not fit the grid or has an unknown tile.
var ErrInvalidTerrain = errors.New("invalid terrain")

// Validate checks land that comes from outside.
func (t *Terrain) Validate() error {
	if len(t.Data) != MapW*MapH {
		return fmt.Errorf("%w: %d tiles, want %d", ErrInvalidTerrain, len(t.Data), MapW*MapH)
	}
	for i, b := range t.Data {
		if b < TerrainDirt || b > TerrainCleared {
			return fmt.Errorf("%w: tile (%d,%d) is %d", ErrInvalidTerrain, i%MapW, i/MapW, b)
		}
	}
	return nil
}

// Version names the land by its content. An editor sends back the version he painted
// on, so that his save cannot undo somebody else's (LLM-1489). A village without land
// has the empty version.
func (t *Terrain) Version() string {
	if t == nil {
		return ""
	}
	sum := sha256.Sum256(t.Data)
	return hex.EncodeToString(sum[:])
}

// SetTerrain puts new land under the village. Paths are found on the new land from the next walk on. It does not look at
// what stands on a tile. The caller has validated and stored the land.
func SetTerrain(t *Terrain) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			w.Terrain = t
			w.emit(&TerrainChanged{Version: t.Version(), At: time.Now().UTC()})
			return nil, nil
		},
	}
}

// GridPoint is an internal-grid tile coordinate (NOT world-pixel). Alias of
// the canonical TilePos (geom.go) — kept as a name during the coordinate-type
// migration so existing pathfinding call sites compile unchanged.
type GridPoint = TilePos

// PathPoint is a world-pixel waypoint along a broadcast path. Alias of the
// canonical WorldPos (geom.go).
type PathPoint = WorldPos

// WorldToTile converts a world-pixel (wx, wy) to internal-grid tile coords.
// Thin wrapper over WorldPos.Tile() (geom.go) — single source of the floor
// formula. Retained for the existing positional callers; new code can use the
// method directly.
func WorldToTile(wx, wy float64) GridPoint {
	return WorldPos{X: wx, Y: wy}.Tile()
}

// TileToWorld returns the CENTER of a tile in world-pixel coords. The center
// is what NPCs walk toward — keeps them visually on the tile. Thin wrapper
// over TilePos.Center() (geom.go).
func TileToWorld(g GridPoint) PathPoint {
	return g.Center()
}
