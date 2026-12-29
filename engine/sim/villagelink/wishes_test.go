package villagelink

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// wisher is a link whose village has signs that the test changes. nil: nobody can say it yet.
func wisher(url string) (l *Link, signs *atomic.Pointer[[]string], lists chan []wire.Village) {
	l = newLink(config(url))
	l.limits = fastLimits
	l.limits.report = 5 * time.Millisecond
	signs, lists = &atomic.Pointer[[]string]{}, make(chan []wire.Village, 100)
	l.SetWishes(func() ([]string, bool) {
		if now := signs.Load(); now != nil {
			return *now, true
		}
		return nil, false
	})
	l.OnVillages(func(v []wire.Village) { lists <- v })
	return l, signs, lists
}

func get[T any](t *testing.T, what string, from <-chan T) T {
	t.Helper()
	select {
	case v := <-from:
		return v
	case <-time.After(patience):
		t.Fatalf("it did not happen: %s", what)
		panic("not reached")
	}
}

// wishesOn reads the wishes of a connection until it ends.
func wishesOn(t *testing.T, ctx context.Context, conn *websocket.Conn, into chan<- []string) {
	for {
		_, frame, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var w wire.Wishes
		if json.Unmarshal(frame, &w) != nil || w.Type != wire.TypeWishes {
			continue
		}
		if w.Villages == nil {
			t.Errorf("the coordinator would end the connection for %s", frame)
		}
		into <- w.Villages
	}
}

// The whole list goes out once for each connection and at each change, and never before
// somebody knows it: an empty one would end the roads.
func TestWhereOurSignsLead(t *testing.T) {
	t.Parallel()
	wishes := make(chan []string, 100)
	next := make(chan struct{})
	l, signs, lists := wisher(coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads())
		say(t, conn, wire.Villages{Type: wire.TypeVillages, Villages: []wire.Village{{ID: beverly, Name: "Beverly", Online: true}}})
		reading, stop := context.WithCancel(ctx)
		go func() {
			select {
			case <-next:
				stop()
			case <-reading.Done():
			}
		}()
		wishesOn(t, reading, conn, wishes)
	}))
	start(t, l)
	if list := get(t, "the list", lists); len(list) != 1 || list[0].Name != "Beverly" {
		t.Errorf("the list: %+v", list)
	}
	select {
	case w := <-wishes:
		t.Fatalf("the village is not there yet, and it said %q", w)
	case <-time.After(50 * time.Millisecond):
	}
	for _, want := range [][]string{{}, {beverly}, {}, {beverly}} {
		signs.Store(&want)
		if got := get(t, "a new list", wishes); !slices.Equal(got, want) {
			t.Errorf("it said %q, want %q", got, want)
		}
	}
	// More than the coordinator takes is not sent, and no part of it either.
	many := make([]string, wire.MaxWishes+1)
	for i := range many {
		many[i] = fmt.Sprintf("%08d-0000-4000-8000-000000000000", i)
	}
	signs.Store(&many)
	select {
	case w := <-wishes:
		t.Errorf("it sent %d of %d", len(w), len(many))
	case <-time.After(50 * time.Millisecond):
	}
	signs.Store(&[]string{beverly})
	next <- struct{}{} // the connection ends
	if list := get(t, "the end of the list", lists); list != nil {
		t.Errorf("without a link there is a list: %+v", list)
	}
	if got := get(t, "the list on the new connection", wishes); !slices.Equal(got, []string{beverly}) {
		t.Errorf("after a new connection it said %q", got)
	}
	select {
	case w := <-wishes:
		t.Errorf("without a change it said %q", w)
	case <-time.After(50 * time.Millisecond):
	}
}

// A coordinator from before LLM-1626 ends a connection for a frame that it does not know. It
// sends no list, and so it gets no wishes.
func TestAnOldCoordinatorGetsNoWishes(t *testing.T) {
	t.Parallel()
	got := make(chan string, 10)
	l, signs, _ := wisher(coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads(roadTo("Beverly", beverly, "0123456789abcdef")))
		for {
			_, frame, err := conn.Read(ctx)
			if err != nil {
				return
			}
			got <- string(frame)
		}
	}))
	signs.Store(&[]string{beverly})
	start(t, l)
	until(t, l, "linked", func(s Status) bool { return s.Linked })
	select {
	case frame := <-got:
		t.Errorf("it sent %s", frame)
	case <-time.After(100 * time.Millisecond): // twenty looks at the signs
	}
}
