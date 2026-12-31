package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// stoke_test.go — LLM-412. External integration tests for the stoke command:
// the full validate → consume-wood → window → completion-extends-fire path
// against a real (mem-repo) world, mirroring the StartRepair suite.

// buildHearthTestWorld: Hannah owns the hearth-tagged tavern (fire out) and
// stands inside it holding firewood; Anne is a hired hand Working for her.
func buildHearthTestWorld(t *testing.T) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		sim.FirewoodItemKind: {Name: "firewood", Category: sim.ItemCategoryMaterial},
	})
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"tavern-asset": {ID: "tavern-asset", Name: "Tavern"},
	})
	zero := 0
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"tavern": {
			ID: "tavern", DisplayName: "Tavern", AssetID: "tavern-asset", CurrentState: "open",
			LoiterOffsetX: &zero, LoiterOffsetY: &zero, Pos: sim.WorldPos{X: 100, Y: 100},
			OwnerActorID: "hannah", Tags: []string{sim.TagBusiness, sim.TagHearth},
		},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"hannah": {ID: "hannah", DisplayName: "Hannah Boggs", LLMAgent: "hannah",
			InsideStructureID: "tavern",
			Goods:             sim.GoodsOf(map[sim.ItemKind]int{sim.FirewoodItemKind: 3})},
		"anne": {ID: "anne", DisplayName: "Anne Walker", LLMAgent: "anne",
			InsideStructureID: "tavern",
			Goods:             sim.GoodsOf(map[sim.ItemKind]int{sim.FirewoodItemKind: 1})},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go w.Run(ctx)
	return w, cancel
}

func hearthLitUntilOf(t *testing.T, w *sim.World, objID sim.VillageObjectID) time.Time {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.VillageObjects[objID].HearthLitUntil, nil
	}})
	if err != nil {
		t.Fatalf("read hearth: %v", err)
	}
	return res.(time.Time)
}

func TestStartStoke_OwnerConsumesWoodAndCompletionLightsFire(t *testing.T) {
	w, cancel := buildHearthTestWorld(t)
	defer cancel()

	res, err := w.Send(sim.StartStoke("hannah"))
	if err != nil {
		t.Fatalf("StartStoke: %v", err)
	}
	sr := res.(sim.SourceActivityStartResult)
	if !sr.Started || sr.Kind != sim.SourceActivityStoke || sr.ObjectID != "tavern" {
		t.Fatalf("start result = %+v, want started stoke @ tavern", sr)
	}
	// Firewood consumed up front (3 - 1).
	if got := inventoryOf(t, w, "hannah", sim.FirewoodItemKind); got != 2 {
		t.Errorf("firewood = %d, want 2 (consumed at start)", got)
	}
	// The fire is NOT lit yet — it lands at completion.
	if lit := hearthLitUntilOf(t, w, "tavern"); !lit.IsZero() {
		t.Fatalf("fire lit before the window completed: %v", lit)
	}
	// Drive the completion sweep past the window.
	after := sr.Until.Add(time.Second)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return sim.CompleteDueSourceActivities(world, after), nil
	}}); err != nil {
		t.Fatalf("complete sweep: %v", err)
	}
	lit := hearthLitUntilOf(t, w, "tavern")
	want := after.Add(time.Duration(sim.DefaultHearthBurnMinutesPerWood) * time.Minute)
	if !lit.Equal(want) {
		t.Errorf("HearthLitUntil = %v, want %v (one wood from completion instant)", lit, want)
	}
}

// LLM-1224: the stoke's completion tells clients how long the fire now burns
// (the Tavern's chimney smokes while it does).
func TestStoke_CompletionAnnouncesTheFire(t *testing.T) {
	w, cancel := buildHearthTestWorld(t)
	defer cancel()

	changes := recordHearthChanges(t, w)
	res, err := w.Send(sim.StartStoke("hannah"))
	if err != nil {
		t.Fatalf("StartStoke: %v", err)
	}
	after := res.(sim.SourceActivityStartResult).Until.Add(time.Second)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return sim.CompleteDueSourceActivities(world, after), nil
	}}); err != nil {
		t.Fatalf("complete sweep: %v", err)
	}
	got := changes()
	if len(got) != 1 {
		t.Fatalf("HearthChanged events = %d, want 1 (at the completion, none at the start)", len(got))
	}
	if lit := hearthLitUntilOf(t, w, "tavern"); got[0].ObjectID != "tavern" || !got[0].LitUntil.Equal(lit) || !got[0].At.Equal(after) {
		t.Errorf("event = %+v, want tavern lit until %v at %v", got[0], lit, after)
	}
}

