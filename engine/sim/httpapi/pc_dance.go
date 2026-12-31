package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_dance.go — POST /api/village/pc/dance (LLM-1355): the player answered yes to
// "Would you like to join?". The question itself is the client's, after a walk
// whose move_inside answer had may_dance. There is no body: the player dances where
// they stand. sim.DanceWithPlayer owns the rules, and every viewer learns of it from
// the npc_room_square_changed frames of the two.

type pcDanceResponse struct {
	Partner string `json:"partner"`
}

// handlePCDance: 404 when the session has no PC, 422 with a line for the player when
// there is no dancing now or nobody is free.
func (s *Server) handlePCDance(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	now := time.Now().UTC()
	res, err := s.world.SendContext(r.Context(), sim.Command{
		Fn: func(world *sim.World) (any, error) {
			actorID, ok := findPCByLogin(world, user.Username)
			if !ok {
				return nil, errPCNotFound
			}
			// Asleep they cannot dance, and the input stamp would wake them (as go_room).
			if world.Actors[actorID].State == sim.StateSleeping {
				return nil, sim.ErrDanceRefused
			}
			sim.TouchPCInput(world, actorID, now)
			return sim.DanceWithPlayer(actorID, now).Fn(world)
		},
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		if errors.Is(err, errPCNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	out, ok := res.(sim.PlayerDanceResult)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected dance result")
		return
	}
	writeJSON(w, pcDanceResponse{Partner: string(out.Partner)})
}
