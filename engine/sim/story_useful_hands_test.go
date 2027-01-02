package sim

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// usefulHands is a world with the chapter and one player who is at its first beat.
func usefulHands(t *testing.T) (*World, *Actor, *pcEventRecorder) {
	t.Helper()
	w, pc, rec := storyTestWorld(t)
	w.StoryMissions = map[StoryMissionID]*StoryMission{}
	for _, m := range []*StoryMission{
		{ID: "useful-1", Seq: 1, Trigger: StoryTriggerWatchKept, NextID: "useful-2", IsStart: true, OfferText: "{hut_owner} has a hut."},
		{ID: "useful-2", Seq: 2, Trigger: StoryTriggerThingMended, NextID: "useful-5", PartOfDay: StoryPartEvening, OfferText: "Mend it. {broken}"},
		{ID: "useful-3", Seq: 3, Trigger: StoryTriggerAnimalFed, NextID: "useful-5", PartOfDay: StoryPartDay},
		{ID: "useful-4", Seq: 4, Trigger: StoryTriggerNoteLeft, NextID: "useful-5", PartOfDay: StoryPartDay},
		{ID: "useful-5", Seq: 5, Trigger: StoryTriggerLotsVisited},
	} {
		m.Chapter, m.StandingReward = "Useful Hands", 10
		w.StoryMissions[m.ID] = m
	}
	w.Settings.Location = time.UTC
	w.Settings.DawnTime, w.Settings.DuskTime = "07:00", "19:00"
	// A village with everything that the chapter needs.
	w.Assets = map[AssetID]*Asset{SurveyPostAssetID: {ID: SurveyPostAssetID, Category: surveyCategory}}
	w.VillageObjects["hut"] = &VillageObject{ID: "hut", Tags: []string{TagWatchHut}}
	w.VillageObjects["post"] = lotPost("post", 900)
	w.Actors["cow"] = &Actor{ID: "cow", Kind: KindDecorative, Yield: &LivestockYield{}}
	breakable(w)
	w.StartStoryForPC(pc, storyNow)
	return w, pc, rec
}

// open is the player's open beat.
func open(w *World, pc *Actor) StoryMissionID {
	if m := w.storyViewFor(pc).Mission; m != nil {
		return m.ID
	}
	return ""
}

func TestUsefulHands_EachActionFinishesItsBeat(t *testing.T) {
	noon := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	night := time.Date(2026, 11, 3, 22, 0, 0, 0, time.UTC)
	w, pc, _ := usefulHands(t)
	other := &Actor{ID: "npc2", Kind: KindNPCShared}
	w.Actors[other.ID] = other
	step := func(what string, evt Event, want StoryMissionID) {
		t.Helper()
		handleStoryEvent(w, evt)
		if got := open(w, pc); got != want {
			t.Errorf("after %s the open beat is %q, want %q", what, got, want)
		}
	}
	step("somebody else's watch", &WatchKept{ActorID: other.ID, At: noon}, "useful-1")
	step("the watch, by day", &WatchKept{ActorID: pc.ID, At: noon}, "useful-3") // the cow: shops are open
	step("a repair before its turn", &ObjectRepaired{RepairerID: pc.ID, At: noon}, "useful-3")
	step("a villager's feeding", &LivestockFed{FeederID: other.ID, At: noon}, "useful-3")
	step("the feeding, after dusk", &LivestockFed{FeederID: pc.ID, At: night}, "useful-2")
	step("something that mended itself", &ObjectRepaired{At: night}, "useful-2")
	step("the repair, at night", &ObjectRepaired{RepairerID: pc.ID, At: night}, "useful-4") // none fits: the one that is left
	step("the note", &DoorNoteLeft{ActorID: pc.ID, At: night}, "useful-5")
	if pc.Standing != 40 {
		t.Errorf("Standing %d, want 40", pc.Standing)
	}
}

func lotPost(id VillageObjectID, x int) *VillageObject {
	return &VillageObject{ID: id, AssetID: SurveyPostAssetID, Pos: WorldPos{X: float64(x)*TileSize + 1, Y: 1}}
}

