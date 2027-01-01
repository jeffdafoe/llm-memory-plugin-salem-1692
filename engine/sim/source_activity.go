package sim

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

// source_activity.go — LLM-54. A timed, occupied-until action AT a village
// object: eating or drinking in place at a refresh source (the well/bush
// "refresh" arm), or harvesting a gatherable source into inventory. Replaces
// the two INSTANT interactions — arrival auto-eat (ApplyObjectRefreshAtArrival)
// and the gather tool (Gather) — with a "you start, you wait, it lands" model
// so eating and harvesting take time (Jeff, 2026-06-21).
//
// Lifecycle:
//   - START sets Actor.SourceActivity (a few seconds out). The effect is NOT
//     applied yet. The actor is "busy at a source": the reactor shelves its LLM
//     tick (reactor.go) and a deliberate move abandons the activity
//     (commands_move.go), exactly the way sleep/break shelve and a move wakes.
//   - COMPLETE: RunSourceActivityTicker wakes ~1s and applies every activity
//     whose Until has passed — the refresh need-drop (applyObjectRefreshEffect)
//     or the harvest mint (applyGatherMint) — then clears the window.
//
// The window is TRANSIENT (not checkpointed; see Actor.SourceActivity). The
// PERSISTENT mutation (needs/inventory/supply) lands atomically at completion
// only, so a crash mid-window leaves no torn state — it simply never ate.

// SourceActivityKind discriminates the two source actions. "refresh" is the
// eat/drink-in-place arm (it applies the object's ObjectRefresh rows — the verb
// is need-derived: a well is thirst, a bush is hunger); "harvest" mints a
// portable item into inventory. The name mirrors the engine's ObjectRefresh
// vocabulary and stays clear of the separate inventory `consume` tool.
type SourceActivityKind string

const (
	SourceActivityRefresh SourceActivityKind = "refresh"
	SourceActivityHarvest SourceActivityKind = "harvest"
	// SourceActivityRepair is an owner mending their worn business (LLM-118,
	// LLM-247): nails are consumed at start, the window runs
	// StallRepairDurationSeconds, and completion resets the business's Wear to 0 so
	// it trades again.
	SourceActivityRepair SourceActivityKind = "repair"
	// SourceActivityStoke is a keeper (or hired hand) feeding a structure's
	// hearth fire (LLM-412): firewood is consumed at start, the window runs
	// StokeDurationSeconds, and completion extends the hearth's HearthLitUntil
	// so the structure is warm. The repair pattern with firewood for nails.
	SourceActivityStoke SourceActivityKind = "stoke"
	// SourceActivityBake is a resident baking the household's bread at home during the
	// day (LLM-454): a shared, per-home occupation that runs until dusk and, for the
	// session initiator, mints a batch of loaves at completion. Flour is consumed at
	// completion (not start) so a restart mid-bake forfeits nothing. See bake.go.
	SourceActivityBake SourceActivityKind = "bake"
	// SourceActivityPitch / SourceActivityStrike are a player putting up or taking
	// down their camp (LLM-798, camp.go): one window per beat (the tent, then each
	// prop), each landing its piece and arming the next. Walking off undoes it.
	SourceActivityPitch  SourceActivityKind = "pitch"
	SourceActivityStrike SourceActivityKind = "strike"
)

// Durations are tunable engine constants (Jeff approved eat ~3s / harvest ~5s
// as a starting point, 2026-06-21). A per-source override can ride the refresh
// row later if some sources should take longer; a constant is the right first
// cut.
const (
	RefreshActivityDuration = 3 * time.Second
	HarvestActivityDuration = 5 * time.Second
	// WellDrinkDuration is a drink at a well (LLM-1182). The client draws the
	// drinker walking up to the crank, hauling the bucket up and then drinking
	// (world.gd, WellBucket.HAUL); a shorter window ends before the drinking.
	WellDrinkDuration = 7 * time.Second
	// WellMoreDuration is each further drink of the same visit (LLM-1694): two
	// rounds of the client's kneel, a scoop each. They are at the bucket already,
	// so there is no walk and no haul in it.
	WellMoreDuration = 3800 * time.Millisecond
)

// refreshDuration is how long eating or drinking at obj takes.
func refreshDuration(obj *VillageObject) time.Duration {
	if obj.HasTag(TagWell) {
		return WellDrinkDuration
	}
	return RefreshActivityDuration
}

// SourceActivity is an actor's in-flight timed action at a village object. See
// Actor.SourceActivity. Value struct (no nested pointers) so CloneActor copies
// it shallowly.
type SourceActivity struct {
	Kind      SourceActivityKind
	ObjectID  VillageObjectID
	AnimalID  ActorID // milk only (LLM-797): the animal drawn from; ObjectID is then ""
	StartedAt time.Time
	Until     time.Time
	Qty       int // harvest/milk: units requested (clamped to stock at completion)
	Bounty    int // public-works repair only (LLM-654): the bounty agreed at start, paid at completion
	// PublicWorks marks a repair as the town's work on a damaged site (LLM-675).
	// Set at start, read at completion: at a damaged business the keeper's own
	// nail-mend targets the same object, so "the object is damaged" cannot tell
	// the two apart.
	PublicWorks bool
	// Steps marks a player's town repair (LLM-690): the player mends by playing,
	// one step per mini-game round (StepPCRepair), and the repair lands on the
	// last step, not on a clock. Until is then the idle deadline — each step moves
	// it on, and a window that reaches it is given up, not landed (completeIfDue).
	// StepGap is the least time between two steps, fixed at start with the bounty.
	Steps      int
	StepsDone  int
	StepGap    time.Duration
	LastStepAt time.Time
	// Difficulty is the player's game difficulty, 0..1, fixed at start from the
	// purse (LLM-712) so a reload resumes the same game.
	Difficulty float64
	// Beat and Target are a camp beat's piece and where it stands (LLM-798),
	// carried on the window so a reconnect mid-beat can face the player the
	// right way. Empty Beat for every other kind.
	Beat   string
	Target WorldPos
	// Repeat marks a refresh that goes on from the one before it, without a new
	// arrival: a bush's next bite, a well's next drink. A visit to a well is one
	// use of it however long the drinker stays (LLM-1694).
	Repeat bool
	// OrderID marks the wright's paid job (LLM-1092): the service order this
	// window works on. Zero for every other window. The completion lands the job
	// against this order (landWrightJob), and the checkpoint saves a window that
	// carries it, so a restart pauses the job rather than losing it.
	OrderID OrderID
	// CuttingUp: the second window of a tree's harvest, in which the felled tree is cut
	// up (felling.go, LLM-1722). Set at the start, because a second man may have felled
	// the tree by the time that this window ends.
	CuttingUp bool
	// TownWood: this stoke feeds the town's fire off the town's pile, which gives the wood
	// when the window ends (town_wood.go, LLM-1580).
	TownWood bool
}

// SourceActivityStartResult is the Command reply for the START commands — what
// was begun (or a zero value with Started=false when the actor isn't at an
// applicable source). The handler/route turns it into the model/HTTP narration.
type SourceActivityStartResult struct {
	Started    bool
	Kind       SourceActivityKind
	ObjectID   VillageObjectID
	SourceName string
	Until      time.Time
}

// BusyAtSource reports whether the actor is mid-activity at a source as of now.
// Used by the reactor (shelve the LLM tick while busy) and as the "an in-flight
// bite is interruptible" signal. The window self-clears at completion, so this
// goes false on its own.
func (a *Actor) BusyAtSource(now time.Time) bool {
	return a.SourceActivity != nil && a.SourceActivity.Until.After(now)
}

