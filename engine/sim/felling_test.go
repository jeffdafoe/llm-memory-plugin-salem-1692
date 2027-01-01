package sim_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// felling_test.go: the trees of the western forest (LLM-1527). A tree is a crop
// whose states carry a season look as well as a growth stage.

// forestPeriodHours is the shipped regrowth: 28 days, so each of the three
// unripe stages lasts 224 hours.
const forestPeriodHours = 672

// forestStates builds the states of a tree the way LLM-1527-forest writes them:
// a stage's summer state carries only its growth tag, the others a season tag too.
func forestStates(looks map[string][]string) []sim.AssetState {
	var out []sim.AssetState
	id := 1
	for _, stage := range []string{"growth-4", "growth-1", "growth-2", "growth-3", "felled"} {
		out = append(out, sim.AssetState{ID: sim.AssetStateID(id), State: stage, Tags: []string{stage}})
		id++
		for _, look := range looks[stage] {
			out = append(out, sim.AssetState{ID: sim.AssetStateID(id), State: look + "-" + stage, Tags: []string{stage, "season-" + look}})
			id++
		}
	}
	return out
}

var (
	leafyLooks = []string{"autumn-clean", "autumn-leaves", "autumn-bare", "winter-clean", "winter-leaves", "winter-snowy-top", "winter-snowy"}
	stumpLooks = []string{"autumn", "winter", "winter-snowy"}
	forestOak  = &sim.Asset{ID: "forest-oak", Name: "Red Oak", DefaultState: "growth-4", States: forestStates(map[string][]string{
		"growth-1": stumpLooks, "felled": stumpLooks, "growth-2": leafyLooks, "growth-3": leafyLooks, "growth-4": leafyLooks,
	})}
	forestPine = &sim.Asset{ID: "forest-pine", Name: "White Pine", DefaultState: "growth-4", States: forestStates(map[string][]string{
		"growth-1": stumpLooks, "felled": stumpLooks, "growth-2": {"winter-snowy"}, "growth-3": {"winter-snowy"}, "growth-4": {"winter-snowy"},
	})}
)

// buildForestWorld plants one full-grown oak and one pine, owned by nobody, with
// a woodsman who has a forage line for logs and a smith who has none.
func buildForestWorld(t *testing.T) *sim.World {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Environment.Seed(sim.WorldEnvironment{}, sim.PhaseDay, sim.WorldSettings{
		SnowTierDusting: sim.DefaultSnowTierDusting, SnowTierLight: sim.DefaultSnowTierLight, SnowTierDeep: sim.DefaultSnowTierDeep,
	})
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"log": {Name: "log", DisplayLabel: "Log", DisplayLabelSingular: "log", DisplayLabelPlural: "logs", Category: sim.ItemCategoryMaterial},
	})
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{"forest-oak": forestOak, "forest-pine": forestPine})
	zero := 0
	tree := func(id, asset, name string, x float64) *sim.VillageObject {
		return &sim.VillageObject{
			ID: sim.VillageObjectID(id), DisplayName: name, AssetID: sim.AssetID(asset), CurrentState: "growth-4",
			LoiterOffsetX: &zero, LoiterOffsetY: &zero, Pos: sim.WorldPos{X: x, Y: 100},
			Refreshes: []*sim.ObjectRefresh{{
				AvailableQuantity: ip(6), MaxQuantity: ip(6), GatherItem: "log",
				RefreshMode: sim.RefreshModePeriodic, RefreshPeriodHours: ip(forestPeriodHours),
			}},
		}
	}
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"oak": tree("oak", "forest-oak", "Red Oak", 100), "pine": tree("pine", "forest-pine", "White Pine", 1000),
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"woodsman": {ID: "woodsman", Kind: sim.KindNPCStateful, DisplayName: "Woodsman", RestockPolicy: &sim.RestockPolicy{
			Restock: []sim.RestockEntry{{Item: "log", Source: sim.RestockSourceForage, Max: 12}},
		}},
		"smith": {ID: "smith", Kind: sim.KindNPCStateful, DisplayName: "Smith"},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go w.Run(ctx)
	return w
}

