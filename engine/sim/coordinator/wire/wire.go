// Package wire is what a village and the coordinator say to each other (LLM-1543). Both
// programs use it, and it has no logic of either.
//
// A village opens one WebSocket to the coordinator. Its key, its id and a Report about
// itself are in the headers of that request, and the coordinator refuses it there, with an
// HTTP status and a Refusal. After that both sides send JSON text frames: a village Send,
// and Reported when its report changes; the coordinator Roads, Message and Refused. The
// coordinator can also ask a village something: a Question, and an Answer to it (LLM-1604).
// And they agree about which roads there are: Villages and Wishes (wishes.go). How a village
// asks to join is in join.go, how it leaves in leave.go, and what the coordinator's own village
// hears of the requests in own.go.
//
// What the relay promises: a frame that it took is delivered at most once, to the village
// it was for, with the true sender. Frames from one connection to another keep their
// order. It does not promise that a frame arrives, and it does not say so: whoever needs
// an answer asks again, and must then expect that the first frame arrived too.
package wire

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"time"
)

// Protocol is the version that both sides must have.
const Protocol = "1"

// The headers of the request, next to "Authorization: Bearer <key>".
const (
	HeaderVillageID = "X-Village-Id"
	HeaderReport    = "X-Village-Report" // a Report as JSON
	HeaderProtocol  = "X-Village-Protocol"
)

const (
	// MaxFrame is the most bytes of a frame that a village sends. The largest thing that
	// will go through here is a scene for a model call (LLM-1549), below 200 KiB today.
	MaxFrame = 512 << 10
	// MaxDelivered is the most bytes of a frame that a village gets: the same body in the
	// coordinator's envelope.
	MaxDelivered = MaxFrame + 1<<10
)

// How much a village may send. The coordinator reads a village that sends more only as fast
// as this. The engine keeps to it by itself: or its answers to pings would wait behind all
// that is on its way, and it could lose its connection.
const (
	// Rate is the bytes for each second, and Burst how many at once after it was quiet.
	Rate  = 256 << 10
	Burst = 2 << 20
	// MinCost is what a small frame counts, so there is a limit for the number too.
	MinCost = 4 << 10
)

// Allowance is how much a village may send now. The zero value is a full one.
type Allowance struct {
	debt float64 // bytes that were sent and are not made good yet
	last time.Time
}

// Spend takes a frame of n bytes, and returns how long to wait before the next one.
func (a *Allowance) Spend(n, rate, burst int, now time.Time) time.Duration {
	a.debt = max(0, a.debt-now.Sub(a.last).Seconds()*float64(rate)) + float64(n)
	a.last = now
	return time.Duration(max(0, a.debt-float64(burst)) / float64(rate) * float64(time.Second))
}

// Why the coordinator refuses a connection.
const (
	WrongKey    = "wrong_key"   // none, an unknown or a revoked one: it does not say which
	Version     = "version"     // it does not speak this Protocol
	BadRequest  = "bad_request" // the id is not a UUID, or the report not JSON
	AnotherID   = "another_id"  // the invitation belongs to another id, or the id to another invitation
	InUse       = "in_use"      // this village has a connection that answers
	Unavailable = "unavailable" // not now
)

// Why a village is not sane. The coordinator refuses its connection then, and when it is
// connected already, all its roads are impassable until it is sane again. The checks are
// one list in the coordinator (sanity.go).
const (
	NameTaken    = "name_taken"    // another village has this name, or one that looks like it
	AnotherName  = "another_name"  // not the name of the invitation
	CannotSave   = "cannot_save"   // no save since its start, or the last ones failed
	WorldStopped = "world_stopped" // its world does not run
	Restored     = "restored"      // it went back in time, and somebody could be in two villages
	MakesCoins   = "makes_coins"   // far more coins came out of it than went in, as its neighbors say
)

