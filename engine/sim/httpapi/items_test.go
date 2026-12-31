package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// items_test.go — ZBBS-HOME-423 catalog read for the Pay modal.

// setItemKinds installs a catalog on the running test world via a command, so
// the assignment lands on the world goroutine AND the post-command republish
// makes it visible through w.Published() — which handleItems reads as of
// ZBBS-WORK-412 (the catalog is no longer write-once after startup).
func setItemKinds(t *testing.T, w *sim.World, kinds map[sim.ItemKind]*sim.ItemKindDef) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds = kinds
		return nil, nil
	}}); err != nil {
		t.Fatalf("setItemKinds: %v", err)
	}
}

func TestHandleItems_SortedCatalog(t *testing.T) {
	w := seededWorld(t)
	setItemKinds(t, w, map[sim.ItemKind]*sim.ItemKindDef{
		"stew":        {Name: "stew", DisplayLabel: "Stew", DisplayLabelSingular: "bowl of stew", DisplayLabelPlural: "bowls of stew", Category: "food", SortOrder: 2},
		"ale":         {Name: "ale", DisplayLabel: "Ale", Category: "drink", SortOrder: 1},
		"nights_stay": {Name: "nights_stay", DisplayLabel: "Night's Stay", Category: "service", SortOrder: 1},
	})
	srv := NewServer(w, okAuth{})

	rec := get(t, srv, "/api/village/items")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var items []itemKindDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("len = %d, want 3; body=%s", len(items), rec.Body.String())
	}
	// sort_order then name: ale(1) before nights_stay(1) before stew(2).
	want := []string{"ale", "nights_stay", "stew"}
	for i, name := range want {
		if items[i].Name != name {
			t.Errorf("items[%d].Name = %q, want %q", i, items[i].Name, name)
		}
	}
	if items[1].DisplayLabel != "Night's Stay" || items[1].Category != "service" {
		t.Errorf("nights_stay row = %+v, want label Night's Stay / category service", items[1])
	}
	if items[2].One != "bowl of stew" || items[2].Many != "bowls of stew" {
		t.Errorf("stew counts as %q / %q, want bowl of stew / bowls of stew", items[2].One, items[2].Many)
	}
}

// An empty catalog serializes as [] rather than null so the client's
// array-shape check doesn't trip.
func TestHandleItems_EmptyCatalogIsArray(t *testing.T) {
	w := seededWorld(t)
	setItemKinds(t, w, nil)
	srv := NewServer(w, okAuth{})

	rec := get(t, srv, "/api/village/items")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "[]\n" && got != "[]" {
		t.Errorf("body = %q, want []", got)
	}
}

// TestItemDispositionClass (ZBBS-WORK-402/403) — the derived class the Pay
// modal's disposition machinery keys off: service → tonight, non-portable
// consumable → eat_here (the "people can't carry stew" data ruling),
// non-consumable → take_home (LLM-744), portable consumable → choice.
func TestItemDispositionClass(t *testing.T) {
	cases := []struct {
		name string
		def  *sim.ItemKindDef
		want string
	}{
		{"service is tonight", &sim.ItemKindDef{
			Name: "nights_stay", Capabilities: []string{"service", "lodging"},
		}, "tonight"},
		{"non-portable consumable is eat_here", &sim.ItemKindDef{
			Name:      "stew",
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger"}},
		}, "eat_here"},
		{"portable consumable is choice", &sim.ItemKindDef{
			Name: "bread", Capabilities: []string{"portable"},
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger"}},
		}, "choice"},
		{"non-consumable is take_home", &sim.ItemKindDef{
			Name: "frilly_skirt",
		}, "take_home"},
		{"portable non-consumable is take_home", &sim.ItemKindDef{
			Name: "iron_tongs", Capabilities: []string{"portable"},
		}, "take_home"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := itemDispositionClass(tc.def); got != tc.want {
				t.Errorf("itemDispositionClass(%s) = %q, want %q", tc.def.Name, got, tc.want)
			}
		})
	}
}

// Precedence: service beats eat_here — a service kind that also carries
// Satisfies rows is still "tonight" (the implementation checks service
// first; this pins the ordering). (code_review)
func TestItemDispositionClass_ServiceBeatsEatHere(t *testing.T) {
	def := &sim.ItemKindDef{
		Name:         "weird_service_food",
		Capabilities: []string{"service"},
		Satisfies:    []sim.ItemSatisfaction{{Attribute: "hunger"}},
	}
	if got := itemDispositionClass(def); got != "tonight" {
		t.Errorf("itemDispositionClass(service+consumable) = %q, want tonight", got)
	}
}

// A good of another village is on the list while somebody here has one (LLM-1683).
func TestHandleItems_AGoodOfAnotherVillage(t *testing.T) {
	w := seededWorld(t)
	pie := sim.ItemKindDef{Name: "eel_pie~1", Category: "food", Capabilities: []string{"portable"},
		Origin: &sim.GoodOrigin{VillageName: "Beverly", Label: "Eel pie", One: "slice of eel pie", Many: "slices of eel pie"}}.NamedAfterVillage()
	setItemKinds(t, w, map[sim.ItemKind]*sim.ItemKindDef{"bread": {Name: "bread", DisplayLabel: "Bread", Category: "food"}, pie.Name: &pie})
	srv := NewServer(w, okAuth{})
	list := func() (items []itemKindDTO) {
		t.Helper()
		if err := json.Unmarshal(get(t, srv, "/api/village/items").Body.Bytes(), &items); err != nil {
			t.Fatal(err)
		}
		return items
	}
	if got := list(); len(got) != 1 || got[0].Name != "bread" {
		t.Errorf("nobody has one: %+v", got)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for _, a := range world.Actors {
			a.Goods.Add(pie.Name, 1)
			break
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != 2 || got[1].DisplayLabel != "Eel pie of Beverly" || got[1].One != "slice of eel pie of Beverly" {
		t.Errorf("somebody has one: %+v", got)
	}
}