// SourceActivityVerb is what somebody at a timed activity is doing: "gathering",
// "servicing the equipment". A refresh takes its verb from the need it eases, and
// "busy" stands in for one that is not known.
func SourceActivityVerb(kind SourceActivityKind, attribute NeedKey) string {
	switch kind {
	case SourceActivityHarvest:
		return "gathering"
	case SourceActivityMilk:
		return "milking"
	case SourceActivityRepair:
		return "mending"
	case SourceActivityService:
		return "servicing the equipment"
	case SourceActivityStoke:
		return "tending the fire"
	case SourceActivityBake:
		return "baking bread"
	}
	switch attribute {
	case "hunger":
		return "eating"
	case "thirst":
		return "drinking"
	case "tiredness":
		return "resting"
	}
	return "busy"
}

// TimedTaskPhrase is SourceActivityVerb with the place, for a sentence about a person
// who can take no work meanwhile (LLM-1498): "servicing the equipment at the Tavern",
// "milking Cow 2". place is a resolved label, "" when there is none.
func TimedTaskPhrase(kind SourceActivityKind, attribute NeedKey, place string) string {
	verb := SourceActivityVerb(kind, attribute)
	switch {
	case place == "":
		return verb
	case kind == SourceActivityMilk:
		return verb + " " + place
	default:
		return verb + " at " + WithDefiniteArticle(place)
	}
}

// SourceActivityStarted / SourceActivityCompleted are the surfacing seams for
// LLM-56 (PC HUD feedback over the hub). They carry no payload a subscriber
// can't re-derive from the actor/object; LLM-54 emits them with no subscriber.
type SourceActivityStarted struct {
	EventBase
	ActorID  ActorID
	ObjectID VillageObjectID
	AnimalID ActorID // milk only (LLM-797): the animal being milked
	Kind     SourceActivityKind
	Until    time.Time
	At       time.Time
	// SourceName is the resolved place label at start, carried so a pure
	// event→wire translator (httpapi.TranslateEvent) can surface the
	// player-facing "Mending the <place>" tooltip line (LLM-441) without
	// re-reading world state. Set ONLY for repair — the one rendered kind with a
	// place (stoke/harvest render place-less, "Tending the fire" / "Gathering");
	// empty for everything else. Resolved DisplayName-first (sourceActivityWireLabel),
	// matching the AgentDTO snapshot + the LLM-440 perception line.
	SourceName string
	// Beat and Target name the piece a camp beat works on and where it stands
	// (LLM-798): the client turns the player toward Target and picks the motion
	// by Beat. Empty / nil for every other kind.
	Beat   string
	Target *WorldPos
}

func (SourceActivityStarted) isSimEvent() {}

// SourceActivityCompleted carries, beyond the bare seam fields, enough to
// narrate the NPC completion beat without a subscriber re-reading world state
// (LLM-69) — the same self-contained-payload posture as the dwell-lifecycle
// events. Item/Qty are the harvest yield (the forage-to-sell closing signal);
// Attribute is the primary need a refresh eased (drives the eat/drink verb);
// SourceName is the resolved object display name. Continues marks a non-terminal
// auto-repeat bite or drink (LLM-55, LLM-1694): it re-arms a fresh window after the
// emit, so only the terminal (Continues=false) completion mints a perception
// warrant — the repeat bites would otherwise stamp a redundant beat per bite
// while the actor is still shelved mid-meal.
type SourceActivityCompleted struct {
	EventBase
	ActorID        ActorID
	ObjectID       VillageObjectID
	AnimalID       ActorID // milk only (LLM-797): the animal milked
	Fed            bool    // milk only: the milker fed the animal at the end of the milking
	Kind           SourceActivityKind
	Item           ItemKind // harvest only: the kind credited
	Qty            int      // harvest only: units actually gathered
	Flour          int      // bake only: the flour used up, by the one who began the batch (LLM-1538)
	SourceDepleted bool     // harvest only: the finite source was emptied (bush picked clean) — drives the "it's bare now" beat (LLM-175)
	FromStore      bool     // harvest only: taken from a store, which does not grow back (LLM-1654); picks StoreTakeNarration
	Attribute      NeedKey  // refresh only: the primary need eased
	SourceName     string   // resolved object display name (both kinds)
	Continues      bool     // true when a refresh auto-repeat re-arms after this emit
	PublicWorks    bool     // repair only: the town's repair of a damaged object (LLM-654); Qty then carries the bounty paid
	WrightJobText  string   // the wright's paid job (LLM-1092): its pre-rendered completion line (what was done, for whom, the balance taken); "" otherwise
	SiteKind       string   // with PublicWorks: the site's PublicWorksKind, which picks the completion wording (LLM-675)
	Omen           OmenKind // the omen that happened at this completion (LLM-843), "" for none; picks the witness line (OmenWitnessLine)
	At             time.Time
}

func (SourceActivityCompleted) isSimEvent() {}

// SourceActivityCancelled fires when an in-flight activity closes without
// completing: abandoned on a committed move (commands_move.go) or an idle
// player repair (abandonSourceActivity), or due but landing nothing
// (completeIfDue). The surfacing seam for LLM-56 to clear a PC HUD
// that was showing in-progress feedback (a start with no matching completion).
type SourceActivityCancelled struct {
	EventBase
	ActorID  ActorID
	ObjectID VillageObjectID
	AnimalID ActorID // milk only (LLM-797)
	Kind     SourceActivityKind
	At       time.Time
}

func (SourceActivityCancelled) isSimEvent() {}

// ActorRepairNarrated is a WIRE-ONLY event (no engine subscriber) carrying the
// observer-facing "X is mending the Y" narration for a started repair to
// co-present PCs (LLM-354) — the source-activity sibling of
// ActorArrivalNarrated. StartRepair emits it right after SourceActivityStarted,
// gated by emitRepairNarration to a conversational mender standing in a PUBLIC
// structure or loiter scope with at least one PC in earshot. TranslateEvent maps
// it to a non-private room_event the talk panel renders as a narration line.
//
// It is separate from SourceActivityStarted for the same reason ActorArrivalNarrated
// is separate from ActorArrived: that event is the always-on substrate seam (it
// drives the action-log row, and thus the panel backload, for every repair —
// public or private scope), while this is the audience-gated live line. No RoomID:
// the emit is public-scope only, so the structure-scoped frame reaches co-present
// common-room PCs without leaking a back-room mend to them.
type ActorRepairNarrated struct {
	EventBase
	ActorID     ActorID
	ActorName   string
	StructureID StructureID
	Text        string // pre-rendered "X is mending the Y." — matches the action-log backload phrasing
	At          time.Time
}

func (ActorRepairNarrated) isSimEvent() {}

// hasApplicableRefreshRow reports whether obj carries at least one refresh row
// an actor could actually consume in place right now: a need-bearing row
// (Amount < 0 — a yield-only forage-to-sell row is Amount == 0 and skipped), a
// known need attribute, and stock if finite. Mirrors the per-row skips in
// applyObjectRefreshEffect so START doesn't begin a bite that would no-op.
func hasApplicableRefreshRow(obj *VillageObject) bool {
	if obj.Damaged() {
		return false // out of use (LLM-654): a broken well gives no drink
	}
	for _, r := range obj.Refreshes {
		if r.Amount == 0 {
			continue
		}
		if _, known := FindNeed(r.Attribute); !known {
			continue
		}
		if r.IsFinite() && *r.AvailableQuantity <= 0 {
			continue
		}
		return true
	}
	return false
}

// StartRefreshAtArrival begins a timed eat/drink at the refresh source the actor
// is loitering at, or no-ops (Started=false) when there's nothing to consume
// here. This is the arrival path's replacement for the instant
// ApplyObjectRefreshAtArrival: the cascade ActorArrived subscriber calls it, so
// an actor that walks onto a well/edible bush starts drinking/eating (the effect
// lands a few seconds later at completion).
//
// Skips (Started=false, nil error — arriving somewhere non-consumable is the
// common case): not at a refresh object, the object is owned by someone else
// (LLM-50 D2), it has no applicable refresh row (yield-only / depleted), or the
// actor is already engaged at a source (a re-arrival, or a harvest in flight —
// the running window owns the actor until it completes).
func StartRefreshAtArrival(actorID ActorID) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			actor, ok := w.Actors[actorID]
			if !ok {
				return nil, fmt.Errorf("StartRefreshAtArrival: actor %q not found", actorID)
			}
			now := time.Now().UTC()
			// Land a finished-but-not-yet-swept window first (the ~1s sweep may
			// not have run since it expired) so a stale activity doesn't block a
			// fresh arrival. If one is still genuinely in flight, leave it be.
			completeIfDue(w, actorID, actor, now)
			return startRefreshHere(w, actorID, actor, "", now), nil
		},
	}
}

