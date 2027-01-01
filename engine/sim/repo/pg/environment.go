package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// EnvironmentRepo reads and writes the singleton world_state row (phase
// + env timestamps + atmosphere/weather prose) and parses the kv
// setting table into sim.WorldSettings.
//
// Settings are admin-authored reference state — Load reads them, but
// SaveSnapshot does NOT touch the setting table. The data-partition
// rule: setting kv = config (hot-reloadable via SIGHUP; out of scope
// this slice), world_state singleton = engine-authored state (in the
// checkpoint write). A sibling ReloadSettings method lands when the
// SIGHUP path is wired.
//
// Setting key encoding conventions (matches v1 catalog + new keys
// introduced by ZBBS-WORK-242):
//
//   - Durations use suffix-in-key naming (_ms / _seconds / _minutes /
//     _hours) with a scalar int value. The loader multiplies by the
//     appropriate unit per suffix. No time.ParseDuration syntax.
//   - Bools are stored as 'true' / 'false' strings.
//   - Floats are stored as the natural decimal representation
//     ('0.1' / '0.3' etc).
//   - Range pairs are two separate rows, not JSON arrays.
//
// Missing rows fall back to the *Default / default* constants in the
// engine source. Malformed values log a warning and fall back —
// permissive-with-fallback is the right posture for an admin-authored
// table where a typo shouldn't prevent boot. Hard schema errors
// (world_state row missing, NULL non-nullable columns) still surface
// loudly.
type EnvironmentRepo struct {
	pool Pool
}

// NewEnvironmentRepo constructs an EnvironmentRepo against the given
// pool. Normal wiring path is pg.NewRepository.
func NewEnvironmentRepo(pool Pool) *EnvironmentRepo {
	return &EnvironmentRepo{pool: pool}
}

// loadWorldStateSQL reads the singleton row. id=1 is enforced by the
// world_state_singleton CHECK constraint.
const loadWorldStateSQL = `
SELECT phase, last_transition_at, last_rotation_at, weather, atmosphere, last_needs_tick_at,
       town_chest_coins, input_shortages, last_carter_at, omens, snow_cover_x100, sightings_since,
       durable_log_seq, market_prices, carts, last_cider_trader_at, save_number, town_wood, town_share, watch_day
  FROM world_state
 WHERE id = 1`

// loadSettingsSQL reads every setting row. Caller-side filtering is
// fine — the table is small (well under 1000 rows even at full
// production seed).
const loadSettingsSQL = `SELECT key, value FROM setting WHERE value IS NOT NULL`

// upsertSettingSQL writes one kv setting row. Used by SaveMutableSettings for
// the runtime-tunable subset only (NOT a full settings replace). value is text;
// callers format floats/bools to the same string shape the loader parses.
// Each save has all of them and nearly none has changed. The WHERE leaves those
// alone: else each save would write a new version of every row.
const upsertSettingSQL = `
INSERT INTO setting (key, value) VALUES ($1, $2)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value
 WHERE setting.value IS DISTINCT FROM EXCLUDED.value`

// upsertWorldStateSQL writes the singleton. Plain UPSERT — no gen
// counter, the row is one-of-one by CHECK constraint.
const upsertWorldStateSQL = `
INSERT INTO world_state (
    id, phase, last_transition_at, last_rotation_at,
    weather, atmosphere, last_needs_tick_at, town_chest_coins, input_shortages, last_carter_at, omens,
    snow_cover_x100, sightings_since, durable_log_seq, market_prices, carts, last_cider_trader_at, save_number, town_wood, town_share, watch_day
) VALUES (
    1, $1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10::jsonb, $11, $12, $13, $14::jsonb, $15::jsonb, $16, $17, $18, $19::jsonb, $20::jsonb
)
ON CONFLICT (id) DO UPDATE SET
    phase              = EXCLUDED.phase,
    last_transition_at = EXCLUDED.last_transition_at,
    last_rotation_at   = EXCLUDED.last_rotation_at,
    weather            = EXCLUDED.weather,
    atmosphere         = EXCLUDED.atmosphere,
    last_needs_tick_at = EXCLUDED.last_needs_tick_at,
    town_chest_coins   = EXCLUDED.town_chest_coins,
    input_shortages    = EXCLUDED.input_shortages,
    last_carter_at     = EXCLUDED.last_carter_at,
    omens              = EXCLUDED.omens,
    snow_cover_x100    = EXCLUDED.snow_cover_x100,
    sightings_since    = EXCLUDED.sightings_since,
    durable_log_seq    = EXCLUDED.durable_log_seq,
    market_prices      = EXCLUDED.market_prices,
    carts              = EXCLUDED.carts,
    last_cider_trader_at = EXCLUDED.last_cider_trader_at,
    save_number        = EXCLUDED.save_number,
    town_wood          = EXCLUDED.town_wood,
    town_share         = EXCLUDED.town_share,
    watch_day          = EXCLUDED.watch_day`

// Load reads the world_state singleton + every setting row, returning
// a fully populated (env, phase, settings) triple. Missing setting rows
// fall back to *Default constants. The singleton row is required —
// pg.errNoWorldState surfaces if no row exists at id=1 (should never
// happen post-migration; defensive against fresh deploys without the
// ZBBS-038 seed).
//
// Runs against the pool directly (no Tx) — read-only restart path.
// Same posture as other repos' LoadAll.
func (r *EnvironmentRepo) Load(ctx context.Context) (sim.WorldEnvironment, sim.Phase, sim.WorldSettings, error) {
	env, phase, err := r.loadWorldState(ctx)
	if err != nil {
		return sim.WorldEnvironment{}, sim.Phase(""), sim.WorldSettings{}, err
	}
	values, err := r.loadSettings(ctx)
	if err != nil {
		return sim.WorldEnvironment{}, sim.Phase(""), sim.WorldSettings{}, err
	}
	settings := buildSettings(values)
	return env, phase, settings, nil
}

// loadWorldState reads the singleton row into a WorldEnvironment +
// Phase. The phase column has a CHECK ('day' | 'night') so any
// well-formed row decodes cleanly into sim.Phase.
func (r *EnvironmentRepo) loadWorldState(ctx context.Context) (sim.WorldEnvironment, sim.Phase, error) {
	var (
		phase               string
		lastTransitionAt    time.Time
		lastRotationAt      time.Time
		weather, atmosphere string
		lastNeedsTickAt     *time.Time
		townChest           int
		inputShortages      []byte
		lastCarterAt        *time.Time
		omens               []byte
		snowCoverX100       int
		sightingsSince      *time.Time
		durableLogSeq       int64
		marketPrices        []byte
		carts               []byte
		lastCiderTraderAt   *time.Time
		saveNumber          int64
		townWood            int
		townShare           []byte
		watchDay            []byte
	)
	err := r.pool.QueryRow(ctx, loadWorldStateSQL).Scan(
		&phase, &lastTransitionAt, &lastRotationAt,
		&weather, &atmosphere, &lastNeedsTickAt,
		&townChest, &inputShortages, &lastCarterAt, &omens, &snowCoverX100, &sightingsSince,
		&durableLogSeq, &marketPrices, &carts, &lastCiderTraderAt, &saveNumber, &townWood, &townShare, &watchDay,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sim.WorldEnvironment{}, sim.Phase(""),
				fmt.Errorf("pg environment Load: world_state row missing (expected id=1 — seeded by ZBBS-038 / renamed by ZBBS-WORK-242): %w", err)
		}
		return sim.WorldEnvironment{}, sim.Phase(""),
			fmt.Errorf("pg environment Load: world_state query: %w", err)
	}
	env := sim.WorldEnvironment{
		LastTransitionAt: lastTransitionAt,
		LastRotationAt:   lastRotationAt,
		Weather:          weather,
		Atmosphere:       atmosphere,
		TownChest:        townChest,
		TownWood:         townWood,
		// The snow cover (LLM-850), clamped so an out-of-band edit cannot put more
		// snow on the village than the sweep can ever melt off in a season.
		SnowCoverX100: min(max(snowCoverX100, 0), sim.SnowCoverMax*100),
		DurableLogSeq: durableLogSeq,
		SaveNumber:    saveNumber,
	}
	if lastNeedsTickAt != nil {
		env.LastNeedsTickAt = *lastNeedsTickAt
	}
	// Carter cooldown anchor (carter.go): NULL = no carter has come yet.
	if lastCarterAt != nil {
		env.LastCarterAt = *lastCarterAt
	}
	// The same for the cider mill's trader (cider_trader.go).
	if lastCiderTraderAt != nil {
		env.LastCiderTraderAt = *lastCiderTraderAt
	}
	// Sighting coverage start (LLM-1110): NULL = no sighting sweep has run yet.
	if sightingsSince != nil {
		env.SightingsSince = *sightingsSince
	}
	// Standing input shortages (LLM-656): a jsonb array, '[]' when none. A
	// malformed document (only reachable from an out-of-band edit) is logged and
	// read as no shortages — the daily sweep rebuilds the record from live
	// inventory, so the cost is a delayed peddler, never a failed boot.
	if len(inputShortages) > 0 {
		var shortages []sim.InputShortage
		if err := json.Unmarshal(inputShortages, &shortages); err != nil {
			log.Printf("pg environment Load: world_state.input_shortages unreadable (%v); starting with none", err)
		} else {
			env.InputShortages = shortages
		}
	}
	// Market prices (LLM-1379): a jsonb object keyed by good, '{}' when none. A
	// malformed document (only reachable from an out-of-band edit) is logged and
	// read as no prices — every good then starts again at its reference, a
	// setback for the market and never a failed boot.
	if len(marketPrices) > 0 {
		var prices map[sim.ItemKind]sim.MarketPrice
		if err := json.Unmarshal(marketPrices, &prices); err != nil {
			log.Printf("pg environment Load: world_state.market_prices unreadable (%v); starting with none", err)
		} else {
			env.MarketPrices = prices
		}
	}
	// The carts (LLM-1578, LLM-1582): NULL when the village has none. An unreadable one
	// is logged and left out: an operator can put it back, and the boot goes on.
	if len(carts) > 0 {
		if env.Carts, err = decodeCarts(carts); err != nil {
			log.Printf("pg environment Load: world_state.carts: %v; starting without it", err)
		}
	}
	// Omens (LLM-843): a jsonb object, '{}' when none. A malformed document (only
	// reachable from an out-of-band edit) is logged and read as an empty record —
	// the cost is a forgotten cooldown and an armed omen dropped, never a failed boot.
	if len(omens) > 0 {
		var record sim.OmenRecord
		if err := json.Unmarshal(omens, &record); err != nil {
			log.Printf("pg environment Load: world_state.omens unreadable (%v); starting with none", err)
		} else {
			env.Omens = record
		}
	}
	// The town's firewood for the houses in want (LLM-1581): a jsonb object, '{}' when none.
	// An unreadable one is logged and read as none: some wood is lost, never a boot.
	if len(townShare) > 0 {
		var share sim.TownShare
		if err := json.Unmarshal(townShare, &share); err != nil {
			log.Printf("pg environment Load: world_state.town_share unreadable (%v); starting with none", err)
		} else {
			env.TownShare = share
		}
	}
	// Today's night watches (LLM-1623): a jsonb object, '{}' when none. An unreadable one is
	// logged and read as none: somebody may be paid twice that day, and the boot goes on.
	if len(watchDay) > 0 {
		var day sim.WatchDay
		if err := json.Unmarshal(watchDay, &day); err != nil {
			log.Printf("pg environment Load: world_state.watch_day unreadable (%v); starting with none", err)
		} else {
			env.WatchDay = day
		}
	}
	// Now and LastAtmosphereRefreshAt are restart-lossy / live-clock —
	// not stored. LoadWorld stamps LoadedAt separately.
	return env, sim.Phase(phase), nil
}

