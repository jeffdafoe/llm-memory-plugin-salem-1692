package sim

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// wardrobe.go — what a player may wear (LLM-691). The character creator
// dresses a player on a paper-doll rig: it picks items from this wardrobe,
// composes their layer sheets into a layer list, and sends it to pc/outfit.
// The client owns the composition (layer order, the figure variants, an item's
// fixed ramps); this file owns what is allowed — the sheets, the ramp slots
// each sheet is drawn in, and the colours each slot may take — and
// ValidateFarmerOutfit holds a submitted list to it, so a player can never
// point their sprite at an arbitrary sheet.
//
// The wardrobe is our own rig, "salem_base" (tools/char-art): period pieces
// painted for 1692, their sheets packed into the client under SalemSheetRoot.
// Colours are palette-swap ramps, filtered to natural dyes and natural hair
// colours; skin takes every ramp.

// SalemRig is the rig every outfit is drawn on (npc_sprite.rig).
const SalemRig = "salem_base"

// SalemSheetRoot is where the client packs the rig's layer sheets
// (client/assets/characters/layers/, written by tools/char-art/handpack.py).
const SalemSheetRoot = "res://assets/characters/layers/"

// The rig's cell, its draw scale, and where its feet sit as a fraction of the
// cell (rig.json: cell 128, ground row 88). A 128 px cell at scale 1 is the
// size the farmer base's 64 px cell was at scale 2.
const (
	salemCellSize    = 128
	salemRenderScale = 1.0
	salemAnchorY     = 0.6875
)

// salemLayerOrder is the rig's layer stacking order, bottom to top
// (tools/char-art handpack.ORDER, the key order of rig.json's "layers"). A
// layer's Order is its index here. TestWardrobe_MatchesThePack checks it
// against the packed rig.json.
var salemLayerOrder = []string{
	"cloak_back", "body", "stockings", "shoes", "buckled_shoes", "breeches", "boots",
	"cuffed_boots", "shirt", "belt", "skirt", "bodice", "waistcoat", "apron", "apron_bib",
	"gloves", "cloak", "cape", "neckerchief", "gown", "bands", "beard", "beard_short", "hair", "hair_cropped",
	"hair_bushy", "hair_bound", "hair_bob", "hair_bob_fringe", "hair_long", "hair_shorn", "hair_balding", "hair_judge", "coif", "spectacles",
	"hat_felt", "hat_soft", "hat_low", "hat_straw",
}

// salemSharedLayers are drawn once for both figures: the pack writes no
// _curved sheet for them (rig.json gives no "curved").
var salemSharedLayers = map[string]bool{
	"hair": true, "hair_cropped": true, "hair_bushy": true, "hair_bound": true,
	"hair_bob": true, "hair_bob_fringe": true, "hair_shorn": true, "hair_balding": true, "hair_judge": true, "gown": true, "bands": true, "beard": true, "beard_short": true, "coif": true, "spectacles": true,
	"hat_felt": true, "hat_soft": true, "hat_low": true, "hat_straw": true,
}

// maxOutfitLayers caps a submitted layer list: one layer per category plus a
// cloak's back half and its cape.
const maxOutfitLayers = 16

// ErrInvalidOutfit is returned by ValidateFarmerOutfit; the wrapped message
// names the offending layer.
var ErrInvalidOutfit = errors.New("invalid outfit")

// FarmerWardrobeCategory is one row of the creator. Required categories must
// be worn; the rest offer "none".
type FarmerWardrobeCategory struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Required bool   `json:"required,omitempty"`
}

// FarmerWardrobeLayer is one sheet of an item. Curved is the sheet for the
// curved figure when the rig draws one; Behind draws the layer under the body
// (the back half of a cloak). Order is the layer's place in salemLayerOrder,
// the stacking order of the non-behind layers.
type FarmerWardrobeLayer struct {
	Sheet  string `json:"sheet"`
	Curved string `json:"curved,omitempty"`
	Behind bool   `json:"behind,omitempty"`
	Order  int    `json:"order"`
}

// FarmerWardrobeItem is one choice in a category. Slots are the ramp slots the
// player colours, one colour each (every layer of the item takes the same
// colours). Fixed are ramps the item always carries and the player does not
// choose: an iron buckle or spectacle frame in the tool_metal ramp. Good is
// the item kind a player must hold to wear it (LLM-710); empty for the free
// starter pieces.
type FarmerWardrobeItem struct {
	ID       string                `json:"id"`
	Category string                `json:"category"`
	Label    string                `json:"label"`
	Layers   []FarmerWardrobeLayer `json:"layers"`
	Slots    []string              `json:"slots"`
	Fixed    map[string]int        `json:"fixed,omitempty"`
	Good     ItemKind              `json:"good,omitempty"`
}

