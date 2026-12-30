package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// pricing_settings.go — LLM-1379. The pricing_* world settings: their defaults,
// the struct they live in, and the validation the registry applies on a live
// write. The price engine itself is in pricing.go (the rules) and
// pricing_recompute.go (reading the village and applying them).
//
// Every knob is an ordinary registry setting, so it is read on GET
// /umbilical/settings, written through POST /umbilical/settings/set, and saved
// back to the setting table at checkpoint like labor_produce_boost_pct. The pg
// loader seeds the default below only when a key has no row.

// The defaults are the ticket's, taken from the week to 2026-12-17.
const (
	DefaultPricingRecomputeInterval    = time.Hour
	DefaultPricingMaxStepPctPerDay     = 10
	DefaultPricingSensitivityPct       = 25
	DefaultPricingReversionPctPerDay   = 2
	DefaultPricingStaleStepPctPerDay   = 5
	DefaultPricingFloorPct             = 50
	DefaultPricingCeilingPct           = 150
	DefaultPricingCostMarginPct        = 15
	DefaultPricingWindowDays           = 7
	DefaultPricingTargetCoverDays      = 3
	DefaultPricingDeadbandPct          = 25
	DefaultPricingMinSales             = 3
	DefaultPricingStaleDays            = 5
	DefaultPricingUnmetDemandWeightPct = 100
	DefaultPricingMealPurseHigh        = 5
	DefaultPricingMealPurseLow         = 3
	DefaultPricingEngineAssist         = PricingAssistShadow
	DefaultPricingOverrides            = "{}"
	PricingMinRecomputeInterval        = time.Minute
	// PricingMaxRecomputeInterval caps the cadence at a day. Prices move by the
	// day, so a longer interval buys nothing, and a mistyped huge one would arm
	// a timer that pruning and pricing wait on for months.
	PricingMaxRecomputeInterval = 24 * time.Hour
	PricingMaxWindowDays        = 90
	// PricingMaxPin bounds a pinned price. A pin feeds the cost floor of every
	// good made from it, so an absurd one (1e308) would overflow the arithmetic
	// downstream and leave a price the checkpoint's JSON cannot encode.
	PricingMaxPin                        = 100000
	pricingEngineAssistSettingKey        = "pricing_engine_assist"
	pricingOverridesSettingKey           = "pricing_overrides"
	pricingRecomputeIntervalSettingKey   = "pricing_recompute_interval_seconds"
	pricingFloorPctSettingKey            = "pricing_floor_pct"
	pricingCeilingPctSettingKey          = "pricing_ceiling_pct"
	pricingWindowDaysSettingKey          = "pricing_window_days"
	pricingTargetCoverDaysSettingKey     = "pricing_target_cover_days"
	pricingOverrideFloorCeilingFieldHelp = "floor_pct must be 0 to 100 and ceiling_pct 100 or more"
)

// PricingAssist is the pricing_engine_assist switch.
type PricingAssist string

const (
	// PricingAssistOff — the engine works out nothing; prices stay where the
	// last recompute left them.
	PricingAssistOff PricingAssist = "off"
	// PricingAssistShadow — prices are worked out and logged, nothing reaches a
	// prompt. The state to watch and tune in.
	PricingAssistShadow PricingAssist = "shadow"
	// PricingAssistLive — prices go into prompts as well: the wares cue, the
	// buyer's going rate, the movement words and the production cues read them
	// (perception/market_price.go). Snapshot.PricingAssist carries the switch to
	// the prompt layer.
	PricingAssistLive PricingAssist = "live"
)

