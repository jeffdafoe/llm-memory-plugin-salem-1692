package handlers

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// party_guest_hire_e2e_test.go — LLM-1351, through a real party. Josiah Thorne, on shift
// and away from his store, has offered Lewis Walker a job in the Tavern when an operator
// calls the villagers there. While the party lasts neither the hiring tool nor the answer
// tools are shown; they are back when it is over.

func buildPartyTavernWorld(t *testing.T, now time.Time) (*sim.World, func()) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"tavern": {ID: "tavern", DisplayName: "Tavern"},
		"store":  {ID: "store", DisplayName: "General Store"},
	})
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{"bldg-asset": {ID: "bldg-asset", Category: "structure"}})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"tavern": {ID: "tavern", AssetID: "bldg-asset", Pos: sim.WorldPos{X: 160, Y: 160}, Tags: []string{sim.VisitorTagTavern}},
		"store":  {ID: "store", AssetID: "bldg-asset", Pos: sim.WorldPos{X: 960, Y: 960}},
	})
	person := func(id sim.ActorID, name string, work sim.StructureID, from, to int) *sim.Actor {
		return &sim.Actor{
			ID: id, DisplayName: name, Kind: sim.KindNPCStateful, State: sim.StateIdle, Coins: 50,
			InsideStructureID: "tavern", WorkStructureID: work,
			ScheduleStartMin: &from, ScheduleEndMin: &to,
			Acquaintances: map[string]sim.Acquaintance{"Josiah Thorne": {}, "Lewis Walker": {}},
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		}
	}
	lewis := person("lewis", "Lewis Walker", "", 0, 0)
	lewis.Attributes = map[string][]byte{sim.AttrWorker: nil, sim.AttrFiddler: nil}
	john := person("john", "John Ellis", "tavern", 0, 1440)
	john.BusinessownerState = &sim.BusinessownerState{}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"john":   john,
		"josiah": person("josiah", "Josiah Thorne", "store", 0, 1440),
		"lewis":  lewis,
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	stop := func() { cancel(); <-done }
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		// Lewis keeps hours that are over by now, whatever the time of day the test runs.
		at := now.In(world.Settings.Location)
		minute := at.Hour()*60 + at.Minute()
		from, to := (minute+1440-180)%1440, (minute+1440-120)%1440
		world.Actors["lewis"].ScheduleStartMin, world.Actors["lewis"].ScheduleEndMin = &from, &to
		return nil, nil
	}}); err != nil {
		stop()
		t.Fatalf("set Lewis's hours: %v", err)
	}
	return w, stop
}

func TestPartyGuestIsOfferedNoWorkTools(t *testing.T) {
	now := time.Now().UTC()
	w, stop := buildPartyTavernWorld(t, now)
	defer stop()
	r := laborToolRegistry(t)
	send := func(what string, cmd sim.Command) any {
		t.Helper()
		res, err := w.Send(cmd)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		return res
	}
	wantTools := func(when string, who sim.ActorID, tool string, want bool) {
		t.Helper()
		if got := advertisedTo(t, r, w, who)[tool]; got != want {
			t.Errorf("%s: %s has %s = %v, want %v", when, who, tool, got, want)
		}
	}

	wantTools("before the party", "josiah", "offer_work", true)
	offerCmd, err := HandleOfferWork(HandlerInput{
		ActorID: "josiah", AttemptID: "tk-1",
		Args: OfferWorkArgs{Worker: "Lewis Walker", Reward: 10, DurationMinutes: 240, Starts: sim.LaborStartNow},
	})
	if err != nil {
		t.Fatalf("HandleOfferWork: %v", err)
	}
	offer := send("offer", offerCmd).(sim.LaborOfferResult)
	wantTools("before the party", "lewis", "accept_work", true)

	party := send("gather", sim.StartTavernParty(1, time.Hour, now)).(sim.TavernPartyResult)
	if len(party.Guests) != 1 || party.Guests[0] != "Lewis Walker" {
		t.Fatalf("guests = %v, want Lewis", party.Guests)
	}
	wantTools("at the party", "lewis", "accept_work", false)
	if _, err := w.Send(sim.AcceptWork("lewis", offer.ID, now)); err == nil {
		t.Error("at the party: Lewis took the job")
	}

	send("end", sim.EndTavernParty(now))
	wantTools("after the party", "lewis", "accept_work", true)
	send("decline", sim.DeclineWork("lewis", offer.ID, now))

	// The same evening with no offer made before it.
	send("clear the ledger", sim.Command{Fn: func(world *sim.World) (any, error) {
		clear(world.LaborLedger)
		return nil, nil
	}})
	wantTools("no party", "josiah", "offer_work", true)
	send("gather again", sim.StartTavernParty(1, time.Hour, now))
	wantTools("at the party", "josiah", "offer_work", false)
	send("end again", sim.EndTavernParty(now))
	wantTools("after the party", "josiah", "offer_work", true)
}
