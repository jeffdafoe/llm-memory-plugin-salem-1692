package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// promised_job_task_test.go — LLM-1522: a hand starts no town repair, and the wright no paid
// job, that would still run when a job he has promised begins. Each case asks the page and
// the command, so the two cannot drift apart.

// promise puts a booked job of employer's for worker in the ledger. The start is counted from
// now, so a case keeps a few minutes clear of its limit.
func promise(t *testing.T, w *sim.World, worker, employer sim.ActorID, startsIn time.Duration) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		world.LaborLedger = map[sim.LaborID]*sim.LaborOffer{1: {ID: 1, WorkerID: worker, EmployerID: employer,
			State: sim.LaborStateBooked, DurationMin: 240, Reward: 6, StartsAt: time.Now().UTC().Add(startsIn)}}
	})
}

func activityOf(t *testing.T, w *sim.World, id sim.ActorID) *sim.SourceActivity {
	t.Helper()
	var act *sim.SourceActivity
	mustSend(t, w, func(world *sim.World) { act = world.Actors[id].SourceActivity })
	return act
}

func TestTownRepairEndsBeforeAPromisedJob(t *testing.T) {
	const (
		tooLong = "you have promised to begin work for Joseph Scott"
		late    = "you were to begin work for Joseph Scott"
	)
	for _, tc := range []struct {
		name     string
		site     sim.VillageObjectID // the shop takes 2 hours, the well 1
		startsIn time.Duration
		refusal  []string // nil: he may take the work
	}{
		{"shop, job after the end", "shop", 2*time.Hour + 5*time.Minute, nil},
		{"shop, job before the end", "shop", 2*time.Hour - 5*time.Minute, []string{tooLong, "about 2 hours"}},
		{"shop, job in half an hour", "shop", 30 * time.Minute, []string{tooLong, "about 2 hours"}},
		{"shop, job already due", "shop", -10 * time.Minute, []string{late}},
		{"well, job after the end", "well-a", time.Hour + 5*time.Minute, nil},
		{"well, job before the end", "well-a", time.Hour - 5*time.Minute, []string{tooLong, "about an hour"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, cancel := buildBusinessDamageWorld(t)
			defer cancel()
			if _, err := w.Send(sim.SetObjectDamage(tc.site, "damage")); err != nil {
				t.Fatal(err)
			}
			placeAt(t, w, "anne", tc.site)
			promise(t, w, "anne", "joseph", tc.startsIn)

			offered := perception.Build(w.Published(), "anne", nil).PublicWorks.OffersRepair()
			if want := tc.refusal == nil; offered != want {
				t.Errorf("the page offers the work: %v, want %v", offered, want)
			}
			_, err := w.Send(sim.StartRepair("anne"))
			if tc.refusal == nil {
				if err != nil {
					t.Fatalf("err = %v, want her at the work", err)
				}
				return
			}
			for _, fragment := range tc.refusal {
				wantModelFacing(t, err, fragment)
			}
			if act := activityOf(t, w, "anne"); act != nil {
				t.Errorf("activity = %+v, want none", act)
			}
		})
	}
}

// From a distance the page names a site only when its work would fit: with an hour and a half
// to spare, the well and not the shop.
func TestTownRepairNamedFromAfarOnlyWhenItFits(t *testing.T) {
	w, cancel := buildBusinessDamageWorld(t)
	defer cancel()
	for _, site := range []sim.VillageObjectID{"shop", "well-a"} {
		if _, err := w.Send(sim.SetObjectDamage(site, "damage")); err != nil {
			t.Fatal(err)
		}
	}
	mustSend(t, w, func(world *sim.World) { world.Actors["anne"].Pos = sim.WorldPos{X: 6000, Y: 6000}.Tile() })
	sites := func() (ids []string) {
		if v := perception.Build(w.Published(), "anne", nil).PublicWorks; v != nil {
			for _, s := range v.Sites {
				ids = append(ids, string(s.SiteID))
			}
		}
		return ids
	}
	if got := strings.Join(sites(), ","); got != "shop,well-a" {
		t.Fatalf("with nothing promised the page names %q, want both", got)
	}
	promise(t, w, "anne", "joseph", 90*time.Minute)
	if got := strings.Join(sites(), ","); got != "well-a" {
		t.Errorf("the page names %q, want the well alone", got)
	}
}

