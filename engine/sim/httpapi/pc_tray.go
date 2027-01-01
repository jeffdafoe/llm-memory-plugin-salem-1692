package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_tray.go — POST /api/village/pc/tray {moment, begun} (LLM-1702): a player sat down at the
// tray on the table in the store room, got up, lost or finished it. The answer is what the
// guest there says to it, "" for nothing; sim.AtTheTray owns the rule.

const maxTrayBodyBytes = 256

type pcTrayRequest struct {
	Moment string `json:"moment"`
	Begun  bool   `json:"begun"`
}

type pcTrayResponse struct {
	Line string `json:"line"`
}

func (s *Server) handlePCTray(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req pcTrayRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTrayBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || !sim.TrayMoment(req.Moment).Valid() {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	now := time.Now().UTC()
	res, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		actorID, ok := findPCByLogin(world, user.Username)
		if !ok {
			return nil, errPCNotFound
		}
		sim.TouchPCInput(world, actorID, now)
		return sim.AtTheTray(actorID, sim.TrayMoment(req.Moment), req.Begun, now).Fn(world)
	}})
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		case errors.Is(err, errPCNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		default:
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		}
		return
	}
	line, _ := res.(string)
	writeJSON(w, pcTrayResponse{Line: line})
}
