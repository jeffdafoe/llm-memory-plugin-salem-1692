package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1155: calls the engine refuses must cost little.

func send(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// tokenBackend answers /v1/auth/verify per token, and counts the questions.
type tokenBackend struct {
	mu     sync.Mutex
	realms map[string][]string // an issued token → its realms
	asked  int32
	wait   chan struct{} // when set, an answer waits for it
}

func (b *tokenBackend) issue(token string, realms ...string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.realms[token] = realms
}

func newTokenBackend(t *testing.T) (*tokenBackend, *httptest.Server) {
	t.Helper()
	b := &tokenBackend{realms: map[string][]string{}}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&b.asked, 1)
		if b.wait != nil {
			<-b.wait
		}
		var in struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		b.mu.Lock()
		realms, issued := b.realms[in.Token]
		b.mu.Unlock()
		_ = json.NewEncoder(w).Encode(verifyResp(issued, realms, "web"))
	}))
	t.Cleanup(ts.Close)
	return b, ts
}

func TestTokenVerifier_RefusalIsCached(t *testing.T) {
	for _, tc := range []struct{ reason, token string }{{"invalid", "bad"}, {"realm", "elsewhere"}} {
		b, ts := newTokenBackend(t)
		b.issue("elsewhere", "other")
		v := NewTokenVerifier(ts.URL, time.Minute)
		for i := 0; i < 5; i++ {
			if res := v.Verify(tc.token); res.Valid || res.Reason != tc.reason || res.User != nil {
				t.Fatalf("call %d: %+v, want reason %s", i, res, tc.reason)
			}
		}
		if got := atomic.LoadInt32(&b.asked); got != 1 {
			t.Errorf("%s: 5 calls asked llm-memory %d times, want 1", tc.reason, got)
		}
		// A login in the middle of all this works at once.
		b.issue("fresh", "salem")
		if res := v.Verify("fresh"); !res.Valid {
			t.Errorf("a newly issued token was refused: %+v", res)
		}
	}
}

// A refusal is held for the ttl only: an account let into the realm gets in
// with the token it has.
func TestTokenVerifier_RefusalExpires(t *testing.T) {
	b, ts := newTokenBackend(t)
	b.issue("tok", "other")
	v := NewTokenVerifier(ts.URL, 20*time.Millisecond)
	if res := v.Verify("tok"); res.Reason != "realm" {
		t.Fatalf("got %+v, want realm", res)
	}
	b.issue("tok", "salem")
	time.Sleep(40 * time.Millisecond)
	if res := v.Verify("tok"); !res.Valid {
		t.Errorf("after the ttl: %+v, want valid", res)
	}
}

// An outage of llm-memory is not held against the token.
func TestTokenVerifier_ServiceFailureNotCached(t *testing.T) {
	var down atomic.Bool
	down.Store(true)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if down.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(verifyResp(true, []string{"salem"}, "web"))
	}))
	t.Cleanup(ts.Close)
	v := NewTokenVerifier(ts.URL, time.Minute)
	if res := v.Verify("tok"); res.Reason != "service" {
		t.Fatalf("got %+v, want service", res)
	}
	down.Store(false)
	if res := v.Verify("tok"); !res.Valid {
		t.Errorf("after the outage: %+v, want valid", res)
	}
}

func TestTokenVerifier_ManyBadTokensStayBounded(t *testing.T) {
	v := NewTokenVerifier("http://unused.invalid", time.Minute)
	v.store("good", VerifyResult{Valid: true, User: &AuthUser{Username: "op"}})
	for i := 0; i < 3*maxRefusedTokens; i++ {
		v.store(fmt.Sprintf("bad-%d", i), VerifyResult{Reason: "invalid"})
		if len(v.refused) > maxRefusedTokens {
			t.Fatalf("holding %d refused tokens, the limit is %d", len(v.refused), maxRefusedTokens)
		}
	}
	if res, ok := v.cached("good"); !ok || !res.Valid {
		t.Error("bad tokens pushed out a good one")
	}
}

