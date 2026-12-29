package sim

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// visit_day_body.go — LLM-1550: what is in a visit_day (visit_days.go).
//
// The host puts the names into those that the traveler knows, as in all that he reads
// (guest_names.go). So his own lines have his short name: as "Josiah Thorne of Salem" the
// nightly writers would take him for another person. And the people of the host are "John
// Ellis of Beverly", or he mixes them up with his neighbors.
//
// The home trusts none of it. It keeps kinds that it knows, names by their spelling, and texts
// of one line and of the length that ours may have. What it cannot check is whether a deal was
// as the host says. The host makes all that he sees there, so it could tell him the same lie
// in a scene.

const (
	maxVisitPeople = 20 // in one day
	maxVisitFacts  = 60 // of one person in one day
	maxVisitEvents = 2000
	// MaxVisitDay is the most bytes of a day. A frame of the road holds 512 KiB. The longest
	// day of the trials had 60.
	MaxVisitDay = 300_000
	// maxVisitWords is the longest text in an event, in characters. As MaxSpeakTextChars.
	maxVisitWords = 1000
	maxVisitName  = 100 // the column display_name
)

// VisitDay is the body of a visit_day.
type VisitDay struct {
	Trip   string        `json:"trip"`
	Day    string        `json:"day"`
	Events []VisitEvent  `json:"events,omitempty"`
	People []VisitPerson `json:"people,omitempty"`
}

// VisitEvent is a line of his log: what he did, or what somebody said to him.
type VisitEvent struct {
	At      time.Time      `json:"at"`
	Kind    ActionType     `json:"kind"`
	Payload map[string]any `json:"payload,omitempty"`
	Speaker string         `json:"speaker,omitempty"`
}

// VisitPerson is somebody whom he met.
type VisitPerson struct {
	ID   ActorID `json:"id"`   // in his own village
	Name string  `json:"name"` // the same, without the village
	// Village is the id of his village when that is a third one, or "" for the one that
	// sends this.
	Village string `json:"village,omitempty"`
	// Known: they know each other by name.
	Known bool        `json:"known,omitempty"`
	Facts []VisitFact `json:"facts,omitempty"` // the oldest first
}

// VisitFact is a SalientFact.
type VisitFact struct {
	At   time.Time       `json:"at"`
	Kind InteractionKind `json:"kind"`
	Text string          `json:"text"`
}

// visitEventKinds are the kinds of which llm-memory-api makes a line for a villager
// (NarrateEvent there). The others would only take room.
var visitEventKinds = kindSet(
	ActionTypeSpoke, ActionTypePaid, ActionTypeConsumed, ActionTypeDelivered, ActionTypeWalked,
	ActionTypeTookBreak, ActionTypeSummoned, ActionTypeLabored, ActionTypeSolicitedWork, ActionTypeOfferedWork,
	ActionTypeHired, ActionTypeCollected, ActionTypeBroughtCase, ActionTypeRuled,
	ActionTypeOrderLapsed, ActionTypeBookingLapsed, ActionTypeFarmToolsWorn, ActionTypeSettled,
	ActionTypeLaborUnpaid, ActionTypeLaborLapsed, ActionTypeReadNote, ActionTypeNoticedOmen,
	ActionTypePlacedWard,
)

var visitFactKinds = kindSet(
	InteractionSpoke, InteractionHeard, InteractionPaid, InteractionPaidBy,
	InteractionPayDeclinedBy, InteractionDeclinedPay, InteractionCounteredBy,
	InteractionCountered, InteractionGave, InteractionReceivedGift, InteractionServed,
	InteractionServedBy, InteractionDelivered, InteractionReceived, InteractionWorked,
	InteractionHired, InteractionWorkedUnpaid, InteractionLeftWorkerUnpaid,
	InteractionWorkDeclinedBy, InteractionDeclinedWork, InteractionWorkFellThrough,
	InteractionKeptDeposit, InteractionForfeitedDeposit, InteractionRefundedDeposit,
	InteractionDepositRefunded,
)

func kindSet[K comparable](kinds ...K) map[K]bool {
	set := make(map[K]bool, len(kinds))
	for _, k := range kinds {
		set[k] = true
	}
	return set
}

