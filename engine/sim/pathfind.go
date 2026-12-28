package sim

import (
	"fmt"
	"slices"
	"sync"
)

// Pathfinding — in-memory port of engine/pathfind.go.
//
// Grid A* over the tiles of the village's land. Walkability and
// step cost are computed at query time from current terrain + current
// village_object placements (obstacles + passages + doors).
//
// SURFACE COSTS (TerrainCost):
//   dirt, cobblestone     1   roads/paths, preferred
//   grass, cleared ground 3   off-road, NPCs detour onto roads when possible
//   shallow/deep water    0   impassable
//   thick woods           0   impassable
//
// OBSTACLE STAMPING:
//   - Asset.IsObstacle = true tiles the asset's footprint as
//     impassable (cost 0).
//   - Asset.IsPassage = true stamps cost 1 (bridge surface, treated
//     like a road).
//   - Asset.DoorOffsetX/Y punches a walkable hole through the
//     obstacle footprint, plus carves a 1-tile-wide corridor to the
//     nearest footprint edge so an interior door is reachable.
//   - VillageObject.AttachedTo non-empty → skip (overlay attachments
//     don't stamp obstacles).
//
// OVERHANG SURCHARGE: the 1-tile ring around an obstacle gets cost 8
// so planners prefer wider routes around buildings. Building sprites
// have decorative wall/roof art that extends a tile beyond the
// collision footprint; paths threading the immediate ring visually
// clip the wall art. Surcharge 8 is meaningfully higher than grass
// (3) but doesn't dominate distance — a single surcharge tile costs
// about as much as a 2-tile grass detour.
//
// ROAD MIDDLE: a road tile at the road's edge costs a little more than one
// inside it (stepCost), so walkers use the middle of a wide road.
//
// A* USES Manhattan heuristic, 4-connected neighbors. Heuristic is
// admissible because min step cost is pathCostScale.

// OverhangSurcharge is the cost stamped on the 1-tile ring around an
// obstacle's footprint. Higher than grass (3), lower than impassable.
const OverhangSurcharge uint8 = 8

// WalkGrid is per-tile A* step cost for one path query. 0 = impassable;
// positive values are the cost of stepping ONTO that tile.
type WalkGrid struct {
	Area         // the land it was made for
	cost []uint8 // one per tile, in the order of Area.Index
}

// CanWalk reports whether (x, y) is in bounds and walkable.
func (g *WalkGrid) CanWalk(x, y int) bool {
	return g.Has(x, y) && g.cost[g.Index(x, y)] > 0
}

// CostAt returns the step cost for entering (x, y). 0 for impassable
// or out-of-bounds.
func (g *WalkGrid) CostAt(x, y int) int {
	if !g.Has(x, y) {
		return 0
	}
	return int(g.cost[g.Index(x, y)])
}

// pathCostScale is how many path-cost units one unit of tile cost is worth,
// which leaves room for roadEdgeCost, a fraction of one.
const pathCostScale = 4

// roadEdgeCost is what stepping onto the edge of a road costs on top. At a
// quarter of a road step, a walker moves to the middle when the stretch ahead is
// long enough to repay the sidestep.
const roadEdgeCost = 1

// stepCost is the A* cost of entering (x, y), in path-cost units. A road tile
// (cost 1) beside anything that is not road is the road's edge.
func (g *WalkGrid) stepCost(x, y int) int {
	c := g.CostAt(x, y)
	if c == 1 && (g.CostAt(x, y-1) != 1 || g.CostAt(x, y+1) != 1 || g.CostAt(x-1, y) != 1 || g.CostAt(x+1, y) != 1) {
		return pathCostScale + roadEdgeCost
	}
	return c * pathCostScale
}

// TerrainCost maps a terrain byte to its A* step cost.
func TerrainCost(b byte) uint8 {
	switch b {
	case TerrainDirt, TerrainCobblestone:
		return 1
	case TerrainLightGrass, TerrainDarkGrass, TerrainRoughGrass, TerrainCleared:
		return 3
	case TerrainShallowWater, TerrainDeepWater, TerrainThickWoods:
		return 0
	default:
		return 1 // unknown terrain — assume walkable, cheap
	}
}

