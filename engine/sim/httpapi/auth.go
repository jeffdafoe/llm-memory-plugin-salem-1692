package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// auth.go — authentication for the client read surface. Every read (REST + the
// WS /events stream) requires a valid llm-memory session token whose principal
// belongs to the "salem" realm. Ported from v1's engine/auth.go; the realm
// check is the authorization gate (a valid token from another realm is
// rejected), and a result cache keeps a page-load fan-out of authed
// reads from hammering the verify backend (v1 had no cache and 503'd under load).

// AuthUser is the authenticated principal, stored in the request context for
// handlers / future write-route role gating.
type AuthUser struct {
	Username    string
	Realms      []string
	SessionKind string // "web" (admin login) | "api" (agent login)
	// Permissions is the principal's admin-permission map from llm-memory
	// ({resource: [actions]}), surfaced by /v1/auth/verify. Used by
	// requireOperator to gate the umbilical on plugins/administer. Nil/empty
	// for principals with no admin permissions (the common case).
	Permissions map[string][]string
}

// VerifyResult is the outcome of token verification. Reason is set when Valid
// is false, so callers map to the right status:
//
//	missing → 401 (no token)   invalid → 401 (bad/expired)
//	realm   → 403 (valid token, not a salem member)
//	service → 503 (verify backend unreachable/erroring)
//
// guestAuth has two more, "guest_over" and "held" (guest_login.go).
type VerifyResult struct {
	Valid  bool
	Reason string
	User   *AuthUser
	// Gone is with "guest_over": where this guest is now, or nil when nobody knows it any more.
	Gone *sim.GuestGone
}

// Authenticator verifies a session token. The production impl
// (*TokenVerifier) calls llm-memory-api; tests inject a fake.
type Authenticator interface {
	Verify(token string) VerifyResult
}

const (
	// authRealm is the realm a token's principal must belong to.
	authRealm = "salem"
	// defaultAuthCacheTTL caps how long a positive verification is reused. A
	// fan-out of authed reads sharing one token hits the backend once per TTL,
	// not once per request. A revoked token lingers at most this long for
	// reads — 30s keeps revocation latency low (there is no active revocation
	// signal) while still collapsing a page-load fan-out to one verify.
	defaultAuthCacheTTL = 30 * time.Second
	// maxRefusedTokens bounds the memory refused tokens take: anyone can send
	// any number of them.
	maxRefusedTokens = 4096
	// maxValidTokens bounds the memory valid tokens take (LLM-1311). An entry
	// leaves only when its token is looked up again after it expires, so the
	// tokens of players who went away would otherwise stay until a restart.
	maxValidTokens = 4096
	// authVerifyTimeout bounds a single verify call. v1 needed a high ceiling
	// because /v1/auth/verify queues under parallel load; the cache makes the
	// slow path rare, but keep headroom for a cold-cache fan-out.
	authVerifyTimeout = 15 * time.Second
)

// TokenVerifier verifies session tokens against llm-memory-api's
// /v1/auth/verify and caches the answers for ttl. Safe for concurrent use.
type TokenVerifier struct {
	verifyURL string
	client    *http.Client
	ttl       time.Duration

	// asking joins simultaneous questions about one token into one request.
	asking singleflight.Group

	mu      sync.Mutex
	cache   map[string]cachedVerify
	refused map[tokenHash]refusedVerify
	// lastSweep is when store last went through the whole full cache to
	// remove expired entries (LLM-1311). Zero until the first sweep.
	lastSweep time.Time
}

// tokenHash stands for a refused token: a fixed size, however long the token.
type tokenHash [sha256.Size]byte

type refusedVerify struct {
	reason    string // "invalid" or "realm"
	expiresAt time.Time
}

type cachedVerify struct {
	user      *AuthUser
	expiresAt time.Time
}