// FarmerDye is a dye good and the colours it unlocks, per ramp slot (LLM-710).
// A colour no dye names is undyed and free.
type FarmerDye struct {
	Good    ItemKind         `json:"good"`
	Colours map[string][]int `json:"colours"`
}

// FarmerWardrobeGood is a wardrobe good's catalog label and list price, for
// the creator's "sold at the Store" note.
type FarmerWardrobeGood struct {
	Label string `json:"label"`
	Price int    `json:"price"`
}

// FarmerWardrobeSeller is a villager in the PC's huddle who holds or stocks a
// wardrobe good (LLM-715), so the creator can offer to buy it there. Name is
// the display name pc/pay resolves the seller by; Held is how many they hold —
// 0 when they keep it in stock but have none just now.
type FarmerWardrobeSeller struct {
	Name string `json:"name"`
	Held int    `json:"held"`
}

// FarmerWardrobe is the pc/wardrobe payload. Colours maps a ramp slot to the
// indexes (into the client's DyePalettes family for that slot) the creator
// shows; Dyes says which of them need a dye. Goods prices every wardrobe good
// and dye; Held lists the ones the caller's PC holds; Outfit is the PC's own
// chosen layer list, which can name pieces it no longer holds. Sellers lists,
// per good, who in the PC's huddle holds or stocks it. Coins is the PC's purse,
// for the creator's buy section (LLM-727).
type FarmerWardrobe struct {
	Categories []FarmerWardrobeCategory            `json:"categories"`
	Items      []FarmerWardrobeItem                `json:"items"`
	Colours    map[string][]int                    `json:"colours"`
	Dyes       []FarmerDye                         `json:"dyes"`
	Goods      map[ItemKind]FarmerWardrobeGood     `json:"goods"`
	Held       []ItemKind                          `json:"held"`
	Outfit     json.RawMessage                     `json:"outfit,omitempty"`
	Sellers    map[ItemKind][]FarmerWardrobeSeller `json:"sellers"`
	Coins      int                                 `json:"coins"`
}

var farmerWardrobeCategories = []FarmerWardrobeCategory{
	{ID: "body", Label: "Body", Required: true},
	{ID: "hair", Label: "Hair"},
	{ID: "beard", Label: "Beard"},
	{ID: "head", Label: "Hat and coif"},
	{ID: "shirt", Label: "Shirt"},
	{ID: "over", Label: "Waistcoat and bodice"},
	{ID: "belt", Label: "Belt"},
	{ID: "neck", Label: "Cloak and neckerchief"},
	{ID: "face", Label: "Spectacles"},
	{ID: "lower", Label: "Breeches and skirt"},
	{ID: "legs", Label: "Stockings"},
	{ID: "feet", Label: "Shoes"},
	{ID: "hands", Label: "Gloves"},
}

// farmerColours: skin takes all 18 ramps; hair, c3 and c4 keep the natural
// ones (earth tones, greys, muted blues and greens — Jeff, 10-07). White hair
// (hair 58), a muted tan (c3 48) and charcoal (c4 59) are our own ramps
// (LLM-966, client DyePalettes), all undyed.
var farmerColours = map[string][]int{
	"skin": {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17},
	"hair": {0, 1, 2, 3, 4, 5, 7, 16, 17, 19, 22, 23, 24, 26, 27, 29, 30, 31, 34, 36, 37, 39, 43, 45, 50, 53, 58},
	"c3":   {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 14, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 32, 34, 35, 43, 47, 48},
	"c4":   {0, 1, 2, 3, 4, 5, 6, 7, 10, 11, 13, 14, 15, 16, 17, 19, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 40, 51, 52, 57, 59},
}

// wardrobeItem builds an item from rig layer names (salemLayerOrder). A
// leading "<" marks a behind layer. Each layer names its curved sheet unless
// the rig draws it once for both figures.
func wardrobeItem(category, id, label string, slots []string, layers ...string) FarmerWardrobeItem {
	item := FarmerWardrobeItem{ID: id, Category: category, Label: label, Slots: slots}
	for _, name := range layers {
		var layer FarmerWardrobeLayer
		if strings.HasPrefix(name, "<") {
			layer.Behind = true
			name = name[1:]
		}
		layer.Order = slices.Index(salemLayerOrder, name)
		if layer.Order < 0 {
			panic("sim/wardrobe: " + name + " is not a rig layer")
		}
		layer.Sheet = SalemSheetRoot + name + ".png"
		if !salemSharedLayers[name] {
			layer.Curved = SalemSheetRoot + name + "_curved.png"
		}
		item.Layers = append(item.Layers, layer)
	}
	return item
}