// The page's half of the limit, with a fixed clock, is
// perception.TestWorkThatEndsAsAPromisedJobBeginsIsOffered; the command's is
// TestTaskMayEndAsAPromisedJobBegins.

// A player's repair is a short game, so the length of a hand's window does not bar it.
func TestPlayerMendsWhateverHeHasPromised(t *testing.T) {
	w, cancel := buildBusinessDamageWorld(t)
	defer cancel()
	if _, err := w.Send(sim.SetObjectDamage("shop", "damage")); err != nil {
		t.Fatal(err)
	}
	placeAt(t, w, "anne", "shop")
	mustSend(t, w, func(world *sim.World) { world.Actors["anne"].Kind = sim.KindPC })
	promise(t, w, "anne", "joseph", 30*time.Minute)
	if _, err := w.Send(sim.StartRepair("anne")); err != nil {
		t.Errorf("err = %v, want the player's repair begun", err)
	}
}

func TestWrightJobEndsBeforeAPromisedJob(t *testing.T) {
	const (
		tooLong = "you have promised to begin work for Ezekiel Crane"
		late    = "you were to begin work for Ezekiel Crane"
	)
	equipment := func(t *testing.T, w *sim.World) (sim.OrderID, sim.Command) {
		id := bookWrightJob(t, w, "equipment_service", 10, 0)
		standInside(t, w)
		giveLewis(t, w, sim.WhetstoneKind, 1)
		return id, sim.StartEquipmentService("lewis")
	}
	repair := func(t *testing.T, w *sim.World) (sim.OrderID, sim.Command) {
		id := bookWrightJob(t, w, sim.BusinessRepairKind, 10, 0)
		standOutside(t, w)
		giveLewis(t, w, sim.NailItemKind, 5)
		return id, sim.StartRepair("lewis")
	}
	for _, tc := range []struct {
		name     string
		set      func(*testing.T, *sim.World) (sim.OrderID, sim.Command) // equipment takes an hour, a repair 15 minutes
		startsIn time.Duration
		refusal  []string
	}{
		{"equipment, job after the end", equipment, 65 * time.Minute, nil},
		{"equipment, job before the end", equipment, 55 * time.Minute, []string{tooLong, "about an hour", "The order stays open."}},
		{"equipment, job already due", equipment, -time.Minute, []string{late, "The order stays open."}},
		{"repair, job after the end", repair, 20 * time.Minute, nil},
		{"repair, job before the end", repair, 10 * time.Minute, []string{tooLong, "about 15 minutes", "The order stays open."}},
		{"repair, job already due", repair, -time.Minute, []string{late, "The order stays open."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, done := buildWrightWorld(t)
			defer done()
			id, start := tc.set(t, w)
			promise(t, w, "lewis", "ezekiel", tc.startsIn)

			rounds := perception.Build(w.Published(), "lewis", nil).WrightRounds
			offered := rounds.StartsEquipment() || rounds.StartsRepair()
			if want := tc.refusal == nil; offered != want {
				t.Errorf("the page offers the start: %v, want %v", offered, want)
			}
			_, err := w.Send(start)
			if tc.refusal == nil {
				if err != nil {
					t.Fatalf("err = %v, want him at the work", err)
				}
				return
			}
			for _, fragment := range tc.refusal {
				wantModelFacing(t, err, fragment)
			}
			if act := activityOf(t, w, "lewis"); act != nil {
				t.Errorf("activity = %+v, want none", act)
			}
			if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateReady {
				t.Errorf("order = %+v, want it still open", o)
			}
			// Nor is he sent to it from elsewhere.
			mustSend(t, w, func(world *sim.World) {
				world.Actors["lewis"].Pos = sim.WorldPos{X: 3000, Y: 3000}.Tile()
				world.Actors["lewis"].InsideStructureID = ""
			})
			if v := perception.Build(w.Published(), "lewis", nil).WrightRounds; v == nil || v.WalkTo != nil || len(v.Jobs) != 1 || v.Jobs[0].WaitsFor == nil {
				t.Errorf("rounds = %+v, want the job listed as waiting and no walk to it", v)
			}
		})
	}
}
