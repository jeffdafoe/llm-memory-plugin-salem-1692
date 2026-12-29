package handlers

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// visit_facts_test.go — LLM-1550: recall and memorize of a villager who is in another village.
// What he has learned there comes from that village, and what he knows of home from home.

// josiahInBeverly is what his home gives to the two tools while he is in Beverly. Both villages
// have a John Ellis, and only Beverly has a Margaret Farnum.
func josiahInBeverly(query string) HandlerInput {
	return HandlerInput{
		ActorID: "josiah", LLMMemoryAgent: "zbbs-josiah-thorne", MemoryHasPartition: true, MemoryDateStamp: "2026-12-29", Args: RecallArgs{Query: query},
		Visiting: "Beverly",
		RecallFacts: perception.RecallFacts{
			Here: "Salem", Village: "Salem", Villages: []string{"Beverly", "Ipswich"},
			People:     []perception.RecallPerson{{Name: "John Ellis", Known: true, Text: "John Ellis works at the Tavern of home."}},
			PlaceNames: []string{"Tavern", "Mill"},
		},
		VisitFacts: perception.RecallFacts{
			People: []perception.RecallPerson{
				{Name: "John Ellis of Beverly", Known: true, Text: "John Ellis of Beverly keeps the Tavern there."},
				{Name: "Margaret Farnum of Beverly", Known: true},
				{Name: "Moses James of Beverly", Text: "You don't know where Moses James of Beverly works; someone may tell you."},
			},
			Places:     []perception.RecallFact{{Text: "The Tavern is where John Ellis of Beverly works.", Places: []string{"Tavern"}}},
			Dealings:   []perception.RecallFact{{Text: "You have promised to work for John Ellis of Beverly.", Person: "John Ellis of Beverly"}},
			PlaceNames: []string{"Tavern", "Inn"},
		},
	}
}

func TestRecall_WhileHeIsAway(t *testing.T) {
	const (
		homeJohn  = "John Ellis works at the Tavern of home."
		john      = "John Ellis of Beverly keeps the Tavern there."
		margaret  = "You have met Margaret Farnum of Beverly."
		moses     = "You don't know where Moses James of Beverly works; someone may tell you."
		theTavern = "The Tavern is where John Ellis of Beverly works."
		theJob    = "You have promised to work for John Ellis of Beverly."
	)
	for query, c := range map[string]struct {
		knows    []string // in this order
		searches []string // the villages, "" is home
	}{
		"John Ellis":                        {[]string{homeJohn}, []string{""}},
		"John Ellis of Beverly":             {[]string{theJob, john}, []string{"Beverly"}},
		"John Ellis of Ipswich":             {nil, []string{"Ipswich"}},
		"what did I promise":                {[]string{theJob}, []string{"Beverly", ""}},
		"Moses James":                       {[]string{moses}, []string{"Beverly", ""}}, // home has none
		"Tavern":                            {[]string{theTavern}, []string{"Beverly", ""}},
		"people I spoke with":               {[]string{john, margaret}, []string{"Beverly", ""}},
		"who I have met here":               {[]string{john, margaret}, []string{"Beverly", ""}},
		"Beverly village places":            {[]string{theTavern}, []string{"Beverly"}},
		"who did John Ellis speak of":       {[]string{homeJohn}, []string{""}},
		"the price of nails":                {nil, []string{"Beverly", ""}},
		"Beverly places, Margaret Farnum":   {nil, []string{"Beverly"}}, // see below
		"Hannah Boggs of Salem":             {nil, []string{""}},
		"whom have I met in Salem":          {nil, []string{""}},
		"John Ellis of Beverly and Salem's": {[]string{theJob, john}, []string{"Beverly", ""}},
	} {
		s := &fakeSearcher{}
		out, err := runRecall(t, s, josiahInBeverly(query))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(s.gotVillages, c.searches) {
			t.Errorf("%q: searched %q, want %q", query, s.gotVillages, c.searches)
		}
		if query == "Beverly places, Margaret Farnum" {
			// She matches, but there is nothing to tell of her, and so the places are told.
			c.knows = []string{theTavern}
		}
		want := recallNoMemoryText
		if len(c.knows) > 0 {
			want = recallKnownHeader + strings.Join(c.knows, "\n")
		}
		if out != want {
			t.Errorf("%q: %q, want %q", query, out, want)
		}
	}

	// At home the same words are about home, as ever.
	in := josiahInBeverly("people I spoke with")
	in.Visiting, in.VisitFacts = "", perception.RecallFacts{}
	s := &fakeSearcher{}
	if out, _ := runRecall(t, s, in); out != recallNoMemoryText || !slices.Equal(s.gotVillages, []string{""}) {
		t.Errorf("at home: %q, searched %q", out, s.gotVillages)
	}

	// With notes of both villages, each part says of which one it is.
	s = &fakeSearcher{hits: []llm.MemoryHit{{Heading: "## Nails", ChunkText: "Two coins."}}}
	out, _ := runRecall(t, s, josiahInBeverly("the price of nails"))
	if a, b := strings.Index(out, "You remember of Beverly:"), strings.Index(out, "You remember of Salem:"); a < 0 || b < a {
		t.Errorf("%q", out)
	}
}

