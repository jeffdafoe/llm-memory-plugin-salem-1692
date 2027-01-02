package sim

import (
	"slices"
	"strings"
	"testing"
)

// theLots is the ground of our four lots and the lane between them as it lies in the village, from
// tile (66, 25). Their posts stand on (76, 34), (80, 34), (76, 48) and (80, 48).
var theLots = []string{
	"222222222113332222222332",
	"222299999331133999922223",
	"229999999931139999999222",
	"229999999931139999999922",
	"229999999931139999999922",
	"229999999921129999999922",
	"222999999921129999999922",
	"299999222211222999992222",
	"222222222211222232222222",
	"222222222211223223322222",
	"222222222211222222222222",
	"222222222211222322223222",
	"222222222211222222222222",
	"222222222211222223222222",
	"223222222211232222222222",
	"222999992211222299999222",
	"229999999921122999999922",
	"239999999921129999999922",
	"229999999921129999999922",
	"229999999931129999999922",
	"229999999221129999999932",
	"222999992221122993399222",
	"223222222222222222222222",
	"222222222222222222222222",
}

// lotsWorld is a world with the four lots, the chapter, a constable and a player at its first beat.
func lotsWorld(t *testing.T) (*World, *Actor, *pcEventRecorder) {
	t.Helper()
	w, pc, rec := storyTestWorld(t)
	w.Terrain = &Terrain{Area: Area{X: 66, Y: 25, W: len(theLots[0]), H: len(theLots)}}
	for _, row := range theLots {
		for _, c := range row {
			w.Terrain.Data = append(w.Terrain.Data, byte(c-'0'))
		}
	}
	w.Assets = map[AssetID]*Asset{SurveyPostAssetID: {ID: SurveyPostAssetID, Category: surveyCategory}}
	for id, at := range map[VillageObjectID]TilePos{"lot-1": {X: 76, Y: 34}, "lot-2": {X: 80, Y: 34}, "lot-3": {X: 76, Y: 48}, "lot-4": {X: 80, Y: 48}} {
		w.VillageObjects[id] = &VillageObject{ID: id, AssetID: SurveyPostAssetID, Pos: at.Center()}
	}
	w.Actors["gideon"] = &Actor{ID: "gideon", Kind: KindNPCStateful, LLMAgent: "gideon-va", DisplayName: "Gideon Marsh",
		Attributes: map[string][]byte{AttrConstable: nil}}
	w.StoryMissions = map[StoryMissionID]*StoryMission{
		"signs-4": {ID: "signs-4", Chapter: "Signs", Trigger: StoryTriggerWardPlaced, NextID: "ground-1"},
		"ground-1": {ID: "ground-1", Chapter: "Ground", Seq: 1, Trigger: StoryTriggerLotAsked, NextID: "ground-2",
			OfferText: "Find {constable}.", StandingReward: 10},
		"ground-2": {ID: "ground-2", Chapter: "Ground", Seq: 2, Trigger: StoryTriggerCampOnLot, StandingReward: 10},
	}
	doneWithSigns(w, pc)
	return w, pc, rec
}

// doneWithSigns gives a player the end of "Signs", and whatever comes after it.
func doneWithSigns(w *World, pc *Actor) {
	w.StoryProgress[pc.ID] = map[StoryMissionID]*StoryProgress{"signs-4": {MissionID: "signs-4", OfferedAt: storyNow, FinishedAt: storyNow}}
	w.startStory(pc, storyNow)
}

func addPlayer(w *World, id ActorID) *Actor {
	a := &Actor{ID: id, Kind: KindPC, LoginUsername: string(id), DisplayName: string(id)}
	w.Actors[id] = a
	return a
}

func askConstable(w *World, pc *Actor) {
	handleStoryEvent(w, &Spoke{SpeakerID: pc.ID, RecipientIDs: []ActorID{"npc", "gideon"}, At: storyNow})
}

