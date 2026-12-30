package sim

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// road_signs.go — LLM-1545. A road sign is a signpost that leads to other villages
// (VillageObject.LeadsTo). A journey starts at one and ends at one.
//
// The sign holds the ids of the villages. Its name ("Beverly road") is made here out of
// their names and written into DisplayName, so that every place that shows a name of an
// object shows this one, and a village that gets another name renames its signs.
//
// The state of a road is in village_neighbors.go, what people know of it in road_news.go.

// AssetCategorySign is the catalog's group of signposts.
const AssetCategorySign = "sign"

// MaxSignVillages is the most villages that one sign may lead to.
const MaxSignVillages = 6

// RoadSignReach is how near a sign somebody reads it, in tiles: the distance at which one is
// "near the Well" (SightingNearPlaceTiles).
const RoadSignReach = SightingNearPlaceTiles

var (
	// ErrNotASign: only a signpost that stands by itself can lead to a village.
	ErrNotASign = errors.New("only a signpost of the catalog's group \"sign\" can lead to another village")
	// ErrBadSignVillages: the list of villages is not one that a sign can have.
	ErrBadSignVillages = errors.New("a sign cannot lead there")
	// ErrSignNamesItself: a road sign has its name from its villages.
	ErrSignNamesItself = errors.New("this sign has its name from the villages that it leads to")

	// Why a journey cannot start (World.JourneyTo).
	ErrNoRoadSign     = errors.New("no road leads there from this village")
	ErrRoadImpassable = errors.New("the road is impassable")
	ErrNoRoadYet      = errors.New("the road there is not open yet")
)

// IsRoadSign reports whether o is a sign that leads to another village. Nil-safe.
func (o *VillageObject) IsRoadSign() bool { return o != nil && len(o.LeadsTo) > 0 }

