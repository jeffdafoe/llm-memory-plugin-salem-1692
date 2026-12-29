package handlers

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// worker is one pool goroutine. It drains the job channel until the
// context is cancelled. The channel is never closed (see TickWorkerPool),
// so ctx cancellation is the sole exit — which keeps the subscriber's
// enqueue free of any send-on-closed hazard.
func (p *TickWorkerPool) worker(ctx context.Context) {
	defer p.wg.Done()
	playerRun := 0
	for {
		job, lane, ok := p.nextJob(ctx, playerRun >= maxPlayerRun)
		if !ok {
			return
		}
		if lane == sim.TickLanePlayer {
			playerRun++
		} else {
			playerRun = 0
		}
		// select picks a ready case at random — after Stop, with both
		// ctx.Done() and a buffered job ready, it may land on the job. Stop
		// drops buffered jobs, so re-check cancellation before starting
		// one rather than handing an already-cancelled ctx to the runner.
		select {
		case <-ctx.Done():
			return
		default:
		}
		p.runJob(ctx, job)
	}
}

// guestWorker runs the turns of the guests (LLM-1549), like worker.
func (p *TickWorkerPool) guestWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-p.guestJobs:
			if ctx.Err() != nil {
				return
			}
			p.runJob(ctx, job)
		}
	}
}

// maxPlayerRun bounds the player lane's precedence (LLM-723): after this many
// player turns in a row, a waiting village turn runs next. One player line
// wakes every NPC in the room, all in the player lane, so unbounded
// precedence would hold village turns back for as long as a player keeps
// talking in a crowded room.
const maxPlayerRun = 3

// nextJob blocks for the next job and reports its lane; ok is false when ctx
// is cancelled first. A ready player job is taken before a ready village job
// — a single select over both queues would pick between them at random —
// unless villageFirst, when a ready village job goes first.
func (p *TickWorkerPool) nextJob(ctx context.Context, villageFirst bool) (tickJob, sim.TickLane, bool) {
	if villageFirst {
		select {
		case job := <-p.jobs:
			return job, sim.TickLaneVillage, true
		default:
		}
	}
	select {
	case job := <-p.playerJobs:
		return job, sim.TickLanePlayer, true
	default:
	}
	select {
	case <-ctx.Done():
		return tickJob{}, sim.TickLaneVillage, false
	case job := <-p.playerJobs:
		return job, sim.TickLanePlayer, true
	case job := <-p.jobs:
		return job, sim.TickLaneVillage, true
	}
}

// runJob executes one tick job: emit `started` telemetry, delegate the
// turn to the runner (off the world goroutine), report completion via
// sim.CompleteReactorTick, then emit the terminal telemetry record.
//
// In PR 3b the runner is a stub returning TickStatusUnknown, so this
// exercises the lifecycle without a real perception/LLM turn. PR 3c/3d
// swap in the real runner; runJob itself does not change.
func (p *TickWorkerPool) runJob(ctx context.Context, job tickJob) {
	p.writeTelemetry(job, telemetryStarted, startedDetail(job))

	result := p.runner.RunTick(ctx, p.world, job)

	val, err := p.world.SendContext(ctx, sim.CompleteReactorTick(
		job.actorID, job.attemptID, result, time.Now()))
	if err != nil {
		// The completion never landed — the world goroutine is gone
		// (shutdown) or ctx was cancelled. There is nothing to carry
		// forward to; the world is being discarded or checkpointed.
		p.writeTelemetry(job, telemetryFailed, map[string]string{
			"stage": "complete_send",
			"error": err.Error(),
		})
		return
	}

	// A stale completion means the attempt was superseded before it
	// landed — CompleteReactorTick's policy did not run. Informational:
	// the superseding attempt now owns the actor. Carry the harness
	// diagnostics too — the harness may have observed its own stale-at-tool
	// or other interesting state before the completion landed.
	if res, ok := val.(sim.CompleteReactorTickResult); ok && res.Stale {
		p.writeTelemetry(job, telemetryStale, harnessResultDetail(result))
		return
	}

	kind := telemetryCompleted
	if isFailureStatus(result.TerminalStatus) {
		kind = telemetryFailed
	}
	detail := harnessResultDetail(result)
	if res, ok := val.(sim.CompleteReactorTickResult); ok {
		if len(res.Retried) > 0 {
			detail["retried_kinds"] = warrantKinds(res.Retried)
		}
		if len(res.Lost) > 0 {
			detail["lost_kinds"] = warrantKinds(res.Lost)
		}
	}
	p.writeTelemetry(job, kind, detail)
}

