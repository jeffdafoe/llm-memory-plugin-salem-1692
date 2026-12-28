package sim

import "math"

// geom.go — typed coordinate system for the village grid.
//
// See shared/notes/codebase/salem-engine-v2/coordinates for the full
// convention. The engine works in TWO coordinate spaces, kept distinct at the
// type level so mixing them is a COMPILE error rather than a silently-wrong
// runtime calc (the recurring tile-vs-pixel unit bug):
//
//   - TilePos  — the number of a tile. World (0,0) is tile (PadX, PadY). This is
//     the space Actor.Pos, the WalkGrid, and pathfinding work in.
//   - WorldPos — a world-pixel coordinate. This is the space VillageObject.Pos
//     and the client wire use.
//
// A third type, VillageTile, is only for what is SAVED: the same tiles as
// TilePos, counted from world (0,0).
//
// The number of a tile never changes. A village whose land grows to the north or the
// west gets tiles with numbers below 0 (LLM-1611). So a tile number is not a place in
// the land's bytes: Area.Index gives that, and Area.Has says if a tile is on the map.
//
// You cannot subtract or compare across spaces directly; convert explicitly
// with WorldPos.Tile() / TilePos.Center(). The legacy free functions
// WorldToTile / TileToWorld now delegate to these methods (terrain.go) and the
// legacy point types GridPoint / Position / PathPoint are aliases of the
// canonical types (so existing call sites keep compiling during migration).

// TilePos is the number of a tile. The PadX/PadY offset is baked in (world (0,0)
// is tile (PadX, PadY)) — the same convention the WalkGrid and Actor.Pos use, so a
// WorldPos.Tile() result is directly comparable to an actor's position.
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

// VillageTile is a tile counted from world (0,0), the fixed point that buildings
// and trees are measured from too; west and north of it the numbers are negative.
// It is how the database keeps the place of an actor, a visitor, a scene and a
// walk's end (LLM-1526).
//
// It does not depend on PadX and PadY, so SQL needs only the tile size to compare a
// saved tile with the place of an object.
//
// It is a type of its own so that the compiler refuses a TilePos that was not
// converted. Use it only where the engine reads or writes the database.
type VillageTile struct {
	X int
	Y int
}

// Village is the tile as the database keeps it.
func (t TilePos) Village() VillageTile {
	return VillageTile{X: t.X - PadX, Y: t.Y - PadY}
}

// Grid is the number of a saved tile.
func (v VillageTile) Grid() TilePos {
	return TilePos{X: v.X + PadX, Y: v.Y + PadY}
}

// Tile converts a world-pixel coordinate to the tile it lies on, flooring so
// any pixel within a tile's footprint maps to that tile. Matches the legacy
// WorldToTile exactly.
func (w WorldPos) Tile() TilePos {
	return TilePos{
		X: PadX + int(math.Floor(w.X/TileSize)),
		Y: PadY + int(math.Floor(w.Y/TileSize)),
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
		X: float64(t.X-PadX)*TileSize + TileSize/2,
		Y: float64(t.Y-PadY)*TileSize + TileSize/2,
	}
}

// Origin returns the world-pixel top-left corner of the tile.
func (t TilePos) Origin() WorldPos {
	return WorldPos{
		X: float64(t.X-PadX) * TileSize,
		Y: float64(t.Y-PadY) * TileSize,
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