// RoadSigns lists the signs that lead to another village, by id: a Go map has another order
// each time.
func RoadSigns(objects map[VillageObjectID]*VillageObject) []*VillageObject {
	var out []*VillageObject
	for _, o := range objects {
		if o.IsRoadSign() {
			out = append(out, o)
		}
	}
	slices.SortFunc(out, func(a, b *VillageObject) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

func (w *World) roadSigns() []*VillageObject { return RoadSigns(w.VillageObjects) }

// UnknownVillageError: the coordinator has a list of the villages, and this one is not in it.
type UnknownVillageError struct{ VillageID string }

func (e *UnknownVillageError) Error() string {
	return "there is no village " + e.VillageID + " to connect with"
}

// SignElsewhereError: another sign leads to that village already. A connection of two villages
// is one sign in each, so that it is clear where a traveler leaves and where he arrives.
type SignElsewhereError struct {
	VillageID string
	SignID    VillageObjectID
	SignName  string
	At        TilePos
}

func (e *SignElsewhereError) Error() string {
	return fmt.Sprintf("the sign %q at tile (%d,%d) leads there already", e.SignName, e.At.X, e.At.Y)
}

// JourneyTo is nil if a journey to that village can start now. It knows of a road that
// closes at once, and not only when the sign says so. World goroutine.
func (w *World) JourneyTo(villageID string) error {
	if len(w.signsTo(villageID)) == 0 {
		return ErrNoRoadSign
	}
	switch {
	case w.leaving.on, w.isOldSign(villageID):
		return ErrRoadImpassable
	case w.roadTo(w.neighbors.now.Load(), villageID).open:
		return nil
	case w.KnownVillages[villageID].NoRoad:
		return ErrNoRoadYet
	}
	return ErrRoadImpassable
}

func (w *World) signsTo(villageID string) []*VillageObject {
	return slices.DeleteFunc(w.roadSigns(), func(o *VillageObject) bool { return !slices.Contains(o.LeadsTo, villageID) })
}

// SignTo is the sign for a village that is nearest to from, or nil. World goroutine.
func (w *World) SignTo(villageID string, from TilePos) *VillageObject {
	return nearestSign(w.signsTo(villageID), from)
}

func nearestSign(signs []*VillageObject, from TilePos) *VillageObject {
	if len(signs) == 0 {
		return nil
	}
	return slices.MinFunc(signs, func(a, b *VillageObject) int {
		return cmp.Or(cmp.Compare(from.Chebyshev(a.Pos.Tile()), from.Chebyshev(b.Pos.Tile())), cmp.Compare(a.ID, b.ID))
	})
}

// arrivalPlace is where somebody stands who comes from another village: at the sign for it,
// where that stands in this moment, if he can walk from there to where he is going. Without a sign, or with none that has a way in, he comes in on
// a road at the edge of the map: nobody gets stuck because the owner has moved something.
// villageID may be "" for "from somewhere".
func arrivalPlace(w *World, a *Actor, villageID string) (Position, bool) {
	grid, err := buildWalkGrid(w)
	if err != nil {
		return Position{}, false
	}
	// He goes home, or to his work. A guest has neither here: he goes where a traveler goes.
	to, anchor := a.HomeStructureID, a.Pos
	if to == "" {
		to = a.WorkStructureID
	}
	if to == "" {
		if sid, at, ok := pickVisitorDestination(w); ok {
			to, anchor = sid, at
		}
	}
	reaches := func(from Position) bool {
		if door, ok := structureEntryTile(w, to); ok {
			return FindPath(grid, from, door) != nil
		}
		path, _ := FindPathToAdjacent(grid, from, anchor)
		return path != nil
	}
	for _, sign := range w.signsTo(villageID) {
		if at, ok := pickSignSlot(w, sign, a, grid, nil, reaches); ok {
			return at, true
		}
	}
	return pickVisitorEdgeTileFor(w, grid, to, anchor, inputsRandOrDefault(nil))
}

// pickSignSlot is a free tile beside a sign that has a way: reaches is asked for each. A sign
// can stand in a fence or at a stream, with tiles on both sides, and the choice of a tile
// goes by the id of the person, so the wrong side would be wrong for him for ever.
func pickSignSlot(w *World, sign *VillageObject, a *Actor, grid *WalkGrid, reserved map[Position]struct{}, reaches func(Position) bool) (Position, bool) {
	asset := w.Assets[sign.AssetID]
	if asset == nil {
		return Position{}, false
	}
	noWay := func(p Position) bool { return !reaches(p) }
	return pickVisitorSlotAtPin(w, computeLoiterTile(sign, asset), a, grid, reserved, noWay, nil, string(sign.ID))
}

// signVillages is what a sign leads to, with the names. A village without a name is left
// out: there is no road to it yet, and it can only have an id until the coordinator lists it.
func signVillages(o *VillageObject, known map[string]KnownVillage) []KnownVillage {
	var out []KnownVillage
	for _, id := range o.LeadsTo {
		if v := known[id]; v.Name != "" {
			out = append(out, v)
		}
	}
	return out
}

// roadSignName is the name of the road: "Beverly road", "Beverly and Ipswich road". Names
// that do not fit into the column are left out here; the words of the sign have them all.
func roadSignName(o *VillageObject, known map[string]KnownVillage) string {
	villages := signVillages(o, known)
	for n := len(villages); n > 0; n-- {
		names := make([]string, n)
		for i := range names {
			names[i] = villages[i].Name
		}
		if name := andList(names) + " road"; utf8.RuneCountInString(name) <= MaxVillageObjectDisplayNameLen {
			return name
		}
	}
	return "road out of the village"
}

// RoadSignWords is what is painted on a road sign: only the name, "Beverly Road", with a
// capital as on a board. It never says that a road is impassable or not open yet (Jeff,
// 2026-12-28): the road itself shows that, and RoadState and NoRoadTo tell it to people.
func RoadSignWords(o *VillageObject, known map[string]KnownVillage) string {
	villages := signVillages(o, known)
	if len(villages) == 0 {
		return "Road out of the village"
	}
	names := make([]string, len(villages))
	for i, v := range villages {
		names[i] = v.Name
	}
	return andList(names) + " Road"
}

// RoadState is how the road of a sign is, for the people who stand there: "The Beverly road",
// or "The Beverly road is impassable". Of a village to which there is no road yet it has only
// the name; NoRoadTo has those.
func RoadState(o *VillageObject, known map[string]KnownVillage) string {
	var all, shut []string
	for _, v := range signVillages(o, known) {
		all = append(all, v.Name)
		if !v.Open && !v.NoRoad {
			shut = append(shut, v.Name)
		}
	}
	switch {
	case len(all) == 0:
		return "The road out of the village"
	case len(shut) == 0:
		return "The " + andList(all) + " road"
	case len(shut) == len(all):
		return "The " + andList(all) + " road is impassable"
	}
	return "The " + andList(all) + " road. The way to " + andList(shut) + " is impassable"
}

// NoRoadTo names the villages of a sign to which there is no road yet: "Beverly and Lynn", or
// "another village" when nobody here knows the name of one. "" when there is a road to each.
func NoRoadTo(o *VillageObject, known map[string]KnownVillage) string {
	var names []string
	unnamed := false
	for _, id := range o.LeadsTo {
		switch v := known[id]; {
		case v.Name == "":
			unnamed = true
		case v.NoRoad:
			names = append(names, v.Name)
		}
	}
	if unnamed {
		names = append(names, "another village")
	}
	return andList(names)
}

// andList joins names as one says them: "Beverly, Ipswich and Lynn".
func andList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// SetRoadSignResult is what a sign is after SetRoadSign.
type SetRoadSignResult struct {
	ID          VillageObjectID
	DisplayName string
	LeadsTo     []string
	Words       string // "" for a signpost that leads nowhere
	// MovedFrom are the signs that led to one of these villages before.
	MovedFrom []VillageObjectID
}

// SetRoadSign makes a signpost lead to these villages, or to none. It is the same for a post
// that has just been placed and for one that leads somewhere already.
//
// There need be no road to a village: the sign asks for one, and it opens when the other
// village has a sign to us (village_connections.go). A village that the coordinator does not
// list is refused. Without a list nobody can say which villages there are, so then any id is
// taken, and the sign gets its name with the next list.
//
// When another sign leads to one of them, this refuses with a *SignElsewhereError, or with
// move takes the village off that sign.
func SetRoadSign(id VillageObjectID, villageIDs []string, move bool, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		o := w.VillageObjects[id]
		if o == nil {
			return nil, ErrVillageObjectNotFound
		}
		asset := w.Assets[o.AssetID]
		if _, building := w.Structures[StructureID(id)]; building || asset == nil || asset.Category != AssetCategorySign || o.AttachedTo != "" {
			return nil, ErrNotASign
		}
		w.settleRoads(now) // a village that has just been listed can be named
		if len(villageIDs) > MaxSignVillages {
			return nil, fmt.Errorf("%w: at most %d villages", ErrBadSignVillages, MaxSignVillages)
		}
		list := w.VillageList()
		var leads []string
		for _, raw := range villageIDs {
			village, err := ParseVillageID(raw)
			switch {
			case err != nil:
				return nil, fmt.Errorf("%w: %v", ErrBadSignVillages, err)
			case village == w.Settings.VillageID:
				return nil, fmt.Errorf("%w: that is this village", ErrBadSignVillages)
			case slices.Contains(leads, village):
				return nil, fmt.Errorf("%w: %s is named twice", ErrBadSignVillages, village)
			}
			// Where one of our signs leads already, one may lead further. Or nobody could take
			// another village off that sign, or move it. And a village to which a road is open is
			// there, also when the list with it comes some seconds later.
			_, listed := list[village]
			if list != nil && !listed && len(w.signsTo(village)) == 0 && !w.roadTo(w.neighbors.now.Load(), village).open {
				return nil, &UnknownVillageError{village}
			}
			leads = append(leads, village)
		}
		var others []*VillageObject
		for _, other := range w.roadSigns() {
			i := slices.IndexFunc(other.LeadsTo, func(v string) bool { return slices.Contains(leads, v) })
			if other == o || i < 0 {
				continue
			}
			if !move {
				return nil, &SignElsewhereError{VillageID: other.LeadsTo[i], SignID: other.ID, SignName: other.DisplayName, At: other.Pos.Tile()}
			}
			others = append(others, other)
		}
		// All is checked, and from here on nothing is refused.
		for _, village := range leads {
			known, ok := w.KnownVillages[village]
			switch {
			case !ok:
				known = KnownVillage{Name: list[village].Name, NoRoad: true}
			case w.isOldSign(village) && len(w.signsTo(village)) == 0:
				// The owner chooses it anew, out of the list of the coordinator that there is now.
				known.Name = cmp.Or(list[village].Name, known.Name)
			default: // an old sign that is set once more, or moved, is still an old one
				continue
			}
			known.Coordinator = w.Settings.CoordinatorAddress
			w.setKnownVillage(village, known)
		}
		out := SetRoadSignResult{ID: id, LeadsTo: slices.Clone(leads)}
		for _, other := range others {
			rest := slices.DeleteFunc(slices.Clone(other.LeadsTo), func(v string) bool { return slices.Contains(leads, v) })
			w.pointSign(other, rest, now)
			out.MovedFrom = append(out.MovedFrom, other.ID)
		}
		w.pointSign(o, leads, now)
		out.DisplayName = o.DisplayName
		if o.IsRoadSign() {
			out.Words = RoadSignWords(o, w.KnownVillages)
		}
		return out, nil
	}}
}

