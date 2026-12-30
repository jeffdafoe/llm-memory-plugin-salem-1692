package pg

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pgxmock-based tests for EnvironmentRepo (Slice 15 / ZBBS-WORK-242).
// Asserts the SQL shape + scan mapping for the world_state singleton
// row plus the parser fallbacks for the kv setting table. Real-pg
// behaviors (CHECK constraints, the world_state_singleton invariant,
// timestamp tz handling) land with the testcontainers smoke slice.

func newMockPoolE(t *testing.T) (pgxmock.PgxPoolIface, *EnvironmentRepo) {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(mock.Close)
	return mock, NewEnvironmentRepo(mock)
}

// worldStateColumns are the columns selected by loadWorldStateSQL, in
// order. Centralized so the fixtures stay in sync if the column set
// changes.
var worldStateColumns = []string{
	"phase", "last_transition_at", "last_rotation_at",
	"weather", "atmosphere", "last_needs_tick_at",
	"town_chest_coins", "input_shortages", "last_carter_at", "omens",
	"snow_cover_x100", "sightings_since", "durable_log_seq", "market_prices", "carts",
	"last_cider_trader_at", "save_number", "town_wood",
}

// programWorldStateRow programs a single world_state row scan with
// the given env+phase values. lastNeedsTickAt may be nil to model
// SQL NULL.
func programWorldStateRow(mock pgxmock.PgxPoolIface, phase sim.Phase,
	lastTransitionAt, lastRotationAt time.Time,
	weather, atmosphere string,
	lastNeedsTickAt *time.Time,
) {
	programWorldStateRowWithChest(mock, phase, lastTransitionAt, lastRotationAt,
		weather, atmosphere, lastNeedsTickAt, 0)
}

// programWorldStateRowWithChest is programWorldStateRow with an explicit
// town_chest_coins value (LLM-652); the plain helper reads an empty chest.
// The input_shortages document (LLM-656) is the empty array.
func programWorldStateRowWithChest(mock pgxmock.PgxPoolIface, phase sim.Phase,
	lastTransitionAt, lastRotationAt time.Time,
	weather, atmosphere string,
	lastNeedsTickAt *time.Time,
	townChest int,
) {
	programWorldStateRowFull(mock, phase, lastTransitionAt, lastRotationAt,
		weather, atmosphere, lastNeedsTickAt, townChest, []byte("[]"), nil)
}

// programWorldStateRowFull programs every world_state column, including the
// raw input_shortages jsonb document (LLM-656) and the carter cooldown anchor
// (nil = SQL NULL, no carter yet).
func programWorldStateRowFull(mock pgxmock.PgxPoolIface, phase sim.Phase,
	lastTransitionAt, lastRotationAt time.Time,
	weather, atmosphere string,
	lastNeedsTickAt *time.Time,
	townChest int,
	inputShortages []byte,
	lastCarterAt *time.Time,
) {
	programWorldStateRowWithOmens(mock, phase, lastTransitionAt, lastRotationAt,
		weather, atmosphere, lastNeedsTickAt, townChest, inputShortages, lastCarterAt, []byte("{}"))
}

// programWorldStateRowWithOmens is programWorldStateRowFull with the raw omens
// jsonb document (LLM-843); the Full helper reads the empty record.
func programWorldStateRowWithOmens(mock pgxmock.PgxPoolIface, phase sim.Phase,
	lastTransitionAt, lastRotationAt time.Time,
	weather, atmosphere string,
	lastNeedsTickAt *time.Time,
	townChest int,
	inputShortages []byte,
	lastCarterAt *time.Time,
	omens []byte,
) {
	programWorldStateRowWithSnow(mock, phase, lastTransitionAt, lastRotationAt,
		weather, atmosphere, lastNeedsTickAt, townChest, inputShortages, lastCarterAt, omens, 0)
}

// programWorldStateRowWithSnow is programWorldStateRowWithOmens with the snow
// cover (LLM-850); the Omens helper reads no snow.
func programWorldStateRowWithSnow(mock pgxmock.PgxPoolIface, phase sim.Phase,
	lastTransitionAt, lastRotationAt time.Time,
	weather, atmosphere string,
	lastNeedsTickAt *time.Time,
	townChest int,
	inputShortages []byte,
	lastCarterAt *time.Time,
	omens []byte,
	snowCoverX100 int,
) {
	programWorldStateRowWithPrices(mock, phase, lastTransitionAt, lastRotationAt,
		weather, atmosphere, lastNeedsTickAt, townChest, inputShortages, lastCarterAt, omens, snowCoverX100, []byte("{}"))
}

// programWorldStateRowWithPrices is programWorldStateRowWithSnow with the raw
// market_prices jsonb document (LLM-1379); the Snow helper reads no prices.
func programWorldStateRowWithPrices(mock pgxmock.PgxPoolIface, phase sim.Phase,
	lastTransitionAt, lastRotationAt time.Time,
	weather, atmosphere string,
	lastNeedsTickAt *time.Time,
	townChest int,
	inputShortages []byte,
	lastCarterAt *time.Time,
	omens []byte,
	snowCoverX100 int,
	marketPrices []byte,
) {
	mock.ExpectQuery(`SELECT[\s\S]+FROM world_state[\s\S]+WHERE id = 1`).
		WillReturnRows(pgxmock.NewRows(worldStateColumns).
			AddRow(string(phase), lastTransitionAt, lastRotationAt,
				weather, atmosphere, lastNeedsTickAt, townChest, inputShortages, lastCarterAt, omens, snowCoverX100, nil /*sightings_since*/, int64(77) /*durable_log_seq*/, marketPrices, nil /*carts*/, nil /*last_cider_trader_at*/, int64(41) /*save_number*/, 9 /*town_wood*/))
}

// programSettingsRows programs the setting kv query returning the
// given key-value map. Keys are emitted in map order — fine because
// the loader doesn't depend on row order.
func programSettingsRows(mock pgxmock.PgxPoolIface, values map[string]string) {
	rows := pgxmock.NewRows([]string{"key", "value"})
	for k, v := range values {
		rows.AddRow(k, v)
	}
	mock.ExpectQuery(`SELECT key, value FROM setting WHERE value IS NOT NULL`).
		WillReturnRows(rows)
}

// --- Load: happy path -----------------------------------------------------

