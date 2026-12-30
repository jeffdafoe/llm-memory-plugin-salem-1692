package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	mathrand "math/rand"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_control.go — the CONTROL half of the umbilical: a small WHITELIST of
// named, world-mutating operator commands. These are the most privileged routes
// in the system, so they carry three protections beyond the read surface:
//
//   1. requireOperator (plugins/administer) — same gate as the read routes.
//   2. A second opt-in: registered only when control is enabled
//      (UMBILICAL_CONTROL_ENABLED), so read-only is the default even with the
//      umbilical on.
//   3. Every invocation is audited (auditUmbilical) BEFORE the command runs, so
//      even a rejected/erroring attempt is recorded with the operator's identity.
//
// There is deliberately NO arbitrary-command path. Each handler issues exactly
// one named sim Command via SendContext. Unlike the /admin/* routes (gated by
// adminCommand → an in-world actor's IsAdmin), the umbilical does NOT resolve an
// in-world actor: operators (work/home/jeff) have no salem actor row, so authz
// is entirely the requireOperator capability check, and the command is issued
// directly as an out-of-world action.

// maxUmbilicalBodyBytes bounds a control request body. These bodies are tiny
// (an actor id, a phase string); the cap is a cheap abuse guard.
const maxUmbilicalBodyBytes = 4 << 10 // 4 KiB

// auditUmbilical records one umbilical control invocation to the engine log —
// the dedicated, OUT-OF-WORLD audit channel. Deliberately NOT sim.ActionLog:
// ActionLog feeds the in-world atmosphere + narrative-consolidation cascades, so
// writing operator actions there would leak debug control into NPC perception
// and violate the umbilical's strictly-additive invariant. A structured log line
// is out-of-band, accountable, and greppable in journald; a durable audit table
// can be added later if the umbilical graduates from a debug tool to a standing
// ops surface.
//
// detail is written as it is, so a caller quotes every request value it puts in
// there (%q): the log is the only record of operator actions.
func auditUmbilical(operator, action, detail string) {
	log.Printf("umbilical AUDIT: operator=%q action=%q %s", operator, action, detail)
}

// decodeUmbilicalBody reads exactly one JSON object of T from r into dst, with
// the body-size cap + strict trailing-content check the admin routes use. Writes
// a 400 and returns false on any malformed input.
func decodeUmbilicalBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeUmbilicalBodyOf(w, r, dst, maxUmbilicalBodyBytes)
}

// decodeUmbilicalBodyOf is decodeUmbilicalBody for a body that may be larger.
func decodeUmbilicalBodyOf(w http.ResponseWriter, r *http.Request, dst any, most int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, most)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

// umbilicalNudgeRequest is the POST /api/village/umbilical/nudge body: which
// actor to force a deliberation tick for, and an optional operator directive to
// inject into that tick.
//
// Message is the optional in-world directive (ZBBS-WORK-329). Empty = today's
// bare forced tick (the actor deliberates with its normal perception, no
// operator content). Non-empty = the forced tick additionally perceives the
// directive as an in-world felt impulse (see sim.AdminDirectiveWarrantReason /
// perception.renderImpulseWarrantLine). The directive is one-shot: it lives only
// for that single warranted tick.
//
// Form picks what the message is (LLM-1398). Empty or "urge" is the felt impulse
// above. "news" tells the villager a fact instead: the message becomes an
// operator_news change notice and the warrant is the bare admin force, so the
// text renders under "## While you were not looking", with no pull line, and
// waits in the notice inbox until a turn that showed it answers
// (sim.NudgeActorWithNews). The news form needs a message.
type umbilicalNudgeRequest struct {
	ActorID string `json:"actor_id"`
	Message string `json:"message,omitempty"`
	Form    string `json:"form,omitempty"`
}

// The forms of a nudge message (umbilicalNudgeRequest.Form).
const (
	nudgeFormUrge = "urge"
	nudgeFormNews = "news"
)

