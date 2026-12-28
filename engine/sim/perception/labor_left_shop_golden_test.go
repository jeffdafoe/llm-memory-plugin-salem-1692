package perception

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// labor_left_shop_golden_test.go — LLM-1358. The scene is Lewis Walker's on
// 2026-12-16: Josiah Thorne hired him in the Tavern at 20:00, he walked to the
// General Store, found it shut, and walked off. For the next 25 minutes every
// prompt told him that he was at Josiah's workplace and must stay put, while the
// same prompt said that he was inside the Tavern.
//
// The job and the positions come from a world that runs the real walks and the
// real arrival subscriber (leftShopRun), so the fixtures hold what the engine
// produces and not what a test author expects it to produce.

const (
	leftShopLewis  = sim.ActorID("lewis")
	leftShopJosiah = sim.ActorID("josiah")
	leftShopStore  = sim.StructureID("general_store")
	leftShopTavern = sim.StructureID("tavern")

	// Each line names the store, because his next move_to needs the name (LLM-1408).
	leftShopWaitingMarker  = "you're at their workplace, the General Store, waiting"
	leftShopGoMarker       = "make your way to their workplace, the General Store, and get to work"
	leftShopOwnerOutMarker = "You went to their workplace, the General Store, and they were not in."
)

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "worker_left_shut_shop_for_tavern",
			summary: "LLM-1358: Lewis Walker took a job for Josiah Thorne, found the General Store shut and walked to the " +
				"Tavern, where Josiah is. The job has not begun. The golden pins the line that says he went and Josiah was not " +
				"in: not that he is at the workplace, and not that he must go back to a shut shop.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return leftShopSnapshot(leftShopRun().inTavern, false)
			},
		},
		perceptionScenario{
			name: "worker_walking_away_from_shut_shop",
			summary: "LLM-1358: the same job, with Lewis still on his way from the shut General Store to the Tavern. No " +
				"arrival has happened since he left. The golden pins the same line for the walk.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return leftShopSnapshot(leftShopRun().walkingAway, false)
			},
		},
		perceptionScenario{
			name: "worker_left_shop_owner_now_in",
			summary: "LLM-1358: the same job, with Lewis in the Tavern and Josiah now at work in the General Store. Going " +
				"there starts the job, so the golden pins 'make your way to their workplace'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return leftShopSnapshot(leftShopRun().inTavern, true)
			},
		},
		perceptionScenario{
			name: "worker_waiting_at_shut_shop",
			summary: "LLM-1358: the same job, with Lewis at the door of the shut General Store. Here the waiting line is " +
				"true, and the golden pins that he keeps it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return leftShopSnapshot(leftShopRun().atShop, false)
			},
		},
	)
}

// leftShopMoment is the part of the world one turn would see: the job as the
// engine left it, and where the worker stands.
type leftShopMoment struct {
	offer    *sim.LaborOffer
	pos      sim.TilePos
	inside   sim.StructureID
	walkKind sim.MoveDestinationKind // "" when he stands still
	walkTo   sim.StructureID
}

type leftShopMoments struct {
	atShop, firstStep, walkingAway, inTavern, backAtShop leftShopMoment
}