// LLM-1311: the cache of valid tokens has a size limit too, and the newest
// token is always kept.
func TestTokenVerifier_ManyGoodTokensStayBounded(t *testing.T) {
	v := NewTokenVerifier("http://unused.invalid", time.Minute)
	for i := 0; i < 3*maxValidTokens; i++ {
		token := fmt.Sprintf("good-%d", i)
		v.store(token, VerifyResult{Valid: true, User: &AuthUser{Username: "player"}})
		if len(v.cache) > maxValidTokens {
			t.Fatalf("holding %d valid tokens, the limit is %d", len(v.cache), maxValidTokens)
		}
		if _, ok := v.cache[token]; !ok {
			t.Fatalf("the token just stored (%s) is not in the cache", token)
		}
	}
}

// LLM-1311: when the cache of valid tokens is full, the expired entries go
// first, and no live token is pushed out while an expired one is still there.
func TestTokenVerifier_FullCacheDropsExpiredFirst(t *testing.T) {
	v := NewTokenVerifier("http://unused.invalid", time.Minute)
	past := time.Now().Add(-time.Second)
	// Fill the cache: one live token, the rest expired.
	v.store("live", VerifyResult{Valid: true, User: &AuthUser{Username: "op"}})
	for i := 1; i < maxValidTokens; i++ {
		v.cache[fmt.Sprintf("old-%d", i)] = cachedVerify{user: &AuthUser{Username: "gone"}, expiresAt: past}
	}
	if len(v.cache) != maxValidTokens {
		t.Fatalf("set-up: holding %d tokens, want %d", len(v.cache), maxValidTokens)
	}

	v.store("new", VerifyResult{Valid: true, User: &AuthUser{Username: "player"}})

	if len(v.cache) != 2 {
		t.Errorf("holding %d tokens after the sweep, want 2 (live and new)", len(v.cache))
	}
	for _, token := range []string{"live", "new"} {
		if res, ok := v.cached(token); !ok || !res.Valid {
			t.Errorf("%s was pushed out, but expired entries were there to remove", token)
		}
	}
}

// LLM-1311: the full sweep runs at most once per ttl, so a full cache of live
// tokens does not cost a sweep of the whole cache on every new token. Between
// sweeps, a new token pushes out one entry only.
func TestTokenVerifier_FullCacheSweepsOncePerTTL(t *testing.T) {
	v := NewTokenVerifier("http://unused.invalid", time.Minute)
	for i := 0; i < maxValidTokens; i++ {
		v.store(fmt.Sprintf("good-%d", i), VerifyResult{Valid: true, User: &AuthUser{Username: "player"}})
	}
	// The cache is full of live tokens: this store sweeps, finds nothing, and
	// pushes out one entry.
	v.store("first", VerifyResult{Valid: true, User: &AuthUser{Username: "player"}})
	if v.lastSweep.IsZero() {
		t.Fatal("a store into a full cache did not sweep")
	}
	sweptAt := v.lastSweep

	// Now every entry expires. The next store is within the same ttl, so it
	// must not sweep again: it pushes out one entry and the cache stays full.
	past := time.Now().Add(-time.Second)
	for key, entry := range v.cache {
		entry.expiresAt = past
		v.cache[key] = entry
	}
	v.store("second", VerifyResult{Valid: true, User: &AuthUser{Username: "player"}})
	if !v.lastSweep.Equal(sweptAt) {
		t.Error("a second sweep ran within one ttl")
	}
	if len(v.cache) != maxValidTokens {
		t.Errorf("holding %d tokens, want %d (one pushed out, no sweep)", len(v.cache), maxValidTokens)
	}

	// After one ttl, the next store sweeps again and removes every expired entry.
	v.lastSweep = time.Now().Add(-time.Minute)
	v.store("third", VerifyResult{Valid: true, User: &AuthUser{Username: "player"}})
	if len(v.cache) != 2 {
		t.Errorf("holding %d tokens after a sweep of expired entries, want 2 (second and third)", len(v.cache))
	}
}

