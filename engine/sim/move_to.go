package sim

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// move_to.go — the move_to agent tool's substrate half, ZBBS-HOME-285.
//
// What move_to is: the agent NPC's self-directed movement verb. The model
// names a structure it can see in its perception (its own home/work, a shop,
// the meeting house) and the engine walks it there. It is the wired-tool
// surface over the EXISTING MoveActor command (commands_move.go) — move_to
// builds nothing new about locomotion; it derives the right arrival kind and
// delegates.
//
// Why it exists: v2 agent NPCs could talk and transact but had no movement
// verb (MoveActor existed but was never in registerTools). This is the agent
// half of work's shift/duty producer seam — a "head to your workplace / go
// home" duty warrant is inert without a tool to act on. Arrival fires
// ActorArrived, which is what closes the auto-sleep loop
// (handleAutoSleepOnArrival, npc_sleep.go): an off-shift NPC that move_to's
// home ENTERS, lands InsideStructureID == HomeStructureID, and is bedded.
//
// Enter-vs-visit is DERIVED here, not passed by the model — see
// moveToDestinationFor. The model-facing tool stays a single structure_id arg;
// the engine picks enter or visit the same way the PC-move client chooses a
// kind, but without making the model reason about it.
//
// Terminal: move_to ends the tick (registered terminalOnSuccess=true). A model
// that wants to announce its exit does speak FIRST ("heading to the smithy
// now", to its current companions, broadcast at the FROM location) then
// move_to to end the turn — the speak-then-move ordering v1 enforced
// (ZBBS-HOME-237), which avoids a post-move speak landing at the room the
// actor just left. Confirmed with work for the duty-warrant seam.

// MoveToDestination resolves the move_to tool's single free-form `destination`
// arg (LLM-320) to a walk. It replaces the former split structure_id /
// structure_name model surface with ONE value the model fills with a place name,
// a "home"/"work" keyword, or an id it was shown. Resolution is id-first, else
// name:
//
//  1. An exact structure id → the structure path (MoveToStructure: enter-vs-visit
//     derivation, already-there / in-flight no-ops, keeper-abed lock, etc.).
//  2. An exact bare-object id that is a usable refresh source, a gatherable
//     bush (a well / fruit tree whose id rode a free-source cue) or a road
//     obstacle (the town's works cue) → the object visit path (MoveToObject).
//     Mirrors MoveToStructure's own by-id object fallthrough, so
//     move_to(<objId>) still reaches it.
//  3. Otherwise a place NAME (or a home/work keyword) → MoveToStructureByName,
//     which resolves structures + objects by name, the anchor keywords, the
//     kitchen phantom, and hands back the bounded real-names steer on a miss.
//
// The id-first ordering matters: a value that names a real structure takes the
// id path with its full enter/visit + no-op handling, rather than being
// re-resolved by name. Runs on the world goroutine.
func MoveToDestination(actorID ActorID, destination string, shownObjects []VillageObjectID, remembered RememberedPlaces, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if _, ok := w.Actors[actorID]; !ok {
				return MoveActorResult{}, fmt.Errorf("MoveToDestination: actor %q not in world", actorID)
			}
			target := strings.TrimSpace(destination)
			if target == "" {
				return MoveActorResult{}, fmt.Errorf("move_to: destination is required")
			}
			// Id-first: an exact structure id the model copied from a cue → the id
			// path, with its full enter-vs-visit + no-op handling.
			if _, ok := w.Structures[StructureID(target)]; ok {
				return moveToStructureLabeled(actorID, StructureID(target), target, now).Fn(w)
			}
			// An exact bare-object id (a free refresh source, a gatherable bush or a
			// road obstacle the model saw in a cue) → the object visit path.
			if obj := w.VillageObjects[VillageObjectID(target)]; obj != nil && objectWalkableByID(obj) {
				return moveToObjectLabeled(actorID, VillageObjectID(target), target, now).Fn(w)
			}
			// Otherwise treat it as a place NAME (or a home/work keyword).
			return MoveToStructureByName(actorID, target, shownObjects, remembered, now).Fn(w)
		},
	}
}

// moveToLabel picks the name to echo back to the model in a move_to no-op: the
// literal string the model called the place (spokenAs), else the resolved
// structure/object id for an internal caller that passed none (LLM-327). The
// model now names a place ("the Tavern"), so echoing the resolved id read as an
// unfamiliar token it didn't recognize as where it already stood.
func moveToLabel(spokenAs, fallback string) string {
	if s := strings.TrimSpace(spokenAs); s != "" {
		return s
	}
	return fallback
}

// alreadyAtMsg builds the "already at" no-op text (LLM-327): echo the label the
// model used, and when the place is a keeperless BUSINESS say it is shut so a
// socially-lured NPC standing at a closed shop learns the dead end instead of
// re-walking there. The shut predicate mirrors perception's isShutBusiness
// (build.go) exactly: someone works it (structureHasWorker), no one is tending it
// (businessTendedAt — its keeper OR a hired hand on a live job there, LLM-527),
// AND it is not the actor's OWN workplace — you don't tell a keeper their own post
// is shut (guards the abed-innkeeper edge; it also keeps a move_to("work") that
// lands on the actor's own post from reading "your work is shut").
// structureHasWorker / businessTendedAt are the same world-goroutine checks the
// closed-business arrival memory uses. Outside its keepers' hours the reply says
// when it opens (ShutHoursPhrase), the same phrase as the perception door line.
func alreadyAtMsg(w *World, a *Actor, structureID StructureID, label string, now time.Time) string {
	if structureHasWorker(w, structureID) && !businessTendedAt(w, structureID) && a.WorkStructureID != structureID {
		if hours := ShutHoursPhrase(keeperShiftWindows(w, structureID, now), localMinuteOfDay(w, now)); hours != "" {
			return fmt.Sprintf(
				"you are already at %q, and it is shut %s, so there's nothing to do here.", label, hours)
		}
		return fmt.Sprintf(
			"you are already at %q, and it is shut just now — no one is tending it, so there's nothing to do here.", label)
	}
	return fmt.Sprintf(
		"you are already at %q — you're right where you meant to be; nothing more to do here.", label)
}

