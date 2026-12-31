package httpapi

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

func TestTranslateEvent_MoveStarted(t *testing.T) {
	frame, ok := TranslateEvent(&sim.ActorMoveStarted{
		ActorID:        "hannah",
		FromPosition:   sim.Position{X: 3, Y: 4},
		TargetPosition: sim.Position{X: 5, Y: 4},
		Path: []sim.GridPoint{
			{X: 3, Y: 4}, {X: 4, Y: 4}, {X: 5, Y: 4},
		},
		DestinationKind:   sim.MoveDestinationStructureEnter,
		StructureID:       "tavern",
		MovementAttemptID: 7,
	})
	if !ok {
		t.Fatal("ActorMoveStarted should translate")
	}
	if frame.Type != "npc_walking" {
		t.Fatalf("type = %q, want npc_walking", frame.Type)
	}
	d, isType := frame.Data.(walkWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want walkWireDTO", frame.Data)
	}
	if d.ID != "hannah" || d.DestKind != "structure_enter" || d.StructureID != "tavern" || d.AttemptID != 7 {
		t.Errorf("walk payload scalar fields = %+v", d)
	}
	wantPath := []tilePointDTO{{X: 3, Y: 4}, {X: 4, Y: 4}, {X: 5, Y: 4}}
	if !reflect.DeepEqual(d.Path, wantPath) {
		t.Errorf("walk path = %+v, want %+v", d.Path, wantPath)
	}
}

func TestTranslateEvent_SourceActivityStarted(t *testing.T) {
	// Repair carries kind + the resolved place label for the "Mending the X" line.
	frame, ok := TranslateEvent(&sim.SourceActivityStarted{
		ActorID:    "josiah",
		ObjectID:   "market",
		Kind:       sim.SourceActivityRepair,
		SourceName: "Market",
	})
	if !ok {
		t.Fatal("SourceActivityStarted(repair) should translate")
	}
	if frame.Type != "npc_source_activity_changed" {
		t.Fatalf("type = %q, want npc_source_activity_changed", frame.Type)
	}
	d, isType := frame.Data.(sourceActivityChangedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want sourceActivityChangedWireDTO", frame.Data)
	}
	if d.ID != "josiah" || d.Kind != "repair" || d.SourceName != "Market" || d.ObjectID != "market" {
		t.Errorf("repair payload = %+v", d)
	}

	// Stoke, harvest and refresh translate too (place-less client-side).
	for _, k := range []sim.SourceActivityKind{sim.SourceActivityStoke, sim.SourceActivityHarvest, sim.SourceActivityRefresh} {
		f, ok := TranslateEvent(&sim.SourceActivityStarted{ActorID: "a", ObjectID: "o", Kind: k})
		if !ok {
			t.Fatalf("SourceActivityStarted(%s) should translate", k)
		}
		if dd := f.Data.(sourceActivityChangedWireDTO); dd.Kind != string(k) {
			t.Errorf("kind = %q, want %q", dd.Kind, k)
		}
	}

	// Bake is not rendered (the baker is indoors) — dropped.
	if _, ok := TranslateEvent(&sim.SourceActivityStarted{ActorID: "a", Kind: sim.SourceActivityBake}); ok {
		t.Error("SourceActivityStarted(bake) should be dropped")
	}
}

func TestTranslateEvent_SourceActivityCleared(t *testing.T) {
	// Completed and Cancelled both clear the busy line — kind omitted (omitempty).
	for _, evt := range []sim.Event{
		&sim.SourceActivityCompleted{ActorID: "josiah", Kind: sim.SourceActivityRepair},
		&sim.SourceActivityCancelled{ActorID: "josiah", Kind: sim.SourceActivityHarvest},
	} {
		frame, ok := TranslateEvent(evt)
		if !ok {
			t.Fatalf("%T should translate", evt)
		}
		if frame.Type != "npc_source_activity_changed" {
			t.Fatalf("type = %q, want npc_source_activity_changed", frame.Type)
		}
		d := frame.Data.(sourceActivityChangedWireDTO)
		if d.ID != "josiah" || d.Kind != "" || d.SourceName != "" {
			t.Errorf("clear payload = %+v, want id only", d)
		}
		b, err := json.Marshal(frame.Data)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if strings.Contains(string(b), "kind") || strings.Contains(string(b), "source_name") {
			t.Errorf("clear JSON should omit kind/source_name: %s", b)
		}
	}

	// A refresh completion clears like the others.
	if _, ok := TranslateEvent(&sim.SourceActivityCompleted{ActorID: "a", Kind: sim.SourceActivityRefresh}); !ok {
		t.Error("SourceActivityCompleted(refresh) should clear")
	}
	// A PC's auto-repeat bite is not the end of eating: no clear between bites.
	if _, ok := TranslateEvent(&sim.SourceActivityCompleted{ActorID: "a", Kind: sim.SourceActivityRefresh, Continues: true}); ok {
		t.Error("SourceActivityCompleted(refresh, continues) should be dropped")
	}
	// A bake completion never set a busy line, so it's dropped (no spurious clear).
	if _, ok := TranslateEvent(&sim.SourceActivityCompleted{ActorID: "a", Kind: sim.SourceActivityBake}); ok {
		t.Error("SourceActivityCompleted(bake) should be dropped")
	}
}

func TestTranslateEvent_WeatherChanged(t *testing.T) {
	at := time.Date(2026, 6, 25, 13, 30, 0, 0, time.UTC)
	frame, ok := TranslateEvent(&sim.WeatherChanged{Weather: sim.WeatherStorm, At: at})
	if !ok {
		t.Fatal("WeatherChanged should translate")
	}
	if frame.Type != "weather_changed" {
		t.Fatalf("type = %q, want weather_changed", frame.Type)
	}
	d, isType := frame.Data.(weatherChangedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want weatherChangedWireDTO", frame.Data)
	}
	if d.Weather != sim.WeatherStorm {
		t.Errorf("weather = %q, want %q", d.Weather, sim.WeatherStorm)
	}
	if !d.At.Equal(at) {
		t.Errorf("at = %v, want %v", d.At, at)
	}
	// The wire JSON the client reads carries weather + at.
	b, err := json.Marshal(frame.Data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(b), `"weather":"storm"`) {
		t.Errorf("wire JSON missing weather token: %s", b)
	}
}

func TestTranslateEvent_PCNeedsChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.PCNeedsChanged{
		ActorID: "jeff",
		Needs:   map[sim.NeedKey]int{"hunger": 8, "thirst": 12},
	})
	if !ok {
		t.Fatal("PCNeedsChanged should translate")
	}
	if frame.Type != "pc_needs_changed" {
		t.Fatalf("type = %q, want pc_needs_changed", frame.Type)
	}
	d, isType := frame.Data.(pcNeedsChangedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want pcNeedsChangedWireDTO", frame.Data)
	}
	if d.ActorID != "jeff" {
		t.Errorf("actor_id = %q, want jeff", d.ActorID)
	}
	if d.Needs["hunger"] != 8 || d.Needs["thirst"] != 12 {
		t.Errorf("needs = %v, want hunger 8 / thirst 12", d.Needs)
	}
}

func TestTranslateEvent_ObjectMoved(t *testing.T) {
	frame, ok := TranslateEvent(&sim.VillageObjectMoved{
		ObjectID: "bench-1",
		X:        150.5,
		Y:        175.25,
	})
	if !ok {
		t.Fatal("VillageObjectMoved should translate")
	}
	if frame.Type != "object_moved" {
		t.Fatalf("type = %q, want object_moved", frame.Type)
	}
	d := frame.Data.(objectMovedWireDTO)
	want := objectMovedWireDTO{ID: "bench-1", X: 150.5, Y: 175.25}
	if d != want {
		t.Errorf("object_moved payload = %+v, want %+v", d, want)
	}
}