// startRefreshHere begins the timed eat/drink at the refresh source the actor
// stands at, or returns Started=false when there is nothing to consume there.
// The body of StartRefreshAtArrival, shared with the end of a well repair
// (landPublicWorksRepair, LLM-1048): the mender already stands on the well's pin,
// so move_to there is a no-op and no arrival will ever come to start the drink.
// A non-empty `only` restricts the start to that object, so a repair starts a
// drink only at the site it mended. Must run inside a Command.Fn.
func startRefreshHere(w *World, actorID ActorID, actor *Actor, only VillageObjectID, now time.Time) SourceActivityStartResult {
	if actor.SourceActivity != nil {
		return SourceActivityStartResult{}
	}
	// A repair names its site (`only`): the drink is at THAT object when the
	// actor is within reach of its pin, whatever an earlier walk's target or
	// the nearest-pin resolver would pick (LLM-1064). Otherwise the walk's
	// target first, then the nearest pin.
	var objID VillageObjectID
	var obj *VillageObject
	if only != "" {
		objID, obj = refreshObjectAt(w, actor, only)
	} else {
		objID, obj = refreshObjectHere(w, actor)
	}
	if obj == nil {
		return SourceActivityStartResult{}
	}
	if obj.OwnedByOther(actorID) {
		return SourceActivityStartResult{}
	}
	// LLM-87: an NPC at a BUSH (a finite gatherable source) eats it via
	// gather -> consume — it has the tools and decides for itself how much to
	// take — so it does NOT auto-eat on arrival. The PC (no tools) still eats
	// on arrival here. This is the "unify NPC eating to gather->consume"
	// decision, scoped to bushes. Row-aware (LLM-288): the post-LLM-254 Well
	// is a finite gatherable source too (its water-pail yield row), but its
	// drink row is NPC-auto-appliable, so the arrival drink survives. Only
	// skip when NO row may auto-apply for an NPC (a pure bush); the
	// row-level filter in the completion effect keeps a MIXED object's
	// bush rows safe when the started refresh lands.
	if actor.Kind != KindPC && !obj.HasNPCAutoRefreshRow("") {
		return SourceActivityStartResult{}
	}
	if !hasApplicableRefreshRow(obj) {
		return SourceActivityStartResult{}
	}
	actor.SourceActivity = &SourceActivity{
		Kind:      SourceActivityRefresh,
		ObjectID:  objID,
		StartedAt: now,
		Until:     now.Add(refreshDuration(obj)),
	}
	w.emit(&SourceActivityStarted{
		ActorID:  actorID,
		ObjectID: objID,
		Kind:     SourceActivityRefresh,
		Until:    actor.SourceActivity.Until,
		At:       now,
	})
	return SourceActivityStartResult{
		Started:  true,
		Kind:     SourceActivityRefresh,
		ObjectID: objID,
		Until:    actor.SourceActivity.Until,
	}
}

// StartHarvest begins a timed harvest of the gatherable source the actor is
// loitering at. The validating half of the old instant Gather: it resolves and
// gates (must have arrived, owns/commons, source has stock, not already busy)
// and sets the window; the mint lands at completion (applyGatherMint). Errors
// are the same family Gather raised so the gather tool / pc route narrate them
// unchanged.
//
// Picks the source CLEAN (LLM-87): the harvest takes ALL ripe units in one go,
// so the qty argument is ignored. This makes an NPC's eat loop move_to -> gather
// -> consume rather than a per-berry chain. A store, such as the corn crib, does
// not grow back, and gives only what the actor has room for (HarvestQty).
func StartHarvest(actorID ActorID, qty int) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			actor, ok := w.Actors[actorID]
			if !ok {
				return nil, fmt.Errorf("StartHarvest: actor %q not in world", actorID)
			}
			if actor.MoveIntent != nil {
				return nil, errors.New(
					"you are walking — finish your move before gathering. " +
						"Walk to the source and arrive, then gather.",
				)
			}
			now := time.Now().UTC()
			// Land a finished-but-not-yet-swept window first so a stale activity
			// doesn't spuriously read as "still busy" in the gap before the sweep.
			completeIfDue(w, actorID, actor, now)
			if actor.SourceActivity != nil {
				return nil, errors.New(
					"you are already busy at the source — wait until you finish before gathering again.",
				)
			}
			objID, obj, row := findGatherableObjectNear(w, actor)
			if row == nil {
				// No bush or well in reach — a cow beside her is a source too
				// (LLM-797). Objects keep precedence so nothing that gathered
				// before changes.
				return startMilking(w, actorID, actor, now)
			}
			if obj.OwnedByOther(actorID) {
				return nil, fmt.Errorf("StartHarvest: %w", ErrNotYourSource)
			}
			if obj.Damaged() {
				return nil, fmt.Errorf("StartHarvest: %w", ErrSourceDamaged)
			}
			yield, ok := resolveItemKind(w, string(row.GatherItem))
			if !ok {
				return nil, fmt.Errorf("StartHarvest: %w %q (source %s gather_item)", ErrUnknownItemKind, row.GatherItem, objID)
			}
			if row.IsFinite() && *row.AvailableQuantity <= 0 {
				return nil, fmt.Errorf("StartHarvest: %w", ErrGatherableDepleted)
			}
			requested := HarvestQty(row, actor.RestockPolicy, Owned(w, actor), loadsOfWorld(w).GatherLoad(actorID, row))
			if requested <= 0 {
				return nil, fmt.Errorf("StartHarvest: %w", ErrNoRoomForMore)
			}
			catalogName := ""
			if a := w.Assets[obj.AssetID]; a != nil {
				catalogName = a.Name
			}
			actor.SourceActivity = &SourceActivity{
				Kind:      SourceActivityHarvest,
				ObjectID:  objID,
				StartedAt: now,
				Until:     now.Add(harvestDuration(obj, yield)),
				Qty:       requested,
				CuttingUp: yield == LogItemKind && obj.Felled(),
			}
			w.emit(&SourceActivityStarted{
				ActorID:  actorID,
				ObjectID: objID,
				Kind:     SourceActivityHarvest,
				Until:    actor.SourceActivity.Until,
				At:       now,
			})
			return SourceActivityStartResult{
				Started:    true,
				Kind:       SourceActivityHarvest,
				ObjectID:   objID,
				SourceName: obj.EffectiveDisplayName(catalogName),
				Until:      actor.SourceActivity.Until,
			}, nil
		},
	}
}

