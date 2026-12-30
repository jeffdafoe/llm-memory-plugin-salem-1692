package sim

import (
	"context"
	"fmt"
	"log"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// village_neighbors.go — LLM-1543, LLM-1545. The other villages, and the roads to them.
//
// There are two answers to "is the road to Beverly open?":
//
//   - NOW (roadsNow). What the coordinator said last. The link's goroutine writes it, and
//     whoever wants to start a journey asks it (World.JourneyTo). It changes in the moment
//     in which a road closes.
//   - WHAT THE SIGN SAYS (KnownVillage.Open). It follows RoadNewsDelay behind, because an
//     engine is often restarted, and nobody in the village is to talk about that. The
//     signs, the map and the talk of the villagers all read this one.
//
// An invented traveler may not come from a town that is a real village: the people there
// are real too, and nobody there knows him (isRealVillage).

// RoadNewsDelay is how long a road must be open, or impassable, without a break before the
// signs say so.
const RoadNewsDelay = 5 * time.Minute

// VillageRoad is a road to another village as the coordinator has it now (wire.Road).
type VillageRoad struct {
	VillageID string // "" for a village that never connected
	Name      string
	Open      bool
	Session   string // a new one each time the road opens
	Address   string // where it is played, https://village.example.com
}

// KnownVillage is what this village knows of another one. It is saved, so that a sign has
// its name while there is no link, and a restart does not change what it says.
type KnownVillage struct {
	Name string // "" for a village of which we have only the id: no list has named it yet
	Open bool   // how the road is, as people see it at its sign (which has only its name)
	// NoRoad: there is no road yet, or it was taken away. Open is false then. This is not
	// "impassable": nobody talks of a road that is not there. It ends when the road opens.
	NoRoad bool
	// ChangedAt is when the signs began to say so. Zero: they never said anything else of
	// this road. So an open road with a time was impassable before.
	ChangedAt time.Time
	// Coordinator is the address of the coordinator under which our sign to this village was set, ""
	// when there was none (LLM-1638). A sign leads to the id of a village, and every member of a
	// coordinator knows the ids of the others. So behind another coordinator somebody else could
	// come with it, and the road would open by itself.
	Coordinator string
}

// IsOld reports whether our sign to this village was set under another coordinator than this one.
// Such a sign is no wish for a road, nobody can set out there, and the road stays impassable, until
// the owner says that it is the same village (OpenOldRoad).
func (v KnownVillage) IsOld(coordinator string) bool { return v.Coordinator != coordinator }

func (w *World) isOldSign(villageID string) bool {
	return w.KnownVillages[villageID].IsOld(w.Settings.CoordinatorAddress)
}

// roadsPassable is the villages with which the journeys may have to do now, by id: those to which the
// road is open, but for one that comes with the id behind an old sign. Its coordinator can open a
// road without our wish. World goroutine.
func (w *World) roadsPassable() map[string]bool {
	open := w.RoadsOpenNow()
	for id := range open {
		if w.isStranger(id) {
			delete(open, id)
		}
	}
	return open
}

// isStranger reports whether a sign of ours leads to this id, and nobody has said yet that it is the
// same village at this coordinator.
func (w *World) isStranger(villageID string) bool {
	return w.isOldSign(villageID) && len(w.signsTo(villageID)) > 0
}

// roadsNow is the last word of the coordinator. It is never changed: a new list makes a new
// one, so the world's goroutine can read the old one meanwhile.
type roadsNow struct {
	names []string // all villages of the last list, also those without an id
	roads map[string]roadNow
}

type roadNow struct {
	name, session string
	address       string // "" when it is not one that a browser may be sent to
	open          bool
	opened        bool      // it is open, or was since it is in the list: also for a moment between two ticks
	since         time.Time // open, or impassable, without a break since then
	listed        bool      // in the last list. Without a link the list before it counts
}

// villageNeighbors is written by the link's goroutine and read by the world's. An atomic
// pointer needs no lock, and the link need not wait for the world.
type villageNeighbors struct {
	now atomic.Pointer[roadsNow]
	// list is all villages, by id. Nil without a link (village_connections.go).
	list atomic.Pointer[VillageList]
}

// maxRoadsKept is how many roads are remembered, with those that have left the list. The link
// takes 256 in a list, and a coordinator that names others each time could fill the memory.
const maxRoadsKept = 512

// addressShape is an address to which the browser of a player may go: https, a host and perhaps
// a port. The coordinator has the same rule.
var addressShape = regexp.MustCompile(`^https://[a-z0-9-]+(?:\.[a-z0-9-]+)*(?::[0-9]{1,5})?$`)

// SetVillageRoads takes the whole list of roads from the coordinator. linked is false when
// the connection has ended: then there is no list, and all roads are impassable. It does not
// wait for the world. One goroutine at a time may call it, and the link has only one.
func (w *World) SetVillageRoads(list []VillageRoad, linked bool) {
	now := time.Now()
	last := w.neighbors.now.Load()
	if last == nil {
		if !linked {
			return // no list has come yet, and without one every road is impassable
		}
		last = &roadsNow{}
	}
	next := &roadsNow{names: last.names, roads: map[string]roadNow{}}
	if linked {
		next.names = nil
	}
	for _, r := range list {
		// The coordinator is ours and checks both. But a name that is too long for the
		// column would stop every save.
		name, err := ParseVillageName(r.Name)
		if err != nil {
			log.Printf("sim/roads: a road is left out: %v", err)
			continue
		}
		next.names = append(next.names, name)
		if r.VillageID == "" {
			continue
		}
		id, err := ParseVillageID(r.VillageID)
		if err != nil {
			log.Printf("sim/roads: the road to %s is left out: %v", name, err)
			continue
		}
		road := roadNow{name: name, session: r.Session, address: villageAddress(r.Address), open: r.Open, since: now, listed: true}
		// Another session means that the road was shut in between, also when nobody saw it.
		if old, ok := last.roads[id]; ok && old.open == road.open && old.session == road.session {
			road.since = old.since
		}
		road.opened = r.Open || last.roads[id].listed && last.roads[id].opened
		next.roads[id] = road
	}
	for id, old := range last.roads {
		if _, ok := next.roads[id]; ok {
			continue
		}
		if len(next.roads) >= maxRoadsKept {
			break // an honest list never comes near this
		}
		gone := roadNow{name: old.name, address: old.address, since: old.since, listed: old.listed && !linked}
		if old.open {
			gone.since = now
		}
		if !gone.listed && now.Sub(gone.since) > RoadNewsDelay {
			continue // the signs say so by now, and roadTo has the same answer without it
		}
		next.roads[id] = gone
	}
	w.neighbors.now.Store(next)
}

// roadTo is the state of a road in one word of the coordinator (nil: there was none yet). A
// village that is not in it has no open road, since the start of the engine or for longer
// than anybody asks.
func (w *World) roadTo(now *roadsNow, villageID string) roadNow {
	if now != nil {
		if r, ok := now.roads[villageID]; ok {
			return r
		}
	}
	return roadNow{since: w.LoadedAt}
}

// behindOldSign is this road as a sign has it that was set under another coordinator: it is
// impassable, whatever this one says of a village with the same id.
func (r roadNow) behindOldSign() roadNow {
	if r.open {
		r.open, r.since = false, time.Time{}
	}
	r.opened, r.listed = false, true
	return r
}

// villageAddress returns an address to which a player's browser may be sent, or "". It is
// https and a host, as the coordinator has it, and nothing else: no path, no password.
func villageAddress(raw string) string {
	if len(raw) > 300 || !addressShape.MatchString(raw) {
		return ""
	}
	return raw
}

// VillageAddress is where another village is played, or "" when it is not known. It is the
// word of the coordinator, and never of that village. Any goroutine may ask.
func (w *World) VillageAddress(villageID string) string {
	if now := w.neighbors.now.Load(); now != nil {
		return now.roads[villageID].address
	}
	return ""
}

// RoadsOpenNow is the villages to which the road is open in this moment, by id. Any goroutine
// may ask. To start a journey, ask JourneyTo, and to say something about one, roadsPassable.
func (w *World) RoadsOpenNow() map[string]bool {
	open := map[string]bool{}
	if now := w.neighbors.now.Load(); now != nil {
		for id, r := range now.roads {
			if r.open {
				open[id] = true
			}
		}
	}
	return open
}

// isRealVillage reports whether a town of the invented travelers is this village (LLM-1541)
// or one that a road leads to. No class of travelers comes only from towns that can be
// villages, so there is always somebody left (TestNoClassOfTravelersRunsEmpty).
func (w *World) isRealVillage(town string) bool {
	if strings.EqualFold(town, VillageNameOr(w.Settings.VillageName)) {
		return true
	}
	for _, v := range w.KnownVillages {
		if strings.EqualFold(town, v.Name) {
			return true
		}
	}
	// A village that never connected has no id, so it is in the list only.
	now := w.neighbors.now.Load()
	return now != nil && slices.ContainsFunc(now.names, func(name string) bool { return strings.EqualFold(town, name) })
}

// loadKnownVillages reads the villages at boot. A repository without them (a test's) knows
// none.
func (w *World) loadKnownVillages(ctx context.Context) error {
	if w.repo.KnownVillages == nil {
		return nil
	}
	known, err := w.repo.KnownVillages.LoadAll(ctx)
	if err != nil {
		return fmt.Errorf("load known villages: %w", err)
	}
	w.KnownVillages = known
	for _, sign := range w.roadSigns() {
		// An older engine may have run in between, which let the owner rename a sign.
		sign.DisplayName = roadSignName(sign, known)
	}
	return nil
}

// settleRoads brings KnownVillages up to the coordinator's last word: new villages and new
// names at once, a road that opens for the first time too, and any other change of a road
// after RoadNewsDelay. Then the signs follow.
//
// KnownVillages is never changed in place, because the snapshots share the map.
func (w *World) settleRoads(now time.Time) {
	next := maps.Clone(w.KnownVillages)
	if next == nil {
		next = map[string]KnownVillage{}
	}
	// In one line for all of them: a coordinator can change every name in every tick.
	var news []string
	defer func() {
		if n := len(news); n > 5 {
			news = append(news[:5], fmt.Sprintf("and %d more", n-5))
		}
		if len(news) > 0 {
			log.Printf("sim/roads: %s", strings.Join(news, "; "))
		}
	}()
	ledTo := map[string]bool{}
	for _, o := range w.VillageObjects {
		if o.IsRoadSign() {
			for _, id := range o.LeadsTo {
				ledTo[id] = true
			}
		}
	}
	coordinator := w.Settings.CoordinatorAddress
	last := w.neighbors.now.Load()
	if last != nil {
		for id, r := range last.roads {
			known, ok := next[id]
			switch {
			case !r.listed:
			case !ok:
				next[id] = KnownVillage{Name: r.name, NoRoad: true, Coordinator: coordinator} // until it opens, see below
			case known.IsOld(coordinator) && ledTo[id]:
				// Perhaps it is not the village that the sign means. So its name says nothing here.
			case known.Name != r.name || known.IsOld(coordinator):
				if known.Name != r.name {
					news = append(news, fmt.Sprintf("the village %q is called %s now", known.Name, r.name))
				}
				known.Name, known.Coordinator = r.name, coordinator
				next[id] = known
			}
		}
	}
	list := w.VillageList()
	for id, known := range next {
		r := w.roadTo(last, id) // of the same list for all of them
		if known.IsOld(coordinator) && ledTo[id] {
			r = r.behindOldSign()
		}
		if (last != nil && !r.listed || known.Name == "") && !ledTo[id] {
			delete(next, id) // no road any more, and no sign that needs it
			continue
		}
		// Without a road the name comes from the list of all villages.
		if v, found := list[id]; found && !r.listed && v.Name != known.Name {
			known.Name = v.Name
			next[id] = known
		}
		longEnough := now.Sub(r.since) >= RoadNewsDelay
		switch {
		case known.NoRoad && r.opened:
			// Nobody has heard anything of this road, so there is nothing to wait for. If it is
			// shut again already, the five minutes for that run.
			known.NoRoad, known.Open, known.ChangedAt = false, true, time.Time{}
		case known.NoRoad:
			continue
		case last != nil && !r.listed && longEnough:
			known.NoRoad, known.Open, known.ChangedAt = true, false, time.Time{}
			w.forgetRoad(id)
		case r.open != known.Open && longEnough:
			known.Open, known.ChangedAt = r.open, now.UTC().Truncate(time.Microsecond) // as the database keeps it
		default:
			continue
		}
		next[id] = known
		news = append(news, fmt.Sprintf("the signs say now of the road to %s: open %v, no road %v", known.Name, known.Open, known.NoRoad))
	}
	if maps.Equal(next, w.KnownVillages) {
		return
	}
	before := w.KnownVillages
	w.KnownVillages = next
	for _, sign := range w.roadSigns() {
		if slices.ContainsFunc(sign.LeadsTo, func(id string) bool { return before[id] != next[id] }) {
			w.repaintSign(sign, now)
		}
	}
}