// sold marks an item a player must hold the good kind to wear.
func sold(kind ItemKind, item FarmerWardrobeItem) FarmerWardrobeItem {
	item.Good = kind
	return item
}

// fixed gives an item ramps the player does not choose.
func fixed(ramps map[string]int, item FarmerWardrobeItem) FarmerWardrobeItem {
	item.Fixed = ramps
	return item
}

// The iron of a buckle, and the finer wire of a spectacle frame (the
// tool_metal ramps the rig's review renders were judged in).
var (
	ironBuckle = map[string]int{"tool_metal": 1}
	wireFrame  = map[string]int{"tool_metal": 3}
)

// farmerDyes split the cloth colours (c3, c4) into dye families (LLM-710).
// Every colour in farmerColours that no dye names is undyed — greys, browns,
// tans, oatmeal — and free. Hair and skin colours are always free.
var farmerDyes = []FarmerDye{
	{Good: "indigo", Colours: map[string][]int{"c3": {2, 4, 5, 6, 7, 8, 9, 14}, "c4": {4, 5, 6, 7, 10, 11}}},
	{Good: "greenweed", Colours: map[string][]int{"c3": {11, 19, 21, 22, 23, 24}, "c4": {13, 14, 15, 16, 17, 19, 21, 22, 23, 24}}},
	{Good: "weld", Colours: map[string][]int{"c3": {25, 26, 27}, "c4": {28, 29, 30, 31, 32, 33, 34}}},
	{Good: "madder", Colours: map[string][]int{"c3": {29, 34, 35}, "c4": {35, 40}}},
	{Good: "logwood", Colours: map[string][]int{"c3": {43, 47}, "c4": {51, 52, 57}}},
}

// farmerUndyed is the colour a slot falls back to when its dye is no longer
// held: a tan and a brown, both undyed.
var farmerUndyed = map[string]int{"c3": 28, "c4": 27}

// dyeFor maps slot → colour index → the dye good that colour needs.
var dyeFor = func() map[string]map[int]ItemKind {
	out := map[string]map[int]ItemKind{}
	for _, d := range farmerDyes {
		for slot, indexes := range d.Colours {
			if out[slot] == nil {
				out[slot] = map[int]ItemKind{}
			}
			for _, i := range indexes {
				out[slot][i] = d.Good
			}
		}
	}
	return out
}()

var (
	slotsSkin = []string{"skin"}
	slotsHair = []string{"hair"}
	slotsC3   = []string{"c3"}
	slotsC4   = []string{"c4"}
	slotsC4C3 = []string{"c4", "c3"}
	slotsNone = []string{}
)

