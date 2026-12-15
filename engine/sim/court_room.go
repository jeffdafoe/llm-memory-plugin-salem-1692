package sim

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// court_room.go — LLM-1323. The Magistrate in the Meeting House: a person who
// comes in, stands at the front, says a line that everyone there hears, and goes.
//
// He is the body and the voice of the court session (engine/sim/court), which
// decides what he says. He takes no turns of his own. The engine adds him when
// the court sits and removes him when it rises, as it does a player's duck
// (familiar.go).
//
// World.courtRoom is the one fact the rest reads: the court sits, and where. It
// is held in memory only, and no checkpoint saves him. After an engine restart
// there is no Magistrate and the Meeting House is an ordinary room.
//
// He is KindDecorative: no turns, needs, trade or job. Such an actor is never
// drawn into a conversation (colocatedConversationalKind), so this file puts him
// into the room's own, and everyone in the room with him.

const (
	// MagistrateActorID is his id. He is one person, so it is fixed. It is not a
	// uuid and has no row in the actor table, so every writer that saves an
	// actor's id must leave him out: IsMagistrateActorID.
	MagistrateActorID ActorID = "court-magistrate"

	// MagistrateName is his name on screen and what people call him. He has no
	// other (Jeff, 2026-12-15). As one word, "Magistrate, ..." resolves to him.
	MagistrateName = "Magistrate"

	// meetingHouseID is where the court sits. Read it through courtMeetingHouse.
	meetingHouseID StructureID = "019d9dd0-27db-728f-843a-5c9276b340d1"

	// magistrateSpriteID is a borrowed look, "Visitor preacher (farmer)" (migration
	// LLM-783), until he has his own.
	magistrateSpriteID SpriteID = "783f0c01-0000-4000-8000-000000000008"

	// CourtLineMaxRunes is the longest line he can say at once. The action log cuts
	// a spoken line there, so a longer one would be remembered without its end.
	CourtLineMaxRunes = MaxSpokenActionLogTextLen
)

// actionTypeEnterHuddle marks a villager as part of a conversation from this
// moment. The night's note takes the lines a villager overheard only while they
// have a row of their own in that conversation (loadDayEventsSQL), and people who
// sit and listen to the court write none. The note itself prints nothing for it.
const actionTypeEnterHuddle ActionType = "enter_huddle"

var (
	ErrCourtSitting     = errors.New("the Magistrate is already in the Meeting House")
	ErrCourtNotSitting  = errors.New("the Magistrate is not in the Meeting House")
	ErrCourtNoHouse     = errors.New("there is no Meeting House for the court to sit in")
	ErrCourtSpeaking    = errors.New("the Magistrate is still giving his ruling")
	ErrCourtLineEmpty   = errors.New("there are no words to say")
	ErrCourtLineTooLong = fmt.Errorf("a line can be at most %d characters; say it in parts", CourtLineMaxRunes)
)

// ErrCourtAbsent: the Magistrate spoke to somebody who is not in the room.
type ErrCourtAbsent struct{ Name string }

func (e ErrCourtAbsent) Error() string {
	return fmt.Sprintf("nobody called %q is in the room", e.Name)
}

// courtRoom is the court while it sits (World.courtRoom); nil when it does not.
type courtRoom struct {
	At    StructureID
	Since time.Time
	// Until is when the court is over at the latest (endCourtAtLimit). Zero: an
	// operator brought him in by hand, and he stays until he is sent away.
	Until time.Time
	// Cases are the matters of this court: whether one is still open when its time is up,
	// and whom they concern when he leaves.
	Cases []CourtCaseID
	// QuietUntil is when the room has had time to read the last line (CourtFreeAt).
	QuietUntil time.Time
	// Ruling is a ruling that is being said in parts. Ruled: the ruling on the matter now
	// before the court is given.
	Ruling *courtSpokenRuling
	Ruled  bool
	// Floor is the open floor (court_floor.go), nil until he opens it. Opened is how many
	// cases he has opened for people in this court, Now the last one that he heard at once.
	Floor  *courtFloor
	Opened int
	Now    CourtCaseID
	// Closing: he has said his last words and goes when they are read (endCourtAtLimit).
	Closing bool
	// Testimony is what was said so far, Question the question that waits for an
	// answer, and LastReply what came of the one before (court_question.go).
	Testimony courtTestimony
	Question  *courtQuestion
	LastReply *CourtReply
	// Listening is the conversation each villager was last marked as part of
	// (actionTypeEnterHuddle), so that each gets one row for each time they join.
	Listening map[ActorID]HuddleID
}

