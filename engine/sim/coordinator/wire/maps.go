package wire

import "unicode"

// maps.go — the village's map of itself, for whoever runs the coordinator (LLM-1612).

// AskMap is the question what the village looks like from above. The answer is a Map.
// Question.Have is the version that the coordinator has already.
const AskMap = "map"

// The limits of a Map. The coordinator refuses the whole map when something is over one of
// them, so the engine keeps to all of them by itself.
const (
	// MaxMapFile is the most bytes of the picture. As base64 it takes 342 KiB of the frame,
	// and the rest is for the names. The largest land that a village can have makes about
	// 130 KiB with four pixels for a tile.
	MaxMapFile = 256 << 10
	// MaxMapSide is the longest side of the picture in pixels, and MaxMapPixels the most
	// pixels in all: the largest land with four pixels for the side of a tile.
	MaxMapSide   = 4096
	MaxMapPixels = 4 << 20
	// MaxMapNames is the most names, and MaxMapName the most characters of one.
	MaxMapNames = 1000
	MaxMapName  = 100
	// MaxMapRoads is the most villages that one sign on the map leads to.
	MaxMapRoads = 16
)

// Map is a picture of the village without people, and the names of what is on it.
type Map struct {
	// Version is another one when something on the map is. The coordinator does not know how
	// it is made.
	Version string `json:"version"`
	// Same: the map is the one that the coordinator has, and all other fields are empty.
	Same bool `json:"same,omitempty"`
	// The land, in tiles. X and Y are its north-west tile.
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
	// Scale is how many pixels of the picture the side of a tile has. The picture shows the
	// land and nothing beside it, so it is W*Scale pixels wide and H*Scale high.
	Scale int       `json:"scale"`
	Names []MapName `json:"names"`
	// PNG is the file, with a palette. In JSON it is base64.
	PNG []byte `json:"png"`
}

// MapName is something on the map that has a name.
type MapName struct {
	Name string  `json:"name"`
	Kind string  `json:"kind"` // such as "building": the kinds of package villagemap
	Area MapArea `json:"area"`
	// LeadsTo has the ids of the villages to which a road sign leads, and Note is the tile
	// where "to Beverly" can be written. The coordinator knows by itself what they are called
	// and if the road is open.
	LeadsTo []string `json:"leads_to,omitempty"`
	Note    *MapTile `json:"note,omitempty"`
}

// MapArea is some tiles, X and Y the one in the north-west.
type MapArea struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// MapTile is one tile.
type MapTile struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// NotInMapName reports whether a name on a map may not have this character: what could be
// HTML, and what changes the line or the direction of a text. The engine leaves it out, and
// the coordinator refuses a map with it.
func NotInMapName(r rune) bool {
	return r == '<' || r == '>' || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
}
