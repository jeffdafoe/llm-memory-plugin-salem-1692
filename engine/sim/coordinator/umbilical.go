package coordinator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// umbilical.go — the routes under /api for whoever runs the coordinator: what the villages
// and roads are doing, and the changes that the commands make too. The service has them only
// when the deploy switched them on (EnableUmbilical).
//
// A web page and the agents use the same routes, as with the umbilical of a village. Both
// have a session token of llm-memory-api: the page in the cookie that llm-memory-api sets at
// the login, an agent in the header "Authorization: Bearer <token>". llm-memory-api says
// whose token it is, at each request, and any doubt is a no. The links between the villages
// and the commands on the server do not need it.
//
// Whoever gets in here can let another server in to all villages. So a request with the
// cookie must come from the coordinator's own page, and a key is in one answer only: in no
// log, error or history entry.

const (
	// The same as in httpapi/auth.go, which this program must not import (see package
	// villagename).
	sessionCookie = "__Host-llm_session"
	operatorRealm = "salem"
	// The right that the umbilical of a village asks for, as a resource and an action.
	operatorResource = "plugins"
	operatorAction   = "administer"

	verifyWait  = 10 * time.Second
	readWait    = 10 * time.Second // for the database
	confirmWait = 5 * time.Second

	maxBody   = 4 << 10
	maxToken  = 512
	maxAnswer = 1 << 20 // of llm-memory-api
)

// UmbilicalSettings are the addresses that the umbilical needs.
type UmbilicalSettings struct {
	Origin    string // of the coordinator's page, like https://world.example.com
	PublicURL string // where villages connect, for the owner of a new one
	MemoryURL string // of llm-memory-api, as this server reaches it
}

type umbilical struct {
	UmbilicalSettings
	server *Server // for the requests, which it decides itself
	store  *Store
	hub    *hub
	since  time.Time
	asks   *http.Client
}

