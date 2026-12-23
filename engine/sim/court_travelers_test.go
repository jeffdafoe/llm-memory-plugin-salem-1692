package sim

import (
	"slices"
	"testing"
)

func TestCourtTravelersNamed(t *testing.T) {
	names := []string{
		"Asa Larkin the iron-buyer", "Asa Larkin the salt-peddler", "Ephraim Pollard the itinerant musician",
		"Jonas Pollard the carter", "Master Whitcombe the carter (4821)",
	}
	asa := names[:2]
	for _, c := range []struct {
		asked string
		found []string
		men   int
	}{
		{"Asa Larkin", asa, 1},
		{"  asa larkin ", asa, 1},
		{"Asa Larkin the salt-peddler", names[1:2], 1},
		{"Larkin", asa, 1},
		{"Pollard", names[2:4], 2},
		{"Jonas Pollard", names[3:4], 1},
		{"Whitcombe", names[4:], 1},
		// Never a part of a word, the first name alone, or the trade.
		{"arkin", nil, 0},
		{"Asa", nil, 0},
		{"Asa Larkins", nil, 0},
		{"carter", nil, 0},
		{"the salt-peddler", nil, 0},
		{"", nil, 0},
	} {
		found, men := CourtTravelersNamed(names, c.asked)
		if !slices.Equal(found, c.found) || men != c.men {
			t.Errorf("%q: %q of %d, want %q of %d", c.asked, found, men, c.found, c.men)
		}
	}
}
