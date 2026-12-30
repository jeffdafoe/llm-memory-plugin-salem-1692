package sim

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Fence runs (LLM-637, LLM-638) — the authoring command behind the editor's
// drag-to-fence tool, and the canonical place a fence is placed for whatever
// later lets a player buy and lay fencing.
//
// A fence asset is an ordinary obstacle asset whose STATES are the pieces of a
// fence sheet, one piece to a world tile, each state tagged with the role it
// plays. A cell may be larger than the tile (the zigzag rail fence, whose rails
// reach over it); see fenceSegmentPos for the anchor it then needs. Piece selection lives here, not in
// the client: the client sends the two corners of a drag in world pixels, the
// engine floors them to tiles, lays the ring, picks each tile's piece from its
// NEIGHBOURS (LLM-638 — so runs connect: a line drawn onto the end of another
// turns that end into a corner), validates every tile, and mints the segments
// as one world command. A closed ring of segments is a sealed pen for every
// walker with no new pathfinding mechanism — pathfind.go stamps each obstacle
// tile impassable and A* is 4-connected. Gates are separate placements (the
// pack's gate assets), dropped by hand into a gap the operator opens with a
// single-segment delete.
//
// THE TAG, NOT THE STATE NAME, IS THE CONTRACT (as with berry growth stages):
// pieces resolve through Asset.StateForTag. A sheet whose pen template is laid
// out differently authors its own cells against the same tags.
//
// NEIGHBOURS MEAN SAME-ASSET SEGMENTS. A ranch fence does not join a picket
// fence or a stone wall — different art — so the neighbour set for a tile is
// the placed segments of the SAME asset on its four edge-adjacent tiles.

// Fence piece tags. A state may carry several where one cell serves several
// roles (the ranch sheet's bottom-left corner is also a line's left end).
const (
	TagFenceCornerTL = "fence-corner-tl"
	TagFenceCornerTR = "fence-corner-tr"
	TagFenceCornerBL = "fence-corner-bl"
	TagFenceCornerBR = "fence-corner-br"
	TagFenceH        = "fence-h"        // horizontal mid: post with rails both sides
	TagFenceV        = "fence-v"        // vertical mid: the side edges of a pen
	TagFenceVTop     = "fence-v-top"    // free-standing vertical line, top end
	TagFenceVBottom  = "fence-v-bottom" // free-standing vertical line, bottom end
	TagFenceEndLeft  = "fence-end-left" // free-standing horizontal line, left end
	TagFenceEndRight = "fence-end-right"
	TagFencePost     = "fence-post" // a lone post: no neighbours
)

// Fence join tags (LLM-1634): where a run branches off a straight one, named for the side
// that the branch goes to, and the cross. OPTIONAL: an asset without one shows the
// straight piece there (fencePieceFor), as the ranch fence does, whose posts look the same
// with a side run or without.
const (
	TagFenceTeeN  = "fence-tee-n"
	TagFenceTeeE  = "fence-tee-e"
	TagFenceTeeS  = "fence-tee-s"
	TagFenceTeeW  = "fence-tee-w"
	TagFenceCross = "fence-cross"
)

// TagFenceOddSuffix on a piece or join tag ("fence-h-odd") marks its picture for the odd
// tiles, those whose x + y is odd. OPTIONAL as the joins are. The zigzag rail fence has them:
// its rails run from the middle of one tile to the middle of the next, and its joints swing
// to and fro, so two tiles beside each other never show the same picture.
const TagFenceOddSuffix = "-odd"

// fenceJoinTags lists the optional joins.
var fenceJoinTags = []string{TagFenceTeeN, TagFenceTeeE, TagFenceTeeS, TagFenceTeeW, TagFenceCross}

// fencePieceTags is the full vocabulary a fence asset must carry. With pieces
// chosen by neighbourhood any tag can be needed by any run, so the asset is
// checked for all of them up front rather than per shape.
var fencePieceTags = []string{
	TagFenceCornerTL, TagFenceCornerTR, TagFenceCornerBL, TagFenceCornerBR,
	TagFenceH, TagFenceV, TagFenceVTop, TagFenceVBottom,
	TagFenceEndLeft, TagFenceEndRight, TagFencePost,
}