// EnableUmbilical switches the routes on. It is called before Serve.
func (s *Server) EnableUmbilical(settings UmbilicalSettings) error {
	if address, err := parseAddress(settings.Origin); err != nil || address != settings.Origin {
		return errors.New("the address of the coordinator's page must be like https://world.example.com")
	}
	if settings.MemoryURL == "" {
		return errors.New("the umbilical needs the address of llm-memory-api")
	}
	s.umbilical = &umbilical{
		UmbilicalSettings: settings, server: s, store: s.store, hub: s.hub, since: time.Now(),
		asks: &http.Client{
			Timeout: verifyWait,
			// The token goes to llm-memory-api and nowhere else.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	return nil
}

// route is one route. The list of them is also the answer to GET /api, so that an agent
// finds its way.
type route struct {
	Method  string `json:"method"`
	Path    string `json:"path"`
	Summary string `json:"summary"`
	handler func(http.ResponseWriter, *http.Request, *Store)
}

func (u *umbilical) routes() []route {
	const live = " Answers live: false if it is stored but the service has not confirmed it, so an old key or road may still work."
	const key = " Answers coordinator_key, which nobody can read again, and coordinator_url: key and address for POST /api/village/umbilical/coordinator/join of the village."
	const code = " Body: code (as in /api/requests)." + live
	return append([]route{
		{"GET", "/api", "This list.", u.list},
		{"GET", "/api/overview", "The service (since when it runs, whether it has its database, what waits), each village (connected or not, since when, why it was refused or its roads are shut, its last report, what waits for it, whether it has a valid key, its balance and a warning as in /api/balance), each road (open, or why not, and by_signs: it ends when one of its two signs goes), the wishes (a sign leads there, and there is no road) and the parted pairs (signs do not bring a road back there).", u.overview},
		{"GET", "/api/history", "What was done, by whom, when and from where, commands on the server too. What happened by itself is in /api/events. Up to 100 entries, the newest first. Query: before (optional, an id).", u.history},
		{"GET", "/api/requests", "The villages that ask to join, the oldest first: code (their owner sees the same one, compare it with him), name, address, since, last_seen, known (empty: never seen before; member, back, same_key, revoked) and warning, a sentence to show. A village whose address or state is not good is not in it yet: not_ready is how many of these there are.", u.requests},
		{"POST", "/api/requests/approve", "Let a village in. It connects by itself within a minute." + code, u.decide(true)},
		{"POST", "/api/requests/refuse", "Refuse a village. Its owner reads that, and can ask again with another key." + code, u.decide(false)},
		{"POST", "/api/villages/invite", "Let a village in that has not asked, with a key that its owner gets from you. Body: name, address (like https://village.example.com)." + key + live, u.action(func(ctx context.Context, s *Store, b body) (string, string, error) {
			return s.Invite(ctx, b.Name, b.Address)
		})},
		{"POST", "/api/villages/rekey", "Give a village a new key. The old one ends at once. Body: name." + key + live, u.action(func(ctx context.Context, s *Store, b body) (string, string, error) {
			return s.Rekey(ctx, b.Name)
		})},
		{"POST", "/api/villages/revoke", "End the key of a village. Its roads become impassable. Body: name." + live, u.action(func(ctx context.Context, s *Store, b body) (string, string, error) {
			return withoutKey(s.Revoke(ctx, b.Name))
		})},
		{"POST", "/api/villages/address", "Change the address where a village is played. Body: name, address." + live, u.action(func(ctx context.Context, s *Store, b body) (string, string, error) {
			return withoutKey(s.SetAddress(ctx, b.Name, b.Address))
		})},
		{"POST", "/api/roads/join", "Join two villages by a road, without signs. When both have a sign to each other, the road belongs to the signs and ends with them. Body: a, b (their names)." + live, u.action(func(ctx context.Context, s *Store, b body) (string, string, error) {
			return withoutKey(s.JoinRoad(ctx, b.A, b.B))
		})},
		{"POST", "/api/roads/part", "Take the road between two villages away. Signs do not bring it back, only join does. Body: a, b." + live, u.action(func(ctx context.Context, s *Store, b body) (string, string, error) {
			return withoutKey(s.PartRoad(ctx, b.A, b.B))
		})},
		{"POST", "/api/balance/limits", "How many more coins may come out of a village than went in, in 30 days (/api/balance), before there is a warning, and before its roads are shut. 0 is never. Body: warn, shut (numbers; one that is missing stays as it is)." + live, u.action(func(ctx context.Context, s *Store, b body) (string, string, error) {
			return withoutKey(s.SetCoinLimits(ctx, b.Warn, b.Shut))
		})},
	}, slices.Concat(u.watchRoutes(), u.mapRoutes())...)
}

func withoutKey(stamp string, err error) (string, string, error) { return "", stamp, err }

func (u *umbilical) register(mux *http.ServeMux) {
	for _, r := range u.routes() {
		mux.HandleFunc(r.Method+" "+r.Path, u.guard(r.handler))
	}
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// problem is the answer to all that did not work. A page decides by the word, and may show
// the text.
type problem struct {
	status  int
	Word    string `json:"error"`
	Message string `json:"message"`
}

func (p *problem) send(w http.ResponseWriter) { answer(w, p.status, p) }

var (
	notLoggedIn = &problem{http.StatusUnauthorized, "login", "please log in"}
	notAllowed  = &problem{http.StatusForbidden, "right", "this needs the right plugins/administer of llm-memory"}
	wrongPage   = &problem{http.StatusForbidden, "origin", "the request does not come from the page of the coordinator"}
	noMemory    = &problem{http.StatusServiceUnavailable, "unavailable", "llm-memory-api does not say who this is. The commands on the server work without it"}
	noDatabase  = &problem{http.StatusServiceUnavailable, "unavailable", "the database does not answer"}
	notStored   = &problem{http.StatusServiceUnavailable, "unavailable", "The database did not answer. The change is probably not stored: look at the overview before you try again"}
)

// guard is around every route: it lets only operators in, and gives the handler the store
// as this person, for the history.
func (u *umbilical) guard(next func(http.ResponseWriter, *http.Request, *Store)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		token, p := u.token(r)
		if p != nil {
			p.send(w)
			return
		}
		name, p := u.verify(r.Context(), token)
		if p != nil {
			p.send(w)
			return
		}
		next(w, r, u.store.As(Actor{Name: name, Address: callerAddress(r)}))
	}
}

// token finds the session token of a request. The header goes before the cookie, but a
// request that has the cookie comes from a browser and must come from the right page, also
// when it has the header too.
func (u *umbilical) token(r *http.Request) (string, *problem) {
	token := ""
	if cookies := r.CookiesNamed(sessionCookie); len(cookies) > 0 {
		if !u.fromOwnPage(r) {
			return "", wrongPage
		}
		token = cookies[0].Value
	}
	if header := r.Header.Get("Authorization"); header != "" {
		scheme, rest, _ := strings.Cut(header, " ")
		token = ""
		if strings.EqualFold(scheme, "Bearer") {
			token = strings.TrimSpace(rest)
		}
	}
	// The key of a village opens nothing here. It has another shape than a session token, and
	// is not shown to llm-memory-api.
	if _, err := wire.HashKey(token); err == nil || token == "" || len(token) > maxToken {
		return "", notLoggedIn
	}
	return token, nil
}

// fromOwnPage reports whether the coordinator's own page made the request. The names
// llm-memory.net and village.llm-memory.net are the same "site" for the cookie rule
// SameSite, so that rule does not keep a page there out. Browsers set both headers
// themselves, and a page cannot change them: Origin on every POST, Sec-Fetch-Site on the
// GETs, which have no Origin. The Host header is not asked, because the sender chooses it.
func (u *umbilical) fromOwnPage(r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" || r.Method != http.MethodGet {
		return origin == u.Origin
	}
	return r.Header.Get("Sec-Fetch-Site") == "same-origin"
}

// verify asks llm-memory-api who has this token, and whether that is an operator. It keeps
// no answer, so a right that is taken away ends here at once.
func (u *umbilical) verify(ctx context.Context, token string) (name string, p *problem) {
	fault := func(what any) (string, *problem) {
		log.Printf("coordinator: ask llm-memory-api about a login: %v", what)
		return "", noMemory
	}
	question, _ := json.Marshal(map[string]string{"token": token})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(u.MemoryURL, "/")+"/v1/auth/verify", bytes.NewReader(question))
	if err != nil {
		return fault(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := u.asks.Do(req)
	if err != nil {
		return fault(err)
	}
	defer resp.Body.Close()
	// Another status can have a body that looks like a yes.
	if resp.StatusCode != http.StatusOK {
		return fault(resp.StatusCode)
	}
	var who struct {
		Valid       *bool               `json:"valid"`
		Agent       string              `json:"agent"`
		Realms      []string            `json:"realms"`
		Permissions map[string][]string `json:"permissions"`
	}
	// All of it is read before a word of it counts: what is cut off or has more behind it is
	// no answer.
	text, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	switch {
	case err != nil:
		return fault(err)
	case len(text) > maxAnswer || json.Unmarshal(text, &who) != nil || who.Valid == nil || *who.Valid && who.Agent == "":
		return fault("the answer is not what it should be")
	}
	may := func(resource string) bool {
		return slices.ContainsFunc(who.Permissions[resource], func(action string) bool { return action == operatorAction || action == "*" })
	}
	switch {
	case !*who.Valid:
		return "", notLoggedIn
	case !slices.Contains(who.Realms, operatorRealm) || !may(operatorResource) && !may("*"):
		return "", notAllowed
	}
	return who.Agent, nil
}

// callerAddress is for the history only. nginx sets the header itself, and nothing outside
// the server reaches the service without nginx.
func callerAddress(r *http.Request) string {
	address, err := netip.ParseAddr(r.Header.Get("X-Real-IP"))
	if err != nil {
		return "the server" // a request on the loopback address, without nginx
	}
	return address.String()
}

func (u *umbilical) list(w http.ResponseWriter, _ *http.Request, _ *Store) {
	answer(w, http.StatusOK, map[string]any{"routes": u.routes()})
}

// body is what the requests carry. A field that is missing is empty, and the rules of the
// changes refuse that.
type body struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	A       string `json:"a"`
	B       string `json:"b"`
	Warn    *int64 `json:"warn"`
	Shut    *int64 `json:"shut"`
}

// readBody reads the JSON of a request. T is the shape that it must have.
func readBody[T any](w http.ResponseWriter, r *http.Request) (T, *problem) {
	var b T
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) == nil {
		if _, err := dec.Token(); errors.Is(err, io.EOF) { // nothing behind it
			return b, nil
		}
	}
	return b, &problem{http.StatusBadRequest, "bad_request", "the request is not the JSON that it should be"}
}

