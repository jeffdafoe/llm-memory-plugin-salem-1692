package memapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// DefaultTimeout matches v1's npcChatClient — wait=true blocks on the
// upstream LLM call, so a single Complete can legitimately sit for
// 30-60s. 90s gives headroom without indefinite hangs.
const DefaultTimeout = 90 * time.Second

// defaultPersistBackoffs is v1's 3-attempt schedule: first attempt
// immediate, then 200ms, then 600ms. Covers brief network drops and
// 5xx blips without growing the tail latency unboundedly.
var defaultPersistBackoffs = []time.Duration{0, 200 * time.Millisecond, 600 * time.Millisecond}

// Client is the memory-api HTTP adapter. Implements llm.Client and
// llm.ToolResultPersister.
//
// Holds the salem-engine API key — every Complete originates from
// salem-engine, only req.Model (the to_agents target) varies.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client

	// httpClientSupplied tracks whether httpClient came from
	// WithHTTPClient (true) or from the adapter's default
	// constructor path (false). WithTimeout reads this so it only
	// mutates the default — never a caller-owned http.Client. Makes
	// option ordering irrelevant (R1 finding #3).
	httpClientSupplied bool

	persistBackoffs []time.Duration

	// budgetObserver, when set, is notified whenever a Complete is refused for
	// VA budget exhaustion (llm.ErrorBudgetExceeded) or subsequently succeeds,
	// so the engine can surface a live budget alarm (LLM-513). Optional — a nil
	// observer disables the hook and Complete behaves exactly as before.
	budgetObserver BudgetObserver

	// sceneScoped, when set, reports whether a target VA slug must replay only
	// the current scene's chat history; Complete then sends history_scope
	// "scene" (LLM-687). Nil sends the field for no call.
	sceneScoped func(agent string) bool
}

// historyScopeScene is the history_scope value memory-api accepts on
// /v1/chat/send.
const historyScopeScene = "scene"

// Option configures a Client at construction time.
type Option func(*Client)

// WithSceneScopedAgents sets the classifier Complete uses to decide which calls
// send history_scope "scene". cmd/engine passes sim.IsSceneScopedAgent; the
// classifier is injected because memapi does not import sim. A nil fn is ignored.
func WithSceneScopedAgents(fn func(agent string) bool) Option {
	return func(c *Client) {
		if fn != nil {
			c.sceneScoped = fn
		}
	}
}

// BudgetObserver is notified by Complete of the target VA's cost-budget state at
// the memory-api boundary: RecordBudgetExceeded when a call is refused with
// llm.ErrorBudgetExceeded (HTTP 402), RecordBudgetOK when a later call to that
// same VA succeeds. The engine wires its sim.VABudgetHealth recorder here so a
// budget-exhausted NPC brain raises a live umbilical alarm exactly like a
// checkpoint failure (LLM-513). agent is the VA slug (req.Model / to_agents).
// Implementations must be safe for concurrent use — Complete runs on many tick
// goroutines at once.
type BudgetObserver interface {
	RecordBudgetExceeded(agent string, now time.Time, detail string)
	// RecordBudgetOK is passed the START time of the successful call so the
	// observer can reject a stale in-flight success that would otherwise clear a
	// cap a newer concurrent request just recorded (Complete runs concurrently).
	RecordBudgetOK(agent string, callStart time.Time)
}

// WithBudgetObserver attaches a BudgetObserver notified of per-VA budget
// refusals and recoveries at the Complete boundary. Pass nothing to leave the
// hook disabled (the default); a nil observer is ignored.
func WithBudgetObserver(obs BudgetObserver) Option {
	return func(c *Client) {
		if obs != nil {
			c.budgetObserver = obs
		}
	}
}

// WithHTTPClient replaces the default http.Client (90s timeout). Mainly
// for tests that need to swap in a server-side fixture's transport.
// Marks the client as caller-supplied so WithTimeout won't mutate it,
// regardless of option order.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
			c.httpClientSupplied = true
		}
	}
}

// WithTimeout overrides the default 90s HTTP timeout. Applies ONLY to
// the adapter's default http.Client — caller-supplied clients (via
// WithHTTPClient) are left alone, regardless of option order. Pass
// nothing to keep the default.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 && !c.httpClientSupplied {
			c.httpClient.Timeout = d
		}
	}
}

// WithPersistBackoffs overrides the retry schedule for
// PersistToolResults. Mainly for tests that want zero-delay retries.
// Pass a slice where the first element is the initial-attempt delay
// (typically 0) and subsequent elements are inter-attempt delays. The
// caller's slice is copied so later mutation can't change retry
// behavior post-construction. Empty slices are rejected (would
// silently drop persist — R1 finding #1).
func WithPersistBackoffs(backoffs []time.Duration) Option {
	return func(c *Client) {
		if len(backoffs) > 0 {
			c.persistBackoffs = append([]time.Duration(nil), backoffs...)
		}
	}
}