// loadSettings reads every non-NULL setting row into a key→value map.
// Drives the per-field parse helpers below.
func (r *EnvironmentRepo) loadSettings(ctx context.Context) (map[string]string, error) {
	rows, err := r.pool.Query(ctx, loadSettingsSQL)
	if err != nil {
		return nil, fmt.Errorf("pg environment Load: setting query: %w", err)
	}
	defer rows.Close()
	values := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("pg environment Load: setting scan: %w", err)
		}
		values[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg environment Load: setting iter: %w", err)
	}
	return values, nil
}

// DefaultSettings is each setting with the value that it has when the table has no row for it.
func DefaultSettings() map[string]string {
	s := buildSettings(map[string]string{})
	return sim.ReadAllSettings(&s)
}

// buildSettings populates a sim.WorldSettings from the raw kv map.
// Every field has a default fallback; missing or malformed rows log
// a warning (via the helper) and use the default.
//
// Field ordering matches sim.WorldSettings declaration order so a
// reader can audit the loader against the struct top-to-bottom.
func buildSettings(values map[string]string) sim.WorldSettings {
	s := sim.WorldSettings{}

	s.CheckpointInterval = parseDurationSetting(values, "checkpoint_interval_seconds", 60*time.Second)

	s.DawnTime = parseStringSetting(values, "world_dawn_time", sim.DefaultDawn)
	s.DuskTime = parseStringSetting(values, "world_dusk_time", sim.DefaultDusk)
	s.RotationTime = parseStringSetting(values, "world_rotation_time", sim.DefaultRotationTime)
	s.Timezone = parseStringSetting(values, "world_timezone", sim.DefaultTimezone)
	if loc, err := time.LoadLocation(s.Timezone); err == nil {
		s.Location = loc
	} else {
		log.Printf("pg environment: invalid world_timezone=%q (%v) — falling back to %s",
			s.Timezone, err, sim.DefaultTimezone)
		s.Timezone = sim.DefaultTimezone
		s.Location, _ = time.LoadLocation(sim.DefaultTimezone)
	}
	s.VillageMonthOverride = parseIntSetting(values, "village_month_override", 0)

	s.ZoomMinAdmin = parseFloatSetting(values, "world_zoom_min_admin", sim.DefaultZoomMinAdmin)
	s.ZoomMinRegular = parseFloatSetting(values, "world_zoom_min_regular", sim.DefaultZoomMinRegular)
	s.NightColor = parseNightColor(values)
	// LLM-1622: nobody may open the night watch until an operator names a player.
	s.TestGames = parseStringSetting(values, "test_games", "")
	s.VillageName = parseVillageName(values)
	s.VillageID = parseVillageID(values)
	s.CoordinatorAddress = parseStringSetting(values, "coordinator_address", "")
	s.PrivacyPolicy = parseStringSetting(values, "privacy_policy", "")

	s.AgentTicksPaused = parseBoolSetting(values, "agent_ticks_paused", false)

	s.LodgingCheckOutHour = parseIntSetting(values, "lodging_check_out_hour", 11)
	s.LodgingBedtimeHour = parseIntSetting(values, "lodging_bedtime_hour", sim.DefaultLodgingBedtimeHour)
	s.LodgingDefaultWeeklyRate = parseIntSetting(values, "lodging_default_weekly_rate", 28)
	s.ShiftLatenessWindowMinutes = parseIntSetting(values, "shift_lateness_window_minutes", sim.DefaultShiftLatenessWindowMinutes)
	s.CloseEarlyWindowMinutes = parseIntSetting(values, "close_early_window_minutes", sim.DefaultCloseEarlyWindowMinutes)
	s.NPCSleepMaxDurationHours = parseIntSetting(values, "npc_sleep_max_duration_hours", sim.DefaultNPCSleepMaxDurationHours)

	// Constable rounds (LLM-514). Seeded to the defaults so GET /settings reports a
	// concrete value and the checkpoint round-trips a number; a persisted 0 interval
	// survives as "rounds disabled" (parseDurationSetting honors a present 0).
	s.ConstableRoundsInterval = parseDurationSetting(values, "constable_rounds_interval_seconds", sim.DefaultConstableRoundsInterval)

	s.NeedsTickAmount = parseIntSetting(values, "attribute_tick_amount", sim.DefaultNeedsTickAmount)
	s.NeedThresholds = loadNeedThresholds(values)
	s.MovementFatiguePerTileX100 = parseIntSetting(values, "movement_fatigue_per_tile_x100", sim.DefaultMovementFatiguePerTileX100)
	s.TirednessRecoveryPerMinuteX100 = parseIntSetting(values, "tiredness_recovery_per_minute_x100", sim.DefaultTirednessRecoveryPerMinuteX100)
	s.RestockReorderPct = parseIntSetting(values, "restock_reorder_pct", sim.DefaultRestockReorderPct)

	// Stall wear & repair (LLM-118).
	s.StallWearPerCoin = parseIntSetting(values, "stall_wear_per_coin", sim.DefaultStallWearPerCoin)
	s.StallWearRepairThreshold = parseIntSetting(values, "stall_wear_repair_threshold", sim.DefaultStallWearRepairThreshold)
	s.StallWearDegradeThreshold = parseIntSetting(values, "stall_wear_degrade_threshold", sim.DefaultStallWearDegradeThreshold)
	s.StallNailsPerRepair = parseIntSetting(values, "stall_nails_per_repair", sim.DefaultStallNailsPerRepair)
	s.StallBoardsPerRepair = max(0, parseIntSetting(values, "stall_boards_per_repair", 0))
	s.StallRepairDurationSeconds = parseIntSetting(values, "stall_repair_duration_seconds", sim.DefaultStallRepairDurationSeconds)
	s.StallDegradedProducePct = parseIntSetting(values, "stall_degraded_produce_pct", sim.DefaultStallDegradedProducePct)

	// Equipment service (LLM-648).
	s.EquipmentServiceDueThreshold = parseIntSetting(values, "equipment_service_due_threshold", sim.DefaultEquipmentServiceDueThreshold)
	s.EquipmentServiceDurationSeconds = parseIntSetting(values, "equipment_service_duration_seconds", sim.DefaultEquipmentServiceDurationSeconds)
	s.WrightServiceOrderHours = parseIntSetting(values, "wright_service_order_hours", sim.DefaultWrightServiceOrderHours)

	// Farm upkeep wealth tax (LLM-215).
	s.FarmUpkeepFloor = parseIntSetting(values, "farm_upkeep_floor", sim.DefaultFarmUpkeepFloor)
	s.FarmUpkeepCoinsPerShovel = parseIntSetting(values, "farm_upkeep_coins_per_shovel", sim.DefaultFarmUpkeepCoinsPerShovel)

	// Estate rate (LLM-652).
	s.EstateRateFloor = parseIntSetting(values, "estate_rate_floor", sim.DefaultEstateRateFloor)
	s.EstateRatePctPerDay = parseIntSetting(values, "estate_rate_pct_per_day", sim.DefaultEstateRatePctPerDay)
	s.ConstableWagePerDay = parseIntSetting(values, "constable_wage_per_day", sim.DefaultConstableWagePerDay)

	// Damage events and public works (LLM-654).
	s.WellDamageChancePermille = parseIntSetting(values, "well_damage_chance_permille", sim.DefaultWellDamageChancePermille)
	s.WellDamageStormChancePermille = parseIntSetting(values, "well_damage_storm_chance_permille", sim.DefaultWellDamageStormChancePermille)
	s.WellDamageUseReference = parseIntSetting(values, "well_damage_use_reference", sim.DefaultWellDamageUseReference)
	s.WellDamageMinGapHours = parseIntSetting(values, "well_damage_min_gap_hours", sim.DefaultWellDamageMinGapHours)
	s.PublicWorksBounty = parseIntSetting(values, "public_works_bounty", sim.DefaultPublicWorksBounty)
	s.PublicWorksRepairSeconds = parseIntSetting(values, "public_works_repair_seconds", sim.DefaultPublicWorksRepairSeconds)
	s.PublicWorksChestReserve = parseIntSetting(values, "public_works_chest_reserve", sim.DefaultPublicWorksChestReserve)
	s.BusinessDamageChancePermille = parseIntSetting(values, "business_damage_chance_permille", sim.DefaultBusinessDamageChancePermille)
	s.BusinessDamageStormChancePermille = parseIntSetting(values, "business_damage_storm_chance_permille", sim.DefaultBusinessDamageStormChancePermille)
	s.BusinessDamageWearReference = parseIntSetting(values, "business_damage_wear_reference", sim.DefaultBusinessDamageWearReference)
	s.BusinessDamageMinGapHours = parseIntSetting(values, "business_damage_min_gap_hours", sim.DefaultBusinessDamageMinGapHours)
	s.PublicWorksBusinessBounty = parseIntSetting(values, "public_works_business_bounty", sim.DefaultPublicWorksBusinessBounty)
	s.PublicWorksBusinessRepairSeconds = parseIntSetting(values, "public_works_business_repair_seconds", sim.DefaultPublicWorksBusinessRepairSeconds)
	s.RoadDamageChancePermille = parseIntSetting(values, "road_damage_chance_permille", sim.DefaultRoadDamageChancePermille)
	s.RoadDamageStormChancePermille = parseIntSetting(values, "road_damage_storm_chance_permille", sim.DefaultRoadDamageStormChancePermille)
	s.RoadDamageMinGapHours = parseIntSetting(values, "road_damage_min_gap_hours", sim.DefaultRoadDamageMinGapHours)
	s.PublicWorksRoadBounty = parseIntSetting(values, "public_works_road_bounty", sim.DefaultPublicWorksRoadBounty)
	s.PublicWorksRoadRepairSeconds = parseIntSetting(values, "public_works_road_repair_seconds", sim.DefaultPublicWorksRoadRepairSeconds)
	s.RoadStumpDays = parseIntSetting(values, "road_stump_days", sim.DefaultRoadStumpDays)
	s.PCRepairWellSteps = parseIntSetting(values, "pc_repair_well_steps", sim.DefaultPCRepairWellSteps)
	s.PCRepairWellStepGapMs = parseIntSetting(values, "pc_repair_well_step_gap_ms", sim.DefaultPCRepairWellStepGapMs)
	s.PCRepairBusinessSteps = parseIntSetting(values, "pc_repair_business_steps", sim.DefaultPCRepairBusinessSteps)
	s.PCRepairBusinessStepGapMs = parseIntSetting(values, "pc_repair_business_step_gap_ms", sim.DefaultPCRepairBusinessStepGapMs)
	s.PCRepairRoadSteps = parseIntSetting(values, "pc_repair_road_steps", sim.DefaultPCRepairRoadSteps)
	s.PCRepairRoadStepGapMs = parseIntSetting(values, "pc_repair_road_step_gap_ms", sim.DefaultPCRepairRoadStepGapMs)
	s.PCRepairIdleSeconds = parseIntSetting(values, "pc_repair_idle_seconds", sim.DefaultPCRepairIdleSeconds)
	s.PCRepairHardCoins = parseIntSetting(values, "pc_repair_hard_coins", sim.DefaultPCRepairHardCoins)
	s.PitchSeconds = parseIntSetting(values, "pitch_seconds", sim.DefaultPitchSeconds)
	s.StrikeSeconds = parseIntSetting(values, "strike_seconds", sim.DefaultStrikeSeconds)
	s.TentRestFloor = parseIntSetting(values, "tent_rest_floor", sim.DefaultTentRestFloor)
	s.TentRestFloorFire = parseIntSetting(values, "tent_rest_floor_fire", sim.DefaultTentRestFloorFire)
	s.CampFireBurnMinutes = parseIntSetting(values, "camp_fire_burn_minutes", sim.DefaultCampFireBurnMinutes)
	s.CampFireDyingMinutes = parseIntSetting(values, "camp_fire_dying_minutes", sim.DefaultCampFireDyingMinutes)
	s.MinorWorksChancePermille = parseIntSetting(values, "minor_works_chance_permille", sim.DefaultMinorWorksChancePermille)
	s.MinorWorksOpenCap = parseIntSetting(values, "minor_works_open_cap", sim.DefaultMinorWorksOpenCap)
	s.MinorWorksTTLHours = parseIntSetting(values, "minor_works_ttl_hours", sim.DefaultMinorWorksTTLHours)
	s.PublicWorksMinorBounty = parseIntSetting(values, "public_works_minor_bounty", sim.DefaultPublicWorksMinorBounty)
	s.PCRepairMinorSteps = parseIntSetting(values, "pc_repair_minor_steps", sim.DefaultPCRepairMinorSteps)
	s.PCRepairMinorStepGapMs = parseIntSetting(values, "pc_repair_minor_step_gap_ms", sim.DefaultPCRepairMinorStepGapMs)
	s.OmenChancePermille = parseIntSetting(values, "omen_chance_permille", sim.DefaultOmenChancePermille)
	s.OmenCooldownDays = parseIntSetting(values, "omen_cooldown_days", sim.DefaultOmenCooldownDays)
	s.OmenLapseHours = parseIntSetting(values, "omen_lapse_hours", sim.DefaultOmenLapseHours)
	s.OmenPCChancePermille = parseIntSetting(values, "omen_pc_chance_permille", sim.DefaultOmenPCChancePermille)
	s.OmenWardHorseshoePermille = parseIntSetting(values, "omen_ward_horseshoe_permille", sim.DefaultOmenWardHorseshoePermille)
	s.OmenWardWitchBottlePermille = parseIntSetting(values, "omen_ward_witch_bottle_permille", sim.DefaultOmenWardWitchBottlePermille)
	s.OmenWardWantDays = parseIntSetting(values, "omen_ward_want_days", sim.DefaultOmenWardWantDays)

	// Snow cover (LLM-850). Rates are clamped like the cold rates: a negative
	// melt would be read as building. A tier threshold of 0 leaves that tier out,
	// so 0 is in range there too.
	s.SnowBuildPerMinuteX100 = clampNonNegSetting(values, "snow_build_per_minute_x100", sim.DefaultSnowBuildPerMinuteX100, &s.SettingWarnings)
	s.SnowMeltDayPerMinuteX100 = clampNonNegSetting(values, "snow_melt_day_per_minute_x100", sim.DefaultSnowMeltDayPerMinuteX100, &s.SettingWarnings)
	s.SnowMeltNightPerMinuteX100 = clampNonNegSetting(values, "snow_melt_night_per_minute_x100", sim.DefaultSnowMeltNightPerMinuteX100, &s.SettingWarnings)
	s.SnowTierDusting = clampNonNegSetting(values, "snow_tier_dusting", sim.DefaultSnowTierDusting, &s.SettingWarnings)
	s.SnowTierLight = clampNonNegSetting(values, "snow_tier_light", sim.DefaultSnowTierLight, &s.SettingWarnings)
	s.SnowTierDeep = clampNonNegSetting(values, "snow_tier_deep", sim.DefaultSnowTierDeep, &s.SettingWarnings)

	// Cold exposure + hearth (LLM-412). Every cold knob is a per-minute rate, a
	// multiplier, or a percentage — all of which must be >= 0 (a negative recovery
	// rate would FLIP recovery into accrual, `return -setting` going positive; a
	// negative accrual/cap/multiplier/sap is likewise nonsense). 0 is IN RANGE for
	// each — its meaning varies (no accrual / a coat is full relief / no sap / the
	// night multiplier's `> 0` guard selects the plain daytime rate) but is never
	// itself invalid — so the floor is 0, not the default. clampNonNegSetting clamps
	// a negative to 0 and records a SettingWarning (LLM-439) so the umbilical
	// /settings surface shows the bad config rather than silently correcting it —
	// keeping the always-live village booting on a fat-fingered deploy. The runtime
	// guards in coldRatePerMinuteX100 (the accrual/garment `g >= 0` gates and the
	// recovery-branch max(0, …) floors) stay as defense in depth.
	s.ColdStormOutdoorsPerMinuteX100 = clampNonNegSetting(values, "cold_storm_outdoors_per_minute_x100", sim.DefaultColdStormOutdoorsPerMinuteX100, &s.SettingWarnings)
	s.ColdStormIndoorsPerMinuteX100 = clampNonNegSetting(values, "cold_storm_indoors_per_minute_x100", sim.DefaultColdStormIndoorsPerMinuteX100, &s.SettingWarnings)
	s.ColdWarmGarmentPerMinuteX100 = clampNonNegSetting(values, "cold_warm_garment_per_minute_x100", sim.DefaultColdWarmGarmentPerMinuteX100, &s.SettingWarnings)
	s.ColdThreadbareGarmentPerMinuteX100 = clampNonNegSetting(values, "cold_threadbare_garment_per_minute_x100", sim.DefaultColdThreadbareGarmentPerMinuteX100, &s.SettingWarnings)
	s.ColdNightMultiplierX100 = clampNonNegSetting(values, "cold_night_multiplier_x100", sim.DefaultColdNightMultiplierX100, &s.SettingWarnings)
	s.ColdWarmRecoveryPerMinuteX100 = clampNonNegSetting(values, "cold_warm_recovery_per_minute_x100", sim.DefaultColdWarmRecoveryPerMinuteX100, &s.SettingWarnings)
	s.ColdClearRecoveryPerMinuteX100 = clampNonNegSetting(values, "cold_clear_recovery_per_minute_x100", sim.DefaultColdClearRecoveryPerMinuteX100, &s.SettingWarnings)
	s.ColdFrostPerMinuteX100 = clampNonNegSetting(values, "cold_frost_per_minute_x100", sim.DefaultColdFrostPerMinuteX100, &s.SettingWarnings)
	s.ColdWearyChilledPerMinuteX100 = clampNonNegSetting(values, "cold_weary_chilled_per_minute_x100", sim.DefaultColdWearyChilledPerMinuteX100, &s.SettingWarnings)
	s.ColdWearyRedPerMinuteX100 = clampNonNegSetting(values, "cold_weary_red_per_minute_x100", sim.DefaultColdWearyRedPerMinuteX100, &s.SettingWarnings)
	s.ColdProduceSapPct = clampNonNegSetting(values, "cold_produce_sap_pct", sim.DefaultColdProduceSapPct, &s.SettingWarnings)
	s.HearthBurnMinutesPerWood = parseIntSetting(values, "hearth_burn_minutes_per_wood", sim.DefaultHearthBurnMinutesPerWood)
	s.HearthMaxBankMinutes = parseIntSetting(values, "hearth_max_bank_minutes", sim.DefaultHearthMaxBankMinutes)
	s.HearthLowMinutes = parseIntSetting(values, "hearth_low_minutes", sim.DefaultHearthLowMinutes)
	s.TownWoodLow = parseIntSetting(values, "town_wood_low", sim.DefaultTownWoodLow)
	s.TownWoodFull = parseIntSetting(values, "town_wood_full", sim.DefaultTownWoodFull)
	s.HomeWoodEnabled = parseBoolSetting(values, "home_wood_enabled", false)
	s.HomeWoodMinutesPerBundle = clampNonNegSetting(values, "home_wood_minutes_per_bundle", sim.DefaultHomeWoodMinutesPerBundle, &s.SettingWarnings)
	s.HomeFireHoursPerDay = clampNonNegSetting(values, "home_fire_hours_per_day", sim.DefaultHomeFireHoursPerDay, &s.SettingWarnings)
	s.HomeFireHoursEmptyDays = clampNonNegSetting(values, "home_fire_hours_empty_days", sim.DefaultHomeFireHoursEmptyDays, &s.SettingWarnings)
	s.HomeFireWinterPercent = clampNonNegSetting(values, "home_fire_winter_percent", sim.DefaultHomeFireWinterPercent, &s.SettingWarnings)
	s.HomeFireSpringPercent = clampNonNegSetting(values, "home_fire_spring_percent", sim.DefaultHomeFireSpringPercent, &s.SettingWarnings)
	s.HomeFireSummerPercent = clampNonNegSetting(values, "home_fire_summer_percent", sim.DefaultHomeFireSummerPercent, &s.SettingWarnings)
	s.HomeFireAutumnPercent = clampNonNegSetting(values, "home_fire_autumn_percent", sim.DefaultHomeFireAutumnPercent, &s.SettingWarnings)
	s.ColdHomePerMinuteX100 = clampNonNegSetting(values, "cold_home_per_minute_x100", sim.DefaultColdHomePerMinuteX100, &s.SettingWarnings)
	s.TownSharePurse = clampNonNegSetting(values, "town_share_purse", sim.DefaultTownSharePurse, &s.SettingWarnings)
	s.TownShareLoad = clampNonNegSetting(values, "town_share_load", sim.DefaultTownShareLoad, &s.SettingWarnings)
	s.StokeWoodPerStoke = parseIntSetting(values, "stoke_wood_per_stoke", sim.DefaultStokeWoodPerStoke)
	s.StokeDurationSeconds = parseIntSetting(values, "stoke_duration_seconds", sim.DefaultStokeDurationSeconds)
	s.LanternCandleMinutes = parseIntSetting(values, "lantern_candle_minutes", sim.DefaultLanternCandleMinutes)

	// Garment wear (LLM-422).
	s.GarmentWearPerMinute = parseIntSetting(values, "garment_wear_per_minute", sim.DefaultGarmentWearPerMinute)
	s.GarmentThreadbareFractionX100 = parseIntSetting(values, "garment_threadbare_fraction_x100", sim.DefaultGarmentThreadbareFractionX100)

	// Reactor evaluator tunables.
	s.ReactorJitterMin = parseDurationSetting(values, "reactor_jitter_min_ms", 1*time.Second)
	s.ReactorJitterMax = parseDurationSetting(values, "reactor_jitter_max_ms", 4*time.Second)
	s.ReactorEvaluatorCadence = parseDurationSetting(values, "reactor_evaluator_cadence_ms", 250*time.Millisecond)
	s.MaxWarrantAge = parseDurationSetting(values, "max_warrant_age_seconds", 90*time.Second)
	s.MaxReactorTicksPerActorPerMinute = parseIntSetting(values, "max_reactor_ticks_per_actor_per_minute", 0)
	s.MaxWarrantsPerActor = parseIntSetting(values, "max_warrants_per_actor", 16)
	s.MinReactorTickGap = parseDurationSetting(values, "min_reactor_tick_gap_ms", 5*time.Second)
	s.LaborBookingWakeLead = parseDurationSetting(values, "labor_booking_wake_lead_minutes", sim.DefaultLaborBookingWakeLead)
	s.LaborReplyCadence = parseDurationSetting(values, "labor_reply_cadence_ms", 3*time.Minute)
	s.AdmissionBackoff = parseDurationSetting(values, "admission_backoff_ms", 250*time.Millisecond)
	s.TickWorkerCount = parseIntSetting(values, "tick_worker_count", 1)

	// Degeneracy observer (LLM-94, engine/sim/degeneracy.go). OFF by default —
	// set degeneracy_thin_after_ticks to a positive value to enable it. The
	// three Stage-2 sub-knobs fall back to safe defaults (20 ticks / 15m / 5m,
	// owned by the resolvers in degeneracy.go) when left 0.
	s.DegeneracyThinAfterTicks = parseIntSetting(values, "degeneracy_thin_after_ticks", 0)
	s.DegeneracyThrottleAfterTicks = parseIntSetting(values, "degeneracy_throttle_after_ticks", 0)
	s.DegeneracyThrottleMinDuration = parseDurationSetting(values, "degeneracy_throttle_min_duration_minutes", 0)
	s.DegeneracyThrottleBackoff = parseDurationSetting(values, "degeneracy_throttle_backoff_minutes", 0)
	// Oscillation arm (LLM-124). All fall back to safe defaults (8 / 3 / 2,
	// owned by the resolvers in degeneracy.go) when left 0; active only while
	// the observer above is enabled.
	s.DegeneracyOscillationWindow = parseIntSetting(values, "degeneracy_oscillation_window", 0)
	s.DegeneracyOscillationMinTransitions = parseIntSetting(values, "degeneracy_oscillation_min_transitions", 0)
	s.DegeneracyOscillationMaxDistinct = parseIntSetting(values, "degeneracy_oscillation_max_distinct", 0)

	// Staleness decay for level-triggered warrants (LLM-233,
	// engine/sim/stale_wake.go). ON by default — the gate keys on an exact
	// situation-fingerprint equality (not a heuristic) and any real change or
	// salient warrant lifts it instantly. Set stale_wake_decay_base_seconds
	// to 0 to disable. The cap falls back to 30m (owned by the resolver in
	// stale_wake.go) when left 0.
	s.StaleWakeDecayBase = parseDurationSetting(values, "stale_wake_decay_base_seconds", time.Minute)
	s.StaleWakeDecayCap = parseDurationSetting(values, "stale_wake_decay_cap_minutes", 0)

	// Idle backstop.
	s.IdleBackstopThreshold = parseDurationSetting(values, "idle_backstop_threshold_minutes", 30*time.Minute)
	s.IdleBackstopSweepInterval = parseDurationSetting(values, "idle_backstop_sweep_interval_minutes", 5*time.Minute)

	// Red-need backstop (ZBBS-HOME-363). Base is the floor re-warrant gap
	// for a red-need idle actor; the per-actor backoff doubles it each
	// no-progress sweep up to the max (= idle-backstop rate, bounding stuck
	// cost). Sweep interval sets detection latency for a newly-red actor.
	s.RedNeedBackstopBaseDelay = parseDurationSetting(values, "red_need_backstop_base_delay_seconds", 90*time.Second)
	s.RedNeedBackstopMaxDelay = parseDurationSetting(values, "red_need_backstop_max_delay_minutes", 30*time.Minute)
	s.RedNeedBackstopSweepInterval = parseDurationSetting(values, "red_need_backstop_sweep_interval_seconds", 30*time.Second)

	// Atmosphere refresh cascade.
	s.AtmosphereRefreshInterval = parseDurationSetting(values, "atmosphere_refresh_interval_hours", 4*time.Hour)

	// Storm weather cascade (LLM-117). Minute-granularity keys so dev /
	// staging can tune the auto-cadence right down for testing without a
	// rebuild (the umbilical /weather force-path is the instant test tool;
	// these govern the unattended cadence).
	s.StormInterval = parseDurationSetting(values, "storm_interval_minutes", 180*time.Minute)
	s.StormDuration = parseDurationSetting(values, "storm_duration_minutes", 15*time.Minute)

	// Action-log substrate.
	s.ActionLogRetention = parseDurationSetting(values, "action_log_retention_hours", 48*time.Hour)
	s.ActionLogSweepInterval = parseDurationSetting(values, "action_log_sweep_interval_hours", 1*time.Hour)

	// Visitor cascade.
	// LLM-626: the three-flow spawn rolls (replacing the retired master
	// visitor_spawn_chance_permille + visitor_passer_through_chance_permille).
	s.VisitorMerchantTrickleChancePermille = parseIntSetting(values, "visitor_merchant_trickle_chance_permille", sim.DefaultVisitorMerchantTrickleChancePermille)
	s.VisitorMerchantCorrectionChancePermille = parseIntSetting(values, "visitor_merchant_correction_chance_permille", sim.DefaultVisitorMerchantCorrectionChancePermille)
	s.VisitorPasserSpawnChancePermille = parseIntSetting(values, "visitor_passer_spawn_chance_permille", sim.DefaultVisitorPasserSpawnChancePermille)
	s.VisitorMaxConcurrent = parseIntSetting(values, "visitor_max_concurrent", 2)
	s.VisitorTickInterval = parseDurationSetting(values, "visitor_tick_interval_seconds", 60*time.Second)
	// LLM-372: returner comeback window (wall-clock days).
	s.VisitorReturnMinDays = parseIntSetting(values, "visitor_return_min_days", sim.DefaultVisitorReturnMinDays)
	s.GuestsMaxPresent = parseIntSetting(values, "guests_max_present", sim.DefaultGuestsMaxPresent)
	s.PlayerSightTiles = parseIntSetting(values, "player_sight_tiles", sim.DefaultPlayerSight)
	s.PlayerJourneysPerDay = parseIntSetting(values, "player_journeys_per_day", sim.DefaultPlayerJourneysPerDay)
	s.GuestsMaxNewPerDay = parseIntSetting(values, "guests_max_new_per_day", sim.DefaultGuestsMaxNewPerDay)
	s.GuestMaxCoins = parseIntSetting(values, "guest_max_coins", sim.DefaultGuestMaxCoins)
	s.GuestMaxGoods = parseIntSetting(values, "guest_max_goods", sim.DefaultGuestMaxGoods)
	s.JourneyMaxCoins = parseIntSetting(values, "journey_max_coins", sim.DefaultJourneyMaxCoins)
	s.JourneyMaxGoods = parseIntSetting(values, "journey_max_goods", sim.DefaultJourneyMaxGoods)
	s.ForeignGoods = parseBoolSetting(values, "foreign_goods", true)
	s.ForeignGoodsPerVillage = parseIntSetting(values, "foreign_goods_per_village", sim.DefaultForeignGoodsPerVillage)
	s.ForeignGoodsMax = parseIntSetting(values, "foreign_goods_max", sim.DefaultForeignGoodsMax)
	s.TravelerTurnsPerDay = parseIntSetting(values, "traveler_turns_per_day", sim.DefaultTravelerTurnsPerDay)
	s.TravelMaxAway = parseIntSetting(values, "travel_max_away", sim.DefaultTravelMaxAway)
	s.TravelEveryDays = parseIntSetting(values, "travel_every_days", sim.DefaultTravelEveryDays)
	s.VisitorReturnMaxDays = parseIntSetting(values, "visitor_return_max_days", sim.DefaultVisitorReturnMaxDays)
	// LLM-410: wholesale factor pack + purse.
	s.VisitorFactorPackUnits = parseIntSetting(values, "visitor_factor_pack_units", sim.DefaultVisitorFactorPackUnits)
	s.VisitorFactorPurseMin = parseIntSetting(values, "visitor_factor_purse_min", sim.DefaultVisitorFactorPurseMin)
	s.VisitorFactorPurseMax = parseIntSetting(values, "visitor_factor_purse_max", sim.DefaultVisitorFactorPurseMax)
	// LLM-442: iron shipment size per factor visit.
	s.VisitorFactorIronUnits = parseIntSetting(values, "visitor_factor_iron_units", sim.DefaultVisitorFactorIronUnits)
	// LLM-444: salt shipment size per factor visit.
	s.VisitorFactorSaltUnits = parseIntSetting(values, "visitor_factor_salt_units", sim.DefaultVisitorFactorSaltUnits)
	// LLM-625: thread shipment size per factor visit.
	s.VisitorFactorThreadUnits = parseIntSetting(values, "visitor_factor_thread_units", sim.DefaultVisitorFactorThreadUnits)
	// Shortage peddler (LLM-656): days defaults only when the key is absent (0 is
	// the explicit off-switch), batches re-defaults at the consumer when zero.
	s.ShortagePeddlerDays = parseIntSetting(values, "shortage_peddler_days", sim.DefaultShortagePeddlerDays)
	s.ShortagePeddlerBatches = parseIntSetting(values, "shortage_peddler_batches", sim.DefaultShortagePeddlerBatches)
	// Carter (carter.go): days defaults only when the key is absent (0 is the
	// explicit off-switch), the thresholds re-default at the consumer when zero.
	s.CarterDays = parseIntSetting(values, "carter_days", sim.DefaultCarterDays)
	s.CiderTraderDays = parseIntSetting(values, "cider_trader_days", sim.DefaultCiderTraderDays)
	s.CourtSittingTime = parseStringSetting(values, "court_sitting_time", sim.DefaultCourtSittingTime)
	s.CourtDailyCaseLimit = parseIntSetting(values, "court_daily_case_limit", sim.DefaultCourtDailyCaseLimit)
	// LLM-1321: the live court is off until an operator switches it on.
	s.CourtLive = parseBoolSetting(values, "court_live", false)
	s.CourtReadingLead = parseDurationSetting(values, "court_reading_lead_minutes", sim.DefaultCourtReadingLead)
	s.CourtCallLead = parseDurationSetting(values, "court_call_lead_minutes", sim.DefaultCourtCallLead)
	s.CourtLimit = parseDurationSetting(values, "court_limit_minutes", sim.DefaultCourtLimit)
	// LLM-1327: the pace of the court while it sits.
	s.CourtLateWait = parseDurationSetting(values, "court_late_wait_minutes", sim.DefaultCourtLateWait)
	s.CourtRulingLead = parseDurationSetting(values, "court_ruling_lead_minutes", sim.DefaultCourtRulingLead)
	s.CourtAfterRuling = parseDurationSetting(values, "court_after_ruling_minutes", sim.DefaultCourtAfterRuling)
	s.CourtLinger = parseDurationSetting(values, "court_linger_minutes", sim.DefaultCourtLinger)
	s.CourtQuiet = parseDurationSetting(values, "court_quiet_seconds", sim.DefaultCourtQuiet)
	s.CourtRounds = parseIntSetting(values, "court_rounds", sim.DefaultCourtRounds)
	s.CourtVillagerWait = parseDurationSetting(values, "court_villager_wait_seconds", sim.CourtVillagerWait)
	s.CourtPlayerWait = parseDurationSetting(values, "court_player_wait_seconds", sim.CourtPlayerWait)
	s.CourtRoomPlayerWait = parseDurationSetting(values, "court_room_player_wait_seconds", sim.CourtRoomPlayerWait)
	s.CourtRoomWait = parseDurationSetting(values, "court_room_wait_seconds", sim.CourtRoomWait)
	s.CourtRoomTurns = parseIntSetting(values, "court_room_turns", sim.CourtRoomTurns)
	s.CourtRoomEnough = parseIntSetting(values, "court_room_enough", sim.CourtRoomEnough)
	// LLM-1329: the open floor is on until an operator switches it off.
	s.CourtFloor = parseBoolSetting(values, "court_floor", true)
	s.CourtFloorTime = parseDurationSetting(values, "court_floor_minutes", sim.DefaultCourtFloorTime)
	s.CourtFloorRounds = parseIntSetting(values, "court_floor_rounds", sim.DefaultCourtFloorRounds)
	s.CourtFloorCases = parseIntSetting(values, "court_floor_case_limit", sim.DefaultCourtFloorCases)
	// LLM-1509: nobody gets the court's requests by mail until an operator names an agent.
	s.CourtRequestMailTo = parseStringSetting(values, "court_request_mail_to", "")
	// LLM-1374: a villager's own notes on arrival are off until an operator switches them on.
	s.OwnNotesEnabled = parseBoolSetting(values, "own_notes_enabled", false)
	s.OwnNotesMinScorePct = clampNonNegSetting(values, "own_notes_min_score_pct", sim.DefaultOwnNotesMinScorePct, &s.SettingWarnings)
	s.CarterResidueFloorCoins = parseIntSetting(values, "carter_residue_floor_coins", sim.DefaultCarterResidueFloorCoins)
	s.CarterResidueSpawnCoins = parseIntSetting(values, "carter_residue_spawn_coins", sim.DefaultCarterResidueSpawnCoins)
	s.CarterPurseMax = parseIntSetting(values, "carter_purse_max", sim.DefaultCarterPurseMax)
	// LLM-455: grounded merchant errand — coin-valve band + direction/class weights.
	s.VisitorCoinBandLowPerVillager = parseIntSetting(values, "visitor_coin_band_low_per_villager", 0)
	s.VisitorCoinBandHighPerVillager = parseIntSetting(values, "visitor_coin_band_high_per_villager", 0)
	s.VisitorSellWeightPermille = parseIntSetting(values, "visitor_sell_weight_permille", sim.DefaultVisitorSellWeightPermille)
	s.WinterRegrowFactors = parseWinterRegrowFactors(values)

	// Businessowner cooldowns.
	s.BusinessownerGreetCooldownMinutes = parseIntSetting(values, "businessowner_greet_cooldown_minutes",
		sim.DefaultBusinessownerGreetCooldownMinutes)
	s.BusinessownerFarewellCooldownMinutes = parseIntSetting(values, "businessowner_farewell_cooldown_minutes",
		sim.DefaultBusinessownerFarewellCooldownMinutes)

	// Outdoor scene radius.
	s.DefaultOutdoorSceneRadius = parseIntSetting(values, "default_outdoor_scene_radius", sim.DefaultOutdoorSceneRadiusValue)

	// Scene quote.
	s.SceneQuoteTTL = parseDurationSetting(values, "scene_quote_ttl_minutes", 10*time.Minute)
	s.SceneQuoteSweepCadence = parseDurationSetting(values, "scene_quote_sweep_cadence_seconds", 60*time.Second)

	// Pay ledger.
	s.PayLedgerTTL = parseDurationSetting(values, "pay_ledger_ttl_minutes", 3*time.Minute)
	s.PayLedgerSweepCadence = parseDurationSetting(values, "pay_ledger_sweep_cadence_seconds", 60*time.Second)

	// Order.
	s.OrderTTL = parseDurationSetting(values, "order_ttl_minutes", 10*time.Minute)
	s.OrderSweepCadence = parseDurationSetting(values, "order_sweep_cadence_seconds", 60*time.Second)

	// Huddle silence conclusion (ZBBS-HOME-417).
	s.HuddleSilenceTimeout = parseDurationSetting(values, "huddle_silence_timeout_minutes", sim.HuddleSilenceTimeoutDefault)
	s.HuddleSilenceSweepCadence = parseDurationSetting(values, "huddle_silence_sweep_cadence_seconds", sim.HuddleSilenceSweepCadenceDefault)

	// Huddle liveness window for the noop-skip preflight (LLM-467). Distinct from
	// the silence timeout above: that decides when a conversation is OVER, this
	// decides whether anyone is still talking in it.
	s.HuddleLiveWindow = parseDurationSetting(values, "huddle_live_window_seconds", sim.HuddleLiveWindowDefault)

	// Huddle loop conclusion (LLM-159). huddle_loop_timeout_seconds is the master
	// enable: 0/unset leaves the loop sweep OFF. huddle_loop_max_turns is the
	// LLM-333 endurance arm's no-progress turn budget.
	// huddle_conversation_wind_down_seconds is the LLM-397 lingering arm's clock —
	// how long a conversation may run before it is steered toward a close; the hard
	// conclude lands one huddle_loop_timeout_seconds after that.
	s.HuddleLoopTimeout = parseDurationSetting(values, "huddle_loop_timeout_seconds", 0)
	s.HuddleLoopRepeatPercent = parseIntSetting(values, "huddle_loop_repeat_percent", sim.HuddleLoopRepeatPercentDefault)
	s.HuddleLoopSweepCadence = parseDurationSetting(values, "huddle_loop_sweep_cadence_seconds", sim.HuddleLoopSweepCadenceDefault)
	s.HuddleLoopMaxTurns = parseIntSetting(values, "huddle_loop_max_turns", sim.HuddleLoopMaxTurnsDefault)
	s.HuddleConversationWindDown = parseDurationSetting(values, "huddle_conversation_wind_down_seconds", sim.HuddleConversationWindDownDefault)

	// Seek-work coin ceiling (LLM-194). 0/unset falls back to the default at read time
	// via effectiveSeekWorkCoinCeiling, but seed the default here too so GET /settings
	// reports the live value and the checkpoint round-trips a concrete number.
	s.SeekWorkCoinCeiling = parseIntSetting(values, "seek_work_coin_ceiling", sim.SeekWorkCoinCeilingDefault)

	// Seek-work→eat redirect margin (LLM-276). Seeded like the ceiling so GET /settings
	// reports the live value and the checkpoint round-trips a concrete number; 0/unset
	// falls back to the default at read time via effectiveSeekWorkNeedYieldMargin.
	s.SeekWorkNeedYieldMargin = parseIntSetting(values, "seek_work_need_yield_margin", sim.SeekWorkNeedYieldMarginDefault)

	// Labor produce boost (LLM-224). Unset seeds the default; an explicit 0 sticks
	// and disables the boost (the off-switch, like farm_upkeep_coins_per_shovel).
	s.SpeedInputsByWorkload = parseBoolSetting(values, "speed_inputs_by_workload", true)
	s.LaborProduceBoostPct = parseIntSetting(values, "labor_produce_boost_pct", sim.DefaultLaborProduceBoostPct)

	// Merchant working-capital floor (LLM-294). Unset seeds the default; an explicit 0
	// sticks and disables the conserve gate (the off-switch, like labor_produce_boost_pct).
	s.MerchantCoinFloor = parseIntSetting(values, "merchant_coin_floor", sim.MerchantCoinFloorDefault)

	// Market pricing (LLM-1379). Each key seeds the ticket's default only when it
	// has no row; a live write through /umbilical/settings/set persists at the
	// next checkpoint like every registered key.
	s.Pricing = loadPricingSettings(values)

	// Eco mode (LLM-313). ON by default — unset seeds enabled with the default gaps;
	// an explicit false/0 sticks (eco_enabled false kills the whole feature; a zero
	// gap disables that bucket's throttle individually). Eco paces an unwatched
	// village; it no longer ends its conversations — the LLM-334 arc key
	// (eco_conversation_max_seconds) is retired and ignored, superseded by
	// huddle_conversation_wind_down_seconds above (LLM-397). An existing row for the
	// old key is inert; nothing reads it.
	s.EcoEnabled = parseBoolSetting(values, "eco_enabled", true)
	s.EcoSocialGap = parseDurationSetting(values, "eco_social_gap_seconds", sim.DefaultEcoSocialGap)
	s.EcoEconomyGap = parseDurationSetting(values, "eco_economy_gap_seconds", sim.DefaultEcoEconomyGap)

	// LLM-466: how long a connected client may sit with no player input before it
	// stops counting as an audience and the candle prompt asks. Unlike the gaps a
	// zero here does NOT mean "off" — PCAudienceIdleAfter resolves it back to the
	// default, because "never idle" is exactly the always-an-audience bug this
	// key exists to close.
	s.PCAudienceIdleAfter = parseDurationSetting(values, "eco_audience_idle_seconds", sim.DefaultPCAudienceIdleAfter)

	// Cross-huddle conversation continuity (LLM-170). ON by default — the ring
	// carry-over is pure perception legibility; the loop-state carry is inert
	// unless the loop sweep above is enabled.
	s.HuddleContinuityWindow = parseDurationSetting(values, "huddle_continuity_window_seconds", sim.HuddleContinuityWindowDefault)

	// PC presence staleness (ZBBS-WORK-326).
	s.PCPresenceStaleAfter = parseDurationSetting(values, "pc_presence_stale_seconds", sim.DefaultPCPresenceStaleAfter)

	// Conversation turn-state liveness windows (ZBBS-WORK-370).
	s.PCAwaitReplyWindow = parseDurationSetting(values, "pc_await_reply_window_seconds", sim.DefaultPCAwaitReplyWindow)
	s.NPCAwaitReplyWindow = parseDurationSetting(values, "npc_await_reply_window_seconds", sim.DefaultNPCAwaitReplyWindow)

	return s
}

