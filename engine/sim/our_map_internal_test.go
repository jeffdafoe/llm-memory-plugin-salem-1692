package sim

import (
	"slices"
	"testing"
	"time"
)

// LLM-1646: the map of our own village, and those of other villages beside it.

func ourMap() *ItemKindDef {
	return &ItemKindDef{Name: VillageMapKind, DisplayLabel: "Map", DisplayLabelSingular: "map", DisplayLabelPlural: "maps",
		Category: "gear", Capabilities: []string{"portable", CapabilityMap}, OfVillage: true}
}

func mapOfBeverly() *ItemKindDef {
	def := ItemKindDef{Name: "map~beverly", Capabilities: []string{"portable", CapabilityMap}, Category: ItemCategoryMaterial,
		Origin: &GoodOrigin{Village: beverlyID, Key: VillageMapKind, VillageName: "Beverly", ToldBy: beverlyID, Label: "Map", One: "map", Many: "maps"}}.NamedAfterVillage()
	return &def
}

// The village's name is in the names of our map, and in none of our other goods. It follows a new
// name of the village and an edit, and it never comes twice.
func TestNamesOfOurMap(t *testing.T) {
	loaded := ourMap()
	w := &World{ItemKinds: map[ItemKind]*ItemKindDef{
		VillageMapKind: loaded, "map~beverly": mapOfBeverly(),
		"eel_pie": {Name: "eel_pie", DisplayLabel: "Eel pie", OfVillage: true},
		"bread":   {Name: "bread", DisplayLabel: "Bread"},
	}}
	is := func(when, label, one, many string) {
		t.Helper()
		def := w.ItemKinds[VillageMapKind]
		if def.DisplayLabel != label || def.CountNoun(1) != one || def.CountNoun(2) != many {
			t.Errorf("%s: %q, %q, %q", when, def.DisplayLabel, def.CountNoun(1), def.CountNoun(2))
		}
	}
	set := func(def ItemKindDef) {
		t.Helper()
		if _, err := SetItemKind(def).Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	w.nameOurMaps()
	w.nameOurMaps()
	is("after the start", "Map of Salem", "map of Salem", "maps of Salem")
	if loaded.DisplayLabel != "Map" {
		t.Error("the entry was changed in place, and a snapshot reads it")
	}
	if w.ItemKinds["eel_pie"].DisplayLabel != "Eel pie" || w.ItemKinds["bread"].DisplayLabel != "Bread" || w.ItemKinds["map~beverly"].DisplayLabel != "Map of Beverly" {
		t.Error("another good has our village in its name")
	}

	if _, err := ApplySetting(&w.Settings, VillageNameSettingKey, "New Haven"); err != nil {
		t.Fatal(err)
	}
	SettingWritten(w, VillageNameSettingKey)
	is("with a new name of the village", "Map of New Haven", "map of New Haven", "maps of New Haven")

	set(ItemKindDef{Name: VillageMapKind, DisplayLabel: "Chart", Capabilities: []string{CapabilityMap}})
	is("after an edit without a word for one", "Chart of New Haven", "chart of New Haven", "chart of New Haven")
	written := ItemKindDef{Name: VillageMapKind, DisplayLabel: "Map of New Haven", DisplayLabelSingular: "map of New Haven", Capabilities: []string{CapabilityMap}}
	set(written.WithoutOurVillage("New Haven"))
	is("after an edit with what the catalog shows", "Map of New Haven", "map of New Haven", "map of New Haven")
	set(ItemKindDef{Name: VillageMapKind, DisplayLabel: "Old paper"})
	is("no map any more", "Old paper", "Old paper", "Old paper")
}

// What somebody says for it. Our own comes first when the village is not said.
func TestWhatOurMapIsCalled(t *testing.T) {
	w := &World{
		Actors:    map[ActorID]*Actor{"ann": {ID: "ann", Goods: GoodsOf(map[ItemKind]int{VillageMapKind: 1, "map~beverly": 1})}},
		ItemKinds: map[ItemKind]*ItemKindDef{VillageMapKind: ourMap(), "map~beverly": mapOfBeverly()},
	}
	w.nameOurMaps()
	for said, want := range map[string]ItemKind{
		"map": VillageMapKind, "a map": VillageMapKind, "Maps": VillageMapKind, "Map of Salem": VillageMapKind, "the maps of Salem": VillageMapKind,
		"map of Beverly": "map~beverly", "maps of beverly": "map~beverly", "map~beverly": "map~beverly", "map of Ipswich": "",
	} {
		if got, _ := resolveItemKind(w, said); got != want {
			t.Errorf("%q is %q, want %q", said, got, want)
		}
	}
	if got := CountGood(w.ItemKinds, VillageMapKind, 2); got != "2 maps of Salem" {
		t.Errorf("counted: %q", got)
	}
	def := w.ItemKinds[VillageMapKind]
	if got := def.InProse(def.DisplayLabel); got != "map of Salem" {
		t.Errorf("in a sentence: %q", got)
	}
	terms := goodTerms(w, VillageMapKind)
	for _, want := range []string{"map", "maps", "map of salem"} {
		if !slices.Contains(terms, want) {
			t.Errorf("%q is no word for it: %q", want, terms)
		}
	}
	if !def.endsWithVillage("map of salem") || def.endsWithVillage("map") {
		t.Error("the last word of its name can be the village")
	}
}

// On the road it has the bare name, and the other village adds ours. At home it is our own again.
func TestOurMapOnTheRoad(t *testing.T) {
	village := func(name, id string) *World {
		w := ourVillage(t, name, id)
		w.ItemKinds[VillageMapKind] = ourMap()
		w.nameOurMaps()
		return w
	}
	salem, beverly := village("Salem", ourID), village("Beverly", beverlyID)
	beverly.KnownVillages = map[string]KnownVillage{ourID: {Name: "Salem"}}

	sent := salem.villageGood(salem.ItemKinds[VillageMapKind])
	if sent.Label != "Map" || sent.One != "map" || sent.Many != "maps" || sent.VillageName != "Salem" {
		t.Fatalf("on the road it is %+v", sent)
	}
	there, err := teach(beverly, ourID, *sent)
	if err != nil {
		t.Fatal(err)
	}
	if there.DisplayLabel != "Map of Salem" || there.CountNoun(2) != "maps of Salem" || !there.HasCapability(CapabilityMap) || there.IsOurMap() {
		t.Errorf("in Beverly it is %+v", there)
	}
	if def := beverly.ItemKinds[VillageMapKind]; def.DisplayLabel != "Map of Beverly" || !def.IsOurMap() {
		t.Errorf("Beverly's own is %+v", def)
	}
	if home, ok := salem.goodFromTheRoad(JourneyGoods{Of: beverly.villageGood(there)}); !ok || home != VillageMapKind {
		t.Errorf("at home it is %q", home)
	}
}

// A guest from Salem reads " of Salem" off the names of his neighbors, and not off the map.
func TestAGuestReadsTheNameOfAMap(t *testing.T) {
	kinds := map[ItemKind]*ItemKindDef{"map~beverly": mapOfBeverly()}
	salems := ourMap().namedAfterUs("Salem")
	kinds[VillageMapKind] = &salems
	r := NamesSeenBy(&Snapshot{VillageName: "Ipswich", ItemKinds: kinds, Actors: map[ActorID]*ActorSnapshot{
		"guest": {DisplayName: "John Ellis of Salem", Kind: KindPC, Guest: &GuestMark{VillageID: ourID, VillageName: "Salem"}},
		"mark":  {DisplayName: "Mark", Kind: KindNPCStateful},
	}}, "guest")
	if got := r.Seen("Silas Ward of Salem"); got != "Silas Ward" {
		t.Errorf("his neighbor is %q", got)
	}
	for _, name := range []string{"Map of Salem", "Map of Beverly", "map of Salem", "maps of Salem"} {
		if got := r.Seen(name); got != name {
			t.Errorf("%q is read as %q", name, got)
		}
		for _, text := range []string{"You have " + name + ".", `Call pay_with_item (item "` + name + `").`} {
			if got := r.SeenText(text); got != text {
				t.Errorf("%q is read as %q", text, got)
			}
		}
	}
}

// Only our own map can be opened here, and opening it does nothing to it.
func TestOpenAMap(t *testing.T) {
	w := &World{
		Actors: map[ActorID]*Actor{"ann": {ID: "ann", Kind: KindPC, Goods: GoodsOf(map[ItemKind]int{VillageMapKind: 1, "map~beverly": 1})}},
		ItemKinds: map[ItemKind]*ItemKindDef{
			VillageMapKind: ourMap(), "map~beverly": mapOfBeverly(),
			"shared": {Name: "shared", Capabilities: []string{CapabilityMap}}, // of no village: of which would it be?
		},
	}
	w.nameOurMaps()
	for kind, want := range map[ItemKind][]string{VillageMapKind: {ItemActionOpen}, "map~beverly": {}, "shared": {}} {
		if got := ItemActions(w.ItemKinds[kind], w.Actors["ann"].PackState(), time.Now()); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", kind, got, want)
		}
	}
	if _, err := UseItem("ann", VillageMapKind, ItemActionOpen, time.Now()).Fn(w); err != nil || w.Actors["ann"].Goods.Count(VillageMapKind) != 1 {
		t.Errorf("opened: %v, and she has %d", err, w.Actors["ann"].Goods.Count(VillageMapKind))
	}
	if _, err := UseItem("ann", "map~beverly", ItemActionOpen, time.Now()).Fn(w); err == nil {
		t.Error("the map of Beverly opens")
	}
	for name, c := range map[string]struct {
		goods map[ItemKind]int
		want  bool
	}{
		"nothing": {nil, false}, "a map of Beverly": {map[ItemKind]int{"map~beverly": 1}, false}, "both": {map[ItemKind]int{"map~beverly": 1, VillageMapKind: 2}, true},
	} {
		if got := CarriesOurMap(GoodsOf(c.goods), w.ItemKinds); got != c.want {
			t.Errorf("with %s he has our map: %v", name, got)
		}
	}
}