// pointSign sets where a sign leads, and tells the clients.
func (w *World) pointSign(o *VillageObject, leads []string, now time.Time) {
	if slices.Equal(leads, o.LeadsTo) {
		return
	}
	o.LeadsTo = leads
	w.repaintSign(o, now)
	// People stand closer to a road sign than to a post (computeLoiterTile), and the editor
	// shows the place.
	x, y := EffectiveLoiterOffset(o, w.Assets[o.AssetID])
	w.emit(&VillageObjectLoiterOffsetChanged{
		ObjectID: o.ID, LoiterOffsetX: o.LoiterOffsetX, LoiterOffsetY: o.LoiterOffsetY,
		EffectiveLoiterOffsetX: x, EffectiveLoiterOffsetY: y, At: now,
	})
	log.Printf("sim/roads: the sign %s leads to %d villages now: %q", o.ID, len(leads), o.DisplayName)
}

// repaintSign gives a sign its name and tells the clients what it says.
func (w *World) repaintSign(o *VillageObject, now time.Time) {
	name, words := "", ""
	if o.IsRoadSign() {
		name, words = roadSignName(o, w.KnownVillages), RoadSignWords(o, w.KnownVillages)
	}
	if o.DisplayName != name {
		o.DisplayName = name
		w.emit(&VillageObjectDisplayNameChanged{ObjectID: o.ID, DisplayName: name, At: now})
	}
	w.emit(&RoadSignChanged{ObjectID: o.ID, Words: words, LeadsTo: SignRoads(o, w.KnownVillages), At: now})
}