func TestMemorize_TheFolderOfAVillage(t *testing.T) {
	for topic, c := range map[string]struct{ home, away string }{
		"The spring":                 {"", "villages/beverly/"},
		"John Ellis":                 {"", "villages/beverly/"},
		"John Ellis of Beverly":      {"villages/beverly/", "villages/beverly/"},
		"News of Ipswich":            {"villages/ipswich/", "villages/ipswich/"},
		"Prices in Salem":            {"", ""}, // about home, there too
		"Salem and Beverly compared": {"villages/beverly/", "villages/beverly/"},
	} {
		for _, prefix := range []string{"", "josiah-thorne/"} {
			for visiting, want := range map[string]string{"": c.home, "Beverly": c.away} {
				in := josiahInBeverly("")
				in.Args, in.Visiting, in.MemorySlugPrefix = MemorizeArgs{Topic: topic, Body: "b"}, visiting, prefix
				w := &fakeWriter{}
				if _, err := runMemorize(t, w, in); err != nil {
					t.Fatal(err)
				}
				if slug := prefix + want + "memory/2026-12-29-" + sim.Slugify(topic); len(w.saves) != 1 || w.saves[0].slug != slug || w.gotListPre != prefix+want+"memory/" {
					t.Errorf("%q, visiting %q: saved %+v and counted %q, want %q", topic, visiting, w.saves, w.gotListPre, slug)
				}
			}
		}
	}
}

// What the host sends is in his names, and what the home takes of it is lines of a decent
// length.
func TestMindKnows(t *testing.T) {
	snap := &sim.Snapshot{
		VillageName: "Beverly",
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"guest": {Kind: sim.KindNPCShared, DisplayName: "Josiah Thorne of Salem", Guest: &sim.GuestMark{VillageID: "salem", VillageName: "Salem"},
				Acquaintances: map[string]sim.Acquaintance{"John Ellis": {}}},
			"john":  {Kind: sim.KindNPCShared, DisplayName: "John Ellis", Role: "tavernkeeper", WorkStructureID: "tavern"},
			"other": {Kind: sim.KindNPCShared, DisplayName: "Hannah Boggs of Salem", Guest: &sim.GuestMark{VillageID: "salem", VillageName: "Salem"}},
		},
		Structures: map[sim.StructureID]*sim.Structure{"tavern": {ID: "tavern", DisplayName: "Tavern"}},
	}
	raw, err := json.Marshal(mindKnows(perception.BuildRecallFacts(snap, "guest")))
	if err != nil {
		t.Fatal(err)
	}
	call := firstCall()
	if err := json.Unmarshal(raw, &call.Knows); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(call)
	got, err := parseMindCall(body, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []perception.RecallPerson{
		{Name: "Hannah Boggs", Text: "You don't know where Hannah Boggs works; someone may tell you."},
		{Name: "John Ellis of Beverly", Known: true, Text: "John Ellis of Beverly is a tavernkeeper and works at the Tavern."},
	}
	if f := got.Knows.facts(); !slices.Equal(sortedPeople(f.People), want) || !slices.Equal(f.PlaceNames, []string{"Tavern"}) {
		t.Errorf("%+v, want %+v", f, want)
	}

	hostile := &MindKnows{People: slices.Repeat([]MindFact{{Person: "A\nB", Says: strings.Repeat("x", 9000)}}, 500), Places: []MindFact{{}}, Bought: []MindPurchase{{Good: "salt"}}}
	f := hostile.facts()
	if len(f.People) != maxKnowsN || f.People[0].Name != "A B" || len(f.People[0].Text) > maxKnowsSays || f.Places != nil || f.Purchases != nil {
		t.Errorf("%d people, the first %q with %d characters, %d places, %d goods", len(f.People), f.People[0].Name, len(f.People[0].Text), len(f.Places), len(f.Purchases))
	}
	call.Knows = hostile
	body, _ = json.Marshal(call)
	if got, err := parseMindCall(body, false); err != nil || got.Knows != nil {
		t.Errorf("too much of it stops his turn, or is taken: %v", err)
	}
	if f := (*MindKnows)(nil).facts(); f.People != nil {
		t.Error("an older host")
	}
}

func sortedPeople(p []perception.RecallPerson) []perception.RecallPerson {
	slices.SortFunc(p, func(a, b perception.RecallPerson) int { return strings.Compare(a.Name, b.Name) })
	return p
}

// A guest from Beverly comes in. His notes about people of Beverly are in the folder of
// Beverly, as recall has it.
func TestOwnNotes_OfAGuest(t *testing.T) {
	b := newOwnNotesBench(t, noteHit("a", "A", "a", 0.9))
	b.snap.Actors["John Ellis of Beverly"] = &sim.ActorSnapshot{DisplayName: "John Ellis of Beverly", Guest: &sim.GuestMark{VillageName: "Beverly"}}
	b.look(at("Mill", "John Ellis", "John Ellis of Beverly"))
	want := []ownNotesSearch{
		{"zbbs-gideon-marsh", "John Ellis, Mill", "memory/", 40, true},
		{"zbbs-gideon-marsh", "John Ellis of Beverly", "villages/beverly/memory/", 40, true},
	}
	if !slices.Equal(b.search.searches, want) {
		t.Errorf("searched %+v, want %+v", b.search.searches, want)
	}
}