// CourtPerson is one person in the court's conversation.
type CourtPerson struct {
	ID        ActorID
	Name      string
	Player    bool
	Constable bool
}

// CourtRoomView says whether the court sits and who is there to hear it, by name.
type CourtRoomView struct {
	Sitting bool
	At      StructureID
	Since   time.Time
	People  []CourtPerson
	// Closing: his time is up, and he is about to leave. Nothing more can be said.
	Closing bool
	// Floor: the floor is open (court_floor.go).
	Floor bool
}

// Presides reports whether he is there and can still speak to the room.
func (v CourtRoomView) Presides() bool { return v.Sitting && !v.Closing }

// CourtSaid is what became of one line: who heard it, and whom it was said to
// (nil for the whole room).
type CourtSaid struct {
	To      *CourtPerson
	HeardBy []CourtPerson
}

// IsMagistrateActorID reports whether id is the Magistrate's.
func IsMagistrateActorID(id ActorID) bool {
	return id == MagistrateActorID
}

// InCourtSince is cmd for the court that began at since, and no other: an operator can have
// closed it and opened another while the Magistrate was thinking. With that court gone it
// is ErrCourtNotSitting.
func InCourtSince(since time.Time, cmd Command) Command {
	return Command{Fn: func(w *World) (any, error) {
		if w.courtRoom == nil || !w.courtRoom.Since.Equal(since) {
			return nil, ErrCourtNotSitting
		}
		return cmd.Fn(w)
	}}
}

// EnterCourt brings the Magistrate into the Meeting House and opens the court.
// Replies with a CourtRoomView. The room window walks him in from the door, as it
// does anyone who comes in.
func EnterCourt(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if w.courtRoom != nil {
			return nil, ErrCourtSitting
		}
		// The building the village is called to (court_call.go), so that he cannot
		// come to one house while the people wait in another.
		house, ok := courtMeetingHouse(w)
		if !ok {
			return nil, ErrCourtNoHouse
		}
		door, ok := structureEntryTile(w, house)
		if !ok {
			return nil, ErrCourtNoHouse
		}
		sprite := w.Sprites[magistrateSpriteID]
		if sprite == nil {
			log.Printf("sim/court_room: sprite %s missing; the Magistrate is not drawn", magistrateSpriteID)
		}
		a := &Actor{
			ID:          MagistrateActorID,
			DisplayName: MagistrateName,
			// With no acquaintance recorded (handleAcquaintance), a prompt names him
			// by his role: "the Magistrate".
			Role:       MagistrateName,
			Kind:       KindDecorative,
			SpriteID:   magistrateSpriteID,
			Facing:     "south",
			Pos:        door,
			Needs:      seedVisitorNeeds(),
			Inventory:  map[ItemKind]int{},
			Attributes: map[string][]byte{},
			State:      StateIdle,
		}
		w.Actors[a.ID] = a
		w.outdoorActors[a.ID] = struct{}{}
		setActorInsideStructure(w, a, house)
		// Told last, with his place in it: a client that still has to load his
		// picture draws him from this frame alone.
		w.emit(&NPCCreated{
			ActorID:           a.ID,
			DisplayName:       a.DisplayName,
			Kind:              a.Kind,
			X:                 a.Pos.X,
			Y:                 a.Pos.Y,
			Facing:            a.Facing,
			Sprite:            sprite,
			InsideStructureID: a.InsideStructureID,
			RoomSquare:        copyRoomSquare(a.RoomSquare),
			At:                now.UTC(),
		})
		forgetCourtAfter(w) // a new court: nobody is told of the last one any more
		w.courtRoom = &courtRoom{At: house, Since: now, Listening: map[ActorID]HuddleID{}}
		tendCourtRoom(w, now)
		return courtRoomView(w, now), nil
	}}
}

// SayInCourt speaks one line as the Magistrate, to the room or, when to is not
// empty, to one person in it by name. Everybody in the room hears it either way.
// Replies with a CourtSaid.
//
// This is not SpeakTo. The checks there hold back a small model that addresses
// people who have left, claims a payment nobody made or repeats itself before it
// is answered. Here the words are the court's, and are said as given.
func SayInCourt(text, to string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		endCourtAtLimit(w, now)
		if !courtPresides(w, now) {
			return nil, ErrCourtNotSitting
		}
		if w.courtRoom.Ruling != nil {
			return nil, ErrCourtSpeaking
		}
		return sayInCourt(w, text, to, now)
	}}
}

