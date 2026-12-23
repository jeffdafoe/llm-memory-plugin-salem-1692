package memapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// The names of the fields and of the route are those that memory-api reads
// (internal/chat/keep_cache.go there); its own test pins them too.
func TestKeepCache_Wire(t *testing.T) {
	ts := newTestServer(t)
	ts.responses = []serverResponse{{status: http.StatusOK, body: `{"kept":true,"read_tokens":343655,"written_tokens":2}`}}
	c := NewClient(ts.server.URL, "key")
	kept, err := c.KeepCache(context.Background(), llm.Request{
		Model: "salem-magistrate", SceneID: "sc-1", StableContext: "The matter.", SimActorName: "the magistrates",
		Tools: []llm.ToolSpec{{Name: "say", Description: "Say it.", Schema: json.RawMessage(`{"type":"object"}`)}},
	}, 10*time.Second)
	if err != nil || kept != (llm.CacheKept{Kept: true, ReadTokens: 343655, WrittenTokens: 2}) {
		t.Fatalf("got %+v, %v", kept, err)
	}
	if len(ts.requests) != 1 || ts.requests[0].Path != "/v1/chat/keep-cache" || ts.requests[0].Authz != "Bearer key" {
		t.Fatalf("requests %+v", ts.requests)
	}
	want := `{"to_agent":"salem-magistrate","scene_id":"sc-1","within_ms":10000,"tools_offered":[{"name":"say","description":"Say it.","parameters":{"type":"object"}}],"stable_context":"The matter.","sim_actor_name":"the magistrates"}`
	if got := string(ts.requests[0].RawBody); got != want {
		t.Errorf("body\n got %s\nwant %s", got, want)
	}
}

func TestKeepCache_Answers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		reason string
		class  llm.ErrorClass
	}{
		{"not kept", 200, `{"kept":false,"reason":"no_cache","read_tokens":0,"written_tokens":0}`, "no_cache", llm.ErrorUnknown},
		{"an API without the route", 404, `{"error":{"code":"NOT_FOUND"}}`, "", llm.ErrorMalformed},
		{"the budget is spent", 402, `{}`, "", llm.ErrorBudgetExceeded},
		{"busy", 429, `{}`, "", llm.ErrorRateLimited},
		{"the provider failed", 502, `{}`, "", llm.ErrorTransport},
		{"no JSON", 200, `<html>`, "", llm.ErrorMalformed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := newTestServer(t)
			ts.responses = []serverResponse{{status: tc.status, body: tc.body}}
			kept, err := NewClient(ts.server.URL, "key").KeepCache(context.Background(), llm.Request{Model: "va", SceneID: "sc-1"}, time.Second)
			if tc.class == llm.ErrorUnknown {
				if err != nil || kept.Kept || kept.Reason != tc.reason {
					t.Errorf("got %+v, %v", kept, err)
				}
				return
			}
			var failed *llm.Error
			if !errors.As(err, &failed) || failed.Class != tc.class || kept.Kept {
				t.Errorf("got %+v, %v; want class %s", kept, err, tc.class)
			}
		})
	}
}
