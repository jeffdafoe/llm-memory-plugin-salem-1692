package sim

import (
	"context"
	"log"
	"math/rand"
	"sort"
	"strings"
	"time"
)

// recurring_visitor.go — the returning-traveler tier (LLM-372).
//
// A transient visitor (engine/sim/visitor.go) who actually deals with a player
// during a visit is PROMOTED to a durable RecurringVisitor: a stable persona
// (name / archetype / origin / disposition) plus per-PC familiarity plus a
// next_return_at. The engine brings that same persona back across the seasons and
// injects the continuity as engine-authored prose in the traveler's perception
// preface ("you've passed through Salem before; you know Sarah Hale here"). The
// returner stays on the shared, stateless salem-visitor VA — it is NOT promoted
// to a stateful zbbs-<name> agent with its own soul/dreams. All continuity lives
// engine-side in these structs (persisted in the recurring_visitor tables) and is
// rendered per call.
//
// Scope (Tier 1): returners + coarse per-pair familiarity (met-before + recency).
// The staged romance arc (acquaintance→…→committed) is a deferred follow-up — its
// hard part (what advances a stage) is unvalidated in play.
//
// Lifecycle:
//   - PROMOTION (earned) — handleVisitorReturnerMeet, an ActorMet subscriber:
//     when a visitor shares a scene (huddle) with a KindPC, the traveler is
//     promoted (a recurring_visitor row is created, VisitorState.RecurringID is
//     set) and the (returner, PC) familiarity is recorded/bumped. Recording at
//     meet-time durably captures the bond immediately; the promoted SET is the
//     same as "decided at departure" — the bar is "met a PC" either way.
//   - RETURN SCHEDULING — scheduleReturnerDeparture, from dispatchVisitorCleanup:
//     when a promoted traveler leaves, set next_return_at a configurable interval
//     out (wall-clock, matching the visitor ExpiresAt clock) and stamp last_seen.
//   - RETURN SPAWN — dispatchVisitorSpawn consults pickDueReturner (the in-memory
//     set loaded at boot) for a due returner before rolling a fresh stranger; no
//     per-tick DB read, no new timer (GUIDELINES: the durable store is loaded once
//     and mutated in memory, re-persisted each checkpoint).
//
// One row per name (LLM-686): a visitor name is one fixed man (visitor_persona.go),
// so the row is keyed in practice by Name (unique index on recurring_visitor.name).
// Promotion reuses a name's existing row, and a fresh spawn of a name with a row
// links to it. Only a passer-through name is scheduled back — a merchant name (a
// table persona of a merchant class) returns whenever his class spawns, bound to a
// real errand, so his row carries LastSeenAt but no NextReturnAt.
//
// Persistence: durable, NON-swept (these rows outlive the visit) — a plain
// upsert, not the visitor/labor_contract generation-marker sweep. Loaded into World.RecurringVisitors at boot, cloned into the checkpoint
// snapshot, upserted each checkpoint by RecurringVisitorsRepo.SaveSnapshot.

// Return-interval defaults (wall-clock days). A promoted traveler is scheduled
// back a uniform-random number of days in [min, max] after departure — long
// enough that the absence reads as "across the seasons," the pacing a slow-burn
// arc needs. Overridable via WorldSettings.VisitorReturnMinDays / MaxDays
// (settings keys visitor_return_min_days / visitor_return_max_days) so a live run
// can tune the rhythm and a test can force a near-immediate return.
const (
	DefaultVisitorReturnMinDays = 14
	DefaultVisitorReturnMaxDays = 45
)

// RecurringVisitorID is the stable rvis-<8hex> identity of a returner row: one
// row per name. A persona name also has one fixed actor id (LLM-1114); a name
// outside the persona table gets a fresh vstr-<8hex> actor id at each visit,
// and this id is what threads those visits together.
type RecurringVisitorID string

// RecurringVisitor is the durable identity of a memorable returner. Persona slots
// are reused verbatim on every return; VisitCount / LastSeenAt / NextReturnAt
// evolve across visits. Acquaintances is the per-PC familiarity map.
type RecurringVisitor struct {
	ID          RecurringVisitorID
	Name        string // bare persona name ("Elias Drum"), sans the " the <archetype>" suffix
	Archetype   string
	Origin      string
	Disposition string
	VisitCount  int
	FirstSeenAt time.Time
	LastSeenAt  time.Time
	// NextReturnAt is the wall-clock moment this returner is due back, or the zero
	// value while they are in-village (or not yet scheduled). Set at departure,
	// cleared when the return spawn consumes it.
	NextReturnAt  time.Time
	Acquaintances map[ActorID]*RecurringAcquaintance
}