// umbilicalNudgeResponse echoes the target, whether the warrant was RECORDED by
// the stamping funnel (false = declined, e.g. an actor that does not
// deliberate; an accepted append to an already-open cycle reads true), and
// whether an operator directive was attached (so the caller can confirm the
// directive path fired rather than silently falling back to a bare nudge on a
// mistyped field).
//
// stamped=true is not a promise that a tick follows — the emit-time pacing,
// rate and admission gates still apply. It says the warrant was accepted, which
// is the part the nudge controls.
//
// WasAsleep and Woken say what the nudge did to a sleeper (LLM-1354), and
// SleepingUntil is the wake time he had before it. was_asleep=true with
// woken=false is a sleeper the nudge cannot reach: a player, or anyone else the
// funnel declined.
//
// Form is the form the nudge was read as ("urge" or "news"), and News whether
// the news form recorded its notice in the inbox (saved at the next DB
// checkpoint, not at once). Directive stays the urge line only, so a
// news nudge reports directive=false.
type umbilicalNudgeResponse struct {
	ActorID       string     `json:"actor_id"`
	Stamped       bool       `json:"stamped"`
	Directive     bool       `json:"directive"`
	Form          string     `json:"form"`
	News          bool       `json:"news"`
	WasAsleep     bool       `json:"was_asleep"`
	Woken         bool       `json:"woken"`
	SleepingUntil *time.Time `json:"sleeping_until,omitempty"`
}

// handleUmbilicalNudge forces a reactor tick for a named actor by stamping a
// forced warrant (the "gently nudge an NPC to take a turn" primitive). With no
// message it stamps a bare WarrantKindAdmin warrant; with a message it stamps an
// AdminDirectiveWarrantReason (WarrantKindImpulse) so the directive surfaces in
// the forced tick's perception as an in-world felt impulse. Force is set either
// way. A sleeping villager is woken, and the answer says so (sim.NudgeActor).
// A nudge at an actor that does not deliberate (a PC, a decorative NPC) is
// DECLINED, not merely inert — tryStampWarrant's agent-kind gate rejects it and
// no warrant exists afterwards; the response reports stamped=false so the
// operator can tell that from a nudge the funnel accepted. With form "news" the
// message is recorded as a change notice beside a bare admin force instead
// (sim.NudgeActorWithNews). 400 missing actor_id, an unknown form, or a news
// form with no text; 422 when the actor is unknown (the command rejects it);
// 200 with the stamp result.
func (s *Server) handleUmbilicalNudge(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalNudgeRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.ActorID == "" {
		writeError(w, http.StatusBadRequest, "actor_id is required")
		return
	}

	form := req.Form
	if form == "" {
		form = nudgeFormUrge
	}
	if form != nudgeFormUrge && form != nudgeFormNews {
		writeError(w, http.StatusBadRequest, `form must be "urge" or "news"`)
		return
	}

	// Build the command. The news form records the message as a change notice
	// beside a bare admin force. The urge form stamps a bare admin force-tick
	// by default, or a directive-bearing impulse reason when the operator
	// supplied a message.
	detail := fmt.Sprintf("actor=%q wakes_sleeper=true form=%q", req.ActorID, form)
	var cmd sim.Command
	directive := false
	if form == nudgeFormNews {
		// Cleaned and capped here, so a message of only spaces or control
		// characters is a 400 and not a bare nudge.
		news := sim.NewOperatorNewsChange(req.Message)
		if news.Text == "" {
			writeError(w, http.StatusBadRequest, "message is required for the news form")
			return
		}
		detail += fmt.Sprintf(" news=%q", req.Message)
		cmd = sim.NudgeActorWithNews(sim.ActorID(req.ActorID), news, time.Now())
	} else {
		reason := sim.WarrantReason(sim.BasicWarrantReason{K: sim.WarrantKindAdmin})
		directive = req.Message != ""
		if directive {
			reason = sim.AdminDirectiveWarrantReason{Message: req.Message}
			detail += fmt.Sprintf(" directive=%q", req.Message)
		}
		cmd = sim.NudgeActor(sim.ActorID(req.ActorID), reason, time.Now())
	}

	// Audit the attempt up front so a later rejection is still on the record.
	auditUmbilical(user.Username, "nudge", detail)

	res, err := s.world.SendContext(r.Context(), cmd)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	out, ok := res.(sim.NudgeResult)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected nudge result")
		return
	}
	writeJSON(w, umbilicalNudgeResponse{
		ActorID:       req.ActorID,
		Stamped:       out.Stamped,
		Directive:     directive,
		Form:          form,
		News:          out.News,
		WasAsleep:     out.WasAsleep,
		Woken:         out.Woken,
		SleepingUntil: out.SleepingUntil,
	})
}

// umbilicalPhaseRequest is the POST /api/village/umbilical/phase body.
type umbilicalPhaseRequest struct {
	Phase string `json:"phase"` // day | night
}

// umbilicalPhaseResponse reports the applied transition (lighting flips reach
// clients via the world_phase_changed WS broadcast PhaseApplied triggers).
type umbilicalPhaseResponse struct {
	From            string `json:"from"`
	To              string `json:"to"`
	ObjectsAffected int    `json:"objects_affected"`
}

