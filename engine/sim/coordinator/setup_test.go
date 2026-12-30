package coordinator

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// setup_test.go — who makes the tables, and when (LLM-1665). The service makes them (SetUp),
// and a command only looks (OpenStore).

func newPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// isRefused fails the test unless a command says that the service has to make the tables.
func isRefused(t *testing.T, pool *pgxpool.Pool, dir string) {
	t.Helper()
	_, err := OpenStore(t.Context(), pool, dir)
	var no *RefusedError
	if !errors.As(err, &no) || !strings.Contains(err.Error(), "systemctl restart salem-coordinator") {
		t.Errorf("a command: %v", err)
	}
}

// columns is all that the database has, as text.
func columns(t *testing.T, pool *pgxpool.Pool) (all string) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `SELECT coalesce(string_agg(table_name || '.' || column_name, ' ' ORDER BY table_name, column_name), '')
		FROM information_schema.columns WHERE table_schema = 'public'`).Scan(&all); err != nil {
		t.Fatal(err)
	}
	return all
}

func execAll(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestACommandMakesNoTables(t *testing.T) {
	t.Parallel()
	pool, dir := newPool(t, pgtest.Database(t)), t.TempDir()
	isRefused(t, pool, dir)
	if all := columns(t, pool); all != "" {
		t.Errorf("it made %s", all)
	}
	if _, err := SetUp(t.Context(), pool, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(t.Context(), pool, dir); err != nil {
		t.Errorf("after the setup: %v", err)
	}
}

// The tables of another version: the service changes them and keeps what is in them.
func TestTheTablesOfAnotherVersion(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ other, more string }{
		"from before the mark": {other: `ALTER TABLE state DROP COLUMN tables; ALTER TABLE road DROP COLUMN by_signs; DROP TABLE balance, declined`},
		"older":                {other: `UPDATE state SET tables = 'old'; ALTER TABLE road DROP COLUMN by_signs; DROP TABLE balance, declined`},
		"newer":                {other: `UPDATE state SET tables = 'new'; ALTER TABLE road ADD COLUMN paved boolean NOT NULL DEFAULT true; CREATE TABLE inn (id bigint)`, more: "inn.id road.paved"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStore(t)
			invite(t, s, "Salem")
			invite(t, s, "Beverly")
			if _, err := s.JoinRoad(t.Context(), "Salem", "Beverly"); err != nil {
				t.Fatal(err)
			}
			before, right := load(t, s), columns(t, s.pool)
			execAll(t, s.pool, tc.other)
			other := columns(t, s.pool)
			isRefused(t, s.pool, s.stateDir)
			if got := columns(t, s.pool); got != other {
				t.Errorf("the command changed the tables from %s to %s", other, got)
			}
			if _, err := SetUp(t.Context(), s.pool, s.stateDir); err != nil {
				t.Fatal(err)
			}
			got := columns(t, s.pool)
			for more := range strings.FieldsSeq(tc.more) { // what a newer version has made stays
				if !strings.Contains(got, more) {
					t.Errorf("%s is gone", more)
				}
				got = strings.Replace(got, more+" ", "", 1)
			}
			if got != right {
				t.Errorf("the tables are %s, want %s", got, right)
			}
			after, err := OpenStore(t.Context(), s.pool, s.stateDir)
			if err != nil {
				t.Fatal(err)
			}
			if a := load(t, after); a.Stamp != before.Stamp || a.CodeSecret != before.CodeSecret || len(a.Roads) != 1 || validKeys(t, after) != "Beverly Salem" {
				t.Errorf("after the setup %+v, before it %+v", a, before)
			}
		})
	}
}

func TestTwoStartsAtOnce(t *testing.T) {
	t.Parallel()
	dsn, dir := pgtest.Database(t), t.TempDir()
	var wg sync.WaitGroup
	secrets := make([]string, 6)
	for i := range secrets {
		pool := newPool(t, dsn)
		wg.Go(func() {
			s, err := SetUp(t.Context(), pool, dir)
			if err != nil {
				t.Error(err)
				return
			}
			tables, err := s.Load(t.Context())
			if err != nil {
				t.Error(err)
			}
			secrets[i] = tables.CodeSecret
		})
	}
	wg.Wait()
	for _, secret := range secrets {
		if secret == "" || secret != secrets[0] {
			t.Errorf("the secrets of the codes differ: %d", len(secrets))
		}
	}
}

