package sim

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// land_growth.go — LLM-1611. Making a village's land bigger, painting a part of it, and
// taking the last growth back. The routes are httpapi/umbilical_terrain.go.
//
// A growth adds rows or columns on one side. No tile that is there gets another number
// (geom.go), so it works in a running village, like a save of painted land: nobody has to
// stop, and every way that somebody is on stays right.
//
// The functions here never change land that is in use. They make new land, which SetTerrain
// or TakeBackGrowth puts under the village.

// Side is the side of the land that grows.
type Side string

const (
	SideNorth Side = "north"
	SideEast  Side = "east"
	SideSouth Side = "south"
	SideWest  Side = "west"
)

// Written land is one string for each row, from north to south, with a digit for each tile
// (TerrainDirt is 1). landAsIs in the place of a digit leaves the tile to the rule: what is
// there stays, and new land carries on from the edge.
const landAsIs = '.'

// widestRoad is how many road tiles side by side at the edge still go on as a road. More
// are a field, or a road that runs along the edge.
const widestRoad = 6

// ErrInvalidPart is written land, or a growth, that does not fit.
var ErrInvalidPart = errors.New("this does not fit the land")

// Grow gives the land with count more rows or columns on a side, and says what part is new.
// drawn is that part as written land. Without it, all of it carries on from the edge: water,
// thick woods and roads go straight on, and everything else becomes dark grass.
func (t *Terrain) Grow(side Side, count int, drawn []string) (grown *Terrain, added Area, err error) {
	if count < 1 || count > MaxMapSide {
		return nil, Area{}, fmt.Errorf("%w: count must be from 1 to %d", ErrInvalidPart, MaxMapSide)
	}
	to := t.Area
	added = t.Area
	switch side {
	case SideNorth:
		to.Y, to.H = t.Y-count, t.H+count
		added.Y, added.H = to.Y, count
	case SideSouth:
		to.H += count
		added.Y, added.H = t.Y+t.H, count
	case SideWest:
		to.X, to.W = t.X-count, t.W+count
		added.X, added.W = to.X, count
	case SideEast:
		to.W += count
		added.X, added.W = t.X+t.W, count
	default:
		return nil, Area{}, fmt.Errorf("%w: side must be north, east, south or west", ErrInvalidPart)
	}
	if err := to.CheckSize(); err != nil {
		return nil, Area{}, err
	}

	grown = &Terrain{Area: to, Data: make([]byte, to.Size())}
	for y := t.Y; y < t.Y+t.H; y++ {
		from := t.Index(t.X, y)
		copy(grown.Data[grown.Index(t.X, y):], t.Data[from:from+t.W])
	}
	goesOn := map[TilePos]byte{}
	for _, run := range t.EdgeRuns(side) {
		for _, at := range run.tiles {
			goesOn[at], _ = t.At(at.X, at.Y)
		}
	}
	for i := range added.Size() {
		at := added.Tile(i)
		edge := TilePos{X: min(max(at.X, t.X), t.X+t.W-1), Y: min(max(at.Y, t.Y), t.Y+t.H-1)}
		tile, ok := goesOn[edge]
		if !ok {
			tile = TerrainDarkGrass
			if was, _ := t.At(edge.X, edge.Y); was == TerrainThickWoods {
				tile = TerrainThickWoods
			}
		}
		grown.Data[grown.Index(at.X, at.Y)] = tile
	}
	if len(drawn) > 0 {
		if _, err := grown.draw(added, drawn); err != nil {
			return nil, Area{}, err
		}
	}
	return grown, added, nil
}

// Paint gives the land with a part of it painted, and says how many tiles are not what they
// were. (x, y) is the north-west tile of the part.
func (t *Terrain) Paint(x, y int, rows []string) (*Terrain, int, error) {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return nil, 0, fmt.Errorf("%w: rows is empty", ErrInvalidPart)
	}
	// The place first, so that x plus a width cannot be too large for an int.
	part := Area{X: x, Y: y, W: len(rows[0]), H: len(rows)}
	if !t.Has(x, y) || part.W > t.X+t.W-x || part.H > t.Y+t.H-y {
		return nil, 0, fmt.Errorf("%w: %d x %d tiles from tile (%d, %d) on are not all on the land, which is %d x %d from tile (%d, %d) on",
			ErrInvalidPart, part.W, part.H, x, y, t.W, t.H, t.X, t.Y)
	}
	painted := &Terrain{Area: t.Area, Data: slices.Clone(t.Data)}
	changed, err := painted.draw(part, rows)
	if err != nil {
		return nil, 0, err
	}
	return painted, changed, nil
}

