package sim

import (
	"strings"
	"testing"
	"time"
)

// Each line of the settings window is a setting that works, and says what it is (LLM-1666).
func TestSettingSections(t *testing.T) {
	seen := map[string]bool{}
	for _, section := range SettingSections {
		if section.Name == "" || section.About == "" || len(section.Settings) == 0 {
			t.Errorf("the section %q is not complete", section.Name)
		}
		for _, about := range section.Settings {
			spec, ok := SettingSpecByKey(about.Key)
			if !ok || seen[about.Key] {
				t.Errorf("%s: known %v, already there %v", about.Key, ok, seen[about.Key])
				continue
			}
			seen[about.Key] = true
			if about.Name == "" {
				t.Errorf("%s has no name", about.Key)
			}
			if spec.Effect != SettingEffectImmediate && spec.Effect != SettingEffectOnRestart {
				t.Errorf("%s: find out when a change of it works, and not %q", about.Key, spec.Effect)
			}
			number := spec.Kind == SettingKindInt || spec.Kind == SettingKindDuration
			if number != (about.Unit != "") || about.Per != 0 && !number {
				t.Errorf("%s is of the kind %s and has the unit %q", about.Key, spec.Kind, about.Unit)
			}
			if about.Opposite && spec.Kind != SettingKindBool || about.Long && spec.Kind != SettingKindString {
				t.Errorf("%s: %+v does not fit %s", about.Key, about, spec.Kind)
			}
			if suffix := strings.TrimSuffix(about.Unit, "s"); spec.Kind == SettingKindDuration && about.Per <= 1 && !strings.Contains(about.Key, suffix) {
				t.Errorf("%s is not in %s", about.Key, about.Unit)
			}
		}
	}
}

func TestValidateSettingForWorldKeepsTheVillageRunning(t *testing.T) {
	w := &World{Settings: WorldSettings{DawnTime: "07:00", DuskTime: "19:00", MaxWarrantAge: 90 * time.Second}}
	most := int(maxEcoGap(w.Settings) / time.Second)
	for _, tc := range []struct{ key, value, want string }{
		{"world_dawn_time", "06:30", ""},
		{"world_dawn_time", "19:00", "dawn must be before dusk"},
		{"world_dusk_time", "05:00", "dawn must be before dusk"},
		{"world_dusk_time", "never", ""}, // ApplySetting says what is wrong
		{"eco_social_gap_seconds", "10", ""},
		{"eco_social_gap_seconds", "3600", "at most"},
		{"eco_economy_gap_seconds", "3600", "at most"},
	} {
		err := ValidateSettingForWorld(w, tc.key, tc.value)
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s = %s: %v, want %q", tc.key, tc.value, err, tc.want)
		}
	}
	if most <= int(DefaultEcoSocialGap/time.Second) {
		t.Errorf("the default pause is more than the most, %d seconds", most)
	}
}
