package sim

import (
	"testing"
	"time"
)

// sighting_ledger_test.go — LLM-1110: the per-pair "last seen" record. What
// counts as a sighting (same building and room, outdoors within the outdoor
// scene radius, the same conversation), eviction past the window, and the
// restart path (flatten → rehydrate).

var sightingT0 = time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC)

// sightingTestWorld builds a bare world with an Inn (a common room and one
// bedroom) and a well, the two kinds of place a sighting names.
func sightingTestWorld() *World {
	w := NewWorld(Repository{})
	w.Structures["inn"] = &Structure{
		ID:          "inn",
		DisplayName: "Inn",
		Rooms: []*Room{
			{ID: 1, StructureID: "inn", Kind: RoomKindCommon, Name: "common"},
			{ID: 2, StructureID: "inn", Kind: RoomKindPrivate, Name: "bedroom_1"},
		},
	}
	w.Assets = map[AssetID]*Asset{"well-asset": {ID: "well-asset"}}
	// The well's loiter pin is two rows below its anchor (FootprintBottom 0 + 2),
	// so the pin sits at (20, 22).
	w.VillageObjects = map[VillageObjectID]*VillageObject{
		"well": {ID: "well", AssetID: "well-asset", DisplayName: "Well", Pos: tileCenterPos(20, 20)},
	}
	return w
}

// tileCenterPos returns the pixel position whose Tile() is (x, y).
func tileCenterPos(x, y int) WorldPos {
	return TilePos{X: x, Y: y}.Center()
}

func addSightingActor(w *World, id ActorID, kind ActorKind, mut func(a *Actor)) *Actor {
	a := &Actor{ID: id, Kind: kind, DisplayName: string(id), State: StateIdle}
	if mut != nil {
		mut(a)
	}
	w.Actors[id] = a
	return a
}

func TestRecordSightings_SameBuildingCommonRoom(t *testing.T) {
	w := sightingTestWorld()
	addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.InsideStructureID = "inn" })
	addSightingActor(w, "elizabeth", KindNPCStateful, func(a *Actor) { a.InsideStructureID = "inn" })

	recordSightings(w, sightingT0)

	rec, ok := w.SightingLedger["moses"]["elizabeth"]
	if !ok {
		t.Fatalf("moses did not see elizabeth in the same common room: %+v", w.SightingLedger)
	}
	if rec.At != sightingT0 || rec.PlaceKind != SightingPlaceInside || rec.PlaceID != "inn" {
		t.Errorf("record = %+v, want inside inn at %v", rec, sightingT0)
	}
	if _, ok := w.SightingLedger["elizabeth"]["moses"]; !ok {
		t.Errorf("the sighting is not recorded in both directions")
	}
	if got := w.Environment.SightingsSince; got != sightingT0 {
		t.Errorf("SightingsSince = %v, want the first sweep's time %v", got, sightingT0)
	}
}

func TestRecordSightings_RoomScope(t *testing.T) {
	w := sightingTestWorld()
	addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.InsideStructureID = "inn" })
	addSightingActor(w, "lodger", KindNPCShared, func(a *Actor) {
		a.InsideStructureID = "inn"
		a.InsideRoomID = 2 // the bedroom: a scoped room
	})
	addSightingActor(w, "roommate", KindNPCShared, func(a *Actor) {
		a.InsideStructureID = "inn"
		a.InsideRoomID = 2
	})

	recordSightings(w, sightingT0)

	if _, ok := w.SightingLedger["moses"]["lodger"]; ok {
		t.Errorf("the common room saw into the bedroom")
	}
	if _, ok := w.SightingLedger["lodger"]["moses"]; ok {
		t.Errorf("the bedroom saw into the common room")
	}
	if _, ok := w.SightingLedger["lodger"]["roommate"]; !ok {
		t.Errorf("two in the same bedroom did not see each other")
	}
}

