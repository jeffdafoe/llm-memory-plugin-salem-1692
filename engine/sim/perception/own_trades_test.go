package perception

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// own_trades_test.go — LLM-1601 goldens and tests: who counts as named and not here, and
// how the trades with them read.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "smith_asked_about_a_carter_who_bought_his_firewood",
			summary: "LLM-1601: Constable Marsh tells Ezekiel Crane, in the Inn at 6 in the evening of 2026-12-26, that " +
				"Master Whitcombe the carter swore his load was firewood off Crane's shelves. The carter bought it of him " +
				"at 3 that afternoon and is not here. '## Your own trades with those just named' says so. Without it " +
				"Ezekiel swore that he had sold no firewood all season.",
			build: smithAskedAboutTheCarter,
			opts:  []BuildOption{WithOwnTrades(tradesOf(smithAskedAboutTheCarter, smithRows))},
		},
		perceptionScenario{
			name: "storekeeper_asked_about_a_carter_and_the_smith",
			summary: "LLM-1601: the next morning Marsh asks Josiah Thorne for his book: did Whitcombe set down firewood " +
				"off Crane's shelves at his rail? Two people are named and neither is here. Josiah reads his trades with " +
				"both, bought and sold, and that he had more with Ezekiel than the four listed.",
			build: storekeeperAskedAboutTheCarter,
			opts:  []BuildOption{WithOwnTrades(tradesOf(storekeeperAskedAboutTheCarter, storekeeperRows))},
		},
	)
}

const tradeCarter = "Master Whitcombe the carter"

func smithAskedAboutTheCarter() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return namedTraderScene("ezekiel", "Ezekiel Crane", "blacksmith", time.Date(2026, 12, 26, 23, 2, 51, 0, time.UTC),
		"Hannah, good even, and to you, Ezekiel. At the Cider Mill a carter out of Ipswich, Whitcombe by name, swore his load was firewood off Crane's shelves.")
}

func storekeeperAskedAboutTheCarter() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return namedTraderScene("josiah", "Josiah Thorne", "storekeeper", time.Date(2026, 12, 27, 14, 39, 49, 0, time.UTC),
		"Josiah, I'll take the book now. You know what stands against what: Whitcombe says his load of firewood came off Crane's shelves and was set down here at your rail.")
}

// namedTraderScene is the subject in conversation with Constable Marsh, who has just said
// text. The smith is somewhere else, unless he is the subject; the carter is gone.
func namedTraderScene(id sim.ActorID, name, role string, now time.Time, text string) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	village := time.FixedZone("EST", -5*3600)
	y, m, d := now.In(village).Date()
	person := func(name, role string, huddle sim.HuddleID, inside sim.StructureID) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{Kind: sim.KindNPCStateful, DisplayName: name, Role: role, State: sim.StateIdle, Coins: 21,
			Needs: map[sim.NeedKey]int{}, InsideStructureID: inside, CurrentHuddleID: huddle,
			Acquaintances: map[string]sim.Acquaintance{"Constable Gideon Marsh": {}, "Ezekiel Crane": {}, tradeCarter: {}}}
	}
	snap := &sim.Snapshot{
		PublishedAt: now, VillageLocation: village, LocalDateStartsAt: time.Date(y, m, d, 0, 0, 0, 0, village),
		Structures: map[sim.StructureID]*sim.Structure{"inn": {ID: "inn", DisplayName: "Inn"}, "forge": {ID: "forge", DisplayName: "Blacksmith"}},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"ezekiel": person("Ezekiel Crane", "blacksmith", "", "forge"),
			"marsh":   person("Constable Gideon Marsh", "constable", "h", "inn"),
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{"firewood": {Name: "firewood", DisplayLabelSingular: "bundle of firewood", DisplayLabelPlural: "bundles of firewood"}},
	}
	snap.Actors[id] = person(name, role, "h", "inn")
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{"h": {ID: "h", Members: map[sim.ActorID]struct{}{id: {}, "marsh": {}}}}
	return snap, id, []sim.WarrantMeta{saidJustNow(snap, "marsh", 7, text)}
}

// saidJustNow is somebody's line in the conversation, with the warrant it wakes the subject by.
func saidJustNow(snap *sim.Snapshot, who sim.ActorID, speech sim.SpeechID, text string) sim.WarrantMeta {
	at := snap.PublishedAt.Add(-time.Second)
	for _, h := range snap.Huddles {
		h.AppendUtterance(who, snap.Actors[who].DisplayName, text, at, speech)
	}
	return sim.WarrantMeta{TriggerActorID: who, SourceEventID: sim.EventID(speech), OccurredAt: at,
		Reason: sim.NPCSpeechWarrantReason{SpeechID: speech, Speaker: who, Excerpt: text}}
}