// loadPricingSettings reads the pricing_* family (LLM-1379). The loader stays
// permissive, as for every other key: a malformed or out-of-range row falls back
// to its default and is logged, so a bad edit cannot stop the village booting;
// the registry refuses the same value on a live write.
func loadPricingSettings(values map[string]string) sim.PricingSettings {
	p := sim.DefaultPricingSettings()
	p.RecomputeInterval = parseDurationSetting(values, "pricing_recompute_interval_seconds", sim.DefaultPricingRecomputeInterval)
	p.MaxStepPctPerDay = parseIntSetting(values, "pricing_max_step_pct_per_day", sim.DefaultPricingMaxStepPctPerDay)
	p.SensitivityPct = parseIntSetting(values, "pricing_sensitivity_pct", sim.DefaultPricingSensitivityPct)
	p.ReversionPctPerDay = parseIntSetting(values, "pricing_reversion_pct_per_day", sim.DefaultPricingReversionPctPerDay)
	p.StaleStepPctPerDay = parseIntSetting(values, "pricing_stale_step_pct_per_day", sim.DefaultPricingStaleStepPctPerDay)
	p.FloorPct = parseIntSetting(values, "pricing_floor_pct", sim.DefaultPricingFloorPct)
	p.CeilingPct = parseIntSetting(values, "pricing_ceiling_pct", sim.DefaultPricingCeilingPct)
	p.CostMarginPct = parseIntSetting(values, "pricing_cost_margin_pct", sim.DefaultPricingCostMarginPct)
	p.WindowDays = parseIntSetting(values, "pricing_window_days", sim.DefaultPricingWindowDays)
	p.TargetCoverDays = parseIntSetting(values, "pricing_target_cover_days", sim.DefaultPricingTargetCoverDays)
	p.DeadbandPct = parseIntSetting(values, "pricing_deadband_pct", sim.DefaultPricingDeadbandPct)
	p.MinSales = parseIntSetting(values, "pricing_min_sales", sim.DefaultPricingMinSales)
	p.StaleDays = parseIntSetting(values, "pricing_stale_days", sim.DefaultPricingStaleDays)
	p.UnmetDemandWeightPct = parseIntSetting(values, "pricing_unmet_demand_weight_pct", sim.DefaultPricingUnmetDemandWeightPct)
	p.MealPurseHigh = parseIntSetting(values, "pricing_meal_purse_high", sim.DefaultPricingMealPurseHigh)
	p.MealPurseLow = parseIntSetting(values, "pricing_meal_purse_low", sim.DefaultPricingMealPurseLow)

	assist := parseStringSetting(values, "pricing_engine_assist", string(sim.DefaultPricingEngineAssist))
	if v, err := sim.ParsePricingAssist(assist); err == nil {
		p.EngineAssist = v
	} else {
		log.Printf("repo/pg: setting pricing_engine_assist: %v; using default %q", err, sim.DefaultPricingEngineAssist)
	}
	overrides := parseStringSetting(values, "pricing_overrides", sim.DefaultPricingOverrides)
	if v, err := sim.ParsePricingOverrides(overrides); err == nil {
		p.Overrides = v
	} else {
		log.Printf("repo/pg: setting pricing_overrides: %v; using none", err)
	}

	// The registry's bounds, applied here as fall-backs to the default. Each
	// value outside them would break a rule outright (a zero target divides by
	// zero, a floor above the reference pins every price), not merely tune it.
	clampPricing := func(key string, v *int, ok bool, def int) {
		if !ok {
			log.Printf("repo/pg: setting %s=%d is out of range; using default %d", key, *v, def)
			*v = def
		}
	}
	for _, f := range []struct {
		key string
		v   *int
		def int
	}{
		{"pricing_max_step_pct_per_day", &p.MaxStepPctPerDay, sim.DefaultPricingMaxStepPctPerDay},
		{"pricing_sensitivity_pct", &p.SensitivityPct, sim.DefaultPricingSensitivityPct},
		{"pricing_reversion_pct_per_day", &p.ReversionPctPerDay, sim.DefaultPricingReversionPctPerDay},
		{"pricing_stale_step_pct_per_day", &p.StaleStepPctPerDay, sim.DefaultPricingStaleStepPctPerDay},
		{"pricing_cost_margin_pct", &p.CostMarginPct, sim.DefaultPricingCostMarginPct},
		{"pricing_deadband_pct", &p.DeadbandPct, sim.DefaultPricingDeadbandPct},
		{"pricing_min_sales", &p.MinSales, sim.DefaultPricingMinSales},
		{"pricing_unmet_demand_weight_pct", &p.UnmetDemandWeightPct, sim.DefaultPricingUnmetDemandWeightPct},
	} {
		clampPricing(f.key, f.v, *f.v >= 0, f.def)
	}
	clampPricing("pricing_floor_pct", &p.FloorPct, p.FloorPct >= 0 && p.FloorPct <= 100, sim.DefaultPricingFloorPct)
	clampPricing("pricing_ceiling_pct", &p.CeilingPct, p.CeilingPct >= 100, sim.DefaultPricingCeilingPct)
	clampPricing("pricing_window_days", &p.WindowDays, p.WindowDays >= 1 && p.WindowDays <= sim.PricingMaxWindowDays, sim.DefaultPricingWindowDays)
	clampPricing("pricing_target_cover_days", &p.TargetCoverDays, p.TargetCoverDays >= 1, sim.DefaultPricingTargetCoverDays)
	clampPricing("pricing_stale_days", &p.StaleDays, p.StaleDays >= 0 && p.StaleDays <= sim.PricingMaxWindowDays, sim.DefaultPricingStaleDays)
	clampPricing("pricing_meal_purse_high", &p.MealPurseHigh, p.MealPurseHigh >= 0 && p.MealPurseHigh <= sim.PricingMaxPurseMultiple, sim.DefaultPricingMealPurseHigh)
	clampPricing("pricing_meal_purse_low", &p.MealPurseLow, p.MealPurseLow >= 0 && p.MealPurseLow <= sim.PricingMaxPurseMultiple, sim.DefaultPricingMealPurseLow)
	if p.RecomputeInterval < sim.PricingMinRecomputeInterval || p.RecomputeInterval > sim.PricingMaxRecomputeInterval {
		log.Printf("repo/pg: setting pricing_recompute_interval_seconds=%d is outside %d..%d; using default %d",
			int64(p.RecomputeInterval/time.Second), int64(sim.PricingMinRecomputeInterval/time.Second),
			int64(sim.PricingMaxRecomputeInterval/time.Second), int64(sim.DefaultPricingRecomputeInterval/time.Second))
		p.RecomputeInterval = sim.DefaultPricingRecomputeInterval
	}
	return p
}

