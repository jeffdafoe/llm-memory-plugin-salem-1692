package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_court_room.go — LLM-1323, the Magistrate in the Meeting House by hand.
//
//	GET  /umbilical/court/room       — is he there, and who hears him (sim.CourtRoom).
//	POST /umbilical/court/room/enter — bring him in (sim.EnterCourt).
//	POST /umbilical/court/room/say   — have him say a line (sim.SayInCourt).
//	POST /umbilical/court/room/ask   — have him call on a person, or ask the room
//	                                   (sim.AskInCourt, LLM-1328).
//	GET  /umbilical/court/room/testimony — what was said, and how the question stands.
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
	Floor   bool             `json:"floor,omitempty"` // the floor is open (LLM-1329)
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

type courtRoomAskRequest struct {
	Text   string `json:"text"`
	To     string `json:"to"`
	Turns  int    `json:"turns"`
	Enough int    `json:"enough"`
}

type courtAnswerDTO struct {
	Who     courtPersonDTO `json:"who"`
	Outcome string         `json:"outcome"`
	Words   []string       `json:"words,omitempty"`
}

type courtLineDTO struct {
	N     int       `json:"n"`
	Name  string    `json:"name"`
	Text  string    `json:"text"`
	At    time.Time `json:"at"`
	Asked bool      `json:"asked,omitempty"`
}

type courtRoomAskResponse struct {
	ID uint64 `json:"id"`
	courtRoomSayResponse
}

type courtStandingDTO struct {
	ID      uint64           `json:"id"`
	Text    string           `json:"text"`
	Turn    *courtPersonDTO  `json:"turn,omitempty"`
	Waiting []courtPersonDTO `json:"waiting"`
	Answers []courtAnswerDTO `json:"answers"`
}

type courtReplyDTO struct {
	ID       uint64           `json:"id"`
	Text     string           `json:"text"`
	To       *courtPersonDTO  `json:"to,omitempty"`
	AskedAt  time.Time        `json:"asked_at"`
	EndedAt  time.Time        `json:"ended_at"`
	End      string           `json:"end"`
	Answers  []courtAnswerDTO `json:"answers"`
	NotAsked []courtPersonDTO `json:"not_asked"`
}

type courtTestimonyDTO struct {
	Lines    []courtLineDTO    `json:"lines"`
	Last     int               `json:"last"`
	Standing *courtStandingDTO `json:"standing,omitempty"`
	Reply    *courtReplyDTO    `json:"reply,omitempty"`
}

func toCourtAnswersDTO(answers []sim.CourtAnswer) []courtAnswerDTO {
	out := make([]courtAnswerDTO, 0, len(answers))
	for _, a := range answers {
		out = append(out, courtAnswerDTO{Who: toCourtPersonDTO(a.Who), Outcome: string(a.Outcome), Words: a.Words})
	}
	return out
}

func toCourtTestimonyDTO(v sim.CourtTestimonyView) courtTestimonyDTO {
	one := func(p *sim.CourtPerson) *courtPersonDTO {
		if p == nil {
			return nil
		}
		d := toCourtPersonDTO(*p)
		return &d
	}
	out := courtTestimonyDTO{Lines: make([]courtLineDTO, 0, len(v.Lines)), Last: v.Last}
	for _, l := range v.Lines {
		out.Lines = append(out.Lines, courtLineDTO{N: l.N, Name: l.Name, Text: l.Text, At: l.At, Asked: l.Asked})
	}
	if s := v.Standing; s != nil {
		out.Standing = &courtStandingDTO{ID: s.ID, Text: s.Text, Turn: one(s.Turn), Waiting: toCourtPeopleDTO(s.Waiting), Answers: toCourtAnswersDTO(s.Answers)}
	}
	if r := v.Reply; r != nil {
		out.Reply = &courtReplyDTO{ID: r.ID, Text: r.Text, To: one(r.To), AskedAt: r.AskedAt, EndedAt: r.EndedAt, End: string(r.End),
			Answers: toCourtAnswersDTO(r.Answers), NotAsked: toCourtPeopleDTO(r.NotAsked)}
	}
	return out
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
		out.Floor = v.Floor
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

// handleUmbilicalCourtRoomAsk asks, and does not wait for what comes of it: that can
// take minutes. GET /court/room/testimony shows it.
func (s *Server) handleUmbilicalCourtRoomAsk(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req courtRoomAskRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.Turns < 0 || req.Enough < 0 {
		writeError(w, http.StatusBadRequest, "turns and enough cannot be negative")
		return
	}
	auditUmbilical(user.Username, "court.room.ask", fmt.Sprintf("to=%q text=%q", req.To, req.Text))
	res, err := s.world.SendContext(r.Context(), sim.AskInCourt(sim.CourtAsk{Text: req.Text, To: req.To, Turns: req.Turns, Enough: req.Enough}, time.Now().UTC()))
	if err != nil {
		writeCourtRoomError(w, err)
		return
	}
	asked, _ := res.(sim.CourtAsked)
	out := courtRoomAskResponse{ID: asked.ID, courtRoomSayResponse: courtRoomSayResponse{HeardBy: toCourtPeopleDTO(asked.HeardBy)}}
	if asked.To != nil {
		to := toCourtPersonDTO(*asked.To)
		out.To = &to
	}
	writeJSON(w, out)
}

func (s *Server) handleUmbilicalCourtRoomTestimony(w http.ResponseWriter, r *http.Request) {
	since := 0
	if v := r.URL.Query().Get("since"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "since is the number of a line")
			return
		}
		since = n
	}
	res, err := s.world.SendContext(r.Context(), sim.CourtTestimony(since, time.Now().UTC()))
	if err != nil {
		writeCourtRoomError(w, err)
		return
	}
	view, _ := res.(sim.CourtTestimonyView)
	writeJSON(w, toCourtTestimonyDTO(view))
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
	var asleep sim.ErrCourtAsleep
	var shared sim.ErrCourtShared
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// Caller gone / timed out; the response is moot.
	case errors.Is(err, sim.ErrCourtSitting), errors.Is(err, sim.ErrCourtNotSitting), errors.Is(err, sim.ErrCourtNoHouse), errors.Is(err, sim.ErrCourtAsking):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, sim.ErrCourtLineEmpty), errors.Is(err, sim.ErrCourtLineTooLong), errors.As(err, &absent), errors.As(err, &asleep), errors.As(err, &shared):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "the court room call failed")
	}
}