// farmerWardrobeItems: each good keeps its item kind from LLM-710, worn as
// the rig's nearest piece (the item kinds' labels follow, migration
// LLM-966-wardrobe). The felt hat with the tall crown and the buckled shoes
// are drawn for visitors and are not offered.
var farmerWardrobeItems = []FarmerWardrobeItem{
	wardrobeItem("body", "human", "Human", slotsSkin, "body"),

	wardrobeItem("hair", "collar", "Collar-length", slotsHair, "hair"),
	wardrobeItem("hair", "cropped", "Cropped", slotsHair, "hair_cropped"),
	wardrobeItem("hair", "bushy", "Bushy", slotsHair, "hair_bushy"),
	wardrobeItem("hair", "bound", "Bound up", slotsHair, "hair_bound"),
	wardrobeItem("hair", "bob", "Bob", slotsHair, "hair_bob"),
	wardrobeItem("hair", "bob_fringe", "Bob with fringe", slotsHair, "hair_bob_fringe"),
	wardrobeItem("hair", "long", "Long", slotsHair, "hair_long"),
	wardrobeItem("hair", "balding", "Balding", slotsHair, "hair_balding"),

	wardrobeItem("beard", "beard_short", "Short beard", slotsHair, "beard_short"),
	wardrobeItem("beard", "beard_long", "Long beard", slotsHair, "beard"),

	sold("headscarf", wardrobeItem("head", "coif", "Coif", slotsC4, "coif")),
	sold("felt_hat", wardrobeItem("head", "soft_hat", "Felt hat", slotsC4C3, "hat_soft")),
	sold("brimmed_hat", wardrobeItem("head", "low_hat", "Brimmed hat", slotsC4C3, "hat_low")),
	sold("straw_hat", wardrobeItem("head", "straw_hat", "Straw hat", slotsC4C3, "hat_straw")),

	// The linen shirt is free to wear; the village's linen_shirt good is the
	// working garment villagers wear out (LLM-710).
	wardrobeItem("shirt", "shirt", "Linen shirt", slotsC4, "shirt"),

	sold("vest", wardrobeItem("over", "waistcoat", "Waistcoat", slotsC3, "waistcoat")),
	sold("long_dress", wardrobeItem("over", "bodice", "Bodice", slotsC3, "bodice")),

	sold("suspenders", fixed(ironBuckle, wardrobeItem("belt", "belt", "Belt", slotsC3, "belt"))),

	sold("cloak", wardrobeItem("neck", "cloak", "Cloak", slotsC3, "<cloak_back", "cloak")),
	sold("mantled_cloak", wardrobeItem("neck", "cloak_cape", "Cloak and cape", slotsC3, "<cloak_back", "cloak", "cape")),
	sold("mantle", wardrobeItem("neck", "cape", "Cape", slotsC3, "cape")),
	sold("scarf", wardrobeItem("neck", "neckerchief", "Neckerchief", slotsC4, "neckerchief")),

	sold("spectacles", fixed(wireFrame, wardrobeItem("face", "spectacles", "Spectacles", slotsNone, "spectacles"))),

	wardrobeItem("lower", "breeches", "Breeches", slotsC3, "breeches"),
	wardrobeItem("lower", "skirt", "Skirt", slotsC3, "skirt"),

	sold("stockings", wardrobeItem("legs", "stockings", "Stockings", slotsC3, "stockings")),

	wardrobeItem("feet", "shoes", "Shoes", slotsC4, "shoes"),
	sold("boots", wardrobeItem("feet", "boots", "Boots", slotsC4, "boots")),
	sold("cuffed_boots", wardrobeItem("feet", "cuffed_boots", "Cuffed boots", slotsC4, "cuffed_boots")),

	sold("gloves", wardrobeItem("hands", "gloves", "Gloves", slotsC4, "gloves")),
}

// WardrobeGoods is every good the wardrobe sells: the sold pieces, then the
// dyes, in wardrobe order.
func WardrobeGoods() []ItemKind {
	var out []ItemKind
	for _, item := range farmerWardrobeItems {
		if item.Good != "" {
			out = append(out, item.Good)
		}
	}
	for _, d := range farmerDyes {
		out = append(out, d.Good)
	}
	return out
}

// PlayerWardrobe returns the wardrobe the creator offers, priced from the
// world's catalog. Held and Outfit are the caller's; see PCWardrobe.
func PlayerWardrobe(w *World) FarmerWardrobe {
	goods := make(map[ItemKind]FarmerWardrobeGood)
	for _, kind := range WardrobeGoods() {
		good := FarmerWardrobeGood{Label: string(kind)}
		if def := w.ItemKinds[kind]; def != nil && def.DisplayLabel != "" {
			good.Label = def.DisplayLabel
		}
		if r := w.Recipes[kind]; r != nil {
			good.Price = r.RetailPrice
		}
		goods[kind] = good
	}
	return FarmerWardrobe{
		Categories: farmerWardrobeCategories,
		Items:      farmerWardrobeItems,
		Colours:    farmerColours,
		Dyes:       farmerDyes,
		Goods:      goods,
		Held:       []ItemKind{},
		Sellers:    map[ItemKind][]FarmerWardrobeSeller{},
	}
}

// PCWardrobe is the pc/wardrobe command: the wardrobe, the wardrobe goods the
// login's PC holds, and the PC's chosen outfit. A login with no PC yet (the
// creator's first run) gets an empty Held and no Outfit.
func PCWardrobe(loginUsername string) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			wardrobe := PlayerWardrobe(w)
			id, ok := findPCByLoginUsername(w, loginUsername)
			if !ok {
				return wardrobe, nil
			}
			a := w.Actors[id]
			for _, kind := range WardrobeGoods() {
				if a.Goods.Count(kind) > 0 {
					wardrobe.Held = append(wardrobe.Held, kind)
				}
			}
			wardrobe.Outfit = w.chosenOutfit(id)
			wardrobe.Sellers = wardrobeSellers(w, id)
			wardrobe.Coins = a.Coins
			return wardrobe, nil
		},
	}
}