// handleUmbilicalPhase forces the world's day/night phase. The operator-reachable
// counterpart to /admin/phase (which is gated on an in-world admin actor the
// operators don't have). Issues sim.ApplyPhaseTransition directly. 400 invalid
// phase; 422 on a command error; 200 with the transition. Forcing the current
// phase is allowed (idempotent — From == To).
func (s *Server) handleUmbilicalPhase(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalPhaseRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	phase := sim.Phase(req.Phase)
	if phase != sim.PhaseDay && phase != sim.PhaseNight {
		writeError(w, http.StatusBadRequest, `phase must be "day" or "night"`)
		return
	}

	auditUmbilical(user.Username, "phase", fmt.Sprintf("to=%q", req.Phase))

	res, err := s.world.SendContext(r.Context(), sim.ApplyPhaseTransition(phase, true))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	out, ok := res.(sim.PhaseTransitionResult)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected phase result")
		return
	}
	writeJSON(w, umbilicalPhaseResponse{
		From:            string(out.From),
		To:              string(out.To),
		ObjectsAffected: out.ObjectsAffected,
	})
}

// umbilicalWeatherRequest is the POST /api/village/umbilical/weather body.
type umbilicalWeatherRequest struct {
	Weather string `json:"weather"` // storm | clear
}

// umbilicalWeatherResponse reports the forced weather and whether it was a real
// transition (false = it was already that weather; the dedup in
// ApplyWeatherChange suppressed the write + WS frame).
type umbilicalWeatherResponse struct {
	Weather string `json:"weather"`
	Changed bool   `json:"changed"`
}

// handleUmbilicalWeather forces the world weather to storm or clear (LLM-117).
// The operator-reachable trigger for the storm FX, deliberately NOT gated on PC
// presence (unlike the automatic sweep in cascade/storm.go) so a storm can be
// summoned on an empty village for demo/testing. Issues sim.ApplyWeatherChange
// directly — the same command the auto-sweep funnels through — so the storm FX
// reaches clients via the weather_changed WS broadcast. 400 invalid weather; 422
// on a command error; 200 with the applied weather. Forcing the current weather
// is allowed (idempotent — changed=false, no write, no frame).
func (s *Server) handleUmbilicalWeather(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalWeatherRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	weather := strings.TrimSpace(req.Weather)
	if weather != sim.WeatherStorm && weather != sim.WeatherClear {
		writeError(w, http.StatusBadRequest, `weather must be "storm" or "clear"`)
		return
	}

	auditUmbilical(user.Username, "weather", "to="+weather)

	res, err := s.world.SendContext(r.Context(), sim.ApplyWeatherChange(weather, time.Now().UTC()))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	changed, _ := res.(bool)
	writeJSON(w, umbilicalWeatherResponse{Weather: weather, Changed: changed})
}

// umbilicalSnowRequest is the POST /api/village/umbilical/snow body: the snow
// cover in whole units, 0 (none) to sim.SnowCoverMax.
type umbilicalSnowRequest struct {
	Cover *int `json:"cover"`
}

// umbilicalSnowResponse reports the cover set and the tier it shows.
type umbilicalSnowResponse struct {
	Cover    int    `json:"cover"`
	SnowTier string `json:"snow_tier"`
}

// handleUmbilicalSnow sets the snow cover (LLM-850), so the snowy ground, the
// snowy trees and the snow shader can be seen out of winter. The cover then
// builds and melts on its own like any other snow. 400 on a missing or
// out-of-range cover.
func (s *Server) handleUmbilicalSnow(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalSnowRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.Cover == nil || *req.Cover < 0 || *req.Cover > sim.SnowCoverMax {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("cover must be a whole number from 0 to %d", sim.SnowCoverMax))
		return
	}

	auditUmbilical(user.Username, "snow", fmt.Sprintf("cover=%d", *req.Cover))

	res, err := s.world.SendContext(r.Context(), sim.SetSnowCover(*req.Cover, time.Now().UTC()))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	tier, _ := res.(sim.SnowTier)
	writeJSON(w, umbilicalSnowResponse{Cover: *req.Cover, SnowTier: tier.String()})
}

// umbilicalSettleRequest is the POST /api/village/umbilical/settle body: which
// actor to clear the pending warrant cycle for.
type umbilicalSettleRequest struct {
	ActorID string `json:"actor_id"`
}

// umbilicalSettleResponse reports whether the actor had a pending warrant that
// was cleared.
type umbilicalSettleResponse struct {
	ActorID      string `json:"actor_id"`
	WasWarranted bool   `json:"was_warranted"`
}

