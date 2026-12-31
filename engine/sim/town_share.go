package sim

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"time"
)

// town_share.go — LLM-1581. The town's firewood for the houses in want.
//
// It lies on the pile by the Meeting House, beside the wood for the fire there (town_wood.go),
// and is counted apart from it (TownShare.SetAside), so that the constable's fire does not eat
// it up.
//
// THE SHARE IS A LAW AND NOT A LOCK (Jeff, 2026-12-30). A house with a week of wood or less and
// little coin may have one load a week. Who stands at the pile reads what his share is, and
// take_wood gives a load to anybody whose house looks for wood, by right or not.
//
//	he takes more than his share ──▶ the constable is by the pile: he is told who it was
//	                             ──▶ he is not: he finds later how much is gone, and not who
//
// Every load is a row in the durable record, and says when it was beyond the share, so the
// Magistrate can find it. The constable is told only of wood that is really gone.

// TownShare is what the town keeps for the houses in want. Durable (world_state.town_share).
type TownShare struct {
	// SetAside is how many bundles lie there for them.
	SetAside int `json:"set_aside,omitempty"`
	// Missing is how many were taken beyond the share and no constable has noticed yet.
	Missing int `json:"missing,omitempty"`
	// Loads is when each house last had a load.
	Loads map[StructureID]time.Time `json:"loads,omitempty"`
}

// Clone returns a copy that shares nothing with t.
func (t TownShare) Clone() TownShare {
	t.Loads = maps.Clone(t.Loads)
	return t
}

const (
	// TownShareEvery is how often a house may have a load.
	TownShareEvery = 7 * 24 * time.Hour
	// townPileSight is how far off, in tiles, a constable sees who is at the pile. It reaches
	// into the Meeting House, whose door is beside it.
	townPileSight = 8
	// townPileCountMinute is when a constable who is in the Meeting House looks over the pile:
	// from four in the afternoon on.
	townPileCountMinute = 16 * 60
)

// ShareRight is whether a house may have a load from the town now, and if not, why.
type ShareRight string

const (
	ShareYes       ShareRight = "yes"
	ShareNoWant    ShareRight = "no_want"    // it has wood for more than a week
	ShareHasCoin   ShareRight = "has_coin"   // it can buy
	ShareSellsWood ShareRight = "sells_wood" // somebody of the house deals in it
	ShareHadLoad   ShareRight = "had_load"   // it has had its load this week
	ShareGone      ShareRight = "gone"       // what was set aside for such houses is gone
)

// ShareOf is the law. The command and the prompt both ask it.
func ShareOf(town TownShare, rules HomeWoodRules, home *VillageObject, h House, now time.Time) ShareRight {
	switch {
	case home == nil || home.HomeWood == nil || !rules.For(h).AWeekOrLess(*home.HomeWood):
		return ShareNoWant
	case h.SellsWood:
		return ShareSellsWood
	case h.Coins >= rules.SharePurse:
		return ShareHasCoin
	case now.Before(town.Loads[StructureID(home.ID)].Add(TownShareEvery)):
		return ShareHadLoad
	case town.SetAside <= 0:
		return ShareGone
	}
	return ShareYes
}

// townPile is the woodpile that shows what the town has, nil without one.
func townPile(w *World) *VillageObject {
	var pile *VillageObject
	for _, obj := range w.VillageObjects {
		if obj != nil && obj.HasTag(TagTownWood) && (pile == nil || obj.ID < pile.ID) {
			pile = obj
		}
	}
	return pile
}

// AtTownPile reports whether somebody outdoors on this tile stands at the pile. Shared with
// perception, so that the tool is offered exactly where the command takes it.
func AtTownPile(pile *VillageObject, assets map[AssetID]*Asset, inside StructureID, at TilePos) bool {
	if pile == nil || inside != "" || assets[pile.AssetID] == nil {
		return false
	}
	return computeLoiterTile(pile, assets[pile.AssetID]).Chebyshev(at) <= LoiterAttributionTiles
}

// ConstableSees reports whether a constable on this tile sees who is at the pile.
func ConstableSees(pile *VillageObject, at TilePos, asleep bool) bool {
	return pile != nil && !asleep && pile.Pos.Tile().Chebyshev(at) <= townPileSight
}

// TakenWood is the answer to TakeTownWood.
type TakenWood struct {
	Bundles int
	ByRight bool
}

// TakeTownWood takes a load of firewood from the town's pile home for the house. It is the
// house's wood at once and never in the pack, where it could be sold.
func TakeTownWood(actorID ActorID) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			return takeTownWood(w, actorID, time.Now().UTC())
		},
	}
}