// wordsAsSaid reports whether the text of an event is what somebody said or wrote. It stays as
// it is: "John Ellis" out of the mouth of a man of Beverly is what he said.
func wordsAsSaid(kind ActionType) bool {
	return kind == ActionTypeSpoke || kind == ActionTypeReadNote
}

// --- at the host -------------------------------------------------------------

// peopleOfTheDay is whom a guest had to do with between two times, those with whom he had most
// to do first. saved is he as the last save has him.
func (w *World) peopleOfTheDay(saved *Actor, d DayToTell) []VisitPerson {
	var out []VisitPerson
	for id, rel := range saved.Relationships {
		peer := w.anyActor(id)
		if rel == nil || peer == nil || peer.VisitorState != nil || !ActorIsDriven(peer) {
			continue
		}
		p := VisitPerson{ID: peer.ID, Name: peer.DisplayName}
		if g := peer.Guest; g != nil {
			if g.VillageID == saved.Guest.VillageID {
				continue // a neighbor of his. Their dealings here are no part of their life at home
			}
			p.ID, p.Name, p.Village = g.HomeActorID, peer.BareName(), g.VillageID
		}
		_, p.Known = saved.Acquaintances[peer.DisplayName]
		for _, f := range rel.SalientFacts {
			if f.At.Before(d.From) || !f.At.Before(d.Until) {
				continue
			}
			text, _ := d.heard(f.Text).(string)
			if f.Kind != InteractionSpoke && f.Kind != InteractionHeard {
				text = d.Names.SeenText(text)
			}
			p.Facts = append(p.Facts, VisitFact{At: f.At.UTC(), Kind: f.Kind, Text: text})
		}
		if len(p.Facts) == 0 {
			continue
		}
		p.Facts = p.Facts[max(0, len(p.Facts)-maxVisitFacts):]
		out = append(out, p)
	}
	slices.SortFunc(out, func(x, y VisitPerson) int {
		return cmp.Or(cmp.Compare(len(y.Facts), len(x.Facts)), cmp.Compare(x.ID, y.ID))
	})
	return out[:min(len(out), maxVisitPeople)]
}

// Tell makes the message out of the day and its log.
func (d DayToTell) Tell(events []SimDayEvent) VisitDay {
	out := VisitDay{Trip: d.Trip, Day: d.Day, People: d.People}
	parts := append(slices.Clone(d.Before), timeSpan{d.From, d.Until})
	for _, e := range events {
		if !visitEventKinds[e.Kind] || !slices.ContainsFunc(parts, func(s timeSpan) bool { return s.has(e.At) }) {
			continue
		}
		payload := make(map[string]any, len(e.Payload))
		for key, value := range e.Payload {
			if key == "text" && wordsAsSaid(e.Kind) {
				payload[key] = d.heard(value)
			} else {
				payload[key] = d.seen(value)
			}
		}
		out.Events = append(out.Events, VisitEvent{At: e.At.UTC(), Kind: e.Kind, Payload: payload, Speaker: d.Names.Seen(e.Speaker)})
	}
	// Too long: the beginning of the day goes. What he did last is what he is asked about.
	out.Events = out.Events[max(0, len(out.Events)-maxVisitEvents):]
	for size := out.size(); size > MaxVisitDay && len(out.Events) > 0; size = out.size() {
		out.Events = out.Events[1+len(out.Events)*(size-MaxVisitDay)/size:]
	}
	return out
}

// heard is what somebody said, as he said it. Only the traveler's own full name in it becomes
// the short one: the writers of his memories would take "Lewis Walker of Salem" for another man.
func (d DayToTell) heard(value any) any {
	words, ok := value.(string)
	if !ok || d.FullName == "" {
		return value
	}
	return strings.ReplaceAll(words, d.FullName, d.Names.Seen(d.FullName))
}

func (d VisitDay) size() int {
	b, err := json.Marshal(d)
	if err != nil {
		return 0 // it came out of the database as JSON
	}
	return len(b)
}

