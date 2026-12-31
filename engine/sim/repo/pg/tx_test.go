package pg

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The rows of a loop go to the database together (LLM-1700). They must arrive in their order, an
// error must name its row, and nothing of a batch that failed may stay.
func TestRowWrites_Integration(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	begin := func() sim.Tx {
		t.Helper()
		tx, err := repo.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	const set = `INSERT INTO setting (key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value = setting.value || EXCLUDED.value`
	add := func(w *rowWrites, key string, value any) {
		w.add(func(err error) error { return fmt.Errorf("the row %v: %w", value, err) }, set, key, value)
	}
	value := func(key string) string {
		t.Helper()
		var v string
		if err := f.Pool.QueryRow(t.Context(), `SELECT coalesce(max(value), 'none') FROM setting WHERE key = $1`, key).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	tx := begin()
	var w rowWrites
	if err := w.send(t.Context(), tx); err != nil {
		t.Fatalf("nothing to send: %v", err)
	}
	var want strings.Builder
	for i := range 500 {
		add(&w, "a", fmt.Sprintf("%d,", i))
		fmt.Fprintf(&want, "%d,", i)
	}
	if err := w.send(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	// What was sent is there for the next statement, and is not sent again.
	add(&w, "a", "end")
	if err := w.send(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := value("a"); got != want.String()+"end" {
		t.Errorf("the rows came as %.60q...", got)
	}

	tx = begin()
	add(&w, "b", "good")
	w.add(func(err error) error { return fmt.Errorf("the bad row: %w", err) }, `INSERT INTO setting (key, value) VALUES ($1, $2)`, "a", "again")
	add(&w, "b", "later")
	err := w.send(t.Context(), tx)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || !strings.HasPrefix(err.Error(), "the bad row: ") {
		t.Errorf("the error is %v", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := value("b"); got != "none" {
		t.Errorf("of the save that failed %q stays", got)
	}
}

// Each save has all the settings. Only the rows that changed may get a new version.
func TestSaveMutableSettings_Integration_LeavesTheSameValueAlone(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	save := func(rows map[string]string) (versions map[string]string) {
		t.Helper()
		tx, err := repo.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Environment.SaveMutableSettings(t.Context(), tx, sim.MutableWorldSettings{Rows: rows}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		versions = map[string]string{}
		for key, value := range rows {
			var version, got string
			if err := f.Pool.QueryRow(t.Context(), `SELECT xmin::text, value FROM setting WHERE key = $1`, key).Scan(&version, &got); err != nil {
				t.Fatal(err)
			}
			if got != value {
				t.Errorf("%s is %q, want %q", key, got, value)
			}
			versions[key] = version
		}
		return versions
	}
	if _, err := f.Pool.Exec(t.Context(), `INSERT INTO setting (key, value) VALUES ('was_null', NULL)`); err != nil {
		t.Fatal(err)
	}
	first := save(map[string]string{"stays": "1", "changes": "1", "was_null": "1"})
	second := save(map[string]string{"stays": "1", "changes": "2", "was_null": "1"})
	if second["stays"] != first["stays"] || second["was_null"] != first["was_null"] {
		t.Error("a row that did not change was written again")
	}
	if second["changes"] == first["changes"] {
		t.Error("the row that changed has its old version, so this shows nothing")
	}
}
