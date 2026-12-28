package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// terrain_write_handler.go — PUT /api/village/terrain, the save of the land that an
// admin painted in the editor (LLM-1489).
//
// A save is the whole land, so it can undo what somebody else painted. It names the
// version it was painted on (base), and is refused when the land has another version by
// now. A browser keeps land that it could not save and sends it at the next login, which
// can be months later, so this is not only for two admins at one time.
//
// The database comes first and the running village second: a save that fails changes
// neither.

// TerrainWriter is the durable half of a save, injected by cmd/engine
// (Server.SetTerrainWriter) so that httpapi does not import the pg package.
// pg.TerrainRepo satisfies it.
type TerrainWriter interface {
	Save(ctx context.Context, t *sim.Terrain, username string) error
}

// defaultTerrainSaveTimeout bounds each of the two steps of a save. They do not depend
// on the request, so a closed tab cannot stop a save halfway.
const defaultTerrainSaveTimeout = 10 * time.Second

// maxTerrainBodyBytes caps the body of a save: the largest land that a village can have,
// in base64 (four letters for three tiles), and room for the fields round it.
const maxTerrainBodyBytes = (sim.MaxMapTiles+2)/3*4 + 4<<10

type terrainSaveRequest struct {
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Data   string  `json:"data"` // base64, as in TerrainDTO
	Base   *string `json:"base"` // the version it was painted on; required
}

type terrainSaveResponse struct {
	Version string `json:"version"`
}

// terrainConflict names the land that is there. A client whose earlier save got no
// answer sees by it that the change was his own.
type terrainConflict struct {
	Error   string `json:"error"`
	Version string `json:"version"`
}

func (s *Server) handleTerrainSave(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	if s.terrainWriter == nil {
		writeError(w, http.StatusServiceUnavailable, "saving the terrain is not wired on this deploy")
		return
	}
	var req terrainSaveRequest
	if !decodeBodyUpTo(w, r, &req, maxTerrainBodyBytes) {
		return
	}
	if req.Base == nil {
		writeError(w, http.StatusBadRequest, "base is required: the version of the terrain that was painted on")
		return
	}
	data, err := base64.StdEncoding.DecodeString(req.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "data is not base64")
		return
	}
	next := &sim.Terrain{Area: sim.Area{W: req.Width, H: req.Height}, Data: data}
	if err := next.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.terrainEditMu.Lock()
	defer s.terrainEditMu.Unlock()
	if s.terrainBehind {
		writeError(w, http.StatusServiceUnavailable, "the terrain can be saved again after the next start of the engine")
		return
	}

	res, err := s.world.SendContext(r.Context(), adminCommand(user.Username, func(world *sim.World) (any, error) {
		return world.Terrain, nil
	}))
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return
	case errors.Is(err, errAdminForbidden):
		writeError(w, http.StatusForbidden, err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "could not read the terrain")
		return
	}
	now, _ := res.(*sim.Terrain)
	next.X, next.Y = now.Where().X, now.Where().Y
	// The same land again: the answer to an earlier save was lost on its way.
	if now != nil && now.Area == next.Area && bytes.Equal(now.Data, next.Data) {
		writeJSON(w, terrainSaveResponse{Version: now.Version()})
		return
	}
	if *req.Base != now.Version() {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, terrainConflict{Error: "the terrain has changed since it was loaded", Version: now.Version()})
		return
	}
	// After the version: who painted before the village grew is to read that the land has
	// changed, and not that he sent something wrong.
	if next.Area != now.Where() {
		writeError(w, http.StatusBadRequest, "the terrain has the wrong size")
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer cancel()
	if err := s.terrainWriter.Save(ctx, next, user.Username); err != nil {
		log.Printf("terrain save by %s: %v", user.Username, err)
		writeError(w, http.StatusInternalServerError, "the terrain could not be saved")
		return
	}
	// Time of its own, which a slow database has not used up. Without this step the
	// database is ahead of the village, and a save that passes the check above would
	// undo the stored one. So then no more saves.
	live, stop := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer stop()
	if _, err := s.world.SendContext(live, sim.SetTerrain(next)); err != nil {
		s.terrainBehind = true
		log.Printf("terrain save by %s: stored, but not live before the next start: %v", user.Username, err)
		writeError(w, http.StatusInternalServerError, "the terrain is saved and shows after the next start of the engine")
		return
	}
	writeJSON(w, terrainSaveResponse{Version: next.Version()})
}