// StartRepair begins a timed repair of the worn business the owner is
// standing at (LLM-118, LLM-247). Validates ownership + co-location + that the
// business actually needs mending + that the owner holds enough nails, consumes the nails
// up front, and opens the SourceActivity window; the wear reset lands at
// completion (applyCompletedSourceActivity). The repair tool is gated to be
// advertised only in exactly this situation, but every gate is re-validated here
// because the substrate stays authoritative.
//
// Nails are consumed at START with no refund on an abandoned repair: the move-
// cancel belt clears the window if the owner walks off, but the wear isn't reset,
// so they simply buy/retry — simpler than a refund and the lost nails are the
// cost of starting and walking away.
func StartRepair(actorID ActorID) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			actor, ok := w.Actors[actorID]
			if !ok {
				return nil, fmt.Errorf("StartRepair: actor %q not in world", actorID)
			}
			if actor.MoveIntent != nil {
				return nil, errors.New(
					"you are walking — arrive at your stall before mending it.",
				)
			}
			now := time.Now().UTC()
			// Land a finished-but-not-yet-swept window first so a stale activity
			// doesn't spuriously read as "still busy".
			completeIfDue(w, actorID, actor, now)
			if actor.SourceActivity != nil {
				return nil, errors.New(
					"you are already busy — finish what you're doing before mending the stall.",
				)
			}
			// Resolve the stall the actor may mend — their OWN business, else the
			// employer's business they are Working at as a hired hand (LLM-271) —
			// then check they stand at it. Same resolver and order the perception
			// cue (buildStallRepair) advertises from, so the tool and this command
			// can't diverge on who may mend or which stall (resolving "some
			// loitering object" first would diverge when objects share a loiter pin).
			stall, _ := WearableStallToMend(w.VillageObjects, w.LaborLedger, actorID)
			atStall := false
			if stall != nil {
				pin, ok := effectiveObjectLoiterTile(w, stall.ID)
				atStall = AtBusiness(actor.Pos, actor.InsideStructureID, stall.ID, pin, ok)
			}
			// LLM-1092: the wright's paid repair. Standing at another owner's
			// business that paid him for the work (at its pin, or inside a walk-in),
			// "repair" means that job. At his own worn workshop he mends his own
			// first, as any owner does.
			// Also when his own workshop's pin overlaps the customer's and the
			// workshop does not need mending (code_review): the paid job is the
			// only mend there is to do.
			if !atStall || !StallRepairable(stall, w.Settings.StallWearRepairThreshold, w.Settings.StallWearDegradeThreshold) {
				repairSvc := WrightService{Capability: CapabilityBusinessRepair, Material: NailItemKind, Activity: SourceActivityRepair}
				if o, obj := wrightJobHere(w, actor, repairSvc, now); o != nil {
					if mender := stallMender(w, obj.ID, actorID); mender != nil {
						return nil, alreadyMendingError(mender)
					}
					return startWrightJob(w, actor, o, obj, repairSvc, now)
				}
			}
			// Public works (LLM-654): a broken well underfoot is the town's work,
			// open to any hand. Standing at the well, "repair" means the well —
			// even for someone whose own worn stall is elsewhere. The cue
			// (buildPublicWorks) offers it on the same terms.
			if !atStall {
				if site := publicWorksSiteAt(w, actor); site != nil {
					return startPublicWorksRepair(w, actor, site, now)
				}
			}
			if stall == nil {
				return nil, errors.New("there's no stall of yours to mend here.")
			}
			if !atStall {
				return nil, errors.New("walk to your stall before mending it.")
			}
			objID := stall.ID
			if !StallRepairable(stall, w.Settings.StallWearRepairThreshold, w.Settings.StallWearDegradeThreshold) {
				if stall.Damaged() {
					return nil, errors.New("the damage here is the town's to mend — it pays a hand for the work, so it is not yours to fix.")
				}
				return nil, errors.New("your stall doesn't need mending yet.")
			}
			// LLM-1128: one person mends a business at a time. Checked before any
			// nails are taken — the second mend would only clear wear the first had
			// already cleared.
			if mender := stallMender(w, objID, actorID); mender != nil {
				return nil, alreadyMendingError(mender)
			}
			// LLM-1092 decision 2: between the repair and degrade thresholds, while
			// the village has a wright, the repair is his paid work — the owner and a
			// hired hand are refused. A ModelFacingError so the model reads the way
			// on, not a dead end.
			if repairReservedForWright(w, stall) {
				return nil, ModelFacingError{Msg: "this mending is the wright's trade — pay the wright to do it."}
			}
			need := w.Settings.StallNailsPerRepair
			if actor.Goods.Count(NailItemKind) < need {
				return nil, fmt.Errorf(
					"mending the stall takes %d nails but you have %d — buy more nails first.",
					need, actor.Goods.Count(NailItemKind),
				)
			}
			// Consume the nails up front (delete-on-zero inventory invariant).
			actor.Goods.Spend(NailItemKind, need)
			actor.SourceActivity = &SourceActivity{
				Kind:      SourceActivityRepair,
				ObjectID:  objID,
				StartedAt: now,
				Until:     now.Add(time.Duration(w.Settings.StallRepairDurationSeconds) * time.Second),
			}
			businessName := sourceActivityObjectName(w, stall)
			// Emit the substrate seam first: its action-log subscriber stamps the
			// mender's conversational scope, which the narration gate below reads.
			w.emit(&SourceActivityStarted{
				ActorID:  actorID,
				ObjectID: objID,
				Kind:     SourceActivityRepair,
				Until:    actor.SourceActivity.Until,
				At:       now,
				// Player-facing tooltip label (LLM-441): resolved the SAME
				// DisplayName-first way as the AgentDTO snapshot and the LLM-440
				// perception line, NOT businessName's EffectiveDisplayName (which
				// falls back to the catalog name), so the live tooltip, a mid-window
				// reconnect, and the NPC annotation can't drift on a repair's name.
				SourceName: sourceActivityWireLabel(w, objID),
			})
			emitRepairNarration(w, actor, businessName, now)
			return SourceActivityStartResult{
				Started:    true,
				Kind:       SourceActivityRepair,
				ObjectID:   objID,
				SourceName: businessName,
				Until:      actor.SourceActivity.Until,
			}, nil
		},
	}
}

// alreadyMendingError refuses a second mend of a business that mender is already
// mending (LLM-1128).
func alreadyMendingError(mender *Actor) error {
	name := mender.DisplayName
	if name == "" {
		name = "someone"
	}
	return ModelFacingError{Msg: name + " is already mending it — leave them to finish."}
}

// emitRepairNarration surfaces a started mend to co-present PCs as a live
// talk-panel line (LLM-354) — the source-activity sibling of
// emitArrivalNarration, and it carries the same three gates for the same reasons:
//
//   - conversational mender only (a decorative NPC is scenery);
//   - a PUBLIC structure or loiter scope — a private/staff room is left to the
//     panel backload, since the room_id-less wire frame would otherwise leak the
//     line to common-room observers who can't see into the back room;
//   - at least one PC in earshot — no point narrating to no one.
//
// The text mirrors renderActionLogEntry's "<name> is mending the <place>."
// (httpapi/pc_me.go) so a live line and a later panel-open backload of the same
// mend read identically — keep in sync.
func emitRepairNarration(w *World, actor *Actor, businessName string, now time.Time) {
	switch actor.Kind {
	case KindPC, KindNPCStateful, KindNPCShared:
	default:
		return
	}
	structureID := conversationalScopeStructure(w, actor)
	if structureID == "" {
		return
	}
	if audienceRoomScope(w, actor) != 0 {
		return
	}
	if len(pcBystanders(w, actor, nil)) == 0 {
		return
	}
	// WithDefiniteArticle adds "the" for a common-noun business ("the General
	// Store") and leaves possessives / already-articled names alone ("Hannah's
	// Inn"). An unresolvable business name drops the clause rather than naming
	// nothing.
	text := actor.DisplayName + " is making repairs."
	if businessName != "" {
		text = actor.DisplayName + " is mending " + WithDefiniteArticle(businessName) + "."
	}
	w.emit(&ActorRepairNarrated{
		ActorID:     actor.ID,
		ActorName:   actor.DisplayName,
		StructureID: structureID,
		Text:        text,
		At:          now,
	})
}