// NewClient constructs a memapi adapter. baseURL is the memory-api root
// (e.g. "https://memory.example.com" — the adapter appends /v1/chat/send
// itself). apiKey is the salem-engine service-account key passed as a
// Bearer token. Both are required; panics on empty.
//
// Apply options to tune timeout, swap the http.Client, or override the
// persist retry schedule.
func NewClient(baseURL, apiKey string, opts ...Option) *Client {
	if baseURL == "" {
		panic("memapi: NewClient requires a non-empty baseURL")
	}
	if apiKey == "" {
		panic("memapi: NewClient requires a non-empty apiKey")
	}
	c := &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		httpClient: &http.Client{Timeout: DefaultTimeout},
		// Copy the package-default slice so a Client's backoffs are
		// always its own — defense against accidental mutation of the
		// package-level default and against WithPersistBackoffs
		// aliasing (R1 finding #2).
		persistBackoffs: append([]time.Duration(nil), defaultPersistBackoffs...),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// --- wire types -----------------------------------------------------------

// chatRequest is the /v1/chat/send body. Mirrors v1's chatSendRequest
// minus the from_agent field (the API enforces from_agent ==
// authenticated agent for non-admin sessions).
type chatRequest struct {
	ToAgents        []string     `json:"to_agents"`
	Message         string       `json:"message,omitempty"`
	ToolsOffered    []apiTool    `json:"tools_offered,omitempty"`
	ToolCallResults []toolResult `json:"tool_call_results,omitempty"`
	PersistOnly     bool         `json:"persist_only,omitempty"`
	SceneID         string       `json:"scene_id,omitempty"`
	// ConversationID is the engine's narrative-beat scene id — the stable
	// grouping key the admin chat viewer collapses a whole exchange under
	// (distinct from the per-tick scene_id). Omitted when empty. ZBBS-HOME-397.
	ConversationID string `json:"conversation_id,omitempty"`
	// EphemeralContext (lean sim-history): per-tick affordances / world-state
	// the API attaches to the current turn but never persists. Sent on every
	// Complete; absent on persist-only calls (no perception).
	EphemeralContext string `json:"ephemeral_context,omitempty"`
	// StableContext (LLM-501): per-actor daily-stable identity context the API
	// appends to the provider-cached system prompt instead of the volatile
	// user turn. Never persisted, same gate as ephemeral_context.
	StableContext string `json:"stable_context,omitempty"`
	// NearbyPeople names the people whose relationship files the API puts in
	// this turn as the NPC's Impressions. Never persisted, same gate as
	// ephemeral_context. The API ignores a field it does not know, so a rename
	// on one side loses the Impressions with no error: the tests on both sides
	// pin the name. LLM-1324.
	NearbyPeople []string `json:"nearby_people,omitempty"`
	// SimActorID / SimActorName identify the in-world actor this turn is made on
	// behalf of, so memory-api can attribute a shared-VA (salem-vendor) turn to a
	// specific character instead of only the switchboard agent. Omitted when the
	// call acts on behalf of no single actor (village-level cascades). LLM-236.
	SimActorID   string `json:"sim_actor_id,omitempty"`
	SimActorName string `json:"sim_actor_name,omitempty"`
	// HistoryScope "scene" tells memory-api to replay only this scene's chat
	// history for the target VA (LLM-687). Omitted for every other call, which
	// keeps the agent-pair history. Set by Complete from the sceneScoped classifier.
	HistoryScope string `json:"history_scope,omitempty"`
	Wait         bool   `json:"wait"`
}

// apiTool is the neutral tool spec sent in tools_offered. parameters is
// passed through opaquely — the engine's tool registry produces the
// provider-shaped JSON schema and the adapter must not re-shape it.
type apiTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// toolResult is one engine-side answer to a tool the model called.
type toolResult struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

// chatResponse is the /v1/chat/send response when wait=true. The route
// also returns from_agent / to_agents / sent_at, but the adapter only
// needs the reply.
type chatResponse struct {
	Reply *replyPayload `json:"reply"`
}

type replyPayload struct {
	Text      string        `json:"text"`
	ToolCalls []apiToolCall `json:"tool_calls"`
}

type apiToolCall struct {
	ID    string                 `json:"id"`
	Name  string                 `json:"name"`
	Input map[string]interface{} `json:"input"`
}

// statusError is the internal HTTP-status-bearing error used to drive
// retry decisions in PersistToolResults. Translated to *llm.Error at
// the public boundary (Complete and PersistToolResults both wrap).
type statusError struct {
	status int
	body   string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("memapi: status %d: %s", e.status, truncate(e.body, 200))
}

// --- Complete -------------------------------------------------------------

// Complete implements llm.Client. Builds the chatRequest from the
// trailing turn in req.Messages (see package doc for the turn-extraction
// rule), POSTs to /v1/chat/send with wait=true, and maps the response
// into llm.Response.
func (c *Client) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	// Stamp the call's start before any I/O: on success it is handed to the
	// budget observer so a stale in-flight success cannot clear a cap a newer
	// concurrent request recorded while this one was in flight (LLM-513).
	callStart := time.Now()
	if req.Model == "" {
		return llm.Response{}, &llm.Error{
			Class:   llm.ErrorMalformed,
			Message: "memapi: req.Model required (maps to to_agents)",
		}
	}

	message, results, err := extractTurn(req.Messages)
	if err != nil {
		return llm.Response{}, &llm.Error{
			Class:   llm.ErrorMalformed,
			Message: "memapi: extract turn: " + err.Error(),
		}
	}

	historyScope := ""
	if c.sceneScoped != nil && c.sceneScoped(req.Model) {
		historyScope = historyScopeScene
	}

	body, err := json.Marshal(chatRequest{
		ToAgents:         []string{req.Model},
		Message:          message,
		ToolsOffered:     toAPITools(req.Tools),
		ToolCallResults:  results,
		SceneID:          req.SceneID,
		ConversationID:   req.ConversationID,
		EphemeralContext: req.EphemeralContext,
		StableContext:    req.StableContext,
		NearbyPeople:     req.NearbyPeople,
		SimActorID:       req.SimActorID,
		SimActorName:     req.SimActorName,
		HistoryScope:     historyScope,
		Wait:             true,
	})
	if err != nil {
		return llm.Response{}, &llm.Error{
			Class:   llm.ErrorMalformed,
			Message: "memapi: marshal request: " + err.Error(),
			Cause:   err,
		}
	}

	respBytes, err := c.post(ctx, "/v1/chat/send", body)
	if err != nil {
		llmErr := toLLMError(ctx, err)
		// Budget-exhaustion alarm feed (LLM-513): a 402 refusal caps this VA.
		// Any OTHER error leaves the cap state untouched — it says nothing
		// about the budget gate (a 429 cooldown is checked before it upstream,
		// and a transport error never reached it), so it must neither set nor
		// clear the cap.
		if c.budgetObserver != nil {
			var e *llm.Error
			if errors.As(llmErr, &e) && e.Class == llm.ErrorBudgetExceeded {
				c.budgetObserver.RecordBudgetExceeded(req.Model, time.Now(), e.Message)
			}
		}
		return llm.Response{}, llmErr
	}

	// A clean reply means the budget gate passed, so clear any prior cap on this
	// VA — that is what lets the alarm self-heal once the rolling window resets
	// or the limit is raised (LLM-513). A malformed 200 does not clear (parse
	// error below), which is conservative: only a definite success un-caps.
	resp, err := parseChatResponse(respBytes)
	if err == nil && c.budgetObserver != nil {
		c.budgetObserver.RecordBudgetOK(req.Model, callStart)
	}
	return resp, err
}

