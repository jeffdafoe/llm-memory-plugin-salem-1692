package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The owner writes his policy over the umbilical, and everybody reads the page (LLM-1036).
func TestThePrivacyPolicy(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	page := func() string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/privacy", nil)) // without a login
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
			!strings.HasPrefix(rec.Header().Get("Content-Security-Policy"), "default-src 'none';") {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
		return rec.Body.String()
	}
	set := func(text string) int {
		t.Helper()
		body, err := json.Marshal(umbilicalSettingSetRequest{Key: sim.PrivacyPolicySettingKey, Value: text})
		if err != nil {
			t.Fatal(err)
		}
		return postReq(t, h, "/api/village/umbilical/settings/set", "tok", string(body)).Code
	}
	const none = "has not published a privacy policy yet"
	if got := page(); !strings.Contains(got, none) {
		t.Errorf("without a policy: %s", got)
	}
	if status := set("# Our policy\n\n| Data | Days |\n|---|---|\n| Logs | 30 |\n\n**Bold** <script>alert(1)</script> [bad](javascript:alert(1)) [good](https://example.com/a)\n"); status != http.StatusOK {
		t.Fatal(status)
	}
	got := page()
	for _, want := range []string{"<h1>Our policy</h1>", "<td>30</td>", "<strong>Bold</strong>", `<a href="https://example.com/a">good</a>`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	for _, never := range []string{"<script", "javascript:", none} {
		if strings.Contains(got, never) {
			t.Errorf("%s is in the page", never)
		}
	}

	long := strings.Repeat("<", sim.MaxPrivacyPolicyBytes) // six bytes each in JSON
	for text, want := range map[string]int{long: http.StatusOK, long + "x": http.StatusBadRequest, "a\x00b": http.StatusBadRequest} {
		if status := set(text); status != want {
			t.Errorf("%d bytes: %d, want %d", len(text), status, want)
		}
	}
	if status := set(""); status != http.StatusOK || !strings.Contains(page(), none) {
		t.Errorf("taken back: %d", status)
	}

	// For a look at a real text: PRIVACY_IN=policy.md PRIVACY_OUT=page.html
	if in, out := os.Getenv("PRIVACY_IN"), os.Getenv("PRIVACY_OUT"); in != "" && out != "" {
		text, err := os.ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}
		set(string(text))
		if err := os.WriteFile(out, []byte(page()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
