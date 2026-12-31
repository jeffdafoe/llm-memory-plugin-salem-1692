package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// emptyAssetSet lets these fixtures' objects (no AssetID, explicit loiter offsets)
// resolve through ResolveLoiteringObject, which requires a known asset entry — the
// "" key matches their unset AssetID. LLM-93 made the gather cue asset-aware (it now
// shares sim.ResolveGatherSource with the command).
var emptyAssetSet = map[sim.AssetID]*sim.Asset{"": {}}

// gatherCueSnapshot builds a snapshot with one gatherable well at world (100,100)
// and the actor placed at actorTile. The well has zero loiter offset, so its
// pin is the well's anchor tile.
func gatherCueSnapshot(actorTile sim.TilePos) *sim.Snapshot {
	zero := 0
	return &sim.Snapshot{
		Assets: emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"hannah": {Pos: actorTile},
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"well": {
				ID:            "well",
				DisplayName:   "Old Well",
				Pos:           sim.WorldPos{X: 100, Y: 100},
				LoiterOffsetX: &zero,
				LoiterOffsetY: &zero,
				Refreshes: []*sim.ObjectRefresh{
					{Attribute: "thirst", Amount: -12, GatherItem: "water"},
				},
			},
			// A non-gatherable refresh object far away — out of attribution range,
			// so it neither cues nor (being distant) suppresses the well.
			"oak": {
				ID:          "oak",
				DisplayName: "Oak",
				Pos:         sim.WorldPos{X: 5000, Y: 5000},
				Refreshes:   []*sim.ObjectRefresh{{Attribute: "hunger", Amount: -4}},
			},
		},
	}
}

func TestBuild_GatherableCue_AtSource(t *testing.T) {
	wellPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	p := Build(gatherCueSnapshot(wellPin), "hannah", nil)

	if p.Surroundings.GatherableItem != "water" {
		t.Errorf("GatherableItem=%q, want water", p.Surroundings.GatherableItem)
	}
	if p.Surroundings.GatherableSource != "Old Well" {
		t.Errorf("GatherableSource=%q, want Old Well", p.Surroundings.GatherableSource)
	}
}

func TestBuild_GatherableCue_TooFar_NoCue(t *testing.T) {
	wellPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	far := sim.TilePos{X: wellPin.X + 2, Y: wellPin.Y} // Chebyshev 2 > LoiterAttributionTiles (1)
	p := Build(gatherCueSnapshot(far), "hannah", nil)

	if p.Surroundings.GatherableItem != "" {
		t.Errorf("GatherableItem=%q, want empty (out of attribution range)", p.Surroundings.GatherableItem)
	}
}

// TestBuild_GatherableCue_CloserNonGatherableSuppresses — resolve-then-check:
// a non-gatherable refresh object NEARER than the well owns the tile, so no cue
// is offered (matches the sim.Gather Command, which would reject because that
// closer object is what it resolves).
func TestBuild_GatherableCue_CloserNonGatherableSuppresses(t *testing.T) {
	zero := 0
	wellPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	// Actor stands on the oak (cheb 0); the well is one tile away (cheb 1).
	snap := &sim.Snapshot{
		Assets: emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"hannah": {Pos: wellPin},
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"oak": {
				ID: "oak", DisplayName: "Oak",
				Pos:           sim.WorldPos{X: 100, Y: 100}, // same tile as the actor
				LoiterOffsetX: &zero, LoiterOffsetY: &zero,
				Refreshes: []*sim.ObjectRefresh{{Attribute: "hunger", Amount: -4}}, // not gatherable
			},
			"well": {
				ID: "well", DisplayName: "Old Well",
				Pos:           sim.WorldPos{X: 100, Y: 100},
				LoiterOffsetX: intp(1), LoiterOffsetY: &zero, // pin one tile east → cheb 1
				Refreshes: []*sim.ObjectRefresh{{Attribute: "thirst", Amount: -12, GatherItem: "water"}},
			},
		},
	}
	p := Build(snap, "hannah", nil)
	if p.Surroundings.GatherableItem != "" {
		t.Errorf("GatherableItem=%q, want empty (closer non-gatherable object owns the tile)", p.Surroundings.GatherableItem)
	}
}

// intp returns a pointer to v (loiter-offset fields are *int).
func intp(v int) *int { return &v }

// TestRenderSurroundings_GatherableLine — the cue renders a "gatherable" line;
// absent when no cue.
func TestRenderSurroundings_GatherableLine(t *testing.T) {
	var b strings.Builder
	renderSurroundings(&b, SurroundingsView{GatherableItem: "water", GatherableSource: "Old Well"})
	out := b.String()
	if !strings.Contains(out, "You're at Old Well — you can gather water here.") {
		t.Errorf("render missing gatherable line:\n%s", out)
	}

	var b2 strings.Builder
	renderSurroundings(&b2, SurroundingsView{})
	if strings.Contains(b2.String(), "you can gather") {
		t.Errorf("render emitted a gatherable line with no cue:\n%s", b2.String())
	}
}