// TestEnvironmentRepo_Load_HappyPath — fully populated world_state row
// + a representative settings map. Verifies env, phase, and a sampling
// of WorldSettings fields across each parser type.
func TestEnvironmentRepo_Load_HappyPath(t *testing.T) {
	mock, repo := newMockPoolE(t)

	at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
	lastRotation := at.Add(-24 * time.Hour)
	lastNeeds := at.Add(-1 * time.Hour)

	programWorldStateRow(mock, sim.PhaseDay, at, lastRotation,
		"clear skies", "morning fog hangs heavy", &lastNeeds)

	programSettingsRows(mock, map[string]string{
		"world_dawn_time":                   "06:30",
		"world_dusk_time":                   "20:00",
		"world_timezone":                    "America/New_York",
		"world_zoom_min_admin":              "0.05",
		"world_zoom_min_regular":            "0.25",
		"agent_ticks_paused":                "true",
		"hunger_red_threshold":              "18",
		"thirst_red_threshold":              "12",
		"tiredness_red_threshold":           "20",
		"tiredness_critical_threshold":      "22",
		"movement_fatigue_per_tile_x100":    "12",
		"reactor_jitter_min_ms":             "1000",
		"reactor_jitter_max_ms":             "4000",
		"idle_backstop_threshold_minutes":   "30",
		"atmosphere_refresh_interval_hours": "4",
		"action_log_retention_hours":        "48",
		"visitor_spawn_chance_permille":     "0",
		"visitor_tick_interval_seconds":     "60",
		"scene_quote_ttl_minutes":           "10",
		"pay_ledger_ttl_minutes":            "3",
		"order_ttl_minutes":                 "10",
		"checkpoint_interval_seconds":       "60",
	})

	env, phase, settings, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if phase != sim.PhaseDay {
		t.Errorf("phase = %q, want %q", phase, sim.PhaseDay)
	}
	if !env.LastTransitionAt.Equal(at) {
		t.Errorf("LastTransitionAt = %v, want %v", env.LastTransitionAt, at)
	}
	if !env.LastRotationAt.Equal(lastRotation) {
		t.Errorf("LastRotationAt = %v, want %v", env.LastRotationAt, lastRotation)
	}
	if !env.LastNeedsTickAt.Equal(lastNeeds) {
		t.Errorf("LastNeedsTickAt = %v, want %v", env.LastNeedsTickAt, lastNeeds)
	}
	if env.Weather != "clear skies" {
		t.Errorf("Weather = %q", env.Weather)
	}
	if env.Atmosphere != "morning fog hangs heavy" {
		t.Errorf("Atmosphere = %q", env.Atmosphere)
	}
	if settings.DawnTime != "06:30" {
		t.Errorf("DawnTime = %q", settings.DawnTime)
	}
	if settings.Timezone != "America/New_York" || settings.Location == nil {
		t.Errorf("Timezone/Location not populated: tz=%q loc=%v", settings.Timezone, settings.Location)
	}
	if settings.ZoomMinAdmin != 0.05 {
		t.Errorf("ZoomMinAdmin = %v", settings.ZoomMinAdmin)
	}
	if !settings.AgentTicksPaused {
		t.Errorf("AgentTicksPaused = false, want true")
	}
	if settings.ReactorJitterMin != 1*time.Second {
		t.Errorf("ReactorJitterMin = %v", settings.ReactorJitterMin)
	}
	if settings.IdleBackstopThreshold != 30*time.Minute {
		t.Errorf("IdleBackstopThreshold = %v", settings.IdleBackstopThreshold)
	}
	if settings.AtmosphereRefreshInterval != 4*time.Hour {
		t.Errorf("AtmosphereRefreshInterval = %v", settings.AtmosphereRefreshInterval)
	}
	if settings.TirednessCriticalThreshold != 22 {
		t.Errorf("TirednessCriticalThreshold = %d", settings.TirednessCriticalThreshold)
	}
	if settings.NeedThresholds.Get("hunger") != 18 {
		t.Errorf("NeedThresholds[hunger] = %d", settings.NeedThresholds.Get("hunger"))
	}
	if settings.CheckpointInterval != 60*time.Second {
		t.Errorf("CheckpointInterval = %v", settings.CheckpointInterval)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// --- Load: defaults when settings missing ---------------------------------

// TestEnvironmentRepo_Load_AllDefaults_WhenSettingsEmpty — empty kv
// table means every WorldSettings field falls back to its code
// default. Sanity-check a sampling of every parser flavor.
func TestEnvironmentRepo_Load_AllDefaults_WhenSettingsEmpty(t *testing.T) {
	mock, repo := newMockPoolE(t)
	at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
	programWorldStateRow(mock, sim.PhaseDay, at, at, "", "", nil)
	programSettingsRows(mock, map[string]string{})

	_, _, settings, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if settings.DawnTime != sim.DefaultDawn {
		t.Errorf("DawnTime = %q, want %q", settings.DawnTime, sim.DefaultDawn)
	}
	if settings.Timezone != sim.DefaultTimezone {
		t.Errorf("Timezone = %q", settings.Timezone)
	}
	if settings.ZoomMinAdmin != sim.DefaultZoomMinAdmin {
		t.Errorf("ZoomMinAdmin = %v, want %v", settings.ZoomMinAdmin, sim.DefaultZoomMinAdmin)
	}
	if settings.NeedsTickAmount != sim.DefaultNeedsTickAmount {
		t.Errorf("NeedsTickAmount = %d", settings.NeedsTickAmount)
	}
	if settings.NeedThresholds.Get("hunger") != sim.DefaultHungerRedThreshold {
		t.Errorf("NeedThresholds[hunger] = %d", settings.NeedThresholds.Get("hunger"))
	}
	wantCrit := (sim.NeedMax*sim.DefaultTirednessCriticalThresholdPct + 99) / 100
	if settings.TirednessCriticalThreshold != wantCrit {
		t.Errorf("TirednessCriticalThreshold = %d, want %d", settings.TirednessCriticalThreshold, wantCrit)
	}
	if settings.ReactorJitterMin != 1*time.Second {
		t.Errorf("ReactorJitterMin default = %v", settings.ReactorJitterMin)
	}
	if settings.IdleBackstopThreshold != 30*time.Minute {
		t.Errorf("IdleBackstopThreshold default = %v", settings.IdleBackstopThreshold)
	}
	if settings.AtmosphereRefreshInterval != 4*time.Hour {
		t.Errorf("AtmosphereRefreshInterval default = %v", settings.AtmosphereRefreshInterval)
	}
	if settings.AgentTicksPaused {
		t.Errorf("AgentTicksPaused default = true, want false")
	}
	if settings.CheckpointInterval != 60*time.Second {
		t.Errorf("CheckpointInterval default = %v", settings.CheckpointInterval)
	}
}

// --- Load: hard failures --------------------------------------------------

// TestEnvironmentRepo_Load_NoWorldStateRow_HardFails — defensive
// against the impossible-post-migration case. Surfaces loudly so a
// fresh deploy without the ZBBS-038 seed gets a clear diagnostic.
//
// Models pgx behavior accurately: an empty result set causes
// QueryRow.Scan to return pgx.ErrNoRows, not Query itself to return
// an error.
func TestEnvironmentRepo_Load_NoWorldStateRow_HardFails(t *testing.T) {
	mock, repo := newMockPoolE(t)
	mock.ExpectQuery(`SELECT[\s\S]+FROM world_state`).
		WillReturnRows(pgxmock.NewRows(worldStateColumns))

	_, _, _, err := repo.Load(context.Background())
	if err == nil {
		t.Fatal("Load should error on missing world_state row")
	}
	// Two independent assertions: (1) the error chain still surfaces
	// pgx.ErrNoRows for callers using errors.Is, AND (2) the
	// user-facing message names the missing row. Gating the substring
	// check on (!errors.Is) would let a regression to bare ErrNoRows
	// silently pass. (code_review R2.)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("error = %v, want wrapped pgx.ErrNoRows", err)
	}
	if got := err.Error(); !strings.Contains(got, "world_state row missing") {
		t.Errorf("error = %q, want substring about missing world_state row", got)
	}
}

// --- Load: NULL last_needs_tick_at ----------------------------------------

// TestEnvironmentRepo_Load_NullLastNeedsTickAt — NULL scans to a nil
// pointer and the loader leaves env.LastNeedsTickAt as zero time.
func TestEnvironmentRepo_Load_NullLastNeedsTickAt(t *testing.T) {
	mock, repo := newMockPoolE(t)
	at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
	programWorldStateRow(mock, sim.PhaseDay, at, at, "", "", nil /*last_needs_tick_at NULL*/)
	programSettingsRows(mock, map[string]string{})

	env, _, _, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !env.LastNeedsTickAt.IsZero() {
		t.Errorf("LastNeedsTickAt = %v, want zero (NULL in DB)", env.LastNeedsTickAt)
	}
}

// --- Load: invalid timezone falls back -------------------------------------

// TestEnvironmentRepo_Load_InvalidTimezoneFallsBack — bad tz string
// in settings logs a warning and falls back to DefaultTimezone. Doesn't
// hard-fail boot.
func TestEnvironmentRepo_Load_InvalidTimezoneFallsBack(t *testing.T) {
	mock, repo := newMockPoolE(t)
	at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
	programWorldStateRow(mock, sim.PhaseDay, at, at, "", "", nil)
	programSettingsRows(mock, map[string]string{
		"world_timezone": "Not/A/Real/Zone",
	})

	_, _, settings, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if settings.Timezone != sim.DefaultTimezone {
		t.Errorf("Timezone = %q, want fallback %q", settings.Timezone, sim.DefaultTimezone)
	}
	if settings.Location == nil {
		t.Error("Location is nil after fallback")
	}
}

// TestEnvironmentRepo_Load_NightColor — a valid row is read (upper-cased); a
// malformed one, or none, gives the default (LLM-842).
func TestEnvironmentRepo_Load_NightColor(t *testing.T) {
	cases := []struct {
		name string
		rows map[string]string
		want string
	}{
		{"valid", map[string]string{"world_night_color": "#1a2b3c"}, "#1A2B3C"},
		{"malformed", map[string]string{"world_night_color": "midnight"}, sim.DefaultNightColor},
		{"absent", map[string]string{}, sim.DefaultNightColor},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock, repo := newMockPoolE(t)
			at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
			programWorldStateRow(mock, sim.PhaseDay, at, at, "", "", nil)
			programSettingsRows(mock, tc.rows)

			_, _, settings, err := repo.Load(context.Background())
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if settings.NightColor != tc.want {
				t.Errorf("NightColor = %q, want %q", settings.NightColor, tc.want)
			}
		})
	}
}

