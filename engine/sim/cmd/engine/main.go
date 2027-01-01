// Command engine is the v2 sim-engine entrypoint: it boots a sim.World from
// Postgres, wires the full runtime (tickers, cascades, the agent-tick
// pipeline, the periodic checkpointer), runs the world's command loop, and takes
// a final checkpoint before exiting.
//
// It stops two ways (LLM-404, stop.go). SIGINT/SIGTERM — `systemctl stop` — is a
// FORCE stop: it exits whether or not the world could be saved. The graceful-stop
// signal (SIGWINCH) checkpoints first and REFUSES to exit if that write fails,
// leaving the engine running rather than rebooting the village onto a stale
// checkpoint.
//
// The client-facing surface is served on ENGINE_HOST:PORT (→ HTTPListener): the
// REST read endpoints plus the WS /events push channel (movement events today).
// A nil HTTPListener runs headless (used by the lifecycle test).
//
// The engine takes no arguments, and only one engine may run on a database: each
// holds the whole world in memory and writes it back at every checkpoint, so a
// second one would write its copy over the first one's. main therefore exits on
// any argument, and on a port that is already in use, before it does anything
// else (LLM-1453). The port is a guard against a mistake, not a lock: it does not
// stop an engine that is given another port, or one that starts in the seconds
// between the port closing and the final checkpoint of a stop. systemd starts the
// next engine only after the old process is gone.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	// Embed the timezone database so America/New_York always resolves, even on a
	// stripped image with no system zoneinfo. Without it, localMinuteOfDay and
	// the phase ticker silently fall back to UTC, shifting the whole village
	// clock — wrong day phases and wrong schedule-aware steering (ZBBS-HOME-351,
	// HOME-352). ~450KB in the binary; correctness over size here.
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/chatlog"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/court"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/handlers"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/httpapi"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/linelog"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm/memapi"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/promptlog"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/simpush"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// finalCheckpointTimeout bounds the shutdown checkpoint so a wedged DB can't
// hang the process forever on the way out.
const finalCheckpointTimeout = 30 * time.Second

// worldStopTimeout bounds how long shutdown waits for World.Run to exit after
// the world context is cancelled, so a stuck command loop can't hang exit.
const worldStopTimeout = 10 * time.Second

// httpShutdownTimeout bounds the graceful HTTP server drain on shutdown.
const httpShutdownTimeout = 5 * time.Second

// linkStopTimeout bounds how long shutdown waits for the last message from another village.
const linkStopTimeout = 5 * time.Second

// runtime bundles the dependencies run needs. World is already loaded +
// finalized by the caller (so the choice of repo / load orchestrator stays in
// main, and tests can supply a mem-backed world). Save adapts the durable
// checkpoint writer. TickSink may be nil — the worker pool null-checks it.
// HTTPListener is the open port the read surface is served on; nil disables the
// HTTP server (headless-only, used by the lifecycle test). Auth verifies session
// tokens for the read surface — required when HTTPListener is set, may be nil
// when headless.
//
// Umbilical, when non-nil, is the tick-telemetry ring buffer that both backs
// the TickSink AND enables the operator-gated umbilical debug surface (run
// hands it to the Server via SetTelemetry). Nil = umbilical disabled (the
// default): no surface, and TickSink falls back to the notImpl drop sink.
type runtime struct {
	World     *sim.World
	LLMClient llm.Client
	// VABudgetHealth records which VAs the LLM boundary is currently refusing for
	// cost-budget exhaustion (LLM-513). The memapi client feeds it at the Complete
	// boundary (memapi.WithBudgetObserver) and run wires it to the umbilical server
	// (SetVABudgetHealth) so a budget-capped NPC brain raises a live alarm. Nil in
	// the headless lifecycle test → the alarm never fires.
	VABudgetHealth *sim.VABudgetHealth
	// EngineCrash is the crash the previous engine process left in the crash
	// file (LLM-999), read at the top of main; run hands it to the umbilical
	// server (SetEngineCrash) for the engine_crashed alarm. Nil when there was
	// none.
	EngineCrash *sim.EngineCrash
	Save        sim.CheckpointFunc
	TickSink    sim.TickTelemetrySink
	// HTTPListener is opened by main, not by run: a port that is in use means
	// another engine is running, and main must know that before it loads a world.
	HTTPListener net.Listener
	Auth         httpapi.Authenticator
	Umbilical    *telemetry.RingSink
	// UmbilicalControl arms the world-mutating umbilical control routes. Only
	// meaningful when Umbilical is non-nil; run wires it via SetControlEnabled.
	UmbilicalControl bool
	// PromptRing captures rendered deliberation prompts for the umbilical's
	// /agent/prompts route (ZBBS-HOME-360). Non-nil only when the umbilical is
	// enabled; run wires it to BOTH the harness (PromptSink) and the server
	// (SetPrompts). Nil = no prompt capture.
	PromptRing *promptlog.RingSink
	// ChatRing captures the engine<->model chat exchange per scene for the
	// umbilical's /chat route (ZBBS-HOME-382). Non-nil only when the umbilical is
	// enabled; run wires it to BOTH the harness (ChatSink) and the server
	// (SetChat). Nil = no chat capture.
	ChatRing *chatlog.RingSink
	// MemoryAPIBaseURL is the llm-memory-api root the umbilical /turns route
	// (ZBBS-HOME-396) proxies raw-LLM-turn queries to, forwarding the operator's
	// bearer token. The full turn (system_prompt, tokens, cost, provider status)
	// lives only in memory-api; the engine never sees it. Wired by run via
	// SetMemoryAPIBaseURL when the umbilical is enabled.
	MemoryAPIBaseURL string
	// ActionLog is the durable agent_action_log writer (ZBBS-WORK-376). Its
	// Append is already installed on the World (SetActionLogSink in main); run
	// owns the writer-goroutine lifecycle — started before world.Run, drained
	// AFTER the world goroutine stops (no more Appends) and BEFORE main closes
	// the pool. Nil in the headless lifecycle test (mem-backed, no pg).
	ActionLog *pg.ActionLogRepo
	// CourtRequests is what the Magistrate asked to see in later cases (LLM-1319). Set
	// together with ActionLog.
	CourtRequests *pg.CourtRequestsRepo
	// CourtCases saves a case that the Magistrate opens at the moment he opens it
	// (LLM-1329). Set together with ActionLog.
	CourtCases *pg.CourtCasesRepo
	// SimPush is the daily sim-conversation push (ZBBS-WORK-376 piece 3): once
	// per UTC day it POSTs each agentized actor's completed-day action rows to
	// llm-memory-api so the stateful NPCs' dream cron has input. run owns its
	// goroutine (bound to worldCtx, waited at shutdown before the pool closes).
	// Nil in the headless lifecycle test (mem-backed, no pg).
	SimPush *simpush.Dispatcher
	// VisitLog and VisitPush are for the days of a villager in another village (LLM-1550,
	// village_days.go). Nil without a database, as SimPush.
	VisitLog  visitLog
	VisitPush visitPush
	// RecipeWriter is the durable item_recipe upsert behind the operator-gated
	// /umbilical/recipe/set route (LLM-97). run wires it via SetRecipeWriter when
	// the umbilical control surface is enabled. Nil in the headless lifecycle
	// test (mem-backed, no pg) → the route answers 503.
	RecipeWriter *pg.RecipesRepo
	// ClientEvents is the durable client_event store behind the client event
	// beacon (LLM-880): POST /client-event and GET /umbilical/client-events. run
	// wires it via SetClientEventStore whenever pg is present. Nil in the headless
	// lifecycle test (mem-backed, no pg) → both routes answer 503.
	ClientEvents *pg.ClientEventsRepo
	// SatisfiesWriter is the durable item_satisfies upsert behind the operator-
	// gated /umbilical/item/set-satisfies route (LLM-119). run wires it via
	// SetSatisfiesWriter when the umbilical control surface is enabled. Nil in the
	// headless lifecycle test (mem-backed, no pg) → the route answers 503.
	SatisfiesWriter *pg.ItemKindsRepo
	// ItemKindWriter is the durable item_kind upsert behind the operator-gated
	// /umbilical/item/set route (LLM-200). Same repo type as SatisfiesWriter —
	// both writes live on pg.ItemKindsRepo — but wired separately so each route's
	// nil-guard stays independent. run wires it via SetItemKindWriter when the
	// umbilical control surface is enabled. Nil in the headless lifecycle test
	// (mem-backed, no pg) → the route answers 503.
	ItemKindWriter *pg.ItemKindsRepo
	// StandingRankWriter is the durable standing_rank threshold write behind
	// /umbilical/story/rank/set (LLM-895). Nil in the headless lifecycle test
	// → the route answers 503.
	StandingRankWriter *pg.StoryRepo
	// AssetGeometryWriter is the durable asset-geometry UPDATE behind the admin
	// PATCH /api/assets/{id}/door | /footprint | /stand editor routes (LLM-263).
	// Unlike the item/recipe writers this is wired whenever pg is present (not
	// only under the umbilical control flag) — it's a player-admin editor route.
	// run wires it via SetAssetGeometryWriter. Nil in the headless lifecycle test
	// (mem-backed, no pg) → those routes answer 503.
	AssetGeometryWriter *pg.AssetsRepo
	// TerrainWriter is the durable write behind the editor's PUT /api/village/terrain
	// (LLM-1489), wired like AssetGeometryWriter.
	TerrainWriter *pg.TerrainRepo
	// LookWriter stores texts and the things that show them (LLM-1563), wired like
	// TerrainWriter.
	LookWriter *pg.LooksRepo
	// SpriteWriter is the durable outfit-sprite upsert behind the player route
	// POST /api/village/pc/outfit (LLM-691), wired whenever pg is present. Nil in
	// the headless lifecycle test → that route answers 503.
	SpriteWriter *pg.SpritesRepo
	// VillageLink is the connection to other villages (LLM-1543), also in a village without a
	// coordinator. Nil in a test that does not need it: then run makes one that can join none.
	VillageLink *villagelink.Link

	// MindRoad leads to the minds of the guests in a test. Nil: by the link.
	MindRoad handlers.MindRoad
}

