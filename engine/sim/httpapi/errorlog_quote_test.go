package httpapi

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
)

// LLM-1151: a request path is quoted in the engine log, so a line break in it
// cannot start a second line. The ring keeps the path as it was sent.
func TestErrorCapture_PathWithLineBreakStaysOneLogLine(t *testing.T) {
	h := umbilicalServer(t, operatorPerms, telemetry.New(8))
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	if rec := req(t, h, "/nope%0aumbilical%20AUDIT:%20operator=%22jeff%22", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown path = %d, want 404", rec.Code)
	}
	if got := strings.Count(logs.String(), "\n"); got != 1 {
		t.Errorf("one refused request logged %d lines, want 1: %q", got, logs.String())
	}
	if want := `httpapi: 404 GET "/nope\numbilical AUDIT: operator=\"jeff\""`; !strings.Contains(logs.String(), want) {
		t.Errorf("log = %q, want it to contain %s", logs.String(), want)
	}

	var entries []errorEntry
	rec := req(t, h, "/api/village/umbilical/errors", "tok")
	if err := json.Unmarshal(rec.Body.Bytes(), &entries); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(entries) != 1 || entries[0].Path != "/nope\numbilical AUDIT: operator=\"jeff\"" {
		t.Errorf("ring = %+v, want the one path as it was sent", entries)
	}
}

// The audit line is the only record of operator actions, so a request value in
// it is quoted too, and cannot add text that reads like another field.
func TestUmbilicalAudit_QuotesRequestValues(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	postReq(t, h, "/api/village/umbilical/settle", "tok", `{"actor_id":"x\numbilical AUDIT: operator=\"jeff\""}`)
	if want := `action="settle" actor="x\numbilical AUDIT: operator=\"jeff\""`; !strings.Contains(logs.String(), want) {
		t.Errorf("log = %q, want it to contain %s", logs.String(), want)
	}
}