// applyCompletedSourceActivity lands the effect of a finished activity. It
// RE-RESOLVES the source off the actor's live tile and applies only if the actor
// is still at the SAME object it began at — a defensive guard mirroring the
// arrival freshness check (a deliberate move already abandons the window, so in
// practice the actor is still here). On a kind/source mismatch it simply does
// nothing; the window is already cleared by the caller. Reports whether it
// emitted SourceActivityCompleted — false when nothing landed.
func applyCompletedSourceActivity(w *World, actorID ActorID, actor *Actor, act *SourceActivity, now time.Time) bool {
	switch act.Kind {
	case SourceActivityRefresh:
		// Still at the SAME object: within reach of its pin (LLM-1064). Not a
		// re-resolve — the start may have chosen this object over the
		// nearest-pin pick (a walk's target, a repair's site), and the check
		// must not depend on transient state a reload would lose.
		objID, obj := refreshObjectAt(w, actor, act.ObjectID)
		if obj == nil || objID != act.ObjectID || obj.OwnedByOther(actorID) {
			return false
		}
		// LLM-845: a player meets a bush by eating there, so their withered-bush
		// omen takes the bite: nothing is eaten, and the bush is stripped to
		// regrow as it would after any picking. Players only — a villager's
		// comes at their harvest.
		if actor.Kind == KindPC && !obj.HasTag(TagWell) {
			if row, hasStock := gatherableSupply(obj); row != nil && hasStock &&
				takeArmedOmen(w, OmenWitheredBush, actorID, now) {
				drawDownStock(row, *row.AvailableQuantity, now)
				refreshObjectBerryState(w, obj, now)
				w.emit(&SourceActivityCompleted{
					ActorID:        actorID,
					ObjectID:       act.ObjectID,
					Kind:           act.Kind,
					SourceDepleted: true,
					SourceName:     sourceActivityObjectName(w, obj),
					Omen:           OmenWitheredBush,
					At:             now,
				})
				noticeOmen(w, OmenWitheredBush, actor, actorID, now)
				return true
			}
		}
		res := applyObjectRefreshEffect(w, actorID, objID, obj, now)
		if len(res.Hits) > 0 && !act.Repeat {
			accrueDamageUse(obj, 1)
		}
		// Compute the repeat decision BEFORE emitting so the completion event
		// can flag a non-terminal bite (Continues): the perception subscriber
		// only narrates the terminal completion, not each auto-repeat bite the
		// re-arm below schedules (LLM-69). Attribute is the primary need eased
		// (drives the eat/drink verb); SourceName the resolved display name.
		//
		// Auto-graze (LLM-55) is PC-ONLY (LLM-87): the human player has no
		// gather/consume tools, so the engine grazes a finite source down on its
		// behalf. An NPC HAS those tools, so it eats one bite and decides for
		// itself whether to gather more — it is never auto-re-armed. Its
		// completion beat (rendered from this event) surfaces the remaining stock
		// so that choice is informed. A well is for everybody (LLM-1694): there is
		// no choice in it, they drink until the thirst is gone.
		moreWater := len(res.Hits) > 0 && shouldDrinkOn(actor, obj)
		willRepeat := moreWater || (actor.Kind == KindPC && shouldRepeatRefresh(actor, obj))
		var refreshAttr NeedKey
		if len(res.Hits) > 0 {
			refreshAttr = res.Hits[0].Attribute
		}
		// LLM-843: the foul-well omen is a taste, nothing more — the drink above
		// already eased the thirst, and water stays the free relief. It waits for the
		// last drink of the visit, whose completion is the one that is told.
		var omen OmenKind
		if !willRepeat && obj.HasTag(TagWell) && takeArmedOmen(w, OmenFoulWell, actorID, now) {
			omen = OmenFoulWell
		}
		w.emit(&SourceActivityCompleted{
			ActorID:    actorID,
			ObjectID:   act.ObjectID,
			Kind:       act.Kind,
			Attribute:  refreshAttr,
			SourceName: sourceActivityObjectName(w, obj),
			Continues:  willRepeat,
			Omen:       omen,
			At:         now,
		})
		if omen != "" {
			noticeOmen(w, omen, actor, actorID, now)
		}
		// Auto-repeat (LLM-55): keep eating a FINITE source while the actor is
		// still in need and stock remains, so a bush is eaten berry-by-berry
		// until full or picked clean — at which point applyObjectRefreshEffect
		// above has already flipped it to its bare state. Re-arm a fresh window;
		// the next completion sweep lands the next bite. A well's drinker goes on
		// the same way until the thirst is gone (LLM-1694). The client hears no end
		// between two of them (translate.go), so the drinker stays at the bucket.
		if willRepeat {
			length := RefreshActivityDuration
			if moreWater {
				length = WellMoreDuration
			}
			actor.SourceActivity = &SourceActivity{
				Kind:      SourceActivityRefresh,
				ObjectID:  objID,
				StartedAt: now,
				Until:     now.Add(length),
				Repeat:    true,
			}
			w.emit(&SourceActivityStarted{
				ActorID:  actorID,
				ObjectID: objID,
				Kind:     SourceActivityRefresh,
				Until:    actor.SourceActivity.Until,
				At:       now,
			})
		}
		return true
	case SourceActivityHarvest:
		objID, obj, row := findGatherableObjectNear(w, actor)
		if row == nil || objID != act.ObjectID || obj.OwnedByOther(actorID) {
			return false
		}
		kind, ok := resolveItemKind(w, string(row.GatherItem))
		if !ok {
			return false
		}
		// LLM-843: the withered-bush omen. A bush with fruit on it is found withered
		// on the stem: nothing is picked, and the bush is stripped to regrow as it
		// would after any picking. Wells and other unlimited sources are never bushes.
		// Nor is a tree that is being felled, or a store, which would lose a year's corn.
		if !row.IsStore() && row.IsFinite() && *row.AvailableQuantity > 0 && !obj.HasTag(TagWell) && kind != LogItemKind &&
			takeArmedOmen(w, OmenWitheredBush, actorID, now) {
			drawDownStock(row, *row.AvailableQuantity, now)
			refreshObjectBerryState(w, obj, now)
			w.emit(&SourceActivityCompleted{
				ActorID:        actorID,
				ObjectID:       act.ObjectID,
				Kind:           act.Kind,
				Item:           kind,
				SourceDepleted: true,
				SourceName:     sourceActivityObjectName(w, obj),
				Omen:           OmenWitheredBush,
				At:             now,
			})
			noticeOmen(w, OmenWitheredBush, actor, actorID, now)
			return true
		}
		// A tree takes two windows (felling.go): at the end of the first it falls, and he
		// goes on to cut it up. The client hears no end between the two, as between two
		// drinks at a well.
		if kind == LogItemKind && !act.CuttingUp && row.IsFinite() && *row.AvailableQuantity > 0 {
			if obj.Felled() {
				return false // somebody else has felled it under his axe
			}
			if fellTree(w, obj, now) {
				// Whoever else was chopping at it is done: there is no trunk to chop. So the
				// client sees one man at a tree that falls, the one who cuts it up.
				var others []*Actor // first all of them: an end is told to subscribers, who may touch w.Actors
				for _, other := range w.Actors {
					if act := other.SourceActivity; act != nil && act.Kind == SourceActivityHarvest && act.ObjectID == objID {
						others = append(others, other)
					}
				}
				for _, other := range others {
					abandonSourceActivity(w, other, now)
				}
				actor.SourceActivity = &SourceActivity{
					Kind:      SourceActivityHarvest,
					ObjectID:  objID,
					StartedAt: now,
					Until:     now.Add(CuttingUpDuration),
					Qty:       act.Qty,
					CuttingUp: true,
				}
				w.emit(&SourceActivityStarted{
					ActorID:  actorID,
					ObjectID: objID,
					Kind:     SourceActivityHarvest,
					Until:    actor.SourceActivity.Until,
					At:       now,
				})
				return true
			}
		}
		// Stock may have drained during the window: ErrGatherableDepleted is a
		// benign nothing-harvested completion (clamped to empty), so swallow it
		// — but surface any OTHER failure (e.g. inventory overflow) rather than
		// losing it silently. Either way no effect landed, so don't emit completion.
		res, err := applyGatherMint(w, actor, objID, obj, row, kind, act.Qty, now)
		if err != nil {
			if !errors.Is(err, ErrGatherableDepleted) {
				log.Printf("sim/source_activity: harvest completion failed for %q at %q: %v", actorID, objID, err)
			}
			return false
		}
		// LLM-843: water drawn at a well may taste of iron — scene only.
		var omen OmenKind
		if obj.HasTag(TagWell) && takeArmedOmen(w, OmenFoulWell, actorID, now) {
			omen = OmenFoulWell
		}
		w.emit(&SourceActivityCompleted{
			ActorID:        actorID,
			ObjectID:       act.ObjectID,
			Kind:           act.Kind,
			Item:           res.Item,
			Qty:            res.Qty,
			SourceDepleted: res.SourceDepleted,
			FromStore:      row.IsStore(),
			SourceName:     res.SourceName,
			Continues:      false, // harvest never auto-repeats
			Omen:           omen,
			At:             now,
		})
		if omen != "" {
			noticeOmen(w, omen, actor, actorID, now)
		}
		return true
	case SourceActivityMilk:
		return completeMilking(w, actorID, actor, act, now)
	case SourceActivityStoke:
		// LLM-412: the stoke lands — the fire is fed. Bound to the object the
		// window BEGAN at (act.ObjectID), for exactly the LLM-287 reason the
		// repair completion is: StartStoke validated responsibility,
		// co-location, and fuel at start AND consumed the firewood, and a
		// hired stoker's job can settle inside the window — a paid-for stoke
		// must land regardless of the hire's admin lifecycle. IsHearth is the
		// cheap sanity guard against an object untagged mid-window. Qty
		// carries the wood consumed at start.
		hearth := w.VillageObjects[act.ObjectID]
		if hearth == nil || !IsHearth(hearth) {
			return false
		}
		if act.TownWood {
			if act.Qty = min(act.Qty, w.Environment.TownWood); act.Qty <= 0 {
				return false
			}
			addTownWood(w, -act.Qty)
		}
		StokeFireOn(hearth, act.Qty, now, w.Settings.HearthBurnMinutesPerWood, w.Settings.HearthMaxBankMinutes)
		// LLM-843: the cold-hearth omen is set against the hearth's OWNER, whoever
		// stokes it. The wood is spent and the fire catches, then sinks: it burns
		// only omenHearthGutter from now.
		var omen OmenKind
		if takeArmedOmen(w, OmenColdHearth, hearth.OwnerActorID, now) {
			omen = OmenColdHearth
			if gutter := now.Add(omenHearthGutter); hearth.HearthLitUntil.After(gutter) {
				hearth.HearthLitUntil = gutter
			}
		}
		// LLM-1224: clients draw a lit hearth (chimney smoke); tell them how
		// long this one now burns, after any omen has cut it short.
		w.emit(&HearthChanged{ObjectID: hearth.ID, LitUntil: hearth.HearthLitUntil, At: now})
		w.emit(&SourceActivityCompleted{
			ActorID:    actorID,
			ObjectID:   act.ObjectID,
			Kind:       act.Kind,
			Qty:        act.Qty,
			SourceName: sourceActivityObjectName(w, hearth),
			Continues:  false,
			Omen:       omen,
			At:         now,
		})
		if omen != "" {
			noticeOmen(w, omen, actor, hearth.OwnerActorID, now)
		}
		return true
	case SourceActivityBake:
		// LLM-454: the evening bake lands. For the session INITIATOR the shared
		// household batch mints — flour consumed HERE, not at start, so a restart
		// mid-bake forfeits nothing; a joiner just finishes the evening's work with
		// no batch of its own (minted == 0). Bound to the home the window began at
		// (act.ObjectID == the home structure id, shared under the WORK-342 id bridge).
		minted, flour := completeHomeBake(w, actorID, actor, StructureID(act.ObjectID))
		// LLM-843: the flat-bread omen takes a batch that landed — the flour is
		// spent and the loaves that just minted are not fit to eat.
		var omen OmenKind
		if minted > 0 && takeArmedOmen(w, OmenFlatBread, actorID, now) {
			omen = OmenFlatBread
			actor.Goods.Spend(BakeBreadItem, minted)
			minted = 0
		}
		w.emit(&SourceActivityCompleted{
			ActorID:    actorID,
			ObjectID:   act.ObjectID,
			Kind:       act.Kind,
			Item:       BakeBreadItem,
			Qty:        minted,
			Flour:      flour,
			SourceName: sourceActivityObjectName(w, w.VillageObjects[act.ObjectID]),
			Continues:  false,
			Omen:       omen,
			At:         now,
		})
		if omen != "" {
			noticeOmen(w, omen, actor, actorID, now)
		}
		return true
	case SourceActivityRepair:
		// LLM-118 (owner), LLM-271 (hired worker): the mending lands — wear cleared,
		// the stall trades again. Wear=0 re-arms the owner's edge-triggered warrant
		// for the next threshold crossing.
		//
		// Bind the reset to the object the window BEGAN at (act.ObjectID). StartRepair
		// already validated responsibility, co-location, wear, and nails at start AND
		// consumed the nails, so a mend the worker started and paid for must land —
		// completion is not the place to re-litigate who may mend. The move-cancel
		// belt aborts the window if the mender walks off, so a surviving window means
		// they stayed put; IsWearableStall is a cheap sanity guard against an object
		// that stopped being a business mid-window (owner/tag cleared).
		//
		// Was: re-resolve via WearableStallToMend(actorID), which requires the actor
		// to STILL be Working the hire. When a hired worker's job settled inside the
		// short repair window — the COMMON path, since a hired hand is only woken to
		// mend at the tail of the stint — the settle cleared the Working offer,
		// WearableStallToMend returned nil, and the reset was skipped: nails spent, no
		// mend. That tear is why the hired repair never once mended a stall in the
		// wild despite passing every unit/golden test (none drove the mend across the
		// labor settle).
		stall := w.VillageObjects[act.ObjectID]
		// Public works (LLM-654, LLM-675): a town repair lands the town's repair —
		// the site back in use, the bounty paid from the chest. It always returns
		// here: falling through would reset a business keeper's wear for free.
		if act.PublicWorks {
			_, landed := landPublicWorksRepair(w, actorID, actor, act, now)
			return landed
		}
		// LLM-1092: the wright's paid repair lands against its order — nails
		// drawn now, the balance collected, the order delivered.
		if act.IsWrightJob() {
			return landWrightJob(w, actor, act, now)
		}
		if stall == nil || !IsWearableStall(stall) {
			return false
		}
		setBusinessWear(w, stall, 0, now)
		// The owner (or his hand) mended it, so an open repair order from the
		// wright has no job left: close it with a full refund rather than let the
		// owner's coin sit until the order lapses.
		closeWrightOrdersNoLongerNeeded(w, stall.OwnerActorID, CapabilityBusinessRepair, now)
		w.emit(&SourceActivityCompleted{
			ActorID:    actorID,
			ObjectID:   act.ObjectID,
			Kind:       act.Kind,
			SourceName: sourceActivityObjectName(w, stall),
			Continues:  false,
			At:         now,
		})
		return true
	case SourceActivityPitch, SourceActivityStrike:
		return landCampBeat(w, actor, act, now)
	case SourceActivityService:
		// LLM-1092: the wright's equipment-service job inside the business.
		return landWrightJob(w, actor, act, now)
	}
	return false // a kind with no case lands nothing
}

