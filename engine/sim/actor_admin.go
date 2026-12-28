package sim

import (
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Admin/editor write commands for NPC metadata — the write half of the editor
// surface whose read half is AgentDTO (ZBBS-HOME-290). Each command mutates the
// live Actor on the world goroutine (the HTTP layer dispatches them through
// adminCommand → World.SendContext, so they're serialized with every other
// world mutation) and emits a client-visible WS event ONLY on an actual change —
// a same-value call is a no-op that emits nothing, mirroring the object editor
// commands in village_object.go. These are the v2 home for v1's
// /api/village/npcs/{id}/{field} PATCH surface (ZBBS-HOME-309).
//
// Scheduler entanglement is handled implicitly: the shift-duty (shift_duty.go)
// ticker is level-triggered — it re-reads the actor's window every tick — so a
// live schedule edit just changes what the next tick evaluates against. There is
// no stored in-flight shift to corrupt.

// ErrActorNotFound is returned when the target actor id is absent, OR when it
// resolves to a PC — PCs are not editable through the NPC editor surface, so
// they're reported as "not found" rather than leaking a separate sentinel the
// editor has no use for.
var ErrActorNotFound = errors.New("actor not found")

// ErrInvalidAgentLink is returned by SetActorAgentLink when the trimmed agent
// identifier is over-length or carries a control character (→ 400).
var ErrInvalidAgentLink = errors.New("invalid agent link")

// ErrStructureNotFound is returned by SetActorHomeStructure / SetActorWorkStructure
// when a non-empty structure id doesn't resolve in World.Structures (→ 404). An
// empty id is valid — it clears the anchor.
var ErrStructureNotFound = errors.New("structure not found")

// ErrStructureNotHabitable is returned by SetActorHomeStructure when the target
// structure's asset has no authored door (→ 422). A doorless structure is a
// valid WORK anchor (its loiter pin is the work post, like a market stall) but
// can never be a HOME: no NPC can walk inside to sleep, homeDestinationFor's
// StructureEnter is rejected outright, and anchoring an NPC to one strands them
// (they can't go home, can't sleep, and needsRestFallback no longer covers them
// once HomeStructureID is set). See LLM-344.
var ErrStructureNotHabitable = errors.New("structure has no door — cannot be a home (no one can enter to sleep)")

// ErrInvalidSchedule is returned by SetActorSchedule when the start/end pair is
// one-sided (exactly one nil) or a bound is outside [0,1439] (→ 400). Both-nil
// is valid (inherit dawn/dusk); start == end is valid (an empty shift window,
// per minuteInShiftWindow).
var ErrInvalidSchedule = errors.New("invalid schedule")

// ErrUnknownAttribute is returned by AddActorAttribute when the slug is empty or
// absent from World.AttributeDefinitions (the actor-assignable catalog) (→ 422).
// Removal does NOT validate against the catalog — a slug no longer in the
// catalog must still be removable.
var ErrUnknownAttribute = errors.New("unknown attribute slug")

// MaxActorDisplayNameLen caps an NPC display name's rune length. Matches the
// village-object cap — both are short client-rendered labels.
const MaxActorDisplayNameLen = 100

// Result types echo the post-mutation value back to the HTTP layer so the route
// can serialize a confirmation body off the world goroutine. Pointer fields are
// fresh copies (copyIntPtr), never aliases of the live Actor's pointers.
type ActorDisplayNameResult struct {
	ID          ActorID
	DisplayName string
}

type ActorAgentResult struct {
	ID       ActorID
	LLMAgent string
}

type ActorStructureResult struct {
	ID          ActorID
	StructureID string
}

type ActorScheduleResult struct {
	ID               ActorID
	ScheduleStartMin *int
	ScheduleEndMin   *int
}

type ActorAttributesResult struct {
	ID         ActorID
	Attributes []string
}

// editableNPC resolves id to an editable NPC actor. A missing actor or a PC
// resolves to ErrActorNotFound (PCs are not editable via this surface). Nor is a guest
// from another village (ErrGuestNotEditable): with an agent of ours he would write into
// the memory of our own man of the same name, and with another name he would be a new
// person to everybody here.
func editableNPC(w *World, id ActorID) (*Actor, error) {
	a, ok := w.Actors[id]
	if !ok || a.Kind == KindPC {
		return nil, ErrActorNotFound
	}
	if a.Guest != nil {
		return nil, ErrGuestNotEditable
	}
	return a, nil
}

// sortedAttributeSlugs returns the actor's attribute keys, sorted — the
// authoritative set the npc_attributes_changed frame carries (the sim-package
// analog of repo/pg's load-side helper of the same intent).
func sortedAttributeSlugs(a *Actor) []string {
	slugs := make([]string, 0, len(a.Attributes))
	for slug := range a.Attributes {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)
	return slugs
}

// SortedAttributeSlugs is the exported view of sortedAttributeSlugs for callers
// outside package sim (the umbilical read handlers in httpapi). Sharing the one
// helper keeps the operator read surface's slug set identical to the set the
// worker routes and the npc_attributes_changed frame emit — they can't drift.
// a must be a live actor (non-nil) — not nil-safe, matching the unexported
// helper; every caller resolves a off world.Actors on the world goroutine first.
// For a valid actor it never returns nil (empty attribute set → non-nil empty
// slice → JSON `[]`).
func SortedAttributeSlugs(a *Actor) []string {
	return sortedAttributeSlugs(a)
}

// validMinuteOfDay reports whether m is a valid minute-of-day [0,1439].
func validMinuteOfDay(m int) bool {
	return m >= 0 && m <= 1439
}

// ErrDisplayNameTaken is returned when a create or rename would give an actor
// a display name another live actor already holds. actor.display_name is
// UNIQUE in the schema; an in-memory duplicate doesn't fail at the mutating
// command — it fails the next CHECKPOINT (SQLSTATE 23505), breaking durability
// for the whole village until someone is renamed. Refused at the door instead
// (LLM-580; → 409 at the HTTP layer).
var ErrDisplayNameTaken = errors.New("display name already in use by another actor")

// SetActorDisplayName sets an NPC's display name. The name is trimmed and must be
// non-empty (an NPC has no catalog-name fallback — unlike a village object — so a
// blank name is rejected), within MaxActorDisplayNameLen, free of control
// characters (else ErrInvalidDisplayName), and not held by another live actor
// (else ErrDisplayNameTaken). Emits NPCDisplayNameChanged only on an actual
// change.
func SetActorDisplayName(id ActorID, name string) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			trimmed := strings.TrimSpace(name)
			if trimmed == "" || utf8.RuneCountInString(trimmed) > MaxActorDisplayNameLen || containsControlChar(trimmed) {
				return nil, ErrInvalidDisplayName
			}
			a, err := editableNPC(w, id)
			if err != nil {
				return nil, err
			}
			if a.DisplayName == trimmed {
				return ActorDisplayNameResult{ID: id, DisplayName: trimmed}, nil
			}
			// Refuse an in-use name at the door (LLM-580). A duplicate doesn't
			// fail HERE — it fails the next CHECKPOINT, killing durability for
			// the whole village until an operator renames someone (the two-
			// "Villager" duck incident, 2026-08-01). Self-collision is
			// impossible — the a.DisplayName == trimmed no-op returned above.
			//
			// Skipped entirely for a NON-driven subject (LLM-586): the
			// actor_display_name_excl constraint's predicate covers only
			// driven rows, so a decorative row is outside the index and may
			// take any name — several ducks all called "Duck" is the point.
			// ActorIsDriven reads the same two columns the predicate names, so
			// this gate cannot drift from it.
			if ActorIsDriven(a) && displayNameInUse(w, trimmed) {
				return nil, ErrDisplayNameTaken
			}
			a.DisplayName = trimmed
			w.emit(&NPCDisplayNameChanged{ActorID: id, DisplayName: trimmed, At: time.Now().UTC()})
			return ActorDisplayNameResult{ID: id, DisplayName: trimmed}, nil
		},
	}
}