func TestTranslateEvent_NoticeboardContentChanged(t *testing.T) {
	postedAt := time.Date(2026, 5, 22, 18, 0, 0, 0, time.UTC)
	frame, ok := TranslateEvent(&sim.NoticeboardContentChanged{
		ObjectID: "board-1",
		Text:     "Town meeting at dusk.",
		Pinned:   2,
		PostedAt: postedAt,
		At:       time.Now().UTC(),
	})
	if !ok {
		t.Fatal("NoticeboardContentChanged should translate")
	}
	if frame.Type != "noticeboard_content_changed" {
		t.Fatalf("type = %q, want noticeboard_content_changed", frame.Type)
	}
	d := frame.Data.(noticeboardContentChangedWireDTO)
	want := noticeboardContentChangedWireDTO{ID: "board-1", ContentText: "Town meeting at dusk.", ContentPostedAt: postedAt, ContentPinned: 2}
	if d != want {
		t.Errorf("payload = %+v, want %+v", d, want)
	}
}

func TestTranslateEvent_ObjectDeleted(t *testing.T) {
	frame, ok := TranslateEvent(&sim.VillageObjectDeleted{ObjectID: "bench-1"})
	if !ok {
		t.Fatal("VillageObjectDeleted should translate")
	}
	if frame.Type != "object_deleted" {
		t.Fatalf("type = %q, want object_deleted", frame.Type)
	}
	d := frame.Data.(objectDeletedWireDTO)
	if d != (objectDeletedWireDTO{ID: "bench-1"}) {
		t.Errorf("object_deleted payload = %+v, want {bench-1}", d)
	}
}

func TestTranslateEvent_Arrived(t *testing.T) {
	frame, ok := TranslateEvent(&sim.ActorArrived{
		ActorID:           "hannah",
		FinalPosition:     sim.Position{X: 10, Y: 12},
		FinalStructureID:  "tavern",
		MovementAttemptID: 7,
	})
	if !ok {
		t.Fatal("ActorArrived should translate")
	}
	if frame.Type != "npc_arrived" {
		t.Fatalf("type = %q, want npc_arrived", frame.Type)
	}
	d := frame.Data.(arrivedWireDTO)
	want := arrivedWireDTO{ID: "hannah", X: 10, Y: 12, StructureID: "tavern", AttemptID: 7}
	if d != want {
		t.Errorf("arrived payload = %+v, want %+v", d, want)
	}
}

// TestTranslateEvent_Teleported covers the ZBBS-HOME-448 operator teleport:
// ActorTeleported reuses the npc_arrived frame (the client's authoritative
// snap-to-tile) with AttemptID 0 — there was no movement attempt.
func TestTranslateEvent_Teleported(t *testing.T) {
	frame, ok := TranslateEvent(&sim.ActorTeleported{
		ActorID:           "grace",
		FromPosition:      sim.Position{X: 85, Y: 143},
		ToPosition:        sim.Position{X: 87, Y: 145},
		InsideStructureID: "",
	})
	if !ok {
		t.Fatal("ActorTeleported should translate")
	}
	if frame.Type != "npc_arrived" {
		t.Fatalf("type = %q, want npc_arrived", frame.Type)
	}
	d := frame.Data.(arrivedWireDTO)
	want := arrivedWireDTO{ID: "grace", X: 87, Y: 145, StructureID: "", AttemptID: 0}
	if d != want {
		t.Errorf("teleported payload = %+v, want %+v", d, want)
	}
}

// TestTranslateEvent_InsideChanged covers the ZBBS-WORK-373 inside-state push:
// an actor inside a structure maps to npc_inside_changed with inside=true and
// the structure id, the exact frame the client's apply_npc_inside_change handler
// consumes to render sprite visibility + the see-through-structure stand offset.
func TestTranslateEvent_InsideChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.ActorInsideChanged{
		ActorID:           "john",
		InsideStructureID: "tavern",
		X:                 12,
		Y:                 34,
	})
	if !ok {
		t.Fatal("ActorInsideChanged should translate")
	}
	if frame.Type != "npc_inside_changed" {
		t.Fatalf("type = %q, want npc_inside_changed", frame.Type)
	}
	d := frame.Data.(insideChangedWireDTO)
	// X/Y carry the actor's tile so the client snaps the sprite to engine truth
	// before flipping visibility (ZBBS-HOME-464).
	want := insideChangedWireDTO{ID: "john", Inside: true, InsideStructureID: "tavern", X: 12, Y: 34}
	if d != want {
		t.Errorf("inside_changed payload = %+v, want %+v", d, want)
	}
}

// TestTranslateEvent_InsideChangedOutdoors covers the leave case (the Finding-6
// fix): an empty InsideStructureID maps to inside=false — the bool the client
// reads to un-hide / drop the stand offset and let the sprite walk away — with
// the structure id omitted from the wire (the client reads a missing value as "").
func TestTranslateEvent_InsideChangedOutdoors(t *testing.T) {
	frame, ok := TranslateEvent(&sim.ActorInsideChanged{
		ActorID:           "john",
		InsideStructureID: "",
	})
	if !ok {
		t.Fatal("ActorInsideChanged should translate")
	}
	d := frame.Data.(insideChangedWireDTO)
	want := insideChangedWireDTO{ID: "john", Inside: false, InsideStructureID: ""}
	if d != want {
		t.Errorf("inside_changed payload = %+v, want %+v", d, want)
	}
}

// TestTranslateEvent_InsideChangedWireOmitsStructureOutdoors verifies the
// MARSHALED npc_inside_changed frame: inside is always present, and
// inside_structure_id is omitted when outdoors (the contract relies on the
// omitempty tag — a struct type-assertion wouldn't catch a tag/remarshal
// regression). code_review follow-up.
func TestTranslateEvent_InsideChangedWireOmitsStructureOutdoors(t *testing.T) {
	// Outdoors: inside:false present, inside_structure_id absent, x/y present.
	// X:0 proves a zero tile is still sent — omitempty would wrongly drop a real
	// edge-of-grid coordinate (ZBBS-HOME-464).
	outFrame, _ := TranslateEvent(&sim.ActorInsideChanged{ActorID: "john", InsideStructureID: "", X: 0, Y: 5})
	out, err := json.Marshal(outFrame.Data)
	if err != nil {
		t.Fatalf("marshal outdoors: %v", err)
	}
	if got := string(out); !strings.Contains(got, `"inside":false`) || strings.Contains(got, "inside_structure_id") {
		t.Errorf("outdoors frame should carry \"inside\":false and omit inside_structure_id; got %s", got)
	}
	if got := string(out); !strings.Contains(got, `"x":0`) || !strings.Contains(got, `"y":5`) {
		t.Errorf("outdoors frame should carry x/y (including a zero tile); got %s", got)
	}
	// Inside: inside:true + the structure id present.
	inFrame, _ := TranslateEvent(&sim.ActorInsideChanged{ActorID: "john", InsideStructureID: "tavern"})
	in, err := json.Marshal(inFrame.Data)
	if err != nil {
		t.Fatalf("marshal inside: %v", err)
	}
	if got := string(in); !strings.Contains(got, `"inside":true`) || !strings.Contains(got, `"inside_structure_id":"tavern"`) {
		t.Errorf("inside frame should carry \"inside\":true + structure id; got %s", got)
	}
}

func TestTranslateEvent_MoveStopped(t *testing.T) {
	frame, ok := TranslateEvent(&sim.ActorMoveStopped{
		ActorID:           "hannah",
		Position:          sim.Position{X: 5, Y: 6},
		Reason:            sim.MoveStoppedBlocked,
		MovementAttemptID: 7,
	})
	if !ok {
		t.Fatal("ActorMoveStopped should translate")
	}
	if frame.Type != "npc_move_stopped" {
		t.Fatalf("type = %q, want npc_move_stopped", frame.Type)
	}
	d := frame.Data.(moveStoppedWireDTO)
	want := moveStoppedWireDTO{ID: "hannah", X: 5, Y: 6, Reason: "blocked", AttemptID: 7}
	if d != want {
		t.Errorf("stopped payload = %+v, want %+v", d, want)
	}
}

