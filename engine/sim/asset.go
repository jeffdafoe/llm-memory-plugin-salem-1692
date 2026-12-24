package sim

// Asset / AssetState / AssetSlot / AssetLight / TilesetPack — in-memory port
// of the asset catalog (engine/assets.go data types).
//
// Assets are the DEFINITIONS of placeable things — "Maple Tree", "Market
// Stall (Wood)". An Asset has one or more visual variants (AssetState rows)
// per sheet/source-rect, optionally tagged ('day-active', 'night-active',
// 'lamplighter-target', 'occupied', 'notice-board', etc.) and optionally
// light-emitting (AssetLight for the PointLight2D parameters).
//
// VillageObject is the per-placement INSTANCE — see village_object.go.
//
// Reference state (loaded at startup, hot-reload on SIGHUP). Editor CRUD
// admin endpoints live in the HTTP-layer port; this file is the runtime
// data model only.

// AssetID is the asset.id UUID (the table's primary key), held as a
// string. VillageObject.AssetID references it and the asset_state /
// asset_slot child rows FK it. The human-readable slug lives in
// Asset.Name, not here.
type AssetID string

// AssetStateID is the SERIAL primary key from asset_state.
type AssetStateID int

// TilesetPack groups asset sheets that came from one source tileset.
type TilesetPack struct {
	ID   string
	Name string
	URL  *string
}

// AssetSlot defines a named attachment point on an asset (e.g. campfire's
// "top" slot where a pot can be placed). Overlay assets declare which slot
// they fit via Asset.FitsSlot.
type AssetSlot struct {
	SlotName string
	OffsetX  int
	OffsetY  int
}

// Asset is the catalog entry for one logical placeable thing.
type Asset struct {
	ID           AssetID
	Name         string
	Category     string // "tree" | "nature" | "structure" | "prop"
	DefaultState string
	AnchorX      float64
	AnchorY      float64
	Layer        string // "objects" | "above"
	PackID       *string
	FitsSlot     *string
	ZIndex       int  // Godot CanvasItem z; <0 renders below NPCs
	IsObstacle   bool // pathfind treats as blocked
	IsPassage    bool // bridges / passages that override IsObstacle for movement

	// CategoryGroup is the heading that Category sits under in the editor's
	// list of things to place, such as "scenes" (LLM-1572). Empty means the
	// category is itself a top heading. The simulation never reads it.
	CategoryGroup string

	// RenderScale is the client draw scale for this asset's sprites
	// (LLM-599) — the object-side counterpart of NPCSprite.RenderScale.
	// Default 2.0 matches the scale the client historically hardcoded;
	// tuned per asset when a pack's art carries a different apparent
	// scale (the school-of-fish frames). The engine never reads it —
	// it rides the catalog to the client.
	RenderScale float64

	// Per-side footprint counts (tiles from anchor in each cardinal
	// direction, anchor tile always included).
	FootprintLeft   int
	FootprintRight  int
	FootprintTop    int
	FootprintBottom int

	// Door tile offset in tiles from placement origin (nullable for
	// non-structures or structures without a door). Home-routing falls
	// back to findPathToAdjacent when nil.
	DoorOffsetX *int
	DoorOffsetY *int

	// VisibleWhenInside hides/shows the villager sprite when inside=true.
	// Default false hides (plain houses); true for see-through stalls.
	VisibleWhenInside bool

	// StandOffsetX/Y is a pure-render position offset for NPCs inside a
	// visible_when_inside structure. NPC walks to the door tile;
	// post-arrival the client repositions them to anchor + stand_offset.
	StandOffsetX *int
	StandOffsetY *int

	// TransitionSpreadSeconds — used by the phase-change flip mechanism
	// to scatter per-object state changes uniformly in [0, N) seconds
	// rather than all firing instantly. Zero = immediate. Reused by the
	// daily-rotation flip path (engine/sim/world_rotation.go) — same
	// stagger semantics for rotation-driven flips (laundry over a window,
	// notices over a shorter window, etc.).
	TransitionSpreadSeconds int

	// RotationAlgo controls how the daily-rotation pass picks the next
	// state for an instance of this asset when its current state carries
	// the "rotatable" tag. Empty disables rotation for this asset
	// regardless of state tagging. See engine/sim/world_rotation.go for
	// the three modes (random_per_object / random_per_asset /
	// deterministic) and their semantics.
	RotationAlgo string

	// OccupiedMinCount / OccupiedNightOnly refine structure occupancy
	// state-flipping (ZBBS-070) for assets with 'occupied'/'unoccupied'
	// tagged states. OccupiedMinCount is the minimum headcount inside
	// before the structure flips to its occupied state. OccupiedNightOnly
	// suppresses the occupied state during day phase regardless of
	// headcount. Read by refreshStructureOccupancyState (occupancy.go).
	OccupiedMinCount  int
	OccupiedNightOnly bool

	Pack   *TilesetPack
	States []AssetState
	Slots  []AssetSlot

	// RefreshDefaults is the per-asset TEMPLATE refresh-policy set (LLM-363),
	// loaded from asset_refresh_default at boot/SIGHUP. When a new placement of
	// this asset is created, CreateVillageObject seeds the object's Refreshes
	// from these rows (a fresh, full source) so a forageable lands working
	// instead of inert. Empty for the common non-refreshing asset. Authored via
	// SetAssetRefreshDefaults; reference data with no checkpoint path, persisted
	// by a direct write-through like the geometry columns.
	RefreshDefaults []*ObjectRefresh
}