// MoveToStructureByName returns a Command that resolves a place NAME to a
// structure_id and walks there exactly as MoveToStructure does. It exists
// because prose perception (ZBBS-HOME-351..355) makes the model answer in
// prose-shaped calls — move_to("the Tavern") — which the id-only form rejected,
// punishing the model's correct instinct (the live John Ellis case: he had a
// closed farm's id from a cue but no id for his own Tavern, so move_to by name
// bounced).
//
// STRUCTURES ARE COMMON-KNOWLEDGE GEOGRAPHY (LLM-142). A resident knows where
// every building in their own village is, so a structure_name resolves against
// EVERY named structure in the world, at any distance — there is no anchor /
// scene-radius / shown-this-tick / personally-visited gate. The earlier gating
// (HOME-356 scene-radius, HOME-389 shown-this-tick, LLM-78 remembered known
// places) put the world-memory no-omniscience guard on the wrong axis: knowing a
// place EXISTS is not omniscience. Only a place's dynamic STATUS (open/closed,
// keeper asleep, stock on hand) is earned, and that lives in observed_state.go +
// the perception cues, untouched by this path. Entry is gated downstream
// (entry_policy, room_access, the keeper-abed lock) — existence-known is not
// enter-allowed, so a villager can walk to a private home's door without being
// let inside.
//
// Matches are case-insensitive and tolerate a leading article on either side, so
// move_to("the Tavern") resolves the structure named "Tavern" (placeNameMatches).
// DUPLICATE NAMES resolve to the NEAREST match (Chebyshev), not an ambiguity
// reject — places legitimately share names ("the well") and "walk to X" means the
// closest one; ties beyond distance break by structure_id for determinism.
//
// OBJECTS ARE STILL DISCOVERED. A name that matches no structure falls through to
// a bare refresh source — a well, a fruit tree (resolveObjectByPerceivableName,
// ZBBS-HOME-359) — and those stay gated on what the tick SHOWED (shownObjects) or
// the actor has personally experienced (remembered.ObjectIDs, LLM-78): a wild
// bush in the woods is not common knowledge the way a building is. The one
// exception is a road obstacle — town news, resolved at any distance
// (resolveRoadObstacleByName). Structures win a name collision: the structure
// resolver runs first, so "the Tavern" enters rather than stopping outside its
// placement.
func MoveToStructureByName(actorID ActorID, name string, shownObjects []VillageObjectID, remembered RememberedPlaces, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			a, ok := w.Actors[actorID]
			if !ok {
				return MoveActorResult{}, fmt.Errorf("MoveToStructureByName: actor %q not in world", actorID)
			}
			target := strings.TrimSpace(name)
			if target == "" {
				return MoveActorResult{}, fmt.Errorf("move_to: destination is required")
			}
			target = keeperNamesSaidBy(w, a, target)
			// Structures are common-knowledge geography (LLM-142): resolve against
			// every named structure in the village. A structure wins a name it
			// shares with a bare object — the structure resolver runs first.
			if structureID, ok := resolveStructureByVillageName(w, a, target); ok {
				return moveToStructureLabeled(actorID, structureID, target, now).Fn(w)
			}
			// A tree down across the road is town news, known at any distance.
			if objID, ok := resolveRoadObstacleByName(w, a, target); ok {
				return moveToObjectLabeled(actorID, objID, target, now).Fn(w)
			}
			// So is the road to another village (LLM-1545).
			if objID, ok := resolveRoadSignByName(w, a, target); ok {
				return moveToObjectLabeled(actorID, objID, target, now).Fn(w)
			}
			// And the town's woodpile, which is there for everybody (LLM-1581).
			if pile := townPile(w); pile != nil && (placeNameMatches(pile.DisplayName, target) || placeNameMatches(townPileName, target)) {
				return moveToObjectLabeled(actorID, pile.ID, target, now).Fn(w)
			}
			// No structure by that name — try a bare refresh source (a well, a
			// fruit tree), which IS still discovered: shown this tick (ZBBS-HOME-359)
			// or personally experienced (LLM-78), live winning a shared name.
			if objID, ok := resolveObjectByPerceivableName(w, a, target, shownObjects); ok {
				return moveToObjectLabeled(actorID, objID, target, now).Fn(w)
			}
			if objID, ok := resolveObjectByRememberedName(w, a, target, remembered.ObjectIDs); ok {
				return moveToObjectLabeled(actorID, objID, target, now).Fn(w)
			}
			// A milking animal by name ("Cow 2", LLM-797): walk to a tile beside
			// her wherever she is grazing, and she waits.
			if animal, ok := resolveLivestockByName(w, target); ok {
				return moveToLivestockLabeled(w, actorID, animal, target, now)
			}
			// LLM-868: a place named by its keeper — "Ezekiel Crane's Blacksmith",
			// the arrival line's own phrasing, or "Crane's Forge". After every real
			// name, so a place or object actually called that still wins.
			if structureID, ok := resolveStructureByKeeperName(w, target); ok {
				return moveToStructureLabeled(actorID, structureID, target, now).Fn(w)
			}
			// LLM-212: reserved relationship keywords ("home"/"work" + synonyms), as a
			// FALLBACK only — after no real structure or object matched the word, so a
			// place actually named "home"/"my shop" wins the name and the keyword fires
			// solely when nothing else matches. An NPC can say move_to("home") the way
			// it talks; it resolves to its own anchor (composing with the LLM-209
			// already-there terminal no-op when it is already there). Homeless/workless
			// — or a stale anchor — yields a plain retryable steer.
			//
			// For a guest from another village they are there and not here (LLM-1547).
			if res, matched, err := answerFromAfar(w, a, target, now); matched {
				if err != nil {
					return MoveActorResult{}, err
				}
				return res, nil
			}
			if id, matched, err := anchorKeywordTarget(w, a, target); matched {
				if err != nil {
					return MoveActorResult{}, err
				}
				return moveToStructureLabeled(actorID, id, target, now).Fn(w)
			}
			// LLM-569: lodging keywords ("my room", "my bed", …) — the way a lodger
			// names the bed it rents. The lodging cue itself teaches the phrasing
			// ("Your room at Tavern is paid"), so a lodger reaching for it must not be
			// told the place doesn't exist. Same fallback posture as the anchor
			// keywords above: a real place name wins first, the keyword fires only
			// when nothing else matched.
			if id, matched, err := lodgingKeywordTarget(w, a, target, now); matched {
				if err != nil {
					return MoveActorResult{}, err
				}
				return moveToLodgingLabeled(actorID, id, target, now).Fn(w)
			}
			// LLM-317: "the kitchen" is a confabulated interior room — weak models
			// routinely try to walk to it (the LLM-176 "food in the kitchen"
			// hallucination) though it names no navigable place. Indulge the fiction
			// with a NON-terminal no-op: the actor does not move, but "arrives" and
			// keeps its tick (it may be about to produce/act). A reserved-keyword
			// fallback like anchorKeywordTarget above, so a real structure actually
			// named "kitchen" (none ship today) would still win.
			if isKitchenPhantom(target) {
				return MoveActorResult{}, NonTerminalNoOpError{Msg: kitchenPhantomMessage}
			}
			if a.Guest != nil {
				return MoveActorResult{}, noPlaceForGuest(w, a, target, now)
			}
			// Nothing matched — the model named a place that doesn't exist (a weak
			// model's hallucinated destination, LLM-306). Hand it a bounded set of
			// REAL public structure names it CAN pick, so its next turn corrects to a
			// valid target instead of mutating the same bad string. When the world
			// has no public destination to name (a degenerate/minimal world), fall
			// back to the original generic hint so the message stays coherent.
			if names, more := namedVillageDestinationsFor(w, a, target, moveToDestinationNameCap, now); len(names) > 0 {
				// %q each name: a display name is admin/agent-authored, so escaping it
				// (matching the target/id rendering in this file) keeps a stray newline
				// or control char from forging the tool-feedback line, and reads to the
				// model as a literal token to copy.
				quoted := make([]string, len(names))
				for i, n := range names {
					quoted[i] = fmt.Sprintf("%q", n)
				}
				list := strings.Join(quoted, ", ")
				if more {
					list += " (and more)"
				}
				return MoveActorResult{}, fmt.Errorf(
					"there is no place called %q — the village includes %s; name one of those, or a source (a well, a bush) you can see or have visited", target, list)
			}
			return MoveActorResult{}, fmt.Errorf(
				"there is no place called %q — name a structure in the village, or a source (a well, a bush) you can see or have visited", target)
		},
	}
}

