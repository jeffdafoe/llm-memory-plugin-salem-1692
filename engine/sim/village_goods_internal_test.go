package sim

import "testing"

// learnedPie is a pie of another village, as the catalog has it.
func learnedPie(key ItemKind, village, name string) *ItemKindDef {
	def := ItemKindDef{
		Name: key, Category: ItemCategoryFood, Capabilities: []string{"portable"},
		Satisfies: []ItemSatisfaction{{Attribute: "hunger", Immediate: 6}},
		Origin:    &GoodOrigin{Village: village, Key: "eel_pie", VillageName: name, ToldBy: village, Label: "Eel pie", One: "slice of eel pie", Many: "slices of eel pie"},
	}.NamedAfterVillage()
	return &def
}

func TestNamesOfALearnedGood(t *testing.T) {
	pie := learnedPie("eel_pie~1", beverlyID, "Beverly")
	if pie.DisplayLabel != "Eel pie of Beverly" || pie.CountNoun(1) != "slice of eel pie of Beverly" || pie.CountNoun(3) != "slices of eel pie of Beverly" {
		t.Errorf("%q, %q, %q", pie.DisplayLabel, pie.CountNoun(1), pie.CountNoun(3))
	}
	kinds := map[ItemKind]*ItemKindDef{pie.Name: pie}
	if got := CountGood(kinds, pie.Name, 2); got != "2 slices of eel pie of Beverly" {
		t.Errorf("counted: %q", got)
	}
	w := &World{ItemKinds: kinds}
	for _, term := range goodTerms(w, pie.Name) {
		if term == "eel pie" && pie.endsWithVillage(term) || term == "eel pie of beverly" && !pie.endsWithVillage(term) {
			t.Errorf("%q", term)
		}
	}
	bare := ItemKindDef{Origin: &GoodOrigin{VillageName: "Beverly", Label: "Eel pie"}}.NamedAfterVillage()
	if bare.CountNoun(1) != "eel pie of Beverly" || bare.CountNoun(2) != "eel pie of Beverly" {
		t.Errorf("without a word for one: %q, %q", bare.CountNoun(1), bare.CountNoun(2))
	}
}

// Who finds a good of another village by its name, and when (LLM-1043 is what happens without
// this): the table of the design's section 3.
func TestWhenALearnedNameCounts(t *testing.T) {
	const beverlys, ipswichs = ItemKind("eel_pie~1"), ItemKind("eel_pie~2")
	village := func(change func(w *World)) *World {
		w := &World{
			Actors: map[ActorID]*Actor{"ann": {ID: "ann"}},
			ItemKinds: map[ItemKind]*ItemKindDef{
				"bread":  {Name: "bread", DisplayLabel: "Bread", DisplayLabelSingular: "loaf of bread"},
				beverlys: learnedPie(beverlys, beverlyID, "Beverly"),
			},
		}
		change(w)
		return w
	}
	nobody := func(*World) {}
	carried := func(w *World) { w.Actors["ann"].Goods.Add(beverlys, 1) }
	both := func(w *World) {
		carried(w)
		w.ItemKinds[ipswichs] = learnedPie(ipswichs, ipswichID, "Ipswich")
		w.Actors["ann"].Goods.Add(ipswichs, 1)
	}
	ours := func(w *World) {
		carried(w)
		w.ItemKinds["eel_pie"] = &ItemKindDef{Name: "eel_pie", DisplayLabel: "Eel pie", DisplayLabelSingular: "slice of eel pie", OfVillage: true}
	}
	for _, c := range []struct {
		when string
		is   func(*World)
		said string
		want ItemKind
	}{
		{"nobody has one", nobody, "eel pie of Beverly", ""},
		{"nobody has one, its key", nobody, string(beverlys), ""},
		{"somebody carries one", carried, "eel pie of Beverly", beverlys},
		{"somebody carries one", carried, "a slice of Eel Pie of Beverly", beverlys},
		{"somebody carries one", carried, "slices of eel pie of beverly", beverlys},
		{"somebody carries one, without the village", carried, "eel pie", beverlys},
		{"somebody carries one, its key", carried, string(beverlys), beverlys},
		{"it lies in a shop", func(w *World) {
			shelf := &ObjectStore{Owner: "ann"}
			shelf.Goods.Add(beverlys, 2)
			w.VillageObjects = map[VillageObjectID]*VillageObject{"stall": {ID: "stall", Store: shelf}}
		}, "eel pie of Beverly", beverlys},
		{"somebody who is away has the only one", func(w *World) {
			w.AwayActors = map[ActorID]*Actor{"bob": {ID: "bob", Away: &AwayRecord{Status: AwayTraveling, Pack: GoodsOf(map[ItemKind]int{beverlys: 1})}}}
		}, "eel pie of Beverly", ""},
		{"it is on offer", func(w *World) {
			w.Quotes = map[QuoteID]*SceneQuote{1: {ID: 1, State: SceneQuoteStateActive, Lines: []QuoteLine{{ItemKind: beverlys, Qty: 1}}}}
		}, "eel pie of Beverly", beverlys},
		{"the offer is over", func(w *World) {
			w.Quotes = map[QuoteID]*SceneQuote{1: {ID: 1, State: SceneQuoteStateExpired, Lines: []QuoteLine{{ItemKind: beverlys, Qty: 1}}}}
		}, "eel pie of Beverly", ""},
		{"it is owed on an order", func(w *World) {
			w.Orders = map[OrderID]*Order{1: {ID: 1, State: OrderStateReady, Item: beverlys}}
		}, "eel pie of Beverly", beverlys},
		{"of two villages, which one is said", both, "eel pie of Ipswich", ipswichs},
		{"of two villages, which one is not said", both, "eel pie", ""},
		{"we have one of our own", ours, "eel pie", "eel_pie"},
		{"we have one of our own, and the other one is said", ours, "eel pie of Beverly", beverlys},
		{"a shared good", nobody, "loaf of bread", "bread"},
	} {
		w := village(c.is)
		if got, _ := resolveToolItemKind(w, "ann", "test", c.said); got != c.want {
			t.Errorf("%s: %q is %q, want %q", c.when, c.said, got, c.want)
		}
		if got, _ := resolveItemKind(w, c.said); got != c.want {
			t.Errorf("%s: %q asked for is %q, want %q", c.when, c.said, got, c.want)
		}
	}

	w := village(nobody)
	if got, _ := resolveAnyItemKind(w, "eel pie of Beverly"); got != beverlys {
		t.Errorf("a record that names it does not find it: %q", got)
	}
	if got, ok := resolveOwnItemKind(village(carried), "eel pie of Beverly"); ok {
		t.Errorf("the village works with %q", got)
	}
}

