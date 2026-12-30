package coordinator

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// leave.go — a village leaves by its own will (LLM-1638). By then nobody of it is away and no guest
// is there: its engine sees to that (villagelink/leave.go), and nothing here depends on it.
//
// What stays is as after Revoke: its row with name and id, its signs, its roads, which are
// impassable, and the history. So when the same village comes back later, its roads are there again.
// Other than after Revoke, nothing says that it may not come: it asks like any other, and the owner
// compares the code.

func parseLeave(frame []byte) (wire.Leave, error) {
	var l wire.Leave // unknown fields are fine: a newer engine has them
	if json.Unmarshal(frame, &l) != nil {
		return l, errors.New("a frame to leave is not what it should be")
	}
	return l, nil
}

// leaves ends the key of a village that says that it leaves, and then its connection. The reader of
// this connection calls it and waits: nothing that comes behind this frame matters any more.
func (s *Server) leaves(l *link) {
	h := s.hub
	h.mu.Lock()
	// The service hears of the change as of any other, and can end the connection before this goes on.
	// It has to say the same then: see install.
	l.leaves = true
	row, ended := l.village.VillageRow, l.ended
	h.mu.Unlock()
	if ended {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), h.limits.decide)
	defer cancel()
	store := s.store.As(Actor{Name: "the village " + row.Name})
	// Confirm waits until this service works with the change, too. Before that it would still let the
	// old key in.
	_, err := store.Confirm(ctx, confirmWait, func() (string, error) { return store.leave(ctx, row.Row, l.keyHash) })
	switch {
	case err == nil:
		h.endLink(l, websocket.StatusNormalClosure, wire.Left)
	case errors.Is(err, errKeyGone):
		h.endLink(l, websocket.StatusPolicyViolation, wire.WrongKey) // revoked in this moment
	default:
		log.Printf("coordinator: %s wants to leave, and that cannot be stored: %v", row.Name, err)
		h.endLink(l, websocket.StatusTryAgainLater, wire.Unavailable) // it comes again, and says it again
	}
}

// leave ends the key of a village, and takes away what only a member has here. key_before goes too:
// nobody has this key any more, and whoever comes with it has it from an old backup of the
// village's server. So the owner has to compare a code (standing).
func (s *Store) leave(ctx context.Context, row int64, keyHash []byte) (string, error) {
	return s.change(ctx, "left", func(tx pgx.Tx) (about string, err error) {
		err = tx.QueryRow(ctx, `UPDATE village SET key_before = NULL, key_hash = NULL, revoked_at = NULL WHERE id = $1 AND key_hash = $2 RETURNING name`, row, keyHash).Scan(&about)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errKeyGone
		}
		if err != nil {
			return "", err
		}
		// As in Revoke, after the UPDATE has the lock on the village: see storeMap.
		_, err = tx.Exec(ctx, `DELETE FROM village_map WHERE village = $1`, row)
		return about, err
	})
}