// Each post finds its own patch of earth, though another lot's is only a few tiles further.
func TestHouseLots_WhereTheyLie(t *testing.T) {
	w, _, _ := lotsWorld(t)
	want := map[VillageObjectID]Area{
		"lot-1": {X: 67, Y: 26, W: 9, H: 7}, "lot-2": {X: 80, Y: 26, W: 8, H: 7},
		"lot-3": {X: 68, Y: 40, W: 8, H: 7}, "lot-4": {X: 80, Y: 40, W: 8, H: 7},
	}
	lots := houseLots(w)
	if len(lots) != 4 {
		t.Fatalf("%d lots", len(lots))
	}
	for _, lot := range lots {
		if lot.Ground != want[lot.Post.ID] {
			t.Errorf("%s lies at %+v, want %+v", lot.Post.ID, lot.Ground, want[lot.Post.ID])
		}
	}
	w.VillageObjects["far"] = &VillageObject{ID: "far", AssetID: SurveyPostAssetID, Pos: TilePos{X: 200, Y: 200}.Center()}
	if len(houseLots(w)) != 4 {
		t.Error("a post with no cleared ground is a lot")
	}
	w.Terrain = nil
	if len(houseLots(w)) != 0 {
		t.Error("lots in a village without land")
	}
}

// Two patches painted into one have one owner: the post that has one already, else the first.
func TestHouseLots_TwoPostsAtOnePatch(t *testing.T) {
	w, _, _ := lotsWorld(t)
	for x := 75; x <= 80; x++ { // across the lane, between the two front lots
		w.Terrain.Data[w.Terrain.Index(x, 28)] = TerrainCleared
	}
	ids := func() (out []VillageObjectID) {
		for _, lot := range houseLots(w) {
			out = append(out, lot.Post.ID)
		}
		return out
	}
	if got := ids(); !slices.Equal(got, []VillageObjectID{"lot-1", "lot-3", "lot-4"}) {
		t.Errorf("the lots are %v", got)
	}
	w.VillageObjects["lot-2"].OwnerActorID = "somebody"
	if got := ids(); !slices.Equal(got, []VillageObjectID{"lot-2", "lot-3", "lot-4"}) {
		t.Errorf("with an owner on the second the lots are %v", got)
	}
}

// Every lot of the village has room for its owner's camp, with its post in the way, and for
// nobody else's.
func TestHouseLots_RoomForACamp(t *testing.T) {
	w, pc, _ := lotsWorld(t)
	zero := 0
	w.Assets[TentAssetID] = &Asset{ID: TentAssetID, IsObstacle: true, FootprintLeft: 1, FootprintRight: 1, FootprintTop: 2, DoorOffsetX: &zero, DoorOffsetY: &zero}
	for _, id := range []AssetID{CampFireAssetID, CampStoolAssetID, CampWoodpileAssetID} {
		w.Assets[id] = &Asset{ID: id, IsObstacle: true}
	}
	w.Assets[SurveyPostAssetID].IsObstacle = true
	// The village goes on round the lots, or they would count as a pen.
	land := &Terrain{Area: Area{X: 40, Y: 0, W: 80, H: 80}}
	for y := land.Y; y < land.Y+land.H; y++ {
		for x := land.X; x < land.X+land.W; x++ {
			tile, ok := w.Terrain.At(x, y)
			if !ok {
				tile = TerrainLightGrass
			}
			land.Data = append(land.Data, tile)
		}
	}
	w.Terrain = land
	for _, lot := range houseLots(w) {
		room := func() (spots int) {
			for y := lot.Ground.Y; y < lot.Ground.Y+lot.Ground.H; y++ {
				for x := lot.Ground.X; x < lot.Ground.X+lot.Ground.W; x++ {
					// The tent's door is one tile north of where the player stands.
					if checkCampGround(w, pc, TilePos{X: x, Y: y + 1}) == nil {
						spots++
					}
				}
			}
			return spots
		}
		if n := room(); n != 0 {
			t.Errorf("%s: %d spots for somebody who does not have it", lot.Post.ID, n)
		}
		lot.Post.OwnerActorID = pc.ID
		n := room()
		lot.Post.OwnerActorID = ""
		t.Logf("%s: %d spots", lot.Post.ID, n)
		if n < 10 {
			t.Errorf("%s has %d spots for its owner's tent", lot.Post.ID, n)
		}
	}
}

