// Package pgtest gives a test an empty database in a real PostgreSQL that runs only while
// the tests of the package run. A package that uses it needs
//
//	func TestMain(m *testing.M) { os.Exit(pgtest.Run(m)) }
//
// The integration tests of repo/pg have a server of their own, with a village in it.
package pgtest

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres/v2"
	"github.com/jackc/pgx/v5"
)

var (
	once     sync.Once
	server   *embeddedpostgres.EmbeddedPostgres
	startErr error
	count    atomic.Int64

	filledMu sync.Mutex
	filled   = map[string]bool{}
)

// Run runs the tests, and stops the server if one of them started it.
func Run(m *testing.M) int {
	code := m.Run()
	if server != nil {
		_ = server.Close()
	}
	return code
}

// Database returns the address of a new, empty database. It skips the test in -short mode.
func Database(t testing.TB) string {
	t.Helper()
	start(t)
	return newDatabase(t, "")
}

// CopyFiles goes at the end of a CREATE DATABASE with a TEMPLATE. PostgreSQL then copies the
// files of the template. As it is, it writes each page of it to the log too, which took four
// times as long here.
const CopyFiles = " STRATEGY FILE_COPY"

// Copy returns the address of a new database that is a copy of the one called name. The first
// test that asks for that name makes it with fill, and it stays until the server stops. So the
// tests of a package share the work of a slow fill, and none sees what another one writes. Like
// Database, it skips the test in -short mode.
func Copy(t testing.TB, name string, fill func(dsn string)) string {
	t.Helper()
	start(t)
	makeOnce(t, name, fill)
	return newDatabase(t, " TEMPLATE "+name+CopyFiles)
}

// makeOnce makes the database that Copy copies. A sync.Once would count a fill that failed as
// done, and all later tests would get half a database. With this lock, the next test tries again.
func makeOnce(t testing.TB, name string, fill func(dsn string)) {
	t.Helper()
	filledMu.Lock()
	defer filledMu.Unlock() // also when fill ends the test with t.Fatal
	if filled[name] {
		return
	}
	Exec(t, server.ConnectionURL(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	Exec(t, server.ConnectionURL(), "CREATE DATABASE "+name)
	fill(Address(t, name))
	filled[name] = true
}

// start starts the server for the first test that needs it.
func start(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}
	once.Do(func() {
		// The version of our server. It does not wait for the disk, because the data is
		// thrown away: see repo/pg/integration_test.go.
		db := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
			Version(embeddedpostgres.V17).Port(0).Encoding("UTF8").Locale("C").
			StartParameters(map[string]string{
				"fsync": "off", "full_page_writes": "off",
				// PostgreSQL's own limit is 100. go test runs as many tests at once as there
				// are processors, and with 16 the tests of the engine needed more than that.
				"max_connections": "400",
			}))
		if startErr = db.Start(); startErr == nil {
			server = db
		}
	})
	if startErr != nil {
		t.Fatalf("start PostgreSQL: %v", startErr)
	}
}

// newDatabase makes a database for one test. from is empty, or a TEMPLATE clause.
func newDatabase(t testing.TB, from string) string {
	t.Helper()
	name := fmt.Sprintf("test_%d", count.Add(1))
	Exec(t, server.ConnectionURL(), "CREATE DATABASE "+name+from)
	t.Cleanup(func() { Exec(t, server.ConnectionURL(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)") })
	return Address(t, name)
}

// Address is the address of the database with this name.
func Address(t testing.TB, name string) string {
	t.Helper()
	u, err := url.Parse(server.ConnectionURL())
	if err != nil {
		t.Fatal(err)
	}
	u.Path, u.RawPath = "/"+name, ""
	return u.String()
}

// Exec runs one statement on a connection of its own.
func Exec(t testing.TB, dsn, sql string) {
	t.Helper()
	ctx := context.Background() // t.Context() has ended when a cleanup runs
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}