// shouldRepeatRefresh reports whether an eat/drink in place should immediately
// continue: the source carries a FINITE, need-bearing, in-stock row whose need
// the actor still feels. This is the "keep eating until full or empty" loop
// (LLM-55) — a bush is eaten berry-by-berry while the eater stays put. Finite by
// design: an infinite rest spot keeps its arrival + dwell behavior, and a well has
// shouldDrinkOn.
func shouldRepeatRefresh(actor *Actor, obj *VillageObject) bool {
	if actor == nil || obj == nil {
		return false
	}
	// Object-level: a bite applies the WHOLE object's refresh (every row) and
	// decrements each finite supply, so the eat repeats while ANY finite,
	// need-bearing row still has stock and a need the actor still feels.
	for _, r := range obj.Refreshes {
		if r == nil {
			continue
		}
		// >= 0 skips need-increasing rows AND yield-only (Amount == 0); the
		// schema forbids Amount > 0, but the predicate states the contract
		// (need-bearing = Amount < 0) outright.
		if r.Amount >= 0 || !r.IsFinite() {
			continue
		}
		if *r.AvailableQuantity <= 0 { // IsFinite guarantees AvailableQuantity != nil
			continue // picked clean
		}
		if _, known := FindNeed(r.Attribute); !known {
			continue
		}
		if actor.Needs[r.Attribute] > 0 {
			return true // still in need and stock remains → eat again
		}
	}
	return false
}