// RecurringAcquaintance is the bond a returner remembers toward one PC.
// PCDisplayName is denormalized so perception renders without a join back to the
// actor aggregate.
//
// Episodic memory (LLM-383) extends the coarse Tier-1 familiarity (met-before +
// recency) with what the returner actually remembers of prior visits with this PC.
// It reuses the persistent-NPC continuity machinery (SalientFact + consolidation)
// on the returner tier, which is firewalled out of the actor aggregate:
//   - SalientFacts is the append-only {at, kind, text} trail captured DURING a
//     visit on returner<->PC speech/trade beats (recordReturnerSalientFact), keyed
//     strictly to the pair so a co-present third party can't leak in. FIFO-capped
//     at MaxReturnerSalientFacts; per-fact Text is rune-truncated via NewSalientFact.
//   - SummaryText is the LLM-folded distilled impression, rewritten at visit-end
//     (or a mid-visit ceiling backstop) from the trail. Between visits the trail is
//     pruned to ~empty and only this summary carries the returner's memory forward.
//   - LastConsolidatedAt is stamped at each fold; nil until the first.
type RecurringAcquaintance struct {
	PCActorID          ActorID
	PCDisplayName      string
	FirstMetAt         time.Time
	LastMetAt          time.Time
	SalientFacts       []SalientFact
	SummaryText        string
	LastConsolidatedAt *time.Time
	// What the guest of the store room told this player at the tray (store_guest.go,
	// LLM-1702): how many of his tales, and that there are no more.
	TalesTold int
	AllTold   bool
}

// Returner episodic-memory bounds (LLM-383). These are DELIBERATELY smaller than
// the persistent-NPC MaxSalientFactsPerRelationship (200) because a returner's
// trail spans a single VISIT (hours), not a full day across many co-present pairs:
// facts accrue during a visit and are folded to SummaryText + pruned at visit-end.
//   - MaxReturnerSalientFacts caps the per-pair trail with FIFO eviction during a
//     visit — the last-resort guard for a pathologically chatty single visit; the
//     DB CHECK backstop (<= 200) sits well above it.
//   - ReturnerConsolidationCeiling triggers a mid-visit fold if one visit's trail
//     out-runs it before departure, so a marathon session still stays bounded.
const (
	MaxReturnerSalientFacts      = 60
	ReturnerConsolidationCeiling = 40
)

// cloneRecurringVisitor deep-copies a RecurringVisitor (including its
// Acquaintances map + the pointed-to entries) so the checkpoint snapshot and the
// mem repo never alias live world state across a goroutine boundary.
func cloneRecurringVisitor(src *RecurringVisitor) *RecurringVisitor {
	if src == nil {
		return nil
	}
	cp := *src
	if src.Acquaintances != nil {
		cp.Acquaintances = make(map[ActorID]*RecurringAcquaintance, len(src.Acquaintances))
		for id, acq := range src.Acquaintances {
			if acq == nil {
				continue
			}
			a := *acq
			// Deep-copy the episodic-memory slice + time pointer (LLM-383) so a
			// snapshot/mem-repo consumer never aliases live world state — same
			// posture as cloneRelationships.
			if acq.SalientFacts != nil {
				a.SalientFacts = append([]SalientFact(nil), acq.SalientFacts...)
			}
			if acq.LastConsolidatedAt != nil {
				t := *acq.LastConsolidatedAt
				a.LastConsolidatedAt = &t
			}
			cp.Acquaintances[id] = &a
		}
	}
	return &cp
}

// newRecurringVisitorID mints a fresh rvis-<8hex> id. Prefix "rvis-" so the
// durable returner identity is visually distinct from a per-visit vstr- actor id
// in admin reads. crypto/rand via randomHex, same as newVisitorActorID.
//
// randomHex takes a BYTE count (2 hex chars/byte), so 4 bytes = 8 hex chars —
// matching recurring_visitor.id's CHECK (^rvis-[0-9a-f]{8}$). randomHex(8) minted
// 16 hex and violated it, so no returner ever persisted (LLM-379).
func newRecurringVisitorID() RecurringVisitorID {
	return RecurringVisitorID("rvis-" + randomHex(4))
}

