package sim

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"
)

// fenceTestAssetID is the fence asset every fence test places.
const fenceTestAssetID AssetID = "ranch-fence"

// fenceTestAsset mirrors the LLM-637 catalog row: one asset, one state per
// piece, the role carried by the TAG (a cell that serves two roles carries
// both). IDs are distinct so StateForTag is deterministic.
func fenceTestAsset() *Asset {
	return &Asset{
		ID: fenceTestAssetID, Name: "Ranch Fence", Category: "fence", DefaultState: "h",
		AnchorX: 0.5, AnchorY: 0.85, IsObstacle: true,
		States: []AssetState{
			{ID: 1, State: "corner-tl", Tags: []string{TagFenceCornerTL}},
			{ID: 2, State: "h", Tags: []string{TagFenceH}},
			{ID: 3, State: "corner-tr", Tags: []string{TagFenceCornerTR}},
			{ID: 4, State: "v-top", Tags: []string{TagFenceVTop}},
			{ID: 5, State: "v", Tags: []string{TagFenceV}},
			{ID: 6, State: "v-bottom", Tags: []string{TagFenceVBottom, TagFencePost}},
			{ID: 7, State: "corner-bl", Tags: []string{TagFenceCornerBL, TagFenceEndLeft}},
			{ID: 8, State: "corner-br", Tags: []string{TagFenceCornerBR, TagFenceEndRight}},
		},
	}
}

// TestFencePieceFor pins the full 16-case neighbour matrix (LLM-638). The
// client preview mirrors this table in editor.gd _fence_piece_for, pinned by
// tests/fence_run_test.gd — change both or neither.
func TestFencePieceFor(t *testing.T) {
	cases := []struct {
		n, e, s, w bool
		want       string
	}{
		{false, false, false, false, TagFencePost},
		{false, true, false, false, TagFenceEndLeft},
		{false, false, false, true, TagFenceEndRight},
		{false, false, true, false, TagFenceVTop},
		{true, false, false, false, TagFenceVBottom},
		{false, true, false, true, TagFenceH},
		{true, false, true, false, TagFenceV},
		{false, true, true, false, TagFenceCornerTL},
		{false, false, true, true, TagFenceCornerTR},
		{true, true, false, false, TagFenceCornerBL},
		{true, false, false, true, TagFenceCornerBR},
		// Three and four: E+W wins as h, then N+S as v.
		{true, true, false, true, TagFenceH},
		{false, true, true, true, TagFenceH},
		{true, true, true, true, TagFenceH},
		{true, true, true, false, TagFenceV},
		{true, false, true, true, TagFenceV},
	}
	for _, tc := range cases {
		if got := fencePieceFor(tc.n, tc.e, tc.s, tc.w); got != tc.want {
			t.Errorf("fencePieceFor(n=%v e=%v s=%v w=%v) = %s, want %s", tc.n, tc.e, tc.s, tc.w, got, tc.want)
		}
	}
}

// TestFenceRunTiles pins the geometry — ring tiles in row-major order, corner
// order irrelevant — and TestFenceRunShapesResolveAsDrawn that an ISOLATED run
// resolves through the neighbour predicate to exactly the hand-drawn vocabulary
// (post / capped line / capped vertical / cornered ring): nothing visible
// changed for a lone run when pieces went neighbour-aware.
func TestFenceRunTiles(t *testing.T) {
	tp := func(x, y int) TilePos { return TilePos{X: x, Y: y} }
	cases := []struct {
		name string
		a, b TilePos
		want []TilePos
	}{
		{"1x1", tp(5, 5), tp(5, 5), []TilePos{tp(5, 5)}},
		{"4x1", tp(5, 5), tp(8, 5), []TilePos{tp(5, 5), tp(6, 5), tp(7, 5), tp(8, 5)}},
		{"1x4 bottom-up", tp(5, 8), tp(5, 5), []TilePos{tp(5, 5), tp(5, 6), tp(5, 7), tp(5, 8)}},
		{"4x3 from bottom-right", tp(8, 7), tp(5, 5), []TilePos{
			tp(5, 5), tp(6, 5), tp(7, 5), tp(8, 5),
			tp(5, 6), tp(8, 6),
			tp(5, 7), tp(6, 7), tp(7, 7), tp(8, 7)}},
		{"2x2", tp(5, 5), tp(6, 6), []TilePos{tp(5, 5), tp(6, 5), tp(5, 6), tp(6, 6)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fenceRunTiles(tc.a, tc.b); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("tiles = %v, want %v", got, tc.want)
			}
			if got, want := fenceRunSize(tc.a, tc.b), len(tc.want); got != want {
				t.Errorf("fenceRunSize = %d, want %d", got, want)
			}
		})
	}
}

