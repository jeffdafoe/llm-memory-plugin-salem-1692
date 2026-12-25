package sim

import (
	"slices"
	"time"
)

// appearance.go — LLM-1067. How a villager's clothes look to the client: what
// working things they have on (a keeper's apron, the smith's leathers), and
// how worn their clothes are. Both are read off facts the engine already keeps
// (the shift window, and the per-minute garment wear of garment_wear.go); nothing
// here is stored.
//
// The garment ticker samples it once a minute (AnnounceAppearances), so a change can
// show up to a minute late. A client gets the last sample with the rest of an actor
// when it loads (AgentDTO, from Snapshot.Appearances), and NPCAppearanceChanged when
// a sample differs from the one before.

// ClothesWear grades the clothes an actor has on, as the client draws them.
type ClothesWear int

const (
	ClothesSound      ClothesWear = iota // nothing to see
	ClothesWorn                          // faded
	ClothesThreadbare                    // the same line the wearer's own cue uses
)

// clothesWornFractionX100 is the share (x100) of a garment's life left below
// which it shows its age.
const clothesWornFractionX100 = 50

// Appearance is what the client needs to know to dress an actor.
type Appearance struct {
	// WorkClothes is the trade whose working things the actor has on, "" for none:
	// the workClothesTags tag of their post. The client knows what each looks like.
	WorkClothes string
	Clothes     ClothesWear
	// Making is the good on the actor's bench while the work on it goes forward: a
	// batch is on, and they are awake inside their own workplace (the gate of
	// produceTickGate). A hired hand at work beside such a keeper has the keeper's
	// good: they help to make it. "" otherwise, so for a customer too. The client shows
	// the work (the cider mill's grinder and press, LLM-1561).
	Making ItemKind
}

// workClothesTags are the workplace tags that have working clothes, the more
// particular first: the Tavern takes lodgers too. The Bloomery (LLM-1261) has
// its own ironmaster's leathers.
var workClothesTags = []string{"bloomery", TagCiderMill, TagSawmill, "smithy", TagWright, "tavern", "shop", "lodging"}

// SnapshotAppearance reads an actor's appearance off a published snapshot.
//
// Working clothes are on in the hours of their own post, awake, and not closed for
// the day, wherever they are: an apron stays on for an errand.
//
// Players keep the clothes they chose as they are, and so do the clothing
// sellers, whose garments are stock (the same exclusion as wearsGarments).
func SnapshotAppearance(snap *Snapshot, id ActorID, a *ActorSnapshot) Appearance {
	if snap == nil || a == nil || a.Kind == KindPC {
		return Appearance{}
	}
	out := Appearance{}
	if post := snap.VillageObjects[VillageObjectID(a.WorkStructureID)]; post != nil && snap.LocalMinuteOfDay != nil {
		closed := a.ClosedUntil != nil && a.ClosedUntil.After(snap.PublishedAt)
		if !closed && a.State != StateSleeping && a.State != StateResting &&
			OnShiftAtMinute(a.ScheduleStartMin, a.ScheduleEndMin, *snap.LocalMinuteOfDay) {
			if i := slices.IndexFunc(workClothesTags, func(tag string) bool { return slices.Contains(post.Tags, tag) }); i >= 0 {
				out.WorkClothes = workClothesTags[i]
			}
		}
	}
	out.Making = makingAtOwnPost(a)
	if out.Making == "" && a.State == StateLaboring && a.InsideStructureID != "" {
		if job := WorkerWorkingOffer(snap.LaborLedger, id); job != nil {
			if keeper := snap.Actors[job.EmployerID]; keeper != nil && keeper.InsideStructureID == a.InsideStructureID {
				out.Making = makingAtOwnPost(keeper)
			}
		}
	}
	seller := (a.VisitorState != nil && a.VisitorState.Trade != nil) || ActorIsDistributor(snap.VillageObjects, a.WorkStructureID)
	if !seller {
		out.Clothes = clothesWear(snap.ItemKinds, a.Inventory, a.GarmentWear, a.WornSpares, snap.GarmentThreadbareFractionX100, a.WorkStructureID != "")
	}
	return out
}

// clothesWear is the state of the most worn working garment in use: that is the
// one that shows. The unit in use counts, not the spares. Someone with a post and
// nothing left to wear to it has worn the last one out, and looks it; for anyone
// else no garment means only that their clothes are not kept track of.
func clothesWear(kinds map[ItemKind]*ItemKindDef, inventory, garmentWear map[ItemKind]int, wornSpares map[ItemKind][]int, threadbareX100 int, hasPost bool) ClothesWear {
	worst, held := ClothesSound, false
	for kind, qty := range inventory {
		if qty <= 0 || !IsWorkGarment(kinds, kind) {
			continue
		}
		held = true
		budget, left := kinds[kind].WearMinutes, garmentWear[kind]
		if spares := wornSpares[kind]; left == 0 && len(spares) >= qty {
			left = spares[len(spares)-1] // no fresh one: the next he takes up (takeUpUnit)
		}
		switch {
		case garmentUnitThreadbare(budget, left, threadbareX100):
			return ClothesThreadbare
		case garmentUnitThreadbare(budget, left, clothesWornFractionX100):
			worst = ClothesWorn
		}
	}
	if !held && hasPost {
		return ClothesThreadbare
	}
	return worst
}

// NPCAppearanceChanged carries an actor's appearance after it changed. Frame:
// npc_appearance_changed.
type NPCAppearanceChanged struct {
	EventBase
	ActorID    ActorID
	Appearance Appearance
	At         time.Time
}

func (NPCAppearanceChanged) isSimEvent() {}

// makingAtOwnPost is the good a keeper is at work on inside their own workplace, "" for none.
func makingAtOwnPost(a *ActorSnapshot) ItemKind {
	if a.WorkStructureID == "" || a.InsideStructureID != a.WorkStructureID || a.State == StateSleeping || a.State == StateResting {
		return ""
	}
	return a.ProductionItem
}

// AnnounceAppearances returns a Command that emits NPCAppearanceChanged for every
// actor whose appearance is not the one last announced. It reads the snapshot
// published before this command, the view clients load from.
func AnnounceAppearances() Command {
	return Command{
		Fn: func(w *World) (any, error) {
			snap := w.published.Load()
			if snap == nil {
				return 0, nil
			}
			next, changed := make(map[ActorID]Appearance, len(snap.Actors)), 0
			for id, a := range snap.Actors {
				look := SnapshotAppearance(snap, id, a)
				next[id] = look
				// An actor not seen before loaded as Appearance{}.
				if w.appearances[id] != look {
					w.emit(&NPCAppearanceChanged{ActorID: id, Appearance: look, At: snap.PublishedAt})
					changed++
				}
			}
			w.appearances = next
			return changed, nil
		},
	}
}
