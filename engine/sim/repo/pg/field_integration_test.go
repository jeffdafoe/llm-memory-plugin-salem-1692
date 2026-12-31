package pg

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1635: with the catalog and the land of a new install, a fence goes around the corn field
// that stands there, a field of each crop is laid, all of it lives through a restart, and
// after the removals nothing is left in the database.
func TestFields_Integration(t *testing.T) {
	const moses, corn = sim.ActorID("019da6ae-3376-73fc-8872-1cbb3ada1c78"), "16230000-0000-4000-8000-0000000000f1"
	f := newInstall(t)
	var w *sim.World
	var stop context.CancelFunc
	start := func() {
		t.Helper()
		var err error
		if w, err = LoadWorld(t.Context(), NewRepository(f.Pool), false); err != nil {
			t.Fatal(err)
		}
		var ctx context.Context
		ctx, stop = context.WithCancel(t.Context())
		go w.Run(ctx)
	}
	send := func(c sim.Command) any {
		t.Helper()
		r, err := w.Send(c)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	restart := func() {
		t.Helper()
		saved := send(sim.Command{Fn: func(w *sim.World) (any, error) { return w.BuildCheckpointSnapshot(), nil }}).(*sim.CheckpointSnapshot)
		stop()
		if err := SaveWorld(t.Context(), NewRepository(f.Pool), saved); err != nil {
			t.Fatal(err)
		}
		start()
	}
	start()
	defer func() { stop() }()
	restart() // what the first save changes by itself is not this test's
	before := column(t, f, `SELECT id::text FROM village_object ORDER BY id`)
	known := buryingCount(t, f, `SELECT count(*) FROM actor_known_place`)

	begun := time.Now()
	fence := send(sim.FenceField(corn, sim.AssetZigzagFence, "tester")).(*sim.FieldPlan)
	t.Logf("fence around the corn: %+v, gate at %v, %d pieces, %v", fence.Outline, fence.Gate.Pos.Tile(), len(fence.Fence), time.Since(begun))
	if !fence.Outline.Has(-68, -41) || !fence.Outline.Has(-60, -26) || fence.Outline.Has(-58, -46) {
		t.Errorf("the fence around the corn is %+v", fence.Outline)
	}

	// Moses's wheat and carrots stand side by side and are in no field: they become one, behind
	// one fence (LLM-1668).
	old := sim.VillageObjectID(column(t, f, `SELECT o.id::text FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name = 'Wheat' ORDER BY o.id LIMIT 1`)[0])
	made := send(sim.MakeField(old, send(sim.PlanMakeField(old)).(sim.MadeField).Key)).(sim.MadeField)
	if len(made.Crops) != 2 || made.Crops[0].Plants != 52 || made.Crops[1].Plants != 82 {
		t.Errorf("Moses's field has %+v", made.Crops)
	}
	// His crib stands with one corner on the line of that fence. The plan says so, and with the
	// crib one tile to the west there is room.
	look := send(sim.PlanFieldFence(made.FieldID, sim.AssetZigzagFence, "tester")).(*sim.FieldPlan)
	if len(look.Problems) != 1 || look.Problems[0].Text != "On the line of the fence: Corn Crib." {
		t.Errorf("around the wheat and the carrots: %+v", look.Problems)
	}
	crib := column(t, f, `SELECT o.id::text FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name = 'Corn Crib'`)[0]
	at := w.Published().VillageObjects[sim.VillageObjectID(crib)].Pos
	send(sim.MoveVillageObject(sim.VillageObjectID(crib), at.X-32, at.Y))
	begun = time.Now()
	around := send(sim.FenceField(made.FieldID, sim.AssetZigzagFence, "tester")).(*sim.FieldPlan)
	t.Logf("fence around the wheat and the carrots: %+v, gate at %v, %d pieces, %v", around.Outline, around.Gate.Pos.Tile(), len(around.Fence), time.Since(begun))

	// Open ground for a field of 12 x 12 with each crop, the first with a part of carrots in it.
	var laid []*sim.FieldPlan
	for _, crop := range []sim.ItemKind{"wheat", "carrots", "corn"} {
		spec := sim.FieldSpec{Crop: crop, Farmer: moses, Fence: sim.AssetZigzagFence}
		land := w.Published().Terrain.Where()
	search:
		for y := land.Y; y < land.Y+land.H-12; y += 6 {
			for x := land.X; x < land.X+land.W-12; x += 6 {
				spec.From, spec.To = sim.TilePos{X: x, Y: y}, sim.TilePos{X: x + 11, Y: y + 11}
				if crop == "wheat" {
					spec.Beds = []sim.FieldBed{{Crop: "carrots", From: sim.TilePos{X: x + 6, Y: y}, To: spec.To}}
				}
				begun := time.Now()
				p := send(sim.PlanField(spec, "tester")).(*sim.FieldPlan)
				if len(p.Problems) == 0 {
					laid = append(laid, send(sim.LayField(spec, "tester")).(*sim.FieldPlan))
					t.Logf("%s at %+v: %d plants, gate %v, warnings %q, planned in %v", crop, p.Outline, len(p.Plants), p.Gate.Pos.Tile(), p.Warnings, time.Since(begun))
					break search
				}
			}
		}
	}
	if len(laid) != 3 || len(laid[2].Warnings) != 1 || laid[2].Crib != nil {
		t.Fatalf("laid %d fields; the corn warns %v", len(laid), laid[len(laid)-1].Warnings)
	}
	// One is made larger, one is moved over its own place, and one is removed and saved like that
	// and comes back. All of it is saved again (LLM-1668).
	change := func(p *sim.FieldPlan, dx, x2 int) {
		t.Helper()
		stands := send(sim.LookAtField(p.FieldID)).(sim.StandingField)
		o := stands.Outline
		begun := time.Now()
		c := send(sim.ChangeField(sim.FieldChange{FieldID: p.FieldID, Key: stands.Key, Shift: sim.TileOffset{DX: dx}, From: sim.TilePos{X: o.X + dx, Y: o.Y}, To: sim.TilePos{X: o.X + o.W - 1 + dx + x2, Y: o.Y + o.H - 1}}, "tester")).(*sim.FieldPlan)
		t.Logf("changed to %+v: %d kept, %d new, %d gone, %v", c.Outline, len(c.Kept), len(c.Plants), len(c.Gone), time.Since(begun))
		p.Plants, p.Fence, p.Gate, p.Crib = append(c.Kept, c.Plants...), c.Fence, c.Gate, nil
	}
	change(laid[0], 0, -3)
	change(laid[2], 1, 0)
	send(sim.RemoveField(laid[1].FieldID))
	if err := SaveWorld(t.Context(), NewRepository(f.Pool), send(sim.Command{Fn: func(w *sim.World) (any, error) { return w.BuildCheckpointSnapshot(), nil }}).(*sim.CheckpointSnapshot)); err != nil {
		t.Fatal(err)
	}
	send(sim.UndoField(send(sim.LastFieldStep()).(sim.FieldStep).ID))
	// The carrots go to Hannah Boggs, who has no line for them. That outlives the restart too.
	stands := send(sim.LookAtField(laid[1].FieldID)).(sim.StandingField)
	taker := slices.IndexFunc(stands.Takers, func(f sim.FieldFarmer) bool { return f.Name == "Hannah Boggs" })
	if taker < 0 || slices.ContainsFunc(stands.Takers, func(f sim.FieldFarmer) bool { return f.Name == "Josiah Thorne" }) { // he buys carrots
		t.Fatalf("the carrots can be given to %v", stands.Takers)
	}
	hannah := stands.Takers[taker].ID
	look1 := send(sim.PlanGiveField(laid[1].FieldID, stands.Key, hannah, "tester")).(*sim.FieldPlan)
	send(sim.GiveField(laid[1].FieldID, look1.Given.Key, hannah, "tester"))
	was := w.Published()
	restart()
	snap := w.Published()
	if !slices.ContainsFunc(snap.Actors[hannah].RestockPolicy.ForageEntries(), func(e sim.RestockEntry) bool { return e.Item == "carrots" && e.Max == 30 }) {
		t.Errorf("after a restart Hannah Boggs gathers %+v", snap.Actors[hannah].RestockPolicy.ForageEntries())
	}
	for _, p := range append(laid, fence, around) {
		for _, part := range p.Parts() {
			// As it stood last: a later field can have changed a piece that it shares.
			o := was.VillageObjects[part.ID]
			now := snap.VillageObjects[o.ID]
			if now == nil || !now.HasTag("field:"+p.FieldID) || now.CurrentState != o.CurrentState || now.Pos != o.Pos || now.OwnerActorID != o.OwnerActorID || len(now.Refreshes) != len(o.Refreshes) {
				t.Fatalf("after a restart a part of the %v is %+v, was %+v", p.Crops, now, o)
			}
			if len(o.Refreshes) > 0 && (*now.Refreshes[0].AvailableQuantity != *o.Refreshes[0].AvailableQuantity || *now.Refreshes[0].RefreshPeriodHours != *o.Refreshes[0].RefreshPeriodHours) {
				t.Errorf("after a restart a plant has the stock %+v, had %+v", now.Refreshes[0], o.Refreshes[0])
			}
			if name := map[string]string{"Wheat": "Wheat", "Carrots": "Carrots"}[snap.Assets[o.AssetID].Name]; now.DisplayName != name {
				t.Errorf("a part of the field is called %q, want %q", now.DisplayName, name)
			}
		}
	}
	for _, id := range made.Plants {
		if o := snap.VillageObjects[id]; !o.HasTag("field:"+made.FieldID) || o.LoiterOffsetY == nil || *o.LoiterOffsetY != 1 || o.OwnerActorID != moses {
			t.Fatalf("after a restart an old plant is %+v", o)
		}
	}
	if warnings := sim.ConfigWarnings(snap.VillageObjects); len(warnings) > 0 {
		t.Errorf("the engine warns of %q", warnings)
	}

	for _, p := range laid {
		send(sim.RemoveField(p.FieldID))
	}
	send(sim.RemoveFieldFence(corn))
	send(sim.RemoveFieldFence(made.FieldID))
	restart()
	if after := column(t, f, `SELECT id::text FROM village_object ORDER BY id`); len(after) != len(before) {
		t.Errorf("%d objects are left, there were %d", len(after), len(before))
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM actor_known_place`); n != known {
		t.Errorf("%d known places are left, there were %d", n, known)
	}
}