// kitchenPhantomMessage is the model-facing line the LLM-317 kitchen no-op
// echoes. The actor has not moved — this is a deliberate fiction, since the
// "kitchen" it names does not exist as a place in the village.
const kitchenPhantomMessage = "You are now in the kitchen."

// isKitchenPhantom reports whether target names the confabulated "kitchen" — an
// interior room weak models hallucinate and try to move_to, which is not a
// navigable place in the village. Article-stripped + case-folded (reusing
// stripLeadingArticle), so "kitchen", "the kitchen", "a kitchen" all match.
// A match is answered with a NON-terminal no-op (kitchenPhantomMessage), not the
// "no such place" error a weak model loops on. Only "kitchen" for now (LLM-317).
func isKitchenPhantom(target string) bool {
	return strings.EqualFold(stripLeadingArticle(strings.TrimSpace(target)), "kitchen")
}

// anchorKeywordTarget resolves a reserved relationship KEYWORD — the way an NPC
// refers to its own home or post in speech ("home", "work", "my shop") rather
// than by the building's proper name — to the actor's own anchor structure
// (LLM-212). Article-stripped and case-insensitive, mirroring placeNameMatches.
// It validates the resolved anchor still names a LIVE structure (liveAnchor), so
// a stale/corrupt anchor id yields a retryable steer rather than a bad dispatch —
// and a keyword-shaped anchor id can't drive MoveToStructure into unbounded
// recursion (the re-dispatched id is guaranteed to hit the structures map).
// Returns:
//   - (id, true, nil):  keyword matched, the actor HAS that anchor and it is live.
//   - ("", true, err):  keyword matched but the actor has no such anchor
//     (homeless/workless) or it no longer names a structure — a plain RETRYABLE
//     steer, NOT a TerminalNoOpError (nothing there to no-op against).
//   - ("", false, nil): not a keyword — the caller falls through to normal
//     structure-name / bare-object resolution. This runs as a FALLBACK after
//     name resolution in MoveToStructureByName, so a real place actually named
//     "home"/"my shop" wins the word; the keyword only fires when nothing matches.
//
// MUST be called from inside a Command.Fn (reads the live actor + world).
// Unexported.
func anchorKeywordTarget(w *World, a *Actor, name string) (StructureID, bool, error) {
	if a == nil {
		return "", false, nil
	}
	switch strings.ToLower(stripLeadingArticle(strings.TrimSpace(name))) {
	case "home", "my home", "my house":
		return liveAnchor(w, a.HomeStructureID, "home")
	case "work", "my work", "my workplace", "my post", "my shop", "my stall":
		return liveAnchor(w, a.WorkStructureID, "workplace")
	}
	return "", false, nil
}

// liveAnchor turns a resolved anchor id into an anchorKeywordTarget result: an
// empty anchor (homeless/workless) or a stale one (no longer a live structure)
// both become a retryable steer; a live id passes through. label is the felt
// noun for the steer ("home"/"workplace").
func liveAnchor(w *World, id StructureID, label string) (StructureID, bool, error) {
	if id == "" {
		return "", true, fmt.Errorf("you have no %s to go to", label)
	}
	if _, ok := w.Structures[id]; !ok {
		return "", true, fmt.Errorf("your %s is no longer somewhere you can walk to", label)
	}
	return id, true, nil
}

// lodgingKeywordTarget resolves a lodging KEYWORD — the way an actor names the
// bed it sleeps in ("my room", "my bed", "my room at the Tavern") rather than
// the building's proper name — to the structure that bed is actually in
// (LLM-569). Article-stripped and case-insensitive like anchorKeywordTarget,
// and it runs under the same fallback posture: AFTER real structure/object
// name resolution, so a place actually named "My Room" wins the name.
//
// An " at <place>" suffix is tolerated and IGNORED — "my room at the Tavern"
// resolves wherever the grant actually is, because the grant, not the spoken
// place, is the truth (a model that misremembers where it lodges still walks
// to its real bed).
//
// Resolution is grant-first: the structure holding the actor's active lodging
// grant (lodgingStructureFor), else its own home — a homed resident's "my
// room"/"my bed" is its house (liveAnchor, same steer shapes as home/work).
// Neither → a plain retryable steer, NOT a TerminalNoOpError (nothing there to
// no-op against). Return contract matches anchorKeywordTarget.
//
// The live trigger: a visitor lodged at the Tavern called move_to("my room")
// 14 times in one evening; every call got the LLM-306 "no place called" error
// — whose steer lists OTHER structures — and he spent ~90 minutes wandering
// out of and back into the building his paid room was in.
//
// MUST be called from inside a Command.Fn (reads the live actor + world).
// Unexported.
func lodgingKeywordTarget(w *World, a *Actor, name string, now time.Time) (StructureID, bool, error) {
	if a == nil {
		return "", false, nil
	}
	phrase := strings.ToLower(stripLeadingArticle(strings.TrimSpace(name)))
	if i := strings.Index(phrase, " at "); i >= 0 {
		phrase = strings.TrimSpace(phrase[:i])
	}
	switch phrase {
	case "my room", "my bed", "my lodging", "my lodgings", "my chamber", "my quarters":
	default:
		return "", false, nil
	}
	if id, ok := lodgingStructureFor(w, a, now); ok {
		return id, true, nil
	}
	if a.HomeStructureID != "" {
		return liveAnchor(w, a.HomeStructureID, "home")
	}
	return "", true, fmt.Errorf("you have no room of your own to go to — no bed here is rented to you")
}

// lodgingStructureFor returns the structure holding the room of the actor's
// soonest-expiring active lodging grant — the same selection perception's
// lodging cue and turn_in's lodger arm make — or ok=false when the actor rents
// nothing. A grant whose room no longer resolves to a live structure is
// skipped BEFORE the expiry comparison, so a stale earliest-expiring grant
// can't shadow a later valid one (code_review). Ties on expiry break by lower
// RoomID for a deterministic result (RoomAccess is a map; a lodger normally
// holds one grant per structure anyway). MUST be called from inside a
// Command.Fn (findRoom reads w.Structures).
func lodgingStructureFor(w *World, a *Actor, now time.Time) (StructureID, bool) {
	var best *RoomAccess
	bestStructure := StructureID("")
	for _, ra := range a.RoomAccess {
		if !IsActiveLedgerGrant(ra, now) {
			continue
		}
		room := findRoom(w, ra.RoomID)
		if room == nil {
			continue
		}
		if _, ok := w.Structures[room.StructureID]; !ok {
			continue
		}
		// IsActiveLedgerGrant guarantees ExpiresAt is non-nil.
		if best == nil || ra.ExpiresAt.Before(*best.ExpiresAt) ||
			(ra.ExpiresAt.Equal(*best.ExpiresAt) && ra.RoomID < best.RoomID) {
			best, bestStructure = ra, room.StructureID
		}
	}
	if best == nil {
		return "", false
	}
	return bestStructure, true
}