// --- KeepCache ------------------------------------------------------------

// keepCacheRequest is the /v1/chat/keep-cache body. The API builds the prompt
// from the scene's history, so only what it does not keep is sent.
type keepCacheRequest struct {
	ToAgent string `json:"to_agent"`
	SceneID string `json:"scene_id"`
	// WithinMs is a length and not a time of day: the clocks can differ.
	WithinMs      int64     `json:"within_ms"`
	ToolsOffered  []apiTool `json:"tools_offered"`
	StableContext string    `json:"stable_context,omitempty"`
	SimActorID    string    `json:"sim_actor_id,omitempty"`
	SimActorName  string    `json:"sim_actor_name,omitempty"`
}

type keepCacheResponse struct {
	Kept          bool    `json:"kept"`
	Reason        string  `json:"reason"`
	ReadTokens    float64 `json:"read_tokens"`
	WrittenTokens float64 `json:"written_tokens"`
}

// KeepCache implements llm.CacheKeeper with POST /v1/chat/keep-cache. An API
// that is older than the route answers 404, which is llm.ErrorMalformed like
// every other 4xx.
func (c *Client) KeepCache(ctx context.Context, req llm.Request, within time.Duration) (llm.CacheKept, error) {
	body, err := json.Marshal(keepCacheRequest{
		ToAgent:       req.Model,
		SceneID:       req.SceneID,
		WithinMs:      max(within.Milliseconds(), 0),
		ToolsOffered:  toAPITools(req.Tools),
		StableContext: req.StableContext,
		SimActorID:    req.SimActorID,
		SimActorName:  req.SimActorName,
	})
	if err != nil {
		return llm.CacheKept{}, &llm.Error{Class: llm.ErrorMalformed, Message: "memapi: marshal keep-cache request: " + err.Error(), Cause: err}
	}
	respBytes, err := c.post(ctx, "/v1/chat/keep-cache", body)
	if err != nil {
		return llm.CacheKept{}, toLLMError(ctx, err)
	}
	var resp keepCacheResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		return llm.CacheKept{}, &llm.Error{Class: llm.ErrorMalformed, Message: "memapi: parse keep-cache response: " + err.Error(), Cause: err}
	}
	return llm.CacheKept(resp), nil
}

// --- PersistToolResults ---------------------------------------------------