// NewTokenVerifier builds a verifier hitting {llmMemoryURL}/v1/auth/verify.
// ttl <= 0 uses defaultAuthCacheTTL.
func NewTokenVerifier(llmMemoryURL string, ttl time.Duration) *TokenVerifier {
	if ttl <= 0 {
		ttl = defaultAuthCacheTTL
	}
	return &TokenVerifier{
		verifyURL: strings.TrimRight(llmMemoryURL, "/") + "/v1/auth/verify",
		client:    &http.Client{Timeout: authVerifyTimeout},
		ttl:       ttl,
		cache:     make(map[string]cachedVerify),
		refused:   make(map[tokenHash]refusedVerify),
	}
}

// Verify resolves a token: cached answer → POST /v1/auth/verify → salem-realm
// gate. A refusal is cached too, so one bad token sent over and over costs
// llm-memory one request per ttl (LLM-1155). A token that was just issued works
// at once: it is a new random string, so no refusal can be held for it. A
// "service" failure is never cached; it says nothing about the token.
func (v *TokenVerifier) Verify(token string) VerifyResult {
	if token == "" {
		return VerifyResult{Reason: "missing"}
	}
	if res, ok := v.cached(token); ok {
		return res
	}
	// Do runs ask once for all callers that arrive with this token while the
	// answer is on its way, and gives each of them the same result.
	out, _, _ := v.asking.Do(token, func() (any, error) {
		// An earlier question may have ended between the look above and here.
		if res, ok := v.cached(token); ok {
			return res, nil
		}
		res := v.ask(token)
		v.store(token, res)
		return res, nil
	})
	res := out.(VerifyResult)
	res.User = cloneAuthUser(res.User) // each caller owns its copy
	return res
}

