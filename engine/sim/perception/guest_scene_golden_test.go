package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// guest_scene_golden_test.go — LLM-1547: the first lines of a guest's prompt, and the cues
// that he shares with an invented traveler.

var bostonTime = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}()

func onDay(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, bostonTime).UTC()
}

// visitScene is Beverly with an Inn, a Tavern and a General Store that have their keepers in
// them and a Mill that has not, and the Topsfield road in the east. Josiah Thorne of Topsfield came at four on
// Tuesday, December 29, and means to leave on Wednesday morning. He is outdoors by the sign.
func visitScene(at time.Time, change func(*sim.Snapshot, *sim.ActorSnapshot)) *sim.Snapshot {
	snap := sightingBaseSnapshot()
	snap.PublishedAt, snap.VillageName, snap.VillageLocation = at, "Beverly", bostonTime
	local := at.In(bostonTime)
	minute := local.Hour()*60 + local.Minute()
	snap.LocalMinuteOfDay, snap.DawnMinute, snap.DuskMinute, snap.DawnDuskMinuteOK = &minute, 7*60, 19*60, true
	snap.LodgingBedtimeMinute = 22 * 60
	snap.Huddles = nil
	snap.KnownVillages = map[string]sim.KnownVillage{topsfieldID: {Name: "Topsfield", Open: true}}
	snap.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		"sign": {ID: "sign", AssetID: "post", DisplayName: "Topsfield road", LeadsTo: []string{topsfieldID}, Pos: sim.TilePos{X: 40, Y: 0}.Center()},
	}
	snap.Structures = map[sim.StructureID]*sim.Structure{}
	for name, p := range map[string]struct {
		x, y int
		tags []string
	}{
		"Inn": {10, 10, []string{sim.TagBusiness, "lodging"}}, "Tavern": {30, -2, []string{sim.TagBusiness, sim.VisitorTagTavern}},
		"General Store": {20, 0, []string{sim.TagBusiness}}, "Mill": {25, 20, []string{sim.TagBusiness}},
	} {
		id := strings.ToLower(name)
		snap.VillageObjects[sim.VillageObjectID(id)] = &sim.VillageObject{ID: sim.VillageObjectID(id), Pos: sim.TilePos{X: p.x, Y: p.y}.Center(), Tags: p.tags}
		snap.Structures[sim.StructureID(id)] = &sim.Structure{ID: sim.StructureID(id), DisplayName: name}
	}
	person := func(name, role, work string) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: name, Role: role, State: sim.StateIdle, Coins: 40, Needs: map[sim.NeedKey]int{},
			WorkStructureID: sim.StructureID(work), InsideStructureID: sim.StructureID(work), BusinessownerState: &sim.BusinessownerState{}}
	}
	snap.Actors = map[sim.ActorID]*sim.ActorSnapshot{
		"hannah": person("Hannah Boggs", "innkeeper", "inn"), "keeper": person("Josiah Thorne", "storekeeper", "general store"),
		"miller": person("Moses James", "miller", "mill"), "joanna": person("Joanna Emery", "tavernkeeper", "tavern"),
	}
	snap.Actors["miller"].InsideStructureID = "inn"
	guest := &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: "Josiah Thorne of Topsfield", State: sim.StateIdle, Coins: 40,
		Needs: map[sim.NeedKey]int{}, Pos: sim.TilePos{X: 39, Y: 0},
		Guest: &sim.GuestMark{VillageID: topsfieldID, VillageName: "Topsfield", HomeActorID: "keeper",
			Visit: sim.GuestVisit{Since: onDay(29, 16, 0), LeavesOn: onDay(30, 7, 0), Shop: "General Store", Count: 1}}}
	snap.Actors["guest"] = guest
	if change != nil {
		change(snap, guest)
	}
	return snap
}

// atTheInn puts him into the Inn, in conversation with Hannah.
func atTheInn(snap *sim.Snapshot, guest *sim.ActorSnapshot) {
	for _, a := range []*sim.ActorSnapshot{guest, snap.Actors["hannah"]} {
		a.InsideStructureID, a.CurrentHuddleID, a.Pos = "inn", sightHuddle, sim.TilePos{X: 10, Y: 10}
	}
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{sightHuddle: {ID: sightHuddle, Members: map[sim.ActorID]struct{}{"guest": {}, "hannah": {}}}}
}

