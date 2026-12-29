package memapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// memory-api takes village or home_only, and answers 400 to both (LLM-1548). Without either it
// searches all, and then two people of one name are mixed.
func TestSearchMemory_OneVillageOrHome(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = string(body)
		_, _ = io.WriteString(w, `{"results":[]}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "key")
	for village, want := range map[string]string{
		"":        `{"query":"q","namespace":"ns","slug_prefix":"lewis-walker/","limit":5,"home_only":true}`,
		"Beverly": `{"query":"q","namespace":"ns","slug_prefix":"lewis-walker/","limit":5,"village":"Beverly"}`,
	} {
		if _, err := c.SearchMemory(context.Background(), llm.MemorySearch{Namespace: "ns", Query: "q", SlugPrefix: "lewis-walker/", Village: village, Limit: 5}); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("village %q: sent %s, want %s", village, got, want)
		}
	}
}