// personaNameFromDisplayName recovers the bare persona name from a visitor's
// composed DisplayName ("Elias Drum the peddler", or "... (1234)" when
// disambiguated) by cutting at the LAST " the " — dispatchVisitorSpawn appends the
// archetype suffix last, so trimming the final marker keeps a persona name that
// itself contains " the " intact. Mirrors perception.travelerPersonaName; kept
// engine-side so promotion can store the bare name without importing perception.
func personaNameFromDisplayName(displayName string) string {
	if i := strings.LastIndex(displayName, " the "); i >= 0 {
		return displayName[:i]
	}
	return displayName
}

// handleVisitorReturnerMeet is the ActorMet subscriber that promotes a visitor to
// a returner the first time they share a scene with a player, and records/bumps
// the per-PC familiarity on every such meeting. Runs on the world goroutine
// during emit (same as handleAcquaintance), so direct *World mutation is
// race-free. Non-ActorMet events, and meetings that aren't visitor↔PC, fall
// through untouched.
func handleVisitorReturnerMeet(w *World, evt Event) {
	met, ok := evt.(*ActorMet)
	if !ok {
		return
	}
	a, aok := w.Actors[met.A]
	b, bok := w.Actors[met.B]
	if !aok || !bok {
		return
	}
	visitor, pc := pairVisitorAndPC(a, b)
	if visitor == nil || pc == nil {
		return // not a traveler↔player meeting
	}
	rv := w.promoteVisitorIfNeeded(visitor, met.At)
	if rv == nil {
		return
	}
	recordReturnerAcquaintance(rv, pc, met.At)
}

// pairVisitorAndPC returns (visitor, pc) when exactly one of the pair is a
// transient traveler and the other is a player, else (nil, nil). A visitor↔NPC or
// visitor↔visitor meeting is not a promotion trigger — the returner arc is
// player-facing (Tier 1).
func pairVisitorAndPC(a, b *Actor) (visitor *Actor, pc *Actor) {
	switch {
	case a.VisitorState != nil && b.Kind == KindPC:
		return a, b
	case b.VisitorState != nil && a.Kind == KindPC:
		return b, a
	default:
		return nil, nil
	}
}

// promoteVisitorIfNeeded returns the RecurringVisitor backing this traveler,
// creating one (and linking it via VisitorState.RecurringID) on the first PC
// meeting. Returns the existing row for an already-promoted returner. Returns nil
// only on the defensive can't-happen path where RecurringID is set but its row is
// missing (a crash between meet and the checkpoint that would have persisted both
// — the link and the row write in the same Tx, so a consistent load never splits
// them; treat as un-promotable this tick rather than minting a duplicate).
func (w *World) promoteVisitorIfNeeded(visitor *Actor, at time.Time) *RecurringVisitor {
	vs := visitor.VisitorState
	if vs == nil {
		return nil
	}
	if vs.RecurringID != "" {
		rv := w.RecurringVisitors[RecurringVisitorID(vs.RecurringID)]
		if rv == nil {
			log.Printf("sim/recurring: visitor %s has RecurringID %q with no recurring_visitor row — skipping meet", visitor.ID, vs.RecurringID)
		}
		return rv
	}
	if w.RecurringVisitors == nil {
		w.RecurringVisitors = make(map[RecurringVisitorID]*RecurringVisitor)
	}
	// One row per name (LLM-686). Spawn links a name's row up front, so reaching here
	// with a row for the name means the visitor spawned before that link existed (an
	// in-flight visitor across the deploy). Link it now rather than mint a second row,
	// and count this visit — it never passed through the spawn-time link that would have.
	name := personaNameFromDisplayName(visitor.DisplayName)
	if rv := w.recurringVisitorByName(name); rv != nil {
		vs.RecurringID = string(rv.ID)
		rv.beginReturnerVisit()
		log.Printf("sim/recurring: linked visitor %s to existing returner %s (%s)", visitor.ID, rv.ID, rv.Name)
		return rv
	}
	id := newRecurringVisitorID()
	for _, exists := w.RecurringVisitors[id]; exists; _, exists = w.RecurringVisitors[id] {
		id = newRecurringVisitorID()
	}
	rv := &RecurringVisitor{
		ID:            id,
		Name:          name,
		Archetype:     vs.Archetype,
		Origin:        vs.Origin,
		Disposition:   vs.Disposition,
		VisitCount:    1,
		FirstSeenAt:   at,
		LastSeenAt:    at,
		Acquaintances: make(map[ActorID]*RecurringAcquaintance),
	}
	w.RecurringVisitors[id] = rv
	vs.RecurringID = string(id)
	log.Printf("sim/recurring: promoted visitor %s to returner %s (%s the %s from %s)",
		visitor.ID, id, rv.Name, rv.Archetype, rv.Origin)
	return rv
}

