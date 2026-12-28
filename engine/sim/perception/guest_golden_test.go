package perception

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// guest_golden_test.go — LLM-1544: the prompt of a guest from another village.

const (
	topsfieldID = "11111111-1111-4111-8111-111111111111"
	ipswichID   = "33333333-3333-4333-8333-333333333333"
	andoverID   = "44444444-4444-4444-8444-444444444444"
)

// asGuest makes an actor of a snapshot a guest from another village.
func asGuest(snap *sim.Snapshot, id sim.ActorID, villageID, village string) {
	a := *snap.Actors[id]
	a.Guest = &sim.GuestMark{VillageID: villageID, VillageName: village, HomeActorID: id}
	a.DisplayName += " of " + village
	snap.Actors[id] = &a
}

// twoJohns is the Inn of Beverly with John Ellis, who keeps it, and two guests from Topsfield:
// John Ellis, who keeps the tavern there, and Josiah Thorne. Hannah Boggs of Beverly is not
// there. reader is whose prompt it is.
func twoJohns(reader sim.ActorID) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	person := func(name, role string, coins int) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: name, Role: role, State: sim.StateIdle, Coins: coins,
			Needs: map[sim.NeedKey]int{}, InsideStructureID: "inn", CurrentHuddleID: sightHuddle}
	}
	snap := sightingBaseSnapshot()
	snap.VillageName = "Beverly"
	snap.Structures = map[sim.StructureID]*sim.Structure{"inn": {ID: "inn", DisplayName: "Inn"}, "mill": {ID: "mill", DisplayName: "Mill"}}
	snap.Actors = map[sim.ActorID]*sim.ActorSnapshot{
		"john": person("John Ellis", "innkeeper", 60), "john-topsfield": person("John Ellis", "tavernkeeper", 30),
		"josiah-topsfield": person("Josiah Thorne", "storekeeper", 40), "hannah": person("Hannah Boggs", "miller", 20),
	}
	snap.Actors["john"].WorkStructureID = "inn"
	snap.Actors["hannah"].InsideStructureID, snap.Actors["hannah"].CurrentHuddleID = "mill", ""
	asGuest(snap, "john-topsfield", topsfieldID, "Topsfield")
	asGuest(snap, "josiah-topsfield", topsfieldID, "Topsfield")
	all := map[string]sim.Acquaintance{"John Ellis": {}, "John Ellis of Topsfield": {}, "Josiah Thorne of Topsfield": {}, "Hannah Boggs": {}}
	members := map[sim.ActorID]struct{}{}
	for id, a := range snap.Actors {
		a.Acquaintances = all
		if a.CurrentHuddleID != "" {
			members[id] = struct{}{}
		}
	}
	at := func(ago time.Duration) time.Time { return sightPublished.Add(-ago) }
	snap.Huddles[sightHuddle] = &sim.Huddle{ID: sightHuddle, Members: members, RecentUtterances: []sim.Utterance{
		{SpeakerID: "john", SpeakerName: "John Ellis", Text: "Two of the name of John Ellis under one roof! Have you met Hannah Boggs yet?", At: at(40 * time.Second)},
		{SpeakerID: "john-topsfield", SpeakerName: "John Ellis of Topsfield", Text: "At home a Hannah Boggs owes me four coins.", At: at(20 * time.Second)},
	}}
	snap.SightingLedger = map[sim.ActorID]map[sim.ActorID]sim.SightingRecord{
		reader: {"hannah": {At: at(5 * time.Hour), PlaceKind: sim.SightingPlaceInside, PlaceID: "mill"}},
	}
	snap.CoinRecordWindow = 7 * 24 * time.Hour
	paid := func(from, to sim.ActorID, coins int) {
		snap.CoinRecord[from] = map[sim.ActorID]*sim.CoinPairRecord{to: {Paid: []sim.CoinPayment{{At: at(3 * time.Hour), Amount: coins}}}}
	}
	snap.CoinRecord = map[sim.ActorID]map[sim.ActorID]*sim.CoinPairRecord{}
	paid("josiah-topsfield", "john", 4)
	return snap, reader, nil
}

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "guest_with_both_john_ellises",
			summary: "LLM-1544: Josiah Thorne of Topsfield visits Beverly and stands in the Inn with Beverly's John Ellis and with his own " +
				"friend John Ellis of Topsfield. He reads 'John Ellis of Beverly' for the one and 'John Ellis' for the other, 'Josiah Thorne' " +
				"for himself, and the words of both as they said them.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return twoJohns("josiah-topsfield") },
		},
		perceptionScenario{
			name: "resident_with_guests",
			summary: "LLM-1544: the same room as Beverly's John Ellis reads it. The guests are 'John Ellis of Topsfield' and 'Josiah Thorne " +
				"of Topsfield' to him, and Hannah Boggs is his own neighbor.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return twoJohns("john") },
		},
	)
}

