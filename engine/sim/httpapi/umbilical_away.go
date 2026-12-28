package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_away.go — LLM-1542, the operator's way to send a villager on a journey and to
// bring him back, before there is a second village.
//
//	GET  /umbilical/away         — who is away (sim.AwayPeople).
//	POST /umbilical/away/send    — sim.SendAway.
//	POST /umbilical/away/return  — sim.BringBack.

type awaySendRequest struct {
	ActorID string               `json:"actor_id"`
	Coins   int                  `json:"coins,omitempty"`
	Items   []umbilicalGrantItem `json:"items,omitempty"`
}

type awayReturnRequest struct {
	ActorID string `json:"actor_id"`
}

type awayPersonDTO struct {
	ActorID string               `json:"actor_id"`
	Name    string               `json:"name"`
	Status  string               `json:"status"`
	Since   time.Time            `json:"since"`
	Coins   int                  `json:"coins"`
	Items   []umbilicalGrantItem `json:"items"`
}

type awayListResponse struct {
	ContractVersion int             `json:"contract_version"`
	People          []awayPersonDTO `json:"people"`
}

func awayPersonToWire(p sim.AwayPerson) awayPersonDTO {
	out := awayPersonDTO{
		ActorID: string(p.ID), Name: p.DisplayName, Status: string(p.Status), Since: p.Since, Coins: p.Coins,
		Items: make([]umbilicalGrantItem, 0, len(p.Pack)), // [] and not null on the wire
	}
	for _, g := range p.Pack {
		out.Items = append(out.Items, umbilicalGrantItem{ItemKind: string(g.Kind), Qty: g.Qty})
	}
	return out
}

func (s *Server) handleUmbilicalAway(w http.ResponseWriter, r *http.Request) {
	res, err := s.world.SendContext(r.Context(), sim.AwayPeople())
	if err != nil {
		writeAwayError(w, err)
		return
	}
	people, _ := res.([]sim.AwayPerson)
	out := awayListResponse{ContractVersion: ContractVersion, People: make([]awayPersonDTO, 0, len(people))}
	for _, p := range people {
		out.People = append(out.People, awayPersonToWire(p))
	}
	writeJSON(w, out)
}

func (s *Server) handleUmbilicalAwaySend(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req awaySendRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.ActorID == "" {
		writeError(w, http.StatusBadRequest, "actor_id is required")
		return
	}
	goods := make([]sim.ActorInventoryRow, 0, len(req.Items))
	for _, it := range req.Items {
		goods = append(goods, sim.ActorInventoryRow{ItemKind: it.ItemKind, Quantity: it.Qty})
	}
	auditUmbilical(user.Username, "away.send", fmt.Sprintf("actor=%q coins=%d items=%d", req.ActorID, req.Coins, len(goods)))
	s.answerAway(w, r, sim.SendAway(sim.ActorID(req.ActorID), req.Coins, goods, time.Now().UTC()))
}

func (s *Server) handleUmbilicalAwayReturn(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req awayReturnRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.ActorID == "" {
		writeError(w, http.StatusBadRequest, "actor_id is required")
		return
	}
	auditUmbilical(user.Username, "away.return", fmt.Sprintf("actor=%q", req.ActorID))
	s.answerAway(w, r, sim.BringBack(sim.ActorID(req.ActorID), time.Now().UTC()))
}

// answerAway runs one of the two commands and writes whom it moved, with what he took.
func (s *Server) answerAway(w http.ResponseWriter, r *http.Request, cmd sim.Command) {
	res, err := s.world.SendContext(r.Context(), cmd)
	if err != nil {
		writeAwayError(w, err)
		return
	}
	person, _ := res.(sim.AwayPerson)
	writeJSON(w, awayPersonToWire(person))
}

func writeAwayError(w http.ResponseWriter, err error) {
	var kept sim.ErrCannotGo
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// Caller gone / timed out; the response is moot.
	case errors.Is(err, sim.ErrActorNotFound), errors.Is(err, sim.ErrNotAway):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.As(err, &kept):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, sim.ErrInvalidInventory):
		writeError(w, http.StatusBadRequest, "each item once, with a qty above zero")
	case errors.Is(err, sim.ErrNotAVillager), errors.Is(err, sim.ErrUnknownItemKind),
		errors.Is(err, sim.ErrHoldingsUnderflow), errors.Is(err, sim.ErrHoldingsOverflow):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "away command failed")
	}
}