// wardrobeSellers lists, per wardrobe good, the villagers in the PC's huddle
// who hold it or keep a restock line for it — the people the creator can send
// a pc/pay offer to. A villager whose display name another huddle member
// shares is left out: pc/pay refuses an ambiguous seller name. Sellers are
// sorted by name so the payload is stable.
func wardrobeSellers(w *World, pcID ActorID) map[ItemKind][]FarmerWardrobeSeller {
	out := map[ItemKind][]FarmerWardrobeSeller{}
	pc := w.Actors[pcID]
	if pc == nil || pc.CurrentHuddleID == "" {
		return out
	}
	members := w.actorsByHuddle[pc.CurrentHuddleID]
	names := map[string]int{}
	for peerID := range members {
		if peer := w.Actors[peerID]; peer != nil && peerID != pcID {
			names[strings.ToLower(peer.DisplayName)]++
		}
	}
	for peerID := range members {
		peer := w.Actors[peerID]
		if peer == nil || peerID == pcID {
			continue
		}
		if peer.Kind != KindNPCStateful && peer.Kind != KindNPCShared {
			continue
		}
		if names[strings.ToLower(peer.DisplayName)] > 1 {
			continue
		}
		for _, kind := range WardrobeGoods() {
			held := peer.Goods.Count(kind)
			if held > 0 || peer.RestockPolicy.Manages(kind) {
				out[kind] = append(out[kind], FarmerWardrobeSeller{Name: peer.DisplayName, Held: held})
			}
		}
	}
	for _, sellers := range out {
		sort.Slice(sellers, func(i, j int) bool { return sellers[i].Name < sellers[j].Name })
	}
	return out
}

// OutfitGoods lists the goods a validated layer list needs held: each sold
// piece, and the dye of each dyed colour. Each good is named once.
func OutfitGoods(layers json.RawMessage) []ItemKind {
	var parsed []outfitLayer
	if err := json.Unmarshal(layers, &parsed); err != nil {
		return nil
	}
	var out []ItemKind
	seen := map[ItemKind]bool{}
	add := func(kind ItemKind) {
		if kind != "" && !seen[kind] {
			seen[kind] = true
			out = append(out, kind)
		}
	}
	worn, _ := resolveOutfit(parsed)
	for i, l := range parsed {
		if worn[i].item != nil {
			add(worn[i].item.Good)
		}
		for slot, index := range l.Ramps {
			add(dyeFor[slot][index])
		}
	}
	return out
}

// VisibleOutfit is what an outfit shows while its wearer holds only what held
// reports (nil holds everything): a piece whose good is not held is left off,
// and a colour whose dye is not held falls back to farmerUndyed. A layer whose
// sheet the wardrobe does not know is kept (art the wardrobe never offered),
// its colours held to their dyes like any other. A known sheet whose category
// does not resolve to one whole item (sheets of two items, or an item missing
// a part; never a validated save) is left off, since no item, and so no good
// held, can be found for it. The result is re-encoded; on a parse failure the
// input is returned unchanged.
func VisibleOutfit(layers json.RawMessage, held func(ItemKind) bool) json.RawMessage {
	var parsed []outfitLayer
	if err := json.Unmarshal(layers, &parsed); err != nil {
		return layers
	}
	holds := func(kind ItemKind) bool { return kind == "" || held == nil || held(kind) }
	worn, _ := resolveOutfit(parsed)
	kept := make([]outfitLayer, 0, len(parsed))
	for i, l := range parsed {
		known := len(wardrobeSheets[l.Sheet]) > 0
		if known && (worn[i].item == nil || !holds(worn[i].item.Good)) {
			continue
		}
		ramps := make(map[string]int, len(l.Ramps))
		for slot, index := range l.Ramps {
			if !holds(dyeFor[slot][index]) {
				index = farmerUndyed[slot]
			}
			ramps[slot] = index
		}
		l.Ramps = ramps
		kept = append(kept, l)
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return layers
	}
	return out
}

// wardrobeSheet is one layer of one item: where an outfit's sheet resolves to.
type wardrobeSheet struct {
	item  *FarmerWardrobeItem
	layer FarmerWardrobeLayer
	index int // the layer's position in item.Layers
}

// wardrobeSheets maps each allowed sheet (either figure's) to every item layer
// that draws it. Most sheets belong to one item; a cloak's two sheets are worn
// by the cloak and by the cloak and cape, so which item an outfit wears is
// decided by resolveOutfit from all of the sheets it wears in that category.
var wardrobeSheets = func() map[string][]wardrobeSheet {
	out := make(map[string][]wardrobeSheet)
	for i := range farmerWardrobeItems {
		item := &farmerWardrobeItems[i]
		for j, layer := range item.Layers {
			ws := wardrobeSheet{item: item, layer: layer, index: j}
			out[layer.Sheet] = append(out[layer.Sheet], ws)
			if layer.Curved != "" {
				out[layer.Curved] = append(out[layer.Curved], ws)
			}
		}
	}
	return out
}()