// sayInCourt says the line, also when his time is up: the rest of a ruling, and his last
// words. MUST be called from inside a Command.Fn, with him in the room.
func sayInCourt(w *World, text, to string, now time.Time) (CourtSaid, error) {
	line, err := courtLine(text)
	if err != nil {
		return CourtSaid{}, err
	}
	// Whoever has come in since the last pass hears this line too.
	gatherCourt(w, now)
	a := w.Actors[MagistrateActorID]
	if w.courtRoom == nil || a == nil {
		return CourtSaid{}, ErrCourtNotSitting
	}
	peerSet, peerIDs := buildHuddlePeerSet(w, a.ID, a.CurrentHuddleID)
	var said CourtSaid
	addressed := ActorID("")
	if strings.TrimSpace(to) != "" {
		if addressed, err = courtPersonNamed(w, to, peerIDs); err != nil {
			return CourtSaid{}, err
		}
		p := courtPerson(w.Actors[addressed])
		said.To = &p
	}
	spoke := &Spoke{
		SpeakerID:      a.ID,
		HuddleID:       a.CurrentHuddleID,
		RecipientIDs:   peerIDs,
		PCBystanderIDs: pcBystanders(w, a, peerSet),
		AddressedID:    addressed,
		Text:           line,
		At:             now,
	}
	w.emit(spoke)
	if h := w.Huddles[a.CurrentHuddleID]; h != nil && h.ConcludedAt == nil {
		h.AppendUtterance(a.ID, a.DisplayName, line, now, SpeechID(spoke.EventID()))
	}
	// He has spoken, so nobody is still waiting for him to.
	for _, id := range peerIDs {
		if peer := w.Actors[id]; peer != nil {
			peer.satisfyAwaitedReplyFrom(a.ID)
		}
	}
	noteCourtSpeech(w, a, line, now)
	w.courtRoom.QuietUntil = now.Add(CourtReadingTime(line))
	refreshTalkAt(w, w.courtRoom.At, now)
	said.HeardBy = courtPeople(w, now)
	return said, nil
}

// CourtRoom replies with a CourtRoomView: whether the court sits, and who is there.
func CourtRoom(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		return courtRoomView(w, now), nil
	}}
}

// LeaveCourt closes the court at once and takes the Magistrate out of the world. The
// people who were there go on as an ordinary conversation, and each villager among them
// gets a turn with the news, one after the other (court_after.go).
func LeaveCourt(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if w.courtRoom == nil {
			return nil, ErrCourtNotSitting
		}
		// Whoever came in since the last pass is told that he goes, too.
		tendCourtRoom(w, now)
		closeCourtRoom(w, now)
		return nil, nil
	}}
}

// closeCourtRoom ends the court and begins the time after it, in which his going
// gives nobody a turn (courtQuiets). Then it removes him in the order every actor
// leaves the world (removeFamiliar).
func closeCourtRoom(w *World, now time.Time) {
	if c := w.courtRoom; c != nil {
		if c.Question != nil {
			endCourtQuestion(w, c, CourtEndOver, now)
		}
		if c.Ruling != nil {
			endSpokenRuling(w, c, nil, now) // cut short: nobody has heard all of it
		}
		beginCourtAfter(w, c, now)
	}
	w.courtRoom = nil
	a := w.Actors[MagistrateActorID]
	if a == nil {
		return
	}
	leaveHuddleBeforeRemoval(w, a, now)
	w.emit(&ActorDeparted{
		ActorID:               a.ID,
		DisplayName:           a.DisplayName,
		LastInsideStructureID: a.InsideStructureID,
		LastPosition:          a.Pos,
		At:                    now.UTC(),
	})
	setActorInsideStructure(w, a, "")
	delete(w.outdoorActors, a.ID)
	delete(w.Actors, a.ID)
}

// tendCourtRoom keeps the court in order while it sits, and moves on what takes time
// there: a ruling said in parts, and a question. It runs on the familiar tick. MUST be
// called from inside a Command.Fn.
func tendCourtRoom(w *World, now time.Time) {
	gatherCourt(w, now)
	tendSpokenRuling(w, now)
	tendCourtQuestion(w, now)
	tellPlayersOfFloor(w, now)
}

