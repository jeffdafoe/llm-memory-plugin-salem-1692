package sim

import (
	"slices"
	"strings"
	"time"
	"unicode"
)

// story_useful_hands.go — LLM-1716. What the chapter "Useful Hands" needs beyond the beats
// themselves: that there is always something to mend for a player who is to mend something,
// that the words say where it is, and the player's letter on a post of the house lots.

// brokenPlaceholder stands in a beat's text for the nearest thing to a direction: what is
// broken, and where ("A rail has come down on the fence by the Mill."). With nothing broken the
// text goes without it.
const brokenPlaceholder = "{broken}"

// hutOwnerPlaceholder stands in a beat's text for whoever owns the watch hut.
const hutOwnerPlaceholder = "{hut_owner}"

// SurveyPostAssetID is the post at the corner of a house lot (migration LLM-1556). The post is
// the lot.
const SurveyPostAssetID AssetID = "4c983a73-be4c-5dc9-ac23-b03e01bebc5e"

// surveyCategory is the asset category of the lots' posts and stakes.
const surveyCategory = "survey"

// lotVisitTiles is how near a lot's stake counts as having gone to look at the lots. The lane
// between them is three tiles from either side.
const lotVisitTiles = 3

// lotMarkPrefix begins the tag of a post with a player's letter on it: lot-mark:<letter>:<actor
// id>. The client draws the letter, which is a capital, or "+" for a name that begins with none.
const lotMarkPrefix = "lot-mark:"

// brokenForStory gives the break a player can best be sent to: a small one that nobody is
// mending, else any other. nil when everything in the village is whole.
func brokenForStory(w *World) *VillageObject {
	var best *VillageObject
	for _, obj := range w.VillageObjects {
		if PublicWorksKind(obj) == "" || objectUnderRepair(w, obj.ID, "") {
			continue
		}
		minor := PublicWorksKind(obj) == PublicWorksMinor
		bestMinor := best != nil && PublicWorksKind(best) == PublicWorksMinor
		// Go gives a map in no fixed order: the lowest id wins, so the words stay the same.
		if best == nil || (minor && !bestMinor) || (minor == bestMinor && obj.ID < best.ID) {
			best = obj
		}
	}
	return best
}

// hutOwnerName is the name of whoever owns the watch hut, the one with the lowest id of several.
func hutOwnerName(w *World) string {
	var hut *VillageObject
	for _, obj := range w.VillageObjects {
		if obj.HasTag(TagWatchHut) && (hut == nil || obj.ID < hut.ID) {
			hut = obj
		}
	}
	if hut != nil {
		if owner := w.Actors[hut.OwnerActorID]; owner != nil && owner.DisplayName != "" {
			return owner.DisplayName
		}
	}
	return "The farmer"
}

// withPlaces fills in what the village knows and the text does not: what is broken, whose hut
// it is, and who the constable is. The world is asked only when a text has such a place.
func (v StoryView) withPlaces(w *World) StoryView {
	fill := func(text string) string {
		if strings.Contains(text, hutOwnerPlaceholder) {
			text = strings.ReplaceAll(text, hutOwnerPlaceholder, hutOwnerName(w))
		}
		if strings.Contains(text, constablePlaceholder) {
			text = strings.ReplaceAll(text, constablePlaceholder, constableName(w))
		}
		if !strings.Contains(text, brokenPlaceholder) {
			return text
		}
		fact := ""
		if obj := brokenForStory(w); obj != nil {
			fact = DamageFact(w.VillageObjects, w.Structures, w.Assets, obj) + "."
		}
		return strings.TrimSpace(strings.ReplaceAll(text, brokenPlaceholder, fact))
	}
	if v.Mission != nil {
		v.Mission.Text = fill(v.Mission.Text)
	}
	for i := range v.Unseen {
		v.Unseen[i].Text = fill(v.Unseen[i].Text)
	}
	return v
}

// storyBeatPossible reports whether this village has what a beat needs. A village can be without
// house lots, a watch hut or a cow, and a player is not to wait there for ever: such a beat is
// passed over.
func storyBeatPossible(w *World, actor *Actor, m *StoryMission) bool {
	anyObject := func(is func(*VillageObject) bool) bool {
		for _, obj := range w.VillageObjects {
			if is(obj) {
				return true
			}
		}
		return false
	}
	switch m.Trigger {
	case StoryTriggerWatchKept:
		return anyObject(func(obj *VillageObject) bool { return obj.HasTag(TagWatchHut) })
	case StoryTriggerLotsVisited:
		return anyObject(func(obj *VillageObject) bool { return obj.AssetID == SurveyPostAssetID })
	case StoryTriggerLotAsked:
		return villageConstable(w) != nil && lotToGive(w, actor.ID)
	case StoryTriggerCampOnLot:
		return ownLot(houseLots(w), actor.ID) != nil
	case StoryTriggerThingMended:
		// Also what somebody is mending at this moment: it shows that things break here.
		if anyObject(func(obj *VillageObject) bool { return PublicWorksKind(obj) != "" }) {
			return true
		}
		objs, _ := minorWorkCandidates(w)
		return len(objs) > 0
	case StoryTriggerAnimalFed:
		for _, a := range w.Actors {
			if a.Yield != nil {
				return true
			}
		}
		return false
	}
	return true
}