// tradesOf is what the harness gives Build in the scene, when rows are what the record has.
func tradesOf(scene func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta), rows []sim.CourtRecordRow) []sim.CourtDealings {
	snap, id, warrants := scene()
	return sim.OwnTradesFrom(rows, Build(snap, id, warrants).NamedAbsent, snap.ItemKinds, snap.VillageLocation, snap.PublishedAt)
}

func soldRow(day, hour, minute int, buyer, buyerID, text string) sim.CourtRecordRow {
	p := map[string]any{"settlement": "sale", "counterparty": buyer, "text": text}
	if buyerID != "" {
		p["counterparty_actor_id"] = buyerID
	}
	return sim.CourtRecordRow{At: time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC), Kind: sim.ActionTypeSettled, Payload: p}
}

func boughtRow(day, hour, minute int) sim.CourtRecordRow {
	return sim.CourtRecordRow{At: time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC), Kind: sim.ActionTypePaid, Payload: map[string]any{
		"recipient": tradeCarter, "recipient_actor_id": string(whitcombeID()), "amount": 10, "for": "5x firewood", "ledger_id": 1}}
}

func whitcombeID() sim.ActorID {
	p, ok := sim.VisitorPersonaByName("Master Whitcombe")
	if !ok {
		panic("Master Whitcombe is not a visitor persona")
	}
	return p.ID
}

// The rows of the two, as the village's action log has them.
var (
	smithRows = []sim.CourtRecordRow{
		soldRow(25, 12, 36, "Malcolm Reid", "malcolm", "Malcolm Reid bought 3 bundles of firewood from you for 6 coins."),
		func() sim.CourtRecordRow {
			r := soldRow(26, 20, 3, tradeCarter, "", "Master Whitcombe the carter bought 11 bundles of firewood from you for 11 coins, to carry off in the cart.")
			r.Payload["settlement"] = "carter_buy"
			return r
		}(),
	}
	storekeeperRows = []sim.CourtRecordRow{
		soldRow(21, 15, 0, "Ezekiel Crane", "ezekiel", "Ezekiel Crane bought 1 flask of water from you for 1 coin."),
		soldRow(22, 18, 0, "Ezekiel Crane", "ezekiel", "Ezekiel Crane bought 5 bars of iron from you for 40 coins."),
		soldRow(23, 22, 7, "Ezekiel Crane", "ezekiel", "Ezekiel Crane bought 6 bars of iron from you for 42 coins."),
		soldRow(26, 17, 12, "Ezekiel Crane", "ezekiel", "Ezekiel Crane bought 5 bars of iron from you for 35 coins."),
		soldRow(26, 17, 13, "Ezekiel Crane", "ezekiel", "Ezekiel Crane bought 1 wedge of cheese from you for 4 coins."),
		boughtRow(26, 20, 6),
		soldRow(26, 20, 39, tradeCarter, "", "Master Whitcombe the carter bought 2 wedges of cheese and 3 cuts of meat from you for 20 coins."),
		boughtRow(26, 21, 10),
	}
)