func main() {
	// First, so no log entry is written without it (LLM-1151).
	log.SetOutput(linelog.NewWriter(os.Stderr))

	if err := checkArgs(os.Args[1:]); err != nil {
		log.Fatalf("engine: %v", err)
	}

	// The port is also what stops a second engine (LLM-1453), so it is
	// opened before anything another engine could be using: the crash file below,
	// the database, and the world. A connection that arrives before run serves
	// the port waits in the system's queue.
	port := getEnv("PORT", "8080")
	// Loopback by default: nginx is the only client and proxies to 127.0.0.1.
	// ENGINE_HOST overrides it (e.g. 0.0.0.0) for a setup that reaches the engine
	// directly. Not plain HOST: zsh and tcsh export that as the machine's hostname.
	host := getEnv("ENGINE_HOST", "127.0.0.1")
	listener, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if err != nil {
		log.Fatalf("engine: cannot listen, is another engine running? %v", err)
	}

	// LLM-999: read the crash the previous process left behind, then arm a fresh
	// crash file for this one — before the rest of startup, so a crash anywhere in
	// it (LoadWorld included) is captured too. STATE_DIRECTORY is set by systemd
	// from the unit's StateDirectory=; unset (a dev run) disables capture.
	stateDir := os.Getenv("STATE_DIRECTORY")
	engineCrash, crashReadErr := sim.ReadPreviousEngineCrash(stateDir, time.Now().UTC())
	if engineCrash != nil {
		log.Printf("engine: the previous process CRASHED at %s: %s", engineCrash.CrashedAt.Format(time.RFC3339), engineCrash.Message)
	}
	switch {
	case stateDir == "":
		log.Printf("engine: crash capture disabled (STATE_DIRECTORY unset)")
	case crashReadErr != nil:
		// The previous crash could not be read or kept aside, and arming would
		// truncate crash.log, its only copy. Leave it for the next boot and run
		// this process without crash capture.
		log.Printf("engine: crash capture DISABLED for this run: previous crash file: %v", crashReadErr)
	default:
		if err := sim.ArmEngineCrashOutput(stateDir); err != nil {
			log.Printf("engine: crash capture disabled: %v", err)
		}
	}

	databaseURL := requireEnv("DATABASE_URL")
	llmMemoryURL := getEnv("LLM_MEMORY_URL", "http://127.0.0.1:3100")
	// Every NPC tick's LLM call is authenticated as salem-engine on
	// llm-memory-api; the cascades that author prose need the same client.
	engineKey := requireEnv("LLM_MEMORY_ENGINE_KEY")

	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		log.Fatalf("engine: connect database: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(context.Background()); err != nil {
		log.Fatalf("engine: ping database: %v", err)
	}

	repo := pg.NewRepository(pool)

	// Umbilical (off by default). When UMBILICAL_ENABLED is set, build the
	// tick-telemetry ring and install it as repo.TickTelemetry BEFORE LoadWorld
	// — the loaded world copies the repo by value, so the ring must be in place
	// first to reach BOTH telemetry writers: the reactor evaluator (w.repo.
	// TickTelemetry) and the worker pool (rt.TickSink, read from repo.TickTelemetry
	// below). The same ring is handed to the HTTP server (run → SetTelemetry),
	// which is what registers the umbilical routes. When disabled, TickTelemetry
	// stays the notImpl drop sink and no umbilical surface exists.
	var umbilical *telemetry.RingSink
	var promptRing *promptlog.RingSink
	var chatRing *chatlog.RingSink
	umbilicalControl := false
	if envBool("UMBILICAL_ENABLED") {
		umbilical = telemetry.New(getEnvInt("UMBILICAL_TELEMETRY_BUFFER", telemetry.DefaultCapacity))
		repo.TickTelemetry = umbilical
		// Per-actor rendered-prompt ring for the /agent/prompts debug route
		// (ZBBS-HOME-360). Separate from the telemetry ring because it carries raw
		// prompts the telemetry contract forbids. Wired to the harness + server in run().
		promptRing = promptlog.New(getEnvInt("UMBILICAL_PROMPT_BUFFER", promptlog.DefaultPerActorCapacity))
		// Per-scene chat-exchange ring for the /chat debug route (ZBBS-HOME-382):
		// the rendered perception (tx) + the model's responses (rx) per scene, so
		// an operator can read an NPC's conversation off the umbilical without an
		// llm-memory login. Wired to the harness (ChatSink) + server (SetChat) in run().
		chatRing = chatlog.New(getEnvInt("UMBILICAL_CHAT_BUFFER", chatlog.DefaultPerSceneCapacity))
		// Control (world-mutating) routes are a second, independent opt-in — only
		// honored when the umbilical itself is on, so read-only is the default.
		umbilicalControl = envBool("UMBILICAL_CONTROL_ENABLED")
		log.Printf("engine: umbilical ENABLED (telemetry buffer=%d, prompt buffer=%d/actor, chat buffer=%d/scene x %d scenes, control=%v)",
			umbilical.Stats().Capacity, promptRing.Stats().PerActorCapacity, chatRing.Stats().PerSceneCapacity, chatRing.Stats().MaxScenes, umbilicalControl)
	}

	// Install the durable agent_action_log sink (ZBBS-WORK-376) on the repo
	// BEFORE LoadWorld (LLM-994). It feeds the four stateful NPCs' nightly dream
	// memory via llm-memory-api's daily sim push. pg.LoadWorld hands it to the
	// World before any load step runs, so the rows FinalizeLoad's restart passes
	// write reach it — an order that lapsed while the engine was down narrates
	// its order_lapsed row there. Installed after load, those rows were dropped.
	// Async: Append enqueues onto the repo's buffered channel on the world
	// goroutine; the writer goroutine (started in run, drained at shutdown before
	// pool.Close) does the INSERT off the world goroutine. Rows appended during
	// load simply wait in that channel until run starts the writer.
	actionLogSink := pg.NewActionLogRepo(pool)
	repo.ActionLog = actionLogSink

	// From here on people live here, so village-layout must not move it (LLM-1489).
	if err := pg.SettleVillage(context.Background(), pool); err != nil {
		log.Fatalf("engine: %v", err)
	}

	// requireAllImpl=true is the production gate: LoadWorld hard-fails if any
	// LOAD sub-repo is still a notImpl stub. TickTelemetry may still be notImpl
	// (umbilical off), but it's a write-only sink LoadWorld never reads, so the
	// gate passes. A cold-loaded World is fully finalized (FinalizeLoad ran inside).
	world, err := pg.LoadWorld(context.Background(), repo, true)
	if err != nil {
		log.Fatalf("engine: load world: %v", err)
	}

	// LLM-60: non-fatal config audit of the loaded world. A refresh-bearing
	// (gather/eat) object with no display_name is silently unreachable — the
	// command resolver (resolveLoiteringObject) skips nameless objects, so neither
	// the gather verb nor eat-on-arrival can resolve it, though the perception cue
	// still advertises it. Logged here so a boot-time defect (e.g. a migration that
	// forgot a name) lands in journalctl, and also surfaced live on /umbilical/state.
	// NEVER fatal — a mislabeled bush must not stop the village from booting.
	for _, warning := range sim.ConfigWarnings(world.VillageObjects) {
		log.Printf("engine: config warning: %s", warning)
	}

	// ZBBS-HOME-417: drop every checkpoint-reloaded huddle before the world
	// goroutine starts. A conversation is transient state — a standing huddle
	// "resuming" hours later across a restart is meaningless, and reloading them
	// is what let a structure's huddle live for days. Durable scenes are kept.
	// The people of each indoor one start a new, empty huddle (LLM-1200).
	// Safe to mutate directly here: World.Run hasn't started, so the world is
	// single-threaded in this boot window.
	sim.ReformHuddlesOnBoot(world, time.Now().UTC())

	// Install the durable order-less settlement sink (LLM-246). consume_now
	// eat-here settlements and bundle takes mint no Order, so without this
	// write-through they never reach pay_ledger and the price-book restart
	// seed above every boot re-loses the village's highest-frequency trades
	// (tavern meals, stew, porridge). repo.Orders satisfies the narrow
	// OrderlessSettlementSink via its WriteOrderlessSettlement method.
	world.SetOrderlessSettlementSink(repo.Orders)

	// Narration pool expansion (ZBBS-WORK-399): merge previously generated
	// narration lines into the seed pools, and install the durable sink the
	// expansion cascade writes new lines through. Merge failure is non-fatal
	// — the engine runs fine on seed-only pools; it just loses accumulated
	// variety until the table is reachable again.
	narrationRepo := pg.NewNarrationExpansionRepo(pool)
	if expansions, err := narrationRepo.LoadAll(context.Background()); err != nil {
		log.Printf("main: narration expansion load failed (continuing with seed pools): %v", err)
	} else {
		world.MergeNarrationExpansions(expansions)
	}
	world.SetNarrationExpansionSink(narrationRepo)

	// Daily sim-conversation push (ZBBS-WORK-376 piece 3). Reads the durable
	// agent_action_log the sink above writes, plus the actor roster + push
	// cursor, and POSTs each agentized actor's completed-day rows to
	// llm-memory-api's /v1/sim/conversation-day. Authenticated as salem-engine
	// with the same key the LLM client uses.
	dayLog := pg.NewSimPushStore(pool)
	dayPoster := simpush.NewHTTPPoster(llmMemoryURL, engineKey, world.Settings.Timezone)
	simPush := simpush.NewDispatcher(dayLog, dayPoster)

	// vaBudgetHealth records which VAs the LLM boundary is currently refusing for
	// cost-budget exhaustion (LLM-513). The memapi client feeds it at the Complete
	// boundary via WithBudgetObserver, and the umbilical server reads it to raise
	// the budget alarm (SetVABudgetHealth below) — the same recorder on both ends,
	// like checkpointHealth.
	vaBudgetHealth := &sim.VABudgetHealth{}

	// LLM-156: one memapi client, shared by the runtime's LLMClient slot and the
	// startup per-agent rate-limit query (installAgentRateLimits below).
	llmClient := newLLMClient(llmMemoryURL, engineKey, vaBudgetHealth)

	rt := runtime{
		World:          world,
		LLMClient:      llmClient,
		VABudgetHealth: vaBudgetHealth,
		EngineCrash:    engineCrash,
		Save: func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
			return pg.SaveWorld(ctx, repo, cp)
		},
		// TickSink is the ring when the umbilical is enabled (set on repo above),
		// otherwise the notImpl drop sink. The slot is always occupied.
		TickSink:     repo.TickTelemetry,
		HTTPListener: listener,
		// Read-surface auth: verifies session tokens against llm-memory-api's
		// /v1/auth/verify + the salem-realm gate, caching positive results.
		Auth:                httpapi.NewTokenVerifier(llmMemoryURL, 0),
		Umbilical:           umbilical,
		UmbilicalControl:    umbilicalControl,
		RecipeWriter:        pg.NewRecipesRepo(pool),
		ClientEvents:        pg.NewClientEventsRepo(pool),
		SatisfiesWriter:     pg.NewItemKindsRepo(pool),
		ItemKindWriter:      pg.NewItemKindsRepo(pool),
		StandingRankWriter:  pg.NewStoryRepo(pool),
		AssetGeometryWriter: pg.NewAssetsRepo(pool),
		TerrainWriter:       pg.NewTerrainRepo(pool),
		LookWriter:          pg.NewLooksRepo(pool),
		SpriteWriter:        pg.NewSpritesRepo(pool),
		PromptRing:          promptRing,
		ChatRing:            chatRing,
		MemoryAPIBaseURL:    llmMemoryURL,
		ActionLog:           actionLogSink,
		CourtRequests:       pg.NewCourtRequestsRepo(pool),
		CourtCases:          pg.NewCourtCasesRepo(pool),
		SimPush:             simPush,
		VisitLog:            dayLog,
		VisitPush:           dayPoster,
		VillageLink:         newVillageLink(world, villagelink.Config{StateDir: stateDir, VillageAddress: villageAddress(os.Getenv("VILLAGE_ADDRESS"))}),
	}

	// Shutdown signals. SIGINT/SIGTERM force-stop (exit whether or not the world
	// could be saved — `systemctl stop`, unchanged); the graceful-stop signal
	// (SIGWINCH on Unix) asks run's stop gate to refuse the exit if the world is
	// not durably saved. See stop.go.
	//
	// Both sends are NON-BLOCKING into cap-1 channels, so this goroutine never
	// blocks and never stops observing signals — not while a graceful gate is
	// mid-checkpoint, and not during a teardown that is taking too long. Repeated
	// presses of the same signal coalesce into the one pending request they mean.
	forceStop := make(chan struct{}, 1)
	gracefulStop := make(chan struct{}, 1)
	go func() {
		gracefulSigs := gracefulStopSignals()
		isGraceful := make(map[os.Signal]bool, len(gracefulSigs))
		for _, sig := range gracefulSigs {
			isGraceful[sig] = true
		}
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, append([]os.Signal{syscall.SIGINT, syscall.SIGTERM}, gracefulSigs...)...)
		for sig := range sigChan {
			target, mode := forceStop, stopForce
			if isGraceful[sig] {
				target, mode = gracefulStop, stopGraceful
			}
			log.Printf("engine: received %s — requesting %s stop", sig, mode)
			select {
			case target <- struct{}{}:
			default: // one of this kind is already pending; it means the same thing
			}
		}
	}()
	stop := stopSignals{force: forceStop, graceful: gracefulStop}

	// LLM-156: install per-agent tick caps before run() starts the world loop,
	// so the reactor paces a shared VA's pool under its memory-api rate limit
	// instead of bursting into the cooldown. Startup-only; a fetch failure
	// installs conservative fallback pacing for the shared VAs (not unthrottled).
	rlCtx, rlCancel := context.WithTimeout(context.Background(), 10*time.Second)
	installAgentRateLimits(rlCtx, world, llmClient)
	rlCancel()

	if err := run(rt, stop); err != nil {
		log.Fatalf("engine: %v", err)
	}
	log.Println("engine: stopped")
}