func TestTranslateEvent_Spoke(t *testing.T) {
	at := time.Date(1692, 5, 14, 12, 30, 0, 0, time.FixedZone("local", -4*3600))
	frame, ok := TranslateEvent(&sim.Spoke{
		SpeakerID:    "hannah",
		HuddleID:     "huddle-1",
		RecipientIDs: []sim.ActorID{"bram", "ezekiel"},
		Text:         "Good evening.",
		At:           at,
	})
	if !ok {
		t.Fatal("Spoke should translate")
	}
	if frame.Type != "npc_spoke" {
		t.Fatalf("type = %q, want npc_spoke", frame.Type)
	}
	d, isType := frame.Data.(spokeWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want spokeWireDTO", frame.Data)
	}
	if d.ID != "hannah" || d.HuddleID != "huddle-1" || d.Text != "Good evening." {
		t.Errorf("spoke scalar fields = %+v", d)
	}
	if !reflect.DeepEqual(d.RecipientIDs, []string{"bram", "ezekiel"}) {
		t.Errorf("recipients = %+v, want [bram ezekiel]", d.RecipientIDs)
	}
	if d.At != at.UTC().Format(time.RFC3339) {
		t.Errorf("at = %q, want %q", d.At, at.UTC().Format(time.RFC3339))
	}

	// ZBBS-HOME-437: PC bystanders merge into the frame's recipient_ids (the
	// client's render-audience check) after the huddle members. The hub
	// broadcasts every frame to every client; this merged list is what lets a
	// non-member PC's talk panel overhear the line.
	frame2, ok2 := TranslateEvent(&sim.Spoke{
		SpeakerID:      "hannah",
		HuddleID:       "huddle-1",
		RecipientIDs:   []sim.ActorID{"bram", "ezekiel"},
		PCBystanderIDs: []sim.ActorID{"pc-1"},
		Text:           "Good evening.",
		At:             at,
	})
	if !ok2 {
		t.Fatal("Spoke with bystanders should translate")
	}
	d2 := frame2.Data.(spokeWireDTO)
	if !reflect.DeepEqual(d2.RecipientIDs, []string{"bram", "ezekiel", "pc-1"}) {
		t.Errorf("recipients with bystander = %+v, want [bram ezekiel pc-1]", d2.RecipientIDs)
	}

	// recipient_ids stays a SET: an id appearing in both lists (can't happen
	// from pcBystanders, but the translator defines the wire contract) must
	// not duplicate (code_review).
	frame3, _ := TranslateEvent(&sim.Spoke{
		SpeakerID:      "hannah",
		HuddleID:       "huddle-1",
		RecipientIDs:   []sim.ActorID{"bram", "pc-1"},
		PCBystanderIDs: []sim.ActorID{"pc-1", "pc-2"},
		Text:           "Good evening.",
		At:             at,
	})
	d3 := frame3.Data.(spokeWireDTO)
	if !reflect.DeepEqual(d3.RecipientIDs, []string{"bram", "pc-1", "pc-2"}) {
		t.Errorf("recipients with overlap = %+v, want [bram pc-1 pc-2] (deduped)", d3.RecipientIDs)
	}
	// SpeechID aliases the event's EventID, which is 0 until World.emit stamps
	// it. This event was constructed directly (never emitted), so 0 is expected
	// here; the live path stamps it via emit. Asserted so a mapping change is caught.
	if d.SpeechID != 0 {
		t.Errorf("speech_id = %d, want 0 for an un-emitted event", d.SpeechID)
	}
}

// TestTranslateEvent_SpokeEmptyHuddle: speaking to no one still translates (a
// valid v2 state). Asserts the WIRE shape (marshal-level), since omitempty only
// applies during marshaling — checking the typed DTO wouldn't catch a contract
// regression: huddle_id must be absent, recipient_ids must be [] (not null).
func TestTranslateEvent_SpokeEmptyHuddle(t *testing.T) {
	frame, ok := TranslateEvent(&sim.Spoke{SpeakerID: "bram", Text: "Anyone here?"})
	if !ok {
		t.Fatal("Spoke with empty huddle should still translate")
	}
	b, err := json.Marshal(frame.Data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if bytes.Contains(b, []byte(`"huddle_id"`)) {
		t.Errorf("huddle_id should be omitted for empty huddle: %s", b)
	}
	if !bytes.Contains(b, []byte(`"recipient_ids":[]`)) {
		t.Errorf("recipient_ids should marshal as [], got: %s", b)
	}
}

func TestTranslateEvent_PhaseApplied(t *testing.T) {
	frame, ok := TranslateEvent(&sim.PhaseApplied{From: sim.PhaseDay, To: sim.PhaseNight})
	if !ok {
		t.Fatal("PhaseApplied should translate")
	}
	if frame.Type != "world_phase_changed" {
		t.Fatalf("type = %q, want world_phase_changed", frame.Type)
	}
	d, isType := frame.Data.(phaseChangedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want phaseChangedWireDTO", frame.Data)
	}
	if d.Phase != "night" {
		t.Errorf("phase = %q, want night", d.Phase)
	}
	if d.Forced {
		t.Error("scheduled transition should not carry forced")
	}
}

// TestTranslateEvent_PhaseAppliedForced: an operator force-phase rides the
// frame as forced=true so the client can answer with a short tween instead of
// the hour-long sunset pace (LLM-578).
func TestTranslateEvent_PhaseAppliedForced(t *testing.T) {
	frame, ok := TranslateEvent(&sim.PhaseApplied{From: sim.PhaseDay, To: sim.PhaseNight, Forced: true})
	if !ok {
		t.Fatal("forced PhaseApplied should translate")
	}
	d := frame.Data.(phaseChangedWireDTO)
	if !d.Forced {
		t.Error("forced transition should carry forced=true")
	}
}

// TestTranslateEvent_PhaseAppliedIdempotent: an admin force-phase to the current
// phase emits with From == To and still translates (the client treats it as a
// harmless no-op set).
func TestTranslateEvent_PhaseAppliedIdempotent(t *testing.T) {
	frame, ok := TranslateEvent(&sim.PhaseApplied{From: sim.PhaseDay, To: sim.PhaseDay})
	if !ok {
		t.Fatal("idempotent PhaseApplied should still translate")
	}
	if d := frame.Data.(phaseChangedWireDTO); d.Phase != "day" {
		t.Errorf("phase = %q, want day", d.Phase)
	}
}

func TestTranslateEvent_VillageObjectStateChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.VillageObjectStateChanged{
		ObjectID:  "lamp-3",
		FromState: "unlit",
		ToState:   "lit",
	})
	if !ok {
		t.Fatal("VillageObjectStateChanged should translate")
	}
	if frame.Type != "object_state_changed" {
		t.Fatalf("type = %q, want object_state_changed", frame.Type)
	}
	d, isType := frame.Data.(objectStateChangedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want objectStateChangedWireDTO", frame.Data)
	}
	if d.ID != "lamp-3" || d.State != "lit" {
		t.Errorf("object state fields = %+v, want {lamp-3 lit}", d)
	}
}

func TestTranslateEvent_NPCDormancyChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.NPCDormancyChanged{ActorID: "ezekiel", State: "sleeping"})
	if !ok {
		t.Fatal("NPCDormancyChanged should translate")
	}
	if frame.Type != "npc_dormancy_changed" {
		t.Fatalf("type = %q, want npc_dormancy_changed", frame.Type)
	}
	d, isType := frame.Data.(npcDormancyChangedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want npcDormancyChangedWireDTO", frame.Data)
	}
	if d.ID != "ezekiel" || d.State != "sleeping" {
		t.Errorf("dormancy fields = %+v, want {ezekiel sleeping}", d)
	}
}

func TestTranslateEvent_NPCCoinsChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.NPCCoinsChanged{ActorID: "prudence", Coins: 247})
	if !ok {
		t.Fatal("NPCCoinsChanged should translate")
	}
	if frame.Type != "npc_coins_changed" {
		t.Fatalf("type = %q, want npc_coins_changed", frame.Type)
	}
	d, isType := frame.Data.(npcCoinsChangedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want npcCoinsChangedWireDTO", frame.Data)
	}
	if d.ID != "prudence" || d.Coins != 247 {
		t.Errorf("coins fields = %+v, want {prudence 247}", d)
	}
}