// leftShopRun walks Lewis to the shut store, on to the Tavern and back to the
// store, and keeps the moments the tests render. It runs once: the matrix tests build every
// scenario many times. It panics on a failure because a scenario's build has no
// *testing.T.
var leftShopRun = sync.OnceValue(func() leftShopMoments {
	repo, handles := mem.NewRepository()
	grass := make([]byte, sim.StartMapW*sim.StartMapH)
	for i := range grass {
		grass[i] = sim.TerrainLightGrass
	}
	handles.Terrain.Seed(&sim.Terrain{Area: sim.StartArea(), Data: grass})
	handles.Assets.Seed(leftShopAssets())
	handles.VillageObjects.Seed(leftShopObjects())
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		leftShopStore:  plainStructure(leftShopStore, "General Store"),
		leftShopTavern: plainStructure(leftShopTavern, "Tavern"),
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		leftShopLewis: {
			ID: leftShopLewis, DisplayName: "Lewis Walker", Kind: sim.KindNPCStateful, State: sim.StateIdle,
			Pos:           sim.TilePos{X: 100, Y: 112},
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
		leftShopJosiah: {
			ID: leftShopJosiah, DisplayName: "Josiah Thorne", Kind: sim.KindNPCStateful, State: sim.StateIdle,
			WorkStructureID: leftShopStore,
			Pos:             sim.TilePos{X: 130, Y: 112},
			RecentActions:   sim.NewRingBuffer[sim.Action](4),
		},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		panic(fmt.Sprintf("leftShopRun: LoadWorld: %v", err))
	}
	sim.RegisterLaborArrivalSubscriber(w)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	defer func() { cancel(); <-done }()

	do := func(cmd sim.Command) any {
		res, err := w.Send(cmd)
		if err != nil {
			panic(fmt.Sprintf("leftShopRun: %v", err))
		}
		return res
	}
	now := time.Now().UTC()
	// The job as AcceptWork leaves it for a deal struck away from the shop.
	do(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.LaborLedger[39] = &sim.LaborOffer{
			ID: 39, WorkerID: leftShopLewis, EmployerID: leftShopJosiah,
			Reward: 10, DurationMin: 240, State: sim.LaborStateEnRoute,
			AcceptedAt: &now, EnRouteDeadline: now.Add(sim.LaborEnRouteWaitDefault),
		}
		return nil, nil
	}})
	moment := func() leftShopMoment {
		return do(sim.Command{Fn: func(world *sim.World) (any, error) {
			lewis := world.Actors[leftShopLewis]
			m := leftShopMoment{
				offer:  sim.CloneLaborOffer(world.LaborLedger[39]),
				pos:    lewis.Pos,
				inside: lewis.InsideStructureID,
			}
			if lewis.MoveIntent != nil {
				m.walkKind = lewis.MoveIntent.Destination.Kind
				m.walkTo = *lewis.MoveIntent.Destination.StructureID
			}
			return m, nil
		}}).(leftShopMoment)
	}
	// steps advances his walk until it ends, or by at most limit steps.
	steps := func(limit int) {
		for i := 0; i < limit; i++ {
			do(sim.EvaluateLocomotion(now))
			moving := do(sim.Command{Fn: func(world *sim.World) (any, error) {
				return world.Actors[leftShopLewis].MoveIntent != nil, nil
			}})
			if !moving.(bool) {
				return
			}
		}
	}

	var m leftShopMoments
	do(sim.MoveActor(leftShopLewis, sim.NewStructureVisitDestination(leftShopStore), false, now))
	steps(200)
	m.atShop = moment()
	do(sim.MoveActor(leftShopLewis, sim.NewStructureEnterDestination(leftShopTavern), false, now))
	m.firstStep = moment()
	steps(5)
	m.walkingAway = moment()
	steps(200)
	m.inTavern = moment()
	do(sim.MoveActor(leftShopLewis, sim.NewStructureVisitDestination(leftShopStore), false, now))
	steps(200)
	m.backAtShop = moment()
	return m
})

func leftShopAssets() map[sim.AssetID]*sim.Asset {
	doorX, doorY := 0, 0
	return map[sim.AssetID]*sim.Asset{
		"shop-asset": {
			ID: "shop-asset", Category: "structure",
			DoorOffsetX: &doorX, DoorOffsetY: &doorY,
			FootprintLeft: 2, FootprintRight: 2, FootprintTop: 3,
		},
	}
}