// newVillageLink is the link to other villages, which every village has (LLM-1638): its owner
// can join a coordinator while the engine runs. c says where the key is kept and where this
// village is played. Call it before run: the world does not run yet, so its settings can be read
// and written here.
func newVillageLink(world *sim.World, c villagelink.Config) *villagelink.Link {
	c.VillageID, c.Setting = world.Settings.VillageID, world.Settings.CoordinatorAddress
	c.VillageName = world.VillageName
	c.OnRoads = func(roads []wire.Road, linked bool) {
		list := make([]sim.VillageRoad, len(roads))
		for i, r := range roads {
			list[i] = sim.VillageRoad{VillageID: r.VillageID, Name: r.Name, Open: r.Open, Session: r.Session, Address: r.Address}
		}
		world.SetVillageRoads(list, linked)
	}
	link := villagelink.New(c)
	// The file counts, and the setting follows it: the database may be an older one, or the last
	// engine may have stopped between the two. It may also have stopped while the village was
	// leaving, and then no guest may go on.
	m := link.Membership()
	_, _ = sim.SetCoordinator(m.Address, m.State == villagelink.Leaving, time.Now()).Fn(world) // it never fails
	link.OnChange(func(ctx context.Context, address string, leaving bool) error {
		_, err := world.SendContext(ctx, sim.SetCoordinator(address, leaving, time.Now()))
		return err
	})
	// The coordinator makes a road when two villages have a sign to each other (LLM-1626).
	link.SetWishes(world.SignedVillages)
	link.OnVillages(func(villages []wire.Village) {
		var list []sim.ListedVillage // nil when the link has ended
		if villages != nil {
			list = make([]sim.ListedVillage, len(villages))
		}
		for i, v := range villages {
			list[i] = sim.ListedVillage{VillageID: v.ID, Name: v.Name, Address: v.Address, Online: v.Online, Wants: v.Wants, Parted: v.Parted}
		}
		world.SetVillageList(list)
	})
	return link
}

// villageHealth is what the village tells the coordinator about itself (LLM-1543). It reads
// what the umbilical's alarms read (httpapi/alarms.go). These records have locks of their
// own, so it answers also when the world stands still. The coordinator judges them
// (coordinator/sanity.go).
func villageHealth(world *sim.World, saves *sim.CheckpointHealth) func(*wire.Report) {
	run := wire.Random(8)
	return func(r *wire.Report) {
		loadedSave, lastSave := world.SaveNumbers()
		r.Run, r.LoadedSave, r.Save = run, &loadedSave, &lastSave
		save := saves.Snapshot()
		saved := save.TotalSuccesses > 0
		timeouts := world.WorldCommandHealthSnapshot().ConsecutiveTimeouts
		stopped, now := 0, time.Now()
		for _, ticker := range world.TickerHealthSnapshot() {
			if ticker.IsStale(now) {
				stopped++
			}
		}
		r.Saved, r.FailedSaves, r.WorldTimeouts, r.StoppedTickers = &saved, &save.ConsecutiveFailures, &timeouts, &stopped
	}
}

// villageAddress is where this village is played, from the deploy, or "" with a line in the log
// when that is no address. The coordinator has the same rule, and writes it in small letters.
func villageAddress(raw string) string {
	address := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), "/")
	u, err := url.Parse(address)
	if err == nil && u.Scheme == "https" && u.Port() == "" && u.Host != "" && address == "https://"+u.Host {
		return address
	}
	log.Printf("engine: VILLAGE_ADDRESS is not an address like https://village.example.com, so this village cannot ask a coordinator to let it in")
	return ""
}

// checkArgs refuses every command-line argument. The engine has none, and an
// operator who passes one wants something other than a second engine on the live
// database.
func checkArgs(args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("unknown argument %q: the engine takes no arguments", args[0])
	}
	return nil
}

// agentRateCapHeadroom scales memory-api's effective per-agent limit down to
// the cap the reactor paces against (LLM-156). The engine emits at most Cap
// ticks per window for a shared VA; memory-api trips one tick PAST its limit.
// Pacing strictly under the limit (rather than at it) absorbs the slack between
// the engine's emit-time window and memory-api's call-time window — a tick is
// counted server-side a beat after it's emitted, and the worker pool's small
// buffer lets a few bunch — so the server cooldown effectively never fires for
// engine traffic.
const agentRateCapHeadroom = 0.8

// fallbackAgentLimit / fallbackAgentWindow are the conservative pacing applied
// to the shared VAs when the startup rate-limit query FAILS — matching
// memory-api's documented global default (10 calls / 60s). Pacing the shared
// slugs at headroom under this beats reverting to the un-paced behavior that
// drops the whole pool into a cooldown; a drifted value here only bites on the
// rare boot where the query itself fails.
const (
	fallbackAgentLimit  = 10
	fallbackAgentWindow = time.Minute
)

// pacedCap scales a memory-api limit down to the cap the reactor paces against,
// never below 1.
func pacedCap(limit int) int {
	c := int(float64(limit) * agentRateCapHeadroom)
	if c < 1 {
		c = 1
	}
	return c
}

