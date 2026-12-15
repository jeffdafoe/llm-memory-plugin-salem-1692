package handlers_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/handlers"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// The turn a line gives, through the reactor: while the court sits, only to the
// person it is said to (sim.SpeechListeners).
func TestSpeechReactor_AtCourt(t *testing.T) {
	const meeting = sim.StructureID("019d9dd0-27db-728f-843a-5c9276b340d1")
	two := 2
	repo, _ := mem.NewRepository()
	w := sim.NewWorld(repo)
	w.Assets = map[sim.AssetID]*sim.Asset{"mh": {ID: "mh", DoorOffsetX: &two, DoorOffsetY: &two}}
	w.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(meeting): {ID: sim.VillageObjectID(meeting), AssetID: "mh", Pos: sim.WorldPos{X: 320, Y: 320}},
	}
	w.Structures = map[sim.StructureID]*sim.Structure{meeting: {ID: meeting, DisplayName: "Meeting House"}}
	for _, id := range []sim.ActorID{"john", "elizabeth"} {
		w.Actors[id] = &sim.Actor{ID: id, DisplayName: string(id), Kind: sim.KindNPCStateful, State: sim.StateIdle}
	}
	handlers.RegisterSpeechHandlers(w)
	// Not running: each command is applied here, on the test's own goroutine.
	send := func(cmd sim.Command) {
		t.Helper()
		if _, err := cmd.Fn(w); err != nil {
			t.Fatalf("command: %v", err)
		}
	}
	now := time.Now().UTC()
	send(sim.EnterCourt(now))
	for _, id := range []sim.ActorID{"john", "elizabeth"} {
		send(sim.JoinHuddle(id, meeting, "", now))
	}
	waiting := func(id sim.ActorID) int { return len(w.Actors[id].Warrants) }
	send(sim.SayInCourt("John, the court hears you.", "john", now))
	send(sim.Speak("john", "I have nothing to say to the whole room.", now.Add(time.Second)))
	if waiting("john") != 0 || waiting("elizabeth") != 0 {
		t.Fatalf("turns waiting: John %d, Elizabeth %d, want none", waiting("john"), waiting("elizabeth"))
	}
	send(sim.SpeakTo("john", "Is that not so?", "elizabeth", nil, true, now.Add(2*time.Second)))
	if waiting("elizabeth") != 1 {
		t.Errorf("turns waiting for Elizabeth, who was asked: %d, want 1", waiting("elizabeth"))
	}
}
