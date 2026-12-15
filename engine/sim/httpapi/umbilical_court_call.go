package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_court_call.go — LLM-1322, the call to court by hand.
//
//	POST /umbilical/court/call     — call the village (sim.CallToCourtByName).
//	GET  /umbilical/court/call     — who was called, who came, who is on the way.
//	POST /umbilical/court/call/end — end the call now (sim.EndCourtCall).

const (
	defaultCourtCallMinutes = 20
	maxCourtCallMinutes     = 60
	defaultCourtSitsMinutes = 45
	maxCourtSitsMinutes     = 120
)

// The minutes are optional: a pointer tells "not given" (nil) from a 0, which is
// refused.
type courtCallRequest struct {
	Names       []string `json:"names"`
	Matter      string   `json:"matter"`
	Minutes     *int     `json:"minutes"`
	SitsMinutes *int     `json:"sits_minutes"`
}

type courtCallPerson struct {
	ActorID string `json:"actor_id"`
	Name    string `json:"name"`
	Where   string `json:"where"`
	Turns   int    `json:"turns"`
	Woken   bool   `json:"woken,omitempty"`
}

type courtCallResponse struct {
	StructureID string            `json:"structure_id"`
	Matter      string            `json:"matter"`
	SitsAt      time.Time         `json:"sits_at"`
	Until       time.Time         `json:"until"`
	Summoned    []courtCallPerson `json:"summoned"`
	Invited     []courtCallPerson `json:"invited"`
	Present     []courtCallPerson `json:"present"`
	Coming      []courtCallPerson `json:"coming"`
	NotCalled   []string          `json:"not_called"`
}

func toCourtCallResponse(r sim.CourtCallReport) courtCallResponse {
	people := func(in []sim.CourtCallPerson) []courtCallPerson {
		out := make([]courtCallPerson, 0, len(in)) // [] in the JSON, never null
		for _, p := range in {
			out = append(out, courtCallPerson{ActorID: string(p.ID), Name: p.Name, Where: p.Where, Turns: p.Turns, Woken: p.Woken})
		}
		return out
	}
	return courtCallResponse{
		StructureID: string(r.At),
		Matter:      r.Matter,
		SitsAt:      r.SitsAt,
		Until:       r.Until,
		Summoned:    people(r.Summoned),
		Invited:     people(r.Invited),
		Present:     people(r.Present),
		Coming:      people(r.Coming),
		NotCalled:   append([]string{}, r.NotCalled...),
	}
}

func (s *Server) handleUmbilicalCourtCall(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req courtCallRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	minutes, sits := defaultCourtCallMinutes, defaultCourtSitsMinutes
	if req.Minutes != nil {
		minutes = *req.Minutes
	}
	if req.SitsMinutes != nil {
		sits = *req.SitsMinutes
	}
	if minutes < 1 || minutes > maxCourtCallMinutes || sits < 1 || sits > maxCourtSitsMinutes {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("minutes must be 1-%d and sits_minutes 1-%d", maxCourtCallMinutes, maxCourtSitsMinutes))
		return
	}
	auditUmbilical(user.Username, "court.call", fmt.Sprintf("names=%q minutes=%d sits_minutes=%d", req.Names, minutes, sits))

	now := time.Now().UTC()
	sitsAt := now.Add(time.Duration(minutes) * time.Minute)
	res, err := s.world.SendContext(r.Context(), sim.CallToCourtByName(sim.CourtCallRequest{
		Matter: req.Matter,
		SitsAt: sitsAt,
		Until:  sitsAt.Add(time.Duration(sits) * time.Minute),
	}, req.Names, now))
	if err != nil {
		writeCourtCallError(w, err)
		return
	}
	report, _ := res.(sim.CourtCallReport)
	writeJSON(w, toCourtCallResponse(report))
}

func (s *Server) handleUmbilicalCourtCallStatus(w http.ResponseWriter, r *http.Request) {
	res, err := s.world.SendContext(r.Context(), sim.CourtCallStatus(time.Now().UTC()))
	if errors.Is(err, sim.ErrCourtNotCalled) {
		writeJSON(w, map[string]any{"called": false})
		return
	}
	if err != nil {
		writeCourtCallError(w, err)
		return
	}
	report, _ := res.(sim.CourtCallReport)
	writeJSON(w, struct {
		Called bool `json:"called"`
		courtCallResponse
	}{true, toCourtCallResponse(report)})
}

func (s *Server) handleUmbilicalCourtCallEnd(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	auditUmbilical(user.Username, "court.call.end", "")
	if _, err := s.world.SendContext(r.Context(), sim.EndCourtCall(time.Now().UTC())); err != nil {
		writeCourtCallError(w, err)
		return
	}
	writeJSON(w, map[string]any{"ended": true})
}

// writeCourtCallError: the state of the village refuses it with 409, the request
// itself (an unknown name, no matter) with 422; anything else is 500.
func writeCourtCallError(w http.ResponseWriter, err error) {
	var named sim.ModelFacingError
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// Caller gone / timed out; the response is moot.
	case errors.Is(err, sim.ErrCourtCalled), errors.Is(err, sim.ErrCourtNotCalled), errors.Is(err, sim.ErrCourtNoMeetingHouse):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, sim.ErrCourtNoMatter), errors.Is(err, sim.ErrCourtMatterTooLong),
		errors.Is(err, sim.ErrCourtCallTimes), errors.As(err, &named):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "court call failed")
	}
}