// resolveOutfit names the item layer each entry of an outfit is, by category:
// the item worn in a category is the one whose layers are exactly the sheets
// worn there. An entry whose sheet the wardrobe does not know, or whose
// category does not resolve, is left zero (item nil), and err names the first
// category that does not resolve: sheets of two items, or an item missing a
// part. Every item that draws a sheet is in the same category
// (TestPlayerWardrobe_Consistent), and no two items draw the same sheets.
func resolveOutfit(layers []outfitLayer) ([]wardrobeSheet, error) {
	out := make([]wardrobeSheet, len(layers))
	// The categories in the order first worn, so err is deterministic.
	var categories []string
	byCategory := map[string][]int{}
	for i, l := range layers {
		candidates := wardrobeSheets[l.Sheet]
		if len(candidates) == 0 {
			continue
		}
		category := candidates[0].item.Category
		if _, seen := byCategory[category]; !seen {
			categories = append(categories, category)
		}
		byCategory[category] = append(byCategory[category], i)
	}
	var firstErr error
	for _, category := range categories {
		entries := byCategory[category]
		// The items that draw every sheet worn in this category, and of those
		// the one whose every layer is worn.
		var smallest, exact *FarmerWardrobeItem
		for i := range farmerWardrobeItems {
			item := &farmerWardrobeItems[i]
			if item.Category != category {
				continue
			}
			covered := map[int]bool{}
			drawsAll := true
			for _, e := range entries {
				j := itemLayerIndex(item, layers[e].Sheet)
				if j < 0 {
					drawsAll = false
					break
				}
				covered[j] = true
			}
			if !drawsAll {
				continue
			}
			if len(covered) == len(item.Layers) {
				exact = item
			}
			if smallest == nil || len(item.Layers) < len(smallest.Layers) {
				smallest = item
			}
		}
		switch {
		case exact != nil:
			for _, e := range entries {
				j := itemLayerIndex(exact, layers[e].Sheet)
				out[e] = wardrobeSheet{item: exact, layer: exact.Layers[j], index: j}
			}
		case smallest == nil:
			if firstErr == nil {
				firstErr = fmt.Errorf("%w: two items in %q", ErrInvalidOutfit, category)
			}
		default:
			if firstErr == nil {
				firstErr = fmt.Errorf("%w: %q is missing a part", ErrInvalidOutfit, smallest.ID)
			}
		}
	}
	return out, firstErr
}

// itemLayerIndex is the index of the item's layer drawn by sheet (either
// figure's), or -1.
func itemLayerIndex(item *FarmerWardrobeItem, sheet string) int {
	for j, layer := range item.Layers {
		if layer.Sheet == sheet || (layer.Curved != "" && layer.Curved == sheet) {
			return j
		}
	}
	return -1
}

// outfitLayer is one entry of a rig sprite's layer list (npc_sprite.layers).
type outfitLayer struct {
	Sheet  string         `json:"sheet"`
	Ramps  map[string]int `json:"ramps"`
	Behind bool           `json:"behind,omitempty"`
}

