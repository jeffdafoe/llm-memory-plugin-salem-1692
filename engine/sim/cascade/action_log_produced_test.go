package cascade

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// action_log_produced_test.go — LLM-1538: the record of a finished batch and of what went
// into it. Each case runs a real batch, from the start to the landing, through the wired
// subscriber.

// TestProducedRecord has the whole payload as JSON, as the database gets it.
func TestProducedRecord(t *testing.T) {
	flourAndWater := []sim.RecipeInput{{Item: "flour", Qty: 2}, {Item: "water", Qty: 5}}
	salt := []sim.BoostInput{{Item: "salt", Qty: 1, BonusQty: 3}}
	hearth := []sim.BoostState{{State: sim.BoostStateHearthLit, BonusQty: 2}}
	const took = `"inputs":[{"item":"flour","qty":2},{"item":"water","qty":5}]`

	for _, c := range []struct {
		name   string
		recipe sim.ItemRecipe
		pack   map[sim.ItemKind]int
		limit  int // how much porridge she keeps; 0 = 100
		lit    bool
		midway func(*sim.ProductionActivity) // between the start and the landing
		want   string
	}{
		{
			name:   "materials and no booster",
			recipe: sim.ItemRecipe{Inputs: flourAndWater, BoostInputs: salt, BoostState: hearth},
			pack:   map[sim.ItemKind]int{"flour": 3, "water": 5},
			want:   `{` + took + `,"item":"porridge","qty":6}`,
		},
		{
			name:   "no materials needed",
			recipe: sim.ItemRecipe{},
			want:   `{"inputs":[],"item":"porridge","qty":6}`,
		},
		{
			name:   "with salt",
			recipe: sim.ItemRecipe{Inputs: flourAndWater, BoostInputs: salt},
			pack:   map[sim.ItemKind]int{"flour": 2, "water": 5, "salt": 2},
			want:   `{"bonus":[{"cause":"salt","qty":3}],"boosters":[{"item":"salt","qty":1}],` + took + `,"item":"porridge","qty":9}`,
		},
		{
			name:   "with a lit hearth, which uses up nothing",
			recipe: sim.ItemRecipe{Inputs: flourAndWater, BoostState: hearth},
			pack:   map[sim.ItemKind]int{"flour": 2, "water": 5},
			lit:    true,
			want:   `{"bonus":[{"cause":"hearth_lit","qty":2}],` + took + `,"item":"porridge","qty":8}`,
		},
		{
			name:   "with salt and a lit hearth",
			recipe: sim.ItemRecipe{Inputs: flourAndWater, BoostInputs: salt, BoostState: hearth},
			pack:   map[sim.ItemKind]int{"flour": 2, "water": 5, "salt": 1},
			lit:    true,
			want:   `{"bonus":[{"cause":"salt","qty":3},{"cause":"hearth_lit","qty":2}],"boosters":[{"item":"salt","qty":1}],` + took + `,"item":"porridge","qty":11}`,
		},
		{
			// Room for 7: the salt gives 1 and not 3, and the whole sack is gone.
			name:   "a booster that the stock limit trims",
			recipe: sim.ItemRecipe{Inputs: flourAndWater, BoostInputs: salt},
			pack:   map[sim.ItemKind]int{"flour": 2, "water": 5, "salt": 1},
			limit:  7,
			want:   `{"bonus":[{"cause":"salt","qty":1}],"boosters":[{"item":"salt","qty":1}],` + took + `,"item":"porridge","qty":7}`,
		},
		{
			name:   "no room for the bonus, so the salt stays in the pack",
			recipe: sim.ItemRecipe{Inputs: flourAndWater, BoostInputs: salt},
			pack:   map[sim.ItemKind]int{"flour": 2, "water": 5, "salt": 1},
			limit:  6,
			want:   `{` + took + `,"item":"porridge","qty":6}`,
		},
		{
			name:   "a speed booster is a material of the start",
			recipe: sim.ItemRecipe{Inputs: flourAndWater, SpeedInputs: []sim.SpeedInput{{Item: "iron", Qty: 1, RatePct: 200}}},
			pack:   map[sim.ItemKind]int{"flour": 2, "water": 5, "iron": 1},
			want:   `{"inputs":[{"item":"flour","qty":2},{"item":"water","qty":5},{"item":"iron","qty":1}],"item":"porridge","qty":6}`,
		},
		{
			name:   "a skillet wears and is not used up",
			recipe: sim.ItemRecipe{Inputs: append([]sim.RecipeInput{{Item: "skillet", Qty: 1}}, flourAndWater...)},
			pack:   map[sim.ItemKind]int{"flour": 2, "water": 5, "skillet": 1},
			want:   `{` + took + `,"item":"porridge","qty":6}`,
		},
		{
			// A batch from before LLM-1538 has no list. The row must not say "nothing", and
			// what the finish takes is known all the same.
			name:   "materials not known",
			recipe: sim.ItemRecipe{Inputs: flourAndWater, BoostInputs: salt},
			pack:   map[sim.ItemKind]int{"flour": 2, "water": 5, "salt": 1},
			midway: func(act *sim.ProductionActivity) { act.Inputs = nil },
			want:   `{"bonus":[{"cause":"salt","qty":3}],"boosters":[{"item":"salt","qty":1}],"item":"porridge","qty":9}`,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			recipe := c.recipe
			recipe.OutputItem, recipe.OutputQty, recipe.RateQty, recipe.RatePerHours = "porridge", 6, 6, 1
			limit := c.limit
			if limit == 0 {
				limit = 100
			}
			inn := &sim.VillageObject{ID: "inn", DisplayName: "Inn", Tags: []string{sim.TagBusiness, sim.TagHearth}}
			if c.lit {
				inn.HearthLitUntil = time.Now().Add(time.Hour)
			}
			pack := map[sim.ItemKind]int{}
			for k, n := range c.pack {
				pack[k] = n
			}

			repo, handles := mem.NewRepository()
			handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
				"porridge": {Name: "porridge", Category: sim.ItemCategoryFood},
				"flour":    {Name: "flour"},
				"water":    {Name: "water"},
				"salt":     {Name: "salt"},
				"iron":     {Name: "iron"},
				"skillet":  {Name: "skillet", DurabilityUses: 20},
			})
			handles.Recipes.Seed(map[sim.ItemKind]*sim.ItemRecipe{"porridge": &recipe})
			handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{"inn": inn})
			handles.Structures.Seed(map[sim.StructureID]*sim.Structure{"inn": {ID: "inn", DisplayName: "Inn"}})
			handles.Actors.Seed(map[sim.ActorID]*sim.Actor{"hannah": {
				ID: "hannah", DisplayName: "Hannah Boggs", LLMAgent: "hannah", Kind: sim.KindNPCStateful,
				InsideStructureID: "inn", WorkStructureID: "inn", CurrentHuddleID: "h1", Goods: sim.GoodsOf(pack),
				RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "porridge", Source: sim.RestockSourceProduce, Max: limit}}},
			}})
			w, err := sim.LoadWorld(t.Context(), repo)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go w.Run(ctx)
			sink := &recordingActionLogSink{}
			invokeOnWorld(t, w, func(world *sim.World) {
				world.SetActionLogSink(sink)
				RegisterActionLog(ctx, world)
			})

			now := time.Now().UTC()
			if _, err := w.Send(sim.StartProductionCycle("hannah", "porridge", "", false)); err != nil {
				t.Fatalf("start: %v", err)
			}
			if rows := sink.snapshot(); len(rows) != 0 {
				t.Fatalf("a row before the batch is done: %+v", rows)
			}
			invokeOnWorld(t, w, func(world *sim.World) {
				act := world.Actors["hannah"].ProductionActivity
				act.LastProgressAt = now.Add(-24 * time.Hour)
				if c.midway != nil {
					c.midway(act)
				}
			})
			if _, err := w.Send(sim.ApplyProduceTick(now)); err != nil {
				t.Fatalf("tick: %v", err)
			}

			rows := sink.snapshot()
			if len(rows) != 1 {
				t.Fatalf("%d rows, want 1: %+v", len(rows), rows)
			}
			r := rows[0]
			if r.ActorID != "hannah" || r.ActionType != sim.ActionTypeProduced || r.SpeakerName != "Hannah Boggs" ||
				r.Source != "engine" || r.HuddleID != "" || !r.OccurredAt.Equal(now) {
				t.Errorf("row = %+v", r)
			}
			got, err := json.Marshal(r.Payload)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Errorf("payload\n got %s\nwant %s", got, c.want)
			}
			log := readActionLog(t, w)
			if len(log) != 1 || log[0].ActionType != sim.ActionTypeProduced || log[0].ActorName != "Hannah Boggs" ||
				len(log[0].Goods) != 1 || log[0].Goods[0].Qty != r.Payload["qty"] {
				t.Errorf("in-memory log = %+v", log)
			}
		})
	}
}

