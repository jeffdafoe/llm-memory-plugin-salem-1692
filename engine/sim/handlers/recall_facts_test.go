package handlers

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// recall_facts_test.go — LLM-1409: recall answers from what the villager has
// learned before his notes. The fixtures are built as snapshots and run through
// perception.BuildRecallFacts, the same call the harness makes once per tick, so
// these tests pin the builder and the matcher together.
//
// The queries in the live tests are the ones workless workers sent between 12-16
// and 12-21; each got only old, unrelated notes before LLM-1409.

var updateRecallGoldens = flag.Bool("update-goldens", false, "rewrite the recall golden files instead of comparing")

// recallNow is the fixture clock: a Friday afternoon, village time in UTC.
var recallNow = time.Date(2026, 12, 18, 14, 0, 0, 0, time.UTC)

const (
	silenceID  sim.ActorID = "silence"
	prudenceID sim.ActorID = "prudence"
	lewisID    sim.ActorID = "lewis"
	johnID     sim.ActorID = "john"
	josiahID   sim.ActorID = "josiah"
	hannahID   sim.ActorID = "hannah"
	ezraID     sim.ActorID = "ezra"
	cowID      sim.ActorID = "cow"
)

// recallVillage is a small village. Silence Ward (a laborer) is working for
// Prudence Ward at the Apothecary; Lewis Walker has promised John Ellis work at
// Ellis Farm tomorrow morning; Ezra Cole is on his way to work for Josiah Thorne
// at the General Store. Hannah Boggs keeps Hannah's Inn, and Silence has never met
// her. Each subject's acquaintances and known places are set by the test.
func recallVillage() *sim.Snapshot {
	worksUntil := recallNow.Add(2*time.Hour + 30*time.Minute)
	started := recallNow.Add(-90 * time.Minute)
	accepted := recallNow.Add(-5 * time.Minute)
	acq := func(names ...string) map[string]sim.Acquaintance {
		m := map[string]sim.Acquaintance{}
		for _, n := range names {
			m[n] = sim.Acquaintance{FirstInteractedAt: recallNow.Add(-72 * time.Hour)}
		}
		return m
	}
	return &sim.Snapshot{
		PublishedAt:     recallNow,
		VillageLocation: time.UTC,
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"bread":  {Name: "bread", DisplayLabel: "Bread", DisplayLabelSingular: "loaf of bread", DisplayLabelPlural: "loaves of bread"},
			"tonic":  {Name: "tonic", DisplayLabel: "Tonic", DisplayLabelSingular: "bottle of tonic", DisplayLabelPlural: "bottles of tonic"},
			"cheese": {Name: "cheese", DisplayLabel: "Cheese", DisplayLabelSingular: "wheel of cheese", DisplayLabelPlural: "wheels of cheese"},
		},
		Structures: map[sim.StructureID]*sim.Structure{
			"apothecary": {ID: "apothecary", DisplayName: "Apothecary"},
			"ward-house": {ID: "ward-house", DisplayName: "Ward House"},
			"ellis-farm": {ID: "ellis-farm", DisplayName: "Ellis Farm"},
			"store":      {ID: "store", DisplayName: "General Store"},
			"inn":        {ID: "inn", DisplayName: "Hannah's Inn"},
			"mill":       {ID: "mill", DisplayName: "Mill"},
			"cottage":    {ID: "cottage", DisplayName: "Laborers' Cottage"},
		},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			silenceID: {
				DisplayName: "Silence Ward", Kind: sim.KindNPCShared, Role: "laborer",
				HomeStructureID: "cottage",
				Acquaintances:   acq("Prudence Ward", "John Ellis", "Josiah Thorne", "John Proctor"),
				KnownPlaces: map[sim.PlaceRef]*sim.KnownPlace{
					"cottage": {Ref: "cottage", Kind: sim.PlaceKindStructure, Affordances: []string{"own_anchor:home"}},
					"inn":     {Ref: "inn", Kind: sim.PlaceKindStructure, Affordances: []string{"free_source:thirst", "vendor:bread"}},
					// A bush is a known OBJECT place; recall leaves objects out.
					"bush-1": {Ref: "bush-1", Kind: sim.PlaceKindObject, Affordances: []string{"gather:raspberries"}},
				},
			},
			prudenceID: {
				DisplayName: "Prudence Ward", Kind: sim.KindNPCStateful, Role: "apothecary",
				WorkStructureID: "apothecary", HomeStructureID: "ward-house",
				Acquaintances: acq("Silence Ward"),
				KnownPlaces: map[sim.PlaceRef]*sim.KnownPlace{
					"apothecary": {Ref: "apothecary", Kind: sim.PlaceKindStructure, Affordances: []string{"own_anchor:work"}},
				},
			},
			lewisID: {
				DisplayName: "Lewis Walker", Kind: sim.KindNPCShared, Role: "laborer",
				Acquaintances: acq("John Ellis"),
			},
			johnID: {
				DisplayName: "John Ellis", Kind: sim.KindNPCStateful, Role: "farmer",
				WorkStructureID: "ellis-farm", HomeStructureID: "ellis-farm",
				Acquaintances: acq("Lewis Walker", "Silence Ward"),
			},
			"proctor": {
				DisplayName: "John Proctor", Kind: sim.KindNPCShared, Role: "miller",
				WorkStructureID: "mill",
			},
			ezraID: {
				DisplayName: "Ezra Cole", Kind: sim.KindNPCShared, Role: "laborer",
				Acquaintances: acq("Josiah Thorne"),
			},
			josiahID: {
				DisplayName: "Josiah Thorne", Kind: sim.KindNPCStateful, Role: "shopkeeper",
				WorkStructureID: "store",
				Acquaintances:   acq("Ezra Cole", "Silence Ward"),
			},
			hannahID: {
				DisplayName: "Hannah Boggs", Kind: sim.KindNPCStateful, Role: "innkeeper",
				WorkStructureID: "inn",
			},
			// A decorative actor is no villager: naming it adds nothing.
			cowID: {DisplayName: "Bessie", Kind: sim.KindDecorative},
		},
		LaborLedger: map[sim.LaborID]*sim.LaborOffer{
			7: {
				ID: 7, WorkerID: silenceID, EmployerID: prudenceID, InitiatedBy: silenceID,
				Reward: 6, RewardItems: []sim.ItemKindQty{{Kind: "tonic", Qty: 1}},
				DurationMin: 240, State: sim.LaborStateWorking,
				AcceptedAt: &started, WorkStartedAt: &started, WorkingUntil: &worksUntil,
			},
			8: {
				ID: 8, WorkerID: lewisID, EmployerID: johnID, InitiatedBy: johnID,
				Reward: 8, DurationMin: 300, State: sim.LaborStateBooked,
				StartsAt: time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC),
			},
			9: {
				ID: 9, WorkerID: ezraID, EmployerID: josiahID, InitiatedBy: ezraID,
				Reward: 5, RewardItems: []sim.ItemKindQty{{Kind: "cheese", Qty: 1}},
				DurationMin: 240, State: sim.LaborStateEnRoute,
				AcceptedAt: &accepted, EnRouteDeadline: accepted.Add(30 * time.Minute),
			},
			// A finished job is not a live dealing.
			3: {
				ID: 3, WorkerID: silenceID, EmployerID: josiahID, Reward: 4, DurationMin: 240,
				State: sim.LaborStateCompleted,
			},
		},
	}
}