// LLM-250 — the promotion frame carries the id and nothing else; display_name and
// tags stay off the wire so the client can't mistake the STRUCTURE's name for the
// village object's own display_name override.
func TestTranslateEvent_VillageObjectPromotedToStructure(t *testing.T) {
	frame, ok := TranslateEvent(&sim.VillageObjectPromotedToStructure{
		ObjectID:    "mill",
		DisplayName: "Mill",
		Tags:        []string{"business"},
	})
	if !ok {
		t.Fatal("VillageObjectPromotedToStructure should translate")
	}
	if frame.Type != "object_promoted_to_structure" {
		t.Fatalf("type = %q, want object_promoted_to_structure", frame.Type)
	}
	d, isType := frame.Data.(objectPromotedToStructureWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want objectPromotedToStructureWireDTO", frame.Data)
	}
	// The payload must marshal to exactly {"id": ...}. A display_name or tags key
	// leaking onto the wire would hand the client a field it would be wrong to apply.
	blob, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got, want := string(blob), `{"id":"mill"}`; got != want {
		t.Errorf("payload = %s, want %s", got, want)
	}
}

func TestTranslateEvent_VillageObjectDisplayNameChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.VillageObjectDisplayNameChanged{
		ObjectID:    "tavern",
		DisplayName: "The Crow's Nest",
	})
	if !ok {
		t.Fatal("VillageObjectDisplayNameChanged should translate")
	}
	if frame.Type != "object_display_name_changed" {
		t.Fatalf("type = %q, want object_display_name_changed", frame.Type)
	}
	d, isType := frame.Data.(objectDisplayNameChangedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want objectDisplayNameChangedWireDTO", frame.Data)
	}
	if d.ID != "tavern" || d.DisplayName != "The Crow's Nest" {
		t.Errorf("display-name fields = %+v, want {tavern The Crow's Nest}", d)
	}
}

func TestTranslateEvent_VillageObjectTagsUpdated(t *testing.T) {
	frame, ok := TranslateEvent(&sim.VillageObjectTagsUpdated{
		ObjectID: "tavern",
		Tags:     []string{"vendor", "innkeeper"},
	})
	if !ok {
		t.Fatal("VillageObjectTagsUpdated should translate")
	}
	if frame.Type != "village_object_tags_updated" {
		t.Fatalf("type = %q, want village_object_tags_updated", frame.Type)
	}
	d, isType := frame.Data.(objectTagsUpdatedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want objectTagsUpdatedWireDTO", frame.Data)
	}
	if d.ID != "tavern" || len(d.Tags) != 2 || d.Tags[0] != "vendor" || d.Tags[1] != "innkeeper" {
		t.Errorf("tags fields = %+v, want {tavern [vendor innkeeper]}", d)
	}
}

// TestTranslateEvent_VillageObjectTagsUpdated_NilIsEmptyArray pins the
// "always an array, never null" wire contract: a nil tag set (last tag removed)
// must marshal as [] so the client tag handler doesn't choke on a JSON null.
func TestTranslateEvent_VillageObjectTagsUpdated_NilIsEmptyArray(t *testing.T) {
	frame, ok := TranslateEvent(&sim.VillageObjectTagsUpdated{ObjectID: "tavern", Tags: nil})
	if !ok {
		t.Fatal("VillageObjectTagsUpdated should translate")
	}
	d := frame.Data.(objectTagsUpdatedWireDTO)
	if d.Tags == nil {
		t.Fatal("Tags is nil; want a non-nil empty slice so it marshals as []")
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(b), `"tags":[]`) {
		t.Errorf("marshaled = %s, want tags as []", b)
	}
}

func TestTranslateEvent_VillageObjectLoiterOffsetChanged(t *testing.T) {
	x, y := 4, -3
	frame, ok := TranslateEvent(&sim.VillageObjectLoiterOffsetChanged{
		ObjectID:               "bench-1",
		LoiterOffsetX:          &x,
		LoiterOffsetY:          &y,
		EffectiveLoiterOffsetX: 4,
		EffectiveLoiterOffsetY: -3,
	})
	if !ok {
		t.Fatal("VillageObjectLoiterOffsetChanged should translate")
	}
	if frame.Type != "object_loiter_offset_changed" {
		t.Fatalf("type = %q, want object_loiter_offset_changed", frame.Type)
	}
	d, isType := frame.Data.(objectLoiterOffsetChangedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want objectLoiterOffsetChangedWireDTO", frame.Data)
	}
	if d.ID != "bench-1" || d.LoiterOffsetX == nil || *d.LoiterOffsetX != 4 ||
		d.EffectiveLoiterOffsetX != 4 || d.EffectiveLoiterOffsetY != -3 {
		t.Errorf("loiter payload = %+v, want bench-1 raw(4,-3) eff(4,-3)", d)
	}
}

// TestTranslateEvent_VillageObjectLoiterOffsetChanged_ClearedIsNull pins that a
// cleared override (nil raw) marshals loiter_offset_x/y as JSON null (so the
// editor can tell "cleared" from absent) while effective still carries the
// fallback value.
func TestTranslateEvent_VillageObjectLoiterOffsetChanged_ClearedIsNull(t *testing.T) {
	frame, ok := TranslateEvent(&sim.VillageObjectLoiterOffsetChanged{
		ObjectID:               "bench-1",
		LoiterOffsetX:          nil,
		LoiterOffsetY:          nil,
		EffectiveLoiterOffsetX: 0,
		EffectiveLoiterOffsetY: 2,
	})
	if !ok {
		t.Fatal("VillageObjectLoiterOffsetChanged should translate")
	}
	b, err := json.Marshal(frame.Data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(b), `"loiter_offset_x":null`) || !strings.Contains(string(b), `"effective_loiter_offset_y":2`) {
		t.Errorf("marshaled = %s, want loiter_offset_x null + effective_loiter_offset_y 2", b)
	}
}

func TestTranslateEvent_PayOffer(t *testing.T) {
	at := time.Date(1692, 5, 14, 12, 30, 0, 0, time.FixedZone("local", -4*3600))
	frame, ok := TranslateEvent(&sim.PayOfferReceived{
		LedgerID:       42,
		BuyerID:        "alice",
		SellerID:       "bob",
		ItemKind:       "stew",
		QtyPerConsumer: 2,
		Goods:          "2 bowls of stew",
		Amount:         5,
		ConsumeNow:     true,
		HuddleID:       "huddle-1",
		SceneID:        "sc1",
		At:             at,
	})
	if !ok {
		t.Fatal("PayOfferReceived should translate")
	}
	if frame.Type != "pay_offer" {
		t.Fatalf("type = %q, want pay_offer", frame.Type)
	}
	d, isType := frame.Data.(payOfferWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want payOfferWireDTO", frame.Data)
	}
	want := payOfferWireDTO{
		LedgerID: 42, BuyerID: "alice", SellerID: "bob", Item: "stew",
		Qty: 2, Goods: "2 bowls of stew", Amount: 5, ConsumeNow: true, HuddleID: "huddle-1", SceneID: "sc1",
		At: at.UTC().Format(time.RFC3339),
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("pay_offer payload = %+v, want %+v", d, want)
	}
}

func TestTranslateEvent_PayCountered(t *testing.T) {
	at := time.Date(1692, 5, 14, 12, 30, 0, 0, time.FixedZone("local", -4*3600))
	frame, ok := TranslateEvent(&sim.PayCountered{
		ParentID:       42,
		BuyerID:        "alice",
		SellerID:       "bob",
		ItemKind:       "stew",
		QtyPerConsumer: 1,
		OriginalAmount: 4,
		CounterAmount:  7,
		Message:        "how about seven",
		HuddleID:       "huddle-1",
		SceneID:        "sc1",
		At:             at,
	})
	if !ok {
		t.Fatal("PayCountered should translate")
	}
	if frame.Type != "pay_countered" {
		t.Fatalf("type = %q, want pay_countered", frame.Type)
	}
	d, isType := frame.Data.(payCounteredWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want payCounteredWireDTO", frame.Data)
	}
	// ledger_id carries the PARENT (countered) entry's id.
	want := payCounteredWireDTO{
		LedgerID: 42, BuyerID: "alice", SellerID: "bob", Item: "stew", Qty: 1,
		OriginalAmount: 4, CounterAmount: 7, Message: "how about seven",
		HuddleID: "huddle-1", SceneID: "sc1", At: at.UTC().Format(time.RFC3339),
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("pay_countered payload = %+v, want %+v", d, want)
	}
}