func TestRecordSightings_Outdoors(t *testing.T) {
	cases := []struct {
		name      string
		seenTile  TilePos
		wantSeen  bool
		wantKind  SightingPlaceKind
		wantPlace string
	}{
		{name: "beside the well", seenTile: TilePos{X: 21, Y: 22}, wantSeen: true, wantKind: SightingPlaceNear, wantPlace: "well"},
		{name: "at the outdoor scene radius", seenTile: TilePos{X: 23, Y: 22}, wantSeen: true, wantKind: SightingPlaceNear, wantPlace: "well"},
		{name: "one tile past the radius", seenTile: TilePos{X: 24, Y: 22}, wantSeen: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := sightingTestWorld()
			addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.Pos = TilePos{X: 20, Y: 22} })
			addSightingActor(w, "elizabeth", KindNPCStateful, func(a *Actor) { a.Pos = tc.seenTile })

			recordSightings(w, sightingT0)

			rec, ok := w.SightingLedger["moses"]["elizabeth"]
			if ok != tc.wantSeen {
				t.Fatalf("seen = %v, want %v", ok, tc.wantSeen)
			}
			if !ok {
				return
			}
			if rec.PlaceKind != tc.wantKind || rec.PlaceID != tc.wantPlace {
				t.Errorf("record = %+v, want %s %q", rec, tc.wantKind, tc.wantPlace)
			}
		})
	}
}

func TestRecordSightings_OutdoorsAwayFromAnyNamedPlaceIsTheRoad(t *testing.T) {
	w := sightingTestWorld()
	addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.Pos = TilePos{X: 60, Y: 60} })
	addSightingActor(w, "elizabeth", KindNPCStateful, func(a *Actor) { a.Pos = TilePos{X: 61, Y: 61} })

	recordSightings(w, sightingT0)

	rec, ok := w.SightingLedger["moses"]["elizabeth"]
	if !ok {
		t.Fatal("two villagers a tile apart on the road did not see each other")
	}
	if rec.PlaceKind != SightingPlaceRoad || rec.PlaceID != "" {
		t.Errorf("record = %+v, want the road with no place id", rec)
	}
}

// A building's walls block sight: one inside, one outdoors beside it, not in a
// conversation together — no sighting.
func TestRecordSightings_WallsBlockSight(t *testing.T) {
	w := sightingTestWorld()
	addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.InsideStructureID = "inn" })
	addSightingActor(w, "elizabeth", KindNPCStateful, func(a *Actor) { a.Pos = TilePos{X: 0, Y: 0} })

	recordSightings(w, sightingT0)

	if len(w.SightingLedger["moses"]) != 0 || len(w.SightingLedger["elizabeth"]) != 0 {
		t.Errorf("a sighting crossed a wall: %+v", w.SightingLedger)
	}
}

// The same conversation is a sighting even across a threshold: a customer at an
// open shop's door talks with the keeper inside (conversationalScopeStructure).
// The place is where the SEEN actor was.
func TestRecordSightings_SameConversationAcrossThreshold(t *testing.T) {
	w := sightingTestWorld()
	addSightingActor(w, "keeper", KindNPCShared, func(a *Actor) {
		a.InsideStructureID = "inn"
		a.CurrentHuddleID = "h1"
	})
	addSightingActor(w, "customer", KindNPCShared, func(a *Actor) {
		a.Pos = TilePos{X: 20, Y: 22}
		a.CurrentHuddleID = "h1"
	})

	recordSightings(w, sightingT0)

	if rec := w.SightingLedger["customer"]["keeper"]; rec.PlaceKind != SightingPlaceInside || rec.PlaceID != "inn" {
		t.Errorf("customer's record of keeper = %+v, want inside the inn", rec)
	}
	if rec := w.SightingLedger["keeper"]["customer"]; rec.PlaceKind != SightingPlaceNear || rec.PlaceID != "well" {
		t.Errorf("keeper's record of customer = %+v, want near the well", rec)
	}
}

