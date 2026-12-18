package cascade

import (
	"context"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// register_production.go — composition helper that wires every production
// cascade subscriber + sweeper for a salem-engine instance. Pulled out
// of main.go so cutover assembly is one call; tests that need a partial
// composition (a single subsystem under examination, or a subset
// without LLM-dependent cascades) keep calling the per-subsystem
// Register* helpers directly.
//
// This is the "all of production" choice — distinct from the handlers
// package's deliberate refusal of a canonical RegisterAllProductionTools
// (see handlers/register_speak.go). Tools have many sensible production
// compositions (PR-by-PR enable/disable, dev-vs-prod surface trimming).
// Cascades do not: in production they all run, full stop. The risk a
// handlers-style "no canonical helper" would protect against — silently
// activating a subsystem the cutover isn't ready for — doesn't apply
// here because cascade Register* helpers are wired into the engine's
// runtime contract from the moment they ship; adding a new cascade
// is itself the activation decision.
//
// Wiring contract: call AFTER LoadWorld (subscribers can run on the
// initial republish; sweep goroutines spawned here capture w.LifecycleContext
// so they unblock on Run's ctx cancel), and BEFORE World.Run starts
// processing commands. The cascade Register* helpers all advertise
// "before Run starts, or from inside a Command.Fn" as the safe entry
// condition; calling this from main.go's startup sequence between
// LoadWorld and `go w.Run(ctx)` is the canonical fit.

// RegisterProductionCascades wires the full production cascade set onto
// w. Composition order is not load-bearing — subscribers register
// independently into w.subscribers, and each cascade is isolated by
// event-type dispatch — but the order below tracks the conceptual
// dependency graph (substrates first, then cascades that consume them)
// to keep the file readable.
//
// ctx is the engine lifecycle context — the same one main.go will
// later pass to World.Run. Sweep goroutines launched inside each
// Register* helper key off w.LifecycleContext (which Run stamps on
// entry), so the ctx passed here is used only for the initial readback
// of settings via SendContext; the in-progress shutdown signal flows
// through w.LifecycleContext after Run starts.
//
// client is the production LLM adapter (engine/sim/llm/memapi.Client).
// The LLM-bearing cascades (atmosphere, consolidation, narration
// expansion, narrative consolidation, noticeboard) call client.Chat
// with their own scene-scoped Requests; the non-LLM cascades ignore it.
//
// Panics on nil w (via each Register*'s wiring guard). Nil client is
// rejected here rather than later: a non-nil client is required by
// production; tests that need a partial composition without LLM
// cascades should call the non-LLM Register* helpers directly instead.
func RegisterProductionCascades(ctx context.Context, w *sim.World, client llm.Client) {
	if w == nil {
		panic("cascade: RegisterProductionCascades requires a non-nil world")
	}
	if client == nil {
		panic("cascade: RegisterProductionCascades requires a non-nil LLM client " +
			"(tests wanting a partial composition should call the per-subsystem " +
			"Register* helpers directly)")
	}

	// Engine-internal substrates and observers — no LLM dependency.
	// These cover the audit trail, encounter detection, and the
	// per-actor reactive primitives.
	RegisterActionLog(ctx, w)
	RegisterEncounter(w)
	RegisterObjectRefreshArrival(w)
	RegisterIdleBackstop(ctx, w)
	RegisterRedNeedBackstop(ctx, w)
	RegisterSeekWorkBackstop(ctx, w)
	RegisterReturnToPostBackstop(ctx, w)
	RegisterHiredRepairBackstop(ctx, w)
	RegisterPriceBook(w)
	RegisterMarketLog(w) // LLM-1379: the sales record the price engine reads
	RegisterNPCRoutes(ctx, w, client)
	// Storm weather sweep (LLM-117) — mechanical, no LLM call; drives the
	// automatic clear↔storm cadence and boots the world to clear.
	RegisterStorm(ctx, w)
	// Idle guests in a room drift a step or three now and then (LLM-768) —
	// mechanical, no LLM call.
	RegisterRoomDrift(ctx, w)
	// The keeper and hired hands are seen working while a player is in the room
	// (LLM-1208) — mechanical, no LLM call.
	RegisterRoomChores(ctx, w)

	// Single-subscriber engine cascades that drive engine-authored
	// speech / state, no LLM call but a richer-than-substrate role.
	RegisterBusinessowner(ctx, w)
	// After RegisterBusinessowner in reading order because its whole
	// purpose is feeding that greet path (ZBBS-HOME-425); registration
	// order itself is not load-bearing.
	RegisterBusinessArrival(w)
	// Records where a traveler actually calls on his rounds (LLM-379) — same
	// ActorArrived signal, a different concern from the hospitality greet above.
	RegisterVisitorArrival(w)
	RegisterVisitor(ctx, w)

	// LLM-bearing cascades — atmosphere prose, per-pair consolidation,
	// narration pool expansion, per-actor narrative consolidation, and
	// noticeboard authoring. Each fires LLM calls through the supplied
	// client. Order among them is irrelevant; alphabetical for
	// predictable reading.
	RegisterAtmosphere(ctx, w, client)
	RegisterConsolidation(ctx, w, client)
	// Returner episodic-memory fold (LLM-383): the returner-tier analogue of
	// RegisterConsolidation, folding a returning traveler's per-PC fact trail into
	// a summary at visit-end. Separate sweep because its trigger is visit-end /
	// ceiling, not the persistent 24h floor.
	RegisterReturnerConsolidation(ctx, w, client)
	RegisterNarrationExpansion(ctx, w, client)
	// Narrative soul synthesis (LLM-199) calls the memory-api /sim/soul
	// endpoint (resolving the system-owned dream-sim-soul agent), not the
	// generic completion path, so it needs a SoulSynthesizer rather than a
	// plain llm.Client. The production client (memapi) implements it; fail
	// fast at wiring if a client that doesn't is ever passed.
	soul, ok := client.(SoulSynthesizer)
	if !ok {
		panic("cascade: RegisterProductionCascades requires an LLM client implementing SoulSynthesizer (memory-api /sim/soul)")
	}
	RegisterNarrativeConsolidation(ctx, w, soul)
	RegisterNoticeboard(ctx, w, client)
	// The messenger's news from outside (LLM-700): one off-world call per
	// messenger spawn, installed as his carried word.
	RegisterMessengerNews(ctx, w, client)
}