// ValidateFarmerOutfit holds a submitted layer list to the wardrobe and returns
// it re-encoded (unknown keys dropped). The body comes first and its sheet
// picks the figure: every layer the rig draws per figure must be that
// figure's sheet, while a layer drawn once for both (hair, hats) fits either.
// Every sheet is a wardrobe sheet worn once, with its layer's behind flag;
// each category is worn by one whole item (resolveOutfit); the front layers
// rise in the rig's layer order; and every layer names exactly its item's
// ramp slots, each with an allowed colour, and its item's fixed ramps.
func ValidateFarmerOutfit(raw json.RawMessage) (json.RawMessage, error) {
	var layers []outfitLayer
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&layers); err != nil {
		return nil, fmt.Errorf("%w: layers must be an array of {sheet, ramps, behind?}", ErrInvalidOutfit)
	}
	if len(layers) == 0 || len(layers) > maxOutfitLayers {
		return nil, fmt.Errorf("%w: between 1 and %d layers", ErrInvalidOutfit, maxOutfitLayers)
	}
	for i, l := range layers {
		if len(wardrobeSheets[l.Sheet]) == 0 {
			return nil, fmt.Errorf("%w: layer %d: sheet %q is not in the wardrobe", ErrInvalidOutfit, i, l.Sheet)
		}
	}
	worn, err := resolveOutfit(layers)
	if err != nil {
		return nil, err
	}
	// The figure, from the body's sheet: curved when it is the body's curved
	// sheet (the first-layer check below holds layers[0] to the body).
	curved := worn[0].layer.Curved != "" && layers[0].Sheet == worn[0].layer.Curved
	figure := "straight"
	if curved {
		figure = "curved"
	}
	seenSheets := make(map[string]bool, len(layers))
	// Per worn item: which of its layers came in, and the colours of the first
	// one (every layer of an item takes the same colours).
	itemLayers := make(map[string]map[int]bool, len(layers))
	itemRamps := make(map[string]map[string]int, len(layers))
	lastOrder := -1
	for i, l := range layers {
		ws := worn[i]
		if i == 0 && ws.item.Category != "body" {
			return nil, fmt.Errorf("%w: the first layer must be the body", ErrInvalidOutfit)
		}
		if seenSheets[l.Sheet] {
			return nil, fmt.Errorf("%w: layer %d: sheet %q is worn twice", ErrInvalidOutfit, i, l.Sheet)
		}
		if ws.layer.Curved != "" {
			want := ws.layer.Sheet
			if curved {
				want = ws.layer.Curved
			}
			if l.Sheet != want {
				return nil, fmt.Errorf("%w: layer %d: the %s figure wears %q", ErrInvalidOutfit, i, figure, want)
			}
		}
		seenSheets[l.Sheet] = true
		if l.Behind != ws.layer.Behind {
			return nil, fmt.Errorf("%w: layer %d: behind must be %t", ErrInvalidOutfit, i, ws.layer.Behind)
		}
		if !l.Behind {
			if ws.layer.Order <= lastOrder {
				return nil, fmt.Errorf("%w: layer %d is out of order", ErrInvalidOutfit, i)
			}
			lastOrder = ws.layer.Order
		}
		if len(l.Ramps) != len(ws.item.Slots)+len(ws.item.Fixed) {
			return nil, fmt.Errorf("%w: layer %d: ramps must name %v and %v", ErrInvalidOutfit, i, ws.item.Slots, ws.item.Fixed)
		}
		for slot, want := range ws.item.Fixed {
			if index, ok := l.Ramps[slot]; !ok || index != want {
				return nil, fmt.Errorf("%w: layer %d: ramps must name %v and %v", ErrInvalidOutfit, i, ws.item.Slots, ws.item.Fixed)
			}
		}
		for _, slot := range ws.item.Slots {
			index, ok := l.Ramps[slot]
			if !ok {
				return nil, fmt.Errorf("%w: layer %d: ramps must name %v and %v", ErrInvalidOutfit, i, ws.item.Slots, ws.item.Fixed)
			}
			if !containsInt(farmerColours[slot], index) {
				return nil, fmt.Errorf("%w: layer %d: colour %d is not offered for %s", ErrInvalidOutfit, i, index, slot)
			}
		}
		if itemLayers[ws.item.ID] == nil {
			itemLayers[ws.item.ID] = map[int]bool{}
			itemRamps[ws.item.ID] = l.Ramps
		}
		if itemLayers[ws.item.ID][ws.index] {
			return nil, fmt.Errorf("%w: layer %d: that part of %q is worn twice", ErrInvalidOutfit, i, ws.item.ID)
		}
		itemLayers[ws.item.ID][ws.index] = true
		for slot, index := range itemRamps[ws.item.ID] {
			if l.Ramps[slot] != index {
				return nil, fmt.Errorf("%w: layer %d: every part of %q takes the same colours", ErrInvalidOutfit, i, ws.item.ID)
			}
		}
	}
	out, err := json.Marshal(layers)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidOutfit, err)
	}
	return out, nil
}

// OutfitAsKnownHere is a layer list from another village, as far as this one has it: a layer
// that is not in our wardrobe is left out, and so is a piece of which a part is missing then.
// nil when what is left is no person. The result has passed ValidateFarmerOutfit.
func OutfitAsKnownHere(raw json.RawMessage) json.RawMessage {
	var layers []outfitLayer
	if err := json.Unmarshal(raw, &layers); err != nil {
		return nil
	}
	known := layers[:0]
	for _, l := range layers {
		if len(wardrobeSheets[l.Sheet]) > 0 {
			known = append(known, l)
		}
	}
	data, err := json.Marshal(known)
	if err != nil {
		return nil
	}
	out, err := ValidateFarmerOutfit(VisibleOutfit(data, nil))
	if err != nil {
		return nil
	}
	return out
}

