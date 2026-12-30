package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// coordinator.go — LLM-1638: the owner of this village joins a coordinator by its address, and
// leaves it. Through it the village reaches others. The states and the rules are in package
// villagelink (join.go).
//
//	GET  /api/village/coordinator                       how the village stands
//	POST /api/village/admin/coordinator/join            {address}
//	POST /api/village/admin/coordinator/ask-again
//	POST /api/village/admin/coordinator/leave
//	POST /api/village/admin/coordinator/seen            an admin has read the last answer
//	POST /api/village/admin/coordinator/decide          {code, approve, known}: about a village that asks
//	                                                    to join, on the coordinator's own server
//	GET  /api/village/coordinator/check?nonce=          for the coordinator, without a login
//
// All but the last one are below /umbilical/coordinator too, for an operator. There join also takes
// {key}, from an invitation. No answer has a key in it.

// CoordinatorDTO is the answer of GET /api/village/coordinator, and of the POST routes.
type CoordinatorDTO struct {
	ContractVersion int    `json:"contract_version"`
	State           string `json:"state"` // villagelink.State
	// Coordinator is its host name, like world.example.com, or "".
	Coordinator string `json:"coordinator"`
	// Code is what the owner of the coordinator needs to approve this village. "" when none is
	// needed now.
	Code string `json:"code"`
	// Since is when this state began. Null when there never was a coordinator.
	Since *time.Time `json:"since"`
	// Linked: the village is connected to its coordinator in this moment.
	Linked bool `json:"linked"`
	// Message is a sentence for the owner.
	Message string `json:"message"`
	// AnswerRead is false while no admin has read the last answer of the coordinator.
	AnswerRead bool `json:"answer_read"`
	// AskAgainAt is when a village that was refused may ask again.
	AskAgainAt *time.Time `json:"ask_again_at"`
	// Travelers is who is between two villages now. They are called home when the village leaves.
	Travelers TravelersDTO `json:"travelers"`
	// Leaving is null but in the state leaving.
	Leaving *LeavingDTO `json:"leaving"`
	// Requests is the villages that ask to join, the oldest first, in the village on the
	// coordinator's own server. Null in every other one, and while there is no list.
	Requests []CoordinatorRequestDTO `json:"requests"`
}

// TravelersDTO is our own people who are in another village, and guests who are here or held.
type TravelersDTO struct {
	Away   []villagelink.Traveler `json:"away"`
	Guests []villagelink.Traveler `json:"guests"`
}

// LeavingDTO is on whom a village waits that leaves, and until when at the latest. That can become
// later when the engine starts again.
type LeavingDTO struct {
	Until time.Time `json:"until"`
	TravelersDTO
}

func (s *Server) travelersDTO() TravelersDTO {
	out := TravelersDTO{Away: []villagelink.Traveler{}, Guests: []villagelink.Traveler{}}
	for _, p := range s.world.BetweenVillagesNow() {
		if who := (villagelink.Traveler{Name: p.Name, Village: p.Village}); p.Guest {
			out.Guests = append(out.Guests, who)
		} else {
			out.Away = append(out.Away, who)
		}
	}
	return out
}

// CoordinatorRequestDTO is a village that asks. Its owner chose name and address, so a page shows
// them as plain text.
type CoordinatorRequestDTO struct {
	Code    string    `json:"code"`
	Name    string    `json:"name"`
	Address string    `json:"address"`
	Since   time.Time `json:"since"`
	// Known is one of the Known words of package wire, or "" for a new village.
	Known string `json:"known"`
	// Warning is a sentence to read before deciding, or "".
	Warning string `json:"warning"`
}

// requestWarning says what is special about a village that asks.
func requestWarning(r wire.Request) string {
	switch r.Known {
	case wire.KnownNew:
		return ""
	case wire.KnownMember:
		return r.Name + " is a member already. If you approve this, the key that it has now ends."
	case wire.KnownBack:
		return r.Name + " was here before, and comes with another key."
	case wire.KnownRevoked:
		return "You have ended the connection of " + r.Name + " before."
	case wire.KnownSameKey:
		return r.Name + " has the key from before the coordinator's database was restored, so you need not compare the code. Have you ended its connection or given it a new key since that backup?"
	}
	return "The coordinator says something about " + r.Name + " that this engine does not know: " + r.Known + "."
}

