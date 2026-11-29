package pg

import (
	"reflect"
	"testing"
)

// TestSortMigrations pins the migration apply order (LLM-1042): ticket
// number first, so a 4-digit ticket sorts after the 2- and 3-digit ones,
// then the name, so a same-ticket "b" follow-up sorts after its base.
// deploy.yml's "Order migrations by ticket number" must give the same order.
func TestSortMigrations(t *testing.T) {
	names := []string{
		"LLM-1042-snapshot-hot-updates_up.sql",
		"LLM-675b-debris-heap_up.sql",
		"LLM-968q-painted-debris_up.sql",
		"LLM-108-wild-berry-regrow_up.sql",
		"LLM-675-shop-damage_up.sql",
		"LLM-1005-actor-farm-tools-worn_up.sql",
		"LLM-19-door-note_up.sql",
		"LLM-259-labor-contract-persistence_up.sql",
		"LLM-968o-painted-wood_up.sql",
		// Width boundary: compared as integers, 8 digits sorts before 9.
		"LLM-999999999-max-ticket_up.sql",
		"LLM-100000000-nine-digits_up.sql",
		"LLM-99999999-eight-digits_up.sql",
	}
	want := []string{
		"LLM-19-door-note_up.sql",
		"LLM-108-wild-berry-regrow_up.sql",
		"LLM-259-labor-contract-persistence_up.sql",
		"LLM-675-shop-damage_up.sql",
		"LLM-675b-debris-heap_up.sql",
		"LLM-968o-painted-wood_up.sql",
		"LLM-968q-painted-debris_up.sql",
		"LLM-1005-actor-farm-tools-worn_up.sql",
		"LLM-1042-snapshot-hot-updates_up.sql",
		"LLM-99999999-eight-digits_up.sql",
		"LLM-100000000-nine-digits_up.sql",
		"LLM-999999999-max-ticket_up.sql",
	}
	if err := sortMigrations(names); err != nil {
		t.Fatalf("sortMigrations: %v", err)
	}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("order:\n got %v\nwant %v", names, want)
	}
}

// TestSortMigrationsEmpty checks an empty list is fine (schema.sql alone).
func TestSortMigrationsEmpty(t *testing.T) {
	if err := sortMigrations(nil); err != nil {
		t.Fatalf("sortMigrations(nil): %v", err)
	}
}

// TestSortMigrationsRejectsUnnumberedName checks that a file with no
// LLM-<ticket> prefix fails instead of landing at an arbitrary place.
func TestSortMigrationsRejectsUnnumberedName(t *testing.T) {
	for _, bad := range []string{"ZBBS-12-old_up.sql", "LLM-x-typo_up.sql", "llm-12-lowercase_up.sql", "LLM-1000000000-ten-digits_up.sql"} {
		if err := sortMigrations([]string{"LLM-1-first_up.sql", bad}); err == nil {
			t.Errorf("sortMigrations accepted %q", bad)
		}
	}
}
