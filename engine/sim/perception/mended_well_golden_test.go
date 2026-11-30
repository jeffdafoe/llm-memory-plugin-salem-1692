package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// mended_well_golden_test.go — LLM-1048. A hand who has just mended the well
// by the Mill stands on its pin, red on thirst AND hunger. The drink list used
// to show that well as "right nearby north (destination: mill_well)", and the
// model called move_to on it every turn for hours: move_to to the place you
// stand at is a terminal no-op, so no arrival and no drink ever came. The
// golden pins the "you are at the Well" form with no destination; the invariant
// holds it across the whole matrix.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "mended_well_mender_thirst_and_hunger_red",
			summary: "LLM-1048: Anne has just mended the well by the Mill (the completion beat is her warrant) and " +
				"stands on its pin, red on thirst and hunger, with no dwell credit. The drink list names the well " +
				"she stands at as 'you are at the Well now; no need to walk' with no destination, so nothing steers " +
				"her into a move_to that no-ops (live: Lewis Walker, 34 such turns; Constance Scott, 42).",
			build: mendedWellMenderScenario,
		},
		perceptionScenario{
			name: "thirsty_looper_at_well",
			summary: "LLM-1052: Anne stands on the pin of the well by the Mill, red on thirst, in a huddle with " +
				"Joseph that is looping. The loop-break coda must not tell her there is nothing to drink here and " +
				"send her to the well she stands at (a move_to that no-ops). She is already at the well, so the " +
				"coda names no walk for thirst and the generic looping line renders.",
			build: thirstyLooperAtWellScenario,
		},
	)
}

// thirstyLooperAtWellScenario (LLM-1052): Anne on the mended mill well's pin, red
// on thirst only, in a looping huddle with Joseph (who works the Mill and stands
// at the well too). The only free source for thirst after the per-label dedup is
// the well she stands at, and the fixture has no vendor, so the coda falls back
// to the generic looping line.
func thirstyLooperAtWellScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const huddleID = sim.HuddleID("well_huddle")
	snap := publicWorksSnapshot(100)
	snap.VillageObjects["mill_well"].DamagedAt = time.Time{}
	snap.PublishedAt = time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)
	a := snap.Actors[pwAnne]
	a.Pos = snap.VillageObjects["mill_well"].Pos.Tile()
	a.InsideStructureID = ""
	a.Needs = map[sim.NeedKey]int{"thirst": sim.NeedMax * 9 / 10}
	a.CurrentHuddleID = huddleID
	a.ConversationLooping = true
	snap.Actors[pwJoseph].CurrentHuddleID = huddleID
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{
		huddleID: {ID: huddleID, Members: map[sim.ActorID]struct{}{pwAnne: {}, pwJoseph: {}}},
	}
	return snap, pwAnne, nil
}

// mendedWellMenderScenario reuses the public-works fixture with the mill well
// mended (DamagedAt cleared) and Anne standing on its pin. The well has a zero
// loiter offset, so its pin is its anchor tile.
func mendedWellMenderScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := publicWorksSnapshot(100)
	snap.VillageObjects["mill_well"].DamagedAt = time.Time{}
	a := snap.Actors[pwAnne]
	a.Pos = snap.VillageObjects["mill_well"].Pos.Tile()
	a.InsideStructureID = ""
	a.Coins = 32 // her 20 plus the town's 12
	a.Needs = map[sim.NeedKey]int{
		"thirst": sim.NeedMax * 9 / 10,
		"hunger": sim.NeedMax * 8 / 10,
	}
	warrants := []sim.WarrantMeta{{
		TriggerActorID: pwAnne,
		Reason: sim.SourceActivityCompletedWarrantReason{
			ActivityKind:  sim.SourceActivityRepair,
			Qty:           12,
			SourceName:    "Well",
			NarrationText: sim.PublicWorksCompletionNarration(sim.PublicWorksWell, "Well", 12),
		},
	}}
	return snap, pwAnne, warrants
}