func TestFenceRunShapesResolveAsDrawn(t *testing.T) {
	tp := func(x, y int) TilePos { return TilePos{X: x, Y: y} }
	resolve := func(a, b TilePos) []string {
		occupied := make(map[TilePos]*VillageObject)
		tiles := fenceRunTiles(a, b)
		for _, tile := range tiles {
			occupied[tile] = nil
		}
		var out []string
		for _, tile := range tiles {
			out = append(out, fencePieceAt(fenceTestAsset(), occupied, tile))
		}
		return out
	}
	cases := []struct {
		name string
		a, b TilePos
		want []string
	}{
		{"post", tp(5, 5), tp(5, 5), []string{TagFencePost}},
		{"line", tp(5, 5), tp(8, 5), []string{TagFenceEndLeft, TagFenceH, TagFenceH, TagFenceEndRight}},
		{"vertical", tp(5, 8), tp(5, 5), []string{TagFenceVTop, TagFenceV, TagFenceV, TagFenceVBottom}},
		{"ring", tp(8, 7), tp(5, 5), []string{
			TagFenceCornerTL, TagFenceH, TagFenceH, TagFenceCornerTR,
			TagFenceV, TagFenceV,
			TagFenceCornerBL, TagFenceH, TagFenceH, TagFenceCornerBR}},
		{"2x2", tp(5, 5), tp(6, 6), []string{TagFenceCornerTL, TagFenceCornerTR, TagFenceCornerBL, TagFenceCornerBR}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolve(tc.a, tc.b); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("pieces = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestFenceSegmentPos: a segment's anchor lands inside its own tile (so the
// obstacle stamp keys on the drawn tile) and the sprite's top-left — anchor
// minus anchor fraction × tile — is the tile origin exactly.
func TestFenceSegmentPos(t *testing.T) {
	asset := fenceTestAsset()
	tile := TilePos{X: 3, Y: 7}
	pos := fenceSegmentPos(tile, asset)
	if got := pos.Tile(); got != tile {
		t.Fatalf("Tile() of segment pos = %v, want %v", got, tile)
	}
	wantX, wantY := 3*TileSize, 7*TileSize
	if gotX, gotY := pos.X-asset.AnchorX*TileSize, pos.Y-asset.AnchorY*TileSize; gotX != wantX || gotY != wantY {
		t.Errorf("sprite top-left = (%v,%v), want tile origin (%v,%v)", gotX, gotY, wantX, wantY)
	}
}

// TestFenceRunIDOf reads run ids off a segment's tags and "" off anything else.
func TestFenceRunIDOf(t *testing.T) {
	shared := &VillageObject{Tags: []string{"shop", FenceRunTagPrefix + "abc", FenceRunTagPrefix + "def"}}
	if got := FenceRunIDOf(shared); got != "abc" {
		t.Errorf("got %q, want abc", got)
	}
	if got := FenceRunIDsOf(shared); !reflect.DeepEqual(got, []string{"abc", "def"}) {
		t.Errorf("ids = %v, want [abc def]", got)
	}
	if got := FenceRunIDOf(&VillageObject{Tags: []string{"shop"}}); got != "" {
		t.Errorf("got %q, want empty", got)
	}
	if got := FenceRunIDOf(nil); got != "" {
		t.Errorf("nil: got %q", got)
	}
}

// TestFenceJoins: a tile with three or four neighbours has an optional tag of its own
// (LLM-1634). An asset that carries it shows it, the ranch fence keeps the straight piece,
// and with fewer neighbours there is no such tag. The client mirrors the table in editor.gd
// _fence_join_for, pinned by tests/fence_run_test.gd.
func TestFenceJoins(t *testing.T) {
	want := map[[4]bool]string{
		{true, true, false, true}: TagFenceTeeN,
		{true, true, true, false}: TagFenceTeeE,
		{false, true, true, true}: TagFenceTeeS,
		{true, false, true, true}: TagFenceTeeW,
		{true, true, true, true}:  TagFenceCross,
	}
	ranch, zigzag := fenceTestAsset(), fenceTestAsset()
	for i, tag := range fenceJoinTags {
		zigzag.States = append(zigzag.States, AssetState{ID: AssetStateID(20 + i), State: tag, Tags: []string{tag}})
	}
	// Art for a join in the snow alone is none: without snow there would be no picture.
	snowOnly := fenceTestAsset()
	for i, tag := range fenceJoinTags {
		snowOnly.States = append(snowOnly.States, AssetState{ID: AssetStateID(20 + i), State: tag, Tags: []string{tag, "season-winter-snowy"}})
	}
	// And one with art for the odd tiles, of two pieces and a join only.
	oddArt := fenceTestAsset()
	oddTags := []string{TagFenceV, TagFenceCornerTL, TagFenceTeeN}
	oddArt.States = append(oddArt.States, AssetState{ID: 30, State: "tee-n", Tags: []string{TagFenceTeeN}})
	for i, tag := range oddTags {
		oddArt.States = append(oddArt.States, AssetState{ID: AssetStateID(31 + i), State: tag + "-odd", Tags: []string{tag + TagFenceOddSuffix}})
	}
	for ways := range 32 {
		at := TilePos{X: 5, Y: -5}
		if ways >= 16 { // an odd tile, and north of the first row
			at.X, ways = 4, ways-16
		}
		n, e, s, w := ways&1 != 0, ways&2 != 0, ways&4 != 0, ways&8 != 0
		join := want[[4]bool{n, e, s, w}]
		if got := fenceJoinFor(n, e, s, w); got != join {
			t.Errorf("fenceJoinFor(n=%v e=%v s=%v w=%v) = %q, want %q", n, e, s, w, got, join)
		}
		occupied := map[TilePos]*VillageObject{at: nil}
		for i, there := range []bool{n, e, s, w} {
			if there {
				occupied[fenceNeighbourTiles(at)[i]] = nil
			}
		}
		piece := fencePieceFor(n, e, s, w)
		if got := fencePieceAt(ranch, occupied, at); got != piece {
			t.Errorf("ways %d: the ranch fence shows %q, want %q", ways, got, piece)
		}
		for _, tier := range []SnowTier{SnowTierNone, SnowTierDeep} {
			got := fenceStateAt(snowOnly, occupied, at, seasonLookChain(time.January, tier))
			if want := ranch.StateForTag(piece).State; got != want {
				t.Errorf("ways %d, snow %d: a fence with joins for the snow alone shows %q, want %q", ways, tier, got, want)
			}
		}
		want := piece
		if join == TagFenceTeeN {
			want = join
		}
		if at.X == 4 && slices.Contains(oddTags, want) {
			want += "-odd"
		}
		if got := fencePieceAt(oddArt, occupied, at); got != want {
			t.Errorf("ways %d at %v: a fence with art for odd tiles shows %q, want %q", ways, at, got, want)
		}
		if join != "" {
			piece = join
		}
		if got := fencePieceAt(zigzag, occupied, at); got != piece {
			t.Errorf("ways %d: a fence with join art shows %q, want %q", ways, got, piece)
		}
	}
}

// A piece that every fence needs must have a picture without a season too.
func TestFenceAssetCheckWantsPlainPieces(t *testing.T) {
	a := fenceTestAsset()
	if err := fenceAssetCheck(a); err != nil {
		t.Fatalf("the ranch fence: %v", err)
	}
	a.FindState("v").Tags = []string{TagFenceV, "season-winter-snowy"}
	if err := fenceAssetCheck(a); !errors.Is(err, ErrFenceAssetUnsupported) {
		t.Errorf("a fence whose middle piece is for the snow alone: err = %v, want ErrFenceAssetUnsupported", err)
	}
}
