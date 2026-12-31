package httpapi

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestVillageSiteSecurityHeaders checks that each answer of the village site
// carries the security headers (LLM-1453). In nginx, a location with an
// add_header of its own drops all the inherited ones, so each such location must
// repeat them. The paths below reach every location that sends an answer itself.
func TestVillageSiteSecurityHeaders(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer upstream.Close()
	site := startVillageSite(t, strings.TrimPrefix(upstream.URL, "http://"))

	const policy = "Content-Security-Policy"
	for path, isPage := range map[string]bool{
		"/":                   true,
		"/index.html":         true,
		"/a/page/of/the/game": true,
		"/index.js":           false,
		"/index.wasm":         false,
		"/subgames/night-watch.0123456789abcdef.pck": false,
		"/tilesets/none.png":                         false,
		"/privacy":                                   false, // the engine adds its own
		"/llm/none":                                  false,
		"/llm/admin/login":                           false,
		"/api/village/world":                         false,
		"/api/village/events":                        false,
		"/api/village/umbilical/any":                 false,
	} {
		resp, err := http.Get(site + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		for name, want := range map[string]string{
			"Strict-Transport-Security": "max-age=86400; includeSubDomains",
			"Referrer-Policy":           "strict-origin-when-cross-origin",
			"X-Frame-Options":           "SAMEORIGIN",
			"X-Content-Type-Options":    "nosniff",
		} {
			if got := resp.Header.Values(name); len(got) != 1 || got[0] != want {
				t.Errorf("%s: %s = %q, want one %q", path, name, got, want)
			}
		}
		if hasPolicy := resp.Header.Get(policy) != ""; hasPolicy != isPage {
			t.Errorf("%s: has a %s = %v, want %v", path, policy, hasPolicy, isPage)
		}
		// The policy must be the real one, not the report-only one that stops
		// nothing (LLM-1457), and must let the game open its live connection.
		if got := resp.Header.Get(policy + "-Report-Only"); got != "" {
			t.Errorf("%s: has a report-only policy %q, want none", path, got)
		}
		if isPage {
			// Whole directives, so that one more allowed site in them fails too.
			for _, want := range []string{"connect-src 'self' wss://village.test", "frame-ancestors 'self'"} {
				if got := resp.Header.Get(policy); !slices.Contains(strings.Split(got, "; "), want) {
					t.Errorf("%s: %s = %q, want %q in it", path, policy, got, want)
				}
			}
		}
	}
}

// TestVillageSiteSubgameCaching checks that a browser keeps the file of a big
// subgame for good (LLM-1674), because the hash of its content is in its name,
// but never the answer that there is no such file. The main file is asked for
// again on each load.
func TestVillageSiteSubgameCaching(t *testing.T) {
	site := startVillageSite(t, "127.0.0.1:1")
	for path, want := range map[string]struct {
		status int
		cache  string
	}{
		"/subgames/night-watch.0123456789abcdef.pck": {http.StatusOK, "public, max-age=31536000, immutable"},
		"/subgames/night-watch.fedcba9876543210.pck": {http.StatusNotFound, "no-store"},
		"/index.pck": {http.StatusNotFound, "no-cache, must-revalidate"},
	} {
		resp, err := http.Get(site + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Cache-Control"); resp.StatusCode != want.status || got != want.cache {
			t.Errorf("%s = %d with Cache-Control %q, want %d with %q", path, resp.StatusCode, got, want.status, want.cache)
		}
	}
}

// TestVillageSiteConnectionLimit checks that one address can have 100 requests
// in progress and no more (LLM-1453). A live connection of the game is a request
// that stays in progress, and the stub holds each one open in the same way.
func TestVillageSiteConnectionLimit(t *testing.T) {
	const limit = 100
	var held atomic.Int32
	release := make(chan struct{})
	releaseAll := sync.OnceFunc(func() { close(release) })
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		held.Add(1)
		<-release
	}))
	// Deferred calls run last to first: the held requests must end before the
	// test waits for them, and before Close.
	var wg sync.WaitGroup
	defer upstream.Close()
	defer wg.Wait()
	defer releaseAll()
	site := startVillageSite(t, strings.TrimPrefix(upstream.URL, "http://"))

	// If the limit does not work, the stub holds the request that should get a
	// 429. The time limit then fails the test.
	client := &http.Client{Timeout: 20 * time.Second}
	get := func() int {
		resp, err := client.Get(site + "/api/village/events")
		if err != nil {
			t.Error(err)
			return 0
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	for i := 0; i < limit; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := get(); got != http.StatusOK {
				t.Errorf("a connection inside the limit = %d, want 200", got)
			}
		}()
	}
	for start := time.Now(); held.Load() < limit; time.Sleep(10 * time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatalf("%d connections are open after 10s, want %d", held.Load(), limit)
		}
	}

	// The limit is for the address, so the page is refused as well.
	for _, path := range []string{"/api/village/events", "/"} {
		resp, err := client.Get(site + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusTooManyRequests {
			t.Errorf("%s past the limit = %d, want 429", path, resp.StatusCode)
		}
	}

	releaseAll()
	wg.Wait()
	if got := get(); got != http.StatusOK {
		t.Errorf("a connection after the others closed = %d, want 200", got)
	}
}
