package httpapi

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
)

// umbilical.go — the read half of the out-of-band debug/control surface. These
// routes are NOT part of the player/client contract; they exist for an operator
// (work / home / jeff) to introspect a running engine over the standard HTTP
// server. Two gates stand between a caller and these handlers:
//
//   1. requireOperator (auth.go): a valid salem-realm token PLUS the llm-memory
//      plugins/administer capability — tighter than the normal read gate, since
//      every player is salem-realm but only operators hold plugins/administer.
//   2. Registration is conditional on SetTelemetry having been called, which
//      cmd/engine does only under UMBILICAL_ENABLED. Off by default → no route.
//
// The read surface is strictly additive and never a driver: it reads the same
// lock-free published snapshot the client routes read, plus the in-memory
// telemetry ring. It cannot influence the simulation (that's the control half,
// built separately and whitelisted). The invariant holds — the engine is fully
// correct with the umbilical disconnected.

// TelemetryRecordDTO is one buffered tick-lifecycle record on the wire. Mirrors
// sim.TickTelemetryRecord; Detail is the structured + REDACTED detail map (the
// sink contract guarantees no raw prompts / LLM responses / private text ever
// land in it), omitted when empty.
type TelemetryRecordDTO struct {
	At        time.Time         `json:"at"`
	ActorID   string            `json:"actor_id,omitempty"`
	AttemptID string            `json:"attempt_id,omitempty"`
	Kind      string            `json:"kind"`
	Detail    map[string]string `json:"detail,omitempty"`
}

// TelemetryStatsDTO is the ring-buffer accounting: how much history is retained
// and whether the buffer is saturating (dropped climbing → reader behind the
// retention window, not an error).
type TelemetryStatsDTO struct {
	Capacity int    `json:"capacity"`
	Size     int    `json:"size"`
	Written  uint64 `json:"written"`
	Dropped  uint64 `json:"dropped"`
}

// UmbilicalTelemetryDTO is the GET /api/village/umbilical/telemetry response:
// the ring's accounting plus the buffered records, oldest first.
type UmbilicalTelemetryDTO struct {
	ContractVersion int                  `json:"contract_version"`
	Stats           TelemetryStatsDTO    `json:"stats"`
	Records         []TelemetryRecordDTO `json:"records"`
}

// TownWoodDTO is the town's firewood (LLM-1580): bundles on its pile, and on carts, all that the
// town has bought, for houses too; those on
// the pile that are for the houses in want, and those taken beyond the share that the
// constable has not noticed yet (LLM-1581).
type TownWoodDTO struct {
	Pile     int `json:"pile"`
	OnCarts  int `json:"on_carts"`
	SetAside int `json:"set_aside"`
	Missing  int `json:"missing"`
}

// UmbilicalStateDTO is the GET /api/village/umbilical/state response: a coarse
// introspection of the running engine off the published snapshot. World embeds
// the same coarse world DTO the client /world route serves; the rest is
// operator-only debug detail (in-flight tick count, entity-table sizes,
// telemetry accounting).
type UmbilicalStateDTO struct {
	ContractVersion int                `json:"contract_version"`
	PublishedAt     time.Time          `json:"published_at"`
	World           WorldStateDTO      `json:"world"`
	TicksInFlight   int                `json:"ticks_in_flight"`
	Counts          UmbilicalCountsDTO `json:"counts"`
	// CoinSupply is the on-map money-supply gauge (LLM-410): total coin held
	// across non-decorative actors, split resident vs transient-visitor.
	// Surfaced here because /state is the daily check-in and the import/export
	// tier is about to start changing the money supply — this makes the inflow
	// observable before it moves. Computed off the snapshot, decoratives excluded.
	CoinSupply sim.CoinSupply `json:"coin_supply"`
	// TownWood is the town's firewood (LLM-1580): bundles on the pile by the Meeting House,
	// and bought ones that a cart has yet to bring.
	TownWood  TownWoodDTO       `json:"town_wood"`
	Telemetry TelemetryStatsDTO `json:"telemetry"`
	// Checkpoint is the durable-checkpoint health summary — surfaced here too
	// (not just on /checkpoint-health) because /state is the daily check-in
	// route, and consecutive_failures is the at-a-glance durability signal.
	Checkpoint sim.CheckpointHealthSnapshot `json:"checkpoint"`
	// WS is the event-hub delivery accounting (WORK-434) — frame-drop /
	// slow-consumer / connected-client health. Surfaced here because /state is
	// the daily check-in route and a silent live-frame drop (the suspected cause
	// of stale-on-client noticeboards) is otherwise invisible off the box. Zero
	// when no event hub is attached (headless/test).
	WS WSDeliveryStatsDTO `json:"ws"`
	// ConfigWarnings (LLM-60) is the live data-config audit: one line per village
	// object that is misconfigured in a tolerated-but-wrong way (today: a gather/
	// eat source with no display_name, which the resolver silently can't reach).
	// Computed off the snapshot on every read via sim.ConfigWarnings, so it
	// reflects live edits, not just boot state. Omitted when clean.
	ConfigWarnings []string `json:"config_warnings,omitempty"`
	// Notices is the change-notice inbox health (LLM-1012): notices pending
	// across all actors, and how many the per-actor bound dropped this run. A
	// rising dropped count means a producer outruns delivery.
	Notices UmbilicalNoticesDTO `json:"notices"`
}

// UmbilicalNoticesDTO summarizes the per-actor change-notice inboxes
// (LLM-1012). Transient: the inbox and the drop counter reset on restart.
type UmbilicalNoticesDTO struct {
	Pending        int    `json:"pending"`
	ActorsWaiting  int    `json:"actors_waiting"`
	DroppedThisRun uint64 `json:"dropped_this_run"`
}

// UmbilicalCountsDTO is the size of each published entity table — a cheap
// "what's loaded right now" view for an operator, derived purely from the
// snapshot (no new plumbing).
type UmbilicalCountsDTO struct {
	Actors         int `json:"actors"`
	Huddles        int `json:"huddles"`
	Scenes         int `json:"scenes"`
	Structures     int `json:"structures"`
	Orders         int `json:"orders"`
	VillageObjects int `json:"village_objects"`
	Quotes         int `json:"quotes"`
	PayLedger      int `json:"pay_ledger"`
	ActionLog      int `json:"action_log"`
	PriceBook      int `json:"price_book"`
}

// handleUmbilicalTelemetry dumps the tick-telemetry ring (oldest first) with
// its accounting. Gated by requireOperator + registered only when the ring is
// attached, so s.telemetry is never nil here.
func (s *Server) handleUmbilicalTelemetry(w http.ResponseWriter, _ *http.Request) {
	recs := s.telemetry.Snapshot()
	out := UmbilicalTelemetryDTO{
		ContractVersion: ContractVersion,
		Stats:           telemetryStatsDTO(s.telemetry.Stats()),
		Records:         make([]TelemetryRecordDTO, 0, len(recs)),
	}
	for _, r := range recs {
		out.Records = append(out.Records, TelemetryRecordDTO{
			At:        r.At,
			ActorID:   string(r.ActorID),
			AttemptID: string(r.AttemptID),
			Kind:      r.Kind,
			Detail:    r.Detail,
		})
	}
	writeJSON(w, out)
}

// handleUmbilicalState serves a coarse introspection of the running engine off
// the published snapshot plus the telemetry ring's accounting.
func (s *Server) handleUmbilicalState(w http.ResponseWriter, _ *http.Request) {
	out := umbilicalStateFromSnapshot(s.world.Published(), s.telemetry.Stats())
	out.Checkpoint = s.checkpointHealth.Snapshot()
	if s.hub != nil {
		out.WS = s.hub.Stats()
	}
	writeJSON(w, out)
}

// umbilicalStateFromSnapshot maps the published snapshot + ring stats to the
// state DTO. A nil snapshot (engine published nothing yet) yields a zero-valued
// world/counts view rather than panicking.
func umbilicalStateFromSnapshot(s *sim.Snapshot, st telemetry.Stats) UmbilicalStateDTO {
	out := UmbilicalStateDTO{
		ContractVersion: ContractVersion,
		Telemetry:       telemetryStatsDTO(st),
	}
	if s == nil {
		return out
	}
	out.PublishedAt = s.PublishedAt
	out.World = worldStateFromSnapshot(s)
	out.TicksInFlight = countTicksInFlight(s)
	out.Counts = UmbilicalCountsDTO{
		Actors:         len(s.Actors),
		Huddles:        len(s.Huddles),
		Scenes:         len(s.Scenes),
		Structures:     len(s.Structures),
		Orders:         len(s.Orders),
		VillageObjects: len(s.VillageObjects),
		Quotes:         len(s.Quotes),
		PayLedger:      len(s.PayLedger),
		ActionLog:      len(s.ActionLog),
		PriceBook:      len(s.PriceBook),
	}
	out.CoinSupply = sim.ComputeCoinSupply(s)
	out.TownWood.Pile = s.Environment.TownWood
	out.TownWood.SetAside, out.TownWood.Missing = s.Environment.TownShare.SetAside, s.Environment.TownShare.Missing
	for _, c := range s.Environment.Carts {
		out.TownWood.OnCarts += c.TownsWood()
	}
	out.ConfigWarnings = sim.ConfigWarnings(s.VillageObjects)
	out.Notices = noticesFromSnapshot(s)
	return out
}

// noticesFromSnapshot totals the pending change notices (LLM-1012) the way
// delivery sees them: Pending counts notices still inside retention at the
// snapshot clock (what perception would show), and ActorsWaiting counts actors
// holding at least one such notice or a live overflow marker (what holds the
// noop gate open). An expired entry can sit in the inbox until the next prune
// point; it is not counted.
func noticesFromSnapshot(s *sim.Snapshot) UmbilicalNoticesDTO {
	out := UmbilicalNoticesDTO{DroppedThisRun: s.NoticesDropped}
	for _, a := range s.Actors {
		if a == nil {
			continue
		}
		live := 0
		for _, n := range a.Notices {
			if !sim.NoticeExpired(n.OccurredAt, s.PublishedAt) {
				live++
			}
		}
		marker := a.NoticeOverflow.ID != 0 && !sim.NoticeExpired(a.NoticeOverflow.At, s.PublishedAt)
		out.Pending += live
		if live > 0 || marker {
			out.ActorsWaiting++
		}
	}
	return out
}

