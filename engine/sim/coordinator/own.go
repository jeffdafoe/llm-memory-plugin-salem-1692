package coordinator

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// own.go — the village on the coordinator's own server (VillageRow.Own) hears who asks to join,
// and its admins decide in the game (LLM-1638). Whoever is an admin there can let villages in, so
// only a command on the server says which village it is (Store.SetOwn).
//
// Nothing of it is stored: the list is made from the requests in memory, and goes out again on
// each connection.

// owning is what one connection has of the requests.
type owning struct {
	newRequests bool           // the list must be looked at again
	requests    *wire.Requests // the one that was written last; nil: never one
	requestPace pace
	decided     []wire.Decided // answers that are not written yet
}

// pace lets something go out to one village only once in a while.
type pace struct {
	last  time.Time
	later bool // a timer wakes the writer
}

// mayGo reports whether the pace allows one more now. If not, it wakes the writer when it does.
// It needs the hub's lock.
func (h *hub) mayGo(l *link, p *pace, every time.Duration) bool {
	wait := every - time.Since(p.last)
	if wait <= 0 {
		return true
	}
	if !p.later {
		p.later = true
		time.AfterFunc(wait, func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			p.later = false
			l.poke()
		})
	}
	return false
}

// tellOwn has the list of the requests written to our own village if it has another one, and to
// one that was our own until now. Whatever changes a request calls it, with the hub's lock.
func (h *hub) tellOwn() {
	for _, v := range h.villages {
		if v.link != nil && (v.Own || v.link.requests != nil) {
			v.link.newRequests = true
			v.link.poke()
		}
	}
}

// requestsFor is the list for a village if it must be written now, or nil.
func (h *hub) requestsFor(l *link) *wire.Requests {
	// That it is not our own any more goes out at once.
	if !l.newRequests || l.village.Own && !h.mayGo(l, &l.requestPace, h.limits.ownRequests) {
		return nil
	}
	l.newRequests, l.requestPace.last = false, time.Now() // to look costs something too
	list := &wire.Requests{Type: wire.TypeRequests}       // null: it is not our own any more
	if l.village.Own {
		list.Requests = []wire.Request{}
		for _, r := range h.readyRequests() {
			if len(list.Requests) == wire.MaxRequests {
				break // the command and the dashboard have them all
			}
			// Not when it asked last: that is another time every half minute.
			list.Requests = append(list.Requests, wire.Request{Code: r.code, Name: r.name, Address: r.address, Since: r.since.UTC().Truncate(time.Second), Known: r.known})
		}
	}
	if reflect.DeepEqual(l.requests, list) {
		return nil
	}
	l.requests = list
	return list
}

// maxBy is the most letters of the name of an admin.
const maxBy = 100

// parseDecide checks all but the code, which Server.decide looks for.
func parseDecide(frame []byte) (wire.Decide, error) {
	var d wire.Decide // unknown fields are fine: a newer engine has them
	var must struct {
		Approve *bool `json:"approve"` // a frame without it is no refusal
	}
	if json.Unmarshal(frame, &d) != nil || json.Unmarshal(frame, &must) != nil || must.Approve == nil || !idShape.MatchString(d.ID) || len(d.Code) > 20 || len(d.Known) > 40 || d.By == "" || utf8.RuneCountInString(d.By) > maxBy {
		return d, errors.New("a decision is not what it should be")
	}
	for _, r := range d.By { // it goes into the history and the log
		if !unicode.IsPrint(r) {
			return d, errors.New("a decision has a bad name in it")
		}
	}
	return d, nil
}

// ownDecision is a decision that waits for its turn.
type ownDecision struct {
	link *link
	wire.Decide
}

const (
	notOwn  = "this village is not the coordinator's own any more"
	tooMany = "it has too many decisions to work on. Try again in a moment"
	// unsure is errNotStored for the admin.
	unsure = "it could not store that. Look at the list again before you decide once more"
)

// decides takes a decision of a connected village. The error ends its connection.
func (h *hub) decides(l *link, d wire.Decide) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case l.ended:
		return nil
	case l.village.Own:
		select {
		case h.decisions <- ownDecision{l, d}:
			return nil
		default:
		}
		return h.answerDecision(l, d, tooMany)
	case l.requests != nil:
		// It was our own a moment ago, and the decision was on its way.
		return h.answerDecision(l, d, notOwn)
	}
	return errors.New("only the village on the coordinator's own server decides about requests")
}

// answerDecision has the answer written. It needs the hub's lock.
func (h *hub) answerDecision(l *link, d wire.Decide, problem string) error {
	if l.ended {
		return nil
	}
	if len(l.decided) >= h.limits.refusals {
		return errors.New("it does not read the answers")
	}
	l.decided = append(l.decided, wire.Decided{Type: wire.TypeDecided, ID: d.ID, Code: d.Code, Problem: problem})
	l.poke()
	return nil
}

// keepDeciding carries out the decisions of our own village, one after the other, until ctx ends.
// It has a goroutine of its own, because each one waits for the database, and the reader of a
// connection must not.
func (s *Server) keepDeciding(ctx context.Context) {
	h := s.hub
	for ctx.Err() == nil { // with both ready, select takes one at random
		select {
		case <-ctx.Done():
		case d := <-h.decisions:
			problem, done := s.decideFor(ctx, d)
			if !done {
				continue
			}
			h.mu.Lock()
			err := h.answerDecision(d.link, d.Decide, problem)
			h.mu.Unlock()
			if err != nil {
				h.endLink(d.link, websocket.StatusPolicyViolation, err.Error())
			}
		}
	}
}

// stillOwn refuses a change by an admin of a village that has just lost the right to it. The hub
// can know that a moment later than the database. Whoever changes the mark or a key waits for the
// same lock (Store.locked), so nothing comes in between.
func (a Actor) stillOwn(ctx context.Context, tx pgx.Tx) error {
	if a.own == nil {
		return nil
	}
	var own bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM village WHERE id = $1 AND own AND key_hash = $2)`, a.own.Row, a.own.KeyHash).Scan(&own); err != nil {
		return err
	}
	if !own {
		return refused(notOwn)
	}
	return nil
}

// decideFor carries one decision out. done is false when nobody waits for an answer.
func (s *Server) decideFor(ctx context.Context, d ownDecision) (problem string, done bool) {
	h := s.hub
	h.mu.Lock()
	// Looked at again, because it has waited: a village that has lost the right may not use it.
	row, ended := d.link.village.VillageRow, d.link.ended
	h.mu.Unlock()
	switch {
	case ended: // the admin has read that there was no answer
		return "", false
	case !row.Own:
		return notOwn, true
	}
	ctx, cancel := context.WithTimeout(ctx, h.limits.decide)
	defer cancel()
	known := d.Known
	if known == knownNew {
		known = onlyNew
	}
	_, err := s.decide(ctx, d.Code, d.Approve, known, Actor{Name: d.By + ", in the village " + row.Name, own: &row})
	var no *RefusedError
	switch {
	case err == nil:
		return "", true
	case errors.As(err, &no):
		return no.Error(), true
	}
	return unsure, true // decide has written down why
}
