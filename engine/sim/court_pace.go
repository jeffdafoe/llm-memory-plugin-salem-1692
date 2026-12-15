package sim

import (
	"time"
)

// court_pace.go — LLM-1327, how long things take while the court sits. All of it is
// settings, so that an operator can change the pace of a court day without a deploy.

const (
	// DefaultCourtLateWait is how long the Magistrate waits, once he has come in, for
	// people who are on their way.
	DefaultCourtLateWait = 5 * time.Minute
	// DefaultCourtRulingLead is how long before the end of a matter he is told to come
	// to his ruling.
	DefaultCourtRulingLead = 10 * time.Minute
	// DefaultCourtAfterRuling is how long he has after a ruling, to hear those it
	// concerns and to close the court.
	DefaultCourtAfterRuling = 5 * time.Minute
	// DefaultCourtLinger is how long, at the most, nobody is called back to work after he
	// has left.
	DefaultCourtLinger = 10 * time.Minute
	// DefaultCourtQuiet is how long nobody has spoken there when the talk after the court
	// counts as over, and people are let go before that time is up (court_after.go). In the
	// first live court the longest silence between two lines was 16 seconds.
	DefaultCourtQuiet = time.Minute
	// DefaultCourtRounds is how many answers of his model one matter may take in the
	// room. Each one sends the whole hearing again, so this bounds what it can cost.
	DefaultCourtRounds = 60
	// maxCourtRounds: memory-api gives him back at most 500 rows of a hearing, and one
	// answer with its tool calls is two rows or more.
	maxCourtRounds = 120
)

// CourtPace is the court's settings as they are used: a zero is the default, and a value
// that makes no sense is put right.
type CourtPace struct {
	LateWait    time.Duration
	RulingLead  time.Duration
	AfterRuling time.Duration
	Linger      time.Duration
	Quiet       time.Duration
	Rounds      int

	// How long the court waits for answers (court_question.go).
	VillagerWait   time.Duration
	PlayerWait     time.Duration
	RoomPlayerWait time.Duration
	RoomWait       time.Duration
	RoomTurns      int
	RoomEnough     int

	// The open floor after the last ruling (court_floor.go): whether he may open it, how
	// long it lasts, how many answers of his model it may take, and how many cases he may
	// open.
	Floor       bool
	FloorTime   time.Duration
	FloorRounds int
	FloorCases  int
}

func courtPace(s *WorldSettings) CourtPace {
	span := func(v, standard, most time.Duration) time.Duration {
		return min(courtOr(v, standard), most)
	}
	return CourtPace{
		LateWait:       span(s.CourtLateWait, DefaultCourtLateWait, 30*time.Minute),
		RulingLead:     span(s.CourtRulingLead, DefaultCourtRulingLead, maxCourtSpan),
		AfterRuling:    span(s.CourtAfterRuling, DefaultCourtAfterRuling, 30*time.Minute),
		Linger:         span(s.CourtLinger, DefaultCourtLinger, time.Hour),
		Quiet:          span(s.CourtQuiet, DefaultCourtQuiet, 10*time.Minute),
		Rounds:         min(courtOr(s.CourtRounds, DefaultCourtRounds), maxCourtRounds),
		VillagerWait:   span(s.CourtVillagerWait, CourtVillagerWait, 3*time.Minute),
		PlayerWait:     span(s.CourtPlayerWait, CourtPlayerWait, 5*time.Minute),
		RoomPlayerWait: span(s.CourtRoomPlayerWait, CourtRoomPlayerWait, 5*time.Minute),
		RoomWait:       span(s.CourtRoomWait, CourtRoomWait, 10*time.Minute),
		RoomTurns:      courtOr(s.CourtRoomTurns, CourtRoomTurns),
		RoomEnough:     courtOr(s.CourtRoomEnough, CourtRoomEnough),
		Floor:          s.CourtFloor,
		FloorTime:      span(s.CourtFloorTime, DefaultCourtFloorTime, maxCourtSpan),
		FloorRounds:    min(courtOr(s.CourtFloorRounds, DefaultCourtFloorRounds), maxCourtFloorRounds),
		FloorCases:     min(courtOr(s.CourtFloorCases, DefaultCourtFloorCases), maxCourtFloorCases),
	}
}

// courtPresides reports whether the Magistrate can still speak to the room: he is there,
// his time is not up, and he has not said his last words.
func courtPresides(w *World, now time.Time) bool {
	c := w.courtRoom
	return c != nil && w.Actors[MagistrateActorID] != nil && !c.Closing && (c.Until.IsZero() || now.Before(c.Until))
}

// CourtFreeAt replies with the time.Time at which the Magistrate can say his next line:
// now, or when the room has had time to read the last one. Ask again when that moment
// has come, because a long ruling goes on in parts. With nobody presiding it is now:
// there is nothing to wait for.
func CourtFreeAt(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		endCourtAtLimit(w, now)
		c := w.courtRoom
		if !courtPresides(w, now) && (c == nil || c.Ruling == nil) {
			return now, nil
		}
		free := now
		if c.Ruling != nil {
			free = now.Add(time.Second) // the next part is said on the world's tick
		}
		if c.QuietUntil.After(free) {
			free = c.QuietUntil
		}
		return free, nil
	}}
}
