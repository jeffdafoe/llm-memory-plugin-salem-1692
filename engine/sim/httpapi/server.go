package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/chatlog"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/promptlog"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

// Server serves the read surface for one world. It holds the *sim.World and
// reads world.Published() per request — lock-free, no command channel. Safe
// for concurrent requests: every handler only reads the immutable snapshot.
// Every route requires a valid salem-realm session token (auth); an optional
// event hub (SetEventsHub) adds the authenticated WS /events push channel.
type Server struct {
	settingDefaults map[string]string // admin_settings.go

	world            *sim.World
	auth             Authenticator
	hub              *Hub
	telemetry        *telemetry.RingSink
	prompts          *promptlog.RingSink
	chat             *chatlog.RingSink
	checkpointHealth *sim.CheckpointHealth
	vaBudgetHealth   *sim.VABudgetHealth
	// engineCrash is the crash the previous engine process left behind, read
	// once at boot (LLM-999). Nil when there was none or capture is disabled.
	engineCrash      *sim.EngineCrash
	controlEnabled   bool
	errorLog         *errorRing
	clientLog        *clientErrorRing
	clientLogLimiter *clientLogRateLimiter
	// memoryAPIBaseURL is the llm-memory-api root the /umbilical/turns route
	// proxies raw-LLM-turn queries to (the full turn — system_prompt, token
	// counts, cost, provider status — lives only in memory-api's
	// virtual_agent_calls; the engine never sees the composed system prompt). It
	// forwards the operator's own bearer token there. Empty when unset → the
	// /turns route answers 503. Wired by SetMemoryAPIBaseURL under
	// UMBILICAL_ENABLED, same posture as the rings.
	memoryAPIBaseURL string
	// turnsClient is the HTTP client the /umbilical/turns proxy uses to reach
	// memory-api. Owned by the Server (initialized in NewServer) so it has a
	// bounded timeout and tests can reach an httptest upstream via the same path.
	turnsClient *http.Client
	// transcript reads the durable, complete agent_action_log transcript for one
	// huddle, backing the operator-gated GET /umbilical/transcript route (LLM-35).
	// nil → that route answers 503 (store not wired), the same posture as an unset
	// /turns upstream. Wired by SetTranscriptStore under UMBILICAL_ENABLED.
	transcript HuddleTranscriptStore
	// settlements reads durable accepted settlements off the agent_action_log `paid`
	// beat, backing the operator-gated GET /umbilical/settlements audit route
	// (LLM-105). nil → 503, same posture as transcript. Wired by SetSettlementStore.
	settlements SettlementStore
	// clientEvents stores and reads client-only events reported for statistics
	// (LLM-880), backing POST /client-event and GET /umbilical/client-events. nil
	// → both answer 503. Wired by SetClientEventStore whenever pg is present.
	clientEvents       ClientEventStore
	clientEventLimiter *clientLogRateLimiter
	// pcActionLimiter and pcSpeechLimiter cap each player's actions (LLM-1149,
	// pc_limits.go), pcConnectLimiter the live connections a player opens.
	pcActionLimiter  *clientLogRateLimiter
	pcSpeechLimiter  *clientLogRateLimiter
	pcConnectLimiter *clientLogRateLimiter
	// routeForcer backs the operator-gated POST /umbilical/route control route.
	// It returns a sim.Command that dispatches a schedule-driven NPC route
	// (crier / washerwoman) immediately, bypassing the schedule-window gate. Held
	// as an injected func (set by cmd/engine via SetRouteForcer) so httpapi does
	// not import the cascade package that owns the route builders. Nil when
	// unwired → the /route handler answers 503.
	routeForcer func(attrSlug string, start bool) sim.Command
	// villageLink is the link to other villages (LLM-1543). Nil only in a test.
	villageLink *villagelink.Link
	// hurry is for players who travel (SetTravel, LLM-1552). Nil only in a test: the routes for
	// that are not there then.
	hurry        func()
	saveVillage  func(ctx context.Context) error
	doorLimiter  *clientLogRateLimiter
	doorPatience time.Duration
	// court backs POST /umbilical/court/sit (LLM-695). Nil → 503.
	court CourtSitter
	// recipeWriter backs the operator-gated POST /umbilical/recipe/set control
	// route (LLM-97) — the durable item_recipe upsert. Injected (set by
	// cmd/engine via SetRecipeWriter) so httpapi does not import the pg package.
	// Recipes are reference data with no checkpoint path, so this direct write is
	// the edit's durable half. Nil when unwired → the /recipe/set handler answers
	// 503.
	recipeWriter RecipeWriter
	// spriteWriter backs POST /api/village/pc/outfit (LLM-691) — the durable
	// upsert of a player's outfit sprite. A player route, wired whenever pg is
	// present (Server.SetSpriteWriter). Nil → that route answers 503.
	spriteWriter SpriteWriter
	// outfitMu serializes PC outfit saves (pc/outfit): the durable row write and
	// the world install must land in the same order, or the table and the live
	// catalog end up holding different outfits. Saves are rare and short.
	outfitMu sync.Mutex
	// satisfiesWriter backs the operator-gated POST /umbilical/item/set-satisfies
	// control route (LLM-119) — the durable item_satisfies upsert. Injected (set
	// by cmd/engine via SetSatisfiesWriter) so httpapi does not import the pg
	// package. item_satisfies is reference data with no checkpoint path, so this
	// direct write is the edit's durable half. Nil when unwired → the
	// /item/set-satisfies handler answers 503.
	satisfiesWriter SatisfiesWriter
	// itemKindWriter backs the operator-gated POST /umbilical/item/set control
	// route (LLM-200) — the durable item_kind upsert (the item-definition row:
	// label, category, sort order, capabilities, counting nouns, dwell
	// narration). Injected (set by cmd/engine via SetItemKindWriter) so httpapi
	// does not import the pg package. item_kind is reference data with no
	// checkpoint path, so this direct write is the edit's durable half. Nil when
	// unwired → the /item/set handler answers 503.
	itemKindWriter ItemKindWriter
	// standingRankWriter backs POST /umbilical/story/rank/set (LLM-895): the
	// durable standing_rank threshold write. Nil when unwired → 503.
	standingRankWriter StandingRankWriter
	// rankEditMu serializes a threshold edit's durable write, read-back and
	// live swap, so two edits cannot interleave (LLM-895).
	rankEditMu sync.Mutex
	// terrainWriter stores the land that an admin painted, behind PUT
	// /api/village/terrain (LLM-1489). Nil when unwired → 503.
	terrainWriter TerrainWriter
	// terrainEditMu makes the version check, the durable write and the live swap of
	// one save a single step, so two saves cannot interleave.
	terrainEditMu sync.Mutex
	// terrainBehind: the database has land that the village did not take. Under
	// terrainEditMu.
	terrainBehind bool
	// landGrower stores a growth of the land, and checkpoint saves the village, which taking
	// a growth back needs (LLM-1611). Nil when unwired → those routes answer 503.
	landGrower LandGrower
	checkpoint func(ctx context.Context) error
	// terrainSaveTimeout is defaultTerrainSaveTimeout, except in a test.
	terrainSaveTimeout time.Duration
	// villageMaps draws the village's map and keeps the last picture (LLM-1613).
	villageMaps villagemap.Keeper
	// lookWriter stores texts and the things that show them (LLM-1563), behind POST
	// /umbilical/text/set and /umbilical/object/set-look. Nil when unwired → 503.
	lookWriter LookWriter
	// lookEditMu makes the durable write and the live swap of one edit a single step.
	lookEditMu sync.Mutex
	// assetGeometryWriter backs the admin-gated PATCH /api/assets/{id}/door
	// | /footprint | /stand editor routes (LLM-263) — the durable asset-geometry
	// UPDATE. Injected (set by cmd/engine via SetAssetGeometryWriter) so httpapi
	// does not import the pg package. asset is reference data with no checkpoint
	// path, so this direct write is the edit's durable half. Nil when unwired →
	// those routes answer 503. Unlike the recipe/item writers this is wired
	// whenever pg is present (not only under the umbilical control flag) — it's a
	// player-admin editor route, not an operator route.
	assetGeometryWriter AssetGeometryWriter
	// assetRefreshDefaultWriter backs the admin-gated POST
	// /api/village/admin/asset/set-refresh-default route (LLM-363) — the durable
	// write of an asset's default refresh-policy template (copied onto new
	// placements). Same posture as assetGeometryWriter: reference data with no
	// checkpoint path, injected by cmd/engine via SetAssetRefreshDefaultWriter (the
	// same concrete pg.AssetsRepo). Nil when unwired → the route answers 503.
	assetRefreshDefaultWriter AssetRefreshDefaultWriter
}