// recordReturnerAcquaintance inserts or refreshes the returner's familiarity with
// one PC: FirstMetAt is set once (first-met semantics, mirroring acquaintance.go);
// LastMetAt and the denormalized display name refresh on every meeting.
func recordReturnerAcquaintance(rv *RecurringVisitor, pc *Actor, at time.Time) {
	if rv.Acquaintances == nil {
		rv.Acquaintances = make(map[ActorID]*RecurringAcquaintance)
	}
	if acq, ok := rv.Acquaintances[pc.ID]; ok {
		acq.LastMetAt = at
		if pc.DisplayName != "" {
			acq.PCDisplayName = pc.DisplayName
		}
		return
	}
	rv.Acquaintances[pc.ID] = &RecurringAcquaintance{
		PCActorID:     pc.ID,
		PCDisplayName: pc.DisplayName,
		FirstMetAt:    at,
		LastMetAt:     at,
	}
}

// recordReturnerSalientFact appends one episodic-memory fact to a returner's
// per-PC acquaintance (LLM-383). Called from RecordInteraction for a returner→PC
// beat, on the world goroutine — so direct mutation of the returner set is
// race-free. This is how a returner remembers a prior visit despite being
// firewalled out of the actor aggregate that holds actor_relationship.SalientFacts.
//
// Self-talk exclusion: a bare InteractionSpoke is the returner's OWN utterance.
// Folding the returner's patter into its memory OF the PC is exactly the
// 2026-06-03 shared-VA cross-attribution failure (Item A), so Spoke is dropped
// here. What the returner HEARD the PC say (InteractionHeard) and the factual
// transactional beats (paid / paid_by / gave / delivered / …, which bake their
// own attribution into the fact text) are kept.
//
// FIFO-capped at MaxReturnerSalientFacts: a pathologically chatty single visit
// evicts its oldest beats rather than growing unbounded. The visit-end fold (and
// the mid-visit ceiling backstop) is expected to consolidate well before the cap.
// Per-fact Text is rune-truncated by NewSalientFact.
func (w *World) recordReturnerSalientFact(returner, pc *Actor, fact SalientFact) {
	if fact.Kind == InteractionSpoke {
		return
	}
	vs := returner.VisitorState
	if vs == nil || vs.RecurringID == "" {
		return
	}
	rv := w.RecurringVisitors[RecurringVisitorID(vs.RecurringID)]
	if rv == nil {
		return
	}
	acq := rv.Acquaintances[pc.ID]
	if acq == nil {
		// No familiarity row yet. The promotion path (handleVisitorReturnerMeet on
		// ActorMet / huddle-join) records the acquaintance before any speech or
		// trade can happen in that huddle, so this is the defensive can't-happen
		// path — skip rather than mint a half-populated row (no FirstMetAt). The
		// fact is dropped, not misfiled.
		return
	}
	acq.SalientFacts = append(acq.SalientFacts, fact)
	if len(acq.SalientFacts) > MaxReturnerSalientFacts {
		acq.SalientFacts = acq.SalientFacts[1:]
	}
}

