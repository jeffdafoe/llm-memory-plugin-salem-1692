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
	site, _ := startVillageSite(t, strings.TrimPrefix(upstream.URL, "http://"))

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

	for _, path := range []string{"/llm/admin/agents", "/llm/admin/login/x", "/llm/agent/login", "/llm/api/register"} {
		if got := send(1, http.MethodPost, path); got[http.StatusNotFound] != 1 {
			t.Errorf("%s = %v, want 404", path, got)
		}
	}
	forwarded.Range(func(path, _ any) bool {
		t.Errorf("%v was forwarded", path)
		return true
	})

	if got := send(1, http.MethodPost, "/llm/admin/login"); got[http.StatusOK] != 1 {
		t.Errorf("a login = %v, want 200", got)
	}
	if got, _ := forwarded.Load("/v1/admin/login"); got != "127.0.0.1" {
		t.Errorf("login X-Forwarded-For = %v, want only the caller's address", got)
	}
	if got := send(30, http.MethodPost, "/llm/admin/login"); got[http.StatusTooManyRequests] == 0 {
		t.Errorf("a burst of logins = %v, want some 429", got)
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
	for _, path := range []string{"/", "/api/village/umbilical", "/api/village/umbilical/state"} {
		if got := send(1000, http.MethodGet, path); got[http.StatusOK] != 1000 {
			t.Errorf("%s = %v, want no limit", path, got)
		}
	}
}

// The live connection's query string is in no log, also when the engine is down
// and nginx has an error to write (LLM-1135).
func TestVillageSiteLogsNoQuery(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer upstream.Close()
	site, dir := startVillageSite(t, strings.TrimPrefix(upstream.URL, "http://"))
	get := func(path string, want int) {
		t.Helper()
		resp, err := http.Get(site + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s = %d, want %d", path, resp.StatusCode, want)
		}
	}
	const live = "/api/village/events?token=not-for-logs"
	get(live, http.StatusOK)
	upstream.Close()
	get(live, http.StatusBadGateway)
	// The same failure on another path does reach the error log.
	get("/api/village/world?canary", http.StatusBadGateway)

	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var access, errors string
	for start := time.Now(); time.Since(start) < 5*time.Second; time.Sleep(20 * time.Millisecond) {
		access, errors = read("village_access.log"), read("village_error.log")
		if strings.Count(access, "\n") == 3 && strings.Contains(errors, "canary") {
			break
		}
	}
	for _, want := range []string{`"GET /api/village/events HTTP/1.1" 200`, `"GET /api/village/events HTTP/1.1" 502`} {
		if !strings.Contains(access, want) {
			t.Errorf("access log has no %s:\n%s", want, access)
		}
	}
	if !strings.Contains(errors, "canary") {
		t.Errorf("error log has no line for the other path:\n%s", errors)
	}
	if strings.Contains(access+errors, "not-for-logs") {
		t.Errorf("a log has the query string:\n%s%s", access, errors)
	}
}

// startVillageSite renders the template, starts nginx on it, and returns the
// site's URL and the folder with its logs. TLS is taken out and both upstreams
// point at the stub. It skips where nginx is not installed, except in CI, where
// it must run.
func startVillageSite(t *testing.T, upstream string) (url, logs string) {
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
	raw, err := os.ReadFile("../../../infrastructure/roles/nginx/templates/site-village.conf.j2")
	if err != nil {
		t.Fatal(err)
	}
	addr, redirectAddr := freeAddr(t), freeAddr(t)
	_, upstreamPort, _ := net.SplitHostPort(upstream)
	site := strings.NewReplacer(
		"{{ village_server_name }}", "village.test",
		"{{ project_root }}", dir,
		"{{ engine_port }}", upstreamPort,
		"127.0.0.1:3100", upstream,
		"listen 443 ssl;", "listen "+addr+";",
		"listen 80;", "listen "+redirectAddr+";",
		"/var/log/nginx/", dir+"/",
	).Replace(string(raw))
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
			return "http://" + addr, dir
		}
	}
	t.Fatal("nginx did not listen within 10s")
	return "", ""
}

// freeAddr returns a loopback address with a free port.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}