// sharedVASlugs are the switchboard VAs that aggregate many NPCs under one
// agent-name — the only slugs the per-agent pacing actually protects (a
// dedicated 1:1 VA can't burst a shared limit). Always queried, even when no
// actor of the slug exists at boot (visitors spawn on demand), so the slug is
// already gated the moment its first NPC ticks.
func sharedVASlugs() []string {
	return sim.SharedVASlugs()
}

// newLLMClient builds the engine's one memapi client. It feeds the budget alarm
// recorder (LLM-513) and classifies which VAs get scene-scoped chat history in
// memory-api (LLM-687). The engine is the one source of that classification, so
// a client built without sim.IsSceneScopedAgent sends no history_scope at all.
func newLLMClient(baseURL, apiKey string, budget *sim.VABudgetHealth, opts ...memapi.Option) *memapi.Client {
	all := []memapi.Option{
		memapi.WithBudgetObserver(budget),
		memapi.WithSceneScopedAgents(sim.IsSceneScopedAgent),
	}
	all = append(all, opts...)
	return memapi.NewClient(baseURL, apiKey, all...)
}

// installAgentRateLimits queries memory-api for the effective rate limit of the
// VA slugs the engine drives and installs per-agent tick caps on the world
// (LLM-156). MUST be called before the world loop starts (the write is
// unsynchronized — see World.SetAgentRateLimits). On a fetch failure it falls
// back to conservative pacing for the shared VAs rather than leaving the whole
// process un-paced for one transient boot-time API blip.
func installAgentRateLimits(ctx context.Context, world *sim.World, client *memapi.Client) {
	slugs := agentSlugsToQuery(world)
	fetched, err := client.FetchRateLimits(ctx, slugs)
	if err != nil {
		limits := make(map[string]sim.AgentRateLimit, len(sharedVASlugs()))
		for _, slug := range sharedVASlugs() {
			limits[slug] = sim.AgentRateLimit{Cap: pacedCap(fallbackAgentLimit), Window: fallbackAgentWindow}
		}
		world.SetAgentRateLimits(limits)
		log.Printf("engine: agent rate-limit fetch failed (%v); pacing shared VAs at conservative fallback %d/%s",
			err, pacedCap(fallbackAgentLimit), fallbackAgentWindow)
		return
	}
	limits := make(map[string]sim.AgentRateLimit, len(fetched))
	for slug, rl := range fetched {
		if rl.Limit <= 0 {
			continue
		}
		window := time.Duration(rl.WindowMS) * time.Millisecond
		if window <= 0 {
			window = fallbackAgentWindow
		}
		limits[slug] = sim.AgentRateLimit{Cap: pacedCap(rl.Limit), Window: window}
	}
	world.SetAgentRateLimits(limits)
	log.Printf("engine: installed per-agent tick caps for %d of %d VA(s) (%.0f%% headroom under the memory-api limit)",
		len(limits), len(slugs), agentRateCapHeadroom*100)
}

// agentSlugsToQuery is the union of the shared VAs and every distinct non-empty
// Actor.LLMAgent present at boot — the set the startup rate-limit query resolves.
func agentSlugsToQuery(world *sim.World) []string {
	seen := make(map[string]struct{})
	var slugs []string
	add := func(slug string) {
		if slug == "" {
			return
		}
		if _, ok := seen[slug]; ok {
			return
		}
		seen[slug] = struct{}{}
		slugs = append(slugs, slug)
	}
	for _, slug := range sharedVASlugs() {
		add(slug)
	}
	for _, a := range world.Actors {
		add(a.LLMAgent)
	}
	return slugs
}

