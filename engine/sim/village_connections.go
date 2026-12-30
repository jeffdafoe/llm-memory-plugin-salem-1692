package sim

import (
	"cmp"
	"errors"
	"log"
	"maps"
	"slices"
	"time"
)

// village_connections.go — LLM-1626. The owners make the roads: when each of two villages has
// a sign to the other, the coordinator opens the road, and it ends when one of the signs goes.
// This is what an owner sees of it: which villages there are, and how each connection stands.
//
// The list of all villages is not KnownVillages, which has only those that a road or a sign
// leads to and is saved. The list is there only while there is a link.

// ListedVillage is one village of the coordinator's list (wire.Village).
type ListedVillage struct {
	VillageID, Name string
	Address         string // where it is played, "" when that is not known
	Online          bool
	Wants           bool // it has a sign that leads here
	Parted          bool // signs make no road to it: it was taken away at the coordinator
}

// VillageList is one list of the coordinator, by id. It is never changed. Nil: there is no list
// now, which is not the same as an empty one.
type VillageList map[string]ListedVillage

// SetVillageList takes the whole list from the coordinator, or nil when the connection has
// ended. As with SetVillageRoads, it does not wait for the world.
func (w *World) SetVillageList(list []ListedVillage) {
	if list == nil {
		w.neighbors.list.Store(nil)
		return
	}
	next := VillageList{}
	for _, v := range list {
		name, err := ParseVillageName(v.Name) // as in SetVillageRoads
		if err != nil {
			log.Printf("sim/roads: a village is left out of the list: %v", err)
			continue
		}
		id, err := ParseVillageID(v.VillageID)
		if err != nil {
			log.Printf("sim/roads: %s is left out of the list: %v", name, err)
			continue
		}
		v.VillageID, v.Name, v.Address = id, name, villageAddress(v.Address)
		next[id] = v
	}
	w.neighbors.list.Store(&next)
}

// VillageList is the last list. Any goroutine may ask. The next call can return another one,
// so whoever needs it twice keeps it.
func (w *World) VillageList() VillageList {
	if list := w.neighbors.list.Load(); list != nil {
		return *list
	}
	return nil
}

