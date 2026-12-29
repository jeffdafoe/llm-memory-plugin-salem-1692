package villagelink

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// wishes.go — the list of all villages comes in, and to which of them our signs lead goes out
// (LLM-1626). The coordinator makes a road when the other village has a sign to us too.

// SetWishes sets who says to which villages our signs lead. It is asked every few seconds,
// must not wait for the world, and returns the ids in a fixed order. false means that nobody
// can say it yet: an empty list would end the roads. Call it before Run.
func (l *Link) SetWishes(f func() (villages []string, known bool)) { l.wishes = f }

// OnVillages sets who gets the list of the villages each time that it comes, and nil when the
// connection has ended. It must return at once. Call it before Run.
func (l *Link) OnVillages(f func([]wire.Village)) { l.onVillages = f }

// setVillages takes a new list. The first one says that this coordinator takes wishes: one
// that is older would end the connection for them.
func (l *Link) setVillages(s *session, list []wire.Village) {
	if list == nil {
		list = []wire.Village{} // nil is for "there is no list"
	}
	if l.onVillages != nil {
		l.onVillages(list)
	}
	s.listed.Do(func() { close(s.takesWishes) })
}

// keepWishing sends to which villages our signs lead: once for each connection, and again
// when it is another list than the last. It is always the whole list, so nothing is lost with
// a connection.
func (l *Link) keepWishing(ctx context.Context, conn *websocket.Conn, s *session) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.takesWishes:
	}
	ticker := time.NewTicker(l.limits.report)
	defer ticker.Stop()
	var last []string // nil: nothing was sent yet
	tooMany := false  // and the log says so
	for {
		if l.wishes != nil {
			if now, known := l.wishes(); known {
				now = append([]string{}, now...) // [] and not null
				switch {
				case len(now) > wire.MaxWishes:
					// It would cost the village its connection, and a part of the list would end the
					// other roads. So the coordinator keeps what it has.
					if !tooMany {
						log.Printf("village link: our signs lead to %d villages, and the coordinator takes at most %d. It is not told of the change", len(now), wire.MaxWishes)
					}
					tooMany = true
				case last != nil && slices.Equal(now, last):
					tooMany = false
				default:
					if err := l.wish(ctx, conn, now); err != nil {
						return err
					}
					last, tooMany = now, false
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (l *Link) wish(ctx context.Context, conn *websocket.Conn, villages []string) error {
	frame, err := wire.Encode(wire.Wishes{Type: wire.TypeWishes, Villages: villages})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, l.limits.write)
	defer cancel()
	// It may come between two messages of the writer, as a report does.
	if err := conn.Write(ctx, websocket.MessageText, frame); err != nil {
		return fmt.Errorf("the coordinator does not take where the signs lead: %w", err)
	}
	return nil
}
