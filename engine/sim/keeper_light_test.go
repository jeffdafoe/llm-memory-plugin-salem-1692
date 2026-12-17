package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// keeper_light_test.go — LLM-1349: a workplace is lit at night only while its
// keeper is inside and awake.

// litAsset is a building with a day picture ("default") and a lit one ("lit"),
// like the Mill's or a house's.
func litAsset(id sim.AssetID, extraTags ...string) *sim.Asset {
	return &sim.Asset{
		ID: id, Name: string(id), Category: "structure", DefaultState: "default",
		States: []sim.AssetState{
			{ID: 1, State: "default", Tags: append([]string{sim.TagDayActive}, extraTags...)},
			{ID: 2, State: "lit", Tags: append([]string{sim.TagNightActive}, extraTags...)},
		},
	}
}

// keeperLightWorld loads a village at the given phase: a mill and a meeting
// house (each kept), a home, a market stall, and a business whose light is the
// lamplighter's. Every lit-or-dark building starts in litState, so a test picks
// the wrong starting picture on purpose. actors are in the world at load, as
// after a restart.
func keeperLightWorld(t *testing.T, phase sim.Phase, litState string, actors ...*sim.Actor) (*sim.World, *objEventCapture) {
	t.Helper()
	repo, handles := mem.NewRepository()
	_, _, settings, _ := mem.NewEnvironmentRepo().Load(context.Background())
	handles.Environment.Seed(sim.WorldEnvironment{}, phase, settings)
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"lit-a":   litAsset("lit-a"),
		"lamp-a":  litAsset("lamp-a", sim.TagLamplighterTarget),
		"stall-a": occupancyAsset("stall-a", 1, false),
	})
	place := func(id sim.VillageObjectID, asset sim.AssetID, state string, x float64, tags ...string) *sim.VillageObject {
		return &sim.VillageObject{ID: id, AssetID: asset, CurrentState: state, Pos: sim.WorldPos{X: x, Y: 100}, Tags: tags}
	}
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"mill":    place("mill", "lit-a", litState, 100, sim.TagBusiness),
		"shop":    place("shop", "lit-a", litState, 200, sim.TagBusiness),
		"meeting": place("meeting", "lit-a", litState, 300, sim.TagMeetingHouse),
		"home":    place("home", "lit-a", litState, 400),
		"lamp":    place("lamp", "lamp-a", litState, 500, sim.TagBusiness),
		"stall":   place("stall", "stall-a", "unoccupied", 600, sim.TagBusiness, sim.TagMarketStall),
	})
	structures := map[sim.StructureID]*sim.Structure{}
	for _, id := range []sim.StructureID{"mill", "shop", "meeting", "home", "lamp", "stall"} {
		structures[id] = &sim.Structure{ID: id, DisplayName: string(id)}
	}
	handles.Structures.Seed(structures)
	seeded := map[sim.ActorID]*sim.Actor{}
	for _, a := range actors {
		seeded[a.ID] = a
	}
	handles.Actors.Seed(seeded)

	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	events := &objEventCapture{}
	w.Subscribe(events) // must precede Run
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go w.Run(ctx)
	return w, events
}

// person is an awake villager who works at work and stands inside inside
// (either may be empty).
func person(id sim.ActorID, work, inside sim.StructureID) *sim.Actor {
	return &sim.Actor{
		ID: id, DisplayName: string(id), Kind: sim.KindNPCStateful, State: sim.StateIdle,
		WorkStructureID: work, InsideStructureID: inside,
	}
}

func wantPicture(t *testing.T, w *sim.World, id sim.VillageObjectID, want, when string) {
	t.Helper()
	if got := objState(w, id); got != want {
		t.Errorf("%s: %s = %q, want %q", when, id, got, want)
	}
}

func send(t *testing.T, w *sim.World, cmd sim.Command) {
	t.Helper()
	if _, err := w.Send(cmd); err != nil {
		t.Fatalf("command: %v", err)
	}
}

