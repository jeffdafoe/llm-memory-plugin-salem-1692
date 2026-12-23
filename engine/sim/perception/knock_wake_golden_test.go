package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// knock_wake_golden_test.go — LLM-18. The page of a keeper whom a player's knock got
// out of bed.

const (
	knockHouseID  = sim.StructureID("inn")
	knockKeeperID = sim.ActorID("hannah")
	knockGuestID  = sim.ActorID("jefferey")
	knockHuddleID = sim.HuddleID("inn_door")
)

// knockWakeScenario: Hannah Boggs, who keeps the Inn from 6 to 20, was asleep in it and
// a player whom she does not know stands at the door in her conversation.
func knockWakeScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 2*60 + 10
	published := time.Date(2026, 12, 23, 2, 10, 0, 0, time.UTC)
	doorX, doorY := 0, 1
	assets := map[sim.AssetID]*sim.Asset{
		"red-medium": {ID: "red-medium", Name: "Red House (Medium)", Category: "structure",
			DoorOffsetX: &doorX, DoorOffsetY: &doorY, FootprintLeft: 3, FootprintRight: 3, FootprintTop: 6},
	}
	objects := map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(knockHouseID): {ID: sim.VillageObjectID(knockHouseID), AssetID: "red-medium",
			Pos: sim.WorldPos{X: 20 * 32, Y: 20 * 32}, EntryPolicy: sim.EntryPolicyOpen, DisplayName: "Inn",
			Tags: []string{sim.TagBusiness, "lodging"}},
	}
	pin, ok := sim.ObjectLoiterPin(objects, assets, sim.VillageObjectID(knockHouseID))
	if !ok {
		panic("knockWakeScenario: no loiter pin")
	}
	start, end := 6*60, 20*60
	keeper := &sim.ActorSnapshot{
		Kind: sim.KindNPCStateful, DisplayName: "Hannah Boggs", Role: "innkeeper", State: sim.StateIdle,
		CurrentHuddleID: knockHuddleID, Needs: map[sim.NeedKey]int{"tiredness": 9}, Coins: 40,
		HomeStructureID: knockHouseID, WorkStructureID: knockHouseID, InsideStructureID: knockHouseID,
		ScheduleStartMin: &start, ScheduleEndMin: &end,
		BusinessownerState: &sim.BusinessownerState{},
		UpForKnock: &sim.KnockWake{Structure: knockHouseID, Guest: knockGuestID,
			At: published.Add(-10 * time.Second), Until: published.Add(8 * time.Hour)},
	}
	guest := &sim.ActorSnapshot{
		Kind: sim.KindPC, DisplayName: "Jefferey", State: sim.StateIdle,
		CurrentHuddleID: knockHuddleID, Needs: map[sim.NeedKey]int{}, Pos: pin, LastPCSeenAt: &published, Coins: 30,
	}
	snap := &sim.Snapshot{
		PublishedAt:              published,
		LocalMinuteOfDay:         &now,
		DawnMinute:               6 * 60,
		DuskMinute:               19 * 60,
		DawnDuskMinuteOK:         true,
		LodgingBedtimeMinute:     22 * 60,
		LodgingCheckOutMinute:    11 * 60,
		LodgingDefaultWeeklyRate: 28,
		NeedThresholds:           sim.NeedThresholds{},
		Assets:                   assets,
		VillageObjects:           objects,
		Structures: map[sim.StructureID]*sim.Structure{knockHouseID: {ID: knockHouseID, DisplayName: "Inn", Rooms: []*sim.Room{
			{ID: 1, StructureID: knockHouseID, Kind: sim.RoomKindCommon, Name: "common"},
			{ID: 2, StructureID: knockHouseID, Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
			{ID: 3, StructureID: knockHouseID, Kind: sim.RoomKindPrivate, Name: "bedroom_2"},
			{ID: 4, StructureID: knockHouseID, Kind: sim.RoomKindStaff, Name: "staff"},
		}}},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{knockKeeperID: keeper, knockGuestID: guest},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			knockHuddleID: {ID: knockHuddleID, StructureID: knockHouseID,
				Members: map[sim.ActorID]struct{}{knockKeeperID: {}, knockGuestID: {}}},
		},
	}
	return snap, knockKeeperID, []sim.WarrantMeta{{TriggerActorID: knockGuestID, Reason: sim.BasicWarrantReason{K: sim.WarrantKindHuddlePeerJoined}}}
}

// letRoom gives id a paid room in the house until checkout the next day, as one night
// bought now does.
func letRoom(snap *sim.Snapshot, id sim.ActorID, room sim.RoomID) {
	until := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	if snap.Actors[id] == nil {
		snap.Actors[id] = &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: string(id), State: sim.StateSleeping, InsideStructureID: knockHouseID}
	}
	snap.Actors[id].RoomAccess = map[sim.RoomAccessKey]*sim.RoomAccess{
		{RoomID: room, Source: sim.AccessSourceLedger}: {RoomID: room, Source: sim.AccessSourceLedger, ExpiresAt: &until, Active: true},
	}
}