// Report is what a village says about itself: facts, which the coordinator judges. So a
// check can change without a new engine. A village can lie here; this is against accidents.
//
// A new check may need a new field. An older engine does not send it, so it is a pointer,
// and nil means that the village did not say. An older coordinator ignores a field that it
// does not know.
type Report struct {
	Name string `json:"name"`
	// Saved: a save has succeeded since the engine started. FailedSaves is how many have
	// failed since the last good one.
	Saved       *bool `json:"saved,omitempty"`
	FailedSaves *int  `json:"failed_saves,omitempty"`
	// WorldTimeouts is how many questions in a row the world has not answered in time, and
	// StoppedTickers how many of its clocks stand still.
	WorldTimeouts  *int `json:"world_timeouts,omitempty"`
	StoppedTickers *int `json:"stopped_tickers,omitempty"`
	// Run is a random value of this start of the engine. LoadedSave is the number of the save
	// that it began with, and Save that of the last one that is in its database. Each save
	// has a higher number than the one before it, so a village that begins with a lower one
	// than it had was restored from a backup (LLM-1546).
	Run        string `json:"run,omitempty"`
	LoadedSave *int64 `json:"loaded_save,omitempty"`
	Save       *int64 `json:"save,omitempty"`
}

// RestoreWait is how long the roads of a restored village stay shut after it was last
// connected. By then every guest that it had sent out is out of the other village, because
// the lease that it gave him is over.
const RestoreWait = 15 * time.Minute

// ReportCost is what a new report counts in the allowance. Each one can shut or open roads,
// which other villages must work on, so there is about one each second at most.
const ReportCost = Rate

// Refusal is the body of a refused request.
type Refusal struct {
	Refused string `json:"refused"`
	Message string `json:"message"`
	// Code is for Waiting: the two owners compare it (join.go).
	Code string `json:"code,omitempty"`
}

// The types of the frames.
const (
	TypeSend     = "send"
	TypeReported = "report"
	TypeRoads    = "roads"
	TypeMessage  = "message"
	TypeRefused  = "refused"
	TypeQuestion = "question"
	TypeAnswer   = "answer"
)

// Send is a message on its way to the coordinator. There is no field for the sender: the
// coordinator knows who is connected.
type Send struct {
	Type string `json:"type"`
	To   string `json:"to"`
	// Session is the one of the road, from the last Roads.
	Session string          `json:"session"`
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Body    json.RawMessage `json:"body"`
}

// Reported is a new report of a connected village.
type Reported struct {
	Type   string `json:"type"`
	Report Report `json:"report"`
}

// Road leads to one other village.
type Road struct {
	// VillageID is "" for a village that never connected.
	VillageID string `json:"id"`
	Name      string `json:"name"`
	// Address is where the players of that village play, like https://village.example.com.
	Address string `json:"address"`
	Open    bool   `json:"open"`
	// Session is a new random value each time the road opens, the same one at both ends,
	// and "" while it is impassable. Another session means that messages may have been
	// lost, also when nobody saw the road closed in between.
	Session string `json:"session"`
}

// Roads is the whole list, never a change of it. It comes first on each connection, and
// before any message of a new session.
type Roads struct {
	Type  string `json:"type"`
	Roads []Road `json:"roads"`
	// Insane says why all roads of this village are impassable, or is nil if it is sane.
	Insane *Refusal `json:"insane,omitempty"`
}

// Message is a message that the coordinator delivers. From is the village that it came
// from. The coordinator has not looked at the body, and a village must not trust it.
type Message struct {
	Type    string          `json:"type"`
	From    string          `json:"from"`
	Session string          `json:"session"`
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Body    json.RawMessage `json:"body"`
}

// Why the coordinator did not take a message.
const (
	// Impassable: no open road to this village in this session. It says the same for a
	// village that does not exist.
	Impassable = "impassable"
	// Busy: too much is waiting for the receiver already.
	Busy = "busy"
)

// Refused says that a message was not taken.
type Refused struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	To     string `json:"to"`
	Reason string `json:"reason"`
}