func leftShopObjects() map[sim.VillageObjectID]*sim.VillageObject {
	at := func(x, y int) sim.WorldPos {
		return sim.WorldPos{X: float64(x-sim.PadX) * sim.TileSize, Y: float64(y-sim.PadY) * sim.TileSize}
	}
	// Two tiles below the door, so that every wait tile around the pin is outdoors.
	loiterX, loiterY := 0, 2
	return map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(leftShopStore): {
			ID: sim.VillageObjectID(leftShopStore), AssetID: "shop-asset", DisplayName: "General Store",
			Pos: at(100, 100), EntryPolicy: sim.EntryPolicyOpen,
			LoiterOffsetX: &loiterX, LoiterOffsetY: &loiterY,
		},
		sim.VillageObjectID(leftShopTavern): {
			ID: sim.VillageObjectID(leftShopTavern), AssetID: "shop-asset", DisplayName: "Tavern",
			Pos: at(130, 100), EntryPolicy: sim.EntryPolicyOpen,
			LoiterOffsetX: &loiterX, LoiterOffsetY: &loiterY,
		},
	}
}

// leftShopSnapshot places one moment of the run in a snapshot with a fixed clock.
// Josiah is in the Tavern, away from his store, as he was that evening, or in his
// store when ownerIn is set.
func leftShopSnapshot(m leftShopMoment, ownerIn bool) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 20*60 + 5
	const huddle = sim.HuddleID("h1")
	offer := sim.CloneLaborOffer(m.offer)
	tavernInside := sim.TilePos{X: 130, Y: 99}
	lewis := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Lewis Walker",
		Role:              "wright",
		State:             sim.StateIdle,
		Pos:               m.pos,
		InsideStructureID: m.inside,
		MoveDestKind:      m.walkKind,
		Coins:             40,
		Needs:             map[sim.NeedKey]int{},
		Acquaintances:     map[string]sim.Acquaintance{"Josiah Thorne": {}},
	}
	josiah := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Josiah Thorne",
		Role:              "shopkeeper",
		State:             sim.StateIdle,
		Pos:               tavernInside,
		WorkStructureID:   leftShopStore,
		InsideStructureID: leftShopTavern,
		ScheduleStartMin:  dutyMinPtr(9 * 60),
		ScheduleEndMin:    dutyMinPtr(21 * 60),
		Coins:             60,
		Needs:             map[sim.NeedKey]int{},
		Acquaintances:     map[string]sim.Acquaintance{"Lewis Walker": {}},
	}
	lewis.MoveDestStructureID = m.walkTo
	snap := &sim.Snapshot{
		PublishedAt:      time.Date(2026, 12, 16, 20, 5, 0, 0, time.UTC),
		LocalMinuteOfDay: &now,
		DawnMinute:       7 * 60,
		DuskMinute:       19 * 60,
		DawnDuskMinuteOK: true,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{leftShopLewis: lewis, leftShopJosiah: josiah},
		Structures: map[sim.StructureID]*sim.Structure{
			leftShopStore:  plainStructure(leftShopStore, "General Store"),
			leftShopTavern: plainStructure(leftShopTavern, "Tavern"),
		},
		VillageObjects: leftShopObjects(),
		Assets:         leftShopAssets(),
		LaborLedger:    map[sim.LaborID]*sim.LaborOffer{offer.ID: offer},
		ItemKinds:      foodDrinkCatalog(),
	}
	if ownerIn {
		josiah.InsideStructureID = leftShopStore
		josiah.Pos = sim.TilePos{X: 100, Y: 99}
	}
	if m.inside == josiah.InsideStructureID {
		lewis.CurrentHuddleID = huddle
		josiah.CurrentHuddleID = huddle
		snap.Huddles = map[sim.HuddleID]*sim.Huddle{
			huddle: {ID: huddle, Members: map[sim.ActorID]struct{}{leftShopLewis: {}, leftShopJosiah: {}}},
		}
	}
	return snap, leftShopLewis, nil
}