// quotedWords finds what stands between two quote marks on one line.
var quotedWords = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"`)

// saidLine finds a line of "## Recent conversation here", which has no quote marks.
var saidLine = regexp.MustCompile(`(?m)^(- .* said(?: \([^)]*\))?: )(.*)$`)

// ownNotes finds the section of the notes that he wrote himself, in his own names.
var ownNotes = regexp.MustCompile(`(?s)## What you made a point of remembering\n.*?\n\n`)

// TestGoldensForAGuest renders every scenario as if its subject were visiting from
// Andover. Nothing but names may differ from what the same person reads without the
// translation, no name of somebody who lives here may stand bare in what the engine
// writes, and no words of a person may change.
func TestGoldensForAGuest(t *testing.T) {
	renamed, spoken := 0, 0
	for _, sc := range perceptionScenarios {
		snap, me, warrants := sc.build()
		if snap == nil || snap.Actors[me] == nil || snap.Actors[me].FromElsewhere() || snap.Actors[me].DisplayName == "" {
			continue // an invented traveler is no guest, and a guest is one already
		}
		asGuest(snap, me, andoverID, "Andover")
		payload := Build(snap, me, warrants, sc.opts...)
		theirs := combinedPrompt(Render(payload, DefaultRenderConfig()))
		payload.Names = nil
		inTheWorld := combinedPrompt(Render(payload, DefaultRenderConfig()))

		if strings.Contains(theirs, "\uE000") {
			t.Errorf("%s: a mark was left in the prompt", sc.name)
		}
		here := " of " + sim.VillageNameOr(snap.VillageName)
		own := snap.Actors[me].DisplayName
		if strings.Contains(theirs, own) {
			t.Errorf("%s: he reads his own full name %q", sc.name, own)
		}

		// Back again, by plain replacement, and it must be the same text.
		back := theirs
		for id, a := range snap.Actors {
			if id != me && a != nil && a.DisplayName != "" {
				back = strings.ReplaceAll(back, a.DisplayName+here, a.DisplayName)
			}
		}
		for _, p := range snap.Away {
			back = strings.ReplaceAll(back, p.DisplayName+here, p.DisplayName)
		}
		bare := strings.TrimSuffix(own, " of Andover")
		if back != strings.ReplaceAll(inTheWorld, own, bare) {
			t.Errorf("%s: more than the names is different", sc.name)
		}
		if theirs != inTheWorld {
			renamed++
		}

		// Words of people are the same.
		words := func(text string) (out []string) {
			for _, m := range saidLine.FindAllStringSubmatch(text, -1) {
				out = append(out, m[2])
			}
			return out
		}
		if a, b := words(theirs), words(inTheWorld); !slices.Equal(a, b) {
			t.Errorf("%s: the talk changed\n%q\n%q", sc.name, a, b)
		} else {
			spoken += len(a)
		}

		// What is left is the engine's own text.
		prose := quotedWords.ReplaceAllString(saidLine.ReplaceAllString(ownNotes.ReplaceAllString(theirs, ""), "$1"), "")
		for id, a := range snap.Actors {
			if id == me || a == nil || a.FromElsewhere() || a.Kind == sim.KindDecorative || !strings.Contains(a.DisplayName, " ") {
				continue
			}
			for at := strings.Index(prose, a.DisplayName); at >= 0; {
				rest := prose[at+len(a.DisplayName):]
				if !strings.HasPrefix(rest, here) {
					t.Errorf("%s: he reads the bare name %q in %q", sc.name, a.DisplayName, prose[max(0, at-40):min(len(prose), at+60)])
					break
				}
				next := strings.Index(rest, a.DisplayName)
				if next < 0 {
					break
				}
				at += len(a.DisplayName) + next
			}
		}
	}
	if renamed < 100 || spoken < 20 {
		t.Errorf("%d prompts with a name in them and %d lines of talk: this shows too little", renamed, spoken)
	}
	t.Logf("%d prompts with another name, %d lines of talk", renamed, spoken)
}

