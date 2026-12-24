package pg

import (
	"slices"
	"testing"
)

// The camp and the burying ground are the two sets under the editor's SCENES, in a new
// install as in the live village, and every other category stays a top heading
// (LLM-1572).
func TestCategoryGroupMigration_Integration(t *testing.T) {
	f := newInstall(t)
	groups := func() []string {
		t.Helper()
		return column(t, f, `SELECT DISTINCT category_group || ' > ' || category FROM asset WHERE category_group IS NOT NULL ORDER BY 1`)
	}
	want := []string{"scenes > burying-ground", "scenes > camp"}
	if got := groups(); !slices.Equal(got, want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
	if left := column(t, f, `SELECT name FROM asset WHERE category IN ('burying-ground', 'camp') AND category_group IS NULL`); len(left) > 0 {
		t.Errorf("not under scenes: %v", left)
	}

	// A rerun leaves a group that somebody set.
	up, down := readMigrationsFile(t, "LLM-1572-category-group_up.sql"), readMigrationsFile(t, "LLM-1572-category-group_down.sql")
	execAll(t, f, `UPDATE asset SET category_group = 'outdoors' WHERE category = 'camp'`, up)
	if got, want := groups(), []string{"outdoors > camp", "scenes > burying-ground"}; !slices.Equal(got, want) {
		t.Errorf("after a rerun: groups = %v, want %v", got, want)
	}

	// The down can run twice, and the up after it gives the same groups again.
	execAll(t, f, down, down, up)
	if got := groups(); !slices.Equal(got, want) {
		t.Errorf("after down and up: groups = %v, want %v", got, want)
	}
}