func TestRecordSightings_WhoSeesAndWhoIsSeen(t *testing.T) {
	w := sightingTestWorld()
	w.Settings.PCPresenceStaleAfter = time.Minute
	fresh := sightingT0.Add(-10 * time.Second)
	stale := sightingT0.Add(-time.Hour)
	addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.InsideStructureID = "inn" })
	addSightingActor(w, "sleeper", KindNPCShared, func(a *Actor) {
		a.InsideStructureID = "inn"
		a.State = StateSleeping
	})
	addSightingActor(w, "player", KindPC, func(a *Actor) {
		a.InsideStructureID = "inn"
		a.LastPCSeenAt = &fresh
	})
	addSightingActor(w, "ghost", KindPC, func(a *Actor) {
		a.InsideStructureID = "inn"
		a.LastPCSeenAt = &stale
	})
	addSightingActor(w, "duck", KindDecorative, func(a *Actor) { a.InsideStructureID = "inn" })

	recordSightings(w, sightingT0)

	seen := w.SightingLedger["moses"]
	if _, ok := seen["sleeper"]; !ok {
		t.Errorf("an awake villager did not see a sleeper in the same room")
	}
	if _, ok := seen["player"]; !ok {
		t.Errorf("a present player was not seen")
	}
	if _, ok := seen["ghost"]; ok {
		t.Errorf("a player whose tab is closed was seen")
	}
	if _, ok := seen["duck"]; ok {
		t.Errorf("a decorative actor was seen")
	}
	if len(w.SightingLedger["sleeper"]) != 0 {
		t.Errorf("a sleeper saw someone: %+v", w.SightingLedger["sleeper"])
	}
	// A player reads no prompt, so it keeps no record of its own.
	if len(w.SightingLedger["player"]) != 0 {
		t.Errorf("a player keeps a sighting record: %+v", w.SightingLedger["player"])
	}
}

// A later sighting replaces the earlier one, and a sweep that does not see a
// pair keeps its last record.
func TestRecordSightings_LastSightingWins(t *testing.T) {
	w := sightingTestWorld()
	moses := addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.InsideStructureID = "inn" })
	elizabeth := addSightingActor(w, "elizabeth", KindNPCStateful, func(a *Actor) { a.InsideStructureID = "inn" })

	recordSightings(w, sightingT0)
	moses.InsideStructureID = ""
	moses.Pos = TilePos{X: 70, Y: 70}
	later := sightingT0.Add(3 * time.Hour)
	recordSightings(w, later)

	rec := w.SightingLedger["moses"]["elizabeth"]
	if rec.At != sightingT0 || rec.PlaceID != "inn" {
		t.Errorf("an unseen sweep changed the record: %+v", rec)
	}
	if w.Environment.SightingsSince != sightingT0 {
		t.Errorf("SightingsSince moved on a later sweep: %v", w.Environment.SightingsSince)
	}

	// They meet again, by the well: both the time and the place change.
	moses.Pos = TilePos{X: 20, Y: 22}
	elizabeth.InsideStructureID = ""
	elizabeth.Pos = TilePos{X: 21, Y: 22}
	again := sightingT0.Add(5 * time.Hour)
	recordSightings(w, again)
	rec = w.SightingLedger["moses"]["elizabeth"]
	if rec.At != again || rec.PlaceKind != SightingPlaceNear || rec.PlaceID != "well" {
		t.Errorf("a new meeting elsewhere = %+v, want near the well at %v", rec, again)
	}
}

// Different buildings, and different scoped rooms of one building, do not see
// each other.
func TestRecordSightings_DifferentBuildingsAndBedrooms(t *testing.T) {
	w := sightingTestWorld()
	w.Structures["inn"].Rooms = append(w.Structures["inn"].Rooms, &Room{ID: 3, StructureID: "inn", Kind: RoomKindPrivate, Name: "bedroom_2"})
	w.Structures["store"] = &Structure{ID: "store", DisplayName: "General Store"}
	addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.InsideStructureID = "inn" })
	addSightingActor(w, "josiah", KindNPCShared, func(a *Actor) { a.InsideStructureID = "store" })
	addSightingActor(w, "lodger1", KindNPCShared, func(a *Actor) {
		a.InsideStructureID = "inn"
		a.InsideRoomID = 2
	})
	addSightingActor(w, "lodger2", KindNPCShared, func(a *Actor) {
		a.InsideStructureID = "inn"
		a.InsideRoomID = 3
	})

	recordSightings(w, sightingT0)

	if _, ok := w.SightingLedger["moses"]["josiah"]; ok {
		t.Errorf("two buildings saw each other")
	}
	if _, ok := w.SightingLedger["lodger1"]["lodger2"]; ok {
		t.Errorf("two bedrooms saw each other")
	}
}

