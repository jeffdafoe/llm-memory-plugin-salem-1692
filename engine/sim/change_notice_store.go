package sim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"slices"
	"time"
)

// change_notice_store.go — LLM-1373. The stored form of the notice inbox. Every
// checkpoint writes all pending notices in its one transaction, so a crash undoes a
// change and the notice of it together. The start reads them back.
//
// One bad notice must never stop a start or a checkpoint. What cannot be read or
// written is left out, with a log line that names the villager and the kind.

// StoredNotice is one row of change_notice: a pending notice, or an actor's "more
// happened" marker (noticeKindOverflow). The NoticeID is not stored: an id is only good
// for the turns of one run. The rows of one actor are in the order of his inbox.
type StoredNotice struct {
	ActorID    ActorID
	Kind       NoticeKind
	OccurredAt time.Time
	Asleep     bool
	Data       string // JSON
}

// noticeKindOverflow marks the row that holds a NoticeOverflow. No payload has it.
const noticeKindOverflow NoticeKind = "more_happened"

// storedOverflow is the data of that row. The time is in OccurredAt.
type storedOverflow struct {
	Dropped int `json:"dropped"`
}

// StoreNotices lists every pending notice of the actors for the checkpoint. It only
// reads, and the checkpoint calls it on its own copy of the world.
func StoreNotices(actors map[ActorID]*Actor) []StoredNotice {
	var out []StoredNotice
	add := func(a *Actor, kind NoticeKind, at time.Time, asleep bool, data any) {
		raw, err := json.Marshal(data)
		if err == nil && (at.Year() < 1 || at.Year() > 9999) {
			// Postgres takes fewer years than Go, and refuses the whole checkpoint for one
			// that it cannot take. These are the years that the data's own times may have.
			err = fmt.Errorf("the time %v is out of range", at)
		}
		if err != nil {
			log.Printf("sim/notice: cannot save a notice of %s (%s), kind %q: %v", a.DisplayName, a.ID, kind, err)
			return
		}
		out = append(out, StoredNotice{ActorID: a.ID, Kind: kind, OccurredAt: at, Asleep: asleep, Data: string(raw)})
	}
	for _, a := range actors {
		if a == nil {
			continue
		}
		if o := a.NoticeOverflow; o.ID != 0 {
			add(a, noticeKindOverflow, o.At, false, storedOverflow{Dropped: o.Dropped})
		}
		for _, n := range a.Notices {
			add(a, n.Kind(), n.OccurredAt, n.Asleep, n.Data)
		}
	}
	return out
}

// readNotice turns stored data back into the payload of its kind.
//
// Every field that the kind always writes must be there: a missing sum would be read as
// 0, and the villager would be told something false. A field with `omitempty` may be
// missing. A field that is added to a kind later needs it, or the rows of the engine
// before it are dropped.
func readNotice(kind NoticeKind, data string) (NoticeData, error) {
	i := slices.IndexFunc(noticeKinds, func(k NoticeData) bool { return k.Kind() == kind })
	if i < 0 {
		return nil, errors.New("unknown kind")
	}
	empty, err := json.Marshal(noticeKinds[i])
	if err != nil {
		return nil, err
	}
	var always, got map[string]json.RawMessage
	if err := json.Unmarshal(empty, &always); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		return nil, err
	}
	for field := range always {
		if v, ok := got[field]; !ok || string(v) == "null" {
			return nil, fmt.Errorf("no value for %q", field)
		}
	}
	// reflect.New makes a pointer to an empty payload of this kind, which Unmarshal can
	// fill. Elem is the plain value behind it, the form that the inbox holds.
	p := reflect.New(reflect.TypeOf(noticeKinds[i]))
	if err := json.Unmarshal([]byte(data), p.Interface()); err != nil {
		return nil, err
	}
	out := p.Elem().Interface().(NoticeData)
	if !DeliverableNotice(out) {
		return nil, errors.New("it says nothing")
	}
	return out, nil
}

// rehydrateNoticesOnLoad puts the saved notices back into the inboxes, with new ids. It
// must run after the travelers are back and before any step of the start that can record
// a notice, so that an older notice stays in front of a newer one. Only a table that
// cannot be read stops the start. A repo without the tier (tests) has no saved notices.
//
// It asks for no turn: resetReactorStateOnLoad would clear it. askNoticeTurnsOnLoad does
// that at the end.
func (w *World) rehydrateNoticesOnLoad(ctx context.Context) error {
	if w.repo.ChangeNotices == nil {
		return nil
	}
	stored, err := w.repo.ChangeNotices.LoadAll(ctx)
	if err != nil {
		return err
	}
	for _, s := range stored {
		a := w.anyActor(s.ActorID) // somebody who is away reads his when he is back
		if a == nil || !isAgentNPC(a) {
			// A traveler whose stay ended while the engine was down, for example.
			log.Printf("sim/notice: dropping a saved notice, kind %q: nobody here to tell (%s)", s.Kind, s.ActorID)
			continue
		}
		if s.Kind == noticeKindOverflow {
			var o storedOverflow
			if err := json.Unmarshal([]byte(s.Data), &o); err != nil || o.Dropped <= 0 {
				log.Printf("sim/notice: dropping a saved notice of %s (%s), kind %q: cannot read %q", a.DisplayName, a.ID, s.Kind, s.Data)
				continue
			}
			a.NoticeOverflow = NoticeOverflow{ID: w.nextNoticeSeq(), Dropped: o.Dropped, At: s.OccurredAt}
			continue
		}
		data, err := readNotice(s.Kind, s.Data)
		if err != nil {
			log.Printf("sim/notice: dropping a saved notice of %s (%s), kind %q: %v", a.DisplayName, a.ID, s.Kind, err)
			continue
		}
		if c, ok := data.(LaborUnpaidChange); ok {
			data = c.inWords(w.ItemKinds)
		}
		a.Notices = append(a.Notices, ChangeNotice{ID: w.nextNoticeSeq(), OccurredAt: s.OccurredAt, Asleep: s.Asleep, Data: data})
	}
	return nil
}

// askNoticeTurnsOnLoad asks for a turn for everyone awake who still has something to be
// told, and drops what became too old while the engine was down. The last step of the
// start that touches the inboxes.
func (w *World) askNoticeTurnsOnLoad(now time.Time) {
	for _, a := range w.Actors {
		requestNoticeTurn(w, a, now)
	}
}