// freeDay is the Wednesday of a visit of two nights: he came on Tuesday at four and goes home
// on Thursday. The Tavern is shut until three, its keeper asleep in it, and a shade tree
// stands by the road. He has walked to the Tavern twice this morning, and once to the General
// Store, where he had a word with the keeper.
func freeDay(at time.Time, change func(*sim.Snapshot, *sim.ActorSnapshot)) *sim.Snapshot {
	return visitScene(at, func(snap *sim.Snapshot, guest *sim.ActorSnapshot) {
		guest.Guest.Visit.LeavesOn = onDay(31, 7, 0)
		guest.Pos = sim.TilePos{X: 33, Y: 6}
		opens, closes := 15*60, 23*60
		joanna := snap.Actors["joanna"]
		joanna.State, joanna.ScheduleStartMin, joanna.ScheduleEndMin = sim.StateSleeping, &opens, &closes
		snap.VillageObjects["tree"] = &sim.VillageObject{ID: "tree", DisplayName: "Shade Tree", Pos: sim.TilePos{X: 36, Y: 12}.Center(),
			Refreshes: []*sim.ObjectRefresh{{Attribute: "tiredness", Amount: -2}}}
		walk := func(minutes int, to sim.StructureID) sim.ActionLogEntry {
			return sim.ActionLogEntry{ActorID: "guest", ActionType: sim.ActionTypeWalked, OccurredAt: onDay(30, 7, minutes), DestStructureID: to, StructureID: to, Text: snap.Structures[to].DisplayName}
		}
		snap.ActionLog = []sim.ActionLogEntry{
			{ActorID: "guest", ActionType: sim.ActionTypeWalked, OccurredAt: onDay(29, 17, 0), DestStructureID: "general store", StructureID: "general store", Text: "General Store"},
			walk(5, "tavern"), walk(10, "general store"),
			{ActorID: "guest", ActionType: sim.ActionTypeSpoke, OccurredAt: onDay(30, 7, 11), StructureID: "general store", HuddleID: "over", Text: "Good morning to you."},
			{ActorID: "keeper", ActionType: sim.ActionTypeWalked, OccurredAt: onDay(30, 7, 12), DestStructureID: "inn", StructureID: "inn", Text: "Inn"},
			walk(20, "tavern"),
		}
		if change != nil {
			change(snap, guest)
		}
	})
}

func init() {
	for name, c := range map[string]struct {
		summary string
		snap    func() *sim.Snapshot
	}{
		"guest_comes_in_by_the_road": {
			"Josiah Thorne of Topsfield has just come to Beverly and stands at the sign. The Mill has no keeper in it and is not named.",
			func() *sim.Snapshot { return visitScene(onDay(29, 16, 1), nil) },
		},
		"guest_at_the_inn_in_the_evening": {
			"He is with Hannah Boggs of Beverly at the Inn when it gets dark, and has no bed yet.",
			func() *sim.Snapshot { return visitScene(onDay(29, 19, 30), atTheInn) },
		},
		"guest_outdoors_in_the_evening": {
			"The same evening, and he is still at the road. The Tavern is named as the place for company and a bed.",
			func() *sim.Snapshot { return visitScene(onDay(29, 19, 30), nil) },
		},
		"guest_on_the_morning_he_goes_home": {
			"The night is over. The road home is named as a place that he can walk to.",
			func() *sim.Snapshot { return visitScene(onDay(30, 7, 5), atTheInn) },
		},
		"guest_on_the_morning_of_his_free_day": {
			"LLM-1637. He stays two nights, and this is the day between. The shut Tavern is no place to go to, he reads where he has been, and what the day is good for.",
			func() *sim.Snapshot { return freeDay(onDay(30, 9, 0), nil) },
		},
		"guest_with_a_keeper_on_his_free_day": {
			"LLM-1637. The same day, at the Inn with Hannah Boggs. He can ask her for some hours of work, with 40 coins in his purse.",
			func() *sim.Snapshot { return freeDay(onDay(30, 9, 0), atTheInn) },
		},
		"guest_without_a_shop_or_a_sign_here_again": {
			"Two nights, no shop at home, a village without a sign for his, and not his first visit.",
			func() *sim.Snapshot {
				return visitScene(onDay(30, 12, 0), func(snap *sim.Snapshot, guest *sim.ActorSnapshot) {
					delete(snap.VillageObjects, "sign")
					guest.Guest.Visit = sim.GuestVisit{Since: onDay(29, 16, 0), LeavesOn: onDay(31, 7, 0), Count: 2}
				})
			},
		},
	} {
		perceptionScenarios = append(perceptionScenarios, perceptionScenario{
			name: name, summary: "LLM-1547: " + c.summary,
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return c.snap(), "guest", []sim.WarrantMeta{{TriggerActorID: "guest", Reason: sim.GuestPaceWarrantReason{}}}
			},
		})
	}
}