// FenceRunTagPrefix prefixes the per-instance object tag every segment of one
// run carries ("fence-run:<id>"), so a pen can be removed as a unit
// (DeleteFenceRun) and the editor can tell a fence segment from any other
// obstacle. The id is fresh per PlaceFenceRun. A segment SHARED by several
// runs — the junction post where one line was drawn onto another — carries
// every run's tag, and survives until the last of them is deleted.
const FenceRunTagPrefix = "fence-run:"

// MaxFenceRunSegments bounds one placement. A 60x60 pen is 236 segments; the cap
// exists so a runaway drag across the map cannot mint thousands of objects in a
// single command, not to size pens.
const MaxFenceRunSegments = 400

// ErrFenceAssetUnsupported: the asset is not an obstacle, or lacks a state for
// one of the fence piece tags — it is not a fence asset, or its sheet was
// authored incomplete.
var ErrFenceAssetUnsupported = errors.New("asset is not a complete fence asset")

// ErrFenceRunTooLarge: the drag would mint more than MaxFenceRunSegments.
var ErrFenceRunTooLarge = errors.New("fence run too large")

// ErrFenceRunNothingNew: every tile of the run already holds a segment of this
// asset — the drag retraces existing fence and would mint nothing.
var ErrFenceRunNothingNew = errors.New("fence run adds no segments")

// ErrFenceTileBlocked: a ring tile is not fenceable — off the grid, water,
// inside an obstacle footprint, or held by some other obstacle (a different
// fence asset included). Wrapped by FenceTileBlocked so the caller can name the
// tile; match with errors.Is.
var ErrFenceTileBlocked = errors.New("fence tile blocked")

// ErrFenceRunNotFound: no object carries the run tag.
var ErrFenceRunNotFound = errors.New("fence run not found")

// FenceTileBlocked carries the first offending tile of a refused run. Tile is the
// tile's number; X/Y are world pixels — the tile's top-left, or the clamped corner
// when a corner is off the map and there is no tile to name (OffMap).
type FenceTileBlocked struct {
	Tile   TilePos
	OffMap bool
	X, Y   float64
}

func (e *FenceTileBlocked) Error() string {
	if e.OffMap {
		return fmt.Sprintf("%v: off the map", ErrFenceTileBlocked)
	}
	return fmt.Sprintf("%v at tile (%d,%d)", ErrFenceTileBlocked, e.Tile.X, e.Tile.Y)
}

func (e *FenceTileBlocked) Unwrap() error { return ErrFenceTileBlocked }

// fencePieceFor is THE piece predicate: which tag a fence tile takes given
// which of its four edge neighbours are fence (same asset). Corners, ends and
// mids all derive from it; a lone run yields exactly the vocabulary a
// rectangle or line would be drawn with by hand. Three or four neighbours give
// the straight piece — E+W present reads as a post with rails both sides (`h`),
// N+S with one side as a plain post (`v`); the rails of the side neighbour run
// into the post, which is what a top-down junction looks like anyway. An asset
// with art of its own for a join shows that instead (fenceJoinFor). Pure; the
// client preview mirrors it (editor.gd _fence_piece_for, pinned by
// tests/fence_run_test.gd).
func fencePieceFor(n, e, s, w bool) string {
	switch {
	case e && w:
		return TagFenceH
	case n && s:
		return TagFenceV
	case e && s:
		return TagFenceCornerTL
	case w && s:
		return TagFenceCornerTR
	case e && n:
		return TagFenceCornerBL
	case w && n:
		return TagFenceCornerBR
	case e:
		return TagFenceEndLeft
	case w:
		return TagFenceEndRight
	case s:
		return TagFenceVTop
	case n:
		return TagFenceVBottom
	default:
		return TagFencePost
	}
}

