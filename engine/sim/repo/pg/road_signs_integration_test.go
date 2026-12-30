package pg

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// road_signs_integration_test.go — LLM-1545, real pg: the signs and the villages that they
// lead to, over saves and restarts.

const (
	signPost    = sim.VillageObjectID("eeeeeeee-0000-0000-0000-000000001545")
	signAsset   = "aaaaaaaa-0000-0000-0000-000000001545"
	signBeverly = "11111111-1111-4111-8111-000000001545"
	signIpswich = "22222222-2222-4222-8222-000000001545"
)

// signVillage is the away village with a signpost in it.
func signVillage(t *testing.T) *awayVillage {
	t.Helper()
	v := newAwayVillage(t)
	v.exec(`INSERT INTO asset (id, name, category, default_state) VALUES ($1, 'Wood Sign Post', 'sign', 'default')`, signAsset)
	v.exec(`INSERT INTO village_object (id, asset_id, x, y, placed_by, display_name) VALUES ($1, $2, 320, 320, '', '')`, string(signPost), signAsset)
	v.start()
	return v
}

func (v *awayVillage) sign(name string, known map[string]sim.KnownVillage, leadsTo ...string) {
	v.t.Helper()
	o := v.w.VillageObjects[signPost]
	if o.DisplayName != name || !slices.Equal(o.LeadsTo, leadsTo) || !maps.Equal(v.w.KnownVillages, known) {
		v.t.Errorf("the sign is %q to %v, and known are %v; want %q, %v, %v", o.DisplayName, o.LeadsTo, v.w.KnownVillages, name, leadsTo, known)
	}
}

// Rows 11, 12, 14, 15, 16 and 30 of the walk table.
func TestIntegration_RoadSigns(t *testing.T) {
	t.Parallel()
	v := signVillage(t)
	list := func(roads ...sim.VillageRoad) {
		v.w.SetVillageRoads(roads, true)
		v.do(sim.SettleRoads(time.Now()))
	}
	beverly := sim.VillageRoad{VillageID: signBeverly, Name: "Beverly", Open: true, Session: "a"}
	ipswich := sim.VillageRoad{VillageID: signIpswich, Name: "Ipswich"}
	open, shut := sim.KnownVillage{Name: "Beverly", Open: true}, sim.KnownVillage{Name: "Beverly"}

	v.sign("", map[string]sim.KnownVillage{})
	list(beverly, ipswich)
	v.do(sim.SetRoadSign(signPost, []string{signBeverly}, false, time.Now()))
	v.start() // a crash before the save
	v.sign("", map[string]sim.KnownVillage{})

	list(beverly, ipswich)
	v.do(sim.SetRoadSign(signPost, []string{signBeverly}, false, time.Now()))
	open.ChangedAt = v.w.KnownVillages[signBeverly].ChangedAt
	v.save("with a sign")
	v.start()
	v.sign("Beverly road", map[string]sim.KnownVillage{signBeverly: open, signIpswich: {Name: "Ipswich", NoRoad: true}}, signBeverly)

	// The state of the sign is saved, and is not the one of the moment.
	list(sim.VillageRoad{VillageID: signBeverly, Name: "Beverly"})
	v.save("before anybody knows of it")
	v.start()
	v.sign("Beverly road", map[string]sim.KnownVillage{signBeverly: open}, signBeverly)
	v.do(sim.SettleRoads(time.Now().Add(sim.RoadNewsDelay))) // no link
	shut.ChangedAt = v.w.KnownVillages[signBeverly].ChangedAt
	if shut.ChangedAt.IsZero() {
		t.Error("nobody knows since when")
	}
	v.save("impassable")
	v.start()
	v.sign("Beverly road", map[string]sim.KnownVillage{signBeverly: shut}, signBeverly)

	// The older engine writes the rows without the new column, and its owner renames the post.
	v.exec(`UPDATE village_object SET display_name = 'Old Path' WHERE id = $1`, string(signPost))
	v.start()
	v.sign("Beverly road", map[string]sim.KnownVillage{signBeverly: shut}, signBeverly)

	// Another name, then no road and no sign.
	list(sim.VillageRoad{VillageID: signBeverly, Name: "Wenham"})
	v.save("renamed")
	v.start()
	v.sign("Wenham road", map[string]sim.KnownVillage{signBeverly: {Name: "Wenham", ChangedAt: shut.ChangedAt}}, signBeverly)
	list()
	v.sign("Wenham road", map[string]sim.KnownVillage{signBeverly: {Name: "Wenham", ChangedAt: shut.ChangedAt}}, signBeverly)
	v.do(sim.SettleRoads(time.Now().Add(time.Hour))) // the road was taken away
	gone := v.w.KnownVillages[signBeverly]
	v.save("without a road")
	v.start()
	v.sign("Wenham road", map[string]sim.KnownVillage{signBeverly: gone}, signBeverly)
	if !gone.NoRoad {
		t.Errorf("%+v", gone)
	}
	list()
	// And a sign of which only the id of the village is known.
	v.do(sim.SetRoadSign(signPost, []string{signIpswich}, false, time.Now()))
	v.do(sim.SettleRoads(time.Now()))
	v.save("with an id only")
	v.start()
	v.sign("road out of the village", map[string]sim.KnownVillage{signIpswich: {NoRoad: true}}, signIpswich)
	v.do(sim.DeleteVillageObject(signPost))
	list()
	v.save("without a sign")
	if n := v.count(`SELECT count(*) FROM known_village`); n != 0 {
		t.Errorf("%d villages are left", n)
	}
}

