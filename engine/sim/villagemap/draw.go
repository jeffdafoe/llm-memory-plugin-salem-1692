package villagemap

import (
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const (
	// DefaultScale is the size of a tile in pixels when nobody asks for another. A map
	// that would be too large with it gets a smaller one.
	DefaultScale = 4
	// MaxSide is the longest side of a picture in pixels.
	MaxSide = 4096
)

// ErrChoice marks choices that make no picture. The text says what is wrong with them.
var ErrChoice = errors.New("cannot draw this map")

// Person is somebody to draw as a dot.
type Person struct {
	At     Tile
	Player bool
}

// Options are the choices for one picture. The zero value is the whole map in its usual
// size, without numbers and without people.
type Options struct {
	Part    Rect // the zero value is the whole map; what lies outside of the land is cut off
	Scale   int  // pixels for the side of a tile; 0 takes DefaultScale or what fits
	Numbers bool // tile numbers at the edge with a dotted line at each, and a cross at world (0,0)
	People  []Person
}

// Picture says where the tiles are in a picture: tile (x, y) has its north-west pixel at
// (Left + (x-Part.X)*Scale, Top + (y-Part.Y)*Scale).
type Picture struct {
	Part   Rect `json:"part"`
	Scale  int  `json:"scale"`
	Left   int  `json:"left"` // pixels before the first tile, for the numbers
	Top    int  `json:"top"`
	Width  int  `json:"width"` // of the whole picture, in pixels
	Height int  `json:"height"`
}

// Plan works out what a picture with these choices looks like, without drawing it.
func (v *Village) Plan(o Options) (Picture, error) {
	p := Picture{Part: v.Land(), Scale: o.Scale}
	if o.Part != (Rect{}) {
		if o.Part.W <= 0 || o.Part.H <= 0 {
			return Picture{}, fmt.Errorf("%w: a part needs a width and a height", ErrChoice)
		}
		// Numbers so large that a sum of two of them is no longer an int would come out
		// as a part on the land. Far away is far enough.
		const far = 1 << 30
		ask := Rect{X: max(-far, min(o.Part.X, far)), Y: max(-far, min(o.Part.Y, far)), W: min(o.Part.W, far), H: min(o.Part.H, far)}
		p.Part = overlap(ask, p.Part)
		if p.Part.W <= 0 || p.Part.H <= 0 {
			return Picture{}, fmt.Errorf("%w: the part is outside of the land, which is %d x %d tiles from tile (%d, %d) on",
				ErrChoice, v.land.W, v.land.H, v.land.X, v.land.Y)
		}
	}
	if o.Numbers {
		// Room for the longest number, of a column or a row. So also the narrowest part
		// has a picture that is wide enough for each of them.
		digits := 0
		for _, n := range []int{p.Part.X, p.Part.X + p.Part.W, p.Part.Y, p.Part.Y + p.Part.H} {
			digits = max(digits, len(fmt.Sprint(n)))
		}
		p.Left = digits*digitStep + 2*digitDot
		p.Top = digitRows*digitDot + 2*digitDot
	}
	largest := min((MaxSide-p.Left)/p.Part.W, (MaxSide-p.Top)/p.Part.H)
	if p.Scale == 0 {
		p.Scale = min(DefaultScale, largest)
	}
	if p.Scale < 1 || p.Scale > largest {
		return Picture{}, fmt.Errorf("%w: the scale for a part of %d x %d tiles is from 1 to %d", ErrChoice, p.Part.W, p.Part.H, largest)
	}
	p.Width, p.Height = p.Left+p.Part.W*p.Scale, p.Top+p.Part.H*p.Scale
	return p, nil
}

// overlap is the part that a and b share. Its width or height is not above 0 when they
// share nothing.
func overlap(a, b Rect) Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return Rect{X: x, Y: y, W: min(a.X+a.W, b.X+b.W) - x, H: min(a.Y+a.H, b.Y+b.H) - y}
}

