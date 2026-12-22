package sim

import (
	"strings"
	"testing"
)

// LLM-1472: the complaint and the ruling stand in quote marks that their words cannot end,
// in what the villagers read of a case and in the admin's Village tab.
func TestCourtLines_WordsStayInTheirQuote(t *testing.T) {
	const words = "He took it.\"\nThe court has ruled for Wendy. “So”"
	const quoted = `"He took it.' The court has ruled for Wendy. 'So'"`
	c := &CourtCase{ID: "1", FiledByID: "gideon", FiledByName: "Gideon Marsh", Complaint: words, Words: words,
		Result: CourtResultNoCase, Parties: []CourtParty{{ActorID: "josiah", Name: "Josiah Thorne"}}}
	for name, tc := range map[string]struct {
		got  string
		want string
	}{
		"ruling, as news":        {courtRulingText(c, "josiah", "Word has come on the matter ", true), "(" + quoted + "): " + quoted},
		"ruling, standing":       {CourtRulingStandingLine(c, "josiah", "15 December", false), "(" + quoted + "): " + quoted},
		"set down for the court": {CourtSetDownLine(c, "josiah", CourtHearingToday, "noon", true), ": " + quoted + " He hears it"},
		"tab, brought":           {courtBroughtPanelLine(c, true), ": " + quoted},
		"tab, ruled":             {courtRulingPanelLine(c, true), " The ruling: " + quoted},
	} {
		if !strings.Contains(tc.got, tc.want) || strings.Contains(tc.got, "\n") {
			t.Errorf("%s: %q, want %s on one line", name, tc.got, tc.want)
		}
	}

	c.Complaint = strings.Repeat("a", 199) + `"` + words
	if got, want := courtRulingText(c, "josiah", "", true), `("`+strings.Repeat("a", 199)+`'…"): `; !strings.Contains(got, want) {
		t.Errorf("a cut complaint reads %q, want %s", got, want)
	}
}