// recallIn is the handler input the harness would build for subject this tick.
func recallIn(snap *sim.Snapshot, subject sim.ActorID, query string) HandlerInput {
	return HandlerInput{
		ActorID:            subject,
		LLMMemoryAgent:     "salem-vendor",
		MemorySlugPrefix:   string(subject) + "/",
		MemoryHasPartition: true,
		Args:               RecallArgs{Query: query},
		RecallFacts:        perception.BuildRecallFacts(snap, subject),
	}
}

// staleHits stands in for what the live queries got: an old, unrelated note.
var staleHits = []llm.MemoryHit{{
	Heading:   "## Mending a shirt",
	ChunkText: "## Mending a shirt\nI mended Goody Ellis' shirt for two coins.",
	CreatedAt: recallNow.Add(-60 * 24 * time.Hour),
}}

func recallOut(t *testing.T, snap *sim.Snapshot, subject sim.ActorID, query string, hits []llm.MemoryHit) string {
	t.Helper()
	out, err := runRecall(t, &fakeSearcher{hits: hits}, recallIn(snap, subject, query))
	if err != nil {
		t.Fatalf("recall: %v", err)
	}
	return out
}

func wantLines(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("recall result lacks %q\n--- got ---\n%s", w, out)
		}
	}
}

func lacksLines(t *testing.T, out string, absent ...string) {
	t.Helper()
	for _, a := range absent {
		if strings.Contains(out, a) {
			t.Errorf("recall result has %q, which it must not\n--- got ---\n%s", a, out)
		}
	}
}

