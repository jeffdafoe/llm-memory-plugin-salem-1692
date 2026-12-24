package court

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// traveler_test.go — read_record for a name that no villager has (LLM-1505).

func TestReadRecord_Traveler(t *testing.T) {
	const (
		peddler = "Asa Larkin the salt-peddler"
		buyer   = "Asa Larkin the iron-buyer"
	)
	for _, c := range []struct {
		name         string
		person, with string
		travelers    []string
		unreadable   bool
		readFor      []string // the reads of a traveler
		want         []string
		not          []string
	}{
		{
			name: "a traveler by his short name", person: "Asa Larkin", travelers: []string{"Amos Tilden the salt-peddler", peddler},
			readFor: []string{peddler},
			want:    []string{"The record of " + peddler + " (a traveler, not a villager), Dec 22 to Dec 23:\n(The record knows a traveler only by his name.", peddler + ` said: "Salt, ma'am?"`},
		},
		{
			name: "one man with two trades", person: "asa larkin", travelers: []string{buyer, peddler},
			readFor: []string{buyer + "+" + peddler},
			want:    []string{"The record of " + buyer + ", also " + peddler + " (a traveler"},
		},
		{
			name: "a villager first, and the traveler is named", person: "Lewis Walker", travelers: []string{"Lewis Walker the tinker"},
			want: []string{"The record of Lewis Walker, Dec 22 to Dec 23:\n(Lewis Walker is a villager.", "Lewis Walker the tinker. To read about the traveler", "My ledger is gone!"},
			not:  []string{"not a villager"},
		},
		{
			name: "the traveler by the whole name", person: "Lewis Walker the tinker", travelers: []string{"Lewis Walker the tinker"},
			readFor: []string{"Lewis Walker the tinker"},
			want:    []string{"The record of Lewis Walker the tinker (a traveler"},
		},
		{
			name: "a villager, and no traveler of the name", person: "Lewis Walker", travelers: []string{peddler},
			want: []string{"The record of Lewis Walker, Dec 22 to Dec 23:\n(Lines, by kind, in all parts: talk 1.)\nDec 22"},
			not:  []string{"traveler"},
		},
		{
			name: "a traveler with a villager", person: "Asa Larkin", with: "Josiah Thorne", travelers: []string{peddler},
			readFor: []string{peddler + " with josiah Josiah Thorne"},
			want:    []string{"What passed between " + peddler + " (a traveler, not a villager) and Josiah Thorne, Dec 22", "paid Josiah Thorne 5 coins", "A traveler's orders end when he leaves"},
		},
		{
			name: "a villager with a traveler", person: "Josiah Thorne", with: "Asa Larkin", travelers: []string{peddler},
			readFor: []string{peddler + " with josiah Josiah Thorne"},
			want:    []string{"What passed between Josiah Thorne and " + peddler + " (a traveler, not a villager)"},
		},
		{
			name: "two travelers", person: "Asa Larkin", with: "Amos Tilden", travelers: []string{"Amos Tilden the carter", peddler},
			want: []string{"[refused] " + peddler + " and Amos Tilden the carter are both travelers."},
		},
		{
			name: "nobody", person: "Asa Larkin", travelers: []string{"Amos Tilden the salt-peddler"},
			want: []string{`[refused] No villager is named "Asa Larkin", and no traveler of that name is in the record for Dec 22 to Dec 23. Other days can have one.`},
		},
		{
			name: "more than one", person: "Larkin", travelers: []string{peddler, "Silas Larkin the carter"},
			want: []string{`more than one traveler answers to it: ` + peddler + `, Silas Larkin the carter. Give the whole name.`},
		},
		{
			name: "the names cannot be read, and nobody has the name", person: "Asa Larkin", unreadable: true,
			want: []string{recordUnreadable},
		},
		{
			name: "the names cannot be read, and a villager has it", person: "Lewis Walker", unreadable: true,
			want: []string{"The record of Lewis Walker", "My ledger is gone!"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ctx, caseID := courtTestWorld(t)
			records := &fakeRecords{travelers: c.travelers}
			if c.unreadable {
				records.noTravelers = errors.New("the database is away")
			}
			r := &Runner{ctx: ctx, w: w, records: records}
			s := &session{r: r, info: sim.CourtSessionInfo{Case: &sim.CourtCase{ID: caseID}}}
			got := s.readRecord(ctx, c.person, c.with, "2026-12-22", "2026-12-23", everything, 0)
			for _, want := range c.want {
				if !strings.Contains(got, want) {
					t.Errorf("the answer lacks %q:\n%s", want, got)
				}
			}
			for _, not := range c.not {
				if strings.Contains(got, not) {
					t.Errorf("the answer has %q:\n%s", not, got)
				}
			}
			if !slices.Equal(records.readFor, c.readFor) {
				t.Errorf("read for %q, want %q", records.readFor, c.readFor)
			}
		})
	}
}

func TestReadRecordSaysThatTravelersCanBeRead(t *testing.T) {
	for _, spec := range toolSpecs {
		if spec.Name == "read_record" && !strings.Contains(spec.Description, "a villager or a traveler") {
			t.Errorf("the description says nothing of travelers: %s", spec.Description)
		}
	}
}
