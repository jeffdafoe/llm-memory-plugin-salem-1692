package sim

import (
	"errors"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// dance.go — LLM-1217. While the fiddle plays, idle guests come out on the
// Tavern's dance floor (the floor plan's "dance" places, two to a couple), and
// every so often other couples take their turn. A player dances where they stand
// (LLM-1355): asked on the open floor, they say yes and a villager comes to them.
//
// Whoever dances has a RoomChore for it, the side of the couple they are on. It
// goes out with their square, and any walk ends it, as with the other chores.

// danceLength is how long one set of couples keeps the floor, and how long a
// villager dances with a player.
const danceLength = 75 * time.Second

// The two sides of a couple, as RoomChore. They are not in the floor plan's chores.
const (
	danceWest = "dance_west"
	danceEast = "dance_east"
)

func isDanceChore(chore string) bool {
	return chore == danceWest || chore == danceEast
}

// danceTurn is the set on the floor now; the zero value is none. Nothing is
// stored: after a restart the next pass starts a new one.
type danceTurn struct {
	At    StructureID
	Until time.Time
}

// playerDance is a player's dance with a villager.
type playerDance struct {
	With  ActorID
	Until time.Time
}

// reconcileDance changes the couples when their time is up, or the music moves
// or stops. It runs on the familiar tick, after the music is worked out.
// MUST be called from inside a Command.Fn.
func reconcileDance(w *World, now time.Time) {
	endPlayerDances(w, now)
	at := w.music.StructureID
	if at != "" && at == w.dance.At && now.Before(w.dance.Until) || at == "" && w.dance.At == "" {
		return
	}
	danced := clearDanceFloor(w, w.dance.At)
	if at == "" {
		// Looked at again every pass until the floor is clear: a dancer may be
		// eating, or have nowhere to go.
		w.dance.Until = time.Time{}
		if !villagerOnDanceFloor(w, w.dance.At) {
			w.dance.At = ""
		}
		return
	}
	w.dance = danceTurn{At: at, Until: now.Add(danceLength)}
	fillDanceFloor(w, at, danced, now)
}

// clearDanceFloor sends the dancers back among the guests, and returns them.
// One who is eating or at a task, or has no free place to go, stays. Those who
// dance with a player are not on it.
func clearDanceFloor(w *World, at StructureID) map[ActorID]bool {
	danced := map[ActorID]bool{}
	for id := range w.actorsByStructure[at] {
		a := w.Actors[id]
		if a == nil || !onDanceFloor(w, a) || dancesWithPlayer(w, id) {
			continue
		}
		if danceFree(a, at) {
			danced[id] = true
		}
		leaveDance(w, a)
	}
	return danced
}

// leaveDance: a villager dances no more, and goes back among the guests. One who is
// at something else by now (a meal, a task, on the way out, asleep) is left to it,
// and one with no place to go stays where they stand.
func leaveDance(w *World, a *Actor) {
	if danceFree(a, a.InsideStructureID) {
		if sq := pickRoomSquare(w, a, false); sq != nil && walkInRoom(w, a, *sq) != nil {
			return
		}
	}
	if isDanceChore(a.RoomChore) {
		clearRoomChore(w, a)
	}
}

func villagerOnDanceFloor(w *World, at StructureID) bool {
	for id := range w.actorsByStructure[at] {
		if a := w.Actors[id]; a != nil && isAgentNPC(a) && onDanceFloor(w, a) {
			return true
		}
	}
	return false
}

// fillDanceFloor brings out a couple when two idle guests are in the room, and a
// second when six are. Those who have just danced go last.
func fillDanceFloor(w *World, at StructureID, danced map[ActorID]bool, now time.Time) {
	var idle []*Actor
	for id := range w.actorsByStructure[at] {
		a := w.Actors[id]
		if a != nil && isAgentNPC(a) && id != w.music.ActorID && roomDriftIdle(a, at) && inTavernRoom(w, a, now) &&
			!playerSpokeWith(w, a, now) {
			idle = append(idle, a)
		}
	}
	rand.Shuffle(len(idle), func(i, j int) { idle[i], idle[j] = idle[j], idle[i] })
	slices.SortStableFunc(idle, func(a, b *Actor) int {
		switch {
		case danced[a.ID] == danced[b.ID]:
			return 0
		case danced[b.ID]:
			return -1
		}
		return 1
	})
	couples := 0
	if len(idle) >= 2 {
		couples = 1
	}
	if len(idle) >= 6 {
		couples = 2
	}
	floor := roomPlan(w, at).Places(roomlayout.UseDance)
	for i := 0; i+1 < len(floor) && couples > 0 && len(idle) >= 2; i += 2 {
		west, east := floor[i], floor[i+1]
		if danceFloorHeld(w, at, west) != nil || danceFloorHeld(w, at, east) != nil {
			continue
		}
		walkToWork(w, idle[0], west, danceWest)
		walkToWork(w, idle[1], east, danceEast)
		idle = idle[2:]
		couples--
	}
}

// danceFloorHeld is whoever in the building's common room has the square.
func danceFloorHeld(w *World, at StructureID, sq roomlayout.Square) *Actor {
	for id := range w.actorsByStructure[at] {
		if a := w.Actors[id]; a != nil && a.RoomSquareRoom == "" && a.RoomSquare != nil && *a.RoomSquare == sq {
			return a
		}
	}
	return nil
}

// onDanceFloor reports whether a stands on one of the room's dance places.
func onDanceFloor(w *World, a *Actor) bool {
	layout := actorRoomPlan(w, a)
	return layout != nil && a.RoomSquare != nil && slices.Contains(layout.Places(roomlayout.UseDance), *a.RoomSquare)
}

// dancing reports whether a dances while the fiddle plays there.
func dancing(w *World, a *Actor) bool {
	return w.music.StructureID != "" && a.InsideStructureID == w.music.StructureID && isDanceChore(a.RoomChore)
}

// dancingWith is who a dances with in a dance with a player, or "".
func dancingWith(w *World, id ActorID) ActorID {
	if d, ok := w.playerDances[id]; ok {
		return d.With
	}
	for player, d := range w.playerDances {
		if d.With == id {
			return player
		}
	}
	return ""
}

func dancesWithPlayer(w *World, id ActorID) bool {
	return dancingWith(w, id) != ""
}

// ErrDanceRefused: the player cannot dance here and now.
var ErrDanceRefused = errors.New("there is no dancing here just now")

// ErrNoDancePartner: every villager in the room is busy, or there is no room for two.
var ErrNoDancePartner = errors.New("nobody is free to dance just now")

// PlayerDanceResult answers DanceWithPlayer: who came to dance.
type PlayerDanceResult struct {
	Partner ActorID
}

// DanceWithPlayer: the player said yes, and a villager comes to dance with them
// where they stand, or on the nearest floor with room for two.
func DanceWithPlayer(actorID ActorID, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			a := w.Actors[actorID]
			if a == nil || !mayDance(w, a, now) {
				return nil, ErrDanceRefused
			}
			// They may have walked out of a dance a moment ago.
			endPlayerDance(w, a.ID)
			partners := dancePartners(w, a, now)
			// First somebody who can dance where the player stands, else anybody.
			for _, stay := range []bool{true, false} {
				for _, partner := range partners {
					at, beside, side, ok := danceSpot(w, a, partner)
					if !ok || stay && at != *a.RoomSquare {
						continue
					}
					startPlayerDance(w, a, partner, at, beside, side, now)
					return PlayerDanceResult{Partner: partner.ID}, nil
				}
			}
			return nil, ErrNoDancePartner
		},
	}
}