// Live query 1: Silence asks what job Prudence set her to. She gets the job, its
// place and its pay, then her notes.
func TestRecallKnows_OwnJobFromEmployerAndPlace(t *testing.T) {
	out := recallOut(t, recallVillage(), silenceID, "What job did Prudence Ward set me to at the apothecary?", staleHits)
	if !strings.HasPrefix(out, "You know:\n") {
		t.Fatalf("result does not open with the facts\n%s", out)
	}
	wantLines(t, out,
		"You are working for Prudence Ward at the Apothecary: about 4 hours of work for 1 bottle of tonic and 6 coins. About 2 hours 30 minutes of it remain.",
		"Prudence Ward is an apothecary and works at the Apothecary.",
		"\n\nYou remember:\n",
	)
	// Her home is not among Silence's known places: not given.
	lacksLines(t, out, "Ward House", "They live")
	if strings.Index(out, "You know:") > strings.Index(out, "You remember:") {
		t.Errorf("facts must come before notes\n%s", out)
	}
}

// Live query 2: a worker promised to Ellis Farm asks the way there. The place name
// alone calls up the promise, which names the farm verbatim for move_to.
func TestRecallKnows_PlaceNameCallsUpTheJobThere(t *testing.T) {
	out := recallOut(t, recallVillage(), lewisID, "Ellis Farm location directions", nil)
	want := "You know:\nYou have promised to work for John Ellis at the Ellis Farm: about 5 hours of work for 8 coins. It begins tomorrow at 9 in the morning."
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}

// Live query 3: a worker on his way to the store asks about his job and its place.
func TestRecallKnows_EnRouteJobAndEmployer(t *testing.T) {
	out := recallOut(t, recallVillage(), ezraID, "Josiah Thorne job workplace waiting to start work", nil)
	wantLines(t, out,
		"You have agreed to work for Josiah Thorne at the General Store: about 4 hours of work for 1 wheel of cheese and 5 coins. You are expected there now, and the work begins once you are both there.",
		"Josiah Thorne is a shopkeeper and works at the General Store.",
	)
}

// The employer's side reads the same job.
func TestRecallKnows_EmployerSideOfAJob(t *testing.T) {
	out := recallOut(t, recallVillage(), prudenceID, "who did I hire", nil)
	wantLines(t, out, "Silence Ward is working for you at the Apothecary: about 4 hours, for 1 bottle of tonic and 6 coins when it's done. About 2 hours 30 minutes of it remain.")
}

// A named villager he has never met: the "someone may tell you" line, and nothing
// about her trade or her inn.
func TestRecallKnows_StrangerSomeoneMayTellYou(t *testing.T) {
	out := recallOut(t, recallVillage(), silenceID, "Hannah Boggs", nil)
	want := "You know:\nYou don't know where Hannah Boggs works; someone may tell you."
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}

// A place that exists but is not among his known places adds nothing: the result
// is today's, byte for byte.
func TestRecallKnows_UnknownPlaceAddsNothing(t *testing.T) {
	snap := recallVillage()
	out := recallOut(t, snap, silenceID, "Where is the Mill?", staleHits)
	if want := formatRecallHits("", staleHits, time.Now()); out != want {
		t.Errorf("unknown place changed the result\n--- got ---\n%s\n--- want ---\n%s", out, want)
	}
}