// eatDrinkSection returns the "## What you can eat or drink" section of a
// rendered prompt, up to the next "## " heading, or "" when it is absent.
func eatDrinkSection(out string) string {
	const head = "## What you can eat or drink"
	i := strings.Index(out, head)
	if i < 0 {
		return ""
	}
	rest := out[i+len(head):]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// TestGoldensFreeSourceAtActorsPlaceIsNeverADestination is the LLM-1048
// cross-scenario invariant: a listed free source the actor stands at
// (sim.ActorAtObjectPin, the test move_to applies before it no-ops) is marked
// Here, and is never rendered as a walk destination anywhere in the prompt:
// the eat/drink list, the loop-break coda (LLM-1052), or any other section.
// "(destination: …)" is the token the model echoes into move_to, and a move_to
// to where you stand only no-ops. It sees only the sources that survive the
// per-label dedup; TestFreeSourceHereSurvivesLabelDedup covers the dedup.
// Vacuity-guarded: at least one scenario must put the actor at a free source,
// and at least one of those must be a looping huddle (the coda's condition).
func TestGoldensFreeSourceAtActorsPlaceIsNeverADestination(t *testing.T) {
	applicable, looping := 0, 0
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			a := snap.Actors[actorID]
			if a == nil {
				return
			}
			p := Build(snap, actorID, warrants)
			if p.Satiation == nil {
				return
			}
			var here []sim.VillageObjectID
			for _, n := range p.Satiation.Needs {
				for _, fs := range n.FreeSources {
					at := sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, a.Pos, fs.ObjectID)
					if at != fs.Here {
						t.Errorf("free source %q: Here = %v, but the actor at its pin = %v", fs.ObjectID, fs.Here, at)
					}
					if at {
						here = append(here, fs.ObjectID)
					}
				}
			}
			if len(here) == 0 {
				return // the actor stands at no listed free source in this scenario
			}
			applicable++
			if a.ConversationLooping {
				looping++
			}
			out := combinedPrompt(Render(p, DefaultRenderConfig()))
			for _, id := range here {
				if strings.Contains(out, "(destination: "+string(id)+")") {
					t.Errorf("the prompt offers %q, where the actor stands, as a destination:\n%s", id, out)
				}
			}
		})
	}
	if applicable == 0 {
		t.Error("no scenario put the actor at a free source — the invariant is vacuous (LLM-1048)")
	}
	if looping == 0 {
		t.Error("no scenario put a looping actor at a free source — the coda arm is unchecked (LLM-1052)")
	}
}

// TestFreeSourceHereSurvivesLabelDedup (LLM-1048): the free-source list keeps one
// source per label, nearest first, and distance is measured to each object's
// anchor tile. Here the actor stands on the pin of well "far", whose loiter
// offset puts its anchor 4 tiles away, while well "near" — same label — has its
// anchor 2 tiles away. The well the actor stands at must be the one that
// survives, rendered without a destination.
func TestFreeSourceHereSurvivesLabelDedup(t *testing.T) {
	snap := publicWorksSnapshot(100)
	snap.VillageObjects["mill_well"].DamagedAt = time.Time{}
	delete(snap.VillageObjects, "centre_well")
	zero := 0
	four := 4 // loiter offset in tiles: the pin sits 4 tiles east of the anchor
	far := snap.VillageObjects["mill_well"]
	far.LoiterOffsetX = &four
	far.LoiterOffsetY = &zero
	pin, ok := sim.ObjectLoiterPin(snap.VillageObjects, snap.Assets, "mill_well")
	if !ok {
		t.Fatal("mill_well has no loiter pin")
	}
	near := *far
	near.ID = "near_well"
	near.LoiterOffsetX = &zero
	near.Pos = sim.WorldPos{X: far.Pos.X + 6*sim.TileSize, Y: far.Pos.Y} // anchor 2 tiles east of the pin
	snap.VillageObjects["near_well"] = &near

	a := snap.Actors[pwJoseph]
	a.Pos = pin
	a.Needs = map[sim.NeedKey]int{"thirst": sim.NeedMax * 9 / 10}
	if !sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, a.Pos, "mill_well") {
		t.Fatal("fixture: the actor is not at mill_well's pin")
	}
	if sim.ActorAtObjectPin(snap.VillageObjects, snap.Assets, a.Pos, "near_well") {
		t.Fatal("fixture: the actor is also at near_well's pin")
	}

	free := gatherFreeSatiationSources(snap, pwJoseph, a, "thirst")
	if len(free) != 1 || free[0].ObjectID != "mill_well" || !free[0].Here {
		t.Fatalf("free sources = %+v, want only mill_well, marked Here", free)
	}
	out := combinedPrompt(Render(Build(snap, pwJoseph, nil), DefaultRenderConfig()))
	section := eatDrinkSection(out)
	if !strings.Contains(section, "you are at the Well now; no need to walk.") {
		t.Errorf("eat/drink list lacks the at-the-well line:\n%s", section)
	}
	if strings.Contains(section, "(destination: ") {
		t.Errorf("eat/drink list offers a well as a destination:\n%s", section)
	}
}

// TestThirstyLooperAtWellGetsGenericCoda (LLM-1052) pins the coda in the
// thirsty_looper_at_well scenario directly, so a golden refresh cannot quietly
// accept the loss of the looping coda or a return of the walk redirect: no
// NeedRedirect is built, and the generic looping line renders.
func TestThirstyLooperAtWellGetsGenericCoda(t *testing.T) {
	snap, actorID, warrants := thirstyLooperAtWellScenario()
	p := Build(snap, actorID, warrants)
	if p.NeedRedirect != nil {
		t.Fatalf("NeedRedirect = %+v, want nil (the only thirst source is the well she stands at)", p.NeedRedirect)
	}
	out := combinedPrompt(Render(p, DefaultRenderConfig()))
	if !strings.Contains(out, "You and the others here keep saying the same thing — the matter is already settled between you.") {
		t.Errorf("the generic looping coda is missing:\n%s", out)
	}
	if strings.Contains(out, "nothing to drink here") {
		t.Errorf("the prompt claims there is nothing to drink at the well she stands at:\n%s", out)
	}
}