// action is a route that changes something, with the function that the command calls too. do
// returns a key, if it makes one, and the stamp of the change.
func (u *umbilical) action(do func(context.Context, *Store, body) (key, stamp string, err error)) func(http.ResponseWriter, *http.Request, *Store) {
	return func(w http.ResponseWriter, r *http.Request, s *Store) {
		b, p := readBody[body](w, r)
		if p != nil {
			p.send(w)
			return
		}
		var key string
		// Confirm waits for the service, which is this program. It does not wait for itself:
		// Store.watch confirms, on a goroutine and a database connection of its own.
		live, err := s.Confirm(r.Context(), confirmWait, func() (stamp string, err error) {
			key, stamp, err = do(r.Context(), s, b)
			return stamp, err
		})
		var no *RefusedError
		switch {
		case errors.As(err, &no):
			(&problem{http.StatusConflict, "refused", no.Error()}).send(w)
			return
		case err != nil:
			log.Printf("coordinator: a change by %s over the umbilical: %v", s.by.Name, err)
			notStored.send(w)
			return
		}
		result := map[string]any{"live": live}
		if key != "" {
			result["coordinator_key"], result["coordinator_url"] = key, u.PublicURL
		}
		answer(w, http.StatusOK, result)
	}
}

func (u *umbilical) requests(w http.ResponseWriter, _ *http.Request, _ *Store) {
	ready, others := u.hub.requestViews()
	answer(w, http.StatusOK, map[string]any{"requests": ready, "not_ready": others})
}

