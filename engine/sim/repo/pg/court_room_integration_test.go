package pg

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
)

// courtLog writes each durable row at once, so a test can read it back.
type courtLog struct{ repo *ActionLogRepo }

func (l courtLog) Append(_ context.Context, row sim.DurableActionLogRow) error {
	l.repo.writeOne(row)
	return nil
}

// TestIntegration_CourtRoom_RestartLeavesNoMagistrate (LLM-1323): the engine saves
// and stops while the Magistrate sits with two villagers. He has no actor row, so a
// save that named him anywhere would fail, or the next start would. It finds no body
// and an ordinary room, and the day of a villager who only listened holds his words.
func TestIntegration_CourtRoom_RestartLeavesNoMagistrate(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	const (
		meeting   = sim.StructureID("019d9dd0-27db-728f-843a-5c9276b340d1")
		asset     = sim.AssetID("55555555-5555-4555-8555-555555555555")
		elizabeth = sim.ActorID("33333333-cccc-4ccc-8ccc-333333333333")
		john      = sim.ActorID("44444444-dddd-4ddd-8ddd-444444444444")
	)
	two := 2
	now := time.Now().UTC().Truncate(time.Microsecond)
	w := checkpointableWorld(repo)
	w.Assets = map[sim.AssetID]*sim.Asset{asset: {ID: asset, Name: "Meeting House", DoorOffsetX: &two, DoorOffsetY: &two}}
	w.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(meeting): {ID: sim.VillageObjectID(meeting), AssetID: asset, DisplayName: "Meeting House", Pos: sim.WorldPos{X: 320, Y: 320}},
	}
	w.Structures = map[sim.StructureID]*sim.Structure{meeting: {ID: meeting, DisplayName: "Meeting House"}}
	w.Actors = map[sim.ActorID]*sim.Actor{
		elizabeth: {ID: elizabeth, DisplayName: "Elizabeth Ellis", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Inventory: map[sim.ItemKind]int{}},
		john:      {ID: john, DisplayName: "John Ellis", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Inventory: map[sim.ItemKind]int{}},
	}
	if _, err := f.Pool.Exec(ctx, `INSERT INTO asset (id, name, category) VALUES ($1, 'Meeting House', 'structure')`, string(asset)); err != nil {
		t.Fatalf("seed asset: %v", err)
	}
	// The villagers' rows, which the log's rows point at.
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (before the court): %v", err)
	}
	log := NewActionLogRepo(f.Pool)
	w.SetActionLogSink(courtLog{log})
	cascade.RegisterActionLog(ctx, w)
	sim.RegisterAcquaintanceSubscriber(w)

	run := func(cmd sim.Command) {
		t.Helper()
		if _, err := cmd.Fn(w); err != nil {
			t.Fatalf("command: %v", err)
		}
	}
	run(sim.EnterCourt(now))
	var look string
	if err := f.Pool.QueryRow(ctx, `SELECT name FROM npc_sprite WHERE id = $1`, string(w.Actors[sim.MagistrateActorID].SpriteID)).Scan(&look); err != nil {
		t.Errorf("the look he borrows is not in the catalog: %v", err)
	}
	for _, id := range []sim.ActorID{elizabeth, john} {
		run(sim.JoinHuddle(id, meeting, "", now))
	}
	run(sim.SayInCourt("The court hears the matter of four shovels.", "", now.Add(time.Second)))
	run(sim.SpeakTo(john, "They were paid for.", "Magistrate", nil, true, now.Add(2*time.Second)))
	run(sim.SayInCourt("The court has heard you.", "John Ellis", now.Add(3*time.Second)))

	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld while the court sits: %v", err)
	}
	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld after a stop while the court sat: %v", err)
	}
	if loaded.Actors[sim.MagistrateActorID] != nil {
		t.Error("the Magistrate is still in the village after a restart")
	}
	for id, h := range loaded.Huddles {
		if _, in := h.Members[sim.MagistrateActorID]; in {
			t.Errorf("he is still part of conversation %s", id)
		}
	}
	if view, err := sim.CourtRoom(now).Fn(loaded); err != nil || view.(sim.CourtRoomView).Sitting {
		t.Errorf("after a restart the court = %+v (%v), want none", view, err)
	}
	for id, a := range loaded.Actors {
		if _, knows := a.Acquaintances[sim.MagistrateName]; knows || a.Relationships[sim.MagistrateActorID] != nil {
			t.Errorf("%s keeps a record of him", id)
		}
	}

	// Elizabeth said nothing at all.
	day, err := log.LoadDayEvents(ctx, elizabeth, now.Add(-time.Hour), now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var heard, words []string
	for _, e := range day {
		if e.Kind == sim.ActionTypeSpoke {
			heard = append(heard, e.Speaker)
			words = append(words, fmt.Sprint(e.Payload["text"]))
		}
	}
	if len(heard) != 3 || heard[0] != "Magistrate" || heard[1] != "John Ellis" || heard[2] != "Magistrate" {
		t.Errorf("Elizabeth's day holds lines by %q, want the Magistrate, John and the Magistrate", heard)
	} else if words[0] != "The court hears the matter of four shovels." || words[2] != "The court has heard you." {
		t.Errorf("she heard %q", words)
	}
}