// A home is given only when it is among his known places.
func TestRecallKnows_HomeOnlyWhenKnown(t *testing.T) {
	snap := recallVillage()
	out := recallOut(t, snap, silenceID, "Prudence Ward", nil)
	lacksLines(t, out, "Ward House", "They live")

	snap.Actors[silenceID].KnownPlaces["ward-house"] = &sim.KnownPlace{Ref: "ward-house", Kind: sim.PlaceKindStructure, Affordances: []string{"vendor:tonic"}}
	out = recallOut(t, snap, silenceID, "Prudence Ward", nil)
	wantLines(t, out, "Prudence Ward is an apothecary and works at the Apothecary. They live at the Ward House.")
}

// A home that is also the workplace reads as one place.
func TestRecallKnows_HomeIsTheWorkplace(t *testing.T) {
	snap := recallVillage()
	snap.Actors[silenceID].KnownPlaces["ellis-farm"] = &sim.KnownPlace{Ref: "ellis-farm", Kind: sim.PlaceKindStructure, Affordances: []string{"vendor:cheese"}}
	out := recallOut(t, snap, silenceID, "John Ellis", nil)
	wantLines(t, out, "John Ellis is a farmer and works at the Ellis Farm. They live there too.")
}

// A query that names nothing he knows and has no job word: today's result, byte
// for byte, whether the notes hit or not.
func TestRecallKnows_NoMatchIsUnchanged(t *testing.T) {
	snap := recallVillage()
	for _, hits := range [][]llm.MemoryHit{staleHits, nil} {
		out := recallOut(t, snap, silenceID, "the smell of rain on the common", hits)
		if want := formatRecallHits("", hits, time.Now()); out != want {
			t.Errorf("no-match result changed\n--- got ---\n%s\n--- want ---\n%s", out, want)
		}
	}
	if out := recallOut(t, snap, silenceID, "the smell of rain", nil); out != recallNoMemoryText {
		t.Errorf("no facts and no notes: got %q, want %q", out, recallNoMemoryText)
	}
}

// A known place: whose it is and what he has used it for, matched through a
// possessive name with or without the article.
func TestRecallKnows_KnownPlace(t *testing.T) {
	snap := recallVillage()
	for _, q := range []string{"Hannah's Inn", "where is hannah's inn", "Hannah’s Inn food"} {
		out := recallOut(t, snap, silenceID, q, nil)
		// Silence has not met Hannah, so the inn is not named as hers.
		want := "You know:\nYou have been to Hannah's Inn. You have bought loaves of bread there. You have drunk there."
		if out != want {
			t.Errorf("query %q: got\n%s\nwant\n%s", q, out, want)
		}
	}
	// Once they have met, the inn is where Hannah works, and her trade comes with her.
	snap.Actors[silenceID].Acquaintances["Hannah Boggs"] = sim.Acquaintance{}
	// The "Hannah" in the place name does not also call up Hannah as a person.
	out := recallOut(t, snap, silenceID, "Hannah's Inn", nil)
	if want := "You know:\nHannah's Inn is where Hannah Boggs works. You have bought loaves of bread there. You have drunk there."; out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	// Her own home reads as hers.
	out = recallOut(t, snap, silenceID, "the Laborers' Cottage", nil)
	wantLines(t, out, "Laborers' Cottage is your home.")
}

// LLM-1411: bundles bought before LLM-1316 left a "vendor:" affordance with no item
// behind on the seller's place, and recall listed it as a blank good ("You have
// bought , tankards of ale").
func TestRecallKnows_VendorWithoutItemIsNotAGood(t *testing.T) {
	tests := []struct {
		name        string
		affordances []string
		want        string
	}{
		{"beside a real good", []string{"vendor:", "vendor:bread"},
			"You know:\nYou have been to Hannah's Inn. You have bought loaves of bread there."},
		{"only spaces", []string{"vendor: \t", "vendor:bread"},
			"You know:\nYou have been to Hannah's Inn. You have bought loaves of bread there."},
		{"alone", []string{"vendor:"},
			"You know:\nYou have been to Hannah's Inn."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			snap := recallVillage()
			snap.Actors[silenceID].KnownPlaces["inn"].Affordances = tc.affordances
			if out := recallOut(t, snap, silenceID, "Hannah's Inn", nil); out != tc.want {
				t.Errorf("got\n%s\nwant\n%s", out, tc.want)
			}
		})
	}
}

