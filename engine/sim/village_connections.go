package sim

import (
	"cmp"
	"log"
	"slices"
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
	Online          bool
	Wants           bool // it has a sign that leads here
	Parted          bool // signs make no road to it: it was taken away at the coordinator
}

// SetVillageList takes the whole list from the coordinator, or nil when the connection has
// ended. As with SetVillageRoads, it does not wait for the world.
func (w *World) SetVillageList(list []ListedVillage) {
	if list == nil {
		w.neighbors.list.Store(nil)
		return
	}
	next := map[string]ListedVillage{}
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
		v.VillageID, v.Name = id, name
		next[id] = v
	}
	w.neighbors.list.Store(&next)
}

// VillageList is the villages of the coordinator's list, those that are online first, then by
// name. false: there is no list now, which is not the same as an empty one. Any goroutine may
// ask.
func (w *World) VillageList() ([]ListedVillage, bool) {
	list := w.neighbors.list.Load()
	if list == nil {
		return nil, false
	}
	out := []ListedVillage{}
	for _, v := range *list {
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
	return out, true
}

// listed finds a village in the list. known is false when there is no list.
func (w *World) listed(villageID string) (v ListedVillage, found, known bool) {
	list := w.neighbors.list.Load()
	if list == nil {
		return v, false, false
	}
	v, found = (*list)[villageID]
	return v, found, true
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
	// travelers. If it is ours, the link says why.
	ConnectionShut = "shut"
	// ConnectionParted: the road was taken away at the coordinator, and signs do not bring
	// it back.
	ConnectionParted = "parted"
	// ConnectionUnknown: we have a sign to a village that the coordinator does not list, or
	// the coordinator sends no list.
	ConnectionUnknown = "unknown"
	// ConnectionNoLink: we have a sign, and no connection to the coordinator.
	ConnectionNoLink = "no_link"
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
}

// VillageConnections says how all connections stand, by name. linked is whether the link to
// the coordinator is there. Any goroutine may ask.
func (w *World) VillageConnections(s *Snapshot, linked bool) []VillageConnection {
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
		if list := w.neighbors.list.Load(); list != nil {
			for id, v := range *list {
				if v.Wants {
					concerned[id] = true
				}
			}
		}
	}
	out := []VillageConnection{}
	for id := range concerned {
		village, found, known := w.listed(id)
		road := w.roadTo(now, id)
		c := VillageConnection{
			VillageID: id, Name: cmp.Or(s.KnownVillages[id].Name, village.Name, road.name),
			Online: village.Online, TheirSign: village.Wants, Sign: signs[id],
		}
		switch {
		case !linked:
			c.State, c.Online, c.TheirSign = ConnectionNoLink, false, false
		case road.open:
			c.State, c.Online = ConnectionConnected, true
		case road.listed && found && !village.Online:
			c.State = ConnectionOffline
		case road.listed:
			c.State = ConnectionShut
		case village.Parted:
			c.State = ConnectionParted
		case !known || !found:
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

// SignedVillages is the villages to which our signs lead, by id. false: the village is not
// there yet. Any goroutine may ask.
func (w *World) SignedVillages() ([]string, bool) {
	s := w.Published()
	if s == nil {
		return nil, false
	}
	var out []string
	for _, sign := range RoadSigns(s.VillageObjects) {
		out = append(out, sign.LeadsTo...)
	}
	slices.Sort(out)
	return slices.Compact(out), true
}
