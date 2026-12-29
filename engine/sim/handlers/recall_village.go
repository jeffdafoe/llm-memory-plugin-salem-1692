package handlers

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// recall_village.go — LLM-1550: which village a question of recall, or a note, is about.
//
// Every village starts with the same people. A villager who has been to Beverly has notes about
// two Hannah Boggs, and a search by meaning brings up both: in the trials 22 of 67 answers after
// such a search gave the deals of one to the other. The notes themselves often leave out the
// village, so the hits cannot be sorted by their text. The question can: "Hannah Boggs of
// Beverly" is about Beverly, and "Hannah Boggs" is about home, as in all that he reads. With
// this rule it was 0 of 161.

const (
	// recallMaxVillages is the most villages that one question is looked up in.
	recallMaxVillages = 3
	// visitListMax is how many people or places a question like "whom have I met here" brings.
	visitListMax = 12
)

// namedVillages returns the villages that a text names, in its order, with "" for his own.
func namedVillages(f perception.RecallFacts, text string) []string {
	words := strings.Fields(normalizeRecallText(text))
	type name struct {
		village string
		words   []string
	}
	names := make([]name, 0, len(f.Villages)+1)
	for _, v := range f.Villages {
		names = append(names, name{v, strings.Fields(normalizeRecallText(v))})
	}
	names = append(names, name{"", strings.Fields(normalizeRecallText(f.Village))})
	// The longest name first, so that "Beverly Farms" is not Beverly.
	slices.SortStableFunc(names, func(a, b name) int { return cmp.Compare(len(b.words), len(a.words)) })

	var found []string
	for i := 0; i < len(words); i++ {
		for _, n := range names {
			if len(n.words) > 0 && i+len(n.words) <= len(words) && recallWordsEqual(words[i:i+len(n.words)], n.words) {
				if !slices.Contains(found, n.village) && len(found) < recallMaxVillages {
					found = append(found, n.village)
				}
				i += len(n.words) - 1
				break
			}
		}
	}
	return found
}

// recallVillages returns the villages in whose notes a question is looked up, with "" for his
// own. A question that names none is about home. But "whom have I met here", asked in Beverly,
// names nobody of home either, and is about both.
func recallVillages(in HandlerInput, query string) []string {
	if found := namedVillages(in.RecallFacts, query); len(found) > 0 {
		return found
	}
	if in.Visiting != "" && !namesNeighbor(in.RecallFacts, query) {
		return []string{in.Visiting, ""}
	}
	return []string{""}
}

// namesNeighbor reports whether a text has the whole name of somebody of his own village.
func namesNeighbor(f perception.RecallFacts, text string) bool {
	words := normalizeRecallText(text)
	return slices.ContainsFunc(f.People, func(p perception.RecallPerson) bool {
		name := normalizeRecallName(p.Name)
		return name != "" && strings.Contains(words, name)
	})
}

// memoryFolder is where a note on this topic goes. What he writes down in another village is
// about it, and so is a note at home that names it: recall looks for "John Ellis of Beverly"
// only there.
func memoryFolder(in HandlerInput, topic string) string {
	named := namedVillages(in.RecallFacts, topic)
	for _, village := range named {
		if village != "" {
			return VisitFolder(in.MemorySlugPrefix, village)
		}
	}
	if in.Visiting != "" && len(named) == 0 { // "Hannah Boggs of Salem" is about home there too
		return VisitFolder(in.MemorySlugPrefix, in.Visiting)
	}
	return in.MemorySlugPrefix
}

// villageHits is what one search found, and where: "" is home.
type villageHits struct {
	village string
	hits    []llm.MemoryHit
	// others are the neighbors who are with him now and have the name of somebody of that
	// village for whom he looked.
	others []string
}

// namesakesWithHim returns the neighbors with whom he speaks now and whose name is in a question
// about another village. John Ellis of Salem asked him about the last business between them. He
// looked up "John Ellis of Beverly" and told the man before him what he had found: so it was in
// 14 of 15 such answers of the trials, and with the line that says who it was in 0 of 7.
func namesakesWithHim(in HandlerInput, village, query string) []string {
	if village == "" || in.Visiting != "" {
		return nil
	}
	words := normalizeRecallText(query)
	var out []string
	for _, p := range in.RecallFacts.People {
		if name := normalizeRecallName(p.Name); p.WithHim && name != "" && strings.Contains(words, name) {
			out = append(out, p.Name)
		}
	}
	return out
}

// recallNotes searches his notes, once for each village that the question is about.
func recallNotes(ctx context.Context, searcher llm.MemorySearcher, in HandlerInput, namespace, query string) ([]villageHits, error) {
	var out []villageHits
	for _, village := range recallVillages(in, query) {
		hits, err := searcher.SearchMemory(ctx, llm.MemorySearch{
			Namespace: namespace, Query: query, SlugPrefix: in.MemorySlugPrefix, Village: village, Limit: recallResultLimit,
		})
		if err != nil {
			return nil, err
		}
		if len(hits) > 0 {
			out = append(out, villageHits{village, hits, namesakesWithHim(in, village, query)})
		}
	}
	if len(out) > 1 {
		// Beside those of another village, the notes of home say that they are of home.
		for i := range out {
			out[i].village = cmp.Or(out[i].village, in.RecallFacts.Village)
		}
	}
	return out, nil
}

// Words that ask for all that he has learned in the village where he is.
var (
	askPeople = map[string]bool{"met": true, "meet": true, "people": true, "folk": true, "folks": true, "who": true, "whom": true, "spoke": true, "spoken": true, "talked": true, "names": true}
	askPlaces = map[string]bool{"places": true, "place": true, "shops": true, "where": true}
)

// matchVisitFacts picks the facts of the village where he is that a question calls up. There
// the people have their village in the name, "Margaret Farnum of Beverly". When he says only
// "Margaret Farnum" he means somebody of home, unless he names the village as well, or home has
// nobody of that name.
func matchVisitFacts(in HandlerInput, query string) []string {
	if in.Visiting == "" {
		return nil
	}
	f, home := in.VisitFacts, in.RecallFacts
	words := normalizeRecallText(query)
	named := namedVillages(home, query)
	here := slices.Contains(named, in.Visiting)
	if len(named) > 0 && !here {
		return nil // "whom have I met in Salem"
	}
	ofVillage := " of " + in.Visiting
	names := slices.Clone(f.PlaceNames)
	for _, p := range f.People {
		bare, his := strings.CutSuffix(p.Name, ofVillage)
		if !his {
			continue
		}
		// Its words are set aside, or "John" out of "John Ellis" would find him.
		names = append(names, bare)
		if !strings.Contains(words, normalizeRecallName(bare)) {
			continue
		}
		atHome := slices.ContainsFunc(home.People, func(q perception.RecallPerson) bool { return q.Name == bare })
		if here || !atHome {
			query += " " + p.Name
		}
	}
	f.PlaceNames = names
	found := matchRecallFacts(f, query)
	if len(found) > 0 || namesNeighbor(home, query) {
		return found
	}
	asks := func(set map[string]bool) bool {
		return slices.ContainsFunc(strings.Fields(words), func(w string) bool { return set[w] })
	}
	if asks(askPeople) {
		for _, p := range f.People {
			if p.Known && len(found) < visitListMax {
				found = append(found, cmp.Or(p.Text, "You have met "+p.Name+"."))
			}
		}
	}
	if asks(askPlaces) {
		for _, p := range f.Places[:min(len(f.Places), visitListMax)] {
			found = append(found, p.Text)
		}
	}
	return found
}