// TestBuild_GatherableCue_OwnedByOther_Suppressed — LLM-50 D2: the gatherable
// cue (and thus the gather tool advertisement, which reads the same
// SurroundingsView field) is suppressed for a non-owner at an owned source.
func TestBuild_GatherableCue_OwnedByOther_Suppressed(t *testing.T) {
	wellPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	snap := gatherCueSnapshot(wellPin)
	snap.VillageObjects["well"].OwnerActorID = "prudence" // owned by someone other than hannah
	p := Build(snap, "hannah", nil)

	if p.Surroundings.GatherableItem != "" {
		t.Errorf("GatherableItem=%q, want empty (owned by another actor)", p.Surroundings.GatherableItem)
	}
}

// TestBuild_GatherableCue_OwnedBySelf_Shows — the owner still sees their own
// source cued.
func TestBuild_GatherableCue_OwnedBySelf_Shows(t *testing.T) {
	wellPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	snap := gatherCueSnapshot(wellPin)
	snap.VillageObjects["well"].OwnerActorID = "hannah" // the subject owns it
	p := Build(snap, "hannah", nil)

	if p.Surroundings.GatherableItem != "water" {
		t.Errorf("GatherableItem=%q, want water (owner sees own source)", p.Surroundings.GatherableItem)
	}
}

// TestBuild_GatherableCue_NearestOwnedSuppresses_NoFallthrough locks cue/command
// parity: when the NEAREST gatherable is owned-by-other, the cue is suppressed
// even though a farther UNOWNED gatherable is also in range. Falling through to
// the farther source would advertise a gather the command refuses — Gather
// resolves the nearer owned object and returns ErrNotYourSource. Pairs with the
// sim-side TestGather_NearestOwned_RejectsDespiteFartherCommons.
func TestBuild_GatherableCue_NearestOwnedSuppresses_NoFallthrough(t *testing.T) {
	zero := 0
	actorTile := sim.WorldPos{X: 100, Y: 100}.Tile()
	snap := &sim.Snapshot{
		Assets: emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{"hannah": {Pos: actorTile}},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"owned": { // nearest (actor's tile, cheb 0), owned by another actor
				ID: "owned", DisplayName: "Prudence's Bush",
				Pos:           sim.WorldPos{X: 100, Y: 100},
				LoiterOffsetX: &zero, LoiterOffsetY: &zero,
				OwnerActorID: "prudence",
				Refreshes:    []*sim.ObjectRefresh{{Attribute: "hunger", Amount: 0, GatherItem: "berries"}},
			},
			"commons": { // farther (cheb 1, still in range), unowned, also gatherable
				ID: "commons", DisplayName: "Wild Bush",
				Pos:           sim.WorldPos{X: 100, Y: 100},
				LoiterOffsetX: intp(1), LoiterOffsetY: &zero, // pin one tile east → cheb 1
				Refreshes: []*sim.ObjectRefresh{{Attribute: "hunger", Amount: 0, GatherItem: "berries"}},
			},
		},
	}
	p := Build(snap, "hannah", nil)
	if p.Surroundings.GatherableItem != "" {
		t.Errorf("GatherableItem=%q, want empty (nearest is owned — must NOT fall through to the farther commons)", p.Surroundings.GatherableItem)
	}
}

// gatherBushSnapshot builds a snapshot with one finite (tracked-supply)
// gatherable bush at world (100,100) and the actor at actorTile. avail is the
// bush's AvailableQuantity — pass 0 for a stripped bush, a positive count for a
// ripe one. Forage-to-sell (Amount 0), so only the gather cue is in play.
//
// The actor holds a `forage raspberries` entry because a yield-only source needs
// the trade since LLM-610. These cases are about STOCK gating (LLM-98), so the
// permission is granted to keep the variable under test the only one moving.
func gatherBushSnapshot(actorTile sim.TilePos, avail int) *sim.Snapshot {
	zero := 0
	return &sim.Snapshot{
		Assets: emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"hannah": {Pos: actorTile, RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
				{Item: "raspberries", Source: sim.RestockSourceForage, Max: 10},
			}}},
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"bush": {
				ID:            "bush",
				DisplayName:   "Raspberry Bush",
				Pos:           sim.WorldPos{X: 100, Y: 100},
				LoiterOffsetX: &zero,
				LoiterOffsetY: &zero,
				Refreshes: []*sim.ObjectRefresh{
					{Attribute: "hunger", Amount: 0, GatherItem: "raspberries", AvailableQuantity: intp(avail)},
				},
			},
		},
	}
}

// TestBuild_GatherableCue_DepletedSource_Suppressed — LLM-98: after a clean
// harvest the only in-reach candidate (siblings sit wider than
// LoiterAttributionTiles) is the bush just stripped to zero stock, so
// ResolveGatherSource hands it back. The cue must NOT advertise it — an empty
// bush only baits futile gather attempts the command rejects as depleted.
func TestBuild_GatherableCue_DepletedSource_Suppressed(t *testing.T) {
	bushPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	p := Build(gatherBushSnapshot(bushPin, 0), "hannah", nil)

	if p.Surroundings.GatherableItem != "" {
		t.Errorf("GatherableItem=%q, want empty (resolved source is depleted)", p.Surroundings.GatherableItem)
	}
}