func startPlayerDance(w *World, player, partner *Actor, at, beside roomlayout.Square, side string, now time.Time) {
	left := leftAlone(w, partner)
	other := danceEast
	if side == danceEast {
		other = danceWest
	}
	walkToWork(w, player, at, side)
	walkToWork(w, partner, beside, other)
	if left != nil {
		leaveDance(w, left)
	}
	if w.playerDances == nil {
		w.playerDances = map[ActorID]playerDance{}
	}
	w.playerDances[player.ID] = playerDance{With: partner.ID, Until: now.Add(danceLength)}
}

// AskToDance reports whether a player who has just walked to the square they hold
// is to be asked: somebody dances there already ("people are dancing"), they are on
// open floor and at nothing else, and a villager could come. The client asks when the
// walk ends.
func AskToDance(w *World, actorID ActorID, now time.Time) bool {
	a := w.Actors[actorID]
	if a == nil || !mayDance(w, a, now) || !openFloor(actorRoomPlan(w, a), *a.RoomSquare) || !anyoneDances(w, a.InsideStructureID) {
		return false
	}
	return slices.ContainsFunc(dancePartners(w, a, now), func(p *Actor) bool {
		_, _, _, ok := danceSpot(w, a, p)
		return ok
	})
}

func anyoneDances(w *World, at StructureID) bool {
	for id := range w.actorsByStructure[at] {
		if a := w.Actors[id]; a != nil && dancing(w, a) {
			return true
		}
	}
	return false
}

// mayDance: a player up in the room where the fiddle plays, who is not eating, at a
// task, leaving, or in a dance already.
func mayDance(w *World, a *Actor, now time.Time) bool {
	return a.Kind == KindPC && w.music.StructureID != "" && a.InsideStructureID == w.music.StructureID &&
		inTavernRoom(w, a, now) && a.RoomSquare != nil && a.MoveIntent == nil && a.SourceActivity == nil &&
		!eatingOrDrinking(a) && !dancing(w, a)
}