// Both kinds of kept building follow their keeper in and out, and the client is
// told each time.
func TestKeeperLight_FollowsKeeperInAndOut(t *testing.T) {
	for _, place := range []string{"mill", "meeting"} {
		t.Run(place, func(t *testing.T) {
			sid := sim.StructureID(place)
			oid := sim.VillageObjectID(place)
			w, events := keeperLightWorld(t, sim.PhaseNight, "default", person("keeper", sid, ""))
			wantPicture(t, w, oid, "default", "keeper out")

			moveActorInside(t, w, "keeper", sid)
			wantPicture(t, w, oid, "lit", "keeper in")

			moveActorInside(t, w, "keeper", "")
			wantPicture(t, w, oid, "default", "keeper gone")

			var told []string
			for _, evt := range events.snapshot() {
				if sc, ok := evt.(*sim.VillageObjectStateChanged); ok && sc.ObjectID == oid {
					told = append(told, sc.ToState)
				}
			}
			if len(told) != 2 || told[0] != "lit" || told[1] != "default" {
				t.Errorf("state changes sent = %v, want [lit default]", told)
			}
		})
	}
}

// Somebody who does not work there does not light the place, and does not keep
// it lit when the keeper goes.
func TestKeeperLight_OthersDoNotCount(t *testing.T) {
	w, _ := keeperLightWorld(t, sim.PhaseNight, "default",
		person("keeper", "mill", ""), person("guest", "shop", ""))

	moveActorInside(t, w, "guest", "mill")
	wantPicture(t, w, "mill", "default", "guest alone")

	moveActorInside(t, w, "keeper", "mill")
	wantPicture(t, w, "mill", "lit", "keeper joins the guest")

	moveActorInside(t, w, "keeper", "")
	wantPicture(t, w, "mill", "default", "keeper leaves the guest")
}

// A keeper who lives where he works darkens it going to bed, even with a guest
// up and about (the Inn at night), and lights it when he wakes, through the real
// sleep commands.
func TestKeeperLight_SleepAndWake(t *testing.T) {
	keeper := person("keeper", "mill", "mill")
	keeper.HomeStructureID = "mill"
	// With no schedule the bed-down takes him at any hour the test runs.
	w, _ := keeperLightWorld(t, sim.PhaseNight, "default", keeper, person("guest", "", "mill"))
	wantPicture(t, w, "mill", "lit", "awake")

	send(t, w, sim.AutoBedAtHomeNPCs(time.Now().UTC()))
	if got := w.Published().Actors["keeper"].State; got != sim.StateSleeping {
		t.Fatalf("keeper state = %q, want asleep", got)
	}
	wantPicture(t, w, "mill", "default", "asleep")

	send(t, w, sim.Command{Fn: func(world *sim.World) (any, error) {
		past := time.Now().Add(-time.Minute)
		world.Actors["keeper"].SleepingUntil = &past
		return nil, nil
	}})
	send(t, w, sim.WakeExpiredNPCSleepers(time.Now().UTC()))
	wantPicture(t, w, "mill", "lit", "awake again")
}

// A break is not leaving: the place stays lit.
func TestKeeperLight_BreakStaysLit(t *testing.T) {
	later := time.Now().Add(time.Hour)
	keeper := person("keeper", "mill", "")
	keeper.State, keeper.BreakUntil = sim.StateResting, &later
	w, _ := keeperLightWorld(t, sim.PhaseNight, "default", keeper)

	moveActorInside(t, w, "keeper", "mill")
	wantPicture(t, w, "mill", "lit", "keeper on a break")
}

// By day the lit picture is never used, whoever is in.
func TestKeeperLight_NeverByDay(t *testing.T) {
	w, _ := keeperLightWorld(t, sim.PhaseDay, "default", person("keeper", "mill", ""))
	moveActorInside(t, w, "keeper", "mill")
	wantPicture(t, w, "mill", "default", "keeper in by day")
}

// Dusk lights the places whose keeper is in and leaves the others dark; dawn
// puts every one back to its day picture. A home, which nobody keeps, still
// lights at dusk with nobody in it.
func TestKeeperLight_DuskAndDawn(t *testing.T) {
	w, _ := keeperLightWorld(t, sim.PhaseDay, "default",
		person("miller", "mill", "mill"), person("wright", "shop", ""))

	send(t, w, sim.ApplyPhaseTransition(sim.PhaseNight, false))
	wantPicture(t, w, "mill", "lit", "dusk, keeper in")
	waitForState(t, w, "home", "lit") // the bulk flip is asynchronous
	// That the shop has no flip still to come is TestKeeperLight_LeftOutOfTheBulkFlip.
	wantPicture(t, w, "shop", "default", "dusk, keeper out")
	wantPicture(t, w, "meeting", "default", "dusk, nobody keeps it")

	send(t, w, sim.ApplyPhaseTransition(sim.PhaseDay, false))
	wantPicture(t, w, "mill", "default", "dawn, keeper still in")
	waitForState(t, w, "home", "default")
}