// PricingOverride is one good's entry in pricing_overrides. Pointer fields tell
// "not set" apart from zero: {"floor_pct": 0} is a real floor of nothing, while
// a missing floor_pct means "use pricing_floor_pct".
type PricingOverride struct {
	// Pin fixes the price at this many coins. No rule moves it and no limit
	// clamps it — an operator pin is the last word.
	Pin *float64 `json:"pin,omitempty"`
	// Off takes the good out of pricing: no market price at all.
	Off bool `json:"off,omitempty"`
	// FloorPct / CeilingPct replace the global floor and ceiling for this good.
	FloorPct   *int `json:"floor_pct,omitempty"`
	CeilingPct *int `json:"ceiling_pct,omitempty"`
}

// PricingSettings groups the pricing_* knobs inside WorldSettings, so the whole
// family is one field there and one default (DefaultPricingSettings) for a world
// built by hand.
type PricingSettings struct {
	RecomputeInterval    time.Duration
	MaxStepPctPerDay     int
	SensitivityPct       int
	ReversionPctPerDay   int
	StaleStepPctPerDay   int
	FloorPct             int
	CeilingPct           int
	CostMarginPct        int
	WindowDays           int
	TargetCoverDays      int
	DeadbandPct          int
	MinSales             int
	StaleDays            int
	UnmetDemandWeightPct int
	// MealPurseHigh / MealPurseLow are the two lines of the purse rule, in times
	// the median purse (pricing_purse.go). MealPurseHigh 0 turns the rule off.
	MealPurseHigh int
	MealPurseLow  int
	EngineAssist  PricingAssist
	// Overrides is REPLACED on every write, never edited in place: snapshots
	// copy WorldSettings by value, which copies only the map header, so an
	// in-place edit would reach into a published snapshot.
	Overrides map[ItemKind]PricingOverride
}

// DefaultPricingSettings is the full set of ticket defaults. The mem repo and
// tests use it; the pg loader reaches the same values key by key.
func DefaultPricingSettings() PricingSettings {
	return PricingSettings{
		RecomputeInterval:    DefaultPricingRecomputeInterval,
		MaxStepPctPerDay:     DefaultPricingMaxStepPctPerDay,
		SensitivityPct:       DefaultPricingSensitivityPct,
		ReversionPctPerDay:   DefaultPricingReversionPctPerDay,
		StaleStepPctPerDay:   DefaultPricingStaleStepPctPerDay,
		FloorPct:             DefaultPricingFloorPct,
		CeilingPct:           DefaultPricingCeilingPct,
		CostMarginPct:        DefaultPricingCostMarginPct,
		WindowDays:           DefaultPricingWindowDays,
		TargetCoverDays:      DefaultPricingTargetCoverDays,
		DeadbandPct:          DefaultPricingDeadbandPct,
		MinSales:             DefaultPricingMinSales,
		StaleDays:            DefaultPricingStaleDays,
		UnmetDemandWeightPct: DefaultPricingUnmetDemandWeightPct,
		MealPurseHigh:        DefaultPricingMealPurseHigh,
		MealPurseLow:         DefaultPricingMealPurseLow,
		EngineAssist:         DefaultPricingEngineAssist,
		Overrides:            map[ItemKind]PricingOverride{},
	}
}

// effectivePricingAssist reads the switch. The zero value (a WorldSettings
// built by hand in a test, with no Pricing block) reads as off, so no test that
// predates LLM-1379 starts pricing by accident.
func effectivePricingAssist(s PricingSettings) PricingAssist {
	switch s.EngineAssist {
	case PricingAssistShadow, PricingAssistLive:
		return s.EngineAssist
	}
	return PricingAssistOff
}

// effectivePricingInterval is the recompute cadence. A zero (hand-built
// settings) or below-minimum value resolves to the default, so the ticker never
// spins; the registry refuses such a value on a live write anyway.
func effectivePricingInterval(s PricingSettings) time.Duration {
	if s.RecomputeInterval < PricingMinRecomputeInterval || s.RecomputeInterval > PricingMaxRecomputeInterval {
		return DefaultPricingRecomputeInterval
	}
	return s.RecomputeInterval
}