// The player's letter goes on a free post, once, and everybody hears of it.
func TestUsefulHands_TheLetterOnThePost(t *testing.T) {
	w, pc, _ := usefulHands(t)
	delete(w.VillageObjects, "post")
	w.VillageObjects["post-a"], w.VillageObjects["post-b"] = lotPost("post-a", 0), lotPost("post-b", 20)
	w.VillageObjects["post-a"].Tags = []string{lotMarkPrefix + "W:wendy"}
	pc.DisplayName = "jefferey"
	w.StoryProgress[pc.ID] = map[StoryMissionID]*StoryProgress{"useful-5": {MissionID: "useful-5", OfferedAt: storyNow}}
	var heard []VillageObjectID
	w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
		if e, ok := evt.(*VillageObjectTagsUpdated); ok {
			heard = append(heard, e.ObjectID)
		}
	}))
	arrive := func(x int) {
		pc.Pos = TilePos{X: x, Y: 0}
		handleStoryEvent(w, &ActorArrived{ActorID: pc.ID, At: storyNow})
	}
	arrive(10)
	if open(w, pc) != "useful-5" || len(heard) != 0 {
		t.Fatal("ten tiles off is not at the lots")
	}
	arrive(3)
	if open(w, pc) != "" {
		t.Error("the beat is still open")
	}
	want := []string{lotMarkPrefix + "J:" + string(pc.ID)}
	if got := w.VillageObjects["post-b"].Tags; !slices.Equal(got, want) || len(w.VillageObjects["post-a"].Tags) != 1 || !slices.Equal(heard, []VillageObjectID{"post-b"}) {
		t.Errorf("the free post has %q, heard %v", got, heard)
	}
	markLot(w, pc, storyNow)
	if len(w.VillageObjects["post-b"].Tags) != 1 {
		t.Error("a second letter for the same player")
	}
	// More players than posts share one.
	markLot(w, &Actor{ID: "third", DisplayName: "Ödön"}, storyNow)
	if got := w.VillageObjects["post-a"].Tags; len(got) != 2 || got[1] != lotMarkPrefix+"+:third" {
		t.Errorf("the third player's letter: %q", got)
	}
	// A story begun anew takes the letter away, and only that one.
	if _, err := ResetStory(pc.ID, storyNow).Fn(w); err != nil {
		t.Fatal(err)
	}
	if len(w.VillageObjects["post-b"].Tags) != 0 || len(w.VillageObjects["post-a"].Tags) != 2 {
		t.Error("the letters after a reset")
	}
}

// breakable adds crates that can break, and says how many are broken.
func breakable(w *World) func() int {
	w.Assets["crate"] = &Asset{ID: "crate", Name: "Crate", Category: "prop", DefaultState: "whole", States: []AssetState{
		{State: "whole"},
		{State: "lid-off", Tags: []string{minorTagOf + "whole", minorTagForm + MinorFormCrate}},
	}}
	for _, id := range []VillageObjectID{"crate-1", "crate-2"} {
		w.VillageObjects[id] = &VillageObject{ID: id, AssetID: "crate", CurrentState: "whole"}
	}
	return func() int { return len(openMinorWorks(w)) }
}

type firstRoll struct{}

func (firstRoll) Float64() float64 { return 0 }