// TestGoldensQuotedNamesForAGuest lists what stands between quote marks with a name of
// somebody who lives here in it. Such text is only translated when it is exactly one name,
// so anything else must be the words of a person and not a hint of the engine.
func TestGoldensQuotedNamesForAGuest(t *testing.T) {
	hints := 0
	for _, sc := range perceptionScenarios {
		snap, me, warrants := sc.build()
		if snap == nil || snap.Actors[me] == nil || snap.Actors[me].FromElsewhere() || snap.Actors[me].DisplayName == "" {
			continue
		}
		asGuest(snap, me, andoverID, "Andover")
		prompt := combinedPrompt(Render(Build(snap, me, warrants, sc.opts...), DefaultRenderConfig()))
		for _, at := range quotedWords.FindAllStringIndex(prompt, -1) {
			quoted, before := strings.Trim(prompt[at[0]:at[1]], `"`), prompt[max(0, at[0]-12):at[0]]
			hint := strings.HasSuffix(before, "seller ") || strings.HasSuffix(before, "target_buyer ") || strings.HasSuffix(before, "[") || strings.HasSuffix(before, "recipient ")
			for id, a := range snap.Actors {
				if id == me || a == nil || a.FromElsewhere() || a.Kind == sim.KindDecorative || !strings.HasPrefix(quoted, a.DisplayName) || !hint {
					continue
				}
				hints++
				if quoted != a.DisplayName+" of "+sim.VillageNameOr(snap.VillageName) {
					t.Errorf("%s: the hint %s%q for a tool has not the name that he must say", sc.name, before, quoted)
				}
			}
		}
	}
	if hints < 10 {
		t.Errorf("%d hints with a name: this shows nothing", hints)
	}
	t.Logf("%d hints", hints)
}