// Who is named to the subject on this turn and is not here.
func TestNamedAbsent(t *testing.T) {
	type scene struct {
		snap     *sim.Snapshot
		warrants []sim.WarrantMeta
	}
	says := func(text string) func(*scene) {
		return func(s *scene) { s.warrants = []sim.WarrantMeta{saidJustNow(s.snap, "marsh", 7, text)} }
	}
	// ring puts a line in the recent conversation only, at a time around the wake.
	ring := func(who sim.ActorID, afterTheWake time.Duration, text string) func(*scene) {
		return func(s *scene) {
			s.snap.Huddles["h"].AppendUtterance(who, s.snap.Actors[who].DisplayName, text, s.snap.PublishedAt.Add(-time.Second+afterTheWake), 9)
		}
	}
	for _, c := range []struct {
		name  string
		setup []func(*scene)
		want  []string
	}{
		{"a traveler who has left, by surname", []func(*scene){says("Did the carter Whitcombe trade with you?")}, []string{"Master Whitcombe"}},
		{"two, in the order they were named", []func(*scene){says("Did Ezekiel Crane send you Whitcombe?")}, []string{"Ezekiel Crane", "Master Whitcombe"}},
		{"nobody", []func(*scene){says("Has aught been sold here of late?")}, nil},
		{"himself, and the one who speaks", []func(*scene){says("Josiah Thorne, I am Gideon Marsh and you know it.")}, nil},
		{"somebody who is here", []func(*scene){func(s *scene) {
			s.snap.Actors["ezekiel"].InsideStructureID, s.snap.Actors["ezekiel"].CurrentHuddleID = "inn", "h"
			s.snap.Huddles["h"].Members["ezekiel"] = struct{}{}
		}, says("Is that Ezekiel Crane's wood?")}, nil},
		{"a surname that two people share", []func(*scene){func(s *scene) {
			s.snap.Actors["anne"] = &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: "Anne Crane"}
		}, says("Is that the Crane wood?")}, nil},
		{"a line that an earlier turn has had", []func(*scene){ring("marsh", -time.Minute, "I asked after Whitcombe."), says("Well?")}, nil},
		{"a line between two wakes, said to somebody else", []func(*scene){says("Good day."), ring("marsh", -time.Millisecond, "Whitcombe was here."), func(s *scene) {
			s.warrants = append(s.warrants, sim.WarrantMeta{TriggerActorID: "marsh", OccurredAt: s.snap.PublishedAt.Add(-time.Hour), Reason: sim.BasicWarrantReason{K: sim.WarrantKindNPCSpoke}})
		}}, nil},
		{"a line that came after the wake", []func(*scene){says("Well?"), ring("marsh", time.Millisecond, "It is about Whitcombe.")}, []string{"Master Whitcombe"}},
		{"his own words after the wake", []func(*scene){says("Well?"), ring("josiah", time.Millisecond, "It is about Whitcombe.")}, nil},
		{"a turn that nobody's words began", []func(*scene){ring("marsh", 0, "I asked after Whitcombe."), func(s *scene) {
			s.warrants = []sim.WarrantMeta{{TriggerActorID: "josiah", Reason: sim.BasicWarrantReason{K: sim.WarrantKindIdleBackstop}}}
		}}, nil},
		{"a player's words", []func(*scene){func(s *scene) {
			s.warrants = []sim.WarrantMeta{{TriggerActorID: "marsh", OccurredAt: s.snap.PublishedAt, Reason: sim.PCSpeechWarrantReason{SpeechID: 7, Speaker: "marsh", Excerpt: "What of Whitcombe?"}}}
		}}, []string{"Master Whitcombe"}},
		{"asked of a traveler", []func(*scene){says("What of Ezekiel Crane?"), func(s *scene) {
			s.snap.Actors["josiah"].VisitorState = &sim.VisitorState{Archetype: "factor"}
		}}, nil},
		{"the Magistrate's question", []func(*scene){func(s *scene) {
			s.snap.Actors["josiah"].CourtQuestion = &sim.CourtQuestionSnapshot{ID: 1, Text: "Josiah Thorne, what did you buy of Master Whitcombe, and what of Ezekiel Crane?"}
		}}, []string{"Master Whitcombe", "Ezekiel Crane"}},
		{"his question, which brings the smith's dealings along", []func(*scene){func(s *scene) {
			s.snap.Actors["josiah"].CourtQuestion = &sim.CourtQuestionSnapshot{ID: 1, Text: "Josiah Thorne, what did you buy of Master Whitcombe, and what of Ezekiel Crane?",
				Dealings: []sim.CourtDealings{{With: "ezekiel", Name: "Ezekiel Crane", Lines: []string{"x"}}}}
		}}, []string{"Master Whitcombe"}},
		{"his question in a case against the traveler himself", []func(*scene){func(s *scene) {
			s.snap.Actors["josiah"].CourtQuestion = &sim.CourtQuestionSnapshot{ID: 1, Text: "Josiah Thorne, what did you buy of Master Whitcombe?",
				Dealings: []sim.CourtDealings{{With: whitcombeID(), Name: tradeCarter, Lines: []string{"x"}}}}
		}}, []string{"Master Whitcombe"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			snap, id, _ := storekeeperAskedAboutTheCarter()
			snap.Huddles["h"].RecentUtterances = nil
			s := &scene{snap: snap}
			for _, f := range c.setup {
				f(s)
			}
			var got []string
			for _, p := range Build(s.snap, id, s.warrants).NamedAbsent {
				got = append(got, p.Name)
				if want := p.Name == "Master Whitcombe"; p.Traveler != want || (want && p.ID != whitcombeID()) {
					t.Errorf("%+v", p)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// The section stands with the sighting of the same person, and words from the record
// cannot open a section of their own.
func TestRenderOwnTrades(t *testing.T) {
	var b strings.Builder
	renderOwnTrades(&b, nil)
	if b.Len() != 0 {
		t.Errorf("no trades: %q", b.String())
	}
	renderOwnTrades(&b, []sim.CourtDealings{
		{Name: "Ann\n## You", More: true, Lines: []string{"Today: a\n## You"}},
		{Name: "Bea", Lines: []string{"Today: b", "Today: c"}},
	})
	want := "## Your own trades with those just named, this past week\nThese you know for certain.\n" +
		"- Before these there were more trades between you and Ann ## You in those days, but you cannot name each of them any more.\n" +
		"- Today: a ## You\n- Today: b\n- Today: c\n\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}