// NewServer builds a Server for w, authenticating every route via auth. Panics
// on a nil world or nil Authenticator — both are wiring bugs, and a nil auth
// would silently leave the read surface open.
func NewServer(w *sim.World, auth Authenticator) *Server {
	if w == nil {
		panic("httpapi: NewServer requires a non-nil world")
	}
	if auth == nil {
		panic("httpapi: NewServer requires a non-nil Authenticator")
	}
	return &Server{
		world:              w,
		auth:               auth,
		errorLog:           newErrorRing(0),
		terrainSaveTimeout: defaultTerrainSaveTimeout,
		clientLog:          newClientErrorRing(0),
		clientLogLimiter:   newClientLogRateLimiter(clientLogRateMax, clientLogRateWindow),
		clientEventLimiter: newClientLogRateLimiter(clientEventRateMax, clientEventRateWindow),
		pcActionLimiter:    newClientLogRateLimiter(pcActionRateMax, pcRateWindow),
		pcSpeechLimiter:    newClientLogRateLimiter(pcSpeechRateMax, pcRateWindow),
		pcConnectLimiter:   newClientLogRateLimiter(pcConnectRateMax, pcRateWindow),
		doorLimiter:        newClientLogRateLimiter(pcDoorRateMax, pcRateWindow),
		doorPatience:       doorPatience,
		turnsClient:        &http.Client{Timeout: turnsUpstreamTimeout},
	}
}

// SetEventsHub attaches the WS event hub. When set, Handler exposes the
// GET /api/village/events WebSocket route. The hub must already be Subscribed
// to the world and have its Run goroutine started (both happen at wiring time,
// before world.Run). Wired separately from NewServer so the read-only REST
// surface can stand up without a hub (e.g. existing tests).
//
// MUST be called before Handler and before serving requests — it mutates s
// without synchronization, so calling it concurrently with Handler or a live
// handler races. The intended wiring sets it once during startup.
func (s *Server) SetEventsHub(h *Hub) {
	s.hub = h
}

// SetTelemetry attaches the tick-telemetry ring buffer and, by doing so, ENABLES
// the umbilical debug/control surface. When set (non-nil), Handler registers the
// operator-gated umbilical routes (/api/village/umbilical/*). When NOT set, those
// routes are never registered — the surface does not exist on the wire at all.
// This is the off-by-default posture: cmd/engine only calls SetTelemetry when
// UMBILICAL_ENABLED is on, so a default deployment exposes no umbilical surface
// even to a caller holding plugins/administer.
//
// The same RingSink must also be wired as repo.TickTelemetry so the engine's
// writers feed the buffer this surface reads (see cmd/engine/main.go).
//
// MUST be called before Handler and before serving requests — it mutates s
// without synchronization, identical to SetEventsHub. The intended wiring sets
// it once during startup.
func (s *Server) SetTelemetry(ring *telemetry.RingSink) {
	s.telemetry = ring
}

// SetVillageLink attaches the link to other villages (LLM-1543): GET
// /umbilical/village-link shows it, the owner joins a coordinator with it (LLM-1638), and the
// village's name cannot change while it has joined one. Same wiring-time-only contract as
// SetTelemetry.
func (s *Server) SetVillageLink(l *villagelink.Link) {
	s.villageLink = l
}

// SetPrompts attaches the per-actor rendered-prompt ring (ZBBS-HOME-360),
// backing the operator-gated GET /umbilical/agent/prompts route. Optional and
// independent of SetTelemetry: when nil, that route still registers (it's in
// the umbilical table, gated on SetTelemetry like the rest) but reports no
// prompts. cmd/engine wires the same ring it passes to the harness as the
// PromptSink. Same wiring-time-only contract as SetTelemetry — call before
// Handler, never concurrently with serving.
func (s *Server) SetPrompts(ring *promptlog.RingSink) {
	s.prompts = ring
}

// SetChat attaches the per-scene chat-exchange ring (ZBBS-HOME-382), backing the
// operator-gated GET /umbilical/chat route. Optional and independent of
// SetTelemetry: when nil, that route still registers (it's in the umbilical
// table, gated on SetTelemetry like the rest) but reports an empty list. Like
// SetPrompts, MUST be called before Handler and before serving — it mutates s
// without synchronization.
func (s *Server) SetChat(ring *chatlog.RingSink) {
	s.chat = ring
}

// SetMemoryAPIBaseURL configures the upstream llm-memory-api root for the
// operator-gated GET /umbilical/turns route, which proxies raw-LLM-turn queries
// (forwarding the operator's bearer token) to memory-api — the only place the
// full turn (system_prompt, token counts, cost, provider status) is logged. The
// engine never sees the composed system prompt, so this route can't read a local
// ring like the others. Optional and independent of SetTelemetry: when unset,
// the /turns route still registers (it's in the umbilical table, gated on
// SetTelemetry like the rest) but answers 503. cmd/engine wires the same
// LLM_MEMORY_URL the LLM client uses. Same wiring-time-only contract as
// SetTelemetry — call before Handler, never concurrently with serving.
func (s *Server) SetMemoryAPIBaseURL(baseURL string) {
	s.memoryAPIBaseURL = strings.TrimRight(baseURL, "/")
}

// SetTranscriptStore attaches the durable huddle-transcript reader backing the
// operator-gated GET /umbilical/transcript route (LLM-35) — the complete
// committed-action trail of one conversation from agent_action_log, the durable
// companion to the retention-bounded /huddle ring. Optional and independent of
// SetTelemetry: when nil, that route still registers (it's in the umbilical
// table, gated on SetTelemetry like the rest) but answers 503. cmd/engine wires
// the same *pg.ActionLogRepo it installed as the durable action-log sink. Same
// wiring-time-only contract as SetTelemetry — call before Handler, never
// concurrently with serving.
func (s *Server) SetTranscriptStore(store HuddleTranscriptStore) {
	s.transcript = store
}

// SetSettlementStore attaches the durable settlements reader backing the operator-
// gated GET /umbilical/settlements audit route (LLM-105). Optional and independent
// of SetTelemetry like SetTranscriptStore: when nil, the route still registers but
// answers 503. cmd/engine wires the same *pg.ActionLogRepo it installed as the
// durable action-log sink. Wiring-time-only — call before Handler, never
// concurrently with serving.
func (s *Server) SetSettlementStore(store SettlementStore) {
	s.settlements = store
}

// SetClientEventStore attaches the durable store behind the client event beacon
// (LLM-880): the authed POST /client-event write and the operator-gated GET
// /umbilical/client-events read. Optional: when nil, both routes still register
// but answer 503. Wiring-time-only — call before Handler, never concurrently
// with serving.
func (s *Server) SetClientEventStore(store ClientEventStore) {
	s.clientEvents = store
}

// SetCheckpointHealth attaches the durable-checkpoint health recorder so the
// umbilical /checkpoint-health route (and the checkpoint summary in /state) can
// surface it. Optional: when nil, those views report the zero value (the
// CheckpointHealth methods are nil-safe). cmd/engine wires the same recorder
// the periodic checkpointer writes to. Same wiring-time-only contract as
// SetTelemetry — call before Handler, never concurrently with serving.
func (s *Server) SetCheckpointHealth(h *sim.CheckpointHealth) {
	s.checkpointHealth = h
}

// SetVABudgetHealth attaches the VA cost-budget health recorder so the umbilical
// alarm evaluator can raise the budget-exhaustion alarm (LLM-513). Optional:
// when nil, evaluateAlarms simply never fires that kind (VABudgetHealth methods
// are nil-safe). cmd/engine wires the same recorder the memapi client feeds
// through memapi.WithBudgetObserver. Same wiring-time-only contract as
// SetCheckpointHealth — call before Handler, never concurrently with serving.
func (s *Server) SetVABudgetHealth(h *sim.VABudgetHealth) {
	s.vaBudgetHealth = h
}

// SetEngineCrash attaches the crash the previous engine process left in the
// crash file (LLM-999), so the umbilical raises the engine_crashed alarm for
// sim.EngineCrashAlarmWindow after this boot. Nil means no crash; the alarm
// never fires. Set once at startup, before the server serves.
func (s *Server) SetEngineCrash(c *sim.EngineCrash) {
	s.engineCrash = c
}

// SetControlEnabled arms the world-MUTATING umbilical control routes
// (/umbilical/nudge, /umbilical/phase). This is a second, independent opt-in on
// top of SetTelemetry: an operator can run the read-only introspection surface
// (telemetry + state) without exposing any route that can mutate the running
// world. cmd/engine calls this only under UMBILICAL_CONTROL_ENABLED, and only
// when the umbilical itself is enabled — control routes register only when BOTH
// a telemetry ring is attached AND control is enabled. The routes are still
// requireOperator-gated and every invocation is audited (see umbilical_control.go).
//
// Same wiring-time-only contract as SetTelemetry/SetEventsHub: call before
// Handler, never concurrently with serving.
func (s *Server) SetControlEnabled(enabled bool) {
	s.controlEnabled = enabled
}

