package sim

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// court_question.go — LLM-1328. The court gives a turn. The Magistrate calls on one
// person, or asks the room, and hears what comes of it. While a question stands
// nobody else gets a turn from talk (SpeechListeners).
//
// The world owns the question (courtRoom.Question): who has the turn now, how long
// they have, and when it is over. Whoever asks is a goroutine outside the world. The
// command answers at once with a channel, on which the reply arrives later, so the
// world never waits for anybody (AskCourtAndWait does both steps).
//
// A villager's turn is an ordinary turn, with the question in its prompt. Three
// things can come of it, and they are told apart by the turn that was SHOWN the
// question (courtQuestionTurn.Attempt, set when its prompt is built):
//
//	it says something       the answer
//	it ends well, silent    a pass
//	it fails or vanishes    lost; the turn is given once more
//
// A turn that began before the question is none of these, and what is said in it is no
// answer.
//
// A player has no turns. The court waits for their words.

// The waits and the numbers here are the defaults of settings (courtPace).
const (
	// CourtVillagerWait is how long a villager has to answer. On the live village a
	// turn takes 2 seconds, and 17 at the longest (2026-12-15).
	CourtVillagerWait = 45 * time.Second
	// CourtPlayerWait is how long a player has who is called on by name.
	CourtPlayerWait = 2 * time.Minute
	// CourtRoomPlayerWait is how long a question to the room stands at the least when
	// a player is there, who has to read it and type.
	CourtRoomPlayerWait = time.Minute
	// CourtRoomWait is how long a question to the room can stand at all.
	CourtRoomWait = 4 * time.Minute
	// CourtRoomTurns is how many villagers get a turn for a question to the room, and
	// CourtRoomEnough after how many answers the court has heard enough.
	CourtRoomTurns  = 12
	CourtRoomEnough = 4

	// courtPlayerPause: a player often sends an answer in several lines. It is
	// complete when they have been quiet for this long.
	courtPlayerPause = 8 * time.Second
	// courtTurnTries is how often a turn is given before the court goes on without it.
	courtTurnTries = 2
	// maxCourtTestimonyLines bounds the record of a hearing, whoever talks.
	maxCourtTestimonyLines = 500
	// courtTestimonyShownRunes is how much of it a villager's prompt shows.
	courtTestimonyShownRunes = 8000
)

// ErrCourtAsking: the court waits for an answer already.
var ErrCourtAsking = errors.New("the court is still waiting for an answer")

// ErrCourtAsleep: the person is in the room, asleep. The court wakes nobody.
type ErrCourtAsleep struct{ Name string }

func (e ErrCourtAsleep) Error() string { return fmt.Sprintf("%s is here, asleep", e.Name) }

// ErrCourtShared: more than one person in the room answers to the name.
type ErrCourtShared struct {
	Name  string
	Among []string
}

func (e ErrCourtShared) Error() string {
	return fmt.Sprintf("%q can be %s; say the whole name", e.Name, strings.Join(e.Among, " or "))
}

// CourtOutcome is what came of one person's turn.
type CourtOutcome string

const (
	CourtAnswered CourtOutcome = "answered"
	CourtPassed   CourtOutcome = "passed" // had the turn and said nothing
	CourtSilent   CourtOutcome = "silent" // nothing came: no time left, a lost turn, or a player who is gone
	CourtLeft     CourtOutcome = "left"   // walked out, or is not in the village any more
	CourtAsleep   CourtOutcome = "asleep"
)

// CourtEndReason is why a question is over.
type CourtEndReason string

const (
	CourtEndDone      CourtEndReason = "done"      // everybody had their turn
	CourtEndEnough    CourtEndReason = "enough"    // the court has heard enough (a question to the room)
	CourtEndTime      CourtEndReason = "time"      // its time was up
	CourtEndWithdrawn CourtEndReason = "withdrawn" // the one who asked gave up
	CourtEndOver      CourtEndReason = "over"      // the court itself is over
)

// CourtAsk is a question. With To it calls on that person; without, it asks the room.
// Every number left at zero takes the setting (courtPace).
type CourtAsk struct {
	Text string
	To   string
	// Wait is how long the one who is called on has, or each villager in the room.
	Wait time.Duration
	// The rest is for a question to the room: at most so many turns, until so many
	// have answered, so long for the players, and so long in all.
	Turns      int
	Enough     int
	PlayerWait time.Duration
	RoomWait   time.Duration
	// Until cuts the question off at that moment, whatever the rest says: the court's time
	// is running out. Zero is no such limit.
	Until time.Time
	// Since is the court the question is for, by when it began. In another one it is
	// refused with ErrCourtNotSitting (InCourtSince). Zero: whichever sits now.
	Since time.Time
	// Dealings is what each person reads of their own trades with those whom the matter
	// concerns, when the turn is theirs (CourtOwnDealings). It is never changed after that.
	// Nil: the question is for no matter.
	Dealings map[ActorID][]CourtDealings
	// Floor: Text opens the floor, or goes on with it (court_floor.go). It is for those in
	// the room who have not had the floor yet, and over when one of them has said something.
	// To, Turns and Enough are not used then.
	Floor bool
}