// knockWakeByDayFull: a keeper with John Ellis's hours (15 to 3), knocked up at 10 in the
// morning, every room taken, by a player he knows.
func knockWakeByDayFull() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, w := knockWakeScenario()
	now, start, end := 10*60, 15*60, 3*60
	snap.LocalMinuteOfDay = &now
	keeper := snap.Actors[id]
	keeper.DisplayName, keeper.Role = "John Ellis", "tavernkeeper"
	keeper.ScheduleStartMin, keeper.ScheduleEndMin = &start, &end
	keeper.Acquaintances = map[string]sim.Acquaintance{"Jefferey": {FirstInteractedAt: snap.PublishedAt.Add(-48 * time.Hour)}}
	snap.Structures[knockHouseID].DisplayName = "Tavern"
	snap.VillageObjects[sim.VillageObjectID(knockHouseID)].DisplayName = "Tavern"
	letRoom(snap, "lodger one", 2)
	letRoom(snap, "lodger two", 3)
	return snap, id, w
}

// knockWakeRoomLet: the guest has bought a room and has come in.
func knockWakeRoomLet() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, w := knockWakeScenario()
	letRoom(snap, knockGuestID, 2)
	snap.Actors[knockGuestID].InsideStructureID = knockHouseID
	return snap, id, w
}

// knockWakeLastRoomSold: the guest has bought the last room and stands at the door still.
func knockWakeLastRoomSold() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, _ := knockWakeScenario()
	letRoom(snap, "lodger one", 2)
	letRoom(snap, knockGuestID, 3)
	return snap, id, nil
}

// knockWakeGuestGone: whoever knocked did not wait.
func knockWakeGuestGone() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, _ := knockWakeScenario()
	snap.Actors[knockGuestID].CurrentHuddleID = ""
	snap.Actors[knockGuestID].Pos = sim.TilePos{X: 200, Y: 200}
	snap.Actors[id].CurrentHuddleID = ""
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{}
	return snap, id, []sim.WarrantMeta{{TriggerActorID: knockGuestID, Reason: sim.BasicWarrantReason{K: sim.WarrantKindHuddlePeerLeft}}}
}

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "keeper_woken_by_knock",
			summary: "LLM-18: a player whom she does not know knocks at the Inn at 2:10 in the night, and Hannah gets up. " +
				"The page names the knock, the hour and the stranger outside, and leaves it to her whether she lets a room.",
			build: knockWakeScenario,
		},
		perceptionScenario{
			name: "keeper_woken_by_knock_by_day_full",
			summary: "LLM-18: the same at the Tavern at 10 in the morning, while John sleeps until he opens at 3, with every " +
				"room taken. There is no bed to offer, and turn_in takes him back to bed by day.",
			build: knockWakeByDayFull,
		},
		perceptionScenario{
			name:    "keeper_woken_by_knock_room_let",
			summary: "LLM-18: the guest has bought a room and come in; nothing is left to do.",
			build:   knockWakeRoomLet,
		},
		perceptionScenario{
			name:    "keeper_woken_by_knock_last_room_sold",
			summary: "LLM-18: the guest has just bought the last room and stands outside still. The house is full, but not for them.",
			build:   knockWakeLastRoomSold,
		},
		perceptionScenario{
			name:    "keeper_woken_by_knock_guest_gone",
			summary: "LLM-18: the player walked off before the keeper's turn.",
			build:   knockWakeGuestGone,
		},
	)
}

// TestKnockWakePageIsOnlyForTheWoken: the same keeper, up without a knock, has no such
// section, and a keeper up for one is not told that the evening draws in.
func TestKnockWakePageIsOnlyForTheWoken(t *testing.T) {
	const heading, evening = "## A knock at the door", "## The evening draws in"
	snap, id, w := knockWakeScenario()
	got := combinedPrompt(Render(Build(snap, id, w), DefaultRenderConfig()))
	if !strings.Contains(got, heading) || strings.Contains(got, evening) {
		t.Errorf("up for a knock: want %q and not %q", heading, evening)
	}
	if strings.Contains(got, "Jefferey") {
		t.Error("the keeper does not know the player, and reads the name")
	}
	if p := Build(snap, id, w); len(p.AtYourDoor) != 0 {
		t.Error("let_in is offered: a guest let in without a room would stay in the common room all night")
	}
	snap.Actors[id].UpForKnock = nil
	got = combinedPrompt(Render(Build(snap, id, w), DefaultRenderConfig()))
	if strings.Contains(got, heading) || !strings.Contains(got, evening) {
		t.Errorf("up without a knock: want %q and not %q", evening, heading)
	}
}

// TestKnockWakeShopReadsShut: nobody's page tells of an open house while its keeper is up
// only for a knock.
func TestKnockWakeShopReadsShut(t *testing.T) {
	snap, id, _ := knockWakeScenario()
	if snapshotKeeperPresent(snap, knockHouseID) || snapshotBusinessTended(snap, knockHouseID) {
		t.Error("the house reads open while its keeper answers a knock")
	}
	snap.Actors[id].UpForKnock = nil
	if !snapshotKeeperPresent(snap, knockHouseID) {
		t.Error("the house reads shut with its keeper up")
	}
}