// SignRoad is one village that a sign leads to, as the sign has it. Name is "" as long as
// only the id is known. NoRoad: there is no road yet, which is not the same as a closed one.
type SignRoad struct {
	VillageID string `json:"id"`
	Name      string `json:"name"`
	Open      bool   `json:"open"`
	NoRoad    bool   `json:"no_road,omitempty"`
}

// SignRoads lists the villages of a sign in its order.
func SignRoads(o *VillageObject, known map[string]KnownVillage) []SignRoad {
	out := []SignRoad{}
	for _, id := range o.LeadsTo {
		out = append(out, SignRoad{VillageID: id, Name: known[id].Name, Open: known[id].Open, NoRoad: known[id].NoRoad})
	}
	return out
}

// RoadSignChanged is emitted when a sign says something else than before: it leads to other
// villages, one of them has another name, or a road has opened or closed. Words is "" when
// it is an ordinary signpost again.
type RoadSignChanged struct {
	EventBase
	ObjectID VillageObjectID
	Words    string
	LeadsTo  []SignRoad
	At       time.Time
}

func (RoadSignChanged) isSimEvent() {}

// tellWalkersToLostSigns tells everybody who is on the way to a sign that is taken away.
// The walk itself ends at its next step, because the place is gone. Call it before the
// signs are deleted.
func tellWalkersToLostSigns(w *World, root VillageObjectID, now time.Time) {
	sign := w.VillageObjects[root] // nothing hangs a sign on something else
	if !sign.IsRoadSign() {
		return
	}
	for _, a := range w.Actors {
		if a.MoveIntent != nil && a.MoveIntent.Destination.ObjectID != nil && *a.MoveIntent.Destination.ObjectID == root {
			RecordChangeNotice(w, a, SignGoneChange{Road: sign.DisplayName}, now)
		}
	}
}