// waterfowlTerrainCost is TerrainCost with water opened up (LLM-579): a
// waterfowl swims at road cost while every land cost stays identical, so
// on-shore pottering paths exactly like a villager's walk. Obstacle /
// passage / door stamping is shared with the standard grid — a building
// footprint blocks a duck the same as anyone.
func waterfowlTerrainCost(b byte) uint8 {
	if b == TerrainShallowWater || b == TerrainDeepWater {
		return 1
	}
	return TerrainCost(b)
}

// buildWalkGrid constructs a WalkGrid from the current world state:
// terrain bytes + asset-stamped obstacles/passages + door corridor
// carve-outs.
//
// MUST BE CALLED FROM INSIDE A Command.Fn (or from LoadWorld init) —
// reads w.Terrain, w.Assets, w.VillageObjects directly without going
// through the world goroutine. Pure read; doesn't mutate state.
//
// Returns nil + error if terrain isn't loaded or is the wrong size.
//
// Unexported by design: an exported `*World`-taking helper is too easy to
// misuse from future HTTP handlers; the discipline that callers MUST be
// inside a Command.Fn lives only in this doc-comment. Keep it internal.
func buildWalkGrid(w *World) (*WalkGrid, error) {
	return buildWalkGridWithTerrainCost(w, TerrainCost)
}

// NewWalkGrid builds the walk grid of a map that is not a running world: the
// village generator (villagegen) checks its layouts by the rules villagers walk by.
func NewWalkGrid(terrain *Terrain, assets map[AssetID]*Asset, objects map[VillageObjectID]*VillageObject) (*WalkGrid, error) {
	return buildWalkGrid(&World{Terrain: terrain, Assets: assets, VillageObjects: objects})
}

// buildWaterfowlWalkGrid is buildWalkGrid with water opened for waterfowl
// (LLM-579). Obstacle stamping, overhang surcharge and door carve-outs are
// identical, so the two grids can never disagree about buildings. A bridge is
// the exception (LLM-1191): a duck swims under the deck, so the deck's water
// tiles stay open and its ends on land are closed to it. A duck on the planks
// would drop through them at the water.
func buildWaterfowlWalkGrid(w *World) (*WalkGrid, error) {
	grid, err := buildWalkGridWithTerrainCost(w, waterfowlTerrainCost)
	if err != nil {
		return nil, err
	}
	for p := range bridgeDeckTiles(w) {
		if !isWaterTile(w, p.X, p.Y) {
			grid.cost[grid.Index(p.X, p.Y)] = 0
		}
	}
	return grid, nil
}