// countTicksInFlight counts actors mid-tick (an LLM tick dispatched but not yet
// resolved) in the snapshot — the headline "is the engine busy" debug signal.
func countTicksInFlight(s *sim.Snapshot) int {
	n := 0
	for _, a := range s.Actors {
		if a != nil && a.TickInFlight {
			n++
		}
	}
	return n
}

func telemetryStatsDTO(st telemetry.Stats) TelemetryStatsDTO {
	return TelemetryStatsDTO{
		Capacity: st.Capacity,
		Size:     st.Size,
		Written:  st.Written,
		Dropped:  st.Dropped,
	}
}

// Action-log view bounds. The action log is retention-bounded in the world
// (hours of history); the umbilical returns a tail of it, capped so a careless
// request can't serialize the whole thing.
const (
	defaultActionsLimit = 200
	maxActionsLimit     = 1000
)

// ActionLogEntryDTO is one committed agent/engine action on the wire. Unlike
// the tick telemetry (which is redacted to mechanics), this is the
// what-actually-happened trail — ActionType + the engine-authored Text + the
// HuddleID context. That content is the point: it's what surfaces an NPC that's
// ticking fine but behaving nonsensically (double-talking, speaking after
// leaving — `HuddleID` empty on a `spoke` is the tell — or oscillating between
// anchors, visible as a repeated `walked` pattern for one actor).
type ActionLogEntryDTO struct {
	ActorID    string    `json:"actor_id"`
	OccurredAt time.Time `json:"occurred_at"`
	ActionType string    `json:"action_type"`
	Text       string    `json:"text,omitempty"`
	HuddleID   string    `json:"huddle_id,omitempty"`
}

// UmbilicalActionsDTO is the GET /api/village/umbilical/actions response: a tail
// of the committed-action log (chronological, oldest-first within the window).
// Total is the full log size before filtering; Returned is how many entries
// this response carries after the optional actor and type filters + limit.
type UmbilicalActionsDTO struct {
	ContractVersion int                 `json:"contract_version"`
	Total           int                 `json:"total"`
	Returned        int                 `json:"returned"`
	Actions         []ActionLogEntryDTO `json:"actions"`
}

// handleUmbilicalActions serves a tail of the world's committed action log off
// the published snapshot. Query params: `actor` (optional — filter to one
// ActorID, e.g. to inspect a single NPC's recent behavior for an oscillation
// pattern), `type` (optional — filter to one action_type, e.g. "produced"; a type that
// is not in the log gives an empty list), `limit` (optional — max entries, default 200, capped at 1000).
// Read-only and lock-free over the snapshot, like the other read routes.
func (s *Server) handleUmbilicalActions(w http.ResponseWriter, r *http.Request) {
	var log []sim.ActionLogEntry
	if snap := s.world.Published(); snap != nil {
		log = snap.ActionLog
	}
	total := len(log)

	q := r.URL.Query()
	actor, actionType := q.Get("actor"), q.Get("type")
	if actor != "" || actionType != "" {
		filtered := make([]sim.ActionLogEntry, 0, len(log))
		for _, e := range log {
			if (actor == "" || string(e.ActorID) == actor) && (actionType == "" || string(e.ActionType) == actionType) {
				filtered = append(filtered, e)
			}
		}
		log = filtered
	}

	limit := parseActionsLimit(q.Get("limit"))
	// Tail: keep the most recent `limit`, preserving chronological order so a
	// per-actor scan reads left-to-right in time (the way an A→B→A oscillation
	// or a leave-then-speak sequence is easiest to spot).
	if len(log) > limit {
		log = log[len(log)-limit:]
	}

	out := UmbilicalActionsDTO{
		ContractVersion: ContractVersion,
		Total:           total,
		Returned:        len(log),
		Actions:         make([]ActionLogEntryDTO, 0, len(log)),
	}
	for _, e := range log {
		out.Actions = append(out.Actions, ActionLogEntryDTO{
			ActorID:    string(e.ActorID),
			OccurredAt: e.OccurredAt,
			ActionType: string(e.ActionType),
			Text:       e.Text,
			HuddleID:   string(e.HuddleID),
		})
	}
	writeJSON(w, out)
}

// parseActionsLimit reads the `limit` query value, clamping to (0, maxActionsLimit]
// and falling back to defaultActionsLimit when absent, unparseable, or <= 0.
func parseActionsLimit(raw string) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return defaultActionsLimit
	}
	if n > maxActionsLimit {
		return maxActionsLimit
	}
	return n
}

// TickerHealthEntryDTO is one interval goroutine's liveness AND its cadence
// contract on the wire (LLM-395).
//
// IntervalSeconds is what the ticker declared it should beat at, and Stale is the
// engine's own verdict against that declaration — so the reader no longer has to
// know every cadence by heart to interpret a LastFire. Registered=false marks a
// ticker that beats but never declared a cadence: it is listed, but it is
// invisible to the ticker_stale alarm, so it reads as a hole in the coverage
// rather than as a healthy ticker.
//
// LastFire is the zero value for a ticker that registered but has not yet beaten
// — normal for the first interval after boot, and permanent for a goroutine that
// never started.
type TickerHealthEntryDTO struct {
	Name            string    `json:"name"`
	Count           uint64    `json:"count"`
	LastFire        time.Time `json:"last_fire"`
	Registered      bool      `json:"registered"`
	IntervalSeconds float64   `json:"interval_seconds"`
	Stale           bool      `json:"stale"`
}

// UmbilicalTickerHealthDTO is the GET /api/village/umbilical/ticker-health
// response: per-interval-goroutine cadence contract + last-fire + cumulative fire
// count, sorted by name. The signal: a ticker goroutine that died or wedged stops
// beating, so a LastFire stale relative to that ticker's DECLARED cadence (or a
// Count that stops advancing across two polls) flags a silently-stopped cadence
// driver. `now` is the server's wall-clock at response time so the operator
// computes staleness without assuming clock alignment.
//
// This is the pull view of the same judgement the ticker_stale alarm makes and
// stamps onto every umbilical response (httpapi/alarms.go) — the alarm carries the
// names, this route carries the per-ticker detail behind them.
//
// The list is COMPLETE: both the sim-package tickers and the cascade-package ones
// (atmosphere, consolidation, storm, visitor, …) fold into the one registry.
type UmbilicalTickerHealthDTO struct {
	ContractVersion int                    `json:"contract_version"`
	Now             time.Time              `json:"now"`
	Tickers         []TickerHealthEntryDTO `json:"tickers"`
}

// handleUmbilicalTickerHealth serves the per-ticker liveness view off the
// world's TickerHealth registry (its own mutex — safe to read off the world
// goroutine). Read-only, like the other umbilical read routes.
func (s *Server) handleUmbilicalTickerHealth(w http.ResponseWriter, _ *http.Request) {
	now := time.Now().UTC()
	entries := s.world.TickerHealthSnapshot()
	out := UmbilicalTickerHealthDTO{
		ContractVersion: ContractVersion,
		Now:             now,
		Tickers:         make([]TickerHealthEntryDTO, 0, len(entries)),
	}
	for _, e := range entries {
		out.Tickers = append(out.Tickers, TickerHealthEntryDTO{
			Name:            e.Name,
			Count:           e.Count,
			LastFire:        e.LastFire,
			Registered:      e.Registered,
			IntervalSeconds: e.Interval.Seconds(),
			Stale:           e.IsStale(now),
		})
	}
	writeJSON(w, out)
}

// UmbilicalWorldCommandHealthDTO is the GET
// /api/village/umbilical/world-command-health response: the liveness of the single
// world command goroutine, measured directly by a periodic no-op probe (LLM-402).
//
// The pull view behind the world_command_stalled alarm, and the sibling of
// /ticker-health: that route says WHETHER the cadence drivers are beating, this one
// says whether the loop they all feed is still serving. When every ticker has gone
// quiet, these two together are what separate "the world is wedged" from "the world
// is fine and the tickers are dying" — a distinction staleness alone cannot make.
//
// It also carries the signal the ALARM deliberately withholds: slowest_round_trip_ms.
// A world loop whose probes are landing at 4.5s of a 5s deadline is about to fall
// over, and that is worth seeing coming — but a successful probe is a successful
// probe, and a fire alarm that fires on "getting slower" is one nobody trusts. The
// early warning belongs on a route you can watch; the alarm stays for emergencies.
type UmbilicalWorldCommandHealthDTO struct {
	ContractVersion int                            `json:"contract_version"`
	Now             time.Time                      `json:"now"`
	Health          sim.WorldCommandHealthSnapshot `json:"health"`
}

// handleUmbilicalWorldCommandHealth serves the world-command liveness view off the
// world's own recorder (its own mutex — safe to read off the world goroutine, which
// is the entire point: a route that had to ASK the world goroutine how it was doing
// would hang in exactly the incident it exists to report). Read-only, operator-gated
// like every other umbilical read.
func (s *Server) handleUmbilicalWorldCommandHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, UmbilicalWorldCommandHealthDTO{
		ContractVersion: ContractVersion,
		Now:             time.Now().UTC(),
		Health:          s.world.WorldCommandHealthSnapshot(),
	})
}

// UmbilicalCheckpointHealthDTO is the GET /api/village/umbilical/checkpoint-health
// response: the durable-checkpoint health snapshot plus the contract version.
type UmbilicalCheckpointHealthDTO struct {
	ContractVersion int                          `json:"contract_version"`
	Health          sim.CheckpointHealthSnapshot `json:"health"`
}