// gatherCourt sees to the room: the Magistrate at the front, and everyone there in one
// conversation that does not grow old. Also before each line he says. MUST be called from
// inside a Command.Fn.
func gatherCourt(w *World, now time.Time) {
	c := w.courtRoom
	if c == nil {
		return
	}
	a := w.Actors[MagistrateActorID]
	if a == nil {
		// Deleted in the editor: there is no court without him.
		closeCourtRoom(w, now)
		return
	}
	takeCourtPlace(w, a)

	// The structure's scene goes with the conversation, as in EnsureColocatedHuddle:
	// those who talk on after the court can then trade in it.
	sceneID, err := findOrCreateStructureScene(w, c.At, now)
	if err != nil {
		log.Printf("sim/court_room: scene: %v", err)
	}
	for _, id := range append([]ActorID{a.ID}, courtArrivals(w, now)...) {
		// Their own rows elsewhere ended the last stretch, so a new one starts.
		delete(c.Listening, id)
		if _, err := JoinHuddle(id, c.At, sceneID, now).Fn(w); err != nil {
			log.Printf("sim/court_room: join %s: %v", id, err)
		}
	}
	for id := range w.actorsByHuddle[a.CurrentHuddleID] {
		markListening(w, w.Actors[id], now)
	}
	refreshTalkAt(w, c.At, now)
}

// courtArrivals are the people in the room who are not in its conversation yet:
// awake villagers and players with a live client. Somebody on the way out is left
// to go.
func courtArrivals(w *World, now time.Time) []ActorID {
	staleAfter := PCPresenceStaleAfter(w)
	var out []ActorID
	for id := range w.actorsByStructure[w.courtRoom.At] {
		a := w.Actors[id]
		if a == nil || a.MoveIntent != nil || !colocatedConversational(a, now, staleAfter) || audienceRoomScope(w, a) != 0 {
			continue
		}
		if h := w.Huddles[a.CurrentHuddleID]; h != nil && h.ConcludedAt == nil && h.StructureID == w.courtRoom.At {
			continue
		}
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// takeCourtPlace walks him to the front when he is not there and the place is
// free (takeStage does the same for the fiddler).
func takeCourtPlace(w *World, a *Actor) {
	layout := actorRoomPlan(w, a)
	if layout == nil {
		return
	}
	if st := layout.StationFor(roomlayout.UseCourt); st != nil && (a.RoomSquare == nil || *a.RoomSquare != st.Square) {
		walkInRoom(w, a, st.Square)
	}
}

// markListening writes the row that lets a villager's night note hold what is
// said here (actionTypeEnterHuddle), once for each conversation. In the durable
// log only: it is no deed, so neither the villager's own trail nor the player's
// talk panel shows it.
func markListening(w *World, a *Actor, now time.Time) {
	if a == nil || !isAgentNPC(a) || a.VisitorState != nil || w.courtRoom.Listening[a.ID] == a.CurrentHuddleID {
		return
	}
	w.courtRoom.Listening[a.ID] = a.CurrentHuddleID
	w.AppendActionLogDurable(DurableActionLogRow{
		ActorID:     a.ID,
		OccurredAt:  now,
		ActionType:  actionTypeEnterHuddle,
		Payload:     map[string]any{},
		SpeakerName: a.DisplayName,
		HuddleID:    a.CurrentHuddleID,
		Source:      "engine",
	})
}

// atCourt reports whether a is before the court: in the room while it sits, or
// in its conversation from the doorway.
func atCourt(w *World, a *Actor) bool {
	if w.courtRoom == nil || a == nil || IsMagistrateActorID(a.ID) {
		return false
	}
	if courtHuddle(w, a.CurrentHuddleID) {
		return true
	}
	return a.InsideStructureID == w.courtRoom.At && audienceRoomScope(w, a) == 0
}

// courtHuddle reports whether id is the conversation of a court that sits.
func courtHuddle(w *World, id HuddleID) bool {
	if w.courtRoom == nil || id == "" {
		return false
	}
	h := w.Huddles[id]
	return h != nil && h.ConcludedAt == nil && h.StructureID == w.courtRoom.At
}

// courtQuiets reports whether coming into and leaving the conversation at this
// structure gives nobody a turn. While the court sits people come in one by one,
// and a turn for everyone there at each of them would be a room full of greetings. After
// it they leave one by one, and that would be as many farewells.
func courtQuiets(w *World, structureID StructureID) bool {
	return (w.courtRoom != nil && structureID == w.courtRoom.At) ||
		(w.courtAfter != nil && structureID == w.courtAfter.At)
}

// SpeechListeners is who gets a turn to answer a line. While the court sits that
// is nobody but the person it is said to; the rest still hear it. In the minutes after
// the court it is that person, or one who can answer (two for a player's line), and not
// all ten. In any other conversation PartyListeners decides.
//
// The Magistrate's own lines ask nobody: when he calls on a person, the question
// itself gives them the turn (tendCourtTurn). While it stands, only the one who was
// asked speaks, so a line then gives nobody else a turn, not even the person it names.
func SpeechListeners(w *World, s *Spoke) []ActorID {
	if !courtHuddle(w, s.HuddleID) {
		if afterCourtHuddle(w, s.HuddleID) {
			return fewListeners(w, s, w.courtAfter.At)
		}
		return PartyListeners(w, s)
	}
	if w.courtRoom.Question != nil || IsMagistrateActorID(s.SpeakerID) || s.AddressedID == "" || !slices.Contains(s.RecipientIDs, s.AddressedID) {
		return nil
	}
	return []ActorID{s.AddressedID}
}

// courtLine makes text one line: the prompts and the talk panel show it as one,
// and nothing said aloud may open a section of its own in a prompt.
func courtLine(text string) (string, error) {
	line := strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " ")
	line = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1 // dropped
		}
		return r
	}, line))
	if line == "" {
		return "", ErrCourtLineEmpty
	}
	if utf8.RuneCountInString(line) > CourtLineMaxRunes {
		return "", ErrCourtLineTooLong
	}
	return line, nil
}

