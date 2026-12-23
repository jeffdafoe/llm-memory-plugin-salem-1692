package perception

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// busy_wright_golden_test.go — LLM-1491. The wright services a business's
// equipment for an hour, and an NPC beside him reads so: he may not answer. These
// goldens and the matrix test below hold the rest of the page to that note: no line
// sends the reader to him for a word, a hire or a price while he is at it.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "owner_equipment_wright_at_work",
			summary: "LLM-1491: Ezekiel paid Lewis for the equipment and Lewis is at it in the Blacksmith, in his company. " +
				"The booked cue and the order line say he is at the work now, not that he will come; no offer_work line for him.",
			build: ownerEquipmentWrightAtWorkScenario,
		},
		perceptionScenario{
			name: "owner_due_wright_busy_elsewhere",
			summary: "LLM-1491: Ezekiel's own equipment is due and he sits in the Tavern with Lewis, who is servicing John " +
				"Ellis's coppers there. '## Your equipment' stays the standing fact: no 'ask him (speak)', no pay_with_item.",
			build: ownerDueWrightBusyElsewhereScenario,
		},
		perceptionScenario{
			name: "hand_beside_busy_wright",
			summary: "LLM-1491: Silence Walker takes work for pay and stands in the Tavern with only Lewis, who is at the " +
				"equipment. She is not told to ask him for work; the town's businesses are listed instead.",
			build: handBesideBusyWrightScenario,
		},
		perceptionScenario{
			name: "villager_asked_by_wright_now_at_work",
			summary: "LLM-1491: Lewis asked Goodwife Bishop a question and then turned to the Tavern's equipment. His words " +
				"stand in the conversation; 'is waiting for your reply' does not.",
			build: villagerAskedByWrightNowAtWorkScenario,
		},
	)
}

// putToService gives the actor a live equipment job at the business.
func putToService(snap *sim.Snapshot, actor sim.ActorID, business sim.VillageObjectID) {
	snap.Actors[actor].SourceActivityKind = sim.SourceActivityService
	snap.Actors[actor].SourceActivityObjectID = business
}

// knownHand makes the wright somebody the reader could hire by name.
func knownHand(snap *sim.Snapshot, reader sim.ActorID) {
	snap.Actors["lewis"].AttributeSlugs = []string{sim.AttrWorker}
	snap.Actors[reader].Acquaintances = map[string]sim.Acquaintance{"Lewis Walker": {}}
}

func ownerEquipmentWrightAtWorkScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, ezekiel, warrants := ownerEquipmentBookedScenario()
	knownHand(snap, ezekiel)
	putToService(snap, "lewis", "smithy")
	return snap, ezekiel, warrants
}

// inTheTavern moves Lewis and the reader into John Ellis's Tavern together.
func inTheTavern(snap *sim.Snapshot, reader sim.ActorID) {
	zero := 0
	snap.Structures["tavern"] = plainStructure("tavern", "Tavern")
	snap.VillageObjects["tavern"] = &sim.VillageObject{ID: "tavern", DisplayName: "Tavern", Pos: sim.WorldPos{X: 960, Y: 960},
		OwnerActorID: "john", Tags: []string{sim.TagBusiness, sim.VisitorTagTavern}, LoiterOffsetX: &zero, LoiterOffsetY: &zero}
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{
		"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{"lewis": {}, reader: {}}},
	}
	for _, id := range []sim.ActorID{"lewis", reader} {
		snap.Actors[id].Pos = snap.VillageObjects["tavern"].Pos.Tile()
		snap.Actors[id].InsideStructureID = "tavern"
		snap.Actors[id].CurrentHuddleID = "h1"
	}
}

func ownerDueWrightBusyElsewhereScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(0, 150)
	inTheTavern(snap, "ezekiel")
	knownHand(snap, "ezekiel")
	putToService(snap, "lewis", "tavern")
	return snap, "ezekiel", nil
}

func handBesideBusyWrightScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(0, 0)
	snap.Actors["silence"] = &sim.ActorSnapshot{
		Kind: sim.KindNPCShared, DisplayName: "Silence Walker", State: sim.StateIdle,
		Coins: 2, Needs: map[sim.NeedKey]int{}, AttributeSlugs: []string{sim.AttrWorker},
	}
	inTheTavern(snap, "silence")
	knownHand(snap, "silence")
	putToService(snap, "lewis", "tavern")
	// Her walk in stamped the Tavern as called at, so the directory ranks it last.
	snap.Actors["silence"].Observed = sim.NewObservedStates(map[sim.ObservedStateKey]time.Time{
		{StructureID: "tavern", Condition: sim.ObservedSeekWorkVisited}: snap.PublishedAt.Add(-5 * time.Minute),
	})
	return snap, "silence", nil
}

// villagerAskedByWright: Lewis has just asked Goodwife Bishop something in the Tavern.
func villagerAskedByWright() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(0, 0)
	snap.Actors["bishop"] = &sim.ActorSnapshot{
		Kind: sim.KindNPCShared, DisplayName: "Goodwife Bishop", Role: "goodwife", State: sim.StateIdle,
		Coins: 30, Needs: map[sim.NeedKey]int{},
	}
	inTheTavern(snap, "bishop")
	knownHand(snap, "bishop")
	asked := snap.PublishedAt.Add(-20 * time.Second)
	snap.NPCAwaitReplyWindow = sim.DefaultNPCAwaitReplyWindow
	snap.Huddles["h1"].RecentUtterances = []sim.Utterance{{SpeakerID: "lewis", SpeakerName: "Lewis Walker",
		Text: "Will you be here a while yet, Goodwife?", At: asked}}
	snap.Actors["lewis"].AwaitingReplyFrom = map[sim.ActorID]time.Time{"bishop": asked}
	return snap, "bishop", nil
}

func villagerAskedByWrightNowAtWorkScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, bishop, warrants := villagerAskedByWright()
	putToService(snap, "lewis", "tavern")
	return snap, bishop, warrants
}

// sourceActivityKinds reads every SourceActivityKind constant from the sim package's
// source, so a kind added later is in the test below without anybody adding it. A
// SourceActivity constant it cannot read fails the test: write it like the others.
func sourceActivityKinds(t *testing.T) map[string]sim.SourceActivityKind {
	t.Helper()
	pkgs, err := parser.ParseDir(token.NewFileSet(), "..", func(f fs.FileInfo) bool { return !strings.HasSuffix(f.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatalf("parse the sim package: %v", err)
	}
	kinds := map[string]sim.SourceActivityKind{}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				spec, ok := n.(*ast.ValueSpec)
				if !ok {
					return true
				}
				typ, _ := spec.Type.(*ast.Ident)
				typed := typ != nil && typ.Name == "SourceActivityKind"
				for i, name := range spec.Names {
					if !typed && (!strings.HasPrefix(name.Name, "SourceActivity") || name.Name == "SourceActivityTickerInterval") {
						continue
					}
					value := ""
					if typed && i < len(spec.Values) {
						if lit, ok := spec.Values[i].(*ast.BasicLit); ok {
							value, _ = strconv.Unquote(lit.Value)
						}
					}
					if value == "" {
						t.Errorf("%s: write it as `%s SourceActivityKind = \"...\"`, or this test does not see it", name.Name, name.Name)
						continue
					}
					kinds[name.Name] = sim.SourceActivityKind(value)
				}
				return true
			})
		}
	}
	return kinds
}