// shouldDrinkOn reports whether somebody who just drank at a well takes another
// drink (LLM-1694): the well still gives (objectHasInStockBurstRowFor, false at a
// broken one), and they are still thirsty. Every drink eases the thirst, so it ends
// by itself; a walk ends it sooner (commands_move.go). Another need that the place
// eases does not keep them there.
func shouldDrinkOn(actor *Actor, obj *VillageObject) bool {
	return actor != nil && obj.IsWell() && actor.Needs["thirst"] > 0 && objectHasInStockBurstRowFor(obj, "thirst")
}

// completeDueSourceActivities lands every activity whose Until has passed as of
// now and clears the window; returns how many completed. A free function taking
// now explicitly (mirrors regenObjectRefresh) so the ticker drives it with the
// wall clock while tests drive it with a chosen instant. Collects the due ids in
// a first pass, applies in a second — applyCompletedSourceActivity emits
// (ItemGathered, SourceActivityCompleted) whose subscribers run inline and may
// touch w.Actors, so the apply must not run while ranging that map.
func completeDueSourceActivities(w *World, now time.Time) int {
	var due []ActorID
	for id, a := range w.Actors {
		if a.SourceActivity != nil && !a.SourceActivity.Until.After(now) {
			due = append(due, id)
		}
	}
	completed := 0
	for _, id := range due {
		if completeIfDue(w, id, w.Actors[id], now) {
			completed++
		}
	}
	return completed
}

// completeIfDue lands + clears the actor's activity if it has expired as of now,
// returning whether it did. The shared "finish one window" primitive: the sweep
// calls it per due actor (so the count reflects activities actually applied, not
// merely scanned), and the START gates call it to self-heal a finished-but-not-
// yet-swept window instead of treating it as still busy.
//
// A player's stepped repair (LLM-690) never lands here: its Until is the idle
// deadline, so reaching it means the player stopped playing — the window is
// given up and the site freed for a hand. It still counts as cleared.
func completeIfDue(w *World, actorID ActorID, actor *Actor, now time.Time) bool {
	if actor == nil || actor.SourceActivity == nil || actor.SourceActivity.Until.After(now) {
		return false
	}
	if actor.SourceActivity.isPCRepair() {
		act := abandonSourceActivity(w, actor, now)
		log.Printf("sim/damage: %q gave up mending %s after %d of %d steps — idle", actorID, act.ObjectID, act.StepsDone, act.Steps)
		return true
	}
	act := actor.SourceActivity
	actor.SourceActivity = nil // clear before applying; the effect re-resolves off live state
	if !applyCompletedSourceActivity(w, actorID, actor, act, now) {
		// Nothing landed (the source moved, the stall stopped being one, a
		// harvest minted nothing, the site was mended some other way), so no
		// completion went out. The window is closed all the same: tell the
		// client, or its activity marker and work animation (LLM-691) stay up.
		w.emit(&SourceActivityCancelled{ActorID: actorID, ObjectID: act.ObjectID, AnimalID: act.AnimalID, Kind: act.Kind, At: now})
	}
	return true
}

// abandonSourceActivity clears the actor's in-flight window without landing it
// and emits SourceActivityCancelled, so a client showing the work gets a
// terminal event. Returns the abandoned window, or nil when there was none.
// The committed-move abandon (commands_move.go) is the same shape plus the
// shared-bake teardown, which only a move can need.
func abandonSourceActivity(w *World, actor *Actor, now time.Time) *SourceActivity {
	act := actor.SourceActivity
	if act == nil {
		return nil
	}
	actor.SourceActivity = nil
	w.emit(&SourceActivityCancelled{
		ActorID:  actor.ID,
		ObjectID: act.ObjectID,
		AnimalID: act.AnimalID,
		Kind:     act.Kind,
		At:       now,
	})
	undoCampWork(w, actor, act, now)
	return act
}

// landPublicWorksRepair lands a finished town repair: completePublicWorksRepair
// mends the site and pays the bounty agreed at start, then the completion event
// goes out — and, for a player (LLM-690), their own private completion line.
// Called with the window already cleared.
func landPublicWorksRepair(w *World, actorID ActorID, actor *Actor, act *SourceActivity, now time.Time) (paid int, landed bool) {
	site := w.VillageObjects[act.ObjectID]
	kind := PublicWorksKind(site)
	name := sourceActivityObjectName(w, site)
	paid, landed = completePublicWorksRepair(w, actor, site, act.Bounty, now)
	if !landed {
		// Mended some other way mid-window: no work landed, nothing paid,
		// and no "you finish mending it" beat to tell.
		log.Printf("sim/damage: %q's repair of %s ended with nothing left to mend", actorID, act.ObjectID)
		return 0, false
	}
	w.emit(&SourceActivityCompleted{
		ActorID:     actorID,
		ObjectID:    act.ObjectID,
		Kind:        act.Kind,
		Qty:         paid,
		SourceName:  name,
		PublicWorks: true,
		SiteKind:    kind,
		At:          now,
	})
	if actor.Kind == KindPC {
		w.emit(&PCRepairNarrated{
			ActorID:  actorID,
			ObjectID: act.ObjectID,
			Text:     PublicWorksCompletionNarration(kind, name, paid),
			Paid:     paid,
			At:       now,
		})
	}
	// LLM-1048: the mender stands on the mended well's pin. The arrival drink was
	// skipped because the well was broken then, and move_to there is now a no-op,
	// so no arrival will ever start it. Start it here, exactly as an arrival
	// would. Both callers clear the repair window before this, so the drink
	// window is free to open; a site with no refresh rows starts nothing.
	startRefreshHere(w, actorID, actor, act.ObjectID, now)
	return paid, true
}

// SourceActivityTickerInterval is how often RunSourceActivityTicker wakes. One
// second is fine-grained relative to the few-second durations — the worst-case
// completion lands within a second of its target — and a once-per-second scan of
// the actor set is trivially cheap.
const SourceActivityTickerInterval = time.Second

// SourceActivityCompletedWarrantReason captures the NPC completion beat for a
// finished timed eat/drink/harvest (LLM-69). Minted by the handlers-side
// SourceActivityCompleted subscriber onto the actor's reactor warrant list so
// the next-tick perception surfaces the cue — "you finish gathering; you now
// have 3 blueberries in your pack" — closing the loop the consume-at-source
// feature (LLM-54..57) left open on the NPC side. Mirrors DwellEndedWarrantReason:
// NarrationText is pre-rendered at the subscriber so render-time work stays
// cheap, and DedupDiscriminator returns 0 (lifecycle-stamp posture — each
// completion is 1:1 with its triggering sweep, so there's nothing to dedup, and
// (Kind, 0) bypass keeps unrelated completions from collapsing).
type SourceActivityCompletedWarrantReason struct {
	ActivityKind  SourceActivityKind
	Item          ItemKind
	Qty           int
	Attribute     NeedKey
	SourceName    string
	NarrationText string
}

