package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestCoinBandMigration_Integration runs LLM-1595 (the coin band per villager) on
// each state the old rows can be in, and checks that a configured limit becomes
// the per-villager one, that "off" stays off, that the old rows are gone, and that
// a second run keeps a value tuned since.
func TestCoinBandMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(b)
	}
	up, down := read("LLM-1595-coin-band-per-villager_up.sql"), read("LLM-1595-coin-band-per-villager_down.sql")
	run := func(name, sql string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// band is every coin band row, old and new, as "key=value ...".
	band := func() string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(ctx, `SELECT coalesce(string_agg(key || '=' || value, ' ' ORDER BY key), '')
			FROM setting WHERE key LIKE 'visitor_coin_band%'`).Scan(&s); err != nil {
			t.Fatalf("read the band: %v", err)
		}
		return s
	}
	const high, low = "visitor_coin_band_high_per_villager", "visitor_coin_band_low_per_villager"

	for _, c := range []struct{ name, seed, want string }{
		{"live on 2026-12-27", `('visitor_coin_band_low', '1100'), ('visitor_coin_band_high', '1600')`, high + "=76 " + low + "=53"},
		{"no low limit", `('visitor_coin_band_low', '0'), ('visitor_coin_band_high', '1600')`, high + "=76 " + low + "=0"},
		{"off", `('visitor_coin_band_low', '0'), ('visitor_coin_band_high', '0')`, high + "=0 " + low + "=0"},
		{"no value and no number", `('visitor_coin_band_low', NULL), ('visitor_coin_band_high', 'many')`, high + "=0 " + low + "=0"},
		{"a sign and spaces, as the engine read them", `('visitor_coin_band_low', '+1100'), ('visitor_coin_band_high', E'\t1600 \n')`, high + "=76 " + low + "=53"},
		{"the largest number and one past it", `('visitor_coin_band_low', '9223372036854775808'), ('visitor_coin_band_high', '9223372036854775807')`, high + "=76 " + low + "=0"},
		{"negative", `('visitor_coin_band_low', '-5'), ('visitor_coin_band_high', '1600')`, high + "=76 " + low + "=0"},
		{"one row only", `('visitor_coin_band_high', ' 1600 ')`, high + "=76"},
	} {
		run("clear", `DELETE FROM setting WHERE key LIKE 'visitor_coin_band%'`)
		run(c.name+": seed", `INSERT INTO setting (key, value) VALUES `+c.seed)
		run(c.name+": up", up)
		if got := band(); got != c.want {
			t.Errorf("%s: band = %q, want %q", c.name, got, c.want)
		}
	}

	// A village that never had the rows gets none; the engine then reads 0.
	run("clear", `DELETE FROM setting WHERE key LIKE 'visitor_coin_band%'`)
	run("up with no rows", up)
	if got := band(); got != "" {
		t.Errorf("no rows: band = %q, want none", got)
	}

	// The up again keeps what an operator has tuned, also beside a stale old row.
	run("tuned since", `INSERT INTO setting (key, value) VALUES ('`+high+`', '90'), ('`+low+`', '60'), ('visitor_coin_band_high', '1300')`)
	run("up again", up)
	if got := band(); got != high+"=90 "+low+"=60" {
		t.Errorf("up again: band = %q, want the tuned values and no old row", got)
	}

	run("down", down)
	if got := band(); got != "visitor_coin_band_high=1600 visitor_coin_band_low=1100" {
		t.Errorf("down: band = %q", got)
	}
}
