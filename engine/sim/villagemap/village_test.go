package villagemap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/starterfile"
)

// letters is how the tests below write a map down, one letter for a tile.
var letters = map[ink]byte{
	inkUnknown:              '?',
	sim.TerrainDirt:         '.',
	sim.TerrainLightGrass:   ',',
	sim.TerrainDarkGrass:    ';',
	sim.TerrainCobblestone:  ':',
	sim.TerrainShallowWater: '~',
	sim.TerrainDeepWater:    '=',
	sim.TerrainRoughGrass:   '"',
	sim.TerrainThickWoods:   '%',
	sim.TerrainCleared:      '_',
	inkTree:                 'T',
	inkBush:                 'b',
	inkCrop:                 'c',
	inkFence:                'f',
	inkThing:                'o',
	inkBridge:               'B',
	inkBuilding:             'H',
	inkDoor:                 'D',
	inkWell:                 'W',
	inkSign:                 'S',
	inkPlace:                'P',
	inkPerson:               'v',
	inkPlayer:               'p',
}

// landFrom reads land that is written with the letters.
func landFrom(rows ...string) Land {
	l := Land{W: len(rows[0]), H: len(rows)}
	for _, row := range rows {
		for i := range row {
			for value, letter := range letters {
				if letter == row[i] {
					l.Tiles = append(l.Tiles, value)
				}
			}
		}
	}
	return l
}

// tilesOf reads a picture back: the letter of the pixel in the middle of each tile.
func tilesOf(t *testing.T, img *image.Paletted, p Picture) string {
	t.Helper()
	if img.Rect.Dx() != p.Width || img.Rect.Dy() != p.Height {
		t.Fatalf("the picture is %v, and the plan says %d x %d", img.Rect, p.Width, p.Height)
	}
	var out strings.Builder
	for y := range p.Part.H {
		for x := range p.Part.W {
			at := img.ColorIndexAt(p.Left+x*p.Scale+p.Scale/2, p.Top+y*p.Scale+p.Scale/2)
			letter, ok := letters[at]
			if !ok {
				t.Fatalf("tile (%d,%d) has color %d, which no tile has", x, y, at)
			}
			out.WriteByte(letter)
		}
		out.WriteByte('\n')
	}
	return out.String()
}