// PersistToolResults implements llm.ToolResultPersister. Writes the
// tool-result rows to memory-api history without firing a follow-up
// LLM call. Used by the harness after a terminal-class tool fires —
// see package doc for the orphan-tool_use story.
//
// Retry: 5xx + transport failures retry on c.persistBackoffs; other
// 4xx (caller-side bug) bail immediately. ctx cancellation bails too.
func (c *Client) PersistToolResults(ctx context.Context, req llm.PersistRequest) error {
	if req.Model == "" {
		return &llm.Error{
			Class:   llm.ErrorMalformed,
			Message: "memapi: PersistRequest.Model required",
		}
	}
	if len(req.Results) == 0 {
		return &llm.Error{
			Class:   llm.ErrorMalformed,
			Message: "memapi: PersistRequest.Results must be non-empty",
		}
	}

	body, err := json.Marshal(chatRequest{
		ToAgents:        []string{req.Model},
		ToolCallResults: toWireResults(req.Results),
		PersistOnly:     true,
		SceneID:         req.SceneID,
		ConversationID:  req.ConversationID,
		Wait:            false,
	})
	if err != nil {
		return &llm.Error{
			Class:   llm.ErrorMalformed,
			Message: "memapi: marshal persist request: " + err.Error(),
			Cause:   err,
		}
	}

	var lastErr error
	for _, delay := range c.persistBackoffs {
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return ctxErr(ctx)
			}
		}
		_, err := c.post(ctx, "/v1/chat/send", body)
		if err == nil {
			return nil
		}
		lastErr = err
		// 4xx other than 429 — bail.
		var se *statusError
		if errors.As(err, &se) && se.status >= 400 && se.status < 500 && se.status != 429 {
			return toLLMError(ctx, err)
		}
	}
	return toLLMError(ctx, lastErr)
}

// --- SearchMemory ---------------------------------------------------------

// searchMemoryRequest is the /v1/memory/search body. namespace scopes the
// search to a single agent's memory — recall passes the acting NPC's own
// namespace, never "*". SlugPrefix (LLM-356) narrows below the namespace to
// source_files under a prefix; omitempty so an empty prefix sends no field and
// the endpoint searches the whole namespace (its pre-LLM-355 behavior).
type searchMemoryRequest struct {
	Query      string `json:"query"`
	Namespace  string `json:"namespace"`
	SlugPrefix string `json:"slug_prefix,omitempty"`
	Limit      int    `json:"limit"`
	// Village and HomeOnly keep what a villager has from other villages apart from home
	// (LLM-1548). One of the two at most, or it is a 400.
	Village  string `json:"village,omitempty"`
	HomeOnly bool   `json:"home_only,omitempty"`
	// NoAccessStamp asks the API not to mark the returned notes as read
	// (LLM-1374). An API that does not know the field ignores it and marks them.
	NoAccessStamp bool `json:"no_access_stamp,omitempty"`
}

// searchMemoryHitWire is one note-grouped result on the wire. Mirrors v1's
// searchMemoryHit (engine/agent_client.go). Decoded into llm.MemoryHit.
type searchMemoryHitWire struct {
	SourceFile string   `json:"source_file"`
	Heading    string   `json:"heading"`
	ChunkText  string   `json:"chunk_text"`
	Namespace  string   `json:"namespace"`
	Similarity float64  `json:"similarity"`
	ChunkCount flexInt  `json:"chunk_count"`
	CreatedAt  flexTime `json:"created_at"`
}

// flexInt decodes a JSON integer OR a JSON string that wraps one. The memory-api
// serializes chunk_count as a quoted string ("2") in some responses; a plain int
// field then fails the WHOLE search decode, so every visitor/NPC recall came back
// empty (LLM-379). Be liberal here: accept both shapes, treat empty/null as 0.
type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || string(b) == "null" {
		*f = 0
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		if s == "" {
			*f = 0
			return nil
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return fmt.Errorf("chunk_count %q: %w", s, err)
		}
		*f = flexInt(n)
		return nil
	}
	var n int
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexInt(n)
	return nil
}

// flexTime decodes an ISO-8601/RFC3339 timestamp string, treating null,
// empty, absent, or unparseable values as the zero time ("unknown") rather
// than an error. Same liberal-decode rationale as flexInt: created_at is
// nice-to-have age context (LLM-390), and a strict field would fail the WHOLE
// search decode and blank every recall — the exact LLM-379 failure mode.
type flexTime time.Time

func (f *flexTime) UnmarshalJSON(b []byte) error {
	*f = flexTime(time.Time{})
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return nil
	}
	if s == "" {
		return nil
	}
	// The producer is Express res.json serializing a pg Date via
	// Date.toISOString() — always "YYYY-MM-DDTHH:mm:ss.sssZ". RFC3339Nano
	// parses that exactly (and tolerates any fractional-second width).
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil
	}
	*f = flexTime(t)
	return nil
}

type searchMemoryResponse struct {
	Results []searchMemoryHitWire `json:"results"`
	// Mode is "vector", or searchModeKeyword when the API could not embed the
	// query and matched words instead.
	Mode string `json:"mode"`
}

const searchModeKeyword = "keyword"

// SearchMemory implements llm.MemorySearcher. POSTs /v1/memory/search scoped
// to a single namespace with the salem-engine API key — the port of v1's
// npcChatClient.searchMemory. The recall observation tool is the only caller
// (SearchOwnNotes is the engine's own search). An empty result set is returned as an empty slice, not an error.
//
// Errors carry no llm.Error classification (unlike Complete): recall's
// ObservationFn turns any error into an in-character "the memory wouldn't
// come" tool result, so the caller only needs to know success-vs-failure.
func (c *Client) SearchMemory(ctx context.Context, s llm.MemorySearch) ([]llm.MemoryHit, error) {
	hits, _, err := c.searchMemory(ctx, searchMemoryRequest{Query: s.Query, Namespace: s.Namespace, SlugPrefix: s.SlugPrefix, Limit: s.Limit, Village: s.Village, HomeOnly: s.Village == ""})
	return hits, err
}

