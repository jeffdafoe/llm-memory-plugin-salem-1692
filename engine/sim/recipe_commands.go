package sim

import (
	"fmt"
	"maps"
	"slices"
)

// recipe_commands.go — live recipe-catalog editing support (LLM-97).
//
// Recipes are reference data: World.Recipes is the in-memory catalog the produce
// tick reads, rebuilt from the item_recipe table at load / SIGHUP. The durable
// write to item_recipe lives in the pg repo (reference data has no checkpoint
// path). These two helpers cover the sim-side halves the umbilical recipe-edit
// route needs: catalog-aware reference validation (ResolveRecipe) and the
// in-memory catalog update (SetRecipe).

// ResolveRecipe validates a recipe's output and input item references against
// World.ItemKinds and returns a canonicalized copy — each ItemKind resolved to
// its catalog key, so "Cheese" and "cheese" both land on the canonical key
// (resolveItemKind). The umbilical recipe-edit route runs this on the world
// goroutine BEFORE the durable item_recipe write, so a recipe can only ever
// reference items that already exist (no new-item creation via this path).
// Returns a wrapped ErrUnknownItemKind naming the offending output/input.
//
// It also refuses an item named twice in one list. The check is on the catalog
// key, so "Milk" and "milk" count as the same item.
//
// Numeric validation of the output, the rates, the prices and the required
// inputs is the caller's concern; the optional inputs are checked here (below).
func ResolveRecipe(w *World, r ItemRecipe) (ItemRecipe, error) {
	out, ok := resolveOwnItemKind(w, string(r.OutputItem))
	if !ok {
		return ItemRecipe{}, fmt.Errorf("%w: output %q", ErrUnknownItemKind, r.OutputItem)
	}
	r.OutputItem = out
	canonical := make([]RecipeInput, 0, len(r.Inputs))
	// required doubles as the seen-set for duplicates and as the overlap guard
	// for the optional inputs below. HasProduceInputs checks each line against
	// the whole pack, so two lines of 2 flour would start a batch with 3 flour
	// (LLM-1688).
	required := make(map[ItemKind]bool, len(r.Inputs))
	for _, in := range r.Inputs {
		k, ok := resolveOwnItemKind(w, string(in.Item))
		if !ok {
			return ItemRecipe{}, fmt.Errorf("%w: input %q", ErrUnknownItemKind, in.Item)
		}
		if required[k] {
			return ItemRecipe{}, fmt.Errorf("input %q listed more than once", k)
		}
		required[k] = true
		canonical = append(canonical, RecipeInput{Item: k, Qty: in.Qty})
	}
	r.Inputs = canonical
	// Booster references (LLM-248): same catalog check, plus the overlap guard —
	// an item can't be both required and optional for the same recipe (the
	// produce tick would double-consume it with ambiguous semantics).
	canonicalBoosts := make([]BoostInput, 0, len(r.BoostInputs))
	boosted := make(map[ItemKind]bool, len(r.BoostInputs))
	for _, bi := range r.BoostInputs {
		k, ok := resolveOwnItemKind(w, string(bi.Item))
		if !ok {
			return ItemRecipe{}, fmt.Errorf("%w: boost input %q", ErrUnknownItemKind, bi.Item)
		}
		if required[k] {
			return ItemRecipe{}, fmt.Errorf("boost input %q is already a required input", k)
		}
		if boosted[k] {
			return ItemRecipe{}, fmt.Errorf("boost input %q listed more than once", k)
		}
		// Unlike required inputs (whose numeric validation is the HTTP handler's
		// concern per the contract above), boosts ARE numerically validated here:
		// SetRecipe is reachable from non-HTTP callers, and an invalid booster
		// would sit silently skipped in the live catalog while the pg write path
		// rejects it — accept only what the DB accepts (code_review, LLM-248).
		if bi.Qty <= 0 {
			return ItemRecipe{}, fmt.Errorf("boost input %q qty must be positive (got %d)", k, bi.Qty)
		}
		if bi.BonusQty <= 0 {
			return ItemRecipe{}, fmt.Errorf("boost input %q bonus_qty must be positive (got %d)", k, bi.BonusQty)
		}
		boosted[k] = true
		canonicalBoosts = append(canonicalBoosts, BoostInput{Item: k, Qty: bi.Qty, BonusQty: bi.BonusQty})
	}
	r.BoostInputs = canonicalBoosts
	// State boosters (LLM-474): no catalog lookup (they name a world condition,
	// not an item), but the same numeric validation and the same
	// reject-what-the-DB-rejects posture as the boosters above. The duplicate
	// guard matters more here than for boost inputs — two `hearth_lit` rows
	// would silently pay the bonus twice for one fire.
	seenStates := make(map[RecipeBoostState]bool, len(r.BoostState))
	canonicalStates := make([]BoostState, 0, len(r.BoostState))
	for _, bs := range r.BoostState {
		if !ValidRecipeBoostState(bs.State) {
			return ItemRecipe{}, fmt.Errorf("unknown boost state %q", bs.State)
		}
		if seenStates[bs.State] {
			return ItemRecipe{}, fmt.Errorf("boost state %q listed more than once", bs.State)
		}
		if bs.BonusQty <= 0 {
			return ItemRecipe{}, fmt.Errorf("boost state %q bonus_qty must be positive (got %d)", bs.State, bs.BonusQty)
		}
		seenStates[bs.State] = true
		canonicalStates = append(canonicalStates, BoostState{State: bs.State, BonusQty: bs.BonusQty})
	}
	r.BoostState = canonicalStates
	// Speed boosters (LLM-511): same catalog check + numeric validation posture as
	// the boost inputs above, plus rate_pct must be a real speedup in the
	// [101, MaxSpeedInputRatePct] band and no duplicate item. Overlap is rejected
	// against BOTH required inputs and boost inputs — one optional role per item.
	// A required overlap would double-consume at start; a boost overlap would
	// charge the same item at start (speed) AND at landing (boost), an easy
	// misconfiguration with no design use (code_review, LLM-511).
	canonicalSpeeds := make([]SpeedInput, 0, len(r.SpeedInputs))
	seenSpeeds := make(map[ItemKind]bool, len(r.SpeedInputs))
	for _, si := range r.SpeedInputs {
		k, ok := resolveOwnItemKind(w, string(si.Item))
		if !ok {
			return ItemRecipe{}, fmt.Errorf("%w: speed input %q", ErrUnknownItemKind, si.Item)
		}
		if required[k] {
			return ItemRecipe{}, fmt.Errorf("speed input %q is already a required input", k)
		}
		if boosted[k] {
			return ItemRecipe{}, fmt.Errorf("speed input %q is already a boost input", k)
		}
		if seenSpeeds[k] {
			return ItemRecipe{}, fmt.Errorf("speed input %q listed more than once", k)
		}
		if si.Qty <= 0 {
			return ItemRecipe{}, fmt.Errorf("speed input %q qty must be positive (got %d)", k, si.Qty)
		}
		if si.RatePct <= 100 || si.RatePct > MaxSpeedInputRatePct {
			return ItemRecipe{}, fmt.Errorf("speed input %q rate_pct must be between 101 and %d (got %d)", k, MaxSpeedInputRatePct, si.RatePct)
		}
		seenSpeeds[k] = true
		canonicalSpeeds = append(canonicalSpeeds, SpeedInput{Item: k, Qty: si.Qty, RatePct: si.RatePct})
	}
	r.SpeedInputs = canonicalSpeeds
	return r, nil
}

