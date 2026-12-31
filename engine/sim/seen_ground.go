package sim

import (
	"bytes"
	"fmt"
)

// seen_ground.go — LLM-1693: which ground of the village a player has seen. His page draws the
// rest dark. The record is only that: the engine still sends the whole village to every page,
// so it hides nothing from somebody who reads the network.

const (
	// DefaultPlayerSight is how many tiles a player sees round him, and MaxPlayerSight the most
	// that the setting player_sight_tiles can make of it.
	DefaultPlayerSight = 18
	MaxPlayerSight     = 64
)

// SeenGround is the ground that a player has seen: one bit for each tile of an area, by
// Area.Index, the lowest bit of a byte first. It has an area of its own, because the land can
// grow after it was written.
//
// It is never changed in place: whoever has a pointer, such as the published snapshot or a
// checkpoint, keeps what he has. So copies of an actor share it.
type SeenGround struct {
	area Area
	bits []byte
}

// seenBytes is how many bytes the bits of an area need.
func seenBytes(a Area) int { return (a.Size() + 7) / 8 }

// NewSeenGround is a record as it was stored. It takes bits over; the caller must not write to
// them again.
func NewSeenGround(area Area, bits []byte) (*SeenGround, error) {
	if area.W <= 0 || area.H <= 0 || len(bits) != seenBytes(area) {
		return nil, fmt.Errorf("seen ground: %d bytes for %d x %d tiles", len(bits), area.W, area.H)
	}
	return &SeenGround{area: area, bits: bits}, nil
}

// Area is the land that the record is about.
func (g *SeenGround) Area() Area { return g.area }

// Bits are the bits. Read only.
func (g *SeenGround) Bits() []byte { return g.bits }

// Has reports whether he has seen a tile. A tile outside the area is not seen, and neither is
// any tile without a record.
func (g *SeenGround) Has(x, y int) bool {
	if g == nil || !g.area.Has(x, y) {
		return false
	}
	i := g.area.Index(x, y)
	return g.bits[i/8]&(1<<(i%8)) != 0
}

// InSight is the rule of what somebody at a tile sees: a round patch, sight tiles in each
// direction. The page has the same rule in its own code, to open the dark while he walks, so a
// change here is a change there too.
func InSight(from, tile TilePos, sight int) bool {
	dx, dy := tile.X-from.X, tile.Y-from.Y
	return dx*dx+dy*dy <= sight*sight+sight // sight*sight alone leaves a single tile at each of the four ends
}

// onLand is the record for the land as it is now: g itself, or a new one when the land has
// grown or a growth was taken back. A tile keeps its number, but not its place among the bits.
// What was seen of land that is gone is forgotten, so that other land there is new to him.
func (g *SeenGround) onLand(land Area) *SeenGround {
	if g != nil && g.area == land {
		return g
	}
	next := &SeenGround{area: land, bits: make([]byte, seenBytes(land))}
	if g == nil {
		return next
	}
	for i := range g.area.Size() {
		if t := g.area.Tile(i); g.Has(t.X, t.Y) && land.Has(t.X, t.Y) {
			next.see(t)
		}
	}
	return next
}

// lookedFrom is the record after a look round from a tile, on the land as it is now. It is g
// itself when that shows nothing new.
func (g *SeenGround) lookedFrom(from TilePos, sight int, land Area) *SeenGround {
	was := g.onLand(land)
	next := &SeenGround{area: land, bits: bytes.Clone(was.bits)}
	for y := from.Y - sight; y <= from.Y+sight; y++ {
		for x := from.X - sight; x <= from.X+sight; x++ {
			if t := (TilePos{X: x, Y: y}); land.Has(x, y) && InSight(from, t, sight) {
				next.see(t)
			}
		}
	}
	if bytes.Equal(was.bits, next.bits) {
		return was
	}
	return next
}

// see is only for a record that nobody else has yet.
func (g *SeenGround) see(t TilePos) {
	i := g.area.Index(t.X, t.Y)
	g.bits[i/8] |= 1 << (i % 8)
}

// lookout is from where a player has looked round last, so that nothing is done for one who
// stands still. It is not stored: after a start everybody looks once.
type lookout struct {
	from  TilePos
	sight int
	land  Area
}

// PlayerSight is how far a player sees, in tiles. 0 in the setting is the default, as it is in
// a world without settings.
func (s *WorldSettings) PlayerSight() int {
	if s.PlayerSightTiles <= 0 {
		return DefaultPlayerSight
	}
	return min(s.PlayerSightTiles, MaxPlayerSight)
}

// playersLookRound writes down what each player sees from where he is now. The world does this
// before it publishes: after the load and after every command. So no way of coming to a tile can be forgotten: a step, a cart, a
// journey, a new character, an operator who moves him. Nobody is asked whether the player is
// online, because his character stands there either way.
func (w *World) playersLookRound() {
	sight, land := w.Settings.PlayerSight(), w.Terrain.Where()
	if land.Size() <= 0 {
		return
	}
	for _, a := range w.Actors {
		if a == nil || a.Kind != KindPC {
			continue
		}
		now := lookout{from: a.Pos, sight: sight, land: land}
		if a.lookout == now {
			continue
		}
		a.lookout = now
		a.Seen = a.Seen.lookedFrom(a.Pos, sight, land)
	}
	// Who is away sees nothing here, but his record goes along with the land. When he comes back
	// he looks round, also at the tile that he left from.
	for _, a := range w.AwayActors {
		if a != nil && a.Seen != nil {
			a.Seen, a.lookout = a.Seen.onLand(land), lookout{}
		}
	}
}