// SearchOwnNotes implements llm.OwnNotesSearcher: the same search, with the
// notes not marked as read, and no hits when the API only matched words.
func (c *Client) SearchOwnNotes(ctx context.Context, namespace, query, slugPrefix string, limit int) ([]llm.MemoryHit, error) {
	hits, mode, err := c.searchMemory(ctx, searchMemoryRequest{Query: query, Namespace: namespace, SlugPrefix: slugPrefix, Limit: limit, NoAccessStamp: true})
	if err != nil || mode == searchModeKeyword {
		return nil, err
	}
	return hits, nil
}

// searchMemory posts one search and returns its hits and its mode.
func (c *Client) searchMemory(ctx context.Context, req searchMemoryRequest) ([]llm.MemoryHit, string, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, "", fmt.Errorf("memapi: marshal search request: %w", err)
	}
	respBytes, err := c.post(ctx, "/v1/memory/search", body)
	if err != nil {
		return nil, "", fmt.Errorf("memapi: search: %w", err)
	}
	var resp searchMemoryResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		return nil, "", fmt.Errorf("memapi: parse search response: %w", err)
	}
	hits := make([]llm.MemoryHit, 0, len(resp.Results))
	for _, h := range resp.Results {
		hits = append(hits, llm.MemoryHit{
			SourceFile: h.SourceFile,
			Heading:    h.Heading,
			ChunkText:  h.ChunkText,
			Namespace:  h.Namespace,
			Similarity: h.Similarity,
			ChunkCount: int(h.ChunkCount),
			CreatedAt:  time.Time(h.CreatedAt),
		})
	}
	return hits, resp.Mode, nil
}

// --- Note I/O (memorize) --------------------------------------------------