// run wires the full runtime onto an already-loaded world, operates it until a
// stop request is honoured, then performs the shutdown sequence (final
// checkpoint) and returns once the world goroutine has stopped.
//
// A GRACEFUL stop request may be refused: if the world cannot be durably
// checkpointed, run aborts the shutdown and keeps operating, waiting for a
// further request (LLM-404 — see the stop gate below, and stop.go). So run may
// consume many stop requests before it returns; only a force stop, or a graceful
// stop whose gate checkpoint succeeded, ends it.
func run(rt runtime, stop stopSignals) error {
	// A run with no stop channel at all could never return — the gate below would
	// block on two nil receives forever. A nil channel is a legitimate way to say
	// "this engine cannot be stopped THAT way" (the tests use it, and the Windows
	// build has no graceful signal), but both nil is a wiring bug, not a mode.
	if stop.force == nil && stop.graceful == nil {
		return fmt.Errorf("engine: run needs at least one stop channel (both force and graceful are nil)")
	}

	// Two independent contexts. worldCtx drives the world goroutine plus every
	// ticker, cascade sweep, and the tick-worker pool — everything that must
	// stay alive to build the final checkpoint. checkpointerCtx drives only
	// the periodic checkpointer, so shutdown can stop the periodic writes
	// FIRST (and force one authoritative final write) while the world is still
	// running. See the shutdown sequence below.
	worldCtx, cancelWorld := context.WithCancel(context.Background())
	defer cancelWorld()
	checkpointerCtx, cancelCheckpointer := context.WithCancel(context.Background())
	defer cancelCheckpointer()
	// actionLogWriterCtx drives the durable action-log writer goroutine
	// (ZBBS-WORK-376). Separate from worldCtx so shutdown can drain it AFTER the
	// world goroutine has stopped emitting (no more Appends) and BEFORE main
	// closes the pool.
	actionLogWriterCtx, cancelActionLogWriter := context.WithCancel(context.Background())
	defer cancelActionLogWriter()

	// Agent-tick execution pipeline: tool registry → harness → worker pool.
	// The registry is the set of tools an NPC's LLM may call during a tick.
	registry := handlers.NewRegistry()
	// recall + memorize (observations) reach llm-memory-api directly for memory
	// search / note I/O; the production LLM client (memapi) implements both
	// llm.MemorySearcher and llm.MemoryWriter. Assert here so a client that can't
	// do memory fails loudly at startup rather than at the first recall/memorize.
	// The messages leave the client itself out, also as %T: it holds the API key,
	// and main logs what run returns.
	searcher, ok := rt.LLMClient.(llm.MemorySearcher)
	if !ok {
		return errors.New("engine: the LLM client does not implement llm.MemorySearcher (recall needs it)")
	}
	writer, ok := rt.LLMClient.(llm.MemoryWriter)
	if !ok {
		return errors.New("engine: the LLM client does not implement llm.MemoryWriter (memorize needs it)")
	}
	if err := registerTools(registry, searcher, writer); err != nil {
		return err
	}
	ownNotes, ok := rt.LLMClient.(llm.OwnNotesSearcher)
	if !ok {
		return errors.New("engine: the LLM client does not implement llm.OwnNotesSearcher (a villager's notes on arrival need it)")
	}
	harnessCfg := handlers.HarnessConfig{
		Client:   rt.LLMClient,
		Registry: registry,
		OwnNotes: ownNotes,
	}
	// The villagers who are away think at home, on both ends of the road (LLM-1549).
	if rt.VillageLink == nil {
		rt.VillageLink = newVillageLink(rt.World, villagelink.Config{})
	}
	minds, err := newMindKeeper(rt.World, rt.VillageLink, rt.LLMClient, searcher, writer)
	if err != nil {
		return fmt.Errorf("the minds of the travelers: %w", err)
	}
	if harnessCfg.MindRoad = rt.MindRoad; harnessCfg.MindRoad == nil {
		harnessCfg.MindRoad = minds
	}
	// Nil without a database (the lifecycle test). A nil *pg.ActionLogRepo in the
	// interface would not compare as nil, so it is set only when there is one.
	if rt.ActionLog != nil {
		harnessCfg.OwnTrades = rt.ActionLog
	}
	// Capture rendered prompts only when the umbilical (and its ring) is wired —
	// leaving PromptSink as a nil interface otherwise, so the harness skips the
	// capture entirely rather than calling a typed-nil sink each tick.
	if rt.PromptRing != nil {
		harnessCfg.PromptSink = rt.PromptRing
	}
	// Capture the chat exchange only when the umbilical (and its ring) is wired,
	// leaving ChatSink a nil interface otherwise (ZBBS-HOME-382).
	if rt.ChatRing != nil {
		harnessCfg.ChatSink = rt.ChatRing
	}
	harness, err := handlers.NewHarness(harnessCfg)
	if err != nil {
		return fmt.Errorf("build tick harness: %w", err)
	}
	tickPool := handlers.NewTickWorkerPoolWithHarness(rt.World, rt.TickSink, harness)

	// Wire everything that subscribes to world events or installs world-level
	// controllers. All of this must happen BEFORE world.Run starts processing
	// commands (subscriber registration mutates world state directly). Cascade
	// sweep goroutines spawned here block on their initial settings read until
	// Run starts — harmless.
	handlers.RegisterTickHandlers(rt.World, tickPool) // admission controller + ReactorTickDue subscriber (one unit)
	handlers.RegisterSpeechHandlers(rt.World)
	handlers.RegisterPayHandlers(rt.World)
	handlers.RegisterDwellHandlers(rt.World)
	handlers.RegisterSourceActivityHandlers(rt.World)  // LLM-69: NPC completion beat for timed eat/drink/harvest
	handlers.RegisterProductionCycleHandlers(rt.World) // LLM-319: NPC completion beat for a landed production batch — the wake to decide about the next one
	handlers.RegisterSceneQuoteHandlers(rt.World)
	handlers.RegisterPayWithItemHandlers(rt.World)
	handlers.RegisterLaborHandlers(rt.World) // LLM-187: wake the employer when a worker solicits work (accept_work/decline_work)
	sim.RegisterAcquaintanceSubscriber(rt.World)
	sim.RegisterVisitorReturnerSubscriber(rt.World)       // LLM-372: promote a traveler who meets a player to a durable returner + record familiarity
	sim.RegisterRoomWalkSubscriber(rt.World)              // LLM-768: walk a stoker to the hearth (keeper back after) and a diner to a seat, inside rooms
	sim.RegisterStoreGuest(rt.World)                      // LLM-1702: the guest of the store room goes to his seat
	sim.RegisterSummonSubscriber(rt.World)                // ZBBS-HOME-311: advance summon errands on arrival + arrival-warrant suppression hook
	sim.RegisterTravel(rt.World)                          // LLM-1551: a villager who walks to a sign to go to another village
	sim.RegisterJourneys(rt.World)                        // LLM-1546: a guest who walks to the sign for his village goes home
	sim.RegisterSleepSubscriber(rt.World)                 // ZBBS-HOME-284 #2: auto-sleep NPCs on arrival home
	sim.RegisterClosedBusinessSubscriber(rt.World)        // ZBBS-HOME-353: remember a business found shut on arrival
	sim.RegisterOutOfStockSubscriber(rt.World)            // ZBBS-HOME-363: remember a vendor-item found out of stock on a failed buy
	sim.RegisterDeclinedWorkSubscriber(rt.World)          // LLM-198: remember an employer that declined a labor offer; drop it from the worker's seek-work directory for 12h
	sim.RegisterSaleStandoffSubscriber(rt.World)          // LLM-525: remember a buy negotiation that dead-ended; drop that (shop, item) from the buy directory for 4h
	sim.RegisterTradeReversalSubscriber(rt.World)         // LLM-555: remember selling an item to someone; refuse buying that good back off them for 3h
	sim.RegisterNoHiringSubscriber(rt.World)              // LLM-210: remember a business whose keeper was on break (present but not hireable); drop it from the seek-work directory
	sim.RegisterSeekWorkVisitedSubscriber(rt.World)       // LLM-563: remember a business called at while job-hunting; rank it after untried ones in the seek-work directory for 2h
	sim.RegisterHelpedByWorkerSubscriber(rt.World)        // LLM-228: employer remembers a worker who completed a paid job; recall it at the decision section when they solicit again (36h)
	sim.RegisterKnownPlaceSubscriber(rt.World)            // LLM-77: remember a place's affordance on gather/purchase (durable world-memory)
	sim.RegisterGatherTargetSubscriber(rt.World)          // LLM-93: remember the bush an NPC walked to, so gather prefers it over the nearest
	sim.RegisterLaborArrivalSubscriber(rt.World)          // LLM-229: start a hired worker's job when they (and the owner) reach the employer's workplace
	sim.RegisterLodgingMorningDescentSubscriber(rt.World) // ZBBS-HOME-312 #2: walk a naturally-woken lodger PC down to the common room
	sim.RegisterStoryWatcher(rt.World)                    // LLM-892: finish a player's story beat from the event that completes it
	cascade.RegisterProductionCascades(worldCtx, rt.World, rt.LLMClient)

	// LLM-695: the magistrates' sittings. Reads the durable record through the
	// action-log repo and keeps the bench book through memory-api note I/O; both
	// are absent in the headless lifecycle test, which wires no action-log sink.
	var courtRunner *court.Runner
	if rt.ActionLog != nil {
		notes, hasNotes := rt.LLMClient.(court.NoteStore)
		mail, hasMail := rt.LLMClient.(court.Mailer)
		if hasNotes && hasMail {
			courtRunner = court.Register(worldCtx, rt.World, rt.LLMClient, rt.ActionLog, notes, rt.CourtCases, rt.CourtRequests, mail)
		} else {
			log.Printf("engine: the LLM client has no note I/O or no mail — the magistrates will not sit")
		}
	}

	// WebSocket event hub (Slice 2 WS /events). Subscribed before world.Run,
	// like every other subscriber; its Run goroutine owns the client fan-out.
	// Only wired when the HTTP surface is enabled (it serves the /events route).
	var eventsHub *httpapi.Hub
	if rt.HTTPListener != nil {
		eventsHub = httpapi.NewHub(httpapi.TranslateEvent)
		rt.World.Subscribe(eventsHub)
		go eventsHub.Run(worldCtx)
	}

	// Start the world command loop. This stamps world.LifecycleContext, which
	// the sweep goroutines' AfterFunc re-arm chains key off. worldDone closes
	// when Run returns — shutdown waits on it so the process doesn't tear down
	// dependencies (the pgxpool) while the world goroutine is still unwinding.
	worldDone := make(chan struct{})
	go func() {
		rt.World.Run(worldCtx)
		close(worldDone)
	}()

	// Durable action-log writer (ZBBS-WORK-376): drains the agent_action_log
	// queue to pg off the world goroutine. Nil sink in the headless lifecycle
	// test, so guard. Drained in the shutdown sequence below, after worldDone.
	actionLogWriterDone := make(chan struct{})
	if rt.ActionLog != nil {
		go func() {
			rt.ActionLog.Run(actionLogWriterCtx)
			close(actionLogWriterDone)
		}()
	} else {
		close(actionLogWriterDone)
	}

	// Resume walks the previous process had in flight at shutdown
	// (ZBBS-HOME-449): each checkpointed move_destination re-dispatches
	// through the normal MoveActor, so a deploy restart no longer strands
	// mid-walk actors wherever the final checkpoint caught them. Runs
	// before the tickers start so the resumed walks win any race with
	// producers that would re-target an apparently-idle actor.
	if _, err := rt.World.SendContext(worldCtx, sim.ResumeCheckpointedWalks(time.Now().UTC())); err != nil {
		log.Printf("engine: resume checkpointed walks: %v", err)
	}

	// Launch the worker pool (workers complete ticks via SendContext to world)
	// and every periodic ticker/sweep, all bound to worldCtx.
	tickPool.Start(worldCtx)
	startTickers(worldCtx, rt.World)

	// PC presence heartbeat (LLM-342): the player's live WebSocket — not the
	// render-loop /pc/me poll — is the presence signal. Re-stamps LastPCSeenAt for
	// every WS-connected PC each interval, so a hidden or occluded tab (whose socket
	// stays alive) keeps the player present in the room, his huddle, and the
	// keeper's customer list; a closed tab / sleep / dropped network stops the
	// stamps and the presence sweep reclaims the ghost. Wired only when the WS
	// surface exists — eventsHub is nil in the headless lifecycle.
	if eventsHub != nil {
		// Declared here rather than in RegisterCoreTickers because this ticker is
		// CONDITIONAL: it only runs when the WS surface exists. A headless engine never
		// starts it, and declaring a cadence for a ticker that is deliberately not
		// running would make the staleness alarm scream about its silence forever.
		// Registration tracks the launch, so the contract exists exactly when the
		// goroutine does.
		rt.World.RegisterTicker("pc_presence_heartbeat", sim.PCPresenceHeartbeatInterval)
		go sim.RunPCPresenceHeartbeat(worldCtx, rt.World, eventsHub)
	}

	// Schedule-window trigger for the washerwoman / town-crier routes
	// (ZBBS-HOME-446): once a minute, fire a route at the carrier's
	// window start and end boundaries (laundry out at start / in at end;
	// crier tours the boards at both). Lives in cascade but is wired here
	// with the other tickers so RegisterNPCRoutes stays pure subscriber
	// wiring.
	go cascade.RunRouteScheduleTicker(worldCtx, rt.World)

	// Daily sim-conversation push (ZBBS-WORK-376 piece 3). Bound to worldCtx so
	// it stops with the world; it reads pg + POSTs to the API, independent of
	// the world goroutine. Nil in the headless lifecycle test (no pg). Waited at
	// shutdown (below) before main closes the pool, so an in-flight query/POST
	// isn't cut mid-flight.
	simPushDone := make(chan struct{})
	if rt.SimPush != nil {
		go func() {
			rt.SimPush.Run(worldCtx)
			close(simPushDone)
		}()
	} else {
		close(simPushDone)
	}

	// Declared here because the link below reports it too. See the checkpointer.
	checkpointHealth := &sim.CheckpointHealth{}

	// The link to other villages (LLM-1543). All of it is there in every village, and does
	// nothing without a coordinator. It has a context of its own, because it stops before the
	// final checkpoint: see the shutdown below.
	linkCtx, cancelLink := context.WithCancel(worldCtx)
	defer cancelLink()
	rt.VillageLink.SetHealth(villageHealth(rt.World, checkpointHealth))
	rt.VillageLink.AnswerNewer(wire.AskTravelers, villageTravelers(rt.World))
	rt.VillageLink.AnswerNewer(wire.AskMap, villageMap(rt.World))
	rt.VillageLink.OnEnd(minds.wait) // the calls to the minds run beside the handlers
	save := rt.Save
	journeys := newJourneyKeeper(rt.World, rt.VillageLink, func(ctx context.Context) error {
		clamps, err := sim.CheckpointNow(ctx, rt.World, rt.Save)
		if err == nil {
			checkpointHealth.RecordSuccess(time.Now(), clamps)
		}
		return err
	})
	if rt.SpriteWriter != nil { // a nil pointer in an interface is not nil
		journeys.looks = rt.SpriteWriter
	}
	if rt.ItemKindWriter != nil {
		journeys.goods = rt.ItemKindWriter
	}
	rt.VillageLink.SetBetween(journeys.between)
	rt.VillageLink.SetHomeward(journeys.callEverybodyHome, journeys.saveNow)
	// Whoever saves, the journeys hear of it: they say only what is saved. The rows of the action
	// log that waited for a save go out then too, also at the final one (sim/held_rows.go).
	rt.Save = func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
		if err := save(ctx, cp); err != nil {
			return err
		}
		journeys.saved(ctx, cp)
		return nil
	}
	rt.World.RegisterTicker(sim.JourneyTicker, sim.JourneyTick)
	var linkParts sync.WaitGroup
	if rt.ActionLog != nil && rt.VisitLog != nil && rt.VisitPush != nil {
		days := newDayKeeper(rt.World, rt.VillageLink, rt.VisitLog, rt.ActionLog.Written, rt.VisitPush) // before the link runs
		linkParts.Go(func() { days.run(linkCtx) })
	}
	linkParts.Go(func() { rt.VillageLink.Run(linkCtx) })
	linkParts.Go(func() { journeys.run(linkCtx) })
	linkParts.Go(func() { newCoordinatorNews(rt.World, rt.VillageLink).run(linkCtx) })
	linkDone := make(chan struct{})
	go func() {
		defer close(linkDone)
		linkParts.Wait()
	}()

	// Periodic checkpointer. checkpointerDone closes when the loop has fully
	// stopped — the shutdown path waits on it before forcing the final
	// checkpoint, so the two never overlap. checkpointHealth records each
	// attempt's outcome so the umbilical can surface checkpoint health
	// remotely (ZBBS-HOME-334) — wired to the HTTP server below.
	checkpointerDone := make(chan struct{})
	go func() {
		sim.RunCheckpointer(checkpointerCtx, rt.World, rt.Save, checkpointHealth)
		close(checkpointerDone)
	}()

	// Read surface (Slice 2). Handlers read world.Published() lock-free, so the
	// HTTP server is independent of the world goroutine's liveness — it's shut
	// down first on the way out (stop accepting reads before anything else
	// unwinds). Skipped when HTTPListener is nil (headless-only).
	var httpServer *http.Server
	if rt.HTTPListener != nil {
		server := httpapi.NewServer(rt.World, rt.Auth)
		server.SetEventsHub(eventsHub)
		// Backs the admin PATCH /api/assets/{id}/door|footprint|stand editor routes
		// (LLM-263). Wired whenever pg is present — a player-admin editor route,
		// independent of the umbilical. Guarded like the ActionLog store below: a
		// typed-nil *pg.AssetsRepo boxed into the interface would read as non-nil and
		// defeat the handler's nil-writer 503 guard, so only wire a real one.
		if rt.AssetGeometryWriter != nil {
			server.SetAssetGeometryWriter(rt.AssetGeometryWriter)
			// Same concrete *pg.AssetsRepo backs the asset refresh-default write
			// (LLM-363) — reference data, no checkpoint path, wired whenever pg is
			// present. Guarded by the same non-nil check for the same typed-nil reason.
			server.SetAssetRefreshDefaultWriter(rt.AssetGeometryWriter)
		}
		// Backs PUT /api/village/terrain (LLM-1489). Same typed-nil guard.
		if rt.TerrainWriter != nil {
			server.SetTerrainWriter(rt.TerrainWriter)
			// The operator's growth of the land (LLM-1611). Taking one back saves the
			// village first, by the same way as the periodic checkpoint.
			server.SetLandGrower(rt.TerrainWriter, func(ctx context.Context) error {
				clamps, err := sim.CheckpointNow(ctx, rt.World, rt.Save)
				if err == nil {
					checkpointHealth.RecordSuccess(time.Now(), clamps)
				}
				return err
			})
		}
		// Backs the operator's text and look routes (LLM-1563). Same typed-nil guard.
		if rt.LookWriter != nil {
			server.SetLookWriter(rt.LookWriter)
		}
		// Backs the character creator's POST /pc/outfit (LLM-691). Same typed-nil guard.
		if rt.SpriteWriter != nil {
			server.SetSpriteWriter(rt.SpriteWriter)
		}
		// Backs the client event beacon (LLM-880). Same typed-nil guard.
		if rt.ClientEvents != nil {
			server.SetClientEventStore(rt.ClientEvents)
		}
		server.SetVillageLink(rt.VillageLink)
		server.SetSettingDefaults(pg.DefaultSettings())
		server.SetTravel(journeys.Hurry, journeys.saveNow)
		// Enables the operator-gated umbilical routes. Nil when UMBILICAL_ENABLED
		// is unset → SetTelemetry not called → routes never registered.
		if rt.Umbilical != nil {
			server.SetTelemetry(rt.Umbilical)
			server.SetPrompts(rt.PromptRing)                // backs /umbilical/agent/prompts (ZBBS-HOME-360)
			server.SetChat(rt.ChatRing)                     // backs /umbilical/chat (ZBBS-HOME-382)
			server.SetMemoryAPIBaseURL(rt.MemoryAPIBaseURL) // backs /umbilical/turns (ZBBS-HOME-396)
			// Backs /umbilical/transcript (LLM-35). Guarded: a typed-nil
			// *pg.ActionLogRepo stored into the interface would read as non-nil and
			// defeat the handler's nil-store 503 guard, so only wire a real one.
			if rt.ActionLog != nil {
				server.SetTranscriptStore(rt.ActionLog)
				server.SetSettlementStore(rt.ActionLog) // LLM-105: durable settlements audit read
			}
			if courtRunner != nil {
				server.SetCourt(courtRunner) // LLM-695: backs /umbilical/court/sit
			}
			server.SetCheckpointHealth(checkpointHealth)
			server.SetVABudgetHealth(rt.VABudgetHealth) // LLM-513: budget-exhaustion alarm feed
			server.SetEngineCrash(rt.EngineCrash)       // LLM-999: previous process's crash alarm
			if rt.UmbilicalControl {
				server.SetControlEnabled(true)
				server.SetRouteForcer(cascade.ForceRouteCommand) // backs /umbilical/route (force a crier/washerwoman tour on demand)
				if rt.RecipeWriter != nil {
					server.SetRecipeWriter(rt.RecipeWriter) // backs /umbilical/recipe/set (LLM-97) — durable item_recipe upsert
				}
				if rt.SatisfiesWriter != nil {
					server.SetSatisfiesWriter(rt.SatisfiesWriter) // backs /umbilical/item/set-satisfies (LLM-119) — durable item_satisfies upsert
				}
				if rt.ItemKindWriter != nil {
					server.SetItemKindWriter(rt.ItemKindWriter) // backs /umbilical/item/set (LLM-200) — durable item_kind upsert
				}
				if rt.StandingRankWriter != nil {
					server.SetStandingRankWriter(rt.StandingRankWriter) // backs /umbilical/story/rank/set (LLM-895)
				}
			}
		}
		// Connection time limits (LLM-1311), so a slow or silent client cannot
		// hold connections open for ever:
		//   - ReadHeaderTimeout closes a connection that does not send its
		//     request headers within 10 seconds.
		//   - IdleTimeout closes a kept-alive connection that sends no next
		//     request within 2 minutes. Without it, Go waits for ever, because
		//     the header timer starts only when the next request begins.
		// Both stop applying when a request becomes a WebSocket. There is no
		// ReadTimeout or WriteTimeout on purpose: they would also stop the
		// long-lived WebSocket (/api/village/events) and slow umbilical reads.
		// So a request body still has no time limit.
		httpServer = &http.Server{
			Handler:           server.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       2 * time.Minute,
		}
		go func() {
			if err := httpServer.Serve(rt.HTTPListener); err != nil && err != http.ErrServerClosed {
				log.Printf("engine: http server: %v", err)
			}
		}()
		log.Printf("engine: read surface listening on %s", rt.HTTPListener.Addr())
	}

	log.Printf("engine: v2 sim engine running")

	// The stop gate (LLM-404). A graceful stop proves the world can be durably
	// saved BEFORE anything is torn down, and refuses to go any further if it
	// cannot — the engine simply keeps running and waits for another request.
	//
	// The checkpoint here is an ordinary CheckpointNow against a fully live
	// engine: exactly what the periodic checkpointer does every interval, so it
	// is safe at any moment and needs no quiescing. Its whole job is to answer
	// one question — "if we exit, does the village survive?" — while the answer
	// is still cheap to act on.
	//
	// On abort NOTHING has been stopped, so there is nothing to restart: the
	// world goroutine, tickers, cascades, tick pool, HTTP surface and periodic
	// checkpointer all keep running untouched, and the checkpoint_failure alarm
	// (LLM-394) keeps firing on every umbilical response until durability is
	// repaired. That is the entire reason the gate sits here rather than at the
	// final checkpoint below: the teardown is ONE-WAY (a stopped TickWorkerPool
	// panics on Start, a shut-down http.Server cannot be reused), so a refusal
	// discovered mid-teardown would have no engine left to resume.
	mode := stopForce
	gateOK := false
