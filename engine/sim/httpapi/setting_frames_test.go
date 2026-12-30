package httpapi

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// setting_frames_test.go — the frames that tell open games of a changed setting.

// The frames translate with the exact keys the client reads.
func TestTranslateEvent_ConfigFrames(t *testing.T) {
	zf, ok := TranslateEvent(&sim.ZoomSettingsChanged{ZoomMinAdmin: 0.1, ZoomMinRegular: 0.2})
	if !ok || zf.Type != "zoom_settings_changed" {
		t.Fatalf("zoom frame = %+v ok=%v, want zoom_settings_changed", zf, ok)
	}
	zd, ok := zf.Data.(zoomSettingsChangedWireDTO)
	if !ok || zd.ZoomMinAdmin != 0.1 || zd.ZoomMinRegular != 0.2 {
		t.Errorf("zoom data = %#v, want 0.1/0.2", zf.Data)
	}

	nf, ok := TranslateEvent(&sim.NightColorChanged{NightColor: "#101820"})
	if !ok || nf.Type != "night_color_changed" {
		t.Fatalf("night frame = %+v ok=%v, want night_color_changed", nf, ok)
	}
	if nd, ok := nf.Data.(nightColorChangedWireDTO); !ok || nd.NightColor != "#101820" {
		t.Errorf("night data = %#v, want #101820", nf.Data)
	}

	af, ok := TranslateEvent(&sim.AgentTicksPausedChanged{Paused: true})
	if !ok || af.Type != "agent_ticks_paused_changed" {
		t.Fatalf("agent-ticks frame = %+v ok=%v, want agent_ticks_paused_changed", af, ok)
	}
	ad, ok := af.Data.(agentTicksPausedChangedWireDTO)
	if !ok || !ad.AgentTicksPaused {
		t.Errorf("agent-ticks data = %#v, want AgentTicksPaused=true", af.Data)
	}
}

// TestTranslateSnowTierChanged: the snow tier reaches the client as its wire
// name under the same key the /world read uses (LLM-850).
func TestTranslateSnowTierChanged(t *testing.T) {
	f, ok := TranslateEvent(&sim.SnowTierChanged{Tier: sim.SnowTierLight})
	if !ok || f.Type != "snow_tier_changed" {
		t.Fatalf("snow frame = %+v ok=%v, want snow_tier_changed", f, ok)
	}
	if d, ok := f.Data.(snowTierChangedWireDTO); !ok || d.SnowTier != "light" {
		t.Errorf("snow data = %#v, want light", f.Data)
	}
	if got := worldStateFromSnapshot(&sim.Snapshot{SnowTier: sim.SnowTierDeep}).SnowTier; got != "deep" {
		t.Errorf("world DTO snow_tier = %q, want deep", got)
	}
}
