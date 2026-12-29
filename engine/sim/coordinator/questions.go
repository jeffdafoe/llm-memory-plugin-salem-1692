package coordinator

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// questions.go — the coordinator asks a village something (LLM-1604). The questions only
// read. A village can lie in an answer, or give none, and nothing is decided by it.
//
// For a new question: its name and the shape of its answer in package wire, a question here
// with the two functions that take the answer, and Link.Answer in the engine.

// question is one thing that can be asked.
type question struct {
	name string
	most int    // the most bytes of an answer
	have string // wire.Question.Have
	// read checks an answer and returns it in its own type, or false. It can be anything,
	// because it comes from another server. It runs without the hub's lock, on the goroutine
	// that reads the connection of that village.
	read func(answer json.RawMessage) (any, bool)
	// join is for an answer that comes in pieces, or nil. It adds what read returned to what
	// there is (nil at first), and returns the Have that asks for the next piece, or "" when it
	// was the last one. false: they do not fit. It runs under the hub's lock.
	join func(all, said any) (joined any, next string, ok bool)
	// keep gets what read returned, or why there is no answer (one of the words below). It
	// runs under the hub's lock.
	keep func(h *hub, l *link, said any, problem string)
}

// Why there is no answer, next to the words of package wire that a village can say itself.
const (
	noAnswer      = "no_answer" // in time. An older engine does not know questions at all
	answerTooMuch = "too_much"
	nonsense      = "nonsense"
)

// asking is a question that waits for its answer. A connection has one of each kind at most.
type asking struct {
	question *question
	id       string        // of the piece that is asked for now
	have     string        // wire.Question.Have
	over     chan struct{} // closed when keep has run
	// Of an answer in pieces:
	began         time.Time
	all           any // the pieces that are here
	pieces, bytes int
}

// askPiece puts a question into the queue of a connection. It needs the lock.
func (h *hub) askPiece(l *link, a *asking, have string) {
	id := wire.Random(8)
	a.id, a.have = id, have
	l.questions = append(l.questions, a)
	l.poke()
	// The question ends by itself, also when nobody waits for it any more, and all pieces
	// together have an end too.
	time.AfterFunc(min(h.limits.answer, h.limits.piecesTime-time.Since(a.began)), func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if a.id == id { // and not the next piece already
			h.concludeNow(l, a, nil, noAnswer)
		}
	})
}

// ask asks a village and returns when the answer was kept, when it is clear that there is
// none, or when ctx ends. If the same question is on its way already, it waits for that one.
func (h *hub) ask(ctx context.Context, v *village, q *question) {
	h.mu.Lock()
	l := v.link
	if l == nil {
		h.mu.Unlock()
		return
	}
	a := l.asked[q.name]
	if a == nil {
		a = &asking{question: q, over: make(chan struct{}), began: time.Now()}
		if l.asked == nil {
			l.asked = map[string]*asking{}
		}
		l.asked[q.name] = a
		h.askPiece(l, a, q.have)
	}
	h.mu.Unlock()
	select {
	case <-a.over:
	case <-l.done:
	case <-ctx.Done():
	}
}

// askAll asks all connected villages at the same time.
func (h *hub) askAll(ctx context.Context, q *question) {
	h.mu.Lock()
	var connected []*village
	for _, v := range h.villages {
		if v.link != nil {
			connected = append(connected, v)
		}
	}
	h.mu.Unlock()
	var asking sync.WaitGroup
	for _, v := range connected {
		asking.Go(func() { h.ask(ctx, v, q) })
	}
	asking.Wait()
}

// answered takes an answer that came in. One that no question waits for is dropped: it is
// late, or comes a second time, or nobody asked.
func (h *hub) answered(l *link, in wire.Answer) {
	h.mu.Lock()
	var a *asking
	tooMuch := false
	for _, open := range l.asked {
		if open.id == in.ID {
			a = open
			a.pieces++
			a.bytes += len(in.Answer)
			tooMuch = len(in.Answer) > a.question.most || a.bytes > h.limits.piecesBytes
		}
	}
	h.mu.Unlock()
	if a == nil {
		return
	}
	problem := in.Problem
	switch {
	case problem == wire.UnknownQuestion || problem == wire.NotAnswered || problem == wire.AnswerTooBig:
	case problem != "" || len(in.Answer) == 0:
		problem = nonsense
	case tooMuch:
		problem = answerTooMuch
	}
	var said any
	if problem == "" {
		var ok bool
		if said, ok = a.question.read(in.Answer); !ok {
			problem = nonsense
		}
	}
	h.conclude(l, a, said, problem)
}

// conclude ends a question, once. Until then nobody asks it a second time, so an answer is
// never overtaken by an older one.
func (h *hub) conclude(l *link, a *asking, said any, problem string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.concludeNow(l, a, said, problem)
}

// concludeNow is conclude for somebody who has the lock. A piece that is not the last one does
// not end the question: the next one is asked for.
func (h *hub) concludeNow(l *link, a *asking, said any, problem string) {
	if l.asked[a.question.name] != a { // it is over, or the connection is
		return
	}
	if problem == "" && a.question.join != nil {
		all, next, ok := a.question.join(a.all, said)
		switch {
		case !ok:
			said, problem = nil, nonsense
		case next == "":
			said = all
		case a.pieces >= h.limits.pieces:
			said, problem = nil, answerTooMuch
		default:
			a.all = all
			h.askPiece(l, a, next)
			return
		}
	}
	delete(l.asked, a.question.name)
	// Perhaps it was never written, because the village does not read.
	l.questions = slices.DeleteFunc(l.questions, func(waits *asking) bool { return waits == a })
	a.question.keep(h, l, said, problem)
	close(a.over)
}
