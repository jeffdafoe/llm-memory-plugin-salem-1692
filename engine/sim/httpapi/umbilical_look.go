package httpapi

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_look.go — the operator's hand on things to look at closely (LLM-1563).
// The words live in this server's database only, so these routes are how they get
// there: GET /umbilical/texts, POST /umbilical/text/set and
// POST /umbilical/object/set-look.
//
// A write goes to the database first and into the running village second, so a write
// that fails changes neither.

// LookWriter is the durable half, injected by cmd/engine (Server.SetLookWriter) so
// that httpapi does not import the pg package. pg.LooksRepo satisfies it.
type LookWriter interface {
	SaveText(ctx context.Context, key sim.TextKey, body string) error
	SaveLook(ctx context.Context, id sim.VillageObjectID, look *sim.ObjectLook) error
}

// lookStepTimeout bounds each half of a write. Neither depends on the request, so a
// dropped call cannot stop between the two, and a slow save leaves the live half its
// own time.
const lookStepTimeout = 10 * time.Second

type umbilicalTextDTO struct {
	Group    string `json:"group"`
	Index    int    `json:"index"`
	Language string `json:"language"`
	Body     string `json:"body"`
}

type umbilicalLookDTO struct {
	ObjectID string `json:"object_id"`
	Picture  string `json:"picture"`
	Group    string `json:"group"`
	Index    int    `json:"index"`
}

type umbilicalTextsResponse struct {
	Texts []umbilicalTextDTO `json:"texts"`
	Looks []umbilicalLookDTO `json:"looks"`
}

func (s *Server) handleUmbilicalTexts(w http.ResponseWriter, r *http.Request) {
	group := strings.TrimSpace(r.URL.Query().Get("group"))
	out := umbilicalTextsResponse{Texts: []umbilicalTextDTO{}, Looks: []umbilicalLookDTO{}}
	_, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		for key, body := range world.Texts {
			if group == "" || key.Group == group {
				out.Texts = append(out.Texts, umbilicalTextDTO{key.Group, key.Index, key.Language, body})
			}
		}
		for id, look := range world.Looks {
			if group == "" || look.TextGroup == group {
				out.Looks = append(out.Looks, umbilicalLookDTO{string(id), look.Picture, look.TextGroup, look.TextIndex})
			}
		}
		return nil, nil
	}})
	if err != nil {
		// The command may still run after this return, and out is its own then.
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			writeError(w, http.StatusInternalServerError, "could not read the texts")
		}
		return
	}
	slices.SortFunc(out.Texts, func(a, b umbilicalTextDTO) int {
		return cmp.Or(cmp.Compare(a.Group, b.Group), cmp.Compare(a.Index, b.Index), cmp.Compare(a.Language, b.Language))
	})
	slices.SortFunc(out.Looks, func(a, b umbilicalLookDTO) int {
		return cmp.Or(cmp.Compare(a.Group, b.Group), cmp.Compare(a.Index, b.Index), cmp.Compare(a.ObjectID, b.ObjectID))
	})
	writeJSON(w, out)
}

func (s *Server) handleUmbilicalTextSet(w http.ResponseWriter, r *http.Request) {
	var req umbilicalTextDTO
	user, ok := s.beginLookEdit(w, r, &req)
	if !ok {
		return
	}
	key := sim.TextKey{Group: strings.TrimSpace(req.Group), Index: req.Index, Language: strings.TrimSpace(req.Language)}
	if key.Language == "" {
		key.Language = sim.DefaultLanguage
	}
	body := strings.TrimSpace(strings.ReplaceAll(req.Body, "\r\n", "\n"))
	if err := cmp.Or(key.Validate(), sim.ValidateTextBody(body)); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// The length, not the words: the log is read by people who play.
	auditUmbilical(user, "text.set", fmt.Sprintf("group=%q index=%d language=%q chars=%d", key.Group, key.Index, key.Language, len([]rune(body))))
	s.applyLookEdit(w, r, "text",
		func(ctx context.Context) error { return s.lookWriter.SaveText(ctx, key, body) },
		sim.SetText(key, body),
		umbilicalTextDTO{key.Group, key.Index, key.Language, body})
}

func (s *Server) handleUmbilicalObjectSetLook(w http.ResponseWriter, r *http.Request) {
	var req umbilicalLookDTO
	user, ok := s.beginLookEdit(w, r, &req)
	if !ok {
		return
	}
	id := sim.VillageObjectID(strings.TrimSpace(req.ObjectID))
	if id == "" {
		writeError(w, http.StatusBadRequest, "object_id is required")
		return
	}
	var look *sim.ObjectLook
	if picture := strings.TrimSpace(req.Picture); picture != "" {
		look = &sim.ObjectLook{Picture: picture, TextGroup: strings.TrimSpace(req.Group), TextIndex: req.Index}
		if err := look.Validate(); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if snap := s.world.Published(); snap == nil || snap.VillageObjects[id] == nil {
		writeError(w, http.StatusNotFound, sim.ErrVillageObjectNotFound.Error())
		return
	}
	auditUmbilical(user, "object.set-look", fmt.Sprintf("id=%q picture=%q group=%q index=%d", id, req.Picture, req.Group, req.Index))
	s.applyLookEdit(w, r, "look",
		func(ctx context.Context) error { return s.lookWriter.SaveLook(ctx, id, look) },
		sim.SetObjectLook(id, look), req)
}

// beginLookEdit is what both writes start with: who asks, a writer to save with, and
// the body. ok is false when it has answered.
func (s *Server) beginLookEdit(w http.ResponseWriter, r *http.Request, req any) (username string, ok bool) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return "", false
	}
	if s.lookWriter == nil {
		writeError(w, http.StatusServiceUnavailable, "texts cannot be saved on this deploy")
		return "", false
	}
	return user.Username, decodeUmbilicalBody(w, r, req)
}

// applyLookEdit saves, then changes the running village, then answers with done.
func (s *Server) applyLookEdit(w http.ResponseWriter, r *http.Request, what string, save func(context.Context) error, live sim.Command, done any) {
	s.lookEditMu.Lock()
	defer s.lookEditMu.Unlock()
	base := context.WithoutCancel(r.Context())
	saving, cancel := context.WithTimeout(base, lookStepTimeout)
	defer cancel()
	if err := save(saving); err != nil {
		log.Printf("umbilical %s: %v", what, err)
		writeError(w, http.StatusInternalServerError, "the "+what+" could not be saved; an object placed in the last few minutes has to be checkpointed first")
		return
	}
	applying, cancelApply := context.WithTimeout(base, lookStepTimeout)
	defer cancelApply()
	if _, err := s.world.SendContext(applying, live); err != nil {
		log.Printf("umbilical %s: saved, perhaps not live: %v", what, err)
		writeError(w, http.StatusInternalServerError, "the "+what+" is saved, but the village may not show it yet; read it back with /umbilical/texts, or send it again")
		return
	}
	writeJSON(w, done)
}