// CourtAnswer is what came of one person's turn, with their words when they answered:
// one line from a villager, one or more from a player.
type CourtAnswer struct {
	Who     CourtPerson
	Outcome CourtOutcome
	Words   []string
}

// CourtReply is what came of a question. When one person was called on, Answers has
// exactly that person.
type CourtReply struct {
	ID      uint64 // the question's, as in CourtAsked
	Text    string
	To      *CourtPerson // nil: the room was asked
	AskedAt time.Time
	EndedAt time.Time
	End     CourtEndReason
	Answers []CourtAnswer
	// NotAsked is who was in the room and had no turn. For the floor: who still has it to
	// come, players too.
	NotAsked []CourtPerson
	// Floor: it was a question to the floor.
	Floor bool
}

// CourtAsked is the reply to AskInCourt: the question stands. Its outcome arrives on
// Reply, exactly once. The channel has room for it, so the world does not wait until
// somebody reads it.
type CourtAsked struct {
	ID      uint64
	To      *CourtPerson
	HeardBy []CourtPerson
	Reply   <-chan CourtReply
}

// CourtLine is one line of the hearing's record.
type CourtLine struct {
	// N counts the lines from the moment he came in. It never starts again, so it says
	// what is new since the last look (CourtTestimony).
	N    int
	ID   ActorID
	Name string
	Text string
	At   time.Time
	// Asked: an answer to the court's question. False for the Magistrate's own lines,
	// and for what people say without being asked.
	Asked bool
}

// CourtTestimonyView is the record from some line on, the question that stands now, and
// the last one that is over.
type CourtTestimonyView struct {
	Lines []CourtLine
	// Last is the number of the newest line, 0 when there is none.
	Last     int
	Standing *CourtStanding
	Reply    *CourtReply
}

// CourtStanding is a question that still stands.
type CourtStanding struct {
	ID   uint64
	Text string
	// Turn is who has the turn now; nil while the court waits for players, or lets an
	// answer sink in.
	Turn    *CourtPerson
	Waiting []CourtPerson // villagers whose turn comes
	Answers []CourtAnswer
}

// CourtQuestionSnapshot is the question as the person sees it who has the turn now. It
// is never changed after the publish.
type CourtQuestionSnapshot struct {
	ID     uint64
	Text   string
	ToRoom bool
	// Ruled: the ruling is given, and this is their word on it, not evidence. False on the
	// open floor, where he asks about something else.
	Ruled bool
	// Floor: they have the floor, and may bring him something of their own.
	Floor bool
	// Testimony is what was said so far, the question included: the first line, and as
	// many of the newest as fit. Gap: lines between the two are left out.
	Testimony []CourtLine
	Gap       bool
	// Dealings is their own trades with those whom the matter concerns. Empty: none.
	Dealings []CourtDealings
}

// courtTestimony is what was said in the court's conversation. A conversation keeps only
// its last lines (MaxRecentUtterancesPerHuddle), too few for somebody who is asked
// about another person's words, and for the Magistrate.
type courtTestimony struct {
	Lines []CourtLine
	Last  int
	// Turns says who was asked how long ago: each turn that shows a villager the
	// question gets the next number, and their last one stands here. Somebody who was
	// gone when their turn came is not in it.
	Turns    map[ActorID]int
	LastTurn int
}

// courtQuestion is the question that stands.
type courtQuestion struct {
	ID      uint64
	Ask     CourtAsk // with the defaults filled in
	To      *CourtPerson
	AskedAt time.Time
	// Until is when it is over whatever happens, PlayersUntil how long the players have.
	Until        time.Time
	PlayersUntil time.Time
	// Queue is the villagers who still get a turn, Turn the one who has it.
	Queue []CourtPerson
	Turn  *courtQuestionTurn
	// NextAt: the next turn waits until the room could read the last line, the question
	// itself or an answer.
	NextAt   time.Time
	Players  []*courtPlayer
	Answers  []CourtAnswer
	NotAsked []CourtPerson
	reply    chan CourtReply
}

