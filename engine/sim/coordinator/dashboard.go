package coordinator

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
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
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// dashboard.go — the routes under /api/ for the person who runs the coordinator: a login,
// what the villages and roads are doing, and the changes that the commands make too. The
// service has them only when the deploy switched them on (EnableDashboard).
//
// Whoever gets in here can let another server in to all villages. So:
//
//   - Nothing but the login answers without a session, and a session needs a password and a
//     code from an authenticator app (accounts.go).
//   - What lets somebody in, or sends players somewhere, asks for the password again. A
//     stolen session alone cannot do it. What shuts somebody out does not ask: it is urgent.
//   - Each request is checked for the page that it comes from. The names llm-memory.net and
//     village.llm-memory.net are the same "site" for the cookie rule SameSite, so that rule
//     does not keep a page there out.
//   - A key is in one answer, and in no log, error or history entry.
//
// Sessions are only in memory. After a restart one logs in again, and no backup has any.

const (
	cookieName  = "__Host-salem-coordinator" // browsers take this prefix only with Secure, Path=/ and no Domain
	sessionIdle = time.Hour
	sessionLife = 12 * time.Hour
	maxSessions = 10 // of one account
	maxBody     = 4 << 10

	// Tries for the code, for somebody who knows the password. Nobody else can use them up.
	codeTries     = 5
	codeTryReturn = 5 * time.Minute // one try comes back

	loginWait   = 10 * time.Second // for the database
	confirmWait = 5 * time.Second
)

type dashboard struct {
	store     *Store
	hub       *hub
	origin    string // of its page, like https://world.example.com
	publicURL string // where villages connect
	now       func() time.Time

	// The rest is under mu. It is another lock than the hub's, and nobody holds it while
	// the database is asked, so a login never holds up a message between villages.
	mu       sync.Mutex
	accounts map[string]*account // by name; nil while the service cannot know which are valid
	sessions map[[sha256.Size]byte]*session

	// wrongLogins counts for one line in the log each minute at most.
	wrongLogins    int
	wrongLoginsLog time.Time
}

type account struct {
	AccountRow
	tries    float64 // that are left
	triesNow time.Time
}

type session struct {
	account     *account
	began, used time.Time
}

// EnableDashboard switches the routes on. It is called before Serve. origin is the address
// of the page, and publicURL is what the owner of a village gets with the key.
func (s *Server) EnableDashboard(origin, publicURL string) error {
	address, err := parseAddress(origin)
	if err != nil || address != origin {
		return errors.New("the address of the dashboard must be like https://world.example.com")
	}
	s.dashboard = &dashboard{
		store: s.store, hub: s.hub, origin: origin, publicURL: publicURL, now: time.Now,
		sessions: map[[sha256.Size]byte]*session{},
	}
	return nil
}

func (d *dashboard) routes(mux *http.ServeMux) {
	handle := func(pattern string, h http.HandlerFunc) { mux.HandleFunc(pattern, d.guard(h)) }
	handle("POST /api/login", d.login)
	handle("POST /api/logout", d.logout)
	handle("GET /api/overview", d.withSession(d.overview))
	handle("GET /api/history", d.withSession(d.history))
	handle("POST /api/villages/invite", d.action(true, func(ctx context.Context, s *Store, b body) (string, string, error) {
		return s.Invite(ctx, b.Name, b.Address)
	}))
	handle("POST /api/villages/rekey", d.action(true, func(ctx context.Context, s *Store, b body) (string, string, error) {
		return s.Rekey(ctx, b.Name)
	}))
	handle("POST /api/villages/address", d.action(true, func(ctx context.Context, s *Store, b body) (string, string, error) {
		return withoutKey(s.SetAddress(ctx, b.Name, b.Address))
	}))
	handle("POST /api/villages/revoke", d.action(false, func(ctx context.Context, s *Store, b body) (string, string, error) {
		return withoutKey(s.Revoke(ctx, b.Name))
	}))
	handle("POST /api/roads/join", d.action(true, func(ctx context.Context, s *Store, b body) (string, string, error) {
		return withoutKey(s.JoinRoad(ctx, b.A, b.B))
	}))
	handle("POST /api/roads/part", d.action(false, func(ctx context.Context, s *Store, b body) (string, string, error) {
		return withoutKey(s.PartRoad(ctx, b.A, b.B))
	}))
}

