package pg

import (
	"slices"
	"testing"
)

// The camp, the burying ground, the cider yard (LLM-1561) and the sawmill (LLM-1528) are the sets under the editor's SCENES, in a new
// install as in the live village, and every other category stays a top heading
// (LLM-1572).
func TestCategoryGroupMigration_Integration(t *testing.T) {
	f := newInstall(t)
	groups := func() []string {
		t.Helper()
		return column(t, f, `SELECT DISTINCT category_group || ' > ' || category FROM asset WHERE category_group IS NOT NULL ORDER BY 1`)
	}
	want := []string{"scenes > burying-ground", "scenes > camp", "scenes > cider-mill", "scenes > sawmill"}
	if got := groups(); !slices.Equal(got, want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
	// The group is on each asset, so a migration that adds one to a grouped category must
	// set it too: else the editor has that category twice, inside the group and on top.
	if split := column(t, f, `SELECT category FROM asset GROUP BY category HAVING count(DISTINCT COALESCE(category_group, '')) > 1`); len(split) > 0 {
		t.Errorf("categories with assets in more than one place: %v", split)
	}

	// A rerun leaves a group that somebody set.
	up, down := readMigrationsFile(t, "LLM-1572-category-group_up.sql"), readMigrationsFile(t, "LLM-1572-category-group_down.sql")
	execAll(t, f, `UPDATE asset SET category_group = 'outdoors' WHERE category = 'camp'`, up)
	if got, want := groups(), []string{"outdoors > camp", "scenes > burying-ground", "scenes > cider-mill", "scenes > sawmill"}; !slices.Equal(got, want) {
		t.Errorf("after a rerun: groups = %v, want %v", got, want)
	}

	// The down can run twice, and the up after it gives its own two groups again: a
	// later set's group comes from the migration that adds the set.
	execAll(t, f, down, down)
	if left := column(t, f, `SELECT column_name FROM information_schema.columns WHERE table_name = 'asset' AND column_name = 'category_group'`); len(left) > 0 {
		t.Error("the down leaves the column")
	}
	execAll(t, f, up)
	if got, want := groups(), want[:2]; !slices.Equal(got, want) {
		t.Errorf("after down and up: groups = %v, want %v", got, want)
	}
}