func takeTownWood(w *World, actorID ActorID, now time.Time) (TakenWood, error) {
	a := w.Actors[actorID]
	if a == nil {
		return TakenWood{}, fmt.Errorf("TakeTownWood: actor %q not in world", actorID)
	}
	rules, pile := homeWoodRules(w, now), townPile(w)
	if !rules.On || pile == nil || !isAgentNPC(a) {
		return TakenWood{}, errors.New("there is no firewood of the town's to take here.")
	}
	if a.MoveIntent != nil {
		return TakenWood{}, errors.New("you are walking — arrive at the town's woodpile first.")
	}
	if a.SourceActivity != nil {
		return TakenWood{}, errors.New("you are already busy — finish what you're doing first.")
	}
	if !AtTownPile(pile, w.Assets, a.InsideStructureID, a.Pos) {
		return TakenWood{}, errors.New("you are not at the town's woodpile.")
	}
	home := w.VillageObjects[VillageObjectID(a.HomeStructureID)]
	h := HouseOf(w.VillageObjects, a.HomeStructureID, w.household())
	if !h.Home || home == nil || home.HomeWood == nil {
		return TakenWood{}, errors.New("you have no house here with a woodpile of its own to carry it to.")
	}
	if !rules.For(h).InWant(*home.HomeWood) {
		return TakenWood{}, errors.New("there is firewood enough at your house already.")
	}
	town := &w.Environment.TownShare
	right := ShareOf(*town, rules, home, h, now)
	taken := TakenWood{ByRight: right == ShareYes}
	if taken.ByRight {
		taken.Bundles = min(rules.ShareLoad, town.SetAside)
	} else {
		taken.Bundles = min(rules.ShareLoad, town.SetAside+w.Environment.TownWood)
	}
	if taken.Bundles <= 0 {
		return TakenWood{}, errors.New("the town's woodpile is bare.")
	}

	tellHomeFire(w, home, rules, now) // as it is before the load, so that the clients hear of the change

	// First what is there for the houses, then the wood for the fire in the Meeting House.
	fromShare := min(taken.Bundles, town.SetAside)
	town.SetAside -= fromShare
	addTownWood(w, fromShare-taken.Bundles) // 0 or less; draws the pile again too
	*home.HomeWood += taken.Bundles * rules.Bundle
	if town.Loads == nil {
		town.Loads = make(map[StructureID]time.Time)
	}
	town.Loads[a.HomeStructureID] = now
	tellHomeFire(w, home, rules, now) // it can burn again at once
	recordTakenWood(w, a, taken, now)
	if !taken.ByRight {
		wrongTaking(w, pile, a, taken.Bundles, now)
	}
	log.Printf("sim/town_share: %s takes %d bundles for %s (%s); %d and %d are left", a.ID, taken.Bundles,
		structureLabel(w, a.HomeStructureID), right, town.SetAside, w.Environment.TownWood)
	return taken, nil
}

// townPileName is what the record calls the pile.
const townPileName = "the town's woodpile"

// recordTakenWood writes the load down as a gathering, in the trail of who took it and in the
// durable record.
func recordTakenWood(w *World, a *Actor, taken TakenWood, now time.Time) {
	if _, err := AppendActionLogEntry(ActionLogEntry{
		ActorID: a.ID, OccurredAt: now, ActionType: ActionTypeGathered,
		Text:     countGood(w.ItemKinds, FirewoodItemKind, taken.Bundles),
		Goods:    []ItemKindQty{{Kind: FirewoodItemKind, Qty: taken.Bundles}},
		HuddleID: a.CurrentHuddleID, CounterpartyName: townPileName,
	}).Fn(w); err != nil {
		log.Printf("sim/town_share: action-log append failed for %q: %v", a.ID, err)
	}
	payload := map[string]any{"item": string(FirewoodItemKind), "qty": taken.Bundles, "source": townPileName}
	if !taken.ByRight {
		payload["beyond_share"] = true
	}
	w.AppendActionLogDurable(DurableActionLogRow{
		ActorID: a.ID, OccurredAt: now, ActionType: ActionTypeGathered, Payload: payload,
		SpeakerName: actorDisplayNameOrID(a), HuddleID: a.CurrentHuddleID, Source: "agent",
	})
}

// wrongTaking tells the constables who see it, or else leaves the wood to be missed.
func wrongTaking(w *World, pile *VillageObject, thief *Actor, bundles int, now time.Time) {
	seen := false
	for _, a := range w.Actors {
		if a == nil || a.ID == thief.ID || !ActorIsConstable(a) || !isAgentNPC(a) || !ConstableSees(pile, a.Pos, actorAsleepAt(a, now)) {
			continue
		}
		seen = RecordChangeNotice(w, a, TownWoodTakenChange{
			Who: actorDisplayNameOrID(thief), Goods: countGood(w.ItemKinds, FirewoodItemKind, bundles),
		}, now) || seen
	}
	if !seen {
		w.Environment.TownShare.Missing += bundles
	}
}

// countTownPile lets a constable who is in the Meeting House late in the day find what is
// missing. Called by the minute sweep (tendHomeWood).
func countTownPile(w *World, now time.Time) {
	missing := w.Environment.TownShare.Missing
	if missing <= 0 || localMinuteOfDay(w, now) < townPileCountMinute {
		return
	}
	for _, a := range w.Actors {
		if a == nil || !ActorIsConstable(a) || !isAgentNPC(a) || a.InsideStructureID == "" ||
			a.InsideStructureID != StructureID(townHearthID(w)) || actorAsleepAt(a, now) {
			continue
		}
		if RecordChangeNotice(w, a, TownWoodMissingChange{Goods: countGood(w.ItemKinds, FirewoodItemKind, missing)}, now) {
			w.Environment.TownShare.Missing = 0
			return
		}
	}
}

// TownWoodTakenChange tells the constable of a load beyond the share that he saw taken.
type TownWoodTakenChange struct {
	Who   string `json:"who"`
	Goods string `json:"goods"`
}

func (TownWoodTakenChange) isNoticeData()    {}
func (TownWoodTakenChange) Kind() NoticeKind { return NoticeKindTownWoodTaken }

func (c TownWoodTakenChange) Line() string {
	return fmt.Sprintf("You saw %s take %s from the town's woodpile. A house in want may have one load a week, and this was beyond that share.", c.Who, c.Goods)
}

// TownWoodMissingChange tells the constable what is gone. He does not learn who took it.
type TownWoodMissingChange struct {
	Goods string `json:"goods"`
}

func (TownWoodMissingChange) isNoticeData()    {}
func (TownWoodMissingChange) Kind() NoticeKind { return NoticeKindTownWoodMissing }

func (c TownWoodMissingChange) Line() string {
	return fmt.Sprintf("You counted the town's woodpile by the door, and %s are gone beyond what was given out by right. You did not see who took them.", c.Goods)
}