// --- Load: malformed int value falls back ---------------------------------

// TestEnvironmentRepo_Load_MalformedIntFallsBack — a non-numeric value
// for an int setting logs a warning and uses the default.
func TestEnvironmentRepo_Load_MalformedIntFallsBack(t *testing.T) {
	mock, repo := newMockPoolE(t)
	at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
	programWorldStateRow(mock, sim.PhaseDay, at, at, "", "", nil)
	programSettingsRows(mock, map[string]string{
		"hunger_red_threshold": "not-a-number",
	})

	_, _, settings, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := settings.NeedThresholds.Get("hunger"); got != sim.DefaultHungerRedThreshold {
		t.Errorf("NeedThresholds[hunger] = %d, want fallback %d", got, sim.DefaultHungerRedThreshold)
	}
}

// --- SaveSnapshot: happy path ---------------------------------------------

// TestEnvironmentRepo_SaveSnapshot_HappyPath — full UPSERT fires with
// the expected args. Plain UPSERT, no nextval/advisory-lock prelude.
func TestEnvironmentRepo_SaveSnapshot_HappyPath(t *testing.T) {
	mock, repo := newMockPoolE(t)
	tx := fakeTx{mock: mock}

	at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
	rotation := at.Add(-24 * time.Hour)
	needs := at.Add(-1 * time.Hour)
	env := sim.WorldEnvironment{
		LastTransitionAt: at,
		LastRotationAt:   rotation,
		LastNeedsTickAt:  needs,
		Weather:          "clear",
		Atmosphere:       "morning fog",
		TownChest:        69,
		SnowCoverX100:    4500,
		DurableLogSeq:    812,
		SaveNumber:       42,
		TownWood:         17,
		// A standing shortage (LLM-656) rides the same upsert as a jsonb document.
		InputShortages: []sim.InputShortage{{KeeperID: "john", Item: "meat", Days: 2, LastSeenAt: rotation}},
	}
	shortagesJSON, err := json.Marshal(env.InputShortages)
	if err != nil {
		t.Fatalf("encode shortages: %v", err)
	}

	mock.ExpectExec(`INSERT INTO world_state`).
		WithArgs(string(sim.PhaseDay), at, rotation, "clear", "morning fog", needs, 69, string(shortagesJSON), nil /*no carter yet*/, "{}" /*no omens*/, 4500 /*snow cover*/, nil /*no sighting sweep yet*/, int64(812) /*durable_log_seq*/, "{}" /*no market prices*/, nil /*no ox cart*/, nil /*no cider trader yet*/, int64(42) /*save_number*/, 17 /*town_wood*/).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))

	if err := repo.SaveSnapshot(context.Background(), tx, env, sim.PhaseDay); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// --- SaveSnapshot: nil tx -------------------------------------------------

// TestEnvironmentRepo_SaveSnapshot_NilTx — substrate-boundary nil check
// mirrors HuddlesRepo / VillageObjectsRepo conventions.
func TestEnvironmentRepo_SaveSnapshot_NilTx(t *testing.T) {
	_, repo := newMockPoolE(t)
	err := repo.SaveSnapshot(context.Background(), nil, sim.WorldEnvironment{}, sim.PhaseDay)
	if err == nil {
		t.Fatal("SaveSnapshot(nil tx) should error")
	}
}

// --- SaveSnapshot: zero LastTransitionAt / LastRotationAt -----------------

// TestEnvironmentRepo_SaveSnapshot_ZeroLastTransition_Error — substrate-
// boundary guard against scheduler corruption. Zero time.Time encodes
// as PG year-0001 (NOT NULL passes), which would silently corrupt the
// next phase-transition decision. The guard surfaces upstream bugs
// before they reach the DB.
func TestEnvironmentRepo_SaveSnapshot_ZeroLastTransition_Error(t *testing.T) {
	mock, repo := newMockPoolE(t)
	tx := fakeTx{mock: mock}
	at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
	env := sim.WorldEnvironment{
		// LastTransitionAt intentionally zero.
		LastRotationAt: at,
	}
	err := repo.SaveSnapshot(context.Background(), tx, env, sim.PhaseDay)
	if err == nil {
		t.Fatal("SaveSnapshot(zero LastTransitionAt) should error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected SQL fired: %v", err)
	}
}