// TestBuild_GatherableCue_StockedSource_Shows — the same finite bush with stock
// left still cues, so the LLM-98 suppression is stock-gated, not a blanket
// finite-source drop.
func TestBuild_GatherableCue_StockedSource_Shows(t *testing.T) {
	bushPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	p := Build(gatherBushSnapshot(bushPin, 3), "hannah", nil)

	if p.Surroundings.GatherableItem != "raspberries" {
		t.Errorf("GatherableItem=%q, want raspberries (finite source still has stock)", p.Surroundings.GatherableItem)
	}
}

// --- LLM-610: the cue obeys the yield-only permission gate --------------------

// prodWellSnapshot builds the SHIPPED well (LLM-254): an infinite drink row with
// no GatherItem, plus a separate finite yield-only carry row. policy is the
// actor's restock manifest — nil for someone with no forage trade at all.
func prodWellSnapshot(actorTile sim.TilePos, policy *sim.RestockPolicy) *sim.Snapshot {
	zero := 0
	q := func(v int) *int { return &v }
	return &sim.Snapshot{
		Assets: emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"subject": {Pos: actorTile, RestockPolicy: policy},
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"well": {
				ID:            "well",
				DisplayName:   "Village Well",
				Pos:           sim.WorldPos{X: 100, Y: 100},
				LoiterOffsetX: &zero,
				LoiterOffsetY: &zero,
				Refreshes: []*sim.ObjectRefresh{
					{Attribute: "thirst", Amount: -8},
					{Amount: 0, GatherItem: "water", AvailableQuantity: q(20), MaxQuantity: q(20), RefreshMode: sim.RefreshModePeriodic, RefreshPeriodHours: q(2)},
				},
			},
		},
	}
}

// TestBuild_ProductionWell_NoGatherCueWithoutTheTrade — the smith at the well.
// He may drink there all he likes; the scene must not offer him a pail to carry,
// because GatherableItem is also what advertises the `gather` tool (gateTools:
// atGatherableSource). Cue and tool disappear together, which is the point.
func TestBuild_ProductionWell_NoGatherCueWithoutTheTrade(t *testing.T) {
	wellPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	smith := &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "firewood", Source: sim.RestockSourceForage, Max: 10},
		{Item: "water", Source: sim.RestockSourceBuy, Max: 12}, // he BUYS water — not a licence to draw it
	}}
	p := Build(prodWellSnapshot(wellPin, smith), "subject", nil)

	if p.Surroundings.GatherableItem != "" {
		t.Errorf("GatherableItem=%q, want empty — a smith may not draw the commons well", p.Surroundings.GatherableItem)
	}
	if p.Surroundings.GatherableSource != "" {
		t.Errorf("GatherableSource=%q, want empty", p.Surroundings.GatherableSource)
	}
	if got := Render(p, DefaultRenderConfig()); strings.Contains(combinedPrompt(got), "Village Well") {
		t.Error("the rendered scene must not name the well as a source he can draw from")
	}
}

// TestBuild_ProductionWell_DrawerStillSeesTheCue — the other arm. The role holder
// keeps the cue, so the fix protects the well without starving the village.
func TestBuild_ProductionWell_DrawerStillSeesTheCue(t *testing.T) {
	wellPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	miller := &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "water", Source: sim.RestockSourceForage, Max: 20},
	}}
	p := Build(prodWellSnapshot(wellPin, miller), "subject", nil)

	if p.Surroundings.GatherableItem != "water" {
		t.Errorf("GatherableItem=%q, want water — the water-drawer keeps his cue", p.Surroundings.GatherableItem)
	}
	if p.Surroundings.GatherableSource != "Village Well" {
		t.Errorf("GatherableSource=%q, want Village Well", p.Surroundings.GatherableSource)
	}
}

// TestBuild_ProductionWell_DrawerAtCapKeepsTheCue guards the specific mistake the
// permission set was written to avoid: gating on LowForageItems instead of
// ForageItems. At cap the item is not "low", but the drawer is still the drawer —
// otherwise he could never draw again after selling down.
func TestBuild_ProductionWell_DrawerAtCapKeepsTheCue(t *testing.T) {
	wellPin := sim.WorldPos{X: 100, Y: 100}.Tile()
	snap := prodWellSnapshot(wellPin, &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "water", Source: sim.RestockSourceForage, Max: 20},
	}})
	snap.RestockReorderPct = 50
	snap.Actors["subject"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"water": 20}) // full

	if got := Build(snap, "subject", nil).Surroundings.GatherableItem; got != "water" {
		t.Errorf("GatherableItem=%q, want water — a forager at cap is still a forager", got)
	}
}