// SetRouteForcer wires the cascade-backed forcer behind the operator-gated POST
// /umbilical/route control route. The func returns a sim.Command that dispatches
// a schedule-driven NPC route (town_crier / washerwoman) immediately, bypassing
// the schedule-window gate — letting an operator reproduce a tour on demand
// instead of waiting for a boundary or restarting. Injected (rather than
// imported) so httpapi stays free of the cascade dependency that owns the route
// builders. Optional: when unset the /route handler answers 503. Same
// wiring-time-only contract as SetTelemetry — call before Handler, never
// concurrently with serving.
func (s *Server) SetRouteForcer(f func(attrSlug string, start bool) sim.Command) {
	s.routeForcer = f
}

// SetSpriteWriter wires the durable outfit-sprite upsert behind POST
// /api/village/pc/outfit (LLM-691). Same wiring-time-only contract as
// SetRecipeWriter — call before Handler, never concurrently with serving.
func (s *Server) SetSpriteWriter(wr SpriteWriter) {
	s.spriteWriter = wr
}

// SetRecipeWriter wires the durable item_recipe upsert behind the operator-gated
// POST /umbilical/recipe/set control route (LLM-97). Recipes are reference data
// with no checkpoint path, so the edit's durable half is this direct write (the
// in-memory World.Recipes update is a separate sim Command in the handler).
// Optional: unset → the handler answers 503. Same wiring-time-only contract as
// SetRouteForcer — call before Handler, never concurrently with serving.
func (s *Server) SetRecipeWriter(wr RecipeWriter) {
	s.recipeWriter = wr
}

// SetSatisfiesWriter wires the durable item_satisfies upsert behind the
// operator-gated POST /umbilical/item/set-satisfies control route (LLM-119).
// item_satisfies is reference data with no checkpoint path, so the edit's durable
// half is this direct write (the in-memory ItemKindDef.Satisfies update is a
// separate sim Command in the handler). Optional: unset → the handler answers
// 503. Same wiring-time-only contract as SetRecipeWriter — call before Handler,
// never concurrently with serving.
func (s *Server) SetSatisfiesWriter(wr SatisfiesWriter) {
	s.satisfiesWriter = wr
}

// SetItemKindWriter wires the durable item_kind upsert behind the operator-gated
// POST /umbilical/item/set control route (LLM-200). item_kind is reference data
// with no checkpoint path, so the edit's durable half is this direct write (the
// in-memory World.ItemKinds update is a separate sim Command in the handler).
// Optional: unset → the handler answers 503. Same wiring-time-only contract as
// SetRecipeWriter — call before Handler, never concurrently with serving.
func (s *Server) SetItemKindWriter(wr ItemKindWriter) {
	s.itemKindWriter = wr
}

// SetStandingRankWriter wires the durable standing_rank threshold write behind
// POST /umbilical/story/rank/set (LLM-895). Same wiring-time-only contract as
// SetItemKindWriter.
func (s *Server) SetStandingRankWriter(wr StandingRankWriter) {
	s.standingRankWriter = wr
}

// SetTerrainWriter injects the durable write behind PUT /api/village/terrain
// (LLM-1489). Optional: unset → the route answers 503. Call it before Handler.
func (s *Server) SetTerrainWriter(wr TerrainWriter) {
	s.terrainWriter = wr
}

// SetLandGrower injects what the growths of the land need besides the terrain
// writer: the durable half of a growth, and a checkpoint of the village (LLM-1611).
// Optional: unset → the routes answer 503. Call it before Handler.
func (s *Server) SetLandGrower(g LandGrower, checkpoint func(ctx context.Context) error) {
	s.landGrower, s.checkpoint = g, checkpoint
}

// SetLookWriter injects the durable write behind the operator's text and look
// routes (LLM-1563). Optional: unset → they answer 503. Call it before Handler.
func (s *Server) SetLookWriter(wr LookWriter) {
	s.lookWriter = wr
}

// SetAssetGeometryWriter injects the durable asset-geometry UPDATE behind the
// admin PATCH /api/assets/{id}/door | /footprint | /stand routes (LLM-263).
// asset is reference data with no checkpoint path, so the edit's durable half is
// this direct write (the in-memory World.Assets update + WS broadcast is the
// adminCommand in the handler). Optional: unset → those routes answer 503. Same
// wiring-time-only contract as the other writers — call before Handler, never
// concurrently with serving.
func (s *Server) SetAssetGeometryWriter(wr AssetGeometryWriter) {
	s.assetGeometryWriter = wr
}

// SetAssetRefreshDefaultWriter injects the durable write behind the admin POST
// /api/village/admin/asset/set-refresh-default route (LLM-363) — an asset's default
// refresh template, reference data with no checkpoint path (the in-memory
// World.Assets update is the adminCommand in the handler). Optional: unset → the
// route answers 503. Same wiring-time-only contract as the other writers — call
// before Handler, never concurrently with serving.
func (s *Server) SetAssetRefreshDefaultWriter(wr AssetRefreshDefaultWriter) {
	s.assetRefreshDefaultWriter = wr
}

