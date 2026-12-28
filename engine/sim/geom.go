package sim

import "math"

// geom.go — typed coordinate system for the village grid.
//
// See shared/notes/codebase/salem-engine-v2/coordinates for the full
// convention. The engine works in TWO coordinate spaces, kept distinct at the
// type level so mixing them is a COMPILE error rather than a silently-wrong
// runtime calc (the recurring tile-vs-pixel unit bug):
//
//   - TilePos  — a tile, counted from world (0,0): tile (0,0) has that point in its
//     north-west corner, and west and north of it the numbers are negative. This is
//     the space Actor.Pos, the WalkGrid, and pathfinding work in, and what is saved,
//     sent, drawn on the map and shown to people and agents (LLM-1611). There is no
//     other way to count tiles.
//   - WorldPos — a world-pixel coordinate. This is the space VillageObject.Pos
//     and the client wire use.
//
// The number of a tile never changes. Where the land of a village begins and how large
// it is belongs to the village, and it can grow on each side. So a tile number is not a
// place in the land's bytes: Area.Index gives that, and Area.Has says if a tile is on the
// map.
//
// You cannot subtract or compare across spaces directly; convert explicitly
// with WorldPos.Tile() / TilePos.Center(). The legacy free functions
// WorldToTile / TileToWorld now delegate to these methods (terrain.go) and the
// legacy point types GridPoint / Position / PathPoint are aliases of the
// canonical types (so existing call sites keep compiling during migration).

// TilePos is a tile, counted from world (0,0). A WorldPos.Tile() result is directly
// comparable to an actor's position and to a saved one.
type TilePos struct {
	X int
	Y int
}

// WorldPos is a world-pixel coordinate. The json tags match the retired
// PathPoint so anything that serialized a PathPoint serializes a WorldPos
// identically.
type WorldPos struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// TileOffset is a RELATIVE tile delta — e.g. an asset's door or loiter offset
// that combines with an absolute TilePos via Add. Distinct from TilePos so a
// relative offset can never be mistaken for an absolute position.
type TileOffset struct {
	DX int
	DY int
}

// Tile converts a world-pixel coordinate to the tile it lies on, flooring so
// any pixel within a tile's footprint maps to that tile. Matches the legacy
// WorldToTile exactly.
func (w WorldPos) Tile() TilePos {
	return TilePos{
		X: int(math.Floor(w.X / TileSize)),
		Y: int(math.Floor(w.Y / TileSize)),
	}
}

// Dist returns the Euclidean pixel distance between two world positions.
func (w WorldPos) Dist(o WorldPos) float64 {
	dx := w.X - o.X
	dy := w.Y - o.Y
	return math.Sqrt(dx*dx + dy*dy)
}

// Center returns the world-pixel CENTER of the tile — what actors walk toward,
// keeping them visually on the tile. Matches the legacy TileToWorld.
func (t TilePos) Center() WorldPos {
	return WorldPos{
		X: float64(t.X)*TileSize + TileSize/2,
		Y: float64(t.Y)*TileSize + TileSize/2,
	}
}

// Origin returns the world-pixel top-left corner of the tile.
func (t TilePos) Origin() WorldPos {
	return WorldPos{
		X: float64(t.X) * TileSize,
		Y: float64(t.Y) * TileSize,
	}
}

// Chebyshev returns the king's-move distance (max of the per-axis deltas) in
// tiles — the "within N tiles, diagonals included" metric loiter-pin and
// arrival resolution use.
func (t TilePos) Chebyshev(o TilePos) int {
	dx := absInt(t.X - o.X)
	dy := absInt(t.Y - o.Y)
	if dx > dy {
		return dx
	}
	return dy
}

// Manhattan returns the 4-direction grid distance (sum of the per-axis deltas).
func (t TilePos) Manhattan(o TilePos) int {
	return absInt(t.X-o.X) + absInt(t.Y-o.Y)
}

// Add applies a relative tile offset, yielding a new absolute position.
func (t TilePos) Add(off TileOffset) TilePos {
	return TilePos{X: t.X + off.DX, Y: t.Y + off.DY}
}

// Equal reports whether two tile positions are the same tile.
func (t TilePos) Equal(o TilePos) bool {
	return t.X == o.X && t.Y == o.Y
}

// Area is a rectangle of tiles: where the land of a village lies. Every village has one
// of its own, and it can grow on each side (LLM-1611). Bytes that belong to the tiles of
// an area, such as the land itself or a walk grid, lie row by row, and Index gives a
// tile's place among them.
type Area struct {
	X, Y int // the number of the north-west tile
	W, H int // columns and rows
}

// Has reports whether a tile is in the area.
func (a Area) Has(x, y int) bool {
	return x >= a.X && x < a.X+a.W && y >= a.Y && y < a.Y+a.H
}

// Index is the place of a tile in the area's bytes. The tile must be in the area.
func (a Area) Index(x, y int) int { return (y-a.Y)*a.W + x - a.X }

// Tile is the reverse of Index.
func (a Area) Tile(i int) TilePos { return TilePos{X: a.X + i%a.W, Y: a.Y + i/a.W} }

// Size is how many tiles the area has.
func (a Area) Size() int { return a.W * a.H }

// Pixels is the area in world pixels: its north-west corner, and the corner where the
// next tile to the south-east would begin.
func (a Area) Pixels() (from, to WorldPos) {
	return TilePos{X: a.X, Y: a.Y}.Origin(), TilePos{X: a.X + a.W, Y: a.Y + a.H}.Origin()
}

// absInt is the int absolute value (math.Abs is float64-only).
func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
