package sim

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// house_lots.go — LLM-1725. A house lot that belongs to a player. A lot is its survey post
// (LLM-1556), and its owner is the owner of the post. The town gives a player a lot in the story
// chapter "Ground of Your Own"; nobody else can pitch a tent there.

// lotGroundReach is how far from its post, in tiles, a lot's cleared ground can begin.
const lotGroundReach = 5

// constablePlaceholder stands in a beat's text for the constable's name.
const constablePlaceholder = "{constable}"

// houseLot is one lot of the village.
type houseLot struct {
	Post *VillageObject
	// Ground is the smallest rectangle round the lot's patch of cleared earth, in tiles. The
	// grass in its corners belongs to the lot too.
	Ground Area
}

// houseLots lists the lots that have ground, by the id of their post. A post with no cleared
// earth near it is no lot: nothing says where it lies. Nor is the second of two posts at the same
// patch, as when somebody paints two patches into one: ground has one owner. A post that has an
// owner comes first there.
func houseLots(w *World) []houseLot {
	var found []houseLot
	for _, id := range slices.Sorted(maps.Keys(w.VillageObjects)) {
		post := w.VillageObjects[id]
		if post == nil || post.AssetID != SurveyPostAssetID {
			continue
		}
		if ground, ok := lotGround(w.Terrain, post.Pos.Tile()); ok {
			found = append(found, houseLot{Post: post, Ground: ground})
		}
	}
	return slices.DeleteFunc(slices.Clone(found), func(lot houseLot) bool {
		return slices.ContainsFunc(found, func(other houseLot) bool {
			if other.Post == lot.Post || other.Ground != lot.Ground {
				return false
			}
			if owned := other.Post.OwnerActorID != ""; owned != (lot.Post.OwnerActorID != "") {
				return owned
			}
			return other.Post.ID < lot.Post.ID
		})
	})
}

// lotGround finds the patch of cleared earth that lies nearest to a post, and the rectangle
// round it. Two lots can lie a few tiles apart, so it is the nearest patch and not the first.
func lotGround(land *Terrain, post TilePos) (Area, bool) {
	cleared := func(t TilePos) bool {
		tile, ok := land.At(t.X, t.Y)
		return ok && tile == TerrainCleared
	}
	var start TilePos
	best := -1
	for dy := -lotGroundReach; dy <= lotGroundReach; dy++ {
		for dx := -lotGroundReach; dx <= lotGroundReach; dx++ {
			t := TilePos{X: post.X + dx, Y: post.Y + dy}
			if far := dx*dx + dy*dy; (best < 0 || far < best) && cleared(t) {
				start, best = t, far
			}
		}
	}
	if best < 0 {
		return Area{}, false
	}
	// Walk over the whole patch, from tile to tile.
	low, high := start, start
	seen := map[TilePos]bool{start: true}
	for next := []TilePos{start}; len(next) > 0; {
		t := next[len(next)-1]
		next = next[:len(next)-1]
		low = TilePos{X: min(low.X, t.X), Y: min(low.Y, t.Y)}
		high = TilePos{X: max(high.X, t.X), Y: max(high.Y, t.Y)}
		for _, n := range []TilePos{{X: t.X + 1, Y: t.Y}, {X: t.X - 1, Y: t.Y}, {X: t.X, Y: t.Y + 1}, {X: t.X, Y: t.Y - 1}} {
			if !seen[n] && cleared(n) {
				seen[n] = true
				next = append(next, n)
			}
		}
	}
	return Area{X: low.X, Y: low.Y, W: high.X - low.X + 1, H: high.Y - low.Y + 1}, true
}

// lotAt is the lot that a tile belongs to, nil for none.
func lotAt(lots []houseLot, t TilePos) *houseLot {
	for i := range lots {
		if lots[i].Ground.Has(t.X, t.Y) {
			return &lots[i]
		}
	}
	return nil
}

// ownLot is the player's lot, nil when they have none.
func ownLot(lots []houseLot, id ActorID) *houseLot {
	for i := range lots {
		if id != "" && lots[i].Post.OwnerActorID == id {
			return &lots[i]
		}
	}
	return nil
}

// freeLotFor is the lot the town gives this player: the one whose post has their letter, else
// the first that has no owner. nil when every lot has one.
func freeLotFor(lots []houseLot, id ActorID) *houseLot {
	var free *houseLot
	for i := range lots {
		if lots[i].Post.OwnerActorID != "" {
			continue
		}
		for _, tag := range lotMarks(lots[i].Post) {
			if strings.HasSuffix(tag, ":"+string(id)) {
				return &lots[i]
			}
		}
		if free == nil {
			free = &lots[i]
		}
	}
	return free
}

// lotToGive reports whether the town has a lot for this player: theirs already, or one that is
// free and not promised to another player, who has been told to ask for theirs and has not yet.
func lotToGive(w *World, id ActorID) bool {
	lots := houseLots(w)
	if ownLot(lots, id) != nil {
		return true
	}
	free := 0
	for _, lot := range lots {
		if lot.Post.OwnerActorID == "" {
			free++
		}
	}
	for other := range w.StoryProgress {
		if other != id && ownLot(lots, other) == nil && w.hasOpenStoryBeat(other, StoryTriggerLotAsked) {
			free--
		}
	}
	return free > 0
}

// giveLot makes a lot the player's. Reports whether they have one now.
func giveLot(w *World, actor *Actor, now time.Time) bool {
	lots := houseLots(w)
	if ownLot(lots, actor.ID) != nil {
		return true
	}
	lot := freeLotFor(lots, actor.ID)
	if lot == nil {
		return false
	}
	setLotOwner(w, lot.Post, actor.ID, now)
	return true
}

// takeLots takes the player's lot back (a story begun anew). A tent that stands there stays
// until they strike it.
func takeLots(w *World, id ActorID, now time.Time) {
	for _, obj := range w.VillageObjects {
		if obj.AssetID == SurveyPostAssetID && obj.OwnerActorID == id {
			setLotOwner(w, obj, "", now)
		}
	}
}

func setLotOwner(w *World, post *VillageObject, owner ActorID, now time.Time) {
	post.OwnerActorID = owner
	w.emit(&VillageObjectOwnerChanged{ObjectID: post.ID, OwnerActorID: owner, At: now})
}

// tentOnOwnLot reports whether the player's tent is their home and stands on their own lot.
func tentOnOwnLot(w *World, actor *Actor) bool {
	if !storyTentIsHome(w, actor) {
		return false
	}
	lot := ownLot(houseLots(w), actor.ID)
	tent := w.VillageObjects[VillageObjectID(actor.HomeStructureID)].Pos.Tile()
	return lot != nil && lot.Ground.Has(tent.X, tent.Y)
}

// villageConstable is the constable, the one with the lowest id of several. nil for none.
func villageConstable(w *World) *Actor {
	var found *Actor
	for _, a := range w.Actors {
		if ActorIsConstable(a) && (found == nil || a.ID < found.ID) {
			found = a
		}
	}
	return found
}

// constableName is his name in a beat's text, also while he is away in another village.
func constableName(w *World) string {
	if a := villageConstable(w); a != nil && a.DisplayName != "" {
		return a.DisplayName
	}
	return "the constable"
}