// TestLeftShopRunReachesItsMoments checks the moments themselves, so that a
// change to the walks cannot leave the goldens on the wrong scene.
func TestLeftShopRunReachesItsMoments(t *testing.T) {
	m := leftShopRun()
	for name, o := range map[string]*sim.LaborOffer{
		"at the shop": m.atShop.offer, "first step": m.firstStep.offer, "walking away": m.walkingAway.offer,
		"in the Tavern": m.inTavern.offer, "back at the shop": m.backAtShop.offer,
	} {
		if o.State != sim.LaborStateEnRoute {
			t.Errorf("%s: job state = %q, want en_route", name, o.State)
		}
	}
	pin, ok := sim.ObjectLoiterPin(leftShopObjects(), leftShopAssets(), sim.VillageObjectID(leftShopStore))
	if !ok {
		t.Fatal("the store has no loiter pin")
	}
	if m.atShop.inside != "" || m.atShop.pos.Chebyshev(pin) > sim.LoiterAttributionTiles || !m.atShop.offer.EnRouteWaiting {
		t.Errorf("at the shop: pos %v inside %q waiting %v, want outdoors at the pin %v and waiting",
			m.atShop.pos, m.atShop.inside, m.atShop.offer.EnRouteWaiting, pin)
	}
	if m.firstStep.pos != m.atShop.pos || m.firstStep.walkTo != leftShopTavern {
		t.Errorf("first step: pos %v walking to %q, want still at %v and bound for the Tavern", m.firstStep.pos, m.firstStep.walkTo, m.atShop.pos)
	}
	if m.walkingAway.walkTo != leftShopTavern {
		t.Errorf("walking away: walking to %q, want the Tavern", m.walkingAway.walkTo)
	}
	if b := m.backAtShop; b.inside != "" || b.walkKind != "" || b.pos.Chebyshev(pin) > sim.LoiterAttributionTiles {
		t.Errorf("back at the shop: pos %v inside %q walking %q, want standing at the pin %v", b.pos, b.inside, b.walkKind, pin)
	}
	if m.walkingAway.inside != "" || m.walkingAway.pos.Chebyshev(pin) <= sim.LoiterAttributionTiles {
		t.Errorf("walking away: pos %v inside %q, want outdoors and off the pin %v", m.walkingAway.pos, m.walkingAway.inside, pin)
	}
	if m.inTavern.inside != leftShopTavern {
		t.Errorf("in the Tavern: inside %q", m.inTavern.inside)
	}
}