// fenceJoinFor is the optional tag of a tile with three or four neighbours, and
// "" with fewer. The client mirrors it too (editor.gd _fence_join_for).
func fenceJoinFor(n, e, s, w bool) string {
	switch {
	case n && e && s && w:
		return TagFenceCross
	case n && e && w:
		return TagFenceTeeN
	case n && e && s:
		return TagFenceTeeE
	case e && s && w:
		return TagFenceTeeS
	case n && s && w:
		return TagFenceTeeW
	default:
		return ""
	}
}

// fenceRunSize is the number of tiles fenceRunTiles would lay over the
// inclusive rectangle [a,b] — 1 for a post, w or h for a line, the ring's
// perimeter otherwise — computed from the dimensions so the cap can be applied
// without building the run.
func fenceRunSize(a, b TilePos) int {
	w := a.X - b.X
	if w < 0 {
		w = -w
	}
	h := a.Y - b.Y
	if h < 0 {
		h = -h
	}
	w++
	h++
	switch {
	case w == 1 && h == 1:
		return 1
	case h == 1:
		return w
	case w == 1:
		return h
	default:
		return 2*w + 2*h - 4
	}
}

// fenceRunTiles is the GEOMETRY of a run: the ring tiles of the inclusive
// rectangle [a,b] (either corner order) in row-major order — a single tile, a
// line, or the perimeter with the interior untouched. Pieces are not decided
// here; fencePieceFor does that once the neighbourhood is known. Pure, so the
// client's preview mirrors it exactly.
func fenceRunTiles(a, b TilePos) []TilePos {
	minX, maxX := a.X, b.X
	if minX > maxX {
		minX, maxX = maxX, minX
	}
	minY, maxY := a.Y, b.Y
	if minY > maxY {
		minY, maxY = maxY, minY
	}
	var out []TilePos
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if x == minX || x == maxX || y == minY || y == maxY {
				out = append(out, TilePos{X: x, Y: y})
			}
		}
	}
	return out
}

// fenceSegmentPos is where a segment's anchor goes so a piece of one tile, drawn
// with the asset's anchor, fills its tile exactly: the tile's world-pixel
// origin plus the anchor fraction of a tile. A larger cell is laid the same way,
// so what it reaches over the tile splits by the anchor: with the anchor y at
// 0.875, 24 px more than a tile are 21 above it and 3 below. With the standing
// anchor (0.5, 0.85) that is (+16, +27.2), and WorldPos.Tile() floors back to
// the same tile — which is what the obstacle stamp keys on. An anchor_y of 1.0
// would land on the next tile's top edge, so the asset is authored below it.
func fenceSegmentPos(t TilePos, asset *Asset) WorldPos {
	origin := t.Origin()
	return WorldPos{
		X: origin.X + asset.AnchorX*TileSize,
		Y: origin.Y + asset.AnchorY*TileSize,
	}
}

// fenceCornerTile converts one drag corner from world pixels to its
// tile, refusing a corner off the village's land with *FenceTileBlocked. The
// pixel range is checked BEFORE the float→int conversion in WorldPos.Tile():
// a finite value beyond the int range converts implementation-specifically in
// Go, so a tile-side bounds check alone is not a reliable guard for a direct
// engine caller. Off-grid corners report the clamped pixel position rather
// than a tile, since there is no tile to name.
func fenceCornerTile(land Area, x, y float64) (TilePos, error) {
	from, to := land.Pixels()
	if x < from.X || x >= to.X || y < from.Y || y >= to.Y {
		return TilePos{}, &FenceTileBlocked{
			OffMap: true,
			X:      math.Max(from.X, math.Min(x, to.X)),
			Y:      math.Max(from.Y, math.Min(y, to.Y)),
		}
	}
	return WorldPos{X: x, Y: y}.Tile(), nil
}

// isFenceAsset reports whether an asset is fence-capable: an obstacle carrying
// the horizontal mid piece. The cheap membership test the delete path and the
// client use; fenceAssetCheck is the full one a placement needs.
func isFenceAsset(asset *Asset) bool {
	return asset != nil && asset.IsObstacle && asset.StateForTag(TagFenceH) != nil
}

