package handlers

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// mind_knows.go — LLM-1550: what a guest has learned in the host's village, on its way to his
// home, where his recall runs. The lines are those that a villager gets there from recall.

// mindKnows is the host's side: f is in the names of its world.
func mindKnows(f perception.RecallFacts) *MindKnows {
	f = f.AsSeen()
	k := &MindKnows{PlaceNames: f.PlaceNames}
	facts := func(from []perception.RecallFact) (out []MindFact) {
		for _, x := range from {
			out = append(out, MindFact{Says: x.Text, Person: x.Person, Places: x.Places})
		}
		return out
	}
	k.Dealings, k.Places = facts(f.Dealings), facts(f.Places)
	for _, p := range f.People {
		k.People = append(k.People, MindFact{Says: p.Text, Person: p.Name, Known: p.Known})
	}
	for _, p := range f.Purchases {
		k.Bought = append(k.Bought, MindPurchase{Good: p.Good, Pronoun: p.Pronoun, Of: p.Of, Names: p.Names})
	}
	// Whom he has not met goes first when it is too much for the road.
	if b, err := json.Marshal(k); err != nil || len(b) > maxMindKnows {
		k.People = slices.DeleteFunc(k.People, func(p MindFact) bool { return !p.Known })
	}
	return k
}

// facts is the home's side. Each line goes to his model as an answer of recall, so it is one
// line, and not a long one. It is no more than the host can write into his scene.
func (k *MindKnows) facts() perception.RecallFacts {
	var f perception.RecallFacts
	if k == nil {
		return f
	}
	line := func(s string) string {
		s, _ = sim.SanitizeText(s, 0)
		if utf8.RuneCountInString(s) > maxKnowsSays {
			s = strings.TrimSpace(string([]rune(s)[:maxKnowsSays]))
		}
		return s
	}
	lines := func(from []string) (out []string) {
		for _, s := range from[:min(len(from), maxKnowsN)] {
			out = append(out, line(s))
		}
		return out
	}
	facts := func(from []MindFact) (out []perception.RecallFact) {
		for _, x := range from[:min(len(from), maxKnowsN)] {
			if says := line(x.Says); says != "" {
				out = append(out, perception.RecallFact{Text: says, Person: line(x.Person), Places: lines(x.Places)})
			}
		}
		return out
	}
	f.Dealings, f.Places, f.PlaceNames = facts(k.Dealings), facts(k.Places), lines(k.PlaceNames)
	for _, p := range k.People[:min(len(k.People), maxKnowsN)] {
		if name := line(p.Person); name != "" {
			f.People = append(f.People, perception.RecallPerson{Name: name, Known: p.Known, Text: line(p.Says)})
		}
	}
	for _, p := range k.Bought[:min(len(k.Bought), maxKnowsN)] {
		if good, of := line(p.Good), line(p.Of); good != "" && of != "" {
			f.Purchases = append(f.Purchases, perception.RecallPurchase{Good: good, Pronoun: line(p.Pronoun), Of: of, Names: lines(p.Names)})
		}
	}
	return f
}