// handleUmbilicalCheckpointHealth serves the durable-checkpoint health view.
// Read-only, like the other umbilical read routes. s.checkpointHealth may be
// nil if the recorder wasn't wired (Snapshot is nil-safe and returns the zero
// value), so the route never panics.
func (s *Server) handleUmbilicalCheckpointHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, UmbilicalCheckpointHealthDTO{
		ContractVersion: ContractVersion,
		Health:          s.checkpointHealth.Snapshot(),
	})
}

// umbilicalBasePath is the umbilical route prefix. The manifest lives at exactly
// this path; every other umbilical route hangs off it (basePath + "/telemetry"
// etc.).
const umbilicalBasePath = "/api/village/umbilical"

// umbilicalRoute describes one umbilical route. It is the single source of truth
// for the surface: Server.Handler iterates the table to register handlers, and
// handleUmbilicalManifest renders the same table — so a route cannot be added
// without it appearing in the manifest, and the manifest cannot claim a route
// that isn't registered. (This is deliberately unlike the old hand-written help
// blobs — e.g. the WarrantKind const list — which silently drifted.)
type umbilicalRoute struct {
	method  string
	path    string
	summary string
	control bool // true = world-mutating; armed only when controlEnabled
	handler http.HandlerFunc
}

// umbilicalRoutes returns the umbilical route table. The handler fields are bound
// method values on s, so this must be called on the live Server. Order here is
// the order routes register and the order the manifest lists them: the manifest
// itself first, then the read surface, then the control whitelist.
func (s *Server) umbilicalRoutes() []umbilicalRoute {
	return append([]umbilicalRoute{
		{http.MethodGet, umbilicalBasePath, "Self-describing manifest of the currently-armed umbilical routes (this endpoint). Tiles in every route (tile_x, tile_y, and x, y where a route takes tiles) are counted from world (0,0), as in the database: negative to the west and the north. World pixels are tile * 32, plus 16 for the middle of the tile.", false, s.handleUmbilicalManifest},

		// Read surface — always armed when the umbilical is enabled.
		{http.MethodGet, umbilicalBasePath + "/telemetry", "Dump the tick-telemetry ring buffer (redacted per-tick lifecycle records, oldest first) with retention accounting.", false, s.handleUmbilicalTelemetry},
		{http.MethodGet, umbilicalBasePath + "/telemetry/summary", "Rolled-up telemetry rates: counts by kind / terminal status / LLM error class, plus mean and p95 tick duration.", false, s.handleUmbilicalTelemetrySummary},
		{http.MethodGet, umbilicalBasePath + "/state", "Coarse engine introspection: phase/tick, in-flight tick count, and per-table entity counts off the published snapshot.", false, s.handleUmbilicalState},
		{http.MethodGet, umbilicalBasePath + "/actions", "Tail of the committed action log (behavioral trail). Query params: actor, type (an action_type, e.g. produced), limit.", false, s.handleUmbilicalActions},
		{http.MethodGet, umbilicalBasePath + "/agent", "One actor's full live picture: needs, position, inventory, rest windows, reactor/warrant state, in-flight move target, recent ticks and actions. Query param: id (required).", false, s.handleUmbilicalAgent},
		{http.MethodGet, umbilicalBasePath + "/agent/prompts", "One actor's recent RENDERED DELIBERATION PROMPTS (what it actually perceived per tick), raw text, oldest first. Query params: id (required), limit (optional, default all retained). Empty when prompt capture is off.", false, s.handleUmbilicalAgentPrompts},
		{http.MethodGet, umbilicalBasePath + "/chat", "One scene's engine<->model exchange: the rendered perception (tx) and the model's responses + tool calls (rx) for that scene_id, oldest first. Query params: scene (required), limit (optional, default all retained). Empty when chat capture is off.", false, s.handleUmbilicalChat},
		{http.MethodGet, umbilicalBasePath + "/reactor", "Tick-eligibility across all actors: warranted / due-now / in-flight / idle counts plus the queued-actor list.", false, s.handleUmbilicalReactor},
		{http.MethodGet, umbilicalBasePath + "/ticker-health", "Per-interval-goroutine liveness: last-fire time and cumulative fire count for each cadence driver.", false, s.handleUmbilicalTickerHealth},
		{http.MethodGet, umbilicalBasePath + "/world-command-health", "Liveness of the single world command goroutine every ticker feeds, MEASURED by a periodic no-op probe rather than inferred from silence: round-trip times, consecutive missed deadlines, and which half of the round-trip expired (queue saturated vs loop wedged). A non-zero consecutive_timeouts means the world is not processing commands; a slowest_round_trip_ms creeping toward the deadline means it is about to stop.", false, s.handleUmbilicalWorldCommandHealth},
		{http.MethodGet, umbilicalBasePath + "/checkpoint-health", "Durable-checkpoint health: last success/failure/attempt times, consecutive-failure streak, totals, and last error. A non-zero consecutive_failures or a stale last_success_at means durability is broken.", false, s.handleUmbilicalCheckpointHealth},
		{http.MethodGet, umbilicalBasePath + "/village-link", "The link to the coordinator, through which this village reaches others (LLM-1543): configured or not, linked or not and since when, why the last try or connection failed (refused has the coordinator's reason), the roads with their state, and message counts. Never the key.", false, s.handleUmbilicalVillageLink},
		{http.MethodGet, umbilicalBasePath + "/coordinator", "How this village stands with its coordinator (LLM-1638), as its owner reads it: state (none, asking, joined, declined, ended, unanswered, lost), coordinator (host name), code (what the owner of the coordinator needs to approve this village), since, linked, message, answer_read, ask_again_at, and requests: the villages that ask to join, in the village on the coordinator's own server (null in any other). Never the key.", false, s.handleCoordinator},
		{http.MethodGet, umbilicalBasePath + "/alarms", "Critical engine-health alarms currently firing: durability broken (the checkpointer has failed N times running), the checkpoint had to clamp impossible values, cadence drivers have stopped beating, or the world command loop is not processing commands. Empty when healthy. The SAME alarms are stamped onto every umbilical response (top-level ALARMS key + X-Umbilical-Alarms header), so you do not need to poll this — it exists for the client's operator ticker.", false, s.handleUmbilicalAlarms},
		{http.MethodGet, umbilicalBasePath + "/errors", "Recent non-2xx responses the engine returned (server-observed) for remote visibility into client-facing failures.", false, s.handleUmbilicalErrors},
		{http.MethodGet, umbilicalBasePath + "/client-errors", "Client-reported (untrusted) runtime-error feed beaconed by the Godot client.", false, s.handleUmbilicalClientErrors},
		{http.MethodGet, umbilicalBasePath + "/client-events", "Durable client-only events the Godot client reports for statistics (untrusted; LLM-880): counts by UTC day and kind over the window, plus the most recent rows. kind=slowdown (the game got slow for a player) adds places: the slowdowns of the whole window by the place where the player was, with a line to read for each. Optional query params: kind, since, until (RFC3339), limit.", false, s.handleUmbilicalClientEvents},
		{http.MethodGet, umbilicalBasePath + "/deadlocks", "Recent locomotion soft-block deadlock hard-stops (mover + occupant + whether re-plan found no detour) for remote visibility into live freeze frequency.", false, s.handleUmbilicalDeadlocks},
		{http.MethodGet, umbilicalBasePath + "/actors", "Full actor roster with live needs (who's starving/exhausted) — the companion read for picking set-needs targets.", false, s.handleUmbilicalActors},
		{http.MethodGet, umbilicalBasePath + "/structures", "Establishment roster off the published snapshot: per structure its keeper(s) (VA, schedule, on-shift, state) and room tally (common/private/staff + private-occupied). Query param: scope=keepered (default) | all.", false, s.handleUmbilicalStructures},
		{http.MethodGet, umbilicalBasePath + "/objects", "Placed village objects off the published snapshot (read side of the object/* control routes): per object its asset, position (world-pixel + tile), display-name, state, owner, entry-policy, loiter-offset, tags, refresh-policy (including each row's live gatherable stock), attached-to, and whether it backs a structure. ALSO the mutable runtime counters: `wear` (accrued maintenance demand on an owned business) and `equipment_use` (LLM-648 deep-maintenance demand, reset by the wright's service), all omitted at zero, and both of which /settings reports the thresholds for but nothing else reads live; plus `hearth_lit_until` (when a hearth's fire burns out), omitted only when the fire has NEVER been lit — a timestamp in the past is kept, and is how a dead fire is told apart from a hearth nobody has ever stoked. Raw numbers only — no derived degraded/needs-repair flag; owner_actor_id + tags + the /settings thresholds are all the terms those judgments take. Query filters (all optional): id, owner, tag, structure — `?tag=business` narrows to the rateable/wearable businesses.", false, s.handleUmbilicalObjects},
		{http.MethodGet, umbilicalBasePath + "/map.png", "A PICTURE (PNG file) of the village from above, drawn from the land and the placed objects: save it to a file and open that. Query params, all optional: x, y, w, h (a part of the map in tiles, the tile_x/tile_y of /objects and /actors; all four together), scale (pixels per tile, default 4), numbers=1 (tile numbers at the edge with a dotted line at each, and a cross at world (0,0)), people=1 (villagers as white dots, players as pink ones; off by default). The picture has no names: /map has them. Tiles are counted from world (0,0), the cross on the picture: negative to the west and the north, and a tile keeps its number for ever.", false, s.handleVillageMapPicture},
		{http.MethodGet, umbilicalBasePath + "/map", "The list beside /map.png: name, kind and tiles of each building, bridge, well, sign and named place, the map's size and version, and where the tiles are in the picture. Takes the same query params. For the same query, a list and a picture belong together when version here is the X-Map-Version header there; if not, get both again. People are not in the version, so dots may have walked on.", false, s.handleVillageMap},
		{http.MethodGet, umbilicalBasePath + "/roads", "The roads to other villages (LLM-1545): the villages that are known here (id, name, open = what the signs say, open_now = if a journey could start in this moment, no_road = there is no road yet, which is not impassable; the signs follow a road by five minutes), and the signs with their tile and words. Set where a sign leads with POST /admin/object/set-leads-to.", false, s.handleRoads},
		{http.MethodGet, umbilicalBasePath + "/connections", "The other villages, and how each connection stands (LLM-1626). link: linked, none (no coordinator), down, or no_list (an older coordinator), with a message. villages: all that a sign can lead to (id, name, online, address), null when there is no list. connections: each village with a sign of ours, a sign to us (their_sign) or a road, with sign (ours, or null) and state: connected, waiting (they have no sign to us), wanted (they have one, we do not), opening, offline, shut (one of the two villages is in no state for travelers), parted (taken away at the coordinator, signs do not bring it back), unknown (not in the list), no_link, old_sign (our sign was set under another coordinator; look at listed_name and address, and say with POST /umbilical/admin/connections/open-again that it is the same village). A road opens when each of the two has a sign to the other, and ends when one goes.", false, s.handleConnections},
		{http.MethodGet, umbilicalBasePath + "/terrain", "The LAND, tile by tile: rows of digits from north to south (the legend is in the answer), with the version that /terrain/paint and /terrain/grow need as base. Query params, all four or none: x, y, w, h (a part of the map in tiles, as for /map.png).", false, byOperator(s.handleLand)},
		{http.MethodGet, umbilicalBasePath + "/pay-ledger", "Live pay-ledger off the published snapshot (most-recent first): per-entry buyer/seller/CONSUMER split, item, qty, coins offered, consume_now, state, timestamps. Reads in-memory state the checkpointed DB lags. Query param: limit (optional).", false, s.handleUmbilicalPayLedger},
		{http.MethodGet, umbilicalBasePath + "/labor-ledger", "Live labor ledger off the published snapshot (most-recent first): per-offer labor_id, worker + employer (id AND name), state (pending/en_route/working/terminal), reward (coins + in-kind goods), duration, huddle/scene ids, and lifecycle timestamps (created/expires/accepted/work-started/working-until/en-route-deadline/resolved). An in-progress hire settles only at completion, so it shows up in no durable view — this is the only live window on it. Query param: limit (optional).", false, s.handleUmbilicalLaborLedger},
		{http.MethodGet, umbilicalBasePath + "/sell-through", "Per-(seller, item) recent sell-through off the published snapshot's price book — the demand + weekly-P&L signal the reseller restock cue reasons against: units sold, sale count, sales coins, buy cost (restocking spend), distinct buyers over a trailing window, highest-throughput first. Query params: actor (filter to one seller), item, window_hours (default 168).", false, s.handleUmbilicalSellThrough},
		{http.MethodGet, umbilicalBasePath + "/pricing", "Market price per good (LLM-1379) as the last recompute worked it out, and why: per good the reference (middle of the recipe's wholesale and retail), the market price and the one before, demand at the last buyer (sales, units; resales left out), unmet demand (expired and refused orders, standing input shortages), sellers' stock, days of cover, days since the last sale, the rule that moved the price (start, pinned, off, stale, reversion, deadband, market_up, market_down) and the limit that bound it (step_cap, reference, floor, ceiling, cost_floor). Tuned by the pricing_* settings; nothing recomputes while pricing_engine_assist is off.", false, s.handleUmbilicalPricing},
		{http.MethodGet, umbilicalBasePath + "/turns", "Raw LLM turn(s) for an NPC straight off memory-api: the composed system_prompt, the perception sent, the model's response, token counts, cost, and provider status/error. Proxied with the operator's own token (the full turn lives only in memory-api, never in the engine). Query params: scene, agent, conversation (a hud-<hex> huddle id), since, status, limit (all optional).", false, s.handleUmbilicalTurns},
		{http.MethodGet, umbilicalBasePath + "/huddles", "List ACTIVE huddles (live conversations): members with per-member recent-utterance counts, structure, started/last-activity times — spot a stuck or one-sided huddle at a glance. In-memory, so only the currently-running engine's huddles.", false, s.handleUmbilicalHuddles},
		{http.MethodGet, umbilicalBasePath + "/npc-routes", "Live NPC ROUTE state (town crier tour / washerwoman run / constable rounds): per route its label, phase, install gen, stop cursor + full stop list, whether he has reached the current stop, whether he is dwelling, and whether a dwell timer is present. `dwell_timer_present` is the one to read for a stalled carrier — `dwelling` alone cannot tell 'parked on a dwell' from 'parked with nothing left to move him' (LLM-537); it reports pointer PRESENCE, so false is the trustworthy direction (no dwell scheduled), while true can briefly outlive a fired timer. Two arrival fields on purpose: `arrived_at_current_stop` is the route's own strict dispatch condition (exact tile), `reached_current_stop_on_foot` the tolerant co-location test — a carrier who walked himself to the stop reads true/false respectively, and that gap has been a real bug shape (LLM-530, LLM-531). /agent reports the current WALK LEG; this reports the route driving it. In-memory and never persisted, so only the currently-running engine's routes. Query param: actor (optional, filters to one carrier; unknown actor yields an empty list).", false, s.handleUmbilicalNPCRoutes},
		{http.MethodGet, umbilicalBasePath + "/summon-errands", "Live summon errands (state machine + per-state timestamps) PLUS a bounded ring of recently finished ones with outcomes (met / expired / refused / …) — the diagnosis lens for 'the keeper agreed and no one came' (LLM-414). In-memory, so only the currently-running engine's errands.", false, s.handleUmbilicalSummonErrands},
		{http.MethodGet, umbilicalBasePath + "/huddle", "One huddle's detail: members (with per-member recent-utterance counts) + the recent-conversation ring (oldest first). conversation_id pivots to /turns?conversation= for the full raw turns. Query param: id (required). In-memory: a just-concluded huddle is still fetchable by id while retained (until the next boot clears it); for a durable past-huddle lookup use /turns?conversation= (raw LLM turns) or /transcript?huddle= (committed both-speaker transcript).", false, s.handleUmbilicalHuddle},
		{http.MethodGet, umbilicalBasePath + "/transcript", "Complete durable committed-action transcript of one huddle (every participant — agent, player, engine — oldest-first) read from agent_action_log: the durable companion to the retention-bounded /huddle ring. Query param: huddle (required).", false, s.handleUmbilicalTranscript},
		{http.MethodGet, umbilicalBasePath + "/settlements", "Durable accepted pay-with-item settlements off the agent_action_log 'paid' beat, most-recent first — the audit lens for 'did a free-food settlement happen' (each row carries coins + barter goods + a `free` flag, so a give-away is unambiguous). Reaches settlements that happened outside a huddle, unlike /transcript. Optional query params: actor (buyer id — a RESIDENT's actor uuid; a transient visitor's rows carry actor_id NULL, so find a traveler's purchases by buyer_name and expect an empty buyer_id on them), since, until (RFC3339), ledger (a ledger id), limit. Rows from before LLM-105 carry has_legacy=true (no goods leg recorded).", false, s.handleUmbilicalSettlements},
		{http.MethodGet, umbilicalBasePath + "/recipes", "Live item-recipe catalog (read side of recipe/set): per recipe its output batch, production rate, inputs, optional boost_inputs, and wholesale/retail price. Query param: item (filter to one, case-insensitive against the canonical catalog key).", false, s.handleUmbilicalRecipes},
		{http.MethodGet, umbilicalBasePath + "/items", "Live item catalog (read side of item/set-satisfies): per item kind its label, category, capabilities, eat-here-only flag, and per-need satiation entries (immediate amount + dwell triple where authored). Production rate/inputs/price live on /recipes. Query param: item (filter to one, case-insensitive against the canonical catalog key).", false, s.handleUmbilicalItems},
		{http.MethodGet, umbilicalBasePath + "/narration", "Live NARRATION PHRASE REGISTRY — every pool the engine speaks from directly (businessowner greet/farewell per flavour, the lodging day-cycle pools, the NPC retire farewell, the establishment closing call), with the compile-time `seed` lines and the LLM-generated `extra` lines kept APART. That split is the point: 'is this line ours or the model's' is otherwise unanswerable off the box, and a drifted pool had to be diagnosed by inference (LLM-535, where a reserved farewell expanded from a leave-taking into 'Off with you, now.'). `description` is the meta prose the expansion prompt is built from — the wording that produced the lines beside it. Also carries the draw/cap state: `draws` (TRANSIENT — the counters are not checkpointed and the village restarts often, so a low count means a recent restart, not silence), `expands_at_draws` (the next nudge threshold, ABSENT when the pool will never expand again because it is at cap), `in_flight`, `at_cap`. The merged pool lives only in memory, so this is the ONLY read of what the engine is actually drawing from — the narration_pool_expansion table shows persisted rows, not the merge. Query param: key (optional, filters to one pool, case-insensitive against the registry key; unknown key yields an empty list).", false, s.handleUmbilicalNarration},
		{http.MethodGet, umbilicalBasePath + "/settings", "Live world settings. `all` is EVERY setting key the engine loads, as raw stored-string values, with per-key write metadata in `all_meta` (value kind, whether a write takes effect immediately / on_restart / is unaudited, whether it persists) — the complete read side, and the map to drive settings/set from. The named fields alongside it are unchanged and report EFFECTIVE values for the knobs whose consumers clamp them (a stored 0 resolving to a default, a return-max clamping up to its companion min); where a key appears in both and differs, that difference is the clamp.", false, s.handleUmbilicalSettings},

		// Control whitelist — world-mutating; armed only when control is also enabled.
		{http.MethodPost, umbilicalBasePath + "/nudge", "Force a reactor tick for one actor, optionally with a message in one of two forms. form \"urge\" (the default) shows the message on that one turn as an in-world felt impulse (\"You feel a strong, insistent pull: ...\"). form \"news\" tells the villager a fact: the message (required, past tense, a statement of fact) is recorded as an operator_news change notice and renders under \"## While you were not looking\" with no pull line. It is an ordinary notice-inbox entry: it waits until a turn that showed it answers (a failed turn leaves it), is saved at the next DB checkpoint, ages out after 48 hours, and can be folded into the overflow marker when the inbox is full. An accepted nudge (stamped) wakes a sleeping villager; a sleeping player is not woken. While the nudge waits for its turn, it blocks the automatic bedtime for up to ten minutes. Body: {actor_id, message?, form?}. Returns {actor_id, stamped, directive, form, news, was_asleep, woken, sleeping_until?}; directive is the urge line, news is whether the notice was recorded in the inbox (not yet saved to the DB), sleeping_until is the wake time he had.", true, s.handleUmbilicalNudge},
		{http.MethodPost, umbilicalBasePath + "/phase", "Force a day/night phase transition. Body: {phase}.", true, s.handleUmbilicalPhase},
		{http.MethodPost, umbilicalBasePath + "/weather", "Force the world weather to storm or clear on demand — ungated by PC presence, so it works on an empty village for demo/testing (LLM-117). Body: {weather}.", true, s.handleUmbilicalWeather},
		{http.MethodPost, umbilicalBasePath + "/snow", "Set the snow cover lying on the village, in whole units 0 (none) to 100, so the snowy ground, trees and roofs can be seen out of winter (LLM-850). It then builds in a winter storm and melts on its own. The response names the tier it shows (none / dusting / light / deep; thresholds are the snow_tier_* settings). Body: {cover}.", true, s.handleUmbilicalSnow},
		{http.MethodPost, umbilicalBasePath + "/settle", "Clear one actor's pending warrant cycle (stop a spiraling NPC). Body: {actor_id}.", true, s.handleUmbilicalSettle},
		{http.MethodPost, umbilicalBasePath + "/rotate", "Force a daily-rotation pass. Body: {tag?}.", true, s.handleUmbilicalRotate},
		{http.MethodPost, umbilicalBasePath + "/settings/set", "Set ANY world setting by key (LLM-577) — the generic write that covers every key GET /settings reports under `all`, including the ones no bespoke route ever got: the whole visitor_* family, world_dawn_time / world_dusk_time, the cold and hearth rates. value is a string in the setting table's own encoding (\"570\", \"true\", \"19:00\"; a duration is a scalar whose unit comes from the key suffix). Persisted on the next checkpoint. The response's takes_effect says whether the running village picks the change up now (immediately), only after a restart (on_restart), or whether that has not been audited for this key (unaudited). Body: {key, value}.", true, s.handleUmbilicalSettingSet},
		{http.MethodPost, umbilicalBasePath + "/npc/create", "Place a sprite-only NPC — in practice an animal into a pen — on the running engine (LLM-689): the operator-gated sibling of /admin/npc/create, which requires an in-world admin actor. World-pixel position. A blank name takes the default: an animal sprite is named for its species, deduped (\"Sheep\", \"Sheep 2\"), anything else \"Villager\". Born decorative, broadcast to clients, persisted on the next checkpoint. Body: {sprite_id, x, y, name?}.", true, s.handleUmbilicalNPCCreate},
		{http.MethodPost, umbilicalBasePath + "/npc/set-schedule", "Set an NPC's work-shift window on the running engine (LLM-577) — the operator-gated sibling of /admin/npc/set-schedule, which requires an in-world admin actor and so is unreachable for operators. Bounds are minute-of-day in the WORLD timezone, not UTC. Both omitted clears the window (inherit world dawn/dusk); supplying one without the other is rejected. Persisted on the next checkpoint, so no engine restart. Body: {npc_id, schedule_start_minute, schedule_end_minute}.", true, s.handleUmbilicalNPCSetSchedule},
		{http.MethodPost, umbilicalBasePath + "/settings/need-threshold", "Live-tune one need's red-line threshold. PERSISTED across restart as of LLM-577 (the registry carries the *_red_threshold keys into the checkpoint) — it no longer resets. Body: {need, value}.", true, s.handleUmbilicalNeedThreshold},
		{http.MethodPost, umbilicalBasePath + "/settings/huddle-loop", "Live-tune the huddle conversational-loop sweep (LLM-159): master enable + thresholds, PERSISTED across restart. All fields optional, at least one required. Body: {timeout_seconds? (0 disables the sweep), repeat_percent? (1-100), cadence_seconds?}.", true, s.handleUmbilicalHuddleLoop},
		{http.MethodPost, umbilicalBasePath + "/settings/seek-work-ceiling", "Live-tune the seek-work coin ceiling (LLM-194): a workless worker stops seeking/soliciting work at/above this coin balance and drains its purse via ordinary consumption. PERSISTED across restart. Body: {coin_ceiling (>=1)}.", true, s.handleUmbilicalSeekWorkCeiling},
		{http.MethodPost, umbilicalBasePath + "/settings/seek-work-need-margin", "Live-tune the seek-work→eat redirect margin (LLM-276): a workless idle worker whose hunger/thirst sits within this many points below its red-line, and who can resolve it now (carries food, holds coin, or a free source is nearby), is woken to eat/drink instead of to seek work. PERSISTED across restart. Body: {margin (>=1)}.", true, s.handleUmbilicalSeekWorkNeedMargin},
		{http.MethodPost, umbilicalBasePath + "/settings/labor-produce-boost", "Live-tune the per-worker produce boost (LLM-224): each worker laboring at their employer's establishment adds this percent of the keeper's base rate to the produce tick, so a wage buys real output. PERSISTED across restart. Body: {boost_pct (>=0; 0 disables)}.", true, s.handleUmbilicalLaborBoost},
		{http.MethodPost, umbilicalBasePath + "/settings/merchant-coin-floor", "Live-tune the merchant working-capital floor (LLM-294): a keeper whose purse dips below this AND is sitting on unsold sellable stock is steered to conserve coin (hold off buying, sell down its shelves) instead of restocking. PERSISTED across restart. Body: {coin_floor (>=0; 0 disables)}.", true, s.handleUmbilicalMerchantCoinFloor},
		{http.MethodPost, umbilicalBasePath + "/settings/eco-mode", "Live-tune eco mode (LLM-313): while no player character has a fresh presence stamp, the reactor paces social-bucket warrant cycles (npc_spoke, huddle beats) by social_gap_seconds and economy-bucket cycles (restock, production choice, farm upkeep, stall repair, seek work) by economy_gap_seconds; survival/duty/commerce warrants are never slowed. The plain idle backstop also pauses while unwatched (visitor spawning does not — the visitor cascade runs even unwatched, LLM-502). PERSISTED across restart. All fields optional, at least one required. Body: {enabled?, social_gap_seconds?, economy_gap_seconds?, audience_idle_seconds?} — gaps >= 0 (0 disables that throttle) and strictly below the warrant stale horizon (MaxWarrantAge, default 90s) so a parked cycle always comes due before it can age out. audience_idle_seconds > 0 (LLM-466) is how long a connected client may go with NO player input before it stops counting as an audience and the candle prompt asks; a click on the prompt (POST /api/village/pc/attend) restores it. Shorten it to verify eco engagement live without waiting out the 1h default.", true, s.handleUmbilicalEcoMode},
		{http.MethodPost, umbilicalBasePath + "/grant", "Give or claw back coins/items to/from any actor. Body: {actor_id, coins?, items?}.", true, s.handleUmbilicalGrant},
		{http.MethodPost, umbilicalBasePath + "/set-needs", "Set an actor's needs to ABSOLUTE values [0..24]. Body: {actor_id} or {all:true}, plus {needs:{\"hunger\":20,\"tiredness\":0}} (unlisted needs untouched). Omit needs to set every need to 0 (back-to-0 shortcut). Setting tiredness to 0 also clears the actor's rest window.", true, s.handleUmbilicalSetNeeds},
		{http.MethodPost, umbilicalBasePath + "/set-position", "Teleport an actor to a walkable TILE coordinate (the units /actors reports). Cancels any in-flight walk, reconciles inside-structure attribution, and removes the actor from a huddle it was displaced away from. Unwalkable/out-of-bounds targets are refused. Body: {actor_id, x, y}.", true, s.handleUmbilicalSetPosition},
		{http.MethodPost, umbilicalBasePath + "/client-trigger", "Run a client-only effect on ONE player's client (LLM-881): emits the same ClientTrigger event engine code emits; the hub sends the client_trigger frame only to that player's sockets. Kinds are an allowlist (treeline_figure). Not queued: connected=false means no socket could receive it. Body: {actor_id, kind, detail?}.", true, s.handleUmbilicalClientTrigger},
		{http.MethodPost, umbilicalBasePath + "/route", "Force an NPC route (town_crier / washerwoman / constable) to dispatch NOW, bypassing the schedule-window (crier/washerwoman) or interval (constable) gate — reproduce a crier tour or a constable rounds tour on demand instead of waiting for a boundary or restart. Does NOT consume the real schedule boundary / rounds stamp. Body: {attr, start?}.", true, s.handleUmbilicalRoute},
		{http.MethodPost, umbilicalBasePath + "/worker/provision", "Mint a sprite-only DECORATIVE into a live Worker: assign a backing VA (default salem-vendor), grant the `worker` attribute, and reclassify its Kind in memory so it comes online and takes solicit_work jobs WITHOUT a restart (the checkpoint persists the link+attribute for the next reload). Refuses an already-live NPC (409). An unscheduled worker is then day-active on the world dawn/dusk window automatically (LLM-137). Body: {actor_id, agent?}.", true, s.handleUmbilicalProvisionWorker},
		{http.MethodPost, umbilicalBasePath + "/worker/retire", "Retire an actor from Worker duty (inverse of worker/provision): remove the `worker` attribute so the seek-work backstop + solicit_work no longer engage it — live, no restart (removing an attribute doesn't change Kind, so no reclassify and no race). With {to_decorative:true} it ALSO unlinks the VA, reclassifies to decorative, and resets reactor state so the actor goes fully inert (zero LLM cost; re-provision to bring it back). Body: {actor_id, to_decorative?}.", true, s.handleUmbilicalRetireWorker},
		{http.MethodPost, umbilicalBasePath + "/visitor/depart", "Send a visitor away NOW (LLM-701): ends his stay, voids his open and in-flight turn and gives him no further turn (he cannot speak or move_to on his way out), and starts the normal walk to a map edge; cleanup removes him ~5 min later wherever he stands, and a returner keeps his comeback schedule. A visitor already walking out on his natural departure keeps that walk and is only silenced. 409 for a non-visitor. Body: {actor_id}. Response walk: started | no_route | already_departing.", true, s.handleUmbilicalDepartVisitor},
		{http.MethodPost, umbilicalBasePath + "/visitor/spawn", "Bring a visitor in NOW (LLM-790): a passer-through, or a merchant buying or selling. No afternoon window, no concurrent cap, no roll, and no carter or shortage peddler in his place; the arrival itself (persona — a due returner first — errand, edge tile, broadcast, walk in) is the cascade's own. A buyer or seller whose errand the economy cannot service arrives a passer-through (merchant false). 409 when no visitor could arrive (every persona of the class already here, or no destination or edge tile; the engine log says which). Body: {kind?: \"passer\"|\"buyer\"|\"seller\"} (default passer). Response: {actor_id, display_name, archetype, merchant}.", true, s.handleUmbilicalSpawnVisitor},
		{http.MethodGet, umbilicalBasePath + "/away", "Who belongs to the village and is not in it (LLM-1542): villagers on a journey (status away), guests from other villages who have gone home (left), and guests who are held still because their home does not say that they may be here (held). With another village: the trip, that village, and when it last said anything of him. Per person: since when, and the coins and goods he took. What he left at home is in his row.", false, s.handleUmbilicalAway},
		{http.MethodPost, umbilicalBasePath + "/away/send", "Take a villager out of the village NOW (LLM-1542): nothing sees, wakes or trades with him until /away/return. He takes the coins and goods named, out of what he has; the rest stays at home. His shop locks, his neighbors know that he is away, a player who lodges with him keeps the room without paying. 409 with the reason while something needs him here (an open order, a job or its wages, a court case, a summons, asleep, on a round, in the middle of something) or when he is away already; 422 for a player, a traveler or an animal, or for more than he has. With village (the id of a village that a road sign here leads to) he goes there and is a guest (LLM-1546): 409 when the road is not open; what that village does not let in stays at home. Body: {actor_id, coins?, items?: [{item_kind, qty}], village?, nights?}. nights is 1 to 3, and 1 when it is not said. What limits the choice of a villager himself (LLM-1551: travel_max_away, travel_every_days, the hour, who keeps the Tavern or the Inn) does not count here.", true, s.handleUmbilicalAwaySend},
		{http.MethodPost, umbilicalBasePath + "/away/return", "Bring a villager back from his journey (LLM-1542). He comes in on the road at the edge of the map with the purse and pack he took, and walks from there. Nothing is charged or produced for the time he was gone. 404 when he is not away. Somebody who is in another village cannot be here as long as he may be there: then that village is asked to send him home, and the answer has called_home. When it does not send him, he comes home by himself, about 15 minutes after its last word. A guest from another village is sent to the road and home. Body: {actor_id}.", true, s.handleUmbilicalAwayReturn},
		{http.MethodPost, umbilicalBasePath + "/tavern/gather", "Call the villagers to the Tavern NOW for a merry night (LLM-1214). The fiddler, if free, and others who are off work with no urgent need walk there, one after another over a few minutes, a sleeper woken to come; nothing sends them home while it lasts, the fiddler plays, and every three minutes somebody livens up the room or orders food or drink. It ends after its minutes, when no player has been there for 15, or by /tavern/gather/end. 409 when one is under way, no keeper is up at the Tavern, or nobody is free. Body: {guests?: 1-14 (default 9), minutes?: 1-240 (default 120)}. Response: {structure_id, until, guests: [names asked, in order; one busy by then gives way to another]}. A guest who leaves with 15 minutes or more to go is replaced by the next one waiting.", true, s.handleUmbilicalTavernGather},
		{http.MethodPost, umbilicalBasePath + "/tavern/gather/invite", "Ask one villager, by name, to the night /tavern/gather started (LLM-1353): a guest who left, the fiddler for example. They walk there now, a sleeper woken to come, and are a guest on top of the number asked for. Response: {actor_id, name, outcome: coming | here (in the room already) | already_guest (nothing changed), woken, until}. 409 with the reason when none is under way or they cannot come (on shift, on a break, hired, out on a round, busy, an urgent need, a traveler or player, no way there); 422 for a name nobody, or more than one, has. Body: {name}.", true, s.handleUmbilicalTavernInvite},
		{http.MethodPost, umbilicalBasePath + "/tavern/gather/end", "End the night /tavern/gather started, now (LLM-1214). Guests on their way turn back; those still there get an urge to go home. 409 when none is under way. Body: {}.", true, s.handleUmbilicalTavernGatherEnd},

		// Object lifecycle (LLM-61) — live add/edit/remove of placed village objects.
		// The operator-gated counterparts to /admin/object/* (same sim Commands,
		// without the in-world admin-actor gate operators can't pass).
		// The land (LLM-1611).
		{http.MethodPost, umbilicalBasePath + "/terrain/paint", "Paint a rectangle of the land. Works at once. Body: {x, y (the north-west tile), rows (one string per row from north to south, a digit per tile, '.' leaves a tile as it is; the digits are in the legend of GET /terrain), base (the version from GET /terrain or from the last change), dry_run?}. Response: {version, part, changed}. 409 when the land has changed since base. It does not look at what stands there.", true, byOperator(s.handleLandPaint)},
		{http.MethodPost, umbilicalBasePath + "/terrain/grow", "Make the map bigger on one side. Works at once, and no tile, person or thing gets another place or number. Body: {side (north|east|south|west), count (rows or columns), base, rows? (the new land, drawn as for /terrain/paint; without it roads, water and thick woods at the edge go straight on and the rest is dark grass), dry_run?}. Response: {version, land, added, edge: [{kind, from, to, goes_on}], signs: [{id, name, x, y}]}: the roads and waters that met the old edge, and the road signs that would no longer stand at the end of their road; move those to its new end.", true, byOperator(s.handleLandGrow)},
		{http.MethodPost, umbilicalBasePath + "/terrain/undo-grow", "Take the last growth back (up to five, the last one first). Refused with 409 while something stands on that land or somebody walks there; the answer names them. What was painted since on the land that stays is kept, or put back too with ground=true. Body: {base, ground?, dry_run?}. Response: {version, land, grown_at, grown_by, painted}. A dry run tells of this moment: people walk about.", true, byOperator(s.handleLandUndoGrow)},

		{http.MethodPost, umbilicalBasePath + "/object/create", "Place a new village object (operator live-ops). World-pixel position. Body: {asset_id, x, y, attached_to?}.", true, s.handleUmbilicalObjectCreate},
		{http.MethodPost, umbilicalBasePath + "/object/move", "Reposition a placed village object to a new world-pixel anchor. Body: {object_id, x, y}.", true, s.handleUmbilicalObjectMove},
		{http.MethodPost, umbilicalBasePath + "/object/delete", "Remove a placed village object and its attached overlays (refused for a structure-backed object). Body: {object_id}.", true, s.handleUmbilicalObjectDelete},
		{http.MethodPost, umbilicalBasePath + "/object/set-display-name", "Set or clear a placed object's display-name override (e.g. name a nameless gather/eat source live). Body: {object_id, display_name}.", true, s.handleUmbilicalObjectSetDisplayName},
		{http.MethodPost, umbilicalBasePath + "/object/set-state", "Set a placed object's current_state (free-form catalog state; unknown renders as the asset fallback). Body: {object_id, state}.", true, s.handleUmbilicalObjectSetState},
		{http.MethodPost, umbilicalBasePath + "/object/set-owner", "Set or clear a placed object's owning actor (empty owner_actor_id clears). Body: {object_id, owner_actor_id}.", true, s.handleUmbilicalObjectSetOwner},
		{http.MethodPost, umbilicalBasePath + "/object/set-loiter-offset", "Set or clear a placed object's loiter offset (both x,y or neither). Body: {object_id, x?, y?}.", true, s.handleUmbilicalObjectSetLoiterOffset},
		{http.MethodPost, umbilicalBasePath + "/object/set-entry-policy", "Set a placed object's entry policy (\"\", open, owner-only, closed). Body: {object_id, entry_policy}.", true, s.handleUmbilicalObjectSetEntryPolicy},
		{http.MethodPost, umbilicalBasePath + "/object/add-tag", "Add a per-instance tag to a placed object (idempotent). Body: {object_id, tag}.", true, s.handleUmbilicalObjectAddTag},
		{http.MethodPost, umbilicalBasePath + "/object/remove-tag", "Remove a per-instance tag from a placed object (idempotent). Body: {object_id, tag}.", true, s.handleUmbilicalObjectRemoveTag},
		{http.MethodPost, umbilicalBasePath + "/object/set-refresh", "Replace a placed object's refresh-policy set wholesale (empty rows clears; the partner to set-display-name for fixing a gather/eat source live). Body: {object_id, rows}.", true, s.handleUmbilicalObjectSetRefresh},

		// Things to look at closely (LLM-1563), and the words on them.
		{http.MethodGet, umbilicalBasePath + "/texts", "The texts a player can find, by group, index and language, and which placed objects show which (LLM-1563). SPOILERS: what the stones say is for players to discover. Query param: group (filter to one).", false, s.handleUmbilicalTexts},
		{http.MethodPost, umbilicalBasePath + "/text/set", "Write one text (LLM-1563); PERSISTED. The words are kept on this server only, never in the public repository. Lines: \"# \" before a line makes it large, \"_\" makes it slanted, letters between \"~\" are worn away, an empty line is a gap. An empty body removes the text. Body: {group, index, language? (default \"en\"), body}.", true, s.handleUmbilicalTextSet},
		{http.MethodPost, umbilicalBasePath + "/object/set-look", "Make a placed object one that a player can look at closely (LLM-1563); PERSISTED. picture is a file in client/assets/looks/ without its extension; group and index name the text on it; without that text the object stays an ordinary one. An empty picture takes the look away. A player already in the game sees the change after their next load. Body: {object_id, picture, group, index}.", true, s.handleUmbilicalObjectSetLook},

		// Restock policy (LLM-95) — live per-entry edit of what an NPC
		// produces / restocks / forages at work. Mutates the actor's attribute
		// params and re-projects RestockPolicy; durability rides the attribute
		// checkpoint.
		{http.MethodPost, umbilicalBasePath + "/restock/set", "Add or update one restock entry on an actor (produce/buy/forage). Validates the item exists; a produce entry requires a recipe. Body: {actor_id, item, source, cap}.", true, s.handleUmbilicalRestockSet},
		{http.MethodPost, umbilicalBasePath + "/restock/remove", "Remove one restock entry (by item) from an actor. Body: {actor_id, item}.", true, s.handleUmbilicalRestockRemove},

		// Stall wear (LLM-118) — live-tune the market-stall wear/repair knobs
		// without a restart; applied in memory and persisted on the next checkpoint.
		{http.MethodPost, umbilicalBasePath + "/object/damage", "Break a well, an owned business or a minor-work object (by id) now, or mend any damaged site without a bounty — a road obstacle is removed (LLM-654/675/677 damage events). No roll and no guards beyond the kind. Body: {id, action: \"damage\"|\"storm\"|\"repair\"}.", true, s.handleUmbilicalObjectDamage},
		{http.MethodPost, umbilicalBasePath + "/road/damage", "Bring a tree down across a road now (LLM-677): a random fallen-tree asset at a random site that cuts a road with open ground around it. No roll and no guards beyond a free site. Returns the obstacle id; mend it via /object/damage. Body: {action: \"damage\"|\"storm\"}.", true, s.handleUmbilicalRoadDamage},
		{http.MethodPost, umbilicalBasePath + "/minor/damage", "Break a minor work NOW (LLM-790): a fence rail down, a signpost arm crooked, or a crate lid loose. No roll and no open cap. With id, that object (it must be able to break now — a fence needs sound neighbours to sag into); else a random candidate, narrowed by form. 400 an unknown form, 404 an unknown id, 409 when nothing (or not that object) can break into that form now. Mend it via /object/damage. Body: {id?, form?: \"fence\"|\"signpost\"|\"crate\"}. Response: {id, state, form}.", true, s.handleUmbilicalMinorDamage},

		// What needs the players (LLM-1642).
		{http.MethodGet, umbilicalBasePath + "/attention", "The list \"For your attention\" (LLM-1642): the lines that are set now (kind, for all admins or one player, title, text, ids), and for each player how many letters he has, by kind, with unread, kept and seen. Without the texts of the letters.", false, s.handleUmbilicalAttention},

		// Player story missions (LLM-892).
		{http.MethodGet, umbilicalBasePath + "/story", "Player story missions (LLM-892): each player's Standing, rank, the story view the client gets (open beat + popups not yet closed, same shape as /pc/me story) and the raw pc_story_mission rows. Every player with a login by name, or one with ?id=<actor>.", false, s.handleUmbilicalStory},
		{http.MethodPost, umbilicalBasePath + "/story/reset", "Wipe one player's story (rows, Standing, rank-seen mark) and start it again (LLM-892): the start beats are offered, and what the world already shows done (a pitched tent, a lit fire) is caught up at once. For testing. The next checkpoint sweeps the old rows. Body: {actor_id}.", true, s.handleUmbilicalStoryReset},
		{http.MethodPost, umbilicalBasePath + "/story/standing", "Move one player's Standing up or down (LLM-895): delta is added (negative lowers it), never below 0. The rank follows, and the player sees a rank-up or rank-down popup. Audited. Body: {actor_id, delta, reason?}. Answers {applied, story}: applied is smaller than delta when Standing would have gone below 0.", true, s.handleUmbilicalStoryStanding},
		{http.MethodPost, umbilicalBasePath + "/story/rank/set", "Move one rank's Standing threshold live (LLM-895): writes standing_rank, then the live ladder (renormalized — a threshold moved past another rank reorders them), and every player gets their story again. The bottom rank stays at 0. Body: {id, at>=1}. Answers the ladder. 404 no such rank above the bottom; 503 when not wired.", true, s.handleUmbilicalStoryRankSet},

		// The magistrates (LLM-695): the docket and rulings, seeding a case, and
		// hearing every pending case now.
		{http.MethodGet, umbilicalBasePath + "/court/cases", "The magistrates' docket and rulings (LLM-695), newest first: who brought each matter, the parties, the complaint, and for a ruled case the result, any pay order (ordered vs paid) with the open orders it ended (LLM-1266), and the magistrate's words. from_floor: the Magistrate opened it himself, for somebody who spoke to him on the open floor (LLM-1329).", false, s.handleUmbilicalCourtCases},
		{http.MethodPost, umbilicalBasePath + "/court/file", "Put a matter on the docket as if the named villager brought it (LLM-695). No daily limit. It is heard at the next sitting, or at once via /court/sit. Body: {filed_by, parties: [names], complaint}.", true, s.handleUmbilicalCourtFile},
		{http.MethodPost, umbilicalBasePath + "/court/call", "Call the village to the Meeting House NOW (LLM-1322). The villagers named are summoned (a sleeper is woken), everyone else who is awake is invited; each gets a turn with the call and decides alone whether to walk there. A summoned villager who has not set out is asked again every 5 minutes until the court sits. It ends at its time or by /court/call/end. 409 while a call stands; 422 for an unknown name or no matter. Body: {names?: [villagers to summon], matter: one line, minutes?: until it sits, 1-60 (default 20), sits_minutes?: how long it may sit, 1-120 (default 45)}. Response: as GET /court/call.", true, s.handleUmbilicalCourtCall},
		{http.MethodGet, umbilicalBasePath + "/court/call", "How the call to court stands (LLM-1322): {called: false}, or the matter and times, who is summoned and invited with where each is (here, coming, away, asleep) and how many turns they have had with it, everyone present in the Meeting House and on the way there (players and travelers too), and anyone named who cannot be called.", false, s.handleUmbilicalCourtCallStatus},
		{http.MethodPost, umbilicalBasePath + "/court/call/end", "End the call to court now (LLM-1322). Those in the room or on the way get a turn with the news. 409 when none stands. Body: {}.", true, s.handleUmbilicalCourtCallEnd},
		{http.MethodPost, umbilicalBasePath + "/court/sit", "Hear every pending case now, regardless of the sitting time (LLM-695). Runs in the background; returns the case ids being heard. Without a body, or with live false, he rules without an audience. With live true the Magistrate holds a court in the Meeting House (LLM-1321), also with the setting court_live off: he reads now, the village is called when he has read, and he comes in after the given minutes. Watch it with GET /court/call and GET /court/room. Until he comes in, /court/sit/cancel calls it off. 409 while a sitting or a court is under way, or when there is no Meeting House. Body (optional): {live?: bool, minutes?: until he comes in, 1-60 (default 10)}.", true, s.handleUmbilicalCourtSit},
		{http.MethodPost, umbilicalBasePath + "/court/sit/cancel", "Call off a court in the Meeting House that is being prepared (LLM-1327), forced or the day's own: the Magistrate stops reading, the call to court ends, and those on the way hear that it will not sit. The cases stay on the docket: one that is due by the clock is then heard without an audience, as on a day without a live court. 409 when none is being prepared, or when he has come in (then /court/room/leave sends him away). Body: {}.", true, s.handleUmbilicalCourtSitCancel},
		{http.MethodGet, umbilicalBasePath + "/court/room", "The Magistrate in the Meeting House (LLM-1323): whether he is there, since when, and who is there to hear him. floor is true while the floor is open and he hears what anyone brings him (LLM-1329). Response: {sitting, since?, floor?, people: [{id, name, player?, constable?}]}.", false, s.handleUmbilicalCourtRoom},
		{http.MethodPost, umbilicalBasePath + "/court/room/enter", "Bring the Magistrate into the Meeting House NOW (LLM-1323). He goes to the front, and everyone awake in the room is in one conversation with him until he leaves: no trade, hiring or lodging there, and a line gives a turn only to the person it is said to. He says nothing on his own. In memory only: a restart ends it. 409 when he is there already. Body: {}. Response: as GET /court/room.", true, s.handleUmbilicalCourtRoomEnter},
		{http.MethodPost, umbilicalBasePath + "/court/room/say", "Have the Magistrate say one line aloud (LLM-1323), to the room or to one person in it; everyone there hears it, players too, and nobody gets a turn for it. It is remembered as any spoken line. 409 when he is not there; 422 for no words, more than 1000 characters, or a name that is not in the room. Body: {text, to?: a name}. Response: {to?, heard_by: [people]}.", true, s.handleUmbilicalCourtRoomSay},
		{http.MethodPost, umbilicalBasePath + "/court/room/ask", "Have the Magistrate ask aloud and give a turn for the answer (LLM-1328). With to he calls on that person: a villager gets one turn (45 seconds), a player 2 minutes. Without to he asks the room: the villagers there get a turn one after the other, at most turns of them and until enough have answered; players may speak all the while, and have a minute at the least. Answers at once; read what comes of it with GET /court/room/testimony. 409 when he is not there or still waits for an answer; 422 as for /say, and for a person who is asleep or a name that two people share. Body: {text, to?: a name, turns? (12 when absent or 0), enough? (4 when absent or 0)}. Response: {id, to?, heard_by: [people]}; the id is also in standing and reply of GET /court/room/testimony.", true, s.handleUmbilicalCourtRoomAsk},
		{http.MethodGet, umbilicalBasePath + "/court/room/testimony", "What was said before the court since the Magistrate came in (LLM-1328), each line with its number, and asked true for an answer to him. standing is the question that waits for an answer: whose turn it is, who comes next, the answers so far. reply is what came of the one before: end (done, enough, time, withdrawn, over) and for each person answered, passed, silent, left or asleep. 409 when he is not there. Query: since? (only the lines after this number). Response: {lines: [{n, name, text, at, asked?}], last, standing?, reply?}.", false, s.handleUmbilicalCourtRoomTestimony},
		{http.MethodPost, umbilicalBasePath + "/court/room/leave", "Send the Magistrate away and close the court (LLM-1323). The villagers there get a turn with the news one after the other, 15 seconds apart, and nothing calls them back to work until they are let go, 10 seconds apart. That begins when nobody has spoken for a minute (court_quiet_seconds; with a player in the talk court_player_wait_seconds, if longer), and after ten minutes at the latest (court_linger_minutes). 409 when he is not there. Body: {}.", true, s.handleUmbilicalCourtRoomLeave},
		{http.MethodPost, umbilicalBasePath + "/stall-wear/set", "Live-tune the stall wear knobs (LLM-118) without a restart. All fields optional (at least one required), non-negative ints; stall_degraded_produce_pct (LLM-446) is 0-100 — the production rate while the owner's business is degraded (0 = full block, 100 = no penalty). Body: {stall_wear_per_coin?, stall_wear_repair_threshold?, stall_wear_degrade_threshold?, stall_nails_per_repair?, stall_repair_duration_seconds?, stall_degraded_produce_pct?}.", true, s.handleUmbilicalStallWearSet},

		// Farm upkeep wealth tax (LLM-215) — live-tune the per-farm shovel levy
		// without a restart; applied in memory and persisted on the next checkpoint.
		{http.MethodPost, umbilicalBasePath + "/farm-upkeep/set", "Live-tune the farm wealth-tax knobs (LLM-215) without a restart. Both fields optional (at least one required), non-negative ints; farm_upkeep_coins_per_shovel=0 disables the feature. Body: {farm_upkeep_floor?, farm_upkeep_coins_per_shovel?}.", true, s.handleUmbilicalFarmUpkeepSet},

		// The ox cart (LLM-1578).
		{http.MethodPost, umbilicalBasePath + "/cart/place", "Put a cart in the village, or put a standing one somewhere else (LLM-1578, LLM-1582). id is a name of its own that stays; kind is ox or horse; x, y is the north-west grid tile of the 2x2 block its team stands on, as /actors gives tiles; facing is east, south, west or north; owner_id: only the owner and those who work at the same place take it, left out: anybody. load: see /cart/load; home: true makes the spot the one where the cart belongs, and it goes out from there with the loads that its owner's place has sold (LLM-1578). A cart that is there already keeps its kind, and the owner and load that are left out. 409 when it does not fit there with the cart behind the team, or is out with somebody. Body: {id, kind, x, y, facing, owner_id?, load?, home?}. Response: {id, cart: {id, kind, x, y, facing, driver?, load?, post?, unhitched?}}.", true, s.handleUmbilicalCartPlace},
		{http.MethodPost, umbilicalBasePath + "/cart/remove", "Take a standing cart out of the village. Body: {id}. Response: {id, cart: null}.", true, s.handleUmbilicalCartRemove},
		{http.MethodPost, umbilicalBasePath + "/cart/load", "Set what is seen lying on a cart. It moves no goods. An ox cart shows wood 1 to 3 and boards 1 to 2; a horse cart four pieces in all of basket, keg, sack, bundle and crate. Body: {id, load: {good: level}}. Response: as /cart/place.", true, s.handleUmbilicalCartLoad},
		{http.MethodPost, umbilicalBasePath + "/cart/round", "Send a yard's cart out on its round now, whatever the hour and whether it was out today or not (LLM-1578). It sets out as soon as its driver is free, also in a storm. 409 when it is out already, belongs to no yard, or has no load to bring. Body: {id}. Response: as /cart/place.", true, s.handleUmbilicalCartRound},
		{http.MethodPost, umbilicalBasePath + "/cart/drive", "Have a villager take a cart and lead it to where it can serve a building's door or an object, or somebody at a tile; at a hitching post the team is tied up. They must be outdoors, free, allowed to take it and within 4 tiles of it. Body: {id, actor_id, object_id} or {id, actor_id, x, y}. Response: {tiles, stop_x, stop_y, touches}: touches is how many blocked tiles the way goes over, 0 when it is clear.", true, s.handleUmbilicalCartDrive},

		// Constable rounds (LLM-514) — live-tune how often the constable walks his
		// rounds and how long he pauses at each business; applied in memory and
		// persisted on the next checkpoint.
		{http.MethodPost, umbilicalBasePath + "/constable-rounds/set", "Live-tune the constable rounds cadence (LLM-514) without a restart. All fields optional (at least one required), non-negative seconds; interval_seconds=0 disables rounds, dwell_seconds=0 resolves to the 45s default, quiet_seconds=0 resolves to the 90s default. quiet_seconds (LLM-537) is how long the stop's conversation must have gone SILENT before he walks on — a liveness window over the huddle's last activity, not its 2h lifecycle, which used to park him at the stop for as long as the huddle stayed open. Body: {interval_seconds?, dwell_seconds?, quiet_seconds?}.", true, s.handleUmbilicalConstableRoundsSet},

		// Item definition (LLM-200) — live create/edit of one item_kind row (the
		// definition: label, category, sort order, capabilities, counting nouns,
		// dwell narration). The create leg of the all-live new-good flow
		// (item/set → recipe/set → restock/set), so unlike the other two it can
		// introduce a brand-new good. Durable write to item_kind + in-memory
		// catalog update; needs SetItemKindWriter wired (else 503).
		{http.MethodPost, umbilicalBasePath + "/item/set", "Add or update one item-kind definition (upsert keyed on name; creates a brand-new good or edits an existing one, leaving its satiation rows intact). Body: {name, display_label, category, sort_order, capabilities:[...], display_label_singular, display_label_plural, consume_dwell_narration}.", true, s.handleUmbilicalItemSet},

		// Recipe (LLM-97) — live edit/add of an item recipe (existing items
		// only). Durable write to item_recipe + in-memory catalog update; needs
		// SetRecipeWriter wired (else 503).
		{http.MethodPost, umbilicalBasePath + "/recipe/set", "Add or update one item recipe (upsert; output + input items must already exist). Body: {output_item, output_qty, rate_qty, rate_per_hours, inputs:[{item,qty}], boost_inputs:[{item,qty,bonus_qty}] (optional per-execution yield boosters, LLM-248), wholesale_price, retail_price}.", true, s.handleUmbilicalRecipeSet},

		// Item satiation (LLM-119) — live edit of how much consuming one unit of
		// an item eases a need (the item_satisfies immediate amount). Durable
		// write to item_satisfies + in-memory catalog update; needs
		// SetSatisfiesWriter wired (else 503).
		{http.MethodPost, umbilicalBasePath + "/item/set-satisfies", "Add or update one item's immediate per-unit need-ease magnitude (upsert keyed item+attribute; the item must already exist and the attribute must be a tracked need). Edits preserve any authored dwell triple. Body: {item, attribute, amount}.", true, s.handleUmbilicalSetSatisfies},
	},
		// The editor's object and NPC admin routes, run for an operator (LLM-1268), and the ones
		// for the coordinator (LLM-1638).
		slices.Concat(s.umbilicalAdminBridgeRoutes(), s.umbilicalCoordinatorRoutes())...)
}