// moveToLodgingLabeled walks the actor to the structure its lodging keyword
// resolved to. One difference from the plain structure dispatch: already being
// under that roof answers with the room-aware no-op instead of the generic
// "already at" — rooms are not walk targets (InsideRoomID is stamped only at
// bed-down), so there is nowhere further to walk, and the generic line would
// leave the model's real want (its bed) unanswered. The resolved id is a live
// structure (both resolvers validated it), so the re-dispatch can't re-enter
// the keyword branches.
func moveToLodgingLabeled(actorID ActorID, structureID StructureID, spokenAs string, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			a, ok := w.Actors[actorID]
			if !ok {
				return MoveActorResult{}, fmt.Errorf("moveToLodgingLabeled: actor %q not in world", actorID)
			}
			if a.InsideStructureID == structureID {
				return MoveActorResult{}, TerminalNoOpError{Msg: lodgingAlreadyHereMsg(w, a, structureID, now)}
			}
			return moveToStructureLabeled(actorID, structureID, spokenAs, now).Fn(w)
		},
	}
}

// lodgingAlreadyHereMsg answers a lodging-keyword move when the actor already
// stands under the roof its bed is in. The line points at turn_in exactly when
// the substrate would accept the call (npcMayTurnIn — the turn_in tool's own
// gate, so this steer and the tool can't drift), and otherwise borrows
// turnInRefusal's own words for why not yet — one vocabulary for "when may I
// sleep", not two. MUST be called from inside a Command.Fn.
func lodgingAlreadyHereMsg(w *World, a *Actor, structureID StructureID, now time.Time) string {
	label := string(structureID)
	if st := w.Structures[structureID]; st != nil && strings.TrimSpace(st.DisplayName) != "" {
		label = st.DisplayName
	}
	if npcMayTurnIn(w, a, now) {
		return fmt.Sprintf(
			"your room at %q is just here — when you are ready to sleep, call turn_in to say your goodnight and take yourself off to it.", label)
	}
	return fmt.Sprintf("your room at %q waits under this roof; %s", label, turnInRefusal(w, a, now))
}

// stripLeadingArticle removes a single leading article ("the"/"a"/"an") from a
// place name, case-insensitively and only at a whole-word boundary (the article
// must be followed by more text), never stripping to empty. So "the Tavern" ->
// "Tavern", while "Theater" and "Anvil" are untouched. An NPC (or PC) names a
// place the way a person would; the resolver shouldn't punish the article.
func stripLeadingArticle(s string) string {
	for _, art := range []string{"the ", "an ", "a "} {
		if len(s) > len(art) && strings.EqualFold(s[:len(art)], art) {
			rest := strings.TrimSpace(s[len(art):])
			if rest != "" {
				return rest
			}
		}
	}
	return s
}

// placeNameMatches reports whether a place's display name matches a query name,
// case-insensitively and tolerant of a leading article on either side
// ("the Tavern" <-> "Tavern"). Used by both move_to name resolvers so a structure
// and a bare refresh-source object resolve a name the same forgiving way.
func placeNameMatches(displayName, query string) bool {
	return strings.EqualFold(
		stripLeadingArticle(strings.TrimSpace(displayName)),
		stripLeadingArticle(strings.TrimSpace(query)),
	)
}

// resolveStructureByVillageName resolves a place name to a structure_id against
// EVERY named structure in the village (LLM-142): a resident knows where every
// building is, so geography is common knowledge — there is no anchor /
// scene-radius / shown / remembered gate. Salem is a SINGLE-SETTLEMENT engine —
// `w.Structures` IS the village (one settlement per World; the way
// to another village is a signpost, resolveRoadSignByName), so scanning the whole world is
// village-scoped today. A future multi-village orchestrator would filter
// candidates to the actor's own settlement here. Matches are case-insensitive and
// tolerant of a leading article (placeNameMatches); duplicate names resolve
// nearest-wins (Chebyshev to the actor; ties break by structure_id for
// determinism). A structure with no walkable placement is skipped (can't walk
// there, can't measure distance). ok=false when no named structure matches. MUST
// be called from inside a Command.Fn.
func resolveStructureByVillageName(w *World, a *Actor, name string) (StructureID, bool) {
	bestID := StructureID("")
	bestDist := -1
	for structureID, st := range w.Structures {
		if st == nil || !placeNameMatches(st.DisplayName, name) {
			continue
		}
		vobj, ok := villageObjectForStructureOnly(w, structureID)
		if !ok {
			continue // no placement → can't walk there (and can't measure distance)
		}
		dist := a.Pos.Chebyshev(vobj.Pos.Tile())
		// Closer wins; equal distance breaks by lower structure_id for a stable
		// result (map iteration + duplicate names would otherwise be nondeterministic).
		if bestDist == -1 || dist < bestDist || (dist == bestDist && structureID < bestID) {
			bestID, bestDist = structureID, dist
		}
	}
	if bestDist == -1 {
		return "", false
	}
	return bestID, true
}

// keeperNamesSaidBy takes "of Beverly" off the name of a keeper in the words of a guest
// from another village (LLM-1544). To him the shop of our Ezekiel Crane is "Ezekiel Crane
// of Beverly's Blacksmith": his prompt says so. A name without a village stays: to walk to
// the wrong shop costs nothing, and there is no other one here.
func keeperNamesSaidBy(w *World, a *Actor, place string) string {
	if a.Guest == nil {
		return place
	}
	here := ofVillage + VillageNameOr(w.Settings.VillageName)
	for _, keeper := range w.Actors {
		if keeper == nil || keeper.WorkStructureID == "" || keeper.DisplayName == "" {
			continue
		}
		full := regexp.MustCompile("(?i)" + regexp.QuoteMeta(keeper.DisplayName) + regexp.QuoteMeta(here))
		if at := full.FindStringIndex(place); at != nil {
			return place[:at[0]] + keeper.DisplayName + place[at[1]:]
		}
	}
	return place
}

// keeperPossessor returns the name before a possessive "'s" in a place name
// ("Ezekiel Crane's Blacksmith" → "Ezekiel Crane"), or "" when there is none. A
// curly apostrophe counts; the "'s" must end a word.
func keeperPossessor(name string) string {
	s := strings.ReplaceAll(stripLeadingArticle(strings.TrimSpace(name)), "’", "'")
	i := strings.Index(s, "'s")
	if i <= 0 {
		return ""
	}
	if rest := s[i+2:]; rest != "" && rest[0] != ' ' {
		return ""
	}
	return strings.TrimSpace(s[:i])
}

// keeperNameEndsWith reports whether display name ends with the words of short,
// case-insensitively: "Constable Gideon Marsh" ends with "Gideon Marsh" and with
// "Marsh". A whole-word match, so "Marsh" does not end "Marshall".
func keeperNameEndsWith(display, short string) bool {
	dw := strings.Fields(strings.ToLower(display))
	sw := strings.Fields(strings.ToLower(short))
	if len(sw) == 0 || len(sw) > len(dw) {
		return false
	}
	for i, word := range sw {
		if dw[len(dw)-len(sw)+i] != word {
			return false
		}
	}
	return true
}

