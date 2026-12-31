package sim

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// settings_about.go — LLM-1666. What the settings window of the game says about the settings that
// an owner is likely to change. Every other setting is in the window too, by its key alone. To put
// one more here, add a line to its section. A test checks each line.

// SettingSection is a page of the window. Keep them few and broad: what is new gets a Heading on
// one of them, and not a page.
type SettingSection struct {
	Name     string
	About    string
	Settings []SettingAbout
}

// SettingAbout is a setting in words. Say "NPC" or "player" where only one of them is meant.
type SettingAbout struct {
	Key   string
	Name  string
	About string
	Unit  string
	// Per is by how much the window divides the stored number: 10 shows 100 permille as 10 %.
	// 0 is 1.
	Per int
	// Opposite: the window shows a switch the other way round, on for false.
	Opposite bool
	// Long is a text of many lines.
	Long bool
	// Fixed: the window shows it and does not change it.
	Fixed bool
	// Heading stands over this setting and those after it, on a page with several subjects.
	Heading string
}

// SettingSections are the pages, in the order of the window.
var SettingSections = []SettingSection{
	{"Right now", "The hours of the day, and two switches", []SettingAbout{
		{Key: "agent_ticks_paused", Name: "NPCs think", About: "Off stops the AI. The NPCs still sleep, eat and walk home.", Opposite: true},
		{Key: "eco_enabled", Name: "Slow down when nobody plays", About: "The NPCs talk less while no player is there. This saves money."},
		{Key: "world_dawn_time", Name: "Dawn", About: "The day begins."},
		{Key: "world_dusk_time", Name: "Dusk", About: "The night begins, and the lamps are lit."},
		{Key: "lodging_bedtime_hour", Name: "Bedtime", About: "The hour when NPCs who rent a room go to bed.", Unit: "o'clock (0 to 23)"},
		{Key: "world_timezone", Name: "Time zone", About: "For example America/New_York."},
	}},
	{"People", "Those who live here, who visit and who play", []SettingAbout{
		{Key: "huddle_loop_max_turns", Name: "Longest conversation", About: "After so many lines, NPCs who talk with each other come to an end.", Unit: "lines", Heading: "NPCs, and what they cost"},
		{Key: "eco_social_gap_seconds", Name: "Pause in small talk, when nobody plays", About: "The least time between two thoughts of an NPC who only talks.", Unit: "seconds"},
		{Key: "eco_economy_gap_seconds", Name: "Pause in trade, when nobody plays", About: "The same for an NPC who buys, sells or works.", Unit: "seconds"},
		{Key: "eco_audience_idle_seconds", Name: "A player counts as gone after", About: "So long without a click or a key.", Unit: "minutes", Per: 60},
		{Key: "visitor_max_concurrent", Name: "Passing NPCs at once", About: "Peddlers and other strangers that the engine makes up.", Unit: "NPCs", Heading: "Visitors"},
		{Key: "guests_max_present", Name: "Guests at once", About: "Players and NPCs from other villages, over the roads.", Unit: "guests"},
		{Key: "foreign_goods", Name: "Goods of other villages", About: "Guests may bring goods that only their own village has. Your own people can always bring home what they bought."},
		{Key: "player_journeys_per_day", Name: "Journeys of a player", About: "How often one player can leave for another village in a day.", Unit: "a day"},
		{Key: "world_zoom_min_regular", Name: "Farthest view of a player", About: "A smaller number shows more of the village.", Heading: "Players"},
		{Key: "player_sight_tiles", Name: "How far a player sees", About: "What lies further off stays dark until he has been near it.", Unit: "tiles (1 to 64)"},
		{Key: "world_zoom_min_admin", Name: "Farthest view of an admin"},
		{Key: TestGamesSettingKey, Name: "Who can open a game in test", About: "Entries like night-watch:ann, with commas between them. night-watch:* opens it to all. A game without an entry is closed."},
		{Key: PrivacyPolicySettingKey, Name: "Privacy policy", About: "Your page /privacy, in markdown. The login screen has a link to it.", Long: true},
	}},
	{"The village", "Its name, its money and its court", []SettingAbout{
		{Key: VillageNameSettingKey, Name: "Name", About: "It cannot change here: the NPCs' memories have the old one.", Fixed: true},
		{Key: "constable_wage_per_day", Name: "The constable's wage", About: "From the town chest. 0 pays none.", Unit: "coins a day", Heading: "Money"},
		{Key: "estate_rate_pct_per_day", Name: "The rate", About: "What the constable collects from the rich, of the coins above a sum that he leaves them.", Unit: "% a day"},
		{Key: "public_works_bounty", Name: "Reward for a mended well", About: "The town pays it to the NPC or the player who mends it.", Unit: "coins"},
		{Key: "lodging_default_weekly_rate", Name: "A room at the inn", About: "The usual price.", Unit: "coins a week"},
		{Key: "court_live", Name: "A court with people in the room", About: "Off: the Magistrate rules on paper.", Heading: "The court"},
		{Key: "court_sitting_time", Name: "The court sits at"},
		{Key: "court_daily_case_limit", Name: "Cases in one day", Unit: "cases"},
	}},
	{"Weather and trouble", "Storms, damage and omens", []SettingAbout{
		{Key: "storm_interval_minutes", Name: "Time between two storms", About: "About so long, while a player is there. A new value counts from the next storm.", Unit: "minutes"},
		{Key: "storm_duration_minutes", Name: "Length of a storm", Unit: "minutes"},
		{Key: "well_damage_chance_permille", Name: "A well breaks", About: "The chance in a day, for a well that is much used.", Unit: "%", Per: 10},
		{Key: "omen_chance_permille", Name: "An omen", About: "The chance in a day that somebody sees one.", Unit: "%", Per: 10},
	}},
}