// Handler returns the read-surface routes: the static-render read set
// (world / agents / objects off the published snapshot; terrain / assets /
// sprites off *sim.World reference state), plus the WS /events push channel
// when an event hub is attached via SetEventsHub. Every route requires a valid
// salem-realm session token — REST via requireAuth (Bearer header), WS via its
// own token verify. Write routes (POST) run the mutation through the world
// command channel — see write_handlers.go.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// Every REST read is wrapped in requireAuth (session token → verify →
	// salem-realm gate). The WS /events handler does its own token verify (see
	// eventsToken), before the upgrade.
	mux.HandleFunc("GET /api/village/world", s.requireAuth(s.handleWorld))
	mux.HandleFunc("GET /api/village/agents", s.requireAuth(s.handleAgents))
	mux.HandleFunc("GET /api/village/objects", s.requireAuth(s.handleObjects))
	mux.HandleFunc("GET /api/village/object/gather", s.requireAuth(s.handleObjectGather)) // LLM-52: hover berry count
	mux.HandleFunc("GET /api/village/terrain", s.requireAuth(s.handleTerrain))
	mux.HandleFunc("PUT /api/village/terrain", s.requireAdmin(s.handleTerrainSave)) // LLM-1489
	// The same handlers as /umbilical/terrain (umbilical_terrain.go, LLM-1618).
	mux.HandleFunc("GET /api/village/admin/terrain", s.requireAdmin(s.handleLand))
	mux.HandleFunc("POST /api/village/admin/terrain/paint", s.requireAdmin(s.handleLandPaint))
	mux.HandleFunc("POST /api/village/admin/terrain/grow", s.requireAdmin(s.handleLandGrow))
	mux.HandleFunc("POST /api/village/admin/terrain/undo-grow", s.requireAdmin(s.handleLandUndoGrow))
	mux.HandleFunc("GET /api/village/roads", s.requireAdmin(s.handleRoads))                               // LLM-1545
	mux.HandleFunc("GET /api/village/connections", s.requireAdmin(s.handleConnections))                   // LLM-1626
	mux.HandleFunc("POST /api/village/admin/connections/open-again", s.requireAdmin(s.handleOpenOldRoad)) // LLM-1638
	mux.HandleFunc("GET /api/village/map", s.requireAdmin(s.handleVillageMap))                            // LLM-1613
	mux.HandleFunc("GET /api/village/coordinator", s.requireAdmin(s.handleCoordinator))                   // LLM-1638
	for name, handler := range s.coordinatorActions(false) {
		mux.HandleFunc("POST /api/village/admin/coordinator/"+name, s.requireAdmin(handler))
	}
	mux.HandleFunc("GET /privacy", s.handlePrivacy)                        // without a login (LLM-1036)
	mux.HandleFunc("GET "+wire.AddressCheckPath, s.handleCoordinatorCheck) // without a login
	mux.HandleFunc("GET /api/village/map.png", s.requireAdmin(s.handleVillageMapPicture))
	mux.HandleFunc("GET /api/village/assets", s.requireAuth(s.handleAssets))
	mux.HandleFunc("GET /api/village/sprites", s.requireAuth(s.handleSprites))
	mux.HandleFunc("GET /api/village/rooms", s.requireAuth(s.handleRooms))
	mux.HandleFunc("GET /api/village/npc-behaviors", s.requireAuth(s.handleNPCBehaviors))
	mux.HandleFunc("GET /api/village/refresh-attributes", s.requireAuth(s.handleRefreshAttributes))
	// Assignable-driver catalog for the editor's NPC "agent" picker (LLM-256):
	// the de-duplicated set of driver slugs an NPC may be linked to, sourced
	// authoritatively server-side rather than derived from actor assignments.
	mux.HandleFunc("GET /api/village/agent-drivers", s.requireAuth(s.handleAgentDrivers))
	// Item-kind catalog for the Pay modal's compose-an-offer dropdown
	// (ZBBS-HOME-423) — lean reference data, see items.go. Not boot-immutable
	// (the operator's item/set edits it live), so the handler reads the
	// published snapshot.
	mux.HandleFunc("GET /api/village/items", s.requireAuth(s.handleItems))
	// Rich admin items catalog for the Village Config panel: full defs + a live
	// in-world stock rollup, admin-gated. Revives the v1 ZBBS-114 catalog.
	// Separate from the lean route above so the hot Pay-modal
	// path doesn't pay for the all-actor inventory scan.
	mux.HandleFunc("GET /api/village/items/catalog", s.requireAdmin(s.handleItemCatalog))
	// Static editor allowlists (vocabulary the editor's tag dropdowns render).
	// Hardcoded reference data — no World map, no DB; see catalog_tags.go.
	mux.HandleFunc("GET /api/village/object-tags", s.requireAuth(s.handleObjectTags))
	mux.HandleFunc("GET /api/assets/state-tags", s.requireAuth(s.handleStateTags))
	// Asset-geometry editor writes (LLM-263) — the editor's draggable door /
	// footprint / stand markers PATCH these on release; each is admin-gated
	// (adminCommand) inside the handler and persists via the injected
	// AssetGeometryWriter. See asset_write_handlers.go. requireAdmin first (valid
	// salem session, admin actor), then the in-world admin gate.
	mux.HandleFunc("PATCH /api/assets/{id}/door", s.requireAdmin(s.handleAssetSetDoor))
	mux.HandleFunc("PATCH /api/assets/{id}/footprint", s.requireAdmin(s.handleAssetSetFootprint))
	mux.HandleFunc("PATCH /api/assets/{id}/stand", s.requireAdmin(s.handleAssetSetStand))
	// Asset render-flag + state-tag editor writes (LLM-516/517), same admin gate and
	// injected-writer path as the geometry trio above. visible-when-inside backs the
	// editor's dropdown; the states/{state}/tags pair backs the asset-popup tag chips.
	mux.HandleFunc("PATCH /api/assets/{id}/visible-when-inside", s.requireAdmin(s.handleAssetSetVisibleWhenInside))
	mux.HandleFunc("POST /api/assets/{id}/states/{state}/tags", s.requireAdmin(s.handleAssetAddStateTag))
	mux.HandleFunc("DELETE /api/assets/{id}/states/{state}/tags/{tag}", s.requireAdmin(s.handleAssetRemoveStateTag))
	// Client-reported error feed (clientlog.go). Authed write; records browser-
	// runtime failures the engine/nginx can't see into a pull-only ring surfaced
	// via the umbilical. Untrusted — kept separate from the server-observed ring.
	mux.HandleFunc("POST /api/village/client-log", s.requireAuth(s.handleClientLog))
	// Client event beacon (client_event.go, LLM-880). Authed write; stores
	// client-only events for statistics, durable, read via the umbilical.
	mux.HandleFunc("POST /api/village/client-event", s.requireAuth(s.handleClientEvent))
	// PC bootstrap read. POST to match the v1 verb + the client, but it's a
	// pure snapshot read (no command channel) — see pc_me.go.
	mux.HandleFunc("POST /api/village/pc/me", s.orHeld(s.requireAuth(s.handlePCMe)))
	// Live take-able scene quotes for the Pay modal (ZBBS-HOME-426) — pure
	// snapshot read over Snapshot.Quotes; see pc_quotes.go.
	mux.HandleFunc("GET /api/village/pc/quotes", s.requireAuth(s.handlePCQuotes))
	// The goods on a stall's shelf for the stall window (LLM-753) — pure
	// snapshot read; see pc_stall.go.
	mux.HandleFunc("GET /api/village/pc/stall", s.requireAuth(s.handlePCStall))
	// Write routes — the same requireAuth gate plus a per-player rate limit
	// (pc_limits.go); the mutation runs through the world command channel (see
	// write_handlers.go).
	mux.HandleFunc("POST /api/village/pc/move", s.playerAction(s.handlePCMove))
	mux.HandleFunc("POST /api/village/pc/move_inside", s.playerAction(s.handlePCMoveInside)) // LLM-768
	mux.HandleFunc("POST /api/village/pc/go_room", s.playerAction(s.handlePCGoRoom))         // LLM-801
	mux.HandleFunc("POST /api/village/pc/knock", s.playerAction(s.handlePCKnock))            // LLM-785
	mux.HandleFunc("POST /api/village/pc/leave-note", s.playerAction(s.handlePCLeaveNote))   // LLM-19
	mux.HandleFunc("POST /api/village/pc/item/use", s.playerAction(s.handlePCItemUse))       // LLM-800
	mux.HandleFunc("POST /api/village/pc/speak", s.playerSpeech(s.handlePCSpeak))
	mux.HandleFunc("POST /api/village/pc/pay", s.playerAction(s.handlePCPay))
	mux.HandleFunc("POST /api/village/pc/give", s.playerAction(s.handlePCGive)) // LLM-725
	mux.HandleFunc("POST /api/village/pc/create", s.playerAction(s.handlePCCreate))
	mux.HandleFunc("POST /api/village/pc/wardrobe", s.playerAction(s.handlePCWardrobe))
	mux.HandleFunc("POST /api/village/pc/outfit", s.playerAction(s.handlePCOutfit))
	mux.HandleFunc("POST /api/village/pc/sleep", s.playerAction(s.handlePCSleep))
	mux.HandleFunc("POST /api/village/pc/wake", s.playerAction(s.handlePCWake))
	mux.HandleFunc("POST /api/village/pc/attend", s.playerAction(s.handlePCAttend))     // LLM-466: candle-prompt ack
	mux.HandleFunc("POST /api/village/pc/gather", s.playerAction(s.handlePCGather))     // ZBBS-WORK-328
	mux.HandleFunc("POST /api/village/pc/feed", s.playerAction(s.handlePCFeed))         // LLM-797
	mux.HandleFunc("POST /api/village/pc/outhouse", s.playerAction(s.handlePCOuthouse)) // LLM-806
	// The town's repair work for players (LLM-690) — see pc_repair.go.
	mux.HandleFunc("GET /api/village/pc/repair/offer", s.playerAction(s.handlePCRepairOffer))
	mux.HandleFunc("POST /api/village/pc/repair/start", s.playerAction(s.handlePCRepairStart))
	mux.HandleFunc("POST /api/village/pc/repair/step", s.playerAction(s.handlePCRepairStep))
	// LLM-798: the player's camp — pitch / strike the tent, light the fire.
	mux.HandleFunc("POST /api/village/pc/camp/pitch", s.playerAction(s.handlePCCampPitch))
	mux.HandleFunc("POST /api/village/pc/camp/strike", s.playerAction(s.handlePCCampStrike))
	mux.HandleFunc("POST /api/village/pc/camp/light", s.playerAction(s.handlePCCampLight))
	// LLM-892: the player closed a story popup.
	mux.HandleFunc("GET /api/village/pc/look", s.playerAction(s.handlePCLook)) // LLM-1563
	mux.HandleFunc("POST /api/village/pc/story/seen", s.playerAction(s.handlePCStorySeen))
	// LLM-1642: the list "For your attention" and the letters — see pc_attention.go. The
	// GET is a pure snapshot read.
	mux.HandleFunc("GET /api/village/pc/letters", s.requireAuth(s.handlePCLetters))
	mux.HandleFunc("POST /api/village/pc/letters/read", s.playerAction(s.handlePCLettersRead))
	mux.HandleFunc("POST /api/village/pc/letters/keep", s.playerAction(s.handlePCLetterKeep))
	mux.HandleFunc("POST /api/village/pc/attention/seen", s.playerAction(s.handlePCAttentionSeen))
	// LLM-1552: players travel between villages. guest/enter is without a login, because the door
	// code in it is one; guest/logout has the cookie that it ends.
	if s.hurry != nil {
		mux.HandleFunc("GET /api/village/pc/journey/plan", s.playerAction(s.handlePCJourneyPlan))
		mux.HandleFunc("POST /api/village/pc/journey/start", s.playerAction(s.handlePCJourneyStart))
		mux.HandleFunc("POST /api/village/pc/journey/door", s.requireAuth(limitPlayer(s.doorLimiter, s.handlePCJourneyDoor)))
		mux.HandleFunc("POST /api/village/pc/journey/return", s.playerAction(s.handlePCJourneyReturn))
		mux.HandleFunc("POST /api/village/pc/journey/home", s.playerAction(s.handlePCJourneyHome))
		mux.HandleFunc("POST /api/village/guest/enter", s.handleGuestEnter)
		mux.HandleFunc("POST /api/village/guest/logout", s.handleGuestLogout)
	}
	// Admin world-config read (ZBBS-WORK-363) — the config panel's populate
	// fetch. Admin-only despite being a GET: requireAdmin + an in-command
	// IsAdmin gate (adminCommand inside handleConfig), so it stays off the
	// public /world poll and reads live settings. See config_handlers.go.
	mux.HandleFunc("GET /api/village/config", s.requireAdmin(s.handleConfig))
	// Village-activity feed for the talk panel's admin-only Village tab
	// (ZBBS-WORK-399). requireOperator (plugins/administer) rather than the
	// in-command IsAdmin gate: it's a snapshot read that never touches the
	// world goroutine, and the capability is the same one pc/me's can_edit
	// mirrors — the flag the client uses to show the tab. See
	// village_activity.go.
	mux.HandleFunc("GET /api/village/activity/recent", s.requireOperator(s.handleVillageActivity))
	// Admin write routes — requireAdmin PLUS an in-command admin gate (the
	// caller's actor must have admin = true; see adminCommand in
	// write_handlers.go). Distinct from pc/* whose ownership is structural.
	mux.HandleFunc("POST /api/village/admin/phase", s.requireAdmin(s.handleAdminPhase))
	// World-config write routes (ZBBS-WORK-363) — the config panel's saves.
	// Mutate the runtime-tunable WorldSettings subset; durability rides the
	// checkpoint, live updates ride the WS hub. See config_handlers.go.
	mux.HandleFunc("GET /api/village/admin/settings", s.requireAdmin(s.handleAdminSettings)) // LLM-1666
	mux.HandleFunc("POST /api/village/admin/settings", s.requireAdmin(s.handleAdminSettingSet))
	mux.HandleFunc("POST /api/village/admin/zoom-settings", s.requireAdmin(s.handleAdminZoomSettings))
	mux.HandleFunc("POST /api/village/admin/agent-ticks", s.requireAdmin(s.handleAdminAgentTicks))
	mux.HandleFunc("POST /api/village/admin/force-rotate", s.requireAdmin(s.handleAdminForceRotate))
	mux.HandleFunc("POST /api/village/admin/object/create", s.requireAdmin(s.handleAdminObjectCreate))
	mux.HandleFunc("POST /api/village/admin/object/move", s.requireAdmin(s.handleAdminObjectMove))
	mux.HandleFunc("POST /api/village/admin/object/delete", s.requireAdmin(s.handleAdminObjectDelete))
	// LLM-637: fence runs — drag-to-fence lines and pens (fence_handlers.go).
	mux.HandleFunc("POST /api/village/admin/fence/place", s.requireAdmin(s.handleAdminFencePlace))
	mux.HandleFunc("POST /api/village/admin/fence/delete", s.requireAdmin(s.handleAdminFenceDelete))
	// LLM-1635: whole fields (field_handlers.go).
	mux.HandleFunc("GET /api/village/admin/field/options", s.requireAdmin(s.handleFieldOptions))
	mux.HandleFunc("POST /api/village/admin/field/lay", s.requireAdmin(s.handleFieldLay))
	mux.HandleFunc("POST /api/village/admin/field/make", s.requireAdmin(s.handleFieldMake))
	mux.HandleFunc("POST /api/village/admin/field/fence", s.requireAdmin(s.handleFieldFence))
	mux.HandleFunc("POST /api/village/admin/field/delete", s.requireAdmin(s.handleFieldDelete))
	mux.HandleFunc("POST /api/village/admin/object/set-state", s.requireAdmin(s.handleAdminObjectSetState))
	mux.HandleFunc("POST /api/village/admin/object/set-owner", s.requireAdmin(s.handleAdminObjectSetOwner))
	mux.HandleFunc("POST /api/village/admin/object/set-loiter-offset", s.requireAdmin(s.handleAdminObjectSetLoiterOffset))
	mux.HandleFunc("POST /api/village/admin/object/set-entry-policy", s.requireAdmin(s.handleAdminObjectSetEntryPolicy))
	mux.HandleFunc("POST /api/village/admin/object/set-display-name", s.requireAdmin(s.handleAdminObjectSetDisplayName))
	mux.HandleFunc("POST /api/village/admin/object/set-leads-to", s.requireAdmin(s.handleAdminObjectSetLeadsTo)) // LLM-1545
	mux.HandleFunc("POST /api/village/admin/object/add-tag", s.requireAdmin(s.handleAdminObjectAddTag))
	mux.HandleFunc("POST /api/village/admin/object/remove-tag", s.requireAdmin(s.handleAdminObjectRemoveTag))
	mux.HandleFunc("POST /api/village/admin/object/set-refresh", s.requireAdmin(s.handleAdminObjectSetRefresh))
	mux.HandleFunc("POST /api/village/admin/object/promote-to-structure", s.requireAdmin(s.handleAdminObjectPromoteToStructure))
	// Asset-level refresh-default template (LLM-363) — the default copied onto new
	// placements of the asset. The asset-level sibling of object/set-refresh.
	mux.HandleFunc("POST /api/village/admin/asset/set-refresh-default", s.requireAdmin(s.handleAdminAssetSetRefreshDefault))
	// NPC editor write routes (ZBBS-HOME-309) — author/edit NPC metadata; the
	// write half of AgentDTO's read surface. Same admin gate as object/*.
	mux.HandleFunc("POST /api/village/admin/npc/set-display-name", s.requireAdmin(s.handleAdminNPCSetDisplayName))
	mux.HandleFunc("POST /api/village/admin/npc/set-agent", s.requireAdmin(s.handleAdminNPCSetAgent))
	mux.HandleFunc("POST /api/village/admin/npc/set-home-structure", s.requireAdmin(s.handleAdminNPCSetHomeStructure))
	mux.HandleFunc("POST /api/village/admin/npc/set-work-structure", s.requireAdmin(s.handleAdminNPCSetWorkStructure))
	mux.HandleFunc("POST /api/village/admin/npc/set-schedule", s.requireAdmin(s.handleAdminNPCSetSchedule))
	mux.HandleFunc("POST /api/village/admin/npc/add-attribute", s.requireAdmin(s.handleAdminNPCAddAttribute))
	mux.HandleFunc("POST /api/village/admin/npc/remove-attribute", s.requireAdmin(s.handleAdminNPCRemoveAttribute))
	mux.HandleFunc("POST /api/village/admin/npc/create", s.requireAdmin(s.handleAdminNPCCreate))
	mux.HandleFunc("POST /api/village/admin/npc/delete", s.requireAdmin(s.handleAdminNPCDelete))
	mux.HandleFunc("POST /api/village/admin/npc/set-sprite", s.requireAdmin(s.handleAdminNPCSetSprite))
	mux.HandleFunc("POST /api/village/admin/npc/outfit", s.requireAdmin(s.handleAdminNPCOutfit))
	mux.HandleFunc("POST /api/village/admin/npc/inventory", s.requireAdmin(s.handleAdminNPCInventory))
	mux.HandleFunc("POST /api/village/admin/npc/set-inventory", s.requireAdmin(s.handleAdminNPCSetInventory))
	if s.hub != nil {
		mux.HandleFunc("GET /api/village/events", s.handleEvents)
	}
	// Umbilical debug/control surface — operator-gated (requireOperator =
	// requireAuth + plugins/administer). Registered ONLY when a telemetry ring
	// is attached (SetTelemetry), which cmd/engine does only under
	// UMBILICAL_ENABLED. Off by default → the routes don't exist.
	//
	// Registration is driven by the umbilicalRoutes() descriptor table (the
	// single source of truth that also backs the self-describing manifest at
	// GET /api/village/umbilical — see umbilical.go). Read routes are always
	// armed when the umbilical is on; control (world-mutating) routes only when
	// control is ALSO enabled (UMBILICAL_CONTROL_ENABLED), so read-only is the
	// default even with the umbilical on. Every route is requireOperator-gated;
	// the control routes are additionally audited (see umbilical_control.go).
	//
	// withAlarmBanner sits INSIDE requireOperator so a firing critical-health alarm
	// rides out on every umbilical response (LLM-394) but is never disclosed to an
	// unauthenticated or non-operator caller. It is a strict no-op while healthy.
	if s.telemetry != nil {
		for _, rt := range s.umbilicalRoutes() {
			if rt.control && !s.controlEnabled {
				continue
			}
			mux.HandleFunc(rt.method+" "+rt.path, s.requireOperator(s.withAlarmBanner(rt.handler)))
		}
	}
	// Wrap the whole mux so every non-2xx response (incl. no-route 404s and auth
	// rejections, which sit outside requireAuth) is recorded + logged. See
	// errorlog.go.
	return s.withErrorCapture(mux)
}