// seen puts the names in a value of a payload into those that the guest knows.
func (d DayToTell) seen(value any) any {
	switch v := value.(type) {
	case string:
		if as := d.Names.Seen(v); as != v {
			return as
		}
		return d.Names.SeenText(v)
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = d.seen(v[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, inner := range v {
			out[key] = d.seen(inner)
		}
		return out
	}
	return value
}

// --- at home -----------------------------------------------------------------

var errNoVisitDay = errors.New("a visit_day that cannot be read")

// ParseVisitDay reads what a host has sent. The events are not looked at yet (Log).
func ParseVisitDay(body []byte) (VisitDay, error) {
	var d VisitDay
	if len(body) > MaxVisitDay+10_000 || json.Unmarshal(body, &d) != nil {
		return VisitDay{}, errNoVisitDay
	}
	trip, err := villagename.ParseID(d.Trip)
	if err != nil {
		return VisitDay{}, errNoVisitDay
	}
	d.Trip = trip
	if at, err := time.Parse(visitDayFormat, d.Day); err != nil || at.Format(visitDayFormat) != d.Day {
		return VisitDay{}, errNoVisitDay
	}
	return d, nil
}

// Log is the day as the nightly push has it: only what can be such a log.
func (d VisitDay) Log(c VisitDayCheck) []SimDayEvent {
	start, _ := time.Parse(visitDayFormat, d.Day) // ParseVisitDay has seen it
	out := []SimDayEvent{}
	for _, e := range d.Events[:min(len(d.Events), maxVisitEvents)] {
		if !visitEventKinds[e.Kind] || e.At.Before(start) || !e.At.Before(start.AddDate(0, 0, 1)) {
			continue
		}
		speaker, ok := c.speaker(e.Speaker)
		if !ok {
			continue
		}
		payload := map[string]any{}
		for key, value := range e.Payload {
			if len(payload) < 40 && len(key) <= 40 {
				payload[key] = c.clean(value, 0)
			}
		}
		out = append(out, SimDayEvent{At: e.At, Kind: e.Kind, Payload: payload, Speaker: speaker})
	}
	// The label of a line is its time, and the writers read them in their order.
	slices.SortStableFunc(out, func(x, y SimDayEvent) int { return x.At.Compare(y.At) })
	return out
}

// speaker checks who said or did something. The files about people are found by this name, so
// nobody there can have the name of a neighbor of his.
func (c VisitDayCheck) speaker(name string) (string, bool) {
	if name == "" || strings.EqualFold(name, c.Name) {
		return c.Name, true
	}
	if utf8.RuneCountInString(name) > maxVisitName || strings.TrimSpace(name) != name {
		return "", false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !strings.ContainsRune(" '’.-", r) {
			return "", false
		}
	}
	return c.notOurs(name), true
}

// notOurs gives a name that one of our own people has the village where he was.
func (c VisitDayCheck) notOurs(name string) string {
	if c.OurNames[strings.ToLower(name)] && !strings.EqualFold(name, c.Name) {
		return guestName(name, c.Village)
	}
	return name
}

// clean returns a value of a payload as it may be: a number, a yes or no, a text of one line,
// or a list or an object of these.
func (c VisitDayCheck) clean(value any, depth int) any {
	switch v := value.(type) {
	case string:
		return c.notOurs(oneLine(v, maxVisitWords))
	case float64, bool:
		return v
	case []any:
		if depth >= 2 {
			return nil
		}
		out := make([]any, 0, min(len(v), 40))
		for _, inner := range v[:min(len(v), 40)] {
			out = append(out, c.clean(inner, depth+1))
		}
		return out
	case map[string]any:
		if depth >= 2 {
			return nil
		}
		out := map[string]any{}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if len(out) < 40 && len(key) <= 40 {
				out[key] = c.clean(v[key], depth+1)
			}
		}
		return out
	}
	return nil
}

// oneLine is a text on one line, with at most so many characters.
func oneLine(s string, most int) string {
	s, _ = SanitizeText(s, 4*most) // it counts bytes
	return capRunesMarked(strings.TrimSpace(s), most)
}

// facts is what the home takes of the facts of a day.
func (p VisitPerson) facts(start time.Time) []SalientFact {
	var out []SalientFact
	for _, f := range p.Facts[max(0, len(p.Facts)-maxVisitFacts):] {
		text := oneLine(f.Text, MaxSalientFactTextLen)
		if !visitFactKinds[f.Kind] || text == "" || f.At.Before(start) || !f.At.Before(start.AddDate(0, 0, 1)) {
			continue
		}
		out = append(out, NewSalientFact(f.At.UTC(), f.Kind, text))
	}
	slices.SortStableFunc(out, func(x, y SalientFact) int { return x.At.Compare(y.At) })
	return out
}