// SetActorAgentLink sets (or clears) the llm_memory_agent backing an NPC. An
// empty agent unlinks. A non-empty agent is trimmed and validated for length /
// control characters (ErrInvalidAgentLink); existence of the VA is not checked
// here (the engine has no VA registry — the link is an opaque identifier the
// memory API resolves). Emits NPCAgentChanged only on an actual change.
func SetActorAgentLink(id ActorID, agent string) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			trimmed := strings.TrimSpace(agent)
			if utf8.RuneCountInString(trimmed) > MaxActorDisplayNameLen || containsControlChar(trimmed) {
				return nil, ErrInvalidAgentLink
			}
			a, err := editableNPC(w, id)
			if err != nil {
				return nil, err
			}
			if a.LLMAgent == trimmed {
				return ActorAgentResult{ID: id, LLMAgent: trimmed}, nil
			}
			// LLM-586: linking an agent PROMOTES a decorative into the driven
			// set, which is exactly the population actor_display_name_excl
			// covers — the row moves INTO the constraint's predicate. A
			// decorative is allowed to share a name (several ducks called
			// "Duck", or a duck named after a villager), so the promotion is
			// where that freedom has to be paid for: without this gate,
			// linking a same-named decorative would mint two DRIVEN rows
			// sharing a display_name, which commits fine in memory and then
			// fails the next checkpoint — the LLM-580 durability bug, reached
			// by a new path. Refuse at the door instead, as create and rename
			// already do.
			// Tested on ActorIsDriven, not Kind: the question is whether this
			// row is about to ENTER the constraint's predicate, and the
			// predicate is written in these columns. `a.LoginUsername` cannot
			// be set here (CreatePC is the only writer and it mints a fresh
			// KindPC actor), so a currently-undriven actor gaining an agent is
			// the only promotion that exists — but reading the columns means a
			// future second promotion path is covered without remembering to
			// update this line.
			if !ActorIsDriven(a) && trimmed != "" && displayNameInUse(w, a.DisplayName) {
				return nil, ErrDisplayNameTaken
			}
			a.LLMAgent = trimmed
			// Live Kind reclassify for the one provably safe case (LLM-579,
			// same proof as ProvisionWorker): a KindDecorative actor has never
			// ticked, so no in-flight reaction can race the flip. This keeps
			// the editor's place-then-link flow bringing an NPC online without
			// a restart now that CreateNPC births agentless actors as
			// decorative. Every other transition (relink, unlink) still waits
			// for the next DB load — relinking a TICKING actor's Kind live
			// could let a reaction dispatched outside this command apply
			// against the new link (see ErrActorNotProvisionable).
			if a.Kind == KindDecorative && trimmed != "" {
				a.Kind = ClassifyActorKind(a.LoginUsername, trimmed)
			}
			w.emit(&NPCAgentChanged{ActorID: id, LLMAgent: trimmed, At: time.Now().UTC()})
			return ActorAgentResult{ID: id, LLMAgent: trimmed}, nil
		},
	}
}