func (s *Server) handleWorld(w http.ResponseWriter, _ *http.Request) {
	snap := s.world.Published()
	writeJSON(w, worldStateFromSnapshot(snap))
}

func (s *Server) handleAgents(w http.ResponseWriter, _ *http.Request) {
	snap := s.world.Published()
	writeJSON(w, agentsFromSnapshot(snap, snap.Sprites))
}

// handleAgentDrivers serves the assignable-driver catalog — the editor's NPC
// "agent" picker source. Unlike /agents (one row per actor), this is the
// de-duplicated set of driver identities an NPC may be linked to. Sourcing it
// this way makes a shared VA a single clean entry and keeps an unassigned shared
// VA selectable (LLM-256) — the same defect LLM-122 fixed for the owner dropdown,
// which the agent dropdown never got.
func (s *Server) handleAgentDrivers(w http.ResponseWriter, _ *http.Request) {
	snap := s.world.Published()
	writeJSON(w, agentDriversFromSnapshot(snap))
}

func (s *Server) handleObjects(w http.ResponseWriter, _ *http.Request) {
	snap := s.world.Published()
	writeJSON(w, objectsFromSnapshot(snap, snap.Assets))
}

// handleTerrain serves the terrain grid from the published snapshot, which aliases
// World.Terrain: a save in the editor puts new land in its place and never writes to
// the published one, so this lock-free read does not race it.
func (s *Server) handleTerrain(w http.ResponseWriter, _ *http.Request) {
	var terrain *sim.Terrain
	if snap := s.world.Published(); snap != nil {
		terrain = snap.Terrain
	}
	writeJSON(w, terrainDTO(terrain))
}