// Question asks a village something. A question only reads: nothing in the village may
// change because of it. An engine from before LLM-1604 does not know this type of frame and
// ignores it, so no answer is not a fault.
type Question struct {
	Type     string `json:"type"`
	ID       string `json:"id"`
	Question string `json:"question"` // one of the names below, or AskMap (maps.go)
	// Have is the version that the coordinator has of what it asks for, or "". For AskTravelers
	// it is the Next of the last piece. An older engine ignores it.
	Have string `json:"have,omitempty"`
}

// AskTravelers is the question who is traveling. The answer is Travelers, in as many pieces as
// there must be, all of one moment.
const AskTravelers = "travelers"

// Answer is the answer to the Question with this ID, or the Problem why there is none.
type Answer struct {
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Problem string          `json:"problem,omitempty"`
	Answer  json.RawMessage `json:"answer,omitempty"`
}

// Why a village has no answer.
const (
	UnknownQuestion = "unknown_question" // it is an older engine
	NotAnswered     = "failed"           // it could not make the answer
	AnswerTooBig    = "too_big"          // it has more than MaxFrame bytes
)

// Travelers is who of a village is on a journey, and who is visiting it.
type Travelers struct {
	Away   []Traveler `json:"away"`   // its own people who are away
	Guests []Traveler `json:"guests"` // people of other villages who are here
	// Refused is how many journeys of its own people the other village refused, and Overdue
	// how many ended without a word from it. Both since the engine started.
	Refused int `json:"refused,omitempty"`
	Overdue int `json:"overdue,omitempty"`
	// Ended is the journeys of its own people that ended in the last minutes. It is not
	// complete: a restart of the engine forgets them.
	Ended []Ended `json:"ended,omitempty"`
	// Next is not "" when there is another piece. Whoever wants it asks with this as Have.
	Next string `json:"next,omitempty"`
}

// Purse is coins and goods by kind. The kinds are words of that village and can be anything.
type Purse struct {
	Coins int            `json:"coins"`
	Goods map[string]int `json:"goods,omitempty"`
}

// Ended is a journey that is over, as the home of the traveler tells it.
type Ended struct {
	Trip    string `json:"trip"`
	Village string `json:"village"`
	How     string `json:"how"` // back, refused or silent (no word came from there any more)
	Took    *Purse `json:"took,omitempty"`
	Brought *Purse `json:"brought,omitempty"`
}

// Traveler is one person on a journey. Both villages tell of him with the same Trip, Person
// and Name.
type Traveler struct {
	Trip   string `json:"trip,omitempty"` // the id of the journey, "" if the village has none
	Person string `json:"person"`         // his id at home
	Name   string `json:"name"`           // as at home, without his village
	Player bool   `json:"player"`         // or a villager
	// Village is the id of the other village: where he goes, or where a guest is from. ""
	// if the village does not say.
	Village string    `json:"village,omitempty"`
	Since   time.Time `json:"since,omitzero"` // zero if the village does not say
	// Held: this guest is held still, because his home has not said lately that he may be
	// there (LLM-1546).
	Held bool `json:"held,omitempty"`
	// Took is what he had when he left, which only his home tells. Has is what he has now: the
	// host knows it, and his home says what it has heard last. nil if the village does not say.
	Took *Purse `json:"took,omitempty"`
	Has  *Purse `json:"has,omitempty"`
}

// Encode is json.Marshal without its HTML escaping. That writes six bytes for each <, >
// and &, so a body of the allowed size could grow over the size that the receiver takes,
// and would cost the receiver its connection.
func Encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

var keyShape = regexp.MustCompile(`^[0-9a-f]{64}$`)

// NewKey is a new key: 32 random bytes as text.
func NewKey() string { return Random(32) }

// Random is n random bytes as hexadecimal text. crypto/rand never fails: it ends the
// program if the system has no random numbers.
func Random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// HashKey is what the coordinator stores of a key. One round of SHA-256 is enough,
// because nobody can guess 32 random bytes. The error does not repeat the key.
func HashKey(key string) ([]byte, error) {
	if !keyShape.MatchString(key) {
		return nil, fmt.Errorf("a key has 64 characters of 0-9 and a-f")
	}
	sum := sha256.Sum256([]byte(key))
	return sum[:], nil
}