// courtQuestionTurn is a villager's turn to answer.
type courtQuestionTurn struct {
	Who   CourtPerson
	Until time.Time
	// Attempt is the turn whose prompt shows the question; "" until one does. Lost
	// counts those that came to nothing.
	Attempt TickAttemptID
	Lost    int
}

// courtPlayer is a player whom the question is for too.
type courtPlayer struct {
	Who     CourtPerson
	Words   []string
	FirstAt time.Time
	LastAt  time.Time
}

// CourtQuestionWarrantReason is why a villager gets a turn: the court asks them.
type CourtQuestionWarrantReason struct {
	// ID is the question's. A wake that outlives its question is dropped by it.
	ID       uint64
	Question string
	ToRoom   bool
	Floor    bool
}

func (CourtQuestionWarrantReason) isWarrantReason()  {}
func (CourtQuestionWarrantReason) Kind() WarrantKind { return WarrantKindCourtQuestion }

// DedupDiscriminator is 0: a lost turn is given again for the same question.
func (CourtQuestionWarrantReason) DedupDiscriminator() uint64 { return 0 }

// AskInCourt has the Magistrate say a question aloud, and gives the turn to the person
// it is for, or to the people in the room one after the other. Replies at once with a
// CourtAsked. When it is refused, nothing is said.
func AskInCourt(ask CourtAsk, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		endCourtAtLimit(w, now)
		he := w.Actors[MagistrateActorID]
		if !courtPresides(w, now) || (!ask.Since.IsZero() && !w.courtRoom.Since.Equal(ask.Since)) {
			return nil, ErrCourtNotSitting
		}
		tendCourtRoom(w, now) // whoever has come in can be asked; a question past its time ends
		c := w.courtRoom
		if c == nil {
			return nil, ErrCourtNotSitting
		}
		if c.Ruling != nil {
			return nil, ErrCourtSpeaking
		}
		if c.Question != nil {
			return nil, ErrCourtAsking
		}
		line, err := courtLine(ask.Text)
		if err != nil {
			return nil, err
		}
		ask.Text = line
		addressed := ""
		pace := courtPace(&w.Settings)
		// Nobody answers before the question has been read (LLM-1533), so everybody's time
		// begins then.
		read := now.Add(CourtReadingTime(line))
		q := &courtQuestion{AskedAt: now, NextAt: read, reply: make(chan CourtReply, 1)}
		if ask.Floor {
			ask.To = ""
		}
		if strings.TrimSpace(ask.To) != "" {
			who, err := courtCanAsk(w, c, he, ask.To, now)
			if err != nil {
				return nil, err
			}
			q.To, addressed = &who, who.Name
			if who.Player {
				ask.Wait = courtOr(ask.Wait, pace.PlayerWait)
				q.Players = []*courtPlayer{{Who: who}}
			} else {
				ask.Wait = courtOr(ask.Wait, pace.VillagerWait)
				q.Queue = []CourtPerson{who}
			}
			q.Until = read.Add(ask.Wait)
			q.PlayersUntil = q.Until
		} else {
			ask.Wait = courtOr(ask.Wait, pace.VillagerWait)
			ask.Turns = courtOr(ask.Turns, pace.RoomTurns)
			ask.Enough = courtOr(ask.Enough, pace.RoomEnough)
			ask.PlayerWait = courtOr(ask.PlayerWait, pace.RoomPlayerWait)
			ask.RoomWait = courtOr(ask.RoomWait, pace.RoomWait)
			q.Until = read.Add(ask.RoomWait)
			q.PlayersUntil = read.Add(ask.PlayerWait)
			var had map[ActorID]struct{}
			if ask.Floor {
				if !c.Ruled {
					return nil, ErrCourtNotRuled
				}
				ask.Turns, ask.Enough = len(w.Actors), 1 // everybody, until one has spoken
				if c.Floor != nil {
					had = c.Floor.Had
				}
			}
			q.Queue, q.NotAsked, q.Players = courtAskOrder(w, c, ask.Turns, had, now)
			if c.Floor != nil && ask.Floor {
				if len(q.Queue)+len(q.Players) == 0 {
					return nil, ErrCourtFloorHeard
				}
				if len(q.Queue) > 0 {
					// A player could speak all the time since he opened it.
					q.PlayersUntil = c.Floor.Since.Add(ask.PlayerWait)
				}
			}
		}
		if !ask.Until.IsZero() {
			if ask.Until.Before(q.Until) {
				q.Until = ask.Until
			}
			if q.PlayersUntil.After(q.Until) {
				q.PlayersUntil = q.Until
			}
		}
		q.Ask = ask
		if ask.Floor && !c.floorOpen() {
			// The record begins again with the words that open the floor. With the hearing
			// still in their prompts, people would go on about a matter that is closed.
			c.Testimony, c.LastReply = courtTestimony{Last: c.Testimony.Last}, nil
		}
		res, err := SayInCourt(line, addressed, now).Fn(w)
		if err != nil {
			return nil, err
		}
		if ask.Floor {
			openCourtFloor(c, now)
			tellPlayersOfFloor(w, now)
		}
		said := res.(CourtSaid)
		w.courtQuestions++
		q.ID = w.courtQuestions
		c.Question = q
		tendCourtQuestion(w, now)
		asked := CourtAsked{ID: q.ID, HeardBy: said.HeardBy, Reply: q.reply}
		if q.To != nil {
			to := *q.To
			asked.To = &to
		}
		return asked, nil
	}}
}

