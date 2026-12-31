package sim

import (
	"fmt"
	"strings"
	"testing"
)

// thingsVillage has John with nails and coats, who is in another village with an axe, and
// Hannah, who is out while her ale lies in the tavern.
func thingsVillage() *World {
	w := &World{
		Actors: map[ActorID]*Actor{"hannah": {ID: "hannah", Goods: GoodsOf(map[ItemKind]int{"bread": 2})}},
		AwayActors: map[ActorID]*Actor{"john": {ID: "john",
			Goods: GoodsOf(map[ItemKind]int{"nail": 60, "coat": 4}).WithSpares(map[ItemKind][]int{"coat": {9, 3}}),
			Away:  &AwayRecord{Status: AwayTraveling, Pack: PackOf(Lot{Kind: "axe", Qty: 1, Worn: []int{5}})}}},
		VillageObjects: map[VillageObjectID]*VillageObject{"tavern": {ID: "tavern", Store: &ObjectStore{Owner: "hannah", Goods: GoodsOf(map[ItemKind]int{"ale": 20})}}},
	}
	return w
}

func thingsInWords(things []PlacedThing) string {
	var words []string
	for _, t := range things {
		words = append(words, fmt.Sprintf("%d: %d %s %d %s %s%s", t.ID, t.Qty, t.Kind, t.Left, t.Owner, t.Place, t.Shop))
	}
	return strings.Join(words, "; ")
}

func saveThings(t *testing.T, w *World) []PlacedThing {
	t.Helper()
	w.numberThings()
	cp := &CheckpointSnapshot{Actors: w.Actors, AwayActors: w.AwayActors, VillageObjects: w.VillageObjects}
	all, err := cp.Everybody()
	if err != nil {
		t.Fatal(err)
	}
	things, err := cp.Things(all)
	if err != nil {
		t.Fatal(err)
	}
	return things
}

// A thing keeps its number from save to save, as long as it stays where it is. The numbers of a
// kind go up in the order in which its things came.
func TestThings_Numbers(t *testing.T) {
	w := thingsVillage()
	want := "1: 2 bread 0 hannah pack; 2: 1 coat 9 john pack; 3: 1 coat 3 john pack; 4: 2 coat 0 john pack; 5: 60 nail 0 john pack; 6: 1 axe 5 john journey; 7: 20 ale 0 hannah shelftavern"
	if got := thingsInWords(saveThings(t, w)); got != want {
		t.Fatalf("the first save:\n%s\nwant\n%s", got, want)
	}
	if got := thingsInWords(saveThings(t, w)); got != want {
		t.Errorf("the second save:\n%s\nwant\n%s", got, want)
	}
	// The coat with 3 goes away and comes back: it is the last of the worn ones now.
	john := w.AwayActors["john"]
	lot, _ := john.Goods.Take("coat", 2)
	john.Goods.Put(Lot{Kind: "coat", Qty: 1, Worn: []int{7}})
	john.Goods.Put(lot)
	john.Goods.Add("nail", 5)
	want = "1: 2 bread 0 hannah pack; 4: 2 coat 0 john pack; 5: 65 nail 0 john pack; 6: 1 axe 5 john journey; 7: 20 ale 0 hannah shelftavern; 8: 1 coat 7 john pack; 9: 1 coat 9 john pack; 10: 1 coat 3 john pack"
	if got := thingsInWords(saveThings(t, w)); got != want {
		t.Errorf("after a deal:\n%s\nwant\n%s", got, want)
	}
}

// What was saved comes back to where it was, and the next number is above all of them.
func TestThings_SavedAndPlaced(t *testing.T) {
	was := thingsVillage()
	things := saveThings(t, was)
	w := thingsVillage()
	w.Actors["hannah"].Goods, w.AwayActors["john"].Goods, w.AwayActors["john"].Away.Pack = Goods{}, Goods{}, Goods{}
	w.VillageObjects["tavern"].Store = nil
	if err := w.PlaceLoadedThings(things); err != nil {
		t.Fatal(err)
	}
	if got, want := thingsInWords(saveThings(t, w)), thingsInWords(things); got != want {
		t.Errorf("after a restart:\n%s\nwant\n%s", got, want)
	}
	w.Actors["hannah"].Goods.Add("salt", 1)
	if got := saveThings(t, w); got[len(got)-1].ID != 8 {
		t.Errorf("the next number is %d, want 8", got[len(got)-1].ID)
	}
}

// Goods of nobody who has a row are not written: the foreign key would stop every save.
func TestThings_OnlyOfPeopleWithARow(t *testing.T) {
	w := thingsVillage()
	w.Actors["vstr-1"] = &Actor{ID: "vstr-1", VisitorState: &VisitorState{}, Goods: GoodsOf(map[ItemKind]int{"salt": 3})}
	w.VillageObjects["tavern"].Store.Owner = "gone"
	if got := thingsInWords(saveThings(t, w)); strings.Contains(got, "salt") || strings.Contains(got, "ale") {
		t.Errorf("saved: %s", got)
	}
}

// A pack that somebody copied whole into another one has the same numbers. The save goes on.
func TestThings_ACopiedPackGetsNewNumbers(t *testing.T) {
	w := thingsVillage()
	saveThings(t, w)
	// Of the two worn coats only the first has its number twice: the pack is John's without the
	// second coat, and a third one came later.
	w.Actors["josiah"] = &Actor{ID: "josiah", Goods: w.AwayActors["john"].Goods}
	w.Actors["josiah"].Goods.Load(Thing{ID: 90, Kind: "coat", Qty: 1, Left: 8})
	w.lastThing = 90
	before := w.Actors["josiah"].Goods.Row("coat")
	seen := map[ThingID]bool{}
	for _, thing := range saveThings(t, w) {
		if seen[thing.ID] {
			t.Errorf("two things have the number %d", thing.ID)
		}
		seen[thing.ID] = true
	}
	var last ThingID
	if after := savedAndLoaded(w.Actors["josiah"].Goods, &last).Row("coat"); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("after a restart his coats are %+v, and they were %+v", after, before)
	}
}

// A row that belongs nowhere stops the start, because the next save would delete it.
func TestThings_ARowThatBelongsNowhere(t *testing.T) {
	nail := Thing{ID: 1, Kind: "nail", Qty: 1}
	for want, row := range map[string]PlacedThing{
		"its owner nobody is not there":                {Thing: nail, Owner: "nobody", Place: InPack},
		"is on a journey, and its owner hannah is not": {Thing: nail, Owner: "hannah", Place: OnJourney},
		"lies in the shop inn, which is not there":     {Thing: nail, Owner: "hannah", Place: OnShelf, Shop: "inn"},
		"has goods of hannah and of john":              {Thing: nail, Owner: "john", Place: OnShelf, Shop: "tavern"},
		`in the unknown place "cart"`:                  {Thing: nail, Owner: "hannah", Place: "cart"},
	} {
		if err := thingsVillage().PlaceLoadedThings([]PlacedThing{row}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, want %q", err, want)
		}
	}
}