// ParsePricingAssist parses pricing_engine_assist. The error is operator-facing.
func ParsePricingAssist(raw string) (PricingAssist, error) {
	v := PricingAssist(strings.ToLower(strings.TrimSpace(raw)))
	switch v {
	case PricingAssistOff, PricingAssistShadow, PricingAssistLive:
		return v, nil
	}
	return "", fmt.Errorf("%s must be off, shadow or live, got %q", pricingEngineAssistSettingKey, raw)
}

// ParsePricingOverrides parses pricing_overrides: a JSON object keyed by good,
// each value {"pin": N}, {"off": true}, or {"floor_pct": N, "ceiling_pct": N}.
// It checks the shape only — whether each good exists needs the world's catalog,
// which ValidatePricingOverridesForWorld adds. Unknown fields are an error, so a
// typo such as "ceiling" is refused rather than silently ignored.
func ParsePricingOverrides(raw string) (map[ItemKind]PricingOverride, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("%s cannot be empty; use {} for no overrides", pricingOverridesSettingKey)
	}
	// A json.Decoder (rather than json.Unmarshal) is used only for
	// DisallowUnknownFields, which Unmarshal has no switch for.
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var parsed map[string]PricingOverride
	if err := dec.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%s must be a JSON object keyed by good, e.g. {\"iron\": {\"pin\": 8}}: %v", pricingOverridesSettingKey, err)
	}
	// JSON null decodes into a nil map without error; it is not an object.
	if parsed == nil {
		return nil, fmt.Errorf("%s must be a JSON object keyed by good, not null", pricingOverridesSettingKey)
	}
	// Decode reads one value and stops; anything after it ("{} {}", "{} x")
	// would otherwise be ignored. A second Decode must find the end of input.
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("%s has text after the JSON object", pricingOverridesSettingKey)
	}
	out := make(map[ItemKind]PricingOverride, len(parsed))
	for name, o := range parsed {
		item := ItemKind(strings.ToLower(strings.TrimSpace(name)))
		if item == "" {
			return nil, fmt.Errorf("%s has an empty good name", pricingOverridesSettingKey)
		}
		if _, dup := out[item]; dup {
			return nil, fmt.Errorf("%s names %q twice", pricingOverridesSettingKey, item)
		}
		if o.Pin != nil && o.Off {
			return nil, fmt.Errorf("%s: %q cannot be both pinned and off", pricingOverridesSettingKey, item)
		}
		if o.Pin != nil && (math.IsNaN(*o.Pin) || math.IsInf(*o.Pin, 0) || *o.Pin <= 0 || *o.Pin > PricingMaxPin) {
			return nil, fmt.Errorf("%s: %q pin must be a price above 0 and at most %d", pricingOverridesSettingKey, item, PricingMaxPin)
		}
		if o.FloorPct != nil && (*o.FloorPct < 0 || *o.FloorPct > 100) {
			return nil, fmt.Errorf("%s: %q %s", pricingOverridesSettingKey, item, pricingOverrideFloorCeilingFieldHelp)
		}
		if o.CeilingPct != nil && *o.CeilingPct < 100 {
			return nil, fmt.Errorf("%s: %q %s", pricingOverridesSettingKey, item, pricingOverrideFloorCeilingFieldHelp)
		}
		if o.Pin == nil && !o.Off && o.FloorPct == nil && o.CeilingPct == nil {
			return nil, fmt.Errorf("%s: %q sets nothing; give pin, off, floor_pct or ceiling_pct", pricingOverridesSettingKey, item)
		}
		out[item] = o
	}
	return out, nil
}