// buildWalkGridWithTerrainCost is the shared grid assembly, parameterized on
// the terrain-byte cost function. Same contract as buildWalkGrid (MUST be
// called from inside a Command.Fn).
func buildWalkGridWithTerrainCost(w *World, terrainCost func(byte) uint8) (*WalkGrid, error) {
	if w.Terrain == nil {
		return nil, fmt.Errorf("terrain not loaded")
	}
	if !w.Terrain.Whole() {
		return nil, fmt.Errorf("terrain size mismatch: got %d, want %d x %d",
			len(w.Terrain.Data), w.Terrain.W, w.Terrain.H)
	}

	g := &WalkGrid{Area: w.Terrain.Area, cost: make([]uint8, w.Terrain.Size())}
	for i, b := range w.Terrain.Data {
		g.cost[i] = terrainCost(b)
	}

	// Two-pass stamping: obstacles first, then passages (so a bridge
	// overrides the water it spans). Mirrors legacy ORDER BY a.is_passage.
	type doorTile struct {
		x, y                           int
		fpMinX, fpMaxX, fpMinY, fpMaxY int
	}
	var doorTiles []doorTile

	stampPass := func(isPassage bool) {
		for _, obj := range w.VillageObjects {
			if obj.AttachedTo != "" {
				continue // overlay attachments don't stamp
			}
			asset, ok := w.Assets[obj.AssetID]
			if !ok {
				continue
			}
			if isPassage != asset.IsPassage {
				continue
			}
			if !isPassage && !asset.IsObstacle {
				continue
			}
			anchor := obj.Pos.Tile()
			var stamp uint8 = 0
			if isPassage {
				stamp = 1
			}
			for ty := anchor.Y - asset.FootprintTop; ty <= anchor.Y+asset.FootprintBottom; ty++ {
				for tx := anchor.X - asset.FootprintLeft; tx <= anchor.X+asset.FootprintRight; tx++ {
					if g.Has(tx, ty) {
						g.cost[g.Index(tx, ty)] = stamp
					}
				}
			}

			// Overhang surcharge — skip for passages (bridges have no
			// overhang).
			if !isPassage {
				for ty := anchor.Y - asset.FootprintTop - 1; ty <= anchor.Y+asset.FootprintBottom+1; ty++ {
					for tx := anchor.X - asset.FootprintLeft - 1; tx <= anchor.X+asset.FootprintRight+1; tx++ {
						if !g.Has(tx, ty) {
							continue
						}
						// Skip footprint interior — already stamped 0.
						if tx >= anchor.X-asset.FootprintLeft && tx <= anchor.X+asset.FootprintRight &&
							ty >= anchor.Y-asset.FootprintTop && ty <= anchor.Y+asset.FootprintBottom {
							continue
						}
						i := g.Index(tx, ty)
						existing := g.cost[i]
						// Don't overwrite impassable (water, another
						// building's footprint) or already-surcharged tiles.
						if existing == 0 || existing >= OverhangSurcharge {
							continue
						}
						g.cost[i] = OverhangSurcharge
					}
				}
			}

			if asset.DoorOffsetX != nil && asset.DoorOffsetY != nil {
				doorTiles = append(doorTiles, doorTile{
					x:      anchor.X + *asset.DoorOffsetX,
					y:      anchor.Y + *asset.DoorOffsetY,
					fpMinX: anchor.X - asset.FootprintLeft,
					fpMaxX: anchor.X + asset.FootprintRight,
					fpMinY: anchor.Y - asset.FootprintTop,
					fpMaxY: anchor.Y + asset.FootprintBottom,
				})
			}
		}
	}
	stampPass(false) // obstacles first
	stampPass(true)  // then passages

	// Door carve-outs. Each door is a walkable hole; doors inside the
	// footprint get a 1-tile corridor to the nearest edge so they're
	// reachable. Tie-break order: W > E > N > S. A south
	// door reads better visually, but always picking
	// south carves long internal corridors for buildings with non-south
	// doors (Blacksmith stall). Closest-edge tie-break is the
	// least-disruptive compromise — see legacy comment block for the
	// history.
	stampWalk := func(tx, ty int) {
		if g.Has(tx, ty) {
			g.cost[g.Index(tx, ty)] = 1
		}
	}
	for _, d := range doorTiles {
		stampWalk(d.x, d.y)
		if d.x < d.fpMinX || d.x > d.fpMaxX || d.y < d.fpMinY || d.y > d.fpMaxY {
			continue // door outside footprint, no corridor needed
		}
		switch doorExitSide(d.x, d.y, d.fpMinX, d.fpMaxX, d.fpMinY, d.fpMaxY) {
		case "w":
			for tx := d.x - 1; tx >= d.fpMinX; tx-- {
				stampWalk(tx, d.y)
			}
		case "e":
			for tx := d.x + 1; tx <= d.fpMaxX; tx++ {
				stampWalk(tx, d.y)
			}
		case "n":
			for ty := d.y - 1; ty >= d.fpMinY; ty-- {
				stampWalk(d.x, ty)
			}
		case "s":
			for ty := d.y + 1; ty <= d.fpMaxY; ty++ {
				stampWalk(d.x, ty)
			}
		}
	}

	return g, nil
}

// doorExitSide picks the footprint edge a door inside the footprint opens
// through: the nearest one, ties W > E > N > S. buildWalkGrid carves the door's
// corridor toward it and doorLoiterTile parks visitors just past it, so the
// walk grid and the loiter pin agree on which way a building faces.
// Returns "w", "e", "n" or "s".
func doorExitSide(x, y, fpMinX, fpMaxX, fpMinY, fpMaxY int) string {
	distW := x - fpMinX
	distE := fpMaxX - x
	distN := y - fpMinY
	distS := fpMaxY - y
	minDist := distW
	dir := "w"
	if distE < minDist {
		minDist = distE
		dir = "e"
	}
	if distN < minDist {
		minDist = distN
		dir = "n"
	}
	if distS < minDist {
		dir = "s"
	}
	return dir
}