// TestLeftShopLineFollowsPosition: each scene shows its own line and neither of
// the other two.
func TestLeftShopLineFollowsPosition(t *testing.T) {
	markers := []string{leftShopWaitingMarker, leftShopOwnerOutMarker, leftShopGoMarker}
	want := map[string]string{
		"worker_waiting_at_shut_shop":        leftShopWaitingMarker,
		"worker_walking_away_from_shut_shop": leftShopOwnerOutMarker,
		"worker_left_shut_shop_for_tavern":   leftShopOwnerOutMarker,
		"worker_left_shop_owner_now_in":      leftShopGoMarker,
	}
	seen := 0
	for _, sc := range perceptionScenarios {
		line, ok := want[sc.name]
		if !ok {
			continue
		}
		seen++
		out := renderScenario(sc)
		for _, m := range markers {
			if got := strings.Contains(out, m); got != (m == line) {
				t.Errorf("%s: %q shown = %v, want %v", sc.name, m, got, m == line)
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("found %d of %d scenarios", seen, len(want))
	}
}

// TestBuildLaborEnRoute_WhereHeIs covers the positions that have no golden of their
// own.
func TestBuildLaborEnRoute_WhereHeIs(t *testing.T) {
	run := leftShopRun()
	nextDoor := run.atShop
	nextDoor.inside = "next_door"
	cases := []struct {
		name              string
		moment            leftShopMoment
		ownerIn           bool
		waiting, ownerOut bool
	}{
		{name: "first step away, still at the pin", moment: run.firstStep, ownerOut: true},
		{name: "came back, owner still out", moment: run.backAtShop, waiting: true},
		{name: "at the door, owner at work", moment: run.atShop, ownerIn: true},
		{name: "inside the building next door, in reach of the pin", moment: nextDoor, ownerOut: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, lewis, _ := leftShopSnapshot(tc.moment, tc.ownerIn)
			v := buildLaborEnRoute(snap, lewis)
			if v == nil {
				t.Fatal("no en_route view")
			}
			if v.Waiting != tc.waiting || v.FoundOwnerOut != tc.ownerOut {
				t.Errorf("Waiting=%v FoundOwnerOut=%v, want %v and %v", v.Waiting, v.FoundOwnerOut, tc.waiting, tc.ownerOut)
			}
		})
	}
}

// TestBuildLaborEnRoute_Place: the view carries the employer's workplace by name, and
// workplaceLabel's fallback when the workplace has none (LLM-1408).
func TestBuildLaborEnRoute_Place(t *testing.T) {
	snap, lewis, _ := leftShopSnapshot(leftShopRun().inTavern, false)
	if v := buildLaborEnRoute(snap, lewis); v == nil || v.Place != "the General Store" {
		t.Fatalf("view = %+v, want Place %q", v, "the General Store")
	}
	snap.Actors[leftShopJosiah].WorkStructureID = "nowhere"
	if v := buildLaborEnRoute(snap, lewis); v == nil || v.Place != unnamedWorkplace {
		t.Fatalf("view = %+v, want Place %q", v, unnamedWorkplace)
	}
}

// TestRenderLaborEnRoute_NamesWorkplace: each of the three lines that send or hold
// the worker names the workplace, so his move_to has a target; with no name the
// lines read as they did before LLM-1408, and the court line never changes.
func TestRenderLaborEnRoute_NamesWorkplace(t *testing.T) {
	nameOf := func(sim.ActorID) string { return "Josiah Thorne" }
	render := func(v LaborEnRouteView) string {
		var b strings.Builder
		v.Employer = leftShopJosiah
		renderLaborEnRoute(&b, &v, nameOf)
		return b.String()
	}
	const (
		goLine   = "You've taken on a job for Josiah Thorne — make your way to their workplace%s and get to work once you are there (if they aren't in yet, wait for them); you are paid once the work is done.\n"
		waiting  = "You've taken on a job for Josiah Thorne and you're at their workplace%s waiting for them to arrive so you can start — stay put until they do; you are paid once the work is done.\n"
		ownerOut = "You've taken on a job for Josiah Thorne. You went to their workplace%s and they were not in. The work can begin once you are both there; you are paid once it is done.\n"
		atCourt  = "You've taken on a job for Josiah Thorne at their workplace. It has not begun yet.\n"
	)
	cases := []struct {
		name string
		view LaborEnRouteView
		line string
	}{
		{name: "go", line: goLine},
		{name: "waiting", view: LaborEnRouteView{Waiting: true}, line: waiting},
		{name: "owner out", view: LaborEnRouteView{FoundOwnerOut: true}, line: ownerOut},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			named := tc.view
			named.Place = "the General Store"
			if got, want := render(named), fmt.Sprintf(tc.line, ", the General Store,"); got != want {
				t.Errorf("named:\n got %q\nwant %q", got, want)
			}
			for _, place := range []string{unnamedWorkplace, ""} {
				unnamed := tc.view
				unnamed.Place = place
				if got, want := render(unnamed), fmt.Sprintf(tc.line, ""); got != want {
					t.Errorf("Place %q:\n got %q\nwant %q", place, got, want)
				}
			}
		})
	}
	for _, place := range []string{"the General Store", unnamedWorkplace} {
		if got := render(LaborEnRouteView{Place: place, AtCourt: true, Waiting: true}); got != atCourt {
			t.Errorf("at court, Place %q:\n got %q\nwant %q", place, got, atCourt)
		}
	}
}