// FormatPricingOverrides is ParsePricingOverrides' inverse, with the goods in
// name order so the stored value and the umbilical read-back are stable.
// encoding/json already sorts map keys; the explicit sort keeps that a stated
// property of this function rather than a library detail.
func FormatPricingOverrides(overrides map[ItemKind]PricingOverride) string {
	if len(overrides) == 0 {
		return DefaultPricingOverrides
	}
	names := make([]string, 0, len(overrides))
	for item := range overrides {
		names = append(names, string(item))
	}
	sort.Strings(names)
	var b bytes.Buffer
	b.WriteByte('{')
	for i, name := range names {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(name)
		val, _ := json.Marshal(overrides[ItemKind(name)])
		b.Write(key)
		b.WriteByte(':')
		b.Write(val)
	}
	b.WriteByte('}')
	return b.String()
}

// ValidateSettingForWorld runs the checks a setting write needs beyond its own
// value — today only pricing_overrides, whose goods must be in the item catalog
// (the ticket: "an unknown good in pricing_overrides is rejected"). The registry
// setter sees WorldSettings alone and cannot know the catalog, so the umbilical
// write calls this first, on the world goroutine. nil for every other key.
func ValidateSettingForWorld(w *World, key, raw string) error {
	switch strings.TrimSpace(key) {
	case CoordinatorAddressSettingKey:
		return errCoordinatorAddress
	case "world_dawn_time", "world_dusk_time":
		return validateHours(&w.Settings, strings.TrimSpace(key), raw)
	case "eco_social_gap_seconds", "eco_economy_gap_seconds":
		return validateEcoGap(&w.Settings, strings.TrimSpace(key), raw)
	case pricingOverridesSettingKey:
	default:
		return nil
	}
	overrides, err := ParsePricingOverrides(raw)
	if err != nil {
		return err
	}
	var unknown []string
	for item := range overrides {
		if _, ok := w.ItemKinds[item]; !ok {
			unknown = append(unknown, string(item))
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("%s names goods the village does not know: %s", pricingOverridesSettingKey, strings.Join(unknown, ", "))
	}
	return nil
}

// --- registry specs ----------------------------------------------------------

// pricingSettingSpecs is the pricing_* block of the settings registry. Every
// consumer reads w.Settings.Pricing at the recompute itself, so a write is in
// force at the next recompute — "immediately" in the registry's terms. The
// interval is re-read at every re-arm of the ticker, so it too lands on the
// next cycle.
func pricingSettingSpecs() []SettingSpec {
	p := func(s *WorldSettings) *PricingSettings { return &s.Pricing }
	return []SettingSpec{
		pricingIntervalSetting(),
		intSetting("pricing_max_step_pct_per_day", SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).MaxStepPctPerDay }),
		intSetting("pricing_sensitivity_pct", SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).SensitivityPct }),
		intSetting("pricing_reversion_pct_per_day", SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).ReversionPctPerDay }),
		intSetting("pricing_stale_step_pct_per_day", SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).StaleStepPctPerDay }),
		// floor_pct ≤ 100 ≤ ceiling_pct is checked per key: a floor above the
		// reference or a ceiling below it would pin every price off-reference.
		pctSetting(pricingFloorPctSettingKey, SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).FloorPct }),
		minIntSetting(pricingCeilingPctSettingKey, 100, SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).CeilingPct }),
		intSetting("pricing_cost_margin_pct", SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).CostMarginPct }),
		// The window is bounded above as well: the sales record keeps this many
		// days in memory and the boot seed reads them from pay_ledger.
		boundedIntSetting(pricingWindowDaysSettingKey, 1, PricingMaxWindowDays, SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).WindowDays }),
		// The target is a divisor (cover ÷ target), so zero is refused.
		minIntSetting(pricingTargetCoverDaysSettingKey, 1, SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).TargetCoverDays }),
		intSetting("pricing_deadband_pct", SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).DeadbandPct }),
		intSetting("pricing_min_sales", SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).MinSales }),
		// 0 turns the not-selling rule off (the farm-upkeep off-switch convention).
		boundedIntSetting("pricing_stale_days", 0, PricingMaxWindowDays, SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).StaleDays }),
		intSetting("pricing_unmet_demand_weight_pct", SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).UnmetDemandWeightPct }),
		// The lift is worked out once a game-day, so a moved line shows at the next
		// one. Turning the rule off (0 for the high line) or on again shows at the
		// next recompute.
		boundedIntSetting("pricing_meal_purse_high", 0, PricingMaxPurseMultiple, SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).MealPurseHigh }),
		boundedIntSetting("pricing_meal_purse_low", 0, PricingMaxPurseMultiple, SettingEffectImmediate, func(s *WorldSettings) *int { return &p(s).MealPurseLow }),
		pricingAssistSetting(),
		pricingOverridesSetting(),
	}
}