// loadNeedThresholds walks the sim.Needs registry and pulls each
// need's red threshold from the kv map, falling back to the registry's
// DefaultThreshold. Drives off the registry so adding a new need
// slot doesn't require touching this loader.
func loadNeedThresholds(values map[string]string) sim.NeedThresholds {
	out := make(sim.NeedThresholds, len(sim.Needs))
	for _, n := range sim.Needs {
		out[n.Key] = parseIntSetting(values, n.ThresholdSettingKey, n.DefaultThreshold)
	}
	return out
}

// parseStringSetting returns the kv value if present and non-empty;
// otherwise def. Empty strings count as "not set" since we already
// filter NULL at SQL.
func parseStringSetting(values map[string]string, key, def string) string {
	v, ok := values[key]
	if !ok || v == "" {
		return def
	}
	return v
}

// parseWinterRegrowFactors reads winter_regrow_factors (LLM-848). A missing or
// malformed row logs and falls back to the default rather than to no factors, so
// a bad edit cannot quietly turn the winter slowdown off.
func parseWinterRegrowFactors(values map[string]string) map[sim.ItemKind]int {
	raw := parseStringSetting(values, "winter_regrow_factors", sim.DefaultWinterRegrowFactors)
	factors, err := sim.ParseWinterRegrowFactors(raw)
	if err == nil {
		return factors
	}
	log.Printf("repo/pg: setting winter_regrow_factors: %v; using default %q", err, sim.DefaultWinterRegrowFactors)
	factors, _ = sim.ParseWinterRegrowFactors(sim.DefaultWinterRegrowFactors)
	return factors
}