// AskCourtAndWait asks and waits for the reply. It is no Command: call it from a
// goroutine outside the world, never from inside a Command.Fn, which would wait for
// itself. clock is the caller's, time.Now for most.
//
// When ctx ends first, the question is withdrawn, and what was said by then is
// returned together with the context's error.
func AskCourtAndWait(ctx context.Context, w *World, ask CourtAsk, clock func() time.Time) (CourtReply, error) {
	res, err := w.SendContext(ctx, AskInCourt(ask, clock()))
	if err != nil {
		return CourtReply{}, err
	}
	asked := res.(CourtAsked)
	select {
	case reply := <-asked.Reply:
		return reply, nil
	case <-ctx.Done():
	}
	// ctx is over, so the withdrawal needs one of its own. It hangs on the world's:
	// when the engine stops there is nobody to take the command.
	back, cancel := context.WithTimeout(w.LifecycleContext(), 5*time.Second)
	defer cancel()
	if _, err := w.SendContext(back, WithdrawCourtQuestion(asked.ID, clock())); err != nil {
		return CourtReply{}, ctx.Err()
	}
	// The question is over now, by this or by itself just before, so its reply is there.
	return <-asked.Reply, ctx.Err()
}

// WithdrawCourtQuestion ends the question with this id. One that is over already, or
// another one that stands by now, is left as it is.
func WithdrawCourtQuestion(id uint64, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if c := w.courtRoom; c != nil && c.Question != nil && c.Question.ID == id {
			endCourtQuestion(w, c, CourtEndWithdrawn, now)
		}
		return nil, nil
	}}
}

// CourtTestimony replies with a CourtTestimonyView: the lines after number since (0 for
// all), and how the questions stand. The caller keeps Last for the next look, and so
// learns what was said without being asked.
func CourtTestimony(since int, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		endCourtAtLimit(w, now)
		tendCourtRoom(w, now)
		c := w.courtRoom
		if c == nil {
			return nil, ErrCourtNotSitting
		}
		view := CourtTestimonyView{Last: c.Testimony.Last}
		for _, l := range c.Testimony.Lines {
			if l.N > since {
				view.Lines = append(view.Lines, l)
			}
		}
		if q := c.Question; q != nil {
			view.Standing = &CourtStanding{ID: q.ID, Text: q.Ask.Text, Waiting: slices.Clone(q.Queue), Answers: q.answersSoFar()}
			if q.Turn != nil {
				who := q.Turn.Who
				view.Standing.Turn = &who
			}
		}
		if c.LastReply != nil {
			last := c.LastReply.clone()
			view.Reply = &last
		}
		return view, nil
	}}
}

// ClearCourtTestimony starts the record again, for the next case of the day: nobody is
// shown what was said in the case before. Call it just before the complaint is read,
// in the first case too: the first line after it is the one that every prompt keeps.
// Refused while a question stands or a ruling is being said.
func ClearCourtTestimony(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		endCourtAtLimit(w, now)
		c := w.courtRoom
		if c == nil {
			return nil, ErrCourtNotSitting
		}
		if c.Question != nil {
			return nil, ErrCourtAsking
		}
		if c.Ruling != nil {
			return nil, ErrCourtSpeaking
		}
		c.Testimony = courtTestimony{Last: c.Testimony.Last}
		c.LastReply, c.Ruled = nil, false
		return nil, nil
	}}
}

