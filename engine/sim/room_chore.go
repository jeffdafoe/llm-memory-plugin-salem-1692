package sim

import (
	"math/rand"
	"sort"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// room_chore.go — LLM-1208. While a player is in a room with a floor plan, its
// keeper and the hands hired there are seen working: at the counter, over the
// pot while a batch is on, wiping a table, sweeping the floor. It is for show —
// no LLM turn, no effect on what is made or paid — so a room no player is in
// has none of it. The plan's chores say where the work is; the client draws the
// motion.

const (
	// RoomChoreSweepInterval is how often the sweep looks at the rooms, and so
	// how long after a player walks in the work can start.
	RoomChoreSweepInterval = 5 * time.Second
	// roomChoreMin..roomChoreMax: how long someone stays at one piece of work.
	roomChoreMin = 20 * time.Second
	roomChoreMax = 40 * time.Second
	// roomChoreTalk: for this long after a player speaks in their conversation
	// a worker does not walk off. Longer than an LLM reply takes.
	roomChoreTalk = 30 * time.Second
)

// RoomChoreResult reports one sweep: how many took up a piece of work.
type RoomChoreResult struct {
	Started int
}

// WorkInRooms is one pass over the rooms with work in their plan. rng picks the
// work and how long it lasts (a seeded one in tests).
func WorkInRooms(now time.Time, rng *rand.Rand) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			res := RoomChoreResult{}
			sids := make([]StructureID, 0, len(w.actorsByStructure))
			for sid := range w.actorsByStructure {
				sids = append(sids, sid)
			}
			sort.Slice(sids, func(i, j int) bool { return sids[i] < sids[j] })
			for _, sid := range sids {
				layout := roomPlan(w, sid)
				if layout == nil || len(layout.Chores) == 0 {
					continue
				}
				ids := make([]ActorID, 0, len(w.actorsByStructure[sid]))
				for id := range w.actorsByStructure[sid] {
					ids = append(ids, id)
				}
				sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
				watched := playerInRoom(w, ids, now)
				for _, id := range ids {
					a := w.Actors[id]
					if a == nil || isDanceChore(a.RoomChore) {
						continue
					}
					who := ""
					if watched && !roomChoreBusy(w, a) {
						who = roomWorker(w, a, sid, now)
					}
					if who == "" {
						leaveRoomChore(w, a)
						continue
					}
					if now.Before(a.RoomChoreUntil) || playerSpokeWith(w, a, now) {
						continue
					}
					a.RoomChoreUntil = now.Add(roomChoreMin + time.Duration(rng.Int63n(int64(roomChoreMax-roomChoreMin)+1)))
					if takeRoomChore(w, a, layout, who, batchOn(w, ids, sid), rng) {
						res.Started++
					}
				}
			}
			return res, nil
		},
	}
}

// playerInRoom: a player, awake and connected, is in the common room with them.
func playerInRoom(w *World, ids []ActorID, now time.Time) bool {
	for _, id := range ids {
		a := w.Actors[id]
		if a != nil && a.Kind == KindPC && a.State != StateSleeping && a.RoomSquareRoom == "" &&
			!PCPresenceStale(a.LastPCSeenAt, now, PCPresenceStaleAfter(w)) {
			return true
		}
	}
	return false
}

// roomWorker: whose work a does in the common room of sid — the keeper's in
// their own hours, a hand's while hired by someone whose post it is — or "".
func roomWorker(w *World, a *Actor, sid StructureID, now time.Time) string {
	if a.Kind == KindPC || a.RoomSquare == nil || a.RoomSquareRoom != "" {
		return ""
	}
	if a.WorkStructureID == sid {
		closed := a.ClosedUntil != nil && a.ClosedUntil.After(now)
		if !closed && actorOnShift(w, a, localMinuteOfDay(w, now)) {
			return roomlayout.ByKeeper
		}
		return ""
	}
	offer := WorkerWorkingOffer(w.LaborLedger, a.ID)
	if offer == nil {
		return ""
	}
	if employer := w.Actors[offer.EmployerID]; employer != nil && employer.WorkStructureID == sid {
		return roomlayout.ByHand
	}
	return ""
}

// roomChoreBusy: asleep or resting, leaving, at a timed task (stoking, mending),
// eating, or playing the fiddle.
func roomChoreBusy(w *World, a *Actor) bool {
	return a.State == StateSleeping || a.State == StateResting || a.MoveIntent != nil || a.SourceActivity != nil ||
		eatingOrDrinking(a) || a.ID == w.music.ActorID
}

// playerSpokeWith: a player said something in a's conversation a moment ago.
func playerSpokeWith(w *World, a *Actor, now time.Time) bool {
	h := w.Huddles[a.CurrentHuddleID]
	if h == nil {
		return false
	}
	for _, u := range h.RecentUtterances {
		if speaker := w.Actors[u.SpeakerID]; speaker != nil && speaker.Kind == KindPC && now.Sub(u.At) < roomChoreTalk {
			return true
		}
	}
	return false
}

// batchOn is what the structure's keeper, there, has a batch of under way, or "".
func batchOn(w *World, ids []ActorID, sid StructureID) ItemKind {
	for _, id := range ids {
		if a := w.Actors[id]; a != nil && a.WorkStructureID == sid && a.ProductionActivity != nil {
			return a.ProductionActivity.Item
		}
	}
	return ""
}

// takeRoomChore walks a to a piece of work picked at random from what is free,
// never the one they were just at when there is another.
func takeRoomChore(w *World, a *Actor, layout *roomlayout.Layout, who string, making ItemKind, rng *rand.Rand) bool {
	type work struct {
		id string
		at roomlayout.Square
	}
	taken := takenRoomSquares(w, a.InsideStructureID, "", a.ID)
	var options []work
	for _, c := range layout.Chores {
		if c.For(who) && !taken[c.Square] && c.On(string(making)) {
			options = append(options, work{c.ID, c.Square})
		}
	}
	if who == roomlayout.ByKeeper {
		// Standing at their place, done with the counter for a while.
		options = append(options, work{"", layout.Keeper.Square})
	}
	if len(options) > 1 {
		for i, o := range options {
			if o.id == a.RoomChore {
				options = append(options[:i], options[i+1:]...)
				break
			}
		}
	}
	if len(options) > 0 {
		pick := options[rng.Intn(len(options))]
		if walkToWork(w, a, pick.at, pick.id) != nil {
			return true
		}
	}
	// Nothing else to do: the old work may be over (the batch done).
	clearRoomChore(w, a)
	return false
}

// leaveRoomChore: a stops work — the keeper back to their place, anyone else
// where they stand. Nothing for someone not at any.
func leaveRoomChore(w *World, a *Actor) {
	if a.RoomChore == "" {
		return
	}
	a.RoomChoreUntil = time.Time{}
	// At the fire or mending, the keeper's own walks see to where they go.
	if a.SourceActivity == nil {
		keeperBackToPlace(w, a)
	}
	clearRoomChore(w, a)
}

// clearRoomChore: a stops work where they stand.
func clearRoomChore(w *World, a *Actor) {
	if a.RoomChore != "" {
		a.RoomChore = ""
		w.emit(&ActorRoomSquareChanged{ActorID: a.ID, StructureID: a.InsideStructureID, Room: a.RoomSquareRoom, Square: copyRoomSquare(a.RoomSquare)})
	}
}