// TestNamesSeenBy_WhatEachReads is the first part of table 2 on the ticket.
func TestNamesSeenBy_WhatEachReads(t *testing.T) {
	snap, _, _ := twoJohns("john")
	addSightActor(snap, "john-ipswich", "John Ellis")
	asGuest(snap, "john-ipswich", ipswichID, "Ipswich")
	addSightActor(snap, "carter", "Daniel Holcomb the carter")
	snap.Actors["carter"].VisitorState = &sim.VisitorState{Archetype: "carter"}
	addSightActor(snap, "wendy", "Wendy")
	snap.Actors["wendy"].Kind = sim.KindPC
	snap.Away = []sim.AwayPerson{
		{ID: "eliz", DisplayName: "Elizabeth Ellis", Status: sim.AwayTraveling},
		{ID: "cane", DisplayName: "Josiah Cane of Topsfield", Status: sim.AwayLeft, Guest: snap.Actors["john-topsfield"].Guest},
	}
	who := []string{"John Ellis", "John Ellis of Topsfield", "John Ellis of Ipswich", "Josiah Thorne of Topsfield", "Daniel Holcomb the carter", "Wendy", "Elizabeth Ellis", "Josiah Cane of Topsfield"}
	topsfield := []string{"John Ellis of Beverly", "John Ellis", "John Ellis of Ipswich", "Josiah Thorne", "Daniel Holcomb the carter", "Wendy of Beverly", "Elizabeth Ellis of Beverly", "Josiah Cane"}
	ipswich := []string{"John Ellis of Beverly", "John Ellis of Topsfield", "John Ellis", "Josiah Thorne of Topsfield", "Daniel Holcomb the carter", "Wendy of Beverly", "Elizabeth Ellis of Beverly", "Josiah Cane of Topsfield"}
	for reader, want := range map[sim.ActorID][]string{
		"john": who, "wendy": who, "carter": who, // the same names as in the world
		"josiah-topsfield": topsfield, "john-topsfield": topsfield, "john-ipswich": ipswich,
	} {
		names := sim.NamesSeenBy(snap, reader)
		for i, name := range who {
			if got := names.Seen(name); got != want[i] {
				t.Errorf("%s reads %q for %q, want %q", reader, got, name, want[i])
			}
			if got := names.SeenText("Here is " + name + ", and " + name + "'s dog."); got != "Here is "+want[i]+", and "+want[i]+"'s dog." {
				t.Errorf("%s reads %q", reader, got)
			}
			if got := names.SaidText("Where is " + want[i] + "?"); got != "Where is "+name+"?" {
				t.Errorf("%s says %q and it is taken for %q", reader, want[i], got)
			}
		}
	}
	if sim.NamesSeenBy(snap, "john") != nil || sim.NamesSeenBy(nil, "x") != nil || sim.NamesSeenBy(snap, "nobody") != nil {
		t.Error("somebody who is no guest has names of his own")
	}
}

func TestSeenText_WhatStays(t *testing.T) {
	snap, me, _ := twoJohns("josiah-topsfield")
	snap.Structures["house"] = &sim.Structure{ID: "house", DisplayName: "John Ellis House"}
	addSightActor(snap, "ellison", "John Ellison")
	names := sim.NamesSeenBy(snap, me)
	for text, want := range map[string]string{
		`John Ellis said: "I am John Ellis."`:                       `John Ellis of Beverly said: "I am John Ellis."`,
		`John Ellis said: "John Ellis"`:                             `John Ellis of Beverly said: "John Ellis"`,
		`call pay_with_item with seller "John Ellis", item "bread"`: `call pay_with_item with seller "John Ellis of Beverly", item "bread"`,
		`consumers ["John Ellis", "John Ellis of Topsfield"]`:       `consumers ["John Ellis of Beverly", "John Ellis"]`,
		`You said: "He is \"John Ellis\" to me." John Ellis nods`:   `You said: "He is \"John Ellis\" to me." John Ellis of Beverly nods`,
		`A board of 5" for John Ellis`:                              `A board of 5" for John Ellis of Beverly`,
		"one \" mark\nJohn Ellis \" here":                           "one \" mark\nJohn Ellis of Beverly \" here",
		`John Ellison is not John Ellis.`:                           `John Ellison of Beverly is not John Ellis of Beverly.`,
		`the John Ellis House, by John Ellis`:                       `the John Ellis House, by John Ellis of Beverly`,
		`John Ellis of Boston, whom nobody has met`:                 `John Ellis of Boston, whom nobody has met`,
		`Hannah Boggs of Topsfield is not here.`:                    `Hannah Boggs is not here.`,
		`Hannah Boggs of the Mill`:                                  `Hannah Boggs of Beverly of the Mill`,
		`no one named "Peter Quill of Topsfield"`:                   `no one named "Peter Quill"`,
		`She says: "I long for the shores of Topsfield"`:            `She says: "I long for the shores of Topsfield"`,
		`a sign: "news of Topsfield"`:                               `a sign: "news of Topsfield"`,
		"":                                                          "",
	} {
		if got := names.SeenText(text); got != want {
			t.Errorf("%q\n reads %q\n want  %q", text, got, want)
		}
	}
	if got, want := names.SaidText("john ellis of ipswich, John Ellis of the Inn, John Elli\u017f"), "john ellis of ipswich, John Ellis of Topsfield of the Inn, John Elli\u017f"; got != want {
		t.Errorf("he says %q, want %q", got, want)
	}
	const words = "Ask John Ellis, or John Ellis of Topsfield."
	if got := names.SeenText("- " + names.Keep(words) + " John Ellis"); got != "- "+words+" John Ellis of Beverly" {
		t.Errorf("words that are kept read %q", got)
	}
	var nobody *sim.ReaderNames
	if nobody.SeenText(words) != words || nobody.Keep(words) != words || nobody.SaidText(words) != words || nobody.Seen(words) != words {
		t.Error("the names change for somebody who is no guest")
	}
}