// dancePartners is the villagers who could dance with the player: those who are not
// dancing first, then those on the dance floor.
func dancePartners(w *World, player *Actor, now time.Time) []*Actor {
	at := player.InsideStructureID
	var out []*Actor
	for id := range w.actorsByStructure[at] {
		a := w.Actors[id]
		if a != nil && isAgentNPC(a) && id != w.music.ActorID && danceFree(a, at) && inTavernRoom(w, a, now) && !dancesWithPlayer(w, id) {
			out = append(out, a)
		}
	}
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	slices.SortStableFunc(out, func(a, b *Actor) int {
		switch {
		case dancing(w, a) == dancing(w, b):
			return 0
		case dancing(w, b):
			return -1
		}
		return 1
	})
	return out
}

// leftAlone is the one a villager now on the dance floor dances with, or nil.
func leftAlone(w *World, a *Actor) *Actor {
	if !dancing(w, a) || a.RoomSquare == nil {
		return nil
	}
	sq := *a.RoomSquare
	if a.RoomChore == danceWest {
		sq.X++
	} else {
		sq.X--
	}
	if b := danceFloorHeld(w, a.InsideStructureID, sq); b != nil && b.Kind != KindPC && dancing(w, b) {
		return b
	}
	return nil
}

// danceSpot is two free squares side by side for the player and their partner:
// the player's own when it can be, else the nearest to them. side is the player's.
func danceSpot(w *World, player, partner *Actor) (at, beside roomlayout.Square, side string, ok bool) {
	layout := actorRoomPlan(w, player)
	if layout == nil || partner.RoomSquare == nil {
		return at, beside, "", false
	}
	taken := takenRoomSquares(w, player.InsideStructureID, "", player.ID)
	// The partner's own square is free for them, and not for the player.
	theirOwn := *partner.RoomSquare
	free := func(sq roomlayout.Square) bool { return (!taken[sq] || sq == theirOwn) && openFloor(layout, sq) }
	best := 0
	for y := range layout.Height() {
		for x := range layout.Width() - 1 {
			west, east := roomlayout.Square{X: x, Y: y}, roomlayout.Square{X: x + 1, Y: y}
			if !free(west) || !free(east) {
				continue
			}
			for _, s := range []string{danceWest, danceEast} {
				mine, theirs := west, east
				if s == danceEast {
					mine, theirs = east, west
				}
				// Nobody walks onto a square the other one still stands on.
				if theirs == *player.RoomSquare || mine == theirOwn {
					continue
				}
				way, their := layout.Path(*player.RoomSquare, mine), layout.Path(*partner.RoomSquare, theirs)
				if way == nil || their == nil {
					continue
				}
				// The player's steps count far more than the villager's.
				if steps := 1000*len(way) + len(their); !ok || steps < best {
					at, beside, side, best, ok = mine, theirs, s, steps, true
				}
			}
		}
	}
	return at, beside, side, ok
}

// openFloor: floor to dance on. Not the door, a seat, the bar, the stairs or the
// stage; the villagers' dance places are floor like any other.
func openFloor(layout *roomlayout.Layout, sq roomlayout.Square) bool {
	if layout == nil || !layout.Walkable(sq) || layout.PieceOnly(sq) || sq == layout.Door.Square {
		return false
	}
	return !slices.ContainsFunc(layout.Stations, func(st roomlayout.Station) bool { return st.Square == sq }) ||
		slices.Contains(layout.Places(roomlayout.UseDance), sq)
}

// endPlayerDances ends the dances that are over: their time is up, the music has
// stopped, or one of the two sets off, takes up a task or a meal, or falls asleep.
func endPlayerDances(w *World, now time.Time) {
	for id, d := range w.playerDances {
		on := func(a *Actor) bool {
			return a != nil && dancing(w, a) && a.State != StateSleeping && a.MoveIntent == nil && a.SourceActivity == nil && !eatingOrDrinking(a)
		}
		if !on(w.Actors[id]) || !on(w.Actors[d.With]) || !now.Before(d.Until) {
			endPlayerDance(w, id)
		}
	}
}

// endPlayerDance: neither the player nor their partner dances any more. Nothing for a
// player who is in no dance.
func endPlayerDance(w *World, id ActorID) {
	d, ok := w.playerDances[id]
	if !ok {
		return
	}
	delete(w.playerDances, id)
	if player := w.Actors[id]; player != nil && isDanceChore(player.RoomChore) {
		clearRoomChore(w, player)
	}
	if partner := w.Actors[d.With]; partner != nil && isDanceChore(partner.RoomChore) {
		leaveDance(w, partner)
	}
}