// heardByReturner builds the fact a listener keeps of a line he heard. For a returner
// who heard a player it also says where the line was spoken and to whom.
//
// A returner overhears a player far more often than the player talks to him, and the
// visit-end fold sees nothing but these facts. With the bare words alone, a player who
// ordered stew from the tavern keeper was remembered as a hollow-eyed man begging at the
// traveler's own door, and the traveler told that story to the whole village on every
// visit after.
//
// addressedID is the resolved addressee, "" when the line named nobody. That is common
// for a player: resolveAddressee needs a capitalised name, and players type "john". So
// the other listeners are named instead, which still shows whose room it was.
func heardByReturner(w *World, listenerID ActorID, speaker *Actor, addressedID ActorID, peerIDs []ActorID, text string, at time.Time) SalientFact {
	fact := NewSalientFact(at, InteractionHeard, text)
	listener := w.Actors[listenerID]
	if speaker.Kind != KindPC || listener == nil || listener.VisitorState == nil || listener.VisitorState.RecurringID == "" {
		return fact
	}
	if h := w.Huddles[speaker.CurrentHuddleID]; h != nil {
		if st := w.Structures[h.StructureID]; st != nil {
			fact.Place = st.DisplayName
		}
	}
	if addressedID == listenerID {
		fact.Audience = "to me"
		return fact
	}
	if a := w.Actors[addressedID]; a != nil && a.DisplayName != "" {
		fact.Audience = "to " + a.DisplayName
		return fact
	}
	var others []string
	for _, id := range peerIDs { // sorted by the caller
		if a := w.Actors[id]; a != nil && id != listenerID && a.DisplayName != "" {
			others = append(others, a.DisplayName)
		}
	}
	if len(others) > 0 {
		fact.Audience = "with " + strings.Join(others, ", ") + " also there"
	}
	return fact
}

// pickDueReturner returns the returner most overdue for a comeback — one whose
// NextReturnAt has passed and who is not currently in the village — or (nil,
// false) when none is due. Deterministic: earliest NextReturnAt wins, id
// tie-breaks. Called from dispatchVisitorSpawn on the world goroutine, so reading
// w.Actors / w.RecurringVisitors is race-free. A merchant name is never due
// (LLM-686): he comes back when his class spawns, with an errand — a scheduled
// return would bring him as a passer-through with nothing to trade.
func (w *World) pickDueReturner(now time.Time) (*RecurringVisitor, bool) {
	if len(w.RecurringVisitors) == 0 {
		return nil, false
	}
	present := presentReturnerIDs(w)
	namesHere := visitorNamesInVillage(w)
	var best *RecurringVisitor
	for _, rv := range w.RecurringVisitors {
		if rv == nil || rv.NextReturnAt.IsZero() || now.Before(rv.NextReturnAt) {
			continue
		}
		// A merchant name, or a man already in the village under his name without
		// the row linked (a visitor from before the link existed).
		if isMerchantPersonaName(rv.Name) || namesHere[rv.Name] || w.isRealVillage(rv.Origin) {
			continue
		}
		if _, here := present[rv.ID]; here {
			continue
		}
		if best == nil || rv.NextReturnAt.Before(best.NextReturnAt) ||
			(rv.NextReturnAt.Equal(best.NextReturnAt) && rv.ID < best.ID) {
			best = rv
		}
	}
	return best, best != nil
}

// presentReturnerIDs is the set of RecurringVisitorIDs currently walking Salem
// (an in-flight visitor actor links to them via VisitorState.RecurringID), so a
// due returner already present is not spawned twice.
func presentReturnerIDs(w *World) map[RecurringVisitorID]struct{} {
	out := map[RecurringVisitorID]struct{}{}
	for _, a := range w.Actors {
		if a != nil && a.VisitorState != nil && a.VisitorState.RecurringID != "" {
			out[RecurringVisitorID(a.VisitorState.RecurringID)] = struct{}{}
		}
	}
	return out
}

// scheduleReturnerDeparture stamps a promoted traveler's departure onto its
// returner row: last_seen = now, and next_return_at a uniform-random interval out
// (wall-clock days in [min, max]). Called from dispatchVisitorCleanup when a
// visitor with a RecurringID is removed. No-op for an unpromoted visitor or a
// dangling id.
func (w *World) scheduleReturnerDeparture(rid RecurringVisitorID, now time.Time, r *rand.Rand, minDays, maxDays int) {
	rv := w.RecurringVisitors[rid]
	if rv == nil {
		return
	}
	if isMerchantPersonaName(rv.Name) {
		// A merchant returns with his class, not on a schedule (LLM-686).
		rv.LastSeenAt = now
		rv.NextReturnAt = time.Time{}
		log.Printf("sim/recurring: returner %s (%s) departed; comes back with his trade", rv.ID, rv.Name)
		return
	}
	if r == nil {
		// Durable scheduling logic — never panic on a nil source (a direct/test call
		// without one). Mirrors inputsRandOrDefault on the cascade path.
		r = rand.New(rand.NewSource(now.UnixNano()))
	}
	if minDays <= 0 {
		minDays = DefaultVisitorReturnMinDays
	}
	if maxDays < minDays {
		maxDays = minDays
	}
	days := minDays
	if maxDays > minDays {
		days = minDays + r.Intn(maxDays-minDays+1)
	}
	rv.LastSeenAt = now
	rv.NextReturnAt = now.Add(time.Duration(days) * 24 * time.Hour)
	log.Printf("sim/recurring: returner %s (%s the %s) departed; due back in %dd (%s)",
		rv.ID, rv.Name, rv.Archetype, days, rv.NextReturnAt.Format(time.RFC3339))
}