// handleAssets serves the asset catalog from the published snapshot, with no lock. The
// snapshot shares the catalog with the world, so an edit, and a future reload, must put
// a new map in its place and never write into this one (sim.World.Assets).
func (s *Server) handleAssets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, assetsFromCatalog(s.world.Published().Assets))
}

// handleSprites serves the raw character-sprite catalog (the editor's sprite
// picker source). Reads the catalog off the published snapshot, which aliases
// World.Sprites: a live sprite install (LLM-691) swaps the map rather than
// writing it, so this lock-free read never races the world goroutine.
func (s *Server) handleSprites(w http.ResponseWriter, _ *http.Request) {
	var catalog map[sim.SpriteID]*sim.Sprite
	if snap := s.world.Published(); snap != nil {
		catalog = snap.Sprites
	}
	writeJSON(w, spritesFromCatalog(catalog))
}

// handleNPCBehaviors serves the actor-assignable attribute catalog (the
// editor's "add attribute" dropdown source). Reads world.AttributeDefinitions
// directly — same lock-free reference-state posture and same SIGHUP invariant
// as handleSprites/handleAssets.
func (s *Server) handleNPCBehaviors(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, npcBehaviorsFromCatalog(s.world.AttributeDefinitions))
}

// handleRefreshAttributes serves the need catalog (the refresh editor's
// attribute dropdown source) — the v2 replacement for v1's /api/refresh-attributes.
// Reads the frozen sim.Needs registry (reference state, no World map / DB),
// same lock-free posture as handleObjectTags. The set-refresh route validates a
// row's attribute against this same registry via sim.FindNeed.
func (s *Server) handleRefreshAttributes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, refreshAttributesFromNeeds())
}

// worldStateFromSnapshot maps the snapshot's world-level state to the wire DTO.
func worldStateFromSnapshot(s *sim.Snapshot) WorldStateDTO {
	dto := WorldStateDTO{
		ContractVersion: ContractVersion,
		Phase:           string(s.Phase),
		Tick:            s.AtTick,
		// Real world clock: the snapshot's publish wall-time, normalized to UTC
		// for an unambiguous wire instant (was the never-assigned Environment.Now).
		Now:            s.PublishedAt.UTC(),
		Weather:        s.Environment.Weather,
		Atmosphere:     s.Environment.Atmosphere,
		ZoomMinAdmin:   s.ZoomMinAdmin,
		ZoomMinRegular: s.ZoomMinRegular,
		NightColor:     s.NightColor,
		SnowTier:       s.SnowTier.String(),
		Carts:          cartsOnLoad(s.Environment.Carts),
		MusicAt:        string(s.Music.StructureID),
		MusicBy:        string(s.Music.ActorID),
		Build:          BuildCommit,
	}
	for _, line := range sim.DamageTickerLines(s) {
		dto.Damaged = append(dto.Damaged, DamageTickerDTO{ObjectID: string(line.ObjectID), Text: line.Text})
	}
	for _, line := range sim.CourtTickerLines(s) {
		dto.Court = append(dto.Court, CourtTickerDTO{CaseID: string(line.CaseID), Text: line.Text})
	}
	// Omit-on-unset-only: a fresh world that has never transitioned sends no
	// last_transition_at, and the client falls back to snapping the pole color.
	// Sourced from the REAL-flip stamp, not the ticker's dedupe stamp, so an
	// idempotent force-phase can't re-baseline the client's sunset curve.
	if !s.Environment.LastPhaseFlipAt.IsZero() {
		at := s.Environment.LastPhaseFlipAt.UTC()
		dto.LastTransitionAt = &at
	}
	// LocalDateUTC is the village's local date as midnight UTC, so its UTC
	// fields are the local year/month/day; VillageMonthDay applies the operator
	// month override (LLM-889) on top.
	if !s.LocalDateUTC.IsZero() {
		month, day := s.VillageMonthDay()
		dto.VillageDate = fmt.Sprintf("%04d-%02d-%02d", sim.VillageYear, int(month), day)
		dto.Season = string(sim.SeasonOf(month))
		dto.VillageMonthOverridden = sim.MonthOverrideOn(s.VillageMonthOverride)
		if !s.LocalDateEndsAt.IsZero() {
			ends := s.LocalDateEndsAt.UTC()
			dto.VillageDateEndsAt = &ends
		}
	}
	if s.VillageUTCOffsetSeconds != nil {
		off := *s.VillageUTCOffsetSeconds
		dto.VillageUTCOffsetSeconds = &off
	}
	if !s.VillageUTCOffsetUntil.IsZero() {
		until := s.VillageUTCOffsetUntil.UTC()
		dto.VillageUTCOffsetUntil = &until
	}
	// Dawn/dusk ride only when both boundaries parsed at publish — mirrors the
	// DawnDuskMinuteOK guard perception uses, so a half-parsed config can't
	// serve one real bound and one 00:00.
	if s.DawnDuskMinuteOK {
		dto.DawnTime = fmt.Sprintf("%02d:%02d", s.DawnMinute/60, s.DawnMinute%60)
		dto.DuskTime = fmt.Sprintf("%02d:%02d", s.DuskMinute/60, s.DuskMinute%60)
	}
	return dto
}