// Bare gives the land with bare earth on the given tiles, and says how many were something
// else. A tile off the land is an error.
func (t *Terrain) Bare(tiles []TilePos) (*Terrain, int, error) {
	bare := &Terrain{Area: t.Area, Data: slices.Clone(t.Data)}
	changed := 0
	for _, tile := range tiles {
		if !t.Has(tile.X, tile.Y) {
			return nil, 0, fmt.Errorf("%w: tile (%d, %d) is not on the land", ErrInvalidPart, tile.X, tile.Y)
		}
		if i := t.Index(tile.X, tile.Y); bare.Data[i] != TerrainDirt {
			bare.Data[i] = TerrainDirt
			changed++
		}
	}
	return bare, changed, nil
}

// draw puts written land on a part, which lies on the land. Only for land that nobody has
// seen yet.
func (t *Terrain) draw(part Area, rows []string) (changed int, err error) {
	if len(rows) != part.H {
		return 0, fmt.Errorf("%w: %d rows, want %d", ErrInvalidPart, len(rows), part.H)
	}
	for r, row := range rows {
		if len(row) != part.W {
			return 0, fmt.Errorf("%w: row %d has %d tiles, want %d", ErrInvalidPart, r, len(row), part.W)
		}
		for c := range len(row) {
			if row[c] == landAsIs {
				continue
			}
			tile := row[c] - '0' // for a byte before '0' this comes out far above TerrainCleared
			if tile < TerrainDirt || tile > TerrainCleared {
				return 0, fmt.Errorf("%w: row %d, tile %d is %q; a tile is a digit from %d to %d, or %q", ErrInvalidPart,
					r, c, row[c], TerrainDirt, TerrainCleared, landAsIs)
			}
			if i := t.Index(part.X+c, part.Y+r); t.Data[i] != tile {
				t.Data[i] = tile
				changed++
			}
		}
	}
	return changed, nil
}

// Written is a part of the land as written land. What lies off the land is cut off, and
// from says what is left; then rows is empty when nothing is.
func (t *Terrain) Written(part Area) (from Area, rows []string) {
	x0, y0 := max(part.X, t.X), max(part.Y, t.Y)
	from = Area{X: x0, Y: y0, W: min(part.X+part.W, t.X+t.W) - x0, H: min(part.Y+part.H, t.Y+t.H) - y0}
	if from.W < 1 || from.H < 1 {
		return Area{}, nil
	}
	for y := from.Y; y < from.Y+from.H; y++ {
		var row strings.Builder
		for x := from.X; x < from.X+from.W; x++ {
			tile, _ := t.At(x, y)
			row.WriteByte('0' + tile)
		}
		rows = append(rows, row.String())
	}
	return from, rows
}

// EdgeRun is a road or a water that meets the edge of the land: the tiles from From to To
// along it, counted as columns in the north and the south and as rows in the west and the
// east.
type EdgeRun struct {
	Kind     string // "road" or "water"
	From, To int
	tiles    []TilePos
}

// EdgeRuns lists what goes on when the land grows on a side.
func (t *Terrain) EdgeRuns(side Side) []EdgeRun {
	length, at := t.W, func(n int) TilePos { return TilePos{X: t.X + n, Y: t.Y} }
	switch side {
	case SideSouth:
		at = func(n int) TilePos { return TilePos{X: t.X + n, Y: t.Y + t.H - 1} }
	case SideWest:
		length, at = t.H, func(n int) TilePos { return TilePos{X: t.X, Y: t.Y + n} }
	case SideEast:
		length, at = t.H, func(n int) TilePos { return TilePos{X: t.X + t.W - 1, Y: t.Y + n} }
	}
	var runs []EdgeRun
	var run EdgeRun
	end := func() {
		if run.Kind == "water" || run.Kind == "road" && len(run.tiles) <= widestRoad {
			runs = append(runs, run)
		}
		run = EdgeRun{}
	}
	for n := range length {
		p := at(n)
		tile, _ := t.At(p.X, p.Y)
		kind := roadOrWater(tile)
		if kind != run.Kind {
			end()
		}
		along := p.X
		if side == SideWest || side == SideEast {
			along = p.Y
		}
		if len(run.tiles) == 0 {
			run.Kind, run.From = kind, along
		}
		run.To = along
		run.tiles = append(run.tiles, p)
	}
	end()
	return runs
}