// Outdoors by a building's door, the place named is the building.
func TestRecordSightings_OutdoorsNearABuilding(t *testing.T) {
	w := sightingTestWorld()
	w.Assets["inn-asset"] = &Asset{ID: "inn-asset"}
	// The Inn's object shares the structure id (the shared-identity bridge);
	// its loiter pin is at (40, 42).
	w.VillageObjects["inn"] = &VillageObject{ID: "inn", AssetID: "inn-asset", DisplayName: "Inn", Pos: tileCenterPos(40, 40)}
	addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.Pos = TilePos{X: 40, Y: 43} })
	addSightingActor(w, "elizabeth", KindNPCStateful, func(a *Actor) { a.Pos = TilePos{X: 41, Y: 43} })

	recordSightings(w, sightingT0)

	if rec := w.SightingLedger["moses"]["elizabeth"]; rec.PlaceKind != SightingPlaceNear || rec.PlaceID != "inn" {
		t.Errorf("record = %+v, want near the inn", rec)
	}
}

// The ledger is replaced whole by each sweep, never changed in place, so a
// published snapshot that shares the old map never sees a write.
func TestRecordSightings_DoesNotMutatePublishedLedger(t *testing.T) {
	w := sightingTestWorld()
	addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.InsideStructureID = "inn" })
	addSightingActor(w, "elizabeth", KindNPCStateful, func(a *Actor) { a.InsideStructureID = "inn" })
	recordSightings(w, sightingT0)
	published := w.SightingLedger
	before := published["moses"]["elizabeth"]

	recordSightings(w, sightingT0.Add(time.Minute))

	if got := published["moses"]["elizabeth"]; got != before {
		t.Errorf("the sweep wrote into the previously published ledger: %+v -> %+v", before, got)
	}
	if got := w.SightingLedger["moses"]["elizabeth"].At; got != sightingT0.Add(time.Minute) {
		t.Errorf("the live ledger did not take the new sighting: %v", got)
	}
}

func TestRecordSightings_EvictsPastTheWindow(t *testing.T) {
	w := sightingTestWorld()
	addSightingActor(w, "moses", KindNPCShared, func(a *Actor) { a.Pos = TilePos{X: 70, Y: 70} })
	w.SightingLedger = map[ActorID]map[ActorID]SightingRecord{
		"moses": {
			"elizabeth": {At: sightingT0.Add(-SightingWindow - time.Minute), PlaceKind: SightingPlaceInside, PlaceID: "inn"},
			"josiah":    {At: sightingT0.Add(-SightingWindow + time.Minute), PlaceKind: SightingPlaceRoad},
		},
		"departed": {
			"moses": {At: sightingT0.Add(-8 * 24 * time.Hour), PlaceKind: SightingPlaceRoad},
		},
	}

	recordSightings(w, sightingT0)

	if _, ok := w.SightingLedger["moses"]["elizabeth"]; ok {
		t.Errorf("a sighting past the window was kept")
	}
	if _, ok := w.SightingLedger["moses"]["josiah"]; !ok {
		t.Errorf("a sighting inside the window was dropped")
	}
	if _, ok := w.SightingLedger["departed"]; ok {
		t.Errorf("a viewer left with no sightings kept an empty map")
	}
}

func TestSnapshotLastSighting_ReadsThroughTheWindow(t *testing.T) {
	snap := &Snapshot{
		PublishedAt: sightingT0,
		SightingLedger: map[ActorID]map[ActorID]SightingRecord{
			"moses": {
				"elizabeth": {At: sightingT0.Add(-26 * time.Hour), PlaceKind: SightingPlaceInside, PlaceID: "inn"},
				"josiah":    {At: sightingT0.Add(-SightingWindow - time.Second), PlaceKind: SightingPlaceRoad},
			},
		},
	}
	if rec, ok := snap.LastSighting("moses", "elizabeth"); !ok || rec.PlaceID != "inn" {
		t.Errorf("LastSighting(elizabeth) = %+v, %v; want the inn record", rec, ok)
	}
	// Past the window it reads as not seen, even before a sweep prunes it.
	if _, ok := snap.LastSighting("moses", "josiah"); ok {
		t.Errorf("a sighting past the window still reads")
	}
	// A record a few minutes ahead of the snapshot clock (clock skew the loader
	// tolerates across a restart) still reads; perception renders it as "a short
	// while ago", which is what it was.
	snap.SightingLedger["moses"]["skewed"] = SightingRecord{At: sightingT0.Add(3 * time.Minute), PlaceKind: SightingPlaceRoad}
	if _, ok := snap.LastSighting("moses", "skewed"); !ok {
		t.Errorf("a slightly future-stamped sighting does not read")
	}
	if _, ok := snap.LastSighting("nobody", "elizabeth"); ok {
		t.Errorf("a viewer with no record reads a sighting")
	}
	var nilSnap *Snapshot
	if _, ok := nilSnap.LastSighting("moses", "elizabeth"); ok {
		t.Errorf("a nil snapshot reads a sighting")
	}
}