func (s *Server) coordinatorDTO() CoordinatorDTO {
	m := s.villageLink.Membership()
	out := CoordinatorDTO{
		ContractVersion: ContractVersion, State: string(m.State), Coordinator: villagelink.HostOf(m.Address), Code: m.Code, AnswerRead: m.AnswerRead,
		Travelers: s.travelersDTO(),
	}
	if m.State == villagelink.Leaving {
		out.Leaving = &LeavingDTO{Until: s.world.LeavingUntil(m.Since), TravelersDTO: out.Travelers}
	}
	if !m.Since.IsZero() {
		out.Since = &m.Since
	}
	if !m.AskAgainAt.IsZero() {
		out.AskAgainAt = &m.AskAgainAt
	}
	var status villagelink.Status
	if s.villageLink != nil {
		status, _ = s.villageLink.Status()
	}
	out.Linked = status.Linked
	if requests, _ := s.villageLink.Requests(); requests != nil {
		out.Requests = []CoordinatorRequestDTO{}
		for _, r := range requests {
			out.Requests = append(out.Requests, CoordinatorRequestDTO{Code: r.Code, Name: r.Name, Address: r.Address, Since: r.Since, Known: r.Known, Warning: requestWarning(r)})
		}
	}
	out.Message = coordinatorWords(m, status, s.world.VillageName(), time.Now())
	return out
}

// coordinatorWords says to the owner how the village stands with its coordinator.
func coordinatorWords(m villagelink.Membership, status villagelink.Status, village string, now time.Time) string {
	host := villagelink.HostOf(m.Address)
	switch m.State {
	case villagelink.None:
		if m.Unconfirmed != "" && !m.AnswerRead {
			return villagelink.HostOf(m.Unconfirmed) + " has not confirmed that this village has left. The key may still be valid there, but nobody has it any more."
		}
		return "This village has no coordinator. Enter the address of one, and it can be connected with other villages."
	case villagelink.Declined:
		if now.Before(m.AskAgainAt) {
			return "The owner of " + host + " has refused this village. You can ask again a day after that."
		}
		return "The owner of " + host + " has refused this village. You can ask again."
	case villagelink.Ended:
		return "The owner of " + host + " has ended the connection of this village. You can ask to join again."
	case villagelink.Unanswered:
		return "The owner of " + host + " has not answered for two weeks, so this village does not ask any more. You can ask again."
	case villagelink.Leaving:
		return "This village is leaving " + host + ". Whoever is between two villages is called home first."
	case villagelink.Lost:
		return "This server has lost its key for " + host + ". Join " + host + " again, or leave it."
	}
	joined := m.State == villagelink.Joined
	if status.Linked {
		if status.Insane != nil {
			return "All roads of this village are impassable. " + coordinatorSays(status.Insane.Message)
		}
		return "This village is connected to " + host + "."
	}
	if status.Problem != "" {
		return "This village cannot connect to a coordinator: " + status.Problem + "."
	}
	f := status.LastFailure
	if f == nil {
		if joined {
			return "This village is connecting to " + host + "."
		}
		return "This village is asking " + host + "."
	}
	if joined && m.Code != "" {
		return host + " does not know this village any more. Its owner has to approve it again. Send them this code."
	}
	switch f.Refused {
	case "":
		if joined {
			return "There is no connection to " + host + " now. This village tries again by itself."
		}
		return "Nobody answers at " + host + " as a coordinator does. Is the address right? This village tries again by itself."
	case wire.Waiting:
		return "Waiting for the owner of " + host + ". Send them this code."
	case wire.Checking:
		return host + " is looking whether this village can be reached at its address."
	case wire.Unreachable:
		return host + " cannot reach this village at its address, so players could not either. It looks again by itself."
	case wire.AnotherVillage:
		return host + " looked at the address of this village and did not find it there. Is " + host + " the name that its owner gave you? It looks again by itself."
	case wire.NameTaken:
		return "Another village at " + host + " is called " + village + " already. Give this village another name, and it asks again by itself."
	case wire.Full:
		return "Too many villages wait at " + host + " now. This village asks again in some minutes."
	case wire.InUse:
		return host + " has a connection of this village already. Does a copy of this server run somewhere?"
	case wire.CannotSave:
		return "This village has not been saved since it started, or it cannot be saved. It tries again after the next save."
	case wire.Restored:
		return "A backup was restored, here or at " + host + ". This village connects again by itself, a quarter of an hour after that."
	case wire.WrongKey:
		if joined {
			return host + " does not know the key of this village any more. Its owner can invite this village again."
		}
		return host + " runs an older coordinator, which takes no requests. Its owner can invite this village."
	}
	return "There is no connection to " + host + " now. " + coordinatorSays(f.Message)
}

func (s *Server) handleCoordinator(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.coordinatorDTO())
}