func (u *umbilical) decide(approve bool) func(http.ResponseWriter, *http.Request, *Store) {
	return func(w http.ResponseWriter, r *http.Request, s *Store) {
		b, p := readBody[struct {
			Code string `json:"code"`
		}](w, r)
		if p != nil {
			p.send(w)
			return
		}
		live, err := u.server.decide(r.Context(), b.Code, approve, "", s.by)
		var no *RefusedError
		switch {
		case errors.As(err, &no):
			(&problem{http.StatusConflict, "refused", no.Error()}).send(w)
		case err != nil:
			notStored.send(w)
		default:
			answer(w, http.StatusOK, map[string]any{"live": live})
		}
	}
}

type serviceView struct {
	Since time.Time `json:"since"`
	// Ready is false while it takes no village, because it could not read which keys are valid.
	Ready        bool `json:"ready"`
	Database     bool `json:"database"`
	WaitingBytes int  `json:"waiting_bytes"`
	// Written is when the events and the daily numbers were written last.
	Written time.Time `json:"written,omitzero"`
	// EventsLost is how many were lost since the start, because the database took none.
	EventsLost int `json:"events_lost"`
}

type villageView struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	ID      string `json:"id"` // "" until its first connection
	HasKey  bool   `json:"has_key"`
	// RevokedAt is when the owner ended its connection.
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	Own       bool       `json:"own,omitempty"` // the village on the coordinator's own server
	// SaysAddress is where the village says that it is played, if that is not Address.
	SaysAddress string `json:"says_address,omitempty"`
	State
	// Balance is what travelers carried in and out in 30 days, and Warning says that it is bad.
	Balance Flow   `json:"balance"`
	Warning string `json:"warning,omitempty"`
	// Report is what a connected village said about itself last.
	Report          *wire.Report `json:"report,omitempty"`
	WaitingMessages int          `json:"waiting_messages"`
	WaitingBytes    int          `json:"waiting_bytes"`
}