func (SourceActivityCompletedWarrantReason) isWarrantReason()           {}
func (SourceActivityCompletedWarrantReason) Kind() WarrantKind          { return WarrantKindSourceActivityDone }
func (SourceActivityCompletedWarrantReason) DedupDiscriminator() uint64 { return 0 }

// StoreTakeNarration is the line for goods taken from a store, such as the corn crib
// (LLM-1654): how much he took, and whether that was the last. It does not say that the store
// is bare and grows back, as for a bush.
func StoreTakeNarration(kinds map[ItemKind]*ItemKindDef, item ItemKind, qty int, storeName string, emptied bool) string {
	if qty <= 0 || item == "" {
		return ""
	}
	from := ""
	if storeName != "" {
		from = " from " + WithDefiniteArticle(storeName)
	}
	line := fmt.Sprintf("You take %s%s", countGood(kinds, item, qty), from)
	if emptied {
		return line + ", and nothing is left in it."
	}
	return line + "."
}

// SourceActivityCompletionNarration returns the felt-language self-perception
// line for a finished source activity (LLM-69), the SourceActivity sibling of
// DwellCompletionNarration. Harvest names the yield (the forage-to-sell closing
// signal); refresh reads the eased need. sourceName is the resolved object
// display name; an empty name drops the "at X" clause. Returns "" for an
// unhandled combination so the subscriber skips the warrant (matching the dwell
// empty-narration posture) rather than minting the vague fallback line. kinds is the
// item catalog, for the words of the yield ("3 jugs of milk").
func SourceActivityCompletionNarration(kinds map[ItemKind]*ItemKindDef, kind SourceActivityKind, item ItemKind, qty int, attribute NeedKey, sourceName string, sourceDepleted bool) string {
	at := ""
	if sourceName != "" {
		at = " at " + sourceName
	}
	switch kind {
	case SourceActivityHarvest:
		if qty <= 0 {
			return ""
		}
		yield := "what you gathered"
		if item != "" {
			yield = countGood(kinds, item, qty)
		}
		if item == LogItemKind {
			tree := "the tree"
			if sourceName != "" {
				tree = WithDefiniteArticle(sourceName)
			}
			return fmt.Sprintf("You fell %s and cut it up; only the stump is left, and a new tree will grow there in time. You now have %s more to carry.", tree, yield)
		}
		if sourceDepleted {
			// LLM-175: gather picks a finite source clean (LLM-87), so name the
			// emptiness — and that it regrows — outright. In the wild a weak model
			// re-fired gather at an already-picked bush because nothing told it the
			// source was spent; making "it's bare now" legible removes that bait and
			// keeps a later tick from treating the bare bush as still pickable.
			taken := "all " + yield
			switch {
			case item == "":
				taken = "all"
			case qty == 1:
				taken = "the " + yield // "all 1 blueberry" is no English
			}
			return fmt.Sprintf("You finish gathering%s; you take %s it had — it's bare now and will grow back in time. You now have %s in your pack.", at, taken, yield)
		}
		return fmt.Sprintf("You finish gathering%s; you now have %s in your pack.", at, yield)
	case SourceActivityMilk:
		if qty <= 0 {
			return ""
		}
		if sourceName == "" {
			sourceName = "the cow"
		}
		return fmt.Sprintf("You finish milking %s; you now have %d more %s in your pail.", sourceName, qty, goodNoun(kinds, item, qty))
	case SourceActivityRefresh:
		switch attribute {
		case "hunger":
			return fmt.Sprintf("You finish eating%s; the gnawing eases.", at)
		case "thirst":
			return fmt.Sprintf("You finish drinking%s; the dryness fades.", at)
		case "tiredness":
			return fmt.Sprintf("You finish resting%s; the weariness eases.", at)
		}
	case SourceActivityRepair:
		return "You finish mending your stall; it is sound again."
	case SourceActivityStoke:
		if sourceName != "" {
			return fmt.Sprintf("You feed the fire at %s; it catches and burns strong, and the room warms.", sourceName)
		}
		return "You feed the fire; it catches and burns strong, and the room warms."
	case SourceActivityBake:
		// LLM-454: the initiator's landing beat, naming the loaves so the model knows
		// what it has to share; a joiner lands qty 0 and gets no beat. The "more than
		// you'll eat yourself" line is a quiet nudge to share, not an imperative
		// (scenes, not stats — the household's presence renders separately).
		if qty <= 0 {
			return ""
		}
		unit := "loaves"
		if qty == 1 {
			unit = "loaf"
		}
		return fmt.Sprintf("You draw the bread from the oven — %d %s, warm and fragrant. There is more here than you'll eat yourself tonight.", qty, unit)
	case SourceActivityPitch:
		return "Your tent stands, the fire ring laid before it — your camp is made."
	case SourceActivityStrike:
		return "You strike your tent and roll it into your pack."
	}
	return ""
}

// sourceActivityObjectName resolves obj's display name for a completion beat —
// the object's own override, falling back to the asset catalog name. Mirrors the
// name resolution in StartHarvest / applyGatherMint so every source-activity
// surface names a source the same way.
func sourceActivityObjectName(w *World, obj *VillageObject) string {
	if obj == nil {
		return ""
	}
	catalogName := ""
	if a := w.Assets[obj.AssetID]; a != nil {
		catalogName = a.Name
	}
	return obj.EffectiveDisplayName(catalogName)
}

// sourceActivityWireLabel resolves objID's display label for the player-facing
// npc_source_activity_changed frame (LLM-441): structures-first, then village
// objects, using DisplayName only (no catalog fallback). This deliberately
// mirrors httpapi.sourceActivityLabel (the AgentDTO snapshot) and
// perception.resolveDwellPinLabel (the LLM-440 observer line) EXACTLY — same
// lookup order, same field — so the live tooltip, a mid-window reconnect, and
// the NPC perception annotation all name a repair's business identically and
// can't drift. "" when the id resolves to neither, so the client renders the
// place-less "Mending". (Distinct from sourceActivityObjectName, whose
// EffectiveDisplayName catalog fallback is right for the completion narration
// but would diverge from the DisplayName-only snapshot/perception labels here.)
func sourceActivityWireLabel(w *World, objID VillageObjectID) string {
	if objID == "" {
		return ""
	}
	if st := w.Structures[StructureID(objID)]; st != nil && st.DisplayName != "" {
		return st.DisplayName
	}
	if obj := w.VillageObjects[objID]; obj != nil {
		return obj.OwnName()
	}
	return ""
}

// primaryRefreshNeed returns the first need-bearing, applicable refresh need an
// in-place eat/drink at obj eases — the attribute that drives the standing
// busy-state verb ("eating" vs "drinking") in perception (LLM-69). Mirrors the
// per-row skips in hasApplicableRefreshRow (yield-only Amount==0, unknown
// attribute, depleted finite stock). Returns "" when none applies.
func primaryRefreshNeed(obj *VillageObject) NeedKey {
	if obj == nil || obj.Damaged() {
		return ""
	}
	for _, r := range obj.Refreshes {
		if r == nil || r.Amount == 0 {
			continue
		}
		if _, known := FindNeed(r.Attribute); !known {
			continue
		}
		if r.IsFinite() && *r.AvailableQuantity <= 0 {
			continue
		}
		return r.Attribute
	}
	return ""
}

// RunSourceActivityTicker owns the completion-sweep goroutine. Wakes every
// SourceActivityTickerInterval and submits completeDueSourceActivities. Same
// time.NewTicker idiom as RunObjectRefreshRegen / RunNeedsTicker.
func RunSourceActivityTicker(ctx context.Context, w *World) {
	t := time.NewTicker(SourceActivityTickerInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.beatTicker("source_activity")
			_, err := w.SendContext(ctx, Command{Fn: func(world *World) (any, error) {
				return completeDueSourceActivities(world, time.Now().UTC()), nil
			}})
			if err != nil && ctx.Err() == nil {
				log.Printf("sim/source_activity: completion tick failed: %v", err)
			}
		}
	}
}