gate:
	for {
		// Force first, and on its own, so it PREEMPTS a graceful request that is
		// already pending — an operator who gives up mid-abort ("fine, take the
		// loss, just bring it down") must not be made to wait out another
		// multi-second gate checkpoint first. A bare select over both channels
		// would pick between two ready cases at RANDOM; this makes the priority
		// explicit.
		select {
		case <-stop.force:
			break gate
		default:
		}
		select {
		case <-stop.force:
			break gate
		case _, ok := <-stop.graceful:
			if !ok {
				// Nothing closes these channels today. If something ever does,
				// force is the least surprising reading of it — and it keeps a
				// closed channel from spinning this loop on a failing gate.
				break gate
			}
			log.Println("engine: graceful stop requested — checkpointing before teardown")
			gateCtx, cancelGate := context.WithTimeout(context.Background(), finalCheckpointTimeout)
			gateClamps, gateErr := sim.CheckpointNow(gateCtx, rt.World, rt.Save)
			cancelGate()
			if gateErr != nil {
				// A failed gate IS a failed checkpoint — record it so it feeds the
				// consecutive-failure streak behind the alarm, same as a periodic one.
				checkpointHealth.RecordFailure(time.Now(), gateErr)
				log.Printf("engine: CRITICAL graceful stop ABORTED — the world is NOT durably saved: %v", gateErr)
				log.Printf("engine: the village is STILL RUNNING and nothing has been torn down. Exiting now would discard %s. "+
					"Repair durability and stop again, or force the stop (SIGTERM / `systemctl stop`) to exit anyway and accept the loss.",
					discardedSince(checkpointHealth, time.Now()))
				continue
			}
			checkpointHealth.RecordSuccess(time.Now(), gateClamps)
			if !gateClamps.Clean() {
				log.Printf("engine: stop gate checkpoint CLAMPED — %s", gateClamps.Summary())
			}
			log.Println("engine: graceful stop gate passed — world is durably saved")
			mode, gateOK = stopGraceful, true
			break gate
		}
	}
	log.Printf("engine: shutting down (%s stop)...", mode)

	// Stop accepting HTTP reads first, before any runtime teardown.
	if httpServer != nil {
		httpCtx, cancelHTTP := context.WithTimeout(context.Background(), httpShutdownTimeout)
		if err := httpServer.Shutdown(httpCtx); err != nil {
			log.Printf("engine: http shutdown: %v", err)
		}
		cancelHTTP()
	}

	// So does the link to other villages, and its last message is worked on before the final
	// checkpoint: nothing that another village was told may be missing in the save. A handler
	// that does not end in time breaks that rule, which package villagelink gives it.
	cancelLink()
	select {
	case <-linkDone:
	case <-time.After(linkStopTimeout):
		log.Printf("engine: a message from another village is still worked on after %s; going on without it", linkStopTimeout)
	}

	// Shutdown order is load-bearing:
	//
	//  1. Stop the periodic checkpointer and wait for it to fully exit. Any
	//     in-flight periodic write is cancelled and rolls back atomically,
	//     leaving the prior checkpoint intact; the final write below
	//     supersedes it.
	//  2. Stop the tick pool and drain workers. Their in-flight commits
	//     complete against the still-running world goroutine.
	//  3. Force ONE final checkpoint with a fresh (uncancelled) context while
	//     the world goroutine is still alive — this is the authoritative
	//     persisted state.
	//  4. Cancel worldCtx and WAIT for World.Run to exit: only then is it safe
	//     for the caller to tear down the repo/pool.
	cancelCheckpointer()
	<-checkpointerDone

	tickPool.Stop()
	tickPool.Wait()

	// A graceful stop reaches here having ALREADY written a checkpoint at the gate,
	// so it writes the world twice. That is deliberate and it is safe. Deliberate,
	// because the tick pool drained just above and its workers committed their
	// in-flight ticks on the way out — the gate write predates those, and this is
	// the one that captures them. Safe, because SaveWorld is idempotent by
	// construction: each aggregate upserts every row in the snapshot at a fresh
	// snapshot_gen and then sweeps `WHERE snapshot_gen < $1`, so the durable state
	// it leaves is a pure function of the snapshot handed to it, with no dependence
	// on when (or how recently) the last one ran. Two checkpoints seconds apart are
	// the same operation as the two the periodic checkpointer does one interval apart.
	finalStart := time.Now()
	finalCtx, cancelFinal := context.WithTimeout(context.Background(), finalCheckpointTimeout)
	finalClamps, err := sim.CheckpointNow(finalCtx, rt.World, rt.Save)
	cancelFinal()
	finalTook := time.Since(finalStart)
	if err != nil {
		// Don't fail the whole shutdown on a final-checkpoint error — the
		// prior checkpoint is still intact. Log and proceed to stop the world.
		//
		// Unlike the periodic loop (which skips recording a checkpoint the
		// SHUTDOWN cancelled — that's a race, not a failure), finalCtx is a
		// fresh Background-derived timeout, never the shutdown context. An
		// error here means the final write genuinely failed or exceeded
		// finalCheckpointTimeout — a real durability failure worth surfacing to
		// the operator, so it is recorded unconditionally.
		//
		// Reaching here means one of two things, and both deserve the shouting
		// (LLM-404). On a FORCE stop it is the accepted loss being realised — the
		// operator asked to exit regardless, and this line is the receipt for what
		// that cost. On a GRACEFUL stop the gate above already proved the world was
		// saveable seconds ago, so this is a genuinely transient failure and the
		// loss is bounded to the window since that gate write — not to the last
		// periodic checkpoint.
		checkpointHealth.RecordFailure(time.Now(), err)
		log.Printf("engine: CRITICAL final checkpoint FAILED — exiting anyway on a %s stop, DISCARDING %s: %v",
			mode, discardedSince(checkpointHealth, time.Now()), err)
	} else {
		checkpointHealth.RecordSuccess(time.Now(), finalClamps)
		log.Println("engine: final checkpoint written")
		// The shutdown checkpoint is the one nobody is watching a dashboard for,
		// and its clamps are the last word on what the world looked like before it
		// went away. Put them in the journal (LLM-392).
		if !finalClamps.Clean() {
			log.Printf("engine: final checkpoint CLAMPED — %s", finalClamps.Summary())
		}
	}

	// The one line the deploy reads back out of the journal (LLM-404). Emitted
	// here, where every fact about the shutdown is settled and before the world
	// teardown below can add noise between it and the reader.
	logShutdownSummary(mode, gateOK, checkpointHealth, finalClamps, finalTook, err)

	// Stop the world and block until Run has actually returned. cancelWorld is
	// also deferred (cleanup for early returns before the world starts);
	// calling it explicitly here makes the normal-path wait unambiguous. The
	// tickers/cascades are keyed to worldCtx and exit alongside Run; none of
	// them touch the repo directly (only the now-stopped checkpointer did), so
	// waiting on Run is sufficient before the caller closes the pool.
	cancelWorld()
	select {
	case <-worldDone:
	case <-time.After(worldStopTimeout):
		return fmt.Errorf("world did not stop within %s of cancellation", worldStopTimeout)
	}

	// World is stopped — no more action-log Appends will arrive. Drain the
	// durable writer (ZBBS-WORK-376) before the caller closes the pool, so the
	// day's tail of audit rows lands rather than being lost on exit.
	cancelActionLogWriter()
	<-actionLogWriterDone

	// The daily push is bound to worldCtx (cancelled above). Wait for it to
	// return before the caller closes the pool, so an in-flight cursor write or
	// day-events query isn't racing pool teardown. A partial catch-up is safe —
	// the cursor only advances per fully-pushed day and the API upsert is
	// idempotent, so the next run resumes cleanly (ZBBS-WORK-376 piece 3).
	<-simPushDone

	return nil
}