// CourtReadingTime is how long the room needs to read a line before the next one. The
// pace is the client's speech bubble's (speech_bubble.gd: 18 characters a second, 56 ms
// each, at least 5 seconds, and some time over), so that what comes next does not arrive while
// the bubble is still on this line. The bubble cuts a line into pages that depend on the
// screen, so this follows it closely and not exactly; a line that comes early waits there.
func CourtReadingTime(line string) time.Duration {
	d := time.Duration(utf8.RuneCountInString(line))*56*time.Millisecond + 2*time.Second
	return max(d, 5*time.Second)
}

// courtOr is v, or the standard value when v is not set.
func courtOr[T int | time.Duration](v, standard T) T {
	if v <= 0 {
		return standard
	}
	return v
}

// courtCanAsk finds the person the court calls on by name.
func courtCanAsk(w *World, c *courtRoom, he *Actor, name string, now time.Time) (CourtPerson, error) {
	_, peers := buildHuddlePeerSet(w, he.ID, he.CurrentHuddleID)
	id, err := courtPersonNamed(w, name, peers)
	if err == nil {
		switch a := w.Actors[id]; courtAbsence(w, a, now) {
		case "":
			return courtPerson(a), nil
		case CourtAsleep:
			return CourtPerson{}, ErrCourtAsleep{Name: a.DisplayName}
		default:
			return CourtPerson{}, ErrCourtAbsent{Name: a.DisplayName}
		}
	}
	var absent ErrCourtAbsent
	if errors.As(err, &absent) {
		// Somebody who sleeps is in the room but in no conversation.
		var asleep []ActorID
		for sid := range w.actorsByStructure[c.At] {
			if a := w.Actors[sid]; a != nil && a.Kind != KindDecorative && actorAsleepAt(a, now) && audienceRoomScope(w, a) == 0 {
				asleep = append(asleep, sid)
			}
		}
		slices.Sort(asleep)
		if sid, serr := courtPersonNamed(w, name, asleep); serr == nil {
			return CourtPerson{}, ErrCourtAsleep{Name: w.Actors[sid].DisplayName}
		}
	}
	return CourtPerson{}, err
}

// courtAskOrder says who gets a turn for a question to the room: the villagers there,
// first those who had none in this hearing, then those whose turn is longest ago.
// Those past the number of turns come back as left. The players may speak all the time.
// Who is in had is left out.
func courtAskOrder(w *World, c *courtRoom, turns int, had map[ActorID]struct{}, now time.Time) (queue, left []CourtPerson, players []*courtPlayer) {
	for _, p := range courtPeople(w, now) {
		if _, out := had[p.ID]; out {
			continue
		}
		switch {
		case p.Player:
			players = append(players, &courtPlayer{Who: p})
		case courtAbsence(w, w.Actors[p.ID], now) == "":
			queue = append(queue, p)
		}
	}
	// Stable: people who are equal here stay in the order of their names.
	slices.SortStableFunc(queue, func(x, y CourtPerson) int {
		return cmp.Compare(c.Testimony.Turns[x.ID], c.Testimony.Turns[y.ID]) // 0: never asked
	})
	if len(queue) > turns {
		queue, left = queue[:turns:turns], queue[turns:]
	}
	return queue, left, players
}

// courtAbsence says why a cannot answer now, or "" when they can.
func courtAbsence(w *World, a *Actor, now time.Time) CourtOutcome {
	switch {
	case a == nil:
		return CourtLeft
	case actorAsleepAt(a, now):
		return CourtAsleep
	case a.MoveIntent != nil || !atCourt(w, a):
		return CourtLeft
	case a.Kind == KindPC && PCPresenceStale(a.LastPCSeenAt, now, PCPresenceStaleAfter(w)):
		return CourtSilent
	}
	return ""
}

// tendCourtQuestion moves the question that stands on: it ends a turn that is over,
// gives the next one, and ends the question. It runs on the familiar tick (with
// tendCourtRoom), and at once when somebody has spoken or a turn has ended.
// MUST be called from inside a Command.Fn.
func tendCourtQuestion(w *World, now time.Time) {
	c := w.courtRoom
	if c == nil || c.Question == nil {
		return
	}
	q := c.Question
	tendCourtTurn(w, q, now)
	for q.Turn == nil && len(q.Queue) > 0 && !q.heardEnough() && !q.playerTalks(now) && !now.Before(q.NextAt) && now.Before(q.Until) {
		who := q.Queue[0]
		q.Queue = q.Queue[1:]
		q.Turn = &courtQuestionTurn{Who: who, Until: now.Add(q.Ask.Wait)}
		tendCourtTurn(w, q, now) // wakes them, or goes on when they are gone
	}
	switch {
	case !now.Before(q.Until):
		endCourtQuestion(w, c, CourtEndTime, now)
	case q.Turn != nil || q.playerTalks(now) || (!q.playersDone(w, now) && !(q.Ask.Floor && q.heardEnough())):
		// Somebody is about to speak, has just spoken, or still reads the question: a
		// player has their time also when the villagers have said enough. Not on the open
		// floor: he answers what was said first, and a player can speak at any time.
	case q.heardEnough():
		endCourtQuestion(w, c, CourtEndEnough, now)
	case len(q.Queue) == 0:
		endCourtQuestion(w, c, CourtEndDone, now)
	}
}

