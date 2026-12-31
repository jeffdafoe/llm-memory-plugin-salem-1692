package httpapi

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestVillageSite runs the village site's nginx config (LLM-1130, LLM-1149) in a
// real nginx, with a stub behind it in place of the engine and llm-memory.
func TestVillageSite(t *testing.T) {
	var forwarded sync.Map // path → the X-Forwarded-For it arrived with
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		forwarded.Store(r.URL.Path, r.Header.Get("X-Forwarded-For"))
	}))
	defer upstream.Close()
	site := startVillageSite(t, strings.TrimPrefix(upstream.URL, "http://"))

	// send makes n requests and counts the answers by status.
	send := func(n int, method, path string) map[int]int {
		t.Helper()
		got := map[int]int{}
		for i := 0; i < n; i++ {
			req, err := http.NewRequest(method, site+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("X-Forwarded-For", "203.0.113.9")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			got[resp.StatusCode]++
		}
		return got
	}

	for _, path := range []string{"/llm/admin/agents", "/llm/admin/login/x", "/llm/admin/logoutx", "/llm/agent/login", "/llm/api/register"} {
		if got := send(1, http.MethodPost, path); got[http.StatusNotFound] != 1 {
			t.Errorf("%s = %v, want 404", path, got)
		}
	}
	forwarded.Range(func(path, _ any) bool {
		t.Errorf("%v was forwarded", path)
		return true
	})

	for _, call := range []string{"login", "logout"} {
		if got := send(1, http.MethodPost, "/llm/admin/"+call); got[http.StatusOK] != 1 {
			t.Errorf("a %s = %v, want 200", call, got)
		}
		if got, _ := forwarded.Load("/v1/admin/" + call); got != "127.0.0.1" {
			t.Errorf("%s X-Forwarded-For = %v, want only the caller's address", call, got)
		}
	}
	if got := send(30, http.MethodPost, "/llm/admin/login"); got[http.StatusTooManyRequests] == 0 {
		t.Errorf("a burst of logins = %v, want some 429", got)
	}

	// The page itself has no limit. This is checked before the player flood, so
	// the time it takes does not refill the player zone before the checks below.
	if got := send(1000, http.MethodGet, "/"); got[http.StatusOK] != 1000 {
		t.Errorf("/ = %v, want no limit", got)
	}

	// Ten players reloading together pass; a flood does not.
	if got := send(200, http.MethodGet, "/api/village/world"); got[http.StatusOK] != 200 {
		t.Errorf("a household reload = %v, want all 200", got)
	}
	if got := send(1000, http.MethodGet, "/api/village/world"); got[http.StatusTooManyRequests] == 0 {
		t.Errorf("a flood = %v, want some 429", got)
	}
	if got := send(20, http.MethodGet, "/api/village/events"); got[http.StatusTooManyRequests] == 0 {
		t.Errorf("live connections during a flood = %v, want some 429", got)
	}

	// Operator (umbilical) calls have a zone of their own (LLM-1311). First make
	// sure the player zone is still used up at this moment, then show that an
	// operator burst passes all the same. If both paths shared one zone, most of
	// the burst would get 429. A flood of operator calls does not pass.
	// Ten calls, not one: the zone gives back one call each 1/30 s, so a single
	// call could pass by chance.
	if got := send(10, http.MethodGet, "/api/village/world"); got[http.StatusTooManyRequests] == 0 {
		t.Fatalf("player calls right after the flood = %v, want some 429 (the zone check below needs it)", got)
	}
	if got := send(200, http.MethodGet, "/api/village/umbilical/state"); got[http.StatusOK] != 200 {
		t.Errorf("an operator burst after a player flood = %v, want all 200", got)
	}
	if got := send(1000, http.MethodGet, "/api/village/umbilical"); got[http.StatusTooManyRequests] == 0 {
		t.Errorf("an operator flood = %v, want some 429", got)
	}
}