// registerTools installs every production tick tool into the registry. There
// is deliberately no handlers.RegisterAllProductionTools helper — the tool
// surface is a composition choice the entrypoint owns. A registration failure
// is a wiring bug, surfaced to the caller to fail loudly at startup.
func registerTools(r *handlers.Registry, searcher llm.MemorySearcher, writer llm.MemoryWriter) error {
	// Registration order IS the advertised-tool order (AdvertisedSpecs preserves
	// it) and gateTools drops a gated-off tool in place, so the advertised set
	// is registration order with holes. Provider prompt-prefix caching keys on a
	// byte-identical LEADING span, and caching only catches up to the FIRST
	// divergence between two requests — so the order is tuned for cache stability
	// (LLM-328): the tools present for essentially every stationary, non-laboring
	// actor regardless of role/needs/offers lead, and the situational tools that
	// a gate turns on for only some actors trail. That way a per-actor divergence
	// (one actor has produce / accept_pay / solicit_work, another doesn't) falls
	// at the TAIL of the tools block, leaving the whole common head warm and
	// shared across a morning burst of co-ticking NPCs. This is ORDER only — the
	// same tools are registered and the same gates apply, so it is intended to be
	// behavior-preserving; but tool order IS model-facing (the model reads an
	// ordered array), so it is not a strict guarantee — the deepseek behavior
	// soak (LLM-325) is the backstop. The family composites (RegisterPayWithItemFamily / …Labor
	// / …Give) are bypassed here in favor of the granular registrars so each
	// member lands in its cache-appropriate section; the full family is still
	// registered (no dangling offer surface), just not contiguously —
	// TestRegisterTools_*FamilyMembership pins granular == composite.
	register := []struct {
		name string
		fn   func(*handlers.Registry) error
	}{
		// ── Common head: advertised to any stationary, non-laboring actor. ──
		{"speak", handlers.RegisterSpeak},
		{"move_to", handlers.RegisterMoveTo}, // ZBBS-HOME-285
		{"consume", handlers.RegisterConsume},
		// pay_with_item — the commerce/purchase path (family split for cache
		// order, LLM-328). NPCs have no bare-coin tool (LLM-726): its free-text
		// memo let coin move for goods that never moved and for remembered
		// debts paid again and again. Coin moves only against goods, a hire, or a
		// wage that the engine recorded as unpaid (pay_wage, LLM-1536).
		// PCs still pay via /pc/pay.
		{"pay_with_item", handlers.RegisterPayWithItem},
		{"sell", handlers.RegisterSceneQuote},
		{"offer_trade", handlers.RegisterOfferTrade}, // ZBBS-HOME-407
		{"give", handlers.RegisterGive},              // LLM-138 (family split for cache order, LLM-328)

		// ── Situational tail: each advertised only when its perception gate
		// fires, so it appears for some actors and not others. Kept after the
		// common head so that divergence truncates the shared prefix only here.
		{"gather", handlers.RegisterGather},                      // ZBBS-WORK-328: only at a gatherable source
		{"produce", handlers.RegisterCraft},                      // LLM-116: only a producer idle at its post
		{"repair", handlers.RegisterRepair},                      // LLM-118: only an owner at their worn business (or the wright on a paid repair, LLM-1092)
		{"service_equipment", handlers.RegisterServiceEquipment}, // LLM-1092: only the wright inside a business he was paid to service
		{"stoke", handlers.RegisterStoke},                        // LLM-412: only the hearth-responsible actor inside, fire out/low
		{"take_wood", handlers.RegisterTakeWood},                 // LLM-1581: only at the town's woodpile, for somebody whose house looks for wood
		{"bake", handlers.RegisterBake},                          // LLM-454: only a resident at home in the evening
		{"place_ward", handlers.RegisterPlaceWard},               // LLM-897: only a resident at home holding a horseshoe its household wants up
		{"let_in", handlers.RegisterLetIn},                       // LLM-20: only a resident with someone at the door
		{"turn_in", handlers.RegisterTurnIn},                     // LLM-447: only off-shift where it sleeps, past dusk
		{"take_break", handlers.RegisterTakeBreak},               // ZBBS-HOME-284 #4: only tired at post/home
		{"stay_open", handlers.RegisterStayOpen},                 // ZBBS-WORK-387: only on the off-shift wind-down cue
		{"deliver_order", handlers.RegisterDeliverOrder},         // ZBBS-HOME-398: only a keeper with a Ready order
		{"send_messenger", handlers.RegisterSendMessenger},       // LLM-1362: only a maker with a finished order whose buyer is away
		{"stop", handlers.RegisterStop},                          // ZBBS-HOME-338: only while moving
		// labor group (LLM-26): solicit_work only for a free worker with an
		// audience; offer_work only when a hireable worker is co-present (LLM-346);
		// accept/decline_work only for whoever owes an answer on a pending offer.
		{"solicit_work", handlers.RegisterSolicitWork},
		{"offer_work", handlers.RegisterOfferWork},
		{"accept_work", handlers.RegisterAcceptWork},
		{"decline_work", handlers.RegisterDeclineWork},
		{"call_off_work", handlers.RegisterCallOffWork},
		{"pay_wage", handlers.RegisterPayWage}, // LLM-1536: only an employer with an unpaid wage, its worker beside him
		// pay-with-item resolution group: advertised only to a seller with a
		// pending offer (accept/decline/counter) or a buyer with a standing one
		// (withdraw) — the pay_with_item head itself is in the common block above.
		{"accept_pay", handlers.RegisterAcceptPay},
		{"decline_pay", handlers.RegisterDeclinePay},
		{"counter_pay", handlers.RegisterCounterPay},
		{"withdraw_pay", handlers.RegisterWithdrawPay},
		// gift resolution group (LLM-138): only a recipient with a pending gift.
		{"accept_gift", handlers.RegisterAcceptGift},
		{"decline_gift", handlers.RegisterDeclineGift},
		{"travel", handlers.RegisterTravel},                                   // LLM-1551: only on a day on which he could go to another village
		{"summon", handlers.RegisterSummon},                                   // ZBBS-HOME-311: currently gated off for everyone (LLM-322)
		{"bring_before_magistrates", handlers.RegisterBringBeforeMagistrates}, // LLM-695: only a constable under the day's limit
		// `done` — the universal terminal tool. The NPC's instructions tell it
		// to end its turn with done, and the v2 harness ends the tick on a
		// ClassTerminal dispatch (sim.TickStatusDone, see sim/reactor_commands.go).
		// Every handler test and the register_*.go composition docs wire this,
		// but production registration omitted it — so a `done` call errored with
		// unknown_tool and the NPC was forced into another tool (typically a
		// walk-off), manufacturing goal-thrash. ZBBS-HOME-369. Kept last so it is
		// the terminal option the model reads after every action tool.
		{"done", func(r *handlers.Registry) error {
			return r.RegisterTerminal("done", handlers.WithDescription(
				"End your turn without doing anything further. Call it when nothing pressing remains, or after an action that does not end your turn on its own. Takes no arguments."))
		}},
	}
	for _, t := range register {
		if err := t.fn(r); err != nil {
			return fmt.Errorf("register tool %s: %w", t.name, err)
		}
	}
	// recall (ZBBS-WORK-321) / memorize (LLM-356) — observation tools; registered
	// separately because they need the memory searcher / writer (the others take
	// only *Registry).
	if err := handlers.RegisterRecall(r, searcher); err != nil {
		return fmt.Errorf("register tool recall: %w", err)
	}
	if err := handlers.RegisterMemorize(r, writer); err != nil {
		return fmt.Errorf("register tool memorize: %w", err)
	}
	return nil
}

