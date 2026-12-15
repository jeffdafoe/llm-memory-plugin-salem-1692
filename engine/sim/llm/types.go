package llm

import (
	"encoding/json"
)

// Standard role labels for Message.Role. Use these constants rather than
// string literals — the Client adapter switches on them when translating
// to the provider's native message shape.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// Request is one LLM completion call. The harness in engine/sim/handlers
// builds it and passes it to Client.Complete.
//
// Messages is the FULL transcript for the current iteration — the harness
// owns the slice and appends to it across iterations within a tick. The
// Client does NOT mutate or persist it; each Complete call is stateless
// from the Client's perspective.
type Request struct {
	// Messages is the full transcript for this iteration. Initial
	// iteration: [system, user(rendered prompt)]. Subsequent iterations
	// append the prior assistant message (with ToolCalls populated) plus
	// one "tool" Message per provider call ID from that assistant message.
	Messages []Message

	// Tools is the list of advertised tool specs (registry entries where
	// Availability == Available). Disabled tools are NOT included — the
	// model never sees them. May be empty if the harness wants a
	// tool-free completion (rare, but legal).
	Tools []ToolSpec

	// Model is the provider's model identifier (e.g. "claude-sonnet-4-6").
	// Empty when the adapter should use its configured default.
	Model string

	// SceneID, when set, identifies the conversation scope for this call.
	// Adapters that support history scoping (memory-api: filters
	// chat_messages by scene_id when loading history for the next VA
	// dispatch) thread this through; adapters that don't ignore it.
	//
	// Single-call cascade consumers (atmosphere, noticeboard) mint a
	// fresh UUID per Complete to isolate one-shot completions from prior
	// runs. Multi-iteration callers (the per-tick harness) mint once at
	// tick start and reuse across iterations so tool_call → tool_result
	// pairs thread within the same scene.
	SceneID string

	// ConversationID, when set, is the engine's narrative-beat scene id
	// (sim.Scene.ID — the cascade/encounter the tick belongs to), distinct
	// from the per-tick SceneID above. It is STABLE across the ticks and the
	// participants of one conversation beat, so adapters that thread it
	// (memory-api: stamps it on the chat rows) let the admin chat viewer
	// group a whole exchange into one collapsible conversation instead of
	// one group per tick. Empty when the tick resolved no scene (a solo
	// deliberation with no active huddle), in which case the row stays
	// ungrouped like companion-mode. ZBBS-HOME-397.
	ConversationID string

	// EphemeralContext, when set, is per-call scratch context (the current
	// tick's affordances / world-state) the adapter attaches to the model's
	// CURRENT turn but does NOT persist into history. It lets the harness keep
	// the durable replayed message lean (felt-state + events) while still
	// giving the model full decision-support every call. Adapters that don't
	// support it ignore it. (memory-api: maps to /chat/send ephemeral_context.)
	// Re-sent on every iteration within a tick so each follow-up call still
	// carries the current options.
	EphemeralContext string

	// StableContext, when set, is the per-actor DAILY-stable identity context
	// (the "## Who you are" soul prose) the adapter appends to the provider-
	// CACHED zone — memory-api puts it in the system prompt — instead of the
	// volatile user turn, so it stops re-billing cold on every call (LLM-501).
	// Like EphemeralContext it is never persisted and is re-sent on every
	// iteration; unlike EphemeralContext its bytes change at most daily (the
	// nightly soul synthesis), which is what makes the provider prefix cache
	// hold. Adapters that don't support it ignore it. (memory-api: maps to
	// /chat/send stable_context.)
	StableContext string

	// NearbyPeople are the display names of the people in the conversation
	// whom the acting NPC knows (perception.Payload.NearbyPeople). The adapter
	// asks the provider side to attach the NPC's own relationship file on each
	// of them to the current turn. Like EphemeralContext it is never persisted
	// and is re-sent on every iteration. Nil for an actor with no such files.
	// (memory-api: maps to /chat/send nearby_people.) LLM-1324.
	NearbyPeople []string

	// SimActorID / SimActorName identify the in-world actor this call is made
	// ON BEHALF OF. A shared switchboard VA (salem-vendor / salem-visitor)
	// backs MANY in-world actors under one agent name, so the logged call row's
	// actor_id (the VA) can't say which character the turn was for — attribution
	// was only recoverable by parsing the perception text. The harness stamps
	// the deliberating actor here; memory-api stores both on the
	// virtual_agent_calls row and surfaces them on /sim/raw-turns (which the
	// umbilical /turns proxy relays). Empty for village-level cascades
	// (atmosphere / noticeboard / narration expansion) that act on behalf of no
	// single actor. SimActorID is the salem engine actor id — opaque to
	// memory-api (stored as TEXT, never joined); SimActorName is the display
	// name (capped at 100 chars server-side). Adapters that don't thread them
	// ignore them. LLM-236.
	SimActorID   string
	SimActorName string
}