type coordinatorJoinRequest struct {
	Address string `json:"address"`
	Key     string `json:"key"`
}

// orderPatience is how long a route waits for the link, which may be waiting for the end of a
// connection.
const orderPatience = 30 * time.Second

// coordinatorOrder makes a route out of something that the link does.
func (s *Server) coordinatorOrder(do func(ctx context.Context, w http.ResponseWriter, r *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), orderPatience)
		defer cancel()
		err := villagelink.ErrNoPlace
		if s.villageLink != nil {
			err = do(ctx, w, r)
		}
		switch {
		case errors.Is(err, errAnswered):
		case err != nil:
			writeCoordinatorError(w, err)
		default:
			writeJSON(w, s.coordinatorDTO())
		}
	}
}

// errAnswered: the request has had its answer.
var errAnswered = errors.New("answered")

// handleCoordinatorJoin is join. Only an operator can give a key, and an address on this same
// machine: an admin of the game could else look for other services of the server with it.
func (s *Server) handleCoordinatorJoin(operator bool) http.HandlerFunc {
	return s.coordinatorOrder(func(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
		var req coordinatorJoinRequest
		if !decodeAdminBody(w, r, &req) {
			return errAnswered
		}
		address, err := villagelink.ParseAddress(req.Address)
		if err == nil && !operator && villagelink.OnThisMachine(address) {
			err = errors.New("the address of a coordinator is like world.example.com")
		}
		if err != nil {
			writeCoded(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "code": "address"})
			return errAnswered
		}
		var key villagelink.Key
		if operator && req.Key != "" {
			if key, err = villagelink.NewKey(req.Key); err != nil {
				writeCoded(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "code": "key"})
				return errAnswered
			}
		}
		if user := userFromContext(r.Context()); operator && user != nil {
			auditUmbilical(user.Username, "coordinator.join", address)
		}
		return s.villageLink.Join(ctx, address, key)
	})
}

// coordinatorAction is a route without a body.
func (s *Server) coordinatorAction(name string, operator bool, do func(ctx context.Context) error) http.HandlerFunc {
	return s.coordinatorOrder(func(ctx context.Context, _ http.ResponseWriter, r *http.Request) error {
		if user := userFromContext(r.Context()); operator && user != nil {
			auditUmbilical(user.Username, "coordinator."+name, "")
		}
		return do(ctx)
	})
}

type coordinatorDecideRequest struct {
	Code string `json:"code"`
	// Approve must be there: a refusal by mistake keeps a village out for a day.
	Approve *bool `json:"approve"`
	// Known is that of the request on the page. When it is another one now, the coordinator says
	// that the admin should look again. Without it the engine takes the one that it has.
	Known *string `json:"known"`
}

// handleCoordinatorDecide approves or refuses a village that asks to join. The coordinator does it,
// and writes the login of whoever says so into its history.
func (s *Server) handleCoordinatorDecide(operator bool) http.HandlerFunc {
	return s.coordinatorOrder(func(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
		var req coordinatorDecideRequest
		if !decodeAdminBody(w, r, &req) {
			return errAnswered
		}
		if req.Approve == nil {
			writeCoded(w, http.StatusUnprocessableEntity, map[string]any{"error": "approve must be true or false", "code": "approve"})
			return errAnswered
		}
		user := userFromContext(r.Context())
		if user == nil { // both ways to this route have a login
			writeAuthError(w, "invalid")
			return errAnswered
		}
		if operator {
			auditUmbilical(user.Username, "coordinator.decide", fmt.Sprintf("%q approve=%v", req.Code, *req.Approve))
		}
		return s.villageLink.Decide(ctx, req.Code, *req.Approve, req.Known, user.Username)
	})
}

// coordinatorActions are the POST routes, by the last part of their path.
func (s *Server) coordinatorActions(operator bool) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"join":      s.handleCoordinatorJoin(operator),
		"ask-again": s.coordinatorAction("ask-again", operator, func(ctx context.Context) error { return s.villageLink.AskAgain(ctx) }),
		"leave":     s.coordinatorAction("leave", operator, func(ctx context.Context) error { return s.villageLink.Leave(ctx) }),
		"seen":      s.coordinatorAction("seen", operator, func(ctx context.Context) error { return s.villageLink.Seen(ctx) }),
		"decide":    s.handleCoordinatorDecide(operator),
	}
}

