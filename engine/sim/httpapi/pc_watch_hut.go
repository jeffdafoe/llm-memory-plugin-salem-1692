package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_watch_hut.go — LLM-1623. The client says here what its player does in the watch hut.
// sim/watch_hut.go has the rules and tells every client (watch_hut_changed).

// pcWatchHutRequest is the POST /api/village/pc/watch-hut body. Moment: play, over or down.
type pcWatchHutRequest struct {
	ObjectID string `json:"object_id"`
	Moment   string `json:"moment"`
}

// watchHutMoments is what each moment does.
var watchHutMoments = map[string]func(sim.ActorID, sim.VillageObjectID, time.Time) sim.Command{
	"play": sim.PlayInWatchHut,
	"over": sim.EndWatchInHut,
	"down": sim.LeaveWatchHut,
}

func (s *Server) handlePCWatchHut(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxOuthouseBodyBytes))
	dec.DisallowUnknownFields()
	var req pcWatchHutRequest
	if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	act, ok := watchHutMoments[req.Moment]
	if !ok || req.ObjectID == "" {
		writeError(w, http.StatusBadRequest, "object_id and a moment (play, over, down) are required")
		return
	}
	_, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		actorID, ok := findPCByLogin(world, user.Username)
		if !ok {
			return nil, errPCNotFound
		}
		now := time.Now().UTC()
		if req.Moment != "over" { // the end of a watch comes by itself, also to somebody who sleeps
			sim.TouchPCInput(world, actorID, now)
		}
		return act(actorID, sim.VillageObjectID(req.ObjectID), now).Fn(world)
	}})
	switch {
	case err == nil:
		writeJSON(w, struct{}{})
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
	case errors.Is(err, errPCNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default: // the words are for the player
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	}
}
