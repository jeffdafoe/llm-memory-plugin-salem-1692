package sim

import (
	"reflect"
	"testing"
	"time"
)

// story_hours_test.go — LLM-1537: a chapter's beats that carry a part of the day
// are offered by the hour, not in one fixed chain.

// storyChapterByHour is chapter 1 as the LLM-1537 migration leaves it, and the
// first beat of chapter 2.
func storyChapterByHour() map[StoryMissionID]*StoryMission {
	out := storyChapterOne()
	for id, row := range map[StoryMissionID]struct {
		part StoryPartOfDay
		seq  int
	}{
		"arrival-1": {StoryPartEvening, 1},
		"arrival-2": {StoryPartEvening, 2},
		"arrival-3": {StoryPartEvening, 3},
		"arrival-5": {StoryPartDay, 4},
		"arrival-4": {StoryPartDay, 5},
	} {
		out[id].PartOfDay, out[id].Seq, out[id].NextID = row.part, row.seq, "signs-1"
	}
	out["signs-1"] = &StoryMission{ID: "signs-1", Chapter: "Signs", Seq: 1, Title: "Go About Your Days", OfferText: "go", DoneText: "odd",
		Trigger: StoryTriggerOmenWitnessed, StandingReward: 15}
	return out
}

func storyHoursWorld(t *testing.T) (*World, *Actor) {
	t.Helper()
	w, pc, _ := storyTestWorld(t)
	w.StoryMissions = storyChapterByHour()
	w.Settings.DawnTime, w.Settings.DuskTime, w.Settings.Location = "07:00", "19:00", time.UTC
	return w, pc
}

func storyAt(hour, minute int) time.Time {
	return time.Date(2026, 11, 2, hour, minute, 0, 0, time.UTC)
}

// openBeat is the one beat the player has to do; more than one fails the test.
func openBeat(t *testing.T, w *World, pc *Actor) StoryMissionID {
	t.Helper()
	var open []StoryMissionID
	for id, p := range w.StoryProgress[pc.ID] {
		if p.Open() {
			open = append(open, id)
		}
	}
	if len(open) > 1 {
		t.Fatalf("open beats = %v, want one at a time", open)
	}
	if len(open) == 0 {
		return ""
	}
	return open[0]
}

// playChapter starts the story at the first hour and finishes each beat live at
// the next one. It returns the beats in the order the player got them.
func playChapter(t *testing.T, w *World, pc *Actor, start time.Time, finishes ...time.Time) []StoryMissionID {
	t.Helper()
	w.StartStoryForPC(pc, start)
	got := []StoryMissionID{openBeat(t, w, pc)}
	for _, at := range finishes {
		m := w.StoryMissions[openBeat(t, w, pc)]
		if m == nil {
			t.Fatalf("nothing open after %v", got)
		}
		if !w.finishStoryBeatsByTrigger(pc, m.Trigger, nil, at) {
			t.Fatalf("%s did not finish", m.ID)
		}
		got = append(got, openBeat(t, w, pc))
	}
	return got
}

func TestStoryFirstBeatsFollowTheHour(t *testing.T) {
	const camp, fire, night, meal, talk, next = "arrival-1", "arrival-2", "arrival-3", "arrival-4", "arrival-5", "signs-1"
	tomorrow := func(hour int) time.Time { return storyAt(hour, 0).Add(24 * time.Hour) }
	for _, c := range []struct {
		name     string
		start    time.Time
		finishes []time.Time
		want     []StoryMissionID
	}{
		{"a day from the morning", storyAt(9, 0),
			[]time.Time{storyAt(10, 0), storyAt(12, 0), storyAt(18, 0), storyAt(19, 30), storyAt(22, 0)},
			[]StoryMissionID{talk, meal, camp, fire, night, next}},
		{"after dusk", storyAt(20, 0),
			[]time.Time{storyAt(20, 30), storyAt(21, 0), storyAt(23, 0), tomorrow(9), tomorrow(12)},
			[]StoryMissionID{camp, fire, night, talk, meal, next}},
		{"in the small hours", storyAt(3, 0), nil, []StoryMissionID{camp}},
		{"at dawn", storyAt(7, 0), nil, []StoryMissionID{talk}},
		{"a minute before dusk", storyAt(18, 59), nil, []StoryMissionID{talk}},
		{"at dusk", storyAt(19, 0), nil, []StoryMissionID{camp}},
		// The talk stays open over the dusk; then the evening's beats, and the meal last.
		{"dusk falls on the talk", storyAt(18, 0),
			[]time.Time{storyAt(20, 0), storyAt(20, 30), storyAt(21, 0), storyAt(23, 0), tomorrow(9)},
			[]StoryMissionID{talk, camp, fire, night, meal, next}},
		// The camp is up in the evening, the fire not lit till morning.
		{"dawn comes before the night's sleep", storyAt(21, 0),
			[]time.Time{storyAt(22, 0), tomorrow(8), tomorrow(9), tomorrow(12), tomorrow(22)},
			[]StoryMissionID{camp, fire, talk, meal, night, next}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, pc := storyHoursWorld(t)
			got := playChapter(t, w, pc, c.start, c.finishes...)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("beats = %v\nwant    %v", got, c.want)
			}
			if len(c.finishes) == 5 && pc.Standing != 50 {
				t.Errorf("Standing = %d after the chapter, want 50 in any order", pc.Standing)
			}
		})
	}
}