// Restart: what the checkpoint flattens, the loader rebuilds — minus anything
// past the window, anything stamped in the future, and malformed rows.
func TestSightingLedger_FlattenRehydrateRoundTrip(t *testing.T) {
	ledger := map[ActorID]map[ActorID]SightingRecord{
		"moses": {
			"elizabeth": {At: sightingT0.Add(-30 * time.Hour), PlaceKind: SightingPlaceInside, PlaceID: "inn"},
			"josiah":    {At: sightingT0.Add(-2 * time.Hour), PlaceKind: SightingPlaceNear, PlaceID: "well"},
		},
		"elizabeth": {
			"moses": {At: sightingT0.Add(-30 * time.Hour), PlaceKind: SightingPlaceInside, PlaceID: "inn"},
		},
	}
	pairs := FlattenSightingLedger(ledger)
	if len(pairs) != 3 {
		t.Fatalf("flattened %d pairs, want 3", len(pairs))
	}
	// Deterministic order: viewer, then seen.
	if pairs[0].ViewerID != "elizabeth" || pairs[1].SeenID != "elizabeth" || pairs[2].SeenID != "josiah" {
		t.Errorf("flatten order = %+v", pairs)
	}

	// Rows the loader must refuse, added as if read back from Postgres.
	pairs = append(pairs,
		SightingPair{ViewerID: "moses", SeenID: "old", At: sightingT0.Add(-SightingWindow - time.Hour), PlaceKind: SightingPlaceRoad},
		SightingPair{ViewerID: "moses", SeenID: "future", At: sightingT0.Add(time.Hour), PlaceKind: SightingPlaceRoad},
		SightingPair{ViewerID: "moses", SeenID: "moses", At: sightingT0, PlaceKind: SightingPlaceRoad},
		SightingPair{ViewerID: "", SeenID: "x", At: sightingT0, PlaceKind: SightingPlaceRoad},
		SightingPair{ViewerID: "moses", SeenID: "odd", At: sightingT0.Add(-time.Hour), PlaceKind: "attic", PlaceID: "inn"},
	)

	got := RehydrateSightingLedger(pairs, sightingT0)

	if rec := got["moses"]["elizabeth"]; rec != ledger["moses"]["elizabeth"] {
		t.Errorf("round trip changed moses→elizabeth: %+v", rec)
	}
	if rec := got["moses"]["josiah"]; rec != ledger["moses"]["josiah"] {
		t.Errorf("round trip changed moses→josiah: %+v", rec)
	}
	if rec := got["elizabeth"]["moses"]; rec != ledger["elizabeth"]["moses"] {
		t.Errorf("round trip changed elizabeth→moses: %+v", rec)
	}
	for _, bad := range []ActorID{"old", "future", "moses"} {
		if _, ok := got["moses"][bad]; ok {
			t.Errorf("rehydrate kept the %q row", bad)
		}
	}
	if _, ok := got[""]; ok {
		t.Errorf("rehydrate kept an empty viewer id")
	}
	// An unknown place kind keeps the sighting (the time is still true) but
	// drops the place, so no wrong place is ever named.
	if rec, ok := got["moses"]["odd"]; !ok || rec.PlaceKind != SightingPlaceUnknown || rec.PlaceID != "" {
		t.Errorf("unknown place kind = %+v, %v; want kept with no place", rec, ok)
	}
}

// The coverage start survives a restart through world_state; a stored value in
// the future is clamped to the load time rather than trusted.
func TestRehydrateSightingsSince(t *testing.T) {
	if got := clampSightingsSince(time.Time{}, sightingT0); !got.IsZero() {
		t.Errorf("an unset coverage start = %v, want zero (the first sweep sets it)", got)
	}
	past := sightingT0.Add(-48 * time.Hour)
	if got := clampSightingsSince(past, sightingT0); got != past {
		t.Errorf("a past coverage start = %v, want %v", got, past)
	}
	if got := clampSightingsSince(sightingT0.Add(time.Hour), sightingT0); got != sightingT0 {
		t.Errorf("a future coverage start = %v, want clamped to %v", got, sightingT0)
	}
}