// A first name alone matches an acquaintance only when no other acquaintance has
// it. Silence knows two Johns, and one Prudence.
func TestRecallKnows_FirstNameOnlyWhenUnique(t *testing.T) {
	snap := recallVillage()
	out := recallOut(t, snap, silenceID, "is Prudence about", nil)
	wantLines(t, out, "Prudence Ward is an apothecary")
	out = recallOut(t, snap, silenceID, "what does John do", nil)
	lacksLines(t, out, "John Ellis is", "John Proctor is")
	// A full name still picks one John out.
	out = recallOut(t, snap, silenceID, "John Proctor", nil)
	wantLines(t, out, "John Proctor is a miller and works at the Mill.")
	// A stranger is never matched by first name: "Hannah" alone says nothing.
	if out := recallOut(t, snap, silenceID, "Hannah", nil); out != recallNoMemoryText {
		t.Errorf("first name of a stranger matched: %q", out)
	}
}

// Only live jobs are dealings: a completed one is gone, and a job word with no
// live job adds nothing.
func TestRecallKnows_OnlyLiveJobs(t *testing.T) {
	snap := recallVillage()
	delete(snap.LaborLedger, 7)
	if out := recallOut(t, snap, silenceID, "my job", nil); out != recallNoMemoryText {
		t.Errorf("a finished job was recalled: %q", out)
	}
}

// Decorative actors are not people; their names call up nothing.
func TestRecallKnows_DecorativeIsNotAVillager(t *testing.T) {
	if out := recallOut(t, recallVillage(), silenceID, "Bessie", nil); out != recallNoMemoryText {
		t.Errorf("decorative actor answered: %q", out)
	}
}

// A search failure leaves the engine facts standing, then the usual failure line.
func TestRecallKnows_SearchErrorKeepsFacts(t *testing.T) {
	snap := recallVillage()
	out, err := runRecall(t, &fakeSearcher{err: errors.New("boom")}, recallIn(snap, lewisID, "my work tomorrow"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "You know:\nYou have promised to work for John Ellis") || !strings.HasSuffix(out, "\n\n"+recallFailedText) {
		t.Errorf("got %q", out)
	}
}

// An actor with no memory partition never searches notes (the privacy guard: a
// pooled namespace would leak other NPCs' memories), but its own engine facts
// still answer (Jeff, 2026-12-21). With no fact matched it gets recallFailedText.
func TestRecallKnows_NoPartitionFactsOnly(t *testing.T) {
	snap := recallVillage()
	in := recallIn(snap, silenceID, "What job did Prudence Ward set me to?")
	in.MemoryHasPartition = false
	s := &fakeSearcher{hits: staleHits}
	out, err := runRecall(t, s, in)
	if err != nil {
		t.Fatal(err)
	}
	if s.calls != 0 {
		t.Errorf("searched %d times with no partition, want none", s.calls)
	}
	want := "You know:\n" +
		"You are working for Prudence Ward at the Apothecary: about 4 hours of work for 1 bottle of tonic and 6 coins. About 2 hours 30 minutes of it remain.\n" +
		"Prudence Ward is an apothecary and works at the Apothecary."
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}

	in = recallIn(snap, silenceID, "the smell of rain")
	in.MemoryHasPartition = false
	out, err = runRecall(t, s, in)
	if err != nil {
		t.Fatal(err)
	}
	if out != recallFailedText || s.calls != 0 {
		t.Errorf("no match, no partition: got %q with %d searches, want %q and none", out, s.calls, recallFailedText)
	}
}

