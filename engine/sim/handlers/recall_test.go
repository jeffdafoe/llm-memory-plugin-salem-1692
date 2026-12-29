package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// fakeSearcher is a test double for llm.MemorySearcher. Records the last call
// args so tests can assert namespace scoping / limit / query truncation.
type fakeSearcher struct {
	hits      []llm.MemoryHit
	err       error
	calls     int
	gotNS     string
	gotQuery  string
	gotPrefix string
	gotLimit  int

	gotVillages []string // of all calls
}

func (f *fakeSearcher) SearchMemory(_ context.Context, s llm.MemorySearch) ([]llm.MemoryHit, error) {
	f.calls++
	f.gotNS, f.gotQuery, f.gotPrefix, f.gotLimit = s.Namespace, s.Query, s.SlugPrefix, s.Limit
	f.gotVillages = append(f.gotVillages, s.Village)
	return f.hits, f.err
}

func runRecall(t *testing.T, s llm.MemorySearcher, in HandlerInput) (string, error) {
	t.Helper()
	return makeRecallHandler(s)(context.Background(), in)
}

func TestRecall_Hits_Formatted(t *testing.T) {
	s := &fakeSearcher{hits: []llm.MemoryHit{
		{SourceFile: "people/bea", ChunkText: "Bea runs the bakery."},
		{SourceFile: "dreams/2026-05-01", ChunkText: "A dream of rain."},
	}}
	out, err := runRecall(t, s, HandlerInput{ActorID: "john", LLMMemoryAgent: "salem-john", MemoryHasPartition: true, Args: RecallArgs{Query: "who is bea"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(out, "You remember:") {
		t.Errorf("missing header; got %q", out)
	}
	for _, want := range []string{"people/bea", "Bea runs the bakery.", "dreams/2026-05-01", "A dream of rain."} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q; got %q", want, out)
		}
	}
}

func TestRecall_EmptyHits_NothingComesToMind(t *testing.T) {
	s := &fakeSearcher{hits: nil}
	out, err := runRecall(t, s, HandlerInput{LLMMemoryAgent: "salem-john", MemoryHasPartition: true, Args: RecallArgs{Query: "anything"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != recallNoMemoryText {
		t.Errorf("got %q, want %q", out, recallNoMemoryText)
	}
	if s.calls != 1 {
		t.Errorf("search calls = %d, want 1", s.calls)
	}
}

func TestRecall_EmptyQuery_NoSearch(t *testing.T) {
	s := &fakeSearcher{}
	out, err := runRecall(t, s, HandlerInput{LLMMemoryAgent: "salem-john", Args: RecallArgs{Query: "   "}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != recallNoQueryText {
		t.Errorf("got %q, want %q", out, recallNoQueryText)
	}
	if s.calls != 0 {
		t.Errorf("search should not be called for an empty query; calls = %d", s.calls)
	}
}

func TestRecall_NoNamespace_NoSearch(t *testing.T) {
	s := &fakeSearcher{hits: []llm.MemoryHit{{SourceFile: "x", ChunkText: "y"}}}
	out, err := runRecall(t, s, HandlerInput{ActorID: "deco", LLMMemoryAgent: "", Args: RecallArgs{Query: "who am i"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != recallFailedText {
		t.Errorf("got %q, want %q", out, recallFailedText)
	}
	if s.calls != 0 {
		t.Errorf("search must not run without a namespace; calls = %d", s.calls)
	}
}

func TestRecall_SearchError_GracefulText(t *testing.T) {
	s := &fakeSearcher{err: errors.New("boom")}
	out, err := runRecall(t, s, HandlerInput{LLMMemoryAgent: "salem-john", MemoryHasPartition: true, Args: RecallArgs{Query: "q"}})
	if err != nil {
		t.Fatalf("a search error must NOT surface as a handler error (v1 parity); got %v", err)
	}
	if out != recallFailedText {
		t.Errorf("got %q, want %q", out, recallFailedText)
	}
}

func TestRecall_SearchesActorNamespaceAtLimit(t *testing.T) {
	s := &fakeSearcher{}
	_, _ = runRecall(t, s, HandlerInput{LLMMemoryAgent: "salem-prudence", MemoryHasPartition: true, Args: RecallArgs{Query: "  remedies  "}})
	if s.gotNS != "salem-prudence" {
		t.Errorf("searched ns %q, want the actor's own namespace", s.gotNS)
	}
	if s.gotQuery != "remedies" {
		t.Errorf("query = %q, want trimmed %q", s.gotQuery, "remedies")
	}
	if s.gotLimit != recallResultLimit {
		t.Errorf("limit = %d, want %d", s.gotLimit, recallResultLimit)
	}
}

func TestRecall_QueryTruncatedToCap(t *testing.T) {
	s := &fakeSearcher{}
	long := strings.Repeat("か", recallQueryMaxChars+50) // multibyte: rune-truncation must not split
	_, err := runRecall(t, s, HandlerInput{LLMMemoryAgent: "salem-john", MemoryHasPartition: true, Args: RecallArgs{Query: long}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := utf8.RuneCountInString(s.gotQuery); got != recallQueryMaxChars {
		t.Errorf("truncated query rune count = %d, want %d", got, recallQueryMaxChars)
	}
	if !utf8.ValidString(s.gotQuery) {
		t.Error("truncation split a multibyte rune (invalid UTF-8)")
	}
}

func TestRecall_WrongArgsType_HandlerError(t *testing.T) {
	s := &fakeSearcher{}
	_, err := runRecall(t, s, HandlerInput{LLMMemoryAgent: "salem-john", Args: "not a RecallArgs"})
	if err == nil {
		t.Fatal("expected a handler error for an args-type mismatch (registration bug)")
	}
}

func TestDecodeRecallArgs(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
		query   string
	}{
		{"valid", `{"query":"who is bea"}`, false, "who is bea"},
		{"empty-query-ok", `{"query":""}`, false, ""}, // handler turns this into recallNoQueryText
		{"non-object", `"hello"`, true, ""},
		{"unknown-field", `{"query":"x","extra":1}`, true, ""},
		{"trailing-data", `{"query":"x"}{}`, true, ""},
		{"malformed", `{"query":}`, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := DecodeRecallArgs(json.RawMessage(c.raw))
			if c.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", c.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			args, ok := got.(RecallArgs)
			if !ok {
				t.Fatalf("decoded type %T, want RecallArgs", got)
			}
			if args.Query != c.query {
				t.Errorf("query = %q, want %q", args.Query, c.query)
			}
		})
	}
}

func TestFormatRecallHits_Empty(t *testing.T) {
	if got := formatRecallResult(nil, nil, time.Now()); got != recallNoMemoryText {
		t.Errorf("got %q, want %q", got, recallNoMemoryText)
	}
}

// TestFormatRecallHits_AgeFraming — a hit with a known CreatedAt is framed
// with its age ("From two days ago — <heading>:", LLM-390) so a days-old
// memory can't pass for tonight's; the heading itself (the NPC's own authored
// topic) stays verbatim. A hit with no CreatedAt (older API, raw ingest)
// keeps the bare "— <heading> —" form.
func TestFormatRecallHits_AgeFraming(t *testing.T) {
	now := time.Date(2026, 7, 13, 20, 0, 0, 0, time.UTC)
	hits := []llm.MemoryHit{
		{
			Heading:   "## Day's end reflections",
			ChunkText: "## Day's end reflections\n\nEvening at the Walker Residence.",
			CreatedAt: now.Add(-49 * time.Hour),
		},
		{
			Heading:   "## evening routine",
			ChunkText: "## evening routine\n\nA quiet day spent at home.",
		},
	}
	out := formatRecallHits("", hits, now)
	if !strings.Contains(out, "From two days ago — Day's end reflections:") {
		t.Errorf("dated hit should carry the age framing; got %q", out)
	}
	if !strings.Contains(out, "— evening routine —") {
		t.Errorf("undated hit should keep the bare heading form; got %q", out)
	}
	if strings.Contains(out, "From — ") || strings.Contains(out, "From  —") {
		t.Errorf("no age framing without a phrase; got %q", out)
	}
}

// TestFormatRecallHits_FutureCreatedAt — a CreatedAt after now (API/clock
// skew) must fall back to the bare form, not render as "From just now" and
// make bad data look current (code_review finding, LLM-390).
func TestFormatRecallHits_FutureCreatedAt(t *testing.T) {
	now := time.Date(2026, 7, 13, 20, 0, 0, 0, time.UTC)
	hits := []llm.MemoryHit{{
		Heading:   "## A memory from the future",
		ChunkText: "## A memory from the future\n\nSomething skewed.",
		CreatedAt: now.Add(2 * time.Hour),
	}}
	out := formatRecallHits("", hits, now)
	if !strings.Contains(out, "— A memory from the future —") {
		t.Errorf("future-dated hit should keep the bare heading form; got %q", out)
	}
	if strings.Contains(out, "From ") {
		t.Errorf("future-dated hit must not carry age framing; got %q", out)
	}
}

func TestRegisterRecall(t *testing.T) {
	t.Run("nil-searcher-errors", func(t *testing.T) {
		r := NewRegistry()
		if err := RegisterRecall(r, nil); err == nil {
			t.Fatal("expected error for nil searcher")
		}
	})
	t.Run("registers-as-non-terminal-observation", func(t *testing.T) {
		r := NewRegistry()
		if err := RegisterRecall(r, &fakeSearcher{}); err != nil {
			t.Fatalf("RegisterRecall: %v", err)
		}
		e, ok := r.Lookup("recall")
		if !ok {
			t.Fatal("recall not registered")
		}
		if e.Class != ClassObservation {
			t.Errorf("class = %v, want ClassObservation", e.Class)
		}
		if e.TerminalPolicy != TerminalNever {
			t.Errorf("terminal policy = %v, want TerminalNever", e.TerminalPolicy)
		}
		if e.Availability != AvailabilityAvailable {
			t.Errorf("availability = %v, want AvailabilityAvailable", e.Availability)
		}
	})
}

// TestRecall_PassesMemorySlugPrefix — recall scopes the search to the acting
// actor's memory partition (LLM-356): the handler forwards in.MemorySlugPrefix
// to SearchMemory as the slug_prefix. A shared-VA NPC passes "<name>/"; a
// dedicated-VA NPC passes "" (its whole namespace).
func TestRecall_PassesMemorySlugPrefix(t *testing.T) {
	s := &fakeSearcher{}
	_, err := runRecall(t, s, HandlerInput{
		ActorID:            "anne",
		LLMMemoryAgent:     "salem-vendor",
		MemorySlugPrefix:   "anne-walker/",
		MemoryHasPartition: true,
		Args:               RecallArgs{Query: "who is the smith"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s.gotNS != "salem-vendor" {
		t.Errorf("namespace = %q, want salem-vendor", s.gotNS)
	}
	if s.gotPrefix != "anne-walker/" {
		t.Errorf("slug prefix = %q, want anne-walker/", s.gotPrefix)
	}
}

// TestRecall_NoPartition_RefusesSearch — a partition-less shared-VA actor
// (non-empty pooled namespace, empty prefix, hasPartition=false) must NOT search:
// an empty-prefix search of salem-vendor would leak other NPCs' private memories
// into this actor's context (LLM-356). The perception gate drops recall for such
// an actor, but the handler is the real control against a stray dispatch.
func TestRecall_NoPartition_RefusesSearch(t *testing.T) {
	s := &fakeSearcher{hits: []llm.MemoryHit{{SourceFile: "someone-else/memory/secret", ChunkText: "private"}}}
	out, err := runRecall(t, s, HandlerInput{
		ActorID:            "nameless",
		LLMMemoryAgent:     "salem-vendor",
		MemorySlugPrefix:   "",
		MemoryHasPartition: false,
		Args:               RecallArgs{Query: "anything"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != recallFailedText {
		t.Errorf("got %q, want the failed string", out)
	}
	if s.calls != 0 {
		t.Errorf("search must not run without a partition (privacy); calls = %d", s.calls)
	}
}

// TestRecall_RendersHeadingNotSlug — a memorize hit carries a Heading (the
// human topic) and a ChunkText that leads with that same "## topic" line. Recall
// must label the hit with the heading, not the slug path, and must not print the
// heading twice (LLM-356).
func TestRecall_RendersHeadingNotSlug(t *testing.T) {
	s := &fakeSearcher{hits: []llm.MemoryHit{{
		SourceFile: "anne-walker/memory/2026-07-10-the-blacksmith-s-name",
		Heading:    "## The blacksmith's name",
		ChunkText:  "## The blacksmith's name\n\nThe smith is called Amos.",
	}}}
	out, err := runRecall(t, s, HandlerInput{ActorID: "anne", LLMMemoryAgent: "salem-vendor", MemoryHasPartition: true, Args: RecallArgs{Query: "smith"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "— The blacksmith's name —") {
		t.Errorf("hit should be labelled with the heading; got %q", out)
	}
	if strings.Contains(out, "anne-walker/memory/") {
		t.Errorf("the raw slug path must not appear in the model-facing result; got %q", out)
	}
	if strings.Count(out, "The blacksmith's name") != 1 {
		t.Errorf("the topic should appear once (label only), not duplicated in the body; got %q", out)
	}
	if !strings.Contains(out, "The smith is called Amos.") {
		t.Errorf("the memory body should be shown; got %q", out)
	}
}