// handleUmbilicalSettle clears an actor's pending warrant cycle — the reactive
// counterpart to nudge. When an NPC is spiraling (oscillating, double-talking),
// settling it cancels the queued tick so it stops deliberating until a fresh
// signal re-warrants it. Clears WarrantedSince/WarrantDueAt/Warrants only;
// leaves an already-in-flight LLM tick to complete normally (the attempt-id
// machinery handles that). Reversible, mutates no persistent state. 400 missing
// actor_id; 404 unknown actor; 200 ok.
func (s *Server) handleUmbilicalSettle(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalSettleRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.ActorID == "" {
		writeError(w, http.StatusBadRequest, "actor_id is required")
		return
	}

	auditUmbilical(user.Username, "settle", fmt.Sprintf("actor=%q", req.ActorID))

	res, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		a, ok := world.Actors[sim.ActorID(req.ActorID)]
		if !ok {
			return nil, errAgentNotFound
		}
		was := a.WarrantedSince != nil
		a.WarrantedSince = nil
		a.WarrantDueAt = nil
		a.Warrants = nil
		return was, nil
	}})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		if errors.Is(err, errAgentNotFound) {
			writeError(w, http.StatusNotFound, "actor not found")
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	was, _ := res.(bool)
	writeJSON(w, umbilicalSettleResponse{ActorID: req.ActorID, WasWarranted: was})
}

// umbilicalRotateRequest is the POST /api/village/umbilical/rotate body. Tag is
// optional — empty rotates the whole village; a tag scopes the rotation to
// objects carrying it.
type umbilicalRotateRequest struct {
	Tag string `json:"tag,omitempty"`
}

// umbilicalRotateResponse reports the applied rotation (objects flipped + the
// event generation stamp).
type umbilicalRotateResponse struct {
	At              time.Time `json:"at"`
	Gen             uint64    `json:"gen"`
	ObjectsAffected int       `json:"objects_affected"`
}

// handleUmbilicalRotate forces a daily-rotation pass (the operator-reachable
// equivalent of the rotation ticker firing). Constructs the rotation inputs
// out-of-band: a fresh wall-clock Now + a seeded RNG for random_per_object
// picks. Idempotent against a converged world (0 flips). 200 with the result.
func (s *Server) handleUmbilicalRotate(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalRotateRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}

	auditUmbilical(user.Username, "rotate", fmt.Sprintf("tag=%q", req.Tag))

	inputs := sim.RotationTickInputs{
		Now:  time.Now().UTC(),
		Rand: mathrand.New(mathrand.NewSource(time.Now().UnixNano())),
	}
	res, err := s.world.SendContext(r.Context(), sim.ApplyDailyRotation(inputs, sim.RotationScope{Tag: req.Tag}))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	out, ok := res.(sim.RotationResult)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected rotate result")
		return
	}
	writeJSON(w, umbilicalRotateResponse{At: out.At, Gen: out.Gen, ObjectsAffected: out.ObjectsAffected})
}

// umbilicalNeedThresholdRequest is the POST /api/village/umbilical/settings/need-threshold
// body: tune one need's red-line threshold (the boundary that drives the
// need-threshold warrant + the perception distress cue).
type umbilicalNeedThresholdRequest struct {
	Need  string `json:"need"`
	Value int    `json:"value"`
}

// umbilicalNeedThresholdResponse echoes the applied threshold.
type umbilicalNeedThresholdResponse struct {
	Need  string `json:"need"`
	Value int    `json:"value"`
}

// handleUmbilicalNeedThreshold live-tunes one need's red-line threshold in
// WorldSettings. Scoped deliberately tight: only an ALREADY-CONFIGURED need key
// (no inventing phantom needs), value clamped to [0, NeedMax]. WorldSettings is
// load-only (not persisted by SaveWorld), so the change is EPHEMERAL — it
// resets to the env-configured value on restart, and cannot corrupt persistent
// state. The next snapshot republish carries the new threshold to perception +
// the reactor evaluator. 400 unknown need / out-of-range; 200 ok.
func (s *Server) handleUmbilicalNeedThreshold(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalNeedThresholdRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.Need == "" {
		writeError(w, http.StatusBadRequest, "need is required")
		return
	}
	if req.Value < 0 || req.Value > sim.NeedMax {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("value must be in [0, %d]", sim.NeedMax))
		return
	}

	auditUmbilical(user.Username, "settings.need-threshold", fmt.Sprintf("need=%q value=%d", req.Need, req.Value))

	res, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		key := sim.NeedKey(req.Need)
		if _, ok := world.Settings.NeedThresholds[key]; !ok {
			return nil, errUnknownNeed
		}
		world.Settings.NeedThresholds[key] = req.Value
		return nil, nil
	}})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		if errors.Is(err, errUnknownNeed) {
			writeError(w, http.StatusBadRequest, "unknown need (only already-configured needs can be tuned)")
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	_ = res
	writeJSON(w, umbilicalNeedThresholdResponse{Need: req.Need, Value: req.Value})
}