// FindPath returns a tile-path from start to goal (inclusive of both),
// or nil when no path exists. Manhattan heuristic, 4-connected.
//
// If start is not walkable (an NPC standing on water somehow) we still
// allow starting there — only neighbors and the goal need to pass
// walkability.
//
// Where two ways cost the same, the order in which the queue gives out equal
// tiles decides, and with it which way a villager takes. So a change here must
// keep that order: TestFindPath_SameWayAsTheReference holds every search against
// a plain copy that uses container/heap.
func FindPath(g *WalkGrid, start, goal GridPoint) []GridPoint {
	if start == goal {
		return []GridPoint{start}
	}
	if !g.CanWalk(goal.X, goal.Y) {
		return nil
	}
	// Off the map, further than one tile, nothing he could step on is near.
	if !oneWider(g.Area).Has(start.X, start.Y) {
		return nil
	}

	manhattan := func(a, b GridPoint) int {
		dx := a.X - b.X
		dy := a.Y - b.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		return (dx + dy) * pathCostScale
	}

	s := pathSearches.Get().(*pathSearch)
	defer pathSearches.Put(s)
	s.begin(oneWider(g.Area))
	s.reach(start, start, 0)
	s.open.push(aStarItem{pos: start, gCost: 0, fCost: manhattan(start, goal)})

	neighbors := [4]GridPoint{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}

	for len(s.open) > 0 {
		current := s.open.pop()
		if current.pos == goal {
			path := []GridPoint{goal}
			for cursor := goal; cursor != start; {
				cursor = s.tiles[s.area.Index(cursor.X, cursor.Y)].from
				path = append(path, cursor)
			}
			slices.Reverse(path)
			return path
		}
		s.tiles[s.area.Index(current.pos.X, current.pos.Y)].closed = true

		for _, d := range neighbors {
			next := GridPoint{current.pos.X + d.X, current.pos.Y + d.Y}
			if !g.CanWalk(next.X, next.Y) {
				continue
			}
			tile := &s.tiles[s.area.Index(next.X, next.Y)]
			known := tile.search == s.search
			if known && tile.closed {
				continue
			}
			tentativeG := current.gCost + g.stepCost(next.X, next.Y)
			if known && tentativeG >= tile.gCost {
				continue
			}
			s.reach(next, current.pos, tentativeG)
			s.open.push(aStarItem{
				pos:   next,
				gCost: tentativeG,
				fCost: tentativeG + manhattan(next, goal),
			})
		}
	}
	return nil
}

// pathSearch is the working memory of one FindPath, one entry for each tile. It is
// used again by the next search, because every walker searches his way on every
// tick. An entry with another search's number is an old one and counts as empty, so
// that a short walk does not have to wipe the whole map.
type pathSearch struct {
	search uint64
	// area is the map with one more row and column on each side: a walk may start there.
	area  Area
	tiles []pathTileState
	open  aStarQueue
}

type pathTileState struct {
	search uint64 // the search that wrote this entry
	gCost  int    // the cheapest way here so far
	from   GridPoint
	closed bool
}

// pathSearches hands out the memory. A sync.Pool is safe for many goroutines at
// once, and Go empties it by itself when nobody searches for a while.
var pathSearches = sync.Pool{New: func() any { return new(pathSearch) }}

// oneWider is an area with one more row and column on each side.
func oneWider(a Area) Area { return Area{X: a.X - 1, Y: a.Y - 1, W: a.W + 2, H: a.H + 2} }

// begin makes the memory ready for a search on a map. The last search can have been on a
// map of another size. Its entries lie elsewhere then, and still count as empty by their
// number.
func (s *pathSearch) begin(area Area) {
	s.area = area
	if len(s.tiles) < area.Size() {
		s.tiles = make([]pathTileState, area.Size())
	}
	s.search++
	s.open = s.open[:0]
}

// reach notes the cheapest way to a tile so far.
func (s *pathSearch) reach(p, from GridPoint, gCost int) {
	s.tiles[s.area.Index(p.X, p.Y)] = pathTileState{search: s.search, gCost: gCost, from: from}
}