// What he reads of his visit, at each hour of it.
func TestGuestScene_SinceWhenAndUntilWhen(t *testing.T) {
	leaves := map[string]time.Time{"one night": onDay(30, 7, 0), "three nights": onDay(32, 7, 0), "": {}}
	for _, c := range []struct {
		stay  string
		at    time.Time
		want  string
		going bool
	}{
		{"one night", onDay(29, 16, 0), " today to see the place and hear its news, and you mean to go home tomorrow morning.", false},
		{"one night", onDay(30, 2, 0), " yesterday to see the place and hear its news, and you mean to go home as soon as it is light.", false},
		{"one night", onDay(30, 7, 0), " yesterday to see the place and hear its news, and this is the morning you mean to go home.", true},
		{"one night", onDay(30, 11, 59), ", and this is the morning you mean to go home.", true},
		{"one night", onDay(30, 12, 0), ", and you meant to be on your way home before now.", true},
		{"one night", onDay(31, 9, 0), " two days ago to see the place and hear its news, and you meant to be on your way home before now.", true},
		{"three nights", onDay(29, 16, 0), ", and you mean to go home in three days, in the morning.", false},
		{"three nights", onDay(30, 9, 0), " yesterday to see the place and hear its news, and you mean to go home in two days, in the morning.", false},
		{"three nights", onDay(31, 9, 0), " two days ago to see the place and hear its news, and you mean to go home tomorrow morning.", false},
		{"", onDay(30, 9, 0), " to see the place and hear its news, and you mean to go home when you have done so.", false},
	} {
		snap := visitScene(c.at, func(_ *sim.Snapshot, g *sim.ActorSnapshot) {
			g.Guest.Visit.LeavesOn = leaves[c.stay]
		})
		text := Render(Build(snap, "guest", nil), DefaultRenderConfig()).EphemeralText
		if !strings.Contains(text, "You came in by the Topsfield road"+c.want) && !strings.Contains(text, c.want) {
			t.Errorf("%s, %s: no %q in\n%s", c.stay, c.at.In(bostonTime).Format("Mon 15:04"), c.want, text[:min(len(text), 700)])
		}
		if got := strings.Contains(text, "The Topsfield road takes you home (destination: the Topsfield road)."); got != c.going {
			t.Errorf("%s, %s: the way home is named: %v", c.stay, c.at.In(bostonTime).Format("Mon 15:04"), got)
		}
	}
}

// The section is for guests only, stands before everything else, and is not in what his home
// keeps of the turn.
func TestGuestScene_Where(t *testing.T) {
	snap := visitScene(onDay(29, 16, 1), nil)
	r := Render(Build(snap, "guest", nil), DefaultRenderConfig())
	if !strings.HasPrefix(r.EphemeralText, "You are Josiah Thorne, from Topsfield, and you are away from home. This is Beverly, another village") {
		t.Errorf("it begins with %q", r.EphemeralText[:min(len(r.EphemeralText), 200)])
	}
	if strings.Contains(r.Text+r.StableText, "away from home") {
		t.Error("it is in the part that is kept")
	}
	for _, id := range []sim.ActorID{"hannah", "keeper"} {
		if text := combinedPrompt(Render(Build(snap, id, nil), DefaultRenderConfig())); strings.Contains(text, "away from home") {
			t.Errorf("%s lives here and reads it", id)
		}
	}
}
