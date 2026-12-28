package villagemap

import (
	"fmt"
	"image"
)

// digits has a small picture of each digit, 3 dots wide and 5 high.
var digits = [10][digitRows]string{
	{"###", "# #", "# #", "# #", "###"},
	{" # ", "## ", " # ", " # ", "###"},
	{"###", "  #", "###", "#  ", "###"},
	{"###", "  #", "###", "  #", "###"},
	{"# #", "# #", "###", "  #", "  #"},
	{"###", "#  ", "###", "  #", "###"},
	{"###", "#  ", "###", "# #", "###"},
	{"###", "  #", " # ", " # ", " # "},
	{"###", "# #", "###", "# #", "###"},
	{"###", "# #", "###", "  #", "###"},
}

// minus is for the tiles north and west of tile 0.
var minus = [digitRows]string{"   ", "   ", "###", "   ", "   "}

const (
	digitRows = 5
	digitDot  = 2            // pixels for the side of a dot
	digitStep = 4 * digitDot // from one digit to the next
)

// zero marks world (0,0), from where the tiles are counted: a cross over the north-west
// corner of tile (0,0), where the two lines with the number 0 meet.
func (c *canvas) zero() {
	const arm, thick = 3 * digitDot, digitDot // half a stroke, and how wide it is
	x, y := c.Left-c.Part.X*c.Scale, c.Top-c.Part.Y*c.Scale
	shown := c.pixels(c.Part)
	for _, with := range []struct {
		ink  ink
		more int // the paper round the cross, so that it is seen on dark ground too
	}{{inkPaper, 1}, {inkText, 0}} {
		a, h := arm+with.more, thick/2+with.more
		c.paint(image.Rect(x-a, y-h, x+a, y+h).Intersect(shown), with.ink)
		c.paint(image.Rect(x-h, y-a, x+h, y+a).Intersect(shown), with.ink)
	}
}

// numbers writes tile numbers along the north and the west edge, with a dotted line over
// the map at each. The line at number 120 is the west (or north) side of tile 120.
func (c *canvas) numbers() {
	c.paint(image.Rect(0, 0, c.Width, c.Top), inkPaper)
	c.paint(image.Rect(0, 0, c.Left, c.Height), inkPaper)

	// So far apart that two numbers never touch.
	step := 1
	for _, s := range []int{1, 2, 5, 10, 20, 50, 100, 200, 500, 1000} {
		step = s
		if s*c.Scale >= c.Left+2*digitDot {
			break
		}
	}
	// The first number is the first tile of the part that step divides.
	// Below 0 as well: there Go rounds a division up, towards 0.
	first := func(from int) int {
		n := from - from%step
		if n < from {
			n += step
		}
		return n
	}
	for x := first(c.Part.X); x < c.Part.X+c.Part.W; x += step {
		px := c.Left + (x-c.Part.X)*c.Scale
		for y := c.Top; y < c.Height; y += 4 {
			c.img.SetColorIndex(px, y, inkText)
		}
		text := fmt.Sprint(x)
		c.write(text, px-len(text)*digitStep/2+digitDot/2, digitDot)
	}
	for y := first(c.Part.Y); y < c.Part.Y+c.Part.H; y += step {
		py := c.Top + (y-c.Part.Y)*c.Scale
		for x := c.Left; x < c.Width; x += 4 {
			c.img.SetColorIndex(x, py, inkText)
		}
		c.write(fmt.Sprint(y), digitDot, py-digitRows*digitDot/2)
	}
}

// write puts a number into the picture, with its north-west corner at a pixel. It moves
// a number that would not fit at the edge of the picture.
func (c *canvas) write(text string, x, y int) {
	x = max(0, min(x, c.Width-len(text)*digitStep))
	y = max(0, min(y, c.Height-digitRows*digitDot))
	for i, d := range text {
		glyph := minus
		if d != '-' {
			glyph = digits[d-'0']
		}
		for row, dots := range glyph {
			for col, dot := range dots {
				if dot != '#' {
					continue
				}
				px, py := x+i*digitStep+col*digitDot, y+row*digitDot
				c.paint(image.Rect(px, py, px+digitDot, py+digitDot).Intersect(c.img.Rect), inkText)
			}
		}
	}
}