// TestEnvironmentRepo_SaveSnapshot_ZeroLastRotation_Error — mirror of
// the LastTransitionAt guard for the daily asset rotation gate.
func TestEnvironmentRepo_SaveSnapshot_ZeroLastRotation_Error(t *testing.T) {
	mock, repo := newMockPoolE(t)
	tx := fakeTx{mock: mock}
	at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
	env := sim.WorldEnvironment{
		LastTransitionAt: at,
		// LastRotationAt intentionally zero.
	}
	err := repo.SaveSnapshot(context.Background(), tx, env, sim.PhaseDay)
	if err == nil {
		t.Fatal("SaveSnapshot(zero LastRotationAt) should error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected SQL fired: %v", err)
	}
}

// --- SaveSnapshot: invalid phase ------------------------------------------

// TestEnvironmentRepo_SaveSnapshot_InvalidPhase — phase outside the
// 'day' | 'night' enum trips the substrate-boundary check before any
// SQL fires (defends against forgotten phase validation upstream).
func TestEnvironmentRepo_SaveSnapshot_InvalidPhase(t *testing.T) {
	mock, repo := newMockPoolE(t)
	tx := fakeTx{mock: mock}
	err := repo.SaveSnapshot(context.Background(), tx, sim.WorldEnvironment{}, sim.Phase("twilight"))
	if err == nil {
		t.Fatal("SaveSnapshot(invalid phase) should error")
	}
	// Mock should have NO expectations met (no SQL fired).
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected SQL fired: %v", err)
	}
}

// --- SaveSnapshot: zero LastNeedsTickAt → SQL NULL ------------------------

// TestEnvironmentRepo_SaveSnapshot_ZeroLastNeedsTick_NULL — zero
// time.Time encodes as untyped-nil so the UPSERT writes SQL NULL
// rather than '0001-01-01 00:00:00 UTC'.
func TestEnvironmentRepo_SaveSnapshot_ZeroLastNeedsTick_NULL(t *testing.T) {
	mock, repo := newMockPoolE(t)
	tx := fakeTx{mock: mock}

	at := time.Date(2026, 5, 19, 7, 0, 0, 0, time.UTC)
	env := sim.WorldEnvironment{
		LastTransitionAt: at,
		LastRotationAt:   at,
		// LastNeedsTickAt zero on purpose — "never run yet".
	}

	mock.ExpectExec(`INSERT INTO world_state`).
		WithArgs(string(sim.PhaseDay), at, at, "", "", nil /*last_needs_tick_at NULL*/, 0, "[]" /*no shortages*/, nil /*no carter yet*/, "{}" /*no omens*/, 0 /*no snow*/, nil /*no sighting sweep yet*/, int64(0) /*no numbered row yet*/, "{}" /*no market prices*/, nil /*no ox cart*/, nil /*no cider trader yet*/, int64(0) /*save_number*/, 0 /*town_wood*/).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))

	if err := repo.SaveSnapshot(context.Background(), tx, env, sim.PhaseDay); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// --- parser unit tests ----------------------------------------------------

// TestParseDurationSetting — every suffix flavor, missing key, malformed
// value, unrecognized suffix. Table-driven across all four units.
func TestParseDurationSetting(t *testing.T) {
	cases := []struct {
		name string
		key  string
		raw  string
		def  time.Duration
		want time.Duration
	}{
		{"ms suffix", "reactor_jitter_min_ms", "1000", 5 * time.Second, 1 * time.Second},
		{"seconds suffix", "checkpoint_interval_seconds", "120", 60 * time.Second, 120 * time.Second},
		{"minutes suffix", "idle_backstop_threshold_minutes", "45", 30 * time.Minute, 45 * time.Minute},
		{"hours suffix", "atmosphere_refresh_interval_hours", "8", 4 * time.Hour, 8 * time.Hour},
		{"missing key falls to default", "checkpoint_interval_seconds", "", 60 * time.Second, 60 * time.Second},
		{"malformed value falls to default", "checkpoint_interval_seconds", "abc", 60 * time.Second, 60 * time.Second},
		{"unrecognized suffix falls to default", "checkpoint_interval_centuries", "1", 5 * time.Second, 5 * time.Second},
		{"negative value falls to default", "checkpoint_interval_seconds", "-1", 60 * time.Second, 60 * time.Second},
		{"overflowing value falls to default", "atmosphere_refresh_interval_hours", "99999999999", 4 * time.Hour, 4 * time.Hour},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{}
			if tc.raw != "" {
				values[tc.key] = tc.raw
			}
			got := parseDurationSetting(values, tc.key, tc.def)
			if got != tc.want {
				t.Errorf("parseDurationSetting(%q=%q, def=%v) = %v, want %v",
					tc.key, tc.raw, tc.def, got, tc.want)
			}
		})
	}
}

// TestParseBoolSetting — true/false strings, malformed, missing.
func TestParseBoolSetting(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		def  bool
		want bool
	}{
		{"true literal", "true", false, true},
		{"false literal", "false", true, false},
		{"case-tolerant", "TRUE", false, true},
		{"malformed", "yes", false, false},
		{"missing", "", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{}
			if tc.raw != "" {
				values["agent_ticks_paused"] = tc.raw
			}
			got := parseBoolSetting(values, "agent_ticks_paused", tc.def)
			if got != tc.want {
				t.Errorf("parseBoolSetting(%q, def=%v) = %v, want %v",
					tc.raw, tc.def, got, tc.want)
			}
		})
	}
}

// TestParseIntSetting — happy + fallback paths.
func TestParseIntSetting(t *testing.T) {
	values := map[string]string{
		"good_int":      "42",
		"trimmed_int":   "  17  ",
		"malformed_int": "fortytwo",
	}
	if got := parseIntSetting(values, "good_int", 0); got != 42 {
		t.Errorf("good_int = %d", got)
	}
	if got := parseIntSetting(values, "trimmed_int", 0); got != 17 {
		t.Errorf("trimmed_int = %d", got)
	}
	if got := parseIntSetting(values, "missing", 99); got != 99 {
		t.Errorf("missing = %d, want 99", got)
	}
	if got := parseIntSetting(values, "malformed_int", 99); got != 99 {
		t.Errorf("malformed_int = %d, want fallback 99", got)
	}
}

// TestClampNonNegSetting — a valid value passes through, a negative clamps to 0
// and records a warning, and a missing row falls to the (in-range) default
// without a warning (LLM-439).
func TestClampNonNegSetting(t *testing.T) {
	values := map[string]string{
		"ok":  "25",
		"neg": "-25",
	}
	var warnings []sim.SettingWarning

	if got := clampNonNegSetting(values, "ok", 100, &warnings); got != 25 {
		t.Errorf("ok = %d, want 25", got)
	}
	if got := clampNonNegSetting(values, "missing", 100, &warnings); got != 100 {
		t.Errorf("missing = %d, want default 100", got)
	}
	if len(warnings) != 0 {
		t.Fatalf("in-range + missing recorded warnings: %+v", warnings)
	}

	if got := clampNonNegSetting(values, "neg", 100, &warnings); got != 0 {
		t.Errorf("neg = %d, want clamp to 0", got)
	}
	if len(warnings) != 1 {
		t.Fatalf("negative recorded %d warnings, want 1: %+v", len(warnings), warnings)
	}
	if warnings[0].Key != "neg" || warnings[0].Raw != -25 || warnings[0].Clamped != 0 {
		t.Errorf("warning = %+v, want {key:neg raw:-25 clamped:0}", warnings[0])
	}
}

