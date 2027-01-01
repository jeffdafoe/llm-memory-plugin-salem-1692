package pg

// Integration smoke substrate for the v2 pg-impl repos (Slice 14).
//
// pgxmock (used by the *_test.go unit tests) matches SQL strings against
// expectations but never executes real Postgres. This file stands up a
// real, throwaway PostgreSQL via fergusstrange/embedded-postgres/v2 so the
// substrate semantics pgxmock can't validate — advisory locks, CHECK
// constraints, FK CASCADE, partial unique indexes, ON CONFLICT inference,
// array casts, nextval-in-Tx, gen-marker resulting state — get exercised
// against a genuine server.
//
// Schema setup mirrors production deploy (infrastructure/playbooks/deploy.yml):
// load the prod schema baseline migrations/schema.sql FIRST, then apply the
// post-baseline *_up.sql migrations on top, in ticket-number order
// (sortMigrations). This is the
// single source of truth — no parallel "test schema" file.
//
// Lazy startup: embedded-pg boots at most once per package process, on the
// first test that calls requireIntegration. `go test -short` skips all of
// it (and pays no startup cost), so unit-only runs stay fast.
//
// pgxmock is retained permanently for error-injection paths real pg can't
// easily reproduce (Tx commit failure, RowsAffected surfacing). The two
// layers are complementary, not redundant.

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

const (
	integrationTemplatePrefix = "salem_smoke_template_"
	integrationDBPrefix       = "salem_smoke_test_"
)

var (
	epgOnce    sync.Once
	epgErr     error
	epg        *embeddedpostgres.EmbeddedPostgres
	adminDSN   string // points at the server's default "postgres" db
	templateDB string // pre-migrated template cloned per test

	// adminPool makes and drops the test databases, on adminDSN. All tests share it:
	// a new connection costs a password handshake, which is slow under -race, and
	// there are hundreds of databases.
	adminPool *pgxpool.Pool
)

// requireIntegration skips under `go test -short`, otherwise lazily boots
// the embedded server and builds the migrated template database (once per
// package process). Call it at the top of every integration test.
func requireIntegration(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	epgOnce.Do(startEmbeddedPostgres)
	if epgErr != nil {
		t.Fatalf("start embedded postgres: %v", epgErr)
	}
}

// TestMain stops the embedded server after the package's tests finish, but
// only if a test actually started it (lazy: -short or unit-only runs never
// boot it, so there's nothing to stop). Close removes the instance's
// workspace and data with it.
//
// If the test process dies before this runs (panic, -timeout kill, Ctrl-C),
// v2's supervisor, a separate process that watches this one, stops postgres.
// The instance's workspace (about 70 MB under the OS temp directory) stays
// behind; only Close removes it, and OS temp cleanup reclaims it later.
// Each instance gets its own uniquely named workspace, so a leftover cannot
// block the next run. (v1 shared one extraction directory and erased it on
// every start, so an orphaned postgres holding a file open there wedged
// every later run.)
//
// eptest.Run is v2's TestMain helper, but it starts the server eagerly; the
// lazy start here keeps -short and unit-only runs free of it.
func TestMain(m *testing.M) {
	code := m.Run()
	if adminPool != nil {
		adminPool.Close()
	}
	if epg != nil {
		_ = epg.Close()
	}
	os.Exit(code)
}

func startEmbeddedPostgres() {
	// Target PostgreSQL 17 to match the production baseline dump
	// (migrations/schema.sql is pg_dump from prod 17.10, and uses pg17
	// features like the \restrict guard). v2's default is 18.
	//
	// Encoding UTF8 + Locale C: the Windows initdb default is WIN1252,
	// which can't store UTF-8 content the migrations carry (e.g. "→" in
	// comments). Prod is UTF8; the C locale pairs with any encoding and
	// avoids Windows locale-name quirks. Collation/locale parity is
	// explicitly out of scope for this smoke harness. (These are also v2's
	// defaults; they stay explicit because the harness depends on them.)
	//
	// Port(0) lets the server pick a free loopback port; ConnectionURL()
	// reports it after Start. No DataPath: the cluster lives in the
	// instance's workspace, so initdb runs fresh with these settings and
	// Close removes it.
	//
	// fsync and full_page_writes off: the server does not wait for the disk,
	// and this cluster is thrown away after the run. What a query, a lock, a
	// constraint, a commit or a rollback does is the same while the server
	// runs. The tests of an engine crash end the engine's work, and PostgreSQL
	// stays up. So nothing here can show what is left of the data after
	// PostgreSQL or the machine itself goes down: a test of that needs a server
	// of its own, with the default settings.
	cfg := embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V17).
		Port(0).
		Encoding("UTF8").
		Locale("C").
		StartParameters(map[string]string{"fsync": "off", "full_page_writes": "off"})
	epg = embeddedpostgres.NewDatabase(cfg)
	if err := epg.Start(); err != nil {
		// A failed Start cleans up its own workspace. TestMain skips a nil
		// epg, so there is nothing left for it to stop.
		epgErr = fmt.Errorf("embedded-postgres start: %w", err)
		epg = nil
		return
	}

	adminDSN = epg.ConnectionURL()
	var err error
	if adminPool, err = pgxpool.New(context.Background(), adminDSN); err != nil {
		epgErr = fmt.Errorf("admin pool: %w", err)
		return
	}

	templateDB = integrationTemplatePrefix + randomHex16()
	if err := createTemplate(context.Background(), templateDB); err != nil {
		epgErr = fmt.Errorf("build template database: %w", err)
		return
	}
}

