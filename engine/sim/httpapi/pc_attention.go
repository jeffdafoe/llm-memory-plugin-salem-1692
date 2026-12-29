package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_attention.go — LLM-1642. The list "For your attention" and the letters on the wire.
// The same object is in /pc/me (attention), in the frame attention_changed and in the reply
// of each write, so the client needs one way to take it.

type attentionWireDTO struct {
	// Run is another one after each start of the engine. In one run the client keeps the
	// object with the higher Rev.
	Run   string                 `json:"run"`
	Rev   uint64                 `json:"rev"`
	Lines []attentionLineWireDTO `json:"lines"`
}

type attentionLineWireDTO struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Text  string `json:"text"`
	At    string `json:"at"`
	Waits bool   `json:"waits"`
	// New are ids that the client sends back to attention/seen when it has shown the line.
	New   []string               `json:"new"`
	Opens attentionTargetWireDTO `json:"opens"`
}

// attentionTargetWireDTO: x and y only for what "place".
type attentionTargetWireDTO struct {
	What string `json:"what"`
	X    *int   `json:"x,omitempty"`
	Y    *int   `json:"y,omitempty"`
}

func attentionWire(v sim.AttentionView) *attentionWireDTO {
	out := &attentionWireDTO{Run: v.Run, Rev: v.Rev, Lines: make([]attentionLineWireDTO, 0, len(v.Lines))}
	for _, l := range v.Lines {
		line := attentionLineWireDTO{Kind: string(l.Kind), Title: l.Title, Text: l.Text, At: storyTimeWire(l.At),
			Waits: l.Waits, New: l.New, Opens: attentionTargetWireDTO{What: l.Opens.What}}
		if line.New == nil {
			line.New = []string{}
		}
		if l.Opens.What == "place" {
			line.Opens.X, line.Opens.Y = &l.Opens.X, &l.Opens.Y
		}
		out.Lines = append(out.Lines, line)
	}
	return out
}

// attentionOf is the list of a character in the published snapshot.
func attentionOf(snap *sim.Snapshot, id sim.ActorID, pc *sim.ActorSnapshot) *attentionWireDTO {
	return attentionWire(snap.Attention.View(id, pc.IsAdmin && pc.Guest == nil))
}

type letterWireDTO struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body"`
	At    string `json:"at"`
	Read  bool   `json:"read"`
	Kept  bool   `json:"kept"`
}

type lettersResponse struct {
	Run     string          `json:"run"`
	Rev     uint64          `json:"rev"`
	Letters []letterWireDTO `json:"letters"`
}

// handlePCLetters — GET /api/village/pc/letters. The caller's own letters, the newest first.
// To get them does not make them read. 404 without a character.
func (s *Server) handlePCLetters(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	snap := s.world.Published()
	id, _, ok := findPCSnapshotByLogin(snap, user.Username)
	if !ok {
		writeError(w, http.StatusNotFound, "no character")
		return
	}
	out := lettersResponse{Letters: []letterWireDTO{}}
	if snap.Attention != nil {
		out.Run, out.Rev = snap.Attention.Run, snap.Attention.Rev
		if p := snap.Attention.Players[id]; p != nil {
			for _, l := range slices.Backward(p.Letters) {
				out.Letters = append(out.Letters, letterWireDTO{ID: l.ID, Kind: string(l.Kind), Title: l.Title, Body: l.Body,
					At: storyTimeWire(l.SentAt), Read: !l.ReadAt.IsZero(), Kept: l.Kept})
			}
		}
	}
	writeJSON(w, out)
}

// maxAttentionBodyBytes has room for the ids of a full list of lines and letters.
const maxAttentionBodyBytes = 64 << 10

type attentionSeenRequest struct {
	Seen map[sim.AttentionKind][]string `json:"seen"`
}

type lettersReadRequest struct {
	IDs []string `json:"ids"`
}

type letterKeepRequest struct {
	ID   string `json:"id"`
	Keep *bool  `json:"keep"`
}

// handlePCAttentionSeen — POST /api/village/pc/attention/seen. The client has shown these
// ids of the list to the player. An id that is not on his list now is ignored.
func (s *Server) handlePCAttentionSeen(w http.ResponseWriter, r *http.Request) {
	var req attentionSeenRequest
	if decodeAttention(w, r, &req) {
		s.changeAttention(w, r, func(id sim.ActorID, now time.Time) sim.Command {
			return sim.MarkAttentionSeen(id, req.Seen, now)
		})
	}
}