// coldRateKnobs maps every cold setting key to the WorldSettings field it loads
// into — the full set clampNonNegSetting is applied to (LLM-439). Kept beside the
// buildSettings test so a new cold knob added without validation is caught.
var coldRateKnobs = []struct {
	key string
	get func(sim.WorldSettings) int
}{
	{"cold_storm_outdoors_per_minute_x100", func(s sim.WorldSettings) int { return s.ColdStormOutdoorsPerMinuteX100 }},
	{"cold_storm_indoors_per_minute_x100", func(s sim.WorldSettings) int { return s.ColdStormIndoorsPerMinuteX100 }},
	{"cold_warm_garment_per_minute_x100", func(s sim.WorldSettings) int { return s.ColdWarmGarmentPerMinuteX100 }},
	{"cold_threadbare_garment_per_minute_x100", func(s sim.WorldSettings) int { return s.ColdThreadbareGarmentPerMinuteX100 }},
	{"cold_night_multiplier_x100", func(s sim.WorldSettings) int { return s.ColdNightMultiplierX100 }},
	{"cold_warm_recovery_per_minute_x100", func(s sim.WorldSettings) int { return s.ColdWarmRecoveryPerMinuteX100 }},
	{"cold_clear_recovery_per_minute_x100", func(s sim.WorldSettings) int { return s.ColdClearRecoveryPerMinuteX100 }},
	{"cold_frost_per_minute_x100", func(s sim.WorldSettings) int { return s.ColdFrostPerMinuteX100 }},
	{"cold_weary_chilled_per_minute_x100", func(s sim.WorldSettings) int { return s.ColdWearyChilledPerMinuteX100 }},
	{"cold_weary_red_per_minute_x100", func(s sim.WorldSettings) int { return s.ColdWearyRedPerMinuteX100 }},
	{"cold_produce_sap_pct", func(s sim.WorldSettings) int { return s.ColdProduceSapPct }},
}

// TestBuildSettings_ClampsNegativeColdRates — end to end through buildSettings for
// EVERY cold knob: a stored negative clamps the field to 0 and records exactly one
// SettingWarning naming that key (LLM-439). The recovery keys are the dangerous
// case — un-clamped they would flip recovery into accrual.
func TestBuildSettings_ClampsNegativeColdRates(t *testing.T) {
	for _, knob := range coldRateKnobs {
		t.Run(knob.key, func(t *testing.T) {
			s := buildSettings(map[string]string{knob.key: "-7"})
			if got := knob.get(s); got != 0 {
				t.Errorf("%s = %d, want clamp to 0", knob.key, got)
			}
			var flagged []sim.SettingWarning
			for _, wrn := range s.SettingWarnings {
				if wrn.Key == knob.key {
					flagged = append(flagged, wrn)
				}
			}
			if len(flagged) != 1 {
				t.Fatalf("%s recorded %d warnings, want 1: %+v", knob.key, len(flagged), s.SettingWarnings)
			}
			if flagged[0].Raw != -7 || flagged[0].Clamped != 0 {
				t.Errorf("%s warning = %+v, want {raw:-7 clamped:0}", knob.key, flagged[0])
			}
		})
	}
}

// TestBuildSettings_ZeroColdRatesPreservedNoWarning — 0 is in range for every cold
// knob (no accrual / full relief / no sap / plain daytime rate for the multiplier),
// so a stored 0 is kept verbatim and generates NO warning (LLM-439).
func TestBuildSettings_ZeroColdRatesPreservedNoWarning(t *testing.T) {
	values := map[string]string{}
	for _, knob := range coldRateKnobs {
		values[knob.key] = "0"
	}
	s := buildSettings(values)
	for _, knob := range coldRateKnobs {
		if got := knob.get(s); got != 0 {
			t.Errorf("%s = %d, want 0 preserved", knob.key, got)
		}
	}
	if len(s.SettingWarnings) != 0 {
		t.Errorf("zero-value cold knobs recorded warnings: %+v", s.SettingWarnings)
	}
}

// TestParseFloatSetting — happy + fallback paths.
func TestParseFloatSetting(t *testing.T) {
	values := map[string]string{
		"good_float":      "0.25",
		"malformed_float": "not-a-float",
	}
	if got := parseFloatSetting(values, "good_float", 0); got != 0.25 {
		t.Errorf("good_float = %v", got)
	}
	if got := parseFloatSetting(values, "missing", 0.1); got != 0.1 {
		t.Errorf("missing = %v, want 0.1", got)
	}
	if got := parseFloatSetting(values, "malformed_float", 0.1); got != 0.1 {
		t.Errorf("malformed_float = %v, want fallback 0.1", got)
	}
}

// TestParseStringSetting — happy, empty value treated as missing.
func TestParseStringSetting(t *testing.T) {
	values := map[string]string{
		"present": "hello",
		"empty":   "",
	}
	if got := parseStringSetting(values, "present", "default"); got != "hello" {
		t.Errorf("present = %q", got)
	}
	if got := parseStringSetting(values, "empty", "default"); got != "default" {
		t.Errorf("empty = %q, want default", got)
	}
	if got := parseStringSetting(values, "missing", "default"); got != "default" {
		t.Errorf("missing = %q, want default", got)
	}
}

// TestLoadNeedThresholds_DrivesOffRegistry — every key in sim.Needs gets
// loaded; missing rows fall back to the registry's DefaultThreshold so
// adding a new need slot doesn't require touching the loader.
func TestLoadNeedThresholds(t *testing.T) {
	values := map[string]string{
		"hunger_red_threshold":    "15", // override default 18
		"tiredness_red_threshold": "22", // override default 20
		// thirst missing → registry default 12
	}
	got := loadNeedThresholds(values)
	if got.Get("hunger") != 15 {
		t.Errorf("hunger = %d, want 15", got.Get("hunger"))
	}
	if got.Get("thirst") != sim.DefaultThirstRedThreshold {
		t.Errorf("thirst = %d, want default %d", got.Get("thirst"), sim.DefaultThirstRedThreshold)
	}
	if got.Get("tiredness") != 22 {
		t.Errorf("tiredness = %d, want 22", got.Get("tiredness"))
	}
	// Every registered need has an entry.
	for _, n := range sim.Needs {
		if _, ok := got[n.Key]; !ok {
			t.Errorf("missing entry for need key %q (registry-driven loop is broken)", n.Key)
		}
	}
}

// TestDurationUnitForKey — exercises every suffix recognized by the
// loader. Driven separately so a new suffix addition has an obvious
// test landing site.
func TestDurationUnitForKey(t *testing.T) {
	cases := []struct {
		key  string
		want time.Duration
		ok   bool
	}{
		{"foo_ms", time.Millisecond, true},
		{"foo_seconds", time.Second, true},
		{"foo_minutes", time.Minute, true},
		{"foo_hours", time.Hour, true},
		{"foo_centuries", 0, false},
		{"foo", 0, false},
	}
	for _, tc := range cases {
		got, ok := durationUnitForKey(tc.key)
		if got != tc.want || ok != tc.ok {
			t.Errorf("durationUnitForKey(%q) = (%v, %v), want (%v, %v)",
				tc.key, got, ok, tc.want, tc.ok)
		}
	}
}

