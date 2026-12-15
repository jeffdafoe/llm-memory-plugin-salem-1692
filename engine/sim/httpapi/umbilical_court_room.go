package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_court_room.go — LLM-1323, the Magistrate in the Meeting House by hand.
//
//	GET  /umbilical/court/room       — is he there, and who hears him (sim.CourtRoom).
//	POST /umbilical/court/room/enter — bring him in (sim.EnterCourt).
//	POST /umbilical/court/room/say   — have him say a line (sim.SayInCourt).
//	POST /umbilical/court/room/leave — send him away (sim.LeaveCourt).

type courtPersonDTO struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Player    bool   `json:"player,omitempty"`
	Constable bool   `json:"constable,omitempty"`
}

type courtRoomDTO struct {
	Sitting bool             `json:"sitting"`
	Since   *time.Time       `json:"since,omitempty"`
	People  []courtPersonDTO `json:"people"`
}

type courtRoomSayRequest struct {
	Text string `json:"text"`
	To   string `json:"to"`
}

type courtRoomSayResponse struct {
	To      *courtPersonDTO  `json:"to,omitempty"`
	HeardBy []courtPersonDTO `json:"heard_by"`
}

func toCourtPersonDTO(p sim.CourtPerson) courtPersonDTO {
	return courtPersonDTO{ID: string(p.ID), Name: p.Name, Player: p.Player, Constable: p.Constable}
}

func toCourtPeopleDTO(people []sim.CourtPerson) []courtPersonDTO {
	out := make([]courtPersonDTO, 0, len(people)) // an empty room is [], not null
	for _, p := range people {
		out = append(out, toCourtPersonDTO(p))
	}
	return out
}

func toCourtRoomDTO(v sim.CourtRoomView) courtRoomDTO {
	out := courtRoomDTO{Sitting: v.Sitting, People: toCourtPeopleDTO(v.People)}
	if v.Sitting {
		out.Since = &v.Since
	}
	return out
}

func (s *Server) handleUmbilicalCourtRoom(w http.ResponseWriter, r *http.Request) {
	res, err := s.world.SendContext(r.Context(), sim.CourtRoom(time.Now().UTC()))
	if err != nil {
		writeCourtRoomError(w, err)
		return
	}
	view, _ := res.(sim.CourtRoomView)
	writeJSON(w, toCourtRoomDTO(view))
}

func (s *Server) handleUmbilicalCourtRoomEnter(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	auditUmbilical(user.Username, "court.room.enter", "")
	res, err := s.world.SendContext(r.Context(), sim.EnterCourt(time.Now().UTC()))
	if err != nil {
		writeCourtRoomError(w, err)
		return
	}
	view, _ := res.(sim.CourtRoomView)
	writeJSON(w, toCourtRoomDTO(view))
}

func (s *Server) handleUmbilicalCourtRoomSay(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req courtRoomSayRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	auditUmbilical(user.Username, "court.room.say", fmt.Sprintf("to=%q text=%q", req.To, req.Text))
	res, err := s.world.SendContext(r.Context(), sim.SayInCourt(req.Text, req.To, time.Now().UTC()))
	if err != nil {
		writeCourtRoomError(w, err)
		return
	}
	said, _ := res.(sim.CourtSaid)
	out := courtRoomSayResponse{HeardBy: toCourtPeopleDTO(said.HeardBy)}
	if said.To != nil {
		to := toCourtPersonDTO(*said.To)
		out.To = &to
	}
	writeJSON(w, out)
}

func (s *Server) handleUmbilicalCourtRoomLeave(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	auditUmbilical(user.Username, "court.room.leave", "")
	if _, err := s.world.SendContext(r.Context(), sim.LeaveCourt(time.Now().UTC())); err != nil {
		writeCourtRoomError(w, err)
		return
	}
	writeJSON(w, map[string]any{"left": true})
}

// writeCourtRoomError: a court that sits already or not at all is 409, a line that
// cannot be said is 422, each with its reason; anything else is 500.
func writeCourtRoomError(w http.ResponseWriter, err error) {
	var absent sim.ErrCourtAbsent
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// Caller gone / timed out; the response is moot.
	case errors.Is(err, sim.ErrCourtSitting), errors.Is(err, sim.ErrCourtNotSitting), errors.Is(err, sim.ErrCourtNoHouse):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, sim.ErrCourtLineEmpty), errors.Is(err, sim.ErrCourtLineTooLong), errors.As(err, &absent):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "the court room call failed")
	}
}
