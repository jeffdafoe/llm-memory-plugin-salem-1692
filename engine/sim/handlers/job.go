package handlers

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// tickJob is one unit of work for the worker pool — the ReactorTickDue
// subscriber builds one per event and enqueues it.
//
// It MUST carry the consumed warrant batch: warrants are cleared from the
// actor at emit time, so the event's snapshot is the only copy that
// survives. rootEventID is the ReactorTickDue event's own ID — it is its
// own causal root (the evaluator emits with no ambient root), and the
// worker passes it to sim.RunTickToolCommand so every tool call the tick
// commits continues that cascade.
//
// The fields are copied off the event by value (warrants is the event's
// already-private slice — see subscriber.go); the job is owned by the
// worker goroutine that dequeues it.
type tickJob struct {
	actorID        sim.ActorID
	attemptID      sim.TickAttemptID
	rootEventID    sim.EventID
	warrants       []sim.WarrantMeta
	warrantedSince time.Time
	dueAt          time.Time
	emittedAt      time.Time

	// dispatchTick is World.TickCounter at the moment this job was enqueued
	// (captured by the subscriber, which runs inline on the world goroutine
	// during the dispatching command's emit). RunTick's preflight checks that
	// the snapshot it builds the prompt from reflects this dispatch (AtTick >
	// dispatchTick): a pre-dispatch view shows TickInFlight=false and would
	// false-classify the tick Stale (LLM-275). The snapshot comes from
	// sim.ClaimTickScope, which runs after the dispatch, so the check always
	// holds in the pipeline (LLM-1230).
	dispatchTick uint64
}
