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
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}
	once.Do(func() {
		// The version of our server. It does not wait for the disk, because the data is
		// thrown away: see repo/pg/integration_test.go.
		db := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
			Version(embeddedpostgres.V17).Port(0).Encoding("UTF8").Locale("C").
			StartParameters(map[string]string{"fsync": "off", "full_page_writes": "off"}))
		if startErr = db.Start(); startErr == nil {
			server = db
		}
	})
	if startErr != nil {
		t.Fatalf("start PostgreSQL: %v", startErr)
	}
	name := fmt.Sprintf("test_%d", count.Add(1))
	Exec(t, server.ConnectionURL(), "CREATE DATABASE "+name)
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
