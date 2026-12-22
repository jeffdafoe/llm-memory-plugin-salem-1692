package sim

import (
	"testing"
	"time"
)

// service_kind_internal_test.go — LLM-1431.

func TestServiceKindOf(t *testing.T) {
	kinds := map[ItemKind]*ItemKindDef{
		"nights_stay":       {Capabilities: []string{"service", "lodging"}},
		"garret":            {Capabilities: []string{"lodging", "service"}}, // the capability decides, not the name
		"mending":           {Capabilities: []string{"service", CapabilityMending}},
		"equipment_service": {Capabilities: []string{"service", CapabilityEquipmentService}},
		BusinessRepairKind:  {Capabilities: []string{"service", CapabilityBusinessRepair}},
		"haircut":           {Capabilities: []string{"service"}},
		"bread":             {Capabilities: []string{"portable"}},
	}
	for item, want := range map[ItemKind]ServiceKind{
		"nights_stay": ServiceRoom, "garret": ServiceRoom, "mending": ServiceMending,
		"equipment_service": ServiceWrightWork, BusinessRepairKind: ServiceWrightWork, "haircut": ServiceOther,
		"bread": NotAService, "": NotAService, "not_in_the_catalog": NotAService,
	} {
		if got := ServiceKindOf(kinds, item); got != want {
			t.Errorf("ServiceKindOf(%q) = %q, want %q", item, got, want)
		}
	}
}

// TestNightLengthensStay_MatchesTheSweep: at the sale the guest is told that they keep
// their room exactly when the room sweep will leave them in it with no check-in.
func TestNightLengthensStay_MatchesTheSweep(t *testing.T) {
	for _, tc := range []struct {
		name  string
		night time.Time
		away  bool // the seller keeps another inn
		want  bool
	}{
		{"the night the stay ends", paidStayNight(24), false, true},
		{"a later night, with a gap", paidStayNight(26), false, false},
		{"another inn", paidStayNight(24), true, false},
	} {
		w, lodger, keeper, o := bookedRebookWorld(tc.night, 1)
		lodger.Kind = KindNPCStateful
		if tc.away {
			keeper.WorkStructureID = "another_inn"
		}
		if got := nightLengthensStay(w, o, bookedRebookCheckout.Add(-20*time.Hour)); got != tc.want {
			t.Errorf("%s: nightLengthensStay = %v, want %v", tc.name, got, tc.want)
		}
		res, err := ContinuePaidStays(bookedRebookCheckout.Add(-time.Hour)).Fn(w)
		if err != nil {
			t.Fatal(err)
		}
		if kept := len(res.(ContinuePaidStaysResult).Continued) == 1; kept != tc.want {
			t.Errorf("%s: the sweep kept the guest in the room = %v, want %v", tc.name, kept, tc.want)
		}
	}
}