// The site of the coordinator between villages (LLM-1608) passes on the one path that
// villages use, with the headers of their login, and nothing else. This is the site of a
// server without the umbilical.
func TestCoordinatorSite(t *testing.T) {
	var got sync.Map // path → the headers it arrived with
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got.Store(r.URL.Path, r.Header.Clone())
	}))
	defer upstream.Close()
	site := startSite(t, "coordinator/templates/site-coordinator.conf.j2", strings.TrimPrefix(upstream.URL, "http://"), "")

	send := func(path string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, site+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer key")
		req.Header.Set("X-Village-Report", "{}")
		req.Header.Set("X-Village-Address", "https://village.example.com")
		req.Header.Set("X-Real-IP", "192.0.2.1") // a lie
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for _, path := range []string{"/", "/states", "/link/", "/link/x", "/linkx", "/%6cinks", "/api", "/api/overview", "/api/villages/invite", "/llm/admin/login"} {
		if status := send(path); status != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, status)
		}
	}
	got.Range(func(path, _ any) bool {
		t.Errorf("%v was passed on", path)
		return true
	})
	if status := send("/link"); status != http.StatusOK {
		t.Fatalf("/link = %d", status)
	}
	headers, ok := got.Load("/link")
	if !ok {
		t.Fatal("/link was not passed on")
	}
	for name, want := range map[string]string{"Authorization": "Bearer key", "X-Village-Report": "{}", "X-Village-Address": "https://village.example.com", "X-Real-IP": "127.0.0.1", "Connection": "upgrade", "Upgrade": "websocket"} {
		if value := headers.(http.Header).Get(name); value != want {
			t.Errorf("%s: %q, want %q", name, value, want)
		}
	}
	count := map[int]int{}
	for range 30 {
		count[send("/link")]++
	}
	if count[http.StatusOK] < 5 || count[http.StatusTooManyRequests] == 0 {
		t.Errorf("30 logins = %v, want some of each", count)
	}
}

// With the umbilical switched on (LLM-1609) the site also passes on its routes, by their
// names, and the login of llm-memory. No spelling of a path reaches /states, which has no login.
func TestCoordinatorSiteWithUmbilical(t *testing.T) {
	var got sync.Map // path and query → its Authorization, X-Real-IP and X-Forwarded-For
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got.Store(r.URL.RequestURI(), strings.Join([]string{r.Header.Get("Authorization"), r.Header.Get("X-Real-IP"), r.Header.Get("X-Forwarded-For")}, "|"))
	}))
	defer upstream.Close()
	site := startSite(t, "coordinator/templates/site-coordinator.conf.j2", strings.TrimPrefix(upstream.URL, "http://"), "coordinator_admin | bool")

	send := func(path, body string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, site, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.URL.Opaque = path // as it is, not cleaned
		req.Header.Set("Authorization", "Bearer token")
		req.Header.Set("X-Real-IP", "203.0.113.9")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for _, path := range []string{
		"/", "/states", "/apis", "/api/", "/llm/", "/llm/admin/agents", "/llm/admin/loginx", "/v1/admin/login", "/api/states", "/api/overviewx", "/api/overview/", "/api/villages", "/api/villages/drop", "/api/messages/", "/api/messages/text", "/api/event",
		"/api/../states", "/api/%2e%2e/states", "/api/overview/../../states", "/api//../states", "/api/%2E%2E%2Fstates",
		"/api/map-png", "/api/map.png/../../states", "/api/requests/", "/api/requests/all", "/requests", "/decide",
	} {
		if status := send(path, ""); status != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, status)
		}
	}
	got.Range(func(path, _ any) bool {
		t.Errorf("%v was passed on", path)
		return true
	})
	for _, path := range []string{
		"/api", "/api/overview", "/api/history", "/api/history?before=7",
		"/api/travelers", "/api/messages?a=Salem&b=Beverly", "/api/messages/texts", "/api/events?village=Old%20Town&before=7-1", "/api/daily?days=7", "/api/balance", "/api/balance/limits",
		"/api/maps", "/api/map?village=Old%20Town", "/api/map.png?village=Old%20Town&version=7f",
		"/api/villages/invite", "/api/villages/rekey", "/api/villages/address", "/api/villages/revoke", "/api/roads/join", "/api/roads/part",
		"/api/requests", "/api/requests/approve", "/api/requests/refuse",
	} {
		if status := send(path, "{}"); status != http.StatusOK {
			t.Errorf("%s = %d, want 200", path, status)
		}
		if address, _ := got.Load(path); address != "Bearer token|127.0.0.1|" {
			t.Errorf("%s arrived with %v, want the token and the address that nginx sees", path, address)
		}
	}
	if status := send("/api/villages/invite", strings.Repeat("x", 5<<10)); status != http.StatusRequestEntityTooLarge {
		t.Errorf("a long body = %d, want 413", status)
	}
	count := map[int]int{}
	for range 30 {
		count[send("/llm/admin/login", "{}")]++
	}
	if arrived, _ := got.Load("/v1/admin/login"); arrived != "Bearer token|127.0.0.1|127.0.0.1" {
		t.Errorf("a login arrived with %v, want only the caller's address", arrived)
	}
	if count[http.StatusOK] == 0 || count[http.StatusTooManyRequests] == 0 {
		t.Errorf("30 logins = %v, want some of each", count)
	}
	if status := send("/api/villages/revoke", "{}"); status != http.StatusOK {
		t.Errorf("a revocation after too many logins = %d, want 200", status)
	}
}

