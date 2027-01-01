package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// tx.go — adapters wrapping pgx types to satisfy the sim package's
// minimal interfaces. Same repo code runs against the real pgx in prod
// and pgxmock in tests because both produce values that satisfy these
// adapters.

// txAdapter wraps a pgx.Tx as sim.Tx. The pool's Begin returns one of
// these; the checkpoint flow passes it to SaveSnapshot calls.
type txAdapter struct {
	tx pgx.Tx
}

func (a *txAdapter) Exec(ctx context.Context, sql string, args ...any) (sim.CommandTag, error) {
	ct, err := a.tx.Exec(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return cmdTagAdapter{ct: ct}, nil
}

func (a *txAdapter) Query(ctx context.Context, sql string, args ...any) (sim.Rows, error) {
	rows, err := a.tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return rowsAdapter{rows: rows}, nil
}

func (a *txAdapter) QueryRow(ctx context.Context, sql string, args ...any) sim.Row {
	return rowAdapter{row: a.tx.QueryRow(ctx, sql, args...)}
}

func (a *txAdapter) Commit(ctx context.Context) error   { return a.tx.Commit(ctx) }
func (a *txAdapter) Rollback(ctx context.Context) error { return a.tx.Rollback(ctx) }

// cmdTagAdapter wraps pgconn.CommandTag as sim.CommandTag.
type cmdTagAdapter struct {
	ct pgconn.CommandTag
}

func (a cmdTagAdapter) RowsAffected() int64 { return a.ct.RowsAffected() }

// rowsAdapter wraps pgx.Rows as sim.Rows.
type rowsAdapter struct {
	rows pgx.Rows
}

func (a rowsAdapter) Next() bool             { return a.rows.Next() }
func (a rowsAdapter) Scan(dest ...any) error { return a.rows.Scan(dest...) }
func (a rowsAdapter) Err() error             { return a.rows.Err() }
func (a rowsAdapter) Close()                 { a.rows.Close() }

// rowAdapter wraps pgx.Row as sim.Row.
type rowAdapter struct {
	row pgx.Row
}

func (a rowAdapter) Scan(dest ...any) error { return a.row.Scan(dest...) }

// rowWrites collects the writes of a loop, one row each, and sends them together. With one
// Exec for each row, a save waited for the database hundreds of times: that was most of the
// time of a save (LLM-1700).
//
// The database still runs them one after another in the order of add, in the transaction of the
// save, and stops at the first one that fails.
type rowWrites struct {
	rows []rowWrite
}

type rowWrite struct {
	sql  string
	args []any
	// failed says in an error which row it was.
	failed func(error) error
}

func (w *rowWrites) add(failed func(error) error, sql string, args ...any) {
	w.rows = append(w.rows, rowWrite{sql: sql, args: args, failed: failed})
}

// send writes what was added since the last send. It returns when the database has done all of
// it, so what comes after it in the save sees these rows.
func (w *rowWrites) send(ctx context.Context, tx sim.Tx) error {
	rows := w.rows
	w.rows = nil
	if len(rows) == 0 {
		return nil
	}
	a, ok := tx.(*txAdapter)
	if !ok { // the stand-ins of the tests take one statement at a time
		for _, row := range rows {
			if _, err := tx.Exec(ctx, row.sql, row.args...); err != nil {
				return row.failed(err)
			}
		}
		return nil
	}
	var batch pgx.Batch
	for _, row := range rows {
		batch.Queue(row.sql, row.args...)
	}
	results := a.tx.SendBatch(ctx, &batch)
	for _, row := range rows {
		if _, err := results.Exec(); err != nil {
			_ = results.Close() // it has the same error
			// Before pgx sends anything, it prepares each statement and encodes all values. When
			// that fails, for whichever row, it says so here too, with an error of this type.
			if early := (pgx.ErrPreprocessingBatch{}); errors.As(err, &early) {
				return fmt.Errorf("pg: %d writes sent together: %w", len(rows), err)
			}
			return row.failed(err)
		}
	}
	return results.Close()
}