// errUnknownNeed is returned by the need-threshold tune command for a key that
// isn't already configured in WorldSettings.NeedThresholds.
var errUnknownNeed = errors.New("unknown need")

// umbilicalGrantItem is one signed inventory delta on the /grant wire: a positive
// qty gives, a negative qty claws back.
type umbilicalGrantItem struct {
	ItemKind string `json:"item_kind"`
	Qty      int    `json:"qty"`
}

// umbilicalGrantRequest is the POST /api/village/umbilical/grant body: a signed
// give-or-take of coins and/or inventory items to/from ANY actor (PC or NPC) —
// the economic-adjustment lever for remote village management. Coins is a signed
// delta (omitted / 0 = no coin change); Items is a list of signed per-kind
// deltas. At least one of the two must be non-empty (an all-zero grant is a 400 —
// almost certainly an operator mistake).
type umbilicalGrantRequest struct {
	ActorID string               `json:"actor_id"`
	Coins   int                  `json:"coins,omitempty"`
	Items   []umbilicalGrantItem `json:"items,omitempty"`
}

// umbilicalGrantResponse echoes the actor's authoritative post-mutation holdings
// (new coin balance + full inventory, sorted), so the operator sees the applied
// result without a separate read.
type umbilicalGrantResponse struct {
	ActorID string               `json:"actor_id"`
	Coins   int                  `json:"coins"`
	Items   []umbilicalGrantItem `json:"items"`
}

// handleUmbilicalGrant gives or claws back coins + inventory items to/from any
// actor via sim.AdjustActorHoldings — the only holdings path that accepts a PC
// (the editor's SetActorInventory rejects PCs and is whole-set-replace, not an
// additive signed delta; and no coins-adjust command exists otherwise). The
// adjustment is atomic: a single bad row (unknown item, underflow) rejects the
// whole call and applies nothing. 400 missing actor_id / empty grant / duplicate
// item_kind; 404 unknown actor; 422 unknown item_kind / underflow / overflow; 200
// with the post-mutation holdings.
func (s *Server) handleUmbilicalGrant(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalGrantRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.ActorID == "" {
		writeError(w, http.StatusBadRequest, "actor_id is required")
		return
	}
	if req.Coins == 0 && len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "specify a coins delta and/or items to grant")
		return
	}

	deltas := make([]sim.ActorInventoryRow, 0, len(req.Items))
	for _, it := range req.Items {
		deltas = append(deltas, sim.ActorInventoryRow{ItemKind: it.ItemKind, Quantity: it.Qty})
	}

	// Audit the attempt up front so a later rejection is still on the record.
	auditUmbilical(user.Username, "grant", fmt.Sprintf("actor=%q coins=%+d items=%d", req.ActorID, req.Coins, len(req.Items)))

	res, err := s.world.SendContext(r.Context(), sim.AdjustActorHoldings(sim.ActorID(req.ActorID), req.Coins, deltas))
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			return
		case errors.Is(err, sim.ErrActorNotFound):
			writeError(w, http.StatusNotFound, "actor not found")
		case errors.Is(err, sim.ErrInvalidInventory):
			writeError(w, http.StatusBadRequest, "duplicate item_kind in items")
		default:
			// Unknown item kind, underflow, overflow — all client-correctable; the
			// command's error message names the specific failure.
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		}
		return
	}
	out, ok := res.(sim.ActorHoldingsResult)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected grant result")
		return
	}
	items := make([]umbilicalGrantItem, 0, len(out.Rows))
	for _, row := range out.Rows {
		items = append(items, umbilicalGrantItem{ItemKind: row.ItemKind, Qty: row.Quantity})
	}
	writeJSON(w, umbilicalGrantResponse{ActorID: req.ActorID, Coins: out.Coins, Items: items})
}

// umbilicalSetNeedsRequest is the POST /api/village/umbilical/set-needs body.
// Target exactly one of: a single ActorID, or All (every actor). Needs maps need
// keys to ABSOLUTE values in [0, NeedMax] — each listed need is set to that value
// on the target(s), leaving unlisted needs untouched. The lever for staging a
// test: dial hunger/thirst up to drive food/water seeking, set tiredness to 0 so
// rest-loops don't mask it, or zero everything to recover a starved village. An
// OMITTED/empty Needs map means "set every tracked need to 0" — the back-to-0
// shortcut (e.g. {all:true}). Unknown keys / out-of-range values are rejected
// (400), not silently ignored.
type umbilicalSetNeedsRequest struct {
	ActorID string         `json:"actor_id,omitempty"`
	All     bool           `json:"all,omitempty"`
	Needs   map[string]int `json:"needs,omitempty"`
}