// fenceAssetCheck refuses an asset that is not an obstacle (a fence that does
// not block would render as a fence and not seal a pen) or lacks a state for
// any piece tag (with pieces chosen by neighbourhood, any of them can be needed
// by any run).
func fenceAssetCheck(asset *Asset) error {
	if !asset.IsObstacle {
		return fmt.Errorf("%w: asset is not an obstacle", ErrFenceAssetUnsupported)
	}
	for _, tag := range fencePieceTags {
		if !hasPlainPiece(asset, tag) {
			return fmt.Errorf("%w: missing %s", ErrFenceAssetUnsupported, tag)
		}
	}
	return nil
}

// fenceAssetTiles indexes the placed segments of one fence asset by tile — the
// neighbour set every piece decision reads. Built per command; a few hundred
// segments against a few hundred objects is nothing.
func fenceAssetTiles(w *World, assetID AssetID) map[TilePos]*VillageObject {
	tiles := make(map[TilePos]*VillageObject)
	for _, obj := range w.VillageObjects {
		if obj == nil || obj.AssetID != assetID {
			continue
		}
		t := obj.Pos.Tile()
		// Two segments on one tile cannot happen through this file (a shared
		// tile is reused, never re-minted); if an out-of-band write managed it,
		// keep the lower id so the choice is stable.
		if prev, dup := tiles[t]; dup && prev.ID < obj.ID {
			continue
		}
		tiles[t] = obj
	}
	return tiles
}

// hasPlainPiece reports whether the asset shows the piece out of every season. Only then can
// it be laid: with a picture for the snow alone there would be nothing to show without snow.
func hasPlainPiece(asset *Asset, tag string) bool {
	return seasonState(asset, tag, []string{lookSummer}) != ""
}

// fencePieceAt resolves the piece tag for tile t against the occupied set: the
// join's own tag where the asset has art for it, else the piece; and of that the
// one for odd tiles, where t is odd and the asset has it. The client mirrors it
// (editor.gd _fence_run_segments).
func fencePieceAt(asset *Asset, occupied map[TilePos]*VillageObject, t TilePos) string {
	_, n := occupied[TilePos{X: t.X, Y: t.Y - 1}]
	_, e := occupied[TilePos{X: t.X + 1, Y: t.Y}]
	_, s := occupied[TilePos{X: t.X, Y: t.Y + 1}]
	_, w := occupied[TilePos{X: t.X - 1, Y: t.Y}]
	tag := fencePieceFor(n, e, s, w)
	if join := fenceJoinFor(n, e, s, w); join != "" && hasPlainPiece(asset, join) {
		tag = join
	}
	if odd := tag + TagFenceOddSuffix; (t.X+t.Y)&1 == 1 && hasPlainPiece(asset, odd) {
		tag = odd
	}
	return tag
}

// fenceStateAt is the name of the state that the segment on tile t shows: its piece, in the
// season look that looks asks for (seasonLooksNow) where the asset has one. "" only for an
// asset that fenceAssetCheck refuses.
func fenceStateAt(asset *Asset, occupied map[TilePos]*VillageObject, t TilePos, looks []string) string {
	return seasonState(asset, fencePieceAt(asset, occupied, t), looks)
}

// fencePieceOfState is the piece tag that a state of a fence carries, "" for a state that is
// no piece (a break). The season sweep keeps a segment on its piece by it (berry_state.go), so
// on a fence with season art every state must carry exactly one.
func fencePieceOfState(s *AssetState) string {
	if s == nil {
		return ""
	}
	for _, tag := range s.Tags {
		piece := strings.TrimSuffix(tag, TagFenceOddSuffix)
		if slices.Contains(fencePieceTags, piece) || slices.Contains(fenceJoinTags, piece) {
			return tag
		}
	}
	return ""
}

// fenceNeighbourTiles lists the four edge-adjacent tiles of t.
func fenceNeighbourTiles(t TilePos) [4]TilePos {
	return [4]TilePos{
		{X: t.X, Y: t.Y - 1}, {X: t.X + 1, Y: t.Y}, {X: t.X, Y: t.Y + 1}, {X: t.X - 1, Y: t.Y},
	}
}

