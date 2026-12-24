package villagepeople

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func ageInWords(n int) string {
	tens := []string{"twenty", "thirty", "forty", "fifty", "sixty", "seventy"}[n/10-2]
	if n%10 == 0 {
		return tens
	}
	return tens + "-" + []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}[n%10-1]
}

// TestCharacters checks what the draw takes for granted about the written texts.
func TestCharacters(t *testing.T) {
	villagers := ourVillagers(t)
	titles := map[string]bool{}
	for _, c := range written.Characters {
		if titles[c.Title] {
			t.Errorf("%q is there twice", c.Title)
		}
		titles[c.Title] = true
		sex := "man"
		if c.Woman {
			sex = "woman"
		}
		opening, _, _ := strings.Cut(c.Text, ".")
		if !strings.HasPrefix(opening, "You are a") || !hasWord(opening, sex) || !strings.Contains(opening, ageInWords(c.Age)) {
			t.Errorf("%q does not begin with a %s of %d: %q", c.Title, sex, c.Age, opening)
		}
		if n := len(strings.Split(c.Text, "\n\n")); n != 3 {
			t.Errorf("%q has %d paragraphs, want 3: the person, the witches, the speech", c.Title, n)
		}
		if n := len(strings.Fields(c.Text)); n < 140 || n > 220 {
			t.Errorf("%q has %d words", c.Title, n)
		}
		for _, name := range slices.Concat(menNames, womenNames, surnames) {
			if hasWord(c.Text, name) {
				t.Errorf("%q names %s, who can be a neighbor", c.Title, name)
			}
		}
	}
	all := written.Ending
	for _, c := range written.Characters {
		all += c.Text
	}
	for trade, text := range written.Trades {
		all += text
		if !strings.HasPrefix(text, "You are {name}, ") || strings.Count(text, "{") != 1 {
			t.Errorf("the text of the %s must begin with the name, and have it once", trade)
		}
	}
	for _, our := range villagers {
		first, last := splitName(untitled(our.Name))
		// "Hope" and "Grace" are words too, so only whole names count for those.
		if strings.Contains(all, first+" "+last) {
			t.Errorf("a text names %s", our.Name)
		}
	}
	if odd := regexp.MustCompile(`[^\x20-\x7e\n]`).FindString(all); odd != "" {
		t.Errorf("the texts have the character %q", odd)
	}
}

// TestEveryTradeHasAChoice: with as many characters for each trade as there are trades,
// drawCast always finds one, whatever the others took.
func TestEveryTradeHasAChoice(t *testing.T) {
	for _, trade := range writtenTrades {
		n := 0
		for _, c := range written.Characters {
			if slices.Contains(c.Suits, trade) {
				n++
			}
		}
		if n < len(writtenTrades) {
			t.Errorf("%d characters suit the %s, want %d or more", n, trade, len(writtenTrades))
		}
	}
}

func TestReadTextsRefusesFaults(t *testing.T) {
	for name, change := range map[string][2]string{
		"a part is missing":  {"\n# Ending\n", "\n"},
		"a trade is missing": {"### smith\n", "### smithy\n"},
		"no age":             {"man, 54 | tavern", "man | tavern"},
		"unknown trade":      {"man, 54 | tavern", "man, 54 | tavernkeeper"},
		"unknown note":       {"| red hair, Irish name", "| red hair, Irish"},
		"two hair colours":   {"| red hair, Irish name", "| red hair, dark hair"},
		"two kinds of name":  {"| red hair, Irish name", "| Welsh name, Irish name"},
	} {
		if !strings.Contains(charactersFile, change[0]) {
			t.Fatalf("%s: characters.md does not have %q", name, change[0])
		}
		if _, err := readTexts(strings.Replace(charactersFile, change[0], change[1], 1)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