func roadOrWater(tile byte) string {
	switch tile {
	case TerrainDirt, TerrainCobblestone:
		return "road"
	case TerrainShallowWater, TerrainDeepWater:
		return "water"
	}
	return ""
}

// GoesOn reports whether the road or the water goes on in the grown land: beside each of its
// tiles is one of the same kind.
func (r EdgeRun) GoesOn(grown *Terrain, side Side) bool {
	step := map[Side]TilePos{SideNorth: {Y: -1}, SideSouth: {Y: 1}, SideWest: {X: -1}, SideEast: {X: 1}}[side]
	return !slices.ContainsFunc(r.tiles, func(p TilePos) bool {
		tile, _ := grown.At(p.X+step.X, p.Y+step.Y)
		return roadOrWater(tile) != r.Kind
	})
}

// SignsLeftBehind lists the road signs that stand at the end of a road now, and would not
// after a growth: the road goes on, and its new end is too far away. The owner has to move
// them. Until then nothing lies on such a road while it is closed (road_blockage.go).
func SignsLeftBehind(before, grown *Terrain, objects map[VillageObjectID]*VillageObject) []*VillageObject {
	atAnEnd := func(t *Terrain, sign *VillageObject) bool { return len(edgeRoad(t, RoadLeavesAt(t, sign))) > 0 }
	return slices.DeleteFunc(RoadSigns(objects), func(sign *VillageObject) bool {
		return !atAnEnd(before, sign) || atAnEnd(grown, sign)
	})
}

// LandGrowth is a growth as the database keeps it: what the land was before.
type LandGrowth struct {
	ID     int64
	At     time.Time
	By     string
	Before *Terrain
}

// TakenBack gives the land without the growth. What was painted since on the land that stays
// is kept, or with ground the way it was before the growth comes back there too. painted is how
// many tiles there are not what they were before the growth.
func (g LandGrowth) TakenBack(now *Terrain, ground bool) (small *Terrain, painted int, err error) {
	b := g.Before
	if b.X < now.X || b.Y < now.Y || b.X+b.W > now.X+now.W || b.Y+b.H > now.Y+now.H || b.Area == now.Area {
		return nil, 0, fmt.Errorf("%w: the land from before the last growth is not a part of the land", ErrInvalidPart)
	}
	small = &Terrain{Area: b.Area, Data: slices.Clone(b.Data)}
	for i := range small.Data {
		at := b.Tile(i)
		tile, _ := now.At(at.X, at.Y)
		if tile == small.Data[i] {
			continue
		}
		painted++
		if !ground {
			small.Data[i] = tile
		}
	}
	return small, painted, nil
}

// InTheWay is one thing on land that would go.
type InTheWay struct {
	Kind string // "thing", "person" or "cart"
	ID   string
	Name string // of a cart it is the id
	At   TilePos
	// Coming: a person who is not there yet, and has a way over it before him.
	Coming bool
}

func (i InTheWay) String() string {
	switch {
	case i.Coming:
		return i.Name + ", who is on the way there"
	case i.Kind == "thing":
		return fmt.Sprintf("%s (object %s) at (%d, %d)", i.Name, i.ID, i.At.X, i.At.Y)
	case i.Kind == "cart":
		return fmt.Sprintf("the cart %s at (%d, %d)", i.ID, i.At.X, i.At.Y)
	}
	return fmt.Sprintf("%s at (%d, %d)", i.Name, i.At.X, i.At.Y)
}

// ErrLandInUse says what is in the way when a growth is to be taken back.
type ErrLandInUse struct{ What []InTheWay }

func (e ErrLandInUse) Error() string {
	const most = 8
	list := make([]string, len(e.What))
	for i, what := range e.What {
		list[i] = what.String()
	}
	more := ""
	if len(list) > most {
		more = fmt.Sprintf(", and %d more", len(list)-most)
		list = list[:most]
	}
	return "something is on the land that would go: " + strings.Join(list, ", ") + more
}