// SetActorHomeStructure sets (or clears) an NPC's home anchor. An empty id
// clears; a non-empty id must resolve in World.Structures (ErrStructureNotFound)
// AND its asset must have an authored door (ErrStructureNotHabitable) — a
// doorless structure cannot be a home (see ErrStructureNotHabitable).
// Emits NPCHomeStructureChanged only on an actual change.
func SetActorHomeStructure(id ActorID, structureID string) Command {
	return setActorStructure(id, structureID, true)
}

// SetActorWorkStructure sets (or clears) an NPC's work anchor — the structure the
// shift-duty ticker sends the NPC to on shift. Same validation as the home
// anchor; emits NPCWorkStructureChanged only on an actual change.
func SetActorWorkStructure(id ActorID, structureID string) Command {
	return setActorStructure(id, structureID, false)
}

// setActorStructure is the shared home/work anchor mutator. home selects which
// field + event; the validation and no-op handling are identical.
func setActorStructure(id ActorID, structureID string, home bool) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			trimmed := strings.TrimSpace(structureID)
			if trimmed != "" {
				if _, ok := w.Structures[StructureID(trimmed)]; !ok {
					return nil, ErrStructureNotFound
				}
				// A home anchor additionally requires a door — a doorless
				// structure is a valid workplace but never a residence
				// (LLM-344). Work stays door-agnostic. An asset-catalog gap
				// (villageObjectForStructure ok=false) can't confirm a door,
				// so it fails the home gate too.
				if home {
					_, asset, ok := villageObjectForStructure(w, StructureID(trimmed))
					if !ok || !assetHasDoor(asset) {
						return nil, ErrStructureNotHabitable
					}
				}
			}
			a, err := editableNPC(w, id)
			if err != nil {
				return nil, err
			}
			newVal := StructureID(trimmed)
			cur := a.HomeStructureID
			if !home {
				cur = a.WorkStructureID
			}
			if cur == newVal {
				return ActorStructureResult{ID: id, StructureID: trimmed}, nil
			}
			if home {
				a.HomeStructureID = newVal
				w.emit(&NPCHomeStructureChanged{ActorID: id, StructureID: trimmed, At: time.Now().UTC()})
			} else {
				a.WorkStructureID = newVal
				// A closed-early mark belongs to the post and shift it closed (LLM-817).
				a.ClosedUntil = nil
				w.emit(&NPCWorkStructureChanged{ActorID: id, StructureID: trimmed, At: time.Now().UTC()})
			}
			return ActorStructureResult{ID: id, StructureID: trimmed}, nil
		},
	}
}