type roadView struct {
	A    string   `json:"a"`
	B    string   `json:"b"`
	Open bool     `json:"open"`
	Why  []string `json:"why,omitempty"` // it is not open
	// BySigns: the signs of the two villages made it, and it ends when one of them goes.
	BySigns bool `json:"by_signs"`
	// TextsUntil: the full text of its messages is kept until then.
	TextsUntil time.Time `json:"texts_until,omitzero"`
}

// overview is made from memory, so it is what the service works with, and it is there while
// the database is not.
func (u *umbilical) overview(w http.ResponseWriter, r *http.Request, s *Store) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	service := serviceView{Since: u.since, Database: s.pool.Ping(ctx) == nil}
	cancel()
	villages, roads := []villageView{}, []roadView{}
	h := u.hub
	h.mu.Lock()
	h.endTexts(false)
	service.Ready, service.WaitingBytes, service.Written, service.EventsLost = h.ready, h.waiting, h.diary.written.UTC(), h.diary.lost
	balances := h.balances()
	for _, v := range h.villages {
		view := villageView{Balance: balances[v.Row].Flow, Warning: balances[v.Row].Warning, Name: v.Name, Address: v.Address, ID: v.VillageID, HasKey: v.KeyHash != nil, RevokedAt: v.RevokedAt, Own: v.Own, State: v.state()}
		if says, err := parseAddress(v.says); err == nil && says != v.Address {
			view.SaysAddress = says
		}
		if v.link != nil {
			report := v.link.report // a copy, which nobody changes
			view.Report = &report
			for _, q := range v.link.queues {
				view.WaitingMessages += len(q.frames)
				view.WaitingBytes += q.bytes
			}
		}
		villages = append(villages, view)
	}
	for _, r := range h.roads {
		view := roadView{A: r.a.Name, B: r.b.Name, Open: r.session != "", Why: r.why(), BySigns: r.bySigns}
		if h.texts.road == r {
			view.TextsUntil = h.texts.until.UTC()
		}
		roads = append(roads, view)
	}
	wishes, parted := h.wishViews()
	h.mu.Unlock()
	slices.SortFunc(villages, func(a, b villageView) int { return strings.Compare(a.Name, b.Name) })
	slices.SortFunc(roads, func(a, b roadView) int { return strings.Compare(a.A+"\n"+a.B, b.A+"\n"+b.B) })
	answer(w, http.StatusOK, map[string]any{"who": s.by.Name, "service": service, "villages": villages, "roads": roads, "wishes": wishes, "parted": parted})
}

func (u *umbilical) history(w http.ResponseWriter, r *http.Request, s *Store) {
	before := int64(math.MaxInt64)
	if text := r.URL.Query().Get("before"); text != "" {
		var err error
		if before, err = strconv.ParseInt(text, 10, 64); err != nil {
			(&problem{http.StatusBadRequest, "bad_request", "before is not a number"}).send(w)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), readWait)
	defer cancel()
	entries, err := s.History(ctx, before)
	if err != nil {
		log.Printf("coordinator: read the history: %v", err)
		noDatabase.send(w)
		return
	}
	answer(w, http.StatusOK, map[string]any{"history": entries})
}
