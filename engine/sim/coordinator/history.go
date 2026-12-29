package coordinator

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// history.go — what was done, by whom and when. Each entry is written in the transaction of
// its change, for the commands on the server and for the umbilical. What happens by itself
// is in diary.go.

// Actor is who makes a change.
type Actor struct {
	Name    string
	Address string // where a request came from, "" for a command
	// own is the village whose admin this is, or nil. It must still be the coordinator's own when
	// the change is stored (stillOwn).
	own *VillageRow
}

// As returns the same store, with changes made by somebody else.
func (s *Store) As(by Actor) *Store {
	other := *s
	other.by = by
	return &other
}

// record writes an entry, and takes those away that are older than a year.
func (a Actor) record(ctx context.Context, tx pgx.Tx, action, about string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM history WHERE at < now() - interval '1 year'`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO history (who, address, action, about) VALUES ($1, $2, $3, $4)`, a.Name, a.Address, action, about)
	return err
}

// Note writes something down that changes nothing in the database, so it makes no new stamp.
func (s *Store) Note(ctx context.Context, action, about string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.by.record(ctx, tx, action, about) })
}

// HistoryRow is one thing that was done. It never has a key.
type HistoryRow struct {
	ID      int64     `json:"id"`
	At      time.Time `json:"at"`
	Who     string    `json:"who"`
	Address string    `json:"address"`
	Action  string    `json:"action"`
	About   string    `json:"about"`
}

// History returns up to 100 entries, the newest first, from before the entry with this id.
func (s *Store) History(ctx context.Context, before int64) ([]HistoryRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, at, who, address, action, about FROM history WHERE id < $1 ORDER BY id DESC LIMIT 100`, before)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[HistoryRow])
}