// What the world already shows done is caught up when its turn comes, and the
// next beat by the hour is offered in the same pass.
func TestStoryByHourCatchesUp(t *testing.T) {
	w, pc := storyHoursWorld(t)
	pitchTestTent(w, pc)
	lightTestFire(w, pc) // burns till 21:00
	got := playChapter(t, w, pc, storyAt(17, 0), storyAt(17, 30), storyAt(18, 0))
	if want := []StoryMissionID{"arrival-5", "arrival-4", "arrival-3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("beats = %v, want %v", got, want)
	}
	for _, id := range []StoryMissionID{"arrival-1", "arrival-2"} {
		if p := w.StoryProgress[pc.ID][id]; p == nil || p.Open() || !p.CaughtUp {
			t.Errorf("%s = %+v, want caught up", id, p)
		}
	}
	if pc.Standing != 40 {
		t.Errorf("Standing = %d, want 40 for the four beats", pc.Standing)
	}
}

// A player in the middle of the old chain when the hours come in: the open beat
// stays, and after it they get what fits the hour, once.
func TestStoryByHourTakesOverTheOldChain(t *testing.T) {
	w, pc := storyHoursWorld(t)
	pc.Standing = 10
	w.StoryProgress[pc.ID] = map[StoryMissionID]*StoryProgress{
		"arrival-1": {MissionID: "arrival-1", OfferedAt: storyAt(1, 0), FinishedAt: storyAt(1, 0), CaughtUp: true},
		"arrival-2": {MissionID: "arrival-2", OfferedAt: storyAt(1, 0)},
	}
	w.startStory(pc, storyAt(9, 0))
	if got := openBeat(t, w, pc); got != "arrival-2" {
		t.Fatalf("after the load: %q, want the fire still open", got)
	}
	w.finishStoryBeatsByTrigger(pc, StoryTriggerCampFireLit, nil, storyAt(10, 0))
	for _, at := range []time.Time{storyAt(10, 1), storyAt(23, 0)} { // two more loads, one by night
		w.startStory(pc, at)
		if got := openBeat(t, w, pc); got != "arrival-5" || pc.Standing != 20 || len(w.StoryProgress[pc.ID]) != 3 {
			t.Errorf("load at %s: %q open, Standing %d, %d rows; want the talk, 20 and 3",
				at.Format("15:04"), got, pc.Standing, len(w.StoryProgress[pc.ID]))
		}
	}
}

// startStory also runs for every player at each load.
func TestStoryByHourAtLoad(t *testing.T) {
	done := func(id StoryMissionID) *StoryProgress {
		return &StoryProgress{MissionID: id, OfferedAt: storyAt(1, 0), FinishedAt: storyAt(2, 0)}
	}
	open := func(id StoryMissionID) *StoryProgress {
		return &StoryProgress{MissionID: id, OfferedAt: storyAt(2, 0)}
	}
	for _, c := range []struct {
		name string
		at   time.Time
		rows []*StoryProgress
		want StoryMissionID
		n    int // rows after the load
	}{
		{"in the middle of the old chain, by day", storyAt(12, 0), []*StoryProgress{done("arrival-1"), open("arrival-2")}, "arrival-2", 2},
		{"began by day, loaded by night", storyAt(23, 0), []*StoryProgress{done("arrival-5"), open("arrival-4")}, "arrival-4", 2},
		{"a crash lost the next offer, by day", storyAt(12, 0), []*StoryProgress{done("arrival-1")}, "arrival-5", 2},
		{"a crash lost the next offer, by night", storyAt(23, 0), []*StoryProgress{done("arrival-1")}, "arrival-2", 2},
		{"the chapter done, the next one never offered", storyAt(12, 0),
			[]*StoryProgress{done("arrival-1"), done("arrival-2"), done("arrival-3"), done("arrival-4"), done("arrival-5")}, "signs-1", 6},
		{"both chapters done", storyAt(12, 0),
			[]*StoryProgress{done("arrival-1"), done("arrival-2"), done("arrival-3"), done("arrival-4"), done("arrival-5"), done("signs-1")}, "", 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, pc := storyHoursWorld(t)
			rows := map[StoryMissionID]*StoryProgress{}
			for _, p := range c.rows {
				rows[p.MissionID] = p
			}
			w.StoryProgress[pc.ID] = rows
			for i := 0; i < 2; i++ { // a second load changes nothing
				w.startStory(pc, c.at)
				if got := openBeat(t, w, pc); got != c.want || len(rows) != c.n {
					t.Errorf("load %d: open %q with %d rows, want %q with %d", i+1, got, len(rows), c.want, c.n)
				}
			}
		})
	}
}