// TestTranslateEvent_SeveralGoods: the three pay frames carry every good of an
// offer for several (LLM-1316), and the plain words the talk log prints.
func TestTranslateEvent_SeveralGoods(t *testing.T) {
	lines := []sim.QuoteLine{{ItemKind: "flour", Qty: 5}, {ItemKind: "meat", Qty: 2}}
	const goods = "5 sacks of flour and 2 cuts of meat"
	for _, evt := range []sim.Event{
		&sim.PayOfferReceived{LedgerID: 1, Lines: lines, Goods: goods, Amount: 52},
		&sim.PayCountered{ParentID: 1, Lines: lines, Goods: goods, CounterAmount: 60},
		&sim.PayWithItemResolved{LedgerID: 1, Lines: lines, Goods: goods, TerminalState: sim.PayTerminalStateAccepted},
	} {
		frame, ok := TranslateEvent(evt)
		if !ok {
			t.Fatalf("%T should translate", evt)
		}
		raw, err := json.Marshal(frame.Data)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`"lines":[{"item":"flour","qty":5},{"item":"meat","qty":2}]`, `"goods":"` + goods + `"`} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s frame %s lacks %s", frame.Type, raw, want)
			}
		}
	}
}

func TestTranslateEvent_PayResolved(t *testing.T) {
	at := time.Date(1692, 5, 14, 12, 30, 0, 0, time.FixedZone("local", -4*3600))
	frame, ok := TranslateEvent(&sim.PayWithItemResolved{
		LedgerID:       42,
		BuyerID:        "alice",
		SellerID:       "bob",
		ItemKind:       "stew",
		QtyPerConsumer: 1,
		Goods:          "a bowl of stew",
		Amount:         4,
		TerminalState:  sim.PayTerminalStateDeclined,
		Message:        "not today",
		HuddleID:       "huddle-1",
		SceneID:        "sc1",
		At:             at,
	})
	if !ok {
		t.Fatal("PayWithItemResolved should translate")
	}
	if frame.Type != "pay_resolved" {
		t.Fatalf("type = %q, want pay_resolved", frame.Type)
	}
	d, isType := frame.Data.(payResolvedWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want payResolvedWireDTO", frame.Data)
	}
	want := payResolvedWireDTO{
		LedgerID: 42, BuyerID: "alice", SellerID: "bob", Item: "stew", Qty: 1, Goods: "a bowl of stew", Amount: 4,
		TerminalState: string(sim.PayTerminalStateDeclined), Message: "not today",
		HuddleID: "huddle-1", SceneID: "sc1", At: at.UTC().Format(time.RFC3339),
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("pay_resolved payload = %+v, want %+v", d, want)
	}
}