// createTemplate creates an empty database, applies the full schema
// (baseline + post-baseline migrations) into it, and leaves it as the
// clone source. The pool is closed before returning so the template has
// no open connections (a precondition for CREATE DATABASE ... TEMPLATE).
func createTemplate(ctx context.Context, name string) error {
	admin, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		return fmt.Errorf("admin pool: %w", err)
	}
	defer admin.Close()

	if _, err := admin.Exec(ctx, "CREATE DATABASE "+quoteIdent(name)); err != nil {
		return fmt.Errorf("create template db: %w", err)
	}

	pool, err := pgxpool.New(ctx, dsnForDB(name))
	if err != nil {
		return fmt.Errorf("template pool: %w", err)
	}
	defer pool.Close()

	if err := applyAllMigrations(ctx, pool); err != nil {
		return err
	}
	return nil
}

// integrationFixture is one isolated test database cloned from the
// pre-migrated template.
type integrationFixture struct {
	Pool   *pgxpool.Pool
	DBName string
}

// newFixture clones a fresh database from the template (Postgres does a
// filesystem-level copy — far cheaper than re-running migrations) and
// returns a pool against it. The database is dropped on test cleanup.
func newFixture(t *testing.T) *integrationFixture {
	t.Helper()
	requireIntegration(t)
	return cloneDatabase(t, templateDB)
}

func cloneDatabase(t *testing.T, template string) *integrationFixture {
	t.Helper()

	dbName := integrationDBPrefix + randomHex16()
	ctx := t.Context()

	if _, err := adminPool.Exec(ctx,
		fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", quoteIdent(dbName), quoteIdent(template))+pgtest.CopyFiles); err != nil {
		t.Fatalf("clone test db: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsnForDB(dbName))
	if err != nil {
		t.Fatalf("test pool: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		dropDatabase(dbName)
	})
	return &integrationFixture{Pool: pool, DBName: dbName}
}

// dropDatabase removes a test database. Prefix-guarded: it refuses to drop
// anything not created by this harness, so a bug in name handling can't
// take out an unrelated database.
func dropDatabase(name string) {
	if !strings.HasPrefix(name, integrationDBPrefix) {
		return
	}
	// WITH (FORCE) terminates any lingering connections so the drop
	// doesn't hang on a leaked session.
	_, _ = adminPool.Exec(context.Background(), "DROP DATABASE IF EXISTS "+quoteIdent(name)+" WITH (FORCE)")
}

// applyAllMigrations applies the prod schema baseline, then every
// post-baseline *_up.sql migration in sorted (chronological) order.
func applyAllMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	dir, err := findMigrationsDir()
	if err != nil {
		return err
	}

	// Everything runs on ONE pinned connection. The baseline dump sets
	// `search_path = ''` (persistent, session-level) so its own
	// schema-qualified DDL is unambiguous — but that state leaks to
	// whatever connection runs next. If migrations rotated onto a pooled
	// connection that still had the empty search_path, their unqualified
	// table refs (ALTER TABLE pay_ledger ...) would fail with "relation
	// does not exist". Pinning one connection + resetting search_path
	// after the baseline avoids it. (Prod doesn't hit this: deploy loads
	// schema.sql via psql, then the migration runner connects fresh.)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire conn: %w", err)
	}
	defer conn.Release()

	if err := applyBaseline(ctx, conn, dir); err != nil {
		return err
	}

	// Post-baseline migrations, sorted by ticket number (sortMigrations).
	ups, err := upMigrations(dir)
	if err != nil {
		return err
	}
	return applyMigrationFiles(ctx, conn, dir, ups)
}

// applyBaseline loads migrations/schema.sql (prod pg_dump), without its psql
// meta-commands (\restrict / \unrestrict): those are psql client directives, not
// SQL, and the pgx wire protocol can't run them.
func applyBaseline(ctx context.Context, conn *pgxpool.Conn, dir string) error {
	baseline, err := os.ReadFile(filepath.Join(dir, "schema.sql"))
	if err != nil {
		return fmt.Errorf("read schema baseline: %w", err)
	}
	if _, err := conn.Exec(ctx, stripPsqlMetaCommands(string(baseline))); err != nil {
		return fmt.Errorf("apply schema baseline: %w", err)
	}

	// Restore a normal search_path so post-baseline migrations resolve
	// unqualified identifiers against public.
	if _, err := conn.Exec(ctx, "SET search_path TO public, pg_catalog"); err != nil {
		return fmt.Errorf("reset search_path: %w", err)
	}

	return nil
}