// beginReturnerVisit marks a due returner as arriving for a fresh stay: bump the
// visit count and clear NextReturnAt so it is not re-picked while present.
// LastSeenAt is stamped at departure, not here.
func (rv *RecurringVisitor) beginReturnerVisit() {
	rv.VisitCount++
	rv.NextReturnAt = time.Time{}
}

// RecencyTier buckets how long ago a returner last saw a PC, computed engine-side
// so render maps a tier to phrase vocabulary rather than formatting a raw
// duration (scenes-not-stats; the felt-needs pattern generalized).
type RecencyTier int

const (
	RecencyRecent RecencyTier = iota // within a day — "just now" / "earlier"
	RecencyDays                      // days ago
	RecencyWeeks                     // a week or three ago
	RecencyMonths                    // over a month, under a season
	RecencyLong                      // a season or more
)

// recencyTierFor buckets an elapsed duration. Boundaries are deliberately coarse:
// the prose is fuzzy ("a few weeks back"), so exact days never surface.
func recencyTierFor(d time.Duration) RecencyTier {
	if d < 0 {
		// Clock skew / out-of-band future timestamp — clamp so it reads as "recent"
		// rather than under/over-flowing the buckets. Not catastrophic, just tidy.
		d = 0
	}
	switch {
	case d < 24*time.Hour:
		return RecencyRecent
	case d < 14*24*time.Hour:
		return RecencyDays
	case d < 45*24*time.Hour:
		return RecencyWeeks
	case d < 120*24*time.Hour:
		return RecencyMonths
	default:
		return RecencyLong
	}
}

// ReturnerSnapshot is the render-ready projection of a returner's continuity,
// attached to ActorSnapshot at publish for a traveler who has visited before
// (VisitCount >= 2). Perception renders the self-preface continuity from it and
// cross-references KnownHere to recognize a co-present player. nil for a
// one-shot stranger or a first-visit (not-yet-returned) traveler.
type ReturnerSnapshot struct {
	VisitCount int
	KnownHere  []ReturnerKnownPC
}

// ReturnerKnownPC is one PC the returner remembers, most-recently-seen first.
type ReturnerKnownPC struct {
	PCActorID   ActorID
	DisplayName string
	Recency     RecencyTier
	// Summary is the returner's folded episodic impression of this PC (LLM-383), or
	// "" before the first fold. Rendered as the remembered specifics in the
	// self-preface. Raw facts are deliberately NOT projected: re-surfacing a stored
	// `heard` utterance as a live one drove the persistent-tier re-pitch bug
	// (ZBBS-HOME-412), so only the distilled summary crosses into perception.
	Summary string
}

