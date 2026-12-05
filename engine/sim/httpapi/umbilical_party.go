package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_party.go — LLM-1214, "call the villagers to the Tavern".
//
//	POST /umbilical/tavern/gather      — call them (sim.StartTavernParty).
//	POST /umbilical/tavern/gather/end  — end it now (sim.EndTavernParty).

// The room seats about 15, and the players want seats too.
const (
	maxPartyGuests  = 14
	maxPartyMinutes = 240
)

// Both fields are optional: pointers tell "not given" (nil) from a 0, which is refused.
type tavernGatherRequest struct {
	Guests  *int `json:"guests"`
	Minutes *int `json:"minutes"`
}

type tavernGatherResponse struct {
	StructureID string    `json:"structure_id"`
	Until       time.Time `json:"until"`
	Guests      []string  `json:"guests"`
}

func (s *Server) handleUmbilicalTavernGather(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req tavernGatherRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	guests, length := sim.TavernPartyGuests, sim.TavernPartyLength
	if req.Guests != nil {
		guests = *req.Guests
	}
	if req.Minutes != nil {
		length = time.Duration(*req.Minutes) * time.Minute
	}
	if guests < 1 || guests > maxPartyGuests || length < time.Minute || length > maxPartyMinutes*time.Minute {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("guests must be 1-%d and minutes 1-%d", maxPartyGuests, maxPartyMinutes))
		return
	}
	auditUmbilical(user.Username, "tavern.gather", fmt.Sprintf("guests=%d length=%s", guests, length))

	res, err := s.world.SendContext(r.Context(), sim.StartTavernParty(guests, length, time.Now().UTC()))
	if err != nil {
		writePartyError(w, err)
		return
	}
	out, _ := res.(sim.TavernPartyResult)
	writeJSON(w, tavernGatherResponse{StructureID: string(out.At), Until: out.Until, Guests: out.Guests})
}

func (s *Server) handleUmbilicalTavernGatherEnd(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	auditUmbilical(user.Username, "tavern.gather.end", "")
	if _, err := s.world.SendContext(r.Context(), sim.EndTavernParty(time.Now().UTC())); err != nil {
		writePartyError(w, err)
		return
	}
	writeJSON(w, map[string]any{"ended": true})
}

// writePartyError: the party's own refusals are 409 and say why; anything else is 500.
func writePartyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// Caller gone / timed out; the response is moot.
	case errors.Is(err, sim.ErrTavernPartyOn), errors.Is(err, sim.ErrTavernPartyOff),
		errors.Is(err, sim.ErrTavernNotAttended), errors.Is(err, sim.ErrTavernPartyNoGuest):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "tavern call failed")
	}
}