// TestFelling_OnlyWithALineForLogs: the wood belongs to nobody, but its trees are
// a trade good, so a man without the trade finds nothing there to take.
func TestFelling_OnlyWithALineForLogs(t *testing.T) {
	w := buildForestWorld(t)
	placeAtObjectPin(t, w, "smith", "oak")
	if _, err := w.Send(sim.StartHarvest("smith", 0)); !errors.Is(err, sim.ErrNoGatherSource) {
		t.Fatalf("the smith felled a tree: err = %v, want ErrNoGatherSource", err)
	}
}

// TestFelling_WholeTreeAndOneManOnly: asking for one log fells the whole tree, by
// the timed harvest and by the instant gather that a player's click uses. Of two men
// at one tree the first gets all of it and the second nothing.
func TestFelling_WholeTreeAndOneManOnly(t *testing.T) {
	w := buildForestWorld(t)
	placeAtObjectPin(t, w, "woodsman", "pine")
	if _, err := w.Send(sim.Gather("woodsman", 1, time.Now().UTC())); err != nil {
		t.Fatalf("Gather: %v", err)
	}
	mustSend(t, w, func(world *sim.World) {
		if n := world.Actors["woodsman"].Goods.Count("log"); n != 6 {
			t.Errorf("one log asked for, %d taken; want the whole tree, 6", n)
		}
		world.Actors["woodsman"].Goods.Set("log", 0)
		world.Actors["smith"].RestockPolicy = world.Actors["woodsman"].RestockPolicy
	})
	placeAtObjectPin(t, w, "woodsman", "oak")
	placeAtObjectPin(t, w, "smith", "oak")
	for _, id := range []sim.ActorID{"woodsman", "smith"} {
		if _, err := w.Send(sim.StartHarvest(id, 1)); err != nil {
			t.Fatalf("StartHarvest %s: %v", id, err)
		}
	}
	mustSend(t, w, func(world *sim.World) {
		// The tree falls once: one man goes on to cut it up, and the other is done there.
		down := time.Now().UTC().Add(sim.FellingDuration + time.Second)
		sim.CompleteDueSourceActivities(world, down)
		if busy, other := world.Actors["woodsman"].SourceActivity, world.Actors["smith"].SourceActivity; (busy == nil) == (other == nil) {
			t.Errorf("after the fall both or neither are at work: %v and %v", busy, other)
		}
		if n := world.Actors["woodsman"].Goods.Count("log") + world.Actors["smith"].Goods.Count("log"); n != 0 {
			t.Errorf("%d logs are taken before the tree is cut up", n)
		}
		sim.CompleteDueSourceActivities(world, down.Add(sim.CuttingUpDuration))
		a, b := world.Actors["woodsman"].Goods.Count("log"), world.Actors["smith"].Goods.Count("log")
		if a+b != 6 || a*b != 0 {
			t.Errorf("two men at one tree got %d and %d logs, want 6 for one of them", a, b)
		}
		if left := *world.VillageObjects["oak"].Refreshes[0].AvailableQuantity; left != 0 {
			t.Errorf("%d logs are left in a felled tree", left)
		}
	})
}