// Compile-time interface satisfaction check — keeps the test file
// failing loudly if the EnvironmentRepo signature drifts from the
// sim.EnvironmentRepo contract.
var _ sim.EnvironmentRepo = (*EnvironmentRepo)(nil)

// Pull errNotImpl reference into the test build so an unused-symbol
// warning never surfaces here (the symbol is exercised by load_world_test.go
// via fakeEnvironment{err: errNotImpl}; this guard is paranoia
// against future imports moving around).
var _ = errors.Is

// --- Load: town chest (LLM-652) --------------------------------------------

// TestEnvironmentRepo_Load_TownChest — the estate rate's chest rides the
// world_state singleton and comes back on the environment. It is the one piece
// of state the levy adds that MUST survive a restart: the coin has left the
// purses, so a chest that reloaded as zero would have destroyed it.
func TestEnvironmentRepo_Load_TownChest(t *testing.T) {
	mock, repo := newMockPoolE(t)

	at := time.Date(2026, 9, 9, 2, 0, 0, 0, time.UTC)
	programWorldStateRowWithChest(mock, sim.PhaseNight, at, at, "", "", nil, 69)
	programSettingsRows(mock, map[string]string{
		"estate_rate_floor":       "150",
		"estate_rate_pct_per_day": "10",
	})

	env, _, settings, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if env.TownChest != 69 {
		t.Errorf("TownChest = %d, want 69", env.TownChest)
	}
	if settings.EstateRateFloor != 150 || settings.EstateRatePctPerDay != 10 {
		t.Errorf("estate rate settings = floor %d / pct %d, want 150 / 10",
			settings.EstateRateFloor, settings.EstateRatePctPerDay)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// --- Load: input shortages (LLM-656) ---------------------------------------

// TestEnvironmentRepo_Load_InputShortages — the standing-shortage record rides
// world_state as a jsonb array and comes back typed; the peddler knobs load
// from settings. A document that will not decode (an out-of-band edit) reads as
// no shortages rather than failing the boot — the daily sweep rebuilds it.
func TestEnvironmentRepo_Load_InputShortages(t *testing.T) {
	at := time.Date(2026, 9, 14, 4, 0, 0, 0, time.UTC)
	doc := []byte(`[{"keeper_id":"john","item":"meat","days":3,"last_seen_at":"2026-09-14T04:00:00Z","last_peddler_at":"0001-01-01T00:00:00Z"}]`)

	mock, repo := newMockPoolE(t)
	programWorldStateRowFull(mock, sim.PhaseNight, at, at, "", "", nil, 0, doc, nil)
	programSettingsRows(mock, map[string]string{
		"shortage_peddler_days":    "5",
		"shortage_peddler_batches": "1",
	})
	env, _, settings, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(env.InputShortages) != 1 {
		t.Fatalf("InputShortages = %+v, want one entry", env.InputShortages)
	}
	if s := env.InputShortages[0]; s.KeeperID != "john" || s.Item != "meat" || s.Days != 3 || !s.LastSeenAt.Equal(at) || !s.LastPeddlerAt.IsZero() {
		t.Errorf("InputShortages[0] = %+v, want john/meat day 3 seen at %s, no peddler yet", s, at)
	}
	if settings.ShortagePeddlerDays != 5 || settings.ShortagePeddlerBatches != 1 {
		t.Errorf("peddler settings = days %d / batches %d, want 5 / 1",
			settings.ShortagePeddlerDays, settings.ShortagePeddlerBatches)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}

	// Malformed document: logged, read as none, boot proceeds; defaults for the knobs.
	mock, repo = newMockPoolE(t)
	programWorldStateRowFull(mock, sim.PhaseNight, at, at, "", "", nil, 0, []byte(`{"not":"an array"`), nil)
	programSettingsRows(mock, map[string]string{})
	env, _, settings, err = repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load with malformed shortages: %v", err)
	}
	if len(env.InputShortages) != 0 {
		t.Errorf("malformed document: InputShortages = %+v, want none", env.InputShortages)
	}
	if settings.ShortagePeddlerDays != sim.DefaultShortagePeddlerDays || settings.ShortagePeddlerBatches != sim.DefaultShortagePeddlerBatches {
		t.Errorf("peddler defaults = days %d / batches %d, want %d / %d",
			settings.ShortagePeddlerDays, settings.ShortagePeddlerBatches,
			sim.DefaultShortagePeddlerDays, sim.DefaultShortagePeddlerBatches)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestEnvironmentRepo_Load_EstateRateDefaults — with no setting rows the two
// knobs fall back to the compiled defaults, so a deploy needs no seed rows.
func TestEnvironmentRepo_Load_EstateRateDefaults(t *testing.T) {
	mock, repo := newMockPoolE(t)

	at := time.Date(2026, 9, 9, 2, 0, 0, 0, time.UTC)
	programWorldStateRow(mock, sim.PhaseDay, at, at, "", "", nil)
	programSettingsRows(mock, map[string]string{})

	env, _, settings, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if env.TownChest != 0 {
		t.Errorf("TownChest = %d on an empty chest, want 0", env.TownChest)
	}
	if settings.EstateRateFloor != sim.DefaultEstateRateFloor || settings.EstateRatePctPerDay != sim.DefaultEstateRatePctPerDay {
		t.Errorf("estate rate settings = floor %d / pct %d, want the defaults %d / %d",
			settings.EstateRateFloor, settings.EstateRatePctPerDay,
			sim.DefaultEstateRateFloor, sim.DefaultEstateRatePctPerDay)
	}
}

// TestEnvironmentRepo_CarterAnchorRoundTrip — the carter cooldown anchor
// (sim/carter.go) rides world_state.last_carter_at: NULL reads as never, a
// stamp reads back as itself, and the four carter knobs load from settings
// with their compiled defaults when absent.
func TestEnvironmentRepo_CarterAnchorRoundTrip(t *testing.T) {
	at := time.Date(2026, 9, 17, 19, 30, 0, 0, time.UTC)
	came := at.Add(-30 * time.Hour)

	mock, repo := newMockPoolE(t)
	programWorldStateRowFull(mock, sim.PhaseDay, at, at, "", "", nil, 0, []byte("[]"), &came)
	programSettingsRows(mock, map[string]string{"carter_days": "0", "carter_purse_max": "60"})
	env, _, settings, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !env.LastCarterAt.Equal(came) {
		t.Errorf("LastCarterAt = %v, want %v", env.LastCarterAt, came)
	}
	if settings.CarterDays != 0 || settings.CarterPurseMax != 60 ||
		settings.CarterResidueFloorCoins != sim.DefaultCarterResidueFloorCoins ||
		settings.CarterResidueSpawnCoins != sim.DefaultCarterResidueSpawnCoins {
		t.Errorf("carter settings = %+v, want days 0 (an explicit off), purse 60, the other two at their defaults", settings)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}

	// Absent row + absent key: never, and the default cooldown.
	mock, repo = newMockPoolE(t)
	programWorldStateRowFull(mock, sim.PhaseDay, at, at, "", "", nil, 0, []byte("[]"), nil)
	programSettingsRows(mock, map[string]string{})
	env, _, settings, err = repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !env.LastCarterAt.IsZero() || settings.CarterDays != sim.DefaultCarterDays {
		t.Errorf("no anchor, no key: LastCarterAt = %v days = %d, want zero / %d", env.LastCarterAt, settings.CarterDays, sim.DefaultCarterDays)
	}

	// The stamp writes back through the upsert.
	mock, repo = newMockPoolE(t)
	tx := fakeTx{mock: mock}
	mock.ExpectExec(`INSERT INTO world_state`).
		WithArgs(string(sim.PhaseDay), at, at, "", "", nil, 0, "[]", came, "{}", 0, nil, int64(0), "{}", nil, came.Add(time.Hour), int64(0), 0).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	if err := repo.SaveSnapshot(context.Background(), tx, sim.WorldEnvironment{LastTransitionAt: at, LastRotationAt: at, LastCarterAt: came, LastCiderTraderAt: came.Add(time.Hour)}, sim.PhaseDay); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// --- Load: omens (LLM-843) ---------------------------------------------------

// TestEnvironmentRepo_Load_Omens — the omen record rides world_state as a jsonb
// object and comes back typed, so an armed omen and each resident's cooldown
// survive a restart; the three knobs load from settings. A document that will
// not decode reads as the empty record rather than failing the boot.
func TestEnvironmentRepo_Load_Omens(t *testing.T) {
	at := time.Date(2026, 10, 29, 4, 0, 0, 0, time.UTC)
	doc := []byte(`{"armed":[{"kind":"sour_milk","subject_id":"elizabeth","armed_at":"2026-10-29T00:00:00Z","lapses_at":"2026-10-30T00:00:00Z"}],"last_at":{"john":"2026-10-25T07:00:00Z"},"last_kind":{"john":"sour_milk"},` +
		`"popups":{"pc":[{"kind":"foul_well","text":"The water tastes of iron.","at":"2026-10-29T03:00:00Z"}]}}`)

	mock, repo := newMockPoolE(t)
	programWorldStateRowWithOmens(mock, sim.PhaseNight, at, at, "", "", nil, 0, []byte("[]"), nil, doc)
	programSettingsRows(mock, map[string]string{
		"omen_chance_permille": "100",
		"omen_cooldown_days":   "3",
		"omen_lapse_hours":     "12",
		"omen_ward_want_days":  "4",
	})
	env, _, settings, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if a := env.Omens.Armed; len(a) != 1 || a[0].Kind != sim.OmenSourMilk || a[0].SubjectID != "elizabeth" ||
		!a[0].LapsesAt.Equal(time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Armed = %+v, want elizabeth's sour milk lapsing 10-30", a)
	}
	if !env.Omens.LastAt["john"].Equal(time.Date(2026, 10, 25, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("LastAt = %+v, want john's 10-25 omen", env.Omens.LastAt)
	}
	if env.Omens.LastKind["john"] != sim.OmenSourMilk {
		t.Errorf("LastKind = %+v, want john's sour milk (LLM-897)", env.Omens.LastKind)
	}
	if p := env.Omens.Popups["pc"]; len(p) != 1 || p[0].Kind != sim.OmenFoulWell || p[0].Text == "" ||
		!p[0].At.Equal(time.Date(2026, 10, 29, 3, 0, 0, 0, time.UTC)) {
		t.Errorf("Popups = %+v, want the player's foul well (LLM-845)", env.Omens.Popups)
	}
	if settings.OmenWardWantDays != 4 {
		t.Errorf("OmenWardWantDays = %d, want 4 (LLM-897)", settings.OmenWardWantDays)
	}
	if settings.OmenChancePermille != 100 || settings.OmenCooldownDays != 3 || settings.OmenLapseHours != 12 {
		t.Errorf("omen settings = %d / %d / %d, want 100 / 3 / 12",
			settings.OmenChancePermille, settings.OmenCooldownDays, settings.OmenLapseHours)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}

	mock, repo = newMockPoolE(t)
	programWorldStateRowWithOmens(mock, sim.PhaseNight, at, at, "", "", nil, 0, []byte("[]"), nil, []byte(`["not","a record"]`))
	programSettingsRows(mock, map[string]string{})
	env, _, settings, err = repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load with malformed omens: %v", err)
	}
	if len(env.Omens.Armed) != 0 || len(env.Omens.LastAt) != 0 {
		t.Errorf("malformed document: Omens = %+v, want empty", env.Omens)
	}
	if settings.OmenChancePermille != sim.DefaultOmenChancePermille || settings.OmenCooldownDays != sim.DefaultOmenCooldownDays ||
		settings.OmenLapseHours != sim.DefaultOmenLapseHours {
		t.Errorf("omen defaults = %d / %d / %d", settings.OmenChancePermille, settings.OmenCooldownDays, settings.OmenLapseHours)
	}
	if settings.OmenPCChancePermille != sim.DefaultOmenPCChancePermille || settings.OmenWardHorseshoePermille != sim.DefaultOmenWardHorseshoePermille ||
		settings.OmenWardWitchBottlePermille != sim.DefaultOmenWardWitchBottlePermille {
		t.Errorf("player omen defaults = %d / %d / %d", settings.OmenPCChancePermille, settings.OmenWardHorseshoePermille, settings.OmenWardWitchBottlePermille)
	}
}

// --- Load: snow cover (LLM-850) ----------------------------------------------

// TestEnvironmentRepo_Load_SnowCover — the snow cover rides world_state, so a
// restart does not melt the snow; the six knobs load from settings with their
// compiled defaults; a cover out of range (only reachable from an out-of-band
// edit) is clamped into 0..SnowCoverMax×100.
func TestEnvironmentRepo_Load_SnowCover(t *testing.T) {
	at := time.Date(2026, 1, 14, 4, 0, 0, 0, time.UTC)
	for _, c := range []struct{ stored, want int }{
		{4500, 4500},
		{-7, 0},
		{sim.SnowCoverMax*100 + 1, sim.SnowCoverMax * 100},
	} {
		mock, repo := newMockPoolE(t)
		programWorldStateRowWithSnow(mock, sim.PhaseNight, at, at, "", "", nil, 0, []byte("[]"), nil, []byte("{}"), c.stored)
		programSettingsRows(mock, map[string]string{"snow_tier_light": "30"})
		env, _, settings, err := repo.Load(context.Background())
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if env.SnowCoverX100 != c.want {
			t.Errorf("stored %d: SnowCoverX100 = %d, want %d", c.stored, env.SnowCoverX100, c.want)
		}
		if settings.SnowTierLight != 30 || settings.SnowTierDusting != sim.DefaultSnowTierDusting ||
			settings.SnowTierDeep != sim.DefaultSnowTierDeep || settings.SnowBuildPerMinuteX100 != sim.DefaultSnowBuildPerMinuteX100 ||
			settings.SnowMeltDayPerMinuteX100 != sim.DefaultSnowMeltDayPerMinuteX100 ||
			settings.SnowMeltNightPerMinuteX100 != sim.DefaultSnowMeltNightPerMinuteX100 {
			t.Errorf("snow settings = %+v", settings)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("expectations: %v", err)
		}
	}
}

// LLM-1321: a village that has never heard of the live court goes on without it.
func TestBuildSettings_LiveCourtIsOffUntilSwitchedOn(t *testing.T) {
	s := buildSettings(map[string]string{})
	if s.CourtLive || s.CourtReadingLead != 30*time.Minute || s.CourtCallLead != 20*time.Minute || s.CourtLimit != 45*time.Minute {
		t.Errorf("by default: live %v, %v, %v, %v", s.CourtLive, s.CourtReadingLead, s.CourtCallLead, s.CourtLimit)
	}
	if s = buildSettings(map[string]string{"court_live": "true", "court_call_lead_minutes": "15"}); !s.CourtLive || s.CourtCallLead != 15*time.Minute {
		t.Errorf("as set: live %v, call %v", s.CourtLive, s.CourtCallLead)
	}
}

// LLM-1414: half an hour unless set, and a stored 0 is kept: it wakes him at the opening.
func TestBuildSettings_LaborBookingWakeLead(t *testing.T) {
	const key = "labor_booking_wake_lead_minutes"
	for _, tc := range []struct {
		stored map[string]string
		want   time.Duration
	}{
		{map[string]string{}, 30 * time.Minute},
		{map[string]string{key: "45"}, 45 * time.Minute},
		{map[string]string{key: "0"}, 0},
		{map[string]string{key: "-5"}, 30 * time.Minute},
	} {
		if got := buildSettings(tc.stored).LaborBookingWakeLead; got != tc.want {
			t.Errorf("stored %v: %v, want %v", tc.stored, got, tc.want)
		}
	}
}

// LLM-1329: the open floor is on until somebody switches it off.
func TestBuildSettings_CourtFloor(t *testing.T) {
	s := buildSettings(map[string]string{})
	if !s.CourtFloor || s.CourtFloorTime != 15*time.Minute || s.CourtFloorRounds != 40 || s.CourtFloorCases != 2 {
		t.Errorf("by default: %v, %v, %d, %d", s.CourtFloor, s.CourtFloorTime, s.CourtFloorRounds, s.CourtFloorCases)
	}
	s = buildSettings(map[string]string{"court_floor": "false", "court_floor_minutes": "5", "court_floor_rounds": "6", "court_floor_case_limit": "1"})
	if s.CourtFloor || s.CourtFloorTime != 5*time.Minute || s.CourtFloorRounds != 6 || s.CourtFloorCases != 1 {
		t.Errorf("as set: %v, %v, %d, %d", s.CourtFloor, s.CourtFloorTime, s.CourtFloorRounds, s.CourtFloorCases)
	}
}

// LLM-1374: a villager's own notes on arrival are off until somebody switches them on.
func TestBuildSettings_OwnNotes(t *testing.T) {
	s := buildSettings(map[string]string{})
	if s.OwnNotesEnabled || s.OwnNotesMinScorePct != 60 {
		t.Errorf("by default: %v, %d", s.OwnNotesEnabled, s.OwnNotesMinScorePct)
	}
	s = buildSettings(map[string]string{"own_notes_enabled": "true", "own_notes_min_score_pct": "70"})
	if !s.OwnNotesEnabled || s.OwnNotesMinScorePct != 70 {
		t.Errorf("as set: %v, %d", s.OwnNotesEnabled, s.OwnNotesMinScorePct)
	}
}

// LLM-1327: the pace of the court, each key with its default and with a value of its own.
func TestBuildSettings_CourtPace(t *testing.T) {
	pace := func(s sim.WorldSettings) [12]int {
		sec := func(d time.Duration) int { return int(d / time.Second) }
		return [12]int{sec(s.CourtLateWait), sec(s.CourtRulingLead), sec(s.CourtAfterRuling), sec(s.CourtLinger), s.CourtRounds,
			sec(s.CourtVillagerWait), sec(s.CourtPlayerWait), sec(s.CourtRoomPlayerWait), sec(s.CourtRoomWait), s.CourtRoomTurns, s.CourtRoomEnough, sec(s.CourtQuiet)}
	}
	if got, want := pace(buildSettings(map[string]string{})), [12]int{300, 600, 300, 600, 60, 45, 120, 60, 240, 12, 4, 60}; got != want {
		t.Errorf("by default: %v, want %v", got, want)
	}
	got := pace(buildSettings(map[string]string{
		"court_late_wait_minutes": "1", "court_ruling_lead_minutes": "2", "court_after_ruling_minutes": "3", "court_linger_minutes": "4", "court_rounds": "5",
		"court_villager_wait_seconds": "6", "court_player_wait_seconds": "7", "court_room_player_wait_seconds": "8", "court_room_wait_seconds": "9",
		"court_room_turns": "10", "court_room_enough": "11", "court_quiet_seconds": "12",
	}))
	if want := [12]int{60, 120, 180, 240, 5, 6, 7, 8, 9, 10, 11, 12}; got != want {
		t.Errorf("as set: %v, want %v", got, want)
	}
}

// TestEnvironmentRepo_MarketPricesRoundTrip pins the LLM-1379 world_state
// column both ways: SaveSnapshot writes the prices as the jsonb document, and
// Load reads that same document back into the map. A malformed document reads
// as no prices rather than failing the boot.
func TestEnvironmentRepo_MarketPricesRoundTrip(t *testing.T) {
	mock, repo := newMockPoolE(t)
	tx := fakeTx{mock: mock}
	at := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	prices := map[sim.ItemKind]sim.MarketPrice{
		"iron":      {Price: 6.6, Rule: "market_up", Limit: "step_cap", UpdatedAt: at},
		"whetstone": {Price: 8.76, Rule: "market_up", Limit: "cost_floor", UpdatedAt: at, PurseLift: 1, PurseLiftAt: at.Add(-time.Hour)},
	}
	doc, err := json.Marshal(prices)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(`INSERT INTO world_state`).
		WithArgs(string(sim.PhaseDay), at, at, "", "", nil, 0, "[]", nil, "{}", 0, nil, int64(0), string(doc), nil, nil, int64(0), 0).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	env := sim.WorldEnvironment{LastTransitionAt: at, LastRotationAt: at, MarketPrices: prices}
	if err := repo.SaveSnapshot(context.Background(), tx, env, sim.PhaseDay); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}

	programWorldStateRowWithPrices(mock, sim.PhaseDay, at, at, "", "", nil, 0, []byte("[]"), nil, []byte("{}"), 0, doc)
	programSettingsRows(mock, map[string]string{})
	loaded, _, _, err := repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(loaded.MarketPrices) != 2 || loaded.MarketPrices["iron"] != prices["iron"] || loaded.MarketPrices["whetstone"] != prices["whetstone"] {
		t.Errorf("loaded prices %+v, want %+v", loaded.MarketPrices, prices)
	}

	programWorldStateRowWithPrices(mock, sim.PhaseDay, at, at, "", "", nil, 0, []byte("[]"), nil, []byte("{}"), 0, []byte(`{"iron": 6.6}`))
	programSettingsRows(mock, map[string]string{})
	loaded, _, _, err = repo.Load(context.Background())
	if err != nil {
		t.Fatalf("Load with a malformed document: %v", err)
	}
	if len(loaded.MarketPrices) != 0 {
		t.Errorf("a malformed document loaded prices: %+v", loaded.MarketPrices)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}