// parseNightColor reads world_night_color (LLM-842). A malformed row logs and
// falls back to the default, like winter_regrow_factors, so a bad edit cannot
// hand the client a colour it cannot parse.
func parseNightColor(values map[string]string) string {
	raw := parseStringSetting(values, "world_night_color", sim.DefaultNightColor)
	v, err := sim.NormalizeNightColor(raw)
	if err == nil {
		return v
	}
	log.Printf("repo/pg: setting world_night_color: %v; using default %q", err, sim.DefaultNightColor)
	return sim.DefaultNightColor
}

// parseVillageName reads village_name (LLM-1541). A name that breaks the rules logs
// and falls back to the default, so a bad edit cannot stop the village.
func parseVillageName(values map[string]string) string {
	name, err := sim.ParseVillageName(parseStringSetting(values, "village_name", sim.DefaultVillageName))
	if err == nil {
		return name
	}
	log.Printf("repo/pg: setting village_name: %v; the village is called %s", err, sim.DefaultVillageName)
	return sim.DefaultVillageName
}

// parseVillageID reads village_id (LLM-1541). The village runs without one too, and the
// engine never makes one: a new id in place of a lost one would make it another village.
func parseVillageID(values map[string]string) string {
	id, err := sim.ParseVillageID(parseStringSetting(values, "village_id", ""))
	if err == nil {
		return id
	}
	log.Printf("repo/pg: this village has no id: %v", err)
	return ""
}