// agentsFromSnapshot maps every actor to an AgentDTO, sorted by ID so the
// response is deterministic (stable client diffs + testable). The sprite
// catalog (reference state off *sim.World) is passed in so each agent's
// SpriteID can be resolved + inlined; a nil/absent catalog or a dangling
// SpriteID simply leaves Sprite unset (the client renders a placeholder).
func agentsFromSnapshot(s *sim.Snapshot, sprites map[sim.SpriteID]*sim.Sprite) []AgentDTO {
	out := make([]AgentDTO, 0, len(s.Actors))
	for id, a := range s.Actors {
		hunger, thirst, tiredness := sim.DisplayNeeds(a.Needs)
		saKind, saLabel, saObject := snapshotSourceActivity(s, a)
		var saBeat string
		var saTarget *campTargetWireDTO
		if saKind != "" && a.SourceActivityBeat != "" {
			saBeat = a.SourceActivityBeat
			saTarget = &campTargetWireDTO{X: a.SourceActivityTarget.X, Y: a.SourceActivityTarget.Y}
		}
		look := s.Appearances[id]
		out = append(out, AgentDTO{
			WorkClothes:            look.WorkClothes,
			ClothesWear:            int(look.Clothes),
			Making:                 string(look.Making),
			ID:                     string(id),
			DisplayName:            a.DisplayName,
			Kind:                   actorKindString(a.Kind),
			State:                  string(a.State),
			Role:                   a.Role,
			LLMAgent:               a.LLMAgent,
			X:                      a.Pos.X,
			Y:                      a.Pos.Y,
			Facing:                 normalizeFacing(a.Facing),
			InsideStructureID:      string(a.InsideStructureID),
			CurrentHuddleID:        string(a.CurrentHuddleID),
			FamiliarOf:             string(a.FamiliarOf),
			LanternLitUntil:        lanternLitUntilWire(a.LanternLitUntil, s.PublishedAt),
			RoomSquare:             a.RoomSquare,
			RoomChore:              a.RoomChore,
			Room:                   a.Room,
			Sprite:                 resolveAgentSprite(a.SpriteID, sprites),
			Hunger:                 hunger,
			Thirst:                 thirst,
			Tiredness:              tiredness,
			Coins:                  a.Coins,
			Attributes:             a.AttributeSlugs,
			HomeStructureID:        string(a.HomeStructureID),
			WorkStructureID:        string(a.WorkStructureID),
			ScheduleStartMin:       a.ScheduleStartMin,
			ScheduleEndMin:         a.ScheduleEndMin,
			SourceActivityKind:     saKind,
			SourceActivityLabel:    saLabel,
			SourceActivityObjectID: saObject,
			SourceActivityAnimalID: snapshotSourceActivityAnimal(a),
			Livestock:              livestockDTO(a),
			SourceActivityBeat:     saBeat,
			SourceActivityTarget:   saTarget,
			Walk:                   agentWalk(id, a),
			Meal:                   agentMeal(a),
			DrinkingAt:             agentDrinkingAt(s, a),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// snapshotSourceActivity projects an actor's in-flight source activity onto the
// AgentDTO wire fields (LLM-441): the wire kind + resolved place label when the
// actor is mid a RENDERED window (repair/stoke/harvest — the ActorSnapshot
// projection is already BusyAtSource-gated in world.go), or empty strings
// otherwise, plus the worked object id (LLM-743). Label resolves only for a
// repair, the one kind the tooltip renders with a place; stoke/harvest are
// place-less client-side, so their label stays empty. Live open/close after
// load rides the npc_source_activity_changed frame.
func snapshotSourceActivity(snap *sim.Snapshot, a *sim.ActorSnapshot) (kind, label, objectID string) {
	if !renderedSourceActivityKind(a.SourceActivityKind) {
		return "", "", ""
	}
	kind = string(a.SourceActivityKind)
	objectID = string(a.SourceActivityObjectID)
	if a.SourceActivityKind == sim.SourceActivityRepair || a.SourceActivityKind == sim.SourceActivityService {
		label = sourceActivityLabel(snap, a.SourceActivityObjectID)
	}
	return kind, label, objectID
}

// snapshotSourceActivityAnimal is the animal a rendered milking window draws
// from (LLM-797), "" otherwise.
func snapshotSourceActivityAnimal(a *sim.ActorSnapshot) string {
	if !renderedSourceActivityKind(a.SourceActivityKind) {
		return ""
	}
	return string(a.SourceActivityAnimalID)
}

// livestockDTO projects a milking animal's yield for the client (LLM-797).
func livestockDTO(a *sim.ActorSnapshot) *LivestockDTO {
	if a.Yield == nil {
		return nil
	}
	return &LivestockDTO{Item: string(a.Yield.Item()), Feed: string(sim.LivestockFeedItem)}
}

// sourceActivityLabel resolves an in-flight source-activity object's display
// label for the AgentDTO snapshot (LLM-441) — structures first, then village
// objects, mirroring perception.resolveDwellPinLabel so the snapshot and the
// perception co-presence line name a repair's business identically. "" when the
// id resolves to neither (render falls back to a place-less phrase client-side).
func sourceActivityLabel(snap *sim.Snapshot, objID sim.VillageObjectID) string {
	if objID == "" {
		return ""
	}
	if st := snap.Structures[sim.StructureID(objID)]; st != nil && st.DisplayName != "" {
		return st.DisplayName
	}
	if obj := snap.VillageObjects[objID]; obj != nil {
		return obj.OwnName()
	}
	return ""
}

// agentDriversFromSnapshot builds the de-duplicated, sorted set of assignable
// driver slugs: the canonical shared VAs unioned with every distinct non-empty
// Actor.LLMAgent in the snapshot. Mirrors cmd/engine.agentSlugsToQuery, but for
// the editor's agent picker rather than the boot rate-limit query. Labels are
// the slugs themselves (the client renders the agent identity), so the wire
// shape is a flat string array. The shared VAs are always present, so an
// unassigned shared VA stays selectable; the dedup collapses a shared VA linked
// to many actors down to one entry (LLM-256).
func agentDriversFromSnapshot(s *sim.Snapshot) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(sim.SharedVASlugs())+len(s.Actors))
	add := func(slug string) {
		if slug == "" {
			return
		}
		if _, ok := seen[slug]; ok {
			return
		}
		seen[slug] = struct{}{}
		out = append(out, slug)
	}
	for _, slug := range sim.SharedVASlugs() {
		add(slug)
	}
	for _, a := range s.Actors {
		add(a.LLMAgent)
	}
	sort.Strings(out)
	return out
}

// normalizeFacing coalesces an unset Facing to "south" so every agent emits a
// valid facing regardless of origin. A pg-loaded actor's facing column is NOT
// NULL (default 'south'); an in-memory-spawned actor may have an empty Facing.
// Without this the wire would carry "south" for the former and omit it for the
// latter — an origin-dependent inconsistency. Non-empty values pass through
// unchanged (the write path validates the enum; this read path is display-only
// and never the source of a bad stored value).
func normalizeFacing(facing string) string {
	if facing == "" {
		return "south"
	}
	return facing
}

// resolveAgentSprite looks up spriteID in the catalog and maps it to the
// inline render DTO. Returns nil when the actor has no sprite (empty ID) or
// the ID doesn't resolve (dangling ref) — Sprite is omitempty, so the field
// is simply absent on the wire and the client falls back to a placeholder.
func resolveAgentSprite(spriteID sim.SpriteID, sprites map[sim.SpriteID]*sim.Sprite) *AgentSpriteDTO {
	if spriteID == "" || sprites == nil {
		return nil
	}
	return agentSpriteDTOFromSprite(sprites[spriteID])
}

// agentSpriteDTOFromSprite maps a resolved catalog sprite to the inline render
// DTO. Returns nil for a nil sprite. Split out from resolveAgentSprite so the
// npc_created translate path (which carries the *sim.Sprite on the event) can
// build the same DTO without a catalog map.
func agentSpriteDTOFromSprite(sp *sim.Sprite) *AgentSpriteDTO {
	if sp == nil {
		return nil
	}
	return &AgentSpriteDTO{
		ID:          string(sp.ID),
		Name:        sp.Name,
		Sheet:       sp.Sheet,
		FrameWidth:  sp.FrameWidth,
		FrameHeight: sp.FrameHeight,
		Animations:  spriteAnimationsDTO(sp.Animations),
		Behaviors:   sp.Behaviors,
		Animal:      sp.IsAnimal(),
		RenderScale: sp.RenderScale,
		AnchorY:     sp.AnchorY,
		Rig:         sp.Rig,
		Layers:      sp.Layers,
	}
}

// objectsFromSnapshot maps every village object to an ObjectDTO, sorted by ID.
// The asset catalog (immutable reference state off *sim.World, same posture as
// agentsFromSnapshot's sprite map) is passed in to resolve each object's
// effective loiter offset; sim.EffectiveLoiterOffset is nil-asset-safe, so a
// dangling asset_id falls back to the raw override (or zero) without breaking
// the build (ZBBS-HOME-289).
func objectsFromSnapshot(s *sim.Snapshot, assets map[sim.AssetID]*sim.Asset) []ObjectDTO {
	out := make([]ObjectDTO, 0, len(s.VillageObjects))
	for id, o := range s.VillageObjects {
		if o == nil {
			continue
		}
		effX, effY := sim.EffectiveLoiterOffset(o, assets[o.AssetID])
		// has_interior == "this placement is also a Structure" via the
		// shared-identity bridge: any building (or legacy shell-backed prop
		// like a noticeboard) has a Structure row whose id matches the
		// VillageObject's. Bare placements (wells, lamps, gather piles)
		// don't. Drives client dispatch between structure_enter (walk inside)
		// and object_visit (walk to loiter slot) — ZBBS-WORK-351.
		//
		// Tombstoned entries (key present, value nil) don't count as a real
		// shell — match MoveActor's `!ok || vobj == nil` shape so a stale
		// nil row can't mark a bare placement as has_interior=true and
		// route a click into a structure_enter 404 (code_review round 1).
		shell, hasInterior := s.Structures[sim.StructureID(id)]
		hasInterior = hasInterior && shell != nil
		dto := ObjectDTO{
			ID:                     string(id),
			AssetID:                string(o.AssetID),
			X:                      o.Pos.X,
			Y:                      o.Pos.Y,
			CurrentState:           o.CurrentState,
			DisplayName:            o.DisplayName,
			Tags:                   o.Tags,
			AttachedTo:             string(o.AttachedTo),
			Owner:                  string(o.OwnerActorID),
			PlacedBy:               o.PlacedBy,
			EntryPolicy:            string(o.EntryPolicy),
			LoiterOffsetX:          o.LoiterOffsetX,
			LoiterOffsetY:          o.LoiterOffsetY,
			EffectiveLoiterOffsetX: effX,
			EffectiveLoiterOffsetY: effY,
			HasInterior:            hasInterior,
		}
		// Noticeboard content (ZBBS-HOME-291): a board with authored prose
		// carries its current text + posted-at; everything else omits both.
		if nc := s.NoticeboardContent[id]; nc != nil {
			dto.ContentText = nc.Text
			postedAt := nc.PostedAt
			dto.ContentPostedAt = &postedAt
		}
		dto.HasNote = sim.StructureHasUnreadNote(s.DoorNotes, sim.StructureID(id))
		dto.Look = s.CanLook(id)
		dto.Sign = roadSignDTO(o, s.KnownVillages)
		dto.Condition = sim.BusinessCondition(o, s.StallWearRepairThreshold, s.StallWearDegradeThreshold)
		if sim.IsHearth(o) {
			dto.HearthLitUntil = lanternLitUntilWire(o.HearthLitUntil, s.PublishedAt)
		}
		// Refresh policies for the editor panel (no standalone GET in v2).
		// refreshRowsToWire returns a non-nil empty slice for no refreshes,
		// which `omitempty` then drops from the wire.
		if len(o.Refreshes) > 0 {
			dto.Refreshes = refreshRowsToWire(o.Refreshes)
		}
		out = append(out, dto)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// terrainDTO maps the terrain reference state to the wire DTO. A nil Terrain (terrain
// absent / not loaded) yields the metadata header with an empty Data string and the
// starter village's size: the client then has a made-up land of that size, which the
// first save can store.
func terrainDTO(t *sim.Terrain) TerrainDTO {
	land := t.Where()
	dto := TerrainDTO{
		ContractVersion: ContractVersion,
		MapW:            land.W,
		MapH:            land.H,
		FirstX:          land.X,
		FirstY:          land.Y,
		TileSize:        int(sim.TileSize),
	}
	if t != nil {
		dto.Data = base64.StdEncoding.EncodeToString(t.Data)
		dto.Version = t.Version()
	}
	return dto
}

// assetsFromCatalog maps the asset catalog to a DTO slice, sorted by ID so the
// response is deterministic (stable client diffs + testable).
func assetsFromCatalog(assets map[sim.AssetID]*sim.Asset) []AssetDTO {
	out := make([]AssetDTO, 0, len(assets))
	for id, a := range assets {
		if a == nil {
			continue
		}
		out = append(out, assetDTO(id, a))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// assetDTO maps one catalog asset to its render-graph DTO.
func assetDTO(id sim.AssetID, a *sim.Asset) AssetDTO {
	dto := AssetDTO{
		ID:                string(id),
		Name:              a.Name,
		Category:          a.Category,
		CategoryGroup:     a.CategoryGroup,
		FieldCrop:         string(sim.FieldCropOf(id)),
		DefaultState:      a.DefaultState,
		AnchorX:           a.AnchorX,
		AnchorY:           a.AnchorY,
		Layer:             a.Layer,
		ZIndex:            a.ZIndex,
		RenderScale:       a.RenderScale,
		VisibleWhenInside: a.VisibleWhenInside,
		StandOffsetX:      a.StandOffsetX,
		StandOffsetY:      a.StandOffsetY,
		DoorOffsetX:       a.DoorOffsetX,
		DoorOffsetY:       a.DoorOffsetY,
		Footprint: FootprintDTO{
			Left:   a.FootprintLeft,
			Right:  a.FootprintRight,
			Top:    a.FootprintTop,
			Bottom: a.FootprintBottom,
		},
		IsPassage: a.IsPassage,
		FitsSlot:  a.FitsSlot,
		States:    assetStatesDTO(a.States),
		Slots:     assetSlotsDTO(a.Slots),
	}
	if a.Pack != nil {
		dto.Pack = &TilesetPackDTO{
			ID:   a.Pack.ID,
			Name: a.Pack.Name,
			URL:  a.Pack.URL,
		}
	}
	return dto
}

// assetStatesDTO maps an asset's states. Always returns a non-nil slice — the
// states field is required on the wire (no omitempty), so an asset with no
// states serializes as [] rather than null.
func assetStatesDTO(states []sim.AssetState) []AssetStateDTO {
	out := make([]AssetStateDTO, 0, len(states))
	for i := range states {
		st := &states[i]
		d := AssetStateDTO{
			State:      st.State,
			Sheet:      st.Sheet,
			SrcX:       st.SrcX,
			SrcY:       st.SrcY,
			SrcW:       st.SrcW,
			SrcH:       st.SrcH,
			FrameCount: st.FrameCount,
			FrameRate:  st.FrameRate,
			Tags:       st.Tags,
		}
		if st.Light != nil {
			d.Light = &AssetLightDTO{
				Color:            st.Light.Color,
				Radius:           st.Light.Radius,
				Energy:           st.Light.Energy,
				OffsetX:          st.Light.OffsetX,
				OffsetY:          st.Light.OffsetY,
				PairOffsetX:      st.Light.PairOffsetX,
				FlickerAmplitude: st.Light.FlickerAmplitude,
				FlickerPeriodMs:  st.Light.FlickerPeriodMs,
			}
		}
		out = append(out, d)
	}
	return out
}

// assetSlotsDTO maps an asset's attachment slots. Returns nil when there are
// none — slots carries omitempty, so it's absent on the wire for slot-less
// assets (the common case).
func assetSlotsDTO(slots []sim.AssetSlot) []AssetSlotDTO {
	if len(slots) == 0 {
		return nil
	}
	out := make([]AssetSlotDTO, 0, len(slots))
	for i := range slots {
		out = append(out, AssetSlotDTO{
			SlotName: slots[i].SlotName,
			OffsetX:  slots[i].OffsetX,
			OffsetY:  slots[i].OffsetY,
		})
	}
	return out
}

// spritesFromCatalog maps the sprite catalog to a DTO slice, sorted by ID so
// the response is deterministic (stable client diffs + testable).
func spritesFromCatalog(sprites map[sim.SpriteID]*sim.Sprite) []SpriteDTO {
	out := make([]SpriteDTO, 0, len(sprites))
	for id, sp := range sprites {
		if sp == nil {
			continue
		}
		out = append(out, spriteDTO(id, sp))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// npcBehaviorsFromCatalog maps the attribute-definition catalog to a DTO slice,
// sorted by display name so the editor dropdown is predictable (mirrors v1's
// ORDER BY display_name) and the response is deterministic for tests. Ties on
// display name fall back to slug for a total order.
func npcBehaviorsFromCatalog(defs map[string]*sim.AttributeDefinition) []NPCBehaviorDTO {
	out := make([]NPCBehaviorDTO, 0, len(defs))
	for _, d := range defs {
		if d == nil {
			continue
		}
		out = append(out, NPCBehaviorDTO{Slug: d.Slug, DisplayName: d.DisplayName})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DisplayName != out[j].DisplayName {
			return out[i].DisplayName < out[j].DisplayName
		}
		return out[i].Slug < out[j].Slug
	})
	return out
}

// refreshAttributesFromNeeds maps the canonical sim.Needs registry to the
// refresh-attribute DTO slice for the editor dropdown. Registry order is stable
// (hunger/thirst/tiredness), so no sort is needed; the DisplayLabel is the key
// with an upper-cased first rune ("hunger" -> "Hunger") since needs carry no
// dedicated label field.
func refreshAttributesFromNeeds() []RefreshAttributeDTO {
	out := make([]RefreshAttributeDTO, 0, len(sim.Needs))
	for _, n := range sim.Needs {
		key := string(n.Key)
		label := key
		if key != "" {
			label = strings.ToUpper(key[:1]) + key[1:]
		}
		out = append(out, RefreshAttributeDTO{Name: key, DisplayLabel: label})
	}
	return out
}

// spriteDTO maps one catalog sprite to its render DTO.
func spriteDTO(id sim.SpriteID, sp *sim.Sprite) SpriteDTO {
	dto := SpriteDTO{
		ID:          string(id),
		Name:        sp.Name,
		Sheet:       sp.Sheet,
		FrameWidth:  sp.FrameWidth,
		FrameHeight: sp.FrameHeight,
		Animations:  spriteAnimationsDTO(sp.Animations),
		Behaviors:   sp.Behaviors,
		Animal:      sp.IsAnimal(),
		RenderScale: sp.RenderScale,
		AnchorY:     sp.AnchorY,
		Rig:         sp.Rig,
		Layers:      sp.Layers,
		Stock:       sim.IsStockSprite(sp),
	}
	if sp.Pack != nil {
		dto.Pack = &TilesetPackDTO{
			ID:   sp.Pack.ID,
			Name: sp.Pack.Name,
			URL:  sp.Pack.URL,
		}
	}
	return dto
}

// spriteAnimationsDTO maps a sprite's animation rows. Always returns a
// non-nil slice — animations is required on the wire (no omitempty), so a
// sprite with no animation rows serializes as [] rather than null.
func spriteAnimationsDTO(anims []sim.SpriteAnimation) []SpriteAnimationDTO {
	out := make([]SpriteAnimationDTO, 0, len(anims))
	for i := range anims {
		out = append(out, SpriteAnimationDTO{
			Direction:  anims[i].Direction,
			Animation:  anims[i].Animation,
			RowIndex:   anims[i].RowIndex,
			FrameCount: anims[i].FrameCount,
			FrameRate:  anims[i].FrameRate,
		})
	}
	return out
}

// writeJSON encodes v as the JSON response body. A late encode error (after
// the 200 header is sent) can't be recovered into a status code, so it's
// logged — the client sees a truncated body and re-syncs via its next fetch.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("httpapi: encode response: %v", err)
	}
}

// handleRooms serves the rooms' floor plans (LLM-768): for each structure
// with a room window — a home by its house type's plan (LLM-782) — its grid
// of squares, door, keeper's place and stations. The client draws a person at
// the station on their square (room_square on the agent and the inside/square
// frames). Read from the published snapshot, so it needs no lock.
func (s *Server) handleRooms(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{"rooms": sim.RoomPlans(s.world.Published())})
}