// TestGuest_NamedInSpeech: the name of a guest does not take a neighbor's place, and his
// village is no name of his.
func TestGuest_NamedInSpeech(t *testing.T) {
	for _, c := range []struct {
		text   string
		change func(*sim.Snapshot)
		want   []string
	}{
		{"Where is John Ellis?", nil, []string{"John Ellis"}},
		{"Where is John Ellis of Topsfield?", nil, []string{"John Ellis of Topsfield"}},
		{"Is there news from Topsfield?", nil, nil},
		{"Is there news from Topsfield?", func(s *sim.Snapshot) { delete(s.Actors, "josiah-topsfield") }, nil}, // one of there
		{"Where is John?", nil, nil},                                                                           // two of them
		{"Where is Josiah Thorne?", nil, []string{"Josiah Thorne of Topsfield"}},
		{"Where is Josiah?", nil, []string{"Josiah Thorne of Topsfield"}},
		{"Where is Josiah Thorne?", func(s *sim.Snapshot) { addSightActor(s, "josiah", "Josiah Thorne") }, []string{"Josiah Thorne"}},
	} {
		snap, _, _ := twoJohns("john")
		if c.change != nil {
			c.change(snap)
		}
		var got []string
		for _, n := range namedActors(snap, []string{c.text}) {
			got = append(got, n.name)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q names %v, want %v", c.text, got, c.want)
		}
	}
}

// TestGuest_WordsThatAreOneName: somebody says nothing but a name. The one who said it is
// named as the guest knows him, and what he said stays.
func TestGuest_WordsThatAreOneName(t *testing.T) {
	snap, me, _ := twoJohns("josiah-topsfield")
	for i, said := range []string{"John Ellis", "John Ellis of Topsfield"} {
		snap.Huddles[sightHuddle].RecentUtterances[i].Text = said
	}
	got := Render(Build(snap, me, nil), DefaultRenderConfig()).EphemeralText
	for _, line := range []string{"- John Ellis of Beverly said (40s ago): John Ellis\n", "- John Ellis said (20s ago): John Ellis of Topsfield\n"} {
		if !strings.Contains(got, line) {
			t.Errorf("no line %q in\n%s", line, got)
		}
	}
}

// TestGuest_NearbyPeople: his files are at home, under the names that he knows.
func TestGuest_NearbyPeople(t *testing.T) {
	snap, me, _ := twoJohns("josiah-topsfield")
	snap.Actors[me].Kind = sim.KindNPCStateful
	if got := Build(snap, me, nil).NearbyPeople; !slices.Equal(got, []string{"John Ellis of Beverly", "John Ellis"}) {
		t.Errorf("the files of %v are asked for", got)
	}
	// And a neighbor here has one file for each of the two.
	snap, me, _ = twoJohns("john")
	snap.Actors[me].Kind = sim.KindNPCStateful
	if got := Build(snap, me, nil).NearbyPeople; !slices.Equal(got, []string{"John Ellis of Topsfield", "Josiah Thorne of Topsfield"}) {
		t.Errorf("for our own John the files of %v are asked for", got)
	}
}