// umbilicalCoordinatorRoutes is the same for an operator, in the table of the umbilical.
func (s *Server) umbilicalCoordinatorRoutes() []umbilicalRoute {
	actions := s.coordinatorActions(true)
	route := func(name, summary string) umbilicalRoute {
		return umbilicalRoute{http.MethodPost, umbilicalBasePath + "/coordinator/" + name, summary + " Answers as GET /umbilical/coordinator. A refusal has a code.", true, actions[name]}
	}
	return []umbilicalRoute{
		route("join", "Join a coordinator, through which this village reaches others (LLM-1638). Body: {address, key?}. address is like world.example.com. Without a key the village makes one and asks: the owner of the coordinator approves it by the code that GET /umbilical/coordinator shows. key is from `salem-coordinator invite` or `rekey`, where the owner has said yes already."),
		route("ask-again", "Ask the same coordinator once more, after it said no (a day later), ended the connection, or did not answer. Body: {}."),
		route("leave", "Leave the coordinator, or call a request off. Body: {}. The state is leaving until everybody who is between two villages is home: some seconds, or about 20 minutes when others do not answer. leaving says on whom it waits. Nobody can call it off. The road signs stay, and their roads are impassable."),
		route("seen", "Say that the last answer of the coordinator was read. Body: {}."),
		route("decide", "Approve or refuse a village that asks to join the coordinator, in the village on the coordinator's own server. Body: {code, approve, known?}. known is that of the request that you have looked at: when it has changed since, the answer is 409 refused. The code is in requests of GET /umbilical/coordinator: compare it with the one that the owner of the other village reads, but not for known same_key. 409 not_own when this village has no list of requests, 409 refused with the reason of the coordinator, 503 no_answer when nobody knows whether it was done."),
	}
}

func writeCoordinatorError(w http.ResponseWriter, err error) {
	status, body := http.StatusInternalServerError, map[string]any{"error": err.Error(), "code": "failed"}
	is := func(s int, code string) { status, body["code"] = s, code }
	var (
		first   villagelink.ErrLeaveFirst
		early   villagelink.ErrTooEarly
		problem villagelink.ErrProblem
	)
	switch {
	case errors.Is(err, context.Canceled):
		return
	case errors.Is(err, context.DeadlineExceeded):
		is(http.StatusServiceUnavailable, "try_again")
		body["error"] = "This takes longer than usual. Look again in a moment."
	case errors.Is(err, villagelink.ErrNotNow), errors.Is(err, villagelink.ErrNothing), errors.Is(err, villagelink.ErrLeaving):
		is(http.StatusConflict, "not_now")
	case errors.As(err, &first):
		is(http.StatusConflict, "leave_first")
	case errors.As(err, &early):
		is(http.StatusConflict, "too_early")
		body["ask_again_at"] = early.At
	case errors.Is(err, villagelink.ErrNoCode):
		is(http.StatusUnprocessableEntity, "code")
	case errors.Is(err, villagelink.ErrNoKnown):
		is(http.StatusUnprocessableEntity, "known")
	case errors.Is(err, villagelink.ErrNotOwn):
		is(http.StatusConflict, "not_own")
	case errors.As(err, &problem):
		is(http.StatusConflict, "refused")
		body["error"] = coordinatorSays(problem.Words)
	case errors.Is(err, villagelink.ErrNoAnswer):
		is(http.StatusServiceUnavailable, "no_answer")
	case errors.Is(err, villagelink.ErrNoPlace):
		is(http.StatusServiceUnavailable, "no_place")
	case errors.Is(err, villagelink.ErrNoAddress):
		is(http.StatusServiceUnavailable, "no_address")
	case errors.Is(err, villagelink.ErrNoID):
		is(http.StatusServiceUnavailable, "no_id")
	case errors.Is(err, villagelink.ErrNotStored):
		is(http.StatusServiceUnavailable, "not_stored")
	case errors.Is(err, villagelink.ErrStopped):
		is(http.StatusServiceUnavailable, "stopping")
	}
	writeCoded(w, status, body)
}

// maxNonce is the most letters of a nonce. The coordinator sends 32.
const maxNonce = 128

// handleCoordinatorCheck proves to the coordinator that this engine is the one that logs in
// there, and that it is at the address which it gave (coordinator/reach.go). It has no login,
// because the coordinator has none here. It says nothing else about the village, and runs no
// command. The proof is of no use for anybody who has not got the hash of the key.
func (s *Server) handleCoordinatorCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	nonce := r.URL.Query().Get("nonce")
	proof, ok := "", false
	if nonce != "" && len(nonce) <= maxNonce {
		proof, ok = s.villageLink.Proof(nonce)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, wire.AddressCheck{Proof: proof})
}