// Something is broken for a player who is to mend something, they read where, and hear of it
// when that changes. Not for one whose page is closed.
func TestUsefulHands_SomethingIsBroken(t *testing.T) {
	w, pc, rec := usefulHands(t)
	broken := breakable(w)
	night := time.Date(2026, 11, 3, 22, 0, 0, 0, time.UTC)
	pc.LastPCSeenAt = &night
	tend := func() int {
		before := len(storyChangedEvents(rec))
		tendStoryMending(w, night, firstRoll{})
		return len(storyChangedEvents(rec)) - before
	}
	if tend(); broken() != 0 {
		t.Fatal("broken before the beat is open")
	}
	handleStoryEvent(w, &WatchKept{ActorID: pc.ID, At: night})
	if text := w.storyViewFor(pc).Mission.Text; text != "Mend it." {
		t.Errorf("with nothing broken it reads %q", text)
	}
	if n := tend(); n != 1 || broken() != 1 {
		t.Fatalf("told %d times, %d broken, want one each", n, broken())
	}
	if text := w.storyViewFor(pc).Mission.Text; text != "Mend it. The lid of the crate has come loose." {
		t.Errorf("it reads %q", text)
	}
	if n := tend(); n != 0 || broken() != 1 {
		t.Errorf("a second pass told %d times, %d broken", n, broken())
	}
	// It mended itself meanwhile: another one.
	repairObject(w, openMinorWorks(w)[0], "", 0, night)
	if n := tend(); n > 1 || broken() != 1 {
		t.Errorf("after it mended itself: told %d times, %d broken", n, broken())
	}
	repairObject(w, openMinorWorks(w)[0], "", 0, night)
	pc.LastPCSeenAt = nil
	if n := tend(); n != 0 || broken() != 0 {
		t.Errorf("the page is closed: told %d times, %d broken", n, broken())
	}
}

func TestUsefulHands_WhoseHut(t *testing.T) {
	w, pc, _ := usefulHands(t)
	if text := w.storyViewFor(pc).Mission.Text; text != "The farmer has a hut." {
		t.Errorf("a hut of nobody's: %q", text)
	}
	w.Actors["moses"] = &Actor{ID: "moses", DisplayName: "Moses James"}
	w.VillageObjects["hut"].OwnerActorID = "moses"
	v := w.storyViewFor(pc)
	if v.Mission.Text != "Moses James has a hut." || strings.Contains(v.Unseen[0].Text, "{") {
		t.Errorf("it reads %q and %q", v.Mission.Text, v.Unseen[0].Text)
	}
}

// What a village does not have is passed over, wherever it stands in the chapter.
func TestUsefulHands_AVillageWithoutIt(t *testing.T) {
	noon := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		without func(*World)
		want    []StoryMissionID
	}{
		"everything":   {func(*World) {}, []StoryMissionID{"useful-1", "useful-3", "useful-4", "useful-2", "useful-5", "signs-1"}},
		"no lots":      {func(w *World) { delete(w.VillageObjects, "post") }, []StoryMissionID{"useful-1", "useful-3", "useful-4", "useful-2", "signs-1"}},
		"no cow":       {func(w *World) { delete(w.Actors, "cow") }, []StoryMissionID{"useful-1", "useful-4", "useful-2", "useful-5", "signs-1"}},
		"no breakable": {func(w *World) { delete(w.VillageObjects, "crate-1"); delete(w.VillageObjects, "crate-2") }, []StoryMissionID{"useful-1", "useful-3", "useful-4", "useful-5", "signs-1"}},
		"no hut":       {func(w *World) { delete(w.VillageObjects, "hut") }, []StoryMissionID{"useful-3", "useful-4", "useful-2", "useful-5", "signs-1"}},
	} {
		w, pc, _ := usefulHands(t)
		tc.without(w)
		w.StoryMissions["useful-1"].IsStart = false
		w.StoryMissions["useful-5"].NextID = "signs-1"
		w.StoryMissions["signs-1"] = &StoryMission{ID: "signs-1", Chapter: "Signs", Seq: 1, Trigger: StoryTriggerOmenWitnessed}
		before := &StoryMission{ID: "arrival-5", Chapter: "Arrival", Trigger: StoryTriggerSpokeWithVillager, NextID: "useful-1"}
		w.StoryMissions[before.ID] = before
		w.StoryProgress[pc.ID] = map[StoryMissionID]*StoryProgress{before.ID: {MissionID: before.ID, OfferedAt: noon}}
		var got []StoryMissionID
		for id := before.ID; ; {
			w.finishStoryMission(pc, w.StoryMissions[id], w.StoryProgress[pc.ID][id], noon, false)
			if id = open(w, pc); id == "" {
				break
			}
			got = append(got, id)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: the beats are %v, want %v", name, got, tc.want)
		}
		if w.startStory(pc, noon) {
			t.Errorf("%s: a load offers something more", name)
		}
	}
}

