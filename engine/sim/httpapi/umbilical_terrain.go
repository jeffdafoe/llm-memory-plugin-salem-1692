package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_terrain.go — LLM-1611, the way to read the land, to paint a part of it and to
// make it bigger. With the object routes this is all that an expansion needs.
//
//	GET  .../terrain            — a part of the land, written as rows of digits.
//	POST .../terrain/paint      — paint a rectangle.
//	POST .../terrain/grow       — more rows or columns on one side.
//	POST .../terrain/undo-grow  — take the last growth back.
//
// The same four handlers serve operators and agents (/umbilical/terrain) and the village's
// admins (/admin/terrain, LLM-1618), who use them from the editor. byOperator marks a request
// that came over the umbilical. Any other one has to be an admin's, also in the live village.
//
// They work at once. Tiles are counted from world (0,0), as everywhere (sim.TilePos), so a
// growth changes no number.
//
// Each change names the version of the land that it was made for (base), as a save in the
// editor does, and is refused when somebody has changed the land since. A dry run goes
// through the same checks and changes nothing.

// LandGrower is the durable half of a growth, injected by cmd/engine (SetLandGrower).
// pg.TerrainRepo satisfies it.
type LandGrower interface {
	// Settled is the stored land once no earlier write can change it any more. Never nil
	// without an error.
	Settled(ctx context.Context) (*sim.Terrain, error)
	Grow(ctx context.Context, before, grown *sim.Terrain, username string) error
	LastGrowth(ctx context.Context) (*sim.LandGrowth, error)
	TakeBack(ctx context.Context, growth int64, small *sim.Terrain, username string) error
}

// takeBackCheckpointTimeout bounds the checkpoint of an undo-grow, which writes the whole
// village.
const takeBackCheckpointTimeout = 60 * time.Second

// maxWrittenLandBytes is enough for the largest land as rows of digits: a byte for each tile,
// and for each row its quotes, a comma and some white space.
const maxWrittenLandBytes = sim.MaxMapTiles + 16*sim.MaxMapSide + 4<<10

// areaDTO is a part of the map in tiles.
type areaDTO struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

func areaToWire(a sim.Area) areaDTO { return areaDTO{X: a.X, Y: a.Y, W: a.W, H: a.H} }

// landLegend says what the digits are.
var landLegend = map[string]string{
	"1": "dirt road", "2": "light grass", "3": "dark grass", "4": "cobblestone road", "5": "shallow water",
	"6": "deep water", "7": "rough grass", "8": "thick woods (nobody walks in)", "9": "cleared ground",
	".": "only when you send land: leave this tile as it is, or let new land go on from the edge",
}

type umbilicalLandDTO struct {
	ContractVersion int               `json:"contract_version"`
	Version         string            `json:"version"` // send it as base with a change
	Land            areaDTO           `json:"land"`
	Part            areaDTO           `json:"part"`
	Rows            []string          `json:"rows"` // of the part, from north to south
	Legend          map[string]string `json:"legend"`
}

type landPaintRequest struct {
	X      *int     `json:"x"`
	Y      *int     `json:"y"`
	Rows   []string `json:"rows"`
	Base   string   `json:"base"`
	DryRun bool     `json:"dry_run"`
}

type landPaintResponse struct {
	DryRun  bool    `json:"dry_run"`
	Version string  `json:"version"` // of the land as it is now; the base of the next change
	Part    areaDTO `json:"part"`
	Changed int     `json:"changed"` // tiles that are not what they were
}

type landGrowRequest struct {
	Side   string   `json:"side"`
	Count  int      `json:"count"`
	Rows   []string `json:"rows"`
	Base   string   `json:"base"`
	DryRun bool     `json:"dry_run"`
}

type landEdgeRunDTO struct {
	Kind   string `json:"kind"` // road or water
	From   int    `json:"from"` // columns in the north and the south, rows in the west and the east
	To     int    `json:"to"`
	GoesOn bool   `json:"goes_on"` // into the new land, over its whole width
}

// landSignDTO is a road sign that a growth leaves behind (sim.SignsLeftBehind).
type landSignDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
}

type landGrowResponse struct {
	DryRun  bool             `json:"dry_run"`
	Version string           `json:"version"`
	Land    areaDTO          `json:"land"` // the whole land with the growth
	Added   areaDTO          `json:"added"`
	Edge    []landEdgeRunDTO `json:"edge"`  // what met the old edge
	Signs   []landSignDTO    `json:"signs"` // to move to the new end of their road
}

type landUndoGrowRequest struct {
	Base string `json:"base"`
	// Ground also puts the land that stays back to what it was before the growth. Without
	// it, what was painted there since is kept.
	Ground bool `json:"ground"`
	DryRun bool `json:"dry_run"`
}

