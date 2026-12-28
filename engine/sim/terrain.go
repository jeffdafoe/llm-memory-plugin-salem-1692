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
// The terrain is a grid of bytes (one byte per tile) loaded once at startup as
// reference state. How large it is and where it lies belongs to the village (Area).

const (
	// TileSize is world pixels per tile. Both client and engine assume
	// this — coordinate math runs in tile units after dividing by it.
	TileSize = 32.0

	// World (0,0) is tile (PadX, PadY), in every village and for ever: they are how
	// tiles are numbered, and not the size of anything. A map that grows to the north
	// or the west gets numbers below 0 (LLM-1611).
	PadX = 100
	PadY = 136

	// StartMapW / StartMapH are the size of the starter village that a new install
	// gets, and of the villages in tests. A village that runs has a size of its own:
	// ask its Terrain.
	StartMapW = 260
	StartMapH = 204
)

// MaxMapTiles and MaxMapSide are the largest land that a village can have: about five
// times the starter village. What sets it is a search for a way that there is not, which
// looks at the whole land while the world waits. For so many tiles it took 20 ms on a
// desktop, and 85 ms for four times as many (LLM-1611). A client needs about 0.25 s there
// for new land.
const (
	MaxMapTiles = 512 * 512
	MaxMapSide  = 1024
)

// StartArea is where the land of the starter village lies.
func StartArea() Area { return Area{W: StartMapW, H: StartMapH} }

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

// Terrain is the land of a village: where it lies, and the type of each tile.
//
// It is never changed in place: HTTP readers hold it outside the world goroutine
// (Snapshot.Terrain). SetTerrain puts a new one in its place.
type Terrain struct {
	// Area without a name of its own is Go's embedding: t.W, t.Has(x, y) and the others
	// can be used on the terrain itself.
	Area
	Data []byte // one byte per tile, row by row, Area.Size() of them
}

// Where is the area of the land. A village without land has the starter village's, so that
// what is placed there before the land is painted has a map to be on.
func (t *Terrain) Where() Area {
	if t == nil {
		return StartArea()
	}
	return t.Area
}

// At is the type of a tile. ok is false off the map, and in a village without land.
func (t *Terrain) At(x, y int) (tile byte, ok bool) {
	if t == nil || !t.Has(x, y) {
		return 0, false
	}
	return t.Data[t.Index(x, y)], true
}

// CheckSize refuses land of a size that no village can have.
func (a Area) CheckSize() error {
	// Each side first, so that the product fits into an int.
	if a.W < 1 || a.H < 1 || a.W > MaxMapSide || a.H > MaxMapSide || a.Size() > MaxMapTiles {
		return fmt.Errorf("%w: %d x %d tiles; a village has at most %d on a side and %d in all", ErrInvalidTerrain, a.W, a.H, MaxMapSide, MaxMapTiles)
	}
	return nil
}

// Whole reports whether there is land, with as many bytes as its size says.
func (t *Terrain) Whole() bool {
	return t != nil && t.W > 0 && t.H > 0 && len(t.Data) == t.Size()
}

// ErrInvalidTerrain is land that does not fit its own size or has an unknown tile.
var ErrInvalidTerrain = errors.New("invalid terrain")

// Validate checks land that comes from outside.
func (t *Terrain) Validate() error {
	if err := t.CheckSize(); err != nil {
		return err
	}
	if !t.Whole() {
		return fmt.Errorf("%w: %d tiles, want %d x %d", ErrInvalidTerrain, len(t.Data), t.W, t.H)
	}
	for i, b := range t.Data {
		if b < TerrainDirt || b > TerrainCleared {
			at := t.Tile(i)
			return fmt.Errorf("%w: tile (%d,%d) is %d", ErrInvalidTerrain, at.X, at.Y, b)
		}
	}
	return nil
}

// Version names the land by its content. An editor sends back the version he painted
// on, so that his save cannot undo somebody else's (LLM-1489). A village without land
// has the empty version. The client works out the same version (terrain_saver.gd).
//
// Where the land lies is part of it once the village has another area than it started
// with: the same bytes after a growth to the west and after one to the east are not the
// same land.
func (t *Terrain) Version() string {
	if t == nil {
		return ""
	}
	hash := sha256.New()
	hash.Write(t.Data)
	if t.Area != StartArea() {
		fmt.Fprintf(hash, "%d,%d,%d,%d", t.X, t.Y, t.W, t.H)
	}
	return hex.EncodeToString(hash.Sum(nil))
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