// SetActorSchedule sets an NPC's work-shift window. start and end are both nil
// (inherit the world dawn/dusk window) or both set in [0,1439]; a one-sided pair
// or an out-of-range bound is ErrInvalidSchedule. start == end is permitted (an
// empty shift window — the NPC is never on shift). Emits NPCScheduleChanged only
// on an actual change.
func SetActorSchedule(id ActorID, start, end *int) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if (start == nil) != (end == nil) {
				return nil, ErrInvalidSchedule
			}
			if start != nil && (!validMinuteOfDay(*start) || !validMinuteOfDay(*end)) {
				return nil, ErrInvalidSchedule
			}
			a, err := editableNPC(w, id)
			if err != nil {
				return nil, err
			}
			if intPtrEqual(a.ScheduleStartMin, start) && intPtrEqual(a.ScheduleEndMin, end) {
				return ActorScheduleResult{ID: id, ScheduleStartMin: copyIntPtr(start), ScheduleEndMin: copyIntPtr(end)}, nil
			}
			a.ScheduleStartMin = copyIntPtr(start)
			a.ScheduleEndMin = copyIntPtr(end)
			a.ClosedUntil = nil // the mark belongs to the shift it closed (LLM-817)
			w.emit(&NPCScheduleChanged{
				ActorID:          id,
				ScheduleStartMin: copyIntPtr(start),
				ScheduleEndMin:   copyIntPtr(end),
				At:               time.Now().UTC(),
			})
			return ActorScheduleResult{ID: id, ScheduleStartMin: copyIntPtr(start), ScheduleEndMin: copyIntPtr(end)}, nil
		},
	}
}

// DeleteActorResult reports a deleted NPC's id back to the HTTP layer.
type DeleteActorResult struct {
	ID ActorID
}

// DeleteActor removes an NPC from the world (the v2 port of v1's
// DELETE /api/village/npcs/{id}). Mirrors the visitor-cleanup removal sequence
// in visitor.go: detach from the huddle index, drop the inside-structure flag
// (which repairs the outdoor / by-structure indexes), then delete from
// outdoorActors and Actors. Emits ActorDeparted (its documented
// non-visitor-departure path — VisitorContext nil) BEFORE removal so subscribers
// can still resolve the row; the httpapi hub translates it to the npc_deleted
// frame the client's remove_npc_by_id handler consumes. PCs are not deletable
// here (ErrActorNotFound), matching the editableNPC gate on the edit commands. A guest
// from another village is: an operator must be able to get rid of one.
func DeleteActor(id ActorID) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			a, err := editableNPC(w, id)
			if errors.Is(err, ErrGuestNotEditable) {
				a, err = w.Actors[id], nil
			}
			if err != nil {
				return nil, err
			}
			now := time.Now().UTC()
			// LLM-901: leave the huddle properly first. A deleted NPC left in
			// Members is a ghost to everyone present, and the checkpoint would
			// write it to huddle_member, failing the next boot's reconciliation.
			leaveHuddleBeforeRemoval(w, a, now)
			w.emit(&ActorDeparted{
				ActorID:               id,
				DisplayName:           a.DisplayName,
				LastInsideStructureID: a.InsideStructureID,
				LastPosition:          a.Pos,
				At:                    now,
			})
			setActorInsideStructure(w, a, "")
			delete(w.outdoorActors, id)
			delete(w.Actors, id)
			return DeleteActorResult{ID: id}, nil
		},
	}
}