// LLM-1311: storing a token that is already in a full cache only renews it. No
// other token is pushed out.
func TestTokenVerifier_FullCacheRenewKeepsOthers(t *testing.T) {
	v := NewTokenVerifier("http://unused.invalid", time.Minute)
	for i := 0; i < maxValidTokens; i++ {
		v.store(fmt.Sprintf("good-%d", i), VerifyResult{Valid: true, User: &AuthUser{Username: "player"}})
	}
	v.store("good-0", VerifyResult{Valid: true, User: &AuthUser{Username: "player"}})
	if len(v.cache) != maxValidTokens {
		t.Errorf("holding %d tokens after a renewal, want %d", len(v.cache), maxValidTokens)
	}
}

// Calls that arrive together with one token ask once, and none of them shares
// its user with another.
func TestTokenVerifier_SimultaneousCallsAskOnce(t *testing.T) {
	b, ts := newTokenBackend(t)
	b.issue("tok", "salem")
	b.wait = make(chan struct{})
	v := NewTokenVerifier(ts.URL, time.Minute)

	const callers = 20
	results := make([]VerifyResult, callers)
	var started, done sync.WaitGroup
	for i := range results {
		started.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			started.Done()
			results[i] = v.Verify("tok")
		}()
	}
	started.Wait()
	time.Sleep(50 * time.Millisecond) // let them all reach the question
	close(b.wait)
	done.Wait()

	for i, res := range results {
		if !res.Valid {
			t.Fatalf("caller %d: %+v", i, res)
		}
		if res.User.Realms[0] != "salem" {
			t.Fatalf("caller %d shares its user with another caller", i)
		}
		res.User.Realms[0] = "changed by one caller"
	}
	if res := v.Verify("tok"); !res.Valid || res.User.Realms[0] != "salem" {
		t.Errorf("a caller changed the cached user: %+v", res.User)
	}
	if got := atomic.LoadInt32(&b.asked); got != 1 {
		t.Errorf("%d simultaneous calls asked llm-memory %d times, want 1", callers, got)
	}
}

// A player without admin rights is turned away before any world command, so the
// world is not republished. An admin is not affected, however often they call.
func TestRequireAdmin_RefusalRunsNoCommand(t *testing.T) {
	w := seededWorld(t)
	h := NewServer(w, okAuth{}).Handler() // okAuth is the login "tester"
	setAdmin := func(admin bool) {
		t.Helper()
		if _, err := w.Send(sim.Command{Fn: func(wd *sim.World) (any, error) {
			wd.Actors["tester-pc"] = &sim.Actor{ID: "tester-pc", DisplayName: "Tester", Kind: sim.KindPC, LoginUsername: "tester", IsAdmin: admin}
			return nil, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}

	before := w.Published()
	if rec := send(t, h, http.MethodGet, "/api/village/config", ""); rec.Code != http.StatusForbidden {
		t.Errorf("login without an actor = %d, want 403", rec.Code)
	}
	if w.Published() != before {
		t.Error("a refused call from a login without an actor republished the world")
	}

	setAdmin(false)
	before = w.Published()
	routes := []struct{ method, path, body string }{
		{http.MethodPost, "/api/village/admin/phase", `{"phase":"night"}`},
		{http.MethodPost, "/api/village/admin/object/delete", `{"id":"x"}`},
		{http.MethodPost, "/api/village/admin/npc/create", `{"sprite_id":"sprite-1"}`},
		{http.MethodPatch, "/api/assets/a/door", `{"x":1,"y":1}`},
		{http.MethodGet, "/api/village/config", ""},
		{http.MethodGet, "/api/village/items/catalog", ""},
	}
	for _, rt := range routes {
		if rec := send(t, h, rt.method, rt.path, rt.body); rec.Code != http.StatusForbidden {
			t.Errorf("%s as a player = %d, want 403", rt.path, rec.Code)
		}
	}
	if w.Published() != before {
		t.Error("a refused admin call republished the world")
	}

	setAdmin(true)
	for i := 0; i < pcActionRateMax+50; i++ {
		if rec := send(t, h, http.MethodGet, "/api/village/config", ""); rec.Code != http.StatusOK {
			t.Fatalf("admin call %d = %d, want 200; body=%s", i, rec.Code, rec.Body.String())
		}
	}
}