// UmbilicalRouteDTO is one route on the manifest wire.
type UmbilicalRouteDTO struct {
	Path    string `json:"path"`
	Method  string `json:"method"`
	Summary string `json:"summary"`
	Control bool   `json:"control"`
}

// UmbilicalManifestDTO is the GET /api/village/umbilical response: the in-band,
// runtime-aware description of the surface. The thing a static codebase note
// can't report is exactly what this carries — whether control is armed on THIS
// deploy and which routes are therefore actually live. `enabled` is always true
// in a served response (the route only registers when the umbilical is on; when
// off the operator gets a 404, which is itself the answer).
type UmbilicalManifestDTO struct {
	ContractVersion int                 `json:"contract_version"`
	Enabled         bool                `json:"enabled"`
	ControlEnabled  bool                `json:"control_enabled"`
	Routes          []UmbilicalRouteDTO `json:"routes"`
}

// handleUmbilicalManifest renders the route table, filtered to what is actually
// armed right now: read routes always (the umbilical is on or this handler
// wouldn't be registered), control routes only when controlEnabled — the same
// filter Server.Handler applies at registration, so the manifest matches the
// live mux exactly.
func (s *Server) handleUmbilicalManifest(w http.ResponseWriter, _ *http.Request) {
	routes := s.umbilicalRoutes()
	out := UmbilicalManifestDTO{
		ContractVersion: ContractVersion,
		Enabled:         true,
		ControlEnabled:  s.controlEnabled,
		Routes:          make([]UmbilicalRouteDTO, 0, len(routes)),
	}
	for _, rt := range routes {
		if rt.control && !s.controlEnabled {
			continue
		}
		out.Routes = append(out.Routes, UmbilicalRouteDTO{
			Path:    rt.path,
			Method:  rt.method,
			Summary: rt.summary,
			Control: rt.control,
		})
	}
	writeJSON(w, out)
}
