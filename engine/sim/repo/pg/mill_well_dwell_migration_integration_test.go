package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMillWellThirstDwellMigration_Integration (LLM-1051): the up gives the
// mill well's thirst row and the Well (Bucket) thirst default the town well's
// dwell (-1 every 2 minutes) and changes no other row. The fixture migrates an
// EMPTY database, where neither id exists, so this seeds a small world and
// replays the up and down over it.
func TestMillWellThirstDwellMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	// One connection throughout, so a refused migration's aborted transaction
	// is rolled back on the connection that holds it.
	conn, err := f.Pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer conn.Release()
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(b)
	}
	up := read("LLM-1051-mill-well-thirst-dwell_up.sql")
	down := read("LLM-1051-mill-well-thirst-dwell_down.sql")
	exec := func(label, sql string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	refuse := func(label, want string) {
		t.Helper()
		_, err := conn.Exec(ctx, up)
		_, _ = conn.Exec(ctx, "ROLLBACK")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want one naming %q", label, err, want)
		}
	}
	str := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := conn.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}

	const (
		millWell    = "79bdbf96-b939-4216-8b99-de26e63e907b"
		bucketWell  = "afc2110d-e882-461b-91c5-abb363a76476"
		townWell    = "019d79ef-d9df-73d7-967a-dc202ceaf624"
		roofedWell  = "64b37a3f-0000-4000-8000-000000001051"
		otherBucket = "11111111-1051-4000-8000-000000000001"
	)

	// millThirst and bucketDefault render the policy columns of the two rows
	// the migration may change. millKeep renders the mill row's columns the
	// migration must keep (id, checkpoint generation, regen anchor, burst,
	// supply).
	millThirst := func() string {
		return str(`SELECT concat_ws('|', amount, available_quantity, max_quantity, refresh_mode,
		                   refresh_period_hours, dwell_amount, dwell_period_minutes, gather_item)
		              FROM object_refresh WHERE object_id = $1 AND attribute = 'thirst'`, millWell)
	}
	millKeep := func() string {
		return str(`SELECT concat_ws('|', id, snapshot_gen, last_refresh_at, amount, available_quantity,
		                   max_quantity, refresh_mode, refresh_period_hours, gather_item)
		              FROM object_refresh WHERE object_id = $1 AND attribute = 'thirst'`, millWell)
	}
	bucketDefault := func() string {
		return str(`SELECT coalesce(max(concat_ws('|', amount, available_quantity, max_quantity, refresh_mode,
		                   refresh_period_hours, dwell_amount, dwell_period_minutes, gather_item)), 'none')
		              FROM asset_refresh_default WHERE asset_id = $1 AND attribute = 'thirst'`, bucketWell)
	}
	bucketDefaultID := func() string {
		return str(`SELECT coalesce(max(id)::text, 'none') FROM asset_refresh_default
		             WHERE asset_id = $1 AND attribute = 'thirst'`, bucketWell)
	}
	// others renders every row the migration must never change, with every
	// column: every object_refresh row but the mill well's thirst row (the
	// yield row included), and every asset default but the bucket well's
	// thirst row.
	others := func() string {
		return str(`SELECT coalesce(string_agg(r, E'\n' ORDER BY r), '') FROM (
		    SELECT concat_ws('|', 'obj', id, object_id, attribute, amount, available_quantity, max_quantity,
		                     refresh_mode, refresh_period_hours, last_refresh_at, dwell_amount,
		                     dwell_period_minutes, snapshot_gen, gather_item) AS r
		      FROM object_refresh
		     WHERE NOT (object_id = $1 AND attribute IS NOT DISTINCT FROM 'thirst')
		    UNION ALL
		    SELECT concat_ws('|', 'def', id, asset_id, attribute, amount, available_quantity, max_quantity,
		                     refresh_mode, refresh_period_hours, dwell_amount, dwell_period_minutes, gather_item)
		      FROM asset_refresh_default
		     WHERE NOT (asset_id = $2 AND attribute IS NOT DISTINCT FROM 'thirst')) s`, millWell, bucketWell)
	}

	// An empty database: nothing to change, and no error.
	exec("up on empty", up)
	exec("down on empty", down)
	if got := bucketDefault(); got != "none" {
		t.Errorf("up on empty wrote a default: %s", got)
	}

	// The world as the live read showed it (2026-11-30): the mill well has a
	// burst-only thirst row and the water yield row; the town well has the
	// dwell; a second bucket well is burst-only and is not in scope.
	exec("thirst need", `INSERT INTO refresh_attribute (name, display_label) VALUES ('thirst', 'Thirst')
	        ON CONFLICT (name) DO NOTHING`)
	exec("assets", `INSERT INTO asset (id, name, category) VALUES
	        ($1, 'Well (Bucket)', 'prop'), ($2, 'Well (Roofed)', 'prop')`, bucketWell, roofedWell)
	exec("objects", `INSERT INTO village_object (id, x, y, asset_id) VALUES
	        ($1, 0, 0, $4), ($2, 5, 5, $5), ($3, 9, 9, $4)`, millWell, townWell, otherBucket, bucketWell, roofedWell)
	exec("refresh rows", `INSERT INTO object_refresh
	        (object_id, attribute, amount, available_quantity, max_quantity, refresh_mode,
	         refresh_period_hours, last_refresh_at, dwell_amount, dwell_period_minutes, snapshot_gen, gather_item) VALUES
	        ($1, 'thirst', -8, NULL, NULL, 'continuous', NULL, '2026-11-30 11:00:00+00', NULL, NULL, 7, NULL),
	        ($1, NULL, 0, 20, 20, 'periodic', 2, '2026-11-30 12:00:00+00', NULL, NULL, 7, 'water'),
	        ($2, 'thirst', -8, NULL, NULL, 'continuous', NULL, NULL, -1, 2, 7, NULL),
	        ($2, NULL, 0, 20, 20, 'periodic', 6, NULL, NULL, NULL, 7, 'water'),
	        ($3, 'thirst', -8, NULL, NULL, 'continuous', NULL, NULL, NULL, NULL, 7, NULL)`,
		millWell, townWell, otherBucket)
	exec("other defaults", `INSERT INTO asset_refresh_default
	        (asset_id, attribute, amount, available_quantity, max_quantity, refresh_mode,
	         refresh_period_hours, gather_item) VALUES
	        ($1, NULL, 0, 20, 20, 'periodic', 2, 'water'),
	        ($2, 'thirst', -8, NULL, NULL, 'continuous', NULL, NULL)`, bucketWell, roofedWell)
	before := others()
	keep := millKeep()

	const dwelt = "-8|continuous|-1|2"
	const burst = "-8|continuous"

	// Atomicity: a failure in the default write rolls back the object update
	// made before it in the same transaction.
	exec("block default", `ALTER TABLE asset_refresh_default
	        ADD CONSTRAINT llm1051_block CHECK (dwell_amount IS DISTINCT FROM -1) NOT VALID`)
	refuse("default write fails", "llm1051_block")
	if got := millThirst(); got != burst {
		t.Errorf("mill thirst after a failed default write = %q, want %q (rolled back)", got, burst)
	}
	exec("unblock default", `ALTER TABLE asset_refresh_default DROP CONSTRAINT llm1051_block`)

	// Case 1: the bucket asset has no thirst default. The up adds one, copied
	// from the mill well's row.
	exec("up", up)
	if got := millThirst(); got != dwelt {
		t.Errorf("mill thirst after up = %q, want %q", got, dwelt)
	}
	if got := millKeep(); got != keep {
		t.Errorf("up changed kept mill columns: %q, want %q", got, keep)
	}
	if got := bucketDefault(); got != dwelt {
		t.Errorf("bucket default after up = %q, want %q", got, dwelt)
	}
	if got := others(); got != before {
		t.Errorf("up changed other rows:\nbefore:\n%s\nafter:\n%s", before, got)
	}

	exec("rerun", up)
	if millThirst() != dwelt || millKeep() != keep || bucketDefault() != dwelt || others() != before {
		t.Error("rerun did not converge on the same rows")
	}

	exec("down", down)
	if got := millThirst(); got != burst {
		t.Errorf("mill thirst after down = %q, want %q", got, burst)
	}
	if got := bucketDefault(); got != burst {
		t.Errorf("bucket default after down = %q, want %q (kept, without its dwell)", got, burst)
	}
	if millKeep() != keep || others() != before {
		t.Error("down changed rows it must keep")
	}
	exec("down rerun", down)
	if millThirst() != burst || millKeep() != keep || bucketDefault() != burst || others() != before {
		t.Error("down rerun changed rows")
	}

	exec("up again", up)
	if millThirst() != dwelt || millKeep() != keep || bucketDefault() != dwelt || others() != before {
		t.Error("up after down did not restore the dwell")
	}

	// Case 2: the bucket asset has a different thirst default of its own
	// (another burst, a finite supply, another dwell). The up replaces it with
	// the mill well's row and keeps its id.
	exec("authored default", `UPDATE asset_refresh_default
	        SET amount = -6, available_quantity = 30, max_quantity = 30,
	            dwell_amount = -2, dwell_period_minutes = 5
	      WHERE asset_id = $1 AND attribute = 'thirst'`, bucketWell)
	defaultID := bucketDefaultID()
	exec("up over authored", up)
	if got := bucketDefault(); got != dwelt {
		t.Errorf("authored default after up = %q, want %q (the mill well's row)", got, dwelt)
	}
	if got := bucketDefaultID(); got != defaultID {
		t.Errorf("authored default id = %s, want %s (updated in place)", got, defaultID)
	}

	// A dwell set by hand after the up is not the up's, so the down keeps it.
	exec("hand dwell", `UPDATE object_refresh SET dwell_amount = -2, dwell_period_minutes = 5
	      WHERE object_id = $1 AND attribute = 'thirst'`, millWell)
	exec("down over hand dwell", down)
	if got, want := millThirst(), "-8|continuous|-2|5"; got != want {
		t.Errorf("down over a hand dwell = %q, want %q (kept)", got, want)
	}
	if got := bucketDefault(); got != burst {
		t.Errorf("bucket default after down = %q, want %q", got, burst)
	}
	exec("clear hand dwell", `UPDATE object_refresh SET dwell_amount = NULL, dwell_period_minutes = NULL
	      WHERE object_id = $1 AND attribute = 'thirst'`, millWell)

	// Case 3: a finite, partly drawn thirst row. The object keeps its stock;
	// the default copy starts full.
	exec("finite thirst", `UPDATE object_refresh SET available_quantity = 5, max_quantity = 10
	      WHERE object_id = $1 AND attribute = 'thirst'`, millWell)
	exec("up over finite", up)
	if got, want := millThirst(), "-8|5|10|continuous|-1|2"; got != want {
		t.Errorf("finite mill thirst after up = %q, want %q (stock kept)", got, want)
	}
	if got, want := bucketDefault(), "-8|10|10|continuous|-1|2"; got != want {
		t.Errorf("default from a finite row = %q, want %q (seeded full)", got, want)
	}
	exec("down over finite", down)
	exec("infinite thirst", `UPDATE object_refresh SET available_quantity = NULL, max_quantity = NULL
	      WHERE object_id = $1 AND attribute = 'thirst'`, millWell)
	exec("infinite default", `UPDATE asset_refresh_default SET available_quantity = NULL, max_quantity = NULL
	      WHERE asset_id = $1 AND attribute = 'thirst'`, bucketWell)

	// Refusals: the id is another asset or none, or it has no thirst row.
	exec("wrong asset", `UPDATE village_object SET asset_id = $1 WHERE id = $2`, roofedWell, millWell)
	refuse("object not a bucket well", "stale id")
	exec("no asset", `UPDATE village_object SET asset_id = NULL WHERE id = $1`, millWell)
	refuse("object with no asset", "stale id")
	exec("restore asset", `UPDATE village_object SET asset_id = $1 WHERE id = $2`, bucketWell, millWell)
	exec("drop thirst", `DELETE FROM object_refresh WHERE object_id = $1 AND attribute = 'thirst'`, millWell)
	refuse("no thirst row", "no thirst refresh row")
	if got := bucketDefault(); got != burst {
		t.Errorf("a refused up changed the default: %q", got)
	}
	// Where the up refuses (no thirst row), the down leaves a -1/2 default alone.
	exec("dwell default for refused", `UPDATE asset_refresh_default SET dwell_amount = -1, dwell_period_minutes = 2
	      WHERE asset_id = $1 AND attribute = 'thirst'`, bucketWell)
	exec("down without thirst row", down)
	if got := bucketDefault(); got != dwelt {
		t.Errorf("down without a mill thirst row changed the default: %q, want %q", got, dwelt)
	}
	exec("thirst back", `INSERT INTO object_refresh (object_id, attribute, amount) VALUES ($1, 'thirst', -8)`, millWell)

	// The object is gone, the asset stays, its default has the dwell: neither
	// the up nor the down touches the default.
	exec("dwell default", `UPDATE asset_refresh_default SET dwell_amount = -1, dwell_period_minutes = 2
	      WHERE asset_id = $1 AND attribute = 'thirst'`, bucketWell)
	exec("drop object", `DELETE FROM village_object WHERE id = $1`, millWell)
	exec("up without object", up)
	exec("down without object", down)
	if got := bucketDefault(); got != dwelt {
		t.Errorf("up/down without the object changed the default: %q, want %q", got, dwelt)
	}

	// The object is back, the asset is gone: nothing changes and no error.
	// (No FK ties village_object.asset_id to asset.)
	exec("object back", `INSERT INTO village_object (id, x, y, asset_id) VALUES ($1, 0, 0, $2)`, millWell, bucketWell)
	exec("thirst again", `INSERT INTO object_refresh (object_id, attribute, amount) VALUES ($1, 'thirst', -8)`, millWell)
	exec("drop asset", `DELETE FROM asset WHERE id = $1`, bucketWell)
	exec("up without asset", up)
	if got := millThirst(); got != burst {
		t.Errorf("up without the asset changed the mill well: %q", got)
	}
	// A stale object id fails even when the asset is gone too.
	exec("no asset, null id", `UPDATE village_object SET asset_id = NULL WHERE id = $1`, millWell)
	refuse("asset gone and object with no asset", "stale id")
}