// A household's own bread is a batch too: made, and flour gone for it (LLM-1538). Nothing
// is recorded when no bread came of it for this person.
func TestProducedRecord_HomeBake(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	sink := &recordingActionLogSink{}
	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(sink)
		for _, e := range []sim.SourceActivityCompleted{
			{ActorID: "hannah", Kind: sim.SourceActivityBake, Item: "bread", Qty: 3, Flour: 2, At: at},
			{ActorID: "bob", Kind: sim.SourceActivityBake, Item: "bread", At: at},                                    // helped her
			{ActorID: "bob", Kind: sim.SourceActivityBake, Item: "bread", Flour: 2, Omen: sim.OmenFlatBread, At: at}, // spoiled
			{ActorID: "bob", ObjectID: "well", Kind: sim.SourceActivityHarvest, Item: "water", Qty: 5, At: at},       // `gathered` has it
		} {
			handleProducedActionLog(world, &e)
		}
	})
	rows := sink.snapshot()
	if len(rows) != 1 || rows[0].ActorID != "hannah" || rows[0].ActionType != sim.ActionTypeProduced {
		t.Fatalf("rows = %+v, want Hannah's bread alone", rows)
	}
	if got, _ := json.Marshal(rows[0].Payload); string(got) != `{"inputs":[{"item":"flour","qty":2}],"item":"bread","qty":3}` {
		t.Errorf("payload = %s", got)
	}
}
