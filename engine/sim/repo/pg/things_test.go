package pg

import "testing"

// beforeThings brings a database back to before LLM-1682, with actor_inventory, for the test of
// a migration that is older and names it.
func beforeThings(t *testing.T, f *integrationFixture) *integrationFixture {
	t.Helper()
	execAll(t, f, readMigrationsFile(t, "LLM-1682-things_down.sql"))
	return f
}

// runBeforeThings runs an older migration that names the old tables, in a test that is about
// something else.
func runBeforeThings(t *testing.T, f *integrationFixture, file string) {
	t.Helper()
	execAll(t, beforeThings(t, f), readMigrationsFile(t, file))
	afterThings(t, f)
}

// afterThings is the way forward again, for the engine of today.
func afterThings(t *testing.T, f *integrationFixture) {
	t.Helper()
	execAll(t, f, readMigrationsFile(t, "LLM-1682-things_up.sql"))
}