// fenceNews collects what a change does to segments that stand already, so that the command
// tells of it as suits: one by one (each), or of many at once (together). A field that shares
// two long sides with its neighbors changes eighty of them, and a page is given up when 64
// frames wait for it (LLM-1635).
type fenceNews struct {
	tagged  []*VillageObject
	flipped []*VillageObjectStateChanged
}

func (n *fenceNews) each(w *World, now time.Time) {
	for _, obj := range n.tagged {
		w.emit(&VillageObjectTagsUpdated{ObjectID: obj.ID, Tags: append([]string(nil), obj.Tags...), At: now})
	}
	for _, evt := range n.flipped {
		w.emit(evt)
	}
}

func (n *fenceNews) together(w *World, now time.Time) {
	var changed []ChangedObject
	seen := map[VillageObjectID]bool{}
	add := func(obj *VillageObject) {
		if obj != nil && !seen[obj.ID] {
			seen[obj.ID] = true
			changed = append(changed, ChangedObject{ID: obj.ID, State: obj.CurrentState, Tags: append([]string{}, obj.Tags...)})
		}
	}
	for _, obj := range n.tagged {
		add(obj)
	}
	for _, evt := range n.flipped {
		add(w.VillageObjects[evt.ObjectID])
	}
	for some := range slices.Chunk(changed, objectsPerEvent) {
		w.emit(&VillageObjectsChanged{Objects: some, At: now})
	}
}

// refenceTiles re-resolves the piece of every placed segment on the given
// tiles against the occupied set, flipping state only where it changed, and puts
// each flip into news for the caller to tell of. A tag with no state on the
// asset leaves the segment as it is (cannot happen for an asset that passed
// fenceAssetCheck). Tiles with no segment are skipped. Returns the ids flipped.
func refenceTiles(w *World, news *fenceNews, asset *Asset, occupied map[TilePos]*VillageObject, tiles []TilePos) []VillageObjectID {
	var flipped []VillageObjectID
	now := time.Now().UTC()
	looks := seasonLooksNow(w, now)
	seen := make(map[TilePos]bool, len(tiles))
	for _, t := range tiles {
		if seen[t] {
			continue
		}
		seen[t] = true
		obj, ok := occupied[t]
		if !ok || obj == nil {
			continue
		}
		state := fenceStateAt(asset, occupied, t, looks)
		if state == "" || obj.CurrentState == state {
			continue
		}
		news.flipped = append(news.flipped, &VillageObjectStateChanged{ObjectID: obj.ID, FromState: obj.CurrentState, ToState: state, At: now})
		obj.CurrentState = state
		flipped = append(flipped, obj.ID)
	}
	return flipped
}

// refenceAroundRemoved re-resolves the surviving same-asset neighbours of tiles
// whose segments were just removed — a detached line gets its end cap back, a
// broken ring its corners. Called by DeleteFenceRun and DeleteVillageObject
// after the removal.
func refenceAroundRemoved(w *World, news *fenceNews, asset *Asset, removed []TilePos) {
	if asset == nil || !isFenceAsset(asset) {
		return
	}
	occupied := fenceAssetTiles(w, asset.ID)
	var around []TilePos
	for _, t := range removed {
		for _, n := range fenceNeighbourTiles(t) {
			around = append(around, n)
		}
	}
	refenceTiles(w, news, asset, occupied, around)
}

// fenceRemovalInfo is the immutable per-object metadata a removal needs
// afterwards: which asset it was and which tile it stood on.
type fenceRemovalInfo struct {
	assetID AssetID
	tile    TilePos
}

// fenceRemovalSnapshot captures every object's asset and tile BEFORE a delete
// cascade runs, so the tiles of every removed FENCE segment — the root and any
// segment that went with it as an attachment — can be re-resolved around
// afterwards. deleteObjectCascade returns ids after it has dropped them from
// the map, which is why the snapshot is taken first; it copies VALUES, not
// object pointers, so it stays true even if the cascade ever clears fields on
// the objects it removes. O(objects) per delete, a few hundred small structs.
func fenceRemovalSnapshot(w *World) map[VillageObjectID]fenceRemovalInfo {
	snap := make(map[VillageObjectID]fenceRemovalInfo, len(w.VillageObjects))
	for id, obj := range w.VillageObjects {
		if obj == nil {
			continue
		}
		snap[id] = fenceRemovalInfo{assetID: obj.AssetID, tile: obj.Pos.Tile()}
	}
	return snap
}