// TestEveryBusyKindRendersWords: a kind that build.go marks busy has words in
// busyActivityPhrase, with a place and without one. A kind it does not mark busy is
// in quiet, so a new kind makes somebody choose.
func TestEveryBusyKindRendersWords(t *testing.T) {
	quiet := map[sim.SourceActivityKind]string{
		sim.SourceActivityRefresh: "eatingPhrase says it",
		sim.SourceActivityPitch:   "a camper's own few seconds at his tent",
		sim.SourceActivityStrike:  "a camper's own few seconds at his tent",
	}
	kinds := sourceActivityKinds(t)
	if len(kinds) < 9 {
		t.Fatalf("found %d kinds in the sim source, want the 9 that exist or more: %v", len(kinds), kinds)
	}
	for name, kind := range kinds {
		for _, place := range []sim.VillageObjectID{"smithy", ""} {
			snap := wrightVillageBase(0, 0)
			snap.Actors["lewis"].SourceActivityKind = kind
			snap.Actors["lewis"].SourceActivityObjectID = place
			m := resolveCoPresentMember(snap, "ezekiel", snap.Actors["ezekiel"], "lewis")
			if _, isQuiet := quiet[kind]; m.SourceActivityBusy == isQuiet {
				t.Errorf("%s: busy = %v; mark it busy in build.go and give it words in busyActivityPhrase, or name it in quiet", name, m.SourceActivityBusy)
			}
			if words := busyActivityPhrase(m); m.SourceActivityBusy && words == "" {
				t.Errorf("%s (place %q): marked busy and renders no words", name, place)
			}
		}
	}
}

// The words name the place as every other line does, whatever the business is called.
func TestServiceWordsNameThePlace(t *testing.T) {
	for label, want := range map[string]string{
		"Tavern":           "(servicing the equipment at the Tavern just now — may not answer you until done)",
		"The Mill":         "(servicing the equipment at The Mill just now — may not answer you until done)",
		"Ellis Farm":       "(servicing the equipment at the Ellis Farm just now — may not answer you until done)",
		"PW Apothecary":    "(servicing the equipment at the PW Apothecary just now — may not answer you until done)",
		"Hannah's Inn":     "(servicing the equipment at Hannah's Inn just now — may not answer you until done)",
		"\n":               "(servicing the equipment just now — may not answer you until done)",
		"Lewis's Workshop": "(servicing the equipment at Lewis's Workshop just now — may not answer you until done)",
	} {
		snap := wrightVillageBase(0, 0)
		snap.Structures["smithy"].DisplayName = label
		putToService(snap, "lewis", "smithy")
		m := resolveCoPresentMember(snap, "ezekiel", snap.Actors["ezekiel"], "lewis")
		if got := busyActivityPhrase(m); got != " "+want {
			t.Errorf("at %q the page says %q, want %q", label, got, want)
		}
	}
}

// linesThatSendTo are the lines that tell the reader to talk to a person, hire him,
// ask him for work or buy the food he carries. Each must be in the matrix for a free neighbour, and gone once he
// is at an equipment job.
var linesThatSendTo = []string{
	"work for pay and could lend you a hand",
	"is here now with his stones",
	"is here now — have him see to it",
	"might have work that wants doing",
	"If one of them names a specific good they want",
	"is waiting for your reply",
	"is here with you, carrying",
}

// sendsTo returns which of linesThatSendTo the prompt carries for name.
func sendsTo(prompt, name string) []string {
	var out []string
	for _, line := range strings.Split(prompt, "\n") {
		for _, phrase := range linesThatSendTo {
			if at := strings.Index(line, phrase); at > 0 && strings.Contains(line[:at], name) {
				out = append(out, phrase)
			}
		}
	}
	return out
}