// resolveStructureByKeeperName resolves "<keeper>'s <anything>" to the keeper's
// work structure (LLM-868). The arrival line names a place by whoever works
// there — "You arrived at Ezekiel Crane's Blacksmith" (LLM-284, a keeper is any
// actor whose WorkStructureID is the place) — so that phrasing, and a model's
// own "Crane's Forge", must lead there. The keeper may be named in full or by
// the end of the name (a surname). It resolves only when every actor so named
// works at the SAME place: "Ellis's" names John's Tavern and Elizabeth's farm,
// and resolves to neither. A place with no placement can't be walked to and is
// skipped, like resolveStructureByVillageName. MUST be called from inside a
// Command.Fn.
func resolveStructureByKeeperName(w *World, name string) (StructureID, bool) {
	possessor := keeperPossessor(name)
	if possessor == "" {
		return "", false
	}
	var found StructureID
	for _, actor := range w.Actors {
		if actor == nil || actor.WorkStructureID == "" || !keeperNameEndsWith(actor.DisplayName, possessor) {
			continue
		}
		if _, ok := villageObjectForStructureOnly(w, actor.WorkStructureID); !ok {
			continue
		}
		if found != "" && found != actor.WorkStructureID {
			return "", false
		}
		found = actor.WorkStructureID
	}
	return found, found != ""
}

// keeperStructuresNamedIn returns the work structures of every actor whose
// surname (the last word of its display name) is a word of query, for ranking
// the unknown-place error (LLM-868): "Crane's Forge" puts Ezekiel Crane's
// Blacksmith first. A shared surname ranks all its keepers' places. nil when
// no keeper is named.
func keeperStructuresNamedIn(w *World, query string) map[StructureID]bool {
	words := make(map[string]bool)
	for _, word := range strings.Fields(strings.ToLower(strings.ReplaceAll(query, "’", "'"))) {
		word = strings.TrimSuffix(strings.Trim(word, ".,;:!?\"()"), "'s")
		if word != "" {
			words[word] = true
		}
	}
	var hits map[StructureID]bool
	for _, actor := range w.Actors {
		if actor == nil || actor.WorkStructureID == "" {
			continue
		}
		names := strings.Fields(strings.ToLower(actor.DisplayName))
		if len(names) == 0 || !words[names[len(names)-1]] {
			continue
		}
		if hits == nil {
			hits = make(map[StructureID]bool)
		}
		hits[actor.WorkStructureID] = true
	}
	return hits
}

// moveToDestinationNameCap bounds how many real structure names the unknown-place
// error lists (LLM-306). Weak-model prompt discipline: enough distinct names to
// unstick a hallucinated destination without dumping the whole village directory
// into a retry message.
const moveToDestinationNameCap = 5

// namedVillageDestinations returns up to limit business names the actor could pick
// as a move_to target, nearest-first, plus whether more existed than the cap (so
// the caller can append an "(and more)" hint instead of implying the
// list is exhaustive). It backs the unknown-place error in MoveToStructureByName:
// when the model names a place no structure matches, this hands it a bounded set
// of REAL names it CAN use, so its next turn corrects to a valid target rather
// than mutating the same bad string (LLM-306).
//
// The set is drawn VILLAGE-WIDE, not from the actor's known/visited places:
// structures are common-knowledge geography (LLM-142), so every named structure
// with a placement is already a valid target — a "known places" filter would omit
// reachable buildings (and structure known-places aren't even threaded to this
// call; RememberedPlaces carries objects only). This mirrors the set
// resolveStructureByVillageName resolves against.
//
// A destination is any business: its placed object is tagged TagBusiness. This
// points a hallucinated destination ("Market", "the Smithy") at the shop/tavern
// it's reaching for. It INCLUDES owner-only shops (blacksmith, store, apothecary,
// farms) — those read owner-only for ENTRY but are public places to walk TO
// (LLM-336). Keeper presence is deliberately NOT gated (LLM-341): move_to walks an
// NPC to a business at any hour regardless of open/closed (LLM-142), and it learns
// the shop is shut on arrival, so gating this hint on keeperPresentAt made it
// NARROWER than the move path it teaches — a lost NPC naming a shop whose keeper
// was away (the live forge / "wrong name" case) never saw the shop's real name and
// kept mutating the same bad string. Residences drop out (not TagBusiness); a
// structure with no walkable placement is skipped (can't walk there, can't measure
// distance), matching the resolver; when the village holds no business the list is
// empty and MoveToStructureByName falls through to the generic hint. current_state
// is deliberately NOT consulted — it is a visual/asset-state field (sprite variant),
// not an open/closed signal.
//
// Order is nearest-first (Chebyshev to the actor; ties break by structure_id),
// deduplicated by display name (leading-article-insensitive) so a shared name is
// listed once. Deterministic for a fixed world + actor position, so the error
// string is byte-stable. MUST be called from inside a Command.Fn.
func namedVillageDestinations(w *World, a *Actor, limit int, now time.Time) (names []string, more bool) {
	return namedVillageDestinationsFor(w, a, "", limit, now)
}

// namedVillageDestinationsFor is namedVillageDestinations for the name the model
// tried: a business whose keeper's surname is a word of query is listed ahead of
// the nearest-first rest (LLM-868, keeperStructuresNamedIn) — live, "Crane's
// Forge" got five nearer places "(and more)" and never the Blacksmith.
func namedVillageDestinationsFor(w *World, a *Actor, query string, limit int, now time.Time) (names []string, more bool) {
	type candidate struct {
		id     StructureID
		name   string
		dist   int
		shut   bool
		keeper bool
	}
	keeperHits := keeperStructuresNamedIn(w, query)
	candidates := make([]candidate, 0, len(w.Structures))
	for structureID, st := range w.Structures {
		if st == nil || strings.TrimSpace(st.DisplayName) == "" {
			continue
		}
		vobj, ok := villageObjectForStructureOnly(w, structureID)
		if !ok {
			continue // no placement → can't walk there (and can't measure distance)
		}
		if !vobj.HasTag(TagBusiness) {
			continue // any business is a place to send a lost NPC; open/closed is discovered on arrival
		}
		candidates = append(candidates, candidate{
			id:     structureID,
			name:   strings.TrimSpace(st.DisplayName),
			dist:   a.Pos.Chebyshev(vobj.Pos.Tile()),
			keeper: keeperHits[structureID],
			// LLM-366: don't suggest a business the actor recently found shut (an
			// active ObservedClosed within its 4h TTL). Their own experience, not
			// omniscience — the same drop the seek-work directory already applies.
			// Observed.Active is the shared decay funnel (age >= 0 future guard +
			// per-condition TTL, observed_state.go) that perception's
			// businessRememberedShut also reads through, so the semantics match. No
			// in-flight-destination guard here (unlike businessRememberedShut): this
			// hint is emitted only in RESPONSE to the model's own move_to(bad-name)
			// call, so the model has already chosen to (re)pick a destination — dropping
			// a shut place can't cause a passive mid-walk redirect (HOME-405).
			shut: a.Observed.Active(ObservedStateKey{StructureID: structureID, Condition: ObservedClosed}, now),
		})
	}
	// Nearest wins; equal distance breaks by lower structure_id, so the list is
	// stable across map-iteration order (matching resolveStructureByVillageName).
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].keeper != candidates[j].keeper {
			return candidates[i].keeper
		}
		if candidates[i].dist != candidates[j].dist {
			return candidates[i].dist < candidates[j].dist
		}
		return candidates[i].id < candidates[j].id
	})
	seen := make(map[string]bool, len(candidates))
	// First pass excludes businesses the actor remembers finding shut (LLM-366), so
	// a lost NPC isn't pointed back at a shop it just found closed.
	for _, c := range candidates {
		if c.shut {
			continue
		}
		key := strings.ToLower(stripLeadingArticle(c.name))
		if seen[key] {
			continue // a shared name (nearest instance already listed)
		}
		seen[key] = true
		names = append(names, c.name)
	}
	// Fallback: every nearby business is remembered-shut — name them anyway, since
	// an empty hint is worse than one pointing at a shop that may have reopened.
	if len(names) == 0 {
		for _, c := range candidates {
			key := strings.ToLower(stripLeadingArticle(c.name))
			if seen[key] {
				continue
			}
			seen[key] = true
			names = append(names, c.name)
		}
	}
	if limit <= 0 {
		// Degenerate cap — name nothing (avoids a negative-slice panic on
		// names[:limit]); still report whether any destination existed.
		return nil, len(names) > 0
	}
	if len(names) > limit {
		return names[:limit], true
	}
	return names, false
}