// SignGoneChange is what somebody reads whose sign was taken away while he walked to it.
type SignGoneChange struct {
	Road string `json:"road"` // "Beverly road"
}

func (SignGoneChange) isNoticeData()    {}
func (SignGoneChange) Kind() NoticeKind { return NoticeKindSignGone }

func (c SignGoneChange) Line() string {
	if c.Road == "" {
		return ""
	}
	return "You gave up your walk to the " + c.Road + ": the signpost there has been taken down."
}

// NearestRoadSign is the sign that somebody at this tile can read, or nil.
func NearestRoadSign(objects map[VillageObjectID]*VillageObject, at TilePos) *VillageObject {
	var best *VillageObject
	for _, o := range RoadSigns(objects) {
		d := at.Chebyshev(o.Pos.Tile())
		if d <= RoadSignReach && (best == nil || d < at.Chebyshev(best.Pos.Tile())) {
			best = o
		}
	}
	return best
}

// resolveRoadSignByName finds the sign that a villager means by "the Beverly road", "the
// road to Beverly" or "Beverly". Where a road leads is known to all, like where a building
// stands, so it is found at any distance. The nearest wins.
func resolveRoadSignByName(w *World, a *Actor, name string) (VillageObjectID, bool) {
	var best *VillageObject
	for _, o := range w.roadSigns() {
		if !roadSignCalled(o, w.KnownVillages, name) {
			continue
		}
		if best == nil || a.Pos.Chebyshev(o.Pos.Tile()) < a.Pos.Chebyshev(best.Pos.Tile()) {
			best = o
		}
	}
	if best == nil {
		return "", false
	}
	return best.ID, true
}

func roadSignCalled(o *VillageObject, known map[string]KnownVillage, name string) bool {
	if placeNameMatches(o.DisplayName, name) {
		return true
	}
	for _, v := range signVillages(o, known) {
		for _, form := range []string{"%s", "%s road", "road to %s", "way to %s", "sign to %s", "%s sign", "%s road sign"} {
			if placeNameMatches(fmt.Sprintf(form, v.Name), name) {
				return true
			}
		}
	}
	return false
}