// FindState returns the AssetState with the given state name, or nil.
func (a *Asset) FindState(state string) *AssetState {
	for i := range a.States {
		if a.States[i].State == state {
			return &a.States[i]
		}
	}
	return nil
}

// StateForTag returns the first AssetState carrying tag (deterministic by
// ID), or nil if no state on this asset has the tag. Used by world_phase
// to resolve "what's the day-active state for this asset?".
func (a *Asset) StateForTag(tag string) *AssetState {
	var best *AssetState
	for i := range a.States {
		for _, t := range a.States[i].Tags {
			if t == tag {
				s := &a.States[i]
				if best == nil || s.ID < best.ID {
					best = s
				}
				break
			}
		}
	}
	return best
}

// AssetState is one visual variant of an asset. Animated states have
// FrameCount > 1 (frames consecutive horizontally in the sheet).
type AssetState struct {
	ID         AssetStateID
	State      string // "default" | "open" | "closed" | "lit" | "unlit" | ...
	Sheet      string
	SrcX       int
	SrcY       int
	SrcW       int
	SrcH       int
	FrameCount int
	FrameRate  float64
	Tags       []string // 'day-active', 'lamplighter-target', 'occupied', ...
	Light      *AssetLight
}

// TagBackLayer marks a state that is a see-through structure's back layer
// (LLM-1118): the client draws state "S-back" under the keeper of an object
// showing S. Never an object's own current_state (SetVillageObjectState
// refuses it).
const TagBackLayer = "back_layer"

// HasTag returns true if this state carries tag.
func (s *AssetState) HasTag(tag string) bool {
	for _, t := range s.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// RotatablePool returns the asset's "rotatable"-tagged states in
// AssetStateID order. The order is stable across calls — used by the
// deterministic rotation algorithm as the cycle sequence and by the
// random algorithms as the candidate pool. Returns nil for assets with
// no rotatable states.
func (a *Asset) RotatablePool() []*AssetState {
	var out []*AssetState
	for i := range a.States {
		if a.States[i].HasTag(TagRotatable) {
			out = append(out, &a.States[i])
		}
	}
	if len(out) <= 1 {
		return out
	}
	// Insertion sort by AssetStateID — pools are small (single digits)
	// so sort.Slice overhead isn't worth pulling in.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].ID < out[j-1].ID; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// AssetLight describes the PointLight2D parameters for a light-emitting
// state. Only lit states have a populated Light field; the client attaches
// a PointLight2D to the sprite at runtime.
type AssetLight struct {
	Color            string  // hex #RRGGBB
	Radius           int     // world pixels
	Energy           float64 // brightness multiplier
	OffsetX          int     // light center offset from sprite origin
	OffsetY          int
	PairOffsetX      int     // 0 = one light; N = two, N px left and right of the offset
	FlickerAmplitude float64 // 0 = steady
	FlickerPeriodMs  int
}