// hasOpenStoryBeat reports whether the player has an open beat of this kind.
func (w *World) hasOpenStoryBeat(id ActorID, kind StoryTriggerKind) bool {
	for missionID, p := range w.StoryProgress[id] {
		if m := w.StoryMissions[missionID]; m != nil && p.Open() && m.Trigger == kind {
			return true
		}
	}
	return false
}

// tendStoryMending keeps something broken for every player who is to mend something and has the
// page open, and tells them when the place they were sent to has changed: a villager may have
// been there first. It runs with the presence sweep. A break made for a player asks neither the
// chance nor the cap of the minor works, which are for the village's own pace.
func tendStoryMending(w *World, now time.Time, rng DamageRoller) {
	stale := PCPresenceStaleAfter(w)
	for _, actor := range w.Actors {
		if !hasStory(actor) || PCPresenceStale(actor.LastPCSeenAt, now, stale) || !w.hasOpenStoryBeat(actor.ID, StoryTriggerThingMended) {
			delete(w.storyBrokenTold, actor.ID)
			continue
		}
		if brokenForStory(w) == nil {
			breakForStory(w, now, rng)
		}
		told := VillageObjectID("")
		if obj := brokenForStory(w); obj != nil {
			told = obj.ID
		}
		if last, ok := w.storyBrokenTold[actor.ID]; ok && last == told {
			continue
		}
		if w.storyBrokenTold == nil {
			w.storyBrokenTold = make(map[ActorID]VillageObjectID)
		}
		w.storyBrokenTold[actor.ID] = told
		w.emitStoryChanged(actor, now)
	}
}

// breakForStory breaks one small thing.
func breakForStory(w *World, now time.Time, rng DamageRoller) {
	objs, variants := minorWorkCandidates(w)
	if len(objs) == 0 || rng == nil {
		return
	}
	obj := objs[pick(rng, len(objs))]
	vs := variants[obj.ID]
	damageMinor(w, obj, vs[pick(rng, len(vs))], now)
}

// atHouseLots reports whether an actor stands at the lots.
func atHouseLots(w *World, actor *Actor) bool {
	if actor.InsideStructureID != "" {
		return false
	}
	for _, obj := range w.VillageObjects {
		if a := w.Assets[obj.AssetID]; a != nil && a.Category == surveyCategory && obj.Pos.Tile().Chebyshev(actor.Pos) <= lotVisitTiles {
			return true
		}
	}
	return false
}

// lotMarks lists the letter tags of a post.
func lotMarks(obj *VillageObject) []string {
	var out []string
	for _, tag := range obj.Tags {
		if strings.HasPrefix(tag, lotMarkPrefix) {
			out = append(out, tag)
		}
	}
	return out
}

// markLot puts the player's letter on a post: one with no letter yet, else the one with the
// fewest. Nothing when they have theirs, or the village has no lots.
func markLot(w *World, actor *Actor, now time.Time) {
	var best *VillageObject
	for _, obj := range w.VillageObjects {
		if obj.AssetID != SurveyPostAssetID {
			continue
		}
		for _, tag := range lotMarks(obj) {
			if strings.HasSuffix(tag, ":"+string(actor.ID)) {
				return
			}
		}
		if best == nil || len(lotMarks(obj)) < len(lotMarks(best)) || (len(lotMarks(obj)) == len(lotMarks(best)) && obj.ID < best.ID) {
			best = obj
		}
	}
	if best == nil {
		return
	}
	best.Tags = append(best.Tags, lotMarkPrefix+lotLetter(actor.DisplayName)+":"+string(actor.ID))
	w.emit(&VillageObjectTagsUpdated{ObjectID: best.ID, Tags: slices.Clone(best.Tags), At: now})
}

// unmarkLots takes the player's letter away (a story begun anew).
func unmarkLots(w *World, id ActorID, now time.Time) {
	for _, obj := range w.VillageObjects {
		kept := slices.DeleteFunc(slices.Clone(obj.Tags), func(tag string) bool {
			return strings.HasPrefix(tag, lotMarkPrefix) && strings.HasSuffix(tag, ":"+string(id))
		})
		if len(kept) != len(obj.Tags) {
			obj.Tags = kept
			w.emit(&VillageObjectTagsUpdated{ObjectID: obj.ID, Tags: slices.Clone(kept), At: now})
		}
	}
}

// lotLetter is the first letter of a name, as a capital from A to Z, or "+".
func lotLetter(name string) string {
	for _, r := range name {
		if r = unicode.ToUpper(r); r >= 'A' && r <= 'Z' {
			return string(r)
		}
		break
	}
	return "+"
}
