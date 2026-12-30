package pg

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// "Undo" in the settings window writes the default, so each one must be a value that a write takes.
func TestDefaultSettingsCanBeWritten(t *testing.T) {
	defaults := DefaultSettings()
	w := &sim.World{Settings: buildSettings(map[string]string{})}
	for _, spec := range sim.SettingSpecs() {
		if spec.Effect == sim.SettingEffectNever {
			continue
		}
		if err := sim.ValidateSettingForWorld(w, spec.Key, defaults[spec.Key]); err != nil {
			t.Errorf("%s: %v", spec.Key, err)
		}
		if _, err := sim.ApplySetting(&w.Settings, spec.Key, defaults[spec.Key]); err != nil {
			t.Errorf("%s: %v", spec.Key, err)
		}
	}
	for key, after := range sim.ReadAllSettings(&w.Settings) {
		if after != defaults[key] {
			t.Errorf("%s: the default is %q, and written it is %q", key, defaults[key], after)
		}
	}
}