// refenceAfterCascade re-resolves around every removed fence segment in
// `removed`, looked up in the pre-delete snapshot, grouped by asset so each
// asset's neighbour index is built once. Non-fence objects are ignored.
func refenceAfterCascade(w *World, news *fenceNews, snap map[VillageObjectID]fenceRemovalInfo, removed []VillageObjectID) {
	byAsset := make(map[AssetID][]TilePos)
	for _, id := range removed {
		info, ok := snap[id]
		if !ok || !isFenceAsset(w.Assets[info.assetID]) {
			continue
		}
		byAsset[info.assetID] = append(byAsset[info.assetID], info.tile)
	}
	for assetID, tiles := range byAsset {
		refenceAroundRemoved(w, news, w.Assets[assetID], tiles)
	}
}

// fencePiecesFor chooses the state of each new tile of a run and reserves the tiles in
// occupied. A new tile's piece depends on the other new tiles as much as on the segments that
// stand already, so all of them are reserved before the first is chosen.
func fencePiecesFor(w *World, asset *Asset, occupied map[TilePos]*VillageObject, fresh []TilePos, now time.Time) map[TilePos]string {
	for _, t := range fresh {
		occupied[t] = nil
	}
	looks := seasonLooksNow(w, now)
	pieces := make(map[TilePos]string, len(fresh))
	for _, t := range fresh {
		pieces[t] = fenceStateAt(asset, occupied, t, looks)
	}
	return pieces
}

// joinFenceRun ties a run that has just been laid to the fence that stood there: the shared
// segments get the run's tags, and they and every other neighbor of a new tile choose their
// piece again. occupied must hold the new segments.
func joinFenceRun(w *World, news *fenceNews, asset *Asset, occupied map[TilePos]*VillageObject, fresh []TilePos, shared []*VillageObject, tags []string) (sharedIDs, restated []VillageObjectID) {
	sharedIDs = make([]VillageObjectID, 0, len(shared))
	var touched []TilePos
	for _, seg := range shared {
		added := false
		for _, tag := range tags {
			if !seg.HasTag(tag) {
				seg.Tags = append(seg.Tags, tag)
				added = true
			}
		}
		if added {
			news.tagged = append(news.tagged, seg)
		}
		sharedIDs = append(sharedIDs, seg.ID)
		touched = append(touched, seg.Pos.Tile())
	}
	isNew := make(map[TilePos]bool, len(fresh))
	for _, t := range fresh {
		isNew[t] = true
	}
	for _, t := range fresh {
		for _, n := range fenceNeighbourTiles(t) {
			if !isNew[n] {
				touched = append(touched, n)
			}
		}
	}
	return sharedIDs, refenceTiles(w, news, asset, occupied, touched)
}

// PlaceFenceRunResult is the outcome of a PlaceFenceRun command: the run's id
// (the value after FenceRunTagPrefix on every segment), the NEW segments in
// row-major order, the existing segments the run shares (junction posts, now
// also tagged with this run), and the existing segments whose piece changed
// because the run attached to them.
type PlaceFenceRunResult struct {
	RunID    string
	Objects  []*VillageObject
	Shared   []VillageObjectID
	Restated []VillageObjectID
}