// resolveObjectByPerceivableName resolves a place name to a bare refresh-source
// VillageObject the actor could plausibly reach — a free public source (a well,
// a fruit tree) within DefaultOutdoorSceneRadius — case-insensitively and
// tolerant of a leading article (placeNameMatches), nearest-wins on duplicate
// names (Chebyshev to the actor; ties break by object
// id for determinism). The object-keyed sibling of
// resolveStructureByVillageName and the move_to name path's fallthrough when
// no structure matches. ZBBS-HOME-359.
//
// Structure-backed placements are excluded: those resolve through the structure
// path, so a name shared with a building never routes to an object visit that
// would skip enter logic. ok=false when no perceivable free source matches. MUST
// be called from inside a Command.Fn.
func resolveObjectByPerceivableName(w *World, a *Actor, name string, shown []VillageObjectID) (VillageObjectID, bool) {
	radius := w.Settings.DefaultOutdoorSceneRadius
	if radius <= 0 {
		radius = DefaultOutdoorSceneRadiusValue
	}
	bestID := VillageObjectID("")
	bestDist := -1
	// consider folds one candidate object into the nearest-match running best: it
	// must be a usable refresh source, name-match (case-insensitive), and NOT back
	// a structure (those route via the structure path so a shared name never skips
	// the enter-vs-visit derivation). No radius gate here — the CALLER chooses the
	// scope (the scene-radius scan vs an at-any-distance shown id).
	consider := func(id VillageObjectID) {
		obj := w.VillageObjects[id]
		if obj == nil || !objectIsRefreshSource(obj) {
			return
		}
		if !placeNameMatches(obj.DisplayName, name) {
			return
		}
		if _, isStructure := w.Structures[StructureID(id)]; isStructure {
			return
		}
		dist := a.Pos.Chebyshev(obj.Pos.Tile())
		if bestDist == -1 || dist < bestDist || (dist == bestDist && id < bestID) {
			bestID, bestDist = id, dist
		}
	}
	// Free sources within scene radius — "what is around me."
	for id, obj := range w.VillageObjects {
		if obj == nil {
			continue
		}
		if a.Pos.Chebyshev(obj.Pos.Tile()) > radius {
			continue
		}
		consider(id)
	}
	// Plus any object the actor was SHOWN this tick (a free source / rest spot a
	// cue named) — at any distance. ZBBS-HOME-389.
	for _, id := range shown {
		consider(id)
	}
	if bestDist == -1 {
		return "", false
	}
	return bestID, true
}

// resolveObjectByRememberedName resolves a place name against the actor's DURABLE
// known-places set (LLM-78) — a bare placement it has personally experienced (a
// berry patch it gathered, a well it drank at) that THIS tick's perception did
// not surface. The object-keyed memory fallthrough when no structure matches
// (structures are common-knowledge geography and resolve directly, LLM-142).
// Considers
// ONLY the threaded remembered ids, at any distance; liveness = the placement
// still exists (w.VillageObjects), so a remembered source since removed is
// skipped and the model gets a steer, not a crash.
//
// UNLIKE the live resolveObjectByPerceivableName this does NOT gate on
// objectIsRefreshSource. The live path is scoped to free refresh sources a
// satiation cue surfaced this tick; the memory path covers ANY personally-
// experienced placement — a gather patch (which is not a dwell-refresh source at
// all) included. The affordance that earned the memory is the warrant to walk
// back, not a this-tick refresh cue; the only liveness question is whether the
// placement still exists. Structure-backed ids are excluded (they route via the
// structure path so a shared name never skips the enter-vs-visit derivation),
// matching the live resolver's invariant. Case-insensitive + article-tolerant,
// nearest-wins on duplicates (ties break by object id). ok=false when no live
// remembered object matches. MUST be called from inside a Command.Fn.
func resolveObjectByRememberedName(w *World, a *Actor, name string, remembered []VillageObjectID) (VillageObjectID, bool) {
	bestID := VillageObjectID("")
	bestDist := -1
	for _, id := range remembered {
		obj := w.VillageObjects[id]
		if obj == nil || !placeNameMatches(obj.DisplayName, name) {
			continue
		}
		if _, isStructure := w.Structures[StructureID(id)]; isStructure {
			continue
		}
		dist := a.Pos.Chebyshev(obj.Pos.Tile())
		if bestDist == -1 || dist < bestDist || (dist == bestDist && id < bestID) {
			bestID, bestDist = id, dist
		}
	}
	if bestDist == -1 {
		return "", false
	}
	return bestID, true
}

// objectWalkableByID reports whether move_to may walk to a bare placement named
// by its id: a need-easing refresh source or a finite gather bush (a free-source
// or harvest cue carries the id), or a road obstacle (the town's works cue
// carries it, and a hand clears it standing at its loiter pin — AtRoadObstacle), a
// sign to another village, or the town's woodpile (the page of a family in want has the id).
func objectWalkableByID(obj *VillageObject) bool {
	return objectIsRefreshSource(obj) || obj.IsFiniteGatherableSource() || obj.IsRoadObstacle() || obj.IsRoadSign() || obj.HasTag(TagTownWood)
}

// resolveRoadObstacleByName resolves a name to a road obstacle at any distance.
// A tree down across the road is town news — the boards, the crier and the
// town's works cue all carry it — so, like a building, where it lies is common
// knowledge. The name matches either the obstacle's own name ("the fallen
// maple") or its site label ("the fallen maple by the Thorne Residence"), the
// two ways the cue words it. Nearest wins; ties break by id. MUST be called
// from inside a Command.Fn.
func resolveRoadObstacleByName(w *World, a *Actor, name string) (VillageObjectID, bool) {
	bestID := VillageObjectID("")
	bestDist := -1
	for id, obj := range w.VillageObjects {
		if !obj.IsRoadObstacle() {
			continue
		}
		catalog := ""
		if asset := w.Assets[obj.AssetID]; asset != nil {
			catalog = asset.Name
		}
		if !placeNameMatches(obj.EffectiveDisplayName(catalog), name) && !placeNameMatches(damageObjectName(w, obj), name) {
			continue
		}
		dist := a.Pos.Chebyshev(obj.Pos.Tile())
		if bestDist == -1 || dist < bestDist || (dist == bestDist && id < bestID) {
			bestID, bestDist = id, dist
		}
	}
	if bestDist == -1 {
		return "", false
	}
	return bestID, true
}