// handlePCLettersRead — POST /api/village/pc/letters/read. The client has shown these
// letters opened. An id that he does not have is ignored.
func (s *Server) handlePCLettersRead(w http.ResponseWriter, r *http.Request) {
	var req lettersReadRequest
	if decodeAttention(w, r, &req) {
		s.changeAttention(w, r, func(id sim.ActorID, now time.Time) sim.Command {
			return sim.ReadLetters(id, req.IDs, now)
		})
	}
}

// handlePCLetterKeep — POST /api/village/pc/letters/keep. Keeps a letter, or lets it go
// again. 404 gone for a letter that is no longer there, 409 full when he keeps too many.
func (s *Server) handlePCLetterKeep(w http.ResponseWriter, r *http.Request) {
	var req letterKeepRequest
	if !decodeAttention(w, r, &req) {
		return
	}
	if req.ID == "" || req.Keep == nil {
		writeError(w, http.StatusBadRequest, "id and keep are required")
		return
	}
	s.changeAttention(w, r, func(id sim.ActorID, _ time.Time) sim.Command {
		return sim.KeepLetter(id, req.ID, *req.Keep)
	})
}

func decodeAttention(w http.ResponseWriter, r *http.Request, into any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxAttentionBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

// changeAttention runs a change for the caller's own character and answers with his list.
func (s *Server) changeAttention(w http.ResponseWriter, r *http.Request, change func(sim.ActorID, time.Time) sim.Command) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	now := time.Now().UTC()
	res, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		id, ok := findPCByLogin(world, user.Username)
		if !ok {
			return nil, errPCNotFound
		}
		sim.TouchPCInput(world, id, now)
		return change(id, now).Fn(world)
	}})
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return
	case errors.Is(err, errPCNotFound), errors.Is(err, sim.ErrPCNotFound):
		writeError(w, http.StatusNotFound, "no character")
		return
	case errors.Is(err, sim.ErrLetterGone):
		writeCoded(w, http.StatusNotFound, map[string]any{"error": err.Error(), "code": "gone"})
		return
	case errors.Is(err, sim.ErrTooManyKept):
		writeCoded(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "full"})
		return
	default:
		log.Printf("httpapi: %s for %q: %v", r.URL.Path, user.Username, err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	view, ok := res.(sim.AttentionView)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected answer")
		return
	}
	writeJSON(w, map[string]any{"attention": attentionWire(view)})
}

type umbilicalAttentionLineDTO struct {
	Kind   string   `json:"kind"`
	Admins bool     `json:"admins"`
	Player string   `json:"player,omitempty"`
	Title  string   `json:"title"`
	Text   string   `json:"text"`
	At     string   `json:"at"`
	Items  []string `json:"items"`
}

type umbilicalAttentionPlayerDTO struct {
	ActorID string         `json:"actor_id"`
	Letters int            `json:"letters"`
	Unread  int            `json:"unread"`
	Kept    int            `json:"kept"`
	Kinds   map[string]int `json:"kinds"`
	Seen    int            `json:"seen"`
}

// handleUmbilicalAttention — GET /umbilical/attention. The lines that are set, and how many
// letters each player has. The texts of the letters are the player's and are left out.
func (s *Server) handleUmbilicalAttention(w http.ResponseWriter, _ *http.Request) {
	lines, players := []umbilicalAttentionLineDTO{}, []umbilicalAttentionPlayerDTO{}
	if a := s.world.Published().Attention; a != nil {
		for _, l := range a.Lines {
			items := l.Items
			if items == nil {
				items = []string{}
			}
			lines = append(lines, umbilicalAttentionLineDTO{Kind: string(l.Kind), Admins: l.For.Admins, Player: string(l.For.Player),
				Title: l.Title, Text: l.Text, At: storyTimeWire(l.At), Items: items})
		}
		for id, p := range a.Players {
			row := umbilicalAttentionPlayerDTO{ActorID: string(id), Letters: len(p.Letters), Seen: len(p.Seen), Kinds: map[string]int{}}
			for _, l := range p.Letters {
				row.Kinds[string(l.Kind)]++
				if l.ReadAt.IsZero() {
					row.Unread++
				}
				if l.Kept {
					row.Kept++
				}
			}
			players = append(players, row)
		}
		slices.SortFunc(players, func(x, y umbilicalAttentionPlayerDTO) int {
			if x.ActorID < y.ActorID {
				return -1
			}
			return 1
		})
	}
	writeJSON(w, map[string]any{"lines": lines, "players": players})
}