// PlaceFenceRun returns a Command that lays a fence run of the given asset over
// the tile rectangle spanned by two world-pixel corners (x1,y1)-(x2,y2), any
// corner order. Validation is complete before any mutation, so a refused run
// places nothing: ErrUnknownAsset; ErrInvalidObjectPosition (non-finite
// coords); ErrFenceAssetUnsupported (not an obstacle, or a piece state missing);
// ErrFenceRunTooLarge (sized from the corners before anything is laid out);
// a *FenceTileBlocked (wrapping ErrFenceTileBlocked) naming the first tile that
// is not fenceable — a corner off the grid, or a ring tile that is not walkable
// on the standard walk grid (water, an obstacle footprint, another obstacle);
// or ErrFenceRunNothingNew when every ring tile already holds a segment of this
// asset.
//
// A ring tile already holding a segment of the SAME asset is shared, not
// blocked: the run reuses it as a junction, adds its run tag to it, and the
// segment's piece is re-resolved with the new neighbours (the end cap of a line
// becomes a corner when a second line is drawn onto it). Every new segment is
// minted through the shared placement path (placeVillageObject) with the piece
// its neighbourhood — new tiles plus existing same-asset segments — dictates,
// tagged FenceRunTagPrefix+RunID, and announced with VillageObjectCreated then
// VillageObjectTagsUpdated so a live client holds the tag without a reload.
// Existing neighbours of the new tiles are re-resolved too, each change
// announced with VillageObjectStateChanged.
func PlaceFenceRun(assetID AssetID, x1, y1, x2, y2 float64, placedBy string) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			for _, v := range []float64{x1, y1, x2, y2} {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return nil, ErrInvalidObjectPosition
				}
			}
			asset, ok := w.Assets[assetID]
			if !ok || asset == nil {
				return nil, ErrUnknownAsset
			}
			if err := fenceAssetCheck(asset); err != nil {
				return nil, err
			}
			// Bound the corners and size the run BEFORE laying it out, so a
			// caller handing in huge finite coordinates (this command is the
			// validation boundary, not the HTTP route) cannot make
			// fenceRunTiles allocate an enormous slice or overflow the
			// width/height arithmetic. A corner off the grid is a blocked tile
			// — the same answer the per-tile walk check would give.
			a, err := fenceCornerTile(w.Terrain.Where(), x1, y1)
			if err != nil {
				return nil, err
			}
			b, err := fenceCornerTile(w.Terrain.Where(), x2, y2)
			if err != nil {
				return nil, err
			}
			if fenceRunSize(a, b) > MaxFenceRunSegments {
				return nil, ErrFenceRunTooLarge
			}
			tiles := fenceRunTiles(a, b)

			occupied := fenceAssetTiles(w, assetID)
			grid, err := buildWalkGrid(w)
			if err != nil {
				return nil, err
			}
			var fresh []TilePos
			var shared []*VillageObject
			for _, t := range tiles {
				if seg, ok := occupied[t]; ok {
					shared = append(shared, seg)
					continue
				}
				if !grid.CanWalk(t.X, t.Y) {
					at := t.Origin()
					return nil, &FenceTileBlocked{Tile: t, X: at.X, Y: at.Y}
				}
				fresh = append(fresh, t)
			}
			if len(fresh) == 0 {
				return nil, ErrFenceRunNothingNew
			}

			runID := newUUIDv4()
			runTag := FenceRunTagPrefix + runID
			now := time.Now().UTC()

			// The pieces are chosen before anything is minted, so the created event
			// carries the right state.
			pieces := fencePiecesFor(w, asset, occupied, fresh, now)
			objects := make([]*VillageObject, 0, len(fresh))
			for _, t := range fresh {
				obj := placeVillageObject(w, assetID, asset, fenceSegmentPos(t, asset), "", placedBy, pieces[t])
				obj.Tags = append(obj.Tags, runTag)
				w.emit(&VillageObjectTagsUpdated{
					ObjectID: obj.ID,
					Tags:     append([]string(nil), obj.Tags...),
					At:       now,
				})
				occupied[t] = obj
				objects = append(objects, obj)
			}

			var news fenceNews
			sharedIDs, restated := joinFenceRun(w, &news, asset, occupied, fresh, shared, []string{runTag})
			news.each(w, now)

			return PlaceFenceRunResult{RunID: runID, Objects: objects, Shared: sharedIDs, Restated: restated}, nil
		},
	}
}

