package handlers

import (
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

func TestRecallVillages(t *testing.T) {
	facts := perception.RecallFacts{Village: "Salem", Villages: []string{"Beverly", "Beverly Farms", "Martha's Vineyard", "St Johns"}}
	for query, want := range map[string][]string{
		"Hannah Boggs":                                         {""},
		"last business with John Ellis":                        {""},
		"Hannah Boggs of Beverly — past dealings":              {"Beverly"},
		"hannah boggs of beverly":                              {"Beverly"},
		"who I met in Beverly":                                 {"Beverly"},
		"Beverly's innkeeper":                                  {"Beverly"},
		"John Ellis of Beverly Farms":                          {"Beverly Farms"},
		"the ferry at Martha’s Vineyard":                       {"Martha's Vineyard"},
		"St. Johns, price of nails":                            {"St Johns"},
		"Beverlyish talk":                                      {""},
		"Hannah Boggs of Salem":                                {""},
		"John Ellis of Beverly or of Salem":                    {"Beverly", ""},
		"prices in Beverly, Beverly Farms, Salem and St Johns": {"Beverly", "Beverly Farms", ""}, // no more than three searches
		"": {""},
	} {
		if got := recallVillages(HandlerInput{RecallFacts: facts}, query); !slices.Equal(got, want) {
			t.Errorf("recallVillages(%q) = %q, want %q", query, got, want)
		}
	}
	if got := recallVillages(HandlerInput{}, "Hannah Boggs of Beverly"); !slices.Equal(got, []string{""}) {
		t.Errorf("a village that knows no other: %q", got)
	}
}

// Each village is searched on its own, and what is found is under its name: the text of a note
// often does not say it.
func TestRecall_SearchesTheVillageOfTheQuestion(t *testing.T) {
	in := HandlerInput{
		ActorID: "lewis", LLMMemoryAgent: "salem-vendor", MemorySlugPrefix: "lewis-walker/", MemoryHasPartition: true,
		RecallFacts: perception.RecallFacts{Village: "Salem", Villages: []string{"Beverly"}},
	}
	s := &fakeSearcher{hits: []llm.MemoryHit{{Heading: "## Hannah Boggs", ChunkText: "She keeps the inn."}}}
	for query, want := range map[string][]string{
		"Hannah Boggs":                      {""},
		"Hannah Boggs of Beverly":           {"Beverly"},
		"Hannah Boggs of Beverly and Salem": {"Beverly", ""},
	} {
		s.gotVillages = nil
		in.Args = RecallArgs{Query: query}
		out, err := runRecall(t, s, in)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(s.gotVillages, want) || s.gotPrefix != "lewis-walker/" {
			t.Errorf("%q: searched %q in %q, want %q", query, s.gotVillages, s.gotPrefix, want)
		}
		if got := strings.Contains(out, "You remember of Beverly:\n"); got != slices.Contains(want, "Beverly") {
			t.Errorf("%q: %q", query, out)
		}
		ofHome := "You remember:\n"
		if len(want) > 1 {
			ofHome = "You remember of Salem:\n" // beside the other one it needs its name
		}
		if got := strings.Contains(out, ofHome); got != slices.Contains(want, "") {
			t.Errorf("%q: %q", query, out)
		}
	}
}

// The neighbor who asks him has the name of the one for whom he looks: the answer says that it
// was the other one.
func TestRecall_ANamesakeIsWithHim(t *testing.T) {
	const line = "That was Hannah Boggs of Beverly. The Hannah Boggs who is with you now is your neighbor, and had no part in it."
	s := &fakeSearcher{hits: []llm.MemoryHit{{Heading: "## Hannah Boggs", ChunkText: "She keeps the inn."}}}
	for name, c := range map[string]struct {
		query, visiting string
		withHim, want   bool
	}{
		"she asks, and he looks for the other":  {"Hannah Boggs of Beverly", "", true, true},
		"he looks for both":                     {"Hannah Boggs of Beverly and Salem", "", true, true},
		"he looks for her":                      {"Hannah Boggs", "", true, false},
		"he looks for somebody else of Beverly": {"John Ellis of Beverly", "", true, false},
		"she is not with him":                   {"Hannah Boggs of Beverly", "", false, false},
		"he is in Beverly":                      {"Hannah Boggs of Beverly", "Beverly", true, false},
	} {
		out, err := runRecall(t, s, HandlerInput{
			ActorID: "lewis", LLMMemoryAgent: "salem-vendor", MemorySlugPrefix: "lewis-walker/", MemoryHasPartition: true, Visiting: c.visiting,
			RecallFacts: perception.RecallFacts{Village: "Salem", Villages: []string{"Beverly"}, People: []perception.RecallPerson{{Name: "Hannah Boggs", WithHim: c.withHim}}},
			Args:        RecallArgs{Query: c.query},
		})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, line) != c.want {
			t.Errorf("%s: %q", name, out)
		}
	}
}