// The migration goes back and forth, also twice.
func TestIntegration_RoadSignsMigration(t *testing.T) {
	t.Parallel()
	v := signVillage(t)
	v.w.SetVillageRoads([]sim.VillageRoad{{VillageID: signBeverly, Name: "Beverly"}}, true)
	v.do(sim.SetRoadSign(signPost, []string{signBeverly}, false, time.Now()))
	v.save("with a sign")
	up, down := readMigrationsFile(t, "LLM-1545-road-signs_up.sql"), readMigrationsFile(t, "LLM-1545-road-signs_down.sql")
	upB, downB := readMigrationsFile(t, "LLM-1545b-no-road-yet_up.sql"), readMigrationsFile(t, "LLM-1545b-no-road-yet_down.sql")
	upC, downC := readMigrationsFile(t, "LLM-1638-sign-coordinator_up.sql"), readMigrationsFile(t, "LLM-1638-sign-coordinator_down.sql")
	for _, sql := range []string{up, upB, upC, downC, downC, downB, downB, down, down, downB, downC} {
		v.exec(sql)
	}
	if n := v.count(`SELECT count(*) FROM village_object WHERE id = '` + string(signPost) + `' AND display_name = ''`); n != 1 {
		t.Error("the post has kept the name of a road")
	}
	v.exec(up)
	v.exec(up)
	v.exec(upB)
	v.exec(upC)
	v.exec(upC)
	v.start()
	v.sign("", map[string]sim.KnownVillage{})
	v.save("after it")
}

// LLM-1638: under which coordinator a sign was set is saved. In a village from before that it is the one
// that the village has, or "".
func TestIntegration_TheCoordinatorOfASign(t *testing.T) {
	t.Parallel()
	v := signVillage(t)
	const world = "wss://world.example.com/link"
	v.do(sim.SetCoordinator(world, false, time.Now()))
	v.w.SetVillageRoads([]sim.VillageRoad{{VillageID: signBeverly, Name: "Beverly"}}, true)
	v.do(sim.SetRoadSign(signPost, []string{signBeverly}, false, time.Now()))
	v.save("with a sign")
	v.start()
	if got := v.w.KnownVillages[signBeverly]; got.Coordinator != world || got.IsOld(v.w.Settings.CoordinatorAddress) {
		t.Errorf("after a new start: %+v, and the coordinator is %q", got, v.w.Settings.CoordinatorAddress)
	}
	for _, want := range []string{world, ""} {
		v.exec(`UPDATE setting SET value = $1 WHERE key = 'coordinator_address'`, want)
		v.exec(readMigrationsFile(t, "LLM-1638-sign-coordinator_down.sql"))
		v.exec(readMigrationsFile(t, "LLM-1638-sign-coordinator_up.sql"))
		v.start()
		if got := v.w.KnownVillages[signBeverly]; got.Coordinator != want || got.IsOld(world) != (want == "") {
			t.Errorf("a sign from before the column: %+v", got)
		}
	}
	// The migration a second time is no yes to an old sign.
	v.exec(`UPDATE setting SET value = $1 WHERE key = 'coordinator_address'`, world)
	v.exec(readMigrationsFile(t, "LLM-1638-sign-coordinator_up.sql"))
	v.start()
	if got := v.w.KnownVillages[signBeverly]; got.Coordinator != "" {
		t.Errorf("after the migration ran again: %+v", got)
	}
}