// The player asks the constable, and the lot with their letter is theirs. Then the tent.
func TestHouseLots_TheChapter(t *testing.T) {
	w, pc, _ := lotsWorld(t)
	w.VillageObjects["lot-3"].Tags = []string{lotMarkPrefix + "A:" + string(pc.ID)}
	w.VillageObjects["lot-1"].OwnerActorID = "somebody"
	var told []VillageObjectOwnerChanged
	w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
		if e, ok := evt.(*VillageObjectOwnerChanged); ok {
			told = append(told, *e)
		}
	}))
	if text := w.storyViewFor(pc).Mission.Text; text != "Find Gideon Marsh." {
		t.Errorf("the offer reads %q", text)
	}
	handleStoryEvent(w, &Spoke{SpeakerID: pc.ID, RecipientIDs: []ActorID{"npc"}, At: storyNow})
	handleStoryEvent(w, &Spoke{SpeakerID: "gideon", RecipientIDs: []ActorID{pc.ID}, At: storyNow})
	if open(w, pc) != "ground-1" || len(told) != 0 {
		t.Fatal("another villager gave the lot away, or the constable did without being asked")
	}
	askConstable(w, pc)
	if open(w, pc) != "ground-2" || pc.Standing != 10 {
		t.Fatalf("after asking the open beat is %q, %d Standing", open(w, pc), pc.Standing)
	}
	if w.VillageObjects["lot-3"].OwnerActorID != pc.ID || len(told) != 1 || told[0].ObjectID != "lot-3" || told[0].OwnerActorID != pc.ID {
		t.Fatalf("the lot with the letter has owner %q; told %+v", w.VillageObjects["lot-3"].OwnerActorID, told)
	}

	tent := pitchTestTent(w, pc)
	for _, step := range []struct {
		what string
		at   TilePos
		want StoryMissionID
	}{
		{"on the lane", TilePos{X: 77, Y: 43}, "ground-2"},
		{"on a lot of nobody's", TilePos{X: 84, Y: 43}, "ground-2"},
		{"on their own", TilePos{X: 72, Y: 43}, ""},
	} {
		tent.Pos = step.at.Center()
		handleStoryEvent(w, &NPCHomeStructureChanged{ActorID: pc.ID, At: storyNow})
		if got := open(w, pc); got != step.want {
			t.Errorf("a tent %s: the open beat is %q, want %q", step.what, got, step.want)
		}
	}
	if pc.Standing != 20 {
		t.Errorf("%d Standing at the end, want 20", pc.Standing)
	}
	// A story begun anew gives the lot back.
	if _, err := ResetStory(pc.ID, storyNow).Fn(w); err != nil {
		t.Fatal(err)
	}
	if w.VillageObjects["lot-3"].OwnerActorID != "" || w.VillageObjects["lot-1"].OwnerActorID != "somebody" || len(told) != 2 || told[1].OwnerActorID != "" {
		t.Errorf("after the reset: %q and %q, told %+v", w.VillageObjects["lot-3"].OwnerActorID, w.VillageObjects["lot-1"].OwnerActorID, told)
	}
}

// Without a letter it is the first free lot. Somebody else's letter does not hold one.
func TestHouseLots_WithoutALetter(t *testing.T) {
	w, pc, _ := lotsWorld(t)
	w.VillageObjects["lot-1"].OwnerActorID = "somebody"
	w.VillageObjects["lot-1"].Tags = []string{lotMarkPrefix + "A:" + string(pc.ID)}
	w.VillageObjects["lot-2"].Tags = []string{lotMarkPrefix + "W:wendy"}
	askConstable(w, pc)
	if w.VillageObjects["lot-2"].OwnerActorID != pc.ID {
		t.Error("the first free lot is not theirs")
	}
	askConstable(w, pc)
	owned := 0
	for _, lot := range houseLots(w) {
		if lot.Post.OwnerActorID == pc.ID {
			owned++
		}
	}
	if owned != 1 {
		t.Errorf("%d lots for one player", owned)
	}
}

