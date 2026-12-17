package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// night_light_test.go — LLM-1349: a workplace is lit at night only while
// somebody awake is inside it.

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

// nightLightWorld loads a village at the given phase: a mill and a meeting
// house (workplaces), a home, a market stall, and a business whose light is the
// lamplighter's. Every lit-or-dark building starts in litState, so a test picks
// the wrong starting picture on purpose. actors are in the world at load, as
// after a restart.
func nightLightWorld(t *testing.T, phase sim.Phase, litState string, actors ...*sim.Actor) (*sim.World, *objEventCapture) {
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

// Both kinds of workplace follow the one person in and out, and the client is
// told each time.
func TestNightLight_FollowsPeopleInAndOut(t *testing.T) {
	for _, place := range []string{"mill", "meeting"} {
		t.Run(place, func(t *testing.T) {
			sid := sim.StructureID(place)
			oid := sim.VillageObjectID(place)
			w, events := nightLightWorld(t, sim.PhaseNight, "default", person("keeper", sid, ""))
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

// A full room keeps its light while the keeper is out for provisions (Jeff); it
// goes dark when the last one leaves.
func TestNightLight_KeeperStepsOutOfAFullRoom(t *testing.T) {
	w, events := nightLightWorld(t, sim.PhaseNight, "default",
		person("keeper", "mill", ""), person("guest", "shop", ""))

	moveActorInside(t, w, "keeper", "mill")
	moveActorInside(t, w, "guest", "mill")
	moveActorInside(t, w, "keeper", "")
	wantPicture(t, w, "mill", "lit", "keeper out, guest in")
	moveActorInside(t, w, "keeper", "mill")
	moveActorInside(t, w, "keeper", "")
	wantPicture(t, w, "mill", "lit", "keeper out again")

	moveActorInside(t, w, "guest", "")
	wantPicture(t, w, "mill", "default", "the guest goes too")

	changes := 0
	for _, evt := range events.snapshot() {
		if sc, ok := evt.(*sim.VillageObjectStateChanged); ok && sc.ObjectID == "mill" {
			changes++
		}
	}
	if changes != 2 {
		t.Errorf("the light changed %d times, want 2 (on, then off)", changes)
	}
}

// A player counts while connected. One who logs off stays in the world where
// they stood, and the next presence sweep puts the light out; it comes back
// with them, and goes when they sleep.
func TestNightLight_PlayerCountsWhileConnected(t *testing.T) {
	player := person("player", "", "mill")
	player.Kind = sim.KindPC
	w, _ := nightLightWorld(t, sim.PhaseNight, "default", player)
	set := func(change func(*sim.Actor)) {
		t.Helper()
		send(t, w, sim.Command{Fn: func(world *sim.World) (any, error) {
			change(world.Actors["player"])
			return nil, nil
		}})
		send(t, w, sim.SweepStalePCPresence(time.Now().UTC()))
	}
	wantPicture(t, w, "mill", "default", "just loaded, not connected")

	set(func(a *sim.Actor) { now := time.Now().UTC(); a.LastPCSeenAt = &now })
	wantPicture(t, w, "mill", "lit", "connected")

	set(func(a *sim.Actor) { old := time.Now().UTC().Add(-time.Hour); a.LastPCSeenAt = &old })
	wantPicture(t, w, "mill", "default", "logged off")

	set(func(a *sim.Actor) { now := time.Now().UTC(); a.LastPCSeenAt = &now })
	wantPicture(t, w, "mill", "lit", "back")

	set(func(a *sim.Actor) { a.State = sim.StateSleeping })
	wantPicture(t, w, "mill", "default", "asleep")
}

// The last one up darkens the place going to bed and lights it when he wakes,
// through the real sleep commands; somebody asleep in it already (a lodger) does
// not count.
func TestNightLight_SleepAndWake(t *testing.T) {
	keeper := person("keeper", "mill", "mill")
	keeper.HomeStructureID = "mill"
	// With no schedule the bed-down takes him at any hour the test runs.
	lodger := person("lodger", "", "mill")
	later := time.Now().Add(time.Hour)
	lodger.State, lodger.SleepingUntil = sim.StateSleeping, &later
	w, _ := nightLightWorld(t, sim.PhaseNight, "default", keeper, lodger)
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
func TestNightLight_BreakStaysLit(t *testing.T) {
	later := time.Now().Add(time.Hour)
	keeper := person("keeper", "mill", "")
	keeper.State, keeper.BreakUntil = sim.StateResting, &later
	w, _ := nightLightWorld(t, sim.PhaseNight, "default", keeper)

	moveActorInside(t, w, "keeper", "mill")
	wantPicture(t, w, "mill", "lit", "keeper on a break")
}

// By day the lit picture is never used, whoever is in.
func TestNightLight_NeverByDay(t *testing.T) {
	w, _ := nightLightWorld(t, sim.PhaseDay, "default", person("keeper", "mill", ""))
	moveActorInside(t, w, "keeper", "mill")
	wantPicture(t, w, "mill", "default", "keeper in by day")
}

// Dusk lights the places with somebody in and leaves the others dark; dawn puts
// every one back to its day picture. A home still lights at dusk with nobody in.
func TestNightLight_DuskAndDawn(t *testing.T) {
	w, _ := nightLightWorld(t, sim.PhaseDay, "default",
		person("miller", "mill", "mill"), person("wright", "shop", ""))

	send(t, w, sim.ApplyPhaseTransition(sim.PhaseNight, false))
	wantPicture(t, w, "mill", "lit", "dusk, somebody in")
	waitForState(t, w, "home", "lit") // the bulk flip is asynchronous
	// That the shop has no flip still to come is TestNightLight_LeftOutOfTheBulkFlip.
	wantPicture(t, w, "shop", "default", "dusk, nobody in")
	wantPicture(t, w, "meeting", "default", "dusk, nobody in")

	send(t, w, sim.ApplyPhaseTransition(sim.PhaseDay, false))
	wantPicture(t, w, "mill", "default", "dawn, still in")
	waitForState(t, w, "home", "default")
}

// The bulk day/night flip leaves the workplaces out and nothing else: a late
// timer must not light an empty one.
func TestNightLight_LeftOutOfTheBulkFlip(t *testing.T) {
	w, _ := nightLightWorld(t, sim.PhaseDay, "default")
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
// open/closed pair: somebody coming in changes neither to a lit picture.
func TestNightLight_LeavesLampsAndStallsAlone(t *testing.T) {
	w, _ := nightLightWorld(t, sim.PhaseNight, "default",
		person("lampkeeper", "lamp", ""), person("vendor", "stall", ""))

	moveActorInside(t, w, "lampkeeper", "lamp")
	wantPicture(t, w, "lamp", "default", "keeper in, lamplighter's light")

	moveActorInside(t, w, "vendor", "stall")
	wantPicture(t, w, "stall", "occupied", "vendor in")
	moveActorInside(t, w, "vendor", "")
	wantPicture(t, w, "stall", "unoccupied", "vendor gone")
}

// A restart settles what the checkpoint saved: an empty or sleeping place saved
// lit goes dark, one with somebody up in it saved dark lights. A home is left as
// saved.
func TestNightLight_SettledOnLoad(t *testing.T) {
	asleep := person("wright", "shop", "shop")
	asleep.State = sim.StateSleeping
	later := time.Now().Add(time.Hour)
	asleep.SleepingUntil = &later
	people := func() []*sim.Actor {
		return []*sim.Actor{person("miller", "mill", "mill"), asleep, person("constable", "meeting", "")}
	}

	for _, saved := range []string{"lit", "default"} {
		w, _ := nightLightWorld(t, sim.PhaseNight, saved, people()...)
		wantPicture(t, w, "mill", "lit", "saved "+saved+", keeper in")
		wantPicture(t, w, "shop", "default", "saved "+saved+", keeper asleep")
		wantPicture(t, w, "meeting", "default", "saved "+saved+", keeper out")
		wantPicture(t, w, "home", saved, "saved "+saved+", a home")
	}
}

// The sweep judges the light by its own clock, the one it judges presence by: a
// player just inside the cutoff counts, one just past it does not.
func TestNightLight_PlayerAtThePresenceCutoff(t *testing.T) {
	seen := time.Date(2026, 12, 17, 2, 0, 0, 0, time.UTC)
	player := person("player", "", "mill")
	player.Kind = sim.KindPC
	w, _ := nightLightWorld(t, sim.PhaseNight, "default", player)
	send(t, w, sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["player"].LastPCSeenAt = &seen
		return nil, nil
	}})
	cutoff := seen.Add(sim.DefaultPCPresenceStaleAfter)

	send(t, w, sim.SweepStalePCPresence(cutoff))
	wantPicture(t, w, "mill", "lit", "at the cutoff")

	send(t, w, sim.SweepStalePCPresence(cutoff.Add(time.Millisecond)))
	wantPicture(t, w, "mill", "default", "just past it")
}

// Deleting the one person in it, in the editor, darkens a place.
func TestNightLight_PersonDeleted(t *testing.T) {
	w, _ := nightLightWorld(t, sim.PhaseNight, "default", person("keeper", "mill", "mill"))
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