type landUndoGrowResponse struct {
	DryRun  bool      `json:"dry_run"`
	Version string    `json:"version"`
	Land    areaDTO   `json:"land"` // without the growth
	GrownAt time.Time `json:"grown_at"`
	GrownBy string    `json:"grown_by"`
	Painted int       `json:"painted"` // tiles of the land that stays that were painted since; gone with ground
}

// Codes of a refusal, for the editor.
const (
	landChanged  = "changed"   // since the version in base
	landTooLarge = "too_large" // no village can have so much land
	landNoGrowth = "no_growth" // there is none to take back
	landInUse    = "in_use"    // something is on the land that would go
)

// inTheWayDTO is one thing that stops an undo-grow.
type inTheWayDTO struct {
	Kind   string `json:"kind"` // thing, person or cart
	ID     string `json:"id"`
	Name   string `json:"name"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Coming bool   `json:"coming"` // a person who is on the way there
}

// byOperator is a handler of the land for a request over the umbilical, which has passed
// requireOperator and needs nobody in the village.
func byOperator(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r.WithContext(context.WithValue(r.Context(), operatorBridgeKey{}, true)))
	}
}

// auditLand writes down who changes the land. A dry run is written down too.
func auditLand(r *http.Request, user, action, detail string) {
	if operatorBridgeGranted(r.Context()) {
		auditUmbilical(user, action, detail)
		return
	}
	log.Printf("admin AUDIT: admin=%q action=%q %s", user, action, detail)
}

func (s *Server) handleLand(w http.ResponseWriter, r *http.Request) {
	snap := s.world.Published()
	if snap == nil || !snap.Terrain.Whole() {
		writeError(w, http.StatusServiceUnavailable, "the village has no land")
		return
	}
	// The same x, y, w and h as for the map.
	o, _, err := villageMapOptions(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	part := snap.Terrain.Area
	if o.Part.W > 0 {
		// Nothing past the largest land counts, and so no sum gets too large for an int.
		const far = 1 << 30
		part = sim.Area{X: max(-far, min(o.Part.X, far)), Y: max(-far, min(o.Part.Y, far)), W: min(o.Part.W, far), H: min(o.Part.H, far)}
	}
	part, rows := snap.Terrain.Written(part)
	if len(rows) == 0 {
		writeError(w, http.StatusBadRequest, "the part is outside of the land")
		return
	}
	writeJSON(w, umbilicalLandDTO{
		ContractVersion: ContractVersion, Version: snap.Terrain.Version(),
		Land: areaToWire(snap.Terrain.Area), Part: areaToWire(part), Rows: rows, Legend: landLegend,
	})
}

func (s *Server) handleLandPaint(w http.ResponseWriter, r *http.Request) {
	var req landPaintRequest
	user, ok := s.landRequest(w, r, &req)
	if !ok {
		return
	}
	if req.X == nil || req.Y == nil {
		writeError(w, http.StatusBadRequest, "x and y are required: the north-west tile of the part")
		return
	}
	auditLand(r, user, "terrain.paint", fmt.Sprintf("x=%d y=%d rows=%d base=%q dry_run=%v", *req.X, *req.Y, len(req.Rows), req.Base, req.DryRun))
	s.terrainEditMu.Lock()
	defer s.terrainEditMu.Unlock()
	now, ok := s.landToChange(w, r, req.Base)
	if !ok {
		return
	}
	next, changed, err := now.Paint(*req.X, *req.Y, req.Rows)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	out := landPaintResponse{DryRun: req.DryRun, Version: now.Version(), Changed: changed,
		Part: areaDTO{X: *req.X, Y: *req.Y, W: len(req.Rows[0]), H: len(req.Rows)}}
	if !req.DryRun && changed > 0 {
		if !s.storeAndShow(w, r, user, next, func(ctx context.Context) error { return s.terrainWriter.Save(ctx, next, user) }) {
			return
		}
		out.Version = next.Version()
	}
	writeJSON(w, out)
}

func (s *Server) handleLandGrow(w http.ResponseWriter, r *http.Request) {
	var req landGrowRequest
	user, ok := s.landRequest(w, r, &req)
	if !ok {
		return
	}
	auditLand(r, user, "terrain.grow", fmt.Sprintf("side=%q count=%d rows=%d base=%q dry_run=%v", req.Side, req.Count, len(req.Rows), req.Base, req.DryRun))
	s.terrainEditMu.Lock()
	defer s.terrainEditMu.Unlock()
	now, ok := s.landToChange(w, r, req.Base)
	if !ok {
		return
	}
	side := sim.Side(req.Side)
	grown, added, err := now.Grow(side, req.Count, req.Rows)
	if err != nil {
		if errors.Is(err, sim.ErrInvalidTerrain) {
			writeCoded(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": landTooLarge})
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	out := landGrowResponse{DryRun: req.DryRun, Version: now.Version(), Land: areaToWire(grown.Area), Added: areaToWire(added),
		Edge: []landEdgeRunDTO{}, Signs: []landSignDTO{}}
	if snap := s.world.Published(); snap != nil {
		for _, sign := range sim.SignsLeftBehind(now, grown, snap.VillageObjects) {
			at := sign.Pos.Tile()
			out.Signs = append(out.Signs, landSignDTO{ID: string(sign.ID), Name: sign.DisplayName, X: at.X, Y: at.Y})
		}
	}
	for _, run := range now.EdgeRuns(side) {
		out.Edge = append(out.Edge, landEdgeRunDTO{Kind: run.Kind, From: run.From, To: run.To, GoesOn: run.GoesOn(grown, side)})
	}
	if !req.DryRun {
		if !s.storeAndShow(w, r, user, grown, func(ctx context.Context) error { return s.landGrower.Grow(ctx, now, grown, user) }) {
			return
		}
		out.Version = grown.Version()
	}
	writeJSON(w, out)
}

// handleLandUndoGrow takes the last growth back. People walk about, so here the
// village comes first and the database second:
//
//  1. One step in the world checks that nobody and nothing is on the land that goes, and
//     takes it away. From then on nobody can get there.
//  2. A checkpoint, so that nobody is saved on it any more.
//  3. The smaller land goes into the database.
//
// A crash in between leaves the larger land in the database, where everybody has a place.
// When 2 or 3 fails, the larger land goes back under the village.
func (s *Server) handleLandUndoGrow(w http.ResponseWriter, r *http.Request) {
	var req landUndoGrowRequest
	user, ok := s.landRequest(w, r, &req)
	if !ok {
		return
	}
	auditLand(r, user, "terrain.undo-grow", fmt.Sprintf("base=%q ground=%v dry_run=%v", req.Base, req.Ground, req.DryRun))
	s.terrainEditMu.Lock()
	defer s.terrainEditMu.Unlock()
	now, ok := s.landToChange(w, r, req.Base)
	if !ok {
		return
	}
	growth, err := s.landGrower.LastGrowth(r.Context())
	if err != nil {
		log.Printf("terrain undo-grow by %s: %v", user, err)
		writeError(w, http.StatusInternalServerError, "could not read the last growth")
		return
	}
	if growth == nil {
		writeCoded(w, http.StatusConflict, map[string]any{"error": "there is no growth to take back", "code": landNoGrowth})
		return
	}
	small, painted, err := growth.TakenBack(now, req.Ground)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	out := landUndoGrowResponse{DryRun: req.DryRun, Version: now.Version(), Land: areaToWire(small.Area),
		GrownAt: growth.At.UTC(), GrownBy: growth.By, Painted: painted}

	step := sim.CheckTakeBack(small.Area)
	if !req.DryRun {
		step = sim.TakeBackGrowth(small, now.Version())
	}
	// Not bound to the request: a caller who hangs up must not leave the village between two
	// steps.
	live, stop := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer stop()
	// Asked for an admin once more, in the same step: the database was read since the last time.
	_, err = s.world.SendContext(live, bridgeAdminCommand(r.Context(), user, step.Fn))
	var inUse sim.ErrLandInUse
	switch {
	case errors.Is(err, errAdminForbidden):
		writeError(w, http.StatusForbidden, err.Error())
		return
	case errors.As(err, &inUse):
		what := make([]inTheWayDTO, len(inUse.What))
		for i, one := range inUse.What {
			what[i] = inTheWayDTO{Kind: one.Kind, ID: one.ID, Name: one.Name, X: one.At.X, Y: one.At.Y, Coming: one.Coming}
		}
		writeCoded(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": landInUse, "in_the_way": what})
		return
	case errors.Is(err, sim.ErrLandChanged):
		writeCoded(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": landChanged})
		return
	case err != nil:
		// The world may still take the step later, when it is only slow.
		s.terrainBehind = s.terrainBehind || !req.DryRun
		log.Printf("terrain undo-grow by %s: %v", user, err)
		writeError(w, http.StatusInternalServerError, "the village did not answer")
		return
	}
	if req.DryRun {
		writeJSON(w, out)
		return
	}

	saving, stopSaving := context.WithTimeout(context.WithoutCancel(r.Context()), takeBackCheckpointTimeout)
	defer stopSaving()
	if err := s.checkpoint(saving); err != nil {
		log.Printf("terrain undo-grow by %s: checkpoint: %v", user, err)
		s.putLandBack(w, r, now)
		return
	}
	stored, known := s.storeLand(r, user, small, func(ctx context.Context) error { return s.landGrower.TakeBack(ctx, growth.ID, small, user) })
	switch {
	case !known:
		// The smaller land is right with either one in the database, so it stays.
		s.terrainBehind = true
		writeError(w, http.StatusInternalServerError, "the growth is taken back in the village, but the database does not say if it is stored; look again after the next start of the engine")
		return
	case !stored:
		s.putLandBack(w, r, now)
		return
	}
	out.Version = small.Version()
	writeJSON(w, out)
}

// putLandBack gives the village the land from before an undo-grow that could not be stored,
// and answers.
func (s *Server) putLandBack(w http.ResponseWriter, r *http.Request, land *sim.Terrain) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer cancel()
	if _, err := s.world.SendContext(ctx, sim.SetTerrain(land)); err != nil {
		s.terrainBehind = true
		log.Printf("terrain undo-grow: the land could not be put back: %v", err)
	}
	writeError(w, http.StatusInternalServerError, "the village could not be saved, so the growth was not taken back")
}

// landRequest is the front half of the three changes.
func (s *Server) landRequest(w http.ResponseWriter, r *http.Request, dst any) (username string, ok bool) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return "", false
	}
	if s.terrainWriter == nil || s.landGrower == nil || s.checkpoint == nil {
		writeError(w, http.StatusServiceUnavailable, "changing the land is not wired on this deploy")
		return "", false
	}
	return user.Username, decodeBodyUpTo(w, r, dst, maxWrittenLandBytes)
}

// landToChange gives the live land when base is its version. When it is not, or there is no
// land, it has written the answer. The caller holds terrainEditMu.
//
// This is where an admin is let in (or an operator, byOperator). For a growth and a painting
// it is the last time that anybody asks, as for a save in the editor: the database comes
// next, and a refusal after it would leave it ahead of the village. Undo-grow, where the
// village comes first, asks again in that step.
func (s *Server) landToChange(w http.ResponseWriter, r *http.Request, base string) (*sim.Terrain, bool) {
	if base == "" {
		writeError(w, http.StatusBadRequest, "base is required: the version of the land that you looked at (GET .../terrain)")
		return nil, false
	}
	if s.terrainBehind {
		writeError(w, http.StatusServiceUnavailable, "the terrain can be saved again after the next start of the engine")
		return nil, false
	}
	res, err := s.world.SendContext(r.Context(), bridgeAdminCommand(r.Context(), userFromContext(r.Context()).Username,
		func(world *sim.World) (any, error) { return world.Terrain, nil }))
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, false
	}
	if errors.Is(err, errAdminForbidden) {
		writeError(w, http.StatusForbidden, err.Error())
		return nil, false
	}
	now, _ := res.(*sim.Terrain)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read the terrain")
		return nil, false
	}
	if !now.Whole() {
		writeError(w, http.StatusConflict, "the village has no land")
		return nil, false
	}
	if version := now.Version(); version != base {
		writeCoded(w, http.StatusConflict, map[string]any{
			"error": "the land has changed since the version in base; read it again", "code": landChanged, "version": version})
		return nil, false
	}
	return now, true
}

// storeLand writes land and finds out if the database has it. An error does not say that: a
// commit can be done and its answer lost. known is false when the database does not answer
// the question either.
func (s *Server) storeLand(r *http.Request, user string, land *sim.Terrain, write func(ctx context.Context) error) (stored, known bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer cancel()
	err := write(ctx)
	if err == nil {
		return true, true
	}
	log.Printf("terrain change by %s: %v", user, err)
	again, stop := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer stop()
	there, err := s.landGrower.Settled(again)
	if err != nil {
		log.Printf("terrain change by %s: is it stored? %v", user, err)
		return false, false
	}
	return there.Area == land.Area && bytes.Equal(there.Data, land.Data), true
}

// storeAndShow stores new land and then puts it under the village. When it returns false it
// has written the answer.
func (s *Server) storeAndShow(w http.ResponseWriter, r *http.Request, user string, land *sim.Terrain, write func(ctx context.Context) error) bool {
	ok, problem := s.putLand(r, user, land, write)
	if !ok {
		writeError(w, http.StatusInternalServerError, problem)
	}
	return ok
}

// putLand stores new land and then puts it under the village. problem says what went wrong.
// The caller holds terrainEditMu.
func (s *Server) putLand(r *http.Request, user string, land *sim.Terrain, write func(ctx context.Context) error) (ok bool, problem string) {
	stored, known := s.storeLand(r, user, land, write)
	if !known {
		s.terrainBehind = true
		return false, "the database does not say if the land is stored; look again after the next start of the engine"
	}
	if !stored {
		return false, "the land could not be saved, and nothing has changed"
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer cancel()
	if _, err := s.world.SendContext(ctx, sim.SetTerrain(land)); err != nil {
		s.terrainBehind = true
		log.Printf("terrain change by %s: stored, but not live before the next start: %v", user, err)
		return false, "the land is saved and shows after the next start of the engine"
	}
	return true, ""
}