// SetRecipe installs a recipe into the live in-memory catalog (World.Recipes) —
// the map the produce tick reads — and returns the stored recipe. It is the
// in-memory half of an edit; the durable item_recipe write happens separately
// (the recipe repo) and is the source of truth the catalog rebuilds from on
// restart. A copy is stored so the caller can't mutate the live entry through
// its pointer.
//
// The map is copy-on-write (LLM-1046). The published Snapshot aliases
// World.Recipes, and HTTP handlers and the perception worker pool read it off
// the world goroutine. A write into that shared map while one of them reads it
// is a data race, and the runtime can stop the process with "concurrent map read
// and map write". So the recipe goes into a copy of the map, and the copy is
// assigned to World.Recipes here on the world goroutine. A snapshot already
// published keeps the old map unchanged.
//
// The stored recipe shares no slice with the caller (LLM-1062). Copying the
// struct alone would leave Inputs, BoostInputs, BoostState and SpeedInputs
// pointing at the caller's backing arrays, so a later write through r.Inputs
// would change a published recipe in place. That write can race with a
// snapshot reader, and if it changes an ingredient's item, recipeUses goes
// stale (it is rebuilt only here). The clone is taken when the command is BUILT, on the caller's
// goroutine, so the world goroutine never reads a slice the caller may still
// change.
func SetRecipe(r ItemRecipe) Command {
	own := cloneRecipe(r)
	return Command{
		Fn: func(w *World) (any, error) {
			stored := own
			recipes := make(map[ItemKind]*ItemRecipe, len(w.Recipes)+1)
			maps.Copy(recipes, w.Recipes)
			recipes[stored.OutputItem] = &stored
			w.Recipes = recipes
			// Refresh the memoized reverse index (LLM-166) — the cache is already
			// warm by the time a live edit lands, so ensureRecipeUses' lazy build
			// won't pick up this change on its own.
			w.recipeUses = buildRecipeUses(w.Recipes)
			return r, nil
		},
	}
}

// cloneRecipe returns a copy of r whose slices have their own backing arrays.
// The element types (RecipeInput, BoostInput, BoostState, SpeedInput) are plain
// values, so the result shares no writable slice storage with r. A nil slice
// stays nil; a non-nil empty slice stays non-nil empty.
func cloneRecipe(r ItemRecipe) ItemRecipe {
	out := r
	out.Inputs = slices.Clone(r.Inputs)
	out.BoostInputs = slices.Clone(r.BoostInputs)
	out.BoostState = slices.Clone(r.BoostState)
	out.SpeedInputs = slices.Clone(r.SpeedInputs)
	return out
}
