package pg

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1658: on a new install every good that can be carried off has a limit, wood keeps its
// two, what is served or done on the spot has none, and a limit set by an operator stays.
func TestCarryMax_Integration(t *testing.T) {
	f := newInstall(t)
	up := readMigrationsFile(t, "LLM-1658-carry-max_up.sql")
	execAll(t, f, `UPDATE item_kind SET carry_max = 7 WHERE name = 'cheese'`, up)
	kinds, err := NewItemKindsRepo(f.Pool).LoadAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[sim.ItemKind]int{"firewood": 5, "board": 2, "corn": 20, "cheese": 7, "stew": 0, "nights_stay": 0} {
		if def := kinds[kind]; def == nil || def.CarryMax != want {
			t.Errorf("%s: %+v, want a limit of %d", kind, def, want)
		}
	}
	for kind, def := range kinds {
		if def.CarryMax == 0 && !def.EatHereOnly() && !def.HasCapability("service") {
			t.Errorf("%s can be carried off and has no limit", kind)
		}
	}
	def := *kinds["corn"]
	def.CarryMax = 25
	if err := NewItemKindsRepo(f.Pool).UpsertItemKind(t.Context(), def); err != nil {
		t.Fatal(err)
	}
	if got := column(t, f, `SELECT carry_max::text FROM item_kind WHERE name = 'corn'`); len(got) != 1 || got[0] != "25" {
		t.Errorf("after an edit the limit is %v", got)
	}
	execAll(t, f, readMigrationsFile(t, "LLM-1658-carry-max_down.sql"), up)
}