// parseIntSetting returns the kv value parsed as an int. Missing or
// malformed rows log a warning and use def.
func parseIntSetting(values map[string]string, key string, def int) int {
	raw, ok := values[key]
	if !ok {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		log.Printf("pg environment: setting %q=%q is not a valid int (%v) — falling back to %d",
			key, raw, err, def)
		return def
	}
	return n
}

// clampNonNegSetting is parseIntSetting for a value that must not be negative
// (LLM-439). A stored negative is clamped to 0 — keeping the always-live village
// booting on a fat-fingered config instead of failing at boot or, worse, letting
// the bad value through (a negative cold recovery rate flips recovery into
// accrual). The clamp is recorded as a sim.SettingWarning appended to *warnings,
// which the umbilical /settings surface reports, and logged. A missing/malformed
// row falls through parseIntSetting to def (in range by construction) and is not
// flagged. Regenerated at every boot from the stored value, so the warning
// survives restart for as long as the misconfiguration does.
func clampNonNegSetting(values map[string]string, key string, def int, warnings *[]sim.SettingWarning) int {
	v := parseIntSetting(values, key, def)
	if v < 0 {
		log.Printf("pg environment: setting %q=%d is out of range (must be >= 0) — clamping to 0", key, v)
		*warnings = append(*warnings, sim.SettingWarning{
			Key:     key,
			Raw:     v,
			Clamped: 0,
			Reason:  "value must be 0 or greater; clamped to 0",
		})
		return 0
	}
	return v
}

