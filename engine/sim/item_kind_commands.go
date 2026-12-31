package sim

import (
	"maps"
	"slices"
)

// item_kind_commands.go — live item-DEFINITION editing support (LLM-200). The
// third leg of the catalog-edit triad alongside recipe_commands.go (the produce
// rate / inputs / price) and satisfies_commands.go (the per-need satiation): this
// one covers the item_kind row itself — label, category, sort order,
// capabilities, counting nouns, dwell narration. Same reference-data posture as
// its siblings: the in-memory catalog (World.ItemKinds) rebuilds from item_kind +
// item_satisfies at load / SIGHUP, the durable write to item_kind lives in the pg
// repo (UpsertItemKind, no checkpoint path), and this is the in-memory half the
// umbilical /item/set route applies after the durable write succeeds.
//
// Unlike recipe/set and item/set-satisfies, item/set can CREATE a kind that does
// not exist yet — that is the whole point, the all-live new-good flow — so there
// is no Resolve precondition: the name IS the new catalog key.

// SetItemKind installs an item-kind definition into the live in-memory catalog
// (World.ItemKinds) and returns the stored def. It is the in-memory half of an
// /item/set edit; the durable item_kind write (the item-kinds repo) is the source
// of truth the catalog rebuilds from on restart and runs first.
//
// On an UPDATE (the key already exists) the existing entry's Satisfies slice is
// PRESERVED: item/set carries only the definitional columns, the per-need
// satiation lives in the separate item_satisfies table (edited via
// /item/set-satisfies) and the durable item_kind upsert leaves it untouched — so
// the live catalog must not drop it either, or editing a stew's label would
// silently zero its hunger value until the next reload. On an INSERT there is no
// prior entry, so Satisfies starts empty.
//
// ItemKindDef is documented read-only once it lands in World.ItemKinds, so this
// stores a fresh copy with its own Satisfies slice rather than mutating a def a
// concurrent snapshot reader may be holding. The map is copy-on-write too
// (LLM-1046): the published Snapshot aliases World.ItemKinds, so the new entry
// goes into a copy of the map and the copy is assigned to World.ItemKinds. A
// snapshot already published keeps the old map unchanged.
//
// No slice is shared with the caller (LLM-1062). A Go slice is a view of a
// backing array, so copying the struct still leaves both copies pointing at
// the same Capabilities / Satisfies elements. The caller's def is cloned when
// the command is BUILT, on the caller's goroutine, so the world goroutine never
// reads a slice the caller may still change. The returned def is a clone too,
// so a caller that edits the result cannot reach the def in the catalog.
func SetItemKind(def ItemKindDef) Command {
	own := cloneItemKindDef(def)
	return Command{
		Fn: func(w *World) (any, error) {
			// Satiation is never carried on item/set: preserve it from the
			// existing entry on an update. On a fresh insert keep the caller's
			// own Satisfies (empty from the item/set route; a direct caller may
			// pass some). Copied either way so the stored def owns its slice (no
			// alias into the prior live entry). An empty slice is stored as nil.
			base := own.Satisfies
			stored := own
			if existing := w.ItemKinds[own.Name]; existing != nil {
				base = existing.Satisfies
				// Whose good it is was settled when it was made.
				stored.OfVillage, stored.Origin = existing.OfVillage, existing.Origin
			}
			stored.Satisfies = append([]ItemSatisfaction(nil), base...)
			stored = stored.namedAfterUs(VillageNameOr(w.Settings.VillageName))
			w.ItemKinds = withItemKind(w.ItemKinds, own.Name, &stored)
			return cloneItemKindDef(stored), nil
		},
	}
}

// cloneItemKindDef returns a copy of def whose slices (Capabilities,
// Satisfies) have their own backing arrays. Their elements are plain values
// (string, ItemSatisfaction), so the result shares no writable slice storage
// with def. A nil slice stays nil; a non-nil empty slice stays non-nil empty.
func cloneItemKindDef(def ItemKindDef) ItemKindDef {
	out := def
	out.Capabilities = slices.Clone(def.Capabilities)
	out.Satisfies = slices.Clone(def.Satisfies)
	return out
}

// withItemKind returns a NEW item-kind catalog: a copy of kinds with kind set to
// def. kinds itself is not changed. This is the copy-on-write the
// World.ItemKinds IMMUTABILITY CONTRACT asks for. The published Snapshot holds
// the same map as World.ItemKinds (an alias, not a clone), and HTTP handlers and
// the perception worker pool read it off the world goroutine. A Go map written
// while another goroutine reads it is a data race, and the runtime can stop the
// whole process with "concurrent map read and map write" (recover cannot catch
// that). So a live edit builds a new map and assigns it on the world goroutine;
// a reader that holds the old snapshot keeps reading the old, unchanged map.
// The copy is shallow: it copies the map entries, and both maps point at the
// same *ItemKindDef values. That is safe only because a def is never changed
// after it goes into the catalog (the edited entry is always a fresh def).
// A nil kinds gives a one-entry map. Shared by SetItemKind and
// SetItemSatisfaction.
func withItemKind(kinds map[ItemKind]*ItemKindDef, kind ItemKind, def *ItemKindDef) map[ItemKind]*ItemKindDef {
	out := make(map[ItemKind]*ItemKindDef, len(kinds)+1)
	maps.Copy(out, kinds)
	out[kind] = def
	return out
}