// recordHearthChanges records the HearthChanged events the world emits from
// now on. The caller reads them through the returned func, which syncs with
// the world goroutine first.
func recordHearthChanges(t *testing.T, w *sim.World) func() []*sim.HearthChanged {
	t.Helper()
	var got []*sim.HearthChanged
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if e, ok := evt.(*sim.HearthChanged); ok {
				got = append(got, e)
			}
		}))
		return nil, nil
	}}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return func() []*sim.HearthChanged {
		t.Helper()
		var out []*sim.HearthChanged
		if _, err := w.Send(sim.Command{Fn: func(*sim.World) (any, error) {
			out = append(out, got...)
			return nil, nil
		}}); err != nil {
			t.Fatalf("read hearth changes: %v", err)
		}
		return out
	}
}

func TestStartStoke_HiredWorkerMayStoke(t *testing.T) {
	w, cancel := buildHearthTestWorld(t)
	defer cancel()
	// Anne is Working a hired job for Hannah — HearthToStoke resolves the
	// employer's hearth (the work-vs-leaving principle: no task field, the
	// worker simply keeps her hands).
	mustSend(t, w, func(world *sim.World) {
		world.LaborLedger[1] = &sim.LaborOffer{
			ID: 1, WorkerID: "anne", EmployerID: "hannah", State: sim.LaborStateWorking,
		}
	})
	res, err := w.Send(sim.StartStoke("anne"))
	if err != nil {
		t.Fatalf("StartStoke (hired): %v", err)
	}
	if sr := res.(sim.SourceActivityStartResult); !sr.Started || sr.ObjectID != "tavern" {
		t.Fatalf("start result = %+v, want started @ employer's tavern", sr)
	}
	if got := inventoryOf(t, w, "anne", sim.FirewoodItemKind); got != 0 {
		t.Errorf("firewood = %d, want 0 (consumed at start)", got)
	}
}

func TestStartStoke_Rejects(t *testing.T) {
	w, cancel := buildHearthTestWorld(t)
	defer cancel()

	// Not responsible for any hearth.
	mustSend(t, w, func(world *sim.World) {
		world.Actors["anne"].InsideStructureID = "tavern"
	})
	if _, err := w.Send(sim.StartStoke("anne")); err == nil {
		t.Errorf("non-owner, non-hire stoked anyway")
	}

	// Owner outside the structure.
	mustSend(t, w, func(world *sim.World) {
		world.Actors["hannah"].InsideStructureID = ""
	})
	if _, err := w.Send(sim.StartStoke("hannah")); err == nil {
		t.Errorf("outside owner stoked anyway")
	}
	mustSend(t, w, func(world *sim.World) {
		world.Actors["hannah"].InsideStructureID = "tavern"
	})

	// Fire already well banked.
	mustSend(t, w, func(world *sim.World) {
		world.VillageObjects["tavern"].HearthLitUntil = time.Now().UTC().Add(6 * time.Hour)
	})
	if _, err := w.Send(sim.StartStoke("hannah")); err == nil {
		t.Errorf("well-banked fire stoked anyway")
	}
	mustSend(t, w, func(world *sim.World) {
		world.VillageObjects["tavern"].HearthLitUntil = time.Time{}
	})

	// Not enough firewood.
	mustSend(t, w, func(world *sim.World) {
		world.Actors["hannah"].Goods.Set(sim.FirewoodItemKind, 0)
	})
	if _, err := w.Send(sim.StartStoke("hannah")); err == nil {
		t.Errorf("wood-less owner stoked anyway")
	}
}

// TestStoke_HearthGoneMidWindowCancels: a due window that lands nothing still
// closes on the wire (LLM-691). The hearth tag is cleared mid-window, so the
// completion finds no hearth and emits no SourceActivityCompleted — it must
// emit SourceActivityCancelled instead, or the client's activity marker and
// work animation stay up with no window behind them.
func TestStoke_HearthGoneMidWindowCancels(t *testing.T) {
	w, cancel := buildHearthTestWorld(t)
	defer cancel()

	res, err := w.Send(sim.StartStoke("hannah"))
	if err != nil {
		t.Fatalf("StartStoke: %v", err)
	}
	sr := res.(sim.SourceActivityStartResult)
	var events []sim.Event
	after := sr.Until.Add(time.Second)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.VillageObjects["tavern"].Tags = []string{sim.TagBusiness}
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			events = append(events, evt)
		}))
		return sim.CompleteDueSourceActivities(world, after), nil
	}}); err != nil {
		t.Fatalf("complete sweep: %v", err)
	}
	var cancelled, completed int
	for _, evt := range events {
		switch e := evt.(type) {
		case *sim.SourceActivityCancelled:
			if e.ActorID == "hannah" && e.Kind == sim.SourceActivityStoke && e.ObjectID == "tavern" {
				cancelled++
			}
		case *sim.SourceActivityCompleted:
			completed++
		}
	}
	if cancelled != 1 || completed != 0 {
		t.Errorf("cancelled=%d completed=%d, want 1 and 0 (events %T)", cancelled, completed, events)
	}
}