// umbilicalSetNeedsResponse reports how many actors were changed and their
// post-change roster rows (so the operator sees the applied result without a
// follow-up /actors read).
type umbilicalSetNeedsResponse struct {
	Set    int                    `json:"set"`
	Actors []UmbilicalActorRowDTO `json:"actors"`
}

// handleUmbilicalSetNeeds sets an actor's needs to ABSOLUTE values. The body
// targets either one actor_id or all:true; the two are mutually exclusive (a body
// with both is a 400, so an operator who means "this one" can't silently change
// the whole village). Unlike v1's NPC-only editor guard, this deliberately applies
// to ANY actor (PC or NPC), mirroring the /grant route's any-actor philosophy — a
// PC's HUD just re-reads the new values on its next /pc/me poll.
//
// `needs` maps need keys to absolute values in [0, NeedMax]; each listed need is
// set to that value on the target(s), leaving unlisted needs untouched. An
// omitted/empty `needs` sets EVERY tracked need to 0 — the back-to-0 / mass-reset
// shortcut (and, since 0 drains need-warrant pressure, it also settles need-driven
// deliberation churn). Setting tiredness to 0 (explicitly, or via the zero-all
// shortcut) also clears any active rest window so the actor isn't left parked (see
// setActorNeeds). 400 missing/conflicting target / unknown need / out-of-range
// value; 404 unknown actor; 200 with the post-change rows.
func (s *Server) handleUmbilicalSetNeeds(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalSetNeedsRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.All && req.ActorID != "" {
		writeError(w, http.StatusBadRequest, "specify either actor_id or all:true, not both")
		return
	}
	if !req.All && req.ActorID == "" {
		writeError(w, http.StatusBadRequest, "specify actor_id or all:true")
		return
	}
	// Validate + convert the need values up front (handler-side — the canonical
	// registry doesn't need the world goroutine). An unknown key or out-of-range
	// value is a 400 here so a typo can't silently misfire. An empty/omitted map
	// returns zeroAll=true ("set every need to 0").
	values, zeroAll, err := validateNeedValues(req.Needs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	target := fmt.Sprintf("actor=%q", req.ActorID)
	if req.All {
		target = "all"
	}
	if zeroAll {
		target += " needs=ALL:0"
	} else {
		// Audit the validated/canonical key:value pairs (sorted for a stable
		// trail) so the record reflects exactly what ran.
		parts := make([]string, 0, len(values))
		for k, v := range values {
			parts = append(parts, fmt.Sprintf("%s:%d", k, v))
		}
		sort.Strings(parts)
		target += " needs=" + strings.Join(parts, ",")
	}
	// Audit the attempt up front so a later rejection is still on the record.
	auditUmbilical(user.Username, "set-needs", target)

	res, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		now := time.Now().UTC()
		out := umbilicalSetNeedsResponse{Actors: []UmbilicalActorRowDTO{}}
		if req.All {
			for _, a := range world.Actors {
				setActorNeeds(world, a, values, zeroAll)
				out.Actors = append(out.Actors, actorRowDTO(world, a, now))
			}
		} else {
			a, ok := world.Actors[sim.ActorID(req.ActorID)]
			if !ok {
				return nil, errAgentNotFound
			}
			setActorNeeds(world, a, values, zeroAll)
			out.Actors = append(out.Actors, actorRowDTO(world, a, now))
		}
		out.Set = len(out.Actors)
		sort.Slice(out.Actors, func(i, j int) bool { return out.Actors[i].ID < out.Actors[j].ID })
		return out, nil
	}})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		if errors.Is(err, errAgentNotFound) {
			writeError(w, http.StatusNotFound, "actor not found")
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	out, ok := res.(umbilicalSetNeedsResponse)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected set-needs result")
		return
	}
	writeJSON(w, out)
}

// needKeyTiredness is the canonical tiredness need key. Setting tiredness to 0 is
// special: it also clears the actor's rest windows (see setActorNeeds).
const needKeyTiredness = sim.NeedKey("tiredness")