// TestGoldensNobodyIsSentToABusyWright holds over the whole matrix: put every free
// neighbour of the subject to an equipment job, and the page says so and carries no
// line that sends the reader to him.
func TestGoldensNobodyIsSentToABusyWright(t *testing.T) {
	seen := map[string]bool{}
	asked := perceptionScenario{name: "villager_asked_by_wright", build: villagerAskedByWright}
	for _, sc := range append([]perceptionScenario{asked}, perceptionScenarios...) {
		snap, actorID, warrants := sc.build()
		if snap == nil {
			continue
		}
		p := Build(snap, actorID, warrants, sc.opts...)
		before := combinedPrompt(Render(p, DefaultRenderConfig()))
		var names []string
		for _, group := range [][]HuddleMember{p.Surroundings.HuddleMembers, p.Surroundings.CoPresent} {
			for _, m := range group {
				peer := snap.Actors[m.ID]
				if peer == nil || peer.Kind == sim.KindPC || peer.SourceActivityKind != "" || peer.DisplayName == "" {
					continue
				}
				names = append(names, peer.DisplayName)
				putToService(snap, m.ID, "nowhere")
			}
		}
		if len(names) == 0 {
			continue
		}
		after := combinedPrompt(Render(Build(snap, actorID, warrants, sc.opts...), DefaultRenderConfig()))
		if got := strings.Count(after, "(servicing the equipment just now — may not answer you until done)"); got != len(names) {
			t.Errorf("scenario %q: %d neighbours at an equipment job, %d said to be", sc.name, len(names), got)
		}
		for _, name := range names {
			for _, phrase := range sendsTo(before, name) {
				seen[phrase] = true
			}
			for _, phrase := range sendsTo(after, name) {
				t.Errorf("scenario %q: %s is at an equipment job and the page still says %q of him", sc.name, name, phrase)
			}
		}
	}
	for _, phrase := range linesThatSendTo {
		if !seen[phrase] {
			t.Errorf("no scenario says %q of a free neighbour, so the matrix does not test it", phrase)
		}
	}
}

// A keeper with the wright at work in his shop has no custom at hand: the harvest cue
// and the stay-open line read the same answer as the sale cue.
func TestBusyWrightIsNotCustom(t *testing.T) {
	busy := HuddleMember{ID: "lewis", DisplayName: "Lewis Walker", SourceActivityBusy: true, SourceActivityNoAnswer: true}
	baker := HuddleMember{ID: "anne", DisplayName: "Anne Walker", SourceActivityBusy: true}
	if hasCustomAtPost([]HuddleMember{busy}) {
		t.Error("the wright at his job counts as custom")
	}
	if !hasCustomAtPost([]HuddleMember{busy, baker}) {
		t.Error("a neighbour who does answer does not count as custom")
	}
}

// One neighbour at a job takes only himself off the page: whoever else a hire, a
// request for work or a sale names is still named, over every scenario with company.
func TestGoldensBusyWrightHidesNobodyElse(t *testing.T) {
	kept := map[string]bool{}
	shared := []string{linesThatSendTo[0], linesThatSendTo[3], linesThatSendTo[4]}
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		if snap == nil {
			continue
		}
		p := Build(snap, actorID, warrants, sc.opts...)
		before := combinedPrompt(Render(p, DefaultRenderConfig()))
		members := append(append([]HuddleMember{}, p.Surroundings.HuddleMembers...), p.Surroundings.CoPresent...)
		for _, busy := range members {
			peer := snap.Actors[busy.ID]
			if peer == nil || peer.Kind == sim.KindPC || peer.SourceActivityKind != "" {
				continue
			}
			fresh, _, _ := sc.build()
			putToService(fresh, busy.ID, "nowhere")
			after := combinedPrompt(Render(Build(fresh, actorID, warrants, sc.opts...), DefaultRenderConfig()))
			for _, other := range members {
				name := snap.Actors[other.ID].DisplayName
				if other.ID == busy.ID || name == "" {
					continue
				}
				for _, phrase := range shared {
					if !slices.Contains(sendsTo(before, name), phrase) {
						continue
					}
					kept[phrase] = true
					if !slices.Contains(sendsTo(after, name), phrase) {
						t.Errorf("scenario %q: with %s at a job the page no longer says %q of %s", sc.name, peer.DisplayName, phrase, name)
					}
				}
			}
		}
	}
	if len(kept) < 2 {
		t.Errorf("only %v tested in company", kept)
	}
}
