package memapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// The engine's own search asks the API not to mark the notes as read, and drops
// word matches. The villager's recall does neither. LLM-1374.
func TestSearchOwnNotes(t *testing.T) {
	var body, mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = io.WriteString(w, `{"results":[{"source_file":"memory/a","heading":"A","chunk_text":"a","similarity":0.9}],"mode":"`+mode+`"}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "k")
	const flag = `"no_access_stamp":true`

	for _, tc := range []struct {
		mode      string
		own, call int
	}{{"vector", 1, 1}, {"", 1, 1}, {"keyword", 0, 1}} {
		mode = tc.mode
		hits, err := c.SearchOwnNotes(context.Background(), "ns", "Mill", "memory/", 5)
		if err != nil || len(hits) != tc.own {
			t.Errorf("mode %q: own notes %d hits, %v; want %d", tc.mode, len(hits), err, tc.own)
		}
		if !strings.Contains(body, flag) || !strings.Contains(body, `"slug_prefix":"memory/"`) {
			t.Errorf("own notes sent %s", body)
		}
		hits, err = c.SearchMemory(context.Background(), llm.MemorySearch{Namespace: "ns", Query: "Mill", SlugPrefix: "", Limit: 5})
		if err != nil || len(hits) != tc.call {
			t.Errorf("mode %q: recall %d hits, %v; want %d", tc.mode, len(hits), err, tc.call)
		}
		if strings.Contains(body, "no_access_stamp") {
			t.Errorf("recall sent %s", body)
		}
	}
}

func TestSearchOwnNotes_AnErrorIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	if _, err := NewClient(srv.URL, "k").SearchOwnNotes(context.Background(), "ns", "Mill", "memory/", 5); err == nil {
		t.Error("want an error for a 500")
	}
}