func startVillageSite(t *testing.T, upstream string) string {
	t.Helper()
	return startSite(t, "nginx/templates/site-village.conf.j2", upstream, "")
}

// templateIf is a block of a template that is there only under a condition.
var templateIf = regexp.MustCompile(`(?s)\{% if ([^%]+) %\}\n(.*?)\{% endif %\}\n`)

// startSite renders a template of infrastructure/roles, starts nginx on it, and returns the
// site's URL. TLS is taken out and both upstreams point at the stub. It skips where nginx is not installed, except in CI, where
// it must run. isTrue is the condition of the template that is true, "" for none.
func startSite(t *testing.T, template, upstream, isTrue string) string {
	t.Helper()
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("nginx is not installed on the CI runner")
		}
		t.Skip("nginx is not installed")
	}
	dir := t.TempDir()
	dist := filepath.Join(dir, "client", "dist")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("village"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The file of a big subgame (LLM-1674).
	if err := os.MkdirAll(filepath.Join(dist, "subgames"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "subgames", "night-watch.0123456789abcdef.pck"), []byte("art"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../infrastructure/roles/" + template)
	if err != nil {
		t.Fatal(err)
	}
	addr, redirectAddr := twoFreeAddrs(t)
	_, upstreamPort, _ := net.SplitHostPort(upstream)
	site := strings.NewReplacer(
		"{{ village_server_name }}", "village.test",
		"{{ coordinator_server_name }}", "world.test",
		"{{ project_root }}", dir,
		"{{ engine_port }}", upstreamPort,
		"{{ coordinator_port }}", upstreamPort,
		"127.0.0.1:3100", upstream,
		"listen 443 ssl;", "listen "+addr+";",
		"listen 80;", "listen "+redirectAddr+";",
		"/var/log/nginx/", dir+"/",
	).Replace(templateIf.ReplaceAllStringFunc(string(raw), func(block string) string {
		parts := templateIf.FindStringSubmatch(block)
		if parts[1] == isTrue {
			return parts[2]
		}
		return ""
	}))
	site = regexp.MustCompile(`(?m)^\s*(ssl_\w+|include) .*/etc/letsencrypt/.*$`).ReplaceAllString(site, "")

	var temp strings.Builder
	for _, kind := range []string{"client_body", "proxy", "fastcgi", "uwsgi", "scgi"} {
		fmt.Fprintf(&temp, "%s_temp_path %s/%s;\n", kind, dir, kind)
	}
	conf := filepath.Join(dir, "nginx.conf")
	text := "daemon off;\npid " + dir + "/nginx.pid;\nevents {}\nhttp {\naccess_log off;\n" + temp.String() + site + "\n}\n"
	if err := os.WriteFile(conf, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	var output strings.Builder
	cmd := exec.Command(nginx, "-e", "stderr", "-p", dir, "-c", conf)
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		<-exited
	})
	for start := time.Now(); time.Since(start) < 10*time.Second; time.Sleep(20 * time.Millisecond) {
		select {
		case <-exited:
			t.Fatalf("nginx did not start:\n%s", output.String())
		default:
		}
		if conn, err := net.Dial("tcp", addr); err == nil {
			conn.Close()
			return "http://" + addr
		}
	}
	t.Fatal("nginx did not listen within 10s")
	return ""
}

// twoFreeAddrs returns two loopback addresses with free, different ports. Both
// listeners are open at the same time: the system can give the port of a closed
// listener to the next one, and nginx then answers on the site's address with
// the redirect to https (LLM-1338).
func twoFreeAddrs(t *testing.T) (string, string) {
	t.Helper()
	first, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	return first.Addr().String(), second.Addr().String()
}