// buildReturnerSnapshot projects a traveler actor's durable returner identity into
// the render view, or nil when the actor is not a returner on a repeat visit. The
// VisitCount >= 2 gate is what keeps a freshly-promoted first-visit traveler from
// claiming "you've been here before" (and from a co-present PC "recognizing" a
// stranger they only just met this visit). Runs at publish on the world goroutine.
func buildReturnerSnapshot(w *World, a *Actor, now time.Time) *ReturnerSnapshot {
	if a == nil || a.VisitorState == nil || a.VisitorState.RecurringID == "" {
		return nil
	}
	rv := w.RecurringVisitors[RecurringVisitorID(a.VisitorState.RecurringID)]
	if rv == nil || rv.VisitCount < 2 {
		return nil
	}
	out := &ReturnerSnapshot{VisitCount: rv.VisitCount}
	for _, acq := range rv.Acquaintances {
		if acq == nil {
			continue
		}
		out.KnownHere = append(out.KnownHere, ReturnerKnownPC{
			PCActorID:   acq.PCActorID,
			DisplayName: acq.PCDisplayName,
			Recency:     recencyTierFor(now.Sub(acq.LastMetAt)),
			Summary:     acq.SummaryText,
		})
	}
	// Most-recently-seen first, id tie-break — a stable order so the preface names
	// the freshest bond first and the golden render is deterministic. Sort keys off
	// the recurring row's LastMetAt (not the tier) for a strict ordering.
	sort.Slice(out.KnownHere, func(i, j int) bool {
		li := rv.Acquaintances[out.KnownHere[i].PCActorID].LastMetAt
		lj := rv.Acquaintances[out.KnownHere[j].PCActorID].LastMetAt
		if !li.Equal(lj) {
			return li.After(lj)
		}
		return out.KnownHere[i].PCActorID < out.KnownHere[j].PCActorID
	})
	return out
}

// rehydrateRecurringVisitorsOnLoad loads the durable returner set into
// World.RecurringVisitors at boot (FinalizeLoad). MUST run AFTER
// rehydrateVisitorsOnLoad so w.Actors already holds the in-flight visitors whose
// recurring links this validates. A visitor pointing at a recurring_visitor row
// that isn't present (only reachable via an out-of-band edit — a consistent
// checkpoint writes the link + the row in one Tx) has its link cleared so it
// neither perceives itself as an un-backed returner nor re-promotes as a duplicate.
func (w *World) rehydrateRecurringVisitorsOnLoad(ctx context.Context) error {
	// A partially-wired repo (catalog-only loads, tests that hand-build a
	// sim.Repository without this tier) leaves RecurringVisitors nil — treat that
	// as "no returners" rather than panicking, matching the loader's nil-repo
	// tolerance for the reference catalogs.
	if w.repo.RecurringVisitors == nil {
		if w.RecurringVisitors == nil {
			w.RecurringVisitors = make(map[RecurringVisitorID]*RecurringVisitor)
		}
		return nil
	}
	recurring, err := w.repo.RecurringVisitors.LoadAll(ctx)
	if err != nil {
		return err
	}
	if recurring == nil {
		recurring = make(map[RecurringVisitorID]*RecurringVisitor)
	}
	w.RecurringVisitors = recurring
	// Bring each row in line with the fixed persona table (LLM-686): a name's
	// hometown and a passer's calling come from the table, and a merchant name is
	// never scheduled back. The next checkpoint persists the corrected rows.
	for _, rv := range w.RecurringVisitors {
		if rv == nil {
			continue
		}
		changed := applyFixedPersona(rv)
		if isMerchantPersonaName(rv.Name) && !rv.NextReturnAt.IsZero() {
			rv.NextReturnAt = time.Time{}
			changed = true
		}
		if changed {
			log.Printf("sim: rehydrate recurring: %s (%s) aligned to the fixed persona (the %s from %s)",
				rv.ID, rv.Name, rv.Archetype, rv.Origin)
		}
	}
	for _, a := range w.Actors {
		if a == nil || a.VisitorState == nil || a.VisitorState.RecurringID == "" {
			continue
		}
		if w.RecurringVisitors[RecurringVisitorID(a.VisitorState.RecurringID)] == nil {
			log.Printf("sim: rehydrate recurring: visitor %s links to missing recurring_visitor %q — clearing link",
				a.ID, a.VisitorState.RecurringID)
			a.VisitorState.RecurringID = ""
		}
	}
	if len(w.RecurringVisitors) > 0 {
		log.Printf("sim: rehydrated %d recurring visitor(s)", len(w.RecurringVisitors))
	}
	return nil
}

// RegisterVisitorReturnerSubscriber wires the returner promotion/familiarity
// subscriber into the world (alongside RegisterAcquaintanceSubscriber). Must run
// on the world goroutine (before World.Run or from inside a Command.Fn).
func RegisterVisitorReturnerSubscriber(w *World) {
	if w == nil {
		panic("sim: RegisterVisitorReturnerSubscriber requires a non-nil world")
	}
	w.Subscribe(SubscriberFunc(handleVisitorReturnerMeet))
}