// LLM-770: a bundle (a quote-take of several lines) has no single item; its
// lines reach the wire so the room window can hand every good over. A
// single-item sale carries none.
func TestTranslateEvent_PayResolvedCarriesBundleLines(t *testing.T) {
	frame, ok := TranslateEvent(&sim.PayWithItemResolved{
		BuyerID: "wendy", SellerID: "john", Amount: 3, ConsumeNow: true,
		TerminalState: sim.PayTerminalStateAccepted,
		Lines:         []sim.QuoteLine{{ItemKind: "raspberries", Qty: 1}, {ItemKind: "ale", Qty: 2}},
	})
	if !ok {
		t.Fatal("PayWithItemResolved should translate")
	}
	d := frame.Data.(payResolvedWireDTO)
	want := []payLineWireDTO{{Item: "raspberries", Qty: 1}, {Item: "ale", Qty: 2}}
	if d.Item != "" || !reflect.DeepEqual(d.Lines, want) {
		t.Errorf("bundle: item = %q, lines = %+v; want empty item, lines %+v", d.Item, d.Lines, want)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"lines":[{"item":"raspberries","qty":1},{"item":"ale","qty":2}]`) {
		t.Errorf("bundle wire = %s, want its lines", raw)
	}

	frame, _ = TranslateEvent(&sim.PayWithItemResolved{
		BuyerID: "wendy", SellerID: "john", ItemKind: "ale", QtyPerConsumer: 1,
		TerminalState: sim.PayTerminalStateAccepted,
	})
	raw, _ = json.Marshal(frame.Data)
	if strings.Contains(string(raw), `"lines"`) {
		t.Errorf("single-item wire = %s, want no lines", raw)
	}
}

// LLM-758: the eat-here flag reaches the wire, so the room window can tell a
// meal eaten at the table from a good carried home.
func TestTranslateEvent_PayResolvedCarriesConsumeNow(t *testing.T) {
	for _, consumeNow := range []bool{true, false} {
		frame, ok := TranslateEvent(&sim.PayWithItemResolved{
			BuyerID: "alice", SellerID: "bob", ItemKind: "ale", QtyPerConsumer: 1,
			ConsumeNow: consumeNow, TerminalState: sim.PayTerminalStateAccepted,
		})
		if !ok {
			t.Fatal("PayWithItemResolved should translate")
		}
		if d := frame.Data.(payResolvedWireDTO); d.ConsumeNow != consumeNow {
			t.Errorf("consume_now = %v, want %v", d.ConsumeNow, consumeNow)
		}
	}
}

func TestTranslateEvent_DwellStartedIsMealStarted(t *testing.T) {
	at := time.Date(1692, 5, 14, 12, 30, 0, 0, time.FixedZone("local", -4*3600))
	ticks := 8
	frame, ok := TranslateEvent(&sim.DwellStarted{
		ActorID:     "alice",
		Kind:        "stew",
		StructureID: "tavern",
		Credits: []sim.DwellCreditSnapshot{
			{Attribute: "hunger", DwellDelta: -1, PeriodMinutes: 2, RemainingTicks: &ticks},
			{Attribute: "tiredness", DwellDelta: -1, PeriodMinutes: 2, RemainingTicks: &ticks},
		},
		At: at,
	})
	if !ok {
		t.Fatal("DwellStarted should translate")
	}
	if frame.Type != "npc_meal_started" {
		t.Fatalf("type = %q, want npc_meal_started", frame.Type)
	}
	want := mealStartedWireDTO{ID: "alice", Item: "stew", StructureID: "tavern", Credits: 2,
		At: at.UTC().Format(time.RFC3339)}
	if d := frame.Data.(mealStartedWireDTO); d != want {
		t.Errorf("npc_meal_started payload = %+v, want %+v", d, want)
	}
}

func TestTranslateEvent_ItemDwellEndedIsMealEnded(t *testing.T) {
	at := time.Date(1692, 5, 14, 12, 46, 0, 0, time.UTC)
	frame, ok := TranslateEvent(&sim.DwellEnded{
		ActorID: "alice", ObjectID: "tavern", Source: sim.DwellSourceItem, Kind: "stew",
		Attribute: "hunger", Reason: sim.DwellEndWalkedAway, At: at,
	})
	if !ok {
		t.Fatal("an item-source DwellEnded should translate")
	}
	if frame.Type != "npc_meal_ended" {
		t.Fatalf("type = %q, want npc_meal_ended", frame.Type)
	}
	want := mealEndedWireDTO{ID: "alice", Item: "stew", StructureID: "tavern", Reason: "walked_away",
		At: at.UTC().Format(time.RFC3339)}
	if d := frame.Data.(mealEndedWireDTO); d != want {
		t.Errorf("npc_meal_ended payload = %+v, want %+v", d, want)
	}
}

// Resting under a tree is an object-source dwell with no dish and no trips to a
// bucket: no frame at either end.
func TestTranslateEvent_RestDwellIsDropped(t *testing.T) {
	for _, evt := range []sim.Event{
		&sim.SourceDwellStarted{ActorID: "alice", ObjectID: "oak", Attribute: "tiredness"},
		&sim.DwellEnded{ActorID: "alice", ObjectID: "oak", Source: sim.DwellSourceObject,
			Attribute: "tiredness", Reason: sim.DwellEndFloorHit},
	} {
		if frame, ok := TranslateEvent(evt); ok {
			t.Errorf("%T for a rest translated to %q, want dropped", evt, frame.Type)
		}
	}
}

// LLM-1569: drinking on at a well is told to the client at both ends.
func TestTranslateEvent_DrinkingAtASource(t *testing.T) {
	at := time.Date(1692, 5, 14, 12, 30, 0, 0, time.FixedZone("local", -4*3600))
	want := drinkingWireDTO{ID: "alice", ObjectID: "well", At: at.UTC().Format(time.RFC3339)}
	for _, tc := range []struct {
		evt  sim.Event
		want string
	}{
		{&sim.SourceDwellStarted{ActorID: "alice", ObjectID: "well", Attribute: "thirst", At: at}, "npc_drinking_started"},
		{&sim.DwellEnded{ActorID: "alice", ObjectID: "well", Source: sim.DwellSourceObject,
			Attribute: "thirst", Reason: sim.DwellEndFloorHit, At: at}, "npc_drinking_ended"},
	} {
		frame, ok := TranslateEvent(tc.evt)
		if !ok || frame.Type != tc.want {
			t.Errorf("%T translated to %q (ok %v), want %q", tc.evt, frame.Type, ok, tc.want)
			continue
		}
		if d := frame.Data.(drinkingWireDTO); d != want {
			t.Errorf("%s payload = %+v, want %+v", frame.Type, d, want)
		}
	}
}

// ZBBS-WORK-420: an instant quote-take fast-path accept carries
// BuyerTookQuote=true through to the wire so the client words it "you took
// their offer" rather than the backwards "they accepted your offer".
func TestTranslateEvent_PayResolved_BuyerTookQuote(t *testing.T) {
	at := time.Date(1692, 5, 14, 12, 30, 0, 0, time.FixedZone("local", -4*3600))
	frame, ok := TranslateEvent(&sim.PayWithItemResolved{
		LedgerID:       7,
		BuyerID:        "alice",
		SellerID:       "bob",
		ItemKind:       "stew",
		QtyPerConsumer: 1,
		Amount:         8,
		TerminalState:  sim.PayTerminalStateAccepted,
		BuyerTookQuote: true,
		HuddleID:       "huddle-1",
		SceneID:        "sc1",
		At:             at,
	})
	if !ok {
		t.Fatal("PayWithItemResolved should translate")
	}
	d := frame.Data.(payResolvedWireDTO)
	if !d.BuyerTookQuote {
		t.Errorf("buyer_took_quote = false, want true (fast-path take)")
	}
	if d.TerminalState != string(sim.PayTerminalStateAccepted) {
		t.Errorf("terminal_state = %q, want accepted", d.TerminalState)
	}
}

func TestTranslateEvent_PCSleepStarted(t *testing.T) {
	at := time.Date(2026, 5, 25, 22, 0, 0, 0, time.UTC)
	wakeAt := at.Add(12 * time.Hour)
	frame, ok := TranslateEvent(&sim.PCSleepStarted{ActorID: "player-1", WakeAt: wakeAt, At: at})
	if !ok {
		t.Fatal("PCSleepStarted should translate")
	}
	if frame.Type != "pc_sleep_started" {
		t.Fatalf("type = %q, want pc_sleep_started", frame.Type)
	}
	d := frame.Data.(pcSleepStartedWireDTO)
	want := pcSleepStartedWireDTO{
		ActorID: "player-1",
		WakeAt:  wakeAt.UTC().Format(time.RFC3339),
		At:      at.UTC().Format(time.RFC3339),
	}
	if d != want {
		t.Errorf("pc_sleep_started payload = %+v, want %+v", d, want)
	}
	// The client reads actor_id + wake_at (event_client.gd) — assert the json
	// keys, not just the struct fields.
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, key := range []string{`"actor_id"`, `"wake_at"`, `"at"`} {
		if !strings.Contains(string(b), key) {
			t.Errorf("pc_sleep_started json missing %s: %s", key, b)
		}
	}
}

func TestTranslateEvent_PCSleepEnded(t *testing.T) {
	at := time.Date(2026, 5, 25, 23, 0, 0, 0, time.UTC)
	frame, ok := TranslateEvent(&sim.PCSleepEnded{ActorID: "player-1", Reason: "manual", At: at})
	if !ok {
		t.Fatal("PCSleepEnded should translate")
	}
	if frame.Type != "pc_sleep_ended" {
		t.Fatalf("type = %q, want pc_sleep_ended", frame.Type)
	}
	d := frame.Data.(pcSleepEndedWireDTO)
	want := pcSleepEndedWireDTO{ActorID: "player-1", Reason: "manual", At: at.UTC().Format(time.RFC3339)}
	if d != want {
		t.Errorf("pc_sleep_ended payload = %+v, want %+v", d, want)
	}
	// The client reads actor_id + reason (event_client.gd).
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, key := range []string{`"actor_id"`, `"reason"`, `"at"`} {
		if !strings.Contains(string(b), key) {
			t.Errorf("pc_sleep_ended json missing %s: %s", key, b)
		}
	}
}

func TestTranslateEvent_PCRelocatedToCommon(t *testing.T) {
	at := time.Date(2026, 5, 25, 11, 0, 0, 0, time.UTC)
	frame, ok := TranslateEvent(&sim.PCRelocatedToCommon{
		ActorID:     "player-1",
		StructureID: "inn",
		Reason:      sim.LodgingReasonCheckout,
		Text:        "Your stay has ended — you head down to the common area.",
		At:          at,
	})
	if !ok {
		t.Fatal("PCRelocatedToCommon should translate")
	}
	if frame.Type != "room_event" {
		t.Fatalf("type = %q, want room_event", frame.Type)
	}
	d, isType := frame.Data.(roomEventWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want roomEventWireDTO", frame.Data)
	}
	want := roomEventWireDTO{
		ActorID:     "player-1",
		ActorName:   "",
		Kind:        sim.LodgingReasonCheckout,
		Text:        "Your stay has ended — you head down to the common area.",
		Private:     true,
		StructureID: "inn",
		At:          at.UTC().Format(time.RFC3339),
	}
	if d != want {
		t.Errorf("room_event payload = %+v, want %+v", d, want)
	}
	// The client's _on_room_event matches private events by actor_id and reads
	// text/structure_id (world.gd / talk_panel.gd) — assert the exact keys + that
	// private marshals true (a missing/false private would drop the narration).
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, key := range []string{`"actor_id"`, `"actor_name"`, `"kind"`, `"text"`, `"private":true`, `"structure_id"`, `"at"`} {
		if !strings.Contains(string(b), key) {
			t.Errorf("room_event json missing %s: %s", key, b)
		}
	}
}

// TestTranslateEvent_PCRelocatedToCommonEmptyTextDropped covers the empty-text
// guard: a relocation with no narration line is dropped, never sent as a blank
// room_event the client would discard anyway.
func TestTranslateEvent_PCRelocatedToCommonEmptyTextDropped(t *testing.T) {
	_, ok := TranslateEvent(&sim.PCRelocatedToCommon{
		ActorID:     "player-1",
		StructureID: "inn",
		Reason:      sim.LodgingReasonCheckout,
		Text:        "",
		At:          time.Now().UTC(),
	})
	if ok {
		t.Error("PCRelocatedToCommon with empty Text should be dropped, not translated")
	}
}

// TestTranslateEvent_ActorArrivalNarrated (ZBBS-WORK-422): a peer arrival renders
// as a NON-private, structure-scoped room_event so the talk panel surfaces it to
// co-present PCs as a narration line.
func TestTranslateEvent_ActorArrivalNarrated(t *testing.T) {
	at := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	frame, ok := TranslateEvent(&sim.ActorArrivalNarrated{
		ActorID:     "ezekiel",
		ActorName:   "Ezekiel Cheever",
		StructureID: "tavern",
		Text:        "Ezekiel Cheever arrives at the Tavern.",
		At:          at,
	})
	if !ok {
		t.Fatal("ActorArrivalNarrated should translate")
	}
	if frame.Type != "room_event" {
		t.Fatalf("type = %q, want room_event", frame.Type)
	}
	d, isType := frame.Data.(roomEventWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want roomEventWireDTO", frame.Data)
	}
	want := roomEventWireDTO{
		ActorID:     "ezekiel",
		ActorName:   "Ezekiel Cheever",
		Kind:        "peer_arrival",
		Text:        "Ezekiel Cheever arrives at the Tavern.",
		Private:     false,
		StructureID: "tavern",
		At:          at.UTC().Format(time.RFC3339),
	}
	if d != want {
		t.Errorf("room_event payload = %+v, want %+v", d, want)
	}
	// private MUST marshal false: a true would route this through the client's
	// actor_id-scoped private path and never reach co-present peers.
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, key := range []string{`"actor_name":"Ezekiel Cheever"`, `"kind":"peer_arrival"`, `"private":false`, `"structure_id":"tavern"`} {
		if !strings.Contains(string(b), key) {
			t.Errorf("room_event json missing %s: %s", key, b)
		}
	}
}

// TestTranslateEvent_ActorDepartureNarrated: the departure twin renders as the same
// NON-private, structure-scoped room_event (kind "peer_departure") so the talk panel
// surfaces a peer leaving to co-present PCs as a narration line.
func TestTranslateEvent_ActorDepartureNarrated(t *testing.T) {
	at := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	frame, ok := TranslateEvent(&sim.ActorDepartureNarrated{
		ActorID:     "ezekiel",
		ActorName:   "Ezekiel Cheever",
		StructureID: "tavern",
		Text:        "Ezekiel Cheever leaves the Tavern.",
		At:          at,
	})
	if !ok {
		t.Fatal("ActorDepartureNarrated should translate")
	}
	if frame.Type != "room_event" {
		t.Fatalf("type = %q, want room_event", frame.Type)
	}
	d, isType := frame.Data.(roomEventWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want roomEventWireDTO", frame.Data)
	}
	want := roomEventWireDTO{
		ActorID:     "ezekiel",
		ActorName:   "Ezekiel Cheever",
		Kind:        "peer_departure",
		Text:        "Ezekiel Cheever leaves the Tavern.",
		Private:     false,
		StructureID: "tavern",
		At:          at.UTC().Format(time.RFC3339),
	}
	if d != want {
		t.Errorf("room_event payload = %+v, want %+v", d, want)
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, key := range []string{`"actor_name":"Ezekiel Cheever"`, `"kind":"peer_departure"`, `"private":false`, `"structure_id":"tavern"`} {
		if !strings.Contains(string(b), key) {
			t.Errorf("room_event json missing %s: %s", key, b)
		}
	}
}

// TestTranslateEvent_UnmappedDropped covers the default case: per-tile
// ActorMoved is engine-internal and must not reach the client.
func TestTranslateEvent_UnmappedDropped(t *testing.T) {
	if _, ok := TranslateEvent(&sim.ActorMoved{ActorID: "hannah"}); ok {
		t.Error("ActorMoved should be dropped (engine-internal), not translated")
	}
}

// TestTranslateEvent_SceneQuoteCreated: a posted quote tells the client whom it is
// for and nothing of its terms; the Pay box reads those from /pc/quotes (LLM-1499).
func TestTranslateEvent_SceneQuoteCreated(t *testing.T) {
	at := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	for _, target := range []sim.ActorID{"jefferey", ""} {
		frame, ok := TranslateEvent(&sim.SceneQuoteCreated{
			QuoteID:     7,
			SceneID:     "sc1",
			SellerID:    "josiah",
			TargetBuyer: target,
			HuddleID:    "h1",
			Lines:       []sim.QuoteLine{{ItemKind: "Bread", Qty: 1}},
			Amount:      1,
			At:          at,
		})
		if !ok || frame.Type != "quote_posted" {
			t.Fatalf("target %q: frame = %+v, ok = %v, want a quote_posted frame", target, frame, ok)
		}
		want := quotePostedWireDTO{QuoteID: 7, SellerID: "josiah", TargetBuyerID: string(target), HuddleID: "h1", At: "2026-12-23T12:00:00Z"}
		if frame.Data != want {
			t.Errorf("target %q: data = %+v, want %+v", target, frame.Data, want)
		}
	}
}

// TestTranslateEvent_SpokeWithMentions — ZBBS-WORK-400: commit-time-filtered
// mentions ride the npc_spoke frame on the same fields the scene_quote frame
// uses. A price of 0 means "no price named": the item appears in mentions
// but gets no mention_prices row.
func TestTranslateEvent_SpokeWithMentions(t *testing.T) {
	frame, ok := TranslateEvent(&sim.Spoke{
		SpeakerID:    "john",
		HuddleID:     "huddle-1",
		RecipientIDs: []sim.ActorID{"pc"},
		Text:         "Stew tonight, three coins. Bread as well.",
		At:           time.Date(2026, 6, 11, 18, 0, 0, 0, time.UTC),
		Mentions: []sim.SpeakMention{
			{Item: "stew", Price: 3},
			{Item: "bread", Price: 0},
		},
	})
	if !ok {
		t.Fatal("Spoke should translate")
	}
	d, isType := frame.Data.(spokeWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want spokeWireDTO", frame.Data)
	}
	if !reflect.DeepEqual(d.Mentions, []string{"stew", "bread"}) {
		t.Errorf("mentions = %+v, want [stew bread]", d.Mentions)
	}
	if !reflect.DeepEqual(d.MentionPrices, map[string]int{"stew": 3}) {
		t.Errorf("mention_prices = %+v, want map[stew:3] (price-0 bread omitted)", d.MentionPrices)
	}
}

// TestTranslateEvent_SpokeNoMentions — a mention-less Spoke keeps both wire
// fields nil so omitempty drops them from the frame (the pre-WORK-400 shape).
func TestTranslateEvent_SpokeNoMentions(t *testing.T) {
	frame, ok := TranslateEvent(&sim.Spoke{SpeakerID: "hannah", Text: "Good evening."})
	if !ok {
		t.Fatal("Spoke should translate")
	}
	d := frame.Data.(spokeWireDTO)
	if d.Mentions != nil || d.MentionPrices != nil {
		t.Errorf("mentions/mention_prices = %+v/%+v, want nil/nil", d.Mentions, d.MentionPrices)
	}
}

// TestTranslateEvent_ActorRepairNarrated (LLM-354): a started mend renders as a
// NON-private, structure-scoped room_event so the talk panel surfaces it to
// co-present PCs as a narration line, like the peer arrival/departure lines.
func TestTranslateEvent_ActorRepairNarrated(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	frame, ok := TranslateEvent(&sim.ActorRepairNarrated{
		ActorID:     "josiah",
		ActorName:   "Josiah Thorne",
		StructureID: "general-store",
		Text:        "Josiah Thorne is mending the General Store.",
		At:          at,
	})
	if !ok {
		t.Fatal("ActorRepairNarrated should translate")
	}
	if frame.Type != "room_event" {
		t.Fatalf("type = %q, want room_event", frame.Type)
	}
	d, isType := frame.Data.(roomEventWireDTO)
	if !isType {
		t.Fatalf("data type = %T, want roomEventWireDTO", frame.Data)
	}
	want := roomEventWireDTO{
		ActorID:     "josiah",
		ActorName:   "Josiah Thorne",
		Kind:        "peer_repair",
		Text:        "Josiah Thorne is mending the General Store.",
		Private:     false,
		StructureID: "general-store",
		At:          at.UTC().Format(time.RFC3339),
	}
	if d != want {
		t.Errorf("room_event payload = %+v, want %+v", d, want)
	}
}

// TestTranslateEvent_NPCCreatedVisitor covers the LLM-552 addition: a visitor's
// npc_created frame carries his backing VA slug, so a client that learns him from
// the broadcast holds the same llm_memory_agent his /api/village/agents entry
// reports. The tooltip branches NPC-vs-PC on exactly that meta.
func TestTranslateEvent_NPCCreatedVisitor(t *testing.T) {
	sprite := &sim.Sprite{
		ID: "44444444-5555-6666-7777-888888888888", Name: "Merchant A (v00)",
		Sheet: "/tilesets/npc/merchant_A_v00.png", FrameWidth: 32, FrameHeight: 32,
	}
	frame, ok := TranslateEvent(&sim.NPCCreated{
		ActorID:     "vstr-3bcaba3e",
		DisplayName: "Daniel Holcomb the factor",
		Kind:        sim.KindNPCShared,
		LLMAgent:    sim.VisitorAgentName,
		X:           84,
		Y:           133,
		Facing:      "south",
		Sprite:      sprite,
		At:          time.Now(),
	})
	if !ok {
		t.Fatal("NPCCreated should translate")
	}
	if frame.Type != "npc_created" {
		t.Fatalf("type = %q, want npc_created", frame.Type)
	}
	d, isType := frame.Data.(AgentDTO)
	if !isType {
		t.Fatalf("data type = %T, want AgentDTO", frame.Data)
	}
	if d.ID != "vstr-3bcaba3e" || d.Kind != "npc_shared" || d.LLMAgent != sim.VisitorAgentName {
		t.Errorf("identity fields = %+v", d)
	}
	if d.X != 84 || d.Y != 133 || d.Facing != "south" {
		t.Errorf("placement fields = %+v", d)
	}
	if d.Sprite == nil || d.Sprite.Sheet != sprite.Sheet {
		t.Errorf("sprite = %+v, want the inlined sheet %q", d.Sprite, sprite.Sheet)
	}
}

// TestTranslateEvent_NPCCreatedAdminOmitsAgent pins that the LLM-552 field is
// additive: an admin-created NPC has no VA linked yet, and llm_memory_agent is
// omitempty, so its frame marshals exactly as it did before.
func TestTranslateEvent_NPCCreatedAdminOmitsAgent(t *testing.T) {
	frame, ok := TranslateEvent(&sim.NPCCreated{
		ActorID:     "new-villager",
		DisplayName: "Villager",
		Kind:        sim.KindNPCStateful,
		X:           10,
		Y:           12,
		Facing:      "south",
		Sprite:      &sim.Sprite{ID: "s1", Name: "Chef (v03)", Sheet: "/x.png"},
		At:          time.Now(),
	})
	if !ok {
		t.Fatal("NPCCreated should translate")
	}
	b, err := json.Marshal(frame.Data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if bytes.Contains(b, []byte("llm_memory_agent")) {
		t.Errorf("admin npc_created frame carries llm_memory_agent: %s", b)
	}
}

// TestTranslateEvent_RoomSquares covers LLM-768: the square an actor is placed
// on rides npc_inside_changed as room_square [x, y], and a square change with
// no inside flip (sleep, waking) is npc_room_square_changed — square absent
// when given up.
func TestTranslateEvent_RoomSquares(t *testing.T) {
	sq := &roomlayout.Square{X: 4, Y: 6}
	in, _ := TranslateEvent(&sim.ActorInsideChanged{ActorID: "jeff", InsideStructureID: "tavern", X: 1, Y: 2, RoomSquare: sq})
	b, _ := json.Marshal(in.Data)
	if want := `"room_square":[4,6]`; !strings.Contains(string(b), want) {
		t.Errorf("inside frame %s lacks %s", b, want)
	}
	out, _ := TranslateEvent(&sim.ActorInsideChanged{ActorID: "jeff"})
	b, _ = json.Marshal(out.Data)
	if strings.Contains(string(b), "room_square") {
		t.Errorf("leaving frame %s carries a square", b)
	}
	moved, ok := TranslateEvent(&sim.ActorRoomSquareChanged{ActorID: "silas", StructureID: "tavern", Square: sq})
	if !ok || moved.Type != "npc_room_square_changed" {
		t.Fatalf("square change = %v %v, want npc_room_square_changed", moved.Type, ok)
	}
	b, _ = json.Marshal(moved.Data)
	if want := `{"id":"silas","structure_id":"tavern","square":[4,6]}`; string(b) != want {
		t.Errorf("square frame = %s, want %s", b, want)
	}
	gone, _ := TranslateEvent(&sim.ActorRoomSquareChanged{ActorID: "silas", StructureID: "tavern"})
	b, _ = json.Marshal(gone.Data)
	if want := `{"id":"silas","structure_id":"tavern"}`; string(b) != want {
		t.Errorf("square given up = %s, want %s", b, want)
	}
	walked, _ := TranslateEvent(&sim.ActorRoomSquareChanged{ActorID: "jeff", StructureID: "tavern", Square: sq,
		Path: []roomlayout.Square{{X: 4, Y: 4}, {X: 4, Y: 5}, {X: 4, Y: 6}}})
	b, _ = json.Marshal(walked.Data)
	if want := `{"id":"jeff","structure_id":"tavern","square":[4,6],"path":[[4,4],[4,5],[4,6]]}`; string(b) != want {
		t.Errorf("square walked to = %s, want %s", b, want)
	}
}

// LLM-784: an unanswered knock reaches only the knocking player, as a private
// knock_unanswered room_event naming the house.
func TestTranslateEvent_KnockUnanswered(t *testing.T) {
	frame, ok := TranslateEvent(&sim.KnockUnansweredNarrated{ActorID: "pc", StructureID: "cottage", Text: "You knock, but no one answers."})
	if !ok || frame.Type != "room_event" {
		t.Fatalf("KnockUnansweredNarrated -> %+v %v, want a room_event", frame, ok)
	}
	d := frame.Data.(roomEventWireDTO)
	if d.Kind != "knock_unanswered" || !d.Private || d.ActorID != "pc" || d.ActorName != "" || d.StructureID != "cottage" || d.Text == "" {
		t.Errorf("knock_unanswered frame = %+v", d)
	}
	if _, ok := TranslateEvent(&sim.KnockUnansweredNarrated{ActorID: "pc"}); ok {
		t.Error("an empty line was sent")
	}
}

// LLM-1329: word from the court reaches only the player it is for, wherever they are.
func TestTranslateEvent_CourtNews(t *testing.T) {
	frame, ok := TranslateEvent(&sim.CourtNewsNarrated{ActorID: "pc", Text: "By his order you handed John Ellis 9 coins."})
	if !ok || frame.Type != "room_event" {
		t.Fatalf("CourtNewsNarrated -> %+v %v, want a room_event", frame, ok)
	}
	// The client shows a private line without a name to the player with this id.
	d := frame.Data.(roomEventWireDTO)
	if d.Kind != "court" || !d.Private || d.ActorID != "pc" || d.ActorName != "" || d.StructureID != "" || d.Text != "By his order you handed John Ellis 9 coins." {
		t.Errorf("the frame = %+v", d)
	}
	if _, ok := TranslateEvent(&sim.CourtNewsNarrated{ActorID: "pc"}); ok {
		t.Error("an empty line was sent")
	}
}

// LLM-845: an omen that happens to a player reaches only that player, as a
// private omen room_event with no structure (it may happen outdoors).
func TestTranslateEvent_PCOmenNarrated(t *testing.T) {
	frame, ok := TranslateEvent(&sim.PCOmenNarrated{ActorID: "pc", Kind: sim.OmenFoulWell, Text: sim.OmenWitnessLine(sim.OmenFoulWell, "")})
	if !ok || frame.Type != "room_event" {
		t.Fatalf("PCOmenNarrated -> %+v %v, want a room_event", frame, ok)
	}
	d := frame.Data.(roomEventWireDTO)
	if d.Kind != "omen" || !d.Private || d.ActorID != "pc" || d.ActorName != "" || d.StructureID != "" || d.Text == "" {
		t.Errorf("omen frame = %+v", d)
	}
	if _, ok := TranslateEvent(&sim.PCOmenNarrated{ActorID: "pc"}); ok {
		t.Error("an empty line was sent")
	}
}

// LLM-1520: the frame names who gets the goods when that is not the buyer alone, so
// that the room window serves them and not the one who paid.
func TestTranslateEvent_PayResolved_Receivers(t *testing.T) {
	for name, tc := range map[string]struct {
		consumers []sim.ActorID
		want      string
	}{
		"nobody named":         {nil, ""},
		"the buyer by name":    {[]sim.ActorID{"whitcombe"}, ""},
		"someone else":         {[]sim.ActorID{"jefferey"}, "jefferey"},
		"the buyer and others": {[]sim.ActorID{"whitcombe", "jefferey"}, "whitcombe jefferey"},
	} {
		frame, ok := TranslateEvent(&sim.PayWithItemResolved{
			BuyerID: "whitcombe", SellerID: "john", ItemKind: "water", QtyPerConsumer: 1,
			ConsumerIDs: tc.consumers, TerminalState: sim.PayTerminalStateAccepted, StillToCome: tc.want != "",
		})
		if !ok {
			t.Fatalf("%s: not translated", name)
		}
		if got := strings.Join(frame.Data.(payResolvedWireDTO).ConsumerIDs, " "); got != tc.want {
			t.Errorf("%s: consumer_ids = %q, want %q", name, got, tc.want)
		}
		if got := frame.Data.(payResolvedWireDTO).StillToCome; got != (tc.want != "") {
			t.Errorf("%s: still_to_come = %v, not the event's", name, got)
		}
	}
}
