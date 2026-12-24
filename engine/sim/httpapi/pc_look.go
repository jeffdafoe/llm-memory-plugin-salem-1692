package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_look.go — GET /api/village/pc/look?object_id=… (LLM-1563): what a player sees
// who looks closely at a thing they stand beside. sim.LookAt owns the rule.

type pcLookResponse struct {
	ObjectID string `json:"object_id"`
	Picture  string `json:"picture"`
	Text     string `json:"text"`
}

// handlePCLook answers 400 without object_id, 404 for a player with no character or
// a thing with nothing to look at, 422 when the character is too far from it.
func (s *Server) handlePCLook(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	id := sim.VillageObjectID(r.URL.Query().Get("object_id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "object_id is required")
		return
	}
	res, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		actorID, found := findPCByLogin(world, user.Username)
		if !found {
			return nil, errPCNotFound
		}
		sim.TouchPCInput(world, actorID, time.Now().UTC())
		return sim.LookAt(actorID, id).Fn(world)
	}})
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		case errors.Is(err, errPCNotFound), errors.Is(err, sim.ErrLookNothing):
			writeError(w, http.StatusNotFound, err.Error())
		default:
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		}
		return
	}
	out, ok := res.(sim.LookResult)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected look result")
		return
	}
	writeJSON(w, pcLookResponse{ObjectID: string(out.ObjectID), Picture: out.Picture, Text: out.Text})
}