// AddActorAttribute adds a behavior-attribute slug to an NPC's actor_attribute
// set. The slug is trimmed and must resolve in World.AttributeDefinitions
// (ErrUnknownAttribute). Adding a slug already present is a no-op that emits
// nothing. On an actual add it emits NPCAttributesChanged carrying the full
// post-mutation sorted slug set.
func AddActorAttribute(id ActorID, slug string) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			trimmed := strings.TrimSpace(slug)
			if trimmed == "" {
				return nil, ErrUnknownAttribute
			}
			if _, ok := w.AttributeDefinitions[trimmed]; !ok {
				return nil, ErrUnknownAttribute
			}
			a, err := editableNPC(w, id)
			if err != nil {
				return nil, err
			}
			if a.Attributes == nil {
				a.Attributes = map[string][]byte{}
			}
			if _, present := a.Attributes[trimmed]; present {
				return ActorAttributesResult{ID: id, Attributes: sortedAttributeSlugs(a)}, nil
			}
			a.Attributes[trimmed] = []byte{}
			slugs := sortedAttributeSlugs(a)
			w.emit(&NPCAttributesChanged{ActorID: id, Attributes: slugs, At: time.Now().UTC()})
			return ActorAttributesResult{ID: id, Attributes: slugs}, nil
		},
	}
}

// RemoveActorAttribute removes a behavior-attribute slug from an NPC's set.
// Removing an absent slug is a no-op that emits nothing. Unlike Add, removal
// does not validate against the catalog — a slug retired from the catalog must
// still be removable. On an actual removal it emits NPCAttributesChanged carrying
// the full post-mutation sorted slug set (empty when the last attribute is gone).
func RemoveActorAttribute(id ActorID, slug string) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			trimmed := strings.TrimSpace(slug)
			if trimmed == "" {
				return nil, ErrUnknownAttribute
			}
			a, err := editableNPC(w, id)
			if err != nil {
				return nil, err
			}
			if _, present := a.Attributes[trimmed]; !present {
				return ActorAttributesResult{ID: id, Attributes: sortedAttributeSlugs(a)}, nil
			}
			delete(a.Attributes, trimmed)
			slugs := sortedAttributeSlugs(a)
			w.emit(&NPCAttributesChanged{ActorID: id, Attributes: slugs, At: time.Now().UTC()})
			return ActorAttributesResult{ID: id, Attributes: slugs}, nil
		},
	}
}

// ActorSpriteResult echoes the applied sprite id back to the HTTP layer.
type ActorSpriteResult struct {
	ID       ActorID
	SpriteID string
}

// SetActorSprite swaps the sprite an NPC renders with (the v2 port of v1's
// PATCH /api/village/npcs/{id}/sprite — "fix a placement-time mismatch"). The
// sprite_id is required and must resolve in the catalog (ErrUnknownSprite).
// Emits NPCSpriteChanged carrying the resolved *Sprite (Option B — the client's
// apply_npc_sprite_change rebuilds the AnimatedSprite2D off the inlined sprite,
// no follow-up fetch) only on an actual change.
func SetActorSprite(id ActorID, spriteID string) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			trimmed := strings.TrimSpace(spriteID)
			if trimmed == "" {
				return nil, ErrUnknownSprite
			}
			sprite := w.Sprites[SpriteID(trimmed)]
			if sprite == nil {
				return nil, ErrUnknownSprite
			}
			a, err := editableNPC(w, id)
			if err != nil {
				return nil, err
			}
			if a.SpriteID == SpriteID(trimmed) {
				return ActorSpriteResult{ID: id, SpriteID: trimmed}, nil
			}
			a.SpriteID = SpriteID(trimmed)
			w.emit(&NPCSpriteChanged{ActorID: id, Sprite: sprite, At: time.Now().UTC()})
			return ActorSpriteResult{ID: id, SpriteID: trimmed}, nil
		},
	}
}

// SetActorInventory rejects a row whose item_kind is absent from World.ItemKinds
// with the package-level ErrUnknownItemKind (item_commands.go) → 422.