// courtPersonNamed finds the one person a name means among ids: the whole name first,
// then a name that only one of them answers to by its first or last words ("Gideon
// Marsh" for "Constable Gideon Marsh"). ErrCourtAbsent when nobody does, and
// ErrCourtShared when several do: the court does not guess.
func courtPersonNamed(w *World, name string, ids []ActorID) (ActorID, error) {
	want := strings.ToLower(strings.TrimSpace(name))
	var whole, part []ActorID
	for _, id := range ids {
		a := w.Actors[id]
		if a == nil {
			continue
		}
		full := strings.ToLower(a.DisplayName)
		if full == want {
			whole = append(whole, id)
		} else if strings.HasPrefix(full, want+" ") || strings.HasSuffix(full, " "+want) {
			part = append(part, id)
		}
	}
	found := whole
	if len(found) == 0 {
		found = part
	}
	switch len(found) {
	case 0:
		return "", ErrCourtAbsent{Name: strings.TrimSpace(name)}
	case 1:
		return found[0], nil
	}
	shared := ErrCourtShared{Name: strings.TrimSpace(name)}
	for _, id := range found {
		shared.Among = append(shared.Among, w.Actors[id].DisplayName)
	}
	return "", shared
}

func courtRoomView(w *World, now time.Time) CourtRoomView {
	if w.courtRoom == nil {
		return CourtRoomView{}
	}
	return CourtRoomView{Sitting: true, At: w.courtRoom.At, Since: w.courtRoom.Since, People: courtPeople(w, now), Closing: !courtPresides(w, now), Floor: w.courtRoom.floorOpen()}
}

// courtPeople is everyone in the court's conversation but the Magistrate, by name. A
// player whose client has gone stays in a conversation, but is not there to hear.
func courtPeople(w *World, now time.Time) []CourtPerson {
	a := w.Actors[MagistrateActorID]
	if a == nil {
		return nil
	}
	_, ids := buildHuddlePeerSet(w, a.ID, a.CurrentHuddleID)
	var out []CourtPerson
	for _, id := range ids {
		if peer := w.Actors[id]; colocatedConversationalKind(peer, now, PCPresenceStaleAfter(w)) {
			out = append(out, courtPerson(peer))
		}
	}
	slices.SortStableFunc(out, func(x, y CourtPerson) int { return cmp.Compare(x.Name, y.Name) })
	return out
}

func courtPerson(a *Actor) CourtPerson {
	_, constable := a.Attributes[AttrConstable]
	return CourtPerson{ID: a.ID, Name: a.DisplayName, Player: a.Kind == KindPC, Constable: constable}
}
