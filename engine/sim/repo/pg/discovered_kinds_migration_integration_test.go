package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRemoveDiscoveredKindsMigration_Integration (LLM-1043): the up deletes
// every 'unknown'-category item_kind, closes a legacy pending 'room' offer,
// repoints the 'room' ledger history to nights_stay, and leaves authored kinds
// alone. It refuses while a 'room' row is an open Order, and while any other
// non-cascading FK — including one on a table it has never heard of — still
// references a minted kind. A rerun is a no-op.
func TestRemoveDiscoveredKindsMigration_Integration(t *testing.T) {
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
	b, err := os.ReadFile(filepath.Join(dir, "LLM-1043-remove-discovered-item-kinds_up.sql"))
	if err != nil {
		t.Fatalf("read up: %v", err)
	}
	up := string(b)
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
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := conn.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	seedMinted := func(names ...string) {
		t.Helper()
		for _, n := range names {
			exec("seed minted "+n,
				`INSERT INTO item_kind (name, display_label, category) VALUES ($1, $1, 'unknown') ON CONFLICT (name) DO NOTHING`, n)
		}
	}
	ledgerRow := func(id int, state, fulfillment string) {
		t.Helper()
		resolved := "now()"
		if state == "pending" {
			resolved = "NULL"
		}
		exec("seed ledger",
			`INSERT INTO pay_ledger (id, buyer_id, seller_id, item_kind, qty, offered_amount,
			                         state, fulfillment_status, ready_by, resolved_at, created_at)
			 VALUES ($1, 'ezekiel', 'hannah', 'room', 1, 4, $2, $3, CURRENT_DATE - $4::int, `+resolved+`, now())`,
			id, state, fulfillment, id)
	}

	// The authored successor and an authored good that must survive.
	exec("seed authored", `INSERT INTO item_kind (name, display_label, category) VALUES
	        ('nights_stay', 'a night''s stay', 'service'), ('llm1043_bread', 'Bread', 'food')
	        ON CONFLICT (name) DO NOTHING`)
	seedMinted("room", "moonbeam")
	exec("seed cascade row", `INSERT INTO item_satisfies (item_kind, attribute, amount) VALUES ('moonbeam', 'hunger', 1)`)
	ledgerRow(1, "accepted", "delivered") // settled history: repointed
	ledgerRow(2, "pending", "pending")    // legacy pending offer: closed, then repointed

	// untouched reports the rows a refused run must leave exactly as they
	// were: both room ledger rows still 'room' (row 2 still pending), and both
	// minted kinds still present. A refusal rolls back the whole transaction.
	untouched := func(label string) {
		t.Helper()
		if n := count(`SELECT count(*) FROM pay_ledger WHERE id = 1 AND item_kind = 'room' AND state = 'accepted'`); n != 1 {
			t.Errorf("%s: row 1 changed", label)
		}
		if n := count(`SELECT count(*) FROM pay_ledger WHERE id = 2 AND item_kind = 'room' AND state = 'pending' AND resolved_at IS NULL`); n != 1 {
			t.Errorf("%s: row 2 changed", label)
		}
		if n := count(`SELECT count(*) FROM item_kind WHERE name IN ('room', 'moonbeam') AND category = 'unknown'`); n != 2 {
			t.Errorf("%s: minted kinds changed", label)
		}
	}

	// Refused while a room row is an open Order.
	ledgerRow(3, "accepted", "ready")
	refuse("open room Order", "still an open Order")
	untouched("after open-Order refusal")
	exec("clear open order", `DELETE FROM pay_ledger WHERE id = 3`)

	// Refused while any other non-cascading FK references a minted kind — a
	// table the migration never names, proving the pg_constraint scan.
	exec("probe table", `CREATE TABLE llm1043_probe (item varchar(32) REFERENCES item_kind(name))`)
	exec("probe row", `INSERT INTO llm1043_probe VALUES ('moonbeam')`)
	refuse("probe reference", "llm1043_probe")
	untouched("after probe refusal")
	exec("drop probe", `DROP TABLE llm1043_probe`)

	// Refused, by name, when a FK onto item_kind has a shape the count cannot
	// read (here two columns), whether or not it references a minted kind.
	exec("composite key", `CREATE UNIQUE INDEX llm1043_name_label ON item_kind (name, display_label)`)
	exec("composite probe", `CREATE TABLE llm1043_probe2 (item varchar(32), label varchar(64),
	        CONSTRAINT llm1043_probe2_fk FOREIGN KEY (item, label) REFERENCES item_kind (name, display_label))`)
	refuse("composite FK", "llm1043_probe2_fk")
	untouched("after composite-FK refusal")
	exec("drop composite probe", `DROP TABLE llm1043_probe2`)
	exec("drop composite key", `DROP INDEX llm1043_name_label`)

	exec("up", up)
	if n := count(`SELECT count(*) FROM item_kind WHERE category = 'unknown'`); n != 0 {
		t.Errorf("unknown kinds after up = %d, want 0", n)
	}
	if n := count(`SELECT count(*) FROM item_kind WHERE name IN ('nights_stay', 'llm1043_bread')`); n != 2 {
		t.Errorf("authored kinds after up = %d, want 2 (untouched)", n)
	}
	if n := count(`SELECT count(*) FROM item_satisfies WHERE item_kind = 'moonbeam'`); n != 0 {
		t.Errorf("moonbeam satisfies rows = %d, want 0 (cascaded)", n)
	}
	if n := count(`SELECT count(*) FROM pay_ledger WHERE id IN (1, 2) AND item_kind = 'nights_stay'`); n != 2 {
		t.Errorf("repointed room rows = %d, want 2", n)
	}
	if n := count(`SELECT count(*) FROM pay_ledger WHERE id = 1 AND state = 'accepted' AND fulfillment_status = 'delivered'`); n != 1 {
		t.Error("settled row 1 changed state; only its item should move")
	}
	if n := count(`SELECT count(*) FROM pay_ledger WHERE id = 2 AND state = 'withdrawn' AND resolved_at IS NOT NULL`); n != 1 {
		t.Error("legacy pending row 2 was not closed as withdrawn")
	}

	// Rerun: nothing left to do, nothing changes — every column of every
	// ledger row and every catalog row compares equal before and after.
	snapshot := func() string {
		t.Helper()
		var s string
		if err := conn.QueryRow(ctx, `
			SELECT (SELECT jsonb_agg(to_jsonb(p) ORDER BY p.id) FROM pay_ledger p)::text
			    || '#' ||
			       (SELECT jsonb_agg(to_jsonb(k) ORDER BY k.name) FROM item_kind k)::text`).Scan(&s); err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		return s
	}
	first := snapshot()
	exec("up rerun", up)
	if again := snapshot(); again != first {
		t.Errorf("rerun changed state:\n  first %s\n  again %s", first, again)
	}
}