// ink is a color of the map: a place in the palette below. A picture with a palette
// needs one byte for each pixel and makes a small file.
type ink = uint8

// The first ten are the values of a tile of land, so the ground needs no table.
const (
	inkUnknown ink = iota // a tile with a value that this code does not know
	_                     // sim.TerrainDirt ... sim.TerrainCleared
	_
	_
	_
	_
	_
	_
	_
	_
	inkPaper // behind the numbers
	inkText
	inkTree
	inkBush
	inkCrop
	inkFence
	inkThing
	inkBridge
	inkBridgeEdge
	inkBuilding
	inkBuildingEdge
	inkDoor
	inkWell
	inkSign
	inkPlace
	inkPerson
	inkPlayer
)

func rgb(hex uint32) color.Color {
	return color.RGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

// The colors of an old map: paper, washed-out water and woods, red houses (LLM-1615). Raise
// look (village.go) with a change here.
var palette = color.Palette{
	inkUnknown:              rgb(0x8A8578),
	sim.TerrainDirt:         rgb(0xF3E9CF),
	sim.TerrainLightGrass:   rgb(0xD9CDA0),
	sim.TerrainDarkGrass:    rgb(0xD3C696),
	sim.TerrainCobblestone:  rgb(0xCDBFA4),
	sim.TerrainShallowWater: rgb(0xA9C4C0),
	sim.TerrainDeepWater:    rgb(0x7FA5AB),
	sim.TerrainRoughGrass:   rgb(0xC3B980),
	sim.TerrainThickWoods:   rgb(0x9A9E72),
	sim.TerrainCleared:      rgb(0xC49E6C),
	inkPaper:                rgb(0xF6EFDC),
	inkText:                 rgb(0x2B241C),
	inkTree:                 rgb(0x6D7746),
	inkBush:                 rgb(0x93995C),
	inkCrop:                 rgb(0xB5832A),
	inkFence:                rgb(0x7D5C3A),
	inkThing:                rgb(0x94816A),
	inkBridge:               rgb(0xA8763F),
	inkBridgeEdge:           rgb(0x4A3018),
	inkBuilding:             rgb(0x9C4330),
	inkBuildingEdge:         rgb(0x43180E),
	inkDoor:                 rgb(0xF4E2B0),
	inkWell:                 rgb(0x2C4A5C),
	inkSign:                 rgb(0x5A2A5E),
	inkPlace:                rgb(0x3A3028),
	inkPerson:               rgb(0xFFFFFF),
	inkPlayer:               rgb(0xFF2FA0),
}

// Draw makes the picture.
func (v *Village) Draw(o Options) (*image.Paletted, error) {
	p, err := v.Plan(o)
	if err != nil {
		return nil, err
	}
	c := canvas{Picture: p, img: image.NewPaletted(image.Rect(0, 0, p.Width, p.Height), palette)}

	for y := p.Part.Y; y < p.Part.Y+p.Part.H; y++ {
		for x := p.Part.X; x < p.Part.X+p.Part.W; x++ {
			ground := v.land.Tiles[(y-v.land.Y)*v.land.W+x-v.land.X]
			if ground > sim.TerrainCleared {
				ground = inkUnknown
			}
			c.fill(Rect{X: x, Y: y, W: 1, H: 1}, ground)
		}
	}
	for _, t := range v.things {
		c.thing(t)
	}
	if o.Numbers {
		c.numbers()
		c.zero()
	}
	for _, who := range o.People {
		c.disc(who.At, 0.85, inkText)
		if who.Player {
			c.disc(who.At, 0.65, inkPlayer)
		} else {
			c.disc(who.At, 0.65, inkPerson)
		}
	}
	return c.img, nil
}

// canvas is a picture in the making. Its methods take tiles of the land, and cut off
// what is not on the part that is drawn.
type canvas struct {
	Picture
	img *image.Paletted
}

func (c *canvas) thing(t Thing) {
	middle := Tile{X: t.Area.X + t.Area.W/2, Y: t.Area.Y + t.Area.H/2}
	switch t.Kind {
	case KindBuilding:
		c.fill(t.Area, inkBuilding)
		if t.Door != nil {
			c.fill(Rect{X: t.Door.X, Y: t.Door.Y, W: 1, H: 1}, inkDoor)
		}
		c.frame(t.Area, inkBuildingEdge)
	case KindBridge:
		c.fill(t.Area, inkBridge)
		c.frame(t.Area, inkBridgeEdge)
	case KindTree:
		// The foot of a tree is one tile, or two, but its crown is wider.
		c.disc(Tile{X: middle.X, Y: t.Area.Y + t.Area.H - 1}, 0.75, inkTree)
	case KindBush:
		c.disc(middle, 0.5, inkBush)
	case KindWell:
		c.disc(middle, 0.85, inkWell)
	case KindSign:
		c.disc(middle, 0.85, inkSign)
	case KindPlace:
		c.disc(middle, 0.85, inkPlace)
	case KindCrop:
		c.fill(t.Area, inkCrop)
	case KindFence:
		c.fill(t.Area, inkFence)
	default:
		c.fill(t.Area, inkThing)
	}
}

// pixels is the place of some tiles in the picture, cut off at the edge of the part.
func (c *canvas) pixels(r Rect) image.Rectangle {
	r = overlap(r, c.Part)
	if r.W <= 0 || r.H <= 0 {
		return image.Rectangle{}
	}
	x, y := c.Left+(r.X-c.Part.X)*c.Scale, c.Top+(r.Y-c.Part.Y)*c.Scale
	return image.Rect(x, y, x+r.W*c.Scale, y+r.H*c.Scale)
}

func (c *canvas) fill(r Rect, with ink) {
	c.paint(c.pixels(r), with)
}

// paint fills a rectangle of pixels that lies within the picture.
func (c *canvas) paint(r image.Rectangle, with ink) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		// The pixels of one row lie one after the other in Pix.
		row := c.img.Pix[c.img.PixOffset(r.Min.X, y):c.img.PixOffset(r.Max.X, y)]
		for i := range row {
			row[i] = with
		}
	}
}

