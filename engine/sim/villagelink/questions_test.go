package villagelink

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// Rows A9, A10 and A16 of LLM-1604: the village answers each question or says why not, also
// while it works on a message that does not end.
func TestQuestions(t *testing.T) {
	answers := make(chan wire.Answer, 10)
	began := make(chan struct{})
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		conn.SetReadLimit(wire.MaxFrame)
		say(t, conn, roads(roadTo("Beverly", beverly, "0123456789abcdef")))
		say(t, conn, wire.Message{Type: wire.TypeMessage, From: beverly, Session: "0123456789abcdef", ID: "1", Kind: "slow", Body: json.RawMessage(`1`)})
		<-began // the handler has it, and does not end
		for _, name := range []string{"good", "unknown", "broken", "no JSON", "big", "good", "newer"} {
			say(t, conn, wire.Question{Type: wire.TypeQuestion, ID: "id of " + name, Question: name, Have: "v1"})
			_, frame, err := conn.Read(ctx)
			var a wire.Answer
			if err != nil || json.Unmarshal(frame, &a) != nil || a.Type != wire.TypeAnswer {
				t.Errorf("%s: %s %v", name, frame, err)
				break
			}
			answers <- a
		}
		close(answers)
		silent(ctx, conn)
	})
	l := newLink(config(url))
	l.Handle("slow", func(ctx context.Context, _ wire.Message) { close(began); <-ctx.Done() })
	l.Answer("good", func() (any, error) { return map[string]string{"a": "<b>"}, nil })
	l.Answer("broken", func() (any, error) { return nil, errors.New("it is broken") })
	l.Answer("no JSON", func() (any, error) { return make(chan int), nil })
	l.Answer("big", func() (any, error) { return strings.Repeat("x", wire.MaxFrame), nil })
	l.AnswerNewer("newer", func(have string) (any, error) { return "newer than " + have, nil })
	start(t, l)
	var got []string
	for a := range answers {
		got = append(got, a.ID+": "+a.Problem+string(a.Answer))
	}
	want := []string{
		`id of good: {"a":"<b>"}`, "id of unknown: unknown_question", "id of broken: failed", "id of no JSON: failed",
		"id of big: too_big", `id of good: {"a":"<b>"}`, `id of newer: "newer than v1"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// More questions than there is room for do not hold up the reader. A question that cannot be
// read is a fault of the coordinator, as with its other frames.
func TestTooManyQuestions(t *testing.T) {
	s := &session{questions: make(chan wire.Question, maxQuestions)}
	for range maxQuestions + 5 {
		s.asked(wire.Question{})
	}
	if len(s.questions) != maxQuestions {
		t.Errorf("%d questions wait", len(s.questions))
	}
}