// setActorNeeds applies absolute need values to the actor. When zeroAll is true
// (the operator sent no needs map) every tracked need is set to 0; otherwise each
// key in values that the actor actually tracks is set to that value, leaving
// unlisted needs untouched. A nil/empty Needs map means the actor tracks no needs,
// so the writes are a no-op for it.
//
// Setting tiredness to 0 ALSO ends any active rest (BreakUntil / SleepingUntil):
// those windows are tiredness-recovery state, so at 0 tiredness the actor has no
// reason to stay parked. Without this, an actor mid-break stays `resting` despite
// the change (the live Elizabeth Ellis case — pinned on a break_until the old
// reset couldn't touch), which would defeat a food/water-seeking test. The reset
// routes through sim.ClearRestForReset, which for an agent NPC ends the rest
// PROPERLY (macro-state → idle, occupancy refresh) rather than nil-ing the window
// alone — leaving the StateResting enum behind would strand the actor as a
// reactor-shelved orphan (ZBBS-HOME-410). A non-zero tiredness leaves rest alone.
// Must run on the world goroutine (it mutates the live *Actor).
func setActorNeeds(world *sim.World, a *sim.Actor, values map[sim.NeedKey]int, zeroAll bool) {
	clearRest := false
	if zeroAll {
		for k := range a.Needs {
			a.Needs[k] = 0
			if k == needKeyTiredness {
				clearRest = true
			}
		}
	} else {
		for k, v := range values {
			if _, ok := a.Needs[k]; ok {
				a.Needs[k] = v
			}
			if k == needKeyTiredness && v == 0 {
				clearRest = true
			}
		}
	}
	if clearRest {
		// End any active rest PROPERLY (ZBBS-HOME-410): reset the macro-state and
		// refresh occupancy, not just nil the window. Nil-ing the window alone
		// stranded an agent NPC in StateResting / StateSleeping with no window —
		// invisible to the expiry sweeps and shelved by the reactor rest gate
		// forever (the live Ezekiel Crane / Prudence Ward stuck-stall case).
		sim.ClearRestForReset(world, a)
	}
}

// umbilicalSetPositionRequest is the POST /api/village/umbilical/set-position
// body: which actor to teleport and the target TILE coordinates (the same
// tiles that /actors and /agent report as tile_x/tile_y —
// NOT world pixels). X and Y are pointers so an omitted coordinate is a 400
// rather than silently teleporting to 0.
type umbilicalSetPositionRequest struct {
	ActorID string `json:"actor_id"`
	X       *int   `json:"x"`
	Y       *int   `json:"y"`
}

// umbilicalSetPositionResponse reports the applied teleport: where the actor
// came from, where it landed, the post-teleport inside-structure attribution,
// and which transient state the displacement cleaned up (a cancelled walk, a
// huddle it was removed from).
type umbilicalSetPositionResponse struct {
	ActorID           string `json:"actor_id"`
	FromX             int    `json:"from_x"`
	FromY             int    `json:"from_y"`
	X                 int    `json:"x"`
	Y                 int    `json:"y"`
	InsideStructureID string `json:"inside_structure_id,omitempty"`
	MoveCancelled     bool   `json:"move_cancelled"`
	LeftHuddleID      string `json:"left_huddle_id,omitempty"`
}

// handleUmbilicalSetPosition teleports an actor to a walkable tile — the
// recovery lever for stranded/limbo actors (parked on a structure footprint,
// marooned in a huddle) that previously needed an engine restart or a
// checkpoint-footgunned direct DB write. Routed through sim.SetActorPosition
// so MoveIntent, inside-structure attribution, and huddle membership move
// with the position. Unwalkable / out-of-bounds targets are refused (422) —
// a naive teleport onto a footprint would recreate the exact pathology this
// route exists to fix. 400 missing actor_id/x/y; 404 unknown actor; 200 with
// the applied teleport.
func (s *Server) handleUmbilicalSetPosition(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalSetPositionRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.ActorID == "" {
		writeError(w, http.StatusBadRequest, "actor_id is required")
		return
	}
	if req.X == nil || req.Y == nil {
		writeError(w, http.StatusBadRequest, "x and y tile coordinates are required")
		return
	}

	// Audit the attempt up front so a later rejection is still on the record.
	auditUmbilical(user.Username, "set-position", fmt.Sprintf("actor=%q to=(%d,%d)", req.ActorID, *req.X, *req.Y))

	res, err := s.world.SendContext(r.Context(), sim.SetActorPosition(
		sim.ActorID(req.ActorID), sim.Position{X: *req.X, Y: *req.Y}, time.Now()))
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			return
		case errors.Is(err, sim.ErrActorNotFound):
			writeError(w, http.StatusNotFound, "actor not found")
		case errors.Is(err, sim.ErrTileNotWalkable):
			// Client-correctable: the error message names the refused tile.
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			// Anything else is an internal command failure (e.g. walk-grid
			// construction), not a correctable request — don't leak the
			// internal error text to the wire.
			log.Printf("umbilical set-position: actor=%q to=(%d,%d): %v", req.ActorID, *req.X, *req.Y, err)
			writeError(w, http.StatusInternalServerError, "set-position failed")
		}
		return
	}
	out, ok := res.(sim.SetActorPositionResult)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected set-position result")
		return
	}
	writeJSON(w, umbilicalSetPositionResponse{
		ActorID:           string(out.ActorID),
		FromX:             out.From.X,
		FromY:             out.From.Y,
		X:                 out.To.X,
		Y:                 out.To.Y,
		InsideStructureID: string(out.InsideStructureID),
		MoveCancelled:     out.MoveCancelled,
		LeftHuddleID:      string(out.LeftHuddleID),
	})
}