// plainOutfit is the look of a player from another village whose own look is none that we know:
// what everybody can wear here without a good.
var plainOutfit = func() json.RawMessage {
	raw, err := OutfitLayers(false, []OutfitPiece{
		{Layer: "body", Ramps: map[string]int{"skin": 4}}, {Layer: "shoes", Ramps: map[string]int{"c4": farmerUndyed["c4"]}},
		{Layer: "breeches", Ramps: map[string]int{"c3": farmerUndyed["c3"]}}, {Layer: "shirt", Ramps: map[string]int{"c4": farmerUndyed["c4"]}},
		{Layer: "hair", Ramps: map[string]int{"hair": 1}},
	})
	if err != nil {
		panic(err) // TestPlainOutfit
	}
	return raw
}()

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// pcOutfitNamespace is the UUIDv5 namespace of outfit sprite ids.
var pcOutfitNamespace = [16]byte{0x69, 0x1f, 0x0c, 0x02, 0x7a, 0x3e, 0x4b, 0x5d, 0x9c, 0x81, 0x2e, 0x4f, 0x60, 0xa7, 0x13, 0xd5}

// OutfitSpriteID is the npc_sprite id of an actor's own outfit (a player's, or
// a villager's dressed in the editor): a UUIDv5 of the actor id, so every
// save upserts the same row and no actor accumulates sprites.
func OutfitSpriteID(id ActorID) SpriteID {
	h := sha1.New()
	h.Write(pcOutfitNamespace[:])
	h.Write([]byte(id))
	sum := h.Sum(nil)
	sum[6] = (sum[6] & 0x0f) | 0x50
	sum[8] = (sum[8] & 0x3f) | 0x80
	return SpriteID(fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16]))
}

// OutfitPiece is one rig layer that somebody wears, by its name in salemLayerOrder,
// with the colour of each ramp slot.
type OutfitPiece struct {
	Layer string
	Ramps map[string]int
}

// OutfitLayers writes pieces as the layer list of an npc_sprite row, in the order
// the rig stacks them, with the sheets of the curved or the straight figure. The
// body must be among them. It does not ask whether a player may wear them.
func OutfitLayers(curved bool, pieces []OutfitPiece) (json.RawMessage, error) {
	var body, behind, front []outfitLayer
	sorted := slices.Clone(pieces)
	slices.SortStableFunc(sorted, func(a, b OutfitPiece) int {
		return slices.Index(salemLayerOrder, a.Layer) - slices.Index(salemLayerOrder, b.Layer)
	})
	for i, p := range sorted {
		if !slices.Contains(salemLayerOrder, p.Layer) {
			return nil, fmt.Errorf("%w: %s is not a rig layer", ErrInvalidOutfit, p.Layer)
		}
		if i > 0 && sorted[i-1].Layer == p.Layer {
			return nil, fmt.Errorf("%w: %s is worn twice", ErrInvalidOutfit, p.Layer)
		}
		sheet := SalemSheetRoot + p.Layer + ".png"
		if curved && !salemSharedLayers[p.Layer] {
			sheet = SalemSheetRoot + p.Layer + "_curved.png"
		}
		l := outfitLayer{Sheet: sheet, Ramps: p.Ramps}
		switch p.Layer {
		case "body":
			body = append(body, l)
		case "cloak_back":
			l.Behind = true
			behind = append(behind, l)
		default:
			front = append(front, l)
		}
	}
	if len(body) != 1 {
		return nil, fmt.Errorf("%w: no body", ErrInvalidOutfit)
	}
	return json.Marshal(slices.Concat(body, behind, front))
}

// NewOutfitSprite builds the rig sprite for an actor's outfit from a validated
// layer list, on the salem_base rig. Sheet is the body layer's sheet (what a
// one-sheet consumer would show); the name is the actor's, cut to
// npc_sprite.name's 100. The sheets are packed in the client, so the sprite
// belongs to no tileset pack.
func NewOutfitSprite(id ActorID, characterName string, layers json.RawMessage) (*Sprite, error) {
	var parsed []outfitLayer
	if err := json.Unmarshal(layers, &parsed); err != nil || len(parsed) == 0 {
		return nil, fmt.Errorf("%w: no layers", ErrInvalidOutfit)
	}
	name := []rune(strings.TrimSpace(characterName))
	if len(name) > 100 {
		name = name[:100]
	}
	return &Sprite{
		ID:          OutfitSpriteID(id),
		Name:        string(name),
		Sheet:       parsed[0].Sheet,
		FrameWidth:  salemCellSize,
		FrameHeight: salemCellSize,
		Animations:  []SpriteAnimation{},
		Behaviors:   []string{},
		RenderScale: salemRenderScale,
		AnchorY:     salemAnchorY,
		Rig:         SalemRig,
		Layers:      layers,
	}, nil
}

func wardrobeItemByID(id string) *FarmerWardrobeItem {
	for i := range farmerWardrobeItems {
		if farmerWardrobeItems[i].ID == id {
			return &farmerWardrobeItems[i]
		}
	}
	return nil
}