// A start is killed in the middle of the setup. Nothing of it stays, and the next one does it.
func TestASetupThatIsCutOff(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	invite(t, s, "Salem")
	execAll(t, s.pool, `UPDATE state SET tables = 'old'; ALTER TABLE road DROP COLUMN by_signs; DROP TABLE declined`)
	old := columns(t, s.pool)

	// Somebody reads the villages, so the setup stops in its middle: road is done, village waits.
	reader, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback(context.Background())
	if _, err := reader.Exec(t.Context(), `LOCK TABLE village IN ACCESS SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	ctx, kill := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := SetUp(ctx, s.pool, s.stateDir)
		done <- err
	}()
	if has := lockedBy(t, s.pool, waitForLock(t, s.pool, "village")); !slices.Contains(has, "road") || !slices.Contains(has, "state") {
		t.Errorf("it is not in its middle: it has locked only %q", has)
	}
	kill()
	if err := <-done; err == nil {
		t.Fatal("it was not cut off")
	}
	if err := reader.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := columns(t, s.pool); got != old {
		t.Errorf("half a setup: %s, before it %s", got, old)
	}
	isRefused(t, s.pool, s.stateDir)
	if _, err := SetUp(t.Context(), s.pool, s.stateDir); err != nil {
		t.Fatal(err)
	}
	if got := validKeys(t, s); got != "Salem" {
		t.Errorf("valid keys: %q", got)
	}
}

// waitForLock waits until somebody waits for this table, or with "" for the lock of a setup.
// It returns the process of PostgreSQL that waits.
func waitForLock(t *testing.T, pool *pgxpool.Pool, table string) (pid int) {
	t.Helper()
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if err := pool.QueryRow(t.Context(), `SELECT coalesce(max(l.pid), 0) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE d.datname = current_database() AND NOT l.granted
			AND CASE $1 WHEN '' THEN l.locktype = 'advisory' ELSE l.relation = to_regclass($1) END`, table).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		if pid != 0 {
			return pid
		}
	}
	t.Fatalf("nobody waits for %q", table)
	return 0
}

// lockedBy is the tables that this process has locked in the way of a setup.
func lockedBy(t *testing.T, pool *pgxpool.Pool, pid int) (tables []string) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `SELECT coalesce(array_agg(DISTINCT c.relname::text), '{}')
		FROM pg_locks l JOIN pg_database d ON d.oid = l.database JOIN pg_class c ON c.oid = l.relation
		WHERE d.datname = current_database() AND c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace
		AND l.pid = $1 AND l.granted AND l.mode IN ('ShareLock', 'AccessExclusiveLock')`, pid).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	return tables
}

// A setup waits for a change that is on its way, and has nothing yet that the change can need.
func TestASetupLocksStateFirst(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	execAll(t, s.pool, `UPDATE state SET tables = 'old'`)
	change, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer change.Rollback(context.Background())
	if _, err := change.Exec(t.Context(), `SELECT stamp FROM state FOR UPDATE`); err != nil { // as Store.locked
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := SetUp(t.Context(), s.pool, s.stateDir)
		done <- err
	}()
	if has := lockedBy(t, s.pool, waitForLock(t, s.pool, "state")); len(has) != 0 {
		t.Errorf("it waits for state, and has locked %s", has)
	}
	if err := change.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// A command that comes in the middle of a setup waits for its end.
func TestACommandDuringASetup(t *testing.T) {
	t.Parallel()
	dsn, dir := pgtest.Database(t), t.TempDir()
	pool, other := newPool(t, dsn), newPool(t, dsn)
	setup, err := other.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Rollback(context.Background())
	if _, err := setup.Exec(t.Context(), `SELECT pg_advisory_xact_lock($1)`, setupLock); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.Exec(t.Context(), `UPDATE state SET tables = $1`, schemaMark); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := OpenStore(t.Context(), pool, dir)
		done <- err
	}()
	waitForLock(t, other, "")
	if err := setup.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// Neither a command nor a second start waits for what a busy service does with its tables.
func TestTablesThatAreRightAreNotLocked(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	invite(t, s, "Salem")
	busy, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Rollback(context.Background())
	// The locks of a transaction that has written into every table.
	if _, err := busy.Exec(t.Context(), `DO $$ DECLARE t text; BEGIN
		FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
			EXECUTE format('LOCK TABLE %I IN ROW EXCLUSIVE MODE', t);
		END LOOP; END $$; SELECT FROM state FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), patience)
	defer cancel()
	for name, open := range map[string]func(context.Context, *pgxpool.Pool, string) (*Store, error){"a command": OpenStore, "a start": SetUp} {
		if _, err := open(ctx, s.pool, s.stateDir); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A setup has to change the tables while commands work with them, as at the first start of a
// new version. One waits for the other, and never both.
func TestASetupBesideChanges(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	invite(t, s, "Salem")
	invite(t, s, "Beverly")
	stop := make(chan struct{})
	var wg, begun sync.WaitGroup
	for _, work := range []func() error{
		func() error { _, err := s.SetAddress(t.Context(), "Salem", "https://a.example.com"); return err },
		func() error { _, err := s.SetAddress(t.Context(), "Beverly", "https://b.example.com"); return err },
		func() error { _, err := s.Load(t.Context()); return err },
		func() error { _, err := s.History(t.Context(), 1<<40); return err },
	} {
		begun.Add(1)
		wg.Go(func() {
			begin := sync.OnceFunc(begun.Done)
			defer begin()
			for {
				select {
				case <-stop:
					return
				default:
				}
				if err := work(); err != nil {
					t.Error(err)
					return
				}
				begin()
			}
		})
	}
	begun.Wait()
	pool := newPool(t, s.pool.Config().ConnString())
	for range 60 {
		if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `UPDATE state SET tables = 'old'`)
			return err
		}); err != nil {
			t.Error(err)
		}
		if _, err := SetUp(t.Context(), pool, s.stateDir); err != nil {
			t.Error(err)
		}
	}
	close(stop)
	wg.Wait()
}