// The facts say who is in one conversation with him: recall tells him from a namesake elsewhere.
func TestBuildRecallFacts_WhoIsWithHim(t *testing.T) {
	snap := recallVillage()
	with := func() (names []string) {
		for _, p := range perception.BuildRecallFacts(snap, silenceID).People {
			if p.WithHim {
				names = append(names, p.Name)
			}
		}
		return names
	}
	if got := with(); len(got) != 0 {
		t.Errorf("she is alone, with %q", got)
	}
	var other sim.ActorID
	for _, p := range perception.BuildRecallFacts(snap, silenceID).People[:1] {
		for id, a := range snap.Actors {
			if a.DisplayName == p.Name {
				other = id
			}
		}
	}
	snap.Actors[silenceID].CurrentHuddleID = "h"
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{"h": {ID: "h", Members: map[sim.ActorID]struct{}{silenceID: {}, other: {}}}}
	if got := with(); len(got) != 1 || got[0] != snap.Actors[other].DisplayName {
		t.Errorf("she speaks with %q, got %q", snap.Actors[other].DisplayName, got)
	}
}

// The builder is deterministic: two builds of the same snapshot are equal, so the
// golden below cannot churn on map order.
func TestBuildRecallFacts_Deterministic(t *testing.T) {
	a := perception.BuildRecallFacts(recallVillage(), silenceID)
	b := perception.BuildRecallFacts(recallVillage(), silenceID)
	if strings.Join(factTexts(a), "|") != strings.Join(factTexts(b), "|") {
		t.Fatal("two builds differ")
	}
	if len(a.People) == 0 || a.People[0].Name > a.People[len(a.People)-1].Name {
		t.Errorf("people not sorted: %+v", a.People)
	}
}

func factTexts(f perception.RecallFacts) []string {
	var out []string
	for _, d := range f.Dealings {
		out = append(out, d.Text)
	}
	for _, p := range f.People {
		out = append(out, p.Name+":"+p.Text)
	}
	for _, p := range f.Places {
		out = append(out, p.Text)
	}
	return out
}