// tendCourtTurn looks after the turn that a villager has: it ends it when they are
// gone or their time is up, and wakes them when no turn of theirs is on the way.
func tendCourtTurn(w *World, q *courtQuestion, now time.Time) {
	t := q.Turn
	if t == nil {
		return
	}
	a := w.Actors[t.Who.ID]
	if gone := courtAbsence(w, a, now); gone != "" {
		q.endTurn(w, gone)
		return
	}
	if t.Attempt != "" && (!a.TickInFlight || a.TickAttemptID != t.Attempt) {
		// The turn that was shown the question is over, and noteCourtTurnEnded did not
		// close it: it failed, or the engine cleared it as hung.
		t.Attempt = ""
		t.Lost++
	}
	if t.Lost >= courtTurnTries || !now.Before(t.Until) {
		q.endTurn(w, CourtSilent)
		return
	}
	if t.Attempt == "" && q.heardEnough() {
		// A player gave the last answer that was needed. Nobody new is asked now, and a
		// lost turn is not given again. Who is shown the question already may finish.
		if t.Lost > 0 {
			q.endTurn(w, CourtSilent)
			return
		}
		q.Turn = nil
		q.Queue = slices.Insert(q.Queue, 0, t.Who)
		withdrawCourtQuestionWake(a)
		return
	}
	dropOldCourtQuestion(w, a) // one for an earlier question is no wake for this one
	if a.TickInFlight || hasCourtQuestionWarrant(a.Warrants) {
		return
	}
	tryStampWarrant(w, a, WarrantMeta{
		TriggerActorID: MagistrateActorID,
		// The room and the Magistrate wait for this one turn, so it goes before the
		// limits that pace a villager's own turns.
		Force:  true,
		Reason: CourtQuestionWarrantReason{ID: q.ID, Question: q.Ask.Text, ToRoom: q.To == nil, Floor: q.Ask.Floor},
	}, now)
}

// endTurn closes the turn with no words, and takes back a wake still waiting.
func (q *courtQuestion) endTurn(w *World, outcome CourtOutcome) {
	t := q.Turn
	q.Turn = nil
	q.Answers = append(q.Answers, CourtAnswer{Who: t.Who, Outcome: outcome})
	w.courtRoom.hadFloor(q, t.Who.ID)
	withdrawCourtQuestionWake(w.Actors[t.Who.ID])
}

// endCourtQuestion closes the question and hands the reply over.
func endCourtQuestion(w *World, c *courtRoom, end CourtEndReason, now time.Time) {
	q := c.Question
	c.Question = nil
	if q.Turn != nil {
		q.endTurn(w, CourtSilent)
	}
	answers, notAsked := slices.Clone(q.Answers), slices.Concat(q.Queue, q.NotAsked)
	for _, p := range q.Players {
		if q.Ask.Floor && len(p.Words) == 0 && (end == CourtEndEnough || len(q.Queue) > 0) {
			notAsked = append(notAsked, p.Who) // the floor goes on, and they may still speak
			continue
		}
		c.hadFloor(q, p.Who.ID)
		answer := CourtAnswer{Who: p.Who, Outcome: CourtAnswered, Words: p.Words}
		if len(p.Words) == 0 {
			answer.Outcome = cmp.Or(courtAbsence(w, w.Actors[p.Who.ID], now), CourtSilent)
		}
		answers = append(answers, answer)
	}
	if q.To != nil && len(answers) == 0 {
		// Called on, and the question ended before the turn was even given.
		answers, notAsked = []CourtAnswer{{Who: *q.To, Outcome: CourtSilent}}, nil
	}
	reply := CourtReply{ID: q.ID, Text: q.Ask.Text, To: q.To, AskedAt: q.AskedAt, EndedAt: now, End: end, Answers: answers, NotAsked: notAsked, Floor: q.Ask.Floor}
	kept := reply.clone()
	c.LastReply = &kept
	log.Printf("sim/court_question: %d is over (%s): %d turn(s), %d not asked", q.ID, end, len(answers), len(notAsked))
	// There is room for one, and this is the only place that sends, once for each
	// question. So it does not wait.
	q.reply <- reply
}

