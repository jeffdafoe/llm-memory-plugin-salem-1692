package villagelink

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// own.go — this village may be the one on the coordinator's own server (LLM-1638). Then the
// coordinator sends it the list of the villages that ask to join, and its admins decide about them
// in the game.
//
// The list is in memory only, and belongs to one connection: the coordinator sends it again on
// the next one. Nothing is decided here. The coordinator does that, and says what came of it.

var (
	// ErrNotOwn: there is no list, so there is nothing to decide.
	ErrNotOwn = errors.New("this village decides about no requests now: it is not the coordinator's own, or there is no connection to the coordinator")
	// ErrNoAnswer: nobody knows whether it was done.
	ErrNoAnswer = errors.New("the coordinator has not answered. Look at the list again before you decide once more")
	// ErrNoCode is for something that cannot be a code.
	ErrNoCode = errors.New("a code is like K7QM-2XRD")
	// ErrNoKnown: the coordinator would end the connection for it.
	ErrNoKnown = errors.New("known must be that of the request in the list")
)

// ErrProblem: the coordinator has not done it. The words are its own.
type ErrProblem struct{ Words string }

func (e ErrProblem) Error() string { return e.Words }

// decision is an order of an admin on its way to the coordinator.
type decision struct {
	wire.Decide
	done chan error // has room for the answer
}

// pending is the decision that waits for its answer.
type pending struct {
	id, code string
	answer   chan string // the problem or "". It has room for one
}

// Requests is the villages that ask to join the coordinator, for the village on its server. told
// is false while the coordinator has said nothing about them on this connection, and without a
// connection. With told and a nil list, this village is not the coordinator's own any more. That
// stays true when the connection ends, so that nobody who looks later can miss it.
func (l *Link) Requests() (list []wire.Request, told bool) {
	if l == nil {
		return nil, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.requests, l.requestsTold // the list is never changed in place
}

var (
	requestCode = regexp.MustCompile(`^[0-9A-Z]{4}-[0-9A-Z]{4}$`)
	// townAddress is where a village is played: https and a host name, without a port.
	townAddress = regexp.MustCompile(`^https://[a-z0-9-]+(\.[a-z0-9-]+)*$`)
	knownShape  = regexp.MustCompile(`^[a-z_]{0,40}$`)
)

// goodRequests is the list without the entries that cannot be true. nil stays nil. Two villages
// may ask with one name, and the code decides then, but no code may be there twice.
func (l *Link) goodRequests(list []wire.Request) []wire.Request {
	if list == nil {
		return nil
	}
	codes := map[string]int{}
	for _, r := range list {
		codes[r.Code]++
	}
	out, now := []wire.Request{}, l.now()
	for _, r := range list {
		// The coordinator has our key, and 64 letters can be a host name.
		if t := l.target; t != nil && strings.Contains(r.Address, t.key.text()) {
			continue
		}
		name, err := villagename.Parse(r.Name)
		if err != nil || name != r.Name || villagename.Key(name) == villagename.Key(l.villageName()) || len(out) == wire.MaxRequests ||
			!requestCode.MatchString(r.Code) || codes[r.Code] > 1 || !knownShape.MatchString(r.Known) ||
			len(r.Address) > maxAddress || !townAddress.MatchString(r.Address) {
			continue
		}
		// A year of five digits could not be written as JSON, and the page of the admin would be
		// empty.
		if r.Since = r.Since.UTC(); r.Since.After(now) || r.Since.Year() < 2000 {
			r.Since = now
		}
		out = append(out, r)
	}
	l.leftOut("requests", len(list)-len(out))
	return out
}

func (l *Link) setRequests(list []wire.Request) {
	list = l.goodRequests(list)
	l.update(func() { l.requests, l.requestsTold = list, true })
}

// decided takes an answer. An answer that nobody waits for is dropped.
func (l *Link) decided(s *session, d wire.Decided) {
	l.update(func() {
		p := s.pending
		if p == nil || p.id != d.ID || p.code != d.Code {
			return
		}
		s.pending = nil
		if d.Problem == "" {
			// The next list can be some seconds away, and the admin may not see this one meanwhile.
			rest := []wire.Request{}
			for _, r := range l.requests {
				if r.Code != p.code {
					rest = append(rest, r)
				}
			}
			if l.requests != nil {
				l.requests = rest
			}
		}
		p.answer <- d.Problem
	})
}

// Decide lets the village with this code in, or refuses it. known is Request.Known as the admin has
// seen it, or nil for that of the list now. by is the admin who says so. It waits
// for the answer of the coordinator. When ctx ends before the decision is on its way, the error is that of ctx.
func (l *Link) Decide(ctx context.Context, code string, approve bool, known *string, by string) error {
	// No code has the letters O, I and L, so somebody who types one means a digit.
	code = strings.NewReplacer("O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(strings.TrimSpace(code)))
	if !requestCode.MatchString(code) {
		return ErrNoCode
	}
	if known != nil && !knownShape.MatchString(*known) {
		return ErrNoKnown
	}
	if by = Clean(by, maxWord); by == "" {
		by = "somebody"
	}
	d := decision{wire.Decide{Type: wire.TypeDecide, ID: wire.Random(8), Code: code, Approve: approve, By: by}, make(chan error, 1)}
	var s *session
	if l != nil {
		l.mu.Lock()
		if l.requests != nil {
			s = l.session
		}
		for _, r := range l.requests {
			if r.Code == code {
				d.Known = r.Known
			}
		}
		l.mu.Unlock()
	}
	if known != nil {
		d.Known = *known
	}
	if s == nil {
		return ErrNotOwn
	}
	select {
	case s.decisions <- d:
	case <-s.over:
		return ErrNotOwn
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-d.done: // always comes, also when the connection ends
		return err
	case <-ctx.Done():
		return ErrNoAnswer // it is on its way, and may be done
	}
}

// keepDeciding carries the decisions to the coordinator, one after the other, until the connection
// ends.
func (l *Link) keepDeciding(ctx context.Context, conn *websocket.Conn, s *session) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d := <-s.decisions:
			problem, err := l.decideOne(ctx, conn, s, d.Decide)
			switch {
			case err != nil:
				d.done <- err
			case problem != "":
				d.done <- ErrProblem{problem}
			default:
				d.done <- nil
			}
		}
	}
}

func (l *Link) decideOne(ctx context.Context, conn *websocket.Conn, s *session, d wire.Decide) (problem string, err error) {
	frame, err := wire.Encode(d)
	if err != nil {
		return "", err
	}
	p := &pending{id: d.ID, code: d.Code, answer: make(chan string, 1)}
	own := false
	l.update(func() {
		// An older coordinator ends a connection for this frame, and so does one whose own village
		// we are not.
		if own = l.requests != nil; own {
			s.pending = p
		}
	})
	if !own {
		return "", ErrNotOwn
	}
	defer l.update(func() { s.pending = nil })
	ctx, cancel := context.WithTimeout(ctx, l.limits.decide)
	defer cancel()
	// It may come between two messages of the writer, as a report does.
	if err := conn.Write(ctx, websocket.MessageText, frame); err != nil {
		return "", ErrNoAnswer // the connection is broken, and the reader ends it
	}
	select {
	case problem = <-p.answer:
	case <-ctx.Done():
		select { // both can be ready
		case problem = <-p.answer:
		default:
			return "", ErrNoAnswer
		}
	}
	if problem == "" {
		return "", nil
	}
	// Run waits for the end of this goroutine before it takes the target away.
	if problem = l.target.cleaned(wire.Refusal{Message: problem}).Message; problem == "" {
		problem = "it gives no reason that can be read"
	}
	return problem, nil
}