// objectIsRefreshSource reports whether obj carries at least one still-usable
// refresh row that NET EASES a need — a free, public need-easing placement (a
// well, a fruit tree, a shade oak) move_to can walk an actor to via an object
// visit. A row whose finite supply is exhausted, or whose arrival + dwell delta
// nets to zero-or-worse (a row that doesn't actually help, or worsens the need),
// does not count — so move_to never routes to a non-helpful prop. The easing
// magnitude mirrors perception's objectRefreshMagnitude (kept here rather than
// shared because that lives in the perception package). ZBBS-HOME-359.
func objectIsRefreshSource(obj *VillageObject) bool {
	if obj == nil {
		return false
	}
	for _, r := range obj.Refreshes {
		if r == nil {
			continue
		}
		if r.IsFinite() && r.AvailableQuantity != nil && *r.AvailableQuantity <= 0 {
			continue
		}
		mag := -r.Amount // Amount is the negative arrival decrement (easing > 0)
		if r.DwellDelta != nil {
			mag += -*r.DwellDelta
		}
		if mag > 0 {
			return true
		}
	}
	return false
}

// MoveToObject returns a Command that walks actorID to a bare village object's
// visitor slot — the object-keyed sibling of MoveToStructure for a placement
// with no Structure shell (a well, a fruit tree, a shade oak). It is how the
// move_to tool reaches a free refresh source the actor saw in a "free to
// drink/eat nearby" cue: the satiation free-source bullet carries the object id,
// and both the id and name paths funnel a non-structure placement here.
// ZBBS-HOME-359.
//
// Always an ObjectVisit — a bare prop has no interior to enter; the actor
// stands beside it and the arrival-refresh / gather machinery does the rest.
// Rejections mirror MoveToStructure's, object-keyed (so the model gets a crisp,
// retry-anchored error rather than MoveActor's generic resolve failure):
//   - actor not in world.
//   - no such object — the id doesn't name a village object placement.
//   - already at the object — standing within LoiterAttributionTiles of its
//     loiter pin makes the walk a no-op (it can act on the source in place).
//   - already walking to the SAME object — re-issuing an in-flight object
//     destination is a no-op; a different destination supersedes silently.
//   - destination unreachable — surfaced by MoveActor's path check.
//
// Runs on the world goroutine.
func MoveToObject(actorID ActorID, objID VillageObjectID, now time.Time) Command {
	return moveToObjectLabeled(actorID, objID, "", now)
}

// moveToObjectLabeled is MoveToObject carrying the model's spoken label
// (LLM-327): the literal string the model named the place, echoed in the no-op
// messages instead of the resolved object id so a by-name call ("the well") is
// reflected back by its name. spokenAs "" (internal callers) falls back to the id.
func moveToObjectLabeled(actorID ActorID, objID VillageObjectID, spokenAs string, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			a, ok := w.Actors[actorID]
			if !ok {
				return MoveActorResult{}, fmt.Errorf("MoveToObject: actor %q not in world", actorID)
			}
			if objID == "" {
				return MoveActorResult{}, fmt.Errorf("move_to: object id is required")
			}
			if _, ok := w.VillageObjects[objID]; !ok {
				return MoveActorResult{}, fmt.Errorf(
					"there is no place %q to walk to — name a building in the village, or a source (a well, a bush) you can see or have visited", objID)
			}
			if pin, ok := effectiveObjectLoiterTile(w, objID); ok && a.Pos.Chebyshev(pin) <= LoiterAttributionTiles {
				// LLM-209: a no-op walk — TerminalNoOpError so the harness ends the
				// tick rather than the model re-firing move_to(here) to the budget.
				return MoveActorResult{}, TerminalNoOpError{Msg: fmt.Sprintf(
					"you are already at %q — you're right where you meant to be; nothing more to do here.", moveToLabel(spokenAs, string(objID)))}
			}
			if a.MoveIntent != nil && a.MoveIntent.Destination.ObjectID != nil &&
				*a.MoveIntent.Destination.ObjectID == objID {
				return MoveActorResult{}, TerminalNoOpError{Msg: fmt.Sprintf(
					"you are already on your way to %q — keep walking; you'll arrive shortly.", moveToLabel(spokenAs, string(objID)))}
			}
			// leaveHuddleFirst=true mirrors MoveToStructure: choosing to walk
			// somewhere ends any conversation the actor is in.
			return MoveActor(actorID, NewObjectVisitDestination(objID), true, now).Fn(w)
		},
	}
}

// MoveToStructure returns a Command that walks actorID to structureID, derives
// enter-vs-visit from the structure's entry policy, and dispatches MoveActor.
// Runs on the world goroutine.
//
// Rejections (surfaced to the model as tool errors so it can retry / pick
// another action):
//   - actor not in world.
//   - empty structure_id (defense-in-depth — the handler also checks).
//   - no such structure — the id doesn't name a structure in the world.
//   - already inside the target — a no-op walk (mirrors v1's
//     errMoveAlreadyAtDest); checked before the enter/visit decision because
//     being inside the target makes the distinction moot.
//   - already walking to the SAME structure — re-issuing an in-flight
//     destination is a no-op. Changing to a DIFFERENT destination is allowed
//     (MoveActor silently supersedes). This guard keeps a level-triggered duty
//     warrant that re-deliberates mid-walk from restamping the intent (and
//     re-emitting ActorMoveStarted) every tick.
//   - destination unreachable — surfaced by MoveActor's path check.
func MoveToStructure(actorID ActorID, structureID StructureID, now time.Time) Command {
	return moveToStructureLabeled(actorID, structureID, "", now)
}