// Both beats are passed over when the town has no lot to give, and come at the next load once it
// has one.
func TestHouseLots_NoneToGive(t *testing.T) {
	for name, without := range map[string]func(*World){
		"every lot has an owner": func(w *World) {
			for _, lot := range houseLots(w) {
				lot.Post.OwnerActorID = "somebody"
			}
		},
		"no lots":      func(w *World) { w.VillageObjects = map[VillageObjectID]*VillageObject{} },
		"no constable": func(w *World) { delete(w.Actors, "gideon") },
	} {
		w, _, _ := lotsWorld(t)
		without(w)
		late := addPlayer(w, "late")
		doneWithSigns(w, late)
		if got := open(w, late); got != "" {
			t.Errorf("%s: offered %q", name, got)
		}
	}
	w, _, _ := lotsWorld(t)
	for _, lot := range houseLots(w) {
		lot.Post.OwnerActorID = "somebody"
	}
	late := addPlayer(w, "late")
	doneWithSigns(w, late)
	w.VillageObjects["lot-2"].OwnerActorID = ""
	w.StoryProgress["pc"] = nil
	w.startStory(late, storyNow)
	if got := open(w, late); got != "ground-1" {
		t.Errorf("with a lot free again the next load offers %q", got)
	}
}

// A lot that a player was told to ask for is not promised to the next one.
func TestHouseLots_TheLastOneIsPromisedOnce(t *testing.T) {
	w, pc, _ := lotsWorld(t)
	for _, id := range []VillageObjectID{"lot-1", "lot-2", "lot-3"} {
		w.VillageObjects[id].OwnerActorID = "somebody"
	}
	second := addPlayer(w, "second")
	doneWithSigns(w, second)
	if open(w, pc) != "ground-1" || open(w, second) != "" {
		t.Fatalf("the beats are %q and %q", open(w, pc), open(w, second))
	}
	// Taken by hand in the meantime: the beat stays, and waits.
	w.VillageObjects["lot-4"].OwnerActorID = "somebody"
	askConstable(w, pc)
	if open(w, pc) != "ground-1" || pc.Standing != 0 {
		t.Error("the beat finished without a lot")
	}
}

// What the world already shows is caught up: a lot given by hand, with the tent on it.
func TestHouseLots_CaughtUp(t *testing.T) {
	w, _, _ := lotsWorld(t)
	late := addPlayer(w, "late")
	w.VillageObjects["lot-2"].OwnerActorID = late.ID
	pitchTestTent(w, late).Pos = TilePos{X: 83, Y: 30}.Center()
	doneWithSigns(w, late)
	rows := w.StoryProgress[late.ID]
	if open(w, late) != "" || rows["ground-2"] == nil || !rows["ground-1"].CaughtUp || !rows["ground-2"].CaughtUp {
		t.Errorf("the rows are %+v", rows)
	}
}

func TestHouseLots_TheConstableIsAway(t *testing.T) {
	w, pc, _ := lotsWorld(t)
	delete(w.Actors, "gideon")
	if text := w.storyViewFor(pc).Mission.Text; text != "Find the constable." {
		t.Errorf("it reads %q", text)
	}
}

// The picture of the lots above is one: every row is as long as the first.
func TestHouseLots_ThePicture(t *testing.T) {
	if slices.ContainsFunc(theLots, func(row string) bool { return len(row) != len(theLots[0]) || strings.Trim(row, "1239") != "" }) {
		t.Error("a row of another length, or with another ground")
	}
}