// SoulRequest is the input to a shared-NPC soul synthesis call (LLM-199) —
// the contract between the cascade's narrative sweep and the memory-api
// adapter's SynthesizeSoul. Unlike Request, this does NOT route to the actor's
// own VA: the adapter POSTs to /v1/sim/soul, which resolves and invokes the
// system-owned dream-sim-soul agent server-side and returns prose. The engine
// supplies only the material; it holds no session for that agent.
//
// The fields map to the endpoint's section anchors. CharacterDescription is
// the live-composed per-actor seed (name + dwelling + household); CurrentSoul
// is the prior about_me (empty on a first run); DaySnapshot is the day's
// material (recent events + per-peer impressions); Day is an optional
// YYYY-MM-DD label for the snapshot header.
type SoulRequest struct {
	CharacterDescription string
	CurrentSoul          string
	DaySnapshot          string
	Day                  string
}

// ToolResult is one engine-side answer to a tool call the model emitted
// in a prior assistant message. Used by ToolResultPersister to write
// orphaned tool-result rows to history without firing a follow-up LLM
// call (see ToolResultPersister doc for why this matters).
type ToolResult struct {
	// ID matches a prior assistant RawToolCall.ID. The adapter writes
	// one history row per ID so the next assistant turn sees all of
	// them in transcript order.
	ID string

	// Content is the result string the model would have seen as the
	// "tool" message body. Same content the harness already appended to
	// its local transcript; this just persists it provider-side.
	Content string
}

// PersistRequest is the input to ToolResultPersister.PersistToolResults.
// Model + SceneID are scoped the same way Request's are; Results is the
// batch from the assistant message that ended the tick.
type PersistRequest struct {
	// Model routes the persist call to the right VA slug (the API uses
	// it to attribute the rows to the same conversation pair the prior
	// assistant message wrote into). Required.
	Model string

	// SceneID scopes the persisted rows the same way Request.SceneID
	// scopes Complete. Should match the SceneID used on the prior
	// Complete that produced the tool_calls being persisted.
	SceneID string

	// ConversationID is the narrative-beat scene id, threaded through to the
	// persisted rows so a tick's trailing tool-result rows group under the
	// same conversation as its Complete rows. Should match the
	// ConversationID used on that prior Complete. ZBBS-HOME-397.
	ConversationID string

	// Results is the per-call list, ordered to match the model's emit
	// order. Must be non-empty.
	Results []ToolResult
}

// Message is one role-tagged entry in the transcript. Field population
// depends on Role:
//
//   - "system" — Content only
//   - "user" — Content only
//   - "assistant" — Content (may be empty) + ToolCalls (may be empty)
//   - "tool" — Content + ToolCallID (matches a RawToolCall.ID from the
//     prior assistant message)
//
// The Client adapter translates these to the provider's native message
// shape. The harness produces them in this shape and the adapter handles
// any provider-specific re-shaping.
type Message struct {
	Role    string
	Content string

	// ToolCalls is the tool calls emitted by an assistant message. Empty
	// unless Role == "assistant".
	ToolCalls []RawToolCall

	// ToolCallID matches a RawToolCall.ID from the prior assistant
	// message — every "tool" message in the transcript MUST set this so
	// the provider can attribute the result to the right call.
	ToolCallID string
}

// ToolSpec is one advertised tool — what the model sees in its tool list.
// Schema is the raw JSON schema bytes the provider expects (Anthropic's
// "input_schema", OpenAI's "function.parameters"); the registry produces
// it and the Client adapter passes it through opaquely. The Client does
// NOT validate arguments against it — that's the registry's job (3-stage
// parse/validate ownership; see package doc).
type ToolSpec struct {
	Name        string
	Description string
	Schema      json.RawMessage
}

// RawToolCall is one tool call as the model emitted it. Arguments is
// opaque to the Client — provider-format decoded into bytes, but NOT
// validated against any tool schema (that's the registry's job).
//
// ID is the opaque provider call ID (Anthropic's "tool_use_id", OpenAI's
// "tool_call_id"). The harness uses it as the ToolCallID on the
// subsequent "tool" message that returns the result, which is how the
// provider attributes multi-call results under native transcript
// continuation (PR 3d transcript model, §6).
//
// Index is the within-response position of this call (0-based). It is a
// secondary disambiguator — providers should make IDs unique per
// response, but Index gives the harness a stable order to surface
// failures against in case an ID is missing or duplicated.
type RawToolCall struct {
	ID        string
	Index     int
	Name      string
	Arguments json.RawMessage
}

// Response is one LLM completion result. The Client populates all fields
// it can; token counts and StopReason are best-effort and may be zero or
// empty depending on the adapter.
type Response struct {
	// Content is the assistant's textual content. May be empty for
	// tool-only responses; the harness must not assume content presence.
	Content string

	// ToolCalls are ordered as emitted by the provider. Length 0 means
	// the model returned a content-only response (no tool calls); the
	// harness should treat that as a tick-ending event since there's
	// nothing actionable to dispatch.
	ToolCalls []RawToolCall

	// StopReason is the provider's stop reason. Verbatim from the adapter
	// — no normalization. Treat unknown values as "ended-for-some-reason"
	// rather than failing the tick.
	StopReason string

	InputTokens      int
	OutputTokens     int
	CacheReadTokens  int
	CacheWriteTokens int
}