// FenceRunIDOf returns the first run id carried by a fence segment's tags (""
// when the object carries no FenceRunTagPrefix tag). Nil-safe. A shared
// junction post carries several; FenceRunIDsOf lists them all.
func FenceRunIDOf(o *VillageObject) string {
	ids := FenceRunIDsOf(o)
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// FenceRunIDsOf returns every run id carried by a segment's tags, in tag order.
func FenceRunIDsOf(o *VillageObject) []string {
	if o == nil {
		return nil
	}
	var ids []string
	for _, t := range o.Tags {
		if strings.HasPrefix(t, FenceRunTagPrefix) {
			ids = append(ids, strings.TrimPrefix(t, FenceRunTagPrefix))
		}
	}
	return ids
}

// DeleteFenceRunResult lists every object removed (children before parents,
// deleteObjectCascade order) and every shared segment that was only released —
// still standing for another run, with this run's tag removed.
type DeleteFenceRunResult struct {
	DeletedIDs  []VillageObjectID
	ReleasedIDs []VillageObjectID
}

// DeleteFenceRun returns a Command that removes a run: every object tagged
// FenceRunTagPrefix+runID, plus anything attached to those segments (the same
// cascade DeleteVillageObject performs), emitting one VillageObjectDeleted per
// removed object. A segment that also carries ANOTHER run's tag is a junction
// post shared with that run: it is released (this run's tag removed,
// VillageObjectTagsUpdated emitted) rather than deleted, and survives until the
// last run using it goes. Afterwards the surviving neighbours of every removed
// tile are re-resolved so a detached line gets its end cap back. A segment that
// was promoted to a structure is refused as in DeleteVillageObject
// (ErrVillageObjectIsStructure) before anything is removed. ErrFenceRunNotFound
// when no object carries the tag — a run already deleted, or a bad id.
func DeleteFenceRun(runID string) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			now := time.Now().UTC()
			var news fenceNews
			removed, released, err := removeFenceRun(w, &news, runID)
			if err != nil {
				return nil, err
			}
			for _, id := range removed {
				w.emit(&VillageObjectDeleted{ObjectID: id, At: now})
			}
			news.each(w, now)
			return DeleteFenceRunResult{DeletedIDs: removed, ReleasedIDs: released}, nil
		},
	}
}

// removeFenceRun is the work of DeleteFenceRun. The caller tells of what was removed, and of
// the news.
func removeFenceRun(w *World, news *fenceNews, runID string) (removed, released []VillageObjectID, err error) {
	runID = strings.TrimSpace(runID)
	ids := objectsTagged(w, FenceRunTagPrefix+runID)
	if runID == "" || len(ids) == 0 {
		return nil, nil, ErrFenceRunNotFound
	}
	for _, id := range ids {
		if _, ok := w.Structures[StructureID(id)]; ok {
			return nil, nil, ErrVillageObjectIsStructure
		}
	}
	// Every removed object — root segments AND whatever cascades with them
	// — is looked up in this pre-delete snapshot for the re-resolution.
	snap := fenceRemovalSnapshot(w)
	for _, id := range ids {
		// A segment may already be gone as an overlay of an earlier one.
		obj, ok := w.VillageObjects[id]
		if !ok || obj == nil {
			continue
		}
		if len(FenceRunIDsOf(obj)) > 1 {
			releaseFromRun(obj, runID)
			news.tagged = append(news.tagged, obj)
			released = append(released, obj.ID)
			continue
		}
		removed = append(removed, deleteObjectCascade(w, id)...)
	}
	refenceAfterCascade(w, news, snap, removed)
	return removed, released, nil
}

// releaseFromRun takes a shared segment out of a run that is being removed. The segment
// stands on for the other run. A field's fence is a run with the id of the field (field.go),
// so the field's tag goes too: with it left on, a later removal of the field would take a
// piece of its neighbor's fence.
func releaseFromRun(obj *VillageObject, runID string) {
	obj.Tags = slices.DeleteFunc(obj.Tags, func(t string) bool {
		return t == FenceRunTagPrefix+runID || t == FieldTagPrefix+runID
	})
}

// objectsTagged lists the objects that carry tag, by id.
func objectsTagged(w *World, tag string) []VillageObjectID {
	var ids []VillageObjectID
	for id, obj := range w.VillageObjects {
		if obj != nil && obj.HasTag(tag) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}