func smallVillage(t *testing.T) *Village {
	t.Helper()
	v, err := New(smallLand(), smallThings())
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func smallLand() Land {
	return landFrom(
		`%%%%~=~%%%%%`,
		`%,,,~=~,,,;%`,
		`%,,,~=~,,,;%`,
		`............`,
		`,,,,~=~,,::"`,
		`,__,~=~,,::"`,
		`,__,~=~,,,,"`,
	)
}

func smallThings() []Thing {
	return []Thing{
		{ID: "tavern", Name: "Tavern", Kind: KindBuilding, Area: Rect{X: 7, Y: 0, W: 3, H: 3}, Door: &Tile{X: 8, Y: 2}},
		{ID: "bridge", Name: "Bridge", Kind: KindBridge, Area: Rect{X: 3, Y: 3, W: 5, H: 1}},
		{ID: "well", Name: "Well", Kind: KindWell, Area: Rect{X: 9, Y: 4, W: 1, H: 1}},
		{ID: "sign", Name: "The Beverly road", Kind: KindSign, Area: Rect{X: 0, Y: 3, W: 1, H: 1}},
		{ID: "graves", Name: "Burying Ground", Kind: KindPlace, Area: Rect{X: 11, Y: 6, W: 1, H: 1}},
		{ID: "oak", Name: "Red Oak", Kind: KindTree, Area: Rect{X: 1, Y: 1, W: 1, H: 2}},
		{ID: "wheat", Name: "Wheat", Kind: KindCrop, Area: Rect{X: 1, Y: 5, W: 1, H: 1}},
		{ID: "fence", Name: "Fence", Kind: KindFence, Area: Rect{X: 0, Y: 6, W: 1, H: 1}},
		{ID: "bush", Name: "Raspberry Bush", Kind: KindBush, Area: Rect{X: 3, Y: 5, W: 1, H: 1}},
		{ID: "wood", Name: "Wood Pile", Kind: KindThing, Area: Rect{X: 7, Y: 6, W: 2, H: 1}},
		// Half of it is outside of the land. That half is not drawn.
		{ID: "mill", Name: "Mill", Kind: KindBuilding, Area: Rect{X: 10, Y: -1, W: 4, H: 2}},
	}
}

const smallPicture = `%%%%~=~HHHHH
%,,,~=~HHH;%
%T,,~=~HDH;%
S..BBBBB....
,,,,~=~,,W:"
,c_b~=~,,::"
f__,~=~oo,,P
`

// The picture shows every tile as it is, in every size. (Not in the list is 2: a round mark
// is a little wider than its tile, and there it covers the pixel that this reads.)
func TestDrawTileByTile(t *testing.T) {
	v := smallVillage(t)
	for _, scale := range []int{0, 1, 3, 4, 5, 9, 16, 40} {
		for _, numbers := range []bool{false, true} {
			o := Options{Scale: scale, Numbers: numbers}
			p, err := v.Plan(o)
			if err != nil {
				t.Fatal(err)
			}
			if scale == 0 && p.Scale != DefaultScale {
				t.Errorf("without a scale it is %d", p.Scale)
			}
			if numbers && p.Scale < 4 {
				continue // the dotted lines go over the middle of such small tiles
			}
			img, err := v.Draw(o)
			if err != nil {
				t.Fatal(err)
			}
			if got := tilesOf(t, img, p); got != smallPicture {
				t.Errorf("scale %d, numbers %v:\n%swant\n%s", scale, numbers, got, smallPicture)
			}
		}
	}
}

// A part is the same as that piece cut out of the whole picture, pixel by pixel. So
// also the crown of a tree that stands just outside, and the wall of a building that is
// cut through.
func TestDrawPart(t *testing.T) {
	v := smallVillage(t)
	const scale = 8
	whole, err := v.Draw(Options{Scale: scale})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ ask, get Rect }{
		{Rect{X: 2, Y: 1, W: 6, H: 4}, Rect{X: 2, Y: 1, W: 6, H: 4}},
		{Rect{X: 8, Y: 2, W: 1, H: 1}, Rect{X: 8, Y: 2, W: 1, H: 1}},
		{Rect{X: -5, Y: 4, W: 8, H: 90}, Rect{X: 0, Y: 4, W: 3, H: 3}}, // cut off at the edge of the land
	} {
		for _, numbers := range []bool{false, true} {
			o := Options{Part: c.ask, Scale: scale, Numbers: numbers}
			p, err := v.Plan(o)
			if err != nil {
				t.Fatal(err)
			}
			if p.Part != c.get {
				t.Errorf("part %v gives %v, want %v", c.ask, p.Part, c.get)
			}
			img, err := v.Draw(o)
			if err != nil {
				t.Fatal(err)
			}
			for y := range p.Part.H * scale {
				for x := range p.Part.W * scale {
					got := img.ColorIndexAt(p.Left+x, p.Top+y)
					if numbers && got == inkText {
						continue // a dotted line
					}
					if want := whole.ColorIndexAt(p.Part.X*scale+x, p.Part.Y*scale+y); got != want {
						t.Fatalf("part %v, numbers %v: pixel (%d,%d) is %d, want %d", c.ask, numbers, x, y, got, want)
					}
				}
			}
		}
	}
}

