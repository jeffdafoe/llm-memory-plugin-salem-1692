package sim

import (
	"cmp"
	"fmt"
	"log"
	"maps"
	"slices"
)

// things.go — LLM-1682. How the things of every pack and shelf (goods.go) are saved: all of them
// in the one table `thing`, each with whose it is and where.

// ThingPlace says where a thing is. The words are those of the column thing.place.
type ThingPlace string

const (
	InPack    ThingPlace = "pack"    // its owner has it in his pack. For somebody who is away: he left it at home
	OnShelf   ThingPlace = "shelf"   // it lies in its owner's shop while he is out (store.go)
	OnJourney ThingPlace = "journey" // its owner has it with him in another village (away.go)
)

// PlacedThing is a thing with its owner and its place.
type PlacedThing struct {
	Thing
	Owner ActorID
	Place ThingPlace
	Shop  VillageObjectID // where the shelf is, "" anywhere else
}

// HasActorRow reports whether the database keeps a in the table `actor`, with all that is his. A
// traveler has a table of his own. A familiar (LLM-800) is made again from what its owner has on,
// and the Magistrate is here only while the court sits (LLM-1323).
func (a *Actor) HasActorRow() bool {
	return a.VisitorState == nil && a.FamiliarOf == "" && !IsMagistrateActorID(a.ID)
}

// numberThings gives every thing a number that has none, so that a save can write it. MUST run
// on the world goroutine.
//
// The highest number is not saved: the next start reads it from the table (PlaceLoadedThings). A
// number of a thing that is gone can come again, and nobody has kept it.
//
// Two things with one number would stop every save from then on. No code makes them: they need a
// pack that was copied whole into another one. Then the second gets a new number, and the log says so.
func (w *World) numberThings() {
	given := map[ThingID]bool{}
	number := func(g *Goods, whose ActorID) {
		last, again := g.number(w.lastThing, given)
		if w.lastThing = last; again > 0 {
			log.Printf("sim/things: %d things of %s had the numbers of others and have new ones now: his pack is a copy, which doubles goods", again, whose)
		}
	}
	for _, people := range []map[ActorID]*Actor{w.Actors, w.AwayActors} {
		for _, id := range slices.Sorted(maps.Keys(people)) {
			a := people[id]
			if a == nil || !a.HasActorRow() {
				continue
			}
			number(&a.Goods, id)
			if a.Away != nil {
				number(&a.Away.Pack, id)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(w.VillageObjects)) {
		if obj := w.VillageObjects[id]; obj != nil && obj.Store != nil {
			number(&obj.Store.Goods, obj.Store.Owner)
		}
	}
}

// Things is every thing that this save must write, ordered by number. everybody is Everybody().
// A thing that is missing here is deleted by the save.
//
// It refuses a thing without a number, or two with the same one: one of the two would be lost.
func (cp *CheckpointSnapshot) Things(everybody map[ActorID]*Actor) ([]PlacedThing, error) {
	var all []PlacedThing
	add := func(g Goods, owner ActorID, place ThingPlace, shop VillageObjectID) {
		for _, t := range g.Things() {
			all = append(all, PlacedThing{Thing: t, Owner: owner, Place: place, Shop: shop})
		}
	}
	for id, a := range everybody {
		if a == nil || !a.HasActorRow() {
			continue
		}
		add(a.Goods, id, InPack, "")
		if a.Away != nil {
			add(a.Away.Pack, id, OnJourney, "")
		}
	}
	for id, obj := range cp.VillageObjects {
		// Goods whose owner is gone are gone with him (reconcileStores).
		if obj == nil || obj.Store == nil {
			continue
		}
		if owner := everybody[obj.Store.Owner]; owner != nil && owner.HasActorRow() {
			add(obj.Store.Goods, obj.Store.Owner, OnShelf, id)
		}
	}
	slices.SortFunc(all, func(x, y PlacedThing) int { return cmp.Compare(x.ID, y.ID) })
	for i, t := range all {
		if t.ID <= 0 || i > 0 && all[i-1].ID == t.ID {
			return nil, fmt.Errorf("%d %s of %s (%s) have the number %d, which is none or of another thing", t.Qty, t.Kind, t.Owner, t.Place, t.ID)
		}
	}
	return all, nil
}

// PlaceLoadedThings puts what was saved into the packs and on the shelves. things are ordered by
// number, which is the order in which they came. It runs once, after the people and the objects
// are loaded. A thing that belongs nowhere stops the start: the next save would lose it.
func (w *World) PlaceLoadedThings(things []PlacedThing) error {
	for _, t := range things {
		owner := w.anyActor(t.Owner)
		if owner == nil || !owner.HasActorRow() {
			return fmt.Errorf("thing %d (%d %s): its owner %s is not there", t.ID, t.Qty, t.Kind, t.Owner)
		}
		switch t.Place {
		case InPack:
			owner.Goods.Load(t.Thing)
		case OnJourney:
			if owner.Away == nil {
				return fmt.Errorf("thing %d (%d %s) is on a journey, and its owner %s is not", t.ID, t.Qty, t.Kind, t.Owner)
			}
			owner.Away.Pack.Load(t.Thing)
		case OnShelf:
			shop := w.VillageObjects[t.Shop]
			if shop == nil {
				return fmt.Errorf("thing %d (%d %s) lies in the shop %s, which is not there", t.ID, t.Qty, t.Kind, t.Shop)
			}
			if shop.Store == nil {
				shop.Store = &ObjectStore{Owner: t.Owner}
			}
			if shop.Store.Owner != t.Owner {
				return fmt.Errorf("the shelf of %s has goods of %s and of %s", t.Shop, shop.Store.Owner, t.Owner)
			}
			shop.Store.Goods.Load(t.Thing)
		default:
			return fmt.Errorf("thing %d (%d %s of %s) is in the unknown place %q", t.ID, t.Qty, t.Kind, t.Owner, t.Place)
		}
		w.lastThing = max(w.lastThing, t.ID)
	}
	return nil
}
