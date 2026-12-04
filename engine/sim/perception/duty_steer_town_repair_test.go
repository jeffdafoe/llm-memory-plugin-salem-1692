package perception

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestBuildDutySteer_TownRepairSuppressesGoHome — LLM-1120. A hand woken in the
// middle of the town's repair work (a player speaks to them) is not told to head
// home: shiftDutyTarget holds that duty until the repair lands.
func TestBuildDutySteer_TownRepairSuppressesGoHome(t *testing.T) {
	// Off shift (05:00 against a 16:00–03:00 shift), away from home.
	hand := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		ScheduleStartMin:  dutyMinPtr(960),
		ScheduleEndMin:    dutyMinPtr(180),
		InsideStructureID: "tavern",
	}
	if v := dutySteer(dutySnap(300, 420, 1140), hand, dutyAnchors); v == nil || v.ToWork || v.TargetID != "cottage" {
		t.Fatalf("precondition: want home=cottage, got %+v", v)
	}
	hand.SourceActivityKind = sim.SourceActivityRepair
	hand.SourceActivityPublicWorks = true
	if v := dutySteer(dutySnap(300, 420, 1140), hand, dutyAnchors); v != nil {
		t.Errorf("a town repair should suppress the go-home cue, got %+v", v)
	}
}
