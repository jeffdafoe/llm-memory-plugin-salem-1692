package sim

import (
	"errors"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// room_go_test.go — LLM-801, LLM-807. The Inn's and the Tavern's upstairs: a
// lodger climbs from the common room to the hall and into their own room;
// nobody else may go up; doors to rooms that are not theirs are refused with
// the right line; upstairs is out of the building's conversation; going to
// bed — by hand or idle — puts them in their bed upstairs, and they wake there.

const (
	upInn    StructureID = "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
	upTavern StructureID = "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9" // LLM-807
)

const (
	upCommon   RoomID = 1
	upBedroom1 RoomID = 11
	upBedroom2 RoomID = 12
	upBedroom3 RoomID = 13
	upBedroom4 RoomID = 14
	upQuarters RoomID = 15
	upHall     RoomID = 16
)

// upstairsWorld: the Inn with its rooms as the live seed has them, the hall
// included, and the actors outdoors.
func upstairsWorld(actors ...*Actor) (*World, *[]Event) {
	return upstairsWorldAt(upInn, actors...)
}

// upstairsWorldAt: upstairsWorld for the Inn or the Tavern, which have the
// same rooms.
func upstairsWorldAt(sid StructureID, actors ...*Actor) (*World, *[]Event) {
	w, events := squareWorld(actors...)
	w.Structures = map[StructureID]*Structure{sid: {ID: sid, DisplayName: upInnNames[sid], Rooms: []*Room{
		{ID: upCommon, StructureID: sid, Kind: RoomKindCommon, Name: "common"},
		{ID: upBedroom1, StructureID: sid, Kind: RoomKindPrivate, Name: "bedroom_1"},
		{ID: upBedroom2, StructureID: sid, Kind: RoomKindPrivate, Name: "bedroom_2"},
		{ID: upBedroom3, StructureID: sid, Kind: RoomKindPrivate, Name: "bedroom_3"},
		{ID: upBedroom4, StructureID: sid, Kind: RoomKindPrivate, Name: "bedroom_4"},
		{ID: upQuarters, StructureID: sid, Kind: RoomKindStaff, Name: "keeper_quarters"},
		{ID: upHall, StructureID: sid, Kind: RoomKindHall, Name: "hall"},
	}}}
	return w, events
}

var upInnNames = map[StructureID]string{upInn: "Inn", upTavern: "Tavern"}

// eachInn runs an upstairs test at the Inn and at the Tavern (LLM-807).
func eachInn(t *testing.T, test func(t *testing.T, sid StructureID)) {
	for _, sid := range []StructureID{upInn, upTavern} {
		t.Run(upInnNames[sid], func(t *testing.T) { test(t, sid) })
	}
}

// upLodger: a player who holds bedroom 2 until `until`, outdoors.
func upLodger(id ActorID, room RoomID, until time.Time) *Actor {
	a := outdoors(id, KindPC)
	a.LoginUsername = string(id)
	a.RoomAccess = map[RoomAccessKey]*RoomAccess{
		{RoomID: room, Source: AccessSourceLedger}: {RoomID: room, Source: AccessSourceLedger, Active: true, ExpiresAt: &until},
	}
	return a
}

func goRoom(t *testing.T, w *World, id ActorID, to string, now time.Time) (RoomGoResult, error) {
	t.Helper()
	res, err := MovePCToRoom(id, to, now).Fn(w)
	if err != nil {
		return RoomGoResult{}, err
	}
	return res.(RoomGoResult), nil
}

func refusedLine(err error) string {
	line, _ := IsRoomRefused(err)
	return line
}

func TestUpstairsPlansParse(t *testing.T) { eachInn(t, upstairsPlansParse) }

func upstairsPlansParse(t *testing.T, sid StructureID) {
	hall := roomlayout.ForRoom(string(sid), "hall")
	if hall == nil || hall.Way("common") == nil {
		t.Fatal("the hall has no plan, or no stairs down")
	}
	for _, name := range []string{"bedroom_1", "bedroom_2", "bedroom_3", "bedroom_4", "keeper_quarters"} {
		if hall.Way(name) == nil {
			t.Errorf("the hall has no door to %s", name)
		}
	}
	for _, name := range []string{"bedroom_1", "bedroom_2", "bedroom_3", "bedroom_4"} {
		room := roomlayout.ForRoom(string(sid), name)
		if room == nil || room.Way("hall") == nil || room.StationFor(roomlayout.UseSleep) == nil || room.StationFor(roomlayout.UseRise) == nil {
			t.Errorf("%s: no plan, or no door, bed or bedside", name)
		}
	}
	if roomlayout.For(string(sid)).Way("hall") == nil {
		t.Error("the common room has no stairs up")
	}
	if roomlayout.ForRoom(string(sid), "keeper_quarters") != nil {
		t.Error("the keeper's quarters have a plan: nobody but the keeper is ever drawn there")
	}
}

func TestLodgerGoesUpstairsAndIntoTheirRoom(t *testing.T) {
	eachInn(t, lodgerGoesUpstairsAndIntoTheirRoom)
}

func lodgerGoesUpstairsAndIntoTheirRoom(t *testing.T, sid StructureID) {
	now := time.Date(2026, 10, 16, 21, 0, 0, 0, time.UTC)
	jeff := upLodger("jeff", upBedroom2, now.Add(24*time.Hour))
	other := upLodger("silas", upBedroom3, now.Add(24*time.Hour))
	other.Kind = KindNPCStateful
	w, events := upstairsWorldAt(sid, jeff, other)
	setActorInsideStructure(w, jeff, sid)

	res, err := goRoom(t, w, "jeff", "hall", now)
	hall := roomlayout.ForRoom(string(sid), "hall")
	if err != nil || res.Room != "hall" || jeff.InsideRoomID != upHall {
		t.Fatalf("up the stairs: %+v %v, room %d", res, err, jeff.InsideRoomID)
	}
	if res.Square == nil || *res.Square != hall.Door.Square {
		t.Errorf("arrived at %v, want the stairhead %v", res.Square, hall.Door.Square)
	}
	last := (*events)[len(*events)-1].(*ActorRoomSquareChanged)
	if last.Room != "hall" || last.Square == nil || *last.Square != hall.Door.Square {
		t.Errorf("the frame says room %q square %v", last.Room, last.Square)
	}

	// Doors that are not theirs — each says why, and which door is (LLM-847).
	for _, c := range []struct{ to, line string }{
		{"bedroom_3", "That room is let to another guest. Yours is number 2."},
		{"bedroom_1", "That room is not yours. Yours is number 2."},
		{"keeper_quarters", roomRefusedKeeper},
	} {
		if _, err := goRoom(t, w, "jeff", c.to, now); refusedLine(err) != c.line {
			t.Errorf("%s: %v, want %q", c.to, err, c.line)
		}
	}
	if jeff.InsideRoomID != upHall {
		t.Fatalf("a refused door moved them to room %d", jeff.InsideRoomID)
	}

	res, err = goRoom(t, w, "jeff", "bedroom_2", now)
	guest := roomlayout.ForRoom(string(sid), "bedroom_2")
	if err != nil || jeff.InsideRoomID != upBedroom2 || res.Square == nil || *res.Square != guest.Door.Square {
		t.Fatalf("into bedroom 2: %+v %v", res, err)
	}
	// A bedroom leads only back to the hall.
	if _, err := goRoom(t, w, "jeff", "common", now); !errors.Is(err, ErrRoomSquareRefused) {
		t.Errorf("bedroom straight to the common room: %v", err)
	}

	res, err = goRoom(t, w, "jeff", "hall", now)
	if err != nil || res.Square == nil || *res.Square != hall.Way("bedroom_2").Square {
		t.Errorf("out of bedroom 2: %+v %v, want their door %v", res, err, hall.Way("bedroom_2").Square)
	}
	res, err = goRoom(t, w, "jeff", "common", now)
	stairFoot := roomlayout.For(string(sid)).Way("hall").Square
	if err != nil || jeff.InsideRoomID != 0 || res.Room != "" || res.Square == nil || *res.Square != stairFoot {
		t.Errorf("down the stairs: %+v %v, room %d, want the stair foot %v", res, err, jeff.InsideRoomID, stairFoot)
	}
}

func TestOnlyGuestsAndTheKeeperGoUpstairs(t *testing.T) { eachInn(t, onlyGuestsAndTheKeeperGoUpstairs) }

func onlyGuestsAndTheKeeperGoUpstairs(t *testing.T, sid StructureID) {
	now := time.Date(2026, 10, 16, 21, 0, 0, 0, time.UTC)
	visitor := outdoors("wendy", KindPC)
	lapsed := upLodger("abe", upBedroom1, now.Add(-time.Hour))
	w, _ := upstairsWorldAt(sid, visitor, lapsed)
	setActorInsideStructure(w, visitor, sid)
	setActorInsideStructure(w, lapsed, sid)
	for _, id := range []ActorID{"wendy", "abe"} {
		if _, err := goRoom(t, w, id, "hall", now); refusedLine(err) != roomRefusedHall {
			t.Errorf("%s up the stairs: %v, want %q", id, err, roomRefusedHall)
		}
	}
	keeper := outdoors("hannah", KindNPCShared)
	keeper.WorkStructureID = sid
	w.Actors["hannah"] = keeper
	if !canEnterRoom(w, keeper, upHall, now) {
		t.Error("the keeper may not go up her own stairs")
	}

	// The keeper upstairs, done stoking: the hall has no keeper's place to go
	// back to, and nothing breaks for it (code_review).
	setActorInsideStructure(w, keeper, sid)
	setActorRoom(w, keeper, upHall)
	keeperBackToPlace(w, keeper)
	if keeper.RoomSquareRoom != "hall" || keeper.RoomSquare == nil {
		t.Errorf("the keeper in the hall is on %v in %q", keeper.RoomSquare, keeper.RoomSquareRoom)
	}
}

func TestUpstairsIsOutOfTheConversation(t *testing.T) { eachInn(t, upstairsIsOutOfTheConversation) }

func upstairsIsOutOfTheConversation(t *testing.T, sid StructureID) {
	now := time.Date(2026, 10, 16, 21, 0, 0, 0, time.UTC)
	jeff := upLodger("jeff", upBedroom2, now.Add(24*time.Hour))
	jeff.LastPCSeenAt = &now
	hannah := outdoors("hannah", KindNPCShared)
	hannah.WorkStructureID = sid
	silas := outdoors("silas", KindNPCStateful)
	// A whole world, for huddles and the scene a building's conversation is
	// anchored to (which needs the structure's placement — the Shared-Identity
	// Bridge).
	w, _ := upstairsWorldAt(sid, jeff, hannah, silas)
	w.Huddles = map[HuddleID]*Huddle{}
	w.Scenes = map[SceneID]*Scene{}
	w.actorsByHuddle = map[HuddleID]map[ActorID]struct{}{}
	w.carryoverByStructure = map[StructureID]*conversationCarryover{}
	w.VillageObjects = map[VillageObjectID]*VillageObject{VillageObjectID(sid): {ID: VillageObjectID(sid)}}
	for _, a := range []*Actor{jeff, hannah, silas} {
		setActorInsideStructure(w, a, sid)
	}
	if _, err := EnsureColocatedHuddle("hannah", now).Fn(w); err != nil || jeff.CurrentHuddleID == "" {
		t.Fatalf("downstairs, Hannah's talk does not take Jeff in: %v", err)
	}
	if _, err := goRoom(t, w, "jeff", "hall", now); err != nil {
		t.Fatal(err)
	}
	if jeff.CurrentHuddleID != "" {
		t.Error("going upstairs left them in the conversation downstairs")
	}
	for _, id := range colocatedConversationalActors(w, silas, sid, now) {
		if id == "jeff" {
			t.Error("talk downstairs would draw in Jeff upstairs")
		}
	}
	for _, id := range colocatedAudienceIDs(w, silas, now) {
		if id == "jeff" {
			t.Error("Silas downstairs counts Jeff upstairs as someone to hear him")
		}
	}
	if _, err := EnsureColocatedHuddle("jeff", now).Fn(w); err != nil || jeff.CurrentHuddleID != "" {
		t.Errorf("speaking in the hall joined the building's conversation: %v", err)
	}
	if ids := colocatedAudienceIDs(w, jeff, now); len(ids) != 0 {
		t.Errorf("in the hall Jeff would be heard by %v", ids)
	}
}

func TestGoingToBedUpstairsAndWakingThere(t *testing.T) { eachInn(t, goingToBedUpstairsAndWakingThere) }

func goingToBedUpstairsAndWakingThere(t *testing.T, sid StructureID) {
	now := time.Date(2026, 10, 16, 23, 0, 0, 0, time.UTC)
	jeff := upLodger("jeff", upBedroom2, now.Add(24*time.Hour))
	w, _ := upstairsWorldAt(sid, jeff)
	setActorInsideStructure(w, jeff, sid)
	guest := roomlayout.ForRoom(string(sid), "bedroom_2")

	// From the common room, as the bed tap and the idle arm both do.
	if _, err := SleepPC("jeff", now).Fn(w); err != nil {
		t.Fatal(err)
	}
	if jeff.InsideRoomID != upBedroom2 || jeff.RoomSquareRoom != "bedroom_2" || jeff.RoomSquare == nil || !guest.IsBed(*jeff.RoomSquare) {
		t.Fatalf("asleep in room %d %q on %v, want their bed in bedroom 2", jeff.InsideRoomID, jeff.RoomSquareRoom, jeff.RoomSquare)
	}

	if _, err := WakePC("jeff", now.Add(time.Hour)).Fn(w); err != nil {
		t.Fatal(err)
	}
	bedside := guest.StationFor(roomlayout.UseRise).Square
	if jeff.InsideRoomID != upBedroom2 || jeff.RoomSquare == nil || *jeff.RoomSquare != bedside {
		t.Errorf("woke in room %d on %v, want bedroom 2 beside the bed %v", jeff.InsideRoomID, jeff.RoomSquare, bedside)
	}
}

func TestIdleLodgerIsBeddedUpstairsAndWakesThere(t *testing.T) {
	eachInn(t, idleLodgerIsBeddedUpstairsAndWakesThere)
}

func idleLodgerIsBeddedUpstairsAndWakesThere(t *testing.T, sid StructureID) {
	now := time.Date(2026, 10, 16, 23, 0, 0, 0, time.UTC)
	jeff := upLodger("jeff", upBedroom2, now.Add(24*time.Hour))
	jeff.Needs["tiredness"] = 60
	idleSince := now.Add(-time.Hour)
	jeff.LastPCInputAt = &idleSince
	jeff.LastPCSeenAt = &now
	w, _ := upstairsWorldAt(sid, jeff)
	setActorInsideStructure(w, jeff, sid)

	if _, err := AutoBedIdleLodgerPCs(now).Fn(w); err != nil {
		t.Fatal(err)
	}
	guest := roomlayout.ForRoom(string(sid), "bedroom_2")
	if jeff.State != StateSleeping || jeff.RoomSquare == nil || !guest.IsBed(*jeff.RoomSquare) {
		t.Fatalf("idle in the common room: state %s, square %v %q — want asleep in their bed", jeff.State, jeff.RoomSquare, jeff.RoomSquareRoom)
	}

	// Rested by morning, and the page is loaded anew: still in their bed
	// (LLM-1715). They get up when the player acts, and stay in their room.
	jeff.Needs["tiredness"] = 0
	later := now.Add(8 * time.Hour)
	jeff.LastPCSeenAt = nil
	jeff.LoginUsername = "jeff"
	if _, err := StampConnectedPCsSeen(map[string]struct{}{"jeff": {}}).Fn(w); err != nil {
		t.Fatal(err)
	}
	if _, err := TendPCSleepers(later).Fn(w); err != nil {
		t.Fatal(err)
	}
	if jeff.State != StateSleeping || jeff.RoomSquare == nil || !guest.IsBed(*jeff.RoomSquare) {
		t.Errorf("morning: state %s, square %v — want asleep in their bed", jeff.State, jeff.RoomSquare)
	}
	TouchPCInput(w, "jeff", later)
	if jeff.State == StateSleeping || jeff.InsideRoomID != upBedroom2 {
		t.Errorf("after acting: state %s, room %d — want awake in bedroom 2", jeff.State, jeff.InsideRoomID)
	}
}

func TestStayRunsOutUpstairs(t *testing.T) { eachInn(t, stayRunsOutUpstairs) }

func stayRunsOutUpstairs(t *testing.T, sid StructureID) {
	now := time.Date(2026, 10, 16, 21, 0, 0, 0, time.UTC)
	jeff := upLodger("jeff", upBedroom2, now.Add(time.Hour))
	w, _ := upstairsWorldAt(sid, jeff)
	setActorInsideStructure(w, jeff, sid)
	if _, err := goRoom(t, w, "jeff", "hall", now); err != nil {
		t.Fatal(err)
	}
	later := now.Add(2 * time.Hour)
	if _, err := ExpireRoomAccess(later).Fn(w); err != nil {
		t.Fatal(err)
	}
	if _, err := EvictExpiredOccupants(later).Fn(w); err != nil {
		t.Fatal(err)
	}
	if jeff.InsideRoomID != upCommon || jeff.RoomSquareRoom != "" || jeff.RoomSquare == nil {
		t.Errorf("after the stay ran out: room %d %q square %v, want the common room", jeff.InsideRoomID, jeff.RoomSquareRoom, jeff.RoomSquare)
	}
}

func TestUpstairsSquaresAfterARestart(t *testing.T) { eachInn(t, upstairsSquaresAfterARestart) }

func upstairsSquaresAfterARestart(t *testing.T, sid StructureID) {
	now := time.Date(2026, 10, 16, 21, 0, 0, 0, time.UTC)
	jeff := upLodger("jeff", upBedroom2, now.Add(24*time.Hour))
	silas := outdoors("silas", KindNPCStateful)
	w, _ := upstairsWorldAt(sid, jeff, silas)
	setActorInsideStructure(w, jeff, sid)
	setActorInsideStructure(w, silas, sid)
	if _, err := goRoom(t, w, "jeff", "hall", now); err != nil {
		t.Fatal(err)
	}
	if _, err := goRoom(t, w, "jeff", "bedroom_2", now); err != nil {
		t.Fatal(err)
	}
	w.placeRoomSquaresOnLoad()
	guest := roomlayout.ForRoom(string(sid), "bedroom_2")
	if jeff.RoomSquareRoom != "bedroom_2" || jeff.RoomSquare == nil || *jeff.RoomSquare != guest.Door.Square {
		t.Errorf("after a restart Jeff is on %v in %q, want bedroom 2's door", jeff.RoomSquare, jeff.RoomSquareRoom)
	}
	if silas.RoomSquareRoom != "" || silas.RoomSquare == nil {
		t.Errorf("after a restart Silas is on %v in %q, want the common room", silas.RoomSquare, silas.RoomSquareRoom)
	}
}

func TestVacantRooms(t *testing.T) {
	now := time.Date(2026, 10, 16, 21, 0, 0, 0, time.UTC)
	jeff := upLodger("jeff", upBedroom2, now.Add(time.Hour))
	gone := upLodger("abe", upBedroom4, now.Add(-time.Hour))
	w, _ := upstairsWorld(jeff, gone)
	snap := &Snapshot{PublishedAt: now, Structures: map[StructureID]*Structure{upInn: w.Structures[upInn]},
		Actors: map[ActorID]*ActorSnapshot{"jeff": {RoomAccess: jeff.RoomAccess}, "abe": {RoomAccess: gone.RoomAccess}}}
	got := VacantRooms(snap, upInn)
	want := []string{"bedroom_1", "bedroom_3", "bedroom_4"}
	if len(got) != len(want) {
		t.Fatalf("vacant %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("vacant %v, want %v", got, want)
		}
	}
}