// A good of another village is no ingredient, no ware that somebody keeps in stock, and what it
// does for hunger is not for the owner to set.
func TestTheVillageDoesNotWorkWithALearnedGood(t *testing.T) {
	w := &World{
		Actors: map[ActorID]*Actor{"ann": {ID: "ann", Goods: GoodsOf(map[ItemKind]int{"pie~1": 1})}},
		ItemKinds: map[ItemKind]*ItemKindDef{
			"bread": {Name: "bread", DisplayLabel: "Bread"},
			"pie~1": learnedPie("pie~1", beverlyID, "Beverly"),
		},
	}
	if _, err := ResolveRecipe(w, ItemRecipe{OutputItem: "pie~1", OutputQty: 1, RateQty: 1, RatePerHours: 1}); err == nil {
		t.Error("it can be made")
	}
	if _, err := ResolveRecipe(w, ItemRecipe{OutputItem: "bread", OutputQty: 1, RateQty: 1, RatePerHours: 1, Inputs: []RecipeInput{{Item: "pie~1", Qty: 1}}}); err == nil {
		t.Error("it is an ingredient")
	}
	if _, err := ResolveSatisfaction(w, "eel pie of Beverly"); err == nil {
		t.Error("its food value can be set")
	}
}

// The goods of a village keep whose they are when their definition is edited.
func TestAnEditKeepsWhoseAGoodIs(t *testing.T) {
	w := &World{ItemKinds: map[ItemKind]*ItemKindDef{}}
	set := func(def ItemKindDef) {
		t.Helper()
		if _, err := SetItemKind(def).Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	set(ItemKindDef{Name: "eel_pie", DisplayLabel: "Eel pie", OfVillage: true})
	set(ItemKindDef{Name: "bread", DisplayLabel: "Bread"})
	set(ItemKindDef{Name: "eel_pie", DisplayLabel: "Eel pasty"})
	set(ItemKindDef{Name: "bread", DisplayLabel: "Loaf", OfVillage: true})
	if pie := w.ItemKinds["eel_pie"]; !pie.OfVillage || pie.DisplayLabel != "Eel pasty" {
		t.Errorf("%+v", pie)
	}
	if w.ItemKinds["bread"].OfVillage {
		t.Error("a shared good is the village's own after an edit")
	}
}