// TestRecallGolden pins one full recall result: facts then notes, as the model
// reads it. Regenerate with
//
//	go test ./sim/handlers -run TestRecallGolden -update-goldens
func TestRecallGolden(t *testing.T) {
	hits := []llm.MemoryHit{
		staleHits[0],
		{Heading: "## Day's end", ChunkText: "Worked the herb beds. Prudence was pleased.", CreatedAt: recallNow.Add(-7 * 24 * time.Hour)},
	}
	in := recallIn(recallVillage(), silenceID, "What job did Prudence Ward set me to at the apothecary? And Hannah's Inn, and Hannah Boggs")
	args := in.Args.(RecallArgs)
	known := matchRecallFacts(in.RecallFacts, args.Query)
	// formatRecallResult with the fixture clock, so the note ages are stable.
	got := formatRecallResult(known, []villageHits{{village: "", hits: hits}}, recallNow)

	path := filepath.Join("testdata", "goldens", "recall_job_person_place.golden")
	if *updateRecallGoldens {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (run with -update-goldens to create it): %v", err)
	}
	if got != string(want) {
		t.Errorf("recall result changed; if intended, re-run with -update-goldens and read the diff.\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	// The handler itself gives the same text (with the live clock for note ages).
	out, err := runRecall(t, &fakeSearcher{hits: hits}, in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, formatRecallKnown(known)+"\n\nYou remember:\n") {
		t.Errorf("handler result differs from the golden's facts block\n%s", out)
	}
}

// A first name inside a full name or a place name is not read as another person
// (code_review round 1). Silence knows one Hannah, Hannah Smith; Hannah Boggs is
// a stranger, and Hannah's Inn is a place.
func TestRecallKnows_FirstNameInsideAnotherName(t *testing.T) {
	snap := recallVillage()
	snap.Actors["smith"] = &sim.ActorSnapshot{DisplayName: "Hannah Smith", Kind: sim.KindNPCShared, Role: "weaver"}
	snap.Actors[silenceID].Acquaintances["Hannah Smith"] = sim.Acquaintance{}

	out := recallOut(t, snap, silenceID, "Hannah Boggs", nil)
	if want := "You know:\nYou don't know where Hannah Boggs works; someone may tell you."; out != want {
		t.Errorf("full name of a stranger: got\n%s\nwant\n%s", out, want)
	}
	out = recallOut(t, snap, silenceID, "Hannah's Inn", nil)
	lacksLines(t, out, "Hannah Smith")
	// "Hannah" on her own still means the one Hannah she knows.
	out = recallOut(t, snap, silenceID, "where is Hannah", nil)
	wantLines(t, out, "Hannah Smith is a weaver.")
}

// Words that only begin like a job word call up nothing (code_review round 1): the
// result is today's, byte for byte, though Silence has a live job.
func TestRecallKnows_JobWordsAreWholeWords(t *testing.T) {
	snap := recallVillage()
	for _, q := range []string{"the smell of rain by the workshop", "a promising remedy", "the payload of the cart"} {
		out := recallOut(t, snap, silenceID, q, staleHits)
		if want := formatRecallHits("", staleHits, time.Now()); out != want {
			t.Errorf("query %q called up facts\n--- got ---\n%s", q, out)
		}
	}
	for _, q := range []string{"what do I owe", "my wages", "when am I paid", "I promised something"} {
		out := recallOut(t, snap, silenceID, q, nil)
		wantLines(t, out, "You are working for Prudence Ward")
	}
}

// Two known places with the same label read in a fixed order (by id), so the
// result cannot flip between builds (code_review round 1).
func TestRecallKnows_SameLabelPlacesInFixedOrder(t *testing.T) {
	snap := recallVillage()
	snap.Structures["mill-b"] = &sim.Structure{ID: "mill-b", DisplayName: "Mill"}
	snap.Actors[josiahID].WorkStructureID = "mill-b"
	silence := snap.Actors[silenceID]
	silence.KnownPlaces["mill"] = &sim.KnownPlace{Ref: "mill", Kind: sim.PlaceKindStructure, Affordances: []string{"vendor:bread"}}
	silence.KnownPlaces["mill-b"] = &sim.KnownPlace{Ref: "mill-b", Kind: sim.PlaceKindStructure, Affordances: []string{"vendor:cheese"}}
	silence.Acquaintances["John Proctor"] = sim.Acquaintance{}

	want := "You know:\nThe Mill is where John Proctor works. You have bought loaves of bread there.\nThe Mill is where Josiah Thorne works. You have bought wheels of cheese there."
	for i := 0; i < 20; i++ {
		if out := recallOut(t, snap, silenceID, "the Mill", nil); out != want {
			t.Fatalf("run %d: got\n%s\nwant\n%s", i, out, want)
		}
	}
}

// An acquaintance with no trade or workplace but a known home is named in the
// line (code_review round 1).
func TestRecallKnows_HomeOnlyAcquaintanceIsNamed(t *testing.T) {
	snap := recallVillage()
	snap.Structures["hale-house"] = &sim.Structure{ID: "hale-house", DisplayName: "Hale House"}
	snap.Actors["ruth"] = &sim.ActorSnapshot{DisplayName: "Ruth Hale", Kind: sim.KindPC, HomeStructureID: "hale-house"}
	silence := snap.Actors[silenceID]
	silence.Acquaintances["Ruth Hale"] = sim.Acquaintance{}
	silence.KnownPlaces["hale-house"] = &sim.KnownPlace{Ref: "hale-house", Kind: sim.PlaceKindStructure, Affordances: []string{"vendor:bread"}}
	out := recallOut(t, snap, silenceID, "Ruth Hale", nil)
	if want := "You know:\nRuth Hale lives at the Hale House."; out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	// With neither home nor trade known, there is nothing to say of her.
	delete(silence.KnownPlaces, "hale-house")
	if out := recallOut(t, snap, silenceID, "Ruth Hale", nil); out != recallNoMemoryText {
		t.Errorf("nothing to tell: got %q", out)
	}
}

// Walk-table row 20: a known OBJECT place (a bush) is left out; its name calls up
// nothing.
func TestRecallKnows_KnownObjectPlaceLeftOut(t *testing.T) {
	snap := recallVillage()
	snap.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{"bush-1": {ID: "bush-1", DisplayName: "Raspberry Bush"}}
	if out := recallOut(t, snap, silenceID, "the raspberry bush", nil); out != recallNoMemoryText {
		t.Errorf("object place answered: %q", out)
	}
}

// Walk-table row 21: asking where someone else works also brings up her own live
// job, because "work" is a job word. Accepted: it adds only her own dealings.
func TestRecallKnows_OtherPersonsWorkAlsoCallsUpOwnJob(t *testing.T) {
	out := recallOut(t, recallVillage(), silenceID, "Where does Hannah Boggs work?", nil)
	want := "You know:\n" +
		"You are working for Prudence Ward at the Apothecary: about 4 hours of work for 1 bottle of tonic and 6 coins. About 2 hours 30 minutes of it remain.\n" +
		"You don't know where Hannah Boggs works; someone may tell you."
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}

// Walk-table row 22: a first name that is also a word (Silence) matches the one
// acquaintance who has it. Accepted: the design matches names case-insensitively,
// and the cost is a line or two about someone she knows. Silence works for
// Prudence, so the job comes up with her.
func TestRecallKnows_VirtueNameMatchesAsFirstName(t *testing.T) {
	out := recallOut(t, recallVillage(), prudenceID, "the silence of the shop", nil)
	want := "You know:\n" +
		"Silence Ward is working for you at the Apothecary: about 4 hours, for 1 bottle of tonic and 6 coins when it's done. About 2 hours 30 minutes of it remain.\n" +
		"Silence Ward is a laborer."
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}

// A repeated full name is covered everywhere it occurs, so neither occurrence
// reads as a first name (code_review round 2).
func TestRecallKnows_RepeatedFullName(t *testing.T) {
	snap := recallVillage()
	snap.Actors["smith"] = &sim.ActorSnapshot{DisplayName: "Hannah Smith", Kind: sim.KindNPCShared, Role: "weaver"}
	snap.Actors[silenceID].Acquaintances["Hannah Smith"] = sim.Acquaintance{}
	out := recallOut(t, snap, silenceID, "Hannah Boggs, Hannah Boggs", nil)
	if want := "You know:\nYou don't know where Hannah Boggs works; someone may tell you."; out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}

// A first-name match calls up the person, never a place that shares the full
// name (code_review round 2). A dealing still matches its other party by first
// name.
func TestRecallKnows_FirstNameNeverCallsUpAPlace(t *testing.T) {
	snap := recallVillage()
	snap.Structures["ruth-hale"] = &sim.Structure{ID: "ruth-hale", DisplayName: "Ruth Hale"}
	snap.Actors["ruth"] = &sim.ActorSnapshot{DisplayName: "Ruth Hale", Kind: sim.KindNPCShared, Role: "weaver"}
	silence := snap.Actors[silenceID]
	silence.Acquaintances["Ruth Hale"] = sim.Acquaintance{}
	silence.KnownPlaces["ruth-hale"] = &sim.KnownPlace{Ref: "ruth-hale", Kind: sim.PlaceKindStructure, Affordances: []string{"vendor:bread"}}
	out := recallOut(t, snap, silenceID, "where is Ruth", nil)
	if want := "You know:\nRuth Hale is a weaver."; out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	// Lewis knows one John: "John" calls up the promise to John Ellis.
	out = recallOut(t, snap, lewisID, "is John about", nil)
	wantLines(t, out, "You have promised to work for John Ellis")
}

// Two known places with the same label and the same text still read as two lines:
// one line per place (code_review round 2).
func TestRecallKnows_IdenticalPlacesBothListed(t *testing.T) {
	snap := recallVillage()
	snap.Structures["mill-b"] = &sim.Structure{ID: "mill-b", DisplayName: "Mill"}
	snap.Actors["proctor"].WorkStructureID = "" // no keeper she knows at either mill
	silence := snap.Actors[silenceID]
	silence.KnownPlaces["mill"] = &sim.KnownPlace{Ref: "mill", Kind: sim.PlaceKindStructure, Affordances: []string{"vendor:bread"}}
	silence.KnownPlaces["mill-b"] = &sim.KnownPlace{Ref: "mill-b", Kind: sim.PlaceKindStructure, Affordances: []string{"vendor:bread"}}
	out := recallOut(t, snap, silenceID, "the Mill", nil)
	line := "You have been to the Mill. You have bought loaves of bread there."
	if want := "You know:\n" + line + "\n" + line; out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}
