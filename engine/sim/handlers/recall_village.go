package handlers

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// recall_village.go — LLM-1550: which village a question of recall is about.
//
// Every village starts with the same people. A villager who has been to Beverly has notes about
// two Hannah Boggs, and a search by meaning brings up both: in the trials 22 of 67 answers after
// such a search gave the deals of one to the other. The notes themselves often leave out the
// village, so the hits cannot be sorted by their text. The question can: "Hannah Boggs of
// Beverly" is about Beverly, and "Hannah Boggs" is about home, as in all that he reads.

// recallMaxVillages is the most villages that one question is looked up in.
const recallMaxVillages = 3

// recallVillages returns the villages that the question names, in the order of the question,
// with "" for his own. A question that names none is about home.
func recallVillages(f perception.RecallFacts, query string) []string {
	words := strings.Fields(normalizeRecallText(query))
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
	if len(found) == 0 {
		return []string{""}
	}
	return found
}

// villageHits is what one search found, and where: "" is home.
type villageHits struct {
	village string
	hits    []llm.MemoryHit
}

// recallNotes searches his notes, once for each village that the question names.
func recallNotes(ctx context.Context, searcher llm.MemorySearcher, in HandlerInput, namespace, query string) ([]villageHits, error) {
	var out []villageHits
	for _, village := range recallVillages(in.RecallFacts, query) {
		hits, err := searcher.SearchMemory(ctx, llm.MemorySearch{
			Namespace: namespace, Query: query, SlugPrefix: in.MemorySlugPrefix, Village: village, Limit: recallResultLimit,
		})
		if err != nil {
			return nil, err
		}
		if len(hits) > 0 {
			out = append(out, villageHits{village, hits})
		}
	}
	return out, nil
}