// clone copies a reply with everything in it: one goes to the caller, outside the world,
// and one stays.
func (r CourtReply) clone() CourtReply {
	if r.To != nil {
		to := *r.To
		r.To = &to
	}
	r.Answers = cloneCourtAnswers(r.Answers)
	r.NotAsked = slices.Clone(r.NotAsked)
	return r
}

func cloneCourtAnswers(in []CourtAnswer) []CourtAnswer {
	out := slices.Clone(in)
	for i := range out {
		out[i].Words = slices.Clone(out[i].Words)
	}
	return out
}

// heardEnough: after so many answers to a question to the room, no villager gets a turn
// any more.
func (q *courtQuestion) heardEnough() bool {
	if q.To != nil {
		return false
	}
	n := 0
	for _, a := range q.answersSoFar() {
		if a.Outcome == CourtAnswered {
			n++
		}
	}
	return n >= q.Ask.Enough
}

// answersSoFar is a copy of the answers until now, the players' too.
func (q *courtQuestion) answersSoFar() []CourtAnswer {
	out := cloneCourtAnswers(q.Answers)
	for _, p := range q.Players {
		if len(p.Words) > 0 {
			out = append(out, CourtAnswer{Who: p.Who, Outcome: CourtAnswered, Words: slices.Clone(p.Words)})
		}
	}
	return out
}

// playerTalks: a player has just sent a line, and may send another. One who never stops
// does not hold the open floor for longer than a player has to begin.
func (q *courtQuestion) playerTalks(now time.Time) bool {
	return slices.ContainsFunc(q.Players, func(p *courtPlayer) bool {
		return len(p.Words) > 0 && now.Sub(p.LastAt) < courtPlayerPause && !(q.Ask.Floor && now.Sub(p.FirstAt) >= q.Ask.PlayerWait)
	})
}

// playersDone: each player has answered or is gone, or their time is up.
func (q *courtQuestion) playersDone(w *World, now time.Time) bool {
	if !now.Before(q.PlayersUntil) {
		return true
	}
	return !slices.ContainsFunc(q.Players, func(p *courtPlayer) bool {
		return len(p.Words) == 0 && courtAbsence(w, w.Actors[p.Who.ID], now) == ""
	})
}

// answersCourtQuestion reports whether what a says now is an answer to the question
// that stands: a player it is for, or the villager's turn that was shown it.
func answersCourtQuestion(w *World, a *Actor) bool {
	if w.courtRoom == nil || w.courtRoom.Question == nil || a == nil || !courtHuddle(w, a.CurrentHuddleID) {
		return false
	}
	q := w.courtRoom.Question
	if a.Kind == KindPC {
		return q.player(a.ID) != nil
	}
	t := q.Turn
	return t != nil && t.Who.ID == a.ID && t.Attempt != "" && a.TickInFlight && a.TickAttemptID == t.Attempt
}

func (q *courtQuestion) player(id ActorID) *courtPlayer {
	for _, p := range q.Players {
		if p.Who.ID == id {
			return p
		}
	}
	return nil
}

// noteCourtSpeech puts a line into the hearing's record, and takes it as the answer
// when it is one. Called where a line is spoken, after everybody has heard it.
func noteCourtSpeech(w *World, a *Actor, text string, now time.Time) {
	if a == nil || !courtHuddle(w, a.CurrentHuddleID) {
		return
	}
	c := w.courtRoom
	asked := answersCourtQuestion(w, a)
	c.Testimony.add(CourtLine{ID: a.ID, Name: a.DisplayName, Text: text, At: now, Asked: asked})
	if !asked {
		return
	}
	c.QuietUntil = now.Add(CourtReadingTime(text)) // before his next line
	q := c.Question
	if p := q.player(a.ID); p != nil {
		if len(p.Words) == 0 {
			p.FirstAt = now
		}
		p.Words = append(p.Words, text)
		p.LastAt = now
	} else {
		c.hadFloor(q, a.ID)
		q.Answers = append(q.Answers, CourtAnswer{Who: q.Turn.Who, Outcome: CourtAnswered, Words: []string{text}})
		q.Turn = nil
		q.NextAt = now.Add(CourtReadingTime(text))
		withdrawCourtQuestionWake(a)
	}
	tendCourtQuestion(w, now)
}

