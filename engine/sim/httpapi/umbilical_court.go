package httpapi

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_court.go — the operator's window on the magistrates (LLM-695).
//
//   GET  /umbilical/court/cases — every case, newest first, with its ruling.
//   POST /umbilical/court/file  — put a matter on the docket as if the named
//                                 villager brought it (control; no daily limit).
//                                 How the ledger case is seeded as the first case.
//   POST /umbilical/court/sit   — hear every pending case now, regardless of the
//                                 sitting time (control). Runs in the background.
//                                 With {"live": true} the Magistrate comes to the
//                                 Meeting House for it (LLM-1321).
//   POST /umbilical/court/sit/cancel — call off a court in the Meeting House before
//                                 the Magistrate has come in (LLM-1327).

const (
	defaultCourtLiveMinutes = 10
	maxCourtLiveMinutes     = 60
)

// CourtSitter is the court runner as the umbilical sees it.
type CourtSitter interface {
	SitNow() ([]sim.CourtCaseID, error)
	SitLive(in time.Duration) ([]sim.CourtCaseID, error)
	CallOff() error
}

// SetCourt wires the court runner behind /umbilical/court/sit. Unset → 503.
func (s *Server) SetCourt(c CourtSitter) {
	s.court = c
}

type umbilicalCourtParty struct {
	ActorID string `json:"actor_id"`
	Name    string `json:"name"`
}

type umbilicalCourtCase struct {
	ID            string                `json:"id"`
	FiledAt       time.Time             `json:"filed_at"`
	FiledBy       string                `json:"filed_by"`
	Parties       []umbilicalCourtParty `json:"parties"`
	Complaint     string                `json:"complaint"`
	Status        string                `json:"status"`
	Seeded        bool                  `json:"seeded,omitempty"`
	FromFloor     bool                  `json:"from_floor,omitempty"` // opened by the Magistrate on the open floor (LLM-1329)
	RuledAt       *time.Time            `json:"ruled_at,omitempty"`
	Result        string                `json:"result,omitempty"`
	FoundFor      string                `json:"found_for,omitempty"`
	Payer         string                `json:"payer,omitempty"`
	Payee         string                `json:"payee,omitempty"`
	AmountOrdered int                   `json:"amount_ordered,omitempty"`
	AmountPaid    int                   `json:"amount_paid,omitempty"`
	Words         string                `json:"words,omitempty"`
	// EndedOrders are the open orders a pay ruling ended (LLM-1266).
	EndedOrders []umbilicalCourtEndedOrder `json:"ended_orders,omitempty"`
}

type umbilicalCourtEndedOrder struct {
	OrderID uint64 `json:"order_id"`
	Goods   string `json:"goods"`
	Paid    int    `json:"paid"`
}

func toUmbilicalCourtCase(c *sim.CourtCase) umbilicalCourtCase {
	out := umbilicalCourtCase{
		ID:        string(c.ID),
		FiledAt:   c.FiledAt,
		FiledBy:   c.FiledByName,
		Complaint: c.Complaint,
		Status:    c.Status,
		Seeded:    c.Seeded,
		FromFloor: c.FromFloor,
		Result:    string(c.Result),
		Words:     c.Words,
	}
	for _, p := range c.Parties {
		out.Parties = append(out.Parties, umbilicalCourtParty{ActorID: string(p.ActorID), Name: p.Name})
	}
	if c.Status == sim.CourtCaseStatusRuled {
		t := c.RuledAt
		out.RuledAt = &t
		out.FoundFor = c.PartyName(c.FoundForID)
		if c.Result == sim.CourtResultPay {
			out.Payer = c.PartyName(c.PayerID)
			out.Payee = c.PartyName(c.PayeeID)
			out.AmountOrdered = c.AmountOrdered
			out.AmountPaid = c.AmountPaid
			for _, e := range c.EndedOrders {
				out.EndedOrders = append(out.EndedOrders, umbilicalCourtEndedOrder{OrderID: uint64(e.OrderID), Goods: e.Goods, Paid: e.Paid})
			}
		}
	}
	return out
}

func (s *Server) handleUmbilicalCourtCases(w http.ResponseWriter, r *http.Request) {
	res, err := s.world.SendContext(r.Context(), sim.CourtCaseList())
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	cases, _ := res.([]*sim.CourtCase)
	out := make([]umbilicalCourtCase, 0, len(cases))
	for _, c := range cases {
		out = append(out, toUmbilicalCourtCase(c))
	}
	writeJSON(w, map[string]any{"cases": out})
}

type umbilicalCourtFileRequest struct {
	FiledBy   string   `json:"filed_by"`
	Parties   []string `json:"parties"`
	Complaint string   `json:"complaint"`
}

func (s *Server) handleUmbilicalCourtFile(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalCourtFileRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.FiledBy) == "" {
		writeError(w, http.StatusBadRequest, "filed_by is required")
		return
	}
	auditUmbilical(user.Username, "court.file", fmt.Sprintf("filed_by=%q", req.FiledBy))

	res, err := s.world.SendContext(r.Context(), sim.CourtResolveVillager(req.FiledBy))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	filer, _ := res.(sim.CourtVillager)
	res, err = s.world.SendContext(r.Context(), sim.FileCourtCase(filer.ID, req.Parties, req.Complaint, time.Now().UTC(), true))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	filed, _ := res.(sim.CourtFileResult)
	writeJSON(w, map[string]any{
		"case":     toUmbilicalCourtCase(filed.Case),
		"heard_at": filed.HeardAt,
	})
}

// The minutes are optional: a pointer tells "not given" (nil) from a 0, which is
// refused.
type umbilicalCourtSitRequest struct {
	Live    bool `json:"live"`
	Minutes *int `json:"minutes"`
}

func (s *Server) handleUmbilicalCourtSit(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	if s.court == nil {
		writeError(w, http.StatusServiceUnavailable, "the court runner is not wired")
		return
	}
	// The route took no body before LLM-1321, and an empty one still means a hearing
	// without an audience. Peek looks at the first byte and leaves it for the decoder.
	var req umbilicalCourtSitRequest
	body := bufio.NewReader(r.Body)
	if _, err := body.Peek(1); !errors.Is(err, io.EOF) { // something is there, or the read failed
		r.Body = io.NopCloser(body)
		if !decodeUmbilicalBody(w, r, &req) {
			return
		}
	}
	minutes := defaultCourtLiveMinutes
	if req.Minutes != nil {
		minutes = *req.Minutes
	}
	if minutes < 1 || minutes > maxCourtLiveMinutes {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("minutes must be 1-%d", maxCourtLiveMinutes))
		return
	}
	if req.Minutes != nil && !req.Live {
		writeError(w, http.StatusBadRequest, "minutes is only for a live court: give live: true")
		return
	}
	auditUmbilical(user.Username, "court.sit", fmt.Sprintf("live=%t minutes=%d", req.Live, minutes))
	var ids []sim.CourtCaseID
	var err error
	if req.Live {
		ids, err = s.court.SitLive(time.Duration(minutes) * time.Minute)
	} else {
		ids, err = s.court.SitNow()
	}
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, string(id))
	}
	writeJSON(w, map[string]any{"hearing": out})
}

// handleUmbilicalCourtSitCancel calls off a live court that is being prepared, a forced
// one or the day's own.
func (s *Server) handleUmbilicalCourtSitCancel(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	if s.court == nil {
		writeError(w, http.StatusServiceUnavailable, "the court runner is not wired")
		return
	}
	var req struct{}
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	auditUmbilical(user.Username, "court.sit.cancel", "")
	if err := s.court.CallOff(); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, map[string]any{"called_off": true})
}