func applyMigrationFiles(ctx context.Context, conn *pgxpool.Conn, dir string, names []string) error {
	for _, name := range names {
		sqlBytes, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		if _, err := conn.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
	}
	return nil
}

// upMigrations returns the sorted list of *_up.sql filenames in dir — empty
// when the baseline has folded them all in (after a re-snapshot the migration
// files are deleted and schema.sql alone is the whole schema, LLM-43). The
// wrong-dir guard lives in applyAllMigrations' schema.sql read, which fails
// loudly if the dir is wrong or the baseline is missing, so an empty list here
// no longer needs to be treated as an error.
func upMigrations(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations dir: %w", err)
	}
	var ups []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_up.sql") {
			ups = append(ups, e.Name())
		}
	}
	if err := sortMigrations(ups); err != nil {
		return nil, err
	}
	return ups, nil
}

// migrationNameRE captures the ticket number of an LLM-<ticket>-<slug> name.
// The [^0-9] after the digits makes LLM-12x and LLM-123 different tickets.
// 1 to 9 digits, the same rule as deploy.yml: Atoi can't overflow, so both
// read every accepted name as the same number.
var migrationNameRE = regexp.MustCompile(`^LLM-([0-9]{1,9})[^0-9]`)

// sortMigrations puts migration file names in the order deploy.yml applies
// them ("Order migrations by ticket number"): by ticket number, then by name,
// byte by byte. A plain name sort put LLM-1042 before LLM-259, so a 4-digit
// migration ran before the older migrations it builds on (LLM-1042). The name
// tie-break keeps the same-ticket follow-up convention: LLM-675-shop-damage
// before LLM-675b-debris-heap, because '-' sorts before 'b'. A name with no
// LLM-<ticket> prefix is an error, as it is in deploy.yml.
func sortMigrations(names []string) error {
	ticket := make(map[string]int, len(names))
	for _, n := range names {
		m := migrationNameRE.FindStringSubmatch(n)
		if m == nil {
			return fmt.Errorf("migration %q is not named LLM-<ticket, 1-9 digits>-<slug>_up.sql", n)
		}
		// m[1] is 1 to 9 digits (the regexp), so Atoi cannot fail here.
		num, err := strconv.Atoi(m[1])
		if err != nil {
			return fmt.Errorf("migration %q: ticket number: %w", n, err)
		}
		ticket[n] = num
	}
	sort.Slice(names, func(i, j int) bool {
		if ticket[names[i]] != ticket[names[j]] {
			return ticket[names[i]] < ticket[names[j]]
		}
		return names[i] < names[j]
	})
	return nil
}

// stripPsqlMetaCommands removes lines that are psql backslash directives
// (e.g. \restrict, \unrestrict) which pg_dump 17+ emits but the pgx
// protocol cannot execute. Everything else is left byte-for-byte.
func stripPsqlMetaCommands(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	sc := bufio.NewScanner(strings.NewReader(s))
	sc.Buffer(make([]byte, 0, 1<<20), 1<<24) // tolerate long dump lines
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(strings.TrimSpace(line), `\`) {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// findMigrationsDir locates the repo's migrations/ directory by walking up
// from the package's folder, where go test runs a test, until a sibling
// "migrations" dir is found. Not from runtime.Caller: that is the path where
// the test was built, and tools/go-test-wsl.sh builds on Windows and runs in WSL.
func findMigrationsDir() (string, error) {
	start, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := start
	for {
		candidate := filepath.Join(dir, "migrations")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("migrations dir not found walking up from %s", start)
		}
		dir = parent
	}
}

// dsnForDB returns the admin DSN with its database path swapped to name.
// Parsed via net/url rather than string replacement so it's robust to the
// shape of the DSN.
func dsnForDB(name string) string {
	u, err := url.Parse(adminDSN)
	if err != nil {
		// adminDSN is built by us and always valid; fall back defensively.
		return adminDSN
	}
	u.Path = "/" + name
	// ConnectionURL sets an escaped path; clear it so String() encodes the
	// new Path instead of keeping the old database name.
	u.RawPath = ""
	return u.String()
}

// quoteIdent safely quotes a SQL identifier for interpolation into
// CREATE/DROP DATABASE (which can't be parameterized). Generated names are
// already restricted to [a-z0-9_], so this is belt-and-suspenders.
func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func randomHex16() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failure is catastrophic and not expected; panic in
		// test-support code is acceptable.
		panic(fmt.Sprintf("randomHex16: %v", err))
	}
	return hex.EncodeToString(b[:])
}