// The only thing that can break is broken, and somebody is at it: the village still has the beat.
func TestUsefulHands_TheOnlyBreakIsBeingMended(t *testing.T) {
	w, _, _ := usefulHands(t)
	delete(w.VillageObjects, "crate-2")
	breakForStory(w, storyNow, firstRoll{})
	w.Actors["hand"] = &Actor{ID: "hand", Kind: KindPC, SourceActivity: &SourceActivity{Kind: SourceActivityRepair, ObjectID: "crate-1", PublicWorks: true, Until: storyNow.Add(time.Hour)}}
	if brokenForStory(w) != nil {
		t.Fatal("nobody is at it")
	}
	if !storyBeatPossible(w, w.Actors["pc"], w.StoryMissions["useful-2"]) {
		t.Error("passed over")
	}
}

// A player who was in "Signs" when the chapter came gets it at the next load, beside the beat
// that is open. At its end nothing of "Signs" is offered or paid again.
func TestUsefulHands_APlayerWhoIsFurtherOn(t *testing.T) {
	noon := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	for _, signsDone := range []bool{false, true} {
		w, pc, _ := usefulHands(t)
		w.StoryMissions["useful-1"].IsStart = false
		w.StoryMissions["useful-5"].NextID = "signs-1"
		w.StoryMissions["arrival-5"] = &StoryMission{ID: "arrival-5", Chapter: "Arrival", Trigger: StoryTriggerSpokeWithVillager, NextID: "useful-1"}
		w.StoryMissions["signs-1"] = &StoryMission{ID: "signs-1", Chapter: "Signs", Seq: 1, Trigger: StoryTriggerOmenWitnessed, StandingReward: 15}
		signs := &StoryProgress{MissionID: "signs-1", OfferedAt: storyNow}
		if signsDone {
			signs.FinishedAt = storyNow
		}
		w.StoryProgress[pc.ID] = map[StoryMissionID]*StoryProgress{
			"arrival-5": {MissionID: "arrival-5", OfferedAt: storyNow, FinishedAt: storyNow}, "signs-1": signs}
		pc.Standing = 100
		w.startStory(pc, noon)
		rows := w.StoryProgress[pc.ID]
		if !rows["useful-1"].Open() || len(rows) != 3 {
			t.Fatalf("signs done %v: after the load %d rows", signsDone, len(rows))
		}
		if want := map[bool]StoryMissionID{false: "signs-1", true: "useful-1"}[signsDone]; open(w, pc) != want {
			t.Errorf("signs done %v: the page shows %s, want %s", signsDone, open(w, pc), want)
		}
		for _, id := range []StoryMissionID{"useful-1", "useful-3", "useful-4", "useful-2", "useful-5"} {
			w.finishStoryMission(pc, w.StoryMissions[id], rows[id], noon, false)
		}
		if pc.Standing != 150 || len(rows) != 7 || rows["signs-1"].Open() == signsDone {
			t.Errorf("signs done %v: at the end %d Standing, %d rows", signsDone, pc.Standing, len(rows))
		}
	}
}

// A chain that runs in a circle of beats the village cannot offer comes to an end.
func TestUsefulHands_ACircle(t *testing.T) {
	w, pc, _ := usefulHands(t)
	delete(w.VillageObjects, "hut")
	delete(w.VillageObjects, "post")
	first := &StoryMission{ID: "a", NextID: "b"}
	w.StoryMissions = map[StoryMissionID]*StoryMission{"a": first,
		"b": {ID: "b", Trigger: StoryTriggerWatchKept, NextID: "c"}, "c": {ID: "c", Trigger: StoryTriggerLotsVisited, NextID: "b"}}
	if next := w.storyBeatAfter(pc, first, storyNow); next != nil {
		t.Errorf("it offers %s", next.ID)
	}
}