// ErrInvalidInventory is returned by SetActorInventory for a malformed row set:
// an empty item_kind, a duplicate item_kind, or a negative quantity (→ 400).
var ErrInvalidInventory = errors.New("invalid inventory")

// ActorInventoryRow is one inventory entry on the editor wire (item_kind + qty).
type ActorInventoryRow struct {
	ItemKind string
	Quantity int
}

// ActorInventoryResult carries the actor's authoritative inventory back to the
// HTTP layer, sorted by the item catalog's SortOrder then name.
type ActorInventoryResult struct {
	ID   ActorID
	Rows []ActorInventoryRow
}

// sortInventoryRows orders rows by the item catalog's SortOrder then item_kind,
// matching v1's `ORDER BY k.sort_order, k.name`. An item missing from the
// catalog sorts as order 0 (it can't normally be present, but stay total).
func sortInventoryRows(w *World, rows []ActorInventoryRow) {
	sort.Slice(rows, func(i, j int) bool {
		si, sj := 0, 0
		if d := w.ItemKinds[ItemKind(rows[i].ItemKind)]; d != nil {
			si = d.SortOrder
		}
		if d := w.ItemKinds[ItemKind(rows[j].ItemKind)]; d != nil {
			sj = d.SortOrder
		}
		if si != sj {
			return si < sj
		}
		return rows[i].ItemKind < rows[j].ItemKind
	})
}

// GetActorInventory reads an NPC's inventory as sorted rows (the v2 port of v1's
// GET /api/village/npcs/{id}/inventory). Run through the world goroutine like
// the writes so the editor's read is consistent with any just-applied edit.
func GetActorInventory(id ActorID) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			a, err := editableNPC(w, id)
			if err != nil {
				return nil, err
			}
			rows := make([]ActorInventoryRow, 0, len(a.Inventory))
			for kind, qty := range a.Inventory {
				rows = append(rows, ActorInventoryRow{ItemKind: string(kind), Quantity: qty})
			}
			sortInventoryRows(w, rows)
			return ActorInventoryResult{ID: id, Rows: rows}, nil
		},
	}
}

// SetActorInventory replaces an NPC's entire inventory atomically (the v2 port
// of v1's PUT /api/village/npcs/{id}/inventory — whole-set, like object_refresh).
// Validation mirrors v1: reject empty/duplicate item_kind and negative quantity
// (ErrInvalidInventory), drop quantity==0 rows (clearing a slot == no row), and
// reject any item_kind absent from the catalog (ErrUnknownItemKind). No WS event
// — v1's inventory PUT didn't broadcast, and the editing client holds its own
// row state, so a live echo isn't needed.
func SetActorInventory(id ActorID, rows []ActorInventoryRow) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			a, err := editableNPC(w, id)
			if err != nil {
				return nil, err
			}
			seen := make(map[string]bool, len(rows))
			cleaned := make(map[ItemKind]int, len(rows))
			for _, row := range rows {
				if row.ItemKind == "" || seen[row.ItemKind] || row.Quantity < 0 {
					return nil, ErrInvalidInventory
				}
				seen[row.ItemKind] = true
				// Validate against the catalog BEFORE dropping zero-qty rows, so a
				// bogus item_kind is rejected even when its quantity is 0 — a
				// whole-set replace should reject every invalid row, not silently
				// skip the ones that merely clear a slot.
				if w.ItemKinds[ItemKind(row.ItemKind)] == nil {
					return nil, ErrUnknownItemKind
				}
				if row.Quantity == 0 {
					continue
				}
				cleaned[ItemKind(row.ItemKind)] = row.Quantity
			}
			// Units the new set leaves out take their wear with them (LLM-1190).
			for kind, held := range a.Inventory {
				if less := held - cleaned[kind]; less > 0 {
					a.takeStock(kind, less)
				}
			}
			for kind, qty := range cleaned {
				if more := qty - a.Inventory[kind]; more > 0 {
					a.putStock(kind, more, nil)
				}
			}
			out := make([]ActorInventoryRow, 0, len(cleaned))
			for kind, qty := range cleaned {
				out = append(out, ActorInventoryRow{ItemKind: string(kind), Quantity: qty})
			}
			sortInventoryRows(w, out)
			return ActorInventoryResult{ID: id, Rows: out}, nil
		},
	}
}