// parseFloatSetting returns the kv value parsed as a float64. Missing
// or malformed rows log a warning and use def.
func parseFloatSetting(values map[string]string, key string, def float64) float64 {
	raw, ok := values[key]
	if !ok {
		return def
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		log.Printf("pg environment: setting %q=%q is not a valid float (%v) — falling back to %v",
			key, raw, err, def)
		return def
	}
	return f
}

// parseBoolSetting returns the kv value parsed as a bool. Accepts
// 'true' / 'false' (case-insensitive). Anything else logs a warning
// and uses def.
func parseBoolSetting(values map[string]string, key string, def bool) bool {
	raw, ok := values[key]
	if !ok {
		return def
	}
	b, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		log.Printf("pg environment: setting %q=%q is not a valid bool (%v) — falling back to %v",
			key, raw, err, def)
		return def
	}
	return b
}

// parseDurationSetting reads a scalar-int setting and multiplies by
// the unit implied by the key's suffix (_ms / _seconds / _minutes /
// _hours). Missing rows, malformed values, unrecognized suffixes,
// negative values, and overflowing multiplications all log a warning
// and return def.
//
// Negative values are universally invalid for cadences/TTLs/backoffs
// (would produce tight loops or immediate-expiry behavior). Zero IS
// valid per-key — many fields use zero to mean "disabled" — so the
// zero floor stays open here.
//
// Overflow guard prevents an admin typo like 'atmosphere_refresh_
// interval_hours = 99999999' from wrapping time.Duration negative.
//
// Unrecognized suffix is a programming error (the caller passed a key
// without one of the four supported suffixes); separate diagnostic
// path to make the cause obvious.
func parseDurationSetting(values map[string]string, key string, def time.Duration) time.Duration {
	unit, ok := durationUnitForKey(key)
	if !ok {
		log.Printf("pg environment: setting %q has no recognized duration suffix (expected _ms / _seconds / _minutes / _hours) — falling back to %v",
			key, def)
		return def
	}
	raw, present := values[key]
	if !present {
		return def
	}
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		log.Printf("pg environment: setting %q=%q is not a valid int (%v) — falling back to %v",
			key, raw, err, def)
		return def
	}
	if n < 0 {
		log.Printf("pg environment: setting %q=%q is negative — falling back to %v",
			key, raw, def)
		return def
	}
	if n > math.MaxInt64/int64(unit) {
		log.Printf("pg environment: setting %q=%q overflows time.Duration when multiplied by %v — falling back to %v",
			key, raw, unit, def)
		return def
	}
	return time.Duration(n) * unit
}

