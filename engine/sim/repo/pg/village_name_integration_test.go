package pg

import (
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The story gets the village's name in the places that had ours, and "Salem Town" stays
// (LLM-1541). The down migration brings our name back.
func TestIntegration_StoryHasAPlaceForTheVillagesName(t *testing.T) {
	f := newFixture(t)
	up, down := readMigrationsFile(t, "LLM-1541-village-identity_up.sql"), readMigrationsFile(t, "LLM-1541-village-identity_down.sql")
	const ours = "Salem has a well. Salem Town has a court, and Salem's folk go there from Salem."
	texts := func() []string {
		return column(t, f, `SELECT concat_ws('|', offer_text, done_text, already_text) FROM story_mission WHERE id = 'signs-3'`)
	}
	execAll(t, f, `UPDATE story_mission SET offer_text = '`+strings.ReplaceAll(ours, "'", "''")+`', done_text = 'Of Salem Town only.', already_text = NULL WHERE id = 'signs-3'`)
	execAll(t, f, `UPDATE story_mission SET already_text = 'Salem knows you' WHERE id = 'signs-4'`)
	already := func() []string {
		return column(t, f, `SELECT already_text FROM story_mission WHERE id = 'signs-4'`)
	}
	for range 2 {
		execAll(t, f, up)
		if got := already(); !slices.Equal(got, []string{"{village} knows you"}) {
			t.Errorf("the clause for the catch-up is %v", got)
		}
		if got, want := texts(), "{village} has a well. Salem Town has a court, and {village}'s folk go there from {village}.|Of Salem Town only."; !slices.Equal(got, []string{want}) {
			t.Errorf("got  %v\nwant %s", got, want)
		}
	}
	execAll(t, f, down)
	if got := texts(); !slices.Equal(got, []string{ours + "|Of Salem Town only."}) {
		t.Errorf("after the down migration: %v", got)
	}
	if got := already(); !slices.Equal(got, []string{"Salem knows you"}) {
		t.Errorf("after the down migration: %v", got)
	}
}

// Every install gets an id of its own (LLM-1541), and it is not in the starter village,
// where all of them would have the same one. The checkpoint and a second run of the
// migration leave it as it is.
func TestIntegration_VillageID(t *testing.T) {
	const read = `SELECT value FROM setting WHERE key = 'village_id'`
	if strings.Contains(readMigrationsFile(t, "starter.sql"), "village_id") {
		t.Error("starter.sql has a village's id")
	}
	f := newInstall(t)
	id := column(t, f, read)
	if len(id) != 1 {
		t.Fatalf("a new install has the ids %v", id)
	}
	if _, err := sim.ParseVillageID(id[0]); err != nil {
		t.Fatal(err)
	}

	repo := NewRepository(f.Pool)
	w, err := LoadWorld(t.Context(), repo, true)
	if err != nil {
		t.Fatal(err)
	}
	if w.Settings.VillageID != id[0] || w.Settings.VillageName != "Salem" {
		t.Errorf("the engine has %q and %q", w.Settings.VillageName, w.Settings.VillageID)
	}
	w.Settings.VillageID = "11111111-1111-4111-8111-111111111111" // as a fault in the engine could
	w.Settings.VillageName = "Beverly"
	if err := SaveWorld(t.Context(), repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatal(err)
	}
	execAll(t, f, readMigrationsFile(t, "LLM-1541-village-identity_up.sql"))
	if got := column(t, f, read); !slices.Equal(got, id) {
		t.Errorf("the id was %v and is now %v", id, got)
	}
	if got := column(t, f, `SELECT value FROM setting WHERE key = 'village_name'`); !slices.Equal(got, []string{"Beverly"}) {
		t.Errorf("the name is saved as %v", got)
	}
}
