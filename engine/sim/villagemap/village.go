// Package villagemap draws a small map of a village, seen from above like an old town
// plan (LLM-1613). It is for the village's admins, for agents, who cannot look at the
// game, and later for the coordinator between villages (LLM-1612).
//
// It draws what it is given, land and things on it, and knows nothing of a running
// world. The size of the picture comes from the land. FromVillage (from_village.go)
// makes the input out of the engine's own data, draw.go draws, and keeper.go keeps the
// last picture.
//
// Names are not in the picture. They come beside it as text, so the engine needs no
// font and whoever shows the map can make a name clickable.
package villagemap

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// look goes into the version of every map. Raise it when draw.go changes how the same
// village looks, so that a kept picture with the old look is not taken for a current one.
const look = 3

// Rect is a part of the map in tiles. X and Y are its north-west tile. Tiles are counted
// from world (0,0), as everywhere (sim.TilePos), so west and north of it they are negative.
type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Tile is one tile, counted as in Rect.
type Tile struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Land is the ground: one byte for each tile, row after row from the north, with the
// values of sim.TerrainDirt and the ones after it.
type Land struct {
	X, Y  int // the north-west tile
	W, H  int
	Tiles []byte
}

// Kind says what a thing is, and so how it is drawn.
type Kind string

const (
	KindBuilding Kind = "building"
	KindBridge   Kind = "bridge"
	KindWell     Kind = "well"
	KindSign     Kind = "sign"
	KindPlace    Kind = "place" // a place with a name and no building, such as the burying ground
	KindThing    Kind = "thing" // anything else that stands in the way, such as a wood pile
	KindFence    Kind = "fence"
	KindTree     Kind = "tree"
	KindBush     Kind = "bush"
	KindCrop     Kind = "crop"
)

// layers is the order of drawing: what comes later covers what came before.
var layers = []Kind{
	KindBridge, KindCrop, KindBush, KindFence, KindTree, KindThing,
	KindBuilding, KindWell, KindPlace, KindSign,
}

// Named reports whether a thing of this kind belongs into the list of names.
func (k Kind) Named() bool {
	switch k {
	case KindBuilding, KindBridge, KindWell, KindSign, KindPlace:
		return true
	}
	return false
}

// Thing is something that stands on the land.
type Thing struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
	Area Rect   `json:"area"`
	Door *Tile  `json:"door,omitempty"` // nil when it has none
	// Home is a building where people only live: no shop, workshop, farm or public house.
	// When a map has not room for all names, these can wait.
	Home bool `json:"home,omitempty"`
	// LeadsTo is where the road of a sign leads (LLM-1545), and Note is the place on the
	// map for "to Beverly": where that road leaves the land, or the sign's own tile. The
	// words are not in the picture; whoever shows the map writes them. Both are left out
	// for everything else.
	LeadsTo []Destination `json:"leads_to,omitempty"`
	Note    *Tile         `json:"note,omitempty"`
}

// Destination is another village at the end of a road. Open is what the sign says, which
// follows the road by some minutes.
type Destination struct {
	ID     string `json:"id"`
	Name   string `json:"name"` // "" as long as only the id is known
	Open   bool   `json:"open"`
	NoRoad bool   `json:"no_road,omitempty"` // there is no road yet, or no more
}

// Village is what a map is drawn from. Nobody changes it after New, so any number of
// requests can use one at the same time.
type Village struct {
	land    Land
	things  []Thing // in the order of drawing
	version string
}

// ErrNoLand means that there is nothing to draw a map of.
var ErrNoLand = errors.New("the village has no land")

// New makes a village out of its land and things. The order of the things does not
// matter: they usually come out of a Go map, which has another order each time, and the
// same village must always give the same picture and the same version.
//
// It keeps the tiles and the doors that it gets and does not copy them, so the caller
// must not change them afterwards. The engine never writes into land that is in use.
func New(land Land, things []Thing) (*Village, error) {
	if len(land.Tiles) == 0 {
		return nil, ErrNoLand
	}
	if land.W <= 0 || land.H <= 0 || len(land.Tiles) != land.W*land.H {
		return nil, fmt.Errorf("the land is %d x %d and has %d tiles", land.W, land.H, len(land.Tiles))
	}
	things = slices.Clone(things)
	slices.SortFunc(things, func(a, b Thing) int {
		// cmp.Or takes the first of these that is not a tie.
		return cmp.Or(
			cmp.Compare(slices.Index(layers, a.Kind), slices.Index(layers, b.Kind)),
			cmp.Compare(a.Area.Y, b.Area.Y),
			cmp.Compare(a.Area.X, b.Area.X),
			cmp.Compare(a.ID, b.ID),
		)
	})
	// JSON only as a way to write all of it down without two villages that give the
	// same text.
	all, err := json.Marshal(struct {
		Look   int
		Land   Land
		Things []Thing
	}{look, land, things})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(all)
	return &Village{land: land, things: things, version: hex.EncodeToString(sum[:])}, nil
}

// Version changes when the land, a thing or the way of drawing changes. It is the same
// for every size and part of the map, and people are not in it.
func (v *Village) Version() string { return v.version }

// Land is where the whole land lies.
func (v *Village) Land() Rect { return Rect{X: v.land.X, Y: v.land.Y, W: v.land.W, H: v.land.H} }

// Names lists the things that have a place in the list of names, in a fixed order.
func (v *Village) Names() []Thing {
	out := []Thing{}
	for _, t := range v.things {
		if t.Kind.Named() {
			out = append(out, t)
		}
	}
	return out
}