// startedDetail builds the redacted Detail for a tick's "started" telemetry
// record from the consumed warrant batch on job. It records warrant_kinds —
// the comma-joined, deduped kinds that drove this dispatch — so a later
// stale/before_render completion (which carries no warrant info of its own)
// can be joined to its started record by attempt_id to identify the producer
// that re-warranted the actor. Warrant kinds are registry enum labels (like
// tool names), not model text, so they satisfy the redacted-Detail contract.
// Returns nil for an empty batch to keep records sparse.
func startedDetail(job tickJob) map[string]string {
	if len(job.warrants) == 0 {
		return nil
	}
	return map[string]string{"warrant_kinds": warrantKinds(job.warrants)}
}

// warrantKinds is the comma-joined, deduped list of the kinds in a batch.
func warrantKinds(batch []sim.WarrantMeta) string {
	kinds := make([]string, 0, len(batch))
	seen := make(map[sim.WarrantKind]bool, len(batch))
	for _, m := range batch {
		k := m.Kind()
		if seen[k] {
			continue
		}
		seen[k] = true
		kinds = append(kinds, string(k))
	}
	return strings.Join(kinds, ",")
}

// harnessResultDetail flattens the PR 3d harness's diagnostic fields on
// the TickResult into the redacted Detail map the telemetry sink stores.
// Tool names are joined with commas; integer/duration values stringified.
// Empty / zero-valued fields are omitted to keep records sparse.
//
// Per the Detail-must-be-redacted contract: no raw prompts, LLM
// responses, tool arguments carrying private text, or memory payloads.
// Tool NAMES are fine — they come from the registry, not from the model.
func harnessResultDetail(result sim.TickResult) map[string]string {
	d := map[string]string{
		"terminal_status": terminalStatusName(result.TerminalStatus),
	}
	if result.StaleStage != sim.StaleStageNone {
		d["stale_stage"] = result.StaleStage.String()
	}
	if result.BudgetHit {
		d["budget_hit"] = "true"
	}
	if result.LLMErrorClass != "" {
		d["llm_error_class"] = result.LLMErrorClass
	}
	if result.IterationCount > 0 {
		d["iteration_count"] = strconv.Itoa(result.IterationCount)
	}
	if result.Duration > 0 {
		d["duration_ms"] = strconv.FormatInt(result.Duration.Milliseconds(), 10)
	}
	// LLM-275: how long preflight waited for the published snapshot to catch
	// up to the dispatch. On a stale_stage=snapshot_lag record this sits at
	// the wait ceiling and flags that the world goroutine's lag exceeds it.
	if result.PreflightWait > 0 {
		d["preflight_wait_ms"] = strconv.FormatInt(result.PreflightWait.Milliseconds(), 10)
	}
	if len(result.ToolsRequested) > 0 {
		d["tools_requested"] = strings.Join(result.ToolsRequested, ",")
	}
	if len(result.ToolsSucceeded) > 0 {
		d["tools_succeeded"] = strings.Join(result.ToolsSucceeded, ",")
	}
	if len(result.ToolsFailedRejected) > 0 {
		d["tools_failed_rejected"] = strings.Join(result.ToolsFailedRejected, ",")
	}
	return d
}

// isFailureStatus reports whether a terminal status represents a tick that
// did not complete cleanly. TickStatusUnknown — the PR 3b stub runner's
// result — is NOT a failure: it is a valid minimal completion.
func isFailureStatus(s sim.TickTerminalStatus) bool {
	switch s {
	case sim.TickStatusFailedBeforeRender,
		sim.TickStatusFailedAfterRender,
		sim.TickStatusShutdown:
		return true
	default:
		return false
	}
}