func withoutKey(stamp string, err error) (string, string, error) { return "", stamp, err }

// body is what the requests carry. A field that is missing is empty, and no name, password
// or code is empty.
type body struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	A        string `json:"a"`
	B        string `json:"b"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

func readBody(w http.ResponseWriter, r *http.Request) (body, bool) {
	var b body
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) == nil {
		if _, err := dec.Token(); errors.Is(err, io.EOF) { // nothing behind it
			return b, true
		}
	}
	problem(w, http.StatusBadRequest, "bad_request", "the request is not the JSON that it should be")
	return b, false
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// problem is the answer to all that did not work. The page decides by the first word, and
// may show the text.
func problem(w http.ResponseWriter, status int, word, message string) {
	answer(w, status, map[string]string{"error": word, "message": message})
}

// guard is around every route.
func (d *dashboard) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Strict-Transport-Security", "max-age=31536000")
		if !d.fromOwnPage(r) {
			problem(w, http.StatusForbidden, "origin", "the request does not come from the page of the coordinator")
			return
		}
		next(w, r)
	}
}

// fromOwnPage reports whether the coordinator's own page made the request. Browsers set both
// headers themselves, and a page cannot change them: Origin on every POST, Sec-Fetch-Site on
// everything. The Host header is not asked, because the sender chooses it.
func (d *dashboard) fromOwnPage(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return false
	}
	origin := r.Header.Get("Origin")
	return origin == d.origin || origin == "" && r.Method == http.MethodGet
}

// callerAddress is for the log and the history only. nginx sets the header itself, and
// nothing else reaches the service.
func callerAddress(r *http.Request) string {
	address, err := netip.ParseAddr(r.Header.Get("X-Real-IP"))
	if err != nil {
		return "unknown"
	}
	return address.String()
}

// install takes the accounts from the database, and ends the sessions of those that are gone
// or have a new password.
func (d *dashboard) install(rows []AccountRow) {
	d.mu.Lock()
	defer d.mu.Unlock()
	accounts := map[string]*account{}
	for _, row := range rows {
		old := d.accounts[row.Name]
		if old != nil && old.Row == row.Row && samePassword(old.PasswordHash, row.PasswordHash) {
			accounts[row.Name] = old // with the tries that it has left
			continue
		}
		accounts[row.Name] = &account{AccountRow: row, tries: codeTries, triesNow: d.now()}
	}
	d.accounts = accounts
	for id, s := range d.sessions {
		if accounts[s.account.Name] != s.account {
			delete(d.sessions, id)
		}
	}
}

// fence ends all sessions and takes no login, until the next install.
func (d *dashboard) fence() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.accounts = nil
	clear(d.sessions)
}

// samePassword compares two hashes, in a time that does not depend on where they differ. An
// account without a password has nil, which is the same as nothing.
func samePassword(a, b []byte) bool {
	return len(a) == sha256.Size && subtle.ConstantTimeCompare(a, b) == 1
}

// The one answer to a login that failed. It does not say what was wrong.
const loginRefused = "The name, the password or the code is not right. A code is good once, and after several wrong ones it takes some minutes until the next is looked at."

func (d *dashboard) login(w http.ResponseWriter, r *http.Request) {
	b, ok := readBody(w, r)
	if !ok {
		return
	}
	address := callerAddress(r)
	a, tries, known := d.checkPassword(b)
	switch {
	case !known:
		problem(w, http.StatusServiceUnavailable, "unavailable", "the coordinator is not ready")
		return
	case a == nil:
		problem(w, http.StatusUnauthorized, "login", loginRefused)
		return
	}
	by := Actor{Name: a.Name, account: a.Row, passwordHash: a.PasswordHash, address: address}
	store := d.store.As(by)
	// The context of the request ends when the browser goes away. That is fine here: this
	// gives no new stamp.
	ctx, cancel := context.WithTimeout(r.Context(), loginWait)
	defer cancel()
	err := errCodeUsed
	if step, right := stepOf(a.CodeSecret, b.Code, d.now()); right {
		err = store.useCode(ctx, step)
	}
	switch {
	case errors.Is(err, errCodeUsed):
		// Somebody knows the password. If that is not the owner, this is how the owner
		// learns it.
		log.Printf("coordinator: a login of %s from %s with the right password and a wrong or used code, %d tries left. If that was not you: `admin reset %s`", a.Name, address, tries, a.Name)
		if err := store.recordWrongCode(ctx); err != nil {
			log.Printf("coordinator: write that into the history: %v", err)
		}
		problem(w, http.StatusUnauthorized, "login", loginRefused)
		return
	case err != nil:
		log.Printf("coordinator: the login of %s: %v", a.Name, err)
		problem(w, http.StatusServiceUnavailable, "unavailable", "the database does not answer")
		return
	}
	token := wire.Random(32)
	if !d.open(token, a) {
		problem(w, http.StatusUnauthorized, "login", loginRefused)
		return
	}
	log.Printf("coordinator: %s logged in from %s", a.Name, address)
	http.SetCookie(w, sessionCookie(token, 0))
	answer(w, http.StatusOK, map[string]string{"account": a.Name})
}

func sessionCookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: maxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}
}

// checkPassword returns the account if name and password are right and it has a try for the
// code left, which this takes. known is false while the service does not know the accounts.
// It needs only memory: a stranger never gets as far as the database.
func (d *dashboard) checkPassword(b body) (a *account, triesLeft int, known bool) {
	hash := hashPassword(b.Password)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.accounts == nil {
		return nil, 0, false
	}
	a = d.accounts[b.Name]
	if a == nil || !samePassword(a.PasswordHash, hash) {
		d.wrongLogins++
		if d.now().Sub(d.wrongLoginsLog) >= time.Minute {
			// Not the name: people type a password there by mistake.
			log.Printf("coordinator: refused %d logins to the dashboard", d.wrongLogins)
			d.wrongLogins, d.wrongLoginsLog = 0, d.now()
		}
		return nil, 0, true
	}
	now := d.now()
	a.tries = min(codeTries, a.tries+now.Sub(a.triesNow).Seconds()/codeTryReturn.Seconds())
	a.triesNow = now
	if a.tries < 1 {
		return nil, 0, true
	}
	a.tries--
	return a, int(a.tries), true
}

// open makes a session, unless the account was changed since the login began.
func (d *dashboard) open(token string, a *account) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.accounts[a.Name] != a {
		return false
	}
	a.tries = codeTries
	now := d.now()
	for {
		var oldest [sha256.Size]byte
		count := 0
		for id, s := range d.sessions {
			switch {
			case d.over(s, now):
				delete(d.sessions, id)
			case s.account == a:
				if count == 0 || s.used.Before(d.sessions[oldest].used) {
					oldest = id
				}
				count++
			}
		}
		if count < maxSessions {
			break
		}
		delete(d.sessions, oldest)
	}
	d.sessions[sha256.Sum256([]byte(token))] = &session{account: a, began: now, used: now}
	return true
}

func (d *dashboard) over(s *session, now time.Time) bool {
	return now.Sub(s.used) >= sessionIdle || now.Sub(s.began) >= sessionLife
}

// withSession lets only a request with a session through. It gives the store as the account
// of the session, so the history and Actor.mayAct have the right one.
func (d *dashboard) withSession(next func(http.ResponseWriter, *http.Request, *Store)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		by, ok := d.who(r)
		if !ok {
			problem(w, http.StatusUnauthorized, "session", "please log in")
			return
		}
		next(w, r, d.store.As(by))
	}
}

func (d *dashboard) who(r *http.Request) (Actor, bool) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return Actor{}, false
	}
	id := sha256.Sum256([]byte(cookie.Value))
	d.mu.Lock()
	defer d.mu.Unlock()
	s, now := d.sessions[id], d.now()
	if s == nil {
		return Actor{}, false
	}
	if d.over(s, now) {
		delete(d.sessions, id)
		return Actor{}, false
	}
	s.used = now
	return Actor{Name: s.account.Name, account: s.account.Row, passwordHash: s.account.PasswordHash, address: callerAddress(r)}, true
}

func (d *dashboard) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		d.mu.Lock()
		delete(d.sessions, sha256.Sum256([]byte(cookie.Value)))
		d.mu.Unlock()
	}
	http.SetCookie(w, sessionCookie("", -1)) // takes the cookie away
	answer(w, http.StatusOK, map[string]string{})
}

// action is a route that changes something, with the function that the command calls too. do
// returns a key, if it makes one, and the stamp of the change.
func (d *dashboard) action(asksPassword bool, do func(context.Context, *Store, body) (key, stamp string, err error)) http.HandlerFunc {
	return d.withSession(func(w http.ResponseWriter, r *http.Request, s *Store) {
		b, ok := readBody(w, r)
		if !ok {
			return
		}
		if asksPassword && !samePassword(s.by.passwordHash, hashPassword(b.Password)) {
			problem(w, http.StatusForbidden, "password", "the password is not right")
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
			problem(w, http.StatusConflict, "refused", no.Error())
			return
		case errors.Is(err, errAccountGone):
			problem(w, http.StatusUnauthorized, "session", "please log in")
			return
		case err != nil:
			log.Printf("coordinator: a change by %s on the dashboard: %v", s.by.Name, err)
			problem(w, http.StatusServiceUnavailable, "unavailable", "The database did not answer. The change is probably not stored: look at the villages and roads before you try again.")
			return
		}
		result := map[string]any{"live": live} // false: stored, but an old key or road may still work
		if key != "" {
			result["coordinator_key"], result["coordinator_url"] = key, d.publicURL
		}
		answer(w, http.StatusOK, result)
	})
}

type villageView struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	ID      string `json:"id"` // "" until its first connection
	HasKey  bool   `json:"has_key"`
	State
}

type roadView struct {
	A    string `json:"a"`
	B    string `json:"b"`
	Open bool   `json:"open"`
}

// overview is made from memory, so it is what the service works with, and it is there while
// the database is not.
func (d *dashboard) overview(w http.ResponseWriter, _ *http.Request, s *Store) {
	villages, roads := []villageView{}, []roadView{}
	h := d.hub
	h.mu.Lock()
	ready := h.ready
	for _, v := range h.villages {
		villages = append(villages, villageView{v.Name, v.Address, v.VillageID, v.KeyHash != nil, v.state()})
	}
	for _, r := range h.roads {
		roads = append(roads, roadView{r.a.Name, r.b.Name, r.session != ""})
	}
	h.mu.Unlock()
	slices.SortFunc(villages, func(a, b villageView) int { return strings.Compare(a.Name, b.Name) })
	slices.SortFunc(roads, func(a, b roadView) int { return strings.Compare(a.A+"\n"+a.B, b.A+"\n"+b.B) })
	answer(w, http.StatusOK, map[string]any{"account": s.by.Name, "ready": ready, "villages": villages, "roads": roads})
}

func (d *dashboard) history(w http.ResponseWriter, r *http.Request, s *Store) {
	before := int64(math.MaxInt64)
	if text := r.URL.Query().Get("before"); text != "" {
		var err error
		if before, err = strconv.ParseInt(text, 10, 64); err != nil {
			problem(w, http.StatusBadRequest, "bad_request", "before is not a number")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), loginWait)
	defer cancel()
	entries, err := s.History(ctx, before)
	if err != nil {
		log.Printf("coordinator: read the history: %v", err)
		problem(w, http.StatusServiceUnavailable, "unavailable", "the database does not answer")
		return
	}
	answer(w, http.StatusOK, map[string]any{"history": entries})
}
