package sim

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"time"
)

// guest_door.go — LLM-1552: how the browser of a player from another village gets in.
//
// His home makes a door code and tells us its hash over the road (journey_door). He comes with
// the code itself, and gets a session of this village for it. The code is good once, for
// DoorTime, and only here, because no other village has its hash.
//
// The session belongs to his row: Actor.GuestSession is its hash, saved with him. So it is good
// exactly as long as the row says that he is here on this journey, and nothing else has to end
// it. There is one for each guest. A new code ends the one before it, and so does a new
// session: he can always throw out whoever has got hold of one.
//
// Nothing here has the secrets themselves, only their hashes. So neither the database, nor the
// log, nor the coordinator, which carries the hash, opens the door.

// DoorTime is how long a door code is good for, from when we heard of it.
const DoorTime = 5 * time.Minute

// ErrDoorShut is the one answer to a code that is wrong, used or too old. Whoever tries codes
// learns nothing from it.
var ErrDoorShut = errors.New("this door code is not good any more. Get a new one in your own village")

// A door that is shut stays in the list for a while: journey_door is said again until it is
// answered, and a late copy may not open it a second time.
type door struct {
	trip tripKey
	at   time.Time
	shut bool // used, or there is a newer one
}

const (
	doorRemembered = 3 * DoorTime
	// maxDoors is how many codes one guest can have in that time. His village is not trusted.
	maxDoors = 50
)

// secretShape is what NewSecret makes, and hashShape what SecretHash does.
var (
	secretShape = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	hashShape   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// NewSecret is a door code or a session: 256 random bits, in letters that an address and a
// cookie can have.
func NewSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // it never fails: Go ends the program first
	return base64.RawURLEncoding.EncodeToString(b)
}

// IsSecret reports whether a text can be from NewSecret.
func IsSecret(text string) bool { return secretShape.MatchString(text) }

// SecretHash is what is kept and sent of a secret. A secret has 256 random bits, so nobody can
// try them all, and the hash needs no salt.
func SecretHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// hearDoor opens the door for the code of a guest who is here.
func (w *World) hearDoor(a *Actor, key tripKey, b JourneyBody, now time.Time, step *JourneyStep) {
	if !a.GuestIsPlayer() || a.isAway(AwayLeft) || !hashShape.MatchString(b.Door) {
		return
	}
	j := &w.journeys
	if d, known := j.doors[b.Door]; !known {
		var his []string
		for hash, d := range j.doors {
			if d.trip == key {
				his = append(his, hash)
			}
		}
		if len(his) >= maxDoors {
			return
		}
		for _, hash := range his {
			d := j.doors[hash]
			d.shut = true
			j.doors[hash] = d
		}
		j.doors[b.Door] = door{trip: key, at: now}
	} else if d.shut || d.trip != key || longestSince(d.at, now) >= DoorTime {
		return
	}
	// Known already and open: the answer was lost. The time still counts from the first word.
	step.say(key.village, journeyDoorOpen, JourneyBody{Trip: key.trip, Door: b.Door})
}

// EnterByDoor takes a door code and gives its guest a session. Both are hashes. Of two who come
// with one code, the second finds no door.
//
// Save before the entry is answered: another session of his has ended with it, and after a
// crash the engine knows only what the last save has. The same holds for EndGuestSession.
func EnterByDoor(code, session string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		j := w.journeysNow(now)
		d, ok := j.doors[code]
		if !ok || d.shut || longestSince(d.at, now) >= DoorTime {
			return nil, ErrDoorShut
		}
		d.shut = true
		j.doors[code] = d
		a := w.guestOn(d.trip)
		if !a.GuestIsPlayer() || a.isAway(AwayLeft) {
			return nil, ErrDoorShut
		}
		a.GuestSession = session
		j.save = true
		return a.LoginUsername, nil
	}}
}

// EndGuestSession is the logout of a guest. He stays in the village, as a player does. It
// returns whose session it was, or "".
func EndGuestSession(session string) Command {
	return Command{Fn: func(w *World) (any, error) {
		for _, a := range w.sortedGuests() {
			if session != "" && a.GuestSession == session {
				a.GuestSession = ""
				w.journeys.save = true
				return a.ID, nil
			}
		}
		return ActorID(""), nil
	}}
}

// UndoEndGuestSession is for a logout that could not be saved: he is still logged in, and can
// try again. Not when he has come in anew or has gone meanwhile.
func UndoEndGuestSession(id ActorID, session string) Command {
	return Command{Fn: func(w *World) (any, error) {
		if a := w.anyActor(id); a.GuestIsPlayer() && a.GuestSession == "" && !a.isAway(AwayLeft) {
			a.GuestSession = session
		}
		return nil, nil
	}}
}

// openDoors is the codes that nobody has used. EnterByDoor looks at the time.
func (w *World) openDoors() map[string]bool {
	var out map[string]bool
	for hash, d := range w.journeys.doors {
		if !d.shut {
			if out == nil {
				out = map[string]bool{}
			}
			out[hash] = true
		}
	}
	return out
}

// GuestSession is what the snapshot has of a session, by its hash.
type GuestSession struct {
	Login string
	Guest *GuestMark
	// Held: he is not in the village now, because his home does not say that he may be.
	Held  bool
	Since time.Time // Held since then
}

// guestSessions is every session that is good now.
func (w *World) guestSessions() map[string]GuestSession {
	var out map[string]GuestSession
	add := func(a *Actor) {
		if a == nil || a.GuestSession == "" || !a.GuestIsPlayer() || a.isAway(AwayLeft) {
			return
		}
		s := GuestSession{Login: a.LoginUsername, Guest: a.Guest, Held: a.isAway(AwayHeld)}
		if s.Held {
			s.Since = a.Away.Since
		}
		if out == nil {
			out = map[string]GuestSession{}
		}
		out[a.GuestSession] = s
	}
	for _, a := range w.Actors {
		add(a)
	}
	for _, a := range w.AwayActors {
		add(a)
	}
	return out
}