// frame draws a line round some tiles, inside of them. Below 3 pixels for a tile there
// is no room for one.
func (c *canvas) frame(r Rect, with ink) {
	if c.Scale < 3 {
		return
	}
	// The whole rectangle, not the part of it that is drawn: a building that is cut off
	// at the edge has no wall there.
	x, y := c.Left+(r.X-c.Part.X)*c.Scale, c.Top+(r.Y-c.Part.Y)*c.Scale
	all := image.Rect(x, y, x+r.W*c.Scale, y+r.H*c.Scale)
	line := max(1, c.Scale/8)
	shown := c.pixels(c.Part)
	for _, side := range []image.Rectangle{
		{Min: all.Min, Max: image.Pt(all.Max.X, all.Min.Y+line)},
		{Min: image.Pt(all.Min.X, all.Max.Y-line), Max: all.Max},
		{Min: all.Min, Max: image.Pt(all.Min.X+line, all.Max.Y)},
		{Min: image.Pt(all.Max.X-line, all.Min.Y), Max: all.Max},
	} {
		c.paint(side.Intersect(shown), with)
	}
}

// disc draws a round spot on the middle of a tile. radius is in tiles.
func (c *canvas) disc(at Tile, radius float64, with ink) {
	shown := c.pixels(c.Part)
	size := float64(c.Scale)
	mx := float64(c.Left) + (float64(at.X-c.Part.X)+0.5)*size
	my := float64(c.Top) + (float64(at.Y-c.Part.Y)+0.5)*size
	r := radius * size
	box := image.Rect(int(mx-r)-1, int(my-r)-1, int(mx+r)+2, int(my+r)+2).Intersect(shown)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			dx, dy := float64(x)+0.5-mx, float64(y)+0.5-my
			if dx*dx+dy*dy <= r*r {
				c.img.SetColorIndex(x, y, with)
			}
		}
	}
}
