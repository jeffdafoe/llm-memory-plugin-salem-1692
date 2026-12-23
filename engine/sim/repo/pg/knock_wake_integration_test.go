package pg

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// knock_wake_integration_test.go — LLM-18 against embedded Postgres: a checkpoint while a
// keeper talks at the door with a guest who knocked, and the start after it. He stands in
// the common room, with work in hand and a break begun, and all of that must give way to
// the sleep he is loaded with.
func TestIntegration_WokenKeeper_LoadsAsleep(t *testing.T) {
	f := newFixture(t)
	repo := NewRepository(f.Pool)
	const (
		keeperID = "019da6b2-7074-7b19-ab19-89b6fc3a29a1"
		guestID  = "44444444-4444-4444-4444-444444444444"
		tavern   = "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
		quarters = sim.RoomID(7)
	)
	now := time.Now().UTC().Truncate(time.Second)
	until, pause := now.Add(5*time.Hour), now.Add(time.Hour)
	const door = sim.HuddleID("hud-00000000000000000000000000000018")
	w := checkpointableWorld(repo)
	w.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{tavern: {ID: tavern, AssetID: sim.AssetID(uuidAssetWell), EntryPolicy: sim.EntryPolicyOpen}}
	w.Structures = map[sim.StructureID]*sim.Structure{tavern: {ID: tavern, DisplayName: "Tavern", Rooms: []*sim.Room{
		{ID: 6, StructureID: tavern, Kind: sim.RoomKindCommon, Name: "common"},
		{ID: quarters, StructureID: tavern, Kind: sim.RoomKindStaff, Name: "keeper_quarters"},
	}}}
	w.Actors = map[sim.ActorID]*sim.Actor{
		keeperID: {ID: keeperID, DisplayName: "John Ellis", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle,
			Inventory: map[sim.ItemKind]int{}, HomeStructureID: tavern, WorkStructureID: tavern, InsideStructureID: tavern,
			CurrentHuddleID: door, RoomSquare: &roomlayout.Square{X: 11, Y: 6}, RoomChore: "wipe_bar", BreakUntil: &pause,
			KnockWake: &sim.KnockWake{Structure: tavern, Room: quarters, Guest: guestID, At: now, Until: until}},
		guestID: {ID: guestID, DisplayName: "Jefferey", Kind: sim.KindPC, LoginUsername: "jeff", State: sim.StateIdle,
			Inventory: map[sim.ItemKind]int{}, CurrentHuddleID: door},
	}
	w.Huddles = map[sim.HuddleID]*sim.Huddle{door: {ID: door, StructureID: tavern, StartedAt: now,
		Members: map[sim.ActorID]struct{}{keeperID: {}, guestID: {}}}}
	if err := SaveWorld(t.Context(), repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}

	loaded, err := LoadWorld(t.Context(), repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	sim.ReformHuddlesOnBoot(loaded, now)
	k := loaded.Actors[keeperID]
	if k.State != sim.StateSleeping || k.SleepingUntil == nil || !k.SleepingUntil.Equal(until) || k.InsideRoomID != quarters {
		t.Errorf("loaded %q until %v in room %d, want asleep until %v in room %d", k.State, k.SleepingUntil, k.InsideRoomID, until, quarters)
	}
	if k.BreakUntil != nil || k.CurrentHuddleID != "" || k.RoomSquare != nil || k.RoomChore != "" || k.KnockWake != nil {
		t.Errorf("he sleeps with a break until %v, in conversation %q, at square %v doing %q, mark %v", k.BreakUntil, k.CurrentHuddleID, k.RoomSquare, k.RoomChore, k.KnockWake)
	}
	// The first look of the sleep ticker, and the last before he would wake.
	for _, at := range []time.Time{now.Add(time.Minute), until.Add(-time.Minute)} {
		loaded.Settings.Location = time.UTC
		if _, err := sim.WakeExpiredNPCSleepers(at).Fn(loaded); err != nil {
			t.Fatal(err)
		}
		if k.SleepingUntil == nil {
			t.Fatalf("awake at %s, want asleep until %s", at, until)
		}
	}
	if _, err := sim.WakeExpiredNPCSleepers(until).Fn(loaded); err != nil {
		t.Fatal(err)
	}
	if k.SleepingUntil != nil {
		t.Error("he sleeps on past his hour")
	}
}