// minIntSetting is intSetting with a lower bound above zero.
func minIntSetting(key string, lo int, effect SettingEffect, field func(*WorldSettings) *int) SettingSpec {
	spec := intSetting(key, effect, field)
	setInt := spec.set
	spec.set = func(ws *WorldSettings, raw string) error {
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err == nil && n < lo {
			return fmt.Errorf("%s must be %d or greater, got %q", key, lo, raw)
		}
		return setInt(ws, raw)
	}
	return spec
}

// boundedIntSetting is intSetting held to lo..hi inclusive.
func boundedIntSetting(key string, lo, hi int, effect SettingEffect, field func(*WorldSettings) *int) SettingSpec {
	spec := intSetting(key, effect, field)
	setInt := spec.set
	spec.set = func(ws *WorldSettings, raw string) error {
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err == nil && (n < lo || n > hi) {
			return fmt.Errorf("%s must be between %d and %d, got %q", key, lo, hi, raw)
		}
		return setInt(ws, raw)
	}
	return spec
}

// pricingIntervalSetting is durationSetting held to one minute..one day: zero
// is the usual duration off-switch, but here it would make the recompute loop
// spin, and a huge value would park the recompute for months.
func pricingIntervalSetting() SettingSpec {
	spec := durationSetting(pricingRecomputeIntervalSettingKey, SettingEffectImmediate, func(s *WorldSettings) *time.Duration { return &s.Pricing.RecomputeInterval })
	setDuration := spec.set
	spec.set = func(ws *WorldSettings, raw string) error {
		// Compare in seconds: multiplying first could overflow for a huge n.
		n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		lo, hi := int64(PricingMinRecomputeInterval/time.Second), int64(PricingMaxRecomputeInterval/time.Second)
		if err == nil && (n < lo || n > hi) {
			return fmt.Errorf("%s must be between %d and %d seconds, got %q", pricingRecomputeIntervalSettingKey, lo, hi, raw)
		}
		return setDuration(ws, raw)
	}
	return spec
}

func pricingAssistSetting() SettingSpec {
	return SettingSpec{
		Key: pricingEngineAssistSettingKey, Kind: SettingKindString, Effect: SettingEffectImmediate, Persist: true,
		get: func(ws *WorldSettings) string { return string(effectivePricingAssist(ws.Pricing)) },
		set: func(ws *WorldSettings, raw string) error {
			v, err := ParsePricingAssist(raw)
			if err != nil {
				return err
			}
			ws.Pricing.EngineAssist = v
			return nil
		},
	}
}

// pricingOverridesSetting stores the parsed map and reads back the canonical
// JSON. A write REPLACES the map (see PricingSettings.Overrides).
func pricingOverridesSetting() SettingSpec {
	return SettingSpec{
		Key: pricingOverridesSettingKey, Kind: SettingKindString, Effect: SettingEffectImmediate, Persist: true,
		get: func(ws *WorldSettings) string { return FormatPricingOverrides(ws.Pricing.Overrides) },
		set: func(ws *WorldSettings, raw string) error {
			overrides, err := ParsePricingOverrides(raw)
			if err != nil {
				return err
			}
			ws.Pricing.Overrides = overrides
			return nil
		},
	}
}