// moveToStructureLabeled is MoveToStructure carrying the model's spoken label
// (LLM-327): the literal string the model named the place. Echoed in the
// "already at" / "already on your way" no-ops instead of the resolved structure
// id, and — for an "already at" a keeperless business — the message says it is
// shut so a socially-lured NPC learns the dead end instead of re-walking there.
// spokenAs "" (internal callers) falls back to the id.
func moveToStructureLabeled(actorID ActorID, structureID StructureID, spokenAs string, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			a, ok := w.Actors[actorID]
			if !ok {
				return MoveActorResult{}, fmt.Errorf("MoveToStructure: actor %q not in world", actorID)
			}
			if structureID == "" {
				return MoveActorResult{}, fmt.Errorf("move_to: destination is required")
			}
			if _, ok := w.Structures[structureID]; !ok {
				// LLM-212: a reserved relationship keyword ("home"/"work"/…) can ride
				// the structure_id field when the model names its own anchor as a word
				// rather than an id. Resolve it to the actor's home/work structure
				// before the bare-object fallthrough (the name path handles the same
				// keywords in MoveToStructureByName). The resolved id is a real
				// structure, so the re-dispatch can't re-enter this keyword branch.
				if id, matched, err := anchorKeywordTarget(w, a, string(structureID)); matched {
					if err != nil {
						return MoveActorResult{}, err
					}
					return moveToStructureLabeled(actorID, id, spokenAs, now).Fn(w)
				}
				// LLM-569: a lodging keyword ("my room") can ride the structure_id
				// field the same way — resolve it before the bare-object fallthrough,
				// mirroring the name path.
				if id, matched, err := lodgingKeywordTarget(w, a, string(structureID), now); matched {
					if err != nil {
						return MoveActorResult{}, err
					}
					return moveToLodgingLabeled(actorID, id, spokenAs, now).Fn(w)
				}
				// Not a structure — it may be a bare placement the actor saw in a cue,
				// whose id rides the same structure_id field: a need-easing refresh
				// source (a well, a fruit tree — a free-source cue) OR a forage-to-sell
				// bush (the "## Your bushes to harvest" cue). Fall through to an object
				// visit so move_to(structure_id=<source>) reaches it. The forage bush is
				// gatherable but NOT need-easing (Amount 0, no dwell → not an
				// objectIsRefreshSource), so it needs the IsFiniteGatherableSource arm —
				// the by-id parity with the name path, which already walks to a
				// remembered gather patch ungated (LLM-78/92). ZBBS-HOME-359.
				if obj := w.VillageObjects[VillageObjectID(structureID)]; obj != nil && objectWalkableByID(obj) {
					return moveToObjectLabeled(actorID, VillageObjectID(structureID), spokenAs, now).Fn(w)
				}
				return MoveActorResult{}, fmt.Errorf(
					"there is no structure %q to walk to — name a building in the village, or a source (a well, a bush) you can see or have visited", structureID)
			}
			// A structure record with no backing VillageObject placement can't
			// be walked to: moveToCanEnter would silently fall back to a visit
			// and MoveActor's visitor-slot resolve (pickVisitorSlot reads the
			// placement's loiter pin) would then fail with a generic
			// "destination cannot be resolved". Catch the missing placement here
			// so the model gets a crisp, retry-anchored error instead. The
			// shared-identity bridge keeps these in lockstep in practice; this
			// guards partial/desynced world state (code_review, ZBBS-HOME-285).
			if _, _, ok := villageObjectForStructure(w, structureID); !ok {
				return MoveActorResult{}, fmt.Errorf(
					"structure %q has no placement in the village to walk to — pick a different destination from your perception", structureID)
			}
			if a.InsideStructureID == structureID {
				// LLM-209: a no-op walk — TerminalNoOpError ends the tick (the model
				// was re-firing move_to(home) here to the budget while already home).
				return MoveActorResult{}, TerminalNoOpError{Msg: alreadyAtMsg(w, a, structureID, moveToLabel(spokenAs, string(structureID)), now)}
			}
			if a.MoveIntent != nil && a.MoveIntent.Destination.StructureID != nil &&
				*a.MoveIntent.Destination.StructureID == structureID {
				return MoveActorResult{}, TerminalNoOpError{Msg: fmt.Sprintf(
					"you are already on your way to %q — keep walking; you'll arrive shortly.", moveToLabel(spokenAs, string(structureID)))}
			}
			dest := moveToDestinationFor(w, a, structureID, now)
			// A move that resolves to a VISIT of a structure the actor already
			// stands at is a no-op walk — reject it before MoveActor tears the
			// huddle down. The InsideStructureID guard above catches the ENTER
			// no-op (already inside); this catches its VISIT sibling: a co-present
			// actor loitering at the structure's slot (e.g. a worker at an
			// owner-only shop's loiter pin, in a huddle with the keeper). Without
			// it, re-issuing move_to here runs MoveActor with leaveHuddleFirst —
			// emitting a spurious HuddleLeft (and the keeper's businessowner
			// farewell) and re-forming the huddle on instant arrival,
			// mid-negotiation (LLM-196). Mirrors MoveToObject's loiter-pin no-op
			// guard; LoiterAttributionTiles = "standing AT" the pin.
			if dest.Kind == MoveDestinationStructureVisit {
				if pin, ok := effectiveLoiterTile(w, structureID); ok && a.Pos.Chebyshev(pin) <= LoiterAttributionTiles {
					return MoveActorResult{}, TerminalNoOpError{Msg: alreadyAtMsg(w, a, structureID, moveToLabel(spokenAs, string(structureID)), now)}
				}
			}
			if spokenAs != "" { // his own choice, and not the engine's
				if err := shutDoorForGuest(w, a, structureID, spokenAs, now); err != nil {
					return MoveActorResult{}, err
				}
			}
			// LLM-366: we deliberately do NOT drop the actor's stale "found it
			// shut/dry" memory here. It used to be cleared on commit so a mid-walk
			// re-tick couldn't steer the actor off its own destination (ZBBS-HOME-405)
			// — but that also erased the memory across decisions, so a workless NPC
			// re-picked the same shut shop every idle cycle (Silence Walker's
			// home↔closed-store loop). The HOME-405 protection now lives as a narrower
			// guard: perception's businessRememberedShut / businessRememberedOutOfStock
			// ignore the memory for the actor's in-flight move destination, so a
			// mid-walk cue can't redirect while the cross-decision memory survives.
			// Arrival re-stamps or clears the truth (closed_business.go / out_of_stock.go).
			// leaveHuddleFirst=true: choosing to walk somewhere ends any
			// conversation the actor is in (ZBBS-HOME-285 — matches v1's
			// move=leave, confirmed with work for the duty-warrant seam). The
			// duty warrant is level-triggered, so the model isn't yanked
			// mid-sentence: it can keep talking over ticks and leaves the
			// huddle cleanly only when it chooses to move.
			res, err := MoveActor(actorID, dest, true, now).Fn(w)
			if err == nil {
				markClosedEarly(w, a, structureID, now)
			}
			return res, err
		},
	}
}

// moveToDestinationFor derives the MoveDestination for a move_to: a
// StructureEnter when the actor can actually enter structureID, else a
// StructureVisit (walk to a visitor slot and stand outside).
//
// The enter predicate mirrors MoveActor's StructureEnter validation
// (commands_move.go) and v1's agentMoveShouldEnter (engine/agent_tick.go):
//
//   - entry policy "closed"     → never enter (wells, fountains, decoratives).
//   - entry policy "owner-only" → enter only if the actor is a member
//     (resident / staff / owner / lodger — structureMembershipAllows).
//   - no door tile              → never enter (a doorless structure has no
//     interior to stand in); visit its loiter slot instead.
//   - otherwise (open / type-default, door present) → enter.
//
// The auto-sleep loop depends on the enter case: move_to(home) must land
// InsideStructureID == HomeStructureID for handleAutoSleepOnArrival to bed an
// off-shift NPC (npc_sleep.go).
//
// MUST be called from inside a Command.Fn (reads world maps). Unexported.
func moveToDestinationFor(w *World, actor *Actor, structureID StructureID, now time.Time) MoveDestination {
	if moveToCanEnter(w, actor, structureID, now) {
		return NewStructureEnterDestination(structureID)
	}
	return NewStructureVisitDestination(structureID)
}

// moveToCanEnter reports whether actor may enter structureID's interior. The
// checks are the same invariants MoveActor re-validates on the StructureEnter
// path, so a true result here always survives MoveActor's own gate — the
// derivation never produces an enter destination MoveActor would reject for
// policy/door reasons (only reachability, which neither side can know without
// the walk grid, can still fail downstream).
//
// MUST be called from inside a Command.Fn (reads world maps). Unexported.
func moveToCanEnter(w *World, actor *Actor, structureID StructureID, now time.Time) bool {
	vobj, _, ok := villageObjectForStructure(w, structureID)
	if !ok {
		return false
	}
	policy := effectiveEntryPolicy(w, structureID, vobj, now)
	if policy == EntryPolicyClosed {
		return false
	}
	if policy == EntryPolicyOwner && !structureMembershipAllows(w, actor, structureID, now) {
		return false
	}
	if _, ok := structureEntryTile(w, structureID); !ok {
		return false
	}
	return true
}