// TestFelling_TreeFallsAndGrowsBack drives the real path: he fells the tree, it lies
// there, he cuts it up for six logs, and there is a stump, then a sapling and a half-grown tree that cannot be felled,
// and a full tree after 28 days.
func TestFelling_TreeFallsAndGrowsBack(t *testing.T) {
	w := buildForestWorld(t)
	placeAtObjectPin(t, w, "woodsman", "oak")
	var done *sim.SourceActivityCompleted
	mustSend(t, w, func(world *sim.World) {
		world.Settings.VillageMonthOverride = 7
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if e, ok := evt.(*sim.SourceActivityCompleted); ok {
				done = e
			}
		}))
	})
	started := time.Now().UTC()
	res, err := w.Send(sim.StartHarvest("woodsman", 0))
	if err != nil {
		t.Fatalf("StartHarvest: %v", err)
	}
	until := res.(sim.SourceActivityStartResult).Until
	if took := until.Sub(started); took < sim.FellingDuration || took > sim.FellingDuration+5*time.Second {
		t.Errorf("felling takes %s, want %s", took, sim.FellingDuration)
	}

	fell := until.Add(time.Second)
	cut := fell.Add(sim.CuttingUpDuration)
	state := ""
	logs := 0
	mustSend(t, w, func(world *sim.World) {
		sim.CompleteDueSourceActivities(world, fell)
		if oak, act := world.VillageObjects["oak"], world.Actors["woodsman"].SourceActivity; oak.CurrentState != "felled" || *oak.Refreshes[0].AvailableQuantity != 6 || act == nil || !act.Until.Equal(cut) {
			t.Errorf("after the fall: oak = %q with %d logs, his work %+v; want it felled with 6, and him at it until %s", oak.CurrentState, *oak.Refreshes[0].AvailableQuantity, act, cut)
		}
		if done != nil {
			t.Errorf("he is told %+v before the tree is cut up", done)
		}
		sim.CompleteDueSourceActivities(world, cut)
		state = world.VillageObjects["oak"].CurrentState
		logs = world.Actors["woodsman"].Goods.Count("log")
	})
	if logs != 6 || state != "growth-1" {
		t.Fatalf("after felling: %d logs, oak = %q; want 6 and the stump", logs, state)
	}
	kinds := map[sim.ItemKind]*sim.ItemKindDef{"log": {Name: "log", DisplayLabelSingular: "log", DisplayLabelPlural: "logs"}}
	got := sim.SourceActivityCompletionNarration(kinds, done.Kind, done.Item, done.Qty, done.Attribute, done.SourceName, done.SourceDepleted)
	want := "You fell the Red Oak and cut it up; only the stump is left, and a new tree will grow there in time. You now have 6 logs more to carry."
	if got != want {
		t.Errorf("he is told %q, want %q", got, want)
	}

	for _, c := range []struct {
		hours int
		want  string
	}{{223, "growth-1"}, {225, "growth-2"}, {449, "growth-3"}, {671, "growth-3"}} {
		mustSend(t, w, func(world *sim.World) {
			sim.RegenObjectRefresh(world, cut.Add(time.Duration(c.hours)*time.Hour))
			state = world.VillageObjects["oak"].CurrentState
		})
		if state != c.want {
			t.Errorf("%d hours after: oak = %q, want %q", c.hours, state, c.want)
		}
		if _, err := w.Send(sim.StartHarvest("woodsman", 0)); !errors.Is(err, sim.ErrGatherableDepleted) {
			t.Errorf("%d hours after: err = %v, want ErrGatherableDepleted", c.hours, err)
		}
	}
	mustSend(t, w, func(world *sim.World) {
		sim.RegenObjectRefresh(world, cut.Add(673*time.Hour))
		state = world.VillageObjects["oak"].CurrentState
	})
	if state != "growth-4" {
		t.Errorf("after 28 days: oak = %q, want growth-4", state)
	}
}

// TestFelling_SecondManStops: a man who began to chop later stops when the tree falls,
// though his own time is not up, and the first goes on to cut it up.
func TestFelling_SecondManStops(t *testing.T) {
	w := buildForestWorld(t)
	mustSend(t, w, func(world *sim.World) { world.Actors["smith"].RestockPolicy = world.Actors["woodsman"].RestockPolicy })
	for _, id := range []sim.ActorID{"woodsman", "smith"} {
		placeAtObjectPin(t, w, id, "oak")
		if _, err := w.Send(sim.StartHarvest(id, 0)); err != nil {
			t.Fatalf("StartHarvest %s: %v", id, err)
		}
	}
	mustSend(t, w, func(world *sim.World) {
		stopped := 0
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if e, ok := evt.(*sim.SourceActivityCancelled); ok && e.ActorID == "smith" {
				stopped++
			}
		}))
		smith := world.Actors["smith"].SourceActivity
		smith.Until = smith.Until.Add(20 * time.Second)
		sim.CompleteDueSourceActivities(world, smith.Until.Add(-10*time.Second))
		if first := world.Actors["woodsman"].SourceActivity; first == nil || !first.CuttingUp {
			t.Errorf("the first man's work after the fall: %+v, want cutting up", first)
		}
		if world.Actors["smith"].SourceActivity != nil || stopped != 1 {
			t.Errorf("the second still chops (%+v), and his end was told %d times, want once", world.Actors["smith"].SourceActivity, stopped)
		}
	})
}