// validateHours keeps the day in one piece: with dawn after dusk the shops open at night.
func validateHours(ws *WorldSettings, key, raw string) error {
	dawn, dusk := ws.DawnTime, ws.DuskTime
	if key == "world_dawn_time" {
		dawn = raw
	} else {
		dusk = raw
	}
	dawnH, dawnM, errDawn := ParseHM(strings.TrimSpace(dawn))
	duskH, duskM, errDusk := ParseHM(strings.TrimSpace(dusk))
	if errDawn == nil && errDusk == nil && dawnH*60+dawnM >= duskH*60+duskM {
		return fmt.Errorf("dawn must be before dusk, and dawn at %s is not before dusk at %s", dawn, dusk)
	}
	return nil
}

// validateEcoGap refuses a pause that the engine would cut (maxEcoGap): with a longer one an NPC
// would never think.
func validateEcoGap(ws *WorldSettings, key, raw string) error {
	seconds, err := strconv.Atoi(strings.TrimSpace(raw))
	if most := maxEcoGap(*ws); err == nil && seconds > int(most/time.Second) {
		return fmt.Errorf("%s can be at most %d seconds", key, int(most/time.Second))
	}
	return nil
}

// timeSetting is a time of day such as 07:00.
func timeSetting(key string, effect SettingEffect, field func(*WorldSettings) *string) SettingSpec {
	spec := stringSetting(key, effect, field)
	spec.set = func(ws *WorldSettings, raw string) error {
		hour, minute, err := ParseHM(strings.TrimSpace(raw))
		if err != nil {
			return fmt.Errorf("%s must be a time such as 07:00, got %q", key, raw)
		}
		*field(ws) = fmt.Sprintf("%02d:%02d", hour, minute)
		return nil
	}
	return spec
}

// atMost is a setting of whole numbers with an upper limit.
func atMost(limit int, spec SettingSpec) SettingSpec {
	set := spec.set
	spec.set = func(ws *WorldSettings, raw string) error {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n > limit {
			return fmt.Errorf("%s must be between 0 and %d, got %q", spec.Key, limit, raw)
		}
		return set(ws, raw)
	}
	return spec
}