// RoadDirection is the side of the village on which a road leaves it: "west". For a sign that
// does not stand at the edge it is the part of the village in which the sign stands.
func RoadDirection(t *Terrain, o *VillageObject) string {
	land, at := t.Where(), RoadLeavesAt(t, o)
	side := ""
	switch at.Y {
	case land.Y:
		side = "north"
	case land.Y + land.H - 1:
		side = "south"
	}
	switch at.X {
	case land.X:
		side += "west"
	case land.X + land.W - 1:
		side += "east"
	}
	if side != "" {
		return side
	}
	dx := float64(at.X) - (float64(land.X) + float64(land.W-1)/2)
	dy := float64(at.Y) - (float64(land.Y) + float64(land.H-1)/2)
	// Tiles count to the south, and a circle to the north.
	eighth := int(math.Round(math.Atan2(-dy, dx)/(math.Pi/4))+8) % 8
	return []string{"east", "northeast", "north", "northwest", "west", "southwest", "south", "southeast"}[eighth]
}

// noteAtEdge is how far from the edge of the land a sign, and the road beside it, may be so
// that the road counts as leaving the map there.
const noteAtEdge = 8

// RoadLeavesAt is the tile where the road of a sign leaves the map: the road tile at the
// edge that is nearest to the sign. For a sign that does not stand at the edge, it is the
// sign's own tile.
func RoadLeavesAt(t *Terrain, o *VillageObject) TilePos {
	sign := o.Pos.Tile()
	best, found := sign, false
	land := t.Where()
	for y := sign.Y - noteAtEdge; y <= sign.Y+noteAtEdge; y++ {
		for x := sign.X - noteAtEdge; x <= sign.X+noteAtEdge; x++ {
			if x != land.X && x != land.X+land.W-1 && y != land.Y && y != land.Y+land.H-1 {
				continue
			}
			if b, ok := t.At(x, y); !ok || b != TerrainDirt && b != TerrainCobblestone {
				continue
			}
			// By steps and not by king's moves, or many tiles would be equally near.
			p := TilePos{X: x, Y: y}
			if d := steps(p, sign); !found || d < steps(best, sign) {
				best, found = p, true
			}
		}
	}
	return best
}

func steps(a, b TilePos) int { return max(a.X-b.X, b.X-a.X) + max(a.Y-b.Y, b.Y-a.Y) }

// Codes of BeyondTheEdge.
const (
	EdgeRoad  = "road"  // the road of a sign goes on there
	EdgeWoods = "woods" // there is nothing
)

// BeyondTheEdge is what a player reads who wants to walk off the map to this tile: at a
// road sign how that road is, and anywhere else that there are only woods, and where the roads
// are. code and words are "" in a village without a road sign: there the edge is only the
// end of the map, as it always was.
func (s *Snapshot) BeyondTheEdge(to TilePos) (code, words string) {
	signs := RoadSigns(s.VillageObjects)
	if len(signs) == 0 {
		return "", ""
	}
	land := s.Terrain.Where()
	edge := TilePos{X: min(max(to.X, land.X), land.X+land.W-1), Y: min(max(to.Y, land.Y), land.Y+land.H-1)}
	var here *VillageObject
	near := RoadSignReach + 1
	for _, o := range signs {
		// The road may leave the map a little beside its sign.
		if d := min(edge.Chebyshev(o.Pos.Tile()), edge.Chebyshev(RoadLeavesAt(s.Terrain, o))); d < near {
			here, near = o, d
		}
	}
	if here != nil {
		return EdgeRoad, s.roadWords(here)
	}
	words = "There are only woods that way."
	for _, o := range signs {
		if !slices.ContainsFunc(o.LeadsTo, func(id string) bool { return !s.KnownVillages[id].NoRoad }) {
			continue // there is no road
		}
		words += " The " + o.DisplayName + " leaves the village to the " + RoadDirection(s.Terrain, o) + "."
	}
	return EdgeWoods, words
}

// roadWords is how the road of a sign is, for a player who wants to use it.
func (s *Snapshot) roadWords(sign *VillageObject) string {
	words := RoadState(sign, s.KnownVillages) + "."
	if none := NoRoadTo(sign, s.KnownVillages); none != "" {
		words += " There is no way through to " + none + "."
	}
	if lies := s.BlockedRoads[sign.ID].Short(); lies != "" {
		words += " " + lies
	}
	return words
}
