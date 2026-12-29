package villagelink

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// questions.go — the coordinator asks this village something, for whoever runs the
// coordinator and wants to see what the villages do (LLM-1604).

// Answerer answers one question. It only reads, and must not wait for the world: it takes
// what it needs from the published snapshot. What it returns becomes JSON.
type Answerer func() (any, error)

// Answer sets who answers a question. Call it before Run. A question without an Answerer
// is answered with wire.UnknownQuestion.
func (l *Link) Answer(name string, f Answerer) {
	l.AnswerNewer(name, func(string) (any, error) { return f() })
}

// AnswerNewer is Answer for something that has versions. f gets the version that the
// coordinator has, or "", and need not send that one again.
func (l *Link) AnswerNewer(name string, f func(have string) (any, error)) { l.answerers[name] = f }

// maxQuestions is how many questions may wait. What is over it gets no answer, which is all
// right: the coordinator asks each one only once at a time.
const maxQuestions = 8

// asked puts a question into the queue. It does not wait, as take does not.
func (s *session) asked(q wire.Question) {
	select {
	case s.questions <- q:
	default:
	}
}

// answer answers the questions, on a goroutine of its own. So neither the world nor a
// message from another village waits for that, and no message holds an answer up.
//
// An answer does not go through the queue of the messages, where it could wait for longer
// than the coordinator does. It is written between two of them, as a report is.
func (l *Link) answer(ctx context.Context, conn *websocket.Conn, s *session) error {
	for {
		var q wire.Question
		select {
		case <-ctx.Done():
			return ctx.Err()
		case q = <-s.questions:
		}
		// The map is drawn for each question that asks for it, so the questions could keep a
		// processor busy, also from one connection to the next.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Until(l.nextAnswer)):
		}
		began := time.Now()
		frame, err := wire.Encode(l.answerTo(q))
		if err != nil {
			return err
		}
		l.nextAnswer = time.Now().Add(answerShare * time.Since(began))
		if len(frame) > wire.MaxFrame { // it would cost this village its connection
			if frame, err = wire.Encode(wire.Answer{Type: wire.TypeAnswer, ID: q.ID, Problem: wire.AnswerTooBig}); err != nil {
				return err
			}
		}
		timeout, cancel := context.WithTimeout(ctx, l.limits.write)
		err = conn.Write(timeout, websocket.MessageText, frame)
		cancel()
		if err != nil {
			return fmt.Errorf("the coordinator does not take an answer: %w", err)
		}
	}
}

func (l *Link) answerTo(q wire.Question) wire.Answer {
	a := wire.Answer{Type: wire.TypeAnswer, ID: q.ID}
	f := l.answerers[q.Question]
	if f == nil {
		a.Problem = wire.UnknownQuestion
		return a
	}
	what, err := f(q.Have)
	var data json.RawMessage
	if err == nil {
		data, err = wire.Encode(what)
	}
	if err != nil {
		// The name is one of our own, or f would be nil.
		l.lines.printf("village link: no answer to the question %s of the coordinator: %v", q.Question, err)
		a.Problem = wire.NotAnswered
		return a
	}
	a.Answer = data
	return a
}