// startTickers launches every periodic substrate ticker/sweep in its own
// goroutine, all bound to ctx (= worldCtx). Cascade-owned sweeps are started
// separately by RegisterProductionCascades; these are the core sim tickers
// that live in the sim package itself.
func startTickers(ctx context.Context, w *sim.World) {
	// Declare every cadence contract BEFORE launching anything (LLM-395). Order is
	// load-bearing: an unregistered ticker never alarms, so if this ran after the
	// `go` statements — or from inside the goroutines — a ticker that failed to come
	// up at all would be invisible to the staleness alarm, which is the very failure
	// it exists to catch. Declared first, a ticker that never beats is stale from its
	// registration stamp onward.
	sim.RegisterCoreTickers(w)

	go sim.RunReactorEvaluator(ctx, w)
	go sim.RunLocomotionTicker(ctx, w)
	go sim.RunWaterfowlTicker(ctx, w) // LLM-579: decorative duck swim/shore wander
	go sim.RunFamiliarTicker(ctx, w)  // LLM-800: the duck that follows a duck-pendant wearer
	go sim.RunSightingTicker(ctx, w)  // LLM-1110: who each villager last saw, where and when
	go sim.RunGrazerTicker(ctx, w)    // LLM-639: decorative livestock graze/amble wander
	go sim.RunPhaseTicker(ctx, w)
	go sim.RunNeedsTicker(ctx, w)
	go sim.RunTirednessRecoveryTicker(ctx, w)
	go sim.RunColdTicker(ctx, w)        // LLM-412: storm-exposure cold + hearth storm wake
	go sim.RunGarmentWearTicker(ctx, w) // LLM-422: garment wear (working actors degrade clothing)
	go sim.RunSleepTicker(ctx, w)
	go sim.RunShiftTicker(ctx, w) // ZBBS-WORK-278: shift/duty producer

	go sim.RunDwellTicker(ctx, w)
	go sim.RunProduceTicker(ctx, w)
	go sim.RunRestockTicker(ctx, w)          // ZBBS-WORK-322: buy-side restock producer
	go sim.RunProductionChoiceTicker(ctx, w) // LLM-116: wake an idle multi-output crafter to choose what to forge
	go sim.RunObjectRefreshRegen(ctx, w)
	go sim.RunSourceActivityTicker(ctx, w) // LLM-54: completes timed eat/drink/harvest
	go sim.RunCartRoundTicker(ctx, w)      // LLM-1578: the yard's ox cart brings the wood that is paid for
	go sim.RunMinorWorksTicker(ctx, w)     // LLM-690: breaks and expires the players' minor works
	go sim.RunRoadTicker(ctx, w)           // LLM-1545: what the signs say of the roads to other villages
	go sim.RunOrderSweep(ctx, w)
	go sim.RunPayLedgerSweep(ctx, w)
	go sim.RunLaborLedgerSweep(ctx, w)   // LLM-26: expire pending + settle completed labor offers
	go sim.RunHuddleSilenceSweep(ctx, w) // ZBBS-HOME-417: conclude dormant huddles
	go sim.RunHuddleLoopSweep(ctx, w)    // LLM-159/397: steer + conclude livelocked and over-long conversations (OFF unless huddle_loop_timeout_seconds > 0)
	go sim.RunRoomSweep(ctx, w)
	go sim.RunPCPresenceSweep(ctx, w)     // ZBBS-WORK-326: reclaim ghost (closed-tab) PCs
	go sim.RunPCIdleAudienceSweep(ctx, w) // LLM-466: ask an idle client whether anyone is still watching
	go sim.RunSceneQuoteSweep(ctx, w)
	go sim.RunPricingTicker(ctx, w) // LLM-1379: market price per good from supply and demand
	// ZBBS-HOME-443/446: carve laundry + notice boards out of the bulk
	// rotation — those domains are mutated exclusively by the washerwoman /
	// town-crier routes, which since ZBBS-HOME-446 fire on the carriers' own
	// schedule-window boundaries (see RunRouteScheduleTicker above), not on
	// RotationApplied. The exclusion no longer doubles as the route trigger;
	// it only keeps the midnight bulk pass from re-flipping route-owned
	// objects.
	go sim.RunRotationTicker(ctx, w, sim.RotationScope{
		ExcludeTags: []string{sim.TagLaundry, sim.TagNoticeBoard},
	})

	// LLM-402: not a substrate driver — the liveness probe for the single world
	// command goroutine every ticker above depends on. Started here, with them,
	// because its cadence is declared with theirs in RegisterCoreTickers and the
	// register-before-launch ordering above is what makes a prober that never came
	// up visible rather than silent.
	go sim.RunWorldCommandProbe(ctx, w)
}

// requireEnv reads an environment variable or exits if missing.
func requireEnv(key string) string {
	val := os.Getenv(key)
	if val == "" {
		log.Fatalf("engine: required environment variable %s is not set", key)
	}
	return val
}

// getEnv reads an environment variable with a fallback default.
func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

// envBool reports whether key is set to a truthy value (1/t/true/yes/on, any
// case). Unset or any other value is false — so the umbilical fails closed
// (disabled) on a missing or malformed flag.
func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "t", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// getEnvInt reads key as an int, falling back to fallback when unset or
// unparseable (or non-positive — the buffer size must be positive).
func getEnvInt(key string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil && v > 0 {
		return v
	}
	return fallback
}
