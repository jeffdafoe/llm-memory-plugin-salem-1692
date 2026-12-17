package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_party.go — LLM-1214, "call the villagers to the Tavern".
//
//	POST /umbilical/tavern/gather         — call them (sim.StartTavernParty).
//	POST /umbilical/tavern/gather/invite  — ask one more by name (sim.InviteToTavernParty).
//	POST /umbilical/tavern/gather/end     — end it now (sim.EndTavernParty).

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
	guests, minutes := sim.TavernPartyGuests, int(sim.TavernPartyLength/time.Minute)
	if req.Guests != nil {
		guests = *req.Guests
	}
	if req.Minutes != nil {
		minutes = *req.Minutes
	}
	if guests < 1 || guests > maxPartyGuests || minutes < 1 || minutes > maxPartyMinutes {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("guests must be 1-%d and minutes 1-%d", maxPartyGuests, maxPartyMinutes))
		return
	}
	auditUmbilical(user.Username, "tavern.gather", fmt.Sprintf("guests=%d minutes=%d", guests, minutes))

	res, err := s.world.SendContext(r.Context(), sim.StartTavernParty(guests, time.Duration(minutes)*time.Minute, time.Now().UTC()))
	if err != nil {
		writePartyError(w, err)
		return
	}
	out, _ := res.(sim.TavernPartyResult)
	writeJSON(w, tavernGatherResponse{StructureID: string(out.At), Until: out.Until, Guests: out.Guests})
}

type tavernInviteRequest struct {
	Name string `json:"name"`
}

type tavernInviteResponse struct {
	ActorID string    `json:"actor_id"`
	Name    string    `json:"name"`
	Outcome string    `json:"outcome"`
	Woken   bool      `json:"woken"`
	Until   time.Time `json:"until"`
}

func (s *Server) handleUmbilicalTavernInvite(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req tavernInviteRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	auditUmbilical(user.Username, "tavern.gather.invite", fmt.Sprintf("name=%q", name))
	res, err := s.world.SendContext(r.Context(), sim.InviteToTavernParty(name, time.Now().UTC()))
	if err != nil {
		writePartyError(w, err)
		return
	}
	out, _ := res.(sim.TavernInviteResult)
	writeJSON(w, tavernInviteResponse{ActorID: string(out.ActorID), Name: out.Name, Outcome: string(out.Outcome), Woken: out.Woken, Until: out.Until})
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

// writePartyError: the party's own refusals are 409 and say why, a name that fits
// nobody or several is 422; anything else is 500.
func writePartyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// Caller gone / timed out; the response is moot.
	case errors.Is(err, sim.ErrTavernPartyOn), errors.Is(err, sim.ErrTavernPartyOff),
		errors.Is(err, sim.ErrTavernNotAttended), errors.Is(err, sim.ErrTavernPartyNoGuest),
		errors.Is(err, sim.ErrTavernPartyNotFree):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, sim.ErrTavernPartyNoSuchName), errors.Is(err, sim.ErrTavernPartyNamesakes):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "tavern call failed")
	}
}
