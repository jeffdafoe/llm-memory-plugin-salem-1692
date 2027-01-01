package sim_test

import (
	"errors"
	"math/rand"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// visitorSpawnNight is 02:00 in New York (06:00 UTC, July) — far outside the
// afternoon spawn window, where the cascade never brings anyone in.
var visitorSpawnNight = time.Date(2026, 7, 15, 6, 0, 0, 0, time.UTC)

// TestForceVisitorSpawn — the operator's arrival (LLM-790): a visitor walks in
// at night, past a full concurrent cap and with every spawn chance at 0, on
// the cascade's own arrival path (state stamped, walk to the tavern). A
// seller with no distributor to sell to arrives a passer-through; an unknown
// kind is refused.
func TestForceVisitorSpawn(t *testing.T) {
	vw := newVisitorWorld()
	tavernID := vw.seedTavern(t)
	w, cancel := vw.load(t)
	defer cancel()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Settings.VisitorMerchantTrickleChancePermille = 0
		world.Settings.VisitorMerchantCorrectionChancePermille = 0
		world.Settings.VisitorPasserSpawnChancePermille = 0
		world.Settings.VisitorMaxConcurrent = 1
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	// The cascade itself brings no one in at this hour.
	res, err := w.Send(sim.TickVisitorCascade(sim.VisitorTickInputs{Now: visitorSpawnNight, Rand: rand.New(rand.NewSource(1))}))
	if err != nil {
		t.Fatalf("TickVisitorCascade: %v", err)
	}
	if tm := res.(sim.VisitorCascadeTelemetry); tm.Spawned != 0 {
		t.Fatalf("the cascade spawned %d at night", tm.Spawned)
	}

	if _, err := w.Send(sim.ForceVisitorSpawn("gate", visitorSpawnNight, rand.New(rand.NewSource(1)))); !errors.Is(err, sim.ErrUnknownVisitorKind) {
		t.Errorf("kind gate: err = %v, want ErrUnknownVisitorKind", err)
	}
	spawn := func(kind string, seed int64) sim.ForcedVisitor {
		t.Helper()
		res, err := w.Send(sim.ForceVisitorSpawn(kind, visitorSpawnNight, rand.New(rand.NewSource(seed))))
		if err != nil {
			t.Fatalf("ForceVisitorSpawn(%q): %v", kind, err)
		}
		return res.(sim.ForcedVisitor)
	}
	first := spawn("", 42)
	if first.ID == "" || first.DisplayName == "" || first.Archetype == "" || first.Merchant {
		t.Errorf("passer = %+v, want a named passer-through", first)
	}
	// The cap is 1 and he fills it: the next still arrives.
	second := spawn(sim.ForceVisitorSeller, 7)
	if second.ID == first.ID || second.Merchant {
		t.Errorf("seller with no distributor = %+v, want a second visitor, a passer-through", second)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for _, id := range []sim.ActorID{first.ID, second.ID} {
			a := world.Actors[id]
			if a == nil || a.VisitorState == nil {
				t.Errorf("%s is not a visitor in the world", id)
				continue
			}
			if a.VisitorState.ExpiresAt.IsZero() {
				t.Errorf("%s has no stay stamped", id)
			}
			if a.MoveIntent == nil || a.MoveIntent.Destination.StructureID == nil || *a.MoveIntent.Destination.StructureID != tavernID {
				t.Errorf("%s is not walking in to the tavern: %+v", id, a.MoveIntent)
			}
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
}

// TestForceVisitorSpawnSeller — with a distributor to sell to, a forced seller
// arrives a merchant on a SELL errand to it, at night and with the trickle
// off: the forced roll's class and direction reach the errand binding.
func TestForceVisitorSpawnSeller(t *testing.T) {
	vw := newVisitorWorld()
	vw.seedTavern(t)
	distID := vw.seedDistributor(t)
	w, cancel := vw.load(t)
	defer cancel()
	res, err := w.Send(sim.ForceVisitorSpawn(sim.ForceVisitorSeller, visitorSpawnNight, rand.New(rand.NewSource(7))))
	if err != nil {
		t.Fatalf("ForceVisitorSpawn: %v", err)
	}
	got := res.(sim.ForcedVisitor)
	if !got.Merchant {
		t.Fatalf("seller = %+v, want a merchant", got)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		trade := world.Actors[got.ID].VisitorState.Trade
		if trade == nil || trade.Direction != sim.TradeDirectionSell || trade.Counterparty != distID {
			t.Errorf("trade = %+v, want a sell errand to %s", trade, distID)
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
}

// TestStoreGuestComesAndGoes: the guest of the store room (LLM-1702) comes in beside the limit on
// visitors, walks to the building with the store, is taken to that room, goes out past the
// blanket when his stay is over, and is not put among those who come back after some weeks.
func TestStoreGuestComesAndGoes(t *testing.T) {
	vw := newVisitorWorld()
	tavernID := vw.seedTavern(t)
	vw.handles.Structures.Seed(map[sim.StructureID]*sim.Structure{tavernID: {ID: tavernID, DisplayName: "The Tavern", Rooms: []*sim.Room{
		{ID: 1, StructureID: tavernID, Kind: sim.RoomKindCommon, Name: "common"},
		{ID: 2, StructureID: tavernID, Kind: sim.RoomKindStore, Name: "store"},
	}}})
	w, cancel := vw.load(t)
	defer cancel()
	do := func(f func(world *sim.World)) {
		t.Helper()
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { f(world); return nil, nil }}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.Send(sim.ForceVisitorSpawn(sim.ForceVisitorStore, visitorSpawnNight, nil)); !errors.Is(err, sim.ErrVisitorNotSpawned) {
		t.Errorf("without texts: %v, want ErrVisitorNotSpawned", err)
	}
	do(func(world *sim.World) {
		world.Texts = map[sim.TextKey]string{{Group: sim.StoreGuestTexts, Index: 1, Language: "en"}: "Abel Test", {Group: sim.StoreGuestTexts, Index: 2, Language: "en"}: "He tests."}
		world.Settings.VisitorMaxConcurrent = 1
		sim.RegisterStoreGuest(world)
	})
	if _, err := w.Send(sim.ForceVisitorSpawn(sim.ForceVisitorStore, visitorSpawnNight, nil)); err != nil {
		t.Fatalf("with texts: %v", err)
	}
	do(func(world *sim.World) {
		a := world.Actors[sim.StoreGuestID]
		if a == nil || a.DisplayName != "Abel Test" || a.MoveIntent == nil {
			t.Errorf("on the road: %+v", a) // no Fatal in here: it would stop the village's goroutine
			return
		}
		// Somebody spoke to him at the shut door: he goes in all the same.
		a.MoveIntent = nil
		world.Huddles["h"] = &sim.Huddle{ID: "h", StructureID: tavernID, Members: map[sim.ActorID]struct{}{a.ID: {}}}
		a.CurrentHuddleID = "h"
	})
	if _, err := w.Send(sim.TickVisitorCascade(sim.VisitorTickInputs{Now: visitorSpawnNight, Rand: rand.New(rand.NewSource(1))})); err != nil {
		t.Fatal(err)
	}
	do(func(world *sim.World) {
		a := world.Actors[sim.StoreGuestID]
		if a.MoveIntent == nil || a.CurrentHuddleID != "" {
			t.Errorf("held at the door by a talk: walk %v, huddle %q", a.MoveIntent, a.CurrentHuddleID)
		}
		a.Needs["hunger"] = 9
		a.MoveIntent = nil
		world.SetActorInsideForTest(a, tavernID)
	})
	tick := func(at time.Time) {
		t.Helper()
		if _, err := w.Send(sim.TickVisitorCascade(sim.VisitorTickInputs{Now: at, Rand: rand.New(rand.NewSource(1))})); err != nil {
			t.Fatal(err)
		}
	}
	tick(visitorSpawnNight.Add(time.Minute))
	do(func(world *sim.World) {
		a := world.Actors[sim.StoreGuestID]
		if a.InsideRoomID != 2 || a.Needs["hunger"] != 0 || a.VisitorState.ExpiresAt.Before(visitorSpawnNight) {
			t.Errorf("in the building: room %d, hunger %d, until %v", a.InsideRoomID, a.Needs["hunger"], a.VisitorState.ExpiresAt)
		}
		a.VisitorState.ExpiresAt = visitorSpawnNight.Add(time.Hour)
	})
	if !w.Published().StoreGuestHasCome() {
		t.Error("the game on his table is not known")
	}
	tick(visitorSpawnNight.Add(61 * time.Minute))
	do(func(world *sim.World) {
		if a := world.Actors[sim.StoreGuestID]; a == nil || a.InsideRoomID != 0 || a.VisitorState.Phase != sim.VisitorPhaseDeparting {
			t.Errorf("when his stay is over: %+v", a)
		}
	})
	tick(visitorSpawnNight.Add(12 * time.Hour))
	do(func(world *sim.World) {
		if world.Actors[sim.StoreGuestID] != nil || len(world.RecurringVisitors) != 1 {
			t.Errorf("afterwards: here %v, rows %d", world.Actors[sim.StoreGuestID] != nil, len(world.RecurringVisitors))
		}
		for _, rv := range world.RecurringVisitors {
			if !rv.NextReturnAt.IsZero() || rv.VisitCount != 1 {
				t.Errorf("his row: returns %v, visits %d", rv.NextReturnAt, rv.VisitCount)
			}
		}
	})
	if !w.Published().StoreGuestHasCome() {
		t.Error("when he is gone, the game is back in the menu")
	}
}