// add appends a line. The first line stays when the record is full: it is what the
// matter is.
func (h *courtTestimony) add(l CourtLine) {
	h.Last++
	l.N = h.Last
	if len(h.Lines) >= maxCourtTestimonyLines {
		h.Lines = slices.Delete(h.Lines, 1, 2)
	}
	h.Lines = append(h.Lines, l)
}

// shown is the part of the record for a prompt: the first line, and as many of the
// newest as fit in limit characters. gap says that lines between them are left out.
func (h *courtTestimony) shown(limit int) (lines []CourtLine, gap bool) {
	if len(h.Lines) == 0 {
		return nil, false
	}
	size := func(l CourtLine) int { return utf8.RuneCountInString(l.Name) + utf8.RuneCountInString(l.Text) }
	left := limit - size(h.Lines[0])
	from := len(h.Lines)
	for from > 1 {
		if left -= size(h.Lines[from-1]); left < 0 {
			break
		}
		from--
	}
	// A new list, because the record goes on after the publish.
	lines = append([]CourtLine{h.Lines[0]}, h.Lines[from:]...)
	return lines, len(lines) < len(h.Lines)
}

// courtQuestionFor is the question as a sees it when the turn is theirs, or nil.
func courtQuestionFor(w *World, a *Actor) *CourtQuestionSnapshot {
	c := w.courtRoom
	if c == nil || c.Question == nil || c.Question.Turn == nil || c.Question.Turn.Who.ID != a.ID {
		return nil
	}
	q := c.Question
	out := &CourtQuestionSnapshot{ID: q.ID, Text: q.Ask.Text, ToRoom: q.To == nil, Ruled: c.Ruled && !c.floorOpen(), Floor: q.Ask.Floor, Dealings: q.Ask.Dealings[a.ID]}
	out.Testimony, out.Gap = c.Testimony.shown(courtTestimonyShownRunes)
	return out
}

// noteCourtQuestionShown marks the turn whose prompt is being built as the one that
// was shown the question. ClaimTickScope calls it just before the snapshot for the
// prompt, so the two cannot disagree.
func noteCourtQuestionShown(w *World, a *Actor) {
	c := w.courtRoom
	if c == nil || c.Question == nil || c.Question.Turn == nil || c.Question.Turn.Who.ID != a.ID {
		return
	}
	c.Question.Turn.Attempt = a.TickAttemptID
	if c.Testimony.Turns == nil {
		c.Testimony.Turns = map[ActorID]int{}
	}
	c.Testimony.LastTurn++
	c.Testimony.Turns[a.ID] = c.Testimony.LastTurn
}

// noteCourtTurnEnded closes the turn when the one that was shown the question has ended
// with no answer. A turn that ended well is a pass, unless they set out for the door.
// One that ran out of tries wanted to speak and could not. Any other is lost, and
// tendCourtTurn gives it again. CompleteReactorTick calls it when the turn is cleared.
func noteCourtTurnEnded(w *World, a *Actor, attempt TickAttemptID, status TickTerminalStatus, now time.Time) {
	c := w.courtRoom
	if c == nil || c.Question == nil || c.Question.Turn == nil {
		return
	}
	q := c.Question
	if q.Turn.Who.ID != a.ID {
		return
	}
	if q.Turn.Attempt == attempt && courtAbsence(w, a, now) == "" {
		switch status {
		case TickStatusSuccess, TickStatusDone:
			q.endTurn(w, CourtPassed)
		case TickStatusBudgetForced:
			q.endTurn(w, CourtSilent)
		}
	}
	tendCourtQuestion(w, now)
}

// hasCourtQuestionWarrant reports whether the court's question is among these wakes.
// It brings a turn to somebody who rests, eats or works (actorCanReactNow).
func hasCourtQuestionWarrant(list []WarrantMeta) bool {
	return slices.ContainsFunc(list, func(m WarrantMeta) bool { return m.Kind() == WarrantKindCourtQuestion })
}

func withdrawCourtQuestionWake(a *Actor) {
	if a != nil {
		withdrawWakes(a, func(m WarrantMeta) bool { return m.Kind() == WarrantKindCourtQuestion })
	}
}

// dropOldCourtQuestion takes off a wake whose question is over. A turn that failed puts
// its wakes back (reopenWarrants), also after the question has ended.
func dropOldCourtQuestion(w *World, a *Actor) {
	withdrawWakes(a, func(m WarrantMeta) bool {
		r, ok := m.Reason.(CourtQuestionWarrantReason)
		if !ok {
			return false
		}
		c := w.courtRoom
		return c == nil || c.Question == nil || c.Question.ID != r.ID || c.Question.Turn == nil || c.Question.Turn.Who.ID != a.ID
	})
}