// The number at the edge is the number of the tile that begins at its line.
func TestNumbers(t *testing.T) {
	v, err := New(Land{W: 260, H: 204, Tiles: bytes.Repeat([]byte{sim.TerrainLightGrass}, 260*204)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Part: Rect{X: 98, Y: 130, W: 60, H: 40}, Scale: 5, Numbers: true}
	p, _ := v.Plan(o)
	img, err := v.Draw(o)
	if err != nil {
		t.Fatal(err)
	}
	var columns, rows []int
	for x := range p.Part.W * p.Scale {
		if img.ColorIndexAt(p.Left+x, p.Top) == inkText && img.ColorIndexAt(p.Left+x, p.Top+4) == inkText {
			columns = append(columns, p.Part.X*p.Scale+x)
		}
	}
	for y := range p.Part.H * p.Scale {
		if img.ColorIndexAt(p.Left, p.Top+y) == inkText && img.ColorIndexAt(p.Left+4, p.Top+y) == inkText {
			rows = append(rows, p.Part.Y*p.Scale+y)
		}
	}
	if want := []int{500, 550, 600, 650, 700, 750}; !slices.Equal(columns, want) { // tiles 100, 110 ... 150
		t.Errorf("lines at the pixels %v, want %v", columns, want)
	}
	if want := []int{650, 700, 750, 800}; !slices.Equal(rows, want) { // tiles 130 ... 160
		t.Errorf("rows at the pixels %v, want %v", rows, want)
	}
	// The 1 of "100" stands over its line: three digits, the second one in the middle.
	at := p.Left + (100-p.Part.X)*p.Scale
	if img.ColorIndexAt(at-digitStep, digitDot) != inkText || img.ColorIndexAt(at, digitDot) != inkText {
		t.Error("no number over the line of tile 100")
	}
}

// The numbers of a village that has grown to the north and the west go on below 0.
func TestNumbersBelowZero(t *testing.T) {
	tiles := bytes.Repeat([]byte{sim.TerrainLightGrass}, 300*200)
	tiles[(-4+25)*300+(-9+73)] = sim.TerrainDeepWater // tile (-9, -4)
	v, err := New(Land{X: -73, Y: -25, W: 300, H: 200, Tiles: tiles}, []Thing{
		{ID: "a", Kind: KindBuilding, Area: Rect{X: -30, Y: -12, W: 4, H: 3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Scale: 5, Numbers: true}
	p, err := v.Plan(o)
	if err != nil || p.Part != (Rect{X: -73, Y: -25, W: 300, H: 200}) || p.Left < 3*digitStep {
		t.Fatalf("%+v, %v", p, err)
	}
	img, err := v.Draw(o)
	if err != nil {
		t.Fatal(err)
	}
	pixel := func(x, y int) image.Point { return image.Pt(p.Left+(x-p.Part.X)*p.Scale, p.Top+(y-p.Part.Y)*p.Scale) }
	var columns []int
	for x := p.Part.X; x < p.Part.X+p.Part.W; x++ {
		at := pixel(x, p.Part.Y)
		if img.ColorIndexAt(at.X, at.Y) == inkText && img.ColorIndexAt(at.X, at.Y+4) == inkText {
			columns = append(columns, x)
		}
	}
	if len(columns) < 3 || columns[0] < p.Part.X || columns[0] >= 0 || !slices.Contains(columns, 0) {
		t.Fatalf("lines at the columns %v", columns)
	}
	step := columns[1] - columns[0]
	for i, x := range columns {
		if x%step != 0 || x != columns[0]+i*step {
			t.Errorf("lines at the columns %v, want each %d", columns, step)
		}
	}
	// World (0,0) has a cross, on the corner of tile (0,0) and nowhere else.
	zero := pixel(0, 0)
	for _, d := range []image.Point{{-5, 0}, {5, 0}, {0, -5}, {0, 5}} {
		if at := zero.Add(d); img.ColorIndexAt(at.X, at.Y) != inkText {
			t.Errorf("no cross %v from world (0,0)", d)
		}
	}
	if plain, err := v.Draw(Options{Scale: 5}); err != nil || slices.Contains(plain.Pix, inkText) {
		t.Errorf("a cross on a map without numbers (%v)", err)
	}
	if part, err := v.Draw(Options{Part: Rect{X: 20, Y: 20, W: 30, H: 30}, Scale: 5, Numbers: true}); err != nil || part.ColorIndexAt(part.Rect.Dx()-1, part.Rect.Dy()-1) != uint8(sim.TerrainLightGrass) {
		t.Errorf("a part without world (0,0): %v", err)
	}
	// The minus is one dot high, left of the digits.
	at := pixel(columns[0], p.Part.Y)
	width := len(fmt.Sprint(columns[0])) * digitStep
	minus := image.Pt(at.X-width/2+digitDot/2, digitDot+2*digitDot)
	if img.ColorIndexAt(minus.X, minus.Y) != inkText || img.ColorIndexAt(minus.X, minus.Y-digitDot) == inkText {
		t.Errorf("no minus before the number of column %d", columns[0])
	}
	if at := pixel(-28, -11); img.ColorIndexAt(at.X, at.Y) != inkBuilding {
		t.Error("the building is not where it stands")
	}
	part, err := v.Draw(Options{Part: Rect{X: -10, Y: -5, W: 3, H: 3}, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 9 {
		want := uint8(sim.TerrainLightGrass)
		if i == 4 { // the middle one of the part
			want = sim.TerrainDeepWater
		}
		if got := part.ColorIndexAt(i%3, i/3); got != want {
			t.Errorf("pixel %d of the part has the color %d, want %d", i, got, want)
		}
	}
	if _, err := v.Plan(Options{Part: Rect{X: -90, Y: 0, W: 10, H: 10}}); !errors.Is(err, ErrChoice) {
		t.Errorf("a part west of the land: %v", err)
	}
}

// The narrowest part still has room for its numbers: here one column, with rows of three
// digits and a column of one, and the other way round.
func TestNumbersOnANarrowPart(t *testing.T) {
	v, err := New(Land{W: 260, H: 204, Tiles: make([]byte, 260*204)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []Rect{{X: 0, Y: 120, W: 1, H: 30}, {X: 120, Y: 0, W: 1, H: 1}} {
		p, err := v.Plan(Options{Part: part, Scale: 1, Numbers: true})
		if err != nil {
			t.Fatal(err)
		}
		if need := 3 * digitStep; p.Left < need {
			t.Errorf("part %v: %d pixels for a number of %d", part, p.Left, need)
		}
	}
}

// The size of the picture comes from the land, whatever it is.
func TestSizeFromTheLand(t *testing.T) {
	for _, c := range []struct{ w, h, scale int }{{1, 1, 4}, {300, 7, 4}, {1000, 1000, 4}, {2000, 1500, 2}} {
		v, err := New(Land{W: c.w, H: c.h, Tiles: make([]byte, c.w*c.h)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := v.Plan(Options{})
		if err != nil || p.Scale != c.scale || p.Width != c.w*c.scale || p.Height != c.h*c.scale {
			t.Errorf("%d x %d: %+v, %v", c.w, c.h, p, err)
		}
	}
	if _, err := New(Land{W: 3, H: 3, Tiles: make([]byte, 8)}, nil); err == nil || errors.Is(err, ErrNoLand) {
		t.Errorf("land with a missing tile: %v", err)
	}
	if _, err := New(Land{}, nil); !errors.Is(err, ErrNoLand) {
		t.Errorf("no land: %v", err)
	}
}

func TestPlanRefuses(t *testing.T) {
	v := smallVillage(t)
	for _, o := range []Options{
		{Scale: -1},
		{Scale: MaxSide},
		{Part: Rect{X: 2, Y: 2, W: 3}},
		{Part: Rect{X: 2, Y: 2, W: -3, H: 4}},
		{Part: Rect{X: 12, Y: 0, W: 4, H: 4}},
		{Part: Rect{X: -4, Y: -4, W: 4, H: 4}},
		{Part: Rect{X: 1 << 62, Y: 1 << 62, W: 1 << 62, H: 1 << 62}}, // the sum is too large for an int
		{Part: Rect{X: math.MaxInt, Y: 1, W: 5, H: 5}},
		{Part: Rect{X: 1, Y: math.MinInt, W: 5, H: 5}},
	} {
		if p, err := v.Plan(o); !errors.Is(err, ErrChoice) {
			t.Errorf("%+v: %+v, %v", o, p, err)
		}
		if _, err := v.Draw(o); !errors.Is(err, ErrChoice) {
			t.Errorf("draw %+v: %v", o, err)
		}
	}
}

// The things come out of a Go map in a different order each time. Two that share tiles
// must still look the same, and the version must not change.
func TestSameVillageSamePicture(t *testing.T) {
	things := append(smallThings(),
		Thing{ID: "a", Kind: KindFence, Area: Rect{X: 8, Y: 5, W: 2, H: 2}},
		Thing{ID: "b", Kind: KindCrop, Area: Rect{X: 8, Y: 5, W: 2, H: 2}},
		Thing{ID: "c", Name: "Inn", Kind: KindBuilding, Area: Rect{X: 9, Y: 0, W: 3, H: 3}},
	)
	first, err := New(smallLand(), things)
	if err != nil {
		t.Fatal(err)
	}
	names := func(v *Village) string { // as JSON, which writes a door and not its address
		text, err := json.Marshal(v.Names())
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	want, _ := first.Draw(Options{Scale: 6})
	rng := rand.New(rand.NewPCG(1, 2))
	for range 50 {
		rng.Shuffle(len(things), func(i, j int) { things[i], things[j] = things[j], things[i] })
		v, err := New(smallLand(), things)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := v.Draw(Options{Scale: 6})
		if v.Version() != first.Version() || !bytes.Equal(got.Pix, want.Pix) || names(v) != names(first) {
			t.Fatal("another order of the things gave another map")
		}
	}
}

// Every change that one can see on the map or read in the list gives a new version.
func TestVersion(t *testing.T) {
	seen := map[string]string{smallVillage(t).Version(): "the village as it is"}
	check := func(what string, land Land, things []Thing) {
		t.Helper()
		v, err := New(land, things)
		if err != nil {
			t.Fatal(err)
		}
		if before, ok := seen[v.Version()]; ok {
			t.Errorf("%s has the version of: %s", what, before)
		}
		seen[v.Version()] = what
	}
	painted := smallLand()
	painted.Tiles[30] = sim.TerrainCobblestone
	check("a painted tile", painted, smallThings())
	check("a new building", smallLand(), append(smallThings(), Thing{ID: "inn", Kind: KindBuilding, Area: Rect{X: 1, Y: 5, W: 2, H: 2}}))
	check("a building less", smallLand(), smallThings()[1:])
	for what, change := range map[string]func(*Thing){
		"another name":  func(x *Thing) { x.Name = "Inn" },
		"another place": func(x *Thing) { x.Area.Y++ },
		"another size":  func(x *Thing) { x.Area.W++ },
		"another door":  func(x *Thing) { x.Door = &Tile{X: 9, Y: 2} },
		"no door":       func(x *Thing) { x.Door = nil },
	} {
		things := smallThings()
		change(&things[0])
		check(what, smallLand(), things)
	}
}

func TestNames(t *testing.T) {
	var got []string
	for _, n := range smallVillage(t).Names() {
		got = append(got, n.Name)
	}
	want := []string{"Bridge", "Mill", "Tavern", "Well", "Burying Ground", "The Beverly road"}
	if !slices.Equal(got, want) {
		t.Errorf("names %q, want %q", got, want)
	}
}

func TestPeople(t *testing.T) {
	v := smallVillage(t)
	o := Options{Scale: 8, People: []Person{{At: Tile{X: 2, Y: 5}}, {At: Tile{X: 10, Y: 3}, Player: true}, {At: Tile{X: 50, Y: -3}}}}
	p, _ := v.Plan(o)
	img, err := v.Draw(o)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(smallPicture, ",c_b", ",cvb", 1), "S..BBBBB....", "S..BBBBB..p.", 1)
	if got := tilesOf(t, img, p); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

func TestKeeper(t *testing.T) {
	ctx := context.Background()
	var k Keeper
	draw := func(v *Village, o Options) []byte {
		t.Helper()
		file, err := k.PNG(ctx, v, o)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := png.Decode(bytes.NewReader(file)); err != nil {
			t.Fatalf("not a PNG: %v", err)
		}
		return file
	}
	// Two slices are the same file when they begin at the same byte in memory.
	same := func(a, b []byte) bool { return &a[0] == &b[0] }

	first := draw(smallVillage(t), Options{})
	if !same(first, draw(smallVillage(t), Options{Scale: DefaultScale})) {
		t.Error("the same village in the same size was drawn again")
	}
	if withPeople := draw(smallVillage(t), Options{People: []Person{{}}}); same(first, withPeople) || bytes.Equal(first, withPeople) {
		t.Error("the people are not on the picture")
	}
	if !same(first, draw(smallVillage(t), Options{})) {
		t.Error("a picture with people was kept")
	}
	if same(first, draw(smallVillage(t), Options{Scale: 9})) {
		t.Error("another size gave the kept picture")
	}
	painted := smallLand()
	painted.Tiles[0] = sim.TerrainCobblestone
	changed, err := New(painted, smallThings())
	if err != nil {
		t.Fatal(err)
	}
	before := draw(smallVillage(t), Options{})
	if bytes.Equal(before, draw(changed, Options{})) {
		t.Error("the painted tile is not on the next picture")
	}

	if _, err := k.PNG(ctx, changed, Options{Scale: -1}); !errors.Is(err, ErrChoice) {
		t.Errorf("a bad scale: %v", err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := k.PNG(gone, changed, Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("a caller who has left: %v", err)
	}
}

// Many ask at once, for two villages. Each gets a picture of the right one.
func TestKeeperManyAtOnce(t *testing.T) {
	var k Keeper
	one := smallVillage(t)
	two, err := New(smallLand(), smallThings()[:1])
	if err != nil {
		t.Fatal(err)
	}
	want := map[*Village][]byte{}
	for _, v := range []*Village{one, two} {
		var alone Keeper
		if want[v], err = alone.PNG(context.Background(), v, Options{}); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for i := range 40 {
		v := one
		if i%3 == 0 {
			v = two
		}
		wg.Go(func() {
			got, err := k.PNG(context.Background(), v, Options{})
			if err != nil || !bytes.Equal(got, want[v]) {
				t.Errorf("wrong picture (%v)", err)
			}
		})
	}
	wg.Wait()

	// All for the same picture: it is drawn once, and everybody gets that file.
	var fresh Keeper
	files := make([][]byte, 40)
	for i := range files {
		wg.Go(func() { files[i], _ = fresh.PNG(context.Background(), one, Options{}) })
	}
	wg.Wait()
	for _, file := range files {
		if len(file) == 0 || &file[0] != &files[0][0] {
			t.Fatal("the same picture was drawn more than once")
		}
	}
}

func TestFromVillage(t *testing.T) {
	const closedRoad = "16290000-0000-4000-8000-000000000321" // what lies on it is not on the map (LLM-1629)
	zero, one, three := 0, 1, 3
	assets := map[sim.AssetID]*sim.Asset{
		"house":   {Name: "House South (Small)", Category: "structure", IsObstacle: true, FootprintLeft: 2, FootprintRight: 1, FootprintTop: 4, FootprintBottom: 1, DoorOffsetX: &one, DoorOffsetY: &zero},
		"half":    {Name: "Shed", Category: "structure", DoorOffsetX: &three},
		"bridge":  {Name: "Bridge", Category: "prop", IsPassage: true, FootprintLeft: 2, FootprintRight: 2, FootprintTop: 1},
		"well":    {Name: "Well (Roofed)", Category: "prop", IsObstacle: true, FootprintTop: 3},
		"sign":    {Name: "Wood Sign Post", Category: "sign"},
		"stone":   {Name: "Wall End Stone 1", Category: "burying-ground", IsObstacle: true},
		"oak":     {Name: "Red Oak", Category: "tree", IsObstacle: true},
		"bush":    {Name: "Sage Bush", Category: "bush"},
		"wheat":   {Name: "Wheat", Category: "crops"},
		"fence":   {Name: "Ranch Fence", Category: "fence", IsObstacle: true},
		"crate":   {Name: "Crate", Category: "prop", IsObstacle: true},
		"fern":    {Name: "Fern", Category: "nature"},
		"rock":    {Name: "River Rock", Category: "water-features", IsObstacle: true},
		"lantern": {Name: "Lantern", Category: "structure"},

		sim.TentAssetID:         {Name: "Tent", Category: "structure", IsObstacle: true},
		sim.CampFireAssetID:     {Name: "Camp Fire", Category: "camp", IsObstacle: true},
		sim.CampStoolAssetID:    {Name: "Camp Stool", Category: "camp", IsObstacle: true},
		sim.CampWoodpileAssetID: {Name: "Camp Woodpile", Category: "camp", IsObstacle: true},
		closedRoad:              {Name: "Road mire, west to east, 1 wide", Category: "road-blockage", IsObstacle: true},
	}
	// Each thing stands on a column of its own, at world tile (column, 0).
	columns := []sim.AssetID{"house", "half", "bridge", "well", "sign", "stone", "stone", "oak", "bush", "wheat", "fence", "crate",
		"fern", "rock", "nobody knows this", sim.TentAssetID, sim.CampFireAssetID, sim.CampStoolAssetID, sim.CampWoodpileAssetID, closedRoad}
	objects := map[sim.VillageObjectID]*sim.VillageObject{}
	for i, id := range columns {
		key := sim.VillageObjectID(fmt.Sprintf("%02d", i))
		objects[key] = &sim.VillageObject{ID: key, AssetID: id, Pos: sim.WorldPos{X: float64(i)*sim.TileSize + 5, Y: 7}}
	}
	objects["00"].DisplayName = "Fox Residence"
	objects["01"].Tags = []string{sim.TagBusiness}
	objects["03"].Tags = []string{sim.TagWell}
	objects["05"].DisplayName = "Burying Ground"
	objects["on the house"] = &sim.VillageObject{ID: "on the house", AssetID: "lantern", AttachedTo: "00"}
	objects["nothing"] = nil
	structures := map[sim.StructureID]*sim.Structure{"00": {}, "05": {}, "15": {}}

	v, err := FromVillage(&sim.Terrain{Area: sim.StartArea(), Data: make([]byte, sim.StartMapW*sim.StartMapH)}, assets, objects, structures, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := v.Land().W, v.Land().H; w != sim.StartMapW || h != sim.StartMapH {
		t.Errorf("the land is %d x %d", w, h)
	}
	x, y := 0, 0 // world tile (0,0)
	want := map[string]Thing{
		"00": {Name: "Fox Residence", Kind: KindBuilding, Home: true, Area: Rect{X: x - 2, Y: y - 4, W: 4, H: 6}, Door: &Tile{X: x + 1, Y: y}},
		"01": {Name: "Shed", Kind: KindBuilding, Area: Rect{X: x + 1, Y: y, W: 1, H: 1}}, // half a door is none
		"02": {Name: "Bridge", Kind: KindBridge, Area: Rect{X: x, Y: y - 1, W: 5, H: 2}},
		"03": {Name: "Well (Roofed)", Kind: KindWell, Area: Rect{X: x + 3, Y: y - 3, W: 1, H: 4}},
		"04": {Name: "Wood Sign Post", Kind: KindSign, Area: Rect{X: x + 4, Y: y, W: 1, H: 1}},
		"05": {Name: "Burying Ground", Kind: KindPlace, Area: Rect{X: x + 5, Y: y, W: 1, H: 1}},
		"06": {Name: "Wall End Stone 1", Kind: KindThing, Area: Rect{X: x + 6, Y: y, W: 1, H: 1}},
		"07": {Name: "Red Oak", Kind: KindTree, Area: Rect{X: x + 7, Y: y, W: 1, H: 1}},
		"08": {Name: "Sage Bush", Kind: KindBush, Area: Rect{X: x + 8, Y: y, W: 1, H: 1}},
		"09": {Name: "Wheat", Kind: KindCrop, Area: Rect{X: x + 9, Y: y, W: 1, H: 1}},
		"10": {Name: "Ranch Fence", Kind: KindFence, Area: Rect{X: x + 10, Y: y, W: 1, H: 1}},
		"11": {Name: "Crate", Kind: KindThing, Area: Rect{X: x + 11, Y: y, W: 1, H: 1}},
	}
	for _, got := range v.things {
		w, ok := want[got.ID]
		if !ok {
			t.Errorf("on the map, and should not be: %+v", got)
			continue
		}
		delete(want, got.ID)
		door := fmt.Sprint(got.Door == nil, w.Door == nil)
		if got.Name != w.Name || got.Kind != w.Kind || got.Home != w.Home || got.Area != w.Area || (door != "true true" && (door != "false false" || *got.Door != *w.Door)) {
			t.Errorf("got %+v, want %+v", got, w)
		}
	}
	if len(want) > 0 {
		t.Errorf("not on the map: %v", want)
	}

	if _, err := FromVillage(nil, assets, objects, structures, nil); !errors.Is(err, ErrNoLand) {
		t.Errorf("a village without land: %v", err)
	}
}

// The groups that kindOf knows are those of the catalog that a new village gets.
func TestCategoriesAreInTheCatalog(t *testing.T) {
	file, err := os.ReadFile("../../../migrations/starter.sql")
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, row := range starterfile.Rows(t, string(file), "asset") {
		have[row["category"]] = true
	}
	for _, c := range []string{categoryStructure, categorySign, categoryFence, categoryTree, categoryBush, categoryCrops, categoryWater} {
		if !have[c] {
			t.Errorf("no asset has the category %q", c)
		}
	}
}

// How long one new picture takes, with its file: today's size, and the largest picture.
func BenchmarkPNG(b *testing.B) {
	for _, side := range []struct{ w, h int }{{sim.StartMapW, sim.StartMapH}, {MaxSide / DefaultScale, MaxSide / DefaultScale}} {
		b.Run(fmt.Sprintf("%dx%d", side.w, side.h), func(b *testing.B) {
			rng := rand.New(rand.NewPCG(1, 2))
			land := Land{W: side.w, H: side.h, Tiles: make([]byte, side.w*side.h)}
			for i := range land.Tiles {
				land.Tiles[i] = sim.TerrainLightGrass + byte(rng.IntN(2))
			}
			var things []Thing
			for i := range side.w * side.h / 80 {
				things = append(things, Thing{ID: fmt.Sprint(i), Kind: layers[i%len(layers)],
					Area: Rect{X: rng.IntN(side.w), Y: rng.IntN(side.h), W: 3, H: 3}})
			}
			for b.Loop() {
				v, err := New(land, things)
				if err != nil {
					b.Fatal(err)
				}
				var k Keeper // a new one each time, so that nothing is kept
				if _, err := k.PNG(context.Background(), v, Options{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