// durationUnitForKey returns the time unit implied by the key's
// suffix. Suffix-driven so adding a new duration setting doesn't
// require any change here as long as the key name follows the
// convention.
// Delegates to sim.DurationUnitForKey (LLM-577) so the loader and the settings
// registry can never disagree about what a stored "60" means for a given key —
// the registry formats duration values back out using the same suffix rule, and
// two copies of it would round-trip a checkpoint through the wrong unit if they
// ever diverged.
func durationUnitForKey(key string) (time.Duration, bool) {
	return sim.DurationUnitForKey(key)
}

// SaveSnapshot writes the world_state singleton inside the caller's
// checkpoint Tx. Plain UPSERT on id=1; no gen counter (singleton).
// Settings are NOT touched here — they're reference state, reloaded
// via a separate SIGHUP path (out of scope this slice).
//
// LastAtmosphereRefreshAt and Now are restart-lossy / live-clock and
// not persisted (see header).
//
// last_needs_tick_at is nullable in SQL; a zero env.LastNeedsTickAt
// time.Time encodes as SQL NULL ("never run").
func (r *EnvironmentRepo) SaveSnapshot(ctx context.Context, tx sim.Tx, env sim.WorldEnvironment, phase sim.Phase) error {
	if tx == nil {
		return fmt.Errorf("pg environment SaveSnapshot: nil tx")
	}
	if phase != sim.PhaseDay && phase != sim.PhaseNight {
		return fmt.Errorf("pg environment SaveSnapshot: invalid phase %q (expected day | night)", phase)
	}
	// Substrate-boundary guard: both required timestamps must be set.
	// Zero time.Time encodes as PG year-0001 (not caught by NOT NULL),
	// which would silently corrupt the scheduler gates the engine
	// relies on. LoadWorld seeds these from world_state at startup; a
	// zero value here indicates upstream forgot to copy through.
	// LastNeedsTickAt zero IS legitimate (= "never run yet" = SQL NULL).
	if env.LastTransitionAt.IsZero() {
		return fmt.Errorf("pg environment SaveSnapshot: zero LastTransitionAt (scheduler state would corrupt to year 0001)")
	}
	if env.LastRotationAt.IsZero() {
		return fmt.Errorf("pg environment SaveSnapshot: zero LastRotationAt (scheduler state would corrupt to year 0001)")
	}
	var lastNeedsArg any
	if !env.LastNeedsTickAt.IsZero() {
		lastNeedsArg = env.LastNeedsTickAt
	}
	// Standing input shortages (LLM-656) ride as jsonb text; a nil slice writes
	// '[]' so the NOT NULL column always holds an array.
	shortages := env.InputShortages
	if shortages == nil {
		shortages = []sim.InputShortage{}
	}
	shortagesJSON, err := json.Marshal(shortages)
	if err != nil {
		return fmt.Errorf("pg environment SaveSnapshot: encode input_shortages: %w", err)
	}
	// Market prices (LLM-1379): a nil map writes '{}' so the NOT NULL column
	// always holds an object.
	prices := env.MarketPrices
	if prices == nil {
		prices = map[sim.ItemKind]sim.MarketPrice{}
	}
	pricesJSON, err := json.Marshal(prices)
	if err != nil {
		return fmt.Errorf("pg environment SaveSnapshot: encode market_prices: %w", err)
	}
	omensJSON, err := json.Marshal(env.Omens)
	if err != nil {
		return fmt.Errorf("pg environment SaveSnapshot: encode omens: %w", err)
	}
	shareJSON, err := json.Marshal(env.TownShare)
	if err != nil {
		return fmt.Errorf("pg environment SaveSnapshot: encode town_share: %w", err)
	}
	watchDayJSON, err := json.Marshal(env.WatchDay)
	if err != nil {
		return fmt.Errorf("pg environment SaveSnapshot: encode watch_day: %w", err)
	}
	// Carter cooldown anchor (carter.go): zero = never, stored NULL.
	var lastCarterArg any
	if !env.LastCarterAt.IsZero() {
		lastCarterArg = env.LastCarterAt
	}
	var lastCiderTraderArg any
	if !env.LastCiderTraderAt.IsZero() {
		lastCiderTraderArg = env.LastCiderTraderAt
	}
	// Sighting coverage start (LLM-1110): zero = no sweep yet, stored NULL.
	var sightingsSinceArg any
	if !env.SightingsSince.IsZero() {
		sightingsSinceArg = env.SightingsSince
	}
	cartsArg, err := encodeCarts(env.Carts)
	if err != nil {
		return fmt.Errorf("pg environment SaveSnapshot: encode carts: %w", err)
	}
	if _, err := tx.Exec(ctx, upsertWorldStateSQL,
		string(phase),         // $1 phase
		env.LastTransitionAt,  // $2 last_transition_at
		env.LastRotationAt,    // $3 last_rotation_at
		env.Weather,           // $4 weather
		env.Atmosphere,        // $5 atmosphere
		lastNeedsArg,          // $6 last_needs_tick_at (nullable)
		env.TownChest,         // $7 town_chest_coins (LLM-652)
		string(shortagesJSON), // $8 input_shortages (LLM-656)
		lastCarterArg,         // $9 last_carter_at (carter.go, nullable)
		string(omensJSON),     // $10 omens (LLM-843)
		env.SnowCoverX100,     // $11 snow_cover_x100 (LLM-850)
		sightingsSinceArg,     // $12 sightings_since (LLM-1110, nullable)
		env.DurableLogSeq,     // $13 durable_log_seq (LLM-1370)
		string(pricesJSON),    // $14 market_prices (LLM-1379)
		cartsArg,              // $15 carts (LLM-1582, nullable)
		lastCiderTraderArg,    // $16 last_cider_trader_at (LLM-1561, nullable)
		env.SaveNumber,        // $17 save_number (LLM-1546)
		env.TownWood,          // $18 town_wood (LLM-1580)
		string(shareJSON),     // $19 town_share (LLM-1581)
		string(watchDayJSON),  // $20 watch_day (LLM-1623)
	); err != nil {
		return fmt.Errorf("pg environment SaveSnapshot: upsert: %w", err)
	}
	return nil
}

// SaveMutableSettings upserts the persistable settings carried by the
// checkpoint into the setting kv table, inside the checkpoint Tx.
//
// The row set is projected from the sim settings registry
// (sim.PersistableSettingRows) rather than listed here, which is what closes
// the LLM-577 drift: before, this literal, the checkpoint struct, and the
// umbilical DTO were three independent lists, and a knob live-tuned through a
// route that nobody had added here silently reverted on the next restart.
//
// This is still NOT a full settings replace — only registered keys are written,
// so an unregistered row in the table is left alone. Values arrive pre-formatted
// in the encoding the load path parses (parseIntSetting / parseBoolSetting /
// parseFloatSetting / parseDurationSetting), because the registry formats them
// with the same conventions it parses.
//
// Keys are written in sorted order so a checkpoint's statement sequence is
// deterministic — map iteration order would otherwise vary run to run, which
// makes a failing upsert harder to reproduce and the Tx's lock acquisition
// order unstable.
func (r *EnvironmentRepo) SaveMutableSettings(ctx context.Context, tx sim.Tx, ms sim.MutableWorldSettings) error {
	keys := make([]string, 0, len(ms.Rows))
	for k := range ms.Rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var writes rowWrites
	for _, key := range keys {
		writes.add(func(err error) error {
			return fmt.Errorf("pg environment SaveMutableSettings: upsert %s: %w", key, err)
		}, upsertSettingSQL, key, ms.Rows[key])
	}
	return writes.send(ctx, tx)
}