// ErrLandChanged means that somebody else has changed the land in between.
var ErrLandChanged = errors.New("the land has changed")

// CheckTakeBack gives an ErrLandInUse when something stands on the land that is not on keep
// any more, or somebody walks there. It changes nothing.
func CheckTakeBack(keep Area) Command {
	return Command{Fn: func(w *World) (any, error) { return nil, landInUse(w, keep) }}
}

// TakeBackGrowth puts the smaller land under the village, in the same step as the check that
// nothing is on the rest. was is the version that small was made from.
func TakeBackGrowth(small *Terrain, was string) Command {
	return Command{Fn: func(w *World) (any, error) {
		if w.Terrain.Version() != was {
			return nil, ErrLandChanged
		}
		if err := landInUse(w, small.Area); err != nil {
			return nil, err
		}
		return SetTerrain(small).Fn(w)
	}}
}

// landInUse lists what is off keep: things by their footprint, everybody who stands there or
// has a way over it before him, and carts.
//
// MUST be called from inside a Command.Fn.
func landInUse(w *World, keep Area) error {
	off := func(p TilePos) bool { return !keep.Has(p.X, p.Y) }
	var what []InTheWay
	for id, o := range w.VillageObjects {
		if o == nil || o.RoadBlockage() != "" { // it goes by itself when its road is not there
			continue
		}
		at := o.Pos.Tile()
		first, last := at, at
		if a := w.Assets[o.AssetID]; a != nil && o.AttachedTo == "" {
			first = TilePos{X: at.X - a.FootprintLeft, Y: at.Y - a.FootprintTop}
			last = TilePos{X: at.X + a.FootprintRight, Y: at.Y + a.FootprintBottom}
		}
		// The land is a rectangle, so with two opposite corners all of it is on the land.
		if off(first) || off(last) || doorIsOff(w, o, off) {
			name := o.DisplayName
			if a := w.Assets[o.AssetID]; name == "" && a != nil {
				name = a.Name
			}
			what = append(what, InTheWay{Kind: "thing", ID: string(id), Name: name, At: at})
		}
	}
	for id, a := range w.Actors {
		if a == nil {
			continue
		}
		switch {
		case off(a.Pos):
			what = append(what, InTheWay{Kind: "person", ID: string(id), Name: a.DisplayName, At: a.Pos})
		case a.MoveIntent != nil && (a.MoveIntent.Destination.Position != nil && off(*a.MoveIntent.Destination.Position) ||
			slices.ContainsFunc(wayAhead(a), off)):
			what = append(what, InTheWay{Kind: "person", ID: string(id), Name: a.DisplayName, At: a.Pos, Coming: true})
		}
	}
	for id, c := range w.Environment.Carts {
		stands := slices.ContainsFunc(tilesOfBlock(c.At), off)
		for tile := range cartStandsOn(w, c) {
			stands = stands || off(tile)
		}
		if stands || !c.standsOn(keep) {
			what = append(what, InTheWay{Kind: "cart", ID: string(id), Name: string(id), At: c.At})
		}
	}
	if len(what) == 0 {
		return nil
	}
	// Out of Go maps, which have another order each time.
	slices.SortFunc(what, func(a, b InTheWay) int {
		return cmp.Or(cmp.Compare(a.String(), b.String()), cmp.Compare(a.ID, b.ID))
	})
	return ErrLandInUse{What: what}
}

// doorIsOff reports whether the tile before a building's door is off the land.
func doorIsOff(w *World, o *VillageObject, off func(TilePos) bool) bool {
	a := w.Assets[o.AssetID]
	if a == nil || a.DoorOffsetX == nil || a.DoorOffsetY == nil {
		return false
	}
	return off(o.Pos.Tile().Add(TileOffset{DX: *a.DoorOffsetX, DY: *a.DoorOffsetY}))
}

// wayAhead is the part of somebody's way that he has not walked yet.
func wayAhead(a *Actor) []GridPoint {
	way := a.MoveIntent.Path
	if i := slices.Index(way, a.Pos); i >= 0 {
		return way[i:]
	}
	return way
}