// Sorted is the villages that are online first, then by name.
func (l VillageList) Sorted() []ListedVillage {
	out := []ListedVillage{}
	for _, v := range l {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b ListedVillage) int {
		if a.Online != b.Online {
			if a.Online {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

// How a connection to another village stands.
const (
	// ConnectionConnected: the road is open.
	ConnectionConnected = "connected"
	// ConnectionWaiting: we have a sign to them, and they have none to us.
	ConnectionWaiting = "waiting"
	// ConnectionWanted: they have a sign to us, and we have none to them.
	ConnectionWanted = "wanted"
	// ConnectionOpening: both signs are there, and the road is about to open.
	ConnectionOpening = "opening"
	// ConnectionOffline: there is a road, and the other village is not connected.
	ConnectionOffline = "offline"
	// ConnectionShut: there is a road, but one of the two villages is in no state for
	// travelers. If it is ours, the link says why. Also when the other one has left the coordinator.
	ConnectionShut = "shut"
	// ConnectionParted: the road was taken away at the coordinator, and signs do not bring
	// it back.
	ConnectionParted = "parted"
	// ConnectionUnknown: we have a sign to a village that the coordinator does not list, or
	// the coordinator sends no list.
	ConnectionUnknown = "unknown"
	// ConnectionNoLink: we have a sign, and no connection to the coordinator.
	ConnectionNoLink = "no_link"
	// ConnectionOldSign: our sign was set under another coordinator, and this one has a village with
	// the same id. The road is impassable until the owner says that it is the same village.
	ConnectionOldSign = "old_sign"
)

// VillageConnection is one other village to which a sign of ours leads, whose sign leads
// here, or to which there is a road.
type VillageConnection struct {
	VillageID string
	Name      string // "" if nobody has told it to us
	State     string
	Online    bool           // false also when nobody can say it
	TheirSign bool           // they have a sign to us, as far as we know
	Sign      *VillageObject // ours, or nil
	// Address is where it is played, as the coordinator has it, or "". ListedName is what the village
	// of an old sign is called there; Name is the name on the sign.
	Address, ListedName string
}

// VillageConnections says how all connections stand, by name. list is from VillageList, and
// linked is whether the link to the coordinator is there. Any goroutine may ask.
func (w *World) VillageConnections(s *Snapshot, list VillageList, linked bool) []VillageConnection {
	signs := map[string]*VillageObject{}
	concerned := map[string]bool{}
	for _, sign := range RoadSigns(s.VillageObjects) {
		for _, id := range sign.LeadsTo {
			if signs[id] == nil {
				signs[id] = sign
			}
			concerned[id] = true
		}
	}
	now := w.neighbors.now.Load()
	if linked {
		if now != nil {
			for id, r := range now.roads {
				if r.listed {
					concerned[id] = true
				}
			}
		}
		for id, v := range list {
			if v.Wants {
				concerned[id] = true
			}
		}
	}
	out := []VillageConnection{}
	for id := range concerned {
		village, found := list[id]
		road := w.roadTo(now, id)
		c := VillageConnection{
			VillageID: id, Name: cmp.Or(s.KnownVillages[id].Name, village.Name, road.name),
			Online: village.Online, TheirSign: village.Wants, Sign: signs[id], Address: cmp.Or(village.Address, road.address),
		}
		switch {
		case !linked:
			c.State, c.Online, c.TheirSign, c.Address = ConnectionNoLink, false, false, ""
		case c.Sign != nil && s.KnownVillages[id].IsOld(s.Coordinator):
			if c.State = ConnectionUnknown; found {
				c.State, c.ListedName = ConnectionOldSign, village.Name
			}
		case road.open:
			c.State, c.Online = ConnectionConnected, true
		case road.listed && found && !village.Online:
			c.State = ConnectionOffline
		case road.listed:
			c.State = ConnectionShut
		case village.Parted:
			c.State = ConnectionParted
		case !found:
			c.State = ConnectionUnknown
		case c.Sign == nil:
			c.State = ConnectionWanted
		case village.Wants:
			c.State = ConnectionOpening
		default:
			c.State = ConnectionWaiting
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b VillageConnection) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.VillageID, b.VillageID))
	})
	return out
}

// ErrVillageChanged: the owner has looked at another address than the village has now.
var ErrVillageChanged = errors.New("this village has another address now. Look at it again")

// OpenOldRoad is the word of the owner that the village behind an old sign is the one that it was
// set for. address is where the village is played, as the owner has seen it: the coordinator can say
// something else a moment later. It returns nil also for a sign that is not old.
func OpenOldRoad(villageID, address string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		id, err := ParseVillageID(villageID)
		if err != nil {
			return nil, &UnknownVillageError{villageID}
		}
		if len(w.signsTo(id)) == 0 {
			return nil, ErrNoRoadSign
		}
		if !w.isOldSign(id) {
			return nil, nil
		}
		village, listed := w.VillageList()[id]
		switch {
		case !listed:
			return nil, &UnknownVillageError{id}
		case cmp.Or(village.Address, w.VillageAddress(id)) != address: // as VillageConnections shows it
			return nil, ErrVillageChanged
		}
		known := w.KnownVillages[id]
		log.Printf("sim/roads: the owner takes the village %s at %s for the one that the sign %q leads to", village.Name, address, known.Name)
		known.Name, known.Coordinator = village.Name, w.Settings.CoordinatorAddress
		w.setKnownVillage(id, known)
		for _, sign := range w.signsTo(id) {
			w.repaintSign(sign, now)
		}
		w.settleRoads(now)
		return nil, nil
	}}
}

// setKnownVillage changes one entry. The snapshots share the map, so this makes another one.
func (w *World) setKnownVillage(id string, v KnownVillage) {
	next := maps.Clone(w.KnownVillages)
	if next == nil {
		next = map[string]KnownVillage{}
	}
	next[id] = v
	w.KnownVillages = next
}

// SignedVillages is the villages to which our signs lead, by id, but for old signs. false: the
// village is not there yet. Any goroutine may ask.
func (w *World) SignedVillages() ([]string, bool) {
	s := w.Published()
	if s == nil {
		return nil, false
	}
	var out []string
	for _, sign := range RoadSigns(s.VillageObjects) {
		for _, id := range sign.LeadsTo {
			if !s.KnownVillages[id].IsOld(s.Coordinator) {
				out = append(out, id)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), true
}