// The bulk day/night flip leaves the kept places out and nothing else: a late
// timer must not light a place whose keeper has gone.
func TestKeeperLight_LeftOutOfTheBulkFlip(t *testing.T) {
	w, _ := keeperLightWorld(t, sim.PhaseDay, "default")
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return sim.DetermineTransitionFlips(world, sim.PhaseNight, ""), nil
	}})
	if err != nil {
		t.Fatalf("determine: %v", err)
	}
	got := flipIDs(res.([]sim.PendingFlip))
	if len(got) != 2 || got["home"] != "lit" || got["lamp"] != "lit" {
		t.Errorf("bulk flips = %v, want only home and lamp", got)
	}
}

// A building the lamplighter lights is his, and a market stall keeps its own
// open/closed pair: the keeper's coming changes neither to a lit picture.
func TestKeeperLight_LeavesLampsAndStallsAlone(t *testing.T) {
	w, _ := keeperLightWorld(t, sim.PhaseNight, "default",
		person("lampkeeper", "lamp", ""), person("vendor", "stall", ""))

	moveActorInside(t, w, "lampkeeper", "lamp")
	wantPicture(t, w, "lamp", "default", "keeper in, lamplighter's light")

	moveActorInside(t, w, "vendor", "stall")
	wantPicture(t, w, "stall", "occupied", "vendor in")
	moveActorInside(t, w, "vendor", "")
	wantPicture(t, w, "stall", "unoccupied", "vendor gone")
}

// A restart settles what the checkpoint saved: an empty or sleeping place saved
// lit goes dark, a kept one saved dark lights. A home is left as saved.
func TestKeeperLight_SettledOnLoad(t *testing.T) {
	asleep := person("wright", "shop", "shop")
	asleep.State = sim.StateSleeping
	later := time.Now().Add(time.Hour)
	asleep.SleepingUntil = &later
	people := func() []*sim.Actor {
		return []*sim.Actor{person("miller", "mill", "mill"), asleep, person("constable", "meeting", "")}
	}

	for _, saved := range []string{"lit", "default"} {
		w, _ := keeperLightWorld(t, sim.PhaseNight, saved, people()...)
		wantPicture(t, w, "mill", "lit", "saved "+saved+", keeper in")
		wantPicture(t, w, "shop", "default", "saved "+saved+", keeper asleep")
		wantPicture(t, w, "meeting", "default", "saved "+saved+", keeper out")
		wantPicture(t, w, "home", saved, "saved "+saved+", a home")
	}
}

// Giving a keeper another workplace, in the editor, moves the light with him.
func TestKeeperLight_WorkplaceChanged(t *testing.T) {
	w, _ := keeperLightWorld(t, sim.PhaseNight, "default",
		person("keeper", "mill", "mill"), person("other", "", "shop"))
	wantPicture(t, w, "mill", "lit", "keeper in")

	send(t, w, sim.SetActorWorkStructure("keeper", "shop"))
	wantPicture(t, w, "mill", "default", "he no longer works there")

	send(t, w, sim.SetActorWorkStructure("other", "shop"))
	wantPicture(t, w, "shop", "lit", "somebody inside now works there")
}

// Deleting a keeper in the editor darkens the place he was in.
func TestKeeperLight_KeeperDeleted(t *testing.T) {
	w, _ := keeperLightWorld(t, sim.PhaseNight, "default", person("keeper", "mill", "mill"))
	wantPicture(t, w, "mill", "lit", "keeper in")
	send(t, w, sim.DeleteActor("keeper"))
	wantPicture(t, w, "mill", "default", "keeper deleted")
}

// waitForState waits for an asynchronous flip to reach the published snapshot.
func waitForState(t *testing.T, w *sim.World, id sim.VillageObjectID, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if objState(w, id) == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s = %q after 2s, want %q", id, objState(w, id), want)
}