// saveNoteRequest is the /v1/documents/save body. Upsert is always true for the
// memorize path — re-memorizing the same (date, topic) revises the note in
// place. Metadata carries cognitive_type, which selects the note's search-decay
// half-life server-side.
type saveNoteRequest struct {
	Namespace string         `json:"namespace"`
	Slug      string         `json:"slug"`
	Title     string         `json:"title"`
	Content   string         `json:"content"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	Upsert    bool           `json:"upsert"`
}

// SaveNote implements llm.MemoryWriter. POSTs /v1/documents/save with upsert,
// which auto-indexes the note for search (documents.js ingestContent) and makes
// it browsable in the admin UI. The response body (the saved doc) is unused —
// memorize needs only success-vs-failure.
func (c *Client) SaveNote(ctx context.Context, namespace, slug, title, content, cognitiveType string) error {
	req := saveNoteRequest{
		Namespace: namespace,
		Slug:      slug,
		Title:     title,
		Content:   content,
		Upsert:    true,
	}
	if cognitiveType != "" {
		req.Metadata = map[string]any{"cognitive_type": cognitiveType}
	}
	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("memapi: marshal save request: %w", err)
	}
	if _, err := c.post(ctx, "/v1/documents/save", body); err != nil {
		return fmt.Errorf("memapi: save note: %w", err)
	}
	return nil
}

// listNotesRequest is the /v1/documents/list body. prefix lists a "directory"
// of slugs; memorize passes the NPC's "<name>/memory/" prefix to enumerate only
// its own memories (not dreams or impressions) for the prune step.
type listNotesRequest struct {
	Namespace string `json:"namespace"`
	Prefix    string `json:"prefix,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

// noteMetaWire is one row of the /v1/documents/list response. LastAccessed is a
// pointer because it is null until the note is first read/recalled (LLM-355).
type noteMetaWire struct {
	Slug         string     `json:"slug"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	LastAccessed *time.Time `json:"last_accessed"`
}

type listNotesResponse struct {
	Notes []noteMetaWire `json:"notes"`
}

// ListNotes implements llm.MemoryWriter. POSTs /v1/documents/list scoped to a
// slug prefix. A high limit is passed so the prune step sees the whole set (an
// NPC's memory cap is small); the server default (50) could hide notes past it.
func (c *Client) ListNotes(ctx context.Context, namespace, slugPrefix string) ([]llm.NoteMeta, error) {
	body, err := json.Marshal(listNotesRequest{Namespace: namespace, Prefix: slugPrefix, Limit: listNotesPageSize})
	if err != nil {
		return nil, fmt.Errorf("memapi: marshal list request: %w", err)
	}
	respBytes, err := c.post(ctx, "/v1/documents/list", body)
	if err != nil {
		return nil, fmt.Errorf("memapi: list notes: %w", err)
	}
	var resp listNotesResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		return nil, fmt.Errorf("memapi: parse list response: %w", err)
	}
	notes := make([]llm.NoteMeta, 0, len(resp.Notes))
	for _, n := range resp.Notes {
		meta := llm.NoteMeta{Slug: n.Slug, CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt}
		if n.LastAccessed != nil {
			meta.LastAccessed = *n.LastAccessed
		}
		notes = append(notes, meta)
	}
	return notes, nil
}

// listNotesPageSize caps the prune enumeration. Well above any per-NPC memory
// cap so the whole memory set comes back in one page.
const listNotesPageSize = 500

// deleteNoteRequest is the /v1/documents/delete body. The delete is a soft
// delete server-side — the note stops surfacing in search but stays in the
// admin UI.
type deleteNoteRequest struct {
	Namespace string `json:"namespace"`
	Slug      string `json:"slug"`
}

// DeleteNote implements llm.MemoryWriter. POSTs /v1/documents/delete (soft).
func (c *Client) DeleteNote(ctx context.Context, namespace, slug string) error {
	body, err := json.Marshal(deleteNoteRequest{Namespace: namespace, Slug: slug})
	if err != nil {
		return fmt.Errorf("memapi: marshal delete request: %w", err)
	}
	if _, err := c.post(ctx, "/v1/documents/delete", body); err != nil {
		return fmt.Errorf("memapi: delete note: %w", err)
	}
	return nil
}

// --- FetchRateLimits ------------------------------------------------------

// RateLimit is one agent's effective rate-limit config as resolved by
// memory-api (LLM-156): the global config-table defaults merged with the
// agent's per-agent override. The engine paces per-agent tick emission to stay
// under Limit within WindowMS, so a shared VA never bursts into its CooldownMS
// lockout. Window/cooldown are milliseconds — the unit the limiter enforces, so
// the engine never paces against a rounded second.
type RateLimit struct {
	Limit      int
	WindowMS   int
	CooldownMS int
}

// rateLimitRequest / rateLimitResponse mirror POST /v1/agent/rate-limit.
type rateLimitRequest struct {
	Agents []string `json:"agents"`
}

type rateLimitWire struct {
	Limit      int `json:"limit"`
	WindowMS   int `json:"window_ms"`
	CooldownMS int `json:"cooldown_ms"`
}

type rateLimitResponse struct {
	Limits map[string]rateLimitWire `json:"limits"`
}

// FetchRateLimits resolves the effective per-agent rate limit for each VA slug
// via POST /v1/agent/rate-limit. Called once at engine startup so the reactor
// can pace per-agent tick emission under the cap memory-api enforces (LLM-156).
// Returns a map keyed by slug; slugs the server omits are simply absent (the
// caller leaves them ungated). An empty input returns an empty map, no call.
func (c *Client) FetchRateLimits(ctx context.Context, agents []string) (map[string]RateLimit, error) {
	if len(agents) == 0 {
		return map[string]RateLimit{}, nil
	}
	body, err := json.Marshal(rateLimitRequest{Agents: agents})
	if err != nil {
		return nil, fmt.Errorf("memapi: marshal rate-limit request: %w", err)
	}
	respBytes, err := c.post(ctx, "/v1/agent/rate-limit", body)
	if err != nil {
		return nil, fmt.Errorf("memapi: rate-limit: %w", err)
	}
	var resp rateLimitResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		return nil, fmt.Errorf("memapi: parse rate-limit response: %w", err)
	}
	out := make(map[string]RateLimit, len(resp.Limits))
	for slug, e := range resp.Limits {
		out[slug] = RateLimit{
			Limit:      e.Limit,
			WindowMS:   e.WindowMS,
			CooldownMS: e.CooldownMS,
		}
	}
	return out, nil
}

// --- SynthesizeSoul -------------------------------------------------------

// soulRequest is the /v1/sim/soul body. Mirrors llm.SoulRequest; current_soul
// and day are omitempty (empty on a first run / when no day label is supplied).
type soulRequest struct {
	CharacterDescription string `json:"character_description"`
	CurrentSoul          string `json:"current_soul,omitempty"`
	DaySnapshot          string `json:"day_snapshot"`
	Day                  string `json:"day,omitempty"`
}

// soulResponse is the /v1/sim/soul response. text is the synthesized soul (or
// "" when the endpoint rejected the model output); rejected names the reason
// when text is empty (empty-reply / reasoning-preamble) — carried for logging
// but not required by the caller.
type soulResponse struct {
	Text     string `json:"text"`
	Rejected string `json:"rejected,omitempty"`
}

// SynthesizeSoul synthesizes a shared-NPC soul from engine-assembled material
// via POST /v1/sim/soul (LLM-199). Unlike Complete, this does NOT route to the
// actor's own VA: the endpoint resolves and invokes the system-owned
// dream-sim-soul agent server-side — the engine holds no session for it — and
// returns the prose.
//
// Returns the synthesized text, or "" (with no error) when the model produced
// nothing usable (the endpoint's empty-reply / reasoning-preamble rejection),
// which the caller treats as "keep the prior soul." Errors carry no llm.Error
// classification (like SearchMemory): the narrative sweep logs + skips on any
// failure and retries on its next pass, so it only needs success-vs-failure.
func (c *Client) SynthesizeSoul(ctx context.Context, req llm.SoulRequest) (string, error) {
	body, err := json.Marshal(soulRequest{
		CharacterDescription: req.CharacterDescription,
		CurrentSoul:          req.CurrentSoul,
		DaySnapshot:          req.DaySnapshot,
		Day:                  req.Day,
	})
	if err != nil {
		return "", fmt.Errorf("memapi: marshal soul request: %w", err)
	}
	respBytes, err := c.post(ctx, "/v1/sim/soul", body)
	if err != nil {
		return "", fmt.Errorf("memapi: soul: %w", err)
	}
	var resp soulResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		return "", fmt.Errorf("memapi: parse soul response: %w", err)
	}
	return resp.Text, nil
}

// --- HTTP plumbing --------------------------------------------------------

// post issues a POST to baseURL+path with the given JSON body. Returns
// the response body on 2xx; an error otherwise. Errors are typed:
// statusError for non-2xx, context errors for ctx cancellation, or raw
// errors for transport failures. The caller wraps via toLLMError.
//
// path is parameterized so the chat endpoints (/v1/chat/send) and the
// memory-search endpoint (/v1/memory/search, ZBBS-WORK-321) share the same
// auth + status + transport handling.
func (c *Client) post(ctx context.Context, path string, body []byte) ([]byte, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		// http.Client.Do returns ctx errors as the cause inside a
		// url.Error — Classify walks errors.Is to find them, so we
		// just propagate and let the public boundary classify.
		return nil, fmt.Errorf("http: %w", err)
	}
	defer resp.Body.Close()

	respBytes, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		// Surface body-read failures as transport — not malformed.
		// A partial 2xx body parsed by parseChatResponse would
		// otherwise be reported as Malformed when the real cause is
		// network/transport (R1 finding #4).
		return nil, fmt.Errorf("read response body: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &statusError{status: resp.StatusCode, body: string(respBytes)}
	}
	return respBytes, nil
}

// --- turn extraction ------------------------------------------------------

// extractTurn pulls the new-turn payload out of req.Messages. Returns
// either a non-empty message string (with empty results) or a non-empty
// results slice (with empty message). Errors only on malformed input
// (no user message, tool message missing call ID).
//
// Algorithm:
//
//  1. Walk back from the tail counting trailing tool messages. If
//     n > 0, those n tools are the new turn → tool_call_results.
//
//  2. Otherwise, find the LAST user message. Concatenate all
//     preceding system messages (in order) with "\n\n" separators
//     between them and the user content. That string is the
//     `message` field. salem-generic has blank startup_instructions
//     so the engine pushes the full prompt this way.
func extractTurn(messages []llm.Message) (message string, results []toolResult, err error) {
	if len(messages) == 0 {
		return "", nil, errors.New("messages is empty")
	}

	// Count trailing tool messages.
	trailing := 0
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != llm.RoleTool {
			break
		}
		trailing++
	}

	if trailing > 0 {
		results = make([]toolResult, 0, trailing)
		for i := len(messages) - trailing; i < len(messages); i++ {
			m := messages[i]
			if m.ToolCallID == "" {
				return "", nil, fmt.Errorf("tool message at index %d missing ToolCallID", i)
			}
			results = append(results, toolResult{ID: m.ToolCallID, Content: m.Content})
		}
		return "", results, nil
	}

	// Find the last user message.
	lastUser := -1
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == llm.RoleUser {
			lastUser = i
			break
		}
	}
	if lastUser < 0 {
		return "", nil, errors.New("no user message in transcript")
	}

	// Collect preceding system messages (in original order) and the
	// last user message.
	parts := make([]string, 0, 2)
	for i := 0; i < lastUser; i++ {
		if messages[i].Role == llm.RoleSystem {
			parts = append(parts, messages[i].Content)
		}
	}
	parts = append(parts, messages[lastUser].Content)
	return strings.Join(parts, "\n\n"), nil, nil
}

// --- helpers --------------------------------------------------------------

// toAPITools maps the engine's ToolSpec slice to the API's apiTool
// slice. Schema bytes pass through opaquely as parameters.
func toAPITools(tools []llm.ToolSpec) []apiTool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]apiTool, len(tools))
	for i, t := range tools {
		out[i] = apiTool{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.Schema,
		}
	}
	return out
}

// toWireResults maps the engine's ToolResult slice to the wire shape.
// Same struct fields; separated to keep public llm.ToolResult and
// wire-format toolResult independently evolvable.
func toWireResults(rs []llm.ToolResult) []toolResult {
	if len(rs) == 0 {
		return nil
	}
	out := make([]toolResult, len(rs))
	for i, r := range rs {
		out[i] = toolResult{ID: r.ID, Content: r.Content}
	}
	return out
}

// parseChatResponse unmarshals a 2xx body and maps it into llm.Response.
// Returns *llm.Error on parse failure or missing reply field.
func parseChatResponse(respBytes []byte) (llm.Response, error) {
	var out chatResponse
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return llm.Response{}, &llm.Error{
			Class:   llm.ErrorMalformed,
			Message: fmt.Sprintf("memapi: parse response: %v (body=%q)", err, truncate(string(respBytes), 500)),
			Cause:   err,
		}
	}
	if out.Reply == nil {
		// wait=true should always return reply; if it doesn't, the
		// route's no-reply-pending path tripped (multi-recipient or
		// non-VA target) — caller-side bug.
		return llm.Response{}, &llm.Error{
			Class:   llm.ErrorMalformed,
			Message: fmt.Sprintf("memapi: response missing reply field (body=%q)", truncate(string(respBytes), 500)),
		}
	}

	response := llm.Response{Content: out.Reply.Text}
	for i, tc := range out.Reply.ToolCalls {
		// Normalize missing/null input to an empty object. memory-api
		// may emit `"input": null` (or omit it) for zero-arg tools;
		// most tool-arg parsers expect an object and choke on null
		// (R1 finding #5). The empty-object normalization is
		// downstream-friendly and the registry's DisallowUnknownFields
		// decode handles `{}` cleanly.
		input := tc.Input
		if input == nil {
			input = map[string]interface{}{}
		}
		args, err := json.Marshal(input)
		if err != nil {
			return llm.Response{}, &llm.Error{
				Class:   llm.ErrorMalformed,
				Message: fmt.Sprintf("memapi: remarshal tool_call[%d].input: %v", i, err),
				Cause:   err,
			}
		}
		response.ToolCalls = append(response.ToolCalls, llm.RawToolCall{
			ID:        tc.ID,
			Index:     i,
			Name:      tc.Name,
			Arguments: args,
		})
	}
	return response, nil
}

// toLLMError maps an internal post()-or-deeper error into a typed
// *llm.Error suitable for return at the public Complete /
// PersistToolResults boundary. Classification table per package doc.
func toLLMError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	// Already typed — pass through.
	var typed *llm.Error
	if errors.As(err, &typed) {
		return typed
	}
	// Status-bearing — split 429/4xx/5xx.
	var se *statusError
	if errors.As(err, &se) {
		class := llm.ErrorTransport
		if se.status == 429 {
			// memory-api rejects calls to a VA in rate-limit cooldown
			// with 429 (ZBBS-WORK-404). Not a caller-side bug and not
			// model output — classify honestly so telemetry doesn't
			// book cooldown windows as malformed.
			class = llm.ErrorRateLimited
		} else if se.status == 402 {
			// memory-api rejects calls to a VA that has exhausted its
			// configured daily/monthly cost budget with 402 (LLM-513).
			// Like the 429 cooldown the model never ran, so it earns its
			// own class instead of the generic 4xx malformed — and it is
			// what drives the engine's budget-exhaustion alarm.
			class = llm.ErrorBudgetExceeded
		} else if se.status >= 400 && se.status < 500 {
			class = llm.ErrorMalformed
		}
		return &llm.Error{
			Class:   class,
			Message: se.Error(),
			Cause:   err,
		}
	}
	// The caller's context ended. The error alone does not tell: the http.Client's own
	// timeout also reads as context.DeadlineExceeded, and that is a server that did not
	// answer, not an engine that shuts down (LLM-1369).
	if ctx.Err() != nil {
		return &llm.Error{
			Class:   llm.ErrorContextCancelled,
			Message: "memapi: " + err.Error(),
			Cause:   err,
		}
	}
	// Catch-all — transport.
	return &llm.Error{
		Class:   llm.ErrorTransport,
		Message: "memapi: " + err.Error(),
		Cause:   err,
	}
}

// ctxErr wraps ctx.Err() in *llm.Error with ContextCancelled class.
// Used inside the persist retry loop where we explicitly observe
// ctx.Done() between attempts.
func ctxErr(ctx context.Context) error {
	return &llm.Error{
		Class:   llm.ErrorContextCancelled,
		Message: "memapi: ctx cancelled during persist retry",
		Cause:   ctx.Err(),
	}
}

// truncate returns s capped at n bytes. Used in error messages to keep
// arbitrary upstream response bodies from blowing up logs.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// readNoteRequest is the /v1/documents/read body.
type readNoteRequest struct {
	Namespace string `json:"namespace"`
	Slug      string `json:"slug"`
}

type readNoteResponse struct {
	Content string `json:"content"`
}

// ReadNote returns a note's content, or found=false when the note does not
// exist (the route answers 404). Used by the court runner to load the
// magistrate's bench book (LLM-695).
func (c *Client) ReadNote(ctx context.Context, namespace, slug string) (string, bool, error) {
	body, err := json.Marshal(readNoteRequest{Namespace: namespace, Slug: slug})
	if err != nil {
		return "", false, fmt.Errorf("memapi: marshal read request: %w", err)
	}
	respBytes, err := c.post(ctx, "/v1/documents/read", body)
	if err != nil {
		var se *statusError
		if errors.As(err, &se) && se.status == http.StatusNotFound {
			return "", false, nil
		}
		return "", false, fmt.Errorf("memapi: read note: %w", err)
	}
	var resp readNoteResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		return "", false, fmt.Errorf("memapi: parse read response: %w", err)
	}
	return resp.Content, true, nil
}

// sendMailRequest is the /v1/mail/send body. The sender is left out: the API then takes the
// account that the key belongs to, which is salem-engine.
type sendMailRequest struct {
	ToAgent string `json:"to_agent"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// SendMail sends mail from the engine's own account to another agent (LLM-1319). An error
// does not prove that the mail was not sent: the answer can be lost on its way back.
func (c *Client) SendMail(ctx context.Context, to, subject, body string) error {
	raw, err := json.Marshal(sendMailRequest{ToAgent: to, Subject: subject, Body: body})
	if err != nil {
		return fmt.Errorf("memapi: marshal mail request: %w", err)
	}
	if _, err := c.post(ctx, "/v1/mail/send", raw); err != nil {
		return fmt.Errorf("memapi: send mail: %w", err)
	}
	return nil
}