// ask is the uncached check against llm-memory.
func (v *TokenVerifier) ask(token string) VerifyResult {
	body, err := json.Marshal(map[string]string{"token": token})
	if err != nil {
		return VerifyResult{Reason: "service"}
	}
	resp, err := v.client.Post(v.verifyURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return VerifyResult{Reason: "service"}
	}
	defer resp.Body.Close()

	// Require a 2xx before decoding. A non-2xx (proxy error, misrouted
	// endpoint, backend 500) can still carry a JSON body that happens to match
	// the success shape — decoding it unconditionally would be fail-OPEN. Treat
	// any non-2xx as a service error (fail closed).
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return VerifyResult{Reason: "service"}
	}

	var out struct {
		Valid       bool                `json:"valid"`
		Agent       string              `json:"agent"`
		Realms      []string            `json:"realms"`
		SessionKind string              `json:"session_kind"`
		Permissions map[string][]string `json:"permissions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return VerifyResult{Reason: "service"}
	}
	if !out.Valid {
		return VerifyResult{Reason: "invalid"}
	}
	// "jeff@salem" is a player of another village, who comes in by a door code and never with
	// a session of llm-memory (LLM-1552). No account can have such a name; if one ever did, it
	// would act as that guest.
	if sim.IsGuestLogin(out.Agent) {
		return VerifyResult{Reason: "invalid"}
	}
	if !containsRealm(out.Realms, authRealm) {
		return VerifyResult{Reason: "realm"}
	}

	user := &AuthUser{Username: out.Agent, Realms: out.Realms, SessionKind: out.SessionKind, Permissions: out.Permissions}
	return VerifyResult{Valid: true, User: user}
}

// cached returns the answer held for token, good or bad, and drops it when it is
// too old (lazy expiry).
func (v *TokenVerifier) cached(token string) (VerifyResult, bool) {
	now := time.Now()
	v.mu.Lock()
	defer v.mu.Unlock()
	if e, ok := v.cache[token]; ok {
		if !now.After(e.expiresAt) {
			// Clone on the way out so a caller (a handler reading it from the
			// request context) can't mutate the cached identity and corrupt it
			// for every other request sharing this token.
			return VerifyResult{Valid: true, User: cloneAuthUser(e.user)}, true
		}
		delete(v.cache, token)
	}
	hash := tokenHash(sha256.Sum256([]byte(token)))
	if e, ok := v.refused[hash]; ok {
		if !now.After(e.expiresAt) {
			return VerifyResult{Reason: e.reason}, true
		}
		delete(v.refused, hash)
	}
	return VerifyResult{}, false
}

func (v *TokenVerifier) store(token string, res VerifyResult) {
	expiresAt := time.Now().Add(v.ttl)
	v.mu.Lock()
	defer v.mu.Unlock()
	switch {
	case res.Valid:
		// When full, first remove the entries that have expired: they are of
		// no more use. This sweep goes through the whole cache while it holds
		// the lock, so it runs at most once per ttl, and only when a new token
		// comes into a full cache. An expired entry can stay until then, but
		// the size limit bounds how many entries stay. Between sweeps, and
		// when every entry is still
		// live, any one entry makes room (a Go map ranges in random order).
		// It costs at most one more request for the token it belonged to. A
		// token that is already in the cache only gets a new expiry, so it
		// needs no room.
		if _, held := v.cache[token]; !held && len(v.cache) >= maxValidTokens {
			now := time.Now()
			if now.Sub(v.lastSweep) >= v.ttl {
				v.lastSweep = now
				for key, entry := range v.cache {
					if now.After(entry.expiresAt) {
						delete(v.cache, key)
					}
				}
			}
			if len(v.cache) >= maxValidTokens {
				for key := range v.cache {
					delete(v.cache, key)
					break
				}
			}
		}
		// Clone on the way in so the cache owns an isolated copy, independent of
		// the AuthUser handed back to this request's caller.
		v.cache[token] = cachedVerify{user: cloneAuthUser(res.User), expiresAt: expiresAt}
	case res.Reason == "invalid" || res.Reason == "realm":
		// When full, any one entry makes room (a Go map ranges in random order).
		// It costs at most one more request for the token it belonged to.
		if len(v.refused) >= maxRefusedTokens {
			for hash := range v.refused {
				delete(v.refused, hash)
				break
			}
		}
		v.refused[tokenHash(sha256.Sum256([]byte(token)))] = refusedVerify{reason: res.Reason, expiresAt: expiresAt}
	}
}

// cloneAuthUser deep-copies an AuthUser (including its Realms slice) so a cached
// principal and a returned principal never share mutable state.
func cloneAuthUser(u *AuthUser) *AuthUser {
	if u == nil {
		return nil
	}
	c := *u
	c.Realms = append([]string(nil), u.Realms...)
	if u.Permissions != nil {
		c.Permissions = make(map[string][]string, len(u.Permissions))
		for k, v := range u.Permissions {
			c.Permissions[k] = append([]string(nil), v...)
		}
	}
	return &c
}

func containsRealm(realms []string, want string) bool {
	for _, r := range realms {
		if r == want {
			return true
		}
	}
	return false
}

// ctxKey is the private context-key type for the authenticated user.
type ctxKey int

const userCtxKey ctxKey = 0

// userFromContext returns the authenticated user a requireAuth-wrapped handler
// was reached with, or nil. (Reads ignore it today; write routes will gate on
// role.)
func userFromContext(ctx context.Context) *AuthUser {
	u, _ := ctx.Value(userCtxKey).(*AuthUser)
	return u
}

// requireAuth wraps a REST handler, requiring a valid salem-realm session token
// (see sessionToken).
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res := s.auth.Verify(s.tokenOf(r))
		if res.Gone != nil {
			s.writeGuestGone(w, *res.Gone)
			return
		}
		if !res.Valid {
			writeAuthError(w, res.Reason)
			return
		}
		// All tabs of a browser share the cookie. A tab that still shows the
		// player who was logged in before must not act as the new one.
		if player := r.Header.Get(playerHeader); player != "" && player != res.User.Username {
			writeAuthError(w, "invalid")
			return
		}
		s.forGuest(w, r.WithContext(context.WithValue(r.Context(), userCtxKey, res.User)), res.User.Username, next)
	}
}

// Operator gate — the umbilical debug/control surface authorizes on the
// llm-memory "plugins/administer" admin-permission, NOT salem-realm membership
// (every player is salem-realm) and NOT an in-world admin actor (the operators
// — work/home — have no salem actor row). The capability is identity-level and
// out-of-world, which is the whole point.
const (
	permResourcePlugins  = "plugins"
	permActionAdminister = "administer"
	permWildcard         = "*"
)

// actionRank mirrors llm-memory's admin-permissions hierarchy (read < write <
// delete): a higher grant satisfies a lower required action. Non-hierarchical
// actions (e.g. "administer") aren't ranked and match only exactly or via "*".
var actionRank = map[string]int{"read": 1, "write": 2, "delete": 3}

// hasPermission reports whether the principal holds (resource, action),
// mirroring llm-memory's admin-permissions.hasPermission semantics: a "*"
// action on the resource (or on the "*" resource) grants anything; a ranked
// grant >= the required rank grants it; otherwise an exact action match.
// nil user / nil map → false (fail closed).
func hasPermission(u *AuthUser, resource, action string) bool {
	if u == nil {
		return false
	}
	required := actionRank[action]
	match := func(actions []string) bool {
		for _, a := range actions {
			if a == permWildcard {
				return true
			}
			if required != 0 && actionRank[a] >= required {
				return true
			}
			if a == action {
				return true
			}
		}
		return false
	}
	// The resource's own grants, plus any "*"-resource (cross-resource) grants —
	// the latter covers the */* superadmin (a "*" action under the "*" resource).
	return match(u.Permissions[resource]) || match(u.Permissions[permWildcard])
}

// requireOperator wraps a handler in requireAuth (valid salem-realm token) PLUS
// the plugins/administer capability check. Everything in the umbilical route
// group is wrapped in this. Fails closed to 403 for an authenticated principal
// lacking the capability.
func (s *Server) requireOperator(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		user := userFromContext(r.Context())
		if !hasPermission(user, permResourcePlugins, permActionAdminister) {
			writeError(w, http.StatusForbidden, "operator permission required (plugins/administer)")
			return
		}
		next(w, r)
	})
}

// playerHeader is the login name of the player a game page shows.
const playerHeader = "X-Village-Player"

// sessionCookie is set by llm-memory's login, which the village site forwards
// (LLM-1136). Page scripts cannot read it.
const sessionCookie = "__Host-llm_session"

// sessionToken is the request's session token: from an Authorization: Bearer
// header, or from a browser's cookie when there is no such header. Tolerant of
// surrounding whitespace and a case-insensitive scheme ("Bearer"/"bearer"); a
// header with no token after the scheme yields "" (→ the missing-token path).
func sessionToken(r *http.Request) string {
	if header := strings.TrimSpace(r.Header.Get("Authorization")); header != "" {
		typ, tok, ok := strings.Cut(header, " ")
		if !ok || !strings.EqualFold(typ, "Bearer") {
			return ""
		}
		return strings.TrimSpace(tok)
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil || !fromOwnPage(r) {
		return ""
	}
	return c.Value
}

// fromOwnPage reports whether a page of this same site made the request. The
// browser also attaches the cookie to requests from a page on llm-memory.net,
// which is the same site to SameSite. Browsers set both headers themselves, and
// a page cannot change them: Origin on every POST and WebSocket, Sec-Fetch-Site
// on the GETs, which have no Origin.
func fromOwnPage(r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		scheme := r.Header.Get("X-Forwarded-Proto") // from nginx, which ends the TLS
		if scheme == "" {
			scheme = "http"
		}
		return origin == scheme+"://"+r.Host
	}
	return r.Header.Get("Sec-Fetch-Site") == "same-origin"
}

// writeAuthError maps a VerifyResult.Reason to an HTTP error response.
func writeAuthError(w http.ResponseWriter, reason string) {
	status := http.StatusUnauthorized
	msg := "invalid or expired session token"
	switch reason {
	case "guest_over": // guest_login.go
		setGuestCookie(w, "")
		writeCoded(w, status, map[string]any{"error": "your visit here is over", "code": reason})
		return
	case "held":
		writeCoded(w, http.StatusForbidden, map[string]any{"error": "there is thick fog around you, and you can do nothing until it lifts", "code": reason})
		return
	case "missing":
		msg = "missing session token"
	case "realm":
		status, msg = http.StatusForbidden, "access denied: not a member of the salem realm"
	case "service":
		status, msg = http.StatusServiceUnavailable, "auth service unavailable"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
