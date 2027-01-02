package sim

import (
	"log"
	"math/rand"
	"slices"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// store_guest.go — LLM-1702. The guest of the store room behind the Tavern's stage: a traveler
// who comes on fixed days and keeps to that room until he goes.
//
// He is a visitor like the others (VisitorState, the shared visitor agent, a row of his own in
// recurring_visitor for what he remembers of a player), but he has a calendar of his own beside
// the limit on visitors, makes no rounds, buys nothing and needs no bed or food.
//
// Who he is and what he says are texts of the village (game_text, look.go), not code: without
// them nobody comes. So a village without such texts has a shut store.

// StoreGuestTexts is the text group with who he is and what he says.
const StoreGuestTexts = "store-guest"

// The texts of the group by index. Only the name and the character are needed.
const (
	storeTextName = 1
	// His character for the villagers' model: 2 to 5, one after the other, because one text
	// has a limit (MaxTextChars).
	storeTextCharacter     = 2
	storeTextCharacterLast = 5
	// What his prompt ends with: the model goes by what it read last.
	storeTextReminder = 6
	// What he says at the tray, each at most once in a visit.
	storeTextSit     = 10 // a player sits down for the first time
	storeTextBack    = 11 // comes back to a tray that was begun
	storeTextLeave   = 12 // gets up from a tray that is not done
	storeTextCracked = 13 // the crucible cracks
	storeTextLate    = 14 // gets up on his last evening
	storeTextAllTold = 15 // sits down when he has told everything, once and never again
	// What he tells, one for each finished tray: from here on, until an index is missing.
	storeTextTale = 21
)

// StoreGuestID is his actor id on every visit.
const StoreGuestID ActorID = "vstr-51702a0e"

// StoreGuestArchetype is his calling, as far as anybody can tell.
const StoreGuestArchetype = "traveler"

// StoreGuestSpriteName is his look, an npc_sprite row. It is not among those that the editor
// offers (VisitorSpriteCatalogNames).
const StoreGuestSpriteName = "Visitor guest of the store"

// storeGuestSeat is the station where he sits.
const storeGuestSeat = "stool_west"

// storeGuestLatestArrival: he comes in the evening, from dusk until this minute of the day.
const storeGuestLatestArrival = 22 * 60

// storeGuestLastEvening: with so much left before he goes, it is his last evening.
const storeGuestLastEvening = 12 * time.Hour

// IsStoreGuest reports whether an actor id is his.
func IsStoreGuest(id ActorID) bool { return id == StoreGuestID }

// StoreGuestCharacter is his character for the prompt, "" without one.
func StoreGuestCharacter(texts map[TextKey]string) string {
	var parts []string
	for i := storeTextCharacter; i <= storeTextCharacterLast; i++ {
		if part := textIn(texts, StoreGuestTexts, i, DefaultLanguage); part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "\n\n")
}

// StoreGuestReminder is what his prompt ends with, "" for nothing.
func StoreGuestReminder(texts map[TextKey]string) string {
	return textIn(texts, StoreGuestTexts, storeTextReminder, DefaultLanguage)
}

// storeGuestName is his name, "" when this village has no such guest.
func storeGuestName(texts map[TextKey]string) string {
	if StoreGuestCharacter(texts) == "" {
		return ""
	}
	return textIn(texts, StoreGuestTexts, storeTextName, DefaultLanguage)
}

// theStore is the building with a store room, and that room.
func theStore(w *World) (StructureID, *Room) {
	var at StructureID
	var store *Room
	for id, st := range w.Structures {
		for _, rm := range st.Rooms {
			if rm != nil && rm.Kind == RoomKindStore && (store == nil || rm.ID < store.ID) {
				at, store = id, rm
			}
		}
	}
	return at, store
}

// storeRoomOf is the store room that an actor is in, else 0.
func storeRoomOf(w *World, a *Actor) RoomID {
	if a == nil || a.InsideRoomID == 0 || a.InsideStructureID == "" {
		return 0
	}
	if rm := findRoom(w, a.InsideRoomID); rm != nil && rm.Kind == RoomKindStore && rm.StructureID == a.InsideStructureID {
		return rm.ID
	}
	return 0
}

// storeGuestStaysAt reports whether a is the guest of the store room and structureID the building
// where he stays. He belongs to the house until he leaves: he is not turned out when it shuts for
// the night, and a shut door lets him in.
func storeGuestStaysAt(w *World, a *Actor, structureID StructureID) bool {
	if a == nil || !IsStoreGuest(a.ID) || a.VisitorState == nil || a.VisitorState.Phase == VisitorPhaseDeparting {
		return false
	}
	at, store := theStore(w)
	return store != nil && at == structureID
}

// --- his days ---

// storeGuestStay is the stay that now falls in: from Friday at dusk to Sunday at daybreak, in the
// village's time. ok is false on any other day.
func storeGuestStay(w *World, now time.Time) (from, until time.Time, ok bool) {
	dawn, dusk, clock := worldDawnDuskMinutes(w)
	loc := w.Settings.Location
	if !clock || loc == nil {
		return time.Time{}, time.Time{}, false
	}
	local := now.In(loc)
	friday := local.Day() - (int(local.Weekday())-int(time.Friday)+7)%7
	from = time.Date(local.Year(), local.Month(), friday, dusk/60, dusk%60, 0, 0, loc)
	until = time.Date(local.Year(), local.Month(), friday+2, dawn/60, dawn%60, 0, 0, loc)
	return from, until, !now.Before(from) && now.Before(until)
}

// storeGuestDue reports whether he comes now, and until when he stays.
func storeGuestDue(w *World, now time.Time) (time.Time, bool) {
	from, until, ok := storeGuestStay(w, now)
	if !ok || w.Actors[StoreGuestID] != nil {
		return time.Time{}, false
	}
	_, dusk, _ := worldDawnDuskMinutes(w)
	if minute := localMinuteOfDay(w, now); minute < dusk || minute >= storeGuestLatestArrival {
		return time.Time{}, false
	}
	// He was here in this stay already, and somebody sent him away.
	if rv := w.recurringVisitorByName(storeGuestName(w.Texts)); rv != nil && rv.VisitCount > 0 && !rv.LastSeenAt.Before(from) {
		return time.Time{}, false
	}
	return until, true
}

// tendStoreGuest brings him when he is due, and keeps him where he belongs. Each visitor tick.
//
// MUST be called from inside a Command.Fn.
func tendStoreGuest(w *World, now time.Time, r *rand.Rand) {
	a := w.Actors[StoreGuestID]
	if a == nil {
		if until, due := storeGuestDue(w, now); due {
			bringStoreGuest(w, until, now, r)
		}
		return
	}
	if a.VisitorState == nil || a.VisitorState.Phase == VisitorPhaseDeparting {
		return
	}
	if a.Acquaintances == nil {
		storeGuestKnowsAgain(w, a) // after a restart
	}
	// He eats and sleeps, but not before the village.
	for key := range a.Needs {
		a.Needs[key] = 0
	}
	if a.MoveIntent != nil {
		return
	}
	if storeRoomOf(w, a) != 0 {
		takeStoreSeat(w, a) // a restart gives everybody a square, not each his own
		return
	}
	// A restart on his way, or something held him up.
	if !seatStoreGuest(w, a, now) {
		if at, store := theStore(w); store != nil {
			walkStoreGuest(w, a, at, now)
		}
	}
}

// bringStoreGuest lets him come in by a road, to stay until then. False when he cannot: no
// texts, no store room, or no road to it.
func bringStoreGuest(w *World, until, now time.Time, r *rand.Rand) bool {
	name := storeGuestName(w.Texts)
	at, store := theStore(w)
	if name == "" || store == nil || w.Actors[StoreGuestID] != nil || displayNameInUseAny(w, name) {
		return false
	}
	obj := w.VillageObjects[VillageObjectID(at)]
	if obj == nil {
		return false
	}
	grid, err := buildWalkGrid(w)
	if err != nil {
		log.Printf("sim/store guest: walk grid: %v", err)
		return false
	}
	edge, ok := pickVisitorEdgeTileFor(w, grid, at, obj.Pos.Tile(), inputsRandOrDefault(r))
	if !ok {
		log.Printf("sim/store guest: no road to %s", at)
		return false
	}
	vs := &VisitorState{Archetype: StoreGuestArchetype, ExpiresAt: until, Phase: VisitorPhaseArriving}
	sprite, ok := visitorSpriteID(w, vs)
	if !ok {
		log.Printf("sim/store guest: no sprite %q", StoreGuestSpriteName)
	}
	a := &Actor{
		ID: StoreGuestID, DisplayName: name, Kind: KindNPCShared, LLMAgent: VisitorAgentName,
		Pos: edge, SpriteID: sprite, Facing: "south", Needs: seedVisitorNeeds(), VisitorState: vs, State: StateIdle,
	}
	w.Actors[a.ID] = a
	w.outdoorActors[a.ID] = struct{}{}
	w.storeGuestSaid = nil
	w.emit(&NPCCreated{
		ActorID: a.ID, DisplayName: name, Kind: a.Kind, LLMAgent: a.LLMAgent, X: edge.X, Y: edge.Y,
		Facing: a.Facing, Sprite: w.Sprites[sprite], At: now.UTC(),
	})
	// His row is made at once and not when he first meets a player: it says that he has come.
	w.promoteVisitorIfNeeded(a, now)
	storeGuestKnowsAgain(w, a)
	walkStoreGuest(w, a, at, now)
	log.Printf("sim/store guest: arrived, stays until %s", until.Format(time.RFC3339))
	return true
}

// walkStoreGuest sends him into the building, or to its door when he cannot get in. Whoever spoke
// to him at the door does not hold him there.
func walkStoreGuest(w *World, a *Actor, at StructureID, now time.Time) {
	_, err := MoveActor(a.ID, NewStructureEnterDestination(at), true, now).Fn(w)
	if err == nil {
		return
	}
	// By the place alone: conversationalScopeStructure knows no door while the house is shut, and he
	// would walk to it again on every tick.
	if AtDoorOf(w.VillageObjects, w.Assets, a.InsideStructureID, a.Pos, at) {
		return // he waits at the door
	}
	if _, err := MoveActor(a.ID, NewStructureVisitDestination(at), true, now).Fn(w); err != nil {
		log.Printf("sim/store guest: no way to %s: %v", at, err)
	}
}

// storeGuestKnowsAgain gives him the names of the players whom he met before. A visitor's
// acquaintances are not saved; his row in recurring_visitor has them.
func storeGuestKnowsAgain(w *World, a *Actor) {
	a.Acquaintances = map[string]Acquaintance{}
	if rv := w.RecurringVisitors[RecurringVisitorID(a.VisitorState.RecurringID)]; rv != nil {
		for _, known := range rv.Acquaintances {
			a.Acquaintances[known.PCDisplayName] = Acquaintance{FirstInteractedAt: known.FirstMetAt}
		}
	}
}

// seatStoreGuest takes him from the common room to his seat in the store. False when he is not
// in the building.
func seatStoreGuest(w *World, a *Actor, now time.Time) bool {
	at, store := theStore(w)
	if store == nil || a.InsideStructureID != at {
		return false
	}
	if a.CurrentHuddleID != "" {
		leaveCurrentHuddle(w, a, now)
	}
	setActorRoom(w, a, store.ID)
	takeStoreSeat(w, a)
	return true
}

// takeStoreSeat puts him on his stool, unless somebody else sits on it.
func takeStoreSeat(w *World, a *Actor) {
	plan := actorRoomPlan(w, a)
	if plan == nil {
		return
	}
	i := slices.IndexFunc(plan.Stations, func(s roomlayout.Station) bool { return s.ID == storeGuestSeat })
	if i < 0 || takenRoomSquares(w, a.InsideStructureID, actorPlanRoom(w, a), a.ID)[plan.Stations[i].Square] {
		return
	}
	sq := plan.Stations[i].Square
	setRoomSquare(w, a, &sq) // nothing happens when he is there already
}

// RegisterStoreGuest takes him to his room as soon as he is in the building.
func RegisterStoreGuest(w *World) {
	w.Subscribe(SubscriberFunc(func(w *World, e Event) {
		arrived, ok := e.(*ActorArrived)
		if !ok || !IsStoreGuest(arrived.ActorID) {
			return
		}
		if a := w.Actors[StoreGuestID]; a != nil && a.VisitorState != nil && a.VisitorState.Phase != VisitorPhaseDeparting {
			seatStoreGuest(w, a, arrived.At)
		}
	}))
}

// --- the talk in the store ---

// storeCompany is who would hear somebody in the store room: the others who are awake in it.
func storeCompany(w *World, self *Actor, now time.Time) []ActorID {
	room := storeRoomOf(w, self)
	if room == 0 {
		return nil
	}
	var out []ActorID
	for id, a := range w.Actors {
		if id != self.ID && storeRoomOf(w, a) == room && a.State != StateSleeping && colocatedConversationalKind(a, now, PCPresenceStaleAfter(w)) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// ensureStoreHuddle puts everybody in the store room into that room's own conversation. Nobody in
// the Tavern is in it, and it has no scene, so nothing can be bought in there.
func ensureStoreHuddle(w *World, self *Actor, now time.Time) error {
	room := storeRoomOf(w, self)
	company := storeCompany(w, self, now)
	if room == 0 || len(company) == 0 {
		return nil
	}
	for _, id := range append([]ActorID{self.ID}, company...) {
		if _, err := joinHuddleIn(id, self.InsideStructureID, room, "", now).Fn(w); err != nil {
			return err
		}
	}
	return nil
}

// --- the tray on his table ---

// TrayMoment is what just happened at the tray.
type TrayMoment string

const (
	TraySat     TrayMoment = "sat"     // a player opened it
	TrayRose    TrayMoment = "rose"    // closed it
	TrayCracked TrayMoment = "cracked" // lost
	TrayDone    TrayMoment = "done"    // won
)

// Valid reports whether m is one of them.
func (m TrayMoment) Valid() bool {
	return m == TraySat || m == TrayRose || m == TrayCracked || m == TrayDone
}

// AtTheTray tells the guest what a player just did at the tray on his table, and answers what he
// says to it, "" for nothing. He says it aloud, too. begun: the tray that the player opened or
// left has tiles on it.
//
// The game runs in the client alone, so a finished tray is taken on its word.
func AtTheTray(actorID ActorID, moment TrayMoment, begun bool, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		pc, guest := w.Actors[actorID], w.Actors[StoreGuestID]
		if pc == nil || guest == nil || pc.Kind != KindPC || storeRoomOf(w, pc) == 0 || storeRoomOf(w, pc) != storeRoomOf(w, guest) {
			return "", nil
		}
		rv := w.promoteVisitorIfNeeded(guest, now)
		if rv == nil {
			return "", nil
		}
		recordReturnerAcquaintance(rv, pc, now)
		line := storeGuestLine(w, guest, rv.Acquaintances[pc.ID], moment, begun, now)
		if line == "" {
			return "", nil
		}
		if err := ensureStoreHuddle(w, pc, now); err != nil {
			return "", err
		}
		SpeakAlongside(w, guest.ID, line, "", true, now, "a player's "+string(moment)+" at the tray")
		return line, nil
	}}
}

// storeGuestLine picks what he says and notes that he said it.
func storeGuestLine(w *World, guest *Actor, known *RecurringAcquaintance, moment TrayMoment, begun bool, now time.Time) string {
	if known == nil {
		return ""
	}
	text := func(index int) string { return textIn(w.Texts, StoreGuestTexts, index, DefaultLanguage) }
	once := func(index int) string {
		said := storeSaid{known.PCActorID, index}
		if w.storeGuestSaid[said] {
			return ""
		}
		if w.storeGuestSaid == nil {
			w.storeGuestSaid = map[storeSaid]bool{}
		}
		w.storeGuestSaid[said] = true
		return text(index)
	}
	switch moment {
	case TrayDone:
		tale := text(storeTextTale + known.TalesTold)
		if tale != "" {
			known.TalesTold++
		}
		return tale
	case TraySat:
		switch {
		case known.TalesTold > 0 && !known.AllTold && text(storeTextTale+known.TalesTold) == "":
			known.AllTold = true
			return text(storeTextAllTold)
		case begun:
			return once(storeTextBack)
		case known.TalesTold == 0:
			return once(storeTextSit)
		}
	case TrayRose:
		if guest.VisitorState.ExpiresAt.Sub(now) < storeGuestLastEvening {
			return once(storeTextLate)
		}
		if begun {
			return once(storeTextLeave)
		}
	case TrayCracked:
		return once(storeTextCracked)
	}
	return ""
}

// storeSaid is a line that he has said to somebody in this visit.
type storeSaid struct {
	to    ActorID
	index int
}
