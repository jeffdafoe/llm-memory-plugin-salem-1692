package villagepeople

import (
	_ "embed" // go:embed puts characters.md into the binary at build time
	"fmt"
	"slices"
	"strconv"
	"strings"
)

//go:embed characters.md
var charactersFile string

// character is one written person of characters.md, without a name.
type character struct {
	Title string
	Woman bool
	Age   int
	Suits []Trade
	Notes []string // what the text asks of the look and the name: hairWords, lookWords, foreignNames
	Text  string
}

// texts is characters.md, read.
type texts struct {
	Trades     map[Trade]string
	Characters []character
	Ending     string
}

// written is read once, when the program starts. The file is part of the program,
// so a fault in it is a fault in the build, and the tests find it.
var written = func() texts {
	t, err := readTexts(charactersFile)
	if err != nil {
		panic("sim/villagepeople: characters.md: " + err.Error())
	}
	return t
}()

// readTexts reads the three parts of the file: "# Trades", "# Characters" and
// "# Ending". Each "### " in the first two starts one text.
func readTexts(file string) (texts, error) {
	file = strings.ReplaceAll(file, "\r\n", "\n")
	out := texts{Trades: map[Trade]string{}}
	_, rest, ok1 := strings.Cut(file, "\n# Trades\n")
	trades, rest, ok2 := strings.Cut(rest, "\n# Characters\n")
	people, ending, ok3 := strings.Cut(rest, "\n# Ending\n")
	if !ok1 || !ok2 || !ok3 {
		return out, fmt.Errorf("want the parts Trades, Characters and Ending")
	}
	out.Ending = strings.TrimSpace(ending)
	for _, part := range strings.Split(trades, "\n### ")[1:] {
		name, text, _ := strings.Cut(part, "\n")
		out.Trades[Trade(name)] = strings.TrimSpace(text)
	}
	for _, trade := range writtenTrades {
		if out.Trades[trade] == "" {
			return out, fmt.Errorf("no text for the trade %q", trade)
		}
	}
	if len(out.Trades) != len(writtenTrades) {
		return out, fmt.Errorf("%d trade texts, want %d", len(out.Trades), len(writtenTrades))
	}
	for _, part := range strings.Split(people, "\n### ")[1:] {
		c, err := readCharacter(part)
		if err != nil {
			return out, err
		}
		out.Characters = append(out.Characters, c)
	}
	return out, nil
}

// readCharacter reads "1. Title", "man, 54 | trades | notes" and the text.
func readCharacter(part string) (character, error) {
	title, rest, _ := strings.Cut(part, "\n")
	line, text, _ := strings.Cut(rest, "\n")
	_, name, _ := strings.Cut(title, ". ")
	c := character{Title: name, Text: strings.TrimSpace(text)}
	fields := strings.Split(line, " | ")
	if name == "" || c.Text == "" || len(fields) < 2 || len(fields) > 3 {
		return c, fmt.Errorf("%q: want a title, a line with two or three parts, and a text", title)
	}
	sex, age, _ := strings.Cut(fields[0], ", ")
	n, err := strconv.Atoi(age)
	if err != nil || (sex != "man" && sex != "woman") {
		return c, fmt.Errorf("%q: %q is not man or woman with an age", title, fields[0])
	}
	c.Woman, c.Age = sex == "woman", n
	for _, s := range strings.Split(fields[1], ", ") {
		if !slices.Contains(writtenTrades, Trade(s)) {
			return c, fmt.Errorf("%q: unknown trade %q", title, s)
		}
		c.Suits = append(c.Suits, Trade(s))
	}
	if len(fields) == 3 {
		c.Notes = strings.Split(fields[2], ", ")
		hair, names := 0, 0
		for _, w := range c.Notes {
			_, isHair := hairWords[w]
			_, isName := foreignNames[w]
			switch {
			case isHair:
				hair++
			case isName:
				names++
			case !slices.Contains(lookWords, w):
				return c, fmt.Errorf("%q: unknown note %q", title, w)
			}
		}
		if hair > 1 || names > 1 {
			return c, fmt.Errorf("%q: two colours of hair, or two kinds of name", title)
		}
	}
	return c, nil
}