// umbilicalRouteRequest is the POST /api/village/umbilical/route body: which
// route to force NOW. Attr is the carrier attribute
// (town_crier | washerwoman | constable). Start picks the washerwoman's direction
// (true = take washing out, false = bring it in); ignored for the crier and the
// constable.
type umbilicalRouteRequest struct {
	Attr  string `json:"attr"`
	Start bool   `json:"start,omitempty"`
}

// umbilicalRouteResponse reports the dispatched route: the carrier actor and how
// many stops the route built (0 = nothing reachable — itself the diagnostic
// shape that says the route fired but had no walkable destinations).
type umbilicalRouteResponse struct {
	Attr     string `json:"attr"`
	NPCID    string `json:"npc_id"`
	Stops    int    `json:"stops"`
	Replaced bool   `json:"replaced"`
}

// handleUmbilicalRoute forces a schedule-driven NPC route (town crier /
// washerwoman) to dispatch immediately, bypassing the 9am/6pm schedule-window
// gate the route ticker normally honors. It exists to reproduce a crier tour on
// demand — instead of waiting for a boundary or restarting the engine — so the
// "crier did nothing / the boards didn't update" symptom can be observed live.
// The forced dispatch does NOT consume the real schedule boundary (the cascade
// forcer skips the stamp), so it can't suppress the next legitimate tour.
//
// The cascade-owned forcer is injected (SetRouteForcer) so httpapi stays free of
// the cascade import. 400 unknown attr; 503 when the forcer is not wired on this
// deploy; 422 on a command error (e.g. no actor carries the attribute); 200 with
// the dispatched route's stop count.
func (s *Server) handleUmbilicalRoute(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req umbilicalRouteRequest
	if !decodeUmbilicalBody(w, r, &req) {
		return
	}
	if req.Attr != sim.AttrTownCrier && req.Attr != sim.AttrWasherwoman && req.Attr != sim.AttrConstable {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("attr must be %q, %q or %q", sim.AttrTownCrier, sim.AttrWasherwoman, sim.AttrConstable))
		return
	}
	if s.routeForcer == nil {
		writeError(w, http.StatusServiceUnavailable, "route forcing is not wired on this deploy")
		return
	}

	// Audit the attempt up front so a later rejection is still on the record.
	auditUmbilical(user.Username, "route", fmt.Sprintf("attr=%q start=%v", req.Attr, req.Start))

	res, err := s.world.SendContext(r.Context(), s.routeForcer(req.Attr, req.Start))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	out, ok := res.(sim.StartNPCRouteResult)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected route result")
		return
	}
	writeJSON(w, umbilicalRouteResponse{
		Attr:     req.Attr,
		NPCID:    string(out.NPCID),
		Stops:    out.Stops,
		Replaced: out.Replaced,
	})
}

// validateNeedValues converts the request need map to canonical NeedKeys with
// range-checked values: each key must be in the canonical needs registry
// (sim.FindNeed) and each value in [0, NeedMax], else a 400-worthy error. An
// empty/omitted map returns zeroAll=true (set every need to 0) with a nil values
// map, which setActorNeeds reads as the whole-actor zero.
func validateNeedValues(needs map[string]int) (map[sim.NeedKey]int, bool, error) {
	if len(needs) == 0 {
		return nil, true, nil
	}
	values := make(map[sim.NeedKey]int, len(needs))
	for name, v := range needs {
		key := sim.NeedKey(name)
		if _, ok := sim.FindNeed(key); !ok {
			return nil, false, fmt.Errorf("unknown need %q", name)
		}
		if v < 0 || v > sim.NeedMax {
			return nil, false, fmt.Errorf("need %q value %d out of range [0, %d]", name, v, sim.NeedMax)
		}
		values[key] = v
	}
	return values, false, nil
}
