package httpapi

import (
	"cmp"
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
//
// With a village, away/send begins a real journey (LLM-1546).

type awaySendRequest struct {
	ActorID string               `json:"actor_id"`
	Coins   int                  `json:"coins,omitempty"`
	Items   []umbilicalGrantItem `json:"items,omitempty"`
	Village string               `json:"village,omitempty"` // the id of a village: a real journey (sim.StartJourney)
	Nights  int                  `json:"nights,omitempty"`  // there, 1 when it is not said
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
	// Of one of our own people who is in another village, and of a guest from one: the
	// journey, and the other village.
	Trip        string `json:"trip,omitempty"`
	VillageID   string `json:"village_id,omitempty"`
	VillageName string `json:"village_name,omitempty"`
	// HeardAt is when that village last said anything of him.
	HeardAt *time.Time `json:"heard_at,omitempty"`
	// Settled: a guest who has gone home, and his home knows it.
	Settled bool `json:"settled,omitempty"`
	// CalledHome: he is in another village and has been called home. He comes when that
	// village has sent him.
	CalledHome bool `json:"called_home,omitempty"`
}

type awayListResponse struct {
	ContractVersion int             `json:"contract_version"`
	People          []awayPersonDTO `json:"people"`
}

func awayPersonToWire(p sim.AwayPerson) awayPersonDTO {
	out := awayPersonDTO{
		ActorID: string(p.ID), Name: p.DisplayName, Status: string(p.Status), Since: p.Since, Coins: p.Coins,
		Items: make([]umbilicalGrantItem, 0, p.Pack.Len()), // [] and not null on the wire
	}
	out.Settled, out.CalledHome = p.Settled, p.CalledHome
	switch {
	case p.Trip != nil:
		out.Trip, out.VillageID, out.VillageName, out.HeardAt = p.Trip.ID, p.Trip.VillageID, p.Trip.VillageName, &p.Trip.HeardAt
	case p.Guest != nil:
		out.Trip, out.VillageID, out.VillageName = p.Guest.Trip, p.Guest.VillageID, p.Guest.VillageName
	}
	for kind, qty := range p.Pack.Kinds() {
		out.Items = append(out.Items, umbilicalGrantItem{ItemKind: string(kind), Qty: qty})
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
	auditUmbilical(user.Username, "away.send", fmt.Sprintf("actor=%q village=%q coins=%d items=%d", req.ActorID, req.Village, req.Coins, len(goods)))
	if req.Village != "" {
		s.answerAway(w, r, sim.StartJourney(sim.ActorID(req.ActorID), req.Village, cmp.Or(req.Nights, 1), req.Coins, goods, time.Now()))
		return
	}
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
	s.answerAway(w, r, sim.BringBack(sim.ActorID(req.ActorID), time.Now())) // the steady clock counts, so no UTC()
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
	case errors.As(err, &kept), errors.Is(err, sim.ErrNoRoadSign), errors.Is(err, sim.ErrRoadImpassable), errors.Is(err, sim.ErrNoRoadYet), errors.Is(err, sim.ErrNoTerms):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, sim.ErrInvalidInventory):
		writeError(w, http.StatusBadRequest, "each item once, with a qty above zero")
	case errors.Is(err, sim.ErrNotAVillager), errors.Is(err, sim.ErrUnknownItemKind), errors.Is(err, sim.ErrNights),
		errors.Is(err, sim.ErrHoldingsUnderflow), errors.Is(err, sim.ErrHoldingsOverflow):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "away command failed")
	}
}