// FindPathBlocking is FindPath with extra tiles treated as impassable for
// the duration of the call (ZBBS-WORK-340). Used by the locomotion
// ticker's soft-block re-plan branch: when classifyTileBlocker reports a
// soft block, the ticker re-runs the planner with the occupant's tile
// masked off to see if a detour exists; if the detour's first step is
// ALSO occupied, the ticker adds that tile and re-runs, etc. — A* is
// deterministic, so we have to widen the mask rather than expecting the
// next-tick re-plan to magically choose a different route.
//
// In-place mutate + defer-restore: temporarily set each blocked tile's
// cost to 0 (impassable) and restore on return. Safe because
// EvaluateLocomotion processes movers serially on the world goroutine —
// no concurrent path query can observe the masked-off cells. defer-
// restore covers a FindPath panic.
//
// Out-of-grid tiles in blocked are silently skipped. Duplicate tiles are
// deduped before the mutate — without that, a tile appearing twice would
// save its current (already-zeroed) cost on the second pass and the
// restore loop would re-zero it, leaving the tile permanently masked. If
// blocked includes goal, FindPath returns nil (goal is impassable), which
// is the correct answer for "is there a detour given THESE tiles are
// taken".
func FindPathBlocking(g *WalkGrid, start, goal GridPoint, blocked []GridPoint) []GridPoint {
	type savedTile struct {
		idx  int
		cost uint8
	}
	saved := make([]savedTile, 0, len(blocked))
	seen := make(map[int]struct{}, len(blocked))
	for _, b := range blocked {
		if !g.Has(b.X, b.Y) {
			continue
		}
		idx := g.Index(b.X, b.Y)
		if _, dup := seen[idx]; dup {
			continue
		}
		seen[idx] = struct{}{}
		saved = append(saved, savedTile{idx: idx, cost: g.cost[idx]})
		g.cost[idx] = 0
	}
	defer func() {
		for _, s := range saved {
			g.cost[s.idx] = s.cost
		}
	}()
	return FindPath(g, start, goal)
}

// FindPathToAdjacent finds the shortest path from start to any walkable
// cardinal neighbor of goal. Returns (path, neighbor) — the chosen
// neighbor, or (nil, zero) if no neighbor is both walkable and
// reachable. Used to walk up TO an obstacle (well, building wall)
// rather than through it.
//
// Preference order on ties: south first (most buildings face south), then north, west, east — but only by len() shortest,
// so the actual approach direction depends on the map.
func FindPathToAdjacent(g *WalkGrid, start, goal GridPoint) ([]GridPoint, GridPoint) {
	candidates := []GridPoint{
		{goal.X, goal.Y + 1}, // south
		{goal.X, goal.Y - 1}, // north
		{goal.X - 1, goal.Y},
		{goal.X + 1, goal.Y},
	}
	var best []GridPoint
	var bestNeighbor GridPoint
	bestLen := -1
	for _, n := range candidates {
		if !g.CanWalk(n.X, n.Y) {
			continue
		}
		path := FindPath(g, start, n)
		if path == nil {
			continue
		}
		if bestLen < 0 || len(path) < bestLen {
			best = path
			bestNeighbor = n
			bestLen = len(path)
		}
	}
	return best, bestNeighbor
}

// aStarItem is a node in the A* priority queue.
type aStarItem struct {
	pos   GridPoint
	gCost int // actual cost from start
	fCost int // g + h
}

// aStarQueue is a binary heap with the lowest fCost in front. push and pop compare and
// move the items exactly as container/heap does, so items of equal cost come out in the
// same order. container/heap itself needs an allocation for every item.
type aStarQueue []aStarItem

func (q *aStarQueue) push(item aStarItem) {
	h := append(*q, item)
	j := len(h) - 1
	for j > 0 {
		up := (j - 1) / 2
		if item.fCost >= h[up].fCost {
			break
		}
		h[j] = h[up]
		j = up
	}
	h[j] = item
	*q = h
}

func (q *aStarQueue) pop() aStarItem {
	h := *q
	n := len(h) - 1
	first, item := h[0], h[n]
	h = h[:n]
	*q = h
	if n == 0 {
		return first
	}
	// The last item goes to the front and sinks to its place.
	i := 0
	for {
		child := 2*i + 1
		if child >= n {
			break
		}
		if right := child + 1; right < n && h[right].fCost < h[child].fCost {
			child = right
		}
		if h[child].fCost >= item.fCost {
			break
		}
		h[i] = h[child]
		i = child
	}
	h[i] = item
	return first
}