// TestFelling_LeftLying: a man who walks off leaves the tree as it lies. It stays so, in
// the season's look, and is the tree that a woodsman is sent to, however near another
// one stands. Cut up later, it takes only the cutting up.
func TestFelling_LeftLying(t *testing.T) {
	w := buildForestWorld(t)
	placeAtObjectPin(t, w, "woodsman", "oak")
	if _, err := w.Send(sim.StartHarvest("woodsman", 0)); err != nil {
		t.Fatalf("StartHarvest: %v", err)
	}
	mustSend(t, w, func(world *sim.World) {
		world.Settings.VillageMonthOverride = 7
		sim.CompleteDueSourceActivities(world, time.Now().UTC().Add(sim.FellingDuration+time.Second))
		world.Actors["woodsman"].SourceActivity = nil // as a walk does
		world.Settings.VillageMonthOverride = 1
		sim.RegenObjectRefresh(world, time.Now().UTC().Add(time.Hour))
		if oak := world.VillageObjects["oak"]; oak.CurrentState != "winter-felled" || !oak.Felled() {
			t.Errorf("an hour later in January: oak = %q, want winter-felled", oak.CurrentState)
		}
		pine := world.VillageObjects["pine"]
		if best, _, _, _ := sim.NearestWildForageSource(world.VillageObjects, pine.Pos.Tile(), "log"); best == nil || best.ID != "oak" {
			t.Errorf("beside the pine he is sent to %v, want the oak that lies felled", best)
		}
	})
	started := time.Now().UTC()
	res, err := w.Send(sim.StartHarvest("woodsman", 1)) // one log asked for is the whole tree
	if err != nil {
		t.Fatalf("StartHarvest at the felled tree: %v", err)
	}
	until := res.(sim.SourceActivityStartResult).Until
	if took := until.Sub(started); took < sim.CuttingUpDuration || took > sim.CuttingUpDuration+5*time.Second {
		t.Errorf("cutting up takes %s, want %s", took, sim.CuttingUpDuration)
	}
	mustSend(t, w, func(world *sim.World) {
		sim.CompleteDueSourceActivities(world, until.Add(time.Second))
		if n, state := world.Actors["woodsman"].Goods.Count("log"), world.VillageObjects["oak"].CurrentState; n != 6 || state != "winter-growth-1" {
			t.Errorf("after cutting up: %d logs, oak = %q; want 6 and the stump", n, state)
		}
	})
}

// TestForestTree_StageAndSeasonTogether: every stage follows the month and the
// snow, and a stage with fewer looks falls back along the chain (a pine keeps its
// green, a stump has one winter look).
func TestForestTree_StageAndSeasonTogether(t *testing.T) {
	w := buildForestWorld(t)
	for _, c := range []struct {
		month, snow, grownHours int // grownHours < 0: a full tree
		oak, pine               string
	}{
		{7, 0, -1, "growth-4", "growth-4"},
		{10, 0, -1, "autumn-leaves-growth-4", "growth-4"},
		{12, 0, -1, "winter-leaves-growth-4", "growth-4"},
		{1, 5, -1, "winter-snowy-top-growth-4", "winter-snowy-growth-4"},
		{1, 45, -1, "winter-snowy-growth-4", "winter-snowy-growth-4"},
		{10, 0, 1, "autumn-growth-1", "autumn-growth-1"},
		{12, 0, 1, "winter-growth-1", "winter-growth-1"},
		{1, 45, 1, "winter-snowy-growth-1", "winter-snowy-growth-1"},
		{10, 0, 300, "autumn-leaves-growth-2", "growth-2"},
		{1, 0, 300, "winter-clean-growth-2", "growth-2"},
		{1, 45, 500, "winter-snowy-growth-3", "winter-snowy-growth-3"},
	} {
		oak, pine := "", ""
		mustSend(t, w, func(world *sim.World) {
			world.Settings.VillageMonthOverride = c.month
			world.Environment.SnowCoverX100 = c.snow * 100
			now := time.Now().UTC()
			for _, id := range []sim.VillageObjectID{"oak", "pine"} {
				row := world.VillageObjects[id].Refreshes[0]
				row.AvailableQuantity, row.LastRefreshAt = ip(6), nil
				if c.grownHours >= 0 {
					cut := now.Add(-time.Duration(c.grownHours) * time.Hour)
					row.AvailableQuantity, row.LastRefreshAt = ip(0), &cut
				}
			}
			sim.RegenObjectRefresh(world, now)
			oak, pine = world.VillageObjects["oak"].CurrentState, world.VillageObjects["pine"].CurrentState
		})
		if oak != c.oak || pine != c.pine {
			t.Errorf("month %d, snow %d, %d hours grown: oak %q pine %q, want %q and %q", c.month, c.snow, c.grownHours, oak, pine, c.oak, c.pine)
		}
	}
}
