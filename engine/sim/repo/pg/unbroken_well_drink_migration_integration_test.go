package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestUnbrokenWellDrinkMigration_Integration (LLM-1694): the up takes the thirst
// dwell, and the credits held for it, from the wells and the two well assets. A
// rest spot, a thirst dwell at something that is no well, and a meal stay.
func TestUnbrokenWellDrinkMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	exec := func(label, sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	run := func(name string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		exec(name, string(b))
	}
	const (
		up      = "LLM-1694-unbroken-well-drink_up.sql"
		down    = "LLM-1694-unbroken-well-drink_down.sql"
		bucket  = "afc2110d-e882-461b-91c5-abb363a76476"
		roofed  = "64b37a3f-8b77-4083-bee9-37fe197b8270"
		tree    = "11111111-1694-4000-8000-000000000001"
		well    = "11111111-1694-4000-8000-000000000002"
		trough  = "11111111-1694-4000-8000-000000000003"
		shade   = "11111111-1694-4000-8000-000000000004"
		drinker = "11111111-1694-4000-8000-000000000005"
	)
	exec("needs", `INSERT INTO refresh_attribute (name, display_label) VALUES
	        ('thirst', 'Thirst'), ('tiredness', 'Tiredness'), ('hunger', 'Hunger') ON CONFLICT (name) DO NOTHING`)
	exec("assets", `INSERT INTO asset (id, name, category) VALUES
	        ($1, 'Well (Bucket)', 'prop'), ($2, 'Well (Roofed)', 'prop'), ($3, 'Tree', 'prop')
	        ON CONFLICT (id) DO NOTHING`, bucket, roofed, tree)
	exec("objects", `INSERT INTO village_object (id, x, y, asset_id, tags) VALUES
	        ($1, 0, 0, $4, '{well}'), ($2, 5, 5, $5, '{}'), ($3, 9, 9, $5, '{}')`, well, trough, shade, bucket, tree)
	exec("rows", `INSERT INTO object_refresh
	        (object_id, attribute, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours,
	         dwell_amount, dwell_period_minutes, gather_item) VALUES
	        ($1, 'thirst', -8, NULL, NULL, 'continuous', NULL, -1, 2, NULL),
	        ($1, NULL, 0, 20, 20, 'periodic', 2, NULL, NULL, 'water'),
	        ($2, 'thirst', -4, NULL, NULL, 'continuous', NULL, -1, 5, NULL),
	        ($3, 'tiredness', -1, NULL, NULL, 'continuous', NULL, -1, 10, NULL)`, well, trough, shade)
	exec("no defaults yet", `DELETE FROM asset_refresh_default WHERE asset_id IN ($1, $2, $3)`, bucket, roofed, tree)
	exec("defaults", `INSERT INTO asset_refresh_default
	        (asset_id, attribute, amount, refresh_mode, dwell_amount, dwell_period_minutes) VALUES
	        ($1, 'thirst', -8, 'continuous', -1, 2), ($2, 'thirst', -8, 'continuous', -1, 2),
	        ($3, 'tiredness', -1, 'continuous', -1, 10)`, bucket, roofed, tree)
	exec("actor", `INSERT INTO actor (id, display_name, current_x, current_y) VALUES ($1, 'Drinker', 0, 0)`, drinker)
	exec("credits", `INSERT INTO actor_dwell_credit
	        (actor_id, object_id, attribute, source, last_credited_at, remaining_ticks, dwell_delta, dwell_period_minutes) VALUES
	        ($1, $2, 'thirst', 'object', now(), NULL, -1, 2),
	        ($1, $3, 'thirst', 'object', now(), NULL, -1, 5),
	        ($1, $4, 'tiredness', 'object', now(), NULL, -1, 10),
	        ($1, $2, 'hunger', 'item', now(), 3, -1, 2)`, drinker, well, trough, shade)

	str := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	rows := func() string {
		return str(`SELECT string_agg(concat_ws(' ', vo.tags::text, coalesce(r.attribute, r.gather_item), r.amount,
		                     r.max_quantity, r.dwell_amount, r.dwell_period_minutes), '; ' ORDER BY r.object_id, r.amount)
		              FROM object_refresh r JOIN village_object vo ON vo.id = r.object_id
		             WHERE r.object_id IN ($1, $2, $3)`, well, trough, shade)
	}
	defaults := func() string {
		return str(`SELECT string_agg(concat_ws(' ', a.name, d.attribute, d.amount, d.dwell_amount, d.dwell_period_minutes), '; ' ORDER BY a.name)
		              FROM asset_refresh_default d JOIN asset a ON a.id = d.asset_id WHERE d.asset_id IN ($1, $2, $3)`, bucket, roofed, tree)
	}
	credits := func() string {
		return str(`SELECT string_agg(concat_ws(' ', attribute, source, dwell_period_minutes), '; ' ORDER BY attribute, dwell_period_minutes)
		              FROM actor_dwell_credit WHERE actor_id = $1`, drinker)
	}
	check := func(label, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s:\n got %s\nwant %s", label, got, want)
		}
	}

	const others = "{} thirst -4 -1 5; {} tiredness -1 -1 10"
	for _, label := range []string{"up", "up again"} {
		run(up)
		check(label+", rows", rows(), "{well} thirst -8; {well} water 0 20; "+others)
		check(label+", defaults", defaults(), "Tree tiredness -1 -1 10; Well (Bucket) thirst -8; Well (Roofed) thirst -8")
		check(label+", credits", credits(), "hunger item 2; thirst object 5; tiredness object 10")
	}
	run(down)
	check("down, rows", rows(), "{well} thirst -8 -1 2; {well} water 0 20; "+others)
	check("down, defaults", defaults(), "Tree tiredness -1 -1 10; Well (Bucket) thirst -8 -1 2; Well (Roofed) thirst -8 -1 2")
}
